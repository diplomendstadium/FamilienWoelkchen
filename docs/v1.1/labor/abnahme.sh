#!/bin/sh
# v1.1-Abnahme auf lokalen Labor-VMs mit Testbuilds (kein Produktcode, nichts
# wird veröffentlicht): Hoster-Schutz (Gastagent entfernt, cloud-init aus),
# Startseite mit Quelltext-Link und „Sonstiges“, Werkzeuge byte-genau und mit
# eigener CSP, Podcast-Proxy nur aus dem VPN, Integritätsprüfung (sauber nach
# Installation und Update, Befunde nach simuliertem Einbruch), Meldung eines
# unerwarteten Neustarts, Selbsttest, Postfachwarnungen (über 50 Prozent per
# LMTP, volles Postfach am Kontingent vorbei) und Update v1.1 → v1.2.
# Voraussetzung wie docs/v1.1/labor/README.md.
# Aufruf: abnahme.sh FREIGABE_V1.1 FREIGABE_V1.2_TEST
# OHNE_INSTALLATION=1 nutzt die laufende, mit v1.1 installierte Ziel-VM.
# Warnmails gehen erst ab 08:00 Uhr (Europe/Berlin) hinaus; läuft die Abnahme
# früher, prüft sie, dass keine hinausgeht. NUR_WARNMAILS=1 prüft danach auf
# der laufenden Ziel-VM nur noch die Warnmails (ab 08:00 Uhr).
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$here/../../..
V=$root/docs/s1/labor/vm.sh
S3=$root/docs/s3/labor
L6=$root/docs/s6/labor
L=${FW_LABOR:-$HOME/.cache/fw-labor}
rel=$1; rel2=$2; z=v11-ziel; n=s1-netz
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
fails=0
pruef() { if [ "$1" = 0 ]; then echo "OK      $2"; else echo "FEHLER  $2"; fails=$((fails+1)); fi; }
innen() { "$V" ssh "$z" "$@"; }
aussen() { "$V" ssh "$n" "$@"; }
br() { innen "sudo familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"$1\",\"args\":${2:-{\}}}'"; }
ms() { innen "sudo python3 /home/labor/sock.py mail $1 '${2:-{\}}'"; }
vs() { innen "sudo python3 /home/labor/sock.py vpn $1 '${2:-{\}}'"; }
feld() { python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print($1)"; }
offen() { br ereignisse.liste | python3 -c "import json,sys; print(' '.join(sorted(r['code']+'/'+r.get('param','') for r in json.load(sys.stdin)['daten'] if not r.get('behoben'))))"; }
version() { innen 'sudo familienwoelkchen status' | sed -n 's/^Installierte Freigabe: \(v[0-9.]*\).*/\1/p'; }
bis() { ende=$(($(date +%s) + $1)); while :; do eval "$2" >/dev/null 2>&1 && return 0; [ "$(date +%s)" -lt $ende ] || return 1; sleep 5; done; }
# web PFAD [curl-Optionen]: Abruf von außen (Labornetz), Ausgabe Status und Körper
web() { p=$1; shift; aussen "curl -s -m 30 --cacert /home/labor/pebble.pem --resolve familie.test:443:198.51.100.10 $* 'https://familie.test$p'"; }

if [ "${NUR_WARNMAILS:-}" != 1 ]; then
if [ "${OHNE_INSTALLATION:-}" != 1 ]; then
	echo "== Frische Ziel-VM mit QEMU-Gastagent, Installation v1.1"
	# Pebble erzeugt bei jedem Start eine neue Wurzel: Laborprofil immer frisch.
	"$root/docs/s1/labor/labor-profil.sh" "$n" "$L/s2/testlabor.json" >/dev/null
	"$V" rm "$z" 2>/dev/null; "$V" start "$z" 4096 2250 40 198.51.100.10 | tail -1
	innen 'sudo apt-get update -q >/dev/null 2>&1; sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -q qemu-guest-agent >/dev/null 2>&1'
	"$S3/installieren.sh" "$z" "$rel" 1 -- --domain familie.test --ipv6 nein | tail -1
fi
pruef $([ "$(innen cat /home/labor/install-1.log.rc)" = 0 ] && [ "$(version)" = v1.1 ]; echo $?) "Installation v1.1: Exitcode 0"
[ $fails = 0 ] || { innen 'grep -a -v "^{" /home/labor/install-1.log | tail -8'; echo "Abnahme v1.1: abgebrochen (Installation)"; exit 1; }
python3 -c "import json; print(json.load(open('$L/s2/testlabor.json'))['zertifikat_ca_pem'])" > "$tmp/pebble.pem"
"$V" scp "$n" "$tmp/pebble.pem" vm:/home/labor/pebble.pem
sed 's|^pfad = {|pfad = {"mail": "/run/familienwoelkchen-maild/mail.sock", |' "$L6/sock.py" > "$tmp/sock.py"
"$V" scp "$z" "$tmp/sock.py" vm:/home/labor/sock.py
"$V" scp "$z" "$S3/profil-setzen.py" vm:/home/labor/profil-setzen.py
"$V" scp "$n" "$L6/geraet.sh" vm:/home/labor/geraet.sh

echo "== Hoster-Schutz"
innen 'dpkg-query -W -f "\${db:Status-Abbrev}\n" qemu-guest-agent 2>/dev/null | cut -c1-2; systemctl is-enabled qemu-guest-agent.service 2>&1; test -f /etc/cloud/cloud-init.disabled && echo cloud-init-aus' > "$tmp/h"; sed 's/^/  /' "$tmp/h"
pruef $(! grep -q '^ii' "$tmp/h" && grep -qx masked "$tmp/h" && grep -qx cloud-init-aus "$tmp/h"; echo $?) "Gastagent entfernt und maskiert, cloud-init abgeschaltet"

echo "== Startseite, Sonstiges und Werkzeuge (von außen)"
web / > "$tmp/start"
pruef $(grep -q 'Quelltext/GitHub' "$tmp/start" && grep -q 'href="/sonstiges/"' "$tmp/start" && ! grep -q 'Private Verwaltung' "$tmp/start"; echo $?) "Startseite: Quelltext-Link, Sonstiges, ohne gestrichenen Satz"
web /sonstiges/ > "$tmp/sonst"
ok=0; for w in AudioTeppich EinhornBall 1x1-Trainer Erdkundig "Zählerstände" "über das eigene VPN"; do grep -q "$w" "$tmp/sonst" || ok=1; done
pruef $ok "Sonstiges: fünf Werkzeuge, VPN-Hinweis bei AudioTeppich"
ok=0; for f in AudioTeppich.html einhornball.html einmaleins.html erdkundig.html Zaehlerstaende.html; do
	soll=$(sha256sum "$root/internal/sonstiges/werkzeuge/$f" | cut -d' ' -f1)
	ist=$(web "/werkzeuge/$f" | sha256sum | cut -d' ' -f1)
	[ "$soll" = "$ist" ] || { echo "  $f weicht ab"; ok=1; }
done
pruef $ok "Werkzeuge byte-genau wie geliefert"
web /werkzeuge/AudioTeppich.html "-o /dev/null -D -" | tr -d '\r' | grep -i '^content-security-policy' > "$tmp/csp1"
web / "-o /dev/null -D -" | tr -d '\r' | grep -i '^content-security-policy' > "$tmp/csp0"
pruef $(grep -q "'unsafe-eval'" "$tmp/csp1" && grep -q "frame-ancestors 'none'" "$tmp/csp1" && ! grep -q "unsafe" "$tmp/csp0"; echo $?) "eigene CSP nur unter /werkzeuge/; Startseite bleibt streng"
pruef $([ "$(web /werkzeuge/gibtsnicht.php "-o /dev/null -w '%{http_code}'")" = 404 ]; echo $?) "andere PHP-Dateien: 404"
web '/werkzeuge/proxy.php?url=https://deb.debian.org/debian/README' "-w '\n%{http_code}'" > "$tmp/p0"
pruef $(tail -1 "$tmp/p0" | grep -qx 403 && grep -q 'eigene VPN' "$tmp/p0" && ! grep -q '<?php' "$tmp/p0"; echo $?) "Podcast-Proxy von außen: 403 mit Hinweis, kein Quelltext"

echo "== Podcast-Proxy aus dem VPN"
vs geraete | python3 -c "import json,sys; [print(g['id']) for g in json.load(sys.stdin)['daten']]" | while read -r id; do vs loeschen "{\"id\":\"$id\"}" > /dev/null; done
aussen 'sudo sh /home/labor/geraet.sh ab a' >/dev/null 2>&1
pub=$(aussen "umask 077; wg genkey > /home/labor/a.key; wg pubkey < /home/labor/a.key")
vs anlegen "{\"name\":\"Labor a\",\"public_key\":\"$pub\",\"ablauf\":0}" | python3 -c "import json,sys; open('$tmp/a.conf','w').write(json.load(sys.stdin)['daten']['konfig'])"
"$V" scp "$n" "$tmp/a.conf" vm:/home/labor/a.conf
aussen "sudo sh -c 'sed -i \"s|<PRIVATER_SCHLUESSEL>|\$(cat /home/labor/a.key)|\" /home/labor/a.conf; sh /home/labor/geraet.sh auf a /home/labor/a.conf'" >/dev/null
aussen "sudo ip netns exec a curl -s -m 60 --cacert /home/labor/pebble.pem --resolve familie.test:443:198.51.100.10 -w '\n%{http_code}' 'https://familie.test/werkzeuge/proxy.php?url=https://deb.debian.org/debian/README'" > "$tmp/p1"
tail -1 "$tmp/p1" | sed 's/^/  Status /'; echo
pruef $(tail -1 "$tmp/p1" | grep -qx 200 && grep -qi debian "$tmp/p1"; echo $?) "Proxy aus dem VPN holt eine Datei durch"
aussen "sudo ip netns exec a curl -s -m 30 --cacert /home/labor/pebble.pem --resolve familie.test:443:198.51.100.10 -o /dev/null -w '%{http_code}' 'https://familie.test/werkzeuge/proxy.php?url=http://10.218.0.1/'" > "$tmp/p2"
pruef $(grep -qx 403 "$tmp/p2" || grep -qx 400 "$tmp/p2"; echo $?) "Proxy verweigert Ziele im eigenen Netz ($(cat "$tmp/p2"))"
innen "systemctl is-active familienwoelkchen-podcast.service; ps -o user= -C php-fpm8.4 | sort -u | tr '\n' ' '" > "$tmp/pp"; sed 's/^/  /' "$tmp/pp"; echo
pruef $(grep -qx active "$tmp/pp" && grep -q fw-podcast "$tmp/pp"; echo $?) "eigener PHP-Pool läuft als fw-podcast"

echo "== Integritätsprüfung nach der Installation"
innen 'sudo familienwoelkchen integritaet' > "$tmp/i0" 2>&1; rc=$?; sed 's/^/  /' "$tmp/i0" | head -20
pruef $([ $rc = 0 ] && grep -q 'Keine Auffälligkeiten' "$tmp/i0"; echo $?) "frische Installation: keine Befunde"
innen "sudo sh -c 'cp /usr/bin/id /var/tmp/.hilfe && chmod u+s /var/tmp/.hilfe; useradd -M -o -u 0 -s /usr/sbin/nologin toor; echo \"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFremderSchluesselNurLabor fremd\" >> /root/.ssh/authorized_keys'"
innen 'sudo familienwoelkchen integritaet' > "$tmp/i1" 2>&1; rc=$?; sed 's/^/  /' "$tmp/i1" | head -20
pruef $([ $rc = 3 ] && grep -q 'SUID.*/var/tmp/.hilfe' "$tmp/i1" && grep -q 'UID0.*toor' "$tmp/i1" && grep -q 'AENDERUNG (ssh).*/root/.ssh/authorized_keys' "$tmp/i1"; echo $?) "simulierter Einbruch: SUID, zweites Root-Konto, fremder Schlüssel"
offen > "$tmp/o1"
pruef $(grep -q INTEGRITAET_SUID "$tmp/o1" && grep -q INTEGRITAET_UID0 "$tmp/o1" && grep -q 'INTEGRITAET_AENDERUNG/ssh' "$tmp/o1"; echo $?) "Sicherheitsereignisse offen"
innen "sudo sh -c 'rm -f /var/tmp/.hilfe; userdel -f toor; sed -i \"/FremderSchluessel/d\" /root/.ssh/authorized_keys'"
innen 'sudo familienwoelkchen integritaet' > "$tmp/i2" 2>&1
offen > "$tmp/o2"
pruef $(! grep -q INTEGRITAET_SUID "$tmp/o2" && ! grep -q INTEGRITAET_UID0 "$tmp/o2"; echo $?) "nach Bereinigung: feste Befunde von selbst behoben"

echo "== Selbsttest"
innen 'sudo familienwoelkchen selbsttest' > "$tmp/st" 2>&1
grep -A1 -e 'Gastagent' -e 'Podcast' "$tmp/st" | sed 's/^/  /'
pruef $(grep -q '^\[in Ordnung\] System – Kein Zugriff des Hosters' "$tmp/st" && ! grep -q 'Podcast-Abruf der Werkzeuge' "$tmp/st"; echo $?) "Selbsttest: Hoster-Schutz in Ordnung, Podcast-Dienst nicht gemeldet"

echo "== Unerwarteter Neustart"
pruef $(! offen | grep -q SYSTEM_NEUSTART_UNERWARTET; echo $?) "vor dem Neustart keine Meldung"
innen 'sudo systemctl reboot' >/dev/null 2>&1; sleep 20
bis 300 "innen true"
bis 240 "offen | grep -q SYSTEM_NEUSTART_UNERWARTET"
pruef $(offen | grep -q SYSTEM_NEUSTART_UNERWARTET; echo $?) "Neustart ohne Update wird gemeldet"

echo "== Postfächer für die Warnmails anlegen und füllen"
did=$(ms uebersicht | feld "[x['id'] for x in d['domains'] if x['name']=='familie.test'][0]" 2>/dev/null)
[ -n "$did" ] || did=$(ms domain.anlegen '{"name":"familie.test"}' | feld "d['id']")
for x in halb voll; do
	aid=$(ms alias.anlegen "{\"domain_id\":$did,\"lokalteil\":\"warn-$x\"}" | feld "d['id']")
	ms postfach.anlegen "{\"alias_id\":$aid,\"kontingent\":10000000,\"grenze\":10}" | feld "d['login']" > "$tmp/login-$x"
done
lh=$(cat "$tmp/login-halb"); lv=$(cat "$tmp/login-voll"); echo "  $lh, $lv"
innen "sudo sh -c 'i=0; while [ \$i -lt 6 ]; do (printf \"Subject: Fuellung \$i\r\n\r\n\"; head -c 700000 /dev/urandom | base64) | doveadm save -u $lh || exit 1; i=\$((i+1)); done; i=0; while [ \$i -lt 40 ]; do (printf \"Subject: Fuellung \$i\r\n\r\n\"; head -c 700000 /dev/urandom | base64) | doveadm save -u $lv 2>/dev/null || break; i=\$((i+1)); done; doveadm quota get -u $lh; doveadm quota get -u $lv'" | sed 's/^/  /'

echo "== Update auf v1.2 (Testbuild mit Updatepfad)"
aussen 'rm -rf /home/labor/freigaben && mkdir -p /home/labor/freigaben/v1.2'
for f in "$rel2"/*; do case $(basename "$f") in allowed_signers.*) continue ;; esac; "$V" scp "$n" "$f" vm:/home/labor/freigaben/v1.2/; done
aussen "printf '{\"tags\":[\"v1.2\"]}' > /home/labor/freigaben/freigaben.json; sudo systemctl stop fw-freigaben 2>/dev/null; sudo systemd-run --unit=fw-freigaben --collect -p User=labor python3 -m http.server 8080 --bind 198.51.100.2 --directory /home/labor/freigaben >/dev/null"
innen "sudo python3 -I /home/labor/profil-setzen.py freigabe_quelle '\"http://198.51.100.2:8080/\"'"
sleep 3
innen "sudo script -qec 'familienwoelkchen update' /dev/null" > "$tmp/u" 2>&1; rc=$?; tail -3 "$tmp/u" | sed 's/^/  /'
pruef $([ $rc = 0 ] && [ "$(version)" = v1.2 ]; echo $?) "Update auf v1.2"
innen 'sudo familienwoelkchen integritaet' > "$tmp/i3" 2>&1; rc=$?; sed 's/^/  /' "$tmp/i3" | head -20
pruef $([ $rc = 0 ] && grep -q 'Keine Auffälligkeiten' "$tmp/i3"; echo $?) "nach dem Update: keine Befunde (Ausgangslage erneuert)"
pruef $(! offen | grep -q INTEGRITAET_FREIGABE; echo $?) "installierte Freigabe entspricht dem signierten Manifest"

fi # NUR_WARNMAILS

echo "== Postfachwarnungen (erste Prüfung drei Minuten nach dem Start des Maildienstes)"
lh=${lh:-warn-halb@familie.test}; lv=${lv:-warn-voll@familie.test}
anzahl() { innen "sudo doveadm search -u $1 mailbox INBOX header subject '$2' | wc -l"; }
minuten=$(( $(TZ=Europe/Berlin date +%-H) * 60 + $(TZ=Europe/Berlin date +%-M) ))
if [ $minuten -lt $((7 * 60 + 50)) ]; then
	innen 'sudo systemctl restart familienwoelkchen-maild.service'; sleep 230
	pruef $([ "$(anzahl $lh Prozent)" = 0 ] && [ "$(anzahl $lv 'fast voll')" = 0 ]; echo $?) "vor 08:00 Uhr (Europe/Berlin) keine Warnmail, obwohl fällig"
	echo "OFFEN   Warnmails selbst: ab 08:00 Uhr mit NUR_WARNMAILS=1 prüfen"
	echo
	echo "Abnahme v1.1: $fails Fehler (Warnmails offen)"
	[ $fails = 0 ]; exit
fi
[ $minuten -ge $((8 * 60)) ] || sleep $(( (8 * 60 - minuten) * 60 ))
innen 'sudo systemctl restart familienwoelkchen-maild.service'
bis 420 "innen \"sudo doveadm search -u $lh mailbox INBOX header subject Prozent\" | grep -q ."
innen "sudo doveadm fetch -u $lh 'hdr.subject body' mailbox INBOX header subject Prozent" | python3 -c "import quopri,sys; sys.stdout.write(quopri.decodestring(sys.stdin.buffer.read()).decode('utf-8','replace'))" > "$tmp/w1"; grep -i -e '^hdr.subject' -e 'Belegt:' -e 'Gespeicherte Mails' -e 'Obergrenze' "$tmp/w1" | sed 's/^/  /'
pruef $(grep -q 'Dein Postfach ist zu [5-9][0-9] Prozent belegt' "$tmp/w1" && grep -q 'Gespeicherte Mails: 6' "$tmp/w1" && grep -q 'Obergrenze dieses Postfachs: 10 MB' "$tmp/w1" && grep -q 'Was passiert, wenn das Postfach voll ist' "$tmp/w1"; echo $?) "über 50 Prozent: Warnmail mit Belegung, Mailzahl, Obergrenze und Erklärung"
bis 120 "innen \"sudo doveadm search -u $lv mailbox INBOX header subject 'fast voll'\" | grep -q ."
innen "sudo doveadm fetch -u $lv 'hdr.subject' mailbox INBOX header subject 'fast voll'" > "$tmp/w2"; sed 's/^/  /' "$tmp/w2"
pruef $(grep -q 'fast voll' "$tmp/w2"; echo $?) "volles Postfach: Warnmail am Kontingent vorbei abgelegt"
innen "sudo doveadm search -u $lh mailbox INBOX header subject Prozent | wc -l" > "$tmp/n1"
innen 'sudo systemctl restart familienwoelkchen-maild.service'; sleep 230
innen "sudo doveadm search -u $lh mailbox INBOX header subject Prozent | wc -l" > "$tmp/n2"
pruef $([ "$(cat "$tmp/n1")" = 1 ] && [ "$(cat "$tmp/n2")" = 1 ]; echo $?) "monatliche Warnung kein zweites Mal (auch nach Neustart des Maildienstes)"

echo
echo "Abnahme v1.1: $fails Fehler"
[ $fails = 0 ]
