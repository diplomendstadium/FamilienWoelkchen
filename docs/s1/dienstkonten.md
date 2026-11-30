# Dienstkonten, Dateirechte und Berechtigungen (Stand S1)

SPEC.md 5.2 verlangt dokumentierte Identitäten, Dateirechte und tatsächliche
Berechtigungen je Sicherheitsdomäne. Diese Datei beschreibt den Stand nach S1 und
wird mit jeder Stufe fortgeschrieben.

## Konten

| Konto | Art | Sicherheitsdomäne | Gruppen | Seit |
|---|---|---|---|---|
| `root` | System | Installer, Systembroker, Rücknahmetimer | – | Debian |
| `caddy` | Paket `caddy` | TLS-Frontend | `caddy` | S1 |
| `unbound` | Paket `unbound` | Resolver des Hosts | `unbound` | S1 |
| `_chrony` | Paket `chrony` | Zeit des Hosts | `_chrony` | S1 |
| `fw-admin` | eigenes Systemkonto | Adminoberfläche (Dienst ab S2) | `fw-admin`, `fw-broker` | S1 |
| `fw-mail` | eigenes Systemkonto | Mailoberfläche (Dienst ab S2) | `fw-mail`, `fw-broker` | S1 |
| `fw-vpn` | eigenes Systemkonto | VPN-Oberfläche (Dienst ab S2) | `fw-vpn`, `fw-broker` | S1 |
| `fw-monitor` | eigenes Systemkonto | Überwachung und Selbsttest (Dienst ab S3) | `fw-monitor`, `fw-broker` | S1 |

Die eigenen Konten sind Systemkonten ohne Heimatverzeichnis (`/nonexistent`), mit
Shell `/usr/sbin/nologin` und gesperrtem Passwort (`usermod --lock`). Die Gruppe
`fw-broker` öffnet nur den Zugang zum Broker-Socket; welche Operation ein Konto
aufrufen darf, entscheidet der Broker nach der Identität des Aufrufers.

## Dienste, Sandboxen und Rechte

| Dienst | Läuft als | Wichtigste Grenzen | Schreibbar |
|---|---|---|---|
| `familienwoelkchen-broker` | root ohne Capabilities, Gruppe `fw-broker` | `CapabilityBoundingSet=` (leer), `PrivateNetwork`, `IPAddressDeny=any`, `RestrictAddressFamilies=AF_UNIX`, `ProtectSystem=strict`, `ProtectHome`, `PrivateTmp`, `PrivateDevices`, `MemoryDenyWriteExecute`, Systemaufruffilter `@system-service` ohne `@privileged`, `MemoryMax=64M`, `TasksMax=32` | nur `/run/familienwoelkchen` |
| `caddy` | `caddy` | `ProtectSystem=strict`, `CapabilityBoundingSet=CAP_NET_BIND_SERVICE`, `NoNewPrivileges`, Systemaufruffilter, `MemoryMax=192M`; startet nur nach `nftables.service` (`Requires`) | `/var/lib/caddy`, `/run/caddy` |
| `unbound` | `unbound` (Debian-Unit) | nur Loopback, kein Querylog | Debian-Vorgabe |
| `chrony` | `_chrony` (Debian-Unit) | kein NTP-Server (`port 0`), kein Befehlsport über Netz (`cmdport 0`) | Debian-Vorgabe |
| `nftables` | root (einmaliges Laden) | – | – |

Sandbox-Negativtests (`docs/s1/labor/basishost-pruefen.sh`): Schreibversuch aus dem
Mount-Namensraum von Broker und Caddy nach `/etc` scheitert; der Broker hat keine
Netzwerkschnittstelle außer Loopback und keine wirksamen Capabilities; Caddy hat
genau `CAP_NET_BIND_SERVICE`.

## Systembroker

Einziger Zugang: `/run/familienwoelkchen/broker.sock`, `root:fw-broker`, Modus 0660;
Verzeichnis `root:fw-broker` 0750. Prüfung je Verbindung: Aufrufer per `SO_PEERCRED`,
eine JSON-Zeile höchstens 4 KiB, strenges Schema (keine Zusatzfelder, keine doppelten
Schlüssel), Operation aus fester Liste, Berechtigung nach Kontoname, höchstens acht
gleichzeitige Verbindungen, Zeitgrenzen 5 s (Ein-/Ausgabe) und 30 s (Operation).

| Operation | Argumente | Erlaubt für | Wirkung |
|---|---|---|---|
| `status.dienste` | keine | `root`, `fw-admin`, `fw-monitor` | Zustand der festen Unit-Liste (nftables, unbound, chrony, caddy, ssh, Broker) |
| `status.installation` | keine | `root`, `fw-admin`, `fw-monitor` | Phase und Version der Installation |

Keine Operation nimmt Befehle, Pfade, Unit-Namen, Schnittstellen oder URLs an.
Notfallbefehl für Zugänge (S2) und Live-Diagnose (S3) werden nie Brokeroperationen.

## Dateien und Verzeichnisse der Installation

| Pfad | Eigentümer, Modus | Inhalt |
|---|---|---|
| `/opt/familienwoelkchen/vX.Y/` | root, 0755 | entpacktes Programmarchiv der geprüften Freigabe |
| `/usr/local/sbin/familienwoelkchen` | Symlink | aktuelles Programm |
| `/var/lib/familienwoelkchen/` | root, 0700 | `installation.json` (Zustand), `freigaben/vX.Y/` (geprüfte Freigabedateien), `sicherung/` (Ursprungszustand geänderter Systemdateien, Vorzustand der letzten Netzänderung) |
| `/etc/familienwoelkchen/` | root, 0755 | nur im Testbuild: `testlabor.json` (0600) |
| `/run/familienwoelkchen-install/` | root, 0700 | Zeitpunkt einer wartenden Netzänderung und deren Bestätigung |
