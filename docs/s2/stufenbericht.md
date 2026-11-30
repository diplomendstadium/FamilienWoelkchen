# Stufenbericht S2 – Eigene Verwaltung

Stand: 30. November 2026. Geprüft in lokalen VMs mit Testbuilds (SPEC.md 22.3);
nichts auf einem vServer, keine Freigabe. Gelesen wurden SPEC.md 0, 3.4, 5.2, 7, 8,
10.1, 16.1 und 21 sowie die betroffenen Tests aus 23. Die S1-Vorschläge V1 bis V7
wurden vor Beginn in SPEC.md eingearbeitet (Commit `23f30f3`).

## 1. Erreichter Umfang

| Bereich (SPEC.md) | Umsetzung | Ort |
|---|---|---|
| Drei getrennte Anmeldedomänen (7.1, 5.2) | `admin.`, `mail.`, `vpn.` als eigene systemd-Instanzen unter `fw-admin`, `fw-mail`, `fw-vpn`; je eigene SQLite-Datenbank, eigener Sitzungsspeicher im RAM, eigenes Cookie `__Host-fw-<zugang>`; Socket-Aktivierung (`root:caddy` 0660), Dienst ohne Netzwerk (`PrivateNetwork`), ohne Capabilities | `internal/verwaltung`, `internal/install/vorlagen/verwaltung@.*` |
| Initialpasswörter (7.1, 9.4) | je Zugang 32 Zufallszeichen aus 56 Zeichen (etwa 186 Bit), in Vierergruppen; einmalig im Terminal mit angehaltener Fortschrittsanzeige, Bestätigung „notiert“, danach Bildschirm und Rücklaufpuffer geleert; ohne Terminal nur über ausdrücklichen Dateideskriptor `--zugangsdaten-fd`, sonst Abbruch vor jeder Änderung; erst ausgeben, dann speichern; Wiederholung rotiert nichts | `internal/install/verwaltung.go`, `internal/zugang` |
| Erstwechsel (7.1) | nach dem Initialpasswort nur Passwortwechsel, dann TOTP-Einrichtung; Regeln: mindestens 20 Codepoints, höchstens 1.024 Byte, gültiges UTF-8, anders als das bisherige; keine Zeichenklassenregeln | `internal/konto/passwort.go` |
| Argon2id (7.2) | `golang.org/x/crypto/argon2`, 64 MiB, t=3, p=1, PHC-Format mit Version, zufälliges Salt; Prüfwerte unter 19 MiB/t=2 gelten als ungültig; systemweit höchstens eine Prüfung gleichzeitig (gemeinsame `flock`-Sperre der drei Dienste), höchstens 3 s Warten, danach Bitte um neuen Versuch; Speicher danach zurückgegeben | `internal/konto`, `internal/verwaltung/gate.go` |
| TOTP und Codes (7.3) | `pquerna/otp` (RFC 6238, SHA-1, 6 Stellen, 30 s, ±1 Schritt); QR-Code lokal erzeugt, Seed zusätzlich als Text; Seeds mit XChaCha20-Poly1305 verschlüsselt, Schlüssel getrennt von der Datenbank über systemd-Credentials; atomare Sperre jedes Zeitschritts; erkannte Uhrabweichung des Geräts (bis 5 min) wird erklärt, nie akzeptiert; genau zehn Codes à 140 Bit, nur SHA-256-Prüfwerte, Aktivierung von Seed und Codes in einer Transaktion, Verbrauch atomar genau einmal; Ersetzen, Entfernen (danach Pflicht zur Neueinrichtung) und Neuerzeugung nur mit frischer Bestätigung | `internal/konto`, `internal/verwaltung/handlers.go` |
| Root-Notfallbefehl (7.3) | `familienwoelkchen account-reset admin\|mail\|vpn\|nextcloud-hausmeister`: nur root, nur interaktiv im Terminal, Bestätigung durch Eintippen des Zugangsnamens; neues Initialpasswort, Prüfwert, Seed, Codes und alle Sitzungen ungültig, Erstwechsel und TOTP-Einrichtung erzwungen; Ereignis `ACCOUNT_EMERGENCY_RESET` auch ohne Broker; kein Web-, API- oder Brokerweg; schreibt die Datenbank als Dienstkonto (Kindprozess), nie als root | `cmd/familienwoelkchen/verwaltung.go`, `internal/zugang` |
| Sitzungen und Websicherheit (7.4) | 256-Bit-Tokens, serverseitig nur SHA-256; Cookie `__Host-`, Secure, HttpOnly, SameSite=Strict, Path=/, ohne Domain und Laufzeit; 30 min Inaktivität, 8 h absolut, Zwischenstufen 10 min; Sitzungswechsel nach Anmeldung, Passwort- und Faktoränderung; Passwort- und Faktoränderung sowie Notfallbefehl beenden alle anderen Sitzungen (Versionszähler, auch prozessübergreifend); CSRF-Token je Sitzung, Double-Submit-Token vor der Anmeldung, Origin- und `Sec-Fetch-Site`-Prüfung, nur Formular-POST, strenge Felder (unbekannt oder doppelt abgelehnt), 16 KiB je Formular; Hostheader-Prüfung; CSP ohne Skripte und ohne fremde Quellen, `no-store`; frische Bestätigung (Passwort und Faktor, 5 min) für Faktor- und Codeänderungen; Sperre je Sitzung gegen parallele Anfragen | `internal/verwaltung` |
| Anmeldeschutz (7.5) | nur RAM; je Quelle 5/min, Burst 5, IPv6 je /64, IPv4 je Adresse; dienstweit 30/min, nach Neustart nur 5; Konto-Backoff ab dem 5. Fehlversuch (1 s, verdoppelt, höchstens 30 s, verfällt nach 30 min); getrennte Klasse für den WireGuard-Tunnel (eigene Grenzen je Peer und dienstweit); höchstens 10.000 Einträge je Klasse, LRU, 30 min Leerlauf; Clientadresse nur aus dem von Caddy ersetzten Header `X-FW-Client-IP` | `internal/schutz` |
| Typisierte Ereignisse (8.2, 16.3, 21.1) | fester Katalog mit deutschen Titeln, Erklärungen und Abhilfen; Komponente aus Allowlist und aus der Identität des Aufrufers; unbekannte Codes → `EVENT_UNBEKANNT`, kein Freitext; Zusammenfassung mit erstem/letztem Auftreten und Anzahl, 90 Tage, höchstens 5.000 Zeilen; Brokeroperationen `ereignis.melden` und `ereignisse.liste` | `internal/ereignis`, `internal/broker` |
| Adminübersicht (16.1, Anteil S2) | Zustand der neun Dienste und der Installation über den Broker, Ereignisse mit Abhilfe; Brokerausfall wird erklärt, Anmeldung bleibt möglich; `/api/v1/sitzung`, `/api/v1/status`, `/api/v1/ereignisse` (lesend) | `internal/verwaltung/uebersicht.go` |
| Startseite und Oberfläche (10.1, T22) | statische dunkle Startseite unter Hauptdomain und `www.` mit Hinweistext und Links zu admin, mail, vpn; gemeinsames Stylesheet, keine Skripte, keine fremden Ressourcen; Kontraste aller Textfarben mindestens 8,2:1 (WCAG AAA verlangt 7:1); Status nie nur über Farbe (Zeichen ✓ ! ✗ und Text); native Formulare, sichtbarer Fokus; deutsche Zeitangaben in Europe/Berlin | `internal/verwaltung/web`, `internal/install/verwaltung.go` |
| Lizenzpflichten (5.4) | Releasewerkzeug legt `THIRD_PARTY_NOTICES.txt` mit Lizenz- und NOTICE-Texten der Go-Toolchain und aller einkompilierten Module ins Programmarchiv; ohne Lizenzdatei bricht die Freigabe ab | `cmd/fw-release/notices.go` |

Neue Abhängigkeiten (Begründung und Lizenzen in [DEPENDENCIES.md](../../DEPENDENCIES.md)):
`modernc.org/sqlite` v1.63.0 mit seinen Laufzeitmodulen, `github.com/pquerna/otp` v1.5.0
mit `github.com/boombuler/barcode` v1.1.0. Die S0-Auflage, den Pflegezustand von
`pquerna/otp` zu prüfen, ist erfüllt: nicht archiviert, letzte Sicherheitskorrektur
im Dezember 2024 („Ensure the entire secret is random“, in v1.5.0 enthalten), keine
OSV-Meldung für die drei Module. Die Seeds erzeugt FamilienWölkchen ohnehin selbst
aus `crypto/rand`.

## 2. Testnachweise

**Go-Tests** (`tools/test`, zusätzlich mit Race-Detektor für die nebenläufigen
Pakete): `konto` 11, `schutz` 7, `verwaltung` 14, `ereignis` 4, `broker` 3 Testfunktionen
neu oder erweitert, darunter:

- RFC-6238-Testvektor, Replay (gleicher und älterer Schritt), Toleranz ±1, erkannte
  Uhrabweichung; paralleler Verbrauch desselben Codes aus zwei Datenbankverbindungen
  und über acht gleichzeitige Anmeldungen: jeweils genau ein Erfolg (T05);
- Erstwechsel-Regeln, Stufensperren (vor Erstwechsel und vor TOTP keine Übersicht,
  kein Konto, keine API), Abbruch hinterlässt keine vollwertige Sitzung (T04);
- CSRF, fehlender oder fremder Origin, `Sec-Fetch-Site: cross-site`, fremder Host,
  falscher Content-Type, unbekanntes oder doppeltes Feld, übergroßer Body, PUT (T07);
- Cookie-Attribute, Sitzungsablauf 30 min und 8 h, Passwortänderung beendet andere
  Sitzungen, Notfallzurücksetzung beendet alle Sitzungen und macht Codes ungültig (T35);
- frische Bestätigung, Ersetzen und Entfernen des Faktors, Codeersetzung (T05);
- IPv6-/64-Bündelung, dienstweite Grenze, Tunnelkontingent bei ausgeschöpftem
  öffentlichem Kontingent, Kontobackoff begrenzt und verfallend, Tabellengrenze (T07);
- getrennte Oberflächen: Adminsitzung und Adminpasswort öffnen die Mailverwaltung
  nicht; Brokerausfall; Broker lehnt gefälschte Root-Ereignisse und Komponentenargumente ab;
- Programmarchiv enthält die Lizenzhinweise (u. a. NOTICE von `pquerna/otp`).

**Laborabnahme** `docs/s2/labor/abnahme.sh` in einem Lauf auf frischer Ziel-VM mit dem
Build von Commit `13bf592`: **0 Fehler**.

| Nachweis | Ergebnis |
|---|---|
| Nichtinteraktiv ohne Ausgabekanal | Exitcode 2, keine Paket-, Datei- oder Kontoänderung |
| Interaktive Erstinstallation im Pseudoterminal (Fingerprint, SSH-Bestätigung aus zweiter Verbindung, Passwortkasten, „notiert“) | Exitcode 0, Einrichtung 0:49 min nach 0:16 min Vorprüfung; Anzeige während des Kastens angehalten; danach Bildschirm und Rücklaufpuffer geleert |
| Von außen über Caddy, Pebble-TLS und `oathtool` als unabhängige TOTP-Implementierung (`verwaltung-pruefen.py`) | 60 von 60: Startseite und Kopfzeilen, Hostheader, Ersteinrichtung admin und mail, QR `no-store`, Codes nur einmal, CSRF/Origin, Trennung der Oberflächen, Replay, Wiederherstellungscode genau einmal, gefälschter Clientadress-Header wirkungslos, Tunnelkontingent, Notfallzurücksetzung, Brokerausfall, Neustart |
| Rechte und Sandbox | Datenverzeichnisse `fw-<zugang>` 0700, Schlüssel `root` 0600, Sockets `root:caddy` 0660; CapEff 0, NoNewPrivs, Seccomp, nur Loopback; als `fw-admin` weder Schlüsseldatei noch fremde Datenbank lesbar, `/etc` schreibgeschützt; `fw-mail` öffnet den Adminsocket nicht; `systemd-analyze security` 0.5 SAFE |
| Wiederholung | Exitcode 0, keine Dienstneustarts (gleiche PIDs), Schlüssel unverändert, keine neuen Initialpasswörter |
| Notfallbefehl | ohne root, ohne Terminal, mit falscher Bestätigung und über den Broker abgelehnt; korrekt ausgeführt: alte Sitzung, altes Passwort, altes Seed und alte Codes ungültig, Ereignis im Adminbereich, Mailzugang unberührt |
| Speicher | nach dem Start je Dienst 4–6 MiB anonym; Spitze während einer Passwortprüfung 83 MiB, danach 8 MiB |
| Lizenzhinweise | `THIRD_PARTY_NOTICES.txt` im Archiv und unter `/opt` installiert |
| S1-Basishostprüfung als Regression | 57 von 57 |
| Rohlog-Test (Anmeldeversuche an allen drei Oberflächen mit markierter Quelladresse, Benutzername, Passwort, User-Agent, gefälschten Proxy-Headern und Code; Neustart) | 0 Treffer im Dateisystem und auf dem Rohdatenträger einschließlich SQLite-WAL; Positivkontrolle 119; Suchmuster gegen synthetische Zeilen geprüft (6 von 6 erkannt, Hex-Fallen ausgeschlossen) |

Zusätzlich vor der Abnahme: Rücknahme einer unbestätigten Firewall-/SSH-Änderung im
neuen Ablauf (Exitcode 12, Firewall leer) und Fortsetzen der Installation danach.

**Im Labor gefundene und behobene Fehler:**

1. Der Broker wurde beim ersten Ereigniszugriff mit SIGSYS beendet: SQLite ruft als
   root `fchown` auf, das der Filter `~@privileged` sperrt. Jetzt ausdrücklich erlaubt
   (ohne `CAP_CHOWN` kein Eigentümerwechsel möglich).
2. Jeder Verwaltungsdienst berechnete beim Start einen Dummy-Prüfwert mit 64 MiB
   außerhalb der systemweiten Sperre und behielt den Speicher; beim Booten drei
   gleichzeitige Spitzen. Jetzt ein zufälliger Prüfwert ohne Berechnung (4–6 MiB nach dem Start).
3. Erstwechsel und Bestätigung des eigenen neuen TOTP-Geheimnisses zählten als
   Rateversuche und schöpften das Kontingent der Ersteinrichtung aus.
4. Der Konto-Backoff verfiel nie; jetzt nach 30 Minuten ohne Fehlversuch.
5. Parallele Anfragen derselben Sitzung (Seite und QR-Bild) konnten Sitzungsfelder
   gleichzeitig ändern; jetzt Sperre je Sitzung.
6. Seit S1 fehlten im Programmarchiv die Lizenztexte der einkompilierten BSD-Module
   (Hinweispflicht bei Binärweitergabe); mit S2 kamen MIT-Module und eine Apache-NOTICE
   hinzu. Jetzt `THIRD_PARTY_NOTICES.txt`; der Installer lässt die Datei zu.

Fehler in Laborskripten (Rechte des Protokolls, FIFO-Schreiber hielt SSH offen,
Replay-Test über eine Zeitschrittgrenze, Argumentweitergabe) sind behoben und betrafen
das Produkt nicht.

## 3. Grenzen der Nachweise

- **Tunnelkontingent nur simuliert:** WireGuard folgt mit S6; im Labor gilt
  198.51.100.3 per Laborprofil als Tunnelquelle. In Releasebuilds ist die Liste der
  Tunnelnetze bis S6 leer, das Tunnelkontingent also noch wirkungslos.
- **IPv6-/64-Bündelung** nur in Go-Tests; das Labor hat nur IPv4.
- **T22 ohne echten Browser:** Nachweis über CSP ohne fremde Quellen und ohne Skripte,
  Prüfung des HTML auf fremde Verweise, berechnete Kontraste und native Formulare.
  Eine Browsernetzprüfung mit Tastaturbedienung und schmaler Ansicht steht aus.
- **Benachrichtigung bei `ACCOUNT_EMERGENCY_RESET`** (7.3, 16.4): Das Ereignis entsteht
  und erscheint im Adminbereich; die Mail folgt mit den Benachrichtigungen (S3) und
  dem Mailweg (S8).
- **`nextcloud-hausmeister`** im Notfallbefehl meldet bis S4 „noch nicht enthalten“.
- **Speicherbudget:** Verwaltung, Caddy und Broker brauchen zusammen etwa 110 MiB im
  Leerlauf, während einer Passwortprüfung kurzzeitig etwa 175 MiB; das Planungsbudget
  (SPEC.md 20.1) nennt ungefähr 160 MiB (Vorschlag V4).
- Die Adminübersicht zeigt in S2 Dienste, Installation und Ereignisse; Kennzahlen,
  Selbsttest und weitere Statusangaben aus 16.1 folgen mit S3.

## 4. Hinweise ohne Änderungsbedarf an SPEC.md

- Benutzername aller drei Zugänge ist `hausmeister` (7.1); unbekannte Namen kosten
  dieselbe Argon2-Prüfung und erhalten dieselbe Meldung.
- Die Oberflächen kommen ohne JavaScript aus; die CSP verbietet jedes Skript, sodass
  eingeschleustes HTML im Browser kein JavaScript ausführen kann.
- Die Datenbanken nutzen `secure_delete`, damit gelöschte Prüfwerte nicht in freien
  Seiten liegen bleiben.

## 5. Vorschläge und offene Produktfrage (brauchen Zustimmung)

**F1 Schnittstelle /api/v1 für Zustandsänderungen (SPEC.md 21.2).** 21.2 plant
versionierte APIs mit JSON-Schema für Mutationen. S2 setzt Änderungen als
Formular-POST der Oberfläche mit denselben Schutzschichten um (Sitzung, CSRF, Origin,
strenge Felder, Größengrenze) und bietet unter `/api/v1` nur lesende Endpunkte.
- **A:** Mutationen als Formular-POST der Oberflächen; `/api/v1` bleibt lesend und
  wird nur dort um JSON-Mutationen erweitert, wo ein Programm sie braucht (etwa
  Jobstatus). SPEC.md 21.2 wird entsprechend formuliert.
- **B:** Zusätzlich jede Zustandsänderung als JSON-Endpunkt.
- **Empfehlung: A.** Weniger Angriffsfläche, kein zweiter Weg mit eigenen
  Fehlerquellen, und die Oberfläche braucht kein JavaScript.

**V1 README Teil 2: Bedienung der Verwaltung.** Ergänzen: drei Bereiche mit eigenem
Passwort und Faktor, erste Anmeldung (Erstwechsel, TOTP mit QR oder Text, zehn
Codes), geeignete Apps (KeePassXC, Authenticator-Apps), Verlust des Faktors
(Wiederherstellungscode, dann ersetzen), Notfallbefehl, nichtinteraktive Installation
mit `--zugangsdaten-fd`. **Empfehlung:** so aufnehmen.

**V2 Was als Passwort-/Faktorversuch zählt (SPEC.md 7.5).** Vorschlag: Anmeldung
(Passwort und Faktor), frische Bestätigung und Passwortänderung (aktuelles Passwort)
zählen; Erstwechsel in der Einrichtungssitzung und die Bestätigung des eigenen neuen
TOTP-Geheimnisses nicht (kein Rateversuch gegen ein bestehendes Geheimnis; den Aufwand
begrenzt die Argon2-Sperre). **Empfehlung:** so in 7.5 aufnehmen.

**V3 Konkreter Konto-Backoff (SPEC.md 7.5).** „Begrenzter Backoff“ als Werte: ab dem
fünften Fehlversuch in Folge 1 s, verdoppelt bis höchstens 30 s, Zähler verfällt nach
30 Minuten ohne Fehlversuch, getrennt für öffentliche und Tunnelanmeldungen.
**Empfehlung:** so aufnehmen.

**V4 Speicherbudget Verwaltung, Schutzschichten und TLS (SPEC.md 20.1).**
- **A:** Budget auf ungefähr 192 MiB anheben; Argon2id bleibt bei 64 MiB (gemessen
  0,12 s je Prüfung). Gesamtbedarf aus S0 (höchstens 1.378 MiB auf 4 GB, 1.065 MiB
  auf 2 GB) lässt dafür Raum; S9 bestätigt mit Referenzlast.
- **B:** Argon2id auf 46 MiB, eine Iteration senken (OWASP-Mindestempfehlung), um bei
  160 MiB zu bleiben.
- **Empfehlung: A.** Die Spitze tritt systemweit nur einmal gleichzeitig und nur
  während einer Anmeldung auf; die stärkeren Parameter schützen gestohlene Prüfwerte besser.

**V5 Initialpasswortformat (SPEC.md 7.1).** 32 Zufallszeichen ohne verwechselbare
Zeichen in Vierergruppen mit Bindestrich (39 Zeichen); „mindestens 32 Zeichen“ ist
damit erfüllt. Nur zur Kenntnis; Änderung von 7.1 nicht nötig.

Statusangaben in SPEC.md, README.md (Teil 1), DEPENDENCIES.md und die Messwerte in
SPEC.md 7.2 und 20.1 sind eigenständig nachgeführt; PROMPT.md braucht keine Änderung.

**Entscheidung des Herausgebers (30. November 2026):** F1 A, V1, V2, V3 und V4 A wie
empfohlen angenommen, V5 zur Kenntnis; eingearbeitet in SPEC.md 7.5, 20.1 und 21.2
sowie README Teil 2. Der Plan für S3 mit drei Teilpaketen ist angenommen.

## 6. Plan für S3 – Betrieb und Sicherungsgrundlage

Umfang laut SPEC.md 22.2: Jobengine, Speicherautomat, Metriken, Selbsttests,
Benachrichtigungen, Live-Diagnose, tägliche Updatepipeline (U1 signiert mit
Verzögerung, U2 im Komponentenrahmen), Lückenabgleich, kleine Backups,
Backup-Erinnerung und Restoregrundlage. S3 ist die größte Stufe; Vorschlag zur
Aufteilung mit je einem Zwischenbericht:

1. **Teilpaket A – Betriebskern:** Jobautomat (21.3) mit Heartbeat für die
   Fortschrittsanzeige, Festplattenschutz D0–D4 mit Reservierungen (19), Minutenmetriken
   und die drei Anzeigen (16.1), Selbsttest-Job (16.2), Fehlerübersicht mit „behoben“,
   `familienwoelkchen diagnose` (8.2) und Benachrichtigungsgrundlage (16.4, Zustellung
   ins Sammelpostfach erst mit S8).
2. **Teilpaket B – Updates:** U1-Pipeline mit SSH-Signatur, Verzögerung ab erstem
   Sichten, 30-Tage-Obergrenze, Sofortinstallation und Wartungscheckpoint; U2 über
   APT im Komponentenrahmen; Entscheidung über `unattended-upgrades` (Vorschlag aus
   S1); Lückenabgleich mit osv.dev (18.5, T36); Tests T08 und T31.
3. **Teilpaket C – Sicherung:** kleine verschlüsselte Benutzerbackups mit
   48-Stunden-Frist (`filippo.io/age`), Backup-Erinnerung, Restoregrundlage für die
   Verwaltungs- und Ereignisdatenbanken (17), Test T20 im kleinen Maßstab.

Dazu die offenen Punkte aus Abschnitt 3: Browsernetzprüfung für T22 und die
Benachrichtigung bei der Notfallzurücksetzung.
