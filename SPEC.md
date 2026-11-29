# FamilienWölkchen – Produktspezifikation

Geplante erste Softwareversion: **v0.1**. Stand: 29. November 2026.
Repository: <https://github.com/diplomendstadium/FamilienWoelkchen>.
Arbeitsauftrag: [PROMPT.md](PROMPT.md).
Implementierungsstatus: Noch keine Software implementiert oder auf einem vServer geprüft.

## 1. Zweck, Geltung und Begriffe

FamilienWölkchen verwandelt einen frisch installierten, ausschließlich dafür
verwendeten Debian-13-vServer in eine kleine private Familiencloud. Eine Person
verwaltet die Installation. Familienmitglieder erhalten bei Bedarf eigene
Nextcloud-Konten und WireGuard-Gerätezugänge. Nur Etherpad ist als Nutzdienst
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
Die Speicherschutzschwellen liegen zwischen 4 und 2 GiB. Tatsächliche
Dateisystemgröße und MemTotal müssen gemessen werden.
Interne Zeitstempel sind UTC. Oberflächen, Berichte, Kalendergrenzen und
Wartungszeitpunkte verwenden Europe/Berlin einschließlich Sommerzeit.

## 2. Verbindliche Produktvorgaben und Einrichtungseingaben

### 2.1 Produktvorgaben

| ID | Vorgabe |
|---|---|
| E01 | Debian 13 amd64 auf einer vollwertigen VM bei einem beliebigen Anbieter, ungefähr eine vCPU, 2 GB RAM und 40 GB Festplatte; öffentliche IPv4 Pflicht, IPv6 optional; Referenz- und Testplattform ist Hetzner, Standort Deutschland |
| E02 | Ungefähr drei Nextcloud-Nutzer und 20 GB Dateien; eine verwaltende Person |
| E03 | admin., mail. und vpn. sind öffentlich per HTTPS erreichbar |
| E04 | Für diese drei Verwaltungsoberflächen sind getrennte Passwörter und verpflichtendes TOTP vorgeschrieben |
| E05 | Ungefähr drei Maildomains einschließlich der Hauptdomain und fünf Mails täglich; je Maildomain ein Zielpostfach; Referenz-Zielanbieter ist Posteo |
| E06 | Antwortzuordnungen im Relay sind verschlüsselt für 90 Tage gespeichert |
| E07 | Mailinhalte nur mit TLS; SMTP-Aushandlung bis STARTTLS darf unverschlüsselt erfolgen; Zustellprobleme ohne TLS werden akzeptiert |
| E08 | Torrent-Verkehr wird bestmöglich gesperrt; keine Zusage lückenloser Erkennung |
| E09 | Vollbackups verschlüsselt direkt herunterladen; kleine ausgewählte Backups maximal 48 Stunden lokal abrufbar |
| E10 | Tägliche automatische Wartung ab 04:00 Uhr Europe/Berlin; kurze Dienstunterbrechungen sind zulässig |
| E11 | Etherpad öffentlich ohne Login; Zugriff über erratbare Padnamen ist zulässig |
| E12 | Neue Pads erhalten den einfachen Erklärungstext aus Abschnitt 11 |
| E13 | Installation und Updates von FamilienWölkchen selbst benötigen eine gültige OpenSSH-Signatur des fest hinterlegten Herausgeberschlüssels und vollständige Artefaktprüfung; Debian-Pakete und externe Komponenten werden ohne Herausgebersignatur über ihre eigenen authentischen Bezugswege schnellstmöglich aktualisiert (Abschnitt 18) |
| E14 | Erste Softwarefreigabe v0.1; Versionsschema ausschließlich vX.Y mit zwei beliebig großen Ganzzahlen; Freigaben haben keine Gültigkeitsfrist für Updates oder Neuinstallationen |
| E15 | Jede fehlende zwingende Installationsvoraussetzung führt sofort zum Abbruch mit konkreter Hilfe; korrektes Domain-DNS und Port 25 sind obligatorisch |
| E16 | Einziger akzeptierter Release-Schlüssel ist `ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMb7+L4wy/SIivE/Xe8/YkKE6HBsi6XeRP2xCWZ1Eiap` mit Fingerprint `SHA256:mzHq6epzcWtE9VQ/PkTDnvyLFMMGCJrnWschteKKcRk` (Abschnitt 5.6) |
| E17 | Die Hauptdomain der Instanz erscheint automatisch als Maildomain im Relay; ihr Zielpostfach und ihre Aliase sind wie bei jeder anderen Maildomain steuerbar (Abschnitt 15.1) |
| E18 | Etherpad, DNS-Filterlisten und Tor-Modus sind bewusst abwählbar; Zielplattform bleibt 2 GB RAM für das vollständige Profil (Abschnitte 3.1, 3.3.1) |
| E19 | Nextcloud wird durch Härtung statt zusätzlicher ruhender Verschlüsselung geschützt: verpflichtendes TOTP für alle Konten, öffentliche Linkfreigaben nur mit Passwort und Ablaufdatum von höchstens 14 Tagen, Föderation abgeschaltet (Abschnitt 10.4) |

### 2.2 Einrichtungseingaben

Die Vorprüfung ermittelt oder erfragt Hauptdomain, benötigte A-/AAAA-Einträge,
vorhandenen administrativen SSH-Public-Key und gegebenenfalls Zertifikatskontakt.
Der Release-Schlüssel des Herausgebers ist keine Einrichtungseingabe: Er ist nach
Abschnitt 5.6 fest im Produkt enthalten. Der Installer zeigt dessen SHA256-
Fingerprint zum Abgleich an und bietet keine Eingabe eines anderen Schlüssels.
Sie prüft das unterstützte Systemprofil und die Netzwerkvoraussetzungen aus
Abschnitt 9, bevor die Installation dauerhafte Änderungen vornimmt.

FamilienWölkchen ist anbieterunabhängig. Die Vorprüfung testet Eigenschaften,
nicht Anbieternamen: vollwertige VM mit eigenem Kernel (kein Container-vServer
wie OpenVZ oder LXC), Debian 13 amd64, feste öffentliche IPv4, Port 25 ein- und
ausgehend sowie die übrigen Voraussetzungen aus Abschnitt 9.2. Anbieterspezifisches
Wissen, etwa zur Port-25-Freigabe oder zum Setzen von Reverse-DNS, erscheint nur
als Hinweis in der Fehlerhilfe; Hetzner ist dafür der erste dokumentierte Anbieter.

Der Referenzserver des Herausgebers verfügt über eine Freigabe des ausgehenden
Ports 25; bei anderen Anbietern oder neuen Konten kann eine Freigabe nötig sein.
Der Installer prüft die tatsächliche Funktion in jedem Fall; eine Anbieterangabe
ersetzt keinen Verbindungstest. Eingehendes SMTP muss ebenfalls erreichbar sein.
Fehlende DNS- oder Portvoraussetzungen gewählter Komponenten dürfen nicht durch
Weglassen umgangen werden; Mail-Relay und Port 25 sind nicht abwählbar (Abschnitt 3.3).

Maildomains, Zielpostfächer, deren Anbieter und Backup-Empfänger werden im
Installer oder im geschützten grafischen Einrichtungsablauf konfiguriert.
Ein Aliasrouting wird erst nach Domain- und Zielbestätigung aktiviert.
Diese fachliche Einrichtung setzt erfolgreich geprüfte System- und
Netzwerkvoraussetzungen voraus. Konkrete Korrekturen im DNS-/Hostingkonto werden
dem Betreiber erklärt; die Installation setzt keine ungefragte Anbieterberechtigung voraus.

### 2.3 Zeit- und Löschregeln

Pads: drei Kalendermonate nach letzter Bearbeitung. Mailkontakte: gleitende 90 Tage
nach letzter erfolgreicher Aktivität. VPN-Verkehr: gleitend 14 mal 24 Stunden.
Keine automatische Löschung von Nutzdaten zur Platzgewinnung und kein E-Mail-
Recovery der selbst gebauten Verwaltungskonten. Fristen und Sicherungsausnahmen
werden nach den jeweiligen Fachabschnitten umgesetzt und getestet.

## 3. Prioritäten, Grenzen und ausgeschlossene Zusagen

### 3.1 Konfliktregeln

Reihenfolge: Sicherheit > Datenschutz > Verfügbarkeit > einfache Bedienung >
Ressourcenverbrauch. Keine Sicherheitseigenschaft wegen des kleinen Servers
abschalten. Ziel ist, dass das vollständige Profil auf 2 GB RAM läuft. 4 GB RAM
werden nur empfohlen, wenn Messungen zeigen, dass es nach allen Sparmaßnahmen aus
Abschnitt 20.1 nicht anders geht; dann nennt die Dokumentation, mit welcher
Komponentenauswahl (Abschnitt 3.3) 2 GB weiterhin unterstützt sind.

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
vollständig gefährden. Ein einzelner vServer bietet keine Hochverfügbarkeit bei
Host-, Kernel-, Netzwerk- oder gemeinsamem TLS-Frontend-Ausfall. Gefordert ist die
Isolation von Anwendungsfehlern und eine geordnete Wiederherstellung, keine
physikalisch unabhängige Verfügbarkeit aller Funktionen.

Kein allgemeines UDP über Tor, keine garantierte Torrent-Erkennung, kein vollständiger
Schutz vor einer gesättigten Internetanbindung und keine Garantie physischer
Löschung aus SSDs, Anbieter-Snapshots oder fremden Kopien. Ein VPN-Tor-Modus ersetzt
keinen speziell für Anonymität konfigurierten Browser.

### 3.3 Umfang des ersten Gesamtprofils

Enthalten sind Startseite, Nextcloud mit Notizen, Etherpad, Alias-Mail-Relay,
WireGuard mit DNS-Filter und Tor-Modus, Verwaltung, Statistiken, Selbsttests,
Updates, Sicherung und Wiederherstellung. Keine zusätzliche Office-Suite,
Videokonferenzplattform, Groupware, öffentliche Registrierung, Mailboxhosting,
IMAP-/POP3-Server, Tor-Exit-Relay oder automatische Anbieter-Kontoverwaltung.
Das System verwendet Tor als Client; es betreibt keinen öffentlichen Tor-Exit.

#### 3.3.1 Wählbare Komponenten

Der Betreiber kann bei der Installation und später im Adminpanel einzelne
Komponenten bewusst abwählen, etwa um Arbeitsspeicher zu sparen:

| Komponente | Pflicht oder wählbar | Wirkung beim Abwählen |
|---|---|---|
| Startseite, Adminpanel, Selbsttests, Updates, Sicherung, Speicherschutz, Firewall | Pflicht | – |
| Nextcloud mit Notizen | Pflicht | – |
| Mail-Relay | Pflicht (Port 25 bleibt zwingend) | – |
| WireGuard-VPN | Pflicht | – |
| Etherpad | Wählbar, Standard an | Dienst gestoppt und deaktiviert; pad. muss nicht im DNS stehen und wird nicht ausgeliefert |
| DNS-Filterlisten | Wählbar, Standard an | Keine Sperrlisten geladen; der verschlüsselte DNS-Weiterleiter für VPN-Peers bleibt aktiv, ohne unverschlüsselten Fallback |
| Tor-Modus | Wählbar, Standard an | Tor-Dienst gestoppt; Peers im Tor-Modus bleiben gesperrt, bis sie auf normal umgestellt werden oder Tor wieder aktiv ist; nie stilles Umschalten auf direkten Verkehr |

Regeln: Abwählen ist immer eine bewusste, angezeigte Entscheidung des Betreibers,
nie eine automatische Einsparung. Adminpanel und Startseite zeigen nur gewählte
Komponenten als aktiv. Abwählen löscht keine Daten unbemerkt: Bestehende Pads
bleiben bis zu ihrer regulären Frist erhalten, der Löschjob läuft weiter; beim
erneuten Aktivieren wird zuerst bereinigt. Vorprüfung, Selbsttest, Backup und
Updates berücksichtigen nur gewählte Komponenten. Reaktivieren startet die
betroffenen Vorprüfungen (etwa DNS für pad.) erneut. Sicherheitsregeln einer
Komponente gelten unverändert, solange sie gewählt ist.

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
6. Flüchtige begrenzte Ratenbegrenzer vor teuren Prüfungen. Keinen nativen
   persistenten IP-Versuchsschutz ungeprüft übernehmen.
7. Alle Browserressourcen selbst hosten; keine Telemetrie und keine fremden Captchas.
8. Tor-Peers haben einschließlich DNS und IPv6 keinen direkten Ausweichweg.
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
| A05 | Getrennte Verwaltungszugänge, mindestens 20 Zeichen, einmalige Initialpasswörter, erzwungener Erstwechsel | S2, S4, T04 |
| A06 | Verpflichtendes TOTP für admin/mail/vpn; genau zehn einmalige Wiederherstellungscodes je Zugang | S2, T05 |
| A07 | Keine dauerhaften öffentlichen Client-IP-, User-Agent-, Fingerprint- oder Querylogs | S1–S9, T06 |
| A08 | Nur erforderliche Nutz-, Betriebs- und ausdrücklich erlaubte Statistikdaten mit Aufbewahrungsregeln | S0, T06 |
| A09 | Getrennte Rechte, restriktive lokale Broker, strenge Eingabeprüfung und keine Shellsteuerung durch Webeingaben | S1–S9, T07 |
| A10 | Tägliche automatische Wartung ab 04:00 Uhr: FamilienWölkchen-Updates nur mit Herausgebersignatur, Debian- und externe Komponentenupdates über ihre authentischen Quellen innerhalb des signierten Komponentenrahmens; kontrollierter Neustart | S3, T08, T27 |
| A11 | Stufenweise Speicherschutzmaßnahmen zwischen 4 und 2 GiB einschließlich sicherem Wiederanlauf | S3, T09 |
| A12 | Nextcloud-Admin hausmeister, Notes-App, deaktivierter Papierkorb und begrenztes Speicherwachstum | S4, T10 |
| A13 | Öffentliche Pads unter /p/padname, automatische Neuanlage, einfacher Starttext und feste Löschfrist | S5, T11 |
| A14 | Padanzahl und Top fünf existierende Pads nach Aufrufen im letzten Kalendermonat | S5, T12 |
| A15 | Nur WireGuard; benannte, widerrufbare und befristete Geräte mit 14-Tage-Traffic und letzter Verbindung | S6, T13 |
| A16 | DNS-Filter für alle VPN-Geräte mit konfigurierbaren Listen/DoH-Servern und Summenstatistik | S6, T14 |
| A17 | Tor-Ausleitung pro Gerät, strikte Sperre direkter Ausweichwege inklusive DNS und IPv6 | S7, T15 |
| A18 | Bestmögliche Torrent-Sperre ohne irreführende Vollständigkeitsbehauptung | S6/S7, T16 |
| A19 | Kontrollierte Maildomains einschließlich automatisch angelegter Hauptdomain, Catchall, Zuordnung zu Zielpostfach und Aliasübersicht mit Sperren/Zählern | S8, T17 |
| A20 | Antworten als ursprünglicher Alias, geschützte Antwortzuordnung und keine offene Weiterleitung | S8, T18 |
| A21 | TLS für Mailinhalte und begrenzte temporäre Warteschlange | S8, T19 |
| A22 | Verschlüsselter Vollbackup-Stream und ausgewählte kleine Backups mit 48-Stunden-Löschung | S3/S9, T20 |
| A23 | Geprüfte Wiederherstellung auf frischem Server, abgelaufene Pads/Kontakte/Geräte bleiben gesperrt | S9, T21 |
| A24 | Deutsch, Europe/Berlin, schlichter Dark Mode und keine externen Browserressourcen | S2–S9, T22 |
| A25 | CPU-/RAM-Mittelwerte über sieben Tage, aktueller Plattenfüllstand, Statusblöcke und 90-Tage-Fehlerübersicht | S2/S3, T23 |
| A26 | Täglicher konfigurierter Reputationscheck mit ehrlichen Ergebnissen einschließlich unbekannt/Fehler | S3/S8, T24 |
| A27 | Zweiteiliges deutsches README (einfache Projektbeschreibung, ausführliche Betreiberanleitung), vollständige Optionen, Versionen/Lizenzen; SPEC.md, PROMPT.md und README.md nach jeder Änderung ausschließlich in aktueller Fassung ohne nachgezeichneten Verlauf | Alle Stufen, T25 |
| A28 | Gemessene Eignung des Gesamtprofils auf der kleinen Referenzhardware; keine stillen Funktionseinsparungen | S0/S9, T26 |
| A29 | Lokal verankerte Herausgeber-SSHSIG-Prüfung mit vollständiger Bindung aller FamilienWölkchen-Artefakte und des Komponentenrahmens; kein Signatur-Bypass; Fremdupdates nur aus im Rahmen erlaubten Quellen mit deren eigener Signaturprüfung | S0/S3/S9, T27 |
| A30 | Erste Softwarefreigabe v0.1; vX.Y numerisch ohne feste Ganzzahlobergrenze, unveränderliche Releases | S0/S9, T28 |
| A31 | Hauptdomain und sämtliche benötigten Subdomains sowie Port 25 vor Installation zwingend prüfen; bei Fehler abbrechen und konkrete Hilfe geben | S1/S9, T29 |
| A32 | KI-Agent bereitet für jede freigabefähige Version passende Build-, SSH-Signier-, Prüf- und GitHub-Veröffentlichungsbefehle vor | S0/S9, T30 |
| A33 | Installation, Wiederherstellung und Updates zeigen im Terminal Animation, Fortschrittsbalken, verstrichene Zeit und gekennzeichnete ungefähre oder als unbekannt ausgewiesene Restzeit; ein Hängen ist erkennbar | S1/S3/S9, T31 |
| A34 | Nextcloud mit verpflichtendem TOTP für alle Konten, öffentlichen Linkfreigaben nur mit Passwort und höchstens 14 Tagen Ablauf, abgeschalteter Föderation und ohne zusätzliche ruhende Verschlüsselung | S4, T32 |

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
| Nextcloud | Nextcloud, PHP-FPM, lokaler Webserver, eigene MariaDB, nötiger lokaler Cache | Konfiguration und kleine Integrationserweiterung nur bei belegtem Bedarf |
| Etherpad | Etherpad mit persistentem unterstütztem Datenbanktreiber | Eng begrenztes Plugin für Fristen, Aufrufzähler und Integration |
| Mail | Postfix als MTA; gepflegte MIME-, Authentifizierungs- und DKIM-Bibliotheken | Alias-/Kontaktpolitik, Headerintegration, Statistik und Bedienung; kein eigener SMTP-Server |
| VPN | Linux-WireGuard, wireguard-tools/wgctrl, nftables | Geräteverwaltung, abgeleitete Konfiguration und Statistik; kein eigenes VPN-Protokoll |
| DNS | Etablierte DNS-Proxy-, Cache- und Filterbibliotheken, bevorzugt AdGuard dnsproxy/urlfilter | Ereigniszähler und routingabhängige Konfiguration; kein selbst geschriebener DNS-Parser/Cache |
| Tor | Gepflegtes Tor-Paket, isolierter TransPort-/SOCKS-Pfad | Firewall und Einbindung; keine Änderung des Tor-Protokolls |
| Sicherung | age und Standardarchivformat, etablierte Bibliotheken | Auswahl, konsistente Erzeugung und Wiederherstellung |
| Persistenz eigener Dienste | Separate SQLite-Datenbanken mit geeignetem gepflegtem Treiber | Versionierte Schemata und Transaktionen; keine gemeinsame Alles-Datenbank |
| Privilegierte Aktionen | Kleiner lokaler Systembroker plus eingeschränkte Fachadapter | Feste Operationsliste; keine allgemeine Kommandoausführung |

Die Auswahl von dnsproxy/urlfilter ist eine zu validierende Integrationsentscheidung
(Lizenzpflichten für urlfilter, GPL-3.0, nach Abschnitt 5.4),
keine Behauptung, dass unveränderte Standardprogramme bereits alle Datenschutz-
und Statistikvorgaben erfüllen. Vollständiges AdGuard Home ist eine mögliche
Alternative, wenn dieselben Datenhaltungs- und Ressourcenprüfungen bestanden werden.
Seine nativen Top-Domain-Statistiken dürfen nicht unbemerkt aktiviert bleiben.

Ein kompletter Alias-Stack wie SimpleLogin oder Addy ist vor Mail-Eigenintegration
auf Eignung zu prüfen. Ein Stack, der bereits allein ungefähr das gesamte
RAM-Budget beansprucht oder unbefristete Kontakte/Einzelmailprotokolle voraussetzt,
ist kein ungeprüfter Standard. Wenn Postfix plus Bibliotheken gewählt wird, ist
genau die fehlende Integrationsfunktion zu bauen; existierende MTA-, MIME-,
DKIM- und TLS-Funktionen werden nicht nachgebaut.

### 5.2 Dienst- und Rechteaufteilung

Mindestens getrennte Sicherheitsdomänen: TLS-Frontend, Adminoberfläche,
Mailoberfläche, Mailverarbeitung/MTA, VPN-Oberfläche, VPN-Konfigurationsadapter,
DNS, Tor, Nextcloud/PHP, Nextcloud-Datenbank, Etherpad, Überwachung und Systembroker.
Eigene Accounts können als konkrete Implementation anders benannt werden;
Identität, Dateirechte und tatsächliche Berechtigungen müssen dokumentiert sein.

Die Mailoberfläche darf Aliasregeln ändern, aber keine VPN-Regeln. Die VPN-Oberfläche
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
separate feste Abläufe und kein allgemeines Root-API.

Unprivilegierte Dienste verwenden soweit kompatibel NoNewPrivileges,
ProtectSystem=strict, ProtectHome, PrivateTmp, restriktive ReadWritePaths,
CapabilityBoundingSet, AddressFamilies, SystemCallFilter und Prozessgrenzen.
Die tatsächlich nutzbaren Sandboxoptionen sind je Dienst zu testen. Insbesondere
Node, PHP, Datenbank und Tor dürfen nicht blind mit identischen Filtern versehen werden.
AppArmor oder eine vergleichbare vorhandene MAC-Lösung ist zu prüfen und bei
nachgewiesener Kompatibilität im erzwungenen Modus einzusetzen.

### 5.3 Keine unnötigen gemeinsamen Ausfallketten

Ein Ausfall von Etherpad darf Nextcloud, Mailtransport und VPN nicht stoppen.
Ein Ausfall der Mailoberfläche darf bereits konfigurierte Weiterleitung nicht stoppen.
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
das jeweilige kombinierte Programm deren Lizenz. Die Pflichten werden erfüllt durch
vollständigen Quellcode der exakt freigegebenen Revision im öffentlichen Repository
und als Releaseartefakt, mitgelieferte Lizenztexte sowie Kennzeichnung in
DEPENDENCIES.md, welche Programme unter welcher Gesamtlizenz stehen. Für vom
Herausgeber gebündelte Fremdkomponenten gelten dieselben Pflichten. Nicht zulässig
sind proprietäre oder nicht-freie Abhängigkeiten sowie Lizenzen, die mit den
übrigen Bestandteilen eines kombinierten Programms unverträglich sind (etwa
GPL-2.0-only zusammen mit Apache-2.0 im selben Binärprogramm); S0 prüft das je Programm.

Debian-Quellen sind auf trixie, trixie-updates und trixie-security begrenzt.
Deren Updates werden nach Abschnitt 18.3 ohne Herausgebersignatur eingespielt.
Keine unversionierten Installationen eigener Artefakte, mutable latest-Tags für
gebündelte Komponenten oder Builds auf dem Produktivserver.
CI bereitet überprüfbare Artefakte vor; der Herausgeber signiert lokal.

### 5.5 Softwareversionen

Die erste veröffentlichte FamilienWölkchen-Version heißt **v0.1**. Alle öffentlichen
Produktversionen haben ausschließlich das Format **vX.Y**. X ist die Hauptversion,
Y die Aktualisierungsnummer. v2.0 bezeichnet die Grundfreigabe der Hauptversion 2,
v2.39 deren 39. Aktualisierung. Aktualisierungen innerhalb derselben Hauptversion
zählen Y hoch; eine neue Hauptversion wird bewusst gewählt und beginnt regulär
mit Y=0. Die erste Freigabe bleibt ausdrücklich v0.1.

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
| Public-Key | `ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMb7+L4wy/SIivE/Xe8/YkKE6HBsi6XeRP2xCWZ1Eiap diplomendstadium` |
| SHA256-Fingerprint | `SHA256:mzHq6epzcWtE9VQ/PkTDnvyLFMMGCJrnWschteKKcRk` |
| Signierprinzipal | `familienwoelkchen-release` |
| Namespace | `familienwoelkchen-release` |

Verbindliche lokale allowed_signers-Zeile jeder Instanz (eine Zeile, ohne weitere Einträge):

```text
familienwoelkchen-release namespaces="familienwoelkchen-release" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMb7+L4wy/SIivE/Xe8/YkKE6HBsi6XeRP2xCWZ1Eiap
```

Maßgeblich sind ausschließlich Schlüsseltyp und Schlüsselbytes. Der Kommentar
`diplomendstadium` ist keine Identität und wird nicht geprüft; ein anderer Schlüssel
mit gleichem Kommentar ist ein fremder Schlüssel. Der Schlüssel ist im Quellcode,
im Installer und in der Testsuite als Konstante enthalten. Build und Tests schlagen
fehl, wenn Konstante, allowed_signers-Zeile und dokumentierter Fingerprint nicht
übereinstimmen. Beispielkeys, Testschlüssel und aus GitHub, Releaseassets, API-Feldern
oder Backups geladene Schlüssel sind niemals eine Freigabe. Testschlüssel existieren
nur in der isolierten Testsuite und gelangen nicht in Releaseartefakte.

Bei der Erstinstallation zeigt der Installer den Fingerprint an, damit der Betreiber
ihn mit einer unabhängigen vertrauenswürdigen Quelle abgleichen kann, etwa dieser
Spezifikation in einem geprüften Repositorystand oder einer direkten Mitteilung des
Herausgebers. Anschließend wird der Public-Key rootgeschützt lokal hinterlegt.
Der Installer selbst muss mit diesem Schlüssel signiert sein; vor Ausführung ist
diese Signatur lokal zu prüfen (Bootstrap-Prüfung in README und Abschnitt 24).

Das Signierverfahren ist OpenSSH **SSHSIG** mit `ssh-keygen -Y sign` und
`ssh-keygen -Y verify`. Festes Signierprinzipal: `familienwoelkchen-release`.
Fester Namespace: `familienwoelkchen-release`. Die lokale allowed_signers-Datei
beschränkt genau diese Identität, diesen Namespace und den oben festgelegten
Ed25519-Schlüssel. Andere Schlüsseltypen oder zusätzliche Schlüssel sind nicht zulässig.
Private-Key und Passphrase bleiben auf dem Signierrechner oder in dessen SSH-Agent.
Kein privater Release-Schlüssel auf Zielserver, Repository, CI oder Weboberfläche.

Jede Freigabe enthält die exakten UTF-8-Bytes von `release.json` und deren
abgetrennte SSHSIG-Datei `release.json.sig`. Das Manifest enthält mindestens:

- Schemaformat, genaues Repository `diplomendstadium/FamilienWoelkchen`,
  Produktversion vX.Y und vollständige Quellcommit-ID;
- Veröffentlichungszeit in UTC (nur zur Anzeige; es gibt keine Ablaufzeit);
- Zielbetriebssystem, Architektur, nötige Ausgangsversionen und unterstützte
  Installations-/Update-/Restorepfade;
- für jede Nutzlastdatei relativen sicheren Namen, SHA256 und genaue Bytegröße;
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
Dieser Fall wird bewusst in Kauf genommen: Der Herausgeber erzeugt dann einen neuen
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
- die Neuinstallation wählt stets die numerisch höchste gültig signierte Freigabe,
  die sie finden kann, und zeigt deren Version und Veröffentlichungsdatum an;
- das Adminpanel zeigt Version und Veröffentlichungsdatum der installierten und
  der neuesten gefundenen Freigabe sowie den letzten erfolgreichen Prüfzeitpunkt.
  Ist die neueste gefundene Freigabe älter als 180 Tage oder schlägt die Prüfung
  wiederholt fehl, erscheint ein Hinweis, die Freigabelage beim Herausgeber zu
  prüfen. Dieser Hinweis blockiert nichts.

Grenze: Wer den Verteilweg kontrolliert, kann neue Freigaben zurückhalten. Das ist
ohne Ablauffrist nicht vollständig verhinderbar und wird im README erklärt.

## 6. Adressen, Netzwerk und Verschlüsselung

| Adresse | Zweck | Anmeldung |
|---|---|---|
| domain.tld und www.domain.tld | Schlichte Startseite | Keine |
| cloud.domain.tld | Nextcloud | Native Konten mit Passwort und verpflichtendem TOTP; hausmeister als initialer Administrator |
| pad.domain.tld | Etherpad-Startseite (nur bei gewähltem Etherpad) | Keine |
| pad.domain.tld/p/padname | Öffentliches Pad | Keine |
| mail.domain.tld | Relayverwaltung; SMTP-Hostname; Domain der internen Relay- und Antwortadressen (Abschnitt 15.2) | Eigenes Passwort und TOTP für das Web |
| vpn.domain.tld | Geräte, DNS und Anleitungen; WireGuard-Endpunkt | Eigenes Passwort und TOTP für das Web; Geräteschlüssel für den Tunnel |
| admin.domain.tld | Betrieb und Selbsttests | Eigenes Passwort und TOTP |

Öffentlich zulässig sind TCP 443, Schlüssel-SSH auf einem festgelegten Port
(Standard 22), UDP 51820 für WireGuard und TCP 25 für Mail bei aktiviertem Relay.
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
beide eine gültig verschlüsselte Antwort liefern.

Lokale Unix-Sockets sind keine unverschlüsselte Netzwerkverbindung. Lokale
Loopback-Verbindungen sind nur innerhalb derselben dokumentierten Sicherheitsdomäne
zulässig und vor fremden Dienst-UIDs zu schützen. Über Netzwerk-/Namespacegrenzen
hinweg ist eine authentisierte verschlüsselte Verbindung erforderlich oder ein
geschützter Unix-Socket zu verwenden. Keine pauschale Freigabe aller lokalen Ports.

Die ausdrücklichen Protokollausnahmen sind SMTP vor STARTTLS sowie normales DNS
innerhalb des bereits verschlüsselten WireGuard-Tunnels. Authentifizierungsdaten
und Mailinhalte werden erst nach TLS akzeptiert. Eine globale nftables-Regel, die
bereits etablierten Verkehr immer vor Peer-Sperren akzeptiert, ist unzulässig;
Widerruf und Moduswechsel müssen auch bestehende Verbindungen stoppen.

## 7. Anmeldung, Passwörter, TOTP und Sitzungen

### 7.1 Konten und Ersteinrichtung

Je eine verwaltende Identität für Admin, Mail und VPN; standardmäßig hausmeister,
aber unabhängig gespeicherte Authentifizierungsdaten und Sitzungen. Nextcloud hat
seine eigene Identität hausmeister und zusätzliche Familienkonten. Kein gemeinsam
nutzbares Masterpasswort oder stiller Single-Sign-On-Verbund.

Für alle anmeldepflichtigen menschlichen Zugänge erzeugt die Installation getrennte
zufällige Initialpasswörter mit mindestens 32 Zeichen aus einem kryptografisch
sicheren Zufallsgenerator. Sie werden einmalig in der verschlüsselten interaktiven
Installationssitzung angezeigt. Kein Speichern als lesbare Passwortliste, keine
Ausgabe in Protokolle, Prozessargumente oder Shell-History. Bei fehlendem TTY ist
ein sicherer expliziter Ausgabekanal erforderlich; nicht heimlich in eine Datei schreiben.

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

TLS-/ACME-Schlüssel, TOTP-Seeds, WireGuard-Serverkey, interne Dienstzugänge,
DKIM-Schlüssel und Schlüssel zum Schutz von Kontaktzuordnungen müssen funktional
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
Sicherheitsfrage oder eine andere Verwaltungsoberfläche. Ohne Passwort und
verfügbaren Faktor gibt es keinen Anwendungs-Recoverypfad. Root/Serverkonsole sind
außerhalb dieser Kontoschutzgrenze; sie lassen sich technisch nicht daran hindern,
Software oder Datenträger zu verändern. Das ist kein ausgeliefertes Reset-Feature.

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

Neuer Backup-Empfänger, Export, Restore, Faktoränderung, endgültige Löschungen und
vergleichbar sensible Vorgänge erfordern eine höchstens fünf Minuten alte
erneute Passwort- und Faktorbestätigung. Passwortänderung sperrt bisherige Sitzungen.
Keine frei editierbaren Cronjobs, Firewallregeln, Paketquellen oder Shellfelder.

### 7.5 Ratenbegrenzung und Client-Rechenaufgaben

Ausgangswerte für die Lastprüfung; Änderungen benötigen Messung und dokumentierte
Grenzen. Limits gelten vor teuren Parsern, Passwortprüfungen oder Padneuanlagen.

| Eingang | Anfangsbegrenzung |
|---|---|
| Passwort-/Faktorversuche | Je öffentliche Quell-IP fünf Versuche je Minute mit Burst fünf; zusätzlich je Konto begrenzter Backoff und dienstweiter Grenzwert von 30 Versuchen je Minute |
| Aufwendige Passwortprüfungen | Höchstens eine gleichzeitig je Verwaltungsdienst; insgesamt reserviertes Hash-Speicherbudget; keine unbegrenzte Warteschlange |
| Neue Pads | Je Quell-IP drei je Minute mit Burst fünf; insgesamt zehn je Minute und zusätzlich das Bestands-/Plattenlimit |
| Öffnen von Pads | Je Quell-IP 30 je Minute mit Burst 60; bestehende Editorverbindungen getrennt begrenzen |
| Editor-Nachrichten | Größen-/Ratenlimit je Verbindung, Ausgangswert 30 Änderungen je Sekunde; begrenzte globale Verbindungen nach Abschnitt 11 |
| Eigene JSON-APIs | Normalerweise höchstens 64 KiB je Body, 32 KiB Header, begrenzte Seitengröße und Verarbeitungszeit; explizite Streamingrouten sind gesonderte Ausnahmen |
| SMTP | Begrenzte gleichzeitige Verbindungen, maximal 20 Empfänger je Nachricht, Header-/MIME-Tiefenlimits und wirksames Nachrichten-/Queuebudget |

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
daher tragen die verbindlichen harten Limits die Basissicherheit. S0 dokumentiert,
ob eine solche Ergänzung die Datenschutz- und Kompatibilitätsprüfung besteht.

## 8. Datenhaltung, Protokolle und Datenschutz

### 8.1 Verbindliche Datenmatrix

| Datenklasse | Inhalt und erlaubter Zweck | Aufbewahrung |
|---|---|---|
| Öffentliche Client-IP | Nur flüchtige Verbindung/Ratenbegrenzung; keine Speicherung in Auth-DB, Zählern oder Ereignissen | RAM, begrenzte TTL; keine Persistenz |
| Server-IP/Domain | Eigene konfigurierte Adressen, DNS/PTR und Reputationsziel | Solange konfiguriert |
| Interne VPN-Adresse | Stabile Peerzuordnung und Routing, kein öffentlicher Endpointverlauf | Solange Peer besteht |
| User-Agent/Fingerprint | Nicht für Statistik speichern; keine Fingerprinterzeugung | Nicht persistent speichern |
| Konten | Passwortprüfwerte, Faktorstatus, geschützte Seeds, Codeprüfwerte, notwendige Sperr-/Replaywerte | Bis Kontoentfernung; Ersetzung atomar |
| Sitzungen/Limiter | Zufällige Tokens/Prüfwerte und begrenzte Versuchszähler | RAM bis Ablauf; keine Sicherung |
| Nextcloud | Nutzerdateien, Konten und erforderliche Metadaten | Bis Nutzerlöschung bzw. Dateilöschung; Backupausnahme beachten |
| Pads | Inhalte, für Etherpad nötige Revisionen und pseudonyme Autoren, letzte echte Änderung | Drei Kalendermonate nach letzter Bearbeitung |
| Padaufrufe | Nur padbezogene Monatszähler, keine Besucheridentität | Laufender und vorheriger Kalendermonat; bei Padlöschung entfernen |
| Maildomains/Aliase | Domain, Ziel, Alias, Sperrstatus, Erstellung, letzte erfolgreiche Weiterleitung und Summenzähler | Solange konfiguriert; keine Einzelmailliste |
| Mailantwortkontakt | Verschlüsselte Rückadresse, Aliasbezug, zufälliger Antworttoken-Prüfwert und Ablauf | 90 Tage nach letzter erfolgreicher zugehöriger Weiterleitung oder Antwort |
| Mailwarteschlange | Nachrichten samt unvermeidbaren enthaltenen Headern für notwendige Zustellung | Nach Erfolg sofort entfernen; bei Störung maximal 48 Stunden |
| Temporäre Zustellkoordination | Nicht sprechende Job-IDs und Status für Wiederholungs-/Zählerkonsistenz, keine Mailhistorie | Nur nötige Verarbeitung; nach Abschluss maximal 24 Stunden |
| VPN-Messungen | Peer-ID, letzte erfolgreiche Verbindung, stündliche Byte-Summen | Verkehr gleitend 336 Stunden; letzte Verbindung solange Peer besteht |
| DNS-Statistik | Summen pro Peer/Resolver/Zeitfenster, Cache-/Sperr-/Fehlerzähler; keine Domainnamen | Standard 14 Tage, Resolveranzeige letzte 24 Stunden |
| DNS-Cache | DNS-Antworten ausschließlich für Funktionscache, ohne Queryhistorie | RAM, begrenzte Größe und gültige TTL |
| Servermetriken | Minutenaggregate für CPU und RAM, keine Nutzerkennungen | Sieben Tage; aktuelle Platte zusätzlich live |
| Fehlerereignisse | Kontrollierter Ereigniscode, Komponente, Zeit, Schwere, sichere Zahlen, Wiederholungszahl | Letzte 90 Tage, begrenzter Speicher |
| Reputationsstatus | Liste, geprüftes eigenes Ziel, Zeitpunkt, Ergebnis und sichere Fehlerklasse | Aktueller Zustand plus höchstens 90 Tage Statuswechsel |
| Kleine Benutzerbackups | Ausgewählte Komponenten, verschlüsseltes Archiv | Zugriff endet nach 48 Stunden; geplanter Löschzeitpunkt ebenfalls nach 48 Stunden, Fehlergrenze gemäß Abschnitt 17 |
| Vollbackup-Stream | Ausgewählte vollständige Daten; kein vollständiges lokales Archiv | Nur Stream und begrenzte Hilfsdateien; fremde Downloads außerhalb der Kontrolle |
| Wartungscheckpoint | Für begründete Rückabwicklung nötiger Code/DB/Konfiguration | Nach erfolgreicher Wartung maximal 48 Stunden; fester Platzdeckel |

Nutzer können selbst IP-Adressen oder personenbezogene Inhalte in Dateien, Pads
oder Mails schreiben. Solche Nutzinhalte werden nicht heimlich durchsucht oder
umgeschrieben. Das IP-Verbot betrifft die zusätzlich durch den Betrieb erzeugte
Verbindungs- und Analysedatensammlung, nicht die Beschädigung gewünschter Inhalte.
Unvermeidbare SMTP-Nachrichtenheader in der temporären Zustellwarteschlange zählen
zu E-Mail-Inhalten; sie dürfen nicht zusätzlich in Langzeitprotokolle kopiert werden.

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

SSH-/PAM-Loginhistorien, wtmp, btmp, lastlog, Firewall-LOG/NFLOG, Paketcaptures,
Proxy-Fehlerdateien und Crashdumps gehören zur Prüfung. Kein unverschlüsselter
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

Notwendige serverseitige Außenkontakte sind eine getrennte Klasse: geprüfte
Paket-/Releasequellen, Zertifizierungsstelle, konfigurierte DNS-/DoH-Dienste,
Blocklistquellen, Mailgegenstellen, Tor-Einstiegsknoten, Zeitdienst und ausdrücklich
ausgewählte Reputationsdienste. Außenkontakte sind zweckgebunden und begrenzt;
keine Übermittlung von Zugangsdaten oder Statistikprofilen an Analyseanbieter.
Der Hostinganbieter und fremde Mail-/DNS-Systeme haben eigene Datenhaltung;
FamilienWölkchen verspricht nicht deren Kontrolle.

## 9. Installation, zwingende Vorprüfung und Neustart

### 9.1 Reihenfolge und Abbruchregel

Jede Neuinstallation und Wiederherstellung auf einem frischen Host beginnt mit
einer verbindlichen Vorprüfung. Fehlende zwingende Voraussetzung führt sofort
zum Abbruch mit Exitcode ungleich null. Es gibt kein Fortsetzen, Überspringen oder
Abschwächen fehlgeschlagener Muss-Prüfungen. Eine falsche Domain oder ein gesperrter
Port 25 darf insbesondere nicht durch eine Installation ohne Mail übergangen werden.

Die Vorprüfung erfolgt vor dauerhaften Paket-, Konto-, Konfigurations-, Firewall-,
SSH- oder Datenbankänderungen. Zulässig sind begrenzte schreibgeschützte Abfragen,
private temporäre Prüfdateien und kurzlebige Testlistener. Diese werden bei Erfolg,
Fehler und Abbruch entfernt. Fällt eine erst durch reale Einrichtung beweisbare
Voraussetzung aus, den Einrichtungsablauf an dieser Stelle stoppen, sichere eigene
Änderungen zurücknehmen und niemals Erfolg oder vollständige Betriebsbereitschaft melden.

Der dokumentierte Aufruf `familienwoelkchen install --check` führt dieselben
Muss-Prüfungen eigenständig aus. Nach einer Korrektur muss er erneut ausführbar sein.
Die eigentliche Installation startet ohne erfolgreiche vollständige Vorprüfung nicht.

### 9.2 Zwingend zu prüfende Voraussetzungen

| Bereich | Erforderlicher Nachweis und Fehlerbehandlung |
|---|---|
| System | Debian 13/trixie, amd64, ausreichende Rechte und unterstützter Kernel; bei anderer Plattform Abbruch mit Installationshinweis |
| Virtualisierung und Kernel | Vollwertige VM mit eigenem Kernel; WireGuard-Kernelmodul, nftables, cgroups v2 und die benötigten systemd-Sandboxfunktionen nachweisbar nutzbar; Container-vServer führen zum Abbruch mit Erklärung |
| Ressourcen | Getestetes Mindestprofil, tatsächlich nutzbarer RAM/Platz/Inodes und funktionierendes hartes Budget; vollständiger Installations-/Transaktionsbedarf plus Reserve muss passen |
| Werkzeuge und Zeit | Erforderliche Bootstrap-/SSH-Signatur-/Netzprüfwerkzeuge vorhanden; vertrauenswürdige Uhr, gültige CA-Basis und kein unsicherer TLS-Zwangsfallback |
| Releasevertrauen | Fest enthaltener Herausgeberschlüssel stimmt exakt mit Abschnitt 5.6 überein (Fingerprint `SHA256:mzHq6epzcWtE9VQ/PkTDnvyLFMMGCJrnWschteKKcRk`), gültige SSHSIG-Freigabe und vollständige unveränderte Installationsartefakte |
| Administration | Verwendbarer vorhandener administrativer SSH-Public-Key; bestehender Zugriff bleibt erhalten; keine notwendige fremde Installation wird überschrieben |
| Domain | Hauptdomain und www., cloud., mail., vpn., admin. sowie pad. bei gewähltem Etherpad lösen über A auf die öffentliche IPv4 des Zielservers auf; mit aktiviertem IPv6 zusätzlich über AAAA auf dessen IPv6, ohne IPv6 existiert für diese Namen kein AAAA |
| DNS-Sonderfälle | CNAME-Ketten begrenzt korrekt auflösen; falsche, zusätzliche fremde oder veraltete A-/AAAA-Ziele, NXDOMAIN, noch ausstehende Delegation und DNSSEC-Fehler führen zum Abbruch; CAA muss den vorgesehenen Zertifikatsaussteller zulassen |
| Öffentliche Pfade | Erforderliches Routing/Firewall, freie oder eindeutig eigene Portbelegung sowie externer Nachweis für TCP 443 und TCP 25 auf IPv4 und, falls aktiviert, IPv6; WireGuard-UDP gemäß vorgesehenem Prüfdialog |
| SMTP ausgehend | Tatsächliche TCP-Verbindung auf Port 25 zu mindestens zwei voneinander unabhängigen dokumentierten geeigneten SMTP-Prüfzielen; verwendete IP-Familien getrennt prüfen; keine Mail zur bloßen Portprüfung versenden |
| SMTP eingehend | Auf eigener IPv4 und gegebenenfalls IPv6 bindbarer Port 25 und von außen beobachtete Verbindung zum kurzlebigen Prüfendpunkt; kein Schluss allein aus einer funktionierenden ausgehenden Verbindung |
| Zertifikate | Erreichbarer TLS-ALPN-01-Pfad auf 443, funktionierende Auflösung und Ausstellerkommunikation; eine nicht mögliche Zertifikatsausstellung beendet die Einrichtung |

Nicht zwingende Prüfung mit deutlicher Warnung: Reverse-DNS (PTR). Für die
öffentliche IPv4 und gegebenenfalls IPv6 soll ein PTR-Eintrag auf mail.HAUPTDOMAIN
zeigen, der wiederum auf dieselbe Adresse auflöst (forward-confirmed reverse DNS);
der SMTP-HELO-Name ist mail.HAUPTDOMAIN. Fehlt der Eintrag oder passt er nicht,
bricht die Installation nicht ab. Der Installer zeigt eine deutliche Warnung mit
Ursache, Auswirkung (Mails können von Empfängern wie Posteo als Spam eingestuft
oder abgelehnt werden), Sollwert und Hinweis, dass PTR meist in der Verwaltung des
Hosters gesetzt wird. Bis der Eintrag passt, zeigen Adminpanel-Statusübersicht und
Mailoberfläche dauerhaft den Hinweis „Reverse-DNS fehlt“ beziehungsweise „Reverse-DNS
passt nicht“; der tägliche Selbsttest prüft erneut und entfernt den Hinweis nach
erfolgreicher Prüfung.

Ein Host kann seine öffentliche eingehende Erreichbarkeit nicht allein durch
einen lokalen Loopback- oder Hairpin-Test beweisen. Der Installationsworkflow
muss dafür einen begrenzten unabhängigen Prüfschritt anbieten, bevorzugt einen
geprüften Clientchecker auf einem Rechner außerhalb des vServers. Eine
kurzlebige zufällige Testkennung bindet dessen Ergebnis an genau diesen
Installationsversuch. Keine Besucherkennungen, SMTP-Mailinhalte oder zusätzlichen
Anbieterzugangsdaten dafür sammeln. Fehlt ein verlässlicher externer Nachweis,
Prüfung als nicht bestanden behandeln und konkrete Anleitung zu seiner Durchführung geben.
Die Verwendung eines externen Prüfdienstes bedarf eines fest dokumentierten
zulässigen Diensts; keine heimliche Telemetrie oder willkürliche Portscans.

Für Hauptdomain/Subdomains sind alle veröffentlichten Zieladressen relevant;
ein einzelner korrekter A-Eintrag gleicht ein kaputtes AAAA nicht aus. Proxydienste,
die TLS-ALPN-01 oder SMTP verhindern, gelten ohne ausdrücklich unterstützten
geprüften Pfad nicht als korrekte Domainanbindung. DNS-Caches und noch nicht
abgelaufene TTLs sind in der Abhilfe zu erklären. Eine konfigurierbare spätere
Mail-Aliasdomain wird bei ihrer Aktivierung zusätzlich mit ihren MX-/SPF-/DKIM-
Voraussetzungen geprüft.

### 9.3 Verständliche Hilfe bei jedem Abbruch

Die Ausgabe nennt sicheren Fehlercode, betroffene Voraussetzung, beobachtete
Fehlerklasse, erforderlichen Sollzustand, konkrete Korrekturschritte und den
Befehl für eine erneute Vorprüfung. Ein generisches „Installation fehlgeschlagen“
genügt nicht. Beispiele für Hilfekategorien:

- DNS: die erforderlichen Namen mit A-/AAAA-Sollwerten im DNS-Konto setzen,
  widersprüchliche Ziele korrigieren, Delegation/TTL abwarten und neu prüfen.
- Port 25: ausgehende Anbieterfreigabe, eingehende Hosting-Firewall und lokale
  Firewall getrennt prüfen; konkrete Richtungen/IP-Familien nennen. Ist die
  Anbieterfreigabe vorhanden, nicht pauschal erneut eine Freigabe verlangen.
- Portkonflikt: betroffenen Port und sicher ermittelten Dienst nennen;
  bestehende fremde Software nicht selbst löschen.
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
Rollbacktimer gegen Lockout, ohne einen Passwortzugang zu öffnen. Abgebrochene
Installation reparierbar und erneut ausführbar halten; vorhandene Schlüssel,
Passwörter und Daten nicht überschreiben.

Nur unvermeidbare Informationen interaktiv erfragen; sichere Werte selbst
ermitteln. Im Terminal gilt die Fortschrittsanzeige nach Abschnitt 9.6.
Nichtinteraktive Aufrufe liefern sichere strukturierte Statusereignisse
und eindeutige Exitcodes. Initialpasswörter nur im gesonderten einmaligen sicheren
Ausgabekanal, niemals in Fortschritts- oder Fehlerlogs.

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

Schlichte dunkle Übersicht unter Hauptdomain und www mit Links zu den aktivierten
Komponenten. Keine öffentliche Anzeige von Auslastung, Nutzern, Versionen,
Padlisten oder internen Fehlern. Hinweistext in einfacher Sprache:

> Dies ist eine private Cloud für den eigenen und familiären Gebrauch. Wenn du
> keine Einladung hast, bitten wir dich, die Seite wieder zu verlassen.

Gemäß Betreiberwunsch kein automatisch eingefügtes Impressum und kein automatisch
eingefügter Datenschutzhinweis. Diese Produktentscheidung ist keine Zusage einer
rechtlichen Befreiung. Insbesondere ein öffentlich nutzbares Pad kann eine andere
Einordnung erfordern als ein ausschließlich familiär genutzter Dienst. Ob und
welche Betreiberpflichten tatsächlich bestehen, ist vor öffentlichem Betrieb
gesondert zu klären; keine erfundenen Rechtstexte oder Rechtskonformitätsabzeichen.

### 10.2 Nextcloud-Funktionsumfang

Nextcloud unter cloud.domain.tld mit eigener Datenbank, PHP-FPM und dem für die
gewählte Version unterstützten lokalen Cache/Locking. SQLite wird nicht als
ungeprüfter Standard für die produktiven drei Benutzer eingesetzt. Notes-App
installieren, sofern sie mit der gewählten Nextcloud-Version kompatibel und
gepflegt ist. Sonst verständlich anzeigen und nicht durch eine beliebige fremde
Notiz-App ersetzen. Keine automatische Installation unnötiger Zusatzapps.

Initialkonto hausmeister mit sicherem zufälligem einmalig ausgegebenem Passwort;
normale Nutzung erst nach Passwortwechsel und TOTP-Einrichtung (Abschnitt 10.4). Ein nativer Mechanismus ist zuerst zu
prüfen. Das Vorhandensein der Password-policy-App allein beweist keinen sicheren
Erstwechsel: Gegebenenfalls eine kleine versionierte Integrationsapp über
unterstützte Nextcloud-Schnittstellen einsetzen, die während des Initialzustands
auch WebDAV, App-Tokens und sonstige APIs sperrt. Keine Änderung an Upstream-Core-
Dateien und kein bloßes Umleiten der sichtbaren Startseite.

Native Passwortpolitik mindestens 20 Zeichen für menschliche Passwörter. Tokens
und automatisch erzeugte App-Passwörter werden als eigene Geheimnisklasse nach
Upstream-Verfahren behandelt; nicht mit dem Initialpasswort freischalten.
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

Nextclouds auth.storeCryptedPassword muss über den unterstützten Mechanismus
deaktiviert sein. Es genügt nicht, lediglich die Passworttabelle auf Hashes zu prüfen.
Native persistente IP-basierte Brute-force-Datenhaltung deaktivieren oder durch
einen nachgewiesen nicht persistenten Ersatz ersetzen. Vorher den passenden
Schutz im Frontend aktivieren; keine ungeschützte Zwischenphase. Anwendungen und
Caches dürfen keine Client-IP nachträglich aus Forwarded-Headern persistieren.

### 10.3 Speicherschutz

Die erwarteten 20 GB sind Nutzungsziel, keine Erlaubnis, den Host bis auf null zu
füllen. Nextcloud bekommt ein festes nach Installation berechnetes Gesamtbudget
einschließlich Dateien, Chunks, Vorschaudaten und zugehöriger Datenbankreserven.
Zusätzlich gemeinsame Familienquote und sinnvolle Einzelkontingente anbieten.

Ein überprüftes hartes Dateisystembudget oder vorab reserviertes begrenztes Volume
muss das Wachstum tatsächlich begrenzen. S0 wählt ein auf dem frischen Debian-
Dateisystem funktionierendes Verfahren. Projektquoten sind zu prüfen; falls nicht
sicher nutzbar, ist ein dokumentiertes vorab allokiertes begrenztes Volume eine
Alternative. Ein sparsames Image oder Polling allein reserviert keinen Platz.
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
Nextcloud-Oberfläche nicht abschwächen; der Selbsttest (Abschnitt 16.2) prüft sie
täglich und meldet eine Abweichung als Fehler. Keine Änderung an Upstream-Core-Dateien.

**Verpflichtendes TOTP für alle Konten.** Nextclouds native TOTP-App wird mit der
nativen Erzwingung der Zwei-Faktor-Anmeldung für alle Konten ohne Ausnahmegruppe
eingesetzt, einschließlich hausmeister; keine eigene TOTP-Implementierung
(Abschnitt 3.4). Erstanmeldung: Passwortwechsel, dann TOTP-Einrichtung; erst danach
normale Nutzung. Die Sperre von WebDAV, App-Tokens und sonstigen APIs aus
Abschnitt 10.2 gilt, bis beides abgeschlossen ist. Bei der Einrichtung werden
Wiederherstellungscodes über Nextclouds native Backup-Code-App angeboten und
erklärt. Sync- und Mobilclients melden sich über den nativen Login-Flow mit
App-Passwort an, der die Zwei-Faktor-Anmeldung durchläuft; eine Anmeldung mit
dem Kontopasswort allein an WebDAV oder APIs wird abgewiesen.

Verliert ein Familienmitglied Faktor und alle Wiederherstellungscodes, kann
hausmeister dessen Faktor nach eigener erneuter Passwort- und TOTP-Bestätigung über
einen unterstützten Nextcloud-Mechanismus zurücksetzen; S0 wählt und dokumentiert
ihn. Dabei werden Sitzungen und App-Passwörter des betroffenen Kontos widerrufen,
und bei der nächsten Anmeldung ist die Neueinrichtung Pflicht. Für hausmeister
selbst gibt es nach Verlust von Faktor und Codes keinen Anwendungs-Recoverypfad;
die Grenze aus Abschnitt 7.3 zu Root und Serverkonsole gilt entsprechend.

**Linkfreigaben nur mit Passwort und Ablaufdatum.** Jede öffentliche Linkfreigabe,
auch Upload-/Datei-Drop-Links und Freigaben per E-Mail, verlangt ein Passwort und
ein Ablaufdatum. Standard und Höchstwert des Ablaufs sind 14 Tage ab Erstellung
beziehungsweise ab der letzten Änderung des Ablaufdatums. Ein späteres Datum, das
Entfernen des Ablaufs oder des Passworts wird abgelehnt. Freigabepasswörter
unterliegen der nativen Passwortpolitik; die Oberfläche bietet ein zufällig
erzeugtes Passwort an. Abgelaufene Links sind sofort unbenutzbar und werden vom
Hintergrundjob entfernt. Freigaben zwischen Konten derselben Instanz bleiben
ohne diese Beschränkung möglich. Nach einem Restore werden Linkfreigaben, die
diese Regeln verletzen oder abgelaufen sind, vor öffentlicher Freigabe entfernt.

**Föderation abgeschaltet.** Föderiertes Teilen ist eingehend und ausgehend
deaktiviert, ebenso vertrauenswürdige Server und jede Abfrage oder Veröffentlichung
über Lookup-Server (Abschnitt 8.3). S0 weist nach, welche Apps und Einstellungen
dafür über unterstützte Wege abgeschaltet werden, ohne Kernfunktionen zu beschädigen.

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

## 11. Etherpad

### 11.1 Öffentliche Oberfläche und Starttext

pad.domain.tld zeigt eine eigene kurze Startseite mit Erklärung, Feld für Padnamen,
Schaltfläche zum Öffnen/Anlegen und Hinweis auf öffentliche Bearbeitbarkeit und
die feste Löschfrist. Zufällig erzeugte Namen werden angeboten, sind aber nicht
verpflichtend. Keine öffentliche Liste aller existierenden Pads.

Die Startseite erklärt außerdem kurz, dass die Löschfrist den laufenden Dienst
betrifft und bereits heruntergeladene Kopien fortbestehen können. Das ist eine
Funktionsinformation zur Löschung, kein automatisch eingefügter Rechtstext.

Ein direkter Aufruf von /p/padname öffnet das Pad und legt es bei Bedarf ohne Login
an, sofern Limits und Speicherschutz das erlauben. Der bloße Abruf einer statischen
Editorseite soll nicht schon eine Datenbankneuanlage auslösen; die Neuanlage kann
beim gültigen Editorbeitritt erfolgen. Kein getrenntes manuelles Freischalten nötig.
Reservierte Verwaltungs-/API-Pfade, unzulässige Namen, Traversal, Steuerzeichen und
überlange Eingaben ablehnen. Namen und URLs konsistent normalisieren und sicher kodieren.

Verbindlicher einfacher Standardtext neuer Pads:

> Willkommen im Etherpad!
>
> Hier könnt ihr gemeinsam einen Text schreiben. Änderungen erscheinen bei allen,
> die dieses Pad geöffnet haben. Teile dafür einfach den Link.
>
> Alle, die den Link kennen oder den Namen erraten, können mitlesen und den Text
> bearbeiten. Schreibe hier deshalb keine vertraulichen Informationen hinein.
>
> Dieses Pad wird drei Monate nach der letzten Bearbeitung automatisch gelöscht.

### 11.2 Fristen und Löschung

last_edited_at wird nur bei einer echten Inhaltsänderung aktualisiert, nicht durch
Öffnen, Statistik, Websocket-Heartbeat oder Wartungszugriff. Neuanlage zählt als
erste Änderung. Drei Kalendermonate werden in Europe/Berlin berechnet: Zielmonat
plus drei, Tag auf dessen letzten gültigen Tag begrenzen, Uhrzeit beibehalten.
Bei einer nicht existierenden Sommerzeit-Uhrzeit den ersten gültigen Zeitpunkt
danach, bei einer doppeldeutigen Uhrzeit den früheren Zeitpunkt verwenden. Den
berechneten Ablaufzeitpunkt eindeutig in UTC speichern. Kein ungeprüftes Addieren
von 90 Tagen und kein Datumslibrary-Überlauf in den Folgemonat.

Ab Ablauf ist das Pad nicht mehr lesbar oder bearbeitbar. Der stündliche Löschjob
entfernt Inhalt, Revisionen, Chat, nicht mehr nötige Autorenbezüge, Metadateneinträge
und Monatsstatistik spätestens innerhalb einer Stunde im laufenden System. Bei
Neustart Bereinigung beziehungsweise Zugriffssperre vor Wiederfreigabe. Bereits
offene Editorverbindungen müssen ebenfalls gesperrt werden. Eine unmittelbar
gleichzeitige letzte Bearbeitung und Löschung benötigt transaktionale Sperre oder
gleichwertige Synchronisierung. Der zuletzt verbindlich gespeicherte Ablauf entscheidet.

Frist und Bereinigungsfunktion sind nicht durch Padbesucher veränderbar. Der
Betreiber kann sie in der ausgelieferten GUI nicht deaktivieren. Logische Löschung
aus dem Livebestand ist gemeint; vorhandene begrenzte Backups bleiben nach Abschnitt 17
erhalten. Nach Restore dürfen abgelaufene Pads niemals zwischenzeitlich öffentlich werden.

### 11.3 Zähler und Missbrauchsgrenzen

Der Admin sieht Anzahl existierender, nicht abgelaufener Pads und Links zu den bis
zu fünf noch existierenden Pads mit den meisten Aufrufen im vorherigen
Kalendermonat. Monat und Rangfolge beziehen sich auf Europe/Berlin; Gleichstand
deterministisch nach Pad-ID. Ein Aufruf ist ein erfolgreicher Editorbeitritt
einer neuen Verbindung. Keine Behauptung eindeutiger Besucherzahlen: Reloads und
Bots können zählen. Keine IP, kein User-Agent, keine Fingerprints oder dauerhafte
Besucherkennungen zur Entdoppelung verwenden.

Padlöschung entfernt dessen Statistik; ein Link zu einem gelöschten Pad soll
nicht durch die Rangliste unbeabsichtigt ein neues Pad gleichen Namens erzeugen.
Maximal laufender und vorheriger Monatszähler. Bei fehlendem Vormonat klare Anzeige.

Anfängliche Schutzwerte für die Referenzabnahme: 1.000 Pads insgesamt, 1 MiB Text
je Pad, begrenztes Gesamt-Datenbankbudget inklusive Revisionen und Chat, 30
gleichzeitige Editorverbindungen und begrenzte Nachrichten-/Änderungsrate. Grenzwerte
nach Messung dokumentieren. Ein Textlimit allein begrenzt keine endlose
Revisionshistorie; zusätzliches hartes Budget und Schreibsperre sind erforderlich.
Keine alten Nutzinhalte unter Missbrauch stillschweigend löschen. Bürodateiimport,
Plugins, AI-Anbindungen und native Administration sind nicht öffentlich freigegeben.

## 12. WireGuard-Geräte und normaler VPN-Betrieb

### 12.1 Geräteverwaltung

Ein Peer entspricht einem Gerät, nicht einem weiteren Verwaltungskonto. Eintrag:
zufällige interne ID, Name, Public-Key, interne Tunneladressen, Modus normal/tor,
Erstellung, optionales Ablaufdatum, Status und letzte erfolgreiche Verbindung.
Namen sind nur Anzeigenamen und werden nie zu Shell-/Dateinamen. Standardbudget
30 aktive Geräte; Erweiterung nur mit geprüften Grenzen.

Client-Private-Keys bevorzugt im Browser mit etablierter WireGuard-kompatibler
Bibliothek erzeugen. Wenn die gewählte geprüfte Plattform das nicht unterstützt,
ist eine einmalige flüchtige serverseitige Generierung mit sofortiger sicherer
Auslieferung zulässig; keine persistente Speicherung und keine spätere erneute
Anzeige des Private-Keys. Erneuter Export der vollständigen Konfiguration ist
dann nicht möglich: Gerät mit neuem Schlüssel neu einrichten. Der Serverkey muss
hingegen dauerhaft geschützt gespeichert werden. Kein obligatorischer gemeinsamer
Preshared-Key, der alle Geräte unnötig verbindet.

QR-Code und Konfigurationsdownload lokal erzeugen, Cache-Control: no-store,
keine Secrets in URLs. Optional nur öffentliche Konfiguration mit vom Nutzer
selbst erzeugtem Public-Key importieren. Widerruf und Ablauf werden spätestens
innerhalb von 60 Sekunden wirksam, einschließlich bestehender Verbindungen.
Nach Neustart und Restore abgelaufene Geräte vor jeder Paketfreigabe sperren.

### 12.2 Routing und IPv6

Standard ist ein vollständiger Tunnel für IPv4 und IPv6. Wenn kein sicherer
IPv6-Ausgang konfiguriert ist, IPv6 innerhalb des Tunnels geschlossen sperren;
nicht nur die IPv6-Route im Client weglassen und dadurch einen direkten Ausweg
erlauben. Betriebsfähiges IPv6 bevorzugen, einschließlich korrekter MTU/ICMPv6.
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

### 12.4 Anleitungen und Torrent-Sperren

Deutsche Schritt-für-Schritt-Anleitungen für Android, iOS, iPadOS, Linux, Windows
und macOS, mit lokal erzeugter Konfigurationsdatei/QR-Code und Prüfhinweisen.
Installationslinks sind normale bewusst geklickte Links zu offiziellen Quellen,
keine nachgeladenen Browserressourcen. Mindestversion und Prüfdatum angeben.

Je Plattform erklären, ob und wie ein dauerhafter Tunnel und ein geräteseitiger
Killswitch verfügbar sind. Ein serverseitiger Filter schützt nicht vor direktem
Internetverkehr des Endgeräts, nachdem der gesamte VPN-Tunnel getrennt wurde.
Keine universell wirksame Killswitch-Einstellung für alle Betriebssysteme behaupten.

Bestmögliche Torrent-Sperre: gepflegte Tracker-/Domainlisten, sinnvolle bekannte
Protokoll-/Portregeln und begrenzte, nachgewiesene Erkennung etablierter Werkzeuge.
Keine Entschlüsselung privater HTTPS-Verbindungen oder Speicherung von Traffic-
Inhalten dafür. Beliebige verschlüsselte Tunnel und unbekannte Gegenstellen können
Erkennung umgehen; bloßes Sperren klassischer Torrentports wird nicht als vollständige
Sperre ausgegeben. Fehlalarme, Ausnahmeverfahren und Grenzen in der VPN-Oberfläche erklären.

## 13. DNS-Filter, Resolver und Statistik

### 13.1 Gemeinsame Filterpolitik

Unverschlüsseltes UDP- und TCP-DNS im WireGuard-Tunnel wird zum eigenen Filter
geleitet; externe unverschlüsselte DNS-Ausweichwege innerhalb des Tunnels werden
abgefangen oder gesperrt. Der Dienst ist kein öffentlicher rekursiver Resolver.
Alle Peers verwenden dieselbe aktivierte Listenpolitik. Tor-Peers verwenden
denselben Filter, aber einen strikt getrennten Ausgangspfad nach Abschnitt 14.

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
| L4 | https://raw.githubusercontent.com/chadmayfield/my-pihole-blocklists/master/lists/pi_blocklist_porn_top1m.list | Domainliste aus seit 2021 archiviertem Repository; sichtbar als nicht gepflegte Quelle kennzeichnen |
| L5 | https://nsfw.oisd.nl | DNS-/Adblockformat prüfen |
| L6 | https://small.oisd.nl | DNS-/Adblockformat prüfen |
| L7 | https://blocklistproject.github.io/Lists/porn.txt | Hosts-/Domainformat prüfen |

Alle sieben Quellen gehören zur Standardkonfiguration. Die archivierte
Quelle L4 ist eine bekannte Datenqualitätsgrenze. Downloads werden
nicht allein wegen erfolgreichem HTTP-Abruf als inhaltlich aktuell dargestellt.
Der Betreiber kann jede Liste grafisch deaktivieren, entfernen oder ersetzen.
Lizenz und Nutzungsrechte müssen vor Weiterverteilung von Daten geprüft werden;
ein bloßer Bezug einer URL ist keine Lizenzbehauptung.

Listen täglich außerhalb des Update-/Backup-Konflikts aktualisieren, Standard
03:00 Uhr mit begrenzter zufälliger Verschiebung. Pro Quelle Timeout, maximale
komprimierte und entpackte Größe, erlaubte Formate, Redirectlimit und höchstens
zwei parallele Downloads. Zum Ausgangspunkt 64 MiB je Quelldownload und 256 MiB
gesamt entpackte Quellen; S0 muss nachweisen, dass die sieben tatsächlichen
Standardlisten damit und mit dem RAM-Budget nutzbar sind. Andernfalls Grenze mit
Messung anpassen oder Unterstützungsproblem offen ausweisen, nicht Daten abschneiden.

Nur HTTPS, keine Zertifikatsprüfung abschalten. Neue benutzerdefinierte URLs
gegen SSRF, lokale Adressräume, Metadatendienste und DNS-Rebinding absichern;
nach jedem Redirect erneut prüfen. Kein file://, kein Shellschema. Inhalt mit
gepflegtem Parser validieren, normalisieren und deduplizieren. Einen unerwartet
leeren/ungültigen Download nicht automatisch zum gültigen Ersatz erklären.
Alte gültige Fassung behalten, Fehler und Alter anzeigen. Neues Filterset erst
nach erfolgreicher Validierung atomar aktivieren; Änderung darf den Tor-Schutz nicht lockern.

### 13.2 Resolver und Ausfallregeln

Standard primär https://dns.adguard-dns.com/dns-query, Ausweichserver
https://dns.quad9.net/dns-query. Bei Ausfall beider: gültigen Cache benutzen, sonst
SERVFAIL; kein unverschlüsselter oder ungefilterter direkter Fallback.

TLS-Zertifikate vollständig prüfen, SNI korrekt setzen, Zieladressen begrenzen,
kein EDNS Client Subnet mit Clientinformationen senden. Resolverhostnamen müssen
ohne unverschlüsselten Bootstrap-Ausweg auflösbar sein: geprüfte Bootstrapadressen
mit gültiger TLS-Hostname-Prüfung beziehungsweise ein explizit sicherer gleichwertiger
Pfad sind erforderlich. Keine rekursive Abhängigkeit des DoH-Resolvers von sich selbst.
Änderung der Resolver über die VPN-Oberfläche; sichere Schemata und SSRF-Regeln gelten auch hier.

Tor-Resolver folgen derselben konfigurierten Reihenfolge, erreichen sie aber
ausschließlich über Tor. Direkter DoH-Verkehr vom Host für Tor-Anfragen wäre ein
verbotener Ausweichweg. Kein ungeprüfter gemeinsamer Egress-/Bootstrapkontext.

### 13.3 Definition der Kennzahlen

Die Verarbeitung liefert typisierte Zählerereignisse ohne Domain- oder Adressinhalt.
Es darf kein persistentes Querylog erst erzeugt und nachträglich für Statistik
ausgelesen werden. Nötige Adapter-/Hookunterstützung und Cache-Hit-Erkennung müssen
an der tatsächlich gepinnten Bibliotheksversion in S0 nachgewiesen werden.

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

## 15. Mail-Relay

### 15.1 Domainverwaltung und Eingangsregeln

mail.domain.tld zeigt nach eigener Anmeldung die Domains, Zielpostfächer und
verständlichen Status. Je Domain DNS-Anleitung mit konkreten Sollwerten für MX,
SPF, DKIM und DMARC; passende Hinweise zu PTR/HELO sowie sicheren TLS-Einstellungen.
DNS-Status pro Eintrag und letzter Prüftermin. Eine erreichbare Webseite allein
bedeutet nicht, dass Mailzustellung funktioniert.

Vor Aktivierung Domainkontrolle über einen zufälligen TXT-Nachweis oder ein
gleichwertiges standardkonformes Verfahren prüfen. Unverifizierte Domains sind
kein offenes Relay. Nur explizit verifizierte Domains und interne Antwortadressen
werden akzeptiert. Das Zielpostfach muss bestätigt sein, bevor Catchall aktiviert
wird, etwa über eine einmalige begrenzte Zustellbestätigung; nicht jede beliebige
Adresse ungeprüft mit Catchall-Mails beliefern.

Je Domain genau ein Zielpostfach im ersten Profil; unterschiedliche Domains können
unterschiedliche Ziele haben. Änderungen verlangen erneute Bestätigung und sichere
Neuauswertung vorhandener Antwortzuordnungen. Alte Zuordnungen dürfen nicht
unbemerkt Zugriff für ein altes Zielpostfach erhalten. Internationalisierte Domains
korrekt per gepflegter IDNA-Bibliothek behandeln. SMTPUTF8-/EAI-Unterstützung ist
vor Freigabe konkret nachzuweisen; keine still beschädigten Unicodeadressen.

Die Hauptdomain der Instanz wird bei der Installation automatisch als Maildomain
im Relay angelegt. Ihre Domainkontrolle gilt durch die bestandene Vorprüfung
(Abschnitt 9.2) als nachgewiesen; ein zusätzlicher TXT-Nachweis ist nicht nötig.
Weiterleitungen werden trotzdem erst aktiv, wenn der Betreiber in der
Mailoberfläche ein Zielpostfach festgelegt und bestätigt hat und die MX-, SPF-,
DKIM- und DMARC-Prüfung für die Hauptdomain besteht. Bis dahin zeigt die Oberfläche
den Status „Einrichtung offen“ mit konkreten DNS-Sollwerten. Die Hauptdomain
kann nicht entfernt werden. Der Betreiber kann ihr Zielpostfach ändern, Aliase
sperren und die Annahme für die Hauptdomain deaktivieren; dann werden Mails an
nicht reservierte Adressen der Hauptdomain während SMTP permanent abgelehnt.

Die Installation setzt keinen MX-Eintrag der Hauptdomain voraus und ändert keine
bestehenden Maileinträge. Zeigt der MX der Hauptdomain auf einen anderen Mailserver,
etwa weil dort schon Postfächer bestehen, bleibt die Hauptdomain im Relay im
Status „nicht aktiv: MX zeigt auf einen anderen Server“; die Oberfläche erklärt,
dass eine Umstellung bestehende Mailzustellung beendet.

Für jede Maildomain einschließlich der Hauptdomain sind postmaster@ und abuse@
reserviert. Sie werden nach Bestätigung des Zielpostfachs immer an dieses
weitergeleitet, können nicht gesperrt werden und erscheinen nicht als Catchall-Alias.

Catchall legt beim ersten akzeptierten Vorkommen eines neuen Alias automatisch
einen Eintrag an. Aliasnormalisierung folgt der dokumentierten Domainpolitik;
keine pauschale Gmail-artige Entfernung von Punkten oder Plus-Anteilen.
Interne Relay- und Antwortadressen liegen ausschließlich unter mail.HAUPTDOMAIN
(Abschnitt 15.2). Dadurch bleibt der Adressraum der Hauptdomain vollständig für
Aliase verfügbar und interne Adressen können nicht mit Catchall kollidieren.
mail.HAUPTDOMAIN ist selbst keine Aliasdomain und nimmt nur interne Adressen an.

### 15.2 Weiterleitung und Antworten

Für eine Mail von extern@example.org an einkauf@familie.example wird an das für
familie.example konfigurierte Zielpostfach weitergeleitet. Der sichtbare Absender
der Weiterleitung ist relay@mail.HAUPTDOMAIN, nicht die private Zieladresse.
Für mail.HAUPTDOMAIN sind MX, SPF und DKIM einzurichten; die Mailoberfläche zeigt
die Sollwerte und prüft sie vor Aktivierung der ersten Weiterleitung.
Der ursprüngliche Absender bleibt in einer sicher formatierten erklärenden
Darstellung erkennbar; keine frei ausführbare HTML- oder Headerinjektion.
Reply-To ist eine nicht erratbare interne Antwortadresse unter mail.HAUPTDOMAIN,
die diesen Kontakt und Alias bezeichnet. Hauptdomain (Instanzdomain), mail.HAUPTDOMAIN
(interne Adressen) und Aliasdomain sind verschiedene Konfigurationsbegriffe; die
Hauptdomain ist zugleich eine Aliasdomain.

Eine normale Antwort aus dem bestätigten Zielpostfach an diese interne Adresse
wird an den ursprünglichen externen Absender übermittelt. Sichtbarer From und
geeigneter Envelope-Sender verwenden den ursprünglichen Alias
einkauf@familie.example. DKIM/SPF/DMARC müssen für die tatsächlich sendende eigene
Domain stimmig konfiguriert werden. Nicht bloß den From-Header ersetzen und eine
dadurch ungültig gewordene fremde Signatur als gültig behandeln.

Antwortadressen enthalten zufällige Tokens mit mindestens 128 Bit Entropie,
keine unverschlüsselten Original- oder Zieladressen. In der Datenbank nur geeignete
Tokenprüfwerte; zugehörige Originaladressen verschlüsselt speichern. Neue Tokens
dürfen auch mit etablierten vorhandenen Aliasmechanismen umgesetzt werden; keine
eigene zustandslose Kryptokonstruktion. Der Lookup ist pro Alias/Kontakt begrenzt.

Eine sichtbare From-Adresse allein authentifiziert keine Antwort. Erforderlich
sind gültiger Antworttoken, genau das aktuelle bestätigte Zielpostfach als
Autorenadresse und ein geprüfter Authentifizierungsnachweis der zustellenden
Mailumgebung, beispielsweise validierte ausgerichtete DKIM-Signatur plus
verifizierte Anbieter-Send-as-Regeln. Fremde Authentication-Results-Header werden
nicht vertraut. Für Anbieter, bei denen sichere Autorisierung normaler Antworten
nicht nachweisbar ist, bleibt die Antwortfunktion bis zu einer sicheren Lösung
deaktiviert und erklärt den Grund. Keine heimliche Passwort-SMTP-Submission oder
neues Konto als unvermittelte Zusatzanforderung. Ein optionales authentifiziertes
Submission-Modell benötigt einen beschriebenen gesonderten Funktionsumfang.

Referenz-Zielanbieter für Entwicklung und Abnahme ist Posteo (posteo.de). S8 weist
für Posteo konkret nach: DKIM-Signatur von Posteo mit an der Absenderadresse
ausgerichteter Domain; dass Posteo nur für das jeweilige Konto bestätigte
Absenderadressen zulässt; TLS bei Zustellung an und Annahme von Posteo; Verhalten
bei Weiterleitungen (SPF/DMARC) und eingehender Spamprüfung. Erst nach diesem Nachweis
ist die Antwortfunktion für Posteo-Zielpostfächer freigegeben. Weitere Anbieter
werden nach demselben Muster einzeln geprüft und bis dahin als „Antworten nicht
freigegeben“ angezeigt; die reine Weiterleitung funktioniert anbieterunabhängig.

Diese Anbieterprüfung ist eine technische Freigabebedingung für S8, kein Anlass,
jetzt echte Mailpasswörter anzufordern. Tokenbesitz allein darf keine allgemeine
beliebige Absender-/Empfängerwahl erlauben. Antwortziel ist ausschließlich die
gespeicherte Gegenstelle. Schleifen, Autoantworten, Bounces und Mehrfachempfänger
brauchen eigene Testfälle und begrenzte Verarbeitung.

Bei Antworten private Zieladressen aus transportbezogenen Identitäts-/Routing-
Headern entfernen oder korrekt ersetzen, insbesondere From, Sender, Reply-To,
Return-Path und unnötige eigene Trace-Header. Fremde kryptografische Signaturen
nicht als weiterhin gültig ausgeben. Eine private Adresse, die der Nutzer selbst
im Nachrichtentext oder einer Signatur geschrieben hat, kann nicht verlässlich
automatisch entfernt werden; diese Grenze bei Einrichtung erklären.

Kontaktfrist: 90 mal 24 Stunden nach letzter erfolgreicher zugehöriger
Weiterleitung oder autorisierter Antwort; UTC messen. Bloße Lookupversuche und
abgewiesene Anfragen verlängern nichts. Ab Ablauf Lookup sperren, Zuordnung und
Tokenprüfwerte spätestens im nächsten stündlichen Bereinigungslauf entfernen.
Antwort auf alten abgelaufenen Token wird nicht weitergeleitet; der berechtigte
Nutzer erhält einen verständlichen Hinweis über den sicheren Fehlerpfad. Eine
neue eingehende Mail kann einen neuen Kontakt erzeugen, aber keinen alten Token reaktivieren.

### 15.3 Aliasübersicht und Zähler

Je Domain: Erstellung, Status, Zielpostfach und summierte erfolgreiche Weiterleitungen
sowie Antworten. Aliasliste mit Aliasadresse, Erstellung, letzter erfolgreicher
eingehender Weiterleitung, Weiterleitungszahl, Antwortzahl und Sperrstatus.
Absteigend nach letzter Weiterleitung, danach stabil nach Alias. Kein dauerhaftes
Nachrichtenarchiv, keine Betreff-/Message-ID-/Absenderhistorie in dieser Übersicht.

Gesperrte Aliase nehmen zukünftige Nachrichten nach außen ohne Sperrfehlermeldung
an und verwerfen deren Empfängerzustellung still. Nicht erst nach Annahme einen
Bounce versenden. Andere berechtigte Empfänger derselben SMTP-Nachricht müssen
weiter beliefert werden: kein globales DISCARD, das auch erlaubte Empfänger entfernt.
Antwortzuordnungen eines gesperrten Alias werden sofort unbrauchbar gemacht.
Sperre ist nicht dasselbe wie Domainentfernung. Technische Überlast oder TLS-Fehler
dürfen anders als eine absichtliche Aliassperre sichtbar zurückgewiesen werden.

Erfolgreiche Weiterleitung bedeutet abschließende Annahme durch die zuständige
Zielgegenstelle, nicht bloße Aufnahme in die lokale Warteschlange. Antworten werden
entsprechend gezählt. Versuche und Retries erhöhen die Erfolgssumme nicht mehrfach.
Es ist kein Exactly-once-Mailtransport versprechbar: Geht eine entfernte finale
SMTP-Bestätigung verloren, kann ein Wiederholungsversuch eine doppelte Zustellung
erzeugen. Lokale Zähler und Jobabwicklung werden dennoch transaktional und idempotent gestaltet.

Ausgangsgrenzen: 1.000 Aliase pro Domain, 100 neue Aliase pro Domain und Tag,
25 MiB Nachrichtengröße, höchstens begrenzte Empfänger pro Nachricht und ein
512-MiB-Gesamtbudget für die Warteschlange. Für den kleinen erwarteten Betrieb
kalibrieren und grafisch anzeigen. Bei erschöpftem Ressourcenbudget neue nicht
verarbeitbare Nachrichten während SMTP vor endgültiger Annahme temporär ablehnen;
nicht ungesehen annehmen und später wegen voller Platte verlieren.

### 15.4 TLS, Warteschlange und Löschung

Eingehend vor STARTTLS nur die nötige Protokollaushandlung, keine Annahme von
Mailinhalten. Ausgehend Verschlüsselung mit Zertifikats-/Zielprüfung erzwingen.
Keine Notzustellung im Klartext. DANE/MTA-STS und signierte Domainpolitik gemäß
Unterstützung des gewählten MTA berücksichtigen; keine falsch positive TLS-
Prüfung nur wegen irgendeiner verschlüsselten Verbindung.

Postfix und Bibliotheken führen SMTP/TLS/MIME/DKIM aus, nicht eigene Parser und
Kryptoverfahren. Queue mit engen Dateirechten und eigener Speichergrenze; Zugriff
nur für Mailverarbeitung und notwendigen privilegierten Sicherungsweg. Kein
zusätzliches Mailarchiv. Nach bestätigter Weiterleitung Inhalt und nicht mehr
benötigte Einzelzustelldaten sofort entfernen. Bei temporärer Unzustellbarkeit
begrenzte Wiederholungen mit Backoff, maximal 48 Stunden. Danach standardkonforme
begründete Nichtzustellbehandlung unter Vermeidung von Backscatter an ungeprüfte
gefälschte Absender. Keine endlosen Fehlerschleifen oder Speicherverlängerung.

Die verbleibende 90-Tage-Kontaktzuordnung ist die ausdrücklich erlaubte Ausnahme
zum Wunsch „nur Summen behalten“. Darüber hinaus nur Domain-/Alias-Summen und die
in der Datenmatrix erlaubten kurzen technischen Koordinationsdaten. Normalbetrieb
mit MTA-Logs darf nicht versehentlich Absender, Empfänger oder IP-Adressen dauerhaft speichern.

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
Padanzahl/Topliste, Relaydomains/Queue, Peers/Traffic, DNS-Sperrquote und
Zertifikatsablauf. Ohne Anmeldung sind diese Angaben nicht zugänglich.

### 16.2 Selbsttest

Ein Prüfknopf startet einen begrenzten asynchronen Job. Je Test Ergebnis
„in Ordnung“, „Hinweis“, „Problem“ oder „nicht prüfbar“, kurze Erklärung und
konkreter nächster Schritt. Keine pauschale Sicherheitszertifizierung.

Prüfungen: Zeit und DNS, A/AAAA, Reverse-DNS/PTR, Zertifikate, erreichbare benötigte Ports,
Schlüssel-SSH-Konfiguration, Firewall einschließlich IPv6, Dienste/Autostart,
Budgetgrenzen, Bereinigungsjobs, Updates/Versionen, Backupstatus, Nextcloud-
Grundfunktion und Notes, Etherpad-API/Fristfunktion, Relay-DNS und TLS-
Voraussetzungen, WireGuard, DNS-Fallback und Tor-Pfad. Wirklicher externer
Erreichbarkeitsnachweis darf nicht durch einen lokalen Loopbacktest ersetzt werden.
Nicht von innen messbare Eigenschaften ehrlich als nicht prüfbar kennzeichnen.

Tests verwenden synthetische temporäre Daten und räumen sie auf. Keine fremden
Domains scannen, keine Benutzerdateien verändern und keine Mail an echte fremde
Empfänger ohne bewusst ausgelösten Test senden. Ein optionaler Mailtest benötigt
ein bestätigtes Testziel. Zeitlimit/Parallelität und keine ausführbaren Nutzereingaben.

### 16.3 Fehlerübersicht und Reputationsstatus

Fehler der letzten 90 Tage mit Schwere, betroffenem Dienst, erstem/letztem Auftreten,
Wiederholungen, aktuellem Zustand und deutscher Abhilfe. Behobene Probleme als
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
Fehlerantwort darf nicht als „nicht gelistet“ interpretiert werden. Kein heimlicher
Klartext-DNS-Fallback. Ein zulässiger verschlüsselter Zugangsweg oder ein konfigurierter
Dienstzugang ist erforderlich; andernfalls „nicht prüfbar“ mit Anleitung.

Ergebnisse getrennt: gelistet, nicht gelistet, unbekannt/Fehler, Quelle nicht
konfiguriert. Datum, geprüfte Ziele, Quelle und sichere Abhilfe anzeigen. Eigene
Ziele werden dafür notwendigerweise gegenüber der gewählten Quelle offengelegt;
keine Besucher-IP-Adressen prüfen. Keine automatischen Delistinganträge oder
Nachrichten an Dritte versenden.

## 17. Backups und Wiederherstellung

### 17.1 Auswahl, Schlüssel und Formate

Auswahl pro Komponente; eine ausgewählte Komponente enthält die für konsistente
Wiederherstellung nötigen Konfigurationen, Datenbanken, Daten und Dienstgeheimnisse.
Nextcloud einschließlich großer Dateien kann vollständig abgewählt werden.
Eine Sicherung ohne Nextcloud darf nicht als vollständige Sicherung der Nextcloud
mit Konten und Dateien bezeichnet werden. Ausschlüsse stehen sichtbar im Manifest.

Benutzerbackups sind mit age verschlüsselt. Standard: Der Server kennt dauerhaft
nur den öffentlichen Backup-Empfängerschlüssel. Ein neuer Schlüssel kann im
geschützten Einrichtungsablauf über etablierte age-Funktionen erzeugt werden;
Private-Key einmalig zum sicheren Speichern ausgeben und danach nicht persistent
aufbewahren. Keine eigene Browserkryptografie und kein auf demselben Server
abgelegter Entschlüsselungsschlüssel für Benutzerarchive. Der Betreiber muss den
Private-Key getrennt sichern. Neue Empfänger nur nach erneuter Passwort-/TOTP-Prüfung.

Archivcontainer und Manifest versioniert, etwa tar innerhalb age. Manifest enthält
Formatversion, Erstellungszeit, Komponenten, genaue Software-/Schema-Versionen,
Konsistenzzeitpunkt, Datenfristen und Ausschlüsse. Keine Sitzungstokens,
Client-Private-Keys, unnötigen Caches oder SMTP-Nachrichtenwarteschlangen sichern.
Benötigte Datenbanksicherung über unterstützten konsistenten Dump-/Backupmechanismus,
nicht durch unkoordiniertes Kopieren einer laufenden SQLite-/MariaDB-Datei.

### 17.2 Vollbackup als Stream

Ein vollständiges Archiv wird direkt verschlüsselt an den angemeldeten Browser
gestreamt. Keine zusätzliche vollständige 20-GB-Kopie auf Platte oder im RAM.
Konstante begrenzte Puffer, sichere Dateinamen und keine Secrets in Download-URLs.
Ein gleichzeitiger Fullbackupjob pro Installation. Die Oberfläche erklärt den
Umfang, den nötigen eigenen Schlüssel und die erwartete Betriebsunterbrechung.

Vor dem Konsistenzpunkt neue Schreibvorgänge der ausgewählten Komponenten
geordnet blockieren, laufende Transaktionen abschließen und konsistente Dumps
erzeugen. Ohne nachgewiesenen Snapshotmechanismus bleiben Änderungen an den zu
sichernden Dateien bis zum Ende des Streams gesperrt. Ein direkter 20-GB-Download
kann daher eine längere Nextcloud-Schreibpause verursachen; „direkt“ bedeutet
nicht automatisch „ohne Unterbrechung“. Andere Komponenten laufen weiter, sofern
sie nicht ausgewählt oder technisch notwendig betroffen sind.

Browserabbruch, Timeout, voller Datenträger des Empfängers und Stromausfall müssen
zu sicherem Jobabschluss beziehungsweise sauberem Wiederanlauf führen. Sperren
werden nach kontrolliertem Abbruch aufgehoben, Hilfsdateien entfernt. Ein abgebrochener
Stream ist keine erfolgreiche Sicherung. Die Software kann nicht garantieren,
dass ein Browserdownload tatsächlich dauerhaft auf einem externen Datenträger liegt.

### 17.3 Kleine lokal bereitgestellte Benutzerbackups

Nur nach konservativer Größenprüfung und Platzreservierung. Anfangs maximal
256 MiB je verschlüsseltem Archiv, höchstens 512 MiB insgesamt; Datenbankdumps
und Arbeitsdateien zählen zum Budget. Keine Umdeutung eines wegen großer Pads
oder Datenbanken zu großen Archivs in eine unvollständige Sicherung. Stattdessen
Direktstream oder bewusst kleinere Komponentenauswahl anbieten.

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

### 17.5 Wiederherstellung

Frischer unterstützter Debian-Server, zuerst eingeschränkter Einrichtungsmodus.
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

Vor öffentlicher Freigabe: abgelaufene Pads und Mailkontakte entfernen, abgelaufene
Peers sperren, alte laufende Jobs/Sitzungen verwerfen und Funktionstest durchführen.
Die aus einem alten Archiv stammenden Wiederherstellungscode-Prüfwerte nicht
automatisch reaktivieren: Ihr früherer Verbrauch lässt sich aus einer älteren
Sicherung nicht zuverlässig rekonstruieren. Neue Codes erst nach gültigem
Passwort-/TOTP-Nachweis ausgeben. Ein Restore ohne verfügbaren TOTP-Faktor ist
damit kein alternativer Anwendungs-Recoveryweg; diese Einschränkung vor Sicherung
und Wiederherstellung deutlich erklären. Der originale TOTP-Seed kann geschützt
wiederhergestellt werden; kein automatisches Entfernen der Faktorpflicht.
Ein Restore kann frühere noch nicht abgelaufene Inhalte oder zwischenzeitlich
widerrufene Konfiguration aus der Sicherung zurückbringen. Insbesondere nach
einem Sicherheitsvorfall müssen Peers, Aliasse, Kontakte und Geheimnisse vor
Freigabe geprüft beziehungsweise rotiert werden. Ein alter Snapshot darf keine
still erteilte neue Zugangsberechtigung sein.

Wiederhergestellte Fachkonfiguration zunächst in einem gesperrten Prüfzustand
anzeigen. Freigabe von VPN-Peers, Mailrouting und öffentlichen Daten erst nach
bewusster Bestätigung des wiederherstellenden Betreibers mit der nötigen starken
Authentifizierung. Datum und Sicherheitsstand der Sicherung dabei sichtbar nennen.

Backups haben Vorrang vor Live-Löschung, aber eine schon abgelaufene Livefrist
wird durch Restore nicht zurückgesetzt. Heruntergeladene Archive und Anbieter-
Snapshots liegen außerhalb der automatischen 48-Stunden-Löschung; das wird klar erklärt.

## 18. Updates und täglicher Betrieb

### 18.1 Zwei Updateklassen und Komponentenrahmen

FamilienWölkchen unterscheidet zwei Updateklassen mit getrennten Vertrauenswegen:

| Klasse | Umfang | Vertrauensweg | Zeitpunkt |
|---|---|---|---|
| U1 FamilienWölkchen | Installer, eigene Programme/Dienste, Adapter, Plugins, Integrationsapps, Konfigurationsvorlagen, Migrationen, Komponentenrahmen, vom Herausgeber gebündelte Fremdkomponenten | Herausgeber-SSHSIG nach Abschnitt 5.6 | Nur bei neuer signierter Freigabe |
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
  (etwa für Caddy oder Tor) nur mit fest zugeordnetem `signed-by`-Schlüssel aus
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
Quelle der Freigaben ist das festgelegte GitHub-Repository. Automatischer und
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

Ein U1-Update kann den Komponentenrahmen ändern. Ein neuer Rahmen wird erst nach
erfolgreicher Installation der zugehörigen Freigabe wirksam. Jeder Release
veröffentlicht seine getestete Installations-/Upgrade-Matrix.

### 18.3 U2: Debian- und externe Komponentenupdates

Debian-Updates aus trixie, trixie-updates und trixie-security sowie
Fremdupdates innerhalb des Komponentenrahmens werden im täglichen Wartungslauf
ohne Herausgeberfreigabe installiert. Sie werden vor Ausführung über die
Mechanismen des jeweiligen Upstreams authentifiziert (APT-Signaturkette,
Upstream-Signatur, Nextcloud-Integritätsprüfung). Eine fehlgeschlagene Prüfung
verhindert die Installation; es gibt keinen ungeprüften Ausweichweg.

Koordination statt eigener Updater: apt-daily, unattended-upgrades und native
App-Updater laufen nicht unkoordiniert, sondern werden vom Wartungsplan gesteuert,
damit keine Konflikte mit Backup, Restore oder Speicherschutz entstehen. Nextclouds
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

### 18.4 Ablauf ab 04:00 Uhr

Ein einzelner persistenter Wartungsplan in Europe/Berlin für U1 und U2. Keine
parallelen Paket-, Appupdate-, Restore-, Backup- oder widersprüchlichen
Speichereingriffe. Globale Sperre und nach Absturz wiederherstellbarer Jobstatus.
Verpassten Lauf zu einem sicheren Zeitpunkt nachholen; Sommerzeit darf keinen
doppelten Lauf erzeugen. Die Uhrzeit ist grafisch änderbar.

Reihenfolge:

1. Auf neue signierte U1-Freigabe prüfen und sie gegebenenfalls nach 18.2 vollständig
   verifizieren. Ein neuer Komponentenrahmen gilt erst nach erfolgreicher Installation.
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

Bei Fehler keine Erfolgsmeldung und kein Reboot mitten in einem defekten
Paket-/Migrationszustand. Nur wo nachgewiesen möglich den Checkpoint konsistent
zurücksetzen. Datenbankmigration und Code gemeinsam behandeln; ein bloßer
Nextcloud-Dateidowngrade ist kein Rückweg. Ist sichere Rückabwicklung nicht möglich,
betroffene Komponente geschlossen halten, konkrete Wiederherstellungshilfe anbieten
und andere Dienste soweit sicher weiterbetreiben.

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
| D3 kritisch | unter 3 GiB | Padbearbeitung geordnet sperren und bei weiterem Wachstum Etherpad geordnet stoppen; neue Mailannahme vor endgültiger Annahme temporär zurückweisen; bestehende Queue nach außen leeren, soweit sicher; Statistikpersistenz auf begrenzte Aggregate reduzieren |
| D4 Notbetrieb | unter 2 GiB oder bevor Datenbankkonsistenz gefährdet wird | Noch schreibende Datendienste und betroffene Datenbanken geordnet stoppen; Adminstatus, SSH, Firewall und möglichst VPN/DNS ohne neue Persistenz erhalten; kein direkter DNS-/Tor-Fallback |

Bei unerwartetem massivem Wachstum dürfen Stufen unmittelbar übersprungen werden.
Eine Komponente ohne weitere Schreibquelle muss nicht nur wegen ihres Namens
abgeschaltet werden. Die Prüfung folgt tatsächlichen Schreibquellen. Ein kleiner
fester ausschließlich für Betriebsmeldungen reservierter Bereich darf nicht für
Nutzdaten freigegeben werden. Inodenmangel und ENOSPC müssen denselben sicheren
Pfad auslösen, auch wenn der Bytewert noch groß aussieht.

Keine Löschung von Nextcloud-Dateien, nicht abgelaufenen Pads, angenommenen
Mails oder noch gültigen Backups zur bloßen Platzgewinnung. Sicher entbehrlich
sind verwaiste temporäre Uploads, bereits abgelaufene Archive, obsolete geprüfte
Installationsdownloads und nach aktiver Umschaltung nicht mehr benötigte alte
Filterartefakte. Backupfristen und letzte gültige Filter dürfen nicht versehentlich
als „Cache“ umgangen werden.

Rückkehr mit Hysterese: Schwelle einer weniger strengen Stufe plus 512 MiB muss
mindestens fünf Minuten stabil überschritten sein. Dienste dann einzeln prüfen
und freigeben. Nach D4 vor Wiederaufnahme Datenbank-/Dateisystemzustand und Jobs
prüfen; kein unkontrollierter gleichzeitiger Neustart aller Schreiber. Nach Reboot
zuerst gemessenen Schutzzustand herstellen und erst danach öffentliche Schreibzugriffe erlauben.

## 20. Ressourcenprofil und konkrete Referenzprüfung

### 20.1 Planungsbudgets

Die folgenden Werte sind Arbeitsbudgets, keine Messwerte und keine Behauptung
bestimmter Upstream-Mindestwerte. S0 muss sie korrigieren, bevor das Profil als
unterstützt gilt. MemoryHigh ist die erste Druckgrenze, MemoryMax die letzte
Begrenzung; die Summe individueller Maximalwerte ist kein Nachweis eines passenden Gesamtsystems.

| Bereich | Angestrebter Arbeitsspeicher im normalen Referenzbetrieb |
|---|---|
| Betriebssystem, Kernel und Reserve | mindestens 384 MiB Gesamtreserve einplanen |
| Nextcloud/PHP und lokaler Webserver | ungefähr 384 MiB bei begrenzter Workerzahl |
| Nextcloud-Datenbank/Cache | ungefähr 192 MiB |
| Etherpad | ungefähr 192 MiB |
| DNS/Filter gemeinsam | ungefähr 256 MiB; tatsächliche sieben Listen messen |
| Tor | ungefähr 96 MiB |
| Mailtransport und Relayadapter | ungefähr 128 MiB |
| Eigene Verwaltung, Schutzschichten und TLS | ungefähr 160 MiB |

Nicht alle genannten Zielwerte sind beliebig gleichzeitig ausschöpfbar. Gesamt-
RSS, geteilter Cache und Kernelverbrauch sind zusammen zu messen. Anfangs begrenzte
PHP-Worker, ein Mailworker und begrenzte Hash-/Download-/Bereinigungsparallelität.
Keine Compiler, Node-Paketinstallation oder großen Builds im Produktivbetrieb.
Wartung darf im akzeptierten Fenster Schreiber vorübergehend pausieren, um
Speicherpeaks zu vermeiden, muss diese Pausen aber zeigen und sauber auflösen.

Um das 2-GB-Ziel zu halten, werden in S0 und S9 in dieser Reihenfolge Sparmaßnahmen
gemessen und angewendet, ohne Sicherheitsregeln zu lockern:

1. PHP-FPM für Nextcloud mit wenigen Workern und begrenztem Opcache/APCu.
2. MariaDB mit kleinen Puffern, abgestimmt auf drei Nutzer.
3. DNS-Filterlisten dedupliziert und speichersparend gehalten; reicht das nicht,
   kleinere Varianten derselben Listen als Standard dokumentiert vorschlagen.
4. Etherpad (Node.js) und Tor mit festen Speichergrenzen.
5. Begrenzter zram-Bereich nach Abschnitt 8.2.

Der Messbericht nennt den RAM-Bedarf des vollständigen Profils und die Ersparnis
je abwählbarer Komponente (Abschnitt 3.3.1). Reicht das vollständige Profil trotz
aller Maßnahmen nicht für 2 GB, wird das offen dokumentiert, 4 GB für das
vollständige Profil empfohlen und die auf 2 GB unterstützte Auswahl benannt.

Plattenplanung erfasst tatsächlichen OS-/Codebedarf, ungefähr 20 GB Nutzdateien,
alle Komponentenbudgets, temporäre Transaktionskopien, alte/neue Releaseartefakte,
Wartungscheckpoint und mindestens 4 GiB Reserve. Nicht mit vermuteter starker
Kompression von Bildern oder Videos rechnen. Die 40-GB-Eignung ist mit schwer
komprimierbaren Testdaten nachzuweisen. Keine lokale Vollkopie dieser Nutzdaten.

### 20.2 Referenzlast und Zielwerte

Saubere VM mit einer vCPU, ungefähr 2 GB RAM, 40-GB-Datenträger, Debian 13 amd64,
beim Referenzanbieter Hetzner; je ein Durchlauf mit IPv4/IPv6 und nur mit IPv4.
Mindestens ein Installations- und Funktionsdurchlauf auf einem zweiten Anbieter
oder einer generischen KVM-VM weist die Anbieterunabhängigkeit nach. Versionen, tatsächlich nutzbarer RAM/Platte und Netzwerkbedingungen
im Testbericht festhalten. Drei Konten und ungefähr 20 GB synthetische Dateien,
alle Standardlisten sowie alle aktivierten Dienste einschließlich Tor und Mail.

Mindestens prüfen:

- Gleichzeitiges Schreiben dreier Etherpad-Editoren und ein Nextcloud-Sync mit
  mehreren kleinen sowie einer großen Datei; parallel Verwaltungsaufrufe.
- Zwei VPN-Peers, einer normal und einer Tor, mit kontrollierten Testzielen;
  mindestens 20 lokale DNS-Anfragen pro Sekunde im Lastfenster.
- Mindestens fünf synthetische Mails inklusive Antwortweg und zeitweisem TLS-
  Ausfall einer kontrollierten Zielgegenstelle.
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

Wenn diese Ziele nicht erfüllt sind, nennt der Bericht Engpass, Messwerte und
mögliche Abhilfe. Mehr RAM/Platte darf als notwendige Empfehlung erscheinen;
2-GB-Unterstützung darf nicht ohne Nachweis beworben werden. Keine heimliche
Reduktion des Funktionsumfangs oder der vorgeschriebenen Sicherheitsregeln.

## 21. Datenmodell und interne Schnittstellen

### 21.1 Getrennte logische Datenspeicher

Eigene Tabellen benötigen stabile IDs, Fremdschlüssel, Transaktionen, versionierte
Migrationen und begrenzte Indizes. Dateipfade sind keine frei wählbaren Primärschlüssel.

| Speicher | Mindestobjekte/Felder |
|---|---|
| Je Verwaltung separat | credential(id, password_hash, must_change, totp_secret_protected, last_accepted_step, credential_version), recovery_code(credential_id, verifier, consumed_at), schema_version |
| Betrieb | setting, job(id, kind, component, state, progress, safe_error_code, timestamps), event(code, component, severity, first_seen, last_seen, count, resolved), metric_minute, reputation_result, backup_manifest, release_state(installed_version, installed_manifest_sha256, highest_authenticated_version, highest_manifest_sha256), rootgeschützter Release-Public-Key und Fingerprint |
| Mail | domain(id, name, is_primary, accepting, verified, target_protected, target_verified, created_at, status), alias(id, domain_id, localpart, blocked, created_at, last_incoming, forwarded_count, reply_count), contact(alias_id, token_verifier, original_address_protected, expires_at), kurze Zustelljobs |
| VPN | peer(id, name, public_key, tunnel_addresses, mode, created_at, expires_at, revoked_at, last_handshake), traffic_hour(peer_id, hour_utc, rx_bytes, tx_bytes, quality), dns_bucket, filter_source, resolver |
| Etherpadintegration | pad_meta(pad_id, last_edit_at, expires_at), pad_month_count(pad_id, berlin_month, count); eigentliche Inhalte/Revisionen im unterstützten Etherpad-Backend |

Keine persistenten Tabellen für Sessions, Rate-Limits mit öffentlichen IPs,
Client-Endpointverläufe, einzelne DNS-Abfragen oder einzelne Webaufrufe. Keine
automatische Aufnahme von Framework-Requestobjekten in Ereignisse. Eigene SQLite-
WAL-/Tempdateien zählen zum jeweiligen Budget und zum Datenschutztest.

### 21.2 API-Vertrag eigener Oberflächen

Geplante versionierte APIs /api/v1; dieselbe Ursprungshostprüfung und getrennte
Authentifizierung wie die Oberfläche. Für Mutationen JSON-Schema, Bodylimits,
CSRF und objektbezogene Autorisierung. Liste/Detail jeweils paginiert mit festen
Maximalgrößen. Keine uneingeschränkten SQL-, Dateisystem- oder Shell-APIs.

| Host | Lesende Funktionen | Zustandsänderungen |
|---|---|---|
| admin | status, metrics, components, events, jobs, backup manifests, reputation | selftest job, update job, backup job, restore job, sichere Produktsettings |
| mail | domains, DNS-Prüfstatus, aliases, aggregate statistics | Domain hinzufügen/verifizieren/entfernen (Hauptdomain nicht entfernbar), Annahme aktivieren/deaktivieren, Ziel bestätigen/wechseln, Alias sperren/entsperren, DNS-Prüfung anfordern |
| vpn | peers, traffic, DNS totals, lists/resolvers, Anleitungen | Peer anlegen/widerrufen/befristen/Modus wechseln, Listen/Resolver ändern, kontrolliert aktualisieren |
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

## 22. Entwicklungsstufen und Abnahmekriterien

Die Stufen S0 bis S9 führen zur vollständigen ersten Softwarefreigabe v0.1.
Jede Stufe liefert ihren implementierten Umfang, eine konsistente SPEC.md,
betroffene Dokumentation und reproduzierbare Testnachweise. Teilstände sind als
solche gekennzeichnet. S0 enthält isolierte Machbarkeitsprüfungen. Öffentliche
Produktfreigabe erst nach Gesamtprüfung; keine abweichenden Versionsnummern für
die Arbeitspakete vergeben.

### 22.1 Arbeitsweise je Stufe

Vor jeder Umsetzung die vollständige SPEC.md, geltende Repository-Anweisungen und
den Implementierungsstand lesen. Upstream-Versionen, Sicherheitsmeldungen und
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
   PROMPT.md und README.md werden nach jeder Änderung nach Abschnitt 24.1 auf die
   aktuelle Fassung gebracht. Bei Widerspruch zwischen PROMPT.md und SPEC.md gilt SPEC.md.
6. Kleine nachvollziehbare Commits erstellen; bestandene Prüfungen, offene
   Anforderungen und nächste Stufe konkret benennen.

Routineentscheidungen innerhalb dieser Vorgaben trifft der Entwickleragent selbst.
Nur bei fehlenden unverzichtbaren Eingaben oder einer notwendigen
Produktentscheidung fragt er gezielt beim Herausgeber nach.

### 22.2 Stufen

| Stufe | Abgegrenztes Ergebnis | Eintritt/Abnahme |
|---|---|---|
| S0 – Machbarkeit und Freigabematrix | Konkrete Upstream-Versionen/Lizenzen, Gesamtlizenz und Lizenzpflichten je ausgeliefertem Programm; Sicherheits-/Datenplan; geprüfte SSHSIG-Freigabe, Komponentenrahmen und Bezugsweg je externer Komponente, Versionsparser und Releasewerkzeuge; Hooks, Speicherverfahren und Ressourcenmessung | Nachweise für SSHSIG-Prüfung, Komponentenrahmen und Upstream-Authentifizierung je Bezugsweg, große vX.Y-Werte, Nextcloud-Erstwechsel/Passwortspeicherung, DNS-Zähler ohne Querylogs, Tor-DNS, Mail-Zustellstatus, sieben Listen und hartes Plattenbudget |
| S1 – Sicherer Basishost | Verbindliche Vorprüfung, Installer, SSH, Firewall, HTTPS, Dienstkonten, Broker, Rohlogvermeidung und Autostart | Falsches DNS, gesperrter Port 25, fehlende Werkzeuge/Ressourcen und nicht prüfbare öffentliche Pfade verursachen Abbruch vor dauerhaften Änderungen; erfolgreiche Installation, Wiederholung, Sandbox-Negativtests und Reboot |
| S2 – Eigene Verwaltung | Drei getrennte Anmeldedomänen, Erstwechsel, TOTP/Codes, sichere Sitzungen, Dark-Mode-Grundoberfläche, Startseite und typisierte Ereignisse | Parallele Codeverwendung, Sitzungs-/CSRF-/Objektrechte und Sperrzustände geprüft; keine zweite Oberfläche umgeht den Faktor einer anderen |
| S3 – Betrieb und Sicherungsgrundlage | Jobengine, Speicherautomat, Metriken, Selbsttests, tägliche Updatepipeline für signierte U1- und rahmengebundene U2-Updates, kleine Backups und Restoregrundlage | SSH-Signatur-/Hash-/Versionsfehler blockieren U1, Upstream-Signatur-/Quellen-/Rahmenfehler blockieren U2; ENOSPC-, Inoden-, Update-, Reboot- und Backupabbrüche; kleiner frischer Restore |
| S4 – Nextcloud | Konten, Notes, Erstwechsel, TOTP-Pflicht, Freigaberegeln, Föderation aus, keine reversible Passwortkopie/Client-IP-Daten, Papierkorb aus, harte Speichergrenze | Web und WebDAV/API bis Erstwechsel und TOTP-Einrichtung gesperrt; Freigabe- und Föderationsregeln auch per API durchgesetzt; 20-GB-Dateiprofil, parallele Uploads und kleine freie Reserve getestet; komponentenspezifischer Backup-/Updateadapter |
| S5 – Etherpad | Öffentlicher Editor und Startseite, Erklärungstext, Fristplugin, Zähler, Limits | Gleichzeitige Bearbeitung; Monats-/Sommerzeit-/Ablauftests; abgelaufene offene Pads gesperrt; vollständige Revisionenbereinigung und Backupintegration |
| S6 – WireGuard und DNS | Geräte, Schlüssel, Ablauf/Widerruf, voller Dual-Stack-Tunnel, Blocklisten/DoH/Cache, Statistik und Anleitungen | Kein offener Resolver; Spoofing/Peerzugriff gesperrt; Listenfehler behalten Altstand; DNS-Fallback und Statistikformeln; Datenhaltung/Restart/Ablauf geprüft |
| S7 – Tor-Modus | Isolierter per-Peer-Torpfad mit geschlossenem Fehlerverhalten | Paketbeobachtung beweist keine direkten Nutzdaten-/DNS-/IPv6-Wege bei allen Ausfall- und Umschalttests; normale Peers bleiben funktionsfähig |
| S8 – Mail-Relay | Verifizierte Domains/Ziele, Catchall, Antwortzuordnung, Sperren, Summen, TLS und Queuegrenzen | Kontrollierte Gegenstellen und echter bestätigter Zielanbieter; keine Spoof-/Open-Relay-Wege; 90-Tage-Ablauf, gemischte Empfänger, Queue-/TLS-Fehler, richtige Zählung und Restoreadapter |
| S9 – Gesamtprodukt v0.1 | Vollständiger Backup-/Restoreweg, Installer mit zwingender Vorprüfung, sämtliche U1- und U2-Updatewege, Last-/Ausfallabnahme und kopierbarer Veröffentlichungsablauf | Frischer Restore, echter signierter Gesamtupdatepfad, 24-Stunden-Referenzlast auf 1 vCPU/2 GB/40 GB; alle Muss-Tests, Dokumentation und geprüfte Signier-/GitHub-Befehle für v0.1 vollständig |

## 23. Verbindlicher Testkatalog

| ID | Test und erwartetes Verhalten |
|---|---|
| T01 | Alle Hostnamen mit gültigem TLS, Port 80 geschlossen, fremde Hostheader abgewiesen, Zertifikatserneuerung über vorgesehenen Challengepfad; keine unverschlüsselten internen Netzwerkwege außerhalb der erlaubten Grenzen |
| T02 | Passwort-SSH und Keyboard-interactive abgewiesen, bekannter Key funktioniert; Firewall-/SSH-Änderungsabbruch erzeugt keinen Lockout oder Passwortfallback |
| T03 | Je Komponente Crash/Stop/RAM-Limit auslösen; andere Fachkomponenten bleiben erreichbar; Reboot stellt sichere Abhängigkeiten wieder her |
| T04 | Initialkennwort nur einmal ausgegeben, Wiederholungsinstallation rotiert nichts; Erstwechsel und 20-Zeichen-Prüfung auch per API/WebDAV; keine wiederherstellbare Anmeldepasswortkopie |
| T05 | TOTP-Einrichtung abgebrochen/bestätigt; Replay, Zeitfenster, konkurrierender Verbrauch desselben Wiederherstellungscodes und Ersetzung aller Codes; keine Passwort-only-Verwaltung nach Faktorentfernung |
| T06 | Eindeutige synthetische IPv4/IPv6-, User-Agent-, Query-/Secret-Marker bei Erfolg, Fehler, Proxyabbruch, Mail und SSH einspeisen; nach Flush/Reboot alle persistenten DBs, WAL, Logs, Tempfiles und Backups auf verbotene betriebliche Speicherung prüfen; Nutzinhalte und erlaubte SMTP-Queue separat klassifizieren |
| T07 | CSRF, Cross-Origin, Hostheader, IDOR, SSRF/Redirect/Rebinding, Path-/Archiv-/Symlink-Traversal, Shellmetazeichen, falsche Typen, übergroße Bodies und fremde Socket-UID prüfen; keine fremde Komponente oder Rootoperation erreichbar |
| T08 | U1-Updates sowie Debian- und Nextcloud-Updates (U2) jeweils mit vollständigem Erfolg, ungültiger Herausgeber- bzw. Upstream-Signatur, sehr alter, aber gültiger Freigabe (wird installiert), Paket aus nicht erlaubter Quelle, Hauptversion außerhalb des Komponentenrahmens, unterbrochenem Download, fehlendem Platz, kaputter Migration und Reboot prüfen; kein behaupteter Checkpoint ohne sicheren Rückweg |
| T09 | Alle Speicherstufen, schnelle parallele Uploads, Inodenmangel, Queue-/DB-WAL-Spitzen und Wiederanlauf prüfen; Nextcloud verbraucht nie die 4-GiB-Reserve durch eigene angenommene Writes |
| T10 | hausmeister/Notes, sichere Erstanmeldung, Mindestlänge, deaktivierter Papierkorb und Versionen; Löschung verschwindet live, keine liegengebliebenen Uploadreste oder unbemerkten IP-Versuchstabellen |
| T11 | Pad direkt neu öffnen, gemeinsam ändern, nur lesen, Ablauf mit Monatsende/Schaltjahr/Sommerzeit, gleichzeitig schreiben/löschen und Reboot; alle Inhalte/Revisionen entfernt, Frist nicht durch Lesen verlängert |
| T12 | Monatswechsel, Nullwerte, Ranggleichstand und gelöschte Pads; korrekte Topliste ohne Besucherkennungen und ohne Links zu gelöschten Inhalten |
| T13 | Clientkonfiguration/QR, IPv4/IPv6 sowie Server ohne IPv6 (IPv6 im Tunnel geschlossen gesperrt), Peeradressspoofing, Peer-zu-Peer, private Hostnetze, sofortiger Widerruf/Ablauf einschließlich bestehender Verbindungen und Zählerreset prüfen |
| T14 | Alle Listenformate, unverfügbare/leere/manipulierte/zu große Quelle, atomarer Wechsel, DoH-Zertifikat-/Bootstrap-/Primär-/Fallbackfehler, Cachegültigkeit und alle Statistiknenner; kein persistenter Querylog |
| T15 | Tor stoppen, Boot/reload/Moduswechsel/Conntrack/TCP/UDP/IPv6/DNS-Fehler verursachen; äußere Beobachtung zeigt keine direkten Tor-Peer-Nutzdaten; direkter DoH-Hostfallback ausgeschlossen |
| T16 | Bekannte Torrent-Testmuster werden begrenzt; legitime kontrollierte Verbindungen bleiben nutzbar; Umgehungsgrenzen sind dokumentiert statt als bestandene Vollsperre bezeichnet |
| T17 | Domain/TXT/Zielbestätigung, Catchall-Neuanlage, Aliasstatistik und gemischte gesperrte/erlaubte Empfänger; keine Mail an unbestätigtes fremdes Ziel, keine Sperr-Bounces; Hauptdomain nach Installation automatisch vorhanden, ohne Zielbestätigung/MX inaktiv, MX auf fremden Server erkannt, nicht entfernbar, deaktivierte Annahme lehnt ab, postmaster@/abuse@ immer zugestellt, interne Adressen unter mail.HAUPTDOMAIN kollidieren nicht mit Catchall |
| T18 | Normaler Antwortweg plus falsches Zielpostfach, gefälschter From/Authentication-Results, erratener/abgelaufener Token, Aliaswechsel/Sperre und Schleife; keine private Routingadresse in den umgeschriebenen Identitätsheadern |
| T19 | Eingehend DATA vor TLS und ausgehend unverschlüsseltes Ziel blockiert; verzögerte/abgebrochene finale SMTP-Bestätigung, Queuegrenze und 48-Stunden-Ablauf geprüft; Erfolgssummen nicht bei jedem Retry erhöht |
| T20 | Kleine Sicherung läuft exakt ab; Fullstream von ungefähr 20 GB mit konstantem RAM-/Diskbudget; Abbruch/Timeout hebt Schreibsperren sicher auf; Entschlüsselung und Integritätsprüfung mit gesichertem Eigentümerschlüssel |
| T21 | Frischer Restore aller Komponenten und bewusster Teilrestore; falscher Schlüssel, falsche Version, Archivbombe und Traversal zurückgewiesen; abgelaufene Daten/Peers nie öffentlich; nach Vorfall keine stille alte Berechtigung; Backup einer Instanz mit altem Release-Schlüssel lässt sich auf einer Neuinstallation mit neuem Schlüssel wiederherstellen, ohne dass der alte Schlüssel übernommen wird |
| T22 | Browsernetzprüfung lädt ausschließlich eigene Assets; deutsche Texte/Datum/Berlin, responsive dunkle Oberfläche, Tastaturbedienung, ausreichender Kontrast und verständliche Farben/Zahlen |
| T23 | CPU-/RAM-Gewichtung, fehlende Messtage, aktuelle Platte und 90-Tage-Ereignisdeduplizierung einschließlich vieler Wiederholungen; keine erfundene historische Abdeckung |
| T24 | Listentreffer, echter Nichttreffer, Timeout, Zugangs-/Lizenz-/Resolverfehler getrennt; unerreichbare Quelle ergibt niemals grüne Entwarnung |
| T25 | Frische README-Installation ohne Insiderwissen; alle Optionen und Abhängigkeiten nachvollziehbar; ausführbare Dokumentationsbeispiele enthalten keine echten Secrets; erster README-Teil ohne Fachbegriffe verständlich; SPEC.md, PROMPT.md und README.md entsprechen dem Release und enthalten nach Abschnitt 24.1 keine überholten oder als Verlauf nachgezeichneten Aussagen |
| T26 | Vollprofil mit drei Konten/20 GB, sieben Listen, Mail/VPN/Tor und definierter Parallel-/Spitzenlast; Messbericht enthält Istwerte und begründete Unterstützung oder tatsächliche Blockade; zusätzlich RAM-Messung je Abwahl von Etherpad, DNS-Filterlisten und Tor-Modus; Ab- und Wiederanwahl jeder wählbaren Komponente ohne Datenverlust, Tor-Peers bleiben bei abgewähltem Tor gesperrt |
| T27 | Gültige Herausgeber-SSHSIG akzeptieren; fehlende/fremde/manipulierte Signatur, falschen Namespace/Prinzipal, ausgetauschtes Artefakt, Schlüsselersatz vom Download, Rückstufung und Replay einer älteren Version ablehnen; alte gültige Freigabe ohne Ablaufprüfung akzeptieren und Altershinweis anzeigen; Signatur eines anderen Ed25519-Schlüssels mit Kommentar `diplomendstadium` ablehnen; signiertes Update, das einen zusätzlichen oder anderen Release-Schlüssel einführen will, ablehnen; Build-/Testabbruch bei abweichender Schlüsselkonstante; Manipulation am GitHub-Repository (geänderte Dateien, neue Quelle, fremder Upstream-Schlüssel im Repository statt im signierten Rahmen) führt zu keiner Installation; vor Ablehnung keine dauerhaften Änderungen |
| T28 | v0.1 als erste Freigabe; numerische Reihenfolge v0.9/v0.10, v2.39/v2.100 und v2.999/v10.0 sowie Komponenten weit oberhalb 64 Bit korrekt; führende Nullen, dritte Komponente, Suffixe und gleiche Version mit anderem Manifest zurückweisen |
| T29 | Für jede zwingende Vorprüfung einen Fehler injizieren: insbesondere Haupt-/Subdomain, falsches AAAA, Port 25 eingehend/ausgehend und fehlender externer Nachweis; sofortiger Abbruch mit Exitcode, präziser Hilfe und ohne produktive Pakete/Konten/Firewalländerungen; bereinigte Wiederholung besteht; Container-vServer und fehlendes WireGuard-Modul führen zum Abbruch; Server ohne IPv6 mit verbliebenem AAAA-Eintrag bricht ab, ohne AAAA besteht; fehlender oder falscher PTR erzeugt nur Warnung und dauerhaften Panelhinweis, der nach Korrektur verschwindet |
| T30 | Vorbereitete Befehle erzeugen in isolierter Prüfumgebung exakt die versionierten Artefakte, verifizierbare SSHSIG-Datei und passenden signierten Tag; GitHub-Draft enthält die gebundenen Dateien unverändert; private Schlüssel werden nicht hochgeladen; der Veröffentlichungsablauf stoppt bei fehlender Prüfung und Instanzen lehnen ungültige Freigaben ab |
| T31 | Erstinstallation, Restore sowie manuelles und automatisches U1-/U2-Update im Terminal verfolgen: Animation bewegt sich auch bei langen Schritten ohne Teilfortschritt, Balken und Prozentwert laufen nie rückwärts, verstrichene Zeit stimmt, Restzeit ist gekennzeichnet oder als unbekannt ausgewiesen; künstlich angehaltener Job lässt die Animation stehen und erzeugt den Hinweis ohne Rückmeldung, verlangsamter Schritt den Hinweis „dauert länger als erwartet“; schmales Terminal, ASCII-Fallback und nichtinteraktiver Aufruf mit strukturierten Ereignissen; keine Geheimnisse in der Ausgabe, Fehlerhilfe bleibt lesbar |
| T32 | Nextcloud-Konto ohne TOTP kommt nach Erstwechsel nur zur TOTP-Einrichtung, WebDAV/API mit Kontopasswort allein abgewiesen, Login-Flow mit App-Passwort funktioniert; Backup-Codes, Faktorreset durch hausmeister mit Sitzungs-/App-Passwort-Widerruf und erzwungener Neueinrichtung; Linkfreigabe ohne Passwort, ohne Ablauf oder mit Ablauf nach mehr als 14 Tagen über Web und OCS-API abgelehnt, auch beim nachträglichen Ändern; Upload- und E-Mail-Links gleich behandelt; abgelaufener Link unbenutzbar; föderiertes Teilen eingehend/ausgehend und Lookup-Server-Kontakt ausgeschlossen; Selbsttest meldet manuell abgeschwächte Einstellung; Restore entfernt regelwidrige Links; Encryption- und E2E-App nicht aktiv |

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
Abschnitt 5.6 und dessen unabhängigen Abgleich, die Signaturprüfung des Installers
vor seiner Ausführung, Optionen, ersten Login, TOTP, täglichen Betrieb,
Signaturstatus, Sicherung und Restore. Alle Optionen, Defaults und Auswirkungen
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
veröffentlicht. Die erste fertige Softwarefreigabe heißt v0.1.

Die Hardwareunterstützung, einzelne Sicherheitsnachweise und rechtliche
Betreiberpflichten sind getrennte Fragen. Kein automatisches Sicherheits- oder
Rechtskonformitätssiegel. Ein prüfbarer Zustand ist keine Garantie allgemeiner
Angriffsfreiheit. Grenzen von SMTP-TLS, Torrent-Erkennung, fremdem DoH, Tor-UDP
und externen Kopien in einfacher Sprache erklären.

### 24.1 SPEC.md, PROMPT.md und README.md zeigen ausschließlich die aktuelle Fassung

Nach jeder Änderung an Produktplan oder Softwarestand – jeder Stufe, jedem Update,
jeder Freigabe und jeder Planänderung durch den Herausgeber – werden SPEC.md,
PROMPT.md und README.md im selben Arbeitsschritt aktualisiert, spätestens vor dem
Commit, der die Änderung enthält. Danach beschreiben alle drei Dateien vollständig
und ausschließlich den aktuellen Stand; Kopfangaben zu Stand und
Implementierungsstatus werden mit angepasst. README.md folgt dabei dem
zweiteiligen Aufbau aus Abschnitt 24.

Überholte Aussagen werden entfernt oder durch die geltende Regel ersetzt, nicht
nachgezeichnet. In SPEC.md, PROMPT.md und README.md stehen daher keine Änderungslisten,
Versionsvergleiche, durchgestrichenen oder als „alt“ markierten Passagen und keine
Formulierungen wie „früher“, „neu“, „nicht mehr“ oder „geändert gegenüber“, sofern
sie sich auf frühere Fassungen dieser Dokumente oder des Plans beziehen. Die
Entwicklungsgeschichte liegt allein in der Git-Versionsgeschichte, den
Commit-Nachrichten und den Releaseinformationen.

Kein Verlauf in diesem Sinne ist aktuelles Produktverhalten, das ältere Zustände
betrifft, etwa Upgradepfade, Rückstufungsschutz oder die Wiederherstellung älterer
Backups. Solche Regeln bleiben als geltende Anforderungen beschrieben.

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
| Posteo (Referenz-Zielanbieter) | Offizielle Posteo-Hilfeseiten zu Absenderadressen, DKIM und TLS; konkrete Seiten und Zugriffsdatum in S8 festhalten |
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
| Erstwechselgrenze | https://github.com/nextcloud/password_policy/issues/14 – Passwortpolitik nicht mit vorhandenem Erstwechselmechanismus gleichsetzen |
| Papierkorb/Versionen | https://docs.nextcloud.com/server/stable/admin_manual/configuration_files/trashbin_configuration.html und https://docs.nextcloud.com/server/stable/admin_manual/configuration_files/file_versioning.html – disabled kann Aufbewahrungsablauf deaktivieren statt Funktion abschalten |
| Etherpad | https://docs.etherpad.org/api/http_api.html und https://docs.etherpad.org/api/hooks_server-side.html – versionierte API, Authentifizierung und echte Bearbeitungshooks |
| WireGuard | https://www.wireguard.com/quickstart/ – Schlüssel, Peerbetrieb und Keepalives |
| Tor | https://spec.torproject.org/socks-extensions.html – TCP, DNS und nicht unterstütztes UDP ASSOCIATE |
| DNS-Grundlage | https://github.com/AdguardTeam/dnsproxy und https://github.com/AdguardTeam/urlfilter – vorhandene Proxy-/Filterbibliotheken und deren Lizenzen |
| DNS-Provider | https://adguard-dns.io/en/public-dns.html und https://docs.quad9.net/services/ – konkrete verschlüsselte Endpunkte |
| SMTP-TLS | https://www.rfc-editor.org/rfc/rfc3207.html und https://www.rfc-editor.org/rfc/rfc8689.html – STARTTLS und erzwungene Transportverschlüsselung |
| Mailweiterleitung | https://www.rfc-editor.org/rfc/rfc7960.html – Authentifizierungs-/DMARC-Grenzen indirekter Mailflüsse |
| Bestehender Alias-Stack | https://github.com/simple-login/app – Alternative prüfen statt eigene SMTP-/Kryptofunktionen entwickeln |
| Caddy-Zertifikate | https://caddyserver.com/docs/automatic-https – Challengepfade und standardmäßige HTTP-Weiterleitung |
| Passwortschutz | https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html – etablierte Passwortprüfverfahren und Parameteruntergrenzen |
| TOTP | https://www.rfc-editor.org/rfc/rfc6238.html – interoperabler Standard |
| Sicherungsverschlüsselung | https://github.com/FiloSottile/age – etabliertes Archivverschlüsselungsformat und Bibliothek |
| Ressourcenbegrenzung | https://manpages.debian.org/trixie/systemd/systemd.resource-control.5.en.html – MemoryHigh/MemoryMax und cgroups |
| Liste L4 | https://github.com/chadmayfield/my-pihole-blocklists – seit 2021 archivierte Quelle, nicht als aktuell gepflegt ausgeben |
| Listenrechte | https://github.com/StevenBlack/hosts, https://github.com/hagezi/dns-blocklists, https://adaway.org/hosts.txt, https://github.com/sjhgvr/oisd/blob/main/LICENSE und https://github.com/blocklistproject/Lists – Herkunft und jeweilige Datenlizenzen |

## 26. Releasevorbereitung, SSH-Signierung und Veröffentlichung

### 26.1 Werkzeugvertrag und Verantwortung

Der Entwickleragent bereitet nach jedem releasefähigen Stand die konkreten
passenden Befehle für den Herausgeber vor. Für die erste Software ist dies v0.1;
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
Private-Key oder Passphrase an und behauptet keine Signierung oder Veröffentlichung,
die der Herausgeber nicht selbst durchgeführt hat.

`tools/release` ist ein zu implementierendes lokales Entwicklerwerkzeug. Es ist
kein Programm auf dem Produktiv-vServer. Es muss mindestens die Unterbefehle
`prepare`, `verify` und `verify-published` liefern. `prepare` verlangt einen
sauberen Repositoryzustand, eine zulässige noch nicht veröffentlichte Version,
einen konkreten geprüften Commit und einen öffentlichen Signierschlüssel, dessen
Typ und Schlüsselbytes exakt dem Release-Schlüssel aus Abschnitt 5.6 entsprechen;
bei Abweichung bricht es ab.
Es erstellt ohne automatische Signierung die getesteten Dateien und das endgültige
Manifest. Bereits veröffentlichte Versionen oder vorhandene widersprüchliche
Artefakte werden nicht überschrieben.

`prepare` erzeugt außerdem ausschließlich für lokale Prüfungen
`allowed_signers.release` für Prinzipal/Namespace familienwoelkchen-release und
`allowed_signers.git` mit dem konfigurierten Git-Tagger-Prinzipal und Namespace git.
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

Diese Bash-Vorlage beschreibt den verbindlichen Ablauf des zu implementierenden
Releasewerkzeugs. Sie wird vom Agenten je konkreter Version mit tatsächlichen
Dateipfaden und dem getesteten Commit vorbereitet. Ausführung erfolgt lokal auf
dem Signierrechner mit vorhandenen Werkzeugen, bestandenem Build/Test und bereits
eingerichtetem GitHub-Schreibzugang. Sie erzeugt keine neuen Signierschlüssel.

```bash
set -euo pipefail

FW_VERSION='v0.1'
FW_SIGNING_KEY='/ABSOLUTER/PFAD/ZUM/SSH-SIGNIERSCHLUESSEL'
FW_SIGNING_PUBLIC_KEY="${FW_SIGNING_KEY}.pub"
FW_RELEASE_DIR="dist/${FW_VERSION}"
FW_SOURCE_COMMIT="$(git rev-parse --verify HEAD)"
FW_GIT_SIGNER_IDENTITY="$(git config --get user.email)"
FW_EXPECTED_FINGERPRINT='SHA256:mzHq6epzcWtE9VQ/PkTDnvyLFMMGCJrnWschteKKcRk'

ssh-keygen -l -E sha256 -f "$FW_SIGNING_PUBLIC_KEY"
test "$(ssh-keygen -l -E sha256 -f "$FW_SIGNING_PUBLIC_KEY" | awk '{print $2}')" \
  = "$FW_EXPECTED_FINGERPRINT"

tools/release prepare \
  --version "$FW_VERSION" \
  --commit "$FW_SOURCE_COMMIT" \
  --signing-public-key "$FW_SIGNING_PUBLIC_KEY" \
  --git-signer-identity "$FW_GIT_SIGNER_IDENTITY" \
  --output "$FW_RELEASE_DIR"

ssh-keygen -Y sign \
  -f "$FW_SIGNING_KEY" \
  -n familienwoelkchen-release \
  "$FW_RELEASE_DIR/release.json"

ssh-keygen -Y verify \
  -f "$FW_RELEASE_DIR/allowed_signers.release" \
  -I familienwoelkchen-release \
  -n familienwoelkchen-release \
  -s "$FW_RELEASE_DIR/release.json.sig" \
  < "$FW_RELEASE_DIR/release.json"

tools/release verify \
  --manifest "$FW_RELEASE_DIR/release.json" \
  --signature "$FW_RELEASE_DIR/release.json.sig" \
  --allowed-signers "$FW_RELEASE_DIR/allowed_signers.release" \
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
  "$FW_RELEASE_DIR/familienwoelkchen-${FW_VERSION}-linux-amd64.tar.zst" \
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
```

Der SHA in der tatsächlich vorbereiteten Befehlsfolge muss der zuvor geprüfte
Commit sein; kein unbemerkter Wechsel durch neue Arbeitsbaumänderungen.
`--verify-tag` im GitHub-Aufruf prüft das Vorhandensein des Tags. Die kryptografische
Tagprüfung erfolgt separat mit `git tag -v`; die für Instanzen maßgebliche
Artefaktauthentifizierung bleibt die lokale SSHSIG-Prüfung des Manifests.

Die vorbereitete Assetliste besteht aus Manifest, Signatur und genau den im
Manifest gehashten Nutzlastdateien. Zusätzliche
Architekturen oder notwendige Migrationsartefakte benötigen ihre konkreten
verifizierten Dateinamen. Keine Wildcards, die Private-Keys, Hilfsdateien oder
ungebundene Dateien hochladen. Der Public-Key wird nicht als austauschbarer
Update-Vertrauensanker aus den Release-Assets übernommen.

### 26.3 Abschlussprüfung und Wiederholung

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
