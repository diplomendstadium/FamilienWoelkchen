#!/bin/sh
# Startet in einer Ziel-VM das signierte Startskript eines Testbuilds und
# bestätigt die Firewall-/SSH-Änderung wie ein Betreiber aus einer zweiten,
# neuen SSH-Verbindung. Ausgabe in der VM: /home/labor/install-N.log
# Aufruf: installieren.sh VM FREIGABE_DIR LAUFNR [--nicht-bestaetigen] [--] [Installer-Optionen]
set -eu
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
vm=$1; rel=$2; nr=$3; shift 3
confirm=1
if [ "${1:-}" = "--nicht-bestaetigen" ]; then confirm=0; shift; fi
[ "${1:-}" = "--" ] && shift
L=${FW_LABOR:-$HOME/.cache/fw-labor}/s1
fp=$(ssh-keygen -l -E sha256 -f "$here/../../../.testkeys/testbuild_ed25519.pub" | awk '{print $2}')
"$here/vm.sh" ssh "$vm" 'rm -rf /home/labor/freigabe && mkdir -p /home/labor/freigabe'
for f in "$rel"/*; do
	case $(basename "$f") in allowed_signers.*) continue ;; esac
	"$here/vm.sh" scp "$vm" "$f" vm:/home/labor/freigabe/
done
"$here/vm.sh" scp "$vm" "$L/testlabor.json" vm:/home/labor/testlabor.json
log=/home/labor/install-$nr.log
"$here/vm.sh" ssh "$vm" "rm -f $log $log.rc; sudo sh -c 'cd /home/labor/freigabe && (sh familienwoelkchen-install.sh --nicht-interaktiv --fingerprint-bestaetigt $fp --testlabor /home/labor/testlabor.json $* > $log 2>&1; echo \$? > $log.rc) </dev/null >/dev/null 2>&1 &'"
confirmed=0
while :; do
	sleep 5
	if "$here/vm.sh" ssh "$vm" "test -f $log.rc" 2>/dev/null; then break; fi
	if [ $confirm -eq 1 ] && [ $confirmed -eq 0 ] && "$here/vm.sh" ssh "$vm" "grep -q 'ssh-bestaetigen' $log" 2>/dev/null; then
		sleep 2
		"$here/vm.sh" ssh "$vm" "sudo familienwoelkchen install --ssh-bestaetigen" && confirmed=1
	fi
done
rc=$("$here/vm.sh" ssh "$vm" "cat $log.rc")
echo "Installation $nr in $vm beendet mit Exitcode $rc"
exit 0
