#!/bin/sh
# Bildschirmfotos für das README von der Laborinstanz aus Teil 1 und A der
# Abnahme (nur Labor). Chromium läuft headless auf der Infrastruktur-VM; die
# grüne Startseite entsteht im Netznamensraum des VPN-Geräts a. Die
# Verwaltungsseiten holt bilder.py mit eigener Anmeldung.
# Aufruf: bilder.sh ZIELVERZEICHNIS
set -eu
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$here/../../..
V=$root/docs/s1/labor/vm.sh
z=v14-ziel; n=s1-netz; anb=v14-anb; out=$1
L=${FW_LABOR:-$HOME/.cache/fw-labor}
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
innen() { "$V" ssh "$z" "$@"; }
aussen() { "$V" ssh "$n" "$@"; }
aussen 'command -v chromium >/dev/null && command -v oathtool >/dev/null || sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -q --no-install-recommends chromium fonts-dejavu-core fonts-noto-color-emoji oathtool >/dev/null 2>&1'
python3 -c "import json; print(json.load(open('$L/s2/testlabor.json'))['zertifikat_ca_pem'])" > "$tmp/pebble.pem"
"$V" scp "$n" "$tmp/pebble.pem" vm:/tmp/pebble-root.pem
"$V" scp "$n" "$root/docs/s2/labor/verwaltung-pruefen.py" vm:/home/labor/verwaltung-pruefen.py
"$V" scp "$n" "$here/bilder.py" vm:/home/labor/bilder.py
innen "sudo sh -c 'cat \$(ls -t /root/zugangsdaten-*.json | head -1)'" > "$tmp/zd.json"
"$V" scp "$n" "$tmp/zd.json" vm:/home/labor/zd.json

# Zwei Anbieter-Verbindungen wieder hinterlegen (Teil A entfernt sie am Ende).
for k in 1 2; do
	"$V" scp "$anb" vm:/home/labor/kunde$k.conf "$tmp/kunde$k.conf"
	python3 -c "import json,sys; print(json.dumps({'konfig': open(sys.argv[1]).read()}))" "$tmp/kunde$k.conf" > "$tmp/k.json"
	"$V" scp "$z" "$tmp/k.json" vm:/home/labor/k.json
	innen 'sudo python3 /home/labor/sock.py vpn anbieter.speichern "$(cat /home/labor/k.json)" >/dev/null; rm -f /home/labor/k.json'
done
sleep 40

aussen 'rm -rf /home/labor/bilder; mkdir -p /home/labor/bilder'
aussen 'python3 -I /home/labor/bilder.py /home/labor/zd.json /home/labor/bilder vpn:/:vpn-uebersicht vpn:/anbieter:vpn-anbieter admin:/:admin-uebersicht'
regeln="MAP familie.test 198.51.100.10, MAP *.familie.test 198.51.100.10"
foto() { # foto DATEI URL [BREITE HÖHE] [NETZNAMENSRAUM]
	pre=""; [ -n "${5:-}" ] && pre="sudo ip netns exec $5"
	aussen "$pre chromium --headless=new --no-sandbox --lang=de-DE --accept-lang=de-DE,de --ignore-certificate-errors --host-resolver-rules='$regeln' --hide-scrollbars --force-device-scale-factor=1 --window-size=${3:-1280},${4:-860} --virtual-time-budget=4000 --screenshot=/home/labor/bilder/$1.png '$2' >/dev/null 2>&1"
}
foto startseite https://familie.test/ 1280 860 a
foto startseite-ohne-vpn https://familie.test/
foto sonstiges https://familie.test/sonstiges/ 1280 860 a
foto nextcloud-anmeldung https://cloud.familie.test/login 1280 860
for s in vpn-uebersicht vpn-anbieter admin-uebersicht; do foto $s "file:///home/labor/bilder/$s.html" 1280 1100; done
mkdir -p "$out"
for f in startseite startseite-ohne-vpn sonstiges nextcloud-anmeldung vpn-uebersicht vpn-anbieter admin-uebersicht; do
	"$V" scp "$n" "vm:/home/labor/bilder/$f.png" "$out/$f.png"
done
ls -la "$out"
