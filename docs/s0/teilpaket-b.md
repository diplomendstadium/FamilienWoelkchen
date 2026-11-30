# S0 Teilpaket B: Komponenten, Versionen, Lizenzen und Bezugswege

Stand: 30. November 2026. Status: **Rechercheergebnis mit Vorschlägen; die mit
„Entscheidung“ markierten Punkte warten auf die Zustimmung des Herausgebers**
(SPEC.md Abschnitt 22.1). Die gewählten Versionen und Abhängigkeiten stehen in
[DEPENDENCIES.md](../../DEPENDENCIES.md); der zugehörige Rahmenentwurf liegt in
[component-frame.vorschlag.json](component-frame.vorschlag.json) und besteht die
Validierung von `internal/componentframe`. `release/component-frame.json` bleibt
unverändert, bis die Entscheidungen gefallen sind.

Nicht Teil dieses Pakets (folgt in S0 Teilpaket C): Nachweise der kritischen
Schnittstellen (Absenderkorrektur vor DKIM, Postfachpasswortverfahren, DNS-Zähler,
Tor-DNS, Nextcloud-Erstwechsel usw.) und die RAM-Messung für 4 GB und 2 GB.

## 1. Ergebnisse, die eine Entscheidung brauchen

### E-B1 Bezugsweg für Caddy

Debian trixie enthält Caddy 2.6.2 (Stand 2022). Debian führt Go-basierte Pakete in
`security-support.deb13` als „limited“: Sicherheitskorrekturen nur über
Zwischenveröffentlichungen. Upstream ist bei 2.11.9 (5. November 2026).
trixie-backports (2.11.2) ist nach SPEC.md 5.4 keine erlaubte Quelle.

| Option | Bewertung |
|---|---|
| A: offizielles Caddy-APT-Repository (Cloudsmith), `signed-by` Fingerprint `65760C51EDEA2017CEA2CA15155B6D79CA56EA34`, Hauptversion 2 | aktuelle Version, U2-Updates automatisch; `InRelease` hat kein `Valid-Until`, daher kein Schutz gegen das Zurückhalten alter Stände (Freeze); FamilienWölkchen prüft deshalb die Mindestversion aus dem Rahmen |
| B: Debian-Paket 2.6.2 | keine Zusatzquelle, aber alt und nur eingeschränkt sicherheitsgepflegt |
| C: Caddy als gebündelte Fremdkomponente in U1 | Updates nur mit neuer Freigabe; mehr Arbeit für den Herausgeber |

**Empfehlung: A.** Die Repository-Signatur wurde am 30. November 2026 mit `gpgv`
gegen den abgerufenen Schlüssel geprüft (gültig, Unterschlüssel
`2F5C3BE9886ACD2913299EFBABA1F9B8875A6661`).

### E-B2 Node.js für Etherpad

Etherpad 3.3.22 verlangt `node >= 24` und `pnpm >= 12` (`engineStrict`). Debian
trixie hat Node.js 20.19. Ein älteres Etherpad für Node 20 wäre nicht mehr gepflegt
und scheidet aus.

| Option | Bewertung |
|---|---|
| A: NodeSource-APT-Repository `node_26.x`, `signed-by` Fingerprint `6F71F525282841EEDAF851B42F59B5F99B1BE0B4` | Node-Sicherheitsupdates laufen als U2 automatisch; zusätzliche Fremdquelle eines Unternehmens; `InRelease` ohne `Valid-Until` |
| B: offizielles Node.js-Binärarchiv von nodejs.org (signierte `SHASUMS256.txt`) als gebündelte Fremdkomponente in U1 | keine Zusatzquelle auf dem Server; jede Node-Sicherheitskorrektur braucht eine neue signierte Freigabe |
| C: wie A, aber `node_24.x` | Node 24 ist seit 20. Oktober 2026 nur noch in Wartung (Ende April 2028), Node 26 ist aktives LTS bis Oktober 2027 und endet im April 2029 |

**Empfehlung: A mit Node 26.** Etherpad selbst bleibt nach SPEC.md 18.1 eine
gebündelte Fremdkomponente in U1. Dass Etherpad 3.3.22 auf Node 26 läuft, wird in S5
geprüft. Fällt der Test negativ aus, kommt C in Frage.

### E-B3 DKIM, SPF und DMARC

SPEC.md verlangt die Absenderkorrektur als Milter, und die DKIM-Signatur muss *nach*
der Korrektur entstehen. Postfix schickt Befehle an mehrere Milter in der
konfigurierten Reihenfolge (MILTER_README, Abschnitt „How Milter applications plug
into Postfix“). Ob ein späterer Milter die Kopf- und Absenderänderungen eines
früheren sieht, steht dort nicht ausdrücklich; das darf nicht vorausgesetzt werden.

| Option | Bewertung |
|---|---|
| A: ein eigener, eng begrenzter Go-Milter mit gepflegten Bibliotheken: `github.com/emersion/go-milter` (BSD-2-Clause), `github.com/emersion/go-msgauth` (MIT; DKIM-Signatur und -Prüfung, DMARC, Authentication-Results) und `blitiri.com.ar/go/spf` (MIT) | Korrektur und DKIM-Signatur in einem Schritt, also ohne Reihenfolgeproblem; ein Prozess, wenig RAM; alle Lizenzen OSI und MIT-verträglich; die Protokoll- und Kryptofunktionen stammen aus Bibliotheken |
| B: OpenDKIM 2.11.0~beta2 und OpenDMARC 1.4.2 aus Debian, dazu `postfix-policyd-spf-python` | Teile stehen unter der Sendmail Open Source License (SOSL); sie ist DFSG-frei, aber **nicht OSI-anerkannt**, was SPEC.md 5.4 verlangt; OpenDKIM ist seit Jahren eine Beta; das Reihenfolgeproblem bleibt und bräuchte eine zweite Postfix-Durchleitung |
| C: rspamd 3.12.1 aus Debian | kann alles, ist aber ein Inhaltsfilter mit eigenem Speicherbedarf (SPEC.md 15.6: kein Inhaltsfilter im ersten Profil) |

**Empfehlung: A.** Die Nachweise in Teilpaket C prüfen die Signatur nach der
Korrektur und die Prüfergebnisse gegen eine echte Gegenstelle.

### E-B4 DNS-Sperrlisten für die Basisprüfung gegen Spam

Gelesen am 30. November 2026:

| Liste (Zone) | Nutzungsbedingungen | Eignung für sofortige Ablehnung |
|---|---|---|
| Spamhaus ZEN (`zen.spamhaus.org`) | kostenlos für nicht-kommerzielle Nutzung kleiner Organisationen; Abfragevolumen im dafür üblichen Rahmen; nur über einen eigenen rekursiven Resolver oder einen öffentlichen Resolver mit ECS (Fair Use Policy 1.1.1–1.1.4). Der lokale unbound erfüllt das | geeignet; das ist der übliche Einsatz |
| SpamCop (`bl.spamcop.net`) | frei, Spende erbeten | SpamCop selbst rät zum Markieren statt Ablehnen und nennt die Liste aggressiv |
| PSBL (`psbl.surriel.com`) | „Anybody is free to use PSBL“ | Spamfallen-basiert, schnelles Ein- und Austragen; die Beispielkonfiguration verwendet sie nur als Bewertung |
| UCEPROTECT Level 1 (`dnsbl-1.uceprotect.net`) | per DNS für kleine bis mittlere Server, ab 100.000 Abfragen am Tag rsync; Spende erbeten | keine Aussage |
| Barracuda, Mailspike | Bedingungsseiten nicht automatisch lesbar (403 bzw. Weiterleitung auf eine andere Domain) | nicht bewertet |

| Option | Bewertung |
|---|---|
| A: nur Spamhaus ZEN | wenig Fehlablehnungen; einzige Liste mit klaren Bedingungen für diesen Fall |
| B: ZEN und PSBL | etwas mehr Treffer, aber auch mehr Fehlablehnungen, weil jeder Treffer sofort ablehnt |

**Empfehlung: A.** Zusätzlich gilt: Antworten außerhalb der dokumentierten
Trefferwerte, etwa Spamhaus-Fehlercodes im Bereich `127.255.255.x`, werden als
Fehler gezählt, nicht als Treffer (SPEC.md 15.6). Die genauen Codes legt Teilpaket C
anhand der Spamhaus-Dokumentation fest.

### E-B5 Go-Toolchain für den Build

Die eigenen Programme bauen derzeit mit Go 1.24.4 aus Debian (`go.mod`: `go 1.24`).
Die vorgesehenen Bibliotheken verlangen neuere Versionen: dnsproxy v0.86.0
`go 1.26.8`, urlfilter v0.23.4 `go 1.26.4`, `golang.org/x/crypto` v0.59.0 und
modernc.org/sqlite v1.63.0 `go 1.26.0`, age v1.3.2 `toolchain go1.27.0`. Go 1.24 hat
upstream keinen Support mehr; Debian führt `golang.*` als „limited“. Aktuell ist
go1.27.4.

| Option | Bewertung |
|---|---|
| A: offizielle Go-Toolchain 1.27.x von go.dev, fest gepinnt (`toolchain go1.27.4`); `GOTOOLCHAIN` lädt sie über den Modulproxy, geprüft über die Go-Prüfsummendatenbank | aktuelle Sicherheitskorrekturen, alle Bibliotheken baubar; Build reproduzierbar mit fest gewählter Version |
| B: bei Debians Go 1.24 bleiben und ältere Bibliotheksstände pinnen | veraltete Abhängigkeiten ohne Sicherheitskorrekturen |

**Empfehlung: A**, umgesetzt in dem Teilpaket, das die erste externe Bibliothek
einbindet. Die Toolchain läuft nur auf dem Signier- bzw. Entwicklungsrechner, nie
auf dem Produktivserver.

### E-B6 Tor-Bezugsweg

Debian trixie liefert Tor 0.4.9.15 über trixie-security. Das Tor-Projekt bietet
0.4.9.17 im eigenen Repository an (Signatur am 30. November 2026 geprüft,
`InRelease` mit `Valid-Until`, Schlüssel `A3C4F0F979CAA22CDBA8F512EE8CBC9E886DDD89`).

**Empfehlung: Debian-Paket**, weil es ohne Zusatzquelle auskommt und Debians
Sicherheitsteam Tor-Korrekturen in trixie einspielt. Alternative: das
Tor-Projekt-Repository mit dem oben genannten Schlüssel. Es ist im Rahmenentwurf
nicht enthalten.

## 2. Mailserver: Postfix und Dovecot

### 2.1 Geprüfte Komplettstacks (SPEC.md 5.1)

| Stack | Ergebnis |
|---|---|
| mailcow (https://docs.mailcow.email/) | setzt Docker und Docker Compose voraus und bringt Webmail mit; SPEC.md 5.1 schließt beides als ungeprüften Standard aus |
| Mail-in-a-Box (https://mailinabox.email/) | setzt Ubuntu 22.04 voraus (Zielplattform ist Debian 13) und bringt Webmail mit |

Damit bleiben Postfix und Dovecot mit Bibliotheken (SPEC.md 5.1).

### 2.2 Postfix

Debian trixie: 3.10.13-0+deb13u1, auch in trixie-security. Lizenz:
`EPL-2.0 OR IPL-1.0` (beide OSI). Upstream-Entwicklungsstand im Quellspiegel:
3.12 (17. November 2026). postfix.org lehnte automatische Abrufe ab (HTTP 402);
gelesen wurde deshalb `README_FILES/MILTER_README` aus dem Quellspiegel
https://github.com/vdukhovni/postfix. Daraus: Milter können seit Postfix 2.5 den
Envelope-Sender ändern (`SMFIR_CHGFROM`).

### 2.3 Dovecot

Debian trixie: 2.4.1+dfsg1-6+deb13u7 (`dovecot-core`, `dovecot-imapd`,
`dovecot-lmtpd`). `dovecot-core` hängt in trixie von `dovecot-sieve` ab; Pigeonhole
wird also mitinstalliert, aber nicht aktiviert (keine serverseitige Sortierung).
Upstream ist bei 2.4.5. Die Konfiguration richtet sich nach Debians 2.4.1, nicht nach
neueren Funktionen. Lizenz laut `COPYING`: `src/lib/`, `src/auth/` und `src/lib-sql/`
MIT, alles übrige LGPL-2.1, einzelne Dateien Public Domain bzw. BSD; laut Debian
außerdem Beerware (md5crypt) und Unicode-DFS-2015. Pigeonhole: LGPL-2.1.

Für Teilpaket C und S8 relevante Punkte aus der 2.4-Dokumentation
(https://doc.dovecot.org/2.4.5/, gelesen am 30. November 2026; abweichendes
Verhalten in 2.4.1 wird in Teilpaket C geprüft):

- Passwortverfahren: ARGON2ID/ARGON2I (braucht libsodium; Debians `dovecot-core`
  hängt von `libsodium23` ab), BLF-CRYPT, SHA512-CRYPT, PBKDF2; schwache Verfahren
  sind ab 2.4 standardmäßig aus. Für ARGON2 empfiehlt die Dokumentation
  `service auth { vsz_limit = 2G }`, was für das RAM-Budget wichtig ist. Weil die
  Postfachpasswörter servererzeugt sind und mindestens 32 Zufallszeichen haben, ist
  ein schnelleres etabliertes Verfahren ebenfalls vertretbar; Teilpaket C misst
  beide Varianten (S0-Nachweis „Postfachpasswortverfahren unter Dovecot“).
- Kontingent: Plugin `quota` mit Treiber `count`, Grenze `quota_storage_size` je
  Benutzer über userdb-Felder; `lmtp_rcpt_check_quota = yes` prüft schon bei
  RCPT TO. Ob ein volles Kontingent dabei als vorübergehender Fehler (4xx) gemeldet
  wird, wie SPEC.md 15.2 verlangt, stand nicht in den gelesenen Seiten und wird in
  Teilpaket C nachgewiesen.
- `last_login` bleibt aus (SPEC.md 15.5); `mail_log` bleibt aus.
- Nur Port 993: `inet_listener imap { port = 0 }`,
  `inet_listener imaps { port = 993 ssl = yes }`.
- Postfix-SASL über `service auth { unix_listener /var/spool/postfix/private/auth }`,
  LMTP über einen Unix-Socket. `doveadm kick` beendet die Sitzungen eines Postfachs
  beim Neuerzeugen der Zugangsdaten.
- Seit 2.4 ist die Konfiguration nicht mehr kompatibel zu 2.3 (Pflichtangabe
  `dovecot_config_version`, benannte passdb/userdb); Replikation gibt es in CE nicht
  mehr. Für eine Neuinstallation ist das unerheblich.

## 3. Nextcloud

- Unterstützte Hauptversionen am 30. November 2026: 33, 34 und 35 (Wartungsplan
  im Nextcloud-Wiki). Gewählt: **35.0.3**, im Rahmen nur Hauptversion 35.
  Nextcloud 36 braucht eine neue U1-Freigabe (SPEC.md 18.1).
- Nextcloud 35 unterstützt laut Systemvoraussetzungen Debian 13, PHP 8.3 bis 8.5
  (Debian: 8.4.28) und MariaDB 10.11/11.4/11.8/12.3 (Debian: 11.8.9). Der
  Versionscheck in `lib/versioncheck.php` verlangt PHP ≥ 8.3 und < 8.6.
- Freigabesignatur: OpenPGP-Schlüssel „Nextcloud Security“
  `28806A878AE423A28372792ED75899B9A724937A` (https://nextcloud.com/nextcloud.asc);
  die Signatur `nextcloud-35.0.3.tar.bz2.asc` nennt genau diesen Aussteller.
- App-Signaturen: Apps aus dem App Store werden über die X.509-Zertifikatskette
  der Nextcloud-Codesignierung geprüft; `resources/codesigning/root.crt` hat den
  SHA-256-Fingerprint
  `FF038235477D48DB67DA20962958F7F9F0739B3C568AF49B7C6DAA0D9D410EA0` (gültig bis
  2041). Im Rahmenentwurf steht er bei `nextcloud-apps`. Der Prüfadapter in S3/S4
  muss diese Art von Fingerprint (X.509 statt OpenPGP) ausdrücklich behandeln.
- Mitgelieferte Apps in 35.0.3 (`core/shipped.json`): `twofactor_totp` (17.1.0),
  `twofactor_backupcodes`, `password_policy`, `sharebymail`, `federation`,
  `files_trashbin`, `files_versions`. TOTP kommt also mit dem Server und braucht
  keinen eigenen Bezugsweg. Immer aktiv und damit nicht abschaltbar sind unter
  anderem `federatedfilesharing` und `lookup_server_connector`; das ist für die
  Föderationsabschaltung in S4 wichtig.
- Notes: 6.1.1 (AGPL-3.0-or-later), Nextcloud 33 bis 36, PHP 8.2 bis 8.5; Bezug
  über den App Store.
- Lokaler Cache: APCu 5.1.24 aus Debian. Für das Transaktions-Locking empfiehlt
  Nextcloud Redis. In trixie gibt es Valkey 8.1.1 (BSD-3-Clause), eine Alternative
  ohne Redis' geänderte Lizenzlage, oder Locking über die Datenbank. Die
  Entscheidung folgt in S4 nach RAM-Messung.
- Lokaler Webserver: Nextcloud nennt Apache 2.4 (Debian 2.4.71) oder nginx mit
  php-fpm (Debian 1.26.3); Wahl in S4.

## 4. Etherpad (gebündelte Fremdkomponente)

- Version **3.3.22** (22. November 2026), Apache-2.0. Etherpad veröffentlicht sehr
  häufig neue Stände (acht im November 2026); jede Übernahme braucht eine neue
  U1-Freigabe, was Adminpanel und Dokumentation ausweisen (SPEC.md 18.1).
- Lizenzinventar der produktiven Abhängigkeiten aus `pnpm-lock.yaml` (Importer
  `src`, nur `dependencies` und `optionalDependencies`, transitiv): **604
  Paketversionen**, maschinenlesbar mit Integritätswert in
  [etherpad-3.3.22-npm-lizenzen.json](etherpad-3.3.22-npm-lizenzen.json), erzeugt
  mit `python3 -I tools/npm-lizenzen.py`. Verteilung nach Klärung der unten
  genannten Fälle: 487 MIT, 45 Apache-2.0, 24 BSD-2-Clause, 23 ISC,
  12 BSD-3-Clause, 5 BlueOak-1.0.0, 2 `MIT OR GPL-3.0-or-later`, dazu je eine Version
  unter GPL-2.0-or-later, 0BSD, MIT-0, CC0-1.0, Python-2.0 und `MIT AND Zlib`.
- Copyleft im Paket:
  - `languages4translatewiki` 0.1.3: Registry „GPL“, Dateikopf
    **GPL-2.0-or-later**. Damit steht die ausgelieferte Etherpad-Komponente als
    Ganzes unter GPL-3.0-or-later (GPL-2.0-or-later ist mit Apache-2.0 nur in der
    Version 3 verträglich). Die Pflichten erfüllen die exakte Quellangabe
    (npm-Tarball mit Integritätswert, der den unminifizierten Quelltext enthält)
    und die mitgelieferten Lizenztexte.
  - `jszip` 3.10.1/3.10.2: `MIT OR GPL-3.0-or-later`; gewählt wird MIT.
- Ohne Lizenzfeld in der Registry, geklärt über das Upstream-Repository:
  `ueberdb2` 6.1.20 (Apache-2.0), `png-js` 2.0.0 (MIT), `duck` 0.1.12
  (BSD-2-Clause), `rethinkdb` 2.4.2 (Apache-2.0 laut `COPYRIGHT` des
  RethinkDB-Repositorys; am Tarball in S5 bestätigen).
- Gebaute Oberflächen: Der Importer `admin` (Adminoberfläche, deren Bauergebnis
  ausgeliefert wird) hat 60 produktive Paketversionen (57 MIT, 2 Apache-2.0,
  1 0BSD). Die gebündelten Entwicklungsabhängigkeiten der gebauten Oberflächen
  (React u. a.) erfasst die SBOM in S5.
- Datenbanktreiber: `ueberdb2` bindet unter anderem `rusty-store-kv` ein, ein
  natives Modul mit vorgebauter Binärdatei aus npm. Welcher persistente Treiber
  gewählt wird (SQLite-artig oder MariaDB/PostgreSQL), entscheidet S5. Eine native
  Binärdatei braucht dann denselben Quell- und Prüfsummennachweis.

## 5. DNS für VPN-Peers

- `github.com/AdguardTeam/dnsproxy` v0.86.0 (Apache-2.0), braucht Go 1.26.8.
- `github.com/AdguardTeam/urlfilter` v0.23.4 (**GPL-3.0**). Wird es einkompiliert,
  steht das betreffende Programm unter GPL-3.0 (SPEC.md 5.4). Läuft der DNS-Dienst
  als eigenes Programm, bleibt die GPL auf dieses Programm beschränkt; andernfalls
  gilt sie für das gemeinsame Programmarchiv. Beides ist zulässig; Teilpaket C bzw.
  S6 legen den Zuschnitt fest und kennzeichnen ihn in DEPENDENCIES.md.
- Filterlisten (Daten, keine Software; FamilienWölkchen verteilt sie nicht, jede
  Instanz lädt sie selbst). Abgerufen am 30. November 2026:

| ID | Größe | Datenlizenz | Anmerkung |
|---|---|---|---|
| L1 StevenBlack porn | 4.448.236 B, 158.055 Domains | MIT (Sammlung) | Teilquellen mit eigenen Bedingungen, u. a. AdAway (CC BY 3.0), KADhosts (CC BY-SA 4.0), MVPS (CC BY-NC-SA 4.0), tiuxo und brijrajparmar27 (CC BY 4.0), someonewhocares und pgl.yoyo (eigene Bedingungen). Nicht-kommerzielle Bedingungen erlauben die Nutzung durch eine Familie; die Weiterverteilung durch FamilienWölkchen wäre nicht gedeckt und unterbleibt |
| L2 HaGeZi Multi NORMAL | 4.210.352 B | GPL-3.0 | – |
| L3 AdAway | 243.454 B | CC BY 3.0 (Dateikopf) | Namensnennung in der VPN-Oberfläche |
| L4 OISD nsfw | 10.226.246 B, 497.314 Einträge | GPL-3.0 | Adblock-Plus-Syntax. Auf dem Entwicklungsrechner löste der Name über den dortigen Resolver nicht auf (Antwort ohne Eintrag, vermutlich ein lokaler Filter), über Quad9 und Cloudflare normal |
| L5 OISD small | 1.453.002 B, 64.085 Einträge | GPL-3.0 | Adblock-Plus-Syntax |
| L6 Block List Project porn | 26.095.053 B | Unlicense | – |

  Jede Liste liegt unter der Grenze von 64 MiB je Download; zusammen sind es etwa
  46,7 MB, also unter 256 MiB. Der RAM-Bedarf nach dem Laden folgt in Teilpaket C.

## 6. Weitere Bibliotheken eigener Programme (Kandidaten)

| Modul | Version | Go-Anforderung | Lizenz | Zweck |
|---|---|---|---|---|
| `filippo.io/age` | v1.3.2 | go 1.25.0, toolchain go1.27.0 | BSD-3-Clause | Sicherungsverschlüsselung |
| `golang.zx2c4.com/wireguard/wgctrl` | v0.0.0-20241231184526-a9ab2273dd10 | go 1.20 | MIT | WireGuard-Steuerung |
| `modernc.org/sqlite` | v1.63.0 | go 1.26.0 | BSD-3-Clause | SQLite ohne cgo |
| `github.com/pquerna/otp` | v1.5.0 (31. Dezember 2024) | go 1.12 | Apache-2.0 | TOTP nach RFC 6238; vor Einsatz Pflegezustand in S2 prüfen |
| `golang.org/x/crypto` | v0.59.0 | go 1.26.0 | BSD-3-Clause | Argon2id für Verwaltungspasswörter |
| `golang.org/x/net` | v0.63.0 | go 1.26.0 | BSD-3-Clause | IDNA |
| `github.com/emersion/go-milter` | v0.5.0 | go 1.12 | BSD-2-Clause | Milter-Protokoll |
| `github.com/emersion/go-msgauth` | v0.7.1 | go 1.23.0 | MIT | DKIM, DMARC, Authentication-Results |
| `blitiri.com.ar/go/spf` | v1.6.0 | go 1.25 | MIT | SPF |
| `github.com/miekg/dns` | v1.1.72 (über dnsproxy) | go 1.25.0 | BSD-3-Clause | DNS-Nachrichten |

Alle sind mit MIT verträglich; einzig urlfilter bringt starkes Copyleft. Die exakten
transitiven Stände entstehen mit `go.sum`, sobald ein Modul eingebunden wird.

## 7. Primärquellen (abgerufen am 30. November 2026)

- Debian: `apt-cache madison` auf Debian 13.8 (nur trixie, trixie-security);
  Lizenzzusammenfassungen aus
  `https://metadata.ftp-master.debian.org/changelogs/main/<x>/<quelle>/<quelle>_<version>_copyright`;
  Sicherheitsunterstützung aus `security-support.deb13` in debian-security-support
  1:13+2026.01.04 (https://sources.debian.org/src/debian-security-support/).
- Go-Module: https://proxy.golang.org/ (`@latest`, `.mod`); Go-Versionen:
  https://go.dev/dl/?mode=json.
- GitHub-Releases über die REST-API: nextcloud/server, nextcloud/notes,
  nextcloud/twofactor_totp, ether/etherpad-lite, caddyserver/caddy, dovecot/core;
  Lizenzen über `/repos/<repo>/license`.
- Nextcloud: https://github.com/nextcloud/server/wiki/Maintenance-and-Release-Schedule,
  https://docs.nextcloud.com/server/35/admin_manual/installation/system_requirements.html,
  https://nextcloud.com/nextcloud.asc, `core/shipped.json`, `lib/versioncheck.php`
  und `resources/codesigning/root.crt` im Tag v35.0.3.
- Etherpad: `package.json`, `src/package.json` und `pnpm-lock.yaml` im Tag v3.3.22;
  Lizenzen je Version über https://registry.npmjs.org/ und https://unpkg.com/.
- Node.js: https://nodejs.org/dist/index.json und
  https://github.com/nodejs/Release/blob/main/schedule.json.
- APT-Schlüssel: https://dl.cloudsmith.io/public/caddy/stable/gpg.key,
  https://deb.torproject.org/torproject.org/A3C4F0F979CAA22CDBA8F512EE8CBC9E886DDD89.asc,
  https://deb.nodesource.com/gpgkey/nodesource-repo.gpg.key; jeweils `InRelease`
  mit `gpgv` gegen den Schlüssel geprüft.
- Dovecot: https://doc.dovecot.org/2.4.5/ (Passwortverfahren, quota, last_login,
  mail_log, LMTP, Dienste, SSL, passwd-file, doveadm-kick, Postfix-SASL, Upgrade
  2.3→2.4) und https://github.com/dovecot/core/blob/main/COPYING.
- Postfix: `README_FILES/MILTER_README` und `src/global/mail_version.h` in
  https://github.com/vdukhovni/postfix (postfix.org war für automatische Abrufe
  gesperrt).
- Sperrlisten für Mail: https://www.spamhaus.org/blocklists/dnsbl-fair-use-policy/,
  https://www.spamcop.net/bl.shtml, https://psbl.org/howto/,
  https://www.uceprotect.net/en/index.php?m=6&s=10.
- Filterlisten: Dateiköpfe der sechs Listen, Lizenzangaben der Repositories über die
  GitHub-API, `alternates/porn/readme.md` bei StevenBlack/hosts.
- Mailstacks: https://docs.mailcow.email/getstarted/install/, https://mailinabox.email/.
