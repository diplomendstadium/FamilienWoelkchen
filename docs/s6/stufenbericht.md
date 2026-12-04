# Stufenbericht S6 – WireGuard und DNS-Filter

Stand: 4. Dezember 2026. Status: **umgesetzt und in lokalen VMs mit Testbuilds geprüft;
vom Herausgeber am 4. Dezember 2026 abgenommen, V-S6-1 bis V-S6-8 wie empfohlen
entschieden.** Noch nichts auf einem vServer geprüft, keine Freigabe.

## Entscheidungen des Herausgebers in dieser Stufe (3. Dezember 2026)

- **V-S5-1 bis V-S5-5** übernommen (SPEC.md 3.3.1, 11.1 bis 11.3, 17.1, 17.4, 26.2).
- **Schlüssel im Browser:** WebCrypto X25519; Konfigurationsdatei und QR-Code entstehen im
  Browser, der Server sieht nur den öffentlichen Schlüssel. Fallback für sehr alte
  Browser: einmalige Erzeugung auf dem Server nur im RAM.
- **Alles unter GPL-3.0:** Der DNS-Filter (AdGuard `urlfilter`, GPL-3.0-only) ist ins
  Hauptprogramm einkompiliert; das Programm als Ganzes steht damit unter GPL-3.0.
- **Torrent: Liste und Regeln:** Standardliste L7 (Block List Project Torrent, Unlicense)
  und nftables-Regeln gegen klassische Ports, Klartext-Handshake, DHT und UDP-Tracker
  (SPEC.md 12.4, 13.1).
- **IPv6 im Tunnel wie IPv4:** zufälliges ULA-/48 je Installation, NAT66 über die
  IPv6-Adresse des Servers (SPEC.md 12.2).

## Erreichter Umfang

| Bereich | Umsetzung |
|---|---|
| WireGuard-Adapter (12.1, 12.3) | eigener Dienst `familienwoelkchen-vpn` unter `fw-wg` nur mit `CAP_NET_ADMIN`; einziger Schreiber der VPN-Datenbank; Schnittstelle `wg-fw` (UDP 51820, MTU 1420), Abgleich von Peers und Firewallsets alle 15 Sekunden und nach jeder Änderung; Widerruf und Ablauf entfernen Peer, Setzeintrag und Verbindungsstatus (`conntrack`); höchstens 30 aktive Geräte; Adressquarantäne vor Wiederverwendung; letzte Verbindung und stündliche Byte-Summen (336 Stunden), keine Endpunktadressen |
| Tunnel (12.2) | immer voller Tunnel `0.0.0.0/0, ::/0`; IPv4 10.218.0.0/24, IPv6 aus dem ULA-/48 der Installation; NAT für IPv4, NAT66 bei IPv6-Ausgang; ohne IPv6-Ausgang wird IPv6 im Tunnel geschlossen gesperrt (sofortige Rückmeldung, kein Leck am Tunnel vorbei) |
| Firewall (12.2, 12.4) | nur Absender aktiver Geräte (Fälschungsschutz), keine Verbindungen zwischen Geräten, private, gemeinsam genutzte, reservierte und Metadatennetze abgewiesen; am Server aus dem Tunnel nur DNS, HTTPS und SSH; unverschlüsseltes DNS jedes Geräts wird auf den eigenen Filter umgeleitet; Torrent-Regeln mit Ausnahme je Gerät |
| DNS-Filter (13) | eigener Dienst `familienwoelkchen-dns` unter `fw-dns` nur mit `CAP_NET_BIND_SERVICE`, lauscht nur auf den Tunneladressen; dnsproxy mit Sperrentscheidung vor dem Cache (NXDOMAIN), 16 MiB Cache; sieben Standardlisten und bis zu 16 Listen insgesamt, Abruf nur über HTTPS mit Prüfung der Zieladresse bei jedem Verbindungsaufbau; Listenfehler behalten den letzten guten Stand; Freigaben; drei DoH-Resolver in fester Rangfolge mit festen Bootstrapadressen, Notanker-Anzeige; Zähler je Tunneladresse und Stunde (14 Tage), Resolverversuche (24 Stunden), kein Querylog |
| VPN-Oberfläche (5.2, 12, 13) | Geräte anlegen mit Schlüssel und QR-Code aus dem Browser, Ablauf, Umbenennen, Widerruf, Löschen, Torrent-Ausnahme, Verkehr; DNS-Seite mit Listen, Freigaben, Resolvern und Statistik (Sperr- und Cachequote, „noch keine Daten“ bei Nenner null); Anleitungen für Android, iOS, Windows, macOS und Linux; Grenzen der Torrent-Sperre erklärt |
| Adminbereich (3.3.1) | Karte „DNS-Filterlisten“: Abwahl mit Häkchen und frischer Bestätigung, Wiederwahl ohne; Ereignis `DNS_FILTER_ABGEWAEHLT` als Hinweis |
| Betrieb (16, 19) | Ereignisse `VPN_ABGLEICH_FEHLER`, `DNS_RESOLVER_AUSFALL` (nach 1 Stunde), `DNS_LISTE_FEHLER` (nach 48 Stunden); Komponenten `tunnel` und `dns`; Dienstüberwachung; D4 hält Messung und Zählerspeicherung an; Selbsttest mit VPN, DNS-Filter und „kein offener Resolver“ |
| Sicherung (17) | Adapter `vpn` (Datenbank, Serverschlüssel, ULA) und `dns`; nach einer Wiederherstellung bleiben alle wiederhergestellten Geräte gesperrt, bis der Betreiber sie in der VPN-Oberfläche nach frischer Bestätigung freigibt |
| Lizenzen und Lücken (5.4, 18) | SBOM-Gesamtlizenz GPL-3.0-only; neue Go-Module in `release/go-licenses.json` und DEPENDENCIES.md; der Lückenabgleich erfasst sie über die SBOM |

## Testnachweise

- **Unit-Tests:** `tools/test` grün. Neu sind Tests für Adapter, Store und Abgleich, Ablauf und
  Widerruf, Sicherungsrundweg mit Prüfzustand, DNS-Filter (Listenformate, Normalisierung,
  Grenzen, SSRF-Prüfung, Rangfolge und Rückkehr, Zähler und Formeln, Ereignisfristen),
  Broker-Operationen, VPN-Oberfläche, QR-Kodierer (gegen eine unabhängige
  Implementierung) und Eindeutigkeit der Dienstverzeichnisse.
- **Laborabnahme** ([labor/](labor/), Ergebnis
  [labor/abnahme-ergebnis.txt](labor/abnahme-ergebnis.txt)): **58/58 Prüfungen bestanden**
  (Lauf 2 auf frischer VM). Die Geräte sind echte WireGuard-Clients in eigenen
  Netznamensräumen auf der Infrastruktur-VM. Geprüft wurden:
  - Installation, Dienste und Sandbox (Capabilities, Systemaufruffilter, Rechte,
    getrennte Verzeichnisse), Firewall, Selbsttest;
  - der Abruf aller sieben Listen, voller Tunnel mit Internet, DNS über UDP, TCP und IPv6;
  - kein offener Resolver: von außen keine Antwort, vom Server selbst REFUSED;
  - Umleitung fremder DNS-Server, gefälschte Absender, Gerät zu Gerät, private und
    Metadatennetze, Serverports, IPv6 geschlossen;
  - Torrent-Ports, Handshake, DHT, UDP-Tracker und die Ausnahme je Gerät, eine
    Trackerdomain aus L7;
  - Widerruf mit laufender Verbindung (letztes Echo bei 10,0 s, Widerruf bei 10 s),
    Ablauf zur Laufzeit und während eines Adapterstopps;
  - eine eigene Liste über HTTPS, Sperre trotz Cacheeintrag, Freigabe;
  - HTTP 404 und Binärdaten behalten den alten Stand, auch über einen Neustart;
  - Zählung und Formeln (7 Anfragen: 3 gesperrt, 2 weitergeleitet, 2 aus dem Cache);
  - DoH-Ausfall von Rang 1 und 2 mit Notanker, Komplettausfall (Cache antwortet weiter,
    neue Namen SERVFAIL nach 3 s), sofortige Rückkehr, kein unverschlüsseltes DNS des
    Filters (Paketzähler 0);
  - keine Endpunktadressen oder angefragten Namen in Datenbanken und Protokollen;
  - Abwahl und Wiederwahl der Filterlisten;
  - kleine Sicherung mit VPN und DNS, Wiederherstellung mit Sperre und Freigabe;
  - Neustart.

  Lauf 1 hat die Befunde unten aufgedeckt.

## Laborbefunde (alle behoben)

1. **DNS-Filter startete nicht (SIGSYS).** Der Socket sollte per `chown` die Gruppe
   `fw-dns-api` bekommen. Das verbietet der Systemaufruffilter (`@privileged`), und `fw-dns`
   war ohnehin nicht Mitglied der Gruppe. Lösung wie bei Etherpad: Der Dienst läuft mit
   der Primärgruppe `fw-dns-api`, der Socket entsteht gleich richtig. Zusätzlich
   `UMask=0077`, damit nichts gruppenlesbar wird.
2. **Verzeichniskonflikt Adapter und VPN-Oberfläche.** `StateDirectory=familienwoelkchen-vpn`
   des Adapters war zugleich das Datenverzeichnis der VPN-Oberfläche (`verwaltung@vpn`).
   systemd übergab es `fw-wg`, und die Oberfläche konnte ihre Anmeldedatenbank nicht mehr
   öffnen; die Installation brach ab. Der Adapter nutzt jetzt
   `/var/lib/familienwoelkchen-wg` und `/run/familienwoelkchen-wg`. Ein neuer Test prüft,
   dass kein Dienst Zustands- oder Laufzeitverzeichnisse eines anderen belegt.
3. **Portprüfung hielt den eigenen WireGuard-Socket für fremd.** Der UDP-Socket 51820
   gehört dem Kernel; kein Prozess hält ihn. Selbsttest und eine wiederholte Installation
   meldeten deshalb einen Portkonflikt. Die Prüfung erkennt den eigenen Socket jetzt an der
   UID von `fw-wg`.

## Messwerte

| Wert | Ergebnis |
|---|---|
| Listen (Einträge, Bytes) | L1 157.058 (4,4 MB), L2 177.562 (4,2 MB), L3 6.540 (0,2 MB), L4 434.233 (8,9 MB), L5 63.931 (1,4 MB), L6 953.393 (26,1 MB), **L7 2.619 (66 KB)** |
| Filterset | 1.338.622 wirksame Regeln nach Deduplizierung |
| RAM DNS-Filter | 60 MiB im Betrieb, **Spitze 203 MiB** beim Neuaufbau (Grenzen: `MemoryHigh=200M`, `MemoryMax=240M`) |
| RAM WireGuard-Adapter | 8 MiB, Spitze 10 MiB |
| Debian-Pakete | `wireguard-tools` 1.0.20210914-3, `conntrack` 1:1.4.8-2, `nftables` 1.1.3-1 |

## Abweichungen und Grenzen

- **QR-Kodierer selbst geschrieben.** Die Entscheidung nannte eine „kleine eingebundene
  QR-Bibliothek (MIT)“. Umgesetzt ist ein eigener Kodierer in `web/qr.js` (278 Zeilen,
  Byte-Modus, Fehlerkorrektur M), dessen Ausgabe ein Test gegen eine unabhängige
  Go-Implementierung prüft. Er kann auf Wunsch gegen eine MIT-Bibliothek (etwa
  `qrcode-generator`) getauscht werden (siehe V-S6-6).
- **GPL-Lesart.** Der eigene Quelltext bleibt MIT; das Programm als Ganzes (Binärdatei
  und Archiv) steht wegen `urlfilter` unter GPL-3.0-only. So stehen es in README,
  DEPENDENCIES.md, `THIRD_PARTY_NOTICES.txt` und der SBOM. Eine Umlizenzierung des
  eigenen Quelltexts wäre eine eigene Entscheidung.
- **IPv6-Ausgang nicht im Labor geprüft.** Das Labor hat keinen IPv6-Uplink. Geprüft ist
  der Fall ohne IPv6-Ausgang (geschlossene Sperre) sowie DNS über die IPv6-Tunneladresse.
  NAT66 prüfe ich auf dem ersten vServer.
- **Torrent-Erkennung** greift nur bei klassischen Ports und unverschlüsselten Merkmalen;
  MSE/PE, uTP auf fremden Ports und Tunnel erkennt sie nicht. Die VPN-Oberfläche erklärt das.
- **Ereignisfristen** (1 Stunde Resolverausfall, 48 Stunden Listenfehler) sind mit
  Unit-Tests belegt, im Labor nicht in Echtzeit.
- **Browserablauf** (WebCrypto X25519, QR-Code, Download) ist mit Unit-Tests und dem
  Kodierertest belegt; im Labor legen die Geräte ihre Schlüssel mit `wg genkey` an und
  nutzen die vom Server erzeugte Konfiguration.
- **Adapter gestoppt:** Schnittstelle und Peers bleiben aktiv (keine VPN-Unterbrechung bei
  Neustart oder Update). Ein Ablauf in einem solchen Fenster wirkt erst beim nächsten Start
  (geprüft); `Restart=always` hält das Fenster bei Abstürzen auf etwa 2 Sekunden. Siehe V-S6-7.
- **Speicherspitze des Filters** liegt nur 37 MiB unter `MemoryMax`. Wachsen die Listen
  deutlich, kann der Neuaufbau abgebrochen werden; der alte Stand bleibt dann aktiv. Siehe V-S6-8.
- **AppArmor-Profile** für die eigenen Dienste stehen weiter aus.

## Vorschläge (brauchen Zustimmung)

- **V-S6-1 Torrent-Ausnahme je Gerät (SPEC.md 12.4).** Fehlalarme löst der Betreiber in der
  VPN-Oberfläche, indem er ein Gerät von den Protokollregeln ausnimmt; die Listen gelten
  weiter. **Empfehlung: so festschreiben.**
- **V-S6-2 DNS-Freigaben (SPEC.md 13.1).** Bis zu 200 Namen, die samt Unternamen trotz
  Listen aufgelöst werden. **Empfehlung: aufnehmen.**
- **V-S6-3 Sperre nach Wiederherstellung (SPEC.md 17.5).** Wiederhergestellte Geräte bleiben
  gesperrt, bis der Betreiber sie nach frischer Bestätigung freigibt. Hat die Sicherung ein
  anderes Gerätenetz, übernimmt `sudo familienwoelkchen install` es vorher.
  **Empfehlung: so festschreiben.**
- **V-S6-4 Abwahl der Filterlisten im Adminbereich (SPEC.md 3.3.1).** Abwahl mit Häkchen und
  frischer Bestätigung, Wiederwahl ohne; DNS läuft ohne Listen weiter, ein Hinweis-Ereignis
  bleibt offen. **Empfehlung: so festschreiben.**
- **V-S6-5 Komponenten `tunnel` und `dns`** in der Ereignisübersicht (SPEC.md 16).
  **Empfehlung: aufnehmen.**
- **V-S6-6 QR-Kodierer.** Optionen: **A** eigenen Kodierer behalten (geprüft, keine weitere
  Abhängigkeit); **B** gegen `qrcode-generator` (MIT) tauschen, wie ursprünglich entschieden.
  **Empfehlung: A.**
- **V-S6-7 Verhalten bei gestopptem Adapter (SPEC.md 12.1).** Optionen: **A** Peers bleiben
  aktiv, Ablauf wirkt beim Start (kein Ausfall bei Updates); **B** `ExecStopPost` entfernt
  alle Peers (geschlossen, jede Neuinstallation und jedes Update unterbricht das VPN kurz).
  **Empfehlung: A.**
- **V-S6-8 Speichergrenze des DNS-Filters (SPEC.md Ressourcentabelle).** `MemoryMax` von
  240 auf 256 MiB anheben (das Budget „DNS/Filter gemeinsam ungefähr 256 MiB“ trägt das,
  unbound brauchte im Labor 17 MiB, Spitze 19 MiB) und in T26 auf der Standardreferenz erneut messen.
  **Empfehlung: anheben.**

## Plan für S7 – Tor-Modus

Laut SPEC.md 22.2:
- je Gerät ein isolierter Torpfad mit geschlossenem Fehlerverhalten;
- Tor-DNS, IPv6 gesperrt, kein direkter Nutzdatenweg;
- Zuweisung über die kryptografisch gebundenen Tunneladressen (Modus `tor` ist im Schema
  schon vorgesehen);
- Wahl in der VPN-Oberfläche und Abwahl im Adminbereich; Tor-Peers bleiben bei
  abgewähltem Tor gesperrt.

Abnahme: Paketbeobachtung bei allen Ausfall- und Umschalttests; normale Geräte
funktionieren dabei weiter.
