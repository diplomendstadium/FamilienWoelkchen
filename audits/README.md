# Externe Prüfungen

Hier liegen alle externen Prüfungen von FamilienWölkchen vollständig und
unverändert. Dateinamen: `JJJJ-MM-TT_vX.Y_Prüfer.pdf` (Datum des Berichts, geprüfte
Version, Prüfer), damit die Liste nach Datum sortiert ist. Zu jeder Prüfung hält
diese Datei fest, was aus jedem Befund wurde. Eine Kurzfassung steht im
[README](../README.md#externe-prüfungen).

Regel: Jede Hauptversion, mindestens aber eine Version im Jahr, bekommt eine
unabhängige Prüfung. Befunde werden selbst nachvollzogen; was wir anders sehen, steht
hier mit Begründung.

## 19.12.2026 – v2.0 – DeepSeek V4.1 Flash

Bericht: [2026-12-19_v2.0_DeepSeek-V4.1-Flash.pdf](2026-12-19_v2.0_DeepSeek-V4.1-Flash.pdf)
(43 Seiten). Geprüft: Commit `7b77fe1` (Freigabe v2.0 plus Abnahmeprotokoll).
Art: KI-gestütztes Review, nur lesend am Quelltext; Testsuite und
Abdeckungsmessung in einer isolierten Kopie, keine Labor-VM, keine Lastmessung,
keine Prüfung der Fremdkomponenten selbst.

Ergebnis: keine kritische Lücke, zwölf Befunde. Alle zwölf haben wir im Code
nachvollzogen und als zutreffend bestätigt; bei F-04 ist der Fehler größer als
beschrieben (auch die Schreibfrist bricht ab). Umsetzung in v2.1; Entscheidungen
in [docs/v2.1/planung.md](../docs/v2.1/planung.md), Nachweise in
[release-notes/v2.1.md](../release-notes/v2.1.md) und
[docs/v2.1/labor](../docs/v2.1/labor/README.md). Die Grenzfall-Abnahme, die das
Review angeregt hat, fand dabei einen Fehler, der keinem Test aufgefallen war:
Eine Erstinstallation ohne Nextcloud brach im letzten Schritt ab (vor der
Veröffentlichung behoben).

| Befund | Schwere | Thema | Entscheidung | Stand |
|---|---|---|---|---|
| F-01 | hoch | Speicherplan ohne Volumes von Tor-Freigaben und XMPP | Plan aus der Komponentenwahl berechnen, alle Volumes vor Nextcloud prüfen und anlegen, Test aller Kombinationen | behoben in v2.1; Labor A (25 GB, alle Komponenten, größte Nextcloud) |
| F-02 | hoch | 2-GB-Unterstützung nicht nachgemessen, falscher Vorprüfungstext | Text aus der Regel ableiten, 2-GB-Messlauf in der Laborabnahme | behoben in v2.1; Labor B (2 GB, Messlauf) |
| F-03 | mittel | 1-GB-Datei passt nicht ins 1-GB-Volume | Höchstgröße folgt dem freien Platz, Browser prüft vor der Verschlüsselung | behoben in v2.1; Labor A (444 MB passen, 5 MB mehr nicht) |
| F-04 | mittel | 30-s-Frist bricht langsame Uploads ab | eigene Fristen für Teil-Uploads, Drosseltest | behoben in v2.1; Labor A (1 Mbit/s über die Weboberfläche) |
| F-05 | mittel | Mailverwaltung kann über neue Zugänge alle Mails lesen | ehrlich dokumentieren; maild begrenzt neue Zugänge und meldet jeden | behoben in v2.1; Labor C (sechster Zugang abgelehnt) |
| F-06 | mittel | kein CI, kein Race-Lauf, geringe Abdeckung rootnaher Pakete | GitHub Actions, `-race`, Abdeckungs-Sperrklinke, gezielte Tests | behoben in v2.1; CI bei jedem Push |
| F-07 | mittel | SPEC mit veralteten und prozessbezogenen Angaben | Prozess nach PROZESS.md, Angaben berichtigt, Abgleichtest | behoben in v2.1; Doku-Tests |
| F-08 | mittel | README nennt DNS-Empfänger und Filtergrenzen nicht | Abschnitt „DNS: wer sieht was“, Hinweis in der VPN-Verwaltung | behoben in v2.1 |
| F-09 | niedrig | Begleitdokumente auf altem Stand | nachgeführt, Abgleichtest | behoben in v2.1; Doku-Tests |
| F-10 | niedrig | unnötiger Dauertakt (nft, systemctl) | nur bei Änderung schreiben, minütliche Prüfung, gebündelte Dienstprüfung | behoben in v2.1; Labor A (Sets nach jedem Laden) |
| F-11 | niedrig | AudioTeppich-Proxy erlaubt `Origin: null` | `null` nur noch mit instanzeigenem Schlüssel | behoben in v2.1; Labor A (Origin null nur mit Schlüssel) |
| F-12 | info | Nextcloud ohne Egress-Sperre | Sperre, wenn der Labortest besteht | behoben in v2.1; Labor A (Nextcloud läuft ohne Netz) |

Optimierungen: O-01 (kleinere Caches) nicht in v2.1 – auf 4 GB ist genug Luft, das
Risiko für die Antwortzeiten bringt keinen Sicherheitsgewinn. O-02 entspricht F-10.
O-03 (Etherpad im Leerlauf stoppen) und O-04 (Volumes erst bei Bedarf) entfallen; auch
das Review führt sie nur als freiwillige Punkte niedrigster Priorität, und mit
500-MB-Volumes ist der Gewinn von O-04 gering. O-05 (Komponentenwahl für 2 GB) wird
mit dem 2-GB-Messlauf dokumentiert.

## 23.12.2026 – v2.3 – DeepSeek V4.1 Flash 1214

Bericht: [2026-12-23_v2.3_DeepSeek-V4.1-Flash-1214.pdf](2026-12-23_v2.3_DeepSeek-V4.1-Flash-1214.pdf)
(21 Seiten; den Prüfer nennt nicht der Bericht, sondern der Herausgeber). Geprüft: Commit `3c3d2a0` (Tag v2.3).
Art: Quelltext, veröffentlichte Dateien und lokale Labor-VMs mit Testbuild; Nextcloud,
Fehlerinjektion bei Update und Wiederherstellung sowie echte Gegenstellen im Netz
waren nicht Teil der dynamischen Tests.

Ergebnis: ein kritischer, vier hohe, 18 mittlere und 14 niedrige Befunde. Wir haben
jeden am Code nachvollzogen; K-1, E-1 und E-2 haben wir zusätzlich auf einem echten
v2.3-Server im Labor nachgestellt (Teil `n` in
[docs/v2.4/labor](../docs/v2.4/labor/README.md)), alle drei gelangen. Den Kern
teilen wir fast überall. Wo wir abweichen, steht es in der Tabelle. Umsetzung in v2.4,
Einzelheiten in [docs/v2.4/planung.md](../docs/v2.4/planung.md), Nachweise in
[release-notes/v2.4.md](../release-notes/v2.4.md) und
[docs/v2.4/labor](../docs/v2.4/labor/README.md).

| Befund | Schwere | Thema | Unsere Bewertung | Stand |
|---|---|---|---|---|
| K-1 | kritisch | Root folgt Symlink im Sicherungsverzeichnis | geteilt; dieselbe Klasse fanden wir an zwei weiteren Stellen (E-1, E-2) | behoben in v2.4; Labor c und Gegenprobe auf v2.3 |
| H-1 | hoch | fw-admin kann Sicherungen an eigenen Schlüssel ausleiten | im Kern geteilt; ein eigenes Konto für den Vollbackup-Socket halten wir für unnötig, weil der Strom schon verschlüsselt ist, sobald der Empfänger nicht mehr austauschbar ist. Diesen setzt jetzt nur noch ein Root-Befehl | behoben in v2.4; Labor c |
| H-2 | hoch | abgebrochenes Update wird nach Neustart nicht zurückgenommen | geteilt | behoben in v2.4; Labor g (Stromausfall und SIGKILL im Update) |
| H-3 | hoch | Wiederherstellung nicht atomar | geteilt; übersprungene Administratoren meldet die Rollenprüfung danach als Fehler, sie bleiben also nicht unbemerkt | behoben in v2.4; Labor d (Abbruch bei drei Komponenten) |
| H-4 | hoch | Etherpad ohne Datenbank-Checkpoint | geteilt; verletzt SPEC 17.4 | behoben in v2.4; Tests |
| M-1 | mittel | DMARC mit mehreren From-Angaben umgehbar | geteilt; ein einzelnes unlesbares From wird mitbehandelt | behoben in v2.4; Tests |
| M-2 | mittel | MTA-STS bei Fehlern ohne Cache | nur für DNS-Fehler geteilt; scheitert der HTTPS-Abruf und fehlt ein Cache, verlangt RFC 8461 Abschnitt 3.3 die normale Zustellung | DNS-Teil behoben in v2.4; Tests |
| M-3 | mittel | XMPP-PIN-Grenzen durch Nebenläufigkeit umgehbar | geteilt | behoben in v2.4; Tests |
| M-4 | mittel | IMAP-/Submission-Anmeldegrenzen fehlen | geteilt; verletzt SPEC 7.5 | behoben in v2.4; Labor e (amd64 und ARM) |
| M-5 | mittel | Manifestfelder ohne Wirkung | geteilt | behoben in v2.4; Tests |
| M-6 | mittel | Checkpoints werden nur nach erfolgreicher Wartung entfernt | geteilt | behoben in v2.4; Tests |
| M-7 | mittel | Grenzen beim Lesen von Vollbackups | geteilt | behoben in v2.4; Tests |
| M-8 | mittel | Rückschrittschutz beim Installer von Hand | geteilt; der automatische Updater ist nicht betroffen | behoben in v2.4; Tests |
| M-9 | mittel | Integritätsprüfung der Konten unvollständig | geteilt; verletzt SPEC 16.5 | behoben in v2.4; Labor f |
| M-10 | mittel | `platte.enospc` für zu viele Konten | geteilt; kein Aufrufer gefunden, deshalb eher entfernen | behoben in v2.4; Tests |
| M-11 | mittel | Warnmail als freier Text an den Broker | geteilt | behoben in v2.4; Tests |
| M-12 | mittel | Tor-DNS teilt den Handler mit Port 53 | geteilt | behoben in v2.4; Tests |
| M-13 | mittel | 10 statt 20 VPN-Anbieterwege | geteilt; Funktionsfehler | behoben in v2.4; Tests |
| M-14 | mittel | Fehler beim Setzen der Sets verhindert Entzug von Geräten | geteilt | behoben in v2.4; Tests |
| M-15 | mittel | fehlender Anbieterzustand gilt als leer | geteilt | behoben in v2.4; Tests |
| M-16 | mittel | angehaltene Dienste nach Absturz einer Sicherung | geteilt | behoben in v2.4; Labor d |
| M-17 | mittel | npm-Pakete mit bekannten Lücken | geteilt; Bibliotheken angehoben, soweit es eine behobene Version gibt, die übrigen mit den gesperrten Funktionen (DOCX-Export, HTML-Import) aus dem Bündel entfernt; dazu das Bauwerkzeug pnpm (GHSA-jg5c-8mvg-5wph) | behoben in v2.4; Bündel ohne bekannte Lücke, Editor in Labor f |
| M-18 | mittel | Testabdeckung `internal/progress` | teilweise; die CI scheitert daran nicht, der Lauf des Tags v2.3 ist auf amd64 und ARM grün | behoben in v2.4; Tests |
| N-1 bis N-7 | niedrig | Archivprüfung, Anmeldenamen, Bestätigungen, Wettläufe, Fristen | geteilt | behoben in v2.4; Tests |
| N-8 | niedrig | IPv6-Reste bei abgeschaltetem IPv6 | teilweise; Prosody wird gebunden, eine pauschale IPv6-Sperre im VPN muss erst gegen den DNS-Weg über die ULA geprüft werden | behoben in v2.4; Tests |
| N-9 bis N-13 | niedrig | Endpunkte, Dateirechte, Reste nach Abwahl, Produktname auf Tor-Seiten | geteilt | behoben in v2.4; Labor b (NAT64) und f (Abwahl), sonst Tests |
| N-14 | Hinweis | Sammelpunkt | teilweise; das Beheben-Kennzeichen für fw-admin bleibt, weil SPEC 16.5 es verlangt | behoben in v2.4; Tests |

Eigene Funde bei der Nachprüfung:

| Fund | Schwere | Thema | Beleg | Stand |
|---|---|---|---|---|
| E-1 | kritisch | Der Installer setzt als root Besitzer und Rechte von `postfaecher` und `zugaenge` in einem Verzeichnis, das `fw-maild` gehört, und folgt dabei Symlinks. Jeder Installerlauf, auch das automatische Update, löst es aus. | Code; im Labor auf v2.3 nachgestellt: eine fremde Datei von root gehörte danach `fw-maild` | behoben in v2.4; Labor c und Gegenprobe auf v2.3 |
| E-2 | hoch | Die Wiederherstellung von Etherpad schreibt als root über einen vorhersehbaren Namen im Verzeichnis von `fw-etherpad` und folgt Symlinks. | Code; im Labor auf v2.3 nachgestellt: eine fremde Datei von root wurde überschrieben und gehörte danach `fw-etherpad` | behoben in v2.4; Labor c und Gegenprobe auf v2.3 |
| E-4 | hoch | Beim Bereitstellen einer Wiederherstellung legt root Ordner und Dateien in Verzeichnissen von Dienstkonten (Mail, Nextcloud) über Pfade an und folgt dabei Symlinks. | Code | behoben in v2.4; Tests, Wiederherstellungen in Labor c und d |
| E-3 | niedrig | Die feste Hostliste der Mail-Autokonfiguration kennt `lernen`, `tor` und `xmpp` nicht. | Code | behoben in v2.4; Tests |

Anmerkungen zu einzelnen Befunden:

- **M-6, Verschlüsselung der Checkpoints:** nicht umgesetzt. SPEC 17.4 erlaubt sie, verlangt
  sie aber nicht. Der Schlüssel läge auf derselben Platte wie die Checkpoints und schützte
  deshalb vor keinem der beschriebenen Angriffe; beide liest nur root. Kürzer aufbewahrt
  werden sie jetzt immer, auch ohne Wartungslauf.
- **N-14, `mail.autoconfig`:** nimmt nur Namen an, für die der Server selbst ein geprüftes
  Zertifikat geholt hat; hier war nichts zu ändern.
- **N-14, `basishost-pruefen.sh`:** gehört zum abgeschlossenen S1-Labor und bleibt als
  historischer Nachweis unverändert.

## 26.12.2026 – v2.6 – GPT-6 (OpenAI Codex)

Bericht: [2026-12-26_v2.6_GPT-6.pdf](2026-12-26_v2.6_GPT-6.pdf) (9 Seiten). Geprüft:
Freigabe v2.6 (Commit `1f61fcd`) und Hauptzweig `da125e4`. Art: KI-gestützte Prüfung mit
eigenen Labor-VMs (Installation, Neustarts, Sicherung und Wiederherstellung, GPS über die
laufende Webanwendung) und Abgleich aller 20 veröffentlichten Dateien. Ausdrücklich nicht
geprüft: Angriffe, Isolation der Dienste, IPv6, DNS- und VPN-Lecks, Updates mit
veränderten Paketen, Dauerlast.

Ergebnis: kein kritischer, ein hoher, drei mittlere und vier niedrige Befunde, dazu zwei
Hinweise. Alle haben wir am Code nachvollzogen und teilen sie; bei H01 reicht die Ursache
weiter als beschrieben. Umsetzung in v2.7, Einzelheiten in
[docs/v2.7/planung.md](../docs/v2.7/planung.md), Nachweise in
[release-notes/v2.7.md](../release-notes/v2.7.md) und
[docs/v2.7/labor](../docs/v2.7/labor/README.md).

| Befund | Schwere | Thema | Unsere Bewertung | Stand |
|---|---|---|---|---|
| H01 | hoch | Vollinstallation bricht beim Entpacken von Nextcloud ab | geteilt; die Vermutung zur Ursache stimmt. `nextcloud.Aufraeumen` löscht jedes Verzeichnis `*.neu`, der Jobausführer läuft minütlich, und der Installer sperrte ihn nicht. Auf unseren schnelleren Rechnern blieb das Entpacken unter einer Minute | behoben in v2.7 mit gemeinsamer Sperre und Abhilfetext; Labor g (Gegenprobe v2.6) und i |
| M01 | mittel | Ausnahmen des Vollbackups | geteilt; die Ausnahmen selbst bleiben Absicht | behoben in v2.7; Hinweis neben dem Vollbackup und im README, Tests |
| M02 | mittel | GPS-Link zeigt spätere Positionen | geteilt; das Verhalten ist gewollt, die Bezeichnung war missverständlich | behoben in v2.7; Tests |
| M03 | mittel | Schlussmeldung ohne XMPP-Ports | geteilt | behoben in v2.7; Test gegen die nftables-Regel, Labor i |
| N01 | niedrig | „heruntergeladen“ | geteilt; zusätzlich merkt sich der Server die letzte bestandene Prüfung eines Archivs | behoben in v2.7; Labor s |
| N02 | niedrig | Zählung der Vorprüfung | geteilt | behoben in v2.7; Tests |
| N03 | niedrig | Zahl der Verwaltungszugänge | geteilt; mit Nextcloud sind es bis zu sechs Startpasswörter | behoben in v2.7; Test, Labor i |
| N04 | niedrig | Speichergrößen in der SPEC | geteilt; dabei fiel auch eine falsche Schrittweite beim Vergrößern auf | behoben in v2.7; Test |
| Hinweis | – | Selbsttest wartet ohne Meldung | geteilt; Ursache geklärt: Aufträge laufen nacheinander, davor lud die Karte von GPS | behoben in v2.7; Labor s |
| Hinweis | – | Notfall ohne die betreuende Person | geteilt | Checkliste im README; durchspielen kann sie nur der Betreiber |

Eigene Funde bei der Nachprüfung:

| Fund | Schwere | Thema | Stand |
|---|---|---|---|
| E-1 | mittel | Ein von Hand gestarteter Installer konnte neben Debian-, Nextcloud- und eigenen Updates laufen und neben einer Wiederherstellung; der gelesene Installationszustand konnte dabei veralten | behoben in v2.7; Labor s |
| E-2 | niedrig | Fehler ohne eigene Abhilfe nannten nur die Ursache (SPEC 9.3) | behoben in v2.7; Test |
| E-3 | niedrig | Die Abschlusszeile nannte Nextcloud auch ohne Nextcloud | behoben in v2.7 |
| E-4 | niedrig | `systemd-timesyncd` blieb als fehlgeschlagen stehen, weil sein Watchdog erst nach dem Zurücksetzen zuschlug | behoben in v2.7; Labor i |

Offen bleibt, was der Bericht selbst ausnimmt. Eine nächste Prüfung sollte mit Angriffen
auf Anmeldung, Sitzungen, Broker und Dienstgrenzen beginnen.
