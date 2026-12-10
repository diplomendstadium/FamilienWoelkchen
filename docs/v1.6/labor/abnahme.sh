#!/bin/sh
# v1.6-Abnahme auf lokalen Labor-VMs mit Testbuilds (kein Produktcode, nichts
# wird veröffentlicht). Voraussetzung und Aufbau: docs/v1.6/labor/README.md.
# Aufruf: abnahme.sh FREIGABE_V1.5 FREIGABE_V1.6
# Schlanke Abnahme nach Vorgabe des Herausgebers: frische Installation v1.5 mit
# Etherpad, ein Update v1.5 → v1.6 im Terminal, danach Nextcloud-Hintergrund,
# Werkzeuge unter /werkzeuge/, Etherpad-Version, Lückenabgleich, Selbsttest,
# Integritätsprüfung und AppArmor. Uhrzeiten werden nicht abgewartet (SPEC.md 22.4).
set -u
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$here/../../..
V=$root/docs/s1/labor/vm.sh
S3=$root/docs/s3/labor
L6=$root/docs/s6/labor
L15=$root/docs/v1.5/labor
W=$root/internal/sonstiges/werkzeuge
L=${FW_LABOR:-$HOME/.cache/fw-labor}
rel15=$1; rel16=$2; z=v16-ziel; n=s1-netz
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
fails=0; anzahl=0
pruef() { anzahl=$((anzahl+1)); if [ "$1" = 0 ]; then echo "OK      $2"; else echo "FEHLER  $2"; fails=$((fails+1)); fi; }
innen() { "$V" ssh "$z" "$@"; }
aussen() { "$V" ssh "$n" "$@"; }
br() { innen "sudo familienwoelkchen broker-anfrage --roh '{\"v\":1,\"op\":\"$1\",\"args\":${2:-{\}}}'"; }
feld() { python3 -c "import json,sys; d=json.load(sys.stdin)['daten']; print($1)"; }
version() { innen 'sudo familienwoelkchen status' | sed -n 's/^Installierte Freigabe: \(v[0-9.]*\).*/\1/p'; }
bis() { ende=$(($(date +%s) + $1)); while :; do eval "$2" >/dev/null 2>&1 && return 0; [ "$(date +%s)" -lt $ende ] || return 1; sleep 5; done; }
web() { h=$1; p=$2; shift 2; aussen "curl -s -m 30 --cacert /home/labor/pebble.pem --resolve $h:443:198.51.100.10 $* 'https://$h$p'"; }
occ() { innen "sudo sh /home/labor/occ $*"; }
jetzt() { innen 'date +%s'; }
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

"$root/docs/s1/labor/labor-profil.sh" "$n" "$L/s2/testlabor.json" >/dev/null
python3 -c "import json; print(json.load(open('$L/s2/testlabor.json'))['zertifikat_ca_pem'])" > "$tmp/pebble.pem"
"$V" scp "$n" "$tmp/pebble.pem" vm:/home/labor/pebble.pem
"$V" scp "$n" "$L15/zone-v15.sh" vm:/home/labor/zone-v15.sh
aussen 'sudo sh /home/labor/zone-v15.sh' >/dev/null
prof=$L/s2/testlabor.json

echo "== Installation v1.5 (Testbuild des Tags) mit Etherpad"
"$V" rm "$z" 2>/dev/null; "$V" start "$z" 4096 2261 40 198.51.100.10 | tail -1
FW_LABOR_PROFIL=$prof "$S3/installieren.sh" "$z" "$rel15" 1 -- --domain familie.test --ipv6 nein | tail -1
sed 's|^pfad = {|pfad = {"mail": "/run/familienwoelkchen-maild/mail.sock", |' "$L6/sock.py" > "$tmp/sock.py"
"$V" scp "$z" "$tmp/sock.py" vm:/home/labor/sock.py
"$V" scp "$z" "$S3/profil-setzen.py" vm:/home/labor/profil-setzen.py
printf '#!/bin/sh\ncd / && exec sudo -u fw-nextcloud env NEXTCLOUD_CONFIG_DIR=/var/lib/familienwoelkchen-nextcloud/config /usr/bin/php8.4 -d sys_temp_dir=/srv/nextcloud/tmp -d apc.enable_cli=1 /opt/familienwoelkchen-nextcloud/aktuell/occ --no-interaction --no-ansi "$@"\n' > "$tmp/occ"
"$V" scp "$z" "$tmp/occ" vm:/home/labor/occ
pruef $([ "$(innen cat /home/labor/install-1.log.rc)" = 0 ] && [ "$(version)" = v1.5 ]; echo $?) "Installation v1.5: Exitcode 0"
p0=$(innen "sudo find /opt/familienwoelkchen-etherpad -maxdepth 5 -path '*/src/package.json'" | xargs -r -I{} "$V" ssh "$z" "sudo python3 -c \"import json; print(json.load(open('{}'))['version'])\"" | sort -u | tr '\n' ' ')
echo "  Etherpad vor dem Update: $p0"
web cloud.familie.test /apps/theming/image/background > "$tmp/hg0"
pruef $(grep -q 'M128 356' "$tmp/hg0"; echo $?) "v1.5: Nextcloud-Hintergrund noch mit Wolke über der Sonne"

echo "== Update v1.5 → v1.6 im Terminal"
aussen 'rm -rf /home/labor/freigaben && mkdir -p /home/labor/freigaben/v1.6'
for f in "$rel16"/*; do case $(basename "$f") in allowed_signers.*) continue ;; esac; "$V" scp "$n" "$f" "vm:/home/labor/freigaben/v1.6/"; done
aussen "printf '{\"tags\":[\"v1.6\"]}' > /home/labor/freigaben/freigaben.json; sudo systemctl stop fw-freigaben 2>/dev/null; sudo systemctl reset-failed fw-freigaben 2>/dev/null; sudo systemd-run --unit=fw-freigaben --collect -p User=labor python3 -m http.server 8080 --bind 198.51.100.2 --directory /home/labor/freigaben >/dev/null"
innen "sudo python3 -I /home/labor/profil-setzen.py freigabe_quelle '\"http://198.51.100.2:8080/\"'"
sleep 3
t0=$(jetzt); s0=$(date +%s)
timeout 1500 "$V" ssh "$z" "sudo script -qec 'familienwoelkchen update' /dev/null" > "$tmp/u" 2>&1; rc=$?
grep -aE 'abgeschlossen|FamilienWölkchen:|Debian-Updates:|einmal neu' "$tmp/u" | sed 's/^/  /'
echo "  Dauer des Updates: $(( $(date +%s) - s0 )) s"
pruef $([ $rc = 0 ] && [ "$(version)" = v1.6 ]; echo $?) "Update v1.5 → v1.6 im Terminal"
bis 600 '! innen "pgrep -f \"[f]amilienwoelkchen jobs-ausfuehren\"" | grep -q . && innen "systemctl is-system-running --wait" | grep -q running'
web familie.test / > "$tmp/s"
pruef $(grep -q '>v1.6<' "$tmp/s"; echo $?) "Fußleiste der Startseite zeigt v1.6"

echo "== Nextcloud-Hintergrund ohne Wolke (10.2)"
web cloud.familie.test /apps/theming/image/background > "$tmp/hg"
pruef $(grep -q 'id="sonne"' "$tmp/hg" && ! grep -q 'M128 356' "$tmp/hg" && cmp -s "$tmp/hg" "$root/internal/nextcloud/thema/hintergrund.svg"; echo $?) "Hintergrund nach dem Update neu gesetzt: Sonne ohne Wolke, gleich internal/nextcloud/thema/hintergrund.svg"
pruef $([ "$(occ config:app:get theming primary_color)" = '#7a52ff' ] && [ "$(occ config:app:get theming backgroundMime)" = image/svg+xml ]; echo $?) "Neon-Werkstatt in Nextcloud weiter gesetzt"

echo "== Werkzeuge unter /werkzeuge/ und Seite Sonstiges (10.1, T39, T45)"
web familie.test /sonstiges/ > "$tmp/so"
ok=0; for nm in AudioTeppich CookieCollector EinhornBall 1x1-Trainer Erdkundig Kfz-Kosten Zählerstände; do grep -q "<strong>$nm</strong>" "$tmp/so" || { echo "  fehlt: $nm"; ok=1; }; done
pruef $ok "Sonstiges listet sieben Werkzeuge"
ok=0; for f in "$W"/*.html "$W"/proxy.php; do
	b=$(basename "$f"); [ "$b" = proxy.php ] && continue
	web familie.test "/werkzeuge/$b" > "$tmp/w"
	cmp -s "$tmp/w" "$f" || { echo "  abweichend: $b"; ok=1; }
done
pruef $ok "alle Werkzeuge byte-genau wie im Repository"
ok=0; for k in cookiecollector kfzkosten zaehlerstaende; do
	ct=$(web familie.test "/werkzeuge/$k.webmanifest" "-o /dev/null -w '%{content_type}'")
	png=$(web familie.test "/werkzeuge/symbole/$k-512.png" "-o /dev/null -w '%{http_code} %{content_type}'")
	echo "  $k: Manifest $ct, Symbol $png"
	[ "$ct" = application/manifest+json ] && [ "$png" = "200 image/png" ] || ok=1
done
pruef $ok "Manifeste als application/manifest+json, Symbole vorhanden"
web familie.test /werkzeuge/Kfz-Kosten.html "-D - -o /dev/null" > "$tmp/h"
pruef $(grep -qi "^content-security-policy:.*'unsafe-eval'" "$tmp/h"; echo $?) "eigene CSP unter /werkzeuge/"

echo "== Etherpad (11, Abhängigkeiten)"
# Nur der aktive Stand; der vorige bleibt für die Rücknahme daneben liegen.
p1=$(innen "sudo find -L /opt/familienwoelkchen-etherpad/aktuell -maxdepth 4 -path '*/src/package.json'" | head -n 1 | xargs -r -I{} "$V" ssh "$z" "sudo python3 -c \"import json; print(json.load(open('{}'))['version'])\"")
c=$(web pad.familie.test / "-o /dev/null -w '%{http_code}'")
echo "  Etherpad nach dem Update: $p1, pad.familie.test: $c"
pruef $(echo "$p1" | grep -q '3.3.25' && [ "$c" = 200 ]; echo $?) "Etherpad 3.3.25 läuft unter pad.familie.test"

echo "== Lückenabgleich der Pakete gegen osv.dev"
br job.starten '{"art":"lueckenabgleich"}' > /dev/null
echo "  Auftrag: $(job_warten lueckenabgleich 900)"
python3 -c "
import json
try:
    e = json.load(open('$tmp/job'))
except Exception:
    e = {}
for t in (e.get('treffer') or e.get('befunde') or [])[:12]:
    print('  Treffer:', json.dumps(t, ensure_ascii=False)[:200])
print('  Ergebnis:', json.dumps({k: v for k, v in e.items() if k not in ('treffer', 'befunde')}, ensure_ascii=False)[:300])
"

a=$(ausfall_seit "$t0"); echo "  DIENST_AUSGEFALLEN seit Beginn des Updates: ${a:-keine}"
pruef $([ -z "$a" ]; echo $?) "keine Ausfallmeldung während des Updates"
apparmor_pruefen "nach dem Update auf v1.6"

echo
echo "Abnahme v1.6: $anzahl Prüfungen, $fails Fehler"
[ $fails = 0 ]
