#!/bin/sh
# Läuft als root in der Infrastruktur-VM (Labor-IPs 198.51.100.2 und .3):
# autoritativer Nameserver mit DNSSEC-signierter Testzone familie.test,
# Pebble als lokale ACME-CA (TLS-ALPN-01 auf Port 443 der Ziele) und zwei
# SMTP-Gegenstellen, die nur begrüßen (Prüfziele für Port 25 ausgehend).
set -eu
export DEBIAN_FRONTEND=noninteractive
apt-get -q update >/dev/null
apt-get -q -y --no-install-recommends install bind9 bind9-dnsutils >/dev/null
install -d -m 755 /etc/pebble /usr/local/bin
install -m 755 /home/labor/pebble /usr/local/bin/pebble
install -m 644 /home/labor/api.pem /etc/pebble/api.pem
install -m 644 /home/labor/api.key /etc/pebble/api.key
install -m 644 /home/labor/labor-ca.pem /etc/pebble/ca.pem
cat > /etc/pebble/config.json <<J
{"pebble": {"listenAddress": "198.51.100.2:14000", "managementListenAddress": "198.51.100.2:15000",
 "certificate": "/etc/pebble/api.pem", "privateKey": "/etc/pebble/api.key",
 "httpPort": 5002, "tlsPort": 443, "ocspResponderURL": "", "externalAccountBindingRequired": false,
 "retryAfter": {"authz": 3, "order": 5}, "keyAlgorithm": "ecdsa",
 "profiles": {"default": {"description": "Labor", "validityPeriod": 7776000}}}}
J
cat > /etc/systemd/system/pebble.service <<U
[Unit]
Description=Pebble ACME-Test-CA (Labor)
After=named.service
[Service]
Environment=PEBBLE_VA_NOSLEEP=1 PEBBLE_WFE_NONCEREJECT=0 PEBBLE_AUTHZREUSE=0
ExecStart=/usr/local/bin/pebble -config /etc/pebble/config.json -dnsserver 198.51.100.2:53
DynamicUser=yes
[Install]
WantedBy=multi-user.target
U
cat > /usr/local/bin/smtp-gruss.py <<'P'
import socketserver, sys
class H(socketserver.StreamRequestHandler):
    def handle(self):
        self.wfile.write(b"220 labor-mx ESMTP\r\n")
        self.rfile.readline(1000)
        self.wfile.write(b"221 bye\r\n")
socketserver.ThreadingTCPServer.allow_reuse_address = True
socketserver.ThreadingTCPServer((sys.argv[1], 25), H).serve_forever()
P

cat > /etc/systemd/system/smtp-gruss@.service <<U
[Unit]
Description=SMTP-Begrüßung %i (Labor)
After=network-online.target
[Service]
ExecStart=/usr/bin/python3 /usr/local/bin/smtp-gruss.py %i
Restart=always
[Install]
WantedBy=multi-user.target
U

cat > /etc/bind/named.conf.options <<O
options {
	directory "/var/cache/bind";
	listen-on { 198.51.100.2; 127.0.0.1; };
	listen-on-v6 { none; };
	recursion no;
	allow-query { any; };
	dnssec-validation no;
};
O
cat > /etc/bind/named.conf.local <<Z
zone "familie.test" { type primary; file "/var/lib/bind/familie.test.zone"; dnssec-policy default; inline-signing yes; };
Z
install -m 755 /home/labor/zone-setzen.sh /usr/local/bin/zone-setzen
zone-setzen standard
systemctl daemon-reload
systemctl enable --now pebble.service smtp-gruss@198.51.100.2.service smtp-gruss@198.51.100.3.service >/dev/null 2>&1
systemctl restart named
sleep 3
i=0; until dig +short @127.0.0.1 familie.test DNSKEY | grep -q .; do i=$((i+1)); [ $i -lt 30 ] || break; sleep 1; done
echo "Infrastruktur bereit"
