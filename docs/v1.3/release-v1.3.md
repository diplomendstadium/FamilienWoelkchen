# Freigabe v1.3 – Ablauf und Befehle

Stand: 7. Dezember 2026. Grundlage: SPEC.md Abschnitt 26. Der Agent erledigt alles,
wofür kein privater Schlüssel nötig ist. Der Herausgeber signiert nur zwei Dateien und
den Git-Tag und pusht den Tag. Danach veröffentlicht der Agent und nimmt die
Freigabe lokal ab (SPEC.md 26.3). Der Agent hat keinen privaten Schlüssel angefordert,
erzeugt oder verwendet.

Die Freigabe-Commit-ID steht nicht in dieser Datei, weil sie in dem Commit liegt, den
sie freigibt. Der Agent nennt sie zusammen mit den fertig ausgefüllten Befehlen aus
Teil B in seiner Abschlussnachricht, erst wenn alles andere fertig ist.

## Teil A – vorbereitet (Agent)

- `tools/test` (gofmt, vet, alle Go-Tests) grün auf dem Freigabecommit; `main` auf
  GitHub steht auf diesem Commit.
- `release/release-policy.json` erlaubt Updates ab v1.0; `prepare` hat das gegen die
  früheren Freigaben v1.0 bis v1.2 geprüft.
- Laborabnahme `docs/v1.3/labor/abnahme.sh` mit Testbuilds bestanden (Ergebnis in
  `docs/v1.3/labor/abnahme-ergebnis.txt`): frische Installation mit erzwingenden
  AppArmor-Profilen ohne Verweigerung, Werkzeuge als Apps, Impressum,
  Empfangsvermerk, Leeren des DNS-Zwischenspeichers, VPN, Update aus dem Adminweg
  mit Wartungsseite, Ausgang über eine Anbieter-VM mit sieben Störungen ohne direkten
  Weg und Neustart; Update von v1.2 auf v1.3 mit Selbsttest und Integritätsprüfung
  danach. Updates von v1.0 und v1.1 auf v1.3 wurden im Labor nicht durchlaufen
  (nach Absprache entfallen); sie nutzen den Updater der alten Version, der mit der
  v1.2-Abnahme geprüft ist, aber den neuen v1.3-Installer.
- Etherpad-Bündel aus `tools/release etherpad`; seine Prüfsumme entspricht dem Pin
  `release/etherpad.json` im Commit.
- `tools/release prepare` mit dem öffentlichen Release-Schlüssel
  (`SHA256:mzHq6epzcWtE9VQ/PkTDnvyLFMMGCJrnWschteKKcRk`) und der Git-Identität des
  Herausgebers nach `dist/v1.3`: Nutzlast, Startskript mit eingebetteten Hashes,
  Quellarchiv, SBOM, Manifest und die lokalen Prüfdateien `allowed_signers.*`.

## Teil B – Befehle des Herausgebers

Auf dem Signierrechner. `FREIGABECOMMIT` ersetzt der Agent in seiner Nachricht durch
die Commit-ID; jede Zeile einzeln kopierbar.

```bash
ssh-keygen -Y sign -f /home/nutzer/.ssh/familienwoelkchen-signer -n familienwoelkchen-release /home/nutzer/ClaudeCodeProjekte/familienwölkchen/dist/v1.3/release.json
ssh-keygen -Y sign -f /home/nutzer/.ssh/familienwoelkchen-signer -n familienwoelkchen-bootstrap /home/nutzer/ClaudeCodeProjekte/familienwölkchen/dist/v1.3/familienwoelkchen-install.sh
git -C /home/nutzer/ClaudeCodeProjekte/familienwölkchen -c gpg.format=ssh -c user.signingkey=/home/nutzer/.ssh/familienwoelkchen-signer.pub tag -s v1.3 -m "FamilienWölkchen v1.3" FREIGABECOMMIT
git -C /home/nutzer/ClaudeCodeProjekte/familienwölkchen -c gpg.format=ssh -c gpg.ssh.allowedSignersFile=/home/nutzer/ClaudeCodeProjekte/familienwölkchen/dist/v1.3/allowed_signers.git tag -v v1.3
git -C /home/nutzer/ClaudeCodeProjekte/familienwölkchen push origin v1.3
```

`git tag -v` muss mit `Good "git" signature for …` enden; sonst den Tag nicht pushen
und dem Agenten die Ausgabe zeigen.

Herausgeber-Checkliste (SPEC.md 26.1):

- Eine passphrasegeschützte Offline-Kopie des privaten Release-Schlüssels liegt
  getrennt vom Signierrechner; ihre Lesbarkeit wird gelegentlich geprüft.
- Signiert wird nur auf dem eigenen Signierrechner; der private Schlüssel gelangt nie
  auf Server, Repository, CI oder in eine Weboberfläche.

## Teil C – prüfen und veröffentlichen (Agent)

1. Beide Signaturen mit `ssh-keygen -Y verify` gegen `allowed_signers.release` und
   `allowed_signers.bootstrap` prüfen, danach `tools/release verify` über alle
   Artefakte; den gepushten Tag mit `git tag -v` gegen `allowed_signers.git` prüfen.
2. `gh release create v1.3 --verify-tag --draft` mit genau den Dateien aus der
   Assetliste (SPEC.md 26.2), keine Wildcards.
3. `tools/release verify-published --include-draft`.
4. `gh release edit v1.3 --draft=false --latest`, danach `verify-published` ohne
   `--include-draft`.

Bricht der Upload ab: den Draft ansehen und nur nachweislich fehlende Dateien einzeln
mit `gh release upload` ergänzen, nie mit `--clobber`. Scheitert ein Schritt vor der
Veröffentlichung, darf v1.3 mit korrigiertem Stand neu vorbereitet und signiert
werden; der Agent löscht dann Draft und Tag erst nach Rückfrage.

## Teil D – Abnahme der veröffentlichten Dateien (Agent, SPEC.md 26.3)

In einer frischen lokalen Debian-13-VM, genau nach README Teil 2:

1. Startskript und Signatur von
   `https://github.com/diplomendstadium/FamilienWoelkchen/releases/download/v1.3/`
   laden, Fingerprint und `ssh-keygen -Y verify` wie im README.
2. `sh familienwoelkchen-install.sh --vorpruefung --domain familie.test --ipv6 nein`:
   Das Startskript lädt und prüft alle Dateien, der Installer prüft das signierte
   Manifest und startet die Vorprüfung. Erwartet: alle Signatur- und
   Prüfsummenschritte gelingen; die Vorprüfung bricht nur bei Domain- und
   Zertifikatsprüfungen ab, weil die VM keine öffentliche Domain hat.
3. Das entpackte Programm zeigt mit `familienwoelkchen version` `v1.3`, Build-Art
   `release` und den Vertrauensanker
   `SHA256:mzHq6epzcWtE9VQ/PkTDnvyLFMMGCJrnWschteKKcRk`.

Den echt signierten Updatepfad auf v1.3 durchläuft jede Produktivinstanz selbst
(SPEC.md 5.7); im Labor ist er von v1.2 aus mit Testbuilds derselben Programmstände
nachgewiesen. Eine echte Freigabe lässt sich lokal nicht vollständig installieren,
weil die Vorprüfung eine öffentliche Domain verlangt.
