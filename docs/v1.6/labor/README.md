# v1.6-Labor: Abnahme in lokalen VMs

Skript für den reproduzierbaren Nachweis der Version v1.6 (SPEC.md 22.3, 26.3).
**Kein Produktcode, nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds;
es wird nichts veröffentlicht (SPEC.md 5.7). Aufbau und Infrastruktur-VM wie im
[S1-Labor](../../s1/labor/README.md), Hilfsprogramme aus dem S3-, S6- und
[v1.5-Labor](../../v1.5/labor/README.md) (Testzone `zone-v15.sh`).

v1.6 ist ein kleines Update (Werkzeuge, Nextcloud-Hintergrund, Abhängigkeiten). Auf
Wunsch des Herausgebers ist die Abnahme schlank: `tools/test`, eine Browserprüfung
der geänderten Werkzeuge und ein Updatelauf v1.5 → v1.6 in einer Labor-VM.

```sh
R=~/.cache/fw-labor/v16
docs/s1/labor/vm.sh start s1-netz 1024 2240 8 198.51.100.2 198.51.100.3
# Infrastruktur einrichten (Pebble, Labor-CA, Zone) wie im S1-Labor beschrieben
docs/s1/labor/labor-profil.sh s1-netz ~/.cache/fw-labor/s2/testlabor.json
REF=v1.5 docs/s1/labor/testbuild.sh v1.5 $R/freigabe-v1.5
docs/s1/labor/testbuild.sh v1.6 $R/freigabe-v1.6
docs/v1.6/labor/abnahme.sh $R/freigabe-v1.5 $R/freigabe-v1.6
```

Für das Etherpad-Bündel braucht der Wirt Node.js 26 im `PATH` (offizielles Archiv
von nodejs.org, gegen `SHASUMS256.txt` geprüft). Uhrzeiten und Fristen werden nicht
abgewartet (SPEC.md 22.4).

## Was das Skript prüft

| Schritt | Nachweis |
|---|---|
| Installation v1.5 | frische Installation des v1.5-Tags mit Etherpad; Nextcloud-Hintergrund noch mit Wölkchen |
| Update im Terminal | `familienwoelkchen update` v1.5 → v1.6; Fußleiste `v1.6` |
| Nextcloud-Hintergrund (10.2) | Hintergrundbild ohne Wölkchen, byte-gleich mit `internal/nextcloud/thema/hintergrund.svg`; Erscheinungsbild Neon-Werkstatt bleibt |
| Werkzeuge (10.1, T39, T45) | `/sonstiges/` listet sieben Werkzeuge; jede Datei byte-gleich mit dem Repository; Manifeste als `application/manifest+json`, Symbole erreichbar; eigene CSP unter `/werkzeuge/` |
| Etherpad | Version 3.3.25, ein Pad lädt |
| Lückenabgleich | Auftrag gegen osv.dev, Ergebnis berichtet |
| Betrieb | keine Ausfallmeldung, acht AppArmor-Profile erzwingend, Selbsttest und Integritätsprüfung ohne Befund, keine AppArmor-Verweigerungen |

Die geänderten Werkzeuge selbst (Zählerstände und Kfz-Kosten mit Dateiauswahl,
Übernahme eines alten Browserstands, schmaler Zurück-Link in AudioTeppich, Favicons,
CookieCollector) sind in Chromium über einen lokalen Webserver und lokal per
`file://` geprüft; `internal/sonstiges` prüft Prüfsummen, CSP-Hashes, Favicons und
dass Zählerstände nichts im Browser speichert.

Ergebnis des Laufs: [abnahme-ergebnis.txt](abnahme-ergebnis.txt). Abnahme der veröffentlichten Dateien (SPEC.md 26.3, Teil 2): [abnahme-veroeffentlicht.txt](abnahme-veroeffentlicht.txt).
