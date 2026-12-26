#!/bin/sh
# v2.7-Abnahme auf lokalen Labor-VMs mit Testbuilds (kein Produktcode, nichts
# wird veröffentlicht). Voraussetzung und Aufbau: docs/v2.7/labor/README.md.
# Aufruf: abnahme.sh FREIGABE_V2.6 FREIGABE_V2.7 [TEILE]
#   i  (leere VM) Frische Installation mit allen acht Komponenten, während der
#      Jobdienst alle zwei Sekunden angestoßen wird; Schlussmeldung, Zugänge
#   g  (leere VM) Gegenprobe: dieselbe Installation mit v2.6 muss scheitern
#   s  Installer, Aufträge und Wiederherstellung schließen sich aus; Prüfstand
#      eines Archivs, Anzeige wartender Aufträge
#   u  (Kopie der VM aus der v2.6-Abnahme) Update v2.6 → v2.7
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$here/../../..
V=$root/docs/s1/labor/vm.sh
L=${FW_LABOR:-$HOME/.cache/fw-labor}
rel26=$1; rel27=$2; teile=${3:-i}
n=${FW_LABOR_NETZ:-s1-netz}; z=${FW_LABOR_ZIEL:-v27-neu}
W=$L/v27/$z; mkdir -p "$W"; chmod 700 "$W"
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
	# Die Karte liegt wie bei GitHub neben der Freigabe v2.6, auch für v2.7.
	aussen "mkdir -p /home/labor/freigaben/v2.6"
	aussen "ln /home/labor/karte-deutschland.pmtiles /home/labor/freigaben/v2.6/"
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
karte_da() { innen 'cd /var/lib/familienwoelkchen-karte && sha256sum deutschland.pmtiles' | cut -d' ' -f1 | grep -qx "$(python3 -c "import json; print(json.load(open('$root/internal/gps/karte.json'))['sha256'])")"; }

ca() { # Laborprofil und Labor-CA auf beide VMs
	aussen 'test -s /home/labor/karte-deutschland.pmtiles' || "$V" scp "$n" "$HOME/.cache/fw-karte/karte-deutschland.pmtiles" vm:/home/labor/karte-deutschland.pmtiles
	"$V" scp "$n" "$root/docs/v2.6/labor/zone-v26.sh" vm:/home/labor/zone-v26.sh
	aussen "sudo sh /home/labor/zone-v26.sh $*" >/dev/null
	"$root/docs/v1.7/labor/labor-profil-v17.sh" "$n" "$W/testlabor.json" >/dev/null
	python3 -c "import json; p=json.load(open('$W/testlabor.json')); p['freigabe_quelle']='http://198.51.100.2:8080/'; json.dump(p,open('$W/testlabor.json','w')); open('$tmp/pebble.pem','w').write(p['zertifikat_ca_pem'])"
	"$V" scp "$n" "$tmp/pebble.pem" vm:/home/labor/pebble.pem; "$V" scp "$z" "$tmp/pebble.pem" vm:/home/labor/pebble.pem
}
# Schärfer als der minütliche Zeitgeber: Der Jobdienst startet alle zwei Sekunden.
# Gezählt wird hier, weil FamilienWölkchen das Journal abschaltet.
druck_an() { innen "sudo systemd-run --unit=fw-druck --collect sh -c 'while :; do systemctl start familienwoelkchen-jobs.service && echo >> /run/fw-druck.zahl; sleep 2; done' >/dev/null 2>&1"; }
druck_aus() { innen 'sudo systemctl stop fw-druck 2>/dev/null; true'; }
installation() {
	druck_an; t0=$(date +%s)
	FW_LABOR_PROFIL="$W/testlabor.json" "$root/docs/s3/labor/installieren.sh" "$z" "$1" 1 -- --domain familie.test --ipv6 nein --nextcloud-gb 5 --komponenten nextcloud,etherpad,lernspiele,dnsfilter,tor,torfreigaben,xmpp,gps > "$tmp/in" 2>&1
	echo "  $(tail -1 "$tmp/in"), Dauer: $(($(date +%s) - t0)) s"
	innen 'cat /home/labor/install-1.log' | sed 's/\x1b\[[0-9;]*[A-Za-z]//g' | tr '\r' '\n' > "$tmp/il"
	echo "  Starts des Jobdienstes währenddessen: $(innen 'sudo cat /run/fw-druck.zahl | wc -l')"
}

for t in $(echo "$teile" | sed 's/./& /g'); do case $t in
g)
echo "== g: Gegenprobe, frische Installation von v2.6 unter Druck"
ca lernen tor xmpp gps
installation "$rel26"; druck_aus
grep -a -A3 'Ursache:' "$tmp/il" | sed 's/^/  | /'
pruef $(! grep -q 'Exitcode 0' "$tmp/in" && grep -aq 'Nextcloud-Archiv nicht entpackbar\|Schritt „Nextcloud“' "$tmp/il"; echo $?) "v2.6 scheitert beim Entpacken von Nextcloud (Befund H01 nachgestellt)" ;;
i)
echo "== i: frische Installation mit allen Komponenten unter Druck"
ca lernen tor xmpp gps
aussen "mkdir -p /home/labor/freigaben/v2.6 && ln -f /home/labor/karte-deutschland.pmtiles /home/labor/freigaben/v2.6/ && printf '{\"tags\":[]}' > /home/labor/freigaben/freigaben.json; sudo systemctl stop fw-freigaben 2>/dev/null; sudo systemctl reset-failed fw-freigaben 2>/dev/null; sudo systemd-run --unit=fw-freigaben --collect -p User=labor python3 -m http.server 8080 --bind 198.51.100.2 --directory /home/labor/freigaben >/dev/null 2>&1"
installation "$rel27"; druck_aus
grep -a -A4 'Ursache:' "$tmp/il" | sed 's/^/  | /'
pruef $(grep -q 'Exitcode 0' "$tmp/in"; echo $?) "Installation abgeschlossen, obwohl der Jobdienst dauernd angestoßen wurde"
grep -a 'Firewall: eingehend' "$tmp/il" | sort -u | sed 's/^/  | /'
soll=$(innen 'sudo nft list set inet familienwoelkchen komponenten_tcp' | tr -d '\n' | grep -o '{ [0-9, ]* }' | tail -1 | tr -d '{} ')
ist=$(grep -a 'Firewall: eingehend' "$tmp/il" | head -1 | grep -o '[0-9, ]* (XMPP)' | tr -d ' (XMP),' ); echo "  nftables: $soll"
pruef $([ -n "$soll" ] && [ "$(echo "$soll" | tr -d ,)" = "$ist" ]; echo $?) "Schlussmeldung nennt genau die geöffneten XMPP-Ports"
zg=$(innen 'sudo cat /root/zugangsdaten-1.json' | python3 -c "import json,sys; print(' '.join(sorted(json.loads(z)['adresse'].split('/')[2].split('.')[0] for z in sys.stdin)))"); echo "  Startpasswörter: $zg"
pruef $([ "$zg" = "admin cloud gps mail tor vpn" ]; echo $?) "sechs Startpasswörter wie im README"
sleep 200; f=$(innen 'systemctl --failed --plain --no-legend' | awk '{print $1}' | tr '\n' ' '); echo "  fehlgeschlagene Units nach über drei Minuten: ${f:-keine}"
pruef $([ -z "$f" ]; echo $?) "keine Altlast von systemd-timesyncd"
bis 600 'br gps.status | grep -q "\"karte\":true"'; pruef $? "Karte nach der Installation im Hintergrund geladen"
ruhig; betrieb_pruefen "frische Vollinstallation" ;;
s)
echo "== s: Sperren, wartende Aufträge, Prüfstand"
ruhig
# Installer hält die Sperre: Der Jobdienst endet sofort, der Auftrag wartet sichtbar.
innen "sudo systemd-run --unit=fw-halt --collect flock /run/familienwoelkchen-jobs.lock sleep 25 >/dev/null 2>&1"; sleep 1
innen "sudo systemd-run --unit=fw-halt2 --collect flock /run/lock/familienwoelkchen-install.lock sleep 25 >/dev/null 2>&1"
t0=$(date +%s); innen 'sudo familienwoelkchen selbsttest </dev/null' > "$tmp/sw" 2>&1; echo "  Dauer: $(($(date +%s) - t0)) s"; grep -a 'wartet' "$tmp/sw" | head -2 | sed 's/^/  | /'
pruef $(grep -aq 'wartet, bis die laufende Installation fertig ist' "$tmp/sw" && grep -aq 'in Ordnung,' "$tmp/sw"; echo $?) "Selbsttest nennt den Grund des Wartens und läuft danach von selbst"
ruhig
# Auftrag läuft: Ein Installer von Hand wartet und nennt ihn.
id=$(br job.starten '{"art":"selbsttest"}' | feld "d['id']"); bis 60 "br job.status '{\"id\":$id}' | grep -q '\"zustand\":\"running\"'"
innen 'sudo familienwoelkchen install --nicht-interaktiv </dev/null' > "$tmp/iw" 2>&1; rc=$?; grep -a 'läuft gerade' "$tmp/iw" | sed 's/^/  | /'; echo "  Exitcode $rc"
pruef $([ $rc = 0 ] && grep -aq 'Auftrag (Selbsttest)' "$tmp/iw"; echo $?) "Installer wartet auf den laufenden Auftrag und wird fertig"
ruhig
# Archiv: erstellen, prüfen, Prüfstand; Wiederherstellung nie neben einem Installer.
innen "printf 'sicherung\nnotiert\n' | sudo script -qec 'familienwoelkchen sicherungsschluessel neu' /dev/null" > "$tmp/sn" 2>&1
key=$(grep -ao 'AGE-SECRET-KEY-1[A-Z0-9]*' "$tmp/sn" | head -1)
z1=$(auftrag sicherung-klein); echo "  Kleine Sicherung: $z1"
a=$(innen "sudo sh -c 'ls -t /var/lib/familienwoelkchen-sicherungen/*.age | head -1'")
innen "sudo sh -c '(echo $key; cat $a) | familienwoelkchen restore --archiv - --pruefen'" > "$tmp/rp" 2>&1; rc=$?; tail -1 "$tmp/rp" | cut -c1-120 | sed 's/^/  | /'
g=$(br status.sicherung | feld "d['geprueft']"); echo "  Prüfstand: $g"
pruef $([ $rc = 0 ] && echo "$g" | grep -q 'kleine Sicherung'; echo $?) "Archiv geprüft, Prüfstand gespeichert"
innen "sudo systemd-run --unit=fw-halt3 --collect flock /run/lock/familienwoelkchen-install.lock sleep 20 >/dev/null 2>&1"; sleep 1
innen "sudo sh -c '(echo $key; cat $a) | familienwoelkchen restore --archiv - --ja'" > "$tmp/rj" 2>&1; rc=$?; tail -1 "$tmp/rj" | cut -c1-140 | sed 's/^/  | /'
pruef $([ $rc != 0 ] && grep -aq 'Gerade läuft eine Installation' "$tmp/rj"; echo $?) "Wiederherstellung beginnt nicht neben einem Installer"
sleep 20; innen "sudo sh -c '(echo $key; cat $a) | familienwoelkchen restore --archiv - --ja'" > "$tmp/rj" 2>&1; rc=$?
pruef $([ $rc = 0 ] && grep -aq '^Wiederhergestellt' "$tmp/rj"; echo $?) "Wiederherstellung danach vollständig"
ruhig; betrieb_pruefen "nach Sperren und Wiederherstellung" ;;
u)
echo "== u: Update v2.6 → v2.7"
ca lernen tor xmpp
innen 'sudo sh -c "cat > /etc/familienwoelkchen/testlabor.json"' < "$W/testlabor.json"
innen 'sudo sh -c "systemctl stop caddy; rm -rf /var/lib/caddy/.local/share/caddy/certificates /var/lib/caddy/.local/share/caddy/acme; systemctl start caddy; systemctl reset-failed"'
bis 180 'web familie.test / | grep -q Willkommen'; bis 180 'web cloud.familie.test /login | grep -qi nextcloud'
innen 'sudo systemctl restart familienwoelkchen-xmpp-zertifikate.service 2>/dev/null; true'; ruhig
bestand > "$W/bestand"; dienste_laufend > "$W/dienste"; echo "  vorher: $(version), Bestand $(cat "$W/bestand"), $(wc -l < "$W/dienste") Dienste"
freigaben v2.7 "$rel27"; t0=$(date +%s); update; rc=$?; echo "  Dauer: $(($(date +%s) - t0)) s"
pruef $([ $rc = 0 ] && [ "$(version)" = v2.7 ]; echo $?) "Update ohne SSH-Bestätigung (der neue Installer läuft unter dem alten Jobdienst)"
ruhig; b=$(bestand); d=$(dienste); echo "  Bestand $b, nicht aktiv: ${d:-keine}"
pruef $([ "$b" = "$(cat "$W/bestand")" ] && [ -z "$d" ]; echo $?) "Bestand vollständig, alle Dienste laufen"
# Der neue Jobdienst startet seinen Installer selbst und hält dabei die Sperre.
z1=$(auftrag etherpad-abwahl); ruhig; z2=$(auftrag etherpad-anwahl 900); echo "  Etherpad ab- und wieder gewählt: $z1/$z2"
pruef $([ "$z1" = "succeeded " ] && [ "$z2" = "succeeded " ]; echo $?) "Auftrag mit eigenem Installer blockiert sich nicht selbst"
ruhig; betrieb_pruefen "nach dem Update" ;;
*) echo "unbekannter Teil $t" >&2; exit 2 ;;
esac; done
echo
echo "Abnahme v2.7 (Teile $teile): $anzahl Prüfungen, $fails Fehler"
[ $fails = 0 ]
