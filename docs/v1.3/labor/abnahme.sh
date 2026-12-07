#!/bin/sh
# v1.3-Abnahme auf lokalen Labor-VMs mit Testbuilds (kein Produktcode, nichts
# wird veröffentlicht). Voraussetzung und Aufbau: docs/v1.3/labor/README.md.
# Aufruf: abnahme.sh FREIGABE_V1.3 FREIGABE_V1.4 FREIGABE_V1.2
#   v1.4 ist ein reiner Labor-Testbuild desselben Codes; er dient als höhere
#   Freigabe für das Update aus dem Adminweg (Wartungsseite, T48).
# TEILE="1 A 2" wählt Teile:
#   1  frische Installation v1.3: Werkzeuge als PWA, Impressum,
#      Empfangsvermerk, DNS-Cache bei „DNS jetzt prüfen“, VPN, Integrität;
#      Update v1.3 → v1.4 über den Job des Adminbereichs mit Beobachtung der
#      Adminadresse
#   A  Ausgang über einen VPN-Anbieter (T47) auf der Instanz aus Teil 1 mit
#      einer zweiten VM als Anbieter
#   2  v1.2 → v1.3 im Terminal
# Uhrzeiten und Fristen werden nicht abgewartet (SPEC.md 22.4).
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$here/../../..
V=$root/docs/s1/labor/vm.sh
S3=$root/docs/s3/labor
L6=$root/docs/s6/labor
L=${FW_LABOR:-$HOME/.cache/fw-labor}
rel13=$1; rel14=$2; rel12=$3; z=v13-ziel; n=s1-netz; anb=v13-anb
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
feld() { python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print($1)"; }
offen() { br ereignisse.liste | python3 -c "import json,sys; print(' '.join(sorted(r['code']+'/'+r.get('param','') for r in json.load(sys.stdin)['daten'] if not r.get('behoben'))))"; }
version() { innen 'sudo familienwoelkchen status' | sed -n 's/^Installierte Freigabe: \(v[0-9.]*\).*/\1/p'; }
bis() { ende=$(($(date +%s) + $1)); while :; do eval "$2" >/dev/null 2>&1 && return 0; [ "$(date +%s)" -lt $ende ] || return 1; sleep 5; done; }
web() { h=$1; p=$2; shift 2; aussen "curl -s -m 30 --cacert /home/labor/pebble.pem --resolve $h:443:198.51.100.10 $* 'https://$h$p'"; }
ns() { g=$1; shift; aussen "sudo ip netns exec $g $*"; }

"$root/docs/s1/labor/labor-profil.sh" "$n" "$L/s2/testlabor.json" >/dev/null
python3 -c "import json; print(json.load(open('$L/s2/testlabor.json'))['zertifikat_ca_pem'])" > "$tmp/pebble.pem"
"$V" scp "$n" "$tmp/pebble.pem" vm:/home/labor/pebble.pem
for f in echo.py beobachten.sh zone-mail.sh; do "$V" scp "$n" "$here/$f" "vm:/home/labor/$f"; done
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
	for f in txt.py mail-senden.py seite.sh; do "$V" scp "$z" "$here/$f" "vm:/home/labor/$f"; done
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

if echo " $TEILE " | grep -q ' 1 '; then
echo "== Teil 1: frische Installation v1.3"
installiere "$rel13" 1
pruef $([ "$(innen cat /home/labor/install-1.log.rc)" = 0 ] && [ "$(version)" = v1.3 ]; echo $?) "Installation v1.3: Exitcode 0"
[ $fails = 0 ] || { innen 'grep -a -v "^{" /home/labor/install-1.log | tail -8'; echo "Abnahme v1.3: abgebrochen (Installation)"; exit 1; }
apparmor_pruefen "nach der Installation"

echo "== Werkzeuge als Progressive Web App (10.1, T45)"
ok=0; for f in AudioTeppich.html einhornball.html einmaleins.html erdkundig.html Zaehlerstaende.html; do
	web familie.test "/werkzeuge/$f" > "$tmp/w-$f"
	[ "$(sha256sum < "$root/internal/sonstiges/werkzeuge/$f")" = "$(sha256sum < "$tmp/w-$f")" ] || { echo "  $f weicht vom Repository ab"; ok=1; }
	grep -a -q '← Sonstiges' "$tmp/w-$f" || { echo "  $f ohne Rückweg"; ok=1; }
	if grep -a -E -o '(src="(https?:)?//[^"]*"|<link[^>]*href="(https?:)?//[^"]*"|@import|url\((https?:)?//)' "$tmp/w-$f" | grep -q .; then echo "  $f mit externer Quelle"; ok=1; fi
done
pruef $ok "Werkzeuge byte-genau wie im Repository, mit „← Sonstiges“, ohne externe Quellen"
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

echo "== VPN, DNS-Filter und Podcast-Abruf aus dem VPN"
ga=$(geraet a); gb=$(geraet b)
echo "$ga" > "$tmp/ga"; echo "$gb" > "$tmp/gb"
ns a "curl -s -m 60 --cacert /home/labor/pebble.pem --resolve familie.test:443:198.51.100.10 -w '\n%{http_code}' 'https://familie.test/werkzeuge/proxy.php?url=https://deb.debian.org/debian/README'" > "$tmp/p1"
pruef $(tail -1 "$tmp/p1" | grep -qx 200 && grep -qi debian "$tmp/p1"; echo $?) "Gerät verbunden, Podcast-Abruf aus dem VPN holt eine Datei"
pruef $([ "$(weg a)" = 198.51.100.10 ]; echo $?) "normales Gerät geht direkt vom Server ins Netz"

integritaet "vor dem Update"
verweigert > "$tmp/vv"; sed 's/^/  /' "$tmp/vv" | head
pruef $([ ! -s "$tmp/vv" ]; echo $?) "AppArmor hat nichts verweigert"

echo "== Update v1.3 → v1.4 über den Job des Adminbereichs (18.4, T48)"
anbieten v1.4="$rel14"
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
bis 1500 '[ "$(version)" = v1.4 ] && [ "$(innen "cat /proc/sys/kernel/random/boot_id")" != "$b0" ] && innen "systemctl is-system-running --wait" | grep -q running' || bis 120 '[ "$(version)" = v1.4 ]'
echo "  Dauer bis v1.4 läuft: $(( $(date +%s) - t0 )) s (Neustart: $([ "$(innen 'cat /proc/sys/kernel/random/boot_id')" != "$b0" ] && echo ja || echo nein))"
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
pruef $([ "$(version)" = v1.4 ]; echo $?) "Update über den Job des Adminbereichs auf v1.4"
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
apparmor_pruefen "nach dem Update auf v1.4"
integritaet "nach dem Update auf v1.4"
fi

if echo " $TEILE " | grep -q ' A '; then
echo "== Teil A: Ausgang über einen VPN-Anbieter (12.5, T47)"
"$V" rm "$anb" 2>/dev/null; "$V" start "$anb" 1024 2260 8 198.51.100.20 | tail -1
"$V" scp "$anb" "$here/anbieter-vm.sh" vm:/home/labor/anbieter-vm.sh
anbieter 'sudo sh /home/labor/anbieter-vm.sh einrichten' | tail -1
"$V" scp "$anb" vm:/home/labor/kunde.conf "$tmp/kunde.conf"
ga=$(cat "$tmp/ga" 2>/dev/null); gb=$(cat "$tmp/gb" 2>/dev/null)
[ -n "$ga" ] || { ga=$(geraet a); gb=$(geraet b); }
# Mitschnitt am äußeren Interface: Labornetz und Uplink, ohne Promiscuous-Modus.
ifs=$(innen "ip -o -4 addr | awk '\$4 ~ /^(198\\.51\\.100\\.10|10\\.0\\.2\\.)/ {print \$2}'" | sort -u | tr '\n' ' ')
innen "sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -q tcpdump >/dev/null 2>&1"
mit_start() { innen "for i in $ifs; do sudo systemctl stop fw-mit-\$i 2>/dev/null; sudo systemctl reset-failed fw-mit-\$i 2>/dev/null; sudo systemd-run -q --unit fw-mit-\$i tcpdump -p -n -U -i \$i -w /root/mit-\$i.pcap 'not host 198.51.100.20 and (tcp port 8081 or tcp port 7000 or port 53 or ip6)'; done"; sleep 2; }
mit_stand() { innen "for i in $ifs; do echo \"\$i 8081/7000: \$(sudo tcpdump -r /root/mit-\$i.pcap -n 'tcp dst port 8081 or tcp dst port 7000' 2>/dev/null | wc -l) Marke: \$(sudo grep -a -c nur-beim-anbieter /root/mit-\$i.pcap) IPv6: \$(sudo tcpdump -r /root/mit-\$i.pcap -n 'ip6 and not icmp6' 2>/dev/null | wc -l)\"; done"; }

printf '[Interface]\nPrivateKey = %s\nAddress = 10.99.0.2/32\nDNS = 10.99.0.1\nPostUp = echo hallo\n\n[Peer]\nPublicKey = %s\nEndpoint = 198.51.100.20:51820\nAllowedIPs = 0.0.0.0/0\n' "$(sed -n 's/^PrivateKey = //p' "$tmp/kunde.conf")" "$(sed -n 's/^PublicKey = //p' "$tmp/kunde.conf")" > "$tmp/falsch.conf"
python3 -c "import json; print(json.dumps({'konfig': open('$tmp/falsch.conf').read()}))" > "$tmp/falsch.json"
python3 -c "import json; print(json.dumps({'konfig': open('$tmp/kunde.conf').read()}))" > "$tmp/kunde.json"
"$V" scp "$z" "$tmp/falsch.json" vm:/home/labor/falsch.json; "$V" scp "$z" "$tmp/kunde.json" vm:/home/labor/kunde.json
innen 'sudo python3 /home/labor/sock.py vpn anbieter.speichern "$(cat /home/labor/falsch.json)"' > "$tmp/af"
pruef $(grep -q '"ok":false' "$tmp/af" && grep -q 'PostUp' "$tmp/af"; echo $?) "Konfiguration mit PostUp abgelehnt"
vs modus "{\"id\":\"$ga\",\"modus\":\"anbieter\"}" > "$tmp/m0"
pruef $(grep -q VPN_KEIN_ANBIETER "$tmp/m0"; echo $?) "Moduswechsel ohne hinterlegte Verbindung abgelehnt"
innen 'sudo python3 /home/labor/sock.py vpn anbieter.speichern "$(cat /home/labor/kunde.json)"; rm -f /home/labor/kunde.json /home/labor/falsch.json' > "$tmp/as"
pruef $(grep -q '"ok":true' "$tmp/as"; echo $?) "Anbieter-Verbindung hinterlegt"
bis 60 "vs status | grep -q '\"frei\":true'"

echo "== Gerät a über den Anbieter"
aussen "sudo ip netns exec a python3 /home/labor/verbindung.py halten 198.51.100.3 7000 40" > "$tmp/h1" 2>&1 &
hp=$!; sleep 10
vs modus "{\"id\":\"$ga\",\"modus\":\"anbieter\"}" > "$tmp/m1"; wait $hp; sed 's/^/  /' "$tmp/h1"
pruef $(grep -q '"ok":true' "$tmp/m1" && python3 -c "import sys; l=[x for x in open('$tmp/h1') if x.startswith('LETZTES_ECHO')]; sys.exit(0 if l and float(l[0].split()[1]) < 14 else 1)"; echo $?) "Wechsel normal → anbieter trennt die bestehende Verbindung"
w=$(weg a); echo "  Absender beim Echo-Server: $w"
pruef $([ "$w" = 198.51.100.20 ]; echo $?) "Anbieter-Gerät erscheint im Netz mit der Adresse des Anbieters"
pruef $([ "$(weg b)" = 198.51.100.10 ]; echo $?) "normales Gerät unbeeinflusst"
da=$(ns a "dig +short +time=5 +tries=1 nur-beim-anbieter.test" | tail -1); db=$(ns b "dig +short +time=5 +tries=1 nur-beim-anbieter.test" | tail -1)
echo "  nur-beim-anbieter.test: Anbieter-Gerät „$da“, normales Gerät „$db“"
pruef $([ "$da" = 192.0.2.77 ] && [ "$db" != 192.0.2.77 ] && anbieter 'sudo grep -c nur-beim-anbieter /var/log/dnsmasq-anbieter.log' | grep -qv '^0$'; echo $?) "DNS des Anbieter-Geräts über den DNS-Server des Anbieters"
sa=$(ns a "dig +time=5 +tries=1 doubleclick.net" | sed -n 's/.*status: \([A-Z]*\).*/\1/p'); sb=$(ns b "dig +time=5 +tries=1 doubleclick.net" | sed -n 's/.*status: \([A-Z]*\).*/\1/p')
echo "  doubleclick.net: Anbieter-Gerät $sa, normales Gerät $sb"
pruef $([ "$sa" = "$sb" ] && [ "$sa" = NXDOMAIN ]; echo $?) "Sperrliste gilt auch für das Anbieter-Gerät"
ns a "curl -s -m 60 --cacert /home/labor/pebble.pem --resolve familie.test:443:198.51.100.10 -w '\n%{http_code}' 'https://familie.test/werkzeuge/proxy.php?url=https://deb.debian.org/debian/README'" > "$tmp/p2"
pruef $(tail -1 "$tmp/p2" | grep -qx 200; echo $?) "Server und Podcast-Abruf für das Anbieter-Gerät direkt erreichbar"
ns a "ping -6 -c1 -W3 2001:db8::1" >/dev/null 2>&1; pruef $([ $? != 0 ]; echo $?) "kein IPv6 ins Internet (Server ohne IPv6)"
vs status > "$tmp/vst"; k=$(sed -n 's/^PrivateKey = //p' "$tmp/kunde.conf")
innen "sudo journalctl -q -u familienwoelkchen-vpn -u familienwoelkchen-dns -u familienwoelkchen-verwaltung-vpn --no-pager" > "$tmp/jl" 2>/dev/null
pruef $(! grep -qF "$k" "$tmp/vst" && ! grep -qF "$k" "$tmp/jl"; echo $?) "privater Schlüssel weder in der Status-API noch im Protokoll"

# stoerung TEXT BEFEHL_ZIEL BEFEHL_ANBIETER: Störung auslösen, Gerät a prüfen,
# Störung aufheben (falls nötig) und warten, bis der Weg wieder steht.
stoerung() {
	[ -n "$2" ] && innen "sudo sh -c '$2'"
	[ -n "$3" ] && anbieter "sudo sh /home/labor/anbieter-vm.sh $3"
	sleep 3
	w=$(weg a 6); d=$(ns a "dig +short +time=4 +tries=1 nur-beim-anbieter.test" 2>/dev/null | tail -1)
	echo "  $1: Echo „${w:-keine Antwort}“, DNS „${d:-keine Antwort}“"
	pruef $([ "$w" != 198.51.100.10 ]; echo $?) "$1: kein direkter Weg"
}
wieder() { [ -n "${1:-}" ] && anbieter "sudo sh /home/labor/anbieter-vm.sh $1"; bis 120 '[ "$(weg a)" = 198.51.100.20 ]'; pruef $? "  danach wieder über den Anbieter"; }
# Mitschnitt erst ab hier: Bis jetzt durften Gerät b und Gerät a im Modus
# normal direkt ins Netz; ab jetzt geht nur noch Gerät a über den Anbieter.
mit_start
stoerung "Anbieter gestoppt" "" ab; wieder auf
stoerung "Endpunkt blockiert" "" sperren; wieder entsperren
stoerung "Schnittstelle wg-fw-anb entfernt" "ip link del wg-fw-anb" ""; wieder
a4=$(ns a "ip -4 -o addr show" | awk '/w-a/ {print $4}' | cut -d/ -f1)
stoerung "beide Routingregeln entfernt" "ip rule del pref 9100 from $a4; ip rule del pref 9101 from $a4" ""; wieder
stoerung "Route der Tabelle 51821 entfernt" "ip route flush table 51821" ""; wieder
stoerung "Tabelle inet familienwoelkchen-anbieter entfernt" "nft delete table inet familienwoelkchen-anbieter" ""; wieder
stoerung "Firewall neu geladen" "nft -f /etc/nftables.conf" ""; wieder
mit_stand > "$tmp/mit"; sed 's/^/  /' "$tmp/mit"
pruef $(! grep -qv ' 8081/7000: 0 Marke: 0 IPv6: 0$' "$tmp/mit"; echo $?) "Mitschnitt am äußeren Interface: kein Nutzverkehr, keine Anbieter-DNS-Anfrage, kein IPv6 am Anbieter vorbei"

echo "== Neustart des Servers"
innen 'sudo systemctl reboot' >/dev/null 2>&1; sleep 20
bis 300 "innen true"; innen 'systemctl is-system-running --wait' >/dev/null 2>&1
mit_start
bis 180 '[ "$(weg a)" = 198.51.100.20 ]'; pruef $? "nach dem Neustart wieder über den Anbieter"
pruef $([ "$(weg b)" = 198.51.100.10 ]; echo $?) "normales Gerät nach dem Neustart direkt"

echo "== Wechsel anbieter → normal"
aussen "sudo ip netns exec a python3 /home/labor/verbindung.py halten 198.51.100.3 7000 40" > "$tmp/h2" 2>&1 &
hp=$!; sleep 10
vs modus "{\"id\":\"$ga\",\"modus\":\"normal\"}" > "$tmp/m2"; wait $hp; sed 's/^/  /' "$tmp/h2"
pruef $(grep -q '"ok":true' "$tmp/m2" && python3 -c "import sys; l=[x for x in open('$tmp/h2') if x.startswith('LETZTES_ECHO')]; sys.exit(0 if l and float(l[0].split()[1]) < 14 else 1)" && [ "$(weg a)" = 198.51.100.10 ]; echo $?) "Wechsel anbieter → normal trennt die Verbindung, danach direkter Weg"
vs modus "{\"id\":\"$ga\",\"modus\":\"anbieter\"}" >/dev/null
innen 'sudo python3 /home/labor/sock.py vpn anbieter.entfernen' > "$tmp/ae"
sleep 3; w=$(weg a 6)
pruef $(grep -q '"ok":true' "$tmp/ae" && [ "$w" != 198.51.100.10 ] && [ -z "$w" ]; echo $?) "Verbindung entfernt: Anbieter-Gerät gesperrt, kein direkter Weg"
mit_stand > "$tmp/mit2"; sed 's/^/  /' "$tmp/mit2"
grep -q ' 8081/7000: [1-9]' "$tmp/mit2" && echo "  (Treffer stammen aus dem Wechsel auf normal: dort geht Gerät a direkt)"
verweigert > "$tmp/va"; sed 's/^/  /' "$tmp/va" | head
pruef $([ ! -s "$tmp/va" ]; echo $?) "AppArmor hat nichts verweigert"
fi

if echo " $TEILE " | grep -q ' 2 '; then
echo "== Teil 2: v1.2 → v1.3"
installiere "$rel12" 2
pruef $([ "$(innen cat /home/labor/install-2.log.rc)" = 0 ] && [ "$(version)" = v1.2 ]; echo $?) "Installation v1.2: Exitcode 0"
anbieten v1.3="$rel13"
t0=$(date +%s)
timeout 1200 "$V" ssh "$z" "sudo script -qec 'familienwoelkchen update' /dev/null" > "$tmp/u" 2>&1; rc=$?; grep -aE 'abgeschlossen|FamilienWölkchen:|Debian-Updates:|einmal neu' "$tmp/u" | sed 's/^/  /'
echo "  Dauer des Updates: $(( $(date +%s) - t0 )) s"
pruef $([ $rc = 0 ] && [ "$(version)" = v1.3 ]; echo $?) "Update v1.2 → v1.3 (höchstens 20 Minuten)"
warte_neustart "$tmp/u"
bis 300 '! innen "pgrep -f \"[f]amilienwoelkchen jobs-ausfuehren\"" | grep -q .'
apparmor_pruefen "v1.2 → v1.3"
integritaet "v1.2 → v1.3"
web familie.test /impressum/ > "$tmp/imp3"; web familie.test /werkzeuge/erdkundig.webmanifest "-o /dev/null -w '%{http_code}'" > "$tmp/m3"
pruef $(grep -q 'Unbeteiligte Dritte' "$tmp/imp3" && grep -qx 200 "$tmp/m3"; echo $?) "nach dem Update: Impressum mit Standardtext, Manifeste ausgeliefert"
innen "/usr/sbin/postconf -h smtpd_discard_ehlo_keywords; systemctl is-active familienwoelkchen-maild.service" | sed 's/^/  /'
verweigert > "$tmp/v2"; sed 's/^/  /' "$tmp/v2" | head
pruef $([ ! -s "$tmp/v2" ]; echo $?) "v1.2 → v1.3: AppArmor hat nichts verweigert"
fi

echo
echo "Abnahme v1.3 (Teile $TEILE): $fails Fehler"
[ $fails = 0 ]
