# v2.6-Labor: Abnahme in lokalen VMs

Skripte für den Nachweis der Version v2.6 (PROZESS.md 22.3, 26.3). **Kein Produktcode,
nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds; nichts wird veröffentlicht
(SPEC.md 5.7). Aufbau und Infrastruktur-VM wie im [S1-Labor](../../s1/labor/README.md).

Ausgangsstand ist eine Kopie der VM aus der v2.4-Abnahme (Stand „nach-b“: v2.4 mit allen
damaligen Komponenten samt Nextcloud und Bestand). Die Karte liegt auf dem Laborserver
neben der Freigabe v2.6, wie später bei GitHub.

```sh
R=~/.cache/fw-labor
docs/s1/labor/vm.sh start s1-netz 1024 2240 8 198.51.100.2 198.51.100.3
mkdir -p $R/vm/v26-ziel && cp $R/vm/v25-ziel/disk.qcow2 $R/vm/v25-ziel/seed.iso $R/vm/v26-ziel/
qemu-img snapshot -a nach-b $R/vm/v26-ziel/disk.qcow2
docs/s1/labor/vm.sh start v26-ziel 4096 2286 32 198.51.100.10
UPDATE_FROM=v2.5 docs/s1/labor/testbuild.sh v2.6 $R/v26/freigabe-v2.6
npm install --prefix $R/browser puppeteer-core   # steuert das installierte Chromium
FW_PUPPETEER=$R/browser docs/v2.6/labor/abnahme.sh $R/v25/freigabe-v2.5 $R/v26/freigabe-v2.6 vuwna
```

Teil d braucht wieder den Ausgangsstand: VM anhalten, `qemu-img snapshot -a nach-b`, VM
starten und `abnahme.sh … vd` aufrufen.

| Teil | Nachweis |
|---|---|
| v | Laborprofil und Zertifikate passen zur neu gestarteten Labor-CA; Update v2.4 → v2.5 |
| u | Update v2.5 → v2.6 ohne DNS-Eintrag `gps`: GPS bleibt aus, der Grund steht im Adminbereich, Bestand und Dienste unverändert |
| w | GPS im Betrieb gewählt: Karte geladen und geprüft, Rechte, erster Zugang über `account-reset gps`, Meldungen im Format von OwnTracks über HTTPS, Verlauf, Freigabelinks, Karte in Chromium |
| n | nach einem Neustart des Servers laufen Empfang und Freigabelink weiter |
| a | GPS abgewählt: Daten, Karte und Zugang gelöscht |
| d | Update v2.5 → v2.6 mit DNS-Eintrag: GPS schaltet sich ein und lädt die Karte im Hintergrund; Etherpad 3.4.0 mit den Pads von vorher |
| i | frische Installation mit `--komponenten lernspiele,gps` auf einer leeren VM (`FW_LABOR_ZIEL=v26-neu`): Startpasswort für gps, Karte im Hintergrund |

`gps-pruefen.py` läuft auf der Infrastruktur-VM und sendet Standorte wie die App.
