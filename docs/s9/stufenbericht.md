# Stufenbericht S9 – Gesamtprodukt v0.1

Stand: 5. Dezember 2026. Status: **umgesetzt; die 24-Stunden-Referenzlast läuft auf
dem Hetzner-Testserver, der Nachweis der 2-GB-Auswahl folgt danach.** Keine
Freigabe: Signieren, Abnahme auf frischer VM und Veröffentlichung führt der
Herausgeber aus ([release-v0.1.md](release-v0.1.md)).

## Erreichter Umfang

| Teil | Umsetzung | SPEC.md |
|---|---|---|
| Vollbackup | Verschlüsselter Stream (Format `familienwoelkchen-sicherung/2`) direkt in den Browser, Länge vorab berechnet, eigener Root-Dienst mit Einmaltoken; Nextcloud im Wartungsmodus und Dovecot gestoppt nur während des Streams (Mail-Annahme dann 451); Sperren über Absturz und Neustart sicher aufgehoben; „letztes Vollbackup“ erst nach vollständig ausgelieferten Bytes | 17.2, 17.3 |
| Wiederherstellung | `familienwoelkchen restore --archiv DATEI\|- [--pruefen\|--ja]`, auch aus einer Pipe; große Teile werden neben den bestehenden Daten bereitgestellt, Platz mit Reserve geprüft, ausgetauscht erst nach vollständiger Prüfung und Bestätigung | 17.5 |
| Freigabe | `tools/release prepare/verify/verify-published` im echten Releaseweg (ohne Signatur) geprüft; kopierbare Befehle, Herausgeber-Checkliste und Abnahmeliste in [release-v0.1.md](release-v0.1.md) | 26 |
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
- **Referenzlast:** läuft, Ergebnisse folgen in diesem Bericht.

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
  9,2-fach, neu 2,2-fach der Tabelle). Der 2-GB-Lauf erzwingt einen Neuaufbau unter
  Last.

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
| T25 | frische Installation nach README durch den Herausgeber (Abnahme v0.1) |
| T26 | RAM je Abwahl S0/S6/S7; Referenzlast und 2-GB-Auswahl S9 |
| T27, T28, T30 | S0/S3, Releaseweg S9; Signatur, Draft und Veröffentlichung durch den Herausgeber |

## Bewusst offen

- Betrieb nur mit IPv4 ist unter Referenzlast nicht getestet (V-S9-4).

## Entscheidungen des Herausgebers (5. Dezember 2026)

- **V-S9-1 A:** v0.1 wird erst signiert, wenn die 24-Stunden-Referenzlast und der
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

## Abnahme durch den Herausgeber

- **Browserprüfung (5. Dezember 2026, erledigt):** Die drei Verwaltungsbereiche,
  Nextcloud und Etherpad auf dem Testserver sind ohne Befund.
- **Offen:** Signieren und Abnahme auf frischer VM nach
  [release-v0.1.md](release-v0.1.md), dabei Vollbackup im Browser herunterladen und
  lokal prüfen.
