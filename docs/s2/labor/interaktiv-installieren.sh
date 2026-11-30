#!/bin/sh
# Interaktive Installation wie ein Betreiber im SSH-Terminal (Pseudoterminal
# über script): Fingerprint-Rückfrage mit „ja“, Bestätigung der Firewall-/SSH-
# Änderung aus einer zweiten, neuen SSH-Verbindung und Bestätigung der
# Passwortausgabe mit „notiert“. Danach werden die angezeigten
# Initialpasswörter (Labor-Testdaten) aus dem Terminalmitschnitt nach
# ZUGANGSDATEN.json übernommen und der Mitschnitt gelöscht.
# Aufruf: interaktiv-installieren.sh VM FREIGABE_DIR ZUGANGSDATEN.json
set -eu
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
V=$here/../../s1/labor/vm.sh
vm=$1; rel=$2; out=$3
L=${FW_LABOR:-$HOME/.cache/fw-labor}/s2
"$V" ssh "$vm" 'rm -rf /home/labor/freigabe && mkdir -p /home/labor/freigabe'
for f in "$rel"/*; do
	case $(basename "$f") in allowed_signers.*) continue ;; esac
	"$V" scp "$vm" "$f" vm:/home/labor/freigabe/
done
"$V" scp "$vm" "$L/testlabor.json" vm:/home/labor/testlabor.json
log=/root/tty.log
"$V" ssh "$vm" "sudo sh -c 'rm -f $log /root/tty.rc /root/eingabe; mkfifo -m 600 /root/eingabe
(sleep 3600 > /root/eingabe 2>/dev/null </dev/null &)
cd /home/labor/freigabe && (TERM=xterm LANG=C.UTF-8 script -qfec \"sh familienwoelkchen-install.sh --testlabor /home/labor/testlabor.json --domain familie.test --ipv6 nein\" $log < /root/eingabe; echo \$? > /root/tty.rc) >/dev/null 2>&1 &'"
antwort() { "$V" ssh "$vm" "sudo sh -c 'printf \"%s\n\" $1 > /root/eingabe'"; }
fp=0; ssh_ok=0; notiert=0
while :; do
	sleep 3
	if "$V" ssh "$vm" "sudo test -f /root/tty.rc" 2>/dev/null; then break; fi
	if [ $fp -eq 0 ] && "$V" ssh "$vm" "sudo grep -q 'Stimmt der Fingerprint' $log" 2>/dev/null; then antwort ja; fp=1; fi
	if [ $ssh_ok -eq 0 ] && "$V" ssh "$vm" "sudo grep -q 'ssh-bestaetigen' $log" 2>/dev/null; then
		sleep 2; "$V" ssh "$vm" "sudo familienwoelkchen install --ssh-bestaetigen" >/dev/null && ssh_ok=1
	fi
	if [ $notiert -eq 0 ] && "$V" ssh "$vm" "sudo grep -q 'sobald alle Passwörter gesichert' $log" 2>/dev/null; then antwort notiert; notiert=1; fi
done
echo "Interaktive Installation beendet mit Exitcode $("$V" ssh "$vm" 'sudo cat /root/tty.rc')"
"$V" ssh "$vm" "sudo cat $log" | python3 -c '
import json, re, sys
t = sys.stdin.read()
print("Bildschirm danach geleert:", "\x1b[3J" in t.split("notiert")[-1] if "notiert" in t else False, file=sys.stderr)
for zugang, adresse, pw in re.findall(r"\n  (\S[^\n]*?)  \((https://[^)]+)\)\r?\n    Benutzer: hausmeister\r?\n    Passwort: (\S+)", t):
    print(json.dumps({"zugang": zugang, "adresse": adresse, "benutzer": "hausmeister", "passwort": pw}))
' > "$out"
"$V" ssh "$vm" "sudo sh -c 'grep -v -a \"Passwort:\" $log | grep -a -E \"Schritt|Erfolgreich|Abgebrochen|Initialpass\" | tr -d \"\\r\" | tail -5; rm -f $log /root/eingabe; pkill -f \"^sleep 3600\" || true'"
echo "Zugangsdaten (Labor): $(wc -l < "$out") Einträge in $out"
