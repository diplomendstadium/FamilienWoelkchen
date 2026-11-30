# FamilienWölkchen ☁️

Stand: 30. November 2026. Lizenz: [MIT](LICENSE).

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
  über den eigenen Server mit dem Internet. Werbung, bekannte schädliche Seiten
  und in der Grundeinstellung auch Seiten mit Erwachseneninhalten werden dabei für
  alle Geräte gleich herausgefiltert. Auf Wunsch läuft der Verkehr eines Geräts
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

**Stand der Entwicklung:** Es gibt noch keine fertige Software. Fertig sind die
Grundbausteine für sichere Updates (die Prüfung, dass eine neue Version wirklich vom
Herausgeber stammt) und der sichere Grundaufbau des Servers: Die Installation prüft
zuerst alle Voraussetzungen, ohne etwas zu verändern, und bricht mit einer
verständlichen Erklärung ab, wenn etwas fehlt. Danach richtet sie Firewall,
verschlüsselte Webadressen, sichere Zeit und eine eigene Namensauflösung ein, schreibt
keine Protokolle mit Besucherdaten und schützt sich davor, dass du dich beim
Einrichten aus deinem Server aussperrst. Neu sind die drei Verwaltungsbereiche
(Admin, Mail, VPN) mit je eigenem Passwort und zweitem Faktor per Authenticator-App,
Schutz gegen das Durchprobieren von Passwörtern, ein Notfallbefehl für verlorene
Zugänge und eine schlichte dunkle Startseite. Die Verwaltungsbereiche enthalten bisher
nur Anmeldung, Kontoverwaltung und (im Adminbereich) den Zustand der Dienste. Das ist
bisher nur in einer Testumgebung auf dem Entwicklungsrechner geprüft. Die eigentlichen
Dienste wie Dateiablage, E-Mail und VPN folgen in den nächsten Schritten. Der
vollständige Plan steht in [SPEC.md](SPEC.md). Die erste Version wird v0.1 heißen.

## Teil 2: Für Betreiber – Installation und Nutzung

Es gibt noch keine installierbare Freigabe. Sobald v0.1 erscheint, steht hier die
vollständige Schritt-für-Schritt-Anleitung zu Installation, erster Anmeldung,
täglichem Betrieb, Sicherung und Wiederherstellung.

Geplante Voraussetzungen (Einzelheiten in [SPEC.md](SPEC.md), Abschnitte 2 und 9):

- ein frisch installierter Server mit Debian 13 (amd64), der nur für
  FamilienWölkchen genutzt wird, als vollwertige virtuelle Maschine mit etwa
  zwei CPU-Kernen, 4 GB Arbeitsspeicher und 40 GB Speicherplatz sowie öffentlicher
  IPv4; mit 2 GB Arbeitsspeicher läuft eine kleinere, gemessene Auswahl der
  Bestandteile;
- eine eigene Domain, deren benötigte Namen auf diesen Server zeigen;
- Port 25 für E-Mail, eingehend und ausgehend (bei manchen Anbietern muss er erst
  freigeschaltet werden); fehlt er, läuft die Installation trotzdem, Mailempfang
  und -versand bleiben aber ausgeschaltet, bis er funktioniert; außerdem sind die
  Ports 465 (Mailversand) und 993 (Mailabruf) geöffnet;
- SSH-Zugang mit Schlüssel.

Die Installation prüft diese Voraussetzungen zuerst und bricht mit einer
verständlichen Erklärung ab, wenn etwas Zwingendes fehlt; bei Port 25 warnt sie nur.

Wenn die Installation Firewall oder SSH umstellt, bittet sie dich, ein **zweites
Terminal** zu öffnen, dich dort neu per SSH anzumelden und
`sudo familienwoelkchen install --ssh-bestaetigen` einzugeben. So ist bewiesen, dass
du nach der Umstellung noch hineinkommst. Bestätigst du nicht innerhalb von
9 Minuten (einstellbar 2 bis 30), nimmt der Server die Umstellung von selbst zurück,
auch wenn die Verbindung abgebrochen ist.

Geht der Zugang zu einer Verwaltungsseite verloren, etwa mit dem Handy samt
Wiederherstellungscodes, setzt ein Befehl, den nur Root auf dem Server ausführen
kann, den Zugang zurück. Einen Weg über die Webseite gibt es dafür bewusst nicht.

Der Server fragt täglich bei der öffentlichen Schwachstellendatenbank osv.dev nach,
ob seine FamilienWölkchen-Bestandteile bekannte Sicherheitslücken haben. Dabei
erfährt osv.dev, welche Versionen auf deinem Server laufen, aber nichts über Nutzer
oder Inhalte. Der Abgleich lässt sich abschalten.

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
