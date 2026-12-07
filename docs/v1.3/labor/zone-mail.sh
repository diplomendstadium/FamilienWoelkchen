#!/bin/sh
# Laborzone familie.test mit Maileinträgen und Cache-Test-Eintrag (root,
# Infrastruktur-VM). Aufruf: zone-mail.sh DATEI_MIT_ZONENZEILEN TEXT
set -eu
Z=/var/lib/bind/familie.test.zone
zone-setzen standard >/dev/null
sleep 1
sed -i "s/( [0-9]* /( $(date +%s) /" "$Z"
cat "$1" >> "$Z"
echo "cachetest 3600 IN TXT \"$2\"" >> "$Z"
rndc reload familie.test >/dev/null
sleep 3
