# FamilienWölkchen ☁️

Stand: 29. November 2026. Lizenz: [MIT](LICENSE).

## Teil 1: Worum geht es?

FamilienWölkchen macht aus einem gemieteten Server im Internet eine kleine,
private Cloud für die eigene Familie. Eine Person kümmert sich darum, die anderen
benutzen sie einfach.

Geplant ist:

- **Eigene Dateiablage und Notizen** (mit Nextcloud): Fotos, Dokumente und Notizen
  liegen auf dem eigenen Server statt bei einem großen Anbieter. Jedes
  Familienmitglied hat ein eigenes Konto, geschützt mit Passwort und einem
  zusätzlichen Code aus einer App auf dem Handy. Geteilte Links funktionieren
  nur mit Passwort und höchstens 14 Tage lang.
- **Gemeinsame Textseiten** (mit Etherpad): Jeder kann ohne Anmeldung zusammen an
  einem Text schreiben. Eine Seite wird drei Monate nach ihrer letzten Änderung
  automatisch gelöscht.
- **Sicheres Surfen unterwegs** (mit WireGuard): Handy oder Laptop verbinden sich
  über den eigenen Server mit dem Internet. Werbung und bekannte schädliche
  Seiten werden dabei herausgefiltert. Auf Wunsch läuft der Verkehr eines Geräts
  zusätzlich über das Tor-Netz.
- **Weiterleitungsadressen für E-Mail**: Für jeden Onlineshop oder Dienst eine
  eigene Adresse, die Mails an das eigene Postfach weiterleitet und sich bei
  Werbung einzeln abschalten lässt.
- **Eine Verwaltungsseite**, die zeigt, ob alles läuft, und Sicherungen erstellt.
  Updates spielt der Server jede Nacht selbst ein.

FamilienWölkchen speichert so wenig wie möglich über seine Nutzer, zum Beispiel
keine Listen, wer wann von wo zugegriffen hat. Es ist für den Eigengebrauch einer
Familie gedacht, nicht als öffentlicher Dienst für Fremde.

**Grenzen:** Wer den Server selbst kontrolliert, also der Serveranbieter oder
jemand mit vollem Zugriff darauf, kann grundsätzlich auch an die Daten gelangen.
FamilienWölkchen schützt gut gegen Angriffe aus dem Internet, kann diese Grenze
aber nicht aufheben. Ein vollständiger Schutz vor Werbung, Tauschbörsen oder
Spam ist ebenfalls nicht möglich.

**Stand der Entwicklung:** Es gibt noch keine fertige Software. Der vollständige
Plan steht in [SPEC.md](SPEC.md). Die erste Version wird v0.1 heißen.

## Teil 2: Für Betreiber – Installation und Nutzung

Es gibt noch keine installierbare Freigabe. Sobald v0.1 erscheint, steht hier die
vollständige Schritt-für-Schritt-Anleitung zu Installation, erster Anmeldung,
täglichem Betrieb, Sicherung und Wiederherstellung.

Geplante Voraussetzungen (Einzelheiten in [SPEC.md](SPEC.md), Abschnitte 2 und 9):

- ein frisch installierter Server mit Debian 13 (amd64), der nur für
  FamilienWölkchen genutzt wird, als vollwertige virtuelle Maschine mit etwa
  einer CPU, 2 GB Arbeitsspeicher und 40 GB Speicherplatz sowie öffentlicher IPv4;
- eine eigene Domain, deren benötigte Namen auf diesen Server zeigen;
- offener Port 25 für E-Mail, eingehend und ausgehend (bei manchen Anbietern muss
  er erst freigeschaltet werden);
- SSH-Zugang mit Schlüssel.

Die Installation prüft diese Voraussetzungen zuerst und bricht mit einer
verständlichen Erklärung ab, wenn etwas fehlt.

### Vertrauen in den Herausgeber

Eine Instanz installiert jede Freigabe automatisch, die mit dem Release-Schlüssel
des Herausgebers diplomendstadium gültig signiert ist. Wer FamilienWölkchen
betreibt, vertraut damit dem Herausgeber. Der Fingerprint dieses Schlüssels lautet:

```text
SHA256:mzHq6epzcWtE9VQ/PkTDnvyLFMMGCJrnWschteKKcRk
```

Vergleiche ihn vor einer Installation über einen unabhängigen Weg, nicht nur mit
dieser Datei: Wer das Repository manipuliert, könnte auch diese Zeile ändern.
