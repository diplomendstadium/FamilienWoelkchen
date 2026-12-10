#!/bin/sh
# Testbuild auf einem echten Server installieren (Abnahme nach SPEC.md 22.3).
# Ohne Laborprofil: echte DNS-Auflösung, Zertifikate von Let's Encrypt.
# Die Initialpasswörter gehen in eine Datei auf dem Server (root, 0600), die nur
# der Herausgeber liest. Bestätigt die Firewall-/SSH-Änderung aus einer zweiten,
# neuen SSH-Verbindung.
# Aufruf: installieren.sh SCHLUESSEL ROOT@HOST FREIGABE_DIR [Installer-Optionen]
# Domains, Adressen und Schlüssel stehen nie im Repository; sie kommen nur als
# Argumente.
set -eu
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
key=$1; ziel=$2; rel=$3; shift 3
kh=${FW_ECHT_KNOWN_HOSTS:-$HOME/.ssh/known_hosts_fw_echt2}
s() { ssh -i "$key" -o BatchMode=yes -o IdentitiesOnly=yes -o UserKnownHostsFile="$kh" -o LogLevel=ERROR -o ConnectTimeout=15 "$ziel" "$@"; }
fp=$(ssh-keygen -l -E sha256 -f "$here/../../../.testkeys/testbuild_ed25519.pub" | awk '{print $2}')
s 'rm -rf /root/fw-freigabe && mkdir -p /root/fw-freigabe'
for f in "$rel"/*; do
	case $(basename "$f") in allowed_signers.*) continue ;; esac
	scp -q -i "$key" -o BatchMode=yes -o IdentitiesOnly=yes -o UserKnownHostsFile="$kh" -o LogLevel=ERROR "$f" "$ziel:/root/fw-freigabe/"
done
log=/root/fw-install.log
z=/root/zugangsdaten.txt
# Der startende SSH-Aufruf kehrt erst zurück, wenn der Installer endet; er läuft
# deshalb hier im Hintergrund, damit die Bestätigung rechtzeitig kommt.
s "rm -f $log $log.rc; (umask 077; : >> $z); cd /root/fw-freigabe && setsid sh -c '(sh familienwoelkchen-install.sh --nicht-interaktiv --fingerprint-bestaetigt $fp --zugangsdaten-fd 3 $* > $log 2>&1 3>>$z; echo \$? > $log.rc)' </dev/null >/dev/null 2>&1 &" </dev/null >/dev/null 2>&1 &
sleep 15
bestaetigt=0
while :; do
	sleep 10
	if s "test -f $log.rc" 2>/dev/null; then break; fi
	if [ $bestaetigt -eq 0 ] && s "grep -q 'ssh-bestaetigen' $log"; then
		sleep 2
		echo "$(date -u +%T) Bestätigung aus neuer SSH-Verbindung"
		s "familienwoelkchen install --ssh-bestaetigen" && bestaetigt=1
	fi
done
echo "Installation auf ${ziel#*@} beendet mit Exitcode $(s "cat $log.rc")"
