# Freigabe v1.0 – Ablauf und Befehle

Stand: 6. Dezember 2026. Grundlage: SPEC.md Abschnitt 26 mit der Entscheidung V-S9-7.
Der Agent erledigt alles, wofür kein privater Schlüssel nötig ist. Der Herausgeber
signiert nur zwei Dateien und den Git-Tag und pusht den Tag. Danach veröffentlicht
der Agent und nimmt die Freigabe auf einer frischen VM ab. Der Agent hat keinen
privaten Schlüssel angefordert, erzeugt oder verwendet.

Die Freigabe-Commit-ID steht nicht in dieser Datei, weil sie in dem Commit liegt, den
sie freigibt. Der Agent nennt sie zusammen mit den fertig ausgefüllten Befehlen aus
Teil B in seiner Abschlussnachricht.

## Teil A – vorbereitet (Agent)

- `tools/test` (gofmt, vet, alle Go-Tests) grün auf dem Freigabecommit; `main` auf
  GitHub steht auf diesem Commit.
- Etherpad-Bündel aus `tools/release etherpad`; seine Prüfsumme entspricht dem Pin
  `release/etherpad.json` im Commit.
- `tools/release prepare` mit dem öffentlichen Release-Schlüssel
  (`SHA256:mzHq6epzcWtE9VQ/PkTDnvyLFMMGCJrnWschteKKcRk`) und der Git-Identität des
  Herausgebers nach `dist/v1.0`: Nutzlast, Startskript mit eingebetteten Hashes,
  Quellarchiv, SBOM, Manifest und die lokalen Prüfdateien `allowed_signers.*`. Zwei
  Läufe liefern byteidentische Nutzlast; ein fremder Schlüssel bricht ab (T27, T30).
- Testbuilds desselben Codes liefen auf dem Hetzner-Testserver (Installation,
  Updates, Sicherung, Wiederherstellung, Referenzlast); Ergebnisse im Stufenbericht S9.

## Teil B – Befehle des Herausgebers

Auf dem Signierrechner, einmalig vorher: `gh auth login` (GitHub-Zugang für den Agenten
in Teil C). `FREIGABECOMMIT` ersetzt der Agent in seiner Nachricht durch die
Commit-ID; jede Zeile einzeln kopierbar.

```bash
ssh-keygen -Y sign -f /home/nutzer/.ssh/familienwoelkchen-signer -n familienwoelkchen-release /home/nutzer/ClaudeCodeProjekte/familienwölkchen/dist/v1.0/release.json
ssh-keygen -Y sign -f /home/nutzer/.ssh/familienwoelkchen-signer -n familienwoelkchen-bootstrap /home/nutzer/ClaudeCodeProjekte/familienwölkchen/dist/v1.0/familienwoelkchen-install.sh
git -C /home/nutzer/ClaudeCodeProjekte/familienwölkchen -c gpg.format=ssh -c user.signingkey=/home/nutzer/.ssh/familienwoelkchen-signer.pub tag -s v1.0 -m "FamilienWölkchen v1.0" FREIGABECOMMIT
git -C /home/nutzer/ClaudeCodeProjekte/familienwölkchen -c gpg.format=ssh -c gpg.ssh.allowedSignersFile=/home/nutzer/ClaudeCodeProjekte/familienwölkchen/dist/v1.0/allowed_signers.git tag -v v1.0
git -C /home/nutzer/ClaudeCodeProjekte/familienwölkchen push origin v1.0
```

`git tag -v` muss mit `Good "git" signature for …` enden; sonst den Tag nicht pushen
und dem Agenten die Ausgabe zeigen.

Herausgeber-Checkliste (SPEC.md 26.1):

- Eine passphrasegeschützte Offline-Kopie des privaten Release-Schlüssels liegt
  getrennt vom Signierrechner, etwa auf einem USB-Stick an einem sicheren Ort; ihre
  Lesbarkeit wird gelegentlich geprüft.
- Signiert wird nur auf dem eigenen Signierrechner; der private Schlüssel gelangt nie
  auf Server, Repository, CI oder in eine Weboberfläche.
- Unmittelbar nach dem Veröffentlichen wird die Freigabe auf einer frischen VM nach
  README abgenommen (Teil D).

## Teil C – prüfen und veröffentlichen (Agent)

1. Beide Signaturen mit `ssh-keygen -Y verify` gegen `allowed_signers.release` und
   `allowed_signers.bootstrap` prüfen, danach `tools/release verify` über alle
   Artefakte; den gepushten Tag mit `git tag -v` gegen `allowed_signers.git` prüfen.
2. `gh release create v1.0 --verify-tag --draft` mit genau den Dateien aus der
   Assetliste (SPEC.md 26.2), keine Wildcards.
3. `tools/release verify-published --include-draft`: lädt die Draft-Dateien zurück und
   vergleicht Identität, Version, Commit, Signatur, Hashes und Größen.
4. `gh release edit v1.0 --draft=false --latest`, danach `verify-published` ohne
   `--include-draft`.

Bricht der Upload ab: den Draft ansehen und nur nachweislich fehlende Dateien einzeln
mit `gh release upload` ergänzen, nie mit `--clobber`. Scheitert ein Schritt vor der
Veröffentlichung, darf v1.0 mit korrigiertem Stand neu vorbereitet und signiert
werden; der Agent löscht dann Draft und Tag erst nach Rückfrage.

## Teil D – Abnahme auf frischer VM (Agent, SPEC.md 26.3)

Der Herausgeber stellt eine frische VM bereit (etwa den Hetzner-Testserver per
„Rebuild“ mit Debian 13 und dem SSH-Schlüssel des Agenten); die DNS-Einträge der
Testdomain zeigen wie in README Teil 2 auf ihre Adressen, Port 25 ist frei.

Der Agent folgt README Teil 2 wörtlich: Startskript und Signatur von GitHub laden,
Fingerprint und Signatur prüfen, Vorprüfung, Installation. Prüfliste:

1. `familienwoelkchen version` zeigt `v1.0`, Build-Art `release` und den
   Vertrauensanker `SHA256:mzHq6epzcWtE9VQ/PkTDnvyLFMMGCJrnWschteKKcRk`, keinen
   Testbuild-Hinweis.
2. `familienwoelkchen selbsttest` endet mit `0 Probleme`.
3. Anmeldung an `admin.DOMAIN`, `mail.DOMAIN` und `vpn.DOMAIN` mit den einmal
   angezeigten Startpasswörtern: Erstwechsel, TOTP-Einrichtung, Codes.
4. Nextcloud `cloud.DOMAIN` als hausmeister mit TOTP; eine Datei hoch- und
   herunterladen.
5. Etherpad `pad.DOMAIN`: ein Pad anlegen und darin schreiben.
6. VPN: ein Gerät anlegen, verbinden, über den Tunnel eine Seite laden und eine
   gesperrte Testdomain blockiert sehen.
7. Mail: Port 25 in beide Richtungen nachgewiesen, Mail von außen empfangen und per
   IMAP abrufen, eine Mail nach außen senden.
8. Sicherung: Sicherungsschlüssel eintragen, Vollbackup herunterladen und mit
   `familienwoelkchen restore --archiv - --pruefen` prüfen.
9. Updateprüfung: Die Instanz findet auf GitHub v1.0 als installierten Höchststand.

Scheitert ein Punkt, bleibt v1.0 unverändert veröffentlicht (SPEC.md 5.5); der Agent
meldet den Fehler, die Korrektur erscheint als v1.1.
