# Changelog

Alle Versionen von FamilienWölkchen. Format: neueste Version oben. Jede Version enthält
einen Abschnitt **Hinweise für Betreiber**. Ausführlich mit allen Prüfnachweisen stehen
die Versionen in [release-notes/](release-notes/).

## v2.11 – 30. Dezember 2026

Emoji-Reaktionen in Gruppenchats, und „Matrix“ läuft flüssiger und ist der neue Standard.

**Neu:**

- **XMPP:** Reaktionen auf Nachrichten gehen jetzt auch in Gruppen (Conversations, Dino). Das
  eigene Modul `mod_fw_stanzaid` vergibt dafür Nachrichten-IDs, ohne ein Archiv zu führen.
- **Matrix:** Zeichen verändern sich im Fallen, die Schriftzüge „FamilienWölkchen“ und
  „fcknzsfckafd“ laufen mit, ab und zu fällt ein rotes K, A oder I.
- **Kryptografie-Prüfung mit jeder Version,** festgelegt in der Spezifikation; Ergebnis in
  `docs/kryptografie.md`.

**Geändert:**

- **Matrix ist der Standard,** auch auf vorhandenen Servern, auf denen nie ein
  Erscheinungsbild gewählt wurde.

**Behoben:**

- Der Zeichenregen stockte ohne Grafikbeschleunigung und auf großen Bildschirmen.

**Geprüft:** `tools/test` vollständig, Laborabnahme mit Update, Reaktionen in Einzel- und
Gruppenchat und Neuinstallation aus dem Vollbackup (Ablauf in `docs/v2.11/labor`).

**Hinweise für Betreiber:**

- Wer Matrix nicht möchte, wählt im Adminbereich ein anderes Erscheinungsbild.
- Richte VPN-Geräte aus der Zeit vor v2.10 bei Gelegenheit neu ein; das BSI rät, sich nicht mehr
  allein auf 256-Bit-Kurven zu verlassen.
- Das Update ändert weder Firewall noch SSH und läuft ohne Bestätigung.

## v2.10 – 29. Dezember 2026

VPN-Anbieter können Geräte schwerer auseinanderhalten, und neue Schlüssel schützen auch vor
Quantencomputern.

**Neu:**

- **VPN-Ausgangs-Mixer:** Der Server vereinheitlicht TTL, Kennungen, Zeitstempel und Quellports.
  Bisher waren nur die Adressen der Geräte verborgen. Fenstergröße, TCP-Optionen und
  TLS-Merkmale bleiben sichtbar.
- **Schutz vor Quantencomputern:** Neue VPN-Geräte erhalten einen eigenen Zusatzschlüssel, neue
  Sicherungsschlüssel sind hybrid, und auch der Mailserver bevorzugt hybride Verfahren. Webseiten,
  Mailabruf, Chat und SSH taten das schon.
- **Überblick über alle Verfahren** in `docs/kryptografie.md`; der Selbsttest misst, was die
  Dienste wirklich aushandeln.
- **Verwaltungsbereiche starten von selbst wieder,** wenn ein abgebrochener Lauf sie angehalten
  hat.

**Behoben:**

- Nach einem gescheiterten Update konnten Adminbereich, Mail- und VPN-Verwaltung angehalten
  bleiben, bis jemand ihre Seite öffnete; so lange kamen Ausfallmeldungen.
- Der tägliche Abgleich mit bekannten Sicherheitslücken brach seit v2.6 beim Speichern ab, weil
  die Stückliste ein Paket doppelt nennt.
- „Auftrag fehlgeschlagen“ blieb im Adminbereich stehen, obwohl der Auftrag später gelang.
- Mails nannten eine Abhilfe für Probleme, die beim Versand schon behoben waren.

**Geändert:**

- Anrufe und Spiele im Mixer laufen öfter über Vermittlungsserver. Etherpad 3.5.0.

**Geprüft:** `tools/test` vollständig, Laborabnahme mit Update, Mitschnitt beim nachgebildeten
VPN-Anbieter und Neuinstallation (Ablauf in `docs/v2.10/labor`).

**Hinweise für Betreiber:**

- Erzeuge bei Gelegenheit einen neuen Sicherungsschlüssel und hebe den alten für vorhandene
  Archive auf. Vorhandene Schlüssel und VPN-Geräte funktionieren unverändert weiter.
- Das Update ändert weder Firewall noch SSH und läuft ohne Bestätigung.

## v2.9 – 26. Dezember 2026

Server nachts neu installieren, Vollbackup einspielen, morgens merkt niemand etwas.

**Neu:**

- **Vollbackup für einen Umzug:** Ein Häkchen hält vorher alle Dienste mit Nutzerdaten an und
  lässt sie angehalten. So geht zwischen Sicherung und Neuinstallation nichts verloren.
- **XMPP und GPS-Geräte** gehören jetzt zur Sicherung, ebenso offene Einladungscodes der
  Lernspiele, Erscheinungsbild und Auswahl der kleinen Sicherungen.
- **Wiederherstellen mit einem Befehl:** ohne Freigabeschritte danach, auch in einen kleineren
  Nextcloud-Speicher, mit Prüfung von Platz und Komponenten gleich am Anfang.
- **Tor-Freigaben ohne feste Höchstgröße:** Es zählt der freie Platz im Speicherbereich.
- **Paketlisten von Debian selbst:** Installation und Updates ersetzen den Spiegel des
  Serveranbieters durch deb.debian.org und security.debian.org.

**Behoben:**

- Das Vollbackup scheiterte, wenn die Datenbank von Nextcloud oder die Pads größer als
  256 MiB waren.
- Nach einer Neuinstallation nahm der Mailserver keine Mails an, bis der Port-25-Nachweis
  wiederholt war, auch unter derselben IP-Adresse.
- `restore` lehnte eine Schlüsseldatei ohne Zeilenumbruch am Ende ab.
- Nach einem Stromausfall während eines Vollbackups konnte Nextcloud im Wartungsmodus bleiben.
- Verwaltungsbereiche: Beim Setzen eines neuen Passworts wurde der Dienst manchmal beendet.
- Lernspiele: Viele gleichzeitige Anmeldeversuche umgingen die Grenze je Konto.

**Geändert:**

- VPN-Geräte und Mail laufen nach dem Einspielen einer Sicherung sofort, ohne eigene Freigabe.

**Geprüft:** `tools/test` vollständig, Laborabnahme mit Update, Umzug und Neuinstallation
(Ablauf in `docs/v2.9/labor`).

**Hinweise für Betreiber:**

- Lade nach dem Update ein neues Vollbackup herunter. In älteren fehlen XMPP, GPS und der
  Schlüssel der Einladungscodes.
- Das Update ändert weder Firewall noch SSH und läuft ohne Bestätigung.

## v2.8 – 26. Dezember 2026

Updates gelingen auch mit knapper Festplatte, oder sie beginnen gar nicht erst.

**Behoben:**

- **Update bei 6 bis 9,4 GiB freiem Platz** hielt Dienste an, scheiterte dann und ließ sich
  nicht vollständig zurücknehmen (`U1_RUECKNAHME_OFFEN`). Der Server prüft jetzt vor dem
  Anhalten alles, und ein Update verlangt nur noch, was es braucht.
- Nach einem gescheiterten Update blieben 2 GiB bis zu zwei Stunden reserviert, und die
  nächste Nacht begann denselben Fehlversuch erneut, ohne Debian-Updates.
- Reparieren und Abwählen von Komponenten geht auch, wenn der Platz knapp ist.
- `sudo familienwoelkchen update` zeigte gelegentlich ein leeres Ergebnis.

**Geändert:**

- Ein zurückgestelltes Update nennt Grund, freien und nötigen Platz in Worten.

**Geprüft:** `tools/test` vollständig, Laborabnahme mit knapper Platte (Ablauf in
`docs/v2.8/labor`) und frische Installation mit allen Komponenten.

**Hinweise für Betreiber:**

- Ist das Update auf v2.7 bei dir gescheitert, installiere v2.8 direkt. Ab gut 6,5 GB freiem
  Platz ist keine größere Festplatte nötig; warte nach dem Fehlversuch zwei Stunden.
- Das Update ändert weder Firewall noch SSH und läuft ohne Bestätigung.

## v2.7 – 26. Dezember 2026

Antwort auf die dritte externe Prüfung: zuverlässige Installation, klarere Auskünfte.

**Behoben:**

- **Installation mit Nextcloud** konnte mitten im Entpacken abbrechen, weil der
  Hintergrunddienst das Arbeitsverzeichnis löschte. Installer, Aufträge und
  Wiederherstellung schließen sich jetzt gegenseitig aus.
- Die Schlussmeldung der Installation nennt auch die Ports von XMPP.
- Die Vorprüfung zählt fehlende Voraussetzungen und noch offene Prüfungen getrennt.
- Jeder Abbruch der Installation nennt, was du tun kannst.

**Neu:**

- **OwnTracks einrichten** per Knopf oder QR-Code statt Abtippen.
- „Sicherung“ zeigt, wann ein Archiv zuletzt mit `restore --pruefen` geprüft wurde.
- Wartende Aufträge sagen, worauf sie warten.

**Geändert:**

- GPS spricht überall vom **Live-Standort**. Neben dem Vollbackup steht, was es nie
  enthält: Tor-Freigaben, XMPP und GPS.
- README mit Anleitung zum Serverumzug und für den Fall, dass du einmal ausfällst.

**Geprüft:** `tools/test` vollständig, Laborabnahme (frische Installation mit allen
Komponenten unter ständig startendem Hintergrunddienst samt Gegenprobe mit v2.6, Sperren,
Sicherung, Update). Knopf und QR-Code nicht auf einem echten Handy geprüft.

**Hinweise für Betreiber:**

- Das Update ändert weder Firewall noch SSH und läuft ohne Bestätigung.
- Laufende Server sind vom Abbruch nicht betroffen; Daten gingen dabei keine verloren.

## v2.6 – 26. Dezember 2026

Neue Komponente GPS: Handys der Familie auf einer eigenen Karte.

**Neu:**

- **GPS** unter `gps.` (wählbar): Standorte über die freie App OwnTracks (F-Droid, ohne
  Google-Dienste), Karte von Deutschland auf dem eigenen Server, Verlauf bis 24 Stunden,
  Freigabelinks für 4, 8, 12 oder 24 Stunden. Außerhalb der Karte ein Link zu
  OpenStreetMap.

**Geändert:**

- Nachträgliche Wahl von Tor-Freigaben und XMPP rechnet den Arbeitsspeicher von Nextcloud
  mit. README ohne das einzelne Matrix-Bild. Etherpad 3.4.0.

**Behoben:**

- Mails aus der Familie direkt an das Sammelpostfach mit Großbuchstaben in der Adresse
  wurden mehrfach zugestellt.

**Geprüft:** `tools/test` vollständig, Laborabnahme (Update mit und ohne GPS, Wahl und
Abwahl, Neustart, Freigabelinks in Chromium, frische Installation). Nicht mit einem echten
Handy geprüft.

**Hinweise für Betreiber:**

- Das Update ändert weder Firewall noch SSH und läuft ohne Bestätigung.
- GPS schaltet sich nur mit DNS-Eintrag `gps`, genug Arbeitsspeicher und 1,5 GB Platz ein.
  Erstes Passwort: `sudo familienwoelkchen account-reset gps`.

## v2.5 – 23. Dezember 2026

Neues Erscheinungsbild und klare Führung durch Updates mit Firewalländerung.

**Neu:**

- **Erscheinungsbild „Matrix“:** grüne Zeichen fallen über Schwarz, grüne Schrift auf
  ruhigem Grund; Nextcloud mit stehendem Bild. Standard bleibt die Neon-Werkstatt.
- README mit täglich gezählter Statistik und Bildern aller vier Erscheinungsbilder.

**Behoben:**

- `update --netz-bestaetigen` zeigt die Aufforderung zur Bestätigung jetzt wirklich an,
  mit Befehl, SSH-Port, Countdown und Rückmeldung.

**Geändert:**

- Content-Security-Policy erlaubt eingebettete Bilder (`img-src data:`) für den
  Zeichenregen. `go-msgauth` 0.7.2.

**Geprüft:** `tools/test` vollständig, Laborabnahme mit 26 Prüfungen (Update v2.4 → v2.5,
Matrix auf allen Seiten, Update mit Firewalländerung und Bestätigung).

**Hinweise für Betreiber:**

- Das Update ändert weder Firewall noch SSH und läuft ohne Bestätigung.

## v2.4 – 23. Dezember 2026

Sicherheitsversion nach der zweiten externen Prüfung.

**Sicherheit:**

- **Kritisch:** Root folgte Symlinks in Ordnern von Diensten; ein übernommener Dienst
  konnte root werden. Behoben an allen gefundenen Stellen, mit Test gegen neue.
- **Sicherungsschlüssel** nur noch per `sudo familienwoelkchen sicherungsschluessel`
  im Terminal; der Adminbereich zeigt ihn nur an.
- **Anmeldeschutz** für IMAP und Mailversand; strengere Prüfung von DMARC und MTA-STS.
- Engere Grenzen in VPN, DNS-Filter, Tor, XMPP, Systembroker, Archiven und
  Integritätsprüfung.

**Behoben:**

- Abgebrochene Updates und Wiederherstellungen nimmt der Server vollständig zurück.
- DNS-Filter für bis zu 20 Verbindungen zu VPN-Anbietern (bisher 10).
- Etherpad ohne ungenutzte npm-Pakete (377 statt 470), keine bekannte Lücke.

**Hinweise für Betreiber:**

- Das Update ändert die Firewall und läuft deshalb nicht automatisch:
  `sudo familienwoelkchen update --netz-bestaetigen`, dann aus einer zweiten
  SSH-Verbindung bestätigen.
- Den hinterlegten Sicherungsschlüssel einmal vergleichen:
  `sudo familienwoelkchen sicherungsschluessel zeigen`.

## v2.3 – 23. Dezember 2026

XMPP räumt auf: inaktive Konten und alte OMEMO-Geräte.

**Neu:**

- **Inaktive XMPP-Konten:** Nach 6 Monaten ohne An- oder Abmeldung löscht der
  tägliche Auftrag ein Konto (nie benutzte: 6 Monate nach der Anlage), nie solange es
  verbunden ist. 14 Tage vorher kommt eine Mail (`XMPP_KONTEN_INAKTIV`); die
  Kontenliste zeigt den Löschtag, und je Konto gibt es den Schalter „Nicht
  automatisch löschen“. Namen gelöschter Konten sind 12 Monate gesperrt.
- **Alte OMEMO-Geräte:** Das neue Prosody-Modul `mod_fw_geraete` entfernt Geräte,
  die 28 Tage nicht aktiv waren, samt Schlüsselbündel aus der Geräteliste (alte
  Fassung und OMEMO 2). Noch benutzte Apps tragen sich selbst wieder ein.

**Behoben:**

- **XMPP-Zertifikatsabgleich:** Solange Caddy die Zertifikate für `xmpp.` und
  `gruppen.xmpp.` noch ausstellt, endet der stündliche Abgleich ohne Fehlerzustand;
  andere Fehler wiederholt er bis zu viermal.
- **Update kurz nach eingehender Mail:** Die Vorprüfung hielt Postfix-Kindprozesse
  (`smtpd`) an Port 25 für fremde Software; das Update und die Rücknahme scheiterten.
  Jetzt zählen alle Prozesse am Port.
- **Falsche Ausfallmeldung nach Updates:** Die Prüfung nach Updates überspringt
  Dienste nicht gewählter Komponenten; bisher kam die Mail „Dienst nach dem Update
  nicht funktionsfähig“ dann nach jedem Update.

**Hinweise für Betreiber:**

- Die erste Vorwarnmail kann gleich nach dem Update kommen, wenn Konten schon 5½
  Monate oder länger unbenutzt sind; gelöscht wird frühestens 14 Tage danach. Konten,
  die bleiben sollen, im Adminbereich auf „Nicht automatisch löschen“ stellen.
- Alte OMEMO-Geräte verschwinden frühestens 28 Tage nach dem Update.

## v2.2 – 22. Dezember 2026

ARM-Server und drei Fehler aus dem Betrieb.

**Neu:**

- **ARM-Server (arm64):** zweites signiertes Manifest `release-arm64.json` mit eigenem
  Programm, Etherpad-Bündel und SBOM; ein gemeinsames Startskript erkennt den
  Prozessor und lädt die passenden Dateien. `release.json` (amd64) bleibt im Format
  gleich.
- **Umzug zwischen x86 und ARM** über eine kleine Sicherung und Wiederherstellung auf
  dem neuen Server.

**Behoben:**

- **XMPP aus dem eigenen VPN:** Apps auf VPN-Geräten (etwa Conversations) fanden den
  Server nicht, weil die Firewall 5222/5223 aus dem VPN sperrte. Das Update öffnet
  die Ports ohne SSH-Bestätigung.
- **Tor-Freigaben auf der Startseite:** Der Link auf `tor.` fehlte immer; jetzt
  erscheint er, sobald die Tor-Freigaben aktiv sind.
- **Empfohlene Befehle:** `account-reset tor` statt `tordateien` auf der Anmeldeseite,
  `diagnose xmpp` und `diagnose familienwoelkchen` statt nicht vorhandener Namen in
  den Selbsttests; ein Test prüft künftig jeden empfohlenen Befehl.
- **Wiederherstellung ohne falsche Ausfallmeldung:** `restore` läuft als Auftrag;
  keine Warnmail mehr für planmäßig angehaltene Dienste, und Updates und Sicherungen
  warten so lange.

**Hinweise für Betreiber:**

- Wer die Chat-App vorübergehend vom VPN ausgenommen hat, kann das rückgängig machen.
- Ein Wechsel auf ARM geht nur über eine Neuinstallation mit Wiederherstellung.

## v2.1 – 20. Dezember 2026

Antwort auf das externe Review vom 19. Dezember 2026 ([audits](audits/README.md)):
alle zwölf Befunde behoben, dazu Schutz gegen ähnliche Fehler.

**Neu:**

- **Nextcloud wählbar:** Bei der Installation an- oder abwählbar wie die übrigen
  Komponenten (`--komponenten nextcloud,…`), im Adminbereich nachträglich mit
  Größenwahl wählbar und nach Häkchen, eingetipptem „Nextcloud löschen“ und frischer
  Bestätigung abwählbar. Ohne Nextcloud laufen MariaDB, Valkey und PHP-FPM nicht.
- **Komponenten trotz knappem Platz:** Etherpad, Tor-Freigaben und XMPP lassen sich
  nach ausführlicher Warnung auch über den Plattenplan hinaus wählen; die
  Sicherheitsreserve bleibt frei, „Plattenplan unterschritten“ steht in der
  Fehlerübersicht, bis wieder Platz ist.
- **Neue Postfachzugänge begrenzt (F-05):** höchstens fünf in 24 Stunden, jeder als
  Sicherheitsereignis mit Warnmail gemeldet.
- **Dienstmatrix** in SPEC.md 5.9 und **PROZESS.md** für die Arbeitsweise.

**Geändert:**

- **Plattenplan nach Auswahl (F-01, F-02):** eine Quelle für Platten- und RAM-Bedarf;
  12,9 GiB ohne, 19,0 GiB mit allen wählbaren Komponenten.
- **Speicherbereiche 500 MB** für Etherpad, Tor-Freigaben und XMPP, in Schritten von
  0,5 GB vergrößerbar; alte 1-GB-Bereiche schrumpfen beim Update, wenn höchstens
  300 MB belegt sind.
- **Tor-Freigaben (F-03, F-04):** Größte Datei folgt dem freien Speicher; ein Teil des
  Uploads darf 10 Minuten dauern, unfertige Uploads verfallen erst nach einer Stunde
  ohne Fortschritt.
- **Podcast-Abruf (F-11):** `Origin: null` nur mit dem instanzeigenen Schlüssel.
- **Weniger Dauertakt (F-10):** eine gebündelte Dienstprüfung, Firewall-Sets nur bei
  Änderung, minütlich gegen den Kernel geprüft, nach jedem Laden sofort neu.
- **VPN-Ausgangs-Mixer** mit bis zu 20 Verbindungen; Pause zwischen
  Geschwindigkeitsmessungen 60 bis 240 Minuten.
- **Nextcloud ohne Netz (F-12).**
- **DNS-Transparenz (F-08), Begleitdokumente (F-07, F-09):** README nennt, wer welche
  DNS-Anfragen sieht; veraltete Angaben berichtigt, Doku-Tests verhindern neue.
- **Prüfwerkzeuge (F-06):** GitHub Actions, Race-Detektor, Formatprüfung,
  Abdeckungs-Sperrklinke.
- **Abhängigkeiten:** Etherpad 3.3.30, Node.js 26.15.1, Prosody 13.0.9 und Go-Module.

**Behoben:**

- Die 1-MiB-Grenze für die Ausgabe von Hilfsprogrammen wirkte nicht.

**Geprüft:** `tools/test` mit GitHub Actions; Laborabnahme mit 25-GB-Grenzinstallation,
2-GB-Messlauf ohne Nextcloud und Update v2.0 → v2.1 auf 25 GB (51 Prüfungen bestanden,
`docs/v2.1/labor`). Die Grenzfälle fanden vor der Veröffentlichung einen Abbruch der
Erstinstallation ohne Nextcloud (behoben).

**Nachtrag nach der Veröffentlichung:** Die Download-Befehle im README der Freigabe zeigten
noch auf v2.0. Im README auf main berichtigt; ein Doku-Test prüft das jetzt.

### Hinweise für Betreiber

- Das Update braucht keine Bestätigung aus einer zweiten SSH-Verbindung.
- Bestehende Installationen behalten Nextcloud.
- Speicherbereiche in der alten Standardgröße mit höchstens 300 MB Inhalt werden auf
  500 MB verkleinert; vergrößerte bleiben, wie sie sind.
- Wer AudioTeppich als lokale Datei nutzt, trägt die Adresse des Abrufdiensts einmal
  neu ein: über das VPN `https://DEINE-DOMAIN/werkzeuge/proxy.php` öffnen und die
  angezeigte Adresse unter „Werkstatt → Proxy“ eintragen.
- Nach einer nachträglichen Wahl von Nextcloud zeigt
  `sudo familienwoelkchen account-reset nextcloud-hausmeister` das erste Passwort.

## v2.0 – 16. Dezember 2026

**Neu:**

- **XMPP (eigener Chat):** Prosody 13 unter `xmpp.` mit Adressen `name@xmpp.DOMAIN`,
  OMEMO, Gruppenchats unter `gruppen.xmpp.` nur für Mitglieder, Uploads bis 20 MB
  (7 Tage) und Offline-Nachrichten (30 Tage); der Server bewahrt keinen Verlauf auf.
  Konten legt der Adminbereich einzeln oder als Block (1 bis 200 Konten mit
  gegenseitigen Kontakten und Ablaufdatum) an, oder Menschen legen sie selbst über
  eine öffentliche Seite mit PIN an (strenge Grenzen gegen Raten). Die Föderation mit
  anderen Servern ist an und im Adminbereich abschaltbar. Die Statistik zählt nur
  Mengen, keine Inhalte und keine Absender.
- **Tor-Freigaben:** Einzelne Dateien bis 1 GB an Menschen ohne Konto weitergeben.
  Der Browser verschlüsselt die Datei mit einem Passwort, der Server hält nur das
  Chiffrat, und jede Freigabe bekommt eine eigene Onion-Adresse mit Laufzeit und
  Downloadgrenze. Verwaltet wird unter `tor.` mit eigenem Zugang, den der
  Adminbereich nicht sieht.
- **Komponenten ausdrücklich wählen:** Die Erstinstallation fragt jede wählbare
  Komponente mit ja oder nein ab (ohne Rückfragen `--komponenten`, ersetzt die
  `--ohne-*`-Optionen) und prüft den Arbeitsspeicher der Auswahl.
- **DNS-Filter:** Je Sperrliste die Zahl der Einträge, die nur sie enthält, und an
  wie vielen Sperren sie beteiligt oder allein verantwortlich war.
- **VPN:** Geräteliste nach letzter Verbindung, mittlere Verbindungszeit je Tag;
  eigene Karte für den ausgehenden Verkehr des Servers im Monat mit Hochrechnung und
  Warnmail ab einer einstellbaren Schwelle.
- **Etherpad:** Abschnitt „Über dieses Etherpad“ mit Hauptversion und Härtung.
- **README:** Kasten „Für Paranoide“ (Nachbau aus SPEC.md und PROMPT.md) und
  Abschnitt „Auf den Schultern von Riesen“.

**Geändert:**

- **Mailverwaltung:** Domains alphabetisch nach ihrer lesbaren Form (Umlaute wie
  Grundbuchstaben), Hauptdomain zuerst; Schaubilder über 12 Monate.
- **Updates ohne SSH-Bestätigung**, wenn sich an der Firewall nur feste Regeln
  ändern, die eine Freigabe mitbringt (etwa das Set der Komponentenports).
- **Integritätsprüfung:** Aktivierungs-Links eigener Units (Tor-Instanz, Tor-Modus)
  sind kein Befund mehr; XMPP-Wahl, -Abwahl und Föderation übernehmen die Ports.
- **Abhängigkeiten:** `golang.org/x/crypto` 0.62.0; neu Prosody 13 aus der
  signierten Quelle des Prosody-Projekts und typage für die Verschlüsselung im
  Browser. Go 1.27.5, Etherpad 3.3.27, Caddy 2.11.9, Node.js 26.15.0, Nextcloud
  35.0.4 und Notes 6.1.2 waren aktuell.

**Geprüft:** `tools/test`, Browserprüfung der neuen Seiten in allen drei
Erscheinungsbildern, Laborabnahme in zwei frischen VMs (54 Prüfungen bestanden,
`docs/v2.0/labor`).

### Hinweise für Betreiber

- Das Update braucht keine Bestätigung aus einer zweiten SSH-Verbindung.
- Tor-Freigaben und XMPP schaltet das Update ein, wenn DNS-Eintrag, Arbeitsspeicher
  und Platz passen; sonst bleiben sie aus, und die Fehlerübersicht nennt den Grund.
  Für XMPP brauchst du die DNS-Einträge `xmpp.` und `gruppen.xmpp.`, für die
  Tor-Freigaben `tor.`; danach wählst du sie im Adminbereich.
- Den Zugang unter `tor.` schaltest du nach dem Update mit
  `sudo familienwoelkchen account-reset tor` frei.
- XMPP öffnet die Ports 5222, 5223 und 5269 (TCP); in einer Firewall des Hosters
  musst du sie freigeben.
- XMPP-Konten, Nachrichten und Uploads sowie die Tor-Freigaben werden bewusst nie
  gesichert.
- Auf einem Server mit 2 GB Arbeitsspeicher passen nicht alle Komponenten; wer dort
  XMPP will, lässt eine andere weg.

## v1.10 – 15. Dezember 2026

**Neu:**

- **Datenmenge aller Geräte:** Die Startseite der VPN-Verwaltung zeigt je Tag der
  letzten 28 Tage, was alle Geräte zusammen herunter- und hochgeladen haben, darunter
  beide Summen in GB. Es zählt nur Verkehr durch die Gerätetunnel, nicht der des
  Servers selbst (Updates, Speedtests).
- **Lückenabgleich mit betroffenem Teil und Abhilfe:** Adminpanel und Warnmail nennen
  je Fund den Teil (etwa Etherpad, Mailserver, DNS-Filter, alle eigenen Dienste) und
  ob ein Update auf dem Server genügt (eine bereitliegende, geprüfte Freigabe behebt
  den Fund) oder eine neue Version von FamilienWölkchen nötig ist.
- **Funde in nicht eingebautem Go-Code** stehen als „kein Handlungsbedarf“ gesondert
  und lösen keine Mail aus; die SBOM nennt dafür die einkompilierten Go-Pakete.

**Geändert:**

- **„VPN-Anbieter“ heißt jetzt „VPN-Ausgangs-Mixer“** (Seite `/mixer`, alte Adresse
  leitet weiter; Modus „über den Ausgangs-Mixer“). Die README erklärt, warum der Mixer
  die Privatsphäre stärkt.
- **Speedtests:** Das langsamste Fünftel bleibt nur in Gebrauch, wenn alle
  Verbindungen über 100 Mbit/s schaffen (bisher 50 Mbit/s).
- **Mixer-Seite:** Verbindungen nach mittlerer Geschwindigkeit der letzten sieben Tage
  sortiert, schnellste zuerst.
- **Etherpad-Bündel:** ohne ungenutzte Datenbanktreiber und ohne PAC-Proxy-Automatik,
  468 statt 579 Pakete; die bisherigen Funde in `@azure/msal-node` und `basic-ftp`
  entfallen.
- **Abhängigkeiten:** Etherpad 3.3.27, `golang.org/x/exp` aktualisiert; Go 1.27.5,
  die übrigen Go-Module, Caddy 2.11.9, Node.js 26.15.0, Nextcloud 35.0.4 und Notes
  6.1.2 waren aktuell.

**Geprüft:** `tools/test`, Browserprüfung der geänderten Seiten in allen drei
Erscheinungsbildern, Laborabnahme in zwei frischen VMs (33 Prüfungen bestanden,
`docs/v1.10/labor`).

### Hinweise für Betreiber

- Die Datenmenge aller Geräte bewahrt der Server jetzt 30 statt 14 Tage auf; nach dem
  Update ist das Schaubild nach vier Wochen voll.
- Einzelne Bestandteile lassen sich weiterhin nicht auf dem Server austauschen; jede
  Änderung an Programm und Etherpad kommt nur mit einer signierten Freigabe.

## v1.9 – 14. Dezember 2026

**Neu:**

- **Maskierte Kontaktadressen:** Startseite, Impressum und Lernspiele zeigen
  Mailadressen ohne `@` im Quelltext (die Stilvorlage setzt sie zusammen) und daneben
  ausgeschrieben „(name [at] domain [punkt] de)“.
- **Geschwindigkeit der VPN-Anbieter:** Ab fünf gesunden Verbindungen misst der Server
  alle 20 bis 90 Minuten (zufällig) über jede eine Testdatei von Cloudflare (höchstens
  25 MB oder 10 Sekunden). Bis zur nächsten Runde meiden neue Zuweisungen das
  langsamste Fünftel, Geräte darauf wechseln im Ruhezustand; schaffen alle über
  50 Mbit/s, bleiben alle in Gebrauch. Die Seite „VPN-Anbieter“ zeigt das Mittel der
  letzten sieben Tage je Verbindung.
- **Namen für Anbieter-Verbindungen**, beim Anlegen oder später.
- **Mailstatistik:** Schaubilder der angenommenen und versendeten Mails der letzten
  21 Monate, je mit einer Linie für den ganzen Server und je Domain.
- **DNS-Filter:** Schaubilder für alle Geräte (Anfragen je Stunde über 48 Stunden, je
  Tag über 14 Tage, Sperr- und Cachequote je Tag).
- **Zählerstände:** Häkchen „neuer Zähler“ für Umzug oder Zählertausch; der Sprung
  zählt nicht als Verbrauch, die Schaubilder zeigen den Wechsel gestrichelt. Alte
  Dateien bleiben gültig.

**Geändert:**

- **Kfz-Kosten:** Die Kilometerkurve beginnt erst nach den ersten drei Monaten; die
  Kategorie „Tanken“ heißt „Tanken/Laden“ (gespeichert wie bisher).
- **Etherpad:** „Meistaufgerufene Pads“ zählt rollierend die letzten vier Wochen statt
  des Vormonats und zeigt so ab dem ersten Tag Werte (Plugin 0.3.0).
- **DNS-Filter:** Geräte stehen absteigend nach Sperrquote der letzten 14 Tage.
- **Mail:** Solange Port 25 in beide Richtungen nachgewiesen ist, entfällt der
  Port-25-Kasten; die Prüfknöpfe liegen eingeklappt darunter.
- **Selbsttest:** Port 25 über IPv6 erzeugt nur noch einen Hinweis, wenn eine
  Verbindung scheitert; Prüfziele ohne IPv6-Adresse werden nicht mehr aufgezählt.
- **SPEC:** Änderungen an Werkzeugen und Lernspielen dürfen alte Spiel- und
  Datenstände nicht unbrauchbar machen, außer der Herausgeber verlangt es ausdrücklich.
- **Abhängigkeiten:** Go 1.27.5, alle Go-Module, Etherpad 3.3.26, Node.js 26.15.0,
  Caddy 2.11.9, Nextcloud 35.0.4 und Notes 6.1.2 waren aktuell; das Etherpad-Bündel
  ist wegen des Plugins neu gebaut und gepinnt.

**Geprüft:** `tools/test`, Browserprüfung der Schaubilder in allen drei
Erscheinungsbildern sowie Kfz-Kosten und Zählerstände, Laborabnahme in zwei frischen VMs
(`docs/v1.9/labor`, 33 Prüfungen): maskierte Adressen, Pad-Topliste, Mail- und
DNS-Summen, Speedtests über fünf Anbieter-Verbindungen (eine gedrosselt und gemieden),
Update v1.8 → v1.9. Eine Abweichung war ein Fehler des Prüfskripts.

### Hinweise für Betreiber

- Die Topliste der Pads beginnt mit dem Update neu zu zählen; die bisherigen
  Monatszähler werden nicht übernommen.
- Die Mailschaubilder füllen sich ab dem Update; frühere Monate bleiben leer.
- Speedtests laufen nur mit fünf oder mehr Anbieter-Verbindungen. Cloudflare sieht
  dabei nur die Ausgangsadresse des Anbieters.
- Seiten hinter einer Anmeldung und die Abrisszettel der Einladungscodes zeigen
  Adressen weiter unmaskiert.

## v1.8 – 12. Dezember 2026

**Neu:**

- **Lernspiele unter `lernen.DOMAIN`:** 1x1-Trainer und Erdkundig ziehen aus
  „Sonstiges“ auf eine eigene Subdomain mit eigenem Dienst und strenger CSP. Ohne Konto
  wie bisher lokal im Browser; mit Konto speichert der Server den Spielstand, ein Konto
  gilt für beide Spiele, Angemeldete sehen die Bestenliste (ab einem Übungstag mit
  zehn Antworten). Konten nur mit Einladungscode.
- **Adminreiter „Lernspiele“:** Erreichbarkeit mit DNS-Tabelle und „Jetzt prüfen“,
  Einladungscodes in Stapeln bis 500 mit Bezeichnung (Abreißliste zum Ausdrucken, acht
  Wochen gültig, einmal verwendbar, Stapel widerrufbar), Kontenliste mit Sofortlöschen
  und neuem Passwort, Statistik nur in Summen ab fünf Konten, Ab- und Anwahl.
- **Kontaktadressen** `1x1@` und `erdkundig@` der Hauptdomain, beim Update angelegt,
  in der Mailverwaltung deutlich markiert und sperrbar.
- **Datenschutzseite** der Lernspiele; Selbstlöschung mit 24 Stunden Bedenkzeit,
  Löschung nach zwölf Monaten ohne Spiel.
- Installer-Option `--ohne-lernspiele`; Lernspiele in kleiner Sicherung und
  Vollbackup, im Selbsttest und in der Integritätsprüfung.

**Geändert:**

- **Tor-Modus:** Die DNS-Anfragen jedes Geräts laufen über einen eigenen Tor-Weg
  (eigene Loopback-Absenderadresse je Gerät); ein Exit-Betreiber kann die Anfragen
  verschiedener Geräte nicht mehr verbinden.
- Die alten Adressen unter `/werkzeuge/` leiten auf `lernen.` weiter; Abkürzungen auf
  den 1x1-Trainer oder Erdkundig zeigen auf die neuen Seiten.
- **Abhängigkeiten:** `modernc.org/libc` 1.83.2, `x/text` direkt genutzt; alles
  Übrige war aktuell.
- Eigener Sicherungsempfänger: Formular und Fehlermeldung nennen
  `age-keygen -pq=false`, weil age ab 1.4 sonst Post-Quanten-Schlüssel erzeugt.

**Behoben:**

- Etherpad abwählen meldete danach eine Änderung der Autostart-Einträge als möglichen
  Einbruch.

**Geprüft:** `tools/test`, Browserprüfung der Lernspiele, Laborabnahme in zwei frischen
VMs (`docs/v1.8/labor`, 80 Prüfungen): Erstinstallation mit Lernspielen, Tor-DNS je
Gerät, Sicherung, Ab- und Wiederwahl, Update v1.7 → v1.8 ohne und mit DNS-Eintrag
`lernen`. Eine Abweichung war ein Fehler des Prüfskripts.

### Hinweise für Betreiber

- Trage den DNS-Eintrag `lernen` (A, mit IPv6 auch AAAA) ein. Bis dahin läuft alles
  andere normal; der Adminbereich zeigt unter „Lernspiele“, was fehlt.
- Spielstände aus den alten Seiten werden nicht übernommen; alle fangen neu an.
- Passe dein Impressum an: Die Datenschutzseite der Lernspiele nennt dich als
  Verantwortlichen.

## v1.7 – 12. Dezember 2026

**Behoben:**

- **Automatische Nextcloud-Updates** scheiterten und wurden zurückgenommen: Der
  Wartungslauf entpackte neuen Nextcloud-Code mit der umask 0077 des Jobausführers,
  Nextcloud konnte ihn nicht lesen. Der Updater setzt die Rechte jetzt ausdrücklich;
  Installation und Update reparieren vorhandenen Code.
- **Warnmails zu Nextcloud-Updates** liefen unter dem Code der Debian-Updates (etwa
  „Paket aus nicht erlaubter Quelle“) und verschwanden mit dem nächsten Debian-Lauf.
  Jetzt eigene Ereignisse mit dem gescheiterten Schritt.
- Cron von Nextcloud lief nach einem gescheiterten Checkpoint nicht weiter.

**Neu:**

- **Domain-Abkürzung:** weitere eigene Domains leiten auf ein Werkzeug, die
  Startseite, „Sonstiges“ oder ein Pad weiter. Neuer Menüpunkt im Adminbereich mit
  DNS-Tabelle, eigener DNS-Prüfung, täglicher Nachprüfung; Teil der Sicherung.
- Nextcloud-Ergebnis auf der Seite „Updates“ und in `familienwoelkchen update`.
- **Hilfe in Kfz-Kosten**, Spendenlink in Kfz-Kosten und Zählerstände.

**Geändert:**

- Eine zurückgenommene Nextcloud-Version versucht der nächtliche Lauf nicht erneut;
  eine neuere Version oder die Sofortinstallation schon.
- Kfz-Kosten: geglättete Fahrleistung, rollierende Jahreskosten erst ab mehr als 14
  Monaten Daten (ohne die ersten zwölf Monate), Jahreslinien und gleichmäßige
  Beschriftung.
- Nach der Bestätigung mit Passwort und Code zurück zur Ausgangsseite.
- README: Hinweis, dass nach der Installation nichts eingestellt werden muss.
- **Abhängigkeiten:** Etherpad 3.3.26 (Sicherheitsrelease: Chatnachrichten werden
  geprüft), `modernc.org/memory` 1.13.2, `x/exp`; Komponentenrahmen ab Nextcloud 35.0.4
  und Notizen 6.1.2.

**Geprüft:** `tools/test`, Browserprüfung von Kfz-Kosten und Zählerstände,
Laborabnahme mit dem Ausgangsstand der betroffenen Instanz (v1.6, Nextcloud 35.0.3)
über das Update auf v1.7 bis Nextcloud 35.0.4, Domain-Abkürzung mit Pebble
(`docs/v1.7/labor`, 24 Prüfungen; eine Abweichung war ein Fehler des Prüfskripts).

### Hinweise für Betreiber

- Der Wartungslauf, der v1.7 installiert, führt noch den Nextcloud-Schritt von v1.6
  aus; nach der Reparatur durch v1.7 installiert er Nextcloud 35.0.4 meist gleich mit.
  Muss auch die Notizen-App neu entpackt werden, kann er ein letztes Mal warnen; dann
  folgt Nextcloud 35.0.4 in der nächsten Nacht oder mit „Jetzt prüfen und
  installieren“.
- Alte Warnungen zu Nextcloud kannst du im Adminbereich als behoben markieren.

## v1.6 – 10. Dezember 2026

**Neu:**

- **CookieCollector** unter „Sonstiges“: Jeder Klick öffnet eine zufällige bekannte
  Seite in einem neuen Tab, keine doppelt, bevor alle dran waren. Ein Browser, der beim
  Beenden alles löscht, sammelt so wieder gewöhnliche Cookies.
- **Kfz-Kosten** unter „Sonstiges“: Kosten pro Kilometer und Monat, Kilometer pro Jahr,
  Wertverlust, rollierende Jahreskosten und Kostenanteile aus einer JSON-Datei, mit
  Restwert-Simulation und PDF-Druck.
- Beide als App installierbar, mit eigenem Symbol (Keks, Auto) und Rückweg.

**Geändert:**

- **Zählerstände** fragt zuerst nach der Datei („JSON-Datei öffnen“ oder „Neu
  beginnen“) und speichert nur noch in diese Datei, nicht mehr im Browser.
- **Nextcloud-Hintergrund** der Neon-Werkstatt ohne Wolke über der Sonne.
- **Rückweg in AudioTeppich** wieder ein kleiner Knopf statt eines Balkens.
- **Abhängigkeiten:** Etherpad 3.3.25 (Sicherheitsrelease: Pad-Importe nur von eigenen
  Seiten, API-Schlüssel gilt nach Neuladen sofort), `modernc.org/libc` 1.83.1,
  `ncruces/go-strftime` 1.2.1, `x/exp`; Nextcloud 35.0.4 und Notizen 6.1.2 kommen mit
  dem automatischen Nextcloud-Update.
- README: neue Werkzeuge und Hinweis zum zweiten TOTP-Code bei neuen Nextcloud-Konten.

**Behoben:**

- Eingebettete Favicons aller Werkzeuge waren seit v1.3 unlesbar (unmaskierte
  Anführungszeichen im Attribut).

**Geprüft:** `tools/test`, Browserprüfung der geänderten Werkzeuge, Laborupdate
v1.5 → v1.6 mit Selbsttest und Integritätsprüfung (`docs/v1.6/labor`, 16 Prüfungen,
0 Fehler).

### Hinweise für Betreiber

- Wer Zählerstände bisher ohne Datei genutzt hat: einmal „Früheren Browserstand
  übernehmen“ und dann als Datei speichern.
- Neue Nextcloud-Konten: Nach der TOTP-Einrichtung den nächsten Code abwarten; den eben
  benutzten nimmt Nextcloud nicht ein zweites Mal an.
- Der neue Hintergrund kommt mit dem Update von selbst; sonst nichts zu tun.

## v1.5 – 10. Dezember 2026

**Neu:**

- **Erscheinungsbild wählbar** im Adminbereich: Neon-Werkstatt (Standard), Schlicht hell
  und Schlicht dunkel, für alle eigenen Seiten, Etherpad-Startseite und Nextcloud.
- **Etherpad wieder wählen** im Adminbereich, mit Prüfung des DNS-Eintrags vorab.
- **Nextcloud-Speicher vergrößern** im Adminbereich, im laufenden Betrieb.
- **IPv6 nachträglich** ein- und ausschalten mit `sudo familienwoelkchen install --ipv6 ja|nein`.
- DNS-Tabellen zum Abschreiben im README.

**Geändert:**

- Keine Ausfallmeldung während Wartung, Updates und Etherpad-Wahl sowie zehn Minuten
  danach und nach einem Neustart.
- Nach der Installation ist alles über die Verwaltung bedienbar; feste Ausnahmen im
  Terminal.
- Hinweis auf x86-Server im README und im Startskript.
- Abhängigkeiten: x/crypto 0.61.0, x/net 0.65.0, x/text 0.45.0, npm-Pakete im
  Etherpad-Bündel, Node.js ab 26.15.0.

**Behoben:**

- Etherpad nachträglich wählen scheiterte ohne Node.js; Abbruchursache jetzt sichtbar.
- Fehlende Sicherheitskopfzeilen bei Nextcloud; Föderationspfade von außen erreichbar.
- Leerzeichen vor `v=DMARC1` bzw. `v=spf1` wurde übersehen.
- Betriebsdatenbank konnte beim allerersten Start unbrauchbar werden.
- Speichergrenze zu knapp für Node.js-Installation und große Debian-Updates.
- Unterbrochene Paketinstallation blockierte jede Wiederholung.
- Falsche Warnung eine Stunde nach dem Vergrößern des Nextcloud-Speichers.

**Geprüft:** Laborabnahme mit 61 Prüfungen, Abnahme auf zwei echten Servern
(Außenprüfung, Mailwege, VPN-Ausgang über echte Anbieter).

### Hinweise für Betreiber

- Beim Update von v1.4 ist einmal noch eine Ausfallmail möglich (Fehlalarm, als
  behoben markieren).
- DNS-Einträge erst eintragen, dann ausprobieren (negative Zwischenspeicher).

## v1.4 – 9. Dezember 2026

**Neu:**

- **Bis zu zehn VPN-Anbieter-Verbindungen** mit zufälliger Zuweisung, Wechsel nach zwei
  Stunden nur im Ruhezustand und Ausweichen bei Störung.
- **Anzeige „Eigenes VPN“** auf der Startseite, ohne Skript.
- **Fußleiste** mit Impressum, installierter Version und Quelltext/GitHub.
- **Nextcloud im Wölkchen-Stil** über das mitgelieferte Theming.
- **Sperrliste L8** (Piraterie) als Standardliste.
- Weitere VPN-Apps in den Anleitungen (WG Tunnel, NetworkManager).

**Geändert:**

- Getrennte Versandgrenzen: nach außen wie eingestellt, innerhalb des Servers das
  Dreifache.
- Rückweg der Werkzeuge heißt „← FamilienWölkchen“; Quelltext-Link in die Fußleiste.
- Abhängigkeiten: Go-Toolchain 1.27.5, alle Go-Module, Etherpad 3.3.24, Node.js ab 26.14.0.

**Geprüft:** Laborabnahme mit zwei Anbieter-Servern, Störungen ohne direkten Weg ins
Internet, Update v1.3 → v1.4.

### Hinweise für Betreiber

- Der Lückenabgleich meldet `@azure/msal-node` und `basic-ftp` aus dem Etherpad-Bündel;
  im Betrieb nicht geladen (`docs/s8/etherpad-npm-luecken.md`).
- Eine Sicherung mit mehreren Anbieter-Verbindungen ist in v1.3 nur eingeschränkt
  nutzbar.

## v1.3 – 7. Dezember 2026

**Neu:**

- **Ausgang über einen VPN-Anbieter** je Gerät, ohne Ausweichweg bei Ausfall.
- **Impressum** mit Text aus dem Adminbereich.
- **Empfangsvermerk** über Mails im Sammelpostfach.
- **Werkzeuge als Apps** mit Manifest, Symbol und Nutzung ohne Netz.

**Geändert:**

- Update-Anzeige im Adminbereich reißt bei Neustart nicht mehr ab; Wartungsseite.
- „DNS jetzt prüfen“ leert vorher den Zwischenspeicher für die Domain.
- Werkzeuge ohne eigene Versionsnummern; Port 25 ohne DSN.

**Behoben:**

- Tor-Modus umschalten scheiterte unter den AppArmor-Profilen aus v1.2.
- Zählerstände versuchte eine nicht vorhandene Datendatei zu laden.

### Hinweise für Betreiber

- Nach einem Update aus dem Adminbereich neu anmelden.
- Geräte mit offener Umschaltung nach dem Update einmal neu einstellen.

## v1.2 – 7. Dezember 2026

**Neu:**

- **AppArmor-Profile** für die eigenen Dienste.
- **Anmeldung nur mit Passwort** in den drei Verwaltungen.

**Geändert:**

- Werkzeuge ohne frühere Domains und Kontakt.

**Behoben:**

- Seltener Abbruch „caddy.service läuft nicht“ bei Installation und Update.
- Update las große Freigabedateien ganz in den Speicher.
- Update direkt nach einem Neustart scheiterte an der noch nicht abgeglichenen Uhr.

### Hinweise für Betreiber

- Erste Version, die v1.0-Instanzen als Update annehmen; v1.1 hatte keinen Updatepfad.
- Ein Ereignis „Angebotene Freigabe abgelehnt (pfad)“ ist harmlos.

## v1.1 – 7. Dezember 2026

**Neu:**

- **Integritätsprüfung** täglich und nach jedem Start; Meldung unerwarteter Neustarts.
- **Schutz gegen Eingriffe des Hosters** (Gastagent entfernt, cloud-init aus).
- **Warnmails bei vollen Postfächern.**
- **„Sonstiges“** mit AudioTeppich, EinhornBall, 1x1-Trainer, Erdkundig und Zählerstände.
- **Oberfläche „Neon-Werkstatt“** und Kaffeekasse.

**Geändert:**

- Updates kurz nach einem Neustart warten auf die NTS-Uhr.

### Hinweise für Betreiber

- Nach einer Neuinstallation auf derselben Domain den DKIM-Eintrag ersetzen.
- Eigene Änderungen an SSH-Schlüsseln, Diensten oder Konten melden sich einmal in der
  Integritätsprüfung.

## v1.0 – 6. Dezember 2026

Erste Freigabe: Nextcloud, Etherpad, VPN mit DNS-Filter und Tor-Modus, Mailserver mit
Sammelpostfach und Aliasen, drei Verwaltungen mit TOTP, geprüfte automatische Updates
und verschlüsselte Sicherungen auf einem Debian-13-Server.

### Hinweise für Betreiber

- Gelöschte Nextcloud-Dateien sind sofort weg; regelmäßig ein Vollbackup herunterladen.
- Neue Versionen kommen nach drei Tagen Wartezeit automatisch, Debian-Updates nachts.
