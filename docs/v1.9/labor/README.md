# v1.9-Labor: Abnahme in lokalen VMs

Skript für den reproduzierbaren Nachweis der Version v1.9 (SPEC.md 22.3, 26.3).
**Kein Produktcode, nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds;
es wird nichts veröffentlicht (SPEC.md 5.7). Aufbau und Infrastruktur-VM wie im
[S1-Labor](../../s1/labor/README.md), Hilfsprogramme aus dem S3-, S5-, S6- und
[v1.8-Labor](../v1.8/labor/README.md).

Die Abnahme ist vollständig: zwei frische VMs, eine für die Erstinstallation von v1.9
und eine für das Update v1.8 → v1.9. [anbieter-vm.sh](anbieter-vm.sh) bildet einen
VPN-Anbieter mit fünf WireGuard-Servern nach (NAT ins Internet über den
QEMU-Uplink). Server 5 ist zum Kunden hin auf 8 Mbit/s gedrosselt.

```sh
R=~/.cache/fw-labor
docs/s1/labor/vm.sh start s1-netz 1024 2240 8 198.51.100.2 198.51.100.3
PATH=$R/node/node-v26.15.0-linux-x64/bin:$PATH docs/s1/labor/testbuild.sh v1.9 $R/v19/freigabe-v1.9
# v1.8 aus dem v1.8-Labor (derselbe Testschlüssel)
docs/v1.9/labor/abnahme.sh $R/v18/freigabe-v1.8 $R/v19/freigabe-v1.9 a
docs/v1.9/labor/abnahme.sh $R/v18/freigabe-v1.8 $R/v19/freigabe-v1.9 b
```

Die VMs brauchen Zugang zu download.nextcloud.com und apps.nextcloud.com. Die
Anbieter-VM braucht Zugang zu speed.cloudflare.com: Die Speedtests laden echt von
Cloudflare, je Messung höchstens 25 MB. Uhrzeiten und Fristen werden nicht abgewartet
(SPEC.md 22.4). Die Pause von 20 bis 90 Minuten zwischen zwei Speedtest-Runden
ersetzt nur ein Testbuild durch eine feste Pause von 30 Sekunden. Dafür setzt das
Skript `systemctl set-environment FW_LABOR_SPEEDTEST_PAUSE=30s` und startet den
WireGuard-Adapter neu; ein Releasebuild liest die Variable nie. Zeitliche Grenzfälle
prüfen Unit-Tests mit eingestellter Uhr:

- Pause und Planung der Runden (`internal/vpn/speedtest_test.go`);
- das rollierende 28-Tage-Fenster der Pads
  (`etherpad/ep_familienwoelkchen/test/frist.test.js`);
- Monatswechsel und Aufbewahrung der Mail-Monatssummen (`internal/mail`).

## Was das Skript prüft

| Teil | Nachweis |
|---|---|
| A: Installation | v1.9 frisch, Exitcode 0 |
| A: Maskierte Adressen (T62) | Impressum mit Mailadresse und alle Seiten der Lernspiele: keine Adresse mit `@` im ausgelieferten HTML, ausgeschriebene Form vorhanden, keine Platzhalter; die Stilvorlagen von Startseite und `lernen.` setzen das `@` ein |
| A: Pads (11.3) | Plugin 0.3.0. Aufrufe vom selben Tag stehen sofort in der Topliste, Zeitraum heute minus 27 Tage bis heute |
| A: Mail (15.4) | Zustellsummen über die Operation der Protokollauswertung landen im laufenden Monat bei Server und Domain; fremde Adressen nicht. Verlauf über 21 Monate |
| A: DNS (13.3) | Ein Gerät fragt sechs Namen. Die 336 Stundensummen aller Geräte enthalten sie und ergeben zusammen die 14-Tage-Summe |
| A: Speedtests (12.5, T63) | Fünf Verbindungen mit Namen, ungültiger Name abgelehnt, Umbenennen. Eine Runde misst alle fünf; bei jedem Anbieter-Server kommt mindestens 1 MB an, die Messung lief also durch ihren Tunnel. Die gedrosselte Verbindung wird gemieden, auch nach einem Neustart des Adapters. Neue Anbieter-Geräte bekommen sie nicht. Mit vier Verbindungen wird nicht gemessen und keine gemieden |
| B: Update | v1.8 mit Padaufrufen, einer Anbieter-Verbindung und Mailzählern; Update auf v1.9 läuft durch. Topliste mit Zeitraum, die alten Monatszähler beginnen neu, neue Aufrufe zählen sofort. Mail-Verlauf da und füllt sich. Die Anbieter-Verbindung läuft ohne Namen weiter |
| Betrieb | Neun AppArmor-Profile erzwingend. Selbsttest und Integritätsprüfung ohne Befund, keine AppArmor-Verweigerungen, keine Ausfallmeldung |

Die Oberflächen sind mit Unit-Tests und in Chromium als lokale Vorschau geprüft:
Schaubilder für Mail und DNS-Filter in allen drei Erscheinungsbildern, Kfz-Kosten und
Zählerstände mit alten und neuen Dateien. Die Verwaltungsseiten verlangen im Labor
eine Anmeldung mit zweitem Faktor; deshalb prüft das Skript ihre Daten an den
Sockets, wie die Verwaltung sie abruft.

Ergebnis: [abnahme-ergebnis.txt](abnahme-ergebnis.txt).

Abnahme der veröffentlichten Dateien (SPEC.md 26.3, Teil 2):
[abnahme-veroeffentlicht.txt](abnahme-veroeffentlicht.txt).
