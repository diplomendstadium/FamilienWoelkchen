# Stufenbericht S3 – Betrieb und Sicherungsgrundlage

Stand: 30. November 2026. Geprüft in lokalen VMs mit Testbuilds (SPEC.md 22.3);
nichts auf einem vServer, keine Freigabe. Gelesen wurden SPEC.md 0, 5.6, 5.7, 8, 16,
17, 18, 19 und 21 sowie die betroffenen Tests aus 23. Die S2-Vorschläge F1 und V1 bis
V4 wurden vor Beginn eingearbeitet (Commit `fb2b31f`).

S3 lief in drei Teilpaketen mit je einem kurzen Zwischenbericht:

| Teilpaket | Inhalt | Bericht |
|---|---|---|
| A – Betriebskern | Jobautomat, Festplattenschutz D0–D4, Minutenmetriken und Anzeigen, Selbsttest, Fehlerübersicht, Live-Diagnose, Benachrichtigungsgrundlage | [zwischenbericht-a.md](zwischenbericht-a.md) |
| B – Updates | U1 mit Signaturprüfung, Wartezeit und Rückweg, U2 im Komponentenrahmen, Wartungsplan, Lückenabgleich | [zwischenbericht-b.md](zwischenbericht-b.md) |
| C – Sicherung | Format (tar in age), kleine Archive mit 48-Stunden-Frist, Erinnerung, Wiederherstellung | [zwischenbericht-c.md](zwischenbericht-c.md) |

## Testnachweise

**Go-Tests** (`tools/test`, nebenläufige Pakete zusätzlich mit Race-Detektor): neue
Pakete `job`, `platte`, `metrik`, `benachrichtigung`, `protokoll`, `betriebdb`, `u1`,
`u2`, `luecke`, `wartungsplan`, `sicherung`; Broker- und Oberflächentests erweitert.

**Laborabnahmen** (`docs/s3/labor/`, je frische Ziel-VM): A ohne Fehler (32 Prüfungen,
7 + 20 von außen, S1-Regression 57/57), B 32 von 32, C 16 von 16.
Details in den Zwischenberichten; Protokolle lokal unter `~/.cache/fw-labor/s3/`.

Abgedeckte Tests aus SPEC.md 23 (Anteil S3): T06 (beendete Live-Diagnose hinterlässt
nichts), T08 (U1 und Debian-U2 ohne Nextcloud), T09 (Stufen, Hysterese, ENOSPC;
Inoden nur Go-Tests), T20 (kleiner Maßstab), T21 (kleiner Maßstab), T23, T27 (Ablehnung
im Updateweg), T31 (Selbsttest und Update im Terminal), T33 (ohne Zustellung), T35
(Live-Diagnose), T36.

Gemessen (cgroup-Speicher im Leerlauf): Überwachung etwa 12 MiB, Protokollauswertung
etwa 14 MiB, Broker 16 MiB; zusammen mit Verwaltung und Caddy etwa 140 MiB, innerhalb
des Budgets von 192 MiB (SPEC.md 20.1). Der Jobausführer läuft nur bei Bedarf;
beim Update erreicht er einschließlich des Installers als Kindprozess 193 MiB (weiche
Grenze 192 MiB, harte 256 MiB).

## Abweichungen und Grenzen

- Vollbackup als Stream, Restore im eingeschränkten Einrichtungsmodus mit Upload,
  Nextcloud-Updates und die Maßnahmen der Plattenstufen für Nextcloud, Etherpad und Mail
  folgen mit ihren Komponenten (S4–S8) bzw. S9.
- Benachrichtigungen werden bis S8 nur im Panel angezeigt (kein Mailweg).
- Der Jobausführer läuft als root mit voller Berechtigung, weil Selbsttest und
  Updates dieselben Prüfungen wie der Installer brauchen; er nimmt nur feste Jobarten an.
- Browsernetzprüfung für T22 steht weiter aus.

## Vorschläge (brauchen Zustimmung)

Aus den Zwischenberichten: **V-A1** Inodenschwellen (19.2), **V-B1** Updates mit
Firewall-/SSH-Änderung nur manuell (18.4), **V-B2** zurückgenommene Version nicht
täglich erneut (18.4), **V-B3** apt-daily/unattended-upgrades abgeschaltet (18.3),
**V-B4** erster Wartungslauf am Folgetag (18.4). Empfehlung jeweils: so aufnehmen.

**Entscheidung des Herausgebers (1. Dezember 2026):** V-A1 und V-B1 bis V-B4 wie
empfohlen angenommen, zu V-B3 zusätzlich die Absicherung „Problem mit Benachrichtigung,
wenn seit mehr als drei Tagen kein Debian-Updatelauf erfolgreich war“ (geprüft von der
Überwachung über den Broker, unabhängig vom Jobausführer). Eingearbeitet in SPEC.md
18.3, 18.4 und 19.2 sowie README Teil 2; die Absicherung ist umgesetzt und getestet.

## Plan für S4 – Nextcloud

Laut SPEC.md 22.2: Konten, Notes, TOTP-Pflicht, Freigaberegeln, Föderation aus, kein
Mailversand, abgeschaltete Außenkontakte, keine reversible Passwortkopie, Papierkorb
aus, harte Speichergrenze; Abnahme mit Sperre bis Erstwechsel/TOTP auch für
WebDAV/API, Freigaberegeln per API, 20-GB-Profil, parallele Uploads, Backup- und
Updateadapter. Dazu gehören aus S3: Maßnahmen der Plattenstufen für Nextcloud,
Nextcloud als U2-Komponente, `nextcloud-hausmeister` im Notfallbefehl und die
Sicherungskomponente Nextcloud.
