# Plattenplan der Erstinstallation (Stand S1)

> Historischer Bericht der Stufe S1. Der aktuelle Plattenplan steht in SPEC.md 20.1
> und als einzige Quelle im Komponentenregister `internal/bedarf` (seit v2.1:
> Nextcloud wählbar, Speicherbereiche 500 MB, Spielraum 512 MiB). Die Begründungen
> der festen Posten unten gelten weiter.

Die Vorprüfung verlangt freien Platz für den vollständigen Plattenplan
(SPEC.md 19.1, 20.1), gemessen als für unprivilegierte Dienste nutzbarer Platz
(`statfs` → `f_bavail`) auf dem Dateisystem von `/var/lib`. Die Werte stehen in
`internal/preflight/resources.go` und sind ein **Arbeitsbudget** für S1; S9 bestätigt
sie mit Referenzlast. Ihre Aufnahme in SPEC.md ist als Vorschlag im Stufenbericht
([stufenbericht.md](stufenbericht.md), V3) vorgelegt.

| Posten | Budget | Grundlage |
|---|---|---|
| Nextcloud-Volume (Mindestgröße) | 5 GB (4,7 GiB) | SPEC.md 10.3: Größe wählt der Betreiber bei der Installation, mindestens 5 GB, Nutzungsziel ungefähr 20 GB |
| Sammelpostfach | 1 GB (0,9 GiB) | E23: Standardkontingent; weitere Postfächer prüft die Mailverwaltung gegen den Plan (T19) |
| Etherpad-Daten | 1 GiB | Schätzung; S5 misst |
| Programme, Pakete und Komponenten | 3 GiB | Debian-Pakete, Nextcloud, Etherpad-Bündel |
| Freigabeartefakte alt/neu, Updatepakete, Wartungscheckpoint | 3 GiB | SPEC.md 17.4, 18; S3 misst |
| Datenbanken, Ereignisse, Filterlisten, Warteschlange | 1,5 GiB | Ereignisbudget 64 MiB (8.2), Filterlisten S0: 46,6 MB Download |
| Sicherheitsreserve des Festplattenschutzes | 4 GiB | SPEC.md 19.2 (D1 unter 4 GiB) |
| **Summe** | **18,1 GiB** | |

Ein 40-GB-Server (Referenz Hetzner) hat nach der Debian-Grundinstallation etwa 35 GiB
nutzbar frei; die Labor-VM mit 40 GB zeigte 36,9 GiB. Davon bleiben nach dem
Mindestrest (alle Posten außer Nextcloud plus 512 MiB Spielraum, 15 GB) bis zu 24 GB
für Nextcloud; die Empfehlung lässt zusätzlich 5 GiB frei (19 GB für Nextcloud). Ein
20-GB-Server besteht nicht; die Hilfe nennt jeden Posten. (Stand nach der Entscheidung
des Herausgebers vom 3. Dezember 2026 zur frei wählbaren Nextcloud-Größe.) Inodes: mindestens 500 000 frei.
Zusätzlich prüft die Vorprüfung mit einer vorab belegten Datei (`fallocate`, 64 MiB),
dass das Dateisystem harte Budgets garantiert (S0, E-C6).
