package preflight

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/labor"
	"github.com/miekg/dns"
)

const bMail = "Port 25 (Mail)"

// SMTPProbeDomains sind die dokumentierten Prüfziele für ausgehendes TCP 25:
// die Mailserver (MX) dreier voneinander unabhängiger Mailanbieter. Es wird
// nur eine Verbindung aufgebaut, die Begrüßung gelesen und mit QUIT beendet;
// es wird nie eine Mail versendet (SPEC.md 9.2).
var SMTPProbeDomains = []string{"posteo.de", "gmx.net", "mailbox.org"}

// smtpMinSuccess ist die Mindestzahl erfolgreicher Prüfziele je IP-Familie.
const smtpMinSuccess = 2

type smtpTarget struct {
	label string
	addrs []netip.Addr
}

func (p *runner) smtpTargets(ctx context.Context) []smtpTarget {
	if c := labor.Active(); c != nil {
		var out []smtpTarget
		for _, t := range c.SMTPPruefziele {
			a, err := netip.ParseAddr(t)
			if err == nil {
				out = append(out, smtpTarget{label: t, addrs: []netip.Addr{a}})
			}
		}
		return out
	}
	var out []smtpTarget
	for _, d := range SMTPProbeDomains {
		resp, err := p.res.Query(ctx, d, dns.TypeMX, false)
		if err != nil || resp.Rcode != dns.RcodeSuccess {
			continue
		}
		var mxs []*dns.MX
		for _, rr := range resp.Answer {
			if mx, ok := rr.(*dns.MX); ok {
				mxs = append(mxs, mx)
			}
		}
		sort.Slice(mxs, func(i, j int) bool { return mxs[i].Preference < mxs[j].Preference })
		if len(mxs) == 0 {
			continue
		}
		host := mxs[0].Mx
		t := smtpTarget{label: d + " (" + strings.TrimSuffix(host, ".") + ")"}
		for _, qt := range []uint16{dns.TypeA, dns.TypeAAAA} {
			addrs, _, err := p.res.lookup(ctx, host, qt)
			if err == nil && len(addrs) > 0 {
				t.addrs = append(t.addrs, addrs[0])
			}
		}
		out = append(out, t)
	}
	return out
}

// smtpGreeting baut eine TCP-Verbindung von src zu dst:25 auf, liest die
// Begrüßung und beendet mit QUIT.
func smtpGreeting(ctx context.Context, src, dst netip.Addr) error {
	d := net.Dialer{Timeout: 15 * time.Second, LocalAddr: &net.TCPAddr{IP: src.AsSlice()}}
	c, err := d.DialContext(ctx, "tcp", netip.AddrPortFrom(dst, 25).String())
	if err != nil {
		return err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(30 * time.Second))
	br := bufio.NewReader(c)
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return fmt.Errorf("keine SMTP-Begrüßung: %w", err)
		}
		if !strings.HasPrefix(line, "220") {
			return fmt.Errorf("unerwartete Begrüßung")
		}
		if len(line) < 4 || line[3] != '-' {
			break
		}
	}
	fmt.Fprint(c, "QUIT\r\n")
	return nil
}

// SMTPState fasst den Port-25-Status zusammen.
type SMTPState struct {
	OutV4, OutV6 bool // ausgehend nachgewiesen
	InBindable   bool // eingehend lokal bindbar
}

// smtpErgebnis ist das Ergebnis der ausgehenden Port-25-Prüfung einer IP-Familie.
type smtpErgebnis struct {
	OK, Fehlgeschlagen, OhneAdresse []string
}

// Nachgewiesen gilt bei mindestens smtpMinSuccess erfolgreichen Prüfzielen.
func (e smtpErgebnis) Nachgewiesen() bool { return len(e.OK) >= smtpMinSuccess }

// Beobachtung beschreibt das Ergebnis und trennt Prüfziele ohne Adresse der
// Familie von gescheiterten Verbindungen (V-S8-1). Prüfziele ohne IPv6-Adresse
// nennt sie nicht: das liegt an den Zielen, nicht an dieser Instanz.
func (e smtpErgebnis) Beobachtung(familie string) string {
	geprueft := len(e.OK) + len(e.Fehlgeschlagen)
	var teile []string
	if geprueft == 0 {
		teile = append(teile, "kein Prüfziel hat eine "+familie+"-Adresse")
	} else {
		teile = append(teile, fmt.Sprintf("Begrüßung von %d von %d erreichbaren Prüfzielen", len(e.OK), geprueft))
	}
	if len(e.OK) > 0 {
		teile = append(teile, "verbunden: "+strings.Join(e.OK, ", "))
	}
	if len(e.Fehlgeschlagen) > 0 {
		teile = append(teile, "Verbindung gescheitert: "+strings.Join(e.Fehlgeschlagen, ", "))
	}
	if len(e.OhneAdresse) > 0 && geprueft > 0 && familie != "IPv6" {
		teile = append(teile, "ohne "+familie+"-Adresse (nicht prüfbar): "+strings.Join(e.OhneAdresse, ", "))
	}
	return strings.Join(teile, "; ")
}

// smtpAuswerten verbindet sich je Prüfziel mit dessen erster Adresse der Familie.
func (p *runner) smtpAuswerten(ctx context.Context, targets []smtpTarget, name string, src netip.Addr, v6 bool,
	gruss func(context.Context, netip.Addr, netip.Addr) error) smtpErgebnis {
	var e smtpErgebnis
	for _, t := range targets {
		var dst netip.Addr
		for _, a := range t.addrs {
			if a.Is6() == v6 && !a.Is4In6() {
				dst = a
				break
			}
		}
		if !dst.IsValid() {
			e.OhneAdresse = append(e.OhneAdresse, t.label)
			continue
		}
		p.activity("Port 25 ausgehend (" + name + ") zu " + t.label)
		if err := gruss(ctx, src, dst); err != nil {
			e.Fehlgeschlagen = append(e.Fehlgeschlagen, t.label)
		} else {
			e.OK = append(e.OK, t.label)
		}
	}
	return e
}

// checkSMTP prüft ausgehendes TCP 25. Zwingend für den Mailbetrieb ist der
// Nachweis über IPv4, weil der Versand IPv4 bevorzugt (SPEC.md 9.2, 15.5);
// das Ergebnis über IPv6 wird nur angezeigt.
func (p *runner) checkSMTP(ctx context.Context) {
	targets := p.smtpTargets(ctx)
	v4 := p.smtpAuswerten(ctx, targets, "IPv4", p.facts.IPv4, false, smtpGreeting)
	p.facts.SMTP.OutV4 = v4.Nachgewiesen()
	if v4.Nachgewiesen() {
		p.ok(bMail, "Port 25 ausgehend (IPv4)", v4.Beobachtung("IPv4"))
	} else {
		abhilfe := []string{
			"Viele Anbieter sperren ausgehenden Port 25 für neue Konten; die Freigabe beim Anbieter beantragen (bei Hetzner: Support-Anfrage „Port 25 freischalten“).",
			"Ist die Freigabe schon erteilt, die Firewall des Anbieters auf ausgehende Sperren für TCP 25 prüfen.",
		}
		if len(v4.OK)+len(v4.Fehlgeschlagen) < smtpMinSuccess {
			abhilfe = []string{"Zu wenige Prüfziele waren auflösbar. Den lokalen Resolver prüfen (sudo familienwoelkchen diagnose unbound) und die Prüfung später wiederholen."}
		}
		abhilfe = append(abhilfe, "Die Installation läuft weiter. Mailempfang und -versand bleiben inaktiv, bis Port 25 in beide Richtungen nachgewiesen ist; die Prüfung lässt sich später in der Mailverwaltung wiederholen.")
		p.warn(Result{Code: "PF_SMTP_AUSGEHEND", Bereich: bMail, Voraussetzung: "Port 25 ausgehend (IPv4)",
			Beobachtet: v4.Beobachtung("IPv4"),
			Soll:       fmt.Sprintf("SMTP-Begrüßung von mindestens %d unabhängigen Mailservern über IPv4", smtpMinSuccess),
			Abhilfe:    abhilfe})
	}
	if p.in.IPv6 == "ja" {
		v6 := p.smtpAuswerten(ctx, targets, "IPv6", p.facts.IPv6, true, smtpGreeting)
		p.facts.SMTP.OutV6 = len(v6.OK) > 0
		// Ein Hinweis nur, wenn eine IPv6-Verbindung gescheitert ist; ohne
		// Prüfziel mit IPv6-Adresse gibt es nichts zu sagen.
		switch {
		case len(v6.Fehlgeschlagen) > 0:
			p.hint(bMail, "Port 25 ausgehend (IPv6, nur Anzeige)",
				v6.Beobachtung("IPv6")+". Der Versand nutzt IPv4 und IPv6 nur für Ziele ohne IPv4; dieses Ergebnis hält den Mailbetrieb nicht an")
		case len(v6.OK) > 0:
			p.ok(bMail, "Port 25 ausgehend (IPv6)", v6.Beobachtung("IPv6"))
		}
	}
	// Eingehend: lokal bindbar; den externen Nachweis liefert erst die Testmail.
	bindOK := true
	eigene := []netip.Addr{p.facts.IPv4}
	if p.in.IPv6 == "ja" {
		eigene = append(eigene, p.facts.IPv6)
	}
	if p.in.EigeneMail {
		// Postfix dieser Installation hält Port 25; den Nachweis in beide
		// Richtungen führt der Maildienst (Selbsttest „Mail – Port 25“).
		p.facts.SMTP.InBindable = true
		p.ok(bMail, "Port 25 eingehend", "vom Maildienst dieser Installation geöffnet; den Nachweis zeigt die Mailprüfung")
		return
	}
	for _, a := range eigene {
		l, err := net.Listen("tcp", netip.AddrPortFrom(a, 25).String())
		if err != nil {
			bindOK = false
			continue
		}
		l.Close()
	}
	p.facts.SMTP.InBindable = bindOK
	if !bindOK {
		p.warn(Result{Code: "PF_SMTP_EINGEHEND_BIND", Bereich: bMail, Voraussetzung: "Port 25 eingehend",
			Beobachtet: "Port 25 lässt sich auf der eigenen Adresse nicht öffnen",
			Soll:       "Port 25 auf der öffentlichen Adresse frei",
			Abhilfe: []string{
				"Einen fremden Mailserver entfernen (etwa „apt purge exim4-base“).",
				"Mailempfang und -versand bleiben bis zum Nachweis inaktiv.",
			}})
		return
	}
	p.warn(Result{Code: "PF_SMTP_EINGEHEND_OFFEN", Bereich: bMail, Voraussetzung: "Port 25 eingehend",
		Beobachtet: "lokal frei; die Erreichbarkeit von außen ist noch nicht nachgewiesen",
		Soll:       "eingehende Verbindungen auf Port 25 kommen am Server an",
		Abhilfe: []string{
			"In der Firewall des Anbieters eingehend TCP 25 erlauben.",
			"Den Nachweis liefert eine Testmail an die Prüfadresse, die die Mailverwaltung nach der Installation anbietet.",
			"Bis dahin bleiben Mailempfang und -versand inaktiv; die übrige Installation läuft normal.",
		}})
}
