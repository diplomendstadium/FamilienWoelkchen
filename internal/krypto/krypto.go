// Package krypto ist das Register der kryptografischen Verfahren von
// FamilienWölkchen (SPEC.md 6.3): Wo welches Verfahren schützt, ob es einem
// Quantencomputer standhält und wie es sich wechseln lässt. Kein eigenes
// Verfahren: Alle Implementierungen stammen aus gepflegten Bibliotheken und
// Diensten.
//
// docs/kryptografie.md entsteht aus dem Register; ein Test hält beides gleich.
package krypto

import (
	"crypto/tls"
	"fmt"
	"slices"
	"strings"
)

// PostfixGruppen gibt Postfix den hybriden Schlüsseltausch vor; seine eigene
// Voreinstellung enthält ihn nicht. Klassische Gruppen bleiben für Server und
// Apps ohne ML-KEM. Caddy, Dovecot, Prosody und OpenSSH bevorzugen hybride
// Verfahren von sich aus und behalten ihre Vorgaben, damit neue Verfahren mit
// den Paketen kommen.
const PostfixGruppen = "X25519MLKEM768 X25519 prime256v1 secp384r1"

// Pruefung nennt die Version, für die zuletzt geprüft wurde, ob alle Verfahren
// des Registers noch als sicher gelten, und das Datum. Jede neue Version
// verlangt eine neue Prüfung (SPEC.md 6.3); internal/doku vergleicht die
// Version mit SPEC.md und docs/kryptografie.md.
const (
	PruefungVersion = "v2.11"
	PruefungDatum   = "29. Dezember 2026"
)

// Hybrid meldet, ob ein TLS-Schlüsseltausch ML-KEM enthält.
func Hybrid(id tls.CurveID) bool {
	return slices.Contains([]tls.CurveID{tls.X25519MLKEM768, tls.SecP256r1MLKEM768, tls.SecP384r1MLKEM1024}, id)
}

// SSHHybrid meldet, ob das erste Schlüsseltauschverfahren einer Liste aus
// „sshd -T“ (kexalgorithms) einem Quantencomputer standhält. Clients wählen
// das erste gemeinsame Verfahren ihrer eigenen Liste.
func SSHHybrid(liste string) bool {
	erstes, _, _ := strings.Cut(liste, ",")
	return strings.HasPrefix(erstes, "mlkem") || strings.HasPrefix(erstes, "sntrup")
}

// Stand bewertet ein Verfahren gegenüber Quantencomputern.
type Stand string

const (
	Hybridschutz Stand = "geschützt"           // Schlüsseltausch hybrid oder rein symmetrisch
	Teilweise    Stand = "teilweise"           // hängt von Gegenstelle oder Alter ab
	Offen        Stand = "klassisch"           // Vertraulichkeit beruht auf klassischen Kurven
	Echtheit     Stand = "klassisch, Echtheit" // nur Signaturen: rückwirkend nicht angreifbar
)

// Verfahren ist ein Eintrag des Registers.
type Verfahren struct {
	Einsatz   string // was geschützt wird
	Verfahren string // womit
	Stand     Stand
	Hinweis   string // Grenze oder Bedingung
	Wechsel   string // wie ein Wechsel abläuft
}

// Register führt alle Verfahren auf.
var Register = []Verfahren{
	{"HTTPS aller Seiten, Kalender, Cloud, GPS", "TLS 1.3/1.2 über Caddy, X25519MLKEM768 bevorzugt", Hybridschutz,
		"Ältere Browser und Apps ohne ML-KEM handeln X25519 aus.", "Voreinstellung von Caddy; kommt mit dem Paket."},
	{"Mail: Abruf (993)", "TLS über Dovecot, X25519MLKEM768 bevorzugt", Hybridschutz,
		"Hängt von der Mail-App ab.", "Voreinstellung von Dovecot und OpenSSL; kommt mit dem Paket."},
	{"Mail: Versand und Empfang (465, 25)", "TLS über Postfix, " + PostfixGruppen, Teilweise,
		"Zwischen Mailservern entscheidet die Gegenstelle. Mails selbst sind nicht Ende-zu-Ende verschlüsselt.", "Konstante PostfixGruppen in internal/krypto; wirkt mit dem nächsten Update."},
	{"XMPP (5222, 5223, 5269)", "TLS über Prosody, X25519MLKEM768 bevorzugt", Hybridschutz,
		"OMEMO zwischen den Apps nutzt klassische Kurven; das bestimmen die Apps.", "Voreinstellung von Prosody und OpenSSL; kommt mit dem Paket."},
	{"SSH", "OpenSSH, mlkem768x25519-sha256 und sntrup761x25519-sha512 bevorzugt", Hybridschutz,
		"Sehr alte SSH-Programme handeln klassische Verfahren aus.", "Voreinstellung von OpenSSH; kommt mit Debian."},
	{"VPN der eigenen Geräte", "WireGuard (Curve25519, ChaCha20-Poly1305) mit eigenem 256-Bit-Zusatzschlüssel je Gerät", Teilweise,
		"Geräte aus der Zeit vor v2.10 haben keinen Zusatzschlüssel; bei ihnen hängt alles an einer 256-Bit-Kurve. Schutz bringt erst das neue Einrichten.", "Gerät neu einrichten; das Verfahren selbst legt WireGuard fest."},
	{"VPN-Ausgangs-Mixer", "WireGuard zum Anbieter, mit Zusatzschlüssel, wenn die Konfiguration einen enthält", Teilweise,
		"Entscheidet der Anbieter.", "Konfiguration des Anbieters ersetzen."},
	{"Sicherungen", "age: ML-KEM-768 mit X25519, ChaCha20-Poly1305", Teilweise,
		"Schlüssel aus der Zeit vor v2.10 sind klassisch (X25519). Alte Archive bleiben klassisch verschlüsselt.", "sudo familienwoelkchen sicherungsschluessel neu; alte Archive brauchen weiter den alten Schlüssel."},
	{"Tor-Freigaben: Dateien", "age mit Passphrase (scrypt, ChaCha20-Poly1305) im Browser", Hybridschutz,
		"Rein symmetrisch; die Stärke hängt an der Passphrase.", "Version des Bündels in tools/typage."},
	{"Tor-Modus und Onion-Adressen", "Tor mit klassischem Onion-Handschlag", Offen,
		"Bestimmt das Tor-Projekt; Inhalte über HTTPS und Tor-Freigaben sind zusätzlich verschlüsselt.", "Kommt mit dem Tor-Paket."},
	{"DNS-Filter zu den Resolvern", "TLS über dnsproxy, X25519MLKEM768 angeboten", Teilweise,
		"Entscheidet der Resolver.", "Voreinstellung der Go-Bibliothek; kommt mit dem Update."},
	{"Passwörter und Codes", "Argon2id, TOTP, zufällige Sitzungsschlüssel", Hybridschutz,
		"Rein symmetrisch.", "Parameter stehen je Eintrag; neue gelten beim nächsten Setzen."},
	{"Zertifikate, DKIM, DNSSEC", "ECDSA, RSA und Ed25519", Echtheit,
		"Eigene Zertifikate nutzen P-256; BSI und Let's Encrypt raten vorsorglich zu P-384. Post-Quanten-Signaturen nimmt noch keine öffentliche Zertifizierungsstelle an.", "P-384 über Caddys key_type; Post-Quanten, sobald Let's Encrypt und Caddy sie anbieten."},
	{"Freigaben von FamilienWölkchen", "SSH-Signatur Ed25519", Echtheit,
		"Der Schlüssel ist der einzige Vertrauensanker, fest eingebaut und beruht auf einer 256-Bit-Kurve.", "Nur mit einer Freigabe, die der bisherige Schlüssel signiert; OpenSSH bietet seit 10.6 hybride Signaturen (ML-DSA mit Ed25519), Debian 13 noch nicht."},
}

// Tabelle ist das Register als Markdown-Tabelle für docs/kryptografie.md.
func Tabelle() string {
	var b strings.Builder
	b.WriteString("| Einsatz | Verfahren | Gegen Quantencomputer | Grenze | Wechsel |\n|---|---|---|---|---|\n")
	for _, v := range Register {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", v.Einsatz, v.Verfahren, v.Stand, v.Hinweis, v.Wechsel)
	}
	return b.String()
}
