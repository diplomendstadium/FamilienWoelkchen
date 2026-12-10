# Abnahme v1.5 auf zwei echten Servern

Ergänzt die Laborabnahme ([labor/README.md](labor/README.md)) nach SPEC.md
Abschnitt 22.3. Die Server heißen hier nur **Server A** und **Server B**; Domains,
Adressen, Schlüssel und Postfächer stehen nicht im Repository.

## Rahmen

- Zwei frisch installierte vServer mit Debian 13 (amd64), je mit eigener Domain,
  Port 25 offen, gesetzten DNS-Einträgen nach README („DNS-Einträge zum
  Abschreiben“) und PTR auf `mail.HAUPTDOMAIN`.
- Zugang: ein eigens erzeugter SSH-Schlüssel des Entwickleragenten, dessen
  öffentlichen Teil der Herausgeber für root hinterlegt. Der private Teil liegt nur
  in der Entwicklungsumgebung außerhalb des Repositorys und wird nach der Abnahme
  gelöscht. Zugangsdaten zu Anbieter- oder Domainkonten erhält der Agent nicht.
- Installiert wird ein Testbuild von v1.5 (SPEC.md 5.7) mit Testschlüssel, aber
  ohne Laborprofil: echte DNS-Auflösung, Zertifikate von Let's Encrypt, echte
  Vorprüfung. Nach der Veröffentlichung kann die signierte v1.4 mit Update auf die
  signierte v1.5 folgen.
- Zerstörende Tests und Tests mit verstellter Uhr bleiben im Labor. Der VPN-Ausgang
  über kommerzielle Anbieter wird hier geprüft, weil das Labor keine echten Anbieter
  hat; die Zugänge trägt der Herausgeber selbst in der Verwaltung ein.
- Nach der Abnahme installiert der Herausgeber beide Server neu.

## Prüfungen

**Schutz des Servers von außen** (`echtserver/aussenpruefung.py`, von einem
Rechner außerhalb und zusätzlich vom jeweils anderen Server):

- Nur SSH-Port, 25, 443, 465 und 993 offen (TCP), WireGuard antwortet nicht auf
  ungültige Pakete, kein offener DNS-Resolver, kein NTP von außen, kein Port 80.
- HTTPS auf allen Namen mit gültigem Zertifikat, TLS 1.0/1.1 abgelehnt, HSTS und
  Sicherheitskopfzeilen, keine Versionsangaben; unbekannter Name und Zugriff über
  die IP liefern keine Inhalte.
- Nextcloud ohne Anmeldung: kein WebDAV, keine Benutzerliste, keine
  Selbstregistrierung, keine Föderation, keine Dateien oder Konfiguration direkt;
  falsches Passwort abgewiesen.
- Verwaltung: ohne Sitzung nur die Anmeldung; fremder Origin abgewiesen.
- Etherpad: eigene Verwaltung, API, Import und Padliste gesperrt.
- SSH: nur Schlüssel, Standardports zu, Algorithmen.
- Mail: Port 25 ohne AUTH, Inhalte erst nach STARTTLS, kein offenes Relais,
  eigene Domain als Absender von außen abgewiesen; 465 nur mit Anmeldung, falsches
  Passwort abgewiesen; 993 mit gültigem Zertifikat.
- Loginschutz: wiederholte Fehlanmeldungen in Verwaltung, Nextcloud, IMAP und
  Submission führen zur Sperre.

**Schutz der Nutzerdaten** (auf dem Server):

- Keine Client-Adressen in Logs von Caddy, Nextcloud, Etherpad, Postfix, Dovecot,
  WireGuard und Journal; keine Mailinhalte oder Passwörter in Logs.
- Dateirechte von Datenverzeichnissen, Datenbanken, Schlüsseln und Sicherungen.
- Freigaberegeln von Nextcloud per API (Passwortpflicht, Ablauf, keine Föderation).
- Sicherung verschlüsselt, Integritätsprüfung und Selbsttest ohne Befund.

**Mail zwischen den Servern und mit einem externen Postfach:**

- A → B und B → A: Zustellung mit TLS, SPF, DKIM und DMARC `pass` beim Empfänger.
- Externes Postfach → A/B (Alias, Sammelpostfach, Alias-Postfach) und A/B →
  externes Postfach; Prüfung der Kopfzeilen beim externen Anbieter mit Hilfe des
  Herausgebers.
- Antwort von der angeschriebenen Aliasadresse, beim Versand angelegter Alias,
  Absenderkorrektur, abgeschalteter Alias, Versandgrenze, Spamprüfung (GTUBE),
  gefälschter Absender von B mit Domain von A wird abgewiesen.
- Weitere Domain mit Nachweis, Autoconfig für Thunderbird.
- Benachrichtigung an eine externe Adresse nach Bestätigungsmail.

**VPN-Ausgang über kommerzielle Anbieter und Tor** (Server A mit vier echten
Anbieterverbindungen, Testgeräte als WireGuard-Peers in einem eigenen
Netz-Namensraum auf Server B):

- Ein Leckzähler in nftables auf Server A zählt jedes Paket eines Anbieter- oder
  Tor-Geräts, das mit Geräteadresse (vor NAT) eine andere Schnittstelle als den
  zugewiesenen Tunnel verlässt; ein Dauermonitor fragt von Server B aus alle drei Sekunden
  die öffentliche Adresse des Testgeräts ab und vermerkt jeden Treffer auf die
  Adresse von Server A.
- Verteilung: viele Geräte anlegen, Zuweisung je Verbindung zählen
  (Gleichverteilung, Chi-Quadrat).
- Störung einer Verbindung (Endpunkt blockiert, Schnittstelle entfernt), aller
  Verbindungen, Löschen der Routingregeln, Neuladen der Firewall: Ausweichen,
  Sperre, Wiederaufnahme, kein Leck.
- Tor: Dienst gestoppt, abgestürzt, Firewall neu geladen: keine Verbindung, kein
  Leck; danach wieder über Tor.
- Moduswechsel mit offener Verbindung: alte Verbindung beendet, kein direktes Paket.
- Wechsel nach zwei Stunden: ruhende Geräte wechseln die Verbindung, ein aktives
  Gerät behält sie.

## Handgriffe des Herausgebers

1. Zwei vServer mit Debian 13 bereitstellen, öffentlichen Abnahmeschlüssel für root
   hinterlegen.
2. DNS-Einträge (Hauptdomain, später eine weitere Domain) und PTR setzen.
3. Port 25 beim Anbieter freischalten lassen, falls nötig.
4. Domains, IPv4/IPv6 und SSH-Port im Chat mitteilen (nicht im Repository).
5. Für die externen Mailtests ein Postfach nennen und eingegangene Kopfzeilen
   bestätigen.
6. Nach der Abnahme beide Server neu installieren.

## Ergebnis

Abnahme am 10. Dezember 2026 mit dem Testbuild v1.5 auf zwei vServern (x86, Debian 13;
ein erster Versuch auf ARM scheiterte wie vorgesehen am Startskript, daraus wurde
der ARM-Hinweis im README).

**Installation:** Beide Server vollständig installiert, Server A mit IPv6, Server B
zusätzlich mit einer zweiten und dritten Domain. Etherpad auf Server B nachträglich
über den Adminbereich gewählt (Node.js nachinstalliert, Zertifikat von Let's
Encrypt). Nextcloud-Speicher im Adminbereich um 3 GB vergrößert, ohne Ausfallmeldung.

**Schutz von außen:** `aussenpruefung.py` von außen und vom jeweils anderen Server
(IPv4 und IPv6): nach den Korrekturen unten 0 Fehler. Gefunden und behoben:

- Fünf Sicherheitskopfzeilen fehlten vor Nextcloud (Caddy setzt sie jetzt).
- Die Erkennungs- und Schlüsselpfade der Nextcloud-Föderation (`/ocm`,
  `/ocm-provider` u. a.) antworteten trotz abgeschalteter Föderation; jetzt 404.

**Schutz der Nutzerdaten:** keine Client-Adressen in Logs (Journal ohne
Speicherung), keine Mailinhalte, Dateirechte korrekt, Freigaberegeln per API
durchgesetzt, Selbsttest ohne Befund.

**Mail:** Port 25 in beide Richtungen nachgewiesen. Zustellung A ↔ B und mit einem
externen Postfach mit TLS, SPF, DKIM und DMARC `pass`. In Thunderbird (vom
Herausgeber bedient): Einrichtung per Autoconfig, Antworten aus dem Sammelpostfach
mit Absenderkorrektur auf den angeschriebenen Alias für drei Domains, keine
Client-Adresse in der versandten Mail. Stapelweise ablaufende Testadressen:
Grenzen, Anlegen, Zustellung, Ablauf ändern, Zugang neu erzeugen, Löschen, danach
stilles Verwerfen. Aliase mehrerer Domains landen im Sammelpostfach mit
Empfangsvermerk. Gefunden und behoben: Die Domainprüfung akzeptierte einen
DMARC-Eintrag mit Leerzeichen vor `v=DMARC1` (Empfänger verwerfen ihn), ebenso bei
SPF. Ein „Verbindung fehlgeschlagen“ in Thunderbird war ein negativ
zwischengespeicherter DNS-Name beim Herausgeber; das README erklärt das jetzt.

**VPN-Ausgang (vier kommerzielle Verbindungen) und Tor:**

- Verteilung von 116 Geräten: 28/31/23/34, mit Gleichverteilung verträglich
  (Chi-Quadrat, p ≈ 0,5).
- Acht Störungen einzelner und aller Verbindungen: Ausweichen nach etwa 85 s, bei
  allen gestört gesperrt, Wiederaufnahme nach 5 s, 0 Leckpakete.
- Routingregeln eines Geräts gelöscht: neun direkte Versuche, alle von der
  Firewall verworfen.
- Tor gestoppt, abgestürzt, Firewall neu geladen: keine Verbindung, 0 Leckpakete.
- Moduswechsel mit offener Verbindung: Verbindung beendet, 0 direkte Pakete.
- Wechsel nach zwei Stunden: alle 29 ruhenden Geräte hatten danach eine andere
  Verbindung, das durchgehend aktive Testgerät behielt seine. Verteilung danach
  6/7/12/5.
- Dauermonitor (alle drei bis vier Sekunden, gut 2000 Messungen über Störungen,
  Tor und Wechsel): die Adresse des Servers nur in den drei absichtlichen
  Abschnitten im Modus „normal“ beim Moduswechseltest, in keiner Messung danach.

**Nebenbefund:** Nach dem Vergrößern meldete die stündliche Prüfung „Datenvolume
war nicht mehr vollständig belegt“. Ursache: Der Kernel nullt die Inode-Tabellen
der neuen Blockgruppen im Hintergrund, das Loop-Gerät gibt dabei Teile der
Reservierung frei (nachgestellt: 14,6 MB nach 1 GB). Der Auftrag wartet jetzt auf
die Nullung und belegt nach; Laborprüfung in `labor/abnahme.sh`.
