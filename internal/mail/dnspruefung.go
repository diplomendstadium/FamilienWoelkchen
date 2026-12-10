package mail

import (
	"context"
	"crypto"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"strings"

	"github.com/miekg/dns"
)

// DNS-Prüfung je Maildomain (SPEC.md 15.1): MX, SPF, DKIM und DMARC
// entscheiden über die Annahme, der TXT-Nachweis über die Domainkontrolle
// weiterer Domains. PTR und der Name des Mailservers sind Hinweise.

// Zustände eines Eintrags.
const (
	DNSOK      = "ok"
	DNSFehlt   = "fehlt"
	DNSFalsch  = "falsch"
	DNSHinweis = "hinweis"
	DNSFremd   = "anderer_server"
	DNSOffen   = "nicht_pruefbar"
	// DNSUngeprueft: noch keine Prüfung gelaufen.
	DNSUngeprueft = "ungeprueft"
)

// DNSEintrag ist ein geprüfter Eintrag mit Sollwert.
type DNSEintrag struct {
	Art     string   `json:"art"`
	Name    string   `json:"name"`
	Typ     string   `json:"typ"`
	Soll    string   `json:"soll"`
	Ist     []string `json:"ist,omitempty"`
	Zustand string   `json:"zustand"`
	Text    string   `json:"text,omitempty"`
	// Host ist der Name für das Feld „Host“ der meisten DNS-Anbieter
	// (ohne die Domain, „@“ für die Domain selbst; leer bei PTR).
	Host string `json:"host,omitempty"`
	// Pflicht: entscheidet über die Annahme.
	Pflicht bool `json:"pflicht"`
}

// DNSErgebnis ist das Ergebnis einer Prüfung.
type DNSErgebnis struct {
	Eintraege []DNSEintrag `json:"eintraege"`
	// OK: alle Pflichteinträge bestanden.
	OK bool `json:"ok"`
	// Nachweis: TXT-Nachweis gefunden (nur weitere Domains).
	Nachweis bool `json:"nachweis"`
	// Unvollstaendig: mindestens eine Abfrage scheiterte vorübergehend;
	// der bisherige Annahmestatus bleibt dann bestehen.
	Unvollstaendig bool `json:"unvollstaendig"`
	// MXFremd: der MX zeigt auf einen anderen Mailserver.
	MXFremd bool `json:"mx_fremd"`
	// Autoconfig: autoconfig.DOMAIN zeigt nur auf diesen Server (nur
	// weitere Domains; optional, entscheidet nicht über die Annahme).
	Autoconfig bool `json:"autoconfig,omitempty"`
}

// NachweisName ist der Name des TXT-Nachweises.
func NachweisName(domain string) string { return "_familienwoelkchen." + domain }

// NachweisWert ist der Inhalt des TXT-Nachweises.
func NachweisWert(token string) string { return "familienwoelkchen-nachweis=" + token }

// DKIMName ist der Name des DKIM-Eintrags.
func DKIMName(selektor, domain string) string { return selektor + "._domainkey." + domain }

// dkimSchluessel liest den privaten Schlüssel (PEM, PKCS#8).
func dkimSchluessel(schluesselPEM string) (crypto.Signer, error) {
	b, _ := pem.Decode([]byte(schluesselPEM))
	if b == nil {
		return nil, errors.New("DKIM-Schlüssel unlesbar")
	}
	k, err := x509.ParsePKCS8PrivateKey(b.Bytes)
	if err != nil {
		return nil, err
	}
	pk, ok := k.(crypto.Signer)
	if !ok {
		return nil, errors.New("DKIM-Schlüssel ohne öffentlichen Teil")
	}
	return pk, nil
}

// DKIMWert liefert den TXT-Inhalt zum privaten Schlüssel (PEM, PKCS#8).
func DKIMWert(schluesselPEM string) (string, error) {
	pk, err := dkimSchluessel(schluesselPEM)
	if err != nil {
		return "", err
	}
	der, err := x509.MarshalPKIXPublicKey(pk.Public())
	if err != nil {
		return "", err
	}
	return "v=DKIM1; k=rsa; p=" + base64.StdEncoding.EncodeToString(der), nil
}

// SPFSoll und DMARCSoll sind die empfohlenen Werte.
func SPFSoll(haupt string) string { return "v=spf1 a:" + Hostname(haupt) + " -all" }

const DMARCSoll = "v=DMARC1; p=reject; adkim=s; aspf=s"

// DNSPruefer prüft die Einträge einer Domain.
type DNSPruefer struct {
	DNS   DNSAbfrage
	Haupt string
	IPv4  string
	IPv6  string
}

var errVoruebergehend = errors.New("DNS-Abfrage vorübergehend gescheitert")

// abfrage liefert die Antworten eines Typs; NXDOMAIN und NODATA sind leer.
func (p *DNSPruefer) abfrage(ctx context.Context, name string, typ uint16) ([]dns.RR, error) {
	m, err := p.DNS(ctx, dns.Fqdn(name), typ)
	if err != nil {
		return nil, errVoruebergehend
	}
	switch m.Rcode {
	case dns.RcodeSuccess:
	case dns.RcodeNameError:
		return nil, nil
	default:
		return nil, errVoruebergehend
	}
	var out []dns.RR
	for _, rr := range m.Answer {
		if rr.Header().Rrtype == typ {
			out = append(out, rr)
		}
	}
	return out, nil
}

func (p *DNSPruefer) txt(ctx context.Context, name string) ([]string, error) {
	rrs, err := p.abfrage(ctx, name, dns.TypeTXT)
	var out []string
	for _, rr := range rrs {
		out = append(out, strings.Join(rr.(*dns.TXT).Txt, ""))
	}
	return out, err
}

// Pruefen prüft eine Domain.
func (p *DNSPruefer) Pruefen(ctx context.Context, d Domain) DNSErgebnis {
	var e DNSErgebnis
	mailHost := Hostname(p.Haupt)
	pflichtOK := true
	add := func(x DNSEintrag, err error) {
		if err != nil {
			x.Zustand, x.Text = DNSOffen, "Abfrage vorübergehend gescheitert; die nächste Prüfung wiederholt sie."
			e.Unvollstaendig = true
		}
		if x.Pflicht && x.Zustand != DNSOK && x.Zustand != DNSHinweis {
			pflichtOK = false
		}
		e.Eintraege = append(e.Eintraege, x)
	}

	if !d.Primaer {
		x := DNSEintrag{Art: "Nachweis", Name: NachweisName(d.Name), Typ: "TXT", Soll: NachweisWert(d.Token), Pflicht: true}
		ist, err := p.txt(ctx, x.Name)
		x.Ist = ist
		x.Zustand, x.Text = DNSFehlt, "Weist nach, dass die Domain dir gehört. Nach dem Nachweis darf der Eintrag bleiben oder entfernt werden."
		for _, t := range ist {
			if t == x.Soll {
				x.Zustand, e.Nachweis = DNSOK, true
			}
		}
		if d.Verifiziert && x.Zustand != DNSOK && err == nil {
			x.Zustand, x.Text = DNSOK, "Nachweis bereits erbracht."
		}
		add(x, err)
	}

	// MX
	{
		x := DNSEintrag{Art: "MX", Name: d.Name, Typ: "MX", Soll: "10 " + mailHost, Pflicht: true}
		rrs, err := p.abfrage(ctx, d.Name, dns.TypeMX)
		eigen, fremd := 0, 0
		for _, rr := range rrs {
			mx := rr.(*dns.MX)
			h := strings.ToLower(strings.TrimSuffix(mx.Mx, "."))
			x.Ist = append(x.Ist, fmt.Sprintf("%d %s", mx.Preference, h))
			if h == mailHost {
				eigen++
			} else {
				fremd++
			}
		}
		switch {
		case len(rrs) == 0:
			x.Zustand = DNSFehlt
		case fremd > 0 && eigen == 0:
			x.Zustand, e.MXFremd = DNSFremd, true
			x.Text = "Der MX zeigt auf einen anderen Mailserver. Eine Umstellung beendet die Zustellung dorthin."
		case fremd > 0:
			x.Zustand, x.Text = DNSFalsch, "Neben "+mailHost+" stehen weitere MX-Einträge; Mails landen dann teils woanders."
		default:
			x.Zustand = DNSOK
		}
		add(x, err)
	}

	// SPF
	{
		x := DNSEintrag{Art: "SPF", Name: d.Name, Typ: "TXT", Soll: SPFSoll(p.Haupt), Pflicht: true}
		ist, err := p.txt(ctx, d.Name)
		var spf []string
		for _, t := range ist {
			if lt := strings.ToLower(strings.TrimSpace(t)); lt == "v=spf1" || strings.HasPrefix(lt, "v=spf1 ") {
				spf = append(spf, t)
			}
		}
		x.Ist = spf
		switch len(spf) {
		case 0:
			x.Zustand = DNSFehlt
		case 1:
			x.Zustand, x.Text = p.spfBewerten(spf[0])
			if lt := strings.ToLower(spf[0]); lt != "v=spf1" && !strings.HasPrefix(lt, "v=spf1 ") {
				// RFC 7208 4.5: Empfänger erkennen den Eintrag sonst nicht.
				x.Zustand, x.Text = DNSFalsch, "Der Eintrag muss genau mit „v=spf1“ beginnen; das Leerzeichen davor entfernen."
			}
		default:
			x.Zustand, x.Text = DNSFalsch, "Mehrere SPF-Einträge sind ungültig; zu einem zusammenfassen."
		}
		add(x, err)
	}

	// DKIM
	{
		soll, kerr := DKIMWert(d.DKIMSchluessel)
		x := DNSEintrag{Art: "DKIM", Name: DKIMName(d.Selektor, d.Name), Typ: "TXT", Soll: soll, Pflicht: true}
		ist, err := p.txt(ctx, x.Name)
		x.Ist = ist
		x.Zustand = DNSFehlt
		if kerr != nil {
			x.Zustand, x.Text = DNSFalsch, "Eigener DKIM-Schlüssel unlesbar."
		}
		for _, t := range ist {
			if dkimP(t) != "" && dkimP(t) == dkimP(soll) {
				x.Zustand, x.Text = DNSOK, ""
				break
			}
			x.Zustand, x.Text = DNSFalsch, "Der Eintrag enthält einen anderen Schlüssel."
		}
		add(x, err)
	}

	// DMARC
	{
		x := DNSEintrag{Art: "DMARC", Name: "_dmarc." + d.Name, Typ: "TXT", Soll: DMARCSoll, Pflicht: true}
		ist, err := p.txt(ctx, x.Name)
		var dm []string
		for _, t := range ist {
			if v, _ := tags(t)["v"]; strings.EqualFold(v, "DMARC1") {
				dm = append(dm, t)
			}
		}
		x.Ist = dm
		switch len(dm) {
		case 0:
			x.Zustand = DNSFehlt
		case 1:
			switch strings.ToLower(tags(dm[0])["p"]) {
			case "reject":
				x.Zustand = DNSOK
			case "quarantine":
				x.Zustand, x.Text = DNSHinweis, "p=quarantine reicht; p=reject schützt besser vor gefälschten Absendern."
			default:
				x.Zustand, x.Text = DNSFalsch, "Ohne p=reject oder p=quarantine schützt DMARC nicht."
			}
			if !dmarcBeginnRichtig(dm[0]) {
				// RFC 7489 6.6.3: Empfänger verwerfen Einträge, die nicht mit
				// v=DMARC1 beginnen; der Schutz wäre unbemerkt weg.
				x.Zustand, x.Text = DNSFalsch, "Der Eintrag muss genau mit „v=DMARC1;“ beginnen; Empfänger verwerfen ihn sonst. Leerzeichen oder Zeichen davor entfernen."
			}
		default:
			x.Zustand, x.Text = DNSFalsch, "Mehrere DMARC-Einträge sind ungültig."
		}
		add(x, err)
	}

	if !d.Primaer {
		add(p.autoconfig(ctx, d.Name, &e))
	}

	if d.Primaer {
		// Hinweise: Name des Mailservers und Rückwärtsauflösung (HELO).
		for _, a := range []struct {
			typ  uint16
			ip   string
			name string
		}{{dns.TypeA, p.IPv4, "A"}, {dns.TypeAAAA, p.IPv6, "AAAA"}} {
			if a.ip == "" {
				continue
			}
			x := DNSEintrag{Art: "Mailserver", Name: mailHost, Typ: a.name, Soll: a.ip}
			rrs, err := p.abfrage(ctx, mailHost, a.typ)
			x.Zustand = DNSFehlt
			for _, rr := range rrs {
				var ip string
				switch r := rr.(type) {
				case *dns.A:
					ip = r.A.String()
				case *dns.AAAA:
					ip = r.AAAA.String()
				}
				x.Ist = append(x.Ist, ip)
				if gleicheIP(ip, a.ip) {
					x.Zustand = DNSOK
				} else if x.Zustand != DNSOK {
					x.Zustand = DNSFalsch
				}
			}
			add(x, err)

			r, _ := dns.ReverseAddr(a.ip)
			y := DNSEintrag{Art: "PTR", Name: a.ip, Typ: "PTR", Soll: mailHost,
				Text: "Rückwärtsauflösung beim Serveranbieter einstellen; viele Empfänger prüfen sie."}
			ptr, err := p.abfrage(ctx, r, dns.TypePTR)
			y.Zustand = DNSHinweis
			for _, rr := range ptr {
				h := strings.ToLower(strings.TrimSuffix(rr.(*dns.PTR).Ptr, "."))
				y.Ist = append(y.Ist, h)
				if h == mailHost {
					y.Zustand, y.Text = DNSOK, ""
				}
			}
			add(y, err)
		}
	}
	p.hostFelder(ctx, d.Name, &e)
	e.OK = pflichtOK && !e.MXFremd
	if !d.Primaer && !d.Verifiziert && !e.Nachweis {
		e.OK = false
	}
	return e
}

// HostFeld ist name, wie ihn die meisten DNS-Anbieter im Feld „Host“
// erwarten: ohne die Domain am Ende, „@“ für die Domain selbst. Leer, wenn
// name nicht zur Domain gehört.
func HostFeld(name, domain string) string {
	switch {
	case name == domain:
		return "@"
	case strings.HasSuffix(name, "."+domain):
		return strings.TrimSuffix(name, "."+domain)
	}
	return ""
}

// HostFelderSetzen ergänzt das Host-Feld (für ältere gespeicherte Ergebnisse).
func (e *DNSErgebnis) HostFelderSetzen(domain string) {
	for i := range e.Eintraege {
		if e.Eintraege[i].Host == "" {
			e.Eintraege[i].Host = HostFeld(e.Eintraege[i].Name, domain)
		}
	}
}

// doppeltTyp ist der Abfragetyp, unter dem ein fehlender Eintrag mit
// doppelter Domain gesucht wird (CNAME: über die Adresse dahinter).
var doppeltTyp = map[string]uint16{"TXT": dns.TypeTXT, "MX": dns.TypeMX, "CNAME": dns.TypeA, "A": dns.TypeA, "AAAA": dns.TypeAAAA}

// hostFelder setzt das Host-Feld und sucht fehlende Einträge unter dem
// Namen mit doppelter Domain (NAME.DOMAIN.DOMAIN): Das entsteht, wenn im
// Feld „Host“ der vollständige Name steht und der Anbieter die Domain noch
// einmal anhängt. Diese Zusatzabfragen ändern keinen Zustand.
func (p *DNSPruefer) hostFelder(ctx context.Context, domain string, e *DNSErgebnis) {
	for i := range e.Eintraege {
		x := &e.Eintraege[i]
		x.Host = HostFeld(x.Name, domain)
		fehlt := x.Zustand == DNSFehlt || (x.Art == "Autoconfig" && x.Zustand == DNSHinweis && len(x.Ist) == 0)
		typ, ok := doppeltTyp[x.Typ]
		if x.Host == "" || !fehlt || !ok {
			continue
		}
		doppelt := x.Name + "." + domain
		if rrs, err := p.abfrage(ctx, doppelt, typ); err != nil || len(rrs) == 0 {
			continue
		}
		soll := "„" + x.Host + "“"
		if x.Host == "@" {
			soll = "„@“ (oder das Feld leer lassen)"
		}
		x.Text = "Der Eintrag steht unter " + doppelt + ", die Domain also doppelt. Beim DNS-Anbieter im Feld „Host“ nur " +
			soll + " eintragen; die Domain hängt der Anbieter selbst an."
	}
}

// autoconfigText erklärt den optionalen Eintrag.
const autoconfigText = "Optional: Damit richtet Thunderbird Postfächer dieser Domain allein aus Adresse und Passwort ein. Ersatzweise A/AAAA mit den Adressen des Servers."

// autoconfig prüft den optionalen Namen autoconfig.DOMAIN: Alle Adressen
// (A und AAAA, auch über CNAME) müssen diesem Server gehören, sonst
// scheitert die Zertifikatsprüfung über TLS-ALPN-01.
func (p *DNSPruefer) autoconfig(ctx context.Context, domain string, e *DNSErgebnis) (DNSEintrag, error) {
	x := DNSEintrag{Art: "Autoconfig", Name: AutoconfigName(domain), Typ: "CNAME", Soll: Hostname(p.Haupt)}
	treffer, falsch := 0, false
	var fehler error
	for _, a := range []struct {
		typ uint16
		ip  string
	}{{dns.TypeA, p.IPv4}, {dns.TypeAAAA, p.IPv6}} {
		rrs, err := p.abfrage(ctx, x.Name, a.typ)
		if err != nil {
			fehler = err
			continue
		}
		for _, rr := range rrs {
			var ip string
			switch r := rr.(type) {
			case *dns.A:
				ip = r.A.String()
			case *dns.AAAA:
				ip = r.AAAA.String()
			}
			x.Ist = append(x.Ist, ip)
			if a.ip != "" && gleicheIP(ip, a.ip) {
				treffer++
			} else {
				falsch = true
			}
		}
	}
	switch {
	case treffer > 0 && !falsch:
		x.Zustand, x.Text = DNSOK, "Thunderbird findet die Einstellungen selbst."
		e.Autoconfig = fehler == nil
	case len(x.Ist) == 0:
		x.Zustand, x.Text = DNSHinweis, autoconfigText
	default:
		x.Zustand, x.Text = DNSFalsch, "Zeigt nicht nur auf diesen Server; so gibt es kein Zertifikat dafür. Eintrag korrigieren oder entfernen."
	}
	return x, fehler
}

// Sollwerte liefert die Pflichteinträge ohne Prüfung (vor der ersten).
func (p *DNSPruefer) Sollwerte(d Domain) []DNSEintrag {
	var out []DNSEintrag
	if !d.Primaer {
		out = append(out, DNSEintrag{Art: "Nachweis", Name: NachweisName(d.Name), Typ: "TXT", Soll: NachweisWert(d.Token), Pflicht: true})
	}
	dkim, _ := DKIMWert(d.DKIMSchluessel)
	out = append(out,
		DNSEintrag{Art: "MX", Name: d.Name, Typ: "MX", Soll: "10 " + Hostname(p.Haupt), Pflicht: true},
		DNSEintrag{Art: "SPF", Name: d.Name, Typ: "TXT", Soll: SPFSoll(p.Haupt), Pflicht: true},
		DNSEintrag{Art: "DKIM", Name: DKIMName(d.Selektor, d.Name), Typ: "TXT", Soll: dkim, Pflicht: true},
		DNSEintrag{Art: "DMARC", Name: "_dmarc." + d.Name, Typ: "TXT", Soll: DMARCSoll, Pflicht: true})
	if !d.Primaer {
		out = append(out, DNSEintrag{Art: "Autoconfig", Name: AutoconfigName(d.Name), Typ: "CNAME", Soll: Hostname(p.Haupt), Text: autoconfigText})
	}
	for i := range out {
		out[i].Zustand = DNSUngeprueft
		out[i].Host = HostFeld(out[i].Name, d.Name)
	}
	return out
}

func gleicheIP(a, b string) bool {
	x, err1 := netip.ParseAddr(a)
	y, err2 := netip.ParseAddr(b)
	return err1 == nil && err2 == nil && x == y
}

// spfBewerten prüft, ob der Eintrag diesen Server direkt erlaubt und alle
// anderen abweist. include: wird nicht verfolgt.
func (p *DNSPruefer) spfBewerten(t string) (string, string) {
	host := Hostname(p.Haupt)
	erlaubt, all := false, ""
	for _, f := range strings.Fields(strings.ToLower(t))[1:] {
		q := strings.TrimLeft(f, "+")
		switch {
		case q == "a:"+host, q == "mx", q == "mx:"+p.Haupt:
			erlaubt = true
		case strings.HasPrefix(q, "ip4:") && p.IPv4 != "" && (q == "ip4:"+p.IPv4 || q == "ip4:"+p.IPv4+"/32"):
			erlaubt = true
		case strings.HasPrefix(q, "ip6:") && p.IPv6 != "" && (gleicheIP(strings.TrimSuffix(q[4:], "/128"), p.IPv6)):
			erlaubt = true
		case strings.HasSuffix(f, "all"):
			all = f
		case strings.HasPrefix(f, "redirect="):
			all = f
		}
	}
	switch {
	case !erlaubt:
		return DNSFalsch, "Der Eintrag erlaubt diesen Server nicht direkt; „a:" + host + "“ ergänzen."
	case all == "-all":
		return DNSOK, ""
	case all == "~all":
		return DNSHinweis, "„~all“ reicht; „-all“ ist strenger."
	default:
		return DNSFalsch, "Der Eintrag muss mit „-all“ enden."
	}
}

// dmarcBeginnRichtig: RFC 7489 6.4 – der Eintrag beginnt mit dem Versionstag
// (nur Leerraum um das Gleichheitszeichen ist erlaubt, nicht davor).
var dmarcBeginn = regexp.MustCompile(`^v[ \t]*=[ \t]*DMARC1[ \t]*(;|$)`)

func dmarcBeginnRichtig(t string) bool { return dmarcBeginn.MatchString(t) }

// tags zerlegt „k=v; k=v“ (DKIM, DMARC).
func tags(t string) map[string]string {
	m := map[string]string{}
	for _, f := range strings.Split(t, ";") {
		k, v, ok := strings.Cut(f, "=")
		if ok {
			m[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
		}
	}
	return m
}

func dkimP(t string) string {
	return strings.Join(strings.Fields(tags(t)["p"]), "")
}
