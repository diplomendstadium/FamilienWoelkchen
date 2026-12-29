| Einsatz | Verfahren | Gegen Quantencomputer | Grenze | Wechsel |
|---|---|---|---|---|
| HTTPS aller Seiten, Kalender, Cloud, GPS | TLS 1.3/1.2 über Caddy, X25519MLKEM768 bevorzugt | geschützt | Ältere Browser und Apps ohne ML-KEM handeln X25519 aus. | Voreinstellung von Caddy; kommt mit dem Paket. |
| Mail: Abruf (993) | TLS über Dovecot, X25519MLKEM768 bevorzugt | geschützt | Hängt von der Mail-App ab. | Voreinstellung von Dovecot und OpenSSL; kommt mit dem Paket. |
| Mail: Versand und Empfang (465, 25) | TLS über Postfix, X25519MLKEM768 X25519 prime256v1 secp384r1 | teilweise | Zwischen Mailservern entscheidet die Gegenstelle. Mails selbst sind nicht Ende-zu-Ende verschlüsselt. | Konstante PostfixGruppen in internal/krypto; wirkt mit dem nächsten Update. |
| XMPP (5222, 5223, 5269) | TLS über Prosody, X25519MLKEM768 bevorzugt | geschützt | OMEMO zwischen den Apps nutzt klassische Kurven; das bestimmen die Apps. | Voreinstellung von Prosody und OpenSSL; kommt mit dem Paket. |
| SSH | OpenSSH, mlkem768x25519-sha256 und sntrup761x25519-sha512 bevorzugt | geschützt | Sehr alte SSH-Programme handeln klassische Verfahren aus. | Voreinstellung von OpenSSH; kommt mit Debian. |
| VPN der eigenen Geräte | WireGuard (Curve25519, ChaCha20-Poly1305) mit eigenem 256-Bit-Zusatzschlüssel je Gerät | teilweise | Geräte aus der Zeit vor v2.10 haben keinen Zusatzschlüssel; Schutz bringt erst das neue Einrichten. | Gerät neu einrichten; das Verfahren selbst legt WireGuard fest. |
| VPN-Ausgangs-Mixer | WireGuard zum Anbieter, mit Zusatzschlüssel, wenn die Konfiguration einen enthält | teilweise | Entscheidet der Anbieter. | Konfiguration des Anbieters ersetzen. |
| Sicherungen | age: ML-KEM-768 mit X25519, ChaCha20-Poly1305 | teilweise | Schlüssel aus der Zeit vor v2.10 sind klassisch (X25519). Alte Archive bleiben klassisch verschlüsselt. | sudo familienwoelkchen sicherungsschluessel neu; alte Archive brauchen weiter den alten Schlüssel. |
| Tor-Freigaben: Dateien | age mit Passphrase (scrypt, ChaCha20-Poly1305) im Browser | geschützt | Rein symmetrisch; die Stärke hängt an der Passphrase. | Version des Bündels in tools/typage. |
| Tor-Modus und Onion-Adressen | Tor mit klassischem Onion-Handschlag | klassisch | Bestimmt das Tor-Projekt; Inhalte über HTTPS und Tor-Freigaben sind zusätzlich verschlüsselt. | Kommt mit dem Tor-Paket. |
| DNS-Filter zu den Resolvern | TLS über dnsproxy, X25519MLKEM768 angeboten | teilweise | Entscheidet der Resolver. | Voreinstellung der Go-Bibliothek; kommt mit dem Update. |
| Passwörter und Codes | Argon2id, TOTP, zufällige Sitzungsschlüssel | geschützt | Rein symmetrisch. | Parameter stehen je Eintrag; neue gelten beim nächsten Setzen. |
| Zertifikate, DKIM, DNSSEC | ECDSA, RSA und Ed25519 | klassisch, Echtheit | Öffentliche Zertifizierungsstellen und Mailserver nehmen noch keine Post-Quanten-Signaturen an. | Sobald Let's Encrypt und Caddy sie anbieten. |
| Freigaben von FamilienWölkchen | SSH-Signatur Ed25519 | klassisch, Echtheit | Der Schlüssel ist der einzige Vertrauensanker und fest eingebaut. | Nur mit einer Freigabe, die der bisherige Schlüssel signiert; eine zweite Signatur ist geplant, sobald OpenSSH ML-DSA stabil anbietet. |

## Lesehilfe

- **geschützt:** Der Schlüsseltausch ist hybrid. Er kombiniert ML-KEM (FIPS 203) mit einer
  klassischen Kurve und hält, solange eines von beiden hält. Oder das Verfahren ist rein
  symmetrisch mit 256 Bit.
- **teilweise:** Der Schutz hängt von der Gegenstelle oder vom Alter eines Schlüssels ab.
- **klassisch:** Wer den Verkehr heute aufzeichnet, könnte ihn mit einem späteren
  Quantencomputer lesen.
- **klassisch, Echtheit:** Das Verfahren unterschreibt nur. Ein späterer Quantencomputer
  kann alte Unterschriften nicht rückwirkend ausnutzen; umgestellt sein muss es erst, bevor
  es einen gibt.

## Nachprüfen

Der Selbsttest misst unter „Verschlüsselung: Schutz vor Quantencomputern“, was die Dienste
wirklich aushandeln. Er nennt klassische Sicherungsschlüssel und VPN-Geräte ohne
Zusatzschlüssel.
