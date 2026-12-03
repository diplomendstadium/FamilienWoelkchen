# Stufenbericht S5 – Etherpad

Stand: 3. Dezember 2026. Status: **umgesetzt und in lokalen VMs mit Testbuilds geprüft;
vom Herausgeber am 3. Dezember 2026 abgenommen, V-S5-1 bis V-S5-5 übernommen
(SPEC.md 3.3.1, 11.1 bis 11.3, 17.1, 17.4, 26.2).** Noch nichts auf einem vServer geprüft,
keine Freigabe.

## Entscheidungen des Herausgebers in dieser Stufe (3. Dezember 2026)

- **Nextcloud-Größe frei wählbar** (statt fest nach Plattengröße): Abfrage im Installer
  mit freiem Platz, Mindestrest und sinnvollem Rest, Untergrenze 5 GB (SPEC.md 10.3, 20.1).
- **Testadressen-Blöcke** und **Thunderbird-Einrichtung** für den Mailserver (SPEC.md 15.2,
  15.7, A41/A42, T37/T38; Umsetzung der Oberfläche in S8, Generator bereits vorhanden).
- **V-S4-1, V-S4-3 bis V-S4-5** übernommen (hausmeister als Gruppenadmin, 16-MB-Grenze,
  Selbsttest 06:00 Uhr, Komponentenauswahl der kleinen Sicherung); V-S4-2 abgelehnt
  zugunsten der frei wählbaren Größe.
- **Padchat abgeschaltet** und **Löschcode des Erstellers erlaubt** (SPEC.md 11.3, 11.4).

## Erreichter Umfang

| Bereich | Umsetzung |
|---|---|
| Bündel (5.4, 18.1) | `tools/release etherpad`: Etherpad 3.3.22 aus Tag und festgelegtem Commit (`release/etherpad.json`), Produktionsabhängigkeiten mit pnpm 12.4.2 aus dem gesperrten Lockfile (608 npm-Pakete), Plugin aus HEAD; reproduzierbar (zweimal gebaut, gleicher SHA256, 66,6 MB). Eigene Nutzlastdatei der Freigabe mit Manifestrolle `component`; `prepare --etherpad` prüft den SHA256 gegen den Pin des Commits und das Plugin byte-genau gegen den Commit; SBOM mit Etherpad und allen npm-Paketen |
| Entpacken | nur relative Symlinks innerhalb des Baums, kein Link unter einem Link, keine Sonderrechte, Größen- und Eintragsgrenzen; root-eigen, nur lesbar; aktuelle und vorherige Fassung bleiben |
| Installer (9, 11) | Node.js 26 aus der NodeSource-Quelle des Rahmens (nur `nodejs`, Schlüssel geprüft); Konto `fw-etherpad` mit Primärgruppe `fw-etherpad-web` (Socket nur für Caddy und Broker); 1-GiB-Volume wie bei Nextcloud; `settings.json` mit abgeschaltetem Versionsabruf, Pluginkatalog und Updater, ohne Admin-Konto, ohne IP-Protokollierung, Chat aus; Dienst nur auf Unix-Socket mit `PrivateNetwork`, nur `AF_UNIX`, ohne Capabilities, Systemaufruffilter, Heap 512/256 MiB je Profil (`systemd-analyze security`: 0.6) |
| Caddy und Startseite (6, 11.1) | `pad.` leitet nur Editor und Assets weiter; Admin, API, Status, Import und `/fw-intern` antworten 404; eigene Startseite mit Erklärung, Fristen, Zufallsnamen und strenger CSP; `/oeffnen` funktioniert ohne JavaScript; die Hauptstartseite zeigt Etherpad nur, wenn es gewählt ist |
| Plugin `ep_familienwoelkchen` (11.2, 11.3) | Neuanlage 24 Stunden, echte Änderung zwei Kalendermonate (Europe/Berlin, Monatsende, Schaltjahr, Sommerzeitlücke und -doppeldeutigkeit); Bereinigung vor der Freigabe und alle 5 Minuten mit Trennung offener Editoren; gleichzeitige letzte Bearbeitung gewinnt; Namen klein `a-z0-9_-` bis 50 Zeichen; Nur-Lesen-Links; Grenzen 1.000 Pads, 256 KiB, 30 Verbindungen, Ratenbegrenzung im RAM (IPv6 als /64); Monatszähler und Topliste; Sperrdatei des Brokers und Belegung des Volumes |
| Adminpanel (11.3, 11.4, 3.3.1) | Seite „Etherpad“: Zahl der Pads, Topliste des Vormonats, Suche nach Name oder Link, Sperren/Entsperren/Löschen mit frischer Bestätigung, Abwahl mit Häkchen und frischer Bestätigung als exklusiver Job |
| Broker und Betrieb (19.2, 16) | D2 keine neuen Pads, D3 Schreibsperre mit Trennung, D4 Caddy 503 und Dienst gestoppt; stündliche Volume-Kontrolle; Ereignisse `ETHERPAD_*` (ohne Padnamen); Hinweisart „grenzen“; Live-Diagnose `etherpad`; Selbsttest mit drei Etherpad-Prüfungen |
| Sicherung (17) | Adapter `etherpad`: Dienst kurz gestoppt, `VACUUM INTO` als kompakte konsistente Kopie, Prüfung auf genau die Tabelle des Treibers und `integrity_check`; Wiederherstellung bei gestopptem Dienst, abgelaufene Pads entfernt das Plugin vor der Freigabe |
| Updates (18) | Bündel ist U1-Bestandteil; der Lückenabgleich fragt die npm-Pakete und `ep_etherpad-lite` bei osv.dev ab |
| Abwahl (3.3.1) | Job löscht alle Pads über das Plugin, erst danach Dienst und Volume (Volumedatei gelöscht), schreibt Zustand, Caddyfile und Startseite ohne `pad.`; Wiederwahl mit `install --mit-etherpad` (Vorprüfung von `pad.`) |

## Testnachweise

- **Unit-Tests:** `go test ./...` grün, neu: Bündelformat (Reproduzierbarkeit, Traversal,
  absolute und hinausführende Links, Link unter Link, setuid, Geräte, Dubletten), Pin und
  Pluginabgleich in `prepare`, Steuerung der Plattenstufen, Sicherungsadapter
  (Rundweg, fremde Tabellen, kein SQLite), Adminseite (Suche, CSRF, frische Bestätigung,
  Abwahl), Lückenabgleich mit npm. Plugin: `node --test` (Fristen, Namen, Begrenzer).
- **Laborabnahme** ([labor/](labor/), Ergebnis [labor/abnahme-ergebnis.txt](labor/abnahme-ergebnis.txt)):
  **56/56 Prüfungen bestanden** (Lauf 5 auf frischen VMs): Installation, Dienst ohne
  Capabilities im eigenen Netznamensraum ohne TCP-Port (`systemd-analyze security` 0.6),
  Rechte, Volume, Selbsttest; von außen Startseite mit CSP, `/oeffnen` ohne JavaScript,
  404 für Admin, API, Status, `/fw-intern` und Import; echte Editorverbindungen über Caddy
  (Starttext, zwei Editoren live, gleichzeitiges Schreiben, Nur-Lesen über Socket und HTTP,
  Chat verworfen, Textgrenze); Fristen (zwei Monate, 24 Stunden, Lesen verlängert nicht),
  Ablauf beim Start vor der Freigabe und zur Laufzeit mit Trennung des offenen Editors,
  Neuanlage des abgelaufenen Namens; Topliste mit Gleichstand und gelöschtem Pad,
  Monatswechsel, keine Clientadressen in der Datenbank; Sperren mit Trennung und 410,
  Suche per Link, Löschen ohne Reste, Ereignisse; echte Plattenstufen D2 (keine neuen
  Pads), D3 (Editoren getrennt), D4 (Stopp, 503, kein Dienstausfall) und Rückkehr nach
  fünf stabilen Minuten; Ratenbegrenzung; kleine Sicherung mit Etherpad und
  Wiederherstellung; Abwahl (Pads, Dienst, Volume, Caddy, Startseite, Zustand) und
  Wiederwahl mit leerem Bestand; Neustart. Die Läufe 1 bis 4 haben die Befunde unten
  aufgedeckt.
- **Reproduzierbarkeit:** Das Bündel aus dem echten Repository und das Laborbündel aus dem
  Wegwerf-Klon haben denselben SHA256 (`3daf92ce…`); er steht als Pin in
  `release/etherpad.json`.

## Laborbefunde (alle behoben)

1. `Pad.remove` legt die Readonly-Zuordnung parallel zum Löschen neu an (Wettlauf in
   Etherpad 3.3.22); das Plugin entfernt sie danach selbst.
2. Autoren und ihre Cookie-Zuordnungen bleiben nach dem Löschen aller ihrer Pads
   bestehen; das Plugin entfernt sie.
3. Unix-Socket-Pfade über 107 Zeichen scheitern mit `EINVAL`.
4. Etherpad 3.3.22 hat neben dem Versionsabruf einen eigenen Updater (Quelle GitHub);
   beide sind abgeschaltet.
5. Die `.bin`-Startskripte von pnpm enthalten den absoluten Baupfad und verhinderten die
   Reproduzierbarkeit; sie fehlen im Bündel.
6. Etherpads Pluginverwaltung legt beim Start eine Sperrdatei im Pluginverzeichnis an und
   lädt das Plugin sonst still nicht; die Pluginablage wird je Start aus einer root-eigenen
   Quelle neu befüllt und an ihre Stelle gebunden.
7. Die Quelle einer `BindPaths`-Bindung muss beim Aufbau des Namensraums bestehen, und
   auch `ExecStartPre=+` sieht die Bindung schon.
8. systemd ersetzt `$VAR` in Befehlszeilen selbst; die Unit kommt ohne Shellvariablen aus.
9. Caddy liest ein führendes `/…` in `redir` als Pfadmatcher; `/oeffnen` griff dadurch nicht.
10. Nur-Lesen-Links `/p/r.…` wurden von der Namensprüfung über HTTP abgewiesen.
11. Etherpad 3 verlangt an eingefügtem Text das Autorattribut der Sitzung (betraf nur das
   Prüfskript).
12. Etherpad parst JSON-Bodies global, bevor das Plugin sie liest; Sperren und Löschen
   über die interne Schnittstelle scheiterten dadurch (lokal mit Formularkodierung nicht
   aufgefallen).
13. Eine veraltete Sperrdatei (etwa nach einem Absturz) blieb bis zum nächsten
   Stufenwechsel stehen; der Broker gleicht sie jetzt bei jeder Messung ab.
14. `ReadOnlyManager` hat in Etherpad 3.3.22 nur einen Default-Export; Nur-Lesen-Links
   über HTTP antworteten deshalb 500.
15. Die Vorprüfung einer bestehenden Installation verlangte für ein wiedergewähltes
   `pad.` schon ein Zertifikat; neue Namen werden jetzt nur per DNS geprüft, das
   Zertifikat stellt der HTTPS-Schritt aus.
16. Nach der Abwahl stand die Unit auf `failed` (Prozess beim Stoppen beendet); der Job
   setzt den Zustand zurück.

## Abweichungen und Grenzen

- **Sicherung mit kurzer Pause:** Für einen konsistenten Stand stoppt die kleine Sicherung
  Etherpad für wenige Sekunden (ueberdb puffert Schreibvorgänge). Offene Editoren
  verbinden sich danach neu.
- **Wartungscheckpoint:** Die Etherpad-Datenbank ist nicht Teil des U1-Checkpoints
  (bis 1 GiB, Deckel 512 MiB). Solange eine Freigabe die Etherpad-Version nicht ändert,
  bleibt das Datenformat gleich; ein Wechsel der Etherpad-Hauptversion braucht in S9
  einen eigenen Rücknahmeweg (siehe V-S5-4).
- **Abwahl im Adminbereich, Wiederwahl als Root-Befehl:** Wiederwahl braucht Vorprüfung
  von `pad.` (DNS, Zertifikat), Paketinstallation und Caddy-Konfiguration und läuft
  deshalb über `sudo familienwoelkchen install --mit-etherpad` (siehe V-S5-2).
- **Bereinigungstakt:** Abgelaufene Pads entfernt das Plugin alle 5 Minuten und beim
  Zugriff sofort, also deutlich innerhalb der zulässigen Stunde.
- **`search-insights`** (MIT, Algolia) ist als Abhängigkeit der gesperrten
  API-Dokumentation im Bündel, zur Laufzeit aber nicht erreichbar.
- **IP-Ratenbegrenzung** gilt nur für Neuanlagen und das Öffnen der Padseite; die
  Änderungsrate je Verbindung begrenzt Etherpad selbst (`commitRateLimiting`).
- **AppArmor-Profile** für die eigenen Dienste stehen weiter aus.

## Vorschläge (brauchen Zustimmung)

- **V-S5-1 Releaseablauf mit Etherpad-Bündel (SPEC.md 18.1, 26.2).** Vor `prepare`
  baut der Herausgeber das Bündel mit `tools/release etherpad --output DATEI` (Node.js 26,
  Netz zu GitHub und npm); `prepare` erhält `--etherpad DATEI` und prüft es gegen den
  Pin `release/etherpad.json` im Commit. Optionen: **A** so in 26.2 aufnehmen (der
  Pin wird mit `--pin-aktualisieren` gesetzt und committet, jeder kann nachbauen und
  vergleichen); **B** Bündel in CI bauen lassen. **Empfehlung: A.**
- **V-S5-2 Wiederwahl über Root-Befehl (SPEC.md 3.3.1).** Abwahl im Adminbereich wie
  vorgesehen; Wiederwahl mit `install --mit-etherpad`, weil sie Vorprüfung, Pakete und
  Caddy braucht. Optionen: **A** so festschreiben; **B** Wiederwahl auch im Adminbereich
  als Job mit Vorprüfung. **Empfehlung: A.**
- **V-S5-3 Konkrete Etherpad-Werte in SPEC.md 11 aufnehmen:** Padnamen `a-z0-9_-`,
  1 bis 50 Zeichen, Großschreibung wird umgeleitet; Nur-Lesen-Links `r.…`;
  Bereinigung alle 5 Minuten und beim Zugriff; Volume 1 GiB mit „keine neuen Pads“
  unter 15 % und Schreibsperre unter 5 % frei; Plattenstufen D2 keine neuen Pads,
  D3 Schreibsperre mit Trennung, D4 Stopp (503). **Empfehlung: aufnehmen.**
- **V-S5-4 Rücknahme bei Wechsel der Etherpad-Version (SPEC.md 17.4, 18.2).**
  Optionen: **A** Freigaben mit neuer Etherpad-Hauptversion sichern die
  Etherpad-Datenbank vor dem Update in einen eigenen Checkpoint bis 1 GiB (zusätzlich
  zum 512-MiB-Deckel, gegen den Plattenplan reserviert); **B** Etherpad-Wechsel nur mit
  bewusster Bestätigung im Adminbereich nach einer kleinen Sicherung. **Empfehlung: A**,
  Umsetzung mit dem Gesamtupdatepfad in S9.
- **V-S5-5 Kurze Pause bei der Sicherung (SPEC.md 17.1)** als zulässige, angezeigte
  Unterbrechung für Etherpad festschreiben. **Empfehlung: aufnehmen.**

## Plan für S6 – WireGuard und DNS

Laut SPEC.md 22.2: Geräteverwaltung mit Schlüsseln, Ablauf und Widerruf, voller
Dual-Stack-Tunnel, Blocklisten, DoH und Cache, Statistik ohne Querylogs und Anleitungen;
Abnahme mit offenem-Resolver-Test, Spoofing- und Peerzugriffssperren, Listenfehlern mit
Altstand, DNS-Fallback, Statistikformeln sowie Datenhaltung, Neustart und Ablauf. Dazu
aus S3: Plattenstufen und Sicherungsadapter für VPN und DNS, VPN-Oberfläche auf
`vpn.`, Lückenabgleich der neuen Bestandteile.
