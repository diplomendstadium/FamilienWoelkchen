#!/bin/sh
# S3-Teilpaket A in einem Lauf auf frischer Ziel-VM (nur Labor, Testbuild):
# Dienste und Sandboxen, Metriken, Selbsttest, Jobautomat (Herzschlag, Abbruch,
# Absturz), Festplattenschutz, Dienstausfall, Live-Diagnose, Benachrichtigungen,
# Adminseiten von außen, Wiederholung, Neustart, S1-Regression.
# Voraussetzung wie docs/s2/labor/README.md. Aufruf: abnahme-a.sh FREIGABE_DIR
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
V=$here/../../s1/labor/vm.sh
S2=$here/../../s2/labor
rel=$1; z=s3-ziel; n=s1-netz
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
fails=0
pruef() { if [ "$1" = 0 ]; then echo "OK      $2"; else echo "FEHLER  $2"; fails=$((fails+1)); fi; }
innen() { "$V" ssh "$z" "$@"; }
br() { innen "sudo familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"$1\",\"args\":${2:-{\}}}'"; }
feld() { python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print($1)"; }
warte() { # warte SEKUNDEN BEDINGUNG
	i=0; while [ $i -lt "$1" ]; do sh -c "$2" >/dev/null 2>&1 && return 0; sleep 5; i=$((i+5)); done; return 1; }
offen() { br ereignisse.liste | python3 -c "import json,sys; print(' '.join(sorted(r['code']+'/'+r.get('param','') for r in json.load(sys.stdin)['daten'] if not r.get('behoben'))))"; }
phase() { label=$1; shift; "$V" ssh "$n" "python3 -I /home/labor/betrieb-pruefen.py $*" > "$tmp/p" 2>&1; r=$?; grep -c '^OK' "$tmp/p" | sed "s/^/Prüfungen OK ($label): /"; grep -v '^OK' "$tmp/p" | grep -v '^Fehler: 0'; [ $r -eq 0 ] || fails=$((fails+1)); }

echo "== Frische Ziel-VM und Installation"
"$V" rm "$z" 2>/dev/null; "$V" start "$z" 4096 2243 40 198.51.100.10 | tail -1
"$S2/installieren.sh" "$z" "$rel" 1 -- --domain familie.test --ipv6 nein | tail -1
pruef $([ "$(innen cat /home/labor/install-1.log.rc)" = 0 ]; echo $?) "Installation mit Betriebsdiensten: Exitcode 0"
innen 'grep -o "Betrieb und Überwachung[^\"]*" /home/labor/install-1.log | head -1'
innen 'sudo cat /root/zugangsdaten-1.json' > "$tmp/zd.json"
"$V" scp "$n" "$tmp/zd.json" vm:/home/labor/zd-s3.json; rm -f "$tmp/zd.json"
"$V" ssh "$n" 'for i in $(seq 20 59); do sudo ip addr add 198.51.100.$i/24 dev ens4 2>/dev/null; done; true'
"$V" scp "$n" "$S2/verwaltung-pruefen.py" vm:/home/labor/
"$V" scp "$n" "$here/betrieb-pruefen.py" vm:/home/labor/
"$V" ssh "$n" 'rm -f /home/labor/s3-zustand.json; curl -fsS --cacert /etc/pebble/ca.pem https://198.51.100.2:15000/roots/0 > /tmp/pebble-root.pem'
innen 'sudo rm -f /root/zugangsdaten-1.json'

echo "== Dienste, Rechte und Sandboxen"
innen 'for u in familienwoelkchen-monitor.service familienwoelkchen-protokoll.service familienwoelkchen-protokoll.socket familienwoelkchen-jobs.timer; do echo "$u $(systemctl is-active $u) $(systemctl is-enabled $u)"; done; echo "familienwoelkchen-jobs.service $(systemctl is-enabled familienwoelkchen-jobs.service)"' > "$tmp/u"; cat "$tmp/u"
pruef $(! grep -v -e "active enabled" -e "jobs.service enabled" "$tmp/u" | grep -q .; echo $?) "Betriebsdienste laufen und starten automatisch"
innen 'sudo stat -c "%U:%G %a %n" /run/systemd/journal/syslog /run/familienwoelkchen-protokoll /run/familienwoelkchen-protokoll/diagnose.sock' > "$tmp/r"; cat "$tmp/r"
pruef $(grep -q "^root:root 600 /run/systemd/journal/syslog" "$tmp/r" && grep -q "^fw-protokoll:fw-protokoll 700 /run/familienwoelkchen-protokoll$" "$tmp/r" && grep -q "^fw-protokoll:fw-protokoll 600 .*diagnose.sock" "$tmp/r"; echo $?) "Syslog-Socket nur root, Diagnosesocket nur root/fw-protokoll"
for u in monitor protokoll; do
	innen "sudo sh -c 'p=\$(systemctl show -p MainPID --value familienwoelkchen-$u); grep -E \"^(CapEff|NoNewPrivs|Seccomp):\" /proc/\$p/status | tr -s \"\t\" \" \" | tr \"\n\" \" \"; echo Netz: \$(nsenter -t \$p -n ip -o link | cut -d: -f2 | tr -d \" \\n\"); systemd-analyze security familienwoelkchen-$u.service | tail -1'" > "$tmp/s"; sed "s/^/  $u: /" "$tmp/s"
	pruef $(grep -q "CapEff: 0000000000000000" "$tmp/s" && grep -q "NoNewPrivs: 1" "$tmp/s" && grep -q "Netz: lo$" "$tmp/s"; echo $?) "$u: keine Capabilities, NoNewPrivs, nur Loopback"
done
innen 'sudo -u fw-admin sh -c "printf \"{}\n\" | nc -U /run/familienwoelkchen-protokoll/diagnose.sock" 2>&1; sudo -u fw-monitor sh -c "printf x | nc -uU /run/systemd/journal/syslog" 2>&1' > "$tmp/x"; sed 's/^/  /' "$tmp/x"
pruef $([ "$(grep -c -i "permission denied" "$tmp/x")" -ge 2 ]; echo $?) "fw-admin erreicht den Diagnosesocket nicht, fw-monitor schreibt nicht in den Syslog-Socket"

echo "== Metriken (warten auf erste vollständige Minuten)"
warte 200 "$(printf '%s' "\"$V\" ssh $z \"sudo familienwoelkchen broker-anfrage status.betrieb\" | python3 -c \"import json,sys; d=json.load(sys.stdin)['daten']['metrik']; sys.exit(0 if d['messzeit']>=110 else 1)\"")"
br status.betrieb | feld "d['metrik']" > "$tmp/m"; cat "$tmp/m"
pruef $(python3 -c "import ast,sys; d=ast.literal_eval(open('$tmp/m').read()); sys.exit(0 if 0<=d['cpu']<=1000 and 0<d['ram']<1000 and d['messzeit']>=110 and d['zeitraum']>=d['messzeit'] else 1)"; echo $?) "Minutenwerte für CPU und RAM, Messzeit und Zeitraum getrennt"

echo "== Selbsttest im Terminal"
innen "sudo script -qec 'familienwoelkchen selbsttest' /dev/null" > "$tmp/st" 2>&1; rc=$?
tr -d '\r' < "$tmp/st" | grep -a -E '^\[(Problem|Hinweis|nicht prüfbar)\]' | sed 's/^/  /'
tr -d '\r' < "$tmp/st" | grep -a -E 'in Ordnung, .* nicht prüfbar' | tail -1
pruef $([ $rc = 0 ]; echo $?) "Selbsttest im Terminal ohne Probleme (Exitcode $rc)"
pruef $(grep -a -q "Schritt 4 von 4" "$tmp/st" && grep -a -q "Erfolgreich abgeschlossen nach" "$tmp/st"; echo $?) "Fortschrittsanzeige mit festen Schritten und Gesamtdauer"

echo "== Jobautomat: angehalten, Abbruch, Absturz"
"$V" scp "$z" "$here/profil-setzen.py" vm:/home/labor/
innen "sudo python3 -I /home/labor/profil-setzen.py fehlerinjektion '\"selbsttest-langsam\"'"
id=$(br job.starten '{"art":"selbsttest"}' | feld "d['id']")
warte 30 "\"$V\" ssh $z 'systemctl is-active familienwoelkchen-jobs.service | grep -qx active'"
innen 'sudo systemctl kill -s STOP familienwoelkchen-jobs.service'; sleep 22
alter=$(innen "echo \$(( \$(date +%s) - \$(sudo familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"job.status\",\"args\":{\"id\":$id}}' | python3 -c 'import json,sys; print(json.load(sys.stdin)[\"daten\"][\"herzschlag\"])') ))")
pruef $([ "$alter" -ge 15 ]; echo $?) "angehaltener Ausführer: kein Herzschlag seit $alter s (Anzeige „ohne Rückmeldung“ ab 15 s)"
innen 'sudo systemctl kill -s CONT familienwoelkchen-jobs.service'
warte 180 "\"$V\" ssh $z \"sudo familienwoelkchen broker-anfrage --roh '{\\\"v\\\":1,\\\"op\\\":\\\"job.status\\\",\\\"args\\\":{\\\"id\\\":$id}}'\" | grep -q '\"zustand\":\"succeeded\"'"
pruef $? "fortgesetzter Ausführer beendet den Selbsttest"
laeuft() { warte 30 "\"$V\" ssh $z \"sudo familienwoelkchen broker-anfrage --roh '{\\\"v\\\":1,\\\"op\\\":\\\"job.status\\\",\\\"args\\\":{\\\"id\\\":$1}}'\" | grep -q '\"zustand\":\"running\"'"; }
id=$(br job.starten '{"art":"selbsttest"}' | feld "d['id']"); laeuft "$id"
innen 'sudo systemctl kill -s STOP familienwoelkchen-jobs.service'
br job.abbrechen "{\"id\":$id}" >/dev/null
innen 'sudo systemctl kill -s CONT familienwoelkchen-jobs.service'
warte 120 "\"$V\" ssh $z \"sudo familienwoelkchen broker-anfrage --roh '{\\\"v\\\":1,\\\"op\\\":\\\"job.status\\\",\\\"args\\\":{\\\"id\\\":$id}}'\" | grep -q '\"zustand\":\"cancelled\"'"
pruef $? "Abbruch auf Wunsch während des Laufs: Zustand cancelled"
id=$(br job.starten '{"art":"selbsttest"}' | feld "d['id']"); laeuft "$id"
innen 'sudo systemctl kill -s STOP familienwoelkchen-jobs.service; sudo systemctl kill -s KILL familienwoelkchen-jobs.service'; sleep 3
innen 'sudo systemctl start familienwoelkchen-jobs.service'; sleep 3
br job.status "{\"id\":$id}" | feld "d['zustand'], d.get('fehlercode')" > "$tmp/j"; cat "$tmp/j"
pruef $(grep -q "failed.*JOB_UNTERBROCHEN" "$tmp/j" && offen | grep -q "JOB_UNTERBROCHEN/selbsttest"; echo $?) "Absturz: verwaister Auftrag beendet, Ereignis JOB_UNTERBROCHEN"

innen "sudo python3 -I /home/labor/profil-setzen.py fehlerinjektion null"

echo "== Dienstausfall"
innen 'sudo systemctl stop familienwoelkchen-verwaltung@vpn.service'
warte 90 "\"$V\" ssh $z 'sudo familienwoelkchen broker-anfrage ereignisse.liste' | grep -q 'verwaltung-vpn'"
pruef $(offen | grep -q "DIENST_AUSGEFALLEN/verwaltung-vpn"; echo $?) "gestoppter Dienst erscheint als DIENST_AUSGEFALLEN"
innen 'sudo systemctl start familienwoelkchen-verwaltung@vpn.service'
warte 90 "! \"$V\" ssh $z 'sudo familienwoelkchen broker-anfrage ereignisse.liste' | python3 -c \"import json,sys; sys.exit(0 if any(r['param']=='verwaltung-vpn' and not r.get('behoben') for r in json.load(sys.stdin)['daten']) else 1)\""
pruef $(! offen | grep -q "DIENST_AUSGEFALLEN/verwaltung-vpn"; echo $?) "wieder laufender Dienst: Ereignis behoben"

echo "== Live-Diagnose"
innen '/usr/local/sbin/familienwoelkchen diagnose caddy >/dev/null 2>&1'; pruef $([ $? = 2 ]; echo $?) "diagnose ohne root abgelehnt"
innen 'sudo familienwoelkchen diagnose caddy </dev/null >/dev/null 2>&1'; pruef $([ $? = 2 ]; echo $?) "diagnose ohne Terminal (Umleitung) abgelehnt"
mark=FWDIAG$(od -An -N6 -tx1 /dev/urandom | tr -d ' \n')
( innen "sudo timeout 25 script -qec 'familienwoelkchen diagnose caddy' /dev/null" > "$tmp/diag" 2>&1 & )
sleep 6
br status.betrieb | feld "d['diagnose']" > "$tmp/da"; cat "$tmp/da"
innen "logger -t caddy ${mark}-caddy; logger -t sshd ${mark}-fremd; logger -t caddy \"\$(printf '${mark}-esc \\033[2J')\""
sleep 24
pruef $(grep -q "'aktiv': True" "$tmp/da" && grep -q "'dienst': 'caddy'" "$tmp/da"; echo $?) "laufende Live-Diagnose im Adminstatus sichtbar"
pruef $(grep -a -q "${mark}-caddy" "$tmp/diag" && ! grep -a -q "${mark}-fremd" "$tmp/diag"; echo $?) "nur Zeilen des gewählten Dienstes an root gestreamt"
pruef $(grep -a -q "${mark}-esc \\\\u001b\[2J" "$tmp/diag"; echo $?) "Steuerzeichen terminalsicher ersetzt"
br status.betrieb | feld "d['diagnose']['aktiv']" > "$tmp/da2"
pruef $(grep -q False "$tmp/da2" && offen | grep -q "DIAGNOSE_LIVE/caddy"; echo $?) "nach dem Ende nicht mehr aktiv, Ereignis DIAGNOSE_LIVE vermerkt"
innen "sudo sync; sudo sh -c 'echo 3 > /proc/sys/vm/drop_caches'; sudo grep -r -l -a ${mark} /etc /var /home /root /tmp /opt /usr/local 2>/dev/null | wc -l; sudo sh -c \"tr -s '\\\\000' '\\\\n' < \$(findmnt -no SOURCE /) | grep -a -c ${mark}\"" > "$tmp/g"; tr '\n' ' ' < "$tmp/g"; echo
pruef $([ "$(tr '\n' ' ' < "$tmp/g")" = "0 0 " ]; echo $?) "beendete Live-Diagnose hinterlässt nichts im Dateisystem und auf dem Rohdatenträger"

echo "== Benachrichtigungen ohne Mailweg"
br benachrichtigung.pruefen | feld "d" > "$tmp/b"; cat "$tmp/b"
pruef $(grep -q "'Zugestellt': False" "$tmp/b" && grep -q "kein_mailweg" "$tmp/b"; echo $?) "fällige Benachrichtigung bleibt ohne Mailweg offen, kein Ausweichkanal"

echo "== Adminseiten von außen"
phase einrichten einrichten /home/labor/zd-s3.json
"$V" ssh "$n" 'rm -f /home/labor/zd-s3.json'
phase betrieb betrieb

echo "== Festplattenschutz"
innen 'sudo install -d -o nobody -m 0700 /var/lib/fw-labor-fuell'
frei=$(innen "df -B1 --output=avail /var/lib | tail -1" | tr -d ' ')
innen "sudo -u nobody fallocate -l $((frei - 3800*1024*1024)) /var/lib/fw-labor-fuell/a"
sleep 12; br status.betrieb | feld "d['platte']['stufe'], d['platte']['frei']//1048576" > "$tmp/p1"; cat "$tmp/p1"
pruef $(grep -q "D1" "$tmp/p1" && offen | grep -q "DISK_GUARD_D1/platz"; echo $?) "unter 4 GiB frei: Stufe D1 mit Ereignis"
innen "sudo -u nobody fallocate -l $((2000*1024*1024)) /var/lib/fw-labor-fuell/b"
sleep 12; br status.betrieb | feld "d['platte']['stufe']" > "$tmp/p2"; cat "$tmp/p2"
pruef $(grep -q "D4" "$tmp/p2" && offen | grep -q "DISK_GUARD_D4/platz" && ! offen | grep -q "DISK_GUARD_D1"; echo $?) "unter 2 GiB frei: Sprung nach D4, D1 geschlossen"
innen "sudo rm -rf /var/lib/fw-labor-fuell"
sleep 60; br status.betrieb | feld "d['platte']['stufe']" > "$tmp/p3"
pruef $(grep -q "D4" "$tmp/p3"; echo $?) "Platz wieder frei: Stufe bleibt zunächst (Hysterese)"
warte 330 "\"$V\" ssh $z 'sudo familienwoelkchen broker-anfrage status.betrieb' | grep -q '\"stufe\":\"D0\"'"
pruef $(! offen | grep -q DISK_GUARD; echo $?) "nach fünf stabilen Minuten zurück in D0, Ereignisse behoben"
br platte.enospc | feld "d['stufe'], d['grund']" > "$tmp/p4"; cat "$tmp/p4"
pruef $(grep -q "D4.*enospc" "$tmp/p4"; echo $?) "gemeldeter Schreibfehler „kein Platz“: sofort D4"

echo "== Wiederholung"
pids() { innen 'for u in familienwoelkchen-monitor familienwoelkchen-protokoll familienwoelkchen-broker; do systemctl show -p MainPID --value $u; done | tr "\n" " "'; }
vor=$(pids); "$S2/installieren.sh" "$z" "$rel" 2 -- --domain familie.test --ipv6 nein | tail -1; nach=$(pids)
pruef $([ "$vor" = "$nach" ] && [ "$(innen cat /home/labor/install-2.log.rc)" = 0 ]; echo $?) "Wiederholung: Exitcode 0, keine Neustarts ($nach)"

echo "== Neustart"
innen 'sudo systemctl reboot' 2>/dev/null; sleep 20; until innen true 2>/dev/null; do sleep 3; done; sleep 20
innen 'for u in familienwoelkchen-monitor familienwoelkchen-protokoll familienwoelkchen-jobs.timer familienwoelkchen-broker; do systemctl is-active $u; done | sort | uniq -c' > "$tmp/n"; cat "$tmp/n"
pruef $(grep -q "4 active" "$tmp/n"; echo $?) "nach Neustart: Überwachung, Auswertung, Timer und Broker aktiv"
br status.betrieb | feld "d['platte']['stufe'], d['metrik']['luecke']" > "$tmp/n2"; cat "$tmp/n2"
pruef $(grep -q "D4" "$tmp/n2"; echo $?) "nach Neustart: gespeicherter Schutzzustand gilt, bis fünf stabile Minuten gemessen sind"
pruef $(innen 'sudo test -S /run/systemd/journal/syslog && sudo test -S /run/familienwoelkchen-protokoll/diagnose.sock'; echo $?) "nach Neustart: Syslog- und Diagnosesocket vorhanden"

echo "== S1-Basishostprüfung (Regression)"
"$here/../../s1/labor/basishost-pruefen.sh" "$z" "$n" > "$tmp/b" 2>&1; echo "Prüfungen OK: $(grep -c '^OK' "$tmp/b")"; grep '^FEHLER' "$tmp/b"; grep -q '^Fehler: 0' "$tmp/b" || fails=$((fails+1))

echo "Fehler: $fails"
[ $fails -eq 0 ]
