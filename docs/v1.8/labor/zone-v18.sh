#!/bin/sh
# Laborzone familie.test für die v1.8-Abnahme (root, Infrastruktur-VM).
# Aufruf: zone-v18.sh [lernen]
#   ohne Argument  Standardzone ohne lernen.familie.test (Update ohne DNS)
#   lernen         zusätzlich lernen A 198.51.100.10
set -eu
Z=/var/lib/bind/familie.test.zone
zone-setzen standard >/dev/null
sleep 1
sed -i "s/( [0-9]* /( $(date +%s) /" "$Z"
[ "${1:-}" != lernen ] || echo 'lernen IN A 198.51.100.10' >> "$Z"
rndc reload familie.test >/dev/null
sleep 3
echo "Zone familie.test:${1:+ $1}"
