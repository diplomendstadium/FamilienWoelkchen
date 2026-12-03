# Dienstkonten, Dateirechte und Berechtigungen (Stand S4)

SPEC.md 5.2 verlangt dokumentierte Identitäten, Dateirechte und tatsächliche
Berechtigungen je Sicherheitsdomäne. Diese Datei beschreibt den aktuellen Stand und
wird mit jeder Stufe fortgeschrieben (bis S1 unter `docs/s1/dienstkonten.md`).

## Konten

| Konto | Art | Sicherheitsdomäne | Gruppen | Seit |
|---|---|---|---|---|
| `root` | System | Installer, Systembroker, Rücknahmetimer, Jobausführer, Notfallbefehl `account-reset`, Live-Diagnose | – | Debian |
| `caddy` | Paket `caddy` | TLS-Frontend | `caddy` | S1 |
| `unbound` | Paket `unbound` | Resolver des Hosts | `unbound` | S1 |
| `_chrony` | Paket `chrony` | Zeit des Hosts | `_chrony` | S1 |
| `fw-admin` | eigenes Systemkonto | Adminoberfläche (Dienst seit S2) | `fw-admin`, `fw-broker` | S1 |
| `fw-mail` | eigenes Systemkonto | Mailoberfläche (Dienst seit S2) | `fw-mail`, `fw-broker` | S1 |
| `fw-vpn` | eigenes Systemkonto | VPN-Oberfläche (Dienst seit S2) | `fw-vpn`, `fw-broker` | S1 |
| `fw-monitor` | eigenes Systemkonto | Überwachung: Metriken, Festplattenschutz, Dienst- und Benachrichtigungsprüfung (Dienst seit S3) | `fw-monitor`, `fw-broker` | S1 |
| `fw-protokoll` | eigenes Systemkonto | vorangestellte Protokollauswertung und Live-Diagnose | `fw-protokoll`, `fw-broker` | S3 |
| `fw-nextcloud` | eigenes Systemkonto | Nextcloud/PHP (PHP-FPM, Hintergrundjobs, occ) | `fw-nextcloud`, `valkey`, `fw-nextcloud-web` | S4 |
| `mysql` | Paket `mariadb-server` | Nextcloud-Datenbank (nur Unix-Socket, `skip-networking`) | `mysql` | S4 |
| `valkey` | Paket `valkey-server` | RAM-Cache für Sperren, Fehlversuche und Ratenbegrenzung von Nextcloud (nur Unix-Socket, keine Persistenz) | `valkey` | S4 |
| `fw-etherpad` | eigenes Systemkonto | Etherpad (Node.js mit dem Plugin `ep_familienwoelkchen`) | Primärgruppe `fw-etherpad-web` | S5 |

Die Gruppe `fw-nextcloud-web` (seit S4) enthält nur `fw-nextcloud` und `caddy` und
öffnet ausschließlich den PHP-Socket `/run/familienwoelkchen-nextcloud/php.sock`
(`fw-nextcloud:fw-nextcloud-web` 0660). So muss Caddy nicht der Gruppe
`fw-nextcloud` angehören und kann `config.php` (Instanzgeheimnisse) nicht lesen.

Die Gruppe `fw-etherpad-web` (seit S5) ist die Primärgruppe von `fw-etherpad`;
darin sind nur `caddy` und der Broker (`SupplementaryGroups`). Sie öffnet ausschließlich
den Etherpad-Socket `/run/familienwoelkchen-etherpad/etherpad.sock` (0770). Die
Konfiguration liegt unter `/var/lib/familienwoelkchen-etherpad/konfig` (0700), die
Daten auf dem Volume unter `/srv/etherpad/daten` (0700); beides kann Caddy nicht lesen.

Die eigenen Konten sind Systemkonten ohne Heimatverzeichnis (`/nonexistent`), mit
Shell `/usr/sbin/nologin` und gesperrtem Passwort (`usermod --lock`). Die Gruppe
`fw-broker` öffnet nur den Zugang zum Broker-Socket; welche Operation ein Konto
aufrufen darf, entscheidet der Broker nach der Identität des Aufrufers.

## Dienste, Sandboxen und Rechte

| Dienst | Läuft als | Wichtigste Grenzen | Schreibbar |
|---|---|---|---|
| `familienwoelkchen-broker` | root ohne Capabilities, Gruppe `fw-broker`; schreibt zusätzlich (S4) nur die Caddy-Sperrdatei für Nextcloud und belegt das Nextcloud-Volume nach | `CapabilityBoundingSet=` (leer), `PrivateNetwork`, `IPAddressDeny=any`, `RestrictAddressFamilies=AF_UNIX`, `ProtectSystem=strict`, `ProtectHome`, `PrivateTmp`, `PrivateDevices`, `MemoryDenyWriteExecute`, Systemaufruffilter `@system-service` ohne `@privileged`, ausdrücklich erlaubt nur `fchown`/`fchownat` (SQLite als root; ohne `CAP_CHOWN` wirkungslos für Eigentümerwechsel), `MemoryMax=64M`, `TasksMax=32` | `/run/familienwoelkchen`, `/var/lib/familienwoelkchen-betrieb`, `/etc/caddy/familienwoelkchen-sperre`, `/var/lib/familienwoelkchen-nextcloud` |
| `familienwoelkchen-verwaltung@{admin,mail,vpn}` | `fw-admin`, `fw-mail`, `fw-vpn` | keine Capabilities, `PrivateNetwork` (nur Loopback), `IPAddressDeny=any`, `RestrictAddressFamilies=AF_UNIX`, `ProtectSystem=strict`, `ProtectHome`, `PrivateTmp`, `PrivateDevices`, `ProtectProc=invisible`, `ProcSubset=pid`, `MemoryDenyWriteExecute`, Systemaufruffilter `@system-service` ohne `@privileged`, `UMask=0077`, `MemoryHigh=96M`, `MemoryMax=128M`, `TasksMax=32`; TOTP-Schutzschlüssel nur über `LoadCredential=`; `systemd-analyze security`: 0.5 (SAFE) | nur das eigene `/var/lib/familienwoelkchen-<zugang>` |
| `familienwoelkchen-verwaltung@….socket` | systemd | Socket `/run/familienwoelkchen-web/<zugang>.sock`, `root:caddy` 0660; nur Caddy und root verbinden | – |
| `caddy` | `caddy` | `ProtectSystem=strict`, `CapabilityBoundingSet=CAP_NET_BIND_SERVICE`, `NoNewPrivileges`, Systemaufruffilter, `MemoryMax=192M`; startet nur nach `nftables.service` (`Requires`) | `/var/lib/caddy`, `/run/caddy` |
| `unbound` | `unbound` (Debian-Unit) | nur Loopback, kein Querylog | Debian-Vorgabe |
| `chrony` | `_chrony` (Debian-Unit) | kein NTP-Server (`port 0`), kein Befehlsport über Netz (`cmdport 0`) | Debian-Vorgabe |
| `nftables` | root (einmaliges Laden) | – | – |
| `familienwoelkchen-monitor` | `fw-monitor` | wie die Verwaltung (keine Capabilities, nur Loopback, `ProtectSystem=strict`, Systemaufruffilter), aber ohne `ProcSubset=pid`, weil sie `/proc/stat` und `/proc/meminfo` liest; `MemoryMax=32M`, `TasksMax=16` | nichts; schreibt nur über Brokeroperationen |
| `familienwoelkchen-protokoll.socket` | systemd | Datagramm-Socket `/run/systemd/journal/syslog`, `root:root` 0600: nur root (journald) schreibt; `Conflicts=syslog.socket` | – |
| `familienwoelkchen-protokoll` | `fw-protokoll` | wie die Verwaltung (keine Capabilities, nur Loopback, `ProcSubset=pid`), `MemoryMax=32M`; höchstens 2 000 Zeilen je Sekunde, darüber verworfen | nur `/run/familienwoelkchen-protokoll` (0700) mit dem Diagnosesocket (0600) |
| `familienwoelkchen-nextcloud-php` | `fw-nextcloud` (eigener PHP-FPM-Master, nicht Debians `php8.4-fpm`, das abgeschaltet ist) | keine Capabilities, `NoNewPrivileges`, `ProtectSystem=strict`, `ProtectHome`, `PrivateTmp`, `PrivateDevices`, `MemoryDenyWriteExecute` (Opcache-JIT aus), Systemaufruffilter `@system-service`, `UMask=0077`, `MemoryHigh=512M`, `MemoryMax=768M`, `TasksMax=64`, höchstens fünf Worker; Sitzungen nur im RAM (`/run/familienwoelkchen-nextcloud/sitzungen`, 0700); `systemd-analyze security`: 1.7 (OK) | `/var/lib/familienwoelkchen-nextcloud/config`, `/srv/nextcloud` |
| `familienwoelkchen-nextcloud-cron` (Timer alle 5 Minuten) | `fw-nextcloud` | dieselbe Sandbox, `MemoryMax=600M`; der Festplattenschutz hält den Timer ab D1 an | wie PHP-FPM |
| `srv-nextcloud.mount` | systemd | vorab belegtes ext4-Volume (`/var/lib/familienwoelkchen-nextcloud/daten.img`, root 0600) mit `nodiscard,nosuid,nodev,noexec`, nicht in `/etc/fstab` | – |
| `mariadb`, `valkey-server` | `mysql`, `valkey` (Debian-Units) | nur Unix-Sockets; MariaDB-Anmeldung von `fw-nextcloud` per `unix_socket` ohne Passwort; Valkey `save ""`, `appendonly no`, `maxmemory 32mb` | Debian-Vorgabe |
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
| `status.dienste` | keine | `root`, `fw-admin`, `fw-monitor` | Zustand der festen Unit-Liste (nftables, unbound, chrony, caddy, ssh, Broker, drei Verwaltungsdienste, Überwachung, Protokollauswertung) |
| `status.installation` | keine | `root`, `fw-admin`, `fw-monitor` | Phase und Version der Installation |
| `ereignis.melden` | `code` (Form `^[A-Z][A-Z0-9_]{1,63}$`) | `root`, `fw-admin`, `fw-mail`, `fw-vpn`, `fw-monitor` | vermerkt ein typisiertes Ereignis; die Komponente ergibt sich aus dem Aufrufer, nie aus der Anfrage; Codes anderer Komponenten und Root-Codes (`ACCOUNT_EMERGENCY_RESET`) werden abgelehnt, unbekannte Codes als `EVENT_UNBEKANNT` gespeichert |
| `ereignisse.liste` | keine | `root`, `fw-admin`, `fw-monitor` | höchstens 200 Ereignisse der letzten 90 Tage |
| `ereignis.behoben` | `code`, `komponente`, `param` (nur Allowlistwerte) | `root`, `fw-admin` | markiert ein offenes Ereignis als behoben |
| `metrik.melden` | `minute`, `cpu`, `ram` (Promille 0–1000), `sekunden` (1–60) | `fw-monitor` | speichert einen Minutenwert (höchstens zehn Minuten alt, nie überschreibend), entfernt Werte älter als sieben Tage |
| `platte.pruefen` | keine | `root`, `fw-monitor` | misst `/var/lib` selbst (statvfs) und führt den Festplattenschutz D0–D4; der Aufrufer liefert keine Messwerte |
| `platte.enospc` | keine | `root`, `fw-admin`, `fw-mail`, `fw-vpn`, `fw-monitor` | meldet einen Schreibfehler „kein Platz“; sofort D4 |
| `dienste.pruefen` | keine | `root`, `fw-monitor` | prüft die feste Unit-Liste und öffnet/schließt `DIENST_AUSGEFALLEN` |
| `status.betrieb` | keine | `root`, `fw-admin` | Siebentagesmittel, Platte, laufende Live-Diagnose, Benachrichtigungsweg, letzter Selbsttest |
| `job.starten` | `art` (feste Liste: `selbsttest`, `update-sofort`, `lueckenabgleich`, `sicherung-klein`; `wartung` nur root) | `root`, `fw-admin` | legt einen Auftrag an (oder liefert den laufenden gleicher Art) und startet den Jobausführer |
| `status.updates` | keine | `root`, `fw-admin` | Freigabestand, Kandidaten mit Termin, Einstellungen, letzter Debian-Lauf, Lückenabgleich |
| `updates.verzoegerung`, `updates.uhrzeit`, `luecke.aktiv` | `tage` (0–30), `uhrzeit` (HH:00/HH:30), `an` | `root`, `fw-admin` | Wartezeit, Uhrzeit des Wartungslaufs, Lückenabgleich an/aus |
| `status.sicherung` | keine | `root`, `fw-admin` | Empfänger (gekürzt), Archive, Erinnerung |
| `sicherung.empfaenger`, `sicherung.erinnerung` | `empfaenger` (nur X25519 `age1…`), `tage` (7–90) | `root`, `fw-admin` | öffentlicher Sicherungsempfänger, Erinnerungsfrist |
| `sicherung.datei` | `id` | `fw-admin` | Dateiname eines abrufbaren (bereiten, nicht abgelaufenen) Archivs |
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
| `/var/lib/familienwoelkchen-admin/sicherungen/` | `fw-admin`, 0700 | kleine Sicherungsarchive (0600, an den Betreiber mit age verschlüsselt), 48 Stunden |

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
