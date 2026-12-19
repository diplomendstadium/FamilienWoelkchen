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
in [docs/v2.1/planung.md](../docs/v2.1/planung.md).

| Befund | Schwere | Thema | Entscheidung | Stand |
|---|---|---|---|---|
| F-01 | hoch | Speicherplan ohne Volumes von Tor-Freigaben und XMPP | Plan aus der Komponentenwahl berechnen, alle Volumes vor Nextcloud prüfen und anlegen, Test aller Kombinationen | v2.1 |
| F-02 | hoch | 2-GB-Unterstützung nicht nachgemessen, falscher Vorprüfungstext | Text aus der Regel ableiten, 2-GB-Messlauf in der Laborabnahme | v2.1 |
| F-03 | mittel | 1-GB-Datei passt nicht ins 1-GB-Volume | Höchstgröße folgt dem freien Platz, Browser prüft vor der Verschlüsselung | v2.1 |
| F-04 | mittel | 30-s-Frist bricht langsame Uploads ab | eigene Fristen für Teil-Uploads, Drosseltest | v2.1 |
| F-05 | mittel | Mailverwaltung kann über neue Zugänge alle Mails lesen | ehrlich dokumentieren; maild begrenzt neue Zugänge und meldet jeden | v2.1 |
| F-06 | mittel | kein CI, kein Race-Lauf, geringe Abdeckung rootnaher Pakete | GitHub Actions, `-race`, Abdeckungs-Sperrklinke, gezielte Tests | v2.1 |
| F-07 | mittel | SPEC mit veralteten und prozessbezogenen Angaben | Prozess nach PROZESS.md, Angaben berichtigt, Abgleichtest | v2.1 |
| F-08 | mittel | README nennt DNS-Empfänger und Filtergrenzen nicht | Abschnitt „DNS: wer sieht was“, Hinweis in der VPN-Verwaltung | v2.1 |
| F-09 | niedrig | Begleitdokumente auf altem Stand | nachgeführt, Abgleichtest | v2.1 |
| F-10 | niedrig | unnötiger Dauertakt (nft, systemctl) | nur bei Änderung schreiben, minütliche Prüfung, gebündelte Dienstprüfung | v2.1 |
| F-11 | niedrig | AudioTeppich-Proxy erlaubt `Origin: null` | `null` nur noch mit instanzeigenem Schlüssel | v2.1 |
| F-12 | info | Nextcloud ohne Egress-Sperre | Sperre, wenn der Labortest besteht | v2.1 |

Optimierungen: O-01 (kleinere Caches) nicht in v2.1 – auf 4 GB ist genug Luft, das
Risiko für die Antwortzeiten bringt keinen Sicherheitsgewinn. O-02 entspricht F-10.
O-03 (Etherpad im Leerlauf stoppen) und O-04 (Volumes erst bei Bedarf) entfallen; auch
das Review führt sie nur als freiwillige Punkte niedrigster Priorität, und mit
500-MB-Volumes ist der Gewinn von O-04 gering. O-05 (Komponentenwahl für 2 GB) wird
mit dem 2-GB-Messlauf dokumentiert.
