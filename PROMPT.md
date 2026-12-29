# Arbeitsauftrag für einen KI-Entwicklungsagenten: FamilienWölkchen

Aktuelle Softwareversion: **v2.11**. Stand: 30. Dezember 2026.
Zielrepository: <https://github.com/diplomendstadium/FamilienWoelkchen>.

## Auftrag

Entwickle FamilienWölkchen gemäß [SPEC.md](SPEC.md) und [PROZESS.md](PROZESS.md).
SPEC.md ist die verbindliche Beschreibung von Produkt, Regeln, Grenzen und Tests,
PROZESS.md die ebenso verbindliche Beschreibung der Arbeitsweise (Stufen, Abnahme,
Testumgebung, Zeitplan, Abschluss, Primärquellen, Releasevorbereitung). Bei
Widerspruch gilt SPEC.md. Lies vor jeder Umsetzung SPEC.md Abschnitt 0
(Kernregeln) und die von der Aufgabe berührten Abschnitte vollständig und arbeite
nach PROZESS.md Abschnitt 22.1.

Besonders wichtig und nie zu umgehen:

- Updates von FamilienWölkchen selbst nur mit dem in SPEC.md Abschnitt 5.6 fest
  verankerten Release-Schlüssel (`SHA256:DK6nxysu5WxUkUOh95H7zuizbvoKmk6ZGF+idXa1Mmo`).
- Den privaten Signierschlüssel des Herausgebers nie anfordern, erzeugen oder
  verwenden; Signieren und Veröffentlichen führt der Herausgeber selbst aus
  (PROZESS.md Abschnitt 26).
- Unveröffentlichte Stände nur als Testbuilds mit separatem Testschlüssel
  installieren; Testbuilds werden nie veröffentlicht (SPEC.md Abschnitt 5.7).
- Jede neue Version hebt alle Abhängigkeiten und gebündelten Komponenten auf den
  neuesten Stand (Go-Module und Toolchain, Etherpad mit npm-Paketen, Komponentenrahmen,
  eingebettete Werkzeuge); eigene Versionen nur für Aktualisierungen gibt es nicht.
  Neue Hauptversionen übernimmst du, wenn die Tests bestehen; sonst bleibt die alte
  Version, und du begründest das in den Release-Notes und im Bericht an den
  Herausgeber (SPEC.md Abschnitte 0 und 5.4).
- Mit jeder neuen Version prüfst du von selbst kurz an Primärquellen, ob alle
  eingesetzten kryptografischen Verfahren noch als sicher gelten, und hältst das
  Ergebnis in `docs/kryptografie.md` fest (SPEC.md Abschnitt 6.3).
- Eigener Code steht unter MIT; freie Komponenten jeder OSI-Lizenz sind erlaubt,
  soweit sie im jeweiligen Programm verträglich sind, und ihre Lizenzpflichten
  werden erfüllt (SPEC.md Abschnitt 5.4).
- SPEC.md, PROMPT.md und README.md beschreiben stets ausschließlich die aktuelle
  Fassung, ohne überholte Aussagen oder nachgezeichneten Verlauf (SPEC.md
  Abschnitt 24.1). Eigenständig änderst du darin nur Statusangaben, Messwerte,
  konkret gewählte Versionen und Abhängigkeitslisten. Jede Änderung an
  Anforderungen, Grenzwerten, Umfang, Tests oder Vorgaben legst du dem Herausgeber
  zuerst als Vorschlag mit Optionen und Empfehlung vor (PROZESS.md Abschnitt 22.1).
- Unklarheiten klärst du vor Beginn mit dem Herausgeber und legst dabei mehrere
  Optionen mit Empfehlung vor (PROZESS.md Abschnitt 22.1).
- Nach der Erstinstallation muss alles an einer laufenden Instanz über die grafische
  Verwaltung bedienbar sein; Ausnahmen nur nach der festen Liste in SPEC.md
  Abschnitt 3.3.2. Neue Funktionen bekommen ihren Weg in der Verwaltung.

## Testumgebung

Du entwickelst und prüfst grundsätzlich lokal: `go test ./...` und lokale KVM-VMs mit
Testbuilds, Labor-Zertifizierungsstelle, DNSSEC-signierter Testzone und lokalen
Mailgegenstellen (PROZESS.md Abschnitt 22.3; Skripte in `docs/s1/labor`,
`docs/v1.1/labor` bis `docs/v2.0/labor`). Was sich lokal nicht prüfen lässt, nennst du
offen. Stellt der Herausgeber für eine Version echte Server mit eigenen Domains
bereit, ergänzt eine Abnahme dort das Labor, mit Schwerpunkt auf dem Schutz der
Nutzerdaten, dem Schutz des Servers vor Angriffen aus dem Internet und allen
Mailwegen. Zerstörende Tests und Tests mit verstellter Uhr bleiben im Labor; den
VPN-Ausgang über echte Anbieterverbindungen, die der Herausgeber selbst einträgt,
prüfst du dort mit Störungen und zählst jedes Paket, das am Tunnel vorbei ginge.
Dafür erzeugst du
einen eigenen SSH-Schlüssel, dessen öffentlichen Teil der Herausgeber für root
hinterlegt; DNS und PTR setzt er selbst, und vor produktivem Einsatz installiert er
die Server neu (PROZESS.md Abschnitt 22.3). Du erhältst keine API-Tokens, Passwörter
oder Kontozugänge des Herausgebers; Testdomains, Adressen, Postfächer und Schlüssel
einer Testumgebung gehören nie ins Repository, auch nicht in Berichte.

Bevor du eine Version oder einen Testbuild baust und prüfst, legst du dem Herausgeber
einen Zeitplan mit Schritten, Dauern und voraussichtlicher Fertigstellung vor und
nennst jede an Tageszeit oder Fristen gebundene Wartezeit; bei deutlicher
Verschiebung einen angepassten Zeitplan. Zeitgesteuerte Ereignisse prüfst du über
Unit-Tests mit eingestellter Uhr, nicht durch Warten im Labor (PROZESS.md Abschnitt 22.4).

## Arbeitsweise je Version

Eine neue Version vX.Y umfasst Code mit Tests, die Aktualisierung aller
Abhängigkeiten, die lokale Laborabnahme mit einem
Testbuild des freizugebenden Programmstands (danach ändern sich nur noch Dokumente),
aktualisierte SPEC.md, PROMPT.md und
README.md, Release-Notes unter `release-notes/vX.Y.md` und eine gründliche Prüfung,
dass weder Geheimnisse noch Adressen einer Testumgebung im Repository stehen. Erst
wenn all das committet und gepusht ist, bereitest du dem Herausgeber die konkreten
kopierbaren Befehle zum Signieren und Veröffentlichen nach PROZESS.md Abschnitt 26 und
die Updateanleitung vor; signiert wird in der Umgebung des Herausgebers, in der du
arbeitest, aber allein durch ihn; nach der Veröffentlichung folgt die Abnahme nach
Abschnitt 26.3.

Jede Version schließt du nach PROZESS.md Abschnitt 22.6 ab, ohne dass der Herausgeber
das eigens beauftragt:

1. Dateien, die der Herausgeber für die Version in die Entwicklungsumgebung kopiert
   hat und die inzwischen eingearbeitet sind, löschst du (ohne solche Dateien
   entfällt der Schritt).
2. Alle Änderungen und Entscheidungen arbeitest du in SPEC.md und PROMPT.md ein, so
   dass beide den abschließend implementierten Stand der neuesten Version
   beschreiben und als Vorlage für eine neue, eigenständige Entwicklung taugen;
   Überholtes streichst oder ersetzt du.
3. Das README für GitHub passt du an die neue Version an.
4. Du stellst die Version so weit fertig, wie du es allein auf GitHub kannst.
5. Zum Schluss bereitest du die Befehle zum Signieren und Freigeben vor.
