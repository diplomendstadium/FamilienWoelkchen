# Stufenbericht S8 – Mailserver

Stand: 5. Dezember 2026. Status: **umgesetzt und auf dem Hetzner-Testserver mit
Testbuilds v0.4 bis v0.19 nachgewiesen; wartet auf die Abnahme durch den Herausgeber.**
Keine Freigabe. Einzelheiten, Belege und alle Befunde stehen im Arbeitsplan
[plan.md](plan.md); dieser Bericht fasst zusammen.

## Entscheidungen des Herausgebers in dieser Stufe

- **V-S7-1 bis V-S7-4** wie vorgeschlagen beziehungsweise Option B (4. Dezember 2026).
- **V-S8-1 A:** Ausgehender Versand bevorzugt IPv4; der Port-25-Nachweis ist über IPv4
  mit zwei Prüfzielen Pflicht, IPv6 wird nur angezeigt (SPEC.md 9.2, 15.5).
- **V-S8-2 A:** Mail ist in kleinen Sicherungen wie Nextcloud einzeln abwählbar
  (SPEC.md 17.3).
- **Plattenstufe D3:** neue Mail und Versand werden abgelehnt, IMAP bleibt bis D4
  nutzbar, damit Nutzer Platz schaffen können (SPEC.md 19.2).
- **Spamhaus** bleibt in der Reputationsprüfung draußen; **DOCX-Export** in Etherpad
  gesperrt (nicht aktualisierbare Abhängigkeiten).
- **Zugangsliste** der Testadressen-Blöcke als kopierbarer Klartext ohne Einrückungen.

## Erreichter Umfang

| Paket | Umsetzung | SPEC.md |
|---|---|---|
| P1 Mail-Grundlage | Postfix und Dovecot aus Debian, Ports 25/465/993, Zertifikate von Caddy, TLS-Richtlinie (DANE über unbound, MTA-STS, sonst verschlüsselt ohne Prüfung, nie Klartext), Queuegrenzen, Backoff bis 48 h, Logs ohne Adressen | 6, 8.2, 15.5 |
| P2 Datenbestand und Mailoberfläche | Domains mit TXT-Nachweis und DNS-Status (Host-Feld erklärt), Hauptdomain automatisch, Aliase und Catchall, Sammel- und Alias-Postfächer, Zugangsdaten (32 Zeichen, ARGON2ID), Kontingente, Versandgrenzen, Autoconfig für alle Domains | 15.1, 15.2, 15.4 |
| P3 Milter | Absenderregeln, Absenderkorrektur mit 90-Tage-Zuordnung, DKIM nach der Korrektur, Trace-Header entfernt, SPF/DKIM/DMARC eingehend, gesperrte Aliase je Empfänger still verworfen | 15.1, 15.3, 15.6 |
| P4 Nachweise, Zähler, Grenzen | Port-25-Nachweis, Zählung aus Zustellzeilen, Alias-, Versand- und Kontingentgrenzen; volles Postfach schon beim RCPT vorübergehend abgelehnt (Policy-Dienst vor Dovecots quota-status), Warteschlange in der Übersicht | 9.2, 15.1, 15.4, 16.4 |
| P5 Testadressen-Blöcke | Anlage, Zugangsliste als Text, Ablauf, Sperre und Löschung | 15.7 |
| P6 Betrieb | Sicherungsadapter (abwählbar), Plattenstufen, Selbsttest, Updateadapter, Lückenabgleich; Reputationsprüfung (Barracuda, SpamCop, PSBL, UCEPROTECT 1) | 16, 17, 19 |
| P7 Abnahme | Hetzner-Testserver, Posteo als Gegenstelle, Thunderbird; serverseitige Proben gegen Relay, Spoofing und schwaches TLS | 22.2, 23 |

## Testnachweise

- **Unit-Tests:** `tools/test` grün, darunter Policy-Protokoll und Kontingentauflösung,
  Postfix-/Dovecot-Vorlagen, 90-Tage-Ablauf der Absenderzuordnung mit verschobener
  Zeit, Warteschlangenanzeige, Sicherung mit und ohne Mail, Wiederherstellung mit
  abgelaufenen Testadressen.
- **Testserver (vom Herausgeber):** Hauptdomain mit MX, SPF, DKIM (2048 Bit), DMARC
  `p=reject`; Port 25 in beide Richtungen; Thunderbird richtet ein Postfach allein aus
  Adresse und Passwort ein; Antwort aus Thunderbird bei Posteo mit `spf=pass`,
  `dkim=pass`, `dmarc=pass` über TLS 1.3 und ohne Client-Adresse; Absenderkorrektur
  im Sammelpostfach; Testadressen-Blöcke und eine zweite Domain mit Autoconfig.
- **Testserver (serverseitige Proben, IPv4 und IPv6):** kein Relay (auch nicht über `%`,
  `!`, Quellrouting, Anführungszeichen, Adressliteral); ohne STARTTLS 530; interne
  Adressen 550; gefälschte `p=reject`-Domain 550. Submission ohne Anmeldung 530, falsches
  Passwort 535, fremder Envelope-Absender 553, abweichendes From 550. TLS 1.0/1.1 auf 25,
  465 und 993 abgelehnt; 143, 587 und 110 geschlossen. Ausgehend: posteo.de `dane-only`,
  gmail.com `secure` (MTA-STS), kaputtes DNSSEC bleibt in der Warteschlange. Gemischte
  Empfänger einzeln beantwortet, genau eine Zustellung, kein Rückläufer. Volles
  Postfach: 452 beim RCPT auf Port 25 und 465, IMAP-APPEND `[OVERQUOTA]`.

## Befunde (behoben)

B-S8-1 Port-25-Nachweis über IPv6 nicht erfüllbar (V-S8-1); B-S8-2 veraltete Texte des
Installers; B-S8-3 Selbsttest ohne Update- und Backupstatus; B-S8-4 timesyncd im
Fehlerzustand; B-S8-5 Anmeldung im Browser wegen `Origin: null` unmöglich
(`Referrer-Policy: same-origin`); B-S8-6 Update mit Firewalländerung nicht installierbar
(`update --netz-bestaetigen`); Etherpad-Plugin: Sperre wirkte nicht auf offene
Verbindungen, `trust proxy`; 16 npm-Lücken in Etherpad (13 angehoben, drei nicht
erreichbar); volles Postfach führte zu Annahme und anschließendem Rückläufer
(jetzt 452 beim RCPT); Warteschlange war im Adminbereich unsichtbar. Belege in
[plan.md](plan.md).

## Bewusst offen

- Das Warteschlangenbudget (512 MiB) ist nur in Unit-Tests geprüft; ein echter
  Überlauf würde den Testserver tagelang belasten.
- Ein ausgehender Server ohne STARTTLS ist auf dem Testserver nicht nachgestellt; die
  Richtlinie (`encrypt`, nie Klartext) ist in der Vorlage und im Test belegt.
- DNSSEC der Testdomain nach Aktivierung beim Registrar erneut prüfen.

## Abnahme durch den Herausgeber

Warteschlangenzeile in der Mailübersicht ansehen; Anmeldung an Admin-, Mail- und
VPN-Oberfläche im Browser bestätigen (B-S8-5).
