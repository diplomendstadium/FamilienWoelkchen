#!/bin/sh
# S6-Abnahme (WireGuard und DNS-Filter) auf lokalen Labor-VMs mit Testbuild
# (kein Produktcode): Installation, Dienste und Sandbox, Firewall, Selbsttest,
# echte WireGuard-Geräte als Netznamensräume auf der Infrastruktur-VM (voller
# Tunnel, Internet, DNS), kein offener Resolver, Fälschungsschutz, keine
# Verbindungen zwischen Geräten und in private Netze, IPv6 geschlossen
# gesperrt, Torrent-Regeln und Ausnahme, Widerruf und Ablauf mit laufender
# Verbindung, Ablauf beim Start, DNS-Zählung und Formeln, Freigaben,
# Listenfehler behalten den alten Stand, DoH-Rangfolge, Notanker und Cache,
# kein unverschlüsseltes DNS des Filters, Datensparsamkeit, Sicherung und
# Wiederherstellung mit Freigabe, Abwahl der Filterlisten im Adminbereich,
# Neustart und Messwerte (L7, RAM, Paketversionen).
# Voraussetzung wie docs/s6/labor/README.md. Aufruf: abnahme.sh FREIGABE_DIR
# OHNE_INSTALLATION=1 nutzt die laufende Ziel-VM s6-ziel.
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
V=$here/../../s1/labor/vm.sh
S3=$here/../../s3/labor
rel=$1; z=s6-ziel; n=s1-netz
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
fails=0
pruef() { if [ "$1" = 0 ]; then echo "OK      $2"; else echo "FEHLER  $2"; fails=$((fails+1)); fi; }
innen() { "$V" ssh "$z" "$@"; }
aussen() { "$V" ssh "$n" "$@"; }
br() { innen "sudo familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"$1\",\"args\":${2:-{\}}}'"; }
vs() { innen "sudo python3 /home/labor/sock.py vpn $1 '${2:-{\}}'"; }
ds() { innen "sudo python3 /home/labor/sock.py dns $1 '${2:-{\}}'"; }
feld() { python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print($1)"; }
offen() { br ereignisse.liste | python3 -c "import json,sys; print(' '.join(sorted(r['code']+'/'+r.get('param','') for r in json.load(sys.stdin)['daten'] if not r.get('behoben'))))"; }
warte() { i=0; while [ $i -lt "$1" ]; do sh -c "$2" >/dev/null 2>&1 && return 0; sleep 5; i=$((i+5)); done; return 1; }
auftrag() {
	id=""; k=0; while [ -z "$id" ] && [ $k -lt 120 ]; do
		id=$(br job.starten "{\"art\":\"$1\"}" | feld "d['id']" 2>/dev/null); [ -n "$id" ] || { sleep 5; k=$((k+5)); }
	done
	i=0; while [ $i -lt 600 ]; do
		br job.status "{\"id\":$id}" > "$tmp/js"
		python3 -c "import json,sys; sys.exit(0 if json.load(open('$tmp/js'))['daten']['zustand'] in ('succeeded','failed','cancelled') else 1)" && break
		sleep 3; i=$((i+3))
	done
	python3 -c "import json; d=json.load(open('$tmp/js'))['daten']; print(d['zustand'], d.get('fehlercode','-'))"
}
# neu NAME [ABLAUF]: Gerät anlegen (Schlüssel entsteht auf dem „Gerät“) und als
# Netznamensraum NAME auf der Infrastruktur-VM verbinden.
neu() {
	pub=$(aussen "umask 077; wg genkey > /home/labor/$1.key; wg pubkey < /home/labor/$1.key")
	vs anlegen "{\"name\":\"Labor $1\",\"public_key\":\"$pub\",\"ablauf\":${2:-0}}" > "$tmp/$1.json"
	python3 -c "import json; d=json.load(open('$tmp/$1.json'))['daten']; open('$tmp/$1.conf','w').write(d['konfig']); g=d['geraet']; print(g['id'], g['adressen'][0], g['adressen'][1], g['public_key'])" > "$tmp/$1.id" || { cat "$tmp/$1.json"; return 1; }
	"$V" scp "$n" "$tmp/$1.conf" "vm:/home/labor/$1.conf"
	aussen "sudo sh -c 'sed -i \"s|<PRIVATER_SCHLUESSEL>|\$(cat /home/labor/$1.key)|\" /home/labor/$1.conf; sh /home/labor/geraet.sh auf $1 /home/labor/$1.conf'"
}
gid() { cut -d' ' -f1 "$tmp/$1.id"; }
a4() { cut -d' ' -f2 "$tmp/$1.id"; }
a6() { cut -d' ' -f3 "$tmp/$1.id"; }
gpub() { cut -d' ' -f4 "$tmp/$1.id"; }
# ns NAME BEFEHL…: im Netznamensraum eines Geräts
ns() { g=$1; shift; aussen "sudo ip netns exec $g $*"; }
probe() { g=$1; shift; ns "$g" python3 /home/labor/verbindung.py "$@"; }
# Ziel der Verbindungsproben: zweite Adresse der Infrastruktur-VM über das Internet des Servers
E=198.51.100.3
BT=13426974546f7272656e742070726f746f636f6c0000000000000000$(printf '61%.0s' $(seq 40))
DHT=64313a6164323a696432303a$(printf '62%.0s' $(seq 20))65
UDPTR=000004172710198000000000deadbeef
CR="--resolve vpn.familie.test:443:198.51.100.10 --resolve admin.familie.test:443:198.51.100.10 --cacert /home/labor/pebble.pem"
# Selbsttestpunkte dieser Stufe (plus Portprüfung wegen des Kernel-Sockets von WireGuard)
STB="Adressen und Ports – Freie Ports|VPN – |DNS-Filter – |Firewall – "
ST="^ *\\[[^]]*\\] ($STB)"
dig1() { g=$1; shift; ns "$g" dig +time=4 +tries=1 "$@" 2>&1; }
rcode() { sed -n 's/.*status: \([A-Z]*\),.*/\1/p' | head -1; }
statistik() { ds status | python3 -c "import json,sys; s=json.load(sys.stdin)['daten']['statistik']; a=s['adresse24'].get('$1',{}); print(' '.join(str(a.get(k,0)) for k in ('eingang','gesperrt','cache','weitergeleitet','fehler')))"; }

if [ "${OHNE_INSTALLATION:-}" != 1 ]; then
	echo "== Frische Ziel-VM und Installation"
	"$V" rm "$z" 2>/dev/null; "$V" start "$z" 4096 2247 40 198.51.100.10 | tail -1
	"$S3/installieren.sh" "$z" "$rel" 1 -- --domain familie.test --ipv6 nein | tail -1
fi
pruef $([ "$(innen cat /home/labor/install-1.log.rc)" = 0 ]; echo $?) "Installation mit VPN und DNS-Filter: Exitcode 0"
[ $fails = 0 ] || { innen 'grep -a -v "^{" /home/labor/install-1.log | tail -8'; echo "Abnahme S6: abgebrochen (Installation)"; exit 1; }
python3 -c "import json; print(json.load(open('$HOME/.cache/fw-labor/s2/testlabor.json'))['zertifikat_ca_pem'])" > "$tmp/pebble.pem"
for vm in "$z" "$n"; do "$V" scp "$vm" "$tmp/pebble.pem" vm:/home/labor/pebble.pem; done
"$V" scp "$z" "$here/sock.py" vm:/home/labor/sock.py
for f in geraet.sh verbindung.py listen.py; do "$V" scp "$n" "$here/$f" "vm:/home/labor/$f"; done
# Wiederholung: Geräte früherer Läufe entfernen
vs geraete | python3 -c "import json,sys; [print(g['id']) for g in json.load(sys.stdin)['daten']]" | while read -r id; do vs loeschen "{\"id\":\"$id\"}" > /dev/null; done
for g in a b c d e; do aussen "sudo sh /home/labor/geraet.sh ab $g"; done

echo "== Labornetz: Echo- und Listenserver, Zone"
ca=$HOME/.cache/fw-labor/s6/ca
if [ ! -f "$ca/listen.pem" ]; then
	mkdir -p "$ca"
	openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -keyout "$ca/ca.key" -out "$ca/ca.pem" -days 60 -subj "/CN=FW S6 Labor-Listen-CA" 2>/dev/null
	openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -keyout "$ca/listen.key" -out "$ca/listen.csr" -subj "/CN=listen.familie.test" 2>/dev/null
	printf 'subjectAltName=DNS:listen.familie.test\nextendedKeyUsage=serverAuth\n' > "$ca/ext"
	openssl x509 -req -in "$ca/listen.csr" -CA "$ca/ca.pem" -CAkey "$ca/ca.key" -CAcreateserial -out "$ca/listen.pem" -days 30 -extfile "$ca/ext" 2>/dev/null
fi
"$V" scp "$n" "$ca/listen.pem" vm:/home/labor/listen.pem; "$V" scp "$n" "$ca/listen.key" vm:/home/labor/listen.key
aussen "sudo sh -c 'mkdir -p /home/labor/listen; printf \"# Laborliste\n||gesperrt.fw-labor.invalid^\n||zweite.fw-labor.invalid^\n\" > /home/labor/listen/fw.txt
systemctl stop fw-echo fw-listen 2>/dev/null; systemctl reset-failed fw-echo fw-listen 2>/dev/null
systemd-run -q --unit fw-echo python3 /home/labor/verbindung.py server $E
systemd-run -q --unit fw-listen python3 /home/labor/listen.py $E /home/labor/listen /home/labor/listen.pem /home/labor/listen.key
sh /home/labor/zone-setzen.sh standard >/dev/null; sleep 2; Z=/var/lib/bind/familie.test.zone
sed -i \"s/( [0-9]* 60/( \$(date +%s) 60/\" \$Z; echo \"listen IN A $E\" >> \$Z; rndc reload familie.test >/dev/null'"
# Die Labor-CA des Filters (sonst Pebble) um die Listen-CA ergänzen.
cat "$tmp/pebble.pem" "$ca/ca.pem" > "$tmp/dnsca.pem"; "$V" scp "$z" "$tmp/dnsca.pem" vm:/home/labor/dnsca.pem
innen 'sudo install -m 0644 /home/labor/dnsca.pem /etc/familienwoelkchen/dns-labor-ca.pem && sudo systemctl restart familienwoelkchen-dns'
pruef $(warte 30 "\"$V\" ssh $z 'sudo python3 /home/labor/sock.py dns status' | grep -q '\"ok\":true'"; echo $?) "Labor: Echo-, Listenserver und Zone bereit"

echo "== Dienste, Rechte und Sandbox"
innen 'for u in familienwoelkchen-vpn familienwoelkchen-dns familienwoelkchen-verwaltung@vpn.socket; do echo "$u $(systemctl is-active $u) $(systemctl is-enabled $u)"; done' > "$tmp/u"; cat "$tmp/u"
pruef $(! grep -v "active enabled" "$tmp/u" | grep -q .; echo $?) "WireGuard-Adapter, DNS-Filter und VPN-Oberfläche laufen und starten automatisch"
for u in vpn dns; do innen "sudo sh -c 'p=\$(systemctl show -p MainPID --value familienwoelkchen-$u); echo $u \$(ps -o user=,group= -p \$p) \$(grep -E \"^(CapEff|NoNewPrivs|Seccomp):\" /proc/\$p/status | tr -s \"\t\" \" \" | tr \"\n\" \" \")'"; done > "$tmp/s"; cat "$tmp/s"
pruef $(grep -q "^vpn fw-wg fw-wg CapEff: 0000000000001000 NoNewPrivs: 1 Seccomp: 2" "$tmp/s" && grep -q "^dns fw-dns fw-dns-api CapEff: 0000000000000400 NoNewPrivs: 1 Seccomp: 2" "$tmp/s"; echo $?) "Adapter nur mit CAP_NET_ADMIN, Filter nur mit CAP_NET_BIND_SERVICE; beide mit Systemaufruffilter"
innen 'sudo stat -c "%U:%G %a %n" /run/familienwoelkchen-wg/vpn.sock /run/familienwoelkchen-dns/dns.sock /var/lib/familienwoelkchen-wg /var/lib/familienwoelkchen-wg/server.key /var/lib/familienwoelkchen-wg/vpn.db /var/lib/familienwoelkchen-dns /var/lib/familienwoelkchen-dns/dns.db /var/lib/familienwoelkchen-vpn /var/lib/familienwoelkchen-vpn/verwaltung.db' > "$tmp/r"; cat "$tmp/r"
pruef $(grep -q "^fw-wg:fw-wg 660 .*vpn.sock" "$tmp/r" && grep -q "^fw-dns:fw-dns-api 660 .*dns.sock" "$tmp/r" && grep -q "^fw-wg:fw-wg 700 /var/lib/familienwoelkchen-wg$" "$tmp/r" && grep -q "^fw-wg:fw-wg 600 .*server.key" "$tmp/r" && grep -q "^fw-dns:fw-dns-api 700 /var/lib/familienwoelkchen-dns$" "$tmp/r" && grep -q "^fw-vpn:fw-vpn 700 /var/lib/familienwoelkchen-vpn$" "$tmp/r" && grep -q "^fw-vpn:fw-vpn 600 .*verwaltung.db" "$tmp/r"; echo $?) "Rechte: Sockets nur für ihre Gruppen, Daten 0700, Oberfläche und Adapter getrennt"
innen 'sudo -u fw-admin python3 -c "import socket; s=socket.socket(socket.AF_UNIX); s.connect(\"/run/familienwoelkchen-wg/vpn.sock\")" 2>&1 | tail -1; sudo -u fw-admin python3 -c "import socket; s=socket.socket(socket.AF_UNIX); s.connect(\"/run/familienwoelkchen-dns/dns.sock\")" 2>&1 | tail -1; sudo -u fw-dns cat /var/lib/familienwoelkchen-wg/server.key 2>&1 | tail -1' > "$tmp/x"; cat "$tmp/x"
pruef $([ "$(grep -c "Permission denied\|Keine Berechtigung" "$tmp/x")" = 3 ]; echo $?) "fw-admin erreicht keinen der Sockets, der Filter liest den Serverschlüssel nicht"

echo "== Schnittstelle und Firewall"
innen 'sudo wg show wg-fw listen-port; ip -br address show dev wg-fw; sudo sysctl -n net.ipv4.ip_forward net.ipv6.conf.all.forwarding; sudo nft list ruleset' > "$tmp/n"
head -4 "$tmp/n"
pruef $(sed -n 1p "$tmp/n" | grep -qx 51820 && sed -n 2p "$tmp/n" | grep -q "10.218.0.1/24 fd" && sed -n 3,4p "$tmp/n" | tr '\n' ' ' | grep -q "^1 1" && grep -q 'udp dport 51820 accept' "$tmp/n" && grep -q 'iifname "wg-fw" jump vpn_ein' "$tmp/n" && grep -q "set vpn_peer4" "$tmp/n" && grep -q "@ih,0,128 0x13426974546f7272656e742070726f74" "$tmp/n"; echo $?) "wg-fw auf 51820 mit 10.218.0.1/24 und ULA, Weiterleitung an, Regeln einschließlich Paketinhalt geladen"
innen "sudo ss -Hlnu sport = :53; sudo ss -Hlnt sport = :53" | awk '{print $4}' | sort -u > "$tmp/l53"; tr '\n' ' ' < "$tmp/l53"; echo
pruef $(! grep -v -e "^10.218.0.1:53$" -e "^\[fd[0-9a-f:]*::1\]:53$" -e "^127\.0\.0\.1:53$" -e "^\[::1\]:53$" -e "^127\.0\.0\.53" "$tmp/l53" | grep -q .; echo $?) "Port 53 nur auf Tunnel- und Loopbackadressen"

echo "== Selbsttest"
innen "sudo script -qec 'familienwoelkchen selbsttest' /dev/null" > "$tmp/st" 2>&1
tr -d '\r' < "$tmp/st" | grep -a -A1 -E "$ST" | sed 's/^/  /'
pruef $([ "$(tr -d '\r' < "$tmp/st" | grep -a -c -E "\[in Ordnung\] ($STB)")" = 5 ]; echo $?) "Selbsttest: Ports (eigener WireGuard-Socket), VPN, DNS-Filter, kein offener Resolver und Firewall in Ordnung"

echo "== Filterlisten: erster Abruf"
warte 900 "\"$V\" ssh $z 'sudo python3 /home/labor/sock.py dns status' | python3 -c \"import json,sys; d=json.load(sys.stdin)['daten']; sys.exit(0 if d['regeln']>100000 and not d['aktualisierung_laeuft'] else 1)\""
ds status > "$tmp/ds0"
python3 - "$tmp/ds0" <<'P'; pruef $? "alle sieben Standardlisten abgerufen, Filterset aktiv"
import json, sys
d = json.load(open(sys.argv[1]))["daten"]
for l in d["listen"]:
    print("  %-3s %8d Einträge %10d Bytes %s" % (l["id"], l["eintraege"], l["bytes"], l["fehler"] or "ok"))
print("  Regeln gesamt: %d" % d["regeln"])
ids = [l["id"] for l in d["listen"] if l["standard"]]
ok = ids == ["L1", "L2", "L3", "L4", "L5", "L6", "L7"] and all(l["eintraege"] > 0 and not l["fehler"] for l in d["listen"])
sys.exit(0 if ok and d["filter_aktiv"] else 1)
P

echo "== Geräte und voller Tunnel"
neu a; neu b
echo "  a: $(a4 a) $(a6 a)  b: $(a4 b) $(a6 b)"
pruef $(warte 30 "\"$V\" ssh $n 'sudo ip netns exec a ping -c1 -W2 10.218.0.1'" && warte 30 "\"$V\" ssh $n 'sudo ip netns exec b ping -c1 -W2 10.218.0.1'"; echo $?) "zwei Geräte verbinden sich (Handshake, Server im Tunnel erreichbar)"
ns a "curl -s -o /dev/null -w '%{http_code}' -m 20 https://deb.debian.org/debian/" > "$tmp/i"; echo "  deb.debian.org über den Tunnel: $(cat "$tmp/i")"
pruef $(grep -qx 200 "$tmp/i"; echo $?) "Internet über den Tunnel mit Namensauflösung durch den Filter"
probe a tcp $E 7000 68616c6c6f > "$tmp/e"; aussen "sudo ss -Htn state established '( sport = :7000 )'" > /dev/null
pruef $(grep -qx ANTWORT "$tmp/e"; echo $?) "Verbindung ins Labornetz über den Server (NAT)"
dig1 a example.org > "$tmp/d1"; dig1 a @10.218.0.1 +tcp example.org > "$tmp/d2"; dig1 a @"$(innen "ip -6 -br address show dev wg-fw scope global" | awk '{print $3}' | cut -d/ -f1)" example.org AAAA > "$tmp/d3"
pruef $([ "$(rcode < "$tmp/d1")$(rcode < "$tmp/d2")$(rcode < "$tmp/d3")" = NOERRORNOERRORNOERROR ]; echo $?) "DNS über UDP, TCP und die IPv6-Tunneladresse des Servers"
dig1 a gesperrt.fw-labor.invalid > /dev/null
ns a "curl -s -o /dev/null -w '%{http_code}' -m 10 $CR https://vpn.familie.test/" > "$tmp/o1"
aussen "curl -s -o /dev/null -w '%{http_code}' -m 10 --interface 198.51.100.2 $CR https://vpn.familie.test/" > "$tmp/o2"
innen 'sudo cat /etc/familienwoelkchen/verwaltung.json' > "$tmp/vj"
n6=$(innen "ip -6 -br address show dev wg-fw scope global" | awk '{print $3}' | sed 's|::1/64|::/64|')
echo "  VPN-Oberfläche aus dem Tunnel: $(cat "$tmp/o1"), von außen: $(cat "$tmp/o2"); Tunnelnetze: 10.218.0.0/24 $n6"
pruef $(grep -q "^30" "$tmp/o1" && grep -q "^30" "$tmp/o2" && grep -q '"10.218.0.0/24"' "$tmp/vj" && grep -q "\"$n6\"" "$tmp/vj"; echo $?) "VPN-Oberfläche erreichbar (Anmeldung); Tunnelnetze zählen beim Anmeldeschutz als eigenes Netz (SPEC.md 7)"

echo "== Kein offener Resolver"
aussen "dig +time=2 +tries=1 @198.51.100.10 example.org; dig +time=2 +tries=1 +tcp @198.51.100.10 example.org" > "$tmp/or" 2>&1
innen "python3 -c \"import socket; s=socket.socket(socket.AF_INET,socket.SOCK_DGRAM); s.settimeout(3); s.sendto(bytes.fromhex('123401000001000000000000076578616d706c65036f72670000010001'),('10.218.0.1',53)); print('rcode', s.recv(512)[3]&15)\"" > "$tmp/or2" 2>&1
pruef $(! grep -q "status: NOERROR" "$tmp/or" && grep -qx "rcode 5" "$tmp/or2"; echo $?) "von außen keine Antwort, vom Server selbst REFUSED"

echo "== Fremde DNS-Server werden umgeleitet"
aussen "dig +time=2 +tries=1 @198.51.100.2 familie.test SOA" | rcode > "$tmp/u0"
dig1 a @198.51.100.2 familie.test SOA | rcode > "$tmp/u1"; dig1 a @9.9.9.9 gesperrt.fw-labor.invalid | rcode > "$tmp/u2"
echo "  Laborzone direkt: $(cat "$tmp/u0"), aus dem Tunnel: $(cat "$tmp/u1")"
pruef $(grep -qx NOERROR "$tmp/u0" && grep -qx NXDOMAIN "$tmp/u1"; echo $?) "Anfragen an andere DNS-Server beantwortet der eigene Filter"

echo "== Fälschungsschutz und Trennung"
ns a "ip address add 10.218.0.77/32 dev w-a"; ns a "ip address add $(a4 b)/32 dev w-a"
ns a "ping -c2 -W2 -I 10.218.0.77 $E" > "$tmp/f1" 2>&1; ns a "ping -c2 -W2 -I $(a4 b) $E" > "$tmp/f2" 2>&1; ns a "ping -c2 -W2 $E" > "$tmp/f3" 2>&1
pruef $(grep -q " 0 received" "$tmp/f1" && grep -q " 0 received" "$tmp/f2" && grep -q " 2 received" "$tmp/f3"; echo $?) "gefälschte Absender (freie und fremde Geräteadresse) kommen nicht durch"
ns a "ip address del 10.218.0.77/32 dev w-a"; ns a "ip address del $(a4 b)/32 dev w-a"
ns a "ping -c2 -W2 $(a4 b)" > "$tmp/p" 2>&1; probe a tcp "$(a4 b)" 22 00 > "$tmp/p2"
pruef $(grep -q " 0 received" "$tmp/p" && ! grep -qx ANTWORT "$tmp/p2"; echo $?) "keine Verbindung zwischen Geräten"
for z2 in 10.0.2.2:22 10.0.2.3:80 169.254.169.254:80 192.168.1.1:80 100.64.0.1:80; do echo "$z2 $(probe a tcp "${z2%:*}" "${z2#*:}" 00)"; done > "$tmp/pn"; sed 's/^/  /' "$tmp/pn"
pruef $(! grep -v "ABGEWIESEN \[Errno 113\]" "$tmp/pn" | grep -q .; echo $?) "private, Hoster- und Metadatennetze sofort abgewiesen"
for z2 in 198.51.100.10:443 10.218.0.1:22 198.51.100.10:22 10.218.0.1:25 198.51.100.10:3306 10.218.0.1:6379 198.51.100.10:8080; do echo "$z2 $(probe a tcp "${z2%:*}" "${z2#*:}" 00 | cut -c1-24)"; done > "$tmp/sp"; tr '\n' ' ' < "$tmp/sp"; echo
pruef $(grep -q "^198.51.100.10:443 [AKG]" "$tmp/sp" && grep -q "^10.218.0.1:22 [AKG]" "$tmp/sp" && grep -q "^198.51.100.10:22 [AKG]" "$tmp/sp" && [ "$(grep -c "timed out" "$tmp/sp")" = 4 ]; echo $?) "am Server nur HTTPS und SSH aus dem Tunnel"
ns a "ping -6 -c1 -W3 2606:4700:4700::1111" > "$tmp/v6" 2>&1; t0=$(date +%s); ns a "curl -6 -s -m 10 https://[2606:4700:4700::1111]/" > /dev/null 2>&1; t1=$(date +%s)
sed -n 2p "$tmp/v6" | sed 's/^/  /'
pruef $(grep -qi "administratively prohibited\|Unreachable" "$tmp/v6" && [ $((t1-t0)) -lt 4 ]; echo $?) "IPv6 ohne Ausgang im Tunnel geschlossen gesperrt, mit sofortiger Rückmeldung"

echo "== Torrent-Regeln und Ausnahme"
torrent() { echo "port-tcp $(probe "$1" tcp $E 6881 68616c6c6f) port-udp $(probe "$1" udp $E 6881 68616c6c6f) handshake $(probe "$1" tcp $E 7000 "$BT") dht $(probe "$1" udp $E 7001 "$DHT") tracker $(probe "$1" udp $E 7001 "$UDPTR") normal-tcp $(probe "$1" tcp $E 7000 68616c6c6f) normal-udp $(probe "$1" udp $E 7001 68616c6c6f)"; }
torrent a > "$tmp/t1"; sed 's/^/  /' "$tmp/t1"
pruef $(grep -q "port-tcp ABGEWIESEN port-udp KEINE handshake RESET dht KEINE tracker KEINE normal-tcp ANTWORT normal-udp ANTWORT" "$tmp/t1"; echo $?) "klassische Ports, Handshake, DHT und UDP-Tracker gesperrt; übriger Verkehr frei"
vs torrent "{\"id\":\"$(gid a)\",\"frei\":true}" > /dev/null; torrent a > "$tmp/t2"; sed 's/^/  /' "$tmp/t2"
pruef $(! grep -q "ABGEWIESEN\|KEINE\|RESET" "$tmp/t2"; echo $?) "Ausnahme je Gerät hebt die Protokollregeln auf"
vs torrent "{\"id\":\"$(gid a)\",\"frei\":false}" > /dev/null
dig1 a "$(innen "sudo sh -c 'grep -m1 -E \"^[a-z0-9.-]+\\$\" /var/lib/familienwoelkchen-dns/listen/L7* 2>/dev/null || head -50 /var/lib/familienwoelkchen-dns/listen/L7* | grep -v ^#' | head -1" | tr -d '\r' | sed 's/^[^a-z0-9]*//; s/[^a-z0-9.-].*$//')" | rcode > "$tmp/t3"
pruef $(grep -qx NXDOMAIN "$tmp/t3"; echo $?) "Trackerdomain aus L7 gesperrt"

echo "== Widerruf mit laufender Verbindung"
probe b halten $E 7000 40 > "$tmp/h1" 2>&1 &
hp=$!; sleep 10
vs widerrufen "{\"id\":\"$(gid b)\"}" > /dev/null; wait $hp; sed 's/^/  /' "$tmp/h1"
innen "sudo wg show wg-fw peers; sudo nft list set inet familienwoelkchen vpn_peer4; sudo conntrack -L -s $(a4 b) 2>/dev/null | wc -l" > "$tmp/w"
python3 -c "import sys; l=[x for x in open('$tmp/h1') if x.startswith('LETZTES_ECHO')]; sys.exit(0 if l and 8 < float(l[0].split()[1]) < 13 else 1)" && ! grep -q "$(gpub b)" "$tmp/w" && ! grep -q "$(a4 b)" "$tmp/w" && tail -1 "$tmp/w" | grep -qx 0
pruef $? "Widerruf trennt die offene Verbindung sofort; Peer, Firewallset und Verbindungsstatus entfernt"
pruef $(ns b "ping -c2 -W2 10.218.0.1" > /dev/null 2>&1; [ $? != 0 ]; echo $?) "widerrufenes Gerät kommt nicht mehr durch"

echo "== Ablauf zur Laufzeit"
neu c $(( $(date +%s) + 50 ))
warte 30 "\"$V\" ssh $n 'sudo ip netns exec c ping -c1 -W2 10.218.0.1'"
probe c halten $E 7000 90 > "$tmp/h2" 2>&1; sed 's/^/  /' "$tmp/h2"
vs geraet "{\"id\":\"$(gid c)\"}" | feld "d['geraet']['status']" > "$tmp/cs"
python3 -c "import sys; l=[x for x in open('$tmp/h2') if x.startswith('LETZTES_ECHO')]; sys.exit(0 if l and 30 < float(l[0].split()[1]) < 70 else 1)"
pruef $? "abgelaufenes Gerät spätestens im nächsten Abgleich (15 s) getrennt (Status $(cat "$tmp/cs"))"

echo "== Ablauf während der Adapter gestoppt ist"
neu d $(( $(date +%s) + 40 ))
warte 30 "\"$V\" ssh $n 'sudo ip netns exec d ping -c1 -W2 10.218.0.1'"
innen 'sudo systemctl stop familienwoelkchen-vpn'; sleep 45
innen 'sudo systemctl start familienwoelkchen-vpn'; sleep 5
innen 'sudo wg show wg-fw peers' > "$tmp/w2"
pruef $(! grep -q "$(gpub d)" "$tmp/w2" && grep -q "$(gpub a)" "$tmp/w2"; echo $?) "nach dem Start: abgelaufenes Gerät nicht mehr eingetragen, aktives schon"
pruef $(ns d "ping -c2 -W2 10.218.0.1" > /dev/null 2>&1; [ $? != 0 ]; echo $?) "abgelaufenes Gerät kommt nach dem Start nicht durch"

echo "== Eigene Liste, Freigaben und Sperre vor dem Cache"
ds liste.neu '{"url":"https://listen.familie.test/fw.txt","titel":"Laborliste"}' | feld "d['id']" > "$tmp/uid"; U=$(cat "$tmp/uid")
warte 300 "\"$V\" ssh $z 'sudo python3 /home/labor/sock.py dns status' | python3 -c \"import json,sys; d=json.load(sys.stdin)['daten']; l=[x for x in d['listen'] if x['id']=='$U'][0]; sys.exit(0 if l['eintraege']==2 and not d['aktualisierung_laeuft'] else 1)\""
pruef $? "eigene Liste $U über HTTPS mit Labor-CA abgerufen (2 Einträge)"
pruef $([ "$(dig1 a zweite.fw-labor.invalid | rcode)" = NXDOMAIN ] && dig1 a zweite.fw-labor.invalid | grep -q "flags:.* ra"; echo $?) "Treffer der eigenen Liste: NXDOMAIN"
dig1 a example.net | rcode > "$tmp/c1"
aussen "sudo sh -c 'printf \"||example.net^\n\" >> /home/labor/listen/fw.txt'"
ds listen.aktualisieren > /dev/null; sleep 5
warte 300 "\"$V\" ssh $z 'sudo python3 /home/labor/sock.py dns status' | python3 -c \"import json,sys; d=json.load(sys.stdin)['daten']; l=[x for x in d['listen'] if x['id']=='$U'][0]; sys.exit(0 if l['eintraege']==3 and not d['aktualisierung_laeuft'] else 1)\""
dig1 a example.net | rcode > "$tmp/c2"
pruef $([ "$(cat "$tmp/c1") $(cat "$tmp/c2")" = "NOERROR NXDOMAIN" ]; echo $?) "neu gesperrter Name wird trotz Cacheeintrag sofort gesperrt"
ds freigaben.setzen '{"namen":["example.net"]}' > /dev/null; sleep 20
pruef $([ "$(dig1 a example.net | rcode)" = NOERROR ]; echo $?) "Freigabe hebt die Sperre auf"
ds freigaben.setzen '{"namen":[]}' > /dev/null; sleep 20

echo "== Listenfehler behalten den alten Stand"
ds status > "$tmp/v0"
aussen "sudo mv /home/labor/listen/fw.txt /home/labor/listen/fw.alt"
ds listen.aktualisieren > /dev/null; sleep 5
warte 300 "\"$V\" ssh $z 'sudo python3 /home/labor/sock.py dns status' | python3 -c \"import json,sys; d=json.load(sys.stdin)['daten']; l=[x for x in d['listen'] if x['id']=='$U'][0]; sys.exit(0 if l['fehler'] and not d['aktualisierung_laeuft'] else 1)\""
ds status > "$tmp/v1"
aussen "sudo sh -c 'head -c 3000 /dev/urandom > /home/labor/listen/fw.txt'"
ds listen.aktualisieren > /dev/null; sleep 5
warte 300 "\"$V\" ssh $z 'sudo python3 /home/labor/sock.py dns status' | python3 -c \"import json,sys; d=json.load(sys.stdin)['daten']; sys.exit(0 if not d['aktualisierung_laeuft'] else 1)\""
ds status > "$tmp/v2"
python3 - "$tmp/v0" "$tmp/v1" "$tmp/v2" "$U" <<'P'; pruef $? "HTTP 404 und Binärdaten: Fehler angezeigt, Einträge und Regeln unverändert"
import json, sys
st = [json.load(open(p))["daten"] for p in sys.argv[1:4]]
u = sys.argv[4]
l = [[x for x in s["listen"] if x["id"] == u][0] for s in st]
for s, x in zip(st, l):
    print("  Regeln %d, %s: %d Einträge, Fehler: %s" % (s["regeln"], u, x["eintraege"], x["fehler"] or "-"))
sys.exit(0 if st[0]["regeln"] == st[1]["regeln"] == st[2]["regeln"] and l[0]["eintraege"] == l[1]["eintraege"] == l[2]["eintraege"] == 3
         and l[1]["fehler"] and l[2]["fehler"] and l[2]["letzter_erfolg"] == l[0]["letzter_erfolg"] else 1)
P
pruef $([ "$(dig1 a zweite.fw-labor.invalid | rcode)" = NXDOMAIN ]; echo $?) "alter Stand wirkt weiter"
innen 'sudo systemctl restart familienwoelkchen-dns'; warte 60 "\"$V\" ssh $z 'sudo python3 /home/labor/sock.py dns status' | grep -q '\"ok\":true'"
pruef $([ "$(dig1 a zweite.fw-labor.invalid | rcode)" = NXDOMAIN ]; echo $?) "alter Stand übersteht den Neustart des Filters"
aussen "sudo mv /home/labor/listen/fw.alt /home/labor/listen/fw.txt"
ds listen.aktualisieren > /dev/null; sleep 5
pruef $(warte 300 "\"$V\" ssh $z 'sudo python3 /home/labor/sock.py dns status' | python3 -c \"import json,sys; d=json.load(sys.stdin)['daten']; l=[x for x in d['listen'] if x['id']=='$U'][0]; sys.exit(0 if not l['fehler'] and not d['aktualisierung_laeuft'] else 1)\""; echo $?) "Liste wieder erreichbar: Fehleranzeige verschwindet"

echo "== DNS-Zählung und Formeln"
sleep 65; s0=$(statistik "$(a4 a)")
for q in gesperrt.fw-labor.invalid zweite.fw-labor.invalid gesperrt.fw-labor.invalid example.com example.com wikipedia.org wikipedia.org; do dig1 a "$q" > /dev/null; done
sleep 70; s1=$(statistik "$(a4 a)"); echo "  vorher: $s0  nachher: $s1  (Eingang Gesperrt Cache Weitergeleitet Fehler)"
python3 - "$s0" "$s1" <<'P'; pruef $? "7 Anfragen: 3 lokal gesperrt, 2 weitergeleitet, 2 aus dem Cache, Summen stimmen"
import sys
a = list(map(int, sys.argv[1].split())); b = list(map(int, sys.argv[2].split()))
d = [y - x for x, y in zip(a, b)]
sys.exit(0 if d == [7, 3, 2, 2, 0] else 1)
P
ds status > "$tmp/dsz"
python3 - "$tmp/dsz" <<'P'; pruef $? "Gesamtsummen: Eingang = gesperrt + Cache + weitergeleitet + Fehler; Versuche je Rang getrennt"
import json, sys
s = json.load(open(sys.argv[1]))["daten"]["statistik"]
g = s["gesamt24"]
print("  gesamt24", g, "Versuche", s["versuche"])
print("  Sperrquote %.1f %%, Cachequote %.1f %%" % (100 * g["gesperrt"] / g["eingang"], 100 * g["cache"] / (g["eingang"] - g["gesperrt"])))
sys.exit(0 if g["eingang"] == g["gesperrt"] + g["cache"] + g["weitergeleitet"] + g["fehler"] and s["versuche"] else 1)
P

echo "== DoH-Rangfolge, Notanker, Cache"
innen "sudo nft -f - <<'N'
table inet fwlabor {
	set doh { type ipv4_addr; }
	chain aus {
		type filter hook output priority -10; policy accept;
		meta skuid \"fw-dns\" oifname != \"lo\" th dport { 53, 853 } counter name klartext
		ip daddr @doh counter reject
	}
	counter klartext {}
}
N"
r0=$(ds status | feld "' '.join(str(d['statistik']['versuche'].get(k,[0,0])) for k in ('1','2','3'))")
innen "sudo nft add element inet fwlabor doh '{ 94.140.14.14, 94.140.15.15 }'"
dig1 a rang2-$(date +%s).example.org > "$tmp/r2"; dig1 a debian.org > /dev/null
innen "sudo nft add element inet fwlabor doh '{ 1.1.1.3, 1.0.0.3 }'"; sleep 16
dig1 a rang3-$(date +%s).example.org > "$tmp/r3"; dig1 a kernel.org > /dev/null
ds status > "$tmp/rs"
pruef $(rcode < "$tmp/r2" | grep -qx "NOERROR\|NXDOMAIN" && rcode < "$tmp/r3" | grep -qx "NOERROR\|NXDOMAIN" && feld "d['notanker']" < "$tmp/rs" | grep -qx True; echo $?) "Ausfall von Rang 1 und 2: Antworten über Rang 3, Notanker angezeigt"
innen "sudo nft add element inet fwlabor doh '{ 9.9.9.9, 149.112.112.112 }'"; sleep 16
dig1 a kernel.org | rcode > "$tmp/k1"; t0=$(date +%s); dig1 a neu-$(date +%s).example.org | rcode > "$tmp/k2"; t1=$(date +%s)
echo "  zwischengespeichert: $(cat "$tmp/k1"), neu: $(cat "$tmp/k2") nach $((t1-t0)) s"
pruef $(grep -qx NOERROR "$tmp/k1" && grep -qx SERVFAIL "$tmp/k2" && [ $((t1-t0)) -le 10 ]; echo $?) "alle Resolver aus: Cache antwortet weiter, neue Namen SERVFAIL ohne Klartext-Ausweg"
innen "sudo nft flush set inet fwlabor doh"; sleep 16
pruef $(dig1 a neu2-$(date +%s).example.org | rcode | grep -qx "NOERROR\|NXDOMAIN"; echo $?) "nach Rückkehr sofort wieder Antworten"
innen "sudo nft list counter inet fwlabor klartext" | grep -o "packets [0-9]*" > "$tmp/kt"; echo "  unverschlüsseltes DNS des Filters: $(cat "$tmp/kt")"
pruef $(grep -qx "packets 0" "$tmp/kt"; echo $?) "der Filter sendet nie unverschlüsseltes DNS ins Netz"
innen "sudo nft delete table inet fwlabor"
sleep 65; r1=$(ds status | feld "' '.join(str(d['statistik']['versuche'].get(k,[0,0])) for k in ('1','2','3'))")
echo "  Versuche [versuche, erfolge] je Rang vorher: $r0  nachher: $r1"
python3 - "$r0" "$r1" <<'P'; pruef $? "Versuche je Rang getrennt gezählt: Rang 1 mit Fehlversuchen, Rang 2 und 3 mit Erfolgen"
import ast, sys
a = [ast.literal_eval(x) for x in sys.argv[1].replace('] [', ']|[').split('|')]
b = [ast.literal_eval(x) for x in sys.argv[2].replace('] [', ']|[').split('|')]
d = [[y[0] - x[0], y[1] - x[1]] for x, y in zip(a, b)]
sys.exit(0 if d[0][0] > d[0][1] and d[1][1] > 0 and d[2][1] > 0 else 1)
P

echo "== Datensparsamkeit"
innen "sudo sh -c 'for f in /var/lib/familienwoelkchen-wg/vpn.db /var/lib/familienwoelkchen-dns/dns.db; do sqlite3 \$f .dump 2>/dev/null || python3 -c \"import sqlite3,sys; c=sqlite3.connect(sys.argv[1]); [print(l) for l in c.iterdump()]\" \$f; done'" > "$tmp/dump"
grep -c . "$tmp/dump" | sed 's/^/  Zeilen im Abbild: /'
pruef $(! grep -q -e "198\.51\.100\.2" -e "example\.\(org\|com\|net\)" -e "wikipedia" -e "fw-labor\.invalid" -e "debian\.org" "$tmp/dump"; echo $?) "Datenbanken ohne Endpunktadressen und ohne angefragte Namen"
innen "sudo journalctl -b --no-pager 2>/dev/null; sudo find /var/log -type f -exec cat {} + 2>/dev/null" > "$tmp/log" 2>&1
pruef $(! grep -a -q -e "fw-labor\.invalid" -e "wikipedia\.org" "$tmp/log"; echo $?) "keine angefragten Namen in Protokollen"

echo "== Abwahl der Filterlisten im Adminbereich"
br dns.filter '{"aktiv":false}' > /dev/null; sleep 5
br dns.status > "$tmp/a0"; cat "$tmp/a0" | feld "d" | sed 's/^/  /'
pruef $(feld "d['filter_aktiv']" < "$tmp/a0" | grep -qx False && dig1 a example.net | rcode | grep -qx NOERROR && offen | grep -q DNS_FILTER_ABGEWAEHLT; echo $?) "abgewählt: keine Listensperren mehr, DNS läuft weiter, Hinweis-Ereignis offen"
br dns.filter '{"aktiv":true}' > /dev/null
warte 300 "\"$V\" ssh $z 'sudo python3 /home/labor/sock.py dns status' | python3 -c \"import json,sys; d=json.load(sys.stdin)['daten']; sys.exit(0 if d['filter_aktiv'] and d['regeln']>100000 else 1)\""
pruef $([ $? = 0 ] && [ "$(dig1 a example.net | rcode)" = NXDOMAIN ] && ! offen | grep -q DNS_FILTER_ABGEWAEHLT; echo $?) "wiedergewählt: Sperren wirken wieder, Ereignis behoben"

echo "== Sicherung und Wiederherstellung"
age-keygen -o "$tmp/k.txt" 2>/dev/null; empf=$(age-keygen -y "$tmp/k.txt")
br sicherung.empfaenger "{\"empfaenger\":\"$empf\"}" > /dev/null
auftrag sicherung-klein > "$tmp/sk"; cat "$tmp/sk"
innen 'sudo sh -c "cat \$(ls -t /var/lib/familienwoelkchen-admin/sicherungen/*.age | head -1)"' > "$tmp/s.age"
age -d -i "$tmp/k.txt" "$tmp/s.age" | tar -t > "$tmp/inhalt"
pruef $(grep -q "^succeeded" "$tmp/sk" && grep -q "vpn/vpn.db" "$tmp/inhalt" && grep -q "vpn/server.key" "$tmp/inhalt" && grep -q "vpn/stand.json" "$tmp/inhalt" && grep -q "dns/dns.db" "$tmp/inhalt"; echo $?) "kleine Sicherung enthält VPN (Datenbank, Serverschlüssel, Stand) und DNS-Filter"
pruef $([ "$(innen 'systemctl is-active familienwoelkchen-vpn familienwoelkchen-dns' | sort -u)" = active ]; echo $?) "Adapter und Filter laufen nach der Sicherung"
spub=$(vs status | feld "d['server_pub']")
vs loeschen "{\"id\":\"$(gid a)\"}" > /dev/null; neu e
"$V" scp "$z" "$tmp/s.age" vm:/home/labor/s.age; "$V" scp "$z" "$tmp/k.txt" vm:/home/labor/k.txt
innen "(grep -h AGE-SECRET-KEY /home/labor/k.txt; sleep 2; echo wiederherstellen) | sudo script -qec 'familienwoelkchen restore --archiv /home/labor/s.age' /dev/null" > "$tmp/rs" 2>&1; tr -d '\r' < "$tmp/rs" | grep -v "AGE-SECRET" | tail -4 | sed 's/^/  /'
innen 'shred -u /home/labor/k.txt'
warte 60 "\"$V\" ssh $z 'sudo python3 /home/labor/sock.py vpn status' | grep -q pruefung"
vs status > "$tmp/vst"; vs geraete > "$tmp/vg"
python3 - "$tmp/vst" "$tmp/vg" "$(gid a)" "$(gid e)" "$spub" <<'P'; pruef $? "nach der Wiederherstellung: Serverschlüssel zurück, gelöschtes Gerät zurück und gesperrt, späteres Gerät entfernt"
import json, sys
st = json.load(open(sys.argv[1]))["daten"]; g = {x["id"]: x for x in json.load(open(sys.argv[2]))["daten"]}
print("  Prüfzustand:", st.get("pruefung"), "Geräte:", {k: (v["status"], v.get("gesperrt", False)) for k, v in g.items()})
sys.exit(0 if st["server_pub"] == sys.argv[5] and st.get("pruefung", {}).get("netz_passt") and sys.argv[3] in g and g[sys.argv[3]].get("gesperrt") and sys.argv[4] not in g else 1)
P
pruef $(! innen 'sudo wg show wg-fw peers' | grep -q "$(gpub a)" && ns a "ping -c2 -W2 10.218.0.1" > /dev/null 2>&1; [ $? != 0 ]; echo $?) "gesperrtes Gerät kommt bis zur Freigabe nicht durch"
vs freigeben > /dev/null; sleep 3
pruef $(warte 30 "\"$V\" ssh $n 'sudo ip netns exec a ping -c1 -W2 10.218.0.1'"; echo $?) "nach der Freigabe verbindet sich das Gerät mit seiner alten Konfiguration"
pruef $(! vs status | grep -q pruefung; echo $?) "Prüfzustand beendet"

echo "== Neustart"
innen 'sudo systemctl reboot' 2>/dev/null; sleep 20; until innen true 2>/dev/null; do sleep 3; done; sleep 30
innen 'for u in familienwoelkchen-vpn familienwoelkchen-dns; do systemctl is-active $u; done; sudo wg show wg-fw peers | wc -l; sudo nft list set inet familienwoelkchen vpn_peer4 | grep -c 10.218' > "$tmp/nr"; tr '\n' ' ' < "$tmp/nr"; echo
pruef $(sed -n 1,2p "$tmp/nr" | grep -c active | grep -qx 2; echo $?) "nach Neustart: Adapter und Filter aktiv"
pruef $(warte 60 "\"$V\" ssh $n 'sudo ip netns exec a ping -c1 -W2 10.218.0.1'" && [ "$(dig1 a zweite.fw-labor.invalid | rcode)" = NXDOMAIN ] && [ "$(dig1 a example.org | rcode)" = NOERROR ]; echo $?) "Gerät verbindet sich wieder; Sperren und Auflösung wirken sofort"
innen "sudo script -qec 'familienwoelkchen selbsttest' /dev/null" > "$tmp/st2" 2>&1
tr -d '\r' < "$tmp/st2" | grep -a -E "$ST" | sed 's/^/  /'
pruef $([ "$(tr -d '\r' < "$tmp/st2" | grep -a -c -E "\[in Ordnung\] ($STB)")" = 5 ]; echo $?) "Selbsttest nach Neustart in Ordnung"

echo "== Messwerte"
ds status | python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; [print('  %s: %d Einträge, %d Bytes' % (l['id'], l['eintraege'], l['bytes'])) for l in d['listen'] if l['id']=='L7']; print('  Regeln gesamt:', d['regeln'])"
innen 'for u in familienwoelkchen-vpn familienwoelkchen-dns; do echo "  $u: $(systemctl show -p MemoryCurrent --value $u | numfmt --to=iec) aktuell, Spitze $(systemctl show -p MemoryPeak --value $u | numfmt --to=iec)"; done; dpkg-query -W -f "  \${Package} \${Version}\n" wireguard-tools conntrack nftables'

echo
echo "Abnahme S6: $fails Fehler"
exit $([ $fails = 0 ] && echo 0 || echo 1)
