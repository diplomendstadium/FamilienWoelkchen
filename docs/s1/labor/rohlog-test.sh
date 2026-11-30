#!/bin/sh
# Rohlog-Test (SPEC.md 8.2, T06-Anteil S1): eindeutige Markierungen über SSH,
# HTTPS und DNS einspeisen, neu starten und danach Dateisystem und den
# Rohdatenträger der Ziel-VM nach den Markierungen durchsuchen.
# Aufruf: rohlog-test.sh ZIEL_VM INFRA_VM [ZIEL_IP]
set -eu
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
z=$1; n=$2; ip=${3:-198.51.100.10}
mip=198.51.100.77
tag=$(date +%s)
M_USER=fwmu$tag; M_UA=FWMUA$tag; M_PATH=fwmpfad$tag; M_SECRET=FWMGEHEIM$tag; M_DNS=fwmdns$tag; M_HOST=fwmhost$tag
"$here/vm.sh" ssh "$n" "sudo ip addr add $mip/24 dev ens4 2>/dev/null || true"
ca=/tmp/pebble-root.pem
"$here/vm.sh" ssh "$n" "curl -fsS --cacert /etc/pebble/ca.pem https://198.51.100.2:15000/roots/0 > $ca
for i in 1 2 3; do ssh -b $mip -o BatchMode=yes -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o ConnectTimeout=5 $M_USER@$ip true 2>/dev/null || true; done
for h in www.familie.test cloud.familie.test; do
  curl -s -o /dev/null --interface $mip --cacert $ca --resolve \$h:443:$ip -A '$M_UA' 'https://'\$h'/$M_PATH?token=$M_SECRET' || true
  curl -s -o /dev/null --interface $mip --cacert $ca --resolve \$h:443:$ip -H 'Host: $M_HOST.example' 'https://'\$h'/$M_PATH' || true
  curl -s -o /dev/null --interface $mip -k --resolve $M_HOST.familie.test:443:$ip 'https://$M_HOST.familie.test/' || true
done
printf 'GET /$M_PATH HTTP/1.1\r\nHost: \r\n\r\n' | timeout 3 openssl s_client -quiet -connect $ip:443 -servername www.familie.test -bind $mip 2>/dev/null >/dev/null || true"
"$here/vm.sh" ssh "$z" "getent hosts $M_DNS.example.org >/dev/null || true; getent hosts $M_DNS.familie.test >/dev/null || true"
echo "Markierungen eingespeist ($tag). Neustart der Ziel-VM …"
"$here/vm.sh" ssh "$z" 'sudo sync; sudo systemctl reboot' || true
sleep 15; i=0; until "$here/vm.sh" ssh "$z" true 2>/dev/null; do i=$((i+1)); [ $i -lt 60 ] || exit 1; sleep 3; done
sleep 10
pat="$mip|198\.51\.100\.77|$M_USER|$M_UA|$M_PATH|$M_SECRET|$M_DNS|$M_HOST"
echo "Suche im Dateisystem (ohne /proc, /sys, /dev, /run):"
"$here/vm.sh" ssh "$z" "sudo grep -r -a -l -E '$pat' / --exclude-dir=proc --exclude-dir=sys --exclude-dir=dev --exclude-dir=run 2>/dev/null; echo Treffer-Dateien: \$(sudo grep -r -a -l -E '$pat' / --exclude-dir=proc --exclude-dir=sys --exclude-dir=dev --exclude-dir=run 2>/dev/null | wc -l)"
echo "Suche im Rohdatenträger (auch gelöschte Blöcke):"
# grep allein bricht an langen Nullbereichen ab; daher an Nullbytes trennen.
"$here/vm.sh" ssh "$z" "echo Treffer-Rohdaten: \$(sudo sh -c \"tr -s '\\\\000' '\\\\n' < /dev/vda1 | grep -a -c -E '$pat'\")"
"$here/vm.sh" ssh "$z" "echo Positivkontrolle strict_sni_host: \$(sudo sh -c \"tr -s '\\\\000' '\\\\n' < /dev/vda1 | grep -a -c strict_sni_host\")"
"$here/vm.sh" ssh "$n" "sudo ip addr del $mip/24 dev ens4 2>/dev/null || true"
