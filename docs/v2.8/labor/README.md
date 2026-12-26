# v2.8-Labor: Updates mit knapper Platte

Skripte für den Nachweis der Version v2.8 (PROZESS.md 22.3, 26.3). **Kein Produktcode,
nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds (SPEC.md 5.7). Aufbau und
Hilfsfunktionen wie im [v2.7-Labor](../../v2.7/labor/README.md).

```sh
R=~/.cache/fw-labor
UPDATE_FROM=v2.6 docs/s1/labor/testbuild.sh v2.8 $R/v28/freigabe-v2.8
UPDATE_FROM=v2.8 docs/s1/labor/testbuild.sh v2.9 $R/v28/freigabe-v2.9   # nur Ziel für den Updater von v2.8
FW_LABOR_ZIEL=v28-ziel docs/v2.8/labor/abnahme.sh $R/v27/freigabe-v2.7 $R/v28/freigabe-v2.8 $R/v28/freigabe-v2.9
```

`v28-ziel` ist eine Kopie der VM aus der v2.6-Abnahme. Die frische Installation prüft Teil i
des v2.7-Skripts mit den Dateien von v2.8.

| Teil | Nachweis |
|---|---|
| a | Vorfall: v2.6 mit 7 GiB frei, Update auf v2.7 bleibt offen; danach gelingt v2.8 mit demselben Platz |
| b | Updater von v2.8, 5,5 GiB frei: zurückgestellt mit Zahlen, kein Dienst neu gestartet |
| c | Updater von v2.8, neue Version lehnt bei der Vorprüfung ab: zurückgestellt mit Befund, kein Dienst neu gestartet |
| d | Installer mitten im Update getötet, dabei nur noch 4,2 GiB frei: vollständig zurückgenommen, Bestand und Dienste wie vorher, keine Reservierung übrig |
| e | Danach gelingt dasselbe Update mit 7 GiB; Selbsttest, Integritätsprüfung, AppArmor |
