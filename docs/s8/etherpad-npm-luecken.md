# Etherpad: npm-Lücken aus dem Lückenabgleich (Testbuild v0.13)

Dieser Bericht ist ein Verlaufsbericht: Er hält je Stand fest, welche npm-Lücken
gemeldet und wie sie behoben wurden. Der gültige Etherpad-Pin steht immer in
`release/etherpad.json`, die gültige Paketzahl in `DEPENDENCIES.md`.

Stand: 4. Dezember 2026, OSV-Daten vom selben Tag. Anlass: Der Lückenabgleich
(`internal/luecke`, Job in `cmd/familienwoelkchen/wartung.go`) meldete für den Testbuild
v0.13 `LUECKE_GEFUNDEN` mit 16 betroffenen Bestandteilen. Alle stammen aus den
npm-Abhängigkeiten des Etherpad-Bündels, keiner aus dem Mailteil.

**Ergebnis:** 13 der 16 Bestandteile sind über eigene npm-Overrides angehoben. Drei bleiben
gemeldet. Sie werden im Betrieb nicht geladen oder nicht aufgerufen; die Begründung steht
unten je Paket. Ein vollständiger Abgleich aller Pakete des neuen Bündels mit OSV
liefert nur noch diese drei Treffer (vorher 16). Zusätzlich ist der DOCX-Export gesperrt
(Entscheidung des Herausgebers am 4. Dezember 2026), damit der in html-to-docx
eingebündelte Code nicht mehr erreichbar ist.

## Stand v1.4 (9. Dezember 2026)

Mit Etherpad 3.3.24 und neu erzeugtem Lockfile enthält das Bündel 581 Paketversionen.
html-to-docx steht dort auf 2.0.0 mit image-size 2.3.0; dieser Treffer entfällt. Der
Lückenabgleich der Laborinstanz v1.4 gegen osv.dev meldete noch genau die beiden
bekannten Pakete @azure/msal-node 5.3.1 und basic-ftp 5.3.1 (Kennungen und Begründung
unter „Verbleibende Treffer“). Ihre Abhängigkeitspfade und Versionsgrenzen sind
unverändert, beide bleiben nicht geladen und werden nicht über eine Hauptversion
angehoben.

## Stand v1.10 (15. Dezember 2026)

Etherpad 3.3.27, 468 Paketversionen. Auf Entscheidung des Herausgebers entfernt
`overrides.yaml` mit „'-'“ alle Datenbanktreiber außer dem genutzten SQLite-Treiber
(`@elastic/elasticsearch`, `cassandra-driver`, `mongodb`, `mssql`, `mysql2`, `nano`,
`pg`, `redis`, `rethinkdb`, `surrealdb`) und `pac-proxy-agent`. Mit ihnen fallen ihre
Abhängigkeiten weg, darunter `tedious`, `@azure/msal-node`, `undici` 7, `get-uri`,
`basic-ftp`, `degenerator` und die JavaScript-Sandbox `@tootallnate/quickjs-emscripten`.
Der Override für undici 7 entfällt deshalb.

pnpm streicht mit „'-'“ nur direkte Abhängigkeiten. Die Treiber stehen aber zugleich
als optionale Peers von ueberdb2 in der Lockfile, und von dort übernimmt pnpm sie
weiter. `tools/release etherpad-lockfile` entfernt sie deshalb gezielt
(`cmd/fw-release/lockbereinigen.go`):

- aus den Peer-Zusätzen der Schlüssel und Versionen (nur bei optionalen Peers);
- aus den Abhängigkeitslisten;
- samt allen danach unerreichbaren Einträgen.

pnpm muss die bereinigte Lockfile danach unverändert übernehmen. Eine vollständige
Neuauflösung hätte über hundert andere Versionen verschoben, darunter Sprünge über
Hauptversionen. Fehlt ein Paket doch, bricht der Bündelbau ab.

Funktionsnachweis: Mit dem neuen Bündel liest und schreibt ueberdb2 die
SQLite-Datenbank. Ein anderer dbType scheitert erwartungsgemäß am fehlenden Treiber.
live-plugin-manager und proxy-agent laden. Die Laborabnahme
(`docs/v1.10/labor`) öffnet Pads in frischer Installation, nach dem Update und nach
einer Wiederherstellung.

OSV-Abgleich aller 468 Paketversionen am 15. Dezember 2026: kein Treffer. Die Tabelle
„Verbleibende Treffer“ unten beschreibt den Stand bis v1.9.

## Stand v2.1 (19. Dezember 2026)

Etherpad 3.3.30 (Sicherheitsrelease gegen unbegrenztes Füllen von Datenbank und
Platte über `/tokenTransfer`), 470 Paketversionen; Overrides und entfernte Pakete
unverändert. OSV-Abgleich aller 470 Paketversionen am 19. Dezember 2026: kein Treffer.

## Stand v2.4 (23. Dezember 2026)

Etherpad bleibt 3.3.30. Der externe Audit zu v2.3 (M-17) nannte neue Lücken in
`domutils`, `parse5` und `koa`:

| Paket | Kennungen | Lösung |
|---|---|---|
| domutils 4.0.2 | GHSA-42h4-gpjh-8xhf, GHSA-67qx-9g9r-35qr u. a. | Override auf 4.1.2; `htmlparser2` 12 nutzt es beim HTML- und PDF-Export |
| domutils 1.7.0 | GHSA-42h4-gpjh-8xhf u. a. | in Version 1 nicht behoben; kam nur über `html-to-docx` (DOCX-Export, gesperrt), mit diesem entfernt |
| parse5 7.3.0 | GHSA-wp8c-jm64-5g84 | in Version 7 nicht behoben; kam nur über `rehype` (HTML-Import, gesperrt), mit diesem und `rehype-minify-whitespace` entfernt |
| koa 3.3.0 | GHSA-hmmp-q352-cg4j | Override auf 3.3.1 |
| pnpm 12.4.2 (nur Bauwerkzeug) | GHSA-jg5c-8mvg-5wph | Pin 12.30.1; `tools/release` lässt eine höhere Version derselben Hauptversion zu als die von Etherpad genannte |

377 statt 470 Paketversionen, OSV-Abgleich am 23. Dezember 2026 ohne Treffer. Geprüft mit
dem gebauten Bündel ohne Netz: Pad öffnen, Editorverbindung, Änderung, Export als Text,
HTML, Etherpad-Datei und PDF; DOCX-Export und Import antworten 404.

## Wie die npm-Pakete in die SBOM kommen

1. `release/etherpad.json` legt die Etherpad-Version fest (Tag, Commit, pnpm-Version, Hauptversion von Node.js).
2. `tools/release etherpad` (`cmd/fw-release/etherpad.go`) klont den Tag, installiert mit
   `pnpm install --recursive --prod --frozen-lockfile` nach Etherpads `pnpm-lock.yaml`,
   listet alle Pakete unter `node_modules/.pnpm` und legt die Liste als
   `familienwoelkchen/npm-pakete.json` ins Bündel. Das Testbuild-Skript
   `docs/s1/labor/testbuild.sh` ruft das mit `--pin-aktualisieren` auf.
3. `prepare` übernimmt die Liste in die SBOM; `luecke.AusSBOM` fragt jede Paketversion
   bei osv.dev ab.

Damals (v0.13) half ein neuerer Etherpad-Pin nicht: 3.3.22 war das neueste Release,
und der Zweig `develop` hatte dieselben Overrides wie der Tag. Etherpad hebt selbst Pakete über
`overrides:` in `pnpm-workspace.yaml` an; diese Einträge waren für die gemeldeten
Versionen schon zu niedrig.

## Mechanismus

- `etherpad/abhaengigkeiten/overrides.yaml`: eigene Override-Zeilen im Format von pnpm.
  `tools/release` setzt sie an den Anfang von `overrides:` in Etherpads
  `pnpm-workspace.yaml`; Etherpads eigene Einträge für dieselben Pakete entfallen (sonst
  überschneiden sich Bereiche, betrifft `ip-address`, `qs`, `socket.io-parser`, `tar`, `ws`).
- `etherpad/abhaengigkeiten/pnpm-lock.patch`: die dazu passende Änderung an
  `pnpm-lock.yaml` (nur diese Datei, das prüft `tools/release`). Damit bleibt die
  Installation an eine feste Lockfile gebunden und das Bündel reproduzierbar.
- pnpm vergleicht bei `--frozen-lockfile` die Overrides mit der Lockfile und bricht bei
  Abweichung ab. Eine geänderte `overrides.yaml` ohne neuen Patch fällt also beim Bau auf.
- `tools/release etherpad-lockfile` erneuert den Patch (Netz zu GitHub und npm) und listet
  die geänderten Paketversionen. Danach den Patch prüfen, committen und das Bündel mit
  `tools/release etherpad --output DATEI --pin-aktualisieren` neu bauen. Nach jedem
  Wechsel des Etherpad-Pins ist das ebenfalls nötig.
- Overrides und Patch liest der Bündelbau wie das Plugin aus HEAD. Der Cache-Schlüssel in
  `testbuild.sh` umfasst `etherpad/`, ein neuer Patch baut das Bündel also neu.

Regel für die Auswahl: anheben, wenn die behobene Version in der Hauptversion liegt, die
der Verwender verlangt oder die Etherpad schon erzwingt. Über eine Hauptversion nur, wenn
das Paket zur Laufzeit geladen wird und ein Funktionstest besteht.

## Rahmen im Betrieb

Für die Einschätzung der Erreichbarkeit zählt die Konfiguration aus `internal/etherpad`
und `internal/install`:

- Dienst `etherpad.service`: `PrivateNetwork=yes`, `IPAddressDeny=any`,
  `RestrictAddressFamilies=AF_UNIX`; Etherpad hat kein Netz nach außen und lauscht nur
  auf einem Unix-Socket. Umgebung nur `NODE_ENV=production`.
- `settings.json`: `dbType` `sqlite`, keine Benutzer (kein Admin), Pluginkatalog,
  Versionsabruf und Updater aus, `soffice`/`abiword` aus, Admin-OpenAPI aus.
- Caddy leitet für `pad.` nur Editor, Assets und `/socket.io/*` weiter. `/admin`, API und
  Import antworten 404 (Import zusätzlich im Plugin). Export unter `/p/NAME/export/…`
  bleibt für Etherpad, HTML, Text und PDF erreichbar; DOCX sperrt das Plugin (siehe
  unten).

## Angehobene Pakete

| Paket | vorher → nachher | OSV-Kennungen (behoben ab) | Pfad und Erreichbarkeit |
|---|---|---|---|
| body-parser | 2.3.0 → 2.4.0 | GHSA-27r3-jxmh-p828 (2.4.0) | express; Etherpad liest Request-Bodies, erreichbar |
| cross-spawn | 7.0.6 → 7.1.2 | GHSA-ghv9-86vm-4v8m (7.1.0, kritisch), GHSA-m6qr-m48x-3xhh (7.1.0) | Etherpad direkt, cross-env; beide Lücken nur unter Windows |
| engine.io | 6.6.9 → 6.6.13 | GHSA-2gc4-cqfq-p2gv (6.6.10), GHSA-v775-f652-7rv6 (6.6.12) | socket.io; `/socket.io/*` erreichbar |
| fast-uri | 3.1.6 → 3.1.9 | GHSA-58mr-gqgx-xq4g, GHSA-qw65-cvwx-89v3 (3.1.7); GHSA-hrr3-gc8f-f4qj (3.1.8); GHSA-333x-w4r6-6crp, GHSA-w74x-v6f9-j3xg, GHSA-wjr9-j795-jxcr, GHSA-xhq7-xmqj-769h (3.1.9) | ajv in openapi-backend (API über Caddy gesperrt) |
| ip-address | 10.7.0 → 10.7.7 | GHSA-h3mg-xc3c-68pw, GHSA-j6r3-76f7-8jcv (10.7.1); GHSA-rxp7-6hxx-x8q5 (10.7.4) | express-rate-limit (erreichbar), socks |
| nanoid | 3.3.15 → 3.3.20 | GHSA-28wg-ghj8-5hjv (3.3.16), GHSA-2v37-7h3g-55p8 (3.3.18) | nur html-to-docx, das das Paket nicht lädt (siehe unten) |
| qs | 6.15.3 und 6.16.0 → 6.17.1 | GHSA-4mjr-xmp4-gh2g, GHSA-x5fp-wj9c-mxmx (6.16.0); GHSA-6pq8-jhm2-2vcw (6.16.1) | express, body-parser, openapi-backend; erreichbar |
| seroval | 1.5.6 → 1.8.5 | GHSA-p6vx-979v-rg4c (1.6.2, kritisch); GHSA-jp82-f5mq-hwhp (1.6.3); GHSA-7rv5-mrxv-xcr9, GHSA-97r2-qh9m-474h, GHSA-wp97-x4hv-qvhp (1.6.8); GHSA-9wx9-5pv9-3349 (1.6.10) | nur Arbeitsbereich `admin` (Solid in den Query-Devtools), vom Server nicht geladen |
| socket.io-parser | 4.2.6 → 4.2.7 | GHSA-2m8v-j782-fhvr (4.2.7) | socket.io, socket.io-client; erreichbar |
| tar | 7.5.19 → 8.1.2 | 17 Kennungen; behoben in 7.5.21 (GHSA-r292-9mhp-454m), 7.5.24 (GHSA-ph3c-p786-j4rp), 8.0.2 (GHSA-7c32-79xj-j3jp), die übrigen 14 erst in 8.0.0 | live-plugin-manager; siehe unten |
| undici | 7.28.0 → 7.30.3 | 23 Kennungen, alle behoben bis 7.30.1 | nur @elastic/transport (Elasticsearch-Treiber, bei `sqlite` nicht geladen); undici 8 ist nicht betroffen |
| ws | 8.21.0 → 8.23.1 | GHSA-37g9-w4hg-h9qr (8.23.0) | engine.io, engine.io-client, socket.io-adapter; erreichbar |

**tar über eine Hauptversion.** live-plugin-manager verlangt `tar ^6.2.1`, Etherpad
erzwingt bereits 7.x. Innerhalb von 7.x ist 7.5.21 das Minimum (16 Kennungen); 7.5.22 bis
7.5.24 bringen vier neue (GHSA-25mm-r35j-6hgm, GHSA-6wwr-g865-f46r, GHSA-72fp-85cc-g945,
GHSA-98v3-7xjr-fg83, jeweils ab 7.5.22, behoben in 8.0.0). Erst 8.x ist frei. Das Paket wird
beim Start geladen (`tarballUtils.js` lädt `tar` auf oberster Ebene). Funktionstest mit
8.1.2: live-plugin-manager lädt, `extractTarball` entpackt ein npm-Paketarchiv richtig.
Entpackt wird nur ein aus dem Netz geladenes Pluginpaket; das kann der Dienst ohne Netz
nicht. tar 8 bringt vier Abhängigkeiten weniger mit (`@isaacs/fs-minipass`, `chownr`,
`minizlib`, `yallist`).

Weitere Änderungen durch die Anhebungen: `content-type` 2.1.0 (MIT) kommt mit body-parser
2.4.0 hinzu, `base64id` entfällt mit engine.io 6.6.13. Lizenzen der angehobenen Pakete
unverändert (MIT, BSD-3-Clause, BlueOak-1.0.0).

## Verbleibende Treffer (bis v1.9)

| Paket | OSV-Kennungen (behoben ab) | Warum es bleibt |
|---|---|---|
| @azure/msal-node 5.3.1 | GHSA-xcx6-jx8p-x3h5 (hoch, 7.1.0) | Pfad mssql → tedious → @azure/identity, das `^5.1.0` verlangt. ueberdb2 lädt Datenbanktreiber nur per `import()` je `dbType`; wir setzen `sqlite`, Etherpads Quellen importieren mssql nicht. Die Lücke betrifft außerdem nur den Anmeldeablauf gegen Azure über Netz. Nicht geladen. |
| basic-ftp 5.3.1 | GHSA-c475-qrg2-pj4r (hoch, 6.2.1), GHSA-r4jh-29pc-gfqr (6.2.3), GHSA-5pm8-86m8-9m6r (6.2.4) | Pfad live-plugin-manager → proxy-agent → pac-proxy-agent → get-uri, das `^5.0.2` verlangt; Etherpad begrenzt selbst auf `<6.0.0`. proxy-agent lädt pac-proxy-agent erst, wenn eine Proxy-Variable mit `pac+`-Adresse gesetzt ist; der Dienst setzt keine. FTP bräuchte zudem Netz. Nicht geladen. |
| image-size 1.2.1 | GHSA-5p2g-fcmc-qvqq, GHSA-w3rx-r6r6-pgpr (beide hoch, 2.0.3) | Einziger Verwender html-to-docx 1.8.0 (`^1.0.0`) lädt das Paket nicht. Sein `dist` enthält eine eingebündelte ältere Kopie (laut Quellkarte `node_modules/image-size/dist/…`). Ein Override änderte nur die SBOM, nicht den laufenden Code; das Paket bleibt deshalb gemeldet, als Merkposten für die eingebündelte Kopie. Diese lief nur beim DOCX-Export und dort nur bei `<img>` im Exportdokument, das weder Etherpad-Kern (`ExportSanitizeHtml.ts`) noch unser Plugin erzeugt. Seit Plugin 0.2.0 ist der DOCX-Export gesperrt; html-to-docx wird nie aufgerufen. Nicht erreichbar. |

**Eingebündelte Kopien in html-to-docx.** Neben image-size bündelt html-to-docx auch nanoid
ein. Das angehobene nanoid-Paket ändert daran nichts. Die beiden nanoid-Lücken setzen
eine Größe von 0 oder kleiner voraus; html-to-docx ruft `nanoid()` ohne Argument auf. Die
SBOM sieht eingebündelte Kopien grundsätzlich nicht.

## DOCX-Export gesperrt (Plugin 0.2.0)

Etherpad lädt html-to-docx erst im DOCX-Zweig des Exports (`ExportHandler.ts`, `require`
im Zweig). Das Plugin `ep_familienwoelkchen` sperrt diesen Zweig:

- Route `GET /p/:pad{/:rev}/export/:type` im Hook `expressPreSession`, also vor Etherpads
  gleichnamiger Route und mit demselben Muster. Groß-/Kleinschreibung, Schrägstrich am
  Ende und Prozentkodierung wertet Express deshalb genauso aus wie bei Etherpad; ist der
  Typ `docx`, antwortet das Plugin 404.
- Hook `eejsBlock_exportColumn` entfernt den Word-Link aus dem Exportbereich von Pad und
  Zeitleiste. Etherpads Client setzt den Link nur, wenn das Element existiert.

Nachweis mit Etherpad aus dem neuen Bündel (lokal, Einstellungen wie
`internal/etherpad`, Pad über die API angelegt): `export/txt`, `html` und `pdf` 200;
`export/docx`, `docx/`, `EXPORT/docx`, `Export/Docx`, `doc%78`, `%64ocx`, `1/export/docx`,
`0/export/docx` und `/p/PROBE/export/docx` (nach der Weiterleitung auf Kleinschreibung)
404. Das Export-Menü im Browser zeigt Etherpad, HTML, Textdatei und PDF, kein Word.
Die S5-Laborabnahme prüft `/p/x/export/docx` jetzt mit.

## Nachweis

- Vorher: OSV-Abgleich aller 608 installierten Paketversionen des alten Bündels
  (`querybatch`), 16 Treffer wie im Testbuild v0.13.
- Nachher: `npm-pakete.json` aus dem neuen Bündel (601 Paketversionen) und
  `ep_etherpad-lite` 3.3.22 über `luecke.Abgleichen` gegen osv.dev, also derselbe Code wie
  der Job: 602 Abfragen, drei betroffen (@azure/msal-node 5.3.1, basic-ftp 5.3.1,
  image-size 1.2.1), alle übrigen nicht betroffen.
- Bündel zweimal gebaut, jeweils gleicher SHA256: `40c7f271…f84f` mit Plugin 0.1.0,
  `7290ca5e…6521` mit Plugin 0.2.0; inzwischen Plugin 0.2.1 (`a21cb435…`, siehe
  `docs/s8/plan.md`), npm-Pakete unverändert.
- `go test ./...` grün; neue Tests für Einsetzen der Overrides und Patchprüfung.

## Offene Punkte

1. tar 8 ist jung (8.0.0 vom 28. November 2026). Beim nächsten Pin- oder Override-Wechsel
   neu prüfen; der Funktionstest oben ist der Maßstab.
2. Etherpad hat einen eigenen Overrides-Block. Die Anhebungen könnten upstream
   vorgeschlagen werden; dann entfallen sie hier mit dem nächsten Pin.
3. SPEC.md 26.2 nennt `tools/release etherpad-lockfile` noch nicht. Bisher nötig ist der
   Schritt nur, wenn sich Overrides oder Pin ändern.
