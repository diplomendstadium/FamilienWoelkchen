#!/bin/sh
# Setzt die Testzone familie.test für Normalfall oder Fehlerinjektion (T29).
# Aufruf als root in der Infrastruktur-VM: zone-setzen FALL
#   standard        alle Namen → 198.51.100.10
#   a-falsch        www → 198.51.100.11
#   a-zusatz        cloud zusätzlich → 198.51.100.12
#   aaaa-unerwuenscht  mail zusätzlich AAAA 2001:db8::10
#   fehlt           admin fehlt (NXDOMAIN)
#   cname-ok        vpn als CNAME auf ziel.familie.test
#   caa-fremd       CAA 0 issue "sectigo.com" an der Zonenspitze
set -eu
Z=/var/lib/bind/familie.test.zone
ip=198.51.100.10
fall=${1:-standard}
{
echo '$TTL 30'
echo "@ IN SOA ns1.familie.test. admin.familie.test. ( $(date +%s) 60 60 600 30 )"
echo '@ IN NS ns1'
echo 'ns1 IN A 198.51.100.2'
echo 'acme IN A 198.51.100.2'
echo "@ IN A $ip"
for n in www cloud mail vpn admin pad; do
  case "$fall:$n" in
    a-falsch:www) echo "www IN A 198.51.100.11" ;;
    fehlt:admin) ;;
    cname-ok:vpn) echo "vpn IN CNAME ziel"; echo "ziel IN A $ip" ;;
    *) echo "$n IN A $ip" ;;
  esac
done
case $fall in
  a-zusatz) echo "cloud IN A 198.51.100.12" ;;
  aaaa-unerwuenscht) echo "mail IN AAAA 2001:db8::10" ;;
  caa-fremd) echo '@ IN CAA 0 issue "sectigo.com"' ;;
esac
} > "$Z.neu"
chown bind:bind "$Z.neu"; mv "$Z.neu" "$Z"
if systemctl is-active -q named; then rndc reload familie.test >/dev/null 2>&1 || rndc reconfig >/dev/null 2>&1 || true; sleep 2; fi
echo "Zone familie.test: $fall"
