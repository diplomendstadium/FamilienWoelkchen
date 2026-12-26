# v2.8: Planung

Anlass vom 26. Dezember 2026: Auf einem echten Server scheiterte das Update von v2.6 auf
v2.7 mit `U1_RUECKNAHME_OFFEN`; der nächste Versuch meldete `zurueckgestellt … platz`. Im
Labor mit 7 GiB freiem Platz genau so nachgestellt, mit 10 GiB lief dasselbe Update durch.

## Ursache

Zwei Stellen rechneten verschieden. Der Updater begann ab 6 GiB (2 GiB laut Freigabe und
4 GiB Reserve), die Vorprüfung des Installers verlangte den ganzen Rest des Plattenplans,
9,4 GiB. Dazwischen hielt der Updater Dienste an, der neue Installer lehnte ab, und der
alte lehnte bei der Rücknahme aus demselben Grund ab.

Das Zurückspielen des Betriebsspeichers brachte außerdem die Reservierung des Laufs
(2 GiB, zwei Stunden) zurück; freigegeben wurde sie nur in der schon geschlossenen Datei.

## Entscheidungen

- **Was nur Wachstum sichert, hält keinen Lauf auf.** Ohne neue Speicherbereiche lehnt die
  Vorprüfung erst unter 4,5 GiB ab (Reserve und Spielraum); der Plan bleibt eine Warnung.
  Das gilt auch für Reparatur und Abwahl. Sonst ließe sich auf einem knappen Server nicht
  einmal eine Komponente abwählen, um Platz zu gewinnen.
- **Die neue Version prüft vor dem Anhalten.** Der Updater entpackt sie und ruft ihre
  eigene Vorprüfung auf. So kann keine künftige Abweichung denselben Schaden anrichten,
  auch nicht bei DNS, Uhr oder Ports.
- **Eine Rücknahme scheitert nie am Platz.** Der alte Installer bekommt dafür ein
  Kennzeichen in der Umgebung statt einer Option: Ältere Installer lehnten eine unbekannte
  Option ab.
- **Bleibt sie trotzdem offen,** starten die Dienste wieder, und die Nacht wiederholt
  dieselbe Version nicht. Bisher fielen dabei jedes Mal die Debian-Updates aus.
- **Server mit gescheitertem v2.7:** Über die Ablehnung entscheidet der neue Installer.
  v2.8 lässt sich deshalb auch vom Updater der v2.6 und v2.7 aus ab 6 GiB installieren,
  sobald die alte Reservierung nach zwei Stunden verfallen ist.

## Beiläufig gefunden

`sudo familienwoelkchen update` zeigte im Labor einmal ein leeres Ergebnis: Der Auftrag galt
als beendet, bevor sein Ergebnis gespeichert war. Jetzt umgekehrt.

## Warum unsere Abnahme den Fehler nicht fand

Die Labor-VMs hatten bei Updates rund 20 GiB frei. Künftig läuft jedes Update zusätzlich mit
7 GiB, dazu eine Ablehnung und eine Rücknahme mit knapper Platte (PROZESS.md 26.3).
