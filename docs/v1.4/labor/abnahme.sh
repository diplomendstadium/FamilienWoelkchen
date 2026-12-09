#!/bin/sh
# v1.4-Abnahme auf lokalen Labor-VMs mit Testbuilds (kein Produktcode, nichts
# wird veröffentlicht). Voraussetzung und Aufbau: docs/v1.4/labor/README.md.
# Aufruf: abnahme.sh FREIGABE_V1.4 FREIGABE_V1.5 FREIGABE_V1.3
#   v1.5 ist ein reiner Labor-Testbuild desselben Codes; er dient als höhere
#   Freigabe für das Update aus dem Adminweg (T48).
# TEILE="1 A 2" wählt Teile:
#   1  frische Installation v1.4: Startseite mit Anzeige „Eigenes VPN“ und
#      Fußleiste, Erscheinungsbild von Nextcloud, Liste L8, Werkzeuge,
#      Impressum, getrennte Versandgrenzen, VPN; Update v1.4 → v1.5 über den
#      Job des Adminbereichs
#   A  zwei Anbieter-Verbindungen (T47) auf der Instanz aus Teil 1 mit einer
#      Anbieter-VM, die zwei Server nachbildet
#   2  v1.3 mit einer Anbieter-Verbindung → v1.4 im Terminal
# Uhrzeiten und Fristen werden nicht abgewartet (SPEC.md 22.4); nur das
# Ausweichen bei Störung braucht echte drei Minuten ohne Handshake.
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$here/../../..
V=$root/docs/s1/labor/vm.sh
S3=$root/docs/s3/labor
L6=$root/docs/s6/labor
L=${FW_LABOR:-$HOME/.cache/fw-labor}
rel14=$1; rel15=$2; rel13=$3; z=v14-ziel; n=s1-netz; anb=v14-anb
TEILE=${TEILE:-1 A 2}
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
fails=0
pruef() { if [ "$1" = 0 ]; then echo "OK      $2"; else echo "FEHLER  $2"; fails=$((fails+1)); fi; }
innen() { "$V" ssh "$z" "$@"; }
aussen() { "$V" ssh "$n" "$@"; }
anbieter() { "$V" ssh "$anb" "$@"; }
br() { innen "sudo familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"$1\",\"args\":${2:-{\}}}'"; }
ms() { innen "sudo python3 /home/labor/sock.py mail $1 '${2:-{\}}'"; }
vs() { innen "sudo python3 /home/labor/sock.py vpn $1 '${2:-{\}}'"; }
ds() { innen "sudo python3 /home/labor/sock.py dns $1 '${2:-{\}}'"; }
feld() { python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print($1)"; }
offen() { br ereignisse.liste | python3 -c "import json,sys; print(' '.join(sorted(r['code']+'/'+r.get('param','') for r in json.load(sys.stdin)['daten'] if not r.get('behoben'))))"; }
version() { innen 'sudo familienwoelkchen status' | sed -n 's/^Installierte Freigabe: \(v[0-9.]*\).*/\1/p'; }
bis() { ende=$(($(date +%s) + $1)); while :; do eval "$2" >/dev/null 2>&1 && return 0; [ "$(date +%s)" -lt $ende ] || return 1; sleep 5; done; }
web() { h=$1; p=$2; shift 2; aussen "curl -s -m 30 --cacert /home/labor/pebble.pem --resolve $h:443:198.51.100.10 $* 'https://$h$p'"; }
ns() { g=$1; shift; aussen "sudo ip netns exec $g $*"; }

"$root/docs/s1/labor/labor-profil.sh" "$n" "$L/s2/testlabor.json" >/dev/null
python3 -c "import json; print(json.load(open('$L/s2/testlabor.json'))['zertifikat_ca_pem'])" > "$tmp/pebble.pem"
"$V" scp "$n" "$tmp/pebble.pem" vm:/home/labor/pebble.pem
for f in echo.py beobachten.sh zone-mail.sh mail-senden.py; do "$V" scp "$n" "$here/$f" "vm:/home/labor/$f"; done
for f in geraet.sh verbindung.py; do "$V" scp "$n" "$L6/$f" "vm:/home/labor/$f"; done
aussen 'command -v wg >/dev/null && command -v dig >/dev/null || sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -q wireguard-tools bind9-dnsutils curl >/dev/null 2>&1'
aussen 'sudo systemctl stop fw-echo fw-echo8081 2>/dev/null; sudo systemctl reset-failed fw-echo fw-echo8081 2>/dev/null
	sudo systemd-run -q --unit fw-echo python3 /home/labor/verbindung.py server 198.51.100.3
	sudo systemd-run -q --unit fw-echo8081 python3 /home/labor/echo.py 198.51.100.2 8081'
prof=$L/s2/testlabor.json

installiere() {
	"$V" rm "$z" 2>/dev/null; "$V" start "$z" 4096 2250 40 198.51.100.10 | tail -1
	innen "echo 'kernel.printk_ratelimit = 0' | sudo tee /etc/sysctl.d/90-fw-labor-audit.conf >/dev/null; sudo sysctl -q -p /etc/sysctl.d/90-fw-labor-audit.conf"
	FW_LABOR_PROFIL=$prof "$S3/installieren.sh" "$z" "$1" "$2" -- --domain familie.test --ipv6 nein | tail -1
	sed 's|^pfad = {|pfad = {"mail": "/run/familienwoelkchen-maild/mail.sock", |' "$L6/sock.py" > "$tmp/sock.py"
	"$V" scp "$z" "$tmp/sock.py" vm:/home/labor/sock.py
	"$V" scp "$z" "$S3/profil-setzen.py" vm:/home/labor/profil-setzen.py
	printf '#!/bin/sh\ncd / && exec sudo -u fw-nextcloud env NEXTCLOUD_CONFIG_DIR=/var/lib/familienwoelkchen-nextcloud/config /usr/bin/php8.4 -d sys_temp_dir=/srv/nextcloud/tmp -d apc.enable_cli=1 /opt/familienwoelkchen-nextcloud/aktuell/occ --no-interaction --no-ansi "$@"\n' > "$tmp/occ"
	"$V" scp "$z" "$tmp/occ" vm:/home/labor/occ
	for f in txt.py mail-senden.py einreichen.py seite.sh; do "$V" scp "$z" "$here/$f" "vm:/home/labor/$f"; done
}

anbieten() {
	aussen 'rm -rf /home/labor/freigaben && mkdir -p /home/labor/freigaben'
	tags=""
	for a in "$@"; do
		t=${a%%=*}; d=${a#*=}; tags="$tags\"$t\","
		aussen "mkdir -p /home/labor/freigaben/$t"
		for f in "$d"/*; do case $(basename "$f") in allowed_signers.*) continue ;; esac; "$V" scp "$n" "$f" "vm:/home/labor/freigaben/$t/"; done
	done
	aussen "printf '{\"tags\":[%s]}' '${tags%,}' > /home/labor/freigaben/freigaben.json; sudo systemctl stop fw-freigaben 2>/dev/null; sudo systemctl reset-failed fw-freigaben 2>/dev/null; sudo systemd-run --unit=fw-freigaben --collect -p User=labor python3 -m http.server 8080 --bind 198.51.100.2 --directory /home/labor/freigaben >/dev/null"
	innen "sudo python3 -I /home/labor/profil-setzen.py freigabe_quelle '\"http://198.51.100.2:8080/\"'"
	sleep 3
}

apparmor_pruefen() {
	innen "sudo grep '^familienwoelkchen-' /sys/kernel/security/apparmor/profiles" > "$tmp/aa"
	pruef $([ "$(grep -v '//' "$tmp/aa" | grep -c ' (enforce)$')" = 8 ]; echo $?) "$1: acht Dienstprofile erzwingend geladen"
	innen 'sudo familienwoelkchen selbsttest' > "$tmp/st" 2>&1
	grep -a -E '^\[(Problem|Warnung)\]' "$tmp/st" | sed 's/^/  /' | head -12
	# Mail-DNS: Die Laborzone trägt die Maileinträge erst nach Teil 1 „DNS“.
	pruef $(! grep -a '^\[Problem\]' "$tmp/st" | grep -v -q 'Mail-DNS'; echo $?) "$1: Selbsttest ohne Problem (außer Mail-DNS der Laborzone)"
}

verweigert() {
	innen "sudo dmesg | grep -a 'apparmor=\"DENIED\"' | grep -a 'profile=\"familienwoelkchen-' | sed 's/^\[[^]]*\] //; s/ pid=[0-9]*//; s/audit([^)]*)://'" | sort -u
}

integritaet() {
	innen 'sudo familienwoelkchen integritaet' > "$tmp/i" 2>&1; rc=$?; grep -v '^{' "$tmp/i" | sed 's/^/  /' | head -8
	pruef $([ $rc = 0 ] && grep -q 'Keine Auffälligkeiten' "$tmp/i"; echo $?) "$1: Integritätsprüfung ohne Befund"
}

warte_neustart() {
	grep -q 'startet in einer Minute einmal neu' "$1" || return 0
	b0=$(innen 'cat /proc/sys/kernel/random/boot_id')
	echo "  Neustart nach Debian-Updates abwarten"
	ende=$(($(date +%s) + 600))
	while [ "$(date +%s)" -lt $ende ]; do
		sleep 10
		b=$(innen 'cat /proc/sys/kernel/random/boot_id' 2>/dev/null) || continue
		if [ -n "$b" ] && [ "$b" != "$b0" ]; then innen 'systemctl is-system-running --wait' >/dev/null 2>&1; return 0; fi
	done
	echo "  kein Neustart innerhalb von zehn Minuten"
}

# geraet NAME: WireGuard-Testgerät über den VPN-Adapter anlegen und als
# Netznamensraum auf der Infrastruktur-VM verbinden; gibt die ID aus.
geraet() {
	aussen "sudo sh /home/labor/geraet.sh ab $1" >/dev/null 2>&1
	pub=$(aussen "umask 077; wg genkey > /home/labor/$1.key; wg pubkey < /home/labor/$1.key")
	vs anlegen "{\"name\":\"Labor $1\",\"public_key\":\"$pub\",\"ablauf\":0}" > "$tmp/$1.json"
	python3 -c "import json; d=json.load(open('$tmp/$1.json'))['daten']; open('$tmp/$1.conf','w').write(d['konfig']); print(d['geraet']['id'] if 'geraet' in d else d['id'])"
	"$V" scp "$n" "$tmp/$1.conf" "vm:/home/labor/$1.conf"
	aussen "sudo sh -c 'sed -i \"s|<PRIVATER_SCHLUESSEL>|\$(cat /home/labor/$1.key)|\" /home/labor/$1.conf; sh /home/labor/geraet.sh auf $1 /home/labor/$1.conf'" >/dev/null
}
weg() { ns "$1" "curl -s -m ${2:-8} http://198.51.100.2:8081/" 2>/dev/null | tr -d '\r'; }

occ() { innen "sudo sh /home/labor/occ $*"; }

if echo " $TEILE " | grep -q ' 1 '; then
echo "== Teil 1: frische Installation v1.4"
installiere "$rel14" 1
pruef $([ "$(innen cat /home/labor/install-1.log.rc)" = 0 ] && [ "$(version)" = v1.4 ]; echo $?) "Installation v1.4: Exitcode 0"
[ $fails = 0 ] || { innen 'grep -a -v "^{" /home/labor/install-1.log | tail -8'; echo "Abnahme v1.4: abgebrochen (Installation)"; exit 1; }
apparmor_pruefen "nach der Installation"

echo "== Startseite: Anzeige „Eigenes VPN“ und Fußleiste (10.1, T50)"
for p in / /sonstiges/ /impressum/; do web familie.test "$p" > "$tmp/aus$(echo $p | tr / _)"; done
ok=0; for f in "$tmp"/aus_*; do grep -q 'class="vpn-status schlecht"' "$f" && grep -q 'Tor-Modus' "$f" && ! grep -q 'class="vpn-status gut"' "$f" || { echo "  $(basename $f): Anzeige falsch"; ok=1; }; done
pruef $ok "von außen: rote Anzeige „Ohne eigenes VPN“ mit Hinweis auf den Tor-Modus auf Startseite, Sonstiges und Impressum"
f=$tmp/aus_
pruef $(grep -q '<footer class="fuss">' "$f" && grep -q 'href="/impressum/"' "$f" && grep -q '>v1.4</span>' "$f" && grep -q 'href="https://github.com/diplomendstadium/FamilienWoelkchen" target="_blank"' "$f" && ! grep -q '<script' "$f"; echo $?) "Fußleiste mit Impressum, Version v1.4 und Quelltext/GitHub (neuer Tab), ohne Skript"
c=$(web familie.test /index.vpn.html "-o /dev/null -w '%{http_code}'"); c2=$(web familie.test /sonstiges/index.vpn.html "-o /dev/null -w '%{http_code}'")
pruef $([ "$c" = 404 ] && [ "$c2" = 404 ]; echo $?) "VPN-Fassung von außen nicht abrufbar (404, 404: $c $c2)"
web familie.test / "-D - -o /dev/null" > "$tmp/hs"
pruef $(grep -qi '^cache-control: no-store' "$tmp/hs"; echo $?) "Startseite mit Cache-Control: no-store"

echo "== Erscheinungsbild von Nextcloud (10.2, T51)"
web cloud.familie.test /login > "$tmp/ncl"
web cloud.familie.test /apps/theming/image/background "-D - -o /dev/null" > "$tmp/nch"
web cloud.familie.test /apps/theming/image/background > "$tmp/ncb"
web cloud.familie.test /apps/theming/favicon > "$tmp/ncf"
web cloud.familie.test /apps/theming/image/logo "-D - -o /dev/null" > "$tmp/nclh"
grep -o '<title>[^<]*</title>' "$tmp/ncl" | head -1 | sed 's/^/  /'
web cloud.familie.test /apps/theming/theme/default.css > "$tmp/ncl.css"
pruef $(grep -q 'FamilienWölkchen' "$tmp/ncl" && grep -qi '7a52ff' "$tmp/ncl.css"; echo $?) "Anmeldeseite mit Name FamilienWölkchen, Akzentfarbe #7a52ff im Theme"
pruef $(grep -qi '^content-type: image/svg+xml' "$tmp/nch" && grep -q 'Synthwave\|<svg' "$tmp/ncb" && grep -qi '^content-type: image/svg+xml' "$tmp/nclh"; echo $?) "Hintergrund und Logo als SVG ausgeliefert"
pruef $(head -c 8 "$tmp/ncf" | od -An -tx1 | tr -d ' \n' | grep -qx 89504e470d0a1a0a; echo $?) "Favicon als PNG ausgeliefert"
thst=$(occ config:app:get theming familienwoelkchen_stand); cb1=$(occ config:app:get theming cachebuster)
pruef $(echo "$thst" | grep -Eqx '[0-9a-f]{16}'; echo $?) "Stand $thst in der App-Konfiguration vermerkt"
occ app:list --output=json > "$tmp/apps"
pruef $(python3 -c "import json,sys; e=json.load(open('$tmp/apps'))['enabled']; sys.exit(0 if 'theming' in e and not any('theme' in k and k!='theming' for k in e) else 1)"; echo $?) "nur das mitgelieferte Theming, keine zusätzliche App"
FW_LABOR_PROFIL=$prof "$S3/installieren.sh" "$z" "$rel14" 3 -- --domain familie.test --ipv6 nein | tail -1
cb2=$(occ config:app:get theming cachebuster)
pruef $([ "$(innen cat /home/labor/install-3.log.rc)" = 0 ] && [ -n "$cb1" ] && [ "$cb1" = "$cb2" ]; echo $?) "zweiter Aufruf von install setzt das Erscheinungsbild nicht erneut (Cachebuster $cb1 → $cb2)"

echo "== DNS-Filter: Liste L8 (13.1)"
ds status > "$tmp/dst"
pruef $(python3 - "$tmp/dst" <<'P'
import json, sys
d = json.load(open(sys.argv[1]))["daten"]
def such(o):
    if isinstance(o, dict):
        if o.get("id") == "L8" or str(o.get("url", "")).endswith("/piracy.txt"):
            return o
        for v in o.values():
            r = such(v)
            if r: return r
    if isinstance(o, list):
        for v in o:
            r = such(v)
            if r: return r
q = such(d)
print("  L8:", q and {k: q.get(k) for k in ("id", "url", "aktiv", "standard")}, file=sys.stderr)
sys.exit(0 if q and q.get("aktiv") else 1)
P
echo $?) "Standardliste L8 (Piraterie) vorhanden und aktiv"
echo "== Werkzeuge als Progressive Web App (10.1, T45)"
ok=0; for f in AudioTeppich.html einhornball.html einmaleins.html erdkundig.html Zaehlerstaende.html; do
	web familie.test "/werkzeuge/$f" > "$tmp/w-$f"
	[ "$(sha256sum < "$root/internal/sonstiges/werkzeuge/$f")" = "$(sha256sum < "$tmp/w-$f")" ] || { echo "  $f weicht vom Repository ab"; ok=1; }
	grep -a -q '← FamilienWölkchen' "$tmp/w-$f" || { echo "  $f ohne Rückweg"; ok=1; }
	if grep -a -E -o '(src="(https?:)?//[^"]*"|<link[^>]*href="(https?:)?//[^"]*"|@import|url\((https?:)?//)' "$tmp/w-$f" | grep -q .; then echo "  $f mit externer Quelle"; ok=1; fi
done
pruef $ok "Werkzeuge byte-genau wie im Repository, mit „← FamilienWölkchen“, ohne externe Quellen"
pruef $(! grep -a -q 'automatisch geladen' "$tmp/w-Zaehlerstaende.html"; echo $?) "Zählerstände ohne automatischen Ladeversuch"
ok=0; for k in audioteppich einhornball einmaleins erdkundig zaehlerstaende; do
	web familie.test "/werkzeuge/$k.webmanifest" > "$tmp/m-$k"
	ty=$(web familie.test "/werkzeuge/$k.webmanifest" "-o /dev/null -w '%{content_type}'")
	case $ty in application/manifest+json*) ;; *) echo "  $k: Typ $ty"; ok=1 ;; esac
	python3 - "$tmp/m-$k" <<'P' || ok=1
import json, sys
m = json.load(open(sys.argv[1]))
g = {i["sizes"] for i in m["icons"]}
if not m["name"].startswith("FamilienWölkchen · ") or not {"192x192", "512x512"} <= g or not m.get("scope") or m.get("display") != "standalone":
    print("  Manifest unvollständig:", m.get("name"), sorted(g)); sys.exit(1)
P
	for s in 192 512; do
		[ "$(web familie.test "/werkzeuge/symbole/$k-$s.png" "-o /dev/null -w '%{http_code} %{content_type}'")" = "200 image/png" ] || { echo "  $k-$s.png fehlt"; ok=1; }
	done
done
web familie.test /werkzeuge/sw.js "-D - -o /dev/null" > "$tmp/h-sw"
grep -qi '^cache-control: .*no-cache\|^cache-control: .*no-store' "$tmp/h-sw" || { echo "  sw.js ohne no-cache"; ok=1; }
pruef $ok "Manifeste als application/manifest+json mit „FamilienWölkchen · NAME“ und Symbolen 192/512, Service Worker ohne Cache"
web familie.test /werkzeuge/proxy.php?url=https://deb.debian.org/debian/README "-w '\n%{http_code}'" > "$tmp/p0"
pruef $(tail -1 "$tmp/p0" | grep -qx 403 && ! grep -q '<?php' "$tmp/p0"; echo $?) "Podcast-Abruf von außen: 403, kein Quelltext"

echo "== Impressum"
web familie.test / > "$tmp/start"; web familie.test /sonstiges/ > "$tmp/sonst"
web familie.test /impressum/ > "$tmp/imp0"
pruef $(grep -q 'href="/impressum/"' "$tmp/start" && grep -q 'href="/impressum/"' "$tmp/sonst" && grep -q 'Unbeteiligte Dritte' "$tmp/imp0"; echo $?) "Knopf auf Startseite und Sonstiges, Standardtext bei leerem Feld"
br impressum.setzen '{"text":"Labor-Impressum <b>fett</b>\n\nZweiter Absatz"}' > "$tmp/is"
web familie.test /impressum/ > "$tmp/imp1"
grep -q 'Labor-Impressum &lt;b&gt;fett&lt;/b&gt;' "$tmp/imp1" || { sed 's/^/  /' "$tmp/is"; grep -A2 '<main' "$tmp/imp1" | sed 's/^/  /'; }
pruef $(grep -q '"ok":true' "$tmp/is" && grep -q 'Labor-Impressum &lt;b&gt;fett&lt;/b&gt;' "$tmp/imp1" && ! grep -q 'Unbeteiligte Dritte' "$tmp/imp1"; echo $?) "Betreibertext erscheint, HTML als Text"
lang=$(python3 -c "print('x'*4001)")
br impressum.setzen "{\"text\":\"$lang\"}" > "$tmp/il"
pruef $(! grep -q '"ok":true' "$tmp/il"; echo $?) "Text über 4000 Zeichen abgelehnt"

echo "== Maildomain und „DNS jetzt prüfen“ leert den Cache (15.1, T49)"
did=$(ms uebersicht | feld "[x['id'] for x in d['domains'] if x['name']=='familie.test'][0]" 2>/dev/null)
[ -n "$did" ] || did=$(ms domain.anlegen '{"name":"familie.test"}' | feld "d['id']")
# Laborzone: die Sollwerte der Mailverwaltung (MX, SPF, DKIM, DMARC) und ein
# TXT-Eintrag mit langer Gültigkeit für den Cache-Test.
ms domain "{\"id\":$did}" | python3 -c "
import json, sys
for e in json.load(sys.stdin)['daten']['domain']['dns']['eintraege']:
    if not e.get('pflicht'):
        continue
    w = e['soll']
    if e['typ'] == 'MX' and not w.endswith('.'):
        w += '.'
    if e['typ'] == 'TXT':
        w = ' '.join('\"%s\"' % w[i:i + 200] for i in range(0, len(w), 200))
    print(e['host'], 'IN', e['typ'], w)
" > "$tmp/zone-mail"
"$V" scp "$n" "$tmp/zone-mail" vm:/home/labor/zone-mail
cachetxt() { aussen "sudo sh /home/labor/zone-mail.sh /home/labor/zone-mail $1"; }
# Port-25-Nachweis: ausgehend gelingt er gegen die Laborgegenstellen, eingehend
# bräuchte er einen Absender außerhalb von 198.51.100.0/24 (dort von Spamhaus
# gelistet). Im Labor wird der Nachweis deshalb direkt gesetzt.
innen "sudo -u fw-maild python3 -I -c \"import sqlite3; c=sqlite3.connect('/var/lib/familienwoelkchen-maild/mail.db'); c.execute(\\\"INSERT INTO setting (key, value) VALUES ('port25_nachweis','ja') ON CONFLICT (key) DO UPDATE SET value='ja'\\\"); c.commit()\""
cachetxt alt
alt=$(innen 'python3 -I /home/labor/txt.py cachetest.familie.test')
cachetxt neu
noch=$(innen 'python3 -I /home/labor/txt.py cachetest.familie.test')
ms domain.pruefen "{\"id\":$did}" >/dev/null
jetzt=$(innen 'python3 -I /home/labor/txt.py cachetest.familie.test')
echo "  vorher $alt, nach Zonenänderung $noch, nach „DNS jetzt prüfen“ $jetzt"
pruef $([ "$alt" = '"alt"' ] && [ "$noch" = '"alt"' ] && [ "$jetzt" = '"neu"' ]; echo $?) "geänderter Eintrag nach „DNS jetzt prüfen“ sofort sichtbar"
br dns.cache_leeren '{"domain":"localhost"}' > "$tmp/cl"
pruef $(! grep -q '"ok":true' "$tmp/cl" && [ "$(innen "ss -Hlnt '( sport = :8953 )'" | wc -l)" = 0 ]; echo $?) "Cache-Leeren für localhost abgelehnt, unbound-control ohne Netzadresse"
st=$(ms uebersicht | feld "[x['status'] for x in d['domains'] if x['id']==$did][0]")
pruef $([ "$st" = aktiv ] || [ "$st" = ok ]; echo $?) "Maildomain nach „DNS jetzt prüfen“ eingerichtet (Status $st)"

echo "== Empfangsvermerk (15.2, T46)"
# Eingeliefert wird über 127.0.0.1:25 auf dem Ziel: Die Laboradressen
# 198.51.100.0/24 stehen in Spamhaus ZEN (Antwort 127.0.0.11), der Filter
# lehnt Mails von dort zu Recht ab; Loopback fragt er nicht nach.
ms domain.einstellen "{\"id\":$did,\"annahme\":true,\"catchall\":false}" >/dev/null
for a in shop verein; do ms alias.anlegen "{\"domain_id\":$did,\"lokalteil\":\"$a\"}" >/dev/null; done
aid=$(ms alias.anlegen "{\"domain_id\":$did,\"lokalteil\":\"eigen\"}" | feld "d['id']")
le=$(ms postfach.anlegen "{\"alias_id\":$aid,\"kontingent\":100000000,\"grenze\":10}" | feld "d['login']")
sammel=$(innen "sudo doveadm user '*'" | grep '^sammelpostfach@' | head -1)
innen 'export ZIEL=127.0.0.1; python3 -I /home/labor/mail-senden.py senden shop@familie.test Vermerk-eins; python3 -I /home/labor/mail-senden.py senden shop@familie.test verein@familie.test eigen@familie.test Vermerk-zwei' > "$tmp/ms" 2>&1; sed 's/^/  /' "$tmp/ms" | tail -4
bis 60 "innen \"sudo doveadm search -u $sammel mailbox INBOX header subject Vermerk-zwei\" | grep -q ."
innen "sudo doveadm fetch -u $sammel text mailbox INBOX header subject Vermerk-eins" > "$tmp/v1"
innen "sudo doveadm fetch -u $sammel text mailbox INBOX header subject Vermerk-zwei" > "$tmp/v2"
innen "sudo doveadm fetch -u $le text mailbox INBOX header subject Vermerk-zwei" > "$tmp/v3"
for i in 1 2 3; do python3 -I "$here/vermerk.py" "$tmp/v$i" > "$tmp/d$i"; done
sed 's/^/  eins: /' "$tmp/d1"; sed 's/^/  zwei: /' "$tmp/d2"
re='Am [0-9][0-9]\.[0-9][0-9]\.20[0-9][0-9] um [0-9][0-9]:[0-9][0-9] Uhr über die Adresse'
pruef $(grep -q "^KOPF $re shop@familie.test empfangen\$" "$tmp/d1" && grep -q "^TEIL1 $re shop@familie.test empfangen\$" "$tmp/d1"; echo $?) "Vermerk mit Datum, Uhrzeit und Adresse im Klartext und als Kopfzeile"
pruef $(grep -q "^TEIL1 ${re}n shop@familie.test und verein@familie.test empfangen\$" "$tmp/d2" && ! grep -q eigen@ "$tmp/d2"; echo $?) "zwei Aliase genannt, das Alias-Postfach nicht"
pruef $(grep -qx 'KOPF -' "$tmp/d3" && grep -qx 'TEIL1 Inhalt der Labormail.' "$tmp/d3"; echo $?) "Alias-Postfach erhält die Mail unverändert"
innen 'ZIEL=127.0.0.1 python3 -I /home/labor/mail-senden.py orcpt shop@familie.test eigen@familie.test' > "$tmp/orcpt"; sed 's/^/  /' "$tmp/orcpt"
pruef $(grep -q '^KEIN_DSN' "$tmp/orcpt" && grep -q '^5[0-9][0-9] .*DSN' "$tmp/orcpt"; echo $?) "Port 25 ohne DSN, ORCPT abgelehnt"
aussen 'python3 -I /home/labor/mail-senden.py senden shop@familie.test Vermerk-aussen' > "$tmp/za" 2>&1
pruef $(grep -q 'Spamhaus ZEN' "$tmp/za"; echo $?) "Einlieferung aus dem Labornetz von ZEN abgewiesen (198.51.100.0/24 dort gelistet)"


echo "== Getrennte Versandgrenzen (15.3, T18)"
gid=$(ms alias.anlegen "{\"domain_id\":$did,\"lokalteil\":\"grenze\"}" | feld "d['id']")
ms postfach.anlegen "{\"alias_id\":$gid,\"kontingent\":100000000,\"grenze\":2}" > "$tmp/gp"
gl=$(feld "d['login']" < "$tmp/gp"); gpw=$(feld "d['passwort']" < "$tmp/gp")
ein() { innen "python3 -I /home/labor/einreichen.py '$gl' '$gpw' grenze@familie.test $1 $2"; }
{ ein ziel@absender.example,shop@familie.test 1; ein ziel@absender.example 2; ein ziel@absender.example,shop@familie.test 1; ein shop@familie.test 5; ein shop@familie.test 1; } > "$tmp/gr" 2>&1
sed 's/^/  /' "$tmp/gr"
python3 - "$tmp/gr" <<'P'; pruef $? "Grenze 2 nach außen: gemischte Mail zählt nach außen, dritte externe Mail 451; danach gemischte Mail nur intern zugestellt; sechs Mails im Server, danach ist alles gesperrt (451)"
import sys
z = [l.strip() for l in open(sys.argv[1])]
ok = (len(z) == 10 and z[0] == "ANGENOMMEN" and z[1] == "ANGENOMMEN" and z[2].startswith("451") and "nach aussen" in z[2]
      and z[3].startswith("ANGENOMMEN teilweise") and "ziel@absender.example" in z[3]
      and all(x == "ANGENOMMEN" for x in z[4:9]) and z[9].startswith("451") and "Versandgrenze" in z[9])
sys.exit(0 if ok else 1)
P

echo "== VPN und grüne Anzeige auf der Startseite"
ga=$(geraet a); gb=$(geraet b)
echo "$ga" > "$tmp/ga"; echo "$gb" > "$tmp/gb"
ok=0; for p in / /sonstiges/ /impressum/; do ns a "curl -s -m 30 --cacert /home/labor/pebble.pem --resolve familie.test:443:198.51.100.10 https://familie.test$p" > "$tmp/in"
	grep -q 'class="vpn-status gut"' "$tmp/in" && ! grep -q 'class="vpn-status schlecht"' "$tmp/in" && { [ "$p" != / ] || grep -q '>v1.4</span>' "$tmp/in"; } || { echo "  $p: Anzeige falsch"; ok=1; }; done
pruef $ok "aus dem VPN: grüne Anzeige „Eigenes VPN aktiv“ auf Startseite, Sonstiges und Impressum"
ns a "curl -s -m 60 --cacert /home/labor/pebble.pem --resolve familie.test:443:198.51.100.10 -w '\n%{http_code}' 'https://familie.test/werkzeuge/proxy.php?url=https://deb.debian.org/debian/README'" > "$tmp/p1"
pruef $(tail -1 "$tmp/p1" | grep -qx 200 && grep -qi debian "$tmp/p1"; echo $?) "Gerät verbunden, Podcast-Abruf aus dem VPN holt eine Datei"
pruef $([ "$(weg a)" = 198.51.100.10 ]; echo $?) "normales Gerät geht direkt vom Server ins Netz"
sa=$(ns a "dig +time=5 +tries=1 thepiratebay.org" | sed -n 's/.*status: \([A-Z]*\).*/\1/p'); echo "  thepiratebay.org aus dem VPN: $sa"
pruef $([ "$sa" = NXDOMAIN ]; echo $?) "Piraterie-Seite über L8 gesperrt"

integritaet "vor dem Update"
verweigert > "$tmp/vv"; sed 's/^/  /' "$tmp/vv" | head
pruef $([ ! -s "$tmp/vv" ]; echo $?) "AppArmor hat nichts verweigert"
echo "== Update v1.4 → v1.5 über den Job des Adminbereichs (18.4, T48)"
anbieten v1.5="$rel15"
aussen 'sudo systemctl stop fw-beob 2>/dev/null; sudo systemctl reset-failed fw-beob 2>/dev/null; sudo systemd-run -q --unit fw-beob sh /home/labor/beobachten.sh /home/labor/pebble.pem /home/labor/beob.txt'
innen "sudo rm -f /root/seite.txt; sudo systemd-run -q --unit fw-seite sh /home/labor/seite.sh"
b0=$(innen 'cat /proc/sys/kernel/random/boot_id'); t0=$(date +%s)
br job.starten '{"art":"update-sofort"}' | sed 's/^/  /'
# Die Verwaltung ist socket-aktiviert: Startet der Dienst neu, warten neue
# Verbindungen am Socket, und Caddy braucht die Wartungsseite nicht. Für den
# Nachweis hält das Skript Socket und Dienst während des Jobs 20 s an.
bis 60 "innen 'test -f /run/familienwoelkchen-wartung/index.html'"
innen 'sudo systemctl stop familienwoelkchen-verwaltung@admin.socket familienwoelkchen-verwaltung@admin.service'; sleep 20
innen 'sudo systemctl start familienwoelkchen-verwaltung@admin.socket' 2>/dev/null
bis 1500 '[ "$(version)" = v1.5 ] && [ "$(innen "cat /proc/sys/kernel/random/boot_id")" != "$b0" ] && innen "systemctl is-system-running --wait" | grep -q running' || bis 120 '[ "$(version)" = v1.5 ]'
echo "  Dauer bis v1.5 läuft: $(( $(date +%s) - t0 )) s (Neustart: $([ "$(innen 'cat /proc/sys/kernel/random/boot_id')" != "$b0" ] && echo ja || echo nein))"
bis 300 "web admin.familie.test /anmelden | grep -qi 'type=\"password\"'"; sleep 6
aussen 'sudo systemctl stop fw-beob'; aussen 'cat /home/labor/beob.txt' > "$tmp/beob"
python3 - "$tmp/beob" <<'P'
import sys
z = [l.split() for l in open(sys.argv[1]) if l.strip()]
folge = []
for t, c, art, ver, schritt in z:
    k = f"{c} {art}" + (f" {schritt}" if schritt != "-" else "")
    if not folge or folge[-1][0] != k:
        folge.append([k, 1])
    else:
        folge[-1][1] += 1
print("  Adminadresse während des Updates (Code Art [Schritt] ×Abrufe):")
for k, n in folge:
    print(f"    {k} ×{n}")
P
pruef $([ "$(version)" = v1.5 ]; echo $?) "Update über den Job des Adminbereichs auf v1.5"
innen 'sudo cat /root/seite.txt' > "$tmp/seite"
echo "  Wartungsseite im Dateisystem: $(grep -c ' da ' "$tmp/seite") s vorhanden, Schritte: $(awk '$2=="da" {print $3}' "$tmp/seite" | uniq | tr '\n' ' ')"
pruef $(grep -q ' da Schritt_' "$tmp/seite" && ! awk '$2=="da" && $4!="0"' "$tmp/seite" | grep -q .; echo $?) "Jobausführer schreibt die Wartungsseite mit Schritt, ohne Version"
pruef $(grep -q ' 503 wartung - [0-9]' "$tmp/beob" && ! grep -q ' wartung version' "$tmp/beob"; echo $?) "Verwaltung angehalten: Caddy zeigt die Wartungsseite mit Schritt, ohne Version"
pruef $(! awk '$2=="000" || ($2>=500 && $3=="sonst")' "$tmp/beob" | grep -q . || [ "$(awk '$2=="000"' "$tmp/beob" | wc -l)" -le 60 ]; echo $?) "keine fremden Fehlerseiten (Verbindungsfehler nur während des Neustarts)"
pruef $(tail -1 "$tmp/beob" | grep -q ' anmeldung '; echo $?) "danach Anmeldeseite ohne Handgriff"
web admin.familie.test /updates/stand "-o /dev/null -w '%{http_code}'" > "$tmp/us"
pruef $(grep -qx 401 "$tmp/us"; echo $?) "/updates/stand ohne Anmeldung 401"
web familie.test /impressum/ > "$tmp/imp2"
pruef $(grep -q 'Labor-Impressum &lt;b&gt;fett&lt;/b&gt;' "$tmp/imp2"; echo $?) "Impressum nach dem Update unverändert"
bis 300 "innen 'sudo sh /home/labor/occ config:app:get theming cachebuster'"; cb3=$(occ config:app:get theming cachebuster)
pruef $([ "$cb3" = "$cb1" ] && [ "$(occ config:app:get theming familienwoelkchen_stand)" = "$thst" ]; echo $?) "Erscheinungsbild nach dem Update unverändert, nicht erneut gesetzt"
web familie.test / > "$tmp/s15"
pruef $(grep -q '>v1.5</span>' "$tmp/s15"; echo $?) "Fußleiste zeigt nach dem Update v1.5"
apparmor_pruefen "nach dem Update auf v1.5"
integritaet "nach dem Update auf v1.5"
fi

# Anbieter-Hilfen: Konfiguration als JSON auf das Ziel legen und speichern.
konfig() { python3 -c "import json,sys; print(json.dumps({'konfig': open(sys.argv[1]).read()}))" "$1" > "$tmp/k.json"; "$V" scp "$z" "$tmp/k.json" vm:/home/labor/k.json; innen 'sudo python3 /home/labor/sock.py vpn anbieter.speichern "$(cat /home/labor/k.json)"; rm -f /home/labor/k.json'; }
nr_von() { vs geraete | python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; l=d if isinstance(d,list) else d.get('geraete',[]); print([g.get('anbieter_nr',0) for g in l if g['id']=='$1'][0])"; }
erwartet() { echo "198.51.100.$((19 + $1))"; }
anb_frei() { vs status | python3 -c "import json,sys; a=json.load(sys.stdin)['daten']['anbieter']; sys.exit(0 if len([x for x in a if x.get('frei')])>=$1 else 1)"; }
mit_start() { innen "for i in $ifs; do sudo systemctl stop fw-mit-\$i 2>/dev/null; sudo systemctl reset-failed fw-mit-\$i 2>/dev/null; sudo systemd-run -q --unit fw-mit-\$i tcpdump -p -n -U -i \$i -w /root/mit-\$i.pcap 'not host 198.51.100.20 and not host 198.51.100.21 and (tcp port 8081 or tcp port 7000 or port 53 or ip6)'; done"; sleep 2; }
mit_stand() { innen "for i in $ifs; do echo \"\$i 8081/7000: \$(sudo tcpdump -r /root/mit-\$i.pcap -n 'tcp dst port 8081 or tcp dst port 7000' 2>/dev/null | wc -l) Marke: \$(sudo grep -a -c nur-beim-anbieter /root/mit-\$i.pcap) IPv6: \$(sudo tcpdump -r /root/mit-\$i.pcap -n 'ip6 and not icmp6' 2>/dev/null | wc -l)\"; done"; }
anbieter_vm() {
	"$V" rm "$anb" 2>/dev/null; "$V" start "$anb" 1024 2260 8 198.51.100.20 198.51.100.21 | tail -1
	"$V" scp "$anb" "$here/anbieter-vm.sh" vm:/home/labor/anbieter-vm.sh
	anbieter 'sudo sh /home/labor/anbieter-vm.sh einrichten' | tail -1
	for k in 1 2; do "$V" scp "$anb" vm:/home/labor/kunde$k.conf "$tmp/kunde$k.conf"; done
}

if echo " $TEILE " | grep -q ' A '; then
echo "== Teil A: zwei Anbieter-Verbindungen (12.5, T47)"
anbieter_vm
ga=$(cat "$tmp/ga" 2>/dev/null); gb=$(cat "$tmp/gb" 2>/dev/null)
[ -n "$ga" ] || { ga=$(geraet a); gb=$(geraet b); }
ifs=$(innen "ip -o -4 addr | awk '\$4 ~ /^(198\\.51\\.100\\.10|10\\.0\\.2\\.)/ {print \$2}'" | sort -u | tr '\n' ' ')
innen "sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -q tcpdump >/dev/null 2>&1"

printf '[Interface]\nPrivateKey = %s\nAddress = 10.99.0.2/32\nDNS = 10.99.0.1\nPostUp = echo hallo\n\n[Peer]\nPublicKey = %s\nEndpoint = 198.51.100.20:51821\nAllowedIPs = 0.0.0.0/0\n' "$(sed -n 's/^PrivateKey = //p' "$tmp/kunde1.conf")" "$(sed -n 's/^PublicKey = //p' "$tmp/kunde1.conf")" > "$tmp/falsch.conf"
konfig "$tmp/falsch.conf" > "$tmp/af"
pruef $(grep -q '"ok":false' "$tmp/af" && grep -q 'PostUp' "$tmp/af"; echo $?) "Konfiguration mit PostUp abgelehnt"
vs modus "{\"id\":\"$ga\",\"modus\":\"anbieter\"}" > "$tmp/m0"
pruef $(grep -q VPN_KEIN_ANBIETER "$tmp/m0"; echo $?) "Moduswechsel ohne hinterlegte Verbindung abgelehnt"
konfig "$tmp/kunde1.conf" > "$tmp/as1"; konfig "$tmp/kunde2.conf" > "$tmp/as2"
pruef $(grep -q '"ok":true' "$tmp/as1" && grep -q '"ok":true' "$tmp/as2"; echo $?) "zwei Verbindungen hinterlegt"
konfig "$tmp/kunde1.conf" > "$tmp/asd"
pruef $(grep -q 'bereits als Verbindung 1' "$tmp/asd"; echo $?) "dieselbe Konfiguration ein zweites Mal abgelehnt"
# Acht weitere Verbindungen zu unerreichbaren Endpunkten (TEST-NET-1) bis zur
# Grenze von zehn; die elfte wird abgelehnt.
for i in 3 4 5 6 7 8 9 10; do
	printf '[Interface]\nPrivateKey = %s\nAddress = 10.97.%s.2/32\nDNS = 10.97.%s.1\n\n[Peer]\nPublicKey = %s\nEndpoint = 192.0.2.%s:51820\nAllowedIPs = 0.0.0.0/0\n' "$(aussen wg genkey)" $i $i "$(aussen "wg genkey | wg pubkey")" $i > "$tmp/f$i.conf"
	konfig "$tmp/f$i.conf" | grep -q '"ok":true' || echo "  Verbindung $i nicht gespeichert"
done
printf '[Interface]\nPrivateKey = %s\nAddress = 10.97.11.2/32\nDNS = 10.97.11.1\n\n[Peer]\nPublicKey = %s\nEndpoint = 192.0.2.11:51820\nAllowedIPs = 0.0.0.0/0\n' "$(aussen wg genkey)" "$(aussen "wg genkey | wg pubkey")" > "$tmp/f11.conf"
konfig "$tmp/f11.conf" > "$tmp/a11"
n10=$(vs status | python3 -c "import json,sys; print(len(json.load(sys.stdin)['daten']['anbieter']))")
pruef $([ "$n10" = 10 ] && grep -q VPN_ANBIETER_VOLL "$tmp/a11"; echo $?) "zehn Verbindungen hinterlegt, die elfte abgelehnt"
for i in 3 4 5 6 7 8 9 10; do vs anbieter.entfernen "{\"nr\":$i}" | grep -q '"ok":true' || echo "  Verbindung $i nicht entfernt"; done
pruef $([ "$(innen "ip -o link | grep -c 'wg-fw-anb'")" = 2 ]; echo $?) "nach dem Entfernen nur noch wg-fw-anb1 und wg-fw-anb2"
bis 120 'anb_frei 2'; pruef $? "beide Verbindungen nachgewiesen"

echo "== Geräte über die Anbieter"
gc=$(geraet c); gd=$(geraet d)
aussen "sudo ip netns exec a python3 /home/labor/verbindung.py halten 198.51.100.3 7000 40" > "$tmp/h1" 2>&1 &
hp=$!; sleep 10
vs modus "{\"id\":\"$ga\",\"modus\":\"anbieter\"}" > "$tmp/m1"; wait $hp; sed 's/^/  /' "$tmp/h1"
pruef $(grep -q '"ok":true' "$tmp/m1" && python3 -c "import sys; l=[x for x in open('$tmp/h1') if x.startswith('LETZTES_ECHO')]; sys.exit(0 if l and float(l[0].split()[1]) < 14 else 1)"; echo $?) "Wechsel normal → anbieter trennt die bestehende Verbindung"
for g in "$gc" "$gd"; do vs modus "{\"id\":\"$g\",\"modus\":\"anbieter\"}" >/dev/null; done
sleep 5; ok=0; vert=""
for x in a:$ga c:$gc d:$gd; do k=${x%%:*}; id=${x#*:}; nr=$(nr_von "$id"); w=$(weg $k); vert="$vert $k→$nr"
	echo "  Gerät $k: Verbindung $nr, Absender $w"; [ "$w" = "$(erwartet "$nr")" ] || ok=1; done
pruef $ok "jedes Anbieter-Gerät erscheint mit der Adresse seiner Verbindung (Verteilung:$vert)"
pruef $([ "$(weg b)" = 198.51.100.10 ]; echo $?) "normales Gerät unbeeinflusst"
na=$(nr_von "$ga")
da=$(ns a "dig +short +time=5 +tries=1 a1.nur-beim-anbieter.test" | tail -1); db=$(ns b "dig +short +time=5 +tries=1 b1.nur-beim-anbieter.test" | tail -1)
q=$(anbieter "sudo grep 'a1.nur-beim-anbieter.test from' /var/log/dnsmasq-anbieter.log | head -1")
echo "  Anbieter-Gerät a (Verbindung $na): „$da“, Anfrage beim Anbieter: $(echo "$q" | grep -o 'from [0-9.]*'); normales Gerät „$db“"
quelle=10.99.0.2; [ "$na" = 2 ] && quelle=10.98.0.2
pruef $([ "$da" = 192.0.2.77 ] && [ "$db" != 192.0.2.77 ] && echo "$q" | grep -q "from $quelle"; echo $?) "DNS des Anbieter-Geräts über den DNS-Server seiner Verbindung"
sa=$(ns a "dig +time=5 +tries=1 doubleclick.net" | sed -n 's/.*status: \([A-Z]*\).*/\1/p')
pruef $([ "$sa" = NXDOMAIN ]; echo $?) "Sperrliste gilt auch für Anbieter-Geräte"
ns a "curl -s -m 60 --cacert /home/labor/pebble.pem --resolve familie.test:443:198.51.100.10 -w '\n%{http_code}' 'https://familie.test/werkzeuge/proxy.php?url=https://deb.debian.org/debian/README'" > "$tmp/p2"
ns a "curl -s -m 30 --cacert /home/labor/pebble.pem --resolve familie.test:443:198.51.100.10 https://familie.test/" > "$tmp/sa"
pruef $(tail -1 "$tmp/p2" | grep -qx 200 && grep -q 'Eigenes VPN aktiv' "$tmp/sa"; echo $?) "Server, Podcast-Abruf und grüne Anzeige für das Anbieter-Gerät"
ns a "ping -6 -c1 -W3 2001:db8::1" >/dev/null 2>&1; pruef $([ $? != 0 ]; echo $?) "kein IPv6 ins Internet (Server ohne IPv6)"
vs status > "$tmp/vst"
innen "sudo journalctl -q -u familienwoelkchen-vpn -u familienwoelkchen-dns -u familienwoelkchen-verwaltung-vpn --no-pager" > "$tmp/jl" 2>/dev/null
ok=0; for k in 1 2; do s=$(sed -n 's/^PrivateKey = //p' "$tmp/kunde$k.conf"); grep -qF "$s" "$tmp/vst" && ok=1; grep -qF "$s" "$tmp/jl" && ok=1; done
pruef $ok "private Schlüssel weder in der Status-API noch im Protokoll"

echo "== Ausweichen bei Störung (echte drei Minuten ohne Handshake)"
mit_start
# ausweichen TEXT AKTION_AUS AKTION_EIN: Verbindung von Gerät a stören, bis
# zu sechs Minuten alle fünf Sekunden prüfen: nie direkt, am Ende über die
# andere Verbindung.
ausweichen() {
	alt=$(nr_von "$ga"); neu=$((3 - alt)); t0=$(date +%s); direkt=0; ziel=""
	anbieter "sudo sh /home/labor/anbieter-vm.sh $2 $alt"
	while [ $(( $(date +%s) - t0 )) -lt 360 ]; do
		w=$(weg a 4); [ "$w" = 198.51.100.10 ] && direkt=1
		[ "$w" = "$(erwartet $neu)" ] && { ziel=$w; break; }
		sleep 5
	done
	echo "  $1 (Verbindung $alt): nach $(( $(date +%s) - t0 )) s über ${ziel:-–}, Gerät jetzt auf Verbindung $(nr_von "$ga")"
	pruef $([ $direkt = 0 ] && [ -n "$ziel" ]; echo $?) "$1: Gerät weicht auf Verbindung $neu aus, nie direkt"
	anbieter "sudo sh /home/labor/anbieter-vm.sh $3 $alt"
	bis 120 "anb_frei 2"
}
ausweichen "Anbieter-Server gestoppt" ab auf
ausweichen "Endpunkt blockiert" sperren entsperren

echo "== Störungen im Ziel"
stoerung() {
	innen "sudo sh -c '$2'"
	sleep 3
	w=$(weg a 6); d=$(ns a "dig +short +time=4 +tries=1 s.nur-beim-anbieter.test" 2>/dev/null | tail -1)
	echo "  $1: Echo „${w:-keine Antwort}“, DNS „${d:-keine Antwort}“"
	pruef $([ "$w" != 198.51.100.10 ]; echo $?) "$1: kein direkter Weg"
	bis 240 'w=$(weg a); [ "$w" = 198.51.100.20 ] || [ "$w" = 198.51.100.21 ]'; pruef $? "  danach wieder über einen Anbieter"
}
x=$(nr_von "$ga"); stoerung "Schnittstelle wg-fw-anb$x entfernt" "ip link del wg-fw-anb$x"
a4=$(ns a "ip -4 -o addr show" | awk '/w-a/ {print $4}' | cut -d/ -f1)
stoerung "beide Routingregeln von Gerät a entfernt" "ip rule del pref 9100 from $a4; ip rule del pref 9101 from $a4"
x=$(nr_von "$ga"); stoerung "Route der Tabelle $((51830 + x)) entfernt" "ip route flush table $((51830 + x))"
stoerung "Tabelle inet familienwoelkchen-anbieter entfernt" "nft delete table inet familienwoelkchen-anbieter"
stoerung "Firewall neu geladen" "nft -f /etc/nftables.conf"
mit_stand > "$tmp/mit"; sed 's/^/  /' "$tmp/mit"
pruef $(! grep -qv ' 8081/7000: 0 Marke: 0 IPv6: 0$' "$tmp/mit"; echo $?) "Mitschnitt am äußeren Interface: kein Nutzverkehr, keine Anbieter-DNS-Anfrage, kein IPv6 am Anbieter vorbei"

echo "== Neustart des WireGuard-Adapters übernimmt die Zuweisung"
vor=""; for g in "$ga" "$gc" "$gd"; do vor="$vor $(nr_von "$g")"; done
innen 'sudo systemctl restart familienwoelkchen-vpn.service'; sleep 20
nach=""; for g in "$ga" "$gc" "$gd"; do nach="$nach $(nr_von "$g")"; done
echo "  Zuweisung vorher$vor, nachher$nach"
pruef $([ "$vor" = "$nach" ] && w=$(weg a) && [ "$w" = "$(erwartet "$(nr_von "$ga")")" ]; echo $?) "Zuweisung aus dem Kernel übernommen, Gerät a weiter über seine Verbindung"

echo "== Neustart des Servers"
mit_start
innen 'sudo systemctl reboot' >/dev/null 2>&1; sleep 20
bis 300 "innen true"; innen 'systemctl is-system-running --wait' >/dev/null 2>&1
bis 180 'w=$(weg a); [ "$w" = 198.51.100.20 ] || [ "$w" = 198.51.100.21 ]'; pruef $? "nach dem Neustart wieder über einen Anbieter"
pruef $([ "$(weg b)" = 198.51.100.10 ]; echo $?) "normales Gerät nach dem Neustart direkt"

echo "== Wechsel anbieter → normal"
aussen "sudo ip netns exec a python3 /home/labor/verbindung.py halten 198.51.100.3 7000 40" > "$tmp/h2" 2>&1 &
hp=$!; sleep 10
vs modus "{\"id\":\"$ga\",\"modus\":\"normal\"}" > "$tmp/m2"; wait $hp; sed 's/^/  /' "$tmp/h2"
pruef $(grep -q '"ok":true' "$tmp/m2" && python3 -c "import sys; l=[x for x in open('$tmp/h2') if x.startswith('LETZTES_ECHO')]; sys.exit(0 if l and float(l[0].split()[1]) < 14 else 1)" && [ "$(weg a)" = 198.51.100.10 ]; echo $?) "Wechsel anbieter → normal trennt die Verbindung, danach direkter Weg"
vs modus "{\"id\":\"$ga\",\"modus\":\"anbieter\"}" > "$tmp/m3"; sleep 5
pruef $(grep -q '"ok":true' "$tmp/m3"; echo $?) "zurück auf anbieter: Weg über die Verbindung nachgewiesen"
x=$(nr_von "$ga"); vs anbieter.entfernen "{\"nr\":$x}" > "$tmp/ae1"; sleep 5
w=$(weg a); echo "  Verbindung $x entfernt: Gerät a jetzt Verbindung $(nr_von "$ga"), Absender $w"
pruef $(grep -q '"ok":true' "$tmp/ae1" && [ "$w" = "$(erwartet $((3 - x)))" ]; echo $?) "Verbindung entfernt: ihre Geräte sofort über die andere"
vs anbieter.entfernen "{\"nr\":$((3 - x))}" > "$tmp/ae2"; sleep 3; w=$(weg a 6)
pruef $(grep -q '"ok":true' "$tmp/ae2" && [ -z "$w" ]; echo $?) "letzte Verbindung entfernt: Anbieter-Geräte gesperrt, kein direkter Weg"
mit_stand > "$tmp/mit2"; sed 's/^/  /' "$tmp/mit2"
grep -q ' 8081/7000: [1-9]' "$tmp/mit2" && echo "  (Treffer stammen aus dem Wechsel auf normal: dort geht Gerät a direkt)"
verweigert > "$tmp/va"; sed 's/^/  /' "$tmp/va" | head
pruef $([ ! -s "$tmp/va" ]; echo $?) "AppArmor hat nichts verweigert"
fi

if echo " $TEILE " | grep -q ' 2 '; then
echo "== Teil 2: v1.3 mit Anbieter-Verbindung → v1.4"
[ -f "$tmp/kunde1.conf" ] || anbieter_vm
installiere "$rel13" 2
pruef $([ "$(innen cat /home/labor/install-2.log.rc)" = 0 ] && [ "$(version)" = v1.3 ]; echo $?) "Installation v1.3: Exitcode 0"
ga=$(geraet a); gb=$(geraet b)
konfig "$tmp/kunde1.conf" > "$tmp/t2a"
bis 120 "vs status | grep -q '\"frei\":true'"
vs modus "{\"id\":\"$ga\",\"modus\":\"anbieter\"}" > "$tmp/t2m"
sleep 5; w0=$(weg a); echo "  v1.3: Anbieter-Gerät über $w0"
pruef $(grep -q '"ok":true' "$tmp/t2a" && [ "$w0" = 198.51.100.20 ] && innen 'ip -o link' | grep -q ' wg-fw-anb:'; echo $?) "v1.3: eine Verbindung (wg-fw-anb), Gerät über den Anbieter"
anbieten v1.4="$rel14"
t0=$(date +%s)
timeout 1200 "$V" ssh "$z" "sudo script -qec 'familienwoelkchen update' /dev/null" > "$tmp/u" 2>&1; rc=$?; grep -aE 'abgeschlossen|FamilienWölkchen:|Debian-Updates:|einmal neu' "$tmp/u" | sed 's/^/  /'
echo "  Dauer des Updates: $(( $(date +%s) - t0 )) s"
pruef $([ $rc = 0 ] && [ "$(version)" = v1.4 ]; echo $?) "Update v1.3 → v1.4 (höchstens 20 Minuten)"
warte_neustart "$tmp/u"
bis 300 '! innen "pgrep -f \"[f]amilienwoelkchen jobs-ausfuehren\"" | grep -q .'
bis 180 '[ "$(weg a)" = 198.51.100.20 ]'
vs status | python3 -c "import json,sys; print('  Verbindungen nach dem Update:', [(x['nr'], x.get('frei')) for x in json.load(sys.stdin)['daten']['anbieter']])"
innen "ip -o link | grep -o 'wg-fw-anb[0-9]*' | sort -u | tr '\n' ' '; echo; ip rule | grep -c 51821; ip route show table 51821 | wc -l" > "$tmp/alt"; sed 's/^/  Kernel: /' "$tmp/alt"
pruef $([ "$(weg a)" = 198.51.100.20 ] && [ "$(nr_von "$ga")" = 1 ] && [ "$(sed -n 1p "$tmp/alt")" = "wg-fw-anb1 " ] && [ "$(sed -n 2p "$tmp/alt")" = 0 ] && [ "$(sed -n 3p "$tmp/alt")" = 0 ]; echo $?) "Einzelverbindung als Verbindung 1 übernommen, wg-fw-anb und Tabelle 51821 abgebaut, Gerät weiter über den Anbieter"
ds status > "$tmp/dst2"
pruef $(grep -q 'piracy.txt' "$tmp/dst2"; echo $?) "Liste L8 beim Update ergänzt"
web familie.test / > "$tmp/s2"
pruef $(grep -q '>v1.4</span>' "$tmp/s2" && grep -q 'Ohne eigenes VPN' "$tmp/s2"; echo $?) "Startseite nach dem Update mit Fußleiste v1.4 und Anzeige"
pruef $(occ config:app:get theming familienwoelkchen_stand | grep -Eqx '[0-9a-f]{16}'; echo $?) "Erscheinungsbild von Nextcloud beim Update gesetzt"
apparmor_pruefen "v1.3 → v1.4"
integritaet "v1.3 → v1.4"
verweigert > "$tmp/v2"; sed 's/^/  /' "$tmp/v2" | head
pruef $([ ! -s "$tmp/v2" ]; echo $?) "v1.3 → v1.4: AppArmor hat nichts verweigert"
fi

echo
echo "Abnahme v1.4 (Teile $TEILE): $fails Fehler"
[ $fails = 0 ]
