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
