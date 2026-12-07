#!/bin/sh
# Läuft als root auf der Anbieter-VM (Labor-IP 198.51.100.20): bildet einen
# kommerziellen VPN-Anbieter nach – WireGuard-Server mit NAT ins Labornetz und
# ins Internet (QEMU-Uplink) und ein DNS-Server nur im Tunnel, der einen Namen
# kennt, den sonst niemand auflöst (nur-beim-anbieter.test). Schreibt die
# Kundenkonfiguration nach /home/labor/kunde.conf (wie sie ein Anbieter zum
# Herunterladen anbietet). Nur Labor, kein Produktcode.
#   anbieter-vm.sh einrichten | auf | ab | sperren | entsperren
set -eu
case $1 in
einrichten)
	export DEBIAN_FRONTEND=noninteractive
	apt-get -q update >/dev/null
	apt-get -q -y --no-install-recommends install wireguard-tools dnsmasq nftables >/dev/null
	systemctl stop dnsmasq
	umask 077; mkdir -p /etc/wireguard /root/anb
	wg genkey > /root/anb/srv.key; wg pubkey < /root/anb/srv.key > /root/anb/srv.pub
	wg genkey > /root/anb/kunde.key; wg pubkey < /root/anb/kunde.key > /root/anb/kunde.pub
	cat > /etc/wireguard/wg0.conf <<C
[Interface]
Address = 10.99.0.1/24
ListenPort = 51820
PrivateKey = $(cat /root/anb/srv.key)

[Peer]
PublicKey = $(cat /root/anb/kunde.pub)
AllowedIPs = 10.99.0.2/32
C
	echo 'net.ipv4.ip_forward = 1' > /etc/sysctl.d/90-anbieter.conf; sysctl -q -p /etc/sysctl.d/90-anbieter.conf
	cat > /etc/nftables.conf <<N
flush ruleset
table inet anbieter {
	chain nach { type nat hook postrouting priority srcnat; ip saddr 10.99.0.0/24 oifname != "wg0" masquerade; }
}
N
	systemctl enable -q --now nftables; nft -f /etc/nftables.conf
	cat > /etc/dnsmasq.d/anbieter.conf <<D
listen-address=10.99.0.1
bind-dynamic
except-interface=lo
no-resolv
no-hosts
server=10.0.2.3
address=/nur-beim-anbieter.test/192.0.2.77
log-queries
log-facility=/var/log/dnsmasq-anbieter.log
D
	sed -i 's/^#\?IGNORE_RESOLVCONF=.*/IGNORE_RESOLVCONF=yes/' /etc/default/dnsmasq 2>/dev/null || true
	systemctl enable -q wg-quick@wg0; systemctl restart wg-quick@wg0; systemctl restart dnsmasq
	umask 022
	cat > /home/labor/kunde.conf <<K
[Interface]
PrivateKey = $(cat /root/anb/kunde.key)
Address = 10.99.0.2/32
DNS = 10.99.0.1

[Peer]
PublicKey = $(cat /root/anb/srv.pub)
Endpoint = 198.51.100.20:51820
AllowedIPs = 0.0.0.0/0, ::/0
K
	chown labor /home/labor/kunde.conf; chmod 600 /home/labor/kunde.conf
	echo "Anbieter bereit";;
auf) systemctl start wg-quick@wg0;;
ab) systemctl stop wg-quick@wg0;;
sperren)
	nft add table inet sperre
	nft add chain inet sperre ein '{ type filter hook input priority -10; }'
	nft add rule inet sperre ein udp dport 51820 drop;;
entsperren) nft delete table inet sperre 2>/dev/null || true;;
esac
