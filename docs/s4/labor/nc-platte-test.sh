#!/bin/sh
# S4-Labor A3/A4: Schreibsperre (D1) per Caddy, parallele Uploads gegen ein volles Volume.
# Läuft in der VM nach nc-rollen-links-test.py (Konto anna besteht).
set -u
B=http://localhost; D=/srv/nextcloud/daten
ok(){ printf 'ok      %s\n' "$1"; }; bad(){ printf 'FEHLER  %s (%s)\n' "$1" "$2"; F=$((F+1)); }; F=0
erw(){ case " $3 " in *" $2 "*) ok "$1 → $2";; *) bad "$1" "erwartet $3, erhalten $2";; esac; }
frei(){ df -B1 --output=avail "$1" | tail -1; }
T=$(occ user:auth-tokens:add -n anna </dev/null 2>/dev/null | grep -o '[A-Za-z0-9]\{40,\}' | head -1)
dav(){ curl -s -o /dev/null -w '%{http_code}' -H "Content-Type: application/octet-stream" -u "anna:$T" "$@"; }
for f in sperre.bin x.bin vor-sperre.bin nach-sperre.bin form.bin bin64.bin einzel.bin; do dav -X DELETE $B/remote.php/dav/files/anna/$f >/dev/null; done
sudo -u www-data find $D/anna/files -mindepth 1 -maxdepth 1 -name 'gross*' -delete; occ files:scan anna >/dev/null 2>&1

# --- A3: Schreibsperre --------------------------------------------------------
SP=/etc/caddy/nextcloud-sperre.caddy
grep -q nextcloud-sperre /etc/caddy/Caddyfile || sudo sed -i 's#^\troot \* /var/www/nextcloud#\timport '"$SP"'\n&#' /etc/caddy/Caddyfile
echo '# keine Sperre' | sudo tee $SP >/dev/null; sudo systemctl restart caddy
head -c 1M /dev/urandom > /tmp/m1
erw "PUT ohne Sperre" "$(dav -T /tmp/m1 $B/remote.php/dav/files/anna/vor-sperre.bin)" "201 204"
sudo tee $SP >/dev/null <<'U'
@fw_schreibsperre {
	path /remote.php/* /public.php/* /index.php/apps/notes/* /apps/notes/* /index.php/apps/files/ajax/upload.php
	not method GET HEAD OPTIONS PROPFIND REPORT SEARCH DELETE
}
header @fw_schreibsperre Retry-After 600
respond @fw_schreibsperre "<?xml version=\"1.0\" encoding=\"utf-8\"?><d:error xmlns:d=\"DAV:\" xmlns:s=\"http://sabredav.org/ns\"><s:exception>Sabre\\DAV\\Exception\\InsufficientStorage</s:exception><s:message>Speicherschutz aktiv: Hochladen ist vorübergehend gesperrt.</s:message></d:error>" 507
U
sudo systemctl restart caddy
erw "PUT bei Sperre" "$(dav -T /tmp/m1 $B/remote.php/dav/files/anna/sperre.bin)" 507
erw "MKCOL bei Sperre" "$(dav -X MKCOL $B/remote.php/dav/files/anna/neu)" 507
erw "MOVE bei Sperre" "$(dav -X MOVE -H "Destination: $B/remote.php/dav/files/anna/x.bin" $B/remote.php/dav/files/anna/vor-sperre.bin)" 507
erw "DELETE bei Sperre (gibt Platz frei)" "$(dav -X DELETE $B/remote.php/dav/files/anna/nach-sperre.bin)" "204 404"
erw "Chunk-Upload (MKCOL uploads) bei Sperre" "$(dav -X MKCOL $B/remote.php/dav/uploads/anna/web-123)" 507
erw "GET bei Sperre" "$(dav $B/remote.php/dav/files/anna/vor-sperre.bin)" 200
erw "PROPFIND bei Sperre" "$(dav -X PROPFIND -H 'Depth: 1' $B/remote.php/dav/files/anna/)" 207
erw "Anmeldeseite bei Sperre" "$(curl -s -o /dev/null -w '%{http_code}' $B/login)" 200
erw "Status bei Sperre" "$(curl -s -o /dev/null -w '%{http_code}' $B/status.php)" 200
erw "Datei nicht angelegt" "$(sudo test -e $D/anna/files/sperre.bin && echo ja || echo nein)" nein
echo '# keine Sperre' | sudo tee $SP >/dev/null; sudo systemctl restart caddy
erw "PUT nach Aufheben" "$(dav -T /tmp/m1 $B/remote.php/dav/files/anna/nach-sperre.bin)" "201 204"

# --- Grenze für Formular-/JSON-Bodies (RAM-Schutz) ---------------------------
head -c 64M /dev/zero > /tmp/f64
c=$(curl -s -o /dev/null -w '%{http_code}' -u "anna:$T" -X PUT -H 'Content-Type: application/x-www-form-urlencoded' --data-binary @/tmp/f64 $B/remote.php/dav/files/anna/form.bin)
erw "PUT 64 MiB als Formular" "$c" 413
c=$(curl -s -o /dev/null -w '%{http_code}' -u "anna:$T" -X POST -H 'Content-Type: application/json' --data-binary @/tmp/f64 $B/ocs/v2.php/cloud/user)
erw "POST 64 MiB als JSON" "$c" 413
c=$(curl -s -o /dev/null -w '%{http_code}' -u "anna:$T" -X PUT -H 'Content-Type: application/octet-stream' --data-binary @/tmp/f64 $B/remote.php/dav/files/anna/bin64.bin)
erw "PUT 64 MiB als Binärdaten" "$c" "201 204"

# --- A4: parallele Uploads gegen ein volles Volume ----------------------------
h0=$(frei /var/lib); v0=$(frei /srv/nextcloud)
echo "        Volume frei vorher: $((v0/1048576)) MiB, Host frei: $((h0/1048576)) MiB"
head -c 400M /dev/urandom > /tmp/g400
n=$(( v0 / 419430400 + 3 ))
for i in $(seq 1 $n); do (dav -T /tmp/g400 $B/remote.php/dav/files/anna/gross$i.bin > /tmp/up$i) & done; wait
ok_n=0; fremd=0; for i in $(seq 1 $n); do c=$(cat /tmp/up$i); echo "        Upload $i: $c"
  case $c in 201) ok_n=$((ok_n+1));; 400|500|507) ;; *) fremd=$((fremd+1));; esac; done
erw "$n parallele Uploads à 400 MiB: nur 201 oder Fehler (angenommen: $ok_n)" "$fremd" 0
h1=$(frei /var/lib); d=$(( (h0 - h1) / 1048576 )); [ ${d#-} -lt 64 ] && ok "Host frei unverändert (Δ $d MiB)" || bad "Host frei" "Δ $d MiB"
rest=$(sudo find $D -name '*.part' -o -path '*/uploads/*' -type f | wc -l); erw "keine .part-/Chunk-Reste" "$rest" 0
tmp=$(sudo find /srv/nextcloud/tmp /tmp -maxdepth 1 -name 'php*' -newer /tmp/g400 -type f 2>/dev/null | wc -l); erw "keine PHP-Temp-Reste" "$tmp" 0
g=$(sudo -u www-data find $D/anna/files -name 'gross*' -size +399M | wc -l); erw "angenommene Dateien vollständig" "$g" "$ok_n"
# Seriell auffüllen: Nextclouds Vorabprüfung lehnt ohne Wettlauf mit 507 ab
voll=0; for i in $(seq 1 $n); do c=$(dav -T /tmp/g400 $B/remote.php/dav/files/anna/seriell$i.bin); [ "$c" = 507 ] && { voll=1; break; }; done
erw "serielles Auffüllen endet mit 507" "$voll" 1
# Chunked Upload v2 bei vollem Volume
erw "Chunk-Upload: MKCOL" "$(dav -X MKCOL -H "Destination: $B/remote.php/dav/files/anna/chunk.bin" $B/remote.php/dav/uploads/anna/c1)" 201
c=0; for k in 1 2 3; do r=$(dav -T /tmp/g400 -H "Destination: $B/remote.php/dav/files/anna/chunk.bin" -H "OC-Total-Length: 1258291200" $B/remote.php/dav/uploads/anna/c1/0000$k); [ "$r" = 507 ] && c=$((c+1)); done
[ $c -ge 1 ] && ok "Chunk-Upload bei vollem Volume → 507" || bad "Chunk-Upload" "keine 507"
dav -X DELETE $B/remote.php/dav/uploads/anna/c1 >/dev/null
erw "Lesen bei vollem Volume" "$(dav $B/remote.php/dav/files/anna/nach-sperre.bin)" 200
for i in $(seq 1 $n); do dav -X DELETE $B/remote.php/dav/files/anna/gross$i.bin >/dev/null; dav -X DELETE $B/remote.php/dav/files/anna/seriell$i.bin >/dev/null; done
v2=$(frei /srv/nextcloud); [ $((v0 - v2)) -lt 67108864 ] && ok "Löschen gibt Volume wieder frei" || bad "Löschen" "$(( (v0-v2)/1048576 )) MiB fehlen"
echo "FEHLER insgesamt: $F"
