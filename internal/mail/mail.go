// Package mail enthält die eigenen Teile des Mailservers (SPEC.md 15): die
// TLS-Richtlinie für ausgehende Zustellung, den Zertifikatsadapter von Caddy
// zu Postfix und Dovecot und die Konfiguration beider Dienste. SMTP, IMAP,
// TLS und Zustellung selbst übernehmen Postfix und Dovecot aus Debian.
package mail

import "time"

// Konten und Pfade.
const (
	// Konto ist das Systemkonto des Maildienstes (TLS-Richtlinie, ab P2
	// Mailbestand, ab P3 Milter).
	Konto = "fw-maild"
	// PostfachKonto besitzt die Postfächer (Dovecot schreibt als dieses
	// Konto; kein Login, keine Shell).
	PostfachKonto = "fw-vmail"
	// PostfachDir enthält die Postfächer: DOMAIN/LOKALTEIL/Maildir.
	PostfachDir = "/var/lib/familienwoelkchen-postfach"
	// LaufDir ist das Laufzeitverzeichnis des Maildienstes.
	LaufDir = "/run/familienwoelkchen-maild"
	// TLSSocket beantwortet Postfix' smtp_tls_policy_maps.
	TLSSocket = LaufDir + "/tls.sock"
	// TLSMapName ist der Name der Socketmap-Tabelle.
	TLSMapName = "tls"
	// ZertDir enthält Kette und Schlüssel für mail.HAUPTDOMAIN (nur root).
	ZertDir = "/etc/familienwoelkchen/mail-tls"
	// ZertKette und ZertSchluessel sind die Dateien in ZertDir.
	ZertKette      = ZertDir + "/fullchain.pem"
	ZertSchluessel = ZertDir + "/key.pem"
	// CaddyZertDir ist Caddys Zertifikatsablage (je Aussteller ein Ordner).
	CaddyZertDir = "/var/lib/caddy/.local/share/caddy/certificates"
	// PostfachDatei ist Dovecots passwd-file mit den Postfächern (ab P2
	// vom Maildienst geschrieben).
	PostfachDatei = "/etc/familienwoelkchen/mail/postfaecher"
)

// Grenzen nach SPEC.md 15.4 und 15.5.
const (
	MaxNachricht     = 25 << 20 // 25 MiB
	MaxEmpfaenger    = 20
	QueueLebensdauer = 48 * time.Hour
	QueueBudget      = 512 << 20
)

// Pakete sind die Debian-Pakete des Mailservers.
var Pakete = []string{"postfix", "dovecot-core", "dovecot-imapd", "dovecot-lmtpd"}

// Units sind die Dienste des Mailservers.
var Units = []string{"postfix.service", "dovecot.service", "familienwoelkchen-maild.service"}

// Ports sind die eingehenden Mailports (SPEC.md 15.2: Submission nur 465,
// IMAP nur 993; 25 für den Empfang).
var Ports = []int{25, 465, 993}

// Hostname liefert mail.HAUPTDOMAIN.
func Hostname(domain string) string { return "mail." + domain }
