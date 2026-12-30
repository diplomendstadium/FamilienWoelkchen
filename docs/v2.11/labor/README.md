# v2.11-Labor: Reaktionen im Chat, Matrix als Standard

Skripte für den Nachweis der Version v2.11 (PROZESS.md 22.3, 26.3). **Kein Produktcode,
nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds (SPEC.md 5.7). Netz-VM und
Hilfsfunktionen wie im [v2.10-Labor](../../v2.10/labor/README.md).

```sh
R=~/.cache/fw-labor
UPDATE_FROM=v2.10 docs/s1/labor/testbuild.sh v2.11 $R/v211/freigabe-v2.11
docs/v2.11/labor/abnahme.sh $R/v211/freigabe-v2.11        # alles, oder einzelne Teile
docs/v2.11/labor/bilder.sh docs/bilder                    # README-Bilder, zwischen n und e
docs/v2.11/labor/abnahme.sh $R/v211/freigabe-v2.11 kib    # knappe Platte, Neuinstallation unter Druck
```

`v211-ziel` ist eine Kopie der VM mit allen Komponenten aus der v2.10-Abnahme.
`v211-knapp` ist eine zweite Kopie davon für Teil k; sie muss vorher laufen,
`v211-ziel` und `v211-neu` dürfen es dabei nicht.
`reaktionen.py` meldet zwei Konten an und tauscht dieselben Nachrichten aus wie
Conversations; geprüft wird damit das Verhalten des Servers, nicht die App selbst.

| Teil | Nachweis |
|---|---|
| a | Bestand auf v2.10: kein Erscheinungsbild gewählt, Gruppen vergeben keine Nachrichten-IDs |
| u | Update ohne Bestätigung; Dienste, Geräte und Daten unverändert |
| r | Raum meldet `urn:xmpp:sid:0` und kein Archiv; eine ID je Nachricht, gefälschte entfernt; Reaktion setzen und zurücknehmen in der Gruppe, im Einzelchat und an ein abgemeldetes Gerät; Verlauf mit derselben ID |
| m | Matrix ohne Wahl überall und in Nextcloud, Regen auf allen Seiten, Anmeldeseite ohne Skript; eigene Wahl bleibt |
| n | Vollbackup, neue VM mit frischer Installation |
| e | Ein Restore-Befehl, danach alle Geräte ohne Änderung, Reaktionen gehen weiter |
| b | Selbsttest, Integritätsprüfung, AppArmor |
| k | Updates mit knapper Platte: Ablehnung unter dem Mindestplatz, vollständige Rücknahme nach einem Abbruch mitten im Update, Erfolg mit 7 GiB |
| i | Frische Installation aller Komponenten, während der Jobausführer alle zwei Sekunden startet |

Für die Bilder muss die Anbieter-VM aus dem v1.4-Labor laufen (`v14-anb`). Danach sind sie
auf 256 Farben verkleinert und die Bilder des Adminbereichs unter den drei Anzeigen
abgeschnitten.

Ergebnis: [abnahme-ergebnis.txt](abnahme-ergebnis.txt); Test der veröffentlichten Dateien:
[abnahme-veroeffentlicht.txt](abnahme-veroeffentlicht.txt).
