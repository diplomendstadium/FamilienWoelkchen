#!/bin/sh
# S3-Teilpaket C in einem Lauf auf frischer Ziel-VM (nur Labor, Testbuild):
# Vollbackup-Erinnerung, Auftrag ohne Empfänger, Schlüssel über die Oberfläche,
# kleine Sicherung mit Download, Rechte der Ablage, Wiederherstellung im
# Terminal (falscher Schlüssel, manipuliertes Archiv, Erfolg), Zugänge
# bleiben unverändert, Ablauf nach 48 Stunden.
# Voraussetzung wie abnahme-a.sh. Aufruf: abnahme-c.sh FREIGABE_DIR
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
V=$here/../../s1/labor/vm.sh
S2=$here/../../s2/labor
rel=$1; z=s3-ziel; n=s1-netz
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
fails=0
pruef() { if [ "$1" = 0 ]; then echo "OK      $2"; else echo "FEHLER  $2"; fails=$((fails+1)); fi; }
innen() { "$V" ssh "$z" "$@"; }
br() { innen "sudo familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"$1\",\"args\":${2:-{\}}}'"; }
feld() { python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print($1)"; }
offen() { br ereignisse.liste | python3 -c "import json,sys; print(' '.join(sorted(r['code']+'/'+r.get('param','') for r in json.load(sys.stdin)['daten'] if not r.get('behoben'))))"; }
phase() { label=$1; shift; "$V" ssh "$n" "python3 -I /home/labor/betrieb-pruefen.py $*" > "$tmp/p" 2>&1; r=$?; grep -c '^OK' "$tmp/p" | sed "s/^/Prüfungen OK ($label): /"; grep -v '^OK' "$tmp/p" | grep -v '^Fehler: 0'; [ $r -eq 0 ] || fails=$((fails+1)); }
auftrag() {
	id=$(br job.starten "{\"art\":\"$1\"}" | feld "d['id']")
	i=0; while [ $i -lt 120 ]; do
		br job.status "{\"id\":$id}" > "$tmp/js"
		python3 -c "import json,sys; sys.exit(0 if json.load(open('$tmp/js'))['daten']['zustand'] in ('succeeded','failed','cancelled') else 1)" && break
		sleep 3; i=$((i+3))
	done
	python3 -c "import json; d=json.load(open('$tmp/js'))['daten']; print(d['zustand'], d.get('fehlercode','-'))"
}
# restore ARCHIV SCHLUESSELDATEI ANTWORT: im Pseudoterminal, Schlüssel und Bestätigung über stdin
restore() { innen "(cat $2; sleep 2; echo $3) | sudo script -qec 'familienwoelkchen restore --archiv $1' /dev/null"; }

echo "== Frische Ziel-VM und Installation"
"$V" rm "$z" 2>/dev/null; "$V" start "$z" 4096 2243 40 198.51.100.10 | tail -1
"$here/installieren.sh" "$z" "$rel" 1 -- --domain familie.test --ipv6 nein | tail -1
pruef $([ "$(innen cat /home/labor/install-1.log.rc)" = 0 ]; echo $?) "Installation"
innen 'sudo cat /root/zugangsdaten-1.json' > "$tmp/zd.json"; innen 'sudo rm -f /root/zugangsdaten-1.json'
"$V" ssh "$n" 'for i in $(seq 20 59); do sudo ip addr add 198.51.100.$i/24 dev ens4 2>/dev/null; done; true'
"$V" scp "$n" "$tmp/zd.json" vm:/home/labor/zd-s3.json; rm -f "$tmp/zd.json"
"$V" scp "$n" "$S2/verwaltung-pruefen.py" vm:/home/labor/
"$V" scp "$n" "$here/betrieb-pruefen.py" vm:/home/labor/
"$V" ssh "$n" 'rm -f /home/labor/s3-zustand.json /home/labor/s3-schluessel.txt /home/labor/s3-sicherung.age; curl -fsS --cacert /etc/pebble/ca.pem https://198.51.100.2:15000/roots/0 > /tmp/pebble-root.pem'
phase einrichten einrichten /home/labor/zd-s3.json
"$V" ssh "$n" 'rm -f /home/labor/zd-s3.json'

echo "== Erinnerung und Auftrag ohne Empfänger"
sleep 65
pruef $(offen | grep -q "BACKUP_ERINNERUNG/"; echo $?) "Vollbackup-Erinnerung (noch keines)"
auftrag sicherung-klein > "$tmp/a"; cat "$tmp/a"
pruef $(grep -q "failed SICHERUNG_KEIN_EMPFAENGER" "$tmp/a"; echo $?) "ohne Empfängerschlüssel keine Sicherung"
br sicherung.erinnerung '{"tage":5}' | grep -q BROKER_ANFRAGE_UNGUELTIG; pruef $? "Erinnerungsfrist unter 7 Tagen abgelehnt"
br sicherung.empfaenger '{"empfaenger":"age1plugin1abc"}' | grep -q BROKER_ANFRAGE_UNGUELTIG; pruef $? "Plugin-Empfänger abgelehnt"

echo "== Einstellung, Schlüssel, kleine Sicherung, Download"
br updates.verzoegerung '{"tage":9}' >/dev/null
for d in admin mail vpn; do innen "sudo sha256sum /var/lib/familienwoelkchen-$d/verwaltung.db"; done > "$tmp/db1"
phase sicherung sicherung
innen 'sudo stat -c "%U:%G %a" /var/lib/familienwoelkchen-admin/sicherungen /var/lib/familienwoelkchen-admin/sicherungen/*.age' > "$tmp/r"; cat "$tmp/r"
pruef $(grep -c "^fw-admin:fw-admin 7\?00\?" "$tmp/r" | grep -qx 2 && grep -q "700" "$tmp/r" && grep -q "600" "$tmp/r"; echo $?) "Ablage nur für fw-admin (0700/0600)"
br status.sicherung | feld "[(a['laeuft_ab']-a['erstellt'], a['zustand']) for a in d['archive']]" > "$tmp/f"; cat "$tmp/f"
pruef $(grep -q "(172800, 'bereit')" "$tmp/f"; echo $?) "Frist genau 48 Stunden"
"$V" scp "$n" vm:/home/labor/s3-sicherung.age "$tmp/s.age"
"$V" scp "$n" vm:/home/labor/s3-schluessel.txt "$tmp/k.txt"
pruef $(head -c 21 "$tmp/s.age" | grep -q "age-encryption.org/v1" && ! grep -a -q "verzoegerung" "$tmp/s.age"; echo $?) "heruntergeladenes Archiv verschlüsselt"
"$V" scp "$z" "$tmp/s.age" vm:/home/labor/s.age
"$V" scp "$z" "$tmp/k.txt" vm:/home/labor/k.txt
rm -f "$tmp/k.txt"

echo "== Wiederherstellung im Terminal"
innen '/usr/local/sbin/familienwoelkchen restore --archiv /home/labor/s.age </dev/null >/dev/null 2>&1'; pruef $([ $? = 2 ]; echo $?) "restore ohne root abgelehnt"
innen 'sudo familienwoelkchen restore --archiv /home/labor/s.age </dev/null >/dev/null 2>&1'; pruef $([ $? = 2 ]; echo $?) "restore ohne Terminal abgelehnt"
innen 'printf "AGE-SECRET-KEY-1%s\n" $(head -c 40 /dev/urandom | base32 | tr -d = | head -c 58) > /home/labor/fremd.txt'
innen 'python3 -c "import sys; d=bytearray(open(\"/home/labor/s.age\",\"rb\").read()); d[-30]^=1; open(\"/home/labor/kaputt.age\",\"wb\").write(d)"'
br updates.verzoegerung '{"tage":2}' >/dev/null
restore /home/labor/s.age /home/labor/fremd.txt nein > "$tmp/r1" 2>&1
pruef $(tr -d '\r' < "$tmp/r1" | grep -a -q "Archiv abgelehnt\|kein privater age-Schlüssel" && br status.updates | feld "d['verzoegerung_tage']" | grep -qx 2; echo $?) "falscher Schlüssel: abgelehnt, nichts verändert"
restore /home/labor/kaputt.age /home/labor/k.txt nein > "$tmp/r2" 2>&1
pruef $(tr -d '\r' < "$tmp/r2" | grep -a -q "Archiv abgelehnt" && br status.updates | feld "d['verzoegerung_tage']" | grep -qx 2; echo $?) "manipuliertes Archiv: abgelehnt, nichts verändert"
restore /home/labor/s.age /home/labor/k.txt nein > "$tmp/r3" 2>&1
pruef $(tr -d '\r' < "$tmp/r3" | grep -a -q "Abgebrochen" && tr -d '\r' < "$tmp/r3" | grep -a -q "Zugriffsdaten\|Zugangsdaten der Verwaltungszugänge" && br status.updates | feld "d['verzoegerung_tage']" | grep -qx 2; echo $?) "Zusammenfassung mit Ausschlüssen, ohne Bestätigung keine Änderung"
restore /home/labor/s.age /home/labor/k.txt wiederherstellen > "$tmp/r4" 2>&1
tr -d '\r' < "$tmp/r4" | grep -a -E "Sicherung vom|Wiederhergestellt" | sed 's/^/  /'
pruef $(br status.updates | feld "d['verzoegerung_tage']" | grep -qx 9 && offen | grep -q "SICHERUNG_WIEDERHERGESTELLT/"; echo $?) "Wiederherstellung: Einstellung zurück, Ereignis vermerkt"
for d in admin mail vpn; do innen "sudo sha256sum /var/lib/familienwoelkchen-$d/verwaltung.db"; done > "$tmp/db2"
pruef $(cmp -s "$tmp/db1" "$tmp/db2"; echo $?) "Zugänge admin, mail und vpn unverändert"
innen 'shred -u /home/labor/k.txt /home/labor/fremd.txt 2>/dev/null; rm -f /home/labor/*.age'

echo "== Ablauf nach 48 Stunden (Ablaufzeit im Betriebsspeicher auf jetzt gesetzt)"
innen "sudo python3 -c \"import sqlite3,time; c=sqlite3.connect('/var/lib/familienwoelkchen-betrieb/betrieb.db'); c.execute('PRAGMA busy_timeout=5000'); c.execute('UPDATE backup SET expires_at=? WHERE state=?', (int(time.time())-1,'bereit')); c.commit()\""
innen 'sudo systemctl start familienwoelkchen-jobs.service'; sleep 5
pruef $(innen 'sudo ls /var/lib/familienwoelkchen-admin/sicherungen | wc -l' | grep -qx 0 && br status.sicherung | feld "[a['zustand'] for a in d['archive']]" | grep -q geloescht; echo $?) "abgelaufenes Archiv gelöscht"
phase abgelaufen abgelaufen
"$V" ssh "$n" 'rm -f /home/labor/s3-schluessel.txt /home/labor/s3-sicherung.age'

echo "Fehler: $fails"
[ $fails -eq 0 ]
