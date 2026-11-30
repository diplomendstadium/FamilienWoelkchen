#!/bin/sh
# Vollständige Anmeldung (Passwort + TOTP) per curl. Aufruf: nc-login-totp.sh BENUTZER PASSWORT GEHEIMNIS COOKIEDATEI
set -eu
B=https://cloud.labor.test; j=$4
nc-weblogin.sh "$1" "$2" "$j" >/dev/null
rt=$(curl -sk -b "$j" -c "$j" $B/index.php/login/challenge/totp | grep -o 'data-requesttoken="[^"]*"' | head -1 | cut -d'"' -f2)
curl -sk -b "$j" -c "$j" -o /dev/null -w "%{http_code} %{redirect_url}\n" --data-urlencode requesttoken=$rt \
  -d challenge=$(python3 -I /usr/local/bin/totp.py "$3") $B/index.php/login/challenge/totp
