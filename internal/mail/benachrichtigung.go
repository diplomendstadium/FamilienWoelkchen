package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/textproto"
	"strings"
	"time"
)

// Benachrichtigungen an den Betreiber (SPEC.md 16.4): lokal per LMTP in das
// Sammelpostfach, ohne Postfix und damit auch ohne Port-25-Nachweis. Der
// Absender ist eine feste Adresse unter mail.HAUPTDOMAIN. Den Inhalt baut
// der Broker nur aus Katalogtexten; hier wird er nur verpackt.

// LMTPSocket ist Dovecots LMTP-Zugang für den Maildienst.
const LMTPSocket = "/run/dovecot/fw-maild-lmtp"

// BenachrichtigungLokalteil ist der Absender unter mail.HAUPTDOMAIN.
const BenachrichtigungLokalteil = "benachrichtigung"

// Grenzen einer Benachrichtigung.
const (
	maxBetreff = 200
	maxText    = 7000
)

// Nachricht baut eine Benachrichtigung an das Sammelpostfach (RFC 5322,
// UTF-8, quoted-printable).
func Nachricht(haupt, betreff, text string, jetzt time.Time) ([]byte, error) {
	return NachrichtAn(haupt, SammelLokalteil+"@"+Hostname(haupt), betreff, text, jetzt)
}

// NachrichtAn baut eine Systemmail an ein Postfach (Anmeldename an).
func NachrichtAn(haupt, an, betreff, text string, jetzt time.Time) ([]byte, error) {
	if an == "" || strings.ContainsAny(an, "\r\n<>,") {
		return nil, errors.New("Empfänger ungültig")
	}
	id := make([]byte, 12)
	if _, err := rand.Read(id); err != nil {
		return nil, err
	}
	host := Hostname(haupt)
	var b bytes.Buffer
	kopf := func(k, v string) { b.WriteString(k + ": " + v + "\r\n") }
	kopf("From", mime.QEncoding.Encode("utf-8", "FamilienWölkchen")+" <"+BenachrichtigungLokalteil+"@"+host+">")
	kopf("To", an)
	kopf("Subject", mime.QEncoding.Encode("utf-8", betreff))
	kopf("Date", jetzt.Format(time.RFC1123Z))
	kopf("Message-ID", "<"+hex.EncodeToString(id)+"@"+host+">")
	kopf("Auto-Submitted", "auto-generated")
	kopf("MIME-Version", "1.0")
	kopf("Content-Type", "text/plain; charset=utf-8")
	kopf("Content-Transfer-Encoding", "quoted-printable")
	b.WriteString("\r\n")
	q := quotedprintable.NewWriter(&b)
	q.Write([]byte(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n")))
	q.Close()
	b.WriteString("\r\n")
	return b.Bytes(), nil
}

// LMTPZustellen liefert eine Nachricht an genau einen Empfänger über einen
// Unix-Socket (RFC 2033). Nur für den lokalen Dovecot.
func LMTPZustellen(ctx context.Context, socket, von, an string, nachricht []byte) error {
	var d net.Dialer
	c, err := d.DialContext(ctx, "unix", socket)
	if err != nil {
		return err
	}
	defer c.Close()
	dl := time.Now().Add(60 * time.Second)
	if t, ok := ctx.Deadline(); ok && t.Before(dl) {
		dl = t
	}
	c.SetDeadline(dl)
	tp := textproto.NewConn(c)
	schritt := func(code int, befehl string, args ...any) error {
		if befehl != "" {
			if err := tp.PrintfLine(befehl, args...); err != nil {
				return err
			}
		}
		_, msg, err := tp.ReadResponse(code)
		if err != nil {
			return fmt.Errorf("LMTP: %s", strings.SplitN(msg+" "+err.Error(), "\n", 2)[0])
		}
		return nil
	}
	if err := schritt(220, ""); err != nil {
		return err
	}
	if err := schritt(250, "LHLO familienwoelkchen"); err != nil {
		return err
	}
	if err := schritt(250, "MAIL FROM:<%s>", von); err != nil {
		return err
	}
	if err := schritt(250, "RCPT TO:<%s>", an); err != nil {
		return err
	}
	if err := schritt(354, "DATA"); err != nil {
		return err
	}
	w := tp.DotWriter()
	if _, err := w.Write(bytes.ReplaceAll(nachricht, []byte("\r\n"), []byte("\n"))); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	// Eine Antwort je Empfänger (RFC 2033 4.2).
	if err := schritt(250, ""); err != nil {
		return err
	}
	tp.PrintfLine("QUIT")
	return nil
}

// Benachrichtigen stellt eine Benachrichtigung ins Sammelpostfach zu.
func (d *Dienst) Benachrichtigen(ctx context.Context, betreff, text string) error {
	if betreff == "" || len(betreff) > maxBetreff || len(text) > maxText || strings.ContainsAny(betreff, "\r\n") {
		return errors.New("Benachrichtigung ungültig")
	}
	n, err := Nachricht(d.K.Domain, betreff, text, d.S.Now())
	if err != nil {
		return err
	}
	host := Hostname(d.K.Domain)
	socket := d.LMTP
	if socket == "" {
		socket = LMTPSocket
	}
	return LMTPZustellen(ctx, socket, BenachrichtigungLokalteil+"@"+host, SammelLokalteil+"@"+host, n)
}
