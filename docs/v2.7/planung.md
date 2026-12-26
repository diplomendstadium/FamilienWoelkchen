# v2.7: Planung

Auftrag vom 26. Dezember 2026: externe Prüfung von v2.6 ablegen, jeden Befund kritisch
prüfen, umsetzen und um eigene Verbesserungen ergänzen; dazu der vorgemerkte Knopf mit
QR-Code für OwnTracks. Bewertung jedes Befunds: [audits/README.md](../../audits/README.md).

## Kern: Installer und Jobdienst schließen sich aus (H01)

Der Jobdienst startet jede Minute und räumt dabei auf. Der Installer hatte zwar eine
eigene Sperre, der Jobdienst fragte sie aber nur bei unterbrochenen Updates ab. So löschte
er `35.0.4.neu`, während der Installer noch hinein entpackte. Dieselbe Lücke ließ einen
von Hand gestarteten Installer neben Updates, Sicherungen und einer Wiederherstellung
laufen.

- Neue Sperre `/run/lock/familienwoelkchen-jobs.lock`. Der Jobdienst hält sie während des
  ganzen Laufs; ist sie belegt, endet er sofort und versucht es in der nächsten Minute.
- Der Installer nimmt zuerst diese Sperre (und wartet mit Anzeige auf einen laufenden
  Auftrag), dann seine eigene. Startet ihn der Jobdienst selbst, sagt er ihm das über die
  Umgebung; dann hält der Jobdienst die Sperre schon.
- Die Wiederherstellung nimmt die Installersperre.
- Bei laufendem Vollbackup oder laufender Wiederherstellung beginnt kein Installer.
- Updates von v2.6: Der alte Jobdienst kennt die neue Sperre nicht, der neue Installer
  nimmt sie selbst; niemand wartet auf sich selbst.

Das Pausieren des Zeitgebers (Laborbehelf im Bericht) ist keine Lösung: Der Broker startet
den Jobdienst auch ohne ihn, und nach einem Abbruch bliebe der Zeitgeber aus.

## Warum unsere Abnahme den Fehler nicht fand

Die frische Installation von v2.6 lief nur mit Lernspielen und GPS; Nextcloud kam im Labor
immer über ein Update. Künftig enthält jede vollständige Abnahme eine frische Installation
mit **allen** Komponenten, während der Jobdienst alle zwei Sekunden angestoßen wird
(PROZESS.md 22.6). Ein langsamer Rechner ist dafür nicht nötig.

## Übrige Befunde

- M01, N01: Ausnahmen neben dem Vollbackup und vor dem Serverwechsel; „vollständig
  ausgeliefert“ statt „heruntergeladen“; die letzte bestandene Prüfung eines Archivs
  (`restore --pruefen`) merkt sich der Server und zeigt sie an.
- M02: „Live-Standort“ beim Erstellen, neben dem Link und auf der Seite des Gasts.
- M03: Firewallzeile aus den wirklich geöffneten Ports.
- N02: Fehler und ausstehende Prüfungen getrennt.
- N03, N04: Texte berichtigt, Doku-Tests verhindern neue Abweichungen.
- Hinweis Selbsttest: Wartende Aufträge nennen, worauf sie warten.
- Hinweis Notfall: Abschnitt „Wenn du einmal ausfällst“ im README.

## Eigene Funde

- E-1: siehe oben (Installer neben Update, Sicherung und Wiederherstellung).
- E-2: Fehler ohne eigene Abhilfe nannten nur die Ursache (SPEC 9.3).
- E-3: Die Abschlusszeile nannte Nextcloud auch dann, wenn sie nicht gewählt war.
- E-4: `systemd-timesyncd` blieb nach der Installation als „failed“ stehen.
