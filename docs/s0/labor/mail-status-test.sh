#!/bin/sh
# S0-Nachweis Mail-Zustellstatus ohne persistentes Log: journald leitet an den syslog-Socket
# weiter (ForwardToSyslog=yes), ein Leser zählt Postfix-Ergebnisse flüchtig (syslog-leser.py).
set -u
sudo python3 -I /usr/local/bin/syslog-leser.py > /tmp/zaehler.txt & sleep 1
sw(){ swaks --silent 2 --server 127.0.0.1:587 --auth PLAIN --auth-user sammel@labor.test --auth-password Labor-Postfach-Passwort-2026 --from post@labor.test "$@"; }
sw --to empfang@labor.test; sw --to empfang@labor.test; sw --to niemand@labor.test; sw --to extern@nicht-existent.invalid
sleep 5; sudo pkill -TERM -f '^python3 -I /usr/local/bin/syslog-leser.py'; sleep 1
echo "=== Summen (Dienst, Ziel, Status)"; cat /tmp/zaehler.txt
echo "=== ohne Leser: Mailfluss"; s=$(date +%s); sw --to empfang@labor.test; sleep 3
echo "zugestellt: $(sudo find /srv/mail/labor.test/empfang/Maildir/new -newermt "@$s" -type f | wc -l), Dauer $(( $(date +%s)-s )) s"
