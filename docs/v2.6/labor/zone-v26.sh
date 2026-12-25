#!/bin/sh
# Laborzone familie.test für die v2.6-Abnahme (root, Infrastruktur-VM).
# Aufruf: zone-v26.sh [NAME ...]   NAME aus lernen, tor, xmpp, gps
#   xmpp setzt xmpp und gruppen.xmpp; alle zeigen auf 198.51.100.10.
set -eu
Z=/var/lib/bind/familie.test.zone
zone-setzen standard >/dev/null
sleep 1
sed -i "s/( [0-9]* /( $(date +%s) /" "$Z"
for n in "$@"; do
	case $n in
	lernen | tor | gps) echo "$n IN A 198.51.100.10" >> "$Z" ;;
	xmpp) printf 'xmpp IN A 198.51.100.10\ngruppen.xmpp IN A 198.51.100.10\n' >> "$Z" ;;
	*) echo "unbekannter Name $n" >&2; exit 2 ;;
	esac
done
rndc reload familie.test >/dev/null
sleep 3
echo "Zone familie.test: standard $*"
