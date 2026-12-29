# Abhängigkeiten von FamilienWölkchen

Stand: 29. Dezember 2026, Version v2.10.
Diese Liste erfasst jede direkte und transitive Abhängigkeit mit genauer Version,
Zweck, Herkunft und SPDX-Lizenz (SPEC.md Abschnitt 5.4). Die maschinenlesbare
Fassung ist die `sbom.json` jeder Freigabe; `release/go-licenses.json` ordnet jedem
einkompilierten Go-Modul seine Lizenz zu.

Die Auswahl beruht auf der Recherche in
[docs/s0/teilpaket-b.md](docs/s0/teilpaket-b.md) mit Begründungen und Quellen.
„Umgesetzt“ heißt: im aktuellen Code enthalten.

## Gesamtlizenz je ausgeliefertem Programm

| Programm | Bestandteile | Gesamtlizenz | Status |
|---|---|---|---|
| `familienwoelkchen` (Programmarchiv) | eigener Code, Go-Standardbibliothek und die einkompilierten Module unten; eingebettet die Browser-Werkzeuge der Startseite mit lamejs (LGPL-3.0, siehe unten), das Verschlüsselungsbündel der Tor-Freigaben (typage mit noble und scure, BSD-3-Clause und MIT, siehe unten), das Kartenprogramm von GPS (MapLibre GL JS und Protomaps-Stil, BSD-3-Clause und weitere, siehe unten), die öffentlichen Signaturschlüssel der Caddy- und der Prosody-APT-Quelle (Daten), die Prosody-Module `mod_fw_zaehler` (Tageszähler) und `mod_fw_geraete` (alte OMEMO-Geräte) (eigener Lua-Code, MIT), die deutsche Wortliste des Herausgebers und eigene Namenslisten für Testadressen (Daten, siehe unten) | **GPL-3.0-only für das Programm als Ganzes**, weil es AdGuard urlfilter (GPL-3.0) einkompiliert (Entscheidung des Herausgebers in S6, SPEC.md 5.4); der eigene Code bleibt MIT. Einkompiliert außerdem BSD-3-Clause, MIT, Apache-2.0, Unlicense und SQLite (gemeinfrei, SPDX `blessing`), alle mit GPL-3.0 verträglich; Lizenztexte und NOTICE-Dateien liegen als `THIRD_PARTY_NOTICES.txt` im Programmarchiv, die SBOM nennt für das Programm `GPL-3.0-only` | umgesetzt (GPL-3.0 seit S6) |
| `familienwoelkchen-install.sh` (Startskript) | eigener Code | MIT | umgesetzt |
| DNS-Filterdienst (Unterbefehl `dns-filter` von `familienwoelkchen`) | eigener Code, dnsproxy (Apache-2.0), urlfilter (GPL-3.0) | Teil des Programmarchivs, also GPL-3.0-only wie dieses | umgesetzt (S6) |
| Mail-Milter und Empfangsvermerk (Absenderkorrektur, DKIM, SPF, DMARC, LMTP zum Sammelpostfach, Unterbefehl von `familienwoelkchen`) | eigener Code, go-milter (BSD-2-Clause), go-msgauth (MIT), spf (MIT), go-smtp (MIT) | Teil des Programmarchivs, also GPL-3.0-only wie dieses | umgesetzt (S8) |
| Etherpad-Komponente (gebündelt je Architektur, `familienwoelkchen-vX.Y-etherpad-linux-amd64.tar.gz` und `…-etherpad-linux-arm64.tar.gz`) | Etherpad 3.5.0 (Apache-2.0) mit 377 npm-Paketen, je Architektur mit den nativen Paketen in deren Fassung (`rusty-store-kv-linux-x64-gnu` bzw. `rusty-store-kv-linux-arm64-gnu` für die Datenbank, `@esbuild/linux-x64` bzw. `@esbuild/linux-arm64`), darunter `languages4translatewiki` (GPL-2.0-or-later), und das eigene Plugin `ep_familienwoelkchen` (MIT) | GPL-3.0-or-later für die Komponente als Ganzes | umgesetzt (S5) |

## Einkompilierte Go-Module

Umgesetzt (in `familienwoelkchen` einkompiliert; Prüfsummen in `go.sum`, Lizenzzuordnung
in `release/go-licenses.json`, maschinenlesbar in der `sbom.json` jeder Freigabe;
Lizenz- und NOTICE-Texte aus dem Modulcache in `THIRD_PARTY_NOTICES.txt` des
Programmarchivs):

| Modul | Version | Zweck | Herkunft | SPDX-Lizenz |
|---|---|---|---|---|
| Go-Standardbibliothek (`stdlib`) | 1.27.5 | Laufzeit, JSON, tar/gzip, TLS, SHA-256, HTTP-Server, Vorlagen | https://go.dev/ (offizielle Toolchain, E-B5) | BSD-3-Clause |
| `github.com/miekg/dns` | v1.1.74 | DNS-Nachrichten der Vorprüfung (A/AAAA/CNAME, CAA, PTR, DNSSEC-Status) | https://proxy.golang.org/ | BSD-3-Clause |
| `golang.org/x/crypto` | v0.62.0 | ACME-Client (`acme`) der Vorprüfung; Argon2id (`argon2`) für Verwaltungspasswörter und Konten der Lernspiele; XChaCha20-Poly1305 (`chacha20poly1305`) für TOTP-Seeds | https://proxy.golang.org/ | BSD-3-Clause |
| `golang.org/x/net` | v0.65.0 | von `miekg/dns` genutzt (IPv4/IPv6-Socketoptionen); `publicsuffix` für die organisatorische Domain bei DMARC (S8) | https://proxy.golang.org/ | BSD-3-Clause |
| `golang.org/x/sys` | v0.51.0 | Terminal, `statfs`/`fallocate`, Systemaufrufe | https://proxy.golang.org/ | BSD-3-Clause |
| `github.com/pquerna/otp` | v1.5.0 | TOTP nach RFC 6238 (Codeerzeugung, otpauth-URI, QR-Bild); Pflegezustand in S2 geprüft: letzte Sicherheitskorrektur Dezember 2024, nicht archiviert, keine OSV-Meldung | https://proxy.golang.org/ | Apache-2.0 (mit NOTICE) |
| `github.com/boombuler/barcode` | v1.2.0 | QR-Code-Erzeugung für `pquerna/otp` (lokal, kein Fremddienst) | https://proxy.golang.org/ | MIT |
| `modernc.org/sqlite` | v1.64.0 | SQLite ohne cgo für Verwaltungs- und Ereignisdatenbanken | https://proxy.golang.org/ | BSD-3-Clause AND blessing (SQLite gemeinfrei) |
| `modernc.org/libc` | v1.83.5 | C-Laufzeit für `modernc.org/sqlite` (enthält Teile von musl, go-netdb, nixpkgs) | https://proxy.golang.org/ | BSD-3-Clause AND MIT |
| `modernc.org/mathutil` | v1.7.1 | von `modernc.org/libc` genutzt | https://proxy.golang.org/ | BSD-3-Clause |
| `modernc.org/memory` | v1.13.2 | Speicherverwaltung von `modernc.org/libc` | https://proxy.golang.org/ | BSD-3-Clause |
| `github.com/dustin/go-humanize` | v1.1.0 | von `modernc.org/libc` genutzt | https://proxy.golang.org/ | MIT |
| `github.com/google/uuid` | v1.6.0 | von `modernc.org/libc` genutzt | https://proxy.golang.org/ | BSD-3-Clause |
| `github.com/remyoudompheng/bigfft` | v0.0.0-20230129092748-24d4a6f8daec | von `modernc.org/mathutil` genutzt | https://proxy.golang.org/ | BSD-3-Clause |
| `filippo.io/age` | v1.4.0 | Verschlüsselung der Sicherungen (hybride Schlüssel mit ML-KEM-768 und X25519, dazu klassische X25519-Schlüssel; keine Plugins); in S3 geprüft: aktuelle Version, keine OSV-Meldung für v1.3.2 (die Meldung GHSA-32gq-x56h-299c zu Plugin-Namen betrifft ältere Versionen und Plugins, die FamilienWölkchen nicht verwendet) | https://proxy.golang.org/ | BSD-3-Clause |
| `filippo.io/hpke` | v0.4.0 | von `filippo.io/age` genutzt | https://proxy.golang.org/ | BSD-3-Clause |
| `github.com/AdguardTeam/dnsproxy` | v0.87.2 | DNS-Filter: Annahme der Anfragen aus dem Tunnel, Cache, DoH-Weiterleitung (S6) | https://proxy.golang.org/ | Apache-2.0 |
| `github.com/AdguardTeam/urlfilter` | v0.23.4 | DNS-Filter: Parser der Filterlisten; der Abgleich läuft in einer eigenen kompakten Tabelle (S6) | https://proxy.golang.org/ | GPL-3.0-only |
| `github.com/AdguardTeam/golibs` | v0.35.22 | von `dnsproxy` und `urlfilter` genutzt | https://proxy.golang.org/ | Unlicense |
| `github.com/AdguardTeam/dnscrypt` | v0.0.3 | von `dnsproxy` genutzt (DNSCrypt wird nicht verwendet) | https://proxy.golang.org/ | Unlicense |
| `github.com/ameshkov/dnsstamps` | v1.0.3 | von `dnsproxy` genutzt | https://proxy.golang.org/ | Unlicense |
| `github.com/bluele/gcache` | v0.0.2 | von `dnsproxy` genutzt (nur im QUIC-Server, den FamilienWölkchen nicht startet) | https://proxy.golang.org/ | MIT |
| `github.com/quic-go/quic-go` | v0.67.0 | von `dnsproxy` genutzt (HTTP/3, DoQ; FamilienWölkchen nutzt nur DoH über HTTP/2) | https://proxy.golang.org/ | MIT |
| `github.com/quic-go/qpack` | v0.6.0 | von `quic-go` genutzt | https://proxy.golang.org/ | MIT |
| `github.com/robfig/cron/v3` | v3.0.1 | von `golibs` genutzt (Zeitpläne) | https://proxy.golang.org/ | MIT |
| `golang.org/x/exp` | v0.0.0-20261221221335-b60be12c2001 | von `golibs` genutzt | https://proxy.golang.org/ | BSD-3-Clause |
| `golang.org/x/text` | v0.45.0 | Unicode-Normalisierung und Sortierung der Benutzernamen der Lernspiele; außerdem von `x/net` und `golibs` genutzt | https://proxy.golang.org/ | BSD-3-Clause |
| `gonum.org/v1/gonum` | v0.18.0 | von `dnsproxy` genutzt (gewichtete Upstreamwahl; hier ohne Wirkung, weil der DNS-Filter genau einen Upstream mit eigener fester Rangfolge übergibt) | https://proxy.golang.org/ | BSD-3-Clause |
| `github.com/c2h5oh/datasize` | v0.0.0-20231215233829-aa82cc1e6500 | von `dnsproxy` genutzt (Größenangaben) | https://proxy.golang.org/ | MIT |
| `golang.org/x/sync` | v0.25.0 | von `dnsproxy` genutzt (`singleflight`) | https://proxy.golang.org/ | BSD-3-Clause |
| `github.com/emersion/go-milter` | v0.5.1 | Milter-Protokoll zwischen Postfix und Maildienst (Absenderregeln, Basisprüfung; S8) | https://proxy.golang.org/ | BSD-2-Clause |
| `github.com/emersion/go-msgauth` | v0.7.3 | DKIM-Signatur und -Prüfung, DMARC-Einträge, Authentication-Results (S8) | https://proxy.golang.org/ | MIT |
| `github.com/emersion/go-message` | v0.18.2 | von `go-msgauth` genutzt (Kopfzeilen) | https://proxy.golang.org/ | MIT |
| `github.com/emersion/go-smtp` | v0.26.0 | LMTP zwischen Postfix, Maildienst und Dovecot für den Empfangsvermerk im Sammelpostfach (Server mit ORCPT, Client mit Antwort je Empfänger; v1.3) | https://proxy.golang.org/ | MIT |
| `github.com/emersion/go-sasl` | v0.0.0-20241020182733-b788ff22d5a6 | von `go-smtp` genutzt (SASL wird nicht angeboten) | https://proxy.golang.org/ | MIT |
| `blitiri.com.ar/go/spf` | v1.6.0 | SPF-Prüfung eingehender Mails nach RFC 7208 über den lokalen Resolver (S8) | https://proxy.golang.org/ | MIT |

Nur beim Bauen oder für Tests aufgelöst, nicht einkompiliert: `golang.org/x/mod`,
`golang.org/x/tools`, `golang.org/x/term`, `github.com/mattn/go-isatty` v0.0.24,
`github.com/ncruces/go-strftime` v1.3.0 (BSD-3-Clause bzw. MIT) sowie `c2sp.org/CCTV/age`
(nur Testvektoren der age-eigenen Tests, in `go.sum` verzeichnet).

Nicht übernommen: `golang.zx2c4.com/wireguard/wgctrl`. Der WireGuard-Adapter steuert die
Schnittstelle über `wg`, `ip`, `nft` und `conntrack` aus Debian (S6); das spart die
Netlink-Bibliotheken und hält die Rechte beim Konto `fw-wg`.

Diese Module verlangen Go 1.27.5 oder neuer. `go.mod` verlangt `go 1.27.5` und pinnt damit
die offizielle Toolchain `go1.27.5` (docs/s0/teilpaket-b.md, E-B5); `tools/test`,
`tools/release` und der Releasebuild verwenden genau diese Toolchain.

## Externe Komponenten auf dem Server

Versionen: Stand in den erlaubten Quellen am 12. Dezember 2026. „Rahmen“ nennt die
erlaubte Hauptversion und Mindestversion im Komponentenrahmen.

### Aus Debian (U2, APT-Archivsignatur)

Seit S1 installiert der Installer `nftables`, `unbound`, `dns-root-data` und `chrony`
(dazu `caddy` aus der Caddy-Quelle unten), seit S4 `mariadb-server`, `php8.4-fpm`,
`php8.4-cli` mit den Modulen `mysql`, `gd`, `curl`, `mbstring`, `xml`, `zip`, `intl`,
`bcmath`, `gmp`, `apcu` und `redis`, dazu `valkey-server` und `bzip2`, seit S6
`wireguard-tools` und `conntrack`, seit S7 `tor` (die Debian-Instanzen `tor.service`
und `tor@default.service` maskiert der Installer vorher), seit v2.0 `lua5.4` und
`lua-dbi-sqlite3` für XMPP (dazu `prosody` aus der Prosody-Quelle unten; dessen
`prosody.service` maskiert der Installer); die übrigen folgen mit ihren Stufen.

| Komponente (Pakete) | Version | Zweck | Rahmen | SPDX-Lizenz laut Debian-`copyright` |
|---|---|---|---|---|
| Postfix (`postfix`, `postfix-pcre`) | 3.10.13-0+deb13u1 | SMTP, Submission, TLS | 3, ab 3.10.13 | EPL-2.0 OR IPL-1.0 |
| Dovecot (`dovecot-core`, `dovecot-imapd`, `dovecot-lmtpd`; Abhängigkeit `dovecot-sieve`) | 1:2.4.1+dfsg1-6+deb13u7 | IMAP, LMTP-Zustellung, Kontingente, Anmeldeprüfung für Postfix | 2, ab 2.4.1 | LGPL-2.1 AND MIT, einzelne Dateien BSD-2-Clause, BSD-3-Clause, Apache-2.0, Unicode-DFS-2015, Beerware, Public Domain |
| Tor (`tor`) | 0.4.9.15-0+deb13u1 | Tor-Client für den Tor-Modus | 0, ab 0.4.9.15 | BSD-3-Clause (Tor) und weitere laut Debian-`copyright` |
| unbound (`unbound`) | 1.26.3-0+deb13u1 | lokaler validierender Resolver | 1, ab 1.26.3 | BSD-3-Clause und weitere BSD-artige Lizenzen, ISC |
| chrony (`chrony`) | 4.6.1-3+deb13u2 | Zeit mit NTS | 4, ab 4.6.1 | GPL-2.0-only |
| nftables (`nftables`) | 1.1.3-1 | Firewall | – | GPL-2.0-only |
| WireGuard-Werkzeuge (`wireguard-tools`) | 1.0.20210914-3 | Schnittstelle und Peers (`wg`); das Kernelmodul `wireguard` gehört zum Debian-Kernel | – | GPL-2.0-only |
| conntrack (`conntrack`) | 1:1.4.8-2 | Trennen bestehender Verbindungen bei Widerruf und Ablauf | – | GPL-2.0-or-later |
| MariaDB (`mariadb-server`) | 1:11.8.9+ds-0+deb13u1 | Nextcloud-Datenbank | 11, ab 11.8.9 | GPL-2.0-only und weitere |
| PHP (`php8.4-fpm` und Module) | 8.4.29-1~deb13u1 | Nextcloud-Laufzeit | 8, ab 8.4.29 | PHP-3.01 und weitere |
| APCu (`php-apcu`) | 5.1.24-1 | lokaler Nextcloud-Cache | – | PHP-3.01 |
| AppArmor (`apparmor`) | 4.1.0-1 | Zugriffskontrolle | – | GPL-2.0-only |
| Valkey (`valkey-server`) | 8.1.1+dfsg1-3+deb13u3 | Brute-Force- und Ratenbegrenzungsdaten von Nextcloud, nur im RAM | 8, ab 8.1.1 | BSD-3-Clause |
| PHP-Redis (`php8.4-redis`) | 6.2.0-1 | Anbindung von Nextcloud an Valkey | 6, ab 6.2.0 | PHP-3.01 |
| Lua (`lua5.4`) | 5.4.7-1+b2 | Laufzeit von Prosody | – | MIT |
| LuaDBI für SQLite (`lua-dbi-sqlite3`) | 0.7.4-1 | Datenbankanbindung von Prosody (mod_storage_sql) | – | MIT |
| Wurzeldaten für DNSSEC (`dns-root-data`) | 2025080400~deb13u1 | Vertrauensanker für unbound; bei `--no-install-recommends` ausdrücklich installieren | – | ICANN-Public (Daten) |

Nicht gewählt: OpenDKIM 2.11.0~beta2 und OpenDMARC 1.4.2 (Sendmail-Lizenz nicht
OSI-anerkannt), rspamd 3.12.1 (Inhaltsfilter), Caddy 2.6.2 und Node.js 20.19
(zu alt bzw. für Etherpad zu alt).

### Aus zusätzlichen APT-Quellen (U2, `signed-by`)

| Komponente | Version | Quelle | Signaturschlüssel (OpenPGP) | Rahmen | SPDX-Lizenz |
|---|---|---|---|---|---|
| Caddy (`caddy`) | 2.11.9 | `https://dl.cloudsmith.io/public/caddy/stable/deb/debian/` Suite `any-version`, Komponente `main` | `65760C51EDEA2017CEA2CA15155B6D79CA56EA34` | 2, ab 2.11.9 | Apache-2.0 |
| Prosody (`prosody`) | 13.0.9-1~trixie2 | `https://packages.prosody.im/debian/` Suite `trixie`, Komponente `main` (Archiv `stable`); APT-Pinning nur für `prosody`, alle anderen Pakete der Quelle gesperrt | `AD3B912769C5F962DCBA7956F7A37EB33D0B25D7` | 13, ab 13.0.9 | MIT |
| Node.js (`nodejs`) | 26.15.1 | `https://deb.nodesource.com/node_26.x/` Suite `nodistro`, Komponente `main` | `6F71F525282841EEDAF851B42F59B5F99B1BE0B4` | 26, ab 26.15.1 | MIT und weitere laut Node.js-`LICENSE` |

### Über Upstream-Verteilung (U2)

| Komponente | Version | Quelle | Prüfung | Rahmen | SPDX-Lizenz |
|---|---|---|---|---|---|
| Nextcloud-Server (mit `twofactor_totp` 17.1.0) | 35.0.4 | `https://download.nextcloud.com/server/releases/` | OpenPGP-Signatur, Schlüssel `28806A878AE423A28372792ED75899B9A724937A`, dazu Nextclouds Code-Integritätsprüfung | 35, ab 35.0.4 | AGPL-3.0-or-later |
| Nextcloud Notes | 6.1.2 | Nextcloud App Store | X.509-Codesignierung, Wurzel `FF038235477D48DB67DA20962958F7F9F0739B3C568AF49B7C6DAA0D9D410EA0` (SHA-256) | 6, ab 6.1.2 | AGPL-3.0-or-later |

### Gebündelte Fremdkomponenten (U1)

| Komponente | Version | Herkunft | SPDX-Lizenz | Anmerkung |
|---|---|---|---|---|
| Etherpad | 3.5.0 | https://github.com/ether/etherpad-lite/tree/v3.5.0 , Abhängigkeiten aus https://registry.npmjs.org/ laut `pnpm-lock.yaml` mit eigenen Overrides (`etherpad/abhaengigkeiten/`) | Apache-2.0; Komponente als Ganzes GPL-3.0-or-later | 377 installierte Paketversionen (linux-x64; die S0-Liste [docs/s0/etherpad-3.3.22-npm-lizenzen.json](docs/s0/etherpad-3.3.22-npm-lizenzen.json) enthält alle Plattformvarianten des Lockfiles). Die Overrides entfernen die ungenutzten Datenbanktreiber (Etherpad läuft mit SQLite über `rusty-store-kv`), `pac-proxy-agent` und die Pakete für DOCX-Export und HTML-Import (`html-to-docx`, `rehype`, `rehype-minify-whitespace`; beide Funktionen sind gesperrt) samt ihren Abhängigkeiten. Neue Versionen gegenüber v2.3: `cookies` 0.9.2, `dom-serializer` 3.2.0, `domutils` 4.1.2, `ip-address` 10.7.8, `koa` 3.3.1, `on-finished` 2.4.2, `seroval` 1.9.11, `tar` 8.2.3. OSV-Abgleich aller 377 Paketversionen am 29. Dezember 2026: kein Treffer. Die Overrides heben außerdem Pakete auf Versionen ohne bekannte Lücken an, siehe [docs/s8/etherpad-npm-luecken.md](docs/s8/etherpad-npm-luecken.md). Liste je Freigabe in `familienwoelkchen/npm-pakete.json` im Bündel und in der SBOM; Bau und Pin über `tools/release etherpad` und `release/etherpad.json`; Sicherheitsupdates nur über neue Freigaben |

### Eingebettete Browser-Werkzeuge (Startseite, „Sonstiges“)

Die Dateien liegen unverändert in `internal/sonstiges/werkzeuge`, sind in das
Programm eingebettet und werden unter `/werkzeuge/` ausgeliefert (SPEC.md 10.1).

| Bestandteil | Herkunft | SPDX-Lizenz | Anmerkung |
|---|---|---|---|
| AudioTeppich, CookieCollector, EinhornBall, Kfz-Kosten, Zählerstände (HTML/JavaScript) und `proxy.php` | Herausgeber | MIT | eigene Werke des Herausgebers |
| lamejs (in AudioTeppich, Skriptblock `lame-src`; Kodierer meldet LAME 3.98.4) | https://github.com/zhuker/lamejs | LGPL-3.0-only | unverändert eingebettet, austauschbar; Hinweis und LGPL-Text in `internal/sonstiges/lizenzen` und in `THIRD_PARTY_NOTICES.txt` des Programmarchivs |

### Lernspiele (`lernen.`)

Die Seiten liegen in `internal/lernen/web`, sind in das Programm eingebettet und
werden vom Dienst der Lernspiele unter `lernen.` ausgeliefert (SPEC.md 10.5); der
Dienst ersetzt darin nur Platzhalter für die Domain.

| Bestandteil | Herkunft | SPDX-Lizenz | Anmerkung |
|---|---|---|---|
| 1x1-Trainer und Erdkundig (HTML/JavaScript) mit Symbolen | Herausgeber | MIT | eigene Werke des Herausgebers; für Konten und Bestenlisten in v1.8 erweitert |
| Sperrliste der Benutzernamen (`internal/lernen/sperrliste.go`) | eigene Zusammenstellung | MIT | fest im Programm, keine externe Liste |

### Tor-Freigaben (`tor.` und Onion-Seiten)

Das Browserbündel `internal/tordateien/web/age.js` verschlüsselt und entschlüsselt
die Dateien der Tor-Freigaben im Browser (SPEC.md 10.6). Es ist in das Programm
eingebettet und wird unter `tor.` und auf jeder Onion-Seite ausgeliefert. Gebaut wird
es mit `tools/typage/bauen.sh` aus den festen Versionen in
`tools/typage/package-lock.json` (npm, ohne Installationsskripte, esbuild mit
`--legal-comments=eof`); der Bau ist reproduzierbar, `git diff` zeigt jede Änderung.
Die Lizenztexte liegen in `internal/tordateien/web/age-lizenzen.txt`, werden unter
`/age-lizenzen.txt` ausgeliefert und stehen in `THIRD_PARTY_NOTICES.txt` des
Programmarchivs. Die Pakete stehen als `pkg:npm/…` in der SBOM jeder Freigabe; der
Lückenabgleich (SPEC.md 18.5) prüft sie und ordnet sie den Tor-Freigaben zu. Ein neues
Paket im Lockfile hält die Freigabe an, bis seine Lizenz in `cmd/fw-release/typage.go`
geprüft eingetragen ist.

| Bestandteil | Version | Zweck | Herkunft | SPDX-Lizenz |
|---|---|---|---|---|
| typage (`age-encryption`) | 0.4.0 | age-Format mit scrypt-Passphrase im Browser | https://www.npmjs.com/package/age-encryption (https://github.com/FiloSottile/typage) | BSD-3-Clause |
| `@noble/ciphers` | 2.5.0 | ChaCha20-Poly1305 für typage | npm | MIT |
| `@noble/hashes` | 2.5.1 | scrypt, HKDF, HMAC, SHA-2 für typage | npm | MIT |
| `@noble/curves` | 2.5.2 | X25519 (für Passphrasen nicht genutzt, im Bündel enthalten) | npm | MIT |
| `@noble/post-quantum` | 0.8.1 | hybride Empfänger von typage (für Passphrasen nicht genutzt, im Bündel enthalten) | npm | MIT |
| `@scure/base` | 2.5.1 | Base64 und Bech32 für typage | npm | MIT |
| Bündelungswerkzeug esbuild | 0.28.2 | baut `age.js` (nur Entwicklung, nicht ausgeliefert) | npm | MIT |
| Seiten, Stil und Skripte der Onion-Seite und der Verwaltung unter `tor.` | – | eigene Werke | Herausgeber | MIT |

## Kartenprogramm von GPS

`internal/gps/web/karte.js`, `arbeiter.js` und `karte.css` zeichnen die Karte von GPS im
Browser (SPEC.md 10.8). Sie sind in das Programm eingebettet und werden nur unter `gps.`
ausgeliefert. Gebaut werden sie mit `tools/karte/bauen.sh` aus den festen Versionen in
`tools/karte/package-lock.json` (npm, ohne Installationsskripte); der Bau ist
reproduzierbar. Die Lizenztexte liegen in `internal/gps/web/lizenzen.txt`, werden unter
`/karte/lizenzen.txt` ausgeliefert und stehen in `THIRD_PARTY_NOTICES.txt`. SBOM,
Lückenabgleich und Lizenzprüfung wie beim Verschlüsselungsbündel. Die Tabelle nennt das
ganze Lockfile; nicht jedes Paket steckt am Ende im Bündel.

| Bestandteil | Version | Zweck | Herkunft | SPDX-Lizenz |
|---|---|---|---|---|
| `@protomaps/basemaps` | 5.7.2 | heller Kartenstil mit deutschen Namen | npm | BSD-3-Clause |
| `maplibre-gl` | 6.23.1 | zeichnet die Karte im Browser (WebGL 2) | npm | BSD-3-Clause |
| `@mapbox/jsonlint-lines-primitives` | 2.0.3 | von MapLibre GL JS genutzt | npm | MIT |
| `@mapbox/point-geometry` | 1.1.0 | von MapLibre GL JS genutzt | npm | ISC |
| `@mapbox/tiny-sdf` | 2.3.0 | von MapLibre GL JS genutzt | npm | BSD-2-Clause |
| `@mapbox/unitbezier` | 1.0.0 | von MapLibre GL JS genutzt | npm | BSD-2-Clause |
| `@mapbox/vector-tile` | 3.0.0 | von MapLibre GL JS genutzt | npm | BSD-3-Clause |
| `@maplibre/geojson-vt` | 7.1.1 | von MapLibre GL JS genutzt | npm | ISC |
| `@maplibre/maplibre-gl-style-spec` | 27.7.0 | von MapLibre GL JS genutzt | npm | ISC |
| `@maplibre/mlt` | 1.6.1 | von MapLibre GL JS genutzt | npm | (MIT OR Apache-2.0) |
| `@maplibre/vt-pbf` | 4.3.5 | von MapLibre GL JS genutzt | npm | MIT |
| `bidi-js` | 1.1.0 | von MapLibre GL JS genutzt | npm | MIT |
| `earcut` | 3.3.0 | von MapLibre GL JS genutzt | npm | ISC |
| `gl-matrix` | 3.4.4 | von MapLibre GL JS genutzt | npm | MIT |
| `json-stringify-pretty-compact` | 4.0.0 | von MapLibre GL JS genutzt | npm | MIT |
| `kdbush` | 4.1.0 | von MapLibre GL JS genutzt | npm | ISC |
| `minimist` | 1.2.8 | von MapLibre GL JS genutzt | npm | MIT |
| `murmurhash-js` | 1.0.0 | von MapLibre GL JS genutzt | npm | MIT |
| `pbf` | 5.2.1 | von MapLibre GL JS genutzt | npm | BSD-3-Clause |
| `potpack` | 2.1.0 | von MapLibre GL JS genutzt | npm | ISC |
| `protocol-buffers-schema` | 3.6.1 | von MapLibre GL JS genutzt | npm | MIT |
| `quickselect` | 3.0.0 | von MapLibre GL JS genutzt | npm | ISC |
| `require-from-string` | 2.0.2 | von MapLibre GL JS genutzt | npm | MIT |
| `tinyqueue` | 3.0.0 | von MapLibre GL JS genutzt | npm | ISC |
| `zustand` | 5.1.1 | von MapLibre GL JS genutzt | npm | MIT |
| Bündelungswerkzeug esbuild | 0.28.2 | baut die Dateien (nur Entwicklung, nicht ausgeliefert) | npm | MIT |
| `gps.js`, `gps.css`, Freigabeseite, PMTiles-Leser | – | eigene Werke | Herausgeber | MIT |

Die App [OwnTracks](https://github.com/owntracks/android) (EPL-1.0) gehört nicht zur
Auslieferung; die Familie installiert sie aus F-Droid.

## Kartendatei von GPS

`karte-deutschland.pmtiles` liegt als Zusatzdatei bei der Freigabe, die
`internal/gps/karte.json` nennt (dort auch Stand, Größe und SHA-256). Nur Server mit
gewähltem GPS laden sie. Erzeugt mit `tools/karte/karte-bauen.sh`.

| Daten | Herkunft | Lizenz | Zweck |
|---|---|---|---|
| Kartenkacheln Deutschland, Stand 25. Dezember 2026 | Tagesstand von <https://maps.protomaps.com/builds/> aus OpenStreetMap, mit `go-pmtiles` 1.31.2 (BSD-3-Clause) ausgeschnitten und mit `tools/karte/verkleinern` verkleinert | Open Database License (ODbL) 1.0, © OpenStreetMap-Mitwirkende | Karte von GPS |
| Grenzverlauf `tools/karte/deutschland.poly` | <https://download.geofabrik.de/europe/germany.poly>, aus OpenStreetMap | Open Database License (ODbL) 1.0, © OpenStreetMap-Mitwirkende | Zuschnitt der Karte |

## Eingebettete Daten

| Daten | Herkunft | Lizenz | Zweck | Status |
|---|---|---|---|---|
| Deutsche Wortliste `german_words.shortlist.wordlist` (7.776 Wörter, `internal/testadressen/daten/wortliste.txt`) | eigenes Repository des Herausgebers, <https://github.com/diplomendstadium/wortlisten> (Stand 3. Dezember 2026) | vom Herausgeber zur Verwendung bereitgestellt; im Programm unter MIT wie der eigene Code (das Quellrepository nennt noch keine Lizenz) | Passphrasen der Testadressen (SPEC.md 15.7) und Passwortvorschläge der Tor-Freigaben (SPEC.md 10.6) | umgesetzt |
| Vor- und Nachnamenlisten (`internal/testadressen/daten/`) | eigene Zusammenstellung häufiger deutscher Namen | MIT | Adressen der Testadressen | umgesetzt |

## Daten von Dritten (nicht weiterverteilt)

Die Instanz lädt diese Daten selbst; FamilienWölkchen liefert sie nicht aus.

| Daten | Quelle | Datenlizenz / Nutzungsbedingungen |
|---|---|---|
| Filterliste L1 | StevenBlack/hosts `alternates/porn` | MIT; enthaltene Quellen u. a. CC BY 3.0, CC BY-SA 4.0, CC BY-NC-SA 4.0, CC BY 4.0 und eigene Bedingungen |
| Filterliste L2 | HaGeZi Multi NORMAL | GPL-3.0 |
| Filterliste L3 | AdAway | CC BY 3.0 |
| Filterlisten L4, L5 | OISD nsfw, small | GPL-3.0 |
| Filterliste L6 | Block List Project porn | Unlicense |
| Filterliste L7 | Block List Project torrent | Unlicense |
| Mail-Sperrliste | Spamhaus ZEN | DNSBL Fair Use Policy: kostenlos für nicht-kommerzielle Nutzung, Abfrage über eigenen rekursiven Resolver |
| Testdatei der Geschwindigkeitsmessung (VPN-Anbieter, ab fünf Verbindungen) | Cloudflare `speed.cloudflare.com/__down` | Öffentlicher Speedtest-Dienst; je Messung höchstens 25 MB, nur durch den Tunnel des Anbieters, Inhalt wird verworfen (SPEC.md 12.5) |

## Laufzeitwerkzeuge auf dem Server

Diese Programme werden nicht mit FamilienWölkchen ausgeliefert, sondern als
Debian-Pakete über APT aus trixie bezogen (U2, SPEC.md Abschnitt 18.3). Ihre Lizenzen sind hier nur zur Information angegeben.

| Paket | Zweck | Bezugsweg | SPDX-Lizenz |
|---|---|---|---|
| `openssh-client` (`ssh-keygen`) | SSHSIG-Prüfung von Manifest und Startskript | Debian trixie, APT-Archivsignatur | SSH-OpenSSH AND BSD-2-Clause AND BSD-3-Clause und weitere BSD-artige Lizenzen (laut `/usr/share/doc/openssh-client/copyright`) |
| `coreutils` (`sha256sum`, `wc`, `mktemp`) | Prüfung der Nutzlast im Startskript | Debian trixie, APT-Archivsignatur | GPL-3.0-or-later (Programme) |
| `tar`, `gzip` | Entpacken des geprüften Programmarchivs | Debian trixie, APT-Archivsignatur | GPL-3.0-or-later |
| `sqv` 1.3.0 (Sequoia, Abhängigkeit von `apt`) | OpenPGP-Prüfung des Nextcloud-Serverarchivs gegen den mitgelieferten Schlüssel | Debian trixie, APT-Archivsignatur | LGPL-2.0-or-later |
| `bzip2`, `util-linux` (`fallocate`, `losetup`), `e2fsprogs` (`mkfs.ext4`, `resize2fs`) | Entpacken des Nextcloud-Archivs; vorab belegtes Nextcloud-Volume | Debian trixie, APT-Archivsignatur | bzip2-1.0.6; GPL-2.0-or-later und weitere |

## Entwicklungs- und Releasewerkzeuge (nur Signierrechner/Entwicklung)

| Werkzeug | Geprüfte Version | Zweck | SPDX-Lizenz |
|---|---|---|---|
| Go (offizielle Toolchain über `GOTOOLCHAIN`, Prüfsummendatenbank) | go1.27.5 | reproduzierbarer Build | BSD-3-Clause |
| OpenSSH (`ssh-keygen`) | OpenSSH_10.0p2 Debian-7+deb13u4 | Signieren und Prüfen (SSHSIG) | SSH-OpenSSH und BSD-artige Lizenzen |
| Git | 2.47.3 | Quellarchiv, signierter Tag | GPL-2.0-only |
| GitHub CLI `gh` | beim Herausgeber zu ergänzen | Draft-Upload und `verify-published` | MIT |
| Python 3 mit PyYAML (`tools/npm-lizenzen.py`) | Python 3.13, PyYAML 6.0.2 | Lizenzinventar aus `pnpm-lock.yaml` | PSF-2.0, MIT |

## Komponentenrahmen und Bezugswege

Der Komponentenrahmen (`release/component-frame.json`, SPEC.md Abschnitt 18.1)
enthält die Debian-Quellen, die zusätzlichen APT-Quellen und Downloads aus den
Tabellen oben sowie die Komponenten mit erlaubter Hauptversion und Mindestversion.
Debian-Pakete lädt der Server von den Hauptservern `https://deb.debian.org/debian/` und
`https://security.debian.org/debian-security/`; Installation, Updates und Wartungslauf
ersetzen damit den Spiegel des Serveranbieters (SPEC.md Abschnitt 18.3).

| Quelle | Kennung im Rahmen | Signaturschlüssel | Herkunft der Fingerprints |
|---|---|---|---|
| Debian trixie, trixie-updates, trixie-security | `debian` | `04B54C3CDCA79751B16BC6B5225629DF75B188BD` (Automatic Signing Key 13/trixie), `5E04A1E3223A19A20706E20F9904613D4CCE68C6` (Security Archive Automatic Signing Key 13/trixie), `41587F7DB8C774BCCF131416762F67A0B2C39DE4` (Stable Release Key 13/trixie) | Paket `debian-archive-keyring` 2025.1 auf Debian 13, ausgelesen mit `gpg --show-keys` am 30. November 2026 |
| Caddy-APT-Quelle | `caddy` | `65760C51EDEA2017CEA2CA15155B6D79CA56EA34` | https://dl.cloudsmith.io/public/caddy/stable/gpg.key am 30. November 2026; `InRelease` mit `gpgv` geprüft; der öffentliche Schlüssel ist seit S1 im signierten Programm eingebettet (`internal/install/vorlagen/caddy-archive-keyring.asc`), ein Test prüft seinen Fingerprint gegen den Rahmen |
| Prosody-APT-Quelle | `prosody` | `AD3B912769C5F962DCBA7956F7A37EB33D0B25D7` (RSA 3072) | https://prosody.im/files/prosody-debian-packages.key am 16. Dezember 2026; die Datei enthält zusätzlich den alten DSA-Schlüssel `107D65A0A148C237FDF00AB47393D7E674D9DBB5`, der nicht übernommen wird; `InRelease` der Suite `trixie` mit `gpg` gegen den RSA-Schlüssel geprüft; nur dieser Schlüssel ist im Programm eingebettet (`internal/install/vorlagen/prosody-archive-keyring.asc`), ein Test prüft seinen Fingerprint gegen den Rahmen |
| NodeSource-APT-Quelle (Node 26) | `nodesource` | `6F71F525282841EEDAF851B42F59B5F99B1BE0B4` | https://deb.nodesource.com/gpgkey/nodesource-repo.gpg.key am 30. November 2026; `InRelease` mit `gpgv` geprüft |
| Nextcloud-Server | `nextcloud-server` | `28806A878AE423A28372792ED75899B9A724937A` (OpenPGP) | https://nextcloud.com/nextcloud.asc am 30. November 2026; Aussteller der Signatur von 35.0.3 |
| Nextcloud-Apps | `nextcloud-apps` | `FF038235477D48DB67DA20962958F7F9F0739B3C568AF49B7C6DAA0D9D410EA0` (SHA-256 des X.509-Wurzelzertifikats) | `resources/codesigning/root.crt` im Nextcloud-Tag v35.0.3 |

Vor der ersten signierten Freigabe gleicht der Herausgeber die zusätzlichen
Fingerprints über einen zweiten, unabhängigen Weg ab.
