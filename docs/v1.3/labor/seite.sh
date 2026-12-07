#!/bin/sh
# Protokolliert jede Sekunde, ob die Wartungsseite für Caddy vorliegt, mit
# Schritt und Zahl der Versionsangaben (nur Labor, root auf dem Ziel).
f=/run/familienwoelkchen-wartung/index.html
while :; do
	if [ -f "$f" ]; then
		s=$(grep -o 'Schritt [0-9]* von [0-9]*' "$f" | head -1 | tr ' ' _)
		echo "$(date +%s) da ${s:-Neustart} $(grep -c 'v[0-9][0-9]*\.[0-9]' "$f")"
	else
		echo "$(date +%s) fehlt"
	fi >> /root/seite.txt
	sleep 1
done
