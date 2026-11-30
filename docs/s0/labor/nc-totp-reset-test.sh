#!/bin/sh
# S0-Nachweis: TOTP-Rücksetzung eines Familienkontos über occ (Labor-VM).
set -u
B=https://cloud.labor.test; P=Berta-Eigenes-Passwort-2026-x; j=/tmp/jr
c(){ curl -sk -o /dev/null -w "%{http_code} %{redirect_url}" "$@"; }
echo "1 Login mit Passwort:            $(nc-weblogin.sh berta $P $j)"
rt=$(curl -sk -b $j -c $j $B/index.php/login/challenge/totp | grep -o 'data-requesttoken="[^"]*"' | head -1 | cut -d'"' -f2)
sleep 31  # neues TOTP-Zeitfenster, Wiederverwendung des Einrichtungscodes vermeiden
echo "2 TOTP-Challenge:                $(c -b $j -c $j --data-urlencode requesttoken=$rt -d challenge=$(python3 -I /usr/local/bin/totp.py $(tail -1 /tmp/berta-totp)) $B/index.php/login/challenge/totp)"
AP=$(curl -sk -b $j -c $j -H "OCS-APIRequest: true" -H "requesttoken: $rt" "$B/ocs/v2.php/core/getapppassword?format=json" | python3 -c 'import json,sys; print(json.load(sys.stdin)["ocs"]["data"]["apppassword"])')
echo "3 App-Passwort WebDAV (207):     $(c -u berta:$AP -X PROPFIND $B/remote.php/dav/files/berta/)"
echo "4 Sitzung Dateien (200):         $(c -b $j $B/index.php/apps/files/)"
echo "   Tokens vorher:                $(sudo mariadb nextcloud -N -e 'SELECT COUNT(*) FROM oc_authtoken WHERE uid="berta"')"
occ twofactorauth:disable berta totp
for id in $(occ user:auth-tokens:list berta --output=json | python3 -c 'import json,sys; print(" ".join(str(t["id"]) for t in json.load(sys.stdin)))'); do occ user:auth-tokens:delete berta $id; done
echo "   Tokens nachher:               $(sudo mariadb nextcloud -N -e 'SELECT COUNT(*) FROM oc_authtoken WHERE uid="berta"')"
echo "5a App-Passwort WebDAV sofort:   $(c -u berta:$AP -X PROPFIND $B/remote.php/dav/files/berta/)"
echo "6a Alte Sitzung Dateien sofort:  $(c -b $j $B/index.php/apps/files/)"
sleep 21  # Token-Cache in PHP-FPM (APCu, TTL 10 s) laeuft ab
echo "5 App-Passwort WebDAV (401):     $(c -u berta:$AP -X PROPFIND $B/remote.php/dav/files/berta/)"
echo "6 Alte Sitzung Dateien (!=200):  $(c -b $j $B/index.php/apps/files/)"
echo "7 Neuer Login (setupchallenge):  $(nc-weblogin.sh berta $P /tmp/js)"
echo "8 Zustand:                       $(occ twofactorauth:state berta | head -1)"
