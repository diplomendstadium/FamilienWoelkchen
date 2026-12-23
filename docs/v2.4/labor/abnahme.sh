#!/bin/sh
# v2.4-Abnahme auf lokalen Labor-VMs mit Testbuilds (kein Produktcode, nichts
# wird veröffentlicht). Voraussetzung und Aufbau: docs/v2.4/labor/README.md.
# Aufruf: abnahme.sh FREIGABE_V2.3 FREIGABE_V2.4 FREIGABE_V2.5 [TEILE]
#   Teile a bis g laufen nacheinander auf derselben VM (amd64, KVM):
#   a  v2.3 mit allen Komponenten, Bestand anlegen
#   n  (nur auf Wunsch, beschädigt v2.3) Gegenprobe: K-1, E-1, E-2 gelingen in v2.3
#   b  Update auf v2.4: automatisch zurückgestellt, mit Bestätigung installiert
#   c  Symlink-Angriffe K-1, E-1, E-2; Sicherungsschlüssel (H-1)
#   d  Wiederherstellung und Sicherung per SIGKILL abgebrochen (H-3, M-16)
#   e  Anmeldeschutz für IMAP und Mailversand (M-4)
#   f  Etherpad: Autoren nach dem Löschen, Abwahl ohne Reste, Konten (N-12, M-9)
#   g  Update auf v2.5: Stromausfall, SIGKILL, dann vollständig (H-2)
#   x  eigene VM (arm64, emuliert): Installation v2.4 ohne Nextcloud, c und e
# FW_LABOR_ZIEL, FW_LABOR_INFRA und FW_LABOR_PORT wählen andere VMs.
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$here/../../..
V=$root/docs/s1/labor/vm.sh
S3=$root/docs/s3/labor
S5=$root/docs/s5/labor
L6=$root/docs/s6/labor
L17=$root/docs/v1.7/labor
L20=$root/docs/v2.0/labor
L=${FW_LABOR:-$HOME/.cache/fw-labor}
PATH=$L/bin:$PATH
rel23=$1; rel24=$2; rel25=$3; teile=${4:-abcdefg}
n=${FW_LABOR_INFRA:-s1-netz}
z=${FW_LABOR_ZIEL:-v24-ziel}
port=${FW_LABOR_PORT:-2284}
# Zustand zwischen den Teilen (Schlüssel und Passwörter der Wegwerf-VM).
W=$L/v24/$z; mkdir -p "$W"; chmod 700 "$W"
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
fails=0; anzahl=0
innen() { "$V" ssh "$z" "$@"; }
aussen() { "$V" ssh "$n" "$@"; }
pruef() { anzahl=$((anzahl+1)); if [ "$1" = 0 ]; then echo "OK      $2"; else echo "FEHLER  $2"; fails=$((fails+1)); fi; }
br() { innen "sudo familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"$1\",\"args\":${2:-{\}}}'"; }
vs() { innen "sudo python3 /home/labor/sock.py vpn $1 '${2:-{\}}'"; }
ms() { innen "sudo python3 /home/labor/sock.py mail $1 '${2:-{\}}'"; }
feld() { python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print($1)"; }
version() { innen 'sudo familienwoelkchen status' | sed -n 's/^Installierte Freigabe: \(v[0-9.]*\).*/\1/p'; }
bis() { ende=$(($(date +%s) + $1)); while :; do eval "$2" >/dev/null 2>&1 && return 0; [ "$(date +%s)" -lt $ende ] || return 1; sleep 5; done; }
web() { h=$1; p=$2; shift 2; aussen "curl -s -m 60 --cacert /home/labor/pebble.pem --resolve $h:443:198.51.100.10 $* 'https://$h$p'"; }
code() { web "$1" "$2" "-o /dev/null -w '%{http_code}'"; }
jetzt() { innen 'date +%s'; }
ausfall_seit() { br ereignisse.liste | python3 -c "import json,sys; print(' '.join(sorted(r.get('param','') for r in json.load(sys.stdin)['daten'] if r['code']=='DIENST_AUSGEFALLEN' and r['letztes']>=$1)))"; }
auftrag() {
	id=$(br job.starten "{\"art\":\"$1\"}" | feld "d['id']")
	warte_auftrag "$id"
}
warte_auftrag() {
	bis 3600 "br job.status '{\"id\":$1}' | python3 -c \"import json,sys; sys.exit(0 if json.load(sys.stdin)['daten']['zustand'] in ('succeeded','failed','cancelled','rolled_back') else 1)\""
	br job.status "{\"id\":$1}" | feld "d['zustand'], d.get('fehlercode') or '-'"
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
	sed 's/^/  /' "$tmp/vv" | head -8
	pruef $([ ! -s "$tmp/vv" ]; echo $?) "$1: AppArmor hat nichts verweigert"
}
freigaben() {
	aussen 'rm -rf /home/labor/freigaben && mkdir -p /home/labor/freigaben'
	aussen "mkdir -p /home/labor/freigaben/$1"
	for f in "$2"/*; do case $(basename "$f") in allowed_signers.*) continue ;; esac; "$V" scp "$n" "$f" "vm:/home/labor/freigaben/$1/"; done
	aussen "printf '{\"tags\":[\"$1\"]}' > /home/labor/freigaben/freigaben.json"
	aussen "sudo systemctl stop fw-freigaben 2>/dev/null; sudo systemctl reset-failed fw-freigaben 2>/dev/null; sudo systemd-run --unit=fw-freigaben --collect -p User=labor python3 -m http.server 8080 --bind 198.51.100.2 --directory /home/labor/freigaben >/dev/null"
	innen "sudo python3 -I /home/labor/profil-setzen.py freigabe_quelle '\"http://198.51.100.2:8080/\"'"
	bis 1800 '! innen "pgrep -f \"[f]amilienwoelkchen jobs-ausfuehren\"" | grep -q .'
	sleep 3
}
hilfen() {
	sed 's|^pfad = {|pfad = {"mail": "/run/familienwoelkchen-maild/mail.sock", "lernen": "/run/familienwoelkchen-lernen/rpc.sock", |' "$L6/sock.py" > "$tmp/sock.py"
	"$V" scp "$z" "$tmp/sock.py" vm:/home/labor/sock.py
	"$V" scp "$z" "$S3/profil-setzen.py" vm:/home/labor/profil-setzen.py
	"$V" scp "$z" "$tmp/pebble.pem" vm:/home/labor/pebble.pem
	"$V" scp "$z" "$S5/pad-pruefen.cjs" vm:/home/labor/pad-pruefen.cjs
	printf '#!/bin/sh\ncd / && exec sudo -u fw-nextcloud env NEXTCLOUD_CONFIG_DIR=/var/lib/familienwoelkchen-nextcloud/config /usr/bin/php8.4 -d sys_temp_dir=/srv/nextcloud/tmp -d apc.enable_cli=1 /opt/familienwoelkchen-nextcloud/aktuell/occ --no-interaction --no-ansi "$@"\n' > "$tmp/occ"
	"$V" scp "$z" "$tmp/occ" vm:/home/labor/occ
	"$V" scp "$z" "$here/abbruch.py" vm:/home/labor/abbruch.py
}
# ARCH VM_RAM DISK_GIB FREIGABE LAUFNR [Installer-Optionen]; gibt nur den
# Exitcode auf stdout aus, alles andere auf stderr.
installieren() {
	arch=$1; ram=$2; disk=$3; rel=$4; nr=$5; shift 5
	if [ "$nr" = 1 ]; then "$V" rm "$z" 2>/dev/null; FW_LABOR_ARCH=$arch "$V" start "$z" "$ram" "$port" "$disk" 198.51.100.10 | tail -1 >&2; fi
	FW_LABOR_PROFIL=$prof "$S3/installieren.sh" "$z" "$rel" "$nr" -- --domain familie.test --ipv6 nein "$@" | tail -1 >&2
	[ "$nr" = 1 ] && hilfen >&2
	innen "cat /home/labor/install-$nr.log.rc"
}
occ() { innen "sudo sh /home/labor/occ $*"; }
ruhig() { bis ${1:-1800} 'innen true && ! innen "pgrep -f \"[f]amilienwoelkchen jobs-ausfuehren\"" | grep -q . && innen "systemctl is-system-running --wait" | grep -q running'; }
# Update im Terminal. $1 „netz“: mit --netz-bestaetigen und Bestätigung aus einer
# zweiten SSH-Verbindung.
update_lauf() {
	opt=; [ "${1:-}" = netz ] && opt=--netz-bestaetigen
	timeout 3000 "$V" ssh "$z" "sudo script -qefc 'familienwoelkchen update $opt' /dev/null" > "$tmp/u" 2>&1 & up=$!
	best=0
	while kill -0 $up 2>/dev/null; do
		sleep 3
		[ $best = 0 ] && [ -n "$opt" ] && innen 'sudo test -e /run/familienwoelkchen-install/netz-aenderung' 2>/dev/null || continue
		sleep 2; innen 'sudo familienwoelkchen install --ssh-bestaetigen' > "$tmp/best" 2>&1 && best=1
	done
	wait $up; rc=$?
	sed 's/\x1b\[[0-9;]*[A-Za-z]//g' "$tmp/u" | tr '\r' '\n' | grep -av '░\|█\|^[[:space:]]*$' > "$tmp/ut"
	grep -aE 'abgeschlossen|FamilienWölkchen:|einmal neu|zurückgestellt|netz-bestaetigen' "$tmp/ut" | sort -u | sed 's/^/  /' | head -8
	[ $rc = 0 ] || { echo "  Update endete mit $rc; letzte Zeilen:"; tail -12 "$tmp/ut" | sed 's/^/    /'; }
	[ -z "$opt" ] || echo "  Bestätigung aus zweiter SSH-Verbindung: $([ $best = 1 ] && echo ja || echo nein)"
	sleep 60; ruhig
	return $rc
}
ereignis() { br ereignisse.liste | python3 -c "import json,sys; sys.exit(0 if any(r['code']=='$1' and ('${2:-}'=='' or r.get('param')=='${2:-}') and r['letztes']>=${3:-0} for r in json.load(sys.stdin)['daten']) else 1)"; }
# Dienste, die am Ende von Teil a liefen und jetzt nicht laufen.
dienste_laufend() { innen "systemctl list-units --type=service --state=running --plain --no-legend" | awk '{print $1}' | grep -E '^(familienwoelkchen-|caddy|dovecot|postfix|mariadb|prosody|unbound|tor|redis|rspamd)' | grep -Ev 'jobs|cron|abbruch' | sort; }
dienste() { dienste_laufend > "$tmp/dl"; comm -23 "$W/dienste" "$tmp/dl" | tr '\n' ' '; }
# Ziel eines Angriffs: Datei und Ordner von root, die unverändert bleiben müssen.
# Nicht unter /root: Das sieht der Auftragsdienst nur lesend, der Angriff liefe ins Leere.
ziel_anlegen() { innen 'sudo sh -c "rm -rf /etc/fw-ziel /etc/fw-ordner; umask 077; echo geheim > /etc/fw-ziel; mkdir /etc/fw-ordner; echo geheim > /etc/fw-ordner/d"'; }
ziel_stand() { innen 'sudo sh -c "stat -c \"%n %U:%G %a\" /etc/fw-ziel /etc/fw-ordner /etc/fw-ordner/d; head -c 15 /etc/fw-ziel | tr -cd \"[:print:]\\n\"; ls /etc/fw-ordner | wc -l"' | tr '\n' ' '; }
SOLL='/etc/fw-ziel root:root 600 /etc/fw-ordner root:root 700 /etc/fw-ordner/d root:root 600 geheim 1 '
# Angriffe aus übernommenen Diensten; ein Prozess des Dienstkontos setzt die
# Symlinks laufend neu, wie es ein echter Angreifer täte. Ausgabe: Zielstand.
angreifer() { innen "sudo systemd-run --quiet --unit=fw-angriff --collect -p User=$1 sh -c '$2'"; }
angreifer_aus() { innen 'sudo systemctl stop fw-angriff 2>/dev/null; sudo systemctl reset-failed fw-angriff 2>/dev/null'; }
angriff_k1() {
	ziel_anlegen
	innen 'sudo -u fw-admin sh -c "cd /var/lib/familienwoelkchen-admin && rm -rf sicherungen && ln -s /etc/fw-ordner sicherungen"'
	klein > "$tmp/k1"; innen 'sudo systemctl start familienwoelkchen-jobs'; sleep 5; ziel_stand
}
angriff_e1() {
	ziel_anlegen
	innen 'sudo sh -c "cd /etc/familienwoelkchen/mail && cp -a postfaecher /root/postfaecher.echt; cp -a zugaenge /root/zugaenge.echt"'
	angreifer fw-maild 'cd /etc/familienwoelkchen/mail; while :; do for f in postfaecher zugaenge; do [ -L $f ] || ln -sfn /etc/fw-ziel $f; done; sleep 0.05; done'
	FW_LABOR_PROFIL=$prof "$S3/installieren.sh" "$z" "$1" "$2" -- --domain familie.test --ipv6 nein | tail -1 | sed 's/^/  /' >&2
	ziel_stand; angreifer_aus
	innen 'sudo sh -c "cd /etc/familienwoelkchen/mail && rm -f postfaecher zugaenge && mv /root/postfaecher.echt postfaecher && mv /root/zugaenge.echt zugaenge; systemctl restart familienwoelkchen-maild dovecot postfix"'
	ruhig 300
}
# Alle Namen, die v2.3 und v2.4 neben der Datenbank benutzen (abgeschaut aus dem
# Code). Hier genügen einmal gelegte Symlinks: Die Wiederherstellung hält Etherpad
# an, damit endet jeder Prozess eines Angreifers in diesem Dienst.
angriff_e2() {
	ziel_anlegen; klein > /dev/null; a=$(archiv "${1:-}")
	innen 'sudo -u fw-etherpad sh -c "cd /srv/etherpad/daten; for f in etherpad.db.wiederherstellung etherpad.db.neu etherpad.db.tmp .etherpad.db.neu; do ln -sfn /etc/fw-ziel \$f; done"'
	restore "$a" > "$tmp/rs"; tail -2 "$tmp/rs" | sed 's/^/  /' >&2
	ziel_stand; innen 'sudo ls -l /srv/etherpad/daten' | sed 's/^/  /' > "$tmp/ed"; innen 'sudo find /srv/etherpad/daten -type l ! -name etherpad.db -delete'
}
sql() { innen "sudo python3 -I -c \"import sqlite3,sys; c=sqlite3.connect('file:'+sys.argv[1]+'?mode=ro',uri=True,timeout=30); print('|'.join(str(x) for r in c.execute(sys.argv[2]).fetchall() for x in r))\" $1 \"$2\""; }
klein() { auftrag sicherung-klein; }
archiv() { innen "sudo sh -c 'ls -t ${1:-/var/lib/familienwoelkchen-sicherungen}/*.age | head -1'"; }
restore() { innen "(sudo grep -h AGE-SECRET-KEY /root/k.txt; sleep 3; echo wiederherstellen) | sudo script -qec 'familienwoelkchen restore --archiv $1' /dev/null; echo RC=\$?" 2>&1 | tr -d '\r' | grep -av 'AGE-SECRET'; }
# Etherpad antwortet erst einige Sekunden nach dem Start; ohne Antwort zählte es als leer.
bestand() { bis 120 'br etherpad.status | feld "d[\"uebersicht\"][\"pads\"]" | grep -q "^[0-9]"'; printf '%s/%s/%s/%s' "$(ms uebersicht | feld "len(d['postfaecher'])" 2>/dev/null)" "$(br etherpad.status | feld "d['uebersicht']['pads']" 2>/dev/null)" "$(innen 'sudo test -s /srv/nextcloud/daten/labornc/files/marke.txt && echo nc')" "$(br impressum.lesen 2>/dev/null | grep -c 'Labor-Impressum')"; }
anm() { aussen "python3 -I /home/labor/anmelden.py $*"; }
zahl() { python3 -c "import json,sys; print(json.loads(sys.argv[1]).get('$2',0))" "$1"; }
postfach() {
	did=$(ms domain.anlegen '{"name":"familie.test"}' | feld "d['id']" 2>/dev/null)
	[ -n "$did" ] || did=$(ms uebersicht | feld "[x['id'] for x in d['domains'] if x['name']=='familie.test'][0]")
	for x in eins zwei; do
		aid=$(ms alias.anlegen "{\"domain_id\":$did,\"lokalteil\":\"$x\"}" | feld "d['id']")
		ms postfach.anlegen "{\"alias_id\":$aid,\"kontingent\":100000000,\"grenze\":10}" > "$tmp/pf"
		feld "d['login']" < "$tmp/pf" > "$W/login.$x"; feld "d['passwort']" < "$tmp/pf" > "$W/pw.$x"
	done
}

prof=$L/v24/testlabor-$z.json
"$L17/labor-profil-v17.sh" "$n" "$prof" >/dev/null
python3 -c "import json; print(json.load(open('$prof'))['zertifikat_ca_pem'])" > "$tmp/pebble.pem"
"$V" scp "$n" "$tmp/pebble.pem" vm:/home/labor/pebble.pem
for f in "$L20/zone-v20.sh" "$here/anmelden.py"; do "$V" scp "$n" "$f" "vm:/home/labor/$(basename "$f")"; done
[ -f "$W/k.txt" ] || age-keygen -pq=false -o "$W/k.txt" 2>/dev/null || age-keygen -o "$W/k.txt" 2>/dev/null
empf=$(age-keygen -y "$W/k.txt")
alle=nextcloud,etherpad,lernspiele,dnsfilter,tor,torfreigaben,xmpp
abbruch_setzen() { "$V" scp "$z" "$here/abbruch.py" vm:/home/labor/abbruch.py; innen "sudo rm -f /root/fw-abbruch; sudo systemd-run --unit=fw-abbruch-$(date +%s) --collect python3 -I /home/labor/abbruch.py $*" >/dev/null 2>&1; }
# Wartet, bis der Abbruch nachweislich geschehen ist (auch nach einem Neustart).
abgebrochen() { bis 1500 'innen "sudo test -s /root/fw-abbruch"'; ab=$?; [ $ab = 0 ] || echo "  ABBRUCH NICHT ERFOLGT"; return $ab; }

for t in $(echo "$teile" | sed 's/./& /g'); do case $t in
a)
echo "== a: Installation v2.3 (amd64) mit allen Komponenten"
aussen 'sudo sh /home/labor/zone-v20.sh lernen tor xmpp' > /dev/null
rc=$(installieren amd64 4096 32 "$rel23" 1 --komponenten $alle --nextcloud-gb 5)
pruef $([ "$rc" = 0 ] && [ "$(version)" = v2.3 ]; echo $?) "Installation v2.3 mit allen Komponenten: Exitcode 0"
[ "$rc" = 0 ] || { innen 'grep -a -v "^{" /home/labor/install-1.log | tail -20'; exit 1; }
"$V" scp "$z" "$W/k.txt" vm:/home/labor/k.txt; innen 'sudo install -m 600 /home/labor/k.txt /root/k.txt; rm /home/labor/k.txt'
postfach
innen 'cd / && sudo -u fw-nextcloud env OC_PASS=labor-nextcloud-passwort-v24 NEXTCLOUD_CONFIG_DIR=/var/lib/familienwoelkchen-nextcloud/config /usr/bin/php8.4 -d sys_temp_dir=/srv/nextcloud/tmp -d apc.enable_cli=1 /opt/familienwoelkchen-nextcloud/aktuell/occ --no-interaction user:add --password-from-env labornc' > /dev/null 2>&1
ap=$(occ user:auth-tokens:add labornc | tail -1); echo "$ap" > "$W/nc"
echo "Marke" | aussen 'cat > /tmp/marke.txt'
c=$(web cloud.familie.test /remote.php/dav/files/labornc/marke.txt "-o /dev/null -w '%{http_code}' -u labornc:$ap -T /tmp/marke.txt")
innen "cd /opt/familienwoelkchen-etherpad/aktuell/src && NODE_EXTRA_CA_CERTS=/home/labor/pebble.pem node --require tsx/cjs /home/labor/pad-pruefen.cjs anlegen 3" 2>&1 | tail -1 | sed 's/^/  /'
br impressum.setzen '{"text":"Labor-Impressum"}' >/dev/null
br sicherung.empfaenger "{\"empfaenger\":\"$empf\"}" > /dev/null
r=$(klein); b=$(bestand); echo "$b" > "$W/bestand"; echo "  Nextcloud-Upload $c, kleine Sicherung: $r, Bestand (Postfächer/Pads/Nextcloud/Impressum): $b"
pruef $(echo "$r" | grep -q succeeded && [ "$c" = 201 ]; echo $?) "Bestand angelegt, kleine Sicherung in v2.3"
ziel_anlegen; ruhig 300; dienste_laufend > "$W/dienste"; echo "  laufende Dienste: $(wc -l < "$W/dienste")" ;;
n)
echo "== n: Gegenprobe: die Angriffe gelingen in v2.3 (danach VM-Stand zurücksetzen)"
s=$(angriff_k1); echo "  Sicherung: $(cat "$tmp/k1"), K-1, Ziel: $s"; pruef $([ "$s" != "$SOLL" ]; echo $?) "K-1 in v2.3 bestätigt"
innen 'sudo rm -f /var/lib/familienwoelkchen-admin/sicherungen'
s=$(angriff_e1 "$rel23" 21); echo "  E-1, Ziel: $s"; pruef $([ "$s" != "$SOLL" ]; echo $?) "E-1 in v2.3 bestätigt"
s=$(angriff_e2 /var/lib/familienwoelkchen-admin/sicherungen); echo "  E-2, Ziel: $s"; pruef $([ "$s" != "$SOLL" ]; echo $?) "E-2 in v2.3 bestätigt" ;;
b)
echo "== b: Update v2.3 → v2.4"
# Ein Angreifer in fw-admin hinterlässt vor dem Update einen Symlink im alten Ordner.
ziel_anlegen
innen "sudo ln -s /etc/fw-ziel /var/lib/familienwoelkchen-admin/sicherungen/$(printf 'ab%.0s' $(seq 16)).age"
alt=$(innen 'sudo sh -c "ls /var/lib/familienwoelkchen-admin/sicherungen/*.age | xargs -n1 basename"' | grep -v '^abab')
freigaben v2.4 "$rel24"
r=$(auftrag update-sofort); echo "  Update aus dem Adminbereich: $r"
pruef $([ "$(version)" = v2.3 ] && ereignis U1_UPDATE_ZURUECKGESTELLT netz; echo $?) "ohne Bestätigung zurückgestellt und gemeldet (Firewalländerung), v2.3 läuft weiter"
ruhig
update_lauf netz; rc=$?
pruef $([ $rc = 0 ] && [ "$(version)" = v2.4 ]; echo $?) "Update v2.3 → v2.4 mit Bestätigung aus zweiter SSH-Verbindung"
pruef $(innen 'sudo nft list set inet familienwoelkchen privat6' | grep -q '64:ff9b::/96'; echo $?) "NAT64-Bereich in der Firewall gesperrt"
s=$(innen "sudo stat -c '%U:%G %a' /var/lib/familienwoelkchen-sicherungen /var/lib/familienwoelkchen-sicherungen/$alt" 2>&1 | tr '\n' ' '); echo "  Sicherungsordner und Archiv: $s"
pruef $([ "$s" = "root:fw-admin 750 root:fw-admin 640 " ] && [ "$(ziel_stand)" = "$SOLL" ]; echo $?) "vorhandene Sicherung umgezogen, Symlink nicht verfolgt"
b=$(bestand); echo "  Bestand: $b (vorher $(cat "$W/bestand"))"; d=$(dienste); echo "  nicht aktiv: ${d:-keine}"
pruef $([ "$b" = "$(cat "$W/bestand")" ] && [ -z "$d" ]; echo $?) "Bestand vollständig, alle Dienste laufen"
apparmor_pruefen "nach dem Update" 14 ;;
c)
echo "== c: Symlink-Angriffe"
s=$(angriff_k1); r=$(cat "$tmp/k1"); innen 'sudo -u fw-admin touch /var/lib/familienwoelkchen-sicherungen/x 2>/dev/null && echo SCHREIBBAR' > "$tmp/w"; echo "  Sicherung: $r; Ziel: $s"
pruef $(echo "$r" | grep -q succeeded && [ ! -s "$tmp/w" ] && [ "$s" = "$SOLL" ]; echo $?) "K-1: Symlink im Ordner von fw-admin ohne Wirkung, neuer Ordner für fw-admin nicht beschreibbar"
innen 'sudo rm -f /var/lib/familienwoelkchen-admin/sicherungen'
s=$(angriff_e1 "$rel24" 31); echo "  Ziel: $s"
pruef $([ "$s" = "$SOLL" ]; echo $?) "E-1: Installer folgt den Symlinks von fw-maild nicht"
s=$(angriff_e2); ruhig 300; b=$(bestand); echo "  Ziel: $s Bestand: $b"
pruef $(grep -q "RC=0" "$tmp/rs" && [ "$s" = "$SOLL" ] && [ "$(echo "$b" | cut -d/ -f1,2)" = "$(cut -d/ -f1,2 "$W/bestand")" ]; echo $?) "E-2: Wiederherstellung folgt den Symlinks von fw-etherpad nicht und gelingt"
echo "== c: Sicherungsschlüssel (H-1)"
a0=$(innen "sudo -u fw-admin familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"sicherung.empfaenger\",\"args\":{\"empfaenger\":\"$empf\"}}'" 2>&1); echo "  fw-admin an den Broker: $(echo "$a0" | head -c 120)"
innen 'sudo familienwoelkchen sicherungsschluessel zeigen' > "$tmp/sz"
pruef $(echo "$a0" | grep -q BROKER_OPERATION_UNBEKANNT && grep -q "$empf" "$tmp/sz"; echo $?) "Broker kennt die Operation nicht mehr, hinterlegter Schlüssel blieb erhalten"
innen 'sudo familienwoelkchen sicherungsschluessel neu </dev/null' > /dev/null 2>&1; r1=$?
innen "printf 'sicherung\nnein\n' | sudo script -qec 'familienwoelkchen sicherungsschluessel neu' /dev/null" > /dev/null 2>&1; r2=$?
innen 'sudo familienwoelkchen sicherungsschluessel zeigen' | grep -q "$empf"; r3=$?
innen "printf 'sicherung\nnotiert\n' | sudo script -qec 'familienwoelkchen sicherungsschluessel neu' /dev/null" > "$tmp/sn" 2>&1; r4=$?
tr -d '\r' < "$tmp/sn" | grep -ao 'AGE-SECRET-KEY-1[0-9A-Z]*' | head -1 > "$tmp/neu.txt"
r=$(klein); a=$(archiv); innen "sudo cat $a" > "$tmp/s.age"; age -d -i "$tmp/neu.txt" "$tmp/s.age" 2>/dev/null | tar -tf - > "$tmp/inhalt" 2>/dev/null
echo "  ohne Terminal $r1, abgebrochen $r2, alter Schlüssel gilt noch: $r3, neu: $r4; Archiv mit neuem Schlüssel: $(wc -l < "$tmp/inhalt") Einträge"
pruef $([ $r1 = 2 ] && [ $r2 != 0 ] && [ $r3 = 0 ] && [ $r4 = 0 ] && [ -s "$tmp/inhalt" ] && ereignis SICHERUNG_SCHLUESSEL_GEAENDERT; echo $?) "Schlüssel nur im Terminal mit Bestätigung, Ereignis gemeldet, Sicherung damit lesbar"
innen "printf 'sicherung\n' | sudo script -qec 'familienwoelkchen sicherungsschluessel eintragen $empf' /dev/null" > /dev/null 2>&1; r=$?
pruef $([ $r = 0 ] && innen 'sudo familienwoelkchen sicherungsschluessel zeigen' | grep -q "$empf"; echo $?) "eigener Schlüssel eingetragen" ;;
d)
echo "== d: Wiederherstellung mitten im Austausch abgeschossen (H-3)"
r=$(klein); a=$(archiv); innen "sudo cp $a /root/s.age"; b0=$(bestand)
# Nach der Sicherung ein weiteres Pad: Der Stand vor der Wiederherstellung muss zurückkommen.
innen "cd /opt/familienwoelkchen-etherpad/aktuell/src && NODE_EXTRA_CA_CERTS=/home/labor/pebble.pem node --require tsx/cjs /home/labor/pad-pruefen.cjs anlegen 1" >/dev/null 2>&1
b1=$(bestand); echo "  gesichert: $b0, live: $b1"
for k in etherpad:0.3:kill mail:0.1:kill nextcloud:1:strom; do
	set -- $(echo "$k" | tr : ' '); t0=$(jetzt)
	abbruch_setzen restore "$1" "$2" "$3"; restore /root/s.age > "$tmp/rs" 2>&1; abgebrochen; ab=$?
	sleep 20; bis 600 'innen true'; bis 600 '! innen "sudo test -e /var/lib/familienwoelkchen/wiederherstellung"'; w=$?; ruhig 900
	b=$(bestand); d=$(dienste); echo "  Abbruch bei $1 ($3): Bestand $b, nicht aktiv: ${d:-keine}"
	pruef $([ $ab = 0 ] && [ $w = 0 ] && [ "$b" = "$b1" ] && [ -z "$d" ] && ereignis WIEDERHERSTELLUNG_ABGEBROCHEN zurueckgenommen "$t0"; echo $?) "Abbruch bei $1 ($3): bisheriger Stand aller Komponenten zurück, Dienste laufen, gemeldet"
done
restore /root/s.age > "$tmp/rs" 2>&1; tail -2 "$tmp/rs" | sed 's/^/  /'; ruhig 600; b=$(bestand); d=$(dienste); echo "  Bestand: $b, nicht aktiv: ${d:-keine}"
pruef $(grep -q "RC=0" "$tmp/rs" && [ "$b" = "$b0" ] && [ -z "$d" ]; echo $?) "danach vollständige Wiederherstellung"
echo "== d: Sicherung abgeschossen (M-16)"
id=$(br job.starten '{"art":"sicherung-klein"}' | feld "d['id']")
innen 'for i in $(seq 600); do curl -sk --resolve cloud.familie.test:443:198.51.100.10 https://cloud.familie.test/status.php | grep -q "\"maintenance\":true" && break; sleep 0.1; done; sudo systemctl kill -s KILL --kill-whom=all familienwoelkchen-jobs.service'; echo "  beim Abschuss: $(web cloud.familie.test /status.php | grep -o '"maintenance":[a-z]*')"
bis 240 '[ -z "$(dienste)" ] && web cloud.familie.test /status.php | grep -q "\"maintenance\":false"'; rc=$?; d=$(dienste); echo "  nicht aktiv: ${d:-keine}; $(web cloud.familie.test /status.php | head -c 90)"
pruef $rc "nach dem Abschuss laufen alle Dienste binnen vier Minuten wieder, Nextcloud ohne Wartungsmodus"
ruhig 600; r=$(klein); echo "  nächste Sicherung: $r"; pruef $(echo "$r" | grep -q succeeded; echo $?) "nächste Sicherung gelingt" ;;
e)
echo "== e: Anmeldeschutz (M-4)"
l1=$(cat "$W/login.eins"); p1=$(cat "$W/pw.eins"); l2=$(cat "$W/login.zwei"); p2=$(cat "$W/pw.zwei")
innen 'sudo systemctl restart familienwoelkchen-maild'; sleep 5
o=$(anm imap "$l1" "'$p1'" 30 10 198.51.100.3); echo "  30 richtige IMAP-Anmeldungen: $o"
pruef $([ "$(zahl "$o" ok)" = 30 ]; echo $?) "richtige Anmeldungen werden nicht gebremst"
f=$(anm imap "$l2" falsch 40 40 198.51.100.2); echo "  40 falsche gleichzeitig: $f"
# Vorrat 20, dazu 5 je Minute; auf der emulierten VM dauert der Lauf länger.
pruef $([ "$(zahl "$f" falsch)" -le 22 ] && [ "$(zahl "$f" gebremst)" -ge 18 ] && [ "$(zahl "$f" ok)" = 0 ]; echo $?) "höchstens der Vorrat von 20 Fehlversuchen (plus Nachfüllung) von 40 gleichzeitigen geprüft"
s=$(anm smtp "$l2" falsch 5 1 198.51.100.2); o=$(anm imap "$l1" "'$p1'" 5 1 198.51.100.3); o2=$(anm smtp "$l1" "'$p1'" 2 1 198.51.100.3)
echo "  dieselbe Quelle am Mailversand: $s; bekanntes Mailprogramm von anderer Adresse: IMAP $o, Versand $o2"
pruef $([ "$(zahl "$s" ok)" = 0 ] && [ "$(zahl "$o" ok)" = 5 ] && [ "$(zahl "$o2" ok)" = 2 ]; echo $?) "Mailversand teilt die Grenze; ein bekanntes Mailprogramm kommt während des Angriffs hinein"
bis 150 'zahl "$(anm imap "$l2" "'"'"'$p2'"'"'" 1 1 198.51.100.2)" ok | grep -qx 1'; rc=$?
pruef $rc "das angegriffene Postfach ist nach kurzer Wartezeit auch von dort wieder erreichbar"
innen 'sudo systemctl stop familienwoelkchen-maild'; o=$(anm imap "$l1" "'$p1'" 1 1 198.51.100.3); innen 'sudo systemctl start familienwoelkchen-maild'; sleep 5; o2=$(anm imap "$l1" "'$p1'" 1 1 198.51.100.3)
echo "  Maildienst aus: $o, wieder an: $o2"
pruef $([ "$(zahl "$o" ok)" = 0 ] && [ "$(zahl "$o2" ok)" = 1 ]; echo $?) "ohne Anmeldeschutz keine Anmeldung, danach wieder" ;;
f)
echo "== f: Etherpad (N-12) und Systemkonten (M-9)"
innen "cd /opt/familienwoelkchen-etherpad/aktuell/src && NODE_EXTRA_CA_CERTS=/home/labor/pebble.pem node --require tsx/cjs /home/labor/pad-pruefen.cjs editor" > "$tmp/ed" 2>&1; grep -c '^OK' "$tmp/ed" | sed 's/^/  Editorprüfungen bestanden: /'; grep '^FEHLER' "$tmp/ed" | sed 's/^/  /'
pruef $(grep -q '^OK' "$tmp/ed" && ! grep -q '^FEHLER' "$tmp/ed"; echo $?) "Editor mit dem verkleinerten Bündel: Anlegen, zwei Editoren, Nur-Lesen, Grenzen"
sleep 5; EDB=/srv/etherpad/daten/etherpad.db
n0=$(sql $EDB "select count(*) from store where key like 'globalAuthor:%'")
for p in $(sql $EDB "select key from store where key like 'pad:%' and key not like 'pad:%:%'" | tr '|' ' '); do br etherpad.aktion "{\"aktion\":\"loeschen\",\"name\":\"${p#pad:}\"}" > /dev/null; done
sleep 5; n1=$(sql $EDB "select count(*) from store where key like 'globalAuthor:%' or key like 'token2author:%'"); echo "  Autoren vorher $n0, Reste nach dem Löschen aller Pads $n1"
pruef $([ "$n0" -gt 0 ] && [ "$n1" = 0 ]; echo $?) "mit den Pads verschwinden die Autorenbezüge"
r=$(auftrag etherpad-abwahl); innen 'sudo find /var/lib/familienwoelkchen-etherpad /srv/etherpad -mindepth 1 2>/dev/null' > "$tmp/er"; echo "  Abwahl: $r; Reste: $(tr '\n' ' ' < "$tmp/er")"
pruef $(echo "$r" | grep -q succeeded && [ ! -s "$tmp/er" ]; echo $?) "Abwahl hinterlässt keine Schlüssel, Konfiguration oder Daten"
innen 'sudo familienwoelkchen integritaet' > "$tmp/i" 2>&1; pruef $(grep -q 'Keine Auffälligkeiten' "$tmp/i"; echo $?) "Integritätsprüfung nach der Abwahl ohne Befund"
r=$(auftrag etherpad-anwahl); echo "  Wiederwahl: $r"; innen 'sudo familienwoelkchen integritaet' > "$tmp/i" 2>&1; grep -v '^{' "$tmp/i" | head -5 | sed 's/^/  /'
pruef $(echo "$r" | grep -q succeeded && grep -q 'Keine Auffälligkeiten' "$tmp/i" && [ "$(code pad.familie.test /)" = 200 ]; echo $?) "Wiederwahl: Etherpad läuft, kein Fehlalarm"
innen 'sudo useradd -M -s /usr/sbin/nologin fremdkonto; sudo familienwoelkchen integritaet' > "$tmp/i" 2>&1; grep -v '^{' "$tmp/i" | head -4 | sed 's/^/  /'
pruef $(! grep -q 'Keine Auffälligkeiten' "$tmp/i"; echo $?) "fremdes Systemkonto wird gemeldet"
innen 'sudo userdel fremdkonto; sudo familienwoelkchen integritaet >/dev/null 2>&1' ;;
g)
echo "== g: Update v2.4 → v2.5 mit Abbrüchen (H-2)"
innen "cd /opt/familienwoelkchen-etherpad/aktuell/src && NODE_EXTRA_CA_CERTS=/home/labor/pebble.pem node --require tsx/cjs /home/labor/pad-pruefen.cjs anlegen 2" >/dev/null 2>&1
b0=$(bestand); echo "  Bestand vorher: $b0"; freigaben v2.5 "$rel25"
for k in installation:12:strom installation:4:kill sichern:0:kill; do
	set -- $(echo "$k" | tr : ' '); t0=$(jetzt)
	abbruch_setzen update "$1" "$2" "$3"; br job.starten '{"art":"update-sofort"}' > /dev/null
	abgebrochen; ab=$?
	sleep 90; bis 600 '! innen "sudo grep -hs phase /var/lib/familienwoelkchen/checkpoint/*/checkpoint.json" | grep -q "\"\(sichern\|installation\|ruecknahme\)\""'; w=$?; ruhig 900
	v=$(version); b=$(bestand); d=$(dienste); echo "  Abbruch in Phase $1 ($3): Version $v, Bestand $b, nicht aktiv: ${d:-keine}"
	innen 'sudo familienwoelkchen integritaet' > "$tmp/i" 2>&1
	pruef $([ $ab = 0 ] && [ $w = 0 ] && [ "$v" = v2.4 ] && [ "$b" = "$b0" ] && [ -z "$d" ] && grep -q 'Keine Auffälligkeiten' "$tmp/i"; echo $?) "Abbruch in Phase $1 ($3): v2.4 vollständig zurück, Dienste und Bestand unverändert"
done
update_lauf; rc=$?; b=$(bestand); d=$(dienste); echo "  Bestand: $b, nicht aktiv: ${d:-keine}"
pruef $([ $rc = 0 ] && [ "$(version)" = v2.5 ] && [ "$b" = "$b0" ] && [ -z "$d" ]; echo $?) "danach Update v2.4 → v2.5 ohne SSH-Bestätigung"
apparmor_pruefen "nach allen Abbrüchen" 14 ;;
x)
echo "== x: Installation v2.4 (arm64, emuliert) ohne Nextcloud"
aussen 'sudo sh /home/labor/zone-v20.sh lernen' > /dev/null
rc=$(installieren arm64 3072 24 "$rel24" 1 --komponenten etherpad,lernspiele,dnsfilter)
pruef $([ "$rc" = 0 ] && [ "$(version)" = v2.4 ]; echo $?) "Installation v2.4 auf arm64: Exitcode 0"
[ "$rc" = 0 ] || { innen 'grep -a -v "^{" /home/labor/install-1.log | tail -20'; exit 1; }
"$V" scp "$z" "$W/k.txt" vm:/home/labor/k.txt; innen 'sudo install -m 600 /home/labor/k.txt /root/k.txt; rm /home/labor/k.txt'
innen "printf 'sicherung\n' | sudo script -qec 'familienwoelkchen sicherungsschluessel eintragen $empf' /dev/null" > /dev/null 2>&1
postfach
innen "cd /opt/familienwoelkchen-etherpad/aktuell/src && NODE_EXTRA_CA_CERTS=/home/labor/pebble.pem node --require tsx/cjs /home/labor/pad-pruefen.cjs anlegen 2" 2>&1 | tail -1 | sed 's/^/  /'
bestand > "$W/bestand"; dienste_laufend > "$W/dienste"; apparmor_pruefen "arm64" 14 ;;
*) echo "unbekannter Teil $t" >&2; exit 2 ;;
esac; done
echo
echo "Abnahme v2.4 (Teile $teile): $anzahl Prüfungen, $fails Fehler"
[ $fails = 0 ]
