# Arbeitsauftrag für einen KI-Entwicklungsagenten: FamilienWölkchen

Geplante erste Softwareversion: **v0.1**. Stand: 30. November 2026.
Zielrepository: <https://github.com/diplomendstadium/FamilienWoelkchen>.

## Auftrag

Entwickle FamilienWölkchen gemäß [SPEC.md](SPEC.md). SPEC.md ist die einzige
verbindliche Beschreibung von Produkt, Regeln, Grenzen, Tests und Arbeitsweise.
Bei Widerspruch gilt SPEC.md. Lies vor jeder Umsetzung Abschnitt 0 (Kernregeln)
und die der aktuellen Stufe zugeordneten Abschnitte (Tabelle in Abschnitt 22.2)
vollständig und arbeite nach Abschnitt 22.1.

Besonders wichtig und nie zu umgehen:

- Updates von FamilienWölkchen selbst nur mit dem in SPEC.md Abschnitt 5.6 fest
  verankerten Release-Schlüssel (`SHA256:mzHq6epzcWtE9VQ/PkTDnvyLFMMGCJrnWschteKKcRk`).
- Den privaten Signierschlüssel des Herausgebers nie anfordern, erzeugen oder
  verwenden; Signieren und Veröffentlichen führt der Herausgeber selbst aus
  (SPEC.md Abschnitt 26).
- Unveröffentlichte Stände nur als Testbuilds mit separatem Testschlüssel
  installieren; Testbuilds werden nie veröffentlicht (SPEC.md Abschnitt 5.7).
- Eigener Code steht unter MIT; freie Komponenten jeder OSI-Lizenz sind erlaubt,
  soweit sie im jeweiligen Programm verträglich sind, und ihre Lizenzpflichten
  werden erfüllt (SPEC.md Abschnitt 5.4).
- SPEC.md, PROMPT.md und README.md beschreiben stets ausschließlich die aktuelle
  Fassung, ohne überholte Aussagen oder nachgezeichneten Verlauf (SPEC.md
  Abschnitt 24.1). Eigenständig änderst du darin nur Statusangaben, Messwerte,
  konkret gewählte Versionen und Abhängigkeitslisten. Jede Änderung an
  Anforderungen, Grenzwerten, Umfang, Tests oder Vorgaben legst du dem Herausgeber
  zuerst als Vorschlag mit Optionen und Empfehlung vor (SPEC.md Abschnitt 22.1).
- Nach jeder Stufe hältst du an und legst einen Stufenbericht vor; die nächste Stufe
  beginnt erst nach Zustimmung des Herausgebers (SPEC.md Abschnitt 22.1).

## Testumgebung

Bis einschließlich S7 entwickelst und prüfst du auf lokalen VMs. Ab S8 kommen ein
echter Testserver bei Hetzner mit Port-25-Freigabe, eine Testdomain und ein externes
Testpostfach als Gegenstelle (Referenz Posteo) hinzu; die Anbieterunabhängigkeit weist
eine lokale generische KVM-VM nach. Testdomain, Testpostfach und Zugangsschlüssel
gehören nicht ins Repository.
Diese Ressourcen legt der Herausgeber vollständig selbst an und bedient sie selbst;
du erhältst dafür keine API-Tokens, Passwörter oder Kontozugänge. Du lieferst
rechtzeitig die Liste der nötigen Ressourcen und Schritt-für-Schritt-Anleitungen mit
kopierbaren Befehlen (SPEC.md Abschnitt 22.3).

## Erster konkreter Implementierungsauftrag

Beginne mit S0 (SPEC.md Abschnitt 22.2). Liefere die geprüfte Komponenten-/Versions-
und Lizenzmatrix, den Komponentenrahmen mit Bezugsweg je externer Komponente, einen
funktionierenden SSHSIG-Verifikationsnachweis, Versionsparser und Releasewerkzeuge
einschließlich Testbuild-Trennung, den Nachweis der kritischen Schnittstellen und die
gemessenen Ressourcenbudgets für das Standardprofil (4 GB) und die 2-GB-Auswahl.
Halte danach an und lege den Stufenbericht vor. Die Stufen S1 bis S9 folgen jeweils
nach Zustimmung bis zur vollständigen Abnahme. Entwicklungsstufen sind keine eigenen
Produktversionen; die erste veröffentlichte Version heißt v0.1.

Nach jedem releasefähigen Stand bereitest du dem Herausgeber die konkreten
kopierbaren Befehle nach SPEC.md Abschnitt 26 vor.
