#!/bin/sh
# v1.10-Abnahme auf lokalen Labor-VMs mit Testbuilds (kein Produktcode, nichts
# wird veröffentlicht). Voraussetzung und Aufbau: docs/v1.10/labor/README.md.
# Aufruf: abnahme.sh FREIGABE_V1.9 FREIGABE_V1.10 FREIGABE_V1.11 [a|b]
#   Teil A: frische VM, Erstinstallation v1.10: Etherpad ohne ungenutzte
#           Treiber, Datenmenge aller Geräte, Ausgangs-Mixer mit fünf
#           Verbindungen (Schwelle 100 Mbit/s), Lückenabgleich mit
#           nachgebildetem osv.dev samt Warnmail und bereitliegender
#           Freigabe v1.11, Sicherung und Wiederherstellung.
#   Teil B: frische VM, Installation v1.9 mit Gerät, Verkehr und
#           Ausgangsverbindung, Update auf v1.10.
# v1.11 ist ein Testbuild desselben Stands und dient nur als bereitliegende
# Freigabe. Uhrzeiten und Fristen werden nicht abgewartet (SPEC.md 22.4).
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$here/../../..
V=$root/docs/s1/labor/vm.sh
S3=$root/docs/s3/labor
S5=$root/docs/s5/labor
L6=$root/docs/s6/labor
L17=$root/docs/v1.7/labor
L18=$root/docs/v1.8/labor
L19=$root/docs/v1.9/labor
L=${FW_LABOR:-$HOME/.cache/fw-labor}
PATH=$L/bin:$PATH   # age, age-keygen
rel19=$1; rel110=$2; rel111=$3; teile=${4:-ab}
z=v110-ziel; n=s1-netz; anb=v110-anb
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
fails=0; anzahl=0
pruef() { anzahl=$((anzahl+1)); if [ "$1" = 0 ]; then echo "OK      $2"; else echo "FEHLER  $2"; fails=$((fails+1)); fi; }
innen() { "$V" ssh "$z" "$@"; }
aussen() { "$V" ssh "$n" "$@"; }
anbieter() { "$V" ssh "$anb" "$@"; }
br() { innen "sudo familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"$1\",\"args\":${2:-{\}}}'"; }
vs() { innen "sudo python3 /home/labor/sock.py vpn $1 '${2:-{\}}'"; }
feld() { python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print($1)"; }
version() { innen 'sudo familienwoelkchen status' | sed -n 's/^Installierte Freigabe: \(v[0-9.]*\).*/\1/p'; }
bis() { ende=$(($(date +%s) + $1)); while :; do eval "$2" >/dev/null 2>&1 && return 0; [ "$(date +%s)" -lt $ende ] || return 1; sleep 5; done; }
web() { h=$1; p=$2; shift 2; aussen "curl -s -m 30 --cacert /home/labor/pebble.pem --resolve $h:443:198.51.100.10 $* 'https://$h$p'"; }
code() { web "$1" "$2" "-o /dev/null -w '%{http_code}'"; }
jetzt() { innen 'date +%s'; }
profil() { innen "sudo python3 -I /home/labor/profil-setzen.py $1 '$2'"; }
ausfall_seit() { br ereignisse.liste | python3 -c "import json,sys; print(' '.join(sorted(r.get('param','') for r in json.load(sys.stdin)['daten'] if r['code']=='DIENST_AUSGEFALLEN' and r['letztes']>=$1)))"; }
pad() { innen "cd /opt/familienwoelkchen-etherpad/aktuell/src && NODE_EXTRA_CA_CERTS=/home/labor/pebble.pem node --require tsx/cjs /home/labor/pad-pruefen.cjs $*"; }
toplist() { br etherpad.status | python3 -c "import json,sys; u=json.load(sys.stdin)['daten'].get('uebersicht',{}); print(' '.join('%s=%d' % (t['pad'], t['aufrufe']) for t in u.get('top') or []))"; }
auftrag() {
	id=$(br job.starten "{\"art\":\"$1\"}" | feld "d['id']")
	bis 1500 "br job.status '{\"id\":$id}' | python3 -c \"import json,sys; sys.exit(0 if json.load(sys.stdin)['daten']['zustand'] in ('succeeded','failed','cancelled','rolled_back') else 1)\""
	br job.status "{\"id\":$id}" | feld "d['zustand'], d.get('fehlercode') or '-'"
}
update_lauf() {
	timeout 1700 "$V" ssh "$z" "sudo script -qec 'familienwoelkchen update' /dev/null" > "$tmp/u" 2>&1; rc=$?
	grep -aE 'abgeschlossen|FamilienWölkchen:|Debian-Updates:|Nextcloud:|einmal neu' "$tmp/u" | sed 's/^/  /'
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
	sed 's/^/  /' "$tmp/vv" | head -5
	pruef $([ ! -s "$tmp/vv" ]; echo $?) "$1: AppArmor hat nichts verweigert"
}
freigaben() {
	aussen 'rm -rf /home/labor/freigaben && mkdir -p /home/labor/freigaben'
	aussen "mkdir -p /home/labor/freigaben/$1"
	for f in "$2"/*; do case $(basename "$f") in allowed_signers.*) continue ;; esac; "$V" scp "$n" "$f" "vm:/home/labor/freigaben/$1/"; done
	aussen "printf '{\"tags\":[\"$1\"]}' > /home/labor/freigaben/freigaben.json"
	aussen "sudo systemctl stop fw-freigaben 2>/dev/null; sudo systemctl reset-failed fw-freigaben 2>/dev/null; sudo systemd-run --unit=fw-freigaben --collect -p User=labor python3 -m http.server 8080 --bind 198.51.100.2 --directory /home/labor/freigaben >/dev/null"
	profil freigabe_quelle '"http://198.51.100.2:8080/"'
	bis 600 '! innen "pgrep -f \"[f]amilienwoelkchen jobs-ausfuehren\"" | grep -q .'
	sleep 3
}
hilfen() {
	sed 's|^pfad = {|pfad = {"mail": "/run/familienwoelkchen-maild/mail.sock", "lernen": "/run/familienwoelkchen-lernen/rpc.sock", |' "$L6/sock.py" > "$tmp/sock.py"
	"$V" scp "$z" "$tmp/sock.py" vm:/home/labor/sock.py
	"$V" scp "$z" "$S3/profil-setzen.py" vm:/home/labor/profil-setzen.py
	"$V" scp "$z" "$tmp/pebble.pem" vm:/home/labor/pebble.pem
	"$V" scp "$z" "$S5/pad-pruefen.cjs" vm:/home/labor/pad-pruefen.cjs
}
installieren() {
	"$V" rm "$z" 2>/dev/null; "$V" start "$z" 4096 2269 40 198.51.100.10 | tail -1
	FW_LABOR_PROFIL=$prof "$S3/installieren.sh" "$z" "$1" 1 -- --domain familie.test --ipv6 nein | tail -1
	hilfen
}
konfig() { python3 -c "import json,sys; d={'konfig': open(sys.argv[1]).read()}; d.update({'name': sys.argv[2]} if len(sys.argv) > 2 and sys.argv[2] else {}); print(json.dumps(d))" "$@" > "$tmp/k.json"; "$V" scp "$z" "$tmp/k.json" vm:/home/labor/k.json; innen 'sudo python3 /home/labor/sock.py vpn anbieter.speichern "$(cat /home/labor/k.json)"; rm -f /home/labor/k.json'; }
anbieter_vm() {
	"$V" rm "$anb" 2>/dev/null; "$V" start "$anb" 1024 2261 8 198.51.100.20 | tail -1
	"$V" scp "$anb" "$L19/anbieter-vm.sh" vm:/home/labor/anbieter-vm.sh
	anbieter 'sudo sh /home/labor/anbieter-vm.sh einrichten' | tail -1
	for k in 1 2 3 4 5; do "$V" scp "$anb" vm:/home/labor/kunde$k.conf "$tmp/kunde$k.conf"; done
}
anb_frei() { vs status | python3 -c "import json,sys; a=json.load(sys.stdin)['daten']['anbieter']; sys.exit(0 if len([x for x in a if x.get('frei')])>=$1 else 1)"; }
geraet() {
	aussen "sudo sh /home/labor/geraet.sh ab $1" >/dev/null 2>&1
	pub=$(aussen "umask 077; wg genkey > /home/labor/$1.key; wg pubkey < /home/labor/$1.key")
	vs anlegen "{\"name\":\"Labor $1\",\"public_key\":\"$pub\",\"ablauf\":0}" > "$tmp/$1.json"
	python3 -c "import json; d=json.load(open('$tmp/$1.json'))['daten']; open('$tmp/$1.conf','w').write(d['konfig']); print(d['geraet']['id'])" > "$tmp/$1.id" || { cat "$tmp/$1.json"; return 1; }
	"$V" scp "$n" "$tmp/$1.conf" "vm:/home/labor/$1.conf"
	aussen "sudo sh -c 'sed -i \"s|<PRIVATER_SCHLUESSEL>|\$(cat /home/labor/$1.key)|\" /home/labor/$1.conf; sh /home/labor/geraet.sh auf $1 /home/labor/$1.conf'" >/dev/null
	[ -z "${2:-}" ] || vs modus "{\"id\":\"$(cat "$tmp/$1.id")\",\"modus\":\"$2\"}" > /dev/null
	cat "$tmp/$1.id"
}
# verkehr: Summe der Stundenwerte aller Geräte (720 Stunden) als „runter hoch
# Stunden“; runter = zu den Geräten (TX), hoch = von den Geräten (RX).
verkehr() { vs verkehr.gesamt | python3 -c "
import json,sys
v=json.load(sys.stdin)['daten']
print(sum(x['tx'] for x in v), sum(x['rx'] for x in v), len(v))"; }
# last NAME: 20 MB von Cloudflare laden und 5 MB hochladen, durch den Tunnel des Geräts.
last() {
	aussen "sudo ip netns exec $1 curl -s -m 120 -o /dev/null 'https://speed.cloudflare.com/__down?bytes=20000000'; head -c 5000000 /dev/urandom > /tmp/hoch.bin; sudo ip netns exec $1 curl -s -m 120 -o /dev/null --data-binary @/tmp/hoch.bin https://speed.cloudflare.com/__up; rm -f /tmp/hoch.bin"
}
# Treiberpakete im aktiven Etherpad-Bündel
treiber() { innen "sudo ls /opt/familienwoelkchen-etherpad/aktuell/node_modules/.pnpm" | grep -E '^(mssql|tedious|pg|mysql2|mongodb|redis|cassandra-driver|nano|rethinkdb|surrealdb|@elastic|@azure|pac-proxy-agent|get-uri|basic-ftp|degenerator)[@+]' | tr '\n' ' '; }
luecke() { br status.updates | python3 -c "
import json,sys
l=json.load(sys.stdin)['daten']['luecke']
print(json.dumps(l['stand'], sort_keys=True))
for e in l['ergebnisse']:
    if e.get('ids') or e.get('ungenutzt'):
        print(e['zustand'], e['ecosystem'], e['name'], ','.join(e.get('ids') or []) or '-', ','.join(e.get('ungenutzt') or []) or '-', e['schwere'] or '-', '|', e['komponente'])"; }
ereignis_param() { br ereignisse.liste | python3 -c "import json,sys; print(' '.join(sorted(r.get('param','') or '(leer)' for r in json.load(sys.stdin)['daten'] if r['code']=='$1' and not r.get('behoben'))))"; }

mkdir -p "$L/v110"
prof=$L/v110/testlabor.json
"$L17/labor-profil-v17.sh" "$n" "$prof" >/dev/null
python3 -c "import json; print(json.load(open('$prof'))['zertifikat_ca_pem'])" > "$tmp/pebble.pem"
"$V" scp "$n" "$tmp/pebble.pem" vm:/home/labor/pebble.pem
for f in "$L18/zone-v18.sh" "$L6/geraet.sh" "$L6/verbindung.py" "$here/osv-labor.py"; do "$V" scp "$n" "$f" "vm:/home/labor/$(basename "$f")"; done

case $teile in *a*)
echo "== A: Erstinstallation v1.10"
aussen 'sudo sh /home/labor/zone-v18.sh lernen' > /dev/null
installieren "$rel110"
pruef $([ "$(innen cat /home/labor/install-1.log.rc)" = 0 ] && [ "$(version)" = v1.10 ]; echo $?) "Installation v1.10: Exitcode 0"
[ $fails = 0 ] || { innen 'grep -a -v "^{" /home/labor/install-1.log | tail -12'; echo "Abnahme v1.10: abgebrochen (Installation)"; exit 1; }
t0=$(jetzt)

echo "== A: Etherpad ohne ungenutzte Datenbanktreiber und ohne pac-proxy-agent"
tr=$(treiber); echo "  entfernte Pakete im Bündel: ${tr:-keine}"
innen "sudo ls /opt/familienwoelkchen-etherpad/aktuell/node_modules/.pnpm" > "$tmp/pnpm"
echo "  Paketversionen: $(wc -l < "$tmp/pnpm"), SQLite-Treiber: $(grep -E '^(rusty-store-kv|ueberdb2)@' "$tmp/pnpm" | tr '\n' ' ')"
pruef $([ -z "$tr" ] && grep -q '^rusty-store-kv@' "$tmp/pnpm" && grep -q '^ueberdb2@' "$tmp/pnpm"; echo $?) "keine Treiber für andere Datenbanken, kein pac-proxy-agent/basic-ftp; SQLite-Treiber vorhanden"
pad oeffnen v110-pad offen > /dev/null 2>&1; pad oeffnen v110-pad offen > /dev/null 2>&1
t=$(toplist); echo "  Topliste: $t"
pruef $(echo "$t" | grep -q 'v110-pad=2' && [ "$(code pad.familie.test /)" = 200 ]; echo $?) "Etherpad läuft mit SQLite: Pads öffnen, Aufrufe gezählt, pad.familie.test 200"

echo "== A: Datenmenge aller Geräte, 28 Tage (12.3)"
v0=$(verkehr); echo "  vorher (runter hoch Stunden): $v0"
gd=$(geraet d)
last d
sleep 130
v1=$(verkehr); echo "  nach 20 MB herunter, 5 MB hinauf: $v1"
pruef $(python3 -c "
a=list(map(int,'$v0'.split())); b=list(map(int,'$v1'.split()))
import sys; sys.exit(0 if b[2]==720 and b[0]-a[0]>=20e6 and b[1]-a[1]>=5e6 and b[0]-a[0]<40e6 and b[1]-a[1]<15e6 else 1)"; echo $?) "Stundensummen (720 Stunden) zählen den Verkehr des Geräts in beide Richtungen"

echo "== A: VPN-Ausgangs-Mixer mit fünf Verbindungen (12.5)"
anbieter_vm
for k in 1 2 3 4; do konfig "$tmp/kunde$k.conf" "Labor $k" | grep -q '"ok":true' || echo "  Verbindung $k nicht gespeichert"; done
konfig "$tmp/kunde5.conf" "Gedrosselt" | grep -q '"ok":true' || echo "  Verbindung 5 nicht gespeichert"
bis 180 'anb_frei 5'; pruef $? "fünf Ausgangsverbindungen nachgewiesen"
v2=$(verkehr)
innen 'sudo systemctl set-environment FW_LABOR_SPEEDTEST_PAUSE=30s && sudo systemctl restart familienwoelkchen-vpn.service'
bis 120 'anb_frei 5'
s0=$(date +%s)
bis 600 "vs status | python3 -c \"import json,sys; sys.exit(0 if json.load(sys.stdin)['daten']['speedtest']['runde'] > 0 else 1)\""; rc=$?
echo "  erste Runde nach $(( $(date +%s) - s0 )) s"
innen 'sudo systemctl unset-environment FW_LABOR_SPEEDTEST_PAUSE'
vs status > "$tmp/vst"
python3 -c "
import json
d=json.load(open('$tmp/vst'))['daten']
print('  Speedtest:', d['speedtest'])
for a in d['anbieter']:
    s=a['speed']; print('  Verbindung %d (%s): letzte %.1f Mbit/s ok=%s, Mittel %.1f aus %d, gemieden=%s' % (a['nr'], a.get('name',''), s['letzte_mbps'], s['letzte_ok'], s['mittel7'], s['messungen7'], s.get('gemieden', False)))"
pruef $([ $rc = 0 ] && python3 -c "
import json,sys
d=json.load(open('$tmp/vst'))['daten']
a={x['nr']: x['speed'] for x in d['anbieter']}
sys.exit(0 if len(a) == 5 and all(a[n]['letzte_ok'] and a[n]['letzte_mbps'] > 0 for n in a) else 1)"; echo $?) "eine Runde misst alle fünf Verbindungen"
pruef $(python3 -c "
import json,sys
d=json.load(open('$tmp/vst'))['daten']
a={x['nr']: x['speed'] for x in d['anbieter']}
gem=sorted(n for n in a if a[n].get('gemieden'))
schnell=all(a[n]['letzte_mbps'] > 100 for n in a)
sys.exit(0 if (gem == [] if schnell else gem == [5] and d['speedtest']['gemiedene'] == 1) else 1)"; echo $?) "Schwelle 100 Mbit/s: Verbindung 5 (8 Mbit/s) als langsamstes Fünftel gemieden, weil nicht alle schneller als 100 Mbit/s sind"
sleep 70
v3=$(verkehr); echo "  Datenmenge vor/nach den Speedtests: $v2 / $v3"
pruef $(python3 -c "
a=list(map(int,'$v2'.split())); b=list(map(int,'$v3'.split()))
import sys; sys.exit(0 if b[0]-a[0] < 2e6 and b[1]-a[1] < 2e6 else 1)"; echo $?) "Speedtests des Servers zählen nicht zur Datenmenge der Geräte"
innen 'sudo familienwoelkchen selbsttest' > "$tmp/st" 2>&1
grep -a 'Ausgangs-Mixer\|VPN-Anbieter' "$tmp/st" | head -3 | sed 's/^/  /'
pruef $(grep -aq 'VPN-Ausgangs-Mixer' "$tmp/st" && ! grep -aq 'VPN-Anbieter' "$tmp/st"; echo $?) "Selbsttest nennt den VPN-Ausgangs-Mixer"
"$V" rm "$anb" 2>/dev/null
vs anbieter.entfernen '{"nr":5}' > /dev/null

# Vor dem Kandidaten v1.11: Die Sicherung trägt die höchste geprüfte Freigabe als
# Versionsuntergrenze ein (SPEC.md 17.5); mit bereitliegender v1.11 verlangte die
# Wiederherstellung zuerst das Update.
echo "== A: Sicherung und Wiederherstellung"
vor=$(verkehr)
age-keygen -pq=false -o "$tmp/k.txt" 2>/dev/null; empf=$(age-keygen -y "$tmp/k.txt")
br sicherung.empfaenger "{\"empfaenger\":\"$empf\"}" >/dev/null
r=$(auftrag sicherung-klein); echo "  Sicherung: $r"
innen 'sudo sh -c "cat \$(ls -t /var/lib/familienwoelkchen-admin/sicherungen/*.age | head -1)"' > "$tmp/s.age"
"$V" scp "$z" "$tmp/s.age" vm:/home/labor/s.age; "$V" scp "$z" "$tmp/k.txt" vm:/home/labor/k.txt
vs loeschen "{\"id\":\"$gd\"}" > /dev/null
innen "(grep -h AGE-SECRET-KEY /home/labor/k.txt; sleep 2; echo wiederherstellen) | sudo script -qec 'familienwoelkchen restore --archiv /home/labor/s.age' /dev/null" > "$tmp/rs" 2>&1; rc=$?
tr -d '\r' < "$tmp/rs" | grep -v "AGE-SECRET" | tail -2 | sed 's/^/  /'
innen 'shred -u /home/labor/k.txt'
bis 120 "vs geraete | grep -q '$gd'"
nach=$(verkehr); echo "  Datenmenge vor der Sicherung / nach der Wiederherstellung: $vor / $nach"
pruef $([ $rc = 0 ] && vs geraete | grep -q "$gd" && python3 -c "
a=list(map(int,'$vor'.split())); b=list(map(int,'$nach'.split()))
import sys; sys.exit(0 if b[0]>=a[0] and b[1]>=a[1] else 1)"; echo $?) "Wiederherstellung bringt das Gerät und die Datenmenge zurück"
bis 120 "[ \"\$(code pad.familie.test /)\" = 200 ]"
pad oeffnen v110-pad offen > /dev/null 2>&1
pruef $(toplist | grep -q 'v110-pad=3'; echo $?) "Etherpad nach der Wiederherstellung: Pad und Zähler zurück"

echo "== A: Lückenabgleich mit nachgebildetem osv.dev (18.5, 16.4)"
aussen "sudo systemctl stop fw-osv 2>/dev/null; sudo systemctl reset-failed fw-osv 2>/dev/null; rm -rf /home/labor/osv; mkdir -p /home/labor/osv; sudo systemd-run --unit=fw-osv --collect -p User=labor python3 -I /home/labor/osv-labor.py 198.51.100.2 8082 /home/labor/osv >/dev/null"
profil osv_url '"http://198.51.100.2:8082"'
r=$(auftrag lueckenabgleich); echo "  Auftrag: $r"
luecke > "$tmp/l1"; sed 's/^/  /' "$tmp/l1"
pruef $(echo "$r" | grep -q succeeded && grep -q '^betroffen Go stdlib LABOR-GO-STD - hoch | alle eigenen Dienste' "$tmp/l1" && grep -q '^betroffen npm ws LABOR-NPM-WS - hoch | Etherpad (Pads)' "$tmp/l1"; echo $?) "Funde nennen den betroffenen Teil (eigene Dienste, Etherpad)"
pruef $(grep -q '^nicht_betroffen Go golang.org/x/net - LABOR-GO-HTML' "$tmp/l1"; echo $?) "Fund in nicht einkompiliertem Go-Paket (x/net/html) ohne Handlungsbedarf"
pruef $(head -1 "$tmp/l1" | grep -q '"klasse": "version"' && ! head -1 "$tmp/l1" | grep -q kandidat; echo $?) "ohne bereitliegende Freigabe: neue Version nötig"
e=$(ereignis_param LUECKE_GEFUNDEN); echo "  LUECKE_GEFUNDEN offen: $e"
pruef $([ "$e" = version ]; echo $?) "Ereignis LUECKE_GEFUNDEN mit Klasse „version“"
br benachrichtigung.pruefen > "$tmp/b"; echo "  $(cat "$tmp/b")"
sammel=$(innen "sudo doveadm user '*'" | grep '^sammelpostfach@' | head -1)
bis 120 "innen \"sudo doveadm search -u $sammel mailbox INBOX body LABOR-GO-STD\" | grep -q ."
innen "sudo doveadm fetch -u $sammel 'body' mailbox INBOX body LABOR-GO-STD" | python3 -c "import quopri,sys; sys.stdout.write(quopri.decodestring(sys.stdin.buffer.read()).decode('utf-8','replace'))" > "$tmp/m1"
grep -a -A6 '^ *Gefunden:' "$tmp/m1" | sed 's/^/  /'
pruef $(grep -aq '^ *Gefunden:' "$tmp/m1" && grep -aq '^ *- alle eigenen Dienste.*Go-Modul stdlib 1.27.5 – LABOR-GO-STD (Schwere hoch)' "$tmp/m1" && grep -aq '^ *- Etherpad (Pads): npm-Paket ws .* – LABOR-NPM-WS' "$tmp/m1" && grep -aq 'Neue Version von FamilienWölkchen nötig' "$tmp/m1" && ! grep -aq 'LABOR-GO-HTML' "$tmp/m1"; echo $?) "Warnmail nennt je Fund Teil, Bestandteil und „neue Version nötig“, den ungenutzten Fund nicht"
echo "  bereitliegende Freigabe v1.11 (Testbuild desselben Stands)"
freigaben v1.11 "$rel111"
r=$(auftrag wartung); echo "  Wartung: $r"
pruef $(innen 'sudo test -s /var/lib/familienwoelkchen/kandidaten/v1.11/sbom.json' && [ "$(version)" = v1.10 ]; echo $?) "v1.11 liegt als Kandidat bereit, installiert bleibt v1.10"
q0=$(aussen 'wc -l < /home/labor/osv/abfragen.log')
r=$(auftrag lueckenabgleich); echo "  Auftrag: $r"
q1=$(aussen 'wc -l < /home/labor/osv/abfragen.log'); echo "  Abfragen beim ersten/zweiten Lauf: $q0 / $((q1 - q0))"
luecke > "$tmp/l2"; head -1 "$tmp/l2" | sed 's/^/  /'
pruef $(head -1 "$tmp/l2" | grep -q '"geprueft": true' && head -1 "$tmp/l2" | grep -q '"kandidat": "v1.11"' && head -1 "$tmp/l2" | grep -q '"klasse": "version"' && [ $((q1 - q0)) -gt "$q0" ]; echo $?) "SBOM der Freigabe v1.11 geprüft und abgefragt; dieselben Funde, daher weiter neue Version nötig"
profil osv_url null
aussen 'sudo systemctl stop fw-osv'
aussen "sudo sh /home/labor/geraet.sh ab d" >/dev/null 2>&1
a=$(ausfall_seit "$t0"); echo "  DIENST_AUSGEFALLEN seit der Installation: ${a:-keine}"
pruef $([ -z "$a" ]; echo $?) "keine Ausfallmeldung"
apparmor_pruefen "Teil A" 9
;; esac

case $teile in *b*)
echo "== B: Installation v1.9 mit Gerät, Verkehr und Ausgangsverbindung"
aussen 'sudo sh /home/labor/zone-v18.sh lernen' > /dev/null
installieren "$rel19"
pruef $([ "$(innen cat /home/labor/install-1.log.rc)" = 0 ] && [ "$(version)" = v1.9 ]; echo $?) "Installation v1.9: Exitcode 0"
pad oeffnen alt-pad offen > /dev/null 2>&1
gb=$(geraet b)
last b
anbieter_vm
konfig "$tmp/kunde1.conf" "Labor 1" | grep -q '"ok":true' || echo "  Verbindung 1 nicht gespeichert"
bis 120 'anb_frei 1'
sleep 70

echo "== B: Update v1.9 → v1.10"
freigaben v1.10 "$rel110"
t0=$(jetzt); s0=$(date +%s)
update_lauf; rc=$?
echo "  Dauer des Updates: $(( $(date +%s) - s0 )) s"
pruef $([ $rc = 0 ] && [ "$(version)" = v1.10 ]; echo $?) "Update v1.9 → v1.10 läuft durch"
v=$(verkehr); echo "  Datenmenge nach dem Update (runter hoch Stunden): $v"
pruef $(python3 -c "
b=list(map(int,'$v'.split()))
import sys; sys.exit(0 if b[2]==720 and b[0]>=20e6 and b[1]>=5e6 else 1)"; echo $?) "Verkehr aus v1.9 bleibt in der Datenmenge aller Geräte"
tr=$(treiber); echo "  entfernte Pakete im Bündel: ${tr:-keine}"
pad oeffnen alt-pad offen > /dev/null 2>&1
pruef $([ -z "$tr" ] && toplist | grep -q 'alt-pad=2'; echo $?) "Etherpad nach dem Update ohne Treiber, Pads und Zähler erhalten"
vs status | python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print([(a['nr'], a.get('name'), a.get('frei')) for a in d['anbieter']])" > "$tmp/vb"; echo "  Mixer: $(cat "$tmp/vb")"
pruef $(grep -q "(1, 'Labor 1', True)" "$tmp/vb" && vs geraete | grep -q "$gb"; echo $?) "Ausgangsverbindung und Gerät aus v1.9 laufen weiter"
aussen "sudo sh /home/labor/geraet.sh ab b" >/dev/null 2>&1
a=$(ausfall_seit "$t0"); echo "  DIENST_AUSGEFALLEN seit Beginn des Updates: ${a:-keine}"
pruef $([ -z "$a" ]; echo $?) "keine Ausfallmeldung seit dem Update"
apparmor_pruefen "nach dem Update" 9
"$V" rm "$anb" 2>/dev/null
;; esac

echo
echo "Abnahme v1.10: $anzahl Prüfungen, $fails Fehler"
[ $fails = 0 ]
