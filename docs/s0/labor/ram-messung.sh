#!/bin/sh
# RAM-Messung des vollständigen Profils (Labor-VM). Misst je systemd-Dienst den cgroup-Speicher
# (anon = Prozessspeicher, file = Seitencache) im Leerlauf und als Höchstwert unter Last,
# dazu MemAvailable des Systems. Die Lastskripte laufen in eigener Scope-Einheit.
# Aufruf: ram-messung.sh DAUER_SEKUNDEN
set -u
D=${1:-180}
U="caddy php8.4-fpm mariadb valkey-server etherpad postfix dovecot fw-milter tor@default unbound chrony fw-dnsfilter systemd-journald"
cg(){ systemctl show -P ControlGroup "$1.service" 2>/dev/null; }
stat1(){ f=/sys/fs/cgroup$(cg $1)/memory.stat; [ -f "$f" ] && awk -v k=$2 '$1==k{print int($2/1048576)}' $f || echo 0; }
avail(){ awk '/MemAvailable/{print int($2/1024)}' /proc/meminfo; }
tot(){ awk '/MemTotal/{print int($2/1024)}' /proc/meminfo; }
snap(){ for u in $U; do printf '%s %s %s\n' $u $(stat1 $u anon) $(stat1 $u file); done; }
echo "MemTotal $(tot) MiB, /tmp (tmpfs) belegt $(df -BM --output=used /tmp | tail -1 | tr -d " ")"
# --- Leerlauf (nach 60 s Ruhe)
sleep 60; snap > /tmp/ram-leer.txt; A0=$(avail)
# --- Last
T=$(cat /home/labor/anna-token); B=https://cloud.labor.test
head -c 5M /dev/urandom > /var/tmp/5m.bin
ende=$(( $(date +%s) + D ))
last_nc(){ i=0; while [ $(date +%s) -lt $ende ]; do i=$((i+1))
  curl -sk -u anna:$T -T /var/tmp/5m.bin $B/remote.php/dav/files/anna/last-$1-$((i%5)).bin -o /dev/null
  curl -sk -u anna:$T -X PROPFIND -H 'Depth: 1' $B/remote.php/dav/files/anna/ -o /dev/null
  curl -sk -u anna:$T $B/remote.php/dav/files/anna/last-$1-$((i%5)).bin -o /dev/null
  curl -sk -b /tmp/jh $B/index.php/apps/files/ -o /dev/null; done; }
last_ep(){ K=$(sudo cat /opt/etherpad/APIKEY.txt); i=0; txt=$(head -c 30000 /dev/urandom | base64 -w 0)
  while [ $(date +%s) -lt $ende ]; do i=$((i+1)); p=lastpad$((i%20))
  curl -s "http://127.0.0.1:9001/api/1/createPad?apikey=$K&padID=$p" -o /dev/null
  curl -s --data-urlencode "text=$txt $i" "http://127.0.0.1:9001/api/1/setText?apikey=$K&padID=$p" -o /dev/null
  curl -s "http://127.0.0.1:9001/p/$p" -o /dev/null; done; }
last_mail(){ while [ $(date +%s) -lt $ende ]; do
  swaks --silent 2 --server 127.0.0.1:587 --auth PLAIN --auth-user sammel@labor.test --auth-password Labor-Postfach-Passwort-2026 --from post@labor.test --to empfang@labor.test --attach /var/tmp/5m.bin >/dev/null 2>&1
  curl -s --max-time 20 "imap://127.0.0.1/INBOX" -u empfang@labor.test:Labor-Postfach-Passwort-2026 -X "FETCH 1:* (FLAGS)" -o /dev/null; sleep 2; done; }
last_dns(){ i=0; while [ $(date +%s) -lt $ende ]; do i=$((i+1)); for j in $(seq 1 50); do echo "n$i-$j.example.com"; done > /tmp/dn.$$; dig +tries=1 +time=2 -p 5353 @127.0.0.1 -f /tmp/dn.$$ >/dev/null 2>&1; dig +tries=1 +time=10 -p 5354 @127.0.0.1 wikipedia.org >/dev/null 2>&1; done; }
last_nc 1 & last_nc 2 & last_nc 3 & last_ep & last_mail & last_dns &
cp /tmp/ram-leer.txt /tmp/ram-max.txt; AMIN=$A0
while [ $(date +%s) -lt $ende ]; do
  snap > /tmp/ram-jetzt.txt
  awk 'NR==FNR{a[$1]=$2; f[$1]=$3; next} {printf "%s %d %d\n", $1, ($2>a[$1]?$2:a[$1]), ($3>f[$1]?$3:f[$1])}' /tmp/ram-max.txt /tmp/ram-jetzt.txt > /tmp/ram-max2.txt; mv /tmp/ram-max2.txt /tmp/ram-max.txt
  a=$(avail); [ $a -lt $AMIN ] && AMIN=$a; sleep 2; done
wait
echo "Dienst                anon_leer anon_max file_max (MiB)"
join /tmp/ram-leer.txt /tmp/ram-max.txt | awk '{printf "%-20s %8d %8d %8d\n", $1, $2, $4, $5; sl+=$2; sm+=$4} END{printf "%-20s %8d %8d\n", "Summe anon", sl, sm}'
echo "MemAvailable: Leerlauf $A0 MiB, Minimum unter Last $AMIN MiB; belegt (Total-Available) Leerlauf $(( $(tot)-A0 )) MiB, Spitze $(( $(tot)-AMIN )) MiB"
echo "Swap: $(free -m | awk '/Swap/{print $3}') MiB; OOM-Ereignisse: $(sudo journalctl -k --since "-$((D+120)) s" --no-pager | grep -ci 'out of memory')"
echo "Neustarts während der Messung: $(for u in $U; do n=$(systemctl show -P NRestarts $u.service 2>/dev/null); [ "${n:-0}" -gt 0 ] && printf '%s=%s ' $u $n; done; for u in $U; do systemctl is-active -q $u.service || printf '%s=inaktiv ' $u; done)"
