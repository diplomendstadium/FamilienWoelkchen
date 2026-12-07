#!/bin/sh
# Ruft während eines Updates alle zwei Sekunden die Adminadresse ab und
# protokolliert Statuscode und Art der Antwort (nur Labor, Infrastruktur-VM).
# Aufruf: beobachten.sh CA AUSGABE
ca=$1; aus=$2; : > "$aus"
while :; do
	rm -f /tmp/beob.html
	c=$(curl -s -m 5 -o /tmp/beob.html -w '%{http_code}' --cacert "$ca" --resolve admin.familie.test:443:198.51.100.10 https://admin.familie.test/anmelden)
	art=sonst
	grep -q 'FamilienWölkchen wird gewartet' /tmp/beob.html 2>/dev/null && art=wartung
	grep -q 'gerade nicht erreichbar' /tmp/beob.html 2>/dev/null && art=kurzhinweis
	grep -qi 'type="password"' /tmp/beob.html 2>/dev/null && art=anmeldung
	ver=-; [ $art = wartung ] && grep -Eo 'v[0-9]+\.[0-9]+' /tmp/beob.html | head -1 | grep -q . && ver=version
	schritt=$(sed -n 's/.*Schritt \([0-9]* von [0-9]*\).*/\1/p' /tmp/beob.html 2>/dev/null | head -1 | tr ' ' '_')
	echo "$(date +%s) $c $art $ver ${schritt:--}" >> "$aus"
	sleep 2
done
