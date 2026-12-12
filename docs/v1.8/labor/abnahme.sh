#!/bin/sh
# v1.8-Abnahme auf lokalen Labor-VMs mit Testbuilds (kein Produktcode, nichts
# wird veröffentlicht). Voraussetzung und Aufbau: docs/v1.8/labor/README.md.
# Aufruf: abnahme.sh FREIGABE_V1.7 FREIGABE_V1.8 [a|b]
#   Teil A: frische VM, Erstinstallation v1.8 mit lernen.familie.test:
#           Lernspiele von außen, Adminfunktionen, Kontaktadressen, Rechte,
#           Sicherung, Tor-DNS je Gerät, Ab- und Wiederwahl, Wiederherstellung.
#   Teil B: frische VM, Installation v1.7 mit Domain-Abkürzung auf den
#           1x1-Trainer, Update auf v1.8 ohne DNS-Eintrag lernen, dann mit.
# Uhrzeiten und Fristen werden nicht abgewartet (SPEC.md 22.4).
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$here/../../..
V=$root/docs/s1/labor/vm.sh
S3=$root/docs/s3/labor
L6=$root/docs/s6/labor
L17=$root/docs/v1.7/labor
L=${FW_LABOR:-$HOME/.cache/fw-labor}
rel17=$1; rel18=$2; teile=${3:-ab}
z=v18-ziel; n=s1-netz
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
fails=0; anzahl=0
pruef() { anzahl=$((anzahl+1)); if [ "$1" = 0 ]; then echo "OK      $2"; else echo "FEHLER  $2"; fails=$((fails+1)); fi; }
# zeilen DATEI: übernimmt die OK/FEHLER-Zeilen eines Hilfsskripts.
zeilen() { while IFS= read -r l; do case $l in "OK      "*) pruef 0 "${l#OK      }" ;; "FEHLER  "*) pruef 1 "${l#FEHLER  }" ;; *) echo "  $l" ;; esac; done < "$1"; }
innen() { "$V" ssh "$z" "$@"; }
aussen() { "$V" ssh "$n" "$@"; }
br() { innen "sudo familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"$1\",\"args\":${2:-{\}}}'"; }
vs() { innen "sudo python3 /home/labor/sock.py vpn $1 '${2:-{\}}'"; }
# la OP [ARGS]: Verwaltungssocket der Lernspiele als fw-admin (wie der Adminbereich).
la() { innen "sudo -u fw-admin python3 - lernen $1 '${2:-{\}}' < /home/labor/sock.py"; }
feld() { python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print($1)"; }
version() { innen 'sudo familienwoelkchen status' | sed -n 's/^Installierte Freigabe: \(v[0-9.]*\).*/\1/p'; }
bis() { ende=$(($(date +%s) + $1)); while :; do eval "$2" >/dev/null 2>&1 && return 0; [ "$(date +%s)" -lt $ende ] || return 1; sleep 5; done; }
web() { h=$1; p=$2; shift 2; aussen "curl -s -m 30 --cacert /home/labor/pebble.pem --resolve $h:443:198.51.100.10 $* 'https://$h$p'"; }
code() { web "$1" "$2" "-o /dev/null -w '%{http_code}'"; }
jetzt() { innen 'date +%s'; }
offen() { br ereignisse.liste | python3 -c "import json,sys; print(' '.join(sorted(r['code']+'/'+(r.get('param') or '') for r in json.load(sys.stdin)['daten'] if r['code'].startswith('$1') and not r.get('behoben'))))"; }
ausfall_seit() { br ereignisse.liste | python3 -c "import json,sys; print(' '.join(sorted(r.get('param','') for r in json.load(sys.stdin)['daten'] if r['code']=='DIENST_AUSGEFALLEN' and r['letztes']>=$1)))"; }
auftrag() {
	id=""; k=0; while [ -z "$id" ] && [ $k -lt 120 ]; do
		id=$(br job.starten "{\"art\":\"$1\"}" | feld "d['id']" 2>/dev/null); [ -n "$id" ] || { sleep 5; k=$((k+5)); }
	done
	i=0; while [ $i -lt 900 ]; do
		br job.status "{\"id\":$id}" > "$tmp/js"
		python3 -c "import json,sys; sys.exit(0 if json.load(open('$tmp/js'))['daten']['zustand'] in ('succeeded','failed','cancelled','rolled_back') else 1)" && break
		sleep 3; i=$((i+3))
	done
	python3 -c "import json; d=json.load(open('$tmp/js'))['daten']; print(d['zustand'], d.get('fehlercode') or '-', (d.get('ergebnis') or '')[:200])"
}
# letzter_auftrag ART: wartet auf den jüngsten Auftrag dieser Art (etwa einen angestoßenen).
letzter_auftrag() {
	bis "${2:-600}" "br jobs.liste | python3 -c \"import json,sys; l=sorted((j for j in json.load(sys.stdin)['daten'] if j['art']=='$1'), key=lambda j: j['id']); sys.exit(0 if l and l[-1]['zustand'] in ('succeeded','failed','cancelled','rolled_back') else 1)\""
	br jobs.liste | python3 -c "import json,sys; l=sorted((j for j in json.load(sys.stdin)['daten'] if j['art']=='$1'), key=lambda j: j['id']); print(l[-1]['zustand'] if l else 'keiner')"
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
	innen "sudo python3 -I /home/labor/profil-setzen.py freigabe_quelle '\"http://198.51.100.2:8080/\"'"
	# Ein Testbuild liest das Laborprofil beim Start: Ein noch laufender
	# Jobausführer kennt die Freigabequelle nicht und fragte GitHub.
	bis 600 '! innen "pgrep -f \"[f]amilienwoelkchen jobs-ausfuehren\"" | grep -q .'
	sleep 3
}
hilfen() {
	sed 's|^pfad = {|pfad = {"mail": "/run/familienwoelkchen-maild/mail.sock", "lernen": "/run/familienwoelkchen-lernen/rpc.sock", |' "$L6/sock.py" > "$tmp/sock.py"
	"$V" scp "$z" "$tmp/sock.py" vm:/home/labor/sock.py
	"$V" scp "$z" "$S3/profil-setzen.py" vm:/home/labor/profil-setzen.py
	"$V" scp "$z" "$tmp/pebble.pem" vm:/home/labor/pebble.pem
}
installieren() {
	"$V" rm "$z" 2>/dev/null; "$V" start "$z" 4096 2268 40 198.51.100.10 | tail -1
	FW_LABOR_PROFIL=$prof "$S3/installieren.sh" "$z" "$1" 1 -- --domain familie.test --ipv6 nein | tail -1
	hilfen
}
lernen_aktiv() { innen 'sudo cat /etc/familienwoelkchen/lernen/pruefung.json' | python3 -c "import json,sys; d=json.load(sys.stdin); print('aktiv' if d.get('aktiv') else 'inaktiv', 'zertifikat' if d.get('zertifikat') else 'ohne-zertifikat', ';'.join(d.get('befund') or []))"; }
aliase() { innen "sudo python3 -c \"import sqlite3; c=sqlite3.connect('file:/var/lib/familienwoelkchen-maild/mail.db?mode=ro', uri=True); print(' '.join(sorted(r[0]+('(gesperrt)' if r[1] else '') for r in c.execute('select a.localpart, a.blocked from alias a join domain d on d.id=a.domain_id where d.is_primary=1'))))\""; }

mkdir -p "$L/v18"
prof=$L/v18/testlabor.json
"$L17/labor-profil-v17.sh" "$n" "$prof" >/dev/null
python3 -c "import json; print(json.load(open('$prof'))['zertifikat_ca_pem'])" > "$tmp/pebble.pem"
"$V" scp "$n" "$tmp/pebble.pem" vm:/home/labor/pebble.pem
for f in "$here/zone-v18.sh" "$here/api-pruefen.py" "$L6/geraet.sh" "$L6/verbindung.py"; do "$V" scp "$n" "$f" "vm:/home/labor/$(basename "$f")"; done
frage=$(python3 -c "import json; print(json.load(open('$root/internal/lernen/erdkundig_katalog.json'))['varianten'][0]['fragen'][0])")

case $teile in *a*)
echo "== A: Erstinstallation v1.8 mit lernen.familie.test"
aussen 'sudo sh /home/labor/zone-v18.sh lernen' > /dev/null
installieren "$rel18"
pruef $([ "$(innen cat /home/labor/install-1.log.rc)" = 0 ] && [ "$(version)" = v1.8 ]; echo $?) "Installation v1.8: Exitcode 0"
[ $fails = 0 ] || { innen 'grep -a -v "^{" /home/labor/install-1.log | tail -12'; echo "Abnahme v1.8: abgebrochen (Installation)"; exit 1; }
t0=$(jetzt)
innen 'for u in familienwoelkchen-lernen.socket familienwoelkchen-lernen.service; do echo "$u $(systemctl is-active $u) $(systemctl is-enabled $u)"; done' > "$tmp/u"; sed 's/^/  /' "$tmp/u"
la=$(lernen_aktiv); echo "  Prüfung: $la; offen: $(offen LERNEN_)"
pruef $([ "$(grep -c ' active enabled$' "$tmp/u")" = 2 ] && echo "$la" | grep -q '^aktiv zertifikat' && [ -z "$(offen LERNEN_DNS)" ]; echo $?) "Lernspiele gewählt, Socket und Dienst aktiv, lernen. aktiv mit Zertifikat"
innen "sudo sh -c 'p=\$(systemctl show -p MainPID --value familienwoelkchen-lernen); echo \$(ps -o user= -p \$p) \$(grep -E \"^(CapEff|NoNewPrivs):\" /proc/\$p/status | tr -s \"\t\" \" \" | tr \"\n\" \" \") \$(cat /proc/\$p/attr/current); stat -c \"%U:%G %a %n\" /var/lib/familienwoelkchen-lernen/lernen.db /etc/familienwoelkchen/geheim/lernen-codes.key; nsenter -t \$p -n ip -br link | wc -l'" > "$tmp/s"; sed 's/^/  /' "$tmp/s"
pruef $(grep -q '^fw-lernen CapEff: 0000000000000000 NoNewPrivs: 1 familienwoelkchen-lernen (enforce)' "$tmp/s" && grep -q '^fw-lernen:fw-lernen-rpc 600 /var/lib/familienwoelkchen-lernen/lernen.db' "$tmp/s" && grep -q '^root:root 600 /etc/familienwoelkchen/geheim/lernen-codes.key' "$tmp/s" && [ "$(tail -1 "$tmp/s")" = 1 ]; echo $?) "Dienst als fw-lernen ohne Capabilities unter AppArmor, nur Loopback im Netz; Datenbank 0600, Codeschlüssel nur root"
r=$(innen 'for u in caddy fw-admin fw-nextcloud; do sudo -u $u cat /var/lib/familienwoelkchen-lernen/lernen.db >/dev/null 2>&1 && echo "$u liest DB"; sudo -u $u cat /etc/familienwoelkchen/geheim/lernen-codes.key >/dev/null 2>&1 && echo "$u liest Schlüssel"; done; true')
pruef $([ -z "$r" ]; echo $?) "Datenbank und Codeschlüssel für Caddy, Verwaltung und Nextcloud unlesbar${r:+ ($r)}"

echo "== A: Seiten, Weiterleitungen, Kontaktadressen"
for p in / /datenschutz/ /einmaleins.html /erdkundig.html /einmaleins.webmanifest /sw.js /stil.css; do echo "  lernen$p: $(code lernen.familie.test "$p")"; done > "$tmp/c"; cat "$tmp/c"
pruef $([ "$(grep -c ': 200$' "$tmp/c")" -ge 6 ]; echo $?) "Seiten der Lernspiele erreichbar"
web lernen.familie.test /datenschutz/ > "$tmp/ds"; web lernen.familie.test /einmaleins.html > "$tmp/ee"; web lernen.familie.test /erdkundig.html > "$tmp/erd"
pruef $(grep -q '1x1@familie.test' "$tmp/ds" && grep -q 'erdkundig@familie.test' "$tmp/ds" && grep -q '1x1@familie.test' "$tmp/ee" && grep -q 'erdkundig@familie.test' "$tmp/erd" && ! grep -q '__FW_' "$tmp/ee" "$tmp/erd" "$tmp/ds"; echo $?) "Datenschutzseite und Spiele nennen die Kontaktadressen, keine offenen Platzhalter"
c=$(code fremd.familie.test / ); echo "  fremder Name unter dem Zertifikat: $c"
for w in einmaleins erdkundig; do web familie.test "/werkzeuge/$w.html" "-o /dev/null -w '%{http_code} %{redirect_url}\n'"; done > "$tmp/w"; sed 's/^/  /' "$tmp/w"
pruef $(grep -qx '301 https://lernen.familie.test/einmaleins.html' "$tmp/w" && grep -qx '301 https://lernen.familie.test/erdkundig.html' "$tmp/w"; echo $?) "alte Adressen unter /werkzeuge/ leiten mit 301 weiter"
pruef $(web familie.test /sonstiges/ | grep -q 'https://lernen.familie.test/'; echo $?) "„Sonstiges“ verlinkt die Lernspiele"
a=$(aliase); echo "  Aliase der Hauptdomain: $a"
pruef $(echo " $a " | grep -q ' 1x1 ' && echo " $a " | grep -q ' erdkundig '; echo $?) "Kontaktadressen 1x1@ und erdkundig@ angelegt, nicht gesperrt"

echo "== A: Einladungscodes, Konten und Bestenliste von außen"
la stapel.anlegen '{"bezeichnung":"Labor 3b","anzahl":3}' > "$tmp/st.json"
c1=$(feld "d['codes'][0]" < "$tmp/st.json"); c2=$(feld "d['codes'][1]" < "$tmp/st.json")
pruef $([ "$(feld "len(d['codes'])" < "$tmp/st.json")" = 3 ] && echo "$c1" | grep -qE '^[A-Z0-9]{3}-[A-Z0-9]{3}-[A-Z0-9]{3}-[A-Z0-9]{3}$'; echo $?) "Stapel mit drei Codes angelegt (angezeigt in Dreiergruppen)"
r=$(innen "sudo python3 -c \"import sqlite3; c=sqlite3.connect('file:/var/lib/familienwoelkchen-lernen/lernen.db?mode=ro', uri=True); print(c.execute('select count(*) from code').fetchone()[0])\"");
pruef $(! innen "sudo grep -c '$(echo "$c1" | tr -d -)' /var/lib/familienwoelkchen-lernen/lernen.db" | grep -qv '^0$' && [ "$r" = 3 ]; echo $?) "Codes nur als Prüfwert in der Datenbank ($r Einträge, kein Klartext)"
r=$(la stapel.anlegen '{"bezeichnung":"zu viel","anzahl":501}'); pruef $(echo "$r" | grep -q '"ok":false'; echo $?) "Stapel über 500 Codes abgewiesen"
aussen "python3 /home/labor/api-pruefen.py teil1 /home/labor/api.json '$c1' '$c2' '$frage'" > "$tmp/api1" 2>&1; zeilen "$tmp/api1"
la konten > "$tmp/k"; id1=$(feld "[k['id'] for k in d if k['name']=='labor_ole8'][0]" < "$tmp/k")
la statistik > "$tmp/stat"; python3 -c "import json; d=json.load(open('$tmp/stat'))['daten']; print('  Statistik Konten:', d['konten'])"
pruef $(feld "d['konten']['Verborgen']" < "$tmp/stat" | grep -qx True; echo $?) "Statistik verbirgt Werte unter 5"
r=$(la konto.passwort "{\"id\":$id1,\"passwort\":\"labor-neu-77\"}"); pruef $(echo "$r" | grep -q '"ok":true'; echo $?) "Admin setzt ein neues Passwort"
aussen "python3 /home/labor/api-pruefen.py teil2 /home/labor/api.json labor-neu-77" > "$tmp/api2" 2>&1; zeilen "$tmp/api2"
pruef $(la konten | feld "[k['deaktiviert'] for k in d if k['name']=='labor_zwei'][0]" | grep -qx True; echo $?) "Selbstlöschung: Konto im Adminbereich deaktiviert"
aussen "python3 /home/labor/api-pruefen.py teil3 /home/labor/api.json" > "$tmp/api3" 2>&1; zeilen "$tmp/api3"
pruef $(la konten | feld "[k['deaktiviert'] for k in d if k['name']=='labor_zwei'][0]" | grep -qx False; echo $?) "nach der Anmeldung wieder aktiv"
r=$(innen "sudo grep -a -c -E '198\.51\.100\.[0-9]+|10\.0\.2\.[0-9]+' /var/lib/familienwoelkchen-lernen/lernen.db /var/lib/familienwoelkchen-lernen/lernen.db-wal 2>/dev/null | awk -F: '{s+=\$2} END {print s+0}'")
pruef $([ "$r" = 0 ]; echo $?) "keine IP-Adressen in der Datenbank der Lernspiele"

echo "== A: Kleine Sicherung mit den Lernspielen"
age-keygen -pq=false -o "$tmp/k.txt" 2>/dev/null; empf=$(age-keygen -y "$tmp/k.txt")
br sicherung.empfaenger "{\"empfaenger\":\"$empf\"}" >/dev/null
r=$(auftrag sicherung-klein); echo "  $r"
innen 'sudo sh -c "cat \$(ls -t /var/lib/familienwoelkchen-admin/sicherungen/*.age | head -1)"' > "$tmp/s.age"
age -d -i "$tmp/k.txt" "$tmp/s.age" | tar -t > "$tmp/inhalt"
age -d -i "$tmp/k.txt" "$tmp/s.age" | tar -xO --wildcards '*manifest*' 2>/dev/null > "$tmp/manifest"
grep '^lernen' "$tmp/inhalt" | sed 's/^/  /'
pruef $(echo "$r" | grep -q '^succeeded' && grep -q '^lernen/lernen.db$' "$tmp/inhalt" && ! grep -q 'codes.key\|lernen-codes' "$tmp/inhalt" && grep -q 'Schlüssel der Einladungscodes' "$tmp/manifest"; echo $?) "Sicherung enthält die Datenbank der Lernspiele, nicht den Codeschlüssel (Ausschluss im Manifest)"
"$V" scp "$z" "$tmp/s.age" vm:/home/labor/s.age; "$V" scp "$z" "$tmp/k.txt" vm:/home/labor/k.txt

echo "== A: Tor-DNS je Gerät getrennt (14, T58)"
for g in t u; do aussen "sudo sh /home/labor/geraet.sh ab $g" >/dev/null 2>&1; done
neu() {
	pub=$(aussen "umask 077; wg genkey > /home/labor/$1.key; wg pubkey < /home/labor/$1.key")
	vs anlegen "{\"name\":\"Labor $1\",\"public_key\":\"$pub\",\"ablauf\":0}" > "$tmp/$1.json"
	python3 -c "import json; d=json.load(open('$tmp/$1.json'))['daten']; open('$tmp/$1.conf','w').write(d['konfig']); g=d['geraet']; print(g['id'], g['adressen'][0])" > "$tmp/$1.id" || { cat "$tmp/$1.json"; return 1; }
	"$V" scp "$n" "$tmp/$1.conf" "vm:/home/labor/$1.conf"
	aussen "sudo sh -c 'sed -i \"s|<PRIVATER_SCHLUESSEL>|\$(cat /home/labor/$1.key)|\" /home/labor/$1.conf; sh /home/labor/geraet.sh auf $1 /home/labor/$1.conf'" >/dev/null
	vs modus "{\"id\":\"$(cut -d' ' -f1 "$tmp/$1.id")\",\"modus\":\"tor\"}" > /dev/null
}
neu t; neu u
pruef $(bis 300 "innen 'sudo python3 /home/labor/sock.py dns tor.pruefen' | grep -q '\"ok\":true'"; echo $?) "Tor-Pfad des DNS-Filters antwortet (Bootstrap)"
innen 'command -v tcpdump >/dev/null || sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -q tcpdump >/dev/null 2>&1'
innen "sudo grep -E '^(DNSPort|TransPort)' /etc/familienwoelkchen/torrc" | sed 's/^/  /'
innen "sudo systemd-run -q --unit fw-mit-lo tcpdump -q -Z root -s 0 -U -i lo -w /root/mit-lo.pcap 'udp port 9053'"; sleep 2
m=fwlabor$(date +%s)
for g in t u; do for k in 1 2 3; do aussen "sudo ip netns exec $g dig +time=8 +tries=1 $g$k-$m.example.org" | sed -n 's/.*status: \([A-Z]*\),.*/\1/p'; done; done > "$tmp/rc"
sleep 2; innen 'sudo systemctl stop fw-mit-lo'
innen "sudo tcpdump -n -T domain -r /root/mit-lo.pcap 2>/dev/null" | python3 -c "
import re, sys
q = {}
for z in sys.stdin:
    m = re.search(r'IP (\d+\.\d+\.\d+\.\d+)\.\d+ > 127\.0\.0\.1\.9053: .*? A+\? ([tu])\d-$m', z)
    if m:
        q.setdefault(m.group(2), set()).add(m.group(1))
for g in sorted(q):
    print(g, ' '.join(sorted(q[g])))
" > "$tmp/quellen"
echo "  Antworten: $(tr '\n' ' ' < "$tmp/rc")"; sed 's/^/  Absender von Gerät /' "$tmp/quellen"
pruef $([ "$(grep -c '^NOERROR\|^NXDOMAIN' "$tmp/rc")" = 6 ]; echo $?) "beide Tor-Geräte bekommen Antworten über Tor"
pruef $(python3 -c "
import sys
l = dict(z.split(' ', 1) for z in open('$tmp/quellen').read().split('\n') if z)
t, u = l.get('t', '').split(), l.get('u', '').split()
ok = len(t) == 1 and len(u) == 1 and t != u and all(a.startswith('127.53.') for a in t + u)
sys.exit(0 if ok else 1)"; echo $?) "je Gerät genau eine eigene Absenderadresse 127.53.x.y an Tors DNSPort, nie 127.0.0.1"
for g in t u; do aussen "sudo sh /home/labor/geraet.sh ab $g" >/dev/null 2>&1; done

echo "== A: Abwahl, Wiederherstellung und Wiederwahl"
t1=$(jetzt)
r=$(auftrag lernen-abwahl); echo "  $r"
innen 'systemctl is-active familienwoelkchen-lernen.socket familienwoelkchen-lernen.service; systemctl is-enabled familienwoelkchen-lernen.socket familienwoelkchen-lernen.service; sudo ls /var/lib/familienwoelkchen-lernen/lernen.db 2>&1 | grep -c "No such\|Datei oder"' > "$tmp/abw"; tr '\n' ' ' < "$tmp/abw"; echo
c=$(code lernen.familie.test /); w=$(code familie.test /werkzeuge/einmaleins.html)
echo "  lernen.: $c, /werkzeuge/einmaleins.html: $w, offen: $(offen LERNEN_)"
pruef $(echo "$r" | grep -q '^succeeded' && [ "$(grep -c '^inactive$' "$tmp/abw")" = 2 ] && [ "$(grep -c '^disabled$' "$tmp/abw")" = 2 ] && tail -1 "$tmp/abw" | grep -qx 1 && [ "$c" != 200 ] && [ "$w" = 404 ]; echo $?) "Abwahl: Dienst aus, Datenbank gelöscht, lernen. und alte Adressen nicht mehr ausgeliefert"
innen "(grep -h AGE-SECRET-KEY /home/labor/k.txt; sleep 2; echo wiederherstellen) | sudo script -qec 'familienwoelkchen restore --archiv /home/labor/s.age' /dev/null" > "$tmp/rs" 2>&1; rc=$?
tr -d '\r' < "$tmp/rs" | grep -v "AGE-SECRET" | tail -2 | sed 's/^/  /'
pruef $([ $rc != 0 ] && grep -q 'Es wurde nichts verändert' "$tmp/rs" && ! innen 'sudo test -e /var/lib/familienwoelkchen-lernen/lernen.db'; echo $?) "Wiederherstellung mit Lernspielen auf Server ohne gewählte Lernspiele bricht vor jeder Änderung ab"
r=$(auftrag lernen-anwahl); echo "  $r"
pruef $(echo "$r" | grep -q '^succeeded' && [ "$(la konten | feld 'len(d)')" = 0 ] && [ "$(code lernen.familie.test /)" = 200 ]; echo $?) "Wiederwahl: Dienst läuft, keine Konten, lernen. erreichbar"
innen "(grep -h AGE-SECRET-KEY /home/labor/k.txt; sleep 2; echo wiederherstellen) | sudo script -qec 'familienwoelkchen restore --archiv /home/labor/s.age' /dev/null" > "$tmp/rs" 2>&1; rc=$?
tr -d '\r' < "$tmp/rs" | grep -v "AGE-SECRET" | tail -2 | sed 's/^/  /'
innen 'shred -u /home/labor/k.txt'
bis 60 "innen 'sudo -u fw-admin python3 - lernen konten < /home/labor/sock.py' | grep -q labor_ole8"
la konten > "$tmp/k"; la stapel > "$tmp/stp"
pruef $([ $rc = 0 ] && grep -q labor_ole8 "$tmp/k" && grep -q labor_zwei "$tmp/k" && grep -q 'Labor 3b' "$tmp/stp"; echo $?) "Wiederherstellung bringt Konten und Stapel zurück"
a=$(ausfall_seit "$t0"); echo "  DIENST_AUSGEFALLEN seit der Installation: ${a:-keine}"
pruef $([ -z "$a" ]; echo $?) "keine Ausfallmeldung durch Ab- und Wiederwahl"
apparmor_pruefen "Teil A" 9
;; esac

case $teile in *b*)
echo "== B: Installation v1.7 ohne DNS-Eintrag lernen, Domain-Abkürzung auf den 1x1-Trainer"
aussen 'sudo sh /home/labor/zone-v18.sh' > /dev/null
aussen 'sudo sh /home/labor/zone-kurz.sh' > /dev/null
installieren "$rel17"
pruef $([ "$(innen cat /home/labor/install-1.log.rc)" = 0 ] && [ "$(version)" = v1.7 ]; echo $?) "Installation v1.7: Exitcode 0"
br abkuerzung.setzen '{"aktion":"hinzufuegen","domain":"kurz.test","www":true,"ziel":"werkzeug:einmaleins"}' > /dev/null
echo "  Abkürzung: $(letzter_auftrag abkuerzungen 300)"
bis 240 "code kurz.test / | grep -q 302"
pruef $(web kurz.test / "-o /dev/null -w '%{redirect_url}'" | grep -qx 'https://familie.test/werkzeuge/einmaleins.html'; echo $?) "v1.7: kurz.test leitet auf den 1x1-Trainer unter /werkzeuge/"

echo "== B: Update v1.7 → v1.8 ohne DNS-Eintrag lernen"
freigaben v1.8 "$rel18"
t0=$(jetzt); s0=$(date +%s)
update_lauf; rc=$?
echo "  Dauer des Updates: $(( $(date +%s) - s0 )) s"
pruef $([ $rc = 0 ] && [ "$(version)" = v1.8 ]; echo $?) "Update v1.7 → v1.8 läuft ohne DNS-Eintrag lernen durch"
# Der Zeitplan stößt die Prüfung nach dem Update binnen einer Minute an.
echo "  geplante Prüfung: $(letzter_auftrag lernen-pruefen 300)"
la=$(lernen_aktiv); o=$(offen LERNEN_); echo "  Prüfung: $la; offen: $o"
pruef $(echo "$la" | grep -q '^inaktiv' && echo "$o" | grep -q 'LERNEN_DNS' && [ "$(innen systemctl is-active familienwoelkchen-lernen.socket)" = active ]; echo $?) "Lernspiele gewählt, warten auf DNS: LERNEN_DNS offen, Dienst bereit"
c=$(code lernen.familie.test /); w=$(code familie.test /werkzeuge/einmaleins.html); echo "  lernen.: $c, alte Adresse: $w"
pruef $([ "$c" != 200 ] && [ "$w" = 404 ]; echo $?) "ohne DNS wird lernen. nicht ausgeliefert, alte Adresse 404"
a=$(aliase); echo "  Aliase der Hauptdomain: $a"
pruef $(echo " $a " | grep -q ' 1x1 ' && echo " $a " | grep -q ' erdkundig '; echo $?) "Update legt die Kontaktadressen an"
br abkuerzung.lesen | python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print(' '.join(e['domain']+'→'+e['ziel'] for e in d['liste']))" > "$tmp/ab"; echo "  Abkürzungen: $(cat "$tmp/ab")"
pruef $(grep -q 'kurz.test→lernen:einmaleins' "$tmp/ab"; echo $?) "Ziel der Abkürzung auf lernen:einmaleins umgestellt"
innen "sudo grep -E '^DNSPort' /etc/familienwoelkchen/torrc" > "$tmp/torrc"; sed 's/^/  /' "$tmp/torrc"
pruef $(grep -q 'IsolateClientAddr' "$tmp/torrc"; echo $?) "Update schreibt DNSPort mit Isolation je Absenderadresse"
apparmor_pruefen "nach dem Update ohne lernen-DNS" 9

echo "== B: DNS-Eintrag gesetzt, „Jetzt prüfen“"
aussen 'sudo sh /home/labor/zone-v18.sh lernen' > /dev/null
aussen 'sudo sh /home/labor/zone-kurz.sh' > /dev/null
r=$(auftrag lernen-pruefen); echo "  $r"
la=$(lernen_aktiv); echo "  Prüfung: $la; offen: $(offen LERNEN_)"
pruef $(echo "$r" | grep -q '^succeeded' && echo "$la" | grep -q '^aktiv zertifikat' && [ -z "$(offen LERNEN_DNS)" ]; echo $?) "nach dem Eintrag sofort aktiv mit Zertifikat, LERNEN_DNS behoben"
pruef $([ "$(code lernen.familie.test /)" = 200 ] && web familie.test /werkzeuge/erdkundig.html "-o /dev/null -w '%{http_code} %{redirect_url}'" | grep -qx '301 https://lernen.familie.test/erdkundig.html'; echo $?) "lernen. erreichbar, alte Adressen leiten weiter"
echo "  Abkürzungen: $(letzter_auftrag abkuerzungen 300)"
bis 120 "web kurz.test / \"-o /dev/null -w '%{redirect_url}'\" | grep -q lernen"
pruef $(web kurz.test / "-o /dev/null -w '%{http_code} %{redirect_url}'" | grep -qx '302 https://lernen.familie.test/einmaleins.html'; echo $?) "kurz.test leitet auf den 1x1-Trainer unter lernen."
la stapel.anlegen '{"bezeichnung":"Update","anzahl":2}' > "$tmp/st.json"
c1=$(feld "d['codes'][0]" < "$tmp/st.json"); c2=$(feld "d['codes'][1]" < "$tmp/st.json")
aussen "python3 /home/labor/api-pruefen.py teil1 /home/labor/api.json '$c1' '$c2' '$frage'" > "$tmp/api1" 2>&1
pruef $(! grep -q '^FEHLER' "$tmp/api1"; echo $?) "nach dem Update: Konten, Antworten und Bestenliste wie bei der Erstinstallation ($(grep -c '^OK' "$tmp/api1") Prüfungen)"
grep '^FEHLER' "$tmp/api1" | sed 's/^/  /'
a=$(ausfall_seit "$t0"); echo "  DIENST_AUSGEFALLEN seit Beginn des Updates: ${a:-keine}"
pruef $([ -z "$a" ]; echo $?) "keine Ausfallmeldung seit dem Update"
apparmor_pruefen "nach der Aktivierung" 9
;; esac

echo
echo "Abnahme v1.8: $anzahl Prüfungen, $fails Fehler"
[ $fails = 0 ]
