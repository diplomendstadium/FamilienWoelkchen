#!/bin/sh
# v2.0-Abnahme auf lokalen Labor-VMs mit Testbuilds (kein Produktcode, nichts
# wird veröffentlicht). Voraussetzung und Aufbau: docs/v2.0/labor/README.md.
# Aufruf: abnahme.sh FREIGABE_V1.10 FREIGABE_V2.0 [a|b]
#   Teil A: frische VM, Erstinstallation v2.0 mit allen Komponenten:
#           XMPP (Konten, Blöcke, Gruppen, Uploads, PIN-Seite, Föderation,
#           Statistik, Löschen), Tor-Freigaben (Onion-Adresse über Tor,
#           Download, Ende nach dem letzten Download), Etherpad-Seite,
#           DNS-Filter-Speicher, ausgehender Verkehr.
#   Teil B: frische VM, Installation v1.10, Update auf v2.0 ohne
#           SSH-Bestätigung; Tor-Freigaben gehen an, XMPP bleibt ohne
#           DNS-Eintrag aus und wird danach im Adminbereich gewählt.
# Uhrzeiten und Fristen werden nicht abgewartet (SPEC.md 22.4).
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$here/../../..
V=$root/docs/s1/labor/vm.sh
S3=$root/docs/s3/labor
S5=$root/docs/s5/labor
L6=$root/docs/s6/labor
L17=$root/docs/v1.7/labor
L=${FW_LABOR:-$HOME/.cache/fw-labor}
rel110=$1; rel20=$2; teile=${3:-ab}
z=v20-ziel; n=s1-netz
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
fails=0; anzahl=0
pruef() { anzahl=$((anzahl+1)); if [ "$1" = 0 ]; then echo "OK      $2"; else echo "FEHLER  $2"; fails=$((fails+1)); fi; }
innen() { "$V" ssh "$z" "$@"; }
aussen() { "$V" ssh "$n" "$@"; }
br() { innen "sudo familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"$1\",\"args\":${2:-{\}}}'"; }
vs() { innen "sudo python3 /home/labor/sock.py vpn $1 '${2:-{\}}'"; }
feld() { python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print($1)"; }
version() { innen 'sudo familienwoelkchen status' | sed -n 's/^Installierte Freigabe: \(v[0-9.]*\).*/\1/p'; }
bis() { ende=$(($(date +%s) + $1)); while :; do eval "$2" >/dev/null 2>&1 && return 0; [ "$(date +%s)" -lt $ende ] || return 1; sleep 5; done; }
web() { h=$1; p=$2; shift 2; aussen "curl -s -m 30 --cacert /home/labor/pebble.pem --resolve $h:443:198.51.100.10 $* 'https://$h$p'"; }
code() { web "$1" "$2" "-o /dev/null -w '%{http_code}'"; }
jetzt() { innen 'date +%s'; }
ausfall_seit() { br ereignisse.liste | python3 -c "import json,sys; print(' '.join(sorted(r.get('param','') for r in json.load(sys.stdin)['daten'] if r['code']=='DIENST_AUSGEFALLEN' and r['letztes']>=$1)))"; }
ereignis_offen() { br ereignisse.liste | python3 -c "import json,sys; sys.exit(0 if any(r['code']=='$1' and not r.get('behoben') for r in json.load(sys.stdin)['daten']) else 1)"; }
pad() { innen "cd /opt/familienwoelkchen-etherpad/aktuell/src && NODE_EXTRA_CA_CERTS=/home/labor/pebble.pem node --require tsx/cjs /home/labor/pad-pruefen.cjs $*"; }
toplist() { br etherpad.status | python3 -c "import json,sys; u=json.load(sys.stdin)['daten'].get('uebersicht',{}); print(' '.join('%s=%d' % (t['pad'], t['aufrufe']) for t in u.get('top') or []))"; }
auftrag() {
	id=$(br job.starten "{\"art\":\"$1\"}" | feld "d['id']")
	warte_auftrag "$id"
}
warte_auftrag() {
	bis 1500 "br job.status '{\"id\":$1}' | python3 -c \"import json,sys; sys.exit(0 if json.load(sys.stdin)['daten']['zustand'] in ('succeeded','failed','cancelled','rolled_back') else 1)\""
	br job.status "{\"id\":$1}" | feld "d['zustand'], d.get('fehlercode') or '-'"
}
update_lauf() {
	timeout 1700 "$V" ssh "$z" "sudo script -qec 'familienwoelkchen update' /dev/null" > "$tmp/u" 2>&1; rc=$?
	grep -aE 'abgeschlossen|FamilienWölkchen:|Debian-Updates:|Nextcloud:|einmal neu|Firewall|SSH' "$tmp/u" | sed 's/^/  /'
	if [ $rc != 0 ]; then
		echo "  Update endete mit $rc; letzte Zeilen:"
		sed 's/\x1b\[[0-9;]*[A-Za-z]//g' "$tmp/u" | tr '\r' '\n' | grep -av '░\|█\|^\s*$' | tail -15 | sed 's/^/    /'
		innen 'systemctl --failed --no-legend' | sed 's/^/    /'
	fi
	bis 600 '! innen "pgrep -f \"[f]amilienwoelkchen jobs-ausfuehren\"" | grep -q . && innen "systemctl is-system-running --wait" | grep -q running'
	return $rc
}
profile() { innen "sudo grep '^familienwoelkchen-' /sys/kernel/security/apparmor/profiles" | grep -v '//' | grep -c ' (enforce)$'; }
apparmor_pruefen() {
	p=$(profile)
	pruef $([ "$p" = "$2" ]; echo $?) "$1: $2 Dienstprofile erzwingend geladen (gefunden: $p)"
	innen 'sudo familienwoelkchen selbsttest' > "$tmp/st" 2>&1
	grep -a -E '^\[(Problem|Warnung|Hinweis)\]' "$tmp/st" | sed 's/^/  /' | head -12
	pruef $(! grep -a '^\[Problem\]' "$tmp/st" | grep -v -q 'Mail-DNS'; echo $?) "$1: Selbsttest ohne Problem (außer Mail-DNS der Laborzone)"
	innen 'sudo familienwoelkchen integritaet' > "$tmp/i" 2>&1; rc=$?; grep -v '^{' "$tmp/i" | sed 's/^/  /' | head -8
	pruef $([ $rc = 0 ] && grep -q 'Keine Auffälligkeiten' "$tmp/i"; echo $?) "$1: Integritätsprüfung ohne Befund"
	innen "sudo dmesg | grep -a 'apparmor=\"DENIED\"' | grep -a 'profile=\"familienwoelkchen-'" > "$tmp/vv"
	sed 's/^/  /' "$tmp/vv" | head -8
	pruef $([ ! -s "$tmp/vv" ]; echo $?) "$1: AppArmor hat nichts verweigert"
}
freigaben() {
	aussen 'rm -rf /home/labor/freigaben && mkdir -p /home/labor/freigaben'
	aussen "mkdir -p /home/labor/freigaben/$1"
	for f in "$2"/*; do case $(basename "$f") in allowed_signers.*) continue ;; esac; "$V" scp "$n" "$f" "vm:/home/labor/freigaben/$1/"; done
	aussen "printf '{\"tags\":[\"$1\"]}' > /home/labor/freigaben/freigaben.json"
	aussen "sudo systemctl stop fw-freigaben 2>/dev/null; sudo systemctl reset-failed fw-freigaben 2>/dev/null; sudo systemd-run --unit=fw-freigaben --collect -p User=labor python3 -m http.server 8080 --bind 198.51.100.2 --directory /home/labor/freigaben >/dev/null"
	innen "sudo python3 -I /home/labor/profil-setzen.py freigabe_quelle '\"http://198.51.100.2:8080/\"'"
	bis 600 '! innen "pgrep -f \"[f]amilienwoelkchen jobs-ausfuehren\"" | grep -q .'
	sleep 3
}
hilfen() {
	sed 's|^pfad = {|pfad = {"mail": "/run/familienwoelkchen-maild/mail.sock", "lernen": "/run/familienwoelkchen-lernen/rpc.sock", |' "$L6/sock.py" > "$tmp/sock.py"
	"$V" scp "$z" "$tmp/sock.py" vm:/home/labor/sock.py
	"$V" scp "$z" "$S3/profil-setzen.py" vm:/home/labor/profil-setzen.py
	"$V" scp "$z" "$tmp/pebble.pem" vm:/home/labor/pebble.pem
	"$V" scp "$z" "$S5/pad-pruefen.cjs" vm:/home/labor/pad-pruefen.cjs
	"$V" scp "$z" "$L/v20/torfreigabe" vm:/home/labor/torfreigabe
	# /home/labor ist für fw-tordateien nicht lesbar.
	innen 'sudo install -m 0755 /home/labor/torfreigabe /usr/local/bin/fw-labor-torfreigabe'
}
installieren() {
	rel=$1; shift
	"$V" rm "$z" 2>/dev/null; "$V" start "$z" 4096 2270 40 198.51.100.10 | tail -1
	FW_LABOR_PROFIL=$prof "$S3/installieren.sh" "$z" "$rel" 1 -- --domain familie.test --ipv6 nein "$@" | tail -1
	hilfen
}
# XMPP-Gegenstelle in der Infrastruktur-VM (docs/v2.0/labor/xmpp-labor.py)
xc() { aussen "python3 -I /home/labor/xmpp-labor.py $*" 2>/dev/null | tail -1; }
xok() { xc "$@" | python3 -c "import json,sys; sys.exit(0 if json.load(sys.stdin).get('ok') else 1)"; }
port_offen() { aussen "timeout 5 bash -c '</dev/tcp/198.51.100.10/$1'" >/dev/null 2>&1; }
xstatus() { br xmpp.status; }
pw_aus() { python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print(d['zugang']['passwort'])"; }

mkdir -p "$L/v20"
prof=$L/v20/testlabor.json
"$L17/labor-profil-v17.sh" "$n" "$prof" >/dev/null
python3 -c "import json; print(json.load(open('$prof'))['zertifikat_ca_pem'])" > "$tmp/pebble.pem"
"$V" scp "$n" "$tmp/pebble.pem" vm:/home/labor/pebble.pem
for f in "$here/zone-v20.sh" "$here/xmpp-labor.py"; do "$V" scp "$n" "$f" "vm:/home/labor/$(basename "$f")"; done
aussen 'dpkg -s python3-slixmpp tor >/dev/null 2>&1 || sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -q python3-slixmpp tor >/dev/null 2>&1'

case $teile in *a*)
echo "== A: Erstinstallation v2.0 mit allen Komponenten"
aussen 'sudo sh /home/labor/zone-v20.sh lernen tor xmpp' > /dev/null
installieren "$rel20" --komponenten etherpad,lernspiele,dnsfilter,tor,torfreigaben,xmpp
pruef $([ "$(innen cat /home/labor/install-1.log.rc)" = 0 ] && [ "$(version)" = v2.0 ]; echo $?) "Installation v2.0 mit allen Komponenten: Exitcode 0"
[ $fails = 0 ] || { innen 'grep -a -v "^{" /home/labor/install-1.log | tail -15'; echo "Abnahme v2.0: abgebrochen (Installation)"; exit 1; }
t0=$(jetzt)

echo "== A: Etherpad-Startseite, DNS-Filter, ausgehender Verkehr (Blöcke 2–4)"
web pad.familie.test / > "$tmp/pad"
pruef $(grep -q 'Über dieses Etherpad' "$tmp/pad" && grep -q 'Etherpad 3' "$tmp/pad" && ! grep -qi 'admin' "$tmp/pad"; echo $?) "pad.: Abschnitt „Über dieses Etherpad“ mit Hauptversion, ohne Hinweis auf den Adminbereich"
innen 'systemctl show familienwoelkchen-dns.service -p MemoryPeak -p MemoryMax' | tr '\n' ' ' > "$tmp/dnsm"; echo "  DNS-Filter: $(cat "$tmp/dnsm")"
pruef $(python3 -c "
import sys
d=dict(x.split('=') for x in open('$tmp/dnsm').read().split())
p,m=int(d['MemoryPeak']),int(d['MemoryMax'])
print('  Spitze %.0f MiB von %.0f MiB' % (p/2**20, m/2**20), file=sys.stderr); sys.exit(0 if p < m*0.9 else 1)"; echo $?) "DNS-Filter: Speicherspitze beim Aufbau der Listentabelle unter 90 % der Grenze"
# Die erste Messung legt nur den Ausgangsstand fest; gebucht wird ab der zweiten.
bis 300 "vs ausgang | grep -q '\"bytes\":[1-9]'"
vs ausgang > "$tmp/ag"; echo "  ausgehender Verkehr: $(python3 -c "import json; print(json.load(open('$tmp/ag'))['daten'])")"
pruef $(python3 -c "import json,sys; d=json.load(open('$tmp/ag'))['daten']; sys.exit(0 if d.get('bytes',0) > 0 and d.get('monat') else 1)"; echo $?) "ausgehender Verkehr des Servers wird je Monat gezählt"

echo "== A: XMPP – Paket, Dienste, Ports, Zertifikat, öffentliche Seite"
innen "apt-cache policy prosody | sed -n '1,4p'; dpkg-query -W -f='\${Package} \${Version}\n' lua5.4 lua-dbi-sqlite3" | sed 's/^/  /' | tee "$tmp/pk"
pruef $(grep -q 'Installiert: 13\.\|Installed: 13\.' "$tmp/pk"; echo $?) "Prosody 13 installiert"
innen 'systemctl is-active familienwoelkchen-xmpp.service familienwoelkchen-xmpppin.socket; systemctl is-enabled prosody.service' 2>&1 | tr '\n' ' ' > "$tmp/u"; echo "  Units: $(cat "$tmp/u")"
pruef $(grep -q '^active active masked' "$tmp/u"; echo $?) "eigene Prosody-Unit und PIN-Socket aktiv, prosody.service maskiert"
o=""; for p in 5222 5223 5269; do port_offen $p && o="$o $p"; done; echo "  offen von außen:$o"
pruef $([ "$o" = " 5222 5223 5269" ] && ! port_offen 5280 && ! port_offen 5347; echo $?) "Ports 5222, 5223, 5269 offen; 5280 und 5347 von außen zu"
r1=$(innen "sudo -u nobody curl -s -m 5 -o /dev/null -w '%{http_code}' http://127.0.0.1:5280/ ; echo \" \$?\"")
r2=$(innen "sudo -u caddy curl -s -m 5 -o /dev/null -w '%{http_code}' http://127.0.0.1:5280/")
echo "  Port 5280 als nobody: $r1, als caddy: $r2"
pruef $(echo "$r1" | grep -q '^000 ' && [ "$r2" != 000 ]; echo $?) "Prosodys HTTP-Port erreicht nur Caddy"
aussen "echo | openssl s_client -connect 198.51.100.10:5223 -servername xmpp.familie.test -CAfile /home/labor/pebble.pem -verify_return_error 2>&1" > "$tmp/tls"
pruef $(grep -q 'Verify return code: 0' "$tmp/tls" && grep -q 'TLSv1.3\|TLSv1.2' "$tmp/tls"; echo $?) "5223: direktes TLS mit gültigem Zertifikat für xmpp.familie.test"
web xmpp.familie.test / > "$tmp/xs"
web xmpp.familie.test / "-I" > "$tmp/xh"
pruef $(grep -q 'Conversations' "$tmp/xs" && grep -q 'Monal' "$tmp/xs" && grep -qi '^content-security-policy:' "$tmp/xh" && ! grep -q 'name="pin"' "$tmp/xs"; echo $?) "öffentliche Seite xmpp.: Apps, strenge CSP, ohne PIN-Formular solange keine PIN gesetzt ist"
pruef $(web familie.test / | grep -q 'https://xmpp.familie.test/'; echo $?) "Startseite verweist auf xmpp."

echo "== A: XMPP – Konten, Nachrichten, Kontaktlisten, Gruppen"
pa=$(br xmpp.konto.anlegen '{"name":"anna"}' | pw_aus); pb=$(br xmpp.konto.anlegen '{"name":"bert"}' | pw_aus)
pruef $([ -n "$pa" ] && [ -n "$pb" ]; echo $?) "Adminbereich legt Konten an (Passwort aus fünf Wörtern)"
f=$(br xmpp.konto.anlegen '{"name":"a.nna"}' | feld "d.get('fehler','')"); echo "  a.nna: $f"
pruef $([ -n "$f" ]; echo $?) "ähnlicher Name (gleiche Grundform) abgelehnt"
xok anmelden anna@xmpp.familie.test "'$pa'"; a1=$?
xok anmelden anna@xmpp.familie.test "'$pa'" 5223; a2=$?
xok anmelden anna@xmpp.familie.test "'falsch-falsch'"; a3=$?
pruef $([ $a1 = 0 ] && [ $a2 = 0 ] && [ $a3 != 0 ]; echo $?) "Anmeldung über 5222 (STARTTLS) und 5223 (TLS), falsches Passwort abgelehnt"
xok senden anna@xmpp.familie.test "'$pa'" bert@xmpp.familie.test "'Hallo Bert, offline'"
xc empfangen bert@xmpp.familie.test "'$pb'" 6 > "$tmp/e"; echo "  bert empfängt: $(cat "$tmp/e")"
pruef $(grep -q 'Hallo Bert, offline' "$tmp/e"; echo $?) "Nachricht an ein abgemeldetes Konto wird bei der Anmeldung zugestellt"
heute=$(innen 'date +%F'); ablauf=$(innen 'date -d "+30 days" +%F')
br xmpp.block.anlegen "{\"name\":\"Klasse 5b\",\"anzahl\":3,\"ablauf\":\"$ablauf\"}" > "$tmp/b"
python3 -c "import json; d=json.load(open('$tmp/b'))['daten']; print(d['block']['id']); [print(z['adresse'], z['passwort']) for z in d['zugaenge']]" > "$tmp/bl" || cat "$tmp/b"
bid=$(head -1 "$tmp/bl"); set -- $(sed -n 2p "$tmp/bl"); k1=$1; p1=$2; k2=$(sed -n 3p "$tmp/bl" | cut -d' ' -f1); k3=$(sed -n 4p "$tmp/bl" | cut -d' ' -f1)
echo "  Block $bid: $(sed -n '2,4p' "$tmp/bl" | cut -d' ' -f1 | tr '\n' ' ')"
xc kontakte "$k1" "'$p1'" > "$tmp/k"; echo "  Kontakte von $k1: $(cat "$tmp/k")"
pruef $(python3 -c "
import json,sys
k=json.load(open('$tmp/k'))['kontakte']
sys.exit(0 if k.get('$k2')=='both' and k.get('$k3')=='both' and len(k)==2 else 1)"; echo $?) "Block: drei Konten, gegenseitig mit beidseitiger Freigabe in der Kontaktliste"
raum=familie@gruppen.xmpp.familie.test
xc raum anna@xmpp.familie.test "'$pa'" $raum "'Hallo Gruppe'" bert@xmpp.familie.test > "$tmp/r"; echo "  Raum: $(cat "$tmp/r")"
pruef $(python3 -c "
import json,sys
d=json.load(open('$tmp/r')); k=d.get('konfig',{})
sys.exit(0 if d['ok'] and k.get('muc#roomconfig_membersonly') in (True,'1','true') and k.get('muc#roomconfig_publicroom') in (False,'0','false') else 1)"; echo $?) "Gruppenchat unter gruppen.xmpp.: nur für Mitglieder, nicht öffentlich gelistet"
xc raum-lesen bert@xmpp.familie.test "'$pb'" $raum 4 > "$tmp/rl"; echo "  bert im Raum: $(cat "$tmp/rl")"
xc raum-lesen "$k1" "'$p1'" $raum 2 > "$tmp/rf"; echo "  $k1 (kein Mitglied): $(cat "$tmp/rf")"
pruef $(grep -q 'Hallo Gruppe' "$tmp/rl" && grep -q '"ok": false' "$tmp/rf"; echo $?) "Mitglied sieht den Verlauf aus dem Arbeitsspeicher, ein Nichtmitglied kommt nicht hinein"
xok senden bert@xmpp.familie.test "'$pb'" anna@xmpp.familie.test "'Antwort'"

echo "== A: XMPP – Uploads"
xc slot anna@xmpp.familie.test "'$pa'" bild.jpg 1500000 > "$tmp/s"
put=$(python3 -c "import json; print(json.load(open('$tmp/s'))['put'])" 2>/dev/null); auth=$(python3 -c "import json; print(json.load(open('$tmp/s'))['kopf'].get('Authorization',''))" 2>/dev/null); get=$(python3 -c "import json; print(json.load(open('$tmp/s'))['get'])" 2>/dev/null)
echo "  Slot: $(echo "$put" | sed 's|/file_share/.*|/file_share/…|')"
aussen 'head -c 1500000 /dev/urandom > /tmp/bild.jpg; sha256sum /tmp/bild.jpg | cut -c1-16' > "$tmp/h0"
c1=$(aussen "curl -s -m 60 --cacert /home/labor/pebble.pem --resolve xmpp.familie.test:443:198.51.100.10 -o /dev/null -w '%{http_code}' -X PUT -H 'Content-Type: application/octet-stream' -H 'Authorization: $auth' --data-binary @/tmp/bild.jpg '$put'")
aussen "curl -s -m 60 --cacert /home/labor/pebble.pem --resolve xmpp.familie.test:443:198.51.100.10 '$get' | sha256sum | cut -c1-16" > "$tmp/h1"
echo "  PUT $c1, Inhalt gleich: $(cmp -s "$tmp/h0" "$tmp/h1" && echo ja || echo nein)"
pruef $(echo "$put" | grep -q '^https://xmpp.familie.test/file_share/' && [ "$c1" = 201 ] && cmp -s "$tmp/h0" "$tmp/h1"; echo $?) "Upload über https://xmpp.familie.test/file_share/ und Abruf mit gleichem Inhalt"
xc slot anna@xmpp.familie.test "'$pa'" gross.bin 20000001 > "$tmp/s2"; echo "  21 MB: $(cat "$tmp/s2")"
pruef $(grep -q '"ok": false' "$tmp/s2"; echo $?) "Upload über 20 MB abgelehnt"

echo "== A: XMPP – PIN-Seite"
r=$(br xmpp.pin.setzen '{"pin":"sommerfest-labor","tage":14,"konten":2}'); echo "  PIN setzen: $r"
web xmpp.familie.test / > "$tmp/xs2"
pruef $(grep -q 'name="pin"' "$tmp/xs2"; echo $?) "mit PIN zeigt die Seite das Formular"
pin_post() { aussen "curl -s -m 60 --cacert /home/labor/pebble.pem --resolve xmpp.familie.test:443:198.51.100.10 -o /home/labor/pin.html -w '%{http_code}' -H 'Origin: https://xmpp.familie.test' --data-urlencode 'pin=$1' --data-urlencode 'name=$2' --data-urlencode 'passwort=ein langes passwort' --data-urlencode 'passwort2=ein langes passwort' https://xmpp.familie.test/konto"; }
c=$(pin_post sommerfest-labor carla); echo "  Konto mit PIN: $c"
pruef $([ "$c" = 200 ] && aussen 'grep -q carla@xmpp.familie.test /home/labor/pin.html' && xok anmelden carla@xmpp.familie.test "'ein langes passwort'"; echo $?) "Konto über die PIN-Seite angelegt, Anmeldung mit eigenem Passwort"
c0=$(aussen "curl -s -m 30 --cacert /home/labor/pebble.pem --resolve xmpp.familie.test:443:198.51.100.10 -o /dev/null -w '%{http_code}' --data-urlencode 'pin=x' https://xmpp.familie.test/konto")
cs=""; for i in 1 2 3 4; do cs="$cs $(pin_post falsch-falsch dora$i)"; done; echo "  ohne Origin: $c0, falsche PINs: $cs"
pruef $([ "$c0" = 403 ] && [ "$cs" = " 400 400 400 429" ]; echo $?) "fremder Origin abgewiesen; nach drei falschen PINs ist die Quelle gesperrt"
xstatus | feld "[(k['name'], k['herkunft']) for k in d['ansicht']['konten']], d['ansicht']['pin']" > "$tmp/xh2"; echo "  $(cat "$tmp/xh2")"
pruef $(grep -q "('carla', 'pin')" "$tmp/xh2" && grep -q "('anna', 'admin')" "$tmp/xh2" && grep -q "'block'" "$tmp/xh2" && grep -q "'fehlversuche': 3" "$tmp/xh2"; echo $?) "Adminbereich: alle Konten mit Herkunft, PIN mit Fehlversuchen"
br xmpp.pin.schliessen > /dev/null

echo "== A: XMPP – Föderation aus und wieder an"
id=$(br xmpp.foederation '{"an":false}' | feld "d['id']"); r=$(warte_auftrag "$id"); echo "  aus: $r"
pruef $(echo "$r" | grep -q succeeded && ! port_offen 5269 && port_offen 5222 && innen 'sudo grep -q "modules_disabled = { \"s2s\" }" /etc/familienwoelkchen/xmpp/prosody/prosody.cfg.lua' && xok anmelden anna@xmpp.familie.test "'$pa'"; echo $?) "Föderation aus: 5269 zu, Prosody ohne s2s, Anmeldung geht weiter"
id=$(br xmpp.foederation '{"an":true}' | feld "d['id']"); r=$(warte_auftrag "$id"); echo "  an: $r"
pruef $(echo "$r" | grep -q succeeded && port_offen 5269; echo $?) "Föderation wieder an: 5269 offen"

echo "== A: Tor-Freigaben über eine echte Onion-Adresse"
innen 'head -c 3000000 /dev/urandom > /tmp/probe.bin; chmod 644 /tmp/probe.bin; sha256sum /tmp/probe.bin | cut -c1-16' > "$tmp/t0"
innen 'cd /tmp && sudo -u fw-tordateien /usr/local/bin/fw-labor-torfreigabe anlegen /tmp/probe.bin eins-zwei-drei-vier-fuenf 1 1' > "$tmp/tf" 2>&1
onion=$(python3 -c "import json; print(json.load(open('$tmp/tf'))['onion'] + '.onion')" 2>/dev/null); tid=$(python3 -c "import json; print(json.load(open('$tmp/tf'))['id'])" 2>/dev/null)
echo "  Freigabe: $(python3 -c "import json; d=json.load(open('$tmp/tf')); print(d['status'], d['groesse'], len(d.get('onion','')), 'Zeichen Onion-Adresse')" 2>/dev/null || cat "$tmp/tf")"
pruef $([ -n "$onion" ] && innen 'systemctl is-active familienwoelkchen-toronion.service' | grep -q '^active'; echo $?) "Freigabe angelegt, Onion-Instanz läuft"
# Tor-Wege schaffen mitunter nur etwa 10 kB/s; 3 MB brauchen dann Minuten.
tor() { aussen "curl -s -m 600 --socks5-hostname 127.0.0.1:9050 $*"; }
bis 600 "tor -o /dev/null -w '%{http_code}' http://$onion/ | grep -q 200"; rc=$?
tor -D - -o /dev/null "http://$onion/" > "$tmp/oh"
pruef $([ $rc = 0 ] && ! grep -qi 'familie.test\|^server:\|^date:' "$tmp/oh" && ! aussen "curl -s -m 90 --socks5-hostname 127.0.0.1:9050 http://$onion/" | grep -qi 'familie.test'; echo $?) "Onion-Seite über Tor erreichbar, ohne Domain, Server- und Datumskopf"
k=$(tor -o /dev/null -w '%{http_code}' "http://$onion/kopf")
tor -o /home/labor/d.age "http://$onion/datei.age" > /dev/null; "$V" scp "$n" vm:/home/labor/d.age "$tmp/d.age"
"$L/v20/torfreigabe" entschluesseln "$tmp/d.age" eins-zwei-drei-vier-fuenf > "$tmp/te"; echo "  /kopf $k, entschlüsselt: $(cat "$tmp/te")"
pruef $([ "$k" = 200 ] && grep -q '^probe.bin application/octet-stream 3000000$' "$tmp/te"; echo $?) "Download über Tor lässt sich mit dem Passwort entschlüsseln (Name und Typ im Chiffrat)"
# Im Nachlauf (zwei Minuten) ist die Seite zu, Tor liefert nur noch aus.
tor "http://$onion/" > "$tmp/on"; tor "http://$onion/datei.age" | head -c 21 > "$tmp/od"
echo "  im Nachlauf: Seite mit Downloadangebot: $(grep -c 'Download möglich' "$tmp/on"), datei.age beginnt mit: $(head -c 21 "$tmp/od" | tr -cd '[:print:]')"
pruef $(! grep -q 'Download möglich' "$tmp/on" && ! grep -q 'age-encryption.org' "$tmp/od"; echo $?) "nach dem einzigen erlaubten Download nimmt die Freigabe sofort keinen Download mehr an"
bis 300 "! tor -o /dev/null -w '%{http_code}' http://$onion/ | grep -q 200"; rc=$?
innen 'cd /tmp && sudo -u fw-tordateien /usr/local/bin/fw-labor-torfreigabe liste' | python3 -c "import json,sys; f=[x for x in json.load(sys.stdin)['freigaben'] if x['id']=='$tid'][0]; print(f['status'], f.get('grund'), f['downloads'])" > "$tmp/tl"; echo "  danach: $(cat "$tmp/tl")"
pruef $(grep -q '^beendet grenze 1$' "$tmp/tl" && [ $rc = 0 ]; echo $?) "nach dem Nachlauf endet die Freigabe (Grund Grenze), die Onion-Adresse verschwindet"

echo "== A: XMPP – Statistik und Löschen"
# Das Zählmodul schreibt alle fünf Minuten; bis hierher sind sie meist vorbei.
bis 400 "innen 'sudo test \$(( \$(date +%s) - $t0 )) -gt 420'"
r=$(auftrag xmpp-pruefen); echo "  xmpp-pruefen: $r"
xstatus | feld "([s for s in d['ansicht']['statistik'] if s['tag']=='$heute'], d['ansicht']['upload_belegung'])" > "$tmp/xs3"; echo "  heute: $(cat "$tmp/xs3")"
pruef $(echo "$r" | grep -q succeeded && python3 -c "
import ast,sys
s,b=ast.literal_eval(open('$tmp/xs3').read())
s=s[0]
sys.exit(0 if s['einzel']>=2 and s['gruppe']>=1 and s['aktiv']>=3 and s['konten']==6 and s['uploads']>=1 and b>=1500000 else 1)"; echo $?) "Tagesstatistik: Nachrichten 1:1 und in Gruppen, aktive Konten, Konten, Uploads, Belegung"
r=$(br xmpp.konto.loeschen '{"name":"anna"}'); echo "  löschen: $r"
g=$(aussen "curl -s -m 30 --cacert /home/labor/pebble.pem --resolve xmpp.familie.test:443:198.51.100.10 -o /dev/null -w '%{http_code}' '$get'")
xok anmelden anna@xmpp.familie.test "'$pa'"; a=$?
pruef $([ $a != 0 ] && [ "$g" = 404 ]; echo $?) "gelöschtes Konto meldet sich nicht mehr an, sein Upload ist weg ($g)"
r=$(br xmpp.block.loeschen "{\"id\":$bid}"); echo "  Block löschen: $r"
xok anmelden "$k1" "'$p1'"; a=$?
pruef $([ $a != 0 ] && [ "$(xstatus | feld "len(d['ansicht']['konten'])")" = 2 ]; echo $?) "Block gelöscht: seine Konten melden sich nicht mehr an"

a=$(ausfall_seit "$t0"); echo "  DIENST_AUSGEFALLEN seit der Installation: ${a:-keine}"
pruef $([ -z "$a" ]; echo $?) "keine Ausfallmeldung"
apparmor_pruefen "Teil A" 14
;; esac

case $teile in *b*)
echo "== B: Installation v1.10 (lernen. und tor. im DNS, xmpp. noch nicht)"
aussen 'sudo sh /home/labor/zone-v20.sh lernen tor' > /dev/null
installieren "$rel110"
pruef $([ "$(innen cat /home/labor/install-1.log.rc)" = 0 ] && [ "$(version)" = v1.10 ]; echo $?) "Installation v1.10: Exitcode 0"
pad oeffnen alt-pad offen > /dev/null 2>&1

echo "== B: Update v1.10 → v2.0 ohne Bestätigung aus einer neuen SSH-Verbindung"
freigaben v2.0 "$rel20"
t0=$(jetzt); s0=$(date +%s)
update_lauf; rc=$?
echo "  Dauer des Updates: $(( $(date +%s) - s0 )) s"
pruef $([ $rc = 0 ] && [ "$(version)" = v2.0 ] && ! grep -aq 'netz-bestaetigen' "$tmp/u"; echo $?) "Update v1.10 → v2.0 läuft ohne SSH-Bestätigung durch"
innen 'sudo nft list set inet familienwoelkchen komponenten_tcp' > "$tmp/set" 2>&1; sed 's/^/  /' "$tmp/set" | grep -E 'set|elements' | head -3
pruef $(grep -q 'komponenten_tcp' "$tmp/set" && ! grep -q 'elements' "$tmp/set" && ! port_offen 5222; echo $?) "Firewall um das leere Set der Komponentenports ergänzt, 5222 zu"
pruef $(innen 'systemctl is-active familienwoelkchen-torablage.socket familienwoelkchen-verwaltung@tordateien.service' | grep -c '^active' | grep -q 2 && [ "$(code tor.familie.test /)" != 000 ]; echo $?) "Tor-Freigaben beim Update eingeschaltet (DNS, Arbeitsspeicher und Platz passen)"
xstatus | feld "d['gewaehlt'], d['pruefung'].get('grund','')" > "$tmp/xg"; echo "  XMPP: $(cat "$tmp/xg")"
pruef $(grep -q '^False .*xmpp' "$tmp/xg" && ereignis_offen XMPP_UPDATE_AUS; echo $?) "XMPP bleibt ohne DNS-Eintrag aus, mit Grund und XMPP_UPDATE_AUS"
tr=$(toplist); pad oeffnen alt-pad offen > /dev/null 2>&1
pruef $(toplist | grep -q 'alt-pad=2'; echo $?) "Etherpad nach dem Update: Pad und Zähler erhalten ($tr)"

echo "== B: XMPP im Adminbereich wählen"
aussen 'sudo sh /home/labor/zone-v20.sh lernen tor xmpp' > /dev/null
sleep 35
r=$(auftrag xmpp-anwahl); echo "  xmpp-anwahl: $r"
pruef $(echo "$r" | grep -q succeeded && port_offen 5222 && port_offen 5269 && [ "$(code xmpp.familie.test /)" = 200 ]; echo $?) "Wahl ohne SSH-Bestätigung: Ports offen, xmpp. ausgeliefert"
pe=$(br xmpp.konto.anlegen '{"name":"emil"}' | pw_aus)
pruef $(xok anmelden emil@xmpp.familie.test "'$pe'"; echo $?) "Konto anlegen und anmelden nach der Wahl"
r=$(auftrag xmpp-abwahl); echo "  xmpp-abwahl: $r"
pruef $(echo "$r" | grep -q succeeded && ! port_offen 5222 && ! innen 'test -e /srv/xmpp/daten' && ! innen 'systemctl is-active -q familienwoelkchen-xmpp'; echo $?) "Abwahl: Dienst aus, Ports zu, Daten gelöscht"
r=$(auftrag xmpp-anwahl); echo "  xmpp-anwahl: $r"
pruef $(echo "$r" | grep -q succeeded && ! xok anmelden emil@xmpp.familie.test "'$pe'"; echo $?) "erneute Wahl beginnt leer"
a=$(ausfall_seit "$t0"); echo "  DIENST_AUSGEFALLEN seit Beginn des Updates: ${a:-keine}"
pruef $([ -z "$a" ]; echo $?) "keine Ausfallmeldung seit dem Update"
apparmor_pruefen "nach dem Update" 14
;; esac

echo
echo "Abnahme v2.0: $anzahl Prüfungen, $fails Fehler"
[ $fails = 0 ]
