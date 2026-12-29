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

	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/preflight"
)

// Mailprüfungen (SPEC.md 16.2: IMAP, Submission und TLS-Voraussetzungen).
// Mail-DNS je Domain und Port-25-Nachweis liest er aus dem Maildienst (Stand
// der letzten Prüfung). Der Selbsttest verbindet sich nur mit dem eigenen
// Server und sendet keine Mail.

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
	r.mailBestand(ctx)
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
			cs := c.(*tls.Conn).ConnectionState()
			certs = cs.PeerCertificates
			r.gruppe(strconv.Itoa(port), cs.CurveID)
			c.Close()
		}
		notiere(strconv.Itoa(port), certs, err)
	}
	r.fp.Herzschlag()
	cs, err := starttls(ctx, netip.AddrPortFrom(addr, 25).String(), host, cfg)
	if err == nil {
		r.gruppe("25", cs.CurveID)
	}
	notiere("25 (STARTTLS)", cs.PeerCertificates, err)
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
func starttls(ctx context.Context, ziel, host string, cfg *tls.Config) (cs tls.ConnectionState, err error) {
	d := net.Dialer{Timeout: 10 * time.Second}
	nc, err := d.DialContext(ctx, "tcp", ziel)
	if err != nil {
		return cs, err
	}
	nc.SetDeadline(time.Now().Add(20 * time.Second))
	c, err := smtp.NewClient(nc, host)
	if err != nil {
		nc.Close()
		return cs, err
	}
	defer c.Close()
	if err := c.Hello("selbsttest.invalid"); err != nil {
		return cs, err
	}
	if err := c.StartTLS(cfg); err != nil {
		return cs, err
	}
	cs, _ = c.TLSConnectionState()
	c.Quit()
	return cs, nil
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

// mailBestand bewertet DNS je Domain, den Port-25-Nachweis und einen offenen
// Prüfzustand nach einer Wiederherstellung (SPEC.md 15.1, 16.2, 17.5).
func (r *runner) mailBestand(ctx context.Context) {
	var u mail.Uebersicht
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	err := lokalrpc.Aufruf(cctx, mail.Socket, "uebersicht", nil, &u)
	cancel()
	if err != nil {
		r.add(Pruefung{Bereich: "Mail", Titel: "Mail-DNS und Port 25", Status: Problem,
			Text:    "Der Maildienst antwortet nicht.",
			Schritt: "„sudo systemctl restart familienwoelkchen-maild“ ausführen und den Selbsttest wiederholen."})
		return
	}
	r.add(mailDNS(u, r.now))
	r.add(mailPort25(u.Port25Info))
	if u.Pruefung != nil {
		r.add(Pruefung{Bereich: "Mail", Titel: "Prüfzustand nach Wiederherstellung", Status: Hinweis,
			Text: "Der Mailbestand stammt aus einer Sicherung vom " + time.Unix(u.Pruefung.Sicherung, 0).In(berlin()).Format("02.01.2006") +
				". Bis zur Freigabe nimmt der Server keine Mails an und versendet keine.",
			Schritt: "In der Mailoberfläche Domains, Aliase und Postfächer prüfen, nach einem Sicherheitsvorfall Zugangsdaten erneuern, dann „Mail freigeben“."})
	}
}

// mailDNS bewertet den DNS-Stand aller Domains: Die Hauptdomain muss
// passen, weitere Domains im Aufbau sind ein Hinweis.
func mailDNS(u mail.Uebersicht, now time.Time) Pruefung {
	p := Pruefung{Bereich: "Mail", Titel: "Mail-DNS (MX, SPF, DKIM, DMARC) je Domain", Status: OK}
	var probleme, hinweise []string
	for _, d := range u.Domains {
		switch d.Status {
		case mail.StatusAktiv, mail.StatusPort25, mail.StatusAus:
			continue
		case mail.StatusFremd:
			hinweise = append(hinweise, d.Anzeige+": MX zeigt auf einen anderen Server")
		default:
			t := d.Anzeige + ": Einträge fehlen oder weichen ab"
			if d.Status == mail.StatusNachweis {
				t = d.Anzeige + ": TXT-Nachweis offen"
			}
			if d.Primaer {
				probleme = append(probleme, t)
			} else {
				hinweise = append(hinweise, t)
			}
		}
	}
	switch {
	case len(probleme) > 0:
		p.Status, p.Text = Problem, "Die Hauptdomain nimmt keine Mails an ("+strings.Join(append(probleme, hinweise...), "; ")+")."
		p.Schritt = "In der Mailoberfläche die Seite der Domain öffnen, die Sollwerte beim DNS-Anbieter eintragen und „DNS jetzt prüfen“ wählen."
	case len(hinweise) > 0:
		p.Status, p.Text = Hinweis, strings.Join(hinweise, "; ")+"."
		p.Schritt = "In der Mailoberfläche die Seite der Domain öffnen und die Sollwerte eintragen; der Server prüft alle sechs Stunden."
	default:
		p.Text = fmt.Sprintf("Alle %d Domains haben passende Einträge (Stand der letzten Prüfung).", len(u.Domains))
	}
	return p
}

// mailPort25 bewertet den Nachweis; ein einmal erbrachter bleibt bestehen,
// eine spätere gescheiterte Prüfung ist ein Hinweis.
func mailPort25(s mail.Port25Status) Pruefung {
	p := Pruefung{Bereich: "Mail", Titel: "Port 25 ausgehend und eingehend"}
	switch {
	case s.Nachgewiesen && s.AusGeprueft > 0 && !s.AusZuletzt:
		p.Status, p.Text = Hinweis, "Nachgewiesen, aber die letzte ausgehende Prüfung ist gescheitert ("+s.AusText+")."
		p.Schritt = "In der Mailoberfläche „Ausgehend prüfen“ wählen; scheitert es wieder, beim Anbieter nach einer Sperre von Port 25 fragen."
	case s.Nachgewiesen:
		p.Status, p.Text = OK, "In beide Richtungen nachgewiesen."
	case s.AusSeit == 0:
		p.Status, p.Text = Hinweis, "Ausgehend noch nicht nachgewiesen; bis dahin nimmt der Server keine Mails von außen an und versendet nichts nach außen."
		if s.AusText != "" {
			p.Text += " Letzte Prüfung: " + s.AusText + "."
		}
		p.Schritt = "Viele Anbieter sperren Port 25 für neue Server; dort die Freigabe beantragen, danach in der Mailoberfläche „Ausgehend prüfen“."
	default:
		p.Status, p.Text = Hinweis, "Ausgehend nachgewiesen, eingehend noch nicht; bis dahin nimmt der Server keine Mails von außen an."
		p.Schritt = "In der Mailoberfläche „Eingehende Erreichbarkeit prüfen“ wählen und aus einem anderen Postfach an die angezeigte Adresse schreiben."
	}
	return p
}
