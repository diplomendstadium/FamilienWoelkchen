#!/bin/sh
# S5-Abnahme (Etherpad) auf lokalen Labor-VMs mit Testbuild (kein Produktcode):
# Installation, Dienst und Sandbox, Volume, Selbsttest, Pfade von außen,
# echte Editorverbindungen (Starttext, zwei Editoren, gleichzeitiges Schreiben,
# Nur-Lesen, Chat, Textgrenze), Fristen (24 Stunden, zwei Monate, Lesen
# verlängert nicht, Ablauf zur Laufzeit und beim Start), Zähler und Topliste,
# Sperren/Entsperren/Löschen mit offenen Editoren, Plattenschutz über die
# Sperrdatei und echte Plattenstufen D2 bis D4, Ratenbegrenzung, kleine
# Sicherung und Wiederherstellung, Abwahl und Wiederwahl, Neustart.
# Voraussetzung wie docs/s3/labor/README.md. Aufruf: abnahme.sh FREIGABE_DIR
# OHNE_INSTALLATION=1 nutzt die laufende Ziel-VM s5-ziel.
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
V=$here/../../s1/labor/vm.sh
S3=$here/../../s3/labor
rel=$1; z=s5-ziel; n=s1-netz
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
fails=0
pruef() { if [ "$1" = 0 ]; then echo "OK      $2"; else echo "FEHLER  $2"; fails=$((fails+1)); fi; }
innen() { "$V" ssh "$z" "$@"; }
aussen() { "$V" ssh "$n" "$@"; }
br() { innen "sudo familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"$1\",\"args\":${2:-{\}}}'"; }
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
# pad PHASE …: Editorprüfung auf der Ziel-VM über Caddy (docs/s5/labor/pad-pruefen.cjs)
pad() { innen "cd /opt/familienwoelkchen-etherpad/aktuell/src && NODE_EXTRA_CA_CERTS=/home/labor/pebble.pem node --require tsx/cjs /home/labor/pad-pruefen.cjs $*"; }
# db PYTHON: Zugriff auf die Etherpad-Datenbank (nur bei gestopptem Dienst schreiben)
db() { innen "sudo python3 -c \"import sqlite3,json,time; c=sqlite3.connect('/srv/etherpad/daten/etherpad.db'); $1\""; }
meta() { db "r=c.execute('select value from store where key=?',('fw:meta:$1',)).fetchone(); print(r[0] if r else 'keine')"; }
ep_stop() { innen 'sudo systemctl stop familienwoelkchen-etherpad'; }
ep_start() { innen 'sudo systemctl start familienwoelkchen-etherpad'; warte 120 "\"$V\" ssh $z 'sudo familienwoelkchen broker-anfrage etherpad.status' | grep -q '\"pads\"'"; }
# Die Infrastruktur-VM fragt für ihre eigenen Abrufe nicht die Testzone; Namen fest auflösen.
CR="--resolve pad.familie.test:443:198.51.100.10 --resolve familie.test:443:198.51.100.10 --cacert /home/labor/pebble.pem"
url() { aussen "curl -s -o /dev/null -w '%{http_code} %{redirect_url}' $CR $*"; }

if [ "${OHNE_INSTALLATION:-}" != 1 ]; then
	echo "== Frische Ziel-VM und Installation"
	"$V" rm "$z" 2>/dev/null; "$V" start "$z" 4096 2246 40 198.51.100.10 | tail -1
	"$S3/installieren.sh" "$z" "$rel" 1 -- --domain familie.test --ipv6 nein | tail -1
fi
pruef $([ "$(innen cat /home/labor/install-1.log.rc)" = 0 ]; echo $?) "Installation mit Etherpad: Exitcode 0"
[ $fails = 0 ] || { innen 'grep -a -v "^{" /home/labor/install-1.log | tail -8'; echo "Abnahme S5: abgebrochen (Installation)"; exit 1; }
python3 -c "import json; print(json.load(open('$HOME/.cache/fw-labor/s2/testlabor.json'))['zertifikat_ca_pem'])" > "$tmp/pebble.pem"
for vm in "$z" "$n"; do "$V" scp "$vm" "$tmp/pebble.pem" vm:/home/labor/pebble.pem; done
"$V" scp "$z" "$here/pad-pruefen.cjs" vm:/home/labor/pad-pruefen.cjs

echo "== Dienst, Rechte und Sandbox"
innen 'for u in srv-etherpad.mount familienwoelkchen-etherpad.service; do echo "$u $(systemctl is-active $u) $(systemctl is-enabled $u)"; done; node --version' > "$tmp/u"; cat "$tmp/u"
pruef $(! grep -v -e "active enabled" -e "^v26\." "$tmp/u" | grep -q .; echo $?) "Etherpad und Volume laufen und starten automatisch; Node.js 26"
innen "sudo sh -c 'p=\$(systemctl show -p MainPID --value familienwoelkchen-etherpad); grep -E \"^(Uid|CapEff|NoNewPrivs|Seccomp):\" /proc/\$p/status | tr -s \"\t\" \" \" | tr \"\n\" \" \"; [ \"\$(readlink /proc/\$p/ns/net)\" != \"\$(readlink /proc/1/ns/net)\" ] && echo eigenes-netz; ss -ltnp | grep -c node; systemd-analyze security familienwoelkchen-etherpad.service | tail -1'" > "$tmp/s"; cat "$tmp/s"
pruef $(grep -q "CapEff: 0000000000000000" "$tmp/s" && grep -q "NoNewPrivs: 1" "$tmp/s" && grep -q "Seccomp: 2" "$tmp/s" && grep -q eigenes-netz "$tmp/s" && grep -qx 0 "$tmp/s"; echo $?) "Etherpad ohne Capabilities, mit Systemaufruffilter, eigenem Netznamensraum und ohne TCP-Port"
innen 'sudo stat -c "%U:%G %a %n" /run/familienwoelkchen-etherpad/etherpad.sock /var/lib/familienwoelkchen-etherpad/konfig /var/lib/familienwoelkchen-etherpad/konfig/settings.json /var/lib/familienwoelkchen-etherpad/intern.key /var/lib/familienwoelkchen-etherpad/daten.img /srv/etherpad/daten /opt/familienwoelkchen-etherpad/aktuell/src/node/server.ts' > "$tmp/r"; cat "$tmp/r"
pruef $(grep -q "^fw-etherpad:fw-etherpad-web 770 .*etherpad.sock" "$tmp/r" && grep -q "^fw-etherpad:fw-etherpad-web 700 .*/konfig$" "$tmp/r" && grep -q "^fw-etherpad:fw-etherpad-web 600 .*settings.json" "$tmp/r" && grep -q "^root:root 600 .*intern.key" "$tmp/r" && grep -q "^root:root 600 .*daten.img" "$tmp/r" && grep -q "^root:root [67][45][45] .*server.ts" "$tmp/r"; echo $?) "Rechte: Socket nur Caddy/Broker, Konfiguration und Daten nur fw-etherpad, Code root-eigen"
innen 'sudo -u caddy cat /var/lib/familienwoelkchen-etherpad/konfig/settings.json 2>&1 | head -1; sudo -u fw-etherpad touch /opt/familienwoelkchen-etherpad/aktuell/src/x 2>&1 | head -1; sudo -u fw-admin curl -s --unix-socket /run/familienwoelkchen-etherpad/etherpad.sock http://x/ 2>&1 | head -1; echo "rc=$?"; id caddy' > "$tmp/x"; cat "$tmp/x"
pruef $([ "$(grep -c -i "denied\|keine berechtigung" "$tmp/x")" -ge 2 ] && grep -q "fw-etherpad-web" "$tmp/x"; echo $?) "Caddy liest die Konfiguration nicht, Etherpad schreibt keinen Code"
innen 'sudo -u fw-admin curl -s -o /dev/null -w "%{http_code}" --unix-socket /run/familienwoelkchen-etherpad/etherpad.sock http://x/ 2>&1; echo' > "$tmp/fa"
pruef $(grep -qv "^200" "$tmp/fa"; echo $?) "fw-admin erreicht den Etherpad-Socket nicht ($(cat "$tmp/fa"))"

echo "== Datenvolume"
innen 'echo "$(findmnt -n -o SOURCE,OPTIONS /srv/etherpad) $(systemctl cat srv-etherpad.mount | grep ^Options=)"; grep -c etherpad /etc/fstab; stat -c "%s %b %B" /var/lib/familienwoelkchen-etherpad/daten.img' > "$tmp/v"; cat "$tmp/v"
python3 - "$tmp/v" <<'P'; pruef $? "Etherpad-Volume 1 GiB, vollständig belegt, per Mount-Unit mit nodiscard,noexec"
import sys
l = open(sys.argv[1]).read().split("\n")
g, b, bs = map(int, l[2].split())
sys.exit(0 if "nodiscard" in l[0] and "noexec" in l[0] and l[1].strip() == "0" and g == 2**30 and b * bs >= g else 1)
P

echo "== Selbsttest"
innen "sudo script -qec 'familienwoelkchen selbsttest' /dev/null" > "$tmp/st" 2>&1
tr -d '\r' < "$tmp/st" | grep -a Etherpad | sed 's/^/  /'
pruef $([ "$(tr -d '\r' < "$tmp/st" | grep -a -c '\[in Ordnung\] Etherpad')" = 3 ]; echo $?) "Selbsttest: Dienst und Fristplugin, Außenkontakte aus, Volume in Ordnung"

echo "== Von außen: Startseite und erlaubte Pfade"
aussen "curl -s -D - $CR https://pad.familie.test/" > "$tmp/start"
pruef $(grep -q "^HTTP/2 200" "$tmp/start" && grep -qi "content-security-policy: default-src 'none'; script-src 'self'" "$tmp/start" && grep -q "zwei Monate nach der letzten Bearbeitung" "$tmp/start" && grep -q "Eine Liste aller Pads gibt es nicht" "$tmp/start"; echo $?) "Startseite mit Erklärung, Fristen und strenger CSP"
aussen "curl -s $CR https://familie.test/" | grep -c "pad.familie.test" > "$tmp/hs"
pruef $(grep -qx 1 "$tmp/hs"; echo $?) "Hauptstartseite verlinkt Etherpad"
r1=$(url "'https://pad.familie.test/oeffnen?name=Urlaub-2027'"); r2=$(url https://pad.familie.test/p/Urlaub-2027); echo "  $r1 | $r2"
pruef $(echo "$r1" | grep -q "^303 https://pad.familie.test/p/Urlaub-2027" && echo "$r2" | grep -q "^301 https://pad.familie.test/p/urlaub-2027"; echo $?) "Öffnen ohne JavaScript, Namen werden klein geschrieben"
for p in /admin /admin/ /api/1.3.0/listAllPads /api /health /stats /fw-intern/uebersicht /p/a.b /p/x/import /tokenTransfer/1 /settings.json /var/installed_plugins.json; do echo "$p $(url "https://pad.familie.test$p" | cut -d' ' -f1)"; done > "$tmp/pf"; tr '\n' ' ' < "$tmp/pf"; echo
pruef $(! grep -v " 404$" "$tmp/pf" | grep -q .; echo $?) "Admin, API, Status, interne Schnittstelle, Import und ungültige Namen antworten 404"

echo "== Editor über Caddy"
pad editor > "$tmp/e" 2>&1; cat "$tmp/e" | grep -v '^PAD\|^RO\|^Fehler'
grep -q "^Fehler: 0" "$tmp/e" || fails=$((fails+1))
P1=$(sed -n 's/^PAD //p' "$tmp/e")
RO=$(sed -n 's/^RO //p' "$tmp/e")
pruef $([ "$(url "https://pad.familie.test/p/$RO" | cut -d' ' -f1)" = 200 ]; echo $?) "Nur-Lesen-Link über HTTP erreichbar"

echo "== Fristen"
meta "$P1" > "$tmp/m1"
python3 - "$tmp/m1" <<'P'; pruef $? "bearbeitetes Pad: Ablauf zwei Kalendermonate nach der letzten Änderung"
import json, sys
m = json.loads(open(sys.argv[1]).read())
tage = (m["x"] - m["e"]) / 86400000
print("        Anlage %d, letzte Änderung %d, Ablauf nach %.2f Tagen" % (m["a"], m["e"], tage))
sys.exit(0 if 58.9 < tage < 62.1 and m["s"] is None else 1)
P
pad anlegen 1 > /dev/null; P2=$(db "print(sorted((json.loads(v)['a'],k[8:]) for k,v in c.execute('select key,value from store where key like \\\"fw:meta:menge-%\\\"'))[-1][1])")
meta "$P2" > "$tmp/m2"
python3 -c "import json,sys; m=json.load(open('$tmp/m2')); sys.exit(0 if m['e'] is None and m['x']-m['a']==86400000 else 1)"; pruef $? "unbearbeitetes Pad ($P2): Ablauf 24 Stunden nach der Anlage"
pad oeffnen "$P2" offen > /dev/null; sleep 2; meta "$P2" > "$tmp/m3"
pruef $(cmp -s "$tmp/m2" "$tmp/m3"; echo $?) "Öffnen und Lesen verlängern die Frist nicht"

echo "== Ablauf beim Start und zur Laufzeit"
ep_stop
db "now=int(time.time()*1000)
for k,x in (('$P2',now-1000),):
    m=json.loads(c.execute('select value from store where key=?',('fw:meta:'+k,)).fetchone()[0]); m['x']=x
    c.execute('update store set value=? where key=?',(json.dumps(m),'fw:meta:'+k))
c.commit()"
ep_start
db "print(c.execute('select count(*) from store where key like ? or key like ?',('pad:$P2%','fw:%:$P2')).fetchone()[0])" > "$tmp/a1"
pruef $(grep -qx 0 "$tmp/a1"; echo $?) "abgelaufenes Pad vor der Freigabe nach dem Start entfernt (Inhalt, Revisionen, Metadaten)"
ep_stop
db "now=int(time.time()*1000)
m=json.loads(c.execute('select value from store where key=?',('fw:meta:$P1',)).fetchone()[0]); m['x']=now+120000
c.execute('update store set value=? where key=?',(json.dumps(m),'fw:meta:$P1')); c.commit()"
ep_start
# Ein Editor tritt nur bei (keine Änderung, Frist bleibt kurz) und muss beim
# nächsten Bereinigungslauf (alle 5 Minuten) getrennt werden.
innen "cd /opt/familienwoelkchen-etherpad/aktuell/src && NODE_EXTRA_CA_CERTS=/home/labor/pebble.pem timeout 600 node --require tsx/cjs -e \"
const {io}=require(require('path').join(process.cwd(),'..','node_modules','.pnpm',require('fs').readdirSync('../node_modules/.pnpm').find(d=>d.startsWith('socket.io-client@')),'node_modules','socket.io-client'));
const s=io('https://pad.familie.test/',{transports:['websocket'],query:{padId:'$P1'},reconnection:false});
s.on('connect',()=>s.emit('message',{component:'pad',type:'CLIENT_READY',padId:'$P1',sessionID:null,token:'t.abc0123456789abcdef'}));
const t0=Date.now();let bereit=false;
s.on('message',m=>{if(m.type==='CLIENT_VARS'){bereit=true;console.log('BEREIT')} if(m.disconnect){console.log('GETRENNT '+m.disconnect+' nach '+Math.round((Date.now()-t0)/1000)+' s');process.exit(0)}});
s.on('disconnect',()=>{console.log('GETRENNT socket nach '+Math.round((Date.now()-t0)/1000)+' s');process.exit(0)});
\"" > "$tmp/o2" 2>&1; cat "$tmp/o2" | sed 's/^/  /'
db "print(c.execute('select count(*) from store where key like ?',('pad:$P1%',)).fetchone()[0])" > "$tmp/a2"
pruef $(grep -q BEREIT "$tmp/o2" && grep -q GETRENNT "$tmp/o2" && grep -qx 0 "$tmp/a2"; echo $?) "Frist läuft zur Laufzeit ab: offener Nur-Lese-Editor getrennt, Pad spätestens im nächsten Bereinigungslauf entfernt"
pad oeffnen "$P1" offen > "$tmp/o3"
pruef $? "abgelaufener Name wird bei erneutem Aufruf neu angelegt"

echo "== Zähler und Topliste"
ep_stop
db "import datetime
heute=datetime.date.today(); vm=(heute.replace(day=1)-datetime.timedelta(days=1)).strftime('%Y-%m'); m=heute.strftime('%Y-%m'); now=int(time.time()*1000)
for name,n in (('top-b',5),('top-a',5),('top-c',9),('top-d',1),('top-e',2),('top-f',3)):
    c.execute('insert or replace into store values (?,?)',('fw:meta:'+name,json.dumps({'a':now,'e':now,'x':now+86400000*30,'s':None})))
    c.execute('insert or replace into store values (?,?)',('fw:zahl:'+name,json.dumps({'m':vm,'n':n,'vm':None,'vn':0})))
    c.execute('insert or replace into store values (?,?)',('pad:'+name,json.dumps({'atext':{'text':'x\\\\n','attribs':'|1+2'},'pool':{'numToAttrib':{},'nextNum':0},'head':0,'chatHead':-1,'publicStatus':False,'savedRevisions':[]})))
c.execute('insert or replace into store values (?,?)',('fw:zahl:geloescht',json.dumps({'m':vm,'n':99,'vm':None,'vn':0})))
c.commit()"
ep_start
br etherpad.status > "$tmp/ue"; python3 -c "import json; u=json.load(open('$tmp/ue'))['daten']['uebersicht']; print('  ', u['vormonat'], [(t['pad'],t['aufrufe']) for t in u['top']], u['pads'])"
python3 -c "import json,sys; u=json.load(open('$tmp/ue'))['daten']['uebersicht']; sys.exit(0 if [t['pad'] for t in u['top']]==['top-c','top-a','top-b','top-f','top-e'] else 1)"
pruef $? "Topliste des Vormonats: fünf Pads, Gleichstand nach Pad-ID, gelöschtes Pad nicht verlinkt"
pad oeffnen top-d offen > /dev/null; pad oeffnen top-d offen > /dev/null
db "print(json.loads(c.execute('select value from store where key=?',('fw:zahl:top-d',)).fetchone()[0]))" > "$tmp/z"; cat "$tmp/z" | sed 's/^/  /'
pruef $(grep -q "'n': 2" "$tmp/z" && grep -q "'vn': 1" "$tmp/z"; echo $?) "Monatswechsel: laufender Monat zählt neu, Vormonat bleibt; nur zwei Monate gespeichert"
pruef $(! db "print(c.execute('select count(*) from store where value like ?',('%198.51.100%',)).fetchone()[0])" | grep -qv '^0$'; echo $?) "keine Clientadressen in der Etherpad-Datenbank"

echo "== Sperren, Entsperren und Löschen"
pad offen top-a 120 > "$tmp/o4" 2>&1 &
op=$!; warte 30 "grep -q BEREIT $tmp/o4"
br etherpad.aktion '{"aktion":"sperren","name":"top-a"}' > /dev/null
wait $op; grep -v Fehler "$tmp/o4" | grep -v BEREIT | sed 's/^/  /'
pruef $(grep -q "^OK.*getrennt" "$tmp/o4"; echo $?) "Sperren trennt offene Editoren sofort"
pruef $([ "$(url https://pad.familie.test/p/top-a | cut -d' ' -f1)" = 410 ]; echo $?) "gesperrtes Pad antwortet 410"
pad oeffnen top-a abgewiesen | grep -v ^Fehler | sed 's/^/  /'
br etherpad.aktion '{"aktion":"entsperren","name":"top-a"}' > /dev/null
pad oeffnen top-a offen | grep -v ^Fehler | sed 's/^/  /'
br etherpad.pad '{"name":"https://pad.familie.test/p/Top-A"}' | feld "d['existiert']" > "$tmp/su"
pruef $(grep -qx True "$tmp/su"; echo $?) "Suche nach Link findet das Pad"
br etherpad.aktion '{"aktion":"loeschen","name":"top-a"}' > /dev/null
db "print(c.execute('select count(*) from store where key like ? or key like ? or key=?',('pad:top-a%','fw:%:top-a','pad2readonly:top-a')).fetchone()[0])" > "$tmp/l"
pruef $(grep -qx 0 "$tmp/l"; echo $?) "Löschen entfernt Inhalt, Revisionen, Readonly-Zuordnung, Metadaten und Zähler"
offen > "$tmp/ev"; pruef $(grep -q ETHERPAD_PAD_GESPERRT "$tmp/ev" && grep -q ETHERPAD_PAD_GELOESCHT "$tmp/ev"; echo $?) "Sperren und Löschen erzeugen Ereignisse"

echo "== Plattenschutz über die Sperrdatei"
innen 'echo keine-neuen | sudo tee /var/lib/familienwoelkchen-etherpad/sperre >/dev/null'; sleep 7
pad anlegen 1 > "$tmp/k1"; pad oeffnen top-b offen > /dev/null; r=$?
pruef $(grep -q "ANGELEGT 0 von 1" "$tmp/k1" && [ $r = 0 ]; echo $?) "keine-neuen (D2): neue Pads abgelehnt, bestehende offen"
pad offen top-b 60 > "$tmp/o5" 2>&1 &
op=$!; warte 30 "grep -q BEREIT $tmp/o5"
innen 'echo schreibsperre | sudo tee /var/lib/familienwoelkchen-etherpad/sperre >/dev/null'
wait $op
pruef $(grep -q "^OK.*getrennt" "$tmp/o5"; echo $?) "schreibsperre (D3): offene Editoren getrennt"
innen 'echo offen | sudo tee /var/lib/familienwoelkchen-etherpad/sperre >/dev/null'; sleep 7

echo "== Plattenstufen über den Broker"
innen 'sudo install -d -o nobody -m 0700 /var/lib/fw-labor-fuell'
frei=$(innen "df -B1 --output=avail /var/lib | tail -1" | tr -d ' ')
innen "sudo -u nobody fallocate -l $((frei - 3300*1024*1024)) /var/lib/fw-labor-fuell/a"
warte 90 "\"$V\" ssh $z 'cat /var/lib/familienwoelkchen-etherpad/sperre' | grep -qx keine-neuen"
pruef $? "D2: Broker sperrt neue Pads ($(innen cat /var/lib/familienwoelkchen-etherpad/sperre))"
innen "sudo -u nobody fallocate -l $((600*1024*1024)) /var/lib/fw-labor-fuell/b"
warte 90 "\"$V\" ssh $z 'cat /var/lib/familienwoelkchen-etherpad/sperre' | grep -qx schreibsperre"
pruef $? "D3: Broker sperrt die Bearbeitung"
innen "sudo -u nobody fallocate -l $((1200*1024*1024)) /var/lib/fw-labor-fuell/c"
warte 90 "\"$V\" ssh $z 'systemctl is-active familienwoelkchen-etherpad' | grep -qx inactive"
r=$(url https://pad.familie.test/p/top-b | cut -d' ' -f1)
pruef $([ "$r" = 503 ]; echo $?) "D4: Etherpad geordnet gestoppt, Caddy antwortet 503"
br dienste.pruefen > /dev/null
pruef $(! offen | grep -q "DIENST_AUSGEFALLEN/etherpad"; echo $?) "D4: absichtlich gestopptes Etherpad gilt nicht als ausgefallen"
innen "sudo rm -rf /var/lib/fw-labor-fuell"
warte 480 "\"$V\" ssh $z 'systemctl is-active familienwoelkchen-etherpad; cat /var/lib/familienwoelkchen-etherpad/sperre' | tr '\n' ' ' | grep -q 'active offen'"
pruef $? "Rückkehr nach fünf stabilen Minuten: Etherpad läuft, Sperre aufgehoben"
warte 60 "[ \"\$(\"$V\" ssh $n \"curl -s -o /dev/null -w '%{http_code}' $CR https://pad.familie.test/p/top-b\")\" = 200 ]"; pruef $? "Caddy liefert Pads wieder aus"

echo "== Ratenbegrenzung neuer Pads"
sleep 65
pad anlegen 8 > "$tmp/rl"; cat "$tmp/rl" | sed 's/^/  /'
pruef $(grep -q "ANGELEGT 5 von 8" "$tmp/rl"; echo $?) "je Adresse höchstens fünf neue Pads im Burst"

echo "== Kleine Sicherung mit Etherpad"
age-keygen -o "$tmp/k.txt" 2>/dev/null; empf=$(age-keygen -y "$tmp/k.txt")
br sicherung.empfaenger "{\"empfaenger\":\"$empf\"}" >/dev/null
auftrag sicherung-klein > "$tmp/a"; cat "$tmp/a"
pruef $(grep -q "^succeeded" "$tmp/a"; echo $?) "kleine Sicherung mit Etherpad erstellt"
innen 'sudo sh -c "cat \$(ls -t /var/lib/familienwoelkchen-admin/sicherungen/*.age | head -1)"' > "$tmp/s.age"
age -d -i "$tmp/k.txt" "$tmp/s.age" | tar -t > "$tmp/inhalt"
pruef $(grep -q "etherpad/etherpad.db" "$tmp/inhalt" && grep -q "etherpad/version.json" "$tmp/inhalt"; echo $?) "Archiv enthält die Etherpad-Datenbank"
pruef $([ "$(innen systemctl is-active familienwoelkchen-etherpad)" = active ]; echo $?) "Etherpad läuft nach der Sicherung wieder"
# Nach der Sicherung: top-c löschen, top-b mit abgelaufener Frist sichern lassen
br etherpad.aktion '{"aktion":"loeschen","name":"top-c"}' > /dev/null
"$V" scp "$z" "$tmp/s.age" vm:/home/labor/s.age; "$V" scp "$z" "$tmp/k.txt" vm:/home/labor/k.txt
innen "(grep -h AGE-SECRET-KEY /home/labor/k.txt; sleep 2; echo wiederherstellen) | sudo script -qec 'familienwoelkchen restore --archiv /home/labor/s.age' /dev/null" > "$tmp/rs" 2>&1; tr -d '\r' < "$tmp/rs" | grep -v "AGE-SECRET" | tail -3 | sed 's/^/  /'
innen 'shred -u /home/labor/k.txt'
warte 120 "\"$V\" ssh $z 'sudo familienwoelkchen broker-anfrage etherpad.status' | grep -q '\"pads\"'"
pad oeffnen top-c offen > /dev/null
db "print(json.loads(c.execute('select value from store where key=?',('pad:top-c',)).fetchone()[0])['head'])" > "$tmp/rc"
pruef $(grep -qx 0 "$tmp/rc"; echo $?) "Wiederherstellung bringt das gelöschte Pad mit seinem Stand zurück"

echo "== Abwahl und Wiederwahl"
auftrag etherpad-abwahl > "$tmp/ab"; cat "$tmp/ab"
innen 'systemctl is-active familienwoelkchen-etherpad srv-etherpad.mount; ls /var/lib/familienwoelkchen-etherpad/daten.img 2>&1 | grep -c "Datei oder\|No such"; grep -c "pad.familie.test" /etc/caddy/Caddyfile; sudo python3 -c "import json; print(json.load(open(\"/var/lib/familienwoelkchen/installation.json\"))[\"eingaben\"][\"etherpad\"])"' > "$tmp/abw"; cat "$tmp/abw" | tr '\n' ' '; echo
pruef $(grep -q "^succeeded" "$tmp/ab" && [ "$(grep -c inactive "$tmp/abw")" = 2 ] && sed -n 3p "$tmp/abw" | grep -qx 1 && sed -n 4p "$tmp/abw" | grep -qx 0 && sed -n 5p "$tmp/abw" | grep -qx False; echo $?) "Abwahl: Pads gelöscht, Dienst und Volume entfernt, pad. nicht mehr in Caddy, Zustand ohne Etherpad"
r=$(aussen "curl -s -o /dev/null -w '%{http_code}' $CR https://pad.familie.test/ 2>&1"); echo "  pad. antwortet: $r"
pruef $([ "$r" != 200 ]; echo $?) "pad. wird nicht mehr ausgeliefert"
pruef $(aussen "curl -s $CR https://familie.test/" | grep -q "pad.familie.test"; [ $? = 1 ]; echo $?) "Startseite ohne Etherpad"
innen "sudo sh -c 'cd /var/lib/familienwoelkchen/freigaben/v0.1 2>/dev/null || cd /home/labor/freigabe; familienwoelkchen install --nicht-interaktiv --mit-etherpad --testlabor /var/lib/familienwoelkchen/testlabor.json > /home/labor/install-2.log 2>&1; echo \$? > /home/labor/install-2.log.rc'"
pruef $([ "$(innen cat /home/labor/install-2.log.rc)" = 0 ]; echo $?) "Wiederwahl mit install --mit-etherpad"
br etherpad.status | feld "d['uebersicht']['pads']" > "$tmp/wp"
pruef $(grep -qx 0 "$tmp/wp"; echo $?) "Wiederwahl beginnt mit leerem Padbestand"

echo "== Wiederholung und Neustart"
pad anlegen 1 > /dev/null
innen 'sudo systemctl reboot' 2>/dev/null; sleep 20; until innen true 2>/dev/null; do sleep 3; done; sleep 40
innen 'for u in srv-etherpad.mount familienwoelkchen-etherpad caddy; do systemctl is-active $u; done | sort | uniq -c' > "$tmp/nr"; cat "$tmp/nr"
pruef $(grep -q "3 active" "$tmp/nr"; echo $?) "nach Neustart: Volume, Etherpad und Caddy aktiv"
br etherpad.status | feld "d['uebersicht']['pads']" > "$tmp/np"
pruef $(grep -qx 1 "$tmp/np"; echo $?) "Pads überstehen den Neustart"

echo
echo "Abnahme S5: $fails Fehler"
exit $([ $fails = 0 ] && echo 0 || echo 1)
