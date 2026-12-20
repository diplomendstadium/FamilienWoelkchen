# Freigabe v2.1 – Ablauf und Befehle

Stand: 20. Dezember 2026. Grundlage: PROZESS.md Abschnitt 26. Der Agent erledigt
alles, wofür kein privater Schlüssel nötig ist. Der Herausgeber signiert zwei Dateien
und den Git-Tag und pusht den Tag; signiert wird in der Entwicklungsumgebung des
Herausgebers. Danach veröffentlicht der Agent und nimmt die Freigabe lokal ab
(PROZESS.md 26.3). Der Agent hat keinen privaten Schlüssel angefordert, erzeugt oder
verwendet.

Diese Datei liegt im Freigabecommit. Freigabecommit ist der Commit, der sie einführt:

```bash
git log -1 --format=%H -- docs/v2.1/release-v2.1.md
```

## Teil A – vorbereitet (Agent)

- `tools/test` (Formatprüfung, Race-Detektor, alle Go-Tests, Abdeckungs-Sperrklinke,
  Doku-Tests, Testbuild) grün, lokal und mit GitHub Actions; `main` auf GitHub steht vor
  dem Signieren auf dem Freigabecommit.
- Abhängigkeiten aktualisiert (SPEC.md 0): Etherpad 3.3.30 (Bündel neu gebaut und
  gepinnt, 470 npm-Pakete, OSV-Abgleich ohne Treffer), Node.js 26.15.1, Prosody 13.0.9
  und Go-Module. Go 1.27.5, Caddy 2.11.9, Nextcloud 35.0.4 mit Notes 6.1.2, typage und
  die Debian-Pakete waren aktuell.
- `release/release-policy.json` erlaubt Updates ab v1.0.
- Laborabnahme `docs/v2.1/labor/abnahme.sh` mit Testbuilds und separatem Testschlüssel
  (Ergebnis in `docs/v2.1/labor/abnahme-ergebnis.txt`, 51 Prüfungen ohne Fehler):
  25-GB-Grenzinstallation mit allen Komponenten und größter Nextcloud, 2 GB RAM ohne
  Nextcloud mit Messlauf und nachträglicher Wahl, Update v2.0 → v2.1 auf 25 GB. Ohne
  Abnahme auf echten Servern.
- Nach dem Push: `tools/release etherpad` und `tools/release prepare` mit dem
  öffentlichen Release-Schlüssel
  (`SHA256:DK6nxysu5WxUkUOh95H7zuizbvoKmk6ZGF+idXa1Mmo`) und der Git-Identität des
  Herausgebers nach `dist/v2.1`.

## Teil B – Befehle des Herausgebers

Erst ausführen, wenn der Agent Teil A mit der Commit-ID gemeldet hat. `COMMIT` ist die
ID des Freigabecommits (Befehl oben).

```bash
cd /home/developer/ClaudeEntwicklung/FamilienWoelkchen
FW_SIGNING_KEY="$HOME/.ssh/diplomendstadium"
COMMIT=$(git log -1 --format=%H -- docs/v2.1/release-v2.1.md)
ssh-keygen -Y sign -f "$FW_SIGNING_KEY" -n familienwoelkchen-release dist/v2.1/release.json
ssh-keygen -Y sign -f "$FW_SIGNING_KEY" -n familienwoelkchen-bootstrap dist/v2.1/familienwoelkchen-install.sh
git -c gpg.format=ssh -c user.signingkey="$FW_SIGNING_KEY" tag -s v2.1 "$COMMIT" -m "FamilienWölkchen v2.1"
git -c gpg.format=ssh -c gpg.ssh.allowedSignersFile=dist/v2.1/allowed_signers.git tag -v v2.1
git push origin refs/tags/v2.1
```

Checkliste (PROZESS.md 26.1): Eine passphrasegeschützte Offline-Kopie des privaten
Release-Schlüssels liegt getrennt vom Signierrechner; signiert wird nur auf dem
eigenen Signierrechner; unmittelbar nach dem Veröffentlichen wird die echt signierte
Freigabe in einer frischen VM nach README abgenommen.

## Teil C – prüfen und veröffentlichen (Agent, nach Teil B)

1. Beide Signaturen mit `ssh-keygen -Y verify` gegen den Fingerprint
   `SHA256:DK6nxysu…Mmo` prüfen, `tools/release verify` über alle Artefakte, Tag
   `v2.1` mit gültiger Signatur auf dem Freigabecommit.
2. `gh release create v2.1 --verify-tag --draft` mit genau der Assetliste aus
   PROZESS.md 26.2.
3. `tools/release verify-published --include-draft`: genau die lokal geprüften Dateien.
4. `gh release edit v2.1 --draft=false --latest`, danach `verify-published` ohne
   `--include-draft`.

## Teil D – Abnahme der veröffentlichten Dateien (Agent, PROZESS.md 26.3)

In einer frischen lokalen Debian-13-VM mit den Befehlen wörtlich aus README Teil 2,
aus einer Datei ausgeführt: Fingerprint und Signatur des Startskripts, alle
Nutzlastdateien, signierte Freigabe v2.1 vom Installer angenommen, Programm meldet
v2.1, Quellcommit und Build-Art `release`. Protokoll:
`docs/v2.1/labor/abnahme-veroeffentlicht.txt`.
