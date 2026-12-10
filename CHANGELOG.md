# Changelog

Alle Versionen von FamilienWölkchen. Format: neueste Version oben. Jede Version enthält
einen Abschnitt **Hinweise für Betreiber**. Ausführlich mit allen Prüfnachweisen stehen
die Versionen in [release-notes/](release-notes/).

## v1.6 – 10. Dezember 2026

**Neu:**

- **CookieCollector** unter „Sonstiges“: Jeder Klick öffnet eine zufällige bekannte
  Seite in einem neuen Tab, keine doppelt, bevor alle dran waren. Ein Browser, der beim
  Beenden alles löscht, sammelt so wieder gewöhnliche Cookies.
- **Kfz-Kosten** unter „Sonstiges“: Kosten pro Kilometer und Monat, Kilometer pro Jahr,
  Wertverlust, rollierende Jahreskosten und Kostenanteile aus einer JSON-Datei, mit
  Restwert-Simulation und PDF-Druck.
- Beide als App installierbar, mit eigenem Symbol (Keks, Auto) und Rückweg.

**Geändert:**

- **Zählerstände** fragt zuerst nach der Datei („JSON-Datei öffnen“ oder „Neu
  beginnen“) und speichert nur noch in diese Datei, nicht mehr im Browser.
- **Nextcloud-Hintergrund** der Neon-Werkstatt ohne Wolke über der Sonne.
- **Rückweg in AudioTeppich** wieder ein kleiner Knopf statt eines Balkens.
- **Abhängigkeiten:** Etherpad 3.3.25 (Sicherheitsrelease: Pad-Importe nur von eigenen
  Seiten, API-Schlüssel gilt nach Neuladen sofort), `modernc.org/libc` 1.83.1,
  `ncruces/go-strftime` 1.2.1, `x/exp`; Nextcloud 35.0.4 und Notizen 6.1.2 kommen mit
  dem automatischen Nextcloud-Update.
- README: neue Werkzeuge und Hinweis zum zweiten TOTP-Code bei neuen Nextcloud-Konten.

**Behoben:**

- Eingebettete Favicons aller Werkzeuge waren seit v1.3 unlesbar (unmaskierte
  Anführungszeichen im Attribut).

**Geprüft:** `tools/test`, Browserprüfung der geänderten Werkzeuge, Laborupdate
v1.5 → v1.6 mit Selbsttest und Integritätsprüfung (`docs/v1.6/labor`, 16 Prüfungen,
0 Fehler).

### Hinweise für Betreiber

- Wer Zählerstände bisher ohne Datei genutzt hat: einmal „Früheren Browserstand
  übernehmen“ und dann als Datei speichern.
- Neue Nextcloud-Konten: Nach der TOTP-Einrichtung den nächsten Code abwarten; den eben
  benutzten nimmt Nextcloud nicht ein zweites Mal an.
- Der neue Hintergrund kommt mit dem Update von selbst; sonst nichts zu tun.

## v1.5 – 10. Dezember 2026

**Neu:**

- **Erscheinungsbild wählbar** im Adminbereich: Neon-Werkstatt (Standard), Schlicht hell
  und Schlicht dunkel, für alle eigenen Seiten, Etherpad-Startseite und Nextcloud.
- **Etherpad wieder wählen** im Adminbereich, mit Prüfung des DNS-Eintrags vorab.
- **Nextcloud-Speicher vergrößern** im Adminbereich, im laufenden Betrieb.
- **IPv6 nachträglich** ein- und ausschalten mit `sudo familienwoelkchen install --ipv6 ja|nein`.
- DNS-Tabellen zum Abschreiben im README.

**Geändert:**

- Keine Ausfallmeldung während Wartung, Updates und Etherpad-Wahl sowie zehn Minuten
  danach und nach einem Neustart.
- Nach der Installation ist alles über die Verwaltung bedienbar; feste Ausnahmen im
  Terminal.
- Hinweis auf x86-Server im README und im Startskript.
- Abhängigkeiten: x/crypto 0.61.0, x/net 0.65.0, x/text 0.45.0, npm-Pakete im
  Etherpad-Bündel, Node.js ab 26.15.0.

**Behoben:**

- Etherpad nachträglich wählen scheiterte ohne Node.js; Abbruchursache jetzt sichtbar.
- Fehlende Sicherheitskopfzeilen bei Nextcloud; Föderationspfade von außen erreichbar.
- Leerzeichen vor `v=DMARC1` bzw. `v=spf1` wurde übersehen.
- Betriebsdatenbank konnte beim allerersten Start unbrauchbar werden.
- Speichergrenze zu knapp für Node.js-Installation und große Debian-Updates.
- Unterbrochene Paketinstallation blockierte jede Wiederholung.
- Falsche Warnung eine Stunde nach dem Vergrößern des Nextcloud-Speichers.

**Geprüft:** Laborabnahme mit 61 Prüfungen, Abnahme auf zwei echten Servern
(Außenprüfung, Mailwege, VPN-Ausgang über echte Anbieter).

### Hinweise für Betreiber

- Beim Update von v1.4 ist einmal noch eine Ausfallmail möglich (Fehlalarm, als
  behoben markieren).
- DNS-Einträge erst eintragen, dann ausprobieren (negative Zwischenspeicher).

## v1.4 – 9. Dezember 2026

**Neu:**

- **Bis zu zehn VPN-Anbieter-Verbindungen** mit zufälliger Zuweisung, Wechsel nach zwei
  Stunden nur im Ruhezustand und Ausweichen bei Störung.
- **Anzeige „Eigenes VPN“** auf der Startseite, ohne Skript.
- **Fußleiste** mit Impressum, installierter Version und Quelltext/GitHub.
- **Nextcloud im Wölkchen-Stil** über das mitgelieferte Theming.
- **Sperrliste L8** (Piraterie) als Standardliste.
- Weitere VPN-Apps in den Anleitungen (WG Tunnel, NetworkManager).

**Geändert:**

- Getrennte Versandgrenzen: nach außen wie eingestellt, innerhalb des Servers das
  Dreifache.
- Rückweg der Werkzeuge heißt „← FamilienWölkchen“; Quelltext-Link in die Fußleiste.
- Abhängigkeiten: Go-Toolchain 1.27.5, alle Go-Module, Etherpad 3.3.24, Node.js ab 26.14.0.

**Geprüft:** Laborabnahme mit zwei Anbieter-Servern, Störungen ohne direkten Weg ins
Internet, Update v1.3 → v1.4.

### Hinweise für Betreiber

- Der Lückenabgleich meldet `@azure/msal-node` und `basic-ftp` aus dem Etherpad-Bündel;
  im Betrieb nicht geladen (`docs/s8/etherpad-npm-luecken.md`).
- Eine Sicherung mit mehreren Anbieter-Verbindungen ist in v1.3 nur eingeschränkt
  nutzbar.

## v1.3 – 7. Dezember 2026

**Neu:**

- **Ausgang über einen VPN-Anbieter** je Gerät, ohne Ausweichweg bei Ausfall.
- **Impressum** mit Text aus dem Adminbereich.
- **Empfangsvermerk** über Mails im Sammelpostfach.
- **Werkzeuge als Apps** mit Manifest, Symbol und Nutzung ohne Netz.

**Geändert:**

- Update-Anzeige im Adminbereich reißt bei Neustart nicht mehr ab; Wartungsseite.
- „DNS jetzt prüfen“ leert vorher den Zwischenspeicher für die Domain.
- Werkzeuge ohne eigene Versionsnummern; Port 25 ohne DSN.

**Behoben:**

- Tor-Modus umschalten scheiterte unter den AppArmor-Profilen aus v1.2.
- Zählerstände versuchte eine nicht vorhandene Datendatei zu laden.

### Hinweise für Betreiber

- Nach einem Update aus dem Adminbereich neu anmelden.
- Geräte mit offener Umschaltung nach dem Update einmal neu einstellen.

## v1.2 – 7. Dezember 2026

**Neu:**

- **AppArmor-Profile** für die eigenen Dienste.
- **Anmeldung nur mit Passwort** in den drei Verwaltungen.

**Geändert:**

- Werkzeuge ohne frühere Domains und Kontakt.

**Behoben:**

- Seltener Abbruch „caddy.service läuft nicht“ bei Installation und Update.
- Update las große Freigabedateien ganz in den Speicher.
- Update direkt nach einem Neustart scheiterte an der noch nicht abgeglichenen Uhr.

### Hinweise für Betreiber

- Erste Version, die v1.0-Instanzen als Update annehmen; v1.1 hatte keinen Updatepfad.
- Ein Ereignis „Angebotene Freigabe abgelehnt (pfad)“ ist harmlos.

## v1.1 – 7. Dezember 2026

**Neu:**

- **Integritätsprüfung** täglich und nach jedem Start; Meldung unerwarteter Neustarts.
- **Schutz gegen Eingriffe des Hosters** (Gastagent entfernt, cloud-init aus).
- **Warnmails bei vollen Postfächern.**
- **„Sonstiges“** mit AudioTeppich, EinhornBall, 1x1-Trainer, Erdkundig und Zählerstände.
- **Oberfläche „Neon-Werkstatt“** und Kaffeekasse.

**Geändert:**

- Updates kurz nach einem Neustart warten auf die NTS-Uhr.

### Hinweise für Betreiber

- Nach einer Neuinstallation auf derselben Domain den DKIM-Eintrag ersetzen.
- Eigene Änderungen an SSH-Schlüsseln, Diensten oder Konten melden sich einmal in der
  Integritätsprüfung.

## v1.0 – 6. Dezember 2026

Erste Freigabe: Nextcloud, Etherpad, VPN mit DNS-Filter und Tor-Modus, Mailserver mit
Sammelpostfach und Aliasen, drei Verwaltungen mit TOTP, geprüfte automatische Updates
und verschlüsselte Sicherungen auf einem Debian-13-Server.

### Hinweise für Betreiber

- Gelöschte Nextcloud-Dateien sind sofort weg; regelmäßig ein Vollbackup herunterladen.
- Neue Versionen kommen nach drei Tagen Wartezeit automatisch, Debian-Updates nachts.
