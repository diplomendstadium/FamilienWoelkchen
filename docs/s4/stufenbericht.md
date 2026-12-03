# Stufenbericht S4 – Nextcloud

Stand: 3. Dezember 2026. Status: **umgesetzt und in lokalen VMs mit Testbuilds geprüft;
vom Herausgeber abgenommen, Entscheidungen zu V-S4-1 bis V-S4-5 eingearbeitet (siehe
Stufenbericht S5).** Noch nichts auf einem vServer geprüft,
keine Freigabe.

## Entscheidungen des Herausgebers vor der Umsetzung (3. Dezember 2026)

- **Größe des Nextcloud-Volumes:** dynamisch nach Plattengröße; Nextcloud soll
  generell 10 GB Festplattenspeicher freilassen (Empfehlung war fest 20 GB).
  Eingearbeitet in SPEC.md 10.3; Umsetzung und offene Präzisierung siehe V-S4-2.
- **Faktorreset eines Familienkontos:** nur per Root-Befehl, kein Webweg (Empfehlung
  war das Adminpanel). Eingearbeitet in SPEC.md 10.4 und T32:
  `sudo familienwoelkchen nextcloud faktor-zuruecksetzen KONTO`.

## Erreichter Umfang

| Bereich | Umsetzung |
|---|---|
| Bezug und Prüfung (18.1, 18.3) | Serverarchiv von download.nextcloud.com, OpenPGP-Prüfung mit `sqv` (Sequoia, von apt genutzt) gegen den in der signierten Freigabe mitgelieferten Schlüssel und den Fingerprint aus dem Komponentenrahmen; neueste Version im Rahmen. Notizen-App aus dem App Store: Zertifikat von Nextclouds Code-Signing-Wurzel (Fingerprint aus dem Rahmen), Sperrliste, Common Name, RSA-SHA512-Signatur über das Archiv, sicheres Entpacken (keine Links, kein `..`, Größengrenzen), ID und Version aus `info.xml` |
| Installation (10.2) | eigener Installer-Schritt „Nextcloud“ vor Firewall und HTTPS (keine ungeschützte Zwischenphase); `maintenance:install --disable-admin-user`, sofort `auth.storeCryptedPassword=false`; `apps_paths` atomar über `config:import`; Härtung; Notizen-App; Prüfung gegen den Sollzustand; Markierung „eingerichtet“ |
| Rechte (5.2) | eigenes Konto `fw-nextcloud`, eigener PHP-FPM-Dienst mit Sandbox (keine Capabilities, `MemoryDenyWriteExecute`, Systemaufruffilter, `MemoryMax=768M`; Exposure 1.7), Code root-eigen unter `/opt/familienwoelkchen-nextcloud/<version>`, Konfiguration unter `/var/lib/familienwoelkchen-nextcloud/config`, MariaDB nur per Socket mit `unix_socket`-Anmeldung (kein Datenbankpasswort), Valkey nur per Socket ohne Persistenz, Caddy erreicht nur den PHP-Socket über die Gruppe `fw-nextcloud-web`; Details in [../dienstkonten.md](../dienstkonten.md) |
| Konten (7.1, 10.2, 10.4) | kein Nextcloud-Administrator; `hausmeister` ist Gruppenadmin der Gruppe `familie` (Konten, Passwörter, Kontingente). Initialpasswort mit den übrigen Zugängen einmalig ausgegeben; Erstanmeldung nur zur TOTP-Einrichtung; Kontopasswort allein an WebDAV/OCS abgewiesen; Login-Flow v2 liefert App-Passwörter |
| Härtung (8.3, 10.2, 10.4) | eine Sollliste (31 Systemwerte, 4 domainabhängige, 21 App-Werte, 5 Pflicht-Apps, 19 verbotene Apps) für Installation, täglichen Selbsttest und Adminpanel; zusätzlich Rollen- und Tokenprüfung über ein festes PHP-Hilfsskript mit `OCP`-Schnittstellen |
| Speicher (10.3, 19) | vorab belegtes ext4-Volume per Mount-Unit (`nodiscard,nosuid,nodev,noexec`, nicht in fstab), Größe nach Plattengröße, nachbelegt nach `mkfs` und stündlich durch den Broker; Root-Befehl `nextcloud volume-vergroessern`; Plattenstufen: ab D1 Schreibsperre in Caddy (507, Lesen/Löschen/Anmeldung weiter) und Hintergrundjobs angehalten, D4 PHP-FPM und Datenbank geordnet gestoppt (503), Rückkehr einzeln mit Prüfung; nach Neustart zuerst der gespeicherte Schutzzustand |
| Notfallwege (7.3, 10.4) | `account-reset nextcloud-hausmeister` (neues Passwort, TOTP und Codes entfernt, Sitzungen und App-Passwörter gelöscht, PHP-FPM neu geladen, Gruppenadmin wiederhergestellt); `nextcloud faktor-zuruecksetzen KONTO`; beide nur interaktiv als Root mit Bestätigung, Ereignis und Benachrichtigung |
| Protokolle (8.2) | Nextcloud loggt nur über syslog in die vorangestellte Auswertung; schwere Fehler werden zu `NEXTCLOUD_FEHLER`; `diagnose nextcloud` und `diagnose mariadb`; das Installationslog im Datenverzeichnis wird entfernt |
| Sicherung (17) | Adapter „nextcloud“: Wartungsmodus, Datenbankdump in einer Transaktion (mit Vollständigkeitsprüfung), Dateien ohne Vorschauen/Uploadreste, Instanzwerte; Wiederherstellung mit Prüfung des inneren Archivs, Versionsregel, Härtung, Entfernen regelwidriger Links und föderierter/Mail-Freigaben, Rollen ohne neue Berechtigung; Auswahl „Nextcloud in kleine Sicherungen aufnehmen“ mit sichtbarem Ausschluss im Manifest |
| U2-Update (18.3, 18.4) | Nextcloud-Updater im Wartungslauf: Zielversion ohne Überspringen von Hauptversionen, Platzreservierung, Signaturprüfung, Checkpoint (Dump, `config.php`, Notizen-App, alter Code), `occ upgrade`, Integritätsprüfung, Härtung; bei Fehler gemeinsame Rücknahme von Code und Datenbank |
| Adminpanel | Seite „Nextcloud“ mit Regelstatus, Speicher, Sperrstufe und Erklärungen; Auswahl auf der Sicherungsseite |

## Testnachweise

- **Unit-Tests:** alle Pakete grün (`go test ./...`), neu unter anderem Volumegröße,
  Sollvergleich mit Abschwächungen, Rollen, Versionswahl und Zielversion, App-Zertifikat
  mit synthetischer CA (fremde Ausstellerin, falscher CN, Widerruf, fremd signierte
  Sperrliste, fremder Schlüssel), Entpacken (Traversal, Symlink, Gerätedatei),
  Dumpvollständigkeit, sichere Pfade, Adminseite und Sicherungsauswahl.
- **Labor Teil A** (vor der Umsetzung, [labor/](labor/)): Gruppenadmin und Linkregeln
  40/40, Schreibsperre und Uploads 25/25.
- **Abnahme Teil B:** siehe [labor/abnahme-ergebnis.txt](labor/abnahme-ergebnis.txt) —
  **113/113 Einzelprüfungen bestanden** (Lauf 5 auf frischen
  VMs): Installation, Dienste und Sandbox, Rechte, Volume, Selbsttest, Sperre bis TOTP,
  Gruppenadmin, Linkregeln über Web und OCS, Föderation und Mail aus, Login-Flow v2,
  Außenkontakte (nur lokaler Resolver und eigene Adresse), keine IP-Daten in der
  Datenbank, Erkennung abgeschwächter Einstellungen und Wiederherstellung durch die
  Wiederholung der Installation (ohne neue Zugangsdaten), `account-reset
  nextcloud-hausmeister`, Faktorreset, Volume-Nachbelegung nach simuliertem fstrim,
  abgelaufener Link, Plattenstufen D1 (507) und D4 (503) mit Rückkehr nach fünf stabilen
  Minuten, kleine Sicherung mit und ohne Nextcloud, Wiederherstellung auf frischer VM
  (Konten, Dateien, bisheriges TOTP, regelwidrige Links entfernt, kein Administrator),
  Neustart. Zusätzlich von außen: `/lib`, `/3rdparty`, `/config`, `/occ` und PHP-Dateien
  unter `/apps-extra` antworten 404. Die Läufe 1 bis 4 haben die Befunde unten aufgedeckt.

## Laborbefunde (alle behoben, Nachweis in der Abnahme)

1. `/var/lib/familienwoelkchen` ist 0700; Nextcloud-Zustand liegt deshalb unter
   `/var/lib/familienwoelkchen-nextcloud`.
2. occ meldet Startfehler (Konfiguration nicht beschreibbar, Appspfad fehlt) mit
   Exitcode 0: Installer prüft das Ergebnis, occ-Aufrufe erkennen die Meldungen.
3. Schrittweises Setzen von `apps_paths` legt Nextcloud lahm: atomar über `config:import`.
4. Die Vorprüfung verlangte bei Wiederholung den vollen Plattenplan, obwohl das Volume
   ihn schon belegt: Bei bestehendem Volume gilt der Planrest.
5. `mkfs.ext4` und beim ersten Einhängen der Kernel-Thread `ext4lazyinit` geben auf
   der Volumedatei Belegung frei (der Loop-Treiber setzt „write zeroes“ als Punch-Hole
   um): Formatieren ohne Lazy-Init, Nachbelegen nach dem Formatieren und nach dem
   Einhängen; kleine Lücken im Betrieb meldet der Selbsttest als Hinweis, die stündliche
   Kontrolle belegt sie nach.
6. Der Broker (root ohne Capabilities) darf das Konfigurationsverzeichnis nicht
   betreten und hielt Nextcloud für nicht installiert, wodurch die Plattenstufen nicht
   gegriffen hätten: lesbare Markierungsdatei.
7. Der Broker (Gruppe `fw-broker`, ohne `CAP_CHOWN`) konnte die Caddy-Sperrdatei nicht
   mit Gruppe root schreiben; die Schreibsperre griff deshalb nicht: Die Datei gehört
   jetzt dem schreibenden Prozess.
8. `sysx` kürzt zu lange Ausgaben stillschweigend: Dumps werden mit Grenze+1 und
   Abschlusskennzeichen geprüft oder direkt in eine Datei geschrieben.
9. Caddy sortiert `handle`-Blöcke vor `respond`: Sperrdatei und gesperrte Pfade
   (`/lib`, `/3rdparty`, `/config` …) standen außerhalb des `handle`-Blocks von
   Nextcloud und griffen nicht. Beide stehen jetzt darin.
10. Nextcloud liest Formular- und JSON-Bodies vollständig in den Speicher (`Request.php`):
   Caddy begrenzt solche Bodies auf 16 MB; Dateiuploads sind Binärdaten und laufen gestreamt.

## Abweichungen und Grenzen

- **Parallele Uploads nahe am vollen Volume:** Nextcloud reserviert keinen Platz vorab.
  Mehrere große parallele Uploads können alle die Freiplatzprüfung bestehen und dann
  mit 400/500 statt 507 scheitern. Der Host bleibt unberührt (feste Grenze), nichts
  wird als erfolgreich bestätigt, es bleiben keine Reste; Clients versuchen es erneut.
- **Eingehende OCM-Freigaben** antworten mit 500 statt der in S0 gemessenen 503;
  gespeichert wird nichts (`oc_share_external` leer).
- **Setup-Selbstprüfungen** von Nextcloud verbinden sich mit der eigenen Adresse
  (443, 80 durch die Firewall zu) und fragen den lokalen Resolver; keine Verbindung
  nach außen.
- **U2-Update von Nextcloud** ist umgesetzt und unit-getestet, aber nicht end-to-end im
  Labor geprüft: 35.0.3 ist die neueste Version im Rahmen. Geplant für S9 (Gesamtupdatepfad)
  mit einem Labor-Testbuild, dessen Rahmen eine ältere Startversion zulässt.
- **Vollbackup als Stream** mit Nextcloud-Dateien folgt wie geplant in S9; kleine
  Sicherungen enthalten Nextcloud nur bis 256 MiB.
- **Passwortlänge** zählt Nextcloud in Bytes (SPEC.md 10.2, offen benannt).
- **AppArmor-Profile** für die eigenen Dienste stehen weiter aus (Hinweis der Vorprüfung).

## Vorschläge (brauchen Zustimmung)

- **V-S4-1 Rolle von hausmeister in Nextcloud.** SPEC.md 10.4 verlangt, dass sich die
  Regeln über die Nextcloud-Oberfläche nicht abschwächen lassen. Nextcloud 35 kennt
  keine Sperre für App-Einstellungen; jeder Administrator kann sie ändern. Umgesetzt:
  kein Administratorkonto, hausmeister ist Gruppenadmin der Gruppe „familie“ (Konten,
  Passwörter, Kontingente). Folge: hausmeister sieht keine Admin-Einstellungen und keine
  Setup-Warnungen von Nextcloud; diese zeigt das Adminpanel. Optionen: **A** so in SPEC.md
  10.2/10.4 aufnehmen; **B** hausmeister als Administrator und Abweichungen nur täglich
  erkennen (erfüllt „nicht abschwächbar“ nicht). **Empfehlung: A.**
- **V-S4-2 Freier Rest neben dem Volume.** Nach dem Anlegen des Volumes brauchen die
  übrigen Posten des Plattenplans 10,43 GiB (Mail 0,93, Etherpad 1, Freigaben/Checkpoint 3,
  Datenbanken 1,5, Reserve 4). Mit genau 10 GB (9,3 GiB) bestünde keine Wiederholung und
  kein Installer-Update die Vorprüfung. Umgesetzt: Rest = Planrest + 512 MiB Spielraum
  = 10,9 GiB (≈ 11,7 GB); auf der 40-GB-Referenz erhält Nextcloud ≈ 24 GiB. Optionen:
  **A** so lassen und SPEC.md 10.3 auf „Rest nach Plattenplan, mindestens 10 GB“
  präzisieren; **B** Planposten verkleinern, damit 10 GB genügen. **Empfehlung: A.**
- **V-S4-3 Grenze für Formular-/JSON-Bodies** an Nextcloud (16 MB in Caddy) als Regel in
  SPEC.md 10.2 aufnehmen. **Empfehlung: aufnehmen.**
- **V-S4-4 Täglicher Selbsttest um 06:00 Uhr** (nach Wartung und Lückenabgleich) als
  Zeitpunkt der täglichen Prüfung aus SPEC.md 10.4 und 16.2 festschreiben.
  **Empfehlung: aufnehmen.**
- **V-S4-5 Auswahl der Komponenten für kleine Sicherungen** als dauerhafte Einstellung
  (Nextcloud an/aus, Standard an) in SPEC.md 17.1/17.3 beschreiben. **Empfehlung: aufnehmen.**

## Plan für S5 – Etherpad

Laut SPEC.md 22.2: öffentlicher Editor und Startseite, Erklärungstext, Fristplugin mit
24-Stunden-Frist für unbearbeitete Pads und zwei Monaten nach letzter Bearbeitung,
Sperren/Löschen durch den Admin mit frischer Bestätigung, Abwahl mit Löschung, Zähler,
Limits; Abnahme mit gleichzeitiger Bearbeitung, Monats-/Sommerzeit-/Ablauftests,
Revisionenbereinigung und Backupintegration. Dazu aus S3/S4: Maßnahmen der Plattenstufen
D2/D3 für Etherpad, Sicherungsadapter, Etherpad als U1-Bestandteil im Lückenabgleich.
