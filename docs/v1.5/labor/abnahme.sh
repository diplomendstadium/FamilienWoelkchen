#!/bin/sh
# v1.5-Abnahme auf lokalen Labor-VMs mit Testbuilds (kein Produktcode, nichts
# wird veröffentlicht). Voraussetzung und Aufbau: docs/v1.5/labor/README.md.
# Aufruf: abnahme.sh FREIGABE_V1.5 FREIGABE_V1.6 FREIGABE_V1.4
#   v1.6 ist ein reiner Labor-Testbuild desselben Codes; er dient als höhere
#   Freigabe für das Update aus dem Adminbereich.
# TEILE="1 2" wählt Teile:
#   1  frische Installation v1.5 ohne Etherpad und ohne IPv6: Erscheinungsbilder,
#      Etherpad wieder wählen, Nextcloud-Speicher vergrößern, Ruhezeiten der
#      Ausfallmeldung, IPv6 ein- und ausschalten, Update v1.5 → v1.6 über den
#      Job des Adminbereichs
#   2  v1.4 → v1.5 im Terminal
# Uhrzeiten werden nicht abgewartet (SPEC.md 22.4); nur das Ende der Ruhezeit
# nach einem Auftrag (zehn Minuten) wird für die Gegenprobe echt abgewartet.
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$here/../../..
V=$root/docs/s1/labor/vm.sh
S3=$root/docs/s3/labor
L6=$root/docs/s6/labor
L14=$root/docs/v1.4/labor
L=${FW_LABOR:-$HOME/.cache/fw-labor}
rel15=$1; rel16=$2; rel14=$3; z=v15-ziel; n=s1-netz
TEILE=${TEILE:-1 2}
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
fails=0
pruef() { if [ "$1" = 0 ]; then echo "OK      $2"; else echo "FEHLER  $2"; fails=$((fails+1)); fi; }
innen() { "$V" ssh "$z" "$@"; }
aussen() { "$V" ssh "$n" "$@"; }
br() { innen "sudo familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"$1\",\"args\":${2:-{\}}}'"; }
feld() { python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print($1)"; }
version() { innen 'sudo familienwoelkchen status' | sed -n 's/^Installierte Freigabe: \(v[0-9.]*\).*/\1/p'; }
bis() { ende=$(($(date +%s) + $1)); while :; do eval "$2" >/dev/null 2>&1 && return 0; [ "$(date +%s)" -lt $ende ] || return 1; sleep 5; done; }
web() { h=$1; p=$2; shift 2; aussen "curl -s -m 30 --cacert /home/labor/pebble.pem --resolve $h:443:198.51.100.10 $* 'https://$h$p'"; }
web6() { h=$1; p=$2; shift 2; aussen "curl -6 -s -m 20 --cacert /home/labor/pebble.pem --resolve '$h:443:[2001:db8:100::10]' $* 'https://$h$p'"; }
occ() { innen "sudo sh /home/labor/occ $*"; }
zone() { aussen "sudo sh /home/labor/zone-v15.sh $*" >/dev/null; sleep 35; }

# job_warten ART [SEKUNDEN]: wartet auf das Ende des neuesten Auftrags der Art
# und gibt „zustand fehlercode“ aus; das Ergebnis liegt in $tmp/job.
job_warten() {
	bis "${2:-900}" "br jobs.liste | python3 -c \"import json,sys; l=sorted((j for j in json.load(sys.stdin)['daten'] if j['art']=='$1'), key=lambda j: j['id']); sys.exit(0 if l and l[-1]['zustand'] in ('succeeded','failed','cancelled','rolled_back') else 1)\""
	# jobs.liste trägt keine Ergebnisse; die liefert job.status je Auftrag.
	jid=$(br jobs.liste | python3 -c "import json,sys; l=[j['id'] for j in json.load(sys.stdin)['daten'] if j['art']=='$1']; print(max(l) if l else 0)")
	[ "$jid" != 0 ] || { : > "$tmp/job"; echo "keiner -"; return; }
	br job.status "{\"id\":$jid}" | python3 -c "
import json, sys
j = json.load(sys.stdin).get('daten') or {}
open('$tmp/job', 'w').write(j.get('ergebnis', ''))
print(j.get('zustand', 'keiner'), j.get('fehlercode', '') or '-')"
}
# ausfall_seit ZEIT: Parameter aller DIENST_AUSGEFALLEN, die seit ZEIT auftraten.
ausfall_seit() { br ereignisse.liste | python3 -c "import json,sys; print(' '.join(sorted(r.get('param','') for r in json.load(sys.stdin)['daten'] if r['code']=='DIENST_AUSGEFALLEN' and r['letztes']>=$1)))"; }
ereignis_da() { br ereignisse.liste | python3 -c "import json,sys; sys.exit(0 if any(r['code']=='$1' for r in json.load(sys.stdin)['daten']) else 1)"; }
jetzt() { innen 'date +%s'; }

"$root/docs/s1/labor/labor-profil.sh" "$n" "$L/s2/testlabor.json" >/dev/null
python3 -c "import json; print(json.load(open('$L/s2/testlabor.json'))['zertifikat_ca_pem'])" > "$tmp/pebble.pem"
"$V" scp "$n" "$tmp/pebble.pem" vm:/home/labor/pebble.pem
"$V" scp "$n" "$here/zone-v15.sh" vm:/home/labor/zone-v15.sh
aussen 'command -v dig >/dev/null || sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -q bind9-dnsutils curl >/dev/null 2>&1'
# Labornetz mit IPv6 (Dokumentationspräfix, im Laborprofil als öffentlich geführt).
aussen 'sudo ip -6 addr replace 2001:db8:100::2/64 dev ens4 nodad'
aussen 'sudo sh /home/labor/zone-v15.sh' >/dev/null
prof=$L/s2/testlabor.json

installiere() {
	"$V" rm "$z" 2>/dev/null; "$V" start "$z" 4096 2251 40 198.51.100.10 | tail -1
	rel=$1; nr=$2; shift 2
	FW_LABOR_PROFIL=$prof "$S3/installieren.sh" "$z" "$rel" "$nr" -- --domain familie.test --ipv6 nein "$@" | tail -1
	sed 's|^pfad = {|pfad = {"mail": "/run/familienwoelkchen-maild/mail.sock", |' "$L6/sock.py" > "$tmp/sock.py"
	"$V" scp "$z" "$tmp/sock.py" vm:/home/labor/sock.py
	"$V" scp "$z" "$S3/profil-setzen.py" vm:/home/labor/profil-setzen.py
	printf '#!/bin/sh\ncd / && exec sudo -u fw-nextcloud env NEXTCLOUD_CONFIG_DIR=/var/lib/familienwoelkchen-nextcloud/config /usr/bin/php8.4 -d sys_temp_dir=/srv/nextcloud/tmp -d apc.enable_cli=1 /opt/familienwoelkchen-nextcloud/aktuell/occ --no-interaction --no-ansi "$@"\n' > "$tmp/occ"
	"$V" scp "$z" "$tmp/occ" vm:/home/labor/occ
}

anbieten() {
	aussen 'rm -rf /home/labor/freigaben && mkdir -p /home/labor/freigaben'
	tags=""
	for a in "$@"; do
		t=${a%%=*}; d=${a#*=}; tags="$tags\"$t\","
		aussen "mkdir -p /home/labor/freigaben/$t"
		for f in "$d"/*; do case $(basename "$f") in allowed_signers.*) continue ;; esac; "$V" scp "$n" "$f" "vm:/home/labor/freigaben/$t/"; done
	done
	aussen "printf '{\"tags\":[%s]}' '${tags%,}' > /home/labor/freigaben/freigaben.json; sudo systemctl stop fw-freigaben 2>/dev/null; sudo systemctl reset-failed fw-freigaben 2>/dev/null; sudo systemd-run --unit=fw-freigaben --collect -p User=labor python3 -m http.server 8080 --bind 198.51.100.2 --directory /home/labor/freigaben >/dev/null"
	innen "sudo python3 -I /home/labor/profil-setzen.py freigabe_quelle '\"http://198.51.100.2:8080/\"'"
	sleep 3
}

apparmor_pruefen() {
	innen "sudo grep '^familienwoelkchen-' /sys/kernel/security/apparmor/profiles" > "$tmp/aa"
	pruef $([ "$(grep -v '//' "$tmp/aa" | grep -c ' (enforce)$')" = 8 ]; echo $?) "$1: acht Dienstprofile erzwingend geladen"
	innen 'sudo familienwoelkchen selbsttest' > "$tmp/st" 2>&1
	grep -a -E '^\[(Problem|Warnung)\]' "$tmp/st" | sed 's/^/  /' | head -12
	# Mail-DNS: Die Laborzone trägt keine Maileinträge (Mail prüft die Abnahme auf echten Servern).
	pruef $(! grep -a '^\[Problem\]' "$tmp/st" | grep -v -q 'Mail-DNS'; echo $?) "$1: Selbsttest ohne Problem (außer Mail-DNS der Laborzone)"
}

verweigert() {
	innen "sudo dmesg | grep -a 'apparmor=\"DENIED\"' | grep -a 'profile=\"familienwoelkchen-' | sed 's/^\[[^]]*\] //; s/ pid=[0-9]*//; s/audit([^)]*)://'" | sort -u
}

integritaet() {
	innen 'sudo familienwoelkchen integritaet' > "$tmp/i" 2>&1; rc=$?; grep -v '^{' "$tmp/i" | sed 's/^/  /' | head -8
	pruef $([ $rc = 0 ] && grep -q 'Keine Auffälligkeiten' "$tmp/i"; echo $?) "$1: Integritätsprüfung ohne Befund"
}

# effekte DATEI: Verläufe, Schatten, Animationen oder Übergänge als CSS-Eigenschaft
# (Kommentare ausgenommen).
effekte() { python3 -c "import re,sys; c=re.sub(r'/\*.*?\*/','',open(sys.argv[1]).read(),flags=re.S); sys.exit(0 if re.search(r'gradient\(|(box-shadow|animation|transition)[a-z-]*\s*:', c) else 1)" "$1"; }
# stil HOST PFAD: Stylesheet holen; gibt „neon“, „hell“, „dunkel“ oder „?“ aus.
stil() {
	web "$1" "$2" > "$tmp/stil.css"
	if grep -q -- '--grund: #0f0820' "$tmp/stil.css"; then echo neon
	elif grep -q -- '--grund: #f7f5f0' "$tmp/stil.css" && ! effekte "$tmp/stil.css"; then echo hell
	elif grep -q -- '--grund: #1c1a17' "$tmp/stil.css" && ! effekte "$tmp/stil.css"; then echo dunkel
	else echo '?'; fi
}
# nc_bild: Erscheinungsbild von Nextcloud aus der App-Konfiguration.
nc_bild() {
	f=$(occ config:app:get theming primary_color); m=$(occ config:app:get theming backgroundMime); e=$(occ config:system:get enforce_theme)
	case "$f|$m|$e" in
		'#7a52ff|image/svg+xml|') echo neon ;;
		'#0e6655|backgroundColor|light') echo hell ;;
		'#e3b766|backgroundColor|dark') echo dunkel ;;
		*) echo "? ($f|$m|$e)" ;;
	esac
}
bild_setzen() {
	br erscheinungsbild.setzen "{\"bild\":\"$1\"}" > "$tmp/bs"
	grep -q '"ok":true' "$tmp/bs" || { cat "$tmp/bs"; return 1; }
}
bild_pruefen() {
	s1=$(stil familie.test /stil.css); s2=$(stil admin.familie.test /stil.css); s3=$(stil familie.test /impressum/); s4=$(nc_bild)
	web familie.test /stil.css "-D - -o /dev/null" > "$tmp/sh"
	web cloud.familie.test /apps/theming/theme/default.css > "$tmp/nc.css"
	echo "  Startseite $s1, Verwaltung $s2, Nextcloud $s4"
	pruef $([ "$s1" = "$1" ] && [ "$s2" = "$1" ] && [ "$s4" = "$1" ] && grep -qi '^cache-control: no-cache' "$tmp/sh"; echo $?) "$2"
}

if echo " $TEILE " | grep -q ' 1 '; then
echo "== Teil 1: frische Installation v1.5 ohne Etherpad und ohne IPv6"
installiere "$rel15" 1 --ohne-etherpad
pruef $([ "$(innen cat /home/labor/install-1.log.rc)" = 0 ] && [ "$(version)" = v1.5 ]; echo $?) "Installation v1.5: Exitcode 0"
[ $fails = 0 ] || { innen 'grep -a -v "^{" /home/labor/install-1.log | tail -8'; echo "Abnahme v1.5: abgebrochen (Installation)"; exit 1; }
apparmor_pruefen "nach der Installation"
web familie.test / > "$tmp/s"
pruef $(grep -q '>v1.5</span>' "$tmp/s"; echo $?) "Fußleiste zeigt v1.5"

echo "== Erscheinungsbilder (10.1, 10.2, T53)"
pruef $(br erscheinungsbild.lesen | feld "d['bild']" | grep -qx neon; echo $?) "nach der Installation gewählt: Neon-Werkstatt"
bild_pruefen neon "Neon-Werkstatt auf Startseite, Verwaltung und Nextcloud (Hintergrundbild, freie Wahl hell/dunkel)"
pruef $(grep -qi '7a52ff' "$tmp/nc.css"; echo $?) "Nextcloud-Theme mit Akzent #7a52ff"
br erscheinungsbild.setzen '{"bild":"rosa"}' > "$tmp/x"; br erscheinungsbild.setzen '{"bild":"hell","css":"x"}' > "$tmp/y"
pruef $(! grep -q '"ok":true' "$tmp/x" && ! grep -q '"ok":true' "$tmp/y"; echo $?) "unbekanntes Erscheinungsbild und Zusatzfeld abgelehnt"
t0=$(date +%s); bild_setzen hell; echo "  Auftrag: $(job_warten erscheinungsbild 300) nach $(( $(date +%s) - t0 )) s"
bild_pruefen hell "Schlicht hell auf Startseite, Verwaltung und Nextcloud (einfarbig, hell erzwungen)"
pruef $(grep -qi '0e6655' "$tmp/nc.css"; echo $?) "Nextcloud-Theme mit Akzent #0e6655"
web cloud.familie.test /apps/theming/favicon > "$tmp/ncf"
pruef $(head -c 8 "$tmp/ncf" | od -An -tx1 | tr -d ' \n' | grep -qx 89504e470d0a1a0a; echo $?) "Favicon der hellen Fassung als PNG"
# Zwei Wahlen schnell nacheinander: die letzte gilt.
bild_setzen neon; bild_setzen dunkel; job_warten erscheinungsbild 300 >/dev/null; sleep 5; job_warten erscheinungsbild 300 >/dev/null
bild_pruefen dunkel "zwei Wahlen kurz nacheinander: die letzte (Schlicht dunkel) gilt überall"
pruef $(grep -qi 'e3b766' "$tmp/nc.css"; echo $?) "Nextcloud-Theme mit Akzent #e3b766"

echo "== Etherpad wieder wählen aus dem Adminbereich (3.3.1, T54)"
br etherpad.status > "$tmp/eps"
pruef $(feld "d['installiert']" < "$tmp/eps" | grep -qx False; echo $?) "Etherpad nach der Installation nicht gewählt"
zone ohne-pad
t0=$(jetzt)
br job.starten '{"art":"etherpad-anwahl"}' > /dev/null
r=$(job_warten etherpad-anwahl 900); echo "  ohne DNS-Eintrag: $r"; sed 's/^/  Ergebnis: /' "$tmp/job" | cut -c1-300
pruef $([ "$r" = "failed ETHERPAD_VORPRUEFUNG" ] && grep -q 'pad.familie.test' "$tmp/job"; echo $?) "fehlender DNS-Eintrag: Vorprüfung scheitert, Befund nennt pad.familie.test"
br etherpad.status > "$tmp/eps"
pruef $(feld "d['installiert']" < "$tmp/eps" | grep -qx False && innen 'sudo familienwoelkchen status' | grep -q 'Installation: vollständig'; echo $?) "nichts verändert: Etherpad nicht eingerichtet, Installation vollständig"
pruef $(feld "d.get('anwahl',{}).get('fehlercode','')" < "$tmp/eps" | grep -qx ETHERPAD_VORPRUEFUNG; echo $?) "Status für den Adminbereich nennt den letzten Auftrag"
zone
# Abbruch mitten in der Einrichtung: Node.js lässt sich nicht installieren.
# apt nimmt den ersten passenden Pin; die Datei muss vor familienwoelkchen-nodesource.pref liegen.
innen "printf 'Package: nodejs\nPin: version *\nPin-Priority: -1\n' | sudo tee /etc/apt/preferences.d/00-labor-sperre.pref >/dev/null"
br job.starten '{"art":"etherpad-anwahl"}' > /dev/null
r=$(job_warten etherpad-anwahl 900); echo "  Abbruch in der Einrichtung: $r"; sed 's/^/  Ergebnis: /' "$tmp/job" | cut -c1-300
pruef $([ "$r" = "failed ETHERPAD_ANWAHL_FEHLER" ] && grep -q 'Paketinstallation' "$tmp/job"; echo $?) "Abbruch: Auftrag scheitert, Ursache steht im Ergebnis für die Etherpad-Seite"
innen 'sudo rm -f /etc/apt/preferences.d/00-labor-sperre.pref'
# Unterbrochene Paketinstallation (Zeitgrenze, Stromausfall): Ein offener
# dpkg-Journaleintrag lässt apt mit „dpkg was interrupted“ abbrechen; der
# Installer muss ihn selbst abschließen (Laborbefund v1.5).
innen 'echo | sudo tee /var/lib/dpkg/updates/0099 >/dev/null; sudo apt-get -q -y install ca-certificates 2>&1 | grep -c "dpkg was interrupted"' | sed 's/^/  apt meldet unterbrochenes dpkg: /'
t1=$(date +%s)
br job.starten '{"art":"etherpad-anwahl"}' > /dev/null
bis 120 "br dienste.pruefen | grep -q uebersprungen"; br dienste.pruefen | feld "d.get('uebersprungen','')" | sed 's/^/  Ausfallprüfung während des Auftrags: übersprungen wegen /'
r=$(job_warten etherpad-anwahl 1500); echo "  mit DNS-Eintrag: $r nach $(( $(date +%s) - t1 )) s"
if [ "$r" != "succeeded -" ]; then
	sed 's/^/  Ergebnis: /' "$tmp/job" | cut -c1-2000
	innen 'sudo tail -n 15 /var/log/dpkg.log; ls -la /var/lib/dpkg/updates/; ps -eo pid,pgid,etime,cmd | grep -E "[a]pt|[d]pkg|[f]amilienwoelkchen install"; sudo tail -n 40 /var/lib/familienwoelkchen/install/*.log 2>/dev/null' | sed 's/^/  Diagnose: /'
fi
pruef $([ "$r" = "succeeded -" ] && innen 'sudo familienwoelkchen status' | grep -q 'Installation: vollständig'; echo $?) "erneute Wahl nach dem Abbruch (dpkg unterbrochen): Etherpad über den Auftrag eingerichtet, Installation vollständig"
pruef $(innen 'ls /var/lib/dpkg/updates/ | grep -c .' | grep -qx 0; echo $?) "unterbrochene Paketinstallation vom Installer abgeschlossen"
c=$(web pad.familie.test / "-o /dev/null -w '%{http_code}'")
pruef $([ "$c" = 200 ] && [ "$(stil pad.familie.test /fw-start/stil.css)" = dunkel ]; echo $?) "pad.familie.test antwortet ($c), Startseite im gewählten Erscheinungsbild"
pruef $(ereignis_da ETHERPAD_GEWAEHLT; echo $?) "Ereignis ETHERPAD_GEWAEHLT vermerkt"
a=$(ausfall_seit "$t0"); echo "  DIENST_AUSGEFALLEN seit Beginn: ${a:-keine}"
pruef $([ -z "$a" ]; echo $?) "keine Ausfallmeldung während der Einrichtung (16.4, T52)"

echo "== Ruhezeit nach dem Auftrag und Gegenprobe (16.4, T52)"
# Die ersten zehn Minuten nach dem Start sind eigene Ruhe („systemstart“) und
# gehen vor. Ist der Auftrag schnell, erst dieses Fenster abwarten; das
# Nachlauffenster des Auftrags endet immer später, weil er nach dem Start endete.
bis 700 "innen 'test \$(cut -d. -f1 /proc/uptime) -ge 610'"
innen 'sudo systemctl stop chrony.service'
br dienste.pruefen > "$tmp/dp"; innen 'sudo systemctl start chrony.service'
echo "  direkt nach dem Auftrag: $(feld "d" < "$tmp/dp")"
pruef $(feld "d.get('uebersprungen','')" < "$tmp/dp" | grep -qx wartung && [ -z "$(ausfall_seit "$t0")" ]; echo $?) "gestoppter Dienst in der Ruhezeit nicht als Ausfall vermerkt"
bis 900 "! br dienste.pruefen | grep -q uebersprungen"
t2=$(jetzt); innen 'sudo systemctl stop chrony.service'
br dienste.pruefen > "$tmp/dp"; innen 'sudo systemctl start chrony.service'
echo "  nach der Ruhezeit: $(feld "d" < "$tmp/dp")"
pruef $(feld "d['ausgefallen']" < "$tmp/dp" | grep -q . && [ -n "$(ausfall_seit "$t2")" ] && ! feld "d" < "$tmp/dp" | grep -q uebersprungen; echo $?) "Gegenprobe: nach der Ruhezeit wird derselbe Ausfall vermerkt"
br dienste.pruefen > /dev/null
pruef $(br ereignisse.liste | python3 -c "import json,sys; sys.exit(0 if all(r.get('behoben') for r in json.load(sys.stdin)['daten'] if r['code']=='DIENST_AUSGEFALLEN') else 1)"; echo $?) "nach dem Neustart des Dienstes als behoben vermerkt"

echo "== Nextcloud-Speicher vergrößern aus dem Adminbereich (10.3, T54)"
br nextcloud.status > "$tmp/ncs"
g0=$(feld "d['volume_groesse']" < "$tmp/ncs"); mx=$(feld "d['vergroesserung']['max_gb']" < "$tmp/ncs")
echo "  jetzt $g0 Bytes, möglich bis $mx GB, Empfehlung $(feld "d['vergroesserung']['empfohlen_gb']" < "$tmp/ncs") GB"
br nextcloud.vergroessern "{\"gb\":$((mx + 1))}" > "$tmp/x"
pruef $(! grep -q '"ok":true' "$tmp/x"; echo $?) "mehr als möglich abgelehnt"
t0=$(jetzt)
br nextcloud.vergroessern '{"gb":2}' > "$tmp/x"; br nextcloud.vergroessern '{"gb":1}' > "$tmp/y"
pruef $(grep -q '"ok":true' "$tmp/x" && ! grep -q '"ok":true' "$tmp/y"; echo $?) "Auftrag angenommen, zweiter gleichzeitiger abgelehnt"
r=$(job_warten nextcloud-vergroessern 900); echo "  Auftrag: $r, Ergebnis $(cat "$tmp/job")"
br nextcloud.status > "$tmp/ncs"
g1=$(feld "d['volume_groesse']" < "$tmp/ncs"); fs=$(feld "d['gesamt']" < "$tmp/ncs")
echo "  Volume $g0 → $g1 Bytes, Dateisystem $fs Bytes"
pruef $([ "$r" = "succeeded -" ] && [ $((g1 - g0)) -ge 1990000000 ] && [ $((g1 - g0)) -le 2000000000 ] && [ "$fs" -gt $((g0 + 1500000000)) ]; echo $?) "Volume und Dateisystem um 2 GB gewachsen"
# Der Kernel nullt die Inode-Tabellen neuer Blockgruppen im Hintergrund; das
# Loop-Gerät macht daraus Löcher in der Volumedatei. Der Auftrag wartet darauf
# und belegt nach (Befund auf echtem Server v1.5), sonst käme stündlich eine
# falsche Warnung NEXTCLOUD_VOLUME_NACHBELEGT.
sleep 60; br nextcloud.status > "$tmp/ncs"
pruef $(feld "d['volume_vollstaendig']" < "$tmp/ncs" | grep -qx True; echo $?) "nach dem Vergrößern (und eine Minute später) vollständig belegt"
pruef $([ "$(occ status --output=json | python3 -c 'import json,sys; print(json.load(sys.stdin)["installed"])')" = True ] && [ -z "$(ausfall_seit "$t0")" ]; echo $?) "Nextcloud lief weiter, keine Ausfallmeldung"

echo "== Lückenabgleich der Pakete gegen osv.dev"
br job.starten '{"art":"lueckenabgleich"}' > /dev/null
echo "  Auftrag: $(job_warten lueckenabgleich 900)"
python3 -c "
import json
try:
    e = json.load(open('$tmp/job'))
except Exception:
    e = {}
for t in (e.get('treffer') or e.get('befunde') or [])[:12]:
    print('  Treffer:', json.dumps(t, ensure_ascii=False)[:200])
print('  Ergebnis:', json.dumps({k: v for k, v in e.items() if k not in ('treffer', 'befunde')}, ensure_ascii=False)[:300])
"

echo "== IPv6 nachträglich im Terminal (3.3.2, T55)"
cat > "$tmp/v6.yaml" <<'Y'
network:
  version: 2
  ethernets:
    labor:
      match: {macaddress: "52:54:00:fa:64:0a"}
      addresses: ["2001:db8:100::10/64"]
      routes: [{to: "::/0", via: "2001:db8:100::2"}]
Y
"$V" scp "$z" "$tmp/v6.yaml" vm:/home/labor/v6.yaml
innen 'sudo install -m 600 /home/labor/v6.yaml /etc/netplan/90-fw-labor-v6.yaml && sudo netplan apply' 2>/dev/null
innen "sudo python3 -I /home/labor/profil-setzen.py oeffentliche_netze '[\"198.51.100.0/24\",\"2001:db8:100::/64\"]'"
innen 'ip -br -6 addr show; ip -6 route show default' | sed 's/^/  /'
innen 'sudo familienwoelkchen install --ipv6 ja --nicht-interaktiv' > "$tmp/v6a" 2>&1; rc=$?
pruef $([ $rc = 2 ] && grep -q 'nur im Terminal' "$tmp/v6a"; echo $?) "ohne Terminal abgelehnt (Exitcode $rc)"
innen 'sudo familienwoelkchen install --check --ipv6 ja' > "$tmp/v6c" 2>&1; rc=$?
grep -a 'FEHLER' "$tmp/v6c" | head -4 | sed 's/^/  /'
pruef $([ $rc != 0 ] && grep -q 'AAAA' "$tmp/v6c" && grep -q 'install --check --ipv6 ja' "$tmp/v6c"; echo $?) "ohne AAAA-Einträge: Vorprüfung scheitert und nennt den Wiederholungsbefehl"
zone v6
innen 'sudo familienwoelkchen install --check --ipv6 ja' > "$tmp/v6c" 2>&1; rc=$?
grep -a -E 'FEHLER|WARNUNG' "$tmp/v6c" | head -6 | sed 's/^/  /'
pruef $([ $rc = 0 ]; echo $?) "mit AAAA-Einträgen: Vorprüfung bestanden"
umschalten() {
	innen "rm -f /home/labor/v6.log /home/labor/v6.log.rc; sudo sh -c '(printf \"ja\\n\" | familienwoelkchen install --ipv6 $1 > /home/labor/v6.log 2>&1; echo \$? > /home/labor/v6.log.rc) </dev/null >/dev/null 2>&1 &'"
	bestaetigt=0; ende=$(($(date +%s) + 1800))
	while [ "$(date +%s)" -lt $ende ]; do
		sleep 5
		innen 'test -f /home/labor/v6.log.rc' 2>/dev/null && break
		if [ $bestaetigt = 0 ] && innen 'grep -q ssh-bestaetigen /home/labor/v6.log' 2>/dev/null; then
			sleep 2; innen 'sudo familienwoelkchen install --ssh-bestaetigen' >/dev/null && bestaetigt=1
		fi
	done
	echo "  Bestätigung aus zweiter SSH-Verbindung: $([ $bestaetigt = 1 ] && echo ja || echo nein)"
	innen 'cat /home/labor/v6.log.rc 2>/dev/null'
}
t0=$(jetzt)
rc=$(umschalten ja)
echo "$rc" | sed -n '1p'; rc=$(echo "$rc" | tail -1)
innen 'grep -a -c "IPv6 nachträglich einschalten" /home/labor/v6.log' > "$tmp/v6h"
pruef $([ "$rc" = 0 ] && [ "$(cat "$tmp/v6h")" -ge 1 ]; echo $?) "IPv6 eingeschaltet (Hinweis, Rückfrage, Bestätigung; Exitcode $rc)"
[ "$rc" = 0 ] || innen 'grep -a -v "^{" /home/labor/v6.log | tail -8'
af=$(innen 'sudo sshd -T | sed -n "s/^addressfamily //p"'); ip=$(innen 'sudo postconf -h inet_protocols')
c6=$(web6 cloud.familie.test /status.php); a6=$(web6 admin.familie.test /anmelden "-o /dev/null -w '%{http_code}'")
echo "  sshd AddressFamily $af, Postfix $ip, Nextcloud über IPv6: $(echo "$c6" | cut -c1-60), Verwaltung über IPv6: $a6"
pruef $([ "$af" = any ] && [ "$ip" = all ] && echo "$c6" | grep -q '"installed":true' && [ "$a6" = 200 ]; echo $?) "SSH, Mail und Webdienste über IPv6 erreichbar"
pruef $(innen 'sudo cat /var/lib/familienwoelkchen/installation.json' | python3 -c "import json,sys; e=json.load(sys.stdin)['eingaben']; sys.exit(0 if e.get('ipv6_aktiv') and e.get('ipv6')=='2001:db8:100::10' else 1)"; echo $?) "Installationszustand: IPv6 aktiv mit 2001:db8:100::10"
pruef $([ -z "$(ausfall_seit "$t0")" ]; echo $?) "keine Ausfallmeldung während des Umschaltens"
apparmor_pruefen "mit IPv6"
zone
rc=$(umschalten nein); echo "$rc" | sed -n '1p'; rc=$(echo "$rc" | tail -1)
af=$(innen 'sudo sshd -T | sed -n "s/^addressfamily //p"'); ip=$(innen 'sudo postconf -h inet_protocols')
c6=$(web6 cloud.familie.test /status.php "-o /dev/null -w '%{http_code}'")
echo "  sshd AddressFamily $af, Postfix $ip, Nextcloud über IPv6: $c6"
pruef $([ "$rc" = 0 ] && [ "$af" = inet ] && [ "$ip" = ipv4 ] && [ "$c6" = 000 ]; echo $?) "IPv6 wieder ausgeschaltet: nur noch IPv4"
web familie.test / > "$tmp/s"
pruef $(grep -q 'class="fuss"' "$tmp/s" && [ "$(stil familie.test /stil.css)" = dunkel ]; echo $?) "Startseite und Erscheinungsbild nach dem Umschalten unverändert"

integritaet "vor dem Update"
verweigert > "$tmp/vv"; sed 's/^/  /' "$tmp/vv" | head
pruef $([ ! -s "$tmp/vv" ]; echo $?) "AppArmor hat nichts verweigert"

echo "== Update v1.5 → v1.6 über den Job des Adminbereichs (18.4, 16.4)"
anbieten v1.6="$rel16"
b0=$(innen 'cat /proc/sys/kernel/random/boot_id'); t0=$(jetzt); s0=$(date +%s)
br job.starten '{"art":"update-sofort"}' | sed 's/^/  /'
bis 1500 '[ "$(version)" = v1.6 ] && [ "$(innen "cat /proc/sys/kernel/random/boot_id")" != "$b0" ] && innen "systemctl is-system-running --wait" | grep -q running' || bis 120 '[ "$(version)" = v1.6 ]'
neu=$([ "$(innen 'cat /proc/sys/kernel/random/boot_id')" != "$b0" ] && echo ja || echo nein)
echo "  Dauer bis v1.6 läuft: $(( $(date +%s) - s0 )) s (Neustart: $neu)"
pruef $([ "$(version)" = v1.6 ]; echo $?) "Update über den Job des Adminbereichs auf v1.6"
bis 300 "web admin.familie.test /anmelden | grep -qi 'type=\"password\"'"
if [ "$neu" = ja ]; then
	br dienste.pruefen > "$tmp/dp"; echo "  kurz nach dem Start: $(feld "d" < "$tmp/dp")"
	pruef $(feld "d.get('uebersprungen','')" < "$tmp/dp" | grep -Eqx 'systemstart|wartung'; echo $?) "Ausfallprüfung kurz nach dem Systemstart in Ruhe"
fi
sleep 90
a=$(ausfall_seit "$t0"); echo "  DIENST_AUSGEFALLEN seit Beginn des Updates: ${a:-keine}"
pruef $([ -z "$a" ]; echo $?) "keine Ausfallmeldung während Update und Neustart (16.4, T52)"
s1=$(stil familie.test /stil.css); s4=$(nc_bild); s5=$(stil pad.familie.test /fw-start/stil.css)
pruef $([ "$s1" = dunkel ] && [ "$s4" = dunkel ] && [ "$s5" = dunkel ]; echo $?) "Erscheinungsbild nach dem Update beibehalten ($s1, Nextcloud $s4, Pad $s5)"
pruef $([ "$(br nextcloud.status | feld "d['volume_groesse']")" = "$g1" ] && [ "$(br etherpad.status | feld "d['installiert']")" = True ]; echo $?) "vergrößerter Speicher und Etherpad nach dem Update erhalten"
bild_setzen neon; job_warten erscheinungsbild 300 >/dev/null
bild_pruefen neon "zurück zur Neon-Werkstatt: Hintergrundbild und freie Wahl in Nextcloud wieder da"
apparmor_pruefen "nach dem Update auf v1.6"
integritaet "nach dem Update auf v1.6"
verweigert > "$tmp/vv"; sed 's/^/  /' "$tmp/vv" | head
pruef $([ ! -s "$tmp/vv" ]; echo $?) "nach dem Update: AppArmor hat nichts verweigert"
fi

if echo " $TEILE " | grep -q ' 2 '; then
echo "== Teil 2: v1.4 → v1.5 im Terminal"
aussen 'sudo sh /home/labor/zone-v15.sh' >/dev/null
installiere "$rel14" 2
pruef $([ "$(innen cat /home/labor/install-2.log.rc)" = 0 ] && [ "$(version)" = v1.4 ]; echo $?) "Installation v1.4: Exitcode 0"
anbieten v1.5="$rel15"
t0=$(jetzt); s0=$(date +%s)
timeout 1200 "$V" ssh "$z" "sudo script -qec 'familienwoelkchen update' /dev/null" > "$tmp/u" 2>&1; rc=$?; grep -aE 'abgeschlossen|FamilienWölkchen:|Debian-Updates:|einmal neu' "$tmp/u" | sed 's/^/  /'
echo "  Dauer des Updates: $(( $(date +%s) - s0 )) s"
pruef $([ $rc = 0 ] && [ "$(version)" = v1.5 ]; echo $?) "Update v1.4 → v1.5 (höchstens 20 Minuten)"
bis 600 '! innen "pgrep -f \"[f]amilienwoelkchen jobs-ausfuehren\"" | grep -q . && innen "systemctl is-system-running --wait" | grep -q running'
pruef $(br erscheinungsbild.lesen | feld "d['bild']" | grep -qx neon && [ "$(stil familie.test /stil.css)" = neon ] && [ "$(nc_bild)" = neon ]; echo $?) "nach dem Update: Neon-Werkstatt gewählt und ausgeliefert"
web admin.familie.test /stil.css "-D - -o /dev/null" > "$tmp/h"
pruef $(grep -qi '^cache-control: no-cache' "$tmp/h" && [ "$(stil admin.familie.test /stil.css)" = neon ]; echo $?) "Verwaltung lädt das Stylesheet von Caddy (no-cache)"
a=$(ausfall_seit "$t0")
echo "  DIENST_AUSGEFALLEN während des Updates: ${a:-keine} (vor v1.5 prüft noch der Broker von v1.4; siehe Release-Notes)"
apparmor_pruefen "v1.4 → v1.5"
integritaet "v1.4 → v1.5"
verweigert > "$tmp/v2"; sed 's/^/  /' "$tmp/v2" | head
pruef $([ ! -s "$tmp/v2" ]; echo $?) "v1.4 → v1.5: AppArmor hat nichts verweigert"
fi

echo
echo "Abnahme v1.5 (Teile $TEILE): $fails Fehler"
[ $fails = 0 ]
