# v2.10-Labor: Mixer, Postquanten, Dienstüberwachung

Skripte für den Nachweis der Version v2.10 (PROZESS.md 22.3, 26.3). **Kein Produktcode,
nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds (SPEC.md 5.7). Netz-VM und
Hilfsfunktionen wie im [v2.9-Labor](../../v2.9/labor/README.md).

```sh
R=~/.cache/fw-labor
UPDATE_FROM=v2.9 docs/s1/labor/testbuild.sh v2.10 $R/v210/freigabe-v2.10
docs/v2.10/labor/abnahme.sh $R/v210/freigabe-v2.10        # alles, oder einzelne Teile
```

`v210-ziel` ist eine Kopie der VM mit allen Komponenten aus der v2.9-Abnahme. `v14-anb` bildet
einen kommerziellen VPN-Anbieter nach. `verkehr.py` sendet aus zwei VPN-Geräten Verkehr mit den
Merkmalen eines iPhones und eines Windows-Rechners und wertet den Mitschnitt beim Anbieter aus.
`tls.sh` misst den Schlüsseltausch je Port mit hybridem und mit klassischem Client.

| Teil | Nachweis |
|---|---|
| a | Bestand auf v2.9; Mitschnitt zeigt, dass der Anbieter die Geräte dort unterscheiden kann |
| u | Update mit 7 GiB frei; Geräte unverändert, früherer Fehlschlag erledigt, altes Archiv lesbar |
| x | Mitschnitt nach dem Update: eine Adresse, eine TTL, keine Zeitstempel, keine Geräteports |
| q | Schlüsseltausch aller Dienste, neues VPN-Gerät mit Zusatzschlüssel, Selbsttest, Etherpad |
| d | Angehaltene Verwaltungsbereiche starten von selbst; was nicht oben bleibt, wird gemeldet |
| n | Hybrider Sicherungsschlüssel, Vollbackup, neue VM mit frischer Installation |
| e | Ein Restore-Befehl, danach alle Geräte ohne Änderung |
| b | Selbsttest, Integritätsprüfung, AppArmor |

Ergebnis: [abnahme-ergebnis.txt](abnahme-ergebnis.txt); Test der veröffentlichten Dateien:
[abnahme-veroeffentlicht.txt](abnahme-veroeffentlicht.txt).
