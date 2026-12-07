# v1.3-Labor: Abnahme in lokalen VMs

Skripte für die reproduzierbaren Nachweise der Version v1.3 (SPEC.md 22.3, 26.3).
**Kein Produktcode, nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds;
es wird nichts veröffentlicht (SPEC.md 5.7). Aufbau und Infrastruktur-VM wie im
[S1-Labor](../../s1/labor/README.md), Hilfsprogramme aus dem S3- und S6-Labor.

```sh
R=~/.cache/fw-labor/v13
docs/s1/labor/testbuild.sh v1.3 $R/freigabe-v1.3
docs/s1/labor/testbuild.sh v1.4 $R/freigabe-v1.4
REF=v1.2 docs/s1/labor/testbuild.sh v1.2 $R/freigabe-v1.2
docs/s1/labor/vm.sh start s1-netz 1024 2240 8 198.51.100.2 198.51.100.3
docs/v1.3/labor/abnahme.sh $R/freigabe-v1.3 $R/freigabe-v1.4 $R/freigabe-v1.2
```

`v1.4` ist ein reiner Labor-Testbuild desselben Codes. Er dient als höhere Freigabe,
damit Teil 1 ein Update aus einer v1.3-Instanz über den Job des Adminbereichs
prüfen kann: Nur ab v1.3 schreibt der Jobausführer die Wartungsseite. Er wird nie
veröffentlicht. `TEILE="1 A 2"` wählt Teile; Teil A braucht die Instanz aus Teil 1.
Uhrzeiten und Fristen werden nicht abgewartet (SPEC.md 22.4): Warnung nach zehn
Minuten und Ereignis nach einer Stunde ohne Handshake prüft
`internal/vpn/anbieter_test.go`, die Uhrzeit im Empfangsvermerk
`internal/mail/vermerk_test.go`.

## Aufbau

```text
s1-netz 198.51.100.2/.3                    v13-ziel 198.51.100.10
  Netznamensräume a, b (Testgeräte) ── WireGuard ──▶ wg-fw ─┬─ direkt ins Netz (normale Geräte)
  Echo 198.51.100.2:8081 (meldet Absender)                  └─ wg-fw-anb ─┐  (Anbieter-Geräte)
  TCP-Echo 198.51.100.3:7000                                               │
  Freigabeserver :8080, Testzone, Pebble     v13-anb 198.51.100.20 ◀───────┘
                                               WireGuard-Server 10.99.0.1, NAT
                                               dnsmasq nur im Tunnel:
                                               nur-beim-anbieter.test → 192.0.2.77
```

Der Echo-Server zeigt, mit welcher Adresse ein Gerät im Netz erscheint: über den
Anbieter `198.51.100.20`, direkt `198.51.100.10`. Den Namen
`nur-beim-anbieter.test` kennt nur der DNS-Server des Anbieters. Ein Mitschnitt am
Labornetz- und Uplink-Interface des Ziels (ohne Promiscuous-Modus, ohne den
verschlüsselten Verkehr zum Anbieter) muss während aller Störungen frei von
Nutzverkehr, Anfragen nach diesem Namen und IPv6 sein.

## Besonderheiten des Labors

- **Mail:** Das Labornetz 198.51.100.0/24 steht tatsächlich in Spamhaus ZEN
  (Antwort 127.0.0.11); Port 25 lehnt Mails von dort zu Recht ab. Die Mailproben
  laufen deshalb auf dem Ziel über 127.0.0.1:25 (Loopback fragt der Filter nicht
  nach) mit einem Absender ohne DMARC-Regel; Absender unter familie.test lehnt die
  strenge DMARC-Regel der Domain zu Recht ab. Den eingehenden Port-25-Nachweis setzt
  das Skript direkt in der Maildatenbank, weil er einen nicht gelisteten Absender
  bräuchte; der ausgehende gelingt gegen die Laborgegenstellen. Die Maileinträge
  der Testzone (MX, SPF, DKIM, DMARC) übernimmt das Skript aus den Sollwerten der
  Mailverwaltung.
- **Wartungsseite:** Die Verwaltungen sind socket-aktiviert. Startet ein Dienst
  während des Updates neu, warten neue Verbindungen am Socket, und Caddy braucht die
  Wartungsseite nicht; die einzige sichtbare Unterbrechung ist der Neustart des
  Servers, in dem auch Caddy steht. Für den Nachweis der Seite hält das Skript
  Socket und Dienst der Adminverwaltung während des Jobs 20 Sekunden an und
  protokolliert auf dem Ziel jede Sekunde, ob der Jobausführer die Seite schreibt.

## Was das Skript prüft

| Teil | Nachweis |
|---|---|
| 1 Installation | frische Installation v1.3, acht AppArmor-Profile erzwingend, Selbsttest ohne Problem |
| 1 Werkzeuge (10.1, T45) | Werkzeuge byte-genau wie im Repository, mit „← Sonstiges“, ohne externe Quellen; Zählerstände ohne automatischen Ladeversuch; Manifeste als `application/manifest+json` mit „FamilienWölkchen · NAME“, eigenem Geltungsbereich und Symbolen 192/512; Service Worker ohne Cache; Podcast-Abruf von außen 403 |
| 1 Impressum | Knopf auf Startseite und Sonstiges, Standardtext, Betreibertext mit HTML als Text, über 4000 Zeichen abgelehnt, nach dem Update unverändert |
| 1 Empfangsvermerk (15.2, T46) | Mail über Port 25 (Loopback) an einen Alias: Vermerk im Klartext und als Kopfzeile; zwei Aliase und ein Alias-Postfach in einer Mail: beide Aliase genannt, das Postfach nicht, das Postfach erhält die Mail unverändert; Port 25 ohne DSN, ORCPT abgelehnt; Einlieferung aus dem gelisteten Labornetz von ZEN abgewiesen |
| 1 DNS-Cache (15.1, T49) | TXT-Eintrag mit TTL 3600 geändert: Der Resolver liefert den alten Wert, nach „DNS jetzt prüfen“ sofort den neuen; Leeren für `localhost` abgelehnt; unbound-control ohne Netzadresse |
| 1 VPN | Geräte a und b, Podcast-Abruf aus dem VPN, normales Gerät geht direkt ins Netz |
| 1 Update aus dem Adminweg (18.4, T48) | v1.3 → v1.4 über den Job `update-sofort` (wie der Knopf im Adminbereich), mit Checkpoint und Neustart; der Jobausführer schreibt die Wartungsseite mit Schritt und ohne Version; die Adminadresse wird alle zwei Sekunden abgerufen: bei angehaltener Verwaltung die Wartungsseite, danach die Anmeldeseite ohne Handgriff; `/updates/stand` ohne Anmeldung 401; Integritätsprüfung und Selbsttest danach |
| A Anbieter (12.5, T47) | Konfiguration mit `PostUp` abgelehnt; Moduswechsel ohne Verbindung abgelehnt; Wechsel normal ↔ anbieter trennt bestehende Verbindungen; Anbieter-Gerät erscheint mit der Adresse des Anbieters, DNS nur über dessen Server, Sperrliste wirkt, Server und Podcast-Abruf direkt erreichbar, kein IPv6; normales Gerät unbeeinflusst; privater Schlüssel weder in der Status-API noch im Journal; Störungen: Anbieter gestoppt, Endpunkt blockiert, `wg-fw-anb` gelöscht, beide Routingregeln gelöscht, Tabelle 51821 geleert, nft-Tabelle gelöscht, Firewall neu geladen – jeweils kein direkter Weg und danach selbsttätig wieder über den Anbieter; Neustart; Verbindung entfernt: Gerät gesperrt |
| 2 v1.2 → v1.3 | Update im Terminal, Selbsttest, Integritätsprüfung, Impressum und Manifeste danach, keine AppArmor-Verweigerung |

Nicht im Labor geprüft (Unit-Tests oder offen benannt): IPv6 über einen Anbieter
mit IPv6, Wiederherstellung einer Sicherung mit Anbieter-Verbindung, Tor-Geräte
neben Anbieter-Geräten, Torrent-Regeln für Anbieter-Geräte, die Anzeige der
Updates-Seite im Browser (Skript und Rückfall ohne Skript prüft
`internal/verwaltung/updates_test.go`), signierte Mails und Thunderbird beim
Empfangsvermerk (`internal/mail/vermerk_test.go`), Installation der Werkzeuge als
App in einem echten Browser, echte Verbindungen zu Mullvad und IVPN.

| Datei | Zweck |
|---|---|
| `abnahme.sh` | gesamte v1.3-Abnahme |
| `anbieter-vm.sh` | Anbieter-VM: WireGuard-Server, NAT, DNS nur im Tunnel, Störungen (root) |
| `echo.py` | HTTP-Echo der Absenderadresse |
| `beobachten.sh` | ruft während des Updates die Adminadresse ab |
| `mail-senden.py` | SMTP-Proben gegen Port 25 |
| `vermerk.py` | dekodiert Kopfzeile und ersten Textteil einer zugestellten Mail |
| `txt.py` | TXT-Abfrage beim lokalen Resolver des Ziels (ohne dig) |
| `zone-mail.sh` | Testzone mit Maileinträgen und Cache-Test-Eintrag (Infrastruktur-VM) |
| `seite.sh` | protokolliert die Wartungsseite auf dem Ziel |
| `abnahme-ergebnis.txt` | Ausgabe des abschließenden Laufs |
| `abnahme-veroeffentlicht.txt` | Abnahme der veröffentlichten Freigabe in einer frischen VM (SPEC.md 26.3) |
