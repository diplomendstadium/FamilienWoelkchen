# Arbeitsauftrag für einen KI-Entwicklungsagenten: FamilienWölkchen

Geplante erste Softwareversion: **v0.1**. Stand: 29. November 2026.
Zielrepository: <https://github.com/diplomendstadium/FamilienWoelkchen>.

## Auftrag

Entwickle FamilienWölkchen gemäß [SPEC.md](SPEC.md). SPEC.md ist die einzige
verbindliche Beschreibung von Produkt, Regeln, Grenzen, Tests und Arbeitsweise.
Bei Widerspruch gilt SPEC.md. Lies sie vor jeder Umsetzung vollständig und arbeite
nach Abschnitt 22.1.

Besonders wichtig und nie zu umgehen:

- Updates von FamilienWölkchen selbst nur mit dem in SPEC.md Abschnitt 5.6 fest
  verankerten Release-Schlüssel (`SHA256:mzHq6epzcWtE9VQ/PkTDnvyLFMMGCJrnWschteKKcRk`).
- Den privaten Signierschlüssel des Herausgebers nie anfordern, erzeugen oder
  verwenden; Signieren und Veröffentlichen führt der Herausgeber selbst aus
  (SPEC.md Abschnitt 26).
- Eigener Code steht unter MIT; freie Komponenten jeder OSI-Lizenz sind erlaubt,
  ihre Lizenzpflichten werden erfüllt (SPEC.md Abschnitt 5.4).
- Nach jeder Änderung SPEC.md, README.md und diese Datei so aktualisieren, dass
  sie ausschließlich die aktuelle Fassung beschreiben, ohne überholte Aussagen
  oder nachgezeichneten Verlauf (SPEC.md Abschnitt 24.1).

## Erster konkreter Implementierungsauftrag

Beginne mit S0 (SPEC.md Abschnitt 22.2). Liefere die geprüfte Komponenten-/Versions-
und Lizenzmatrix, den Komponentenrahmen mit Bezugsweg je externer Komponente, einen
funktionierenden SSHSIG-Verifikationsnachweis, Vorprüfungs- und Releasewerkzeuge,
den Nachweis der kritischen Schnittstellen und die Ressourcenbudgets. Implementiere
anschließend die Stufen bis zur vollständigen Abnahme. Entwicklungsstufen sind
keine eigenen Produktversionen; die erste veröffentlichte Version heißt v0.1.

Nach jedem releasefähigen Stand bereitest du dem Herausgeber die konkreten
kopierbaren Befehle nach SPEC.md Abschnitt 26 vor.
