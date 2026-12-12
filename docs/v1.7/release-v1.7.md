# Freigabe v1.7 – Ablauf und Befehle

Stand: 12. Dezember 2026. Grundlage: SPEC.md Abschnitt 26. Der Agent erledigt alles,
wofür kein privater Schlüssel nötig ist. Der Herausgeber signiert zwei Dateien und
den Git-Tag und pusht den Tag; signiert wird in der Entwicklungsumgebung des
Herausgebers. Danach veröffentlicht der Agent und nimmt die Freigabe lokal ab
(SPEC.md 26.3). Der Agent hat keinen privaten Schlüssel angefordert, erzeugt oder
verwendet.

Die Freigabe-Commit-ID steht nicht in dieser Datei, weil sie in dem Commit liegt, den
sie freigibt. Der Agent nennt sie zusammen mit den fertig ausgefüllten Befehlen aus
Teil B in seiner Abschlussnachricht, erst wenn alles andere fertig ist.

## Teil A – vorbereitet (Agent)

- `tools/test` (gofmt, vet, alle Go-Tests) grün auf dem Freigabecommit; `main` auf
  GitHub steht auf diesem Commit.
- Alle Abhängigkeiten und mitgelieferten Komponenten auf aktuellem Stand (SPEC.md 0):
  Go-Module (`modernc.org/memory` 1.13.2, `x/exp`), Etherpad 3.3.26 mit neu
  aufgelöstem Lockfile, Komponentenrahmen ab Nextcloud 35.0.4 und Notes 6.1.2;
  Toolchain go1.27.5, Node.js 26.15.0, Caddy 2.11.9, pnpm 12.4.2 (Etherpads
  `packageManager`) und die Debian-Pakete waren bereits aktuell. Keine Komponente ist
  bewusst auf einem älteren Stand geblieben.
- `release/release-policy.json` erlaubt Updates ab v1.0; `prepare` prüft das gegen
  die früheren Freigaben v1.0 bis v1.6.
- Laborabnahme `docs/v1.7/labor/abnahme.sh` mit Testbuilds bestanden (Ergebnis in
  `docs/v1.7/labor/abnahme-ergebnis.txt`), Umfang siehe `docs/v1.7/labor/README.md`;
  auf Wunsch des Herausgebers schlank, mit dem Ausgangsstand der betroffenen
  Produktivinstanz (v1.6, Nextcloud 35.0.3), ohne Abnahme auf echten Servern.
- Etherpad-Bündel aus `tools/release etherpad`; seine Prüfsumme entspricht dem Pin
  `release/etherpad.json` im Commit.
- `tools/release prepare` mit dem öffentlichen Release-Schlüssel
  (`SHA256:DK6nxysu5WxUkUOh95H7zuizbvoKmk6ZGF+idXa1Mmo`, aus
  `internal/releasekey/releasekey.go`) und der Git-Identität des Herausgebers nach
  `dist/v1.7`: Nutzlast, Startskript mit eingebetteten Hashes, Quellarchiv, SBOM,
  Manifest und die lokalen Prüfdateien `allowed_signers.*`.

## Teil B – Befehle des Herausgebers

In der Entwicklungsumgebung, im Repository. Der private Signierschlüssel liegt neben
seinem öffentlichen Teil `~/.ssh/diplomendstadium.pub` und verlässt den Rechner nicht;
`FREIGABECOMMIT` ersetzt der Agent in seiner Nachricht durch die Commit-ID.

```bash
cd /home/developer/ClaudeEntwicklung/FamilienWoelkchen
K=/home/developer/.ssh/diplomendstadium
ssh-keygen -l -E sha256 -f "$K"
ssh-keygen -Y sign -f "$K" -n familienwoelkchen-release dist/v1.7/release.json
ssh-keygen -Y sign -f "$K" -n familienwoelkchen-bootstrap dist/v1.7/familienwoelkchen-install.sh
git -c gpg.format=ssh -c user.signingkey="$K" tag -s v1.7 -m "FamilienWölkchen v1.7" FREIGABECOMMIT
git -c gpg.format=ssh -c gpg.ssh.allowedSignersFile=dist/v1.7/allowed_signers.git tag -v v1.7
git push origin refs/tags/v1.7
```

Die erste `ssh-keygen -l`-Zeile muss `SHA256:DK6nxysu5WxUkUOh95H7zuizbvoKmk6ZGF+idXa1Mmo`
zeigen. `git tag -v` muss mit `Good "git" signature for …` enden; sonst den Tag nicht
pushen und dem Agenten die Ausgabe zeigen.

Herausgeber-Checkliste (SPEC.md 26.1):

- Eine passphrasegeschützte Offline-Kopie des privaten Release-Schlüssels liegt
  getrennt vom Signierrechner; ihre Lesbarkeit wird gelegentlich geprüft.
- Der private Schlüssel gelangt nie auf Server, Repository, CI oder in eine
  Weboberfläche und nie in eine Nachricht an den Agenten.

## Teil C – prüfen und veröffentlichen (Agent)

1. Beide Signaturen mit `ssh-keygen -Y verify` gegen `allowed_signers.release` und
   `allowed_signers.bootstrap` prüfen, danach `tools/release verify` über alle
   Artefakte; den gepushten Tag mit `git tag -v` gegen `allowed_signers.git` prüfen.
2. `gh release create v1.7 --verify-tag --draft` mit genau den Dateien aus der
   Assetliste (SPEC.md 26.2), keine Wildcards.
3. `tools/release verify-published --include-draft`.
4. `gh release edit v1.7 --draft=false --latest`, danach `verify-published` ohne
   `--include-draft`.

Bricht der Upload ab: den Draft ansehen und nur nachweislich fehlende Dateien einzeln
mit `gh release upload` ergänzen, nie mit `--clobber`. Scheitert ein Schritt vor der
Veröffentlichung, darf v1.7 mit korrigiertem Stand neu vorbereitet und signiert
werden; der Agent löscht dann Draft und Tag erst nach Rückfrage.

## Teil D – Abnahme der veröffentlichten Dateien (Agent, SPEC.md 26.3)

In einer frischen lokalen Debian-13-VM, genau nach README Teil 2:

1. Startskript und Signatur von
   `https://github.com/diplomendstadium/FamilienWoelkchen/releases/download/v1.7/`
   laden, Fingerprint und `ssh-keygen -Y verify` wie im README.
2. `sh familienwoelkchen-install.sh --vorpruefung --domain familie.test --ipv6 nein`:
   Das Startskript lädt und prüft alle Dateien, der Installer prüft das signierte
   Manifest und startet die Vorprüfung. Erwartet: alle Signatur- und
   Prüfsummenschritte gelingen; die Vorprüfung bricht nur bei Domain- und
   Zertifikatsprüfungen ab, weil die VM keine öffentliche Domain hat.
3. Das entpackte Programm zeigt mit `familienwoelkchen version` `v1.7`, Build-Art
   `release` und den Vertrauensanker
   `SHA256:DK6nxysu5WxUkUOh95H7zuizbvoKmk6ZGF+idXa1Mmo`.

Den echt signierten Updatepfad auf v1.7 durchläuft jede Produktivinstanz selbst
(SPEC.md 5.7); im Labor ist er von v1.6 mit Nextcloud 35.0.3 aus mit Testbuilds
derselben Programmstände im Terminal nachgewiesen, einschließlich des folgenden
Nextcloud-Updates auf 35.0.4.
