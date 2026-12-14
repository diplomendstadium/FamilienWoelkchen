#!/bin/sh
# Läuft als root auf der Anbieter-VM (Labor-IP 198.51.100.20): bildet einen
# kommerziellen VPN-Anbieter mit fünf Servern nach – WireGuard-Server wgN
# (10.9N.0.1, Port 5182N) mit NAT ins Labornetz und über den QEMU-Uplink ins
# Internet, dazu ein DNS-Server nur in den Tunneln (dnsmasq, leitet an den
# Uplink weiter). Server 5 ist zum Kunden hin auf 8 Mbit/s gedrosselt, damit
# die Speedtests eine eindeutig langsamste Verbindung finden. Schreibt die
# Kundenkonfigurationen nach /home/labor/kundeN.conf. Nur Labor (v1.9).
#   anbieter-vm.sh einrichten | zaehler
set -eu
case $1 in
einrichten)
	export DEBIAN_FRONTEND=noninteractive
	apt-get -q update >/dev/null
	apt-get -q -y --no-install-recommends install wireguard-tools dnsmasq nftables iproute2 >/dev/null
	systemctl stop dnsmasq
	umask 077; mkdir -p /etc/wireguard /root/anb
	listen=""
	for n in 1 2 3 4 5; do
		wg genkey > /root/anb/srv$n.key; wg pubkey < /root/anb/srv$n.key > /root/anb/srv$n.pub
		wg genkey > /root/anb/kunde$n.key; wg pubkey < /root/anb/kunde$n.key > /root/anb/kunde$n.pub
		cat > /etc/wireguard/wg$n.conf <<C
[Interface]
Address = 10.9$n.0.1/24
ListenPort = 5182$n
PrivateKey = $(cat /root/anb/srv$n.key)

[Peer]
PublicKey = $(cat /root/anb/kunde$n.pub)
AllowedIPs = 10.9$n.0.2/32
C
		listen="$listen${listen:+,}10.9$n.0.1"
	done
	echo 'net.ipv4.ip_forward = 1' > /etc/sysctl.d/90-anbieter.conf; sysctl -q -p /etc/sysctl.d/90-anbieter.conf
	cat > /etc/nftables.conf <<N
flush ruleset
table inet anbieter {
	chain nach {
		type nat hook postrouting priority srcnat;
		ip saddr { 10.91.0.0/24, 10.92.0.0/24, 10.93.0.0/24, 10.94.0.0/24, 10.95.0.0/24 } oifname != { "wg1", "wg2", "wg3", "wg4", "wg5" } masquerade
	}
}
N
	systemctl enable -q --now nftables; nft -f /etc/nftables.conf
	cat > /etc/dnsmasq.d/anbieter.conf <<D
listen-address=$listen
bind-dynamic
except-interface=lo
no-resolv
no-hosts
server=10.0.2.3
D
	sed -i 's/^#\?IGNORE_RESOLVCONF=.*/IGNORE_RESOLVCONF=yes/' /etc/default/dnsmasq 2>/dev/null || true
	for n in 1 2 3 4 5; do systemctl enable -q wg-quick@wg$n; systemctl restart wg-quick@wg$n; done
	tc qdisc replace dev wg5 root tbf rate 8mbit burst 64kb latency 400ms
	systemctl restart dnsmasq
	umask 022
	for n in 1 2 3 4 5; do
		cat > /home/labor/kunde$n.conf <<K
[Interface]
PrivateKey = $(cat /root/anb/kunde$n.key)
Address = 10.9$n.0.2/32
DNS = 10.9$n.0.1

[Peer]
PublicKey = $(cat /root/anb/srv$n.pub)
Endpoint = 198.51.100.20:5182$n
AllowedIPs = 0.0.0.0/0, ::/0
K
		chown labor /home/labor/kunde$n.conf; chmod 600 /home/labor/kunde$n.conf
	done
	echo "Anbieter bereit (5 Server, wg5 gedrosselt)";;
zaehler)
	# Bytes, die jeder Server zum Kunden geschickt hat (Download durch den Tunnel).
	for n in 1 2 3 4 5; do echo "$n $(wg show wg$n transfer | awk '{print $3}')"; done;;
esac
