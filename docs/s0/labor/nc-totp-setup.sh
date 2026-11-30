#!/bin/sh
# TOTP-Einrichtung im Anmeldeablauf per curl (Labor). Aufruf: nc-totp-setup.sh COOKIEDATEI
# Gibt das TOTP-Geheimnis aus (nur Labor-VM).
set -eu
B=https://cloud.labor.test; j=$1
rt=$(curl -sk -b "$j" -c "$j" $B/index.php/login/setupchallenge/totp | grep -o 'data-requesttoken="[^"]*"' | head -1 | cut -d'"' -f2)
sec=$(curl -sk -b "$j" -c "$j" -H "requesttoken: $rt" -H "Origin: $B" -d state=1 $B/index.php/apps/twofactor_totp/settings/enable | python3 -c 'import json,sys; print(json.load(sys.stdin)["secret"])')
code=$(python3 -I /usr/local/bin/totp.py "$sec")
curl -sk -b "$j" -c "$j" -H "requesttoken: $rt" -H "Origin: $B" -d state=2 -d code=$code $B/index.php/apps/twofactor_totp/settings/enable >/dev/null
curl -sk -b "$j" -c "$j" -o /dev/null -w "Abschluss: %{http_code} %{redirect_url}\n" --data-urlencode requesttoken=$rt $B/index.php/login/setupchallenge/totp
echo "$sec"
