#!/bin/sh
# v2.2-Abnahme auf lokalen Labor-VMs mit Testbuilds (kein Produktcode, nichts
# wird veröffentlicht). Voraussetzung und Aufbau: docs/v2.2/labor/README.md.
# Aufruf: abnahme.sh FREIGABE_V2.1 FREIGABE_V2.2 FREIGABE_V2.3 [a|b]
#   Teil A (amd64, KVM): v2.1 mit allen Komponenten; Fehlerbilder vor dem
#           Update (XMPP aus dem eigenen VPN gesperrt, kein Startseitenlink
#           auf die Tor-Freigaben); Update auf v2.2 ohne SSH-Bestätigung;
#           XMPP aus dem VPN, Tor-Link (auch nach Ab- und Wiederwahl),
#           Notfallbefehl auf der Anmeldeseite, diagnose xmpp; kleine
#           Sicherung mit Daten für Teil B.
#   Teil B (arm64, emuliert): frische Installation v2.2 mit allen
#           Komponenten auf ARM; Programm und Etherpad für arm64, Etherpad
#           mit nativem Speicher, XMPP aus dem VPN, Nextcloud; Wiederherstellung
#           der amd64-Sicherung aus Teil A; Update v2.2 → v2.3 auf ARM.
# Uhrzeiten und Fristen werden nicht abgewartet (PROZESS.md 22.4).
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$here/../../..
V=$root/docs/s1/labor/vm.sh
S2=$root/docs/s2/labor
S3=$root/docs/s3/labor
S5=$root/docs/s5/labor
L6=$root/docs/s6/labor
L17=$root/docs/v1.7/labor
L20=$root/docs/v2.0/labor
L=${FW_LABOR:-$HOME/.cache/fw-labor}
# age und age-keygen aus dem Modul des Repositorys (wie im v1.8-Labor).
PATH=$L/bin:$PATH
rel21=$1; rel22=$2; rel23=$3; teile=${4:-ab}
n=s1-netz
z=v22-ziel
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
fails=0; anzahl=0
pruef() { anzahl=$((anzahl+1)); if [ "$1" = 0 ]; then echo "OK      $2"; else echo "FEHLER  $2"; fails=$((fails+1)); fi; }
innen() { "$V" ssh "$z" "$@"; }
aussen() { "$V" ssh "$n" "$@"; }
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
update_lauf() {
	timeout 7200 "$V" ssh "$z" "sudo script -qec 'familienwoelkchen update' /dev/null" > "$tmp/u" 2>&1; rc=$?
	grep -aE 'abgeschlossen|FamilienWölkchen:|Debian-Updates:|Nextcloud:|einmal neu|Firewall|SSH|netz-bestaetigen' "$tmp/u" | sed 's/^/  /'
	if [ $rc != 0 ]; then
		echo "  Update endete mit $rc; letzte Zeilen:"
		sed 's/\x1b\[[0-9;]*[A-Za-z]//g' "$tmp/u" | tr '\r' '\n' | grep -av '░\|█\|^\s*$' | tail -15 | sed 's/^/    /'
		innen 'systemctl --failed --no-legend' | sed 's/^/    /'
	fi
	# Nach dem Update startet der Server einmal neu (Debian-Updates).
	sleep 90
	bis 1800 'innen true && ! innen "pgrep -f \"[f]amilienwoelkchen jobs-ausfuehren\"" | grep -q . && innen "systemctl is-system-running --wait" | grep -q running'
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
}
# ARCH VM_RAM DISK_GIB FREIGABE LAUFNR [Installer-Optionen]; gibt nur den
# Exitcode auf stdout aus, alles andere auf stderr.
installieren() {
	arch=$1; ram=$2; disk=$3; rel=$4; nr=$5; shift 5
	if [ "$nr" = 1 ]; then "$V" rm "$z" 2>/dev/null; FW_LABOR_ARCH=$arch "$V" start "$z" "$ram" 2282 "$disk" 198.51.100.10 | tail -1 >&2; fi
	FW_LABOR_PROFIL=$prof "$S3/installieren.sh" "$z" "$rel" "$nr" -- --domain familie.test --ipv6 nein "$@" | tail -1 >&2
	[ "$nr" = 1 ] && hilfen >&2
	innen "cat /home/labor/install-$nr.log.rc"
}
occ() { innen "sudo sh /home/labor/occ $*"; }
ns() { g=$1; shift; aussen "sudo ip netns exec $g $*"; }
geraet() {
	aussen "sudo sh /home/labor/geraet.sh ab $1" >/dev/null 2>&1
	pub=$(aussen "umask 077; wg genkey > /home/labor/$1.key; wg pubkey < /home/labor/$1.key")
	vs anlegen "{\"name\":\"Labor $1\",\"public_key\":\"$pub\",\"ablauf\":0}" > "$tmp/$1.json"
	python3 -c "import json; d=json.load(open('$tmp/$1.json'))['daten']; open('$tmp/$1.conf','w').write(d['konfig'])"
	"$V" scp "$n" "$tmp/$1.conf" "vm:/home/labor/$1.conf"
	aussen "sudo sh -c 'sed -i \"s|<PRIVATER_SCHLUESSEL>|\$(cat /home/labor/$1.key)|\" /home/labor/$1.conf; sh /home/labor/geraet.sh auf $1 /home/labor/$1.conf'" >/dev/null
	bis 120 "ns $1 'curl -s -m 8 --cacert /home/labor/pebble.pem --resolve familie.test:443:198.51.100.10 https://familie.test/' | grep -q ."
}
# XMPP-Gegenstelle (docs/v2.0/labor/xmpp-labor.py): von außen oder aus dem
# Netznamensraum eines VPN-Testgeräts.
xc() { aussen "timeout 90 python3 -I /home/labor/xmpp-labor.py $*" 2>/dev/null | tail -1; }
xcvpn() { g=$1; shift; aussen "sudo ip netns exec $g timeout 90 python3 -I /home/labor/xmpp-labor.py $*" 2>/dev/null | tail -1; }
ok_json() { python3 -c "import json,sys; sys.exit(0 if json.load(sys.stdin).get('ok') else 1)" 2>/dev/null; }
pw_aus() { python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print(d['zugang']['passwort'])"; }
tcp_vpn() { aussen "sudo ip netns exec $1 timeout 8 bash -c '</dev/tcp/198.51.100.10/$2'" >/dev/null 2>&1; }
torlink() { web familie.test / | grep -c 'https://tor.familie.test/'; }
pads() { br etherpad.status | feld "d['uebersicht']['pads']" 2>/dev/null; }
pad() { innen "cd /opt/familienwoelkchen-etherpad/aktuell/src && NODE_EXTRA_CA_CERTS=/home/labor/pebble.pem node --require tsx/cjs /home/labor/pad-pruefen.cjs $*"; }
elf() { innen "sudo od -An -tx1 -j18 -N2 \$(sudo sh -c 'readlink -f \$(command -v $1)')" | tr -d ' \n'; }
# Betreiberschritt nach einer Wiederherstellung mit anderem Gerätenetz
# („jetzt sudo familienwoelkchen install ausführen“), mit Bestätigung aus
# einer zweiten SSH-Verbindung; gibt den Exitcode aus.
netz_uebernehmen() {
	innen "rm -f /home/labor/netz.log /home/labor/netz.log.rc; sudo sh -c '(familienwoelkchen install --nicht-interaktiv > /home/labor/netz.log 2>&1; echo \$? > /home/labor/netz.log.rc) </dev/null >/dev/null 2>&1 &'"
	bestaetigt=0; ende=$(($(date +%s) + 3600))
	while [ "$(date +%s)" -lt $ende ]; do
		sleep 5
		innen 'test -f /home/labor/netz.log.rc' 2>/dev/null && break
		if [ $bestaetigt = 0 ] && innen 'grep -q ssh-bestaetigen /home/labor/netz.log' 2>/dev/null; then
			sleep 2; innen 'sudo familienwoelkchen install --ssh-bestaetigen' >/dev/null && bestaetigt=1
		fi
	done
	echo "  Bestätigung aus zweiter SSH-Verbindung: $([ $bestaetigt = 1 ] && echo ja || echo nein)" >&2
	innen 'cat /home/labor/netz.log.rc 2>/dev/null'
}

mkdir -p "$L/v22"
prof=$L/v22/testlabor.json
"$L17/labor-profil-v17.sh" "$n" "$prof" >/dev/null
python3 -c "import json; print(json.load(open('$prof'))['zertifikat_ca_pem'])" > "$tmp/pebble.pem"
"$V" scp "$n" "$tmp/pebble.pem" vm:/home/labor/pebble.pem
for f in "$L20/zone-v20.sh" "$L20/xmpp-labor.py" "$L6/geraet.sh"; do "$V" scp "$n" "$f" "vm:/home/labor/$(basename "$f")"; done
aussen 'dpkg -s wireguard-tools python3-slixmpp >/dev/null 2>&1 || sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -q wireguard-tools python3-slixmpp >/dev/null 2>&1'
alle=nextcloud,etherpad,lernspiele,dnsfilter,tor,torfreigaben,xmpp

case $teile in *a*)
echo "== A: Installation v2.1 (amd64) mit allen Komponenten"
aussen 'sudo sh /home/labor/zone-v20.sh lernen tor xmpp' > /dev/null
rc=$(installieren amd64 4096 30 "$rel21" 1 --komponenten $alle --nextcloud-gb 5)
pruef $([ "$rc" = 0 ] && [ "$(version)" = v2.1 ]; echo $?) "Installation v2.1 mit allen Komponenten: Exitcode 0"
[ "$rc" = 0 ] || { innen 'grep -a -v "^{" /home/labor/install-1.log | tail -20'; echo "Abnahme v2.2: abgebrochen (Installation A)"; exit 1; }

echo "== A: Fehlerbilder in v2.1"
pa=$(br xmpp.konto.anlegen '{"name":"anna"}' | pw_aus)
xc anmelden anna@xmpp.familie.test "'$pa'" | ok_json; a0=$?
geraet a
tcp_vpn a 5222; v0=$?
echo "  Anmeldung von außen: $([ $a0 = 0 ] && echo ja || echo nein), 5222 aus dem VPN erreichbar: $([ $v0 = 0 ] && echo ja || echo nein), Tor-Link auf der Startseite: $(torlink)"
pruef $([ $a0 = 0 ] && [ $v0 != 0 ] && [ "$(torlink)" = 0 ]; echo $?) "v2.1: XMPP von außen ja, aus dem eigenen VPN gesperrt; Startseite ohne Tor-Freigaben"

echo "== A: Update v2.1 → v2.2 ohne SSH-Bestätigung"
freigaben v2.2 "$rel22"
t0=$(jetzt); s0=$(date +%s)
update_lauf; rc=$?
echo "  Dauer des Updates: $(( $(date +%s) - s0 )) s"
pruef $([ $rc = 0 ] && [ "$(version)" = v2.2 ] && ! grep -aq 'netz-bestaetigen' "$tmp/u"; echo $?) "Update v2.1 → v2.2 läuft ohne SSH-Bestätigung durch"
aussen "sudo sh /home/labor/geraet.sh auf a /home/labor/a.conf" > /dev/null 2>&1
bis 120 "ns a 'curl -s -m 8 --cacert /home/labor/pebble.pem --resolve familie.test:443:198.51.100.10 https://familie.test/' | grep -q ."

echo "== A: XMPP aus dem eigenen VPN"
innen 'sudo nft list chain inet familienwoelkchen vpn_ein' | grep -a 'komponenten_tcp' | sed 's/^ */  /'
xcvpn a anmelden anna@xmpp.familie.test "'$pa'" | ok_json; v1=$?
xcvpn a anmelden anna@xmpp.familie.test "'$pa'" 5223 | ok_json; v2=$?
tcp_vpn a 5269; v3=$?
echo "  aus dem VPN: 5222 $([ $v1 = 0 ] && echo ok || echo fehler), 5223 $([ $v2 = 0 ] && echo ok || echo fehler), 5269 erreichbar: $([ $v3 = 0 ] && echo ja || echo nein)"
pruef $([ $v1 = 0 ] && [ $v2 = 0 ]; echo $?) "XMPP-Anmeldung aus dem eigenen VPN über 5222 (STARTTLS) und 5223 (TLS)"
xc anmelden anna@xmpp.familie.test "'$pa'" | ok_json
pruef $? "XMPP-Anmeldung von außen weiterhin"
tcp_vpn a 25; s25=$?; tcp_vpn a 8443; s84=$?
pruef $([ $s25 != 0 ] && [ $s84 != 0 ]; echo $?) "aus dem VPN bleiben andere Ports zu (25, 8443)"

echo "== A: Tor-Freigaben auf der Startseite"
pruef $([ "$(torlink)" = 1 ]; echo $?) "nach dem Update verweist die Startseite auf tor.familie.test"
r=$(auftrag tordateien-abwahl); l1=$(torlink); echo "  tordateien-abwahl: $r, Link: $l1"
r2=$(auftrag tordateien-anwahl); l2=$(torlink); echo "  tordateien-anwahl: $r2, Link: $l2"
pruef $(echo "$r" | grep -q succeeded && [ "$l1" = 0 ] && echo "$r2" | grep -q succeeded && [ "$l2" = 1 ]; echo $?) "Abwahl entfernt den Link, nachträgliche Wahl setzt ihn wieder"

echo "== A: Befehlsempfehlungen"
for h in admin tor vpn mail; do printf '%s ' "$h:$(web $h.familie.test / -L | grep -o 'account-reset [a-z-]*' | head -1 | cut -d' ' -f2)"; done > "$tmp/ar"; echo "  Anmeldeseiten: $(cat "$tmp/ar")"
pruef $(grep -q 'admin:admin tor:tor vpn:vpn mail:mail' "$tmp/ar"; echo $?) "Anmeldeseiten empfehlen account-reset mit dem richtigen Zugang"
# Prosody protokolliert erst ab Warnungen; die Zuordnung nach Kennung prüft
# eine Testzeile unter „prosody“ (und eine fremde unter „caddy“).
innen "sudo script -qec 'timeout 15 familienwoelkchen diagnose xmpp' /dev/null" > "$tmp/dx" 2>&1 &
sleep 6; innen "logger -t prosody 'fw-labor: Zeile von Prosody'; logger -t caddy 'fw-labor: Zeile von Caddy'"; wait
innen "sudo script -qec 'familienwoelkchen diagnose familienwoelkchen-xmpp' /dev/null" > "$tmp/dy" 2>&1
grep -a 'fw-labor\|Unbekannter' "$tmp/dx" "$tmp/dy" | sed 's/^/  /'
pruef $(grep -aq 'prosody: fw-labor: Zeile von Prosody' "$tmp/dx" && ! grep -aq 'Zeile von Caddy' "$tmp/dx" && grep -aq 'Unbekannter Dienst' "$tmp/dy"; echo $?) "diagnose xmpp zeigt Zeilen von Prosody (und nur diese), alter Name abgelehnt"

echo "== A: Daten für die Wiederherstellung auf ARM"
did=$(ms domain.anlegen '{"name":"familie.test"}' | feld "d['id']" 2>/dev/null)
[ -n "$did" ] || did=$(ms uebersicht | feld "[x['id'] for x in d['domains'] if x['name']=='familie.test'][0]")
aid=$(ms alias.anlegen "{\"domain_id\":$did,\"lokalteil\":\"umzug\"}" | feld "d['id']")
ms postfach.anlegen "{\"alias_id\":$aid,\"kontingent\":10000000,\"grenze\":10}" > /dev/null
pad anlegen 2 > /dev/null 2>&1; p0=$(pads)
innen 'cd / && sudo -u fw-nextcloud env OC_PASS=labor-nextcloud-passwort-v22 NEXTCLOUD_CONFIG_DIR=/var/lib/familienwoelkchen-nextcloud/config /usr/bin/php8.4 -d sys_temp_dir=/srv/nextcloud/tmp -d apc.enable_cli=1 /opt/familienwoelkchen-nextcloud/aktuell/occ --no-interaction user:add --password-from-env labornc' > /dev/null 2>&1
ap=$(occ user:auth-tokens:add labornc | tail -1)
aussen 'head -c 1000000 /dev/urandom > /tmp/umzug.bin; sha256sum /tmp/umzug.bin | cut -c1-16' > "$L/v22/umzug.sha"
c1=$(web cloud.familie.test /remote.php/dav/files/labornc/umzug.bin "-o /dev/null -w '%{http_code}' -u labornc:$ap -T /tmp/umzug.bin")
printf '%s\n' "$ap" > "$L/v22/umzug.ap"; echo "$p0" > "$L/v22/umzug.pads"
echo "  Pads: $p0, WebDAV PUT: $c1"
age-keygen -pq=false -o "$L/v22/k.txt" 2>/dev/null; empf=$(age-keygen -y "$L/v22/k.txt")
br sicherung.empfaenger "{\"empfaenger\":\"$empf\"}" >/dev/null
r=$(auftrag sicherung-klein); echo "  sicherung-klein: $r"
innen 'sudo sh -c "cat \$(ls -t /var/lib/familienwoelkchen-admin/sicherungen/*.age | head -1)"' > "$L/v22/s.age"
age -d -i "$L/v22/k.txt" "$L/v22/s.age" | tar -t > "$tmp/inhalt"
cut -d/ -f1 "$tmp/inhalt" | sort -u | tr '\n' ' ' | sed 's/^/  Inhalt: /'; echo
pruef $(echo "$r" | grep -q '^succeeded' && [ "$c1" = 201 ] && [ "${p0:-0}" -ge 2 ] && grep -q '^etherpad/' "$tmp/inhalt" && grep -q '^nextcloud/' "$tmp/inhalt" && grep -q '^mail/' "$tmp/inhalt" && grep -q '^vpn/' "$tmp/inhalt"; echo $?) "kleine Sicherung auf amd64 mit Etherpad, Nextcloud, Mail und VPN"
a=$(ausfall_seit "$t0"); echo "  DIENST_AUSGEFALLEN seit dem Update: ${a:-keine}"
pruef $([ -z "$a" ]; echo $?) "keine Ausfallmeldung seit dem Update"
apparmor_pruefen "Teil A nach dem Update" 14
aussen 'sudo sh /home/labor/geraet.sh ab a' >/dev/null 2>&1
;; esac

case $teile in *b*)
echo "== B: Frische Installation v2.2 auf arm64 (emuliert)"
aussen 'sudo sh /home/labor/zone-v20.sh lernen tor xmpp' > /dev/null
s0=$(date +%s)
rc=$(installieren arm64 4096 30 "$rel22" 1 --komponenten $alle --nextcloud-gb 5)
echo "  Dauer der Installation: $(( $(date +%s) - s0 )) s"
innen 'grep -a "stimmen mit dem Startskript" /home/labor/install-1.log' | sed 's/^/  /'
pruef $([ "$rc" = 0 ] && [ "$(version)" = v2.2 ]; echo $?) "Installation v2.2 mit allen Komponenten auf arm64: Exitcode 0"
[ "$rc" = 0 ] || { innen 'grep -a -v "^{" /home/labor/install-1.log | tail -20'; echo "Abnahme v2.2: abgebrochen (Installation B)"; exit 1; }
t0=$(jetzt)
m=$(innen 'uname -m'); e1=$(elf familienwoelkchen); e2=$(elf node)
echo "  uname -m: $m, ELF-Maschine Programm: $e1, Node: $e2"
pruef $([ "$m" = aarch64 ] && [ "$e1" = b700 ] && [ "$e2" = b700 ] && innen 'grep -aq "für arm64 stimmen" /home/labor/install-1.log'; echo $?) "Startskript wählt arm64; Programm und Node.js sind ARM-Programme"
innen 'ls /opt/familienwoelkchen-etherpad/aktuell/node_modules/.pnpm | grep -E "rusty-store-kv-linux|@esbuild\+linux"' | sed 's/^/  /' > "$tmp/nat"; cat "$tmp/nat"
pad anlegen 1 > /dev/null 2>&1
pb=$(pads); echo "  Pads nach dem Anlegen: $pb"
pruef $(grep -q 'rusty-store-kv-linux-arm64-gnu' "$tmp/nat" && ! grep -q 'x64' "$tmp/nat" && [ "${pb:-0}" -ge 1 ]; echo $?) "Etherpad mit nativem Speicher für arm64 (ohne x64-Pakete) legt Pads an"
web cloud.familie.test /status.php > "$tmp/ncs"; echo "  status.php: $(cat "$tmp/ncs")"
pruef $(grep -q '"installed":true' "$tmp/ncs"; echo $?) "Nextcloud läuft auf arm64"
pb2=$(br xmpp.konto.anlegen '{"name":"bert"}' | pw_aus)
geraet b
xcvpn b anmelden bert@xmpp.familie.test "'$pb2'" | ok_json; v1=$?
xc anmelden bert@xmpp.familie.test "'$pb2'" 5223 | ok_json; v2=$?
pruef $([ $v1 = 0 ] && [ $v2 = 0 ]; echo $?) "XMPP auf arm64: Anmeldung aus dem eigenen VPN und von außen"
pruef $([ "$(torlink)" = 1 ] && [ "$(code lernen.familie.test /)" = 200 ]; echo $?) "Startseite verweist auf die Tor-Freigaben; Lernspiele erreichbar"
apparmor_pruefen "Teil B arm64" 14

echo "== B: Wiederherstellung der amd64-Sicherung auf arm64"
"$V" scp "$z" "$L/v22/s.age" vm:/home/labor/s.age; "$V" scp "$z" "$L/v22/k.txt" vm:/home/labor/k.txt
innen "(grep -h AGE-SECRET-KEY /home/labor/k.txt; sleep 2; echo wiederherstellen) | sudo script -qec 'familienwoelkchen restore --archiv /home/labor/s.age' /dev/null" > "$tmp/rs" 2>&1; rc=$?
innen 'shred -u /home/labor/k.txt'
tr -d '\r' < "$tmp/rs" | grep -v "AGE-SECRET" | tail -4 | sed 's/^/  /'
pruef $([ $rc = 0 ]; echo $?) "Wiederherstellung der amd64-Sicherung auf arm64: Exitcode 0"
bis 900 "[ \"\$(pads)\" = \"$(cat "$L/v22/umzug.pads")\" ]"
ap=$(cat "$L/v22/umzug.ap")
web cloud.familie.test /remote.php/dav/files/labornc/umzug.bin "-u labornc:$ap" | sha256sum | cut -c1-16 > "$tmp/n1"
ms uebersicht > "$tmp/mu"
vs geraete > "$tmp/vl"
echo "  Pads: $(pads) (vorher $(cat "$L/v22/umzug.pads")), Nextcloud-Datei gleich: $(cmp -s "$tmp/n1" "$L/v22/umzug.sha" && echo ja || echo nein), Postfach umzug@: $(grep -c '"umzug@familie.test"' "$tmp/mu"), Gerät „Labor a“: $(grep -c 'Labor a' "$tmp/vl")"
pruef $([ "$(pads)" = "$(cat "$L/v22/umzug.pads")" ] && cmp -s "$tmp/n1" "$L/v22/umzug.sha" && grep -q '"umzug@familie.test"' "$tmp/mu" && grep -q 'Labor a' "$tmp/vl"; echo $?) "Pads, Nextcloud-Datei (mit App-Passwort), Postfach und VPN-Gerät aus der amd64-Sicherung da"
a=$(ausfall_seit "$t0"); echo "  DIENST_AUSGEFALLEN seit der Installation: ${a:-keine}"
pruef $([ -z "$a" ]; echo $?) "Wiederherstellung ohne Ausfallmeldung (läuft als Auftrag „restore“)"
if grep -aq 'anderes Gerätenetz' "$tmp/rs"; then
	echo "== B: Gerätenetz der Sicherung übernehmen (Betreiberschritt)"
	rc=$(netz_uebernehmen)
	innen 'grep -a -v "^{" /home/labor/netz.log | tail -3' | sed 's/^/  /'
	pruef $([ "$rc" = 0 ]; echo $?) "sudo familienwoelkchen install übernimmt das Gerätenetz der Sicherung (Exitcode $rc)"
fi
apparmor_pruefen "nach der Wiederherstellung" 14
geraet c

echo "== B: Update v2.2 → v2.3 auf arm64"
freigaben v2.3 "$rel23"
t1=$(jetzt); s0=$(date +%s)
update_lauf; rc=$?
echo "  Dauer des Updates: $(( $(date +%s) - s0 )) s"
pruef $([ $rc = 0 ] && [ "$(version)" = v2.3 ] && [ "$(elf familienwoelkchen)" = b700 ]; echo $?) "Update v2.2 → v2.3 auf arm64 (signiertes release-arm64.json) läuft durch"
aussen "sudo sh /home/labor/geraet.sh auf c /home/labor/c.conf" > /dev/null 2>&1
bis 120 "ns c 'curl -s -m 8 --cacert /home/labor/pebble.pem --resolve familie.test:443:198.51.100.10 https://familie.test/' | grep -q ."
xcvpn c anmelden bert@xmpp.familie.test "'$pb2'" | ok_json
pruef $? "nach dem Update: XMPP aus dem VPN (neues Gerät nach der Wiederherstellung)"
pruef $([ "$(pads)" -ge 1 ] && grep -q '"installed":true' "$tmp/ncs"; echo $?) "nach dem Update: Etherpad und Nextcloud"
a=$(ausfall_seit "$t0"); echo "  DIENST_AUSGEFALLEN seit der Installation: ${a:-keine}"
pruef $([ -z "$a" ]; echo $?) "keine Ausfallmeldung"
apparmor_pruefen "nach dem Update auf arm64" 14
for g in b c; do aussen "sudo sh /home/labor/geraet.sh ab $g" >/dev/null 2>&1; done
;; esac

echo
echo "Abnahme v2.2: $anzahl Prüfungen, $fails Fehler"
[ $fails = 0 ]
