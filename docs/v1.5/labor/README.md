# v1.5-Labor: Abnahme in lokalen VMs

Skripte für die reproduzierbaren Nachweise der Version v1.5 (SPEC.md 22.3, 26.3).
**Kein Produktcode, nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds;
es wird nichts veröffentlicht (SPEC.md 5.7). Aufbau und Infrastruktur-VM wie im
[S1-Labor](../../s1/labor/README.md), Hilfsprogramme aus dem S3- und S6-Labor. Die
ergänzende Abnahme auf zwei echten Servern beschreibt
[../echtserver.md](../echtserver.md).

```sh
R=~/.cache/fw-labor/v15
docs/s1/labor/vm.sh start s1-netz 1024 2240 8 198.51.100.2 198.51.100.3
# Infrastruktur einrichten (Pebble, Labor-CA, Zone) wie im S1-Labor beschrieben
docs/s1/labor/labor-profil.sh s1-netz ~/.cache/fw-labor/s2/testlabor.json
docs/s1/labor/testbuild.sh v1.5 $R/freigabe-v1.5
UPDATE_FROM=v1.5 docs/s1/labor/testbuild.sh v1.6 $R/freigabe-v1.6
REF=v1.4 docs/s1/labor/testbuild.sh v1.4 $R/freigabe-v1.4
docs/v1.5/labor/abnahme.sh $R/freigabe-v1.5 $R/freigabe-v1.6 $R/freigabe-v1.4
```

Für das Etherpad-Bündel braucht der Wirt Node.js 26 im `PATH` (offizielles Archiv
von nodejs.org, gegen `SHASUMS256.txt` geprüft). `v1.6` ist ein reiner
Labor-Testbuild desselben Codes; er dient als höhere Freigabe für das Update aus dem
Adminbereich und wird nie veröffentlicht. `TEILE="1 2"` wählt Teile.

Für IPv6 bekommen Infrastruktur-VM (`2001:db8:100::2`) und Ziel
(`2001:db8:100::10`, per Netplan) Adressen aus dem Dokumentationspräfix; das
Laborprofil führt es unter `oeffentliche_netze`. `zone-v15.sh [ohne-pad] [v6]`
setzt die Testzone ohne `pad.` oder mit AAAA-Einträgen für alle Namen und
`v6check.`.

Uhrzeiten und Fristen werden nicht abgewartet (SPEC.md 22.4); die Ruhezeiten der
Dienstprüfung prüft `internal/broker` mit eingestellter Uhr. Echt abgewartet werden
nur das Ende der Ruhe nach dem Systemstart, falls der Auftrag schneller war, und das
Ende der Ruhezeit nach einem Auftrag (zehn Minuten) für die Gegenprobe.

## Was das Skript prüft

| Teil | Nachweis |
|---|---|
| 1 Installation | frische Installation v1.5 ohne Etherpad und ohne IPv6, acht AppArmor-Profile erzwingend, Selbsttest ohne Problem, Fußleiste `v1.5` |
| 1 Erscheinungsbilder (10.1, 10.2, T53) | Neon-Werkstatt nach der Installation auf Startseite, Verwaltung und Nextcloud; unbekannter Wert und Zusatzfeld abgelehnt; Schlicht hell und Schlicht dunkel mit eigenem Stylesheet ohne Effekte (`Cache-Control: no-cache`), Nextcloud mit Akzent, einfarbigem Hintergrund, Favicon und erzwungener Darstellung; zwei Wahlen kurz nacheinander: die letzte gilt |
| 1 Etherpad wieder wählen (3.3.1, T54) | ohne DNS-Eintrag: Vorprüfung scheitert, Befund nennt `pad.`, nichts verändert, Status nennt den Auftrag; Abbruch mitten in der Einrichtung (Node.js per apt-Pin gesperrt): Ursache im Ergebnis; erneute Wahl bei unterbrochenem dpkg (offener Journaleintrag, apt meldet „dpkg was interrupted“): der Installer schließt ab, Node.js nachinstalliert im Jobausführer, Etherpad unter `pad.` im gewählten Erscheinungsbild, Installation vollständig, `ETHERPAD_GEWAEHLT`, keine Ausfallmeldung |
| 1 Ruhezeiten (16.4, T52) | während des Auftrags und bis zehn Minuten danach kein `DIENST_AUSGEFALLEN` für einen gestoppten Dienst; Gegenprobe nach der Ruhezeit: Ausfall vermerkt und nach dem Start behoben |
| 1 Speicher vergrößern (10.3, T54) | mehr als möglich abgelehnt; zweiter gleichzeitiger Auftrag abgelehnt; Volume und Dateisystem um 2 GB gewachsen; direkt danach und eine Minute später vollständig belegt (Inode-Tabellen genullt, nachbelegt); Nextcloud lief weiter, keine Ausfallmeldung |
| 1 Lückenabgleich | Auftrag gegen osv.dev, Treffer im Ergebnis |
| 1 IPv6 im Terminal (3.3.2, T55) | `--nicht-interaktiv` abgelehnt; ohne AAAA scheitert die Vorprüfung mit Wiederholungsbefehl; mit AAAA: Rückfrage, Bestätigung aus zweiter SSH-Verbindung, SSH, Postfix, Nextcloud und Verwaltung über IPv6; Ausschalten stellt IPv4 wieder her; keine Ausfallmeldung |
| 1 Update aus dem Adminbereich (18.4) | Integritätsprüfung vorher ohne Befund; v1.5 → v1.6 über den Job; Dienstprüfung kurz nach dem Systemstart in Ruhe, kein `DIENST_AUSGEFALLEN`; Erscheinungsbild, vergrößerter Speicher und Etherpad bleiben; zurück zur Neon-Werkstatt ohne `enforce_theme`; AppArmor, Selbsttest und Integritätsprüfung ohne Befund |
| 2 v1.4 → v1.5 | Update im Terminal; Erscheinungsbild Neon-Werkstatt gesetzt; Selbsttest, Integritätsprüfung, AppArmor; eine Ausfallmeldung während dieses Updates wird nur berichtet (die Dienstprüfung von v1.4 kennt keine Ruhezeit) |

Ergebnis des Laufs: [abnahme-ergebnis.txt](abnahme-ergebnis.txt). Abnahme der veröffentlichten Dateien (SPEC.md 26.3, Teil 2): [abnahme-veroeffentlicht.txt](abnahme-veroeffentlicht.txt).
