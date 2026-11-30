#!/bin/sh
# S0-Nachweis Außenkontakte (Labor-VM): führt alle Hintergrundjobs erzwungen aus, ruft
# Admin-, Nutzer- und App-Seiten auf und listet danach DNS-Namen (unbound log-queries)
# und neue ausgehende Verbindungen von www-data (nftables-Log "NCOUT").
# Voraussetzung: Sitzungs-Cookie eines vollständig angemeldeten Admins in $1.
set -u
B=https://cloud.labor.test; j=$1
m="LABORMARKE-$(date +%s)"; logger "$m"; since=$(date "+%Y-%m-%d %H:%M:%S"); sleep 1
for id in $(occ background-job:list --limit=1000 --output=json | python3 -c 'import json,sys; print(" ".join(str(x["id"]) for x in json.load(sys.stdin)))'); do
  timeout 120 occ background-job:execute "$id" --force-execute >/dev/null 2>&1
done
sudo -u www-data php -f /var/www/nextcloud/cron.php
occ setupchecks >/dev/null 2>&1
rt=$(curl -sk -b "$j" "$B/index.php/apps/dashboard/" | grep -o 'data-requesttoken="[^"]*"' | head -1 | cut -d'"' -f2)
for p in index.php/apps/dashboard/ index.php/apps/files/ index.php/settings/admin/overview \
  index.php/settings/admin/server index.php/settings/admin/sharing index.php/settings/admin/security \
  index.php/settings/apps index.php/settings/apps/list index.php/settings/apps/categories \
  settings/setupcheck index.php/settings/user \
  "ocs/v2.php/apps/updatenotification/api/v1/applist/36.0.0?format=json" \
  "ocs/v2.php/apps/weather_status/api/v1/forecast?format=json" \
  "ocs/v2.php/apps/notifications/api/v2/notifications?format=json" \
  "ocs/v2.php/references/resolve?reference=https%3A%2F%2Fexample.org%2F&format=json" \
  "ocs/v2.php/apps/dashboard/api/v1/widgets?format=json" index.php/apps/photos/ index.php/apps/firstrunwizard/wizard; do
  curl -sk -b "$j" -H "requesttoken: $rt" -H "OCS-APIRequest: true" -o /dev/null -w "%{http_code} $p\n" "$B/$p"
done
curl -sk -b "$j" -H "requesttoken: $rt" -H "OCS-APIRequest: true" -o /dev/null -w "%{http_code} push-registrierung\n" \
  -d pushTokenHash=0000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000 \
  -d devicePublicKey=x -d proxyServer=https://push-notifications.nextcloud.com/ "$B/ocs/v2.php/apps/notifications/api/v2/push"
sleep 3
echo "=== DNS-Namen seit Marke (ohne lokale)"
sudo journalctl -u unbound --since "$since" --no-pager -o cat | awk '/info: 127.0.0.1/{print $4, $5}' | grep -vE "labor\.test|in-addr\.arpa" | sort | uniq -c | sort -rn
echo "=== ausgehende neue Verbindungen von www-data"
sudo journalctl -k --since "$since" --no-pager -o cat | grep -oE "NCOUT6? .*DST=[^ ]+ .*DPT=[0-9]+" | sed -E 's/.*(DST=[^ ]+).*(DPT=[0-9]+).*/\1 \2/' | sort | uniq -c
