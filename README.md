# FamilienWölkchen ☁️

Stand: 5. Dezember 2026. Lizenz: eigener Code [MIT](LICENSE); das ausgelieferte Programm
steht als Ganzes unter GPL-3.0, weil es den Listenparser AdGuard urlfilter (GPL-3.0)
enthält (Einzelheiten in [DEPENDENCIES.md](DEPENDENCIES.md)).

## Teil 1: Worum geht es?

FamilienWölkchen macht aus einem gemieteten Server im Internet eine kleine,
private Cloud für die eigene Familie. Eine Person kümmert sich darum, die anderen
benutzen sie einfach.

Geplant ist:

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
  über den eigenen Server mit dem Internet. Werbung, bekannte schädliche Seiten,
  Torrent-Tracker und in der Grundeinstellung auch Seiten mit Erwachseneninhalten
  werden dabei für alle Geräte gleich herausgefiltert. Auf Wunsch läuft der Verkehr eines Geräts
  zusätzlich über das Tor-Netz.
- **Eigene E-Mail** auf dem eigenen Server: Für jeden Onlineshop oder Dienst eine
  eigene Adresse unter den eigenen Domains, die sich bei Werbung einzeln abschalten
  lässt. Alle diese Adressen landen in einem gemeinsamen Sammelpostfach, das man mit
  einem normalen Mailprogramm auf Handy oder Computer abruft. Antwortet man auf eine
  Mail, geht die Antwort automatisch von der Adresse aus, an die die Mail
  geschickt wurde. Einzelne Adressen können auch ein eigenes Postfach mit eigenem
  Zugang bekommen und sind dann ganz normale Mailadressen. Jedes Postfach hat
  standardmäßig 1 GB Platz und darf 50 Mails am Tag verschicken. Mails werden
  nicht an fremde Postfächer weitergeleitet, und es gibt kein Webmail im Browser.
  Für Tests und Vorführungen lassen sich mit einem Klick 1 bis 50 Testadressen mit
  ausgedachten Namen und leicht abtippbaren Passwörtern aus fünf Wörtern anlegen.
  Die Zugangsdaten kommen als druckbare Liste mit Ablaufdatum; an diesem Tag
  verschwinden die Adressen samt allen Mails von selbst. Thunderbird richtet die
  Postfächer allein aus Adresse und Passwort ein.
- **Drei Verwaltungsseiten** für Betrieb, E-Mail und VPN, die zeigen, ob alles
  läuft, und Sicherungen erstellen. Bei Problemen schickt der Server eine Mail.
  Updates spielt der Server jede Nacht selbst ein; neue FamilienWölkchen-Versionen
  erst nach einer kurzen Wartezeit von standardmäßig drei Tagen.

FamilienWölkchen speichert so wenig wie möglich über seine Nutzer, zum Beispiel
keine Listen, wer wann von wo zugegriffen hat. Es ist für den Eigengebrauch einer
Familie gedacht, nicht als öffentlicher Dienst für Fremde.

**Grenzen:** Wer den Server selbst kontrolliert, also der Serveranbieter oder
jemand mit vollem Zugriff darauf, kann grundsätzlich auch an die Daten gelangen.
FamilienWölkchen ist darauf ausgelegt, gut gegen Angriffe aus dem Internet zu
schützen, kann diese Grenze aber nicht aufheben. Gelöschte Dateien sind sofort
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

**Stand der Entwicklung:** Alle geplanten Bestandteile sind fertig: Dateiablage und
Notizen, gemeinsame Textseiten, VPN mit Filter und Tor-Modus, E-Mail, die drei
Verwaltungsbereiche, Selbsttest, automatische Updates, Schutz vor voller Festplatte
und verschlüsselte Sicherungen bis zum Vollbackup mit allen Dateien und Mails. Alles
ist in Testumgebungen und auf einem echten gemieteten Server geprüft. Die erste
Version heißt v0.1; sie erscheint, sobald der Herausgeber sie signiert und auf
einem frischen Server abgenommen hat. Der vollständige Plan steht in
[SPEC.md](SPEC.md).

## Teil 2: Für Betreiber – Installation und Nutzung

Diese Anleitung gilt ab v0.1. Du brauchst:

- einen frisch installierten Server mit Debian 13 (amd64), der nur für
  FamilienWölkchen genutzt wird, als vollwertige virtuelle Maschine mit etwa
  zwei CPU-Kernen, 4 GB Arbeitsspeicher und 40 GB Speicherplatz (mindestens etwa
  25 GB; dann bleibt für Nextcloud nur wenig Platz) sowie öffentlicher IPv4; mit 2 GB
  Arbeitsspeicher läuft eine kleinere, gemessene Auswahl der Bestandteile;
- eine eigene Domain; die Namen `DEINE-DOMAIN`, `www`, `cloud`, `pad`, `mail`, `vpn`
  und `admin` (jeweils `.DEINE-DOMAIN`) zeigen mit einem A-Eintrag auf die IPv4 des
  Servers, bei IPv6 zusätzlich mit AAAA-Einträgen, dazu `v6check.DEINE-DOMAIN` nur mit
  AAAA; ohne Etherpad entfällt `pad`;
- Port 25 für E-Mail, eingehend und ausgehend (bei manchen Anbietern muss er erst
  freigeschaltet werden); fehlt er, läuft die Installation trotzdem, Mailempfang
  und -versand bleiben aber ausgeschaltet, bis er funktioniert; außerdem sind die
  Ports 465 (Mailversand) und 993 (Mailabruf) geöffnet;
- SSH-Zugang mit Schlüssel als root oder mit sudo.

**1. Startskript herunterladen und prüfen.** Auf dem Server, als root:

```bash
mkdir -p /root/familienwoelkchen && cd /root/familienwoelkchen
```

```bash
curl -fLO https://github.com/diplomendstadium/FamilienWoelkchen/releases/download/v0.1/familienwoelkchen-install.sh
```

```bash
curl -fLO https://github.com/diplomendstadium/FamilienWoelkchen/releases/download/v0.1/familienwoelkchen-install.sh.sig
```

Der öffentliche Schlüssel des Herausgebers lautet:

```text
ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMb7+L4wy/SIivE/Xe8/YkKE6HBsi6XeRP2xCWZ1Eiap
```

Schreibe ihn in eine Datei und lass dir den Fingerprint anzeigen:

```bash
echo 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMb7+L4wy/SIivE/Xe8/YkKE6HBsi6XeRP2xCWZ1Eiap' > herausgeber.pub && ssh-keygen -l -E sha256 -f herausgeber.pub
```

Vergleiche den angezeigten Wert über einen zweiten, unabhängigen Weg (etwa die
Projektseite auf einem anderen Gerät oder eine Nachricht des Herausgebers) mit
`SHA256:mzHq6epzcWtE9VQ/PkTDnvyLFMMGCJrnWschteKKcRk`. Stimmt er nicht, brich ab.
Dann die Signatur des Startskripts prüfen:

```bash
echo 'familienwoelkchen-release namespaces="familienwoelkchen-bootstrap" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMb7+L4wy/SIivE/Xe8/YkKE6HBsi6XeRP2xCWZ1Eiap' > allowed_signers.bootstrap
```

```bash
ssh-keygen -Y verify -f allowed_signers.bootstrap -I familienwoelkchen-release -n familienwoelkchen-bootstrap -s familienwoelkchen-install.sh.sig < familienwoelkchen-install.sh
```

Nur wenn die Ausgabe mit `Good "familienwoelkchen-bootstrap" signature` beginnt,
geht es weiter. Das Startskript lädt die übrigen Dateien der Freigabe, prüft jede
gegen die eingebetteten Prüfsummen und startet erst dann den Installer, der das
signierte Manifest noch einmal vollständig prüft.

**2. Vorprüfung (ändert nichts).**

```bash
sh familienwoelkchen-install.sh --vorpruefung --domain DEINE-DOMAIN
```

Sie nennt jede fehlende Voraussetzung mit genauer Abhilfe.

**3. Installation.**

```bash
sh familienwoelkchen-install.sh --domain DEINE-DOMAIN
```

Der Installer fragt nach IPv6, der Größe des Nextcloud-Speichers (mit Empfehlung)
und zeigt den Fingerprint noch einmal zur Bestätigung. Abwählen lassen sich
Etherpad (`--ohne-etherpad`), der Tor-Modus (`--ohne-tor`) und die DNS-Filterlisten
(`--ohne-dnsfilter`); `--help` nennt alle Optionen. Am Ende zeigt er die
Startpasswörter für admin, mail und vpn **einmalig**; schreibe sie sofort in deinen
Passwortmanager.

Die Installation prüft diese Voraussetzungen zuerst und bricht mit einer
verständlichen Erklärung ab, wenn etwas Zwingendes fehlt; bei Port 25 warnt sie nur.

Wenn die Installation Firewall oder SSH umstellt, bittet sie dich, ein **zweites
Terminal** zu öffnen, dich dort neu per SSH anzumelden und
`sudo familienwoelkchen install --ssh-bestaetigen` einzugeben. So ist bewiesen, dass
du nach der Umstellung noch hineinkommst. Bestätigst du nicht innerhalb von
9 Minuten (einstellbar 2 bis 30), nimmt der Server die Umstellung von selbst zurück,
auch wenn die Verbindung abgebrochen ist.

### Die drei Verwaltungsbereiche

FamilienWölkchen hat drei getrennte Verwaltungsbereiche: `admin.DEINE-DOMAIN`
(Server, Updates, Sicherung), `mail.DEINE-DOMAIN` (E-Mail) und `vpn.DEINE-DOMAIN`
(VPN-Geräte). Jeder Bereich hat den Benutzernamen `hausmeister`, aber ein eigenes
Passwort und einen eigenen zweiten Faktor. Wer einen Bereich öffnen kann, kommt
damit nicht in die anderen.

**Initialpasswörter.** Die Installation zeigt die drei Initialpasswörter genau einmal
im Terminal an und wartet, bis du `notiert` eintippst; danach löscht sie den
Bildschirm. Trage sie sofort in deinen Passwortmanager ein. Eine wiederholte
Installation zeigt sie nicht erneut an. Installierst du ohne Terminal (etwa per
Skript), musst du ausdrücklich angeben, wohin die Passwörter geschrieben werden, zum
Beispiel `--zugangsdaten-fd 3 3>/root/zugangsdaten.txt`; lösche die Datei danach
sicher. Ohne diese Angabe bricht die Installation ab, bevor sie etwas ändert.

**Erste Anmeldung in jedem Bereich:**

1. Mit `hausmeister` und dem Initialpasswort anmelden.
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

Statt `admin` geht auch `mail`, `vpn` oder `nextcloud-hausmeister` (dort ohne
erzwungenen Passwortwechsel, weil Nextcloud ihn nicht kennt). Einen Weg über
die Webseite gibt es dafür bewusst nicht.

### Nextcloud (Dateien und Notizen)

Nextcloud läuft unter `cloud.DEINE-DOMAIN`. Die Installation zeigt das Startpasswort
für das Konto **hausmeister** zusammen mit den Verwaltungspasswörtern einmal an. Bei
der ersten Anmeldung richtest du den zweiten Faktor (TOTP) ein und bekommst
Wiederherstellungscodes. Das Startpasswort darfst du weiter nutzen; ein Wechsel in
den persönlichen Einstellungen von Nextcloud wird empfohlen.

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
  Vergrößern der Festplatte beim Anbieter), Verkleinern nicht:

  ```bash
  sudo familienwoelkchen nextcloud volume-vergroessern
  ```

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
  und ein fester Speicherbereich von 1 GiB; ist er fast voll, nimmt Etherpad keine
  neuen Pads mehr an.
- **Missbrauch:** Im Adminbereich unter „Etherpad“ suchst du ein Pad über seinen
  Namen oder Link und kannst es sperren (sofort unzugänglich, umkehrbar) oder
  endgültig löschen; beides verlangt eine frische Bestätigung mit Passwort und Code.
  Dort siehst du auch die Zahl der Pads und die fünf meistaufgerufenen des
  Vormonats.
- **Abwählen:** Im Adminbereich unter „Etherpad“. Dabei werden alle Pads gelöscht;
  vorher eine Sicherung erstellen, wenn du sie behalten willst. Wieder wählen geht als
  root mit:

  ```bash
  sudo familienwoelkchen install --mit-etherpad
  ```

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

**Festplatte.** Bleiben weniger als 4 GiB frei, schützt sich der Server stufenweise
(D1 bis D4): Zuerst nimmt er keine neuen Dateien mehr an, im Notfall stoppt er
schreibende Dienste, damit nichts beschädigt wird. Er löscht nie deine Dateien, um
Platz zu gewinnen. Sobald fünf Minuten lang wieder genug frei ist, hebt er den Schutz
selbst auf.

**Selbsttest.** Unter „Selbsttest“ oder mit `sudo familienwoelkchen selbsttest`
prüft der Server Zeit, Namensauflösung, DNS-Einträge, Zertifikate, Firewall, SSH,
Dienste, Speicherplatz und Datenschutzeinstellungen. Was er von innen nicht messen
kann, nennt er „nicht prüfbar“.

**Updates.** Jeden Tag um 04:00 Uhr (einstellbar) prüft der Server, ob es eine neue,
vom Herausgeber signierte Freigabe gibt. Eine neue Freigabe installiert er erst nach
einer Wartezeit (standardmäßig drei Tage, einstellbar von 0 bis 30) ab dem Zeitpunkt,
zu dem er sie selbst geprüft hat. Vorher legt er einen Wartungscheckpoint an; geht
etwas schief, kehrt er auf den vorherigen Stand zurück. Debian-Updates installiert er
im selben Lauf ohne Wartezeit, aber nur aus den erlaubten Paketquellen. Ändert ein
Update die Firewall oder SSH, installiert er es nicht unbeaufsichtigt; dann im
Terminal `sudo familienwoelkchen install --release-dir PFAD` ausführen und wie bei der
Installation aus einer zweiten SSH-Verbindung bestätigen. Lief drei Tage lang kein Debian-Update erfolgreich durch,
meldet der Server das als Problem. Sofort installieren kannst du im Adminbereich unter
„Updates“ oder mit:

```bash
sudo familienwoelkchen update
```

**Lückenabgleich.** Der Server fragt täglich bei der öffentlichen
Schwachstellendatenbank osv.dev nach, ob seine FamilienWölkchen-Bestandteile bekannte
Sicherheitslücken haben. Dabei erfährt osv.dev, welche Versionen auf deinem Server
laufen, aber nichts über Nutzer oder Inhalte. Der Abgleich lässt sich abschalten;
dann steht dort „nicht geprüft“. Ein Fehler beim Abgleich ist nie eine Entwarnung.

**Reputation.** Einmal täglich prüft der Server, ob seine öffentliche IPv4-Adresse auf
einer Sperrliste für Mail steht (Barracuda, SpamCop, PSBL, UCEPROTECT Stufe 1).
Steht sie dort, lehnen Empfänger, die diese Liste nutzen, Mails ab; die Übersicht
im Adminbereich nennt dann je Liste den Link zur Austragung. Oft stammt ein Eintrag
vom Vornutzer der Adresse. Die Abfrage läuft unverschlüsselt über den eigenen
DNS-Resolver des Servers und legt den Listen nur die Server-Adresse offen. Spamhaus
und Listen für Domains prüft diese Version nicht; „unbekannt“ heißt, dass eine
Liste nicht geantwortet hat, und ist keine Entwarnung.

**Benachrichtigungen.** Wichtige Ereignisse schickt der Server höchstens einmal am Tag
per Mail an das Sammelpostfach. Solange es den Mailserver noch nicht gibt, erscheinen
sie nur im Adminbereich. Hinweise ohne Sicherheitsbezug lassen sich abschalten.

**Sicherung.** Unter „Sicherung“ erzeugst du einmal einen Sicherungsschlüssel. Den
privaten Teil zeigt der Server nur ein einziges Mal; bewahre ihn getrennt vom Server
auf, etwa im Passwortmanager und auf Papier. Der Server kennt danach nur den
öffentlichen Teil und kann deine Sicherungen selbst nicht mehr lesen. Eine kleine
Sicherung liegt 48 Stunden zum Herunterladen bereit und wird dann gelöscht. Die
Zugänge admin, mail und vpn sind nie Teil einer Sicherung.

Das **Vollbackup** enthält alles, auch Nextcloud mit allen Dateien und alle
Postfächer. Der Server streamt es direkt verschlüsselt an deinen Browser, ohne
Kopie auf dem Server. Solange der Download läuft, ist Nextcloud im Wartungsmodus
und die Postfächer sind nicht erreichbar; einliefernde Mailserver versuchen es
später erneut. Bricht der Download ab, ist alles sofort wieder frei, und das
Vollbackup zählt nicht. Das Datum des letzten vollständig heruntergeladenen
Vollbackups steht unter „Sicherung“; nach 30 Tagen (einstellbar) erinnert der
Server daran.

**Wiederherstellung.** Auf dem Server; der Befehl fragt verdeckt nach dem privaten
Schlüssel, prüft das ganze Archiv und ersetzt erst nach deiner Bestätigung etwas:

```bash
sudo familienwoelkchen restore --archiv DATEI.age
```

Ein großes Vollbackup musst du nicht erst auf den Server kopieren. Von deinem
Rechner aus geht es in zwei Schritten: erst prüfen (ändert nichts), dann
wiederherstellen. `schluessel.txt` enthält den privaten Schlüssel
(`AGE-SECRET-KEY-1…`), die Datei bleibt auf deinem Rechner:

```bash
cat schluessel.txt familienwoelkchen-vollbackup-DATUM.age | ssh root@SERVER familienwoelkchen restore --archiv - --pruefen
```

```bash
cat schluessel.txt familienwoelkchen-vollbackup-DATUM.age | ssh root@SERVER familienwoelkchen restore --archiv - --ja
```

Der Server braucht dafür freien Platz in der Größe der Nextcloud-Dateien und der
Postfächer aus der Sicherung; er prüft das vorher. Mail bleibt danach im
Prüfzustand, bis du sie in der Mailverwaltung freigibst.

Nach einer Wiederherstellung bleiben die VPN-Geräte aus der Sicherung gesperrt, bis
du sie in der VPN-Verwaltung freigibst; prüfe vorher die Geräteliste. Nennt die
Wiederherstellung ein anderes Gerätenetz, führe zuerst `sudo familienwoelkchen
install` aus, damit die Geräte ihre Adressen behalten.

**VPN-Geräte.** In der VPN-Verwaltung (`vpn.DEINE-DOMAIN`) richtest du jedes Gerät
einzeln ein: Name, auf Wunsch ein Ablaufdatum, dann zeigt die Seite einmalig einen
QR-Code und eine Konfigurationsdatei. Den QR-Code scannt die offizielle
WireGuard-App; Anleitungen für Android, iPhone/iPad, Windows, macOS und Linux stehen
unter „Anleitungen“. Ein widerrufenes oder abgelaufenes Gerät verliert sofort jede
Verbindung. Die Sperrlisten des DNS-Filters wählst du im Adminbereich auf der
Übersicht ab oder wieder an; welche Listen gelten, Ausnahmen für einzelne Adressen
und die Statistik findest du in der VPN-Verwaltung unter „DNS-Filter“.

**Tor-Modus.** Auf der Seite eines Geräts in der VPN-Verwaltung stellst du es auf den
Tor-Modus um. Seine Webseiten und anderen TCP-Verbindungen gehen dann über das
Tor-Netz, Namen werden über Tor aufgelöst; UDP (auch QUIC und viele Videoanrufe),
Ping und IPv6 ins Internet sind für dieses Gerät gesperrt. Läuft Tor nicht, erreicht
das Gerät nichts, statt still direkt ins Internet zu gehen. Der Tor-Modus ist
langsamer, manche Seiten sperren Tor, und er ersetzt nicht den Tor Browser. Im
Adminbereich kannst du den Tor-Modus auf der Übersicht für alle Geräte abwählen
(Tor wird dann gestoppt) und wieder wählen.

**Mailprogramm einrichten (geplant für v0.1, mit dem Mailserver).** Thunderbird
richtet ein Postfach normalerweise selbst ein: „Konto hinzufügen“, Name, Adresse und
Passwort eingeben, fertig. Bei weiteren Domains (nicht der Hauptdomain) klappt das
nur, wenn du den in der Mailverwaltung genannten DNS-Eintrag `autoconfig.DEINE-
WEITERE-DOMAIN` angelegt hast. Findet Thunderbird nichts, wähle „Manuell einrichten“
und trage ein (`DEINE-DOMAIN` ist die Hauptdomain, auch für Adressen weiterer Domains):

| | Posteingang | Postausgang |
|---|---|---|
| Protokoll | IMAP | SMTP |
| Server | `mail.DEINE-DOMAIN` | `mail.DEINE-DOMAIN` |
| Port | 993 | 465 |
| Verbindungssicherheit | SSL/TLS | SSL/TLS |
| Authentifizierung | Passwort, normal | Passwort, normal |
| Benutzername | die vollständige Mailadresse | die vollständige Mailadresse |

Dieselben Werte gelten für andere Mailprogramme. STARTTLS, Port 143 und POP3 gibt es
bewusst nicht. Die Mailverwaltung zeigt die Werte für jedes Postfach noch einmal an.

**Fehlersuche.** Der Server speichert keine Protokolle mit Besucherdaten. Zur
Fehlersuche kannst du als Root die Ausgabe eines Dienstes live mitlesen; gespeichert
wird dabei nichts, der Adminbereich zeigt den laufenden Abgriff an, und nach
60 Minuten endet er von selbst:

```bash
sudo familienwoelkchen diagnose caddy
```

Statt `caddy` geht auch `unbound`, `chrony`, `ssh`, `familienwoelkchen` oder `system`.

### Vertrauen in den Herausgeber

Eine Instanz installiert jede Freigabe automatisch, die mit dem Release-Schlüssel
des Herausgebers diplomendstadium gültig signiert ist, nach einer einstellbaren
Wartezeit (standardmäßig drei Tage). Wer FamilienWölkchen betreibt, vertraut damit
dem Herausgeber. Der Fingerprint dieses Schlüssels lautet:

```text
SHA256:mzHq6epzcWtE9VQ/PkTDnvyLFMMGCJrnWschteKKcRk
```

Vergleiche ihn vor einer Installation über einen unabhängigen Weg, nicht nur mit
dieser Datei: Wer das Repository manipuliert, könnte auch diese Zeile ändern. Vor
der ersten Installation prüfst du das signierte Startskript selbst mit OpenSSH;
die genauen Befehle stehen hier, sobald v0.1 erscheint.
