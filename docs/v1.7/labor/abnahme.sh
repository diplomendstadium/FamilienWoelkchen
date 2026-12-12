#!/bin/sh
# v1.7-Abnahme auf lokalen Labor-VMs mit Testbuilds (kein Produktcode, nichts
# wird veröffentlicht). Voraussetzung und Aufbau: docs/v1.7/labor/README.md.
# Aufruf: abnahme.sh FREIGABE_V1.6_NC35.0.3 FREIGABE_V1.7
# Schlanke Abnahme nach Vorgabe des Herausgebers: Installation v1.6 mit
# Nextcloud 35.0.3 (Laborpatch), das unter v1.6 scheiternde Nextcloud-Update
# (Befund der Produktivinstanz), Update v1.6 → v1.7 im Terminal, danach das
# Nextcloud-Update 35.0.3 → 35.0.4 mit v1.7, Domain-Abkürzung mit Pebble,
# Werkzeuge, Etherpad, Selbsttest, Integritätsprüfung und AppArmor.
# Uhrzeiten werden nicht abgewartet (SPEC.md 22.4).
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$here/../../..
V=$root/docs/s1/labor/vm.sh
S3=$root/docs/s3/labor
L6=$root/docs/s6/labor
L15=$root/docs/v1.5/labor
W=$root/internal/sonstiges/werkzeuge
L=${FW_LABOR:-$HOME/.cache/fw-labor}
rel16=$1; rel17=$2; z=v17-ziel; n=s1-netz
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
fails=0; anzahl=0
pruef() { anzahl=$((anzahl+1)); if [ "$1" = 0 ]; then echo "OK      $2"; else echo "FEHLER  $2"; fails=$((fails+1)); fi; }
innen() { "$V" ssh "$z" "$@"; }
aussen() { "$V" ssh "$n" "$@"; }
br() { innen "sudo familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"$1\",\"args\":${2:-{\}}}'"; }
version() { innen 'sudo familienwoelkchen status' | sed -n 's/^Installierte Freigabe: \(v[0-9.]*\).*/\1/p'; }
bis() { ende=$(($(date +%s) + $1)); while :; do eval "$2" >/dev/null 2>&1 && return 0; [ "$(date +%s)" -lt $ende ] || return 1; sleep 5; done; }
web() { h=$1; p=$2; shift 2; aussen "curl -s -m 30 --cacert /home/labor/pebble.pem --resolve $h:443:198.51.100.10 $* 'https://$h$p'"; }
occ() { innen "sudo sh /home/labor/occ $*"; }
ncver() { occ status | sed -n 's/^  - versionstring: //p'; }
jetzt() { innen 'date +%s'; }
offen() { br ereignisse.liste | python3 -c "import json,sys; print(' '.join(sorted(r['code']+'/'+(r.get('param') or '') for r in json.load(sys.stdin)['daten'] if r['code'].startswith('$1') and not r.get('behoben'))))"; }
ausfall_seit() { br ereignisse.liste | python3 -c "import json,sys; print(' '.join(sorted(r.get('param','') for r in json.load(sys.stdin)['daten'] if r['code']=='DIENST_AUSGEFALLEN' and r['letztes']>=$1)))"; }
job_warten() {
	bis "${2:-900}" "br jobs.liste | python3 -c \"import json,sys; l=sorted((j for j in json.load(sys.stdin)['daten'] if j['art']=='$1'), key=lambda j: j['id']); sys.exit(0 if l and l[-1]['zustand'] in ('succeeded','failed','cancelled','rolled_back') else 1)\""
	jid=$(br jobs.liste | python3 -c "import json,sys; l=[j['id'] for j in json.load(sys.stdin)['daten'] if j['art']=='$1']; print(max(l) if l else 0)")
	[ "$jid" != 0 ] || { : > "$tmp/job"; echo "keiner -"; return; }
	br job.status "{\"id\":$jid}" | python3 -c "
import json, sys
j = json.load(sys.stdin).get('daten') or {}
open('$tmp/job', 'w').write(j.get('ergebnis', ''))
print(j.get('zustand', 'keiner'), j.get('fehlercode', '') or '-')"
}
update_lauf() {
	timeout 1700 "$V" ssh "$z" "sudo script -qec 'familienwoelkchen update' /dev/null" > "$tmp/u" 2>&1; rc=$?
	grep -aE 'abgeschlossen|FamilienWölkchen:|Debian-Updates:|Nextcloud:|einmal neu' "$tmp/u" | sed 's/^/  /'
	bis 600 '! innen "pgrep -f \"[f]amilienwoelkchen jobs-ausfuehren\"" | grep -q . && innen "systemctl is-system-running --wait" | grep -q running'
	jid=$(br jobs.liste | python3 -c "import json,sys; l=[j['id'] for j in json.load(sys.stdin)['daten'] if j['art']=='update-sofort']; print(max(l))")
	br job.status "{\"id\":$jid}" | python3 -c "import json,sys; print(json.load(sys.stdin)['daten'].get('ergebnis',''))" > "$tmp/erg"
	echo "  Ergebnis: $(cut -c1-400 "$tmp/erg")"
	return $rc
}
nc_erg() { python3 -c "import json; print(json.load(open('$tmp/erg')).get('nextcloud',{}).get('$1',''))" 2>/dev/null; }
apparmor_pruefen() {
	innen "sudo grep '^familienwoelkchen-' /sys/kernel/security/apparmor/profiles" > "$tmp/aa"
	pruef $([ "$(grep -v '//' "$tmp/aa" | grep -c ' (enforce)$')" = 8 ]; echo $?) "$1: acht Dienstprofile erzwingend geladen"
	innen 'sudo familienwoelkchen selbsttest' > "$tmp/st" 2>&1
	grep -a -E '^\[(Problem|Warnung)\]' "$tmp/st" | sed 's/^/  /' | head -12
	# Mail-DNS: Die Laborzone trägt keine Maileinträge.
	pruef $(! grep -a '^\[Problem\]' "$tmp/st" | grep -v -q 'Mail-DNS'; echo $?) "$1: Selbsttest ohne Problem (außer Mail-DNS der Laborzone)"
	innen 'sudo familienwoelkchen integritaet' > "$tmp/i" 2>&1; rc=$?; grep -v '^{' "$tmp/i" | sed 's/^/  /' | head -8
	pruef $([ $rc = 0 ] && grep -q 'Keine Auffälligkeiten' "$tmp/i"; echo $?) "$1: Integritätsprüfung ohne Befund"
	innen "sudo dmesg | grep -a 'apparmor=\"DENIED\"' | grep -a 'profile=\"familienwoelkchen-'" > "$tmp/vv"
	sed 's/^/  /' "$tmp/vv" | head -5
	pruef $([ ! -s "$tmp/vv" ]; echo $?) "$1: AppArmor hat nichts verweigert"
}
freigaben() {
	aussen 'rm -rf /home/labor/freigaben && mkdir -p /home/labor/freigaben'
	if [ -n "$1" ]; then
		aussen "mkdir -p /home/labor/freigaben/$1"
		for f in "$2"/*; do case $(basename "$f") in allowed_signers.*) continue ;; esac; "$V" scp "$n" "$f" "vm:/home/labor/freigaben/$1/"; done
		aussen "printf '{\"tags\":[\"$1\"]}' > /home/labor/freigaben/freigaben.json"
	else
		aussen "printf '{\"tags\":[]}' > /home/labor/freigaben/freigaben.json"
	fi
	aussen "sudo systemctl stop fw-freigaben 2>/dev/null; sudo systemctl reset-failed fw-freigaben 2>/dev/null; sudo systemd-run --unit=fw-freigaben --collect -p User=labor python3 -m http.server 8080 --bind 198.51.100.2 --directory /home/labor/freigaben >/dev/null"
	innen "sudo python3 -I /home/labor/profil-setzen.py freigabe_quelle '\"http://198.51.100.2:8080/\"'"
	sleep 3
}

prof=$L/v17/testlabor.json
"$here/labor-profil-v17.sh" "$n" "$prof" >/dev/null
python3 -c "import json; print(json.load(open('$prof'))['zertifikat_ca_pem'])" > "$tmp/pebble.pem"
"$V" scp "$n" "$tmp/pebble.pem" vm:/home/labor/pebble.pem
"$V" scp "$n" "$L15/zone-v15.sh" vm:/home/labor/zone-v15.sh
aussen 'sudo sh /home/labor/zone-v15.sh' >/dev/null

echo "== Installation v1.6 mit Nextcloud 35.0.3 (Laborpatch) und Etherpad"
"$V" rm "$z" 2>/dev/null; "$V" start "$z" 4096 2263 40 198.51.100.10 | tail -1
FW_LABOR_PROFIL=$prof "$S3/installieren.sh" "$z" "$rel16" 1 -- --domain familie.test --ipv6 nein | tail -1
sed 's|^pfad = {|pfad = {"mail": "/run/familienwoelkchen-maild/mail.sock", |' "$L6/sock.py" > "$tmp/sock.py"
"$V" scp "$z" "$tmp/sock.py" vm:/home/labor/sock.py
"$V" scp "$z" "$S3/profil-setzen.py" vm:/home/labor/profil-setzen.py
printf '#!/bin/sh\ncd / && exec sudo -u fw-nextcloud env NEXTCLOUD_CONFIG_DIR=/var/lib/familienwoelkchen-nextcloud/config /usr/bin/php8.4 -d sys_temp_dir=/srv/nextcloud/tmp -d apc.enable_cli=1 /opt/familienwoelkchen-nextcloud/aktuell/occ --no-interaction --no-ansi "$@"\n' > "$tmp/occ"
"$V" scp "$z" "$tmp/occ" vm:/home/labor/occ
pruef $([ "$(innen cat /home/labor/install-1.log.rc)" = 0 ] && [ "$(version)" = v1.6 ] && [ "$(ncver)" = 35.0.3 ]; echo $?) "Installation v1.6: Exitcode 0, Nextcloud 35.0.3"

echo "== Nextcloud-Update unter v1.6 (Befund der Produktivinstanz)"
freigaben "" ""
update_lauf
m=$(innen 'sudo stat -c %a /opt/familienwoelkchen-nextcloud/35.0.4 2>/dev/null')
echo "  aktuell -> $(innen readlink /opt/familienwoelkchen-nextcloud/aktuell), Rechte 35.0.4: ${m:-fehlt}, offen: $(offen U2_)"
pruef $([ "$(ncver)" = 35.0.3 ] && [ "$m" = 700 ]; echo $?) "v1.6 nimmt das Nextcloud-Update zurück; Code 35.0.4 für Nextcloud unlesbar (Ursache nachgestellt)"

echo "== Update v1.6 → v1.7 im Terminal"
freigaben v1.7 "$rel17"
t0=$(jetzt); s0=$(date +%s)
update_lauf; rc=$?
echo "  Dauer des Updates: $(( $(date +%s) - s0 )) s"
pruef $([ $rc = 0 ] && [ "$(version)" = v1.7 ]; echo $?) "Update v1.6 → v1.7 im Terminal"
m=$(innen 'sudo stat -c %a /opt/familienwoelkchen-nextcloud/35.0.4 2>/dev/null')
echo "  Nextcloud nach dem Lauf: $(ncver), Rechte 35.0.4: ${m:-fehlt} (Nextcloud-Schritt dieses Laufs führt noch v1.6 aus)"
pruef $([ -z "$m" ] || [ "$m" = 755 ]; echo $?) "Installer v1.7 repariert die Rechte des vorhandenen Codes"
web familie.test / > "$tmp/s"
pruef $(grep -q '>v1.7<' "$tmp/s"; echo $?) "Fußleiste der Startseite zeigt v1.7"

echo "== Nextcloud-Update 35.0.3 → 35.0.4 mit v1.7 (18.3)"
if [ "$(ncver)" != 35.0.4 ]; then
	update_lauf
	pruef $([ "$(nc_erg zustand)" = installiert ]; echo $?) "zweiter Lauf meldet Nextcloud installiert"
fi
occ status > "$tmp/ncs"
pruef $([ "$(ncver)" = 35.0.4 ] && grep -q 'maintenance: false' "$tmp/ncs" && [ "$(innen readlink -f /opt/familienwoelkchen-nextcloud/aktuell)" = /opt/familienwoelkchen-nextcloud/35.0.4 ]; echo $?) "Nextcloud 35.0.4 aktiv, Wartungsmodus aus"
nv=$(occ app:list --output=json | python3 -c "import json,sys; d=json.load(sys.stdin); print(d['enabled'].get('notes',''))")
pruef $([ "$nv" = 6.1.2 ]; echo $?) "Notizen-App 6.1.2 aktiv (gefunden: $nv)"
c=$(web cloud.familie.test /status.php "-o /dev/null -w '%{http_code}'")
pruef $([ "$c" = 200 ] && innen 'systemctl is-active familienwoelkchen-nextcloud-cron.timer' | grep -q '^active'; echo $?) "Nextcloud antwortet, Cron-Timer läuft"
br status.updates | python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print('  status.updates:', d.get('nextcloud'), 'gesperrt:', repr(d.get('nextcloud_gesperrt')))"
o=$(offen NC_); echo "  offene NC-Ereignisse: ${o:-keine}"
pruef $([ -z "$o" ]; echo $?) "keine offenen Nextcloud-Updateereignisse"
innen 'sudo find /opt/familienwoelkchen-nextcloud/35.0.4 /var/lib/familienwoelkchen-nextcloud/apps ! -perm -o=r -print -quit' > "$tmp/unl"
pruef $([ ! -s "$tmp/unl" ]; echo $?) "Code und Apps für Nextcloud lesbar"

echo "== Domain-Abkürzung (6.2)"
br abkuerzung.setzen '{"aktion":"hinzufuegen","domain":"kurz.test","www":true,"ziel":"werkzeug:einmaleins"}' > /dev/null
br abkuerzung.setzen '{"aktion":"hinzufuegen","domain":"ohne6.kurz.test","ziel":"pad:Einkauf"}' > /dev/null
br abkuerzung.setzen '{"aktion":"hinzufuegen","domain":"spaeter.kurz.test","ziel":"start"}' > /dev/null
r=$(br abkuerzung.setzen '{"aktion":"hinzufuegen","domain":"spiel.familie.test","ziel":"start"}')
pruef $(echo "$r" | grep -q '"ok":false'; echo $?) "Name der Hauptdomain abgelehnt"
echo "  Auftrag: $(job_warten abkuerzungen 300)"
br abkuerzung.lesen > "$tmp/ab"
python3 -c "import json; [print('  ', k, v['zustand'], '; '.join(v.get('befund') or [])) for k, v in sorted(json.load(open('$tmp/ab'))['daten']['pruefung'].items())]"
zst() { python3 -c "import json; print(json.load(open('$tmp/ab'))['daten']['pruefung']['$1']['zustand'])"; }
pruef $([ "$(zst kurz.test)" = aktiv ] && [ "$(zst ohne6.kurz.test)" = dns ] && grep -q 'löschen' "$tmp/ab" && [ "$(zst spaeter.kurz.test)" = dns ]; echo $?) "DNS-Prüfung: passend aktiv, AAAA ohne IPv6 und fehlender A-Eintrag erkannt"
bis 240 "web kurz.test / \"-o /dev/null -w '%{http_code}'\" | grep -q 302"
for h in kurz.test www.kurz.test; do
	web "$h" /etwas "-o /dev/null -w '%{http_code} %{redirect_url}'" > "$tmp/r"; echo "  $h: $(cat "$tmp/r")"
done
pruef $(web kurz.test / "-o /dev/null -w '%{http_code} %{redirect_url}'" | grep -q '^302 https://familie.test/werkzeuge/einmaleins.html$' && web www.kurz.test / "-o /dev/null -w '%{http_code}'" | grep -q 302; echo $?) "kurz.test und www.kurz.test leiten mit Pebble-Zertifikat auf den 1x1-Trainer"
c=$(web ohne6.kurz.test / "-o /dev/null -w '%{http_code}'")
pruef $([ "$c" != 302 ]; echo $?) "ohne6.kurz.test ohne Weiterleitung (Antwort: $c)"
aussen 'sudo sh /home/labor/zone-kurz.sh spaeter' > /dev/null
br abkuerzung.setzen '{"aktion":"pruefen"}' > /dev/null
echo "  Auftrag: $(job_warten abkuerzungen 300)"
bis 240 "web spaeter.kurz.test / \"-o /dev/null -w '%{http_code}'\" | grep -q 302"
pruef $(web spaeter.kurz.test / "-o /dev/null -w '%{http_code} %{redirect_url}'" | grep -q '^302 https://familie.test/$'; echo $?) "nachträglich gesetzter DNS-Eintrag: spaeter.kurz.test leitet auf die Startseite"
br abkuerzung.setzen '{"aktion":"entfernen","domain":"kurz.test"}' > /dev/null
echo "  Auftrag: $(job_warten abkuerzungen 300)"
c=$(web kurz.test / "-o /dev/null -w '%{http_code}'")
pruef $([ "$c" != 302 ] && ! innen 'sudo grep -q "https://kurz.test" /etc/caddy/familienwoelkchen-abkuerzungen/abkuerzungen.caddy'; echo $?) "entfernte Abkürzung leitet nicht mehr weiter (Antwort: $c)"
pruef $(web familie.test / "-o /dev/null -w '%{http_code}'" | grep -q 200 && web cloud.familie.test /status.php "-o /dev/null -w '%{http_code}'" | grep -q 200; echo $?) "eigene Namen unverändert erreichbar"

echo "== Werkzeuge (10.1)"
ok=0; for f in "$W"/*.html; do
	b=$(basename "$f")
	web familie.test "/werkzeuge/$b" > "$tmp/w"
	cmp -s "$tmp/w" "$f" || { echo "  abweichend: $b"; ok=1; }
done
pruef $ok "alle Werkzeuge byte-genau wie im Repository (Kfz-Kosten, Zählerstände geändert)"

echo "== Etherpad (11, Abhängigkeiten)"
p1=$(innen "sudo find -L /opt/familienwoelkchen-etherpad/aktuell -maxdepth 4 -path '*/src/package.json'" | head -n 1 | xargs -r -I{} "$V" ssh "$z" "sudo python3 -c \"import json; print(json.load(open('{}'))['version'])\"")
c=$(web pad.familie.test / "-o /dev/null -w '%{http_code}'")
echo "  Etherpad nach dem Update: $p1, pad.familie.test: $c"
pruef $(echo "$p1" | grep -q '3.3.26' && [ "$c" = 200 ]; echo $?) "Etherpad 3.3.26 läuft unter pad.familie.test"

a=$(ausfall_seit "$t0"); echo "  DIENST_AUSGEFALLEN seit Beginn des Updates: ${a:-keine}"
pruef $([ -z "$a" ]; echo $?) "keine Ausfallmeldung seit dem Update"
apparmor_pruefen "nach dem Update auf v1.7"

echo
echo "Abnahme v1.7: $anzahl Prüfungen, $fails Fehler"
[ $fails = 0 ]
