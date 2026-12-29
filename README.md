# FamilienWölkchen ☁️

<p align="center">
<img src="https://raw.githubusercontent.com/diplomendstadium/FamilienWoelkchen/statistik/statistik.svg" width="100%" alt="FamilienWölkchen in Zahlen: Zeilen Code, Größe des Repositorys, Datum des ersten Releases, Zahl der Releases, durchschnittlicher Abstand zwischen zwei Releases und Alter des neuesten Releases, täglich neu gezählt">
</p>

Stand: 30. Dezember 2026, Version v2.11. Lizenz: eigener Code [MIT](LICENSE); das
ausgelieferte Programm steht als Ganzes unter GPL-3.0, weil es den Listenparser AdGuard
urlfilter (GPL-3.0) enthält (Einzelheiten in [DEPENDENCIES.md](DEPENDENCIES.md)).
Was sich von Version zu Version geändert hat, steht in [CHANGELOG.md](CHANGELOG.md).

> ☕ **Auch Server-Hausmeister brauchen Kaffee.** FamilienWölkchen ist kostenlos, werbefrei
> und bleibt es. Wenn dir dein Wölkchen gefällt, halte es mit einer kleinen Spende auf
> **[ko-fi.com/posteulen](https://ko-fi.com/posteulen)** frei und in Bewegung – davon wird
> es weiterentwickelt. Versprochen: Das Geld fließt in Code, nicht in Werbebanner.

> 🧘 **Keine Angst vor den vielen Einstellungen.** FamilienWölkchen ist direkt nach der
> Installation fertig eingerichtet und sicher benutzbar. Du musst nichts weiter
> konfigurieren. Alles, was in dieser Anleitung und im Adminbereich an Wahlmöglichkeiten
> auftaucht, ist ein Angebot für später, keine Pflicht.

## Teil 1: Worum geht es?

FamilienWölkchen macht aus einem gemieteten Server im Internet eine kleine,
private Cloud für die eigene Familie. Eine Person kümmert sich darum, die anderen
benutzen sie einfach.

FamilienWölkchen bietet:

- **Eigene Dateiablage und Notizen** (mit Nextcloud): Fotos, Dokumente und Notizen
  liegen auf dem eigenen Server statt bei einem großen Anbieter. Jedes
  Familienmitglied hat ein eigenes Konto, geschützt mit Passwort und einem
  zusätzlichen Code aus einer App auf dem Handy. Geteilte Links funktionieren
  nur mit Passwort und höchstens 14 Tage lang; den Link gibst du selbst weiter,
  die Cloud verschickt keine E-Mails.
- **Gemeinsame Textseiten** (mit Etherpad): Jeder kann ohne Anmeldung zusammen an
  einem Text schreiben. Eine Seite wird zwei Monate nach ihrer letzten Änderung
  automatisch gelöscht, eine Seite, in die nie etwas geschrieben wurde, schon nach
  einem Tag.
- **Sicheres Surfen unterwegs** (mit WireGuard): Handy oder Laptop verbinden sich
  über den eigenen Server mit dem Internet. Ein DNS-Filter sperrt dabei für alle
  Geräte gleich Werbung, bekannte schädliche Seiten, Torrent-Tracker, Piraterie-Seiten
  und in der Grundeinstellung auch Seiten mit Erwachseneninhalten, soweit das über
  Namensauflösung geht: Geräte mit eigenem verschlüsseltem DNS oder Verbindungen
  direkt zu einer IP-Adresse umgehen ihn (Einzelheiten unter „DNS: wer sieht was“
  in Teil 2). Auf Wunsch
  läuft der Verkehr eines Geräts zusätzlich über das Tor-Netz oder über den
  VPN-Ausgangs-Mixer: bis zu zwanzig Verbindungen zu kommerziellen VPN-Anbietern wie
  Mullvad oder IVPN, auf die der Server die Geräte zufällig und wechselnd verteilt;
  die langsamsten meidet er dabei von selbst. Die Startseite zeigt mit einem
  grünen oder roten Punkt, ob das Gerät gerade über das eigene VPN verbunden ist.
- **Eigene E-Mail** auf dem eigenen Server: Für jeden Onlineshop oder Dienst eine
  eigene Adresse unter den eigenen Domains, die sich bei Werbung einzeln abschalten
  lässt. Alle diese Adressen landen in einem gemeinsamen Sammelpostfach, das man mit
  einem normalen Mailprogramm auf Handy oder Computer abruft. Über jeder Mail dort
  steht, wann sie über welche Adresse angekommen ist. Antwortet man auf eine
  Mail, geht die Antwort automatisch von der Adresse aus, an die die Mail
  geschickt wurde. Einzelne Adressen können auch ein eigenes Postfach mit eigenem
  Zugang bekommen und sind dann ganz normale Mailadressen. Jedes Postfach hat
  standardmäßig 1 GB Platz und darf 50 Mails am Tag nach außen verschicken, an
  Adressen auf dem eigenen Server dreimal so viele; wird es voller als
  die Hälfte, schickt der Server eine Warnmail an das Postfach. Mails werden
  nicht an fremde Postfächer weitergeleitet, und es gibt kein Webmail im Browser.
  Für Tests und Vorführungen lassen sich mit einem Klick 1 bis 50 Testadressen mit
  ausgedachten Namen und leicht abtippbaren Passwörtern aus fünf Wörtern anlegen.
  Die Zugangsdaten kommen als druckbare Liste mit Ablaufdatum; an diesem Tag
  verschwinden die Adressen samt allen Mails von selbst. Thunderbird richtet die
  Postfächer allein aus Adresse und Passwort ein.
- **Drei Verwaltungsseiten** für Betrieb, E-Mail und VPN, die zeigen, ob alles
  läuft, und Sicherungen erstellen. Nach der Installation erledigst du dort alles
  per Mausklick, auch Etherpad wieder einschalten, mehr Speicher für Nextcloud und
  das Aussehen: „Matrix“, bunte „Neon-Werkstatt“, „Schlicht hell“ oder „Schlicht dunkel“. Bei
  Problemen schickt der Server eine Mail; während Updates und Wartung, wenn Dienste
  planmäßig kurz stehen, bleibt sie aus.
  Updates spielt der Server jede Nacht selbst ein; neue FamilienWölkchen-Versionen
  erst nach einer kurzen Wartezeit von standardmäßig drei Tagen. Eine tägliche
  Integritätsprüfung sucht nach Anzeichen eines Einbruchs und meldet sie. Die
  eigenen Dienste laufen abgeschottet, zusätzlich mit AppArmor-Profilen.
- **Lernspiele** unter `lernen.DEINE-DOMAIN`: der 1x1-Trainer und Erdkundig
  (Bundesländer, Hauptstädte und Länder). Ohne Konto bleibt der Spielstand auf dem
  Gerät. Mit einem Konto, das Kinder nur mit einem Einladungscode von dir anlegen
  können, speichert der Server den Stand, man spielt auf jedem Gerät weiter und sieht
  die Bestenliste der anderen. Codes erzeugst du im Adminbereich als Zettel zum
  Ausdrucken und Zerschneiden.
- **Tor-Freigaben** unter `tor.DEINE-DOMAIN`: Du gibst eine einzelne Datei an jemanden
  weiter, der kein Konto bei dir hat, so groß, wie im Speicherbereich Platz ist (anfangs
  500 MB, vergrößerbar). Dein Browser verschlüsselt sie mit einem Passwort, bevor sie den Rechner verlässt; der Server sieht weder Inhalt noch
  Dateinamen. Jede Freigabe bekommt eine eigene Onion-Adresse für den Tor Browser,
  läuft nach höchstens 31 Tagen ab und endet auf Wunsch nach dem ersten oder zehnten
  Download.
- **Eigener Chat** (XMPP) mit Adressen wie `anna@xmpp.DEINE-DOMAIN`: Einzel- und
  Gruppenchats, Bilder und Dateien mit freien Apps wie Conversations, Monal, Gajim
  oder Dino. Konten legst du im Adminbereich an, als ganze Gruppe mit fertigen
  Kontaktlisten (etwa für eine Schulklasse) oder über eine PIN, mit der sich Leute
  selbst ein Konto anlegen. Der Server führt keinen Chatverlauf.
- **GPS** unter `gps.DEINE-DOMAIN`: Du siehst die Handys der Familie auf einer Karte und
  bis zu 24 Stunden Verlauf. Den Live-Standort eines Handys teilst du per Link für
  4, 8, 12 oder 24 Stunden. Die Handys senden über die freie App OwnTracks, ganz ohne Google. Die
  Karte von Deutschland liegt auf deinem Server, damit kein Kartenanbieter erfährt, wo
  ihr seid.
- **Kleine Spiele und Werkzeuge** unter „Sonstiges“ auf der Startseite: AudioTeppich,
  CookieCollector, EinhornBall, Kfz-Kosten und Zählerstände. Sie laufen ganz im
  Browser, lassen sich als App auf den Startbildschirm legen und funktionieren auch
  ohne Netz.

FamilienWölkchen speichert so wenig wie möglich über seine Nutzer, zum Beispiel
keine Listen, wer wann von wo zugegriffen hat. Es ist für den Eigengebrauch einer
Familie gedacht, nicht als öffentlicher Dienst für Fremde.

**Grenzen:** Wer den Server selbst kontrolliert, also der Serveranbieter oder
jemand mit vollem Zugriff darauf, kann grundsätzlich auch an die Daten gelangen.
FamilienWölkchen ist darauf ausgelegt, gut gegen Angriffe aus dem Internet zu
schützen, kann diese Grenze aber nicht aufheben; was sich dagegen tun lässt, steht in
Teil 2 unter „Schutz gegen Zugriffe beim Serveranbieter“. Gelöschte Dateien sind sofort
endgültig weg, es gibt keinen Papierkorb; regelmäßige Sicherungen sind deshalb
wichtig, und die Verwaltungsseite erinnert daran. Die Nextcloud-App auf dem Handy
bekommt keine Push-Benachrichtigungen, weil dafür ein fremder Dienst nötig wäre.
E-Mails werden immer verschlüsselt übertragen, bei manchen Empfängern lässt sich
aber nicht prüfen, ob die Gegenstelle echt ist. Auf dem Server liegen die Mails
wie die Dateien unverschlüsselt; der Zugang per Mailprogramm ist durch ein langes,
vom Server erzeugtes Passwort geschützt, ohne zusätzlichen Code. Offensichtlicher
Spam wird schon beim Empfang abgewiesen; was diese Prüfung besteht, landet im
Posteingang, einen Spamordner gibt es nicht. Ein vollständiger Schutz vor
Werbung, Tauschbörsen oder Spam ist ebenfalls nicht möglich.

### So sieht es aus

<p>
<img src="docs/bilder/startseite.png" width="49%" align="top" alt="Startseite mit grüner Anzeige „Eigenes VPN aktiv“, Links zu Nextcloud, Etherpad, den drei Verwaltungsbereichen und Sonstiges, unten Impressum, Version und Quelltext">
<img src="docs/bilder/nextcloud-anmeldung.png" width="49%" align="top" alt="Anmeldeseite von Nextcloud im Stil von FamilienWölkchen mit stehendem Zeichenregen und Wölkchen-Logo">
</p>
<p>
<img src="docs/bilder/vpn-anbieter.png" width="49%" align="top" alt="VPN-Verwaltung, Seite „VPN-Ausgangs-Mixer“">
<img src="docs/bilder/admin-uebersicht.png" width="49%" align="top" alt="Übersicht des Adminbereichs mit CPU-, RAM- und Festplattenanzeige">
</p>

**Vier Erscheinungsbilder zur Wahl.** Die Bilder oben zeigen Matrix, den
Standard. Mit einem Klick im Adminbereich sehen alle Seiten so aus:

| | Startseite | Adminbereich |
|---|---|---|
| **Matrix** (Standard, grüne Zeichen fallen im Hintergrund) | <img src="docs/bilder/startseite.png" width="380" alt="Startseite in Matrix: grüne Terminalschrift, links und rechts fallende grüne Zeichen auf Schwarz"> | <img src="docs/bilder/admin-uebersicht.png" width="380" alt="Adminbereich in Matrix"> |
| **Neon-Werkstatt** | <img src="docs/bilder/neon-startseite.png" width="380" alt="Startseite in der Neon-Werkstatt"> | <img src="docs/bilder/neon-admin.png" width="380" alt="Adminbereich in der Neon-Werkstatt"> |
| **Schlicht hell** | <img src="docs/bilder/hell-startseite.png" width="380" alt="Startseite in Schlicht hell: warmweiß mit Petrol"> | <img src="docs/bilder/hell-admin.png" width="380" alt="Adminbereich in Schlicht hell"> |
| **Schlicht dunkel** | <img src="docs/bilder/dunkel-startseite.png" width="380" alt="Startseite in Schlicht dunkel: dunkelgrau mit Bernstein"> | <img src="docs/bilder/dunkel-admin.png" width="380" alt="Adminbereich in Schlicht dunkel"> |

## Teil 2: Für Betreiber – Installation und Nutzung

> **Server mit x86- oder ARM-Prozessor.** FamilienWölkchen läuft auf Servern mit
> Intel- oder AMD-Prozessor („amd64“/„x86_64“) und auf Servern mit ARM-Prozessor
> („arm64“/„aarch64“, bei Hetzner etwa die CAX-Reihe). Das Startskript erkennt den
> Prozessor selbst und lädt die passenden Dateien. Andere Prozessoren gehen nicht.
> Was dein Server hat, zeigt `uname -m`: `x86_64` oder `aarch64`. Auf ARM ist
> FamilienWölkchen in einer emulierten ARM-Maschine getestet, die Messwerte zum
> Speicherbedarf stammen von x86-Servern.

Diese Anleitung gilt für v2.11. Du brauchst:

- einen frisch installierten Server mit Debian 13 (für amd64 oder arm64), der nur für
  FamilienWölkchen genutzt wird, als vollwertige virtuelle Maschine mit etwa
  zwei CPU-Kernen, 4 GB Arbeitsspeicher und 40 GB Speicherplatz (mindestens etwa
  25 GB; dann bleibt für Nextcloud nur wenig Platz) sowie öffentlicher IPv4; mit 2 GB
  Arbeitsspeicher läuft eine kleinere, gemessene Auswahl der Bestandteile;
- eine eigene Domain; die Namen `DEINE-DOMAIN`, `www`, `cloud`, `pad`, `mail`, `vpn`
  und `admin` (jeweils `.DEINE-DOMAIN`) zeigen mit einem A-Eintrag auf die IPv4 des
  Servers, bei IPv6 zusätzlich mit AAAA-Einträgen, dazu `v6check.DEINE-DOMAIN` nur mit
  AAAA; ohne Nextcloud entfällt `cloud`, ohne Etherpad `pad` (alle Einträge zum Abschreiben stehen unten unter
  „DNS-Einträge zum Abschreiben“);
- Port 25 für E-Mail, eingehend und ausgehend (bei manchen Anbietern muss er erst
  freigeschaltet werden); fehlt er, läuft die Installation trotzdem, Mailempfang
  und -versand bleiben aber ausgeschaltet, bis er funktioniert; außerdem sind die
  Ports 465 (Mailversand) und 993 (Mailabruf) geöffnet; mit XMPP auch 5222 und 5223
  für die Chat-Apps und, solange die Föderation an ist, 5269 für andere Chatserver;
- Reverse-DNS: Beim Serveranbieter zeigt der PTR-Eintrag der IPv4 (bei IPv6 auch der
  IPv6) auf `mail.DEINE-DOMAIN`. Nur die Hauptdomain braucht das, auch wenn der
  Server Mail für weitere Domains annimmt und verschickt: Empfänger prüfen den
  PTR-Eintrag gegen den Namen, mit dem sich der Server meldet (`mail.DEINE-DOMAIN`),
  nicht gegen die Absenderdomain. Weitere Domains weisen sich über SPF, DKIM und
  DMARC aus, die die Mailverwaltung für jede Domain vorgibt. Fehlt der PTR-Eintrag,
  warnt die Vorprüfung nur;
- SSH-Zugang mit Schlüssel als root oder mit sudo.

> 🧐 **Für Paranoide (im besten Sinne):** Du musst diesem Repository nicht vertrauen.
> Du kannst FamilienWölkchen jederzeit selbst neu entwickeln – mit oder ohne KI.
> Alles, was du dafür brauchst, ist letztlich die Spezifikation ([SPEC.md](SPEC.md))
> und die Bauanleitung ([PROMPT.md](PROMPT.md)). Unter uns: In der SPEC.md steckt
> eigentlich die Essenz der kompletten geistigen Arbeit und der diversen Tests, die in
> dieses Projekt geflossen sind – der Code ist im Grunde nur eine fleißige
> Übersetzung.

**1. Startskript herunterladen und prüfen.** Auf dem Server, als root:

```bash
mkdir -p /root/familienwoelkchen && cd /root/familienwoelkchen
```

```bash
curl -fLO https://github.com/diplomendstadium/FamilienWoelkchen/releases/download/v2.11/familienwoelkchen-install.sh
```

```bash
curl -fLO https://github.com/diplomendstadium/FamilienWoelkchen/releases/download/v2.11/familienwoelkchen-install.sh.sig
```

Der öffentliche Schlüssel des Herausgebers lautet:

```text
ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPGq8HBs2FY0oY1P3J0f3RTCerSrCauABqa1vi09OP6k
```

Schreibe ihn in eine Datei und lass dir den Fingerprint anzeigen:

```bash
echo 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPGq8HBs2FY0oY1P3J0f3RTCerSrCauABqa1vi09OP6k' > herausgeber.pub && ssh-keygen -l -E sha256 -f herausgeber.pub
```

Vergleiche den angezeigten Wert über einen zweiten, unabhängigen Weg (etwa die
Projektseite auf einem anderen Gerät oder eine Nachricht des Herausgebers) mit
`SHA256:DK6nxysu5WxUkUOh95H7zuizbvoKmk6ZGF+idXa1Mmo`. Stimmt er nicht, brich ab.
Dann die Signatur des Startskripts prüfen:

```bash
echo 'familienwoelkchen-release namespaces="familienwoelkchen-bootstrap" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPGq8HBs2FY0oY1P3J0f3RTCerSrCauABqa1vi09OP6k' > allowed_signers.bootstrap
```

```bash
ssh-keygen -Y verify -f allowed_signers.bootstrap -I familienwoelkchen-release -n familienwoelkchen-bootstrap -s familienwoelkchen-install.sh.sig < familienwoelkchen-install.sh
```

Nur wenn die Ausgabe mit `Good "familienwoelkchen-bootstrap" signature` beginnt,
geht es weiter. Das Startskript lädt die übrigen Dateien der Freigabe für den
Prozessor deines Servers, prüft jede gegen die eingebetteten Prüfsummen und startet
erst dann den Installer, der das signierte Manifest noch einmal vollständig prüft.

**2. Vorprüfung (ändert nichts).**

```bash
sh familienwoelkchen-install.sh --vorpruefung --domain DEINE-DOMAIN --ipv6 nein
```

Gib mit `--ipv6 ja` oder `--ipv6 nein` an, ob der Server IPv6 nutzen soll. Ohne diese
Angabe bricht die Vorprüfung auf einem Server mit IPv6-Adresse ab, weil sie nicht
weiß, welche DNS-Einträge sie verlangen soll. Mit `ja` prüft sie zusätzlich die
AAAA-Einträge, `v6check.DEINE-DOMAIN` und den PTR-Eintrag der IPv6. Vorher fragt sie
die wählbaren Komponenten ab (siehe Schritt 3), weil sie nur deren DNS-Namen prüft; mit
`--komponenten` entfällt die Rückfrage. Die Vorprüfung nennt jede fehlende
Voraussetzung mit genauer Abhilfe. Manche Prüfungen bauen aufeinander auf; fehlt etwa die
öffentliche IPv4, stehen DNS und Mail noch aus und werden getrennt gezählt.

**3. Installation.**

```bash
sh familienwoelkchen-install.sh --domain DEINE-DOMAIN
```

Der Installer fragt nach IPv6, nach den wählbaren Komponenten, bei Nextcloud nach der
Größe ihres Speichers (mit Empfehlung) und zeigt den Fingerprint noch einmal zur
Bestätigung. Immer dabei sind Startseite und Verwaltung, Mail und das WireGuard-VPN.
Nextcloud, Etherpad, die Lernspiele, die DNS-Filterlisten, den Tor-Modus, die
Tor-Freigaben, XMPP und GPS beantwortest du jeweils mit `ja` oder `nein`; jede Frage nennt den nötigen
DNS-Namen, den Arbeitsspeicher und den Platz, am Ende kommt eine Zusammenfassung.
Ohne Nextcloud brauchst du keinen DNS-Eintrag für `cloud.`, und der Server kommt mit
weniger Platz und Arbeitsspeicher aus.
Ohne Rückfragen gibst du die Wahl mit `--komponenten` an, etwa
`--komponenten nextcloud,etherpad,lernspiele,dnsfilter,tor,torfreigaben,xmpp,gps` oder `--komponenten keine`;
`--help` nennt alle Optionen. Später wählst du das alles im Adminbereich. Am Ende zeigt er die
Startpasswörter für admin, mail und vpn (mit den Tor-Freigaben auch für tor, mit GPS auch für gps, mit Nextcloud auch für deren Konto) **einmalig**; schreibe sie sofort in deinen
Passwortmanager.

Die Installation prüft diese Voraussetzungen zuerst und bricht mit einer
verständlichen Erklärung ab, wenn etwas Zwingendes fehlt; bei Port 25 warnt sie nur.

Wenn die Installation Firewall oder SSH umstellt, bittet sie dich, ein **zweites
Terminal** zu öffnen, dich dort neu per SSH anzumelden und
`sudo familienwoelkchen install --ssh-bestaetigen` einzugeben. So ist bewiesen, dass
du nach der Umstellung noch hineinkommst. Bestätigst du nicht innerhalb von
9 Minuten (einstellbar 2 bis 30), nimmt der Server die Umstellung von selbst zurück,
auch wenn die Verbindung abgebrochen ist.

Die Installation entfernt außerdem den QEMU-Gastagenten (`qemu-guest-agent`) und
schaltet cloud-init ab, damit der Serveranbieter nicht über die Virtualisierung in den
Server eingreifen kann (siehe „Schutz gegen Zugriffe beim Serveranbieter“). Die
Funktion „Root-Passwort zurücksetzen“ in der Konsole des Anbieters wirkt danach nicht
mehr.

**4. DNS-Einträge für Mail.** Öffne nach der Installation die Mailverwaltung
(`mail.DEINE-DOMAIN`). Sie zeigt für jede Maildomain die nötigen Einträge (MX, SPF,
DKIM, DMARC) und prüft, ob sie stimmen. Trage sie bei deinem DNS-Anbieter ein. Hast du
einen Eintrag geändert, sieht „DNS jetzt prüfen“ den neuen Stand sofort, sobald dein
DNS-Anbieter ihn ausliefert; der Server vergisst dafür vorher seine zwischengespeicherte
Antwort.

### DNS-Einträge zum Abschreiben

Keine Sorge, du musst dafür nichts über DNS wissen: Schreib die Werte einfach ab. Die
Tabellen sind wie die DNS-Verwaltung bei Netcup aufgebaut (Host, Typ, Ziel); andere
Anbieter heißen die Spalten ähnlich, etwa „Name“, „Art“ und „Wert“. Als Host trägst du
nur den vorderen Teil ein, `@` steht für die Domain selbst. Stimmt etwas nicht,
sagen dir die Vorprüfung des Installers und später die Domainprüfung in der
Mailverwaltung (`mail.DEINE-DOMAIN`, Seite der Domain, „DNS jetzt prüfen“) genau,
welcher Eintrag fehlt oder falsch ist und was dort stehen muss. Die Mailverwaltung
zeigt die Werte für jede Domain fertig zum Kopieren an, auch die langen.

**Erst eintragen, dann ausprobieren.** Wurde ein Name wie `mail.DEINE-DOMAIN`
schon einmal abgefragt, bevor sein Eintrag existierte (etwa von einem Browser oder
Mailprogramm), merken sich Router und Internetanbieter die Antwort „gibt es nicht“;
bei Netcup bis zu einen Tag. Dann findet zum Beispiel Thunderbird die Einstellungen,
kann sich aber „nicht mit dem Server verbinden“, obwohl alles richtig eingetragen
ist und die Domainprüfung grün zeigt. Abhilfe: den Router neu starten, am Rechner
vorübergehend einen öffentlichen DNS-Server eintragen oder bis zum nächsten Tag
warten.

**Zur Installation – Hauptdomain** (die Domain, die du dem Installer gibst).
`IPV4` und `IPV6` sind die Adressen deines Servers, `HAUPTDOMAIN` deine Domain:

| Host | Typ | Ziel | Wann |
|---|---|---|---|
| `@` | A | `IPV4` | immer |
| `www` | A | `IPV4` | immer |
| `cloud` | A | `IPV4` | nur mit Nextcloud |
| `mail` | A | `IPV4` | immer |
| `vpn` | A | `IPV4` | immer |
| `admin` | A | `IPV4` | immer |
| `pad` | A | `IPV4` | nur mit Etherpad |
| `lernen` | A | `IPV4` | nur mit den Lernspielen |
| `tor` | A | `IPV4` | nur mit den Tor-Freigaben |
| `xmpp` | A | `IPV4` | nur mit XMPP |
| `gruppen.xmpp` | A | `IPV4` | nur mit XMPP |
| `gps` | A | `IPV4` | nur mit GPS |
| `@`, `www`, `cloud`, `mail`, `vpn`, `admin` (und `pad`, `lernen`, `tor`, `xmpp`, `gruppen.xmpp`, `gps`) | AAAA | `IPV6` | nur mit IPv6, je Name ein Eintrag |
| `v6check` | AAAA | `IPV6` | nur mit IPv6; hier **kein** A-Eintrag |
| `@` | MX | `mail.HAUPTDOMAIN` mit Priorität `10` | für Mail |
| `@` | TXT | `v=spf1 a:mail.HAUPTDOMAIN -all` | für Mail |
| `_dmarc` | TXT | `v=DMARC1; p=reject; adkim=s; aspf=s` | für Mail |
| `fw1._domainkey` | TXT | Schlüssel aus der Mailverwaltung (beginnt mit `v=DKIM1; k=rsa; p=`) | nach der Installation |

Dazu kommt der **Reverse-DNS (PTR)**, den du nicht in der DNS-Verwaltung der Domain,
sondern in der Serververwaltung deines Anbieters setzt (bei Netcup im
Server Control Panel beim jeweiligen Server): IPv4 (und mit IPv6 auch die IPv6)
→ `mail.HAUPTDOMAIN`. Bestehende Einträge für dieselben Hosts (etwa ein A-Eintrag
`@` auf eine Parkseite des Anbieters oder ein fremder MX) löschst du.

**Zur Installation – weitere Domains** (Maildomains, die du später in der
Mailverwaltung hinzufügst). Sie brauchen keine A- oder AAAA-Einträge und keinen
eigenen PTR. `DOMAIN` ist die weitere Domain; `TOKEN` und den DKIM-Schlüssel zeigt die
Mailverwaltung, sobald du die Domain dort angelegt hast:

| Host | Typ | Ziel | Wann |
|---|---|---|---|
| `_familienwoelkchen` | TXT | `familienwoelkchen-nachweis=TOKEN` | immer (Nachweis, dass dir die Domain gehört; darf danach bleiben) |
| `@` | MX | `mail.HAUPTDOMAIN` mit Priorität `10` | immer |
| `@` | TXT | `v=spf1 a:mail.HAUPTDOMAIN -all` | immer |
| `_dmarc` | TXT | `v=DMARC1; p=reject; adkim=s; aspf=s` | immer |
| `fw1._domainkey` | TXT | Schlüssel aus der Mailverwaltung | immer |
| `autoconfig` | CNAME | `mail.HAUPTDOMAIN` | freiwillig, damit Thunderbird die Einstellungen selbst findet |

**Nach der Einrichtung – Beispiel Hauptdomain.** So sieht es fertig aus für die
Hauptdomain `beispielfamilie.example` mit IPv6, Server `203.0.113.10` und `2001:db8::10`
(Beispielnamen und -adressen, die es absichtlich nicht gibt; der DKIM-Schlüssel ist
gekürzt):

| Host | Typ | Ziel |
|---|---|---|
| `@` | A | `203.0.113.10` |
| `www` | A | `203.0.113.10` |
| `cloud` | A | `203.0.113.10` |
| `pad` | A | `203.0.113.10` |
| `mail` | A | `203.0.113.10` |
| `vpn` | A | `203.0.113.10` |
| `admin` | A | `203.0.113.10` |
| `@` | AAAA | `2001:db8::10` |
| `www` | AAAA | `2001:db8::10` |
| `cloud` | AAAA | `2001:db8::10` |
| `pad` | AAAA | `2001:db8::10` |
| `mail` | AAAA | `2001:db8::10` |
| `vpn` | AAAA | `2001:db8::10` |
| `admin` | AAAA | `2001:db8::10` |
| `v6check` | AAAA | `2001:db8::10` |
| `@` | MX | `mail.beispielfamilie.example` (Priorität `10`) |
| `@` | TXT | `v=spf1 a:mail.beispielfamilie.example -all` |
| `_dmarc` | TXT | `v=DMARC1; p=reject; adkim=s; aspf=s` |
| `fw1._domainkey` | TXT | `v=DKIM1; k=rsa; p=MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEA…` |

PTR beim Anbieter: `203.0.113.10` → `mail.beispielfamilie.example`, `2001:db8::10` →
`mail.beispielfamilie.example`.

**Nach der Einrichtung – Beispiel weitere Domain** `oma-und-opa.example`, die Mail über
denselben Server verschickt:

| Host | Typ | Ziel |
|---|---|---|
| `_familienwoelkchen` | TXT | `familienwoelkchen-nachweis=3q8ZkT…` (Wert aus der Mailverwaltung) |
| `@` | MX | `mail.beispielfamilie.example` (Priorität `10`) |
| `@` | TXT | `v=spf1 a:mail.beispielfamilie.example -all` |
| `_dmarc` | TXT | `v=DMARC1; p=reject; adkim=s; aspf=s` |
| `fw1._domainkey` | TXT | `v=DKIM1; k=rsa; p=MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEA…` (eigener Schlüssel dieser Domain) |
| `autoconfig` | CNAME | `mail.beispielfamilie.example` |

Neue Einträge brauchen meist einige Minuten, bei manchen Anbietern auch länger, bis
sie überall sichtbar sind. Die Vorprüfung kannst du beliebig oft
wiederholen; sie verändert nichts.

**Neuinstallation auf derselben Domain.** Mit einem Vollbackup geht das, ohne dass
jemand etwas merkt: [Server neu installieren oder umziehen](#server-neu-installieren-oder-umziehen).
Stellst du dagegen keine Sicherung mit Mail wieder her, erzeugt der Server
für jede Maildomain einen **neuen DKIM-Schlüssel**. Ersetze dann beim DNS-Anbieter den
TXT-Eintrag `fw1._domainkey.DOMAIN` jeder Maildomain durch den neuen Wert aus der
Mailverwaltung. Solange dort noch der alte Schlüssel steht, scheitert die
DKIM-Prüfung bei den Empfängern, und deine Mails landen im Spam oder werden
abgelehnt. Die Mailverwaltung zeigt das als falschen DKIM-Eintrag an. Hat der neue
Server eine andere IP-Adresse, passe auch A-, AAAA- und PTR-Einträge an.

**IPv6 nachträglich ein- oder ausschalten.** Hast du ohne IPv6 installiert und willst
es später nutzen (oder umgekehrt), trage zuerst die AAAA-Einträge ein (siehe
„DNS-Einträge zum Abschreiben“; zum Ausschalten entfernst du sie) und setze den PTR
der IPv6. Dann im Terminal:

```bash
sudo familienwoelkchen install --ipv6 ja
```

Der Installer erklärt, was sich ändert, prüft die Einträge, bevor er etwas umstellt,
und fragt nach. Weil dabei Firewall und SSH umgestellt werden, bestätigst du wie bei
der Installation aus einem zweiten Terminal mit
`sudo familienwoelkchen install --ssh-bestaetigen`. Mit `--ipv6 nein` schaltest du
IPv6 wieder aus.

### Startseite und „Sonstiges“

Unter `DEINE-DOMAIN` steht eine schlichte Startseite mit Links zu allen Bereichen.
Oben neben dem Namen zeigt ein Punkt, ob das Gerät gerade über das eigene VPN verbunden ist:
grün mit „Eigenes VPN aktiv“, sonst rot mit „Ohne eigenes VPN“; ein Klick darauf
erklärt es. Geräte im Tor-Modus sehen Rot, weil ihre Verbindungen über das Tor-Netz
kommen und der Server sie nicht von fremden unterscheiden kann. Unten stehen drei
Knöpfe nebeneinander: **Impressum**, die installierte Version (etwa „v2.0“) und
**Quelltext/GitHub**. „Sonstiges“ führt zuerst zu den Lernspielen (siehe unten) und
dann zu kleinen Spielen und Werkzeugen, die ganz im Browser laufen: AudioTeppich (ein
endloser Klangteppich aus Podcast-Gemurmel), CookieCollector (öffnet per Klick
zufällige bekannte Seiten, damit ein Browser ohne Cookies nicht auffällt), EinhornBall
(Partyspiel für bis zu zehn Spieler), Kfz-Kosten (Kosten pro Kilometer und Monat samt
Wertverlust; die Kilometerkurve beginnt nach drei Monaten, wenn genug Daten da sind)
und Zählerstände (Strom, Wasser und Gas; nach einem Umzug oder Zählertausch setzt man
beim ersten Stand des neuen Zählers das Häkchen „neuer Zähler“, dann zählt der Sprung
nicht als Verbrauch, und die Schaubilder zeigen den Wechsel als gestrichelte Linie).
Was man dort eingibt, bleibt auf dem eigenen Gerät. Kfz-Kosten und Zählerstände
fragen zuerst nach deiner JSON-Datei oder beginnen eine neue; gespeichert wird nur in
diese Datei, nicht im Browser. Jedes Werkzeug lässt sich
im Browser als App installieren („Zum Startbildschirm hinzufügen“) und erscheint dann
als „FamilienWölkchen · NAME“ mit eigenem Symbol; es funktioniert danach auch ohne
Netz. Jedes Werkzeug ist eine einzelne HTML-Datei, die man auch herunterladen und
lokal öffnen kann. Der Link „← FamilienWölkchen“ oben führt zurück.
Kfz-Kosten erklärt sich über den Knopf „Hilfe“.

**Domain-Abkürzung.** Besitzt du weitere Domains, kann jede davon direkt zu einem
Werkzeug, zu den Lernspielen, zur Startseite oder zu einem bestimmten Pad führen,
etwa eine kurze Domain zum 1x1-Trainer. Das ist eine Spielerei und ganz freiwillig. Eingerichtet wird es im
Adminbereich unter „Domain-Abkürzung“; welche DNS-Einträge du dafür beim
Domainanbieter brauchst, zeigt dir die Seite dort in einer Tabelle.

Der Knopf **Impressum** steht in der Fußleiste der Startseite und von „Sonstiges“.
Solange du nichts eingetragen hast, zeigt er einen allgemeinen Text: privates Projekt
für den Eigenbedarf, keine Verantwortung, Unbeteiligte bitte weitergehen. **Passe
diesen Text an** (Adminbereich, Feld „Impressum“): Ob und welche Angaben du machen
musst, hängt von deiner Lage ab; FamilienWölkchen kann das nicht für dich
entscheiden.

AudioTeppich lädt Podcast-Feeds und -Folgen über einen kleinen Abrufdienst auf deinem
Server, weil viele Podcast-Server Webseiten den direkten Abruf verbieten. Dieser
Abrufdienst antwortet nur Geräten, die über das eigene VPN verbunden sind (nicht im
Tor-Modus); aus dem übrigen Internet ist er gesperrt, damit dein Server nicht zum
offenen Download-Relais wird. Er speichert nichts und erreicht keine Adressen im
eigenen Netz. Hast du AudioTeppich als Datei auf deinem Gerät gespeichert, braucht
der Abrufdienst seine vollständige Adresse mit Schlüssel: Öffne über das VPN
`https://DEINE-DOMAIN/werkzeuge/proxy.php` im Browser und trage die angezeigte
Adresse in AudioTeppich unter „Werkstatt → Proxy“ ein.

<p>
<img src="docs/bilder/startseite-ohne-vpn.png" width="49%" align="top" alt="Startseite ohne eigenes VPN: rote Anzeige „Ohne eigenes VPN“">
<img src="docs/bilder/sonstiges.png" width="49%" align="top" alt="Seite Sonstiges mit den Spielen und Werkzeugen">
</p>

### Lernspiele (1x1-Trainer und Erdkundig)

Die beiden Lernspiele laufen unter `https://lernen.DEINE-DOMAIN/`. Dafür brauchst du
den DNS-Eintrag `lernen` (siehe „DNS-Einträge zum Abschreiben“). Fehlt er nach einem
Update von einer Version vor 1.8 noch, läuft alles andere normal weiter; der Adminbereich zeigt dann
unter **Lernspiele** die nötigen Einträge, und sobald sie stimmen, schalten sich die
Spiele ein (der Server prüft täglich, oder du klickst „Jetzt prüfen“). Die früheren
Adressen unter `/werkzeuge/` leiten dann dorthin weiter. Spielstände von früher
übernehmen die neuen Seiten nicht; alle fangen neu an.

- **Ohne Konto** spielt man wie bisher: Der Stand bleibt im Browser, „Daten sichern
  oder laden“ speichert ihn als Datei. Eine Bestenliste gibt es ohne Konto nicht.
- **Mit Konto** speichert der Server den Spielstand; ein Konto gilt für beide Spiele.
  Angemeldete sehen in jedem Spiel die Bestenliste aller, die dort schon an einem Tag
  mindestens zehn Aufgaben gelöst haben. Kinder wählen ihren Benutzernamen selbst
  (bitte nicht den echten Namen) und ein Passwort mit mindestens sechs Zeichen. Eine
  Anmeldung gilt zwölf Stunden ab der letzten Aktion. Konten funktionieren nur
  online.
- **Einladungscodes** erzeugst du im Adminbereich unter **Lernspiele**: Bezeichnung
  (etwa „Klasse 3b“) und Anzahl (bis 500) angeben, du bekommst eine Textdatei mit
  einem Zettel je Code zum Ausdrucken und Zerschneiden. Jeder Code gilt acht Wochen
  und genau einmal; einen ganzen Stapel kannst du widerrufen. Die Codes siehst du nur
  dieses eine Mal.
- **Konten verwalten:** Die Liste zeigt Benutzername, Monat der Erstellung und
  Zustand. Du kannst ein Konto sofort löschen oder ein neues Passwort setzen, etwa
  wenn ein Kind seines vergessen hat. Kinder können ihr Konto selbst löschen; eine
  Anmeldung innerhalb von 24 Stunden macht das rückgängig. Konten, mit denen ein
  Jahr lang nicht gespielt wurde, löscht der Server von selbst.
- **Statistik:** nur Summen über alle Konten (aktive Konten, gelöste Aufgaben,
  Aufgaben je Konto und Tag für 7 Tage, 4 Wochen und 12 Monate); Werte unter 5
  bleiben verborgen.
- **Kontakt:** Die Spiele nennen `1x1@DEINE-DOMAIN` und `erdkundig@DEINE-DOMAIN`, um
  nach Einladungscodes zu fragen. Auf den Seiten stehen sie so, dass Menschen sie
  lesen, Adresssammler sie aber nicht finden (dasselbe gilt für Mailadressen in
  deinem Impressum). Beide Adressen landen in deinem Sammelpostfach; in
  der Mailverwaltung sind sie deutlich markiert, und du kannst sie dort sperren.
- **Datenschutz:** Die Seite `lernen.DEINE-DOMAIN/datenschutz/` erklärt Eltern und
  Kindern in einfacher Sprache, was gespeichert wird. Als Verantwortlicher gilt, wer
  im Impressum steht; passe dein Impressum deshalb an.
- Die Lernspiele sind in den Sicherungen enthalten, auch verteilte Einladungscodes: Sie
  gelten nach einer Neuinstallation bis zu ihrem Ablauf weiter. Abwählen kannst du sie im
  Adminbereich; dabei werden alle Konten und Spielstände gelöscht.

### Tor-Freigaben (Dateien über Onion-Adressen weitergeben)

Mit den Tor-Freigaben schickst du einzelne Dateien an Menschen, die kein Konto bei
dir haben, etwa Unterlagen an eine Beratungsstelle. Verwaltet werden sie unter
`https://tor.DEINE-DOMAIN/` mit einem eigenen Zugang (Benutzer `hausmeister`, eigenes
Passwort, eigener zweiter Faktor). Der Adminbereich sieht deine Freigaben nicht.

- **Erstes Passwort.** Hast du die Tor-Freigaben bei der Installation gewählt, steht
  ihr Startpasswort bei den anderen. Kamen sie mit einem Update oder hast du sie
  später im Adminbereich gewählt, setzt du das erste Passwort im Terminal:
  `sudo familienwoelkchen account-reset tor`. Bis dahin ist der Zugang gesperrt.
- **Freigabe anlegen.** Unter „Neue Freigabe“ wählst du die Datei, wie
  lange sie bereitsteht (1 bis 31 Tage) und wie oft sie geladen werden darf (einmal,
  zehnmal oder unbegrenzt bis zum Ablauf). Der Browser schlägt ein Passwort aus fünf
  Wörtern vor; ein eigenes braucht mindestens 12 Zeichen. Er verschlüsselt die Datei
  samt Namen und lädt nur das Verschlüsselte hoch. Danach siehst du **einmal** den
  Link (`http://….onion/`) und das Passwort. Schicke beides auf **getrennten Wegen**,
  etwa den Link per Mail und das Passwort per Telefon.
- **Abholen.** Die Empfängerin öffnet den Link im [Tor Browser](https://www.torproject.org/download/),
  gibt das Passwort ein und speichert die Datei. Die Seite prüft das Passwort, bevor
  der Download zählt. Ohne JavaScript gibt es die verschlüsselte Datei mit einer
  Anleitung für das Programm [age](https://age-encryption.org/).
- **Ende.** Nach Ablauf oder wenn du die Freigabe beendest, löscht der Server Datei
  und Onion-Adresse sofort. Nach dem letzten erlaubten Download ist die Seite sofort
  zu; Datei und Adresse verschwinden zwei Minuten später, damit Tor den Download
  noch fertig ausliefert. Der Eintrag bleibt dir
  noch 30 Tage mit seinen Zählern sichtbar. Höchstens 20 Freigaben sind gleichzeitig
  aktiv.
- **Große Dateien.** Eine feste Grenze gibt es nicht: Eine Datei darf so groß sein wie der
  freie Platz im Speicherbereich der Tor-Freigaben (anfangs 500 MB); die Seite nennt ihn.
  Dauert der Upload länger als deine Anmeldung gilt (acht Stunden), meldest du dich in einem
  neuen Tab wieder an und setzt ihn fort. Über Tor ist der Download langsam, 1 GB braucht
  oft eine Viertelstunde und länger. Ab etwa 1 GB lädt die Empfängerin am besten die
  verschlüsselte Datei und entschlüsselt sie mit dem Programm age; im Browser muss sie ganz
  in den Arbeitsspeicher passen.
- **Speicher.** Im
  Adminbereich unter **Tor-Freigaben** vergrößerst du den Speicherbereich, wählst die Komponente ab
  (dabei wird alles gelöscht) oder siehst, warum ein Update sie nicht eingeschaltet
  hat.
- **Nicht in Sicherungen.** Freigaben sind bewusst in keiner Sicherung enthalten.
  Installierst du den Server neu, gelten verschickte Links nicht mehr.
- **Ehrliche Grenzen.** Wer deinen Server ohnehin kennt und beobachtet, wann er
  erreichbar ist, kann eine Onion-Adresse mit ihm in Verbindung bringen. Auf SSDs und
  in Snapshots des Anbieters können gelöschte Daten physisch erhalten bleiben; weil
  dort nur Verschlüsseltes liegt, schützt das Passwort den Inhalt trotzdem.

### XMPP (eigener Chat)

Mit XMPP hat jedes Konto eine Chatadresse wie `anna@xmpp.DEINE-DOMAIN`. Gechattet wird
mit freien Apps: [Conversations](https://f-droid.org/packages/eu.siacs.conversations/)
(Android, aus F-Droid kostenlos), [Monal](https://monal-im.org/) (iPhone, iPad, Mac),
[Gajim](https://gajim.org/) (Windows, Linux) und [Dino](https://dino.im/) (Linux). Die
Seite `https://xmpp.DEINE-DOMAIN/` erklärt das Einrichten für alle, die du einlädst.
Im Adminbereich unter **XMPP** verwaltest du alles:

- **Konten.** Du legst ein Konto mit einem Namen an und bekommst **einmal** das
  Passwort aus fünf Wörtern. Du siehst alle Konten mit Herkunft (von dir, über die PIN,
  aus einem Block), setzt neue Passwörter und löschst jedes Konto. Höchstens 500
  Konten passen auf den Server.
- **Blöcke.** Für eine Gruppe, etwa eine Schulklasse, legst du 1 bis 200 Konten auf
  einmal an. Namen und Passwörter werden gewürfelt, alle stehen schon gegenseitig in
  ihren Kontaktlisten, und du bekommst eine Liste zum Ausdrucken. Ein Block gilt bis zu
  einem Datum (höchstens ein Jahr); danach löscht der Server alles. Du kannst ihn
  verlängern, alle Passwörter neu würfeln oder ihn sofort löschen.
- **Aufräumen.** Ein Konto, das sich 6 Monate nicht an- oder abgemeldet hat, löscht der
  Server automatisch; 14 Tage vorher bekommst du eine Mail. In der Kontenliste steht bei
  jedem Konto, ab wann es gelöscht wird. Mit „Nicht automatisch löschen“ behältst du
  ein Konto trotzdem. Der Name eines gelöschten Kontos bleibt ein Jahr gesperrt, damit
  niemand Nachrichten an die frühere Person bekommt. Außerdem streicht der Server
  Handys und Rechner, die 4 Wochen nicht online waren, aus der OMEMO-Geräteliste ihres
  Kontos; dann verschlüsseln Kontakte nicht mehr für das alte Gerät. Eine App, die
  doch noch benutzt wird, trägt sich beim nächsten Verbinden selbst wieder ein.
- **PIN.** Setzt du eine PIN (mindestens 8 Zeichen, gültig bis zu 90 Tage, Standard
  14), kann sich jeder, der sie kennt, auf der öffentlichen Seite selbst ein Konto mit
  eigenem Namen anlegen, bis zur eingestellten Höchstzahl. Falsche PINs sind streng
  begrenzt; nach 100 Fehlversuchen schließt die Seite und du bekommst eine Mail. Einmal
  am Tag meldet der Server, wie viele Konten über die PIN entstanden sind.
- **Föderation.** Standardmäßig können deine Leute auch mit Menschen auf anderen
  XMPP-Servern schreiben. Das kannst du abschalten; dann kommt auch kein Spam von
  fremden Servern an, aber iPhones bekommen keine Benachrichtigungen mehr, weil der
  Pushdienst der App selbst ein fremder Server ist.
- **Statistik.** Für 31 Tage siehst du Nachrichten je Tag (einzeln und in Gruppen),
  aktive Konten, Konten insgesamt, Uploads und den belegten Speicher. Wer mit wem
  schreibt, zählt der Server nicht.
- **Reaktionen.** Auf Nachrichten lässt sich mit Emojis reagieren, einzeln und in
  Gruppen, wenn die App es kann (etwa Conversations: Nachricht lange drücken). Auf
  Gruppennachrichten aus der Zeit vor v2.11 geht das nicht. Die Emojis selbst sind
  nicht Ende-zu-Ende-verschlüsselt, die Nachrichten schon.
- **Grenzen.** Kein Chatverlauf auf dem Server; Nachrichten an ein Gerät, das 30 Tage
  nicht online war, verfallen. Gruppenchats sind nur für Mitglieder und merken sich
  die letzten 20 Nachrichten bis zum nächsten Neustart. Bilder und Dateien: höchstens
  20 MB je Datei und 100 MB je Konto und Tag, nach 7 Tagen gelöscht. XMPP hat einen
  eigenen Speicherbereich von anfangs 500 MB, den du hier vergrößern kannst.
- **Ehrlich gesagt.** Die Ende-zu-Ende-Verschlüsselung (OMEMO) machen die Apps; der
  Server kennt aber Kontaktlisten und Gruppen. Anrufe zwischen den Apps klappen nicht
  in jedem Netz, weil FamilienWölkchen keinen Vermittlungsserver dafür betreibt.
  Konten, Kontakte und Gruppen stehen in den Sicherungen, verschickte Bilder nur im
  Vollbackup.
- **Auf kleinen Servern.** Auf einem Server mit 2 GB Arbeitsspeicher passen nicht alle
  Komponenten zusammen: Wer dort XMPP will, lässt eine andere weg, etwa Etherpad.

### GPS (Handys auf der Karte)

Unter `https://gps.DEINE-DOMAIN/` siehst du mit einem eigenen Zugang (Benutzer
`hausmeister`, eigenes Passwort, eigener zweiter Faktor), wo die eingerichteten Handys
sind. Der Adminbereich sieht keine Standorte.

- **Einschalten.** Du brauchst den DNS-Eintrag `gps` (siehe „DNS-Einträge zum
  Abschreiben“) und etwa 1,5 GB Platz für die Karte. Danach wählst du GPS im Adminbereich
  unter **GPS**. Das erste Passwort setzt du im Terminal mit
  `sudo familienwoelkchen account-reset gps`; hast du GPS schon bei der Installation
  gewählt, steht es bei den anderen Startpasswörtern.
- **Handy einrichten.** Unter „Geräte“ legst du ein Gerät an. Die Seite führt durch die
  App [OwnTracks](https://f-droid.org/packages/org.owntracks.android/) (kostenlos aus
  F-Droid, braucht keine Google-Dienste) und zeigt **einmal** einen Knopf und einen
  QR-Code, die Adresse, Benutzername und Passwort eintragen. Vorher schaltest du in der
  App unter „Remote Control“ den Punkt „Allow external configuration“ ein, danach wieder
  aus. Eintragen von Hand geht weiterhin.
- **„HTTP code 401“ in der App** heißt: Benutzername oder Passwort stimmt nicht. Wähle beim
  Gerät „Neues Passwort“ und richte es damit neu ein.
- **Genau oder sparsam.** Im App-Modus „Bewegung“ ist der Standort genau, der Akku leert
  sich aber schneller; ein Intervall von 60 statt 10 Sekunden hilft. „Wesentliche
  Änderungen“ schont den Akku am meisten. Ohne Google-Dienste ist das oft ungenau,
  manchmal um mehrere Kilometer, weil das Handy dann nur Funkzellen und WLAN auswertet.
- **Verlauf.** Wähle ein Gerät und ziehe den Regler, um zu sehen, wo es wann war. Nach 24
  Stunden löscht der Server jeden Standort.
- **Live-Standort teilen.** Ein Live-Link zeigt allen, die ihn haben, für 4, 8, 12 oder 24
  Stunden den Standort eines Geräts, **auch jede neue Position**. Wer ihn öffnet, kann die
  Bewegung also mitverfolgen und selbst aufbewahren. Den Weg davor zeigt er nicht. Du
  kannst jeden Link vorher beenden.
- **Nur Deutschland.** Verlässt ein Handy die Karte, erscheint statt der Karte ein Link zu
  OpenStreetMap. Erst wenn du ihn anklickst, erfährt OpenStreetMap den Ort.
- **Anhalten.** Ein angehaltenes Gerät wird nicht mehr verfolgt; sein Verlauf und seine
  Links sind sofort gelöscht.
- **Ehrliche Grenzen.** Die Standorte der letzten 24 Stunden liegen lesbar auf deinem
  Server. Richte nur Handys von Menschen ein, die davon wissen und einverstanden sind.
  Die Karte in der App selbst lädt OwnTracks direkt von OpenStreetMap. Geräte und
  laufende Links stehen in den Sicherungen, Standorte nie.

### Die Verwaltungsbereiche

FamilienWölkchen hat drei getrennte Verwaltungsbereiche: `admin.DEINE-DOMAIN`
(Server, Updates, Sicherung), `mail.DEINE-DOMAIN` (E-Mail) und `vpn.DEINE-DOMAIN`
(VPN-Geräte). Je nach Auswahl kommen bis zu zwei dazu: `tor.DEINE-DOMAIN` mit den
Tor-Freigaben und `gps.DEINE-DOMAIN` mit GPS. Jeder Bereich hat den Benutzernamen `hausmeister`, aber ein eigenes
Passwort und einen eigenen zweiten Faktor. Wer einen Bereich öffnen kann, kommt
damit nicht in die anderen. Die Anmeldeseite fragt nur das Passwort ab; der Name
steht fest. Passwortmanager speichern den Eintrag trotzdem unter `hausmeister`.

**Initialpasswörter.** Die Installation zeigt die Initialpasswörter genau einmal im
Terminal an: drei für admin, mail und vpn, je eines mehr für die gewählten
Tor-Freigaben, GPS und Nextcloud (dort das Konto `hausmeister`), also höchstens sechs.
Sie nennt jeden Eintrag und wartet, bis du `notiert` eintippst; danach löscht sie den
Bildschirm. Trage sie sofort in deinen Passwortmanager ein. Eine wiederholte
Installation zeigt sie nicht erneut an. Installierst du ohne Terminal (etwa per
Skript), musst du ausdrücklich angeben, wohin die Passwörter geschrieben werden, zum
Beispiel `--zugangsdaten-fd 3 3>/root/zugangsdaten.txt`. Der Installer nimmt dafür nur
eine Pipe oder eine eigene Datei von root an und setzt deren Rechte vor dem Schreiben
auf 0600. Lösche die Datei danach sicher. Ohne diese Angabe bricht die Installation ab, bevor sie etwas ändert.

**Erste Anmeldung in jedem Bereich:**

1. Mit dem Initialpasswort anmelden.
2. Ein neues Passwort mit mindestens 20 Zeichen festlegen (Leerzeichen, Umlaute und
   Sonderzeichen sind erlaubt; es gibt keine Regeln für Zeichenarten).
3. Den zweiten Faktor einrichten: Den angezeigten QR-Code mit einer
   Authenticator-App scannen oder den Text darunter eintragen und den sechsstelligen
   Code zur Bestätigung eingeben. Geeignet sind etwa KeePassXC, Aegis, FreeOTP oder
   die Authenticator-Apps der großen Anbieter.
4. Die zehn **Wiederherstellungscodes** sicher aufbewahren, getrennt vom Gerät mit der
   App. Sie werden nur dieses eine Mal angezeigt.

**Handy verloren?** Melde dich mit Passwort und einem Wiederherstellungscode an. Jeder
Code gilt genau einmal. Richte danach unter „Konto“ sofort einen neuen Faktor ein
und erzeuge neue Codes; die alten werden dabei ungültig.

**Alles verloren?** Fehlen Passwort oder Faktor und alle Codes, hilft nur der
Notfallbefehl auf dem Server. Er läuft nur als Root in einem Terminal, fragt zur
Bestätigung den Namen des Zugangs ab, zeigt ein neues Initialpasswort und erzwingt
danach wieder Passwortwechsel und Faktoreinrichtung:

```bash
sudo familienwoelkchen account-reset admin
```

Statt `admin` geht auch `mail`, `vpn`, `tor` (mit den Tor-Freigaben), `gps` (mit GPS:
`sudo familienwoelkchen account-reset gps`) oder `nextcloud-hausmeister` (dort ohne
erzwungenen Passwortwechsel, weil Nextcloud ihn nicht kennt). Einen Weg über
die Webseite gibt es dafür bewusst nicht.

<p>
<img src="docs/bilder/vpn-uebersicht.png" width="49%" align="top" alt="Übersicht der VPN-Verwaltung mit Geräten und ihren Modi">
<img src="docs/bilder/admin-uebersicht.png" width="49%" align="top" alt="Übersicht des Adminbereichs">
</p>

### Nextcloud (Dateien und Notizen)

Nextcloud läuft unter `cloud.DEINE-DOMAIN` und trägt Namen, Farben, Hintergrund
und Wölkchen-Logo im gewählten Erscheinungsbild von FamilienWölkchen. In der
Neon-Werkstatt kann jedes Konto in den persönlichen Einstellungen unter „Design“ ein
eigenes Aussehen wählen; bei „Matrix“, „Schlicht hell“ und „Schlicht dunkel“ ist die
Darstellung für alle fest dunkel bzw. hell. Bei „Matrix“ steht der Zeichenregen in
Nextcloud still, weil er bewegt den Rechner dauerhaft belasten würde, und die Schrift
bleibt hell statt grün. Die Installation
zeigt das Startpasswort
für das Konto **hausmeister** zusammen mit den Verwaltungspasswörtern einmal an. Bei
der ersten Anmeldung richtest du den zweiten Faktor (TOTP) ein und bekommst
Wiederherstellungscodes. Gleich danach fragt Nextcloud zur Anmeldung noch einmal
nach einem Code. Den eben zur Einrichtung eingegebenen Code nimmt es nicht ein
zweites Mal an (Schutz gegen wiederverwendete Codes); warte, bis die
Authenticator-App den nächsten Code zeigt (höchstens 30 Sekunden), und gib diesen
ein. Das gilt für jedes neue Konto. Das Startpasswort darfst du weiter nutzen; ein Wechsel wird
empfohlen: In Nextcloud oben rechts auf das Profilbild, dann „Persönliche
Einstellungen“ → „Sicherheit“ → „Passwort“. Dort wechselt jedes Familienkonto auch
sein eigenes Passwort; vergessene Passwörter von Familienkonten setzt hausmeister
unter „Konten“ neu.

- **Familienkonten:** hausmeister legt sie in Nextcloud unter „Konten“ an, setzt
  Passwörter und Speicherkontingente. Einen Nextcloud-Administrator gibt es bewusst
  nicht; so lassen sich die Schutzregeln in Nextcloud nicht abschwächen.
- **Passwörter:** Konten mindestens 20, Linkpasswörter mindestens 12 Zeichen.
  Nextcloud zählt dabei Bytes: Ein Umlaut zählt doppelt. Sehr verbreitete
  Passwörter lehnt Nextcloud ab.
- **Handy und Computer:** Die Nextcloud-Apps melden sich über einen Anmeldeablauf im
  Browser an (Passwort und Code) und bekommen dabei ein eigenes App-Passwort. Das
  Kontopasswort allein reicht für Apps nicht.
- **Links:** Öffentliche Links, auch zum Hochladen, brauchen immer ein Passwort und
  laufen nach höchstens 14 Tagen ab. Teilen mit anderen Nextcloud-Servern und per
  E-Mail gibt es nicht. Innerhalb der Familie teilst du ohne diese Beschränkung.
- **Speicher:** Wie viel Platz Nextcloud bekommt, entscheidest du bei der
  Installation. Der Installer zeigt dir, wie viel die Festplatte frei hat, wie viel
  alle übrigen Bereiche mindestens brauchen und wie viel frei bleiben sollte, damit
  später größere Updates und weitere Postfächer Platz haben; auf einem
  40-GB-Server sind das zum Beispiel 5 bis 24 GB für Nextcloud, empfohlen 19 GB.
  Ohne Terminal gibst du die Größe mit `--nextcloud-gb N` an, sonst gilt die
  Empfehlung. Der Platz ist fest reserviert. Ist er voll, nimmt Nextcloud keine neuen
  Dateien an; vorhandene bleiben lesbar. Vergrößern geht später (auch nach dem
  Vergrößern der Festplatte beim Anbieter), Verkleinern nicht: im Adminbereich unter
  „Nextcloud“ → „Speicher vergrößern“. Die Seite zeigt, wie viel frei ist, wie viel
  frei bleiben muss und was sie empfiehlt; du gibst die Zahl der GB ein, bestätigst
  mit Passwort und Code, und der Speicher wächst im laufenden Betrieb. Im Terminal
  geht dasselbe mit `sudo familienwoelkchen nextcloud volume-vergroessern`.

- **Zweiter Faktor eines Familienmitglieds verloren?** Nur als Root auf dem Server;
  das Passwort bleibt, bei der nächsten Anmeldung wird der Faktor neu eingerichtet:

  ```bash
  sudo familienwoelkchen nextcloud faktor-zuruecksetzen KONTONAME
  ```

- **Nicht enthalten:** Papierkorb und Dateiversionen (Gelöschtes ist sofort weg),
  Push-Benachrichtigungen auf dem Handy, zusätzliche Verschlüsselung der gespeicherten
  Dateien (die Schlüssel lägen auf demselben Server und schützten nicht gegen den
  Anbieter; Übertragung und Sicherungen sind verschlüsselt).

Der Adminbereich zeigt unter „Nextcloud“, ob alle Schutzregeln eingehalten sind; der
tägliche Selbsttest prüft sie und meldet jede Abweichung. Kleine Sicherungen enthalten
Nextcloud, solange alles zusammen unter 256 MiB bleibt; unter „Sicherung“ kannst du
Nextcloud abwählen. Nextcloud mit allen Dateien sichert das Vollbackup.

### Etherpad (gemeinsame Textseiten)

Etherpad läuft unter `pad.DEINE-DOMAIN`, ohne Anmeldung. Die Startseite erklärt, wie
es funktioniert, schlägt auf Wunsch einen zufälligen Namen vor und öffnet ein Pad;
gibt es das Pad noch nicht, wird es angelegt.

- **Öffentlich:** Wer den Link kennt oder den Namen errät, kann mitlesen und
  schreiben. Eine Liste aller Pads gibt es nicht.
- **Löschfristen:** Ein Pad wird zwei Kalendermonate nach der letzten Bearbeitung
  gelöscht, ein nie bearbeitetes schon nach einem Tag. Lesen verlängert die Frist
  nicht. Wer ein Pad angelegt hat, kann es mit dem dabei angezeigten Löschcode selbst
  löschen.
- **Abgeschaltet:** Chat, Import von Dateien, Etherpads eigene Verwaltung, Plugins und
  jeder Kontakt zu fremden Diensten. Herunterladen als Text oder HTML geht.
- **Grenzen:** höchstens 1.000 Pads, 256 KiB Text je Pad, 30 gleichzeitige Editoren
  und ein eigener Speicherbereich von anfangs 500 MB, den du im Adminbereich unter
  „Etherpad“ vergrößerst; ist er fast voll, nimmt Etherpad keine neuen Pads mehr an.
- **Missbrauch:** Im Adminbereich unter „Etherpad“ suchst du ein Pad über seinen
  Namen oder Link und kannst es sperren (sofort unzugänglich, umkehrbar) oder
  endgültig löschen; beides verlangt eine frische Bestätigung mit Passwort und Code.
  Dort siehst du auch die Zahl der Pads und die fünf meistaufgerufenen der
  letzten vier Wochen.
- **Ab- und wieder wählen:** Im Adminbereich unter „Etherpad“. Beim Abwählen werden
  alle Pads gelöscht; vorher eine Sicherung erstellen, wenn du sie behalten willst.
  Zum Wiederwählen setzt du zuerst den DNS-Eintrag `pad` (A, bei IPv6 auch AAAA, siehe
  „DNS-Einträge zum Abschreiben“), setzt das Häkchen dafür und bestätigst mit Passwort
  und Code. Der Server prüft den Eintrag, holt das Zertifikat und richtet Etherpad ein;
  das dauert einige Minuten. Fehlt etwas, zeigt die Seite genau, was, und verändert
  nichts.

Kleine Sicherungen enthalten alle Pads. Etherpad wird mit FamilienWölkchen
ausgeliefert; Sicherheitsupdates für Etherpad kommen deshalb mit neuen
FamilienWölkchen-Versionen, nicht über Debian.

### E-Mail im Mailprogramm einrichten

Postfächer ruft man mit einem normalen Mailprogramm ab; Webmail gibt es nicht.
Benutzername und Passwort eines Postfachs zeigt die Mailoberfläche
(`mail.` vor deiner Domain) beim Anlegen genau einmal an.

**Thunderbird:** „Neues E-Mail-Konto“ wählen, Name, Adresse und Passwort eingeben.
Für Adressen der Hauptdomain findet Thunderbird die Einstellungen selbst. Für eine
weitere Domain gilt das, wenn beim DNS-Anbieter der optionale Eintrag
`autoconfig.DOMAIN` (CNAME auf `mail.` + Hauptdomain) gesetzt ist; die Seite der
Domain in der Mailoberfläche nennt ihn und zeigt, ob er passt. Findet Thunderbird
nichts, „Manuell einrichten“ wählen:

| | Server | Port | Verbindungssicherheit | Authentifizierung |
|---|---|---|---|---|
| Posteingang (IMAP) | `mail.` + Hauptdomain | 993 | SSL/TLS | Passwort, normal |
| Postausgang (SMTP) | `mail.` + Hauptdomain | 465 | SSL/TLS | Passwort, normal |

Benutzername ist jeweils die vollständige Adresse. **Andere Mailprogramme** (auch auf
dem Handy) brauchen dieselben Werte. Port 143, Port 587 und POP3 gibt es nicht; ein
Mailprogramm, das nur diese anbietet, kann sich nicht verbinden.

Kleine Sicherungen enthalten alle Postfächer, solange alles zusammen unter 256 MiB
bleibt; unter „Sicherung“ im Adminbereich kannst du Mail abwählen, damit die übrigen
Dienste weiter gesichert werden.

### Täglicher Betrieb

Der Adminbereich (`admin.DEINE-DOMAIN`) zeigt oben die mittlere Auslastung von
Prozessor und Arbeitsspeicher der letzten sieben Tage und die aktuelle
Plattenbelegung, darunter Festplattenschutz, Selbsttest, Updates, Lückenabgleich,
den Zustand der Dienste und die Ereignisse der letzten 90 Tage mit einem Vorschlag,
was zu tun ist. Erledigte Ereignisse kannst du als behoben markieren.

**Erscheinungsbild.** Auf der Übersicht des Adminbereichs wählst du unter
„Erscheinungsbild“, wie alle Seiten und Nextcloud aussehen: **Matrix** (Standard:
grüne Zeichen fallen über schwarzen Hintergrund, grüne Schrift auf ruhigem Grund),
**Neon-Werkstatt** (bunt), **Schlicht hell** (warmweiß mit Petrol) oder **Schlicht dunkel** (dunkelgrau mit Bernstein). Die
schlichten Fassungen verzichten auf Verläufe, Leuchteffekte und Bewegung und sind auf
gute Lesbarkeit ausgelegt. Wer auf dem eigenen Gerät „Bewegung reduzieren“ eingestellt
hat, sieht den Zeichenregen stillstehen. Die Wahl gilt nach einigen Sekunden für alle Besucher und
bleibt bei Updates erhalten.

**Keine Fehlalarme bei Wartung.** Hält ein Update, die Wartung oder das Wiederwählen
von Etherpad Dienste planmäßig kurz an, oder ist der Server gerade erst gestartet,
meldet die Dienstprüfung keinen Ausfall. Läuft ein Dienst zehn Minuten danach noch
immer nicht, bekommst du wie gewohnt eine Mail.

**Was nur im Terminal geht.** Alles andere erledigst du in den Verwaltungsbereichen.
Bewusst nur als root im Terminal gehen: das Notfall-Zurücksetzen von Zugängen und
zweiten Faktoren (`account-reset`, `nextcloud faktor-zuruecksetzen`), die Bestätigung
einer Firewall- oder SSH-Umstellung aus einer zweiten SSH-Verbindung, das
Erzeugen oder Ändern des Sicherungsschlüssels, die Wiederherstellung auf einem neuen
Server, IPv6 nachträglich ein- oder ausschalten und
die Live-Diagnose. Diese Wege brauchen entweder einen Beweis, dass du noch per SSH
hineinkommst, oder sie dürfen aus Sicherheitsgründen keinen Webzugang haben.

**Festplatte.** Bleiben weniger als 4 GiB frei, schützt sich der Server stufenweise
(D1 bis D4): Zuerst nimmt er keine neuen Dateien mehr an, im Notfall stoppt er
schreibende Dienste, damit nichts beschädigt wird. Er löscht nie deine Dateien, um
Platz zu gewinnen. Sobald fünf Minuten lang wieder genug frei ist, hebt er den Schutz
selbst auf.

**Selbsttest.** Unter „Selbsttest“ oder mit `sudo familienwoelkchen selbsttest`
prüft der Server Zeit, Namensauflösung, DNS-Einträge, Zertifikate, Firewall, SSH,
Dienste, Speicherplatz, Datenschutzeinstellungen und ob Gastagent und cloud-init
abgeschaltet sind. Was er von innen nicht messen kann, nennt er „nicht prüfbar“.

**Integritätsprüfung.** Jeden Morgen um 05:40 Uhr und nach jedem Start sucht der
Server nach Anzeichen eines Einbruchs (Indicators of Compromise):

- veränderte Programmdateien von Debian-Paketen (Abgleich mit den Prüfsummen von dpkg)
  und von FamilienWölkchen selbst (Abgleich mit dem signierten Manifest),
- Programme mit Root-Rechten (SUID/SGID), die zu keinem Paket gehören,
- weitere Konten mit Root-Rechten, Einträge in `/etc/ld.so.preload`,
- laufende Programme aus `/tmp`, `/var/tmp`, `/dev/shm` oder gelöschten Dateien,
- nachgeladene fremde Kernelmodule und den QEMU-Gastagenten,
- Änderungen an SSH-Schlüsseln und sudo-Regeln, an Diensten und Zeitplänen
  (systemd, cron), an Konten und an offenen Netzwerkports.

Jeder Fund wird zu einem Sicherheitsereignis im Adminbereich; Sicherheitsereignisse
kommen immer auch per Mail und lassen sich nicht abschalten. Änderungen meldet der
Server genau einmal und übernimmt sie dann als neuen Stand; eigene Updates und
Debian-Updates gelten nicht als Änderung. Hast du selbst etwas geändert (etwa einen
SSH-Schlüssel hinzugefügt), markiere das Ereignis als behoben. Alle Einzelheiten zeigt:

```bash
sudo familienwoelkchen integritaet
```

Außerdem meldet der Server jeden **Neustart, den er nicht selbst ausgelöst hat**
(etwa durch den Anbieter oder nach einem Absturz). Die Prüfung erkennt bekannte
Spuren, ist aber kein Virenscanner: Wer Root-Rechte erlangt, kann sie grundsätzlich
täuschen. Ein unauffälliges Ergebnis ist deshalb ein gutes Zeichen, kein Beweis.

**Updates.** Jeden Tag um 04:00 Uhr (einstellbar) prüft der Server, ob es eine neue,
vom Herausgeber signierte Freigabe gibt. Eine neue Freigabe installiert er erst nach
einer Wartezeit (standardmäßig drei Tage, einstellbar von 0 bis 30) ab dem Zeitpunkt,
zu dem er sie selbst geprüft hat. Vorher prüft er den freien Platz, lässt die neue
Version ihre Voraussetzungen prüfen und legt einen Wartungscheckpoint an; geht
etwas schief, kehrt er auf den vorherigen Stand zurück. Für ein Update müssen **gut
6,5 GB** frei sein (`df -h /var/lib` zeigt den Platz). Fehlt etwas, stellt er das Update
zurück, ohne einen Dienst anzuhalten, und nennt den Grund. Debian-Updates installiert er
im selben Lauf ohne Wartezeit, aber nur aus den erlaubten Paketquellen: Statt der Spiegel
deines Serveranbieters trägt FamilienWölkchen bei Installation und Updates die Hauptserver
des Debian-Projekts ein (`deb.debian.org` und `security.debian.org`). Ändert ein
Update die Firewall oder SSH, installiert er es nicht unbeaufsichtigt; dann im
Terminal `sudo familienwoelkchen update --netz-bestaetigen` ausführen und wie bei der
Installation aus einer zweiten SSH-Verbindung bestätigen. Lief drei Tage lang kein Debian-Update erfolgreich durch,
meldet der Server das als Problem. Nextcloud und die Notizen-App aktualisiert er im
selben Lauf mit eigenem Rückweg; die Seite „Updates“ zeigt das Ergebnis getrennt. Wurde
ein Nextcloud-Update zurückgenommen, versucht er dieselbe Version nachts nicht noch
einmal, sondern erst eine neuere oder wenn du selbst sofort installierst. Sofort
installieren kannst du im Adminbereich unter „Updates“ oder mit:

```bash
sudo familienwoelkchen update
```

Während eines Updates hält der Server die Verwaltung zeitweise an und startet danach
womöglich einmal neu. Die Seite „Updates“ wartet darauf und zeigt den Stand weiter;
die Verwaltungsadressen zeigen solange eine schlichte Wartungsseite. Weil die
Verwaltung dabei neu startet, ist danach eine neue Anmeldung nötig. Wer jeden Schritt
genau verfolgen möchte, startet das Update im Terminal; beim Neustart endet dann
auch die SSH-Verbindung.

**Lückenabgleich.** Der Server fragt täglich bei der öffentlichen
Schwachstellendatenbank osv.dev nach, ob seine FamilienWölkchen-Bestandteile bekannte
Sicherheitslücken haben. Dabei erfährt osv.dev, welche Versionen auf deinem Server
laufen, aber nichts über Nutzer oder Inhalte. Der Abgleich lässt sich abschalten;
dann steht dort „nicht geprüft“. Ein Fehler beim Abgleich ist nie eine Entwarnung.
Zu jedem Fund steht auf der Seite „Updates“ und in der Warnmail, welcher Teil
betroffen ist (etwa Etherpad, der Mailserver, der DNS-Filter oder alle eigenen
Dienste) und was hilft: **Update auf dem Server**, wenn schon eine geprüfte neuere
Freigabe bereitliegt, die den Fund behebt (sie installiert sich zum geplanten Termin,
oder du startest das Update sofort), sonst **neue Version von FamilienWölkchen
nötig**. Einzelne Bestandteile lassen sich bewusst nicht auf dem Server austauschen:
Die Go-Bibliotheken sind ins signierte Programm einkompiliert, und Pakete direkt aus
der npm-Registry nachzuladen, wäre ein Einfallstor für Angriffe über die Lieferkette.
Funde in Programmteilen, die gar nicht ins Programm eingebaut sind, führt die Seite
gesondert als „kein Handlungsbedarf“; sie lösen keine Mail aus. Das
Etherpad-Bündel enthält außerdem nur den Datenbanktreiber, den es wirklich nutzt
(SQLite), und keine Proxy-Automatik; Lücken in `@azure/msal-node` oder `basic-ftp`
betreffen es deshalb nicht. Einzelheiten in
[docs/s8/etherpad-npm-luecken.md](docs/s8/etherpad-npm-luecken.md).

**Reputation.** Einmal täglich prüft der Server, ob seine öffentliche IPv4-Adresse auf
einer Sperrliste für Mail steht (Barracuda, SpamCop, PSBL, UCEPROTECT Stufe 1).
Steht sie dort, lehnen Empfänger, die diese Liste nutzen, Mails ab; die Übersicht
im Adminbereich nennt dann je Liste den Link zur Austragung. Oft stammt ein Eintrag
vom Vornutzer der Adresse. Die Abfrage läuft unverschlüsselt über den eigenen
DNS-Resolver des Servers und legt den Listen nur die Server-Adresse offen. Spamhaus
und Listen für Domains prüft diese Version nicht; „unbekannt“ heißt, dass eine
Liste nicht geantwortet hat, und ist keine Entwarnung.

**Mailstatistik.** Die Mailverwaltung zeigt zwei Schaubilder über die letzten
12 Monate: angenommene und versendete Mails je Monat, als breite Linie für den ganzen
Server und als farbige Linie je Domain (die Zahlen gibt es auch als Tabelle). Gezählt
wird ab Version 1.9. Solange Port 25 in beide Richtungen nachgewiesen ist, blendet die
Mailverwaltung den Port-25-Kasten aus; die Prüfknöpfe findest du unter „Port 25
erneut prüfen“.

**Benachrichtigungen.** Wichtige Ereignisse schickt der Server höchstens einmal am Tag
per Mail an das Sammelpostfach und zeigt sie im Adminbereich. Hinweise ohne
Sicherheitsbezug lassen sich abschalten.

**Volle Postfächer.** Ist ein Postfach mehr als zur Hälfte belegt, bekommt es einmal im
Monat eine Warnmail, ab 90 Prozent täglich (jeweils ab 8 Uhr). Sie nennt Belegung,
Zahl der gespeicherten Mails und die Obergrenze, erklärt, was bei vollem Postfach
passiert (der Server nimmt keine neuen Mails mehr an, die Absender bekommen nach
einigen Tagen eine Fehlermeldung zurück) und wie man Platz schafft. Auch ein schon volles Postfach bekommt die Warnung; nur
diese eine Mail darf die Obergrenze überschreiten. Das Sammelpostfach ist
ausgenommen; ist ein Postfach zu mehr als 90 Prozent belegt, meldet das außerdem der
Adminbereich.

**Sicherung.** Wie du sicherst, den Server neu installierst oder umziehst, steht unten in
einem eigenen Abschnitt: [Sichern, neu installieren, umziehen](#sichern-neu-installieren-umziehen).

**Wenn du einmal ausfällst.** Kennt nur eine Person den Server und den privaten
Sicherungsschlüssel, kommt ohne sie niemand mehr an die Daten. Sprich mit einer
Vertrauensperson ab, was im Ernstfall gilt, und halte schriftlich fest:

- Wo liegt das letzte Vollbackup, wo getrennt davon der private Sicherungsschlüssel?
- Wie kommt die Person auf den Server: eigener SSH-Schlüssel (schon eingetragen und
  einmal ausprobiert) oder Zugang zum Konto beim Serveranbieter?
- Wo stehen Domainanbieter, Serveranbieter und die Rechnungen dafür?
- Mit SSH-Zugang setzt sie jeden Verwaltungszugang neu, etwa
  `sudo familienwoelkchen account-reset admin`.

Spielt das einmal im Jahr zusammen durch, am besten mit einer Prüfung des Vollbackups
(`--pruefen`). Wer beides hat, Archiv und Schlüssel, kann alles darin lesen; bewahrt
beides deshalb getrennt auf.

**VPN-Geräte.** In der VPN-Verwaltung (`vpn.DEINE-DOMAIN`) richtest du jedes Gerät
einzeln ein: Name, auf Wunsch ein Ablaufdatum, dann zeigt die Seite einmalig einen
QR-Code und eine Konfigurationsdatei. Den QR-Code scannt die offizielle
WireGuard-App; Anleitungen für Android, iPhone/iPad, Windows, macOS und Linux stehen
unter „Anleitungen“, dazu freie Alternativen: WG Tunnel für Android ohne
Google-Dienste (über F-Droid), WG Tunnel Desktop und NetworkManager für Linux. Ein widerrufenes oder abgelaufenes Gerät verliert sofort jede
Verbindung. Die Sperrlisten des DNS-Filters wählst du im Adminbereich auf der
Übersicht ab oder wieder an; welche Listen gelten, Ausnahmen für einzelne Adressen
und die Statistik findest du in der VPN-Verwaltung unter „DNS-Filter“: Kennzahlen je
Gerät (sortiert nach dem Anteil gesperrter Anfragen), Schaubilder für alle Geräte
über 48 Stunden und 14 Tage und je Liste, wie viele Einträge nur sie enthält und an
wie vielen Sperren sie beteiligt oder allein verantwortlich war. Die Geräteliste auf der Startseite der VPN-Verwaltung
steht nach der letzten Verbindung geordnet, zuletzt gesehene Geräte oben, und zeigt
je Gerät, wie viele Stunden am Tag es in den letzten 14 Tagen im Schnitt verbunden
war (ein Gerät im Tiefschlaf ohne Datenverkehr gilt dabei als nicht verbunden).
Darunter steht, wie viel alle Geräte zusammen an jedem der letzten 28 Tage
heruntergeladen und hochgeladen haben, mit beiden Summen in GB; gezählt wird dort nur,
was durch die Tunnel der Geräte läuft. Eine eigene Karte zeigt den gesamten
ausgehenden Verkehr des Servers im laufenden Monat und ab dem 5. eine Hochrechnung bis
Monatsende. Viele Hoster berechnen Verkehr über ein Inklusivvolumen hinaus extra
(Hetzner etwa ab 20 TB im Monat); übersteigt die Hochrechnung oder der Monatswert
die Warnschwelle (Standard 10 TB, dort einstellbar), bekommst du eine Mail, höchstens
zwei im Monat. Abschalten lässt sie sich unter „Benachrichtigungen“.

**DNS: wer sieht was – und was der Filter nicht kann.** Jede Namensauflösung eines
VPN-Geräts prüft zuerst der DNS-Filter auf deinem Server gegen die Sperrlisten. Was
erlaubt ist, fragt er verschlüsselt (DNS über HTTPS) bei einem externen Resolver nach:
zuerst bei [AdGuard DNS](https://adguard-dns.io/), nur wenn der nicht erreichbar ist
bei [Cloudflare for Families](https://one.one.one.one/family/), und nur wenn beide
ausfallen bei [Quad9](https://quad9.net/). Dieser Anbieter sieht also die abgefragten
Namen und die Adresse deines Servers, aber nicht, welches Gerät gefragt hat; Angaben
über das Netz des Geräts (EDNS Client Subnet) schickt der Server nicht mit. Die
Reihenfolge und die Resolver änderst du in der VPN-Verwaltung. Ausnahmen: Geräte im
Tor-Modus lösen erlaubte Namen über Tor auf, Geräte am VPN-Ausgangs-Mixer über den
DNS-Server des jeweiligen VPN-Anbieters. Der Filter ist eine Hilfe, keine Garantie:
Ein Gerät oder Browser mit eigenem verschlüsseltem DNS (etwa „sicheres DNS“ in
Chrome oder Firefox, DNS über TLS in Android) fragt am Filter vorbei, und Programme,
die direkt eine IP-Adresse ansprechen, brauchen gar keine Namensauflösung. Beides
lässt der Server im normalen VPN-Modus bewusst durch, statt verschlüsselte
Verbindungen aufzubrechen. Als lückenloser Jugendschutz taugt der Filter deshalb
nicht.

**Tor-Modus.** Auf der Seite eines Geräts in der VPN-Verwaltung stellst du es auf den
Tor-Modus um. Seine Webseiten und anderen TCP-Verbindungen gehen dann über das
Tor-Netz, Namen werden über Tor aufgelöst, für jedes Gerät über einen eigenen
Tor-Weg, damit ein Exit-Betreiber die Anfragen verschiedener Geräte nicht verbinden
kann; UDP (auch QUIC und viele Videoanrufe),
Ping und IPv6 ins Internet sind für dieses Gerät gesperrt. Läuft Tor nicht, erreicht
das Gerät nichts, statt still direkt ins Internet zu gehen. Der Tor-Modus ist
langsamer, manche Seiten sperren Tor, und er ersetzt nicht den Tor Browser. Im
Adminbereich kannst du den Tor-Modus auf der Übersicht für alle Geräte abwählen
(Tor wird dann gestoppt) und wieder wählen.

**VPN-Ausgangs-Mixer.** Hast du ein Konto bei einem oder mehreren kommerziellen
VPN-Anbietern (etwa Mullvad oder IVPN), kann der Verkehr einzelner Geräte nach dem
DNS-Filter über deren Server ins Internet gehen; Webseiten sehen dann die Adresse des
Anbieters statt der deines Servers. Der Name „Ausgangs-Mixer“ trennt das klar von
deinem eigenen VPN, mit dem sich die Geräte bei deinem Server anmelden.

Aus Sicherheitssicht ist der Mixer eine gute Idee: Viele Geräte kommen bei deinem
Server an und werden zufällig und ständig wechselnd auf mehrere Ausgangsverbindungen
verteilt. Wer von außen zusieht, kann so kaum sagen, welches Gerät gerade was tut.
Nutzt du Verbindungen verschiedener Anbieter, sieht außerdem kein einzelner Anbieter
alle deine Aktivitäten, und das, ohne dass du selbst ständig Zugänge wechseln musst.

Auch der VPN-Anbieter kann deine Geräte schwerer auseinanderhalten: Der Server ersetzt
Adressen und Quellports und vereinheitlicht die auffälligsten Merkmale der Pakete, etwa TTL
und Zeitstempel. Ein geübter Beobachter kann ein iPhone trotzdem noch von einem
Windows-Laptop unterscheiden, denn einige Feinheiten bleiben erhalten: wie das Gerät und sein
Browser Verbindungen aufbauen (Fenstergröße, Reihenfolge der TCP-Optionen, TLS-Merkmale).
Ebenso wenig verbergen lässt sich, welche Server Apps aufrufen und bei welchen Konten jemand
angemeldet ist. Anrufe und Spiele laufen im Mixer öfter über Vermittlungsserver, weil direkte
Verbindungen zwischen zwei Geräten seltener gelingen.

Unter „VPN-Ausgangs-Mixer“ fügst du die WireGuard-Konfigurationen der Anbieter ein;
bis zu zwanzig solcher Verbindungen sind möglich, etwa zu Servern in verschiedenen
Ländern. Jedes Mixer-Gerät nutzt zufällig eine davon und erhält
alle zwei Stunden eine andere, aber nur, wenn es gerade nichts überträgt; fällt eine
Verbindung aus, wechseln ihre Geräte sofort auf eine funktionierende. Jeder
Verbindung kannst du einen Namen geben, etwa „Mullvad Frankfurt“. Hast du fünf oder
mehr Verbindungen, misst der Server nach einer jedes Mal neu ausgelosten Pause von
60 bis 240 Minuten ihre
Geschwindigkeit, indem er über jede eine Testdatei von Cloudflare lädt (höchstens
25 MB oder 10 Sekunden; Cloudflare sieht nur die Adresse des Anbieters). Bis zur
nächsten Messung meidet er das langsamste Fünftel, außer alle schaffen über
100 Mbit/s. Die Seite „VPN-Ausgangs-Mixer“ zeigt je Verbindung die mittlere
Geschwindigkeit der letzten sieben Tage, die schnellsten zuerst. Wie du eine
Konfiguration bekommst, steht unter „Anleitungen“. Danach stellst du einzelne Geräte auf
ihrer Seite auf „über den Ausgangs-Mixer“ um; neue Geräte gehen weiter direkt ins
Internet. Steht keine Verbindung mehr, erreicht ein Mixer-Gerät nichts, statt
still direkt ins Internet zu gehen; Namen löst der Server für diese Geräte nur über
den DNS-Server ihrer Verbindung auf. Deinen eigenen Server (Nextcloud, Mail, Verwaltung)
erreichen Mixer-Geräte weiter direkt. Ist mit einer Verbindung eine Stunde lang
kein Kontakt zustande gekommen, meldet der Server das.

**Fehlersuche.** Der Server speichert keine Protokolle mit Besucherdaten. Zur
Fehlersuche kannst du als Root die Ausgabe eines Dienstes live mitlesen; gespeichert
wird dabei nichts, der Adminbereich zeigt den laufenden Abgriff an, und nach
60 Minuten endet er von selbst:

```bash
sudo familienwoelkchen diagnose caddy
```

Statt `caddy` geht auch `unbound`, `chrony`, `ssh`, `familienwoelkchen`, `system`
und je nach gewählten Bestandteilen `mail`, `nextcloud`, `mariadb`, `etherpad`,
`tor` oder `xmpp`.

### Sichern, neu installieren, umziehen

Mit einem Vollbackup kannst du den Server nachts neu installieren, und am Morgen merkt
niemand etwas: Handys, Mailprogramme, Chat-Apps, VPN-Geräte und Nextcloud-Programme
verbinden sich von selbst wieder, mit denselben Zugängen.

**Einmal am Anfang: Sicherungsschlüssel erzeugen.** Im Terminal auf dem Server:

```bash
sudo familienwoelkchen sicherungsschluessel neu
```

Den privaten Schlüssel (`AGE-SECRET-KEY-PQ-1…`) zeigt der Server nur dieses eine Mal.
Speichere ihn im Passwortmanager und auf Papier, getrennt vom Server. **Ohne ihn ist jede
Sicherung wertlos.** Der Server kennt danach nur den öffentlichen Teil und kann deine
Sicherungen selbst nicht lesen.

**Regelmäßig: Vollbackup herunterladen.** Im Adminbereich unter „Sicherung“. Solange der
Download läuft, ist Nextcloud im Wartungsmodus, und die Postfächer sind nicht erreichbar;
fremde Mailserver stellen später zu. Nach 30 Tagen (einstellbar) erinnert dich der Server.

| Im Vollbackup | Nicht im Vollbackup |
|---|---|
| Nextcloud mit Konten, Dateien und App-Passwörtern | Tor-Freigaben: Verschickte Onion-Links gelten nach einer Neuinstallation nicht mehr |
| Mail mit Domains, Postfächern, Aliasen und DKIM-Schlüsseln | Passwörter und zweite Faktoren der Verwaltungsbereiche (`admin.`, `mail.`, `vpn.`, `tor.`, `gps.`): Du bekommst neue |
| VPN-Geräte, DNS-Filter, VPN-Anbieter | GPS-Standorte der letzten 24 Stunden |
| Pads, Lernspiele mit Konten und offenen Einladungscodes | Statistiken und Meldungen des Adminbereichs |
| XMPP mit Konten, Kontakten, Gruppen und Bildern; GPS-Geräte und laufende Links | |
| Erscheinungsbild, Impressum, Domain-Abkürzungen, Einstellungen | |

#### Server neu installieren oder umziehen

Du brauchst einen Rechner mit Linux oder macOS (unter Windows eine Linux-Umgebung wie WSL),
genug Platz für das Archiv und etwa ein bis zwei Stunden, bei vielen Dateien mehr. Ersetze
in den Befehlen `SERVER` durch die Adresse des Servers und `ARCHIV.age` durch den Namen der
heruntergeladenen Datei.

**1. Schlüssel bereitlegen.** Lege auf deinem Rechner im Ordner der Downloads eine Textdatei
`schluessel.txt` an, die nur deinen privaten Schlüssel enthält (`AGE-SECRET-KEY-PQ-1…`,
vor v2.10 erzeugt `AGE-SECRET-KEY-1…`).

**2. Vollbackup für den Umzug herunterladen.** Im Adminbereich unter „Sicherung“ das Häkchen
„Für einen Umzug“ setzen, dann „Vollbackup herunterladen“. Der Server hält vorher alles an
und lässt es angehalten. So geht nichts verloren, was sonst noch dazukäme; Mails von außen
kommen später beim neuen Server an. Kopiere dir dort auch die **Optionen für die
Neuinstallation** (unter „Wiederherstellen“).

**3. Archiv prüfen**, solange der alte Server noch da ist. Das ändert nichts:

```bash
cat schluessel.txt ARCHIV.age | ssh root@SERVER familienwoelkchen restore --archiv - --pruefen
```

Weiter nur, wenn am Ende „Prüfung bestanden“ steht. Sonst lade das Vollbackup noch einmal
herunter, oder wähle „Umzug abbrechen“: Dann läuft alles weiter wie vorher.

**4. Server neu installieren.** Beim Anbieter Debian 13 frisch aufspielen, dann
FamilienWölkchen wie in [Teil 2](#teil-2-für-betreiber--installation-und-nutzung), Schritt 1
bis 3, mit den kopierten Optionen. Der Nextcloud-Speicher darf kleiner sein als vorher,
solange deine Dateien hineinpassen. Meldet SSH danach einen geänderten Serverschlüssel, ist
das richtig: `ssh-keygen -R SERVER` entfernt den alten.

**5. Sicherung einspielen.** Ein Befehl, danach läuft alles ohne weitere Fragen:

```bash
cat schluessel.txt ARCHIV.age | ssh root@SERVER familienwoelkchen restore --archiv - --ja
```

Ersetzt wird erst, wenn das ganze Archiv gelesen und geprüft ist. Klappt etwas nicht, kommt
der Stand davor vollständig zurück, und du kannst den Befehl wiederholen. Steht am Ende
„Fertig“, laufen alle Dienste.

**6. Kurz nachsehen.** Melde dich unter `admin.DEINE-DOMAIN` mit dem neuen Startpasswort an
und richte den zweiten Faktor ein, ebenso bei den übrigen Verwaltungsbereichen. Der
Selbsttest prüft alles auf einmal:

```bash
sudo familienwoelkchen selbsttest
```

Lösche zum Schluss `schluessel.txt` von deinem Rechner.

**Zieht der Server auf eine andere IP-Adresse um?** Dann kommt Folgendes dazu:

- Vor Schritt 4 beim DNS-Anbieter alle A- und AAAA-Einträge auf die neue Adresse ändern und
  beim neuen Anbieter den PTR-Eintrag setzen. Der Installer prüft das.
- Nach Schritt 5 unter `mail.DEINE-DOMAIN` den Port-25-Nachweis neu erbringen, er gehört zur
  IP-Adresse. Bis dahin nimmt der Server keine Mails von außen an.
- VPN-Geräte merken sich die alte Adresse, bis man die Verbindung einmal aus- und
  einschaltet.
- Den alten Server erst löschen, wenn auf dem neuen alles läuft.

**Gut zu wissen**

- Eine Sicherung passt auf Server mit x86- und mit ARM-Prozessor, aber nur auf dieselbe
  Domain und auf dieselbe oder eine neuere Version von FamilienWölkchen.
- Archive bis v2.8 lassen sich weiter einspielen. In ihnen fehlen XMPP, GPS und der
  Schlüssel der Einladungscodes.
- Fehlt auf dem neuen Server eine Komponente oder Platz, sagt der Befehl das gleich am
  Anfang. Zu kleine Speicherbereiche vergrößert er selbst, wenn die Festplatte reicht.
- Was du nach einer älteren Sicherung gelöscht oder gesperrt hast, etwa ein verlorenes
  VPN-Gerät, ist nach dem Einspielen wieder da und sofort aktiv. Sieh die Listen dann durch.
- Die Befehle in Schritt 3 und 5 brauchen die SSH-Anmeldung als root. Meldest du dich mit
  einem anderen Konto an, kopiere das Archiv auf den Server und rufe dort
  `sudo familienwoelkchen restore --archiv ARCHIV.age` auf (mit `--pruefen` nur zur Probe);
  der Befehl fragt verdeckt nach dem Schlüssel.
- **Kleine Sicherungen** (bis 256 MiB) liegen 48 Stunden zum Herunterladen auf dem Server.
  Sie sind praktisch vor größeren Änderungen; Nextcloud und Mail kannst du dafür abwählen,
  Bilder aus XMPP sind nie dabei. Eingespielt werden sie genauso.
- Einen eigenen age-Schlüssel hinterlegst du mit
  `sudo familienwoelkchen sicherungsschluessel eintragen age1pq1…`. Erzeugen kannst du ihn
  auf deinem Rechner mit `age-keygen -pq` (Programm age ab Version 1.3). Im Adminbereich lässt sich
  der Schlüssel bewusst nicht ändern: Wer nur dort einbricht, soll sich keine lesbaren
  Sicherungen erstellen können.

### Schutz vor Quantencomputern

Künftige Quantencomputer könnten heutige Verschlüsselung brechen. Wer Daten heute
aufzeichnet, könnte sie dann lesen. FamilienWölkchen verwendet deshalb Verfahren, die auch
dagegen schützen sollen, immer zusammen mit den bewährten:

- **Webseiten, Mail, Chat und SSH:** ohne dein Zutun, sobald auch dein Browser, deine App
  oder der fremde Mailserver das Verfahren kennt. Ältere Geräte verbinden sich wie bisher.
- **VPN-Geräte:** Neue Geräte bekommen einen eigenen Zusatzschlüssel. Geräte, die du vor
  v2.10 eingerichtet hast, laufen unverändert weiter, aber ohne diesen Schutz. Richte sie bei
  Gelegenheit neu ein; die Seite des Geräts zeigt den Stand.
- **Sicherungen:** Neue Sicherungsschlüssel (`AGE-SECRET-KEY-PQ-1…`) schützen auch davor. Ein
  älterer Schlüssel (`AGE-SECRET-KEY-1…`) funktioniert weiter. Einen neuen erzeugt
  `sudo familienwoelkchen sicherungsschluessel neu`. Hebe den alten auf, solange du alte
  Archive behältst.

Nicht geschützt sind Verbindungen über Tor und die Ende-zu-Ende-Verschlüsselung in
Chat-Apps; das entscheiden deren Entwickler. Der Selbsttest misst, was deine Dienste
wirklich aushandeln. Alle Verfahren stehen in [docs/kryptografie.md](docs/kryptografie.md).

### Schutz gegen Zugriffe beim Serveranbieter (für sehr Vorsichtige)

Ein gemieteter virtueller Server läuft auf der Hardware des Anbieters. Wer dort
Zugriff hat, sei es der Anbieter selbst, ein Angreifer bei ihm oder eine Behörde mit
richterlichem Beschluss, kann grundsätzlich Festplatte und Arbeitsspeicher lesen.
Vollständig verhindern lässt sich das auf fremder Hardware nicht. FamilienWölkchen
erschwert es aber und macht Eingriffe sichtbarer:

- Der **QEMU-Gastagent** wird entfernt und gesperrt. Über ihn könnte der Anbieter im
  laufenden Server Befehle ausführen, Dateien lesen und Passwörter setzen.
- **cloud-init** wird nach der Installation abgeschaltet. Es würde sonst bei jedem
  Start Einstellungen und SSH-Schlüssel aus der Metadatenquelle des Anbieters
  übernehmen. Wieder einschalten (etwa bei einem Umzug): `sudo rm
  /etc/cloud/cloud-init.disabled`.
- Ein **Neustart, den FamilienWölkchen nicht selbst ausgelöst hat**, wird gemeldet, und
  die **Integritätsprüfung** läuft nach jedem Start.

Weitere Maßnahmen, die du selbst ergreifen kannst, von einfach bis aufwendig:

1. **Konto beim Anbieter absichern:** Anmeldung mit zweitem Faktor, keine
   API-Tokens, keine weiteren Projektmitglieder. Die kostenpflichtigen
   Backups und Snapshots des Anbieters abgeschaltet lassen: Sie sind unverschlüsselte
   Kopien der ganzen Festplatte. FamilienWölkchen sichert verschlüsselt selbst.
2. **Festplatte verschlüsseln (LUKS):** siehe unten.
3. **Eigene Hardware statt virtueller Maschine:** Ein dedizierter Server (bei Hetzner
   ein „Root Server“) hat keinen Hypervisor, der den Arbeitsspeicher mitliest; zusammen
   mit LUKS ist das der stärkste Schutz bei einem Mietserver. Manche Anbieter bieten
   außerdem „Confidential Computing“ (AMD SEV-SNP, Intel TDX) an, bei dem auch der
   Hypervisor den Arbeitsspeicher nicht lesen kann. FamilienWölkchen ist darauf nicht
   eigens geprüft, braucht aber nichts Besonderes.

**Hilft eine selbst verschlüsselte Debian-Installation?** Ja, aber nur gegen einen Teil
der Gefahren. Mit LUKS liegen alle Daten verschlüsselt auf der Festplatte. Das schützt,
solange der Server **ausgeschaltet** ist: gegen das Rettungssystem des Anbieters,
Snapshots und Backups beim Anbieter, ausgemusterte Datenträger und die Beschlagnahme
eines ausgeschalteten Servers. Es schützt **nicht** gegen jemanden, der den laufenden
Server über den Hypervisor beobachtet: Der Schlüssel liegt dann im Arbeitsspeicher.
Auch der Startbereich (`/boot`) bleibt unverschlüsselt und könnte so verändert werden,
dass er beim nächsten Entsperren die Passphrase mitschneidet.

Der Preis: Nach **jedem** Neustart wartet der Server, bis du ihn per SSH entsperrst.
FamilienWölkchen startet nach Kernel-Updates nachts von selbst neu; danach sind alle
Dienste offline, bis du die Passphrase eingibst. Mails anderer Server bleiben in dieser
Zeit bei den Absendern liegen und kommen später an.

**Anleitung für Hetzner Cloud** (vor der Installation von FamilienWölkchen):

1. Einen Server mit Debian 13 anlegen und in der Cloud Console unter „ISO-Images“
   das Debian-13-Installationsabbild (netinst, amd64 oder bei ARM-Servern arm64) einhängen. Fehlt es in der
   Liste, stellt der Hetzner-Support auf Anfrage ein eigenes ISO bereit. Den Server
   neu starten und die „Konsole“ in der Cloud Console öffnen.
2. Den Debian-Installer durchlaufen. Netzwerk: IPv4 kommt per DHCP. Für IPv6 die
   Adresse aus dem Reiter „Networking“ mit `/64` und Gateway `fe80::1` von Hand
   eintragen. Partitionierung: „Geführt – gesamte Platte mit verschlüsseltem LVM“,
   eine lange, zufällige Passphrase im Passwortmanager speichern. Software: nur
   „SSH-Server“ und „Standard-Systemwerkzeuge“.
3. Das ISO aushängen, neu starten und die Passphrase einmal in der Konsole eingeben.
4. Entsperren per SSH einrichten, als root:

   ```bash
   apt-get install -y dropbear-initramfs
   ```

   Deinen öffentlichen SSH-Schlüssel nach `/etc/dropbear/initramfs/authorized_keys`
   schreiben, in `/etc/dropbear/initramfs/dropbear.conf` die Zeile
   `DROPBEAR_OPTIONS="-p 2222 -s -j -k"` und in `/etc/initramfs-tools/initramfs.conf`
   die Zeile `IP=dhcp` setzen, dann:

   ```bash
   update-initramfs -u
   ```

5. Neu starten und von deinem Rechner aus entsperren (es erscheint die Frage nach der
   Passphrase):

   ```bash
   ssh -p 2222 root@SERVER cryptroot-unlock
   ```

   Notiere beim ersten Mal den Fingerprint, den SSH für Port 2222 anzeigt. Meldet SSH
   später einen anderen Fingerprint, gib die Passphrase **nicht** ein: Dann wurde der
   Startbereich ausgetauscht.
6. Danach FamilienWölkchen wie in Teil 2 beschrieben installieren. Der Port 2222 ist
   nur vor dem Entsperren offen; FamilienWölkchens Firewall betrifft ihn nicht.

Erhältst du eine Meldung über einen unerwarteten Neustart, ohne dass der Anbieter
Wartungsarbeiten angekündigt hat, prüfe vor dem Entsperren den Fingerprint besonders
sorgfältig und sieh dir danach die Ergebnisse der Integritätsprüfung an.

### Vertrauen in den Herausgeber

Eine Instanz installiert jede Freigabe automatisch, die mit dem Release-Schlüssel
des Herausgebers diplomendstadium gültig signiert ist, nach einer einstellbaren
Wartezeit (standardmäßig drei Tage). Wer FamilienWölkchen betreibt, vertraut damit
dem Herausgeber. Der Fingerprint dieses Schlüssels lautet:

```text
SHA256:DK6nxysu5WxUkUOh95H7zuizbvoKmk6ZGF+idXa1Mmo
```

Vergleiche ihn vor einer Installation über einen unabhängigen Weg, nicht nur mit
dieser Datei: Wer das Repository manipuliert, könnte auch diese Zeile ändern. Vor
der ersten Installation prüfst du das signierte Startskript selbst mit OpenSSH;
die Befehle stehen in Teil 2, Schritt 1.

### Externe Prüfungen

Fremde Augen finden, was man selbst übersieht. Jede externe Prüfung liegt
vollständig und unverändert im Ordner [audits](audits/), nach Datum sortiert;
[audits/README.md](audits/README.md) zeigt zu jedem Befund, was daraus wurde.

| Datum | Geprüfte Version | Prüfer und Art | Ergebnis | Unsere Schlüsse |
|---|---|---|---|---|
| 19.12.2026 | v2.0 | DeepSeek V4.1 Flash (KI-gestütztes Review); nur lesend am Quelltext, mit Testsuite und Abdeckungsmessung, ohne Labor-VM und ohne Lastmessung | Keine kritische Lücke. Zwölf Befunde: zwei hoch (Speicherplan vergaß die Speicherbereiche von Tor-Freigaben und XMPP, sodass die Installation mit größtem Nextcloud-Speicher abbrechen konnte; die 2-GB-Unterstützung war für v2.0 nicht nachgemessen), sechs mittel (u. a. zu große Tor-Freigaben für den Standardspeicher, zu kurze Upload-Frist, Mailverwaltung kann über neue Postfachzugänge Mails lesen, kein automatischer Testlauf, veraltete Angaben in SPEC und README), drei niedrig, ein Härtungshinweis | Alle zwölf Befunde sind in v2.1 behoben oder ehrlich dokumentiert. Damit Ähnliches nicht wiederkommt: automatischer Testlauf bei jeder Änderung, Platz- und Speicherbedarf nur noch an einer Stelle mit Test aller Kombinationen, ein Test gleicht die Dokumentation mit dem Code ab, und die Laborabnahme prüft immer die Grenzfälle. Diese Grenzfälle fanden schon vor der Veröffentlichung von v2.1 einen Fehler, den kein Test bemerkt hatte. Jede Hauptversion bekommt künftig eine externe Prüfung. |
| 23.12.2026 | v2.3 | DeepSeek V4.1 Flash 1214 (KI-gestützte Prüfung); Quelltext, veröffentlichte Dateien und lokale Labor-VMs, ohne Nextcloud und ohne Fehlerinjektion | Eine kritische Lücke: Ein übernommener Verwaltungsdienst konnte über einen Symlink im Sicherungsordner root werden. Dazu vier hohe Befunde (Sicherungen ließen sich an einen fremden Schlüssel ausleiten; abgebrochene Updates und Wiederherstellungen wurden nicht zurückgenommen), 18 mittlere und 14 niedrige | Fast alle Befunde teilen wir, Abweichungen stehen mit Begründung in audits/. Bei der Nachprüfung fanden wir dieselbe Schwachstelle an drei weiteren Stellen selbst. Alles ist in v2.4 behoben. Damit es nicht wiederkommt: root greift in Ordner von Diensten nur noch über eine gemeinsame Funktion zu, die keinem Symlink folgt, ein Test meldet neue unsichere Stellen, und die Laborabnahme bricht Updates und Wiederherstellungen absichtlich ab. |
| 26.12.2026 | v2.6 | GPT-6 (OpenAI Codex, KI-gestützte Prüfung); Installation, Neustart, Sicherung und Wiederherstellung in eigenen Labor-VMs, Abgleich der veröffentlichten Dateien; ausdrücklich ohne Angriffs-, Isolations- und Netzwerkprüfungen | Kein kritischer Befund, aber ein hoher: Die frische Installation mit Nextcloud brach zweimal ab, weil der minütliche Hintergrunddienst das halb entpackte Verzeichnis löschte. Drei mittlere (Ausnahmen des Vollbackups zu versteckt, Freigabelinks sind Live-Standorte, Schlussmeldung ohne XMPP-Ports) und vier niedrige zu Texten und Zählweisen | Alle Befunde teilen wir, alle sind in v2.7 behoben. Hinter dem Abbruch steckte mehr: Ein von Hand gestarteter Installer konnte auch neben Updates und Wiederherstellungen laufen. Jetzt schließen sich beide aus. Unsere eigene Abnahme hatte den Fehler nicht gefunden, weil sie Nextcloud nur über Updates prüfte; künftig gehört eine frische Installation mit allen Komponenten dazu, bei der der Hintergrunddienst dauernd angestoßen wird. |

## Auf den Schultern von Riesen

FamilienWölkchen ist ein Zwerg, der auf den Schultern von Riesen steht. Fast alles,
was es kann, leisten freie Projekte, die andere über Jahre gebaut, gepflegt und
abgesichert haben. FamilienWölkchen fügt sie nur sorgfältig zusammen. Danke!

- [Debian](https://www.debian.org/) – das Betriebssystem des Servers mit seinen
  Sicherheitsupdates.
- [Linux](https://kernel.org/) und [WireGuard](https://www.wireguard.com/) – der
  Kern des Systems und das schlanke, moderne VPN für die Geräte der Familie.
- [Go](https://go.dev/) – die Sprache, in der FamilienWölkchen selbst geschrieben ist.
- [Caddy](https://caddyserver.com/) – der Webserver vor allen Diensten, der die
  HTTPS-Zertifikate selbst besorgt und erneuert.
- [Let’s Encrypt](https://letsencrypt.org/) – die freie Zertifizierungsstelle hinter
  diesen Zertifikaten.
- [Nextcloud](https://nextcloud.com/) mit [Notes](https://github.com/nextcloud/notes)
  und [Two-Factor TOTP](https://github.com/nextcloud/twofactor_totp) – Dateien,
  Notizen und die Anmeldung mit zweitem Faktor.
- [MariaDB](https://mariadb.org/), [PHP](https://www.php.net/) und
  [Valkey](https://valkey.io/) – Datenbank, Laufzeit und Zwischenspeicher für Nextcloud.
- [Etherpad](https://etherpad.org/) auf [Node.js](https://nodejs.org/) – die
  gemeinsamen Textseiten.
- [Postfix](https://www.postfix.org/) und [Dovecot](https://www.dovecot.org/) –
  Mail empfangen, versenden und im Postfach bereithalten.
- [Tor](https://www.torproject.org/) – der Tor-Modus für einzelne Geräte und die
  Onion-Adressen der Tor-Freigaben.
- [Prosody](https://prosody.im/) auf [Lua](https://www.lua.org/) – der
  XMPP-Server für den eigenen Chat.
- [Conversations](https://conversations.im/), [Monal](https://monal-im.org/),
  [Gajim](https://gajim.org/) und [Dino](https://dino.im/) – die freien Chat-Apps, mit
  denen die Familie den XMPP-Server nutzt.
- [OwnTracks](https://owntracks.org/) – die freie App, mit der Handys ihren Standort an
  den eigenen Server senden.
- [OpenStreetMap](https://www.openstreetmap.org/), [Protomaps](https://protomaps.com/),
  [Geofabrik](https://www.geofabrik.de/) und [MapLibre](https://maplibre.org/) –
  Kartendaten, Aufbereitung, Grenzverlauf und Anzeige der Karte von GPS.
- [unbound](https://nlnetlabs.nl/projects/unbound/) – der lokale, prüfende
  DNS-Resolver des Servers.
- [AdGuard dnsproxy](https://github.com/AdguardTeam/dnsproxy) und
  [urlfilter](https://github.com/AdguardTeam/urlfilter) – Annahme, Zwischenspeicher
  und Weiterleitung der DNS-Anfragen und das Lesen der Sperrlisten.
- Die Sperrlisten von [StevenBlack](https://github.com/StevenBlack/hosts),
  [HaGeZi](https://github.com/hagezi/dns-blocklists), [oisd](https://oisd.nl/),
  [AdAway](https://adaway.org/) und dem
  [Block List Project](https://github.com/blocklistproject/Lists) – die eigentliche
  Arbeit hinter dem DNS-Filter.
- [chrony](https://chrony-project.org/) – die genaue, mit NTS abgesicherte Uhrzeit.
- [nftables](https://netfilter.org/projects/nftables/) und
  [AppArmor](https://apparmor.net/) – Firewall und die Zäune um jeden einzelnen Dienst.
- [OpenSSH](https://www.openssh.com/) – der Zugang zum Server und die Prüfung der
  Signaturen jeder Freigabe.
- [age](https://age-encryption.org/) – die Verschlüsselung der Sicherungen, und
  [typage](https://github.com/FiloSottile/typage) mit den
  [noble](https://paulmillr.com/noble/)-Bibliotheken – dieselbe Verschlüsselung im
  Browser für die Tor-Freigaben.
- [SQLite](https://sqlite.org/) in der Go-Fassung von
  [modernc](https://gitlab.com/cznic/sqlite) – die kleinen Datenbanken der eigenen Dienste.
- [go-milter, go-msgauth und go-smtp](https://github.com/emersion) von emersion –
  DKIM, DMARC und die Wege zwischen Postfix, Maildienst und Postfach.
- [lamejs](https://github.com/zhuker/lamejs) – der MP3-Kodierer im AudioTeppich.

Alle Bestandteile mit Versionen, Herkunft und Lizenzen stehen in
[DEPENDENCIES.md](DEPENDENCIES.md).
