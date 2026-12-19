package preflight

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"sort"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/labor"
	"github.com/miekg/dns"
)

const bDomain = "Domain und DNS"

// Resolver fragt den validierenden lokalen Resolver.
type Resolver struct {
	addr string
	c    *dns.Client
}

// NewResolver erzeugt einen Client für addr (IP:Port).
func NewResolver(addr string) *Resolver {
	return &Resolver{addr: addr, c: &dns.Client{Timeout: 8 * time.Second}}
}

// Ping meldet, ob der Resolver antwortet.
func (r *Resolver) Ping() bool {
	m := new(dns.Msg)
	m.SetQuestion(".", dns.TypeNS)
	m.RecursionDesired = false
	_, _, err := r.c.Exchange(m, r.addr)
	return err == nil
}

// Query stellt eine Anfrage mit DO-Bit; cd setzt das Checking-Disabled-Bit.
func (r *Resolver) Query(ctx context.Context, name string, qtype uint16, cd bool) (*dns.Msg, error) {
	m := new(dns.Msg)
	m.SetQuestion(dns.Fqdn(name), qtype)
	m.RecursionDesired = true
	m.CheckingDisabled = cd
	m.SetEdns0(4096, true)
	var last error
	for attempt := 0; attempt < 2; attempt++ {
		resp, _, err := r.c.ExchangeContext(ctx, m, r.addr)
		if err == nil && resp.Truncated {
			tc := &dns.Client{Net: "tcp", Timeout: r.c.Timeout}
			resp, _, err = tc.ExchangeContext(ctx, m, r.addr)
		}
		if err == nil {
			return resp, nil
		}
		last = err
	}
	return nil, last
}

// Fehlerklassen einer Namensauflösung.
var (
	errNX        = errors.New("Name existiert nicht (NXDOMAIN)")
	errBogus     = errors.New("DNSSEC-Prüfung fehlgeschlagen (Signaturen ungültig oder Kette unterbrochen)")
	errServFail  = errors.New("die Nameserver der Domain antworten nicht korrekt (Delegation ausstehend oder fehlerhaft)")
	errTimeout   = errors.New("der lokale Resolver antwortet nicht")
	errCNAMELoop = errors.New("CNAME-Kette zu lang oder zirkulär")
)

// lookup löst name für qtype auf, folgt CNAME-Ketten (höchstens 8 Glieder)
// und liefert Adressen, die Kette und eine Fehlerklasse.
func (r *Resolver) lookup(ctx context.Context, name string, qtype uint16) (addrs []netip.Addr, chain []string, err error) {
	cur := dns.Fqdn(strings.ToLower(name))
	seen := map[string]bool{}
	for hop := 0; hop < 9; hop++ {
		if seen[cur] {
			return nil, chain, errCNAMELoop
		}
		seen[cur] = true
		resp, err := r.Query(ctx, cur, qtype, false)
		if err != nil {
			return nil, chain, errTimeout
		}
		switch resp.Rcode {
		case dns.RcodeSuccess:
		case dns.RcodeNameError:
			return nil, chain, errNX
		case dns.RcodeServerFailure:
			if cdResp, err := r.Query(ctx, cur, qtype, true); err == nil && cdResp.Rcode != dns.RcodeServerFailure {
				return nil, chain, errBogus
			}
			return nil, chain, errServFail
		default:
			return nil, chain, fmt.Errorf("Resolverantwort %s", dns.RcodeToString[resp.Rcode])
		}
		// Die Antwort enthält die Kette ab cur: zuerst den CNAMEs folgen, dann
		// nur die Adressen des letzten Kettenglieds sammeln.
		target := cur
		for {
			next := ""
			for _, rr := range resp.Answer {
				if c, ok := rr.(*dns.CNAME); ok && strings.EqualFold(c.Hdr.Name, target) {
					next = strings.ToLower(c.Target)
				}
			}
			if next == "" {
				break
			}
			chain = append(chain, strings.TrimSuffix(next, "."))
			if len(chain) > 8 || seen[next] {
				return nil, chain, errCNAMELoop
			}
			seen[next] = true
			target = next
		}
		for _, rr := range resp.Answer {
			if !strings.EqualFold(rr.Header().Name, target) {
				continue
			}
			var a netip.Addr
			switch v := rr.(type) {
			case *dns.A:
				if qtype == dns.TypeA {
					a, _ = netip.AddrFromSlice(v.A.To4())
				}
			case *dns.AAAA:
				if qtype == dns.TypeAAAA {
					a, _ = netip.AddrFromSlice(v.AAAA)
				}
			}
			if a.IsValid() && !containsAddr(addrs, a) {
				addrs = append(addrs, a)
			}
		}
		if len(addrs) > 0 || target == cur {
			sort.Slice(addrs, func(i, j int) bool { return addrs[i].Less(addrs[j]) })
			return addrs, chain, nil
		}
		// Kette ohne Endglied in der Antwort: das Endglied selbst abfragen.
		delete(seen, target)
		cur = target
	}
	return nil, chain, errCNAMELoop
}

// Hostnames liefert die zu prüfenden Namen; lernen. nur bei der
// Erstinstallation mit Lernspielen (SPEC.md 10.5).
func Hostnames(domain string, nextcloud, etherpad, lernen bool, weitere ...string) []string {
	names := []string{domain, "www." + domain}
	if nextcloud {
		names = append(names, "cloud."+domain)
	}
	names = append(names, "mail."+domain, "vpn."+domain, "admin."+domain)
	if etherpad {
		names = append(names, "pad."+domain)
	}
	if lernen {
		names = append(names, "lernen."+domain)
	}
	return append(names, weitere...)
}

// ValidDomain prüft die Hauptdomain syntaktisch (LDH, mindestens zwei Labels).
func ValidDomain(d string) bool {
	if len(d) > 200 || strings.Count(d, ".") < 1 || strings.HasSuffix(d, ".") {
		return false
	}
	for _, l := range strings.Split(d, ".") {
		if len(l) == 0 || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
			return false
		}
		for _, c := range l {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}

func (p *runner) checkResolver(ctx context.Context) bool {
	resp, err := p.res.Query(ctx, ".", dns.TypeSOA, false)
	if err == nil && resp.Rcode == dns.RcodeSuccess && resp.AuthenticatedData {
		p.ok(bDomain, "Lokaler validierender Resolver", "DNSSEC-Validierung aktiv ("+p.env.Art()+")")
		return true
	}
	obs := "der Resolver antwortet nicht"
	if err == nil {
		obs = "die Antwort ist nicht DNSSEC-validiert"
	}
	p.fail(Result{Code: "PF_DNS_RESOLVER", Bereich: bDomain, Voraussetzung: "Lokaler validierender Resolver",
		Beobachtet: obs,
		Soll:       "unbound löst rekursiv mit DNSSEC-Validierung über die autoritativen Nameserver auf",
		Abhilfe: []string{
			"Ausgehende DNS-Anfragen (UDP und TCP Port 53) zu beliebigen Nameservern im Internet erlauben; eine Firewall des Anbieters darf sie nicht auf dessen Resolver beschränken.",
			"Es gibt bewusst keinen Ausweichweg über den Resolver des Anbieters (SPEC.md 6.1).",
		}})
	return false
}

func (p *runner) checkTime(ctx context.Context) {
	off, err := p.env.ClockOffset(ctx, p.beat)
	switch {
	case err != nil:
		p.fail(Result{Code: "PF_ZEIT_NTS", Bereich: bDomain, Voraussetzung: "NTS-gesicherte Zeit",
			Beobachtet: err.Error(),
			Soll:       "mindestens eine der NTS-Zeitquellen " + strings.Join(NTSServers, ", ") + " ist erreichbar und authentisiert",
			Abhilfe: []string{
				"Ausgehend TCP 4460 (NTS-Schlüsselaustausch) und UDP 123 (NTP) erlauben.",
				"Unauthentisiertes NTP ist kein Ausweichweg.",
			}})
	case math_abs(off) > maxClockOffset:
		p.fail(Result{Code: "PF_ZEIT_ABWEICHUNG", Bereich: bDomain, Voraussetzung: "NTS-gesicherte Zeit",
			Beobachtet: fmt.Sprintf("die Systemuhr weicht um %.1f Sekunden von der NTS-Zeit ab", off),
			Soll:       fmt.Sprintf("Abweichung höchstens %.0f Sekunde", maxClockOffset),
			Abhilfe: []string{
				"Die Uhr mit „timedatectl set-ntp true“ synchronisieren lassen und eine Minute warten.",
				"Alternativ die Zeit einmalig stellen: date -u -s 'JJJJ-MM-TT hh:mm:ss'.",
				"Nach der Installation hält chrony die Uhr ausschließlich über NTS aktuell.",
			}})
	default:
		p.ok(bDomain, "NTS-gesicherte Zeit", fmt.Sprintf("Abweichung %.3f s gegenüber NTS-Quellen", off))
	}
}

func math_abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

// checkDomain prüft alle benötigten Namen. Liefert true, wenn alle Muss-
// Prüfungen bestanden sind (Voraussetzung für den ACME-Nachweis).
func (p *runner) checkDomain(ctx context.Context) bool {
	d := p.in.Domain
	ok := true
	names := Hostnames(d, p.in.Nextcloud, p.in.Etherpad, p.in.Lernen, p.in.zusatz()...)
	v4 := p.facts.IPv4
	for _, n := range names {
		p.activity("DNS prüfen: " + n)
		ok = p.checkName(ctx, n, dns.TypeA, []netip.Addr{v4}) && ok
		if p.in.IPv6 == "ja" {
			ok = p.checkName(ctx, n, dns.TypeAAAA, []netip.Addr{p.facts.IPv6}) && ok
		} else {
			ok = p.checkName(ctx, n, dns.TypeAAAA, nil) && ok
		}
	}
	if p.in.IPv6 == "ja" {
		n := "v6check." + d
		ok = p.checkName(ctx, n, dns.TypeAAAA, []netip.Addr{p.facts.IPv6}) && ok
		ok = p.checkName(ctx, n, dns.TypeA, nil) && ok
	}
	ok = p.checkCAA(ctx, names) && ok
	if ok {
		p.ok(bDomain, "DNS-Einträge", fmt.Sprintf("alle %d Namen zeigen ausschließlich auf diesen Server", len(names)))
	}
	return ok
}

func typeName(t uint16) string { return dns.TypeToString[t] }

// checkName prüft, dass name für qtype genau want liefert (leer: kein Eintrag).
func (p *runner) checkName(ctx context.Context, name string, qtype uint16, want []netip.Addr) bool {
	got, chain, err := p.res.lookup(ctx, name, qtype)
	tn := typeName(qtype)
	soll := fmt.Sprintf("%s %s → %s (nur diese Adresse)", name, tn, joinAddrs(want))
	if len(want) == 0 {
		soll = fmt.Sprintf("kein %s-Eintrag für %s (der Server nutzt kein IPv6)", tn, name)
		if qtype == dns.TypeA {
			soll = fmt.Sprintf("kein A-Eintrag für %s (Prüfname nur für IPv6)", name)
		}
	}
	via := ""
	if len(chain) > 0 {
		via = " über CNAME " + strings.Join(chain, " → ")
	}
	if err != nil {
		if len(want) == 0 && err == errNX {
			return true // Kein Eintrag gewünscht; ein fehlender Name wird beim Gegenstück gemeldet.
		}
		code := "PF_DNS_FEHLER"
		ab := []string{}
		switch err {
		case errNX:
			code = "PF_DNS_FEHLT"
			ab = []string{
				fmt.Sprintf("Im DNS-Konto deiner Domain einen %s-Eintrag „%s“ mit dem Wert %s anlegen.", tn, name, joinAddrs(want)),
				"Bei einer neu registrierten Domain kann die Delegation einige Stunden dauern.",
			}
		case errBogus:
			code = "PF_DNS_DNSSEC"
			ab = []string{
				"DNSSEC der Domain reparieren: DS-Eintrag beim Registrar und Schlüssel beim DNS-Anbieter müssen zusammenpassen.",
				"Nach einem Anbieterwechsel den alten DS-Eintrag beim Registrar entfernen oder ersetzen.",
				"Ohne gültige DNSSEC-Kette ist die Domain für validierende Resolver nicht erreichbar.",
			}
		case errServFail:
			code = "PF_DNS_DELEGATION"
			ab = []string{
				"Prüfen, dass die Nameserver beim Registrar eingetragen sind und antworten.",
				"Nach einer Änderung an Nameservern die Delegation abwarten (bis zu 48 Stunden).",
			}
		case errCNAMELoop:
			code = "PF_DNS_CNAME"
			ab = []string{"Die CNAME-Kette kürzen; am einfachsten direkt A-/AAAA-Einträge setzen."}
		case errTimeout:
			code = "PF_DNS_RESOLVER"
			ab = []string{"Ausgehende DNS-Anfragen (UDP und TCP 53) erlauben und die Vorprüfung wiederholen."}
		}
		ab = append(ab, "Danach Zwischenspeicher-Zeiten (TTL) abwarten; alte Antworten können bis zu deren Ablauf sichtbar bleiben.")
		p.fail(Result{Code: code, Bereich: bDomain, Voraussetzung: fmt.Sprintf("%s-Eintrag %s", tn, name),
			Beobachtet: err.Error() + via, Soll: soll, Abhilfe: ab})
		return false
	}
	if equalAddrs(got, want) {
		return true
	}
	var extra, missing []string
	for _, g := range got {
		if !containsAddr(want, g) {
			extra = append(extra, g.String())
		}
	}
	for _, w := range want {
		if !containsAddr(got, w) {
			missing = append(missing, w.String())
		}
	}
	obs := fmt.Sprintf("%s %s → %s%s", name, tn, joinAddrs(got), via)
	code := "PF_DNS_ZIEL_FALSCH"
	ab := []string{}
	switch {
	case len(want) == 0 && qtype == dns.TypeAAAA:
		code = "PF_DNS_AAAA_UNERWUENSCHT"
		ab = append(ab, fmt.Sprintf("Den AAAA-Eintrag für %s im DNS-Konto löschen, oder IPv6 am Server einrichten und mit --ipv6 ja installieren.", name),
			"Grund: Ohne IPv6 am Server würden Besucher mit IPv6 ins Leere laufen.")
	case len(want) == 0:
		code = "PF_DNS_A_UNERWUENSCHT"
		ab = append(ab, fmt.Sprintf("Den A-Eintrag für %s löschen; dieser Prüfname darf nur einen AAAA-Eintrag haben.", name))
	case len(got) == 0:
		code = "PF_DNS_FEHLT"
		ab = append(ab, fmt.Sprintf("Im DNS-Konto einen %s-Eintrag „%s“ mit dem Wert %s anlegen.", tn, name, joinAddrs(want)))
	default:
		if len(extra) > 0 {
			ab = append(ab, fmt.Sprintf("Die fremden oder veralteten Ziele %s für %s entfernen.", strings.Join(extra, ", "), name))
		}
		if len(missing) > 0 {
			ab = append(ab, fmt.Sprintf("Für %s einen %s-Eintrag mit %s setzen.", name, tn, strings.Join(missing, ", ")))
		}
		ab = append(ab, "Jede veröffentlichte Adresse zählt; ein korrekter Eintrag gleicht einen falschen nicht aus.")
	}
	if len(chain) > 0 {
		ab = append(ab, "Der Name ist ein CNAME; die Korrektur gehört an das Ende der Kette ("+chain[len(chain)-1]+") oder der CNAME wird durch direkte Einträge ersetzt.")
	}
	ab = append(ab, "Proxy- oder CDN-Dienste vor dem Server werden nicht unterstützt; sie verhindern TLS-ALPN-01 und SMTP.",
		"Nach der Korrektur die TTL des alten Eintrags abwarten und erneut prüfen.")
	p.fail(Result{Code: code, Bereich: bDomain, Voraussetzung: fmt.Sprintf("%s-Eintrag %s", tn, name),
		Beobachtet: obs, Soll: soll, Abhilfe: ab})
	return false
}

func equalAddrs(a, b []netip.Addr) bool {
	if len(a) != len(b) {
		return false
	}
	for _, x := range a {
		if !containsAddr(b, x) {
			return false
		}
	}
	return true
}

// caaIssuer ist der vorgesehene Zertifikatsaussteller.
func caaIssuer() string {
	if c := labor.Active(); c != nil && c.CAAAussteller != "" {
		return c.CAAAussteller
	}
	return "letsencrypt.org"
}

// checkCAA sucht für jeden Namen die maßgebliche CAA-Menge (RFC 8659:
// Name, dann Elternnamen bis vor die Wurzel) und prüft, ob sie den Aussteller
// mit TLS-ALPN-01 erlaubt.
func (p *runner) checkCAA(ctx context.Context, names []string) bool {
	issuer := caaIssuer()
	ok := true
	for _, n := range names {
		set, at, err := p.relevantCAA(ctx, n)
		if err != nil {
			p.fail(Result{Code: "PF_DNS_CAA", Bereich: bDomain, Voraussetzung: "CAA-Freigabe für " + n,
				Beobachtet: "CAA-Abfrage fehlgeschlagen: " + err.Error(),
				Soll:       "CAA fehlt oder erlaubt " + issuer,
				Abhilfe:    []string{"DNS-Anbieter prüfen; CAA-Anfragen müssen beantwortet werden."}})
			ok = false
			continue
		}
		if allowed, why := caaAllows(set, issuer); !allowed {
			p.fail(Result{Code: "PF_DNS_CAA", Bereich: bDomain, Voraussetzung: "CAA-Freigabe für " + n,
				Beobachtet: fmt.Sprintf("CAA bei %s: %s", strings.TrimSuffix(at, "."), why),
				Soll:       fmt.Sprintf("CAA fehlt oder enthält 0 issue \"%s\" ohne Einschränkung auf andere Prüfverfahren als tls-alpn-01", issuer),
				Abhilfe: []string{
					fmt.Sprintf("Im DNS-Konto bei %s einen CAA-Eintrag 0 issue \"%s\" ergänzen.", strings.TrimSuffix(at, "."), issuer),
					"Einschränkungen wie accounturi oder validationmethods ohne tls-alpn-01 entfernen.",
				}})
			ok = false
		}
	}
	return ok
}

func (p *runner) relevantCAA(ctx context.Context, name string) ([]*dns.CAA, string, error) {
	labels := dns.SplitDomainName(name)
	for i := 0; i < len(labels); i++ {
		cur := dns.Fqdn(strings.Join(labels[i:], "."))
		resp, err := p.res.Query(ctx, cur, dns.TypeCAA, false)
		if err != nil {
			return nil, cur, errTimeout
		}
		if resp.Rcode == dns.RcodeServerFailure {
			return nil, cur, errServFail
		}
		var set []*dns.CAA
		for _, rr := range resp.Answer {
			if c, ok := rr.(*dns.CAA); ok {
				set = append(set, c)
			}
		}
		if len(set) > 0 {
			return set, cur, nil
		}
	}
	return nil, "", nil
}

func caaAllows(set []*dns.CAA, issuer string) (bool, string) {
	if len(set) == 0 {
		return true, ""
	}
	hasIssue := false
	for _, c := range set {
		if !strings.EqualFold(c.Tag, "issue") {
			if c.Flag&128 != 0 && !strings.EqualFold(c.Tag, "issuewild") && !strings.EqualFold(c.Tag, "iodef") {
				return false, "unbekannte kritische Eigenschaft " + c.Tag
			}
			continue
		}
		hasIssue = true
		dom, params, _ := strings.Cut(c.Value, ";")
		if !strings.EqualFold(strings.TrimSpace(dom), issuer) {
			continue
		}
		restricted := false
		for _, kv := range strings.Split(params, ";") {
			k, v, _ := strings.Cut(strings.TrimSpace(kv), "=")
			switch strings.ToLower(k) {
			case "accounturi":
				restricted = true
			case "validationmethods":
				if !contains(strings.Split(strings.ToLower(v), ","), "tls-alpn-01") {
					restricted = true
				}
			}
		}
		if !restricted {
			return true, ""
		}
	}
	if !hasIssue {
		return true, ""
	}
	return false, "kein passender issue-Eintrag für " + issuer
}

// checkPTR prüft Reverse-DNS (nur Warnung, SPEC.md 9.2).
func (p *runner) checkPTR(ctx context.Context) {
	want := dns.Fqdn("mail." + p.in.Domain)
	addrs := []netip.Addr{p.facts.IPv4}
	if p.in.IPv6 == "ja" {
		addrs = append(addrs, p.facts.IPv6)
	}
	for _, a := range addrs {
		rev, _ := dns.ReverseAddr(a.String())
		resp, err := p.res.Query(ctx, rev, dns.TypePTR, false)
		var got []string
		if err == nil {
			for _, rr := range resp.Answer {
				if ptr, ok := rr.(*dns.PTR); ok {
					got = append(got, strings.ToLower(ptr.Ptr))
				}
			}
		}
		state := "fehlt"
		if len(got) == 1 && got[0] == want {
			qt := dns.TypeA
			if a.Is6() {
				qt = dns.TypeAAAA
			}
			fwd, _, err := p.res.lookup(ctx, want, qt)
			if err == nil && containsAddr(fwd, a) {
				p.ok(bDomain, "Reverse-DNS "+a.String(), "zeigt auf "+strings.TrimSuffix(want, ".")+" und zurück")
				p.facts.PTROK = append(p.facts.PTROK, a)
				continue
			}
			state = "passt nicht (Vorwärtsauflösung fehlt)"
		} else if len(got) > 0 {
			state = "passt nicht: " + strings.TrimSuffix(strings.Join(got, ", "), ".")
		}
		p.warn(Result{Code: "PF_PTR", Bereich: bDomain, Voraussetzung: "Reverse-DNS " + a.String(),
			Beobachtet: "PTR " + state,
			Soll:       "PTR von " + a.String() + " → " + strings.TrimSuffix(want, ".") + ", und dieser Name löst wieder auf " + a.String() + " auf",
			Abhilfe: []string{
				"Den PTR-Eintrag in der Verwaltung des Hosters setzen (bei Hetzner: Server → Netzwerk → Reverse-DNS).",
				"Auswirkung bis zur Korrektur: selbst versendete Mails können als Spam eingestuft oder abgelehnt werden.",
				"Die Installation läuft weiter; Adminpanel und Mailoberfläche zeigen den Hinweis, bis der tägliche Selbsttest den Eintrag bestätigt.",
			}})
	}
}
