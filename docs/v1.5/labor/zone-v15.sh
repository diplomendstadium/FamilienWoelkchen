#!/bin/sh
# Laborzone familie.test für die v1.5-Abnahme (root, Infrastruktur-VM).
# Aufruf: zone-v15.sh [ohne-pad] [v6]
#   ohne-pad  pad.familie.test fehlt (Vorprüfung der Etherpad-Wiederwahl scheitert)
#   v6        AAAA 2001:db8:100::10 für alle Namen und v6check (IPv6 umschalten)
set -eu
Z=/var/lib/bind/familie.test.zone
ohne_pad=0; v6=0
for a; do case $a in ohne-pad) ohne_pad=1 ;; v6) v6=1 ;; *) echo "unbekannt: $a" >&2; exit 2 ;; esac; done
zone-setzen standard >/dev/null
sleep 1
sed -i "s/( [0-9]* /( $(date +%s) /" "$Z"
[ $ohne_pad = 0 ] || sed -i '/^pad IN A/d' "$Z"
if [ $v6 = 1 ]; then
	for n in @ www cloud mail vpn admin pad v6check; do
		[ $ohne_pad = 1 ] && [ $n = pad ] && continue
		echo "$n IN AAAA 2001:db8:100::10"
	done >> "$Z"
fi
rndc reload familie.test >/dev/null
sleep 3
echo "Zone familie.test:${1:+ $*}"
