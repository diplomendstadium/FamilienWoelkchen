# S8 – Mailserver: Arbeitsplan

Stand: 4. Dezember 2026. Status: **begonnen.** Grundlage: SPEC.md 22.2 (S8), gelesen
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

## Teilpakete

Reihenfolge nach Abhängigkeit. P1 bis P6 entstehen im lokalen Labor mit lokalen
Mailgegenstellen; P7 braucht die Cloud-Ressourcen aus
[server-und-dns.md](server-und-dns.md).

| Paket | Inhalt | SPEC.md |
|---|---|---|
| P1 Mail-Grundlage | Postfix und Dovecot aus Debian unter eigenen Diensten und Konten, Ports 25/465/993, Zertifikatsadapter von Caddy, TLS-Richtlinie (DANE über unbound, MTA-STS, sonst verschlüsselt ohne Prüfung, nie Klartext), Queuegrenzen und Backoff bis 48 h, Logs ohne Adressen | 6, 8.2, 15.5 |
| P2 Mail-Datenbestand und Mailoberfläche | Domains mit TXT-Nachweis und DNS-Status, Hauptdomain automatisch, Aliase und Catchall, Sammel- und Alias-Postfächer, Zugangsdaten (32 Zeichen, ARGON2ID), Kontingente, Versandgrenzen, Übersichten, Autoconfig | 15.1, 15.2, 15.4 |
| P3 Milter | Absenderregeln, Absenderkorrektur mit 90-Tage-Zuordnung, DKIM-Signatur nach Korrektur, Entfernen von Trace-Headern, SPF/DKIM/DMARC eingehend, Spamhaus ZEN, gesperrte Aliase je Empfänger verwerfen | 15.1, 15.3, 15.6 |
| P4 Nachweise, Zähler, Grenzen | Port-25-Nachweis mit Prüfadresse, Zählung aus den Zustellzeilen, Alias-, Versand- und Kontingentgrenzen, Benachrichtigungen lokal zustellen, PTR-Hinweis | 9.2, 15.1, 15.4, 16.4 |
| P5 Testadressen-Blöcke | Anlage, druckbare Liste, Ablauf und Löschung | 15.7 |
| P6 Betrieb | Sicherungs- und Wiederherstellungsadapter, Plattenstufen, Selbsttest, Updateadapter, Lückenabgleich | 16, 17, 19 |
| P7 Cloud-Abnahme | Hetzner- und Netcup-VM, Posteo als Gegenstelle, Thunderbird ESR, keine Spoof-/Relay-Wege, 90-Tage-Ablauf, gemischte Empfänger, Kontingent-/Queue-/TLS-Fehler | 22.2, 23 |

## Offene Fragen an den Herausgeber

1. **Domains:** Welche Netcup-Domains sind `TESTDOMAIN` und `ZWEITDOMAIN`? Beide ohne
   genutzte Postfächer.
2. **Zweiter Anbieter:** Netcup-VPS als R2 (empfohlen) oder ein anderer?
3. **Zugang:** Option A (du führst die Befehle aus) oder B (mein SSH-Schlüssel auf den
   Test-VMs), siehe [server-und-dns.md](server-und-dns.md), Abschnitt 10.
4. **Hetzner Port 25:** Hat dein Konto die Freigabe bereits?
