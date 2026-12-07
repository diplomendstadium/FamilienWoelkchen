#!/bin/sh
# v1.2-Abnahme auf lokalen Labor-VMs mit Testbuilds (kein Produktcode, nichts
# wird veröffentlicht). Teil 1: frische Installation von v1.2 mit erzwingenden
# AppArmor-Profilen, Werkzeugen ohne frühere Domains, Anmeldung ohne
# Namensfeld, Podcast-Proxy aus dem VPN, Integritätsprüfung, Selbsttest,
# Maildienst mit Warnweg und Neustart (Profile beim Start geladen).
# Teil 2: v1.0 → v1.2; zuerst wird nur ein v1.1-Stand ohne Updatepfad
# angeboten (wie die veröffentlichte v1.1) und abgelehnt, danach v1.2
# installiert. Teil 3: v1.1 → v1.2.
# Voraussetzung wie docs/v1.2/labor/README.md.
# Aufruf: abnahme.sh FREIGABE_V1.2 FREIGABE_V1.0 FREIGABE_V1.1
# TEILE="1 2 3" wählt Teile. BESCHWERDE=1: nur zum Einfahren der Profile –
# Teil 1 mit AppArmor im Beschwerdemodus; am Ende stehen alle Zugriffe, die
# ein erzwingendes Profil verweigern würde (keine Abnahme).
# Uhrzeiten werden nicht abgewartet (SPEC.md 22.4): Vor 08:00 Uhr prüft der
# Warnweg, dass keine Mail hinausgeht, ab 08:00 Uhr die Mail selbst.
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$here/../../..
V=$root/docs/s1/labor/vm.sh
S3=$root/docs/s3/labor
L6=$root/docs/s6/labor
L=${FW_LABOR:-$HOME/.cache/fw-labor}
rel12=$1; rel10=$2; rel11=$3; z=v12-ziel; n=s1-netz
TEILE=${TEILE:-1 2 3}
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
fails=0
pruef() { if [ "$1" = 0 ]; then echo "OK      $2"; else echo "FEHLER  $2"; fails=$((fails+1)); fi; }
innen() { "$V" ssh "$z" "$@"; }
aussen() { "$V" ssh "$n" "$@"; }
br() { innen "sudo familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"$1\",\"args\":${2:-{\}}}'"; }
ms() { innen "sudo python3 /home/labor/sock.py mail $1 '${2:-{\}}'"; }
vs() { innen "sudo python3 /home/labor/sock.py vpn $1 '${2:-{\}}'"; }
feld() { python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print($1)"; }
offen() { br ereignisse.liste | python3 -c "import json,sys; print(' '.join(sorted(r['code']+'/'+r.get('param','') for r in json.load(sys.stdin)['daten'] if not r.get('behoben'))))"; }
version() { innen 'sudo familienwoelkchen status' | sed -n 's/^Installierte Freigabe: \(v[0-9.]*\).*/\1/p'; }
bis() { ende=$(($(date +%s) + $1)); while :; do eval "$2" >/dev/null 2>&1 && return 0; [ "$(date +%s)" -lt $ende ] || return 1; sleep 5; done; }
web() { h=$1; p=$2; shift 2; aussen "curl -s -m 30 --cacert /home/labor/pebble.pem --resolve $h:443:198.51.100.10 $* 'https://$h$p'"; }
modus=enforce; [ "${BESCHWERDE:-}" = 1 ] && modus=complain

# Laborprofil frisch (Pebble erzeugt bei jedem Start eine neue Wurzel).
"$root/docs/s1/labor/labor-profil.sh" "$n" "$L/s2/testlabor.json" >/dev/null
python3 -c "import json; print(json.load(open('$L/s2/testlabor.json'))['zertifikat_ca_pem'])" > "$tmp/pebble.pem"
"$V" scp "$n" "$tmp/pebble.pem" vm:/home/labor/pebble.pem
prof=$L/s2/testlabor.json
if [ $modus = complain ]; then
	python3 -c "import json; d=json.load(open('$prof')); d['apparmor_beschwerde']=True; json.dump(d, open('$tmp/beschwerde.json','w'))"
	prof=$tmp/beschwerde.json
fi

# installiere FREIGABE LAUFNR: frische Ziel-VM mit Gastagent, Installation.
installiere() {
	"$V" rm "$z" 2>/dev/null; "$V" start "$z" 4096 2250 40 198.51.100.10 | tail -1
	# Kernel drosselt Audit-Meldungen sonst ("callbacks suppressed"); im Labor
	# soll jede AppArmor-Meldung sichtbar sein.
	innen "echo 'kernel.printk_ratelimit = 0' | sudo tee /etc/sysctl.d/90-fw-labor-audit.conf >/dev/null; sudo sysctl -q -p /etc/sysctl.d/90-fw-labor-audit.conf"
	innen 'sudo apt-get update -q >/dev/null 2>&1; sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -q qemu-guest-agent >/dev/null 2>&1'
	FW_LABOR_PROFIL=$prof "$S3/installieren.sh" "$z" "$1" "$2" -- --domain familie.test --ipv6 nein | tail -1
	sed 's|^pfad = {|pfad = {"mail": "/run/familienwoelkchen-maild/mail.sock", |' "$L6/sock.py" > "$tmp/sock.py"
	"$V" scp "$z" "$tmp/sock.py" vm:/home/labor/sock.py
	"$V" scp "$z" "$S3/profil-setzen.py" vm:/home/labor/profil-setzen.py
}

# anbieten TAG=VERZEICHNIS …: lokaler Freigabeserver auf der Infrastruktur-VM.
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

# apparmor_pruefen TEXT: Profile geladen, Dienste eingeschränkt, Selbsttest.
apparmor_pruefen() {
	innen "sudo grep '^familienwoelkchen-' /sys/kernel/security/apparmor/profiles" > "$tmp/aa"
	# Unterprofile (//null-…) entstehen nur im Beschwerdemodus bei fremden Programmen.
	pruef $([ "$(grep -v '//' "$tmp/aa" | grep -c " ($modus)\$")" = 8 ] && [ "$(grep -c . "$tmp/aa")" = 8 ]; echo $?) "$1: acht Dienstprofile geladen ($modus), keine Unterprofile"
	innen "ps -eo label=,args= | grep '/usr/local/sbin/familienwoelkchen ' | grep -v grep | tr -s ' '" > "$tmp/ps"
	ok=0
	for d in "dns-filter:dns" "mail-dienst:maild" "monitor:monitor" "protokoll:protokoll" "vpn-dienst:vpn"; do
		grep -q "^familienwoelkchen-${d#*:} ($modus) /usr/local/sbin/familienwoelkchen ${d%%:*}" "$tmp/ps" || { echo "  ${d%%:*} nicht eingeschränkt"; ok=1; }
	done
	grep -q '^unconfined /usr/local/sbin/familienwoelkchen broker' "$tmp/ps" || { echo "  Broker unerwartet eingeschränkt"; ok=1; }
	pruef $ok "$1: Dienste laufen unter ihrem Profil, Broker ohne"
	innen 'sudo familienwoelkchen selbsttest' > "$tmp/st" 2>&1
	grep -A1 'AppArmor' "$tmp/st" | sed 's/^/  /'
	if [ $modus = enforce ]; then
		pruef $(grep -q '^\[in Ordnung\] System – AppArmor-Profile der Dienste' "$tmp/st" && grep -A1 '^\[in Ordnung\] System und Kernel – AppArmor$' "$tmp/st" | grep -q 'aktiv; die eigenen Dienste bekommen erzwingende Profile'; echo $?) "$1: Selbsttest meldet AppArmor in Ordnung"
	fi
}

# verweigert: AppArmor-Meldungen seit dem letzten Start (DENIED bzw. ALLOWED).
verweigert() {
	innen "sudo dmesg | grep -a 'apparmor=\"\(DENIED\|ALLOWED\)\"' | grep -a 'profile=\"familienwoelkchen-' | sed 's/^\[[^]]*\] //; s/ pid=[0-9]*//; s/ comm=\"[^\"]*\"//; s/ fsuid=[0-9]* ouid=[0-9]*//; s/audit([^)]*)://'" | sort -u
}

if echo " $TEILE " | grep -q ' 1 '; then
echo "== Teil 1: frische Installation v1.2"
installiere "$rel12" 1
pruef $([ "$(innen cat /home/labor/install-1.log.rc)" = 0 ] && [ "$(version)" = v1.2 ]; echo $?) "Installation v1.2: Exitcode 0"
[ $fails = 0 ] || { innen 'grep -a -v "^{" /home/labor/install-1.log | tail -8'; verweigert | head -20; echo "Abnahme v1.2: abgebrochen (Installation)"; exit 1; }
apparmor_pruefen "nach der Installation"
innen 'dpkg-query -W -f "\${db:Status-Abbrev}\n" qemu-guest-agent 2>/dev/null | cut -c1-2; systemctl is-enabled qemu-guest-agent.service 2>&1; test -f /etc/cloud/cloud-init.disabled && echo cloud-init-aus' > "$tmp/h"
pruef $(! grep -q '^ii' "$tmp/h" && grep -qx masked "$tmp/h" && grep -qx cloud-init-aus "$tmp/h"; echo $?) "Hoster-Schutz: Gastagent entfernt und maskiert, cloud-init abgeschaltet"

echo "== Werkzeuge"
ok=0; for f in AudioTeppich.html einhornball.html einmaleins.html erdkundig.html Zaehlerstaende.html; do
	web familie.test "/werkzeuge/$f" > "$tmp/w-$f"
	[ "$(sha256sum < "$root/internal/sonstiges/werkzeuge/$f")" = "$(sha256sum < "$tmp/w-$f")" ] || { echo "  $f weicht ab"; ok=1; }
	if grep -a -i -o -E 'audioteppich\.de|einhornball\.de|1x1spiel|23\.social|@iak' "$tmp/w-$f" | head -1 | grep -q .; then echo "  $f nennt eine frühere Domain oder den Kontakt"; ok=1; fi
done
pruef $ok "Werkzeuge byte-genau wie im Repository, ohne frühere Domains und Kontakt"
for t in "AudioTeppich.html:<title>AudioTeppich</title>" "einhornball.html:<title>EinhornBall</title>" "erdkundig.html:<title>Erdkundig</title>" "einmaleins.html:1x1-Trainer</span>"; do
	grep -q "${t#*:}" "$tmp/w-${t%%:*}" || { echo "  ${t%%:*}: ${t#*:} fehlt"; ok=1; }
done
pruef $ok "Namen der Werkzeuge ohne Domain"
web familie.test '/werkzeuge/proxy.php?url=https://deb.debian.org/debian/README' "-w '\n%{http_code}'" > "$tmp/p0"
pruef $(tail -1 "$tmp/p0" | grep -qx 403 && ! grep -q '<?php' "$tmp/p0"; echo $?) "Podcast-Proxy von außen: 403, kein Quelltext"

echo "== Anmeldung ohne Namensfeld (alle drei Verwaltungen)"
innen 'sudo cat /root/zugangsdaten-1.json' > "$tmp/zd.json"
"$V" scp "$n" "$tmp/zd.json" vm:/home/labor/zd.json
"$V" scp "$n" "$here/anmelden.py" vm:/home/labor/anmelden.py
aussen 'python3 -I /home/labor/anmelden.py /home/labor/zd.json /home/labor/pebble.pem; rm -f /home/labor/zd.json' > "$tmp/an"; rc=$?
sed 's/^/  /' "$tmp/an"
pruef $rc "Anmeldung nur mit Passwort, Erstwechsel gespeichert"

echo "== VPN, DNS-Filter und Podcast-Proxy aus dem VPN"
"$V" scp "$n" "$L6/geraet.sh" vm:/home/labor/geraet.sh
aussen 'sudo sh /home/labor/geraet.sh ab a' >/dev/null 2>&1
pub=$(aussen "umask 077; wg genkey > /home/labor/a.key; wg pubkey < /home/labor/a.key")
vs anlegen "{\"name\":\"Labor a\",\"public_key\":\"$pub\",\"ablauf\":0}" | python3 -c "import json,sys; open('$tmp/a.conf','w').write(json.load(sys.stdin)['daten']['konfig'])"
"$V" scp "$n" "$tmp/a.conf" vm:/home/labor/a.conf
aussen "sudo sh -c 'sed -i \"s|<PRIVATER_SCHLUESSEL>|\$(cat /home/labor/a.key)|\" /home/labor/a.conf; sh /home/labor/geraet.sh auf a /home/labor/a.conf'" >/dev/null
aussen "sudo ip netns exec a curl -s -m 60 --cacert /home/labor/pebble.pem --resolve familie.test:443:198.51.100.10 -w '\n%{http_code}' 'https://familie.test/werkzeuge/proxy.php?url=https://deb.debian.org/debian/README'" > "$tmp/p1"
pruef $(tail -1 "$tmp/p1" | grep -qx 200 && grep -qi debian "$tmp/p1"; echo $?) "WireGuard-Gerät angelegt, Proxy aus dem VPN holt eine Datei durch"
aussen "sudo ip netns exec a sh -c 'grep nameserver /etc/netns/a/resolv.conf 2>/dev/null | head -1; dig +short +time=5 deb.debian.org @10.218.0.1 | head -1'" > "$tmp/d1"
pruef $(tail -1 "$tmp/d1" | grep -q .; echo $?) "DNS-Filter beantwortet Anfragen aus dem VPN"

echo "== Maildienst und Warnweg"
did=$(ms uebersicht | feld "[x['id'] for x in d['domains'] if x['name']=='familie.test'][0]" 2>/dev/null)
[ -n "$did" ] || did=$(ms domain.anlegen '{"name":"familie.test"}' | feld "d['id']")
aid=$(ms alias.anlegen "{\"domain_id\":$did,\"lokalteil\":\"warn-halb\"}" | feld "d['id']")
lh=$(ms postfach.anlegen "{\"alias_id\":$aid,\"kontingent\":10000000,\"grenze\":10}" | feld "d['login']")
pruef $([ -n "$lh" ]; echo $?) "Domain, Alias und Postfach über die Mailverwaltung angelegt ($lh)"
innen "sudo sh -c 'i=0; while [ \$i -lt 6 ]; do (printf \"Subject: Fuellung \$i\r\n\r\n\"; head -c 700000 /dev/urandom | base64) | doveadm save -u $lh || exit 1; i=\$((i+1)); done'"
innen 'sudo systemctl restart familienwoelkchen-maild.service'; sleep 230
anz=$(innen "sudo doveadm search -u $lh mailbox INBOX header subject Prozent | wc -l")
if [ "$(TZ=Europe/Berlin date +%-H)" -ge 8 ]; then
	pruef $([ "$anz" = 1 ]; echo $?) "Warnweg: Maildienst prüft drei Minuten nach dem Start und legt die Warnmail per LMTP ab"
else
	pruef $([ "$anz" = 0 ]; echo $?) "Warnweg: vor 08:00 Uhr keine Warnmail (Uhrzeitregel per Unit-Test geprüft)"
fi

echo "== Integritätsprüfung"
innen 'sudo familienwoelkchen integritaet' > "$tmp/i0" 2>&1; rc=$?; sed 's/^/  /' "$tmp/i0" | grep -v '^  {' | head -10
pruef $([ $rc = 0 ] && grep -q 'Keine Auffälligkeiten' "$tmp/i0"; echo $?) "Integritätsprüfung ohne Befund"

verweigert > "$tmp/v1"
echo "== Neustart: Profile beim Start geladen, alle Dienste laufen"
innen 'sudo systemctl reboot' >/dev/null 2>&1; sleep 20
bis 300 "innen true"
bis 240 "innen 'systemctl is-active familienwoelkchen-maild.service familienwoelkchen-vpn.service familienwoelkchen-dns.service familienwoelkchen-monitor.service familienwoelkchen-protokoll.service' | grep -vqx active && false || true; innen 'systemctl is-active familienwoelkchen-maild.service familienwoelkchen-vpn.service familienwoelkchen-dns.service familienwoelkchen-monitor.service familienwoelkchen-protokoll.service' | sort -u | grep -qx active"
innen 'systemctl --failed --no-legend --plain' > "$tmp/failed"; sed 's/^/  /' "$tmp/failed"
pruef $([ ! -s "$tmp/failed" ]; echo $?) "nach dem Neustart keine fehlgeschlagenen Units"
apparmor_pruefen "nach dem Neustart"
pruef $(offen | grep -q SYSTEM_NEUSTART_UNERWARTET; echo $?) "unerwarteter Neustart gemeldet"
verweigert >> "$tmp/v1"
sort -u "$tmp/v1" > "$tmp/v1s"
if [ $modus = complain ]; then
	echo "== Zugriffe außerhalb der Profile (Beschwerdemodus)"
	cat "$tmp/v1s"
else
	sed 's/^/  /' "$tmp/v1s" | head -20
	pruef $([ ! -s "$tmp/v1s" ]; echo $?) "AppArmor hat nichts verweigert"
fi
fi

# update_auf_v12 TEXT: v1.2 anbieten und installieren.
# warte_neustart AUSGABE: Verlangen Debian-Updates einen Neustart (eine Minute
# nach dem Update), erst danach prüfen; sonst bricht der Neustart Prüfungen ab.
warte_neustart() {
	grep -q 'startet in einer Minute einmal neu' "$1" || return 0
	b0=$(innen 'cat /proc/sys/kernel/random/boot_id')
	echo "  Neustart nach Debian-Updates abwarten"
	ende=$(($(date +%s) + 600))
	while [ "$(date +%s)" -lt $ende ]; do
		sleep 10
		b=$(innen 'cat /proc/sys/kernel/random/boot_id' 2>/dev/null) || continue
		if [ -n "$b" ] && [ "$b" != "$b0" ]; then
			innen 'systemctl is-system-running --wait' >/dev/null 2>&1
			return 0
		fi
	done
	echo "  kein Neustart innerhalb von zehn Minuten"
}

# warte_alter_jobausfuehrer: Der Jobausführer der alten Version arbeitet nach
# dem Update seine Warteschlange zu Ende ab; ein Selbsttest in dieser Zeit
# liefe noch mit altem Code.
warte_alter_jobausfuehrer() {
	ende=$(($(date +%s) + 300))
	while [ "$(date +%s)" -lt $ende ]; do
		alt=$(innen 'for p in $(pgrep -f "[f]amilienwoelkchen jobs-ausfuehren"); do sudo readlink /proc/$p/exe; done | grep -vc /v1.2/')
		[ "$alt" = 0 ] && return 0
		sleep 5
	done
	echo "  alter Jobausführer läuft nach fünf Minuten noch"
}

update_auf_v12() {
	anbieten v1.2="$rel12"
	# Zeitgrenze: Ein im Jobausführer gedrosselter Installer (MemoryHigh, kein
	# Swap) hing ohne sie stundenlang; ein Update braucht im Labor wenige Minuten.
	t0=$(date +%s)
	timeout 1200 "$V" ssh "$z" "sudo script -qec 'familienwoelkchen update' /dev/null" > "$tmp/u" 2>&1; rc=$?; grep -aE 'abgeschlossen|FamilienWölkchen:|Debian-Updates:|einmal neu' "$tmp/u" | sed 's/^/  /'
	echo "  Dauer des Updates: $(( $(date +%s) - t0 )) s"
	pruef $([ $rc = 0 ] && [ "$(version)" = v1.2 ]; echo $?) "$1: Update auf v1.2 (höchstens 20 Minuten)"
	warte_neustart "$tmp/u"
	warte_alter_jobausfuehrer
	apparmor_pruefen "$1"
	innen 'sudo familienwoelkchen integritaet' > "$tmp/iu" 2>&1; rc=$?
	pruef $([ $rc = 0 ] && grep -q 'Keine Auffälligkeiten' "$tmp/iu"; echo $?) "$1: Integritätsprüfung ohne Befund"
	verweigert > "$tmp/vu"; sed 's/^/  /' "$tmp/vu" | head -10
	pruef $([ ! -s "$tmp/vu" ]; echo $?) "$1: AppArmor hat nichts verweigert"
}

if echo " $TEILE " | grep -q ' 2 '; then
echo "== Teil 2: v1.0 → v1.2"
installiere "$rel10" 2
pruef $([ "$(innen cat /home/labor/install-2.log.rc)" = 0 ] && [ "$(version)" = v1.0 ]; echo $?) "Installation v1.0: Exitcode 0"
anbieten v1.1="$rel11"
timeout 1200 "$V" ssh "$z" "sudo script -qec 'familienwoelkchen update' /dev/null" > "$tmp/u0" 2>&1; grep -aE 'FamilienWölkchen:|Debian-Updates:|einmal neu' "$tmp/u0" | sed 's/^/  /'
warte_neustart "$tmp/u0"
# Nach dem Neustart antworten Broker und Status erst nach einigen Sekunden.
bis 180 '[ "$(version)" = v1.0 ] && offen | grep -q "U1_FREIGABE_ABGELEHNT/pfad"'; rc=$?
[ $rc = 0 ] || echo "  gesehen: Version „$(version)“, offene Ereignisse: $(offen)"
pruef $rc "v1.1 ohne Updatepfad wird von v1.0 abgelehnt (Fehler der veröffentlichten v1.1 nachgestellt)"
update_auf_v12 "v1.0 → v1.2"
fi

if echo " $TEILE " | grep -q ' 3 '; then
echo "== Teil 3: v1.1 → v1.2"
installiere "$rel11" 3
pruef $([ "$(innen cat /home/labor/install-3.log.rc)" = 0 ] && [ "$(version)" = v1.1 ]; echo $?) "Installation v1.1: Exitcode 0"
update_auf_v12 "v1.1 → v1.2"
fi

echo
echo "Abnahme v1.2 (Teile $TEILE, AppArmor $modus): $fails Fehler"
[ $fails = 0 ]
