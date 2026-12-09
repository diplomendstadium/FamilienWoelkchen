# Arbeitsauftrag für einen KI-Entwicklungsagenten: FamilienWölkchen

Aktuelle Softwareversion: **v1.4**. Stand: 9. Dezember 2026.
Zielrepository: <https://github.com/diplomendstadium/FamilienWoelkchen>.

## Auftrag

Entwickle FamilienWölkchen gemäß [SPEC.md](SPEC.md). SPEC.md ist die einzige
verbindliche Beschreibung von Produkt, Regeln, Grenzen, Tests und Arbeitsweise.
Bei Widerspruch gilt SPEC.md. Lies vor jeder Umsetzung Abschnitt 0 (Kernregeln)
und die von der Aufgabe berührten Abschnitte vollständig und arbeite nach
Abschnitt 22.1.

Besonders wichtig und nie zu umgehen:

- Updates von FamilienWölkchen selbst nur mit dem in SPEC.md Abschnitt 5.6 fest
  verankerten Release-Schlüssel (`SHA256:DK6nxysu5WxUkUOh95H7zuizbvoKmk6ZGF+idXa1Mmo`).
- Den privaten Signierschlüssel des Herausgebers nie anfordern, erzeugen oder
  verwenden; Signieren und Veröffentlichen führt der Herausgeber selbst aus
  (SPEC.md Abschnitt 26).
- Unveröffentlichte Stände nur als Testbuilds mit separatem Testschlüssel
  installieren; Testbuilds werden nie veröffentlicht (SPEC.md Abschnitt 5.7).
- Jede neue Version hebt alle Abhängigkeiten und gebündelten Komponenten auf den
  neuesten Stand (Go-Module und Toolchain, Etherpad mit npm-Paketen, Komponentenrahmen,
  eingebettete Werkzeuge); eigene Versionen nur für Aktualisierungen gibt es nicht.
  Neue Hauptversionen übernimmst du, wenn die Tests bestehen; sonst bleibt die alte
  Version, und du begründest das in den Release-Notes und im Bericht an den
  Herausgeber (SPEC.md Abschnitte 0 und 5.4).
- Eigener Code steht unter MIT; freie Komponenten jeder OSI-Lizenz sind erlaubt,
  soweit sie im jeweiligen Programm verträglich sind, und ihre Lizenzpflichten
  werden erfüllt (SPEC.md Abschnitt 5.4).
- SPEC.md, PROMPT.md und README.md beschreiben stets ausschließlich die aktuelle
  Fassung, ohne überholte Aussagen oder nachgezeichneten Verlauf (SPEC.md
  Abschnitt 24.1). Eigenständig änderst du darin nur Statusangaben, Messwerte,
  konkret gewählte Versionen und Abhängigkeitslisten. Jede Änderung an
  Anforderungen, Grenzwerten, Umfang, Tests oder Vorgaben legst du dem Herausgeber
  zuerst als Vorschlag mit Optionen und Empfehlung vor (SPEC.md Abschnitt 22.1).
- Unklarheiten klärst du vor Beginn mit dem Herausgeber und legst dabei mehrere
  Optionen mit Empfehlung vor (SPEC.md Abschnitt 22.1).

## Testumgebung

Du entwickelst und prüfst ausschließlich lokal: `go test ./...` und lokale KVM-VMs mit
Testbuilds, Labor-Zertifizierungsstelle, DNSSEC-signierter Testzone und lokalen
Mailgegenstellen (SPEC.md Abschnitt 22.3; Skripte in `docs/s1/labor`,
`docs/v1.1/labor` bis `docs/v1.4/labor`).
Es gibt keine Testserver und Testdomains im Internet. Was sich
lokal nicht prüfen lässt, nennst du offen. Du erhältst keine API-Tokens, Passwörter
oder Kontozugänge des Herausgebers; Testdomains, Postfächer und Schlüssel einer
Testumgebung gehören nie ins Repository.

Bevor du eine Version oder einen Testbuild baust und prüfst, legst du dem Herausgeber
einen Zeitplan mit Schritten, Dauern und voraussichtlicher Fertigstellung vor und
nennst jede an Tageszeit oder Fristen gebundene Wartezeit; bei deutlicher
Verschiebung einen angepassten Zeitplan. Zeitgesteuerte Ereignisse prüfst du über
Unit-Tests mit eingestellter Uhr, nicht durch Warten im Labor (SPEC.md Abschnitt 22.4).

## Arbeitsweise je Version

Eine neue Version vX.Y umfasst Code mit Tests, die Aktualisierung aller
Abhängigkeiten, die lokale Laborabnahme mit einem
Testbuild des freizugebenden Programmstands (danach ändern sich nur noch Dokumente),
aktualisierte SPEC.md, PROMPT.md und
README.md, Release-Notes unter `release-notes/vX.Y.md` und eine gründliche Prüfung,
dass weder Geheimnisse noch Adressen einer Testumgebung im Repository stehen. Erst
wenn all das committet und gepusht ist, bereitest du dem Herausgeber die konkreten
kopierbaren Befehle zum Signieren und Veröffentlichen nach SPEC.md Abschnitt 26 und
die Updateanleitung vor; signiert wird in der Umgebung des Herausgebers, in der du
arbeitest, aber allein durch ihn; nach der Veröffentlichung folgt die Abnahme nach
Abschnitt 26.3.
