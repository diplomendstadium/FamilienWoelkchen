#!/bin/sh
# v2.5-Abnahme auf lokalen Labor-VMs mit Testbuilds (kein Produktcode, nichts
# wird veröffentlicht). Voraussetzung und Aufbau: docs/v2.5/labor/README.md.
# Aufruf: abnahme.sh FREIGABE_V2.5 FREIGABE_V2.6 [TEILE]
#   Ausgangsstand ist eine Kopie der VM aus der v2.4-Abnahme (v2.4 mit Bestand).
#   v  Laborprofil und Zertifikate an die neu gestartete Infrastruktur-VM anpassen
#   u  Update v2.4 → v2.5 ohne Bestätigung, Bestand und Dienste unverändert
#   m  Erscheinungsbild Matrix auf allen Seiten und in Nextcloud, zurück zu Neon
#   n  Update v2.5 → v2.6 (künstliche Firewalländerung): Aufforderung im Terminal
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$here/../../..
V=$root/docs/s1/labor/vm.sh
L=${FW_LABOR:-$HOME/.cache/fw-labor}
rel25=$1; rel26=$2; teile=${3:-vumn}
n=s1-netz; z=${FW_LABOR_ZIEL:-v25-ziel}
W=$L/v25/$z; mkdir -p "$W"; chmod 700 "$W"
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
occ() { innen "sudo sh /home/labor/occ $*"; }
ruhig() { bis ${1:-900} 'innen true && ! innen "pgrep -f \"[f]amilienwoelkchen jobs-ausfuehren\"" | grep -q . && innen "systemctl is-system-running --wait" | grep -q running'; }
bestand() { bis 120 'br etherpad.status | feld "d[\"uebersicht\"][\"pads\"]" | grep -q "^[0-9]"'; printf '%s/%s/%s/%s' "$(ms uebersicht | feld "len(d['postfaecher'])" 2>/dev/null)" "$(br etherpad.status | feld "d['uebersicht']['pads']" 2>/dev/null)" "$(innen 'sudo test -s /srv/nextcloud/daten/labornc/files/marke.txt && echo nc')" "$(br impressum.lesen 2>/dev/null | grep -c 'Labor-Impressum')"; }
dienste_laufend() { innen "systemctl list-units --type=service --state=running --plain --no-legend" | awk '{print $1}' | grep -E '^(familienwoelkchen-|caddy|dovecot|postfix|mariadb|prosody|unbound|tor|redis|valkey)' | grep -Ev 'jobs|cron|abbruch' | sort; }
dienste() { dienste_laufend > "$tmp/dl"; comm -23 "$W/dienste" "$tmp/dl" | tr '\n' ' '; }
freigaben() {
	aussen "rm -rf /home/labor/freigaben && mkdir -p /home/labor/freigaben/$1"
	"$V" scp "$n" "$2/." "vm:/home/labor/freigaben/$1/"
	aussen "printf '{\"tags\":[\"$1\"]}' > /home/labor/freigaben/freigaben.json"
	aussen "sudo systemctl stop fw-freigaben 2>/dev/null; sudo systemctl reset-failed fw-freigaben 2>/dev/null; sudo systemd-run --unit=fw-freigaben --collect -p User=labor python3 -m http.server 8080 --bind 198.51.100.2 --directory /home/labor/freigaben >/dev/null"
	innen "sudo python3 -I /home/labor/profil-setzen.py freigabe_quelle '\"http://198.51.100.2:8080/\"'"
	ruhig
}
betrieb_pruefen() {
	innen 'sudo familienwoelkchen selbsttest' > "$tmp/st" 2>&1
	grep -a -E '^\[Problem\]' "$tmp/st" | sed 's/^/  /' | head -12
	pruef $(grep -aq 'in Ordnung' "$tmp/st" && ! grep -a '^\[Problem\]' "$tmp/st" | grep -v -q 'Mail-DNS'; echo $?) "$1: Selbsttest ohne Problem (außer Mail-DNS der Laborzone)"
	innen 'sudo familienwoelkchen integritaet' > "$tmp/i" 2>&1; rc=$?; grep -v '^{' "$tmp/i" | sed 's/^/  /' | head -8
	pruef $([ $rc = 0 ] && grep -q 'Keine Auffälligkeiten' "$tmp/i"; echo $?) "$1: Integritätsprüfung ohne Befund"
	innen "sudo dmesg | grep -a 'apparmor=\"DENIED\"' | grep -a 'profile=\"familienwoelkchen-'" > "$tmp/vv"; sed 's/^/  /' "$tmp/vv" | head -8
	pruef $([ ! -s "$tmp/vv" ]; echo $?) "$1: AppArmor hat nichts verweigert"
}
# Terminalausgabe ohne Steuerzeichen und Fortschrittsbalken.
klartext() { sed 's/\x1b\[[0-9;]*[A-Za-z]//g' "$tmp/u" | tr '\r' '\n' | grep -av '^[[:space:]]*$'; }
bild_setzen() {
	id=$(br erscheinungsbild.setzen "{\"bild\":\"$1\"}" | feld "d.get('id') or d.get('job') or 0" 2>/dev/null)
	sleep 2; ruhig 300; br erscheinungsbild.lesen | grep -q "\"$1\""
}

for t in $(echo "$teile" | sed 's/./& /g'); do case $t in
v)
echo "== v: Vorbereitung"
aussen 'sudo sh /home/labor/zone-v20.sh lernen tor xmpp' >/dev/null
"$root/docs/v1.7/labor/labor-profil-v17.sh" "$n" "$W/testlabor.json" >/dev/null
python3 -c "import json,sys; print(json.load(open('$W/testlabor.json'))['zertifikat_ca_pem'])" > "$tmp/pebble.pem"
"$V" scp "$n" "$tmp/pebble.pem" vm:/home/labor/pebble.pem; "$V" scp "$n" "$tmp/pebble.pem" vm:/tmp/pebble-root.pem
"$V" scp "$z" "$tmp/pebble.pem" vm:/home/labor/pebble.pem; "$V" scp "$z" "$W/testlabor.json" vm:/home/labor/testlabor.json
innen 'sudo sh -c "cat /home/labor/testlabor.json > /etc/familienwoelkchen/testlabor.json"'
# Die Labor-CA hat seit dem Neustart eine neue Wurzel: Zertifikate neu ausstellen.
innen 'sudo sh -c "systemctl stop caddy; d=\$(find /var/lib/caddy -type d -name certificates | head -1); rm -rf \"\$d\"; systemctl start caddy"'
bis 180 'web familie.test / | grep -q Willkommen'; r1=$?; bis 180 'web cloud.familie.test /login | grep -qi nextcloud'; r2=$?
innen 'sudo systemctl restart familienwoelkchen-xmpp-zertifikate.service 2>/dev/null; true'; ruhig
bestand > "$W/bestand"; dienste_laufend > "$W/dienste"
echo "  Version $(version), Bestand $(cat "$W/bestand"), Dienste: $(wc -l < "$W/dienste")"
pruef $([ $r1 = 0 ] && [ $r2 = 0 ] && [ "$(version)" = v2.4 ]; echo $?) "v2.4 mit Bestand läuft, Zertifikate gültig" ;;
u)
echo "== u: Update v2.4 → v2.5"
freigaben v2.5 "$rel25"
timeout 1500 "$V" ssh "$z" "sudo script -qefc 'familienwoelkchen update' /dev/null" > "$tmp/u" 2>&1; rc=$?
klartext | grep -aE 'abgeschlossen|FamilienWölkchen:|einmal neu|zurückgestellt|Debian' | grep -av '░' | sort -u | sed 's/^/  /' | head -8
pruef $([ $rc = 0 ] && [ "$(version)" = v2.5 ] && ! klartext | grep -aq 'netz-bestaetigen'; echo $?) "Update v2.4 → v2.5 ohne SSH-Bestätigung"
ruhig; b=$(bestand); d=$(dienste); echo "  Bestand $b, nicht aktiv: ${d:-keine}"
pruef $([ "$b" = "$(cat "$W/bestand")" ] && [ -z "$d" ]; echo $?) "Bestand vollständig, alle Dienste laufen"
pruef $(br erscheinungsbild.lesen | grep -q '"neon"' && web familie.test /stil.css | grep -q 'Neon-Werkstatt' && ! web familie.test /stil.css | grep -q fw-regen; echo $?) "nach dem Update weiter Neon-Werkstatt"
betrieb_pruefen "nach dem Update" ;;
m)
echo "== m: Erscheinungsbild Matrix"
bild_setzen matrix; pruef $? "Matrix gewählt, Auftrag beendet"
for s in familie.test/ admin.familie.test/anmelden mail.familie.test/anmelden vpn.familie.test/anmelden pad.familie.test/ lernen.familie.test/ xmpp.familie.test/ tor.familie.test/; do
	h=${s%%/*}; p=/${s#*/}; css=/stil.css; [ "$h" = pad.familie.test ] && css=/fw-start/stil.css
	k=$(web "$h" "$p" '-o /dev/null -D -' | tr -d '\r' | grep -i '^content-security-policy:')
	pruef $(echo "$k" | grep -Eq "img-src [^;]*data:" && [ "$(web "$h" "$css" | grep -c 'animation: fw-regen-')" = 3 ]; echo $?) "$h: Stylesheet Matrix, Richtlinie erlaubt eingebettete Bilder"
done
f=$(occ config:app:get theming primary_color | tail -1); e=$(occ config:system:get enforce_theme | tail -1); echo "  Nextcloud: Farbe $f, Thema $e"
pruef $([ "$f" = '#2bff6e' ] && [ "$e" = dark ] && web cloud.familie.test /apps/theming/image/background -L | grep -q '<svg'; echo $?) "Nextcloud: Akzent, dunkles Thema und Hintergrundbild"
# Bewegung in einem echten Browser über HTTPS, also mit der echten Richtlinie.
for i in 4000 7000; do
	aussen "chromium --headless=new --no-sandbox --ignore-certificate-errors --host-resolver-rules='MAP *.familie.test 198.51.100.10, MAP familie.test 198.51.100.10' --hide-scrollbars --window-size=1280,900 --virtual-time-budget=$i --screenshot=/home/labor/m$i.png https://familie.test/ >/dev/null 2>&1"
	"$V" scp "$n" "vm:/home/labor/m$i.png" "$W/m$i.png"
done
r=$(python3 -c "
from PIL import Image, ImageChops
a,b=[Image.open('$W/m%d.png'%i).convert('RGB').crop((0,90,260,900)) for i in (4000,7000)]
g=sum(1 for p in a.getdata() if p[1]>90 and p[1]>p[0]+25); d=sum(1 for p in ImageChops.difference(a,b).convert('L').getdata() if p>15); print(g,d)")
echo "  linker Rand: grüne Pixel und nach 3 s geänderte Pixel: $r"
pruef $([ "${r% *}" -gt 1000 ] && [ "${r#* }" -gt 1000 ]; echo $?) "Zeichenregen im Browser sichtbar und bewegt"
bild_setzen neon; pruef $([ $? = 0 ] && ! web familie.test /stil.css | grep -q fw-regen && [ -z "$(occ config:system:get enforce_theme 2>/dev/null | grep dark)" ]; echo $?) "zurück zur Neon-Werkstatt, Nextcloud wieder frei wählbar"
betrieb_pruefen "nach dem Wechsel" ;;
n)
echo "== n: Update v2.5 → v2.6 mit Firewalländerung"
freigaben v2.6 "$rel26"
timeout 1500 "$V" ssh "$z" "sudo script -qefc 'familienwoelkchen update --netz-bestaetigen' /dev/null" > "$tmp/u" 2>&1 & up=$!
# Bestätigt wird wie von einem Menschen: erst wenn die Aufforderung im Terminal steht.
gesehen=1; bis 1200 "klartext | grep -aq 'JETZT BESTÄTIGEN ═' || ! kill -0 $up"; klartext | grep -aq 'JETZT BESTÄTIGEN ═' && gesehen=0
vorher=$(klartext | grep -ac 'Bestätigung angekommen')
pruef $([ $gesehen = 0 ] && [ "$vorher" = 0 ]; echo $?) "Aufforderung erscheint im Terminal des Updates"
klartext | sed -n '/Dieses Update darf/,/keine Bestätigung nötig/p;/JETZT BESTÄTIGEN ═/,/^═*$/p' | grep -av '░\|█' | sed 's/^/  | /' | head -30
sleep 4; innen 'sudo familienwoelkchen install --ssh-bestaetigen' | sed 's/^/  zweites Fenster: /'
wait $up; rc=$?
klartext | grep -aE 'Bestätigung angekommen|FamilienWölkchen:' | sort -u | sed 's/^/  | /'; echo "  Countdown: $(klartext | grep -ao 'JETZT BESTÄTIGEN, noch [0-9:]*' | sort -u | tail -1)"
pruef $([ $rc = 0 ] && [ "$(klartext | grep -ac 'JETZT BESTÄTIGEN ═')" = 1 ] && klartext | grep -aq 'Bestätigung angekommen' && klartext | grep -aq 'JETZT BESTÄTIGEN, noch'; echo $?) "eine Aufforderung mit Countdown, Rückmeldung nach der Bestätigung, Update beendet"
pruef $([ "$(version)" = v2.6 ] && innen 'sudo nft list table inet familienwoelkchen' | grep -q labor_probe; echo $?) "v2.6 mit geänderter Firewall aktiv"
ruhig; b=$(bestand); d=$(dienste); echo "  Bestand $b, nicht aktiv: ${d:-keine}"
pruef $([ "$b" = "$(cat "$W/bestand")" ] && [ -z "$d" ]; echo $?) "Bestand vollständig, alle Dienste laufen" ;;
*) echo "unbekannter Teil $t" >&2; exit 2 ;;
esac; done
echo
echo "Abnahme v2.5 (Teile $teile): $anzahl Prüfungen, $fails Fehler"
[ $fails = 0 ]
