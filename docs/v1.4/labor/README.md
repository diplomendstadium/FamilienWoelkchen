# v1.4-Labor: Abnahme in lokalen VMs

Skripte für die reproduzierbaren Nachweise der Version v1.4 (SPEC.md 22.3, 26.3).
**Kein Produktcode, nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds;
es wird nichts veröffentlicht (SPEC.md 5.7). Aufbau und Infrastruktur-VM wie im
[S1-Labor](../../s1/labor/README.md), Hilfsprogramme aus dem S3- und S6-Labor.

```sh
R=~/.cache/fw-labor/v14
docs/s1/labor/vm.sh start s1-netz 1024 2240 8 198.51.100.2 198.51.100.3
# Infrastruktur einrichten (Pebble, Labor-CA, Zone) wie im S1-Labor beschrieben
docs/s1/labor/labor-profil.sh s1-netz ~/.cache/fw-labor/s2/testlabor.json
docs/s1/labor/testbuild.sh v1.4 $R/freigabe-v1.4
UPDATE_FROM=v1.4 docs/s1/labor/testbuild.sh v1.5 $R/freigabe-v1.5
REF=v1.3 docs/s1/labor/testbuild.sh v1.3 $R/freigabe-v1.3
docs/v1.4/labor/abnahme.sh $R/freigabe-v1.4 $R/freigabe-v1.5 $R/freigabe-v1.3
docs/v1.4/labor/bilder.sh $R/bilder   # Bildschirmfotos für das README
```

Das Debian-Abbild kommt aus einem datierten Verzeichnis von
`https://cloud.debian.org/images/cloud/trixie/` und wird gegen `SHA512SUMS` geprüft
(`curl -L`: die Server leiten auf Spiegel um). Für das Etherpad-Bündel braucht der
Wirt Node.js 26 im `PATH` (offizielles Archiv von nodejs.org, gegen `SHASUMS256.txt`
geprüft).

`v1.5` ist ein reiner Labor-Testbuild desselben Codes. Er dient als höhere Freigabe
für das Update aus dem Adminbereich und wird nie veröffentlicht. `TEILE="1 A 2"`
wählt Teile; Teil A braucht die Instanz aus Teil 1. Uhrzeiten und Fristen werden
nicht abgewartet (SPEC.md 22.4): Wechsel nach zwei Stunden im Ruhezustand,
Übernahme nach Neustart, Warnung nach zehn Minuten und Ereignis nach einer Stunde
prüft `internal/vpn/anbieter_test.go` mit eingestellter Uhr und festem Zufall. Echt
abgewartet werden nur die drei Minuten ohne Handshake, nach denen Geräte einer
gestörten Verbindung ausweichen.

## Aufbau

```text
s1-netz 198.51.100.2/.3                    v14-ziel 198.51.100.10
  Netznamensräume a–d (Testgeräte) ── WireGuard ──▶ wg-fw ─┬─ direkt ins Netz (normale Geräte)
  Echo 198.51.100.2:8081 (meldet Absender)                  ├─ wg-fw-anb1 ─┐
  TCP-Echo 198.51.100.3:7000                                └─ wg-fw-anb2 ─┤ (Anbieter-Geräte)
  Freigabeserver :8080, Testzone, Pebble                                   │
                                           v14-anb 198.51.100.20/.21 ◀─────┘
                                             wg1 10.99.0.1 :51821, Ausgang .20
                                             wg2 10.98.0.1 :51822, Ausgang .21
                                             dnsmasq nur in den Tunneln:
                                             nur-beim-anbieter.test → 192.0.2.77
```

Der Echo-Server zeigt, über welche Verbindung ein Gerät ins Netz geht: Verbindung 1
erscheint als `198.51.100.20`, Verbindung 2 als `198.51.100.21`, direkt als
`198.51.100.10`. Das Protokoll des DNS-Servers beim Anbieter nennt die
Tunneladresse der Verbindung, über die eine Anfrage kam.

## Was das Skript prüft

| Teil | Nachweis |
|---|---|
| 1 Installation | frische Installation v1.4, acht AppArmor-Profile erzwingend, Selbsttest ohne Problem |
| 1 Startseite (10.1, T50) | von außen rote Anzeige mit Tor-Hinweis auf Startseite, Sonstiges und Impressum; Fußleiste mit Impressum, `v1.4` und Quelltext/GitHub (neuer Tab), ohne Skript; `index.vpn.html` von außen 404; `Cache-Control: no-store`; aus dem VPN grüne Anzeige |
| 1 Nextcloud (10.2, T51) | Anmeldeseite mit Name, Akzentfarbe im Theme, Hintergrund und Logo als SVG, Favicon als PNG, Stand vermerkt, keine Zusatz-App; zweiter Aufruf von `install` und Update lassen den Cachebuster unverändert |
| 1 DNS-Filter (13.1) | L8 vorhanden und aktiv, Piraterie-Seite aus dem VPN NXDOMAIN |
| 1 Werkzeuge, Impressum, Mail | wie v1.3, Rückweg „← FamilienWölkchen“ |
| 1 Versandgrenzen (15.3, T18) | Postfach mit Grenze 2 über Submission: gemischte Mail zählt nach außen, dritte externe 451, gemischte Mail danach nur intern zugestellt, sechs Mails im Server, danach alles 451 |
| 1 Update aus dem Adminweg (18.4, T48) | v1.4 → v1.5 über den Job mit Wartungsseite und Neustart; Fußleiste zeigt `v1.5` |
| A Anbieter (12.5, T47) | PostUp abgelehnt; Moduswechsel ohne Verbindung abgelehnt; zwei Verbindungen, doppelte abgelehnt, zehn möglich, elfte abgelehnt; drei Anbieter-Geräte je mit der Adresse ihrer Verbindung; DNS über den Server der eigenen Verbindung; Sperrliste, Server, Podcast-Abruf und grüne Anzeige; kein IPv6; Schlüssel nicht in Status-API und Journal; Ausweichen bei gestopptem Server und blockiertem Endpunkt ohne direkten Weg; Störungen im Ziel (Schnittstelle, Regeln, Route, nft-Tabelle, Firewall neu geladen) ohne direkten Weg; Mitschnitt am äußeren Interface sauber; Neustart des Adapters übernimmt die Zuweisung; Neustart des Servers; Wechsel anbieter → normal trennt; entfernte Verbindung: Geräte sofort über die andere; letzte entfernt: gesperrt |
| 2 v1.3 → v1.4 | v1.3 mit einer Anbieter-Verbindung und Anbieter-Gerät; Update im Terminal; Verbindung 1 übernommen, `wg-fw-anb` und Tabelle 51821 abgebaut, Gerät weiter über den Anbieter; L8 ergänzt; Startseite mit Fußleiste; Erscheinungsbild gesetzt; Selbsttest, Integritätsprüfung, AppArmor |

Ergebnis des Laufs: [abnahme-ergebnis.txt](abnahme-ergebnis.txt).
Abnahme der veröffentlichten Freigabe in einer frischen VM (SPEC.md 26.3):
[abnahme-veroeffentlicht.txt](abnahme-veroeffentlicht.txt).

`bilder.sh` nimmt nach der Abnahme die Bildschirmfotos unter `docs/bilder/` auf:
Chromium läuft headless auf der Infrastruktur-VM (die grüne Startseite im
Netznamensraum des VPN-Geräts a), die Seiten der Verwaltung holt `bilder.py` mit
eigener Anmeldung (Erstwechsel und TOTP mit `oathtool`) und speichert sie mit
eingebettetem Stylesheet. Für das Repository werden die Bilder auf 256 Farben
reduziert (`magick BILD -strip -colors 256 PNG8:ZIEL`).
