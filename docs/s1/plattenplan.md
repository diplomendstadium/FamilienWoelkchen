# Plattenplan der Erstinstallation (Stand S1)

Die Vorprüfung verlangt freien Platz für den vollständigen Plattenplan
(SPEC.md 19.1, 20.1), gemessen als für unprivilegierte Dienste nutzbarer Platz
(`statfs` → `f_bavail`) auf dem Dateisystem von `/var/lib`. Die Werte stehen in
`internal/preflight/resources.go` und sind ein **Arbeitsbudget** für S1; S9 bestätigt
sie mit Referenzlast. Ihre Aufnahme in SPEC.md ist als Vorschlag im Stufenbericht
([stufenbericht.md](stufenbericht.md), V3) vorgelegt.

| Posten | Budget | Grundlage |
|---|---|---|
| Nextcloud-Nutzdateien | 20 GB (18,6 GiB) | E02: ungefähr 20 GB Dateien |
| Sammelpostfach | 1 GB (0,9 GiB) | E23: Standardkontingent; weitere Postfächer prüft die Mailverwaltung gegen den Plan (T19) |
| Etherpad-Daten | 1 GiB | Schätzung; S5 misst |
| Programme, Pakete und Komponenten | 3 GiB | Debian-Pakete, Nextcloud, Etherpad-Bündel |
| Freigabeartefakte alt/neu, Updatepakete, Wartungscheckpoint | 3 GiB | SPEC.md 17.4, 18; S3 misst |
| Datenbanken, Ereignisse, Filterlisten, Warteschlange | 1,5 GiB | Ereignisbudget 64 MiB (8.2), Filterlisten S0: 46,6 MB Download |
| Sicherheitsreserve des Festplattenschutzes | 4 GiB | SPEC.md 19.2 (D1 unter 4 GiB) |
| **Summe** | **32,1 GiB** | |

Ein 40-GB-Server (Referenz Hetzner) hat nach der Debian-Grundinstallation etwa 35 GiB
nutzbar frei und besteht; die Labor-VM mit 40 GB zeigte 36,9 GiB. Ein 20-GB-Server
besteht nicht; die Hilfe nennt jeden Posten. Inodes: mindestens 500 000 frei.
Zusätzlich prüft die Vorprüfung mit einer vorab belegten Datei (`fallocate`, 64 MiB),
dass das Dateisystem harte Budgets garantiert (S0, E-C6).
