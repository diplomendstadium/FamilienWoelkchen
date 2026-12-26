#!/bin/sh
# v2.8-Abnahme: Updates mit knapper Platte (kein Produktcode, nichts wird
# veröffentlicht). Aufbau und Teile: docs/v2.8/labor/README.md.
# Aufruf: abnahme.sh FREIGABE_V2.7 FREIGABE_V2.8 FREIGABE_V2.9
set -u
labor=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
kopf=$(mktemp); r27=$1; r28=$2; r29=$3
# Hilfsfunktionen des v2.7-Skripts bis vor seine Teile.
sed -n '/^set -u$/,/^for t in /p' "$labor/../../v2.7/labor/abnahme.sh" | sed '$d' | sed "s|^here=.*|here=$labor/../../v2.7/labor|" > "$kopf"
set -- - "$r28"; . "$kopf"; rm -f "$kopf"

frei() { innen 'df -B1M --output=avail /var/lib | tail -1' | tr -d ' '; }
fuellen() { innen "sudo rm -f /var/fuell; f=\$(df -B1M --output=avail /var/lib | tail -1); sudo fallocate -l \$((f-$1))M /var/fuell"; echo "  frei: $(frei) MiB"; }
reserviert() { innen 'sudo python3 -I -c "
import sqlite3; d=sqlite3.connect(\"file:/var/lib/familienwoelkchen-betrieb/betrieb.db?mode=ro\",uri=True); print(d.execute(\"select count(*) from reservation\").fetchone()[0])"'; }
pids() { innen 'for d in admin mail vpn; do systemctl show -p MainPID --value familienwoelkchen-verwaltung@$d.service; done' | tr '\n' ' '; }
wecken() { for d in admin mail vpn; do web $d.familie.test / -o /dev/null; done; }
aktualisieren() {
	timeout 900 "$V" ssh "$z" "sudo script -qefc 'familienwoelkchen update' /dev/null" > "$tmp/u" 2>&1
	sed 's/\x1b\[[0-9;]*[A-Za-z]//g' "$tmp/u" | tr '\r' '\n' | grep -aE '^(FamilienWölkchen|Debian-Updates|Auftrag )' | tee "$tmp/e" | sed 's/^/  | /'
}
umgebung() {
	ca lernen tor xmpp
	innen 'sudo sh -c "cat > /etc/familienwoelkchen/testlabor.json"' < "$W/testlabor.json"
	innen 'sudo sh -c "systemctl stop caddy; rm -rf /var/lib/caddy/.local/share/caddy/certificates /var/lib/caddy/.local/share/caddy/acme; systemctl start caddy; systemctl reset-failed"'
	bis 180 'web familie.test / | grep -q Willkommen'
	innen 'sudo systemctl restart familienwoelkchen-xmpp-zertifikate.service 2>/dev/null; true'; ruhig 200
}

umgebung; bestand > "$W/bestand"; dienste_laufend > "$W/dienste"
echo "Ausgang: $(version), Bestand $(cat "$W/bestand"), $(wc -l < "$W/dienste") Dienste"

echo "== a: Vorfall und Ausweg"
freigaben v2.7 "$r27"; fuellen 7168; aktualisieren
pruef $(grep -q 'offen' "$tmp/e" && [ "$(version)" = v2.6 ]; echo $?) "Gegenprobe: v2.6 → v2.7 bleibt mit 7 GiB offen, wie auf dem echten Server"
freigaben v2.8 "$r28"
# Zwei Stunden später: Die Reservierung des Fehlversuchs ist verfallen.
innen 'sudo python3 -I -c "
import sqlite3; d=sqlite3.connect(\"/var/lib/familienwoelkchen-betrieb/betrieb.db\"); d.execute(\"update reservation set expires_at=1\"); d.commit()"'
fuellen 7168
innen "sudo systemd-run --unit=fw-tief --collect sh -c 'm=999999; while :; do f=\$(df -B1M --output=avail /var/lib | tail -1); [ \$f -lt \$m ] && m=\$f && echo \$m > /run/fw-tief; sleep 0.3; done' >/dev/null 2>&1"
t0=$(date +%s); aktualisieren; echo "  Dauer: $(($(date +%s) - t0)) s"
innen 'sudo systemctl stop fw-tief'; echo "  tiefster Stand während des Updates: $(innen 'cat /run/fw-tief') MiB"
ruhig; b=$(bestand); d=$(dienste); echo "  Bestand $b, nicht aktiv: ${d:-keine}"
pruef $([ "$(version)" = v2.8 ] && [ "$b" = "$(cat "$W/bestand")" ] && [ -z "$d" ]; echo $?) "v2.8 gelingt danach mit denselben 7 GiB, Bestand und Dienste vollständig"

echo "== b: zu wenig Platz"
freigaben v2.9 "$r29"; fuellen 5632; wecken; p=$(pids); aktualisieren
pruef $(grep -q 'zurückgestellt (v2.9): nicht genug freier Platz, frei .* GB, nötig .* GB' "$tmp/e" && [ "$(pids)" = "$p" ]; echo $?) "zurückgestellt mit Zahlen, kein Dienst neu gestartet"
pruef $(grep -q '^Debian-Updates: \(keine\|installiert\)' "$tmp/e" && [ "$(reserviert)" = 0 ]; echo $?) "Debian-Updates desselben Laufs geprüft, keine Reservierung übrig"

echo "== c: neue Version lehnt bei der Vorprüfung ab"
fuellen 7168; wecken; p=$(pids)
innen 'sudo cp -p /etc/familienwoelkchen/testlabor.json /root/testlabor.gut'
innen "sudo python3 -I /home/labor/profil-setzen.py oeffentliche_netze '[\"203.0.113.0/24\"]'"
aktualisieren
innen 'sudo cp -p /root/testlabor.gut /etc/familienwoelkchen/testlabor.json'
pruef $(grep -q 'zurückgestellt (v2.9): Vorprüfung der neuen Version nicht bestanden – Öffentliche IPv4' "$tmp/e" && [ "$(pids)" = "$p" ]; echo $?) "zurückgestellt mit Befund, kein Dienst neu gestartet"
pruef $(! innen 'ls /opt/familienwoelkchen' | grep -q v2.9; echo $?) "Programm der neuen Version wieder entfernt"

echo "== d: Installer im Update getötet, Platte dabei knapp"
fuellen 7168
innen "sudo systemd-run --unit=fw-toeten --collect sh -c 'until grep -q unvollst /var/lib/familienwoelkchen/installation.json && pgrep -f \"[v]2.9/bin/familienwoelkchen install\"; do sleep 0.2; done; sleep 3; f=\$(df -B1M --output=avail /var/lib | tail -1); fallocate -l \$((f-4300))M /var/fuell2; pkill -KILL -f \"[v]2.9/bin/familienwoelkchen install\"; echo getoetet > /run/fw-toeten' >/dev/null 2>&1"
aktualisieren; echo "  $(innen 'cat /run/fw-toeten'), frei: $(frei) MiB"
ruhig; b=$(bestand); wecken; d=$(dienste); echo "  Version $(version), Bestand $b, nicht aktiv: ${d:-keine}"
pruef $(grep -q 'auf den vorherigen Stand zurückgenommen (v2.9)' "$tmp/e" && [ "$(version)" = v2.8 ] && [ "$b" = "$(cat "$W/bestand")" ] && [ -z "$d" ]; echo $?) "unter 4,5 GiB vollständig zurückgenommen, Bestand und Dienste wie vorher"
pruef $([ "$(reserviert)" = 0 ]; echo $?) "keine Reservierung übrig"
innen 'sudo rm -f /var/fuell2'

echo "== e: dasselbe Update danach"
fuellen 7168; aktualisieren; ruhig; b=$(bestand); d=$(dienste); echo "  Bestand $b, nicht aktiv: ${d:-keine}"
pruef $([ "$(version)" = v2.9 ] && [ "$b" = "$(cat "$W/bestand")" ] && [ -z "$d" ]; echo $?) "Updater von v2.8 aktualisiert mit 7 GiB"
betrieb_pruefen "nach allen Updates"
echo
echo "Abnahme v2.8: $anzahl Prüfungen, $fails Fehler"
[ $fails = 0 ]
