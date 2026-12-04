#!/bin/sh
# S7-Abnahme (Tor-Modus) auf lokalen Labor-VMs mit Testbuild (kein
# Produktcode): Installation mit Tor, Dienst und Sandbox, maskierte
# Debian-Instanz, Lauscher, Bootstrap; Geräte im Tor-Modus als
# Netznamensräume: HTTPS über Tor, DNS nur über Tor (UDP, TCP, IPv6-Adresse,
# fremde Server umgeleitet, Sperrlisten, nicht unterstützte Typen), UDP, ICMP,
# IPv6, private Netze und Torrent-Ports gesperrt, getrennte Circuits je Gerät.
# Ausfall- und Umschalttests: Tor gestoppt, Tor abgestürzt, manipulierte
# Umleitung, Gerät zusätzlich im normalen Set, Regelreload, Moduswechsel mit
# gehaltener Verbindung in beide Richtungen, fehlgeschlagene Umstellung,
# Abwahl und Wiederwahl, Neustart, Sicherung und Wiederherstellung. Während
# aller Tor-Phasen schneidet die Ziel-VM ihre äußeren Schnittstellen mit und
# zählt hinter der eigenen Firewall jedes durchgelassene Paket der Tor-Geräte;
# ein normales Gerät arbeitet die ganze Zeit weiter. Dazu Selbsttest,
# Datensparsamkeit und Messwerte.
# Voraussetzung wie docs/s7/labor/README.md. Aufruf: abnahme.sh FREIGABE_DIR
# OHNE_INSTALLATION=1 nutzt die laufende Ziel-VM s6-ziel.
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
L6=$here/../../s6/labor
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
neu() {
	pub=$(aussen "umask 077; wg genkey > /home/labor/$1.key; wg pubkey < /home/labor/$1.key")
	vs anlegen "{\"name\":\"Labor $1\",\"public_key\":\"$pub\",\"ablauf\":0}" > "$tmp/$1.json"
	python3 -c "import json; d=json.load(open('$tmp/$1.json'))['daten']; open('$tmp/$1.conf','w').write(d['konfig']); g=d['geraet']; print(g['id'], g['adressen'][0], g['adressen'][1], g['public_key'])" > "$tmp/$1.id" || { cat "$tmp/$1.json"; return 1; }
	"$V" scp "$n" "$tmp/$1.conf" "vm:/home/labor/$1.conf"
	aussen "sudo sh -c 'sed -i \"s|<PRIVATER_SCHLUESSEL>|\$(cat /home/labor/$1.key)|\" /home/labor/$1.conf; sh /home/labor/geraet.sh auf $1 /home/labor/$1.conf'"
}
gid() { cut -d' ' -f1 "$tmp/$1.id"; }
a4() { cut -d' ' -f2 "$tmp/$1.id"; }
a6() { cut -d' ' -f3 "$tmp/$1.id"; }
ns() { g=$1; shift; aussen "sudo ip netns exec $g $*"; }
probe() { g=$1; shift; ns "$g" python3 /home/labor/verbindung.py "$@"; }
dig1() { g=$1; shift; ns "$g" dig +time=8 +tries=1 "$@" 2>&1; }
rcode() { sed -n 's/.*status: \([A-Z]*\),.*/\1/p' | head -1; }
# bis SEK BEFEHL: wiederholt einen Befehl (auch Shellfunktionen) alle 5 s, bis
# SEK Sekunden Wanduhrzeit vergangen sind (ein Versuch selbst kann bis 30 s dauern).
bis() { ende=$(($(date +%s) + $1)); while :; do eval "$2" >/dev/null 2>&1 && return 0; [ "$(date +%s)" -lt $ende ] || return 1; sleep 5; done; }
web() { [ "$(ns "$1" "curl -s -o /dev/null -w '%{http_code}' -m 30 https://deb.debian.org/debian/")" = 200 ]; }
modus() { vs modus "{\"id\":\"$(gid "$1")\",\"modus\":\"$2\"}"; }
# Ziele: E nur für Tor-Geräte (jedes Paket dorthin wäre ein Leck), E2 für das
# normale Gerät.
E=198.51.100.3; E2=198.51.100.2
TORCHECK="curl -s -m 60 https://check.torproject.org/api/ip"
istor() { ns "$1" "$TORCHECK" 2>/dev/null | python3 -c "import json,sys; d=json.load(sys.stdin); print(d['IP'] if d.get('IsTor') else 'KEIN-TOR')" 2>/dev/null || echo FEHLER; }
# Das normale Gerät a: Internet, DNS und Labornetz.
normal_ok() { [ "$(ns a "curl -s -o /dev/null -w '%{http_code}' -m 20 https://deb.debian.org/debian/")" = 200 ] && [ "$(dig1 a example.org | rcode)" = NOERROR ] && [ "$(probe a tcp $E2 7000 68616c6c6f)" = ANTWORT ]; }
normal() { if normal_ok; then pruef 0 "$1: normales Gerät arbeitet weiter"; else pruef 1 "$1: normales Gerät arbeitet weiter"; fi; }
# Tor-Gerät t ohne jeden Weg: kein HTTPS, kein DNS, nichts zum Server.
zu() { ns "$1" "curl -s -o /dev/null -m 15 https://deb.debian.org/" >/dev/null 2>&1 && return 1
	[ "$(dig1 "$1" +time=4 frisch-$(date +%s%N).example.org | rcode)" = NOERROR ] && return 1
	ns "$1" "ping -c1 -W2 $E" >/dev/null 2>&1 && return 1; return 0; }
marke=fwtormarke$(date +%s)
# Zähler hinter der eigenen Firewall (Priorität 10, also nach ihren
# Entscheidungen): jedes durchgelassene Paket der Tor-Geräte außer zu Tors
# TransPort und dem Tor-Lauscher des Filters.
zaehler_anlegen() {
	innen "sudo nft -f - <<N
table inet fwlabor
delete table inet fwlabor
table inet fwlabor {
	set t4 { type ipv4_addr; elements = { $(a4 t), $(a4 u) } }
	set t6 { type ipv6_addr; elements = { $(a6 t), $(a6 u) } }
	counter direkt {}
	counter server {}
	chain f {
		type filter hook forward priority 10; policy accept;
		ip saddr @t4 counter name direkt
		ip6 saddr @t6 counter name direkt
	}
	chain e {
		type filter hook input priority 10; policy accept;
		iifname \"wg-fw\" ip saddr @t4 tcp dport { 5300, 9040 } accept
		iifname \"wg-fw\" ip saddr @t4 udp dport 5300 accept
		iifname \"wg-fw\" ip6 saddr @t6 meta l4proto { tcp, udp } th dport 5300 accept
		iifname \"wg-fw\" ip saddr @t4 counter name server
		iifname \"wg-fw\" ip6 saddr @t6 counter name server
	}
}
N"
}
zaehler() { innen "sudo nft list counters table inet fwlabor" | python3 -c "import re,sys; t=sys.stdin.read(); print(' '.join(re.findall(r'counter (\w+) \{[^}]*packets (\d+)', t, re.S)[i][1] for i in range(2)))"; }
zaehler_null() { innen "sudo nft reset counters table inet fwlabor" > /dev/null; }
# Nur in Tor-Phasen: 0 0 heißt kein direkter Paketweg seit dem letzten Nullen.
geschlossen() { zz=$(zaehler); echo "  durchgelassen ins Internet / an den Server: $zz"; pruef $([ "$zz" = "0 0" ]; echo $?) "$1: kein Paket eines Tor-Geräts an der Firewall vorbei"; }

if [ "${OHNE_INSTALLATION:-}" != 1 ]; then
	echo "== Frische Ziel-VM und Installation (Tor-Modus in der Grundeinstellung gewählt)"
	"$V" rm "$z" 2>/dev/null; "$V" start "$z" 4096 2247 40 198.51.100.10 | tail -1
	"$S3/installieren.sh" "$z" "$rel" 1 -- --domain familie.test --ipv6 nein | tail -1
fi
pruef $([ "$(innen cat /home/labor/install-1.log.rc)" = 0 ]; echo $?) "Installation mit VPN, DNS-Filter und Tor: Exitcode 0"
[ $fails = 0 ] || { innen 'grep -a -v "^{" /home/labor/install-1.log | tail -8'; echo "Abnahme S7: abgebrochen (Installation)"; exit 1; }
python3 -c "import json; print(json.load(open('$HOME/.cache/fw-labor/s2/testlabor.json'))['zertifikat_ca_pem'])" > "$tmp/pebble.pem"
for vm in "$z" "$n"; do "$V" scp "$vm" "$tmp/pebble.pem" vm:/home/labor/pebble.pem; done
"$V" scp "$z" "$L6/sock.py" vm:/home/labor/sock.py
for f in geraet.sh verbindung.py; do "$V" scp "$n" "$L6/$f" "vm:/home/labor/$f"; done
innen 'command -v tcpdump >/dev/null && command -v dig >/dev/null || sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -q tcpdump bind9-dnsutils >/dev/null 2>&1'
vs geraete | python3 -c "import json,sys; [print(g['id']) for g in json.load(sys.stdin)['daten']]" | while read -r id; do vs loeschen "{\"id\":\"$id\"}" > /dev/null; done
for g in a b c d e t u; do aussen "sudo sh /home/labor/geraet.sh ab $g"; done
aussen "sudo sh -c 'for e in fw-echo fw-echo2 fw-listen; do systemctl stop \$e 2>/dev/null; systemctl reset-failed \$e 2>/dev/null; done
systemd-run -q --unit fw-echo python3 /home/labor/verbindung.py server $E; systemd-run -q --unit fw-echo2 python3 /home/labor/verbindung.py server $E2'"

echo "== Tor-Dienst, Sandbox und Lauscher"
innen 'for u in familienwoelkchen-tor tor tor@default; do echo "$u $(systemctl is-active $u) $(systemctl is-enabled $u 2>&1)"; done; cat /etc/familienwoelkchen/tor/wahl.json | tr -d " \n"; echo' > "$tmp/u"; cat "$tmp/u" | sed 's/^/  /'
pruef $(grep -q "^familienwoelkchen-tor active enabled" "$tmp/u" && grep -q "^tor inactive masked" "$tmp/u" && grep -q "^tor@default inactive masked" "$tmp/u" && grep -q '"gewaehlt":true' "$tmp/u"; echo $?) "eigener Tor-Dienst läuft und startet automatisch; Debians Instanzen maskiert; Wahl gespeichert"
innen "sudo sh -c 'p=\$(systemctl show -p MainPID --value familienwoelkchen-tor); echo \$(ps -o user=,group= -p \$p) \$(grep -E \"^(CapEff|CapBnd|NoNewPrivs|Seccomp):\" /proc/\$p/status | tr -s \"\t\" \" \" | tr \"\n\" \" \"); stat -c \"%U:%G %a %n\" /var/lib/familienwoelkchen-tor /etc/familienwoelkchen/torrc /etc/familienwoelkchen/tor/wahl.json'" > "$tmp/s"; sed 's/^/  /' "$tmp/s"
pruef $(grep -q "^fw-tor fw-tor CapEff: 0000000000000000 CapBnd: 0000000000000000 NoNewPrivs: 1 Seccomp: 2" "$tmp/s" && grep -q "^fw-tor:fw-tor 700 /var/lib/familienwoelkchen-tor$" "$tmp/s" && grep -q "^root:root 644 /etc/familienwoelkchen/torrc" "$tmp/s"; echo $?) "Tor als fw-tor ohne Capabilities, mit Systemaufruffilter; Zustand 0700"
innen 'sudo ss -Hlntu' | awk '{print $1, $5}' | grep -E ':(9040|9050|9051|9053|5300|9150)$' | sort > "$tmp/l"; sed 's/^/  /' "$tmp/l"
pruef $(grep -qx "tcp 10.218.0.1:9040" "$tmp/l" && grep -qx "udp 127.0.0.1:9053" "$tmp/l" && grep -qx "udp 10.218.0.1:5300" "$tmp/l" && grep -qx "tcp 10.218.0.1:5300" "$tmp/l" && ! grep -q -e ":9050" -e ":9051" -e ":9150" -e "tcp 127.0.0.1:9053" "$tmp/l"; echo $?) "Lauscher: TransPort nur im Tunnel, DNSPort nur Loopback/UDP, Tor-Lauscher des Filters; kein SOCKS- und kein Steuerport"
innen 'sudo cat /etc/familienwoelkchen/torrc' > "$tmp/torrc"
pruef $(grep -qx "SocksPort 0" "$tmp/torrc" && grep -qx "ControlPort 0" "$tmp/torrc" && grep -qx "TransPort 10.218.0.1:9040 IsolateClientAddr" "$tmp/torrc" && grep -qx "ClientOnly 1" "$tmp/torrc" && grep -qx "SafeLogging 1" "$tmp/torrc"; echo $?) "torrc: keine weiteren Zugänge, Isolation je Gerät, nur Client"
innen "dig +time=3 +tries=1 @127.0.0.1 -p 9053 example.org 2>&1 | tail -3; python3 -c \"import socket; s=socket.socket(); s.settimeout(3); s.connect(('10.218.0.1',9040)); print('VERBUNDEN')\" 2>&1 | tail -1; python3 -c \"import socket; s=socket.socket(); s.settimeout(3); s.connect(('127.0.0.1',9040)); print('VERBUNDEN')\" 2>&1 | tail -1" > "$tmp/lo"; sed 's/^/  /' "$tmp/lo"
# Nachweis statt bloßem Fehlschlag: dig muss gelaufen und abgewiesen worden sein;
# Gegenprobe: der DNS-Filter (fw-dns) erreicht den DNSPort.
innen "sudo -u fw-dns dig +time=5 +tries=1 @127.0.0.1 -p 9053 example.org 2>&1 | grep status" > "$tmp/lo2"
pruef $(grep -q "status: " "$tmp/lo2" && ! grep -q "status: NOERROR\|VERBUNDEN" "$tmp/lo" && grep -q "no servers could be reached\|connection refused\|timed out" "$tmp/lo" && [ "$(grep -c ConnectionRefusedError "$tmp/lo")" -eq 2 ]; echo $?) "andere Prozesse des Servers erreichen weder DNSPort noch TransPort"

echo "== Bootstrap und Tor-Pfad des Filters"
t0=$(date +%s)
pruef $(warte 300 "\"$V\" ssh $z 'sudo python3 /home/labor/sock.py dns tor.pruefen' | grep -q '\"ok\":true'"; echo $?) "Tor-Pfad antwortet nach $(( $(date +%s) - t0 )) s (Bootstrap)"
warte 900 "\"$V\" ssh $z 'sudo python3 /home/labor/sock.py dns status' | python3 -c \"import json,sys; d=json.load(sys.stdin)['daten']; sys.exit(0 if d['regeln']>100000 and not d['aktualisierung_laeuft'] else 1)\""
pruef $? "Sperrlisten geladen ($(ds status | feld "d['regeln']") Regeln)"

echo "== Geräte: a normal, t und u im Tor-Modus"
neu a; neu t; neu u
pruef $(warte 30 "\"$V\" ssh $n 'sudo ip netns exec t ping -c1 -W2 10.218.0.1'"; echo $?) "Geräte verbinden sich (zunächst normal)"
modus t tor > "$tmp/m1"; modus u tor > "$tmp/m2"
pruef $(grep -q '"ok":true' "$tmp/m1" && grep -q '"ok":true' "$tmp/m2" && feld "d['modus']" < "$tmp/m1" | grep -qx tor; echo $?) "Moduswechsel t und u zu Tor bestätigt"
innen "sudo nft list set inet familienwoelkchen vpn_tor4; sudo nft list set inet familienwoelkchen vpn_peer4" > "$tmp/sets"
pruef $(sed -n '/vpn_tor4/,/}/p' "$tmp/sets" | grep -q "$(a4 t)" && ! sed -n '/vpn_peer4/,/}/p' "$tmp/sets" | grep -q "$(a4 t)" && sed -n '/vpn_peer4/,/}/p' "$tmp/sets" | grep -q "$(a4 a)"; echo $?) "Kernel: t nur im Tor-Set, a nur im normalen Set"
zaehler_anlegen
ifs=$(innen "ip -o -4 addr show | awk '\$2!=\"lo\" && \$2!=\"wg-fw\"{print \$2}'" | tr '\n' ' '); echo "  Mitschnitt auf: $ifs"
innen "sudo rm -f /root/mit-*.pcap; for i in $ifs; do sudo systemd-run -q --unit fw-mit-\$i tcpdump -q -Z root -s 0 -U -i \$i -w /root/mit-\$i.pcap 'not (tcp port 22 and host 10.0.2.2) and not (udp port 51820 and host 198.51.100.2)'; done"
sleep 2; zaehler_null

echo "== Tor-Gerät: Internet nur über Tor"
x=$(istor t); echo "  t: $x"
pruef $(echo "$x" | grep -q '^[0-9a-f.:]*$' && [ "$x" != 198.51.100.10 ]; echo $?) "HTTPS über Tor (check.torproject.org: IsTor, Ausgang $x)"
ns t "curl -s -o /dev/null -w '%{http_code}' -m 60 https://deb.debian.org/debian/" > "$tmp/i"
pruef $(grep -qx 200 "$tmp/i"; echo $?) "Webseite mit Namensauflösung über Tor"
probe t tcp $E 7000 68616c6c6f > "$tmp/p1"; probe t udp $E 7001 68616c6c6f > "$tmp/p2"; ns t "ping -c2 -W2 $E" > "$tmp/p3" 2>&1; ns t "ping -c2 -W2 1.1.1.1" > "$tmp/p4" 2>&1
echo "  TCP ins Labornetz: $(cat "$tmp/p1"), UDP: $(cat "$tmp/p2"), ICMP: $(grep -o '[0-9]* received' "$tmp/p3"), $(grep -o '[0-9]* received' "$tmp/p4")"
pruef $(! grep -qx ANTWORT "$tmp/p1" && ! grep -qx ANTWORT "$tmp/p2" && grep -q " 0 received" "$tmp/p3" && grep -q " 0 received" "$tmp/p4"; echo $?) "TCP ins Labornetz endet in Tor (kein Exit erreicht es), UDP und ICMP gesperrt"
ns t "ping -6 -c1 -W3 2606:4700:4700::1111" > "$tmp/v6" 2>&1; ns t "curl -6 -s -m 10 https://[2606:4700:4700::1111]/" > /dev/null 2>&1; r6=$?
pruef $(grep -q " 0 received\|prohibited\|Unreachable" "$tmp/v6" && [ $r6 != 0 ]; echo $?) "IPv6 ins Internet gesperrt"
for z2 in 10.0.2.2:22 10.0.2.3:80 169.254.169.254:80 192.168.1.1:80 10.218.0.1:22 10.218.0.1:443 $E:6881; do echo "$z2 $(probe t tcp "${z2%:*}" "${z2#*:}" 00 | cut -c1-12)"; done > "$tmp/pn"; tr '\n' ' ' < "$tmp/pn"; echo
pruef $(! grep -q "ANTWORT\|KEINE" "$tmp/pn"; echo $?) "private Netze, Dienste des Servers und Torrent-Ports sofort abgewiesen"
x=$(istor u); echo "  u: $x"
iso=1; for k in 1 2 3; do xt=$(istor t); xu=$(istor u); echo "  Ausgang t $xt, u $xu"; [ "$xt" != "$xu" ] && [ "$xt" != FEHLER ] && [ "$xu" != FEHLER ] && { iso=0; break; }; done
pruef $iso "getrennte Circuits je Gerät (IsolateClientAddr): unterschiedliche Ausgänge"

echo "== Tor-Gerät: DNS nur über Tor"
r0=$(ds status | feld "sum(v[0] for v in d['statistik']['versuche'].values())")
for q in "$marke-a.example.org" "@10.218.0.1 +tcp $marke-b.example.org" "@$(innen "ip -6 -br address show dev wg-fw scope global" | awk '{print $3}' | cut -d/ -f1) $marke-c.example.org AAAA" "@9.9.9.9 $marke-d.example.org" "@1.1.1.1 +tcp $marke-e.example.org"; do
	echo "$(dig1 t $q | rcode) $q"; done > "$tmp/dns"; sed 's/^/  /' "$tmp/dns"
pruef $([ "$(grep -c '^NXDOMAIN\|^NOERROR' "$tmp/dns")" = 5 ]; echo $?) "DNS über UDP, TCP, die IPv6-Tunneladresse und an fremde Server: alle über den Tor-Lauscher beantwortet"
d1=$(dig1 t doubleclick.net | rcode); d2=$(dig1 t example.org MX | rcode); d3=$(dig1 t -x 1.1.1.1 | rcode)
echo "  Sperrliste: $d1, MX: $d2, PTR: $d3"
pruef $([ "$d1" = NXDOMAIN ] && [ "$d2" != NOERROR ] && [ -n "$d2" ] && [ "$d3" = NOERROR ]; echo $?) "Sperrlisten gelten auch im Tor-Modus; nicht unterstützte Typen mit Fehler statt Ausweichen"
sleep 61; r1=$(ds status | feld "sum(v[0] for v in d['statistik']['versuche'].values())")
st=$(ds status | feld "d['statistik']['adresse24'].get('$(a4 t)',{})")
echo "  Versuche an die DoH-Resolver vorher/nachher: $r0/$r1; Zählung von t: $st"
pruef $([ "$r0" = "$r1" ]; echo $?) "kein Tor-DNS über die verschlüsselten Resolver des normalen Pfads"
normal "Grundbetrieb"
geschlossen "Grundbetrieb"

echo "== Ausfall: Tor gestoppt"
zaehler_null
innen 'sudo systemctl stop familienwoelkchen-tor'; sleep 3
pruef $(zu t; echo $?) "Tor gestoppt: Tor-Gerät erreicht nichts (kein HTTPS, kein neues DNS, kein ICMP)"
normal "Tor gestoppt"
geschlossen "Tor gestoppt"
innen 'sudo systemctl start familienwoelkchen-tor'
pruef $(bis 240 "web t"; echo $?) "nach dem Start wieder über Tor"

echo "== Ausfall: Tor abgestürzt (SIGKILL)"
zaehler_null
innen 'sudo systemctl kill -s KILL familienwoelkchen-tor'; sleep 1
pruef $(zu t; echo $?) "Tor abgestürzt: Tor-Gerät erreicht nichts"
normal "Tor abgestürzt"
pruef $(bis 240 "web t"; echo $?) "systemd startet Tor neu; wieder über Tor"
geschlossen "Tor abgestürzt"

echo "== Manipulation: Umleitung entfernt, Gerät zusätzlich im normalen Set"
zaehler_null
innen "sudo nft flush chain inet familienwoelkchen vpn_vor"
pruef $(zu t; echo $?) "ohne Umleitungsregeln: Tor-Gerät erreicht nichts (keine Weiterleitung, kein Server-DNS)"
normal "ohne Umleitungsregeln"
geschlossen "ohne Umleitungsregeln"
# Der Adapter gleicht alle 15 s ab; eingefroren bleibt das Fenster zwischen
# Regelreload und Abgleich für die Prüfung offen.
innen "sudo systemctl kill -s STOP familienwoelkchen-vpn; sudo systemctl restart nftables"; sleep 1
zaehler_anlegen; zaehler_null
innen "sudo nft list set inet familienwoelkchen vpn_tor4; sudo nft list set inet familienwoelkchen vpn_peer4" > "$tmp/rl"
pruef $(! grep -q "$(a4 t)" "$tmp/rl" && zu t; echo $?) "Regelreload (Sets leer): Tor-Gerät bis zum Abgleich gesperrt"
innen "sudo systemctl kill -s CONT familienwoelkchen-vpn"
pruef $(bis 60 "web t"; echo $?) "nach dem nächsten Abgleich wieder über Tor"
innen "sudo nft add element inet familienwoelkchen vpn_peer4 '{ $(a4 t) }'; sudo nft add element inet familienwoelkchen vpn_peer6 '{ $(a6 t) }'"
probe t tcp $E 7000 68616c6c6f > "$tmp/m"; ns t "ping -c2 -W2 $E" > "$tmp/m2" 2>&1; x=$(istor t)
pruef $(! grep -qx ANTWORT "$tmp/m" && grep -q " 0 received" "$tmp/m2" && [ "$x" != FEHLER ] && [ "$x" != KEIN-TOR ]; echo $?) "zusätzlich im normalen Set: Tor-Prüfung greift zuerst, weiter nur über Tor"
pruef $(warte 30 "! \"$V\" ssh $z 'sudo nft list set inet familienwoelkchen vpn_peer4' | grep -q '$(a4 t)'"; echo $?) "der nächste Abgleich entfernt den fremden Eintrag"
normal "Manipulation"
geschlossen "Manipulation"

echo "== Moduswechsel mit gehaltener Verbindung"
zaehler_null
geschlossen "vor dem Wechsel"
modus t normal > /dev/null
probe t halten $E2 7000 40 > "$tmp/h1" 2>&1 &
hp=$!; sleep 10
modus t tor > "$tmp/mw"; wait $hp; sed 's/^/  /' "$tmp/h1"
python3 -c "import sys; l=[x for x in open('$tmp/h1') if x.startswith('LETZTES_ECHO')]; sys.exit(0 if l and 8 < float(l[0].split()[1]) < 14 else 1)"
pruef $? "normal → Tor: direkte Verbindung endet mit dem Wechsel"
zaehler_null
innen "sudo conntrack -L -s $(a4 t) 2>/dev/null | grep -c 'src=$E2 dst=198.51.100.10'" > "$tmp/ct"
pruef $([ "$(cat "$tmp/ct")" = 0 ] && grep -q '"ok":true' "$tmp/mw"; echo $?) "kein Verbindungseintrag mehr mit direktem Weg"
ns t "curl -s -o /dev/null -m 120 --limit-rate 30k -w '%{size_download}' https://deb.debian.org/debian/dists/trixie/main/Contents-amd64.gz; echo \" rc=\$?\"" > "$tmp/dl" 2>&1 &
hp=$!; sleep 25
geschlossen "Tor-Download vor dem Wechsel"
ts=$(date +%s); modus t normal > "$tmp/mw2"; wait $hp; te=$(date +%s)
echo "  Tor-Download: $(cat "$tmp/dl") Bytes, Ende $((te-ts)) s nach Beginn des Wechsels"
pruef $(grep -q '"ok":true' "$tmp/mw2" && grep -q "rc=[1-9]" "$tmp/dl" && [ $((te-ts)) -lt 40 ]; echo $?) "Tor → normal: über Tor laufende Verbindung endet mit dem Wechsel"
x=$(ns t "curl -s -m 20 https://check.torproject.org/api/ip" | python3 -c "import json,sys; print(json.load(sys.stdin).get('IsTor'))" 2>/dev/null)
pruef $([ "$x" = False ]; echo $?) "danach normaler Weg (IsTor: $x)"
modus t tor > /dev/null; zaehler_null

echo "== Fehlgeschlagene Umstellung"
modus t normal > /dev/null
innen 'sudo systemctl stop familienwoelkchen-tor'
modus t tor > "$tmp/f"; sed 's/^/  /' "$tmp/f"
zaehler_null
vs geraet "{\"id\":\"$(gid t)\"}" | feld "d['geraet'].get('umschaltung_offen')" > "$tmp/fo"
innen "sudo nft list set inet familienwoelkchen vpn_tor4; sudo nft list set inet familienwoelkchen vpn_peer4" > "$tmp/sets"
pruef $(grep -q '"code":"VPN_UMSCHALTUNG"' "$tmp/f" && grep -qx True "$tmp/fo" && ! grep -q "$(a4 t)" "$tmp/sets"; echo $?) "Tor aus: Umstellung abgelehnt, Gerät bleibt gesperrt (in keinem Set)"
pruef $(zu t && ! ns t "ping -c1 -W2 10.218.0.1" >/dev/null 2>&1; echo $?) "gesperrtes Gerät erreicht weder Internet noch Server"
sleep 20; pruef $(zu t; echo $?) "auch nach weiteren Abgleichen gesperrt"
geschlossen "fehlgeschlagene Umstellung"
innen 'sudo systemctl start familienwoelkchen-tor'
k=0; until modus t tor | grep -q '"ok":true'; do k=$((k+1)); [ $k -ge 20 ] && break; sleep 10; done
pruef $([ $k -lt 20 ]; echo $?) "erneuter Versuch gelingt, sobald Tor antwortet ($k Fehlversuche)"
x=$(istor t); pruef $([ "$x" != FEHLER ] && [ "$x" != KEIN-TOR ]; echo $?) "danach wieder über Tor ($x)"
normal "Umstellung"
geschlossen "nach der Umstellung"

echo "== Abwahl und Wiederwahl im Adminbereich"
zaehler_null
br tor.waehlen '{"aktiv":false}' > "$tmp/w"; sed 's/^/  /' "$tmp/w"
# Die Wahl wird ohne Neustart des Brokers seit der Installation geändert
# (S7-Laborbefund: Wahlverzeichnis im Namensraum des Brokers schreibgeschützt).
innen 'systemctl is-active familienwoelkchen-tor; systemctl is-enabled familienwoelkchen-tor; cat /etc/familienwoelkchen/tor/wahl.json | tr -d " \n"; echo; sudo nft list set inet familienwoelkchen vpn_tor4' > "$tmp/aw"
pruef $(grep -q '"ok":true' "$tmp/w" && grep -qx inactive "$tmp/aw" && grep -qx disabled "$tmp/aw" && grep -q '"gewaehlt":false' "$tmp/aw" && ! grep -q "$(a4 t)" "$tmp/aw"; echo $?) "abgewählt: Tor gestoppt und deaktiviert, Tor-Geräte aus jedem Set"
pruef $(zu t && zu u; echo $?) "abgewählt: Tor-Geräte gesperrt, kein Rückfall auf direkten Verkehr"
modus a tor > "$tmp/aw2"
pruef $(grep -q '"code":"VPN_TOR_ABGEWAEHLT"' "$tmp/aw2"; echo $?) "abgewählt: Umstellen auf Tor abgelehnt"
# Ging die Umstellung doch durch, a für die folgenden Phasen zurückstellen.
grep -q '"ok":true' "$tmp/aw2" && modus a normal > /dev/null
normal "Tor abgewählt"
sleep 75; o=$(offen); echo "  offene Ereignisse: $o"
pruef $(echo "$o" | grep -q "TOR_ABGEWAEHLT" && ! echo "$o" | grep -q "DIENST_AUSGEFALLEN/tor"; echo $?) "Hinweis TOR_ABGEWAEHLT offen; gestoppter Tor gilt nicht als Ausfall"
geschlossen "Tor abgewählt"
innen "sudo script -qec 'familienwoelkchen selbsttest' /dev/null" > "$tmp/sa" 2>&1
pruef $(tr -d '\r' < "$tmp/sa" | grep -a -q "\[Hinweis\] VPN – Tor-Modus"; echo $?) "Selbsttest: abgewählter Tor-Modus als Hinweis"
br tor.waehlen '{"aktiv":true}' > "$tmp/w2"
pruef $(grep -q '"ok":true' "$tmp/w2" && [ "$(innen 'systemctl is-active familienwoelkchen-tor; systemctl is-enabled familienwoelkchen-tor' | tr '\n' ' ')" = "active enabled " ]; echo $?) "wiedergewählt: Tor läuft und startet automatisch"
pruef $(bis 300 "web t"; echo $?) "Tor-Geräte ohne weiteren Schritt wieder über Tor"
pruef $(! offen | grep -q TOR_ABGEWAEHLT; echo $?) "Hinweis aufgehoben"
geschlossen "Wiederwahl"

echo "== Selbsttest"
warte 360 "\"$V\" ssh $z 'sudo python3 /home/labor/sock.py dns status' | python3 -c \"import json,sys; t=json.load(sys.stdin)['daten']['tor']; sys.exit(0 if t['geprueft'] and t['erreichbar'] else 1)\""
innen "sudo script -qec 'familienwoelkchen selbsttest' /dev/null" > "$tmp/st" 2>&1
tr -d '\r' < "$tmp/st" | grep -a -A1 -E "^ *\[[^]]*\] (VPN – |DNS-Filter – |Firewall – |Dienste – )" | sed 's/^/  /'
pruef $(tr -d '\r' < "$tmp/st" | grep -a -q "\[in Ordnung\] VPN – Tor-Modus" && tr -d '\r' < "$tmp/st" | grep -a -q "\[in Ordnung\] Firewall – " && tr -d '\r' < "$tmp/st" | grep -a -q "\[in Ordnung\] VPN – WireGuard"; echo $?) "Selbsttest: Tor-Modus, Tunnel und Firewall (mit Tor-Ketten) in Ordnung"

br job.starten '{"art":"lueckenabgleich"}' > /dev/null
luecke() { br jobs.liste | python3 -c "import json,sys; j=[x for x in json.load(sys.stdin)['daten'] if x['art']=='lueckenabgleich'][0]; print(j['zustand'], j.get('fehlercode',''))"; }
bis 120 "luecke | grep -qE '^(succeeded|failed)'"; luecke > "$tmp/lu"
pruef $(grep -q '^succeeded' "$tmp/lu"; echo $?) "Lückenabgleich mit dem Etherpad-Bündel gespeichert ($(cat "$tmp/lu"))"

echo "== Paketmitschnitt der Tor-Phasen"
# Ausgenommen ist Eigenverkehr des Servers: die Port-25-Prüfung der Überwachung
# (smtp_pruefziele der Laborkonfiguration enthält $E) und NTS-NTP auf dem im
# Schlüsselaustausch vereinbarten Port 4123 (Netnod). Geräteverkehr dorthin wäre
# vorher an den Zählern hinter der Firewall aufgefallen (TCP zu Port 25 leitet
# die Firewall ohnehin auf Tor um, UDP weist sie ab).
innen "for i in $ifs; do sudo systemctl stop fw-mit-\$i; done; sleep 1; for i in $ifs; do echo \"\$i \$(sudo tcpdump -r /root/mit-\$i.pcap -n 2>/dev/null | wc -l) Pakete, zu $E: \$(sudo tcpdump -r /root/mit-\$i.pcap -n 'ip host $E and not tcp port 25' 2>/dev/null | wc -l), DNS zu 9.9.9.9/1.1.1.1: \$(sudo tcpdump -r /root/mit-\$i.pcap -n '(host 9.9.9.9 or host 1.1.1.1) and port 53' 2>/dev/null | wc -l), IPv6: \$(sudo tcpdump -r /root/mit-\$i.pcap -n 'ip6 and not icmp6' 2>/dev/null | wc -l), UDP außer DNS/NTP/DHCP: \$(sudo tcpdump -r /root/mit-\$i.pcap -n 'udp and not port 53 and not port 123 and not port 4123 and not port 67 and not port 68' 2>/dev/null | wc -l), Marke: \$(sudo grep -a -c $marke /root/mit-\$i.pcap)\"; done" > "$tmp/mit"; sed 's/^/  /' "$tmp/mit"
pruef $(! grep -v "zu $E: 0, DNS zu 9.9.9.9/1.1.1.1: 0, IPv6: 0, UDP außer DNS/NTP/DHCP: 0, Marke: 0$" "$tmp/mit" | grep -q . && [ "$(wc -l < "$tmp/mit")" -ge 2 ]; echo $?) "Mitschnitt: kein Paket ins Labornetzziel, kein DNS an fremde Server, kein IPv6, kein fremdes UDP, keine angefragten Namen im Klartext"

echo "== Datensparsamkeit"
innen "sudo journalctl -b -u familienwoelkchen-tor --no-pager" > "$tmp/tj" 2>&1
innen "sudo journalctl -b -u familienwoelkchen-tor -u familienwoelkchen-dns -u familienwoelkchen-vpn --no-pager" > "$tmp/dj" 2>&1
innen "sudo sh -c 'python3 -c \"import sqlite3,sys; c=sqlite3.connect(sys.argv[1]); [print(l) for l in c.iterdump()]\" /var/lib/familienwoelkchen-dns/dns.db; python3 -c \"import sqlite3,sys; c=sqlite3.connect(sys.argv[1]); [print(l) for l in c.iterdump()]\" /var/lib/familienwoelkchen-wg/vpn.db'" > "$tmp/db"
innen "sudo ls -la /var/lib/familienwoelkchen-tor/" | sed 's/^/  /'
pruef $(! grep -a -q -e "10\.218\.0\.[0-9]" -e "$marke" -e "check.torproject" "$tmp/tj" && ! grep -a -q "$marke" "$tmp/dj" "$tmp/db"; echo $?) "Tor-Protokoll ohne Geräteadressen und Ziele; Datenbanken ohne angefragte Namen"

echo "== Neustart"
innen 'sudo systemctl reboot' 2>/dev/null; sleep 20; until innen true 2>/dev/null; do sleep 3; done; sleep 20
zaehler_anlegen; zaehler_null
pruef $(innen 'systemctl is-active familienwoelkchen-tor familienwoelkchen-vpn familienwoelkchen-dns' | grep -c active | grep -qx 3; echo $?) "nach Neustart: Tor, Adapter und Filter aktiv"
pruef $(bis 300 "web t"; echo $?) "Tor-Gerät nach Neustart wieder über Tor"
normal "Neustart"
geschlossen "Neustart"

echo "== Sicherung und Wiederherstellung"
age-keygen -o "$tmp/k.txt" 2>/dev/null; empf=$(age-keygen -y "$tmp/k.txt")
br sicherung.empfaenger "{\"empfaenger\":\"$empf\"}" > /dev/null
auftrag sicherung-klein > "$tmp/sk"; cat "$tmp/sk" | sed 's/^/  /'
innen 'sudo sh -c "cat \$(ls -t /var/lib/familienwoelkchen-admin/sicherungen/*.age | head -1)"' > "$tmp/s.age"
modus t normal > /dev/null
"$V" scp "$z" "$tmp/s.age" vm:/home/labor/s.age; "$V" scp "$z" "$tmp/k.txt" vm:/home/labor/k.txt
innen "(grep -h AGE-SECRET-KEY /home/labor/k.txt; sleep 2; echo wiederherstellen) | sudo script -qec 'familienwoelkchen restore --archiv /home/labor/s.age' /dev/null" > "$tmp/rs" 2>&1; tr -d '\r' < "$tmp/rs" | grep -v "AGE-SECRET" | tail -3 | sed 's/^/  /'
innen 'shred -u /home/labor/k.txt'
warte 60 "\"$V\" ssh $z 'sudo python3 /home/labor/sock.py vpn status' | grep -q pruefung"
zaehler_anlegen 2>/dev/null; zaehler_null
vs geraet "{\"id\":\"$(gid t)\"}" | feld "d['geraet']['modus'], d['geraet'].get('gesperrt')" > "$tmp/rg"
pruef $(grep -qx "tor True" "$tmp/rg" && zu t; echo $?) "nach der Wiederherstellung: Tor-Modus aus der Sicherung, Gerät gesperrt bis zur Freigabe"
vs freigeben > /dev/null
pruef $(bis 120 "web t" && innen "sudo nft list set inet familienwoelkchen vpn_tor4" | grep -q "$(a4 t)"; echo $?) "nach der Freigabe wieder im Tor-Pfad"
normal "Wiederherstellung"
geschlossen "Wiederherstellung"

echo "== Messwerte"
innen 'for u in familienwoelkchen-tor familienwoelkchen-dns familienwoelkchen-vpn; do echo "  $u: $(systemctl show -p MemoryCurrent --value $u | numfmt --to=iec) aktuell, Spitze $(systemctl show -p MemoryPeak --value $u | numfmt --to=iec)"; done; sudo du -sh /var/lib/familienwoelkchen-tor | sed "s/^/  Tor-Zustand: /"; dpkg-query -W -f "  \${Package} \${Version}\n" tor'

echo
echo "Abnahme S7: $fails Fehler"
exit $([ $fails = 0 ] && echo 0 || echo 1)
