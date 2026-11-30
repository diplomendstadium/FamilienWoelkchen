#!/bin/sh
# Parallele Anmeldungen gegen Dovecot; misst Dauer und höchsten RSS-Summenwert der auth-worker.
# Aufruf: dovecot-last.sh BENUTZER ANZAHL PARALLEL
u=$1; n=$2; p=$3; peak=0
( while :; do s=$(ps -eo rss=,args= | awk 'index($0,"dovecot/") && !index($0,"awk"){t+=$1} END{print t+0}'); echo $s; sleep 0.02; done ) > /tmp/rss.$$ &
mon=$!; st=$(date +%s%N)
seq $n | xargs -P $p -I{} sh -c "doveadm auth test $u Labor-Postfach-Passwort-2026 >/dev/null 2>&1"
d=$(( ($(date +%s%N)-st)/1000000 )); kill $mon
peak=$(sort -n /tmp/rss.$$ | tail -1); rm -f /tmp/rss.$$
echo "$u: $n Anmeldungen, $p parallel: ${d} ms gesamt, $((d/n)) ms je Anmeldung, alle dovecot-Prozesse RSS max $((peak/1024)) MiB"
