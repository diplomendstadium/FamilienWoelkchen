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

func (p *runner) checkSMTP(ctx context.Context) {
	targets := p.smtpTargets(ctx)
	fams := []struct {
		name string
		src  netip.Addr
		v6   bool
	}{{"IPv4", p.facts.IPv4, false}}
	if p.in.IPv6 == "ja" {
		fams = append(fams, struct {
			name string
			src  netip.Addr
			v6   bool
		}{"IPv6", p.facts.IPv6, true})
	}
	for _, f := range fams {
		var okList, badList []string
		for _, t := range targets {
			for _, a := range t.addrs {
				if a.Is6() != f.v6 {
					continue
				}
				p.activity("Port 25 ausgehend (" + f.name + ") zu " + t.label)
				if err := smtpGreeting(ctx, f.src, a); err != nil {
					badList = append(badList, t.label)
				} else {
					okList = append(okList, t.label)
				}
			}
		}
		if len(okList) >= smtpMinSuccess {
			if f.v6 {
				p.facts.SMTP.OutV6 = true
			} else {
				p.facts.SMTP.OutV4 = true
			}
			p.ok(bMail, "Port 25 ausgehend ("+f.name+")", "Verbindung zu "+strings.Join(okList, ", "))
			continue
		}
		obs := fmt.Sprintf("Verbindung nur zu %d von %d Prüfzielen möglich", len(okList), len(okList)+len(badList))
		if len(badList) > 0 {
			obs += "; ohne Verbindung: " + strings.Join(badList, ", ")
		}
		p.warn(Result{Code: "PF_SMTP_AUSGEHEND", Bereich: bMail, Voraussetzung: "Port 25 ausgehend (" + f.name + ")",
			Beobachtet: obs,
			Soll:       fmt.Sprintf("TCP-Verbindung auf Port 25 zu mindestens %d unabhängigen Mailservern über %s", smtpMinSuccess, f.name),
			Abhilfe: []string{
				"Viele Anbieter sperren ausgehenden Port 25 für neue Konten; die Freigabe beim Anbieter beantragen (bei Hetzner: Support-Anfrage „Port 25 freischalten“).",
				"Ist die Freigabe schon erteilt, die Firewall des Anbieters auf ausgehende Sperren für TCP 25 prüfen.",
				"Die Installation läuft weiter. Mailempfang und -versand bleiben inaktiv, bis Port 25 in beide Richtungen nachgewiesen ist; die Prüfung lässt sich später in der Mailverwaltung wiederholen.",
			}})
	}
	// Eingehend: lokal bindbar; den externen Nachweis liefert erst die Testmail.
	bindOK := true
	for _, f := range fams {
		l, err := net.Listen("tcp", netip.AddrPortFrom(f.src, 25).String())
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
