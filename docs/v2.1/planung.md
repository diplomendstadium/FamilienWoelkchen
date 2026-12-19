# v2.1 – Entscheidungsvorlage

Stand: 19. Dezember 2026. Grundlage: externes Review vom 19.12.2026
([audits/2026-12-19_v2.0_DeepSeek-V4.1-Flash.pdf](../../audits/2026-12-19_v2.0_DeepSeek-V4.1-Flash.pdf),
geprüfter Commit 7b77fe1 = v2.0 plus Abnahmeprotokoll) und die Zusatzwünsche des
Herausgebers. Nach SPEC 22.1 werden Änderungen an Anforderungen, Grenzwerten, Umfang
und Tests erst nach Zustimmung eingearbeitet. Je Punkt: Befund, eigene Prüfung,
Optionen, **Empfehlung**.

## Entscheidungen des Herausgebers (19.12.2026)

Übernommen ist jede Empfehlung, bei der Review und Entwickleragent einig sind. Die
übrigen Punkte hat der Herausgeber einzeln entschieden:

- A2: bestehende 1-GB-Volumes werden beim Update auf 500 MB **verkleinert**, wenn
  höchstens 300 MB belegt sind (abweichend von der Empfehlung „bleiben“).
- A5: nur Plattenplatz (Empfehlung).
- A6: Option a) – Nextcloud an- und abwählbar (Empfehlung).
- B2: Option b) – dokumentieren, Grenze und Meldung durch maild (Empfehlung).
- C3: Option b) – keine kleineren Caches in v2.1 (Empfehlung; das Review hätte gemessen).
- Block E: alle vier Bausteine.
- O-03 und O-04 entfallen (auch im Review nur freiwillig, niedrigste Priorität).

## Eigene Prüfung der zwölf Befunde

Alle zwölf Befunde habe ich im Code nachvollzogen. Keiner ist falsch; bei F-04 ist
der Fehler etwas größer als beschrieben.

| ID | Schwere (Review) | Eigene Prüfung | Relevant? |
|---|---|---|---|
| F-01 | hoch | bestätigt: `preflight.plattenplan` kennt die Volumes von Tor-Freigaben und XMPP nicht; `RestBeiInstallation()` lässt sie bei der Nextcloud-Obergrenze weg, `torDateienPlatzNoetig()`/`xmppPlatzNoetig()` verlangen sie danach zusätzlich | ja |
| F-02 | hoch | bestätigt: Vorprüfung sagt fest „gemessene 2-GB-Auswahl mit allen Komponenten“, `RAMPasst` lehnt alle Komponenten auf 2 GB ab (2012 MiB > ~1900 MiB); letzter 2-GB-Messlauf stammt aus S9 | ja |
| F-03 | mittel | bestätigt: `MaxChiffrat` > `VolumeStandard`, dazu 8 MiB `platzReserve` | ja |
| F-04 | mittel | bestätigt und größer: neben `ReadTimeout: 30s` beendet auch `WriteTimeout: 30s` (zählt ab Ende der Kopfzeilen) jeden Teil, der länger als 30 s braucht; `torTeil` verlängert keine Frist | ja |
| F-05 | mittel | bestätigt: `postfach.zugang` ist für fw-mail am maild-Socket erlaubt und liefert das neue Klartextpasswort | ja |
| F-06 | mittel | bestätigt: kein CI, kein `-race` in `tools/test`, geringe Abdeckung der rootnahen Pakete; gcc ist lokal vorhanden | ja |
| F-07 | mittel | bestätigt: SPEC 5.2 „neun Profile“ (Code: 14), 26.1 „zu implementierendes Werkzeug“, 26.2 `FW_VERSION='v1.7'`, 10.1 Beispiel „v1.7“, toter Caddy-Platzhalter | ja |
| F-08 | mittel | bestätigt: README nennt weder die drei DoH-Resolver noch die Umgehungswege | ja |
| F-09 | niedrig | bestätigt: DEPENDENCIES „v1.9“, dienstkonten.md bis v1.8, Etherpad-Bericht nennt 3.3.24 | ja |
| F-10 | niedrig | bestätigt: alle 15 s komplettes `nft -f` der Sets, je Minute 30 `systemctl show`-Prozesse | ja, mit Vorsicht (siehe C1) |
| F-11 | niedrig | bestätigt: `ALLOWED_ORIGINS = ['null']`; die lokale AudioTeppich-Datei nutzt den Proxy nur, wenn man dessen Adresse in den Einstellungen einträgt – genau dieser Weg ist aber auch für fremde Seiten in Sandbox-iframes offen | ja |
| F-12 | info | bestätigt: PHP-FPM und Cron von Nextcloud dürfen AF_INET/AF_INET6 | ja, nach Labortest |

Nicht übernommen werden: O-03 (Etherpad im Leerlauf stoppen – Risiko für Daten und
Startzeit größer als der Nutzen) und O-04 (Volumes erst bei Bedarf – mit 500 MB je
Volume kaum noch Gewinn). O-01 (kleinere Caches) siehe C3.

## Block A – Speicher, Volumes und Komponenten

**A1 Plattenplan nach Auswahl (F-01).** Der Plan wird aus der Wahl berechnet: fester
Teil (Programme 3 GiB, Freigabeartefakte 3 GiB, Datenbanken 1,5 GiB, Sammelpostfach
1 GB, Sicherheitsreserve 4 GiB) plus das Volume jeder gewählten Komponente (Nextcloud
mindestens 5 GB, Etherpad/Tor-Freigaben/XMPP je 500 MB). Die Nextcloud-Obergrenze zieht
alle gewählten Volumes ab. Der Installer legt die kleinen Volumes vor dem
Nextcloud-Volume an und prüft den gesamten Platz, bevor er irgendein Volume anlegt;
nach einem nicht umkehrbaren Schritt kann kein Platzmangel mehr auftreten. Ein Test
spielt alle Komponentenkombinationen auf 25, 40 und 80 GB mit Nextcloud-Minimum und
-Maximum durch. **Empfehlung: so umsetzen** (keine sinnvolle Alternative).

**A2 Volumes 500 MB (Wunsch).** Neue Installationen und neu gewählte Komponenten
erhalten 500 MB für Etherpad, Tor-Freigaben und XMPP; im Adminbereich lässt sich jedes
Volume wie bisher vergrößern, künftig in Schritten von 0,5 GB.
Bestehende Volumes:
- a) bleiben, wie sie sind (ein Dateisystem zu verkleinern braucht eine Abschaltung
  und birgt Risiko für 0,5 GB Gewinn) – **Empfehlung**
- b) beim Update auf 500 MB verkleinern, wenn höchstens 300 MB belegt sind

**A3 Größte Tor-Freigabe (F-03).** Mit 500 MB kann eine 1-GB-Datei nicht passen.
- a) Die Höchstgröße folgt dem Volume: höchstens 1 GB, aber nie mehr als der nutzbare
  freie Platz abzüglich Rahmen und Reserve. Der Browser fragt die Grenze vor der
  Verschlüsselung ab und lehnt zu große Dateien sofort ab; die Seite nennt den Weg
  „Speicher vergrößern“. README/SPEC sagen „bis 1 GB, je nach Speicherbereich
  (Standard 500 MB, also etwa 480 MB)“ – **Empfehlung**
- b) Tor-Volume abweichend vom Wunsch 1,2 GB groß

**A4 2-GB-Server (F-02).**
- a) Vorprüfungstext aus der tatsächlichen Regel ableiten (kein fester Satz mehr);
  im Labor eine 2-GB-VM mit der größten Auswahl, die `RAMPasst` annimmt, unter
  Referenzlast messen und das Ergebnis in README/SPEC eintragen – **Empfehlung**
- b) nur Text korrigieren, 2 GB als „nicht nachgemessen“ kennzeichnen
- c) 2-GB-Unterstützung streichen

**A5 Komponente trotz Platzmangel aktivieren (Wunsch).** Bisher lehnt der
Adminbereich ab, wenn das Volume den Plan unterschreiten würde. Neu: Er erklärt
ausführlich, welcher Planposten fehlt und was passieren kann (Updates und
Wartungscheckpoints scheitern, der Festplattenschutz greift früher, Nextcloud und
Postfächer haben weniger Luft), verlangt ein Häkchen „Ich habe die Warnung
verstanden“ und die frische Bestätigung und aktiviert dann. Danach zeigt der
Adminbereich dauerhaft „Plattenplan unterschritten“, das Ereignisprotokoll hält es fest.
Harte Untergrenze bleibt: Nach dem Anlegen müssen die 4 GiB Sicherheitsreserve plus
0,5 GiB frei sein, sonst würde der Festplattenschutz sofort Schreibsperren auslösen.
Installer und automatische Aktivierung beim Update bleiben streng.
- Umfang a) nur Plattenplatz (wie gewünscht) – **Empfehlung**
- Umfang b) Plattenplatz und Arbeitsspeicher (beim RAM drohen OOM-Abbrüche einzelner
  Dienste; die Warnung sagt das deutlich)

**A6 Nextcloud als Komponente (Wunsch).** Pflicht bleiben Startseite und Verwaltung,
Mail und WireGuard. Ohne Nextcloud gibt es keinen DNS-Namen `cloud.`, kein Volume,
keinen PHP-FPM-, MariaDB- und Valkey-Betrieb (Debian-Pakete bleiben installiert und
maskiert, wie bei Prosody, damit eine spätere Wahl keine neuen Paketquellen braucht),
keinen Startseitenlink, keine Nextcloud-Sicherung und keine Nextcloud-Updates.
Bestehende Instanzen behalten Nextcloud.
- a) Wahl bei der Installation, im Adminbereich nachträglich wählbar (mit
  Größenwahl) und abwählbar (Löschung aller Dateien nur mit Häkchen, eingetipptem
  „Nextcloud löschen“, frischer Bestätigung und Hinweis auf das Vollbackup) – gleich
  wie bei den anderen Komponenten – **Empfehlung**
- b) wie a), aber ohne Abwahl über die Weboberfläche (nur Root-Befehl; dafür neue
  Ausnahme in SPEC 3.3.2)
- c) nur bei der Installation (widerspricht SPEC-Kernregel „alles über die Verwaltung“)

## Block B – Sicherheit

**B1 Upload-Fristen (F-04).** Die Teil-Upload-Route setzt Lese- und Schreibfrist
selbst auf 10 Minuten je 8-MiB-Teil (das reicht bis etwa 0,11 Mbit/s); die übrigen
Fristen aller Verwaltungen bleiben. Test mit künstlich gedrosseltem Upload, im Labor
mit `tc` auf 1 Mbit/s. **Empfehlung: umsetzen.**

**B2 Mailverwaltung und Postfachzugänge (F-05).**
- a) nur ehrlich dokumentieren (SPEC 5.2, README, Bedrohungsmodell)
- b) a) und zusätzlich zieht maild selbst Grenzen: höchstens 5 neue Zugänge je
  24 Stunden, jede Neuerzeugung meldet maild über den Broker als Sicherheitsereignis
  (Adminbereich und Warnmail an den Betreiber). Die Mailverwaltung kann das weder
  umgehen noch unterdrücken. Ein Massenabgriff wird gebremst und fällt sofort auf;
  ein einzelner Abgriff bleibt möglich, wird aber gemeldet und der echte Nutzer merkt
  es, weil sein altes Passwort nicht mehr geht. Erstzugänge neuer Postfächer zählen
  nicht. – **Empfehlung**
- c) b) und echte Trennung: maild prüft für jede Neuerzeugung selbst einen gültigen
  TOTP-Code des mail-Kontos (eigene Kopie des Geheimnisses, eigene Sperre gegen
  Wiederverwendung). Eine übernommene Oberfläche bekommt dann höchstens einen Zugang
  je Code, den der echte Betreiber gerade eingibt. Aufwand groß; Notfallbefehl und
  Wiederherstellung müssen das zweite Geheimnis mitführen.

**B3 AudioTeppich-Proxy (F-11).**
- a) Anfragen mit `Origin: null` nur noch mit einem instanzeigenen Schlüssel in der
  Proxy-Adresse. Die Werkzeugseite zeigt die vollständige Adresse für die lokale
  Datei an (nur über das VPN sichtbar). Wer die lokale Datei schon nutzt, trägt die
  Adresse einmal neu ein (Hinweis in Release-Notes und Werkzeug). – **Empfehlung**
- b) `null` ganz verbieten: die lokale Datei kann den Proxy dann nicht mehr nutzen

**B4 Nextcloud ohne Netzzugang (F-12).** PHP-FPM und Cron von Nextcloud bekommen
`IPAddressDeny=any` und nur noch `AF_UNIX`, wenn im Labor Anmeldung, TOTP, Upload,
Notizen, Freigaben, Cron und das Nextcloud-Update durchlaufen; sonst berichte ich
offen, was scheitert. **Empfehlung: umsetzen.**

## Block C – Betrieb und Ihre VPN-Wünsche

**C1 Dauertakt (F-10).** Dienstprüfung: ein gebündelter `systemctl show`-Aufruf je
Minute statt 30 (kein Nachteil). VPN-Sets: schreiben nur bei Änderung, jede Minute
den Kernelstand lesen und bei Abweichung sofort neu schreiben; lädt die Firewall neu,
schreibt der VPN-Dienst die Sets unmittelbar (sonst wären Tor- und Mixer-Geräte bis
zur nächsten Prüfung gesperrt – sicher, aber störend). 5-Sekunden-Plattenprüfung
bleibt. **Empfehlung: umsetzen.**

**C2 Ausgangs-Mixer und Speedtest (Wunsch).** Höchstens 20 statt 10 Verbindungen
(Schnittstellen `wg-fw-anb1…20`, Routingtabellen 51831–51850; ich prüfe
Überschneidungen mit anderen Tabellen und Adressen). Pause zwischen zwei
Messrunden jedes Mal neu zufällig gleichverteilt zwischen 60 und 240 Minuten (bisher
20–90). Datenmenge der Messungen sinkt trotz doppelter Verbindungszahl: bisher bis
etwa 6,5 GB am Tag, künftig bis etwa 4,8 GB (20 × 25 MB × ~9,6 Runden).

**C3 Kleinere Caches im 4-GB-Profil (O-01).**
- a) im Labor unter Referenzlast messen und nur übernehmen, wenn die Antwortzeiten
  nicht leiden
- b) nicht in v2.1 – der 4-GB-Betrieb hat genug Luft, das Risiko für die
  Antwortzeiten bringt keinen Sicherheitsgewinn – **Empfehlung**

## Block D – Dokumentation

**D1 SPEC auf Ist-Zustand (F-07).**
- a) Prozessteile auslagern: Abschnitte 22 (Stufen, Arbeitsweise, Testumgebung,
  Zeitplan, Abschluss), 25 und 26 sowie die Nachweisliste am Anfang wandern in eine
  neue `PROZESS.md` (für den Agenten genauso verbindlich, PROMPT.md verweist darauf);
  SPEC.md beschreibt nur das Produkt. Dazu alle falschen Angaben berichtigen
  (14 Profile, Versionsbeispiele, Werkzeugtext, Arbeitsbudgets in 20.1) und den toten
  Caddy-Platzhalter entfernen. – **Empfehlung**
- b) Struktur lassen, nur falsche Angaben berichtigen

**D2 DNS-Transparenz (F-08).** README-Abschnitt „DNS: wer sieht was – und was der
Filter nicht kann“ (AdGuard DNS, Cloudflare for Families, Quad9; kein ECS; Umgehung
über verschlüsseltes DNS der Geräte und direkte IP-Verbindungen; Filter ist
Best-Effort), Satz „für alle Geräte gleich herausgefiltert“ entsprechend
abschwächen, gleicher Hinweis in der VPN-Verwaltung. **Empfehlung: umsetzen.**

**D3 Begleitdokumente (F-09).** DEPENDENCIES, dienstkonten.md (alle Konten und
Gruppen bis v2.1), Etherpad-Lückenbericht als historischen Bericht kennzeichnen,
Kopfdaten. **Empfehlung: umsetzen.**

**D4 Externe Prüfungen.** Ordner `audits/` mit Dateinamen
`JJJJ-MM-TT_vX.Y_Prüfer.pdf` (sortiert nach Datum), dazu `audits/README.md` mit dem
Stand jedes Befunds (Entscheidung, umgesetzt in Version). Im README ein kurzer
Abschnitt „Externe Prüfungen“ nach „Vertrauen in den Herausgeber“ mit Tabelle
(Datum, geprüfte Version, Prüfer und Art der Prüfung, Ergebnis, unsere Schlüsse). Ich
schreibe dort offen, dass dieses erste Review KI-gestützt (DeepSeek V4.1 Flash) und
rein lesend war, ohne Labor-VM und ohne Lastmessung.

## Block E – Damit so etwas nicht wieder passiert

Die Befunde F-01 bis F-04 haben eine gemeinsame Ursache: Zahlen und Abläufe standen an
mehreren Stellen (Plan, Installer, Adminbereich, Doku) und wurden nur in der
Laborabnahme zusammen geprüft – die Grenzfälle kamen dort nicht vor. F-07 bis F-09
entstehen, weil nichts die Dokumente gegen den Code abgleicht.

- **E1 Automatischer Regressionsschutz:** GitHub Actions führt bei jedem Push
  `tools/test` aus (Actions per Commit-Hash festgelegt, nur Leserechte, keine
  Geheimnisse; Releasebau bleibt lokal und signiert). `tools/test` bekommt einen
  `-race`-Lauf und eine Abdeckungs-Sperrklinke: je Paket darf die Abdeckung nicht
  unter den festgehaltenen Wert fallen; gezielte neue Tests für install, preflight,
  volume und aktualisierung heben sie.
- **E2 Eine Quelle für Bedarf und Zusagen:** Platten- und RAM-Bedarf jeder
  Komponente (auch Nextcloud) steht nur noch im Komponentenregister; Vorprüfung,
  Installer, Update, Adminbereich und die Tabellen in README/SPEC leiten daraus ab.
  Simulationstest aller Kombinationen (siehe A1). Jede Zahl, die README/SPEC
  verspricht (Dateigröße, Volumes, Grenzen), ist eine Konstante mit Test, dass die
  Standardeinrichtung sie erfüllen kann. Jede Route mit großem Upload bekommt einen
  Test mit gedrosseltem Body.
- **E3 Doku-Abgleich und Bedrohungsmodell:** Ein Test in `tools/test` prüft
  AppArmor-Profilzahl, Dienstkontenliste gegen den Installer, Versionskopf aller
  Dokumente, Etherpad-Pin, veraltete Versionsbeispiele, tote Vorlagenplatzhalter und
  Links. SPEC bekommt eine Dienstmatrix (Rechte, Grenzen, Folgen einer Übernahme je
  Dienst) nach dem Vorbild des Reviews; ein Test verlangt für jedes Dienstkonto
  eine Zeile.
- **E4 Feste Grenzfälle im Labor und regelmäßige externe Prüfung:** Jede Abnahme mit
  Komponenten- oder Platzänderungen enthält eine Grenzinstallation (25 GB, alle
  Komponenten, Nextcloud-Maximum), einen 2-GB-Messlauf und gedrosselte Uploads. Jede
  Hauptversion (oder mindestens einmal im Jahr) bekommt ein unabhängiges Review in
  `audits/` mit Antwort.

**Empfehlung: alle vier.**

## Block F – Ablauf

Phasen:
1. Abhängigkeiten, `audits/` mit README-Abschnitt, F-08, F-09, Prüfwerkzeuge aus E1/E3
2. Komponentenregister mit Bedarf, Plattenplan (A1), 500 MB (A2), Aktivierung trotz
   Platzmangel (A5), 2-GB-Text (A4)
3. Nextcloud als Komponente (A6)
4. Tor-Freigaben (A3, B1), Sicherheit (B2–B4)
5. Betrieb (C1), Mixer und Speedtest (C2)
6. SPEC-Neuschnitt (D1), Dienstmatrix, übrige Doku
7. Volle Laborabnahme: frische Installation mit und ohne Nextcloud, Grenzinstallation
   25 GB, 2-GB-Messlauf, Update v2.0 → v2.1, Drosseltest, Nextcloud ohne Netz;
   danach Release-Notes, Freigabe, Befehle nach SPEC 26

Wie bei v2.0 schlage ich vor: nach jeder Phase kurzer Bericht, Weiterarbeit ohne
Haltepunkt; vor dem Testbuild für die Laborabnahme lege ich den Zeitplan mit
Uhrzeiten vor (SPEC 22.4). Nur Labor, kein echter Server.
