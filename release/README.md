# release/

Eingaben des Releasewerkzeugs `tools/release` (SPEC.md Abschnitt 26):

- `component-frame.json` – Komponentenrahmen (SPEC.md Abschnitt 18.1), der
  unverändert in das signierte Manifest übernommen wird. Teilstand S0: nur die
  Debian-Quellen mit den Archivschlüsseln aus `debian-archive-keyring` 2025.1;
  zusätzliche APT-Quellen, Nextcloud-Downloads und Komponenten folgen mit der
  Komponentenmatrix.
- `familienwoelkchen-install.sh.in` – Vorlage des Startskripts (SPEC.md
  Abschnitt 5.8); `prepare` setzt Version, Vertrauensanker und die Größen und
  SHA256-Werte aller Nutzlastdateien ein.
- `release-policy.json` – unterstützte Installations-, Update- und Restorepfade,
  Platzbedarf, Checkpointpflicht und Migrationen dieser Freigabe.
- `go-licenses.json` – SPDX-Lizenz je einkompiliertem Go-Modul; ein Modul ohne
  Eintrag bricht `prepare` ab.

Freigabenotizen liegen je Version unter `release-notes/vX.Y.md`.
