# v1.10-Labor: Abnahme in lokalen VMs

Skript für den reproduzierbaren Nachweis der Version v1.10 (SPEC.md 22.3, 26.3).
**Kein Produktcode, nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds;
es wird nichts veröffentlicht (SPEC.md 5.7). Aufbau und Infrastruktur-VM wie im
[S1-Labor](../../s1/labor/README.md), Hilfsprogramme aus dem S3-, S5-, S6-, v1.8- und
[v1.9-Labor](../../v1.9/labor/README.md) (dort auch die Anbieter-VM mit fünf
WireGuard-Servern, Server 5 auf 8 Mbit/s gedrosselt).

Die Abnahme ist vollständig. Sie braucht zwei frische VMs: eine für die
Erstinstallation von v1.10 mit Sicherung und Wiederherstellung, eine für das Update
v1.9 → v1.10. v1.11 ist ein Testbuild desselben Stands. Er dient nur als
bereitliegende Freigabe für den Lückenabgleich und wird nie installiert oder
veröffentlicht. [osv-labor.py](osv-labor.py) bildet die API von osv.dev mit drei
erfundenen Kennungen nach:

- eine für die Go-Standardbibliothek in `net/http` (einkompiliert);
- eine für `golang.org/x/net/html` (nicht einkompiliert);
- eine für das npm-Paket `ws` (Etherpad).

```sh
R=~/.cache/fw-labor
docs/s1/labor/vm.sh start s1-netz 1024 2240 8 198.51.100.2 198.51.100.3
PATH=$R/node/node-v26.15.0-linux-x64/bin:$PATH docs/s1/labor/testbuild.sh v1.10 $R/v110/freigabe-v1.10
PATH=$R/node/node-v26.15.0-linux-x64/bin:$PATH docs/s1/labor/testbuild.sh v1.11 $R/v110/freigabe-v1.11
# v1.9 aus dem v1.9-Labor (derselbe Testschlüssel)
docs/v1.10/labor/abnahme.sh $R/v19/freigabe-v1.9 $R/v110/freigabe-v1.10 $R/v110/freigabe-v1.11 a
docs/v1.10/labor/abnahme.sh $R/v19/freigabe-v1.9 $R/v110/freigabe-v1.10 $R/v110/freigabe-v1.11 b
```

Die VMs brauchen Zugang zu download.nextcloud.com, apps.nextcloud.com und
speed.cloudflare.com. Über Cloudflare laufen die Speedtests des Mixers und der
Testverkehr des Geräts: 20 MB herunter, 5 MB hinauf. Uhrzeiten und Fristen werden
nicht abgewartet (SPEC.md 22.4). Die Pause zwischen zwei Speedtest-Runden setzt der
Testbuild per Umgebung auf 30 Sekunden. Kalendertage, Sommerzeitwechsel und leere
Tage des 28-Tage-Schaubilds prüfen Unit-Tests mit eingestellter Uhr
(`internal/verwaltung/vpnverkehr_test.go`). Dort und in `internal/luecke` liegt auch
der Fall „per Update auf dem Server behebbar“, der eine bereitliegende Freigabe mit
anderen Bestandteilen braucht.

## Was das Skript prüft

| Teil | Nachweis |
|---|---|
| A: Installation | v1.10 frisch, Exitcode 0 |
| A: Etherpad (18.5) | Im Bündel keine Treiber für andere Datenbanken, kein `pac-proxy-agent`, `get-uri`, `basic-ftp`, `degenerator`; `rusty-store-kv` und `ueberdb2` vorhanden. Pads öffnen, Aufrufe gezählt, `pad.` antwortet |
| A: Datenmenge (12.3) | Ein Gerät lädt 20 MB herunter und 5 MB hoch; die anonymen Stundensummen (720 Stunden) steigen in beide Richtungen passend |
| A: Ausgangs-Mixer (12.5) | Fünf Verbindungen; eine Runde misst alle. Weil nicht alle über 100 Mbit/s liegen, wird die gedrosselte Verbindung 5 gemieden. Die Speedtests des Servers erhöhen die Datenmenge der Geräte nicht. Der Selbsttest nennt den VPN-Ausgangs-Mixer |
| A: Wiederherstellung | Kleine Sicherung, Gerät gelöscht, Wiederherstellung bringt Gerät, Datenmenge, Pad und Zähler zurück (vor dem Kandidaten v1.11, denn die Sicherung trägt die höchste geprüfte Freigabe als Versionsuntergrenze ein, SPEC.md 17.5) |
| A: Lückenabgleich (18.5, 16.4) | Funde mit betroffenem Teil (eigene Dienste, Etherpad), der x/net-Fund als ungenutzt, Klasse „version“, Ereignis `LUECKE_GEFUNDEN` mit Parameter. Warnmail im Sammelpostfach mit „Gefunden:“, Teil, Kennungen und „Neue Version … nötig“, ohne den ungenutzten Fund. Danach liegt v1.11 nach einem Wartungslauf als Kandidat bereit, installiert bleibt v1.10; der nächste Abgleich prüft und fragt ihre SBOM ab |
| B: Update | v1.9 mit Pad, Gerät samt Verkehr und Ausgangsverbindung; Update auf v1.10 läuft durch. Verkehr aus v1.9 steht in der Datenmenge. Etherpad ohne Treiber, Pads und Zähler erhalten. Verbindung und Gerät laufen weiter |
| Betrieb | Neun AppArmor-Profile erzwingend. Selbsttest und Integritätsprüfung ohne Befund, keine AppArmor-Verweigerungen, keine Ausfallmeldung |

Die Verwaltungsseiten verlangen im Labor eine Anmeldung mit zweitem Faktor. Das Skript
prüft ihre Daten deshalb an den Sockets, so wie die Verwaltung sie abruft. Die Seiten
selbst (Startseite der VPN-Verwaltung mit Schaubild, Mixer, Updates mit
Lückenabgleich) sind mit Unit-Tests und in Chromium als lokale Vorschau in allen drei
Erscheinungsbildern geprüft.

Ergebnis: [abnahme-ergebnis.txt](abnahme-ergebnis.txt).
