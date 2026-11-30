# S3 Zwischenbericht B – Updates und Lückenabgleich

Stand: 30. November 2026. Lokale VMs, Testbuilds mit Testschlüssel; die Freigaben
v0.2 bis v0.9 lagen nur auf einem Laborserver und wurden nie veröffentlicht.

## Umgesetzt

| Bereich (SPEC.md) | Umsetzung |
|---|---|
| U1-Prüfung (18.2, 5.6) | `internal/u1`: Bezugsquelle GitHub (Releasebuild fest; nur ein Testbuild mit Laborprofil nutzt einen Laborserver), Tags nur als Hinweis, höchstens drei Kandidaten je Lauf, Manifest und Signatur größenbegrenzt laden, mit demselben Prüfer (`releaseverify`) zuerst die Signatur, dann Nutzlast mit Platzreservierung laden und vollständig prüfen; erst dann Kandidat. Abgelehnte Freigaben ändern den Höchststand nie und hinterlassen nichts |
| Wartezeit (18.2) | ab dem ersten eigenen Prüfen, Standard drei Tage, 0–30 einstellbar; höhere Freigabe in der Wartezeit ersetzt die ältere; spätestens 30 Tage nach der ältesten; Veröffentlichungszeit verkürzt nichts; Sofortinstallation im Panel (frische Bestätigung) und mit `sudo familienwoelkchen update` |
| Installation mit Rückweg (18.4, 17.4) | `internal/aktualisierung`: erneute Prüfung, Reservierung, Wartungscheckpoint (Zustand, Konfiguration, Verwaltungs- und Betriebsdatenbanken), Installer der neuen Freigabe im Modus `--aktualisieren`; bei Fehler Rücknahme (Programm, Datenbanken, Zustand, Installer der alten Version). Eine zurückgenommene Version wird nicht täglich erneut versucht |
| U2 (18.3) | `internal/u2`: `apt-get update` (APT prüft Signaturen), alle Quellen aus `apt-cache policy` gegen den Komponentenrahmen, simulierte Transaktion ohne Entfernungen und ohne Hauptversion außerhalb des Rahmens, dann dieselbe Transaktion anwenden; `apt-daily` und `apt-daily-upgrade` sind abgeschaltet, der Wartungsplan steuert |
| Wartungsplan (18.4) | einmal je Berliner Tag ab 04:00 (einstellbar), verpasste Läufe nachgeholt, Sommerzeit ohne Doppellauf, nicht während Installationen; einmaliger kontrollierter Neustart, wenn Debian ihn verlangt, danach Selbsttest |
| Lückenabgleich (18.5, T36) | `internal/luecke`: Go-Bestandteile der signierten SBOM als gebündelte Abfrage an osv.dev (nur Ökosystem, Name, Version), Kennung und Schwere, Fehler nie als Entwarnung, abschaltbar („nicht geprüft“), täglich im Fenster 05:00–05:30 |
| Panel (16.1, 18.4) | Seite „Updates“ und Zeile in der Übersicht: installierte und gefundene Freigaben mit Termin, letzter Lauf, Debian-Updates, Lückenabgleich |

## Nachweise

Go-Tests u. a. für Wartezeit/Obergrenze, abgelehnte Signatur, veränderte Nutzlast,
Übergröße, abgebrochenen Download, Wiederholung älterer Freigaben, APT-Quellen und
-Transaktionen, Sommerzeit, osv.dev-Treffer/-Fehler.
Laborabnahme [labor/abnahme-b.sh](labor/abnahme-b.sh): 31 von 32 Prüfungen bestanden:
fremder Schlüssel und veränderte Datei abgelehnt (Höchststand unverändert, keine
Reste), Wartezeit genau drei Tage ab erstem Sichten, echte Debian-Updates mit
kontrolliertem Neustart und anschließendem Selbsttest, Rücknahme nach
Fehlerinjektion (Datenbanken unverändert), Sofortupdate auf v0.2 im Terminal,
Rückstufung verweigert, Platzmangel und Firewalländerung zurückgestellt, fremde
Paketquelle erkannt, Lückenabgleich mit osv.dev samt Fehlerfall. Offen ist eine
Prüfung der Terminalanzeige (erwarteter Text im Mitschnitt nicht gefunden,
vermutlich durch die Terminalbreite gekürzt); die Anzeige selbst lief. Speicherspitze
des Jobausführers beim Update 7 MiB (der Installer läuft als eigener Prozess).

Im Labor gefunden und behoben: Die Vorprüfung suchte SSH-Schlüssel nur bei root und
`SUDO_USER`; unbeaufsichtigte Updates und Rücknahmen brachen deshalb ab.

## Grenzen

- Nextcloud-Updates (U2 über die Nextcloud-Verteilung) kommen mit S4.
- Ein echt signierter Updatepfad zwischen Produktversionen ist erst mit v0.2 möglich
  (SPEC.md 5.7); hier nur Testbuilds.
- Die Rücknahme stellt Programm, Datenbanken und Vorlagen der alten Version wieder
  her; von einer neuen Version zusätzlich angelegte Units bleiben stehen.

## Vorschläge

Am 1. Dezember 2026 alle angenommen und in SPEC.md 18.3 und 18.4 eingearbeitet; zu
V-B3 zusätzlich die Drei-Tage-Absicherung (Ereignis `U2_UPDATES_UEBERFAELLIG`).

**V-B1 Updates mit Firewall- oder SSH-Änderung (SPEC.md 18.4).** Sie werden nicht
unbeaufsichtigt installiert, sondern zurückgestellt und gemeldet; der Betreiber
installiert sie im Terminal mit der SSH-Bestätigung aus einer zweiten Verbindung
(sonst drohte ein Aussperren ohne Rückweg). **Empfehlung:** so in 18.4 aufnehmen.

**V-B2 Zurückgenommene Version.** Nach einer Rücknahme versucht der tägliche Lauf
dieselbe Version nicht erneut; eine höhere Freigabe oder „Jetzt installieren“
versucht es wieder. **Empfehlung:** so in 18.4 aufnehmen.

**V-B3 Koordination von APT (Vorschlag aus S1).** `apt-daily.timer` und
`apt-daily-upgrade.timer` (darüber läuft `unattended-upgrades`) sind abgeschaltet;
Debian-Updates kommen nur im Wartungslauf. **Empfehlung:** so in 18.3 nennen.

**V-B4 Erster Wartungslauf am Folgetag der Installation** (die Installation hat
gerade alles aktuell eingerichtet). **Empfehlung:** so in 18.4 nennen.
