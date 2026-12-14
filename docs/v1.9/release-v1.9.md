# Freigabe v1.9 – Ablauf und Befehle

Stand: 14. Dezember 2026. Grundlage: SPEC.md Abschnitt 26. Der Agent erledigt alles,
wofür kein privater Schlüssel nötig ist. Der Herausgeber signiert zwei Dateien und
den Git-Tag und pusht den Tag; signiert wird in der Entwicklungsumgebung des
Herausgebers. Danach veröffentlicht der Agent und nimmt die Freigabe lokal ab
(SPEC.md 26.3). Der Agent hat keinen privaten Schlüssel angefordert, erzeugt oder
verwendet.

Anders als bei v1.8 ist diese Datei erst nach der Veröffentlichung entstanden, als
Nachweis des tatsächlichen Ablaufs; sie liegt deshalb nicht im Freigabecommit.
Freigabecommit: `3fb488c8718d61a73e5fa8a8e398318ee3d8b187`, Tag `v1.9`.

## Teil A – vorbereitet (Agent)

- `tools/test` (gofmt, vet, alle Go-Tests, Testbuild) grün auf dem Freigabecommit;
  `main` auf GitHub stand vor dem Signieren auf diesem Commit.
- Abhängigkeiten geprüft (SPEC.md 0): Go 1.27.5 und alle Go-Module, Etherpad 3.3.26,
  Node.js 26.15.0, Caddy 2.11.9, Nextcloud 35.0.4 mit Notes 6.1.2 und die
  Debian-Pakete waren aktuell; pnpm bleibt auf 12.4.2, weil Etherpad es über
  `packageManager` festlegt. Das Etherpad-Bündel ist wegen Plugin 0.3.0 neu gebaut und
  gepinnt (`8f2fefa1…`).
- `release/release-policy.json` erlaubt Updates ab v1.0.
- Laborabnahme `docs/v1.9/labor/abnahme.sh` mit Testbuilds bestanden (Ergebnis in
  `docs/v1.9/labor/abnahme-ergebnis.txt`), vollständig mit Erstinstallation in frischer
  VM, fünf Anbieter-Verbindungen und Update v1.8 → v1.9, ohne Abnahme auf echten
  Servern.
- `tools/release prepare` mit dem öffentlichen Release-Schlüssel
  (`SHA256:DK6nxysu5WxUkUOh95H7zuizbvoKmk6ZGF+idXa1Mmo`) und der Git-Identität des
  Herausgebers nach `dist/v1.9`.

## Teil B – Befehle des Herausgebers (ausgeführt)

```bash
cd /home/developer/ClaudeEntwicklung/FamilienWoelkchen
FW_SIGNING_KEY="$HOME/.ssh/diplomendstadium"
ssh-keygen -Y sign -f "$FW_SIGNING_KEY" -n familienwoelkchen-release dist/v1.9/release.json
ssh-keygen -Y sign -f "$FW_SIGNING_KEY" -n familienwoelkchen-bootstrap dist/v1.9/familienwoelkchen-install.sh
git -c gpg.format=ssh -c user.signingkey="$FW_SIGNING_KEY" tag -s v1.9 3fb488c8718d61a73e5fa8a8e398318ee3d8b187 -m "FamilienWölkchen v1.9"
git -c gpg.format=ssh -c gpg.ssh.allowedSignersFile=dist/v1.9/allowed_signers.git tag -v v1.9
git push origin refs/tags/v1.9
```

## Teil C – geprüft und veröffentlicht (Agent)

1. Beide Signaturen mit `ssh-keygen -Y verify` gültig (Fingerprint
   `SHA256:DK6nxysu…Mmo`), `tools/release verify` über alle Artefakte bestanden, Tag
   `v1.9` mit `Good "git" signature`, zeigt auf den Freigabecommit.
2. `gh release create v1.9 --verify-tag --draft` mit genau der Assetliste aus
   SPEC.md 26.2.
3. `tools/release verify-published --include-draft`: genau die lokal geprüften Dateien.
4. `gh release edit v1.9 --draft=false --latest`, danach `verify-published` ohne
   `--include-draft` bestanden.

## Teil D – Abnahme der veröffentlichten Dateien (Agent, SPEC.md 26.3)

In einer frischen lokalen Debian-13-VM mit den Befehlen wörtlich aus README Teil 2
(aus einer Datei ausgeführt): Fingerprint und Signatur des Startskripts gültig, alle
Nutzlastdateien bestätigt, signierte Freigabe v1.9 vom Installer angenommen, Vorprüfung
bricht nur an der fehlenden öffentlichen IPv4 ab. Das veröffentlichte Programm meldet
v1.9, Quellcommit `3fb488c`, Build-Art `release` und den Vertrauensanker des
Herausgebers. Protokoll: `docs/v1.9/labor/abnahme-veroeffentlicht.txt`.

Den echt signierten Updatepfad auf v1.9 durchläuft jede Produktivinstanz selbst
(SPEC.md 5.7); im Labor ist er von v1.8 aus mit Testbuilds derselben Programmstände
nachgewiesen.
