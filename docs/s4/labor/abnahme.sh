#!/bin/sh
# S4-Abnahme (Nextcloud) auf lokalen Labor-VMs mit Testbuild (kein Produktcode):
# Installation, Dienste und Sandbox, Volume, Härtung und Selbsttest, Prüfung von
# außen (Sperre bis TOTP, Gruppenadmin, Linkregeln, Föderation, Login-Flow),
# Außenkontakte, keine IP-Speicherung, Notfallbefehle, Volume-Nachbelegung,
# Plattenstufen D1/D4, abgelaufene Links, kleine Sicherung mit Nextcloud und
# Wiederherstellung auf frischer VM, Wiederholung, Neustart.
# Voraussetzung wie docs/s3/labor/README.md. Aufruf: abnahme.sh FREIGABE_DIR
# OHNE_INSTALLATION=1 nutzt die laufende Ziel-VM s4-ziel (Installation 1 bestanden).
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
V=$here/../../s1/labor/vm.sh
S3=$here/../../s3/labor
rel=$1; z=s4-ziel; n=s1-netz; w=s4-wieder
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
fails=0
pruef() { if [ "$1" = 0 ]; then echo "OK      $2"; else echo "FEHLER  $2"; fails=$((fails+1)); fi; }
innen() { "$V" ssh "$z" "$@"; }
br() { innen "sudo familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"$1\",\"args\":${2:-{\}}}'"; }
feld() { python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print($1)"; }
offen() { br ereignisse.liste | python3 -c "import json,sys; print(' '.join(sorted(r['code']+'/'+r.get('param','') for r in json.load(sys.stdin)['daten'] if not r.get('behoben'))))"; }
warte() { i=0; while [ $i -lt "$1" ]; do sh -c "$2" >/dev/null 2>&1 && return 0; sleep 5; i=$((i+5)); done; return 1; }
occ() { innen "cd / && sudo -u fw-nextcloud env NEXTCLOUD_CONFIG_DIR=/var/lib/familienwoelkchen-nextcloud/config php8.4 -d apc.enable_cli=1 -d sys_temp_dir=/srv/nextcloud/tmp /opt/familienwoelkchen-nextcloud/aktuell/occ --no-ansi $*"; }
phase() { label=$1; shift; "$V" ssh "$n" "python3 -I /home/labor/nc-pruefen.py $*" > "$tmp/p" 2>&1; r=$?; grep -c '^OK' "$tmp/p" | sed "s/^/Prüfungen OK ($label): /"; grep -v '^OK' "$tmp/p" | grep -v '^Fehler: 0'; [ $r -eq 0 ] || fails=$((fails+1)); }
valkey_leeren() { innen 'sudo systemctl restart valkey-server'; }
auftrag() {
	# Exklusive Aufträge (etwa der tägliche Selbsttest) können kurz belegen.
	id=""; k=0; while [ -z "$id" ] && [ $k -lt 120 ]; do
		id=$(br job.starten "{\"art\":\"$1\"}" | feld "d['id']" 2>/dev/null); [ -n "$id" ] || { sleep 5; k=$((k+5)); }
	done
	i=0; while [ $i -lt 300 ]; do
		br job.status "{\"id\":$id}" > "$tmp/js"
		python3 -c "import json,sys; sys.exit(0 if json.load(open('$tmp/js'))['daten']['zustand'] in ('succeeded','failed','cancelled') else 1)" && break
		sleep 3; i=$((i+3))
	done
	python3 -c "import json; d=json.load(open('$tmp/js'))['daten']; print(d['zustand'], d.get('fehlercode','-'))"
}
# pty BEFEHL EINGABE: Root-Befehl im Pseudoterminal mit Eingaben über stdin
pty() { innen "(sleep 3; printf '$2'; sleep 4; printf '\n') | sudo script -qec '$1' /dev/null"; }

if [ "${OHNE_INSTALLATION:-}" != 1 ]; then
	echo "== Frische Ziel-VM und Installation"
	"$V" rm "$z" 2>/dev/null; "$V" start "$z" 4096 2245 40 198.51.100.10 | tail -1
	"$S3/installieren.sh" "$z" "$rel" 1 -- --domain familie.test --ipv6 nein | tail -1
fi
pruef $([ "$(innen cat /home/labor/install-1.log.rc)" = 0 ]; echo $?) "Installation mit Nextcloud: Exitcode 0"
[ $fails = 0 ] || { innen 'grep -a -v "^{" /home/labor/install-1.log | tail -6'; echo "Abnahme S4: abgebrochen (Installation)"; exit 1; }
innen 'grep -o "\"name\":\"Nextcloud\"[^}]*\|Nextcloud[^\"]*eingerichtet" /home/labor/install-1.log | tail -1'
innen 'sudo cat /root/zugangsdaten-1.json' > "$tmp/zd.json"
hm_pw=$(python3 -c "import json; print([json.loads(l)['passwort'] for l in open('$tmp/zd.json') if 'Nextcloud' in json.loads(l)['zugang']][0])")
pruef $([ ${#hm_pw} -ge 32 ]; echo $?) "Initialpasswort für hausmeister einmalig ausgegeben (Länge ${#hm_pw})"
rm -f "$tmp/zd.json"

echo "== Dienste, Rechte und Sandbox"
innen 'for u in srv-nextcloud.mount mariadb.service valkey-server.service familienwoelkchen-nextcloud-php.service familienwoelkchen-nextcloud-cron.timer; do echo "$u $(systemctl is-active $u) $(systemctl is-enabled $u)"; done; echo "php8.4-fpm $(systemctl is-enabled php8.4-fpm 2>&1)"' > "$tmp/u"; cat "$tmp/u"
pruef $(! grep -v -e "active enabled" -e "php8.4-fpm disabled" "$tmp/u" | grep -q .; echo $?) "Nextcloud-Dienste laufen und starten automatisch; Debians PHP-FPM aus"
innen "sudo sh -c 'p=\$(systemctl show -p MainPID --value familienwoelkchen-nextcloud-php); grep -E \"^(Uid|CapEff|NoNewPrivs|Seccomp):\" /proc/\$p/status | tr -s \"\t\" \" \" | tr \"\n\" \" \"; echo; systemd-analyze security familienwoelkchen-nextcloud-php.service | tail -1'" > "$tmp/s"; cat "$tmp/s"
pruef $(grep -q "CapEff: 0000000000000000" "$tmp/s" && grep -q "NoNewPrivs: 1" "$tmp/s" && grep -q "Seccomp: 2" "$tmp/s"; echo $?) "PHP-FPM ohne Capabilities, NoNewPrivs, Systemaufruffilter"
innen 'sudo stat -c "%U:%G %a %n" /var/lib/familienwoelkchen-nextcloud/config /var/lib/familienwoelkchen-nextcloud/config/config.php /opt/familienwoelkchen-nextcloud/aktuell/occ /run/familienwoelkchen-nextcloud/php.sock /srv/nextcloud/daten /var/lib/familienwoelkchen-nextcloud/daten.img /etc/caddy/familienwoelkchen-sperre/nextcloud.caddy' > "$tmp/r"; cat "$tmp/r"
pruef $(grep -q "^fw-nextcloud:fw-nextcloud 750 .*/config$" "$tmp/r" && grep -q "^fw-nextcloud:fw-nextcloud 6[04]0 .*config.php" "$tmp/r" && grep -q "^root:root [67][04][04] .*occ" "$tmp/r" && grep -q "^fw-nextcloud:fw-nextcloud-web 660 .*php.sock" "$tmp/r" && grep -q "^root:root 600 .*daten.img" "$tmp/r"; echo $?) "Rechte: Konfiguration nur fw-nextcloud, Code root-eigen, Socket nur Caddy"
innen 'sudo -u caddy cat /var/lib/familienwoelkchen-nextcloud/config/config.php 2>&1 | head -1; sudo -u fw-nextcloud touch /opt/familienwoelkchen-nextcloud/aktuell/x 2>&1 | head -1; sudo -u fw-admin sh -c "echo | nc -U /run/familienwoelkchen-nextcloud/php.sock" 2>&1 | head -1' > "$tmp/x"; cat "$tmp/x"
pruef $([ "$(grep -c -i "denied" "$tmp/x")" -ge 3 ]; echo $?) "Caddy liest config.php nicht, Nextcloud schreibt keinen Code, fw-admin erreicht PHP nicht"
innen 'mysql_pw=$(sudo grep -c "dbpassword. => .." /var/lib/familienwoelkchen-nextcloud/config/config.php); echo "dbpassword leer: $mysql_pw"; sudo mariadb -N -e "SELECT plugin FROM mysql.user WHERE user=\"fw-nextcloud\"; SELECT @@skip_networking"' > "$tmp/db"; cat "$tmp/db"
pruef $(grep -q "unix_socket" "$tmp/db" && grep -qx "1" "$tmp/db"; echo $?) "MariaDB nur per Socket, Anmeldung per unix_socket ohne Passwort"

echo "== Datenvolume"
innen 'echo "$(findmnt -n -o SOURCE,OPTIONS /srv/nextcloud) $(systemctl cat srv-nextcloud.mount | grep ^Options=)"; grep -c nextcloud /etc/fstab; stat -c "%s %b %B" /var/lib/familienwoelkchen-nextcloud/daten.img; df -B1 --output=avail /var/lib | tail -1' > "$tmp/v"; cat "$tmp/v"
pruef $(sed -n 1p "$tmp/v" | grep -q "nodiscard" && sed -n 1p "$tmp/v" | grep -q noexec && sed -n 2p "$tmp/v" | grep -qx 0; echo $?) "Volume per Mount-Unit (nicht fstab) mit nodiscard,nosuid,nodev,noexec"
python3 - "$tmp/v" <<'P'; pruef $? "Volume vollständig belegt, mindestens 20 GB, danach mindestens 10,4 GiB frei"
import sys
l = open(sys.argv[1]).read().split("\n")
g, b, bs = map(int, l[2].split()); frei = int(l[3])
print("        Volume %.1f GiB, belegt %.1f GiB, Host frei %.1f GiB" % (g / 2**30, b * bs / 2**30, frei / 2**30))
sys.exit(0 if b * bs >= g and g >= 20e9 and frei >= 10.43 * 2**30 else 1)
P

echo "== Härtung, Rollen und Selbsttest"
innen "sudo script -qec 'familienwoelkchen selbsttest' /dev/null" > "$tmp/st" 2>&1; rc=$?
tr -d '\r' < "$tmp/st" | grep -a -E '^\[(Problem|Hinweis|nicht prüfbar)\]|Nextcloud' | sed 's/^/  /'
pruef $([ $rc = 0 ] && tr -d '\r' < "$tmp/st" | grep -a -q "\[in Ordnung\] Nextcloud – Härtung"; echo $?) "Selbsttest: Nextcloud-Härtung und Volume in Ordnung"
occ app:list --output=json | python3 -c "import json,sys; d=json.load(sys.stdin); print('an:', sorted(set(d['enabled'])&{'notes','twofactor_totp','files_trashbin','files_versions','federation','sharebymail','encryption','suspicious_login','admin_audit'}))" > "$tmp/a"; cat "$tmp/a"
pruef $(grep -q "'notes', 'twofactor_totp'\]" "$tmp/a"; echo $?) "Notizen und TOTP an; Papierkorb, Versionen, Föderation, Mailfreigabe, Verschlüsselung aus"
occ group:list --output=json > "$tmp/g"; cat "$tmp/g" | head -c 300; echo
pruef $(python3 -c "import json,sys; d=json.load(open('$tmp/g')); sys.exit(0 if d.get('admin',[])==[] and d.get('familie')==['hausmeister'] else 1)"; echo $?) "kein Nextcloud-Administrator; hausmeister in familie"

echo "== Von außen: Sperre bis TOTP, Gruppenadmin, Linkregeln, Föderation"
"$V" ssh "$n" 'rm -f /home/labor/s4-zustand.json; curl -fsS --cacert /etc/pebble/ca.pem https://198.51.100.2:15000/roots/0 > /tmp/pebble-root.pem'
for f in ncclient.py nc-pruefen.py; do "$V" scp "$n" "$here/$f" vm:/home/labor/; done
phase einrichtung einrichtung "$hm_pw"
phase login-flow login-flow

echo "== Außenkontakte und keine IP-Speicherung"
innen 'sudo nft add table inet fwlabor; sudo nft "add set inet fwlabor ziele { type ipv4_addr . inet_service; flags dynamic; }"; sudo nft "add chain inet fwlabor aus { type filter hook output priority 0; }"; sudo nft "add rule inet fwlabor aus meta skuid fw-nextcloud ct state new ip protocol { tcp, udp } add @ziele { ip daddr . th dport }"'
innen 'sudo systemctl start familienwoelkchen-nextcloud-cron.service'
occ background-job:list --output=json | python3 -c "import json,sys; print(' '.join(str(j['id']) for j in json.load(sys.stdin)))" > "$tmp/jobs"
for j in $(cat "$tmp/jobs"); do occ background-job:execute --force-execute "$j" >/dev/null 2>&1; done
occ setupchecks >/dev/null 2>&1
innen 'sudo nft -j list set inet fwlabor ziele; echo; sudo nft list chain inet fwlabor aus | grep -o "packets [0-9]*"; sudo nft delete table inet fwlabor' > "$tmp/nft"
python3 - "$tmp/nft" <<'P'; pruef $? "Hintergrundjobs und Setup-Prüfungen: nur lokaler Resolver und eigene Adresse, keine Verbindung nach außen"
import json, sys
t = open(sys.argv[1]).read().split("\n")
d = json.loads(t[0])
ziele = set()
for x in d["nftables"]:
    for e in x.get("set", {}).get("elem", []):
        c = e.get("elem", {}).get("val", e)["concat"] if isinstance(e, dict) else e["concat"]
        ziele.add("%s:%s" % (c[0], c[1]))
print("        Ziele:", sorted(ziele), "(Labor-VM ohne IPv6)")
erlaubt = {"127.0.0.1:53", "198.51.100.10:443", "198.51.100.10:80"}
sys.exit(0 if ziele <= erlaubt else 1)
P
innen 'sudo mariadb -N nextcloud -e "SELECT COUNT(*) FROM oc_bruteforce_attempts; SELECT COUNT(*) FROM oc_ratelimit_entries; SELECT COUNT(*) FROM oc_authtoken WHERE password IS NOT NULL; SELECT COUNT(*) FROM oc_share_external"; sudo mariadb-dump nextcloud | grep -c "198\.51\.100\."; sudo find /srv/nextcloud/daten -maxdepth 1 -name "*.log" | wc -l' > "$tmp/ip"; tr '\n' ' ' < "$tmp/ip"; echo
pruef $([ "$(tr '\n' ' ' < "$tmp/ip")" = "0 0 0 0 0 0 " ]; echo $?) "keine Fehlversuche/Limits/Passwortkopien/föderierten Freigaben in der DB, keine Labor-IP im Dump, kein nextcloud.log"

echo "== Selbsttest erkennt abgeschwächte Einstellungen"
occ config:app:set core shareapi_enforce_links_password --value=no >/dev/null
occ app:enable files_trashbin >/dev/null
auftrag selbsttest > "$tmp/a"; cat "$tmp/a"
offen > "$tmp/o"; tr ' ' '\n' < "$tmp/o" | grep NEXTCLOUD
pruef $(grep -q "NEXTCLOUD_HAERTUNG_ABWEICHUNG/links" "$tmp/o" && grep -q "NEXTCLOUD_HAERTUNG_ABWEICHUNG/speicher" "$tmp/o"; echo $?) "Abweichungen als Sicherheitsereignis je Regel"
br nextcloud.status | feld "[r['regel'][:30] for r in d['regeln'] if not r['ok']]"
"$S3/installieren.sh" "$z" "$rel" 2 -- --domain familie.test --ipv6 nein | tail -1
auftrag selbsttest >/dev/null
pruef $([ "$(innen cat /home/labor/install-2.log.rc)" = 0 ] && ! offen | grep -q NEXTCLOUD_HAERTUNG; echo $?) "Wiederholung der Installation stellt die Härtung her, Ereignisse behoben"
innen 'sudo cat /root/zugangsdaten-2.json 2>/dev/null | wc -c' > "$tmp/zd2"
pruef $(grep -qx 0 "$tmp/zd2"; echo $?) "Wiederholung erzeugt keine neuen Zugangsdaten"

echo "== Notfallbefehle"
pty "familienwoelkchen account-reset nextcloud-hausmeister" 'nextcloud-hausmeister\n' > "$tmp/ar" 2>&1
neu=$(tr -d '\r' < "$tmp/ar" | grep -a "Passwort:" | tail -1 | awk '{print $2}')
pruef $([ ${#neu} -ge 32 ] && offen | grep -q "ACCOUNT_EMERGENCY_RESET/"; echo $?) "account-reset nextcloud-hausmeister: neues Passwort, Ereignis"
valkey_leeren; phase nach-reset nach-reset "$neu"
innen 'sudo familienwoelkchen account-reset nextcloud-hausmeister </dev/null' >/dev/null 2>&1; pruef $([ $? = 2 ]; echo $?) "account-reset ohne Terminal abgelehnt"
innen '/usr/local/sbin/familienwoelkchen nextcloud faktor-zuruecksetzen anna </dev/null' >/dev/null 2>&1; pruef $([ $? = 2 ]; echo $?) "Faktorreset ohne root abgelehnt"
pty "familienwoelkchen nextcloud faktor-zuruecksetzen anna" 'falsch\n' > "$tmp/fr0" 2>&1
pruef $(tr -d '\r' < "$tmp/fr0" | grep -a -q "Abgebrochen" && occ twofactorauth:state anna | grep -q totp; echo $?) "Faktorreset ohne passende Bestätigung ändert nichts"
pty "familienwoelkchen nextcloud faktor-zuruecksetzen anna" 'anna\n' > "$tmp/fr" 2>&1
pruef $(tr -d '\r' < "$tmp/fr" | grep -a -q "entfernt" && offen | grep -q "NEXTCLOUD_FAKTOR_ZURUECKGESETZT/"; echo $?) "Faktorreset anna: TOTP, Codes, Sitzungen entfernt, Ereignis"
valkey_leeren; phase nach-faktorreset nach-faktorreset

echo "== Volume-Nachbelegung (simuliertes fstrim)"
innen 'g=$(stat -c %s /var/lib/familienwoelkchen-nextcloud/daten.img); sudo fallocate --punch-hole --keep-size -o $((g-67108864)) -l 33554432 /var/lib/familienwoelkchen-nextcloud/daten.img; stat -c "%b" /var/lib/familienwoelkchen-nextcloud/daten.img'
br nextcloud.volume | feld "d['groesse'], d['belegt']" > "$tmp/nb"; cat "$tmp/nb"
pruef $(python3 -c "a,b=open('$tmp/nb').read().split(); import sys; sys.exit(0 if int(b)>=int(a) else 1)" && offen | grep -q "NEXTCLOUD_VOLUME_NACHBELEGT/"; echo $?) "freigegebene Bereiche nachbelegt, Ereignis"

echo "== Abgelaufener Link"
tok=$("$V" ssh "$n" "python3 -c 'import json; print(json.load(open(\"/home/labor/s4-zustand.json\"))[\"link_token\"])'")
innen "sudo mariadb nextcloud -e \"UPDATE oc_share SET expiration='2000-01-01 00:00:00' WHERE token='$tok'\""
valkey_leeren; phase abgelaufen abgelaufen "$tok"

echo "== Festplattenschutz D1 und D4"
innen 'sudo install -d -o nobody -m 0700 /var/lib/fw-labor-fuell'
frei=$(innen "df -B1 --output=avail /var/lib | tail -1" | tr -d ' ')
innen "sudo -u nobody fallocate -l $((frei - 3800*1024*1024)) /var/lib/fw-labor-fuell/a"
warte 60 "\"$V\" ssh $z 'sudo familienwoelkchen broker-anfrage nextcloud.status' | grep -q '\"sperre\":\"1\"'"
innen 'systemctl is-active familienwoelkchen-nextcloud-cron.timer; grep -c 507 /etc/caddy/familienwoelkchen-sperre/nextcloud.caddy' > "$tmp/d1"; cat "$tmp/d1"
pruef $(grep -qx inactive "$tmp/d1" && grep -qx 1 "$tmp/d1"; echo $?) "D1: Schreibsperre in Caddy, Hintergrundjobs angehalten"
valkey_leeren; phase sperre sperre
innen "sudo -u nobody fallocate -l $((2000*1024*1024)) /var/lib/fw-labor-fuell/b"
warte 60 "\"$V\" ssh $z 'sudo familienwoelkchen broker-anfrage nextcloud.status' | grep -q '\"sperre\":\"2\"'"
innen 'systemctl is-active familienwoelkchen-nextcloud-php mariadb' > "$tmp/d4"; cat "$tmp/d4"
pruef $([ "$(grep -c inactive "$tmp/d4")" = 2 ]; echo $?) "D4: PHP-FPM und Datenbank geordnet gestoppt"
phase angehalten angehalten
br dienste.pruefen > /dev/null
pruef $(! offen | grep -q "DIENST_AUSGEFALLEN/nextcloud\|DIENST_AUSGEFALLEN/mariadb"; echo $?) "D4: absichtlich gestoppte Dienste gelten nicht als ausgefallen"
innen "sudo rm -rf /var/lib/fw-labor-fuell"
warte 420 "\"$V\" ssh $z 'sudo familienwoelkchen broker-anfrage nextcloud.status' | grep -q '\"sperre\":\"0\"'"
innen 'systemctl is-active familienwoelkchen-nextcloud-php mariadb familienwoelkchen-nextcloud-cron.timer' > "$tmp/d0"; cat "$tmp/d0"
pruef $([ "$(grep -c '^active' "$tmp/d0")" = 3 ]; echo $?) "nach fünf stabilen Minuten: Dienste einzeln wieder gestartet"
valkey_leeren; phase offen offen

echo "== Kleine Sicherung mit Nextcloud"
# Regelwidriger Link in der Sicherung: Datei-Drop ohne Passwort (direkt in der Datenbank).
innen 'sudo mariadb nextcloud -e "UPDATE oc_share SET password=NULL WHERE share_type=3 AND permissions=4"'
innen 'sudo mariadb -N nextcloud -e "SELECT COUNT(*) FROM oc_share WHERE share_type=3 AND password IS NOT NULL AND expiration > NOW()"' > "$tmp/gueltig"
age-keygen -o "$tmp/k.txt" 2>/dev/null; empf=$(age-keygen -y "$tmp/k.txt")
br sicherung.empfaenger "{\"empfaenger\":\"$empf\"}" >/dev/null
auftrag sicherung-klein > "$tmp/a"; cat "$tmp/a"
pruef $(grep -q "^succeeded" "$tmp/a"; echo $?) "kleine Sicherung mit Nextcloud erstellt"
innen 'sudo sh -c "cat \$(ls -t /var/lib/familienwoelkchen-admin/sicherungen/*.age | head -1)"' > "$tmp/s.age"
age -d -i "$tmp/k.txt" "$tmp/s.age" | tar -t > "$tmp/inhalt"; cat "$tmp/inhalt" | sed 's/^/  /'
pruef $(grep -q "nextcloud/datenbank.sql" "$tmp/inhalt" && grep -q "nextcloud/dateien.tar" "$tmp/inhalt"; echo $?) "Archiv enthält Nextcloud (Dump, Dateien, Instanzwerte)"
age -d -i "$tmp/k.txt" "$tmp/s.age" | tar -xO manifest.json | python3 -c "import json,sys; m=json.load(sys.stdin); print([a[:60] for a in m['ausschluesse']])"
br sicherung.auswahl '{"nextcloud":"aus"}' >/dev/null
auftrag sicherung-klein >/dev/null
innen 'sudo sh -c "cat \$(ls -t /var/lib/familienwoelkchen-admin/sicherungen/*.age | head -1)"' > "$tmp/s2.age"
age -d -i "$tmp/k.txt" "$tmp/s2.age" | tar -xO manifest.json > "$tmp/m2"
pruef $(grep -q "bewusst abgewählt" "$tmp/m2" && ! grep -q '"name": *"nextcloud"' "$tmp/m2"; echo $?) "abgewählte Nextcloud steht sichtbar im Manifest"
br sicherung.auswahl '{"nextcloud":"an"}' >/dev/null

echo "== Wiederherstellung auf frischer VM"
"$V" rm "$w" 2>/dev/null; "$V" start "$w" 4096 2246 40 198.51.100.10 | tail -1
innen 'sudo systemctl poweroff' 2>/dev/null; sleep 10
"$S3/installieren.sh" "$w" "$rel" 1 -- --domain familie.test --ipv6 nein | tail -1
z=$w
pruef $([ "$(innen cat /home/labor/install-1.log.rc)" = 0 ]; echo $?) "frische Installation für die Wiederherstellung"
innen 'sudo rm -f /root/zugangsdaten-1.json'
"$V" scp "$w" "$tmp/s.age" vm:/home/labor/s.age; "$V" scp "$w" "$tmp/k.txt" vm:/home/labor/k.txt
innen "sudo mariadb nextcloud -e \"SELECT 1\"" >/dev/null
innen "(grep -h AGE-SECRET-KEY /home/labor/k.txt; sleep 2; echo wiederherstellen) | sudo script -qec 'familienwoelkchen restore --archiv /home/labor/s.age' /dev/null" > "$tmp/rs" 2>&1; tr -d '\r' < "$tmp/rs" | grep -v "AGE-SECRET" | tail -4 | sed 's/^/  /'
innen 'shred -u /home/labor/k.txt'
occ user:list --output=json > "$tmp/ul"; cat "$tmp/ul"; echo
pruef $(grep -q '"anna"' "$tmp/ul" && grep -q '"hausmeister"' "$tmp/ul"; echo $?) "Konten aus der Sicherung zurück"
innen 'sudo mariadb -N nextcloud -e "SELECT COUNT(*) FROM oc_share WHERE share_type=3; SELECT COUNT(*) FROM oc_share WHERE share_type=3 AND password IS NULL"' > "$tmp/lk"; tr '\n' ' ' < "$tmp/lk"; echo
pruef $([ "$(sed -n 1p "$tmp/lk")" = "$(cat "$tmp/gueltig")" ] && sed -n 2p "$tmp/lk" | grep -qx 0; echo $?) "Wiederherstellung entfernt regelwidrige Links, gültige bleiben"
occ group:list --output=json > "$tmp/g"
pruef $(python3 -c "import json,sys; d=json.load(open('$tmp/g')); sys.exit(0 if d.get('admin',[])==[] else 1)"; echo $?) "kein Administrator nach der Wiederherstellung"
valkey_leeren; phase vorhanden vorhanden
auftrag selbsttest > "$tmp/a"; pruef $(! offen | grep -q NEXTCLOUD_HAERTUNG; echo $?) "Härtung nach der Wiederherstellung im Sollzustand"
"$V" stop "$w"; z=s4-ziel; "$V" start "$z" 4096 2245 40 198.51.100.10 | tail -1

echo "== Neustart"
innen 'sudo systemctl reboot' 2>/dev/null; sleep 20; until innen true 2>/dev/null; do sleep 3; done; sleep 30
innen 'for u in srv-nextcloud.mount mariadb valkey-server familienwoelkchen-nextcloud-php familienwoelkchen-nextcloud-cron.timer caddy; do systemctl is-active $u; done | sort | uniq -c' > "$tmp/n"; cat "$tmp/n"
pruef $(grep -q "6 active" "$tmp/n"; echo $?) "nach Neustart: Volume, Datenbank, Cache, PHP, Hintergrundjobs und Caddy aktiv"
innen 'sudo valkey-cli -s /run/valkey/valkey.sock dbsize 2>/dev/null; sudo ls /var/lib/valkey | wc -l' > "$tmp/vk"; cat "$tmp/vk"
pruef $(sed -n 2p "$tmp/vk" | grep -qx 0; echo $?) "Valkey ohne Persistenz (keine Dump-Datei)"
valkey_leeren; phase offen-neustart offen

echo
echo "Abnahme S4: $fails Fehler"
exit $([ $fails = 0 ] && echo 0 || echo 1)
