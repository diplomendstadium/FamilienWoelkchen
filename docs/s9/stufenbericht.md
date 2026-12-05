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
| Referenzlast | Labortreiber [labor/last.py](labor/last.py) als Dienst auf dem Testserver: drei Nextcloud-Konten (Sync kleiner Dateien, stündlich 300 MB hoch/runter), drei Etherpad-Editoren, zwei VPN-Geräte (normal und Tor) mit DNS-Last, Mail ein/aus mit IMAP-Abruf, Verwaltungsaufrufe; Spitzenlastfälle Angriff, Listenaktualisierung, Dateiscan, Wartungsjob, Softwareupdate, Absturztest, Vollbackup, Neustart | 20.2, T26 |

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
| T22 | S1 bis S3; Browserprüfung der Oberflächen durch den Herausgeber |
| T25 | frische Installation nach README durch den Herausgeber (Abnahme v0.1) |
| T26 | RAM je Abwahl S0/S6/S7; Referenzlast und 2-GB-Auswahl S9 |
| T27, T28, T30 | S0/S3, Releaseweg S9; Signatur, Draft und Veröffentlichung durch den Herausgeber |

## Bewusst offen

- Das Referenzprofil nennt etwa 20 GB synthetische Dateien. Auf 40 GB Platte lässt
  der Plattenplan ein Nextcloud-Volume von etwa 15 GB zu; die Referenzlast arbeitet
  mit 11 GB (siehe V-S9-2).
- Die Verwaltungsseiten werden unter Last ohne Anmeldung gemessen (Anmeldeseite); für
  angemeldete Seiten fehlt dem Agenten ein zweiter Faktor (siehe V-S9-3).

## Vorschläge an den Herausgeber

**V-S9-1 Zeitpunkt der Signierung.** SPEC.md 22.2 verlangt für S9 die 24-Stunden-
Referenzlast und den Nachweis der 2-GB-Auswahl vor der Freigabe. Der 24-Stunden-Lauf
endet am 6. Dezember vormittags, der 2-GB-Lauf frühestens am Abend.
- **A:** v0.1 erst signieren, wenn beide Läufe bestanden sind (SPEC-konform).
- **B:** v0.1 nach dem 24-Stunden-Lauf signieren; den 2-GB-Nachweis nachreichen und
  die 2-GB-Auswahl bis dahin in README und Freigabenotizen nicht als unterstützt
  nennen (Änderung von SPEC.md 22.2: Nachweis wandert zu v0.2).
- **C:** sofort signieren, Lastnachweise nachreichen (widerspricht SPEC.md 22.2).

Empfehlung: **A**; B, falls die Zeit drängt.

**V-S9-2 Datenmenge der Referenz.** SPEC.md 20.2 nennt etwa 20 GB synthetische
Dateien auf einem 40-GB-Server. Der Plattenplan (4 GiB Reserve, Programme,
Updates, Etherpad, Mail) lässt dort ein Nextcloud-Volume von etwa 15 GB zu.
- **A:** SPEC.md 20.2 auf „Nextcloud-Volume weitgehend gefüllt (auf 40 GB etwa
  11 bis 14 GB)“ ändern; der laufende Test erfüllt das.
- **B:** Referenzlast zusätzlich auf einem Server mit 80 GB wiederholen (ein
  weiterer Testserver des Herausgebers).
- **C:** den Plattenplan verkleinern (weniger Reserve), um 20 GB zu ermöglichen.

Empfehlung: **A**.

**V-S9-3 Antwortzeit angemeldeter Verwaltungsseiten.** Der Agent hat keinen zweiten
Faktor der Verwaltungszugänge des Testservers und misst deshalb die Anmeldeseiten.
- **A:** Der Agent setzt auf dem Testserver mit `account-reset vpn` den
  VPN-Verwaltungszugang zurück, richtet ihn mit eigenem TOTP neu ein und misst
  angemeldete Seiten unter Last; dein bisheriger Zugang dort ist danach ungültig
  (der Server wird ohnehin zurückgesetzt).
- **B:** Du misst während der Last im Browser (Entwicklerwerkzeuge, Netzwerk).
- **C:** Die Messung der Anmeldeseiten genügt.

Empfehlung: **A**.

**V-S9-4 Durchlauf nur mit IPv4.** SPEC.md 20.2 verlangt je einen Durchlauf mit
IPv4/IPv6 und nur mit IPv4. Ein Server ohne IPv6 darf keine AAAA-Einträge haben
(Vorprüfung).
- **A:** Den 2-GB-Lauf als IPv4-only-Lauf fahren: du entfernst vorher die
  AAAA-Einträge der Testdomain, der Agent stellt mit `--ipv6 nein` um.
- **B:** Einen eigenen IPv4-only-Lauf auf einer lokalen KVM-VM (Labornetz).
- **C:** Die vorhandenen IPv4-only-Nachweise aus S1 (Installation, T29) genügen.

Empfehlung: **A** (spart einen Lauf).

## Abnahme durch den Herausgeber

Signieren und Abnahme nach [release-v0.1.md](release-v0.1.md); Browserprüfung der
drei Verwaltungsbereiche, von Nextcloud und Etherpad; Vollbackup im Browser
herunterladen und lokal prüfen.
