# Stufenbericht S1 – Sicherer Basishost

Stand: 30. November 2026. S1 ist umgesetzt und in lokalen VMs mit Testbuilds geprüft.
Die Vorschläge in Abschnitt 5 und die Hinweise in Abschnitt 4 brauchen eine
Entscheidung des Herausgebers. S2 beginnt erst nach Zustimmung (SPEC.md 22.1).
Die offene Frage F1 aus S0 ist wie empfohlen mit **A** entschieden und in SPEC.md 16.3
eingearbeitet (Sperrlistenabfrage für den Reputationsstatus über den lokalen Resolver
als offen genannter, zulässiger Weg).

## 1. Erreichter Umfang

| Bereich (SPEC.md) | Umsetzung | Code |
|---|---|---|
| Verbindliche Vorprüfung (9.1–9.3, 2.2) | 34 Einzelprüfungen in 11 Schritten: System, VM statt Container, Kernel (WireGuard, nftables, cgroups v2, wirksame systemd-Sandbox), Ressourcen (RAM-Profil, Plattenplan, Inodes, hartes Budget), Werkzeuge, CA-Basis und unsichere TLS-Fallbacks, Paketquellen, Freigabe und Vertrauensanker, SSH-Schlüssel, Portbelegung, öffentliche Adressen, validierender Resolver, NTS-Zeit, alle DNS-Namen (A/AAAA, CNAME-Ketten, NXDOMAIN, Delegation, DNSSEC, CAA), externer Nachweis für TCP 443 per TLS-ALPN-01, Port 25 ein- und ausgehend (Warnung), Reverse-DNS (Warnung). Jeder Fehler mit Code, Beobachtung, Sollzustand, Schritten und Befehl zur erneuten Prüfung | `internal/preflight` |
| Prüfumgebung ohne dauerhafte Änderung | unbound und chrony aus den signierten Debian-Paketen nur entpackt unter `/tmp` (tmpfs); unbound auf `127.77.0.1`, `chronyd -Q` (misst, stellt die Uhr nicht) in privatem Mount-Namensraum mit Auflösung über diesen unbound; kurzlebiger Listener auf Port 443 für die TLS-ALPN-01-Validierung gegen Let's Encrypt Staging; alles wird bei Erfolg, Fehler und Abbruch entfernt | `internal/preflight/env.go`, `acme.go` |
| Startskript (5.8) | zusätzlich `--vorpruefung`, Weitergabe der Installer-Optionen, Kopie seiner selbst in den Stagingbereich (Prüfung gegen das signierte Manifest) | `release/familienwoelkchen-install.sh.in` |
| Installer (9.4, 9.5) | 11 wiederholbare Schritte: Freigabe übernehmen (erneut geprüft), Paketquellen (nur trixie/-updates/-security, Caddy-Quelle mit eingebettetem Schlüssel und Pinning), Pakete ohne Autostart der Paketvorgaben, Rohlogs, Resolver, Zeit, Dienstkonten, Broker, Firewall und SSH, HTTPS, Autostart. Zustand bis zum Ende persistent „unvollständig“; Wiederholung beginnt immer mit der Vorprüfung, akzeptiert nur die installierte Freigabe und lässt unveränderte Dateien und Dienste unberührt | `internal/install` |
| SSH (3.4, T02) | nur Schlüssel (`AuthenticationMethods publickey`), kein Passwort, kein Keyboard-interactive, `PrintLastLog no`, ohne IPv6 nur IPv4 | `vorlagen/sshd.conf.tmpl` |
| Aussperrschutz (9.4) | Netz-/SSH-Änderung erst nach Bestätigung aus einer **neuen** SSH-Sitzung (`familienwoelkchen install --ssh-bestaetigen`, geprüft über die Startzeit der Sitzung); sonst nimmt ein unabhängiger systemd-Timer alles zurück, auch wenn Installer oder Sitzung abbrechen | `internal/install/netz.go` |
| Firewall (6) | nftables, Eingang `policy drop`, offen nur SSH und 443, ICMP/ICMPv6 nach Bedarf, ohne IPv6 alles übrige IPv6 gesperrt, keine LOG-Regeln | `vorlagen/nftables.conf.tmpl` |
| HTTPS (6, T01) | Caddy nur auf den eigenen Adressen und Port 443, HTTP-01 und Weiterleitung aus, TLS-ALPN-01, `strict_sni_host`, Admin-API nur als Unix-Socket, keine Access-Logs; HSTS erst nach erfolgreicher Erstprüfung; Platzhalterseite für alle Namen | `vorlagen/Caddyfile.tmpl` |
| Resolver und Zeit (6.1, T34) | unbound nur Loopback, DNSSEC, QNAME-Minimierung, kein Querylog, festes Cachebudget; systemd-resolved maskiert (auch LLMNR auf 5355 aus); chrony nur mit den vier NTS-Servern, kein NTP-Server, kein Netz-Befehlsport, keine DHCP-Zeitquellen | `vorlagen/unbound.conf.tmpl`, `chrony.conf.tmpl` |
| Dienstkonten und Broker (3.4, 5.2) | Konten `fw-admin`, `fw-mail`, `fw-vpn`, `fw-monitor`; Broker als root **ohne** Capabilities, ohne Netz, mit Systemaufruffilter; Socket `root:fw-broker` 0660; `SO_PEERCRED`, strenges Schema, feste Operationsliste | `internal/broker`, [dienstkonten.md](../dienstkonten.md) |
| Rohlogvermeidung (8.2) | journald `Storage=none`, vorhandene Journale, Syslog- und Anmeldehistorien des Abbilds entfernt, wtmp/btmp/lastlog → `/dev/null`, cloud-init ohne Logdatei, keine Core-Dumps, keine Hibernation, kein Swap auf Platte | `install.go` Schritt 4 |
| Fortschrittsanzeige (9.6) | Animation nur bei Lebenszeichen, Balken, Schrittzähler, verstrichene Zeiten, Restzeit nur mit Grundlage (sonst „Restzeit unbekannt“), Hinweise bei fehlender Rückmeldung und Überschreitung, ASCII-Fallback, strukturierte JSON-Ereignisse ohne Terminal | `internal/progress` |
| Laborprofil (5.7, 22.3) | nur im Testbuild ladbar: Labornetz als öffentlich, Pebble statt Let's Encrypt, Stubzone mit DS-Anker, Labor-Mailserver als Prüfziele | `internal/labor` |

Go-Module: `miekg/dns` v1.1.72, `golang.org/x/crypto` v0.59.0 (ACME), `x/net` v0.63.0,
`x/sys` v0.50.0, alle BSD-3-Clause; Build mit der gepinnten Toolchain go1.27.4 (E-B5).
DEPENDENCIES.md, `release/go-licenses.json` und docs/freigabeformat.md sind nachgeführt.

## 2. Testnachweise

Alle Laborläufe: lokale KVM-VMs mit Debian-13-genericcloud, 2 vCPU, 4 GB RAM, 40 GB,
nur IPv4, Testbuild v0.1 mit Testschlüssel; Aufbau und Skripte in [labor/](labor/README.md).

| Nachweis (SPEC.md 22.2, Zeile S1) | Ergebnis |
|---|---|
| `tools/test` (Format, vet, Unit-Tests beider Build-Arten) | bestanden; neue Tests u. a. für Adressklassen, CAA, CNAME-Ketten mit eigenem DNS-Testserver, Paketquellen, Vorlagen, Fingerprint des eingebetteten Caddy-Schlüssels, Broker-Ablehnungen, Fortschrittsanzeige, Laborprofil nur im Testbuild |
| Vorprüfung auf frischem Host | bestanden in 14 s, danach keine Änderung an Paketen, Konten, Firewall, `/etc` (Zustandsvergleich) |
| Erfolgreiche Installation | frische VM: Exitcode 0 nach 1:43 min (davon Kopieren der Freigabe); Zertifikate aller 7 Namen über TLS-ALPN-01 |
| Prüfung von außen und innen (`basishost-pruefen.sh`, 57 Prüfungen) | mit dem endgültigen Build alle bestanden, vor und nach Neustart: T01 (gültiges TLS und HSTS je Name, TLS 1.1 abgelehnt, Port 80 zu, fremde SNI ohne Zertifikat, fremder Host-Header 421, kein Server-Header), geschlossene Ports 25/53/465/993/2019/8080/3306 und DNS von außen, T02 (Passwort und Keyboard-interactive abgewiesen, Schlüssel funktioniert), kein Dienst öffentlich auf IPv6, T34 (AD-Bit, `dnssec-failed.org` abgelehnt, nur unbound, resolved maskiert, kein Querylog, chrony nur NTS), Rohlogs, Broker-Rechte, Sandboxen, Autostart |
| Wiederholung | identische Freigabe: Exitcode 0 in 4,5 s, keine Datei geändert, kein Dienst neu gestartet, keine SSH-Bestätigung nötig; v0.1 mit anderem Manifest: Abbruch `PF_TRUST_SAME_VERSION_OTHER_MANIFEST`; v0.2: Abbruch `PF_TRUST_ANDERE_FREIGABE`; Installation bleibt vollständig |
| Neustart (A04) | alle Dienste und die Firewall aktiv, HTTPS gültig, Zustand vollständig, kein Journal, Anmeldehistorien weiter `/dev/null` |
| Aussperrschutz (T02) | SSH-Portwechsel ohne Bestätigung: während der Frist war Port 22 tatsächlich zu, nach 2 min automatische Rücknahme (Exitcode 12, Port, Firewall und gespeicherter Port zurück); Installer per SIGKILL beendet: Rücknahme durch den systemd-Timer nach Frist + 1 min; anschließende Wiederholung repariert ohne Rückfrage |
| Rohlogs (8.2, T06-Anteil S1) | Markierungen per SSH (Benutzername, Quell-IP), HTTPS (User-Agent, Pfad, Geheimnis im Query, Host-Header, SNI) und DNS eingespeist, Neustart: 0 Treffer im Dateisystem, 0 Treffer auf dem Rohdatenträger einschließlich freier Blöcke; Positivkontrolle findet bekannten Text |
| Fehlerinjektion Vorprüfung (T29, `fehlerinjektion.sh`) | 20 von 20 Fällen bestanden, siehe Tabelle unten |
| Fortschrittsanzeige (T31-Anteil S1) | im echten Terminal: Animation, Balken, Prozent, Schrittzähler, Zeiten, Kürzung auf Terminalbreite, Abschlusszeile; ohne Terminal JSON-Ereignisse mit verstrichener Zeit; Stillstand, Überschreitung und ASCII-Fallback per Unit-Test |
| Ressourcen | 1,5 GB RAM/20 GB: Abbruch `PF_RES_RAM` und `PF_RES_PLATTE` mit Aufstellung des Plattenplans; 2 GB RAM: reduzierte Auswahl erkannt |
| Abbruch während der Prüfung | SIGTERM während des Ladens der Prüfwerkzeuge: Prüfumgebung und Stagingbereich vollständig entfernt |

Fehlerinjektion auf einer frischen VM; jeder Fall mit Zustandsvergleich (Pakete,
iptables, Konten, Installationsverzeichnisse, geänderte Dateien in `/etc`):

| Fall | Erwartet | Ergebnis |
|---|---|---|
| ohne Fehler; CNAME-Kette für vpn. | Exit 0 (nur Warnungen) | bestanden |
| falsches A (www.), zusätzliches fremdes A (cloud.) | `PF_DNS_ZIEL_FALSCH` | bestanden |
| fehlender Name (admin.) | `PF_DNS_FEHLT` | bestanden |
| AAAA bei Server ohne IPv6 | `PF_DNS_AAAA_UNERWUENSCHT` | bestanden |
| CAA nur für fremde CA | `PF_DNS_CAA` | bestanden |
| ungültige DNSSEC-Kette | `PF_DNS_DNSSEC` | bestanden |
| Port 443 vor dem Server gesperrt (keine Zertifikatsausstellung möglich) | `PF_HTTPS_443` | bestanden |
| Port 25 ausgehend gesperrt | nur Warnung `PF_SMTP_AUSGEHEND`, Exit 0 | bestanden |
| NTS nicht erreichbar; Uhr 5 min falsch | `PF_ZEIT_NTS`; `PF_ZEIT_ABWEICHUNG` | bestanden |
| autoritatives DNS gesperrt, nur Resolver des Anbieters erreichbar | `PF_DNS_RESOLVER` | bestanden |
| Werkzeug fehlt (`unshare`) | `PF_TOOLS_FEHLEN` | bestanden |
| WireGuard-Modul gesperrt | `PF_KERN_WIREGUARD` | bestanden |
| fremder Dienst auf Port 443 | `PF_NET_PORTKONFLIKT` | bestanden |
| fremde Paketquelle | `PF_APT_FREMDQUELLE` | bestanden |
| Freigabedatei mit anderer Größe, mit gleichem Umfang verändert, Programmarchiv verändert | Startskript verweigert den Start | bestanden |

Gefundene und behobene Fehler während der Tests: CNAME-Ziele wurden doppelt gezählt;
das Startskript übergab sich selbst nicht an den Installer; Debians unbound-Anker
fehlte vor dem ersten Dienststart; der Systemaufruffilter beendete den Broker
(`setrlimit` der Go-Laufzeit, `chown`); umask 077 des Startskripts machte
Programmverzeichnisse für Dienstkonten unlesbar; Startlimit nach Fehlstart blockierte
die Wiederholung; die eigene Caddy-Quelle galt bei Wiederholungen als fremd; APTs
Sandbox-Benutzer `_apt` erreichte das Paketverzeichnis der Prüfumgebung nicht; das
`LC_ALL=C` des Startskripts erzwang im Installer die ASCII-Anzeige. Für
jeden Fehler gibt es einen Test oder eine Laborprüfung.

## 3. Grenzen der Nachweise

- Nur lokale VMs, nur IPv4. IPv6-Pfad (AAAA-Prüfung, `v6check`, Firewall mit IPv6) ist
  implementiert, aber nicht im Labor geprüft; das folgt mit IPv6 im Labornetz oder in S8.
- Let's Encrypt (Staging für die Vorprüfung, Produktion für Caddy) ist nur durch Pebble
  ersetzt geprüft; der echte Weg folgt mit Testdomain in S8.
- Container-vServer (OpenVZ/LXC) sind im Labor nicht nachgestellt; die Prüfung stützt
  sich auf `systemd-detect-virt --container` und den Sandbox-Test.
- Port 25 eingehend bleibt bis zur Testmail aus S8 eine Warnung (SPEC.md 9.2).
- WireGuard-UDP: S1 prüft nur Ladbarkeit des Moduls und freien Port; der Prüfdialog
  mit einem Gerät folgt in S6.
- AppArmor: aktiv erkannt; eigene Profile im erzwungenen Modus folgen mit den Diensten
  (S2 ff.). unbound und chrony laufen mit den Debian-Units ohne zusätzliche Härtung.
- Restzeiten zeigt die Anzeige als „unbekannt“, weil es noch keine auf der
  Referenzhardware gemessenen Schrittdauern gibt (SPEC.md 9.6; Messung in S9).

## 4. Hinweise ohne Änderungsbedarf an SPEC.md

- Firewall öffnet in S1 nur SSH und 443; 25, 465, 993 und 51820/udp öffnen die Stufen,
  die die Dienste bringen (S6, S8). SPEC.md 6 nennt sie als zulässig, nicht als Pflicht vor dem Dienst.
- Eine nicht mögliche Zertifikatsausstellung während der Installation schaltet Caddy
  wieder ab und markiert die Installation als unvollständig (Auslegung von SPEC.md 9.2
  „beendet die Einrichtung“); die übrigen Schritte bleiben bestehen und sind wiederholbar.
- Das Debian-Abbild enthält `unattended-upgrades`, das unabhängig von der Wartung ab
  04:00 Uhr Pakete aktualisiert. S1 lässt es unverändert; S3 entscheidet mit der
  eigenen U2-Pipeline darüber (Vorschlag dann im Stufenbericht S3).

## 5. Änderungsvorschläge an SPEC.md (brauchen Zustimmung)

**V1 Prüfumgebung der Vorprüfung (SPEC.md 9.1).** Für „funktionierender lokaler
validierender Resolver“ und „über NTS synchronisierte Uhr“ braucht die Vorprüfung
unbound und chrony, bevor etwas installiert ist. Sie aktualisiert dafür die
APT-Paketlisten (`apt-get update`, ändert nur `/var/lib/apt/lists`) und lädt die
signierten Pakete über den bisherigen Resolver des Systems in einen temporären Bereich,
ohne sie zu installieren. Der TLS-ALPN-01-Nachweis legt bei Let's Encrypt Staging ein
Prüfkonto an und deaktiviert es danach.
- **A:** So übernehmen; SPEC.md 9.1 nennt das Aktualisieren der Paketlisten, das
  Laden signierter Pakete in einen temporären Prüfbereich und das Prüfkonto bei der
  Staging-Umgebung ausdrücklich als zulässig.
- **B:** unbound und chrony zuerst installieren und bei Fehlschlag wieder entfernen
  (dauerhafte Paketänderung vor der vollständigen Prüfung).
- **Empfehlung: A** – keine Paketinstallation vor bestandener Prüfung, in S1 nachgewiesen.

**V2 Prüfziele für Port 25 ausgehend (SPEC.md 9.2).** Dokumentierte Ziele sind die
Mailserver (MX mit niedrigster Präferenz) von **posteo.de, gmx.net und mailbox.org**;
nachgewiesen ist Port 25, wenn je IP-Familie mindestens zwei davon die SMTP-Begrüßung
senden (danach nur `QUIT`, keine Mail).
- **A:** so in SPEC.md 9.2 aufnehmen. **B:** andere oder zusätzliche Anbieter (etwa
  große internationale). **Empfehlung: A** (drei unabhängige Betreiber, Posteo ist
  ohnehin die Referenzgegenstelle).

**V3 Plattenplan (SPEC.md 19.1, 20.1).** Mindestens 32,1 GiB frei für die
Erstinstallation und 500 000 freie Inodes; Aufstellung in [plattenplan.md](plattenplan.md).
**Empfehlung:** als Arbeitsbudget aufnehmen, S9 bestätigt mit Messung.

**V4 RAM-Schwellen (SPEC.md 9.2, 20.1).** Standardprofil ab MemTotal 3,5 GiB,
2-GB-Auswahl ab 1,75 GiB, darunter Abbruch (4-GB-Server melden etwa 3,8 GiB, 2-GB-Server
etwa 1,9 GiB). **Empfehlung:** so aufnehmen.

**V5 Uhrabweichung vor der Installation (SPEC.md 6.1, 9.2).** Abbruch, wenn die
Systemuhr mehr als 1 Sekunde von der NTS-Zeit abweicht. **Empfehlung:** so aufnehmen.

**V6 Bestätigung von Firewall- und SSH-Änderungen (SPEC.md 9.4).** Bestätigt wird nur
aus einer neuen SSH-Sitzung (`familienwoelkchen install --ssh-bestaetigen`), Frist
Standard 9 Minuten, einstellbar 2 bis 30 (`--ssh-bestaetigungsfrist`); danach nimmt
ein systemd-Timer zurück.
- **A:** so aufnehmen und in README Teil 2 erklären. **B:** ohne Mitwirkung nur lokal
  prüfen (Konfigurationstest von sshd und Firewall), was einen Ausschluss durch eine
  Anbieter-Firewall nicht erkennt. **Empfehlung: A.**

**V7 Paketverwaltungs-Protokolle (SPEC.md 8.2).** `/var/log/apt`, `/var/log/dpkg.log`
und `/var/log/unattended-upgrades` bleiben; sie enthalten Paketnamen und -versionen,
keine Verbindungs- oder Clientdaten. cloud-init legt `/var/log/cloud-init.log` bei
jedem Start leer an (eine Umleitung nach `/dev/null` per Symlink ist unsicher, weil
cloud-init die Rechte der Datei setzt).
- **A:** in 8.2 ausdrücklich als zulässig nennen; der Selbsttest prüft, dass die
  cloud-init-Datei leer bleibt. **B:** auch diese Protokolle abschalten (apt/dpkg-
  Konfiguration). **Empfehlung: A.**

Statusangaben in SPEC.md, README.md und DEPENDENCIES.md sind eigenständig nachgeführt
(SPEC.md 24.1); PROMPT.md braucht keine Änderung.

**Entscheidung des Herausgebers (30. November 2026):** V1 bis V7 wie empfohlen
angenommen (V1 A, V2 A, V3, V4, V5, V6 A, V7 A) und in SPEC.md 6.1, 8.2, 9.1, 9.2, 9.4
und 20.1 sowie README Teil 2 eingearbeitet.

## 6. Plan für S2 – Eigene Verwaltung

Umfang laut SPEC.md 22.2: drei getrennte Anmeldedomänen, Erstwechsel, TOTP mit zehn
Wiederherstellungscodes, Root-Notfallbefehl `account-reset`, sichere Sitzungen,
Loginschutz mit /64-Bündelung und VPN-Kontingent, Dark-Mode-Grundoberfläche,
Startseite und typisierte Ereignisse. Vorgehen:

1. Abschnitte 3.4, 5.2, 7, 8, 10.1, 16.1 und 21 vollständig lesen.
2. TOTP-Bibliothek (`pquerna/otp`) auf Pflegezustand prüfen (S0-Auflage), SQLite
   (`modernc.org/sqlite`) und Argon2id (`x/crypto`) einbinden.
3. Drei Dienstinstanzen (admin, mail, vpn) unter `fw-admin`, `fw-mail`, `fw-vpn` hinter
   Caddy über Unix-Sockets, je eigene SQLite-Datenbank; Startseite statt Platzhalter.
4. Initialpasswörter im gesonderten einmaligen Ausgabekanal des Installers,
   Wiederholung rotiert nichts (T04).
5. Tests: T04, T05, T07 (CSRF, Cross-Origin, IDOR, Sitzungen), T22 (Browser lädt nur
   eigene Assets), T35 (Notfallbefehl nur Root), parallele Codeverwendung und
   Ausfall des Brokers; Rohlog-Test erweitert um Anmeldeversuche.
