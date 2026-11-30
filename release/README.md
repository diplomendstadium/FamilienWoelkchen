# release/

Eingaben des Releasewerkzeugs `tools/release` (SPEC.md Abschnitt 26):

- `component-frame.json` – Komponentenrahmen (SPEC.md Abschnitt 18.1), der
  unverändert in das signierte Manifest übernommen wird: Debian-Quellen, die
  APT-Quellen für Caddy und Node.js, die Nextcloud-Downloads und die Komponenten
  mit erlaubter Haupt- und Mindestversion. Herkunft aller Schlüssel in
  `DEPENDENCIES.md`.
- `familienwoelkchen-install.sh.in` – Vorlage des Startskripts (SPEC.md
  Abschnitt 5.8); `prepare` setzt Version, Vertrauensanker und die Größen und
  SHA256-Werte aller Nutzlastdateien ein.
- `release-policy.json` – unterstützte Installations-, Update- und Restorepfade,
  Platzbedarf, Checkpointpflicht und Migrationen dieser Freigabe.
- `go-licenses.json` – SPDX-Lizenz je einkompiliertem Go-Modul; ein Modul ohne
  Eintrag bricht `prepare` ab.

Freigabenotizen liegen je Version unter `release-notes/vX.Y.md`.
