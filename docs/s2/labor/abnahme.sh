#!/bin/sh
# S2-Abnahme in einem Lauf auf frischer Ziel-VM (nur Labor, Testbuild).
# Voraussetzung: laufende Infrastruktur-VM (docs/s1/labor/README.md) mit
# oathtool und Labor-Aliasadressen 198.51.100.20–59; Laborprofil mit
# tunnel_netze ["198.51.100.3/32"] unter ~/.cache/fw-labor/s2/testlabor.json.
# Aufruf: abnahme.sh FREIGABE_DIR
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
V=$here/../../s1/labor/vm.sh
rel=$1; z=s2-ziel; n=s1-netz
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
fails=0
pruef() { if [ "$1" = 0 ]; then echo "OK      $2"; else echo "FEHLER  $2"; fails=$((fails+1)); fi; }
phase() { label=$1; shift; "$V" ssh "$n" "python3 -I /home/labor/verwaltung-pruefen.py $*" > "$tmp/p" 2>&1; r=$?; grep -c '^OK' "$tmp/p" | sed "s/^/Prüfungen OK ($label): /"; grep -v '^OK' "$tmp/p" | grep -v '^Fehler: 0'; [ $r -eq 0 ] || fails=$((fails+1)); }
innen() { "$V" ssh "$z" "$@"; }

echo "== Frische Ziel-VM"
"$V" rm "$z" 2>/dev/null; "$V" start "$z" 4096 2242 40 198.51.100.10 | tail -1
for f in "$rel"/*; do case $(basename "$f") in allowed_signers.*) continue ;; esac; "$V" scp "$z" "$f" vm:/home/labor/; done
"$V" scp "$z" "${FW_LABOR:-$HOME/.cache/fw-labor}/s2/testlabor.json" vm:/home/labor/testlabor.json
fp=$(ssh-keygen -l -E sha256 -f "$here/../../../.testkeys/testbuild_ed25519.pub" | awk '{print $2}')
innen "cd /home/labor && sudo sh familienwoelkchen-install.sh --nicht-interaktiv --fingerprint-bestaetigt $fp --testlabor /home/labor/testlabor.json --domain familie.test --ipv6 nein </dev/null >/dev/null 2>&1"
rc=$?; innen "test ! -e /var/lib/familienwoelkchen && ! dpkg -s caddy >/dev/null 2>&1"
pruef $(( rc == 2 ? $? : 1 )) "ohne Terminal und ohne --zugangsdaten-fd: Exitcode 2 vor jeder Änderung"

echo "== Interaktive Erstinstallation"
"$here/interaktiv-installieren.sh" "$z" "$rel" "$tmp/zd.json" 2>&1 | tail -4
"$V" scp "$n" "$tmp/zd.json" vm:/home/labor/zd.json; rm -f "$tmp/zd.json"
"$V" scp "$n" "$here/verwaltung-pruefen.py" vm:/home/labor/
"$V" ssh "$n" 'rm -f /home/labor/s2-zustand.json; curl -fsS --cacert /etc/pebble/ca.pem https://198.51.100.2:15000/roots/0 > /tmp/pebble-root.pem'

echo "== Speicher nach dem Start (anonym, ohne Anmeldung)"
innen 'for d in admin mail vpn; do f="/sys/fs/cgroup/system.slice/system-familienwoelkchen\x2dverwaltung.slice/familienwoelkchen-verwaltung@$d.service"; echo "$d: anon $(( $(sed -n "s/^anon //p" $f/memory.stat) / 1048576 )) MiB"; done'

echo "== Von außen: Startseite, Kopfzeilen, Einrichtung, CSRF, Trennung, Replay, Codes"
phase einrichten einrichten /home/labor/zd.json
"$V" ssh "$n" 'rm -f /home/labor/zd.json'
echo "== Kontingent (vpn-Dienst frisch gestartet: leere Tabellen)"
innen 'sudo systemctl restart familienwoelkchen-verwaltung@vpn'
phase kontingent kontingent

echo "== Rechte und Sandbox"
innen 'sudo sh -c "
for d in admin mail vpn; do stat -c \"%U:%G %a %n\" /var/lib/familienwoelkchen-\$d /etc/familienwoelkchen/geheim/totp-\$d.key /run/familienwoelkchen-web/\$d.sock; done
p=\$(systemctl show -p MainPID --value familienwoelkchen-verwaltung@admin)
grep -E \"^(CapEff|NoNewPrivs|Seccomp):\" /proc/\$p/status | tr -s \"\t\" \" \" | tr \"\n\" \" \"; echo Netz: \$(nsenter -t \$p -n ip -o link | cut -d: -f2 | tr -d \" \\n\")
nsenter -t \$p -m setpriv --reuid=fw-admin --regid=fw-admin --clear-groups sh -c \"cat /etc/familienwoelkchen/geheim/totp-admin.key; cat /var/lib/familienwoelkchen-mail/verwaltung.db; touch /etc/x\" 2>&1 | sed \"s/^/  /\"
sudo -u fw-mail sh -c \"printf x | nc -U /run/familienwoelkchen-web/admin.sock\" 2>&1 | sed \"s/^/  /\"
systemd-analyze security familienwoelkchen-verwaltung@admin.service | tail -1
"'

echo "== Wiederholung (rotiert nichts, startet nichts neu)"
pids() { innen 'for u in caddy familienwoelkchen-broker familienwoelkchen-verwaltung@admin familienwoelkchen-verwaltung@mail familienwoelkchen-verwaltung@vpn; do systemctl show -p MainPID --value $u; done | tr "\n" " "; sudo sh -c "sha256sum /etc/familienwoelkchen/geheim/*" | sha256sum'; }
vor=$(pids); "$here/installieren.sh" "$z" "$rel" 2 -- --domain familie.test --ipv6 nein | tail -1; nach=$(pids)
pruef $([ "$vor" = "$nach" ]; echo $?) "Wiederholung: gleiche PIDs und Schlüssel ($nach)"
pruef $(innen 'sudo test ! -s /root/zugangsdaten-2.json'; echo $?) "Wiederholung: keine neuen Initialpasswörter"

echo "== Root-Notfallbefehl"
innen '/usr/local/sbin/familienwoelkchen account-reset admin >/dev/null 2>&1'; pruef $([ $? = 2 ]; echo $?) "account-reset ohne root abgelehnt"
innen 'sudo familienwoelkchen account-reset admin </dev/null >/dev/null 2>&1'; pruef $([ $? = 2 ]; echo $?) "account-reset ohne Terminal abgelehnt"
innen 'printf "adm\n" | sudo script -qec "familienwoelkchen account-reset admin" /dev/null | grep -q "nichts verändert"'; pruef $? "account-reset mit falscher Bestätigung bricht ab"
innen 'sudo familienwoelkchen broker-anfrage --roh "{\"v\":1,\"op\":\"account-reset\",\"args\":{}}" | grep -q OPERATION_UNBEKANNT'; pruef $? "kein Brokerweg für account-reset"
pw=$(innen "printf 'admin\n\n' | sudo script -qec 'familienwoelkchen account-reset admin' /dev/null" | grep -a -o "Passwort: [^ ]*" | head -1 | cut -d' ' -f2 | tr -d '\r')
pruef $([ ${#pw} -ge 32 ]; echo $?) "account-reset admin: neues Initialpasswort ausgegeben"
phase nach-reset nach-reset "'$pw'"
pw=""

echo "== Brokerausfall"
innen 'sudo systemctl stop familienwoelkchen-broker'; phase broker-aus broker-aus; innen 'sudo systemctl start familienwoelkchen-broker'

echo "== Neustart"
innen 'sudo systemctl reboot' 2>/dev/null; sleep 20; until innen true 2>/dev/null; do sleep 3; done; sleep 10
phase nach-neustart nach-neustart
innen 'for d in admin mail vpn; do p=$(systemctl show -p MainPID --value familienwoelkchen-verwaltung@$d); f="/sys/fs/cgroup/system.slice/system-familienwoelkchen\x2dverwaltung.slice/familienwoelkchen-verwaltung@$d.service"; echo "$d: Spitze $(sudo grep VmHWM /proc/$p/status | tr -s " \t" " "), jetzt anon $(( $(sed -n "s/^anon //p" $f/memory.stat) / 1048576 )) MiB"; done'

innen 'tar -tzf /home/labor/freigabe/familienwoelkchen-v0.1-linux-amd64.tar.gz | grep -q THIRD_PARTY_NOTICES.txt && test -s /opt/familienwoelkchen/v0.1/THIRD_PARTY_NOTICES.txt'
pruef $? "Lizenzhinweise im Programmarchiv und installiert"

echo "== S1-Basishostprüfung (Regression)"
"$here/../../s1/labor/basishost-pruefen.sh" "$z" "$n" > "$tmp/b" 2>&1; echo "Prüfungen OK: $(grep -c '^OK' "$tmp/b")"; grep '^FEHLER' "$tmp/b"; grep -q '^Fehler: 0' "$tmp/b" || fails=$((fails+1))

echo "== Rohlog-Test mit Anmeldeversuchen"
"$here/rohlog-test.sh" "$z" "$n" | tail -5 | tee "$tmp/r"
grep -q "Treffer-Dateien: 0" "$tmp/r" && grep -q "Treffer-Rohdaten: 0" "$tmp/r" || fails=$((fails+1))

echo "Abnahme S2: $fails Fehler"
exit $fails
