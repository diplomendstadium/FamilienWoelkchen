# S8 – Mailserver: Arbeitsplan

Stand: 5. Dezember 2026. Status: **umgesetzt; Ergebnis im [Stufenbericht](stufenbericht.md).** Grundlage: SPEC.md 22.2 (S8), gelesen
nach 22.1: Abschnitte 0, 6, 7, 8, 9.2, 15, 16.4, 17, 19. Teilstände werden als solche
gekennzeichnet; am Ende steht der Stufenbericht.

## Entscheidungen des Herausgebers vor S8 (4. Dezember 2026)

- **V-S7-1:** DNS-Anfragen von Tor-Geräten zuerst gegen die Sperrlisten, Auflösung dann
  über Tor (SPEC.md 13.2, 14).
- **V-S7-2:** wie vorgeschlagen (SPEC.md 12.4).
- **V-S7-3:** gemeinsamer DNS-Pfad der Tor-Geräte bleibt (SPEC.md 14).
- **V-S7-4:** Option B, Modus schon beim Anlegen (SPEC.md 12.1); umgesetzt: ein Tor-Gerät
  entsteht mit offener Umschaltung, also in keinem Firewall-Set, und wird erst nach
  nachgewiesenem Tor-Pfad freigegeben. Gelingt der Nachweis nicht, bleibt es gesperrt;
  die Konfiguration wird trotzdem ausgeliefert, weil ein vom Server erzeugter Schlüssel
  sonst verloren wäre.
- **Testumgebung (4. Dezember 2026):** ein Hetzner-Testserver mit Port-25-Freigabe,
  Testdomain bei Netcup (weitere Maildomain als Subdomain), Posteo-Testpostfach, auf das
  nur der Herausgeber zugreift. Kein zweiter Cloud-Server; die Anbieterunabhängigkeit
  weist eine lokale generische KVM-VM nach (SPEC.md 20.2, 22.3). Der Agent arbeitet mit
  einem temporären, ablaufenden SSH-Schlüssel direkt auf dem Testserver. Konkrete Werte
  stehen nur lokal in `.testumgebung/` (nicht versioniert).

## Teilpakete

Reihenfolge nach Abhängigkeit. P1 bis P6 entstehen im lokalen Labor mit lokalen
Mailgegenstellen; P7 läuft auf dem Testserver nach
[server-und-dns.md](server-und-dns.md). Vorab wird der bisherige Stand (S1 bis S7) als
Testbuild einmal auf dem Testserver installiert: der erste Lauf auf einem echten vServer.

| Paket | Inhalt | SPEC.md |
|---|---|---|
| P1 Mail-Grundlage | Postfix und Dovecot aus Debian unter eigenen Diensten und Konten, Ports 25/465/993, Zertifikatsadapter von Caddy, TLS-Richtlinie (DANE über unbound, MTA-STS, sonst verschlüsselt ohne Prüfung, nie Klartext), Queuegrenzen und Backoff bis 48 h, Logs ohne Adressen | 6, 8.2, 15.5 |
| P2 Mail-Datenbestand und Mailoberfläche | Domains mit TXT-Nachweis und DNS-Status, Hauptdomain automatisch, Aliase und Catchall, Sammel- und Alias-Postfächer, Zugangsdaten (32 Zeichen, ARGON2ID), Kontingente, Versandgrenzen, Übersichten, Autoconfig | 15.1, 15.2, 15.4 |
| P3 Milter | Absenderregeln, Absenderkorrektur mit 90-Tage-Zuordnung, DKIM-Signatur nach Korrektur, Entfernen von Trace-Headern, SPF/DKIM/DMARC eingehend, Spamhaus ZEN, gesperrte Aliase je Empfänger verwerfen | 15.1, 15.3, 15.6 |
| P4 Nachweise, Zähler, Grenzen | Port-25-Nachweis mit Prüfadresse, Zählung aus den Zustellzeilen, Alias-, Versand- und Kontingentgrenzen, Benachrichtigungen lokal zustellen, PTR-Hinweis | 9.2, 15.1, 15.4, 16.4 |
| P5 Testadressen-Blöcke | Anlage, druckbare Liste, Ablauf und Löschung | 15.7 |
| P6 Betrieb | Sicherungs- und Wiederherstellungsadapter, Plattenstufen, Selbsttest, Updateadapter, Lückenabgleich | 16, 17, 19 |
| P7 Abnahme auf dem Testserver | Hetzner-Testserver, Posteo als Gegenstelle, Thunderbird ESR, keine Spoof-/Relay-Wege, 90-Tage-Ablauf, gemischte Empfänger, Kontingent-/Queue-/TLS-Fehler | 22.2, 23 |

## Befunde auf dem Testserver

Erster Lauf auf einem echten vServer (Hetzner Cloud, Debian 13.8, 2 vCPU, 3,7 GiB nutzbar,
38 GB): Testbuild v0.1 mit dem Stand von S7, nur Vorprüfung (keine Änderungen). Bestanden:
System, Kernel, KVM, WireGuard, nftables, cgroups v2, Sandboxen, Ressourcen, Werkzeuge,
Freigabeprüfung, SSH-Schlüssel, Ports, IPv4 und IPv6, DNSSEC-validierender Resolver,
NTS-Zeit (Abweichung 0,000 s), CAA, Port 25 ausgehend über IPv4. Ein absichtlich noch
fehlender Name führte zum erwarteten Abbruch mit genauer Hilfe (`PF_DNS_FEHLT`).

- **B-S8-1 Port 25 ausgehend über IPv6 nicht nachweisbar.** SPEC.md 9.2 verlangt je
  verwendeter IP-Familie die Begrüßung von mindestens zwei der Prüfziele Posteo, GMX und
  mailbox.org. Nur mailbox.org hat Mailserver mit IPv6-Adresse; Posteo und GMX haben keine.
  Mit IPv6 ist die Regel daher nie erfüllbar, und Mail bliebe nach 15.1 dauerhaft inaktiv.
  Die Hilfe nennt zudem eine Anbietersperre als Ursache, obwohl die Ziele kein IPv6 haben.
  Siehe V-S8-1.
- **Installation auf dem Testserver** (Testbuild v0.1, Stand S7 mit V-S8-1): Der erste Lauf
  brach in Schritt 13 („Firewall und SSH“) ab, weil die Bestätigung aus einer zweiten
  SSH-Verbindung ausblieb (Fehler im Steuerskript des Agenten, nicht im Produkt). Der
  Installer nahm Firewall und SSH-Härtung nach 9 Minuten wie vorgesehen zurück. Die
  Wiederholung setzte in 2 Minuten fort, ohne Schlüssel oder Daten zu überschreiben.
  Danach: alle 20 Dienste aktiv, gültige Let's-Encrypt-Zertifikate für alle Namen, HSTS,
  externer IPv6-Nachweis über `v6check`, Reverse-DNS in beiden Richtungen, von außen nur
  SSH, HTTPS und WireGuard offen, Selbsttest 45 in Ordnung, 0 Probleme. Nextcloud erhielt
  die Empfehlung von 16 GB.
- **B-S8-2 Veraltete Texte.** Die Abschlussmeldung des Installers nannte „Stufe S4“ und
  „Firewall: nur SSH und HTTPS offen“ (WireGuard fehlte). Behoben.
- **B-S8-3 Selbsttest ohne Update- und Backupstatus.** SPEC.md 16.2 verlangt beide; der
  Selbsttest meldete sie aus einem frühen Entwicklungsstand als „noch nicht enthalten“,
  ebenso Tor, das seit S7 eine eigene Prüfung hat. Behoben: Der Selbsttest bewertet U1
  (zurückgenommenes Update, gescheiterte Suche, verfügbare Freigabe), U2 (72-Stunden-Frist
  wie die Überwachung) und das letzte Vollbackup gegen die Erinnerungsfrist. Offen als
  „nicht prüfbar“ bleibt nur Mail. Auf dem Testserver nachgewiesen (nach Update auf v0.2):
  „Updates“ und „Sicherung“ als Hinweis vor dem ersten Wartungslauf und ohne Vollbackup,
  46 in Ordnung, 0 Probleme.
- **U1-Updateweg auf echter Hardware:** v0.1 → v0.2 (Testbuilds) über
  `--aktualisieren` erfolgreich, alle Dienste weiter aktiv. Ein Testbuild ohne
  Updatepfad im Manifest wurde zu Recht mit `RELEASE_PATH_UNSUPPORTED` abgelehnt; das
  Laborskript `docs/s1/labor/testbuild.sh` nimmt dafür jetzt `UPDATE_FROM=vX.Y`.
- **B-S8-4 timesyncd im Fehlerzustand.** Beim Einrichten von chrony entfernt Debian
  `systemd-timesyncd` im laufenden Betrieb; dessen Watchdog hinterließ einen
  Fehlerzustand in `systemctl --failed` bis zum nächsten Neustart. Behoben: Der Installer
  setzt ihn nach dem Start von chrony zurück.
- **B-S8-5 Anmeldung an Admin-, Mail- und VPN-Oberfläche im Browser unmöglich.** Jede
  Anmeldung endete mit „Die Anfrage kam nicht von dieser Seite“; nur Nextcloud ging. Die
  drei Oberflächen sendeten `Referrer-Policy: no-referrer`. Nach dem Fetch-Standard setzen
  Browser bei dieser Richtlinie für Formular-POSTs `Origin: null`, und die Origin-Prüfung
  (SPEC.md 7.4) lehnte das zu Recht ab. Die Labortests setzten den Origin selbst und
  konnten den Fehler deshalb nicht zeigen. Behoben mit `Referrer-Policy: same-origin`:
  Der Referer bleibt in der eigenen Origin, fremde Seiten erfahren weiterhin nichts. Die
  Prüfung bleibt unverändert streng, auch `Origin: null` wird weiter abgelehnt. Ein Test
  sichert die Richtlinie. Auf dem Testserver nach Update auf v0.3 nachgewiesen: alle drei
  Oberflächen senden `same-origin`, ein POST mit eigener Origin passiert die Prüfung.

- **B-S8-6 Update mit Firewalländerung nicht installierbar.** Ändert ein Update Firewall
  oder SSH, hält der Updateweg zu Recht an und verlangt die Bestätigung im Terminal. Der
  genannte Befehl `familienwoelkchen install --release-dir …` scheiterte aber an der
  eigenen Vorprüfung („eine Wiederholung verwendet genau die installierte Freigabe“), und
  `sudo familienwoelkchen update` lief in denselben Halt. Ein solches Update war damit
  gar nicht installierbar. Aufgefallen beim Update auf den Mailserver, der die Mailports
  öffnet. Behoben: `sudo familienwoelkchen update --netz-bestaetigen` startet die neue
  Jobart `update-netz` (nur root); der Installer erhält dann `--netz-bestaetigen` und
  wartet im Schritt „Firewall und SSH“ wie bei der Installation auf die Bestätigung aus
  einer zweiten SSH-Verbindung, sonst nimmt er die Änderung zurück. Auf dem Testserver
  nachgewiesen (v0.3 → v0.4 mit Bestätigung).
- **Lückenabgleich meldet 16 npm-Pakete aus Etherpad (Testbuild v0.13).** Nicht aus dem
  Mailteil; Etherpad 3.3.22 ist das neueste Release. Behoben über eigene npm-Overrides mit
  festem Lockfile-Patch (`etherpad/abhaengigkeiten/`, `tools/release etherpad-lockfile`):
  13 Bestandteile angehoben, drei bleiben gemeldet und sind im Betrieb nicht geladen oder
  nicht aufgerufen (@azure/msal-node, basic-ftp, image-size). DOCX-Export auf Entscheidung
  des Herausgebers gesperrt (Plugin 0.2.0), weil html-to-docx nicht aktualisierbare Kopien
  von image-size und nanoid enthält. Einzelheiten und Belege in
  [etherpad-npm-luecken.md](etherpad-npm-luecken.md).
- **Etherpad-Plugin: Sperre wirkte nicht auf offene Verbindungen (behoben, Plugin 0.2.1).**
  Beim lokalen Test aus dem Bündel fiel im Log „PROHIBITED PROMISE BUG“ für
  `onAccessCheck` auf. Etherpad ruft diesen Hook synchron auf und wertet nur ein direktes
  `false` aus; unser Hook war `async`, sein Promise wurde übergangen. Etherpads Trennung
  ist nur eine Nachricht an den Client. Nachgestellt mit einem Client, der sie ignoriert:
  Nach dem Sperren lieferte der Server noch den Verlauf des Pads, nach dem Löschen legte
  eine Verlaufsanfrage das Pad neu an (an den Grenzen für neue Pads vorbei). Jetzt prüft
  `handleMessage` jede Nachricht einer bestehenden Verbindung (Pad besteht, nicht
  gesperrt, nicht abgelaufen, nicht in Löschung) und trennt sonst die Verbindung;
  `onAccessCheck` ist synchron. Nachweis: Verbindung wird getrennt, kein Verlauf, Pad
  bleibt gelöscht; normales Bearbeiten und der Bearbeitungsverlauf funktionieren
  (Laborwerkzeug `docs/s5/labor/trennung-pruefen.cjs`).
  Zweite Meldung im selben Log, `ERR_ERL_PERMISSIVE_TRUST_PROXY`: Etherpad setzt
  `trust proxy = true`, Express nimmt dann den linken, vom Client fälschbaren Eintrag aus
  `X-Forwarded-For`. Hinter Caddy (setzt den Header neu) war das nicht ausnutzbar; das
  Plugin setzt jetzt `trust proxy = 1`, es zählt nur Caddys Eintrag. Lokal gemessen mit
  wechselndem gefälschten linken Eintrag: vorher 70 von 70 Aufrufen durch, jetzt 60 und
  danach 429 wie vorgesehen. Beide Meldungen sind aus dem Log verschwunden. Bündel mit
  Plugin 0.2.1 reproduzierbar (SHA256 `a21cb435…`).

## Stand der Pakete

- **P1 Mail-Grundlage: umgesetzt und auf dem Testserver nachgewiesen** (Testbuild v0.4).
  Postfix 3.10.13 und Dovecot 2.4.1 aus Debian mit vollständig eigener Konfiguration;
  Ports 25, 465 und 993 offen, 143, 110, 995 und 587 nicht. Auf 25 nimmt Postfix
  Inhalte nur nach STARTTLS an (ohne: `530 5.7.0 Must issue a STARTTLS command first`);
  465 und 993 mit TLS ab Verbindungsbeginn, gültiges Let's-Encrypt-Zertifikat über den
  Zertifikatsadapter. Ausgehend: Weil Postfix mit `dane` bei Zielen ohne TLSA auf `may`
  zurückfällt (Klartext erlaubt), bestimmt der Maildienst die Stufe je Domain:
  `dane-only` bei gesicherten MX- und TLSA-Einträgen, `secure` mit den MX-Mustern bei
  MTA-STS `enforce`, sonst `encrypt`; DNS-Fehler ergeben eine vorübergehende Verzögerung,
  nie eine schwächere Stufe. Echte Ziele: posteo.de, gmx.net, web.de, mailbox.org →
  DANE; gmail.com, outlook.com → MTA-STS; t-online.de → nur verschlüsselt.
  `smtp_address_preference = ipv4` (V-S8-1). Queue: Nachrichten bis 25 MiB, 20 Empfänger,
  Lebensdauer 48 h. Selbsttest prüft Dienste, TLS auf allen drei Ports, geschlossene
  Altports und die TLS-Richtlinie. Offen für P4: Queuebudget 512 MiB und die Sperre bis
  zum Port-25-Nachweis (erst mit Domains und Postfächern aus P2 wirksam).
- **P2 Domains, Aliase, Postfächer, Mailoberfläche: umgesetzt und auf dem Testserver
  nachgewiesen** (Testbuild v0.6). Mailbestand des Maildienstes in SQLite (Domains mit
  TXT-Nachweis und DKIM-Schlüssel RSA 2048, Aliase mit Herkunft und Summen, Postfächer
  mit nie wiederverwendeter ID). Postfix fragt Domains, Aliase, Postfächer und die
  Annahme auf Port 25 über Socketmaps des Maildienstes ab; Antworten kommen aus einer
  Momentaufnahme im Speicher, nie direkt aus SQLite. Gesperrte Aliase zeigen auf eine
  Verwerfadresse, deren Domain `transport_maps` an `discard:` gibt: verworfen wird nur
  dieser Empfänger. Ohne bestandene DNS-Prüfung oder ohne Port-25-Nachweis antwortet
  Port 25 mit `450 4.7.1`; abgeschaltete Annahme `550 5.1.1` außer für postmaster@ und
  abuse@; mail.HAUPTDOMAIN nimmt von außen nichts an (Prüfadresse folgt in P4).
  Dovecot liest Prüfwerte (ARGON2ID, im Maildienst erzeugt, 64 MiB/3 Durchläufe, seriell)
  und Postfächer aus getrennten Dateien, damit ein Postfach ohne Zugangsdaten nie mit
  leerem Passwort in der passdb steht. DNS-Prüfung je Domain alle 6 h und per Knopf: MX,
  SPF (direkt erlaubt, `-all`; `~all` als Hinweis), DKIM (Schlüssel muss passen), DMARC
  (`p=reject`, `quarantine` als Hinweis); vorübergehende DNS-Fehler ändern den
  Annahmestatus nicht. Root-Arbeiten (Belegung, Löschen, Sitzungen beenden) erledigt der
  Broker ohne Capabilities über kurze Prozesse unter `fw-vmail` bzw. `postfix`
  (systemd-run); `doveadm -S` gibt es in Dovecot 2.4 nicht mehr. Nachweis auf dem
  Server: Tabellenabfragen mit `postmap -q`, Anmeldung mit erzeugtem Passwort
  (`doveadm auth test`), lokale Zustellung an eigenes Postfach, Catchall, postmaster@ und
  gesperrten Alias (verworfen), Zugang neu (Submission-Verbindung beendet), Entfernen
  (Verzeichnis gelöscht, Alias wieder im Sammelpostfach); Selbsttest 0 Probleme.
  Autoconfig für Thunderbird folgt als P2b (siehe unten).
- **P3 Milter: umgesetzt und auf dem Testserver nachgewiesen** (Testbuild v0.7).
  Zwei Milter im Maildienst (`go-milter`, Sockets im Postfix-Chroot
  `/var/spool/postfix/fw-milter`, Zugriff nur UID `postfix`/root über `SO_PEERCRED`,
  `milter_default_action = tempfail`). Versand (Submission): angemeldetes Postfach aus
  `{auth_authen}`, MAIL FROM und From müssen dieselbe einzelne Adresse sein; Postfach
  mit eigenem Alias nur als dieser Alias; Sammelpostfach als jeder freie, nicht
  gesperrte Alias aktiver Domains (auch postmaster@/abuse@), unbekannte Adressen
  entstehen beim Versand als Alias (Herkunft „versand“, 20 je Domain und Tag);
  Absenderkorrektur nur für den Standardabsender bei eindeutiger, gültiger Zuordnung
  über In-Reply-To bzw. letzten References-Eintrag (ChangeFrom und From-Kopfzeile);
  Sender- und fremde DKIM-Signature-Zeilen entfernt; DKIM (relaxed/relaxed) nach der
  Korrektur; Versandgrenze je Kalendertag (451 bei MAIL FROM); ohne
  Port-25-Nachweis 451 für fremde Empfänger. Submission-cleanup entfernt alle
  Received-Zeilen und X-Originating-IP/X-Forwarded-For/X-Real-IP/X-Client-IP.
  Empfang (Port 25): Spamhaus ZEN (nur 127.0.0.2–11 als Treffer, Fehlerantworten
  gezählt), SPF (`blitiri.com.ar/go/spf`), DKIM-Prüfung als Datenstrom, DMARC mit
  organisatorischer Domain (`publicsuffix`) und Ablehnung bei p=reject (sp für
  Subdomains), eigene Authentication-Results-Zeile, fremde mit eigener authserv-id
  entfernt; Catchall-Adressen werden mit der angenommenen Mail zum Alias (Tagesgrenze
  451 bei RCPT); Zuordnung Message-ID → Alias als HMAC-Prüfwert für 90 Tage;
  dauerhaft nur Summenzähler je Prüfart; stündliche Bereinigung.
  Nachweis auf dem Server: Submission eigener Alias angenommen, fremder Alias 553,
  From-Abweichung 550, fremder Empfänger ohne Port-25-Nachweis 451; zugestellte Mail
  ohne Sender/X-Originating-IP/Submission-Received, DKIM-Signatur gültig. Eingang
  über Port 25 (Domain im Labor vorübergehend aktiv geschaltet, danach durch
  DNS-Prüfung zurückgesetzt): DMARC-Fehlschlag mit echtem p=reject-Eintrag 550,
  Catchall-Alias angelegt, gefälschte eigene Authentication-Results entfernt;
  Antwort des Sammelpostfachs als Standardabsender auf diese Mail mit korrigiertem
  Umschlag- und From-Absender und gültiger DKIM-Signatur. `go-milter` meldet als
  Server Protokollversion 2; Postfix nimmt ChangeFrom trotzdem an (nachgewiesen).
  Selbsttest 0 Probleme.
- **P4 Nachweise, Zähler, Grenzen: umgesetzt und auf dem Testserver nachgewiesen**
  (Testbuilds v0.8 und v0.9), außer dem eingehenden Port-25-Nachweis, der eine Mail aus
  einem fremden Postfach braucht (Aufgabe an den Herausgeber).
  Port 25 ausgehend: Verbindungstests ohne Mailversand zu den MX von posteo.de, gmx.net
  und mailbox.org im Maildienst, kurz nach dem Start, täglich und per Knopf; über IPv4
  mindestens zwei Begrüßungen, IPv6 nur angezeigt. Eingehend: Knopf „Eingehende
  Erreichbarkeit prüfen“ erzeugt eine zufällige, 30 Minuten gültige Prüfadresse unter
  mail.HAUPTDOMAIN; nur sie nimmt mail.HAUPTDOMAIN von außen an, der Inhalt geht in den
  Discard-Transport, der Empfangs-Milter hält nur das Ergebnis fest und nur für eine
  öffentliche, fremde Gegenstelle (nicht vom Server selbst, nicht aus privaten Netzen);
  die Adresse ist danach verbraucht. Ein einmal erbrachter Nachweis bleibt bestehen;
  spätere gescheiterte Prüfungen erscheinen als Hinweis. Zählung: Die
  Protokollauswertung verdichtet `status=sent` von `postfix/lmtp` (angenommen, Alias aus
  `orig_to` bzw. `to`) und `postfix/lmtp`/`postfix/smtp` (versendet, einmal je
  Nachricht über die Queue-ID aus `postfix/qmgr`) im RAM zu Summen je Adresse und
  übergibt sie alle 30 Sekunden in Stücken unter 8 KiB an den Maildienst (Operation
  `zustellungen`, nur `fw-protokoll`), der nur Summen bekannter Aliase speichert.
  Benachrichtigungen: Der Broker stellt über den Maildienst (Operation
  `benachrichtigung.zustellen`, nur root) per LMTP an einen eigenen Dovecot-Socket ins
  Sammelpostfach zu, ohne Postfix und damit auch ohne Port-25-Nachweis; Absender
  `benachrichtigung@mail.HAUPTDOMAIN`, `Auto-Submitted: auto-generated`. Grenzen: neue
  Ereignisse `MAIL_ALIASGRENZE` (20 je Tag oder 1.000 insgesamt, beim RCPT bzw. MAIL
  FROM), `MAIL_VERSANDGRENZE`, `MAIL_KONTINGENT` (stündlich, über 90 Prozent) und
  `MAIL_WARTESCHLANGE` (alle 2 Minuten gemessen; ab 512 MiB lehnen beide Milter bei
  MAIL FROM mit 452 ab). PTR-Hinweis stand schon in der DNS-Prüfung (P2).
  Nachweis auf dem Server: ausgehend 3 von 3 Prüfzielen über IPv4; Prüfadresse von
  Postfix angenommen und verworfen, lokale Mail an sie ohne Nachweis, andere interne
  Adressen weiter 550; Benachrichtigung mit zwei offenen Ereignissen im
  Sammelpostfach; Zählung aus echten Postfix-Zeilen (eigene Mail: 1 angenommen,
  1 versendet).
- **P5 Testadressen-Blöcke: umgesetzt und auf dem Testserver nachgewiesen** (Testbuilds
  v0.10 und v0.11; Domain dafür im Labor vorübergehend aktiv geschaltet und danach
  zurückgesetzt). Druckbild der Zugangsliste im Browser prüft der Herausgeber mit P7.
  Neue Tabelle `testblock` (Name, Domain, Ablaufdatum als letzter gültiger Tag, Beginn
  der Sperre um 00:00 Uhr Europe/Berlin des Folgetags, Kontingent, Versandgrenze,
  Anzahl, Löschzeitpunkt) und `alias.block_id`. Anlage in einer Transaktion auf einer
  aktiven Domain: 1 bis 50 Adressen (Herkunft `test`, zählen zur Grenze von 1.000,
  nicht zur Tagesgrenze), Postfächer der Art `test`, Passphrasen aus fünf Wörtern,
  gespeichert nur der ARGON2ID-Prüfwert; Plattenplan wie bei Kontingentänderungen,
  bei Überschreitung mit der größten passenden Anzahl. Ab Beginn der Sperre beantwortet
  die Sicht die Adressen sekundengenau wie gesperrte Aliase, die Postfächer fehlen in
  `virtual_mailbox_maps`, der Versand-Milter lehnt ab, und die Zugangsdatei enthält sie
  ab dem nächsten Laden nicht mehr. Der Maildienst löscht abgelaufene Blöcke im
  Minutentakt (Sitzungen beenden, Postfachverzeichnisse über den Broker, Zeilen samt
  Versandzählern, Summen der Aliase); scheitert ein Verzeichnis, bleibt das Postfach
  für den nächsten Lauf. „Sofort löschen“ sperrt sofort und löscht im Hintergrund;
  Löschläufe sind nacheinander, damit kein Ereignis doppelt entsteht. Danach bleiben die Adressen als gesperrte Aliase, bis
  „Gesperrte Aliase endgültig entfernen“ sie samt Block entfernt. Einzelaktionen an
  Testadressen (Zugang, Kontingent, Entfernen, Sperren, Löschen) lehnt der Maildienst
  ab. Oberfläche: Formular auf der Seite einer aktiven Domain, einmalige Zugangsliste
  als kopierbarer Textblock ohne Einrückung mit Druck-Stylesheet (ein Abschnitt je
  Adresse, `Cache-Control: no-store`; P7: auf Wunsch des Herausgebers statt Zetteln), Block als eine Zeile in Postfach- und Aliasübersicht,
  Detailseite mit Ablauf ändern, Zugangsdaten neu erzeugen, sofort löschen (nennt die
  Zahl der Mails) und Aliase entfernen; die drei letzten verlangen eine frische
  Bestätigung. Ereignisse `MAIL_TESTBLOCK_ANGELEGT`, `_ABGELAUFEN`, `_GELOESCHT`
  (Hinweis, ohne Adressen, ohne Mail).
  Nachweis auf dem Server: Anlage von 2 Adressen in 1,1 s, von 50 in 16,5 s (ARGON2ID
  nacheinander, MemoryMax 192 MiB lässt keine Parallelität zu; Grenze der Oberfläche
  27 s); Anmeldung mit Passphrase bei Dovecot, Versand über Submission und Zustellung
  an die zweite Adresse, Blockzeile mit Summen; sofort löschen antwortet sofort,
  Anmeldung danach abgelehnt und Adresse verworfen, Verzeichnisse nach 1,6 s (50: 18,5 s)
  gelöscht; nach „Aliase entfernen“ wieder Catchall; Ereignisse ohne Adressen;
  Selbsttest 0 Probleme.
- **P6 Betrieb: umgesetzt und auf dem Testserver nachgewiesen** (Testbuild v0.12).
  Sicherungsadapter `mail` (Schema 1): `mail.db` als konsistente SQLite-Kopie ohne
  Port-25-Nachweis, Prüfadressen, Versandzähler und abgelaufene Zuordnungen,
  `postfaecher.tar` (Dovecot währenddessen angehalten; nur Verzeichnisse und reguläre
  Dateien unter `<Postfach-ID>/`), `stand.json` mit Zeitpunkt und Hauptdomain. Die
  Prüfung lehnt fremde Hauptdomain, absolute Pfade, `..` und Links ab. Die
  Wiederherstellung entpackt neben das alte Verzeichnis, setzt den Besitz, hält
  Maildienst und Dovecot an, ersetzt Datenbank und Postfächer und startet beide.
  Blöcke, die seit der Sicherung abgelaufen sind, kommen ohne Postfächer und mit
  gesperrten Adressen zurück. Danach gilt ein Prüfzustand: keine Annahme von außen
  (450) und kein Versand (451), bis der Verwalter in der Mailoberfläche mit frischer
  Bestätigung freigibt; der Selbsttest weist darauf hin. Kleine Sicherungen enthalten
  Mail, sobald der Mailserver eingerichtet ist; über 256 MiB scheitert die kleine
  Sicherung mit `SICHERUNG_ZU_GROSS` (siehe V-S8-2).
  Plattenstufen: Ab D3 lehnen beide Milter neue Mail mit 452 ab („Speicherplatz“), ab D4
  hält der Broker Postfix, Dovecot und den Maildienst an und startet sie beim Verlassen
  von D4 wieder; absichtlich angehaltene Dienste zählen nicht als Ausfall. Die
  Dienstüberwachung kennt `postfix`, `dovecot` und `maild`.
  Selbsttest: Bestand (Domains, Postfächer, Blöcke), DNS-Prüfung je Domain mit Alter,
  Port-25-Nachweis, Prüfzustand. Lückenabgleich: Go-Abhängigkeiten des Mailteils sind
  über die SBOM erfasst; Debian-Pakete bleiben nach SPEC.md ausgenommen.
  Nachweis auf dem Server: kleine Sicherung mit Mail (1,1 MB, Komponenten betrieb,
  etherpad, vpn, dns, mail, nextcloud; Kopie ohne Port-25-Nachweis und Versandzähler);
  Wiederherstellung über `familienwoelkchen restore` mit allen Komponenten: Postfix,
  Dovecot und Maildienst danach aktiv, Besitz `fw-vmail`/`fw-maild` mit 0700, altes
  Postfachverzeichnis ersetzt, Prüfzustand gesetzt, Selbsttest-Hinweis, Ereignis
  `SICHERUNG_WIEDERHERGESTELLT`, Freigabe hebt den Prüfzustand auf. Angehaltenes
  Dovecot meldet `DIENST_AUSGEFALLEN` (dovecot) und wird nach dem Start als behoben
  markiert. Die Sicherungsseite nennt Mail unter den enthaltenen Komponenten (ab v0.13).
- **P2b Autoconfig: umgesetzt, Nachweis auf dem Testserver folgt** (Testbuild v0.13;
  Thunderbird-Abnahme mit P7). Statische Datei `config-v1.1.xml` (IMAP 993 und SMTP 465
  mit SSL/TLS, normales Passwort, Anmeldename `%EMAILADDRESS%`), gleich für alle
  Adressen, vom Installer aus der Hauptdomain erzeugt; Caddy liefert sie unter
  `https://HAUPTDOMAIN/.well-known/autoconfig/mail/config-v1.1.xml` und für weitere
  Domains unter `https://autoconfig.DOMAIN/mail/config-v1.1.xml`, sonst 404; keine
  Access-Logs, der Parameter `emailaddress` wird nicht ausgewertet. Die DNS-Prüfung
  weiterer Domains enthält den optionalen Eintrag `autoconfig.DOMAIN` (CNAME auf
  mail.HAUPTDOMAIN, ersatzweise A/AAAA): bestanden nur, wenn alle A- und AAAA-Adressen
  diesem Server gehören, sonst „falsch“ (kein Zertifikat möglich); er entscheidet nicht
  über die Annahme, ein vorübergehender DNS-Fehler lässt den letzten Stand stehen. Der
  Maildienst meldet nach jeder Änderung die Domains mit Nachweis, bestandenen
  Pflichteinträgen und bestätigtem Autoconfig-Namen über `mail.autoconfig` an den
  Broker (nur bei Änderung, einmal nach dem Start). Der Broker hat kein Netz; er prüft
  die Liste formal (gespeicherte ASCII-Form, nur `[a-z0-9.-]`, nicht die Hauptdomain,
  kein Zusammenfall mit festen Hosts, höchstens 100), schreibt die Hostliste, die das
  Caddyfile importiert, und lädt Caddy nur bei Änderung neu; erst dann bestellt Caddy
  das Zertifikat über TLS-ALPN-01. Manuelle Anleitung in README („E-Mail im
  Mailprogramm einrichten“) und auf der Seite jedes Postfachs.
- **DNS-Prüfung erklärt das Host-Feld** (Testbuild v0.14; Befund auf dem Testserver:
  DKIM und DMARC standen beim Registrar mit vollständigem Namen im Feld „Host“, die
  Domain also doppelt). Jeder Eintrag nennt den Wert für das Feld „Host“ (ohne Domain,
  „@“ für die Domain selbst) und daneben den vollständigen Namen. Fehlt ein Eintrag,
  sucht die Prüfung ihn zusätzlich unter NAME.DOMAIN.DOMAIN und sagt bei einem Treffer,
  was ins Feld „Host“ gehört; diese Zusatzabfrage ändert keinen Zustand.
- **Sammelpostfach im Mailprogramm** (Testbuild v0.15; Befund mit Thunderbird: Das Konto
  übernimmt die Anmeldeadresse sammelpostfach@mail.HAUPTDOMAIN als Absender, die nach
  SPEC.md 15.3 nie zulässig ist). Der Versand-Milter erklärt diesen Fall jetzt
  („im Mailprogramm als E-Mail-Adresse den Standardabsender eintragen“) und ebenso einen
  Alias mit eigenem Postfach; die Seite des Sammelpostfachs nennt die Absenderadresse
  und den Schritt in Thunderbird.
- **P6b Reputationsprüfung (A26, SPEC.md 16.3): umgesetzt** (Testbuild v0.16; Anlass:
  darc.de lehnte Mails ab, weil die Server-IP bei Barracuda steht). Entscheidung des
  Herausgebers: Spamhaus bleibt draußen (der Testserver bekommt auch über den eigenen
  unbound nur `127.255.255.254`). Täglicher Auftrag `reputation` zwischen 05:00 und
  05:30 Uhr (fester zufälliger Zeitpunkt je Tag, wie der Lückenabgleich), auch „jetzt
  prüfen“ in der Übersicht. Quellen: Barracuda, SpamCop, PSBL, UCEPROTECT Stufe 1; nur
  IPv4. Je Liste zuerst der Kontrolleintrag 127.0.0.2: ohne Treffer „unbekannt“
  (abfrage_abgelehnt); Werte außerhalb 127.0.0.2–254 und NODATA „unbekannt“
  (antwort_unerwartet), Resolverfehler „unbekannt“ (resolver_fehler); nur NXDOMAIN
  heißt „nicht gelistet“. Tabellen `reputation_result` (Stand mit „seit“) und
  `reputation_change` (Wechsel, 90 Tage). Ereignisse `REPUTATION_GELISTET` je Liste
  (neue Benachrichtigungsart „reputation“, abschaltbar) und
  `REPUTATION_PRUEFUNG_FEHLER`, wenn keine Liste antwortet. Übersicht und Selbsttest
  zeigen den Stand, bei Einträgen je Liste den Link zur Austragung. README-Abschnitt
  „Reputation“.
- **P7 Abnahme: weitgehend abgeschlossen** (Stand 5. Dezember 2026, Testbuilds v0.13 bis v0.19).
  Nachgewiesen durch den Herausgeber: Hauptdomain aktiv (MX, SPF, DKIM, DMARC), Port 25
  ein- und ausgehend; Thunderbird richtet ein Alias-Postfach allein aus Adresse und
  Passwort ein (Autoconfig der Hauptdomain); Mail von Posteo angenommen, Antwort aus
  Thunderbird bei Posteo mit `spf=pass`, `dkim=pass` (2048 Bit), `dmarc=pass` (p=reject)
  über TLS 1.3 und ohne Client-Adresse in den Kopfzeilen; Sammelpostfach mit
  Standardabsender, Antwort auf eine Mail an einen anderen Alias kommt mit dessen
  Adresse an (Absenderkorrektur). Befunde: Registrar hängt die Domain an das Host-Feld
  an (DNS-Prüfung erklärt das jetzt); Thunderbird übernimmt beim Sammelpostfach die
  Anmeldeadresse als Absender (Meldung und Anleitung ergänzt); Server-IP bei Barracuda
  gelistet (Austragung beantragt; P6b meldet das jetzt selbst).
  Vom Herausgeber bestätigt (5. Dezember): Zugangsliste als kopierbarer Text,
  Testadressen-Blöcke, weitere Domain mit `autoconfig`-Namen (T38).
  Serverseitige Proben (Client ist die öffentliche Server-IP, nicht `mynetworks`,
  IPv4 und IPv6): kein Relay, auch nicht über `%`, `!`, Quellrouting, Anführungszeichen
  oder Adressliteral (554); ohne STARTTLS 530; interne Adressen 550; fremde Domain mit
  `p=reject` gefälscht 550 (DMARC). Submission: ohne Anmeldung 530, falsches Passwort
  535, fremder oder neuer Envelope-Absender 553, From abweichend vom Envelope 550.
  TLS 1.0/1.1 auf 25, 465 und 993 abgelehnt, 1.2/1.3 angenommen; 143, 587, 110 zu.
  Ausgehende TLS-Richtlinie: posteo.de `dane-only`, gmail.com `secure` (MTA-STS),
  t-online.de verschlüsselt; Domain mit kaputtem DNSSEC bleibt mit vorübergehendem
  Fehler in der Warteschlange, nicht existierende Domain ergibt sofort einen Rückläufer
  an den eigenen Absender. Gemischte Empfänger (gültiger Alias, zwei gesperrte
  Testadressen, Relay-Ziel, interne Adresse): einzeln beantwortet, genau eine Zustellung
  ins Sammelpostfach, gesperrte still verworfen, kein Rückläufer. IMAP-APPEND auf ein
  volles Postfach: `NO [OVERQUOTA] Das Postfach ist voll`.
  **Befund Kontingent (behoben in v0.18):** Postfix nahm Mails an ein volles Postfach
  mit 250 an; erst LMTP lehnte ab, der Server erzeugte Rückläufer (bei gefälschten
  Absendern Backscatter, sonst still verworfen). Jetzt fragt Postfix (Port 25 und
  Submission) per `check_policy_service` den Maildienst; der löst die Adresse auf das
  Zielpostfach auf und fragt Dovecots `quota-status` mit Anmeldename und SIZE. Auf dem
  Server nachgewiesen: volles Postfach 452 4.2.2 beim RCPT, andere Empfänger derselben
  Sitzung unberührt, angekündigte Mail über Kontingent plus Reserve ebenfalls 452.
  Grenze: `quota_storage_grace = 10M` (Dovecot-Standard, jetzt ausdrücklich) lässt die
  letzte Mail das Kontingent um bis zu 10 MB überschreiten; ohne SIZE-Angabe lehnt erst
  LMTP eine größere Mail ab.
  **Befund Warteschlange (behoben in v0.19):** SPEC.md 18 verlangt die Queue im Status,
  angezeigt wurde sie nirgends. Die Mailübersicht nennt jetzt Zahl und Größe der
  wartenden Mails (Messung alle 2 Minuten).
  90-Tage-Ablauf der Absenderzuordnung: Unit-Test mit verschobener Uhr
  (`TestZuordnungNeunzigTage`: gültig bis 90 × 24 h, keine Verlängerung durch erneute
  Zustellung, Bereinigung).
  Barracuda hat die Server-IP nach dem Antrag ausgetragen; der tägliche Lauf um 05:00
  Uhr hat das selbst erkannt und das Ereignis `REPUTATION_GELISTET` als behoben
  geschlossen (P6b im Betrieb bestätigt).
  Offen (bewusst): Queuebudget 512 MiB nur im Unit-Test
  (nicht auf dem Server gefüllt); ausgehender TLS-Fehler bei einem Ziel ohne STARTTLS
  nicht live geprüft (kein solches Ziel verfügbar; Stufe `encrypt` stellt dann zurück).

## Vorschläge (brauchen Zustimmung)

- **V-S8-1 Port-25-Nachweis bei IPv6 (SPEC.md 9.2, 15.1, 15.5).**
  **A** Ausgehender Versand bevorzugt IPv4 (Postfix `smtp_address_preference = ipv4`; IPv6
  nur, wenn ein Ziel kein IPv4 hat). Zwingend ist dann der Nachweis über IPv4 mit zwei
  Prüfzielen; das Ergebnis über IPv6 wird nur angezeigt und hält Mail nicht an. Eingehend
  bleiben IPv4 und IPv6 aktiv. Bewährte Praxis, weil große Empfänger an IPv6-Absender
  strengere Anforderungen stellen.
  **B** Weitere Prüfziele mit IPv6 aufnehmen, damit zwei unabhängige Ziele je Familie
  bestehen; dafür ist ein zusätzlicher Außenkontakt nach SPEC.md 8.3 festzulegen.
  **C** Über IPv6 genügt ein Prüfziel, sofern höchstens eines der Ziele IPv6 hat.
  **Empfehlung: A.** In jedem Fall unterscheidet die Hilfe „Ziel ohne IPv6“ von „Verbindung
  gescheitert“. **Entschieden am 4. Dezember 2026: A**; in SPEC.md 9.2 und 15.5
  eingetragen, Vorprüfung und Installer angepasst (IPv6 nur Anzeige). Postfix erhält
  `smtp_address_preference = ipv4` mit P1.

- **V-S8-2 Mail in kleinen Sicherungen (SPEC.md 17.3).** Postfächer wachsen schnell
  über 256 MiB; dann scheitert jede kleine Sicherung, auch die der übrigen Dienste.
  **A** Mail ist wie Nextcloud einzeln abwählbar (Standard „aufnehmen“); abgewählt steht
  sie im Manifest als ausgeschlossen, und die Oberfläche zeigt das beim Erstellen.
  **B** Mail bleibt immer enthalten; ist sie zu groß, bleibt nur der Direktstream.
  **C** Kleine Sicherungen enthalten nur die Maildatenbank (Domains, Aliase, Zugänge),
  nie die Postfächer; als unvollständige Mailsicherung gekennzeichnet.
  **Empfehlung: A** (gleiche Bedienung wie Nextcloud, keine stille Teilsicherung).
  **Entschieden: A** (Herausgeber folgt der Empfehlung). Umgesetzt: Einstellung
  `sicherung.mail` (Standard „an“), Broker `sicherung.auswahl` nimmt `nextcloud` und
  `mail` je optional, Sicherungsseite mit beiden Auswahlen; abgewählt steht Mail mit
  eigenem Ausschlusstext im Manifest und auf der Seite.

## Offene Punkte

1. Anmeldung an Admin-, Mail- und VPN-Oberfläche im Browser durch den Herausgeber
   bestätigen (B-S8-5).
2. DNSSEC der Testdomain nach Aktivierung beim Registrar nachprüfen.
3. P7 ist bis auf die bewusst offenen Punkte oben abgeschlossen; Abnahme durch den
   Herausgeber: Warteschlangenzeile in der Mailübersicht ansehen.
4. Entschieden (Herausgeber folgt der Empfehlung): Ab D3 lehnen die Milter neue Mail
   und Versand ab; IMAP bleibt bis D4 nutzbar. Verschieben ist in Maildir ein
   Umbenennen ohne Zuwachs, Löschen (in vielen Programmen „in den Papierkorb
   verschieben“) muss möglich bleiben, damit Nutzer Platz schaffen können, und das
   Postfachkontingent begrenzt jeden Zuwachs. SPEC.md 19.2 (Zeile D3) ist angepasst.
