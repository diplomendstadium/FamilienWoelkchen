# S0 Teilpaket C: Nachweise der kritischen Schnittstellen und Ressourcenmessung

Stand: 30. November 2026. Status: **abgeschlossen. Der Herausgeber hat am
30. November 2026 entschieden: E-C1 Option B (kein erzwungener Passwortwechsel in
Nextcloud), E-C2 bis E-C10 jeweils die Empfehlung.** Die Ergebnisse sind in SPEC.md,
DEPENDENCIES.md und `release/component-frame.json` übernommen.

Alle Nachweise liefen isoliert in einer lokalen Labor-VM. Skripte, Prototypen und
Rohmesswerte liegen unter [labor/](labor/) (Übersicht in
[labor/README.md](labor/README.md)); die Prototypen sind kein Produktcode und
nicht Teil einer Freigabe.

## 0. Testumgebung

| Punkt | Wert |
|---|---|
| Wirt | Debian 13.8, QEMU/KVM, Benutzer ohne Root-Rechte |
| VM | offizielles `debian-13-genericcloud-amd64.qcow2` (SHA512 gegen cloud.debian.org geprüft), 2 vCPU, 4096 MiB bzw. 2048 MiB RAM, 20 GiB Platte, kein Swap, nur IPv4 (User-NAT) |
| Komponenten | genau die Versionen aus `release/component-frame.json`: Postfix 3.10.13, Dovecot 2.4.1, Tor 0.4.9.15, unbound 1.26.2, chrony 4.6.1, MariaDB 11.8.9, PHP 8.4.28, APCu 5.1.24, Caddy 2.11.9, Node.js 26.13.1, Nextcloud 35.0.3, Etherpad 3.3.22 |
| Bezug geprüft | Caddy- und NodeSource-Schlüssel mit den Fingerprints aus dem Rahmen; Nextcloud-Archiv: „Good signature“ mit `28806A878AE423A28372792ED75899B9A724937A` |
| Zusätzlich im Labor | Valkey 8.1.1 und php8.4-redis 6.2.0 (für E-C2), dns-root-data, swaks, python3-dkim (nur Prüfwerkzeuge) |
| Go-Prototypen | Milter mit go-milter v0.5.0 und go-msgauth v0.7.1; DNS-Filter mit dnsproxy v0.86.0, urlfilter v0.23.4, miekg/dns v1.1.72, gebaut mit go1.27.4 (E-B5). dnsproxy verlangt `go 1.26.8`; Debians Go 1.24 kann es nicht bauen |

## 1. Entscheidungen (angenommen: E-C1 Option B, sonst jeweils die Empfehlung)

### E-C1 Erzwungener Erstwechsel in Nextcloud

Nextcloud 35.0.3 hat keinen eingebauten Zwang zum Passwortwechsel: der Kern kennt
keine solche Einstellung, und `password_policy` 7.0.0 bietet nur ein Ablaufdatum, das
die Anmeldung mit dem Hinweis auf „Passwort vergessen“ sperrt. Diese Funktion ist bei
uns abgeschaltet (SPEC.md 10.2). Nach SPEC.md 10.2 ist deshalb eine kleine
Integrationsapp nötig. Der Prototyp [labor/fw_erstwechsel](labor/fw_erstwechsel)
nutzt nur unterstützte Schnittstellen:

- globale Middleware (`registerMiddleware(…, global: true)`) für alle
  AppFramework-Controller von Kern und Apps, also auch Seiten, OCS v1/v2, Login-Flow
  und App-Passwörter;
- ein Sabre-Plugin über `SabrePluginAddEvent` für WebDAV, CalDAV und CardDAV;
- eine eigene Wechselseite mit `#[NoTwoFactorRequired]`. Dadurch kommt der Wechsel
  vor der TOTP-Einrichtung, in der Reihenfolge, die SPEC.md 10.4 verlangt.

Sperrkennzeichen ist die Benutzereinstellung `fw_erstwechsel/required`; die
Verwaltung setzt sie per `occ user:setting` bei Anlage und nach jedem Zurücksetzen.

Ergebnis ([labor/nc-erstwechsel-test.sh](labor/nc-erstwechsel-test.sh)), alle 20 Fälle wie erwartet:

| Zugriff mit gesetztem Kennzeichen | Ergebnis |
|---|---|
| App-Token: WebDAV, CalDAV | 403 |
| App-Token: OCS v2 (Nutzer, Linkfreigabe anlegen, neues App-Passwort) | 403 |
| App-Token: OCS v1 | OCS-Statuscode 403 |
| Browser nach Login: TOTP-Einrichtung | Umleitung zur Wechselseite |
| Browser: Login-Flow-v2-Freigabe, Dateien | Umleitung (2FA bzw. Wechsel) |
| Wechsel mit 19 Zeichen | abgelehnt durch die native Passwortpolitik |
| Wechsel ohne CSRF-Token | 412 |
| Wechsel korrekt | Kennzeichen entfernt, weiter zur TOTP-Einrichtung |
| danach | Zugriffe normal; altes Passwort abgewiesen; Konten ohne Kennzeichen nie betroffen |

Nextcloud meldet für die App „App signature not found, skipping app integrity check“;
die Kernintegrität bleibt geprüft. Die App liegt in unserem signierten Programmarchiv
(U1).

- **A:** Integrationsapp nach diesem Muster in S4 umsetzen. Sie bindet die
  AGPL-lizenzierte Nextcloud-API (`OCP`) ein; vorgeschlagene Lizenz der App:
  AGPL-3.0-or-later. Die App prüft zusätzlich die Länge in Zeichen (`mb_strlen`),
  siehe Befund N3.
- **B:** keinen Zwang zum Wechsel und das Initialpasswort nur einmal anzeigen. Das
  widersprach der damaligen Fassung von SPEC.md 10.2.

Empfehlung war A. **Entscheidung des Herausgebers: B.** Nextcloud erzwingt keinen
Passwortwechsel; das zufällige Initialpasswort darf weiter genutzt werden, und die
Oberfläche empfiehlt den Wechsel. Die native TOTP-Erzwingung sperrt WebDAV und APIs
bis zur TOTP-Einrichtung weiterhin (N5). Die Längenprüfung zählt damit Bytes (N3);
SPEC.md 10.2 sagt das offen. Der Prototyp bleibt als Laborbeleg erhalten. Der
Erstwechsel der eigenen Verwaltungszugänge admin, mail und vpn (S2) ist davon nicht
betroffen.

### E-C2 Brute-Force-Schutz ohne gespeicherte IP-Adressen

Ohne Redis-Cache speichert Nextcloud Fehlversuche mit Klartext-IP in
`oc_bruteforce_attempts` und Ratenbegrenzungen in `oc_ratelimit_entries`. Das ist im
Labor nachgewiesen und verstößt gegen SPEC.md 8.1. Nextcloud wählt das RAM-Backend
nur, wenn `memcache.distributed` genau `\OC\Memcache\Redis` ist (Quelltext
`lib/private/Server.php`).

Labortest mit Valkey 8.1.1 aus Debian (Unix-Socket, `save ""`, `appendonly no`,
`maxmemory 32mb`) und php8.4-redis:
- 0 Einträge in beiden Tabellen;
- die Daten liegen im RAM, mit gehashtem Schlüssel und 12 h TTL;
- nach einem Neustart von Valkey sind sie weg, und es wird kein Dump geschrieben;
- nach 10 Fehlversuchen je IP und Aktion antwortet Nextcloud mit 429;
- Speicherbedarf: 5 MiB.

Eine Verzögerung einzelner Versuche war im Labor nicht messbar, die Sperre nach
10 Versuchen schon.

- **A:** Valkey 8.1.1 (BSD-3-Clause) und php8.4-redis 6.2.0 (PHP-3.01) aus Debian
  aufnehmen, nur lokal per Unix-Socket und ohne Persistenz. Die Instanz kann später
  auch das Dateisperren übernehmen.
- **B:** den Nextcloud-eigenen Schutz abschalten und nur einen eigenen
  Schutz im Frontend nutzen. Caddy hat in der APT-Fassung keinen Ratenbegrenzer;
  der Schutz müsste neu gebaut werden.
- **C:** Datenbank-Backend mit regelmäßiger Löschung. Die IP-Adresse würde trotzdem
  gespeichert, das widerspricht SPEC.md 8.1.

**Empfehlung: A.** Der Komponentenrahmen enthält dafür jetzt zwei weitere Debian-Pakete
(`valkey`, Hauptversion 8, ab 8.1.1; `php-redis`, Hauptversion 6, ab 6.2.0).

### E-C3 Passwortverfahren für Postfächer unter Dovecot 2.4.1

Messung mit `doveadm auth test` (passwd-file, 2 vCPU, je 60 Anmeldungen, 20 parallel):

| Verfahren | Parameter (Dovecot-Standard) | Zeit je Anmeldung | zusätzlicher RAM-Spitzenwert |
|---|---|---|---|
| ARGON2ID | m=65536 KiB, t=3, p=1 | 64 ms | +64 MiB |
| BLF-CRYPT | Kosten 12 (Standard 5 ist zu schwach) | 176 ms | ≈ 0 |
| SHA512-CRYPT | 5000 Runden | 4 ms | ≈ 0 |

ARGON2ID rechnet in Dovecot 2.4.1 seriell im auth-Prozess, nicht in den
auth-worker-Prozessen. Der Speicher bleibt deshalb auch bei 20 parallelen Anmeldungen
auf +64 MiB begrenzt, der Durchsatz auf etwa 15 Anmeldungen je Sekunde.

- **A:** ARGON2ID mit den Standardwerten. Das Verfahren ist speicherhart und hat
  einen festen RAM-Deckel. Ein Ansturm bremst nur die Anmeldungen; dagegen helfen die
  Anmeldegrenzen aus SPEC.md 7.5.
- **B:** BLF-CRYPT mit Kosten 12: ohne zusätzlichen Speicher, aber nicht speicherhart.
- **C:** SHA512-CRYPT: zu schwach für Offline-Angriffe.

**Empfehlung: A.**

### E-C4 Abgleich der DNS-Filterlisten

Gemessen wurde mit den sechs Standardlisten vom 30. November 2026, zusammen 46,6 MB,
1.853.551 Rohregeln. Normalisiert und dedupliziert bleiben 1.378.250 Regeln.

| Variante | RSS nach Laden | Spitze | Ladezeit |
|---|---|---|---|
| urlfilter-Engine, sechs Rohlisten | 380 MiB | 380 MiB | 1,2 s |
| urlfilter-Engine, dedupliziert | 319 MiB | 319 MiB | 1,4 s |
| urlfilter, dedupliziert, `GOGC=25` | 242 MiB | 243 MiB | 1,9 s |
| urlfilter, dedupliziert, `GOMEMLIMIT=200MiB` | 206 MiB | 219 MiB | 2,3 s |
| kompakte sortierte Tabelle (ein Bytepuffer + Offsets) | 71 MiB | 110 MiB | 0,13 s |
| kompakte Tabelle, `GOGC=50` | 46 MiB | 106 MiB | 0,16 s |

Einzellisten in der urlfilter-Engine: L1 41, L2 63, L3 14, L4 111, L5 27,
L6 213 MiB. Das Budget aus SPEC.md 20.1 beträgt 256 MiB für DNS und Filter zusammen;
unbound belegte dabei 10–21 MiB. Beim atomaren Wechsel auf ein neues Filterset
(SPEC.md 13.1) liegen altes und neues Set gleichzeitig im RAM. Mit der Engine wären
das 400–700 MiB.

- **A:** urlfilter nur zum Einlesen und Prüfen der Regeln verwenden (gepflegter
  Parser, SPEC.md 13.1). Der Abgleich läuft in einer kompakten, unveränderlichen
  Tabelle mit Binärsuche über den Namen und seine Elternnamen. Die Unterscheidung
  „genau dieser Name“ (Hosts-Format) und „mit Subdomains“ (`||name^`) bleibt
  erhalten. Der Wechsel kostet einmal rund 50–110 MiB.
- **B:** urlfilter-Engine mit Deduplizierung und `GOMEMLIMIT`. Das passt knapp,
  aber nicht für den atomaren Wechsel.
- **C:** kleinere Varianten der Listen als Standard nach SPEC.md 20.1, Punkt 3.
  Wichtigster Hebel wäre L6.

**Empfehlung: A.** Die Gesamtlizenz des DNS-Filterdienstes bleibt GPL-3.0, solange
urlfilter einkompiliert ist (DEPENDENCIES.md).

### E-C5 DNS für Tor-Peers

Der Prototyp [labor/dnsfilter](labor/dnsfilter) betreibt ein Profil „tor“ mit Tors
`DNSPort` als einzigem Upstream. Die Adresse ist als IP angegeben; es gibt keinen
Fallback und keinen Bootstrap über das Netz. Ergebnisse:
- Gesperrte Namen liefern NXDOMAIN aus der Liste.
- Bei gestopptem Tor kommt SERVFAIL, ohne Ausweichweg.
- nftables zählte für den Dienstbenutzer 0 Pakete an Ziele außerhalb von
  127.0.0.0/8.

Tor 0.4.9.15 beantwortet über `DNSPort` nur A und AAAA. MX, TXT und HTTPS liefern
NOTIMP, PTR liefert SERVFAIL. Browser kommen damit aus, weil sie ohne HTTPS-Eintrag
auf A/AAAA zurückfallen.

- **A:** Tors `DNSPort`. Tor-Peers bekommen nur A/AAAA; andere Typen zählen als
  Fehler. Es braucht keinen zusätzlichen Dienst.
- **B:** DoH über Tors SOCKS-Port. Damit gehen alle Typen, aber ein DoH-Anbieter
  wird nötig, der Hostname muss an eine feste IP gebunden werden, und Latenz und
  Bedarf steigen.

**Empfehlung: A.**

### E-C6 Hartes Plattenbudget für Nextcloud

Projektquoten lassen sich auf dem laufenden Root-Dateisystem nicht einschalten:
`tune2fs -O project,quota` meldet „may only be changed when the filesystem is
unmounted“, und das Debian-Cloud-Image hat die Funktion nicht. Deshalb wurde ein
vorab belegtes Loop-Volume geprüft ([labor/platte-loop-test.sh](labor/platte-loop-test.sh)):

| Prüfung | Ergebnis |
|---|---|
| `fallocate` 2 GiB | sofort 2049 MiB belegt, Host-frei sinkt entsprechend |
| volles Volume (`dd`) | ENOSPC im Volume, Host-frei unverändert |
| `mkfs.ext4` **ohne** `-E nodiscard` | gibt die Belegung frei (1025 → 33 MiB) |
| `fstrim` wie `fstrim.service` (`--listed-in /etc/fstab:/proc/self/mountinfo`), Volume nicht in fstab | Belegung bleibt (1025 MiB) |
| dasselbe mit fstab-Eintrag, oder `fstrim -a` | gibt die Belegung frei (bis 33 bzw. 51 MiB) |
| erneutes `fallocate` | stellt die Belegung wieder her |
| Nextcloud auf 700-MiB-Volume, Uploads à 100 MiB | 201 bis etwa 178 MiB frei, danach 507 „Insufficient space“; Lesen weiter 200; Statusseite normal |
| Upload ohne Längenangabe | 411, keine Teildatei |

Vorschlag für S2/S4:
- Volume als vorab belegte Datei, `mkfs.ext4 -m 0 -E nodiscard`, Einhängen mit
  `nodiscard,nosuid,nodev,noexec` über eine systemd-Mount-Unit, nicht über fstab.
- Ein Selbsttest vergleicht stündlich die belegten Blöcke mit der Dateigröße, belegt
  fehlende Bereiche mit `fallocate` nach und meldet einen Fehler, wenn das nicht geht.
- Kein eigenes Werkzeug ruft `fstrim -a` auf.

Ein Volume lässt sich im Betrieb vergrößern (`fallocate` + `resize2fs`), aber nicht
verkleinern.

**Empfehlung:** so umsetzen.

### E-C7 Zustellstatus der Mails ohne gespeichertes Log

- **A:** journald läuft mit `Storage=none` und `ForwardToSyslog=yes`. Ein eigener
  Empfänger an `/run/systemd/journal/syslog` wertet die Postfix-Zeilen
  `status=sent|bounced|deferred` mit Relay (LMTP = angenommen, sonst versendet) im
  RAM aus. Im Test wurden 2× angenommen, 3× lokal abgewiesen (unbekannter Empfänger
  und Rückläufer) und 1× extern abgewiesen gezählt. Ohne laufenden Empfänger geht die
  Zustellung normal weiter.
- **B:** `maillog_file` auf ein FIFO. Das wird verworfen: postlogd blockiert ohne
  Leser, und `systemctl restart postfix` lief in einen Timeout.

**Empfehlung: A.** Den Abgleich je Queue-ID und Empfänger legt S8 fest.

### E-C8 Zusätzlicher Nachweis der IPv6-Erreichbarkeit

Let's Encrypt bevorzugt bei A und AAAA die IPv6-Adresse. Nur bei einem
Verbindungs-Timeout versucht es dieselbe Prüfung erneut über IPv4
(https://letsencrypt.org/docs/ipv6-support/, gelesen am 30. November 2026). Eine
erfolgreiche Ausstellung für einen Namen mit A und AAAA beweist deshalb nur
IPv4-Erreichbarkeit, falls IPv6 gefiltert ist.

- **A:** Ist IPv6 aktiviert, verlangt die Vorprüfung einen zusätzlichen Prüfnamen
  nur mit AAAA, zum Beispiel `v6check.HAUPTDOMAIN`. Für ihn wird eine
  TLS-ALPN-01-Validierung gegen die Staging-Umgebung von Let's Encrypt ausgeführt;
  das Zertifikat wird nicht verwendet. Erfolg beweist eingehendes TCP 443 über IPv6.
  Das kostet einen zusätzlichen DNS-Eintrag in der Anleitung.
- **B:** Den IPv6-Status als „nicht nachgewiesen“ anzeigen und keinen eigenen
  Nachweis führen.

**Empfehlung: A.** Das ist ein Nachweis über eine bestehende Stelle und kein eigener
Prüfdienst (SPEC.md 9.2).

### E-C9 Komponentenauswahl für 2 GB RAM

Messung siehe Abschnitt 3. Das vollständige Profil mit allen wählbaren Komponenten
lief auf 2 GB ohne Swap, ohne OOM und ohne Neustart. Die Spitze lag bei 1065 MiB
belegt, mindestens 909 MiB blieben frei. Noch nicht enthalten sind die eigene
Verwaltung, Schutzschichten und TLS (Planbudget 160 MiB), weil es sie noch nicht gibt.

- **A:** Das 2-GB-Profil behält alle Komponenten (Etherpad, DNS-Filterlisten,
  Tor-Modus) mit den kleineren Einstellungen aus [labor/ram-profil.sh](labor/ram-profil.sh):
  MariaDB-Pufferpool 64 MiB, 4 PHP-Worker, Opcache 64 MiB, Etherpad-Heap höchstens
  256 MiB. Vorausgesetzt ist E-C4 A. S9 bestätigt das mit der eigenen Verwaltung.
- **B:** Im 2-GB-Profil Etherpad abwählen. Das spart 240–310 MiB.

**Empfehlung: A, unter dem Vorbehalt der S9-Messung.**

### E-C10 Korrektur der Planbudgets (SPEC.md 20.1)

Gemessen ist der anonyme Speicher je Dienst (cgroup `memory.stat`). Leerlauf und
Spitze unter Last stammen aus dem 4-GB-Lauf, der Wert in Klammern aus dem 2-GB-Lauf.

| Bereich | Planbudget | gemessen Leerlauf / Spitze | Vorschlag |
|---|---|---|---|
| Nextcloud/PHP und Webserver (PHP-FPM + Caddy) | ≈ 384 MiB | 82 / 123 MiB (2 GB: 26 / 116), dazu gemeinsamer Speicher für Opcache 96 MiB und APCu 32 MiB | unverändert |
| Nextcloud-Datenbank/Cache (MariaDB + Valkey) | ≈ 192 MiB | 118 / 170 MiB (2 GB: 124 / 126) | unverändert |
| Etherpad | ≈ 192 MiB | 264 / 337 MiB (2 GB: 237 / 306) | **auf ≈ 320 MiB anheben**; Heapgrenze 4 GB: 512 MiB, 2 GB: 256 MiB |
| DNS/Filter (kompakte Tabelle + unbound) | ≈ 256 MiB | 75 / 109 MiB | unverändert (Reserve für den Listenwechsel) |
| Tor | ≈ 96 MiB | 13 / 13 MiB | unverändert (`MaxMemInQueues 64 MB`) |
| Mailserver (Postfix, Dovecot, Milter) | ≈ 192 MiB | 14 / 86 MiB | unverändert |

**Empfehlung:** Etherpad auf etwa 320 MiB anheben, alle anderen Werte unverändert
lassen. Mit `--max-old-space-size=160` stürzte Etherpad unter der Lastprobe ab
(„JavaScript heap out of memory“, cgroup-Spitze 298 MiB). Eine zu knappe Heapgrenze
ist also schlechter als eine höhere.

## 2. Weitere Nachweise

### Nextcloud

- **N1 Passwortspeicherung:** Nextcloud speichert Kontopasswörter als
  `3|$argon2id$…`. `auth.storeCryptedPassword=false` wirkt nur für neue Tokens:
  - Ist der Wert `true`, schreibt jede Passwortanmeldung das Passwort verschlüsselt
    auch in **alle bestehenden** Tokens des Kontos, im Test auch in ein vorher
    passwortloses `occ`-Token.
  - Spätere Umstellung auf `false` lässt die alten Einträge stehen.
  - Folge: Der Wert muss direkt nach `maintenance:install` gesetzt werden, vor der
    ersten Anmeldung. Der Selbsttest prüft, dass
    `SELECT COUNT(*) FROM oc_authtoken WHERE password IS NOT NULL` 0 ergibt.
- **N2 Getrennte Mindestlängen:** Nextcloud setzt beide Werte nativ durch,
  mit `password_policy/passwordContexts=["account","sharing"]`,
  `minLength=20` und `minLength_sharing=12`. Ergebnisse:
  - Linkpasswort mit 11 Zeichen → 400 „at least 12 characters“; mit 12 Zeichen → 200.
  - Konto mit 19 Zeichen abgelehnt, mit 20 Zeichen angenommen.

  Die Standardwerte aus SPEC.md 10.2 gelten also, ohne Ersatz-Wert von 20 für Links.
- **N3 Länge in Bytes:** `LengthValidator` zählt mit `strlen`, also Bytes. Zehnmal
  „ä“ (20 Bytes) wird als 20-stelliges Kontopasswort angenommen. Bei ASCII stimmt das
  mit der Zeichenzahl überein. Mit E-C1 B gibt es keine Integrationsapp, die
  zusätzlich Zeichen zählt; SPEC.md 10.2 nennt die Byte-Zählung offen.
- **N4 TOTP-Rücksetzung:** Unterstützter Mechanismus:
  1. `occ twofactorauth:disable UID totp`,
  2. danach `occ user:auth-tokens:list` / `user:auth-tokens:delete UID ID` für jedes
     Token,
  3. die Erzwingung bleibt an; die nächste Anmeldung verlangt die Neueinrichtung
     (nachgewiesen).

  Wichtig: `occ` läuft mit eigenem APCu, und Nextcloud hält Tokens 10 s in diesem
  lokalen Cache. App-Passwort und alte Sitzung funktionierten deshalb sofort nach dem
  Löschen noch (207/200) und waren nach 21 s gesperrt (401). Der Broker wartet nach
  dem Widerruf mindestens 21 s oder lädt PHP-FPM neu, bevor er Erfolg meldet. Die
  erneute Passwort- und TOTP-Bestätigung des hausmeister erledigt die auslösende
  Oberfläche (S4).
- **N5 Native Sperren:** Mit erzwungenem 2FA lehnt Nextcloud das Kontopasswort an
  WebDAV und OCS ab (401). Bis TOTP eingerichtet ist, leiten alle Seiten zur
  2FA-Einrichtung um.
- **N6 Außenkontakte** ([labor/nc-aussenkontakte.sh](labor/nc-aussenkontakte.sh)).
  Getestet wurden alle Hintergrundjobs (erzwungen), `cron.php`, `occ setupchecks`,
  Admin-, Nutzer- und App-Seiten und eine Linkvorschau. Mitgeschnitten wurden die
  DNS-Abfragen über unbound und die neuen ausgehenden Verbindungen von `www-data`
  über nftables.
  - Standard: DNS für `nextcloud.com` (7), `apps.nextcloud.com` (6),
    `pushfeed.nextcloud.com` (4, Ankündigungen), `garm2.nextcloud.com` (2) und die
    Linkvorschau `example.org` (6); 15 ausgehende TLS-Verbindungen.
  - Mit [labor/nc-haertung.sh](labor/nc-haertung.sh): **0 DNS-Abfragen, 0
    Verbindungen.**
  - Systemwerte der Härtung: `has_internet_connection=false`,
    `appstoreenabled=false`, `updatechecker=false`, `reference_opengraph=false`,
    `lookup_server=""`, `knowledgebaseenabled=false`,
    `lost_password_link=disabled`.
  - Abgeschaltete Apps: `nextcloud_announcements`, `weather_status`,
    `updatenotification`, `survey_client`, `federation`, `sharebymail`,
    `files_trashbin`, `files_versions`, `firstrunwizard`, `support`, `app_api`,
    `recommendations`.

  Laut Quelltext gibt es weitere, nicht ausgelöste Ziele: `updates.nextcloud.com`,
  `lookup.nextcloud.com`, `surveyserver.nextcloud.com`,
  `push-notifications.nextcloud.com` und `download.nextcloud.com` (Ortsdaten der
  Fotos-App). Sie hängen an denselben Schaltern bzw. Apps. Der Prüfpasswortdienst
  (HIBP) ist mit `has_internet_connection=false` aus.
- **N7 Föderation:** `federatedfilesharing`, `cloud_federation_api` und
  `lookup_server_connector` sind in Nextcloud 35 dauerhaft aktiv und lassen sich
  nicht deaktivieren. Abgeschaltet wird über `files_sharing`:
  `outgoing/incoming_server2server_(group_)share_enabled=no` und
  `lookupServer(Upload)Enabled=no`; dazu ist die App `federation` deaktiviert.
  Ergebnisse:
  - Ausgehende Föderation → 403 „Sharing to remote users is not allowed“.
  - Eingehende OCM-Freigabe → 503 „Server does not support federated cloud sharing“;
    nichts gespeichert.
  - `/ocm-provider/` antwortet weiter mit Endpunkt und öffentlichem Schlüssel. Das
    ist eine Auskunft ohne Funktion; S4 entscheidet, ob Caddy den Pfad sperrt.
- **N8 Linkfreigaben:** Ohne Passwort → 403; Ablaufdatum später als 14 Tage → 404
  „Cannot set expiration date more than 14 days in the future“.

### Mail

- **M1 Absenderkorrektur vor DKIM** ([labor/milter](labor/milter),
  [labor/mail-absender-test.sh](labor/mail-absender-test.sh)). Testweg:
  Postfix-Submission (SASL über Dovecot) → ein Milter → LMTP → Dovecot. Die Prüfung
  übernahm unabhängig dkimpy mit dem Laborschlüssel.

  | Fall | Envelope / From danach | DKIM |
  |---|---|---|
  | Standardabsender, In-Reply-To mit Zuordnung, mit fremdem Sender- und DKIM-Header | `einkauf@` / `"Post" <einkauf@>`; Sender und fremde Signatur entfernt | gültig |
  | Standardabsender, unbekannte In-Reply-To | unverändert `post@` | gültig |
  | bewusst anderer Alias | unverändert `anders@` | gültig |
  | ohne In-Reply-To, letzter References-Eintrag passt | `einkauf@` | gültig |
  | References passt nur nicht an letzter Stelle | unverändert | gültig |

  Befund: Postfix zeigt seine **eigene** Received-Zeile mit der Client-Adresse dem
  Milter nicht; der Milter kann sie also weder sehen noch entfernen. Lösung im Test:
  ein eigener cleanup-Dienst nur für Submission mit `header_checks`
  (`/^Received: from .* by mail… \(Postfix\) with ESMTPS?A / IGNORE`). Danach war
  keine Received-Zeile mit Client-Adresse mehr vorhanden. Die Signatur bleibt gültig,
  weil sie Received nicht abdeckt. Postfix sendet die Header-Werte ohne führendes
  Leerzeichen; die relaxed-Kanonisierung gleicht das aus.
- **M2 Spamhaus-Antwortcodes** (https://www.spamhaus.org/faqs/dnsbl-usage/, gelesen
  am 30. November 2026):
  - Treffer in ZEN: `127.0.0.2`, `.3`, `.9` (SBL), `.4` (XBL), `.10`, `.11` (PBL);
    `.5`–`.8` sind reserviert.
  - Fehler, also weder Treffer noch Entwarnung: `127.255.255.252` (falscher
    Zonenname), `127.255.255.254` (Abfrage über öffentlichen Resolver),
    `127.255.255.255` (zu viele Abfragen) und jede Antwort außerhalb von
    `127.0.0.0/24`.
  - Abfrage über den eigenen unbound: Testpunkt `2.0.0.127` → `.2 .4 .10`; `1.0.0.127`
    → NXDOMAIN.

  Für SPEC.md 15.6 heißt das: Treffer sind nur `127.0.0.2`–`127.0.0.11`. Postfix
  allein kann Fehlerantworten nicht zählen; die Zählung übernimmt der Milter bzw. die
  Policy in S8.

### DNS, Zeit und Hooks

- **D1 Zähler ohne Querylog:** dnsproxy v0.86.0 bietet mit `Config.RequestHandler`
  einen eigenen Handler vor `Proxy.Resolve`; die Sperrentscheidung fällt also vor dem
  Cache. Cache-Treffer erkennt man über die öffentliche API
  `DNSContext.QueryStatistics().Main()[0].IsCached`. Der Prototyp zählt nur
  typisierte Ereignisse je Peer und Profil, ohne Namen.
  - Gesperrt wird mit NXDOMAIN.
  - Ein NXDOMAIN vom Upstream zählt als „weitergeleitet“, nicht als Sperre.
  - Zweiter Peer `127.0.0.2` wird getrennt gezählt.
  - Im Test: eingegangen 10, gesperrt 2, Cache 2, weitergeleitet 4, Fehler 2.

  Befund für S6: Hosts-Listen enthalten Zeilen wie `127.0.0.1 localhost`. Ohne
  Normalisierung würden sie als Sperre gezählt; die Normalisierung muss sie
  verwerfen (23 von 1,85 Mio. Zeilen).
- **D2 NTS:** chrony 4.6.1 authentisierte mit NTS und synchronisierte mit:
  `ptbtime1.ptb.de`, `ptbtime2.ptb.de` (PTB), `nts.netnod.se` (Netnod) und
  `time.cloudflare.com` (Cloudflare). Vorschlag für SPEC.md 6.1: PTB (zwei Server),
  Netnod und Cloudflare, also drei unabhängige Betreiber, nur mit `nts`.
- **D3 Etherpad-Hooks:** Etherpad 3.3.22 ruft unter anderem `padLoad`, `padCopy`,
  `padRemove`, `padCheck`, `userJoin`, `userLeave`, `onAccessCheck`, `preAuthorize`,
  `expressCreateServer`, `handleMessage` und `shutdown` auf. Für Fristen und
  Aufrufzähler des geplanten Plugins (SPEC.md 5.1) reichen `padLoad`/`userJoin`,
  `padRemove` und `expressCreateServer`.
- **D4 Ergänzung gegen Bots (SPEC.md 7.5):** Keine etablierte, gepflegte Lösung ist
  in Debian 13 verfügbar; Anubis zum Beispiel ist nicht paketiert. Jede Lösung mit
  Browser-JavaScript würde Sync-, WebDAV-, SMTP- und WireGuard-Clients ausschließen
  oder Ausnahmen brauchen. Es gibt deshalb keine Ergänzung; die harten Limits tragen
  die Basissicherheit.

## 3. RAM-Messung des vollständigen Profils

Methode ([labor/ram-messung.sh](labor/ram-messung.sh)):
- 60 s Ruhe, dann 180 s gleichzeitige Last.
- Nextcloud: drei WebDAV-Schleifen (5 MiB hoch- und herunterladen, PROPFIND) und
  Seitenaufrufe.
- Etherpad: 20 Pads per API mit 40-KB-Texten.
- Mail: Submission mit 5-MiB-Anhang alle 2 s und IMAP-Abruf.
- DNS: je 50 Namen über das normale Profil und ein Name über Tor pro Runde.
- Die Last lief in einer eigenen Scope-Einheit.
- Gemessen wurden anonymer Speicher und Seitencache je Dienst-cgroup alle 2 s sowie
  `MemAvailable`.
- Rohwerte: [labor/messwerte/](labor/messwerte/).

| Lauf | belegt Leerlauf | belegt Spitze | MemAvailable minimal | Swap / OOM / Neustarts |
|---|---|---|---|---|
| 4 GB, Profil 4g, kompakte DNS-Tabelle | 1065 MiB | 1378 MiB | 2544 MiB | 0 / 0 / 0 |
| 2 GB, Profil 2g, kompakte DNS-Tabelle | 790 MiB | 1065 MiB | 909 MiB | 0 / 0 / 0 |
| 2 GB, Profil 2g, urlfilter mit sechs Rohlisten | 1180 MiB | 1403 MiB | 571 MiB | 0 / 0 / 0 |

Je Dienst, anonymer Speicher in MiB (4 GB Leerlauf/Spitze | 2 GB Leerlauf/Spitze):
- Caddy 72/73 | 16/65
- PHP-FPM 10/50 | 10/51
- MariaDB 113/165 | 119/121
- Valkey 5/5 | 5/5
- Etherpad 264/337 | 237/306
- Postfix 1/7 | 1/7
- Dovecot 5/72 | 4/70
- Milter 7/7 | 2/6
- Tor 13/13 | 13/13
- unbound 21/21 | 10/17
- DNS-Filter 54/88 | 62/74

Die Sparmaßnahmen aus SPEC.md 20.1 sind in dieser Reihenfolge angewendet
([labor/ram-profil.sh](labor/ram-profil.sh)):
1. PHP-FPM `ondemand` mit 6 bzw. 4 Workern, Opcache 96/64 MiB, APCu 32 MiB.
2. MariaDB-Pufferpool 128/64 MiB, `performance_schema=OFF`, 30 Verbindungen.
3. DNS-Filter als kompakte Tabelle der deduplizierten Listen, `GOMEMLIMIT=96MiB`.
4. Etherpad-Heap 512/256 MiB; Tor `MaxMemInQueues 64 MB`.

Punkt 5 (zram) war nicht nötig und ist nicht gemessen.

Grenzen der Messung:
- Die eigene Verwaltung fehlt noch.
- Die Last ist synthetisch: 3 Nutzer, keine Vorschaubilder, keine Office-Dateien.
- Spitzen beim Listenwechsel und bei Nextcloud-Updates sind nicht gemessen.

Die Wiederholung mit 20 GB Daten und allen Diensten folgt in S9 (T26).

## 4. Befunde für spätere Stufen (ohne Entscheidung)

- **`/tmp` ist unter Debian 13 ein tmpfs** mit bis zu 50 % des RAM. 380 MB
  Testdateien belegten dort RAM und verfälschten die erste Messung. Upload- und
  Temp-Pfade von Nextcloud und PHP (`tempdirectory`, `upload_tmp_dir`) gehören auf
  die Platte bzw. in das Nextcloud-Volume (S2/S4).
- **systemd-resolved** steht in Cloud-Images vor DNS im NSS-Pfad
  (`hosts: … resolve [!UNAVAIL=return] dns`) und fragt den Resolver des Anbieters.
  Ein Eintrag in `/etc/resolv.conf` allein reicht nicht. Die Installation muss
  resolved auf unbound umstellen oder abschalten (SPEC.md 6.1, S2).
- **unbound** braucht `dns-root-data` für den Vertrauensanker; das Paket wird bei
  `--no-install-recommends` nicht mitinstalliert. Auf Hosts nur mit IPv4 verzögern
  IPv6-Nameserver die ersten Abfragen über die Zeitgrenze von `getaddrinfo` hinaus;
  dort ist `do-ip6: no` nötig (S2).
- **Etherpad 3.3.22:**
  - prüft beim Start selbst auf Updates (Log „Can not perform Etherpad update check:
    fetch failed“). Das ist ein Außenkontakt, den S5 abschaltet.
  - Die HTTP-API verlangt standardmäßig SSO; im Labor war `authenticationMethod`
    auf `apikey` gesetzt.
  - Ohne `Restart=` bleibt der Dienst nach einem Heap-Abbruch aus.
- **Postfix-Empfängerprüfung:** Ohne Prüfung bei RCPT nimmt Postfix unbekannte
  Empfänger einer virtuellen Domain an, und LMTP weist sie danach ab (Rückläufer).
  S8 prüft bei RCPT gegen Dovecot.
- **Dovecot 2.4.1:** neue Konfigurationssyntax (`dovecot_config_version`,
  `passwd_file_path`, `mail_driver`); die Socketpfade für Postfix brauchen ein
  bereits gestartetes Postfix (Reihenfolge der Installation).
- **Valkey:** Debians Vorgabe speichert beim Beenden einen Dump. Mit `save ""` und
  `appendonly no` blieb nach dem Neustart kein neuer Dump.

## 5. Nicht in diesem Paket

- Schrittdauern für die Fortschrittsanzeige: es gibt einzelne Werte (Nextcloud
  installieren < 1 min, Etherpad-Abhängigkeiten installieren 4 min im Labor; das
  Produkt liefert Etherpad gebündelt). Die vollständige Messung folgt in S9.
- Der Platzbedarf des Listenwechsels und zram.
- Die Nachweise aus Teilpaket A (SSHSIG, Testbuild-Trennung, Komponentenrahmen,
  große vX.Y) sind dort erledigt.

## 6. Primärquellen (gelesen am 30. November 2026)

- Nextcloud 35.0.3, Quelltext im geprüften Archiv: `lib/private/Server.php`
  (Brute-Force-Backend), `lib/private/Authentication/Token/PublicKeyTokenProvider.php`,
  `core/Middleware/TwoFactorMiddleware.php`, `core/shipped.json`,
  `apps/password_policy/lib/`, `apps/federatedfilesharing/lib/FederatedShareProvider.php`,
  `config/config.sample.php`.
- dnsproxy v0.86.0 `proxy/config.go`, `proxy/dnscontext.go`, `proxy/proxycache.go`;
  urlfilter v0.23.4 `filterlist/`, `dnsengine.go`; go-milter v0.5.0 `modifier.go`.
- Let's Encrypt, IPv6 Support: https://letsencrypt.org/docs/ipv6-support/
- Spamhaus, DNSBL usage FAQ: https://www.spamhaus.org/faqs/dnsbl-usage/
- Debian-`copyright` der Pakete `valkey-server` (BSD-3-Clause), `php8.4-redis`
  (PHP-3.01), `dns-root-data` (ICANN-Public, Daten).
