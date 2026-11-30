#!/bin/sh
# S0-Nachweis Erstwechsel (läuft in der Labor-VM). Erwartung je Zeile in Klammern.
set -u
B=https://cloud.labor.test; I=Initial-Passwort-Berta-2026; N=Berta-Eigenes-Passwort-2026-x
occ user:delete berta >/dev/null 2>&1
OC_PASS=$I occ user:add --password-from-env berta >/dev/null
occ user:setting berta fw_erstwechsel required 1
T=$(occ user:auth-tokens:add berta </dev/null 2>/dev/null | tail -1)
c(){ curl -sk -o /dev/null -w "%{http_code} %{redirect_url}" "$@"; }
echo "1 App-Token, WebDAV PROPFIND (403):          $(c -u berta:$T -X PROPFIND $B/remote.php/dav/files/berta/)"
echo "2 App-Token, CalDAV (403):                   $(c -u berta:$T -X PROPFIND $B/remote.php/dav/calendars/berta/)"
echo "3 App-Token, OCS cloud/user (403):           $(c -u berta:$T -H 'OCS-APIRequest: true' "$B/ocs/v2.php/cloud/user?format=json")"
echo "4 App-Token, OCS Linkfreigabe anlegen (403): $(c -u berta:$T -H 'OCS-APIRequest: true' -d path=/ -d shareType=3 $B/ocs/v2.php/apps/files_sharing/api/v1/shares)"
echo "5 App-Token, neues App-Passwort (403):       $(c -u berta:$T -H 'OCS-APIRequest: true' $B/ocs/v2.php/core/getapppassword)"
echo "6 App-Token, OCS v1 (statuscode 997/403):    $(curl -sk -u berta:$T -H "OCS-APIRequest: true" "$B/ocs/v1.php/cloud/user?format=json" | grep -o "\"statuscode\":[0-9]*")"
echo "7 Web-Login (303 setupchallenge):            $(nc-weblogin.sh berta $I /tmp/jb)"
echo "8 Seite setupchallenge (303 -> Wechsel):     $(c -b /tmp/jb -H 'Accept: text/html' $B/index.php/login/setupchallenge)"
echo "9 Seite Dateien (303 -> 2FA oder Wechsel):   $(c -b /tmp/jb -H 'Accept: text/html' $B/index.php/apps/files/)"
echo "10 Login-Flow v2 Grant (303 -> Wechsel):     $(c -b /tmp/jb -H 'Accept: text/html' "$B/index.php/login/v2/grant?stateToken=x")"
echo "11 Wechselseite (200):                       $(c -b /tmp/jb $B/index.php/apps/fw_erstwechsel/)"
rt=$(curl -sk -b /tmp/jb $B/index.php/apps/fw_erstwechsel/ | grep -o 'name="requesttoken" value="[^"]*"' | cut -d'"' -f4)
echo "12 Wechsel mit 19 Zeichen (200, Fehler):     $(curl -sk -b /tmp/jb -c /tmp/jb --data-urlencode requesttoken=$rt --data-urlencode alt=$I --data-urlencode neu=Zu-kurzes-Pw-19-xx $B/index.php/apps/fw_erstwechsel/ | grep -o 'class="warning">[^<]*')"
echo "13 Wechsel ohne requesttoken (412):          $(c -b /tmp/jb --data-urlencode alt=$I --data-urlencode neu=$N $B/index.php/apps/fw_erstwechsel/)"
echo "14 Wechsel korrekt (303 -> selectchallenge): $(c -b /tmp/jb -c /tmp/jb --data-urlencode requesttoken=$rt --data-urlencode alt=$I --data-urlencode neu=$N $B/index.php/apps/fw_erstwechsel/)"
echo "15 Sperrkennzeichen danach (leer):           $(occ user:setting berta fw_erstwechsel required 2>&1 | head -1)"
echo "16 Seite setupchallenge danach (200):        $(c -b /tmp/jb -H 'Accept: text/html' $B/index.php/login/setupchallenge)"
echo "17 App-Token WebDAV danach (207):            $(c -u berta:$T -X PROPFIND $B/remote.php/dav/files/berta/)"
echo "18 Altes Passwort Web-Login (303 login?):    $(nc-weblogin.sh berta $I /tmp/jc)"
echo "19 Neues Passwort Web-Login (303 setup):    $(nc-weblogin.sh berta $N /tmp/jd)"
echo "20 Konto ohne Kennzeichen, WebDAV (207):    $(c -u anna:$(cat /home/labor/anna-token) -X PROPFIND $B/remote.php/dav/files/anna/)"
