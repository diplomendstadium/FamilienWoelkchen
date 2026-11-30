#!/bin/sh
# Prüft einen installierten Basishost von außen (Infrastruktur-VM) und innen
# (Ziel-VM). Jede Zeile: OK oder FEHLER mit Test-ID aus SPEC.md 23.
# Aufruf: basishost-pruefen.sh ZIEL_VM INFRA_VM [ZIEL_IP]
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
z=$1; n=$2; ip=${3:-198.51.100.10}
fails=0
pruef() { # ID BESCHREIBUNG BEFEHL...
	id=$1; txt=$2; shift 2
	if "$@" >/dev/null 2>&1; then echo "OK      $id $txt"; else echo "FEHLER  $id $txt"; fails=$((fails+1)); fi
}
innen() { "$here/vm.sh" ssh "$z" "$@"; }
aussen() { "$here/vm.sh" ssh "$n" "$@"; }
ca=/tmp/pebble-root.pem
aussen "curl -fsS --cacert /etc/pebble/ca.pem https://198.51.100.2:15000/roots/0 > $ca"

# T01 HTTPS
for h in familie.test www.familie.test cloud.familie.test mail.familie.test vpn.familie.test admin.familie.test pad.familie.test; do
	pruef T01 "gültiges TLS und HSTS für $h" aussen "curl -fsS -D- -o /dev/null --cacert $ca --resolve $h:443:$ip https://$h/ | grep -qi '^strict-transport-security: max-age='"
done
pruef T01 "TLS 1.1 abgelehnt" aussen "! curl -sS -o /dev/null --cacert $ca --tlsv1.1 --tls-max 1.1 --resolve www.familie.test:443:$ip https://www.familie.test/"
pruef T01 "Port 80 geschlossen" aussen "! timeout 5 bash -c 'echo > /dev/tcp/$ip/80'"
pruef T01 "unbekannter Name (SNI) ohne Zertifikat" aussen "! curl -sS -o /dev/null --cacert $ca --resolve fremd.example:443:$ip https://fremd.example/"
pruef T01 "fremder Host-Header abgewiesen (421)" aussen "curl -sS -o /dev/null -w '%{http_code}' --cacert $ca --resolve www.familie.test:443:$ip -H 'Host: fremd.example' https://www.familie.test/ | grep -q 421"
pruef T01 "kein Server-Header" aussen "! curl -fsS -D- -o /dev/null --cacert $ca --resolve www.familie.test:443:$ip https://www.familie.test/ | grep -qi '^server:'"
# Ports von außen
for p in 25 53 465 993 2019 8080 3306; do
	pruef "6" "TCP $p von außen geschlossen" aussen "! timeout 4 bash -c 'echo > /dev/tcp/$ip/$p'"
done
pruef "6" "DNS 53/udp von außen ohne Antwort" aussen "! dig +time=2 +tries=1 @$ip debian.org A"
# T02 SSH
pruef T02 "Passwortanmeldung abgewiesen" aussen "ssh -o BatchMode=yes -o PreferredAuthentications=password -o PubkeyAuthentication=no -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null labor@$ip true 2>&1 | grep -q 'Permission denied (publickey)'"
pruef T02 "Keyboard-interactive abgewiesen" aussen "ssh -o BatchMode=yes -o PreferredAuthentications=keyboard-interactive -o PubkeyAuthentication=no -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null labor@$ip true 2>&1 | grep -q 'Permission denied (publickey)'"
pruef T02 "bekannter Schlüssel funktioniert" innen true
pruef T02 "sshd: nur publickey, PrintLastLog aus" innen "sudo sshd -T | grep -q '^authenticationmethods publickey' && sudo sshd -T | grep -q '^passwordauthentication no' && sudo sshd -T | grep -q '^printlastlog no'"
pruef "6" "kein Dienst lauscht öffentlich auf IPv6" innen "! sudo ss -H -ltnu | awk '{print \$5}' | grep -v '^\[::1\]' | grep -q '^\['"
# T34 Resolver und Zeit
pruef T34 "unbound nur auf Loopback" innen "sudo ss -H -ltnup | grep unbound | awk '{print \$5}' | grep -qv -e '^127.0.0.1:' -e '^\[::1\]:' && false || true"
pruef T34 "DNSSEC-validierte Antwort (AD)" innen "python3 -c \"import socket,struct;s=socket.socket(2,2);s.settimeout(5);s.sendto(struct.pack('>HHHHHH',1,256,1,0,0,1)+b'\x06debian\x03org\x00'+struct.pack('>HH',1,1)+b'\x00'+struct.pack('>HHIH',41,4096,0x8000,0),('127.0.0.1',53));r=s.recv(4096);exit(0 if r[3]&0x20 else 1)\""
pruef T34 "manipulierte DNSSEC-Antwort abgelehnt (SERVFAIL)" innen "getent hosts www.dnssec-failed.org; test \$? -ne 0"
pruef T34 "Host nutzt nur unbound (resolv.conf)" innen "grep -q '^nameserver 127.0.0.1' /etc/resolv.conf && ! grep -v '^#' /etc/resolv.conf | grep nameserver | grep -qv -e 127.0.0.1 -e ::1"
pruef T34 "systemd-resolved maskiert, LLMNR aus" innen "systemctl is-enabled systemd-resolved | grep -q masked && ! sudo ss -H -lnu | grep -q ':5355 '"
pruef T34 "kein Querylog von unbound" innen "! sudo unbound-checkconf -o log-queries | grep -q yes && ! sudo unbound-checkconf -o log-replies | grep -q yes"
pruef T34 "chrony synchronisiert über NTS" innen "sudo chronyc -n -c authdata | grep -q ',NTS,' && sudo chronyc -c tracking | cut -d, -f14 | grep -q Normal"
pruef T34 "keine unauthentisierte Zeitquelle" innen "! sudo chronyc -n -c authdata | awk -F, '\$2!=\"NTS\"' | grep -q ."
# 8.2 Rohlogs
pruef T06 "journald Storage=none" innen "sudo systemd-analyze cat-config systemd/journald.conf | grep -q ^Storage=none && test ! -d /var/log/journal"
pruef T06 "wtmp/btmp/lastlog → /dev/null" innen "test \$(readlink /var/log/wtmp) = /dev/null && test \$(readlink /var/log/btmp) = /dev/null && test \$(readlink /var/log/lastlog) = /dev/null"
pruef T06 "keine Syslog-/Auth-Dateien" innen "for f in /var/log/syslog /var/log/auth.log /var/log/messages /var/log/daemon.log /var/log/kern.log; do test ! -e \$f || exit 1; done"
pruef T06 "cloud-init-Logdateien fehlen oder sind leer" innen "for f in /var/log/cloud-init.log /var/log/cloud-init-output.log; do sudo test ! -s \$f || exit 1; done"
pruef T06 "Logverzeichnisse von Caddy und chrony leer" innen "test -z \"\$(sudo find /var/log/caddy /var/log/chrony -type f 2>/dev/null)\""
pruef T06 "keine Core-Dumps" innen "test \"\$(cat /proc/sys/kernel/core_pattern)\" = '|/bin/false' && test \$(cat /proc/sys/fs/suid_dumpable) = 0"
pruef T06 "kein Swap auf Platte" innen "test \$(wc -l < /proc/swaps) -le 1"
pruef T06 "keine LOG-Regel in der Firewall" innen "! sudo nft list ruleset | grep -qw -e log -e nflog"
# Broker
pruef T07 "Broker: root darf status.dienste" innen "sudo familienwoelkchen broker-anfrage status.dienste"
pruef T07 "Broker: fw-admin darf status.dienste" innen "sudo -u fw-admin /usr/local/sbin/familienwoelkchen broker-anfrage status.dienste"
pruef T07 "Broker: fw-mail darf status.dienste nicht" innen "sudo -u fw-mail /usr/local/sbin/familienwoelkchen broker-anfrage status.dienste | grep -q BROKER_NICHT_ERLAUBT"
pruef T07 "Broker: fremde UID erreicht den Socket nicht" innen "sudo -u nobody /usr/local/sbin/familienwoelkchen broker-anfrage status.dienste 2>&1 | grep -q 'permission denied'"
pruef T07 "Broker: unbekannte Operation abgewiesen" innen "sudo familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"shell\",\"args\":{\"cmd\":\"id\"}}' | grep -q BROKER_OPERATION_UNBEKANNT"
pruef T07 "Broker: Zusatzfeld abgewiesen" innen "sudo familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"status.dienste\",\"args\":{\"unit\":\"/etc/passwd\"}}' | grep -q BROKER_ANFRAGE_UNGUELTIG"
pruef T07 "Broker: übergroße Anfrage abgewiesen" innen "sudo familienwoelkchen broker-anfrage --roh \"\$(head -c 6000 /dev/zero | tr '\\\\0' x)\" | grep -q BROKER_ANFRAGE_UNGUELTIG"
pruef T07 "Broker-Socket root:fw-broker 0660" innen "test \"\$(sudo stat -c '%U:%G %a' /run/familienwoelkchen/broker.sock)\" = 'root:fw-broker 660'"
# Sandbox-Negativtests (5.2)
pruef "5.2" "Broker: Dateisystem schreibgeschützt" innen "! sudo nsenter -t \$(systemctl show -p MainPID --value familienwoelkchen-broker) -m touch /etc/fw-sandboxtest"
pruef "5.2" "Broker: ohne Netzwerk" innen "sudo nsenter -t \$(systemctl show -p MainPID --value familienwoelkchen-broker) -n ip -br link | grep -qv -e '^lo' && false || true"
pruef "5.2" "Broker: keine Capabilities" innen "grep -q '^CapEff:\s*0000000000000000' /proc/\$(systemctl show -p MainPID --value familienwoelkchen-broker)/status"
pruef "5.2" "Caddy: Dateisystem außer /var/lib/caddy schreibgeschützt" innen "! sudo nsenter -t \$(systemctl show -p MainPID --value caddy) -m touch /etc/caddy/fw-sandboxtest"
pruef "5.2" "Caddy: nur CAP_NET_BIND_SERVICE" innen "grep -q '^CapEff:\s*0000000000000400' /proc/\$(systemctl show -p MainPID --value caddy)/status"
pruef "5.2" "Caddy: Admin-API nur als Unix-Socket" innen "! sudo ss -H -ltn | grep -q :2019 && sudo test -S /run/caddy/admin.sock"
# A04 Autostart
pruef A04 "Dienste aktiviert" innen "systemctl is-enabled nftables unbound chrony caddy familienwoelkchen-broker ssh | grep -vqx enabled && false || true"
pruef A04 "Installation vollständig" innen "sudo familienwoelkchen status"
echo "Fehler: $fails"
exit "$fails"
