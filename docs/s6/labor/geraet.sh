#!/bin/sh
# WireGuard-Testgerät als Netznamensraum auf der Infrastruktur-VM (nur Labor,
# als root). Die WireGuard-Schnittstelle entsteht im Wurzelnamensraum und wird
# danach verschoben: Ihr UDP-Socket bleibt im Labornetz, der gesamte Verkehr
# des Namensraums läuft durch den Tunnel (wie ein Gerät mit vollem Tunnel).
#   geraet.sh auf NAME KONF   KONF: Gerätekonfiguration mit eingesetztem Schlüssel
#   geraet.sh ab NAME
set -eu
cmd=$1; n=$2; w="w-$n"
case $cmd in
auf)
	konf=$3
	ip netns del "$n" 2>/dev/null || true
	ip link del "$w" 2>/dev/null || true
	ip netns add "$n"
	ip -n "$n" link set lo up
	ip link add "$w" type wireguard
	ip link set "$w" netns "$n"
	# Der Endpunkt vpn.familie.test steht nur in der Testzone; die
	# Infrastruktur-VM fragt sie nicht, daher die Laboradresse des Ziels.
	t=$(mktemp -d); cp "$konf" "$t/$w.conf"
	wg-quick strip "$t/$w.conf" | sed 's/^Endpoint = .*:\([0-9]*\)$/Endpoint = 198.51.100.10:\1/' > "$t/wg"
	ip netns exec "$n" wg setconf "$w" "$t/wg"
	for a in $(sed -n 's/^Address = //p' "$konf" | tr ',' ' '); do ip -n "$n" address add "$a" dev "$w"; done
	ip -n "$n" link set "$w" mtu "$(sed -n 's/^MTU = //p' "$konf")" up
	ip -n "$n" route add default dev "$w"
	ip -n "$n" -6 route add default dev "$w"
	mkdir -p "/etc/netns/$n"
	sed -n 's/^DNS = //p' "$konf" | tr ',' '\n' | sed 's/^ *//; s/^/nameserver /' > "/etc/netns/$n/resolv.conf"
	rm -rf "$t";;
ab)
	ip netns del "$n" 2>/dev/null || true
	rm -rf "/etc/netns/$n";;
*)
	echo "Aufruf: geraet.sh auf NAME KONF | ab NAME" >&2; exit 2;;
esac
