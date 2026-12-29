# FamilienWölkchen – Produktspezifikation

Aktuelle Softwareversion: **v2.11**. Stand: 30. Dezember 2026.
Repository: <https://github.com/diplomendstadium/FamilienWoelkchen>.
Arbeitsauftrag: [PROMPT.md](PROMPT.md).

Implementierungsstand: Alle Bestandteile dieser Spezifikation sind umgesetzt und
geprüft. Wo die Nachweise liegen und wie entwickelt, geprüft und freigegeben wird
(Abschnitte 22, 25 und 26), steht in [PROZESS.md](PROZESS.md); SPEC.md beschreibt
das Produkt.

## 0. Kernregeln

Dieser Abschnitt fasst die unverhandelbaren Regeln zusammen. Er wird vor jeder
Umsetzung gelesen, zusammen mit den der jeweiligen Stufe zugeordneten Abschnitten
(Abschnitt 22.2). Die ausführlichen Abschnitte gehen bei Detailfragen vor; ein
Widerspruch zwischen beiden ist ein Fehler, der dem Herausgeber gemeldet wird.

Vertrauen und Updates:

- Einziger Vertrauensanker für FamilienWölkchen-Freigaben ist der Release-Schlüssel
  mit Fingerprint `SHA256:DK6nxysu5WxUkUOh95H7zuizbvoKmk6ZGF+idXa1Mmo` (Abschnitt 5.6).
  Es gibt keinen Signatur-Bypass, keinen Fallback- oder Zusatzschlüssel und keinen
  Schlüsselwechsel über Update, Weboberfläche, API, CLI oder Konfiguration.
- Den privaten Signierschlüssel des Herausgebers nie anfordern, erzeugen oder
  verwenden. Signieren und Veröffentlichen führt allein der Herausgeber aus (Abschnitt 26).
- Testschlüssel existieren nur in der Testsuite und in Testbuilds; Testbuilds
  werden nie veröffentlicht, Releasebuilds enthalten ausschließlich den Release-Schlüssel
  (Abschnitt 5.7).
- U1-Updates nur mit gültiger Herausgebersignatur und nach der einstellbaren
  Verzögerung; U2-Updates nur über die im signierten Komponentenrahmen erlaubten
  authentischen Upstream-Wege (Abschnitt 18).

Abhängigkeiten (gilt für jede neue Version):

- Jede neue Version und jedes Update hebt alle Abhängigkeiten und gebündelten
  Komponenten auf den neuesten Stand: Go-Module und Toolchain, Etherpad mit seinen
  npm-Paketen und eigenen Overrides, die Mindestversionen im Komponentenrahmen und
  eingebettete Werkzeuge. Eigene Versionen nur für Aktualisierungen gibt es nicht.
- Sprünge über eine Hauptversion sind erlaubt, wenn die Tests bestehen; sonst bleibt
  die bisherige Version, und Begründung und Folgen stehen in den Release-Notes und im
  Bericht an den Herausgeber (Abschnitt 5.4).
- Mit jeder neuen Version wird kurz geprüft, ob alle eingesetzten kryptografischen
  Verfahren noch als sicher gelten (MUSS, Abschnitt 6.3). Das geschieht von selbst, ohne
  eigenen Auftrag.

Der Server ist ersetzbar (zentrales Prinzip, MUSS):

- Ein laufender Server lässt sich jederzeit neu installieren und aus einem aktuellen
  Vollbackup wiederherstellen, etwa über Nacht, ohne dass die Nutzer am nächsten Morgen
  etwas davon merken. **An keinem verbundenen Gerät ist etwas zu ändern:** Zugänge,
  App-Passwörter, Adressen, Schlüssel, Links und Einladungscodes gelten weiter
  (Abschnitt 17).
- Jeder dauerhafte Nutzerbestand gehört deshalb ins Vollbackup. Was nicht dazugehört,
  steht abschließend in Abschnitt 17.1 mit Grund, im Manifest und in der Oberfläche.
- Jede neue Funktion, die Nutzerdaten oder Zugänge speichert, bringt Sicherung,
  Wiederherstellung und deren Prüfung im Labor in derselben Version mit. Jede Version
  weist den ganzen Weg in einer VM nach (T77).
- Der Weg bleibt einfach: ein Download, eine Installation, ein Befehl.

Bedienung:

- Nach der Erstinstallation ist alles, was der Betreiber an einer laufenden Instanz
  tut, über die grafische Verwaltung bedienbar (MUSS). Ausnahmen gibt es nur nach der
  festen Liste in Abschnitt 3.3.2; neue Funktionen erhalten ihren Weg in der
  Verwaltung, ein Root-Befehl allein genügt nicht.
- Änderungen an den Werkzeugen (Abschnitt 10.1) und Lernspielen (Abschnitt 10.5)
  brechen nie die Kompatibilität mit vorhandenen Spiel- und Datenständen (MUSS):
  Jede neue Fassung liest jede Datei und jeden gespeicherten Stand einer früheren
  Fassung ohne Verlust. Ausnahmen gibt es nur, wenn der Herausgeber sie ausdrücklich
  verlangt; sie stehen dann in den Release-Notes.

Sicherheit und Datenschutz:

- Keine eigenen Kryptografieprotokolle, TOTP-Implementierungen, SMTP-Server oder
  DNS-Parser; etablierte Bibliotheken verwenden (Abschnitt 3.4).
- Keine dauerhaften öffentlichen Client-IP-, User-Agent-, Fingerprint- oder
  Querylogs; zulässig sind nur die in Abschnitt 8.1 ausdrücklich genannten Ausnahmen.
- Getrennte Zugänge mit Passwort und verpflichtendem TOTP für admin, mail und vpn;
  einziger Notfallweg ist der Root-Befehl aus Abschnitt 7.3, kein Webweg.
- Serverseitige Autorisierung, CSRF-Schutz, sichere Sitzungen und strenge
  Eingabeschemata für jede Aktion; keine Shellsteuerung aus Weboberflächen.
- Tor-Peers und Peers mit Ausgang über einen VPN-Anbieter haben einschließlich DNS
  und IPv6 keinen direkten Ausweichweg (Abschnitte 12.5 und 14).
- Keine automatische Löschung von Nutzdaten zur Platzgewinnung (Abschnitt 19).
- Keine stillen Funktionseinsparungen und keine unbelegten Versprechen; fehlende
  Möglichkeiten mit Ursache, Auswirkung und Abhilfe erklären.

Arbeitsweise:

- Bei Widerspruch zwischen PROMPT.md und SPEC.md gilt SPEC.md.
- Der Entwickleragent ändert SPEC.md, PROMPT.md und README.md eigenständig nur bei
  Statusangaben, Messwerten, konkret gewählten Versionen und Abhängigkeitslisten.
  Jede Änderung an Anforderungen, Grenzwerten, Umfang, Tests oder Vorgaben legt er
  zuerst als Vorschlag mit Optionen vor (Abschnitt 22.1).
- Nach jeder Stufe hält er an und legt einen Stufenbericht vor; die nächste Stufe
  beginnt erst nach Zustimmung des Herausgebers (Abschnitt 22.1).
- Nachrichten des Herausgebers unterbrechen laufende Arbeit nur auf ausdrücklichen
  Wunsch; sonst wird der begonnene Schritt erst beendet (Abschnitt 22.1).
- SPEC.md, PROMPT.md und README.md beschreiben ausschließlich die aktuelle Fassung
  (Abschnitt 24.1).
- Jede Version endet mit dem festen Abschluss aus Abschnitt 22.6 (Aufräumen
  bereitgestellter Dateien, SPEC.md, PROMPT.md und README nachführen, Freigabe auf
  GitHub vorbereiten, Signier- und Freigabebefehle für den Herausgeber); der
  Herausgeber muss ihn nicht eigens beauftragen.

## 1. Zweck, Geltung und Begriffe

FamilienWölkchen verwandelt einen frisch installierten, ausschließlich dafür
verwendeten Debian-13-vServer in eine kleine private Familiencloud. Eine Person
verwaltet die Installation. Familienmitglieder erhalten bei Bedarf eigene
Nextcloud-Konten, WireGuard-Gerätezugänge und Mailpostfächer. Nur Etherpad ist als Nutzdienst
absichtlich anonym und ohne Anmeldung öffentlich benutzbar. Auch die Startseite
und Anmeldeseiten sind öffentlich; das ist keine Freigabe ihrer Verwaltungsfunktionen.

Rollen: **Herausgeber** ist diplomendstadium. Er entwickelt FamilienWölkchen,
signiert dessen Freigaben (Abschnitt 5.6) und stellt den eigenen Code unter
der MIT-Lizenz bereit (Abschnitt 5.4).
**Betreiber** ist die Person, die eine Instanz auf ihrem eigenen vServer
installiert und verwaltet. FamilienWölkchen ist primär für den Eigengebrauch des
Herausgebers gedacht, soll aber auch von Dritten auf eigenen Servern betrieben
werden können. Jeder Betreiber vertraut damit dem Herausgeber: Eine Instanz
installiert jede gültig signierte FamilienWölkchen-Freigabe automatisch. Dieses
Vertrauensverhältnis und der unabhängige Fingerprint-Abgleich werden im README
für Dritte verständlich erklärt. Dokumentation, Fehlermeldungen und Installer
setzen kein Insiderwissen des Herausgebers voraus.

MUSS bezeichnet eine verbindliche Anforderung. SOLL bezeichnet das anzustrebende
Verhalten; jede Abweichung muss begründet und dokumentiert werden. KANN ist optional.
Eine geplante Eigenschaft gilt erst nach ihrem zugeordneten Test als nachgewiesen.

GB sind dezimale Nutzerangaben; GiB und MiB sind binäre technische Einheiten.
Die Schwellen des Festplattenschutzes liegen zwischen 4 und 2 GiB freiem Platz. Tatsächliche
Dateisystemgröße und MemTotal müssen gemessen werden.
Interne Zeitstempel sind UTC. Oberflächen, Berichte, Kalendergrenzen und
Wartungszeitpunkte verwenden Europe/Berlin einschließlich Sommerzeit.

## 2. Verbindliche Produktvorgaben und Einrichtungseingaben

### 2.1 Produktvorgaben

| ID | Vorgabe |
|---|---|
| E01 | Debian 13 für amd64 (x86-Prozessor) oder arm64 (ARM-Prozessor, etwa Hetzner CAX) auf einer vollwertigen VM bei einem beliebigen Anbieter; Standardprofil ungefähr zwei vCPU, 4 GB RAM und 40 GB Festplatte; reduziertes Profil mit 2 GB RAM und der gemessenen Komponentenauswahl (Abschnitte 3.3.1, 20); öffentliche IPv4 Pflicht, IPv6 optional; Referenz- und Testplattform ist Hetzner, Standort Deutschland |
| E02 | Ungefähr drei Nextcloud-Nutzer und 20 GB Dateien; eine verwaltende Person |
| E03 | admin., mail. und vpn. sind öffentlich per HTTPS erreichbar |
| E04 | Für diese drei Verwaltungsoberflächen sind getrennte Passwörter und verpflichtendes TOTP vorgeschrieben |
| E05 | Eigener Mailserver für ungefähr drei Maildomains einschließlich der Hauptdomain und fünf Mails täglich; ein Sammelpostfach für alle Aliase aller Domains ohne eigenes Postfach, dazu einzelne Alias-Postfächer mit genau einem Alias; Abruf per IMAP, Versand per Submission; keine Weiterleitung an externe Postfächer, kein Webmail (Abschnitt 15) |
| E06 | Antworten aus dem Sammelpostfach verwenden automatisch den Alias, an den die beantwortete Mail ging; die dafür nötige Zuordnung von Message-ID-Prüfwert zu Alias gilt 90 Tage (Abschnitt 15.3) |
| E07 | Mailinhalte nur mit TLS; SMTP-Aushandlung bis STARTTLS darf auf Port 25 unverschlüsselt erfolgen; IMAP und Submission nur mit TLS ab Verbindungsbeginn; ausgehend immer verschlüsselt, strenge Zertifikatsprüfung für Ziele mit DANE oder MTA-STS (Abschnitt 15.5); Zustellprobleme ohne TLS werden akzeptiert |
| E08 | Torrent-Verkehr wird bestmöglich gesperrt; keine Zusage lückenloser Erkennung |
| E09 | Vollbackups verschlüsselt direkt herunterladen; kleine ausgewählte Backups maximal 48 Stunden lokal abrufbar |
| E10 | Tägliche automatische Wartung ab 04:00 Uhr Europe/Berlin; kurze Dienstunterbrechungen sind zulässig |
| E11 | Etherpad öffentlich ohne Login; Zugriff über erratbare Padnamen ist zulässig |
| E12 | Neue Pads erhalten den einfachen Erklärungstext aus Abschnitt 11 |
| E13 | Installation und Updates von FamilienWölkchen selbst benötigen eine gültige OpenSSH-Signatur des fest hinterlegten Herausgeberschlüssels und vollständige Artefaktprüfung; Debian-Pakete und externe Komponenten werden ohne Herausgebersignatur über ihre eigenen authentischen Bezugswege schnellstmöglich aktualisiert (Abschnitt 18) |
| E14 | Erste Softwarefreigabe v1.0; Versionsschema ausschließlich vX.Y mit zwei beliebig großen Ganzzahlen; Freigaben haben keine Gültigkeitsfrist für Updates oder Neuinstallationen |
| E15 | Jede fehlende zwingende Installationsvoraussetzung führt sofort zum Abbruch mit konkreter Hilfe; korrektes Domain-DNS ist obligatorisch; Port 25 wird ein- und ausgehend geprüft, ein Problem führt zu einer deutlichen Warnung und bis zur Behebung inaktivem Mailempfang und -versand statt zum Abbruch (Abschnitt 9.2) |
| E16 | Einziger akzeptierter Release-Schlüssel ist `ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPGq8HBs2FY0oY1P3J0f3RTCerSrCauABqa1vi09OP6k` mit Fingerprint `SHA256:DK6nxysu5WxUkUOh95H7zuizbvoKmk6ZGF+idXa1Mmo` (Abschnitt 5.6) |
| E17 | Die Hauptdomain der Instanz erscheint automatisch als Maildomain; ihre Aliase und Postfächer sind wie bei jeder anderen Maildomain steuerbar (Abschnitt 15.1) |
| E18 | Etherpad, DNS-Filterlisten und Tor-Modus sind bewusst abwählbar; Zielplattform für das vollständige Profil ist ungefähr 4 GB RAM; das reduzierte Profil auf 2 GB RAM nennt die gemessene Komponentenauswahl (Abschnitte 3.1, 3.3.1, 20) |
| E19 | Nextcloud wird durch Härtung statt zusätzlicher ruhender Verschlüsselung geschützt: verpflichtendes TOTP für alle Konten, öffentliche Linkfreigaben nur mit Passwort (eigene Mindestlänge, Standard 12 Zeichen) und Ablaufdatum von höchstens 14 Tagen, Föderation abgeschaltet, kein Mailversand durch Nextcloud (Abschnitte 10.2, 10.4) |
| E20 | Neue FamilienWölkchen-Freigaben (U1) installiert die Instanz automatisch erst nach einer einstellbaren Verzögerung, Standard drei Tage ab dem ersten Sichten; manuell jederzeit sofort (Abschnitt 18.2) |
| E21 | Der Server benachrichtigt den Betreiber bei wichtigen Ereignissen per Mail in das Sammelpostfach und auf Wunsch zusätzlich an eine bestätigte externe Adresse (Abschnitt 16.4) |
| E22 | Einziger Notfallweg für verlorene Verwaltungszugänge ist ein Root-Befehl auf dem Server; es gibt keinen Webweg (Abschnitt 7.3) |
| E23 | Jedes Postfach hat standardmäßig 1 GB Speicherkontingent und eine Versandgrenze von 50 Mails je Tag; beide sind je Postfach in der Mailoberfläche änderbar (Abschnitt 15.2) |
| E24 | Die Basisprüfung gegen Spam lehnt bei einem Treffer während SMTP ab; alle übrigen Mails werden in den Posteingang zugestellt, ohne Spamordner (Abschnitt 15.6) |

### 2.2 Einrichtungseingaben

Die Vorprüfung ermittelt oder erfragt Hauptdomain, benötigte A-/AAAA-Einträge,
vorhandenen administrativen SSH-Public-Key und gegebenenfalls Zertifikatskontakt.
Der Release-Schlüssel des Herausgebers ist keine Einrichtungseingabe: Er ist nach
Abschnitt 5.6 fest im Produkt enthalten. Der Installer zeigt dessen SHA256-
Fingerprint zur Bestätigung an und bietet keine Eingabe eines anderen Schlüssels;
der eigentliche Echtheitsnachweis ist die Prüfung des Startskripts vor dem ersten
Ausführen (Abschnitt 5.8). Die Vorprüfung prüft das unterstützte Systemprofil und
die Netzwerkvoraussetzungen aus Abschnitt 9, bevor die Installation dauerhafte
Änderungen vornimmt.

FamilienWölkchen ist anbieterunabhängig. Die Vorprüfung testet Eigenschaften,
nicht Anbieternamen: vollwertige VM mit eigenem Kernel (kein Container-vServer
wie OpenVZ oder LXC), Debian 13 für amd64 oder arm64, feste öffentliche IPv4, Port 25 ein- und
ausgehend sowie die übrigen Voraussetzungen aus Abschnitt 9.2. Anbieterspezifisches
Wissen, etwa zur Port-25-Freigabe oder zum Setzen von Reverse-DNS, erscheint nur
als Hinweis in der Fehlerhilfe; Hetzner ist dafür der erste dokumentierte Anbieter.

Der Referenzserver des Herausgebers verfügt über eine Freigabe des ausgehenden
Ports 25; bei anderen Anbietern oder neuen Konten kann eine Freigabe nötig sein.
Der Installer prüft die tatsächliche Funktion in jedem Fall; eine Anbieterangabe
ersetzt keinen Verbindungstest. Ein Problem mit Port 25, eingehend oder ausgehend,
bricht die Installation nicht ab: Der Installer warnt deutlich mit Ursache und
Abhilfe, der Mailserver wird installiert, Mailempfang und -versand bleiben aber
inaktiv, bis beide Richtungen nachgewiesen sind (Abschnitte 9.2, 15.1). Fehlende DNS-Voraussetzungen gewählter
Komponenten dürfen nicht durch Weglassen umgangen werden; der Mailserver ist nicht
abwählbar (Abschnitt 3.3).

Hauptdomain und SSH-Port bleiben nach der Erstinstallation fest. Die IPv6-Wahl lässt
sich später nur im Terminal umschalten (Abschnitt 3.3.2); eine Wiederholung ohne
`--ipv6` übernimmt die gespeicherte Wahl.

Maildomains, Postfächer und Backup-Empfänger werden im Installer oder im
geschützten grafischen Einrichtungsablauf konfiguriert. Eine Maildomain nimmt
Mails erst nach Domainbestätigung und bestandener DNS-Prüfung an.
Diese fachliche Einrichtung setzt erfolgreich geprüfte System- und
Netzwerkvoraussetzungen voraus. Konkrete Korrekturen im DNS-/Hostingkonto werden
dem Betreiber erklärt; die Installation setzt keine ungefragte Anbieterberechtigung voraus.

### 2.3 Zeit- und Löschregeln

Pads: zwei Kalendermonate nach letzter Bearbeitung; Pads ohne echte Inhaltsänderung
nach der Neuanlage 24 Stunden nach Anlage. Absenderzuordnungen: 90 Tage
nach Zustellung der zugehörigen Mail; Mails in Postfächern bis zur Löschung durch
den Nutzer. VPN-Verkehr: gleitend 14 mal 24 Stunden.
Keine automatische Löschung von Nutzdaten zur Platzgewinnung und kein E-Mail-
Recovery der selbst gebauten Verwaltungskonten; einziger Notfallweg ist der
Root-Befehl aus Abschnitt 7.3. Fristen und Sicherungsausnahmen
werden nach den jeweiligen Fachabschnitten umgesetzt und getestet.

## 3. Prioritäten, Grenzen und ausgeschlossene Zusagen

### 3.1 Konfliktregeln

Reihenfolge: Sicherheit > Datenschutz > Verfügbarkeit > einfache Bedienung >
Ressourcenverbrauch. Keine Sicherheitseigenschaft wegen des kleinen Servers
abschalten. Das vollständige Profil zielt auf ungefähr 4 GB RAM. Ein reduziertes
Profil mit 2 GB RAM wird unterstützt, soweit Messungen es belegen; die Dokumentation
nennt dafür die gemessene Komponentenauswahl (Abschnitte 3.3.1, 20.1).

Zwei begrenzte Ausnahmen gelten: Die konkret spezifizierten Statistiken haben
Vorrang vor der vollständigen Vermeidung ihrer notwendigen Metadaten. Vorhandene
Backups behalten ihre Fristen trotz einer Löschung im Livebetrieb. Daraus folgt
keine Erlaubnis für zusätzliche Analytik oder unbegrenzte Aufbewahrung.

### 3.2 Vertrauens- und Angriffsmodell

Zu berücksichtigen sind anonyme Internetangreifer, automatisierte Passwortversuche,
Ressourcenmissbrauch, präparierte Mails und Pads, manipulierte URLs und Dateinamen,
kompromittierte einzelne Anwendungen, fehlerhafte Updates und ein voller Datenträger.
Ausdrücklich zu berücksichtigen ist eine Manipulation des GitHub-Repositorys, des
GitHub-Kontos, von Release-Assets oder des Downloadwegs: Sie darf auf bestehenden
Instanzen weder Code ausführen noch Bezugsquellen oder Vertrauensanker ändern.
Für eine Neuinstallation schützt davor nur der unabhängige Fingerprint-Abgleich
(Abschnitt 5.6); das wird im README hervorgehoben.
Webbrowser und API-Eingaben sind nicht vertrauenswürdig. Ein Login ersetzt keine
serverseitige Autorisierung. Quell-IP-Header sind nur vom eigenen Frontend vertrauenswürdig.

Host-Kernel, Root-Zugang, Hypervisor und Betreiberkonsole sind gemeinsame
Vertrauensanker. Eine Root- oder Hypervisor-Kompromittierung kann die Installation
vollständig gefährden. Deshalb sind der Notfallbefehl für Zugänge (Abschnitt 7.3)
und das Live-Mitlesen von Rohausgaben (Abschnitt 8.2) Root vorbehalten und nie
über Weboberflächen, APIs oder den Broker erreichbar. Ein einzelner vServer bietet keine Hochverfügbarkeit bei
Host-, Kernel-, Netzwerk- oder gemeinsamem TLS-Frontend-Ausfall. Gefordert ist die
Isolation von Anwendungsfehlern und eine geordnete Wiederherstellung, keine
physikalisch unabhängige Verfügbarkeit aller Funktionen.

Kein allgemeines UDP über Tor, keine garantierte Torrent-Erkennung, kein vollständiger
Schutz vor einer gesättigten Internetanbindung und keine Garantie physischer
Löschung aus SSDs, Anbieter-Snapshots oder fremden Kopien. Ein VPN-Tor-Modus ersetzt
keinen speziell für Anonymität konfigurierten Browser.

### 3.3 Umfang des ersten Gesamtprofils

Enthalten sind Startseite, Nextcloud mit Notizen, Etherpad, die Lernspiele
1x1-Trainer und Erdkundig mit Konten für Kinder, Mailserver mit
Aliasen, Sammelpostfach und Alias-Postfächern (IMAP und Submission), WireGuard mit
DNS-Filter, Tor-Modus und Ausgang über einen VPN-Anbieter, Verwaltung, Statistiken, Selbsttests, Updates, Sicherung
und Wiederherstellung. Keine zusätzliche Office-Suite, Videokonferenzplattform,
Groupware, öffentliche Registrierung, Webmail, POP3, Mailweiterleitung an externe
Postfächer, inhaltsbasierter Spamfilter, Tor-Exit-Relay oder automatische
Anbieter-Kontoverwaltung. Webmail wird generell nicht angeboten.
Das System verwendet Tor als Client; es betreibt keinen öffentlichen Tor-Exit.

#### 3.3.1 Wählbare Komponenten

Pflicht sind Startseite und Verwaltung, Mail und WireGuard; alle übrigen
Komponenten wählt der Betreiber bei der Erstinstallation ausdrücklich und ändert die
Wahl später im Adminpanel. Ein Update behält Nextcloud auf Installationen, deren
Zustand sie nicht ausdrücklich abwählt (der Installationszustand führt nur ein
verneintes Feld `ohne_nextcloud`). Bedarf und Zusagen jeder Komponente stehen an
genau einer Stelle, im Komponentenregister `internal/bedarf`; Vorprüfung,
Installer, Broker und Adminbereich leiten daraus ab:

**Wahl bei der Erstinstallation.** Nach der Hauptdomain fragt der Installer im
Terminal jede wählbare Komponente einzeln mit „ja“ oder „nein“ ab; es gibt keine
Vorgabe, eine leere oder andere Antwort wird wiederholt, das Ende der Eingabe gilt als
nein. Jede Frage nennt Zweck, zusätzlichen DNS-Namen (oder keinen), geplanten
Arbeitsspeicher im Profil des Servers und Plattenbedarf. Danach zeigt er eine
Zusammenfassung mit dem geplanten Arbeitsspeicher und verlangt die Bestätigung; „nein“
bietet eine neue Wahl an oder bricht ohne Änderung ab. Passt die Wahl nicht in den
Arbeitsspeicher (Grundbedarf der Pflichtbestandteile, Bedarf der gewählten Komponenten
und 256 MiB Reserve über MemTotal), fragt er erneut. Ohne Terminal
(`--nicht-interaktiv`) ist `--komponenten LISTE` Pflicht: `keine` oder die IDs
`nextcloud`, `etherpad`, `lernspiele`, `dnsfilter`, `tor`, `torfreigaben`, `xmpp` und `gps` mit Komma getrennt
(`keine` heißt auch: ohne Nextcloud); unbekannte oder
doppelte IDs und eine Wahl über dem Arbeitsspeicher brechen vor jeder Änderung ab.
`--komponenten` gilt nur für die Erstinstallation, auch wenn eine abgebrochene
Erstinstallation mit demselben Aufruf fortsetzt; auf einer eingerichteten
Installation verweist der Installer auf den Adminbereich. Die bis v1.10 vorhandenen
Schalter `--ohne-etherpad`, `--ohne-lernspiele`, `--ohne-tor` und `--ohne-dnsfilter`
enden mit einem Hinweis auf `--komponenten`. Die Vorprüfung prüft nur die DNS-Namen
gewählter Komponenten. Ein Update übernimmt die bestehende Wahl.

**Neue Komponenten bei einem Update.** Bringt ein Update eine wählbare Komponente
zum ersten Mal mit, schaltet es sie ein, wenn alle Voraussetzungen passen: ihr
DNS-Name zeigt über den lokalen Resolver auf den Server, die bisherige Wahl passt
zusammen mit ihr in den Arbeitsspeicher (Rechnung wie oben), und für ihren
Speicherbereich bleibt neben den freizuhaltenden Posten des Plattenplans genug
Platz (Abschnitt 19.1). Fehlt eine Voraussetzung, bleibt sie aus; der Grund steht im
Adminbereich bei der Komponente, im Selbsttest und als Hinweis in der
Fehlerübersicht, bis der Betreiber sie wählt. Das Update selbst hält eine fehlende
Voraussetzung nie auf.

| Komponente (ID) | Arbeitsspeicher 2 GB / 4 GB | Platz |
|---|---|---|
| Pflichtbestandteile zusammen | 344 MiB | – |
| Nextcloud mit Notizen (`nextcloud`, cloud.) | 496 / 576 MiB | eigenes Volume, mindestens 5 GB, Größe wählbar, vergrößerbar |
| Etherpad (`etherpad`, pad.) | 300 / 380 MiB | 500 MB Volume, vergrößerbar |
| Lernspiele (`lernspiele`, lernen.) | 64 MiB | unter 50 MB |
| DNS-Filterlisten (`dnsfilter`) | 200 MiB | etwa 100 MB |
| Tor-Modus (`tor`) | 64 MiB | etwa 50 MB |
| Tor-Freigaben (`torfreigaben`, tor.) | 160 MiB | 500 MB Volume, vergrößerbar |
| XMPP (`xmpp`, xmpp. und gruppen.xmpp.) | 128 / 160 MiB | 500 MB Volume, vergrößerbar |
| GPS (`gps`, gps.) | 96 MiB | 1,5 GB für die Karte von Deutschland |

Pflichtbestandteile und Nextcloud zusammen ergeben 840 / 920 MiB. Die Volumes von Etherpad, Tor-Freigaben und XMPP beginnen mit
500 MB und wachsen im Adminbereich in Schritten von 0,5 GB. Ein Update verkleinert
Volumes in der Standardgröße älterer Installationen (Etherpad 1 GiB, Tor-Freigaben
und XMPP 1 GB) auf 500 MB, wenn höchstens 300 MB belegt sind (Dienste gestoppt, `e2fsck`,
`resize2fs`, Datei gekürzt); vergrößerte Volumes bleiben unverändert, ein
Fehlschlag lässt das Volume nutzbar und hält das Update nicht auf.

Die Werte sind Planungswerte aus den Messungen in S9 einschließlich kurzer Spitzen
(Abschnitt 20.1) und werden im Labor jeder Version bestätigt. Auf einem Server mit
2 GB passen alle Komponenten zusammen nicht in den Arbeitsspeicher: Wer dort XMPP
wählt, lässt eine andere wählbare Komponente weg (etwa Etherpad).

Wirkung beim späteren Abwählen:

| Komponente | Pflicht oder wählbar | Wirkung beim Abwählen |
|---|---|---|
| Startseite, Adminpanel, Selbsttests, Updates, Sicherung, Speicherschutz, Firewall | Pflicht | – |
| Nextcloud mit Notizen | Wählbar | Erst nach Häkchen, eingetipptem „Nextcloud löschen“ und frischer Bestätigung; Datenbank, Datenvolume mit allen Dateien, Konfiguration und Programmcode werden gelöscht; PHP-FPM, Hintergrundjobs, MariaDB und Valkey gestoppt, die Debian-Dienste maskiert (Pakete bleiben installiert); cloud. muss nicht im DNS stehen und wird nicht ausgeliefert; kleine Sicherungen enthalten Nextcloud nicht mehr |
| Mailserver | Pflicht; bei Port-25-Problem installiert, Mailempfang und -versand inaktiv | – |
| WireGuard-VPN | Pflicht | – |
| Etherpad | Wählbar | Erst nach ausdrücklicher Bestätigung; alle Pads werden aus dem Livebestand gelöscht; Dienst gestoppt und deaktiviert; pad. muss nicht im DNS stehen und wird nicht ausgeliefert |
| DNS-Filterlisten | Wählbar | Keine Sperrlisten geladen; der verschlüsselte DNS-Weiterleiter für VPN-Peers bleibt aktiv, ohne unverschlüsselten Fallback |
| Tor-Modus | Wählbar | Tor-Dienst gestoppt; Peers im Tor-Modus bleiben gesperrt, bis sie auf normal umgestellt werden oder Tor wieder aktiv ist; nie stilles Umschalten auf direkten Verkehr |
| Tor-Freigaben (Abschnitt 10.6) | Wählbar | Erst nach ausdrücklicher Bestätigung; alle Freigaben, verschlüsselten Dateien, Onion-Schlüssel und der Zugang unter tor. werden gelöscht, das Volume wird entfernt; Dienste gestoppt und deaktiviert; tor. muss nicht im DNS stehen und wird nicht ausgeliefert |
| XMPP (Abschnitt 10.7) | Wählbar | Erst nach ausdrücklicher Bestätigung; alle Konten, Kontaktlisten, Gruppenchats, wartenden Nachrichten, Uploads, Blöcke und die PIN werden gelöscht, das Volume wird entfernt; Dienste gestoppt und deaktiviert; die Ports 5222, 5223 und 5269 schließen; xmpp. und gruppen.xmpp. müssen nicht im DNS stehen und werden nicht ausgeliefert |
| GPS (Abschnitt 10.8) | Wählbar | Erst nach ausdrücklicher Bestätigung; alle Geräte, Standorte, Freigabelinks, die Karte und der Zugang unter gps. werden gelöscht; Dienste gestoppt und deaktiviert; gps. muss nicht im DNS stehen und wird nicht ausgeliefert |
| Lernspiele (1x1-Trainer, Erdkundig; Abschnitt 10.5) | Wählbar | Erst nach ausdrücklicher Bestätigung; alle Konten, Spielstände und Einladungscodes werden gelöscht; Dienst gestoppt und deaktiviert; lernen. muss nicht im DNS stehen und wird nicht ausgeliefert; die früheren Adressen unter `/werkzeuge/` leiten nicht mehr weiter |

Regeln: Abwählen ist immer eine bewusste, angezeigte Entscheidung des Betreibers,
nie eine automatische Einsparung. Adminpanel und Startseite zeigen nur gewählte
Komponenten als aktiv. Abwählen löscht keine Daten unbemerkt: Vor dem Abwählen
von Etherpad zeigt das Adminpanel die Zahl der betroffenen Pads, empfiehlt ein
vorheriges Backup und verlangt die frische Bestätigung aus Abschnitt 7.4. Danach
werden alle Pads samt Revisionen, Chat, Autorenbezügen und Statistik aus dem
Livebestand gelöscht, bevor der Dienst stoppt; vorhandene Backups behalten ihre
Fristen (Abschnitt 17). Reaktivieren beginnt mit leerem Padbestand. Vorprüfung, Selbsttest, Backup und
Updates berücksichtigen nur gewählte Komponenten. Reaktivieren startet die
betroffenen Vorprüfungen (etwa DNS für pad.) erneut. Etherpad wird im Adminpanel
ab- und wieder gewählt. Die Wiederwahl verlangt das Häkchen „Der DNS-Eintrag für
pad. ist gesetzt“ und eine frische Bestätigung und läuft als Auftrag
`etherpad-anwahl` des Jobausführers: Er ruft den installierten Installer ohne
Rückfragen mit `install --mit-etherpad --nicht-interaktiv --ohne-netzaenderung` auf,
also mit Vorprüfung von pad. (DNS, Zertifikat), Volume, Etherpad und
Caddy-Konfiguration; fehlt Node.js, installiert der Paketschritt es nach. Scheitert
die Vorprüfung, ist nichts verändert; die Etherpad-Seite zeigt die nicht bestandenen
Punkte mit Beobachtung und Abhilfe. Bricht die Einrichtung danach ab, zeigt die
Seite Schritt, Ursache und Abhilfe aus der Installerausgabe; die Installation ist
dann als unvollständig markiert, und eine erneute Wahl im Adminbereich setzt sie
fort (zugelassen, solange Etherpad gewählt ist und Netz und Zugänge eingerichtet
sind). `pad.` gilt für die Zertifikatsprüfung der Vorprüfung als neuer Name, bis
der Schritt Etherpad erledigt ist. Würde
die Wiederwahl Firewall oder SSH ändern, bricht sie vor jeder Änderung ab und nennt
den Weg im Terminal (`sudo familienwoelkchen install --mit-etherpad`), der als
Ausweichweg bestehen bleibt. Während des Auftrags läuft keine Ausfallmeldung
(Abschnitt 16.4); nach Erfolg steht `ETHERPAD_GEWAEHLT` in der Fehlerübersicht.
Die DNS-Filterlisten werden im Adminpanel mit ausdrücklichem Häkchen und frischer
Bestätigung abgewählt und ohne erneute Bestätigung wieder gewählt; solange sie
abgewählt sind, bleibt ein Hinweis in der Fehlerübersicht offen.
Die Lernspiele werden nach der Erstinstallation nur im Adminpanel (Reiter
„Lernspiele“) ab- und wieder gewählt. Die Abwahl verlangt das Häkchen „Ich habe verstanden, dass alle
Konten gelöscht werden“ und eine frische Bestätigung und läuft als Auftrag
`lernen-abwahl`: Zuerst enden Host und Weiterleitungen in Caddy, dann stoppt der
Dienst, dann wird seine Datenbank gelöscht (`LERNEN_ABGEWAEHLT` bleibt als Hinweis
offen). Die Wiederwahl braucht keine frische Bestätigung und läuft als Auftrag
`lernen-anwahl`; sie beginnt ohne Konten. Anders als bei Etherpad hält ein fehlender
DNS-Eintrag für lernen. weder Wiederwahl noch Update auf (Abschnitt 10.5).
Die Tor-Freigaben werden nach der Erstinstallation nur im Adminpanel (Reiter
„Tor-Freigaben“) ab- und wieder gewählt. Die Abwahl verlangt das Häkchen „Ich habe
verstanden, dass alle Freigaben und der Zugang gelöscht werden“ und eine frische
Bestätigung und läuft als Auftrag `tordateien-abwahl`: Zuerst endet `tor.` in Caddy,
dann stoppen Verwaltung, Onion-Instanz und Ablage, dann werden Datenbank,
Chiffrate, Onion-Schlüssel, Volume und die Zugangsdatenbank gelöscht
(`TORDATEIEN_ABGEWAEHLT` bleibt als Hinweis offen). Die Wahl braucht keine frische
Bestätigung, prüft Arbeitsspeicher und Platz wie ein Update und läuft als Auftrag
`tordateien-anwahl`; sie beginnt leer, und der Zugang unter tor. bekommt sein
erstes Passwort mit `sudo familienwoelkchen account-reset tor` (Abschnitt 10.6).
XMPP wird nach der Erstinstallation nur im Adminpanel (Reiter „XMPP“) ab- und wieder
gewählt, mit denselben Regeln wie die Tor-Freigaben (Aufträge `xmpp-abwahl` und
`xmpp-anwahl`, Häkchen „Ich habe verstanden, dass alle Konten und Nachrichten
gelöscht werden“, `XMPP_ABGEWAEHLT`); Wahl und Abwahl öffnen und schließen nur die
festen Ports der Komponente (Abschnitt 10.7). Fehlt bei einem Update eine
Voraussetzung, steht `XMPP_UPDATE_AUS` mit dem Grund in der Fehlerübersicht.
GPS wird nach der Erstinstallation nur im Adminpanel (Reiter „GPS“) ab- und wieder
gewählt, mit denselben Regeln wie die Tor-Freigaben (Aufträge `gps-abwahl` und
`gps-anwahl`, Häkchen „Ich habe verstanden, dass alle Geräte, Standorte und der Zugang
gelöscht werden“, `GPS_ABGEWAEHLT`, `GPS_UPDATE_AUS`); das erste Passwort setzt
`sudo familienwoelkchen account-reset gps` (Abschnitt 10.8).
Nextcloud wird nach der Erstinstallation nur im Adminpanel (Reiter „Nextcloud“) ab-
und wieder gewählt. Die Wahl verlangt eine Größe (mindestens 5 GB; der Broker prüft
sie gegen den freien Platz, neben dem der Rest des Plattenplans und 1 GiB für den
Programmcode frei bleiben), das Häkchen „Der DNS-Eintrag für cloud. ist gesetzt“ und
eine frische Bestätigung. Sie läuft als Auftrag `nextcloud-anwahl`: Der
Jobausführer prüft den Arbeitsspeicher wie bei der Erstinstallation und ruft
`install --mit-nextcloud --nextcloud-gb N --nicht-interaktiv --ohne-netzaenderung`
auf, also mit Vorprüfung von cloud.; Ergebnisse und Abbrüche zeigt die Seite wie bei
Etherpad, nach Erfolg steht `NEXTCLOUD_GEWAEHLT` in der Fehlerübersicht. Den ersten
Zugang „hausmeister“ setzt wie bei den Tor-Freigaben
`sudo familienwoelkchen account-reset nextcloud-hausmeister`; so liegt kein
Passwort in der Auftragsdatenbank. Die Abwahl verlangt das Häkchen „Ich habe
verstanden, dass alle Daten in Nextcloud gelöscht werden“, das eingetippte
„Nextcloud löschen“, eine frische Bestätigung und nennt vorher das Vollbackup als
Weg, die Daten zu behalten. Sie läuft als Auftrag `nextcloud-abwahl`: Zuerst
stoppen Hintergrundjobs und PHP-FPM, dann wird die Datenbank gelöscht, dann das
Volume ausgehängt und mit Konfiguration und Code entfernt; zuletzt schreibt sie
Caddyfile und Startseite ohne cloud. (`NEXTCLOUD_ABGEWAEHLT` bleibt als Warnung
offen). Ohne Nextcloud gibt es keinen DNS-Namen und kein Zertifikat für cloud.,
keinen Startseitenlink, keine Selbsttests, Updates, Ausfallmeldungen und
Sicherungsanteile von Nextcloud; eine Sicherung mit Nextcloud lässt sich erst nach
erneuter Wahl zurückspielen.
Sicherheitsregeln einer
Komponente gelten unverändert, solange sie gewählt ist.

#### 3.3.2 Bedienung über die Verwaltung und feste Ausnahmen

Nach der Erstinstallation muss alles, was der Betreiber an einer laufenden Instanz
tut, über die grafische Verwaltung gehen: Komponenten wählen und abwählen,
Erscheinungsbild, Impressum, Maildomains, Postfächer und Aliase, VPN-Geräte und
-Anbieter, Sicherungen, Updates, Speicher vergrößern, Fehlerübersicht und
Benachrichtigungen. Neue Funktionen erhalten ihren Weg in der Verwaltung; ein
Root-Befehl allein genügt nicht. Root-Befehle für dieselben Aufgaben (etwa
`install --mit-etherpad`, `nextcloud volume-vergroessern`) dürfen als Ausweichweg
bestehen bleiben. Ausnahmen sind ausschließlich:

| Ausnahme | Grund | Weg im Terminal |
|---|---|---|
| Notfall-Zurücksetzen eines Verwaltungszugangs, des Nextcloud-Kontos hausmeister oder des zweiten Faktors eines Nextcloud-Kontos | Ein Webweg wäre ein Umweg um Passwort und TOTP (Abschnitt 7.3) | `account-reset`, `nextcloud faktor-zuruecksetzen` |
| Bestätigung einer Firewall- oder SSH-Änderung | Nur eine zweite, neue SSH-Verbindung zeigt, dass der Zugang weiter funktioniert (Abschnitt 9.4) | `install --ssh-bestaetigen`, `update --netz-bestaetigen` |
| Sicherungsschlüssel erzeugen oder ändern | Wer nur die Adminoberfläche übernimmt, darf Sicherungen nicht für sich selbst verschlüsseln lassen (Abschnitt 17.1) | `sicherungsschluessel neu`, `sicherungsschluessel eintragen` |
| Wiederherstellung auf einem neuen Server | Dort gibt es noch keine Verwaltung (Abschnitt 17.5) | `restore --archiv` |
| IPv6 nachträglich ein- oder ausschalten | Ändert Firewall und SSH und verlangt deshalb die Bestätigung aus einer zweiten SSH-Verbindung | `install --ipv6 ja` bzw. `nein` |
| Live-Diagnose von Rohausgaben | Rohausgaben dürfen keinen Webweg haben (Abschnitte 8.2, A39) | `diagnose` |

**IPv6 umschalten.** `sudo familienwoelkchen install --ipv6 ja` (oder `nein`) auf
einer bestehenden Installation schaltet IPv6 um. Das geht nur im Terminal mit
Rückfrage; mit `--nicht-interaktiv` (außer zusammen mit `--check`), `--aktualisieren`
oder `--ohne-netzaenderung` lehnt der Installer ab, ohne etwas zu verändern. Vorher
nennt er die nötigen DNS-Änderungen: zum Einschalten AAAA-Einträge für alle Namen
(Hauptdomain, www, cloud, mail, vpn, admin, pad falls gewählt, lernen falls aktiv), `v6check.` nur mit
AAAA und den PTR der IPv6 auf mail.HAUPTDOMAIN; zum Ausschalten das Entfernen aller
AAAA-Einträge. Die Vorprüfung prüft das mit der neuen Wahl, bevor etwas verändert
wird, und nennt bei einem Fehler `familienwoelkchen install --check --ipv6 ja` als
Wiederholungsbefehl. Danach richtet die Installation alle Dienste mit der neuen Wahl
neu ein (Resolver, Caddy, Postfix, Dovecot, VPN, DNS-Filter, Firewall, SSH); die
Firewall-/SSH-Änderung wird aus einer zweiten SSH-Verbindung bestätigt und sonst nach
der Frist zurückgenommen. Die VPN-Seite der Verwaltung nennt den Befehl, solange der
Server ohne IPv6 läuft.

### 3.4 Verbindliche Implementierungsregeln

1. Keine eigenen Kryptografieprotokolle, Hashverfahren, TOTP-Implementierungen,
   SMTP-Server oder DNS-Protokollparser. Etablierte Bibliotheken und OpenSSH verwenden.
2. Anmeldepasswörter nur als geeignete Prüfwerte speichern. Notwendige
   Dienstschlüssel getrennt schützen; Nextclouds reversible Passwortkopien abschalten.
3. SSH nur per Schlüssel; keine öffentlichen internen Verwaltungs-Backends und
   keine frei ausführbaren Shellbefehle aus Weboberflächen.
4. Getrennte UIDs, Datenbanken, Dateirechte, Sandboxen und Ressourcenbudgets.
   Ein lokaler Broker prüft privilegierte Aktionen über eine enge Operationsliste.
5. Keine dauerhaften öffentlichen Client-IP-, User-Agent-, Fingerprint- oder
   Querylogs, auch nicht in Authentifizierungsdaten, WAL, Swap, Dumps und Backups.
   Zulässig sind nur die in Abschnitt 8.1 ausdrücklich genannten Ausnahmen.
6. Flüchtige begrenzte Ratenbegrenzer vor teuren Prüfungen. Keinen nativen
   persistenten IP-Versuchsschutz ungeprüft übernehmen.
7. Alle Browserressourcen selbst hosten; keine Telemetrie und keine fremden Captchas.
8. Tor-Peers und Peers mit Ausgang über einen VPN-Anbieter haben einschließlich DNS
   und IPv6 keinen direkten Ausweichweg.
9. Serverseitige Autorisierung, CSRF-Schutz, sichere Sitzungen und strenge
   Eingabeschemata gelten für jede Aktion.
10. U1-Updates benötigen stets die gültige Herausgebersignatur und sämtliche
    Integritäts-/Kompatibilitätsprüfungen; U2-Updates die Prüfungen ihres Upstreams
    innerhalb des signierten Komponentenrahmens (Abschnitt 18). Weder ein Knopf
    noch ein CLI-Flag darf diese Prüfungen abschalten.
11. Gepflegte Open-Source-Projekte integrieren; selbst nur die benötigte Verwaltung,
    eng begrenzte Adapter und die ausdrücklich beschriebenen Ergänzungen entwickeln.
    Jede zusätzliche Abhängigkeit durch geringeren Aufwand oder geringeres Risiko
    begründen und die Lizenzregeln aus Abschnitt 5.4 einhalten.
12. Nicht erreichbare Eigenschaften nicht versprechen. Fehlende Möglichkeiten mit
    Ursache, Auswirkung und Abhilfe erklären.

## 4. Anforderungen und Nachverfolgbarkeit

| ID | Muss-Anforderung | Hauptabnahme |
|---|---|---|
| A01 | Wiederholbar ausführbare Installation auf frischem Debian 13 mit sofortigem Abbruch bei fehlenden Voraussetzungen und ohne fremde Dienste zu überschreiben | S1, S9, T29 |
| A02 | Alle vorgesehenen öffentlichen Webseiten mit gültigem HTTPS, keine unverschlüsselte Webauslieferung | S1, T01 |
| A03 | SSH ausschließlich mit Schlüssel; keine zusätzliche öffentliche Systemverwaltung | S1, T02 |
| A04 | Automatischer Start nach Reboot; unabhängige Anwendungsdienste und Ressourcenbegrenzung | S1, S9, T03 |
| A05 | Getrennte Verwaltungszugänge, mindestens 20 Zeichen, einmalige Initialpasswörter, erzwungener Erstwechsel der eigenen Verwaltungszugänge (nicht in Nextcloud) | S2, S4, T04 |
| A06 | Verpflichtendes TOTP für admin/mail/vpn; genau zehn einmalige Wiederherstellungscodes je Zugang | S2, T05 |
| A07 | Keine dauerhaften öffentlichen Client-IP-, User-Agent-, Fingerprint- oder Querylogs außer den in Abschnitt 8.1 ausdrücklich genannten Ausnahmen | S1–S9, T06 |
| A08 | Nur erforderliche Nutz-, Betriebs- und ausdrücklich erlaubte Statistikdaten mit Aufbewahrungsregeln | S0, T06 |
| A09 | Getrennte Rechte, restriktive lokale Broker, strenge Eingabeprüfung und keine Shellsteuerung durch Webeingaben | S1–S9, T07 |
| A10 | Tägliche automatische Wartung ab 04:00 Uhr: FamilienWölkchen-Updates nur mit Herausgebersignatur und nach der einstellbaren Verzögerung, Debian- und externe Komponentenupdates über ihre authentischen Quellen innerhalb des signierten Komponentenrahmens; kontrollierter Neustart | S3, T08, T27 |
| A11 | Stufenweise Speicherschutzmaßnahmen zwischen 4 und 2 GiB einschließlich sicherem Wiederanlauf | S3, T09 |
| A12 | Nextcloud-Gruppenadmin hausmeister, Notes-App, deaktivierter Papierkorb und begrenztes Speicherwachstum | S4, T10 |
| A13 | Öffentliche Pads unter /p/padname, automatische Neuanlage, einfacher Starttext, feste Löschfrist, 24-Stunden-Frist für unbearbeitete Pads sowie Sperren und Löschen einzelner Pads durch den Admin | S5, T11 |
| A14 | Padanzahl und Top fünf existierende Pads nach Aufrufen der letzten vier Wochen (rollierend) | S5, T12 |
| A15 | Nur WireGuard; benannte, widerrufbare und befristete Geräte mit 14-Tage-Traffic und letzter Verbindung | S6, T13 |
| A16 | DNS-Filter für alle VPN-Geräte mit konfigurierbaren Listen/DoH-Servern und Summenstatistik | S6, T14 |
| A17 | Tor-Ausleitung pro Gerät, strikte Sperre direkter Ausweichwege inklusive DNS und IPv6 | S7, T15 |
| A18 | Bestmögliche Torrent-Sperre ohne irreführende Vollständigkeitsbehauptung | S6/S7, T16 |
| A19 | Kontrollierte Maildomains einschließlich automatisch angelegter Hauptdomain, je Domain abschaltbares Catchall, manuelle und beim Versand angelegte Aliase, Basisprüfung gegen Spam mit Ablehnung, Sammelpostfach und Alias-Postfächer mit Kontingent und Aliasübersicht mit Sperren/Zählern | S8, T17 |
| A20 | Versand nur nach Anmeldung und nur mit zulässigen Absendern, Antworten aus dem Sammelpostfach automatisch als ursprünglicher Alias, Versandgrenze je Postfach und kein offenes Relay | S8, T18 |
| A21 | TLS für Mailinhalte (IMAP/Submission nur mit TLS, ausgehend immer verschlüsselt, Zertifikatsprüfung für DANE-/MTA-STS-Ziele), begrenzte temporäre Warteschlange und Postfachzugang per IMAP mit servererzeugten Zugangsdaten | S8, T19 |
| A22 | Verschlüsselter Vollbackup-Stream und ausgewählte kleine Backups mit 48-Stunden-Löschung | S3/S9, T20 |
| A23 | Neuinstallation und Wiederherstellung aus einem Vollbackup, ohne dass sich an einem verbundenen Gerät etwas ändert; Umzugsmodus gegen Verluste dazwischen; neue Verwaltungszugänge; abgelaufene Pads, Absenderzuordnungen und Geräte bleiben gesperrt | S9, v2.9, T21, T77 |
| A24 | Deutsch, Europe/Berlin, wählbares Erscheinungsbild (Matrix als Standard, Neon-Werkstatt, Schlicht hell, Schlicht dunkel) und keine externen Browserressourcen | S2–S9, T22, T53 |
| A25 | CPU-/RAM-Mittelwerte über sieben Tage, aktueller Plattenfüllstand, Statusblöcke und 90-Tage-Fehlerübersicht | S2/S3, T23 |
| A26 | Täglicher konfigurierter Reputationscheck mit ehrlichen Ergebnissen einschließlich unbekannt/Fehler | S3/S8, T24 |
| A27 | Zweiteiliges deutsches README (einfache Projektbeschreibung, ausführliche Betreiberanleitung) mit dem Kasten „Für Paranoide“ vor dem ersten Installationsschritt (Nachbau aus SPEC.md und PROMPT.md, auf Wunsch mit eigenem Release-Schlüssel) und dem Schlussabschnitt „Auf den Schultern von Riesen“ (die wichtigsten freien Projekte mit je einem Satz zu ihrer Rolle, Verweis auf DEPENDENCIES.md), vollständige Optionen, Versionen/Lizenzen; SPEC.md, PROMPT.md und README.md nach jeder Änderung ausschließlich in aktueller Fassung ohne nachgezeichneten Verlauf | Alle Stufen, T25 |
| A28 | Gemessene Eignung des vollständigen Profils auf der Standardreferenz (ungefähr 4 GB RAM) und benannte, gemessene Komponentenauswahl für 2 GB RAM; keine stillen Funktionseinsparungen | S0/S9, T26 |
| A29 | Lokal verankerte Herausgeber-SSHSIG-Prüfung mit vollständiger Bindung aller FamilienWölkchen-Artefakte und des Komponentenrahmens; kein Signatur-Bypass; Fremdupdates nur aus im Rahmen erlaubten Quellen mit deren eigener Signaturprüfung | S0/S3/S9, T27 |
| A30 | Erste Softwarefreigabe v1.0; vX.Y numerisch ohne feste Ganzzahlobergrenze, unveränderliche Releases | S0/S9, T28 |
| A31 | Hauptdomain und sämtliche benötigten Subdomains vor Installation zwingend prüfen und bei Fehler mit konkreter Hilfe abbrechen; Port 25 ein- und ausgehend prüfen und bei Fehler deutlich warnen, Mailempfang und -versand bis zum Nachweis inaktiv | S1/S8/S9, T29 |
| A32 | KI-Agent bereitet für jede freigabefähige Version passende Build-, SSH-Signier-, Prüf- und GitHub-Veröffentlichungsbefehle vor | S0/S9, T30 |
| A33 | Installation, Wiederherstellung und Updates zeigen im Terminal Animation, Fortschrittsbalken, verstrichene Zeit und gekennzeichnete ungefähre oder als unbekannt ausgewiesene Restzeit; ein Hängen ist erkennbar | S1/S3/S9, T31 |
| A34 | Nextcloud mit verpflichtendem TOTP für alle Konten, öffentlichen Linkfreigaben nur mit Passwort und höchstens 14 Tagen Ablauf, abgeschalteter Föderation, ohne Mailversand und ohne zusätzliche ruhende Verschlüsselung | S4, T32 |
| A35 | Benachrichtigung des Betreibers per Mail bei wichtigen Ereignissen und Erinnerung an das Vollbackup | S3/S8, T33 |
| A36 | Wählbare Komponenten Etherpad, Lernspiele, DNS-Filterlisten, Tor-Modus, Tor-Freigaben, XMPP und GPS mit bewusster, angezeigter Ab- und Wiederanwahl; neue Komponenten nach einem Update an, wenn DNS, Arbeitsspeicher und Platz passen, sonst aus mit sichtbarem Grund; bei der Erstinstallation ausdrückliche Wahl je Komponente ohne Vorgabe (im Terminal mit DNS-Name, Arbeitsspeicher und Platz, Zusammenfassung und RAM-Prüfung; ohne Terminal `--komponenten`) | S1–S9, v2.0, T26, T69 |
| A37 | Testbuilds mit separatem Testschlüssel, die nie veröffentlicht werden; Releasebuilds enthalten ausschließlich den Release-Schlüssel | S0/S9, T27 |
| A38 | Lokaler rekursiver DNSSEC-validierender Resolver und NTS-gesicherte Zeit für den Eigenbedarf des Hosts | S1, T34 |
| A39 | Root-Notfallbefehl für Verwaltungszugänge und Live-Mitlesen von Rohausgaben ohne Speicherung, beides ohne Webweg | S2/S3, T35 |
| A40 | Täglicher Lückenabgleich der U1-Bestandteile über osv.dev mit ehrlichen Ergebnissen einschließlich Fehler | S3, T36 |
| A41 | Testadressen-Blöcke: 1 bis 50 gewürfelte Mailadressen mit Passphrasen, druckbarer Zugangsliste, Ablaufdatum mit Löschung samt Inhalten und anschließend gesperrten Aliasen; Anzeige als geschlossener Block mit Blocksummen | S8, T37 |
| A42 | Mailprogramme lassen sich einrichten: automatische Einrichtung für Thunderbird (Autoconfig) und schriftliche Anleitung für die manuelle Einrichtung in README und Mailoberfläche | S8, T38 |
| A43 | Startseite mit Impressum, dessen Text der Betreiber im Adminbereich anpasst; Werkzeuge unter „Sonstiges“ als eigenständige HTML-Dateien ohne externe Abhängigkeiten, als Progressive Web App installierbar und offline nutzbar, mit Rückweg, gemeinsamen Namen und Symbolen | S2, T39, T45 |
| A44 | Empfangsvermerk mit Zeit und Aliasadresse über jeder ins Sammelpostfach zugestellten Mail, ohne Adressen anderer Empfänger preiszugeben | S8, T46 |
| A45 | Ausgang über bis zu zwanzig VPN-Anbieter-Verbindungen pro Gerät mit zufälliger Zuweisung, Wechsel im Ruhezustand, sofortigem Ausweichen bei Störung und geschlossenem Ausfallverhalten einschließlich DNS und IPv6 | S7, T47 |
| A46 | Update aus dem Adminbereich mit Anzeige, die angehaltene Verwaltung und geplanten Neustart übersteht | S3, T48 |
| A47 | „DNS jetzt prüfen“ erkennt gerade geänderte Einträge einer Maildomain sofort | S8, T49 |
| A48 | Startseite zeigt, ob das Gerät über das eigene VPN verbunden ist, und öffentlich die installierte Version | S2, T50 |
| A49 | Nextcloud erscheint im Stil der übrigen Seiten (Name, Farben, Hintergrund, Logo, Favicon) allein über das mitgelieferte Theming | S4, T51 |
| A50 | Nach der Erstinstallation ist eine laufende Instanz vollständig über die grafische Verwaltung bedienbar, einschließlich Etherpad-Wiederwahl und Speichervergrößerung; Ausnahmen nur nach der festen Liste in Abschnitt 3.3.2 | S2–S9, T54 |
| A51 | Keine Ausfallmeldung für Dienste, die Wartung, Update oder Systemstart planmäßig anhalten, ohne echte Ausfälle danach zu verschweigen | S3, T52 |
| A52 | Erscheinungsbild im Adminbereich wählbar: Matrix (Standard), Neon-Werkstatt, Schlicht hell und Schlicht dunkel für alle eigenen Seiten und Nextcloud | S2/S4, T53 |
| A53 | IPv6 lässt sich nachträglich im Terminal ein- und ausschalten, mit Vorprüfung der DNS-Einträge und Bestätigung der Firewall-/SSH-Änderung | S1, T55 |
| A54 | Im Tor-Modus gehen die DNS-Anfragen jedes Geräts über einen eigenen Tor-Kreis (eigene Loopback-Absenderadresse); ein Tor-Prozess, gemeinsamer Cache | v1.8, T58 |
| A55 | Lernspiele 1x1-Trainer und Erdkundig unter lernen. als wählbare Komponente: ohne Konto lokal, mit Konto (Einladungscode) gemeinsame Spielstände und Bestenlisten nur für Angemeldete; Adminreiter mit Codes, Konten und Summenstatistik; in Sicherungen; Kontaktadressen 1x1@ und erdkundig@ | v1.8, T59–T61 |
| A56 | Kontaktadressen auf öffentlichen Seiten maskiert (CSS-Zusammensetzung und ausgeschriebene Form) | v1.9, T62 |
| A57 | Ab fünf gesunden VPN-Anbieter-Verbindungen Geschwindigkeitsmessungen in zufälligen Abständen, langsamstes Fünftel gemieden (außer alle über 100 Mbit/s), Karten nach dem Mittel sortiert, Mittel der letzten sieben Tage je Verbindung, Namen für Verbindungen | v1.9, v1.10, T63 |
| A58 | Schaubilder im Stil der Instanz: Mails der letzten 12 Monate (Server und je Domain), DNS-Filter für alle Geräte (48 Stunden, 14 Tage, Quoten) | v1.9, T64 |
| A59 | Datenmenge aller Geräte der letzten 28 Tage je Tag mit Summen in GB, ohne servereigenen Verkehr | v1.10, T65 |
| A60 | Lückenabgleich nennt je Fund den betroffenen Teil und ob ein Update auf dem Server genügt oder eine neue Version nötig ist (Adminpanel und Warnmail); Go-Funde in nicht einkompilierten Paketen ohne Handlungsbedarf | v1.10, T66 |
| A61 | Geräteliste nach letzter Verbindung mit durchschnittlicher Verbindungszeit je Tag der letzten 14 Tage; ausgehender Verkehr des Servers je Monat mit Hochrechnung und abschaltbarer Warnmail bei einstellbarer Schwelle | v2.0, T67 |
| A62 | Wirkung jeder DNS-Sperrliste: Einträge nur in dieser Liste, gesperrte Anfragen mit Beteiligung und allein verantwortet für 24 Stunden und 14 Tage | v2.0, T68 |
| A63 | Tor-Freigaben: eine Datei je Freigabe, so groß wie der freie Platz im Speicherbereich, im Browser mit Passwort verschlüsselt, über eine eigene Onion-Adresse mit Ablauf und Downloadgrenze weitergegeben; eigener Zugang unter tor., getrennte Dienste ohne gegenseitigen Zugriff | v2.0, T70 |
| A64 | XMPP: eigener Chatserver mit Adressen unter xmpp., Gruppenchats nur für Mitglieder ohne Verlauf auf dem Server, Uploads mit Fristen und Grenzen, Föderation abschaltbar; Konten im Adminbereich, als Blöcke mit gegenseitigen Kontakten und über eine PIN-Seite mit strengen Grenzen; Statistik ohne Inhalte und Absender | v2.0, T71 |
| A65 | GPS: Standorte eigener Handys über eine freie App ohne Google-Dienste, Karte von Deutschland auf dem eigenen Server, Verlauf höchstens 24 Stunden, Freigabelinks für ein Gerät mit 4, 8, 12 oder 24 Stunden Laufzeit; außerhalb der Karte ein Link zu OpenStreetMap; eigener Zugang unter gps. | v2.6, T74 |

## 5. Architektur und Komponentenwahl

### 5.1 Grundaufbau

Native systemd-Dienste sind das Standardprofil. Eine zusätzliche Containerplattform
ist für das Referenzprofil nicht vorgesehen. Auch native Dienste müssen über
separate UIDs, Mount-/Netzwerkgrenzen, restriktive Dateien und cgroups isoliert werden.
Nur getrennte Benutzernamen reichen als Isolation nicht aus.

| Rolle | Vorgesehene Grundlage | Eigenentwicklung und Grenze |
|---|---|---|
| Öffentliches TLS | Caddy, stabile geprüfte Version | Statische Hostkonfiguration, Logging- und Zertifikatsintegration; kein eigener TLS-Stack |
| Schutz vor Webmissbrauch | Pro Anwendung begrenzte Schutzschicht; etablierte HTTP-Proxy-/Limiter-Bibliotheken | Nur Limits, Headergrenzen und Weiterleitung; keine allgemeine neue Proxyplattform |
| Eigene Oberflächen | Schlanke Go-Dienste, serverseitige HTML-Templates, lokales CSS und minimales JavaScript; Builds nur lokal oder in CI, nie auf dem Produktivserver | Drei getrennte Dienstinstanzen für Admin, Mail und VPN; gemeinsame geprüfte Codebibliothek |
| Nextcloud | Nextcloud, PHP-FPM, lokaler Webserver, eigene MariaDB, APCu als lokaler Cache, Valkey nur im RAM für Brute-Force- und Ratenbegrenzungsdaten | Nur Konfiguration; keine eigene Integrationsapp |
| Etherpad | Etherpad mit persistentem unterstütztem Datenbanktreiber | Eng begrenztes Plugin für Fristen, Aufrufzähler und Integration |
| Mail | Postfix als MTA und für Submission; Dovecot für IMAP, LMTP-Zustellung, Kontingente und Anmeldeprüfung; gepflegte MIME-, SPF-/DKIM-/DMARC- und Policy-Bibliotheken oder -Dienste | Alias- und Postfachverwaltung, Absenderregeln und Absenderkorrektur (Abschnitt 15.3), Basisprüfung gegen Spam (Abschnitt 15.6), Statistik und Bedienung; kein eigener SMTP- oder IMAP-Server |
| VPN | Linux-WireGuard, wireguard-tools/wgctrl, nftables | Geräteverwaltung, abgeleitete Konfiguration und Statistik; kein eigenes VPN-Protokoll |
| DNS für VPN-Peers | AdGuard dnsproxy für DNS-Verarbeitung und Cache; AdGuard urlfilter als Parser der Filterlisten | Ereigniszähler, routingabhängige Konfiguration und eine kompakte unveränderliche Sperrtabelle für den Abgleich (die urlfilter-Engine braucht für die sechs Standardlisten 319–380 MiB, Abschnitt 20.1); kein selbst geschriebener DNS-Parser/Cache |
| DNS und Zeit des Hosts | unbound aus Debian als lokaler rekursiver DNSSEC-validierender Resolver; chrony mit NTS | Nur Konfiguration und Statusprüfung (Abschnitt 6.1); kein eigener Resolver |
| Tor | Gepflegtes Tor-Paket, isolierter TransPort-/SOCKS-Pfad, Tors DNSPort für DNS der Tor-Peers; eine zweite, getrennte Tor-Instanz nur für die Onion-Dienste der Tor-Freigaben | Firewall und Einbindung; Schlüssel der Onion-Dienste im Format von Tor; keine Änderung des Tor-Protokolls |
| Verschlüsselung der Tor-Freigaben | age-Format über typage (npm `age-encryption`) im Browser, scrypt-Passphrase; tar mit PAX-Kopf | Bündel mit festen Versionen (`tools/typage`), Ablauf, Zähler und Onion-Seite; keine eigene Kryptografie |
| XMPP | Prosody 13 aus der signierten Paketquelle des Projekts mit Modulen aus dem Paket, SQLite über LuaDBI aus Debian | Konfiguration, Unit, Konten über Prosodys Admin-Socket, PIN-Seite, Blöcke, Register, ein kleines Zählmodul (`mod_fw_zaehler`, nur Tagessummen) und ein Modul für alte OMEMO-Geräte (`mod_fw_geraete`); kein eigener XMPP-Server |
| GPS | App OwnTracks (nicht Teil der Auslieferung) mit ihrem HTTP-Format; MapLibre GL JS, Kartenstil und Kartendaten von Protomaps (OpenStreetMap) | Empfang, Verlauf, Freigabelinks, Leser für PMTiles und Oberfläche; keine eigene App, kein eigener Kartendienst |
| Sicherung | age und Standardarchivformat, etablierte Bibliotheken | Auswahl, konsistente Erzeugung und Wiederherstellung |
| Persistenz eigener Dienste | Separate SQLite-Datenbanken mit geeignetem gepflegtem Treiber | Versionierte Schemata und Transaktionen; keine gemeinsame Alles-Datenbank. Mehrere Dienste öffnen dieselbe Datenbank gleichzeitig: Öffnen wiederholt bei `SQLITE_BUSY` (der Wechsel in den WAL-Modus wartet nicht auf busy_timeout), und Anlegen samt aller Migrationen läuft in einer einzigen `BEGIN IMMEDIATE`-Transaktion, die die Schemaversion erst darin liest |
| Privilegierte Aktionen | Kleiner lokaler Systembroker plus eingeschränkte Fachadapter | Feste Operationsliste; keine allgemeine Kommandoausführung |

Die Auswahl von dnsproxy/urlfilter ist eine zu validierende Integrationsentscheidung
(Lizenzpflichten für urlfilter, GPL-3.0, nach Abschnitt 5.4),
keine Behauptung, dass unveränderte Standardprogramme bereits alle Datenschutz-
und Statistikvorgaben erfüllen. Vollständiges AdGuard Home ist eine mögliche
Alternative, wenn dieselben Datenhaltungs- und Ressourcenprüfungen bestanden werden.
Seine nativen Top-Domain-Statistiken dürfen nicht unbemerkt aktiviert bleiben.

Ein kompletter Mailserver-Stack wie Mailcow oder Mail-in-a-Box ist vor der
Eigenintegration auf Eignung zu prüfen. Ein Stack, der eine Containerplattform,
Webmail, einen Inhaltsfilter oder ungefähr das gesamte RAM-Budget voraussetzt oder
Einzelmailprotokolle führt, ist kein ungeprüfter Standard. Wenn Postfix und Dovecot
mit Bibliotheken gewählt werden, ist genau die fehlende Integrationsfunktion zu
bauen; existierende MTA-, IMAP-, MIME-, DKIM- und TLS-Funktionen werden nicht
nachgebaut.

### 5.2 Dienst- und Rechteaufteilung

Mindestens getrennte Sicherheitsdomänen: TLS-Frontend, Adminoberfläche,
Mailoberfläche, Mailverarbeitung/MTA, Postfachdienst (IMAP und Postfachdaten), VPN-Oberfläche, VPN-Konfigurationsadapter,
DNS, Tor, Nextcloud/PHP, Nextcloud-Datenbank, Etherpad, Lernspiele, die vier Teile der
Tor-Freigaben (Verwaltung, Ablage, Tor-Instanz der Onion-Dienste und ihre
Brokeroperationen, Abschnitt 10.6), die drei Teile von XMPP (Prosody, öffentliche
Seite und Brokeroperationen, Abschnitt 10.7), die zwei Teile von GPS (Verwaltung und
Ortungsdienst, Abschnitt 10.8), Überwachung und Systembroker.
Eigene Accounts können als konkrete Implementation anders benannt werden;
Identität, Dateirechte und tatsächliche Berechtigungen müssen dokumentiert sein.

Die Mailoberfläche darf Aliasregeln und Postfacheinstellungen ändern und
Postfachzugangsdaten neu erzeugen (höchstens fünf je 24 Stunden, jede gemeldet,
Abschnitt 15.2; wer sie übernimmt, kann damit einzelne Postfächer lesen), aber selbst
weder Mailinhalte lesen noch VPN-Regeln ändern. Die VPN-Oberfläche
darf definierte Peers bearbeiten, aber kein Betriebssystemupdate ausführen. Die
Adminoberfläche darf vorgegebene Betriebsvorgänge beauftragen, bekommt jedoch weder
eine Shell noch frei beschreibbare Systemkonfiguration. Administrative Änderungen
an fremden Fachgeheimnissen sind nur bei ausdrücklich notwendiger Backup-/Restore-
Funktion über deren begrenzten Adapter möglich.

Der Broker ist nur über eingeschränkte Unix-Sockets erreichbar. Er prüft lokale
Prozessidentität, Dienstberechtigung, Operation, Objekt, Wertebereich und Jobzustand.
Er akzeptiert keine frei wählbaren Befehle, Skripte, Umgebungsvariablen, Dateipfade,
Systemd-Unit-Namen, Netzwerkinterfaces oder Download-URLs. Feste Pfade, sichere
Dateideskriptoren, Schutz vor Symlinks und TOCTOU sind erforderlich. Updates sind
separate feste Abläufe und kein allgemeines Root-API. Der Notfallbefehl für Zugänge
(Abschnitt 7.3) und das Live-Mitlesen von Rohausgaben (Abschnitt 8.2) sind
Kommandozeilenbefehle nur für Root und keine Operationen des Brokers.

Unprivilegierte Dienste verwenden soweit kompatibel NoNewPrivileges,
ProtectSystem=strict, ProtectHome, PrivateTmp, restriktive ReadWritePaths,
CapabilityBoundingSet, AddressFamilies, SystemCallFilter und Prozessgrenzen.
Die tatsächlich nutzbaren Sandboxoptionen sind je Dienst zu testen. Insbesondere
Node, PHP, Datenbank und Tor dürfen nicht blind mit identischen Filtern versehen werden.
AppArmor oder eine vergleichbare vorhandene MAC-Lösung ist zu prüfen und bei
nachgewiesener Kompatibilität im erzwungenen Modus einzusetzen.

**AppArmor.** Die unprivilegierten eigenen Dienste laufen zusätzlich zu ihrer
systemd-Sandbox unter je einem benannten AppArmor-Profil im erzwingenden Modus:
DNS-Filter, Lernspiele, Maildienst, Monitor, Protokolldienst, VPN-Dienst, Ablage und
Tor-Instanz der Tor-Freigaben, Prosody und die PIN-Seite von XMPP, der Ortungsdienst
von GPS sowie die fünf Verwaltungen (admin, mail, vpn, tordateien, gps), zusammen 16 Profile
`familienwoelkchen-<dienst>` in `/etc/apparmor.d`. Jedes Profil erlaubt nur das
eigene Programm (lesen und ausführen; der VPN-Dienst startet zusätzlich `ip`, `wg`
und `nft`, die unter seinem Profil weiterlaufen, Prosody läuft als `lua5.4`, die
Tor-Instanz als `tor`), die eigenen
Konfigurations-, Zustands- und Socketpfade, die nötigen Capabilities und
Netzwerkfamilien; Schreiben unter `/usr`, `ptrace`, `mount` und Schreiben in
`/proc/sys` und `/sys` sind ausdrücklich verweigert. Die Unit bindet das Profil mit
`AppArmorProfile=`; die Installation und jedes Update laden die Profile vor dem
Start der Dienste (`apparmor_parser --replace`), beim Systemstart lädt sie
`apparmor.service`. Der Selbsttest meldet ein Problem, wenn ein Profil fehlt, nicht
erzwingend ist oder ein laufender Dienst nicht darunter läuft; ist AppArmor im Kernel
abgeschaltet, ein Hinweis, und die Dienste laufen nur mit ihren systemd-Sandboxen.
Ehrlich offen bleibt: Die Root-Dienste (Broker, Jobs, Vollbackup,
Mailzertifikat) haben kein Profil, weil sie für ihre festen Abläufe weite Teile des
Systems ändern und ein Profil sie kaum begrenzen, aber Updates brechen könnte; sie
sind durch ihre feste Befehlsliste geschützt. Nextcloud (PHP-FPM), Etherpad (Node),
der Podcast-Pool, Postfix, Dovecot, unbound, Caddy und der Tor-Client des Tor-Modus behalten die Profile ihrer
Debian-Pakete, soweit vorhanden, und sonst ihre systemd-Sandbox.

### 5.3 Keine unnötigen gemeinsamen Ausfallketten

Ein Ausfall von Etherpad darf Nextcloud, Mailtransport und VPN nicht stoppen.
Ein Ausfall der Mailoberfläche darf Mailempfang, Versand und IMAP-Zugriff nicht stoppen.
Ein Ausfall der VPN-Oberfläche darf bestehende Peer-Konfiguration nicht entfernen.
Ein Ausfall von Statistik und Selbsttest darf keine Datenverarbeitung blockieren;
ausgenommen sind bewusst geschlossene Sicherheitsprüfungen wie Authentifizierung,
Speicherschutz und Tor-Firewall.

Keine unnötigen systemd-BindsTo-/Requires-Abhängigkeiten zwischen Fachanwendungen.
Zustandsprüfungen haben kurze Timeouts und unabhängige Fehlerbehandlung. Ein
öffentliches TLS-Frontend bleibt eine gemeinsame Webabhängigkeit. SMTP und der
WireGuard-Tunnel dürfen davon unabhängig sein.

### 5.4 Abhängigkeiten, Lizenzen und Lieferkette

S0 liefert die geprüfte Matrix der tatsächlich gewählten Upstream-Revisionen,
Lizenzen und Quellen. Jede direkte und transitive Abhängigkeit wird in
DEPENDENCIES.md und maschinenlesbaren Lock-/SBOM-Daten mit genauer Version,
Zweck, Herkunft und SPDX-Lizenz erfasst. Geeignete Datenlizenzen werden getrennt
von Softwarelizenzen dokumentiert; ungeklärte Daten nicht in Releases weiterverteilen.

Der eigene Code von FamilienWölkchen steht unter der MIT-Lizenz (Datei `LICENSE`,
Rechteinhaber diplomendstadium). Jede Nutzung, Veränderung und Weitergabe ist
erlaubt. Die MIT-Lizenz betrifft nur Urheberrechte am Code; sie ändert nichts am
Vertrauensmodell: Instanzen akzeptieren unabhängig von Forks ausschließlich
Freigaben mit dem Schlüssel aus Abschnitt 5.6.

Lizenzen sollen der Verwendung freier Komponenten nicht im Weg stehen. Zulässig
sind alle von der OSI anerkannten Open-Source-Lizenzen, auch starkes Copyleft wie
GPL-3.0 und AGPL-3.0; MIT-Code ist mit ihnen verträglich. Werden Copyleft-Bibliotheken
in ausgelieferte Programme eingebunden (etwa AdGuard urlfilter, GPL-3.0), gilt für
das jeweilige kombinierte Programm deren Lizenz. Die Pflichten werden erfüllt durch:

- ein Quellarchiv des eigenen Codes der exakt freigegebenen Revision als im Manifest
  gebundenes Releaseartefakt, zusätzlich zum öffentlichen Repository;
- für jede fremde Abhängigkeit, auch in vom Herausgeber gebündelten Fremdkomponenten,
  exakte Version, Prüfsumme und dauerhafte Quellangabe in DEPENDENCIES.md und den
  maschinenlesbaren Lock-/SBOM-Daten (etwa Go-Modulproxy, npm-Registry und
  Upstream-Repository); fremde Quellen werden verlinkt, nicht mitgeliefert;
- mitgelieferte Lizenztexte und die Kennzeichnung in DEPENDENCIES.md, welche
  Programme unter welcher Gesamtlizenz stehen.

Nach GPL-3.0 bleibt der Herausgeber dafür verantwortlich, dass die verlinkten
Quellen für die Dauer der Pflicht erreichbar sind; fällt eine Quelle weg, stellt er
sie selbst bereit. S0 prüft, ob gebündelte Fremdkomponenten (etwa Etherpads
Node-Abhängigkeiten) Copyleft-Pakete enthalten, und dokumentiert deren Pflichten.
Nicht zulässig
sind proprietäre oder nicht-freie Abhängigkeiten sowie Lizenzen, die mit den
übrigen Bestandteilen eines kombinierten Programms unverträglich sind (etwa
GPL-2.0-only zusammen mit Apache-2.0 im selben Binärprogramm); S0 prüft das je Programm.

Aktualisierung mit jeder Version: Vor jeder neuen Version hebt der Entwickleragent
alle Abhängigkeiten auf den neuesten Stand, den die erlaubten Quellen bieten
(`go get -u -t ./...` und `go mod tidy` mit der neuesten offiziellen Toolchain,
Etherpad-Pin mit `tools/release etherpad-lockfile` und neuem Bündel, Mindestversionen
in `release/component-frame.json`, eingebettete Werkzeuge). Neue Hauptversionen werden
übernommen, wenn `tools/test` und die Laborabnahme bestehen; andernfalls bleibt die
bisherige Version, die Release-Notes nennen Grund und Folgen, und der Bericht an den
Herausgeber weist darauf hin. Neue Module und Pakete erhalten vor der Übernahme ihre
Lizenzprüfung und ihren Eintrag in DEPENDENCIES.md und `release/go-licenses.json`.
Reine Aktualisierungsversionen sind nicht nötig, weil jede Version aktualisiert.

Debian-Quellen sind auf trixie, trixie-updates und trixie-security begrenzt und kommen
von den Hauptservern des Debian-Projekts, nicht vom Spiegel des Serveranbieters
(Abschnitt 18.3).
Deren Updates werden nach Abschnitt 18.3 ohne Herausgebersignatur eingespielt.
Keine unversionierten Installationen eigener Artefakte, mutable latest-Tags für
gebündelte Komponenten oder Builds auf dem Produktivserver.
CI bereitet überprüfbare Artefakte vor; der Herausgeber signiert lokal.

### 5.5 Softwareversionen

Die erste veröffentlichte FamilienWölkchen-Version heißt **v1.0**. Alle öffentlichen
Produktversionen haben ausschließlich das Format **vX.Y**. X ist die Hauptversion,
Y die Aktualisierungsnummer. v2.0 bezeichnet die Grundfreigabe der Hauptversion 2,
v2.39 deren 39. Aktualisierung. Aktualisierungen innerhalb derselben Hauptversion
zählen Y hoch; eine neue Hauptversion wird bewusst gewählt und beginnt regulär
mit Y=0. Die erste Freigabe heißt ausdrücklich v1.0 (Entscheidung des Herausgebers
vom 6. Dezember 2026); Testbuilds der Entwicklung trugen Versionen v0.Y.

Zulässige Syntax: `^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`.
Keine dritte Komponente, kein Plus-/Minuszeichen, keine führenden Nullen außer
Null selbst und keine Vorab-/Buildsuffixe. GitHub-Drafts sind Vorbereitung,
keine zusätzliche öffentliche Versionssyntax. Die Entwicklungsstufen S0 bis S9
sind Arbeitspakete und vergeben keine abweichenden ersten Produktversionen.

Numerisch zuerst X und dann Y vergleichen. Beliebig große Komponenten mittels
geeigneter Ganzzahlbibliothek oder Vergleich ihrer normalisierten Dezimalstrings
verarbeiten; keine uint64-/Gleitkomma-/JavaScript-Number-Grenze einführen.
Die feste Größenbegrenzung von Metadaten schützt den Parser, begrenzt aber nicht
künstlich den Wertebereich auf einen Maschinentyp. Versionswerte sind in JSON
Zeichenketten. Beispiele: v0.9 < v0.10, v2.39 < v2.100 und v2.999 < v10.0.
Abhängigkeiten, Datenbankschemata und API-Versionen behalten eigene geeignete Formate.

Jeder veröffentlichte Produktversionswert bindet genau einen Quellcommit und einen
unveränderlichen Satz von Releaseartefakten. Tags oder veröffentlichte Dateien
nicht überschreiben. Ein anderer Komponentenrahmen oder ein anderer Artefaktinhalt
benötigt eine neue Produktversion, auch bei unveränderter Anwendungslogik.

### 5.6 Herausgeberschlüssel und SSH-Signaturen

Die Herausgebersignatur schützt FamilienWölkchen selbst vor Manipulation, auch bei
einer Kompromittierung des GitHub-Repositorys oder -Kontos. Sie gilt für Installer,
eigene Programme und Dienste, Adapter, Plugins und Integrationsapps, Konfigurations-
vorlagen, Migrationen, Updateprüfer, den Komponentenrahmen (Abschnitt 18.1) und vom
Herausgeber gebündelte Fremdkomponenten. Sie gilt nicht für Debian-Pakete und
externe Komponenten mit eigenem authentischen Bezugsweg; diese werden nach
Abschnitt 18.3 ohne Warten auf eine Herausgeberfreigabe aktualisiert.

Vertrauensanker ist ausschließlich der folgende öffentliche SSH-Release-Schlüssel
des Herausgebers:

| Eigenschaft | Wert |
|---|---|
| Schlüsseltyp | `ssh-ed25519` |
| Public-Key | `ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPGq8HBs2FY0oY1P3J0f3RTCerSrCauABqa1vi09OP6k diplomendstadium` |
| SHA256-Fingerprint | `SHA256:DK6nxysu5WxUkUOh95H7zuizbvoKmk6ZGF+idXa1Mmo` |
| Signierprinzipal | `familienwoelkchen-release` |
| Namespace | `familienwoelkchen-release` |

Verbindliche lokale allowed_signers-Zeile jeder Instanz (eine Zeile, ohne weitere Einträge):

```text
familienwoelkchen-release namespaces="familienwoelkchen-release" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPGq8HBs2FY0oY1P3J0f3RTCerSrCauABqa1vi09OP6k
```

Maßgeblich sind ausschließlich Schlüsseltyp und Schlüsselbytes. Der Kommentar
`diplomendstadium` ist keine Identität und wird nicht geprüft; ein anderer Schlüssel
mit gleichem Kommentar ist ein fremder Schlüssel. Der Schlüssel ist im Quellcode,
im Installer und in der Testsuite als Konstante enthalten. Build und Tests schlagen
fehl, wenn Konstante, allowed_signers-Zeile und dokumentierter Fingerprint nicht
übereinstimmen. Beispielkeys, Testschlüssel und aus GitHub, Releaseassets, API-Feldern
oder Backups geladene Schlüssel sind niemals eine Freigabe. Testschlüssel existieren
nur in der Testsuite und in Testbuilds nach Abschnitt 5.7; sie gelangen nie in
Releaseartefakte.

Für eine Neuinstallation entscheidet die Prüfung vor dem ersten Ausführen: Der
Betreiber gleicht den Fingerprint mit einer unabhängigen vertrauenswürdigen Quelle
ab, etwa dieser Spezifikation in einem geprüften Repositorystand oder einer direkten
Mitteilung des Herausgebers, und prüft dann das signierte Startskript selbst mit
OpenSSH (Abschnitt 5.8). Der Installer zeigt den Fingerprint danach nur zur
Bestätigung an; diese Anzeige ist kein Echtheitsnachweis, weil ein manipulierter
Installer jeden Wert anzeigen könnte. Anschließend wird der Public-Key rootgeschützt
lokal hinterlegt.

Das Signierverfahren ist OpenSSH **SSHSIG** mit `ssh-keygen -Y sign` und
`ssh-keygen -Y verify`. Festes Signierprinzipal: `familienwoelkchen-release`.
Fester Namespace: `familienwoelkchen-release`. Die lokale allowed_signers-Datei
beschränkt genau diese Identität, diesen Namespace und den oben festgelegten
Ed25519-Schlüssel. Andere Schlüsseltypen oder zusätzliche Schlüssel sind nicht zulässig.
Das Startskript (Abschnitt 5.8) signiert derselbe Schlüssel im getrennten Namespace
`familienwoelkchen-bootstrap`. Dieser Namespace dient ausschließlich der manuellen
Prüfung durch den Betreiber; die allowed_signers-Zeile der Instanzen bleibt auf
`familienwoelkchen-release` beschränkt, sodass eine Startskriptsignatur nie als
Freigabesignatur gilt.
Private-Key und Passphrase bleiben auf dem Signierrechner oder in dessen SSH-Agent.
Kein privater Release-Schlüssel auf Zielserver, Repository, CI oder Weboberfläche.

Jede Freigabe enthält je Architektur ein Manifest mit seinen exakten UTF-8-Bytes
und seiner abgetrennten SSHSIG-Datei: `release.json` und `release.json.sig` für
amd64, `release-arm64.json` und `release-arm64.json.sig` für arm64. Beide gehören
zu derselben Version und demselben Quellcommit; Startskript, Quellarchiv und
Dokumente sind gemeinsam, Programmarchiv, Etherpad-Bündel und SBOM gibt es je
Architektur (`…-linux-amd64.tar.gz`/`sbom.json`, `…-linux-arm64.tar.gz`/
`sbom-arm64.json`). Eine Instanz liest nur das Manifest ihrer eigenen Architektur
und lehnt ein Manifest ab, dessen Zielarchitektur nicht ihre ist; ein Wechsel der
Architektur geht nur über eine Neuinstallation mit Wiederherstellung einer
Sicherung (Abschnitt 17.5). Das Manifest enthält mindestens:

- Schemaformat, genaues Repository `diplomendstadium/FamilienWoelkchen`,
  Produktversion vX.Y und vollständige Quellcommit-ID;
- Veröffentlichungszeit in UTC (nur zur Anzeige; es gibt keine Ablaufzeit);
- Zielbetriebssystem, Architektur, nötige Ausgangsversionen und unterstützte
  Installations-/Update-/Restorepfade;
- für jede Nutzlastdatei relativen sicheren Namen, SHA256 und genaue Bytegröße;
  Nutzlastdateien sind mindestens Programmarchiv, Startskript, Quellarchiv des
  eigenen Codes, maschinenlesbare SBOM und die mitgelieferten Dokumente;
- den Komponentenrahmen nach Abschnitt 18.1: erlaubte externe Bezugsquellen mit
  Fingerprints ihrer Signaturschlüssel, zulässige Versionsbereiche und
  Mindestversionen externer Komponenten;
- Anforderungen an Migration, Platz und konsistenten Wartungscheckpoint.

Die Signatur bindet unveränderte Manifestbytes. JSON nicht vor Verifikation neu
formatieren. Manifest maximal 256 KiB; weitere Dateien und Parser haben ebenfalls
konkrete Limits. Erst mit dem bereits lokal verankerten Schlüssel verifizieren,
dann streng parsen, Repository/Version/Zielsystem prüfen und alle benötigten
Dateien gegen Hash und Größe prüfen. Kein Ausführen, Entpacken, Installieren
oder Migrieren vor Abschluss dieser Prüfungen. Downloads liegen bis dahin nur
als nicht ausführbare Daten in einem begrenzten privaten Stagingbereich.
Weil das streng parsende Programm der installierten Version das Manifest der neuen
liest, bleiben die Feldnamen des Manifests einschließlich Komponentenrahmen
unverändert; ein Test vergleicht sie mit dem Stand von v1.10. Was eine neue Version
zusätzlich braucht (etwa abweichende Archivnamen einer APT-Quelle), steht im
Programm, nicht in neuen Manifestfeldern.

Das Manifest hasht seine Nutzlastdateien, nicht sich selbst oder seine eigene
Signatur. Die SSHSIG-Datei authentifiziert genau die Manifestbytes; deren geprüfte
Hashliste bindet die übrigen Dateien. Keine zirkuläre Selbstprüfsumme verlangen.

Die Instanz akzeptiert nur eine numerisch höhere freigegebene Version. Sie
speichert installierte Version, Hash des installierten Manifests und die höchste
bereits vollständig authentifizierte Freigabe transaktionssicher. Gleiche Version
mit anderen Bytes und niedrigere Versionswerte werden zurückgewiesen. Eine
identische bereits begonnene Transaktion darf idempotent fortgesetzt werden.
Ungültige Signaturen dürfen den gespeicherten Versionshöchststand nicht verändern.
Ein Rücksetzen eines unterbrochenen Jobs auf seinen zuvor verifizierten Checkpoint
ist eine begrenzte Rückabwicklung derselben Transaktion, kein allgemeiner Downgradeweg.

Fehlende/falsche Signatur, fremder Schlüssel oder Namespace, andere Identität,
manipulierte Artefakte und Rückstufung führen zur Ablehnung. Das Alter einer
Freigabe ist kein Ablehnungsgrund.
Ein GitHub-Verifikationssymbol, HTTPS oder eine mitgelieferte Prüfsummenliste allein
sind kein Ersatz für diese lokale Prüfung. Kein `--insecure`, GUI-Override,
Fallbackschlüssel oder `check-novalidate` als Authentizitätsnachweis.

Ein Schlüssel aus einer Kandidatenfreigabe, einem API-Feld oder Backup ersetzt
oder ergänzt niemals den lokalen Vertrauensanker. Es gibt keinen Schlüsselwechsel
über Update, Weboberfläche, API, CLI-Option oder Konfigurationsdatei. Auch ein
signiertes Update darf keinen weiteren oder anderen Release-Schlüssel einführen.
Schlüsselverlust oder -kompromittierung eröffnet keinen unsignierten Updateweg.
Gegen Verlust bewahrt der Herausgeber eine passphrasegeschützte Offline-Kopie des
privaten Schlüssels getrennt vom Signierrechner auf (Abschnitt 26.1).
Der verbleibende Fall wird bewusst in Kauf genommen: Der Herausgeber erzeugt dann einen neuen
Schlüssel und veröffentlicht eine Freigabe mit neuer Schlüsselkonstante; diese
Spezifikation, PROMPT.md und README werden entsprechend geändert. Bestehende
Instanzen bekommen keine FamilienWölkchen-Updates mehr (Debian- und
Komponentenupdates nach Abschnitt 18.3 laufen weiter) und müssen mit der neuen
Freigabe neu installiert werden. Ihre Daten werden dabei über den normalen
Backup-/Restoreweg (Abschnitt 17) übernommen; der Release-Schlüssel wird nie aus
dem Backup übernommen. Bei Kompromittierung informiert der Herausgeber die
Betreiber über einen unabhängigen Kanal. README und Adminpanel erklären diesen
Ablauf. Root- oder Signierschlüssel-Kompromittierung liegt außerhalb der
Schutzgrenze gegen einen bösartigen Release-Herausgeber.

GitHub dient der Verteilung; seine neuesten Tags und API-Metadaten sind nicht die
Authentizitätsquelle. Jede Kandidatenfreigabe wird unabhängig geprüft. Die gültige
Signatur beweist allein nicht, dass eine Quelle alle neueren Releases zeigt.

Freigaben haben keine feste Gültigkeitsfrist; Updates und Neuinstallationen
funktionieren unabhängig vom Alter der neuesten Freigabe. Schutz vor Wiederholungs-
und Einfrierangriffen bieten:

- der Versionshöchststand: Eine Instanz installiert nie eine ältere Version als
  die höchste bereits authentifizierte;
- die Neuinstallation wählt stets ohne Verzögerung die numerisch höchste gültig
  signierte Freigabe, die sie finden kann, und zeigt deren Version und
  Veröffentlichungsdatum an;
- das Adminpanel zeigt Version und Veröffentlichungsdatum der installierten und
  der neuesten gefundenen Freigabe sowie den letzten erfolgreichen Prüfzeitpunkt.
  Ist die neueste gefundene Freigabe älter als 180 Tage oder schlägt die Prüfung
  wiederholt fehl, erscheint ein Hinweis, die Freigabelage beim Herausgeber zu
  prüfen. Dieser Hinweis blockiert nichts.

Grenze: Wer den Verteilweg kontrolliert, kann neue Freigaben zurückhalten. Das ist
ohne Ablauffrist nicht vollständig verhinderbar und wird im README erklärt.

### 5.7 Testbuilds

Unveröffentlichte Entwicklungsstände werden auf lokalen VMs und Test-VMs als
Testbuilds installiert. Ein Testbuild entsteht nur mit einem ausdrücklichen
Build-Schalter, enthält anstelle des Release-Schlüssels einen ausschließlich für
Tests erzeugten Testschlüssel und weist sich in Installer, Adminpanel, Startseite
und Versionsausgabe sichtbar als Testbuild aus. Testbuilds verwenden dieselben
Prüfwege wie Releasebuilds; nur die eingebaute Schlüsselkonstante unterscheidet sich.
Der private Testschlüssel liegt nur in der Entwicklungsumgebung und ist nie
Vertrauensanker einer Produktivinstanz. Testbuilds und Testschlüssel werden nie
veröffentlicht, nicht als GitHub-Release hochgeladen und nicht in Releaseartefakte
übernommen. Ihre Versionswerte folgen vX.Y und dürfen auf Testinstanzen frei gewählt
werden, um Updatepfade zu prüfen; sie verbrauchen keine Produktversionen.

Der Releasebuild bricht ab, wenn der Testbuild-Schalter gesetzt ist oder das Artefakt
einen anderen Schlüssel als den Release-Schlüssel aus Abschnitt 5.6 enthält;
`tools/release prepare` und `verify` prüfen das am fertigen Artefakt. Eine
Produktivinstanz lehnt Testbuild-Freigaben ab. Eine Testinstanz wechselt nie per
Update auf den Release-Schlüssel; eine echte Freigabe wird in einer frischen VM
geprüft (Abschnitt 26.3).

Updatepfade zwischen Versionen werden mit Testbuilds nachgewiesen: Die Laborabnahme
installiert die vorige Version und aktualisiert über einen lokalen Freigabeserver auf
einen Testbuild des freizugebenden Programmstands (Abschnitt 26.3). Den echt signierten
Updatepfad durchläuft jede Produktivinstanz selbst, abgesichert durch
Wartungscheckpoint und Rücknahme (Abschnitt 18.2).

### 5.8 Startskript und Prüfung vor der ersten Ausführung

Jede Freigabe enthält das Startskript `familienwoelkchen-install.sh` und dessen
Signatur `familienwoelkchen-install.sh.sig` im Namespace `familienwoelkchen-bootstrap`.
Das Skript ist zugleich Nutzlastdatei des Manifests. Es ist klein, lesbar, für die
POSIX-Shell geschrieben und enthält die Release-Schlüsselkonstante sowie die
SHA256-Werte und Größen aller Nutzlastdateien seiner Freigabe für beide
Architekturen; so kommt die erste Prüfung ohne JSON-Werkzeuge aus. Es erkennt den
Prozessor mit `uname -m` (`x86_64` → amd64, `aarch64` → arm64), lädt und prüft
nur die Dateien dieser Architektur und bricht bei jedem anderen Prozessor mit
Hinweis ab. Das Archivformat der Nutzlast lässt sich mit den
Bordmitteln eines frischen Debian 13 entpacken.

Der Betreiber prüft vor dem ersten Ausführen ausschließlich mit Bordmitteln
(OpenSSH, coreutils); README Teil 2 nennt jeden Befehl:

1. Den Public-Key aus dem README in eine Datei schreiben, mit
   `ssh-keygen -l -E sha256 -f` dessen Fingerprint anzeigen und über einen
   unabhängigen Weg mit `SHA256:DK6nxysu5WxUkUOh95H7zuizbvoKmk6ZGF+idXa1Mmo` vergleichen.
2. Eine Datei `allowed_signers.bootstrap` mit der Zeile
   `familienwoelkchen-release namespaces="familienwoelkchen-bootstrap" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPGq8HBs2FY0oY1P3J0f3RTCerSrCauABqa1vi09OP6k` anlegen.
3. `ssh-keygen -Y verify -f allowed_signers.bootstrap -I familienwoelkchen-release
   -n familienwoelkchen-bootstrap -s familienwoelkchen-install.sh.sig <
   familienwoelkchen-install.sh` ausführen und nur bei gültiger Signatur fortfahren.

Das Skript prüft zuerst, dass seine eingebettete Schlüsselkonstante dem Release-Schlüssel
entspricht, lädt fehlende Nutzlastdateien derselben Freigabe größenbegrenzt in einen
privaten Stagingbereich oder nimmt sie aus seinem Verzeichnis, prüft sie mit
`sha256sum` gegen die eingebetteten Werte und startet erst danach den Installer aus
der Nutzlast. Der Installer führt anschließend die vollständige Manifestprüfung aus
Abschnitt 5.6 aus. Fehlt ein benötigtes Werkzeug, bricht das Skript mit Hinweis ab.

### 5.9 Dienstmatrix

Für jedes eigene Dienstkonto steht hier, was es darf, was es begrenzt und was eine
Übernahme des Dienstes bedeutet (Bedrohungsmodell; Einzelheiten der Sandboxen in
[docs/dienstkonten.md](docs/dienstkonten.md)). Ein Test verlangt für jedes Konto, das
Installer oder Units anlegen, eine Zeile.

| Konto | Dienst | Darf | Grenzen | Folgen einer Übernahme |
|---|---|---|---|---|
| `fw-admin` | Adminoberfläche | feste Brokeroperationen: Status, Aufträge (Update, Sicherung, Komponentenwahl), Einstellungen | keine Capabilities, nur Loopback und Unix-Sockets, AppArmor, frische Bestätigung für Folgenreiches | Aufträge auslösen und Komponenten abwählen (Daten löschen); keine Shell, keine Mailinhalte, keine Nextcloud-Daten, keine Zugänge anderer Oberflächen |
| `fw-mail` | Mailoberfläche | Domains, Aliase, Postfächer, Postfachzugänge neu erzeugen über den Socket des Maildienstes | wie `fw-admin`; maild begrenzt neue Zugänge auf fünf je 24 Stunden und meldet jeden | einzelne Postfächer lesen (fällt sofort auf), Aliase umleiten; kein VPN, keine Adminaufträge |
| `fw-vpn` | VPN-Oberfläche | Geräte, Modi und Mixer-Verbindungen über den Socket des VPN-Adapters | wie `fw-admin` | Geräte anlegen und so ins VPN gelangen, Verkehr von Geräten umlenken (Tor, Mixer); keine Firewall-Regeln außerhalb der Peer-Sets |
| `fw-monitor` | Überwachung | Metriken und Prüfungen über feste Brokeroperationen melden | nur Loopback, schreibt nichts selbst | falsche Messwerte und Fehlalarme; keine Daten |
| `fw-protokoll` | Protokollauswertung | Systemprotokoll lesen, Ereignisse und Zustellsummen melden | nur Loopback, verwirft über 2 000 Zeilen je Sekunde | Protokollzeilen mitlesen (ohne Inhalte von Mails oder Dateien), Ereignisse unterdrücken |
| `fw-wg` | VPN-Adapter | WireGuard-Schnittstellen, Peer-Sets der Firewall, Routingregeln der Mixer-Verbindungen | nur `CAP_NET_ADMIN`, feste Aufrufe von `ip`, `wg`, `nft`, `conntrack` | Geräte freischalten oder sperren, Verkehr der Geräte umleiten; keine Daten der Dienste |
| `fw-dns` | DNS-Filter | Anfragen der Geräte beantworten, Sperrlisten laden, DoH-Weiterleitung | nur `CAP_NET_BIND_SERVICE`, nach außen nur HTTPS | DNS-Antworten der Geräte fälschen, Anfragen mitlesen |
| `fw-tor` | Tor-Client des Tor-Modus | Verkehr der Tor-Geräte über Tor leiten | keine Capabilities, kein SOCKS- und kein Steuerport | Verkehr der Tor-Geräte beobachten oder umlenken |
| `fw-maild` | Maildienst | Mailbestand, Postfix-Tabellen, Zugangsdatei von Dovecot | keine Capabilities, eigene Pfade, AppArmor | Aliase und Zugänge ändern und so Postfächer lesen; meldet und begrenzt neue Zugänge selbst, ist also der Punkt, auf den es ankommt |
| `fw-vmail` | Postfächer | besitzt die Postfachdateien; Dovecot greift als dieses Konto zu | gesperrtes Konto ohne eigenen Dienst | alle Mails lesen und löschen |
| `fw-nextcloud` | Nextcloud (PHP-FPM, Hintergrundjobs) | Nextcloud-Daten, Datenbank über Unix-Socket | keine Capabilities, nur Unix-Sockets (`IPAddressDeny=any`), eigenes Volume | alle Dateien, Kalender, Kontakte und Notizen lesen und ändern; kein Netz nach außen |
| `fw-etherpad` | Etherpad | Pads | eigenes Volume, Grenzen für Pads und Editoren | alle Pads lesen und ändern |
| `fw-lernen` | Lernspiele | Konten der Kinder, Spielstände | kein Netz, AppArmor | Spielstände und Benutzernamen der Kinder ändern |
| `fw-podcast` | Podcast-Abruf | öffentliche Feeds und Audio abrufen und durchreichen | nur aus dem VPN erreichbar, `open_basedir`, keine Schreibrechte; `Origin: null` nur mit Instanzschlüssel | Abrufe über die Adresse des Servers |
| `fw-tordateien` | Verwaltung der Tor-Freigaben | Freigaben anlegen und beenden über die Ablage | eigener Zugang mit TOTP, nur Unix-Sockets | Freigaben anlegen oder beenden; Dateien bleiben verschlüsselt, Passwörter kennt der Server nicht |
| `fw-torablage` | Ablage der Tor-Freigaben | Chiffrate speichern und ausliefern | kein Netz, eigenes Volume | Chiffrate löschen oder austauschen (ohne Passwort unlesbar) |
| `fw-toronion` | Tor-Instanz der Onion-Dienste | Onion-Dienste der Freigaben | kein SOCKS- und kein Steuerport | Onion-Adressen abschalten oder vortäuschen |
| `prosody` | XMPP-Server | Konten, Kontaktlisten, Gruppen, Uploads | eigenes Volume, nur die festen Ports | Kontaktlisten und Metadaten lesen; Inhalte nur ohne OMEMO |
| `fw-xmpppin` | öffentliche XMPP-Seite | Konten mit PIN anlegen über den Broker | kein Netz, keine Daten, PIN-Sperre nach 100 Fehlversuchen | Konten anlegen, solange die PIN gilt |
| `fw-gps` | Verwaltung von GPS | Geräte, Verlauf und Freigabelinks über den Ortungsdienst | eigener Zugang mit TOTP, nur Unix-Sockets | Standorte der letzten 24 Stunden lesen, Geräte und Links anlegen oder löschen |
| `fw-ortung` | Ortungsdienst von GPS | Standorte annehmen, speichern und nach 24 Stunden löschen, Karte und Freigabeseiten ausliefern | kein Netz, kein Broker, Karte nur lesbar | Standorte der letzten 24 Stunden lesen und fälschen; keine anderen Dienste |

Root-Dienste (Broker, Jobausführer, Vollbackup, Mailzertifikat) sind durch ihre
festen Operationen und Abläufe begrenzt; ihre Übernahme ist eine Übernahme des
Servers.

## 6. Adressen, Netzwerk und Verschlüsselung

| Adresse | Zweck | Anmeldung |
|---|---|---|
| domain.tld und www.domain.tld | Schlichte Startseite | Keine |
| cloud.domain.tld | Nextcloud | Native Konten mit Passwort und verpflichtendem TOTP; hausmeister als Gruppenadmin der Familienkonten, kein Nextcloud-Administrator |
| pad.domain.tld | Etherpad-Startseite (nur bei gewähltem Etherpad) | Keine |
| pad.domain.tld/p/padname | Öffentliches Pad | Keine |
| lernen.domain.tld | Lernspiele 1x1-Trainer und Erdkundig (nur bei gewählten Lernspielen, sobald der DNS-Eintrag stimmt; Abschnitt 10.5) | Ohne Konto spielbar; Konten der Kinder mit Benutzername und Passwort, angelegt mit Einladungscode |
| mail.domain.tld | Mailverwaltung; MX-, IMAP- und Submission-Hostname; Domain der internen Adressen (Abschnitt 15.1) | Eigenes Passwort und TOTP für das Web; servererzeugte Postfachzugangsdaten für IMAP und Submission |
| vpn.domain.tld | Geräte, DNS und Anleitungen; WireGuard-Endpunkt | Eigenes Passwort und TOTP für das Web; Geräteschlüssel für den Tunnel |
| admin.domain.tld | Betrieb und Selbsttests | Eigenes Passwort und TOTP |
| tor.domain.tld | Verwaltung der Tor-Freigaben (nur bei gewählten Tor-Freigaben, sobald der DNS-Eintrag stimmt; Abschnitt 10.6) | Eigenes Passwort und TOTP |
| xmpp.domain.tld | Domain der XMPP-Konten, öffentliche Anleitung mit PIN-Seite, Uploads (nur bei gewähltem XMPP, sobald die DNS-Einträge stimmen; Abschnitt 10.7) | Seite ohne Anmeldung, Konto nur mit PIN; Apps mit Adresse und Passwort |
| gruppen.xmpp.domain.tld | Gruppenchats von XMPP (Abschnitt 10.7) | Konten dieses Servers; fremde Konten nur als eingeladene Mitglieder |
| gps.domain.tld | Verwaltung von GPS, Empfang `/pub` der App und Freigabelinks `/ort/…` (nur bei gewähltem GPS, sobald der DNS-Eintrag stimmt; Abschnitt 10.8) | Verwaltung mit eigenem Passwort und TOTP; App mit Login und Passwort je Gerät; Freigabelink mit 128 Bit Zufall |

Öffentlich zulässig sind TCP 443, Schlüssel-SSH auf einem festgelegten Port
(Standard 22), UDP 51820 für WireGuard, TCP 25 für Mailempfang sowie TCP 465
(Submission) und TCP 993 (IMAP), beide mit TLS ab Verbindungsbeginn. Mit gewähltem
XMPP kommen TCP 5222 (STARTTLS, TLS Pflicht vor der Anmeldung) und TCP 5223 (TLS ab
Verbindungsbeginn) hinzu, mit eingeschalteter Föderation TCP 5269 für andere
XMPP-Server; diese Ports stehen im eigenen Set `komponenten_tcp` und ändern sich nur
mit Wahl und Föderationsschalter (Abschnitt 10.7).
Weitere öffentliche Ports sind standardmäßig geschlossen, insbesondere DNS 53,
Etherpad-, PHP-, Datenbank-, Tor-SOCKS-, Caddy-Admin- und Brokerports. IPv4 und IPv6
müssen dieselbe Sicherheitsregel erfüllen. ICMP/ICMPv6 für funktionsfähiges Netz,
Path-MTU und Neighbor Discovery nicht pauschal sperren.

IPv4 ist Pflicht, IPv6 optional. Die Vorprüfung erkennt, ob der Server eine
öffentliche, funktionierende IPv6-Adresse hat, und der Betreiber bestätigt die
Nutzung. Mit IPv6 gelten alle IPv6-Anforderungen dieser Spezifikation. Ohne IPv6
lauscht kein Dienst öffentlich auf IPv6, für die benötigten Hostnamen darf kein
AAAA-Eintrag existieren, die Firewall sperrt IPv6 bis auf notwendiges lokales
ICMPv6, und im VPN wird IPv6 nach Abschnitt 12.2 geschlossen gesperrt. Das
Adminpanel zeigt den IPv6-Status. IPv6 kann später aktiviert werden; dafür läuft
die betroffene Vorprüfung erneut.

TCP 80 bleibt geschlossen. Caddys automatische HTTP-Weiterleitung und HTTP-01-
Challenge werden ausdrücklich deaktiviert; Zertifikate werden bevorzugt über
TLS-ALPN-01 auf 443 ausgestellt. Keine unverschlüsselte Webeinrichtung und kein
dauerhafter Fallback auf selbstsignierte öffentliche Zertifikate. Ein nicht
erreichbarer Challenge-Port führt zu verständlicher DNS-/Firewalldiagnose.

TLS mindestens 1.2, moderne sichere Konfiguration, TLS 1.3 bevorzugt. Hostnamen
validieren, unbekannte Hosts ablehnen, Zertifikate automatisch erneuern und
rechtzeitig vor Ablauf warnen. HSTS nach erfolgreicher Erstprüfung aktivieren;
kein automatischer öffentlicher Preload-Antrag. www und die Hauptdomain müssen
beide eine gültig verschlüsselte Antwort liefern. Vor Nextcloud setzt Caddy die Kopfzeilen, die Nextcloud
hinter Apache aus seiner `.htaccess` bekäme (`X-Content-Type-Options: nosniff`,
`Referrer-Policy: no-referrer`, `X-Frame-Options: SAMEORIGIN`,
`X-Permitted-Cross-Domain-Policies: none`, `X-Robots-Tag: noindex, nofollow`), jeweils
nur, wenn Nextcloud sie nicht selbst sendet, und meldet Nextcloud
`modHeadersAvailable`.

Lokale Unix-Sockets sind keine unverschlüsselte Netzwerkverbindung. Lokale
Loopback-Verbindungen sind nur innerhalb derselben dokumentierten Sicherheitsdomäne
zulässig und vor fremden Dienst-UIDs zu schützen. Über Netzwerk-/Namespacegrenzen
hinweg ist eine authentisierte verschlüsselte Verbindung erforderlich oder ein
geschützter Unix-Socket zu verwenden. Keine pauschale Freigabe aller lokalen Ports.

Die ausdrücklichen Protokollausnahmen sind SMTP vor STARTTLS auf Port 25, normales DNS
innerhalb des bereits verschlüsselten WireGuard-Tunnels und die rekursive
DNS-Auflösung des lokalen Resolvers für den Eigenbedarf des Hosts (Abschnitt 6.1).
Authentifizierungsdaten und Mailinhalte werden erst nach TLS akzeptiert. Eine
globale nftables-Regel, die bereits etablierten Verkehr immer vor Peer-Sperren
akzeptiert, ist unzulässig; Widerruf und Moduswechsel müssen auch bestehende
Verbindungen stoppen.

### 6.1 DNS und Zeit des Servers

Für den Eigenbedarf des Hosts (Paketquellen, Zertifikate, Mailzustellung und DANE,
Sperrlistenprüfung, Vorprüfung, Selbsttest, Reputations- und Lückenabgleich) läuft
unbound aus Debian als lokaler rekursiver Resolver mit DNSSEC-Validierung und
QNAME-Minimierung, nur auf Loopback erreichbar. Er fragt die autoritativen Server
direkt. Diese Anfragen sind unverschlüsselt und bilden die dritte ausdrückliche
Protokollausnahme; sie enthalten nur Namen, die der Server selbst auflösen muss,
nie Anfragen von VPN-Peers. VPN-Peers verwenden ausschließlich den DNS-Filter mit
verschlüsselten Upstreams (Abschnitt 13); der DNS-Filter nutzt unbound nicht als
Upstream. unbound führt kein Querylog, cached nur im RAM mit festem Größenbudget und
erzeugt keine Statistik mit Domainnamen. `unbound-control` ist nur über den lokalen
Unix-Socket `/run/unbound.ctl` erreichbar (Debian-Voreinstellung, Besitzer und Gruppe
unbound, Rechte 0660), nie über eine Netzadresse. Außer unbound selbst gehört nur der
Broker der Gruppe unbound an; er verwendet den Socket nur, um für „DNS jetzt prüfen“
den Cache einer Maildomain zu leeren (Abschnitt 15.1) und, im Auftrag des
Jobausführers, vor der Prüfung einer Domain-Abkürzung (Abschnitt 6.2). Dafür spricht er das
Steuerprotokoll von unbound selbst über den Socket (`flush_zone`, `flush_negative`);
`unbound-control` startet er nicht, weil es beim Start die Netzschnittstellen über
Netlink abfragt und die Sandbox des Brokers nur Unix-Sockets erlaubt. Fällt unbound aus, gibt es keinen Ausweichweg
über den Resolver des Hosters; abhängige Funktionen melden einen Fehler.

Die Systemzeit bezieht chrony ausschließlich über NTS-gesicherte Zeitserver. Standard
sind drei unabhängige Betreiber, in S0 mit NTS geprüft: `ptbtime1.ptb.de` und
`ptbtime2.ptb.de` (Physikalisch-Technische Bundesanstalt), `nts.netnod.se` (Netnod)
und `time.cloudflare.com` (Cloudflare), jeweils mit der Option `nts`.
Unauthentisiertes NTP ist kein Ausweichweg; eine nicht synchronisierte Uhr melden
Vorprüfung und Selbsttest. Weicht die Systemuhr vor der Installation mehr als
1 Sekunde von der NTS-Zeit ab, bricht die Vorprüfung ab.

### 6.2 Domain-Abkürzung

Eine Domain-Abkürzung lässt eine weitere Domain des Betreibers auf eine Seite
dieses Servers weiterleiten, etwa `abd.de` auf den 1x1-Trainer unter
`https://lernen.domain.tld/einmaleins.html` oder eine andere Domain auf ein
bestimmtes Pad unter `https://pad.domain.tld/p/NAME`. Die Abkürzung leitet nur
weiter (HTTP 302, ohne HSTS, mit `Referrer-Policy: no-referrer` und
`X-Robots-Tag: noindex`); sie liefert selbst keine Inhalte und ändert keine
Anmeldung. Nötig ist sie nicht: Ohne Eintrag gibt es keine Abkürzung.

- Eingerichtet wird sie im Adminbereich unter dem eigenen Menüpunkt
  „Domain-Abkürzung“. Erst dort, nicht im README, erklärt eine Tabelle die nötigen
  DNS-Einträge mit den Adressen des Servers: A für die Domain und optional `www`;
  AAAA nur mit IPv6 und dann genau auf die IPv6-Adresse des Servers; ohne IPv6 darf
  es keinen AAAA-Eintrag geben.
- Ziele sind nur Startseite, Seite „Sonstiges“, eines der Werkzeuge, bei aktiven
  Lernspielen deren Übersicht oder eines der beiden Spiele und bei gewähltem
  Etherpad ein Pad mit gültigem Namen. Gespeicherte Ziele der früheren Adressen
  (`werkzeug:einmaleins`, `werkzeug:erdkundig`) werden beim Lesen auf die
  Lernspiele umgeschrieben. Nextcloud, Mail, VPN und die
  Verwaltung sind als Ziel ausgeschlossen; Namen der Hauptdomain und ihrer
  Unternamen sowie doppelte Namen werden abgelehnt. Höchstens 20 Abkürzungen,
  je mit optionaler `www`-Variante.
- Hinzufügen und Entfernen verlangen eine frische Bestätigung (Abschnitt 7.4);
  „Jetzt prüfen“ nicht. Der Broker prüft jeden Eintrag erneut und speichert die
  Liste in der Betriebsdatenbank.
- Jede Änderung, „Jetzt prüfen“ und eine tägliche Prüfung starten den Auftrag
  „abkuerzungen“. Er leert die Namen im Cache von unbound (Abschnitt 6.1), fragt A
  und AAAA über den lokalen validierenden Resolver ab und schreibt nur Einträge,
  deren DNS auf den Server zeigt, in die von Caddy importierte Datei. Danach prüft
  er das Caddyfile und lädt Caddy neu; scheitert das, gilt wieder der vorige
  Inhalt (Ereignis `ABKUERZUNG_FEHLER`). Caddy holt das Zertifikat wie für die
  eigenen Namen über TLS-ALPN-01 auf Port 443.
- Zeigt eine aktive Abkürzung nicht mehr auf den Server, verliert sie ihre
  Weiterleitung, damit Caddy keine aussichtslosen Zertifikatsanfragen stellt
  (Ereignis `ABKUERZUNG_DNS`). Fällt das Ziel weg (Etherpad abgewählt,
  Lernspiele nicht aktiv), bleibt sie ohne Weiterleitung eingetragen; ändert sich
  die Erreichbarkeit der Lernspiele, startet der Auftrag „abkuerzungen“ von selbst.
- Die Liste gehört zur Betriebssicherung (`abkuerzungen.json`, Abschnitt 17); das
  Prüfergebnis nicht. Nach einer Wiederherstellung läuft die Prüfung erneut.

### 6.3 Kryptoagilität und Schutz vor Quantencomputern

Verfahren müssen sich wechseln lassen, ohne dass Nutzer Daten oder Zugänge verlieren.
Dafür gelten fünf Regeln:

- **Ein Register.** Das Paket `internal/krypto` nennt jedes eingesetzte Verfahren mit
  Zweck, Bewertung gegenüber Quantencomputern, Grenze und Wechselweg. Daraus entsteht
  [docs/kryptografie.md](docs/kryptografie.md); ein Test hält beides gleich. Wer ein
  Verfahren einführt oder ändert, ändert das Register.
- **Keine eigene Kryptografie und keine Wahlmöglichkeiten,** die falsch bedient werden
  können. Dienste behalten die Vorgaben ihrer Projekte, solange diese hybride Verfahren
  bevorzugen; so kommen neue Verfahren mit den Paketen. Nur Postfix erhält eine feste
  Liste (`tls_eecdh_auto_curves`), weil seine Vorgabe kein ML-KEM enthält.
- **Neu ist hybrid, alt bleibt gültig.** Schlüsseltausch kombiniert ML-KEM mit einer
  klassischen Kurve (X25519MLKEM768 bei TLS, mlkem768x25519 und sntrup761x25519 bei SSH).
  Klassische Verfahren bleiben für Geräte ohne ML-KEM erlaubt; niemand wird ausgesperrt.
  Neue Sicherungsschlüssel sind hybrid (Abschnitt 17.1), neue VPN-Geräte erhalten einen
  Zusatzschlüssel (Abschnitt 12.1). Bestehende Schlüssel und Geräte funktionieren
  unverändert weiter.
- **Messen statt annehmen.** Der Selbsttest (Abschnitt 16.2) liest den ausgehandelten
  Schlüsseltausch von HTTPS, IMAP, Submission, SMTP, XMPP und SSH. Handelt ein Dienst mit
  dem Selbsttest nur klassisch aus, ist das ein Problem; ein klassischer
  Sicherungsschlüssel und VPN-Geräte ohne Zusatzschlüssel sind ein Hinweis mit
  nächstem Schritt.
- **Mit jeder Version neu prüfen (MUSS).** Vor jeder Freigabe prüft der
  Entwickleragent von selbst, ob jedes Verfahren des Registers noch als sicher gilt.
  Fortschritte der Kryptoanalyse, auch mit KI, können das zwischen zwei Versionen ändern.
  - **Umfang:** kurz, aber an Primärquellen: BSI (TR-02102 und Meldungen), NIST, NCSC,
    dazu die Ankündigungen der eingesetzten Projekte (OpenSSH, OpenSSL, WireGuard, age,
    Tor, Let's Encrypt). Blogs und Presse sind nur Hinweise.
  - **Ergebnis:** `docs/kryptografie.md`, Abschnitt „Prüfung für vX.Y“, mit Datum,
    Bewertung je Verfahren, betroffenen Stellen nach Dringlichkeit und Quellen. Er
    ersetzt den der vorigen Version; Register und Hinweise werden angepasst. Die
    Release-Notes nennen das Ergebnis in einem Satz.
  - **Folgen:** Ist ein Verfahren gebrochen oder rät eine der genannten Stellen davon ab,
    nennt der Bericht an den Herausgeber die betroffenen Stellen, mehrere Optionen und
    eine Empfehlung. Ein praktisch ausnutzbarer Bruch hält die Freigabe an, bis der
    Herausgeber entschieden hat. Verfahren wechselt der Agent nicht eigenmächtig.
  - **Absicherung:** `internal/krypto` nennt Version und Datum der letzten Prüfung; ein
    Test schlägt fehl, wenn sie für die aktuelle Version fehlt.

Klassisch bleiben Signaturen: Zertifikate, DKIM, DNSSEC und die Freigabe-Signatur
(Abschnitt 5.6). Aufgezeichnetes macht ein späterer Angriff auf sie nicht lesbar, und
die Gegenstellen nehmen Post-Quanten-Signaturen noch nicht an. Der Release-Schlüssel ändert sich nicht (Abschnitt 0). Tor bestimmt
seine Verfahren selbst.

## 7. Anmeldung, Passwörter, TOTP und Sitzungen

### 7.1 Konten und Ersteinrichtung

Je eine verwaltende Identität für Admin, Mail und VPN, mit gewählten Tor-Freigaben
eine weitere für deren Verwaltung unter tor. (Abschnitt 10.6) und mit gewähltem GPS eine
für gps. (Abschnitt 10.8); standardmäßig hausmeister,
aber unabhängig gespeicherte Authentifizierungsdaten und Sitzungen. Nextcloud hat
seine eigene Identität hausmeister und zusätzliche Familienkonten. Kein gemeinsam
nutzbares Masterpasswort oder stiller Single-Sign-On-Verbund.

Die Anmeldeseiten von Admin, Mail und VPN fragen nur das Passwort ab (ab v1.2).
Der Kontoname steht fest und ist nicht änderbar; die Seite schickt ihn unsichtbar
als Feld mit `autocomplete="username"` mit, damit Passwortmanager den Eintrag
zuordnen. Fehlt der Name, gilt hausmeister; ein anderer Name wird wie ein falsches
Passwort abgewiesen. Die Fehlermeldung lautet „Das Passwort ist falsch.“

Für alle anmeldepflichtigen menschlichen Zugänge erzeugt die Installation getrennte
zufällige Initialpasswörter mit mindestens 32 Zeichen aus einem kryptografisch
sicheren Zufallsgenerator. Sie werden einmalig in der verschlüsselten interaktiven
Installationssitzung angezeigt. Kein Speichern als lesbare Passwortliste, keine
Ausgabe in Protokolle, Prozessargumente oder Shell-History. Bei fehlendem TTY ist
ein sicherer expliziter Ausgabekanal erforderlich; nicht heimlich in eine Datei schreiben.
Gehen Initialpasswörter vor der ersten Anmeldung verloren, hilft ausschließlich der
Root-Notfallbefehl aus Abschnitt 7.3.

Jeder initialisierte Zugang hat must_change_password=true. Nach erfolgreichem
Nachweis des Initialpassworts ist ausschließlich der beschränkte Einrichtungsablauf
zugänglich. Vor normalen Verwaltungsaktionen muss ein neues anderes Passwort
gesetzt und für admin/mail/vpn TOTP bestätigt sein; für Nextcloud gilt Abschnitt 10.4.
Ein abgebrochener Ablauf darf
keine vollwertige Sitzung hinterlassen. Ein Neustart erzeugt keine neuen Zugänge
und setzt die Ersteinrichtung nicht zurück.

Alle selbst gebauten Passwortannahmen prüfen mindestens 20 Unicode-Codepoints,
eine großzügige dokumentierte Maximalgröße (Standard 1.024 UTF-8-Bytes) und
begrenzten Verarbeitungsaufwand. Kein stilles Abschneiden und keine unnötigen
Zeichenklassenregeln. Einfügen und Passwortmanager bleiben erlaubt. Keine
regelmäßige Zwangsänderung, ausgenommen initiale Passwörter oder ein konkreter Vorfall.

Postfachzugangsdaten für IMAP und Submission sind keine Verwaltungszugänge: Sie
werden ausschließlich vom Server erzeugt, in der Mailoberfläche verwaltet und haben
keinen zweiten Faktor (Abschnitt 15.2). Für sie gilt nicht der Erstwechsel, und
der Root-Notfallbefehl ist für sie nicht nötig.

Für öffentliche Pads gibt es kein menschliches Loginpasswort. Etherpads native
Administrations- und Pluginschnittstellen sind extern nicht zugänglich. Nötige
interne API-Zugänge sind Dienstgeheimnisse mit eigenen zufälligen Werten, keine
Wiederverwendung der drei Verwaltungskennwörter. Falls eine native zusätzliche
Adminanmeldung aktiviert wird, braucht sie eigene Zugangsdaten und dieselbe
geschützte Zugangskette; kein ungeschützter /admin-Bypass.

### 7.2 Passwortprüfwerte und notwendige Geheimnisse

Eigene Konten verwenden Argon2id aus einer etablierten Bibliothek, pro Passwort
einen zufälligen Salt und versionierte Parameter. Ausgangsziel: 64 MiB Speicher,
drei Iterationen, Parallelität eins; auf der Referenzhardware kalibrieren. Nicht
unter die zum Releasezeitpunkt empfohlene Mindestkonfiguration absinken; als
Planungsuntergrenze gelten 19 MiB, zwei Iterationen, Parallelität eins. Ein niedriger
RAM-Bedarf rechtfertigt weder schnelle Passworthashes noch Klartextspeicherung.
Hashprüfung wird vor der Berechnung global und pro Zugang begrenzt.
Braucht ein Vorgang zwei Berechnungen (neues Passwort gegen das alte), gibt der Dienst den
Speicher dazwischen frei; er belegt nie mehr als einmal 64 MiB.
Messung S2 (lokale VM, 2 vCPU, 4 GB): Mit 64 MiB, drei Iterationen und Parallelität
eins dauert eine abgelehnte Anmeldung einschließlich TLS und Caddy etwa 0,12 Sekunden;
die Standardparameter bleiben.

TLS-/ACME-Schlüssel, TOTP-Seeds, WireGuard-Serverkey, der private Schlüssel einer
hinterlegten VPN-Anbieter-Verbindung (Abschnitt 12.5), interne Dienstzugänge,
DKIM-Schlüssel und der Schlüssel für die Absenderzuordnung müssen funktional
gespeichert werden. Sie sind keine Anmeldepasswörter. Rechte restriktiv, pro Dienst
getrennt, Secrets nicht im Git, keine Ausgabe in Status-APIs. Wo sinnvoll werden
Geheimnisse mit etablierten Bibliotheken verschlüsselt; der unüberwindbare Schutz
gegen Root darf nicht behauptet werden. Privilegierte Schlüssel liegen nicht im
allgemein lesbaren Konfigurationsbereich der Webanwendung.

### 7.3 TOTP und Wiederherstellungscodes

TOTP gemäß RFC 6238 über eine gepflegte Bibliothek, interoperabel mit KeePassXC und
üblichen Authenticator-Apps. Standard: 30-Sekunden-Schritt, sechs Stellen, maximal
ein Zeitschritt Toleranz in beide Richtungen. Bereits erfolgreich verwendete
Zeitschritte werden je Zugang atomar gegen Wiederverwendung gesperrt. Uhrabweichung
prüfen und erklären; Zeitabgleich selbst darf keine Benutzeraktivitäten übertragen.

Bei Aktivierung: aktuellen Passwortnachweis verlangen, neues Seed einmalig als
lokal erzeugten QR-Code und Text zeigen, gültigen Code bestätigen lassen und genau
zehn unabhängige Wiederherstellungscodes einmalig anzeigen. Jeder Code hat
mindestens 128 Bit Entropie. Nur geeignete Prüfwerte der Codes speichern, keine
abrufbare Klartextkopie. Erstellung, Bestätigung und Aktivierung sind atomar.
Codes erst als gültig markieren, wenn die Aktivierung abgeschlossen ist.

Ein Wiederherstellungscode ersetzt ausschließlich den zweiten Faktor, niemals das
Passwort. Verbrauch ist atomar und gilt auch bei parallelen Anfragen genau einmal.
Eine damit angemeldete Person darf den zweiten Faktor neu einrichten. Bei
admin/mail/vpn kann sie den verlorenen Faktor entfernen, muss vor erneuten
Verwaltungsaktionen aber einen neuen TOTP-Faktor aktivieren. Die Pflicht aus E04
hat Vorrang vor einem dauerhaft nur mit Passwort benutzbaren Konto.

Neue Codegeneration verlangt Passwort plus TOTP oder einen unverbrauchten Code
und ersetzt alle alten Codes. Kein Zurücksetzen über E-Mail, Supportlink,
Sicherheitsfrage oder eine Weboberfläche. Ohne Passwort und verfügbaren Faktor gibt
es in den Anwendungen keinen Recoverypfad.

Einziger Notfallweg ist der Root-Befehl `familienwoelkchen account-reset <zugang>`
mit den Zugängen `admin`, `mail`, `vpn`, `tor` (nur mit gewählten Tor-Freigaben)
und `nextcloud-hausmeister`. Root und
Serverkonsole liegen ohnehin außerhalb der Kontoschutzgrenze (Abschnitt 3.2); der
Befehl macht diese Grenze ehrlich bedienbar. Er läuft nur interaktiv als Root über
SSH oder Konsole und verlangt die Bestätigung durch Eingabe des Zugangsnamens. Er
erzeugt ein einmaliges Initialpasswort mit Ausgabe nach Abschnitt 7.1, macht
Passwortprüfwert, TOTP-Seed, Wiederherstellungscodes und alle Sitzungen des Zugangs
ungültig und erzwingt bei der nächsten Anmeldung die TOTP-Einrichtung. Fehlt der
Zugang noch (Tor-Freigaben nach einem Update oder einer späteren Wahl), legt er ihn
an. Für admin, mail, vpn und tor setzt er zusätzlich must_change_password und erzwingt damit vorher den
Passwortwechsel. Für hausmeister in Nextcloud nutzt er die unterstützten
Nextcloud-Befehle: Passwort setzen, TOTP zurücksetzen (`twofactorauth:disable`),
alle Sitzungen und App-Passwörter löschen (`user:auth-tokens:delete`). Einen
erzwungenen Passwortwechsel gibt es in Nextcloud nicht (Abschnitt 10.2). Jede Ausführung erzeugt das Ereignis
ACCOUNT_EMERGENCY_RESET und eine Benachrichtigung (Abschnitt 16.4). Es gibt keinen
Web-, API- oder Brokeraufruf dieses Befehls.

### 7.4 Sitzungen und Websicherheit

Zufällige serverseitige Sitzungstokens mit mindestens 256 Bit Entropie, serverseitig
nur als Prüfwert. Cookies Secure, HttpOnly, SameSite=Strict, Path=/, ohne Domain-
Attribut, bevorzugt __Host-Präfix. Jede Subdomain hat ihre eigene Sitzung.
Sitzungswechsel nach Authentifizierung, Passwort-/Faktoränderung und Eskalation.
Standard: 30 Minuten Inaktivität, acht Stunden absolute Laufzeit. Reboot darf
Sitzungen beenden; Sitzungen gehören nicht in Backups.

Zustandsänderungen ausschließlich über passende Methoden mit CSRF-Token und
Origin-Prüfung. Kein CORS für fremde Origins. Enge Content-Type-/Schema-/Größen-
prüfung, unbekannte Felder ablehnen, vorbereitete Datenbankabfragen, HTML-Escaping,
keine privilegierten Entscheidungen im Browser. Dateien, URLs und Domainnamen
gegen Traversal, Headerinjection, SSRF, DNS-Rebinding und übergroße Eingaben schützen.

Export, Restore, Faktoränderung, endgültige Löschungen,
Sperren oder Löschen eines Pads, Abwählen einer Komponente und vergleichbar
sensible Vorgänge erfordern eine höchstens fünf Minuten alte
erneute Passwort- und Faktorbestätigung. Fehlt sie, leitet die Aktion zur Seite
„Bestätigen“ und nach erfolgreicher Bestätigung zurück auf die Seite, von der die
Aktion kam (nur eigene Seiten derselben Verwaltung, sonst „Konto und Sicherheit“);
dort löst der Betreiber die Aktion erneut aus. Passwortänderung sperrt bisherige Sitzungen.
Keine frei editierbaren Cronjobs, Firewallregeln, Paketquellen oder Shellfelder.

### 7.5 Ratenbegrenzung und Client-Rechenaufgaben

Ausgangswerte für die Lastprüfung; Änderungen benötigen Messung und dokumentierte
Grenzen. Limits gelten vor teuren Parsern, Passwortprüfungen oder Padneuanlagen.

| Eingang | Anfangsbegrenzung |
|---|---|
| Passwort-/Faktorversuche | Je öffentliche Quelladresse (IPv6 je /64) fünf Versuche je Minute mit Burst fünf; zusätzlich je Konto Backoff ab dem fünften Fehlversuch in Folge (1 Sekunde, je weiterem Fehlversuch verdoppelt, höchstens 30 Sekunden, Zähler verfällt nach 30 Minuten ohne Fehlversuch, getrennt für öffentliche und Tunnelanmeldungen) und dienstweiter öffentlicher Grenzwert von 30 Versuchen je Minute; getrenntes Kontingent für Anmeldungen über den WireGuard-Tunnel |
| Aufwendige Passwortprüfungen | Höchstens eine gleichzeitig je Verwaltungsdienst; insgesamt reserviertes Hash-Speicherbudget; keine unbegrenzte Warteschlange |
| Neue Pads | Je Quell-IP drei je Minute mit Burst fünf; insgesamt zehn je Minute und zusätzlich das Bestands-/Plattenlimit |
| Öffnen von Pads | Je Quell-IP 30 je Minute mit Burst 60; bestehende Editorverbindungen getrennt begrenzen |
| Editor-Nachrichten | Größen-/Ratenlimit je Verbindung, Ausgangswert 30 Änderungen je Sekunde; begrenzte globale Verbindungen nach Abschnitt 11 |
| Eigene JSON-APIs | Normalerweise höchstens 64 KiB je Body, 32 KiB Header, begrenzte Seitengröße und Verarbeitungszeit; explizite Streamingrouten sind gesonderte Ausnahmen |
| SMTP | Begrenzte gleichzeitige Verbindungen, maximal 20 Empfänger je Nachricht, Header-/MIME-Tiefenlimits und wirksames Nachrichten-/Queuebudget |
| IMAP-/Submission-Anmeldung | Nur Fehlversuche zählen: je öffentliche Quelladresse (IPv6 je /64) fünf je Minute mit Burst 20, dienstweit 30 je Minute mit Burst 60 (nach einem Neustart 20), dazu der Backoff je Postfach wie oben; alles nur im RAM. Eine Quelle, die sich in den letzten 30 Minuten erfolgreich an einem Postfach angemeldet hat, behält dafür ein eigenes Kontingent, Tunnelanmeldungen haben ebenfalls ein eigenes; so sperren Fremde niemanden dauerhaft aus. Höchstens 20 gleichzeitige IMAP-Verbindungen je Postfach und Quelladresse. Ist der Anmeldeschutz nicht erreichbar, wird keine Anmeldung angenommen |

Als Passwort-/Faktorversuch zählen die Anmeldung (Passwort und Faktor), die frische
Bestätigung (Abschnitt 7.4) und die Passwortänderung mit Nachweis des aktuellen
Passworts. Nicht als Versuch zählen der Erstwechsel in der Einrichtungssitzung und
die Bestätigung des eigenen neuen TOTP-Geheimnisses bei der Einrichtung: Beide raten
kein bestehendes Geheimnis, und ihren Aufwand begrenzt die globale Sperre der
Passwortprüfung.

Quelladressbezogene Limits fassen IPv6-Adressen je /64-Präfix zusammen und
behandeln IPv4 je Einzeladresse. Anmeldungen, die über den eigenen WireGuard-Tunnel
mit einer internen Peeradresse eintreffen, haben ein eigenes Kontingent je Peer und
ein eigenes dienstweites Kontingent, das vom öffentlichen Ansturm unabhängig ist. So
bleibt die Verwaltung per VPN erreichbar, wenn öffentliche Versuche das öffentliche
Kontingent ausschöpfen. Das VPN-Kontingent lockert keine Passwort-, TOTP- oder
Kontoprüfung.

IP-bezogene Limiter ausschließlich im RAM, maximal 10.000 Einträge je Schutzinstanz,
höchstens 30 Minuten unbenutzte Einträge, begrenzte LRU-/TTL-Verwaltung. Bei voller
Tabelle greifen zusätzlich dienstweite Limits; kein unbegrenztes Allokieren und
kein stilles Abschalten des Schutzes. Nach Neustart darf der Verlust dieser
flüchtigen Tabellen nicht zu einer unbeschränkten Anlaufphase führen. Fehlversuche
verursachen keine dauerhafte Kontosperre, die ein Fremder allein auslösen kann.
IP-/Konto-/Dienstgrenzen und authentisierte Download-/Uploadlimits getrennt behandeln.

Client-Rechenaufgaben sind als adaptive Ergänzung für Browserzugriffe zu prüfen,
insbesondere vor Padneuanlage oder wiederholten Loginversuchen. Nur eine etablierte
gepflegte Lösung ohne Fingerprints, Drittanbieter und eigene Kryptoprotokolle kommt
in Betracht. Ihre Prüfkosten und Umgehungsgrenzen müssen gemessen werden. Sie
dürfen keine Nextcloud-Sync-, WebDAV-, SMTP- oder WireGuard-Clients zum Ausführen
von Browser-JavaScript zwingen. Ein kompatibler Nachweis fehlt in dieser Planung;
daher tragen die verbindlichen harten Limits die Basissicherheit. S0 hat keine
Ergänzung gefunden, die die Prüfung besteht: Keine solche Lösung ist in Debian 13
gepflegt, und jede Lösung mit Browser-JavaScript bräuchte Ausnahmen für die genannten
Clients. Das Profil enthält deshalb keine.

## 8. Datenhaltung, Protokolle und Datenschutz

### 8.1 Verbindliche Datenmatrix

| Datenklasse | Inhalt und erlaubter Zweck | Aufbewahrung |
|---|---|---|
| Öffentliche Client-IP | Nur flüchtige Verbindung/Ratenbegrenzung; keine Speicherung in Auth-DB, Zählern oder Ereignissen | RAM, begrenzte TTL; keine Persistenz |
| Server-IP/Domain | Eigene konfigurierte Adressen, DNS/PTR und Reputationsziel | Solange konfiguriert |
| Interne VPN-Adresse | Stabile Peerzuordnung und Routing, kein öffentlicher Endpointverlauf | Solange Peer besteht |
| User-Agent/Fingerprint | Nicht für Statistik speichern; keine Fingerprinterzeugung | Nicht persistent speichern; einzige Ausnahme sind die Nextcloud-Gerätenamen |
| Nextcloud-Gerätenamen | Von Nextcloud aus User-Agent oder Clientkennung gebildeter Name eines Sitzungstokens oder App-Passworts, nur für die Anzeige „Geräte & Sitzungen“; keine Auswertung oder Statistik | Solange das Token besteht; Nextcloud-Logs bleiben nach Abschnitt 8.2 gefiltert |
| Konten | Passwortprüfwerte, Faktorstatus, geschützte Seeds, Codeprüfwerte, notwendige Sperr-/Replaywerte | Bis Kontoentfernung; Ersetzung atomar |
| Sitzungen/Limiter | Zufällige Tokens/Prüfwerte und begrenzte Versuchszähler; Sitzungen der Lernspiele nur als Prüfwert des Tokens | RAM bis Ablauf (Lernspiele: zwölf Stunden ab der letzten Interaktion); keine Sicherung |
| Nextcloud | Nutzerdateien, Konten und erforderliche Metadaten | Bis Nutzerlöschung bzw. Dateilöschung; Backupausnahme beachten |
| Pads | Inhalte, für Etherpad nötige Revisionen und pseudonyme Autoren, Anlage, letzte echte Änderung, Sperrstatus | Zwei Kalendermonate nach letzter Bearbeitung; ohne echte Inhaltsänderung nach der Neuanlage 24 Stunden nach Anlage; sofort bei Admin-Löschung |
| Padaufrufe | Nur padbezogene Tageszähler, keine Besucheridentität | Die letzten 28 Kalendertage; bei Padlöschung entfernen |
| Konten der Lernspiele | Frei gewählter Benutzername und seine Grundform, Passwortprüfwert, Erstellungszeit, Zeitpunkt einer Selbstlöschung; keine Adressen, keine Verbindung zum benutzten Einladungscode | Selbst gelöscht: 24 Stunden deaktiviert, dann gelöscht; ohne gespielten Tag in beiden Apps zwölf Monate nach dem letzten gespielten Tag (ohne gespielten Tag nach der Erstellung); sofort bei Löschung durch den Admin oder Abwahl der Lernspiele |
| Spielstände der Lernspiele | Stand je Aufgabe oder Frage (beantwortet, richtig, falsch, zuletzt richtig), Abzeichen und Kronen, Zahl der Antworten je Konto, App und Kalendertag; keine Zeitpunkte einzelner Antworten | Mit dem Konto; Kalendertage mit weniger als zehn Antworten 13 Monate |
| Einladungscodes | Stapel mit Bezeichnung, Erstellung, Ablauf, Anzahl, Widerruf; je Code nur ein HMAC-Prüfwert, verbrauchte Codes werden entfernt | Bis zum Ablauf nach acht Wochen oder zum Widerruf (entfernt im nächsten stündlichen Pflegelauf); gültige Codes gehören samt ihrem Schlüssel zur Sicherung |
| Statistik der Lernspiele | Nur aus den Tageszahlen berechnete Summen (Konten, aktive Konten, gelöste Aufgaben, Aufgaben je Konto und Spieltag für 7 Tage, 4 Wochen, 12 Monate); Werte unter 5 verborgen | Nicht gespeichert; bei jedem Aufruf berechnet |
| Tor-Freigaben | Chiffrat der Datei (Name, Typ und Inhalt nur darin), Onion-Adresse und ihr Schlüssel, Notiz des Betreibers, Anlage, Laufzeit, Ablauf, Downloadgrenze, Größe, Kopflänge, Zahl vollständiger und abgebrochener Downloads, letzter Download (Zeitpunkt), Zustand und Grund des Endes; keine Adressen oder Kennungen der Empfänger, kein Passwort | Chiffrat, Onion-Dienst und Schlüssel bis zum Ablauf (höchstens 31 Tage), zum Beenden oder bis zwei Minuten nach dem letzten erlaubten Download, dann sofort gelöscht; der Eintrag 30 Tage danach; nie in Sicherungen oder Wartungscheckpoints |
| XMPP-Konten | In Prosody: Name, SCRAM-Prüfwerte, Anlage, letzte An- oder Abmeldung, Kontaktliste, Blockliste, Profil (vCard, PEP), Mitgliedschaften und Einstellungen der Gruppenchats, Push-Registrierungen der App; im Register: Name und Grundform, Herkunft (Adminbereich, PIN, Block), Anlage, Schalter „nicht automatisch löschen“, Zeitpunkt der letzten Vorwarnung | Bis zur Löschung durch den Betreiber, zum Ablauf des Blocks oder nach 6 Monaten ohne An- oder Abmeldung (Vorwarnung 14 Tage vorher); in Sicherungen |
| XMPP-Namenssperren | Grundform gelöschter Namen und Ende der Sperre | 12 Monate nach der Löschung |
| XMPP-Geräte | Je Konto und OMEMO-Gerät: Geräte-ID, Tag der letzten Aktivität (ohne Uhrzeit), 16 Hexzeichen eines SHA-256-Prüfwerts der Ressource, unter der das Gerät zuletzt gesehen wurde (Modul `mod_fw_geraete` in Prosodys Datenbank) | Solange das Gerät in der Geräteliste steht; höchstens 28 Tage ohne Aktivität; sofort mit dem Konto |
| XMPP-Nachrichten | Nachrichten an abgemeldete Konten (Offline-Speicher); Verlauf der Gruppenchats nur im Arbeitsspeicher; kein Verlauf auf dem Server | Bis zur Abholung, höchstens 30 Tage; Gruppenverlauf bis zum Neustart von Prosody; wartende Nachrichten in Sicherungen |
| XMPP-Uploads | Datei, Name, Typ, Größe, hochladendes Konto, Zeitpunkt | 7 Tage; sofort mit dem Konto; nur im Vollbackup |
| XMPP-Statistik | Je Kalendertag Nachrichten 1:1 und in Gruppen, aktive Konten, Konten, Uploads, belegter Speicher; keine Absender oder Empfänger | Zähler in Prosody 41 Tage, im Register 31 Tage |
| XMPP-PIN | Argon2id-Prüfwert, Ablauf, Höchstzahl, Zahl angelegter Konten und Fehlversuche, Zeitpunkte der Fehlversuche der letzten Stunde ohne Adressen; Fehlversuche je Quelle (IP-Adresse oder /64) nur im Arbeitsspeicher der Seite | Bis zur nächsten PIN oder zum Schließen; Fehlversuche eine Stunde |
| GPS-Standorte | Je Meldung eines Geräts Breite, Länge, Zeitpunkt, Genauigkeit und Akkustand; alle übrigen Angaben der App (etwa WLAN-Name, Höhe, Geschwindigkeit) werden verworfen | 24 Stunden; sofort beim Anhalten oder Löschen des Geräts; nie in Sicherungen |
| GPS-Geräte und -Freigabelinks | Name, Login, Prüfwert des Passworts (HMAC-SHA-256 mit geheimem Schlüssel), Anlage, Zustand; je Link Token, Gerät, Beginn und Ende; keine Aufrufe und Adressen | Gerät bis zur Löschung; Link bis zum Ablauf (höchstens 24 Stunden) oder Beenden; beides in Sicherungen |
| Maildomains/Aliase | Domain, Alias, Herkunft, Postfachzuordnung, Sperrstatus, Erstellung, letzte angenommene Mail und Summenzähler | Solange konfiguriert; keine Einzelmailliste |
| Mail-Monatssummen | Je Kalendermonat Zahl angenommener und versendeter Mails je Domain und für den ganzen Server; keine Adressen | 12 Monate; die Summen einer Domain gehen mit ihr, die Serversumme bleibt |
| Postfächer | Gespeicherte Mails samt ihren Headern, Ordner und die für IMAP nötigen Indizes; Kontingent, Versandgrenze und Standardabsender | Mails bis zur Löschung durch den Nutzer bzw. bis zur bestätigten Entfernung des Postfachs; Backupausnahme beachten |
| Testadressen-Blöcke | Blockname, Domain, Adressen, Ablaufdatum, Kontingent, Versandgrenze und Summen; Postfächer und Zugangsdaten wie bei Alias-Postfächern, Passphrasen nur als Prüfwert | Postfächer, Mails und Zugangsdaten bis zum Ablaufdatum (gelöscht spätestens im nächsten stündlichen Bereinigungslauf danach) oder bis zur bestätigten Löschung; die Adressen danach als gesperrte Aliase, bis der Betreiber sie bestätigt entfernt |
| Postfachzugangsdaten | Prüfwert des servererzeugten Passworts und Version | Bis Neuerzeugung oder Entfernung des Postfachs; Ersetzung atomar |
| Absenderzuordnung | Mit eigenem Schlüssel gebildeter Prüfwert der Message-ID einer im Sammelpostfach zugestellten Mail und Aliasbezug; keine Absender- oder Empfängeradressen | 90 Tage nach Zustellung |
| Versandzähler | Summe versendeter Mails je Postfach und Kalendertag | Laufender und vorheriger Kalendertag |
| Mailwarteschlange | Nachrichten samt unvermeidbaren enthaltenen Headern für notwendige Zustellung | Nach Zustellung sofort entfernen; bei Störung maximal 48 Stunden |
| Received-Zeile des Mailservers | Name und IP-Adresse des einliefernden fremden Mailservers in der standardkonformen eigenen Received-Zeile (RFC 5321) als Teil der angenommenen Mail; bei eigenem Versand wird die Received-Zeile mit der Client-Adresse entfernt | Als Teil der Mail im Postfach bis zu deren Löschung; nie in Langzeitprotokolle kopieren |
| Spamprüfung | Ergebnis von Sperrlisten-, SPF-, DKIM- und DMARC-Prüfung je Verbindung | Nur flüchtig für die Annahmeentscheidung; dauerhaft nur Summenzähler je Prüfart |
| Temporäre Zustellkoordination | Nicht sprechende Job-IDs und Status für Wiederholungs-/Zählerkonsistenz, keine Mailhistorie | Nur nötige Verarbeitung; nach Abschluss maximal 24 Stunden |
| VPN-Messungen | Peer-ID, letzte erfolgreiche Verbindung, stündliche Byte-Summen je Peer, je Peer und Kalendertag gemessene und verbundene Minuten (ohne Uhrzeiten); dazu anonyme stündliche Byte-Summen aller Peers ohne Peer-ID | Verkehr je Peer gleitend 336 Stunden, Minuten je Tag 15 Tage, anonyme Summen gleitend 720 Stunden; letzte Verbindung solange Peer besteht; Löschen des Peers entfernt seine Werte |
| Ausgehender Verkehr des Servers | Summe gesendeter Bytes der Ethernet-Schnittstellen je Kalendermonat, letzter Zählerstand mit Boot-ID, Beginn der Erfassung, Warnschwelle, in diesem Monat gemeldete Warnstufen | Laufender und voriger Monat; Zählerstand nur aktuell und nicht in Sicherungen |
| VPN-Anbieter-Verbindung | Optionaler Name, privater Schlüssel, Tunneladressen, DNS-Server, Endpunkt, öffentlicher und gegebenenfalls gemeinsamer Schlüssel der WireGuard-Verbindung zum Anbieter; letzter Handshake | Bis der Betreiber sie entfernt oder ersetzt; Handshake nur aktuell |
| Anbieter-Geschwindigkeit | Je Messung Zeitpunkt, Nummer der Verbindung, Datenrate und Erfolg; keine Geräte- oder Zieldaten | 7 Tage; beim Ersetzen oder Entfernen der Verbindung sofort |
| Impressumtext | Vom Betreiber eingegebener Text der Seite `/impressum/` | Solange gesetzt |
| DNS-Statistik | Summen pro Peer/Resolver/Zeitfenster, Cache-/Sperr-/Fehlerzähler, Sperren je Liste und Stunde (beteiligt, allein) über alle Geräte; keine Domainnamen | Standard 14 Tage, Resolveranzeige letzte 24 Stunden; Summen einer Liste gehen mit ihr |
| DNS-Cache | DNS-Antworten ausschließlich für Funktionscache, ohne Queryhistorie | RAM, begrenzte Größe und gültige TTL |
| Servermetriken | Minutenaggregate für CPU und RAM, keine Nutzerkennungen | Sieben Tage; aktuelle Platte zusätzlich live |
| Fehlerereignisse | Kontrollierter Ereigniscode, Komponente, Zeit, Schwere, sichere Zahlen, Wiederholungszahl | Letzte 90 Tage, begrenzter Speicher |
| Reputationsstatus | Liste, geprüftes eigenes Ziel, Zeitpunkt, Ergebnis und sichere Fehlerklasse | Aktueller Zustand plus höchstens 90 Tage Statuswechsel |
| Lückenabgleich | Ökosystem, Name und Version der U1-Bestandteile, gemeldete Kennungen und Schwere, betroffener Teil, als ungenutzt erkannte Kennungen, Version einer bereitliegenden Freigabe und Ergebnis ihres Vergleichs, Zeitpunkt und sichere Fehlerklasse | Aktueller Zustand plus höchstens 90 Tage Statuswechsel |
| Benachrichtigungen | Ereigniscode, Empfängerstatus und Zeitpunkt der letzten Mail je Ereignis | Solange das Ereignis besteht, höchstens 90 Tage |
| Live-Diagnose | Rohausgabe eines Dienstes, ausschließlich an das Root-Terminal gestreamt | Keine Speicherung; endet mit dem Befehl |
| Umzugsvermerk | Beginn, vollständige Auslieferung, Zahl der Mails, die auf fremde Server warteten | Solange der Server für einen Umzug angehalten ist (Abschnitt 17.6) |
| Kleine Benutzerbackups | Ausgewählte Komponenten, verschlüsseltes Archiv | Zugriff endet nach 48 Stunden; geplanter Löschzeitpunkt ebenfalls nach 48 Stunden, Fehlergrenze gemäß Abschnitt 17 |
| Vollbackup-Stream | Ausgewählte vollständige Daten; kein vollständiges lokales Archiv | Nur Stream und begrenzte Hilfsdateien; fremde Downloads außerhalb der Kontrolle |
| Wartungscheckpoint | Für begründete Rückabwicklung nötiger Code/DB/Konfiguration | Nach erfolgreicher Wartung maximal 48 Stunden; fester Platzdeckel |

Nutzer können selbst IP-Adressen oder personenbezogene Inhalte in Dateien, Pads
oder Mails schreiben. Solche Nutzinhalte werden nicht heimlich durchsucht oder
umgeschrieben. Einzige sichtbare Ergänzung ist der Empfangsvermerk über Mails im
Sammelpostfach (Abschnitt 15.2). Das IP-Verbot betrifft die zusätzlich durch den Betrieb erzeugte
Verbindungs- und Analysedatensammlung, nicht die Beschädigung gewünschter Inhalte.
Unvermeidbare SMTP-Nachrichtenheader in Warteschlange und Postfächern zählen zu
E-Mail-Inhalten; sie dürfen nicht zusätzlich in Langzeitprotokolle kopiert werden.
Die eigene Received-Zeile mit der Adresse des einliefernden fremden Mailservers und
die Nextcloud-Gerätenamen sind die einzigen ausdrücklichen Ausnahmen vom Verbot
betrieblich erzeugter Verbindungs- und Clientdaten; die Datenmatrix begrenzt sie.
Adressen von Mailprogrammen der Nutzer werden nicht gespeichert.

### 8.2 Protokollkonzept

Keine Access-Logs. Rohausgaben von Caddy, PHP, Nextcloud, Node/Etherpad, Postfix,
Tor, SSH, systemd und Datenbanken dürfen nicht ungeprüft auf Platte gelangen.
Das Entfernen eines einzelnen client_ip-Felds genügt nicht: Adressen und Geheimnisse
können in Fehlermeldungen, Stacktraces, URLs, Dateinamen und verschachtelten Feldern stehen.

Persistent gespeichert werden ausschließlich typisierte, vorab freigegebene
Ereignisfelder. Die Benutzeroberfläche übersetzt feste Codes wie
MAIL_DELIVERY_TLS_UNAVAILABLE oder DISK_GUARD_ACTIVE in verständliche deutsche
Erklärungen. Unbekannte rohe Fremdtexte werden verworfen; stattdessen ein
generischer sicherer Fehlercode. Komponentennamen und Fehlerparameter sind
Allowlistwerte, keine vom Angreifer gelieferten Texte. Fehler werden mit Zustand,
erstem/letztem Auftreten und Wiederholungszahl zusammengefasst.

Standardprofil: Journald ohne persistente oder flüchtige Rohlogspeicherung
(Storage=none) und ohne ungeprüfte Weiterleitung; klassische Syslog-/Auth-/Web-
Logdateien bleiben deaktiviert. Eine vorangestellte Auswertung darf flüchtige
Fremdereignisse nur zu freigegebenen Ereigniscodes reduzieren, bevor etwas
gespeichert wird. Funktionszustände und Exitcodes werden unabhängig überwacht.
Spezifische Anpassungen sind je Dienst nachzuweisen; StandardError=null allein
unterbindet keine separaten Syslog- oder Dateilogger.

Für die Fehlersuche kann Root mit `familienwoelkchen diagnose <dienst>` die
Rohausgabe eines einzelnen Dienstes live im Terminal mitlesen. Der Abgriff setzt an
der vorangestellten Auswertung an, die Rohausgaben ohnehin flüchtig verarbeitet;
journald bleibt bei Storage=none. Die vorangestellte Auswertung empfängt die
Rohausgaben über journalds Weiterleitung (`ForwardToSyslog=yes`) an einem eigenen
Datagramm-Socket unter `/run/systemd/journal/syslog`; fehlt der Empfänger, gehen
Zeilen verloren, aber kein Dienst blockiert (in S0 für Postfix nachgewiesen). Er ist nur über einen Root-Socket erreichbar,
puffert nur begrenzt im RAM, speichert nichts und endet mit dem Befehl, spätestens
nach 60 Minuten. Die Ausgabe kann Client-Adressen enthalten und erscheint nur auf
dem Bildschirm des Root-Nutzers. Das Adminpanel zeigt einen laufenden Abgriff an,
und jede Nutzung erzeugt ein Ereignis ohne Inhalt. Es gibt keinen Webzugriff und
keine Brokeroperation dafür.

SSH-/PAM-Loginhistorien, wtmp, btmp, lastlog, Firewall-LOG/NFLOG, Paketcaptures,
Proxy-Fehlerdateien und Crashdumps gehören zur Prüfung. Zulässig bleiben die
Protokolle der Paketverwaltung (`/var/log/apt`, `/var/log/dpkg.log`,
`/var/log/unattended-upgrades`); sie enthalten Paketnamen und -versionen, keine
Verbindungs- oder Clientdaten. cloud-init schreibt nach Syslog, das nichts speichert;
die bei jedem Start angelegte Datei `/var/log/cloud-init.log` bleibt leer, was der
Selbsttest prüft. Kein unverschlüsselter
Disk-Swap, keine Hibernation oder Core-Dumps. Falls überhaupt Swap benötigt wird,
nur ein begrenzter RAM-basierter zram-Bereich und kein Auslagern auf persistenten
Datenträger. Zram ist keine Erweiterung der tatsächlich vorhandenen RAM-Kapazität.

Die Fehlerübersicht umfasst 90 Tage mit Deduplizierung und einem anfänglichen
Gesamtbudget von 64 MiB. Bei Ausschöpfung keine heimliche Übernahme beliebiger
Rohlogs und kein Füllen der Platte: Ereignisse weiter aggregieren, Grenzen und
gegebenenfalls verlorene Detailauflösung sichtbar melden. Die Abnahme muss das
erwartete sowie ein begrenztes Angriffsprofil ohne Verlust wichtiger Zustandswechsel abdecken.

### 8.3 Erlaubte Außenkontakte

Browser laden ausschließlich Ressourcen der eigenen Installation. Keine CDNs,
Webfonts, fremden Bilder, Karten, Skripte, Trackingpixel, Telemetrie, externen
Captchas oder Fehlertrackingdienste. Mailinhalte werden in der Verwaltung nicht
als fremdes HTML gerendert; es gibt keine externe Bildnachladung aus Mails.

Einzige benannte Ausnahme sind die Werkzeuge unter `/werkzeuge/` der Startseite
(Abschnitt 10.1): AudioTeppich lädt beim Abspielen Podcast-Feeds, Folgen und
Titelbilder der vom Nutzer gewählten Podcast-Server, teils direkt im Browser, teils
über den Podcast-Abruf des Servers. Die übrigen Werkzeuge laden nichts Fremdes; ihre
Verweise auf fremde Seiten sind bloße Links. Für `/werkzeuge/` gilt deshalb eine
eigene, weitere CSP (Abschnitt 10.1); alle anderen Seiten behalten die strenge.

Notwendige serverseitige Außenkontakte sind eine getrennte Klasse: geprüfte
Paket-/Releasequellen, Zertifizierungsstelle, konfigurierte DoH-Dienste der VPN-Peers,
autoritative DNS-Server über den lokalen Resolver (Abschnitt 6.1), Blocklistquellen,
Mailgegenstellen, Tor-Einstiegsknoten, der WireGuard-Endpunkt einer vom Betreiber
hinterlegten VPN-Anbieter-Verbindung und durch sie der DNS-Server des Anbieters sowie
die Testdatei von `speed.cloudflare.com` für die Geschwindigkeitsmessung
(Abschnitt 12.5), NTS-Zeitserver, ausdrücklich ausgewählte
Reputations- und Sperrlistendienste, osv.dev für den Lückenabgleich
(Abschnitt 18.5), mit gewähltem XMPP und eingeschalteter Föderation andere
XMPP-Server, mit denen Konten schreiben, und die Push-Dienste der iPhone-Apps
(Abschnitt 10.7), mit gewähltem GPS einmalig je Karte die Kartendatei aus der
Freigabe auf GitHub (Abschnitt 10.8) sowie der Podcast-Abruf der Werkzeuge, der nur für Geräte im eigenen
VPN fremde Feeds und Audiodateien durchreicht (Abschnitt 10.1). Außenkontakte sind zweckgebunden und begrenzt; keine Übermittlung
von Zugangsdaten oder Statistikprofilen an Analyseanbieter.

Nextclouds eigene Außenkontakte außerhalb dieser Liste sind abgeschaltet,
insbesondere die Internetverbindungsprüfung gegen fremde Webseiten, weather_status,
nextcloud_announcements, serverseitige Linkvorschauen und der Push-Proxy für
Mobil-Apps. Die Nextcloud-Apps auf Mobilgeräten erhalten deshalb keine
Push-Benachrichtigungen; README und Adminpanel erklären das. App-Store und
Releasequelle von Nextcloud gehören zu den geprüften Releasequellen (Abschnitt 18.1).
systemd erzwingt das zusätzlich (Befund F-12): PHP-FPM und Hintergrundjobs von
Nextcloud laufen mit `RestrictAddressFamilies=AF_UNIX` und `IPAddressDeny=any`;
Datenbank und Valkey erreichen sie über Unix-Sockets, und Code und Apps holt der
Installer als root.
Für Nextcloud 35 ist in S0 nachgewiesen, dass folgende unterstützte Einstellungen
alle Standardkontakte abschalten (0 DNS-Abfragen und 0 Verbindungen über alle
Hintergrundjobs, Setup-Prüfungen und Seiten): Systemwerte `has_internet_connection`,
`appstoreenabled`, `updatechecker`, `reference_opengraph` und
`knowledgebaseenabled` auf false, `lookup_server` leer; deaktivierte Apps
`nextcloud_announcements`, `weather_status`, `updatenotification`, `survey_client`,
`federation`, `sharebymail`, `firstrunwizard`, `support`, `app_api` und
`recommendations`. Die Release- und App-Quellen bezieht der Broker selbst
(Abschnitt 18.1), nicht Nextcloud.
Der Hostinganbieter und fremde Mail-/DNS-Systeme haben eigene Datenhaltung;
FamilienWölkchen verspricht nicht deren Kontrolle.

## 9. Installation, zwingende Vorprüfung und Neustart

### 9.1 Reihenfolge und Abbruchregel

Jede Neuinstallation und Wiederherstellung auf einem frischen Host beginnt mit
einer verbindlichen Vorprüfung. Fehlende zwingende Voraussetzung führt sofort
zum Abbruch mit Exitcode ungleich null. Es gibt kein Fortsetzen, Überspringen oder
Abschwächen fehlgeschlagener Muss-Prüfungen. Eine falsche Domain darf insbesondere
nicht durch Weglassen einer Komponente übergangen werden. Port 25 ist die einzige
geprüfte Netzwerkvoraussetzung, deren Fehlschlag nur eine Warnung auslöst;
Mailempfang und -versand bleiben dann bis zum Nachweis inaktiv (Abschnitt 9.2).

Die Vorprüfung erfolgt vor dauerhaften Paket-, Konto-, Konfigurations-, Firewall-,
SSH- oder Datenbankänderungen. Zulässig sind begrenzte schreibgeschützte Abfragen,
private temporäre Prüfdateien und kurzlebige Testlistener. Diese werden bei Erfolg,
Fehler und Abbruch entfernt. Ausdrücklich zulässig sind außerdem: das Aktualisieren
der APT-Paketlisten (`apt-get update`, ändert nur `/var/lib/apt/lists`); das Laden
signierter Debian-Pakete über den bisherigen Resolver des Systems in einen
temporären Prüfbereich, ohne sie zu installieren, um mit entpacktem unbound und
chrony den lokalen validierenden Resolver und die NTS-Zeit nachzuweisen; und ein
Prüfkonto bei der Staging-Umgebung von Let's Encrypt für den TLS-ALPN-01-Nachweis,
das danach deaktiviert wird. Fällt eine erst durch reale Einrichtung beweisbare
Voraussetzung aus, den Einrichtungsablauf an dieser Stelle stoppen, sichere eigene
Änderungen zurücknehmen und niemals Erfolg oder vollständige Betriebsbereitschaft melden.

Der dokumentierte Aufruf `familienwoelkchen install --check` führt dieselben
Muss-Prüfungen eigenständig aus. Nach einer Korrektur muss er erneut ausführbar sein.
Die eigentliche Installation startet ohne erfolgreiche vollständige Vorprüfung nicht.

### 9.2 Zwingend zu prüfende Voraussetzungen

| Bereich | Erforderlicher Nachweis und Fehlerbehandlung |
|---|---|
| System | Debian 13/trixie, Prozessor passend zum Programm (amd64 oder arm64), ausreichende Rechte und unterstützter Kernel; bei anderer Plattform Abbruch mit Installationshinweis |
| Virtualisierung und Kernel | Vollwertige VM mit eigenem Kernel; WireGuard-Kernelmodul, nftables, cgroups v2 und die benötigten systemd-Sandboxfunktionen nachweisbar nutzbar; Container-vServer führen zum Abbruch mit Erklärung |
| Ressourcen | Gewählte Komponenten passen zum tatsächlich nutzbaren RAM: vollständiges Profil ab MemTotal 3,5 GiB (ein 4-GB-Server meldet etwa 3,8 GiB), darunter ab 1,75 GiB nur die gemessene 2-GB-Auswahl (Abschnitt 20.1), sonst Abbruch mit Hinweis auf Abwahl oder mehr RAM; nutzbarer Platz für den Plattenplan der gewählten Komponenten aus Abschnitt 20.1 (12,9 GiB ohne, 19,0 GiB mit allen wählbaren Komponenten bei der Mindestgröße von Nextcloud; die tatsächliche Größe wählt der Betreiber danach, Abschnitt 10.3), mindestens 500 000 freie Inodes und funktionierendes hartes Budget; auf einem bestehenden Server ohne neue Speicherbereiche genügen 4,5 GiB (Abschnitt 20.1); vollständiger Installations-/Transaktionsbedarf plus Reserve muss passen |
| Werkzeuge und Zeit | Erforderliche Bootstrap-/SSH-Signatur-/Netzprüfwerkzeuge vorhanden; über NTS synchronisierte Uhr (Abschnitt 6.1), Abbruch bei mehr als 1 Sekunde Abweichung der Systemuhr von der NTS-Zeit; funktionierender lokaler validierender Resolver, gültige CA-Basis und kein unsicherer TLS-Zwangsfallback |
| Releasevertrauen | Fest enthaltener Herausgeberschlüssel stimmt exakt mit Abschnitt 5.6 überein (Fingerprint `SHA256:DK6nxysu5WxUkUOh95H7zuizbvoKmk6ZGF+idXa1Mmo`), gültige SSHSIG-Freigabe und vollständige unveränderte Installationsartefakte |
| Administration | Verwendbarer vorhandener administrativer SSH-Public-Key; bestehender Zugriff bleibt erhalten; keine notwendige fremde Installation wird überschrieben |
| Domain | Hauptdomain und www., cloud., mail., vpn., admin. sowie pad. bei gewähltem Etherpad und lernen. bei gewählten Lernspielen lösen über A auf die öffentliche IPv4 des Zielservers auf; mit aktiviertem IPv6 zusätzlich über AAAA auf dessen IPv6, ohne IPv6 existiert für diese Namen kein AAAA. lernen. prüft die Vorprüfung nur bei der Erstinstallation; danach (Update, Wiederholung) hält ein fehlender Eintrag nichts auf (Abschnitt 10.5) |
| DNS-Sonderfälle | CNAME-Ketten begrenzt korrekt auflösen; falsche, zusätzliche fremde oder veraltete A-/AAAA-Ziele, NXDOMAIN, noch ausstehende Delegation und DNSSEC-Fehler führen zum Abbruch; CAA muss den vorgesehenen Zertifikatsaussteller zulassen |
| Öffentliche Pfade | Erforderliches Routing/Firewall, freie oder eindeutig eigene Portbelegung einschließlich TCP 465 und 993 sowie externer Nachweis für TCP 443 über die Zertifikatsausstellung; WireGuard-UDP gemäß vorgesehenem Prüfdialog |
| SMTP ausgehend (Warnung) | Tatsächliche TCP-Verbindung auf Port 25 zu mindestens zwei voneinander unabhängigen dokumentierten geeigneten SMTP-Prüfzielen; Prüfziele sind die Mailserver (MX mit niedrigster Präferenz) von posteo.de, gmx.net und mailbox.org; nachgewiesen ist Port 25, wenn über IPv4 mindestens zwei davon die SMTP-Begrüßung senden; danach nur `QUIT`, keine Mail zur bloßen Portprüfung versenden. Weil der Versand IPv4 bevorzugt (Abschnitt 15.5), wird das Ergebnis über IPv6 nur angezeigt und hält den Mailbetrieb nicht an; ein Hinweis entsteht dabei nur, wenn eine IPv6-Verbindung zu einem Prüfziel mit IPv6-Adresse scheitert. Prüfziele ohne Adresse der jeweiligen IP-Familie zählen nicht als gescheiterte Verbindung; über IPv4 werden sie als „nicht prüfbar“ ausgewiesen, über IPv6 nicht erwähnt, weil fehlendes IPv6 bei den Zielen kein Problem der Instanz ist. Ein Fehlschlag über IPv4 führt zu deutlicher Warnung statt Abbruch; Mailempfang und -versand bleiben inaktiv |
| SMTP eingehend (Warnung) | Auf eigener IPv4 und gegebenenfalls IPv6 bindbarer Port 25 und offene lokale Firewall; die externe Erreichbarkeit belegt erst die Testmail aus Abschnitt 15.1. Ein Fehlschlag oder fehlender Nachweis führt zu deutlicher Warnung statt Abbruch; Mailempfang und -versand bleiben bis zum Nachweis inaktiv; kein Schluss allein aus einer funktionierenden ausgehenden Verbindung |
| Zertifikate | Erreichbarer TLS-ALPN-01-Pfad auf 443, funktionierende Auflösung und Ausstellerkommunikation; die erfolgreiche Ausstellung gilt als externer Nachweis für TCP 443; eine nicht mögliche Zertifikatsausstellung beendet die Einrichtung |

Nicht zwingende Prüfung mit deutlicher Warnung: Reverse-DNS (PTR). Für die
öffentliche IPv4 und gegebenenfalls IPv6 soll ein PTR-Eintrag auf mail.HAUPTDOMAIN
zeigen, der wiederum auf dieselbe Adresse auflöst (forward-confirmed reverse DNS);
der SMTP-HELO-Name ist mail.HAUPTDOMAIN. Fehlt der Eintrag oder passt er nicht,
bricht die Installation nicht ab. Der Installer zeigt eine deutliche Warnung mit
Ursache, Auswirkung (selbst versendete Mails können von Empfängern als Spam
eingestuft oder abgelehnt werden), Sollwert und Hinweis, dass PTR meist in der Verwaltung des
Hosters gesetzt wird. Bis der Eintrag passt, zeigen Adminpanel-Statusübersicht und
Mailoberfläche dauerhaft den Hinweis „Reverse-DNS fehlt“ beziehungsweise „Reverse-DNS
passt nicht“; der tägliche Selbsttest prüft erneut und entfernt den Hinweis nach
erfolgreicher Prüfung.

Ein Host kann seine öffentliche eingehende Erreichbarkeit nicht allein durch
einen lokalen Loopback- oder Hairpin-Test beweisen. Für TCP 443 gilt die
erfolgreiche Zertifikatsausstellung über TLS-ALPN-01 als externer Nachweis. Sie belegt
IPv4 sicher, IPv6 aber nicht: Let's Encrypt versucht bei A und AAAA zuerst IPv6 und
wiederholt nach einem Verbindungs-Timeout über IPv4. Ist IPv6 aktiviert, verlangt die
Vorprüfung deshalb zusätzlich einen Prüfnamen nur mit AAAA-Eintrag
(`v6check.HAUPTDOMAIN`) und führt für ihn eine TLS-ALPN-01-Validierung gegen die
Staging-Umgebung von Let's Encrypt aus; das Ergebnis wird nur als Nachweis genutzt,
das Zertifikat nicht. Die DNS-Anleitung nennt den Eintrag. Für TCP 25 eingehend liefert die bewusst ausgelöste
Testmail aus Abschnitt 15.1 den externen Nachweis. Keine Prüfclients auf
Betreiberrechnern, keine eigenen oder fremden Prüfdienste, keine heimliche
Telemetrie und keine willkürlichen Portscans.

Für Hauptdomain/Subdomains sind alle veröffentlichten Zieladressen relevant;
ein einzelner korrekter A-Eintrag gleicht ein kaputtes AAAA nicht aus. Proxydienste,
die TLS-ALPN-01 oder SMTP verhindern, gelten ohne ausdrücklich unterstützten
geprüften Pfad nicht als korrekte Domainanbindung. DNS-Caches und noch nicht
abgelaufene TTLs sind in der Abhilfe zu erklären. Eine konfigurierbare spätere
Maildomain wird bei ihrer Aktivierung zusätzlich mit ihren MX-/SPF-/DKIM-
Voraussetzungen geprüft.

### 9.3 Verständliche Hilfe bei jedem Abbruch

Die Ausgabe nennt sicheren Fehlercode, betroffene Voraussetzung, beobachtete
Fehlerklasse, erforderlichen Sollzustand, konkrete Korrekturschritte und den
Befehl für eine erneute Vorprüfung. Ein generisches „Installation fehlgeschlagen“
genügt nicht; hat ein Fehler keine eigene Abhilfe, nennt der Installer allgemeine
Schritte. Fehlgeschlagene und deshalb noch nicht mögliche Prüfungen werden getrennt
gezählt, beide blockieren; die Schlusszeile nennt den ersten zu behebenden Fehler. Die
Abschlussmeldung nennt genau die von außen offenen Ports, erzeugt aus derselben Liste wie
die Firewallregel. Beispiele für Hilfekategorien:

- DNS: die erforderlichen Namen mit A-/AAAA-Sollwerten im DNS-Konto setzen,
  widersprüchliche Ziele korrigieren, Delegation/TTL abwarten und neu prüfen.
- Port 25 (Warnung, kein Abbruch): ausgehende Anbieterfreigabe, eingehende
  Hosting-Firewall und lokale Firewall getrennt prüfen; konkrete Richtungen/IP-Familien
  nennen. Ist die Anbieterfreigabe vorhanden, nicht pauschal erneut eine Freigabe
  verlangen. Hinweis, dass Mailempfang und -versand bis zum Nachweis inaktiv bleiben
  und wo die Prüfung später wiederholt wird.
- Portkonflikt: betroffenen Port und sicher ermittelten Dienst nennen;
  bestehende fremde Software nicht selbst löschen. Ein Port gilt als eigen belegt,
  wenn einer der Prozesse, die den lauschenden Socket halten, ein eigener Dienst
  ist; Kindprozesse erben ihn (Postfix `smtpd` je Verbindung, Dovecot `imap-login`).
- Ressourcen/Werkzeug: gemessene sichere Zahlen, benötigte Mindestwerte und
  unterstützten Installations-/Paketweg nennen.
- Signatur: zwischen fehlender Signatur, nicht passendem Schlüssel, geändertem
  Artefakt und unzulässiger Rückstufung unterscheiden; keinen
  Umgehungsbefehl anbieten.

Erforderliche eigene Domain-/Serveradressen dürfen in der Installationshilfe
stehen; keine geheimen Werte oder fremden Clientadressen in dauerhafte Logs
übernehmen. Die Vorprüfung endet vor der Ausgabe produktiver Initialpasswörter
und dem Anlegen produktiver Daten. Wiederholung setzt keine Zugangsdaten zurück.

### 9.4 Durchführung und Bedienbarkeit

Erst nach erfolgreicher Vorprüfung die vollständig verifizierten Pakete und
Komponenten installieren. Konfiguration vor Austausch validieren und atomar
installieren. Netzwerk-/SSH-Änderungen schützen durch einen getesteten lokalen
Rollbacktimer gegen Lockout, ohne einen Passwortzugang zu öffnen. Bestätigt wird
eine solche Änderung nur aus einer neuen SSH-Sitzung, die nach der Änderung
aufgebaut wurde (`familienwoelkchen install --ssh-bestaetigen`); die Frist beträgt
standardmäßig 9 Minuten und ist mit `--ssh-bestaetigungsfrist` zwischen 2 und 30
Minuten einstellbar. Ohne Bestätigung nimmt ein systemd-Timer die Änderung zurück,
auch wenn der Installer nicht mehr läuft. Bei einem Update läuft der Installer im
Auftragsdienst; `familienwoelkchen update --netz-bestaetigen` führt deshalb selbst durch
die Bestätigung: Vorab steht der Ablauf. Sobald die Änderung wartet, erscheinen einmal
„JETZT BESTÄTIGEN“ mit Befehl, SSH-Port und Uhrzeit des Fristendes und danach ein
Countdown. Auf die Bestätigung folgt eine Rückmeldung, nach verstrichener Frist der
Hinweis auf die Rücknahme (Unit-Test mit eingestellter Uhr; Labor). Abgebrochene
Installation reparierbar und erneut ausführbar halten; vorhandene Schlüssel,
Passwörter und Daten nicht überschreiben. Der Paketschritt schließt vor
`apt-get install` eine unterbrochene Paketinstallation mit
`dpkg --configure -a --force-confold` ab (sonst verweigert apt jede Wiederholung mit
„dpkg was interrupted“) und gibt dpkg und apt je bis zu 40 Minuten: Ein Abbruch
mitten im Entpacken ist schlimmer als Warten auf eine langsame Platte.

Nur unvermeidbare Informationen interaktiv erfragen; sichere Werte selbst
ermitteln. Im Terminal gilt die Fortschrittsanzeige nach Abschnitt 9.6.
Nichtinteraktive Aufrufe liefern sichere strukturierte Statusereignisse
und eindeutige Exitcodes. Initialpasswörter nur im gesonderten einmaligen sicheren
Ausgabekanal, niemals in Fortschritts- oder Fehlerlogs.

Schutz gegen Eingriffe über die Virtualisierung: Der Installer entfernt bei jeder
Installation und jedem Update das Paket `qemu-guest-agent`, falls vorhanden, und
maskiert `qemu-guest-agent.service`, damit eine spätere Paketinstallation den
Agenten nicht startet. Über den Agenten könnte der Hypervisor im Gast Befehle
ausführen, Dateien lesen und Passwörter setzen. Besteht `/etc/cloud`, legt er
`/etc/cloud/cloud-init.disabled` an; cloud-init übernimmt danach keine Einstellungen
und Schlüssel mehr aus der Metadatenquelle des Hosters, die beim ersten Start
geschriebene Netzkonfiguration bleibt. Der Selbsttest (16.2) prüft beides, die
Integritätsprüfung (16.5) meldet einen wieder auftauchenden Gastagenten. Die
Funktion „Root-Passwort zurücksetzen“ der Hoster-Konsole wirkt danach nicht mehr; das
README nennt das sowie das Wiedereinschalten von cloud-init. Für sehr vorsichtige
Betreiber beschreibt das README eine selbst verschlüsselte Debian-Installation (LUKS
mit Entsperren über `dropbear-initramfs`) bei Hetzner samt ihren Grenzen: Schutz der
ausgeschalteten Platte, kein Schutz gegen Mitlesen des laufenden Servers über den
Hypervisor oder gegen einen veränderten Startbereich, Stillstand nach jedem
Neustart bis zum Entsperren. FamilienWölkchen selbst richtet LUKS nicht ein und
setzt es nicht voraus.

Alle unterstützten Produktoptionen nach Installation grafisch konfigurierbar:
Domains, Peers, Listen, Resolver, Wartung, Passwörter, Backups und Status. Externe
DNS-/Anbieterfreigaben und notwendige lokale Vertrauensankerprüfung bleiben
dokumentierte Voraussetzungen. Frei wählbare Kernel-/Upstreamoptionen sind keine
allgemeine Rootkonfiguration über das Web.

### 9.5 Sicherer Start und Wiederanlauf

Dauerhafte Dienste starten nach Reboot eigenständig. Firewall, Peer-Ablaufregeln,
Speicherschutz und Datenzustände stehen vor öffentlicher Freigabe. Eine
fehlgeschlagene Erstinstallation wird nicht durch Reboot zu einer vermeintlich
fertigen Installation. Zustand persistent klar als unvollständig markieren und
Wiederholung der Vorprüfung verlangen. Eine Störung eines bereits betriebenen
Fachdiensts wird nach den jeweiligen Ausfallregeln isoliert behandelt.

### 9.6 Fortschrittsanzeige im Terminal

Erstinstallation, Vorprüfung, Reparatur, Wiederherstellung und Updates (U1 und U2)
zeigen im Terminal jederzeit eindeutig, dass der Vorgang noch läuft und der Server
nicht hängt. Das gilt für im Terminal gestartete Vorgänge und für einen bereits
laufenden automatischen Wartungslauf, den der Betreiber über einen dokumentierten
Statusbefehl im Terminal verfolgt. Die Anzeige umfasst:

- eine kleine Animation, etwa ein sich drehendes Zeichen, die sich mindestens
  einmal pro Sekunde bewegt, auch während langer Einzelschritte ohne messbaren
  Teilfortschritt;
- einen Fortschrittsbalken über den Gesamtvorgang mit Prozentwert, Schrittzähler
  („Schritt 4 von 11“) und verständlich benannter aktueller Tätigkeit;
  Teilfortschritt innerhalb eines Schritts, wo messbar (etwa geladene Bytes,
  verarbeitete Pakete oder Dateien);
- die bereits verstrichene Gesamtzeit und die Dauer des aktuellen Schritts;
- eine ungefähre Restzeit, deutlich als Schätzung gekennzeichnet („noch etwa
  6 Minuten“).

Die Restzeit stützt sich ausschließlich auf belastbare Grundlagen: gemessene
Raten des laufenden Vorgangs und in S0/S9 auf der Referenzhardware gemessene
Schrittdauern (Abschnitt 20). Fehlt eine solche Grundlage, steht „Restzeit
unbekannt“ statt einer erfundenen Zahl. Schätzung und Prozentwert werden geglättet;
der Prozentwert läuft nie rückwärts und erreicht 100 % erst nach erfolgreichem
Abschluss.

Die Animation ist an ein echtes Lebenszeichen des ausführenden Jobs gekoppelt
(Fortschrittsereignis oder Heartbeat des Jobautomaten, Abschnitt 21.3), nicht an
einen bloßen Anzeigetimer. Bleibt das Lebenszeichen aus, steht die Animation still
und die Anzeige meldet nach kurzer Frist sichtbar, dass keine Rückmeldung mehr
kommt, mit betroffenem Schritt, verstrichener Zeit und sicherer Abhilfe.
Überschreitet ein Schritt seine dokumentierte erwartete Höchstdauer bei weiter
vorhandenem Lebenszeichen, erscheint der Hinweis „dauert länger als erwartet“ mit
der Angabe, ob Abwarten sinnvoll ist. Langsamkeit allein führt nicht zum Abbruch,
sofern der Schritt keine eigene Zeitgrenze hat.

Die Anzeige funktioniert in schmalen Terminals, vermittelt keine Information
allein über Farbe und fällt bei fehlender UTF-8-Fähigkeit oder `TERM=dumb` auf
eine ASCII-Darstellung zurück. Ohne interaktives Terminal entfallen Animation und
Zeilenüberschreibung; stattdessen erscheinen die strukturierten Statusereignisse
aus Abschnitt 9.4 einschließlich verstrichener Zeit. Fehlermeldungen und Hilfetexte
nach Abschnitt 9.3 werden nicht von der Anzeige überschrieben. Zum Abschluss
erscheinen Ergebnis und Gesamtdauer. Fortschrittsausgaben enthalten keine
Geheimnisse oder fremden Clientadressen.

## 10. Startseite und Nextcloud

### 10.1 Startseite

Schlichte Übersicht unter Hauptdomain und www mit Links zu den aktivierten
Komponenten (auch zur Verwaltung der Tor-Freigaben unter tor., sobald diese aktiv
sind; Wahl und Abwahl schreiben die Startseite neu) und danach „Sonstiges“. Oben neben dem Namen steht die Anzeige „Eigenes VPN“,
unten eine Fußleiste mit drei gleich gestalteten Knöpfen: „Impressum“, die
installierte Versionsnummer (etwa „v2.5“) und „Quelltext/GitHub“ auf das Repository
(neuer Tab). Die Versionsnummer ist bewusst öffentlich, damit Familienmitglieder
sehen, ob ihr Wölkchen aktuell ist. Keine öffentliche Anzeige von Auslastung,
Nutzern, Padlisten oder internen Fehlern. Hinweistext in einfacher Sprache:

> Dies ist eine private Cloud für den eigenen und familiären Gebrauch. Wenn du
> keine Einladung hast, bitten wir dich, die Seite wieder zu verlassen.

**Anzeige „Eigenes VPN“.** Ein grüner Punkt mit „Eigenes VPN aktiv“ erscheint, wenn
die Seite aus den VPN-Netzen abgerufen wird (IPv4-Gerätenetz und ULA-/64, auch
Geräte mit Ausgang über einen VPN-Anbieter, die den Server direkt erreichen); sonst
ein roter Punkt mit „Ohne eigenes VPN“. Ein Klick klappt eine kurze Erklärung auf.
Geräte im Tor-Modus erreichen den Server über Tor und sehen deshalb Rot; die
Erklärung der roten Fassung sagt das ausdrücklich. Umgesetzt ohne Skript: Der
Installer schreibt je Seite (Startseite, Sonstiges, Impressum) zwei statische
Fassungen, `index.html` und `index.vpn.html`; Caddy liefert die VPN-Fassung nur an
Quelladressen aus den VPN-Netzen aus und antwortet auf direkte Abrufe von außen
mit 404. Beide Fassungen tragen `Cache-Control: no-store`, damit die Anzeige beim
Ein- und Ausschalten des VPN sofort stimmt. Die Anzeige vermittelt den Zustand
nicht allein über Farbe (Text neben dem Punkt).

**Sonstiges.** Die Unterseite `/sonstiges/` hat dieselbe Gestalt wie die Startseite.
Bei aktiven Lernspielen steht dort zuerst der Link „Lernspiele“ auf
`https://lernen.domain.tld/` (Abschnitt 10.5); danach folgen fünf Browser-Werkzeuge
des Herausgebers: AudioTeppich, CookieCollector, EinhornBall, Kfz-Kosten und
Zählerstände. Der 1x1-Trainer und Erdkundig gehören nicht mehr zu den Werkzeugen und
folgen den Regeln aus Abschnitt 10.5; ihre früheren Adressen unter `/werkzeuge/`
(Seiten, Manifeste) leiten bei aktiven Lernspielen mit 301 auf `lernen.` weiter,
sonst antworten sie 404. Ihre Dateien liegen im Repository
(`internal/sonstiges/werkzeuge`, ein Test sichert die Prüfsummen) und werden unter
`/werkzeuge/` ausgeliefert. Für jedes Werkzeug gilt verbindlich:

- Es besteht aus genau einer eigenständigen HTML-Datei mit eingebettetem Skript,
  Stil und Symbolen, ohne externe Abhängigkeiten. Heruntergeladen und lokal geöffnet
  (`file://`) funktioniert es vollständig; nur was der Server ergänzt (Podcast-Abruf,
  Installation als App, Offline-Zwischenspeicher), fehlt dann. Einzige Ausnahme von
  der Ein-Datei-Regel ist `proxy.php` von AudioTeppich. Ein Test verbietet externe
  Skripte, Stile, Schriften und Bilder.
- Es funktioniert als Progressive Web App: auf dem Startbildschirm installierbar und
  ohne Netz nutzbar. Dafür liefert der Server je Werkzeug ein Web-App-Manifest
  (`/werkzeuge/NAME.webmanifest`) und einen gemeinsamen Service Worker
  (`/werkzeuge/sw.js`); beide erzeugt `internal/sonstiges`. Der Service Worker hält
  die HTML-Datei des Werkzeugs vor: erst Netz, ohne Netz der gespeicherte Stand. Die
  HTML-Datei verweist auf das Manifest und registriert den Service Worker nur über
  HTTPS; lokal geöffnet übergeht sie beides ohne Fehlermeldung. Jedes Manifest hat
  die HTML-Datei selbst als Geltungsbereich, damit die Werkzeuge getrennte Apps
  bleiben.
- Namen und Symbole folgen einem gemeinsamen Muster: Seitentitel und Manifestname
  „FamilienWölkchen · NAME“, Kurzname auf dem Startbildschirm nur „NAME“, weil
  Handys längere Namen abschneiden. Alle Symbole zeigen dasselbe Neon-Wölkchen auf
  dunklem Violett mit einem Zeichen je Werkzeug (AudioTeppich Schallwelle,
  CookieCollector angebissener Keks, EinhornBall Ball, Kfz-Kosten Auto,
  Zählerstände Zählerblitz). Das Favicon ist als
  SVG-Daten-URL in die HTML-Datei eingebettet, mit einfachen Anführungszeichen und
  `%23` statt `#`, damit das Attribut vollständig bleibt (ein Test prüft das); als PNG
  liefert der Server das Symbol für Apple-Geräte (180 Pixel) und die
  Manifestsymbole (192 und 512 Pixel) unter `/werkzeuge/symbole/`. Das Skript
  `tools/werkzeug-symbole.py` erzeugt alle Symbole aus derselben Vorlage.
- Oben steht ein kleiner Link „← FamilienWölkchen“ zur Seite `/sonstiges/`, so
  schmal wie sein Text, auch wenn die Seite ein Flex-Layout hat; lokal geöffnet ist
  er ausgeblendet.
- Die Werkzeuge tragen keine eigenen Versionsnummern; sie sind Teil der jeweiligen
  FamilienWölkchen-Version.
- Sie nennen keine früheren Domains und keinen Kontakt (ein Test verbietet beides),
  ihre Namen kommen ohne Domainendung aus, und ihr Fenster „Impressum“ enthält nur
  Haftungs- und Lizenzhinweise.
- Sie speichern nur auf dem Gerät des Nutzers. Kfz-Kosten und Zählerstände zeigen
  beim Start zuerst die Wahl „JSON-Datei öffnen“ oder „Fahrzeug anlegen“ bzw. „Neu
  beginnen“ und erst danach die eigentliche Seite. Ihre Daten stehen nur im
  geöffneten Fenster und in der Datei, die der Nutzer öffnet oder speichert; der
  Browser bewahrt nichts auf, und vor dem Schließen mit ungesicherten Änderungen
  fragt die Seite nach. Findet Zählerstände noch einen im Browser gespeicherten Stand
  (Schlüssel `fw-zaehlerstaende`), bietet es ihn auf dem Startbildschirm zur
  Übernahme an und entfernt ihn erst, nachdem er als Datei gespeichert ist. Kein
  Werkzeug ruft Nutzdaten automatisch vom Server ab.
- Alte Spiel- und Datenstände bleiben gültig (Abschnitt 0): Eine neue Fassung eines
  Werkzeugs liest jede Datei und jeden im Browser gespeicherten Stand, den eine
  frühere Fassung geschrieben hat, ohne Verlust, es sei denn, der Herausgeber verlangt
  ausdrücklich etwas anderes. Ändert sich ein Dateiformat, erhält es eine neue
  Versionsnummer; geschrieben wird die alte Versionsnummer, solange die Daten nichts
  Neues enthalten, damit frühere Fassungen die Datei weiter öffnen. Eine frühere
  Fassung lehnt eine neuere Version mit Erklärung ab, statt Angaben stillschweigend zu
  verlieren.
- Kfz-Kosten erklärt sich über den Knopf „Hilfe“ in einfachen Worten (Fahrzeug,
  Einträge, Stichtag, Ergebnisse, Restwert, Speichern und Drucken). Die Kostenart für
  Kraftstoff und Strom heißt „Tanken/Laden“; in der Datei steht weiter der Schlüssel
  `Tanken`. Die Fahrleistung
  je Monat ist mit einem Gauß-Filter (Standardabweichung 45 Tage) geglättet, um den
  Trend zu zeigen. Ihre Grafik beginnt drei Kalendermonate nach der ersten Nutzung,
  weil die Glättung am Anfang zu niedrige Werte ergibt; vorher nennt die Seite das
  Datum, ab dem sie erscheint. Die rollierenden Jahreskosten erscheinen erst, wenn die Daten mehr
  als 14 Monate umfassen; vorher nennt die Seite das Datum, ab dem sie verfügbar
  sind. Ihre Grafik lässt die ersten zwölf Monate weg. Beide Grafiken zeigen
  Jahreswechsel als gestrichelte Linien und beschriften Jahre, wenn die Daten
  mindestens drei Kalenderjahre berühren, sonst Monate in gleichmäßigem Raster.
- Zählerstände erfasst Werte auch über Zählertausch und Umzug hinweg: Die Ablesemaske
  hat je Zähler (Strom, Gas, Wasser) ein Häkchen „neuer Zähler“. Die so markierte
  Ablesung beginnt dauerhaft einen neuen Zähler; der Sprung zur vorigen Ablesung zählt
  nicht als Verbrauch, und der Zeitraum dazwischen fehlt in Durchschnitten und
  Ableitung. Am Tag des Wechsels darf der alte Zähler zusätzlich seinen Endstand
  haben. Ein rückläufiger Stand ist nur mit dem Häkchen erlaubt. Die Grafiken zeigen
  einen Zählerwechsel wie einen Jahreswechsel als senkrechte Linie, aber gestrichelt,
  und unterbrechen dort Linie und Treppe; das Ableseprotokoll und der PDF-Bericht
  nennen ihn. Dateien mit Zählerwechsel haben `version: 2` und das Feld `"neu": true`
  an der ersten Ablesung des neuen Zählers; ohne Wechsel bleibt es `version: 1`.
- Kfz-Kosten und Zählerstände tragen oben einen Link „Spenden“ zu
  ko-fi.com/posteulen (neuer Tab, nicht im Druck).
- CookieCollector öffnet je Klick genau eine zufällige Seite aus seiner Liste in einem
  neuen Tab, ohne Wiederholung, bevor alle Seiten dran waren; von allein öffnet es
  nichts. Die Liste enthält keine Seiten, die eine Standard-Sperrliste des DNS-Filters
  (Abschnitt 13.1) sperrt.

Kfz-Kosten bringt eine eigene CSP mit Prüfsummen seiner Inline-Blöcke mit; ein Test
prüft, dass sie zum Inhalt passen. Für `/werkzeuge/` gilt eine eigene CSP, weil die Werkzeuge
Inline-Skripte, `new Function` (AudioTeppich), Blob-Worker und bei AudioTeppich
fremde Podcast-Inhalte brauchen: `script-src 'self' 'unsafe-inline' 'unsafe-eval'
blob:`, `worker-src 'self' blob:`, `manifest-src 'self'`, `img-src`/`media-src`
zusätzlich `https:`, `connect-src 'self' https:`, `frame-ancestors 'none'`,
`base-uri 'none'`, `form-action 'self'`. Manifeste werden als
`application/manifest+json` ausgeliefert, der Service Worker mit
`Cache-Control: no-cache`. Die Werkzeuge haben keinen Zugriff auf Cookies der
Verwaltungsbereiche (eigene Hosts) und speichern nur im Browser des Nutzers.

**Podcast-Abruf.** AudioTeppich braucht `proxy.php`, weil viele Podcast-Server
Webseiten den direkten Abruf verbieten (CORS). Caddy reicht nur
`/werkzeuge/proxy.php` an einen eigenen PHP-FPM-Dienst
(`familienwoelkchen-podcast.service`, Konto `fw-podcast`, Socket nur für Caddy über
die Gruppe `fw-podcast-web`) weiter, und nur für Quelladressen aus den VPN-Netzen
(IPv4-Gerätenetz und ULA-/64), auch für Geräte mit Ausgang über einen
VPN-Anbieter, die den Server direkt erreichen (Abschnitt 12.5). Alle anderen
erhalten 403 mit dem Hinweis, dass der Abruf nur über das eigene VPN funktioniert;
Geräte im Tor-Modus erreichen den Server über Tor und gelten deshalb nicht als VPN. Jede andere PHP-Datei unter
`/werkzeuge/` liefert 404, nie Quelltext. Der Pool ist `ondemand` mit höchstens drei
Prozessen, 32 MiB PHP-Speicher, ohne Uploads, mit `open_basedir` auf das
Werkzeugverzeichnis, gesperrten Prozessfunktionen, `MemoryMax=128M` und
systemd-Härtung. `proxy.php` selbst lässt nur http(s), öffentliche Zieladressen,
Feeds und Audio bis 1 GB zu und speichert nichts. Fremde Herkünfte weist es ab;
`Origin: null` (die lokal gespeicherte AudioTeppich-Datei, aber auch fremde Seiten in
Sandbox-iframes) nur mit dem instanzeigenen Schlüssel im Parameter `schluessel`
(Befund F-11). Den Schlüssel (32 Zufallsbytes) legt der Installer einmal
in `/etc/familienwoelkchen/podcast/schluessel.env` an (nur root lesbar, systemd
reicht ihn als Umgebungsvariable an den Pool); `proxy.php` vergleicht in konstanter
Zeit. Öffnet man `/werkzeuge/proxy.php` über das VPN direkt im Browser (Navigation
ohne `Origin`), zeigt die Datei die vollständige Adresse zum Eintragen in der lokalen
Datei; fremde Seiten können eine Navigation nicht lesen. AudioTeppich selbst ist für alle
nutzbar, die die Seite öffnen: Es lädt Feeds und Folgen zuerst direkt im Browser
und nimmt den Podcast-Abruf nur für Server, die den direkten Abruf verbieten. Das
belastet den Server nicht. Auf der Unterseite steht bei AudioTeppich deshalb der
Hinweis „Ohne eigenes VPN (und im Tor-Modus) klappen nur Podcasts, deren Server den
direkten Abruf erlauben; für alle anderen brauchst du das eigene VPN.“

**Erscheinungsbild.** Startseite, Sonstiges, Impressum, die drei
Verwaltungsbereiche und die Etherpad-Startseite teilen ein Stylesheet `/stil.css`.
Der Betreiber wählt es im Adminbereich auf der Übersicht unter „Erscheinungsbild“
(Einstellung `erscheinungsbild`, frische Bestätigung nicht nötig, CSRF wie überall);
es gilt für alle Besucher und für Nextcloud (Abschnitt 10.2):

| Erscheinungsbild | Aussehen |
|---|---|
| Neon-Werkstatt | Synthwave-Gitter auf dunklem Violett, Neon in Cyan, Magenta und Giftgrün, Messingnieten an Flächen und Zahnräder an Marke und Überschriften; Animationen (Zahnrad, Cursor, kurzer Glitch) nur ohne „Bewegung reduzieren“ |
| Matrix (Standard) | grüne Zeichen fallen in drei Tiefen über Schwarz `#000000`, einzelne wechseln dabei; zwei Schriftzüge und selten ein roter Buchstabe; Terminalschrift in Grün `#b9ffca` mit Akzent `#2bff6e`, Warnungen gelb, Fehler rot; Kopfleiste und Mittelspalte fast deckend schwarz, Flächen deckend `#020b05` |
| Schlicht hell („Leinen“) | einfarbig warmweiß `#f7f5f0`, weiße Flächen, dunkle Schrift `#2b2722`, Akzent Petrol `#0e6655` |
| Schlicht dunkel („Schiefer“) | einfarbig dunkelgrau `#1c1a17`, Flächen `#25221e`, helle Schrift `#ece5d8`, Akzent Bernstein `#e3b766` |

Die beiden schlichten Fassungen sind auf Lesbarkeit ausgelegt: einfarbige
Hintergründe ohne Verläufe, Schatten, Animationen, Übergänge oder Muster, dieselben
Klassen wie die Neon-Werkstatt (ein Test prüft beides) und bedeutungstragende
Zeichen (✓, !, ✗, ←, ↗) auch ohne Farbe.

Matrix besteht aus dem Stylesheet der Neon-Werkstatt und den Änderungen aus
`matrix.css` und `matrix-regen.css`, beide nur für Bildschirme ohne erzwungene Farben.
Der Regen besteht aus 71 kleinen Elementen, die jede Seite mit `/stil.css` gleich hinter
`<body>` trägt (`internal/erscheinungsbild/regen.html`, für Bildschirmleser verborgen);
andere Erscheinungsbilder blenden sie aus. Zeichen und Buchstaben sind eigene
Strichzeichnungen (keine Schrift, daher auf jedem Gerät gleich), die
`tools/matrix-regen.py` reproduzierbar erzeugt und die als `data:`-SVG im Stylesheet
stehen.

- **Flüssig:** Jeder Tropfen ist ein eigenes kleines Element mit eigenem Tempo. Bewegt und
  umgeschaltet wird nur mit `transform`, `translate` und `opacity`, ohne Skript und ohne
  Neuzeichnen. Bildschirmfüllende bewegte Ebenen sind nicht erlaubt: Sie verloren ohne
  Grafikbeschleunigung bei 2560×1440 die Hälfte der Bilder.
- **Wechselnde Zeichen:** In jedem Tropfen verdecken Ersatzzeichen zeitweise einzelne
  Zeichen, je Tropfen in eigenem Takt.
- **Schriftzüge:** Je ein Tropfen liest sich von unten nach oben „FamilienWölkchen“ und
  „fcknzsfckafd“. Beide laufen ständig, an wechselnden Orten neben der Mittelspalte.
- **Roter Buchstabe:** Alle 40 Sekunden fällt für 12 Sekunden ein Tropfen mit rotem K, I
  oder A als Kopf, nie mehr als einer zugleich.

Orte und Zeiten folgen ohne Skript einer festen Abfolge, die mit jedem Laden der Seite von
vorn beginnt. Bei „Bewegung reduzieren“ steht der Regen still. Text steht nie
direkt auf dem Regen, und der Kontrast von 4,5:1 gilt selbst dann, wenn hinter dem
Schleier reines Weiß läge (Test). Für die Zeichenbilder erlaubt die
Content-Security-Policy aller Seiten mit `/stil.css` neben den eigenen Bildern nur
`img-src data:`; andere Bildquellen bleiben gesperrt.

Für alle vier gilt: nur Systemschriften und
CSS, keine Webfonts oder fremden Ressourcen, eingebettete Bilder nur bei Matrix; Textkontrast mindestens 4,5:1,
Ränder von Eingabefeldern mindestens 3:1 (Test); Erzwungene-Farben- und Druckansicht
ohne Effekte. Die Wahl startet einen Auftrag `erscheinungsbild`: Er schreibt
`stil.css` ins Verzeichnis der Startseite (für die Hauptdomain, die
Verwaltungsdomains und `pad./fw-start/`) und setzt das Erscheinungsbild von
Nextcloud. Caddy liefert `stil.css` auf allen diesen Namen mit
`Cache-Control: no-cache` aus, damit ein Wechsel ohne Leeren des Browsercaches
sichtbar wird. Wählt der Betreiber erneut, während der Auftrag läuft, übernimmt der
laufende Auftrag die neue Wahl; es gilt immer die zuletzt gespeicherte. Installation,
Reparatur und Updates übernehmen die gespeicherte Wahl; eine unbekannte oder leere
Einstellung gilt als Matrix. Wer nie gewählt hat, bekommt Matrix deshalb auch mit einem
Update; eine ausdrückliche Wahl bleibt. Der Etherpad-Editor selbst behält sein eigenes
Aussehen.

**Spendenbitte.** Die Übersicht des Adminbereichs zeigt oben gut sichtbar:
„Auch Server-Hausmeister brauchen Kaffee. Wenn dir dein Wölkchen gefällt, halte es
mit einer kleinen Spende auf ko-fi.com/posteulen frei und in Bewegung. Davon wird
FamilienWölkchen weiterentwickelt und bleibt für alle kostenlos.“ Dieselbe Bitte
steht im README und im Etherpad-Starttext (11.1), als Link „Spenden“ in Kfz-Kosten
und Zählerstände; Mail- und VPN-Verwaltung bleiben ohne.

**Maskierte Mailadressen.** Öffentliche Seiten (Startseite und Impressum, die
Lernspiele unter lernen. mit Übersicht, Datenschutzseite und Hilfe der Spiele) zeigen
Kontaktadressen so, dass Menschen sie lesen, Adresssammler sie aber nicht als
Adresse finden: Im Quelltext stehen Name und Domain in getrennten Elementen in
umgekehrter Reihenfolge ohne `@`; die Stilvorlage setzt sie mit `@` in der richtigen
Reihenfolge zusammen (das sichtbare Ergebnis ist für Bildschirmleser ausgeblendet).
Daneben steht klein die ausgeschriebene Form „(name [at] domain [punkt] de)“, die auch
Bildschirmleser vorlesen. Kein `mailto:`-Link. Die Regeln dafür enthält jedes
Erscheinungsbild und jede Lernspielseite (`internal/adressmaske`). Seiten hinter einer
Anmeldung und die ausgedruckten Abrisszettel der Einladungscodes bleiben unmaskiert.

**Impressum.** In der Fußleiste der Startseite und der Seite „Sonstiges“ steht der
Knopf „Impressum“ zur Seite `/impressum/` in derselben Gestalt. Ihren Text
pflegt der Betreiber im Adminbereich (Feld „Impressum“, reiner Text bis 4000
Zeichen, Leerzeilen trennen Absätze; die Seite gibt ihn als Text aus, nie als HTML).
Mailadressen darin erscheinen maskiert wie unten unter „Maskierte Mailadressen“.
Der Broker schreibt die statische Seite nach jeder Änderung neu; Installation,
Reparatur und Updates übernehmen den gespeicherten Text. Ist das Feld leer, zeigt
die Seite diesen Standardtext:

> Dies ist ein privates, nicht-kommerzielles Projekt für den Eigenbedarf. Diese
> Instanz wird ausschließlich für den eigenen und familiären Gebrauch ihrer
> Betreiber betrieben. Für Inhalte, Verfügbarkeit, Datenverlust und die Richtigkeit
> der angebotenen Werkzeuge wird keinerlei Verantwortung übernommen.
>
> Unbeteiligte Dritte bitten wir, einfach weiterzugehen.
>
> Diese Instanz nutzt die freie Software FamilienWölkchen. Deren Entwickler
> betreiben diese Instanz nicht und sind für sie nicht verantwortlich.

Betreiber sollen diesen Text an ihre Instanz anpassen, mindestens um ihren Namen
und um die Angaben, die für sie gelten. Solange das Feld leer ist, zeigt die
Übersicht des Adminbereichs einen Hinweis darauf; README und Adminbereich bitten
ausdrücklich darum. Der Standardtext ist kein geprüfter Rechtstext und keine Zusage
einer rechtlichen Befreiung; FamilienWölkchen vergibt kein
Rechtskonformitätsabzeichen. Ob und welche Betreiberpflichten tatsächlich bestehen,
ist vor öffentlichem Betrieb gesondert zu klären; insbesondere ein öffentlich
nutzbares Pad kann eine andere Einordnung erfordern als ein ausschließlich
familiär genutzter Dienst. Außer der Seite `/datenschutz/` der Lernspiele
(Abschnitt 10.5) fügt FamilienWölkchen keinen Datenschutzhinweis automatisch ein.

### 10.2 Nextcloud-Funktionsumfang

Nextcloud unter cloud.domain.tld mit eigener Datenbank, PHP-FPM und dem für die
gewählte Version unterstützten lokalen Cache/Locking. SQLite wird nicht als
ungeprüfter Standard für die produktiven drei Benutzer eingesetzt. Notes-App
installieren, sofern sie mit der gewählten Nextcloud-Version kompatibel und
gepflegt ist. Sonst verständlich anzeigen und nicht durch eine beliebige fremde
Notiz-App ersetzen. Keine automatische Installation unnötiger Zusatzapps.

Initialkonto hausmeister mit sicherem zufälligem einmalig ausgegebenem Passwort;
normale Nutzung erst nach der TOTP-Einrichtung (Abschnitt 10.4). Es gibt kein
Nextcloud-Administratorkonto: Die Installation läuft ohne Administrator
(`--disable-admin-user`), und hausmeister ist Gruppenadmin der Gruppe „familie“.
Damit legt er Familienkonten an, setzt ihre Passwörter zurück und vergibt
Kontingente, kann aber keine Admin- oder App-Einstellungen ändern; Nextcloud kennt
keine Sperre für App-Einstellungen, die ein Administrator nicht aufheben könnte,
und nur so bleiben die Regeln aus Abschnitt 10.4 über die Oberfläche
unabschwächbar. Setup-Warnungen und Regelstatus von Nextcloud zeigt stattdessen das
Adminpanel. Einen erzwungenen
Passwortwechsel gibt es in Nextcloud nicht: Nextcloud bietet dafür keinen nativen
Mechanismus, und eine eigene Integrationsapp ist bewusst nicht vorgesehen. Das
zufällige Initialpasswort darf weiter genutzt werden; Adminpanel und README
empfehlen den Wechsel in den persönlichen Einstellungen von Nextcloud. Für
Familienkonten, deren Startpasswort hausmeister vergibt, gilt dasselbe. Bis TOTP
eingerichtet ist, sperrt Nextclouds native Erzwingung der Zwei-Faktor-Anmeldung
WebDAV, App-Tokens und sonstige APIs (in S0 nachgewiesen). Keine Änderung an
Upstream-Core-Dateien.

Native Passwortpolitik (`password_policy`) mindestens 20 Zeichen für menschliche
Kontopasswörter. Für Passwörter öffentlicher Linkfreigaben gilt eine eigene
Mindestlänge von 12 Zeichen; Nextcloud setzt beide Werte nativ getrennt durch
(Kontexte `account` und `sharing`, in S0 nachgewiesen). Nextcloud zählt dabei Bytes,
nicht Zeichen; ein Umlaut zählt doppelt. Adminpanel und README sagen das. Tokens
und automatisch erzeugte App-Passwörter werden als eigene Geheimnisklasse nach
Upstream-Verfahren behandelt und entstehen nur über den Login-Flow nach vollständiger
Zwei-Faktor-Anmeldung.

Nextcloud versendet keine Mails: kein SMTP-Versand konfiguriert, die App für
Freigaben per E-Mail (sharebymail) deaktiviert, „Passwort vergessen“ abgeschaltet
und keine Benachrichtigungsmails. Passwörter von Familienkonten setzt hausmeister
in Nextcloud zurück; Links geben Nutzer selbst weiter.
Für alle Nextcloud-Konten gilt verpflichtendes TOTP nach Abschnitt 10.4. Es ist
vom Verwaltungs-TOTP für admin/mail/vpn (E04) getrennt; kein Anwendungsreset des
verpflichtenden Verwaltungs-TOTP über Nextcloud.

Papierkorbfunktion durch unterstütztes Abschalten von files_trashbin deaktivieren;
eine Einstellung namens disabled für die Aufbewahrung kann stattdessen das
unbegrenzte Aufbewahren bedeuten und ist ausdrücklich kein Ersatz. Versionshaltung
ist im platzsparenden Ausgangsprofil ebenfalls deaktiviert; sie ist unabhängig
vom Papierkorb. Falls später zugeschaltet, nur mit festem Budget und angepasster
Spezifikation. Vorschaudateien, Chunks und temporäre Uploadreste haben feste Grenzen
und Aufräumfristen. Keine großen Video-/Office-Vorschaugeneratoren im Standardprofil.

**Erscheinungsbild.** Nextcloud erscheint im gewählten Erscheinungsbild der übrigen
Seiten (Abschnitt 10.1), gesetzt allein mit dem mitgelieferten Theming über
`occ theming:config`, ohne zusätzliche App: Name „FamilienWölkchen“, Slogan „Die
eigene Wolke der Familie“, Adresse der Startseite als Link und je Erscheinungsbild:

| Erscheinungsbild | Akzent | Hintergrund | Bilder | Darstellung |
|---|---|---|---|---|
| Neon-Werkstatt | `#7a52ff` | `#0f0820` mit Neon-Hintergrundbild (Synthwave-Himmel mit Sonne und Gitter, ohne eigenes Wölkchen, weil Nextcloud das Logo darüber zeigt, SVG) für Anmeldeseite und Dashboard | Wölkchen als Logo und Kopfleistenlogo (SVG), Favicon (PNG) | Nutzer wählen hell, dunkel und eigenen Hintergrund selbst |
| Matrix | `#2bff6e` | `#000000` mit stehendem Zeichenregen (SVG); bewegt müsste der Browser das Bild in jedem Einzelbild neu zeichnen (gemessen 2,6 Prozessorkerne ohne Grafikbeschleunigung) | Wölkchen in Grün | dunkel erzwungen (`enforce_theme dark`) |
| Schlicht hell | `#0e6655` | einfarbig `#f7f5f0` (`background backgroundColor`) | Wölkchen in Petrol | hell erzwungen (`enforce_theme light`) |
| Schlicht dunkel | `#e3b766` | einfarbig `#1c1a17` | Wölkchen in Bernstein | dunkel erzwungen (`enforce_theme dark`) |

Favicons sind PNG mit 256 Pixeln, weil Nextcloud SVG-Favicons nur mit Imagick
annimmt, das nicht installiert ist. Die Bilder liegen eingebettet im Programm;
`tools/nextcloud-thema.py` und `tools/matrix-regen.py` erzeugen sie reproduzierbar, ein Test verbietet darin
Skripte und Bezüge nach außen. Der Installer und der Auftrag `erscheinungsbild`
setzen das Erscheinungsbild nach der Härtung, aber nur, wenn sich der Stand geändert
hat (Prüfsumme über Werte, Bilder und Darstellung in der App-Konfiguration
`theming`, Schlüssel `familienwoelkchen_stand`). Zurück zur Neon-Werkstatt entfernt
`enforce_theme` wieder. Schlägt das Setzen fehl, bricht der Schritt nicht ab: Das
Aussehen ist keine Schutzfunktion; ein Hinweis erscheint, und der nächste Aufruf
versucht es erneut.

Caddy begrenzt Anfragekörper vom Typ Formular (`application/x-www-form-urlencoded`,
`multipart/form-data` ohne Dateiupload) und JSON an Nextcloud auf 16 MB, weil
Nextcloud sie vollständig in den Speicher liest. Dateiuploads sind Binärdaten,
laufen gestreamt und unterliegen dieser Grenze nicht.

Nextclouds auth.storeCryptedPassword muss über den unterstützten Mechanismus
deaktiviert sein, und zwar direkt nach der Installation und vor der ersten
Anmeldung: Solange der Wert an ist, schreibt jede Passwortanmeldung das Passwort
verschlüsselt in alle bestehenden Tokens des Kontos, und spätere Umstellung entfernt
diese Kopien nicht (in S0 nachgewiesen). Es genügt nicht, lediglich die
Passworttabelle auf Hashes zu prüfen; der Selbsttest prüft zusätzlich, dass kein
Eintrag in `oc_authtoken` ein Passwort enthält.
Ohne Redis-kompatiblen Cache speichert Nextcloud Fehlversuche und
Ratenbegrenzungen mit Client-IP in der Datenbank. Deshalb läuft Valkey aus Debian
nur lokal über einen Unix-Socket, ohne Persistenz (`save ""`, `appendonly no`) und
mit fester Speichergrenze, und ist über php-redis als `memcache.distributed`
eingetragen; Nextcloud hält diese Daten dann nur im RAM (in S0 nachgewiesen: keine
Einträge in den Tabellen, Sperre mit HTTP 429 nach 10 Fehlversuchen). Vorher den
passenden Schutz im Frontend aktivieren; keine ungeschützte Zwischenphase. Anwendungen und
Caches dürfen keine Client-IP nachträglich aus Forwarded-Headern persistieren.
Nextcloud benennt Sitzungstokens und App-Passwörter nach User-Agent oder
Clientkennung; diese Gerätenamen sind die ausdrücklich erlaubte Ausnahme aus
Abschnitt 8.1. Nextcloud-Logeinträge mit remoteAddr und userAgent werden wie alle
Rohausgaben nach Abschnitt 8.2 gefiltert.

### 10.3 Speicherschutz

Die erwarteten 20 GB sind Nutzungsziel, keine Erlaubnis, den Host bis auf null zu
füllen. Nextcloud bekommt ein festes bei der Installation gewähltes Gesamtbudget
einschließlich Dateien, Chunks, Vorschaudaten und zugehöriger Datenbankreserven.
Die Größe wählt der Betreiber nach bestandener Vorprüfung und vor der ersten
Änderung am System selbst, in ganzen GB. Der Installer zeigt dazu den freien Platz
auf der Festplatte zu Beginn der Installation, den Platz, den alle übrigen Bereiche
des Plattenplans (Abschnitt 20.1) mindestens brauchen, und einen sinnvollen freien
Rest mit 5 GiB zusätzlichem Spielraum für größere Updates und weitere Postfächer
(auf der 40-GB-Referenz: etwa 39,6 GB frei, mindestens 15 GB Rest, sinnvoll 20,3 GB
Rest; Nextcloud 5 bis 24 GB, Empfehlung 19 GB). Wählbar ist jeder Wert von 5 GB bis
zum freien Platz abzüglich des Mindestrests; die Empfehlung ist der Vorgabewert. Ohne
Terminal gilt `--nextcloud-gb N` oder die Empfehlung. Die Wahl wird im
Installationszustand gespeichert; reicht der Platz dafür beim Anlegen des Volumes
nicht mehr, bricht der Schritt mit Hilfe ab. Besteht das Volume, fragt eine
Wiederholung nicht erneut. Nach einer Vergrößerung der Festplatte beim Anbieter
erweitert der Betreiber das Budget im Adminbereich auf der Seite „Nextcloud“ unter
„Speicher vergrößern“ um eine ganze Zahl von GB: Die Seite zeigt jetzige Größe,
freien Platz, Mindestrest, Höchstwert und Empfehlung (dieselbe Rechnung wie bei der
Installation, Untergrenze 1 GB) und verlangt das Häkchen „Verkleinern ist später
nicht möglich“ und eine frische Bestätigung. Der Broker prüft die Zahl gegen den
Höchstwert und legt den Auftrag `nextcloud-vergroessern` zusammen mit der gewählten
Größe in einer Transaktion an; ein zweiter Auftrag, solange einer wartet oder läuft,
wird abgelehnt. Der Jobausführer rechnet vor dem Vergrößern neu (seit der Wahl kann
Platz verbraucht sein) und erweitert Datei, Loop-Gerät und Dateisystem im laufenden
Betrieb; Nextcloud bleibt nutzbar. Die Seite zeigt den laufenden und den letzten
Auftrag. Der Root-Befehl `familienwoelkchen nextcloud volume-vergroessern` macht
dasselbe im Terminal.
Zusätzlich gemeinsame Familienquote und sinnvolle Einzelkontingente anbieten.

Ein überprüftes hartes Dateisystembudget oder vorab reserviertes begrenztes Volume
muss das Wachstum tatsächlich begrenzen. Projektquoten lassen sich auf dem laufenden
Root-Dateisystem nicht einschalten (S0). Verfahren ist deshalb ein vorab belegtes
Volume: eine mit `fallocate` vollständig belegte Datei, formatiert mit
`mkfs.ext4 -m 0 -E nodiscard`, eingehängt über eine systemd-Mount-Unit (nicht über
fstab) mit `nodiscard,nosuid,nodev,noexec`. So erreicht Debians wöchentlicher
fstrim-Lauf das Volume nicht; ein Trim würde die Belegung freigeben (in S0
nachgewiesen). Der Selbsttest vergleicht stündlich die belegten Blöcke mit der
Dateigröße, belegt Fehlendes mit `fallocate` nach und meldet einen Fehler, wenn das
nicht gelingt. Kein eigenes Werkzeug ruft `fstrim -a` auf. Vergrößern im Betrieb
geht mit `fallocate`, `losetup --set-capacity` und `resize2fs`, Verkleinern nicht.
Danach nullt der Kernel (ext4lazyinit) die Inode-Tabellen der neuen Blockgruppen im
Hintergrund, und das Loop-Gerät macht daraus Löcher in der Volumedatei. Der
Vergrößerungsauftrag wartet deshalb, bis `dumpe2fs` für alle Gruppen
`ITABLE_ZEROED` meldet (höchstens 15 Minuten), belegt mit `fallocate --keep-size`
nach und verlangt erst dann die vollständige Belegung; sonst käme eine Stunde später
eine falsche Warnung `NEXTCLOUD_VOLUME_NACHBELEGT`. Ein sparsames Image oder
Polling allein reserviert keinen Platz.
Keine automatische Neuformatierung des Root-Dateisystems.

Uploads, WebDAV-Schreibzugriffe, Sync, Chunks, Versions-/Vorschauberechnung und
Hintergrundjobs müssen den Schutz beachten. Vor Annahme eines Uploads dessen
gesamten Platzbedarf einschließlich temporärer Kopien konservativ reservieren.
Unbekannte Größen nur bis zum begrenzt reservierten Chunk-/Transaktionsbudget
akzeptieren. Parallelität darf die Reserve nicht mehrfach ausgeben.
Nextcloud darf durch eigene Schreibvorgänge den nutzbaren freien Hostplatz nicht
unter 4 GiB drücken. Andere Komponenten haben ihre eigenen festen Budgets und
den gemeinsamen Eskalationsplan. Ein reiner Benutzerquoteneintrag genügt nicht.

Lesezugriff bleibt bei Uploadsperre soweit sicher möglich erhalten. Dateien werden
bei abgelehnten Schreibvorgängen nicht als erfolgreich synchronisiert bestätigt.

### 10.4 Härtung von Konten, Freigaben und Föderation

Die Nextcloud-Daten werden durch strenge Zugangs- und Freigaberegeln geschützt.
Alle Regeln werden serverseitig über unterstützte Nextcloud-Einstellungen und
-Apps durchgesetzt, gelten für Weboberfläche, OCS-/WebDAV-APIs und Clients
gleichermaßen und sind im Adminpanel als Status sichtbar. Sie lassen sich über die
Nextcloud-Oberfläche nicht abschwächen, weil es kein Nextcloud-Administratorkonto
gibt (Abschnitt 10.2); der Selbsttest (Abschnitt 16.2) prüft sie täglich um 06:00 Uhr
und meldet eine Abweichung als Fehler. Keine Änderung an Upstream-Core-Dateien.

**Verpflichtendes TOTP für alle Konten.** Nextclouds native TOTP-App wird mit der
nativen Erzwingung der Zwei-Faktor-Anmeldung für alle Konten ohne Ausnahmegruppe
eingesetzt, einschließlich hausmeister; keine eigene TOTP-Implementierung
(Abschnitt 3.4). Erstanmeldung: TOTP-Einrichtung; erst danach normale Nutzung. Bis
dahin bleiben WebDAV, App-Tokens und sonstige APIs gesperrt (Abschnitt 10.2). Bei der Einrichtung werden
Wiederherstellungscodes über Nextclouds native Backup-Code-App angeboten und
erklärt. Sync- und Mobilclients melden sich über den nativen Login-Flow mit
App-Passwort an, der die Zwei-Faktor-Anmeldung durchläuft; eine Anmeldung mit
dem Kontopasswort allein an WebDAV oder APIs wird abgewiesen.

Verliert ein Familienmitglied Faktor und alle Wiederherstellungscodes, setzt der
Betreiber dessen Faktor ausschließlich mit dem Root-Befehl
`familienwoelkchen nextcloud faktor-zuruecksetzen KONTO` zurück; es gibt dafür keinen
Web-, API- oder Brokerweg. Der Befehl läuft wie der Notfallbefehl aus Abschnitt 7.3
nur interaktiv als Root und verlangt die Bestätigung durch Eingabe des Kontonamens.
Mechanismus: `occ twofactorauth:disable UID totp` und `occ twofactorauth:disable UID
backup_codes` (löscht die Wiederherstellungscodes), danach löscht
`occ user:auth-tokens:delete` alle Sitzungen und App-Passwörter des Kontos; das
Passwort bleibt. Die Erzwingung bleibt an, daher ist bei der nächsten Anmeldung die
Neueinrichtung Pflicht. Weil Nextcloud Tokens bis zu 10 Sekunden im lokalen Cache von
PHP-FPM hält, meldet der Befehl den Widerruf erst nach einem Neuladen von PHP-FPM oder
mindestens 21 Sekunden als abgeschlossen. Jede Ausführung erzeugt ein Ereignis und
eine Benachrichtigung (Abschnitt 16.4). Für hausmeister selbst setzt der
Root-Notfallbefehl aus Abschnitt 7.3 den Zugang zurück.

**Linkfreigaben nur mit Passwort und Ablaufdatum.** Jede öffentliche Linkfreigabe,
auch Upload-/Datei-Drop-Links, verlangt ein Passwort und ein Ablaufdatum. Freigaben
per E-Mail gibt es nicht (Abschnitt 10.2). Standard und Höchstwert des Ablaufs sind 14 Tage ab Erstellung
beziehungsweise ab der letzten Änderung des Ablaufdatums. Ein späteres Datum, das
Entfernen des Ablaufs oder des Passworts wird abgelehnt. Freigabepasswörter
unterliegen der Mindestlänge für Freigaben aus Abschnitt 10.2; die Oberfläche bietet
ein zufällig erzeugtes, gut lesbares Passwort an. Abgelaufene Links sind sofort unbenutzbar und werden vom
Hintergrundjob entfernt. Freigaben zwischen Konten derselben Instanz bleiben
ohne diese Beschränkung möglich. Nach einem Restore werden Linkfreigaben, die
diese Regeln verletzen oder abgelaufen sind, vor öffentlicher Freigabe entfernt.

**Föderation abgeschaltet.** Föderiertes Teilen ist eingehend und ausgehend
deaktiviert, ebenso vertrauenswürdige Server und jede Abfrage oder Veröffentlichung
über Lookup-Server (Abschnitt 8.3). Die Apps `federatedfilesharing`,
`cloud_federation_api` und `lookup_server_connector` sind in Nextcloud 35 dauerhaft
aktiv; abgeschaltet wird über die `files_sharing`-Werte
`outgoing_server2server_share_enabled`, `incoming_server2server_share_enabled`,
`outgoing_server2server_group_share_enabled`,
`incoming_server2server_group_share_enabled`, `lookupServerEnabled` und
`lookupServerUploadEnabled` (alle `no`) sowie die deaktivierte App `federation`.
Zusätzlich antwortet Caddy auf die Föderationsschnittstellen mit 404
(`/ocm-provider`, `/ocs-provider`, `/.well-known/ocm`, `/ocm`, `/index.php/ocm` und
`/index.php/.well-known/ocm` samt Unterpfaden), damit sie auch Erkennung und
öffentlichen Schlüssel nicht preisgeben. In S0
nachgewiesen: ausgehend 403, eingehende OCM-Freigaben 503, nichts gespeichert.

**Keine zusätzliche ruhende Verschlüsselung.** Das Profil enthält keine
serverseitige Nextcloud-Verschlüsselung, keine Ende-zu-Ende-Verschlüsselungs-App
und keine Datenträgerverschlüsselung des Nextcloud-Speichers. Bei serverseitiger
Verschlüsselung und bei automatisch entsperrter Datenträgerverschlüsselung lägen
die Schlüssel auf demselben Server; gegen Root, Hypervisor und Anbieter-Snapshots
(Abschnitt 3.2) schützen sie dann nicht, kosten aber Platz, CPU und
Wiederherstellbarkeit und unterlaufen das Speicherbudget aus Abschnitt 10.3.
Manuell entsperrte Datenträgerverschlüsselung widerspricht dem eigenständigen Start
(Abschnitt 9.5) und dem Wartungsneustart (Abschnitt 18.4). Ende-zu-Ende-
Verschlüsselung ist bewusst nicht Teil des Profils, weil sie Browsernutzung und
Teilen einschränkt und bei Verlust der Passphrase Daten unwiederbringlich kostet.
Transportverschlüsselung (Abschnitt 6) und verschlüsselte Backups (Abschnitt 17)
bleiben unberührt. Dokumentation und README erklären diese Grenze in einfacher Sprache.

### 10.5 Lernspiele

Die Lernspiele 1x1-Trainer und Erdkundig laufen unter `https://lernen.domain.tld/`
(Übersicht `/`, Spiele `/einmaleins.html` und `/erdkundig.html`, Seite
`/datenschutz/`, je Spiel ein Web-App-Manifest, ein gemeinsamer Service Worker und
Symbole unter `/symbole/`). Sie sind eine wählbare Komponente (Abschnitt 3.3.1) mit
eigenem Dienst `familienwoelkchen-lernen` (Konto `fw-lernen`, eigene SQLite-Datenbank,
kein Netzwerk, Socketaktivierung, AppArmor-Profil; Abschnitt 5.2). Caddy reicht für
`lernen.` alles an den Dienst weiter, liefert selbst nur `/stil.css` aus, begrenzt
Anfragekörper auf 16 KiB und zeigt bei einem Ausfall des Dienstes eine kurze
503-Seite. Die Spiele sind keine Werkzeuge im Sinn von Abschnitt 10.1: Sie haben
einen Server, eine eigene Subdomain und eine strenge CSP. Die Startseite verlinkt sie
nicht eigens; „Sonstiges“ nennt sie bei aktiven Lernspielen zuerst.

**Erreichbar erst mit DNS.** `lernen.` braucht wie die anderen Namen einen A-Eintrag
(mit IPv6 auch AAAA, ohne IPv6 keinen). Bei der Erstinstallation mit gewählten
Lernspielen prüft die Vorprüfung den Namen, und der HTTPS-Schritt verlangt sein
Zertifikat. Bei einem Update, einer Wiederholung der Installation und bei der
Wiederwahl im Adminbereich hält ein fehlender Eintrag dagegen nichts auf: Der Dienst
läuft, aber Caddy bedient `lernen.` erst, wenn A und AAAA über den lokalen Resolver
auf den Server zeigen (Prüfergebnis `/etc/familienwoelkchen/lernen/pruefung.json`).
Bis dahin bleibt `LERNEN_DNS` als Hinweis offen, der Adminbereich zeigt die nötigen
Einträge, und der Jobausführer prüft einmal täglich (Auftrag `lernen-pruefen`, auch
über „Jetzt prüfen“); vorher entfernt er die zwischengespeicherte Antwort des lokalen
Resolvers, damit ein gerade gesetzter Eintrag sofort zählt. Stimmt das DNS, schreibt der Auftrag Host und Weiterleitungen
für Caddy, prüft das Zertifikat, schreibt Startseite und „Sonstiges“ neu und stößt
die Prüfung der Domain-Abkürzungen an. Einmal aktiv, bleibt `lernen.` aktiv, bis der
Betreiber die Lernspiele abwählt; ein späterer DNS-Fehler schaltet nichts ab.

**Ohne Konto.** Beide Spiele lassen sich ohne Konto spielen wie bisher: Der Stand
liegt nur im Browser (IndexedDB), „Daten sichern oder laden“ speichert ihn als Datei
auf dem Gerät und liest ihn wieder ein, und der Service Worker hält die Seiten für den
Betrieb ohne Netz vor. Ohne Konto gibt es keine Bestenliste. Lokal geöffnet
(`file://`) bieten die Seiten nur das Spielen ohne Konto an. Spielstände der früheren
Adressen unter `/werkzeuge/` werden nicht übernommen.

**Konten.** Ein Konto gilt für beide Spiele; die Spielstände bleiben getrennt. Konten
funktionieren nur online; ohne Netz spielt man ohne Konto. Ein Konto entsteht nur
mit einem Einladungscode. Regeln:

- Benutzername frei wählbar aus a–z, Ziffern, ä, ö, ü, ß, Binde- und Unterstrich,
  3 bis 20 Zeichen, mindestens ein Buchstabe, nicht mit Binde- oder Unterstrich am
  Anfang oder Ende. Zum Vergleich gilt eine Grundform, in der Groß- und
  Kleinschreibung, O und 0, I, l und 1, S und 5, B und 8, ä und ae (ebenso ö, ü, ß)
  sowie Binde- und Unterstrich zusammenfallen; zwei Namen mit derselben Grundform
  sind derselbe Name. Eine feste Sperrliste beleidigender, diskriminierender und
  fäkalsprachlicher Wörter (Deutsch und Englisch, Ziffern als Buchstaben gelesen)
  sperrt eindeutige Wörter auch als Teil eines Namens, mehrdeutige nur als ganzen
  Namen. Die Seite gibt keinen Hinweis auf echte Namen außer der Bitte, nicht den
  eigenen zu nehmen.
- Passwort 6 bis 128 Zeichen ohne weitere Regeln, kein zweiter Faktor. Prüfwert
  Argon2id mit den Parametern aus Abschnitt 7.2; höchstens eine Passwortberechnung
  gleichzeitig im ganzen System (gemeinsame Sperre).
- Anmeldung über das Cookie `__Host-fw-lernen` (`Secure`, `HttpOnly`,
  `SameSite=Strict`); sie gilt zwölf Stunden ab der letzten Interaktion, höchstens
  zehn gleichzeitig je Konto. Sitzungen liegen nur im Arbeitsspeicher (als Prüfwert
  des Tokens); ein Neustart des Dienstes und ein neues Passwort beenden sie.
- Selbstlöschung unter „Konto“ mit Passwort: Das Konto ist sofort deaktiviert und
  aus den Bestenlisten verschwunden, sein Name bleibt reserviert. Eine Anmeldung
  innerhalb von 24 Stunden hebt die Löschung auf; danach löscht die stündliche Pflege
  das Konto endgültig.
- Konten ohne gespielten Tag in beiden Spielen seit zwölf Monaten (ohne gespielten
  Tag: seit der Erstellung) löscht die Pflege.

**Antworten und Bestenlisten.** Die Spiellogik läuft im Browser. Mit Konto meldet
die Seite jede Antwort einzeln; der Server prüft sie gegen feste Aufgaben- und
Fragenkennungen und Plausibilitätsgrenzen (höchstens 2 000 angenommene Antworten je
Konto, Spiel und Kalendertag) und berechnet Stände, Abzeichen, Sterne und Kronen
selbst. Ein Kalendertag (Europe/Berlin) mit mindestens zehn Antworten in einem Spiel
ist dort ein Übungstag. Die Bestenliste eines Spiels sehen nur Angemeldete; sie zeigt
alle nicht deaktivierten Konten mit mindestens einem Übungstag in diesem Spiel mit
gelösten Aufgaben, Übungstagen, Tagen in Folge und beim 1x1-Trainer Abzeichen und
Sterne, bei Erdkundig Krone und Abzeichen. Der Server liefert die Konten
alphabetisch; die Seite ordnet sie je Wertung mit Plätzen wie bisher, ohne
Begrenzung auf die ersten Plätze, und hebt das eigene Konto hervor.

**Schutz.** Der Dienst nimmt nur Anfragen für `lernen.HAUPTDOMAIN` an. Jede Seite hat
eine CSP ohne fremde Quellen, mit SHA-256-Prüfsummen ihrer eingebetteten Skripte und
Stile, `object-src 'none'`, `frame-ancestors 'none'`, `form-action 'none'` und
Trusted Types (`require-trusted-types-for 'script'`, einzige Richtlinie
`fw-lernen`); Übersicht und Datenschutz kommen ohne Skript aus. Änderungen gehen nur
per POST mit JSON, passendem `Origin` und dem Cookie; Körper höchstens 4 KiB, streng
geprüft (keine unbekannten, fehlenden oder doppelten Felder). Grenzen gelten
großzügig je Quelladresse, weil sich eine Schulklasse oft eine Adresse teilt
(Anmeldeversuche 1 je Sekunde mit Vorrat 60, Anfragen 60 je Sekunde mit Vorrat 300),
streng je Konto (Fehlversuche 1 je 30 Sekunden mit Vorrat 10, Antworten 2 je Sekunde
mit Vorrat 30) und dienstweit für Anmeldungen (2 je Sekunde mit Vorrat 40). Der
Bestand ist begrenzt (2 000 Konten, 5 000 offene Codes). Alle Datenbankanfragen sind
parametrisiert; Datenbank und Codeschlüssel liegen getrennt und sind für keinen
anderen Dienst lesbar.

**Einladungscodes.** Der Betreiber erzeugt Codes im Adminbereich in Stapeln: Anzahl
1 bis 500, Bezeichnung bis 40 Zeichen (nur für ihn, etwa „Klasse 3b“). Ein Code
besteht aus zwölf Zeichen ohne verwechselbare Zeichen, angezeigt in Dreiergruppen,
gilt acht Wochen und genau einmal. Der Server speichert je Code nur einen HMAC-
Prüfwert; der Schlüssel liegt in `/etc/familienwoelkchen/geheim/lernen-codes.key`,
nicht in der Datenbank. Sicherungen enthalten beides, damit ausgeteilte Codes nach einer
Neuinstallation gelten (Abschnitt 17.1). Ein eingelöster Code wird gelöscht;
welches Konto mit welchem Code entstand, ist nirgends vermerkt, und es gibt keine
Statistik je Stapel. Die Codes erscheinen genau einmal, als Textdatei zum Ausdrucken
und Zerschneiden: je Code ein Zettel mit Adresse, Code, Ablaufdatum, kurzer
Anleitung und den Kontaktadressen. Ein Stapel lässt sich als Ganzes widerrufen;
angelegte Konten bleiben. Abgelaufene und widerrufene Stapel entfernt die stündliche
Pflege.

**Adminbereich.** Der Reiter „Lernspiele“ zeigt Wahl, Dienstzustand, Erreichbarkeit
mit Zertifikat, die nötigen DNS-Einträge mit den Adressen des Servers, den Befund der
letzten Prüfung und „Jetzt prüfen“; dazu die Statistik, die Einladungscodes, die
Kontenliste und die Abwahl. Die Statistik zeigt nur Summen: Konten (davon selbst
gelöscht) und je Spiel und für beide zusammen aktive Konten, gelöste Aufgaben und
Aufgaben je Konto und Spieltag für die letzten 7 Tage, 4 Wochen und 12 Monate;
jeder Wert unter 5 erscheint als „unter 5“. Die Kontenliste zeigt Benutzername,
Erstellungsmonat und Zustand; der Betreiber kann ein Konto sofort und endgültig
löschen (Name wird frei) oder ein neues Passwort setzen. Neue Codes, Löschen, neues
Passwort und die Abwahl verlangen eine frische Bestätigung (Abschnitt 7.4).
Der Adminbereich erreicht den Dienst über dessen Verwaltungssocket (nur `fw-admin`),
Wahl und Prüfung laufen über den Broker und den Jobausführer.

**Kontakt und Datenschutz.** Die Hilfe beider Spiele, die Übersicht, die Seite zum
Anlegen eines Kontos und jeder Zettel nennen `1x1@HAUPTDOMAIN` und
`erdkundig@HAUPTDOMAIN` für Einladungscodes und Fragen (Aliase nach Abschnitt 15.1);
auf den Seiten maskiert wie in Abschnitt 10.1 unter „Maskierte Mailadressen“.
Die Seite `/datenschutz/` erklärt in einfacher Sprache, was mit und ohne Konto
gespeichert wird, wer was sieht, wie gelöscht wird und welche Rechte bestehen;
verantwortlich ist der Betreiber mit den Angaben seines Impressums (Abschnitt 10.1),
auf das die Fußleiste verweist.

### 10.6 Tor-Freigaben

Die Tor-Freigaben geben einzelne Dateien an Menschen weiter, die kein Konto auf dem
Server haben: Der Browser des Betreibers verschlüsselt die Datei, der Server hält
nur das Chiffrat, und jede Freigabe bekommt eine eigene Onion-Adresse, die nur der
Tor Browser öffnet. Sie sind eine wählbare Komponente (Abschnitt 3.3.1, ID
`torfreigaben`) aus vier getrennten Teilen, jeder mit eigenem Konto, eigener
systemd-Sandbox und eigenem AppArmor-Profil (Abschnitt 5.2):

| Teil | Konto, Unit | Netz | Aufgabe |
|---|---|---|---|
| Verwaltung | `fw-tordateien`, `familienwoelkchen-verwaltung@tordateien` | keins (Socket von Caddy) | Zugang unter `tor.`, Freigaben anlegen, ansehen und beenden |
| Ablage | `fw-torablage`, `familienwoelkchen-torablage` | keins: Onion-Socket von systemd (Gruppe `fw-toronion`), eigener API-Socket (Gruppe `fw-torablage`, darin nur die Verwaltung), Broker | Datenbank, Chiffrate, Zähler, Ablauf, Onion-Seite |
| Tor-Instanz | `fw-toronion`, `familienwoelkchen-toronion` | nur TCP nach außen (Firewall wie beim Tor-Modus) | nur Onion-Dienste: kein SOCKS-, kein Steuerport, eigene Datenverzeichnisse |
| Broker | root ohne Capabilities | – | einzig `onion.anlegen`, `onion.entfernen`, `onion.liste` (nur root und `fw-torablage`) |

Die Verwaltung erreicht die Ablage nur über deren API (Anlegen, Teil hochladen,
Fertigstellen, Beenden, Liste); die Ablage prüft den Aufrufer per `SO_PEERCRED`.
Die Ablage erreicht Tor nie direkt: Sie bittet den Broker um einen Onion-Dienst.
Der Broker legt dafür einen 32-Byte-Seed unter
`/etc/familienwoelkchen/toronion/schluessel` ab (Verzeichnis root:fw-toronion 2750),
schreibt die `torrc` und startet, lädt oder stoppt die Tor-Instanz; Tor läuft nur,
solange es aktive Freigaben gibt. Vor jedem Start und Neuladen und nach dem Stopp
gleicht `familienwoelkchen toronion-abgleich` (als `fw-toronion`) die
Dienstverzeichnisse ab: Aus jedem Seed entsteht der Schlüssel im Format von Tor
(`hs_ed25519_secret_key`, `hs_ed25519_public_key`, `hostname`), Verzeichnisse ohne
Seed werden gelöscht. Jeder Onion-Dienst hat Port 80 auf den Onion-Socket der Ablage,
PoW-Abwehr (`HiddenServicePoWDefensesEnabled`), Schutz am Einführungspunkt und
höchstens 8 Ströme je Circuit.

**Freigabe anlegen.** In der Verwaltung wählt der Betreiber eine Datei. Eine feste
Höchstgröße gibt es nicht: Sie darf so groß sein, wie neben offenen Uploads und einer
Reserve von 8 MiB im Speicherbereich Platz ist (Befund F-03). Von einem laufenden Upload
zählt nur, was noch fehlt. Die Seite nennt die aktuelle Grenze, der Browser lehnt größere
Dateien vor dem Verschlüsseln ab und nennt den Weg „Speicher vergrößern“. Dazu kommen die Laufzeit (1 bis 31 Tage, Pflicht), die Downloadgrenze (1, 10 oder
unbegrenzt bis zum Ablauf) und optional eine Notiz für sich (höchstens 80 Zeichen,
nur in der Verwaltung sichtbar). Als Passwort schlägt der Browser fünf Wörter aus der
deutschen Wortliste vor (Zufall mit Rückweisung, keine Verzerrung); ein eigenes
Passwort braucht mindestens 12 Zeichen. Der Browser packt die Datei in ein
tar-Archiv mit PAX-Kopf (Name, Größe und Inhaltstyp stehen damit nur im Chiffrat; die
Größe dort gilt auch ab 8 GiB, die das tar-Feld nicht fasst) und
verschlüsselt es mit age (typage, scrypt-Passphrase, eine einzige Stanza). Das
Chiffrat geht in Teilen zu 8 MiB an den Server; ein abgebrochener Teil wird etwa
zehn Minuten lang wiederholt, der Server schneidet auf den angegebenen Versatz ab. Endet
die Sitzung während eines langen Uploads, geht er nach einer Anmeldung in einem neuen Tab
mit „Upload fortsetzen“ an derselben Stelle weiter. Für einen
Teil gelten 10 Minuten von Browser bis Ablage (bis etwa 0,11 Mbit/s, Befund F-04);
nur diese Route verlängert dafür Lese- und Schreibfrist der Verwaltung, alle übrigen
Fristen bleiben kurz. Beim
Fertigstellen prüft die Ablage Größe und age-Kopf, legt die Onion-Adresse an und
setzt den Ablauf. Die Verwaltung zeigt Link und Passwort genau einmal. Der Server
kennt das Passwort nie. Uploads, die eine Stunde lang keinen Teil mehr bekommen
haben, werden gelöscht. Höchstens 20 Freigaben sind gleichzeitig aktiv; ohne Platz (mit 8 MiB
Reserve) lehnt die Ablage das Anlegen ab.

**Onion-Seite.** Unter `http://ADRESSE.onion/` liefert die Ablage eine neutrale
deutsche Seite ohne Hauptdomain, Impressum, Server- oder Datumskopf und mit strenger
CSP. Die Seite fragt das Passwort und prüft es vor dem Download an Kopf und Nonce des
Chiffrats (`/kopf`, zählt nicht). Stimmt es, lädt sie `/datei.age`, entschlüsselt im
Browser und bietet die Datei mit ihrem Namen zum Speichern an. Ohne JavaScript oder
für große Dateien gibt es `/datei.age` direkt mit einer Anleitung für das Programm age;
ab 1 GB empfiehlt die Seite diesen Weg ausdrücklich. Ein Download zählt erst, wenn die Datei vollständig ausgeliefert ist;
gleichzeitige Downloads reservieren ihren Platz unter der Grenze. Erreicht eine
Freigabe ihre Grenze, nimmt sie sofort keinen Download mehr an, und ihre Seite
antwortet wie bei einer beendeten Freigabe; sie endet zwei Minuten nach dem letzten
Download (Nachlauf), damit Tor die letzten Daten aus seinen Puffern noch ausliefert.

**Ende.** Bei Ablauf, vorzeitigem Beenden in der Verwaltung und nach dem Nachlauf
des letzten erlaubten Downloads löscht die Ablage sofort Chiffrat und Onion-Dienst. Der Eintrag
mit Zählern und Grund bleibt 30 Tage in der Liste der Verwaltung sichtbar, danach wird
er gelöscht. Die Ablage prüft alle 30 Sekunden auf Ablauf und gleicht alle fünf
Minuten Datenbank, Dateien und Onion-Dienste ab.

**Speicher.** Die Chiffrate liegen in einem eigenen, vorab belegten Volume
(`/var/lib/familienwoelkchen-torablage-volume/daten.img`, eingehängt unter
`/srv/torablage`, anfangs 500 MB wie in Abschnitt 3.3.1, bei älteren Installationen auch
größer; wie in Abschnitt 10.3 ohne Discard). Der
Adminbereich vergrößert es in Schritten von 0,5 GB (Auftrag `tordateien-vergroessern`, frische
Bestätigung, Häkchen „lässt sich später nicht verkleinern“), solange danach die
freizuhaltenden Posten des Plattenplans frei bleiben.

**Zugang unter tor.** Die Verwaltung ist ein vierter Verwaltungszugang
(Abschnitte 7.1 bis 7.5): Benutzer hausmeister, eigenes Passwort, Pflicht-TOTP,
eigene Datenbank und eigener TOTP-Schutzschlüssel; nur sie sieht die Freigaben,
der Adminbereich nie. Bei der Erstinstallation mit gewählten Tor-Freigaben entsteht
ihr Initialpasswort mit den anderen. Nach einem Update oder einer späteren Wahl
bleibt der Zugang ohne Passwort gesperrt, bis `sudo familienwoelkchen account-reset
tor` das erste setzt (Abschnitt 7.3). `tor.` braucht A und, mit IPv6, AAAA; wie bei
den Lernspielen (Abschnitt 10.5) bedient Caddy den Namen erst nach dem DNS-Nachweis
(Auftrag `tordateien-pruefen`, täglich und über „Jetzt prüfen“, Ereignis
`TORDATEIEN_DNS`); die Onion-Adressen hängen nicht daran. Caddy lässt nur für
`/freigaben/ID/teil` Anfragekörper bis 9 MB zu, sonst 64 KB.

**Nicht in Sicherungen.** Freigaben, Chiffrate, Onion-Schlüssel und der Zugang unter
tor. sind weder in kleinen Sicherungen noch im Vollbackup noch in Wartungscheckpoints
enthalten; das Manifest nennt den Ausschluss (Abschnitt 17.1). Nach einer
Wiederherstellung beginnen die Tor-Freigaben leer. Das ist eine bewusste Ausnahme vom
Prinzip aus Abschnitt 0: Der Onion-Schlüssel und das Chiffrat sollen mit dem Ablauf
wirklich verschwinden und nicht in alten Archiven weiterleben. Neben dem Vollbackup steht
deshalb, dass verschickte Links nach einer Neuinstallation nicht mehr gelten.

**Ehrliche Grenzen.** Die Verwaltung und die Onion-Seite sagen offen:

- Eine Onion-Adresse verbirgt den Standort des Servers nicht vor jemandem, der den
  Server ohnehin kennt; wer Ausfälle und Erreichbarkeit beobachtet, kann eine
  Onion-Adresse mit diesem Server in Verbindung bringen (Verfügbarkeitskorrelation).
- Auf SSDs und in Snapshots des Anbieters kann gelöschter Inhalt physisch erhalten
  bleiben; der Server löscht die Dateien, kann aber das Überschreiben nicht
  garantieren. Weil nur Chiffrate gespeichert sind, schützt das Passwort den Inhalt
  auch dann.
- Wer Link und Passwort hat, kann die Datei laden; beides gehört auf getrennten Wegen
  übermittelt.
- Die Entschlüsselung im Browser hält die ganze Datei im Arbeitsspeicher; für sehr
  große Dateien ist das Programm age der bessere Weg.

**Rechtlich.** Der Betreiber verantwortet, was er teilt. Die Onion-Seite nennt
bewusst keine Domain und kein Impressum; die Tor-Freigaben sind für private
Weitergabe im eigenen Umfeld gedacht.

### 10.7 XMPP

XMPP ist ein eigener Chatserver mit Adressen der Form `name@xmpp.HAUPTDOMAIN` für
Einzelchats, Gruppenchats, Bilder und Dateien. Er ist eine wählbare Komponente
(Abschnitt 3.3.1, ID `xmpp`) aus drei getrennten Teilen:

| Teil | Konto, Unit | Netz | Aufgabe |
|---|---|---|---|
| Prosody 13 | `prosody`, `familienwoelkchen-xmpp` | 5222 (STARTTLS) und 5223 (direktes TLS) für Apps, 5269 für andere Server (nur mit Föderation), HTTP nur auf 127.0.0.1:5280 | Konten, Kontaktlisten, Nachrichten, Gruppenchats, Uploads |
| Öffentliche Seite | `fw-xmpppin`, `familienwoelkchen-xmpppin` | keins (Socket von systemd, nur Caddy), Broker | Anleitung, Apps, Konto mit PIN |
| Broker | root ohne Capabilities, Zusatzgruppe `prosody` | – | Konten über Prosodys Admin-Socket, Register, PIN |

Prosody kommt aus der signierten Paketquelle des Projekts (Komponentenrahmen,
Quelle `prosody`, nur der RSA-3072-Schlüssel
`AD3B912769C5F962DCBA7956F7A37EB33D0B25D7`, Pinning nur für das Paket `prosody`,
Abschnitt 18.1), die Lua-Bibliotheken aus Debian. Der Installer richtet Pakete,
Konto und Units immer ein; die Unit des Pakets bleibt maskiert. FamilienWölkchen
startet Prosody mit eigener Unit (`/usr/bin/lua5.4 /usr/bin/prosody --config … -F`,
systemd-Sandbox, AppArmor-Profil `familienwoelkchen-xmpp` ohne Programmstart,
Speichergrenze 160 MiB) und eigener Konfiguration unter
`/etc/familienwoelkchen/xmpp/prosody` (root:prosody 2750). Nach einem Paketupdate
von Prosody oder Lua startet der Wartungslauf die Unit neu. Daten liegen in einem
eigenen, vorab belegten Volume (`/var/lib/familienwoelkchen-xmpp-volume/daten.img`,
eingehängt unter `/srv/xmpp`, anfangs 500 MB wie in Abschnitt 3.3.1, bei älteren
Installationen auch größer, vergrößerbar wie in Abschnitt 10.6 mit
dem Auftrag `xmpp-vergroessern`) in einer SQLite-Datenbank (mod_storage_sql). Prosodys
Datenbank öffnet außer Prosody nur ein kurzer Hilfsprozess als Konto `prosody`
(`familienwoelkchen xmpp-daten`, über systemd-run mit Sandbox), der nur Zahlen liest,
alte Offline-Nachrichten und Zähler löscht, Uploads eines Kontos löscht und die
Kontaktlisten eines Blocks schreibt; Inhalte liest er nie.

**Namen und DNS.** `xmpp.` ist die Domain der Konten und der öffentlichen Seite,
`gruppen.xmpp.` die der Gruppenchats; beide brauchen A und, mit IPv6, AAAA. SRV-Einträge
sind nicht nötig. Uploads laufen über `https://xmpp.HAUPTDOMAIN/file_share/…`. Wie bei
den Lernspielen bedient Caddy die Namen erst nach dem DNS-Nachweis beider Namen (Auftrag
`xmpp-pruefen`, täglich ab 04:30 Uhr und über „Jetzt prüfen“, Ereignis `XMPP_DNS`).
Prosody bekommt die Zertifikate von Caddy: Der Abgleich
`familienwoelkchen-xmpp-zertifikat` (stündlich, root) kopiert sie nach
`/etc/familienwoelkchen/xmpp/prosody/tls` (root:prosody 0640) und lädt Prosody neu,
wenn sie sich geändert haben. Hat Caddy für einen oder beide Namen noch gar kein
Zertifikat abgelegt (etwa während der ersten Ausstellung) und schlägt sonst nichts
fehl, endet der Abgleich mit einem Hinweis ohne Fehler; ob die Namen gültige Zertifikate haben, zeigt der
Selbsttest. Andere Fehler (abgelaufenes oder unpassendes Zertifikat, Schreib- oder
Neuladefehler) wiederholt er bis zu viermal im Abstand von 20 Sekunden, weil Caddy
oder Prosody während eines Updates kurz nicht bereitstehen können; erst danach endet
er mit Fehler. Prosody verlangt TLS ab Version 1.2 für Apps und Server.

**Firewall.** Die Ports 5222 und 5223 und mit Föderation 5269 stehen in einem eigenen
Set `komponenten_tcp`, das eine eingebundene Datei
(`/etc/familienwoelkchen/nft-komponenten.nft`) füllt. Wahl, Abwahl und der
Föderationsschalter ändern nur diese Datei und laden sie mit `nft -f`, nie die übrigen
Regeln; die Datei darf nur diese festen Ports der signierten Freigabe enthalten. Das
Set gilt öffentlich und für Geräte im eigenen VPN: Apps auf VPN-Geräten verbinden
sich mit der öffentlichen Adresse des Servers, ihr Verkehr kommt aber über die
WireGuard-Schnittstelle an und durchläuft deshalb die VPN-Eingangsregeln. Diese
Änderungen gelten deshalb nicht als Netzänderung und brauchen keine Bestätigung aus
einer neuen SSH-Sitzung (Abschnitt 6); ebenso das Update, das diese festen Regeln
zum ersten Mal mitbringt (Abschnitt 18.4). Den HTTP-Port 5280 auf 127.0.0.1 erreicht nur
Caddy (Ausgangsregel nach UID).

**Grenzen und Fristen.**

| Gegenstand | Regel |
|---|---|
| Konten | höchstens 500 je Server; Anmeldung nur mit Passwort über TLS (SCRAM, Prüfwerte in Prosody) |
| Selbstregistrierung über XMPP | aus; Konten entstehen nur im Adminbereich, als Block oder über die PIN-Seite |
| Inaktive Konten | nach 6 Monaten ohne An- oder Abmeldung gelöscht (nie benutzte: 6 Monate nach der Anlage), Vorwarnung 14 Tage vorher, nie solange verbunden, abschaltbar je Konto; der Name bleibt 12 Monate gesperrt |
| OMEMO-Geräte | nach 28 Tagen ohne Aktivität samt Schlüsselbündel aus der Geräteliste des Kontos entfernt |
| Nachrichten | kein Verlauf auf dem Server (kein MAM); Nachrichten an abgemeldete Konten höchstens 30 Tage, danach löscht der tägliche Auftrag sie |
| Gruppenchats | unter `gruppen.xmpp.`; nur Konten dieses Servers legen sie an; nur für Mitglieder, nicht öffentlich gelistet; Verlauf nur im Arbeitsspeicher (20 Nachrichten, höchstens 50) |
| Reaktionen (Emojis auf Nachrichten, XEP-0444) | in Einzel- und Gruppenchats; der Server speichert sie nicht eigens |
| Uploads | 20 MB je Datei, 100 MB je Konto und Tag, nach 7 Tagen gelöscht; zusammen höchstens das Volume abzüglich einer Reserve (ein Viertel, höchstens 256 MB) |
| Push für iPhones | an (mod_cloud_notify) ohne Inhalt und ohne Absender; braucht die Föderation, weil der Pushdienst der App ein fremder XMPP-Server ist |
| Anrufe | kein eigener Vermittlungsserver (STUN/TURN); Anrufe zwischen Apps klappen nicht in jedem Netz; ehrlich dokumentiert |

**Föderation.** Standard an: Konten können mit Menschen auf anderen XMPP-Servern
schreiben; andere Server müssen sich mit gültigem Zertifikat ausweisen
(`s2s_secure_auth`). Der Adminbereich schaltet sie mit frischer Bestätigung aus und
an (Auftrag `xmpp-einstellungen`: Konfiguration, Port 5269, Neustart von Prosody) und
nennt den Preis beider Wege: Spam von fremden Servern ist möglich (Absender lassen
sich in jeder App blockieren); ohne Föderation gibt es keinen Push für iPhones.

**Konten im Adminbereich.** Der Reiter „XMPP“ zeigt alle Konten mit Herkunft
(Adminbereich, PIN-Seite, Block mit Namen), Anlage, letzter An- oder Abmeldung,
Belegung durch Uploads und dem Tag, ab dem die automatische Löschung greift
(hervorgehoben innerhalb der Vorwarnzeit, „nie (behalten)“ mit dem Schalter); dazu
die Zahl gesperrter Namen. Der Betreiber legt Konten mit gewähltem Namen an (Passwort
aus fünf Wörtern, einmal angezeigt), setzt neue Passwörter und löscht jedes Konto,
auch eines aus einem Block; neue Passwörter und Löschen verlangen Häkchen und frische
Bestätigung. Löschen entfernt Konto, Kontaktliste, wartende Nachrichten (Prosody)
und alle Uploads des Kontos. Namen: 3 bis 20 Zeichen aus a–z, 0–9, Punkt, Bindestrich
und Unterstrich, mindestens ein Buchstabe, Sonderzeichen nicht am Rand und nicht
doppelt; reservierte Namen (admin, root, postmaster, hausmeister und weitere) und
anstößige Namen der Lernspiele sind gesperrt; zwei Namen, die sich nur durch Punkte,
Ziffern-Buchstaben-Ähnlichkeiten oder Groß-/Kleinschreibung unterscheiden, gelten als
gleich. Der Name eines gelöschten Kontos ist 12 Monate gesperrt, gleich ob der
Betreiber, ein Blockablauf oder die automatische Löschung es entfernt hat, damit
niemand unter der alten Adresse Nachrichten an die frühere Person bekommt; die
Fehlermeldung nennt das Ende der Sperre, Blöcke würfeln keine gesperrten Namen.
Konten in Prosody ohne Eintrag im Register zeigt der Reiter als Warnung.

**Blöcke.** Wie die Testadressen-Blöcke (Abschnitt 15.7): 1 bis 200 Konten mit
gewürfelten Namen und Passwörtern aus fünf Wörtern, gültig bis zu einem Datum von
morgen bis höchstens ein Jahr. Alle Konten eines Blocks stehen gegenseitig mit
beidseitiger Freigabe in ihren Kontaktlisten (Gruppe = Blockname). Die Zugangsliste
erscheint einmal als druckbarer Text. Der Betreiber ändert das Ablaufdatum, setzt mit
„Neu verschlüsseln“ alle Passwörter neu (neue Liste) und löscht den Block; beides mit
Häkchen und frischer Bestätigung. Am Ablauf löscht der tägliche Auftrag alle Konten
des Blocks samt Kontakten und Uploads. Scheitert das Anlegen mittendrin, werden die
schon angelegten Konten des Blocks wieder entfernt.

**Inaktive Konten.** Der tägliche Auftrag `xmpp-pruefen` löscht Konten, die sich
6 Monate weder an- noch abgemeldet haben (Prosodys `mod_account_activity`; nie
benutzte Konten zählen ab der Anlage), mit Kontaktliste, wartenden Nachrichten und
Uploads. 14 Tage vorher meldet `XMPP_KONTEN_INAKTIV` (Warnung, Mail) die Zahl der
betroffenen Konten; gelöscht wird frühestens 14 Tage nach dieser Vorwarnung, auch
wenn der Server zur Frist aus war. Meldet sich ein Konto danach wieder an oder ab,
beginnt die Frist neu, und die alte Vorwarnung zählt nicht mehr. Nicht gelöscht
werden Konten, die gerade verbunden sind oder deren Zustand Prosody nicht meldet,
und Konten mit dem Schalter „nicht automatisch löschen“ (Adminbereich, je Konto,
ohne frische Bestätigung, wieder abschaltbar). Sind Prosodys Daten nicht lesbar,
löscht der Auftrag nichts. `XMPP_KONTEN_GELOESCHT` (Hinweis) nennt die Zahl gelöschter
Konten; Namen stehen nie in Meldungen. Die Vorwarnung gilt als behoben, sobald kein
angekündigtes Konto mehr aussteht (gelöscht, behalten oder wieder aktiv). Blockkonten fallen zusätzlich unter den
Blockablauf; es gilt der frühere Tag.

**Alte OMEMO-Geräte.** Jede App, die OMEMO nutzt, trägt eine Geräte-ID in die
Geräteliste des Kontos ein (PEP, alte Fassung `eu.siacs.conversations.axolotl` und
OMEMO 2) und legt dazu ein Schlüsselbündel ab; Kontakte verschlüsseln für jedes
gelistete Gerät. Alte Handys bleiben sonst für immer in der Liste. Das eigene Modul
`mod_fw_geraete` (im Programm eingebettet, MIT) hält je Gerät den Tag der letzten
Aktivität fest: verschlüsselte Nachricht mit seiner ID, Veröffentlichung seines
Bündels oder Eintrag in die Liste, An- oder Abmeldung der Ressource, unter der es
zuletzt gesehen wurde, oder bestehende Verbindung beim Aufräumen. Die Ressource
speichert es nur als gekürzten Prüfwert. Der tägliche Auftrag ruft über den
Admin-Socket `fw:geraete_aufraeumen` auf: Geräte ohne Aktivität seit 28 Tagen
entfernt Prosody aus der Liste und löscht ihr Bündel; Kontakte bekommen die neue
Liste über die übliche PEP-Benachrichtigung. Geräte, die beim Update schon gelistet
sind, zählen ab dem ersten Aufräumen. Wird eine App doch noch benutzt, trägt sie
sich beim nächsten Verbinden selbst wieder ein (XEP-0384); bis dahin verschlüsseln
Kontakte nicht für sie. Die Konfiguration enthält einen Prüfwert aller eigenen
Module, damit ein Update mit geändertem Modul Prosody neu startet.

**Reaktionen.** Eine Reaktion nennt die ID der Nachricht, auf die sie sich bezieht. In
Einzelchats vergibt sie die App, der Server leitet Reaktionen nur weiter. In Gruppen muss
der Raum die ID vergeben (XEP-0359, `stanza-id`) und das Merkmal `urn:xmpp:sid:0` melden;
sonst lehnen Conversations und Dino Reaktionen dort ab. Prosody tut beides nur mit seinem
Archivmodul (`mod_muc_mam`), das hier fehlt, weil der Server keinen Verlauf speichert. Das
eigene Modul `mod_fw_stanzaid` (im Programm eingebettet, MIT) übernimmt allein diesen
Teil: Es läuft nur in der Gruppenkomponente, gibt jeder Gruppennachricht eine zufällige
ID, bevor sie verteilt wird und in den Verlauf im Arbeitsspeicher kommt, und entfernt
IDs, die ein Absender im Namen des Raums mitschickt. Es speichert nichts. Auf
Gruppennachrichten aus der Zeit vor dem Modul ist keine Reaktion möglich. Reaktionen
verschlüsselt Conversations nicht mit OMEMO: Der Server könnte die Emojis beim
Weiterleiten lesen, nicht aber die Nachricht dazu.

**Öffentliche Seite und PIN.** Unter `https://xmpp.HAUPTDOMAIN/` liegt eine
öffentliche Seite mit Anleitung (Conversations aus F-Droid, Monal, Gajim, Dino),
Grenzen und dem Hinweis „Gut zu wissen“ (kein Verlauf, 30 Tage, Uploads, Gruppen,
Push, Anrufe, Spam über die Föderation); die Startseite verweist darauf, solange XMPP
aktiv ist. Mit einer PIN legt jemand dort selbst ein Konto an:

- Der Betreiber setzt die PIN im Adminbereich (frische Bestätigung): mindestens 8
  Zeichen, gültig 1 bis 90 Tage (Standard 14), höchstens 1 bis 100 Konten (Standard
  10). Der Server speichert nur einen Argon2id-Prüfwert (19 MiB, zwei Durchgänge, die
  Untergrenze aus Abschnitt 7.2: Prüfung und Setzen laufen im Broker mit 64 MiB
  Speichergrenze); eine neue PIN ersetzt die alte und setzt die Zähler zurück; der
  Betreiber schließt die Seite jederzeit sofort.
- Name wie oben, selbst gewählt; Passwort mindestens 12 Zeichen oder der angebotene
  Vorschlag aus fünf Wörtern; Adresse und Passwort erscheinen einmal.
- Grenzen: 3 falsche PINs je Quelle (IPv4-Adresse oder IPv6-/64) und Stunde
  (Arbeitsspeicher der Seite), 10 Fehlversuche je Stunde insgesamt (Register); nach
  100 Fehlversuchen schließt die PIN, und der Betreiber bekommt `XMPP_PIN_GESPERRT`
  (Sicherheitsmeldung). Gezählt wird vor der teuren Prüfung; höchstens eine
  Passwortberechnung läuft zugleich im System.
- Einmal am Tag meldet `XMPP_PIN_KONTEN` die Zahl neuer Konten des Vortags
  (Sicherheitsmeldung), damit eine weitergegebene PIN auffällt.
- Die Seite hat keinen Netzzugang, kein Datenverzeichnis und keine eigenen Geheimnisse;
  sie prüft Host und Origin, begrenzt Formulare auf 8 KiB, sendet strenge CSP und
  `Cache-Control: no-store`. Die Quelladresse setzt Caddy (`X-FW-Client-IP`).

**Statistik.** Gezählt werden nur Mengen, nie Inhalte, Absender oder Empfänger: je Tag
Nachrichten 1:1 und in Gruppen (Nachrichten mit Text oder OMEMO, die Apps dieses Servers
senden), aktive Konten (Anmeldungen), Konten insgesamt, Uploads und belegter Speicher.
Prosody hat dafür keine Zähler; ein eigenes kleines Modul (`mod_fw_zaehler`, im
Programm eingebettet, MIT) zählt im Arbeitsspeicher und schreibt alle fünf Minuten
Tagessummen. Der tägliche Auftrag übernimmt die Werte ins Register; der Reiter zeigt
31 Tage als Schaubild und Tabelle. Zähler älter als 41 Tage werden gelöscht.

**Sicherung.** Konten mit ihren Prüfwerten, Kontaktlisten, Gruppenchats, Geräteschlüssel,
wartende Nachrichten, das Register mit Blöcken, Namenssperren und PIN sowie der Schalter
für die Föderation gehören zu jeder Sicherung, hochgeladene Dateien nur zum Vollbackup.
Prosody läuft dabei weiter: Ein Hilfsprozess als Konto `prosody` legt eine in sich
stimmige Kopie der Datenbank und Hardlinks auf die Uploads an, root liest nur diese und
entfernt sie danach. Nach einer Wiederherstellung melden sich die Apps mit denselben
Zugängen von selbst wieder an.

**Abwahl.** Häkchen und frische Bestätigung, Auftrag `xmpp-abwahl`: Zuerst enden die
Namen in Caddy, dann die Seite und Prosody, die Ports schließen, dann werden Daten,
Register, Zertifikatskopien, Konfiguration und Volume gelöscht (`XMPP_ABGEWAEHLT`).
Die Wahl braucht keine frische Bestätigung, prüft Arbeitsspeicher und Platz wie ein
Update (Auftrag `xmpp-anwahl`) und beginnt leer.

**Ehrliche Grenzen.** Seite und Adminbereich sagen offen: Der Server führt keinen
Verlauf, Nachrichten an lange abgemeldete Geräte gehen nach 30 Tagen verloren;
Ende-zu-Ende-Verschlüsselung (OMEMO) ist Sache der Apps; Metadaten wie Kontaktlisten
und Gruppenmitgliedschaften liegen auf dem Server; mit Föderation sehen fremde
Server, wer mit wem schreibt; Push für iPhones läuft über den Pushdienst des
App-Anbieters und Apple (ohne Inhalt und ohne Absender); Anrufe brauchen in manchen
Netzen einen Vermittlungsserver, den FamilienWölkchen nicht betreibt.

### 10.8 GPS

GPS zeigt dem Betreiber, wo die eigenen Handys sind. Sie senden ihren Standort mit der
freien App [OwnTracks](https://owntracks.org/) (Android aus F-Droid, ohne
Google-Dienste) an `gps.HAUPTDOMAIN`. GPS ist eine wählbare Komponente (Abschnitt
3.3.1, ID `gps`) aus zwei getrennten Teilen, jeder mit eigenem Konto, eigener
systemd-Sandbox und eigenem AppArmor-Profil (Abschnitt 5.2):

| Teil | Konto, Unit | Netz | Aufgabe |
|---|---|---|---|
| Verwaltung | `fw-gps`, `familienwoelkchen-verwaltung@gps` | keins (Socket von Caddy) | Zugang unter `gps.` (Benutzer `hausmeister`, eigenes Passwort und TOTP), Karte, Verlauf, Geräte, Links; speichert keine Standorte |
| Ortungsdienst | `fw-ortung`, `familienwoelkchen-ortung` | keins: Socket von systemd (nur Caddy), eigener API-Socket (Gruppe `fw-ortung`, darin nur die Verwaltung) | Datenbank, Empfang, Löschung, Kartenkacheln, öffentliche Freigabeseiten; kein Zugang zum Broker |

Caddy gibt `/pub`, `/ort/*` und `/karte/*` an den Ortungsdienst, alles andere an die
Verwaltung. Der Ortungsdienst prüft den Aufrufer der API per `SO_PEERCRED`.

**Geräte.** Höchstens 20. Je Gerät entstehen ein Login aus dem Namen und ein Passwort aus
fünf Zufallswörtern, das nur einmal angezeigt wird. Weil der Server es immer selbst
erzeugt, genügt als Prüfwert ein HMAC-SHA-256 mit einem geheimen Schlüssel des Dienstes
(`/etc/familienwoelkchen/geheim/gps-geraete.key`, LoadCredential). Anhalten löscht
Standorte und Links und verwirft neue Meldungen; Löschen entfernt alles.

**Einrichtung der App.** Dieselbe Seite, die das Passwort einmal zeigt, bietet einen Knopf
und einen auf dem Server erzeugten QR-Code (eingebettetes SVG) mit dem Einrichtungslink
`owntracks:///config?inline=BASE64`: Modus HTTP, Adresse, Benutzername, Passwort, Geräte-ID,
Tracker-ID und leerer Verschlüsselungsschlüssel, sonst nichts. Die App (ab 2.6.0) nimmt ihn
nur an, wenn „Allow external configuration“ eingeschaltet ist, und übernimmt die Werte erst
nach „Apply“; die Anleitung lässt den Schalter danach wieder ausschalten. Der Link enthält
das Passwort und erscheint deshalb nur auf dieser einen Seite (`no-store`). Die Werte
stehen dort auch zum Eintragen von Hand.

**Empfang.** `POST /pub` im HTTP-Format von OwnTracks mit HTTP Basic Authentication,
höchstens 16 KiB. Ausgewertet wird nur `_type: location` mit `lat`, `lon`, `tst`, `acc`
und `batt`. Punkte, die älter als 24 Stunden sind, mehr als fünf Minuten in der Zukunft
liegen oder weniger als fünf Sekunden neben einem vorhandenen liegen, werden verworfen;
eine bis fünf Minuten vorgehende Uhr zählt als jetzt. Jede angemeldete Meldung bekommt die
Antwort 200 mit `[]`, auch eine verworfene: Sonst hielte die App sie fest und schickte sie
endlos erneut. Zusätzlich verschlüsselte Meldungen (`_type: encrypted`) kann der Server
nicht lesen; die Verwaltung weist beim Gerät darauf hin.

**Löschung.** Jede Minute löscht der Dienst Standorte nach 24 Stunden und abgelaufene
Links; `secure_delete` überschreibt sie, danach wird das Schreibprotokoll (WAL) geleert.
Der Verlauf in der Anzeige ist ausgedünnt (höchstens 2000 Punkte).

**Freigabelinks.** Oberfläche und öffentliche Seite nennen sie „Live-Standort“ mit
Ablaufzeit und sagen vor dem Kopieren, dass Empfänger auch neue Positionen sehen und
aufbewahren können. `/ort/TOKEN` mit 128 Bit Zufall für genau ein Gerät und 4, 8, 12 oder
24 Stunden, höchstens 20 zugleich, jederzeit beendbar. Die Seite zeigt Name, aktuellen
Standort, Zeitpunkt und Genauigkeit, nie Verlauf, Akku oder Login. Der Standort steht
nicht im Seitentext, sondern wird vom Skript geholt; so erscheint er nicht in der
Linkvorschau eines Messengers. `Referrer-Policy: no-referrer`, `noindex`, `no-store`.
Unbekannte, beendete und abgelaufene Links antworten gleich (404).

**Karte.** Ausschnitt der Protomaps-Karte (OpenStreetMap, ODbL) nach dem Grenzverlauf
Deutschlands als eine PMTiles-Datei
(`/var/lib/familienwoelkchen-karte/deutschland.pmtiles`, root, nur lesbar): Zoomstufe 0
bis 13 vollständig, aus Stufe 14 nur benannte Straßen für die Beschriftung. Sie liegt als
Zusatzdatei bei einer Freigabe auf GitHub; Freigabe, Größe und SHA-256 stehen in
`internal/gps/karte.json` und damit im signierten Programm. Nur Server mit gewähltem GPS
laden sie, im Auftrag `gps-karte` oder am Ende von `gps-anwahl`, nie im Installer. Passt
der Prüfwert nicht, bleibt die bisherige Karte. Scheitert das Laden, steht `GPS_KARTE` in
der Fehlerübersicht, und der Zeitplan versucht es stündlich erneut. Die
Sicherheitsreserve bleibt frei; reicht der Platz nicht für alte und neue Karte, weicht
die alte zuerst. Kacheln bekommt nur, wer angemeldet ist oder einen gültigen Link hat.

**Außerhalb der Karte.** Liegt ein Standort nicht auf der Karte, fehlt sie noch oder kann
der Browser sie nicht zeichnen (kein WebGL 2), erscheint statt der Karte ein Link auf den
Ort bei openstreetmap.org mit dem Hinweis, dass erst der Klick den Ort dort verrät. Der
Server und die Seiten selbst rufen openstreetmap.org nie auf.

**Seiten.** Karte und Freigabeseite laden Programm, Worker und Stil nur vom eigenen Host
(`script-src 'self'; worker-src 'self'; connect-src 'self'; img-src 'self' data: blob:`,
kein Inline-Skript, kein `eval`). Eine offene Karte fragt alle 30 Sekunden nach; diese
Abfragen verlängern die Sitzung nicht. Ohne JavaScript bleibt die Tabelle der Geräte mit
Links zu OpenStreetMap. Lizenzen und Herkunft der Karte stehen unter
`/karte/lizenzen.txt`.

**Grenzen.** Der Server kennt die Standorte der letzten 24 Stunden im Klartext; wer ihn
kontrolliert, kann sie lesen. Wer einen Link hat, sieht den Standort bis zum Ablauf. Wie
genau und wie oft ein Handy sendet, bestimmen App und Handy.

## 11. Etherpad

### 11.1 Öffentliche Oberfläche und Starttext

pad.domain.tld zeigt eine eigene kurze Startseite mit Erklärung, Feld für Padnamen,
Schaltfläche zum Öffnen/Anlegen und Hinweis auf öffentliche Bearbeitbarkeit, die
feste Löschfrist und die 24-Stunden-Frist für unbearbeitete Pads. Zufällig erzeugte Namen werden angeboten, sind aber nicht
verpflichtend. Keine öffentliche Liste aller existierenden Pads.

Die Startseite erklärt außerdem kurz, dass die Löschfrist den laufenden Dienst
betrifft und bereits heruntergeladene Kopien fortbestehen können. Das ist eine
Funktionsinformation zur Löschung, kein automatisch eingefügter Rechtstext.

Ein Abschnitt „Über dieses Etherpad“ nennt nur die Hauptversion („Etherpad 3“;
`exposeVersion` bleibt aus) und die Härtung in einfachen Worten: kein Chat, kein
Import, außer der eigenen Erweiterung keine Plugins, kein Internetzugang des Dienstes
(keine Updateprüfung, kein Pluginkatalog), keine gespeicherten oder protokollierten
IP-Adressen, Grenzen für Padgröße, Änderungsrate, Verbindungen und Speicher, aus dem
Bündel entfernte ungenutzte Datenbanktreiber und Programmteile. Er erklärt den
Löschcode aus Abschnitt 11.4. Verwaltungszugänge und deren Möglichkeiten nennt die
Seite nicht, und sie behauptet nichts, was diese widerlegen (etwa, dass nur der
Ersteller ein Pad löschen könne); einen Quelltextlink hat sie nicht.

Ein direkter Aufruf von /p/padname öffnet das Pad und legt es bei Bedarf ohne Login
an, sofern Limits und Speicherschutz das erlauben. Der bloße Abruf einer statischen
Editorseite soll nicht schon eine Datenbankneuanlage auslösen; die Neuanlage kann
beim gültigen Editorbeitritt erfolgen. Kein getrenntes manuelles Freischalten nötig.
Reservierte Verwaltungs-/API-Pfade, unzulässige Namen, Traversal, Steuerzeichen und
überlange Eingaben ablehnen. Namen und URLs konsistent normalisieren und sicher kodieren.
Zulässige Padnamen bestehen aus `a-z`, `0-9`, `_` und `-`, beginnen mit Buchstabe oder
Ziffer und sind 1 bis 50 Zeichen lang; ein Aufruf mit Großbuchstaben wird auf den
kleingeschriebenen Namen umgeleitet. Nur-Lesen-Links haben die Form `r.` plus
zufällige Kennung und legen nie ein Pad an.

Verbindlicher einfacher Standardtext neuer Pads:

> Willkommen im Etherpad!
>
> Hier könnt ihr gemeinsam einen Text schreiben. Änderungen erscheinen bei allen,
> die dieses Pad geöffnet haben. Teile dafür einfach den Link.
>
> Alle, die den Link kennen oder den Namen erraten, können mitlesen und den Text
> bearbeiten. Schreibe hier deshalb keine vertraulichen Informationen hinein.
>
> Dieses Pad wird zwei Monate nach der letzten Bearbeitung automatisch gelöscht.
> Bleibt es unbearbeitet, wird es schon nach einem Tag gelöscht.
>
> Dieses Pad läuft mit FamilienWölkchen, freier Software ohne Werbung. Wer dem
> Wölkchen einen Kaffee spendieren mag, damit es weiterentwickelt wird und frei
> bleibt: https://ko-fi.com/posteulen

Die Spendenbitte ist ein bloßer Link; das Pad lädt nichts von ko-fi.com. Ob ein Pad
unbearbeitet ist, bestimmt die Revisionsnummer, nicht der Text.

### 11.2 Fristen und Löschung

last_edited_at wird nur bei einer echten Inhaltsänderung aktualisiert, nicht durch
Öffnen, Statistik, Websocket-Heartbeat oder Wartungszugriff. Neuanlage zählt als
erste Änderung. Zwei Kalendermonate werden in Europe/Berlin berechnet: Zielmonat
plus zwei, Tag auf dessen letzten gültigen Tag begrenzen, Uhrzeit beibehalten.
Bei einer nicht existierenden Sommerzeit-Uhrzeit den ersten gültigen Zeitpunkt
danach, bei einer doppeldeutigen Uhrzeit den früheren Zeitpunkt verwenden. Den
berechneten Ablaufzeitpunkt eindeutig in UTC speichern. Kein ungeprüftes Addieren
von 60 Tagen und kein Datumslibrary-Überlauf in den Folgemonat.

Erhält ein Pad nach seiner Neuanlage keine echte Inhaltsänderung, läuft es 24 Stunden
nach der Anlage ab. Die erste echte Änderung setzt die reguläre Zwei-Monats-Frist.
So verschwinden massenhaft angelegte leere Pads schnell, und ein später erneut
aufgerufener Name wird einfach wieder angelegt.

Ab Ablauf ist das Pad nicht mehr lesbar oder bearbeitbar. Der stündliche Löschjob
entfernt Inhalt, Revisionen, Chat, nicht mehr nötige Autorenbezüge, Metadateneinträge
und Monatsstatistik spätestens innerhalb einer Stunde im laufenden System. Bei
Neustart Bereinigung beziehungsweise Zugriffssperre vor Wiederfreigabe. Die
Umsetzung bereinigt alle 5 Minuten, beim Start vor dem ersten Lauschen und bei jedem
Zugriff auf ein abgelaufenes Pad sofort. Bereits
offene Editorverbindungen müssen ebenfalls gesperrt werden. Eine unmittelbar
gleichzeitige letzte Bearbeitung und Löschung benötigt transaktionale Sperre oder
gleichwertige Synchronisierung. Der zuletzt verbindlich gespeicherte Ablauf entscheidet.

Frist und Bereinigungsfunktion sind nicht durch Padbesucher veränderbar. Der
Betreiber kann sie in der ausgelieferten GUI nicht deaktivieren. Logische Löschung
aus dem Livebestand ist gemeint; vorhandene begrenzte Backups bleiben nach Abschnitt 17
erhalten. Nach Restore dürfen abgelaufene Pads niemals zwischenzeitlich öffentlich werden.

### 11.3 Zähler und Missbrauchsgrenzen

Der Admin sieht Anzahl existierender, nicht abgelaufener Pads und Links zu den bis
zu fünf noch existierenden Pads mit den meisten Aufrufen der letzten vier
Wochen: ein rollierendes Fenster aus den letzten 28 Kalendertagen einschließlich
heute, das ab dem ersten Tag nach der Installation gefüllt wird und keinen
Monatswechsel abwartet. Tage und Rangfolge beziehen sich auf Europe/Berlin; Gleichstand
deterministisch nach Pad-ID. Ein Aufruf ist ein erfolgreicher Editorbeitritt
einer neuen Verbindung. Keine Behauptung eindeutiger Besucherzahlen: Reloads und
Bots können zählen. Keine IP, kein User-Agent, keine Fingerprints oder dauerhafte
Besucherkennungen zur Entdoppelung verwenden.

Padlöschung entfernt dessen Statistik; ein Link zu einem gelöschten Pad soll
nicht durch die Rangliste unbeabsichtigt ein neues Pad gleichen Namens erzeugen.
Gespeichert werden je Pad nur Tageszähler der letzten 28 Tage; ältere Tage fallen
beim nächsten Zählen weg. Die Seite nennt den Zeitraum; ohne Aufrufe darin zeigt sie
das klar an. Zähler im Format früherer Versionen (Monatszähler) werden nicht
übernommen; die Zählung beginnt mit dem Update neu.

Anfängliche Schutzwerte für die Referenzabnahme: 1.000 Pads insgesamt, 256 KiB Text
je Pad, begrenztes Gesamt-Datenbankbudget inklusive Revisionen, 30
gleichzeitige Editorverbindungen und begrenzte Nachrichten-/Änderungsrate. Grenzwerte
nach Messung dokumentieren. Ein Textlimit allein begrenzt keine endlose
Revisionshistorie; zusätzliches hartes Budget und Schreibsperre sind erforderlich.
Keine Nutzinhalte automatisch wegen Missbrauchsverdacht löschen; Sperren und Löschen
einzelner Pads ist eine bewusste Entscheidung des Admins nach Abschnitt 11.4.
Etherpad speichert auf einem vorab belegten Volume von anfangs 500 MB (Abschnitt 3.3.1,
bei älteren Installationen auch größer): Unter 15 % frei werden
keine neuen Pads angelegt, unter 5 % gilt eine Schreibsperre, die offene Editoren
trennt. Die Plattenstufen aus Abschnitt 19 wirken zusätzlich: D2 keine neuen Pads,
D3 Schreibsperre mit Trennung offener Editoren, D4 Etherpad gestoppt (pad. antwortet
mit 503). Alle Sperren heben sich selbst auf, sobald fünf Minuten lang wieder genug
Platz frei ist. Ist das
Padkontingent erschöpft, meldet das Adminpanel das und benachrichtigt (Abschnitt 16.4).
Bürodateiimport, Plugins, AI-Anbindungen und native Administration sind nicht
öffentlich freigegeben. Der Padchat ist abgeschaltet: Die Oberfläche zeigt ihn nicht,
und der Server verwirft Chatnachrichten, sodass keine Chatdaten entstehen. Das
Herunterladen eines Pads als Text, HTML oder Etherpad-Datei bleibt möglich.

### 11.4 Sperren und Löschen durch den Admin

Damit der Betreiber rechtswidrige oder missbräuchliche Inhalte zügig unzugänglich
machen kann, bietet das Adminpanel eine Padsuche nach exaktem Namen oder Link. Eine
Liste aller Pads gibt es nicht; die Topliste aus Abschnitt 11.3 bleibt. Für ein
gefundenes Pad stehen zur Wahl:

- **Sperren:** Das Pad ist sofort weder lesbar noch bearbeitbar, auch für bereits
  offene Editorverbindungen. Besucher sehen einen neutralen Hinweis. Ein gesperrter
  Name wird durch erneuten Aufruf nicht neu angelegt. Der Inhalt bleibt bis zur
  Löschung oder zum regulären Fristablauf erhalten; das Sperren ist umkehrbar.
- **Endgültig löschen:** Das Pad wird sofort wie durch den Löschjob aus Abschnitt
  11.2 entfernt, einschließlich Revisionen, Chat, Autorenbezügen und Statistik.
  Danach kann derselbe Name neu angelegt werden.

Beides verlangt die frische Bestätigung aus Abschnitt 7.4 und erzeugt ein Ereignis
ohne Padinhalt.

Unabhängig davon kann der Ersteller eines Pads es mit Etherpads nativem Löschcode
selbst löschen: Etherpad zeigt ihn beim Anlegen einmal dem anlegenden Browser an. Die
Löschung wirkt wie die endgültige Löschung durch den Admin (Inhalt, Revisionen,
Autorenbezüge, Metadaten und Statistik). Eine allgemeine Löschung durch beliebige
Besucher (`allowPadDeletionByAllUsers`) bleibt aus. Vorhandene Backups behalten ihre Fristen (Abschnitt 17); ein Restore
kann ein später gelöschtes Pad zurückbringen und wird nach Abschnitt 17.5 vor
öffentlicher Freigabe geprüft.

## 12. WireGuard-Geräte und normaler VPN-Betrieb

### 12.1 Geräteverwaltung

Ein Peer entspricht einem Gerät, nicht einem weiteren Verwaltungskonto. Eintrag:
zufällige interne ID, Name, Public-Key, interne Tunneladressen, Modus normal, tor
oder anbieter,
Erstellung, optionales Ablaufdatum, Status und letzte erfolgreiche Verbindung.
Namen sind nur Anzeigenamen und werden nie zu Shell-/Dateinamen. Standardbudget
30 aktive Geräte; Erweiterung nur mit geprüften Grenzen.
Der Modus normal/tor wird schon beim Anlegen gewählt (Tor nur, solange der Tor-Modus
gewählt ist, Abschnitt 3.3.1). Ein im Tor-Modus angelegtes Gerät erhält erst nach
nachgewiesenem Tor-Pfad eine Freigabe und hat nie einen direkten Weg; gelingt der
Nachweis nicht, bleibt es wie nach einer fehlgeschlagenen Umstellung gesperrt
(Abschnitt 14). Den Modus anbieter (Ausgang über einen VPN-Anbieter, Abschnitt 12.5)
bietet die Oberfläche nur an, solange eine Anbieter-Verbindung hinterlegt ist; auch
er erhält erst nach nachgewiesenem Pfad eine Freigabe. Standard für neue Geräte
bleibt normal. Später lässt sich der Modus auf der Geräteseite ändern; jeder Wechsel
sperrt zuerst das Gerät, entfernt dessen bestehende Conntrack-Einträge, weist den
neuen Pfad nach und gibt erst dann frei.

Client-Private-Keys bevorzugt im Browser mit etablierter WireGuard-kompatibler
Bibliothek erzeugen. Wenn die gewählte geprüfte Plattform das nicht unterstützt,
ist eine einmalige flüchtige serverseitige Generierung mit sofortiger sicherer
Auslieferung zulässig; keine persistente Speicherung und keine spätere erneute
Anzeige des Private-Keys. Erneuter Export der vollständigen Konfiguration ist
dann nicht möglich: Gerät mit neuem Schlüssel neu einrichten. Der Serverkey muss
hingegen dauerhaft geschützt gespeichert werden. Kein gemeinsamer Preshared-Key, der
alle Geräte unnötig verbindet.

Jedes neue Gerät erhält stattdessen einen eigenen zufälligen Zusatzschlüssel (WireGuard
`PresharedKey`, 256 Bit), der aufgezeichneten Verkehr auch vor späteren Quantencomputern
schützt (Abschnitt 6.3). Er steht in der Konfiguration und im QR-Code beim Einrichten,
danach zeigt ihn der Server nicht mehr an. Er liegt in der VPN-Datenbank neben dem
Serverschlüssel und damit in der Sicherung; das Löschen des Geräts entfernt ihn. An `wg`
geht er über eine kurzlebige Datei im Laufzeitverzeichnis, nie über die Kommandozeile.
Geräte aus der Zeit vor v2.10 haben keinen und laufen unverändert weiter; die Geräteseite
nennt das und empfiehlt, sie bei Gelegenheit neu einzurichten.

QR-Code und Konfigurationsdownload lokal erzeugen, Cache-Control: no-store,
keine Secrets in URLs. Optional nur öffentliche Konfiguration mit vom Nutzer
selbst erzeugtem Public-Key importieren. Widerruf und Ablauf werden spätestens
innerhalb von 60 Sekunden wirksam, einschließlich bestehender Verbindungen.
Nach Neustart und Restore abgelaufene Geräte vor jeder Paketfreigabe sperren.
Ist der WireGuard-Adapter gestoppt (Neustart, Update, Absturz), bleiben Schnittstelle,
Peers und Firewall-Sets aktiv, damit das VPN nicht unterbrochen wird; ein Ablauf in
diesem Fenster wirkt beim nächsten Start vor jeder neuen Freigabe.

### 12.2 Routing und IPv6

Standard ist ein vollständiger Tunnel für IPv4 und IPv6. Wenn kein sicherer
IPv6-Ausgang konfiguriert ist, IPv6 innerhalb des Tunnels geschlossen sperren;
nicht nur die IPv6-Route im Client weglassen und dadurch einen direkten Ausweg
erlauben. Betriebsfähiges IPv6 bevorzugen, einschließlich korrekter MTU/ICMPv6.
Geräte erhalten interne ULA-Adressen aus einem je Installation zufälligen /48
(Gerätenetz ist dessen erstes /64) und gehen wie bei IPv4 per NAT über die
IPv6-Adresse des Servers ins Internet; der Hoster muss dafür nichts einrichten, und
die Geräte sind nach außen nicht einzeln unterscheidbar.
Peer-Adressen gegen Spoofing absichern. Keine Peer-zu-Peer-, Broker-, Datenbank-,
Cloud-Metadaten- oder privaten Hostnetzzugriffe als Nebenwirkung eines Internet-VPN.
Ausnahmen nur gezielt für vorgesehenes DNS und notwendige Betriebsfunktionen.

Öffentliche Webseiten dürfen über ihre normale öffentliche Adresse erreichbar
sein. Zugriff auf das VPN-Transportziel außerhalb des inneren Tunnels ist für den
Tunnel selbst unvermeidbar. Das ist kein erlaubter direkter Nutzdaten-Ausweichweg.

### 12.3 Nutzung und Statistik

Alle 60 Sekunden WireGuard-Zähler auslesen; öffentliche Endpoint-IP nur flüchtig,
nicht speichern oder als Rohdump protokollieren. Anzeige: letzter erfolgreicher
Handshake/Verbindungsnachweis, ausdrücklich keine Behauptung tatsächlicher
menschlicher Aktivität. Keepalives können diesen Wert beeinflussen.

Gesendete und empfangene Bytes als nichtnegative Deltas stündlich je Peer
aggregieren, gleitend letzte 336 Stunden anzeigen. Kernel-/Dienstneustarts,
Zählerreset, ausbleibende Messungen und Sommerzeit dürfen keine negativen oder
riesigen falschen Deltas erzeugen. Lücken sichtbar als ungefähre Werte markieren.
Keine Ziel-IP-, Port-, Domain- oder Inhaltsverläufe speichern. Peerentfernung
entfernt dessen nutzerbezogene Statistik; Gesamtzähler können anonym aggregiert bleiben.

**Datenmenge aller Geräte.** Dieselben Deltas addiert der WireGuard-Adapter zusätzlich
in anonyme Stundensummen aller Peers (ohne Peer-ID, gleitend 720 Stunden, ohne
Schemawechsel in der bestehenden Tabelle). Gelöschte Geräte bleiben darin enthalten.
Die Startseite der VPN-Verwaltung zeigt unter der Geräteliste als serverseitig
erzeugtes Linienschaubild (wie Abschnitt 13.3, ohne Skript und Inline-Stil, Zahlen
aufklappbar als Tabelle) je Kalendertag
(Europe/Berlin) der letzten 28 Tage, rollierend bis heute, die heruntergeladene (zu den
Geräten) und hochgeladene (von den Geräten) Datenmenge. Darunter stehen beide Summen
der 28 Tage in GB (1 GB = 10^9 Byte, zwei Nachkommastellen, ab 100 GB eine). Gezählt wird nur, was durch
die Tunnel der Geräte läuft, einschließlich Tor- und Mixer-Geräten und Zugriffen auf die
eigenen Dienste des Servers; Verkehr des Servers selbst (Updates, Speedtests des
Ausgangs-Mixers, Abgleiche) läuft nicht über einen Gerätetunnel und zählt nicht. Tage
ohne Messung bleiben leer; liegen erst weniger als 28 Tage vor, nennt die Seite den
Beginn der Erfassung.

**Geräteliste und Verbindungszeit.** Die Geräteliste der VPN-Verwaltung ist nach dem
letzten erfolgreichen Handshake geordnet, zuletzt gesehene zuerst; nie verbundene
Geräte stehen am Ende, bei Gleichstand entscheidet der Name (deutsche Sortierung,
Groß-/Kleinschreibung egal). Die Spalte „Ø verbunden je Tag (14 Tage)“ zeigt je Gerät
die durchschnittliche Verbindungszeit in Stunden je Tag mit einer Nachkommastelle:
Jede minütliche Messung zählt als gemessene Minute und, wenn der letzte Handshake
höchstens 180 Sekunden alt ist (Gültigkeit einer WireGuard-Sitzung), als verbundene
Minute; der Wert ist verbundene durch gemessene Minuten mal 24 über heute und die
13 Tage davor (Europe/Berlin). So verfälschen Ausfälle des Adapters den Wert nicht.
Gespeichert wird nur eine Tagessumme je Gerät (gemessen, verbunden), 15 Tage lang,
ohne Uhrzeiten, ohne Schemawechsel in der Einstellungstabelle des Adapters; Löschen
des Geräts entfernt sie. Liegen für ein Gerät noch keine 14 Tage vor, nennt die
Spalte den ersten Messtag. Ein Hinweis unter der Tabelle erklärt, dass ein Gerät im
Tiefschlaf ohne Datenverkehr keine Handshakes macht und dann als nicht verbunden gilt,
und dass der Wert keine menschliche Nutzung belegt.

**Ausgehender Verkehr des Servers.** Viele Hoster berechnen ausgehenden Verkehr über ein
Inklusivvolumen hinaus. Der WireGuard-Adapter liest deshalb jede Minute die gesendeten
Bytes aller Ethernet-Schnittstellen des Servers (`ip -j -s link`, ohne lo und
WireGuard) und addiert die Deltas je Kalendermonat (Europe/Berlin). Ein Neustart
(andere Boot-ID) oder ein kleinerer Zählerstand setzt die Zählung ab null fort;
Deltas über 10 Gbit/s gelten als unplausibel und zählen nicht. Gespeichert werden nur
der letzte Zählerstand (nicht in Sicherungen), der Beginn der Erfassung, die
Summen des laufenden und des vorigen Monats, die Warnschwelle und die in diesem Monat
gemeldeten Warnstufen, ohne Schemawechsel in der Einstellungstabelle. Die Startseite
der VPN-Verwaltung zeigt eine Karte mit dem Monatswert, ab dem 5. des Monats (und
nach mindestens einem Tag Messung) der linearen Hochrechnung bis Monatsende, dem
Vormonat und einem Formular für die Warnschwelle in TB (10^12 Byte, Standard 10,
0,1 bis 1.000, eine Nachkommastelle). Die Erklärung nennt Hetzner nur als Beispiel
(20 TB Inklusivvolumen in der EU, je weiteres TB etwa 1 € netto, 1,19 € brutto) und
rät, die Preise beim eigenen Hoster zu prüfen; die Zählung des Servers weicht von der
des Hosters etwas ab. Zwei Ereignisse der abschaltbaren Benachrichtigungsart
„verkehr“ (Abschnitt 16.4) melden höchstens je einmal im Monat: `SERVER_VERKEHR_HOCHRECHNUNG`,
sobald die Hochrechnung die Schwelle übersteigt (frühestens ab dem 5.), und
`SERVER_VERKEHR_SCHWELLE`, sobald der Monatswert sie erreicht; ist die Schwelle schon
erreicht, entfällt die Warnung zur Hochrechnung. Eine geänderte Schwelle darf im
laufenden Monat erneut warnen. Mit dem Monatswechsel gelten beide als behoben.

### 12.4 Anleitungen und Torrent-Sperren

Deutsche Schritt-für-Schritt-Anleitungen für Android, iOS, iPadOS, Linux, Windows
und macOS, mit lokal erzeugter Konfigurationsdatei/QR-Code und Prüfhinweisen.
Installationslinks sind normale bewusst geklickte Links zu offiziellen Quellen,
keine nachgeladenen Browserressourcen. Mindestversion und Prüfdatum angeben.
Neben den offiziellen WireGuard-Apps nennen die Anleitungen freie Alternativen:
für Android ohne Google-Dienste WG Tunnel über F-Droid mit der Paketquelle
IzzyOnDroid, für Linux WG Tunnel Desktop sowie NetworkManager mit
`nm-connection-editor` (Import der Konfigurationsdatei, Tunnel im Netzwerkmenü).

Je Plattform erklären, ob und wie ein dauerhafter Tunnel und ein geräteseitiger
Killswitch verfügbar sind. Ein serverseitiger Filter schützt nicht vor direktem
Internetverkehr des Endgeräts, nachdem der gesamte VPN-Tunnel getrennt wurde.
Keine universell wirksame Killswitch-Einstellung für alle Betriebssysteme behaupten.

Bestmögliche Torrent-Sperre: gepflegte Tracker-/Domainlisten, sinnvolle bekannte
Protokoll-/Portregeln und begrenzte, nachgewiesene Erkennung etablierter Werkzeuge.
Umgesetzt als Standardliste L7 (Abschnitt 13.1), Sperre der klassischen
BitTorrent-Ports und Erkennung des unverschlüsselten BitTorrent-Handshakes sowie
der DHT- und UDP-Tracker-Pakete in der Firewall.
Keine Entschlüsselung privater HTTPS-Verbindungen oder Speicherung von Traffic-
Inhalten dafür. Beliebige verschlüsselte Tunnel und unbekannte Gegenstellen können
Erkennung umgehen; bloßes Sperren klassischer Torrentports wird nicht als vollständige
Sperre ausgegeben. Fehlalarme, Ausnahmeverfahren und Grenzen in der VPN-Oberfläche erklären.
Ausnahmeverfahren: Der Betreiber nimmt ein einzelnes Gerät in der VPN-Oberfläche von den
Port- und Protokollregeln aus; die Listen (L7) gelten für dieses Gerät weiter.
Für Geräte im Tor-Modus gelten L7 und die Sperre der klassischen Ports; die
Protokollerkennung entfällt, weil nur TCP über Tor möglich ist und UDP ohnehin
gesperrt ist.

### 12.5 VPN-Ausgangs-Mixer: Ausgang über kommerzielle VPN-Anbieter

Der Betreiber kann in der VPN-Verwaltung bis zu zwanzig WireGuard-Verbindungen zu
kommerziellen VPN-Anbietern hinterlegen (auch mehrere Server desselben Anbieters).
Geräte im Modus anbieter erreichen das Internet nach dem DNS-Filter ausschließlich
über eine dieser Verbindungen. Der Modus wird je Gerät bewusst gewählt; welche
Verbindung ein Gerät nutzt, bestimmt der Server.

Die Oberfläche nennt diese Funktion „VPN-Ausgangs-Mixer“ (Modus „über den
Ausgangs-Mixer“), um sie klar vom eigenen VPN des Servers zu trennen; die Unternehmen
heißen weiter VPN-Anbieter. Der Mixer verteilt die Geräte zufällig und wechselnd auf
die Ausgangsverbindungen: Außenstehende können Verkehr kaum einem Gerät zuordnen, und
mit Verbindungen verschiedener Anbieter sieht kein einzelner Anbieter alle
Aktivitäten, ohne dass der Betreiber Zugänge selbst rotieren muss. Die Seite liegt
unter `/mixer` der VPN-Verwaltung; die frühere Adresse `/anbieter` leitet dauerhaft
(308) dorthin weiter. Interne Namen, Einstellungen und Ereigniscodes
(`VPN_ANBIETER_GETRENNT`) bleiben unverändert.

**Hinterlegen.** Der Betreiber fügt die WireGuard-Konfiguration auf der Seite
„VPN-Ausgangs-Mixer“ der VPN-Verwaltung als Text ein; jede Verbindung erhält eine feste
Nummer 1 bis 20 und eine eigene Karte mit „Ersetzen“ und „Entfernen“. Beim Hinzufügen
und Ersetzen kann der Betreiber der Verbindung einen Namen geben (optional, höchstens
40 Zeichen aus Buchstaben, Ziffern, Leerzeichen und `-_.()'’`, etwa „Mullvad
Frankfurt“); umbenennen geht jederzeit ohne frische Bestätigung. Karten, Geräteliste
und Geräteseite zeigen „Verbindung N · Name“. Zulässig sind
je Verbindung genau ein Abschnitt `[Interface]` mit `PrivateKey`, `Address` (genau
eine IPv4-Adresse, höchstens eine IPv6-Adresse) und `DNS` (genau ein Server je
Adressfamilie, nur IP-Adressen) sowie genau ein Abschnitt `[Peer]` mit `PublicKey`,
`Endpoint` (IP-Adresse oder Name mit Port), `AllowedIPs` nur mit `0.0.0.0/0` und
`::/0`, optional `PresharedKey` und `PersistentKeepalive` (ohne Angabe und höchstens
25 Sekunden, damit der letzte Handshake einen Ausfall zuverlässig anzeigt). Andere
Schlüssel wie `PostUp`, `Table`, `FwMark`, `MTU` oder `ListenPort` lehnt der
WireGuard-Adapter mit Erklärung ab; Adressen im Gerätenetz werden abgewiesen, ebenso
eine Konfiguration, die mit privatem Schlüssel, Gegenstelle und Endpunkt einer schon
hinterlegten gleicht. Eine einundzwanzigste Verbindung wird mit Erklärung abgelehnt. Die
Konfiguration wird nie als Shell- oder wg-quick-Datei ausgeführt. Ein Name als
Endpunkt wird über den lokalen Resolver aufgelöst und neu aufgelöst, wenn fünf
Minuten kein Handshake gelingt. Der WireGuard-Adapter speichert die geprüften Werte
samt privaten Schlüsseln in seiner Datenbank (nur für sein Dienstkonto lesbar); für
`wg` liegen die Schlüssel nur während der Einrichtung als Datei im
Laufzeitverzeichnis. Private Schlüssel werden nie wieder angezeigt, nicht ins
Formular zurückgeschrieben und nicht in Status-APIs ausgegeben. Hinzufügen,
Ersetzen und Entfernen verlangen eine frische Bestätigung (Abschnitt 7.4), sobald
eine Verbindung besteht; Ersetzen und Entfernen trennen bestehende Verbindungen der
Geräte, die diese Verbindung nutzen, und Geräte einer entfernten Verbindung erhalten
sofort eine andere. Ohne jede Verbindung bleiben Anbieter-Geräte gesperrt, bis wieder
eine Verbindung steht oder der Betreiber sie auf normal umstellt; nie stilles
Umschalten auf direkten Verkehr. In der Spalte `mode` steht ein Anbieter-Gerät als
`tor` mit zusätzlicher Markierung; ein Programmstand ohne Anbieter-Modus (etwa nach
einem zurückgenommenen Update) behandelt es dadurch als Tor-Gerät, nie als normales.
Eine mit einer früheren Fassung gespeicherte einzelne Verbindung wird beim Start als
Verbindung 1 übernommen.

**Zuweisung.** Jedes Anbieter-Gerät nutzt genau eine Verbindung:

- Neu im Modus anbieter erhält es eine zufällige Verbindung, bevorzugt unter den
  gesunden (nachgewiesen und letzter Handshake höchstens drei Minuten alt), sonst
  unter den nachgewiesenen, sonst unter allen eingerichteten.
- Ist seine Verbindung gestört (drei Minuten ohne Handshake, Pfad nicht
  nachgewiesen, entfernt), wechselt es sofort zu einer zufälligen gesunden. Gibt es
  keine, bleibt es bei seiner Verbindung und damit gesperrt, bis eine wieder steht.
- Nach zwei Stunden mit derselben Verbindung erhält es eine andere zufällige gesunde,
  aber nur, während das Gerät ruht: sein letzter Handshake ist älter als drei
  Minuten, oder es hat in den letzten fünf Minuten weniger als 32 KiB übertragen
  (Zähler des Gerätetunnels). Ein Wechsel trennt bestehende Verbindungen des Geräts;
  im Ruhezustand bemerkt das niemand. Mit nur einer gesunden Verbindung bleibt es.
- Langsame Verbindungen (Abschnitt „Geschwindigkeit“ unten) meiden neue Zuweisungen
  und Wechsel, solange eine andere gesunde Verbindung besteht. Ein Gerät auf einer
  langsamen Verbindung wechselt zu einer anderen zufälligen gesunden, aber wie beim
  Zwei-Stunden-Wechsel nur, während es ruht.
- Nach einem Neustart des WireGuard-Adapters gelten die im Kernel vorgefundenen
  Zuweisungen weiter.

Die Zuweisung hält der WireGuard-Adapter im Speicher; sie ist kein Nutzdatum und
wird nicht protokolliert. Die Geräteliste der VPN-Verwaltung zeigt je Anbieter-Gerät
die Nummer seiner Verbindung, die Geräteseite den Endpunkt.

**Ein Gerät nach außen.** Der VPN-Anbieter soll möglichst wenig daran erkennen, von welchem
oder von wie vielen Geräten Verkehr kommt. Pakete, die den Server über eine Anbieter-Schnittstelle
verlassen, tragen deshalb in diesen Punkten dieselben Merkmale (Tabelle
`inet familienwoelkchen-anbieter`):

- Absender ist immer die Tunneladresse der Verbindung, nie die Adresse des Geräts.
- TTL und Hop-Limit sind 64, DSCP und IPv6-Flowlabel 0. Die IPv4-Kennung ist 0 bei
  Paketen, die nicht zerlegt werden dürfen, sonst zufällig; fortlaufende Zähler eines
  Geräts erscheinen nicht.
- TCP-Zeitstempel werden beim Verbindungsaufbau entfernt und damit nicht genutzt; sie
  verrieten Laufzeit und Uhr des Geräts.
- Quellports sind zufällig aus 1024 bis 65535 und nicht die des Geräts. Direkte
  Verbindungen zwischen Teilnehmern (Anrufe, Spiele) gelingen dadurch seltener und laufen
  öfter über Vermittlungsserver (Entscheidung des Herausgebers).

Pakete des DNS-Filters über die Hilfsadressen behandelt die Tabelle genauso. Traceroute
eines Mixer-Geräts zeigt keine Zwischenstationen. Nicht verbergen lässt sich, was im
Inhalt der Verbindungen steckt: Ziele, Zeiten und Mengen, Fenstergröße und Reihenfolge der
TCP-Optionen, ECN, der TLS-Fingerabdruck von Browsern und Apps sowie Konten, bei denen
jemand angemeldet ist. Dafür müsste der Server Verbindungen selbst beenden und neu
aufbauen; das tut er nicht. Die Seite „VPN-Ausgangs-Mixer“ nennt diese Grenze.

**Aufbau.** Alles liegt im Hauptnamensraum und braucht nur CAP_NET_ADMIN. Verbindung
N hat die Schnittstelle `wg-fw-anbN` (MTU des Gerätetunnels), die ihr verschlüsseltes
UDP über die normale Route des Servers schickt, und die Routingtabelle 51830+N (51831
bis 51850; keine andere Tabelle des Systems liegt in diesem Bereich), die nur
die Standardroute über `wg-fw-anbN` kennt (IPv6 nur, wenn IPv6 über diese Verbindung
geht). Für jede Adresse eines Anbieter-Geräts und für die Hilfsadressen des
DNS-Filters gibt es ein Regelpaar: Priorität 9100 `from ADRESSE lookup TABELLE` der
zugewiesenen Verbindung, unmittelbar danach Priorität 9101 `from ADRESSE
unreachable`. Beim Wechsel der Verbindung wird die alte Lookup-Regel vor der neuen
entfernt; dazwischen greift die zweite Regel. Fehlt die Route, weil die Schnittstelle
fehlt oder die Verbindung entfernt ist, oder ist noch keine Verbindung zugewiesen,
greift ebenfalls die zweite Regel; die Hauptroute erreichen diese Adressen nie.
Adressen des Servers selbst bleiben über die lokale Tabelle (Priorität 0) erreichbar.
Schnittstellen, Tabellen und Regeln einer früheren Fassung (`wg-fw-anb`, Tabelle
51821) räumt der Abgleich ab. Zusätzlich ersetzt der WireGuard-Adapter bei jedem
Abgleich in derselben nftables-Transaktion wie die Peer-Sets die eigene Tabelle
`inet familienwoelkchen-anbieter` (Schnittstellen über das Muster `wg-fw-anb*`):
Weitergeleitete Pakete eines Anbieter-Geräts, die den Server nicht über eine
Anbieter-Schnittstelle verlassen, werden abgewiesen; über diese Schnittstellen
verlassen den Server nur Pakete der Anbieter-Geräte und der Hilfsadressen; Antworten
an Anbieter-Geräte kommen nur über sie; neue eingehende Verbindungen über sie werden
verworfen; Pakete der Hilfsadressen auf anderen Schnittstellen werden abgewiesen. Die
Tabelle greift nicht in den SSH-Zugang ein. NAT auf die Tunneladresse der jeweiligen
Verbindung übernimmt die Tabelle selbst, für Geräte und Hilfsadressen. Ihre Kette steht
vor der NAT-Kette der Firewall, die sonst die Quellports der Geräte beibehielte. Ein Anbieter-Gerät steht nur dann in den Peer-Sets,
wenn Schnittstelle, Gegenstelle, Adressen, Routen und das Regelpaar jeder Adresse
seiner Verbindung im Kernel gelesen und nachgewiesen sind und der DNS-Filter die
aktuelle Zuordnung übernommen hat. Lädt die Firewall neu, sind Peer-Sets und Tabelle
leer; der Abgleich setzt beide nur gemeinsam wieder. Der Abgleich (Befund F-10)
schreibt (alle 15 Sekunden) die Sets nur, wenn sich der Soll-Stand
geändert hat; einmal je Minute liest der Adapter die Sets aus dem Kernel und
schreibt bei jeder Abweichung oder einem Lesefehler sofort neu. Lädt der Installer
die Firewall, ruft er danach die Operation `sets.erneuern` (nur root) am Socket des
Adapters auf, der dann sofort schreibt; nach einem Neustart von nftables auf
anderem Weg bleiben Geräte bis zur Minutenprüfung gesperrt, nie offen.
Moduswechsel schreiben weiter erzwungen, weil der Kernelstand danach als Nachweis
gelesen wird.
Ein eigener Netz-Namensraum wäre gleichwertig, bräuchte aber CAP_SYS_ADMIN.

Für Anbieter-Geräte gelten die Regeln normaler Geräte weiter: Sperrlisten,
Torrent-Sperren (12.4), keine privaten Ziele, keine Verbindungen zwischen Geräten.
Die Dienste des Servers (Startseite, Werkzeuge mit Podcast-Abruf, Cloud, Pad, Mail
und Verwaltungen) erreichen sie direkt über deren normale Adresse; dabei gelten sie
als Geräte im eigenen VPN.

**DNS.** Für jede Verbindung N bindet der DNS-Filter seine Anfragen an eine eigene
Hilfsadresse auf `lo` (`10.218.1.N` und, mit IPv6, `…:2::N` im ULA-/48 des Servers),
deren Regelpaar nur in die Tabelle dieser Verbindung führt. Der WireGuard-Adapter
meldet dem DNS-Filter bei jedem Abgleich die Adressen aller Anbieter-Geräte und je
Verbindung die zugewiesenen Geräte, den DNS-Server des Anbieters und die Hilfsadresse
(Operation `anbieter.setzen`); der Filter speichert die Liste, damit sie auch nach
seinem Neustart gilt. Er prüft Anfragen dieser Geräte gegen dieselben Sperrlisten und
Freigaben und löst erlaubte Anfragen ausschließlich über den DNS-Server der
zugewiesenen Verbindung auf, ohne Cache (UDP, bei abgeschnittener Antwort TCP). Die
DoH-Resolver aus Abschnitt 13.2 werden für Anbieter-Geräte nicht verwendet. Ist der
Tunnel nicht verfügbar oder dem Gerät noch keine Verbindung zugewiesen, antwortet der
Filter mit SERVFAIL. Ist die gespeicherte Liste unlesbar, beantwortet er bis zur
nächsten Meldung keine Anfrage aus dem Tunnel. Bevor Geräte eine Verbindung nutzen,
weist eine feste Anfrage über deren DNS-Server (`anbieter.pruefen` mit der Nummer,
höchstens 20 Sekunden) den Weg nach; scheitert sie, bleiben die Geräte dieser
Verbindung gesperrt.

**Geschwindigkeit.** Stehen mindestens fünf gesunde Verbindungen zur Verfügung, misst
der WireGuard-Adapter nach einer vor jeder Runde neu zufällig und gleichverteilt
gezogenen Pause von 60 bis 240 Minuten nacheinander
über jede von ihnen die Datenrate: Er lädt von `speed.cloudflare.com` (Pfad `__down`)
eine Testdatei, höchstens 25 MB oder 10 Sekunden je Verbindung, samt Aufbau höchstens
25 Sekunden. Die Verbindung geht von der Hilfsadresse der Verbindung aus und damit
nur durch deren Tunnel; der Name wird über den DNS-Server des Anbieters aufgelöst.
Cloudflare sieht so nur die Ausgangsadresse des Anbieters, nie die des Servers oder
eines Geräts. Bis zur nächsten Runde gilt das langsamste Fünftel (abgerundet; eine
gescheiterte Messung zählt als 0 Mbit/s, Gleichstand nach Nummer) als langsam und
wird gemieden (siehe Zuweisung). Liegen alle Messungen der Runde über 100 Mbit/s,
bleiben alle Verbindungen in Gebrauch; mit weniger als fünf gesunden Verbindungen
wird nicht gemessen und keine gemieden. Gespeichert werden je Messung nur Zeitpunkt,
Nummer der Verbindung, Datenrate und ob sie gelang, sieben Tage lang in der
VPN-Datenbank (Einstellung `anbieter.speedtest`, ohne Schemawechsel); Ersetzen oder
Entfernen einer Verbindung löscht ihre Messungen. Die Seite „VPN-Ausgangs-Mixer“
erklärt das Verfahren und zeigt je Verbindung die mittlere Geschwindigkeit der letzten
sieben Tage (Mittel der gelungenen Messungen, mit deren Zahl und der Zahl
gescheiterter), die letzte Messung und ob die Verbindung gerade gemieden wird. Die
Karten sind nach dieser mittleren Geschwindigkeit sortiert, schnellste zuerst;
Verbindungen ohne gelungene Messung folgen nach Nummer.

**IPv6.** IPv6-Pakete eines Anbieter-Geräts gehen über den Anbieter, wenn die
Konfiguration seiner Verbindung eine IPv6-Adresse und `::/0` enthält und der Server
selbst einen IPv6-Ausgang hat (sonst sperrt die Firewall IPv6 im Tunnel ohnehin).
Andernfalls werden sie im Tunnel mit schneller Rückmeldung abgewiesen (geschlossen wie
in Abschnitt 12.2).

**Ausfall und Anzeige.** Bei nicht erreichbarem Endpunkt, ausbleibendem Handshake,
fehlender Schnittstelle, Routingregel, Route oder Tabelle, Firewall-Neuladen,
Neustart, Wiederherstellung und Ersetzen der Konfiguration haben Anbieter-Geräte
keinen direkten Weg ins Internet, auch nicht für DNS und IPv6; steht eine andere
Verbindung, weichen sie dorthin aus. Die Seite „VPN-Ausgangs-Mixer“ zeigt je Verbindung
Zustand, letzten Handshake, Tunneladressen, DNS-Server, Endpunkt, ob IPv6 über sie
geht, und die Zahl der Geräte, die sie gerade nutzen; liegt der letzte Handshake einer
Verbindung mehr als zehn Minuten zurück, warnt sie, ebenso der Selbsttest. Liegt er
mehr als eine Stunde zurück, entsteht `VPN_ANBIETER_GETRENNT` mit der Nummer der
Verbindung in der Fehlerübersicht (Abschnitt 16.3) mit Benachrichtigung (Abschnitt
16.4, Art Dienste); mit dem nächsten Handshake gilt das Ereignis als behoben. Die
Startseite der VPN-Verwaltung warnt, wenn Anbieter-Geräte bestehen, aber keine
Verbindung hinterlegt oder keine gesund ist. Die Verbindungen stehen in der
VPN-Datenbank und damit in der Sicherung; nach einer Wiederherstellung gilt für die
Geräte sofort wieder der Nachweis.

**Grenzen.** Die VPN-Oberfläche erklärt in einfacher Sprache: Der Anbieter sieht den
Verkehr dieser Geräte wie bei jeder VPN-Nutzung; FamilienWölkchen verspricht nichts
über dessen Protokollierung. Geräte, die dieselbe Verbindung nutzen, teilen deren
Ausgangsadresse; der Wechsel nach zwei Stunden verteilt die Geräte, macht sie aber
nicht unverknüpfbar. Fallen alle Verbindungen aus, sind diese Geräte vom Internet
getrennt, nicht aber von den Diensten des Servers. Der Server selbst (Updates, Mail,
Zertifikate, Tor, DoH der normalen Geräte) nutzt die Anbieter nie; einzige Ausnahme
sind die Geschwindigkeitsmessungen oben.

**Anleitungen.** Die Anleitungen der VPN-Verwaltung erklären Schritt für Schritt, wie
man eine WireGuard-Konfiguration bei Mullvad VPN (Konfigurationsgenerator im Konto)
und bei IVPN (Schlüssel auf dem Server erzeugen, öffentlichen Schlüssel im
Kundenbereich hinterlegen, Konfiguration nach Vorlage zusammensetzen) erzeugt und
einfügt, mit Prüfdatum, und weisen darauf hin, dass der Server beim Anbieter als eines
der erlaubten Geräte zählt und Zusatzoptionen wie Kill Switch oder Multihop nicht
gewählt werden. Mehrere Verbindungen entstehen durch mehrere Konfigurationen (je
Server eine); jede zählt beim Anbieter als ein Gerät. Links zu den Anbietern sind
normale bewusst geklickte Links.

## 13. DNS-Filter, Resolver und Statistik

### 13.1 Gemeinsame Filterpolitik

Unverschlüsseltes UDP- und TCP-DNS im WireGuard-Tunnel wird zum eigenen Filter
geleitet; externe unverschlüsselte DNS-Ausweichwege innerhalb des Tunnels werden
abgefangen oder gesperrt. Der Dienst ist kein öffentlicher rekursiver Resolver.
Alle Peers verwenden dieselbe aktivierte Listenpolitik. Tor-Peers und
Anbieter-Peers verwenden denselben Filter, aber einen strikt getrennten
Ausgangspfad nach Abschnitt 14 beziehungsweise 12.5.

Verschlüsseltes DNS der Clients wird im normalen VPN-Modus durchgelassen und
nicht aufgebrochen. Daher kann es lokale Sperrlisten umgehen und wird nicht als
lokal gefilterte Anfrage gezählt. Auch direkte IP-Verbindungen können Filter
umgehen. Keine Zusage eines lückenlosen Jugend- oder Inhaltsfilters.

Standardquellen:

| ID | URL | Format/Prüfhinweis |
|---|---|---|
| L1 | https://raw.githubusercontent.com/StevenBlack/hosts/master/alternates/porn/hosts | Hosts; Sammelquellen und deren Lizenzen berücksichtigen |
| L2 | https://raw.githubusercontent.com/hagezi/dns-blocklists/main/adblock/multi.txt | Adblock/DNS; passende Semantik prüfen |
| L3 | https://adaway.org/hosts.txt | Hosts; Datenlizenz CC BY 3.0 berücksichtigen |
| L4 | https://nsfw.oisd.nl | DNS-/Adblockformat prüfen |
| L5 | https://small.oisd.nl | DNS-/Adblockformat prüfen |
| L6 | https://blocklistproject.github.io/Lists/porn.txt | Hosts-/Domainformat prüfen |
| L7 | https://blocklistproject.github.io/Lists/torrent.txt | Hosts-/Domainformat; Tracker- und Torrentseiten (Abschnitt 12.4) |
| L8 | https://blocklistproject.github.io/Lists/piracy.txt | Hosts-/Domainformat; Seiten für unerlaubt verbreitete Filme, Musik und Software |

Alle acht Quellen gehören zur Standardkonfiguration. Damit sperrt der
Standard neben Werbung und Schadseiten über L1, L4 und L6 auch Erwachseneninhalte,
über L7 Torrent-Tracker und -Seiten und über L8 Piraterie-Seiten, und zwar für alle
VPN-Geräte gleichermaßen;
README und VPN-Oberfläche sagen das ausdrücklich. Downloads werden
nicht allein wegen erfolgreichem HTTP-Abruf als inhaltlich aktuell dargestellt.
Der Betreiber kann jede Liste grafisch deaktivieren, entfernen oder ersetzen.
Kommt mit einer Version eine Standardliste hinzu, erhalten bestehende Instanzen sie
einmalig beim Update; hat der Betreiber sie danach entfernt, bleibt sie entfernt.
Lizenz und Nutzungsrechte müssen vor Weiterverteilung von Daten geprüft werden;
ein bloßer Bezug einer URL ist keine Lizenzbehauptung.

Listen täglich außerhalb des Update-/Backup-Konflikts aktualisieren, Standard
03:00 Uhr mit begrenzter zufälliger Verschiebung. Pro Quelle Timeout, maximale
komprimierte und entpackte Größe, erlaubte Formate, Redirectlimit und höchstens
zwei parallele Downloads. Zum Ausgangspunkt 64 MiB je Quelldownload und 256 MiB
gesamt entpackte Quellen. Die Standardlisten passen (Messung S0 mit L1 bis L6: zusammen 46,6 MB,
größte Liste 26,1 MB). Im RAM hält der Filter die normalisierten und deduplizierten
Regeln (S0: 1,38 Mio.) als kompakte unveränderliche Tabelle; gemessen 46–88 MiB,
Spitze beim Aufbau etwa 110 MiB. Mit Listenmasken (Abschnitt 13.3) und allen
acht Standardlisten gemessen: 1,73 Mio. Einträge, Tabelle 41 MiB, Spitze des
Neuaufbaus im Prüfprogramm etwa 155 MiB wie zuvor. Normalisierung verwirft Einträge für lokale Namen
wie `localhost`. Wächst der Bedarf über das Budget, Grenze mit Messung anpassen oder
Unterstützungsproblem offen ausweisen, nicht Daten abschneiden.

Nur HTTPS, keine Zertifikatsprüfung abschalten. Neue benutzerdefinierte URLs
gegen SSRF, lokale Adressräume, Metadatendienste und DNS-Rebinding absichern;
nach jedem Redirect erneut prüfen. Kein file://, kein Shellschema. Inhalt mit
gepflegtem Parser validieren, normalisieren und deduplizieren. Einen unerwartet
leeren/ungültigen Download nicht automatisch zum gültigen Ersatz erklären.
Alte gültige Fassung behalten, Fehler und Alter anzeigen. Neues Filterset erst
nach erfolgreicher Validierung atomar aktivieren; Änderung darf den Tor-Schutz nicht lockern.

Freigaben: Der Betreiber kann in der VPN-Oberfläche bis zu 200 Namen freigeben, die
samt Unternamen trotz Sperrlisten aufgelöst werden (Ausnahmeverfahren bei Fehlalarmen).

### 13.2 Resolver und Ausfallregeln

Standardreihenfolge:

| Rang | Resolver | Einsatz |
|---|---|---|
| 1 | https://dns.adguard-dns.com/dns-query | Primär |
| 2 | https://family.cloudflare-dns.com/dns-query | Ausweichserver, wenn Rang 1 nicht erreichbar ist |
| 3 | https://dns.quad9.net/dns-query | Letzter Notanker, nur wenn Rang 1 und Rang 2 beide nicht erreichbar sind |

Ein Resolver späteren Rangs wird nur gefragt, wenn alle früheren für diese Anfrage
nicht erreichbar sind; sobald ein früherer Rang wieder antwortet, geht der Verkehr
zu ihm zurück. Eine reguläre Upstream-Antwort einschließlich NXDOMAIN oder einer
Sperrantwort gilt als erreichbar und löst keinen Wechsel aus. Die VPN-Oberfläche
zeigt deutlich an, solange der Notanker auf Rang 3 Anfragen beantwortet. Bei
Ausfall aller drei: gültigen Cache benutzen, sonst SERVFAIL; kein unverschlüsselter
oder ungefilterter direkter Fallback.

Jeder konfigurierte Resolver wird auch ohne Clientverkehr alle fünf Minuten mit
einer festen, nicht nutzerbezogenen Testanfrage geprüft, damit der Ausfall eines
gerade unbenutzten Ausweichservers auffällt. Ist ein Resolver seit mehr als einer
Stunde ununterbrochen nicht erreichbar, erscheint ein Eintrag in der Fehlerübersicht
(Abschnitt 16.3) und der Betreiber wird benachrichtigt (Abschnitt 16.4). Wird der
Resolver wieder erreichbar, markiert die Fehlerübersicht den Eintrag als behoben.
Bei gewähltem Tor-Modus wird zusätzlich der Tor-Pfad des Filters alle fünf Minuten
geprüft, mit denselben Meldegrenzen.

TLS-Zertifikate vollständig prüfen, SNI korrekt setzen, Zieladressen begrenzen,
kein EDNS Client Subnet mit Clientinformationen senden. Resolverhostnamen müssen
ohne unverschlüsselten Bootstrap-Ausweg auflösbar sein: geprüfte Bootstrapadressen
mit gültiger TLS-Hostname-Prüfung beziehungsweise ein explizit sicherer gleichwertiger
Pfad sind erforderlich. Keine rekursive Abhängigkeit des DoH-Resolvers von sich selbst.
Änderung der Resolver über die VPN-Oberfläche; sichere Schemata und SSRF-Regeln gelten auch hier.

DNS-Anfragen von Tor-Geräten prüft der DNS-Filter zuerst gegen dieselben Sperrlisten
und Freigaben; erlaubte Anfragen löst Tor über seinen DNSPort auf (Abschnitt 14). Die
konfigurierten DoH-Resolver werden für Tor-Geräte nicht verwendet; die Prüfung des
Tor-Pfads ersetzt für sie die Resolverprüfung. Direkter DoH-Verkehr vom Host für
Tor-Anfragen wäre ein verbotener Ausweichweg. Kein ungeprüfter gemeinsamer
Egress-/Bootstrapkontext. Für Anbieter-Geräte gilt dasselbe mit dem DNS-Server des
Anbieters durch dessen Tunnel als einzigem Upstream (Abschnitt 12.5).

### 13.3 Definition der Kennzahlen

Die Verarbeitung liefert typisierte Zählerereignisse ohne Domain- oder Adressinhalt.
Es darf kein persistentes Querylog erst erzeugt und nachträglich für Statistik
ausgelesen werden. Nachgewiesen an dnsproxy v0.86.0 (S0): Der eigene
`RequestHandler` entscheidet vor `Proxy.Resolve` und damit vor dem Cache, Cache-Treffer
erkennt `DNSContext.QueryStatistics()` (`IsCached`). Bei jeder neuen Version wird das
erneut geprüft.

Pro Peer und insgesamt: gültige eingegangene lokale DNS-Anfragen, lokal durch
Blocklisten gesperrte Anfragen, Cacheantworten, erfolgreich weitergeleitete Anfragen
und Fehler. Die Entscheidung über lokale Sperre wird vor einer gewöhnlichen
Cacheantwort getroffen; veränderte Filter dürfen nicht durch alten Cache umgangen
werden. Lokal gesperrt wird mit definierter DNS-Antwort, Standard NXDOMAIN, nicht
als willkürlich verschwundenes Paket. Upstream-Sperren/NXDOMAIN nicht fälschlich
als lokale Blocklisttreffer zählen.

Sperrquote = lokal gesperrte gültige Anfragen / alle gültigen lokalen Anfragen.
Cachequote = aus Cache beantwortete erlaubte Anfragen / alle erlaubten Anfragen.
Bei Nenner null „noch keine Daten“ anzeigen. Wiederholte DNS-Anfragen sind echte
erneute Anfragen, keine Nutzeranzahl. Upstream-Versuche und erfolgreiche
Clientauflösungen getrennt zählen, damit Fallbackversuche nicht als zusätzliche
Clientanfragen erscheinen. Resolveranzeige: Erreichbarkeit, letzter Check,
konfigurierte Reihenfolge und weitergegebene Versuche der letzten 24 Stunden.
Listenanzeige: letzte erfolgreiche Aktualisierung, Alter, Zahl gültiger und
wirksamer deduplizierter Einträge, Format-/Lizenz-/Quelleninformationen.

Die Kennzahlentabelle führt zuerst „Alle Geräte“, danach die Geräte absteigend nach
Sperrquote der letzten 14 Tage (Gleichstand nach Name). Für „Alle Geräte“ zeigt die
Seite drei Linienschaubilder im Stil der Instanz (wie Abschnitt 15.4, ohne Skript
und Inline-Stile): Anfragen, gesperrte und aus dem Zwischenspeicher beantwortete
Anfragen je Stunde der letzten 48 Stunden und je Kalendertag (Europe/Berlin) der
letzten 14 Tage sowie Sperr- und Cachequote je Tag; Tage mit Nenner null bleiben
leer. Grundlage sind ausschließlich die gespeicherten Stundensummen.

**Wirkung der Listen.** Jeder Sperreintrag der Tabelle trägt eine 16-Bit-Maske der
aktiven Listen, die ihn enthalten (höchstens 16 Listen). Ein Eintrag unter einer
schon gesperrten Elterndomain entfällt nur, wenn deren Listen alle seine Listen
abdecken; so liefert jede gesperrte Anfrage die Menge der Listen, die sie gesperrt
hätten (Eintrag selbst oder eine Elterndomain), ohne Namen zu speichern. Die Tabelle
wächst dadurch mit den Standardlisten von etwa 30 auf 41 MiB; die Spitze beim
Neuaufbau blieb in der Messung unverändert. Je Liste zeigt die DNS-Seite in einer
Tabelle „Wirkung der Listen“: die Einträge nur in dieser Liste (Sperren, die keine
andere aktive Liste mit demselben Namen oder über eine Elterndomain abdeckt und keine
Ausnahme aufhebt; bei jedem Neuaufbau berechnet, nur im RAM), dazu für 24 Stunden
und 14 Tage die gesperrten Anfragen aller Geräte, an denen die Liste beteiligt war,
und davon die, die sie allein verantwortet. Ausnahmen der Listen und Freigaben des
Betreibers heben die Sperre auf und zählen für keine Liste. Gespeichert werden nur
Stundensummen je Liste (beteiligt, allein) über alle Geräte, ohne Schemawechsel in
der Einstellungstabelle des Filters, 14 Tage lang; Entfernen einer Liste löscht ihre
Summen.

DNS-Caches sind ausschließlich im RAM begrenzt; Ausgangswert 16 MiB pro
Ausgangskontext. Keine Persistenz von Domain-Ranglisten, Antworttexten, Query-
Zeitpunkten oder Client-Endpoint-IPs. Aggregatzähler periodisch, Standard 60 Sekunden,
transaktional schreiben; nach Absturz verlorene letzte Messminute sichtbar markieren.

## 14. Tor-Modus und geschlossene Ausfallpfade

Jeder Peer ist entweder normal oder tor. Zuweisung erfolgt anhand seiner
kryptografisch gebundenen internen Tunneladressen, nicht anhand eines vom Client
behaupteten HTTP-Headers. Tor-Peers werden vor allgemeinem NAT/Forwarding in einen
isolierten Verarbeitungspfad geleitet. Die Basispolitik ist verweigern.

Tor-Modus erlaubt nur TCP-Ströme über Tor und die nötige lokale DNS-Verarbeitung.
Allgemeines UDP, ICMP-Nutzverkehr und sonstige nicht unterstützte Protokolle
werden gesperrt. QUIC, Spiele, manche Sprach-/Videofunktionen und DoH über UDP
können deshalb ausfallen. Verschlüsseltes DNS über TCP ist weiterhin möglich,
aber ausschließlich durch Tor und kann lokale Filter umgehen.

DNS-Anfragen von Tor-Peers beantwortet der DNS-Filter mit eigenem Cache und denselben
Sperrlisten; sein einziger Upstream ist Tors DNSPort auf einer lokalen Adresse, ohne
Fallback und ohne Bootstrap über das Netz. Tor löst darüber nur A- und AAAA-Anfragen
auf; andere Typen wie MX, TXT oder HTTPS werden mit einem DNS-Fehler beantwortet und
als Fehler gezählt. Browser fallen dann auf A/AAAA zurück. Ist Tor gestoppt, antwortet
der Filter mit SERVFAIL (in S0 nachgewiesen).

Getrennt wird je Gerät gegenüber den Betreibern von Tor-Exits; die übrigen Geräte
derselben Instanz gelten nicht als Gegner. Ein einziger Tor-Prozess genügt dafür,
ein eigener Prozess je Gerät brächte nur eigene Einstiegsknoten, die ohnehin nur
die Adresse des Servers sehen. Die TCP-Ströme jedes Tor-Peers laufen über eigene
Circuits (`IsolateClientAddr` am TransPort, Isolation nach Tunneladresse). Auch
DNS ist je Gerät getrennt: Der DNS-Filter fragt Tors DNSPort (`IsolateClientAddr`)
für jedes Gerät von einer eigenen Loopback-Absenderadresse aus (`127.53.x.y` aus
dem Index der Tunneladresse; IPv4 und IPv6 desselben Geräts ergeben dieselbe
Adresse), die Prüfanfrage des Tor-Pfads von `127.0.0.1`. Eine Anfrage ohne
Gerätezuordnung geht nie an Tor. Ein Exit sieht so auf einem Circuit nur Namen
eines einzigen Geräts. Der Cache des Tor-Lauschers bleibt gemeinsam: Er kann
anderen Geräten derselben Instanz verraten, dass ein Name kürzlich gefragt wurde,
schützt aber vor zusätzlichen Anfragen an Exits. Eine Trennung nach Zieladresse
innerhalb eines Geräts (`IsolateDestAddr`) gibt es nicht. Die Anleitungen erklären das.

Direktes Forwarding von Tor-Peer-Adressen auf das öffentliche Interface ist für
IPv4 und IPv6 verboten. Nur der isolierte Tor-Prozess darf seine notwendigen
Verbindungen zu Tor-Knoten herstellen; ein Resolver oder transparenter Proxy darf
nicht dieselbe allgemeine Egress-Ausnahme erben. Namespace-/UID- und Routing-
Regeln müssen das beweisbar erzwingen. Ein zentrales breites established,related-
Accept vor der Tor-Peer-Prüfung ist unzulässig.

Bei Tor-Ausfall, leerem Bootstrap, SOCKS-/TransPort-Fehler, Regelreload, Peerwechsel,
Hostboot und Wiederherstellung bleibt die Verweigerung aktiv. Ein Moduswechsel
normal→tor sperrt zuerst den Peer, entfernt dessen bestehende direkte Conntrack-
Einträge, installiert/verifiziert den neuen Pfad und gibt dann frei. Umgekehrt
ebenso atomar. Bei Fehler bleibt der Peer gesperrt. Eine fehlerhafte Resolverantwort
oder ein Timeout darf nie zu normalem direkten Internetverkehr führen.

Tests müssen auf dem äußeren Interface tatsächlichen Verkehr beobachten, auch
bei absichtlich gestopptem Tor und manipuliertem Routing. Ein bestandener HTTP-
„Welche IP habe ich?“-Test allein beweist keinen Killswitch. Erforderlich sind
separate DNS-, IPv6-, UDP-, bestehende-Verbindungs-, Neustart- und Ausfalltests.
Temporäre Testcaptures nur in isolierter Testumgebung, keine Produktivfunktion.

## 15. Mailserver

FamilienWölkchen betreibt einen eigenen Mailserver für die konfigurierten
Maildomains. Mails an Aliase werden auf dem Server in Postfächern gespeichert und
per IMAP abgerufen; versendet wird über Submission mit Anmeldung. Es gibt keine
Weiterleitung an externe Postfächer, kein Webmail und kein POP3.

### 15.1 Domains, Aliase und Eingangsregeln

mail.domain.tld zeigt nach eigener Anmeldung die Domains, Aliase, Postfächer und
verständlichen Status. Je Domain DNS-Anleitung mit konkreten Sollwerten für MX
(auf mail.HAUPTDOMAIN), SPF, DKIM und DMARC; passende Hinweise zu PTR/HELO sowie
sicheren TLS-Einstellungen. DNS-Status pro Eintrag und letzter Prüftermin. Eine
erreichbare Webseite allein bedeutet nicht, dass Mailzustellung funktioniert.
Der Knopf „DNS jetzt prüfen“ leert vor der Prüfung im lokalen Resolver den Cache
der Domain samt ihrer Unternamen und alle negativen Antworten (Abschnitt 6.1). Die
Broker-Operation darf nur der Maildienst aufrufen, und er ruft sie nur für
eingetragene Domains auf; der Broker selbst kennt die Domainliste nicht und lehnt
alles ab, was keine Maildomain sein kann (keine gültige Domain, nur ein Label,
lokale oder reservierte Zonen wie `localhost`, `.local`, `.arpa`, `.onion`). So erkennt der Server gerade geänderte Einträge sofort, auch wenn
er vorher eine ältere oder negative Antwort zwischengespeichert hatte. Automatische
Prüfungen nutzen den normalen Cache. Die Prüfung ist so streng wie die Empfänger:
Ein SPF-Eintrag muss genau mit `v=spf1` beginnen, ein DMARC-Eintrag genau mit
`v=DMARC1;` (RFC 7489: Leerraum nur um das Gleichheitszeichen). Ein Leerzeichen oder
Zeichen davor ist ein häufiger Abschreibfehler; Empfänger verwerfen den Eintrag dann,
also gilt er als falsch, mit genau diesem Hinweis.

Die Anleitung weist darauf hin, Einträge erst einzutragen und dann auszuprobieren:
Ein vorher abgefragter, noch nicht vorhandener Name bleibt in Router und
Anbieter-Resolver als „gibt es nicht“ gespeichert, bei Netcup (SOA-Minimum 86400)
bis zu einen Tag. Das README nennt die Abhilfe (Router neu starten, vorübergehend
einen öffentlichen DNS-Server eintragen oder warten).

Vor Aktivierung einer weiteren Domain Domainkontrolle über einen zufälligen
TXT-Nachweis oder ein gleichwertiges standardkonformes Verfahren prüfen.
Unverifizierte Domains sind kein offenes Relay. Nur explizit verifizierte und
aktivierte Domains sowie die internen Adressen unter mail.HAUPTDOMAIN werden als
Empfänger akzeptiert. Eine Domain nimmt Mails erst an, wenn ihre MX-, SPF-, DKIM-
und DMARC-Prüfung besteht und Port 25 in beiden Richtungen nachgewiesen ist.
Internationalisierte Domains korrekt per gepflegter IDNA-Bibliothek behandeln.
SMTPUTF8-/EAI-Unterstützung ist vor Freigabe konkret nachzuweisen; keine still
beschädigten Unicodeadressen.

Die Hauptdomain der Instanz wird bei der Installation automatisch als Maildomain
angelegt. Ihre Domainkontrolle gilt durch die bestandene Vorprüfung (Abschnitt 9.2)
als nachgewiesen; ein zusätzlicher TXT-Nachweis ist nicht nötig. Bis ihre DNS-Prüfung
besteht und Port 25 nachgewiesen ist, zeigt die Oberfläche den Status
„Einrichtung offen“ mit konkreten DNS-Sollwerten. Die Hauptdomain kann nicht
entfernt werden. Der Betreiber kann ihre Aliase sperren und die Annahme für die
Hauptdomain deaktivieren; dann werden Mails an nicht reservierte Adressen der
Hauptdomain während SMTP permanent abgelehnt.

Die Installation setzt keinen MX-Eintrag der Hauptdomain voraus und ändert keine
bestehenden Maileinträge. Zeigt der MX der Hauptdomain auf einen anderen Mailserver,
etwa weil dort schon Postfächer bestehen, bleibt die Hauptdomain im Status
„nicht aktiv: MX zeigt auf einen anderen Server“; die Oberfläche erklärt, dass eine
Umstellung die bestehende Mailzustellung beendet.

Port-25-Nachweis: Die ausgehende Richtung belegen Verbindungstests ohne Mailversand
nach Abschnitt 9.2, wiederholt im täglichen Selbsttest und per Prüfknopf. Für die
eingehende Richtung bietet die Mailoberfläche den Knopf „Eingehende Erreichbarkeit
prüfen“: Er zeigt eine zufällige, 30 Minuten gültige Prüfadresse unter
mail.HAUPTDOMAIN, an die der Betreiber bewusst eine Mail aus einem fremden Postfach
sendet. Angenommen wird nur diese Prüfadresse; der Inhalt wird nicht gespeichert und
sofort verworfen, gespeichert wird nur das Ergebnis. Solange ein Nachweis fehlt,
werden eingehende Mails an andere Adressen während SMTP vorübergehend abgelehnt und
Submission nimmt keine Mails nach außen an; IMAP und die lokale Zustellung von
Benachrichtigungen (Abschnitt 16.4) funktionieren weiter. Adminpanel und
Mailoberfläche zeigen den Status, solange eine Richtung offen ist, die letzte
ausgehende Prüfung scheiterte oder eine Prüfadresse gilt; sind beide Richtungen
grün, entfällt die Port-25-Karte und die Prüfknöpfe bleiben eingeklappt erreichbar.
Der Nachweis gehört zur IPv4-Adresse des Servers: Eine Sicherung bringt ihn mit, und er
gilt nach einer Neuinstallation unter derselben Adresse weiter. Unter einer anderen
Adresse zählt nur, was der neue Server selbst nachgewiesen hat.

Für jede Maildomain einschließlich der Hauptdomain sind postmaster@ und abuse@
reserviert. Sie werden immer im Sammelpostfach zugestellt, können nicht gesperrt
werden, erhalten kein eigenes Postfach und erscheinen nicht als Catchall-Alias.

Die Kontaktadressen der Lernspiele `1x1@HAUPTDOMAIN` und `erdkundig@HAUPTDOMAIN`
(Abschnitt 10.5) legt der Maildienst einmal an, wenn er nach Installation oder
Update (ab v1.8) startet; das merkt er sich in seinem Bestand. Danach sind sie
gewöhnliche Aliase ins Sammelpostfach (Herkunft „manuell“): Der Betreiber kann sie
sperren, unbenutzt löschen oder ihnen ein eigenes Postfach geben, und ein späterer
Start legt sie nicht erneut an. Die Domainseite der Mailverwaltung hebt sie deutlich
hervor („Kontakt der Lernspiele“) und erklärt, dass Spiele und Codezettel sie nennen,
dass Absender auch Kinder sein können und dass eine Sperre Anfragen stillschweigend
verwirft.

Catchall ist je Domain abschaltbar, Standard an. Bei aktivem Catchall legt das
erste akzeptierte Vorkommen eines neuen Alias automatisch einen Eintrag an. Bei
abgeschaltetem Catchall werden nur angelegte Aliase und die reservierten Adressen
angenommen; Mails an unbekannte Adressen werden während SMTP permanent abgelehnt.
Aliase lassen sich in der Mailoberfläche jederzeit manuell anlegen, unabhängig vom
Catchall-Status; beim Versand aus dem Sammelpostfach entstehen sie zusätzlich
automatisch (Abschnitt 15.3). Nie benutzte Aliase ohne angenommene oder versendete
Mail lassen sich löschen; benutzte Aliase werden gesperrt, nicht gelöscht.
Aliasnormalisierung folgt der dokumentierten Domainpolitik; keine pauschale
Gmail-artige Entfernung von Punkten oder Plus-Anteilen. Interne Adressen
(Prüfadresse, Absender der Benachrichtigungen, Anmeldename des Sammelpostfachs)
liegen ausschließlich unter mail.HAUPTDOMAIN. Dadurch bleibt der Adressraum der
Hauptdomain vollständig für Aliase verfügbar und interne Adressen können nicht mit
Catchall kollidieren. mail.HAUPTDOMAIN ist selbst keine Aliasdomain und nimmt von
außen nur die Prüfadresse an.

Gesperrte Aliase nehmen zukünftige Nachrichten nach außen ohne Sperrfehlermeldung
an und verwerfen deren Zustellung still. Nicht erst nach Annahme einen Bounce
versenden. Andere berechtigte Empfänger derselben SMTP-Nachricht müssen weiter
beliefert werden: kein globales DISCARD, das auch erlaubte Empfänger entfernt. Ein
gesperrter Alias ist auch als Absender gesperrt. Sperre ist nicht dasselbe wie
Domainentfernung. Technische Überlast, volles Kontingent oder TLS-Fehler dürfen
anders als eine absichtliche Aliassperre sichtbar zurückgewiesen werden.

### 15.2 Sammelpostfach, Alias-Postfächer und Zugangsdaten

Es gibt genau ein Sammelpostfach für alle Maildomains. Es empfängt alle Mails an
Aliase aller Domains, die kein eigenes Postfach haben, einschließlich postmaster@,
abuse@ und neuer Catchall-Adressen, sowie die Benachrichtigungen des Servers
(Abschnitt 16.4). Es wird bei der Installation angelegt und kann nicht entfernt
werden. Sein Anmeldename ist eine feste interne Adresse unter mail.HAUPTDOMAIN.

Für einzelne Aliase kann der Betreiber in der Mailoberfläche ein eigenes
Alias-Postfach anlegen. Ein Alias-Postfach gehört zu genau einem Alias; mehrere
Aliase je Postfach sind nicht möglich, und ein Alias hat höchstens ein Postfach.
Mails an diesen Alias werden ausschließlich in seinem Postfach zugestellt, nicht im
Sammelpostfach. Sein Anmeldename ist die Aliasadresse. Wird ein Alias-Postfach
entfernt, verlangt die Oberfläche eine frische Bestätigung (Abschnitt 7.4), nennt
die Zahl der gespeicherten Mails und empfiehlt vorher eine Sicherung; danach
werden seine Mails gelöscht und neue Mails an den Alias wieder im Sammelpostfach
zugestellt.

Zugangsdaten für IMAP und Submission erzeugt ausschließlich der Server: ein
zufälliges Passwort mit mindestens 32 Zeichen aus einem kryptografisch sicheren
Zufallsgenerator, einmalig in der Mailoberfläche angezeigt. Nutzer wählen keine
eigenen Postfachpasswörter. „Zugangsdaten neu erzeugen“ verlangt eine frische
Bestätigung, ersetzt das alte Passwort atomar und beendet bestehende IMAP- und
Submissionsitzungen dieses Postfachs. Wer die Mailverwaltung bedient, kann damit
jedes Postfach lesen (Befund F-05). Deshalb zieht maild selbst eine Grenze, die die
Mailverwaltung weder umgehen noch unterdrücken kann: Höchstens fünf Zugänge
bestehender Postfächer entstehen in 24 Stunden neu (das Erneuern eines
Testadressen-Blocks zählt als einer, Erstzugänge neuer Postfächer zählen nicht), und
jeden meldet maild vorher über den Broker als Sicherheitsereignis
`MAIL_ZUGANG_NEU` (Warnmail an den Betreiber); geht die Meldung nicht durch,
entsteht kein Zugang. Ein abgelehnter sechster meldet `MAIL_ZUGANG_GRENZE`. Ein
einzelner Abgriff bleibt möglich, fällt aber auf, und der echte Nutzer merkt ihn,
weil sein altes Passwort nicht mehr gilt. Gespeichert wird nur ein Prüfwert mit
Dovecots ARGON2ID in den Standardwerten (64 MiB, drei Durchläufe). In S0 gemessen:
etwa 64 ms je Anmeldung; Dovecot 2.4 rechnet seriell im auth-Prozess, der
zusätzliche Speicher bleibt dadurch auch bei vielen gleichzeitigen Anmeldungen bei
etwa 64 MiB. S8 bestätigt das mit der Anmeldehäufigkeit echter Mailprogramme. Weil IMAP
und SMTP keinen zweiten Faktor kennen, gibt es für Postfächer kein TOTP; der
Schutz beruht auf der hohen Passwortentropie, TLS ab Verbindungsbeginn, der
Ratenbegrenzung (Abschnitt 7.5) und der Versandgrenze. Die Mailoberfläche selbst
bleibt mit Passwort und TOTP geschützt.

IMAP ist nur auf Port 993 mit TLS ab Verbindungsbeginn erreichbar, Submission nur
auf Port 465 mit TLS ab Verbindungsbeginn (RFC 8314). Kein IMAP auf Port 143, kein
POP3 und keine Anmeldung ohne TLS. Die Mailoberfläche zeigt je Postfach die
Einstellungen für Mailprogramme (Server, Ports, Anmeldename) verständlich an.

**Einrichtung in Mailprogrammen.** Thunderbird soll jedes Postfach allein aus
Adresse und Passwort einrichten können. Dafür liefert der Server eine statische
Autoconfig-Datei (Mozilla-Format `config-v1.1.xml`: IMAP mail.HAUPTDOMAIN:993 mit
SSL/TLS, SMTP mail.HAUPTDOMAIN:465 mit SSL/TLS, normales Passwort, Anmeldename ist
die vollständige Adresse) unter
`https://HAUPTDOMAIN/.well-known/autoconfig/mail/config-v1.1.xml` und für jede weitere
aktive Maildomain unter `https://autoconfig.DOMAIN/mail/config-v1.1.xml`. Die
DNS-Anleitung jeder weiteren Domain nennt dafür den optionalen Eintrag
`autoconfig.DOMAIN` (CNAME auf mail.HAUPTDOMAIN, ersatzweise A/AAAA); ein Zertifikat
dafür wird erst ausgestellt, wenn der Eintrag nachweislich auf den Server zeigt, und
nur über TLS-ALPN-01 (Abschnitt 6). Für die Hauptdomain findet Thunderbird den Server
zusätzlich über seine Namensprobe von mail.HAUPTDOMAIN. Die Antwort ist für alle
Adressen gleich; der mitgesendete Abfrageparameter `emailaddress` wird weder
ausgewertet noch protokolliert (Abschnitt 8.2). Fehlt der Eintrag oder scheitert die
automatische Einrichtung, gilt die manuelle Anleitung: README und die Seite mit den
Maileinstellungen jedes Postfachs erklären Schritt für Schritt die manuelle
Einrichtung in Thunderbird („Manuell einrichten“: Posteingangsserver IMAP,
mail.HAUPTDOMAIN, Port 993, SSL/TLS, Passwort normal; Postausgangsserver SMTP,
mail.HAUPTDOMAIN, Port 465, SSL/TLS, Passwort normal; Benutzername jeweils die
vollständige Adresse) und dieselben Werte allgemein für andere Mailprogramme. S8 weist
die automatische Einrichtung mit dem aktuellen Thunderbird-ESR für die Hauptdomain
und eine weitere Domain nach.

Je Postfach gilt ein Speicherkontingent, Standard 1 GB, und eine Versandgrenze,
Standard 50 Mails je Kalendertag (Europe/Berlin). Der Betreiber kann beide Werte je
Postfach in der Mailoberfläche ändern. Die Summe aller Kontingente wird gegen den
Plattenplan geprüft (Abschnitt 20.1); eine Änderung, die nicht passt, wird mit
Erklärung abgelehnt. Ist ein Kontingent erschöpft, werden neue Mails für dieses
Postfach während SMTP vorübergehend abgelehnt und IMAP-Schreibzugriffe mit
verständlicher Meldung verweigert; nie annehmen und später verwerfen. Ab 90 Prozent
Belegung zeigt die Mailoberfläche einen Hinweis, und das Ereignis `MAIL_KONTINGENT`
erscheint im Adminbereich.

**Warnmails.** Der Maildienst prüft die Belegung drei Minuten nach seinem Start und
danach stündlich. Jedes Postfach außer dem Sammelpostfach, auch Postfächer von
Testadressen, bekommt ab 08:00 Uhr (Europe/Berlin) eine Warnmail an sich selbst:
bei mehr als 50 Prozent Belegung höchstens einmal je Kalendermonat, ab 90 Prozent
höchstens einmal je Kalendertag. Absender ist „FamilienWölkchen“ `<benachrichtigung@mail.HAUPTDOMAIN>` wie bei den Benachrichtigungen (16.4), Betreff
„Dein Postfach ist zu N Prozent belegt“ beziehungsweise ab 90 Prozent „Dein Postfach
ist fast voll (N Prozent belegt)“. Der Text nennt Adresse, Belegung, Zahl der
gespeicherten Mails und Obergrenze, erklärt, was bei vollem Postfach geschieht
(vorübergehende Ablehnung, Rücksendung an den Absender nach einigen Tagen, keine
Ablage von Gesendetem und Entwürfen, nichts wird gelöscht) und wie man Platz schafft
(große Mails löschen, Papierkorb leeren, um mehr Speicher bitten). Zugestellt wird über
LMTP. Lehnt Dovecot wegen des Kontingents ab, legt der Broker (Operation
`mail.warnung.ablegen`, nur vom Maildienst) genau diese Warnmail als `fw-vmail` direkt
im Maildir ab. Der Maildienst nennt dabei nur Postfach und Obergrenze; Belegung und
Text bestimmt der Broker selbst, höchstens einmal je Tag und Postfach. Nur sie darf
das Kontingent überschreiten. Der Tag der letzten Warnung steht je Postfach in den
Einstellungen des Maildienstes; Einträge entfernter Postfächer werden gelöscht.

**Empfangsvermerk.** Jede Mail, die über einen Alias ins Sammelpostfach gelangt,
erhält bei der Zustellung über der eigentlichen Nachricht einen kurzen
Klartext-Vermerk: „Am 07.12.2026 um 14:32 Uhr über die Adresse alias@domain
empfangen“ (Datum und Uhrzeit der Zustellung in Europe/Berlin; mehrere Aliase
derselben Mail: „über die Adressen a@x und b@y“). Dafür packt ein eigener
LMTP-Zustellschritt zwischen Postfix und Dovecot (etablierte Bibliothek, Abschnitt
3.4) die Nachricht in `multipart/mixed`: zuerst ein `text/plain`-Teil mit dem
Vermerk, danach die ursprüngliche Nachricht mit ihren Inhaltsköpfen als
unveränderter Teil; die übrigen Kopfzeilen bleiben oben. Zusätzlich steht der
Vermerk in der Kopfzeile `X-FamilienWoelkchen-Empfangen`. Nur Zustellungen ins
Sammelpostfach laufen über diesen Schritt (eigener Postfix-Transport für dieses
Postfach); Alias-Postfächer erhalten Mails unverändert. Die Aliasadresse stammt aus
dem ursprünglichen Empfänger, den Postfix je Empfänger übergibt (ORCPT); daher nennt
der Vermerk nie Adressen anderer Empfänger derselben Mail. Der Maildienst übernimmt
diese Adresse nur, wenn sie nach seiner eigenen Aliastabelle im Sammelpostfach
landet. Port 25 nimmt keine DSN-Parameter an (RFC 3461), damit fremde Absender den
ursprünglichen Empfänger nicht vorgeben können; sie können damit auch keine
Zustellbestätigung anfordern. Signierte oder
verschlüsselte Nachrichten (`multipart/signed`, `multipart/encrypted`,
`application/pkcs7-mime`) bleiben im Inhalt unverändert und erhalten nur die
Kopfzeile, damit Mailprogramme Signatur und Verschlüsselung weiter prüfen können.
Mails ohne Aliasbezug, etwa Benachrichtigungen des Servers an das Sammelpostfach
selbst, erhalten keinen Vermerk. Der Server prüft DKIM vorher beim Empfang; ein
Mailprogramm, das DKIM selbst nachprüft, sieht vermerkte Mails als verändert. Ist
der Zustellschritt nicht verfügbar, hält Postfix die Mails in der Warteschlange und
stellt sie später zu; Antworten von Dovecot wie eine Kontingentablehnung reicht der
Schritt unverändert weiter.

Der Server legt in jedem Postfach nur den Posteingang und die üblichen
Sonderordner für Gesendet, Entwürfe und Papierkorb an; es gibt keinen Spamordner
und keine serverseitige Sortierung. Gespeicherte Mails bleiben, bis der Nutzer sie
löscht; der Server löscht keine Mails automatisch, auch nicht zur Platzgewinnung.
Mails werden wie Nextcloud-Dateien durch Härtung geschützt, nicht zusätzlich ruhend
verschlüsselt; wer den Server kontrolliert, kann sie lesen (Abschnitt 3.2).
README und Mailoberfläche erklären das.

### 15.3 Versand und Absenderkorrektur

Submission nimmt Mails nur nach erfolgreicher Anmeldung an. Envelope-Sender und
sichtbarer From müssen dieselbe einzelne Adresse sein, und diese muss für das
angemeldete Postfach zulässig sein:

- Ein Alias-Postfach sendet ausschließlich als sein Alias.
- Das Sammelpostfach sendet als jeder nicht gesperrte Alias einer aktiven Domain,
  der kein eigenes Postfach hat, einschließlich postmaster@ und abuse@. Verwendet es
  eine Adresse einer aktiven Domain, die noch nicht als Alias existiert, wird der
  Alias beim Versand automatisch angelegt; dabei gelten die Aliasgrenzen aus
  Abschnitt 15.4, auch bei abgeschaltetem Catchall.
- Adressen fremder Domains, interner Adressen unter mail.HAUPTDOMAIN und Aliase mit
  eigenem Postfach sind für das Sammelpostfach keine zulässigen Absender.

Unzulässige Absender werden während der Submission mit verständlicher Meldung
abgelehnt; es gibt keine offene Weiterleitung und keine Absenderwahl ohne Anmeldung.

Absenderkorrektur: Für das Sammelpostfach legt der Betreiber einen Standardabsender
fest, einen seiner Aliase, den er in seinen Mailprogrammen als Absender einträgt.
Bei jeder Zustellung in das Sammelpostfach speichert der Server einen Prüfwert der
Message-ID der Mail (mit einem eigenen geheimen Schlüssel gebildet) und den Alias,
an den sie zugestellt wurde. Sendet das Sammelpostfach eine Mail mit dem
Standardabsender, deren In-Reply-To (ersatzweise der letzte Eintrag in References)
genau einer gespeicherten Zuordnung entspricht, setzt der Server Envelope-Sender und
From auf diesen Alias, sofern er weiterhin ein zulässiger Absender ist. Bei
fehlender, abgelaufener oder mehrdeutiger Zuordnung bleibt der Standardabsender.
Ein bewusst gewählter anderer zulässiger Alias, etwa über eine Identität im
Mailprogramm, wird nie verändert. Sender-Header und eventuell vorhandene fremde
Signaturen werden entfernt; die eigene DKIM-Signatur wird erst nach der Korrektur
erzeugt. Die Zuordnung gilt 90 mal 24 Stunden ab Zustellung (UTC) und wird danach
spätestens im nächsten stündlichen Bereinigungslauf entfernt; eine Antwort
verlängert sie nicht. Die Absenderkorrektur ist eine eng begrenzte
Postfix-Integration (Milter) mit fester Regel, keine allgemeine Umschreibung.

Datenschutz beim Versand: Die eigene Received-Zeile mit der Client-Adresse des
Mailprogramms und vergleichbare Trace- oder Client-Header werden vor dem Versand
entfernt. Der Server signiert ausgehende Mails mit DKIM der jeweiligen
Absenderdomain; SPF und DMARC werden für alle aktiven Domains passend vorgegeben.

Je Postfach gibt es zwei Versandgrenzen pro Kalendertag. Die Versandgrenze, die der
Admin einstellt, gilt nur für Nachrichten an Empfänger außerhalb des Servers. Für
Nachrichten ausschließlich an Adressen dieses Servers (alle aktiven Domains und
interne Adressen unter mail.HAUPTDOMAIN) gilt eine eigene Grenze, immer das
Dreifache der eingestellten. Jede angenommene Nachricht zählt einmal, unabhängig von
der Empfängerzahl (höchstens 20 Empfänger je Nachricht, Abschnitt 7.5); eine
gemischte Nachricht mit Empfängern innerhalb und außerhalb zählt einmal und nur nach
außen. Ist die Grenze nach außen erreicht, lehnt Submission Empfänger außerhalb des
Servers bis zum nächsten Kalendertag vorübergehend mit verständlicher Meldung ab,
Nachrichten an Adressen dieses Servers gehen bis zu ihrer eigenen Grenze weiter; ist
auch diese erreicht, lehnt Submission alle Nachrichten ab. Mailoberfläche und
Benachrichtigung (Abschnitt 16.4) melden das.

### 15.4 Aliasübersicht, Zähler und Grenzen

Je Domain: Erstellung, Status und summierte angenommene und versendete Mails.
Aliasliste mit Aliasadresse, Herkunft (Catchall, manuell, beim Versand), Erstellung,
letzter angenommener Mail, Zahl angenommener und versendeter Mails, Sperrstatus und
Postfach (Sammelpostfach oder eigenes). Absteigend nach letzter Mail, danach stabil
nach Alias. Je Postfach: Belegung, Kontingent, beide Versandgrenzen und die heutigen
Versandzahlen nach außen und innerhalb des Servers. Keine Betreff-/Message-ID-/Absender- oder Empfängerhistorie in dieser
Übersicht und kein zusätzliches Mailarchiv außer den Postfächern selbst.

Die Domainliste und jede andere Aufzählung der Domains (Auswahlfelder, Legenden und
Zahlentabellen der Schaubilder) führt die Hauptdomain zuerst und danach die übrigen
Domains alphabetisch nach ihrer angezeigten Unicode-Form, mit deutscher Sortierung
ohne Unterschied von Groß- und Kleinschreibung und Akzenten (ä wie a, ß wie ss), bei
Gleichstand nach der ASCII-Form; die ACE-Form (`xn--…`) bestimmt die Reihenfolge nicht.

Die Mailoberfläche zeigt zwei Linienschaubilder über die letzten 12 Kalendermonate
(Europe/Berlin, der laufende Monat zuletzt, jeder Monat an der Achse beschriftet):
angenommene und versendete Mails, je mit
einer breiten Linie für den ganzen Server und einer farbigen Linie je bestehender
Domain, mit Legende und den Zahlen als aufklappbarer Tabelle. Farben und Schrift
folgen dem gewählten Erscheinungsbild (Abschnitt 10.1); das SVG entsteht auf dem
Server, ohne Skript und ohne Inline-Stile. Grundlage sind Monatssummen, die mit den
Aliaszählern gebucht und 12 Monate aufbewahrt werden (ältere fallen beim nächsten
Buchen weg); sie liegen in der bestehenden
Zählertabelle, damit ein Rückrollen auf die Vorversion möglich bleibt. Monate vor
Version 1.9 haben keine Summen.

Angenommen bedeutet abschließend in ein Postfach zugestellt. Versendet bedeutet
abschließende Annahme durch die zuständige Gegenstelle, nicht bloße Aufnahme in die
lokale Warteschlange. Beides liest die vorangestellte Auswertung (Abschnitt 8.2)
flüchtig aus den Postfix-Zustellzeilen (`status=sent` über LMTP bzw. an die
Gegenstelle); `maillog_file` auf eine Pipe ist ausgeschlossen, weil Postfix dann ohne
Leser blockiert (S0). Versuche und Retries erhöhen die Erfolgssumme nicht mehrfach.
Es ist kein Exactly-once-Mailtransport versprechbar: Geht eine entfernte finale
SMTP-Bestätigung verloren, kann ein Wiederholungsversuch eine doppelte Zustellung
erzeugen. Lokale Zähler und Jobabwicklung werden dennoch transaktional und idempotent gestaltet.

Ausgangsgrenzen: 1.000 Aliase pro Domain, 20 neue Aliase pro Domain und Tag (über
Catchall und Versand zusammen), 25 MiB Nachrichtengröße, höchstens 20 Empfänger pro
Nachricht und ein 512-MiB-Gesamtbudget für die Warteschlange. Für den kleinen
erwarteten Betrieb kalibrieren und grafisch anzeigen. Ist die Grenze für neue
Aliase erreicht, werden Mails an noch unbekannte Adressen während SMTP
vorübergehend abgelehnt und Submission lehnt den Versand von neuen Adressen ab;
bestehende Aliase laufen weiter; Mailoberfläche und Benachrichtigung melden das.
Bei erschöpftem Ressourcenbudget neue nicht verarbeitbare Nachrichten während SMTP
vor endgültiger Annahme temporär ablehnen; nicht ungesehen annehmen und später
wegen voller Platte verlieren.

### 15.5 TLS, Warteschlange und Speicherung

Eingehend auf Port 25 vor STARTTLS nur die nötige Protokollaushandlung, keine
Annahme von Mailinhalten. Ausgehend stellt der Server bevorzugt über IPv4 zu und
nutzt IPv6 nur für Ziele ohne IPv4-Adresse, weil große Empfänger an IPv6-Absender
strengere Anforderungen stellen; eingehend sind IPv4 und IPv6 gleichwertig.
Ausgehend ist Verschlüsselung immer Pflicht; keine
Notzustellung im Klartext. Mit Zertifikats- und Namensprüfung wird an jede
Empfängerdomain zugestellt, die DANE (über den validierenden lokalen Resolver,
Abschnitt 6.1) oder MTA-STS veröffentlicht; schlägt diese Prüfung fehl, wird nicht
zugestellt. An übrige Ziele wird verschlüsselt ohne Zertifikatsprüfung zugestellt;
das schützt gegen passives Mitlesen, nicht gegen aktive Umleitung, und wird in
Mailoberfläche und README erklärt. Ist bei einem Empfänger keine Verschlüsselung
möglich, wird die Mail nicht zugestellt und der Absender erhält eine
standardkonforme Nichtzustellnachricht in sein Postfach. Statusanzeigen
unterscheiden „verschlüsselt und geprüft“ von „nur verschlüsselt“.

Postfix führt SMTP, Submission und TLS aus, Dovecot IMAP, die Zustellung in die
Postfächer (LMTP über Unix-Socket) und die Anmeldeprüfung für Postfix; gepflegte
Bibliotheken oder Dienste übernehmen MIME, DKIM, SPF und DMARC. Keine eigenen
SMTP-/IMAP-Server, Parser oder Kryptoverfahren. Die Zertifikate für mail.HAUPTDOMAIN
stammen aus derselben automatischen Ausstellung wie die Webzertifikate und werden
über einen eng begrenzten Adapter an Postfix und Dovecot übergeben. Postfix bevorzugt in
beide Richtungen den hybriden Schlüsseltausch X25519MLKEM768 (Abschnitt 6.3).

Queue und Postfächer mit engen Dateirechten und eigenen Speichergrenzen; Zugriff
nur für Mailverarbeitung, Postfachdienst und den notwendigen privilegierten
Sicherungsweg. Nach Zustellung Inhalt und nicht mehr benötigte Einzelzustelldaten
sofort aus der Queue entfernen. Bei temporärer Unzustellbarkeit begrenzte
Wiederholungen mit Backoff, maximal 48 Stunden. Danach standardkonforme
Nichtzustellbehandlung an das sendende eigene Postfach; Backscatter an ungeprüfte
gefälschte externe Absender wird vermieden, weil unzulässige eingehende Mails
während SMTP abgelehnt werden. Keine endlosen Fehlerschleifen oder Speicherverlängerung.

Über die Postfächer hinaus bleiben nur Domain-/Alias-/Postfachsummen, die
Absenderzuordnung aus Abschnitt 15.3 und die in der Datenmatrix erlaubten kurzen
technischen Koordinationsdaten. Normalbetrieb mit MTA-/IMAP-Logs darf nicht
versehentlich Absender, Empfänger, Anmeldungen oder IP-Adressen dauerhaft speichern;
Dovecot-Funktionen, die letzte Anmeldungen oder Client-Adressen speichern, bleiben
abgeschaltet.

### 15.6 Basisprüfung gegen Spam

Eingehende Mails werden vor endgültiger Annahme während SMTP geprüft. Schlägt eine
Prüfung an, wird die Mail abgelehnt; alle übrigen Mails werden in den Posteingang
zugestellt. Es gibt keine Einsortierung in Spamordner und keine Markierung als
Ersatz für die Ablehnung.

- Postfix-eigene Protokollprüfungen: gültiges HELO/EHLO-Format, keine Befehle vor
  der Begrüßung, Empfänger nur für annehmbare Adressen, Größen- und Empfängergrenzen.
- Prüfung der einliefernden IP gegen Spamhaus ZEN (`zen.spamhaus.org`) über den
  lokalen Resolver (Abschnitt 6.1), nach der Spamhaus DNSBL Fair Use Policy
  (kostenlose nicht-kommerzielle Nutzung, Abfrage über eigenen rekursiven Resolver).
  Treffer sind ausschließlich die Antworten 127.0.0.2 bis 127.0.0.11; ein Treffer
  führt zur permanenten Ablehnung. 127.255.255.252, 127.255.255.254,
  127.255.255.255 und jede Antwort außerhalb von 127.0.0.0/24 sind Fehlerantworten. Eine Fehlerantwort oder Zeitüberschreitung gilt weder als
  Treffer noch als Entwarnung; sie wird als Fehler gezählt, und die Mail wird ohne
  dieses Signal weiterbehandelt.
- SPF-, DKIM- und DMARC-Auswertung mit gepflegten Bibliotheken oder Policy-Diensten;
  Ablehnung bei DMARC-Fehlschlag, wenn die Absenderdomain p=reject veröffentlicht.
  Das Ergebnis steht in einer eigenen Authentication-Results-Zeile; gleichnamige
  fremde Zeilen für die eigene Instanz werden entfernt.

Abgelehnt wird während SMTP mit standardkonformem Fehlercode, nie durch Annahme mit
späterem Rückläufer. IP-Adressen und Einzelergebnisse werden nur flüchtig für die
Entscheidung verwendet; dauerhaft bleiben nur Summenzähler je Prüfart. Kein
Inhaltsfilter im ersten Profil und kein Greylisting, weil dieses persistente
Adressdaten voraussetzt. Spam, der diese Prüfungen besteht, landet im Posteingang;
das wird in README und Mailoberfläche erklärt.

### 15.7 Testadressen-Blöcke

Für Tests und Vorführungen legt der Betreiber in der Mailoberfläche mit einem Schritt
1 bis 50 Mailadressen mit eigenem Postfach an, einen Testadressen-Block. Er wählt die
aktive Domain, die Anzahl, das Ablaufdatum (frühestens morgen, höchstens ein Jahr
ab heute), das Speicherkontingent je Adresse (10 MB bis 1 GB, Standard 50 MB) und
die Versandgrenze je Adresse (0 bis 50 Mails je Kalendertag, Standard 10) und
optional einen Namen für den Block. Die Summe der Kontingente des Blocks wird wie
jede Kontingentänderung gegen den Plattenplan geprüft (Abschnitt 15.2); passt sie
nicht, wird der Block mit Erklärung und der größten passenden Anzahl abgelehnt.

Adressen: Jede Adresse besteht aus einem gewürfelten häufigen deutschen Vornamen
und Nachnamen in einer typischen Schreibweise, etwa `vorname.nachname`,
`nachname.vorname`, `v.nachname`, `vorname.n`, `vornamenachname`,
`vorname_nachname`, `vorname-nachname` oder `vorname.nachname` mit zweistelliger
Zahl. Umlaute und ß werden als ae, oe, ue und ss geschrieben, alles klein. Die
Namenslisten umfassen mindestens 400 Vornamen und 600 Nachnamen, damit auch
hunderte Adressen selten gleich ausfallen. Eine Adresse, die auf der Domain schon
als Alias (auch gesperrt) oder als reservierte Adresse existiert, wird neu
gewürfelt. Gewürfelt wird mit einem kryptografisch sicheren Zufallsgenerator.
Testadressen zählen zur Grenze von 1.000 Aliasen je Domain, nicht zur Grenze für
neue Aliase je Tag.

Zugangsdaten: Abweichend von Abschnitt 15.2 ist das Passwort einer Testadresse eine
Passphrase aus fünf Wörtern der deutschen Wortliste des Herausgebers
(`german_words.shortlist.wordlist`, 7.776 Wörter, etwa 64 Bit), mit Bindestrichen
verbunden und kryptografisch sicher gewürfelt; die Wortliste ist fest im Programm
enthalten. Gespeichert wird nur der Prüfwert nach Abschnitt 15.2. Sonst gelten für
Testadressen alle Regeln eines Alias-Postfachs (Absenderregeln, Kontingent,
Versandgrenze, Ratenbegrenzung, Benachrichtigungen).

Zugangsliste: Nach dem Anlegen zeigt die Oberfläche genau einmal die Liste als
schlichten Textblock ohne Einrückung, eine Angabe je Zeile („Bezeichnung: Wert“),
damit sie in ein Textdokument kopiert lesbar bleibt; sie ist auch druckbar (eigenes
Druck-Stylesheet, als PDF über den Druckdialog des Browsers speicherbar). Kopf mit
Blockname, Domain und Ablaufdatum; danach je Adresse ein durch eine Strichlinie
getrennter Abschnitt mit Adresse, Passwort, Anmeldename, den Servereinstellungen aus
Abschnitt 15.2, dem Hinweis auf die automatische Einrichtung in Thunderbird und der
Zeile „Gültig bis einschließlich TT.MM.JJJJ; danach werden Adresse und alle Mails
gelöscht.“ Jeder Abschnitt steht für sich und kann einzeln weitergegeben werden.
Die Passwörter werden danach nicht mehr angezeigt. „Zugangsdaten des Blocks neu
erzeugen“ verlangt eine frische Bestätigung, ersetzt alle Passwörter des Blocks
atomar, beendet bestehende Sitzungen und zeigt eine neue Liste.

Anzeige: In Alias- und Postfachübersicht erscheint ein Block nicht als einzelne
Adressen, sondern als eine geschlossene Zeile mit Name, Domain, Anzahl, Erstellung,
Ablaufdatum, Status und den Blocksummen von Belegung, Kontingent, angenommenen und
versendeten Mails. Die Detailseite des Blocks listet nur die Adressen (ohne
Passwörter) und bietet Aktionen ausschließlich für den ganzen Block: Ablaufdatum
ändern (in denselben Grenzen), Zugangsdaten neu erzeugen und sofort löschen.

Ablauf und Löschung: Mit Beginn des Tages nach dem Ablaufdatum (00:00 Uhr
Europe/Berlin) sind Anmeldung und Versand gesperrt, und eingehende Mails werden wie
an gesperrte Aliase behandelt; spätestens im nächsten stündlichen Bereinigungslauf
werden alle Postfächer des Blocks mit allen Mails, ihre Zugangsdaten und Zähler
gelöscht. Sofortiges Löschen verlangt eine frische Bestätigung und nennt die Zahl
der gespeicherten Mails. Nach der Löschung bleiben die Adressen als gesperrte Aliase
bestehen (Abschnitt 15.1), damit Mails an sie nicht im Catchall landen; der Block
erscheint als „abgelaufen“ mit der Zahl seiner gesperrten Aliase. „Gesperrte Aliase
endgültig entfernen“ verlangt eine frische Bestätigung und erklärt, dass Mails an
diese Adressen danach wieder vom Catchall angenommen werden. Ein Block mit
Ablaufdatum in der Vergangenheit kann nicht verlängert werden. Anlage, Ablauf und
Löschung eines Blocks erzeugen Ereignisse ohne Adressen.

## 16. Adminpanel, Überwachung und Reputationsprüfung

### 16.1 Anzeige und Kennzahlen

Oben drei grafische, beschriftete Anzeigen: CPU-Mittelwert der letzten sieben
Tage, RAM-Mittelwert der letzten sieben Tage und aktuelle Plattenbelegung. Farbe
von grün bis rot zusätzlich zu Zahlen und verständlichem Text, nicht als einziges
Signal. Keine externe Chartbibliothek notwendig; lokales SVG/CSS genügt.

CPU ist mittlere Auslastung in Prozent der verfügbaren vCPU-Zeit, nicht Linux-
Loadaverage als Prozent umbenannt. RAM-Nutzung = (MemTotal - MemAvailable) / MemTotal.
Minutenaggregate nach tatsächlich vorhandener Messzeit gewichten; nach Installation
nicht sieben Tage vortäuschen. Messlücken, beobachtete Dauer und Stand anzeigen.
Plattenanzeige aus tatsächlich nutzbarem Platz für Dienste, einschließlich
Komponentenbudgets; reservierte Rootblöcke nicht als frei für Anwendungen ausgeben.

Pro Komponente verständlicher Status, letzte erfolgreiche Prüfung, Version,
relevante Summen und Speicherverbrauch. Beispielsweise Nextcloudbudget,
Padanzahl/Topliste, Maildomains, Postfachbelegung, Queue und Port-25-Status, Peers/Traffic,
DNS-Sperrquote, Zertifikatsablauf, Datum des letzten erfolgreichen Vollbackups,
Termin der nächsten U1-Installation, Lückenabgleich und Benachrichtigungsweg. Ohne
Anmeldung sind diese Angaben nicht zugänglich. Die Übersicht enthält außerdem das
Feld „Impressum“ (Abschnitt 10.1) und weist darauf hin, solange es leer ist.

### 16.2 Selbsttest

Ein Prüfknopf startet einen begrenzten asynchronen Job. Je Test Ergebnis
„in Ordnung“, „Hinweis“, „Problem“ oder „nicht prüfbar“, kurze Erklärung und
konkreter nächster Schritt. Keine pauschale Sicherheitszertifizierung.

Prüfungen: NTS-Zeit, lokaler Resolver und DNS, A/AAAA, Reverse-DNS/PTR, Zertifikate, erreichbare benötigte Ports einschließlich Port 25 ausgehend,
Schlüssel-SSH-Konfiguration, Firewall einschließlich IPv6, Dienste/Autostart,
Budgetgrenzen, Bereinigungsjobs, Updates/Versionen, Backupstatus, Nextcloud-
Grundfunktion und Notes, Etherpad-API/Fristfunktion, Lernspiele (Dienst,
Datenbank, Autostart, Speichergrenze, Erreichbarkeit von lernen.; ein fehlender
DNS-Eintrag ist ein Hinweis), Mail-DNS, IMAP, Submission
und TLS-Voraussetzungen, WireGuard, DNS-Fallback, Tor-Pfad und Schutz gegen
Eingriffe über die Virtualisierung (QEMU-Gastagent fehlt, cloud-init abgeschaltet,
Abschnitt 9.4) und Schutz vor Quantencomputern (Abschnitt 6.3). Wirklicher externer
Erreichbarkeitsnachweis darf nicht durch einen lokalen Loopbacktest ersetzt werden.
Nicht von innen messbare Eigenschaften ehrlich als nicht prüfbar kennzeichnen.

Zusätzlich zum Prüfknopf läuft der Selbsttest täglich um 06:00 Uhr (Europe/Berlin),
nach der Wartung ab 04:00 Uhr und dem Lückenabgleich (Abschnitt 18.4, 18.5). Dieser
Lauf ist die tägliche Prüfung aus Abschnitt 10.4; das Ergebnis erscheint im
Adminpanel, Probleme führen zu Benachrichtigungen (Abschnitt 16.4).

Tests verwenden synthetische temporäre Daten und räumen sie auf. Keine fremden
Domains scannen, keine Benutzerdateien verändern und keine Mail an echte fremde
Empfänger ohne bewusst ausgelösten Test senden. Ein optionaler Mailtest benötigt
ein bestätigtes Testziel. Zeitlimit/Parallelität und keine ausführbaren Nutzereingaben.

### 16.3 Fehlerübersicht und Reputationsstatus

Fehler der letzten 90 Tage mit Schwere, betroffenem Dienst, erstem/letztem Auftreten,
Wiederholungen, aktuellem Zustand und deutscher Abhilfe. VPN-Tunnel (WireGuard-Adapter)
und DNS-Filter erscheinen als eigene Komponenten. Behobene Probleme als
behoben markieren; Rohlogs mit Verbindungsdaten sind kein Produktfeature.

Einmal täglich, Standard 05:00 Uhr mit begrenzter zufälliger Verschiebung und ohne
Kollision mit Wartung, die eigene Hauptdomain, konfigurierten Maildomains und
eigenen öffentlichen Server-IP-Adressen gegen eine konkret versionierte Auswahl
zulässiger Reputationsquellen prüfen. Keine vollständige Abdeckung aller „großen
Listen“ behaupten. Die Quellenliste enthält Prüftyp Domain/IP, Lizenz/Bedingungen,
Abfragelimit, Auflösungsweg und bekannte Einschränkungen.

Als Kandidaten lokale verfügbare gepflegte Domainlisten sowie für eigene Mail-
Reputation öffentlich nutzbare Anbieter wie Spamhaus/Spamcop prüfen. Die tatsächliche
Standardauswahl erst nach Rechte-/Zugangsprüfung in S0 festlegen und dokumentieren.
DNSBL-Abfragen können über öffentliche rekursive Resolver gesperrt sein; eine
Fehlerantwort darf nicht als „nicht gelistet“ interpretiert werden. Zulässige
Zugangswege sind der lokale rekursive Resolver (Abschnitt 6.1), über den auch die
Basisprüfung eingehender Mails Spamhaus ZEN abfragt (Abschnitt 15.6), ein
verschlüsselter Zugangsweg oder ein konfigurierter Dienstzugang. Die Abfrage über
den lokalen Resolver ist unverschlüsselt und legt nur die eigenen geprüften Ziele
offen; Adminpanel und README nennen diesen Weg offen. Es gibt keinen weiteren
Ausweichweg, insbesondere nicht über den Resolver des Hosters oder öffentliche
Resolver. Ist für eine Quelle kein zulässiger Weg verfügbar, lautet das Ergebnis
„nicht prüfbar“ mit Anleitung.

Festgelegte Auswahl (S8, Entscheidung des Herausgebers vom 4. Dezember 2026, Stand
der Quellenliste `2026-12-04` in `internal/reputation`): geprüft wird die öffentliche
IPv4-Adresse gegen Barracuda (`b.barracudacentral.org`), SpamCop (`bl.spamcop.net`),
PSBL (`psbl.surriel.com`) und UCEPROTECT Stufe 1 (`dnsbl-1.uceprotect.net`), über
den lokalen rekursiven Resolver. Spamhaus ist nicht enthalten, weil es Anfragen aus
manchen Hosting-Netzen auch über einen eigenen Resolver verweigert (S8-Befund) und
sonst einen Dienstzugang verlangt. Für Domains gibt es in dieser Version keine
zulässige Quelle; IPv6 wird nicht geprüft, weil der Versand IPv4 bevorzugt
(Abschnitt 15.5). Vor jeder Liste wird ihr Kontrolleintrag `127.0.0.2` abgefragt
(RFC 5782); ohne Treffer dort gilt die Liste als „unbekannt“. Ein neuer Eintrag löst
die Benachrichtigung aus; die Übersicht nennt je Liste den Link zur Austragung.

Ergebnisse getrennt: gelistet, nicht gelistet, unbekannt/Fehler, Quelle nicht
konfiguriert. Datum, geprüfte Ziele, Quelle und sichere Abhilfe anzeigen. Eigene
Ziele werden dafür notwendigerweise gegenüber der gewählten Quelle offengelegt;
keine Besucher-IP-Adressen prüfen. Keine automatischen Delistinganträge oder
Nachrichten an Dritte versenden.

### 16.4 Benachrichtigungen an den Betreiber

Der Server benachrichtigt den Betreiber per Mail. Standardempfänger ist das
Sammelpostfach (Abschnitt 15.2); die Zustellung dorthin ist lokal und funktioniert
auch ohne Port-25-Nachweis. Zusätzlich kann im Adminpanel eine externe Adresse
nach Bestätigungsmail festgelegt werden. Absender ist eine feste Adresse unter
mail.HAUPTDOMAIN. Inhalt: fester Ereigniscode, deutsche Erklärung, Zeitpunkt,
Schwere, sichere Abhilfe und der Hinweis auf das Adminpanel; bei einem Fund im
Lückenabgleich zusätzlich unter „Gefunden:“ bis zu zwölf betroffene Bestandteile mit
betroffenem Teil, Kennungen und Schwere und je Fund die Abhilfe (Abschnitt 18.5); keine Nutzerdaten,
Client-Adressen, Mailinhalte oder Geheimnisse. Höchstens eine Mail je Ereignis und
Tag; mehrere Ereignisse werden in einer Mail zusammengefasst. Ist ein Ereignis beim
Versand schon behoben, nennt die Mail den Zeitpunkt statt einer Abhilfe. Ein
fehlgeschlagener Auftrag gilt als behoben, sobald ein Auftrag derselben Art gelingt;
Wartung, Update und Update mit Netzänderung zählen dabei als eine Art.

Benachrichtigt wird mindestens bei fehlgeschlagenem, zurückgestelltem oder
abgelehntem U1- oder U2-Update, gefundener U1-Freigabe mit Installationstermin,
Festplattenschutz ab Stufe D1, Zertifikatsablauf in weniger als 14 Tagen, Eintrag
auf einer Reputationsliste, Fund im Lückenabgleich (Abschnitt 18.5), erreichter
Alias-, Versand- oder Padgrenze, ausgehendem Verkehr des Servers über der Warnschwelle oder hochgerechnet darüber (Abschnitt 12.3), zu mehr als 90 Prozent belegtem Postfachkontingent, seit mehr als einer Stunde nicht erreichbarem DNS-Resolver (Abschnitt 13.2) oder VPN-Anbieter (Abschnitt 12.5), Root-Notfallzurücksetzung (Abschnitt 7.3), laufender
Live-Diagnose (Abschnitt 8.2), Backup-Erinnerung (Abschnitt 17.2), jedem Befund der
Integritätsprüfung und jedem unerwarteten Neustart (Abschnitt 16.5). Hinweisarten
ohne Sicherheitsbezug sind im Adminpanel abschaltbar; Sicherheitsereignisse nicht.

Ist ein Mailweg gestört, etwa weil Port 25 für die externe Adresse noch nicht
nachgewiesen ist oder das Sammelpostfach sein Kontingent erreicht hat, zeigt das
Adminpanel das dauerhaft an; es gibt keinen Ausweichkanal über fremde Dienste.

**Ruhezeiten der Ausfallmeldung.** Die minütliche Dienstprüfung fragt die Zustände
aller überwachten Units mit einem einzigen `systemctl show` ab (Befund F-10); eine
Antwort, die nicht genau einen Block je Unit
enthält, gilt für alle als „unbekannt“ und löst nichts aus. Sie vermerkt
`DIENST_AUSGEFALLEN` (und löst damit eine Mail aus) nicht, wenn ein Dienst planmäßig
angehalten ist: während einer laufenden Installation oder Wiederholung (Phase nicht
fertig und Installationszustand in den letzten 30 Minuten geschrieben; eine
abgebrochene Installation schweigt also nicht auf Dauer), solange ein Auftrag
läuft, der Dienste anhält (Wartung, Update, Update mit Netzänderung, Komponenten ab- oder
wieder wählen, Wiederherstellung, Umzug abbrechen; Herzschlag innerhalb der letzten zehn Minuten), zehn Minuten nach
dessen Ende und in den ersten zehn Minuten nach dem Systemstart. Ebenso
schweigt sie, solange der Server für einen Umzug angehalten ist (Abschnitt 17.6). Laufende Dienste
gelten auch dann als behoben. Nach der Ruhezeit wird ein weiterhin gestoppter Dienst
wie jeder Ausfall vermerkt; die Ruhezeit verschweigt also nur planmäßige
Unterbrechungen. Einen angehaltenen Verwaltungsbereich (admin., mail., vpn.) startet der
Broker außerhalb der Ruhezeiten selbst: Ein abgebrochener Lauf kann ihn angehalten haben,
und systemd startet nur abgestürzte Dienste neu. Gemeldet wird er erst, wenn der Start
scheitert oder er innerhalb von 15 Minuten wieder steht. Andere Dienste startet der Broker
nicht. Unerwartete Neustarts meldet unabhängig davon die
Integritätsprüfung (Abschnitt 16.5).

### 16.5 Integritätsprüfung und unerwartete Neustarts

Eine eigene Prüfung sucht nach bekannten Anzeichen einer Kompromittierung
(Indicators of Compromise), ohne Außenkontakt und ohne Dateiinhalte von Nutzern zu
lesen. Sie läuft als Job `integritaet` des Jobautomaten (21.3) täglich ab 05:40 Uhr
(nach Wartung und Lückenabgleich, vor dem Selbsttest), sofort nach jedem Start und
auf Abruf mit dem Root-Befehl `familienwoelkchen integritaet`, der alle Befunde zeigt
und mit Exitcode 3 endet, wenn einer auf eine Kompromittierung hindeutet.

Feste Regeln; jede Befundart wird zum Sicherheitsereignis und von selbst behoben,
sobald sie bei einer Prüfung nicht mehr auftritt:

| Ereignis | Befund |
|---|---|
| `INTEGRITAET_PAKETDATEI` | `dpkg --verify` meldet eine veränderte Datei eines Debian-Pakets; veränderte Konfigurationsdateien (`conffiles`) zählen nicht |
| `INTEGRITAET_FREIGABE` | Manifest-Signatur, eine Datei der installierten Freigabe, der Programmlink oder eine entpackte Programmdatei weicht vom signierten Stand ab |
| `INTEGRITAET_SUID` | SUID-/SGID-Datei, die keinem Paket gehört (gesucht unter `/usr`, `/etc`, `/opt`, `/srv`, `/var`, `/root`, `/home`, `/tmp`, `/dev/shm`, `/boot`, ohne Nutzerdatenbereiche und ohne fremde Dateisysteme; durchsucht wird die Dateisystemsicht des Systems, nicht das private `/tmp` des Jobausführers) |
| `INTEGRITAET_UID0` | weiteres Konto mit UID 0 neben root |
| `INTEGRITAET_PRELOAD` | `/etc/ld.so.preload` ist vorhanden und nicht leer |
| `INTEGRITAET_PROZESS` | Prozess, dessen Programm in `/tmp`, `/var/tmp`, `/dev/shm`, `/run/user` oder nur im Arbeitsspeicher (`memfd`) liegt |
| `INTEGRITAET_KERNEL` | Kernel-Taint durch proprietäre, nicht mitgelieferte oder unsignierte Module (Bits P, O, E) |
| `HOSTER_GASTAGENT` | QEMU-Gastagent ist wieder vorhanden (Abschnitt 9.4) |
| `INTEGRITAET_FEHLER` | Prüfung selbst nicht möglich (Hinweis, kein Sicherheitsereignis) |

Änderungserkennung gegen eine Ausgangslage (`/var/lib/familienwoelkchen/integritaet.json`,
nur root): Prüfsummen der SSH- und sudo-Dateien, der Autostart-Orte (systemd-Units,
cron, `rc.local`, Profile, Kernelmodul-Ladelisten), die Kontozeilen von `passwd`,
`shadow`, `group` und `gshadow` (nur als Prüfsumme je Konto) sowie die offenen TCP-Ports außerhalb von Loopback. Paketdateien,
die dpkg als unverändert bestätigt, zählen nicht; so lösen Debian-Updates keine
Meldung aus. Jede Abweichung wird einmal als `INTEGRITAET_AENDERUNG` mit dem Bereich
(`ssh`, `konten`, `autostart`, `ports`) gemeldet und dann als neuer Stand übernommen;
das Ereignis bleibt offen, bis der Betreiber es als behoben markiert. Installation und
jedes U1-Update schreiben die Ausgangslage am Ende neu (Abschnitt 18.2), damit eigene
Änderungen nicht gemeldet werden. Aufträge, die eine Komponente ab- oder wählen, ohne
den Installer aufzurufen (Etherpad abwählen, Lernspiele ab- und wählen), übernehmen
nur die Autostart-Einträge ihrer eigenen Units in die Ausgangslage; XMPP-Wahl,
-Abwahl und der Föderationsschalter übernehmen zusätzlich den gewollten Stand der
festen Ports 5222, 5223 und 5269. Legt eine Komponentenwahl Dienstkonten an oder
entfernt sie, übernimmt sie genau diese Kontozeilen. Jede andere Änderung wird weiter gemeldet.
Aktivierungs-Links eigener Units (`/etc/systemd/system/*.wants/familienwoelkchen-…`
mit dieser Unit oder ihrer Vorlage in `/etc/systemd/system` als Ziel) zählen nicht:
Der Broker schaltet so die Tor-Instanz der Tor-Freigaben und den Tor-Modus ein und
aus, und die Unit-Datei selbst bleibt beobachtet. Maskieren und fremde Ziele zählen.

Unerwartete Neustarts: Der Zeitplan merkt sich die Boot-Kennung des Kernels. Ist sie
neu, startet er die Prüfung. Hat FamilienWölkchen den vorigen Start nicht selbst nach
Updates neu gestartet (vor dem geplanten Neustart wird die laufende Boot-Kennung
vermerkt), entsteht `SYSTEM_NEUSTART_UNERWARTET`, etwa nach einem Eingriff des
Hosters, einem Absturz oder einem Neustart von Hand.

Diese Ereigniscodes dürfen nur Root-Prozesse erzeugen, kein Dienst über den Broker.
Der Adminbereich zeigt Code, Bereich, Erklärung und Abhilfe; Pfade und Einzelheiten
stehen nur im gespeicherten Jobergebnis (höchstens 150 Befunde) und in der Ausgabe des
Root-Befehls. Die Prüfung
erkennt bekannte Spuren und ist kein Virenscanner; wer Root-Rechte erlangt, kann sie
täuschen. README und Ereigniserklärungen sagen das.

## 17. Backups und Wiederherstellung

**Maßstab** ist das zentrale Prinzip aus Abschnitt 0: Der Betreiber lädt abends ein
Vollbackup für den Umzug herunter (Abschnitt 17.6), installiert den Server nachts neu,
spielt das Archiv mit einem Befehl ein, und am Morgen arbeiten alle verbundenen Geräte
weiter, ohne dass jemand sie anfasst. Das gilt bei gleicher Domain und gleicher
IP-Adresse; wechselt die Adresse, nennt das README die wenigen Zusatzschritte.

### 17.1 Auswahl, Schlüssel und Formate

Auswahl pro Komponente; eine ausgewählte Komponente enthält die für konsistente
Wiederherstellung nötigen Konfigurationen, Datenbanken, Daten und Dienstgeheimnisse.
Nextcloud einschließlich großer Dateien kann vollständig abgewählt werden. Die
Komponente Mail umfasst Domains, Aliase, Postfächer mit allen gespeicherten Mails,
Prüfwerte der Postfachzugangsdaten, DKIM-Schlüssel, Absenderzuordnungen und
Testadressen-Blöcke mit ihrem Ablaufdatum; ist ein Block bei der Wiederherstellung
abgelaufen, werden seine Postfächer sofort gelöscht und seine Adressen gesperrt
(Abschnitt 15.7).

| Komponente | Was die verbundenen Geräte danach weiter nutzen |
|---|---|
| Nextcloud | Konten, App-Passwörter, Zwei-Faktor-Daten, Freigaben, Notizen und Dateien mit unveränderten ETags: Programme übertragen nichts neu |
| Mail | Zugangsdaten, Aliase, DKIM-Schlüssel, Mails mit unveränderten UIDs, Port-25-Nachweis derselben IP-Adresse (Abschnitt 15.1) |
| VPN | Serverschlüssel, Geräte, Gerätenetz, VPN-Anbieter |
| DNS-Filter | Listen und Einstellungen |
| Pads | Inhalte, Revisionen und Fristen |
| Lernspiele | Konten, Spielstände, Tageszahlen, Stapel und gültige Einladungscodes samt dem Schlüssel ihrer Prüfwerte |
| XMPP | Konten, Kontakte, Gruppen, Geräteschlüssel, wartende Nachrichten, Register; im Vollbackup auch hochgeladene Dateien (Abschnitt 10.7) |
| GPS | Geräte, der Schlüssel ihrer Prüfwerte und laufende Freigabelinks |
| Betrieb | Betriebseinstellungen, Erscheinungsbild, Impressum, Domain-Abkürzungen, Auswahl der kleinen Sicherungen, Schlüssel des Podcast-Abrufs (Abschnitt 10.1) |

**Nie in einer Sicherung**, jeweils mit Grund; die Liste ist abschließend, steht im
Manifest und in Kurzform neben dem Vollbackup:

- Zugangsdaten der Verwaltungszugänge: Wer ein altes Archiv und seinen Schlüssel hat, soll
  damit keinen Server steuern können; die Neuinstallation gibt neue aus.
- Tor-Freigaben: Sie sollen mit ihrem Ablauf wirklich verschwinden (Abschnitt 10.6).
- GPS-Standorte: Sie werden nach 24 Stunden gelöscht (Abschnitt 10.8).
- Sitzungen und Anmeldungen im Arbeitsspeicher (Abschnitt 7.4).
- Statistiken und Meldungen des Adminbereichs, Prüfergebnisse, Caches, Vorschaubilder und
  geladene Filterlisten: Sie entstehen neu.
- Mails, die gerade auf einen fremden Server warten: Eine Kopie würde doppelt zugestellt.
  Der Umzugsmodus stellt vorher zu, was sich zustellen lässt, und nennt die Zahl der
  übrigen (Abschnitt 17.6).

Eine Sicherung ohne Nextcloud darf nicht als vollständige Sicherung der Nextcloud
mit Konten und Dateien bezeichnet werden. Ausschlüsse stehen sichtbar im Manifest.

Benutzerbackups sind mit age verschlüsselt. Standard: Der Server kennt dauerhaft
nur den öffentlichen Backup-Empfängerschlüssel. Ein neuer Schlüssel kann im
geschützten Einrichtungsablauf über etablierte age-Funktionen erzeugt werden;
Private-Key einmalig zum sicheren Speichern ausgeben und danach nicht persistent
aufbewahren. Keine eigene Browserkryptografie und kein auf demselben Server
abgelegter Entschlüsselungsschlüssel für Benutzerarchive. Der Betreiber muss den
Private-Key getrennt sichern.

Den Empfänger setzt ausschließlich der Root-Befehl `familienwoelkchen
sicherungsschluessel` interaktiv im Terminal: `neu` erzeugt ein Schlüsselpaar,
`eintragen` übernimmt einen eigenen öffentlichen Schlüssel, `zeigen` nennt den
hinterlegten vollständig. Neue Schlüsselpaare sind hybrid (ML-KEM-768 mit X25519,
`age1pq1…` und `AGE-SECRET-KEY-PQ-1…`, Abschnitt 6.3). Klassische Schlüssel (X25519,
`age1…`) gelten weiter, zum Verschlüsseln wie zum Einspielen; Terminal, Adminbereich und
Selbsttest weisen auf den fehlenden Schutz hin. age-Plugins sind ausgeschlossen. Weil der
öffentliche Schlüssel rund 2000 Zeichen hat, zeigen ihn alle anderen Stellen gekürzt. Adminoberfläche und Broker zeigen ihn nur an. Jede Änderung
verlangt eine eingetippte Bestätigung und wird als Sicherheitsereignis
`SICHERUNG_SCHLUESSEL_GEAENDERT` gemeldet. Ein erzeugter Schlüssel gilt erst, wenn der
Betreiber das Notieren bestätigt hat.

Archivcontainer und Manifest versioniert, etwa tar innerhalb age. Manifest enthält
Formatversion, Erstellungszeit, Komponenten, genaue Software-/Schema-Versionen,
Konsistenzzeitpunkt, Datenfristen und Ausschlüsse. Keine Sitzungstokens,
Client-Private-Keys, Zugangsdaten der Verwaltungszugänge admin, mail und vpn,
unnötigen Caches oder SMTP-Nachrichtenwarteschlangen sichern (Abschnitt 17.5).
Benötigte Datenbanksicherung über unterstützten konsistenten Dump-/Backupmechanismus,
nicht durch unkoordiniertes Kopieren einer laufenden SQLite-/MariaDB-Datei.
Puffert ein Dienst Schreibvorgänge im Speicher (Etherpad), wird er für die Kopie
kurz geordnet gestoppt; diese Pause von wenigen Sekunden ist zulässig, wird im
Sicherungsablauf angezeigt, und offene Editoren verbinden sich danach neu.

### 17.2 Vollbackup als Stream

Eine Größengrenze je Komponente gibt es im Vollbackup nicht; auch Datenbankauszüge und
Pads laufen als Strom. Ein vollständiges Archiv wird direkt verschlüsselt an den angemeldeten Browser
gestreamt. Keine zusätzliche vollständige 20-GB-Kopie auf Platte oder im RAM.
Nur Datenbankauszüge liegen für die Dauer des Laufs in einem Arbeitsordner (root, 0700),
der danach und nach einem Abbruch geleert wird. Konstante begrenzte Puffer, sichere Dateinamen und keine Secrets in Download-URLs.
Ein gleichzeitiger Fullbackupjob pro Installation. Die Oberfläche erklärt den
Umfang, den nötigen eigenen Schlüssel und die erwartete Betriebsunterbrechung.

Vor dem Konsistenzpunkt neue Schreibvorgänge der ausgewählten Komponenten
geordnet blockieren, laufende Transaktionen abschließen und konsistente Dumps
erzeugen. Ohne nachgewiesenen Snapshotmechanismus bleiben Änderungen an den zu
sichernden Dateien bis zum Ende des Streams gesperrt. Ein direkter 20-GB-Download
kann daher eine längere Nextcloud-Schreibpause verursachen; „direkt“ bedeutet
nicht automatisch „ohne Unterbrechung“. Andere Komponenten laufen weiter, sofern
sie nicht ausgewählt oder technisch notwendig betroffen sind. Ist Mail ausgewählt,
werden neue Mails und IMAP-Schreibzugriffe bis zum Ende des Streams vorübergehend
abgelehnt; einliefernde Server versuchen es später erneut.

Browserabbruch, Timeout, voller Datenträger des Empfängers und Stromausfall müssen
zu sicherem Jobabschluss beziehungsweise sauberem Wiederanlauf führen. Jede Sperre
steht vorher dauerhaft auf der Platte (`fsync`). Sperren
werden nach kontrolliertem Abbruch aufgehoben, Hilfsdateien entfernt. Ein abgebrochener
Stream ist keine erfolgreiche Sicherung. Die Software kann nicht garantieren,
dass ein Browserdownload tatsächlich dauerhaft auf einem externen Datenträger liegt;
Oberfläche und Meldungen sprechen deshalb von „ausgeliefert“. Besteht ein Archiv auf dem
Server die Prüfung mit `restore --pruefen`, merkt er sich Zeitpunkt, Art und Alter des
Archivs und zeigt sie neben dem Vollbackup.

Weil Papierkorb und Dateiversionen in Nextcloud abgeschaltet sind (Abschnitt 10.2)
und gelöschte Dateien damit sofort verloren sind, erinnert der Server an das
Vollbackup: Das Adminpanel zeigt das Datum des letzten vollständig ausgelieferten
Vollbackups. Liegt es länger als 30 Tage zurück (einstellbar 7 bis 90 Tage) oder gab
es noch keines, erscheinen ein Hinweis und eine Benachrichtigung (Abschnitt 16.4).

### 17.3 Kleine lokal bereitgestellte Benutzerbackups

Nur nach konservativer Größenprüfung und Platzreservierung. Anfangs maximal
256 MiB je verschlüsseltem Archiv, höchstens 512 MiB insgesamt; Datenbankdumps
und Arbeitsdateien zählen zum Budget. Keine Umdeutung eines wegen großer Pads
oder Datenbanken zu großen Archivs in eine unvollständige Sicherung. Stattdessen
Direktstream oder bewusst kleinere Komponentenauswahl anbieten.

Welche Komponenten kleine Sicherungen enthalten, ist eine dauerhafte Einstellung im
Adminpanel (Seite „Sicherung“). Nextcloud und Mail sind darin einzeln abwählbar,
Standard ist jeweils „aufnehmen“; Postfächer wachsen schnell über die Archivgrenze,
und dann soll nicht jede kleine Sicherung der übrigen Dienste scheitern. Aus demselben Grund
sind hochgeladene Dateien aus XMPP nie dabei. Eine abgewählte Komponente steht im Manifest des Archivs ausdrücklich
als ausgeschlossen, und die Oberfläche zeigt den Ausschluss beim Erstellen und
Herunterladen; eine solche Sicherung gilt nie als vollständige Sicherung dieser
Komponente (Abschnitt 17.1).

Lokale Archive sind ausschließlich über eigene angemeldete Downloadroute und
erneute sensible Autorisierung abrufbar. Zugriff und geplanter Löschjob enden
48 Stunden nach Erstellung. Wenn der Löschjob scheitert, sofort Fehler melden,
Zugriff trotzdem sperren und spätestens beim nächsten Bereinigungslauf innerhalb
einer Stunde beziehungsweise vor Freigabe nach Reboot logisch entfernen. Dies ist
eine Fehlerbehandlungsgrenze, keine reguläre Verlängerung der Aufbewahrung. Keine
öffentlichen statischen Dateipfade oder erratbaren ungeschützten Downloadlinks.

### 17.4 Wartungscheckpoints sind eine andere Sicherungsklasse

Für unbeaufsichtigte sichere Rückabwicklung dürfen benötigte lokale Checkpoints
unter einem eigenen eng geschützten serverseitigen Schlüssel verschlüsselt liegen.
Diese sind ausdrücklich vom nur für den Betreiber entschlüsselbaren Benutzerbackup
getrennt und werden nicht als gleichwertiger externer Schutz verkauft. Auch sie
gelten maximal 48 Stunden nach erfolgreicher Wartung und haben einen festen Deckel,
Ausgangsbudget 1 GiB einschließlich temporärer Arbeitsdaten.

Ein Code-/Datenbankcheckpoint ist keine vollständige Sicherung veränderter
Nutzerdateien. Vor Migration muss der Releaseplan beweisen, welche Daten verändert
werden und ob der vorhandene Checkpoint vollständige Rückabwicklung erlaubt.
Wenn Nutzdateien oder andere nicht gesicherte Daten verändert werden könnten,
bedarf es eines nachgewiesenen vollständigen Snapshot-/Backupwegs. Fehlt er auf
40 GB Platte, das betreffende Update mit konkretem Grund zurückstellen und
externe Sicherung/mehr Platz als Abhilfe erklären. Keine automatische Datenmigration
mit einem nur scheinbar ausreichenden Backup.

Ändert eine Freigabe die Hauptversion von Etherpad, sichert das Update die
Etherpad-Datenbank vorher in einen eigenen Checkpoint bis 1 GiB. Er gilt zusätzlich
zum Deckel oben, ist im Plattenplan reserviert, gilt ebenfalls höchstens 48 Stunden
und wird bei einer Rücknahme mit dem Code zurückgespielt. Lässt sich die Hauptversion
nicht sicher bestimmen, gilt sie als geändert; ist die Datenbank größer, wird das
Update zurückgestellt.

Ein Checkpoint trägt einen Vermerk mit der Phase des Laufs. Endet ein Update ohne
Abschluss (Stromausfall, Speichermangel, Absturz), bringt der Jobausführer beim
nächsten Start den vorherigen Stand vollständig zurück, bevor er den Betriebsspeicher
öffnet oder Aufträge annimmt; war die Installation schon vollständig, schließt er sie
ab. Höchstens drei Versuche; danach bleibt der Checkpoint liegen, und es gibt eine
Meldung. Checkpoints abgeschlossener Läufe entfernt der Jobausführer nach 48 Stunden,
unabhängig davon, ob eine Wartung lief oder gelang.

### 17.5 Wiederherstellung

Frischer unterstützter Debian-Server, zuerst eingeschränkter Einrichtungsmodus.
Die bei dieser Installation eingerichteten Verwaltungszugänge admin, mail und vpn
gelten auch nach dem Restore; deren Zugangsdaten sind nicht Teil von Sicherungen
(Abschnitt 17.1). Nextcloud-Konten einschließlich hausmeister kommen mit der
Nextcloud-Sicherung zurück; das bei der Neuinstallation gezeigte Nextcloud-Passwort gilt
dann nicht mehr, und der Befehl sagt das.

**Ein Befehl.** `restore --archiv DATEI` oder `--archiv -` für einen Strom über SSH, bei dem
der private Schlüssel als erste Zeile vor dem Archiv kommt. Im Terminal fragt der Befehl
einmal am Anfang nach einer Bestätigung, `--ja` ersetzt sie. Danach läuft er ohne weitere
Fragen und ohne Folgeschritte durch. `--pruefen` liest das ganze Archiv, ohne etwas zu
ändern.
Archive und gegebenenfalls Private-Key über geschützten authentisierten Upload
oder dokumentierten sicheren lokalen Installationsweg entgegennehmen. Bei
großen Archiven begrenztes Streaming statt vollständiger zusätzlicher Archivkopie.
Private-Key nur flüchtig für die Wiederherstellung verwenden.

Authentizität/Integrität des age-Containers, Format, unterstützte Versionen,
Manifest, Pfade, Dateigrößen, Linkziele und Speicherbedarf prüfen. Keine absoluten
Pfade, ../, entweichenden Symlinks, Gerätedateien, Archivbomben oder beliebigen
Rootdateien aus dem Archiv akzeptieren. Fehlgeschlagene Prüfung darf vorhandene
Daten nicht überschreiben. Nie automatischer Restore beliebiger Dateien nach /.

Passende geprüfte Programmversionen installieren oder einen explizit unterstützten
Migrationspfad verwenden. Datenbanken und Konfiguration konsistent wiederherstellen;
Netzadressen und DNS-Anpassungen für den neuen Server prüfen. Kein blindes Kopieren
alter Netzwerk-/SSH-Konfiguration oder abgelaufener Zertifikate als fertiger Zustand.
Die neuen SSH-Zugänge des Betreibers erhalten. Auch beim Restore werden
FamilienWölkchen-Bestandteile (U1) nur mit gültiger Herausgebersignatur und
Debian-/Fremdkomponenten (U2) nur über ihre im Komponentenrahmen erlaubten
authentischen Quellen installiert; Programmdateien aus dem Backup werden nicht
ausgeführt. Den lokal geprüften Release-Public-Key nicht aus dem Backup überschreiben.
Als Versionsuntergrenze mindestens die aktuelle verifizierte Installerversion und
den höheren authentifizierten Versionsstand der Sicherung berücksichtigen. Eine
alte Sicherung kann spätere unbekannte Freigaben nicht belegen; deshalb keinen
globalen Rückstufungsschutz über fremde Snapshot-Rollbacks versprechen.

Vor öffentlicher Freigabe: abgelaufene Pads und Absenderzuordnungen entfernen, abgelaufene
Peers sperren, alte laufende Jobs/Sitzungen verwerfen und Funktionstest durchführen.
Für Nextcloud-Konten gelten deren gesicherte Zwei-Faktor-Daten nach Nextclouds
unterstützten Verfahren; ein Restore entfernt die Faktorpflicht nicht und ist kein
Recoveryweg für verlorene Faktoren. Dafür gibt es ausschließlich den Root-Notfallbefehl
(Abschnitt 7.3); das wird vor Sicherung und Wiederherstellung deutlich erklärt.
Ein Restore kann frühere noch nicht abgelaufene Inhalte oder zwischenzeitlich
widerrufene Konfiguration aus der Sicherung zurückbringen. Insbesondere nach
einem Sicherheitsvorfall müssen Peers, Aliasse, Postfachzugangsdaten und Geheimnisse
danach geprüft beziehungsweise rotiert werden. Der Befehl nennt deshalb am Anfang das
Datum der Sicherung.

Der Root-Befehl `restore` meldet die Wiederherstellung nach der Bestätigung als
eigenen Auftrag an, bevor er etwas ersetzt: Läuft gerade ein Update oder eine
Sicherung, bricht er ohne Änderung ab; während er läuft, startet kein Update und
keine Sicherung, und das planmäßige Anhalten der Dienste gilt nicht als Ausfall
(Abschnitt 16.4). Endet der Befehl ohne Abschluss, beendet der Jobausführer den
Auftrag, sobald sein Herzschlag älter als zehn Minuten ist.

Der Austausch mehrerer Komponenten gilt als Ganzes: Erst wird alles bereitgestellt und
geprüft und der bisherige Stand jeder Komponente gesichert, dann ersetzt. Scheitert
ein Schritt oder endet der Befehl ohne Abschluss, kommt der bisherige Stand aller
Komponenten zurück; bis dahin beginnen weder Sicherung noch Update. Der bisherige Stand
wird erst gelöscht, wenn der neue vollständig auf der Platte liegt. Archive, deren
Programmstand höher ist als der installierte oder deren Mindestversion nicht erfüllt
ist, werden vor jeder Änderung abgelehnt.

**Passt der Server?** Das steht fest, bevor ein großes Archiv übertragen wird: Schon das
Manifest am Anfang nennt Domain, Komponenten und Größen. Fehlt eine Komponente aus dem
Archiv, gehört es zu einer anderen Hauptdomain oder reicht die Festplatte nicht, bricht der
Befehl vor jeder Änderung ab und nennt die Abhilfe.

**Speicherbereiche.** Es zählt, was im Archiv steht, nicht wie groß der Bereich auf dem
gesicherten Server war: Nextcloud lässt sich in einen kleineren Bereich einspielen, solange
die Daten hineinpassen. Reicht ein Bereich (Nextcloud, Etherpad, XMPP) nicht, vergrößert der
Befehl ihn, wenn die Festplatte es zulässt, und sagt das vor der Bestätigung. Liegen dort
schon Daten und passen beide Stände nicht nebeneinander, lehnt er ab, statt den alten Stand
vorher zu löschen.

**Sofort in Betrieb.** Alle wiederhergestellten Dienste arbeiten nach Abschluss ohne
weitere Freigabe. Ein anderes Gerätenetz aus der Sicherung übernimmt der Befehl selbst in
VPN, Firewall, DNS und Tor-Modus. Hat der neue Server noch keinen Sicherungsschlüssel,
hinterlegt er den öffentlichen Teil des benutzten, damit Sicherungen weiter möglich sind;
einen vorhandenen ersetzt er nie. Weil ein älteres Archiv inzwischen gelöschte oder
gesperrte Geräte und Zugänge zurückbringt, sagt das README, dass der Betreiber die Listen
danach durchsieht.

Beim Einspielen stoppen Socket und Dienst der Lernspiele, die
Datenbank wird atomar ersetzt, und beide starten neu; alle Anmeldungen enden.

Backups haben Vorrang vor Live-Löschung, aber eine schon abgelaufene Livefrist
wird durch Restore nicht zurückgesetzt. Heruntergeladene Archive und Anbieter-
Snapshots liegen außerhalb der automatischen 48-Stunden-Löschung; das wird klar erklärt.

### 17.6 Umzugsmodus

Zwischen einem gewöhnlichen Vollbackup und der Neuinstallation kämen neue Mails,
Nachrichten und Dateien hinzu, die niemand mehr hätte. Das Häkchen „Für einen Umzug“ beim
Vollbackup verhindert das:

1. Der Server stellt zu, was in der Mailwarteschlange in Arbeit ist, und stoppt dann alle
   Dienste mit Nutzerdaten (Mail, Etherpad, Lernspiele, XMPP, GPS). Nextcloud geht in den
   Wartungsmodus. Fremde Mailserver stellen später zu, dann schon an den neuen Server.
2. Danach entsteht das Vollbackup mit allen Komponenten.
3. Ist es vollständig ausgeliefert, bleiben die Dienste angehalten, auch über Neustarts,
   Paketupdates und Aufträge hinweg: Der Vermerk `umzug.json` ist zugleich Startsperre jeder
   betroffenen Unit (`ConditionPathExists`). Scheitert oder endet der Download vorher, auch
   durch Stromausfall, startet alles wieder.

VPN, DNS-Filter, Tor-Modus und Verwaltung laufen weiter. Solange der Umzug offen ist,
beginnen weder Wartung noch Update noch andere ändernde Aufträge, und die Dienstprüfung
schweigt (Abschnitt 16.4). „Sicherung“, Übersicht und Selbsttest zeigen den Zustand und die
Zahl der Mails, die noch auf fremde Server warteten. „Umzug abbrechen“ (Auftrag
`umzug-ende`) gibt alles wieder frei.

Die Seite „Sicherung“ nennt außerdem die Optionen für `install`, mit denen der neue Server
dieselbe Domain und dieselben Komponenten bekommt.

## 18. Updates und täglicher Betrieb

### 18.1 Zwei Updateklassen und Komponentenrahmen

FamilienWölkchen unterscheidet zwei Updateklassen mit getrennten Vertrauenswegen:

| Klasse | Umfang | Vertrauensweg | Zeitpunkt |
|---|---|---|---|
| U1 FamilienWölkchen | Installer, eigene Programme/Dienste, Adapter, Plugins, Integrationsapps, Konfigurationsvorlagen, Migrationen, Komponentenrahmen, vom Herausgeber gebündelte Fremdkomponenten | Herausgeber-SSHSIG nach Abschnitt 5.6 | Bei neuer signierter Freigabe nach der Verzögerung aus Abschnitt 18.2; manuell sofort |
| U2 Fremdupdates | Debian-Pakete aus den erlaubten Debian-Quellen; externe Komponenten mit eigenem authentischen Bezugsweg, etwa Nextcloud und Nextcloud-Apps | Signatur- und Integritätsprüfung des jeweiligen Upstreams | Schnellstmöglich im nächsten Wartungslauf, ohne Herausgeberfreigabe |

Der Komponentenrahmen ist Teil jeder signierten U1-Freigabe und legt fest, was U2
darf: erlaubte Paket- und Downloadquellen, deren Signaturschlüssel mit Fingerprint,
zulässige Versionsbereiche (insbesondere Hauptversionen) und Mindestversionen.
Innerhalb dieses Rahmens laufen U2-Updates automatisch. Eine neue Quelle, ein
anderer Upstream-Signaturschlüssel oder eine Hauptversion außerhalb des Rahmens
(etwa Debian forky oder eine neue Nextcloud-Hauptversion) erfordert eine neue
signierte U1-Freigabe. Ein manipuliertes Repository kann so weder Quellen noch
Schlüssel für Fremdupdates einschleusen.

Je externer Komponente bestimmt S0 den Bezugsweg und dokumentiert ihn in
DEPENDENCIES.md:

- Debian-Pakete über APT mit Debians Archivsignatur. Zusätzliche APT-Quellen
  (etwa für Caddy, Tor oder Prosody) nur mit fest zugeordnetem `signed-by`-Schlüssel aus
  dem Komponentenrahmen.
- Nextcloud-Server und -Apps über deren offizielle Verteilung mit Prüfung der
  Upstream-Signatur und Nextclouds Code-Integritätsprüfung.
- Komponenten ohne eigenen kryptografisch prüfbaren, vorgebauten Bezugsweg (voraussichtlich
  Etherpad samt Node-Abhängigkeiten) liefert der Herausgeber als gebündelte
  Fremdkomponente in U1 aus. Ihre Sicherheitsupdates hängen dann von einer neuen
  signierten Freigabe ab; das wird im Adminpanel und in der Dokumentation offen
  ausgewiesen.
- In eigene Go-Programme kompilierte Bibliotheken (etwa dnsproxy, age, wgctrl)
  sind Teil von U1.

Für U2 gilt keine Herausgeberversion vX.Y; jede Komponente behält ihr eigenes
Versionsformat. HTTPS allein oder eine mitgelieferte Prüfsummendatei aus derselben
Quelle gilt nicht als Authentizitätsnachweis, wenn der Upstream eine Signatur anbietet.

### 18.2 U1: Signierte FamilienWölkchen-Updates

Jedes U1-Update benötigt die gültige Herausgeber-SSHSIG-Freigabe nach Abschnitt 5.6.
Quelle der Freigaben ist das festgelegte GitHub-Repository. Für Erstinstallation,
Reparatur und Restore kann eine Freigabe auch aus
lokal bereitgestellten Dateien installiert werden; es gelten dieselben Prüfungen und
derselbe Versionshöchststand. Automatischer und
manueller Updateweg, Neuinstallation, Reparatur und Restore verwenden denselben
Prüfer. Eine Verwaltungsanmeldung erlaubt kein Installieren unsignierter Dateien.
Weder ein Knopf noch ein CLI-Flag noch eine Konfigurationsdatei darf unsignierte
U1-Updates zulassen. Aus GitHub geladene unsignierte Commits, Brancharchive und
Dateien sind keine Updates.

Ablauf: GitHub mit begrenzten Timeouts auf Kandidaten prüfen (Tags und API-Angaben
sind nur Hinweise), Manifest und Signatur größenbegrenzt laden, mit dem fest
verankerten Schlüssel prüfen, Repository, vX.Y, Versionshöchststand und
Zielsystem validieren, alle Nutzlastdateien gegen Hash und Größe prüfen und erst
danach installieren und migrieren. Fehlt eine neue Freigabe, läuft die installierte
Version unverändert weiter und der letzte Prüfzeitpunkt wird angezeigt. Scheitert
eine verfügbare Freigabe an einer Prüfung, wird sie mit genauem sicherem Fehlercode
und Hilfe abgelehnt.

Vor dem Wartungscheckpoint prüft ein U1-Update, dass die Systemuhr über NTS
synchronisiert ist, weil die Vorprüfung des Installers das verlangt. Kurz nach einem
Neustart wartet es darauf höchstens zehn Minuten; bleibt die Uhr unsynchronisiert,
wird das Update ohne angehaltene Dienste mit dem Grund `zeit` zurückgestellt.

**Nichts anhalten, was nicht gelingen kann.** Bevor ein U1-Update einen Dienst anhält
oder einen Checkpoint anlegt:

1. reserviert es den Platz für den ganzen Lauf: dreimal das Programmarchiv, die
   Nutzlast, den Checkpoint-Deckel, 512 MiB Spielraum für den Installer und bei einem
   Hauptversionswechsel die Etherpad-Datenbank, mindestens aber den Wert der Freigabe
   (`required_free_bytes`), jeweils neben 4 GiB Reserve. Fehlt er, steht im Ergebnis der
   Grund `platz` mit freiem und nötigem Platz;
2. entpackt es das neue Programm und lässt es seine Vorprüfung ausführen
   (`install --aktualisieren --check`). Lehnt sie ab, entfernt es das Programm wieder;
   das Ergebnis nennt den Grund `vorpruefung` und die ersten fünf Befunde.

In beiden Fällen läuft die installierte Version ohne Unterbrechung weiter, und die
Debian-Updates desselben Laufs folgen. Den alten Installer einer Rücknahme kennzeichnet
die Umgebung (`FW_RUECKNAHME=1`); fehlender Platz ist für ihn nur eine Warnung. Bleibt eine
Rücknahme trotzdem unvollständig, starten die angehaltenen Dienste wieder, und der
nächtliche Lauf versucht dieselbe Version nicht erneut. Reservierungen eines beendeten
oder abgebrochenen Laufs verfallen spätestens mit dem nächsten Start des Jobausführers.

Jede Installation und jedes U1-Update entfernt am Ende erneut den QEMU-Gastagenten,
hält cloud-init abgeschaltet (Abschnitt 9.4) und schreibt die Ausgangslage der
Integritätsprüfung neu (Abschnitt 16.5).

Ein U1-Update kann den Komponentenrahmen ändern. Ein neuer Rahmen wird erst nach
erfolgreicher Installation der zugehörigen Freigabe wirksam. Jeder Release
veröffentlicht seine getestete Installations-/Upgrade-Matrix.

Verzögerung: Die automatische Installation einer U1-Freigabe erfolgt erst nach einer
einstellbaren Wartezeit, gemessen ab dem Zeitpunkt, zu dem die Instanz die Freigabe
erstmals vollständig authentifiziert hat, nicht ab der Veröffentlichungszeit im
Manifest. Standard drei Tage, grafisch wählbar von 0 bis 30 Tagen. Ist zu diesem
Zeitpunkt bereits eine numerisch höhere gültige Freigabe in ihrer eigenen Wartezeit,
wartet die Instanz auf deren Ablauf und installiert dann direkt die höhere;
spätestens 30 Tage nach dem ersten Sichten der ältesten noch nicht installierten
Freigabe installiert sie die höchste dann gültige Freigabe. Eine Freigabe kann ihre
Wartezeit nicht selbst verkürzen. Manuell kann der Betreiber im Adminpanel oder per
Befehl jederzeit sofort installieren. Die Verzögerung gilt auch für
Sicherheitskorrekturen; ein Fund im Lückenabgleich (Abschnitt 18.5) empfiehlt dann
die sofortige manuelle Installation. Neuinstallation und Restore verwenden ohne
Verzögerung die höchste gültige Freigabe. Das Adminpanel zeigt gefundene
Freigaben mit Installationstermin.

### 18.3 U2: Debian- und externe Komponentenupdates

Debian-Updates aus trixie, trixie-updates und trixie-security sowie
Fremdupdates innerhalb des Komponentenrahmens werden im täglichen Wartungslauf
ohne Herausgeberfreigabe installiert. Sie werden vor Ausführung über die
Mechanismen des jeweiligen Upstreams authentifiziert (APT-Signaturkette,
Upstream-Signatur, Nextcloud-Integritätsprüfung). Eine fehlgeschlagene Prüfung
verhindert die Installation; es gibt keinen ungeprüften Ausweichweg.

**Paketquellen.** Serveranbieter tragen meist eigene Spiegel ein. FamilienWölkchen ersetzt
sie bei der Installation, bei jedem U1-Update und vor jedem U2-Lauf durch die Hauptserver
des Debian-Projekts: `https://deb.debian.org/debian/` (trixie, trixie-updates) und
`https://security.debian.org/debian-security/` (trixie-security), jeweils main, contrib,
non-free und non-free-firmware, in `sources.list.d/familienwoelkchen-debian.sources` mit
`Signed-By` auf Debians Archivschlüssel. Andere Dateien mit Debian-Quellen werden einmalig
gesichert und entfernt, `sources.list` bleibt als Datei mit einem Hinweis bestehen;
Backports gehören nicht dazu. Die eigene Datei entsteht zuerst, sodass der Server nie ohne
Quellen dasteht. Quellen fremder Anbieter fasst FamilienWölkchen nicht an: Bei ihnen bricht
die Vorprüfung ab (Abschnitt 9.2).

Koordination statt eigener Updater: apt-daily, unattended-upgrades und native
App-Updater laufen nicht unkoordiniert, sondern werden vom Wartungsplan gesteuert,
damit keine Konflikte mit Backup, Restore oder Speicherschutz entstehen. Die
Installation schaltet dazu `apt-daily.timer` und `apt-daily-upgrade.timer` (über den
`unattended-upgrades` läuft) ab; Debian-Updates kommen ausschließlich im Wartungslauf
oder über die manuelle Sofortinstallation. Weil es damit keinen unabhängigen
Ersatzweg gibt, meldet die Überwachung, unabhängig vom Jobausführer, ein Problem mit
Benachrichtigung, wenn seit mehr als drei Tagen kein Debian-Updatelauf erfolgreich
abgeschlossen wurde. Nextclouds
Web-Updater ist deaktiviert; Aktualisierung erfolgt über den Wartungsplan mit den
unterstützten Upstream-Werkzeugen. Nextcloud-Hauptversionen werden nicht übersprungen,
nötige Hintergrundmigrationen werden abgewartet.

Vor der Ausführung prüft der Wartungsplan die aufgelöste Pakettransaktion:
keine Pakete aus nicht erlaubten Quellen, keine Entfernung von für FamilienWölkchen
nötigen Paketen und kein Wechsel außerhalb des erlaubten Versionsbereichs. Ein
solches Update wird zurückgestellt und sichtbar gemeldet. Maintainerskripte
signierter Debian-Pakete gehören zu deren geprüftem Inhalt.

Nach U2-Updates prüft FamilienWölkchen die Funktion der betroffenen Dienste. Ist
eine externe Komponente nach dem Update mit der installierten U1-Version nicht
mehr funktionsfähig, wird sie geordnet in den sicheren Zustand versetzt und das
Problem mit Abhilfe gemeldet.

Nextcloud-Server und Notizen-App aktualisiert der Wartungslauf mit eigenem
Checkpoint (Wartungsmodus, Datenbankauszug, Notizen-App) und Rückweg. Neuer
Programmcode liegt root-eigen unter `/opt/familienwoelkchen-nextcloud/VERSION`
und ist für Nextcloud nur lesbar: Verzeichnisse 0755, Dateien 0644, unabhängig von
der umask des Jobausführers (0077). Installation und U1-Update setzen diese Rechte
auch für vorhandene Versionen und Apps. Nextcloud-Updates melden eigene Ereignisse
(`NC_UPDATE_FEHLGESCHLAGEN`, `NC_UPDATE_ZURUECKGESTELLT`) mit dem gescheiterten
Schritt; ein erfolgreicher Debian-Lauf hebt sie nicht auf. Die Seite „Updates“ des
Adminbereichs und `familienwoelkchen update` zeigen das Ergebnis getrennt von den
Debian-Updates. Eine zurückgenommene Kombination aus Server- und Notizen-Version
versucht der nächtliche Lauf nicht erneut; eine neuere Version oder die manuelle
Sofortinstallation („Jetzt prüfen und installieren“, `familienwoelkchen update`)
versucht es wieder.

### 18.4 Ablauf ab 04:00 Uhr

Ein einzelner persistenter Wartungsplan in Europe/Berlin für U1 und U2. Keine
parallelen Paket-, Appupdate-, Restore-, Backup- oder widersprüchlichen
Speichereingriffe. Globale Sperre und nach Absturz wiederherstellbarer Jobstatus.
Verpassten Lauf zu einem sicheren Zeitpunkt nachholen; Sommerzeit darf keinen
doppelten Lauf erzeugen. Die Uhrzeit ist grafisch änderbar. Der erste Wartungslauf
findet am Tag nach der Erstinstallation statt, weil die Installation gerade die
aktuelle Freigabe und aktuelle Pakete eingerichtet hat; während einer Installation,
Wiederholung oder eines Updates plant der Wartungsplan nichts.

Reihenfolge:

1. Auf neue signierte U1-Freigabe prüfen, sie gegebenenfalls nach 18.2 vollständig
   verifizieren und nur zur Installation vormerken, wenn ihre Wartezeit abgelaufen
   ist. Ein neuer Komponentenrahmen gilt erst nach erfolgreicher Installation.
2. Verfügbare U2-Updates innerhalb des gültigen Komponentenrahmens ermitteln und
   über ihre Upstream-Mechanismen authentifizieren.
3. Ausgangszustand, Pakettransaktion, Upgradepfad, Speicherreservierung, Sicherung
   und Jobkonflikte prüfen. Ohne sicheren Migrationsrückweg zurückstellen.
4. Betroffene Dienste geordnet in Wartung setzen und den nachgewiesenen Checkpoint
   (Abschnitt 17.4) erstellen.
5. U1-Update installieren (falls vorhanden), danach U2-Updates. Konfiguration,
   Schemamigrationen und Funktionsprüfungen ausführen. Bei Erfolg installierte
   Versionen und gegebenenfalls Manifesthash sicher übernehmen.
6. Nach vorgenommenen Updates, die es erfordern, einmal kontrolliert neu starten;
   kein Leerlaufneustart.
7. Nach Boot Sicherheitsgrenzen, Dienste und Datenzustände erneut prüfen.

Die Funktionsprüfung nach Updates wartet je fester Unit bis zu 30 Sekunden, solange
sie startet; als ausgefallen (`U2_UPDATE_FEHLGESCHLAGEN` mit „dienst“) zählt, was
danach nicht läuft. Dienste, die planmäßig nicht laufen (nicht gewählte
Komponenten, Dovecot während einer Vollsicherung), prüft sie wie die
Ausfallüberwachung nicht.

Ein U1-Update, das die Firewall- oder SSH-Konfiguration ändern würde, wird nicht
unbeaufsichtigt installiert: Der Installer der neuen Freigabe erkennt das vor jeder
Änderung, das Update wird zurückgestellt und gemeldet, und der Betreiber installiert
es im Terminal mit der Bestätigung aus einer zweiten SSH-Verbindung (Abschnitt 9.4).
Ausgenommen sind feste Zeilen der Firewallvorlage, die den Zugang per SSH nicht
berühren können: das Set `komponenten_tcp` mit seiner Annahmeregel, die
Ausgangsregeln für das Konto der Onion-Instanz (Abschnitt 10.6) und für Prosodys
HTTP-Port auf lo (Abschnitt 10.7) und das Einbinden der Portdatei. Unterscheidet sich
die Firewall nur um diese Zeilen und Kommentare, lädt das Update sie mit vorheriger
Prüfung (`nft -c`) sofort und ohne Bestätigung; jede andere Änderung an Firewall
oder SSH verlangt sie weiter. Die Vorabprüfung vergleicht dabei auch, bevor das
Update neue Dienstkonten angelegt hat.
Eine Freigabe, deren Installation fehlschlug und zurückgenommen wurde, versucht der
automatische Wartungslauf nicht erneut; eine höhere Freigabe oder die manuelle
Sofortinstallation versucht es wieder.

Der Installer der neuen Freigabe läuft beim U1-Update im Jobausführer der
installierten Version und damit unter deren Speichergrenze (ab v1.5
`MemoryHigh=448M`, `MemoryMax=640M`; bis v1.4 `192M`/`256M`; kein Swap). Über
`MemoryHigh` wird ein Prozess nicht beendet, sondern gedrosselt, im schlimmsten Fall
bis zum Stillstand. Deshalb liest der Installer große Dateien (Freigabedateien,
Programm- und Etherpad-Archiv) nur gestreamt und setzt im Updateweg und bei Aufträgen
aus dem Adminbereich eine weiche Go-Speichergrenze von 96 MiB. In derselben Einheit
laufen Paketinstallationen (U2 mit `apt-get dist-upgrade`, Node.js bei der
Etherpad-Wiederwahl); dpkg-deb und der Seitencache der entpackten Dateien zählen dort
mit. Mit 192M/256M blieb das Entpacken von Node.js (294 MB) neben Installer und
Jobausführer im Drosseln stecken und endete nach elf Minuten im OOM-Kill mit halb
installiertem Paket (Laborbefund v1.5); daher die höheren Grenzen. Der Jobausführer
belegt sie nur während eines Auftrags. Die
Laborabnahme begrenzt jedes Update auf 20 Minuten (v1.2: der v1.2-Installer
hing zuvor im v1.0-Jobausführer, weil er das Etherpad-Bündel ganz einlas).
Die Vorprüfung einer bestehenden Installation wartet bis zu 150 Sekunden auf
die NTS-Synchronisierung von chrony, damit ein Update kurz nach einem Neustart
nicht an der Uhr scheitert; der Updater ab v1.1 wartet zusätzlich selbst, der
von v1.0 nicht.

Bei Fehler keine Erfolgsmeldung und kein Reboot mitten in einem defekten
Paket-/Migrationszustand. Nur wo nachgewiesen möglich den Checkpoint konsistent
zurücksetzen. Datenbankmigration und Code gemeinsam behandeln; ein bloßer
Nextcloud-Dateidowngrade ist kein Rückweg. Ist sichere Rückabwicklung nicht möglich,
betroffene Komponente geschlossen halten, konkrete Wiederherstellungshilfe anbieten
und andere Dienste soweit sicher weiterbetreiben.

**Anzeige während eines Updates.** Die Updates-Seite des Adminbereichs fragt den
Stand eines laufenden Wartungs- oder Updatejobs mit einem kleinen eigenen Skript
(nur `script-src 'self'`) alle fünf Sekunden ab, ohne sich neu zu laden. Antwortet
der Server nicht, bleibt die Seite stehen und zeigt, seit wann keine Antwort kommt,
den zuletzt bekannten Schritt und ob eine Unterbrechung dort zu erwarten ist
(Verwaltung angehalten ab dem Wartungscheckpoint bis zur Prüfung, geplanter
Neustart nach Updates); sobald der Server wieder antwortet, zeigt sie ohne Handgriff
den aktuellen Stand und am Ende das Ergebnis. Anmeldungen liegen nur im Speicher
der Verwaltungsdienste; hat das Update sie neu gestartet, antwortet der Stand mit
401 statt einer Weiterleitung, und die Seite bittet mit einem Link um eine neue
Anmeldung, um das Ergebnis zu sehen. Solange die Verwaltungsdienste
angehalten sind, beantwortet Caddy die drei Verwaltungsdomains mit einer schlichten
Wartungsseite, die sich alle zehn Sekunden neu lädt und aus einer vom Job
geschriebenen Seite (`/run/familienwoelkchen-wartung/index.html`, im tmpfs) nur
Schritt, Schrittzahl, Beginn und letzte Aktivität zeigt, keine Version und keine
Konten- oder Fehlerdetails; steht ein Neustart an, sagt sie das, bis der Neustart die
Seite entfernt. Ohne diese Seite antwortet Caddy dort mit einem kurzen Hinweis. Ohne Skript lädt sich die
Updates-Seite alle fünf Sekunden neu. Die Updates-Seite und das README empfehlen
`sudo familienwoelkchen update` im Terminal für alle, die jeden Schritt genau
verfolgen wollen, und sagen, dass beim Neustart auch eine SSH-Verbindung endet.

Manuelle Updates verwenden denselben Ablauf und dieselben Prüfungen. Im Terminal
gilt für manuelle und laufende automatische Updates die Fortschrittsanzeige nach
Abschnitt 9.6. Die Oberfläche
zeigt für U1 und U2 getrennt: verfügbar, geplant, läuft, erfolgreich, zurückgestellt,
abgelehnt oder fehlgeschlagen mit Ursache und Abhilfe.

### 18.5 Sicherheitsstatus und Herausgeberarbeit

U1-Updates setzen eine vom Herausgeber signierte Freigabe voraus. Der Entwickleragent
bereitet dafür nach Abschnitt 26 immer die konkreten Signier- und
Veröffentlichungsbefehle vor. Die Signierung findet ausschließlich unter Kontrolle
des Herausgebers statt. Eine bekannte Sicherheitslücke in U1-Bestandteilen
(einschließlich gebündelter Fremdkomponenten und einkompilierter Bibliotheken) ohne
passende Freigabe wird sichtbar als Handlungsbedarf angezeigt.

Lückenabgleich: Die Instanz gleicht einmal täglich im Fenster der Reputationsprüfung
(Abschnitt 16.3) Ökosystem, Name und Version ihrer U1-Bestandteile laut signierter
SBOM der installierten Freigabe mit der öffentlichen Schwachstellendatenbank osv.dev
ab, über deren HTTPS-API als gebündelte Abfrage. Übertragen werden nur diese Angaben,
keine Instanzkennung, Domain oder Nutzerdaten. Die Abfrage offenbart osv.dev, welche
Versionen auf dieser Server-IP laufen; README und Adminpanel erklären das. Ergebnisse:
betroffen (mit Kennung und Schwere), nicht betroffen, Fehler oder nicht prüfbar; ein
Fehler ist nie eine Entwarnung. Ein Fund erscheint als Handlungsbedarf mit Hinweis,
ob bereits eine höhere Freigabe gefunden wurde, und löst eine Benachrichtigung aus
(Abschnitt 16.4). Fehlalarme, etwa für nicht genutzte Codepfade, sind möglich und
werden so benannt. Der Abgleich ist im Adminpanel abschaltbar; dann zeigt das Panel
„nicht geprüft“.

**Betroffener Teil und Abhilfe.** Je Fund nennen Adminpanel und Warnmail den
betroffenen Teil von FamilienWölkchen: npm-Pakete gehören zu Etherpad (Pads),
Go-Module je nach Modul zu allen eigenen Diensten (Standardbibliothek und
Ergänzungsbibliotheken), zum DNS-Filter der VPN-Geräte, zum Mailserver, zu den
Sicherungen, zur Anmeldung an den Verwaltungen (TOTP) oder zu den Datenbanken der
eigenen Dienste; ein Test hält die Zuordnung für alle Module in `go.mod`
vollständig. Dazu steht je Fund, ob ein Update auf dem Server genügt oder eine neue
Version von FamilienWölkchen nötig ist. Alle U1-Bestandteile kommen nur mit einer
signierten Freigabe; „per Update auf dem Server“ gilt deshalb genau dann, wenn
bereits eine höhere, vollständig geprüfte Freigabe bereitliegt (Abschnitt 18.4) und
deren SBOM den Bestandteil nicht mehr oder ohne eine der Kennungen enthält. Diese SBOM
prüft der Abgleich erneut gegen den Release-Schlüssel und fragt sie mit ab. Das
Ergebnis („update“ oder „version“) ist Parameter von `LUECKE_GEFUNDEN`; ändert es
sich, entsteht eine neue Benachrichtigung.

**Nicht einkompilierte Go-Pakete.** Die SBOM jeder Freigabe nennt je Go-Modul die
tatsächlich ins Programm gelinkten Pakete (Eigenschaft `familienwoelkchen:go_pakete`,
ausgelesen aus der Symboltabelle des Programms). Nennt osv.dev für eine Kennung die
betroffenen Pakete, und ist keines davon enthalten, zählt die Kennung als ungenutzt:
Das Panel führt sie gesondert als „kein Handlungsbedarf“, sie löst weder Handlungsbedarf
noch Mail aus. Ohne Paketangabe gilt eine Kennung als genutzt.

**Weniger Angriffsfläche im Etherpad-Bündel.** Etherpad läuft mit SQLite; die
übrigen Datenbanktreiber und pac-proxy-agent (nur für PAC-Proxys, die der Dienst ohne
Netz nie nutzt) entfernt `etherpad/abhaengigkeiten/overrides.yaml` mit „'-'“ samt
ihren Abhängigkeiten. `tools/release etherpad-lockfile` streicht sie dabei auch als
aufgelöste optionale Peers aus der Lockfile, ohne andere Versionen zu verschieben;
der Bündelbau bricht ab, falls eines davon doch installiert würde.

Bestandteile auf dem Server einzeln zu aktualisieren, ist für U1 bewusst nicht
vorgesehen: Go-Bibliotheken sind ins signierte Programm einkompiliert, und npm-Pakete
direkt aus der Registry nachzuladen, öffnete den Server für Angriffe über die
Lieferkette; jede Änderung kommt deshalb nur geprüft und signiert. Debian-Pakete (U2) sind nicht Teil dieses Abgleichs; sie werden
über ihre eigenen Sicherheitsquellen schnellstmöglich aktualisiert.

Bei Platz-, Quellen-, Signatur-, Versions- oder Migrationsproblemen den Grund
persistent über die sicheren Ereigniscodes festhalten. Bei konkret bekanntem
kritischem Risiko muss ein geprüfter signierter Sicherheitsplan eine betroffene
öffentliche Funktion gezielt begrenzen können. Kein pauschales Abschalten aller
Dienste bei beliebigen unbekannten Fehlern.

## 19. Festplattenschutz von 4 bis 2 GiB

### 19.1 Messung und Vorbeugung

Freien für unprivilegierte Dienste nutzbaren Platz und Inodes überwachen, Standard
alle fünf Sekunden. Entscheidend sind zusätzlich synchrone Reservierungen und
harte Budgets vor Schreibannahme; die Überwachung allein kann eine sehr schnelle
Plattenfüllung nicht verhindern. Alle schreibenden Komponenten zählen mit, auch
DB-WAL, Journal, Cache, temporäre Uploads, Queue, Sicherungen und Updatepakete.
Schreibverweigerung muss eine verständliche fachliche Antwort auslösen.

Jede Quelle hat ein festes Budget; der globale Prüfer reserviert angekündigte
zusätzliche Belegung atomar. Eine neue Platte darf nicht durch die initiale
Budgetberechnung bereits unter der Sicherheitsreserve liegen. Passt das vorgesehene
Profil nicht, Installation sofort vor Datenaufnahme mit konkreter Hilfe abbrechen;
keine Komponente stillschweigend weglassen und die Reserve nicht reduzieren.

### 19.2 Zustandsautomat

| Zustand | Nutzbarer freier Platz | Maßnahmen zusätzlich zu vorherigen Stufen |
|---|---|---|
| D0 normal | mindestens 4 GiB | Normalbetrieb innerhalb aller Budgets und Reservierungen |
| D1 geschützt | unter 4 GiB | Nextcloud-Schreibzugriffe einschließlich Hintergrundwachstum sperren; neue lokale Archive und Updates ohne ausreichende separate Reservation nicht beginnen; klare Warnung |
| D2 eingeschränkt | unter 3,5 GiB | Neue Pads sperren, Listen-/Index-Neubauten und weitere nicht nötige Wachstumsjobs pausieren; bestehendes gültiges Filterset behalten; nur sicher entbehrliche temporäre Daten bereinigen |
| D3 kritisch | unter 3 GiB | Padbearbeitung geordnet sperren und bei weiterem Wachstum Etherpad geordnet stoppen; neue Mailannahme und Versand vor endgültiger Annahme temporär zurückweisen; IMAP bleibt nutzbar, damit Nutzer durch Verschieben und Löschen Platz schaffen können (Zuwachs begrenzt das Postfachkontingent, ab D4 ist Mail angehalten); bestehende Queue nach außen leeren, soweit sicher; Statistikpersistenz auf begrenzte Aggregate reduzieren |
| D4 Notbetrieb | unter 2 GiB oder bevor Datenbankkonsistenz gefährdet wird | Noch schreibende Datendienste und betroffene Datenbanken geordnet stoppen; Adminstatus, SSH, Firewall und möglichst VPN/DNS ohne neue Persistenz erhalten; kein direkter DNS-/Tor-Fallback |

Bei unerwartetem massivem Wachstum dürfen Stufen unmittelbar übersprungen werden.
Eine Komponente ohne weitere Schreibquelle muss nicht nur wegen ihres Namens
abgeschaltet werden. Die Prüfung folgt tatsächlichen Schreibquellen. Ein kleiner
fester ausschließlich für Betriebsmeldungen reservierter Bereich darf nicht für
Nutzdaten freigegeben werden. Inodenmangel und ENOSPC müssen denselben sicheren
Pfad auslösen, auch wenn der Bytewert noch groß aussieht. Schwellen der freien Inoden:
D1 unter 100 000, D2 unter 75 000, D3 unter 50 000, D4 unter 25 000; es gilt jeweils
die strengere der beiden Stufen aus Platz und Inoden. Ein gemeldeter Schreibfehler
„kein Platz“ (ENOSPC) führt sofort zu D4.

Keine Löschung von Nextcloud-Dateien, nicht abgelaufenen Pads, angenommenen
Mails oder noch gültigen Backups zur bloßen Platzgewinnung. Sicher entbehrlich
sind verwaiste temporäre Uploads, bereits abgelaufene Archive, obsolete geprüfte
Installationsdownloads und nach aktiver Umschaltung nicht mehr benötigte alte
Filterartefakte. Backupfristen und letzte gültige Filter dürfen nicht versehentlich
als „Cache“ umgangen werden.

Rückkehr mit Hysterese: Schwelle einer weniger strengen Stufe plus 512 MiB
(bei Inoden plus 12 500) muss mindestens fünf Minuten stabil überschritten sein. Dienste dann einzeln prüfen
und freigeben. Nach D4 vor Wiederaufnahme Datenbank-/Dateisystemzustand und Jobs
prüfen; kein unkontrollierter gleichzeitiger Neustart aller Schreiber. Nach Reboot
zuerst gemessenen Schutzzustand herstellen und erst danach öffentliche Schreibzugriffe erlauben.

## 20. Ressourcenprofil und konkrete Referenzprüfung

### 20.1 Planungsbudgets

Die folgenden Werte sind Arbeitsbudgets für das vollständige Profil, keine Messwerte
und keine Behauptung bestimmter Upstream-Mindestwerte. S0 misst sie und legt dem
Herausgeber gemessene Korrekturen zur Zustimmung vor (Abschnitt 22.1), bevor ein
Profil als unterstützt gilt. MemoryHigh ist die erste Druckgrenze, MemoryMax die letzte
Begrenzung; die Summe individueller Maximalwerte ist kein Nachweis eines passenden Gesamtsystems.

| Bereich | Angestrebter Arbeitsspeicher im normalen Referenzbetrieb |
|---|---|
| Betriebssystem, Kernel und Reserve | mindestens 384 MiB Gesamtreserve einplanen |
| Nextcloud/PHP und lokaler Webserver | ungefähr 384 MiB bei begrenzter Workerzahl |
| Nextcloud-Datenbank/Cache | ungefähr 192 MiB |
| Etherpad | ungefähr 320 MiB (S0 gemessen: 237–337 MiB) |
| DNS/Filter gemeinsam | ungefähr 256 MiB (S0 gemessen mit den sechs Listen und kompakter Tabelle: 75–109 MiB einschließlich unbound; S6 gemessen mit sieben Listen und 1,34 Mio. Regeln: Filter 60 MiB im Betrieb, Spitze 203 MiB beim Neuaufbau, unbound 17–19 MiB; Grenze des Filters `MemoryMax` 256 MiB, in T26 auf der Standardreferenz erneut gemessen; Rest ist Reserve für den Listenwechsel) |
| Tor | ungefähr 96 MiB (S7 gemessen im Labor mit zwei Tor-Geräten: 27 MiB, Zustand 8,2 MiB auf Platte; Grenze `MemoryMax` 128 MiB, in T26 auf der Standardreferenz erneut gemessen) |
| Mailserver (Postfix, Dovecot, DKIM/Policy, Adapter) | ungefähr 192 MiB |
| Eigene Verwaltung, Schutzschichten und TLS | ungefähr 192 MiB (S2 gemessen: drei Verwaltungsdienste je etwa 15–17 MiB RSS, Caddy 48 MiB, Broker 13 MiB, zusammen etwa 110 MiB im Leerlauf; während einer Passwortprüfung, systemweit höchstens eine gleichzeitig, kurzzeitig etwa 175 MiB; S3 gemessen (cgroup-Speicher): zusätzlich Überwachung etwa 12 MiB und Protokollauswertung etwa 14 MiB, Broker 16 MiB, zusammen etwa 140 MiB im Leerlauf; der Jobausführer läuft nur bei Bedarf) |
| Lernspiele (10.5) | ungefähr 32 MiB im Leerlauf, kurzzeitig etwa 64 MiB mehr während einer Passwortprüfung (Argon2id, höchstens eine gleichzeitig im System); Grenzen `GOMEMLIMIT` 112 MiB, `MemoryHigh` 144 MiB, `MemoryMax` 192 MiB; gemessen in [docs/v1.8/labor](docs/v1.8/labor) |
| XMPP (10.7) | Planung 128 MiB (2 GB) bzw. 160 MiB (4 GB) für Prosody mit wenigen Dutzend Konten; Grenze `MemoryMax` 160 MiB, PIN-Seite `MemoryMax` 64 MiB (Go, im Leerlauf etwa 10 MiB); im Labor von v2.0 zu messen |
| GPS (10.8) | Planung 96 MiB für Ortungsdienst und Verwaltung; Grenze des Ortungsdienstes `MemoryHigh` 64 MiB, `MemoryMax` 96 MiB (Kartenkacheln im Seitencache zählen mit und sind verdrängbar); gemessen in [docs/v2.6/labor](docs/v2.6/labor/README.md) |
| Podcast-Abruf der Werkzeuge (10.1) | im Leerlauf 0 MiB (Prozesse nur bei Bedarf, `pm = ondemand`); höchstens drei PHP-Prozesse mit je 32 MiB PHP-Speicher, Grenze `MemoryMax` 128 MiB |

Nicht alle genannten Zielwerte sind beliebig gleichzeitig ausschöpfbar. Gesamt-
RSS, geteilter Cache und Kernelverbrauch sind zusammen zu messen. Anfangs begrenzte
PHP-Worker, ein Mailworker und begrenzte Hash-/Download-/Bereinigungsparallelität.
Keine Compiler, Node-Paketinstallation oder großen Builds im Produktivbetrieb.
Wartung darf im akzeptierten Fenster Schreiber vorübergehend pausieren, um
Speicherpeaks zu vermeiden, muss diese Pausen aber zeigen und sauber auflösen.

Standardprofil ist das vollständige Profil auf ungefähr 4 GB RAM. Damit es dort
reichlich Reserve hat und das reduzierte Profil auf 2 GB möglichst viele Komponenten
behält, werden in S0 und S9 in dieser Reihenfolge Sparmaßnahmen gemessen und
angewendet, ohne Sicherheitsregeln zu lockern:

1. PHP-FPM für Nextcloud mit wenigen Workern und begrenztem Opcache/APCu.
2. MariaDB mit kleinen Puffern, abgestimmt auf drei Nutzer.
3. DNS-Filterlisten dedupliziert und speichersparend gehalten; reicht das nicht,
   kleinere Varianten derselben Listen als Standard dokumentiert vorschlagen.
4. Etherpad (Node.js) und Tor mit festen Speichergrenzen.
5. Begrenzter zram-Bereich nach Abschnitt 8.2.

Der Messbericht nennt den RAM-Bedarf des vollständigen Profils, die Ersparnis je
abwählbarer Komponente (Abschnitt 3.3.1) und die auf 2 GB unterstützte
Komponentenauswahl. Passt das vollständige Profil schon auf 2 GB, wird das ebenfalls
ausgewiesen. Passt es nicht in 4 GB, wird das offen dokumentiert und dem Herausgeber
ein größeres Standardprofil vorgeschlagen.

Messung S0 (lokale VM, synthetische Last, ohne die noch nicht vorhandene eigene
Verwaltung; Bericht in docs/s0/teilpaket-c.md): Auf 4 GB waren im Leerlauf 1065 MiB
und unter Last höchstens 1378 MiB belegt, auf 2 GB 790 bzw. 1065 MiB, jeweils ohne
Swap und ohne OOM. Das vollständige Profil passt damit vorläufig auch auf 2 GB; die
2-GB-Auswahl umfasst alle wählbaren Komponenten mit kleineren Einstellungen:
MariaDB-Pufferpool 64 MiB statt 128 MiB, vier statt sechs PHP-Worker, Opcache 64 statt
96 MiB, Etherpad-Heap höchstens 256 statt 512 MiB. Etherpad-Heap unter etwa 256 MiB
führt unter Last zum Abbruch und ist nicht zulässig. S9 bestätigt die Werte mit
eigener Verwaltung und Referenzlast.

RAM-Schwellen der Vorprüfung (gemessen als MemTotal): vollständiges Profil ab
3,5 GiB, 2-GB-Auswahl ab 1,75 GiB, darunter Abbruch.

Plattenplanung erfasst tatsächlichen OS-/Codebedarf, das bei der Installation
gewählte Nextcloud-Volume (Abschnitt 10.3; Nutzungsziel ungefähr 20 GB, mindestens 5 GB),
die Summe der Postfachkontingente (Standard 1 GB je Postfach),
alle Komponentenbudgets, temporäre Transaktionskopien, alte/neue Releaseartefakte,
Wartungscheckpoint und mindestens 4 GiB Reserve. Nicht mit vermuteter starker
Kompression von Bildern oder Videos rechnen. Die 40-GB-Eignung ist mit schwer
komprimierbaren Testdaten nachzuweisen. Keine lokale Vollkopie dieser Nutzdaten.

Arbeitsbudget der Erstinstallation, gemessen als für unprivilegierte Dienste
nutzbarer Platz auf dem Dateisystem von `/var/lib`. Alle Werte stehen nur im
Komponentenregister `internal/bedarf`; Vorprüfung, Installer, Update und
Adminbereich rechnen damit, und ein Test hält diese Tabelle gleich (Begründung der
festen Posten in [docs/s1/plattenplan.md](docs/s1/plattenplan.md)):

| Posten | Budget |
|---|---|
| Programme, Pakete und Komponenten | 3,0 GiB |
| Freigabeartefakte alt/neu, Updatepakete, Wartungscheckpoint | 3,0 GiB |
| Datenbanken, Ereignisse, Filterlisten, Warteschlange | 1,5 GiB |
| Sammelpostfach (Standardkontingent 1 GB) | 0,9 GiB |
| Sicherheitsreserve des Festplattenschutzes | 4,0 GiB |
| Spielraum während der Einrichtung | 0,5 GiB |
| Je gewählter Komponente: Nextcloud (mindestens 5 GB, Größe bei der Installation gewählt) | 4,7 GiB |
| Je gewählter Komponente: Etherpad, Tor-Freigaben, XMPP (je 500 MB) | je 0,5 GiB |
| Je gewählter Komponente: GPS (Karte, geladen nach der Einrichtung) | 1,4 GiB |
| **Summe ohne wählbare Komponenten** | **12,9 GiB** |
| **Summe nur mit Nextcloud (Mindestgröße)** | **17,6 GiB** |
| **Summe mit allen Komponenten (Nextcloud Mindestgröße)** | **20,4 GiB** |

Zusätzlich mindestens 500 000 freie Inodes.

Im Betrieb sollen die Posten außer Programmen, Volumes und Spielraum frei bleiben
(9,4 GiB). Kommt ein Speicherbereich hinzu, ist das Bedingung. Bei Update, Reparatur und
Abwahl ist es eine Warnung (`PF_RES_PLATTENPLAN`); abgelehnt wird erst unter der harten
Untergrenze von 4,5 GiB, der Sicherheitsreserve mit Spielraum. Sonst ließe sich auf einem
knappen Server weder etwas reparieren noch durch Abwahl Platz gewinnen.

### 20.2 Referenzlast und Zielwerte

Standardreferenz: saubere VM mit ungefähr zwei vCPU, 4 GB RAM und 40-GB-Datenträger,
Debian 13 amd64, beim Referenzanbieter Hetzner auf dem kleinsten passenden amd64-Typ;
der konkrete Typ steht im Testbericht. arm64 ist funktional in einer emulierten
ARM-VM abgenommen; Referenzmessungen auf ARM-Hardware gibt es nicht. Reduzierte Referenz: dieselbe Plattform mit
2 GB RAM und der gemessenen 2-GB-Auswahl. Die Referenzläufe nutzen IPv4 und IPv6.
Betrieb nur mit IPv4 (auch mit der 2-GB-Auswahl) ist vorgesehen und theoretisch
möglich, unter Referenzlast aber nicht getestet; geprüft sind dafür nur Vorprüfung
und Installation ohne IPv6 (T29). Die Referenzmessungen stammen von einem Testserver
beim Referenzanbieter Hetzner (S9); Entwicklung und alle weiteren Prüfungen laufen
auf lokalen VMs mit denselben Eckwerten (Abschnitt 22.3).
Mindestens ein Installations- und Funktionsdurchlauf auf einer lokalen generischen
KVM-VM weist die Anbieterunabhängigkeit nach; einen zweiten Cloud-Anbieter gibt es im
Test nicht. Versionen, tatsächlich nutzbarer RAM/Platte und Netzwerkbedingungen
im Testbericht festhalten. Drei Konten und ein weitgehend gefülltes Nextcloud-Volume
mit synthetischen Dateien (auf 40 GB Platte lässt der Plattenplan etwa 15 GB zu;
geprüft werden 11 bis 14 GB), alle Standardlisten sowie alle aktivierten Dienste
einschließlich Tor und Mail.

Mindestens prüfen:

- Gleichzeitiges Schreiben dreier Etherpad-Editoren und ein Nextcloud-Sync mit
  mehreren kleinen sowie einer großen Datei; parallel Verwaltungsaufrufe.
- Zwei VPN-Peers, einer normal und einer Tor, mit kontrollierten Testzielen;
  mindestens 20 lokale DNS-Anfragen pro Sekunde im Lastfenster.
- Mindestens fünf synthetische eingehende und fünf ausgehende Mails inklusive
  IMAP-Abruf, Antwort mit Absenderkorrektur und zeitweisem TLS-Ausfall einer
  kontrollierten Gegenstelle.
- Begrenzter separater Angriffsfall gegen Login/Padneuanlage, ohne fremde Systeme
  zu belasten; einzelne Dienste dürfen drosseln, andere nicht durch globales OOM sterben.
- Listenaktualisierung, Datenbankwartung, Softwareupdate, Reboot und direkter
  Backupstream mit repräsentativer Datenmenge als gesonderte Spitzenlastfälle.

Ziel im normalen Referenzfenster: kein Host-OOM, keine Datenbeschädigung, keine
verbotene Persistenz, keine unkontrollierte Queue-/DB-Zunahme, im Leerlauf
mindestens 256 MiB MemAvailable und 4 GiB freier nutzbarer Plattenplatz. Einfache
Verwaltungsseiten p95 unter zwei Sekunden bei dokumentierter Netzwerkbedingung,
ohne TOTP-Eingabezeit; Lastdrosselung ausdrücklich kennzeichnen. VPN- und Tor-
Durchsatz messen und veröffentlichen, keine vom Tor-Netz unabhängige feste
Geschwindigkeit garantieren. Dauerprüfung mindestens 24 Stunden mit allen
Bereinigungs-/Statistikjobs; Zeitfristen zusätzlich mit kontrollierter Uhr testen.
Die 24-Stunden-Dauerprüfung gilt für die Standardreferenz. Der Nachweis der
2-GB-Auswahl ist ein verdichteter Lauf von mindestens fünf Stunden mit derselben
Dauerlast und allen Spitzenlastfällen in kürzeren Abständen, einschließlich
Softwareupdate und Neustart; nächtliche Jobs deckt dort der Wartungsjob als
Spitzenlastfall ab.

Wenn diese Ziele nicht erfüllt sind, nennt der Bericht Engpass, Messwerte und
mögliche Abhilfe. Mehr RAM/Platte darf als notwendige Empfehlung erscheinen;
die 2-GB-Auswahl darf nicht ohne Nachweis beworben werden. Keine heimliche
Reduktion des Funktionsumfangs oder der vorgeschriebenen Sicherheitsregeln.

## 21. Datenmodell und interne Schnittstellen

### 21.1 Getrennte logische Datenspeicher

Eigene Tabellen benötigen stabile IDs, Fremdschlüssel, Transaktionen, versionierte
Migrationen und begrenzte Indizes. Dateipfade sind keine frei wählbaren Primärschlüssel.

| Speicher | Mindestobjekte/Felder |
|---|---|
| Je Verwaltung separat | credential(id, password_hash, must_change, totp_secret_protected, last_accepted_step, credential_version), recovery_code(credential_id, verifier, consumed_at), schema_version |
| Betrieb | setting, job(id, kind, component, state, progress, safe_error_code, timestamps), event(code, component, severity, first_seen, last_seen, count, resolved), metric_minute, reputation_result, vuln_result(component, ecosystem, version, state, ids, severity, checked_at), backup_manifest, last_full_backup_at, release_state(installed_version, installed_manifest_sha256, highest_authenticated_version, highest_manifest_sha256), release_candidate(version, manifest_sha256, first_authenticated_at, scheduled_at), notification(event_code, last_sent_at, recipient_state), rootgeschützter Release-Public-Key und Fingerprint |
| Mail | domain(id, name, is_primary, accepting, catchall_enabled, verified, created_at, status), alias(id, domain_id, localpart, origin, blocked, mailbox_id, created_at, last_incoming, received_count, sent_count), mailbox(id, kind, alias_id, password_verifier, credential_version, quota_bytes, daily_send_limit, default_sender_alias_id, created_at), sender_map(message_id_verifier, alias_id, expires_at), send_counter(mailbox_id, berlin_day, count), smtp_check(direction, state, checked_at), spam_counter(kind, day, count), kurze Zustelljobs; Mailinhalte im Postfachspeicher von Dovecot |
| VPN | peer(id, name, public_key, tunnel_addresses, mode, created_at, expires_at, revoked_at, last_handshake), traffic_hour(peer_id, hour_utc, rx_bytes, tx_bytes, quality), dns_bucket, filter_source, resolver |
| Lernspiele | konto(id, name, grundform, pruefwert, erstellt, deaktiviert, version), tag(konto, app, tag, anzahl), ee_aufgabe(konto, aufgabe, beantwortet, richtig, falsch, zuletzt_richtig, fehlerwert), ee_stand(konto, gesamt, abzeichen, sterne), erd_frage(konto, frage, zuletzt_richtig, beantwortet, richtig), erd_stand(konto, gesamt, krone_sw, krone_silber, krone_gold), erd_abzeichen(konto, variante, tag), stapel(id, bezeichnung, erstellt, gueltig_bis, anzahl, widerrufen), code(pruefwert, stapel), schema_version |
| Etherpadintegration | pad_meta(pad_id, created_at, last_edit_at, expires_at, locked_at), pad_month_count(pad_id, berlin_month, count); eigentliche Inhalte/Revisionen im unterstützten Etherpad-Backend |

Keine persistenten Tabellen für Sessions, Rate-Limits mit öffentlichen IPs,
Client-Endpointverläufe, einzelne DNS-Abfragen oder einzelne Webaufrufe. Keine
automatische Aufnahme von Framework-Requestobjekten in Ereignisse. Eigene SQLite-
WAL-/Tempdateien zählen zum jeweiligen Budget und zum Datenschutztest.

### 21.2 API-Vertrag eigener Oberflächen

Zustandsänderungen sind Formular-POSTs der jeweiligen Oberfläche mit festem
Feldschema (unbekannte oder doppelte Felder abgelehnt), Bodylimit, Sitzung, CSRF-Token,
Origin-Prüfung und objektbezogener Autorisierung; die Oberflächen brauchen dafür kein
JavaScript. Versionierte lesende Schnittstellen liegen unter /api/v1 mit derselben
Ursprungshostprüfung und getrennten Authentifizierung wie die Oberfläche. JSON-Mutationen
unter /api/v1 gibt es nur dort, wo ein Programm sie braucht (etwa Jobstatus oder
Jobabbruch), dann mit JSON-Schema, Bodylimit, CSRF und objektbezogener Autorisierung.
Liste/Detail jeweils paginiert mit festen Maximalgrößen. Keine uneingeschränkten SQL-,
Dateisystem- oder Shell-APIs. Die Tabelle nennt die Funktionen je Oberfläche,
unabhängig davon, ob sie als Formular oder als /api/v1-Endpunkt angeboten werden.

| Host | Lesende Funktionen | Zustandsänderungen |
|---|---|---|
| admin | status, metrics, components, events, jobs, backup manifests, reputation, Lückenabgleich, gefundene Freigaben mit Termin, Benachrichtigungen, Padsuche nach exaktem Namen, Impressumtext | selftest job, update job (auch sofortige U1-Installation), backup job, restore job, Pad sperren/entsperren/löschen, Komponenten wählen/abwählen, U1-Verzögerung, Benachrichtigungsempfänger und -arten, Frist der Backup-Erinnerung, Lückenabgleich an/aus, Impressumtext, sichere Produktsettings |
| mail | domains, DNS-Prüfstatus, Port-25-Status, aliases, Postfächer mit Belegung, Kontingent und Versandgrenze, Einstellungen für Mailprogramme, aggregate statistics | Domain hinzufügen/verifizieren/entfernen (Hauptdomain nicht entfernbar), Annahme aktivieren/deaktivieren, Catchall an/aus, Alias anlegen, Alias sperren/entsperren, nie benutzten Alias löschen, Alias-Postfach anlegen/entfernen, Postfachzugangsdaten neu erzeugen, Kontingent und Versandgrenze je Postfach, Standardabsender des Sammelpostfachs, DNS-Prüfung anfordern, Port-25-Prüfung und Prüfadresse für eingehende Erreichbarkeit anfordern; nie Mailinhalte lesen |
| vpn | peers, traffic, DNS totals, lists/resolvers, Zustand der Anbieter-Verbindung ohne Schlüssel, Anleitungen | Peer anlegen/widerrufen/befristen/Modus wechseln, Listen/Resolver ändern, kontrolliert aktualisieren, Anbieter-Verbindung hinterlegen/ersetzen/entfernen |
| Alle drei | eigener begrenzter Login-/Einrichtungs-/Sitzungsstatus | login, logout, Erstwechsel, TOTP-Einrichtung/-Ersetzung, Codeersetzung; nie fremde Credentials lesen |

Geheimnisse aus üblichen GET-Antworten ausschließen. Downloads sind dedizierte
autorisierte Funktionen mit no-store, sicherem Content-Disposition und begrenzter
Gültigkeit, keine öffentlich zugänglichen statischen Assets. Fehlerantworten
enthalten stabilen Code, deutsche Meldung und gegebenenfalls Job-ID, keinen Stacktrace.
Jobs nehmen keine frei wählbaren Programme oder Argumentlisten an. Fortschritt
per begrenztem Polling oder authentisiertem Eventstream ohne neue Trackingkennung.

### 21.3 Jobautomat

queued → preflight → running → verifying → succeeded. Zusätzlich failed,
cancel_requested/cancelled und gegebenenfalls rolling_back/rolled_back.
Nicht abbrechbare Migrationsabschnitte klar kennzeichnen; ein Benutzerabbruch
darf keine halbe Datenbankmigration erzwingen. Wiederanlauf nach Crash anhand
eines dokumentierten Checkpoints, keine erneute automatische Ausgabe derselben
Geheimnisse oder doppelte Anwendung einer nicht idempotenten Operation.

**Installer und Jobausführer schließen sich aus.** Der Jobausführer hält während seines
ganzen Laufs, auch beim Aufräumen vor dem ersten Auftrag, die Sperre
`/run/familienwoelkchen-jobs.lock` (`flock`; der Kernel gibt sie beim Prozessende frei).
Ist sie belegt, endet er ohne Änderung; der Timer versucht es in der nächsten Minute. Der
Installer nimmt sie, bevor er den Installationszustand liest, wartet dabei auf einen
laufenden Auftrag und nennt ihn, und nimmt danach seine eigene Sperre
(`/run/lock/familienwoelkchen-install.lock`), die auch eine Wiederherstellung hält.
Läuft eine Wiederherstellung oder ein Vollbackup, beginnt er nicht. Einen Installer, den
der Jobausführer selbst startet, kennzeichnet dieser in der Umgebung
(`FW_JOBAUSFUEHRER=1`). `--vorpruefung` und `--check` nehmen keine Sperre. Unvollständige
Verzeichnisse (`.neu`) entfernt der Jobausführer nur unter seiner Sperre, also nie,
während ihr Erzeuger noch arbeitet.

Ein wartender Auftrag nennt im Terminal und unter „Selbsttest“ den laufenden Auftrag
oder die Installation, auf die er wartet.

## 22. Entwicklungsstufen und Abnahmekriterien

Steht in [PROZESS.md](PROZESS.md), Abschnitt 22 mit den Unterabschnitten 22.1 bis 22.6.

## 23. Verbindlicher Testkatalog

| ID | Test und erwartetes Verhalten |
|---|---|
| T01 | Alle Hostnamen mit gültigem TLS, Port 80 geschlossen, fremde Hostheader abgewiesen, Zertifikatserneuerung über vorgesehenen Challengepfad; keine unverschlüsselten internen Netzwerkwege außerhalb der erlaubten Grenzen |
| T02 | Passwort-SSH und Keyboard-interactive abgewiesen, bekannter Key funktioniert; Firewall-/SSH-Änderungsabbruch erzeugt keinen Lockout oder Passwortfallback |
| T03 | Je Komponente Crash/Stop/RAM-Limit auslösen; andere Fachkomponenten bleiben erreichbar; Reboot stellt sichere Abhängigkeiten wieder her |
| T04 | Initialkennwort nur einmal ausgegeben, Wiederholungsinstallation rotiert nichts; Erstwechsel der Verwaltungszugänge; 20-Zeichen-Prüfung auch per Nextcloud-API/WebDAV; keine wiederherstellbare Anmeldepasswortkopie |
| T05 | TOTP-Einrichtung abgebrochen/bestätigt; Replay, Zeitfenster, konkurrierender Verbrauch desselben Wiederherstellungscodes und Ersetzung aller Codes; keine Passwort-only-Verwaltung nach Faktorentfernung |
| T06 | Eindeutige synthetische IPv4/IPv6-, User-Agent-, Query-/Secret-Marker bei Erfolg, Fehler, Proxyabbruch, Mail und SSH einspeisen; nach Flush/Reboot alle persistenten DBs, WAL, Logs, Tempfiles und Backups auf verbotene betriebliche Speicherung prüfen; Nutzinhalte, erlaubte SMTP-Queue und die Ausnahmen aus Abschnitt 8.1 (Nextcloud-Gerätenamen, eigene Received-Zeile) separat klassifizieren; eine beendete Live-Diagnose hinterlässt keine Daten |
| T07 | CSRF, Cross-Origin, Hostheader, IDOR, SSRF/Redirect/Rebinding, Path-/Archiv-/Symlink-Traversal, Shellmetazeichen, falsche Typen, übergroße Bodies und fremde Socket-UID prüfen; keine fremde Komponente oder Rootoperation erreichbar; IPv6-Versuche aus einem /64 teilen ein Kontingent; bei ausgeschöpftem öffentlichem Kontingent bleibt die Anmeldung über den WireGuard-Tunnel möglich, ohne Passwort- oder TOTP-Prüfung zu lockern |
| T08 | U1-Updates sowie Debian- und Nextcloud-Updates (U2) jeweils mit vollständigem Erfolg, ungültiger Herausgeber- bzw. Upstream-Signatur, sehr alter, aber gültiger Freigabe (wird installiert), Paket aus nicht erlaubter Quelle, Hauptversion außerhalb des Komponentenrahmens, unterbrochenem Download, fehlendem Platz, kaputter Migration und Reboot prüfen; kein behaupteter Checkpoint ohne sicheren Rückweg; U1-Verzögerung ab erstem Sichten, höhere Freigabe in der Wartezeit ersetzt die ältere, 30-Tage-Obergrenze, gefälschte Veröffentlichungszeit verkürzt nichts, manuelle Sofortinstallation, Neuinstallation ohne Verzögerung; Installation aus lokalen Dateien mit denselben Prüfungen |
| T09 | Alle Speicherstufen, schnelle parallele Uploads, Inodenmangel, Queue-/DB-WAL-Spitzen und Wiederanlauf prüfen; Nextcloud verbraucht nie die 4-GiB-Reserve durch eigene angenommene Writes |
| T10 | hausmeister/Notes, sichere Erstanmeldung, Mindestlänge, deaktivierter Papierkorb und Versionen; Löschung verschwindet live, keine liegengebliebenen Uploadreste oder unbemerkten IP-Versuchstabellen |
| T11 | Pad direkt neu öffnen, gemeinsam ändern, nur lesen, Ablauf mit Monatsende/Schaltjahr/Sommerzeit, gleichzeitig schreiben/löschen und Reboot; alle Inhalte/Revisionen entfernt, Frist nicht durch Lesen verlängert; unbearbeitetes Pad nach 24 Stunden entfernt, erste echte Änderung setzt die Zwei-Monats-Frist; Admin-Sperre wirkt sofort auch auf offene Editorverbindungen, gesperrter Name wird nicht neu angelegt, Entsperren stellt her; Admin-Löschung entfernt vollständig; beides nur mit frischer Bestätigung |
| T12 | Fensterwechsel nach 28 Tagen, Nullwerte, Ranggleichstand und gelöschte Pads; korrekte Topliste ohne Besucherkennungen und ohne Links zu gelöschten Inhalten |
| T13 | Clientkonfiguration/QR, IPv4/IPv6 sowie Server ohne IPv6 (IPv6 im Tunnel geschlossen gesperrt), Peeradressspoofing, Peer-zu-Peer, private Hostnetze, sofortiger Widerruf/Ablauf einschließlich bestehender Verbindungen und Zählerreset prüfen |
| T14 | Alle Listenformate, unverfügbare/leere/manipulierte/zu große Quelle, atomarer Wechsel, DoH-Zertifikat-/Bootstrap-/Primär-/Fallbackfehler, Rangfolge AdGuard → Cloudflare Family → Quad9 mit Quad9 nur bei Ausfall beider vorderen und Rückkehr zum früheren Rang, Warnung in Fehlerübersicht und per Mail erst nach mehr als einer Stunde Ausfall eines Resolvers, Cachegültigkeit und alle Statistiknenner; kein persistenter Querylog |
| T15 | Tor stoppen, Boot/reload/Moduswechsel/Conntrack/TCP/UDP/IPv6/DNS-Fehler verursachen; äußere Beobachtung zeigt keine direkten Tor-Peer-Nutzdaten; direkter DoH-Hostfallback ausgeschlossen |
| T16 | Bekannte Torrent-Testmuster werden begrenzt; legitime kontrollierte Verbindungen bleiben nutzbar; Umgehungsgrenzen sind dokumentiert statt als bestandene Vollsperre bezeichnet |
| T17 | Domain/TXT-Bestätigung, Catchall-Neuanlage, Aliasstatistik und gemischte gesperrte/erlaubte Empfänger; keine Sperr-Bounces; Hauptdomain nach Installation automatisch vorhanden, ohne bestandene DNS-Prüfung inaktiv, MX auf fremden Server erkannt, nicht entfernbar, deaktivierte Annahme lehnt ab, postmaster@/abuse@ immer im Sammelpostfach, interne Adressen unter mail.HAUPTDOMAIN kollidieren nicht mit Catchall; Catchall aus lehnt unbekannte Adressen ab, manuell angelegte Aliase funktionieren, nur nie benutzte Aliase löschbar, erreichte Aliasgrenze lehnt neue Adressen vorübergehend ab; Mails an Aliase ohne Postfach landen im Sammelpostfach, Mails an einen Alias mit eigenem Postfach nur dort, nach Entfernen des Alias-Postfachs (mit Bestätigung) wieder im Sammelpostfach; kein Weg an externe Postfächer; Mailempfang ohne Port-25-Nachweis inaktiv, Prüfadresse belegt eingehende Erreichbarkeit und verwirft den Inhalt; Basisprüfung: Sperrlistentreffer und DMARC-Fehlschlag bei p=reject während SMTP abgelehnt, Sperrlistenfehler weder Treffer noch Entwarnung, alle übrigen Mails im Posteingang, kein Spamordner, keine Rückläufer, nur Summenzähler gespeichert |
| T18 | Submission ohne Anmeldung und von fremden Absendern abgelehnt; Envelope und From abweichend abgelehnt; Alias-Postfach sendet nur als sein Alias; Sammelpostfach sendet als seine Aliase, nicht als Aliase mit eigenem Postfach, interne oder fremde Adressen; unbekannte Adresse einer aktiven Domain wird beim Versand als Alias angelegt, Aliasgrenze und gesperrter Alias greifen; Absenderkorrektur: Antwort mit Standardabsender auf eine Mail an einkauf@ geht als einkauf@, bewusst gewählter anderer Alias bleibt, fehlende, abgelaufene (nach 90 Tagen), mehrdeutige oder gesperrte Zuordnung ändert nichts; eigene DKIM-Signatur nach Korrektur gültig, Sender-Header entfernt; keine Client-IP oder Received-Zeile des Mailprogramms in ausgehenden Mails; Versandgrenze 50 je Tag nach außen mit Rücksetzung zum Berliner Kalendertag und geänderter Grenze je Postfach; bei erreichter Grenze nach außen gehen Nachrichten an Adressen dieses Servers weiter bis zur eigenen Grenze (das Dreifache), danach wird alles abgelehnt; gemischte Nachricht zählt einmal nach außen und wird bei erreichter Grenze nach außen abgelehnt (Unit-Test und Labor); kein offenes Relay |
| T19 | Eingehend DATA vor TLS und ausgehend unverschlüsseltes Ziel blockiert, Absender erhält Nichtzustellnachricht; DANE- und MTA-STS-Ziel mit ungültigem Zertifikat werden nicht beliefert, übrige Ziele verschlüsselt ohne Zertifikatsprüfung mit korrekter Statusanzeige; IMAP nur auf 993 und Submission nur auf 465 mit TLS, keine Anmeldung ohne TLS, Ports 143/110/587 geschlossen; Postfachpasswort nur einmal angezeigt, Neuerzeugung beendet bestehende Sitzungen; Passwortraten begrenzt ohne persistente IP-Daten; volles Kontingent lehnt neue Mails während SMTP vorübergehend ab, nie Annahme mit späterem Verlust; Kontingentänderung je Postfach und Prüfung gegen den Plattenplan; verzögerte/abgebrochene finale SMTP-Bestätigung, Queuegrenze und 48-Stunden-Ablauf geprüft; Erfolgssummen nicht bei jedem Retry erhöht |
| T20 | Kleine Sicherung läuft exakt ab; Fullstream mit der Datenmenge der Referenz (Abschnitt 20.2) mit konstantem RAM-/Diskbudget; Abbruch/Timeout hebt Schreibsperren sicher auf; Entschlüsselung und Integritätsprüfung mit gesichertem Eigentümerschlüssel; Backup-Erinnerung erscheint nach eingestellter Frist und verschwindet nach vollständig ausgeliefertem Vollbackup, ein abgebrochener Stream zählt nicht |
| T21 | Frischer Restore aller Komponenten und bewusster Teilrestore; falscher Schlüssel, falsche Version, Archivbombe und Traversal zurückgewiesen; abgelaufene Daten/Peers nie öffentlich; alte Berechtigungen im README erklärt; die Verwaltungszugänge der frischen Installation gelten nach dem Restore, Sicherungen enthalten keine Zugangsdaten von admin/mail/vpn; Backup einer Instanz mit altem Release-Schlüssel lässt sich auf einer Neuinstallation mit neuem Schlüssel wiederherstellen, ohne dass der alte Schlüssel übernommen wird |
| T22 | Browsernetzprüfung lädt ausschließlich eigene Assets; deutsche Texte/Datum/Berlin, responsive Oberfläche in allen vier Erscheinungsbildern, Tastaturbedienung, ausreichender Kontrast und verständliche Farben/Zahlen |
| T23 | CPU-/RAM-Gewichtung, fehlende Messtage, aktuelle Platte und 90-Tage-Ereignisdeduplizierung einschließlich vieler Wiederholungen; keine erfundene historische Abdeckung |
| T24 | Listentreffer, echter Nichttreffer, Timeout, Zugangs-/Lizenz-/Resolverfehler getrennt; unerreichbare Quelle ergibt niemals grüne Entwarnung |
| T25 | Frische README-Installation ohne Insiderwissen; alle Optionen und Abhängigkeiten nachvollziehbar; ausführbare Dokumentationsbeispiele enthalten keine echten Secrets; erster README-Teil ohne Fachbegriffe verständlich; SPEC.md, PROMPT.md und README.md entsprechen dem Release und enthalten nach Abschnitt 24.1 keine überholten oder als Verlauf nachgezeichneten Aussagen |
| T26 | Vollprofil mit drei Konten und weitgehend gefülltem Nextcloud-Volume (Abschnitt 20.2), acht Listen, Mail/VPN/Tor und definierter Parallel-/Spitzenlast auf der Standardreferenz; Messbericht enthält Istwerte und begründete Unterstützung oder tatsächliche Blockade; zusätzlich RAM-Messung je Abwahl von Etherpad, DNS-Filterlisten und Tor-Modus und Nachweis der 2-GB-Auswahl; Ab- und Wiederanwahl jeder wählbaren Komponente ohne unbestätigten Datenverlust: Etherpad-Abwahl löscht Pads erst nach Bestätigung, Wiederanwahl beginnt leer; Tor-Peers bleiben bei abgewähltem Tor gesperrt |
| T27 | Gültige Herausgeber-SSHSIG akzeptieren; fehlende/fremde/manipulierte Signatur, falschen Namespace/Prinzipal, ausgetauschtes Artefakt, Schlüsselersatz vom Download, Rückstufung und Replay einer älteren Version ablehnen; alte gültige Freigabe ohne Ablaufprüfung akzeptieren und Altershinweis anzeigen; Signatur eines anderen Ed25519-Schlüssels mit Kommentar `diplomendstadium` ablehnen; signiertes Update, das einen zusätzlichen oder anderen Release-Schlüssel einführen will, ablehnen; Build-/Testabbruch bei abweichender Schlüsselkonstante; Manipulation am GitHub-Repository (geänderte Dateien, neue Quelle, fremder Upstream-Schlüssel im Repository statt im signierten Rahmen) führt zu keiner Installation; vor Ablehnung keine dauerhaften Änderungen; Releasebuild mit Testbuild-Schalter oder Testschlüssel bricht ab, Produktivinstanz lehnt Testbuild-Freigaben ab; eine Signatur im Namespace familienwoelkchen-bootstrap wird von der Instanz nie als Freigabesignatur akzeptiert; das Startskript lässt sich mit den README-Befehlen auf frischem Debian 13 prüfen und verweigert den Start bei abweichender Nutzlast; Feldnamen des Manifests unverändert gegenüber v1.10, damit ältere Versionen das Manifest der neuen lesen; je Architektur ein Manifest, eine Instanz lehnt das Manifest einer fremden Architektur ab, das Startskript wählt die Dateien nach `uname -m` und bricht bei fremdem Prozessor ab |
| T28 | v1.0 als erste Freigabe; numerische Reihenfolge v0.9/v0.10, v2.39/v2.100 und v2.999/v10.0 sowie Komponenten weit oberhalb 64 Bit korrekt; führende Nullen, dritte Komponente, Suffixe und gleiche Version mit anderem Manifest zurückweisen |
| T29 | Für jede zwingende Vorprüfung einen Fehler injizieren: insbesondere Haupt-/Subdomain, falsches AAAA, fehlende Zertifikatsausstellung, nicht synchronisierte Uhr und ausgefallener lokaler Resolver; sofortiger Abbruch mit Exitcode, präziser Hilfe und ohne produktive Pakete/Konten/Firewalländerungen; bereinigte Wiederholung besteht; Port 25 eingehend oder ausgehend gesperrt erzeugt nur Warnung, Installation läuft weiter, Mailempfang und -versand bleiben bis zum Nachweis inaktiv und werden danach aktiv, IMAP und lokale Benachrichtigungen funktionieren währenddessen; Container-vServer und fehlendes WireGuard-Modul führen zum Abbruch; Server ohne IPv6 mit verbliebenem AAAA-Eintrag bricht ab, ohne AAAA besteht; fehlender oder falscher PTR erzeugt nur Warnung und dauerhaften Panelhinweis, der nach Korrektur verschwindet |
| T30 | Vorbereitete Befehle erzeugen in isolierter Prüfumgebung exakt die versionierten Artefakte einschließlich Startskript, Quellarchiv und SBOM, verifizierbare SSHSIG-Dateien für Manifest und Startskript und passenden signierten Tag; GitHub-Draft enthält die gebundenen Dateien unverändert; private Schlüssel werden nicht hochgeladen; der Veröffentlichungsablauf stoppt bei fehlender Prüfung und Instanzen lehnen ungültige Freigaben ab |
| T31 | Erstinstallation, Restore sowie manuelles und automatisches U1-/U2-Update im Terminal verfolgen: Animation bewegt sich auch bei langen Schritten ohne Teilfortschritt, Balken und Prozentwert laufen nie rückwärts, verstrichene Zeit stimmt, Restzeit ist gekennzeichnet oder als unbekannt ausgewiesen; künstlich angehaltener Job lässt die Animation stehen und erzeugt den Hinweis ohne Rückmeldung, verlangsamter Schritt den Hinweis „dauert länger als erwartet“; schmales Terminal, ASCII-Fallback und nichtinteraktiver Aufruf mit strukturierten Ereignissen; keine Geheimnisse in der Ausgabe, Fehlerhilfe bleibt lesbar |
| T32 | Nextcloud-Konto ohne TOTP kommt nach der Anmeldung nur zur TOTP-Einrichtung, WebDAV/API mit Kontopasswort allein abgewiesen, Login-Flow mit App-Passwort funktioniert; Backup-Codes, Faktorreset per Root-Befehl (nur interaktiv als Root, mit Bestätigung) mit Sitzungs-/App-Passwort-Widerruf und erzwungener Neueinrichtung, kein Web-, API- oder Brokerweg; Linkfreigabe ohne Passwort, ohne Ablauf oder mit Ablauf nach mehr als 14 Tagen über Web und OCS-API abgelehnt, auch beim nachträglichen Ändern; Upload-Links gleich behandelt; Linkpasswort mit eigener Mindestlänge, Kontopasswort weiter mit 20 Zeichen; abgelaufener Link unbenutzbar; föderiertes Teilen eingehend/ausgehend und Lookup-Server-Kontakt ausgeschlossen; kein Mailversand, sharebymail und „Passwort vergessen“ inaktiv; abgeschaltete Außenkontakte ohne Verbindung nach außen; Root-Notfallbefehl setzt hausmeister zurück; Selbsttest meldet manuell abgeschwächte Einstellung; Restore entfernt regelwidrige Links; Encryption- und E2E-App nicht aktiv |
| T33 | Jedes benachrichtigungspflichtige Ereignis erzeugt höchstens eine Mail je Tag im Sammelpostfach und gegebenenfalls an die bestätigte externe Adresse mit Code und Abhilfe, ohne Nutzerdaten oder Geheimnisse; Zusammenfassung mehrerer Ereignisse; abschaltbare Hinweisarten abschaltbar, Sicherheitsereignisse nicht; gestörter Mailweg wird im Panel angezeigt |
| T34 | unbound löst rekursiv mit DNSSEC-Validierung, nur über Loopback, ohne Querylog; manipulierte DNSSEC-Antwort abgelehnt; Ausfall führt zu Fehlern ohne Ausweichen auf fremde Resolver; DNS-Filter der Peers nutzt unbound nicht; chrony synchronisiert nur über NTS, unauthentisiertes NTP und gefälschte Zeitquelle werden nicht übernommen |
| T35 | account-reset für admin, mail, vpn, tor, gps und nextcloud-hausmeister nur als Root interaktiv mit Bestätigung; altes Passwort, TOTP, Codes und Sitzungen ungültig, Erstwechsel (admin, mail, vpn) und TOTP-Einrichtung (alle Zugänge) erzwungen, Ereignis und Benachrichtigung erzeugt; kein Web-, API- oder Brokerweg; diagnose streamt nur an Root, speichert nichts, endet spätestens nach 60 Minuten und wird im Panel angezeigt |
| T36 | Lückenabgleich mit osv.dev überträgt nur Ökosystem, Name und Version; Treffer, Nichttreffer, Zeitüberschreitung und Fehlerantwort getrennt; Fehler nie als Entwarnung; Fund erzeugt Handlungsbedarf und Benachrichtigung; abgeschalteter Abgleich zeigt „nicht geprüft“ |
| T37 | Testadressen-Block mit 1 und 50 Adressen: Adressen aus den Namenslisten in allen Schreibweisen, keine Kollision mit bestehenden, gesperrten oder reservierten Adressen (auch bei mehreren hundert erzeugten Adressen), Passphrasen aus fünf Wörtern der eingebauten Wortliste; Kontingentsumme gegen den Plattenplan geprüft; Liste genau einmal angezeigt, druckbar mit Ablaufdatum unter jeder Adresse; Anmeldung und Versand per IMAP/Submission bis zum Ablaufdatum, ab 00:00 Uhr des Folgetags gesperrt, danach Postfächer samt Mails gelöscht und Adressen als gesperrte Aliase (Mails nicht im Catchall, keine Sperr-Bounces); Sommerzeitwechsel am Ablaufdatum; Blockanzeige mit Summen statt Einzeladressen; Neuerzeugung, Sofortlöschung und Entfernen der gesperrten Aliase nur mit frischer Bestätigung; Sicherung und Wiederherstellung mit Ablaufdatum |
| T38 | Thunderbird (aktuelles ESR) richtet ein Postfach der Hauptdomain und einer weiteren Domain mit eingetragenem autoconfig-Namen allein aus Adresse und Passwort ein (IMAP 993 und SMTP 465 mit SSL/TLS); ohne autoconfig-Eintrag führt die manuelle Anleitung aus README und Mailoberfläche zum Ziel; Autoconfig-Antwort für alle Adressen gleich, `emailaddress` nicht protokolliert; Zertifikat für autoconfig.DOMAIN erst nach bestandener DNS-Prüfung |
| T39 | Startseite mit „Sonstiges“, Anzeige „Eigenes VPN“ oben neben dem Namen und Fußleiste aus „Impressum“, Versionsnummer und „Quelltext/GitHub“ (T50); die fünf Werkzeuge byte-genau wie im Repository, ohne frühere Domains und Kontakt; eigene CSP nur unter `/werkzeuge/`, Startseite unverändert streng; andere PHP-Dateien 404; Podcast-Abruf von außen 403 mit Hinweis und ohne Quelltext, aus dem VPN (auch von Anbieter-Geräten) erfolgreich, Ziele im eigenen Netz abgewiesen; Pool läuft als `fw-podcast` |
| T40 | Postfach über 50 Prozent erhält eine Warnmail mit Belegung, Mailzahl, Obergrenze und Erklärung, im selben Monat keine zweite, auch nicht nach Neustart des Maildienstes; ab 90 Prozent täglich; volles Postfach erhält die Warnung am Kontingent vorbei; Sammelpostfach nie; nicht vor 08:00 Uhr |
| T41 | Installation entfernt einen vorhandenen QEMU-Gastagenten, maskiert ihn und schaltet cloud-init ab; Selbsttest meldet das als in Ordnung; Integritätsprüfung nach frischer Installation und nach Update ohne Befund; simulierter Einbruch (fremde SUID-Datei, zweites UID-0-Konto, fremder SSH-Schlüssel) ergibt die festen Befunde und `INTEGRITAET_AENDERUNG/ssh`; nach Bereinigung lösen sich die festen Befunde von selbst; Neustart ohne Update erzeugt `SYSTEM_NEUSTART_UNERWARTET`, Neustart nach Updates nicht |
| T42 | Frische Installation und Update laden 16 AppArmor-Profile erzwingend; DNS-Filter, Lernspiele, Maildienst, Monitor, Protokolldienst, VPN-Dienst, Ablage und Tor-Instanz der Tor-Freigaben, Prosody, PIN-Seite, Ortungsdienst und die fünf Verwaltungen laufen darunter (soweit gewählt), der Broker nicht; Profile sind mit `apparmor_parser` übersetzbar, erlauben kein fremdes Programm und keine Schreibzugriffe unter `/usr`; über Installation, Anmeldung, VPN-Gerät, Podcast-Abruf, Warnweg, Integritätsprüfung und Neustart verweigert AppArmor nichts; Selbsttest meldet die Profile als in Ordnung |
| T43 | Anmeldeseiten von Admin, Mail und VPN ohne Namensfeld, mit unsichtbarem hausmeister für Passwortmanager; falsches Passwort ohne Namen 401; Initialpasswort ohne Namensfeld führt zum Erstwechsel |
| T44 | `prepare` bricht ab, wenn es frühere Freigaben gibt und der Updatepfad fehlt oder die neueste ausschließt; eine v1.0-Instanz lehnt eine Freigabe ohne Pfad ab (`U1_FREIGABE_ABGELEHNT/pfad`) und aktualisiert danach auf v1.2; v1.1 aktualisiert auf v1.2; jedes Update in höchstens 20 Minuten, das Kopieren einer großen Freigabedatei belegt kaum Speicher (`TestCopyNoFollowStreamt`) |
| T45 | Jedes Werkzeug ohne externe Skripte, Stile, Schriften und Bilder (Test); lokal per `file://` vollständig nutzbar ohne Fehlermeldung; je Werkzeug ein Manifest mit Name „FamilienWölkchen · NAME“, Kurzname, eigenem Geltungsbereich und Symbolen in 192 und 512 Pixeln, ausgeliefert als `application/manifest+json`; in Chromium als App installierbar; Service Worker hält das Werkzeug ohne Netz nutzbar und liefert nach Änderung den neuen Stand, sobald Netz besteht; Link „← FamilienWölkchen“ online sichtbar, lokal ausgeblendet; keine Versionsnummern; Kfz-Kosten und Zählerstände zeigen zuerst nur „JSON-Datei öffnen“ und „Neu beginnen“ bzw. „Fahrzeug anlegen“, laden keine Datendatei automatisch und schreiben nichts in den Browserspeicher; ein früher im Browser gespeicherter Zählerstand lässt sich übernehmen und verschwindet erst nach dem Speichern als Datei; Favicon-Daten-URL vollständig (Test); Impressum: Knopf in der Fußleiste von Startseite und Sonstiges, Standardtext bei leerem Feld, Betreibertext nach Speichern, Reparatur und Update unverändert, eingegebenes HTML erscheint als Text, Text über 4000 Zeichen abgelehnt, Hinweis im Adminbereich nur bei leerem Feld |
| T46 | Mail an einen Alias ohne Postfach: Vermerk mit Datum, Uhrzeit (Europe/Berlin, Sommer- und Winterzeit per Unit-Test mit eingestellter Uhr) und Adresse oben im Klartext und in der Kopfzeile; zwei Aliase in einer Mail: beide genannt; gemischte Empfänger mit Alias-Postfach und Bcc: Alias-Postfach erhält die Mail unverändert, kein Vermerk nennt eine fremde Adresse; signierte und verschlüsselte Mail nur mit Kopfzeile, S/MIME- und OpenPGP-Signatur bleiben gültig; Benachrichtigung des Servers ohne Vermerk; Klartext-, HTML- und Mail mit Anhängen bleiben in Thunderbird vollständig lesbar; Zustellschritt gestoppt: Mails bleiben in der Warteschlange und werden nach dem Start zugestellt; Kontingentablehnung von Dovecot kommt bei Postfix unverändert an; große Mail bis zur Größengrenze ohne übermäßigen Speicher; ein von außen gesetztes ORCPT auf Port 25 wird abgelehnt, ein ORCPT, das nicht ins Sammelpostfach führt, ergibt keinen Vermerk |
| T47 | Labor mit Anbieter-VM und zwei hinterlegten Verbindungen: Anbieter-Gerät erreicht das Internet nur über seine zugewiesene Verbindung und DNS nur über deren DNS-Server durch den Tunnel (Beobachtung am äußeren Interface); Geräte verteilen sich zufällig auf beide Verbindungen; Verbindung gestoppt oder Endpunkt blockiert: ihre Geräte weichen innerhalb von drei Minuten plus einem Abgleich auf die andere aus, ohne direkten Weg dazwischen; beide gestört, Schnittstelle `wg-fw-anbN`, Routingregel, Route oder Tabelle `inet familienwoelkchen-anbieter` entfernt, Firewall neu geladen, Neustart, Wiederherstellung, Moduswechsel normal↔anbieter mit bestehenden Verbindungen, IPv6 mit und ohne IPv6 beim Anbieter: kein direkter Nutzdaten-, DNS- oder IPv6-Weg; Übernahme einer gespeicherten Einzelverbindung als Verbindung 1 und Abbau von `wg-fw-anb` und Tabelle 51821 beim Update; einundzwanzigste Verbindung und doppelte Konfiguration abgelehnt; Dienste des Servers und Podcast-Abruf bleiben erreichbar; Sperrlisten und Torrent-Regeln wirken; Konfiguration mit unzulässigen Schlüsseln abgelehnt; private Schlüssel in keiner Status-API und keinem Protokoll; normale und Tor-Geräte unbeeinflusst; zufällige Erstzuweisung, Ausweichen, Wechsel nach zwei Stunden nur im Ruhezustand, Übernahme der Zuweisung aus dem Kernel, Warnung nach zehn Minuten ohne Handshake, Ereignis je Verbindung mit Benachrichtigung nach einer Stunde (Unit-Tests mit eingestellter Uhr und festem Zufall); Regelpaare und Verbindungswechsel im unprivilegierten Netz-Namensraum geprüft (Unit-Test); mit vier echten kommerziellen Verbindungen auf einem echten Server geprüft (Abschnitt 22.3, v1.5): Verteilung, Ausweichen, alle gestört, Regeln gelöscht, Tor gestört, Moduswechsel und Wechsel im Ruhezustand ohne ein einziges direktes Paket |
| T48 | Update aus dem Adminbereich mit Checkpoint und anschließendem Neustart: die Seite zeigt durchgehend Stand oder erwartete Unterbrechung, die Verwaltungsdomains zeigen während der angehaltenen Verwaltung die Wartungsseite mit Schritt und ohne Version, nach dem Ende erscheint das Ergebnis ohne Handgriff oder, wenn die Verwaltung neu gestartet wurde, nach dem Hinweis auf die neue Anmeldung; ohne Skript lädt sich die Seite selbst neu |
| T49 | „DNS jetzt prüfen“ erkennt einen geänderten Eintrag sofort, obwohl vorher eine andere oder negative Antwort im Cache lag; nur der Maildienst darf den Cache leeren lassen, nur vor „DNS jetzt prüfen“ und nur für eingetragene Domains; der Broker lehnt ungültige, einstufige, lokale und reservierte Namen ab; scheitert das Leeren, läuft die Prüfung trotzdem; `unbound-control` ist nur über `/run/unbound.ctl` erreichbar (keine Netzadresse), Mitglied der Gruppe unbound ist nur der Broker |
| T50 | Startseite, Sonstiges und Impressum aus dem VPN (normales und Anbieter-Gerät) mit grüner Anzeige „Eigenes VPN aktiv“, von außen und im Tor-Modus mit roter Anzeige und Erklärung; `index.vpn.html` von außen 404; beide Fassungen mit `Cache-Control: no-store`; Anzeige ohne Skript und nicht allein über Farbe; Fußleiste mit drei gleich gestalteten Knöpfen, Versionsnummer gleich der installierten Version; Quelltext-Link öffnet einen neuen Tab |
| T51 | Nach Installation zeigen Anmeldeseite und Dashboard von Nextcloud Name „FamilienWölkchen“, Slogan, Akzentfarbe, Hintergrund des Erscheinungsbilds, Wölkchen-Logo und Favicon (PNG); ohne zusätzliche App; zweite Installation oder Reparatur ruft occ für das Erscheinungsbild nicht erneut auf (Stand unverändert); Fehler beim Setzen bricht die Installation nicht ab; eingebettete Bilder ohne Skripte und Bezüge nach außen (Unit-Test); in der Neon-Werkstatt können Nutzer eigenes Design und Hintergrund weiter wählen |
| T52 | Während eines Auftrags, der Dienste anhält, bis zehn Minuten nach seinem Ende und in den ersten zehn Minuten nach dem Systemstart vermerkt die Dienstprüfung keinen Ausfall und meldet „übersprungen“ mit Grund (Unit-Test mit eingestellter Uhr; Labor: Etherpad-Wiederwahl, Update mit Neustart und Wiederherstellung ohne `DIENST_AUSGEFALLEN`); die Wiederherstellung schließt Updates und Sicherungen aus und wird ohne Herzschlag nach zehn Minuten beendet; Gegenprobe: nach der Ruhezeit wird ein gestoppter Dienst vermerkt und nach dem Start als behoben geführt; ein laufender Dienst gilt auch in der Ruhezeit als behoben; eine abgebrochene Installation, deren Zustand seit mehr als 30 Minuten nicht geschrieben wurde, unterdrückt keine Ausfälle mehr (Unit-Test) |
| T53 | Erscheinungsbild im Adminbereich wählbar (CSRF, nur bekannte Werte, kein Zusatzfeld, im Mailbereich nicht vorhanden); nach der Wahl liefern Startseite, Verwaltung und Etherpad-Startseite das gewählte Stylesheet mit `Cache-Control: no-cache`, Nextcloud Akzent, Hintergrund, Logo, Favicon und erzwungene Darstellung der Tabelle in 10.2; zwei Wahlen kurz nacheinander: die letzte gilt; zurück zur Neon-Werkstatt entfernt `enforce_theme`; Wahl bleibt über Updates erhalten; schlichte Fassungen ohne Verläufe, Schatten, Animationen und Übergänge, mit denselben Klassen wie die Neon-Werkstatt und Kontrast nach WCAG; ohne gespeicherte Wahl gilt Matrix; Matrix ohne Skript und fremde Quellen, Bewegung nur mit `transform`, `translate` und `opacity` und nur ohne „Bewegung reduzieren“, höchstens ein roter Buchstabe zugleich, Kontrast auch vor reinem Weiß hinter dem Schleier (Unit-Tests); Zeichenregen im Browser über HTTPS sichtbar und bewegt, beide Schriftzüge lesbar (Labor) |
| T54 | Etherpad wieder wählen aus dem Adminbereich: ohne Häkchen und ohne frische Bestätigung kein Auftrag; fehlender DNS-Eintrag für pad.: Auftrag scheitert in der Vorprüfung, nichts verändert, Befunde mit Abhilfe auf der Etherpad-Seite; Abbruch mitten in der Einrichtung (Labor: Node.js per apt-Pin gesperrt): Ursache auf der Etherpad-Seite, erneute Wahl nach der Behebung setzt fort und meldet die Installation vollständig; nach einer Installation ohne Etherpad wird Node.js nachinstalliert; mit Eintrag: Etherpad unter pad. erreichbar im gewählten Erscheinungsbild, `ETHERPAD_GEWAEHLT` vermerkt, keine Ausfallmeldung; eine nötige Firewall-/SSH-Änderung bricht vor jeder Änderung ab. Speicher vergrößern: nur ganze GB bis zum Höchstwert, nur fw-admin und root, Häkchen und frische Bestätigung, zweiter Auftrag abgelehnt ohne die erste Wahl zu ändern; Volume und Dateisystem wachsen im laufenden Betrieb, Nextcloud bleibt erreichbar; laufender und letzter Auftrag werden angezeigt |
| T55 | `install --ipv6 ja` auf einer Installation ohne IPv6: mit `--nicht-interaktiv`, `--aktualisieren` oder `--ohne-netzaenderung` abgelehnt, „nein“ auf die Rückfrage ändert nichts; ohne AAAA-Einträge scheitert die Vorprüfung mit Wiederholungsbefehl `install --check --ipv6 ja`; mit Einträgen: Hinweis, Rückfrage, Bestätigung aus zweiter SSH-Verbindung, danach SSH (`AddressFamily any`), Postfix (`inet_protocols all`), Nextcloud und Verwaltung über IPv6 erreichbar, Installationszustand mit IPv6-Adresse; `install --ipv6 nein` nach Entfernen der AAAA-Einträge stellt reines IPv4 wieder her; keine Ausfallmeldung währenddessen |
| T56 | Domain-Abkürzung: Hauptdomain, ihre Unternamen, doppelte Namen, IP-Adressen, Ziele außerhalb der Liste und ungültige Padnamen abgelehnt (Verwaltung und Broker); Hinzufügen und Entfernen nur mit frischer Bestätigung, „Jetzt prüfen“ ohne; DNS passend: Weiterleitung 302 auf das Ziel mit gültigem Zertifikat über TLS-ALPN-01, auch für `www`; AAAA ohne IPv6 am Server oder fehlender A-Eintrag: keine Weiterleitung, Befund mit Abhilfe; nachträglich gesetzter Eintrag wird mit „Jetzt prüfen“ aktiv; verlorener Eintrag schaltet ab und meldet `ABKUERZUNG_DNS`; ungültige Caddy-Datei: vorheriger Inhalt gilt weiter, `ABKUERZUNG_FEHLER`; Etherpad abgewählt: Pad-Ziel ohne Weiterleitung; entfernte Abkürzung leitet nicht mehr weiter; Liste in der Betriebssicherung, manipulierte Liste bei der Wiederherstellung abgelehnt |
| T57 | Nextcloud-Update 35.0.3 → 35.0.4 im Wartungslauf: neuer Code und Apps für Nextcloud lesbar, unabhängig von der umask 0077 des Jobausführers (Unit-Test und Labor); vom alten Stand unlesbar hinterlassener Code wird bei Installation und U1-Update repariert; Ergebnis mit Versionen und gescheitertem Schritt auf der Seite „Updates“ und in `familienwoelkchen update`; eigene Ereignisse `NC_UPDATE_*`, die ein Debian-Lauf nicht aufhebt; eine zurückgenommene Kombination aus Server- und Notizen-Version versucht nur eine neuere Version oder die Sofortinstallation erneut; scheitert der Checkpoint, läuft der Cron von Nextcloud weiter |
| T58 | Tor-Modus mit zwei Geräten: Der DNS-Filter fragt für jedes Gerät von einer eigenen Loopback-Absenderadresse `127.53.x.y` bei Tors DNSPort an (Mitschnitt auf `lo`), ein Gerät nie über die Adresse des anderen; Antworten kommen beim richtigen Gerät an; der gemeinsame Cache bleibt; ohne Tor SERVFAIL, nie direkter DNS |
| T59 | Lernspiele: Erstinstallation mit DNS für lernen. besteht Vorprüfung und Zertifikat; Update v1.7 → v1.8 ohne DNS-Eintrag läuft durch, `LERNEN_DNS` offen, lernen. nicht ausgeliefert, alte Adressen unter `/werkzeuge/` 404; nach dem Eintrag und „Jetzt prüfen“ aktiv mit gültigem Zertifikat, 301 der alten Adressen, Link in „Sonstiges“, Abkürzungsziel `lernen:einmaleins` funktioniert; Abwahl nur mit Häkchen und frischer Bestätigung, löscht Konten und Datenbank, Wiederwahl ohne Konten; keine Integritäts- oder Ausfallmeldung durch An- und Abwahl |
| T60 | Lernspiele-Konten: Konto nur mit gültigem, unverbrauchtem, nicht widerrufenem Code; jeder Code genau einmal; Namen mit gleicher Grundform (`Ole8`/`0LE8`) und gesperrte Wörter abgelehnt; Passwort unter 6 Zeichen abgelehnt; Bestenliste nur angemeldet und erst nach zehn Antworten an einem Tag; Selbstlöschung entfernt sofort aus der Bestenliste, Anmeldung binnen 24 Stunden stellt wieder her; Admin löscht sofort und setzt Passwort (beendet Sitzungen); Statistik zeigt Werte unter 5 nicht; Abreißliste nur einmal, mit Adresse, Code, Ablauf und Kontakt |
| T61 | Lernspiele-Schutz: CSP der Spiele ohne `unsafe-inline` mit Trusted Types und ohne Konsolenfehler; fremder Host, fremder `Origin`, falscher Content-Type, Körper über 4 KiB, unbekannte oder doppelte JSON-Felder, unbekannte Aufgaben abgewiesen; Grenzen je Konto und Quelladresse greifen; Dienst ohne Netz und unter seinem AppArmor-Profil; Datenbank und Codeschlüssel für Caddy und Verwaltung unlesbar; Sicherung enthält Datenbank und Codeschlüssel, offene Codes gelten auf einem neuen Server; Wiederherstellung auf Server ohne gewählte Lernspiele bricht vor jeder Änderung ab; keine IP-Adressen in der Datenbank (T06) |
| T62 | Startseite, Impressum, Lernspiele-Übersicht, Datenschutz und beide Spiele enthalten keine Kontaktadresse mit `@` im Quelltext, zeigen sie aber in allen Erscheinungsbildern lesbar mit `@` und in ausgeschriebener Form; CSP der Spiele weiter ohne Konsolenfehler |
| T63 | Anbieter-Speedtests: mit fünf oder mehr gesunden Verbindungen misst eine Runde jede über ihren eigenen Tunnel (nur die Ausgangsadresse des Anbieters bei Cloudflare), meidet das langsamste Fünftel bei neuen Zuweisungen und wechselt ruhende Geräte; alle über 100 Mbit/s oder weniger als fünf Verbindungen: keine gemieden; Karten nach dem Mittel der sieben Tage sortiert; Ersetzen löscht die Messungen; Namen anlegen, ändern, ungültige ablehnen; Rückrollen auf v1.8 liest die Datenbank weiter |
| T64 | Mail-Monatssummen je Domain und Server mit Aufräumen nach 12 Monaten; Domainliste nach Anzeigeform sortiert (Hauptdomain zuerst, ä wie a, ß wie ss) und Entfernen mit der Domain; DNS-Schaubilder aus den Stundensummen; Geräte nach Sperrquote sortiert; alle Schaubilder ohne Skript und Inline-Stil, Farben mit mindestens 3:1 in den schlichten Erscheinungsbildern |
| T65 | Datenmenge aller Geräte: 28 Kalendertage über den Wechsel der Sommerzeit, heutiger Tag bis jetzt, Tage ohne Messung leer, Beginn der Erfassung nach dem Update; anonyme Stundensummen 720 Stunden; Verkehr eines Geräts zählt in beide Richtungen, Speedtests des Servers nicht; Summen bleiben über Update und Wiederherstellung |
| T66 | Lückenabgleich: betroffener Teil für jedes Modul aus `go.mod`; Kennungen nur für nicht einkompilierte Go-Pakete als ungenutzt ohne Mail; bereitliegende Freigabe gegen den Release-Schlüssel geprüft und abgeglichen, „per Update auf dem Server“ nur, wenn sie den Fund behebt; Warnmail mit Teil, Kennungen und Abhilfe; Etherpad-Bündel ohne entfernte Pakete, Lockfile ohne verschobene Versionen |
| T67 | Geräteliste nach letzter Verbindung (nie verbundene am Ende, Gleichstand nach Name); Verbindungszeit je Tag aus Minuten mit Handshake ≤ 180 s, Grenze 180/181 s, Tage nach 15 Tagen gelöscht, Durchschnitt über 14 Tage, „gemessen seit“, Entfernen mit dem Gerät; ausgehender Verkehr aus den Ethernet-Schnittstellen über Monatswechsel, Neustart (Boot-ID) und unplausible Sprünge, Hochrechnung erst ab dem 5., je Warnstufe eine Meldung im Monat, Schwelle 0,1 bis 1.000 TB mit einer Nachkommastelle, Behebung beim Monatswechsel; Zählerstand nicht in Sicherungen; Rückrollen auf v1.10 liest die Datenbank weiter (Unit-Tests mit eingestellter Uhr) |
| T68 | Listenmasken: Tabelle und Masken wie die einfache Mengenfassung, Anfrage liefert genau die Listen, die sie sperren würden (Zufallsvergleich); eindeutige Einträge mit Elterndomain anderer Listen, Ausnahmen und Freigaben; Zählung beteiligt/allein über den Handler, Ausnahmen und Freigaben für keine Liste, Stunden nach 14 Tagen gelöscht, Entfernen mit der Liste; Speicher des Neuaufbaus mit den echten Standardlisten gemessen |
| T69 | Komponentenwahl: Rückfrage je Komponente ohne Vorgabe (leere und ungültige Antworten wiederholt, Ende der Eingabe als nein), Zusammenfassung, Abbruch ohne Änderung; `--komponenten` mit Liste und `keine`, unbekannte und doppelte IDs abgelehnt, Pflicht ohne Terminal, beim Fortsetzen einer abgebrochenen Erstinstallation übernommen, auf eingerichteter Installation abgelehnt; RAM-Prüfung (alle Komponenten passen auf 2 GB, nicht auf 1,5 GiB); entfallene `--ohne-*`-Schalter mit Hinweis; im Labor frische Installation mit allen und mit keiner Komponente |
| T70 | Tor-Freigaben: Chiffrat aus dem Browser mit Go-age entschlüsselbar (Name, Typ, Inhalt im Chiffrat); Passwortprüfung nur über Kopf und Nonce; Teilupload mit Wiederaufnahme, auch nach neuer Anmeldung, Größen- und Kopfprüfung; keine feste Höchstgröße, Grenze folgt dem freien Platz, Rest eines laufenden Uploads zählt einmal; Dateien ab 8 GiB mit richtiger Größe; Download zählt nur vollständig, Grenze 1/10/unbegrenzt sperrt sofort und beendet nach zwei Minuten Nachlauf; Ablauf, vorzeitiges Ende und letzter Download löschen Datei und Onion, Einträge 30 Tage sichtbar; höchstens 20 aktive; Onion-Seite ohne Date-, Server- und Domainangaben; Onion-Schlüssel im Tor-Format mit passender Adresse; Broker nur für root und fw-torablage; Abwahl löscht alles; Update schaltet nur bei passenden Voraussetzungen ein; im Labor Upload, Download über Tor, Ablauf und Abwahl |
| T71 | XMPP: Konfiguration ohne MAM und ohne Selbstregistrierung, Föderation an/aus mit `s2s_secure_auth` und Port 5269 nur mit Föderation; Portdatei nur mit festen Ports; Namen (Form, reserviert, gesperrt, Grundform); Konto, Passwort und Löschen über den Admin-Socket mit sicherer Lua-Zeichenkette; Block mit 1–200 Konten, gegenseitigen Kontakten, Rückbau bei Fehler, Ablauf löscht; höchstens 500 Konten; PIN: Länge, falsche PIN zählt, 3 je Quelle, 10 je Stunde, nach 100 geschlossen mit Meldung, Höchstzahl schließt, Tagesmeldung genau einmal; Seite prüft Host und Origin, strenge Header; Uploads eines Kontos werden mit ihm gelöscht; Adminseite mit frischer Bestätigung; inaktive Konten: Löschtag aus letzter Aktivität oder Anlage, Vorwarnung genau einmal je Zeitraum, Löschung frühestens 14 Tage danach, neue Aktivität setzt zurück, nie bei verbundenem Konto, unbekanntem Zustand, unlesbaren Daten oder Schalter; gesperrte Namen (Grundform, Blöcke, Ablauf nach 12 Monaten); Meldungen nur mit Zahlen; OMEMO-Geräte: Aktivität aus Nachricht, Bündel, Liste und Ressource, Entfernen nach 28 Tagen samt Bündel (beide Fassungen), verbundene Geräte bleiben, Wiedereintrag möglich; im Labor: Anmeldung mit Conversations und Gajim, Gruppenchat, Upload, AppArmor ohne Verstöße |
| T72 | Empfohlene Befehle: jeder empfohlene Root-Befehl von `familienwoelkchen` in Programm, Seiten, Vorlagen und Hauptdokumenten nennt einen echten Unterbefehl mit gültigen Optionen, Diagnose-Namen und Zugängen; jede Anmeldeseite empfiehlt `account-reset` mit ihrem eigenen Zugang; die Startseite verlinkt tor. genau bei aktiven Tor-Freigaben und wird bei Wahl und Abwahl neu geschrieben; die VPN-Eingangsregeln lassen die Komponentenports zu (XMPP aus dem eigenen VPN), ohne eine Netzänderung mit SSH-Bestätigung auszulösen |
| T73 | Root und Dienstordner: Symlinks in Ordnern von fw-admin, fw-maild und fw-etherpad ändern weder Rechte noch Inhalt fremder Dateien; neue Pfadaufrufe für Rechte fallen im Wächtertest auf; Sicherungsschlüssel nur als root im Terminal, Broker ohne Operation dafür; Anmeldeschutz: gleichzeitige Fehlversuche überschreiten die Grenze nicht, bekannte Mailprogramme bleiben angemeldet, ohne Anmeldeschutz keine Anmeldung; Update, kleine Sicherung und Wiederherstellung nach SIGKILL und Stromausfall: alter Stand vollständig zurück, Dienste laufen, danach gelingt der Vorgang; im Labor mit Nextcloud |
| T74 | GPS: falsches Login oder Passwort abgelehnt; unbrauchbare, zu alte, zu dichte und künftige Meldungen angenommen, aber nicht gespeichert; Standorte nach 24 Stunden aus Datenbank und Schreibprotokoll gelöscht; Anhalten löscht und verwirft, auch nachgereichte Punkte; Einrichtungslink und QR-Code nur einmal und mit genau den gültigen Zugangsdaten; Freigabelink nur mit 4, 8, 12 oder 24 Stunden, ohne Verlauf, Akku, Login und ohne Standort im Seitentext, nach Ablauf und Beenden 404; Kartenleser übersteht jede beschädigte Datei; Karte nur mit passendem SHA-256 und nie in die Sicherheitsreserve; fehlende Karte hält kein Update auf; Abfragen der offenen Karte verlängern die Sitzung nicht; im Labor Meldung im Format von OwnTracks über HTTPS, Karte und Link außerhalb der Karte im Browser, Wahl, Abwahl und Update |
| T75 | Installer und Jobausführer: Hält der Installer die Sperre, endet der Jobausführer ohne Aufräumen, Zeitplan und Aufträge; läuft ein Auftrag, wartet der Installer, nennt ihn und liest erst danach den Zustand; Wiederherstellung und Vollbackup verhindern einen Installer und umgekehrt; der vom Jobausführer gestartete Installer blockiert sich nicht; unlesbarer Betriebsspeicher hält eine Reparatur nicht auf; im Labor frische Installation aller Komponenten, während der Jobausführer alle zwei Sekunden startet; Schlussmeldung nennt genau die von nftables geöffneten Ports |
| T76 | Update bei knapper Platte: Unter dem nötigen Platz und bei abgelehnter Vorprüfung wird zurückgestellt, ohne dass ein Dienst neu startet, mit Grund und Zahlen; zwischen 6 und 9,4 GiB frei gelingt das Update; ein mitten im Lauf getöteter Installer führt auch unter 4,5 GiB freiem Platz zur vollständigen Rücknahme; danach bleibt keine Reservierung übrig; nach unvollständiger Rücknahme laufen die Dienste wieder; im Labor auch der Weg eines Servers, der am Update auf v2.7 gescheitert ist |
| T77 | Neuinstallation aus dem Vollbackup: Server mit allen Komponenten und echten Clients (Nextcloud-Programm, IMAP, XMPP, OwnTracks, WireGuard, Lernspiele), Umzugsbackup, frische VM mit kleinerem Nextcloud-Speicher, ein Restore-Befehl; danach jeder Client ohne Änderung angemeldet, ETags und UIDs gleich, wartende Nachricht, Einladungscode, Links, Erscheinungsbild und Port-25-Nachweis gültig; dieselben Dienste wie vorher; Umzugsmodus: Abbruch und Stromausfall im Download starten alles wieder, nach vollständiger Auslieferung bleibt alles auch über Neustart angehalten, kein Update, kein Fehlalarm, „Umzug abbrechen“ gibt frei; fehlende Komponente, fremde Domain, zu kleine Festplatte vor dem Lesen abgelehnt; zu kleiner Bereich wird vergrößert; abgeschnittenes Archiv ändert nichts |
| T78 | Paketquellen: Spiegel des Anbieters in `sources.list`, `*.list` und `*.sources` werden bei Installation, Update und vor dem Wartungslauf durch deb.debian.org und security.debian.org ersetzt, der erste Stand ist gesichert, Quellen von FamilienWölkchen bleiben, fremde Quellen unverändert und Abbruch der Vorprüfung, Wiederholung ohne Änderung; `apt-get update` ohne Fehler |
| T79 | VPN-Ausgangs-Mixer nach außen: Mitschnitt beim nachgebildeten Anbieter mit zwei Geräten verschiedener Betriebssystem-Merkmale (TTL 64 und 128, DSCP, Zeitstempel, Quellports, IP-Kennung) zeigt eine Absenderadresse, eine TTL, DSCP 0, keine TCP-Zeitstempel und keinen Quellport eines Geräts; Webseiten, DNS und große Downloads funktionieren weiter |
| T80 | Kryptoagilität: Register und `docs/kryptografie.md` stimmen überein, und die Prüfung der Verfahren liegt für die aktuelle Version vor; HTTPS, 993, 465, 25, 5223 und SSH handeln hybrid aus, klassische Clients verbinden sich weiter; Sicherungsschlüssel hybrid und klassisch je mit Rundreise; neues VPN-Gerät mit Zusatzschlüssel verbindet sich, auch nach Neustart und Wiederherstellung, Gerät ohne Zusatzschlüssel unverändert |
| T81 | Dienstüberwachung: angehaltener Verwaltungsbereich startet innerhalb von zwei Minuten ohne Meldung, nicht aber in einer Ruhezeit; bleibt er nicht oben, folgt die Meldung; Mail kennzeichnet behobene Ereignisse; erfolgreicher Auftrag erledigt den früheren Fehlschlag |

Datenschutztests können nur die untersuchten Pfade und Versionen nachweisen;
zusätzlich sind Konfiguration und Datenmodell zu prüfen. Ein einfaches Suchen nach
einer einzelnen IP-Zeichenfolge allein beweist nicht die vollständige Abwesenheit
von codierter oder an anderer Stelle persistierter Information.

## 24. Dokumentation und Freigabe

README.md hat zwei Teile. Der erste Teil beschreibt das Projekt in einfacher,
nichttechnischer Sprache für alle: was FamilienWölkchen ist, was es bietet, für
wen es gedacht ist, welche Grenzen es hat und wie weit die Entwicklung ist. Der
zweite Teil erklärt Betreibern Installation und Nutzung ausführlich und Schritt
für Schritt: Voraussetzungen und zwingende Abbruchprüfungen, konkrete
DNS-/Port-25-Hilfe, SSH-Zugang, den Release-Public-Key mit Fingerprint aus
Abschnitt 5.6 und dessen unabhängigen Abgleich, die Prüfung des signierten
Startskripts vor seiner Ausführung mit jedem Befehl (Abschnitt 5.8), Optionen,
ersten Login, TOTP, Root-Notfallbefehl, täglichen Betrieb, Benachrichtigungen,
U1-Verzögerung, Signaturstatus, Lückenabgleich mit osv.dev, Integritätsprüfung,
Sicherung und Restore sowie den Schutz gegen Zugriffe beim Serveranbieter mit der
LUKS-Anleitung für Hetzner (Abschnitt 9.4). Ganz oben steht augenzwinkernd, aber gut
sichtbar die Spendenbitte mit ko-fi.com/posteulen (Abschnitt 10.1), davor ein buntes
Statistikbild (Zeilen Code, Größe des Repositorys, erstes Release, Zahl, Abstand und
Alter der Releases; `tools/statistik.py`, täglich per GitHub-Workflow auf dem Zweig
`statistik` erneuert, ohne Fremddienst), gleich danach der
Hinweis, dass FamilienWölkchen nach der Installation ohne weitere Einstellungen
benutzbar ist und alle Wahlmöglichkeiten Angebote für später sind. Alle Optionen, Defaults und Auswirkungen
aus einer mit der Implementierung synchron gehaltenen Liste dokumentieren.
Solange es keine installierbare Freigabe gibt, sagt der zweite Teil das klar.

SPEC.md beschreibt vollständig und eigenständig den aktuellen Produktplan und
Entwicklungsstand: Anforderungen, Stufen, Schnittstellen, Grenzwerte, Datenschemata,
Fristen, Sicherheitsgrenzen, Releaseformat und reproduzierbare Prüfungen. Die
Dokumentation enthält das für eine unabhängige Neuimplementierung erforderliche
Wissen. Erreichte Eigenschaften nur nach bestandener zugehöriger Prüfung ausweisen.

Jede freigabefähige Softwareversion erhält die passenden vorbereiteten lokalen
Build-, Signier-, Verifikations- und GitHub-Veröffentlichungsbefehle. Der
Entwickleragent nennt die konkrete vX.Y, Commit-ID, Dateinamen und lokalen
Signierschlüsselpfade; private Schlüsseldaten werden nicht angefordert oder
veröffentlicht. Diese Befehle und die Updateanleitung legt er erst vor, wenn die
Version vollständig fertig ist: Code, Tests, lokale Abnahme (22.3), SPEC.md,
PROMPT.md, README.md, Release-Notes und CHANGELOG.md committet und gepusht. Die erste fertige
Softwarefreigabe hieß v1.0.

Die Hardwareunterstützung, einzelne Sicherheitsnachweise und rechtliche
Betreiberpflichten sind getrennte Fragen. Kein automatisches Sicherheits- oder
Rechtskonformitätssiegel. Ein prüfbarer Zustand ist keine Garantie allgemeiner
Angriffsfreiheit. Grenzen von SMTP-TLS, Torrent-Erkennung, fremdem DoH, Tor-UDP,
externen Kopien, Ausgang über einen VPN-Anbieter, unverschlüsselt gespeicherten
Mails ohne zweiten Faktor für IMAP,
fehlendem Inhaltsspamfilter, sofort endgültigem Löschen in Nextcloud und fehlenden
Push-Benachrichtigungen der Nextcloud-Apps in einfacher Sprache erklären.

### 24.1 SPEC.md, PROZESS.md, PROMPT.md und README.md zeigen ausschließlich die aktuelle Fassung

Nach jeder Änderung an Produktplan oder Softwarestand – jeder Stufe, jedem Update,
jeder Freigabe und jeder Planänderung durch den Herausgeber – werden SPEC.md,
PROZESS.md, PROMPT.md und README.md im selben Arbeitsschritt aktualisiert, spätestens vor dem
Commit, der die Änderung enthält. Danach beschreiben alle vier Dateien vollständig
und ausschließlich den aktuellen Stand; Kopfangaben zu Stand und
Implementierungsstatus werden mit angepasst. README.md folgt dabei dem
zweiteiligen Aufbau aus Abschnitt 24.

Überholte Aussagen werden entfernt oder durch die geltende Regel ersetzt, nicht
nachgezeichnet. In SPEC.md, PROZESS.md, PROMPT.md und README.md stehen daher keine Änderungslisten,
Versionsvergleiche, durchgestrichenen oder als „alt“ markierten Passagen und keine
Formulierungen wie „früher“, „neu“, „nicht mehr“ oder „geändert gegenüber“, sofern
sie sich auf frühere Fassungen dieser Dokumente oder des Plans beziehen. Die
Entwicklungsgeschichte liegt allein in der Git-Versionsgeschichte, den Berichten unter
`docs/` und `audits/`, den
Commit-Nachrichten und den Releaseinformationen: `release-notes/vX.Y.md` je Version
ausführlich mit Prüfnachweisen und `CHANGELOG.md` als Übersicht aller Versionen,
neueste oben, je Version mit „Neu“, „Geändert“, „Behoben“, „Geprüft“ und einem
Abschnitt „Hinweise für Betreiber“.

Kein Verlauf in diesem Sinne ist aktuelles Produktverhalten, das ältere Zustände
betrifft, etwa Upgradepfade, Rückstufungsschutz oder die Wiederherstellung älterer
Backups. Solche Regeln bleiben als geltende Anforderungen beschrieben.

## 25. Primärquellen und erneute Prüfung

Steht in [PROZESS.md](PROZESS.md), Abschnitt 25.

## 26. Releasevorbereitung, SSH-Signierung und Veröffentlichung

Steht in [PROZESS.md](PROZESS.md), Abschnitt 26 mit den Unterabschnitten 26.1 bis 26.3.
