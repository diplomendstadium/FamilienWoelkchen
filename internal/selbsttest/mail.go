package selbsttest

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/netip"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/preflight"
)

// Mailprüfungen (SPEC.md 16.2: IMAP, Submission und TLS-Voraussetzungen).
// Mail-DNS je Domain folgt mit dem Mailbestand. Der Selbsttest verbindet
// sich nur mit dem eigenen Server und sendet keine Mail.

func (r *runner) mailPruefen(ctx context.Context) {
	if r.st.Steps["mail"] != "erledigt" {
		r.add(Pruefung{Bereich: "Mail", Titel: "IMAP, Submission und TLS", Status: NichtPruefbar,
			Text:    "Der Mailserver ist noch nicht eingerichtet.",
			Schritt: "„sudo familienwoelkchen install“ ausführen; der Schritt „Mailserver“ richtet ihn ein."})
		return
	}
	r.mailTLS(ctx)
	r.mailAltports(ctx)
	r.mailRichtlinie(ctx)
}

// mailTLS prüft TLS ab Verbindungsbeginn auf 993 und 465 und STARTTLS auf
// 25 mit Zertifikats- und Namensprüfung über die öffentliche IPv4.
func (r *runner) mailTLS(ctx context.Context) {
	p := Pruefung{Bereich: "Mail", Titel: "TLS für IMAP (993), Submission (465) und Empfang (25)"}
	host := mail.Hostname(r.st.Inputs.Domain)
	addr, err := netip.ParseAddr(r.st.Inputs.IPv4)
	pool, perr := preflight.CertPool()
	if err != nil || perr != nil {
		p.Status, p.Text, p.Schritt = NichtPruefbar, "Öffentliche Adresse oder Zertifikatswurzeln unbekannt.", "„sudo familienwoelkchen install“ erneut ausführen."
		r.add(p)
		return
	}
	cfg := &tls.Config{ServerName: host, RootCAs: pool, MinVersion: tls.VersionTLS12}
	min := -1
	var fehler []string
	notiere := func(port string, certs []*x509.Certificate, err error) {
		if err != nil || len(certs) == 0 {
			fehler = append(fehler, port)
			return
		}
		if t := int(certs[0].NotAfter.Sub(r.now).Hours() / 24); min < 0 || t < min {
			min = t
		}
	}
	for _, port := range []int{993, 465} {
		r.fp.Herzschlag()
		d := &tls.Dialer{NetDialer: &net.Dialer{Timeout: 10 * time.Second}, Config: cfg}
		c, err := d.DialContext(ctx, "tcp", netip.AddrPortFrom(addr, uint16(port)).String())
		var certs []*x509.Certificate
		if err == nil {
			certs = c.(*tls.Conn).ConnectionState().PeerCertificates
			c.Close()
		}
		notiere(strconv.Itoa(port), certs, err)
	}
	r.fp.Herzschlag()
	certs, err := starttls(ctx, netip.AddrPortFrom(addr, 25).String(), host, cfg)
	notiere("25 (STARTTLS)", certs, err)
	switch {
	case len(fehler) > 0:
		p.Status, p.Text = Problem, "Keine gültige TLS-Verbindung auf: "+strings.Join(fehler, ", ")+"."
		p.Schritt = "„sudo systemctl start familienwoelkchen-mail-zertifikat.service“ ausführen und den Selbsttest wiederholen; bleibt es, „sudo familienwoelkchen diagnose mail“ ansehen."
	case min < 14:
		p.Status, p.Text = Problem, fmt.Sprintf("Das Mailzertifikat ist nur noch %d Tage gültig.", min)
		p.Schritt = "Caddy erneuert 30 Tage vor Ablauf; der Abgleich übernimmt es stündlich. DNS und Port 443 von " + host + " prüfen."
	case min < 30:
		p.Status, p.Text = Hinweis, fmt.Sprintf("Das Mailzertifikat ist noch %d Tage gültig; die Erneuerung sollte bald erfolgen.", min)
		p.Schritt = "In einigen Tagen erneut prüfen."
	default:
		p.Status, p.Text = OK, fmt.Sprintf("IMAP und Submission mit TLS ab Verbindungsbeginn, Empfang mit STARTTLS; gültiges Zertifikat für %s, noch %d Tage.", host, min)
	}
	r.add(p)
}

// starttls verbindet sich mit Port 25, liest die Begrüßung, verlangt
// STARTTLS und beendet die Sitzung ohne Mail.
func starttls(ctx context.Context, ziel, host string, cfg *tls.Config) ([]*x509.Certificate, error) {
	d := net.Dialer{Timeout: 10 * time.Second}
	nc, err := d.DialContext(ctx, "tcp", ziel)
	if err != nil {
		return nil, err
	}
	nc.SetDeadline(time.Now().Add(20 * time.Second))
	c, err := smtp.NewClient(nc, host)
	if err != nil {
		nc.Close()
		return nil, err
	}
	defer c.Close()
	if err := c.Hello("selbsttest.invalid"); err != nil {
		return nil, err
	}
	if err := c.StartTLS(cfg); err != nil {
		return nil, err
	}
	cs, _ := c.TLSConnectionState()
	c.Quit()
	return cs.PeerCertificates, nil
}

// mailAltports prüft, dass IMAP ohne TLS (143), POP3 (110, 995) und
// Submission mit STARTTLS (587) nicht angeboten werden (SPEC.md 15.2).
func (r *runner) mailAltports(ctx context.Context) {
	p := Pruefung{Bereich: "Mail", Titel: "Keine Mailports ohne TLS ab Verbindungsbeginn"}
	var offen []string
	for _, port := range []int{143, 110, 995, 587} {
		c, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", "127.0.0.1:"+strconv.Itoa(port))
		if err == nil {
			c.Close()
			offen = append(offen, strconv.Itoa(port))
		}
	}
	if len(offen) > 0 {
		p.Status, p.Text = Problem, "Offen, obwohl nicht vorgesehen: "+strings.Join(offen, ", ")+"."
		p.Schritt = "„sudo familienwoelkchen install“ erneut ausführen; es schreibt die Konfiguration von Postfix und Dovecot neu."
	} else {
		p.Status, p.Text = OK, "Kein IMAP auf 143, kein POP3 und keine Submission auf 587."
	}
	r.add(p)
}

// mailRichtlinie prüft, dass der Maildienst die TLS-Richtlinie beantwortet;
// ohne sie stellt Postfix nichts nach außen zu.
func (r *runner) mailRichtlinie(ctx context.Context) {
	p := Pruefung{Bereich: "Mail", Titel: "TLS-Richtlinie für den Versand (DANE, MTA-STS)"}
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	a, err := mail.Abfragen(cctx, mail.TLSSocket, mail.TLSMapName, r.st.Inputs.Domain)
	switch {
	case err != nil:
		p.Status, p.Text = Problem, "Der Maildienst antwortet nicht; ausgehende Mails bleiben in der Warteschlange."
		p.Schritt = "„sudo systemctl restart familienwoelkchen-maild“ ausführen und den Selbsttest wiederholen."
	case a.Status == "OK" || a.Status == "NOTFOUND":
		p.Status, p.Text = OK, "Der Maildienst bestimmt die Verschlüsselung je Empfänger: DANE und MTA-STS mit Zertifikatsprüfung, sonst verschlüsselt ohne Prüfung, nie Klartext."
	default:
		p.Status, p.Text = Problem, "Der Maildienst kann DNS nicht prüfen ("+a.Wert+"); ausgehende Mails warten, bis das wieder geht."
		p.Schritt = "Den lokalen Resolver prüfen (Prüfung „Lokaler Resolver“ oben)."
	}
	r.add(p)
}
