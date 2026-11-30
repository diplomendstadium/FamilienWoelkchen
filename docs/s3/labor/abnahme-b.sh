#!/bin/sh
# S3-Teilpaket B in einem Lauf (nur Labor, Testbuilds mit Testschlüssel):
# U1 über einen Laborserver (Ablehnung bei falscher Signatur und veränderter
# Nutzlast, Wartezeit, Rücknahme nach Fehlerinjektion, Sofortupdate im
# Terminal, Rückstufung, Platzmangel, Firewalländerung), U2 mit echten
# Debian-Updates, fremder Quelle und Neustart, Lückenabgleich mit osv.dev und
# Fehlerfall, Adminseite von außen.
# Voraussetzung wie abnahme-a.sh. Aufruf: abnahme-b.sh FREIGABEN_DIR
# FREIGABEN_DIR enthält v0.1 (Basis), v0.2, v0.3, v0.4-netz und fremd-v0.9
# (siehe README.md).
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
V=$here/../../s1/labor/vm.sh
S2=$here/../../s2/labor
L=${FW_LABOR:-$HOME/.cache/fw-labor}
F=$1; z=s3-ziel; n=s1-netz
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
fails=0
pruef() { if [ "$1" = 0 ]; then echo "OK      $2"; else echo "FEHLER  $2"; fails=$((fails+1)); fi; }
innen() { "$V" ssh "$z" "$@"; }
br() { innen "sudo familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"$1\",\"args\":${2:-{\}}}'"; }
feld() { python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print($1)"; }
offen() { br ereignisse.liste | python3 -c "import json,sys; print(' '.join(sorted(r['code']+'/'+r.get('param','') for r in json.load(sys.stdin)['daten'] if not r.get('behoben'))))"; }
# auftrag ART: startet als root einen Auftrag und wartet auf sein Ende; Ausgabe: Zustand Fehlercode Ergebnis
auftrag() {
	id=$(br job.starten "{\"art\":\"$1\"}" | feld "d['id']")
	i=0; while [ $i -lt 900 ]; do
		br job.status "{\"id\":$id}" > "$tmp/js"
		if python3 -c "import json,sys; sys.exit(0 if json.load(open('$tmp/js'))['daten']['zustand'] in ('succeeded','failed','cancelled','rolled_back') else 1)"; then break; fi
		sleep 5; i=$((i+5))
	done
	python3 -c "import json; d=json.load(open('$tmp/js'))['daten']; print(d['zustand'], d.get('fehlercode','-'), d.get('ergebnis',''))"
}
quelle() { # quelle TAG… : bietet auf dem Laborserver genau diese Tags an
	tags=$(printf '"%s",' "$@" | sed 's/,$//')
	"$V" ssh "$n" "printf '{\"tags\":[%s]}' '$tags' > /home/labor/freigaben/freigaben.json"
}
profil() { innen "sudo python3 -I /home/labor/profil-setzen.py $1 '$2'"; } # Laborprofil der Ziel-VM ändern
version() { innen 'sudo familienwoelkchen status' | sed -n 's/^Installierte Freigabe: \(v[0-9.]*\).*/\1/p'; }

echo "== Laborserver für Freigaben (Testbuilds, nie veröffentlicht)"
"$V" ssh "$n" 'rm -rf /home/labor/freigaben && mkdir -p /home/labor/freigaben'
for d in v0.2 v0.3 v0.4-netz fremd-v0.9; do
	"$V" ssh "$n" "mkdir -p /home/labor/freigaben/$d"
	for f in "$F/$d"/*; do case $(basename "$f") in allowed_signers.*) continue ;; esac; "$V" scp "$n" "$f" "vm:/home/labor/freigaben/$d/"; done
done
# v0.8: Dateien von v0.2 mit verändertem Dokument (gleiche Größe, Hash passt nicht mehr)
"$V" ssh "$n" 'cp -r /home/labor/freigaben/v0.2 /home/labor/freigaben/v0.8 && sed -i "1s/^./X/" /home/labor/freigaben/v0.8/SPEC.md'
"$V" ssh "$n" 'mv /home/labor/freigaben/fremd-v0.9 /home/labor/freigaben/v0.9; mv /home/labor/freigaben/v0.4-netz /home/labor/freigaben/v0.4'
"$V" ssh "$n" 'sudo systemctl stop fw-freigaben 2>/dev/null; sudo systemd-run --unit=fw-freigaben --collect -p User=labor python3 -m http.server 8080 --bind 198.51.100.2 --directory /home/labor/freigaben >/dev/null'
quelle
sleep 5; pruef $("$V" ssh "$n" 'curl -sf http://198.51.100.2:8080/freigaben.json' >/dev/null; echo $?) "Laborserver erreichbar"

echo "== Frische Ziel-VM mit v0.1"
"$V" rm "$z" 2>/dev/null; "$V" start "$z" 4096 2243 40 198.51.100.10 | tail -1
python3 -c "import json,sys; d=json.load(open('$L/s2/testlabor.json')); d['freigabe_quelle']='http://198.51.100.2:8080/'; json.dump(d,open('$tmp/profil.json','w'))"
cp "$tmp/profil.json" "$L/s3/testlabor-b.json"
FW_LABOR_PROFIL="$L/s3/testlabor-b.json" "$here/installieren.sh" "$z" "$F/v0.1" 1 -- --domain familie.test --ipv6 nein | tail -1
pruef $([ "$(innen cat /home/labor/install-1.log.rc)" = 0 ] && [ "$(version)" = v0.1 ]; echo $?) "Installation v0.1"
"$V" scp "$z" "$here/profil-setzen.py" vm:/home/labor/
innen 'sudo rm -f /root/zugangsdaten-1.json'
pruef $(br status.updates | feld "d['stand']['installiert'], d['uhrzeit'], d['verzoegerung_tage']" | grep -q "v0.1 04:00 3"; echo $?) "Updatestand: v0.1, Wartung 04:00, Wartezeit 3 Tage"
sleep 70
pruef $(br jobs.liste | feld "[j['art'] for j in d]" | grep -qv wartung; echo $?) "kein Wartungslauf direkt nach der Erstinstallation"

echo "== Abgelehnte Freigaben (fremder Schlüssel, veränderte Nutzlast)"
quelle v0.9 v0.8
innen 'sudo touch /run/reboot-required'
auftrag wartung > "$tmp/w"; cut -c1-300 "$tmp/w"
pruef $(grep -q '"v0.9":"RELEASE_SIGNATURE_INVALID"' "$tmp/w" && grep -q '"v0.8":"RELEASE_PAYLOAD_INVALID"' "$tmp/w"; echo $?) "v0.9 (fremder Schlüssel) und v0.8 (veränderte Datei) abgelehnt"
pruef $(br status.updates | feld "d['stand']['hoechste']" | grep -qx v0.1 && [ "$(version)" = v0.1 ]; echo $?) "Höchststand und Installation unverändert"
pruef $(offen | grep -q "U1_FREIGABE_ABGELEHNT/signatur" && offen | grep -q "U1_FREIGABE_ABGELEHNT/nutzlast"; echo $?) "Ereignisse für beide Ablehnungen"
pruef $(innen 'sudo ls /var/lib/familienwoelkchen/kandidaten 2>/dev/null | wc -l' | grep -qx 0; echo $?) "keine Reste abgelehnter Downloads"
pruef $(grep -q '"u2":{"zustand":"installiert"' "$tmp/w" && grep -q '"neustart":true' "$tmp/w"; echo $?) "Debian-Updates installiert, Neustart vorgemerkt"
sleep 75; until innen true 2>/dev/null; do sleep 3; done; sleep 30
pruef $(innen 'test ! -e /run/reboot-required && systemctl is-active familienwoelkchen-broker familienwoelkchen-monitor caddy | grep -c active' | grep -qx 3; echo $?) "kontrollierter Neustart, Dienste wieder aktiv"
sleep 60
pruef $(br jobs.liste | feld "[(j['art'],j['herkunft']) for j in d][0]" | grep -q "selbsttest.*zeitplan"; echo $?) "nach dem Neustart Selbsttest des Zeitplans"
pruef $(offen | grep -q "U2_NEUSTART/"; echo $?) "Ereignis U2_NEUSTART"

echo "== Wartezeit ab erstem Sichten"
quelle v0.2
auftrag wartung > "$tmp/w"; cut -c1-400 "$tmp/w"
pruef $(grep -q '"u1":{"zustand":"geplant","version":"v0.2"' "$tmp/w" && [ "$(version)" = v0.1 ]; echo $?) "v0.2 gefunden und für in drei Tagen geplant, nicht installiert"
termin=$(br status.updates | feld "d['termin']['zeit'] - d['kandidaten'][0]['erstmals_geprueft']")
pruef $([ "$termin" = 259200 ]; echo $?) "Termin genau drei Tage nach dem ersten Sichten (nicht nach Veröffentlichung)"

echo "== Rücknahme nach Fehler im Update (Fehlerinjektion, Terminal)"
for d in admin mail vpn; do innen "sudo sha256sum /var/lib/familienwoelkchen-$d/verwaltung.db"; done > "$tmp/db1"
profil fehlerinjektion '"update-migration"'
innen "sudo script -qec 'familienwoelkchen update' /dev/null" > "$tmp/u" 2>&1; rc=$?
tr -d '\r' < "$tmp/u" | grep -a -E "FamilienWölkchen:|Auftrag|Erfolgreich|Fehlgeschlagen" | tail -4
pruef $([ $rc != 0 ] && [ "$(version)" = v0.1 ] && innen 'readlink /usr/local/sbin/familienwoelkchen' | grep -q /v0.1/; echo $?) "fehlgeschlagenes Update zurückgenommen: v0.1 läuft"
for d in admin mail vpn; do innen "sudo sha256sum /var/lib/familienwoelkchen-$d/verwaltung.db"; done > "$tmp/db2"
pruef $(cmp -s "$tmp/db1" "$tmp/db2" && innen 'systemctl is-active familienwoelkchen-verwaltung@admin familienwoelkchen-broker caddy | grep -c active' | grep -qx 3; echo $?) "Datenbanken unverändert, Dienste aktiv"
pruef $(offen | grep -q "U1_UPDATE_FEHLGESCHLAGEN/zurueckgenommen" && br jobs.liste | feld "d[0]['zustand']" | grep -qx rolled_back; echo $?) "Auftrag rolled_back mit Ereignis"
pruef $(grep -a -q "von 7: Neue FamilienWölkchen-Freigaben prüfen" "$tmp/u" && grep -a -q "Systembroker startet gerade neu" "$tmp/u"; echo $?) "Fortschrittsanzeige im Terminal mit Schritten, wartet über den Brokerneustart"

echo "== Sofortupdate auf v0.2"
profil fehlerinjektion null
innen "sudo script -qec 'familienwoelkchen update' /dev/null" > "$tmp/u" 2>&1; rc=$?
tr -d '\r' < "$tmp/u" | grep -a -E "FamilienWölkchen:|Debian" | tail -2
pruef $([ $rc = 0 ] && [ "$(version)" = v0.2 ] && innen '/usr/local/sbin/familienwoelkchen version' | grep -q v0.2; echo $?) "v0.2 installiert und aktiv"
pruef $(br status.updates | feld "d['stand']['installiert'], d['stand']['hoechste'], d.get('kandidaten')" | grep -qx "v0.2 v0.2 None"; echo $?) "Freigabestand v0.2, keine offenen Kandidaten"
pruef $(innen 'systemctl is-active familienwoelkchen-broker familienwoelkchen-monitor familienwoelkchen-protokoll familienwoelkchen-verwaltung@admin caddy | grep -c active' | grep -qx 5; echo $?) "alle Dienste nach dem Update aktiv"
pruef $(innen 'sudo ls /var/lib/familienwoelkchen/checkpoint | wc -l' | grep -qv '^0$'; echo $?) "Wartungscheckpoint vorhanden (höchstens 48 Stunden)"
sleep 5; innen 'echo "  Speicherspitze des Jobausführers beim Update: $(( $(systemctl show -p MemoryPeak --value familienwoelkchen-jobs) / 1048576 )) MiB"'

echo "== Rückstufung und Wiederholung"
quelle v0.1 v0.2
auftrag wartung > "$tmp/w"
pruef $(grep -q '"u1":{"zustand":"keine"' "$tmp/w" && [ "$(version)" = v0.2 ]; echo $?) "ältere und gleiche Freigabe werden nicht installiert"

echo "== Platzmangel stellt zurück"
quelle v0.3
innen 'sudo install -d -o nobody -m 0700 /var/lib/fw-labor-fuell'
frei=$(innen "df -B1 --output=avail /var/lib | tail -1" | tr -d ' ')
innen "sudo -u nobody fallocate -l $((frei - 4500*1024*1024)) /var/lib/fw-labor-fuell/a"
auftrag update-sofort > "$tmp/w"; cut -c1-300 "$tmp/w"
pruef $( { grep -q '"grund":"platz"' "$tmp/w" || grep -q '"v0.3":"U1_KEIN_PLATZ"' "$tmp/w"; } && [ "$(version)" = v0.2 ]; echo $?) "zu wenig Platz: Update zurückgestellt, v0.2 läuft"
innen 'sudo rm -rf /var/lib/fw-labor-fuell'

echo "== Update, das die Firewall ändert"
quelle v0.4
auftrag update-sofort > "$tmp/w"; cut -c1-300 "$tmp/w"
pruef $(grep -q '"zustand":"zurueckgestellt","version":"v0.4","grund":"netz"' "$tmp/w" && [ "$(version)" = v0.2 ] && offen | grep -q "U1_UPDATE_ZURUECKGESTELLT/netz"; echo $?) "Firewalländerung: nicht unbeaufsichtigt installiert, nichts verändert"
pruef $(innen 'test ! -d /opt/familienwoelkchen/v0.4'; echo $?) "kein Programmrest der zurückgestellten Freigabe"

echo "== U2: fremde Paketquelle"
innen 'sudo mkdir -p /srv/fremd && cd /srv/fremd && sudo touch Packages && echo "deb [trusted=yes] file:/srv/fremd ./" | sudo tee /etc/apt/sources.list.d/fremd.list >/dev/null'
quelle
auftrag wartung > "$tmp/w"; cut -c1-300 "$tmp/w"
pruef $(grep -q '"u2":{"zustand":"zurueckgestellt"' "$tmp/w" && grep -q 'quelle' "$tmp/w" && offen | grep -q "U2_UPDATE_ZURUECKGESTELLT/quelle"; echo $?) "fremde Quelle: Debian-Updates zurückgestellt"
innen 'sudo rm -f /etc/apt/sources.list.d/fremd.list; sudo rm -rf /srv/fremd'

echo "== Lückenabgleich"
auftrag lueckenabgleich > "$tmp/l"; cat "$tmp/l"
br status.updates | feld "[(e['name'],e['zustand']) for e in d['luecke']['ergebnisse']][:3], len(d['luecke']['ergebnisse'])" > "$tmp/l2"; cat "$tmp/l2"
pruef $(grep -q '"zustand":"geprueft"' "$tmp/l"; echo $?) "Abgleich mit osv.dev durchgeführt"
profil osv_url '"https://198.51.100.2:9"'
auftrag lueckenabgleich > "$tmp/l"; cat "$tmp/l"
pruef $(grep -q '"zustand":"fehler"' "$tmp/l" && br status.updates | feld "set(e['zustand'] for e in d['luecke']['ergebnisse'])" | grep -qx "{'fehler'}" && offen | grep -q LUECKE_PRUEFUNG_FEHLER; echo $?) "nicht erreichbar: Ergebnis „fehler“, keine Entwarnung"
profil osv_url null
br luecke.aktiv '{"an":false}' >/dev/null
auftrag lueckenabgleich > "$tmp/l"
pruef $(grep -q nicht_geprueft "$tmp/l" && br status.updates | feld "d['luecke_aktiv'], len(d['luecke']['ergebnisse'] or [])" | grep -qx "False 0"; echo $?) "abgeschaltet: „nicht geprüft“"
br luecke.aktiv '{"an":true}' >/dev/null

echo "== Rechte"
pruef $(innen "sudo -u fw-admin familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"job.starten\",\"args\":{\"art\":\"wartung\"}}'" | grep -q BROKER_NICHT_ERLAUBT; echo $?) "Adminbereich kann keinen Wartungslauf mit Wartezeit-Umgehung anlegen"
pruef $(innen 'sudo stat -c "%a %U" /var/lib/familienwoelkchen/kandidaten /var/lib/familienwoelkchen/checkpoint' | grep -c "^700 root" | grep -qx 2; echo $?) "Kandidaten und Checkpoints nur root (0700)"

echo "Fehler: $fails"
[ $fails -eq 0 ]
