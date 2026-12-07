# Freigabe v1.1 – Ablauf und Befehle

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
- Laborabnahme `docs/v1.1/labor/abnahme.sh` mit Testbuilds des Programmstands
  bestanden (Ergebnis in `docs/v1.1/labor/abnahme-ergebnis.txt`): Installation,
  Werkzeuge und Podcast-Abruf, Integritätsprüfung, unerwarteter Neustart, Warnmails,
  Update von v1.1 auf einen Labor-Testbuild.
- Etherpad-Bündel aus `tools/release etherpad`; seine Prüfsumme entspricht dem Pin
  `release/etherpad.json` im Commit.
- `tools/release prepare` mit dem öffentlichen Release-Schlüssel
  (`SHA256:mzHq6epzcWtE9VQ/PkTDnvyLFMMGCJrnWschteKKcRk`) und der Git-Identität des
  Herausgebers nach `dist/v1.1`: Nutzlast, Startskript mit eingebetteten Hashes,
  Quellarchiv, SBOM, Manifest und die lokalen Prüfdateien `allowed_signers.*`.

## Teil B – Befehle des Herausgebers

Auf dem Signierrechner. `FREIGABECOMMIT` ersetzt der Agent in seiner Nachricht durch
die Commit-ID; jede Zeile einzeln kopierbar.

```bash
ssh-keygen -Y sign -f /home/nutzer/.ssh/familienwoelkchen-signer -n familienwoelkchen-release /home/nutzer/ClaudeCodeProjekte/familienwölkchen/dist/v1.1/release.json
ssh-keygen -Y sign -f /home/nutzer/.ssh/familienwoelkchen-signer -n familienwoelkchen-bootstrap /home/nutzer/ClaudeCodeProjekte/familienwölkchen/dist/v1.1/familienwoelkchen-install.sh
git -C /home/nutzer/ClaudeCodeProjekte/familienwölkchen -c gpg.format=ssh -c user.signingkey=/home/nutzer/.ssh/familienwoelkchen-signer.pub tag -s v1.1 -m "FamilienWölkchen v1.1" FREIGABECOMMIT
git -C /home/nutzer/ClaudeCodeProjekte/familienwölkchen -c gpg.format=ssh -c gpg.ssh.allowedSignersFile=/home/nutzer/ClaudeCodeProjekte/familienwölkchen/dist/v1.1/allowed_signers.git tag -v v1.1
git -C /home/nutzer/ClaudeCodeProjekte/familienwölkchen push origin v1.1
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
2. `gh release create v1.1 --verify-tag --draft` mit genau den Dateien aus der
   Assetliste (SPEC.md 26.2), keine Wildcards.
3. `tools/release verify-published --include-draft`.
4. `gh release edit v1.1 --draft=false --latest`, danach `verify-published` ohne
   `--include-draft`.

Bricht der Upload ab: den Draft ansehen und nur nachweislich fehlende Dateien einzeln
mit `gh release upload` ergänzen, nie mit `--clobber`. Scheitert ein Schritt vor der
Veröffentlichung, darf v1.1 mit korrigiertem Stand neu vorbereitet und signiert
werden; der Agent löscht dann Draft und Tag erst nach Rückfrage.

## Teil D – Abnahme der veröffentlichten Dateien (Agent, SPEC.md 26.3)

In einer frischen lokalen Debian-13-VM, genau nach README Teil 2:

1. Startskript und Signatur von
   `https://github.com/diplomendstadium/FamilienWoelkchen/releases/download/v1.1/`
   laden, Fingerprint und `ssh-keygen -Y verify` wie im README.
2. `sh familienwoelkchen-install.sh --vorpruefung --domain familie.test --ipv6 nein`:
   Das Startskript lädt und prüft alle Dateien, der Installer prüft das signierte
   Manifest und startet die Vorprüfung. Erwartet: alle Signatur- und
   Prüfsummenschritte gelingen; die Vorprüfung bricht nur bei Domain- und
   Zertifikatsprüfungen ab, weil die VM keine öffentliche Domain hat.
3. Das entpackte Programm zeigt mit `familienwoelkchen version` `v1.1`, Build-Art
   `release` und den Vertrauensanker
   `SHA256:mzHq6epzcWtE9VQ/PkTDnvyLFMMGCJrnWschteKKcRk`.

**Ergebnis (7. Dezember 2026):** Release veröffentlicht und als „Latest“ markiert;
`verify-published` bestätigt die signierten Bytes. In einer frischen lokalen
Debian-13-VM gelangen Fingerprint, Startskriptsignatur, alle Prüfsummen und die
Manifestprüfung; die Vorprüfung brach nur an der fehlenden öffentlichen IPv4 ab (die
davon abhängigen Netz-, DNS-, NTS- und Portprüfungen blieben ungeprüft). Das Programm
meldet `v1.1`, Quellcommit `2767523`, Build-Art `release` und den Vertrauensanker.
Protokoll: `docs/v1.1/labor/abnahme-veroeffentlicht.txt`.

Bestehende Instanzen mit v1.0 finden v1.1 bei der nächsten Updateprüfung um 04:00 Uhr
und installieren es nach ihrer Wartezeit; Updateanleitung für Betreiber in der
Abschlussnachricht des Agenten und in den Release-Notes.

**Korrektur:** Das traf nicht zu. v1.1 wurde ohne Updatepfad veröffentlicht
(`update_from_minimum_version` leer), deshalb lehnen v1.0-Instanzen sie ab
(`U1_FREIGABE_ABGELEHNT/pfad`) und melden „FamilienWölkchen: keine“. Die Laborabnahme
hatte nur das Update von v1.1 auf einen Testbuild mit ausdrücklich gesetztem Pfad
geprüft. Behoben mit v1.2: Updatepfad ab v1.0, und `prepare` verweigert künftig eine
Freigabe ohne Pfad, sobald es frühere Freigaben gibt (SPEC.md 26.1).
