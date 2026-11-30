# Stufenbericht S0 – Machbarkeit und Freigabematrix

Stand: 30. November 2026. S0 ist abgeschlossen bis auf die offene Produktfrage F1
(Abschnitt 4). Die nächste Stufe S1 beginnt erst nach Zustimmung des Herausgebers
(SPEC.md 22.1).

## 1. Erreichter Umfang

| Teilpaket | Inhalt | Nachweis |
|---|---|---|
| A – Codebasis | Release-Schlüsselkonstante mit Konsistenzprüfung, Versionsparser (vX.Y ohne Ganzzahlobergrenze), Manifestformat, SSHSIG-Freigabeprüfer, Prüfer des Komponentenrahmens, `tools/release` mit getrennten Test- und Releasebuilds, Startskript | `tools/test`; Beschreibung in [docs/freigabeformat.md](../freigabeformat.md) |
| B – Komponenten, Versionen, Lizenzen, Bezugswege | Upstream-Versionen und Lizenzen, Gesamtlizenz je Programm, Etherpad-Lizenzinventar (604 Pakete), Komponentenrahmen mit Bezugsweg und Signaturschlüssel je Quelle; E-B1 bis E-B6 angenommen | [teilpaket-b.md](teilpaket-b.md), [DEPENDENCIES.md](../../DEPENDENCIES.md), [release/component-frame.json](../../release/component-frame.json) |
| C – Schnittstellennachweise und Ressourcen | alle kritischen Schnittstellen aus SPEC.md 22.2, RAM für 4 GB und 2 GB, hartes Plattenbudget; E-C1 bis E-C10 entschieden | [teilpaket-c.md](teilpaket-c.md), Laborskripte und Rohwerte in [labor/](labor/README.md) |

## 2. Testnachweise

| Nachweis (SPEC.md 22.2, Zeile S0) | Ergebnis |
|---|---|
| SSHSIG-Prüfung, Testbuild-Trennung, Komponentenrahmen, große vX.Y-Werte | bestanden (`tools/test`, Teilpaket A) |
| Upstream-Authentifizierung je Bezugsweg | Debian-Archivschlüssel, Caddy- und NodeSource-Schlüssel per Fingerprint, Nextcloud-Archiv per OpenPGP („Good signature“), App-Store-Wurzel per SHA-256; zusätzlich in der Labor-VM ausgeführt |
| Nextcloud-Erstanmeldung | ohne erzwungenen Passwortwechsel (E-C1 B); bis zur TOTP-Einrichtung sind WebDAV und OCS gesperrt (401) und Seiten leiten zur Einrichtung um |
| Nextcloud-Passwortspeicherung | argon2id; `auth.storeCryptedPassword=false` vor der ersten Anmeldung nötig, sonst bleiben Kopien in Tokens |
| getrennte Linkpasswortlänge | nativ: Konten 20, Links 12; 11 Zeichen abgelehnt, 12 angenommen |
| Nextcloud-Außenkontakte | Standard: nextcloud.com, apps.nextcloud.com, pushfeed.nextcloud.com, garm2.nextcloud.com, Linkvorschauen; gehärtet: 0 DNS-Abfragen, 0 Verbindungen |
| Föderation aus | ausgehend 403, eingehend 503, nichts gespeichert |
| Brute-Force ohne gespeicherte IP | mit Valkey nur im RAM, 0 Tabelleneinträge, Sperre 429 nach 10 Versuchen |
| TOTP-Rücksetzung | `twofactorauth:disable` + Token-Löschung; wirksam nach höchstens 21 s (Token-Cache) |
| DNS-Zähler ohne Querylogs | Sperre vor dem Cache, Cache-Erkennung über `IsCached`, NXDOMAIN des Upstreams nicht als Sperre gezählt, Zähler je Peer |
| Tor-DNS | nur über Tors DNSPort; bei gestopptem Tor SERVFAIL; 0 Pakete des Filters an Ziele außerhalb von 127.0.0.0/8 |
| Mail-Zustellstatus | Auswertung über journalds syslog-Weiterleitung im RAM; Mailfluss unabhängig vom Empfänger |
| Absenderkorrektur per Milter vor DKIM | 5 von 5 Fällen korrekt, DKIM unabhängig (dkimpy) gültig; Sender, fremde Signaturen und eigene Received-Zeile entfernt |
| Postfachpasswortverfahren unter Dovecot | ARGON2ID 64 ms je Anmeldung, RAM-Bedarf fest auf +64 MiB begrenzt |
| Sperrlisten-Nutzungsbedingungen und Codes | Spamhaus ZEN nach Fair Use Policy; Treffer 127.0.0.2–.11, Fehlercodes 127.255.255.252/254/255 |
| sechs Listen | 46,6 MB Download; im RAM 46–88 MiB als kompakte Tabelle (urlfilter-Engine: 319–380 MiB) |
| RAM 4 GB / 2 GB | Spitze 1378 MiB bzw. 1065 MiB belegt, ohne Swap und ohne OOM; vollständiges Profil auch auf 2 GB |
| hartes Plattenbudget | vorab belegtes Loop-Volume: 507 bei vollem Volume, Host unberührt; Trim-Falle nachgewiesen und umgangen |
| NTS | PTB, Netnod und Cloudflare authentisiert und synchronisiert |

Alle Laborergebnisse stammen aus einer lokalen VM (2 vCPU, nur IPv4, synthetische
Last). Gegenstellen außerhalb des Labors (fremde Mailserver, Let's Encrypt, echte
Clients) folgen ab S1 bzw. S8.

## 3. Abweichungen von der Spezifikation (mit Zustimmung eingearbeitet)

- Nextcloud erzwingt keinen Passwortwechsel (E-C1 B). SPEC.md 7.3, 10.2, 10.4,
  A05, S4, T04, T32 und T35 sind angepasst. Der Erstwechsel der eigenen
  Verwaltungszugänge bleibt.
- Nextclouds Mindestlänge zählt Bytes statt Zeichen; SPEC.md 10.2 sagt das offen.
- Neue Debian-Komponenten Valkey und php-redis im Komponentenrahmen (E-C2).
- Der DNS-Filter gleicht in einer eigenen kompakten Tabelle ab; urlfilter liest nur
  die Listen ein (E-C4, SPEC.md 5.1 und 13.1).
- Etherpad-Budget auf etwa 320 MiB angehoben (E-C10).
- Bei aktiviertem IPv6 ist ein zusätzlicher DNS-Eintrag `v6check.HAUPTDOMAIN` nötig
  (E-C8, SPEC.md 9.2).
- Festgelegt sind außerdem: NTS-Quellen (6.1), Verzicht auf eine Bot-Ergänzung
  (7.5), Außenkontakte von Nextcloud (8.3), Plattenbudget (10.3), Föderation (10.4),
  dnsproxy-Hooks (13.3), Tor-DNS (14), Dovecot-Verfahren (15.2), Zustellstatus
  (15.4), Spamhaus-Codes (15.6) und das 2-GB-Profil (20.1).

## 4. Offene Produktfrage

**F1 Prüfweg für den Reputationsstatus der eigenen Adressen (SPEC.md 16.3).**
SPEC.md 16.3 verlangt für die Prüfung der eigenen Server-Adressen gegen
Sperrlisten „einen zulässigen verschlüsselten Zugangsweg oder einen konfigurierten
Dienstzugang“ und schließt Klartext-DNS als heimlichen Ausweichweg aus. Die
Basisprüfung eingehender Mails (15.6) fragt Spamhaus ZEN dagegen über den eigenen
unbound ab, also unverschlüsselt an die Spamhaus-Nameserver. Offengelegt werden dabei
nur die eigenen Server-Adressen.

- **A:** Für 16.3 denselben Weg wie für 15.6 nutzen (ZEN über den lokalen unbound)
  und 16.3 so ändern, dass das als zulässiger, offen angezeigter Weg gilt.
- **B:** 16.3 unverändert lassen. Ohne einen konfigurierten Dienstzugang zeigt die
  Oberfläche „nicht prüfbar“ mit Anleitung.

**Empfehlung: A.** Es ist kein heimlicher Ausweichweg, sondern derselbe offen
dokumentierte Weg wie bei der Mailannahme. Offengelegt werden nur die eigenen
Adressen, die Spamhaus ohnehin bei jeder Mail sieht. Die Entscheidung wird
spätestens für S8 gebraucht.

## 5. Hinweise für die Umsetzung (keine Produktentscheidung)

Aus Teilpaket C, Abschnitt 4:
- `/tmp` ist unter Debian 13 ein tmpfs; Temp- und Upload-Pfade gehören auf die Platte.
- systemd-resolved in Cloud-Images muss auf unbound umgestellt oder abgeschaltet
  werden.
- unbound braucht `dns-root-data` und auf Hosts nur mit IPv4 `do-ip6: no`.
- Etherpads eigene Update-Prüfung abschalten.
- Postfix prüft Empfänger schon bei RCPT gegen Dovecot.
- Die Received-Zeile der Submission entfernt ein eigener cleanup-Dienst.
- Valkey ohne Dump betreiben.

## 6. Änderungsvorschläge an SPEC.md, PROMPT.md und README.md

Nur F1 (Abschnitt 4). Alle übrigen Änderungen aus S0 sind mit Zustimmung
eingearbeitet.

## 7. Plan für S1 – Sicherer Basishost

Umfang laut SPEC.md 22.2: verbindliche Vorprüfung, Startskript, Installer, SSH,
Firewall, HTTPS, lokaler Resolver und NTS, Dienstkonten, Broker, Vermeidung von
Rohlogs und Autostart. Vorgehen:

1. Abschnitte 0, 2, 3, 5, 6, 8, 9, 19, 21 und 24 vollständig lesen.
2. Vorprüfung als Go-Code mit verständlicher Hilfe je Abbruch (9.1–9.3), einschließlich
   DNS-Prüfung aller Zieladressen und der Prüfung auf Port 25 nur als Warnung.
3. Installer auf dem Startskript aus Teilpaket A: Pakete aus dem Komponentenrahmen,
   Dienstkonten, nftables-Grundregeln, SSH-Härtung, unbound (mit den Befunden oben),
   chrony mit den NTS-Quellen, journald `Storage=none` mit Weiterleitung an die
   eigene Auswertung, Caddy mit TLS-ALPN-01.
4. Broker als eng begrenzter Root-Dienst mit typisierten Operationen.
5. Tests in lokalen VMs: erfolgreiche Installation, Wiederholung, Neustart,
   Negativfälle der Vorprüfung (falsches DNS, fehlende Werkzeuge, zu wenig Platz) vor
   dauerhaften Änderungen; Prüfung auf Rohlogs.
6. Für TLS-ALPN-01 und echte DNS-Prüfungen braucht S1 eine erreichbare Testdomain.
   Bis S7 gelten lokale VMs (SPEC.md 22.3). Ich bereite rechtzeitig eine Anleitung
   vor, falls dafür eine Testdomain mit öffentlichem Host nötig wird.
