# Arbeitsauftrag für einen KI-Entwicklungsagenten: FamilienWölkchen

Geplante erste Softwareversion: **v0.1**. Stand: 28. November 2026.
Verbindliche Produktbeschreibung: [SPEC.md](SPEC.md).
Zielrepository: <https://github.com/diplomendstadium/FamilienWoelkchen>.

## 1. Auftrag und Arbeitsgrundlage

Entwickle FamilienWölkchen gemäß SPEC.md: eine einfach bedienbare, datensparsame
Familiencloud auf einem ausschließlich dafür verwendeten Debian-13-vServer.
Integriere gepflegte Open-Source-Projekte. Entwickle selbst nur die benötigte
Verwaltung, eingeschränkte Adapter und die ausdrücklich beschriebenen Ergänzungen.

Lies vor der Umsetzung die vollständige SPEC.md, geltende Repository-Anweisungen
und den Implementierungsstand. Prüfe Upstream-Versionen, Sicherheitsmeldungen und
Schnittstellen anhand ihrer Primärquellen. Die Dokumentation beschreibt den
aktuellen vollständigen Produktplan und den jeweils nachgewiesenen Entwicklungsstand.

## 2. Verbindliche Produktvorgaben

| Gegenstand | Vorgabe |
|---|---|
| Erste Softwarefreigabe | v0.1; die Entwicklungsstufen S0 bis S9 führen zur vollständigen ersten Freigabe |
| Versionsformat | Ausschließlich vX.Y mit zwei beliebig großen nichtnegativen Ganzzahlen; numerischer Vergleich der Komponenten |
| Betriebsziel | Hetzner, Deutschland; Debian 13, amd64; ungefähr 1 vCPU, 2 GB RAM, 40 GB Platte; IPv4 und IPv6 |
| Nutzung | Eine verwaltende Person, ungefähr drei Nextcloud-Nutzer; ungefähr 20 GB Dateien |
| Mail | Ungefähr drei Domains und fünf Nachrichten täglich; je Domain ein Zielpostfach |
| Verwaltungszugang | admin., mail. und vpn. öffentlich über HTTPS; getrennte Anmeldungen und verpflichtendes TOTP |
| Mailkontakte | Verschlüsselte Antwortzuordnungen; 90 Tage nach letzter erfolgreicher Aktivität |
| Mailtransport | Keine Mailinhalte ohne TLS; SMTP-Aushandlung vor STARTTLS darf unverschlüsselt erfolgen |
| Torrent-Sperre | Bestmögliche Sperre mit offengelegten Grenzen |
| Benutzerbackups | Vollsicherung direkt verschlüsselt streamen; kleine ausgewählte Sicherungen maximal 48 Stunden lokal bereitstellen |
| Wartung | Täglich ab 04:00 Uhr Europe/Berlin ausschließlich vom Herausgeber per SSH-Schlüssel freigegebene Updates installieren; nach vorgenommenen Updates kontrolliert neu starten |
| Etherpad | Öffentlich ohne Anmeldung; eigene einfache Erklärung als Starttext |
| Installation | Fehlende zwingende Voraussetzung führt sofort zu Abbruch mit konkreter Hilfe; korrektes Domain-DNS und freier Port 25 gehören zwingend dazu |
| Release-Schlüssel | Ausschließlich `ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMb7+L4wy/SIivE/Xe8/YkKE6HBsi6XeRP2xCWZ1Eiap`, Fingerprint `SHA256:mzHq6epzcWtE9VQ/PkTDnvyLFMMGCJrnWschteKKcRk`; kein anderer oder zusätzlicher Schlüssel |

Die geplanten Zielserver verfügen über eine Port-25-Freigabe. Der Installer prüft
wirksame Verbindungen trotzdem selbst. Hauptdomain, Zielpostfächer, DNS-Verwaltung
und Backup-Empfänger sind notwendige Einrichtungseingaben. Konkrete private
Zugangsdaten gehören nicht in das Repository.

## 3. Versionierung

X bezeichnet die Hauptversion, Y die Aktualisierungsnummer innerhalb dieser
Hauptversion. v2.0 ist deren Grundfreigabe, v2.39 deren 39. Aktualisierung.
Die erste veröffentlichte Softwareversion ist v0.1; weitere Aktualisierungen
lauten v0.2, v0.3 und so fort. Eine neue Hauptversion wird bewusst festgelegt.

Zulässige Syntax: ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$.
Keine führenden Nullen außer der einzelnen Null, keine dritte Versionskomponente
und keine Suffixe. Vergleiche zuerst X, dann Y als beliebig große Ganzzahlen,
niemals als Gleitkommazahl oder vollständige Zeichenkette. v0.10 ist größer als
v0.9; v2.100 ist größer als v2.39. Keine künstliche Obergrenze durch uint64,
JavaScript-Number oder eine feste Anzahl Dezimalstellen. Sichere Gesamtgrenzen
für eingehende Metadaten bleiben erforderlich. Abhängigkeiten behalten ihre
jeweiligen eigenen Versionsformate.

## 4. Prioritäten und Sicherheitsgrenzen

Reihenfolge bei Konflikten: Sicherheit, Datenschutz, Verfügbarkeit, einfache
Bedienung, Ressourcenverbrauch. Zwei begrenzte Ausnahmen: Die spezifizierten
Summenstatistiken rechtfertigen ihre notwendigen Betriebsdaten; vorhandene
Backups behalten ihre Frist trotz Löschung im laufenden Dienst.

Keine uneingeschränkte Verfügbarkeit auf einem vServer, vollständige
Torrent-Erkennung, allgemeines UDP über Tor, universelle Anonymität oder Kontrolle
fremder Kopien versprechen. Root, Hypervisor und privater Release-Signierschlüssel
sind Vertrauensanker. Die Eignung für die kleine Hardware ist durch Messungen
nachzuweisen. Fehlende Möglichkeiten mit Ursache, Auswirkung und Abhilfe erklären.

Verbindliche Implementierungsregeln:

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
10. Updates benötigen stets die gültige Herausgebersignatur und sämtliche
    Integritäts-/Kompatibilitätsprüfungen. Weder ein Knopf noch ein CLI-Flag darf
    unsignierte Updates zulassen.

## 5. Installation mit zwingender Vorprüfung

Implementiere zuerst eine begrenzte Vorprüfung ohne dauerhafte Systemänderungen.
Prüfe Betriebssystem, Architektur, Rechte, benötigte Werkzeuge, unterstützte
Ressourcen, Zeit, SSH-Key, korrekte A-/AAAA-Auflösung aller benötigten Hostnamen,
Portbelegung, Firewall, HTTPS-Zertifikatsvoraussetzungen sowie eingehende und
ausgehende Port-25-Erreichbarkeit entsprechend SPEC.md Abschnitt 9.

Sobald eine zwingende Prüfung fehlschlägt oder nicht verlässlich abgeschlossen
werden kann, Installation mit einem eindeutigen Fehlercode abbrechen. Keine
Fortsetzung ohne Mail, keine ignorierte falsche Domain und kein Weiter-Button.
Fehlerhilfe nennt betroffene Voraussetzung, sicheren Sollzustand, konkrete
Korrekturschritte und den Befehl zur erneuten Vorprüfung. Von innen nicht beweisbare
öffentliche Erreichbarkeit benötigt einen geeigneten unabhängigen Prüfnachweis;
ein erfolgreicher lokaler Verbindungsversuch ist kein Ersatz.

Bestehende SSH-Zugänge, Konfigurationen und Nutzdaten bleiben bei fehlgeschlagener
Vorprüfung erhalten. Vorübergehende Testlistener und Hilfsdateien werden entfernt.
Konkrete Aliasdomains und Zielpostfächer können im geschützten Einrichtungsablauf
hinzugefügt werden; ihre Verifikation ist vor Aktivierung des jeweiligen Routings nötig.

## 6. Signierte Updates

Verwende das OpenSSH-SSHSIG-Verfahren über ssh-keygen -Y sign und -Y verify.
Eine laufende Instanz akzeptiert ausschließlich Freigaben, die mit diesem
öffentlichen Release-Schlüssel des Herausgebers signiert sind:

```text
ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMb7+L4wy/SIivE/Xe8/YkKE6HBsi6XeRP2xCWZ1Eiap diplomendstadium
SHA256:mzHq6epzcWtE9VQ/PkTDnvyLFMMGCJrnWschteKKcRk
```

Hinterlege ihn als Konstante in Quellcode, Installer und Tests und prüfe deren
Übereinstimmung automatisch. Maßgeblich sind Typ und Schlüsselbytes, nicht der
Kommentar. Erfrage keinen anderen Schlüssel, erzeuge keinen Ersatz und baue keinen
Weg, über den Update, Web, API, CLI oder Konfiguration einen weiteren Schlüssel
einführen könnten. Für Tests nur getrennte Testschlüssel, die nie in Releases
gelangen. Der Installer zeigt den Fingerprint zum unabhängigen Abgleich an und
verankert den Schlüssel rootgeschützt. Der private Schlüssel liegt
nur auf dessen Signierrechner beziehungsweise dessen eigenem SSH-Agenten; niemals
auf dem vServer, in GitHub Actions oder als Repository-/CI-Secret.

Jede Freigabe enthält release.json und dessen abgetrennte Signatur release.json.sig.
Das signierte Manifest bindet Repository, vX.Y, vollständige Commit-ID,
Kompatibilität, Gültigkeit und SHA256-Prüfsumme/Größe sämtlicher Updateartefakte.
Alle Programm-, Komponenten- und Systemupdates müssen davon abgedeckt sein,
einschließlich der vollständigen freigegebenen Debian-Paketaktion und Abhängigkeiten.
Debians Paket-/Repositorysignaturen bleiben zusätzlich zu prüfen.

Die Instanz prüft mit ihrem bereits hinterlegten Schlüssel, festem Signierprinzipal
und Namespace (jeweils familienwoelkchen-release). Ein vom Download, Backup oder
einer signierten Freigabe angebotener Public-Key ersetzt oder ergänzt diesen
Vertrauensanker nicht. Geänderte Dateien, fremder Schlüssel, falscher Namespace,
fehlende Signatur, abgelaufene Metadaten, Rückstufung und nicht freigegebene
Paketversionen führen zur Ablehnung, bevor entpackt, ausgeführt oder migriert wird.
Auch manuelle Updates, Reparatur und Restore unterliegen dieser Prüfung.

Das tägliche Wartungsfenster prüft GitHub auf freigegebene Versionen. Ohne neue
signierte Freigabe wird kein ungeprüftes Upstream-Update installiert. Autoupdater,
APT-Timer und native App-Updater dürfen die Freigabekette nicht umgehen. Fehlende
oder ungültige Freigaben werden verständlich angezeigt. Vollständiger Vertrag:
SPEC.md Abschnitte 5, 18 und 26.

## 7. Entwicklungsweise und Architektur

Arbeite in der Reihenfolge S0 bis S9 aus SPEC.md. Für jede Stufe:

1. Relevante Anforderungen und Abhängigkeiten bestimmen; kritische Schnittstellen
   und Sicherheitsgrenzen zuerst isoliert nachweisen.
2. Vorhandene gepflegte Projekte bevorzugen und jede zusätzliche Abhängigkeit
   durch geringeren Aufwand oder geringeres Risiko begründen.
3. Implementieren und sinnvolle Verhaltens-, Negativ-, Integrations- und
   Ausfallprüfungen ausführen. Keine Produktivdaten als Testmaterial verwenden.
4. Frische Installation, fehlgeschlagene Vorprüfung, Wiederholung und relevante
   Update-/Restorewege prüfen. Ergebnis und Grenzen ehrlich dokumentieren.
5. SPEC.md, README.md, DEPENDENCIES.md, Optionslisten und Releaseinformationen
   zusammen mit dem tatsächlichen Softwarestand konsistent halten.
6. Kleine nachvollziehbare Commits erstellen; bestandene Prüfungen, offene
   Anforderungen und nächste Stufe konkret benennen.

Routineentscheidungen innerhalb der Vorgaben selbst treffen. Nur bei fehlenden
unverzichtbaren Eingaben oder einer notwendigen Produktentscheidung gezielt fragen.

Standardprofil: native systemd-Dienste, Caddy, Nextcloud/PHP-FPM mit eigener
MariaDB, Etherpad, Postfix, Kernel-WireGuard, nftables und Tor. Eigene schlanke
Go-Dienste, serverseitiges HTML und lokales CSS/JavaScript; keine Builds auf dem
Produktivserver. Adapter sind eng begrenzt und ersetzen keine vorhandenen
Protokoll- oder Kryptografieimplementierungen. S0 prüft Versionen, Datenschutz,
Signaturkette, echtes Dateisystembudget und die Ressourcen aller Standardkomponenten.

## 8. Dokumentation und Releasevorbereitung

SPEC.md bleibt eine eigenständige vollständige Beschreibung des aktuellen Produkts
und Plans mit stabilen Anforderungs- und Test-IDs. README erklärt in einfachem
Deutsch Zweck, Voraussetzungen, alle Optionen, Einrichtung, Bedienung, Update-
Signaturprüfung, Sicherung und Restore. DEPENDENCIES.md und Lock-/SBOM-Dateien
enthalten alle direkten/transitiven Versionen, Lizenzen, Zwecke und Quellen.

Nach jedem releasefähigen Entwicklungsstand MUSST du dem Herausgeber die konkret
passenden kopierbaren Befehle vorbereiten, auch wenn er die Veröffentlichung erst
selbst später ausführt. Dazu gehören:

- exakte nächste Version im Format vX.Y, geprüfte Commit-ID und Build-/Testbefehle;
- reproduzierbare Releaseartefakte, Paket-Lock und unveränderliche Manifestbytes;
- Fingerprintanzeige, ssh-keygen -Y sign und lokale Verifikation aller Artefakte;
- SSH-signierter Git-Tag und Upload genau dieser geprüften Dateien als GitHub-Release;
- erforderliche lokale Pfade, Authentifizierungsvoraussetzungen und Abschlussprüfung.

Verwende den Workflow aus SPEC.md Abschnitt 26 und die tatsächlich implementierten
Werkzeuge. Erzeuge keine Schlüssel im Namen des Herausgebers, fordere niemals
seinen Private-Key oder dessen Passphrase an und behaupte keine Signierung oder
Veröffentlichung, die er nicht durchgeführt hat. Der Signierschritt bleibt unter
seiner Kontrolle. CI darf Artefakte vorbereiten und prüfen, aber nicht eigenständig
mit seinem privaten Schlüssel eine Freigabe erzeugen.

## 9. Erster konkreter Implementierungsauftrag

Beginne mit S0. Liefere die geprüfte Komponenten-/Versionsmatrix, einen
funktionierenden SSHSIG-Verifikationsnachweis, Vorprüfungs- und Releasewerkzeuge,
den Nachweis der kritischen Schnittstellen und die Ressourcenbudgets. Implementiere
anschließend die Stufen bis zur vollständigen Abnahme. Entwicklungsstufen sind
keine eigenen öffentlichen Produktversionen. Die erste vollständige veröffentlichte
Softwareversion heißt v0.1 und enthält die zugehörigen geprüften Planungsdokumente.
