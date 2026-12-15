# Freigabe v1.10 – Ablauf und Befehle

Stand: 15. Dezember 2026. Grundlage: SPEC.md Abschnitt 26. Der Agent erledigt alles,
wofür kein privater Schlüssel nötig ist. Der Herausgeber signiert zwei Dateien und
den Git-Tag und pusht den Tag; signiert wird in der Entwicklungsumgebung des
Herausgebers. Danach veröffentlicht der Agent und nimmt die Freigabe lokal ab
(SPEC.md 26.3). Der Agent hat keinen privaten Schlüssel angefordert, erzeugt oder
verwendet.

Diese Datei liegt im Freigabecommit (Lehre aus v1.9). Freigabecommit ist der Commit,
der sie einführt:

```bash
git log -1 --format=%H -- docs/v1.10/release-v1.10.md
```

## Teil A – vorbereitet (Agent)

- `tools/test` (gofmt, vet, alle Go-Tests, Testbuild) grün; `main` auf GitHub steht vor
  dem Signieren auf dem Freigabecommit.
- Abhängigkeiten geprüft (SPEC.md 0): Etherpad 3.3.27 und `golang.org/x/exp`
  aktualisiert. Go 1.27.5 und die übrigen Go-Module, Node.js 26.15.0, Caddy 2.11.9,
  Nextcloud 35.0.4 mit Notes 6.1.2 und die Debian-Pakete waren aktuell. pnpm bleibt auf
  12.4.2, weil Etherpad es über `packageManager` festlegt. Das Etherpad-Bündel ist ohne
  ungenutzte Datenbanktreiber und ohne `pac-proxy-agent` neu gebaut und gepinnt
  (`601058f2…`, 468 Pakete, OSV-Abgleich ohne Treffer).
- `release/release-policy.json` erlaubt Updates ab v1.0.
- Laborabnahme `docs/v1.10/labor/abnahme.sh` mit Testbuilds (Ergebnis in
  `docs/v1.10/labor/abnahme-ergebnis.txt`). Sie ist vollständig: Erstinstallation in
  frischer VM mit Wiederherstellung, Ausgangs-Mixer mit fünf Verbindungen,
  Lückenabgleich mit nachgebildetem osv.dev und Update v1.9 → v1.10. Ohne Abnahme auf
  echten Servern.
- Nach dem Push: `tools/release etherpad` und `tools/release prepare` mit dem
  öffentlichen Release-Schlüssel
  (`SHA256:DK6nxysu5WxUkUOh95H7zuizbvoKmk6ZGF+idXa1Mmo`) und der Git-Identität des
  Herausgebers nach `dist/v1.10`.

## Teil B – Befehle des Herausgebers

Erst ausführen, wenn der Agent Teil A mit der Commit-ID gemeldet hat. `COMMIT` ist die
ID des Freigabecommits (Befehl oben).

```bash
cd /home/developer/ClaudeEntwicklung/FamilienWoelkchen
FW_SIGNING_KEY="$HOME/.ssh/diplomendstadium"
COMMIT=$(git log -1 --format=%H -- docs/v1.10/release-v1.10.md)
ssh-keygen -Y sign -f "$FW_SIGNING_KEY" -n familienwoelkchen-release dist/v1.10/release.json
ssh-keygen -Y sign -f "$FW_SIGNING_KEY" -n familienwoelkchen-bootstrap dist/v1.10/familienwoelkchen-install.sh
git -c gpg.format=ssh -c user.signingkey="$FW_SIGNING_KEY" tag -s v1.10 "$COMMIT" -m "FamilienWölkchen v1.10"
git -c gpg.format=ssh -c gpg.ssh.allowedSignersFile=dist/v1.10/allowed_signers.git tag -v v1.10
git push origin refs/tags/v1.10
```

## Teil C – prüfen und veröffentlichen (Agent, nach Teil B)

1. Beide Signaturen mit `ssh-keygen -Y verify` gegen den Fingerprint
   `SHA256:DK6nxysu…Mmo` prüfen, `tools/release verify` über alle Artefakte, Tag
   `v1.10` mit gültiger Signatur auf dem Freigabecommit.
2. `gh release create v1.10 --verify-tag --draft` mit genau der Assetliste aus
   SPEC.md 26.2.
3. `tools/release verify-published --include-draft`: genau die lokal geprüften Dateien.
4. `gh release edit v1.10 --draft=false --latest`, danach `verify-published` ohne
   `--include-draft`.

## Teil D – Abnahme der veröffentlichten Dateien (Agent, SPEC.md 26.3)

In einer frischen lokalen Debian-13-VM mit den Befehlen wörtlich aus README Teil 2,
aus einer Datei ausgeführt (nicht über SSH-Quoting): Fingerprint und Signatur des
Startskripts, alle Nutzlastdateien, signierte Freigabe v1.10 vom Installer
angenommen, Programm meldet v1.10, Quellcommit und Build-Art `release`. Protokoll:
`docs/v1.10/labor/abnahme-veroeffentlicht.txt`.
