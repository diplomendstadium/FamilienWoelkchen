#!/bin/sh
# Läuft als root auf der Anbieter-VM (Labor-IPs 198.51.100.20 und .21): bildet
# einen kommerziellen VPN-Anbieter mit zwei Servern nach – je ein
# WireGuard-Server (wg1: 10.99.0.1, Port 51821, Ausgang 198.51.100.20;
# wg2: 10.98.0.1, Port 51822, Ausgang 198.51.100.21) mit NAT ins Labornetz und
# ins Internet (QEMU-Uplink) und ein DNS-Server nur in den Tunneln, der einen
# Namen kennt, den sonst niemand auflöst (nur-beim-anbieter.test). Schreibt die
# Kundenkonfigurationen nach /home/labor/kunde1.conf und kunde2.conf (wie sie
# ein Anbieter zum Herunterladen anbietet). Nur Labor, kein Produktcode.
#   anbieter-vm.sh einrichten | auf N | ab N | sperren N | entsperren N
set -eu
netz() { [ "$1" = 1 ] && echo 10.99.0 || echo 10.98.0; }
case $1 in
einrichten)
	export DEBIAN_FRONTEND=noninteractive
	apt-get -q update >/dev/null
	apt-get -q -y --no-install-recommends install wireguard-tools dnsmasq nftables >/dev/null
	systemctl stop dnsmasq
	umask 077; mkdir -p /etc/wireguard /root/anb
	for n in 1 2; do
		wg genkey > /root/anb/srv$n.key; wg pubkey < /root/anb/srv$n.key > /root/anb/srv$n.pub
		wg genkey > /root/anb/kunde$n.key; wg pubkey < /root/anb/kunde$n.key > /root/anb/kunde$n.pub
		cat > /etc/wireguard/wg$n.conf <<C
[Interface]
Address = $(netz $n).1/24
ListenPort = 5182$n
PrivateKey = $(cat /root/anb/srv$n.key)

[Peer]
PublicKey = $(cat /root/anb/kunde$n.pub)
AllowedIPs = $(netz $n).2/32
C
	done
	echo 'net.ipv4.ip_forward = 1' > /etc/sysctl.d/90-anbieter.conf; sysctl -q -p /etc/sysctl.d/90-anbieter.conf
	ens=$(ip -o -4 addr | awk '$4 ~ /^198\.51\.100\.20\// {print $2}')
	cat > /etc/nftables.conf <<N
flush ruleset
table inet anbieter {
	chain nach {
		type nat hook postrouting priority srcnat;
		ip saddr 10.99.0.0/24 oifname "$ens" snat ip to 198.51.100.20
		ip saddr 10.98.0.0/24 oifname "$ens" snat ip to 198.51.100.21
		ip saddr { 10.99.0.0/24, 10.98.0.0/24 } oifname != { "$ens", "wg1", "wg2" } masquerade
	}
}
N
	systemctl enable -q --now nftables; nft -f /etc/nftables.conf
	cat > /etc/dnsmasq.d/anbieter.conf <<D
listen-address=10.99.0.1,10.98.0.1
bind-dynamic
except-interface=lo
no-resolv
no-hosts
server=10.0.2.3
address=/nur-beim-anbieter.test/192.0.2.77
log-queries=extra
log-facility=/var/log/dnsmasq-anbieter.log
D
	sed -i 's/^#\?IGNORE_RESOLVCONF=.*/IGNORE_RESOLVCONF=yes/' /etc/default/dnsmasq 2>/dev/null || true
	for n in 1 2; do systemctl enable -q wg-quick@wg$n; systemctl restart wg-quick@wg$n; done
	systemctl restart dnsmasq
	umask 022
	for n in 1 2; do
		cat > /home/labor/kunde$n.conf <<K
[Interface]
PrivateKey = $(cat /root/anb/kunde$n.key)
Address = $(netz $n).2/32
DNS = $(netz $n).1

[Peer]
PublicKey = $(cat /root/anb/srv$n.pub)
Endpoint = 198.51.100.2$((n - 1)):5182$n
AllowedIPs = 0.0.0.0/0, ::/0
K
		chown labor /home/labor/kunde$n.conf; chmod 600 /home/labor/kunde$n.conf
	done
	echo "Anbieter bereit";;
auf) systemctl start wg-quick@wg$2; systemctl restart dnsmasq;;
ab) systemctl stop wg-quick@wg$2;;
sperren)
	nft add table inet sperre$2
	nft add chain inet sperre$2 ein '{ type filter hook input priority -10; }'
	nft add rule inet sperre$2 ein udp dport 5182$2 drop;;
entsperren) nft delete table inet sperre$2 2>/dev/null || true;;
esac
