#!/bin/sh
# v2.9-Abnahme auf lokalen Labor-VMs mit Testbuilds (kein Produktcode, nichts
# wird veröffentlicht). Voraussetzung und Aufbau: docs/v2.9/labor/README.md.
# Aufruf: abnahme.sh FREIGABE_V2.8 FREIGABE_V2.9 [TEILE]
#   a  (Kopie einer v2.8-Vollinstallation) Bestand aller Komponenten anlegen
#   u  Update v2.8 → v2.9, Paketquellen
#   r  Archiv aus v2.8 auf v2.9 einspielen
#   m  Umzug: Abbruch, Stromausfall, Freigabe, dann das Vollbackup für n
#   n  Server neu, kleinerer Nextcloud-Speicher, Vollbackup einspielen; an den
#      Geräten der Nutzer ändert sich nichts
#   k  Kleine Fehler: zu kleiner Speicher, fehlende Komponente, fremde Domain
#   b  Betrieb nach allem: Selbsttest, Integrität, AppArmor
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$here/../../..
V=$root/docs/s1/labor/vm.sh
L=${FW_LABOR:-$HOME/.cache/fw-labor}
rel28=$1; rel29=$2; teile=${3:-aurmnkb}
n=${FW_LABOR_NETZ:-s1-netz}; z=${FW_LABOR_ZIEL:-v29-alt}; neu=${FW_LABOR_NEU:-v29-neu}
W=$L/v29/lauf; mkdir -p "$W"; chmod 700 "$W"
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
	for f in "$here/nutzer.py" "$here/admin.py" "$root/docs/v2.0/labor/xmpp-labor.py" "$root/docs/s6/labor/geraet.sh" "$root/docs/s2/labor/verwaltung-pruefen.py"; do "$V" scp "$n" "$f" "vm:/home/labor/$(basename "$f")"; done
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
# Stand von Teil a zurückholen: Der Einladungscode ist nach einem Lauf von
# „nutzer nachher“ verbraucht, das Archiv bringt ihn wieder. XMPP steht noch nicht
# in Archiven aus v2.8, deshalb wartet danach eine neue Nachricht. Der kleine
# Speicherbereich der Labor-VM fasst die großen Dateien nicht doppelt.
zurueck() {
	innen 'sudo sh -c "rm -rf /srv/nextcloud/daten/anna/files/Fotos"'
	einspielen "$W/alt-v28.age" --ja; zr=$?; ruhig
	aussen "timeout 90 python3 -I /home/labor/xmpp-labor.py senden $(aussen 'python3 -c "import json; g=json.load(open(\"/home/labor/geraete.json\")); print(*[repr(x) for x in g[\"xmpp\"][0]], g[\"xmpp\"][1][0])"') 'wartet auf dich'" >/dev/null 2>&1
	return $zr
}
pads() { bis 120 'br etherpad.status | feld "d[\"uebersicht\"][\"pads\"]" | grep -q "^[0-9]"'; br etherpad.status | feld "d['uebersicht']['pads']"; }
uebrig() { innen 'sudo sh -c "ls -A /var/lib/familienwoelkchen/vollbackup /var/lib/familienwoelkchen/wiederherstellung-bereit /srv/xmpp/daten/fw-schnappschuss /srv/xmpp/daten.alt /srv/nextcloud/daten.alt /srv/nextcloud/daten.wiederherstellung /var/lib/familienwoelkchen-betrieb/vollbackup-sperre.json 2>/dev/null"' | grep -v ':$' | tr '\n' ' '; }

for t in $(echo "$teile" | sed 's/./& /g'); do case $t in
a)
echo "== a: Bestand auf v2.8"
rm -f "$W/ziel" "$W/dienste"; ca; hilfen
innen 'sudo sh -c "cat > /etc/familienwoelkchen/testlabor.json"' < "$W/testlabor.json"
innen 'sudo sh -c "systemctl stop caddy; rm -rf /var/lib/caddy/.local/share/caddy/certificates /var/lib/caddy/.local/share/caddy/acme; systemctl start caddy; systemctl reset-failed"'
bis 180 'web familie.test / | grep -q Willkommen'; bis 180 'web cloud.familie.test /login | grep -qi nextcloud'; bis 120 'web gps.familie.test /anmelden | grep -qi passwort'
innen 'sudo systemctl start familienwoelkchen-xmpp-zertifikat.service familienwoelkchen-mail-zertifikat.service'
innen "printf 'sicherung\nnotiert\n' | sudo script -qec 'familienwoelkchen sicherungsschluessel neu' /dev/null" | tr -d '\r' | grep -ao 'AGE-SECRET-KEY-1[0-9A-Z]*' | head -1 > "$W/schluessel.txt"
# Nextcloud: größer als bei der Installation, Datei, Programm mit App-Passwort.
br nextcloud.vergroessern '{"gb":3}' > "$tmp/v"; bis 400 'br nextcloud.status | grep -q "\"zustand\":\"succeeded\""'
innen "sudo OC_PASS=labor-nextcloud-passwort-v29 sh /home/labor/occ user:add --password-from-env anna" >/dev/null 2>&1
ap=$(occ user:auth-tokens:add anna | tail -1)
aussen "printf 'Marke\n' > /tmp/marke.txt; curl -s -o /dev/null --cacert /home/labor/pebble.pem --resolve cloud.familie.test:443:198.51.100.10 -u anna:$ap -T /tmp/marke.txt https://cloud.familie.test/remote.php/dav/files/anna/marke.txt"
innen 'sudo sh -c "cd /srv/nextcloud/daten/anna/files && mkdir -p Fotos && for i in \$(seq 20); do head -c 100M /dev/urandom > Fotos/film-\$i.bin; done; for i in \$(seq 300); do echo \$i > \"Fotos/Ferien ä \$i.txt\"; done; chown -R fw-nextcloud: Fotos"'; occ files:scan anna | tail -3 | sed 's/^/  /'
# Mail
did=$(rpc mail uebersicht | feld "[x['id'] for x in d['domains'] if x['name']=='familie.test'][0]")
aid=$(rpc mail alias.anlegen "{\"domain_id\":$did,\"lokalteil\":\"anna\"}" | feld "d['id']")
rpc mail postfach.anlegen "{\"alias_id\":$aid,\"kontingent\":100000000,\"grenze\":10}" > "$tmp/pf"
sql_maild "INSERT INTO setting (key, value) VALUES ('port25_nachweis','ja'),('port25_aus','1'),('port25_ein','1') ON CONFLICT (key) DO UPDATE SET value=excluded.value"
innen 'sudo systemctl restart familienwoelkchen-maild'; sleep 4
python3 - "$tmp/pf" > "$tmp/mailzugang" <<'P'
import json,sys
d=json.load(open(sys.argv[1]))["daten"]; print(d["login"]); print(d["passwort"])
P
ml=$(sed -n 1p "$tmp/mailzugang"); mp=$(sed -n 2p "$tmp/mailzugang")
aussen "python3 -I -c \"
import imaplib,ssl,time
c=ssl._create_unverified_context(); m=imaplib.IMAP4_SSL('198.51.100.10',993,ssl_context=c); m.login('$ml','$mp')
for i in range(12): m.append('INBOX','',imaplib.Time2Internaldate(time.time()),b'Subject: Brief %d\r\n\r\nInhalt\r\n' % i)
m.select('INBOX'); m.uid('store','3','+FLAGS','(\\\\\\\\Deleted)'); m.expunge(); m.logout()\"" 
# Etherpad, Lernspiele, XMPP, GPS, VPN, Betrieb
innen "cd /opt/familienwoelkchen-etherpad/aktuell/src && NODE_EXTRA_CA_CERTS=/home/labor/pebble.pem node --require tsx/cjs /home/labor/pad-pruefen.cjs anlegen 3" 2>&1 | tail -1 | sed 's/^/  /'
innen "sudo cat /home/labor/sock.py | sudo -u fw-admin python3 - lernen stapel.anlegen '{\"bezeichnung\":\"Klasse 3b\",\"anzahl\":2}'" > "$tmp/st"; c1=$(feld "d['codes'][0]" < "$tmp/st"); c2=$(feld "d['codes'][1]" < "$tmp/st")
web lernen.familie.test /api/konto "-o /dev/null -H 'Content-Type: application/json' -H 'Origin: https://lernen.familie.test' -d '{\"name\":\"mia_3b\",\"passwort\":\"geheim-2026\",\"code\":\"$c1\"}'"
br xmpp.konto.anlegen '{"name":"anna"}' | feld "d['zugang']['passwort']" > "$tmp/xa"; br xmpp.konto.anlegen '{"name":"bert"}' | feld "d['zugang']['passwort']" > "$tmp/xb"
xa=$(cat "$tmp/xa"); xb=$(cat "$tmp/xb"); A=anna@xmpp.familie.test; B=bert@xmpp.familie.test; R=familie@gruppen.xmpp.familie.test
xc() { aussen "timeout 90 python3 -I /home/labor/xmpp-labor.py $*" 2>/dev/null | tail -1; }
xc anmelden $B "'$xb'" >/dev/null
innen "sudo familienwoelkchen --version >/dev/null 2>&1; sudo systemd-run --quiet --wait --pipe --uid=prosody python3 -I -c \"
import sqlite3; c=sqlite3.connect('/srv/xmpp/daten/prosody.sqlite')
for a,b in (('anna','bert'),('bert','anna')):
    c.execute('INSERT INTO prosody (host,user,store,key,type,value) VALUES (?,?,?,?,?,?)',('xmpp.familie.test',a,'roster',b+'@xmpp.familie.test','json','{\\\"subscription\\\":\\\"both\\\",\\\"groups\\\":{}}'))
c.commit()\""
echo "  Gruppenchat: $(xc raum $A "'$xa'" $R hallo $B)"; xc senden $A "'$xa'" $B "'wartet auf dich'" | sed 's/^/  wartende Nachricht: /'
xc slot $A "'$xa'" bild.jpg 13 > "$tmp/slot"
python3 - "$tmp/slot" > "$tmp/put.sh" <<'P'
import json,sys
s=json.load(open(sys.argv[1])); k=" ".join("-H '%s: %s'"%i for i in s["kopf"].items())
print("printf 'Bild im Chat\\n' | curl -s -o /dev/null -w '%%{http_code}' --cacert /home/labor/pebble.pem --resolve xmpp.familie.test:443:198.51.100.10 -X PUT %s -H 'Content-Type: application/octet-stream' --data-binary @- '%s'"%(k,s["put"]))
P
echo "  Bild hochgeladen: $(aussen "$(cat "$tmp/put.sh")")"
gapi() { innen "sudo -u fw-gps curl -s --unix-socket /run/familienwoelkchen-ortung/api.sock -H 'Content-Type: application/json' -d '$2' http://x/v1/$1"; }
gapi anlegen '{"name":"Annas Handy"}' > "$tmp/g"; gid=$(feld "d['geraet']['id'] if 'geraet' in d else d['id']" < "$tmp/g"); gapi freigeben "{\"geraet\":\"$gid\",\"stunden\":24}" > "$tmp/gf"
br erscheinungsbild.setzen '{"bild":"matrix"}' >/dev/null; br impressum.setzen '{"text":"Labor-Impressum"}' >/dev/null
br updates.uhrzeit '{"uhrzeit":"03:30"}' >/dev/null 2>&1
pub=$(aussen "umask 077; wg genkey > /home/labor/a.key; wg pubkey < /home/labor/a.key")
rpc vpn anlegen "{\"name\":\"Annas Laptop\",\"public_key\":\"$pub\",\"ablauf\":0}" | feld "d['konfig']" > "$tmp/a.conf"; "$V" scp "$n" "$tmp/a.conf" vm:/home/labor/a.conf
aussen "sudo sh -c 'sed -i \"s|<PRIVATER_SCHLUESSEL>|\$(cat /home/labor/a.key)|\" /home/labor/a.conf; sh /home/labor/geraet.sh auf a /home/labor/a.conf'"
pk=$(innen 'sudo cat /etc/familienwoelkchen/podcast/schluessel.env' | cut -d= -f2)
python3 - "$tmp" "$ap" "$ml" "$mp" "$xa" "$xb" "$c2" "$pk" "$R" > "$tmp/geraete.json" <<'P'
import json,sys
t,ap,ml,mp,xa,xb,c2,pk,r=sys.argv[1:]
g=json.load(open(t+"/g"))["daten"]; f=json.load(open(t+"/gf"))["daten"]; ge=g.get("geraet",g)
json.dump({"nextcloud":{"login":"anna","passwort":ap},"mail":[ml,mp],"xmpp":[["anna@xmpp.familie.test",xa],["bert@xmpp.familie.test",xb]],"raum":r,
 "upload":json.load(open(t+"/slot"))["get"],"gps":[ge["login"],g["passwort"]],"gps_link":"/ort/"+f["token"],"lernen":["mia_3b","geheim-2026"],"code":c2,
 "proxy":"/werkzeuge/proxy.php?schluessel="+pk+"&url=https%3A%2F%2F198.51.100.2%2F"},sys.stdout)
P
"$V" scp "$n" "$tmp/geraete.json" vm:/home/labor/geraete.json
bis 60 'br erscheinungsbild.lesen | grep -q matrix'; ruhig
nutzer vorher
admin einrichten "'$(innen 'sudo cat /root/zugangsdaten-1.json' | python3 -c "import json,sys; print([json.loads(z)['passwort'] for z in sys.stdin if '//admin.' in z][0])")'" > "$tmp/ae" 2>&1; zaehle "$tmp/ae"
pads > "$W/pads"; echo "  Pads: $(cat "$W/pads")"; dienste_laufend > "$W/dienste"; echo "  laufende Dienste: $(wc -l < "$W/dienste")" ;;
u)
echo "== u: Update v2.8 → v2.9 und Archiv aus v2.8"
"$V" scp "$z" "$root/docs/s9/labor/voll.py" vm:/home/labor/voll.py
innen "sudo cat /home/labor/voll.py | sudo -u fw-admin python3 - '{\"nextcloud\":true,\"mail\":true}'" > "$W/alt-v28.age" 2> "$tmp/voll"; tail -1 "$tmp/voll" | sed 's/^/  v2.8-Vollbackup: /'
freigaben v2.9 "$rel29"; innen "sudo python3 -I /home/labor/profil-setzen.py freigabe_quelle '\"http://198.51.100.2:8080/\"'"; ruhig
# Update mit knapper Platte: 7 GiB frei (PROZESS.md 26.3).
innen 'f=$(df --output=avail -B1 /var/lib | tail -1); sudo fallocate -l $((f - 7*1024*1024*1024)) /var/lib/ballast'; echo "  frei vor dem Update: $(innen 'df -h --output=avail /var/lib | tail -1')"
t0=$(date +%s)
timeout 1500 "$V" ssh "$z" "sudo script -qefc 'familienwoelkchen update' /dev/null" > "$tmp/u" 2>&1; rc=$?; echo "  Dauer: $(($(date +%s) - t0)) s"
sed 's/\x1b\[[0-9;]*[A-Za-z]//g' "$tmp/u" | tr '\r' '\n' | grep -aE 'FamilienWölkchen:|zurückgestellt|zurückgenommen' | grep -av '░' | sort -u | sed 's/^/  /' | head -5
pruef $([ $rc = 0 ] && [ "$(version)" = v2.9 ]; echo $?) "Update mit 7 GiB frei, ohne SSH-Bestätigung"
innen 'sudo rm -f /var/lib/ballast'
ruhig; q=$(innen 'ls /etc/apt/sources.list.d; sudo apt-get update 2>&1 | grep -c "^\(Err\|E:\|W:\)"; apt-cache policy | grep -oE "https?://[^ ]*debian[^ ]*" | sort -u' | tr '\n' ' '); echo "  $q"
pruef $(echo "$q" | grep -q ' 0 https://deb.debian.org/debian https://' && ! echo "$q" | grep -q ' debian.sources'; echo $?) "Paketquellen: nur deb.debian.org und security.debian.org, ohne Fehler ladbar"
d=$(fehlende); pruef $([ -z "$d" ]; echo $?) "alle Dienste laufen ${d:+(fehlt: $d)}"
nutzer nachher >/dev/null; grep '^FEHLER' "$tmp/nu"; pruef $(! grep -q '^FEHLER' "$tmp/nu"; echo $?) "Geräte der Nutzer nach dem Update unverändert" ;;
r)
echo "== r: Archiv aus v2.8 auf v2.9 einspielen"
zurueck > "$tmp/r" 2>&1; rc=$?; tail -4 "$tmp/r" | sed 's/^/  | /'
pruef $([ $rc = 0 ]; echo $?) "Vollbackup aus v2.8 auf v2.9 eingespielt"
ruhig; nutzer nachher; [ "$(pads)" = "$(cat "$W/pads")" ]; pruef $? "Pads vollständig"
[ -z "$(uebrig)" ]; pruef $? "keine Reste $(uebrig)" ;;
m)
echo "== m: Umzug"
zurueck > /dev/null 2>&1
nutzer vorher >/dev/null
angehalten() { innen 'systemctl is-active postfix dovecot familienwoelkchen-etherpad familienwoelkchen-lernen familienwoelkchen-xmpp familienwoelkchen-ortung' | sort | uniq -c | tr -s ' \n' ' '; }
# Mehr Bilder im Chat, als der neue Server anfangs fasst (500 MB): Teil n muss den
# Bereich selbst vergrößern.
br xmpp.vergroessern '{"um":500000000}' > /dev/null; bis 200 '[ "$(innen "df -BM --output=avail /srv/xmpp | tail -1" | tr -dc 0-9)" -gt 650 ]'
innen 'sudo -u prosody sh -c "cd /srv/xmpp/daten/upload*/ && head -c 600M /dev/urandom > labor-gross.bin && sha256sum < labor-gross.bin"' > "$W/gross.sha"; ruhig
echo "-- Abbruch im Download"
admin voll umzug abbruch 300000000 2> "$tmp/ab" > /dev/null; sed 's/^/  /' "$tmp/ab" | tail -1
bis 240 '[ -z "$(fehlende)" ] && web cloud.familie.test /status.php | grep -q "\"maintenance\":false"'; pruef $? "nach dem Abbruch läuft alles wieder"
[ -z "$(uebrig)" ]; pruef $? "keine Reste $(uebrig)"
echo "-- Stromausfall im Download"
admin voll umzug 2>/dev/null | head -c 200000000 > /dev/null & sleep 1; bis 300 'innen "sudo test -e /var/lib/familienwoelkchen-betrieb/umzug.json"'; sleep 5; kill -9 "$(cat "$L/vm/$z/pid")"; aussen 'pkill -f "[h]ome/labor/admin.py voll umzug"'; wait; sleep 2
FW_x=1 "$V" start "$z" 4096 "$(cat "$L/vm/$z/port")" 32 198.51.100.10 | tail -1 | sed 's/^/  /'
bis 400 '[ -z "$(fehlende)" ] && web cloud.familie.test /status.php | grep -q "\"maintenance\":false"'; pruef $? "nach dem Stromausfall läuft alles wieder ($(fehlende))"
# Der unterbrochene Auftrag endet erst nach dem Start der Dienste; bis dahin lehnt der
# Server ein neues Vollbackup ab.
ruhig; bis 120 'br jobs.liste | grep -q "daten" && ! br jobs.liste | grep -qE "\"zustand\":\"(queued|preflight|running|verifying)\""'; pruef $? "der unterbrochene Auftrag ist beendet"
echo "-- vollständiges Vollbackup"
t0=$(date +%s); admin voll umzug 2> "$tmp/vo" > "$W/umzug.age"; grep -v '^ *$' "$tmp/vo" | tail -2 | cut -c1-300 | sed 's/^/  /'; echo "  Dauer: $(($(date +%s) - t0)) s"
a=$(angehalten); echo "  Dienste: $a $(innen "systemctl --failed --plain --no-legend" | cut -c1-80 | tr "\n" " ")"; pruef $([ "$a" = " 6 inactive " ]; echo $?) "alle Dienste mit Nutzerdaten angehalten"
pruef $(web cloud.familie.test /status.php | grep -q '"maintenance":true'; echo $?) "Nextcloud im Wartungsmodus"
pruef $(! aussen 'timeout 5 bash -c "exec 3<>/dev/tcp/198.51.100.10/25; head -c 3 <&3"' 2>/dev/null | grep -q 220; echo $?) "fremde Mailserver werden nicht bedient und kommen wieder"
admin seite /sicherung | grep -o 'Für den Umzug angehalten.\{0,60\}' | head -1 | sed 's/^/  | /'
innen 'sudo systemctl restart postfix; sudo systemctl start dovecot familienwoelkchen-xmpp'; pruef $([ "$(angehalten)" = " 6 inactive " ]; echo $?) "ein Startversuch (Paketupdate, Auftrag) ändert daran nichts"
id=$(br job.starten '{"art":"update-sofort"}' | feld "d['id']"); bis 120 "br job.status '{\"id\":$id}' | grep -q UMZUG_AKTIV"; pruef $? "kein Update während des Umzugs"
innen 'sudo reboot' 2>/dev/null; sleep 15; bis 200 'innen true'; sleep 75; a=$(angehalten); pruef $([ "$a" = " 6 inactive " ]; echo $?) "auch nach einem Neustart angehalten ($a)"
s=$(br ereignisse.liste | python3 -c "import json,sys,time; print(sum(1 for r in json.load(sys.stdin)['daten'] if r['code']=='DIENST_AUSGEFALLEN' and r['letztes']>$t0))"); pruef $([ "$s" = 0 ]; echo $?) "kein Fehlalarm der Dienstüberwachung"
einspielen "$W/umzug.age" --pruefen > "$tmp/p" 2>&1; rc=$?; tail -1 "$tmp/p" | sed 's/^/  | /'; pruef $rc "Archiv auf dem alten Server geprüft, ohne etwas zu ändern"
echo "-- Umzug abbrechen, dann erneut"
admin umzug-ende >/dev/null; bis 240 '[ -z "$(fehlende)" ] && web cloud.familie.test /status.php | grep -q "\"maintenance\":false"'; pruef $? "„Umzug abbrechen“ startet alles wieder ($(fehlende))"
ruhig; admin voll umzug 2> "$tmp/vo" > "$W/umzug.age"; pruef $([ "$(angehalten)" = " 6 inactive " ] && tail -1 "$tmp/vo" | grep -q "$(stat -c %s "$W/umzug.age") von $(stat -c %s "$W/umzug.age")"; echo $?) "zweites Umzugsbackup vollständig" ;;
n)
echo "== n: Neuinstallation und Wiederherstellung"
"$V" stop "$z"; z=$neu; "$V" rm "$z" 2>/dev/null; echo "$z" > "$W/ziel"; t0=$(date +%s)
"$V" start "$z" 4096 2291 32 198.51.100.10 | tail -1 | sed 's/^/  /'
[ -s "$tmp/pebble.pem" ] || ca
FW_LABOR_PROFIL="$W/testlabor.json" "$root/docs/s3/labor/installieren.sh" "$z" "$rel29" 1 -- --domain familie.test --ipv6 nein --nextcloud-gb 5 --komponenten $alle | tail -1 | sed 's/^/  /'
pruef $([ "$(version)" = v2.9 ]; echo $?) "frische Installation nach $(($(date +%s) - t0)) s"
hilfen; q=$(innen 'ls /etc/apt/sources.list.d; apt-cache policy | grep -c mirrors'); pruef $(! echo "$q" | grep -q '^debian.sources\|^[1-9]'; echo $?) "Paketquellen schon bei der Installation umgestellt"
echo "  Nextcloud-Speicher neu: $(innen 'df -h --output=size /srv/nextcloud | tail -1')"; ula1=$(innen 'sudo cat /etc/familienwoelkchen/vpn.json' | grep -o 'fd[0-9a-f:]*/48')
t1=$(date +%s); einspielen "$W/umzug.age" --ja > "$tmp/r" 2>&1; rc=$?; sed 's/^/  | /' "$tmp/r" | tail -22; echo "  Dauer: $(($(date +%s) - t1)) s"
pruef $([ $rc = 0 ]; echo $?) "Vollbackup eingespielt, ein Befehl ohne weitere Fragen"
pruef $(grep -q 'Speicherbereich von XMPP ist zu klein' "$tmp/r" && [ "$(innen 'sudo sh -c "cat /srv/xmpp/daten/upload*/labor-gross.bin | sha256sum"')" = "$(cat "$W/gross.sha")" ]; echo $?) "zu kleiner XMPP-Bereich von selbst vergrößert, Dateien vollständig"
ula2=$(innen 'sudo cat /etc/familienwoelkchen/vpn.json' | grep -o 'fd[0-9a-f:]*/48'); echo "  Gerätenetz: $ula1 → $ula2, Firewall: $(innen "sudo nft list ruleset | grep -c '${ula2%%::*}'") Regeln"
pruef $([ "$ula1" != "$ula2" ] && [ "$(innen "sudo nft list ruleset | grep -c '${ula1%%::*}'")" = 0 ]; echo $?) "Gerätenetz überall übernommen"
echo "  -- Geräte der Nutzer, unverändert:"; bis 60 'web familie.test / | grep -q Willkommen'; nutzer nachher
[ "$(pads)" = "$(cat "$W/pads")" ]; pruef $? "Pads vollständig"
p=$(rpc mail uebersicht | feld "(d['port25_info']['nachgewiesen'], d.get('pruefung'))"); echo "  Port 25: $p"; pruef $([ "$p" = "(True, None)" ]; echo $?) "Mail arbeitet sofort, Port-25-Nachweis gilt weiter"
p=$(rpc vpn status | feld "d.get('pruefung')"); pruef $([ "$p" = None ]; echo $?) "VPN ohne Freigabeschritt"
[ -z "$(uebrig)" ]; pruef $? "keine Reste $(uebrig)"; d=$(fehlende); pruef $([ -z "$d" ]; echo $?) "dieselben Dienste laufen wie vorher ${d:+(fehlt: $d)}" ;;
k)
echo "== k: Archiv passt nicht"
innen 'sudo fallocate -l 1500M /srv/nextcloud/daten/ballast'
einspielen "$W/umzug.age" --ja > "$tmp/r" 2>&1; rc=$?; tail -2 "$tmp/r" | sed 's/^/  | /'
pruef $([ $rc != 0 ] && grep -q 'liegen schon Daten' "$tmp/r" && [ -z "$(fehlende)" ]; echo $?) "voller Speicher: vor dem Lesen abgelehnt, nichts angehalten"
innen 'sudo rm -f /srv/nextcloud/daten/ballast'
id=$(br job.starten '{"art":"gps-abwahl"}' | feld "d['id']"); bis 200 "br job.status '{\"id\":$id}' | grep -q succeeded"
einspielen "$W/umzug.age" --ja > "$tmp/r" 2>&1; rc=$?; tail -2 "$tmp/r" | sed 's/^/  | /'
pruef $([ $rc != 0 ] && grep -q 'fehlt, was die Sicherung enthält: GPS' "$tmp/r"; echo $?) "fehlende Komponente: vor dem Lesen genannt"
id=$(br job.starten '{"art":"gps-anwahl"}' | feld "d['id']"); bis 600 "br job.status '{\"id\":$id}' | grep -q succeeded"
head -c 400000000 "$W/umzug.age" > "$tmp/kurz.age"; innen 'sudo sh -c "rm -rf /srv/nextcloud/daten/anna/files/Fotos"'
einspielen "$tmp/kurz.age" --ja > "$tmp/r" 2>&1; rc=$?; tail -2 "$tmp/r" | sed 's/^/  | /'
pruef $([ $rc != 0 ] && grep -q 'nichts verändert' "$tmp/r" && [ -z "$(uebrig)" ] && [ -z "$(fehlende)" ]; echo $?) "abgeschnittenes Archiv: abgelehnt, aufgeräumt, alles läuft"
einspielen "$W/umzug.age" --ja > "$tmp/r" 2>&1; pruef $? "danach erneut vollständig eingespielt"; ruhig ;;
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
echo "Abnahme v2.9 (Teile $teile): $anzahl Prüfungen, $fails Fehler"
[ $fails = 0 ]
