#!/bin/sh
# v2.1-Abnahme auf lokalen Labor-VMs mit Testbuilds (kein Produktcode, nichts
# wird veröffentlicht). Voraussetzung und Aufbau: docs/v2.1/labor/README.md.
# Aufruf: abnahme.sh FREIGABE_V2.0 FREIGABE_V2.1 [a|b|c]
#   Teil A: Grenzinstallation v2.1 auf 25 GB mit allen Komponenten und der
#           größten Nextcloud; Plattenplan, 500-MB-Speicherbereiche, Nextcloud
#           ohne Netz, Proxy-Schlüssel (F-11), Firewall-Sets nach jedem Laden
#           (F-10), größte Tor-Freigabe (F-03), gedrosselter Upload über
#           HTTP (F-04).
#   Teil B: 2 GB RAM ohne Nextcloud: Messlauf, Paketupdate mit maskierten
#           Nextcloud-Diensten, Wahl trotz knappem Platz, Nextcloud
#           nachträglich wählen und abwählen.
#   Teil C: Grenzinstallation v2.0 auf 25 GB mit allen Komponenten, Update auf
#           v2.1 ohne SSH-Bestätigung: Speicherbereiche auf 500 MB verkleinert,
#           Grenze für neue Postfachzugänge (F-05).
# Uhrzeiten und Fristen werden nicht abgewartet (PROZESS.md 22.4).
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$here/../../..
V=$root/docs/s1/labor/vm.sh
S2=$root/docs/s2/labor
S3=$root/docs/s3/labor
L6=$root/docs/s6/labor
L17=$root/docs/v1.7/labor
L20=$root/docs/v2.0/labor
L=${FW_LABOR:-$HOME/.cache/fw-labor}
rel20=$1; rel21=$2; teile=${3:-abc}
z=v21-ziel; n=s1-netz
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
web() { h=$1; p=$2; shift 2; aussen "curl -s -m 30 --cacert /home/labor/pebble.pem --resolve $h:443:198.51.100.10 $* 'https://$h$p'"; }
code() { web "$1" "$2" "-o /dev/null -w '%{http_code}'"; }
jetzt() { innen 'date +%s'; }
ausfall_seit() { br ereignisse.liste | python3 -c "import json,sys; print(' '.join(sorted(r.get('param','') for r in json.load(sys.stdin)['daten'] if r['code']=='DIENST_AUSGEFALLEN' and r['letztes']>=$1)))"; }
ereignis_offen() { br ereignisse.liste | python3 -c "import json,sys; sys.exit(0 if any(r['code']=='$1' and not r.get('behoben') and ('${2:-}'=='' or r.get('param')=='${2:-}') for r in json.load(sys.stdin)['daten']) else 1)"; }
auftrag() {
	id=$(br job.starten "{\"art\":\"$1\"}" | feld "d['id']")
	warte_auftrag "$id"
}
warte_auftrag() {
	bis 1500 "br job.status '{\"id\":$1}' | python3 -c \"import json,sys; sys.exit(0 if json.load(sys.stdin)['daten']['zustand'] in ('succeeded','failed','cancelled','rolled_back') else 1)\""
	br job.status "{\"id\":$1}" | feld "d['zustand'], d.get('fehlercode') or '-'"
}
update_lauf() {
	timeout 1700 "$V" ssh "$z" "sudo script -qec 'familienwoelkchen update' /dev/null" > "$tmp/u" 2>&1; rc=$?
	grep -aE 'abgeschlossen|FamilienWölkchen:|Debian-Updates:|Nextcloud:|einmal neu|Firewall|SSH|verkleinert|Speicherbereich' "$tmp/u" | sed 's/^/  /'
	if [ $rc != 0 ]; then
		echo "  Update endete mit $rc; letzte Zeilen:"
		sed 's/\x1b\[[0-9;]*[A-Za-z]//g' "$tmp/u" | tr '\r' '\n' | grep -av '░\|█\|^\s*$' | tail -15 | sed 's/^/    /'
		innen 'systemctl --failed --no-legend' | sed 's/^/    /'
	fi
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
	bis 600 '! innen "pgrep -f \"[f]amilienwoelkchen jobs-ausfuehren\"" | grep -q .'
	sleep 3
}
hilfen() {
	sed 's|^pfad = {|pfad = {"mail": "/run/familienwoelkchen-maild/mail.sock", "lernen": "/run/familienwoelkchen-lernen/rpc.sock", |' "$L6/sock.py" > "$tmp/sock.py"
	"$V" scp "$z" "$tmp/sock.py" vm:/home/labor/sock.py
	"$V" scp "$z" "$S3/profil-setzen.py" vm:/home/labor/profil-setzen.py
	"$V" scp "$z" "$tmp/pebble.pem" vm:/home/labor/pebble.pem
	"$V" scp "$z" "$L/v21/torfreigabe" vm:/home/labor/torfreigabe
	# /home/labor ist für fw-tordateien nicht lesbar.
	innen 'sudo install -m 0755 /home/labor/torfreigabe /usr/local/bin/fw-labor-torfreigabe'
	printf '#!/bin/sh\ncd / && exec sudo -u fw-nextcloud env NEXTCLOUD_CONFIG_DIR=/var/lib/familienwoelkchen-nextcloud/config /usr/bin/php8.4 -d sys_temp_dir=/srv/nextcloud/tmp -d apc.enable_cli=1 /opt/familienwoelkchen-nextcloud/aktuell/occ --no-interaction --no-ansi "$@"\n' > "$tmp/occ"
	"$V" scp "$z" "$tmp/occ" vm:/home/labor/occ
}
# VM_RAM DISK_GIB FREIGABE LAUFNR [Installer-Optionen]; gibt nur den Exitcode
# auf stdout aus, alles andere auf stderr.
installieren() {
	ram=$1; disk=$2; rel=$3; nr=$4; shift 4
	if [ "$nr" = 1 ]; then "$V" rm "$z" 2>/dev/null; "$V" start "$z" "$ram" 2280 "$disk" 198.51.100.10 | tail -1 >&2; fi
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
}
peers() { innen 'sudo nft -j list set inet familienwoelkchen vpn_peer4' | python3 -c "import json,sys; print(sum(len(x['set'].get('elem',[])) for x in json.load(sys.stdin)['nftables'] if 'set' in x))" 2>/dev/null || echo 0; }
volgroessen() { innen 'for f in /var/lib/familienwoelkchen-etherpad/daten.img /var/lib/familienwoelkchen-torablage-volume/daten.img /var/lib/familienwoelkchen-xmpp-volume/daten.img; do sudo test -f $f && sudo stat -c "%n %s" $f; done' | sed 's|/var/lib/familienwoelkchen-||; s|/daten.img||'; }
plattefrei() { innen "df -B1 --output=avail /var/lib | tail -1"; }

mkdir -p "$L/v21"
prof=$L/v21/testlabor.json
"$L17/labor-profil-v17.sh" "$n" "$prof" >/dev/null
python3 -c "import json; print(json.load(open('$prof'))['zertifikat_ca_pem'])" > "$tmp/pebble.pem"
"$V" scp "$n" "$tmp/pebble.pem" vm:/home/labor/pebble.pem
aussen 'cp /home/labor/pebble.pem /tmp/pebble-root.pem'
for f in "$L20/zone-v20.sh" "$here/tor-http.py" "$S2/verwaltung-pruefen.py" "$L6/geraet.sh"; do "$V" scp "$n" "$f" "vm:/home/labor/$(basename "$f")"; done
aussen 'dpkg -s oathtool wireguard-tools >/dev/null 2>&1 || sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -q oathtool wireguard-tools >/dev/null 2>&1'
go build -o "$L/v21/torfreigabe" "$here/torfreigabe" || exit 1

case $teile in *a*)
echo "== A: Grenzinstallation v2.1 auf 25 GB mit allen Komponenten und größter Nextcloud"
aussen 'sudo sh /home/labor/zone-v20.sh lernen tor xmpp' > /dev/null
alle=nextcloud,etherpad,lernspiele,dnsfilter,tor,torfreigaben,xmpp
# Erster Lauf mit zu großer Nextcloud: Der Installer nennt die größte mögliche
# Größe und ändert nichts.
rc=$(installieren 4096 25 "$rel21" 1 --komponenten $alle --nextcloud-gb 999)
max=$(innen 'grep -a "Möglich für Nextcloud" /home/labor/install-1.log' | sed -n 's/.* bis \([0-9]*\) GB.*/\1/p' | head -1)
innen 'grep -a -A3 "Speicherplatz für Nextcloud" /home/labor/install-1.log; grep -a "nextcloud-gb 999" /home/labor/install-1.log' | sed 's/^/  /'
pruef $([ "$rc" != 0 ] && [ -n "$max" ] && ! innen 'test -e /var/lib/familienwoelkchen-nextcloud/daten.img'; echo $?) "zu große Nextcloud abgelehnt, größte mögliche genannt ($max GB), nichts verändert"
rc=$(installieren 4096 25 "$rel21" 2 --komponenten $alle --nextcloud-gb "$max")
pruef $([ "$rc" = 0 ] && [ "$(version)" = v2.1 ]; echo $?) "Installation v2.1 mit allen Komponenten und Nextcloud $max GB auf 25 GB: Exitcode 0"
[ $fails = 0 ] || { innen 'grep -a -v "^{" /home/labor/install-2.log | tail -20'; echo "Abnahme v2.1: abgebrochen (Installation)"; exit 1; }
t0=$(jetzt)
fr=$(plattefrei); echo "  frei nach der Installation: $((fr / 1000000)) MB"; volgroessen | sed 's/^/  /'
pruef $([ "$fr" -gt 4294967296 ]; echo $?) "Sicherheitsreserve von 4 GiB bleibt frei"
pruef $(volgroessen | awk '$2 != 500000000 { f = 1 } END { exit f || NR != 3 }'; echo $?) "Speicherbereiche von Etherpad, Tor-Freigaben und XMPP je 500 MB"
pruef $(! ereignis_offen PLATTENPLAN_UNTERSCHRITTEN; echo $?) "kein „Plattenplan unterschritten“"

echo "== A: Nextcloud ohne Netz (F-12)"
innen 'systemctl show familienwoelkchen-nextcloud-php.service familienwoelkchen-nextcloud-cron.service -p RestrictAddressFamilies -p IPAddressDeny' | sort -u | sed 's/^/  /' > "$tmp/ncn"; cat "$tmp/ncn"
pruef $(grep -q '^  RestrictAddressFamilies=AF_UNIX$' "$tmp/ncn" && grep -q '^  IPAddressDeny=.*0.0.0.0/0' "$tmp/ncn"; echo $?) "PHP-FPM und Hintergrundjobs: nur AF_UNIX, IPAddressDeny=any"
web cloud.familie.test /status.php > "$tmp/ncs"; echo "  status.php: $(cat "$tmp/ncs")"
# Die Instanz verlangt für alle Konten einen zweiten Faktor; WebDAV geht
# deshalb nur mit App-Passwort (wie bei echten Clients).
innen 'cd / && sudo -u fw-nextcloud env OC_PASS=labor-nextcloud-passwort-v21 NEXTCLOUD_CONFIG_DIR=/var/lib/familienwoelkchen-nextcloud/config /usr/bin/php8.4 -d sys_temp_dir=/srv/nextcloud/tmp -d apc.enable_cli=1 /opt/familienwoelkchen-nextcloud/aktuell/occ --no-interaction user:add --password-from-env labornc' > /dev/null 2>&1
c0=$(web cloud.familie.test /remote.php/dav/files/labornc/ "-o /dev/null -w '%{http_code}' -u labornc:labor-nextcloud-passwort-v21")
ap=$(occ user:auth-tokens:add labornc | tail -1)
pruef $([ "$c0" = 401 ] && occ twofactorauth:enforce | grep -q 'enforced for all'; echo $?) "zweiter Faktor für alle Pflicht: WebDAV mit Kontopasswort abgewiesen ($c0)"
aussen 'head -c 2000000 /dev/urandom > /tmp/nc.bin; sha256sum /tmp/nc.bin | cut -c1-16' > "$tmp/n0"
c1=$(web cloud.familie.test /remote.php/dav/files/labornc/nc.bin "-o /dev/null -w '%{http_code}' -u labornc:$ap -T /tmp/nc.bin")
web cloud.familie.test /remote.php/dav/files/labornc/nc.bin "-u labornc:$ap" | sha256sum | cut -c1-16 > "$tmp/n1"
echo "  WebDAV PUT $c1, gleich: $(cmp -s "$tmp/n0" "$tmp/n1" && echo ja || echo nein)"
pruef $(grep -q '"installed":true' "$tmp/ncs" && [ "$c1" = 201 ] && cmp -s "$tmp/n0" "$tmp/n1"; echo $?) "Nextcloud ohne Netz: Upload und Download über WebDAV mit App-Passwort"
c2=$(code cloud.familie.test /login)
innen 'sudo systemctl start familienwoelkchen-nextcloud-cron.service; systemctl show familienwoelkchen-nextcloud-cron.service -p Result -p ExecMainStatus' | tr '\n' ' ' > "$tmp/cr"; echo "  Anmeldeseite $c2, Hintergrundjob: $(cat "$tmp/cr")"
pruef $([ "$c2" = 200 ] && grep -q 'Result=success' "$tmp/cr" && grep -q 'ExecMainStatus=0' "$tmp/cr"; echo $?) "Anmeldeseite und Hintergrundjob laufen ohne Netz"
occ notes:help > /dev/null 2>&1; occ app:list --output=json > "$tmp/apps" 2>/dev/null
pruef $(python3 -c "import json,sys; d=json.load(open('$tmp/apps')); sys.exit(0 if 'notes' in d.get('enabled',{}) else 1)"; echo $?) "Notizen-App aktiv"

echo "== A: VPN-Gerät, Proxy-Schlüssel (F-11) und Firewall-Sets (F-10)"
geraet a
bis 60 "ns a 'curl -s -m 8 --cacert /home/labor/pebble.pem --resolve familie.test:443:198.51.100.10 https://familie.test/' | grep -q ."
p0=$(peers); echo "  Peers im Set: $p0"
ns a "curl -s -m 30 --cacert /home/labor/pebble.pem --resolve familie.test:443:198.51.100.10 -H 'Sec-Fetch-Mode: navigate' https://familie.test/werkzeuge/proxy.php" > "$tmp/px"
sch=$(grep -o 'proxy.php?schluessel=[0-9a-f]\{64\}' "$tmp/px" | head -1 | cut -d= -f2)
echo "  Adressanzeige: $(grep -o 'https://[a-z.]*/werkzeuge/proxy.php?schluessel=' "$tmp/px" | head -1)…"
pruef $([ -n "$sch" ]; echo $?) "proxy.php zeigt bei direktem Aufruf die Adresse mit instanzeigenem Schlüssel"
u='url=https%3A%2F%2Fdeb.debian.org%2Fdebian%2FREADME'
pc() { ns a "curl -s -m 60 --cacert /home/labor/pebble.pem --resolve familie.test:443:198.51.100.10 -o /dev/null -w '%{http_code}' $1 'https://familie.test/werkzeuge/proxy.php?$2'"; }
c0=$(pc "-H 'Origin: null'" "$u"); c1=$(pc "-H 'Origin: null'" "$u&schluessel=$(echo "$sch" | tr 0-9a-f a-f0-9)"); c2=$(pc "-H 'Origin: null'" "$u&schluessel=$sch"); c3=$(pc "-H 'Origin: https://fremd.example'" "$u&schluessel=$sch")
echo "  Origin null ohne Schlüssel $c0, falscher Schlüssel $c1, richtiger $c2, fremde Seite mit Schlüssel $c3"
pruef $([ "$c0" = 403 ] && [ "$c1" = 403 ] && [ "$c2" = 200 ] && [ "$c3" = 403 ]; echo $?) "Origin null nur mit dem Schlüssel der Instanz, fremde Seiten nie"
pruef $(innen 'sudo stat -c "%U %a" /etc/familienwoelkchen/podcast/schluessel.env' | grep -qx 'root 600'; echo $?) "Schlüsseldatei root 0600"
# Ein Laden der Firewall durch den Installer (hier: Föderation aus) leert die
# Sets; der Adapter schreibt sie sofort neu (sets.erneuern), nicht erst bei
# der Minutenprüfung.
id=$(br xmpp.foederation '{"an":false}' | feld "d['id']"); r=$(warte_auftrag "$id"); p1=$(peers)
echo "  Föderation aus: $r, Peers direkt danach: $p1"
pruef $(echo "$r" | grep -q succeeded && [ "$p1" -ge 1 ]; echo $?) "nach dem Laden der Firewall durch den Installer stehen die Peers sofort wieder im Set"
id=$(br xmpp.foederation '{"an":true}' | feld "d['id']"); warte_auftrag "$id" > /dev/null
# Geändert ohne den Adapter (von Hand geleert): Die Minutenprüfung gegen den
# Kernel schreibt die Sets neu. Gezielt geleert, damit die Vorbedingung nicht
# vom Zeitpunkt der letzten Prüfung abhängt.
innen 'sudo nft flush set inet familienwoelkchen vpn_peer4'; p2=$(peers); s0=$(date +%s)
bis 120 '[ "$(peers)" -ge 1 ]'; rc=$?; echo "  Set von Hand geleert: Peers $p2, nach $(( $(date +%s) - s0 )) s wieder $(peers)"
pruef $([ "$p2" = 0 ] && [ $rc = 0 ]; echo $?) "Set von Hand geleert: Minutenprüfung schreibt es binnen zwei Minuten neu"
innen 'sudo systemctl restart nftables'; s0=$(date +%s)
bis 120 '[ "$(peers)" -ge 1 ]'; rc=$?; echo "  nftables neu gestartet: nach $(( $(date +%s) - s0 )) s Peers $(peers)"
pruef $([ $rc = 0 ] && bis 30 "ns a 'curl -s -m 8 --cacert /home/labor/pebble.pem --resolve familie.test:443:198.51.100.10 https://familie.test/' | grep -q ."; echo $?) "nach Neustart von nftables kommt das Gerät binnen zwei Minuten wieder durch"

echo "== A: größte Tor-Freigabe (F-03)"
tf() { innen "cd /tmp && sudo -u fw-tordateien /usr/local/bin/fw-labor-torfreigabe $*"; }
mj=$(tf liste | python3 -c "import json,sys; print(json.load(sys.stdin)['max_jetzt'])"); echo "  größte Datei jetzt: $mj Bytes"
g1=$(tf groesse "$mj"); g2=$(tf groesse $((mj + 5000000))); echo "  genau: $g1; 5 MB mehr: $g2"
# ext4 braucht auf 500 MB etwa 40 MB für sich; dazu kommen Reserve und Rahmen.
pruef $([ "$mj" -gt 400000000 ] && [ "$mj" -lt 500000000 ] && echo "$g1" | grep -q '"angenommen": *true' && echo "$g2" | grep -q '"angenommen": *false'; echo $?) "Grenze folgt dem Speicherbereich: die genannte Größe passt, 5 MB mehr nicht"
innen "head -c $((mj - 1000000)) /dev/urandom > /tmp/gross.bin; chmod 644 /tmp/gross.bin"
s0=$(date +%s); tf anlegen /tmp/gross.bin eins-zwei-drei-vier-fuenf 1 1 > "$tmp/tg" 2>&1; rc=$?; innen 'rm -f /tmp/gross.bin'
echo "  $(( (mj - 1000000) / 1000000 )) MB: $(python3 -c "import json; d=json.load(open('$tmp/tg')); print(d['status'], d['groesse'])" 2>/dev/null || cat "$tmp/tg") in $(( $(date +%s) - s0 )) s"
pruef $([ $rc = 0 ] && grep -q '"status": *"aktiv"' "$tmp/tg"; echo $?) "Freigabe knapp unter der Grenze angelegt und aktiv"
tid=$(python3 -c "import json; print(json.load(open('$tmp/tg'))['id'])" 2>/dev/null); [ -n "$tid" ] && tf beenden "$tid"

echo "== A: Tor-Freigabe über HTTP mit 1 Mbit/s (F-04)"
innen 'sudo cat /root/zugangsdaten-2.json' > "$tmp/zd.json"; "$V" scp "$n" "$tmp/zd.json" vm:/home/labor/zd.json
aussen 'python3 -I /home/labor/tor-http.py einrichten /home/labor/zd.json' > "$tmp/te" 2>&1; aussen 'rm -f /home/labor/zd.json'; tail -3 "$tmp/te" | sed 's/^/  /'
aussen 'head -c 12000000 /dev/urandom > /home/labor/langsam.bin'
"$V" scp "$n" "$L/v21/torfreigabe" vm:/home/labor/torfreigabe
aussen 'chmod 755 /home/labor/torfreigabe; /home/labor/torfreigabe chiffrat /home/labor/langsam.bin eins-zwei-drei-vier-fuenf /home/labor/langsam.age'
s0=$(date +%s); aussen 'python3 -I /home/labor/tor-http.py hochladen /home/labor/langsam.age 125000' > "$tmp/th" 2>&1
echo "  $(tail -1 "$tmp/th") ($(( $(date +%s) - s0 )) s)"
pruef $(python3 -c "
import json,sys
d=json.loads(open('$tmp/th').read().strip().splitlines()[-1])
sys.exit(0 if d['ok'] and d['dauern'][0] > 60 and d['onion'] else 1)"; echo $?) "Upload über Caddy und Verwaltung mit 1 Mbit/s: Teil von 8 MiB braucht über eine Minute und kommt an, Freigabe aktiv"
tid=$(python3 -c "import json; print(json.loads(open('$tmp/th').read().strip().splitlines()[-1])['id'])" 2>/dev/null); [ -n "$tid" ] && tf beenden "$tid"

a=$(ausfall_seit "$t0"); echo "  DIENST_AUSGEFALLEN seit der Installation: ${a:-keine}"
pruef $([ -z "$a" ]; echo $?) "keine Ausfallmeldung"
apparmor_pruefen "Teil A" 14
;; esac

case $teile in *b*)
echo "== B: 2 GB RAM, ohne Nextcloud"
aussen 'sudo sh /home/labor/zone-v20.sh lernen tor xmpp' > /dev/null
rc=$(installieren 2048 25 "$rel21" 1 --komponenten etherpad,lernspiele,dnsfilter,tor,torfreigaben,xmpp)
innen 'grep -a -E "Arbeitsspeicher|nicht gewählt|passt nicht" /home/labor/install-1.log | head -6' | sed 's/^/  /'
pruef $([ "$rc" = 0 ] && [ "$(version)" = v2.1 ]; echo $?) "Installation v2.1 ohne Nextcloud auf 2 GB RAM: Exitcode 0"
[ "$rc" = 0 ] || { innen 'grep -a -v "^{" /home/labor/install-1.log | tail -20'; echo "Abnahme v2.1: abgebrochen (Installation B)"; exit 1; }
t0=$(jetzt)
innen 'for u in mariadb valkey-server php8.4-fpm; do printf "%s " $(systemctl is-enabled $u.service 2>&1); done; systemctl is-active familienwoelkchen-nextcloud-php.service' > "$tmp/m"; echo "  $(cat "$tmp/m")"
pruef $(grep -q '^masked masked masked inactive' "$tmp/m" && [ "$(code cloud.familie.test /)" != 200 ] && ! web familie.test / | grep -q 'cloud.familie.test'; echo $?) "MariaDB, Valkey und PHP-FPM maskiert, kein cloud., kein Startseitenlink"
# Messlauf: Der DNS-Filter hat seine Listen beim Start aufgebaut, XMPP und
# Etherpad laufen; gemessen werden die Spitzen aller Dienste.
innen 'systemctl show -p MemoryPeak -p Id $(systemctl list-units --plain --no-legend "familienwoelkchen-*.service" caddy.service prosody.service postfix.service dovecot.service unbound.service | awk "{print \$1}")' > "$tmp/mp"
python3 - "$tmp/mp" <<'P' | sed 's/^/  /'
import sys
z, s = {}, 0
cur = {}
for l in open(sys.argv[1]).read().split("\n") + [""]:
    if not l.strip():
        if cur.get("MemoryPeak", "").isdigit():
            z[cur["Id"]] = int(cur["MemoryPeak"]); s += int(cur["MemoryPeak"])
        cur = {}
        continue
    k, _, v = l.partition("="); cur[k] = v
for k, v in sorted(z.items(), key=lambda x: -x[1])[:8]:
    print("%-48s %5.0f MiB" % (k, v / 2**20))
print("Summe der Spitzen: %.0f MiB" % (s / 2**20))
P
# Das Journal liegt nur im RAM; die Kernelmeldungen liest dmesg (mit
# Gegenprobe, dass dmesg überhaupt Zeilen liefert).
innen 'free -m | sed -n 2,3p; sudo dmesg | wc -l; sudo dmesg | grep -ci "out of memory\|oom-kill\|oom_reaper"' > "$tmp/fm"; sed 's/^/  /' "$tmp/fm"
pruef $([ "$(tail -1 "$tmp/fm")" = 0 ] && [ "$(tail -2 "$tmp/fm" | head -1)" -gt 100 ]; echo $?) "Messlauf auf 2 GB: kein Abbruch wegen Speichermangel"

echo "== B: Paketupdate mit maskierten Nextcloud-Diensten"
innen 'sudo DEBIAN_FRONTEND=noninteractive apt-get install --reinstall -y -q mariadb-server valkey-server php8.4-fpm' > "$tmp/apt" 2>&1; rc=$?
tail -3 "$tmp/apt" | sed 's/^/  /'
innen 'for u in mariadb valkey-server php8.4-fpm; do printf "%s/%s " $(systemctl is-enabled $u.service 2>&1) $(systemctl is-active $u.service 2>&1); done' > "$tmp/m2"; echo "  danach: $(cat "$tmp/m2")"
pruef $([ $rc = 0 ] && [ "$(grep -o 'masked/inactive' "$tmp/m2" | wc -l)" = 3 ] && [ -z "$(innen 'sudo dpkg --audit')" ]; echo $?) "Neuinstallation der Pakete läuft durch, Dienste bleiben maskiert und aus"

echo "== B: XMPP trotz knappem Platz wählen"
r=$(auftrag xmpp-abwahl); echo "  xmpp-abwahl: $r"
fr=$(plattefrei)
pl=$(br komponente.platz '{"id":"xmpp"}' | feld "d['plan'], d['hart']"); set -- $(echo "$pl" | tr -d '(),'); plan=$1; hart=$2
# Füllen bis zwischen harte Grenze und Plan.
fuell=$((fr - (hart + plan) / 2)); echo "  frei $((fr / 1000000)) MB, Plan $((plan / 1000000)) MB, hart $((hart / 1000000)) MB, Füllung $((fuell / 1000000)) MB"
[ "$fuell" -gt 0 ] && innen "sudo fallocate -l $fuell /var/lib/fw-labor-fuellung"
br komponente.platz '{"id":"xmpp"}' > "$tmp/kp"; echo "  Lage: $(feld "d" < "$tmp/kp")"
pruef $(feld "d['plan_ok'], d['hart_ok']" < "$tmp/kp" | grep -qx 'False True'; echo $?) "Lage: Plan unterschritten, harte Grenze eingehalten"
f=$(br job.starten '{"art":"xmpp-anwahl"}'); id=$(echo "$f" | feld "d.get('id','')" 2>/dev/null)
[ -n "$id" ] && r0=$(warte_auftrag "$id") || r0="nicht gestartet"
echo "  normale Wahl: $r0"
id=$(br komponente.waehlen_trotz_platz '{"id":"xmpp"}' | feld "d['id']"); r=$(warte_auftrag "$id"); echo "  Wahl trotz Platz: $r"
pruef $(! echo "$r0" | grep -q succeeded && echo "$r" | grep -q succeeded && ereignis_offen PLATTENPLAN_UNTERSCHRITTEN xmpp; echo $?) "normale Wahl scheitert, Wahl trotz Warnung gelingt, „Plattenplan unterschritten“ offen"
innen 'sudo rm -f /var/lib/fw-labor-fuellung'
bis 180 '! ereignis_offen PLATTENPLAN_UNTERSCHRITTEN xmpp'; rc=$?
pruef $rc "nach dem Freiräumen gilt das Ereignis binnen drei Minuten als behoben"

echo "== B: Nextcloud nachträglich wählen und abwählen"
br nextcloud.status > "$tmp/ns"; echo "  Wahl: $(feld "d.get('wahl')" < "$tmp/ns")"
# Mit allen übrigen Komponenten passt Nextcloud nicht in 2 GB: Der Auftrag
# lehnt ab, ohne etwas zu ändern, und nennt Bedarf und Abhilfe.
id=$(br nextcloud.waehlen '{"gb":5}' | feld "d['id']"); r=$(warte_auftrag "$id"); echo "  mit allen Komponenten: $r"
br job.status "{\"id\":$id}" | feld "d.get('ergebnis','')" > "$tmp/nr"; sed 's/^/  /' "$tmp/nr"
pruef $(echo "$r" | grep -q NEXTCLOUD_RAM && grep -q 'MiB' "$tmp/nr" && grep -q 'Abhilfe' "$tmp/nr" && ! innen 'test -e /var/lib/familienwoelkchen-nextcloud/daten.img'; echo $?) "2 GB mit allen Komponenten: Nextcloud abgelehnt mit Bedarf und Abhilfe, nichts verändert"
r=$(auftrag xmpp-abwahl); echo "  xmpp-abwahl: $r"
id=$(br nextcloud.waehlen '{"gb":5}' | feld "d['id']"); r=$(warte_auftrag "$id"); echo "  nextcloud-anwahl ohne XMPP: $r"
web cloud.familie.test /status.php > "$tmp/ncs"
pruef $(echo "$r" | grep -q succeeded && grep -q '"installed":true' "$tmp/ncs" && innen 'systemctl is-active familienwoelkchen-nextcloud-php.service mariadb.service' | grep -c '^active' | grep -q 2; echo $?) "Nextcloud nachträglich gewählt: läuft, cloud. ausgeliefert"
# Der Notfallbefehl verlangt ein Terminal und das eingetippte Bestätigungswort.
innen "printf 'nextcloud-hausmeister\\n' | sudo script -qec 'familienwoelkchen account-reset nextcloud-hausmeister' /dev/null" > "$tmp/ar" 2>&1; rc=$?
grep -a 'zurückgesetzt\|Abgebrochen\|Terminal' "$tmp/ar" | head -3 | sed 's/^/  /'
pruef $([ $rc = 0 ] && grep -aq 'Konto „hausmeister“ zurückgesetzt' "$tmp/ar" && ! grep -aq 'Abgebrochen' "$tmp/ar"; echo $?) "Hausmeister-Zugang über account-reset nextcloud-hausmeister"
r=$(auftrag nextcloud-abwahl); echo "  nextcloud-abwahl: $r"
innen 'for u in mariadb valkey-server php8.4-fpm; do printf "%s " $(systemctl is-enabled $u.service 2>&1); done; test -e /var/lib/familienwoelkchen-nextcloud/daten.img && echo volume-da || echo volume-weg' > "$tmp/m3"; echo "  danach: $(cat "$tmp/m3")"
pruef $(echo "$r" | grep -q succeeded && grep -q '^masked masked masked volume-weg' "$tmp/m3" && [ "$(code cloud.familie.test /status.php)" != 200 ]; echo $?) "Abwahl: Dienste maskiert, Speicherbereich gelöscht, cloud. aus"
a=$(ausfall_seit "$t0"); echo "  DIENST_AUSGEFALLEN: ${a:-keine}"
pruef $([ -z "$a" ]; echo $?) "keine Ausfallmeldung"
apparmor_pruefen "Teil B" 14
;; esac

case $teile in *c*)
echo "== C: Grenzinstallation v2.0 auf 25 GB mit allen Komponenten"
aussen 'sudo sh /home/labor/zone-v20.sh lernen tor xmpp' > /dev/null
rc=$(installieren 4096 25 "$rel20" 1 --komponenten etherpad,lernspiele,dnsfilter,tor,torfreigaben,xmpp)
pruef $([ "$rc" = 0 ] && [ "$(version)" = v2.0 ]; echo $?) "Installation v2.0 mit allen Komponenten auf 25 GB: Exitcode 0"
[ "$rc" = 0 ] || { innen 'grep -a -v "^{" /home/labor/install-1.log | tail -20'; echo "Abnahme v2.1: abgebrochen (Installation C)"; exit 1; }
volgroessen | sed 's/^/  vorher: /'
# Etwas Belegung: unter der Grenze von 300 MB bleibt alles klein genug.
innen 'sudo dd if=/dev/urandom of=/srv/xmpp/fw-labor.bin bs=1M count=50 status=none'
echo "== C: Update v2.0 → v2.1 ohne SSH-Bestätigung"
freigaben v2.1 "$rel21"
t0=$(jetzt); s0=$(date +%s)
update_lauf; rc=$?
echo "  Dauer des Updates: $(( $(date +%s) - s0 )) s"
pruef $([ $rc = 0 ] && [ "$(version)" = v2.1 ] && ! grep -aq 'netz-bestaetigen' "$tmp/u"; echo $?) "Update v2.0 → v2.1 auf 25 GB läuft ohne SSH-Bestätigung durch"
volgroessen | sed 's/^/  nachher: /'
pruef $(volgroessen | awk '$2 != 500000000 { f = 1 } END { exit f || NR != 3 }'; echo $?) "Speicherbereiche in alter Standardgröße auf 500 MB verkleinert"
pruef $(innen 'sudo test -s /srv/xmpp/fw-labor.bin' && [ "$(innen 'sudo stat -c %s /srv/xmpp/fw-labor.bin')" = 52428800 ]; echo $?) "Inhalt des verkleinerten Speicherbereichs erhalten"
pruef $(innen 'systemctl is-active familienwoelkchen-nextcloud-php.service' | grep -q '^active' && [ "$(code cloud.familie.test /status.php)" = 200 ]; echo $?) "bestehende Installation behält Nextcloud"

echo "== C: Grenze für neue Postfachzugänge (F-05)"
did=$(ms uebersicht | feld "[x['id'] for x in d['domains'] if x['name']=='familie.test'][0]" 2>/dev/null)
[ -n "$did" ] || did=$(ms domain.anlegen '{"name":"familie.test"}' | feld "d['id']")
aid=$(ms alias.anlegen "{\"domain_id\":$did,\"lokalteil\":\"zugang\"}" | feld "d['id']")
pid=$(ms postfach.anlegen "{\"alias_id\":$aid,\"kontingent\":10000000,\"grenze\":10}" | feld "d['id']")
erg=""; for i in 1 2 3 4 5 6; do erg="$erg $(ms postfach.zugang "{\"id\":$pid}" | python3 -c "import json,sys; d=json.load(sys.stdin); print('ok' if d.get('ok') else 'abgelehnt')")"; done
echo "  sechs neue Zugänge:$erg"
pruef $([ "$erg" = " ok ok ok ok ok abgelehnt" ] && ereignis_offen MAIL_ZUGANG_NEU && ereignis_offen MAIL_ZUGANG_GRENZE; echo $?) "fünf neue Zugänge gemeldet, der sechste abgelehnt und als Problem gemeldet"
a=$(ausfall_seit "$t0"); echo "  DIENST_AUSGEFALLEN seit Beginn des Updates: ${a:-keine}"
pruef $([ -z "$a" ]; echo $?) "keine Ausfallmeldung seit dem Update"
apparmor_pruefen "nach dem Update" 14
;; esac

echo
echo "Abnahme v2.1: $anzahl Prüfungen, $fails Fehler"
[ $fails = 0 ]
