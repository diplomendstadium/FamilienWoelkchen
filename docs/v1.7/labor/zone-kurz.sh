#!/bin/sh
# Zweite Laborzone kurz.test für die Domain-Abkürzung (root, Infrastruktur-VM).
# Aufruf: zone-kurz.sh [spaeter]
#   kurz.test, www.kurz.test   A 198.51.100.10 (passt)
#   ohne6.kurz.test            A 198.51.100.10 und AAAA 2001:db8::99 (der Server hat kein IPv6)
#   spaeter.kurz.test          fehlt; mit „spaeter“ A 198.51.100.10 (DNS nachträglich gesetzt)
set -eu
Z=/var/lib/bind/kurz.test.zone
if ! grep -q '"kurz.test"' /etc/bind/named.conf.local; then
	echo 'zone "kurz.test" { type primary; file "/var/lib/bind/kurz.test.zone"; dnssec-policy default; inline-signing yes; };' >> /etc/bind/named.conf.local
fi
{
echo '$TTL 30'
echo "@ IN SOA ns1.familie.test. admin.familie.test. ( $(date +%s) 60 60 600 30 )"
echo '@ IN NS ns1.familie.test.'
echo '@ IN A 198.51.100.10'
echo 'www IN A 198.51.100.10'
echo 'ohne6 IN A 198.51.100.10'
echo 'ohne6 IN AAAA 2001:db8::99'
[ "${1:-}" != spaeter ] || echo 'spaeter IN A 198.51.100.10'
} > "$Z.neu"
chown bind:bind "$Z.neu"; mv "$Z.neu" "$Z"
rndc reconfig >/dev/null 2>&1 || true
rndc reload kurz.test >/dev/null 2>&1 || true
sleep 3
echo "Zone kurz.test:${1:+ $1}"
