# Freigabeformat und Releasewerkzeug (Implementierungsstand S1)

Diese Datei beschreibt das in S0 umgesetzte Format einer FamilienWölkchen-Freigabe
und die Prüfwege. Verbindlich bleibt SPEC.md (Abschnitte 5.5 bis 5.8, 18.1, 26).

## Dateien einer Freigabe vX.Y

| Datei | Rolle | Signatur |
|---|---|---|
| `release.json` | Manifest für amd64, höchstens 256 KiB, exakte UTF-8-Bytes | `release.json.sig`, Namespace `familienwoelkchen-release` |
| `release-arm64.json` | Manifest für arm64 (seit v2.2), sonst wie `release.json` | `release-arm64.json.sig`, Namespace `familienwoelkchen-release` |
| `familienwoelkchen-install.sh` | Startskript (POSIX-Shell) für beide Architekturen, Nutzlast beider Manifeste | `familienwoelkchen-install.sh.sig`, Namespace `familienwoelkchen-bootstrap` |
| `familienwoelkchen-vX.Y-linux-amd64.tar.gz`, `…-linux-arm64.tar.gz` | Programmarchiv je Architektur | über den Hash im Manifest der Architektur |
| `familienwoelkchen-vX.Y-etherpad-linux-amd64.tar.gz`, `…-etherpad-linux-arm64.tar.gz` | Etherpad-Bündel je Architektur (Rolle `component`) | über den Hash im Manifest der Architektur |
| `familienwoelkchen-vX.Y-source.tar.gz` | Quellarchiv der exakten Revision (`git archive`) | über Manifest-Hash |
| `sbom.json`, `sbom-arm64.json` | CycloneDX 1.6, aus den Modulangaben des gebauten Programms je Architektur | über den Hash im Manifest der Architektur |
| `DEPENDENCIES.md`, `LICENSE`, `README.md`, `PROMPT.md`, `SPEC.md`, `RELEASE_NOTES.md` | mitgelieferte Dokumente | über Manifest-Hash |

`allowed_signers.release`, `allowed_signers.bootstrap` und `allowed_signers.git`
erzeugt `prepare` nur für lokale Prüfungen; sie sind keine Release-Assets.

## Manifest `familienwoelkchen-release/1`

Alle Felder sind Pflicht. Unbekannte Felder, doppelte Schlüssel, BOM, ungültiges
UTF-8, Daten nach dem JSON-Wert und mehr als 32 Verschachtelungsebenen führen zur
Ablehnung. Versionswerte sind Zeichenketten.

| Feld | Inhalt |
|---|---|
| `schema` | `familienwoelkchen-release/1` |
| `repository` | `diplomendstadium/FamilienWoelkchen` |
| `version` | `vX.Y` nach SPEC.md 5.5, ohne Größenobergrenze der Komponenten |
| `source_commit` | vollständige 40-stellige Commit-ID |
| `build_kind` | `release` oder `testbuild`; eine Instanz akzeptiert nur ihre eigene Build-Art |
| `published_at` | UTC `JJJJ-MM-TTThh:mm:ssZ`, nur zur Anzeige; `SOURCE_DATE_EPOCH` oder Zeitpunkt von `prepare` |
| `target` | `{"os":"debian","os_version":"13","arch":"amd64"}` oder `"arch":"arm64"`; eine Instanz akzeptiert nur ihre eigene Architektur, die Namen von Programm, Etherpad-Bündel und SBOM müssen zur Architektur passen |
| `paths` | `fresh_install`, `update_from_minimum_version`, `restore_from_minimum_version` (leer = Pfad nicht angeboten) |
| `payload` | je Datei `name` (sicherer Name ohne Verzeichnis), `role`, `sha256` (Kleinbuchstaben), `size` (Bytes) |
| `component_frame` | Komponentenrahmen `familienwoelkchen-component-frame/1` (siehe unten) |
| `maintenance` | `required_free_bytes`, `checkpoint_required`, `migrations` (`component`, `from_schema`, `to_schema`, `reversible`) |

Rollen: genau ein `program`, `bootstrap`, `source` und `sbom` mit festem Namen,
dazu genau die sechs Dokumente als `document` und das Etherpad-Bündel als
`component`. Startskript, Quellarchiv und Dokumente sind in beiden Manifesten
dieselben Dateien; beide Manifeste nennen dieselbe Version und denselben Commit.

## Komponentenrahmen `familienwoelkchen-component-frame/1`

| Feld | Inhalt |
|---|---|
| `debian.suites` | Teilmenge von `trixie`, `trixie-updates`, `trixie-security` |
| `debian.archive_key_fingerprints` | OpenPGP-Fingerprints (40 oder 64 Hexzeichen, Großbuchstaben) |
| `apt_sources[]` | `id`, `uri` (nur https), `suites`, `components`, `signing_key_fingerprints` (signed-by), `packages` |
| `downloads[]` | `id`, `kind` (`nextcloud-server`, `nextcloud-apps`), `base_uri` (https, endet mit `/`), `signing_key_fingerprints` |
| `components[]` | `name`, `source` (`debian` oder eine `id`), `allowed_major_versions`, `minimum_version` |

Ein U2-Kandidat ist nur zulässig, wenn Komponente, Quelle, Upstream-Schlüssel,
Hauptversion und Mindestversion im Rahmen der installierten Freigabe liegen.

## Programmarchiv

`familienwoelkchen-vX.Y/bin/familienwoelkchen`, `familienwoelkchen-vX.Y/BUILDINFO.json`
und `familienwoelkchen-vX.Y/LICENSE`; reproduzierbar (sortiert, Zeit des
Quellcommits, uid/gid 0, USTAR, gzip ohne Name und Zeit). `BUILDINFO.json` nennt
Produkt, Version, Commit, Build-Art, Vertrauensanker mit Fingerprint und Go-Version.
Ein Releasearchiv darf ausschließlich den Release-Schlüssel und keine
Testbuild-Markierung enthalten.

## Startskript

| Aufruf (als root) | Wirkung |
|---|---|
| `sh familienwoelkchen-install.sh --nur-pruefen` | prüft nur Größe und SHA256 aller Dateien gegen die eingebetteten Werte |
| `sh familienwoelkchen-install.sh --vorpruefung --domain D [Optionen]` | Dateiprüfung, danach `familienwoelkchen install --check` (Vorprüfung ohne dauerhafte Änderung) |
| `sh familienwoelkchen-install.sh --domain D [Optionen]` | Dateiprüfung, danach Vorprüfung und Installation |

Das Skript kopiert die Nutzlast, sich selbst, `release.json` und `release.json.sig` in
einen privaten Stagingbereich (`mktemp -d`, umask 077) und prüft jede Nutzlastdatei
gegen Größe und SHA256. Seinen eigenen Hash kann es nicht enthalten; die Kopie prüft
der Installer gegen das signierte Manifest. Optionen nach `--vorpruefung` bzw. die
Optionen der Installation reicht es unverändert an `familienwoelkchen install` weiter.

## Prüfreihenfolge der Instanz (`internal/releaseverify`)

1. Größengrenzen (Manifest 256 KiB, Signatur 16 KiB).
2. `ssh-keygen -Y verify` mit einer aus dem eingebauten Anker erzeugten
   allowed_signers-Zeile, Prinzipal und Namespace `familienwoelkchen-release`;
   zusätzlich muss OpenSSH den erwarteten Fingerprint melden.
3. Strenges Parsen, Repository, Version, Zielsystem einschließlich Architektur
   (nur das Manifest der eigenen: `release.json` auf amd64, `release-arm64.json`
   auf arm64), Build-Art.
4. Versionshöchststand: nur numerisch höher; gleiche Version nur mit identischem
   Manifesthash (idempotente Fortsetzung); Update nur ab `update_from_minimum_version`.
5. Größe und SHA256 jeder Nutzlastdatei, geöffnet ohne Symlinkfolgen.
6. Programmarchiv und Startskript als Daten auf genau den Vertrauensanker prüfen.

Erst danach darf etwas entpackt, installiert oder migriert werden. Der Prüfer
schreibt keinen Zustand. Der Installer (S1) speichert installierte Version und
Manifesthash in `/var/lib/familienwoelkchen/installation.json` und übergibt sie bei
jeder Wiederholung: Akzeptiert wird dann nur genau die installierte Freigabe
(Rückstufung, gleiche Version mit anderem Manifest und andere Versionen werden
abgewiesen). Der transaktionssichere Versionshöchststand für U1 folgt in S3.

## Releasewerkzeug `tools/release`

| Unterbefehl | Zweck |
|---|---|
| `etherpad` | baut das Etherpad-Bündel reproduzierbar, mit `--arch arm64` für ARM; `--pin-aktualisieren` schreibt die Prüfsumme der Architektur in `release/etherpad.json` |
| `prepare` | verlangt `--etherpad` und `--etherpad-arm64`, sauberen Arbeitsbaum, `--commit` = HEAD, unveröffentlichte Version (lokaler Tag und Remote-Tag geprüft), Public-Key exakt gleich dem Release-Schlüssel; baut aus `git archive` des Commits, erzeugt alle Dateien beider Architekturen ohne Signatur und überschreibt nie |
| `verify` | prüft im Verzeichnis `--artifact-dir` die Signaturen beider Manifeste und des Startskripts, gleiche Version und gleichen Commit beider Manifeste, Namespacetrennung, Manifest, Nutzlast, eingebettete Werte des Startskripts, Programmarchiv und die vollständige Dateiliste |
| `verify-published` | prüft GitHub-Draft oder -Release: Assetliste, Tag auf den Quellcommit, Download Byte für Byte gleich den lokal geprüften Dateien, danach dieselbe Vollprüfung |
| `testkey` | erzeugt einen Testschlüssel unter `.testkeys/` (nicht versioniert) |
| `sign-test` | signiert nur Testbuilds mit dem Testschlüssel; lehnt den Release-Schlüssel und Releasebuilds ab |

Testbuilds entstehen nur mit `prepare --testbuild` (Build-Tag `fw_testbuild`,
Testschlüssel per Linkerflag) und sind an Markierung, Testschlüssel,
`build_kind` und der Versionsausgabe erkennbar.

`tools/test` führt alle Prüfungen aus, einschließlich der Testbuild-Variante
mit einem frisch erzeugten und danach gelöschten Testschlüssel.
