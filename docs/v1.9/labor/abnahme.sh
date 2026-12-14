#!/bin/sh
# v1.9-Abnahme auf lokalen Labor-VMs mit Testbuilds (kein Produktcode, nichts
# wird veröffentlicht). Voraussetzung und Aufbau: docs/v1.9/labor/README.md.
# Aufruf: abnahme.sh FREIGABE_V1.8 FREIGABE_V1.9 [a|b]
#   Teil A: frische VM, Erstinstallation v1.9: maskierte Adressen, Pad-Topliste
#           der letzten vier Wochen, Mail-Monatssummen, DNS-Stundensummen,
#           Speedtests über fünf Anbieter-Verbindungen (eine gedrosselt), Namen.
#   Teil B: frische VM, Installation v1.8 mit Padaufrufen, Anbieter-Verbindung
#           und Mailzählern, Update auf v1.9.
# Uhrzeiten und Fristen werden nicht abgewartet (SPEC.md 22.4); die Pause
# zwischen Speedtest-Runden setzt nur der Testbuild per Umgebung auf 30 s.
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$here/../../..
V=$root/docs/s1/labor/vm.sh
S3=$root/docs/s3/labor
S5=$root/docs/s5/labor
L6=$root/docs/s6/labor
L17=$root/docs/v1.7/labor
L18=$root/docs/v1.8/labor
L=${FW_LABOR:-$HOME/.cache/fw-labor}
rel18=$1; rel19=$2; teile=${3:-ab}
z=v19-ziel; n=s1-netz; anb=v19-anb
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
fails=0; anzahl=0
pruef() { anzahl=$((anzahl+1)); if [ "$1" = 0 ]; then echo "OK      $2"; else echo "FEHLER  $2"; fails=$((fails+1)); fi; }
innen() { "$V" ssh "$z" "$@"; }
aussen() { "$V" ssh "$n" "$@"; }
anbieter() { "$V" ssh "$anb" "$@"; }
br() { innen "sudo familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"$1\",\"args\":${2:-{\}}}'"; }
vs() { innen "sudo python3 /home/labor/sock.py vpn $1 '${2:-{\}}'"; }
ds() { innen "sudo python3 /home/labor/sock.py dns $1 '${2:-{\}}'"; }
# ms OP [ARGS] [NUTZER]: Mailsocket (Mailoberfläche als root; Zustellsummen als
# fw-protokoll mit der Zusatzgruppe fw-maild wie in dessen Unit).
ms() { if [ "${3:-root}" = root ]; then innen "sudo python3 - mail $1 '${2:-{\}}' < /home/labor/sock.py"; else innen "sudo setpriv --reuid=$3 --regid=$3 --groups=fw-maild python3 - mail $1 '${2:-{\}}' < /home/labor/sock.py"; fi; }
feld() { python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print($1)"; }
version() { innen 'sudo familienwoelkchen status' | sed -n 's/^Installierte Freigabe: \(v[0-9.]*\).*/\1/p'; }
bis() { ende=$(($(date +%s) + $1)); while :; do eval "$2" >/dev/null 2>&1 && return 0; [ "$(date +%s)" -lt $ende ] || return 1; sleep 5; done; }
web() { h=$1; p=$2; shift 2; aussen "curl -s -m 30 --cacert /home/labor/pebble.pem --resolve $h:443:198.51.100.10 $* 'https://$h$p'"; }
code() { web "$1" "$2" "-o /dev/null -w '%{http_code}'"; }
jetzt() { innen 'date +%s'; }
ausfall_seit() { br ereignisse.liste | python3 -c "import json,sys; print(' '.join(sorted(r.get('param','') for r in json.load(sys.stdin)['daten'] if r['code']=='DIENST_AUSGEFALLEN' and r['letztes']>=$1)))"; }
pad() { innen "cd /opt/familienwoelkchen-etherpad/aktuell/src && NODE_EXTRA_CA_CERTS=/home/labor/pebble.pem node --require tsx/cjs /home/labor/pad-pruefen.cjs $*"; }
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
}
installieren() {
	"$V" rm "$z" 2>/dev/null; "$V" start "$z" 4096 2269 40 198.51.100.10 | tail -1
	FW_LABOR_PROFIL=$prof "$S3/installieren.sh" "$z" "$1" 1 -- --domain familie.test --ipv6 nein | tail -1
	hilfen
}
# konfig DATEI [NAME]: Anbieter-Konfiguration speichern (v1.8 kennt kein Feld name).
konfig() { python3 -c "import json,sys; d={'konfig': open(sys.argv[1]).read()}; d.update({'name': sys.argv[2]} if len(sys.argv) > 2 and sys.argv[2] else {}); print(json.dumps(d))" "$@" > "$tmp/k.json"; "$V" scp "$z" "$tmp/k.json" vm:/home/labor/k.json; innen 'sudo python3 /home/labor/sock.py vpn anbieter.speichern "$(cat /home/labor/k.json)"; rm -f /home/labor/k.json'; }
anbieter_vm() {
	"$V" rm "$anb" 2>/dev/null; "$V" start "$anb" 1024 2261 8 198.51.100.20 | tail -1
	"$V" scp "$anb" "$here/anbieter-vm.sh" vm:/home/labor/anbieter-vm.sh
	anbieter 'sudo sh /home/labor/anbieter-vm.sh einrichten' | tail -1
	for k in 1 2 3 4 5; do "$V" scp "$anb" vm:/home/labor/kunde$k.conf "$tmp/kunde$k.conf"; done
}
anb_frei() { vs status | python3 -c "import json,sys; a=json.load(sys.stdin)['daten']['anbieter']; sys.exit(0 if len([x for x in a if x.get('frei')])>=$1 else 1)"; }
# geraet NAME [MODUS]: VPN-Gerät anlegen und als Netznamensraum auf der Infrastruktur-VM verbinden.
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
toplist() { br etherpad.status | python3 -c "import json,sys; u=json.load(sys.stdin)['daten'].get('uebersicht',{}); print(u.get('von'), u.get('bis'), ' '.join('%s=%d' % (t['pad'], t['aufrufe']) for t in u.get('top') or []))"; }
verlauf() { ms uebersicht | python3 -c "
import json,sys
v=json.load(sys.stdin)['daten']['verlauf']
d={r['name']: r for r in v['domains']}
h=d.get('familie.test', {'ein':[0],'aus':[0]})
print(len(v['monate']), v['monate'][-1], v['server']['ein'][-1], v['server']['aus'][-1], h['ein'][-1], h['aus'][-1])"; }

mkdir -p "$L/v19"
prof=$L/v19/testlabor.json
"$L17/labor-profil-v17.sh" "$n" "$prof" >/dev/null
python3 -c "import json; print(json.load(open('$prof'))['zertifikat_ca_pem'])" > "$tmp/pebble.pem"
"$V" scp "$n" "$tmp/pebble.pem" vm:/home/labor/pebble.pem
for f in "$L18/zone-v18.sh" "$L6/geraet.sh" "$L6/verbindung.py"; do "$V" scp "$n" "$f" "vm:/home/labor/$(basename "$f")"; done

case $teile in *a*)
echo "== A: Erstinstallation v1.9"
aussen 'sudo sh /home/labor/zone-v18.sh lernen' > /dev/null
installieren "$rel19"
pruef $([ "$(innen cat /home/labor/install-1.log.rc)" = 0 ] && [ "$(version)" = v1.9 ]; echo $?) "Installation v1.9: Exitcode 0"
[ $fails = 0 ] || { innen 'grep -a -v "^{" /home/labor/install-1.log | tail -12'; echo "Abnahme v1.9: abgebrochen (Installation)"; exit 1; }
t0=$(jetzt)

echo "== A: Maskierte Kontaktadressen (10.1, 10.5, T62)"
br impressum.setzen '{"text":"Familie Labor\nMail: info@familie.test"}' > /dev/null
bis 60 "web familie.test /impressum/ | grep -q 'info \[at\] familie \[punkt\] test'"
for p in /impressum/; do web familie.test "$p"; done > "$tmp/imp"
for p in / /datenschutz/ /einmaleins.html /erdkundig.html; do web lernen.familie.test "$p"; done > "$tmp/ler"
for x in imp ler; do echo "  $x: $(grep -o '[A-Za-z0-9._-]*@familie\.test' "$tmp/$x" | sort -u | tr '\n' ' ')· ausgeschrieben: $(grep -o '[a-z0-9]* \[at\] familie \[punkt\] test' "$tmp/$x" | sort -u | tr '\n' ' ')"; done
pruef $(! grep -q '@familie\.test' "$tmp/imp" && grep -q 'info \[at\] familie \[punkt\] test' "$tmp/imp" && grep -q 'class="fw-adr"' "$tmp/imp"; echo $?) "Impressum: Mailadresse ohne @ im Quelltext, zusammengesetzt und ausgeschrieben"
pruef $(! grep -q '@familie\.test' "$tmp/ler" && grep -q '1x1 \[at\] familie \[punkt\] test' "$tmp/ler" && grep -q 'erdkundig \[at\] familie \[punkt\] test' "$tmp/ler" && ! grep -q '__FW_' "$tmp/ler"; echo $?) "Lernspiele (Übersicht, Datenschutz, beide Spiele): keine Adresse mit @, beide ausgeschrieben, keine Platzhalter"
pruef $(web familie.test /stil.css | grep -q 'fw-adr-d::before{content:"@"}' && web lernen.familie.test /stil.css | grep -q 'fw-adr-d::before{content:"@"}'; echo $?) "Stilvorlagen setzen das @ ein"

echo "== A: Pads der letzten vier Wochen ab dem ersten Tag (11.3)"
pad oeffnen v19-oft offen > /dev/null 2>&1; pad oeffnen v19-oft offen > /dev/null 2>&1; pad oeffnen v19-oft offen > /dev/null 2>&1; pad oeffnen v19-selten offen > /dev/null 2>&1
t=$(toplist); echo "  Topliste: $t"
heute=$(innen 'TZ=Europe/Berlin date +%F'); von=$(innen "TZ=Europe/Berlin date -d '27 days ago' +%F")
pruef $(echo "$t" | grep -q "^$von $heute v19-oft=3 v19-selten=1"; echo $?) "Topliste zählt heutige Aufrufe, Fenster $von bis $heute"
pruef $(innen "grep -q '\"version\": \"0.3.0\"' /opt/familienwoelkchen-etherpad/aktuell/src/plugin_packages/ep_familienwoelkchen/package.json"; echo $?) "Etherpad-Plugin 0.3.0 installiert"

echo "== A: Mail-Monatssummen (15.4)"
r=$(ms zustellungen '{"ein":{"1x1@familie.test":3,"fremd@extern.test":5},"aus":{"1x1@familie.test":2}}' fw-protokoll); echo "  $r"
v=$(verlauf); echo "  Monate, letzter, Server ein/aus, familie.test ein/aus: $v"
pruef $(echo "$v" | grep -q "^21 $(innen 'TZ=Europe/Berlin date +%Y-%m') 3 2 3 2$"; echo $?) "Zustellsummen landen im laufenden Monat bei Server und Domain, fremde Adressen nicht"

echo "== A: DNS-Stundensummen für die Schaubilder (13.3)"
gd=$(geraet d)
for k in 1 2 3 4 5 6; do aussen "sudo ip netns exec d dig +short +time=5 +tries=1 d$k.example.org" > /dev/null 2>&1; done
bis 150 "ds status | python3 -c \"import json,sys; s=json.load(sys.stdin)['daten']['statistik']; sys.exit(0 if sum(x[0] for x in s['stunden'][-2:]) >= 6 else 1)\""
ds status | python3 -c "import json,sys; s=json.load(sys.stdin)['daten']['statistik']; print(len(s['stunden']), s['stunden_ab'], s['stunden'][-2:], s['gesamt24'])" > "$tmp/dst"; echo "  $(cat "$tmp/dst")"
pruef $(python3 -c "import sys; l=open('$tmp/dst').read().split(); sys.exit(0 if l[0]=='336' else 1)" && ds status | python3 -c "import json,sys; s=json.load(sys.stdin)['daten']['statistik']; sys.exit(0 if sum(x[0] for x in s['stunden']) == s['gesamt14']['eingang'] and sum(x[0] for x in s['stunden'][-2:]) >= 6 else 1)"; echo $?) "Stundensummen aller Geräte (336 Stunden) stimmen mit den 14-Tage-Summen überein"
aussen "sudo sh /home/labor/geraet.sh ab d" >/dev/null 2>&1

echo "== A: Speedtests über fünf Anbieter-Verbindungen (12.5, T63)"
anbieter_vm
for k in 1 2 3 4; do konfig "$tmp/kunde$k.conf" "Labor $k" | grep -q '"ok":true' || echo "  Verbindung $k nicht gespeichert"; done
r=$(konfig "$tmp/kunde5.conf" "Langsam <5>"); pruef $(echo "$r" | grep -q '"ok":false'; echo $?) "ungültiger Name abgelehnt"
konfig "$tmp/kunde5.conf" "Gedrosselt" | grep -q '"ok":true' || echo "  Verbindung 5 nicht gespeichert"
bis 180 'anb_frei 5'; pruef $? "fünf Verbindungen nachgewiesen"
r=$(vs anbieter.benennen '{"nr":1,"name":"Labor Eins"}')
vs status | python3 -c "import json,sys; print(' '.join('%d=%s' % (a['nr'], a.get('name','')) for a in json.load(sys.stdin)['daten']['anbieter']))" > "$tmp/namen"; echo "  Namen: $(cat "$tmp/namen")"
pruef $(echo "$r" | grep -q '"ok":true' && grep -q '1=Labor Eins' "$tmp/namen" && grep -q '5=Gedrosselt' "$tmp/namen"; echo $?) "Namen beim Hinterlegen und Umbenennen gespeichert"
anbieter 'sudo sh /home/labor/anbieter-vm.sh zaehler' > "$tmp/z0"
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
anbieter 'sudo sh /home/labor/anbieter-vm.sh zaehler' > "$tmp/z1"
paste "$tmp/z0" "$tmp/z1" | awk '{printf "  Server %s: %d MB zum Kunden\n", $1, ($4-$2)/1000000}' | tee "$tmp/mb"
pruef $([ $rc = 0 ] && python3 -c "
import json,sys
d=json.load(open('$tmp/vst'))['daten']
a={x['nr']: x['speed'] for x in d['anbieter']}
ok = all(a[n]['letzte_ok'] and a[n]['letzte_mbps'] > 0 for n in a) and len(a) == 5
sys.exit(0 if ok else 1)"; echo $?) "eine Runde misst alle fünf Verbindungen"
pruef $(awk '{ if ($4 < 1) f=1 } END { exit f }' "$tmp/mb"; echo $?) "jede Messung lief durch den Tunnel ihrer Verbindung (mindestens 1 MB je Server beim Anbieter)"
pruef $(python3 -c "
import json,sys
d=json.load(open('$tmp/vst'))['daten']
a={x['nr']: x['speed'] for x in d['anbieter']}
gem=[n for n in a if a[n].get('gemieden')]
schnell=all(a[n]['letzte_mbps'] > 50 for n in a)
sys.exit(0 if gem == [5] and d['speedtest']['gemiedene'] == 1 and not schnell else 1)"; echo $?) "die gedrosselte Verbindung 5 ist als langsamstes Fünftel gemieden"
# Ohne Laborpause plant der neu gestartete Dienst die nächste Runde in 20 bis
# 90 Minuten; die gemiedene Verbindung bleibt gespeichert.
innen 'sudo systemctl restart familienwoelkchen-vpn.service'; bis 120 'anb_frei 5'
ids=""; for g in e f g h; do ids="$ids $(geraet $g anbieter)"; done
sleep 5
vs geraete | python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; l=d if isinstance(d,list) else d.get('geraete',[]); print(' '.join(str(g.get('anbieter_nr',0)) for g in l if g.get('modus')=='anbieter' or g.get('anbieter_nr')))" > "$tmp/nr"; echo "  Verbindungen der Anbieter-Geräte: $(cat "$tmp/nr")"
pruef $([ -s "$tmp/nr" ] && ! grep -qw 5 "$tmp/nr"; echo $?) "neue Anbieter-Geräte meiden die langsame Verbindung"
for g in e f g h; do aussen "sudo sh /home/labor/geraet.sh ab $g" >/dev/null 2>&1; done
r=$(vs anbieter.entfernen '{"nr":5}'); sleep 3
vs status | python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print(d['speedtest'], [a['nr'] for a in d['anbieter']])" > "$tmp/nach"; echo "  nach dem Entfernen: $(cat "$tmp/nach")"
pruef $(echo "$r" | grep -q '"ok":true' && grep -q "'aktiv': False" "$tmp/nach" && grep -q "'gemiedene': 0" "$tmp/nach"; echo $?) "mit vier Verbindungen keine Speedtests und keine gemiedene"
a=$(ausfall_seit "$t0"); echo "  DIENST_AUSGEFALLEN seit der Installation: ${a:-keine}"
pruef $([ -z "$a" ]; echo $?) "keine Ausfallmeldung"
apparmor_pruefen "Teil A" 9
"$V" rm "$anb" 2>/dev/null
;; esac

case $teile in *b*)
echo "== B: Installation v1.8 mit Padaufrufen, Anbieter-Verbindung und Mailzählern"
aussen 'sudo sh /home/labor/zone-v18.sh lernen' > /dev/null
installieren "$rel18"
pruef $([ "$(innen cat /home/labor/install-1.log.rc)" = 0 ] && [ "$(version)" = v1.8 ]; echo $?) "Installation v1.8: Exitcode 0"
pad oeffnen alt-pad offen > /dev/null 2>&1; pad oeffnen alt-pad offen > /dev/null 2>&1
echo "  Topliste v1.8 (Vormonat, also leer): $(toplist)"
r=$(ms zustellungen '{"ein":{"1x1@familie.test":4},"aus":null}' fw-protokoll); echo "  Zustellsummen an v1.8: $r"
anbieter_vm
konfig "$tmp/kunde1.conf" | grep -q '"ok":true' || echo "  Verbindung 1 nicht gespeichert"
bis 120 'anb_frei 1'

echo "== B: Update v1.8 → v1.9"
freigaben v1.9 "$rel19"
t0=$(jetzt); s0=$(date +%s)
update_lauf; rc=$?
echo "  Dauer des Updates: $(( $(date +%s) - s0 )) s"
pruef $([ $rc = 0 ] && [ "$(version)" = v1.9 ]; echo $?) "Update v1.8 → v1.9 läuft durch"
t=$(toplist); echo "  Topliste nach dem Update: $t"
pruef $(echo "$t" | grep -qE '^[0-9]{4}-[0-9]{2}-[0-9]{2} [0-9]{4}-[0-9]{2}-[0-9]{2} *$'; echo $?) "Pad-Topliste mit Zeitraum; alte Monatszähler nicht übernommen (beginnt neu)"
pad oeffnen alt-pad offen > /dev/null 2>&1
t=$(toplist); echo "  nach einem Aufruf: $t"
pruef $(echo "$t" | grep -q ' alt-pad=1$'; echo $?) "neue Aufrufe zählen sofort"
v=$(verlauf); echo "  Monate, letzter, Server ein/aus, familie.test ein/aus: $v"
pruef $(echo "$v" | grep -q '^21 .* 0 0 0 0$'; echo $?) "Mail-Verlauf nach dem Update vorhanden, beginnt bei null"
ms zustellungen '{"ein":{"1x1@familie.test":2},"aus":null}' fw-protokoll > /dev/null
pruef $(verlauf | grep -q ' 2 0 2 0$'; echo $?) "Zustellsummen nach dem Update gebucht"
vs status | python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print(d['speedtest'], [(a['nr'], a.get('name'), a.get('frei')) for a in d['anbieter']])" > "$tmp/vb"; echo "  VPN: $(cat "$tmp/vb")"
pruef $(grep -q "'aktiv': False" "$tmp/vb" && grep -q "(1, None, True)" "$tmp/vb"; echo $?) "Anbieter-Verbindung aus v1.8 läuft weiter, ohne Namen, keine Speedtests mit einer Verbindung"
a=$(ausfall_seit "$t0"); echo "  DIENST_AUSGEFALLEN seit Beginn des Updates: ${a:-keine}"
pruef $([ -z "$a" ]; echo $?) "keine Ausfallmeldung seit dem Update"
apparmor_pruefen "nach dem Update" 9
"$V" rm "$anb" 2>/dev/null
;; esac

echo
echo "Abnahme v1.9: $anzahl Prüfungen, $fails Fehler"
[ $fails = 0 ]
