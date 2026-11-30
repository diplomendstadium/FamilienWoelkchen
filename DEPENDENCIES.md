# Abhängigkeiten von FamilienWölkchen

Stand: 30. November 2026. Teilstand S0, Teilpaket A (Codebasis). Diese Liste
erfasst jede direkte und transitive Abhängigkeit mit genauer Version, Zweck,
Herkunft und SPDX-Lizenz (SPEC.md Abschnitt 5.4). Die maschinenlesbare Fassung
ist die `sbom.json` jeder Freigabe; `release/go-licenses.json` ordnet jedem
einkompilierten Go-Modul seine Lizenz zu.

## Gesamtlizenz je ausgeliefertem Programm

| Programm | Bestandteile | Gesamtlizenz |
|---|---|---|
| `familienwoelkchen` (Programmarchiv) | eigener Code, Go-Standardbibliothek | MIT (eigener Code); Go-Standardbibliothek BSD-3-Clause |
| `familienwoelkchen-install.sh` (Startskript) | eigener Code | MIT |

## Einkompilierte Go-Module

Keine. Die eigenen Programme verwenden derzeit ausschließlich die
Go-Standardbibliothek.

| Modul | Version | Zweck | Herkunft | SPDX-Lizenz |
|---|---|---|---|---|
| Go-Standardbibliothek (`stdlib`) | 1.24.4 | Laufzeit, JSON, tar/gzip, SHA-256 | https://go.dev/ , Debian-Paket `golang-1.24` | BSD-3-Clause |

## Laufzeitwerkzeuge auf dem Server

Diese Programme werden nicht mit FamilienWölkchen ausgeliefert, sondern als
Debian-Pakete über APT aus trixie bezogen (U2, SPEC.md Abschnitt 18.3). Ihre Lizenzen sind hier nur zur Information angegeben.

| Paket | Zweck | Bezugsweg | SPDX-Lizenz |
|---|---|---|---|
| `openssh-client` (`ssh-keygen`) | SSHSIG-Prüfung von Manifest und Startskript | Debian trixie, APT-Archivsignatur | SSH-OpenSSH AND BSD-2-Clause AND BSD-3-Clause und weitere BSD-artige Lizenzen (laut `/usr/share/doc/openssh-client/copyright`) |
| `coreutils` (`sha256sum`, `wc`, `mktemp`) | Prüfung der Nutzlast im Startskript | Debian trixie, APT-Archivsignatur | GPL-3.0-or-later (Programme) |
| `tar`, `gzip` | Entpacken des geprüften Programmarchivs | Debian trixie, APT-Archivsignatur | GPL-3.0-or-later |

## Entwicklungs- und Releasewerkzeuge (nur Signierrechner/Entwicklung)

| Werkzeug | Geprüfte Version | Zweck | SPDX-Lizenz |
|---|---|---|---|
| Go (`golang-go` aus Debian trixie) | go1.24.4 | reproduzierbarer Build | BSD-3-Clause |
| OpenSSH (`ssh-keygen`) | OpenSSH_10.0p2 Debian-7+deb13u4 | Signieren und Prüfen (SSHSIG) | SSH-OpenSSH und BSD-artige Lizenzen |
| Git | 2.47.3 | Quellarchiv, signierter Tag | GPL-2.0-only |
| GitHub CLI `gh` | beim Herausgeber zu ergänzen | Draft-Upload und `verify-published` | MIT |

## Komponentenrahmen und Bezugswege

Der Komponentenrahmen (`release/component-frame.json`, SPEC.md Abschnitt 18.1)
enthält derzeit nur die Debian-Quellen:

| Quelle | Suites | Archivschlüssel (OpenPGP-Fingerprint) | Herkunft der Fingerprints |
|---|---|---|---|
| Debian | trixie, trixie-updates, trixie-security | `04B54C3CDCA79751B16BC6B5225629DF75B188BD` (Automatic Signing Key 13/trixie), `5E04A1E3223A19A20706E20F9904613D4CCE68C6` (Security Archive Automatic Signing Key 13/trixie), `41587F7DB8C774BCCF131416762F67A0B2C39DE4` (Stable Release Key 13/trixie) | Paket `debian-archive-keyring` 2025.1 auf Debian 13, ausgelesen mit `gpg --show-keys` am 30. November 2026 |

Die Bezugswege und Versionsbereiche aller weiteren externen Komponenten
(Nextcloud, Etherpad, Caddy, Tor, dnsproxy, Postfix, Dovecot und weitere) bestimmt das
S0-Teilpaket B (Komponenten- und Lizenzmatrix).
