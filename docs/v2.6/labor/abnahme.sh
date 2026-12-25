#!/bin/sh
# v2.6-Abnahme auf lokalen Labor-VMs mit Testbuilds (kein Produktcode, nichts
# wird veröffentlicht). Voraussetzung und Aufbau: docs/v2.6/labor/README.md.
# Aufruf: abnahme.sh FREIGABE_V2.5 FREIGABE_V2.6 [TEILE]
#   Ausgangsstand ist eine Kopie der VM aus der v2.4-Abnahme (v2.4 mit Bestand).
#   v  Laborprofil und Zertifikate anpassen, Update v2.4 → v2.5
#   u  Update v2.5 → v2.6 ohne DNS-Eintrag gps.: GPS bleibt aus, Bestand unverändert
#   m  Mail direkt an das Sammelpostfach mit Großbuchstaben: genau eine Zustellung
#   w  GPS im Betrieb wählen: Karte, Zugang, Geräte, Meldungen, Links, Browser
#   n  Neustart des Servers: GPS läuft mit seinen Daten weiter
#   a  GPS abwählen: alles gelöscht
#   i  (eigene, leere VM) Frische Installation nur mit GPS und Lernspielen
#   d  (eigene VM-Kopie) Update v2.5 → v2.6 mit DNS-Eintrag: GPS von selbst an
set -u
FW_PUPPETEER=${FW_PUPPETEER:?Verzeichnis mit puppeteer-core angeben}
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$here/../../..
V=$root/docs/s1/labor/vm.sh
L=${FW_LABOR:-$HOME/.cache/fw-labor}
rel25=$1; rel26=$2; teile=${3:-vuwna}
n=s1-netz; z=${FW_LABOR_ZIEL:-v26-ziel}
W=$L/v26/$z; mkdir -p "$W"; chmod 700 "$W"
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
fails=0; anzahl=0
innen() { "$V" ssh "$z" "$@"; }
aussen() { "$V" ssh "$n" "$@"; }
pruef() { anzahl=$((anzahl+1)); if [ "$1" = 0 ]; then echo "OK      $2"; else echo "FEHLER  $2"; fails=$((fails+1)); fi; }
br() { innen "sudo familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"$1\",\"args\":${2:-{\}}}'"; }
ms() { innen "sudo python3 /home/labor/sock.py mail $1 '${2:-{\}}'"; }
feld() { python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print($1)"; }
version() { innen 'sudo familienwoelkchen status' | sed -n 's/^Installierte Freigabe: \(v[0-9.]*\).*/\1/p'; }
bis() { ende=$(($(date +%s) + $1)); while :; do eval "$2" >/dev/null 2>&1 && return 0; [ "$(date +%s)" -lt $ende ] || return 1; sleep 3; done; }
web() { h=$1; p=$2; shift 2; aussen "curl -s -m 60 --cacert /home/labor/pebble.pem --resolve $h:443:198.51.100.10 $* 'https://$h$p'"; }
ruhig() { bis ${1:-900} 'innen true && ! innen "pgrep -f \"[f]amilienwoelkchen jobs-ausfuehren\"" | grep -q . && innen "systemctl is-system-running --wait" | grep -q running'; }
bestand() { bis 120 'br etherpad.status | feld "d[\"uebersicht\"][\"pads\"]" | grep -q "^[0-9]"'; printf '%s/%s/%s/%s' "$(ms uebersicht | feld "len(d['postfaecher'])" 2>/dev/null)" "$(br etherpad.status | feld "d['uebersicht']['pads']" 2>/dev/null)" "$(innen 'sudo test -s /srv/nextcloud/daten/labornc/files/marke.txt && echo nc')" "$(br impressum.lesen 2>/dev/null | grep -c 'Labor-Impressum')"; }
dienste_laufend() { innen "systemctl list-units --type=service --state=running --plain --no-legend" | awk '{print $1}' | grep -E '^(familienwoelkchen-|caddy|dovecot|postfix|mariadb|prosody|unbound|tor|redis|valkey)' | grep -Ev 'jobs|cron|abbruch' | sort; }
dienste() { dienste_laufend > "$tmp/dl"; comm -23 "$W/dienste" "$tmp/dl" | tr '\n' ' '; }
auftrag() { id=$(br job.starten "{\"art\":\"$1\"}" | feld "d['id']"); bis ${2:-600} "br job.status '{\"id\":$id}' | grep -Eq '\"zustand\":\"(succeeded|failed|cancelled)\"'"; br job.status "{\"id\":$id}" | feld "d['zustand']+' '+(d.get('fehlercode') or '')"; }
offen() { br ereignisse.liste | grep -o '"code":"GPS_[A-Z_]*"' | sort -u | cut -d'"' -f4 | tr '\n' ' '; }
freigaben() {
	aussen "rm -rf /home/labor/freigaben && mkdir -p /home/labor/freigaben/$1"
	"$V" scp "$n" "$2/." "vm:/home/labor/freigaben/$1/"
	# Die Karte liegt auf dem Laborserver wie bei GitHub neben der Freigabe v2.6.
	[ "$1" != v2.6 ] || aussen "ln /home/labor/karte-deutschland.pmtiles /home/labor/freigaben/v2.6/"
	aussen "printf '{\"tags\":[\"$1\"]}' > /home/labor/freigaben/freigaben.json"
	aussen "sudo systemctl stop fw-freigaben 2>/dev/null; sudo systemctl reset-failed fw-freigaben 2>/dev/null; sudo systemd-run --unit=fw-freigaben --collect -p User=labor python3 -m http.server 8080 --bind 198.51.100.2 --directory /home/labor/freigaben >/dev/null"
	innen "sudo python3 -I /home/labor/profil-setzen.py freigabe_quelle '\"http://198.51.100.2:8080/\"'"
	ruhig
}
update() {
	timeout 1500 "$V" ssh "$z" "sudo script -qefc 'familienwoelkchen update' /dev/null" > "$tmp/u" 2>&1; rc=$?
	sed 's/\x1b\[[0-9;]*[A-Za-z]//g' "$tmp/u" | tr '\r' '\n' | grep -aE 'abgeschlossen|FamilienWölkchen:|zurückgestellt|zurückgenommen' | grep -av '░' | sort -u | sed 's/^/  /' | head -8
	return $rc
}
betrieb_pruefen() {
	innen 'sudo familienwoelkchen selbsttest' > "$tmp/st" 2>&1
	grep -a -E '^\[Problem\]' "$tmp/st" | sed 's/^/  /' | head -12; grep -a -A1 'GPS –' "$tmp/st" | sed 's/^/  | /'
	pruef $(grep -aq 'in Ordnung' "$tmp/st" && ! grep -a '^\[Problem\]' "$tmp/st" | grep -v -q 'Mail-DNS'; echo $?) "$1: Selbsttest ohne Problem (außer Mail-DNS der Laborzone)"
	innen 'sudo familienwoelkchen integritaet' > "$tmp/i" 2>&1; rc=$?; grep -v '^{' "$tmp/i" | sed 's/^/  /' | head -8
	pruef $([ $rc = 0 ] && grep -q 'Keine Auffälligkeiten' "$tmp/i"; echo $?) "$1: Integritätsprüfung ohne Befund"
	innen "sudo dmesg | grep -a 'apparmor=\"DENIED\"' | grep -a 'profile=\"familienwoelkchen-'" > "$tmp/vv"; sed 's/^/  /' "$tmp/vv" | head -8
	pruef $([ ! -s "$tmp/vv" ]; echo $?) "$1: AppArmor hat nichts verweigert"
}
gpspy() { aussen 'dev=$(ip -o -4 addr show | grep " 198.51.100.2/" | cut -d" " -f2); for i in $(seq 20 59); do sudo ip addr add 198.51.100.$i/24 dev $dev 2>/dev/null; done; true'; aussen "python3 -I /home/labor/gps-pruefen.py $*" > "$tmp/g" 2>&1; sed 's/^/  /' "$tmp/g"; anzahl=$((anzahl + $(grep -c '^OK\|^FEHLER' "$tmp/g"))); f=$(grep -c '^FEHLER\|Traceback' "$tmp/g"); fails=$((fails + f)); }
pad() { innen "cd /opt/familienwoelkchen-etherpad/aktuell/src && NODE_EXTRA_CA_CERTS=/home/labor/pebble.pem node --require tsx/cjs /home/labor/pad-pruefen.cjs $*"; }
# Echtes Chromium auf diesem Rechner durch einen Tunnel; FW_PUPPETEER ist ein
# Verzeichnis mit installiertem puppeteer-core.
browser_pruefen() {
	"$V" ssh "$n" 'python3 -c "import json; z=json.load(open(\"/home/labor/gps-zustand.json\"))[\"links\"]; print(z[\"Annas Handy\"], z[\"Oma im Urlaub\"])"' > "$tmp/li"
	ssh -i "$L/ssh/labor" -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -p "$(cat "$L/vm/$n/port")" -N -L 127.0.0.1:18443:198.51.100.10:443 labor@127.0.0.1 & tun=$!
	sleep 3; (cd "$FW_PUPPETEER" && timeout 90 node "$here/browser.mjs" 18443 "$W" $(cat "$tmp/li")) > "$tmp/b" 2>&1; kill $tun
	sed 's/^/  /' "$tmp/b"; anzahl=$((anzahl + 4)); k=$(grep -c '^OK' "$tmp/b"); fails=$((fails + 4 - k))
}
karte_da() { innen 'cd /var/lib/familienwoelkchen-karte && sha256sum deutschland.pmtiles' | cut -d' ' -f1 | grep -qx "$(python3 -c "import json; print(json.load(open('$root/internal/gps/karte.json'))['sha256'])")"; }

for t in $(echo "$teile" | sed 's/./& /g'); do case $t in
v)
echo "== v: Vorbereitung und Update v2.4 → v2.5"
"$V" scp "$n" "$here/zone-v26.sh" vm:/home/labor/zone-v26.sh; "$V" scp "$n" "$here/gps-pruefen.py" vm:/home/labor/gps-pruefen.py; "$V" scp "$n" "$root/docs/s2/labor/verwaltung-pruefen.py" vm:/home/labor/verwaltung-pruefen.py
aussen 'test -s /home/labor/karte-deutschland.pmtiles' || "$V" scp "$n" "$HOME/.cache/fw-karte/karte-deutschland.pmtiles" vm:/home/labor/karte-deutschland.pmtiles
aussen 'sudo sh /home/labor/zone-v26.sh lernen tor xmpp' >/dev/null
"$root/docs/v1.7/labor/labor-profil-v17.sh" "$n" "$W/testlabor.json" >/dev/null
python3 -c "import json,sys; print(json.load(open('$W/testlabor.json'))['zertifikat_ca_pem'])" > "$tmp/pebble.pem"
"$V" scp "$n" "$tmp/pebble.pem" vm:/home/labor/pebble.pem; "$V" scp "$n" "$tmp/pebble.pem" vm:/tmp/pebble-root.pem
"$V" scp "$z" "$tmp/pebble.pem" vm:/home/labor/pebble.pem; "$V" scp "$z" "$W/testlabor.json" vm:/home/labor/testlabor.json
innen 'sudo sh -c "cat /home/labor/testlabor.json > /etc/familienwoelkchen/testlabor.json"'
# Neue Labor-CA: Zertifikate und ACME-Konto neu; ein leerer Kontoordner
# „default“ gälte sonst als Mailadresse.
innen 'sudo sh -c "systemctl stop caddy; rm -rf /var/lib/caddy/.local/share/caddy/certificates /var/lib/caddy/.local/share/caddy/acme; systemctl start caddy; systemctl reset-failed"'
bis 180 'web familie.test / | grep -q Willkommen'; r1=$?; bis 180 'web cloud.familie.test /login | grep -qi nextcloud'; r2=$?
innen 'sudo systemctl restart familienwoelkchen-xmpp-zertifikate.service 2>/dev/null; true'; ruhig
# Pads mit Inhalt: Etherpad wechselt mit v2.6 von 3.3.30 auf 3.4.0.
"$V" scp "$z" "$root/docs/s5/labor/pad-pruefen.cjs" vm:/home/labor/pad-pruefen.cjs
pad editor 2>&1 | grep -c "^OK" | sed "s/^/  Editorprüfungen vor dem Update bestanden: /"
bestand > "$W/bestand"; dienste_laufend > "$W/dienste"
freigaben v2.5 "$rel25"; update; ruhig
echo "  Version $(version), Bestand $(cat "$W/bestand"), Dienste: $(wc -l < "$W/dienste")"
pruef $([ $r1 = 0 ] && [ $r2 = 0 ] && [ "$(version)" = v2.5 ] && [ "$(bestand)" = "$(cat "$W/bestand")" ]; echo $?) "v2.5 mit Bestand läuft, Zertifikate gültig" ;;
m)
echo "== m: Mail an Sammelpostfach@ in Großschreibung ($(version))"
marke="schreibweise-$(date +%s)"
innen "printf 'From: labor@familie.test\nTo: Sammelpostfach@mail.familie.test\nSubject: $marke\n\nTest\n' | sudo sendmail -f labor@familie.test Sammelpostfach@mail.familie.test"
sleep 8; innen 'sudo postqueue -f'; sleep 8
k=$(innen "sudo doveadm search -u sammelpostfach@mail.familie.test mailbox '*' header subject $marke | wc -l")
q=$(innen "sudo postqueue -j | grep -ci '\"address\": \"sammelpostfach@mail'")
echo "  im Postfach: $k, noch in der Warteschlange: $q"
# Bis v2.5 bestand der Fehler; dort dient der Teil nur als Nachweis.
if [ "$(version)" = v2.5 ]; then pruef $([ "$k" -gt 1 ]; echo $?) "Fehler von v2.5 nachgestellt (mehrfach zugestellt)"
else pruef $([ "$k" = 1 ] && [ "$q" = 0 ]; echo $?) "genau einmal zugestellt, nichts in der Warteschlange"; fi ;;
u)
echo "== u: Update v2.5 → v2.6 ohne DNS-Eintrag gps."
freigaben v2.6 "$rel26"; t0=$(date +%s); update; rc=$?; echo "  Dauer: $(($(date +%s) - t0)) s"
pruef $([ $rc = 0 ] && [ "$(version)" = v2.6 ] && ! grep -aq 'netz-bestaetigen' "$tmp/u"; echo $?) "Update ohne SSH-Bestätigung"
ruhig; b=$(bestand); d=$(dienste); echo "  Bestand $b, nicht aktiv: ${d:-keine}"
pruef $([ "$b" = "$(cat "$W/bestand")" ] && [ -z "$d" ]; echo $?) "Bestand vollständig, alle Dienste laufen"
# Den Hinweis setzt der Zeitplan bis zu eine Minute nach dem Update.
bis 150 'offen | grep -q GPS_UPDATE_AUS'
br gps.status > "$tmp/gs"; echo "  Grund: $(feld "d['pruefung'].get('grund')" < "$tmp/gs"); Ereignisse: $(offen)"
pruef $(grep -q '"gewaehlt":false' "$tmp/gs" && grep -q 'DNS-Eintrag für gps.familie.test' "$tmp/gs" && offen | grep -q GPS_UPDATE_AUS && ! innen 'test -e /var/lib/familienwoelkchen-karte/deutschland.pmtiles'; echo $?) "GPS aus mit Grund und Hinweis, keine Karte geladen"
betrieb_pruefen "nach dem Update" ;;
w)
echo "== w: GPS im Betrieb wählen"
aussen 'sudo sh /home/labor/zone-v26.sh lernen tor xmpp gps' >/dev/null
t0=$(date +%s); r=$(auftrag gps-anwahl 900); echo "  gps-anwahl: $r in $(($(date +%s) - t0)) s; Ereignisse: $(offen)"
pruef $(echo "$r" | grep -q succeeded && br gps.status | grep -q '"aktiv":true' && br gps.status | grep -q '"karte":true'; echo $?) "GPS gewählt: gps. eingerichtet, Karte geladen"
karte_da; pruef $? "Kartendatei hat den Prüfwert aus dem Programm"
innen 'stat -c "%U %a %n" /var/lib/familienwoelkchen-karte/deutschland.pmtiles; sudo stat -c "%U:%G %a %n" /var/lib/familienwoelkchen-ortung /var/lib/familienwoelkchen-ortung/ortung.db /run/familienwoelkchen-ortung/api.sock /etc/familienwoelkchen/geheim/gps-geraete.key' > "$tmp/re"; sed 's/^/  /' "$tmp/re"
pruef $(grep -q '^root 644' "$tmp/re" && grep -q '^fw-ortung:fw-ortung 700 ' "$tmp/re" && grep -q '^fw-ortung:fw-ortung 600 .*ortung.db' "$tmp/re" && grep -q '^fw-ortung:fw-ortung 660 .*api.sock' "$tmp/re" && grep -q '^root:root 600 ' "$tmp/re"; echo $?) "Rechte von Karte, Datenbank, Socket und Schlüssel"
web familie.test / | grep -q 'https://gps.familie.test/'; pruef $? "Startseite verlinkt GPS"
innen "printf 'gps\\n\\n' | sudo script -qec 'familienwoelkchen account-reset gps' /dev/null" > "$tmp/ar" 2>&1
pw=$(sed 's/\x1b\[[0-9;]*[A-Za-z]//g' "$tmp/ar" | tr -d '\r' | sed -n 's/.*Passwort: *\([^ │|]*\).*/\1/p' | tail -1)
pruef $([ -n "$pw" ]; echo $?) "erstes Passwort mit account-reset gps"
gpspy einrichten "$pw"
innen "sudo -u fw-dns curl -s -m 5 --unix-socket /run/familienwoelkchen-ortung/api.sock http://x/v1/stand 2>&1; sudo curl -s -m 5 --unix-socket /run/familienwoelkchen-ortung/api.sock http://x/v1/stand | head -c 60" > "$tmp/api"
pruef $([ "$(grep -c '"ok":true' "$tmp/api")" = 1 ]; echo $?) "API nur für root und fw-gps, nicht für andere Konten"
innen 'for u in familienwoelkchen-ortung familienwoelkchen-verwaltung@gps; do printf "%s aktuell %s MiB, Spitze %s MiB\n" $u $(($(systemctl show -p MemoryCurrent --value $u) / 1048576)) $(($(systemctl show -p MemoryPeak --value $u) / 1048576)); done' | sed 's/^/  /'
browser_pruefen
betrieb_pruefen "mit GPS" ;;
n)
echo "== n: Neustart des Servers"
innen 'sudo systemctl reboot' >/dev/null 2>&1; sleep 15; bis 240 'innen true'; ruhig 300
bis 120 'web gps.familie.test /anmelden | grep -q "account-reset gps"'; pruef $? "gps. nach dem Neustart erreichbar"
gpspy bestand ;;
a)
echo "== a: GPS abwählen"
r=$(auftrag gps-abwahl); echo "  gps-abwahl: $r; Ereignisse: $(offen)"
innen 'sudo find /var/lib/familienwoelkchen-ortung /var/lib/familienwoelkchen-karte /var/lib/familienwoelkchen-gps -mindepth 1 | wc -l; systemctl is-active familienwoelkchen-ortung.service familienwoelkchen-verwaltung@gps.service familienwoelkchen-ortung.socket' > "$tmp/ab"; tr '\n' ' ' < "$tmp/ab" | sed 's/^/  /'; echo
pruef $(echo "$r" | grep -q succeeded && [ "$(head -1 "$tmp/ab")" = 0 ] && ! grep -qx active "$tmp/ab"; echo $?) "Daten, Karte und Zugang gelöscht, Dienste aus"
gpspy links-aus
web familie.test / | grep -q 'gps.familie.test'; pruef $([ $? != 0 ]; echo $?) "Startseite ohne GPS"
betrieb_pruefen "nach der Abwahl" ;;
d)
echo "== d: Update v2.5 → v2.6 mit DNS-Eintrag gps."
aussen 'sudo sh /home/labor/zone-v26.sh lernen tor xmpp gps' >/dev/null
freigaben v2.6 "$rel26"; update; rc=$?
pruef $([ $rc = 0 ] && [ "$(version)" = v2.6 ]; echo $?) "Update abgeschlossen"
bis 600 'br gps.status | grep -q "\"karte\":true"'; k=$?; ruhig
br gps.status > "$tmp/gs"; echo "  Ereignisse: $(offen)"
pruef $([ $k = 0 ] && grep -q '"gewaehlt":true' "$tmp/gs" && grep -q '"aktiv":true' "$tmp/gs"; echo $?) "GPS von selbst eingeschaltet, Karte im Hintergrund geladen"
b=$(bestand); d=$(dienste); echo "  Bestand $b, nicht aktiv: ${d:-keine}"
pruef $([ "$b" = "$(cat "$W/bestand")" ] && [ -z "$d" ]; echo $?) "Bestand vollständig, alle Dienste laufen"
pad editor > "$tmp/ed" 2>&1; grep "FEHLER" "$tmp/ed" | sed 's/^/  /'
pruef $(grep -q '^OK' "$tmp/ed" && ! grep -q 'FEHLER\|Error' "$tmp/ed"; echo $?) "Etherpad 3.4.0: $(grep -c '^OK' "$tmp/ed") Editorprüfungen (Anlegen, gemeinsames Schreiben, Nur-Lesen, Grenzen)"
betrieb_pruefen "mit GPS aus dem Update" ;;
i)
echo "== i: frische Installation mit GPS"
aussen 'sudo sh /home/labor/zone-v26.sh lernen gps' >/dev/null
"$root/docs/v1.7/labor/labor-profil-v17.sh" "$n" "$W/testlabor.json" >/dev/null
python3 -c "import json; p=json.load(open('$W/testlabor.json')); p['freigabe_quelle']='http://198.51.100.2:8080/'; json.dump(p,open('$W/testlabor.json','w'))"
python3 -c "import json,sys; print(json.load(open('$W/testlabor.json'))['zertifikat_ca_pem'])" > "$tmp/pebble.pem"
"$V" scp "$n" "$tmp/pebble.pem" vm:/home/labor/pebble.pem; "$V" scp "$n" "$tmp/pebble.pem" vm:/tmp/pebble-root.pem
"$V" scp "$n" "$here/gps-pruefen.py" vm:/home/labor/gps-pruefen.py; "$V" scp "$n" "$root/docs/s2/labor/verwaltung-pruefen.py" vm:/home/labor/verwaltung-pruefen.py
t0=$(date +%s); FW_LABOR_PROFIL="$W/testlabor.json" "$root/docs/s3/labor/installieren.sh" "$z" "$rel26" 1 -- --domain familie.test --ipv6 nein --komponenten lernspiele,gps > "$tmp/in" 2>&1; tail -1 "$tmp/in" | sed 's/^/  /'; echo "  Dauer: $(($(date +%s) - t0)) s"
innen 'cat /home/labor/install-1.log' > "$tmp/il"; grep -a 'GPS' "$tmp/il" | sed 's/\x1b\[[0-9;]*[A-Za-z]//g' | grep -av '░' | sort -u | tail -5 | sed 's/^/  | /'
pruef $(grep -q 'Exitcode 0' "$tmp/in"; echo $?) "Installation abgeschlossen"
pw=$(innen 'sudo cat /root/zugangsdaten-1.json' | python3 -c "
import json,sys
for z in sys.stdin:
    e=json.loads(z)
    if e['adresse'].startswith('https://gps.'): print(e['passwort'])")
pruef $([ -n "$pw" ]; echo $?) "Startpasswort für gps bei den übrigen"
bis 600 'br gps.status | grep -q "\"karte\":true"'; pruef $? "Karte nach der Installation im Hintergrund geladen"
# chrony ersetzt systemd-timesyncd; dessen alter Fehlstand bleibt sonst stehen.
innen 'sudo systemctl reset-failed systemd-timesyncd.service 2>/dev/null; true'
ruhig; gpspy einrichten "$pw"; browser_pruefen
betrieb_pruefen "frische Installation" ;;
*) echo "unbekannter Teil $t" >&2; exit 2 ;;
esac; done
echo
echo "Abnahme v2.6 (Teile $teile): $anzahl Prüfungen, $fails Fehler"
[ $fails = 0 ]
