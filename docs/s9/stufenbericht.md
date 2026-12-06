# Stufenbericht S9 – Gesamtprodukt v1.0

Stand: 6. Dezember 2026. Status: **bestanden und freigegeben.** v1.0 ist vom
Herausgeber signiert, auf GitHub veröffentlicht und auf frischer VM nach README
abgenommen ([release-v1.0.md](release-v1.0.md), Abschnitt „Abnahme und Freigabe“).

## Erreichter Umfang

| Teil | Umsetzung | SPEC.md |
|---|---|---|
| Vollbackup | Verschlüsselter Stream (Format `familienwoelkchen-sicherung/2`) direkt in den Browser, Länge vorab berechnet, eigener Root-Dienst mit Einmaltoken; Nextcloud im Wartungsmodus und Dovecot gestoppt nur während des Streams (Mail-Annahme dann 451); Sperren über Absturz und Neustart sicher aufgehoben; „letztes Vollbackup“ erst nach vollständig ausgelieferten Bytes | 17.2, 17.3 |
| Wiederherstellung | `familienwoelkchen restore --archiv DATEI\|- [--pruefen\|--ja]`, auch aus einer Pipe; große Teile werden neben den bestehenden Daten bereitgestellt, Platz mit Reserve geprüft, ausgetauscht erst nach vollständiger Prüfung und Bestätigung | 17.5 |
| Freigabe | `tools/release prepare/verify/verify-published` im echten Releaseweg (ohne Signatur) geprüft; kopierbare Befehle, Herausgeber-Checkliste und Abnahmeliste in [release-v1.0.md](release-v1.0.md) | 26 |
| Robustheit | Speichergrenzen und Neustart nach Absturz auch für MariaDB, Valkey, unbound, Dovecot, Postfix und Caddy; WebDAV-Uploads ohne Content-Type laufen gestreamt | 20.1, T03 |
| Referenzlast | Labortreiber [labor/last.py](labor/last.py) als Dienst auf dem Testserver: drei Nextcloud-Konten (Sync kleiner Dateien, stündlich 300 MB hoch/runter), drei Etherpad-Editoren, zwei VPN-Geräte (normal und Tor) mit DNS-Last, Mail ein/aus mit IMAP-Abruf, Verwaltungsaufrufe (ohne Anmeldung und angemeldet in der VPN-Verwaltung); Spitzenlastfälle Angriff, Listenaktualisierung, Dateiscan, Wartungsjob, Softwareupdate, Absturztest, Vollbackup, Neustart | 20.2, T26 |

## Testnachweise

- **Unit-Tests:** `tools/test` grün. Neu in S9: Stromlänge und Rundlauf des
  Vollbackups, veränderte Quelle während des Streams, Angriffe beim Lesen (Traversal,
  Links, Größen), Mail-Rundlauf über den Stream, Brokerstart des Vollbackups,
  Download in der Verwaltung, Argumente der Wiederherstellung, Vorlagen der
  Dienstgrenzen.
- **Testserver, Vollbackup und Wiederherstellung (Testbuild v0.20):** 1.404.440 Bytes
  exakt geliefert, Job erfolgreich, Erinnerung zurückgesetzt, Spitze etwa 56 MB;
  Prüfung des Archivs über eine Pipe mit allen sechs Komponenten; Abbruch im Browser:
  Job fehlgeschlagen, „letztes Vollbackup“ unverändert, Sperren aufgehoben; gekürztes
  Archiv abgelehnt; SIGKILL des Dienstes mitten im Stream: Sperren aufgehoben, Job
  „unterbrochen“; während des Streams Wartungsmodus aktiv, Dovecot gestoppt, RCPT 451,
  danach 250. Echte Wiederherstellung mit `--ja` (ohne Mail, damit der Port-25-Nachweis
  bestehen bleibt) in 56 s: Nextcloud ohne Wartungsmodus und ohne DB-Upgrade, Rechte
  korrekt, VPN-Geräte bis zur Freigabe gesperrt, Selbsttest ohne Probleme.
- **Testserver, Updates:** Testbuilds v0.4 bis v0.22 jeweils als Update über die
  lokale Installation (U1-Weg aus lokalen Dateien) eingespielt, v0.22 unter Last.
  Der nächtliche Wartungsjob installierte Debian-Updates (U2, drei Pakete, ohne
  Neustart); der Lückenabgleich lief täglich (634 Bestandteile geprüft).
- **Releaseweg (T27, T30, lokaler Teil):** `prepare` mit dem öffentlichen
  Release-Schlüssel erzeugt alle Dateien; zwei Läufe mit identischer Nutzlast (nur
  `published_at` unterscheidet sich); ein fremder Schlüssel bricht ab; das
  Etherpad-Bündel entspricht dem Pin.
- **Referenzlast:** 24-Stunden-Dauerprüfung und 2-GB-Lauf bestanden, siehe unten.

## Referenzlast (SPEC.md 20.2, T26)

**Umgebung:** Hetzner Cloud, geteilte Intel-vCPU (Typ CX22: 2 vCPU, 4 GB RAM, 40 GB),
Standort Falkenstein, Debian 13 (Kernel 6.12), IPv4 und IPv6. Nutzbar: 3,9 GiB RAM;
Nextcloud-Volume 15 GB, davon während des Laufs rund 13 GB belegt (V-S9-2), Wurzel
38 GB mit mindestens 15 GB frei. Der Lasttreiber läuft auf dem Server selbst und
spricht die Dienste über die öffentlichen Namen an; die Antwortzeiten enthalten also
TLS und Caddy, aber keine Internetstrecke. Die VPN-Geräte sind WireGuard-Peers in
eigenen Netz-Namensräumen auf demselben Server.

**Dauerlast:** drei Nextcloud-Konten (Sync kleiner Dateien, stündlich 300 MB hoch,
runter und gelöscht), drei Etherpad-Editoren gleichzeitig im selben Pad, ein
normales und ein Tor-VPN-Gerät mit zusammen etwa 26 DNS-Anfragen je Sekunde,
Mailrunden ein und aus mit IMAP-Abruf alle vier Stunden, Verwaltungsaufrufe ohne
Anmeldung und angemeldet in der VPN-Verwaltung.

### 24-Stunden-Dauerprüfung (Standardprofil, Testbuild v0.23/v0.24)

5. Dezember 09:08 bis 6. Dezember 09:08 UTC, alle nächtlichen Jobs eingeschlossen.

| Messgröße | Ergebnis | Ziel |
|---|---|---|
| Host-OOM | keine (sieben Boots); cgroup-OOM nur im erzwungenen Grenzfall des Absturztests | keine |
| MemAvailable | min 2337, median 2623 MiB | ≥ 256 MiB |
| Freier Plattenplatz | Wurzel min 15 GB, Nextcloud-Volume min 2,2 GB | ≥ 4 GiB |
| Verwaltung ohne Anmeldung | 34.554 Aufrufe, p95 26 ms | p95 < 2 s |
| VPN-Verwaltung angemeldet | 39.930 Aufrufe, p95 31 ms | p95 < 2 s |
| Nextcloud Sync klein | 21.694 Uploads, p95 0,53 s | – |
| Nextcloud 300 MB | 73 × hoch (p95 14 s), runter (p95 2,7 s), gelöscht | – |
| Etherpad | 37.314 bestätigte Änderungen, p95 0,64 s | – |
| DNS normal / Tor | 2.115.574 / 171.135 Antworten, 24,6 / 2,0 je s | ≥ 20 je s |
| Mail | alle Runden zugestellt und abgerufen; Queue max 1 | – |
| Datenbanken | eigene 1 → 8 MiB, MariaDB 230 → 427 MiB (Nextcloud-Dateicache) | keine unkontrollierte Zunahme |
| Speicherspitzen (memory.peak) | Nextcloud-PHP 513, Vollbackup 448, Etherpad 362, MariaDB 285, DNS 220 MiB | Grenzen 20.1 |
| VPN-Durchsatz normal | 57 bis 88 MB/s (stündlich 100 MB) | messen |
| Tor-Durchsatz | 0,7 bis 6,4 MB/s (je Lauf einmal 100 MB) | messen, keine Zusage |
| Selbsttest am Ende | 55 OK, 3 Hinweise, 0 Probleme | – |

**Spitzenlastfälle (UTC):**

- 10:08 Angriff: 60 Anmeldeversuche, 5 × 401, danach 429 gesperrt; 40
  Padanlagen, 5 erlaubt, 35 gedrosselt. Andere Dienste unbeeinträchtigt.
- 11:08 Listenaktualisierung, 12:08 Dateiscan (4,1 s), 13:08 Wartungsjob.
- 14:10 Softwareupdate auf v0.24 unter Last in 154 s.
- 15:08 Absturztest (T03): 16 Dienste nacheinander mit SIGKILL beendet, jeder
  in 2 bis 7 s wieder erreichbar (Caddy, Nextcloud-PHP, MariaDB, Valkey, Etherpad,
  Dovecot, Postfix, Maildienst, DNS, unbound, Tor, VPN, Verwaltung, Broker,
  Monitor, Protokoll). Danach Speichergrenze zur Laufzeit unter den Bedarf gesenkt:
  Etherpad (76 MiB) und Nextcloud-PHP (24 MiB) gedrosselt, DNS (32 MiB) per
  cgroup-OOM beendet und neu gestartet; kein globales OOM, die anderen Dienste
  liefen weiter.
- 18:08 Neustart unter Last, alle Dienste wieder erreichbar.
- 19:09 Vollbackup: 13.294.775.432 Bytes in 79 s vollständig geliefert, Nextcloud
  währenddessen im Wartungsmodus (503), Dovecot gestoppt.
- 02:12 nächtliche Listenaktualisierung: DNS acht Minuten ohne Antwort (B-S9-7,
  behoben; einziger Befund des Laufs).

**Fehler außerhalb der Ziele:** keine. Verbindungsfehler und 502/503 traten nur in
den Fenstern von Update, Absturztest, Neustart und Vollbackup auf (40 kurze
Etherpad-Trennungen, zwei IMAP-Abrufe während des Neustarts und des Vollbackups,
zwei Verwaltungsaufrufe beim Absturz von Caddy); 303 nach Dienstneustarts sind
erwartete Neuanmeldungen. Die Messzeile „Vollbackup 16:08“ scheiterte am Testclient
(Leserecht unter /root) und wurde um 19:09 wiederholt.

### 2-GB-Auswahl, verdichteter Lauf (V-S9-5 A, Testbuild v0.25/v0.26)

Dieselbe VM mit `mem=2G` (nutzbar 1,93 GiB). Das Update auf v0.25 erkannte den
Speicher und setzte das Profil `reduziert-2gb` mit den Werten aus SPEC.md 20.1:
MariaDB-Pufferpool 64 MiB, vier PHP-Worker, OPcache 64 MiB, Etherpad-Heap 256 MiB.
6. Dezember 09:13 bis 14:13 UTC, dieselbe Dauerlast, Spitzenlastfälle alle 24
Minuten.

| Messgröße | Ergebnis | Ziel |
|---|---|---|
| Host-OOM, cgroup-OOM-Kills | keine (drei Boots), auch nicht im Grenzfall | keine |
| MemAvailable | min 677, median 979 MiB | ≥ 256 MiB |
| Freier Plattenplatz | Wurzel min 15 GB, Nextcloud-Volume min 2,2 GB | ≥ 4 GiB |
| Verwaltung ohne Anmeldung | 7.200 Aufrufe, p95 27 ms | p95 < 2 s |
| VPN-Verwaltung angemeldet | 8.980 Aufrufe, p95 36 ms | p95 < 2 s |
| Nextcloud Sync klein | 4.520 Uploads, p95 0,60 s | – |
| Nextcloud 300 MB | 17 × hoch (p95 13 s), runter (p95 4,6 s), gelöscht | – |
| Etherpad | 7.698 bestätigte Änderungen, p95 0,90 s | – |
| DNS normal / Tor | 439.197 / 35.554 Antworten, 24,5 / 2,0 je s | ≥ 20 je s |
| Speicherspitzen (memory.peak) | Nextcloud-PHP 512, Vollbackup 448, Etherpad 373, DNS 201, MariaDB 164 MiB | Grenzen 20.1 |
| VPN-Durchsatz normal / Tor | 61 bis 79 MB/s / 4,9 MB/s | messen |
| Selbsttest am Ende | 54 OK, 4 Hinweise, 0 Probleme | – |

**Spitzenlastfälle (UTC):** 09:37 Angriff (wie im 24-Stunden-Lauf gesperrt und
gedrosselt); 10:01 Listenaktualisierung mit erzwungenem Neuaufbau (1.350.912
Regeln, DNS ohne Ausfall, B-S9-7); 10:25 Dateiscan (4,2 s); 10:49 Wartungsjob;
11:13 Softwareupdate auf v0.26 unter Last in 137 s; 11:37 Absturztest mit
denselben 16 Diensten, jeder in 2 bis 8 s zurück, Grenzfall für Etherpad, DNS und
Nextcloud-PHP nur gedrosselt; 12:01 Vollbackup mit 13.345.723.160 Bytes in 79 s;
12:49 Neustart unter Last.

**Fehler außerhalb der Ziele:** keine. Verbindungsfehler nur in den Fenstern von
Update, Absturztest, Vollbackup und Neustart. Die Mailrunde um 12:25 lehnte
Submission mit 451 „Versandgrenze“ ab: Das Testpostfach hat aus S8 eine Grenze von
fünf Mails je Tag, die an diesem Tag erreicht war; die Ablehnung ist das
vorgesehene Verhalten (SPEC.md 15.3).

**Ergebnis:** Die 2-GB-Auswahl trägt die Referenzlast mit allen Diensten
einschließlich Tor und Mail. Gegenüber dem Standardprofil steigen nur die
Etherpad-Latenz (p95 0,90 statt 0,64 s) und die Downloadzeit großer Dateien; die
Speicherreserve bleibt über 650 MiB. Nach dem Lauf lief der Server wieder mit
vollem Speicher (Selbsttest 55 OK, 3 Hinweise, 0 Probleme).

## Befunde (behoben)

- **B-S9-1** Nach einem Browserabbruch blieb der Vollbackup-Dienst im Zustand
  `failed` (Selbsttest-Problem). Der Dienst endet nach erfasstem Fehlschlag regulär,
  das Aufräumen setzt den Zustand zurück.
- **B-S9-2** Meldungen der Wiederherstellung bei fehlendem Schlüssel und abgelehntem
  Archiv waren unklar; der 451-Text sprach von „Kontingent“, auch während des
  Vollbackups.
- **B-S9-3** Der Installer meldete nach jedem Update „Port 25 noch nicht
  nachgewiesen“, und der Selbsttest widersprach sich (Vorprüfung „eingehend nicht
  nachgewiesen“, Mailprüfung „in beide Richtungen nachgewiesen“). Beide fragen jetzt
  den Maildienst.
- **B-S9-4** WebDAV-Uploads ohne Content-Type (etwa `curl -T`) hielt PHP vollständig
  im Speicher: 300 MB endeten mit 500, zwei parallele Uploads hingen an MemoryHigh.
  Caddy kennzeichnet sie als Binärdaten; 300 MB laufen jetzt in 8 s mit 63 MiB je
  Worker. Synchronisationsclients und die Weboberfläche laden in Teilen hoch
  (400 MB: 74 MiB) und waren nicht betroffen.
- **B-S9-5** MariaDB, Valkey, unbound und Dovecot liefen ohne Speichergrenze; Caddy,
  Dovecot und Postfix starteten nach einem Absturz nicht neu.
- **B-S9-6** Das Standardprofil lief seit S4 mit den Werten der 2-GB-Auswahl für
  MariaDB (Pufferpool 64 statt 128 MiB) und fünf statt sechs PHP-Workern; die
  2-GB-Auswahl hatte damit nur fünf statt vier Worker unterschieden. Jetzt gelten die
  Werte aus SPEC.md 20.1 für beide Profile; ein Test prüft jede Ersetzung gegen die
  Vorlage. Die Referenzlast misst ab dem Softwareupdate (Stunde 5) diese Werte.
- **B-S9-7** In der Referenzlast blieb der DNS-Filter nachts acht Minuten ohne
  Antworten (02:12 bis 02:20 UTC), als drei geänderte Listen einen Neuaufbau
  auslösten: Der Aufbau hielt die 1,35 Mio. Regeln mehrfach als Strings (Spitze etwa
  220 MiB für eine Tabelle von 29 MiB) und lief in GOMEMLIMIT 180 MiB und MemoryHigh
  200 MiB fest. Auch jeder Dienststart lag mit 201 MiB an der Grenze. Jetzt sammelt
  der Aufbau die Namen kompakt aus den gespeicherten Listen, sortiert über eine
  Indexpermutation, verdichtet an Ort und Stelle und lädt Listen nacheinander; mit
  den echten Listen bleibt der Aufbau samt alter Tabelle unter 100 MiB lebendem
  Speicher (unverändert etwa 2 s), die Suche kopiert keine Namen mehr. Tests
  vergleichen mit der einfachen Mengenfassung und begrenzen die Allokationen (alt
  9,2-fach, neu 2,2-fach der Tabelle). Nachweis im 2-GB-Lauf: erzwungener Neuaufbau
  mit 1.350.912 Regeln unter Last, DNS beantwortete im Fenster jede Anfrage (p95
  höchstens 3 ms); der Dienst stand seit dem Start insgesamt 33 ms unter
  Speicherdruck (vorher 70.174 Drosselereignisse in einer Nacht).

## Abdeckung des Testkatalogs (SPEC.md 23)

| ID | Nachweis |
|---|---|
| T01, T02, T29, T34 | S1-Labor |
| T03 | Absturz- und Speichergrenzentest je Dienst in der Referenzlast (S9) |
| T04, T05, T07, T35 | S1/S2-Labor, Nextcloud-Teile S4 |
| T06 | Rohlogtests S1/S3, keine Adressen in Datenbanken und Protokollen S4 bis S8 |
| T08, T23, T31, T33, T36 | S3-Labor; Updates auf dem Testserver v0.4 bis v0.22 |
| T09, T10, T32 | S3/S4-Labor |
| T11, T12 | S5-Labor |
| T13, T14, T16 | S6-Labor |
| T15 | S7-Labor |
| T17, T18, T19, T24, T37, T38 | S8 auf dem Testserver; Warteschlangenbudget und Klartext-Gegenstelle nur in Unit-Tests (S8-Bericht) |
| T20 | kleine Sicherung S3; Vollbackup S9 (Testserver); Stream mit repräsentativer Datenmenge in der Referenzlast |
| T21 | S3-Labor, Wiederherstellung auf dem Testserver S9, Angriffe in Unit-Tests |
| T22 | S1 bis S3; Browserprüfung der Oberflächen durch den Herausgeber (S9, ohne Befund) |
| T25 | frische Installation nach README direkt nach der Veröffentlichung (Abnahme v1.0, V-S9-7) |
| T26 | RAM je Abwahl S0/S6/S7; Referenzlast und 2-GB-Auswahl S9 |
| T27, T28, T30 | S0/S3, Releaseweg S9; Signatur durch den Herausgeber, Draft, Rückprüfung und Veröffentlichung durch den Agenten (v1.0) |

## Bewusst offen

- Betrieb nur mit IPv4 ist unter Referenzlast nicht getestet (V-S9-4).

## Entscheidungen des Herausgebers (5. und 6. Dezember 2026)

- **V-S9-7 (6. Dezember):** Freigabe wie in PostEulen mit möglichst wenigen
  Befehlen des Herausgebers: Er signiert nur `release.json`, das Startskript und den
  Tag und pusht den Tag; alles andere einschließlich GitHub-Release erledigt der
  Agent. Die Abnahme auf frischer VM folgt unmittelbar nach der Veröffentlichung
  statt davor (SPEC.md 26.1 bis 26.3); scheitert sie, folgt die Korrektur als v1.1.
- **V-S9-6 (6. Dezember):** Die erste Freigabe heißt v1.0 statt v0.1. Kein Code
  hängt an der Versionsnummer; SPEC.md 5.5, README, Release-Notes und die
  Freigabebefehle sind angepasst. Die Testbuilds der Entwicklung (v0.Y) und ihre
  Messwerte gelten unverändert für denselben Code.

- **V-S9-1 A:** v1.0 wird erst signiert, wenn die 24-Stunden-Referenzlast und der
  2-GB-Lauf bestanden sind.
- **V-S9-2 A:** SPEC.md 20.2 verlangt ein weitgehend gefülltes Nextcloud-Volume (auf
  40 GB etwa 11 bis 14 GB) statt 20 GB; T20 und T26 verweisen darauf.
- **V-S9-3 A:** Der Agent setzt den VPN-Verwaltungszugang des Testservers zurück und
  misst angemeldete Seiten unter Last.
- **V-S9-5 A:** Die 24-Stunden-Dauerprüfung bleibt; der Nachweis der 2-GB-Auswahl
  ist ein verdichteter Lauf (mindestens fünf Stunden, Spitzenlastfälle etwa alle
  24 Minuten statt stündlich). SPEC.md 20.2 hält das fest.
- **V-S9-4:** Kein Lauf nur mit IPv4. SPEC.md 20.2 hält fest, dass Betrieb nur mit
  IPv4 theoretisch möglich, unter Referenzlast aber nicht getestet ist.

## Abnahme und Freigabe

- **Browserprüfung (5. Dezember 2026, erledigt):** Die drei Verwaltungsbereiche,
  Nextcloud und Etherpad auf dem Testserver sind ohne Befund.
- **Freigabe (6. Dezember 2026):** Der Herausgeber hat `release.json` und das
  Startskript signiert und den Tag `v1.0` auf `6215bb6` signiert und gepusht. Der
  Agent hat beide Signaturen, `tools/release verify` über alle Dateien und
  `git tag -v` geprüft, den Release als Draft mit den 14 Dateien angelegt, mit
  `verify-published --include-draft` zurückgeprüft, als „Latest“ veröffentlicht und
  erneut geprüft.
- **Abnahme auf frischer VM (T25, SPEC.md 26.3):** Hetzner-Testserver per Rebuild
  mit Debian 13.8, v1.0 nach README Teil 2 von GitHub: Fingerprint und
  Bootstrap-Signatur geprüft, Vorprüfung (verlangt auf einem Server mit IPv6 die
  ausdrückliche Angabe `--ipv6`), Installation in 314 s mit SSH-Bestätigung aus
  zweiter Verbindung. Geprüft von außen über öffentliches DNS und echte Zertifikate:

  | Nr. | Punkt | Ergebnis |
  |---|---|---|
  | 1 | Version | v1.0, Build-Art `release`, Vertrauensanker `SHA256:mzHq…` |
  | 2 | Selbsttest | 55 in Ordnung, 3 Hinweise (AppArmor-Profile folgen, IPv6-Port-25 nur Anzeige, ein Resolver der Weiterleitung kurz nicht erreichbar), 0 Probleme |
  | 3 | admin, mail, vpn | Erstwechsel (zu kurzes Passwort abgelehnt), TOTP (falscher Code abgelehnt), zehn Wiederherstellungscodes, neue Anmeldung mit Passwort und Code |
  | 4 | Nextcloud | hausmeister mit TOTP-Einrichtung bei Erstanmeldung, Datei hoch- und bytegleich heruntergeladen; Kontopasswort allein für WebDAV abgelehnt (401) |
  | 5 | Etherpad | Pad angelegt, Text geschrieben, Export lesbar |
  | 6 | VPN | Gerät über die VPN-Verwaltung (Schlüssel vom Server, QR-Code), Tunnel aus eigenem Netznamensraum: Seite geladen, Ausgang über den Server, gesperrte Namen mit NXDOMAIN bzw. `0.0.0.0` |
  | 7 | Mail | Port 25 ausgehend und über die Prüfadresse eingehend nachgewiesen (Mail aus dem Testpostfach; eine Testmail mit fremder `p=reject`-Absenderdomain lehnte der Server richtig per DMARC ab). Neuer DKIM-Schlüssel beim DNS-Anbieter eingetragen, danach Domain aktiv, alle acht Einträge passend. Alias mit Postfach, IMAP 993 und SMTP 465 mit gültigem Zertifikat, Ports 143/587/110 geschlossen. Mail von außen angenommen (dkim, spf, dmarc pass) und per IMAP abgerufen; Mail nach außen beim Empfänger mit `dkim=pass` (2048 Bit, Selektor fw1), `spf=pass`, `dmarc=pass` über TLS 1.3 |
  | 8 | Sicherung | Empfängerschlüssel erzeugt, Vollbackup heruntergeladen, `restore --archiv - --pruefen` über stdin bestanden (alle sechs Komponenten) |
  | 9 | Updateprüfung | `familienwoelkchen update` fragt GitHub ab: keine neuere Freigabe als v1.0 |

  Der Lückenabgleich meldet die drei bekannten Etherpad-Abhängigkeiten
  (@azure/msal-node, basic-ftp, image-size); sie werden nicht geladen bzw. sind nicht
  erreichbar ([etherpad-npm-luecken.md](../s8/etherpad-npm-luecken.md)).
- **Ergebnis:** Alle neun Punkte bestanden; v1.0 ist abgenommen.
- **Für v1.1 vorgemerkt:** README Teil 2, Schritt 2 nennt `--ipv6 ja|nein` bei der
  Vorprüfung noch nicht; die Vorprüfung erklärt die fehlende Angabe selbst. Nach
  einer Neuinstallation auf derselben Domain muss der DKIM-Eintrag erneuert werden
  (neuer Schlüssel); Selbsttest und Domainseite sagen das, README Teil 2 könnte es
  beim Thema Neuinstallation ausdrücklich nennen.
