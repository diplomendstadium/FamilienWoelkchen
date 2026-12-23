#!/bin/sh
# v2.3-Abnahme auf lokalen Labor-VMs mit Testbuilds (kein Produktcode, nichts
# wird veröffentlicht). Voraussetzung und Aufbau: docs/v2.3/labor/README.md.
# Aufruf: abnahme.sh FREIGABE_V2.2 FREIGABE_V2.3 FREIGABE_V2.4
#   amd64 (KVM): v2.2 mit XMPP; OMEMO-Geräte in beiden Fassungen anlegen;
#   Update auf v2.3; Gerätemodul geladen; alte Geräte entfernt, verbundene und
#   verschlüsselt sendende bleiben, Wiedereintrag; inaktive Konten: Vorwarnung,
#   Löschung nach der Frist, nie verbunden, Schalter „behalten“, gesperrte
#   Namen, neue Aktivität setzt zurück; Update v2.3 → v2.4.
# Fristen werden nicht abgewartet: Zeitstempel in Prosodys Datenbank und im
# Register werden zurückgesetzt, dann läuft der Auftrag xmpp-pruefen direkt
# (PROZESS.md 22.4).
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$here/../../..
V=$root/docs/s1/labor/vm.sh
S3=$root/docs/s3/labor
L6=$root/docs/s6/labor
L17=$root/docs/v1.7/labor
L20=$root/docs/v2.0/labor
L=${FW_LABOR:-$HOME/.cache/fw-labor}
rel22=$1; rel23=$2; rel24=$3
n=s1-netz
z=v23-ziel
H=xmpp.familie.test
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
fails=0; anzahl=0
pruef() { anzahl=$((anzahl+1)); if [ "$1" = 0 ]; then echo "OK      $2"; else echo "FEHLER  $2"; fails=$((fails+1)); fi; }
innen() { "$V" ssh "$z" "$@"; }
aussen() { "$V" ssh "$n" "$@"; }
br() { innen "sudo familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"$1\",\"args\":${2:-{\}}}'"; }
feld() { python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print($1)"; }
version() { innen 'sudo familienwoelkchen status' | sed -n 's/^Installierte Freigabe: \(v[0-9.]*\).*/\1/p'; }
bis() { ende=$(($(date +%s) + $1)); while :; do eval "$2" >/dev/null 2>&1 && return 0; [ "$(date +%s)" -lt $ende ] || return 1; sleep 5; done; }
auftrag() {
	id=$(br job.starten "{\"art\":\"$1\"}" | feld "d['id']")
	bis 1800 "br job.status '{\"id\":$id}' | python3 -c \"import json,sys; sys.exit(0 if json.load(sys.stdin)['daten']['zustand'] in ('succeeded','failed','cancelled','rolled_back') else 1)\""
	br job.status "{\"id\":$id}" | feld "d['zustand'], d.get('fehlercode') or '-'"
}
update_lauf() {
	timeout 7200 "$V" ssh "$z" "sudo script -qec 'familienwoelkchen update' /dev/null" > "$tmp/u" 2>&1; rc=$?
	grep -aE 'abgeschlossen|FamilienWölkchen:|einmal neu' "$tmp/u" | sed 's/^/  /'
	if [ $rc != 0 ]; then
		echo "  Update endete mit $rc; letzte Zeilen:"
		sed 's/\x1b\[[0-9;]*[A-Za-z]//g' "$tmp/u" | tr '\r' '\n' | grep -av '░\|█\|^\s*$' | tail -15 | sed 's/^/    /'
		# Diagnose: Laufzeit seit dem Start, letzte Aufträge und Ereignisse.
		innen "cut -d. -f1 /proc/uptime; sudo python3 -I -c \"import sqlite3; c=sqlite3.connect('/var/lib/familienwoelkchen-betrieb/betrieb.db'); [print(r) for r in c.execute('select id,kind,state,safe_error_code,created_at,started_at,finished_at from job order by id desc limit 6')]; [print(r) for r in c.execute('select code,param,last_seen from event order by last_seen desc limit 8')]\"" 2>&1 | sed 's/^/    /'
	fi
	sleep 90
	bis 1800 'innen true && ! innen "pgrep -f \"[f]amilienwoelkchen jobs-ausfuehren\"" | grep -q . && innen "systemctl is-system-running --wait" | grep -q running'
	return $rc
}
betrieb_pruefen() {
	innen 'sudo familienwoelkchen selbsttest' > "$tmp/st" 2>&1
	grep -a -E '^\[(Problem|Warnung)\]' "$tmp/st" | sed 's/^/  /' | head -12
	pruef $(! grep -a '^\[Problem\]' "$tmp/st" | grep -v -q 'Mail-DNS'; echo $?) "$1: Selbsttest ohne Problem (außer Mail-DNS der Laborzone)"
	innen 'sudo familienwoelkchen integritaet' > "$tmp/i" 2>&1; rc=$?; grep -v '^{' "$tmp/i" | sed 's/^/  /' | head -8
	pruef $([ $rc = 0 ] && grep -q 'Keine Auffälligkeiten' "$tmp/i"; echo $?) "$1: Integritätsprüfung ohne Befund"
	innen "sudo dmesg | grep -a 'apparmor=\"DENIED\"' | grep -a 'profile=\"familienwoelkchen-'" > "$tmp/vv"
	sed 's/^/  /' "$tmp/vv" | head -8
	pruef $([ ! -s "$tmp/vv" ]; echo $?) "$1: AppArmor hat nichts verweigert"
}
freigaben() {
	aussen 'rm -rf /home/labor/freigaben && mkdir -p /home/labor/freigaben'
	aussen "mkdir -p /home/labor/freigaben/$1"
	for f in "$2"/*; do case $(basename "$f") in allowed_signers.*) continue ;; esac; "$V" scp "$n" "$f" "vm:/home/labor/freigaben/$1/"; done
	aussen "printf '{\"tags\":[\"$1\"]}' > /home/labor/freigaben/freigaben.json"
	aussen "sudo systemctl stop fw-freigaben 2>/dev/null; sudo systemctl reset-failed fw-freigaben 2>/dev/null; sudo systemd-run --unit=fw-freigaben --collect -p User=labor python3 -m http.server 8080 --bind 198.51.100.2 --directory /home/labor/freigaben >/dev/null"
	innen "sudo python3 -I /home/labor/profil-setzen.py freigabe_quelle '\"http://198.51.100.2:8080/\"'"
	bis 1800 '! innen "pgrep -f \"[f]amilienwoelkchen jobs-ausfuehren\"" | grep -q .'
	sleep 3
}
pw_aus() { python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print(d['zugang']['passwort'])"; }
fehler_aus() { python3 -c "import json,sys; print(json.load(sys.stdin)['daten'].get('fehler',''))"; }
ok_json() { python3 -c "import json,sys; sys.exit(0 if json.load(sys.stdin).get('ok') else 1)" 2>/dev/null; }
# OMEMO-Gegenstelle (docs/v2.3/labor/omemo-labor.py) und XMPP-Gegenstelle.
om() { aussen "timeout 90 python3 -I /home/labor/omemo-labor.py $*" 2>/dev/null | tail -1; }
xc() { aussen "timeout 90 python3 -I /home/labor/xmpp-labor.py $*" 2>/dev/null | tail -1; }
# Bleibt im Hintergrund verbunden: KONTO RESSOURCE SEKUNDEN
verbunden() { aussen "nohup timeout $(($3 + 30)) python3 -I /home/labor/omemo-labor.py verbunden $1@$H '$(pw $1)' $2 $3 >/dev/null 2>&1 &"; sleep 8; }
ids() { python3 -c "import json,sys; d=json.load(sys.stdin); print(','.join(sorted(d.get('ids',[]))) + '/' + ','.join(sorted(d.get('buendel',[]))))"; }
liste() { om liste "bert@$H" "'$(pw bert)'" "$1" "anna@$H" | ids; }
# SQL in Prosodys Datenbank und im Register (root in der Ziel-VM).
pdb() { innen "sudo python3 -I -c \"import sqlite3,sys; c=sqlite3.connect('/srv/xmpp/daten/prosody.sqlite', timeout=30); r=c.execute(sys.argv[1]).fetchall(); c.commit(); print('\n'.join('|'.join(str(x) for x in z) for z in r))\" \"$1\""; }
rdb() { innen "sudo python3 -I -c \"import sqlite3,sys; c=sqlite3.connect('/var/lib/familienwoelkchen-xmpp/register.db', timeout=30); r=c.execute(sys.argv[1]).fetchall(); c.commit(); print('\n'.join('|'.join(str(x) for x in z) for z in r))\" \"$1\""; }
# Letzte Aktivität (Prosody) und Anlage (Register) zurücksetzen: Die Frist
# zählt ab dem späteren der beiden.
aktiv_setzen() {
	pdb "UPDATE prosody SET value='$2' WHERE host='$H' AND user='$1' AND store='account_activity' AND key='timestamp'"
	rdb "UPDATE konto SET erstellt = $2 WHERE name = '$1'"
}
# Wartet, bis keines der Konten mehr verbunden ist (jede Abmeldung zählt als
# Aktivität und darf nicht nach dem Zurücksetzen kommen).
ohne_sitzung() {
	for k in "$@"; do
		bis 120 "! innen \"echo 'c2s:show()' | sudo prosodyctl --config /etc/familienwoelkchen/xmpp/prosody/prosody.cfg.lua shell\" 2>/dev/null | grep -q '$k@$H/'"
	done
}
geraete_altern() { pdb "UPDATE prosody SET value=json_set(value,'\$.t',json_extract(value,'\$.t')-$1) WHERE host='$H' AND store='fw_geraete'"; }
ereignis() { br ereignisse.liste | python3 -c "import json,sys; print(' '.join(sorted(r.get('param','') for r in json.load(sys.stdin)['daten'] if r['code']=='$1' and r['letztes']>=$2)))"; }
loescht() { br xmpp.status | python3 -c "import json,sys; k={x['name']:x for x in json.load(sys.stdin)['daten']['ansicht']['konten']}; print(k['$1'].get('loescht_am',0) if '$1' in k else 'fehlt')"; }
# Passwörter der Laborkonten (vom Server gewürfelt) nur im Wegwerfverzeichnis.
konto() { br xmpp.konto.anlegen "{\"name\":\"$1\"}" | pw_aus > "$tmp/pw.$1"; [ -s "$tmp/pw.$1" ]; }
pw() { cat "$tmp/pw.$1"; }

prof=$L/v23/testlabor.json
mkdir -p "$L/v23"
"$L17/labor-profil-v17.sh" "$n" "$prof" >/dev/null
python3 -c "import json; print(json.load(open('$prof'))['zertifikat_ca_pem'])" > "$tmp/pebble.pem"
"$V" scp "$n" "$tmp/pebble.pem" vm:/home/labor/pebble.pem
for f in "$L20/zone-v20.sh" "$L20/xmpp-labor.py" "$here/omemo-labor.py"; do "$V" scp "$n" "$f" "vm:/home/labor/$(basename "$f")"; done
aussen 'dpkg -s python3-slixmpp >/dev/null 2>&1 || sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -q python3-slixmpp >/dev/null 2>&1'
aussen 'sudo sh /home/labor/zone-v20.sh xmpp' > /dev/null

echo "== Installation v2.2 (amd64) mit XMPP"
"$V" rm "$z" 2>/dev/null
"$V" start "$z" 4096 2283 20 198.51.100.10 | tail -1
FW_LABOR_PROFIL=$prof "$S3/installieren.sh" "$z" "$rel22" 1 -- --domain familie.test --ipv6 nein --komponenten xmpp | tail -1
"$V" scp "$z" "$S3/profil-setzen.py" vm:/home/labor/profil-setzen.py
rc=$(innen "cat /home/labor/install-1.log.rc")
pruef $([ "$rc" = 0 ] && [ "$(version)" = v2.2 ]; echo $?) "Installation v2.2 mit XMPP: Exitcode 0"
[ "$rc" = 0 ] || { innen 'grep -a -v "^{" /home/labor/install-1.log | tail -20'; echo "Abnahme v2.3: abgebrochen (Installation)"; exit 1; }
r=$(auftrag xmpp-pruefen); echo "  xmpp-pruefen: $r"
bis 600 "br xmpp.status | python3 -c \"import json,sys; sys.exit(0 if json.load(sys.stdin)['daten']['pruefung'].get('aktiv') else 1)\""

echo "== v2.2: Konten und OMEMO-Geräte"
ok=0
for k in anna bert cleo dina; do konto $k || ok=1; done
xc anmelden "bert@$H" "'$(pw bert)'" | ok_json || ok=1
pruef $ok "vier Konten im Adminbereich angelegt, Anmeldung gelingt"
om geraet "anna@$H" "'$(pw anna)'" handy a 1111 >/dev/null
om geraet "anna@$H" "'$(pw anna)'" laptop a 2222 >/dev/null
om geraet "anna@$H" "'$(pw anna)'" handy 2 3333 >/dev/null
om geraet "anna@$H" "'$(pw anna)'" tablet 2 4444 >/dev/null
la=$(liste a); l2=$(liste 2); echo "  Gerätelisten von anna (Liste/Bündel): alt $la, OMEMO 2 $l2"
pruef $([ "$la" = "1111,2222/1111,2222" ] && [ "$l2" = "3333,4444/3333,4444" ]; echo $?) "v2.2: Geräte und Bündel beider Fassungen veröffentlicht, für Kontakte lesbar"

echo "== Update v2.2 → v2.3"
freigaben v2.3 "$rel23"
update_lauf; rc=$?
pruef $([ $rc = 0 ] && [ "$(version)" = v2.3 ]; echo $?) "Update v2.2 → v2.3"
k=$(innen 'sudo cat /etc/familienwoelkchen/xmpp/prosody/prosody.cfg.lua')
m=$(innen 'sudo test -f /etc/familienwoelkchen/xmpp/prosody/module/mod_fw_geraete.lua && echo ja')
echo "$k" | grep -E 'fw_geraete|Eigene Module' | sed 's/^/  /'
pruef $(echo "$k" | grep -q '"fw_geraete"' && echo "$k" | grep -q 'fw_geraete_tage = 28' && [ "$m" = ja ]; echo $?) "Gerätemodul installiert und in der Konfiguration geladen"
betrieb_pruefen "nach dem Update"

echo "== Alte OMEMO-Geräte"
t0=$(innen 'date +%s')
r=$(auftrag xmpp-pruefen); echo "  xmpp-pruefen: $r"
g=$(pdb "SELECT count(*) FROM prosody WHERE host='$H' AND user='anna' AND store='fw_geraete'")
pruef $(echo "$r" | grep -q succeeded && [ "$g" = 4 ]; echo $?) "erstes Aufräumen: alle 4 gelisteten Geräte zählen ab heute (gefunden: $g), nichts entfernt"
la=$(liste a); l2=$(liste 2)
pruef $([ "$la" = "1111,2222/1111,2222" ] && [ "$l2" = "3333,4444/3333,4444" ]; echo $?) "Gerätelisten unverändert (alt $la, OMEMO 2 $l2)"
# Handy verbunden, alle Einträge 30 Tage alt: Laptop und Tablet fallen weg.
# Das Handy veröffentlicht seine Bündel neu, damit das Modul seine Geräte der
# Ressource zuordnet (in v2.2 gab es das Modul noch nicht).
om geraet "anna@$H" "'$(pw anna)'" handy a 1111 >/dev/null
om geraet "anna@$H" "'$(pw anna)'" handy 2 3333 >/dev/null
verbunden anna handy 120; hv=$(date +%s)
geraete_altern 30
r=$(auftrag xmpp-pruefen); echo "  xmpp-pruefen: $r"
la=$(liste a); l2=$(liste 2); echo "  nach 30 Tagen (Handy verbunden): alt $la, OMEMO 2 $l2"
pruef $([ "$la" = "1111/1111" ] && [ "$l2" = "3333/3333" ]; echo $?) "Geräte ohne Aktivität seit 28 Tagen samt Bündel entfernt (beide Fassungen), Geräte des verbundenen Handys bleiben"
om geraet "anna@$H" "'$(pw anna)'" laptop a 2222 >/dev/null
la=$(liste a)
pruef $([ "$la" = "1111,2222/1111,2222" ]; echo $?) "entferntes Gerät trägt sich wieder ein (alt $la)"
sleep $(( hv + 140 - $(date +%s) > 0 ? hv + 140 - $(date +%s) : 0 ))
# Verschlüsselte Nachricht mit der ID 1111 von einer anderen Ressource: nur
# dieses Gerät ist aktiv; 2222 und 3333 sind alt und nicht verbunden.
geraete_altern 30
om senden "anna@$H" "'$(pw anna)'" zweit a 1111 "bert@$H" >/dev/null
r=$(auftrag xmpp-pruefen); echo "  xmpp-pruefen: $r"
la=$(liste a); l2=$(liste 2); echo "  nach verschlüsselter Nachricht von 1111: alt $la, OMEMO 2 $l2"
pruef $([ "$la" = "1111/1111" ] && [ "$l2" = "/" ]; echo $?) "verschlüsselt sendendes Gerät bleibt, alte nicht verbundene Geräte fallen weg"
innen 'sudo familienwoelkchen diagnose xmpp' > "$tmp/pj" 2>&1
grep -ai 'omemo\|fw_geraete\|traceback\|error' "$tmp/pj" | sed 's/^/  /' | tail -5
pruef $(! grep -aqi 'omemo\|fw_geraete\|traceback' "$tmp/pj"; echo $?) "Prosody ohne Warnungen oder Fehler des Gerätemoduls (diagnose xmpp)"

echo "== Inaktive Konten"
jetzt=$(innen 'date +%s')
monat=2629746
# bert und dina: 6 Monate minus 10 Tage ohne Aktivität (Vorwarnung fällig);
# cleo ebenso, aber „nicht automatisch löschen“; anna aktiv.
xc anmelden "anna@$H" "'$(pw anna)'" >/dev/null
xc anmelden "cleo@$H" "'$(pw cleo)'" >/dev/null
xc anmelden "dina@$H" "'$(pw dina)'" >/dev/null
alt=$((jetzt - 6 * monat + 10 * 86400))
ohne_sitzung anna bert cleo dina
for k in bert cleo dina; do aktiv_setzen $k $alt; done
br xmpp.konto.behalten '{"name":"cleo","behalten":true}' > /dev/null
r=$(auftrag xmpp-pruefen); echo "  xmpp-pruefen: $r"
w=$(ereignis XMPP_KONTEN_INAKTIV "$jetzt")
lb=$(loescht bert); lc=$(loescht cleo); la=$(loescht anna)
echo "  XMPP_KONTEN_INAKTIV: ${w:-keins}; Löschtag bert in $(( (lb - jetzt) / 86400 )) Tagen, cleo: $lc, anna in $(( (la - jetzt) / 86400 )) Tagen"
pruef $([ "$w" = 2 ] && [ $(( (lb - jetzt) / 86400 )) -ge 13 ] && [ $(( (lb - jetzt) / 86400 )) -le 14 ] && [ "$lc" = 0 ] && [ $(( (la - jetzt) / 86400 )) -ge 179 ]; echo $?) "Vorwarnung für 2 Konten (Mail-Ereignis mit Zahl), Löschtag in 14 Tagen, behaltenes Konto ohne Termin"
r=$(auftrag xmpp-pruefen)
w2=$(ereignis XMPP_KONTEN_INAKTIV "$jetzt" | wc -w)
pruef $([ "$w2" = 1 ]; echo $?) "Vorwarnung nur einmal je Zeitraum"
# 15 Tage später, 7 Monate ohne Aktivität; dina ist verbunden (erst
# verbinden, dann zurücksetzen, weil die Anmeldung als Aktivität zählt).
ohne_sitzung bert cleo
verbunden dina mobil 150; dv=$(date +%s)
alt=$((jetzt - 7 * monat))
for k in bert cleo dina; do aktiv_setzen $k $alt; done
rdb "UPDATE konto SET gewarnt = $((jetzt - 15 * 86400)) WHERE name IN ('bert','dina')"
t1=$(innen 'date +%s')
r=$(auftrag xmpp-pruefen); echo "  xmpp-pruefen: $r"
d=$(ereignis XMPP_KONTEN_GELOESCHT "$t1")
namen=$(br xmpp.status | python3 -c "import json,sys; print(' '.join(sorted(k['name'] for k in json.load(sys.stdin)['daten']['ansicht']['konten'])))")
echo "  XMPP_KONTEN_GELOESCHT: ${d:-keins}; Konten: $namen"
pruef $([ "$d" = 1 ] && [ "$namen" = "anna cleo dina" ]; echo $?) "nach der Frist gelöscht: bert; verbundenes und behaltenes Konto bleiben"
f1=$(br xmpp.konto.anlegen '{"name":"bert"}' | fehler_aus); f2=$(br xmpp.konto.anlegen '{"name":"b.ert"}' | fehler_aus)
echo "  bert: $f1"
pruef $(echo "$f1" | grep -q gesperrt && echo "$f2" | grep -q gesperrt; echo $?) "Name des gelöschten Kontos gesperrt, auch in anderer Schreibweise"
xc anmelden "bert@$H" "'$(pw bert)'" | ok_json; b=$?
pruef $([ $b != 0 ]; echo $?) "gelöschtes Konto kann sich nicht mehr anmelden"
sleep $(( dv + 170 - $(date +%s) > 0 ? dv + 170 - $(date +%s) : 0 ))
# dina hat sich abgemeldet: neue Aktivität, neue Frist.
r=$(auftrag xmpp-pruefen)
ld=$(loescht dina)
pruef $([ "$ld" != fehlt ] && [ $(( (ld - jetzt) / 86400 )) -ge 179 ]; echo $?) "Abmeldung setzt die Frist neu (dina wird in $(( (ld - jetzt) / 86400 )) Tagen gelöscht)"
o=$(br ereignisse.liste | python3 -c "import json,sys; print(sum(1 for r in json.load(sys.stdin)['daten'] if r['code']=='XMPP_KONTEN_INAKTIV' and not r.get('behoben')))")
pruef $([ "$o" = 0 ]; echo $?) "Vorwarnung behoben, weil kein angekündigtes Konto mehr aussteht"
br xmpp.konto.behalten '{"name":"cleo","behalten":false}' > /dev/null
lc=$(loescht cleo)
pruef $([ "$lc" != 0 ] && [ "$lc" != fehlt ]; echo $?) "Schalter wieder aus: cleo hat einen Löschtag"
betrieb_pruefen "nach den XMPP-Prüfungen"

echo "== Update v2.3 → v2.4"
freigaben v2.4 "$rel24"
# Laborbefund: Ein Postfix-Kindprozess (smtpd) erbt den lauschenden Port 25;
# die Vorprüfung hielt ihn für fremde Software. Eine SMTP-Verbindung kurz vor
# dem Update stellt das nach.
innen "python3 -c \"import smtplib; s=smtplib.SMTP('198.51.100.10', 25, timeout=10); s.ehlo('labor.test'); s.quit()\""
sm=$(innen 'pgrep -x smtpd | wc -l')
pruef $([ "${sm:-0}" -gt 0 ]; echo $?) "vor dem Update hält ein smtpd-Kindprozess Port 25 ($sm)"
t2=$(innen 'date +%s')
update_lauf; rc=$?
d=$(innen "sudo python3 -I -c \"import sqlite3; c=sqlite3.connect('/var/lib/familienwoelkchen-betrieb/betrieb.db'); print(c.execute('select count(*) from event where code=\\\"U2_UPDATE_FEHLGESCHLAGEN\\\" and last_seen >= $t2').fetchone()[0])\"")
pruef $([ "$d" = 0 ]; echo $?) "keine Meldung „Dienst nach dem Update nicht funktionsfähig“ (gefunden: $d)"
pruef $([ $rc = 0 ] && [ "$(version)" = v2.4 ]; echo $?) "Update v2.3 → v2.4"
r=$(auftrag xmpp-pruefen); echo "  xmpp-pruefen: $r"
om liste "anna@$H" "'$(pw anna)'" a | ok_json; a=$?
pruef $(echo "$r" | grep -q succeeded && [ $a = 0 ]; echo $?) "nach v2.4: Aufräumen läuft, anna meldet sich an"

echo
echo "Abnahme v2.3: $((anzahl - fails)) von $anzahl Prüfungen bestanden"
[ $fails = 0 ]
