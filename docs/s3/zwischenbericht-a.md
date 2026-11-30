# S3 Zwischenbericht A – Betriebskern

Stand: 30. November 2026. Lokale VMs, Testbuilds (SPEC.md 22.3), keine Freigabe.

## Umgesetzt

| Bereich (SPEC.md) | Umsetzung |
|---|---|
| Jobautomat (21.3) | `internal/job`: Zustände mit erlaubten Übergängen, feste Jobarten ohne Argumente, Herzschlag alle 2 s, Checkpoint und Kennzeichnung nicht abbrechbarer Abschnitte, Behandlung verwaister Aufträge nach Absturz/Neustart. Ausführer `familienwoelkchen-jobs` (root, nur bei Bedarf: Broker, minütlicher Timer, Boot) |
| Festplattenschutz (19) | `internal/platte`: Messung `/var/lib` (f_bavail, Inoden) alle 5 s durch den Broker selbst, D0–D4, Sprung bei massivem Wachstum, Rückkehr erst nach 5 min mit Zuschlag 512 MiB, ENOSPC-Meldung führt sofort zu D4, Zustand übersteht Neustarts; atomare Platzreservierungen (Updates, Sicherungen) |
| Metriken und Anzeigen (16.1) | `internal/metrik`: CPU aus `/proc/stat`, RAM als (MemTotal − MemAvailable)/MemTotal, Minutenwerte nach Messzeit gewichtet, sieben Tage, Lücken und Messdauer ausgewiesen; drei SVG-Anzeigen ohne Skript mit Text und Farbe |
| Selbsttest (16.2) | `internal/selbsttest`: Vorprüfung gegen die laufende Installation plus Dienste/Autostart, Platte, Speichergrenzen, Rohprotokolle, Zertifikatslaufzeit, Firewall (IPv4/IPv6), wirksame SSH-Konfiguration; „nicht prüfbar“ für noch fehlende Komponenten; Seite mit begrenztem Polling und Befehl `selbsttest` mit Fortschrittsanzeige |
| Fehlerübersicht (16.3, 8.2) | Ereignisse mit Allowlist-Parameter, „als behoben markieren“, Dienstausfälle automatisch geöffnet und geschlossen (nicht während Installationen) |
| Live-Diagnose (8.2) | `familienwoelkchen-protokoll` (fw-protokoll) empfängt journalds Weiterleitung, reduziert bekannte Muster auf Ereignisse, verwirft den Rest; `diagnose DIENST` nur für root mit Terminal, Ereignis `DIAGNOSE_LIVE` vor dem ersten Byte, Steuerzeichen ersetzt, eine Sitzung, Ende nach 60 min, Anzeige im Panel |
| Benachrichtigungen (16.4) | höchstens eine Mail je Ereignis und Berliner Tag, Zusammenfassung, Sicherheitsereignisse nicht abschaltbar; ohne Mailserver dauerhaft „kein Mailweg“ im Panel (Zustellung mit S8) |

Neue Dienstkonten/Dienste und Brokeroperationen: [docs/dienstkonten.md](../dienstkonten.md).

## Nachweise

Go-Tests für alle neuen Pakete, Race-Detektor für nebenläufige Teile.
Laborabnahme [labor/abnahme-a.sh](labor/abnahme-a.sh): im letzten vollständigen Lauf
32 Prüfungen auf der Ziel-VM, 7 + 12 Prüfungen der Adminseiten von außen und die
S1-Basishostprüfung (57/57) bestanden; einziger Befund waren die Feldnamen von
`/api/v1/metriken` (Großschreibung), seither korrigiert. Der Wiederholungslauf mit
dieser Korrektur lief beim Commit noch. Gemessen: Überwachung etwa 12 MiB,
Protokollauswertung etwa 14 MiB, Broker 16 MiB (cgroup-Speicher).

Im Labor gefunden und behoben: Selbsttest sah die SSH-Schlüssel nicht
(`ProtectHome`, fehlendes `SUDO_USER`) und lud im Testbuild das Laborprofil nicht;
Dienstausfälle wurden während der Installation gemeldet.

## Grenzen

- Inodenmangel nur in Go-Tests (40-GB-Platte hat 2,6 Mio. Inoden).
- Maßnahmen der Stufen D1–D4 für Nextcloud, Etherpad und Mail kommen mit S4, S5, S8;
  heute begrenzen sie Updates und Sicherungen über Reservierungen.
- Zustellung von Benachrichtigungen erst mit dem Mailserver (S8).

## Vorschlag (braucht Zustimmung)

**V-A1 Inodenschwellen (SPEC.md 19.2 nennt keine Werte).** D1 unter 100 000, D2 unter
75 000, D3 unter 50 000, D4 unter 25 000 freien Inoden; Rückkehr mit Zuschlag 12 500.
Die Vorprüfung verlangt 500 000. **Empfehlung:** so in 19.2 aufnehmen.
