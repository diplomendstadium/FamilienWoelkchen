| Einsatz | Verfahren | Gegen Quantencomputer | Grenze | Wechsel |
|---|---|---|---|---|
| HTTPS aller Seiten, Kalender, Cloud, GPS | TLS 1.3/1.2 über Caddy, X25519MLKEM768 bevorzugt | geschützt | Ältere Browser und Apps ohne ML-KEM handeln X25519 aus. | Voreinstellung von Caddy; kommt mit dem Paket. |
| Mail: Abruf (993) | TLS über Dovecot, X25519MLKEM768 bevorzugt | geschützt | Hängt von der Mail-App ab. | Voreinstellung von Dovecot und OpenSSL; kommt mit dem Paket. |
| Mail: Versand und Empfang (465, 25) | TLS über Postfix, X25519MLKEM768 X25519 prime256v1 secp384r1 | teilweise | Zwischen Mailservern entscheidet die Gegenstelle. Mails selbst sind nicht Ende-zu-Ende verschlüsselt. | Konstante PostfixGruppen in internal/krypto; wirkt mit dem nächsten Update. |
| XMPP (5222, 5223, 5269) | TLS über Prosody, X25519MLKEM768 bevorzugt | geschützt | OMEMO zwischen den Apps nutzt klassische Kurven; das bestimmen die Apps. | Voreinstellung von Prosody und OpenSSL; kommt mit dem Paket. |
| SSH | OpenSSH, mlkem768x25519-sha256 und sntrup761x25519-sha512 bevorzugt | geschützt | Sehr alte SSH-Programme handeln klassische Verfahren aus. | Voreinstellung von OpenSSH; kommt mit Debian. |
| VPN der eigenen Geräte | WireGuard (Curve25519, ChaCha20-Poly1305) mit eigenem 256-Bit-Zusatzschlüssel je Gerät | teilweise | Geräte aus der Zeit vor v2.10 haben keinen Zusatzschlüssel; bei ihnen hängt alles an einer 256-Bit-Kurve. Schutz bringt erst das neue Einrichten. | Gerät neu einrichten; das Verfahren selbst legt WireGuard fest. |
| VPN-Ausgangs-Mixer | WireGuard zum Anbieter, mit Zusatzschlüssel, wenn die Konfiguration einen enthält | teilweise | Entscheidet der Anbieter. | Konfiguration des Anbieters ersetzen. |
| Sicherungen | age: ML-KEM-768 mit X25519, ChaCha20-Poly1305 | teilweise | Schlüssel aus der Zeit vor v2.10 sind klassisch (X25519). Alte Archive bleiben klassisch verschlüsselt. | sudo familienwoelkchen sicherungsschluessel neu; alte Archive brauchen weiter den alten Schlüssel. |
| Tor-Freigaben: Dateien | age mit Passphrase (scrypt, ChaCha20-Poly1305) im Browser | geschützt | Rein symmetrisch; die Stärke hängt an der Passphrase. | Version des Bündels in tools/typage. |
| Tor-Modus und Onion-Adressen | Tor mit klassischem Onion-Handschlag | klassisch | Bestimmt das Tor-Projekt; Inhalte über HTTPS und Tor-Freigaben sind zusätzlich verschlüsselt. | Kommt mit dem Tor-Paket. |
| DNS-Filter zu den Resolvern | TLS über dnsproxy, X25519MLKEM768 angeboten | teilweise | Entscheidet der Resolver. | Voreinstellung der Go-Bibliothek; kommt mit dem Update. |
| Passwörter und Codes | Argon2id, TOTP, zufällige Sitzungsschlüssel | geschützt | Rein symmetrisch. | Parameter stehen je Eintrag; neue gelten beim nächsten Setzen. |
| Zertifikate, DKIM, DNSSEC | ECDSA, RSA und Ed25519 | klassisch, Echtheit | Eigene Zertifikate nutzen P-256; BSI und Let's Encrypt raten vorsorglich zu P-384. Post-Quanten-Signaturen nimmt noch keine öffentliche Zertifizierungsstelle an. | P-384 über Caddys key_type; Post-Quanten, sobald Let's Encrypt und Caddy sie anbieten. |
| Freigaben von FamilienWölkchen | SSH-Signatur Ed25519 | klassisch, Echtheit | Der Schlüssel ist der einzige Vertrauensanker, fest eingebaut und beruht auf einer 256-Bit-Kurve. | Nur mit einer Freigabe, die der bisherige Schlüssel signiert; OpenSSH bietet seit 10.6 hybride Signaturen (ML-DSA mit Ed25519), Debian 13 noch nicht. |

## Lesehilfe

- **geschützt:** Der Schlüsseltausch ist hybrid. Er kombiniert ML-KEM (FIPS 203) mit einer
  klassischen Kurve und hält, solange eines von beiden hält. Oder das Verfahren ist rein
  symmetrisch mit 256 Bit.
- **teilweise:** Der Schutz hängt von der Gegenstelle oder vom Alter eines Schlüssels ab.
- **klassisch:** Wer den Verkehr heute aufzeichnet, könnte ihn mit einem späteren
  Quantencomputer lesen.
- **klassisch, Echtheit:** Das Verfahren unterschreibt nur. Ein späterer Angriff macht
  aufgezeichnete Daten nicht lesbar. Umgestellt sein muss es, bevor jemand Unterschriften
  fälschen kann, ob mit einem Quantencomputer oder mit besserer Mathematik.

## Nachprüfen

Der Selbsttest misst unter „Verschlüsselung: Schutz vor Quantencomputern“, was die Dienste
wirklich aushandeln. Er nennt klassische Sicherungsschlüssel und VPN-Geräte ohne
Zusatzschlüssel.

## Prüfung für v2.11

Stand: 29. Dezember 2026. Mit jeder neuen Version wird geprüft, ob alle Verfahren noch als
sicher gelten (SPEC.md 6.3). Hier steht nur die jeweils letzte Prüfung.

**Ergebnis: Kein eingesetztes Verfahren ist öffentlich gebrochen. Elliptische Kurven mit
256 Bit sollen aber zügig abgelöst werden.**

| Verfahren | Bewertung |
|---|---|
| ML-KEM-768, auch hybrid mit X25519 | sicher; NIST und NCSC bestätigen es nach den Funden vom November und Dezember 2026 |
| ChaCha20-Poly1305, AES, SHA-2, Argon2id, scrypt | sicher; keine Angriffe auf die vollständigen Verfahren bekannt |
| Kurven mit 256 Bit allein: X25519, Ed25519, P-256 | nicht gebrochen, aber mit unsicherem Abstand. Seit dem 2. Dezember 2026 warnt die NSA vor nicht veröffentlichten, mit KI gefundenen Schwächen; das BSI rät seit dem 18. Dezember, sie vorsorglich durch mindestens 384 Bit zu ersetzen, wo Post-Quanten-Verfahren noch nicht gehen. Eine akute Gefahr sieht es nicht. |
| RSA mit 2048 Bit (DKIM) | nicht gebrochen; empfohlen sind inzwischen 3072 Bit |

**Wo FamilienWölkchen allein auf 256-Bit-Kurven beruht,** nach Dringlichkeit:

1. **Freigabe-Signatur (Ed25519):** der einzige Vertrauensanker für Updates. Ein Wechsel oder
   eine zweite Signatur ist eine Entscheidung des Herausgebers (SPEC.md 5.6).
2. **VPN-Geräte ohne Zusatzschlüssel** und Anbieter ohne Zusatzschlüssel im Mixer:
   Aufgezeichnetes könnte später lesbar werden. Neu eingerichtete Geräte sind geschützt.
3. **Eigene Zertifikate (P-256):** betrifft nur die Echtheit und nur laufende Verbindungen.
   P-384 ist mit Let's Encrypt möglich. Die ECDSA-Zertifizierungsstellen von Let's Encrypt
   nutzen bereits 384 Bit; Chromes Sperre für P-256-Stellen ab dem 15. März 2027 trifft sie nicht.
4. **Alte Sicherungsschlüssel (X25519)** aus der Zeit vor v2.10.
5. **Tor, OMEMO und SSH-Schlüssel (Ed25519):** bestimmen das Tor-Projekt, die Apps und der
   Betreiber.

Quellen: [BSI, 15. und 18. Dezember 2026](https://www.bsi.bund.de/DE/Service-Navi/Presse/Alle-Meldungen-News/Meldungen/2026/KI-Modelle_Kryptografie_261215.html),
[NIST, 3. Dezember 2026](https://www.nist.gov/pqc/nist-statement-implications-recent-research-cryptographic-security),
[NCSC, 2. Dezember 2026](https://www.ncsc.gov.uk/news/ncsc-advises-urgent-action-on-migration-to-post-quantum-cryptography),
[Let's Encrypt, 3. Dezember 2026](https://letsencrypt.org/2026/12/03/crypto-algorithms),
[Chrome, 11. Dezember 2026](https://blog.google/security/keeping-https-connections-safe-in-chrome/),
[OpenSSH 10.7](https://www.openssh.com/releasenotes.html),
[Einordnung der NSA-Meldung durch Filippo Valsorda](https://words.filippo.io/nsa-advisory/).
