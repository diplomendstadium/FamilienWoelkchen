# Stufenbericht S7 – Tor-Modus

Stand: 4. Dezember 2026. Status: **umgesetzt und in lokalen VMs mit Testbuilds geprüft;
wartet auf die Abnahme durch den Herausgeber.** Noch nichts auf einem vServer geprüft,
keine Freigabe.

## Entscheidungen des Herausgebers in dieser Stufe (4. Dezember 2026)

- **V-S6-1 bis V-S6-8** wie empfohlen übernommen (SPEC.md 3.3.1, 12.1, 12.4, 13.1, 16.3,
  17.5, 20.1); `MemoryMax` des DNS-Filters ist jetzt 256 MiB.

## Erreichter Umfang

| Bereich | Umsetzung |
|---|---|
| Tor-Client (3.3, 14) | Debian-Paket `tor`, eigene Unit `familienwoelkchen-tor` unter dem neuen Konto `fw-tor` ohne Capabilities, mit Systemaufruffilter, `MemoryMax=128M`; Debians `tor.service` und `tor@default.service` maskiert der Installer vor der Paketinstallation (keine Standardinstanz, kein SOCKS-Port 9050). torrc: kein SOCKS- und kein Steuerport, `TransPort 10.218.0.1:9040 IsolateClientAddr` (eigene Circuits je Gerät), `DNSPort 127.0.0.1:9053`, nur Client, `SafeLogging`, Protokoll nur nach journald |
| Firewall (14) | eigene Sets `vpn_tor4/6`, disjunkt zu den normalen Sets. Tor-Geräte werden am Anfang von `vpn_ein` und `vpn_aus` erkannt, vor jedem `established,related`. DNS (UDP/TCP 53, an jede Zieladresse) wird auf den Tor-Lauscher des Filters umgeleitet, TCP ins Internet auf Tors TransPort. `tor_ein` lässt nur diese umgeleiteten Verbindungen zu, `tor_aus` weist alles ab (keine Weiterleitung, auch nicht für IPv6, UDP und ICMP). Klassische Torrent-Ports werden nicht umgeleitet und damit abgewiesen. Am Server: DNSPort nur für `fw-dns`, TransPort für keinen lokalen Prozess, `fw-tor` sendet nach außen nur TCP. Eine Adresse in keinem Set hat gar keinen Weg |
| DNS-Filter (13.1, 13.2, 14) | zweiter Lauscher auf Port 5300 der Tunneladressen mit eigenem 16-MiB-Cache, denselben Sperrlisten und Freigaben; einziger Upstream ist Tors DNSPort (Zeitgrenze 10 s), kein Rückfall auf die DoH-Resolver. Prüfung des Tor-Pfads alle 5 Minuten bei gewähltem Tor, Ereignis `DNS_TOR_AUSFALL` nach mehr als einer Stunde, Zustand auf der DNS-Seite |
| Moduswechsel (14) | Operation `modus` des Adapters: Umstellung öffnen (Gerät in keinem Set), Abgleich, Verbindungseinträge des Geräts löschen, Kernel-Sets zurücklesen und Sperre nachweisen, beim Wechsel zu Tor den Tor-Pfad prüfen, dann freigeben und die Freigabe im Kernel nachweisen. Jeder Fehler lässt das Gerät gesperrt; ein erneuter Aufruf setzt fort. Der Abgleich trennt Verbindungen nur bei einem Wechsel des Pfads, nicht bei einem Regelreload |
| Wahl im Adminbereich (3.3.1) | Karte „Tor-Modus“ mit Zustand von Client und Pfad. Abwahl mit Häkchen und frischer Bestätigung: Wahl schreiben, Adapter abgleichen (Tor-Geräte gesperrt, Verbindungen getrennt), dann Tor stoppen und deaktivieren, Ereignis `TOR_ABGEWAEHLT`. Wiederwahl startet Tor zuerst. Die Wahl liegt in `/etc/familienwoelkchen/tor/wahl.json`; fehlt oder ist sie unlesbar, gilt Tor als abgewählt (geschlossen). Der Installer übernimmt sie bei Wiederholungen; `--ohne-tor` gilt nur bei der Erstinstallation |
| VPN-Oberfläche | Modus je Gerät mit Erklärung (nur TCP, UDP/QUIC/ICMP/IPv6 gesperrt, langsamer, kein Ersatz für den Tor Browser, Exit sieht unverschlüsselten Verkehr), Umstellung, Hinweise „Umstellung nicht abgeschlossen“ und „Tor-Modus abgewählt“, Kennzeichnung in der Liste, Tor-Pfad auf der DNS-Seite, Abschnitt „Tor-Modus“ in den Anleitungen |
| Betrieb | Selbsttest „VPN – Tor-Modus“ (Client, Pfad; abgewählt als Hinweis) und Tor-Ketten in der Firewallprüfung; Tor in der Dienstübersicht und Ausfallüberwachung (abgewählt kein Ausfall); `sudo familienwoelkchen diagnose tor`; Komponente „Tor-Modus“ in der Fehlerübersicht |
| Sicherung | Modus und offene Umstellungen sind Teil der VPN-Datenbank; nach einer Wiederherstellung bleibt die Sperre bis zur Freigabe (17.5), danach gilt der gesicherte Modus. Die Umstellung liegt in einer Einstellung, nicht im Schema, damit Sicherungen aus S6 lesbar bleiben |

## Testnachweise

- **Unit-Tests:** `tools/test` grün. Neu sind Tests für torrc und Wahldatei, Sets und
  Klassen, `nft -j`-Auswertung, Umschalten mit Fehlern und Wiederholung, Abgleich nach
  einem Regelreload, den Tor-Pfad des Filters (Upstream, Prüfung, Zustand), die
  Firewallvorlage (Reihenfolge, nur umgeleitete Zugriffe, keine Weiterleitung,
  Torrent-Ports, Output-Regeln), die Broker-Operation `tor.waehlen` (Reihenfolge der
  Schritte, Ereignisse), die Geräteseite (Fehlschlag lässt gesperrt, Abwahl sperrt, nie im
  normalen Set), die Admin-Karte (Bestätigung) sowie aus den Laborbefunden: alle
  schreibbaren Pfade des Brokers bestehen vor seinem Start, und der Lückenabgleich
  speichert ein Paket in mehreren Versionen.
- **Laborabnahme** ([labor/](labor/), Ergebnis
  [labor/abnahme-ergebnis.txt](labor/abnahme-ergebnis.txt)): **76 von 76 Prüfungen
  bestanden** auf einer frischen Ziel-VM (Laufzeit 13 Minuten), nach drei Vorläufen
  mit den unten beschriebenen Befunden. Nachgewiesen:
  - **Keine direkten Wege.** Die Zähler hinter der Firewall stehen bei allen 13
    Zählerprüfungen bei 0 durchgelassenen Paketen (Internet und Server). Das gilt bei
    gestopptem und abgestürztem Tor, ohne Umleitungsregeln, nach einem Regelreload, mit
    dem Gerät zusätzlich im normalen Set, beim Moduswechsel in beide Richtungen, bei
    fehlgeschlagener Umstellung, nach Abwahl und Wiederwahl, nach einem Neustart und nach
    einer Wiederherstellung.
  - **Mitschnitt auf `ens3` und `ens4`** (2875 und 503 Pakete): kein Paket zum Ziel der
    Tor-Geräte, kein DNS an fremde Server, kein IPv6, kein fremdes UDP, die Marke der
    angefragten Namen nirgends im Klartext.
  - **Tor-Pfad.** HTTPS und Namensauflösung über Tor (`IsTor: true`), getrennte Ausgänge
    für t und u, DNS (UDP, TCP, an beliebige Zieladressen) nur über Tor, keine
    Veränderung der DoH-Zähler. TCP, UDP und ICMP ins Labornetz, IPv6, private Netze,
    Serverdienste und Torrent-Ports gesperrt.
  - **Umschalten.** normal → Tor beendet eine direkte Verbindung und hinterlässt keinen
    Verbindungseintrag mehr. Tor → normal beendet einen laufenden Tor-Download 1 s nach
    Beginn des Wechsels. Bei gestopptem Tor wird die Umstellung abgelehnt, das Gerät
    bleibt in keinem Set und wird beim erneuten Versuch freigegeben.
  - **Normales Gerät** arbeitet in jeder Phase weiter (Internet, DNS, Labornetz).
  - **Betrieb.** Selbsttest „VPN – Tor-Modus“ in Ordnung (abgewählt: Hinweis);
    Hinweis `TOR_ABGEWAEHLT` ohne Ausfallmeldung; Tor als `fw-tor` ohne Capabilities mit
    Systemaufruffilter; kein SOCKS- und Steuerport. Andere Prozesse des Servers
    erreichen weder DNSPort noch TransPort (Gegenprobe: `fw-dns` erreicht den DNSPort).
    Tor-Protokoll ohne Geräteadressen und Ziele, Datenbanken ohne angefragte Namen;
    Lückenabgleich gespeichert.

## Laborbefunde (behoben)

1. **Tor-Geräte erreichten über Tor nichts (Produktfehler).** Die Output-Regel „`fw-tor`
   sendet nach außen nur TCP“ traf auch die WireGuard-Pakete mit Tors Antworten an die
   Geräte. WireGuard verschlüsselt sie noch im Kontext von Tors Socket; das äußere
   UDP-Paket trägt deshalb die UID von `fw-tor`. DNS über Tor funktionierte (die Antworten
   kommen vom Filter), jede TCP-Verbindung lief in eine Zeitüberschreitung. Behoben: Eine
   Ausnahme nur für UDP vom WireGuard-Port, das nicht über `lo` oder `wg-fw` geht. Den
   belegten Port kann `fw-tor` nicht selbst binden. Gefunden mit einem Mitschnitt
   (SYN-ACK verlässt `wg-fw`, kommt aber nie an) und einem Zähler an der Regel.
2. **Abwahl des Tor-Modus scheiterte bis zum ersten Neustart (Produktfehler).** Das
   Verzeichnis `/etc/familienwoelkchen/tor` entstand erst nach dem Start des Brokers.
   Ein `-`-Pfad in `ReadWritePaths`, der beim Start fehlt, wird übersprungen. Damit blieb
   das Verzeichnis im Namensraum des Brokers schreibgeschützt, und `tor.waehlen` endete mit
   `BROKER_OPERATION_FEHLGESCHLAGEN`. Folge im Labor: Tor blieb gewählt, und die Prüfung
   „Umstellen auf Tor abgelehnt“ stellte das normale Gerät tatsächlich auf Tor um. Kein
   Leck, aber falsch. Behoben: Der Installer legt alle schreibbaren Pfade des Brokers aus
   einer Liste an, bevor er ihn startet. Ein neuer Test gleicht diese Liste mit den
   `ReadWritePaths` der Unit ab.
3. **Lückenabgleich scheiterte seit S5 (älterer Fehler, hier gefunden).** Das
   Etherpad-Bündel enthält npm-Pakete in mehreren Versionen (z. B. `entities` fünfmal).
   Der Schlüssel von `vuln_result` war `(ecosystem, component)`; das Speichern endete mit
   `LUECKE_SPEICHERN` und dem Ereignis `JOB_FEHLGESCHLAGEN`. Die Abfrage bei osv.dev selbst
   lief, nur ihr Ergebnis fehlte. Behoben mit einer Migration: Der Schlüssel umfasst die
   Version, die Tabelle wird neu angelegt (ihr Inhalt entsteht bei jedem Abgleich neu,
   Sicherungen enthalten sie nicht). Die Abnahme prüft den Lückenabgleich jetzt mit.
4. **Laborskript.**
   - Die Warteschleife zählte nur ihre Pausen, nicht die Dauer der Versuche (bis 30 s je
     Versuch). Ein fehlschlagender Lauf dauerte dadurch 2,5 Stunden statt einer.
     Sie misst jetzt die Wanduhrzeit.
   - Der Mitschnitt zählte Eigenverkehr des Servers als Treffer: die Port-25-Prüfung der
     Überwachung (das Laborziel der Tor-Geräte ist zugleich SMTP-Prüfziel), NTP über NTS
     auf dem von Netnod vereinbarten Port 4123 und ARP. Diese sind begründet ausgenommen.
     Geräteverkehr dorthin hätten die Zähler hinter der Firewall gezeigt.
   - Die Prüfung „Regelreload: gesperrt bis zum Abgleich“ konkurrierte mit dem
     15-Sekunden-Abgleich des Adapters. Für die Prüfung wird der Adapter jetzt angehalten
     (SIGSTOP); die Kernel-Sets werden zusätzlich gelesen.

## Messwerte

| Messung (Labor, drei Geräte, zwei davon im Tor-Modus) | Wert |
|---|---|
| Tor-Client, Arbeitsspeicher | 27 MiB (Grenze `MemoryMax` 128 MiB, Budget 96 MiB) |
| DNS-Filter mit Tor-Lauscher | 70 MiB im Betrieb, Spitze 202 MiB beim Listenaufbau (Grenze 256 MiB) |
| WireGuard-Adapter | 11 MiB, Spitze 13 MiB |
| Tor-Zustand auf Platte | 8,2 MiB (`/var/lib/familienwoelkchen-tor`) |
| Tor-Pfad bereit | sofort nach Ende der Installation (der Bootstrap läuft während der Installation; Tor-Zustand im Labor-Uplink) |
| Moduswechsel Tor → normal | laufende Tor-Verbindung endet 1 s nach Beginn des Wechsels |
| Paket | `tor` 0.4.9.15-0+deb13u1 (Debian 13) |

Der Wert für Tor ist in SPEC.md 20.1 eingetragen; das Budget bleibt, in T26 wird auf der
Standardreferenz erneut gemessen.

## Abweichungen und Grenzen

- **Tor-Resolver (SPEC.md 13.2).** 13.2 verlangt, dass Tor-Resolver „derselben
  konfigurierten Reihenfolge“ folgen und nur über Tor erreicht werden. 14 legt dagegen
  Tors DNSPort als einzigen Upstream fest. Umgesetzt ist 14: Die DoH-Resolver werden für
  Tor-Geräte nicht benutzt, Tor löst über den Exit auf. Siehe V-S7-1.
- **IPv6 für Tor-Geräte.** IPv6 ist für Tor-Geräte vollständig gesperrt; Tor-Exits
  erreichen Ziele über IPv4. AAAA-Antworten führen zu einer sofortigen Abweisung, Browser
  fallen dann ohne Wartezeit auf IPv4 zurück.
- **Torrent bei Tor-Geräten (SPEC.md 12.4).** Es gelten die Liste L7 und die Sperre der
  klassischen Ports. Die Erkennung des Handshakes greift nicht, weil TCP von Tor-Geräten
  vor der Weiterleitung auf Tors TransPort umgeleitet wird. DHT und UDP-Tracker sind ohnehin
  gesperrt (kein UDP). Die Torrent-Ausnahme je Gerät hebt nur die Portsperre auf. Siehe V-S7-2.
- **Gemeinsamer DNS-Pfad.** Die TCP-Verbindungen jedes Geräts laufen über eigene Circuits
  (`IsolateClientAddr`). DNS aller Tor-Geräte geht dagegen vom Filter über Tors DNSPort, also
  über gemeinsame Circuits des Servers, und liegt in einem gemeinsamen Cache. Ein Exit
  sieht damit Namen mehrerer Geräte, aber keine Geräteadressen. Siehe V-S7-3.
- **Eigener Server über Tor.** Tor-Geräte erreichen den eigenen Server (Cloud, Pads,
  Verwaltung) nur über einen Tor-Exit und dessen öffentliche Adresse. Die
  Anmeldeschutzregeln (T07) sehen dann die Adresse des Exits; viele Familiengeräte im
  Tor-Modus teilen sich unter Umständen dasselbe Kontingent.
- **Neue Geräte** starten immer im normalen Modus; der Tor-Modus wird danach auf der
  Geräteseite gewählt. Siehe V-S7-4.
- **Abwahl nach der Installation** gibt es nur im Adminbereich; `--ohne-tor` wirkt nur bei
  der Erstinstallation. Das Tor-Paket bleibt bei Abwahl installiert (gestoppt und
  deaktiviert), damit die Wiederwahl ohne Paketquelle geht.
- **Diagnose.** `sudo familienwoelkchen diagnose tor` zeigt Tors Ausgabe nur live
  (SPEC.md 8.2: keine Rohprotokolle); `SafeLogging` entfernt Adressen schon in Tor selbst.

## Vorschläge (brauchen Zustimmung)

- **V-S7-1 Tor-Resolver (SPEC.md 13.2).** Optionen: **A** Text an 14 angleichen:
  „DNS-Anfragen von Tor-Geräten löst Tor über seinen DNSPort auf; die konfigurierten
  DoH-Resolver werden für Tor-Geräte nicht verwendet. Die Prüfung des Tor-Pfads ersetzt
  die Resolverprüfung über Tor.“ **B** DoH über Tor (eigener Tor-SOCKS-Pfad für den Filter
  und eigene Bootstrap-Regeln; mehr Angriffsfläche, langsamer). **Empfehlung: A.**
- **V-S7-2 Torrent-Sperre bei Tor-Geräten (SPEC.md 12.4).** Ergänzen: „Für Geräte im
  Tor-Modus gelten L7 und die Sperre der klassischen Ports; Protokollerkennung entfällt,
  weil nur TCP über Tor möglich ist und UDP ohnehin gesperrt ist.“ **Empfehlung:
  aufnehmen.**
- **V-S7-3 DNS-Isolation je Gerät.** Optionen: **A** gemeinsamer DNS-Pfad wie umgesetzt
  (in den Anleitungen erklärt); **B** je Gerät eigene DNS-Circuits (eigener DNSPort oder
  Quelladresse je Gerät, mehr Tor-Lauscher und Firewallregeln). **Empfehlung: A** für die
  Familiengröße.
- **V-S7-4 Modus beim Anlegen.** Optionen: **A** wie umgesetzt, neue Geräte immer normal;
  **B** Auswahl „normal/Tor“ schon beim Anlegen (die Konfiguration funktioniert dann von
  Anfang an nur über Tor). **Empfehlung: B**, weil sonst ein als Tor-Gerät gedachtes Gerät
  bis zur Umstellung direkt ins Internet geht.

## Plan für S8 – Mailserver, erste Cloud-VMs

Laut SPEC.md 22.2 und 22.3:
- verifizierte Domains, Catchall, Aliase, Sammel- und Alias-Postfächer mit IMAP und
  Submission, Absenderregeln, Kontingente und Versandgrenzen, Basisprüfung gegen Spam,
  Port-25-Nachweis, TLS und Queuegrenzen, Autoconfig und Anleitungen;
- erste echte Cloud-VMs bei Hetzner und einem zweiten Anbieter oder einer generischen
  KVM-VM, eine Testdomain, die Port-25-Freigabe und ein externes Testpostfach (Referenz
  Posteo).

Vor Beginn liefere ich die Liste der nötigen Ressourcen und je VM-Erstellung,
DNS-Änderung und Aktion im Testpostfach eine Schritt-für-Schritt-Anleitung mit
kopierbaren Befehlen. Ich erhalte keine Tokens oder Kontozugänge. Ob ich per SSH auf
die Test-VMs zugreife, entscheidet der Herausgeber.
