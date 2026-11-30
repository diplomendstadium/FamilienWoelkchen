#!/bin/sh
# S0-Nachweis DNS-Zähler und Tor-DNS (Labor-VM). fw-dnsfilter läuft als eigener Benutzer;
# nftables protokolliert jede neue ausgehende Verbindung dieses Benutzers außer zu 127.0.0.0/8.
set -u
id fwdns >/dev/null 2>&1 || sudo useradd -r -s /usr/sbin/nologin fwdns
U=$(id -u fwdns)
sudo nft delete table inet labordns 2>/dev/null
sudo nft -f - <<N
table inet labordns { chain out { type filter hook output priority 0;
  meta skuid $U ip daddr != 127.0.0.0/8 log prefix "FWDNS-DIREKT " counter
  meta skuid $U meta nfproto ipv6 log prefix "FWDNS-DIREKT6 " counter
}
}
N
L=${1:-$(ls /srv/listen/L*.txt | tr '\n' ',' | sed 's/,$//')}
sudo -u fwdns /usr/local/bin/fw-dnsfilter -listen-lists "$L" > /tmp/fwdns.out 2>&1 &
until ss -lun | grep -q ":5354 "; do sleep 1; done; until ss -lun | grep -q ":5353 " >/dev/null 2>&1; do sleep 1; done
P=$(pgrep -u fwdns -x fw-dnsfilter); grep "Listen geladen" /tmp/fwdns.out
echo "RSS nach Laden der sechs Listen: $(( $(awk '/VmRSS/{print $2}' /proc/$P/status) / 1024 )) MiB, offene Dateien: $(sudo ls /proc/$P/fd | wc -l)"
q(){ printf '%-44s %s\n' "$1" "$(dig +time=20 +tries=1 $2 | grep -oE 'status: [A-Z]+' )"; }
G=$(awk '$1=="0.0.0.0" && $2!="0.0.0.0"{print $2; exit}' /srv/listen/L1.txt)
q "normal, gesperrt ($G)"                      "@127.0.0.1 -p 5353 $G"
q "normal, example.org (weitergeleitet)"        "@127.0.0.1 -p 5353 example.org"
q "normal, example.org (Cache)"                 "@127.0.0.1 -p 5353 example.org"
q "normal, nicht existent (Upstream-NXDOMAIN)"  "@127.0.0.1 -p 5353 fw-s0-gibt-es-nicht-$(date +%s).de"
q "normal, zweiter Peer 127.0.0.2"              "@127.0.0.1 -p 5353 -b 127.0.0.2 debian.org"
q "tor, debian.org A"                            "@127.0.0.1 -p 5354 debian.org"
q "tor, debian.org A (Cache)"                    "@127.0.0.1 -p 5354 debian.org"
q "tor, gesperrt ($G)"                           "@127.0.0.1 -p 5354 $G"
q "tor, MX (Tor: NOTIMP)"                        "@127.0.0.1 -p 5354 MX debian.org"
sudo systemctl stop tor@default
q "tor, Tor gestoppt"                            "@127.0.0.1 -p 5354 wikipedia.org"
sudo systemctl start tor@default
sudo kill -USR1 $P; sleep 1
echo "=== Zähler (nur Summen, keine Namen)"; grep -E "^(peer|profil|gesamt|speicher)" /tmp/fwdns.out
echo "=== direkte Verbindungen von fw-dnsfilter (erwartet 0, Upstreams nur lokal)"
sudo nft list table inet labordns | grep -o "counter packets [0-9]*" | tr '\n' ' '; echo
sudo kill $P
