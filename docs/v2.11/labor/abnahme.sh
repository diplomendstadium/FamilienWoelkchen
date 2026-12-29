#!/bin/sh
# v2.11-Abnahme auf lokalen Labor-VMs mit Testbuilds (kein Produktcode, nichts
# wird veröffentlicht). Voraussetzung und Aufbau: docs/v2.11/labor/README.md.
# Aufruf: abnahme.sh FREIGABE_V2.11 [TEILE]
#   a  v2.10: Ausgangslage, kein Erscheinungsbild gewählt, Gruppen ohne Nachrichten-IDs
#   u  Update v2.10 → v2.11; Geräte unverändert
#   r  Reaktionen in Gruppen- und Einzelchats
#   m  Matrix als Standard, eigene Wahl bleibt
#   n  Vollbackup, Neuinstallation
#   e  Einspielen mit einem Befehl, danach alle Geräte ohne Änderung, Reaktionen
#   b  Betrieb nach allem: Selbsttest, Integrität, AppArmor
#   k  Updates mit knapper Platte: Ablehnung, Rücknahme, Erfolg mit 7 GiB (eigene VM)
#   i  frische Installation, während der Jobausführer alle zwei Sekunden startet (eigene VM)
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$here/../../..
V=$root/docs/s1/labor/vm.sh
L=${FW_LABOR:-$HOME/.cache/fw-labor}
rel=$1; teile=${2:-aurmneb}
n=${FW_LABOR_NETZ:-s1-netz}; z=${FW_LABOR_ZIEL:-v211-ziel}; neu=${FW_LABOR_NEU:-v211-neu}
W=$L/v211/lauf; mkdir -p "$W"; chmod 700 "$W"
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
	for f in "$root/docs/v2.9/labor/nutzer.py" "$root/docs/v2.9/labor/admin.py" "$here/reaktionen.py" "$root/docs/v2.10/labor/tls.sh" "$root/docs/v2.0/labor/xmpp-labor.py" "$root/docs/s6/labor/geraet.sh" "$root/docs/s2/labor/verwaltung-pruefen.py"; do "$V" scp "$n" "$f" "vm:/home/labor/$(basename "$f")"; done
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
	"$V" scp "$z" "$root/docs/v2.10/labor/auffrischen.py" vm:/home/labor/auffrischen.py
	aussen 'cat /home/labor/geraete.json' | innen 'sudo python3 -I /home/labor/auffrischen.py' > "$tmp/geraete.json" && [ -s "$tmp/geraete.json" ] && "$V" scp "$n" "$tmp/geraete.json" vm:/home/labor/geraete.json
}
# wartende_nachricht: Anna schreibt Bert, der nicht verbunden ist.
wartende_nachricht() { aussen "timeout 90 python3 -I /home/labor/xmpp-labor.py senden $(aussen 'python3 -c "import json; g=json.load(open(\"/home/labor/geraete.json\")); print(*[repr(x) for x in g[\"xmpp\"][0]], g[\"xmpp\"][1][0])"') 'wartet auf dich'"; }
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
db() { innen "sudo python3 -I -c \"import sqlite3; c=sqlite3.connect('/var/lib/familienwoelkchen-betrieb/betrieb.db'); [print(*r) for r in c.execute(\\\"$1\\\")]; c.commit()\""; }
reaktionen() { aussen "python3 -I /home/labor/reaktionen.py $1 $(aussen 'python3 -c "import json; g=json.load(open(\"/home/labor/geraete.json\")); print(*[repr(x) for x in g[\"xmpp\"][0]+g[\"xmpp\"][1]])"')" > "$tmp/re" 2>&1; zaehle "$tmp/re"; grep -q '^OK' "$tmp/re" || { anzahl=$((anzahl+1)); fails=$((fails+1)); echo "FEHLER  Reaktionen: kein Ergebnis"; }; }
bild_ist() { web familie.test /stil.css > "$tmp/stil"; case $1 in matrix) grep -q '^/\* „Matrix“' "$tmp/stil" && grep -q 'fcknzsfckafd' "$tmp/stil" ;; neon) grep -q 'Neon-Werkstatt' "$tmp/stil" && ! grep -q 'fcknzsfckafd' "$tmp/stil" ;; esac; }
nc_farbe() { occ theming:config primary_color | grep -o '#[0-9a-f]*'; }

frei() { innen 'df -B1M --output=avail /var/lib | tail -1' | tr -d ' '; }
fuellen() { innen "sudo rm -f /var/fuell; f=\$(df -B1M --output=avail /var/lib | tail -1); sudo fallocate -l \$((f-$1))M /var/fuell"; echo "  frei: $(frei) MiB"; }
reserviert() { db "SELECT count(*) FROM reservation"; }
# Ohne die Meldungen, die der Server selbst an sein Sammelpostfach schickt.
bestand() { printf '%s Pads, ' "$(pads)"; innen 'sudo sh -c "find /srv/nextcloud/daten -path \"*/files/*\" -type f | wc -l; find /var/lib/familienwoelkchen-postfach -type f \( -path \"*/cur/*\" -o -path \"*/new/*\" \) -exec grep -L \"^Return-Path: <benachrichtigung@\" {} + | wc -l"' | paste -sd/ | sed 's|/| Dateien, |; s|$| Mails|'; }
pids() { innen 'for d in admin mail vpn; do systemctl show -p MainPID --value familienwoelkchen-verwaltung@$d.service; done' | tr '\n' ' '; }
wecken() { for d in admin mail vpn; do web $d.familie.test / -o /dev/null; done; }
aktualisieren() {
	timeout 1500 "$V" ssh "$z" "sudo script -qefc 'familienwoelkchen update' /dev/null" > "$tmp/u" 2>&1
	sed 's/\x1b\[[0-9;]*[A-Za-z]//g' "$tmp/u" | tr '\r' '\n' | grep -aE '^(FamilienWölkchen|Debian-Updates|Auftrag )' | tee "$tmp/e" | sed 's/^/  | /'
}

for t in $(echo "$teile" | sed 's/./& /g'); do case $t in
a)
echo "== a: Ausgangslage auf v2.10"
rm -f "$W/ziel"; cp "$L/v210/lauf/testlabor.json" "$L/v210/lauf/schluessel.txt" "$L/v210/lauf/d.id" "$W/"
ca; hilfen
innen 'sudo sh -c "cat > /etc/familienwoelkchen/testlabor.json"' < "$W/testlabor.json"
innen 'sudo sh -c "systemctl stop caddy; rm -rf /var/lib/caddy/.local/share/caddy/certificates /var/lib/caddy/.local/share/caddy/acme; systemctl start caddy; systemctl reset-failed"'
bis 180 'web familie.test / | grep -q Willkommen'; bis 180 'web cloud.familie.test /login | grep -qi nextcloud'
innen 'sudo systemctl start familienwoelkchen-xmpp-zertifikat.service familienwoelkchen-mail-zertifikat.service'; ruhig
aussen "for g in b c d f; do sudo sh /home/labor/geraet.sh ab \$g; done; sudo sh /home/labor/geraet.sh auf a /home/labor/a.conf; sudo sh /home/labor/geraet.sh auf d /home/labor/d.conf" >/dev/null 2>&1
bis 60 'geht a && geht d'; pruef $? "VPN-Geräte mit und ohne Zusatzschlüssel verbunden"
# Wie auf einem Server, dessen Betreiber nie ein Erscheinungsbild gewählt hat.
br erscheinungsbild.setzen '{"bild":"neon"}' >/dev/null; sleep 2; ruhig
db "DELETE FROM setting WHERE key='erscheinungsbild'"
bild_ist neon; pruef $? "v2.10 ohne Wahl: Neon-Werkstatt"
innen "cd /opt/familienwoelkchen-etherpad/aktuell/src && NODE_EXTRA_CA_CERTS=/home/labor/pebble.pem node --require tsx/cjs /home/labor/pad-pruefen.cjs anlegen 3" 2>&1 | tail -1 | sed 's/^/  /'
auffrischen; reaktionen bestand; wartende_nachricht | sed 's/^/  wartende Nachricht: /'
nutzer vorher; pads > "$W/pads"; dienste_laufend > "$W/dienste"; echo "  Pads: $(cat "$W/pads"), laufende Dienste: $(wc -l < "$W/dienste")" ;;
u)
echo "== u: Update v2.10 → v2.11"
freigaben v2.11 "$rel"; innen "sudo python3 -I /home/labor/profil-setzen.py freigabe_quelle '\"http://198.51.100.2:8080/\"'"; ruhig
t0=$(date +%s); timeout 1500 "$V" ssh "$z" "sudo script -qefc 'familienwoelkchen update' /dev/null" > "$tmp/u" 2>&1; rc=$?; echo "  Dauer: $(($(date +%s) - t0)) s"
sed 's/\x1b\[[0-9;]*[A-Za-z]//g' "$tmp/u" | tr '\r' '\n' | grep -aE 'FamilienWölkchen:|zurückgestellt|zurückgenommen' | grep -av '░' | sort -u | sed 's/^/  /' | head -5
pruef $([ $rc = 0 ] && [ "$(version)" = v2.11 ]; echo $?) "Update ohne SSH-Bestätigung"; ruhig
d=$(fehlende); pruef $([ -z "$d" ]; echo $?) "alle Dienste laufen ${d:+(fehlt: $d)}"
bis 60 'geht a && geht d'; pruef $? "VPN-Geräte unverändert verbunden"
# Der Wechsel zu Matrix ist hier gewollt (Teil m prüft ihn); alles andere bleibt gleich.
aussen 'python3 -c "import hashlib,json,subprocess; p=\"/home/labor/stand-vorher.json\"; s=json.load(open(p)); s[\"stil\"]=hashlib.sha256(subprocess.check_output([\"curl\",\"-s\",\"--cacert\",\"/home/labor/pebble.pem\",\"--resolve\",\"familie.test:443:198.51.100.10\",\"https://familie.test/stil.css\"])).hexdigest(); json.dump(s,open(p,\"w\"))"'
nutzer nachher; [ "$(pads)" = "$(cat "$W/pads")" ]; pruef $? "Pads vollständig" ;;
r)
echo "== r: Reaktionen"
innen 'sudo cat /etc/familienwoelkchen/xmpp/prosody/prosody.cfg.lua' > "$tmp/k"
pruef $(grep -q 'modules_enabled = { "fw_stanzaid" }' "$tmp/k" && ! grep -q '"mam"\|muc_mam' "$tmp/k"; echo $?) "Modul nur in der Gruppenkomponente, kein Archiv"
reaktionen pruefen
innen 'sudo familienwoelkchen diagnose xmpp' > "$tmp/d" 2>&1; grep -ai 'stanzaid\|traceback\|error' "$tmp/d" | head -3 | sed 's/^/  /'
pruef $(! grep -aqi 'stanzaid\|traceback' "$tmp/d"; echo $?) "Prosody meldet nichts zum Modul" ;;
m)
echo "== m: Matrix"
bild_ist matrix; pruef $? "ohne Wahl gilt nach dem Update Matrix"
[ "$(nc_farbe)" = '#2bff6e' ]; pruef $? "auch in Nextcloud"
for h in familie.test/ familie.test/sonstiges/ familie.test/impressum/ admin.familie.test/anmelden mail.familie.test/anmelden vpn.familie.test/anmelden pad.familie.test/ xmpp.familie.test/ lernen.familie.test/; do
	web "${h%%/*}" "/${h#*/}" > "$tmp/s"; grep -q '<div class="regen" aria-hidden="true"><i>' "$tmp/s" || echo "  ohne Regen: $h"
done > "$tmp/ohne"; cat "$tmp/ohne"; [ ! -s "$tmp/ohne" ]; pruef $? "alle neun Seiten tragen den Regen"
! web admin.familie.test /anmelden | grep -q '<script'; pruef $? "Anmeldeseite weiter ohne Skript"
br erscheinungsbild.setzen '{"bild":"neon"}' >/dev/null; sleep 2; ruhig; bild_ist neon && [ "$(nc_farbe)" = '#7a52ff' ]; pruef $? "Neon-Werkstatt wählbar"
innen 'sudo familienwoelkchen update' > "$tmp/u2" 2>&1; ruhig; bild_ist neon; pruef $? "eigene Wahl bleibt beim nächsten Lauf"
br erscheinungsbild.setzen '{"bild":"matrix"}' >/dev/null; sleep 2; ruhig; bild_ist matrix; pruef $? "zurück zu Matrix" ;;
n)
echo "== n: Vollbackup und Neuinstallation"
auffrischen; wartende_nachricht | sed 's/^/  wartende Nachricht: /'; nutzer vorher; ruhig; vollbackup > "$W/neu.age"; tail -1 "$tmp/voll" | sed 's/^/  Vollbackup: /'
"$L/bin/age" --version | sed 's/^/  Programm age /'; "$L/bin/age" -d -i "$W/schluessel.txt" "$W/neu.age" 2>"$tmp/age" | tar -tf - > "$tmp/inhalt" 2>/dev/null; echo "  mit dem Programm age: $(wc -l < "$tmp/inhalt") Einträge $(head -1 "$tmp/age")"
"$V" stop "$z"; z=$neu; "$V" rm "$z" 2>/dev/null; echo "$z" > "$W/ziel"; t0=$(date +%s)
"$V" start "$z" 4096 2294 32 198.51.100.10 | tail -1 | sed 's/^/  /'
FW_LABOR_PROFIL="$W/testlabor.json" "$root/docs/s3/labor/installieren.sh" "$z" "$rel" 1 -- --domain familie.test --ipv6 nein --nextcloud-gb 5 --komponenten $alle | tail -1 | sed 's/^/  /'
pruef $([ "$(version)" = v2.11 ]; echo $?) "frische Installation nach $(($(date +%s) - t0)) s"; hilfen ;;
e)
echo "== e: Einspielen und alle Geräte"
# Läuft auf dem neuen Server gerade einer der ersten geplanten Aufträge, lehnt restore ab.
ruhig
einspielen_mit "$W/schluessel.txt" "$W/neu.age" --ja > "$tmp/r" 2>&1; rc=$?; tail -4 "$tmp/r" | sed 's/^/  | /'; pruef $rc "Vollbackup eingespielt"
bis 60 'web familie.test / | grep -q Willkommen'; bis 90 'geht a && geht d'; pruef $? "VPN-Geräte mit und ohne Zusatzschlüssel ohne Änderung verbunden"
# Das Erscheinungsbild setzt ein Folgeauftrag um; ihn startet die minütliche Prüfung.
t0=$(date +%s); bis 120 'bild_ist matrix'; echo "  Erscheinungsbild nach $(($(date +%s) - t0)) s umgesetzt"; ruhig
nutzer nachher; [ "$(pads)" = "$(cat "$W/pads")" ]; pruef $? "Pads vollständig"
[ -z "$(uebrig)" ]; pruef $? "keine Reste $(uebrig)"; d=$(fehlende); pruef $([ -z "$d" ]; echo $?) "dieselben Dienste laufen wie vorher ${d:+(fehlt: $d)}"
bild_ist matrix; pruef $? "Erscheinungsbild übernommen"; reaktionen pruefen ;;
b)
echo "== b: Betrieb"
ruhig; innen 'sudo familienwoelkchen selbsttest' > "$tmp/st" 2>&1; grep -a -E '^\[(Problem|Warnung)\]' "$tmp/st" | sed 's/^/  /' | head
pruef $(grep -aq 'in Ordnung' "$tmp/st" && ! grep -a '^\[Problem\]' "$tmp/st" | grep -v -q 'Mail-DNS'; echo $?) "Selbsttest ohne Problem (außer Mail-DNS der Laborzone)"
innen 'sudo familienwoelkchen integritaet' > "$tmp/i" 2>&1; rc=$?; grep -v '^{' "$tmp/i" | sed 's/^/  /' | head -6; pruef $([ $rc = 0 ] && grep -q 'Keine Auffälligkeiten' "$tmp/i"; echo $?) "Integritätsprüfung ohne Befund"
innen "sudo dmesg | grep -a 'apparmor=\"DENIED\"' | grep -a 'profile=\"familienwoelkchen-'" > "$tmp/vv"; sed 's/^/  /' "$tmp/vv" | head -5; pruef $([ ! -s "$tmp/vv" ]; echo $?) "AppArmor hat nichts verweigert"
f=$(innen 'systemctl --failed --plain --no-legend' | awk '{print $1}' | tr '\n' ' '); pruef $([ -z "$f" ]; echo $?) "keine fehlgeschlagene Unit $f" ;;
k)
echo "== k: Updates mit knapper Platte"
z=${FW_LABOR_KNAPP:-v211-knapp}; ca; hilfen
innen 'sudo sh -c "cat > /etc/familienwoelkchen/testlabor.json"' < "$W/testlabor.json"
innen 'sudo sh -c "systemctl stop caddy; rm -rf /var/lib/caddy/.local/share/caddy/certificates /var/lib/caddy/.local/share/caddy/acme; systemctl start caddy; systemctl reset-failed"'
bis 180 'web familie.test / | grep -q Willkommen'
innen 'sudo systemctl start familienwoelkchen-xmpp-zertifikat.service familienwoelkchen-mail-zertifikat.service'; ruhig
freigaben v2.11 "$rel"; innen "sudo python3 -I /home/labor/profil-setzen.py freigabe_quelle '\"http://198.51.100.2:8080/\"'"; ruhig
b0=$(bestand); dienste_laufend > "$W/dienste-k"; echo "  Ausgang: $(version), $b0, $(wc -l < "$W/dienste-k") Dienste"
nichtda() { dienste_laufend > "$tmp/dl"; comm -23 "$W/dienste-k" "$tmp/dl" | tr '\n' ' '; }
fuellen 5632; wecken; p=$(pids); aktualisieren
pruef $(grep -q 'zurückgestellt (v2.11): nicht genug freier Platz, frei .* GB, nötig .* GB' "$tmp/e" && [ "$(pids)" = "$p" ] && [ "$(reserviert)" = 0 ]; echo $?) "zu wenig Platz: zurückgestellt mit Zahlen, kein Dienst neu gestartet, keine Reservierung übrig"
fuellen 7168
innen "sudo systemd-run --unit=fw-toeten --collect sh -c 'until grep -q unvollst /var/lib/familienwoelkchen/installation.json && pgrep -f \"[v]2.11/bin/familienwoelkchen install\"; do sleep 0.2; done; sleep 3; f=\$(df -B1M --output=avail /var/lib | tail -1); fallocate -l \$((f-4300))M /var/fuell2; pkill -KILL -f \"[v]2.11/bin/familienwoelkchen install\"; echo getoetet > /run/fw-toeten' >/dev/null 2>&1"
aktualisieren; echo "  Installer $(innen 'cat /run/fw-toeten'), frei: $(frei) MiB"; ruhig; b=$(bestand); wecken; d=$(nichtda); echo "  Version $(version), $b, nicht aktiv: ${d:-keine}"
pruef $(grep -q 'auf den vorherigen Stand zurückgenommen (v2.11)' "$tmp/e" && [ "$(version)" = v2.10 ] && [ "$b" = "$b0" ] && [ -z "$d" ] && [ "$(reserviert)" = 0 ]; echo $?) "Installer mitten im Update getötet: vollständig zurückgenommen, Bestand und Dienste wie vorher"
innen 'sudo rm -f /var/fuell2'; fuellen 7168; aktualisieren; ruhig; b=$(bestand); d=$(nichtda); echo "  $b, nicht aktiv: ${d:-keine}"
pruef $([ "$(version)" = v2.11 ] && [ "$b" = "$b0" ] && [ -z "$d" ]; echo $?) "dasselbe Update gelingt danach mit 7 GiB"
innen 'sudo rm -f /var/fuell'; "$V" stop "$z" ;;
i)
echo "== i: frische Installation unter Druck"
z=${FW_LABOR_DRUCK:-v211-druck}; "$V" rm "$z" 2>/dev/null; "$V" start "$z" 4096 2296 32 198.51.100.10 | sed 's/^/  /'; ca
innen "sudo systemd-run --unit=fw-druck --collect sh -c 'while :; do systemctl start familienwoelkchen-jobs.service && echo >> /run/fw-druck.zahl; sleep 2; done' >/dev/null 2>&1"
t0=$(date +%s); FW_LABOR_PROFIL="$W/testlabor.json" "$root/docs/s3/labor/installieren.sh" "$z" "$rel" 1 -- --domain familie.test --ipv6 nein --nextcloud-gb 5 --komponenten $alle > "$tmp/in" 2>&1
echo "  $(tail -1 "$tmp/in"), Dauer: $(($(date +%s) - t0)) s, Starts des Jobausführers: $(innen 'sudo cat /run/fw-druck.zahl | wc -l')"; innen 'sudo systemctl stop fw-druck'
pruef $(grep -q 'Exitcode 0' "$tmp/in" && [ "$(version)" = v2.11 ]; echo $?) "Installation mit allen Komponenten abgeschlossen"
bis 60 'bild_ist matrix'; pruef $? "Matrix ab der Installation"; hilfen ;;
*) echo "unbekannter Teil $t" >&2; exit 2 ;;
esac; done
echo
echo "Abnahme v2.11 (Teile $teile): $anzahl Prüfungen, $fails Fehler"
[ $fails = 0 ]
