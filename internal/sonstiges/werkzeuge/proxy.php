<?php
/**
 * AudioTeppich.DE – Proxy v0.1
 *
 * Viele Podcast-Server erlauben Webseiten keinen direkten Abruf (CORS-Sperre).
 * Dieses Skript holt Feeds und MP3-Dateien stellvertretend und reicht sie an den
 * Browser durch. Es speichert nichts und leitet die Daten nur als Strom weiter.
 *
 * Installation: Neben die index.html legen. Voraussetzung: PHP 8.0 oder neuer mit curl-Erweiterung.
 * Unter nginx + PHP-FPM ggf. fastcgi_buffering ausschalten, damit der Download
 * ohne Zwischenspeicherung durchläuft (der Header X-Accel-Buffering erledigt das meist).
 */
declare(strict_types=1);

/* ---------- Einstellungen ------------------------------------------------ */

// Webseiten, die den Proxy nutzen dürfen (Origin-Header). 'null' steht für die
// lokal gespeicherte HTML-Datei. Anfragen von derselben Domain senden keinen
// Origin-Header und sind immer erlaubt.
const ALLOWED_ORIGINS = [
    'https://audioteppich.de',
    'https://www.audioteppich.de',
    'null',
];

const MAX_BYTES     = 1024 * 1024 * 1024;   // höchstens 1 GB pro Datei
const MAX_REDIRECTS = 10;
const USER_AGENT    = 'AudioTeppich/0.1 (Podcast-Proxy; +https://audioteppich.de)';

// Nur Feeds und Audio werden durchgereicht.
const ALLOWED_TYPES = '~^(audio/|application/(octet-stream|rss\+xml|atom\+xml|xml|x-rss\+xml|rdf\+xml)|binary/octet-stream|text/xml|text/plain)~i';

/* ------------------------------------------------------------------------- */

function fail(int $code, string $msg): void
{
    if (!headers_sent()) {
        http_response_code($code);
        header('Content-Type: text/plain; charset=utf-8');
        header('Cache-Control: no-store');
    }
    echo $msg;
    exit;
}

function is_public_ip(string $ip): bool
{
    $flags = FILTER_FLAG_NO_PRIV_RANGE | FILTER_FLAG_NO_RES_RANGE;
    if (defined('FILTER_FLAG_GLOBAL_RANGE')) {
        $flags |= FILTER_FLAG_GLOBAL_RANGE;
    }
    if (filter_var($ip, FILTER_VALIDATE_IP, $flags) === false) {
        return false;
    }
    // Carrier-Grade-NAT 100.64.0.0/10 zusätzlich sperren
    if (filter_var($ip, FILTER_VALIDATE_IP, FILTER_FLAG_IPV4)) {
        $n = ip2long($ip);
        if (($n & 0xFFC00000) === (ip2long('100.64.0.0') & 0xFFC00000)) {
            return false;
        }
    }
    return true;
}

/** Prüft die URL und liefert [host, port, öffentliche IP]. Schützt vor Zugriffen ins interne Netz. */
function check_target(string $url): array
{
    $p = parse_url($url);
    if (!$p || empty($p['scheme']) || empty($p['host'])) {
        fail(400, 'Ungültige URL');
    }
    $scheme = strtolower($p['scheme']);
    if ($scheme !== 'http' && $scheme !== 'https') {
        fail(400, 'Nur http und https sind erlaubt');
    }
    if (isset($p['user']) || isset($p['pass'])) {
        fail(400, 'Zugangsdaten in der URL sind nicht erlaubt');
    }
    $host = trim($p['host'], '[]');
    $port = (int)($p['port'] ?? ($scheme === 'https' ? 443 : 80));

    if (filter_var($host, FILTER_VALIDATE_IP)) {
        $ips = [$host];
    } else {
        $ips = gethostbynamel($host) ?: [];
        if (!$ips) {
            $aaaa = @dns_get_record($host, DNS_AAAA) ?: [];
            $ips = array_column($aaaa, 'ipv6');
        }
    }
    if (!$ips) {
        fail(502, 'Host nicht auflösbar');
    }
    foreach ($ips as $ip) {
        if (!is_public_ip($ip)) {
            fail(403, 'Ziel nicht erlaubt');
        }
    }
    return [$p['host'], $port, $ips[0]];
}

function resolve_url(string $base, string $rel): string
{
    if (preg_match('~^https?://~i', $rel)) {
        return $rel;
    }
    $b = parse_url($base);
    if (str_starts_with($rel, '//')) {
        return $b['scheme'] . ':' . $rel;
    }
    $origin = $b['scheme'] . '://' . $b['host'] . (isset($b['port']) ? ':' . $b['port'] : '');
    if (str_starts_with($rel, '/')) {
        return $origin . $rel;
    }
    $path = $b['path'] ?? '/';
    return $origin . substr($path, 0, strrpos($path, '/') + 1) . $rel;
}

/* ---------- CORS ---------------------------------------------------------- */

$origin = $_SERVER['HTTP_ORIGIN'] ?? '';
if ($origin !== '' && !in_array($origin, ALLOWED_ORIGINS, true)) {
    fail(403, 'Diese Webseite darf den Proxy nicht nutzen');
}
header('Access-Control-Allow-Origin: ' . ($origin !== '' ? $origin : '*'));
header('Vary: Origin');
header('Access-Control-Expose-Headers: Content-Length, Content-Type');
header('X-Content-Type-Options: nosniff');
header("Content-Security-Policy: sandbox; default-src 'none'");
header('Referrer-Policy: no-referrer');

$method = $_SERVER['REQUEST_METHOD'] ?? 'GET';
if ($method === 'OPTIONS') {
    header('Access-Control-Allow-Methods: GET');
    header('Access-Control-Max-Age: 86400');
    http_response_code(204);
    exit;
}
if ($method !== 'GET') {
    fail(405, 'Nur GET');
}

$url = isset($_GET['url']) ? trim((string)$_GET['url']) : '';
if ($url === '') {
    fail(400, 'Parameter url fehlt');
}

/* ---------- Abrufen und durchreichen ------------------------------------- */

@set_time_limit(0);
@ini_set('zlib.output_compression', '0');
@ini_set('output_buffering', '0');
while (ob_get_level() > 0) {
    ob_end_clean();
}

$current = $url;
for ($hop = 0; $hop <= MAX_REDIRECTS; $hop++) {
    [$host, $port, $ip] = check_target($current);

    $s = (object)[
        'status' => 0, 'location' => null, 'type' => '', 'length' => -1,
        'redirect' => false, 'error' => false, 'sent' => false, 'bytes' => 0,
    ];

    $ch = curl_init($current);
    curl_setopt_array($ch, [
        CURLOPT_FOLLOWLOCATION  => false,
        CURLOPT_RESOLVE         => [$host . ':' . $port . ':' . (str_contains($ip, ':') ? '[' . $ip . ']' : $ip)],
        CURLOPT_PROTOCOLS       => CURLPROTO_HTTP | CURLPROTO_HTTPS,
        CURLOPT_CONNECTTIMEOUT  => 15,
        CURLOPT_LOW_SPEED_LIMIT => 256,
        CURLOPT_LOW_SPEED_TIME  => 60,
        CURLOPT_USERAGENT       => USER_AGENT,
        CURLOPT_HTTPHEADER      => ['Accept: */*'],
        CURLOPT_HEADERFUNCTION  => function ($ch, string $line) use ($s): int {
            $len = strlen($line);
            $t = trim($line);
            if (preg_match('~^HTTP/\S+\s+(\d{3})~', $t, $m)) {
                $s->status = (int)$m[1];
                $s->location = null; $s->type = ''; $s->length = -1;
                return $len;
            }
            if ($t !== '') {
                [$k, $v] = array_pad(explode(':', $t, 2), 2, '');
                $k = strtolower(trim($k)); $v = trim($v);
                if ($k === 'location') $s->location = $v;
                elseif ($k === 'content-type') $s->type = $v;
                elseif ($k === 'content-length') $s->length = (int)$v;
                return $len;
            }
            // Leerzeile: Ende der Header dieser Antwort
            if ($s->status >= 100 && $s->status < 200) {
                return $len;
            }
            if (in_array($s->status, [301, 302, 303, 307, 308], true) && $s->location) {
                $s->redirect = true;
                return $len;
            }
            if ($s->status >= 400) {
                $s->error = true;
                return $len;
            }
            if ($s->type !== '' && !preg_match(ALLOWED_TYPES, $s->type)) {
                $s->error = true;
                $s->status = 415;
                return -1;    // abbrechen
            }
            if ($s->length > MAX_BYTES) {
                $s->error = true;
                $s->status = 413;
                return -1;
            }
            http_response_code($s->status ?: 200);
            header('Content-Type: ' . ($s->type !== '' ? $s->type : 'application/octet-stream'));
            if ($s->length >= 0) {
                header('Content-Length: ' . $s->length);
            }
            header('Cache-Control: no-store');
            header('X-Accel-Buffering: no');
            $s->sent = true;
            return $len;
        },
        CURLOPT_WRITEFUNCTION   => function ($ch, string $data) use ($s): int {
            $len = strlen($data);
            if (!$s->sent) {
                return $len;           // Körper von Weiterleitungen/Fehlern verwerfen
            }
            $s->bytes += $len;
            if ($s->bytes > MAX_BYTES || connection_aborted()) {
                return 0;
            }
            echo $data;
            flush();
            return $len;
        },
    ]);
    $ok = curl_exec($ch);
    $err = curl_error($ch);
    curl_close($ch);

    if ($s->redirect) {
        $current = resolve_url($current, $s->location);
        continue;
    }
    if ($s->sent) {
        exit;    // fertig (oder Verbindung unterwegs abgebrochen)
    }
    if ($s->error) {
        $code = $s->status === 415 ? 415 : ($s->status === 413 ? 413 : $s->status);
        fail($code, 'Gegenstelle meldet HTTP ' . $s->status);
    }
    fail(502, 'Gegenstelle nicht erreichbar' . ($err ? ': ' . $err : ''));
}
fail(508, 'Zu viele Weiterleitungen');
