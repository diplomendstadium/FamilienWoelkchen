# Dienstkonten, Dateirechte und Berechtigungen

SPEC.md 5.2 verlangt dokumentierte Identitäten, Dateirechte und tatsächliche
Berechtigungen je Sicherheitsdomäne; was jedes Konto darf und was seine Übernahme
bedeutet, fasst die Dienstmatrix in SPEC.md 5.9 zusammen. Diese Datei beschreibt den aktuellen Stand und
wird mit jeder Version fortgeschrieben; ein Test in `tools/test` gleicht die Konten
mit dem Installer ab. Die Spalte „Seit“ nennt die Stufe oder Version, in der das
Konto hinzukam.

## Konten

| Konto | Art | Sicherheitsdomäne | Gruppen | Seit |
|---|---|---|---|---|
| `root` | System | Installer, Systembroker, Rücknahmetimer, Jobausführer, Notfallbefehl `account-reset`, Live-Diagnose | – | Debian |
| `caddy` | Paket `caddy` | TLS-Frontend | `caddy` | S1 |
| `unbound` | Paket `unbound` | Resolver des Hosts | `unbound` | S1 |
| `_chrony` | Paket `chrony` | Zeit des Hosts | `_chrony` | S1 |
| `fw-admin` | eigenes Systemkonto | Adminoberfläche (Dienst seit S2) | `fw-admin`, `fw-broker` | S1 |
| `fw-mail` | eigenes Systemkonto | Mailoberfläche (Dienst seit S2; ab S8 über den Socket des Maildienstes) | `fw-mail`, `fw-broker`, ab S8 `fw-maild` (Drop-in der Unit) | S1 |
| `fw-vpn` | eigenes Systemkonto | VPN-Oberfläche (Dienst seit S2) | `fw-vpn`, `fw-broker` | S1 |
| `fw-monitor` | eigenes Systemkonto | Überwachung: Metriken, Festplattenschutz, Dienst- und Benachrichtigungsprüfung (Dienst seit S3) | `fw-monitor`, `fw-broker` | S1 |
| `fw-protokoll` | eigenes Systemkonto | vorangestellte Protokollauswertung und Live-Diagnose; ab S8 Zustellsummen aus den Postfix-Zeilen an den Maildienst | `fw-protokoll`, `fw-broker`, ab S8 `fw-maild` (Drop-in der Unit) | S3 |
| `fw-nextcloud` | eigenes Systemkonto | Nextcloud/PHP (PHP-FPM, Hintergrundjobs, occ) | `fw-nextcloud`, `valkey`, `fw-nextcloud-web` | S4 |
| `mysql` | Paket `mariadb-server` | Nextcloud-Datenbank (nur Unix-Socket, `skip-networking`) | `mysql` | S4 |
| `valkey` | Paket `valkey-server` | RAM-Cache für Sperren, Fehlversuche und Ratenbegrenzung von Nextcloud (nur Unix-Socket, keine Persistenz) | `valkey` | S4 |
| `fw-etherpad` | eigenes Systemkonto | Etherpad (Node.js mit dem Plugin `ep_familienwoelkchen`) | Primärgruppe `fw-etherpad-web` | S5 |
| `fw-wg` | eigenes Systemkonto | WireGuard-Adapter: Schnittstelle `wg-fw`, Peers, Peer-Sets der Firewall, Trennen bestehender Verbindungen | `fw-wg`, `fw-broker`; im Dienst zusätzlich `fw-dns-api` | S6 |
| `fw-dns` | eigenes Systemkonto | DNS-Filter für die VPN-Geräte (dnsproxy, Sperrlisten, DoH-Weiterleitung) | `fw-dns`, `fw-broker`; im Dienst Primärgruppe `fw-dns-api` (Socketgruppe, ohne `chown`) | S6 |
| `fw-tor` | eigenes Systemkonto | Tor-Client des Tor-Modus: TransPort `10.218.0.1:9040`, DNSPort `127.0.0.1:9053` (nur UDP), kein SOCKS- und kein Steuerport | `fw-tor` (nicht `fw-broker`) | S7 |
| `fw-maild` | eigenes Systemkonto | Maildienst: Mailbestand (SQLite), Postfix-Tabellen (Domains, Aliase, Postfächer, Annahme, TLS-Richtlinie), Dovecots Zugangs- und Postfachdatei, Socket der Mailoberfläche, Milter für Versand und Empfang | `fw-maild`, `fw-broker` | S8 |
| `fw-vmail` | eigenes Systemkonto, gesperrt | besitzt die Postfächer; Dovecot greift als dieses Konto zu (`first_valid_uid` = `last_valid_uid`) | `fw-vmail` | S8 |
| `postfix`, `dovecot`, `dovenull` | Pakete `postfix`, `dovecot-core` | Postfix (SMTP, Submission, Warteschlange, Chroot wie Debian), Dovecot (IMAP, LMTP, Anmeldeprüfung) | Debian-Vorgabe | S8 |
| `fw-lernen` | eigenes Systemkonto | Lernspiele: Konten der Kinder, Spielstände, Einladungscodes, Bestenlisten (v1.8) | Primärgruppe `fw-lernen-rpc` (Socketgruppe des Verwaltungssockets, ohne `chown`); nicht `fw-broker` | v1.8 |
| `fw-podcast` | eigenes Systemkonto | Podcast-Proxy von AudioTeppich (eigener PHP-FPM-Pool, speichert nichts; `Origin: null` nur mit dem Instanzschlüssel aus `/etc/familienwoelkchen/podcast/schluessel.env`, root 0600, den systemd als Umgebungsvariable übergibt, v2.1) | `fw-podcast`; im Dienst `fw-podcast-web` | v1.1 |
| `fw-tordateien` | eigenes Systemkonto | Verwaltung der Tor-Freigaben unter `tor.` (Zugang `tordateien`, eigene Datenbank und TOTP) | `fw-tordateien`, `fw-broker`, `fw-torablage` (API-Socket der Ablage) | v2.0 |
| `fw-torablage` | eigenes Systemkonto | Ablage der Tor-Freigaben: Chiffrate auf dem Volume `/srv/torablage`, Freigabeliste, Auslieferung an die Onion-Tor-Instanz; kein Netz | `fw-torablage`, `fw-broker` | v2.0 |
| `fw-toronion` | eigenes Systemkonto | eigene Tor-Instanz nur für die Onion-Dienste der Freigaben (kein SOCKS-, kein Steuerport) | `fw-toronion` (nicht `fw-broker`) | v2.0 |
| `prosody` | Paket `prosody` | XMPP-Server mit eigener Konfiguration unter `/etc/familienwoelkchen/xmpp/prosody`, Daten auf dem Volume `/srv/xmpp` | `prosody` | v2.0 |
| `fw-xmpppin` | eigenes Systemkonto | öffentliche Seite unter `xmpp.` mit Kontoerstellung per PIN; kein Netz, keine Daten | `fw-xmpppin`, `fw-broker` | v2.0 |
| `fw-gps` | eigenes Systemkonto | Verwaltung von GPS unter `gps.` (Zugang `gps`, eigene Datenbank und TOTP); speichert keine Standorte | `fw-gps`, `fw-broker`, `fw-ortung` (API-Socket des Ortungsdienstes) | v2.6 |
| `fw-ortung` | eigenes Systemkonto | Ortungsdienst von GPS: Standorte der letzten 24 Stunden, Empfang der App, Freigabelinks, Kartenkacheln; kein Netz | `fw-ortung` (nicht `fw-broker`) | v2.6 |

Die Gruppe `fw-nextcloud-web` (seit S4) enthält nur `fw-nextcloud` und `caddy` und
öffnet ausschließlich den PHP-Socket `/run/familienwoelkchen-nextcloud/php.sock`
(`fw-nextcloud:fw-nextcloud-web` 0660). So muss Caddy nicht der Gruppe
`fw-nextcloud` angehören und kann `config.php` (Instanzgeheimnisse) nicht lesen.

Die Gruppe `fw-etherpad-web` (seit S5) ist die Primärgruppe von `fw-etherpad`;
darin sind nur `caddy` und der Broker (`SupplementaryGroups`). Sie öffnet ausschließlich
den Etherpad-Socket `/run/familienwoelkchen-etherpad/etherpad.sock` (0770). Die
Konfiguration liegt unter `/var/lib/familienwoelkchen-etherpad/konfig` (0700), die
Daten auf dem Volume unter `/srv/etherpad/daten` (0700); beides kann Caddy nicht lesen.

Die Gruppe `fw-dns-api` (seit S6) hat keine Mitglieder in `/etc/group`; sie wird
nur über `SupplementaryGroups` vergeben: an die VPN-Oberfläche (Listen, Resolver,
Freigaben, Statistik), den WireGuard-Adapter (DNS-Zähler gelöschter Geräte entfernen)
und den Broker (Auswahl der Sperrlisten im Adminbereich). Der DNS-Filter selbst läuft
mit ihr als Primärgruppe, damit sein Socket ohne `chown` entsteht. Sie öffnet nur den Socket
`/run/familienwoelkchen-dns/dns.sock` (`fw-dns:fw-dns-api` 0660). Den Socket des
Adapters `/run/familienwoelkchen-wg/vpn.sock` (`fw-wg:fw-wg` 0660) öffnet außer root
nur die VPN-Oberfläche (`SupplementaryGroups=fw-wg`, Drop-in
`familienwoelkchen-verwaltung@vpn.service.d/familienwoelkchen-vpn.conf`).

Die Gruppe `fw-lernen-rpc` (seit v1.8) ist die Primärgruppe von `fw-lernen`;
einziges weiteres Mitglied ist `fw-admin` (Adminbereich, Reiter „Lernspiele“). Sie
öffnet nur den Verwaltungssocket `/run/familienwoelkchen-lernen/rpc.sock`; das
Laufzeitverzeichnis ist `fw-lernen:fw-lernen-rpc` 0750, das Datenverzeichnis 0700 und
damit für die Gruppe unerreichbar. Den Websocket der Spiele legt systemd an
(`/run/familienwoelkchen-web/lernen.sock`, `root:caddy` 0660); nur Caddy verbindet.

Die Gruppe `fw-podcast-web` (seit v1.1) enthält nur `fw-podcast` und `caddy` und
öffnet ausschließlich den Socket des Podcast-Pools.

Die Gruppe `fw-torablage` (seit v2.0) ist die Primärgruppe der Ablage; einziges
weiteres Mitglied ist `fw-tordateien`. Sie öffnet nur den API-Socket der Ablage
(Liste, Anlegen, Teil-Upload, Fertigstellen, Beenden); Chiffrate und Seeds bleiben
unerreichbar. Den Socket für die Onion-Seite legt systemd an
(`/run/familienwoelkchen-torablage-onion/onion.sock`, `root:fw-toronion` 0660). Die
Seeds der Onion-Dienste liegen in `/etc/familienwoelkchen/toronion` (`root:fw-toronion`
2750); nur der Broker schreibt dort, die Tor-Instanz liest.

Die Gruppe `prosody` öffnet den Admin-Socket von Prosody (UMask 0007). Mitglied über
`SupplementaryGroups` ist nur der Broker, der darüber Konten, Blöcke und PINs
verwaltet; die PIN-Seite selbst ruft nur Brokeroperationen auf.

Die eigenen Konten sind Systemkonten ohne Heimatverzeichnis (`/nonexistent`), mit
Shell `/usr/sbin/nologin` und gesperrtem Passwort (`usermod --lock`). Die Gruppe
`fw-broker` öffnet nur den Zugang zum Broker-Socket; welche Operation ein Konto
aufrufen darf, entscheidet der Broker nach der Identität des Aufrufers.

## Dienste, Sandboxen und Rechte

| Dienst | Läuft als | Wichtigste Grenzen | Schreibbar |
|---|---|---|---|
| `familienwoelkchen-broker` | root ohne Capabilities, Gruppe `fw-broker`, zusätzlich `fw-etherpad-web`, `fw-dns-api` und `fw-wg` (S5, S6, S7; `fw-wg` nur, um nach einer geänderten Wahl des Tor-Modus den Abgleich des Adapters anzustoßen) und `fw-maild` (S8, Drop-in: Benachrichtigungen über den Maildienst ins Sammelpostfach); schreibt zusätzlich (S4) nur die Caddy-Sperrdatei für Nextcloud und belegt das Nextcloud-Volume nach; veröffentlicht die Plattenstufe in `/run/familienwoelkchen/plattenstufe` (0640, S6) | `CapabilityBoundingSet=` (leer), `PrivateNetwork`, `IPAddressDeny=any`, `RestrictAddressFamilies=AF_UNIX`, `ProtectSystem=strict`, `ProtectHome`, `PrivateTmp`, `PrivateDevices`, `MemoryDenyWriteExecute`, Systemaufruffilter `@system-service` ohne `@privileged`, ausdrücklich erlaubt nur `fchown`/`fchownat` (SQLite als root; ohne `CAP_CHOWN` wirkungslos für Eigentümerwechsel), `MemoryMax=64M`, `TasksMax=32` | `/run/familienwoelkchen`, `/var/lib/familienwoelkchen-betrieb`, `/etc/caddy/familienwoelkchen-sperre`, `/var/lib/familienwoelkchen-nextcloud`, `/etc/familienwoelkchen/tor` (nur die Wahl des Tor-Modus, S7) |
| `familienwoelkchen-verwaltung@{admin,mail,vpn}` | `fw-admin`, `fw-mail`, `fw-vpn` | keine Capabilities, `PrivateNetwork` (nur Loopback), `IPAddressDeny=any`, `RestrictAddressFamilies=AF_UNIX`, `ProtectSystem=strict`, `ProtectHome`, `PrivateTmp`, `PrivateDevices`, `ProtectProc=invisible`, `ProcSubset=pid`, `MemoryDenyWriteExecute`, Systemaufruffilter `@system-service` ohne `@privileged`, `UMask=0077`, `MemoryHigh=96M`, `MemoryMax=128M`, `TasksMax=32`; TOTP-Schutzschlüssel nur über `LoadCredential=`; `systemd-analyze security`: 0.5 (SAFE) | nur das eigene `/var/lib/familienwoelkchen-<zugang>` |
| `familienwoelkchen-verwaltung@….socket` | systemd | Socket `/run/familienwoelkchen-web/<zugang>.sock`, `root:caddy` 0660; nur Caddy und root verbinden | – |
| `caddy` | `caddy` | `ProtectSystem=strict`, `CapabilityBoundingSet=CAP_NET_BIND_SERVICE`, `NoNewPrivileges`, Systemaufruffilter, `MemoryMax=192M`; startet nur nach `nftables.service` (`Requires`) | `/var/lib/caddy`, `/run/caddy` |
| `unbound` | `unbound` (Debian-Unit) | nur Loopback, kein Querylog | Debian-Vorgabe |
| `chrony` | `_chrony` (Debian-Unit) | kein NTP-Server (`port 0`), kein Befehlsport über Netz (`cmdport 0`) | Debian-Vorgabe |
| `nftables` | root (einmaliges Laden) | – | – |
| `familienwoelkchen-monitor` | `fw-monitor` | wie die Verwaltung (keine Capabilities, nur Loopback, `ProtectSystem=strict`, Systemaufruffilter), aber ohne `ProcSubset=pid`, weil sie `/proc/stat` und `/proc/meminfo` liest; `MemoryMax=32M`, `TasksMax=16` | nichts; schreibt nur über Brokeroperationen |
| `familienwoelkchen-protokoll.socket` | systemd | Datagramm-Socket `/run/systemd/journal/syslog`, `root:root` 0600: nur root (journald) schreibt; `Conflicts=syslog.socket` | – |
| `familienwoelkchen-protokoll` | `fw-protokoll` | wie die Verwaltung (keine Capabilities, nur Loopback, `ProcSubset=pid`), `MemoryMax=32M`; höchstens 2 000 Zeilen je Sekunde, darüber verworfen | nur `/run/familienwoelkchen-protokoll` (0700) mit dem Diagnosesocket (0600) |
| `familienwoelkchen-nextcloud-php` | `fw-nextcloud` (eigener PHP-FPM-Master, nicht Debians `php8.4-fpm`, das abgeschaltet ist) | keine Capabilities, nur `AF_UNIX` und `IPAddressDeny=any` (v2.1), `NoNewPrivileges`, `ProtectSystem=strict`, `ProtectHome`, `PrivateTmp`, `PrivateDevices`, `MemoryDenyWriteExecute` (Opcache-JIT aus), Systemaufruffilter `@system-service`, `UMask=0077`, `MemoryHigh=512M`, `MemoryMax=768M`, `TasksMax=64`, höchstens fünf Worker; Sitzungen nur im RAM (`/run/familienwoelkchen-nextcloud/sitzungen`, 0700); `systemd-analyze security`: 1.7 (OK) | `/var/lib/familienwoelkchen-nextcloud/config`, `/srv/nextcloud` |
| `familienwoelkchen-nextcloud-cron` (Timer alle 5 Minuten) | `fw-nextcloud` | dieselbe Sandbox (ohne Netz), `MemoryMax=600M`; der Festplattenschutz hält den Timer ab D1 an | wie PHP-FPM |
| `srv-nextcloud.mount` | systemd | vorab belegtes ext4-Volume (`/var/lib/familienwoelkchen-nextcloud/daten.img`, root 0600) mit `nodiscard,nosuid,nodev,noexec`, nicht in `/etc/fstab` | – |
| `mariadb`, `valkey-server` | `mysql`, `valkey` (Debian-Units) | nur Unix-Sockets; MariaDB-Anmeldung von `fw-nextcloud` per `unix_socket` ohne Passwort; Valkey `save ""`, `appendonly no`, `maxmemory 32mb` | Debian-Vorgabe |
| `familienwoelkchen-vpn` | `fw-wg`, nur `CAP_NET_ADMIN` (ambient und Grenze) | `NoNewPrivileges`, `ProtectSystem=strict`, `ProtectHome`, `PrivateTmp`, `PrivateDevices`, `ProtectKernelModules` (das Modul `wireguard` lädt der Installer), `MemoryDenyWriteExecute`, Systemaufruffilter `@system-service`, Adressfamilien `AF_UNIX`, `AF_NETLINK`, `AF_INET`, `AF_INET6`, `UMask=0077`, `MemoryMax=96M`, `TasksMax=64`; ruft nur `wg`, `ip`, `nft` und `conntrack` mit festen Argumenten auf | `/var/lib/familienwoelkchen-wg` (0700: `vpn.db`, `server.key` 0600), `/run/familienwoelkchen-wg` |
| `familienwoelkchen-dns` | `fw-dns`, nur `CAP_NET_BIND_SERVICE` | wie der Adapter, zusätzlich `ProcSubset=pid` und Systemaufruffilter ohne `@privileged`; lauscht nur auf `10.218.0.1:53` und der IPv6-Tunneladresse, seit S7 zusätzlich auf Port 5300 derselben Adressen (Tor-Lauscher; die Firewall lässt dort nur umgeleitete Anfragen von Tor-Geräten zu, sein einziger Upstream ist Tors DNSPort); ausgehend nur HTTPS: zu den DoH-Resolvern über feste, beim Speichern als öffentlich geprüfte Bootstrapadressen und zu den Listenquellen (öffentliche Zieladresse bei jedem Verbindungsaufbau geprüft, keine Umleitung auf private Netze); `MemoryHigh=200M`, `MemoryMax=240M`, `GOMEMLIMIT=180MiB` | `/var/lib/familienwoelkchen-dns` (0700: `dns.db`, `listen/`), `/run/familienwoelkchen-dns` |
| `familienwoelkchen-tor` | `fw-tor`, keine Capabilities | `NoNewPrivileges`, `ProtectSystem=strict`, `ProtectHome`, `PrivateTmp`, `PrivateDevices`, `ProtectProc=invisible`, `ProcSubset=pid`, `MemoryDenyWriteExecute`, Systemaufruffilter `@system-service` ohne `@privileged`, Adressfamilien `AF_UNIX`, `AF_NETLINK`, `AF_INET`, `AF_INET6`, `UMask=0077`, `MemoryHigh=96M`, `MemoryMax=128M`, `TasksMax=64`; Firewall: nach außen nur TCP, DNSPort nur für `fw-dns`, TransPort nur für umgeleitete Tor-Geräte; Protokoll nur nach journald (`SafeLogging`) | `/var/lib/familienwoelkchen-tor` (0700, Tor-Zustand) |
| `familienwoelkchen-maild` | `fw-maild`, keine Capabilities | `NoNewPrivileges`, `ProtectSystem=strict` (beschreibbar nur `/etc/familienwoelkchen/mail`, `/var/spool/postfix/fw-milter` und das eigene `StateDirectory`), `ProtectHome`, `PrivateTmp`, `PrivateDevices`, `ProtectProc=invisible`, `ProcSubset=pid`, `MemoryDenyWriteExecute`, Systemaufruffilter `@system-service`, Adressfamilien `AF_UNIX`, `AF_INET`, `AF_INET6`, `UMask=0077`, `MemoryHigh=160M`, `MemoryMax=192M` (ARGON2ID 64 MiB, seriell), `TasksMax=64`; Sockets `tls.sock`, `maps.sock` und die Milter-Sockets `fw-milter/ein.sock` und `aus.sock` im Postfix-Chroot (0666, Verzeichnis `fw-maild:postfix` 0750, Zugriff nur für die UIDs `postfix` und root über `SO_PEERCRED`) und `mail.sock` (Gruppe `fw-maild` 0660, Operationen nur für `fw-mail` und root); Anmeldeschutz für Dovecot auf `127.0.0.1:9054`, nur mit dem Kennwort aus `mail-anmeldeschutz.key`; ausgehend nur DNS zum lokalen unbound (auch Spamhaus ZEN, SPF, DKIM, DMARC) und HTTPS zu `mta-sts.EMPFÄNGERDOMAIN`; Root-Arbeiten (Belegung messen, Postfach löschen, Sitzungen beenden) nur über die festen Brokeroperationen `mail.*` | `/run/familienwoelkchen-maild`, `/var/lib/familienwoelkchen-maild` (0700) |
| `familienwoelkchen-mail-zertifikat` | root, stündlicher Timer | übernimmt Caddys Zertifikat für `mail.HAUPTDOMAIN` nur, wenn Schlüssel, Name und Laufzeit passen, nach `/etc/familienwoelkchen/mail-tls` (root 0700, Dateien 0600) und lädt Postfix und Dovecot neu; `PrivateNetwork`, `ProtectHome`, `PrivateTmp`, `NoNewPrivileges`, `MemoryMax=64M` | `/etc/familienwoelkchen/mail-tls` |
| `postfix`, `dovecot` | Debian-Units | Konfiguration vollständig vom Installer (`main.cf`, `master.cf`, `dovecot.conf` ohne `conf.d`); Ports 25 (Inhalte nur nach STARTTLS), 465 und 993 (TLS ab Verbindungsbeginn); keine Logdatei, kein `last_login`, kein `mail_log` | `/var/spool/postfix`, `/var/lib/familienwoelkchen-postfach` (`fw-vmail` 0700), `/etc/familienwoelkchen/mail/postfaecher` und `zugaenge` (`fw-maild:dovecot` 0640, Verzeichnis setgid) |
| `familienwoelkchen-jobs` | root | startet bei Bedarf (Broker, minütlicher Timer, Boot) und endet ohne wartende Aufträge; feste Jobarten, keine Programmargumente; `ProtectHome`, `PrivateTmp`, `MemoryMax=256M`, `TasksMax=64`. Volle Root-Rechte, weil der Selbsttest Firewall, wirksame SSH-Konfiguration und Kernelfunktionen (WireGuard-Testschnittstelle, Sandbox-Testunit) wie die Vorprüfung liest | `betrieb.db` |

Sandbox-Negativtests (`docs/s1/labor/basishost-pruefen.sh`, `docs/s2/labor/abnahme.sh`):
Schreibversuch aus dem Mount-Namensraum von Broker, Caddy und Verwaltung nach `/etc`
scheitert; Broker und Verwaltung haben keine Netzwerkschnittstelle außer Loopback und
keine wirksamen Capabilities; als `fw-admin` sind der Schlüsseldateipfad, fremde
Verwaltungsdatenbanken und `/var/lib/familienwoelkchen` nicht lesbar; `fw-mail` kann
den Socket der Adminoberfläche nicht öffnen.

## Verwaltungsoberflächen (S2)

Je Zugang eine eigene Instanz desselben Programms (`familienwoelkchen verwaltung
--dienst <zugang>`) mit eigener SQLite-Datenbank, eigenem Sitzungsspeicher im RAM und
eigenem Cookie `__Host-fw-<zugang>`. Keine Instanz kann Prüfwerte, Faktoren oder
Sitzungen einer anderen lesen. Caddy leitet `admin.`, `mail.` und `vpn.` an den
jeweiligen Socket weiter und setzt `X-FW-Client-IP` auf die Clientadresse; ein
mitgeschickter gleichnamiger Header wird ersetzt. Die Adresse dient nur flüchtig den
Anmeldegrenzen im RAM und wird nie gespeichert.

Passwortprüfungen (Argon2id, 64 MiB) laufen systemweit nacheinander: Alle drei
Dienste sperren dafür `/run/familienwoelkchen-argon2.lock` (`root:root` 0644,
`flock` auf einem lesend geöffneten Deskriptor). Wer länger als drei Sekunden wartet,
erhält die Bitte um einen neuen Versuch statt einer Warteschlange.

Der Root-Notfallbefehl `familienwoelkchen account-reset <zugang>` und der Installer
schreiben die Datenbank eines Zugangs nie selbst: Sie starten das installierte
Programm (`verwaltung-konto`) mit der UID des Dienstkontos und übergeben nur den
Argon2id-Prüfwert über stdin. So entstehen keine SQLite-Hilfsdateien im Besitz von
root, und das Klartextpasswort verlässt den Root-Prozess nicht.

## Systembroker

Einziger Zugang: `/run/familienwoelkchen/broker.sock`, `root:fw-broker`, Modus 0660;
Verzeichnis `root:fw-broker` 0750. Prüfung je Verbindung: Aufrufer per `SO_PEERCRED`,
eine JSON-Zeile höchstens 4 KiB, strenges Schema (keine Zusatzfelder, keine doppelten
Schlüssel), Operation aus fester Liste, Berechtigung nach Kontoname, höchstens acht
gleichzeitige Verbindungen, Zeitgrenzen 5 s (Ein-/Ausgabe) und 30 s (Operation).

| Operation | Argumente | Erlaubt für | Wirkung |
|---|---|---|---|
| `status.dienste` | keine | `root`, `fw-admin`, `fw-monitor` | Zustand der festen Unit-Liste (nftables, unbound, chrony, caddy, ssh, Broker, drei Verwaltungsdienste, Überwachung, Protokollauswertung, Nextcloud- und Etherpad-Dienste, seit S6 WireGuard-Adapter und DNS-Filter) |
| `status.installation` | keine | `root`, `fw-admin`, `fw-monitor` | Phase und Version der Installation |
| `ereignis.melden` | `code` (Form `^[A-Z][A-Z0-9_]{1,63}$`), optional `param` (nur Allowlistwerte des Codes, seit S6) | `root`, `fw-admin`, `fw-mail`, `fw-vpn`, `fw-monitor`, `fw-wg`, `fw-dns`, `fw-maild` | vermerkt ein typisiertes Ereignis; die Komponente ergibt sich aus dem Aufrufer, nie aus der Anfrage (`fw-wg` → `tunnel`, `fw-dns` → `dns`, `fw-maild` → `mail`); Codes anderer Komponenten und Root-Codes (`ACCOUNT_EMERGENCY_RESET`) werden abgelehnt, unbekannte Codes als `EVENT_UNBEKANNT` gespeichert, ein nicht freigegebener Parameter abgelehnt |
| `ereignisse.liste` | keine | `root`, `fw-admin`, `fw-monitor` | höchstens 200 Ereignisse der letzten 90 Tage |
| `ereignis.behoben` | `code`, `komponente`, `param` (nur Allowlistwerte) | `root`, `fw-admin`; `fw-wg`, `fw-dns` und `fw-maild` nur für die eigene Komponente | markiert ein offenes Ereignis als behoben |
| `dns.status` | keine | `root`, `fw-admin` | Erreichbarkeit des DNS-Filters, Wahl der Sperrlisten, Zahl wirksamer Einträge |
| `tor.status` | – | `root`, `fw-admin` | Wahl des Tor-Modus, Zustand des Tor-Clients, Zustand des Tor-Pfads laut DNS-Filter (S7) |
| `tor.waehlen` | `aktiv` | `root`, `fw-admin` | wählt den Tor-Modus an oder ab (SPEC.md 3.3.1): Abwahl schreibt zuerst die Wahl, lässt den Adapter abgleichen (Tor-Geräte gesperrt, Verbindungen getrennt) und stoppt dann Tor; Wiederwahl startet Tor, dann die Wahl; vermerkt bzw. hebt `TOR_ABGEWAEHLT` auf (die Oberfläche verlangt fürs Abwählen eine frische Bestätigung) |
| `dns.filter` | `aktiv` | `root`, `fw-admin` | wählt die Sperrlisten für alle Geräte an oder ab (SPEC.md 3.3.1; die Oberfläche verlangt fürs Abwählen eine frische Bestätigung) und vermerkt `DNS_FILTER_ABGEWAEHLT` |
| `metrik.melden` | `minute`, `cpu`, `ram` (Promille 0–1000), `sekunden` (1–60) | `fw-monitor` | speichert einen Minutenwert (höchstens zehn Minuten alt, nie überschreibend), entfernt Werte älter als sieben Tage |
| `platte.pruefen` | keine | `root`, `fw-monitor` | misst `/var/lib` selbst (statvfs) und führt den Festplattenschutz D0–D4; der Aufrufer liefert keine Messwerte |
| `platte.enospc` | keine | `root` | meldet einen Schreibfehler „kein Platz“; sofort D4 |
| `dienste.pruefen` | keine | `root`, `fw-monitor` | prüft die feste Unit-Liste und öffnet/schließt `DIENST_AUSGEFALLEN` |
| `status.betrieb` | keine | `root`, `fw-admin` | Siebentagesmittel, Platte, laufende Live-Diagnose, Benachrichtigungsweg, letzter Selbsttest |
| `job.starten` | `art` (feste Liste: `selbsttest`, `update-sofort`, `lueckenabgleich`, `sicherung-klein`, `umzug-ende` und weitere; `wartung` nur root) | `root`, `fw-admin` | legt einen Auftrag an (oder liefert den laufenden gleicher Art) und startet den Jobausführer |
| `status.updates` | keine | `root`, `fw-admin` | Freigabestand, Kandidaten mit Termin, Einstellungen, letzter Debian-Lauf, Lückenabgleich |
| `updates.verzoegerung`, `updates.uhrzeit`, `luecke.aktiv` | `tage` (0–30), `uhrzeit` (HH:00/HH:30), `an` | `root`, `fw-admin` | Wartezeit, Uhrzeit des Wartungslaufs, Lückenabgleich an/aus |
| `status.sicherung` | keine | `root`, `fw-admin` | öffentlicher Sicherungsempfänger, Archive, Erinnerung |
| `sicherung.erinnerung` | `tage` (7–90) | `root`, `fw-admin` | Erinnerungsfrist; den Sicherungsempfänger ändert kein Brokerweg, nur der Root-Befehl `sicherungsschluessel` |
| `sicherung.datei` | `id` | `fw-admin` | Dateiname eines abrufbaren (bereiten, nicht abgelaufenen) Archivs |
| `mail.belegung` | `ids` (Postfach-IDs) | `root`, `fw-maild` | misst Größe und Mailzahl der Postfächer über einen kurzen Prozess `familienwoelkchen mail-postfach belegung` als `fw-vmail` (systemd-run, ohne Capabilities, ohne Netz, schreibgeschützt; S8) |
| `mail.warteschlange` | keine | `root`, `fw-maild` | misst die Postfix-Warteschlange als `postfix` (systemd-run, ohne Capabilities, ohne Netz, schreibgeschützt) für das Budget von 512 MiB (S8) |
| `mail.postfach.loeschen` | `id` | `root`, `fw-maild` | löscht das Verzeichnis eines entfernten Postfachs, ebenso als `fw-vmail` (beschreibbar nur `/var/lib/familienwoelkchen-postfach`; S8) |
| `mail.warnung.ablegen` | `id`, `login`, `kontingent` | `root`, `fw-maild` | legt die Warnmail „Postfach fast voll“ als `fw-vmail` ab, wenn Dovecot sie wegen des Kontingents ablehnt; Belegung und Text bestimmt der Broker, höchstens einmal je Tag und Postfach |
| `mail.sitzungen.beenden` | `login` (nur Adresszeichen) | `root`, `fw-maild` | `doveadm kick` für das Postfach und Beenden der Submission-Prozesse als `postfix` (Postfix ordnet Prozesse keiner Anmeldung zu; Mailprogramme verbinden sich neu; S8) |
| `job.status`, `job.abbrechen` | `id` | `root`, `fw-admin` | Zustand eines Auftrags; Abbruchwunsch (nur in abbrechbaren Abschnitten) |
| `jobs.liste` | keine | `root`, `fw-admin` | die 20 neuesten Aufträge ohne Ergebnisinhalt |
| `benachrichtigung.einstellen` | `art`, `an` | `root`, `fw-admin` | schaltet eine abschaltbare Hinweisart; Sicherheitsereignisse nicht |
| `benachrichtigung.pruefen` | keine | `root`, `fw-monitor` | verschickt fällige Benachrichtigungen (ohne Mailweg: vermerkt) |
| `diagnose.melden` | `dienst` (Allowlist), `zustand` (`beginn`, `laeuft`, `ende`) | `fw-protokoll` | vermerkt `DIAGNOSE_LIVE` und zeigt den laufenden Abgriff an; ohne Lebenszeichen nach 90 s nicht mehr aktiv |

Keine Operation nimmt Befehle, Pfade, Unit-Namen, Schnittstellen oder URLs an.
Notfallbefehl für Zugänge und Live-Diagnose sind nie Brokeroperationen; die
Live-Diagnose meldet dem Broker nur Beginn, Lebenszeichen und Ende.

## Live-Diagnose (S3)

`sudo familienwoelkchen diagnose DIENST` verbindet sich mit
`/run/familienwoelkchen-protokoll/diagnose.sock`. Den Socket kann außer root nur
`fw-protokoll` öffnen; der Dienst prüft zusätzlich per `SO_PEERCRED`, dass der
Aufrufer UID 0 hat. Der Befehl verlangt ein Terminal als Ausgabe (keine Umleitung in
Dateien). Erst wenn der Broker das Ereignis `DIAGNOSE_LIVE` vermerkt hat, fließen
Zeilen; Steuerzeichen werden sichtbar ersetzt, damit fremde Rohausgaben das
Root-Terminal nicht steuern. Höchstens eine Diagnose gleichzeitig, Ende spätestens
nach 60 Minuten, nichts wird gespeichert.

## Dateien und Verzeichnisse der Installation

| Pfad | Eigentümer, Modus | Inhalt |
|---|---|---|
| `/opt/familienwoelkchen/vX.Y/` | root, 0755 | entpacktes Programmarchiv der geprüften Freigabe |
| `/usr/local/sbin/familienwoelkchen` | Symlink | aktuelles Programm |
| `/var/lib/familienwoelkchen/` | root, 0700 | `installation.json` (Zustand), `freigaben/vX.Y/` (geprüfte Freigabedateien), `sicherung/` (Ursprungszustand geänderter Systemdateien, Vorzustand der letzten Netzänderung) |
| `/var/lib/familienwoelkchen-{admin,mail,vpn}/` | `fw-<zugang>`, 0700 | `verwaltung.db` (+ `-wal`, `-shm`), 0600: Passwortprüfwert, verschlüsseltes TOTP-Seed, Prüfwerte der Wiederherstellungscodes, letzter akzeptierter Zeitschritt |
| `/var/lib/familienwoelkchen-betrieb/` | root:fw-broker, 0700 | `betrieb.db`: typisierte Ereignisse (Code, Komponente, Allowlist-Parameter, Schwere, Zeiten, Anzahl), Aufträge, Minutenmetriken (sieben Tage), Platzreservierungen, Benachrichtigungsstand und Einstellungen. Schreiben nur root (Broker, Jobausführer); als root-Datei darf sie die für root reservierten Blöcke nutzen, die den Diensten nie zur Verfügung stehen |
| `/var/lib/familienwoelkchen-startseite/` | root, 0755/0644 | statische Startseite und Stylesheet |
| `/etc/familienwoelkchen/` | root, 0755 | `verwaltung.json` (0644, Domain und Tunnelnetze, keine Geheimnisse); nur im Testbuild `testlabor.json` (0600) |
| `/etc/familienwoelkchen/geheim/` | root, 0700 | `totp-<zugang>.key` (0600): Schlüssel für die TOTP-Seeds; wird nie ersetzt |
| `/run/familienwoelkchen-web/` | root, 0755 | Sockets der Verwaltungsoberflächen (`root:caddy` 0660) |
| `/run/familienwoelkchen-argon2.lock` | root, 0644 | gemeinsame Sperre der Passwortprüfung |
| `/run/familienwoelkchen-install/` | root, 0700 | Zeitpunkt einer wartenden Netzänderung und deren Bestätigung |
| `/run/familienwoelkchen-protokoll/` | `fw-protokoll`, 0700 | Diagnosesocket (0600) |
| `/var/lib/familienwoelkchen/kandidaten/` | root, 0700 | vollständig geprüfte, noch nicht installierte U1-Freigaben; Downloads vor der Prüfung in `laden-…` (nicht ausführbar) |
| `/var/lib/familienwoelkchen/checkpoint/` | root, 0700 | Wartungscheckpoints (Zustand, Konfiguration, Verwaltungs- und Betriebsdatenbanken), höchstens 512 MiB, nach 48 Stunden entfernt |
| `/var/lib/familienwoelkchen-sicherungen/` | root:fw-admin, 0750 | kleine Sicherungsarchive (0640, an den Betreiber mit age verschlüsselt), 48 Stunden; `fw-admin` liest nur |
| `/var/lib/familienwoelkchen/vollbackup/` | root, 0700 | nur während eines Vollbackups: Datenbankauszüge und Kopien; danach und nach einem Abbruch geleert |
| `/var/lib/familienwoelkchen/wiederherstellung-bereit/` | root, 0700 | nur während `restore`: geprüfte Datenbankdateien vor dem Austausch |
| `/srv/xmpp/daten/fw-schnappschuss/` | `prosody`, 0700 | nur während einer Sicherung: Kopie der Datenbank und Hardlinks auf Uploads, angelegt von `familienwoelkchen xmpp-daten schnappschuss` als `prosody`; root liest nur |
| `/var/lib/familienwoelkchen-betrieb/umzug.json` | root, 0600 | besteht, solange der Server für einen Umzug angehalten ist; das Drop-in `familienwoelkchen-umzug.conf` jeder Unit mit Nutzerdaten verhindert dann ihren Start (SPEC.md 17.6) |

## Nextcloud (S4)

| Pfad | Eigentümer, Modus | Inhalt |
|---|---|---|
| `/opt/familienwoelkchen-nextcloud/<version>`, Verweis `aktuell` | root, für Nextcloud nur lesbar | geprüftes Serverarchiv (OpenPGP, `sqv`) |
| `/var/lib/familienwoelkchen-nextcloud/config` | `fw-nextcloud` 0750 | `config.php` mit Instanzgeheimnissen (`NEXTCLOUD_CONFIG_DIR`) |
| `/var/lib/familienwoelkchen-nextcloud/apps/notes` | root 0755 | geprüfte Notizen-App (X.509-Codesignierung) |
| `/var/lib/familienwoelkchen-nextcloud/daten.img` | root 0600 | vorab belegtes Volume, eingehängt unter `/srv/nextcloud` |
| `/srv/nextcloud/daten`, `/srv/nextcloud/tmp` | `fw-nextcloud` 0750 / 0700 | Dateien, Uploadreste, PHP-Temp |
| `/usr/local/lib/familienwoelkchen/nextcloud-hilfe.php` | root 0644 | feste Hilfsbefehle über `OCP` (Gruppenadmin, Rollenprüfung, Linkbereinigung nach Restore) |
| `/etc/caddy/familienwoelkchen-sperre/nextcloud.caddy` | root 0644 | vom Broker gesetzte Sperrstufe (offen, Schreibsperre 507, Notbetrieb 503) |

In Nextcloud gibt es kein Administratorkonto (`maintenance:install
--disable-admin-user`). `hausmeister` ist Gruppenadmin der Gruppe `familie`: Konten
anlegen, sperren und löschen, Passwörter und Kontingente setzen; Admin-Einstellungen,
App-Verwaltung und die Gruppe `admin` sind ihm verschlossen. Verwaltet wird Nextcloud
ansonsten nur über `occ` als `fw-nextcloud` durch Installer, Jobausführer und die
Root-Befehle `account-reset nextcloud-hausmeister`, `nextcloud faktor-zuruecksetzen`
und `nextcloud volume-vergroessern`; es gibt keine Brokeroperation, die Nextcloud-Konten
ändert.

## Etherpad (S5)

| Pfad | Eigentümer, Modus | Inhalt |
|---|---|---|
| `/opt/familienwoelkchen-etherpad/<version>`, Verweis `aktuell` | root, nur lesbar | Etherpad-Bündel der Freigabe (aktuelle und vorherige Fassung) |
| `/var/lib/familienwoelkchen-etherpad/daten.img` | root 0600 | vorab belegtes Volume (1 GiB), eingehängt unter `/srv/etherpad` |
| `/var/lib/familienwoelkchen-etherpad/intern.key` | root 0600 | Schlüssel der internen Schnittstelle `/fw-intern` (Broker) |
| `/var/lib/familienwoelkchen-etherpad/sperre` | Broker 0644 | Plattenschutz für das Plugin (`offen`, `keine-neuen`, `schreibsperre`) |
| `/var/lib/familienwoelkchen-etherpad/konfig` | `fw-etherpad` 0700 | `settings.json` (mit dem internen Schlüssel), API- und Sitzungsschlüssel, `var/` (Pluginliste, Skriptcache; per `BindPaths` an die Stelle von `var/` im Bündel) |
| `/srv/etherpad/daten/etherpad.db` | `fw-etherpad` 0600 | SQLite-Datenbank von Etherpad (Pads, Revisionen, pseudonyme Autoren, Fristen, Zähler) |
| `/etc/caddy/familienwoelkchen-sperre/etherpad.caddy` | Broker 0644 | Notbetrieb D4 (503) |
| `/var/lib/familienwoelkchen-padstart` | root 0755 | eigene Startseite von `pad.` |

Dienst `familienwoelkchen-etherpad`: `fw-etherpad`, keine Capabilities,
`NoNewPrivileges`, `ProtectSystem=strict`, `PrivateNetwork` und nur `AF_UNIX`, keine
IP-Adressen, `PrivateTmp`, `PrivateDevices`, Systemaufruffilter `@system-service`,
`UMask=0007`, Heap 512 MiB (2-GB-Auswahl 256 MiB), `MemoryMax=768M` (448M).
`MemoryDenyWriteExecute` bleibt aus, weil V8 Maschinencode erzeugt. Caddy leitet für
`pad.` nur den Editor und seine Assets weiter; Adminoberfläche, HTTP-API, Statusseiten
und `/fw-intern` sind von außen nicht erreichbar.

## VPN und DNS-Filter (S6)

| Pfad | Eigentümer, Modus | Inhalt |
|---|---|---|
| `/etc/familienwoelkchen/vpn.json`, `dns.json` | root 0644 | Domain, ULA-Präfix, IPv6-Ausgang, anfängliche Wahl der Sperrlisten, eigene Serveradressen (nie Ziel einer Freigabe); keine Geheimnisse |
| `/etc/familienwoelkchen/dns-labor-ca.pem` | root 0644 | nur im Testbuild: Labor-CA für die Listenquellen im Labornetz |
| `/var/lib/familienwoelkchen-wg/server.key` | `fw-wg` 0600 | privater WireGuard-Schlüssel des Servers |
| `/var/lib/familienwoelkchen-wg/vpn.db` | `fw-wg` 0600 | Geräte (Name, öffentlicher Schlüssel, Index, Modus, Ablauf, Widerruf, letzter Handshake, Torrent-Ausnahme), offene Moduswechsel (S7), stündliche Byte-Summen 336 Stunden, Adressquarantäne; keine Endpunktadressen, keine Ziele |
| `/var/lib/familienwoelkchen-dns/dns.db` | `fw-dns` 0600 | Listenauswahl und Abrufstand, Resolver, Freigaben, Zähler je Tunneladresse und Stunde (14 Tage), Resolverversuche (24 Stunden); keine Namen, keine Einzelanfragen |
| `/var/lib/familienwoelkchen-dns/listen/` | `fw-dns` 0700 | normalisierte Sperrlisten (letzter plausibler Stand) |
| `/etc/familienwoelkchen/torrc` | root 0644 | Konfiguration des Tor-Clients (vom Installer erzeugt, S7) |
| `/etc/familienwoelkchen/tor/wahl.json` | root 0644 | Wahl des Tor-Modus; fehlt oder ist sie unlesbar, gilt Tor als abgewählt (Tor-Geräte gesperrt, S7) |
| `/var/lib/familienwoelkchen-tor/` | `fw-tor` 0700 | Zustand von Tor (Konsens, Schlüssel der Guards); keine Ziele, keine Geräteadressen |
| `/etc/sysctl.d/91-familienwoelkchen-vpn.conf` | root 0644 | Weiterleitung IPv4/IPv6, Router Advertisements trotz Weiterleitung auf der Standardschnittstelle |

Operationen des Adapters (`vpn.sock`): `status` (`fw-vpn`, `root`, `fw-monitor`);
`geraete`, `geraet`, `konfig`, `anlegen`, `widerrufen`, `loeschen`, `ablauf`,
`umbenennen`, `torrent`, `freigeben`, `modus` (Moduswechsel normal/Tor, S7) (`fw-vpn`,
`root`); `abgleichen` (nur `root`, also über den Broker nach einer geänderten Wahl
des Tor-Modus, S7). Der Adapter nimmt nur
öffentliche Schlüssel an; private Geräteschlüssel entstehen im Browser oder flüchtig
in der Oberfläche und werden nie gespeichert.

Operationen des DNS-Filters (`dns.sock`): `status` (`fw-vpn`, `root`, `fw-monitor`);
`liste.aktiv`, `liste.neu`, `liste.entfernen`, `listen.standard`,
`listen.aktualisieren`, `resolver.setzen`, `resolver.standard`, `freigaben.setzen`
(`fw-vpn`, `root`); `zaehler.entfernen` und `tor.pruefen` (Prüfung des Tor-Pfads vor
der Freigabe eines Geräts im Tor-Modus, S7) (`fw-wg`, `root`); `filter.waehlen` (nur
`root`, also über den Broker aus dem Adminbereich).

Beide Sockets prüfen den Aufrufer per `SO_PEERCRED`, nehmen eine JSON-Zeile mit
strengem Schema an und kennen keine Befehle, Pfade oder Schnittstellennamen.

## Lernspiele (v1.8)

| Pfad | Eigentümer, Modus | Inhalt |
|---|---|---|
| `/etc/familienwoelkchen/lernen.json` | root 0644 | Hauptdomain (keine Geheimnisse) |
| `/etc/familienwoelkchen/lernen/wahl.json`, `pruefung.json` | root 0644 | Wahl der Lernspiele; letzte DNS- und Zertifikatsprüfung von `lernen.` (aktiv, Befund, Zeitpunkt) |
| `/etc/familienwoelkchen/geheim/lernen-codes.key` | root 0600 | HMAC-Schlüssel der Einladungscodes (32 Byte); der Dienst erhält ihn über `LoadCredential`; er gehört zur Sicherung, damit ausgeteilte Codes nach einer Neuinstallation gelten |
| `/var/lib/familienwoelkchen-lernen/lernen.db` | `fw-lernen` 0600 (Verzeichnis 0700) | Konten (Name, Grundform, Passwortprüfwert, Erstellungszeit, Deaktivierung), Stände je Aufgabe oder Frage, Antworten je Konto, App und Kalendertag, Abzeichen und Kronen, Stapel mit HMAC-Prüfwerten der Codes; keine Adressen, keine Zeitpunkte einzelner Antworten, keine Verbindung zwischen Konto und Code |
| `/etc/caddy/familienwoelkchen-lernen/host.caddy`, `umleitung.caddy` | root 0644 | Host `lernen.` und Weiterleitungen der früheren Adressen unter `/werkzeuge/`; beide leer, solange die Lernspiele nicht aktiv sind |

Dienst `familienwoelkchen-lernen` (Socketaktivierung über
`familienwoelkchen-lernen.socket`): `fw-lernen`, keine Capabilities,
`NoNewPrivileges`, `ProtectSystem=strict`, `ProtectHome`, `PrivateTmp`,
`PrivateDevices`, `PrivateNetwork`, `IPAddressDeny=any`, nur `AF_UNIX`,
`ProtectProc=invisible`, `ProcSubset=pid`, `MemoryDenyWriteExecute`,
Systemaufruffilter `@system-service` ohne `@privileged`, `UMask=0077`,
`GOMEMLIMIT=112MiB`, `MemoryHigh=144M`, `MemoryMax=192M`, `TasksMax=32`,
AppArmor-Profil `familienwoelkchen-lernen` (eigene Konfiguration, Daten- und
Laufzeitverzeichnis, Credential, Argon2-Sperre, Websocket). Sitzungen und Grenzen
stehen nur im Arbeitsspeicher.

Operationen des Verwaltungssockets (`rpc.sock`): `status`, `pruefen` (`root`,
`fw-admin`, `fw-monitor`); `statistik`, `konten`, `konto.loeschen`,
`konto.passwort`, `stapel`, `stapel.anlegen`, `stapel.widerrufen` (nur `fw-admin`).
Der Socket prüft den Aufrufer per `SO_PEERCRED` und nimmt eine JSON-Zeile mit
strengem Schema an. Brokeroperation `lernen.status` (`root`, `fw-admin`): Wahl,
Prüfergebnis, Dienstzustand, Serveradressen und die letzten Aufträge
`lernen-pruefen`, `lernen-anwahl`, `lernen-abwahl`; die Aufträge selbst laufen im
Jobausführer (root).

## Ergänzungen v2.1

- Ohne gewählte Nextcloud sind `mariadb.service`, `valkey-server.service` und
  `php8.4-fpm.service` maskiert, die eigenen Nextcloud-Units deaktiviert; die Pakete
  bleiben installiert.
- Operation `sets.erneuern` am Socket des VPN-Adapters, nur für `root`: Der Installer
  ruft sie nach jedem Laden der Firewall auf, der Adapter schreibt dann seine
  Peer-Sets sofort (sonst nur bei Änderung, mit Kernelprüfung je Minute).
- Operation `nextcloud.waehlen` des Brokers (`root`, `fw-admin`) und Jobarten
  `nextcloud-anwahl`, `nextcloud-abwahl`; `ereignis.melden` mit `MAIL_ZUGANG_NEU`
  und `MAIL_ZUGANG_GRENZE` durch `fw-maild`.
