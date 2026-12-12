# v1.8-Labor: Abnahme in lokalen VMs

Skript für den reproduzierbaren Nachweis der Version v1.8 (SPEC.md 22.3, 26.3).
**Kein Produktcode, nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds;
es wird nichts veröffentlicht (SPEC.md 5.7). Aufbau und Infrastruktur-VM wie im
[S1-Labor](../../s1/labor/README.md), Hilfsprogramme aus dem S3-, S6- und
[v1.7-Labor](../../v1.7/labor/README.md) (Laborprofil mit der Zone `kurz.test`).

Die Abnahme ist vollständig nach Vorgabe des Herausgebers: zwei frische VMs, eine
für die Erstinstallation von v1.8 und eine für das Update v1.7 → v1.8.
[zone-v18.sh](zone-v18.sh) setzt die Laborzone mit oder ohne `lernen.familie.test`.
[api-pruefen.py](api-pruefen.py) prüft die Schnittstelle der Lernspiele von der
Infrastruktur-VM aus, so wie ein Browser im Internet sie sieht.

```sh
R=~/.cache/fw-labor
docs/s1/labor/vm.sh start s1-netz 1024 2240 8 198.51.100.2 198.51.100.3
docs/s1/labor/testbuild.sh v1.8 $R/v18/freigabe-v1.8
# v1.7 aus dem v1.7-Labor (derselbe Testschlüssel)
PATH=$R/bin:$PATH docs/v1.8/labor/abnahme.sh $R/v17/freigabe-v1.7 $R/v18/freigabe-v1.8 a
PATH=$R/bin:$PATH docs/v1.8/labor/abnahme.sh $R/v17/freigabe-v1.7 $R/v18/freigabe-v1.8 b
```

`age` und `age-keygen` für die Sicherung baut man aus dem Modul des Repositorys
(`go build -o $R/bin/age filippo.io/age/cmd/age`, ebenso `age-keygen`); das Skript
erzeugt mit `age-keygen -pq=false` einen klassischen X25519-Schlüssel, weil age ab
1.4 sonst einen Post-Quanten-Schlüssel erzeugt, den der Server nicht annimmt. Die VMs
brauchen Zugang zu download.nextcloud.com, apps.nextcloud.com und für Teil A zum
Tor-Netz. Uhrzeiten und Fristen werden nicht abgewartet (SPEC.md 22.4); die Fristen
der Lernspiele prüfen Unit-Tests mit eingestellter Uhr:

- die 12 Stunden einer Anmeldung;
- die 24 Stunden nach einer Selbstlöschung;
- die 8 Wochen Gültigkeit der Codes;
- die 12 Monate ohne Spiel;
- die tägliche DNS-Nachprüfung.

## Was das Skript prüft

| Teil | Nachweis |
|---|---|
| A: Installation | v1.8 mit Lernspielen. `lernen.` ist aktiv mit Pebble-Zertifikat. Der Dienst läuft als `fw-lernen` ohne Capabilities unter AppArmor, nur mit Loopback. Datenbank 0600; Codeschlüssel nur für root; Caddy, Verwaltung und Nextcloud lesen beides nicht |
| A: Seiten (10.5) | Übersicht, Datenschutz, Spiele, Manifest und Service Worker erreichbar. Kontaktadressen ohne offene Platzhalter. `/werkzeuge/` leitet mit 301 weiter. „Sonstiges“ verlinkt die Lernspiele. Aliase `1x1@` und `erdkundig@` sind angelegt |
| A: Konten (T60) | Stapel über den Verwaltungssocket als `fw-admin`; Codes nur als Prüfwert gespeichert; Stapel über 500 abgewiesen. Von außen geprüft: Code genau einmal, gleiche Grundform, Sperrwort, zu kurzes Passwort, unbekannter Code. Bestenliste nur angemeldet und erst nach zehn Antworten. Erdkundig nimmt Antworten an. Statistik verbirgt Werte unter 5. Neues Passwort durch den Admin beendet Sitzungen. Selbstlöschung und Wiederherstellung durch Anmeldung. Keine IP-Adressen in der Datenbank |
| A: Schutz (T61) | CSP mit Trusted Types, ohne `unsafe-inline`. Abgewiesen werden: fremder oder fehlender Origin, falscher Content-Type, Körper über 4 KiB, unbekanntes oder doppeltes Feld, unbekannte Aufgabe |
| A: Sicherung (17) | Kleine Sicherung enthält `lernen/lernen.db`, nicht den Codeschlüssel; der Ausschluss steht im Manifest |
| A: Tor (14, T58) | Zwei Tor-Geräte; Mitschnitt an Tors DNSPort: je Gerät genau eine eigene Absenderadresse `127.53.x.y`, nie `127.0.0.1`. Antworten kommen über Tor |
| A: Ab- und Wiederwahl (T59) | Abwahl: Dienst aus, Datenbank gelöscht, `lernen.` und alte Adressen nicht mehr ausgeliefert. Wiederherstellung ohne gewählte Lernspiele bricht vor jeder Änderung ab. Wiederwahl ohne Konten. Wiederherstellung bringt Konten und Stapel zurück. Keine Ausfallmeldung |
| B: v1.7 | Installation ohne DNS-Eintrag `lernen`; Domain-Abkürzung `kurz.test` auf den 1x1-Trainer |
| B: Update ohne DNS | Update läuft durch; `LERNEN_DNS` offen; `lernen.` nicht ausgeliefert, alte Adresse 404. Kontaktadressen angelegt. Abkürzung auf `lernen:einmaleins` umgestellt. torrc mit DNSPort-Isolation |
| B: Eintrag gesetzt | `lernen-pruefen` (wie „Jetzt prüfen“) sofort aktiv mit Zertifikat, `LERNEN_DNS` behoben. Alte Adressen leiten weiter, `kurz.test` leitet auf `lernen.`. Konten und Bestenliste wie bei der Erstinstallation |
| Betrieb | Neun AppArmor-Profile erzwingend. Selbsttest und Integritätsprüfung ohne Befund, keine AppArmor-Verweigerungen, keine Ausfallmeldung |

Die Spiele selbst sind in Chromium geprüft, gegen denselben Dienst als lokale
Vorschau (`FW_LERNEN_VORSCHAU`, `internal/lernen/vorschau_test.go`), weil der Wirt
das Labornetz nicht erreicht:

- Konto mit Einladungscode anlegen;
- zehn Aufgaben über die Oberfläche, danach Übungstag und Platz in der Bestenliste;
- dasselbe Konto in Erdkundig, Bestenliste dort leer;
- Dialog „Daten sichern oder laden“ und Gastspieler;
- keine Konsolenfehler, also auch keine Verstöße gegen Trusted Types.

Die fehlende `stil.css` liefert in Produktion Caddy aus.

Ergebnis: [abnahme-ergebnis.txt](abnahme-ergebnis.txt) (80 Prüfungen, eine Abweichung war ein Fehler des Prüfskripts; die vorherigen Läufe und ihre Befunde stehen dort ebenfalls).
Abnahme der veröffentlichten Dateien (SPEC.md 26.3, Teil 2): [abnahme-veroeffentlicht.txt](abnahme-veroeffentlicht.txt).
