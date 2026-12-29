#!/bin/sh
# v2.10-Abnahme auf lokalen Labor-VMs mit Testbuilds (kein Produktcode, nichts
# wird veröffentlicht). Voraussetzung und Aufbau: docs/v2.10/labor/README.md.
# Aufruf: abnahme.sh FREIGABE_V2.10 [TEILE]
#   a  v2.9: Ausgangslage, zwei Geräte im Mixer, was der Anbieter heute sieht
#   u  Update v2.9 → v2.10 mit 7 GiB frei; Geräte, alter Sicherungsschlüssel
#   x  Mixer: was der Anbieter nach dem Update sieht
#   q  Postquanten: Dienste, neues VPN-Gerät mit Zusatzschlüssel, Etherpad
#   d  Dienste: angehaltene Verwaltung, behobene Ereignisse
#   n  neuer Sicherungsschlüssel, Vollbackup, Neuinstallation
#   e  Einspielen mit einem Befehl, danach alle Geräte ohne Änderung
#   b  Betrieb nach allem: Selbsttest, Integrität, AppArmor
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$here/../../..
V=$root/docs/s1/labor/vm.sh
L=${FW_LABOR:-$HOME/.cache/fw-labor}
rel=$1; teile=${2:-auxqdneb}
n=${FW_LABOR_NETZ:-s1-netz}; z=${FW_LABOR_ZIEL:-v210-ziel}; neu=${FW_LABOR_NEU:-v210-neu}; anb=${FW_LABOR_ANB:-v14-anb}
W=$L/v210/lauf; mkdir -p "$W"; chmod 700 "$W"
[ ! -f "$W/ziel" ] || z=$(cat "$W/ziel")
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
fails=0; anzahl=0
alle=nextcloud,etherpad,lernspiele,dnsfilter,tor,torfreigaben,xmpp,gps
innen() { "$V" ssh "$z" "$@"; }
aussen() { "$V" ssh "$n" "$@"; }
pruef() { anzahl=$((anzahl+1)); if [ "$1" = 0 ]; then echo "OK      $2"; else echo "FEHLER  $2"; fails=$((fails+1)); fi; }
# Ergebniszeilen der Python-Helfer mitzählen.
zaehle() { cat "$1"; anzahl=$((anzahl + $(grep -c '^\(OK\|FEHLER\) ' "$1"))); fails=$((fails + $(grep -c '^FEHLER' "$1"))); }
br() { innen "sudo familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"$1\",\"args\":${2:-{\}}}'"; }
rpc() { innen "sudo python3 /home/labor/sock.py $1 $2 '${3:-{\}}'"; }
feld() { python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print($1)"; }
version() { innen 'sudo familienwoelkchen status' | sed -n 's/^Installierte Freigabe: \(v[0-9.]*\).*/\1/p'; }
bis() { ende=$(($(date +%s) + $1)); while :; do eval "$2" >/dev/null 2>&1 && return 0; [ "$(date +%s)" -lt $ende ] || return 1; sleep 2; done; }
web() { h=$1; p=$2; shift 2; aussen "curl -s -m 60 --cacert /home/labor/pebble.pem --resolve $h:443:198.51.100.10 $* 'https://$h$p'"; }
ruhig() { bis ${1:-900} 'innen true && ! innen "pgrep -f \"[f]amilienwoelkchen jobs-ausfuehren\"" | grep -q . && innen "systemctl is-system-running --wait" | grep -q running'; }
occ() { innen "sudo sh /home/labor/occ $*"; }
sql_maild() { innen "sudo -u fw-maild python3 -I -c \"import sqlite3; c=sqlite3.connect('/var/lib/familienwoelkchen-maild/mail.db'); [print(*r) for r in c.execute(\\\"$1\\\")]; c.commit()\""; }
dienste_laufend() { innen "systemctl list-units --type=service --state=running --plain --no-legend" | awk '{print $1}' | grep -E '^(familienwoelkchen-|caddy|dovecot|postfix|mariadb|prosody|unbound|tor|valkey)' | grep -Ev 'jobs|cron|vollbackup|toronion' | sort; }
fehlende() { dienste_laufend > "$tmp/dl"; comm -23 "$W/dienste" "$tmp/dl" | tr '\n' ' '; }
nutzer() { aussen "python3 -I /home/labor/nutzer.py $1" > "$tmp/nu" 2>&1; zaehle "$tmp/nu"; }
admin() { aussen "python3 -I /home/labor/admin.py $*"; }
ca() {
	"$V" scp "$n" "$root/docs/v2.6/labor/zone-v26.sh" vm:/home/labor/zone-v26.sh
	aussen "sudo sh /home/labor/zone-v26.sh lernen tor xmpp gps" >/dev/null
	"$root/docs/v1.7/labor/labor-profil-v17.sh" "$n" "$W/testlabor.json" >/dev/null
	python3 -c "import json; p=json.load(open('$W/testlabor.json')); p['freigabe_quelle']='http://198.51.100.2:8080/'; json.dump(p,open('$W/testlabor.json','w')); open('$tmp/pebble.pem','w').write(p['zertifikat_ca_pem'])"
	"$V" scp "$n" "$tmp/pebble.pem" vm:/home/labor/pebble.pem
	aussen 'dev=$(ip -o -4 addr show | grep " 198.51.100.2/" | cut -d" " -f2); for i in $(seq 20 59); do sudo ip addr add 198.51.100.$i/24 dev $dev 2>/dev/null; done; true'
	for f in "$root/docs/v2.9/labor/nutzer.py" "$root/docs/v2.9/labor/admin.py" "$here/verkehr.py" "$here/tls.sh" "$root/docs/v2.0/labor/xmpp-labor.py" "$root/docs/s6/labor/geraet.sh" "$root/docs/s2/labor/verwaltung-pruefen.py"; do "$V" scp "$n" "$f" "vm:/home/labor/$(basename "$f")"; done
}
hilfen() {
	sed 's|^pfad = {|pfad = {"mail": "/run/familienwoelkchen-maild/mail.sock", "lernen": "/run/familienwoelkchen-lernen/rpc.sock", |' "$root/docs/s6/labor/sock.py" > "$tmp/sock.py"
	printf '#!/bin/sh\ncd / && exec sudo -u fw-nextcloud env OC_PASS="${OC_PASS:-}" NEXTCLOUD_CONFIG_DIR=/var/lib/familienwoelkchen-nextcloud/config /usr/bin/php8.4 -d sys_temp_dir=/srv/nextcloud/tmp -d apc.enable_cli=1 /opt/familienwoelkchen-nextcloud/aktuell/occ --no-interaction --no-ansi "$@"\n' > "$tmp/occ"
	[ -s "$tmp/pebble.pem" ] || python3 -c "import json; print(json.load(open('$W/testlabor.json'))['zertifikat_ca_pem'])" > "$tmp/pebble.pem"
	for f in "$tmp/sock.py" "$tmp/occ" "$tmp/pebble.pem" "$root/docs/s3/labor/profil-setzen.py" "$root/docs/s5/labor/pad-pruefen.cjs"; do "$V" scp "$z" "$f" "vm:/home/labor/$(basename "$f")"; done
}
freigaben() {
	aussen "rm -rf /home/labor/freigaben && mkdir -p /home/labor/freigaben/$1 /home/labor/freigaben/v2.6 && ln /home/labor/karte-deutschland.pmtiles /home/labor/freigaben/v2.6/"
	"$V" scp "$n" "$2/." "vm:/home/labor/freigaben/$1/"
	aussen "printf '{\"tags\":[\"$1\"]}' > /home/labor/freigaben/freigaben.json; sudo systemctl stop fw-freigaben 2>/dev/null; sudo systemctl reset-failed fw-freigaben 2>/dev/null; sudo systemd-run --unit=fw-freigaben --collect -p User=labor python3 -m http.server 8080 --bind 198.51.100.2 --directory /home/labor/freigaben >/dev/null 2>&1"
}
# Archiv vom Entwicklungsrechner aus einspielen, wie es das README beschreibt; die
# Schlüsseldatei endet wie bei vielen Editoren ohne Zeilenumbruch.
einspielen() { a=$1; shift; { tr -d '\n' < "$W/schluessel.txt"; cat "$a"; } | innen "sudo familienwoelkchen restore --archiv - $*"; }
pads() { bis 120 'br etherpad.status | feld "d[\"uebersicht\"][\"pads\"]" | grep -q "^[0-9]"'; br etherpad.status | feld "d['uebersicht']['pads']"; }
uebrig() { innen 'sudo sh -c "ls -A /var/lib/familienwoelkchen/vollbackup /var/lib/familienwoelkchen/wiederherstellung-bereit /srv/xmpp/daten/fw-schnappschuss /srv/xmpp/daten.alt /srv/nextcloud/daten.alt /srv/nextcloud/daten.wiederherstellung /var/lib/familienwoelkchen-betrieb/vollbackup-sperre.json 2>/dev/null"' | grep -v ':$' | tr '\n' ' '; }

# auffrischen: neuer GPS-Link und Einladungscode; „nutzer nachher“ verbraucht den Code.
auffrischen() {
	"$V" scp "$z" "$here/auffrischen.py" vm:/home/labor/auffrischen.py
	aussen 'cat /home/labor/geraete.json' | innen 'sudo python3 -I /home/labor/auffrischen.py' > "$tmp/geraete.json" && [ -s "$tmp/geraete.json" ] && "$V" scp "$n" "$tmp/geraete.json" vm:/home/labor/geraete.json
}
# wartende_nachricht: Anna schreibt Bert, der nicht verbunden ist.
wartende_nachricht() { aussen "timeout 90 python3 -I /home/labor/xmpp-labor.py senden $(aussen 'python3 -c "import json; g=json.load(open(\"/home/labor/geraete.json\")); print(*[repr(x) for x in g[\"xmpp\"][0]], g[\"xmpp\"][1][0])"') 'wartet auf dich'"; }
anbieter() { "$V" ssh "$anb" "$@"; }
vs() { rpc vpn "$@"; }
einspielen_mit() { k=$1; a=$2; shift 2; { tr -d '\n' < "$k"; cat "$a"; } | innen "sudo familienwoelkchen restore --archiv - $*"; }
vollbackup() { "$V" scp "$z" "$root/docs/s9/labor/voll.py" vm:/home/labor/voll.py; innen "sudo cat /home/labor/voll.py | sudo -u fw-admin python3 - '{\"nextcloud\":true,\"mail\":true}'" 2> "$tmp/voll"; }
# geraet NAME [MODUS]: VPN-Gerät anlegen und als Netznamensraum auf der Infrastruktur-VM verbinden.
geraet() {
	aussen "sudo sh /home/labor/geraet.sh ab $1" >/dev/null 2>&1
	[ ! -s "$W/$1.id" ] || vs loeschen "{\"id\":\"$(cat "$W/$1.id")\"}" >/dev/null 2>&1
	pub=$(aussen "umask 077; wg genkey > /home/labor/$1.key; wg pubkey < /home/labor/$1.key")
	vs anlegen "{\"name\":\"Labor $1\",\"public_key\":\"$pub\",\"ablauf\":0}" > "$tmp/$1.json"
	python3 -c "import json; d=json.load(open('$tmp/$1.json'))['daten']; open('$tmp/$1.conf','w').write(d['konfig']); print(d['geraet']['id'])" > "$W/$1.id" || { cat "$tmp/$1.json"; return 1; }
	"$V" scp "$n" "$tmp/$1.conf" "vm:/home/labor/$1.conf"
	aussen "sudo sh -c 'sed -i \"s|<PRIVATER_SCHLUESSEL>|\$(cat /home/labor/$1.key)|\" /home/labor/$1.conf; sh /home/labor/geraet.sh auf $1 /home/labor/$1.conf'" >/dev/null
	[ -z "${2:-}" ] || vs modus "{\"id\":\"$(cat "$W/$1.id")\",\"modus\":\"$2\"}" > "$tmp/modus"
	[ -z "${2:-}" ] || grep -q '"ok":true' "$tmp/modus" || { cut -c1-300 "$tmp/modus"; return 1; }
}
geht() { aussen "sudo ip netns exec $1 curl -s -m 15 -o /dev/null -w '%{http_code}' --cacert /home/labor/pebble.pem --resolve familie.test:443:198.51.100.10 https://familie.test/" | grep -q 200; }
# Mitschnitt auf der Tunnelschnittstelle des Anbieters, während beide Geräte senden.
mitschnitt() {
	anbieter 'sudo rm -f /tmp/m.pcap; sudo systemd-run --quiet --unit=fw-mitschnitt --collect tcpdump -i wg1 -U -w /tmp/m.pcap ip'; sleep 2
	v1=$(aussen 'sudo ip netns exec b python3 -I /home/labor/verkehr.py senden ios'); v2=$(aussen 'sudo ip netns exec c python3 -I /home/labor/verkehr.py senden windows')
	sleep 2; anbieter 'sudo systemctl stop fw-mitschnitt; sudo chmod 644 /tmp/m.pcap'
	"$V" scp "$anb" "$here/verkehr.py" vm:/home/labor/verkehr.py; anbieter 'python3 -I /home/labor/verkehr.py lesen /tmp/m.pcap' > "$W/sicht-$1.json"
	echo "  Verbindungen: ios $v1/4, windows $v2/4"; sed 's/^/  Anbieter sieht: /' "$W/sicht-$1.json"
}
sicht() { python3 -c "import json; r=json.load(open('$W/sicht-$1.json')); print(int(bool($2)))"; }
db() { innen "sudo python3 -I -c \"import sqlite3; c=sqlite3.connect('/var/lib/familienwoelkchen-betrieb/betrieb.db'); [print(*r) for r in c.execute(\\\"$1\\\")]; c.commit()\""; }
# Abfragen für bis: einfache Anführungszeichen, weil bis den Text noch einmal auswertet.
gemeldet() { db "SELECT count(*) FROM event WHERE code='DIENST_AUSGEFALLEN' AND param='verwaltung-mail' AND last_seen >= $1"; }
ausfaelle_offen() { db "SELECT count(*) FROM event WHERE code='DIENST_AUSGEFALLEN' AND resolved_at IS NULL"; }
auftrag() { db "SELECT state FROM job WHERE kind='$1' AND id > $2"; }

for t in $(echo "$teile" | sed 's/./& /g'); do case $t in
a)
echo "== a: Ausgangslage auf v2.9"
rm -f "$W/ziel"; cp "$L/v29/lauf/testlabor.json" "$W/testlabor.json"; cp "$L/v29/lauf/schluessel.txt" "$W/schluessel-alt.txt"
ca; hilfen
innen 'sudo sh -c "cat > /etc/familienwoelkchen/testlabor.json"' < "$W/testlabor.json"
innen 'sudo sh -c "systemctl stop caddy; rm -rf /var/lib/caddy/.local/share/caddy/certificates /var/lib/caddy/.local/share/caddy/acme; systemctl start caddy; systemctl reset-failed"'
bis 180 'web familie.test / | grep -q Willkommen'; bis 180 'web cloud.familie.test /login | grep -qi nextcloud'
innen 'sudo systemctl start familienwoelkchen-xmpp-zertifikat.service familienwoelkchen-mail-zertifikat.service'; ruhig
# ca gibt der Netz-VM die Adressen .20 bis .59; .20 und .21 gehören hier der Anbieter-VM.
aussen 'for i in 20 21; do sudo ip addr del 198.51.100.$i/24 dev ens4 2>/dev/null; done; for g in b c d f; do sudo sh /home/labor/geraet.sh ab $g; done; sudo ip neigh flush dev ens4'; innen 'sudo ip neigh flush dev ens4'
aussen "sudo sh /home/labor/geraet.sh auf a /home/labor/a.conf" >/dev/null
anbieter 'cat /home/labor/kunde1.conf' > "$tmp/k1"
python3 -c "import json; print(json.dumps({'konfig': open('$tmp/k1').read(), 'name': 'Labor'}))" > "$tmp/k.json"; "$V" scp "$z" "$tmp/k.json" vm:/home/labor/k.json
innen 'sudo python3 /home/labor/sock.py vpn anbieter.speichern "$(cat /home/labor/k.json)"; rm -f /home/labor/k.json' > "$tmp/as"
# Bei einer Wiederholung ist die Verbindung schon hinterlegt.
grep -q '"ok":true' "$tmp/as" || vs status | grep -q '"frei":true'; pruef $? "Ausgangsverbindung hinterlegt"
bis 120 'vs status | grep -q "\"frei\":true"'
geraet b anbieter; geraet c anbieter; bis 60 'geht b && geht c'; pruef $? "zwei Geräte im Mixer (ohne Zusatzschlüssel)"
mitschnitt vorher
# Was seit der v2.9-Abnahme abgelaufen ist, neu anlegen: Pads, GPS-Link, Einladungscode.
innen "cd /opt/familienwoelkchen-etherpad/aktuell/src && NODE_EXTRA_CA_CERTS=/home/labor/pebble.pem node --require tsx/cjs /home/labor/pad-pruefen.cjs anlegen 3" 2>&1 | tail -1 | sed 's/^/  /'
auffrischen
nutzer vorher; pads > "$W/pads"; dienste_laufend > "$W/dienste"; echo "  Pads: $(cat "$W/pads"), laufende Dienste: $(wc -l < "$W/dienste")"
db "SELECT value FROM setting WHERE key='sicherung.empfaenger'" | cut -c1-12 | sed 's/^/  Sicherungsschlüssel: /'
vollbackup > "$W/alt-v29.age"; tail -1 "$tmp/voll" | sed 's/^/  v2.9-Vollbackup: /'
pruef $([ "$(sicht vorher "r['pakete']>20 and len(r['ttl'])>1 and r['geraeteports']>0")" = 1 ]; echo $?) "Messung taugt: Auf v2.9 sind die Geräte unterscheidbar" ;;
u)
echo "== u: Update v2.9 → v2.10"
# Ein früherer Fehlschlag wie auf der gemeldeten Instanz.
db "INSERT INTO event (code, component, param, severity, first_seen, last_seen, count) SELECT 'JOB_FEHLGESCHLAGEN','system','update-sofort','problem', strftime('%s','now')-9000, strftime('%s','now')-9000, 2" 2>&1 | sed 's/^/  /'
freigaben v2.10 "$rel"; innen "sudo python3 -I /home/labor/profil-setzen.py freigabe_quelle '\"http://198.51.100.2:8080/\"'"; ruhig
innen 'f=$(df --output=avail -B1 /var/lib | tail -1); sudo fallocate -l $((f - 7*1024*1024*1024)) /var/lib/ballast'; echo "  frei vor dem Update: $(innen 'df -h --output=avail /var/lib | tail -1')"
t0=$(date +%s); timeout 1500 "$V" ssh "$z" "sudo script -qefc 'familienwoelkchen update' /dev/null" > "$tmp/u" 2>&1; rc=$?; echo "  Dauer: $(($(date +%s) - t0)) s"
sed 's/\x1b\[[0-9;]*[A-Za-z]//g' "$tmp/u" | tr '\r' '\n' | grep -aE 'FamilienWölkchen:|zurückgestellt|zurückgenommen' | grep -av '░' | sort -u | sed 's/^/  /' | head -5
pruef $([ $rc = 0 ] && [ "$(version)" = v2.10 ]; echo $?) "Update mit 7 GiB frei, ohne SSH-Bestätigung"
innen 'sudo rm -f /var/lib/ballast'; ruhig
d=$(fehlende); pruef $([ -z "$d" ]; echo $?) "alle Dienste laufen ${d:+(fehlt: $d)}"
# Den Auftrag v2.9 → v2.10 schließt noch das Programm v2.9 ab; aufgeräumt wird beim nächsten Lauf.
innen 'sudo familienwoelkchen update' > "$tmp/u2" 2>&1; rc=$?
[ $rc = 0 ] && [ "$(db "SELECT count(*) FROM event WHERE code='JOB_FEHLGESCHLAGEN' AND param='update-sofort' AND resolved_at IS NULL")" = 0 ]; pruef $? "früherer Fehlschlag gilt nach dem nächsten gelungenen Lauf als behoben"; ruhig
j0=$(db "SELECT coalesce(max(id),0) FROM job"); innen 'sudo familienwoelkchen broker-anfrage --roh "{\"v\":1,\"op\":\"job.starten\",\"args\":{\"art\":\"lueckenabgleich\"}}"' > "$tmp/la"
bis 90 '[ "$(auftrag lueckenabgleich $j0)" = succeeded ]'; pruef $? "Lückenabgleich gelingt ($(db "SELECT count(*) FROM vuln_result") Bestandteile)"; ruhig
bis 60 'geht a && geht b && geht c'; pruef $? "VPN-Geräte ohne Zusatzschlüssel unverändert verbunden"
nutzer nachher; [ "$(pads)" = "$(cat "$W/pads")" ]; pruef $? "Pads vollständig"
einspielen_mit "$W/schluessel-alt.txt" "$W/alt-v29.age" --pruefen > "$tmp/p" 2>&1; pruef $? "Archiv aus v2.9 mit klassischem Schlüssel lesbar" ;;
x)
echo "== x: Sicht des VPN-Anbieters"
bis 90 'vs status | grep -q "\"frei\":true" && geht b && geht c'; mitschnitt nachher
pruef $([ "$(sicht nachher "r['pakete']>20 and len(r['absender'])==1")" = 1 ]; echo $?) "eine Absenderadresse"
pruef $([ "$(sicht nachher "r['ttl']==[64] and r['tos']==[0]")" = 1 ]; echo $?) "TTL überall 64, DSCP überall 0"
pruef $([ "$(sicht nachher "r['syn']>0 and r['zeitstempel']==0")" = 1 ]; echo $?) "keine TCP-Zeitstempel"
pruef $([ "$(sicht nachher "r['geraeteports']==0 and r['ports_unter_1024']==0")" = 1 ]; echo $?) "kein Quellport eines Geräts"
pruef $([ "$(sicht nachher "r['df_mit_id']==0 and r['id_folgen']<=1")" = 1 ]; echo $?) "keine fortlaufenden IP-Kennungen"
r=$(aussen "sudo ip netns exec c curl -s -m 40 -o /dev/null -w '%{http_code} %{size_download} %{speed_download}' 'https://speed.cloudflare.com/__down?bytes=20000000'"); echo "  Download durch den Mixer: $r"
pruef $(echo "$r" | grep -q '^200 20000000 '; echo $?) "Namensauflösung und großer Download durch den Mixer"
aussen 'sudo ip netns exec c ping -c 4 -W 3 -M dont -s 3000 1.1.1.1' | grep -q ' 0% packet loss'; pruef $? "zerlegte Pakete kommen vollständig an" ;;
q)
echo "== q: Postquanten"
aussen 'sh /home/labor/tls.sh' > "$tmp/tls"; sed 's/^/  /' "$tmp/tls"
pruef $([ "$(grep -c '^[0-9]* X25519MLKEM768 X25519$' "$tmp/tls")" = 6 ]; echo $?) "alle sechs Ports hybrid, klassische Clients verbinden sich weiter"
geraet d; bis 30 'geht d'; pruef $? "neues VPN-Gerät verbunden"
pruef $(aussen 'grep -q "^PresharedKey = " /home/labor/d.conf' && [ "$(innen "sudo wg show wg-fw preshared-keys" | grep -vc '(none)')" = 1 ]; echo $?) "nur das neue Gerät hat einen Zusatzschlüssel"
pruef $(! vs konfig "{\"id\":\"$(cat "$W/d.id")\"}" | grep -q 'nPresharedKey = '; echo $?) "der Zusatzschlüssel wird später nicht mehr angezeigt"
aussen 'sudo sh -c "sed s/^PresharedKey.*// /home/labor/d.conf > /home/labor/f.conf; sh /home/labor/geraet.sh auf f /home/labor/f.conf"'; ! geht f; pruef $? "ohne den Zusatzschlüssel keine Verbindung"
aussen 'sudo sh /home/labor/geraet.sh ab f; sudo sh /home/labor/geraet.sh auf d /home/labor/d.conf'; innen 'sudo systemctl restart familienwoelkchen-vpn'; bis 60 'geht d && geht a'; pruef $? "nach Neustart des Dienstes weiter verbunden"
[ -z "$(innen 'sudo ls /run/familienwoelkchen-wg | grep psk')" ]; pruef $? "keine Schlüsseldatei übrig"
innen 'sudo familienwoelkchen selbsttest' > "$tmp/st" 2>&1; grep -a -A3 'Quantencomputern' "$tmp/st" | sed 's/^/  | /'
pruef $(grep -a -A3 'Quantencomputern' "$tmp/st" | grep -aq '25, 443, 465, 993, 5223, SSH'; echo $?) "Selbsttest misst alle Dienste"
innen "cd /opt/familienwoelkchen-etherpad/aktuell/src && NODE_EXTRA_CA_CERTS=/home/labor/pebble.pem node --require tsx/cjs /home/labor/pad-pruefen.cjs editor" > "$tmp/ed" 2>&1; grep 'FEHLER\|Error' "$tmp/ed" | head -5 | sed 's/^/  /'
pruef $(grep -q '^OK' "$tmp/ed" && ! grep -q 'FEHLER\|Error' "$tmp/ed"; echo $?) "Etherpad 3.5.0: $(grep -c '^OK' "$tmp/ed") Editorprüfungen"; pads > "$W/pads" ;;
d)
echo "== d: Dienstüberwachung"
ruhig; bis 780 'innen "sudo familienwoelkchen broker-anfrage --roh \"{\\\"v\\\":1,\\\"op\\\":\\\"dienste.pruefen\\\",\\\"args\\\":{}}\"" | grep -vq uebersprungen'; pruef $? "Ruhezeit nach dem Auftrag vorbei"
t1=$(innen 'date +%s'); innen 'sudo systemctl stop familienwoelkchen-verwaltung@mail.service familienwoelkchen-verwaltung@vpn.service'
bis 130 'innen "systemctl is-active familienwoelkchen-verwaltung@mail familienwoelkchen-verwaltung@vpn" | grep -c "^active" | grep -q 2'; pruef $? "angehaltene Verwaltungsbereiche starten nach $(($(innen 'date +%s') - t1)) s von selbst"
[ "$(db "SELECT count(*) FROM event WHERE code='DIENST_AUSGEFALLEN' AND last_seen >= $t1")" = 0 ]; pruef $? "keine Meldung und keine Mail"
innen 'sudo systemctl stop familienwoelkchen-verwaltung@mail.service'
bis 130 '[ "$(gemeldet $t1)" = 1 ]'; pruef $? "bleibt er nicht oben, folgt die Meldung"
innen 'sudo systemctl start familienwoelkchen-verwaltung@mail.service'; bis 130 '[ "$(ausfaelle_offen)" = 0 ]'; pruef $? "läuft er wieder, gilt sie als behoben" ;;
n)
echo "== n: neuer Sicherungsschlüssel und Neuinstallation"
innen "printf 'sicherung\nnotiert\n' | sudo script -qec 'familienwoelkchen sicherungsschluessel neu' /dev/null" | tr -d '\r' | grep -ao 'AGE-SECRET-KEY-PQ-1[0-9A-Z]*' | head -1 > "$W/schluessel.txt"
pruef $([ -s "$W/schluessel.txt" ] && db "SELECT value FROM setting WHERE key='sicherung.empfaenger'" | grep -q '^age1pq1'; echo $?) "neuer hybrider Sicherungsschlüssel"
auffrischen; wartende_nachricht | sed 's/^/  wartende Nachricht: /'; nutzer vorher; ruhig; vollbackup > "$W/neu.age"; tail -1 "$tmp/voll" | sed 's/^/  Vollbackup: /'
"$L/bin/age" --version | sed 's/^/  Programm age /'; "$L/bin/age" -d -i "$W/schluessel.txt" "$W/neu.age" 2>"$tmp/age" | tar -tf - > "$tmp/inhalt" 2>/dev/null; echo "  mit dem Programm age: $(wc -l < "$tmp/inhalt") Einträge $(head -1 "$tmp/age")"
! einspielen_mit "$W/schluessel-alt.txt" "$W/neu.age" --pruefen > "$tmp/p" 2>&1; pruef $? "alter Schlüssel öffnet das neue Archiv nicht"
"$V" stop "$z"; z=$neu; "$V" rm "$z" 2>/dev/null; echo "$z" > "$W/ziel"; t0=$(date +%s)
"$V" start "$z" 4096 2293 32 198.51.100.10 | tail -1 | sed 's/^/  /'
FW_LABOR_PROFIL="$W/testlabor.json" "$root/docs/s3/labor/installieren.sh" "$z" "$rel" 1 -- --domain familie.test --ipv6 nein --nextcloud-gb 5 --komponenten $alle | tail -1 | sed 's/^/  /'
pruef $([ "$(version)" = v2.10 ]; echo $?) "frische Installation nach $(($(date +%s) - t0)) s"; hilfen ;;
e)
echo "== e: Einspielen und alle Geräte"
# Läuft auf dem neuen Server gerade einer der ersten geplanten Aufträge, lehnt restore ab.
ruhig
einspielen_mit "$W/schluessel.txt" "$W/neu.age" --ja > "$tmp/r" 2>&1; rc=$?; tail -4 "$tmp/r" | sed 's/^/  | /'; pruef $rc "Vollbackup mit hybridem Schlüssel eingespielt"
bis 60 'web familie.test / | grep -q Willkommen'; bis 90 'geht a && geht b && geht c && geht d'; pruef $? "alle VPN-Geräte mit und ohne Zusatzschlüssel ohne Änderung verbunden"
ruhig # Das Erscheinungsbild setzt ein Folgeauftrag um.
nutzer nachher; [ "$(pads)" = "$(cat "$W/pads")" ]; pruef $? "Pads vollständig"
[ -z "$(uebrig)" ]; pruef $? "keine Reste $(uebrig)"; d=$(fehlende); pruef $([ -z "$d" ]; echo $?) "dieselben Dienste laufen wie vorher ${d:+(fehlt: $d)}" ;;
b)
echo "== b: Betrieb"
ruhig; innen 'sudo familienwoelkchen selbsttest' > "$tmp/st" 2>&1; grep -a -E '^\[(Problem|Warnung)\]' "$tmp/st" | sed 's/^/  /' | head
pruef $(grep -aq 'in Ordnung' "$tmp/st" && ! grep -a '^\[Problem\]' "$tmp/st" | grep -v -q 'Mail-DNS'; echo $?) "Selbsttest ohne Problem (außer Mail-DNS der Laborzone)"
innen 'sudo familienwoelkchen integritaet' > "$tmp/i" 2>&1; rc=$?; grep -v '^{' "$tmp/i" | sed 's/^/  /' | head -6; pruef $([ $rc = 0 ] && grep -q 'Keine Auffälligkeiten' "$tmp/i"; echo $?) "Integritätsprüfung ohne Befund"
innen "sudo dmesg | grep -a 'apparmor=\"DENIED\"' | grep -a 'profile=\"familienwoelkchen-'" > "$tmp/vv"; sed 's/^/  /' "$tmp/vv" | head -5; pruef $([ ! -s "$tmp/vv" ]; echo $?) "AppArmor hat nichts verweigert"
f=$(innen 'systemctl --failed --plain --no-legend' | awk '{print $1}' | tr '\n' ' '); pruef $([ -z "$f" ]; echo $?) "keine fehlgeschlagene Unit $f" ;;
*) echo "unbekannter Teil $t" >&2; exit 2 ;;
esac; done
echo
echo "Abnahme v2.10 (Teile $teile): $anzahl Prüfungen, $fails Fehler"
[ $fails = 0 ]
