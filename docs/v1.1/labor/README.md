# v1.1-Labor: Abnahme in lokalen VMs

Skript für die reproduzierbaren Nachweise der Version v1.1 (SPEC.md 22.3, 26.3).
**Kein Produktcode, nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds;
es wird nichts veröffentlicht (SPEC.md 5.7). Aufbau und Infrastruktur-VM wie im
[S1-Labor](../../s1/labor/README.md), Hilfsprogramme aus dem S3- und S6-Labor.

```sh
docs/s1/labor/testbuild.sh v1.1 ~/.cache/fw-labor/v11/freigabe-v1.1
UPDATE_FROM=v1.1 docs/s1/labor/testbuild.sh v1.2 ~/.cache/fw-labor/v11/freigabe-v1.2-test
docs/s1/labor/vm.sh start s1-netz 1024 2240 8 198.51.100.2 198.51.100.3
docs/v1.1/labor/abnahme.sh ~/.cache/fw-labor/v11/freigabe-v1.1 ~/.cache/fw-labor/v11/freigabe-v1.2-test
```

Warnmails gehen erst ab 08:00 Uhr (Europe/Berlin) hinaus (SPEC.md 15.2). Läuft die
Abnahme früher, prüft sie, dass trotz fälliger Warnung keine hinausgeht, und meldet die
Warnmails als offen; ab 08:00 Uhr prüft
`NUR_WARNMAILS=1 docs/v1.1/labor/abnahme.sh …` auf derselben Ziel-VM nur noch sie.
Für v1.1 lief dieser Nachlauf einmalig am Morgen nach dem Hauptlauf. Künftige
Abnahmen warten nicht mehr auf Uhrzeiten: Zeitgesteuertes prüfen Unit-Tests mit
eingestellter Uhr (SPEC.md 22.4), hier `internal/mail/postfachwarnung_test.go`.

`v1.2` ist hier nur die Versionsnummer eines Labor-Testbuilds desselben Programmstands,
um den Updatepfad zu prüfen; sie verbraucht keine Produktversion (SPEC.md 5.7).

## Was das Skript prüft

| Teil | Nachweis |
|---|---|
| Hoster-Schutz (9.4) | vor der Installation absichtlich eingespielter `qemu-guest-agent` ist danach entfernt und maskiert, `/etc/cloud/cloud-init.disabled` besteht |
| Startseite und Werkzeuge (10.1) | von außen: Link „Quelltext/GitHub“, „Sonstiges“, ohne die gestrichene Fußzeile; fünf Werkzeuge mit VPN-Hinweis; jede Werkzeugdatei byte-genau gleich dem Repository; eigene CSP nur unter `/werkzeuge/`; andere PHP-Dateien 404 |
| Podcast-Abruf (10.1) | von außen 403 mit Hinweis und ohne PHP-Quelltext; aus einem WireGuard-Gerät (Netznamensraum auf der Infrastruktur-VM) wird eine Datei durchgereicht; Ziele im eigenen Netz werden abgewiesen; Pool läuft als `fw-podcast` |
| Integritätsprüfung (16.5) | frische Installation ohne Befund; simulierter Einbruch (fremde SUID-Datei in `/var/tmp`, zweites UID-0-Konto, fremder SSH-Schlüssel) ergibt Exitcode 3, die festen Befunde und `INTEGRITAET_AENDERUNG/ssh`; nach Bereinigung lösen sich die festen Befunde |
| Selbsttest (16.2) | Prüfung „Kein Zugriff des Hosters“ in Ordnung, Podcast-Dienst läuft |
| Unerwarteter Neustart (16.5) | vorher keine Meldung, nach `systemctl reboot` `SYSTEM_NEUSTART_UNERWARTET` |
| Update (18.2) | über einen lokalen Freigabeserver auf den Testbuild `v1.2`; danach Integritätsprüfung ohne Befund und Freigabe gleich dem signierten Manifest |
| Warnmails (15.2) | vor 08:00 Uhr keine Warnmail; ab 08:00 Uhr zwei 10-MB-Postfächer: eines zu etwa 60 Prozent gefüllt erhält per LMTP die Warnmail mit Belegung, Mailzahl, Obergrenze und Erklärung, auch nach erneutem Start des Maildienstes keine zweite; eines über dem Kontingent erhält die Warnung über die Ablage am Kontingent vorbei |

Der geplante Neustart nach Updates (kein Alarm) ist mit einem Unit-Test
(`cmd/familienwoelkchen/integritaet_test.go`) geprüft, weil ein echtes Kernel-Update
im Labor nicht planbar ist.

| Datei | Zweck |
|---|---|
| `abnahme.sh` | gesamte v1.1-Abnahme in einem Lauf |
| `abnahme-ergebnis.txt` | Ausgabe des abschließenden Laufs mit Nachlauf ab 08:00 Uhr |
