#!/bin/sh
# S3-Variante von docs/s2/labor/installieren.sh mit wählbarem Laborprofil
# (FW_LABOR_PROFIL, Standard wie S2). Nichtinteraktive Installation mit
# mit ausdrücklichem Ausgabekanal für die Initialpasswörter (Dateideskriptor 3
# nach /root/zugangsdaten-N.json, Modus 0600). Bestätigt die Firewall-/SSH-
# Änderung aus einer zweiten, neuen SSH-Verbindung.
# Aufruf: installieren.sh VM FREIGABE_DIR LAUFNR [--] [Installer-Optionen]
set -eu
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
V=$here/../../s1/labor/vm.sh
vm=$1; rel=$2; nr=$3; shift 3
[ "${1:-}" = "--" ] && shift
L=${FW_LABOR:-$HOME/.cache/fw-labor}/s2
prof=${FW_LABOR_PROFIL:-$L/testlabor.json}
fp=$(ssh-keygen -l -E sha256 -f "$here/../../../.testkeys/testbuild_ed25519.pub" | awk '{print $2}')
"$V" ssh "$vm" 'rm -rf /home/labor/freigabe && mkdir -p /home/labor/freigabe'
for f in "$rel"/*; do
	case $(basename "$f") in allowed_signers.*) continue ;; esac
	"$V" scp "$vm" "$f" vm:/home/labor/freigabe/
done
"$V" scp "$vm" "$prof" vm:/home/labor/testlabor.json
log=/home/labor/install-$nr.log
z=/root/zugangsdaten-$nr.json
"$V" ssh "$vm" "rm -f $log $log.rc; sudo sh -c '(umask 077; : > $z); cd /home/labor/freigabe && (sh familienwoelkchen-install.sh --nicht-interaktiv --fingerprint-bestaetigt $fp --testlabor /home/labor/testlabor.json --zugangsdaten-fd 3 $* > $log 2>&1 3>$z; echo \$? > $log.rc) </dev/null >/dev/null 2>&1 &'"
confirmed=0
while :; do
	sleep 5
	if "$V" ssh "$vm" "test -f $log.rc" 2>/dev/null; then break; fi
	if [ $confirmed -eq 0 ] && "$V" ssh "$vm" "grep -q 'ssh-bestaetigen' $log" 2>/dev/null; then
		sleep 2
		"$V" ssh "$vm" "sudo familienwoelkchen install --ssh-bestaetigen" && confirmed=1
	fi
done
rc=$("$V" ssh "$vm" "cat $log.rc")
echo "Installation $nr in $vm beendet mit Exitcode $rc"
