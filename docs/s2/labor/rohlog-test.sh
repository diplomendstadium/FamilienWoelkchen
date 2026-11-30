#!/bin/sh
# Rohlog-Test S2 (SPEC.md 8.1, 8.2, T06-Anteil): eindeutige Markierungen über
# Anmeldeversuche an admin, mail und vpn einspeisen (Quelladresse,
# Benutzername, Passwort, User-Agent, gefälschte Proxy-Kopfzeilen, falscher
# Code), dann neu starten und Dateisystem sowie Rohdatenträger der Ziel-VM
# durchsuchen, einschließlich der neuen SQLite-Datenbanken und WAL-Dateien.
# Aufruf: rohlog-test.sh ZIEL_VM INFRA_VM
set -eu
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
V=$here/../../s1/labor/vm.sh
z=$1; n=$2; ip=198.51.100.10
mip=198.51.100.77
tag=$(date +%s)
M_USER=fwmu$tag; M_PW=FWMPASSWORT$tag; M_UA=FWMUA$tag; M_XFF=203.0.113.$((tag % 200 + 20)); M_CODE=$(printf '%06d' $((tag % 1000000)))
"$V" ssh "$n" "sudo ip addr add $mip/24 dev ens4 2>/dev/null || true
curl -fsS --cacert /etc/pebble/ca.pem https://198.51.100.2:15000/roots/0 > /tmp/pebble-root.pem
for d in admin mail vpn; do
  h=\$d.familie.test; j=/tmp/jar-\$d
  for i in 1 2 3; do
    rm -f \$j
    t=\$(curl -s -c \$j --interface $mip --cacert /tmp/pebble-root.pem --resolve \$h:443:$ip -A '$M_UA' https://\$h/anmelden | sed -n 's/.*name=\"csrf\" value=\"\\([^\"]*\\)\".*/\\1/p' | head -1)
    curl -s -o /dev/null -b \$j --interface $mip --cacert /tmp/pebble-root.pem --resolve \$h:443:$ip -A '$M_UA' \
      -H 'Origin: https://'\$h -H 'X-Forwarded-For: $M_XFF' -H 'X-FW-Client-IP: $M_XFF' -H 'X-Real-IP: $M_XFF' \
      --data-urlencode csrf=\$t --data-urlencode benutzer=$M_USER --data-urlencode passwort=$M_PW https://\$h/anmelden
    curl -s -o /dev/null -b \$j --interface $mip --cacert /tmp/pebble-root.pem --resolve \$h:443:$ip -A '$M_UA' \
      -H 'Origin: https://'\$h --data-urlencode csrf=\$t --data-urlencode code=$M_CODE https://\$h/anmelden/faktor
  done
done"
echo "Markierungen eingespeist ($tag). Neustart der Ziel-VM …"
"$V" ssh "$z" 'sudo sync; sudo systemctl reboot' || true
sleep 15; until "$V" ssh "$z" true 2>/dev/null; do sleep 3; done
sleep 10
# Der sechsstellige Code steht auch zufällig in Hex-Prüfsummen (APT-Listen);
# gezählt wird er daher nur ohne Hex-Zeichen davor und danach.
pat="$mip|198\.51\.100\.77|$M_USER|$M_PW|$M_UA|$(echo "$M_XFF" | sed 's/\./\\./g')([^0-9]|\$)|(^|[^0-9a-fA-F])$M_CODE([^0-9a-fA-F]|\$)"
echo "Suche im Dateisystem (ohne /proc, /sys, /dev, /run):"
"$V" ssh "$z" "sudo grep -r -a -l -E '$pat' / --exclude-dir=proc --exclude-dir=sys --exclude-dir=dev --exclude-dir=run 2>/dev/null; echo Treffer-Dateien: \$(sudo grep -r -a -l -E '$pat' / --exclude-dir=proc --exclude-dir=sys --exclude-dir=dev --exclude-dir=run 2>/dev/null | wc -l)"
echo "Suche im Rohdatenträger (auch gelöschte Blöcke):"
"$V" ssh "$z" "echo Treffer-Rohdaten: \$(sudo sh -c \"tr -s '\\\\000' '\\\\n' < /dev/vda1 | grep -a -c -E '$pat'\")"
"$V" ssh "$z" "echo Positivkontrolle Verwaltungsdatenbank: \$(sudo sh -c \"tr -s '\\\\000' '\\\\n' < /dev/vda1 | grep -a -c 'argon2id'\")"
"$V" ssh "$n" "sudo ip addr del $mip/24 dev ens4 2>/dev/null || true"
