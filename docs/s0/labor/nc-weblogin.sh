#!/bin/sh
# Browser-Anmeldung per curl (Formular mit requesttoken); gibt die Zielseite nach dem Login aus.
# Aufruf: nc-weblogin.sh BENUTZER PASSWORT COOKIEDATEI
set -eu
B=https://cloud.labor.test; u=$1; p=$2; jar=$3; rm -f "$jar"
tok=$(curl -sk -c "$jar" -b "$jar" "$B/login" | grep -o 'data-requesttoken="[^"]*"' | head -1 | cut -d'"' -f2)
curl -sk -c "$jar" -b "$jar" -o /dev/null -w "%{http_code} %{redirect_url}\n" \
  --data-urlencode "user=$u" --data-urlencode "password=$p" --data-urlencode "requesttoken=$tok" \
  -H "Origin: $B" --data-urlencode "timezone=Europe/Berlin" "$B/login"
