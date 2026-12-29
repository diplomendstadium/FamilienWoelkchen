#!/bin/sh
# Bildschirmfotos für das README in allen vier Erscheinungsbildern, von der
# frischen Laborinstanz zwischen den Teilen n und e der Abnahme (nur Labor). Chromium läuft headless
# auf der Infrastruktur-VM; die grüne Anzeige „Eigenes VPN aktiv“ entsteht im
# Netznamensraum eines VPN-Testgeräts. Zwei Anbieter-Verbindungen kommen aus der
# Anbieter-VM des v1.4-Labors (FW_LABOR_ANB, muss laufen).
# Aufruf: bilder.sh ZIELVERZEICHNIS
set -eu
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$here/../../..
V=$root/docs/s1/labor/vm.sh
z=${FW_LABOR_ZIEL:-v211-neu}; n=s1-netz; anb=${FW_LABOR_ANB:-v14-anb}; out=$1
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
innen() { "$V" ssh "$z" "$@"; }
aussen() { "$V" ssh "$n" "$@"; }
br() { innen "sudo familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"$1\",\"args\":${2:-{\}}}'"; }
vs() { innen "sudo python3 /home/labor/sock.py vpn $1 '${2:-{\}}'"; }
bis() { ende=$(($(date +%s) + $1)); while :; do eval "$2" >/dev/null 2>&1 && return 0; [ "$(date +%s)" -lt $ende ] || return 1; sleep 2; done; }
B=/home/labor/bilder

if [ -z "${NUR_BILDER:-}" ]; then
	aussen "rm -rf $B; mkdir -p $B"
	for g in Handy Laptop Tablet; do
		pub=$(aussen "umask 077; wg genkey > $B/$g.key; wg pubkey < $B/$g.key")
		vs anlegen "{\"name\":\"$g\",\"public_key\":\"$pub\",\"ablauf\":0}" > "$tmp/$g.json"
	done
	python3 -c "import json; print(json.load(open('$tmp/Laptop.json'))['daten']['konfig'],end='')" > "$tmp/l.conf"
	"$V" scp "$n" "$tmp/l.conf" "vm:$B/l.conf"; "$V" scp "$n" "$root/docs/s6/labor/geraet.sh" vm:/home/labor/geraet.sh
	aussen "sudo sh -c 'sed -i \"s|<PRIVATER_SCHLUESSEL>|\$(cat $B/Laptop.key)|\" $B/l.conf; sh /home/labor/geraet.sh auf l $B/l.conf'" >/dev/null
	for k in 1 2; do
		"$V" scp "$anb" vm:/home/labor/kunde$k.conf "$tmp/kunde$k.conf"
		python3 -c "import json,sys; print(json.dumps({'konfig': open(sys.argv[1]).read()}))" "$tmp/kunde$k.conf" > "$tmp/k.json"
		"$V" scp "$z" "$tmp/k.json" vm:/home/labor/k.json
		innen 'sudo python3 /home/labor/sock.py vpn anbieter.speichern "$(cat /home/labor/k.json)" >/dev/null; rm -f /home/labor/k.json'
	done
	innen "sudo sh -c 'cat /root/zugangsdaten-1.json'" > "$tmp/zd.json"
	"$V" scp "$n" "$tmp/zd.json" vm:$B/zd.json
	"$V" scp "$n" "$root/docs/s2/labor/verwaltung-pruefen.py" vm:/home/labor/verwaltung-pruefen.py
	"$V" scp "$n" "$root/docs/v2.5/labor/bilder.py" vm:/home/labor/bilder.py
	aussen "cp /home/labor/pebble.pem /tmp/pebble-root.pem" # dort sucht es verwaltung-pruefen.py
	sleep 30 # erste Messwerte der Verbindungen
	aussen "python3 -I /home/labor/bilder.py $B/zd.json $B vpn:/:vpn-uebersicht vpn:/mixer:vpn-anbieter admin:/:admin; rc=\$?; rm -f $B/zd.json; exit \$rc"
fi
regeln="MAP familie.test 198.51.100.10, MAP *.familie.test 198.51.100.10"
foto() { # foto DATEI URL HÖHE [NETZNAMENSRAUM]
	pre=""; [ -n "${4:-}" ] && pre="sudo ip netns exec $4"
	aussen "p=\$(mktemp -d); $pre chromium --headless=new --no-sandbox --user-data-dir=\$p/p --lang=de-DE --accept-lang=de-DE,de --ignore-certificate-errors --host-resolver-rules='$regeln' --hide-scrollbars --force-device-scale-factor=1 --window-size=1280,$3 --virtual-time-budget=4000 --screenshot=$B/$1.png '$2' >/dev/null 2>&1; sudo rm -rf \$p"
}
for bild in neon hell dunkel matrix; do
	br erscheinungsbild.setzen "{\"bild\":\"$bild\"}" >/dev/null
	sleep 2; bis 300 '! innen "pgrep -f \"[f]amilienwoelkchen jobs-ausfuehren\"" | grep -q .'
	aussen "curl -s --cacert /home/labor/pebble.pem --resolve familie.test:443:198.51.100.10 https://familie.test/stil.css > $B/stil.css
python3 - <<'P'
css='<style>'+open('$B/stil.css').read()+'</style>'
for n in ('vpn-uebersicht','vpn-anbieter','admin'):
    open('$B/$bild-'+n+'.html','w').write(open('$B/'+n+'.html').read().replace('<!--STIL-->',css))
P"
	foto "$bild-startseite" https://familie.test/ 860 l
	foto "$bild-admin" "file://$B/$bild-admin.html" 1100
	foto "$bild-nextcloud" https://cloud.familie.test/login 860
done
# Matrix (zuletzt gesetzt, bleibt aktiv): alle übrigen Bilder.
foto matrix-ohne-vpn https://familie.test/ 860
foto matrix-sonstiges https://familie.test/sonstiges/ 860 l
foto matrix-vpn-uebersicht "file://$B/matrix-vpn-uebersicht.html" 1100
foto matrix-vpn-anbieter "file://$B/matrix-vpn-anbieter.html" 1100
mkdir -p "$out"
hole() { "$V" scp "$n" "vm:$B/$1.png" "$out/$2.png"; }
hole matrix-startseite startseite; hole matrix-ohne-vpn startseite-ohne-vpn; hole matrix-sonstiges sonstiges
hole matrix-nextcloud nextcloud-anmeldung; hole matrix-admin admin-uebersicht
hole matrix-vpn-uebersicht vpn-uebersicht; hole matrix-vpn-anbieter vpn-anbieter
for b in neon hell dunkel; do hole $b-startseite $b-startseite; hole $b-admin $b-admin; done
ls -la "$out"
