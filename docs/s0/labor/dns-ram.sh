#!/bin/sh
# RAM-Messung fw-dnsfilter: RSS nach dem Laden und nach 2000 Anfragen. Aufruf: dns-ram.sh LISTEN [ENV...]
L=$1; shift; K=""; case "$L" in kompakt:*) K="-kompakt ${L#kompakt:}"; L="";; esac
sudo -u fwdns env "$@" /usr/local/bin/fw-dnsfilter -tor "" -normal 127.0.0.1:5363 -listen-lists "$L" $K >/tmp/fwdns-ram.out 2>&1 &
until ss -lun | grep -q ":5363 "; do sleep 0.5; done; P=$(pgrep -u fwdns -x fw-dnsfilter)
r1=$(awk '/VmRSS/{print int($2/1024)}' /proc/$P/status)
for i in $(seq 1 2000); do echo "s0-$i.example.org"; done > /tmp/namen; dig +tries=1 +time=2 -p 5363 @127.0.0.1 -f /tmp/namen >/dev/null 2>&1
r2=$(awk '/VmRSS/{print int($2/1024)}' /proc/$P/status); hw=$(awk '/VmHWM/{print int($2/1024)}' /proc/$P/status)
sudo kill $P; wait 2>/dev/null
printf '%-34s %-28s RSS geladen %4d MiB, nach 2000 Anfragen %4d MiB, Spitze %4d MiB, %s\n' "$(basename -- "${L:-${K#-kompakt }}" | cut -c1-34)" "$*" $r1 $r2 $hw "$(grep -o 'geladen in .*' /tmp/fwdns-ram.out)"
