# Freigabe v1.0 – Befehle und Abnahme für den Herausgeber

Stand: 6. Dezember 2026. Grundlage: SPEC.md Abschnitt 26. Signieren, Taggen und
Veröffentlichen führt allein der Herausgeber aus; der Entwickleragent hat dafür
keinen privaten Schlüssel angefordert, erzeugt oder verwendet. **v1.0 ist bis
dahin nicht signiert und nicht veröffentlicht.**

Die geprüfte Commit-ID steht nicht in dieser Datei, weil sie in dem Commit liegt,
den sie freigibt. Der Agent nennt sie in seiner Abschlussnachricht und im
Stufenbericht S9. Die Befehle unten prüfen, dass genau dieser Commit ausgecheckt ist.

## Vorab geprüft (Agent)

- `tools/test` (gofmt, vet, alle Go-Tests) grün auf dem Freigabecommit.
- `tools/release prepare` mit dem öffentlichen Release-Schlüssel (ohne Signatur) in
  einer Prüfumgebung: alle Nutzlastdateien, Startskript mit eingebetteten Hashes,
  Quellarchiv, SBOM, Manifest; zwei Läufe liefern byteidentische Nutzlast, nur
  `published_at` im Manifest unterscheidet sich. Ein fremder Signierschlüssel
  (Testschlüssel) bricht mit „ist nicht der Release-Schlüssel“ ab (T27, T30).
- Etherpad-Bündel: die Prüfsumme des lokal gebauten Bündels entspricht dem Pin
  `release/etherpad.json` im Commit.
- Testbuilds desselben Codes liefen auf dem Hetzner-Testserver (Installation,
  Updates, Sicherung, Wiederherstellung, Referenzlast); Ergebnisse im Stufenbericht S9.

## Herausgeber-Checkliste (SPEC.md 26.1)

- Eine passphrasegeschützte Offline-Kopie des privaten Release-Schlüssels liegt
  getrennt vom Signierrechner, etwa auf einem USB-Stick an einem sicheren Ort; ihre
  Lesbarkeit wird gelegentlich geprüft.
- Signiert wird nur auf dem eigenen Signierrechner; der private Schlüssel gelangt nie
  auf Server, Repository, CI oder in eine Weboberfläche.
- Vor dem Veröffentlichen ist die echt signierte Freigabe auf einer frischen VM aus
  den lokalen Dateien abgenommen (Teil B unten).

Voraussetzungen auf dem Signierrechner: Go-Toolchain aus `go.mod`, Node.js 26 und
Netz zu GitHub und npm (Etherpad-Bündel), OpenSSH ≥ 8.9, `gh` (GitHub CLI, etwa `apt install gh`) mit
Schreibzugang zu `diplomendstadium/FamilienWoelkchen` (`gh auth login`), sauberer Klon auf dem Freigabecommit.

## Teil A – vorbereiten, signieren, lokal prüfen

Drei Werte trägst du selbst ein:

- `FW_SIGNING_KEY`: Pfad zu deinem privaten Release-Schlüssel; die Datei mit der
  Endung `.pub` daneben ist der öffentliche Teil.
- `FW_SOURCE_COMMIT`: die Commit-ID aus der Abschlussnachricht des Agenten.
- `FW_GIT_SIGNER_IDENTITY`: die Identität, mit der du Git-Tags signierst (der Wert
  von `user.email` in deiner Git-Konfiguration); `prepare` schreibt sie nur in die
  lokale Prüfdatei `allowed_signers.git`.

```bash
set -euo pipefail
cd /home/nutzer/ClaudeCodeProjekte/familienwölkchen

FW_VERSION='v1.0'
FW_SIGNING_KEY='/ABSOLUTER/PFAD/ZUM/SSH-SIGNIERSCHLUESSEL'
FW_SIGNING_PUBLIC_KEY="${FW_SIGNING_KEY}.pub"
FW_RELEASE_DIR="dist/${FW_VERSION}"
FW_SOURCE_COMMIT='FREIGABECOMMIT'
FW_GIT_SIGNER_IDENTITY='GIT-SIGNIERIDENTITAET'
FW_EXPECTED_FINGERPRINT='SHA256:mzHq6epzcWtE9VQ/PkTDnvyLFMMGCJrnWschteKKcRk'

# Genau der geprüfte Commit, ohne Änderungen im Arbeitsbaum.
test "$(git rev-parse --verify HEAD)" = "$FW_SOURCE_COMMIT"
test -z "$(git status --porcelain)"
tools/test

ssh-keygen -l -E sha256 -f "$FW_SIGNING_PUBLIC_KEY"
test "$(ssh-keygen -l -E sha256 -f "$FW_SIGNING_PUBLIC_KEY" | awk '{print $2}')" \
  = "$FW_EXPECTED_FINGERPRINT"

# Etherpad-Bündel reproduzierbar bauen (Node.js 26, Netz zu GitHub und npm). Die
# Prüfsumme muss dem Pin release/etherpad.json im Commit entsprechen.
tools/release etherpad --output "$FW_RELEASE_DIR.etherpad.tar.gz"

tools/release prepare \
  --version "$FW_VERSION" \
  --commit "$FW_SOURCE_COMMIT" \
  --etherpad "$FW_RELEASE_DIR.etherpad.tar.gz" \
  --signing-public-key "$FW_SIGNING_PUBLIC_KEY" \
  --git-signer-identity "$FW_GIT_SIGNER_IDENTITY" \
  --output "$FW_RELEASE_DIR"

ssh-keygen -Y sign \
  -f "$FW_SIGNING_KEY" \
  -n familienwoelkchen-release \
  "$FW_RELEASE_DIR/release.json"

ssh-keygen -Y verify \
  -f "$FW_RELEASE_DIR/allowed_signers.release" \
  -I familienwoelkchen-release \
  -n familienwoelkchen-release \
  -s "$FW_RELEASE_DIR/release.json.sig" \
  < "$FW_RELEASE_DIR/release.json"

ssh-keygen -Y sign \
  -f "$FW_SIGNING_KEY" \
  -n familienwoelkchen-bootstrap \
  "$FW_RELEASE_DIR/familienwoelkchen-install.sh"

ssh-keygen -Y verify \
  -f "$FW_RELEASE_DIR/allowed_signers.bootstrap" \
  -I familienwoelkchen-release \
  -n familienwoelkchen-bootstrap \
  -s "$FW_RELEASE_DIR/familienwoelkchen-install.sh.sig" \
  < "$FW_RELEASE_DIR/familienwoelkchen-install.sh"

tools/release verify \
  --manifest "$FW_RELEASE_DIR/release.json" \
  --signature "$FW_RELEASE_DIR/release.json.sig" \
  --allowed-signers "$FW_RELEASE_DIR/allowed_signers.release" \
  --bootstrap-allowed-signers "$FW_RELEASE_DIR/allowed_signers.bootstrap" \
  --artifact-dir "$FW_RELEASE_DIR"
```

## Teil B – Abnahme auf einer frischen VM (SPEC.md 26.3)

Eine frische VM mit Debian 13 amd64 (etwa Hetzner CX22: 2 vCPU, 4 GB, 40 GB),
Port 25 freigeschaltet, DNS-Einträge der Testdomain wie in README Teil 2 auf ihre
Adressen. `VM` ist ihre IPv4, `DOMAIN` die Testdomain.

Dateien kopieren (auf dem Signierrechner):

```bash
ssh root@VM 'mkdir -p /root/familienwoelkchen'
```

```bash
scp dist/v1.0/release.json dist/v1.0/release.json.sig dist/v1.0/familienwoelkchen-install.sh dist/v1.0/familienwoelkchen-install.sh.sig dist/v1.0/familienwoelkchen-v1.0-linux-amd64.tar.gz dist/v1.0/familienwoelkchen-v1.0-etherpad-linux-amd64.tar.gz dist/v1.0/familienwoelkchen-v1.0-source.tar.gz dist/v1.0/sbom.json dist/v1.0/DEPENDENCIES.md dist/v1.0/LICENSE dist/v1.0/README.md dist/v1.0/PROMPT.md dist/v1.0/SPEC.md dist/v1.0/RELEASE_NOTES.md root@VM:/root/familienwoelkchen/
```

Auf der VM als root genau nach README Teil 2, Schritt 1 bis 3: öffentlichen Schlüssel
in `herausgeber.pub` schreiben und den Fingerprint vergleichen, `allowed_signers.bootstrap`
anlegen, `ssh-keygen -Y verify …` (Ausgabe beginnt mit
`Good "familienwoelkchen-bootstrap" signature`), dann:

```bash
cd /root/familienwoelkchen && sh familienwoelkchen-install.sh --vorpruefung --domain DOMAIN
```

```bash
cd /root/familienwoelkchen && sh familienwoelkchen-install.sh --domain DOMAIN
```

Das Startskript nimmt die Dateien neben sich und lädt nichts von GitHub.

Prüfliste:

1. `familienwoelkchen version` zeigt `v1.0`, Build-Art `release` und den
   Vertrauensanker `SHA256:mzHq6epzcWtE9VQ/PkTDnvyLFMMGCJrnWschteKKcRk`, keinen
   Testbuild-Hinweis.
2. `sudo familienwoelkchen selbsttest` endet mit `0 Probleme`.
3. Anmeldung im Browser an `admin.DOMAIN`, `mail.DOMAIN` und `vpn.DOMAIN` mit den
   einmal angezeigten Startpasswörtern: Erstwechsel, TOTP-Einrichtung, Codes.
4. Nextcloud `cloud.DOMAIN` als hausmeister mit TOTP; eine Datei hochladen.
5. Etherpad `pad.DOMAIN`: ein Pad anlegen und darin schreiben.
6. VPN: ein Gerät anlegen, QR-Code mit der WireGuard-App scannen, eine Seite laden.
7. Mail: in der Mailoberfläche Port 25 prüfen, Testmail an die Prüfadresse, dann
   Postfach in Thunderbird einrichten und eine Mail senden und empfangen.
8. Sicherung: Sicherungsschlüssel eintragen, Vollbackup herunterladen und auf dem
   eigenen Rechner nach README prüfen (`familienwoelkchen restore --archiv - --pruefen`).

Scheitert ein Punkt, wird v1.0 so nicht veröffentlicht: die signierten Dateien
löschen (`rm -r dist/v1.0 dist/v1.0.etherpad.tar.gz`), die VM verwerfen, den Fehler
melden. Dieselbe Version darf mit korrigiertem Stand neu vorbereitet und signiert
werden, solange sie nie veröffentlicht wurde.

## Teil C – Tag, Draft, Prüfung, Veröffentlichung

Erst nach bestandener Abnahme, in derselben Shell wie Teil A (gleiche Variablen):

```bash
git -c gpg.format=ssh -c user.signingkey="$FW_SIGNING_KEY" \
  tag -s "$FW_VERSION" "$FW_SOURCE_COMMIT" \
  -m "FamilienWölkchen ${FW_VERSION}"

git -c gpg.format=ssh \
  -c gpg.ssh.allowedSignersFile="$FW_RELEASE_DIR/allowed_signers.git" \
  tag -v "$FW_VERSION"

git push origin "$FW_SOURCE_COMMIT:refs/heads/main"
git push origin "refs/tags/$FW_VERSION"

gh release create "$FW_VERSION" \
  --repo diplomendstadium/FamilienWoelkchen \
  --verify-tag \
  --draft \
  --title "FamilienWölkchen ${FW_VERSION}" \
  --notes-file "$FW_RELEASE_DIR/RELEASE_NOTES.md" \
  "$FW_RELEASE_DIR/release.json" \
  "$FW_RELEASE_DIR/release.json.sig" \
  "$FW_RELEASE_DIR/familienwoelkchen-install.sh" \
  "$FW_RELEASE_DIR/familienwoelkchen-install.sh.sig" \
  "$FW_RELEASE_DIR/familienwoelkchen-${FW_VERSION}-linux-amd64.tar.gz" \
  "$FW_RELEASE_DIR/familienwoelkchen-${FW_VERSION}-etherpad-linux-amd64.tar.gz" \
  "$FW_RELEASE_DIR/familienwoelkchen-${FW_VERSION}-source.tar.gz" \
  "$FW_RELEASE_DIR/sbom.json" \
  "$FW_RELEASE_DIR/DEPENDENCIES.md" \
  "$FW_RELEASE_DIR/LICENSE" \
  "$FW_RELEASE_DIR/README.md" \
  "$FW_RELEASE_DIR/PROMPT.md" \
  "$FW_RELEASE_DIR/SPEC.md" \
  "$FW_RELEASE_DIR/RELEASE_NOTES.md"

tools/release verify-published \
  --repo diplomendstadium/FamilienWoelkchen \
  --version "$FW_VERSION" \
  --manifest "$FW_RELEASE_DIR/release.json" \
  --allowed-signers "$FW_RELEASE_DIR/allowed_signers.release" \
  --include-draft

gh release edit "$FW_VERSION" \
  --repo diplomendstadium/FamilienWoelkchen \
  --draft=false \
  --latest
```

`git push origin "$FW_SOURCE_COMMIT:refs/heads/main"` setzt voraus, dass `main` auf
GitHub genau auf dem Freigabecommit steht oder davor liegt; liegt `main` schon
weiter, bricht der Push ab (nicht mit `--force` übergehen, sondern melden).

Bricht der Upload ab: den Draft mit `gh release view v1.0 --repo
diplomendstadium/FamilienWoelkchen --json assets` ansehen und nur nachweislich
fehlende Dateien einzeln mit `gh release upload v1.0 DATEI --repo
diplomendstadium/FamilienWoelkchen` ergänzen, nie mit `--clobber`. Danach
`verify-published` wiederholen.
