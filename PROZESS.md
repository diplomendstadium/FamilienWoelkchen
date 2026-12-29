# FamilienWölkchen – Arbeitsprozess

Aktuelle Softwareversion: **v2.11**. Stand: 30. Dezember 2026.
Produktspezifikation: [SPEC.md](SPEC.md). Arbeitsauftrag: [PROMPT.md](PROMPT.md).

Dieses Dokument beschreibt, wie FamilienWölkchen entwickelt, geprüft und
freigegeben wird. Es ist für den Agenten genauso verbindlich wie SPEC.md; die
Kernregeln (SPEC.md Abschnitt 0) gehen vor. Die Abschnitte tragen die Nummern 22, 25
und 26, auf die SPEC.md, die Berichte und das Releasewerkzeug verweisen; andere
Abschnittsnummern hier beziehen sich auf SPEC.md.

## Nachweise

Alle Bestandteile der Spezifikation sind umgesetzt und
geprüft. Die Nachweise stehen in den Stufenberichten `docs/s0` bis `docs/s9` (Stufen
nach 22.2) und für Startseite mit „Sonstiges“ (10.1), Schutz gegen Eingriffe über die
Virtualisierung (9.4), Warnmails (15.2) und Integritätsprüfung (16.5) in
[docs/v1.1/labor](docs/v1.1/labor), für AppArmor-Profile (5.2), Anmeldung nur mit
Passwort (7.1) und den Updatepfad ab v1.0 (26.1) in
[docs/v1.2/labor](docs/v1.2/labor), für Impressum und Werkzeuge als Progressive Web
App (10.1), Ausgang über einen VPN-Anbieter (12.5), Cache-Leerung bei „DNS jetzt
prüfen“ (15.1), Empfangsvermerk (15.2) und die Anzeige während eines Updates (18.4)
in [docs/v1.3/labor](docs/v1.3/labor), für Anzeige „Eigenes VPN“ und Fußleiste
(10.1), Erscheinungsbild von Nextcloud (10.2), mehrere VPN-Anbieter (12.5), Liste L8
(13.1) und getrennte Versandgrenzen (15.3) in [docs/v1.4/labor](docs/v1.4/labor), für
wählbare Erscheinungsbilder (10.1, 10.2), Etherpad-Wiederwahl und Speichervergrößerung
in der Verwaltung (3.3.1, 10.3), IPv6 nachträglich (3.3.2) und die Ruhezeiten der
Ausfallmeldung (16.4) in [docs/v1.5/labor](docs/v1.5/labor), dazu die Abnahme auf
zwei echten Servern in [docs/v1.5/echtserver.md](docs/v1.5/echtserver.md), für die
Werkzeuge CookieCollector und Kfz-Kosten, Zählerstände mit Dateiauswahl (10.1) und den
Nextcloud-Hintergrund (10.2) in [docs/v1.6/labor](docs/v1.6/labor), für die
Domain-Abkürzung (6.2), Nextcloud-Updates mit eigenem Checkpoint und Rechten des
Programmcodes (18.3) und das Update v1.6 → v1.7 in [docs/v1.7/labor](docs/v1.7/labor),
für die Lernspiele (10.5), den nach Geräten getrennten DNS-Weg im Tor-Modus (14) und
das Update v1.7 → v1.8 in [docs/v1.8/labor](docs/v1.8/labor), für maskierte
Kontaktadressen (10.1), Geschwindigkeitsmessungen der VPN-Anbieter (12.5), die
Schaubilder von DNS-Filter (13.3) und Mail (15.4), die rollierende Pad-Topliste
(11.3) und das Update v1.8 → v1.9 in [docs/v1.9/labor](docs/v1.9/labor), für die
Datenmenge aller Geräte (12.3), den VPN-Ausgangs-Mixer mit Schwelle 100 Mbit/s (12.5),
Komponente und Abhilfe im Lückenabgleich (18.5) und das Update v1.9 → v1.10 in
[docs/v1.10/labor](docs/v1.10/labor), für XMPP (10.7), die Tor-Freigaben (10.6), die
Wahl der Komponenten (3.3.1) und das Update v1.10 → v2.0 in
[docs/v2.0/labor](docs/v2.0/labor);
das Freigabeformat beschreibt
[docs/freigabeformat.md](docs/freigabeformat.md). Geprüft wird lokal in virtuellen
Maschinen und, wenn der Herausgeber sie bereitstellt, auf echten Servern (22.3).

## 22. Entwicklungsstufen und Abnahmekriterien

Die Stufen S0 bis S9 führen zur vollständigen ersten Softwarefreigabe v1.0.
Jede Stufe liefert ihren implementierten Umfang, eine konsistente SPEC.md,
betroffene Dokumentation und reproduzierbare Testnachweise. Teilstände sind als
solche gekennzeichnet. S0 enthält isolierte Machbarkeitsprüfungen. Öffentliche
Produktfreigabe erst nach Gesamtprüfung; keine abweichenden Versionsnummern für
die Arbeitspakete vergeben.

### 22.1 Arbeitsweise je Stufe

Vor jeder Umsetzung Abschnitt 0 (Kernregeln) und die der Stufe zugeordneten
Abschnitte (Tabelle in Abschnitt 22.2) vollständig lesen, außerdem geltende
Repository-Anweisungen und den Implementierungsstand. Berührt eine Aufgabe weitere
Abschnitte, werden auch diese vollständig gelesen. Upstream-Versionen, Sicherheitsmeldungen und
Schnittstellen anhand der Primärquellen (Abschnitt 25) prüfen. Je Stufe:

1. Relevante Anforderungen und Abhängigkeiten bestimmen; kritische Schnittstellen
   und Sicherheitsgrenzen zuerst isoliert nachweisen.
2. Vorhandene gepflegte Projekte bevorzugen (Abschnitt 3.4, Regel 11).
3. Implementieren und sinnvolle Verhaltens-, Negativ-, Integrations- und
   Ausfallprüfungen ausführen. Keine Produktivdaten als Testmaterial verwenden.
4. Frische Installation, fehlgeschlagene Vorprüfung, Wiederholung und relevante
   Update-/Restorewege prüfen. Ergebnis und Grenzen ehrlich dokumentieren.
5. SPEC.md, README.md, DEPENDENCIES.md, Optionslisten und Releaseinformationen
   zusammen mit dem tatsächlichen Softwarestand konsistent halten. SPEC.md,
   PROMPT.md und README.md werden nach Abschnitt 24.1 auf die aktuelle Fassung
   gebracht, im Rahmen der Änderungsrechte unten. Bei Widerspruch zwischen
   PROMPT.md und SPEC.md gilt SPEC.md.
6. Kleine nachvollziehbare Commits erstellen; bestandene Prüfungen, offene
   Anforderungen und nächste Stufe konkret benennen.
7. Nach Abschluss der Stufe anhalten und den Stufenbericht vorlegen.

Änderungsrechte an SPEC.md, PROMPT.md und README.md: Eigenständig ändert der
Entwickleragent nur Statusangaben (Stand, Implementierungsstatus, erreichte
Nachweise), gemessene Werte, konkret gewählte Versionen und Abhängigkeitslisten.
Jede Änderung an Anforderungen (MUSS/SOLL/KANN), Grenzwerten und Budgets, Umfang,
Tests, Abläufen oder sonstigen Vorgaben legt er dem Herausgeber zuerst als Vorschlag
mit Begründung, Optionen und Empfehlung vor und arbeitet sie erst nach dessen
Zustimmung ein. Wo diese Spezifikation „nach Messung anpassen“ oder „S0 korrigiert“
sagt, liefert er die Messung und einen solchen Vorschlag.

Stufenbericht und Haltepunkt: Nach jeder Stufe S0 bis S9 hält der Entwickleragent
an und legt einen Bericht vor: erreichter Umfang, Testnachweise mit Ergebnis,
Abweichungen von der Spezifikation, offene Produktfragen mit Optionen,
Änderungsvorschläge an SPEC.md, PROMPT.md oder README.md und Plan der nächsten
Stufe. Die nächste Stufe beginnt erst nach Zustimmung des Herausgebers. Nach S9
gehört dazu die vorbereitete Befehlsfolge nach Abschnitt 26.

Routineentscheidungen innerhalb dieser Vorgaben trifft der Entwickleragent selbst.
Bei fehlenden unverzichtbaren Eingaben oder einer notwendigen Produktentscheidung
fragt er auch innerhalb einer Stufe gezielt beim Herausgeber nach.

Nachrichten des Herausgebers während laufender Arbeit unterbrechen diese nur, wenn
er das ausdrücklich verlangt. Sonst führt der Entwickleragent den begonnenen Schritt
(etwa einen Laborlauf, Build oder Test) zu Ende und wendet sich danach den neuen
Ideen und Fragen zu; eine Frage nach dem Stand beantwortet er kurz, ohne laufende
Arbeit abzubrechen.

### 22.2 Stufen

| Stufe | Abgegrenztes Ergebnis | Eintritt/Abnahme |
|---|---|---|
| S0 – Machbarkeit und Freigabematrix | Konkrete Upstream-Versionen/Lizenzen, Gesamtlizenz und Lizenzpflichten je ausgeliefertem Programm; Sicherheits-/Datenplan; geprüfte SSHSIG-Freigabe, Komponentenrahmen und Bezugsweg je externer Komponente, Versionsparser, Releasewerkzeuge mit Testbuild-Prüfung; Hooks, Speicherverfahren und Ressourcenmessung | Nachweise für SSHSIG-Prüfung, Testbuild-Trennung, Komponentenrahmen und Upstream-Authentifizierung je Bezugsweg, große vX.Y-Werte, Nextcloud-Erstwechsel/Passwortspeicherung/getrennte Linkpasswortlänge/Außenkontakte, DNS-Zähler ohne Querylogs, Tor-DNS, Mail-Zustellstatus, Absenderkorrektur per Milter vor der DKIM-Signatur, Postfachpasswortverfahren unter Dovecot, Sperrlisten-Nutzungsbedingungen, sechs Listen, RAM-Bedarf für 4 GB und 2 GB und hartes Plattenbudget |
| S1 – Sicherer Basishost | Verbindliche Vorprüfung, Startskript, Installer, SSH, Firewall, HTTPS, lokaler Resolver und NTS, Dienstkonten, Broker, Rohlogvermeidung und Autostart | Falsches DNS, fehlende Werkzeuge/Ressourcen und nicht prüfbare öffentliche Pfade verursachen Abbruch vor dauerhaften Änderungen; Port-25-Problem erzeugt nur Warnung; erfolgreiche Installation, Wiederholung, Sandbox-Negativtests und Reboot |
| S2 – Eigene Verwaltung | Drei getrennte Anmeldedomänen, Erstwechsel, TOTP/Codes, Root-Notfallbefehl, sichere Sitzungen, Loginschutz mit /64-Bündelung und VPN-Kontingent, Grundoberfläche mit wählbarem Erscheinungsbild, Startseite und typisierte Ereignisse | Parallele Codeverwendung, Sitzungs-/CSRF-/Objektrechte, Sperrzustände und Notfallzurücksetzung geprüft; keine zweite Oberfläche umgeht den Faktor einer anderen |
| S3 – Betrieb und Sicherungsgrundlage | Jobengine, Speicherautomat, Metriken, Selbsttests, Benachrichtigungen, Live-Diagnose, tägliche Updatepipeline für signierte U1-Updates mit Verzögerung und rahmengebundene U2-Updates, Lückenabgleich, kleine Backups, Backup-Erinnerung und Restoregrundlage | SSH-Signatur-/Hash-/Versionsfehler blockieren U1, Upstream-Signatur-/Quellen-/Rahmenfehler blockieren U2; Verzögerungsregeln; ENOSPC-, Inoden-, Update-, Reboot- und Backupabbrüche; kleiner frischer Restore |
| S4 – Nextcloud | Konten, Notes, TOTP-Pflicht, Freigaberegeln, Föderation aus, kein Mailversand, abgeschaltete Außenkontakte, keine reversible Passwortkopie/Client-IP-Daten, Papierkorb aus, harte Speichergrenze | Web und WebDAV/API bis Erstwechsel und TOTP-Einrichtung gesperrt; Freigabe- und Föderationsregeln auch per API durchgesetzt; 20-GB-Dateiprofil, parallele Uploads und kleine freie Reserve getestet; komponentenspezifischer Backup-/Updateadapter |
| S5 – Etherpad | Öffentlicher Editor und Startseite, Erklärungstext, Fristplugin mit 24-Stunden-Frist für unbearbeitete Pads, Sperren/Löschen durch den Admin, Abwahl mit Löschung, Zähler, Limits | Gleichzeitige Bearbeitung; Monats-/Sommerzeit-/Ablauftests; abgelaufene und gesperrte offene Pads gesperrt; vollständige Revisionenbereinigung und Backupintegration |
| S6 – WireGuard und DNS | Geräte, Schlüssel, Ablauf/Widerruf, voller Dual-Stack-Tunnel, Blocklisten/DoH/Cache, Statistik und Anleitungen | Kein offener Resolver; Spoofing/Peerzugriff gesperrt; Listenfehler behalten Altstand; DNS-Fallback und Statistikformeln; Datenhaltung/Restart/Ablauf geprüft |
| S7 – Tor-Modus | Isolierter per-Peer-Torpfad mit geschlossenem Fehlerverhalten | Paketbeobachtung beweist keine direkten Nutzdaten-/DNS-/IPv6-Wege bei allen Ausfall- und Umschalttests; normale Peers bleiben funktionsfähig |
| S8 – Mailserver | Verifizierte Domains, abschaltbares Catchall, manuelle und beim Versand angelegte Aliase, Sammelpostfach und Alias-Postfächer mit IMAP und Submission, Absenderregeln und Absenderkorrektur, Kontingente und Versandgrenzen, Basisprüfung gegen Spam, Port-25-Nachweis mit Prüfadresse, Sperren, Summen, TLS und Queuegrenzen, Testadressen-Blöcke, Autoconfig für Thunderbird und Anleitung für Mailprogramme; erster Testserver bei Hetzner | Kontrollierte Gegenstellen und echter externer Mailanbieter; keine Spoof-/Open-Relay-Wege; Absenderkorrektur und 90-Tage-Ablauf, gemischte Empfänger, Kontingent-/Queue-/TLS-Fehler, Spamprüfung, richtige Zählung und Backup-/Restoreadapter |
| S9 – Gesamtprodukt v1.0 | Vollständiger Backup-/Restoreweg, Installer mit zwingender Vorprüfung, sämtliche U1- und U2-Updatewege, Last-/Ausfallabnahme und kopierbarer Veröffentlichungsablauf | Frischer Restore, signierter Gesamtupdatepfad mit Testbuilds, 24-Stunden-Referenzlast auf der Standardreferenz (ungefähr 2 vCPU/4 GB/40 GB) und Nachweis der 2-GB-Auswahl; alle Muss-Tests, Dokumentation und geprüfte Signier-/GitHub-Befehle für v1.0 vollständig; echt signierte v1.0 unmittelbar nach Veröffentlichung auf frischer VM nach README abgenommen |

Lesezuordnung je Stufe (zusätzlich immer Abschnitt 0 und die jeweils betroffenen
Tests aus Abschnitt 23):

| Stufe | Vollständig zu lesende Abschnitte |
|---|---|
| S0 | 1–5, 8, 18, 20, 22, 25, 26 |
| S1 | 2, 3, 5, 6, 8, 9, 19, 21, 24 |
| S2 | 3.4, 5.2, 7, 8, 10.1, 16.1, 21 |
| S3 | 5.6, 5.7, 8, 16, 17, 18, 19, 21 |
| S4 | 7, 8, 10, 17, 18.3, 19 |
| S5 | 3.3.1, 7.4, 7.5, 8, 11, 17, 19 |
| S6 | 6, 8, 12, 13 |
| S7 | 6, 12.2, 13.2, 14 |
| S8 | 6, 7, 8, 9.2, 15, 16.4, 17, 19 |
| S9 | Gesamte Spezifikation |

### 22.3 Testumgebung und Handgriffe des Herausgebers

Entwickelt und geprüft wird grundsätzlich lokal: Unit- und Integrationstests (`go test ./...`) und
lokale KVM-VMs mit den Eckwerten der Referenz (Abschnitt 20.2), einer Infrastruktur-VM
mit DNSSEC-signierter Testzone `familie.test`, Pebble als Labor-Zertifizierungsstelle,
lokalen Mailgegenstellen und einem lokalen Freigabeserver für Updatepfade, alles mit
Testbuilds (Abschnitt 5.7). Die Skripte liegen in `docs/s1/labor` (Grundaufbau) und
`docs/vX.Y/labor` (Abnahme der Version vX.Y, ab v1.1). Was sich so nicht prüfen lässt, wird offen
benannt und nicht als geprüft ausgegeben: Zustellung an fremde Mailserver und deren
Spamfilter, Reverse-DNS beim Hoster, Let's Encrypt selbst, Port-25-Sperren und
Eigenheiten bestimmter Hoster. Diese realen Wege sind mit v1.0 auf einem echten
Server bei Hetzner mit Port-25-Freigabe, Testdomain und externem Testpostfach
nachgewiesen (Stufenberichte S8 und S9); Werte jener Testumgebung stehen nie im
Repository.

**Abnahme auf echten Servern.** Stellt der Herausgeber für eine Version echte Server
mit eigenen Domains bereit (für v1.5 zwei vServer), ergänzt diese Abnahme die
Laborabnahme, ersetzt sie aber nicht: Zerstörende Tests, Tests mit verstellter Uhr
und Fehlerinjektion an Daten bleiben im Labor. Ausnahme ist der VPN-Ausgang über
kommerzielle Anbieter, den das Labor nicht echt nachbilden kann: Trägt der
Herausgeber in der Verwaltung echte Anbieterverbindungen ein (die Zugänge sieht und
nutzt der Agent nicht), prüft der Agent dort Verteilung, Störungen einzelner und
aller Verbindungen, Tor-Störungen, Moduswechsel und den Wechsel nach zwei Stunden mit
einem Testgerät in einem eigenen Netz-Namensraum und zählt dabei jedes Paket, das am
Tunnel vorbei ins Internet ginge. Auf den echten Servern liegt der Schwerpunkt
auf dem Schutz der Nutzerdaten und dem Schutz des Servers vor Angriffen aus dem
Internet (Prüfung von außen und vom jeweils anderen Server) sowie auf allen
Mailwegen: Versand in beide Richtungen zwischen den Servern und mit einem externen
Postfach, bei dem der Herausgeber hilft. Regeln:

- Der Agent erzeugt für die Abnahme einen eigenen SSH-Schlüssel; der Herausgeber
  hinterlegt dessen öffentlichen Teil für root. Der private Teil bleibt außerhalb des
  Repositorys und wird nach der Abnahme gelöscht.
- DNS- und PTR-Einträge setzt der Herausgeber beim Anbieter selbst, nach den Tabellen
  im README. Zugangsdaten zu Anbieter- oder Domainkonten erhält der Agent nie.
- Domains, Adressen, Schlüssel und Zugangsdaten dieser Server stehen nie im
  Repository, auch nicht in Berichten; Berichte nennen sie nur „Server A“ und
  „Server B“.
- Installiert wird zuerst ein Testbuild (Abschnitt 5.7); nach der Veröffentlichung
  folgt auf Wunsch die signierte Vorversion mit Update auf die signierte neue Version.
- Vor einem produktiven Einsatz werden die Server neu installiert.

**Feste Grenzfälle.** Ändert eine Version Komponenten, ihre Auswahl, Volumes,
Speicher- oder Größengrenzen, enthält ihre Laborabnahme immer:

- eine Grenzinstallation auf einem Server mit 25 GB Platte, allen Komponenten und der
  größten Nextcloud, die die Vorprüfung zulässt, mit anschließendem Update;
- einen Messlauf mit 2 GB RAM (Spitzen aller Dienste unter Last, Abgleich mit dem
  Bedarfsregister, SPEC 3.3.1);
- die größte zulässige Datei jeder Größengrenze, ungedrosselt, und Uploads über eine
  auf 1 Mbit/s gedrosselte Leitung, bei denen jeder Teil länger dauert als jede
  kürzere Frist im Weg, damit Fristen und Aufräumregeln echte langsame Verbindungen
  aushalten.

Was davon in einer Version nicht läuft, steht mit Grund unter „Nicht geprüft“ in
den Release-Notes.

**Externe Prüfung.** Jede Hauptversion (vX.0), mindestens aber eine Version im Jahr,
bekommt ein unabhängiges Review. Der Bericht liegt unverändert unter
`audits/JJJJ-MM-TT_vX.Y_Prüfer.pdf`; [audits/README.md](audits/README.md) hält fest,
was aus jedem Befund wurde, das README nennt Version, Ergebnis und Schlüsse. Der
Agent beantwortet jeden Befund in `docs/vX.Y/planung.md` der Folgeversion
(übernommen mit Option und Empfehlung, oder begründet abgelehnt) und prüft dabei
auch, welche Vorbeugung ähnliche Befunde künftig verhindert.

Der Entwickleragent erhält keine API-Tokens, Passwörter oder Kontozugänge des
Herausgebers. Signieren und Veröffentlichen bleiben Handgriffe des Herausgebers
(Abschnitt 26).

### 22.4 Zeitplan vor Bau und Abnahme einer Version

Bevor der Entwickleragent eine Version vX.Y oder einen Testbuild für die Laborabnahme
baut und prüft, legt er dem Herausgeber einen Zeitplan vor: die Schritte (Build,
`tools/test`, VMs, einzelne Abnahmeteile, Releasevorbereitung) mit geschätzter Dauer
und voraussichtlicher Fertigstellung als Uhrzeit. Ausdrücklich nennt er jede
Wartezeit, die an eine Tageszeit, ein Datum oder einen Zeitablauf gebunden ist (etwa
Warnmails erst ab 08:00 Uhr, die Updateprüfung um 04:00 Uhr, Verzögerungs- oder
Monatsfristen). So kann der Herausgeber eingreifen, bevor sich eine Abnahme um
Stunden verlängert.

Zeitgesteuerte Ereignisse (Uhrzeitfenster, tägliche und monatliche Läufe,
Verzögerungen, Fristen, Ablaufzeiten) werden über Unit-Tests mit eingestellter Uhr
geprüft: Der Code bezieht die Zeit über eine austauschbare Uhr, und die Tests
setzen sie auf die Grenzfälle (kurz vor und genau zur Uhrzeit, Monats- und
Jahreswechsel, Sommer- und Winterzeit in Europe/Berlin, Neustart dazwischen). Die
Laborabnahme wartet nicht auf Uhrzeiten oder Fristen. Sie prüft nur, dass der
zeitgesteuerte Weg im echten System angeschlossen ist und ohne Warten auf eine
Uhrzeit nachweisbar wirkt; den zeitlichen Teil verweist sie auf die Unit-Tests. Ein
Warten im Labor auf eine Tageszeit oder Frist gibt es nur, wenn der Herausgeber es
nach dem Zeitplan ausdrücklich wünscht.

Verschiebt sich der Zeitplan deutlich (mehr als etwa 30 Minuten) oder kommt eine neue
Wartezeit hinzu, legt der Agent vor dem Weiterarbeiten einen angepassten Zeitplan
mit Grund vor.

### 22.5 Verkürzte Abnahme bei reinen Werkzeug-Updates

Ändert eine Version gegenüber der vorigen Freigabe ausschließlich Dateien unter
`internal/sonstiges/werkzeuge` samt den zugehörigen Tests und Dokumenten
(Werkzeug-Update), besteht ihre Abnahme vor dem Signieren nur aus:

1. `tools/test` (`go test ./...` und die übrigen Prüfungen),
2. einer Browserprüfung der geänderten Werkzeuge: über HTTPS von einer
   Laborinstanz, als installierte App und als heruntergeladene lokale Datei,
3. einem einzigen Updatelauf von der vorigen auf die neue Version in einer
   Labor-VM mit anschließendem Selbsttest und Integritätsprüfung ohne Befund.

Frische Installation, Wiederherstellung sowie Last-, Ausfall- und
Komponententests entfallen. Der Updatelauf bleibt, weil die Werkzeuge im Programm
eingebettet sind und jedes Werkzeug-Update eine vollständige signierte U1-Freigabe
ist. Die Prüfung der veröffentlichten Dateien (Abschnitt 26.3, Teil 2) bleibt
unverändert. Berührt eine Version auch nur eine Datei außerhalb dieses Bereichs,
gilt die vollständige Abnahme. Weil jede Version nach Abschnitt 5.4 auch alle
Abhängigkeiten aktualisiert, gilt die verkürzte Abnahme nur, wenn diese
Aktualisierung nichts geändert hat. Den Zeitplan nach 22.4 legt der Entwickleragent auch
für die verkürzte Abnahme vor.

### 22.6 Abschluss jeder Version

Jede Version endet mit diesem Abschluss, ohne dass der Herausgeber ihn eigens
beauftragt:

1. **Vor Beginn:** Unklarheiten klärt der Agent, bevor er anfängt, und schlägt dafür
   jeweils mehrere Optionen mit seiner Empfehlung vor. Er prüft auch, ob die Karte von
   GPS älter als vier Monate ist und mit dieser Version erneuert wird (Abschnitt 26.2).
2. **Aufräumen:** Hat der Herausgeber für die Version Dateien in die
   Entwicklungsumgebung kopiert, die inzwischen eingearbeitet und nicht mehr nötig
   sind, löscht der Agent sie. Hat er keine bereitgestellt, entfällt der Schritt.
3. **Kryptografie prüfen:** Der Agent prüft kurz, ob alle Verfahren aus dem Register
   `internal/krypto` noch als sicher gelten, und erneuert den Abschnitt „Prüfung für vX.Y“
   in `docs/kryptografie.md` (Umfang, Quellen und Folgen: SPEC.md 6.3). Rät eine der
   dort genannten Stellen von einem Verfahren ab, legt er dem Herausgeber Optionen mit
   Empfehlung vor.
4. **SPEC.md und PROMPT.md:** Alle Änderungen und Entscheidungen der Version werden
   eingearbeitet, so dass beide den abschließend implementierten Stand der neuesten
   Version beschreiben und als Vorlage für eine neue, eigenständige Entwicklung
   taugen. Überholtes aus älteren Versionen wird gestrichen oder ersetzt
   (Abschnitt 24.1).
5. **README:** Das README für GitHub wird an die neue Version angepasst.
6. **GitHub:** Der Agent stellt die Version so weit fertig, wie es ohne den
   Herausgeber geht: Commits, Push auf `main`, Release-Notes, Abnahmeberichte und
   die vorbereitete Freigabe nach Abschnitt 26.1.
7. **Signieren und Freigeben:** Zum Schluss legt er die fertig ausgefüllten Befehle
   zum Signieren und Freigeben nach Abschnitt 26.2 mit der Freigabe-Commit-ID vor.

## 25. Primärquellen und erneute Prüfung

Bei Implementierung und Releaseprüfung die folgenden Primärquellen verwenden
und konkrete Versionsseiten sowie Zugriffsdatum festhalten. Bewegliche Dokumentation
ersetzt keine Prüfung der tatsächlich gepinnten Version.

| Bereich | Primärquelle und Bedeutung |
|---|---|
| Hetzner (Referenzanbieter) | https://docs.hetzner.com/cloud/servers/faq/ – Port-25-Freigabe, Reverse-DNS und SMTP-Netzwerkvoraussetzungen; Grundlage der anbieterspezifischen Hinweise, keine Voraussetzung |
| OpenSSH-Dateisignaturen | https://man.openbsd.org/ssh-keygen.1 – SSHSIG mit -Y sign/-Y verify, Namespace, Prinzipal und allowed_signers |
| Git-SSH-Signierung | https://docs.github.com/en/authentication/managing-commit-signature-verification/about-commit-signature-verification – SSH-signierte Tags und Schlüsselzuordnung |
| GitHub-Veröffentlichung | https://cli.github.com/manual/gh_release_create und https://cli.github.com/manual/gh_release_upload – lokale geprüfte Dateien als Release-Assets veröffentlichen |
| Debian-Paketquellen | https://manpages.debian.org/trixie/apt/sources.list.5.en.html und https://manpages.debian.org/trixie/apt/apt_preferences.5.en.html – erlaubte Quellen, `signed-by` und Versionsbegrenzung für U2 |
| Nextcloud-Integrität | https://docs.nextcloud.com/server/stable/admin_manual/issues/code_signing.html – Code-Signierung und Integritätsprüfung von Server und Apps |
| Posteo (Referenz-Gegenstelle) | Offizielle Posteo-Hilfeseiten zu TLS, DKIM und Spamprüfung als externer Absender und Empfänger; konkrete Seiten und Zugriffsdatum in S8 festhalten |
| Anbieter-Sicherungen | https://docs.hetzner.com/cloud/servers/backups-snapshots/overview/ – externe Snapshots sind eine andere Sicherungsklasse |
| Nextcloud-Voraussetzungen | https://docs.nextcloud.com/server/stable/admin_manual/installation/system_requirements.html – unterstützte OS-/PHP-/DB-Kombination und prozessabhängiger RAM-Bedarf |
| Nextcloud-Upgrade | https://docs.nextcloud.com/server/stable/admin_manual/maintenance/upgrade.html – sequentielle Majorupgrades, Migrationen und Grenzen von Downgrades |
| Nextcloud-Sicherung | https://docs.nextcloud.com/server/stable/admin_manual/maintenance/backup.html – konsistente Daten-/Datenbank-/Konfigurationssicherung |
| Passwortkopien | https://github.com/nextcloud/server/blob/master/config/config.sample.php – auth.storeCryptedPassword ausdrücklich prüfen |
| Nextcloud-Versuchsschutz | https://docs.nextcloud.com/server/stable/admin_manual/configuration_server/bruteforce_configuration.html – native IP-basierte Datenhaltung prüfen |
| Nextcloud-Zwei-Faktor | https://docs.nextcloud.com/server/stable/admin_manual/configuration_user/two_factor-auth.html – native TOTP-App, Erzwingung für alle Konten, Backup-Codes und Zurücksetzen |
| Nextcloud-Freigaben | https://docs.nextcloud.com/server/stable/admin_manual/configuration_files/file_sharing_configuration.html – erzwungene Passwörter und Ablaufdaten für Linkfreigaben |
| Nextcloud-Föderation | https://docs.nextcloud.com/server/stable/admin_manual/configuration_files/federated_cloud_sharing_configuration.html – föderiertes Teilen und Lookup-Server abschalten |
| Nextcloud-Verschlüsselung | https://docs.nextcloud.com/server/stable/admin_manual/configuration_files/encryption_configuration.html – Schlüsselablage und Grenzen der serverseitigen Verschlüsselung als Begründung für Abschnitt 10.4 |
| Papierkorb/Versionen | https://docs.nextcloud.com/server/stable/admin_manual/configuration_files/trashbin_configuration.html und https://docs.nextcloud.com/server/stable/admin_manual/configuration_files/file_versioning.html – disabled kann Aufbewahrungsablauf deaktivieren statt Funktion abschalten |
| Etherpad | https://docs.etherpad.org/api/http_api.html und https://docs.etherpad.org/api/hooks_server-side.html – versionierte API, Authentifizierung und echte Bearbeitungshooks |
| WireGuard | https://www.wireguard.com/quickstart/ – Schlüssel, Peerbetrieb und Keepalives |
| Tor | https://spec.torproject.org/socks-extensions.html – TCP, DNS und nicht unterstütztes UDP ASSOCIATE |
| DNS-Grundlage | https://github.com/AdguardTeam/dnsproxy und https://github.com/AdguardTeam/urlfilter – vorhandene Proxy-/Filterbibliotheken und deren Lizenzen |
| DNS-Provider | https://adguard-dns.io/en/public-dns.html, https://developers.cloudflare.com/1.1.1.1/setup/#1111-for-families und https://docs.quad9.net/services/ – konkrete verschlüsselte Endpunkte und Bootstrapadressen |
| SMTP-TLS | https://www.rfc-editor.org/rfc/rfc3207.html und https://www.rfc-editor.org/rfc/rfc8689.html – STARTTLS und erzwungene Transportverschlüsselung |
| Implizites TLS | https://www.rfc-editor.org/rfc/rfc8314.html – IMAP und Submission mit TLS ab Verbindungsbeginn |
| Postfachdienst | https://doc.dovecot.org/ – IMAP, LMTP, Kontingente, Passwortverfahren, Anmeldeverzögerung und Postfix-SASL |
| Postfix-Submission | https://www.postfix.org/SASL_README.html und https://www.postfix.org/MILTER_README.html – Anmeldung, Absenderbindung (smtpd_sender_login_maps) und Milter für die Absenderkorrektur |
| Bestehende Mailserver-Stacks | https://docs.mailcow.email/ und https://mailinabox.email/ – Alternativen prüfen statt eigene SMTP-/IMAP-Funktionen entwickeln |
| Caddy-Zertifikate | https://caddyserver.com/docs/automatic-https – Challengepfade und standardmäßige HTTP-Weiterleitung |
| Passwortschutz | https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html – etablierte Passwortprüfverfahren und Parameteruntergrenzen |
| TOTP | https://www.rfc-editor.org/rfc/rfc6238.html – interoperabler Standard |
| Sicherungsverschlüsselung | https://github.com/FiloSottile/age – etabliertes Archivverschlüsselungsformat und Bibliothek |
| Ressourcenbegrenzung | https://manpages.debian.org/trixie/systemd/systemd.resource-control.5.en.html – MemoryHigh/MemoryMax und cgroups |
| Lokaler Resolver | https://unbound.docs.nlnetlabs.nl/ – rekursive Auflösung, DNSSEC-Validierung, QNAME-Minimierung und Cachegrenzen |
| Zeit | https://chrony-project.org/documentation.html – NTS-Konfiguration und Quellenauswahl |
| Postfix-TLS | https://www.postfix.org/TLS_README.html – Sicherheitsstufen encrypt, dane und secure sowie Richtlinien je Ziel |
| Lückenabgleich | https://google.github.io/osv.dev/api/ – Abfrage-API, gebündelte Abfragen und Ökosystemnamen |
| DNS-Sperrlisten für Mail | Nutzungsbedingungen der in S0 gewählten Listen (etwa Spamhaus); konkrete Seiten und Zugriffsdatum in S0 festhalten |
| Listenrechte | https://github.com/StevenBlack/hosts, https://github.com/hagezi/dns-blocklists, https://adaway.org/hosts.txt, https://github.com/sjhgvr/oisd/blob/main/LICENSE und https://github.com/blocklistproject/Lists – Herkunft und jeweilige Datenlizenzen |

## 26. Releasevorbereitung, SSH-Signierung und Veröffentlichung

### 26.1 Werkzeugvertrag und Verantwortung

Der Entwickleragent bereitet nach jedem releasefähigen Stand die konkreten
passenden Befehle für den Herausgeber vor. Für die erste Software ist dies v1.0;
weitere Freigaben folgen Abschnitt 5.5. Er prüft zuvor Code, Version, vollständige
Tests, Quellcommit, reproduzierbare Artefakte, Komponentenrahmen und Dokumentation.
Die Befehle müssen zu den tatsächlich gelieferten Werkzeugen passen und alle
zum Signieren und Veröffentlichen nötigen Schritte enthalten, mindestens:

- exakte nächste Version im Format vX.Y, geprüfte Commit-ID und Build-/Testbefehle;
- reproduzierbare Releaseartefakte, Komponentenrahmen und unveränderliche Manifestbytes;
- Fingerprintabgleich, `ssh-keygen -Y sign` und lokale Verifikation aller Artefakte;
- SSH-signierter Git-Tag und Upload genau dieser geprüften Dateien als GitHub-Release;
- erforderliche lokale Pfade, Authentifizierungsvoraussetzungen und Abschlussprüfung.

Der Agent erzeugt keine Schlüssel im Namen des Herausgebers, fordert niemals dessen
Private-Key oder Passphrase an und behauptet keine Signierung, die der Herausgeber
nicht selbst durchgeführt hat. Er veröffentlicht nur Dateien, deren Signaturen er
geprüft hat und deren Tag der Herausgeber selbst signiert und gepusht hat.

Herausgeber-Checkliste, die der Agent mit jeder Befehlsvorlage wiederholt:

- Eine passphrasegeschützte Offline-Kopie des privaten Release-Schlüssels liegt
  getrennt vom Signierrechner, etwa auf einem USB-Stick an einem sicheren Ort; ihre
  Lesbarkeit wird gelegentlich geprüft.
- Signiert wird nur auf dem eigenen Signierrechner; der private Schlüssel gelangt nie
  auf Server, Repository, CI oder in eine Weboberfläche.
- Unmittelbar nach dem Veröffentlichen wird die echt signierte Freigabe auf einer
  frischen VM nach README abgenommen (Abschnitt 26.3).

`tools/release` ist das lokale Entwicklerwerkzeug für Releases. Es ist
kein Programm auf dem Produktiv-vServer. Es muss mindestens die Unterbefehle
`prepare`, `verify` und `verify-published` liefern. `prepare` verlangt einen
sauberen Repositoryzustand, eine zulässige noch nicht veröffentlichte Version,
einen konkreten geprüften Commit und einen öffentlichen Signierschlüssel, dessen
Typ und Schlüsselbytes exakt dem Release-Schlüssel aus Abschnitt 5.6 entsprechen;
bei Abweichung bricht es ab. Ebenso bricht es ab, wenn ein Artefakt als Testbuild
gebaut ist oder eine andere Schlüsselkonstante enthält (Abschnitt 5.7).
Es erstellt ohne automatische Signierung die getesteten Dateien, das Startskript mit
eingebetteten Hashes, Quellarchiv, SBOM und das endgültige Manifest. Bereits veröffentlichte Versionen oder vorhandene widersprüchliche
Artefakte werden nicht überschrieben. Gibt es frühere Freigaben (lokale oder
entfernte Tags vX.Y unterhalb der neuen Version), bricht `prepare` ab, wenn
`update_from_minimum_version` in `release/release-policy.json` fehlt, ungültig ist
oder über der neuesten früheren Freigabe liegt: Ohne Updatepfad lehnen laufende
Instanzen die Freigabe ab (so geschehen bei v1.1; seither erlaubt jede Freigabe Updates ab v1.0).

`prepare` erzeugt außerdem ausschließlich für lokale Prüfungen
`allowed_signers.release` für Prinzipal/Namespace familienwoelkchen-release,
`allowed_signers.bootstrap` für Prinzipal familienwoelkchen-release mit Namespace
familienwoelkchen-bootstrap und `allowed_signers.git` mit dem konfigurierten
Git-Tagger-Prinzipal und Namespace git.
Private Signierschlüssel werden dafür nicht gelesen. Der Herausgeber prüft den
angezeigten SHA256-Fingerprint gegen seinen eigenen Schlüssel. Lokale Prüfdateien
sind keine automatisch vom Server zu übernehmende Vertrauenskonfiguration.

Jede releasefähige Vorlage nennt die geprüfte Commit-ID sowie konkrete Pfade und
ersetzt dokumentierte Pfadplatzhalter. Bestehender persönlicher Private-Key und
Passphrase bleiben allein beim Herausgeber. Er führt die Signierung selbst aus;
ein vorhandener eigener SSH-Agent kann die private Hälfte bereitstellen. Der
Entwickleragent und CI liefern keine Signatur in seinem Namen ohne dessen lokale
Signierhandlung. Ein optionaler GitHub-Eintrag seines Public-Keys dient der dortigen
Anzeige; Instanzen verifizieren unabhängig anhand ihres fest hinterlegten Schlüssels.

### 26.2 Kopierbare Befehlsvorlage

Diese Bash-Vorlage beschreibt den verbindlichen Ablauf des Releasewerkzeugs. Sie wird vom Agenten je konkreter Version mit tatsächlichen
Dateipfaden und dem getesteten Commit vorbereitet. Ausführung erfolgt lokal auf
dem Signierrechner mit vorhandenen Werkzeugen, bestandenem Build/Test und bereits
eingerichtetem GitHub-Schreibzugang. Sie erzeugt keine neuen Signierschlüssel.

```bash
set -euo pipefail

FW_VERSION='v2.11'
FW_SIGNING_KEY='/ABSOLUTER/PFAD/ZUM/SSH-SIGNIERSCHLUESSEL'
FW_SIGNING_PUBLIC_KEY="${FW_SIGNING_KEY}.pub"
FW_RELEASE_DIR="dist/${FW_VERSION}"
FW_SOURCE_COMMIT="$(git rev-parse --verify HEAD)"
FW_GIT_SIGNER_IDENTITY="$(git config --get user.email)"
FW_EXPECTED_FINGERPRINT='SHA256:DK6nxysu5WxUkUOh95H7zuizbvoKmk6ZGF+idXa1Mmo'

ssh-keygen -l -E sha256 -f "$FW_SIGNING_PUBLIC_KEY"
test "$(ssh-keygen -l -E sha256 -f "$FW_SIGNING_PUBLIC_KEY" | awk '{print $2}')" \
  = "$FW_EXPECTED_FINGERPRINT"

# Etherpad-Bündel je Architektur reproduzierbar bauen (Node.js 26, Netz zu GitHub
# und npm). Die Prüfsummen müssen dem Pin release/etherpad.json im Commit entsprechen.
tools/release etherpad --output "$FW_RELEASE_DIR.etherpad.tar.gz"
tools/release etherpad --arch arm64 --output "$FW_RELEASE_DIR.etherpad-arm64.tar.gz"

tools/release prepare \
  --version "$FW_VERSION" \
  --commit "$FW_SOURCE_COMMIT" \
  --etherpad "$FW_RELEASE_DIR.etherpad.tar.gz" \
  --etherpad-arm64 "$FW_RELEASE_DIR.etherpad-arm64.tar.gz" \
  --signing-public-key "$FW_SIGNING_PUBLIC_KEY" \
  --git-signer-identity "$FW_GIT_SIGNER_IDENTITY" \
  --output "$FW_RELEASE_DIR"

for FW_MANIFEST in release.json release-arm64.json; do
  ssh-keygen -Y sign \
    -f "$FW_SIGNING_KEY" \
    -n familienwoelkchen-release \
    "$FW_RELEASE_DIR/$FW_MANIFEST"

  ssh-keygen -Y verify \
    -f "$FW_RELEASE_DIR/allowed_signers.release" \
    -I familienwoelkchen-release \
    -n familienwoelkchen-release \
    -s "$FW_RELEASE_DIR/$FW_MANIFEST.sig" \
    < "$FW_RELEASE_DIR/$FW_MANIFEST"
done

ssh-keygen -Y sign \
  -f "$FW_SIGNING_KEY" \
  -n familienwoelkchen-bootstrap \
  "$FW_RELEASE_DIR/familienwoelkchen-install.sh"

ssh-keygen -Y verify \
  -f "$FW_RELEASE_DIR/allowed_signers.bootstrap" \
  -I familienwoelkchen-release \
  -n familienwoelkchen-bootstrap \
  -s "$FW_RELEASE_DIR/familienwoelkchen-install.sh.sig" \
  < "$FW_RELEASE_DIR/familienwoelkchen-install.sh"

tools/release verify \
  --allowed-signers "$FW_RELEASE_DIR/allowed_signers.release" \
  --bootstrap-allowed-signers "$FW_RELEASE_DIR/allowed_signers.bootstrap" \
  --artifact-dir "$FW_RELEASE_DIR"

git -c gpg.format=ssh -c user.signingkey="$FW_SIGNING_KEY" \
  tag -s "$FW_VERSION" "$FW_SOURCE_COMMIT" \
  -m "FamilienWölkchen ${FW_VERSION}"

git -c gpg.format=ssh \
  -c gpg.ssh.allowedSignersFile="$FW_RELEASE_DIR/allowed_signers.git" \
  tag -v "$FW_VERSION"

git push origin "$FW_SOURCE_COMMIT:refs/heads/main"
git push origin "refs/tags/$FW_VERSION"

gh release create "$FW_VERSION" \
  --repo diplomendstadium/FamilienWoelkchen \
  --verify-tag \
  --draft \
  --title "FamilienWölkchen ${FW_VERSION}" \
  --notes-file "$FW_RELEASE_DIR/RELEASE_NOTES.md" \
  "$FW_RELEASE_DIR/release.json" \
  "$FW_RELEASE_DIR/release.json.sig" \
  "$FW_RELEASE_DIR/release-arm64.json" \
  "$FW_RELEASE_DIR/release-arm64.json.sig" \
  "$FW_RELEASE_DIR/familienwoelkchen-install.sh" \
  "$FW_RELEASE_DIR/familienwoelkchen-install.sh.sig" \
  "$FW_RELEASE_DIR/familienwoelkchen-${FW_VERSION}-linux-amd64.tar.gz" \
  "$FW_RELEASE_DIR/familienwoelkchen-${FW_VERSION}-etherpad-linux-amd64.tar.gz" \
  "$FW_RELEASE_DIR/familienwoelkchen-${FW_VERSION}-linux-arm64.tar.gz" \
  "$FW_RELEASE_DIR/familienwoelkchen-${FW_VERSION}-etherpad-linux-arm64.tar.gz" \
  "$FW_RELEASE_DIR/familienwoelkchen-${FW_VERSION}-source.tar.gz" \
  "$FW_RELEASE_DIR/sbom.json" \
  "$FW_RELEASE_DIR/sbom-arm64.json" \
  "$FW_RELEASE_DIR/DEPENDENCIES.md" \
  "$FW_RELEASE_DIR/LICENSE" \
  "$FW_RELEASE_DIR/README.md" \
  "$FW_RELEASE_DIR/PROMPT.md" \
  "$FW_RELEASE_DIR/SPEC.md" \
  "$FW_RELEASE_DIR/RELEASE_NOTES.md"

tools/release verify-published \
  --repo diplomendstadium/FamilienWoelkchen \
  --version "$FW_VERSION" \
  --manifest "$FW_RELEASE_DIR/release.json" \
  --allowed-signers "$FW_RELEASE_DIR/allowed_signers.release" \
  --include-draft

gh release edit "$FW_VERSION" \
  --repo diplomendstadium/FamilienWoelkchen \
  --draft=false \
  --latest

# Abnahme unmittelbar danach: frische lokale VM, Startskript von GitHub nach README
# prüfen und bis zur Vorprüfung ausführen (Abschnitt 26.3).
```

Aufgabenteilung: Alles ohne privaten Schlüssel führt der Agent aus – Build, Tests,
Etherpad-Bündel, `prepare`, nach dem Signieren `verify`, Draft und Upload,
`verify-published`, Veröffentlichung und Abnahme. Dafür nutzt er den auf dem
Signierrechner angemeldeten GitHub-Zugang des Herausgebers (`gh auth login`). Der
Herausgeber führt nur die drei `ssh-keygen -Y sign` (zwei Manifeste, Startskript), den signierten Tag mit
`git tag -v` und den Push des Tags aus; der Agent legt ihm diese Befehle mit
konkreten Pfaden und Commit-ID kopierfertig vor, wenn alles andere erledigt ist.

Die Karte von GPS (`karte-deutschland.pmtiles`, SPEC.md 10.8) gehört nur zu der
Freigabe, die `internal/gps/karte.json` nennt; nur dort kommen `--karte
"$HOME/.cache/fw-karte/karte-deutschland.pmtiles"` bei `prepare` und die Datei im Upload
hinzu, bei jeder anderen (wie in der Vorlage oben) entfallen beide. `prepare` und `verify` vergleichen sie mit Größe und SHA-256
aus dieser Datei; im Manifest steht sie nicht, damit nur Server mit GPS sie laden. Eine
neue Karte entsteht mit `tools/karte/karte-bauen.sh JJJJMMTT vX.Y VERZEICHNIS` vor dem
Freigabecommit. Die Freigabe mit der aktuellen Karte darf nie gelöscht werden: Auch
spätere Versionen laden sie von dort.

Alter der Karte: Zu Beginn jeder Version vergleicht der Agent `stand` in
`internal/gps/karte.json` mit dem geplanten Freigabetag. Liegt der Stand mehr als vier
Monate zurück, gehört eine neue Karte zu dieser Version; sonst bleibt die vorhandene.
Eine eigene Version nur für die Karte entsteht dadurch nicht. Die Release-Notes nennen
den neuen Stand und dass jeder Server mit GPS einmal rund 1,4 GB lädt. Die neue Karte
durchläuft vor dem Signieren die Prüfungen von `internal/gps` und im Labor einen
Updatelauf mit Kartenwechsel.

Ein neuer Etherpad-Stand wird vorab mit `tools/release etherpad --output DATEI
--pin-aktualisieren`, für ARM zusätzlich mit `--arch arm64`, gebaut; der geänderte
Pin `release/etherpad.json` (je Architektur eine Prüfsumme) wird
committet, sodass jeder das Bündel nachbauen und die Prüfsumme vergleichen kann.
`prepare` lehnt ein Bündel ab, dessen Prüfsumme oder Pluginstand vom Pin im Commit
abweicht.

Der SHA in der tatsächlich vorbereiteten Befehlsfolge muss der zuvor geprüfte
Commit sein; kein unbemerkter Wechsel durch neue Arbeitsbaumänderungen.
`--verify-tag` im GitHub-Aufruf prüft das Vorhandensein des Tags. Die kryptografische
Tagprüfung erfolgt separat mit `git tag -v`; die für Instanzen maßgebliche
Artefaktauthentifizierung bleibt die lokale SSHSIG-Prüfung des Manifests.

Die vorbereitete Assetliste besteht aus den Manifesten beider Architekturen
(`release.json` für amd64, `release-arm64.json` für arm64), deren Signaturen, der
Signatur des Startskripts und genau den in den Manifesten gehashten
Nutzlastdateien. Das
Archivformat `.tar.gz` ist auf frischem Debian 13 ohne Zusatzpakete entpackbar;
S0 darf ein anderes Format nur vorschlagen, wenn das ebenso gilt. Zusätzliche
Architekturen oder notwendige Migrationsartefakte benötigen ihre konkreten
verifizierten Dateinamen. Keine Wildcards, die Private-Keys, Hilfsdateien oder
ungebundene Dateien hochladen. Der Public-Key wird nicht als austauschbarer
Update-Vertrauensanker aus den Release-Assets übernommen.

### 26.3 Abschlussprüfung und Wiederholung

Die Abnahme hat zwei Teile, beide lokal (Abschnitt 22.3); stellt der Herausgeber
echte Server bereit, kommt die Abnahme auf echten Servern nach Abschnitt 22.3 hinzu:

1. **Funktion, vor dem Signieren:** Ein Testbuild des freizugebenden Programmstands
   (spätere Commits bis zur Freigabe ändern nur Dokumente) besteht die Laborabnahme
   der Version (etwa für v2.0
   `docs/v2.0/labor/abnahme.sh`): frische Installation in einer KVM-VM mit
   Labor-CA, alle Prüfungen der Version, Update von der vorigen Version und die
   Integritätsprüfung nach Installation und Update ohne Befund. Die frische Installation
   wählt **alle** Komponenten samt Nextcloud, und der Jobausführer wird dabei alle zwei
   Sekunden gestartet (`docs/v2.7/labor/abnahme.sh`, Teil i): Der Abbruch aus der Prüfung
   von v2.6 (H01) blieb unentdeckt, weil Nextcloud im Labor nur über Updates kam. Das Update
   läuft auch mit 7 GiB freiem Platz, dazu eine Ablehnung und eine Rücknahme mit knapper Platte
   (`docs/v2.8/labor/abnahme.sh`): Bis v2.7 hatten die Labor-VMs dabei immer rund 20 GiB frei. Dazu kommt der Weg aus dem
   zentralen Prinzip (SPEC.md Abschnitte 0 und 17): Umzugsbackup, neue VM, ein Restore-Befehl,
   danach dieselben Clients ohne Änderung (`docs/v2.9/labor/abnahme.sh`, Teile m, n und k).
   Kommt eine Funktion mit Nutzerdaten oder Zugängen dazu, bekommt sie dort eine Prüfung aus
   Sicht ihres Geräts. Ändert sich ein Verfahren aus dem Register `internal/krypto` (SPEC.md
   6.3) oder der VPN-Ausgangs-Mixer (12.5), gehören `docs/v2.10/labor/abnahme.sh`, Teile q
   und a mit x, dazu. Für ein reines
   Werkzeug-Update gilt stattdessen die verkürzte Abnahme nach Abschnitt 22.5.
2. **Veröffentlichte Dateien, unmittelbar nach der Veröffentlichung:** In einer
   frischen lokalen Debian-13-VM werden Startskript und Signatur genau nach README von
   GitHub geladen und mit Fingerprint und `ssh-keygen -Y verify` geprüft; das
   Startskript lädt die übrigen Dateien, prüft sie gegen die eingebetteten
   Prüfsummen, der Installer prüft das signierte Manifest und führt die Vorprüfung
   aus. Das geschieht für beide Architekturen: in einer amd64-VM und in einer
   emulierten arm64-VM (`FW_LABOR_ARCH=arm64 docs/s1/labor/vm.sh start …`). Weil die VM keine öffentliche Domain hat, endet die Vorprüfung erwartungsgemäß
   bei den Domain- und Zertifikatsprüfungen; bestanden ist dieser Teil, wenn alle
   Signatur- und Prüfsummenschritte gelingen und die Vorprüfung nur an diesen Stellen
   abbricht. Eine echte Freigabe lädt kein Laborprofil (Abschnitt 5.7); eine
   vollständige Installation der echt signierten Freigabe braucht deshalb einen
   Server mit öffentlicher Domain und bleibt dem Herausgeber überlassen.

Vor der Veröffentlichung sind alle Dateien lokal (`verify`) und auf GitHub
(`verify-published`) gegen die signierten Bytes geprüft. Scheitert die Abnahme nach
der Veröffentlichung, bleibt die veröffentlichte Freigabe unverändert
(Unveränderlichkeit aus Abschnitt 5.5); der Fehler wird gemeldet und mit der nächsten
Version behoben. Scheitert ein Schritt vor der Veröffentlichung, darf dieselbe
Version mit korrigiertem Stand neu vorbereitet und signiert werden, solange sie nie
veröffentlicht wurde.

Vor Veröffentlichung lädt `verify-published` die Draft-Dateien über den
berechtigten GitHub-Zugang als Daten zurück, prüft Identität/Version/Commit,
Signatur und sämtliche Hashes/Größen gegen die lokal bereits geprüften Bytes.
Erst danach darf der vorbereitete Veröffentlichungsschritt ausgeführt werden.
Ein GitHub-Draft ist für normale Updateinstanzen keine verfügbare Freigabe.

Bei einem abgebrochenen Upload den vorhandenen Draft und seine Dateien prüfen.
Nur nachweislich fehlende Assets mit vorbereiteten konkreten
`gh release upload`-Befehlen ergänzen. Keine veröffentlichten Tags oder Assets
überschreiben und kein `--clobber` verwenden. Ohne lokale
Signierung bleiben Artefakte unfreigegeben; der Agent benennt diesen Status genau.
