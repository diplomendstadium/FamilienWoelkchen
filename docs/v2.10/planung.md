# v2.10: Planung

Auftrag vom 29. Dezember 2026: Kommerzielle VPN-Anbieter sollen im VPN-Ausgangs-Mixer nicht
erkennen, von welchem Gerät Verkehr kommt. Dazu zwei Grundsatzfragen, Kryptoagilität und
Postquantenkryptografie, und ein Fehler auf einer laufenden Instanz: Nach einem gescheiterten
Update meldete die Überwachung stundenlang ausgefallene Verwaltungsbereiche, und der
Fehlschlag blieb im Adminbereich stehen.

## Entscheidungen des Herausgebers

- **Quellports auch verwischen,** obwohl Anrufe und Spiele im Mixer dadurch öfter über
  Vermittlungsserver laufen.
- **Kryptoagilität als Register und Selbsttest,** keine Schalter für Nutzer. Eine zweite
  Freigabe-Signatur kommt nicht in v2.10.

## Bestand

| Frage | Stand bis v2.9 |
|---|---|
| Mixer: Adressen | verborgen, alle Geräte einer Verbindung teilen deren Tunneladresse |
| Mixer: TTL, DSCP, IP-Kennung, TCP-Zeitstempel, Quellports | gingen unverändert zum Anbieter; daran lassen sich Betriebssysteme und einzelne Geräte unterscheiden |
| HTTPS, IMAP, XMPP, SSH | handeln schon hybride Verfahren mit ML-KEM aus (gemessen) |
| SMTP und Submission | nur klassisch, die Vorgabe von Postfix enthält kein ML-KEM |
| VPN-Geräte | WireGuard ist klassisch; ein Zusatzschlüssel je Gerät fehlte |
| Sicherungen | nur klassische age-Schlüssel |
| Signaturen (Zertifikate, DKIM, Freigaben) | klassisch; rückwirkend nicht angreifbar |

**Ausfallmeldungen:** Der Updater von v2.6 und v2.7 kehrte nach einer gescheiterten Rücknahme
zurück, ohne die angehaltenen Verwaltungsbereiche zu starten. systemd startet nur abgestürzte
Dienste neu, der Socket weckt sie erst beim nächsten Aufruf der Seite. v2.8 behob den
häufigen Weg; einer blieb: ein unterbrochener Lauf, dessen Versuche verbraucht sind.

## Eigene Festlegungen

- **Regeln in der Tabelle des WireGuard-Adapters,** nicht in der Firewall-Vorlage. So bleibt
  der SSH-Zugang unberührt, und das Update braucht keine Bestätigung.
- **Kein Proxy, der TCP neu aufbaut.** Er verbärge auch Fenstergröße und Optionsreihenfolge,
  sähe aber jede Verbindung und wäre eine neue Fehlerquelle. TLS-Fingerabdruck, Ziele und
  Konten verriete auch er.
- **Zusatzschlüssel nur für neue Geräte.** An verbundenen Geräten darf nichts zu ändern sein.
- **Postfix ist der einzige Dienst mit fester Verfahrensliste.** Die übrigen bevorzugen
  hybride Verfahren von sich aus und erhalten neue mit ihren Paketen.
- **Kein Zwang zu hybriden Verfahren.** Ältere Geräte und fremde Mailserver blieben sonst
  ausgesperrt.
- **Der Broker startet nur Verwaltungsbereiche selbst,** außerhalb der Ruhezeiten und
  höchstens einmal je 15 Minuten. Was nicht oben bleibt, wird weiter gemeldet.

## Später denkbar

Eine zweite Freigabe-Signatur mit ML-DSA. Sie ändert den Vertrauensanker und braucht eine
eigene Entscheidung; OpenSSH 10.0 aus Debian 13 kennt solche Schlüssel noch nicht.
