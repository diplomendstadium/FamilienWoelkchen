package mail

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/mail"
	"net/textproto"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"blitiri.com.ar/go/spf"
	"github.com/emersion/go-milter"
	"github.com/emersion/go-msgauth/authres"
	"github.com/emersion/go-msgauth/dkim"
	"github.com/emersion/go-msgauth/dmarc"
	"github.com/miekg/dns"
	"golang.org/x/net/publicsuffix"
)

// Milter für den Empfang auf Port 25 (SPEC.md 15.6): Spamhaus ZEN, SPF,
// DKIM, DMARC mit Ablehnung bei p=reject, eigene Authentication-Results,
// Catchall-Neuanlage und Zuordnung für die Absenderkorrektur. IP-Adressen
// und Einzelergebnisse bleiben flüchtig; gespeichert werden nur
// Summenzähler.

const zenZone = "zen.spamhaus.org."

// Antworten des Empfangs-Milters.
var (
	einZEN        = antwort(550, "5.7.1 Einliefernde IP steht auf der Sperrliste Spamhaus ZEN")
	einDMARC      = antwort(550, "5.7.1 DMARC-Pruefung fehlgeschlagen; die Absenderdomain verlangt Ablehnung")
	einAliasGrenz = antwort(451, "4.7.1 Fuer diese Domain entstehen heute keine neuen Adressen mehr; spaeter erneut versuchen")
	einFehler     = antwort(451, "4.3.0 Voruebergehender Fehler; spaeter erneut versuchen")
)

// StandardPruefer setzt SPF- und TXT-Abfragen auf einen Resolver.
func (u *MilterUmgebung) StandardPruefer(r *net.Resolver) {
	u.TXT = r.LookupTXT
	u.SPF = func(ctx context.Context, ip net.IP, helo, sender string) spf.Result {
		res, _ := spf.CheckHostWithSender(ip, helo, sender, spf.WithResolver(r), spf.WithContext(ctx))
		return res
	}
}

// LokalerResolver fragt immer den lokalen unbound (SPEC.md 6.1).
func LokalerResolver(server string) *net.Resolver {
	return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, server)
	}}
}

// zenErgebnis: "treffer", "fehler" oder "ok".
func zenErgebnis(ctx context.Context, q DNSAbfrage, ip net.IP) string {
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || !ip.IsGlobalUnicast() {
		return "ok"
	}
	if q == nil {
		return "fehler"
	}
	name, err := dns.ReverseAddr(ip.String())
	if err != nil {
		return "fehler"
	}
	name = strings.TrimSuffix(strings.TrimSuffix(name, "in-addr.arpa."), "ip6.arpa.") + zenZone
	m, err := q(ctx, name, dns.TypeA)
	if err != nil {
		return "fehler"
	}
	switch m.Rcode {
	case dns.RcodeNameError:
		return "ok"
	case dns.RcodeSuccess:
	default:
		return "fehler"
	}
	treffer, fehler := false, false
	for _, rr := range m.Answer {
		a, ok := rr.(*dns.A)
		if !ok {
			continue
		}
		v4 := a.A.To4()
		switch {
		case v4 == nil || v4[0] != 127 || v4[1] != 0 || v4[2] != 0:
			// 127.255.255.x und alles außerhalb von 127.0.0.0/24
			fehler = true
		case v4[3] >= 2 && v4[3] <= 11:
			treffer = true
		}
	}
	switch {
	case fehler:
		// Eine Fehlerantwort entwertet die ganze Antwort (SPEC.md 15.6).
		return "fehler"
	case treffer:
		return "treffer"
	}
	return "ok"
}

// fremd meldet eine öffentliche Adresse, die nicht dem Server gehört.
func (u *MilterUmgebung) fremd(ip net.IP) bool {
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || !ip.IsGlobalUnicast() {
		return false
	}
	for _, e := range u.EigeneIPs {
		if x := net.ParseIP(e); x != nil && x.Equal(ip) {
			return false
		}
	}
	return true
}

// orgDomain ist die organisatorische Domain (RFC 7489 3.2).
func orgDomain(d string) string {
	o, err := publicsuffix.EffectiveTLDPlusOne(d)
	if err != nil {
		return d
	}
	return o
}

func ausgerichtet(a, b string, m dmarc.AlignmentMode) bool {
	a, b = strings.ToLower(strings.TrimSuffix(a, ".")), strings.ToLower(strings.TrimSuffix(b, "."))
	if m == dmarc.AlignmentStrict {
		return a == b
	}
	return orgDomain(a) == orgDomain(b)
}

// dmarcRichtlinie sucht den Eintrag der Domain, sonst der
// organisatorischen Domain; sub meldet, ob sp gilt.
func (u *MilterUmgebung) dmarcRichtlinie(ctx context.Context, d string) (*dmarc.Record, bool, error) {
	opt := &dmarc.LookupOptions{LookupTXT: func(n string) ([]string, error) { return u.TXT(ctx, n) }}
	r, err := dmarc.LookupWithOptions(d, opt)
	if err != dmarc.ErrNoPolicy {
		return r, false, err
	}
	o := orgDomain(d)
	if o == d {
		return nil, false, err
	}
	r, err = dmarc.LookupWithOptions(o, opt)
	return r, true, err
}

// MilterEin ist eine Sitzung des Empfangs-Milters.
type MilterEin struct {
	u *MilterUmgebung

	ip   net.IP
	helo string
	zen  string // einmal je Verbindung

	v       *Sicht
	sender  string
	neu     []string // Catchall-Adressen, die mit dieser Mail entstehen
	sammel  []string // Empfänger, die im Sammelpostfach landen
	pruef   bool     // Mail an die gültige Prüfadresse
	koepfe  []kopf
	pw      *io.PipeWriter
	fluss   *crlfFluss
	dkimErg chan []*dkim.Verification
	groesse int
}

// NeuerMilterEin erzeugt eine Sitzung.
func (u *MilterUmgebung) NeuerMilterEin() milter.Milter { return &MilterEin{u: u} }

func (m *MilterEin) zuruecksetzen() {
	if m.pw != nil {
		m.pw.CloseWithError(errors.New("abgebrochen"))
		<-m.dkimErg
	}
	*m = MilterEin{u: m.u, ip: m.ip, helo: m.helo, zen: m.zen}
}

func (m *MilterEin) Connect(_ string, _ string, _ uint16, ip net.IP, _ *milter.Modifier) (milter.Response, error) {
	m.ip = ip
	return milter.RespContinue, nil
}

func (m *MilterEin) Helo(name string, _ *milter.Modifier) (milter.Response, error) {
	m.helo = name
	return milter.RespContinue, nil
}

func (m *MilterEin) zaehlen(name string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	m.u.S.Zaehlen(ctx, name)
}

func (m *MilterEin) MailFrom(from string, _ *milter.Modifier) (milter.Response, error) {
	m.zuruecksetzen()
	m.v = m.u.Sicht()
	if m.v == nil {
		return einFehler, nil
	}
	if a := m.u.annahmeGesperrt(); a != nil {
		return a, nil
	}
	if m.zen == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		m.zen = zenErgebnis(ctx, m.u.DNS, m.ip)
		cancel()
		m.zaehlen("zen." + m.zen)
	}
	if m.zen == "treffer" {
		return einZEN, nil
	}
	m.sender = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(from), "<"), ">")
	return milter.RespContinue, nil
}

func (m *MilterEin) RcptTo(rcpt string, _ *milter.Modifier) (milter.Response, error) {
	a, ok := reineAdresse(rcpt)
	if !ok {
		return milter.RespContinue, nil
	}
	if m.v.PruefGueltig(a) {
		m.pruef = true
		return milter.RespContinue, nil
	}
	l, d, _ := strings.Cut(a, "@")
	ds, eigen := m.v.Domains[d]
	if !eigen {
		return milter.RespContinue, nil // mail.HAUPTDOMAIN und Prüfadressen
	}
	if Reserviert[l] {
		m.sammel = append(m.sammel, a)
		return milter.RespContinue, nil
	}
	if al, ok := m.v.Aliase[a]; ok {
		if !al.Gesperrt && !al.Postfach {
			m.sammel = append(m.sammel, a)
		}
		return milter.RespContinue, nil
	}
	if !ds.Catchall {
		return milter.RespContinue, nil // Postfix hat schon abgelehnt
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	dom, err := m.u.S.DomainName(ctx, d)
	if err != nil {
		return einFehler, nil
	}
	bereits := 0
	for _, x := range m.neu {
		if strings.HasSuffix(x, "@"+d) {
			bereits++
		}
	}
	if m.u.S.NeueAliaseHeute(ctx, dom.ID)+bereits >= MaxNeueAliaseJeTag || m.u.S.AliasGrenzeErreicht(ctx, dom.ID) {
		m.zaehlen("catchall.tagesgrenze")
		m.u.melden("MAIL_ALIASGRENZE")
		return einAliasGrenz, nil
	}
	for _, x := range m.neu {
		if x == a {
			return milter.RespContinue, nil
		}
	}
	m.neu = append(m.neu, a)
	m.sammel = append(m.sammel, a)
	return milter.RespContinue, nil
}

func (m *MilterEin) Header(name, wert string, _ *milter.Modifier) (milter.Response, error) {
	m.koepfe = append(m.koepfe, kopf{name, wert})
	m.groesse += len(name) + len(wert)
	if m.groesse > 1<<20 {
		return ausZuGross, nil
	}
	return milter.RespContinue, nil
}

func (m *MilterEin) Headers(_ textproto.MIMEHeader, _ *milter.Modifier) (milter.Response, error) {
	pr, pw := io.Pipe()
	m.pw, m.dkimErg = pw, make(chan []*dkim.Verification, 1)
	m.fluss = &crlfFluss{w: pw}
	u := m.u
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		v, _ := dkim.VerifyWithOptions(pr, &dkim.VerifyOptions{MaxVerifications: 5,
			LookupTXT: func(n string) ([]string, error) { return u.TXT(ctx, n) }})
		io.Copy(io.Discard, pr) // Verify liest nicht immer bis zum Ende
		m.dkimErg <- v
	}()
	var b bytes.Buffer
	for _, k := range m.koepfe {
		b.WriteString(k.name + ": " + crlf(k.wert) + "\r\n")
	}
	b.WriteString("\r\n")
	pw.Write(b.Bytes())
	return milter.RespContinue, nil
}

func (m *MilterEin) BodyChunk(chunk []byte, _ *milter.Modifier) (milter.Response, error) {
	m.groesse += len(chunk)
	if m.groesse > MaxNachricht+(1<<20) {
		return ausZuGross, nil
	}
	if m.fluss != nil {
		m.fluss.Write(chunk)
	}
	return milter.RespContinue, nil
}

// pruefung ist das flüchtige Ergebnis einer Mail.
type pruefung struct {
	spf, dkim, dmarc authres.ResultValue
	ablehnen         bool
	ergebnisse       []authres.Result
}

func (m *MilterEin) pruefen(ctx context.Context) pruefung {
	var p pruefung
	// SPF für MAIL FROM, bei leerem Absender für HELO (RFC 7208 2.3/2.4).
	spfDomain := ""
	if _, d, ok := strings.Cut(m.sender, "@"); ok && m.sender != "" {
		spfDomain = d
	} else {
		spfDomain = m.helo
	}
	sender := m.sender
	if sender == "" {
		sender = "postmaster@" + m.helo
	}
	p.spf = authres.ResultNone
	if m.ip != nil && m.u.SPF != nil {
		p.spf = authres.ResultValue(m.u.SPF(ctx, m.ip, m.helo, sender))
	}
	p.ergebnisse = append(p.ergebnisse, &authres.SPFResult{Value: p.spf, From: m.sender, Helo: m.helo})

	var vs []*dkim.Verification
	if m.pw != nil {
		m.pw.Close()
		vs = <-m.dkimErg
		m.pw = nil
	}
	p.dkim = authres.ResultNone
	for _, v := range vs {
		w := authres.ResultValue(authres.ResultPass)
		switch {
		case v.Err == nil:
		case dkim.IsTempFail(v.Err):
			w = authres.ResultTempError
		case dkim.IsPermFail(v.Err):
			w = authres.ResultPermError
		default:
			w = authres.ResultFail
		}
		if p.dkim != authres.ResultPass {
			p.dkim = w
		}
		p.ergebnisse = append(p.ergebnisse, &authres.DKIMResult{Value: w, Domain: v.Domain, Identifier: v.Identifier})
	}
	if len(vs) == 0 {
		p.ergebnisse = append(p.ergebnisse, &authres.DKIMResult{Value: authres.ResultNone})
	}

	// DMARC nach RFC 7489 für jede Domain, die in From vorkommt. Üblich ist
	// genau eine; mehrere oder unlesbare Angaben dürfen eine Domain mit
	// p=reject nicht der Prüfung entziehen (Audit v2.3, M-1).
	p.dmarc = authres.ResultNone
	ds := fromDomains(m.koepfe)
	if len(ds) > maxFromDomains {
		p.dmarc, p.ablehnen = authres.ResultFail, true
		p.ergebnisse = append(p.ergebnisse, &authres.DMARCResult{Value: p.dmarc})
		return p
	}
	schlechteste := ""
	for i, fd := range ds {
		w, ablehnen := m.dmarcDomain(ctx, fd, p.spf, spfDomain, vs)
		if i == 0 || ablehnen && !p.ablehnen || ablehnen == p.ablehnen && dmarcRang[w] > dmarcRang[p.dmarc] {
			p.dmarc, schlechteste = w, fd
		}
		p.ablehnen = p.ablehnen || ablehnen
	}
	p.ergebnisse = append(p.ergebnisse, &authres.DMARCResult{Value: p.dmarc, From: schlechteste})
	return p
}

// maxFromDomains begrenzt die DNS-Abfragen je Mail; mehr Domains in From hat
// keine echte Mail, sie gelten als DMARC-Fehlschlag.
const maxFromDomains = 10

// dmarcRang ordnet Ergebnisse: Bei mehreren Domains zählt das schlechteste.
var dmarcRang = map[authres.ResultValue]int{authres.ResultPass: 0, authres.ResultNone: 1, authres.ResultTempError: 2,
	authres.ResultPermError: 3, authres.ResultFail: 4}

var fromDomainRe = regexp.MustCompile(`@\s*([\pL\pN][\pL\pN.-]*)`)

// fromDomains liefert alle Domains aus allen From-Kopfzeilen, klein
// geschrieben und ohne Doppelte. Eine unlesbare Kopfzeile wird nach allem
// durchsucht, was wie eine Domain hinter „@“ aussieht.
func fromDomains(koepfe []kopf) []string {
	var out []string
	dazu := func(d string) {
		d = strings.ToLower(strings.TrimRight(d, ".-"))
		if d != "" && !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	for _, k := range koepfe {
		if !strings.EqualFold(k.name, "From") {
			continue
		}
		wert := strings.ReplaceAll(k.wert, "\n", "")
		l, err := mail.ParseAddressList(wert)
		if err != nil {
			for _, t := range fromDomainRe.FindAllStringSubmatch(wert, maxFromDomains+1) {
				dazu(t[1])
			}
			continue
		}
		for _, a := range l {
			dazu(a.Address[strings.LastIndexByte(a.Address, '@')+1:])
		}
	}
	return out
}

// dmarcDomain prüft eine From-Domain; ablehnen gilt bei Fehlschlag und p=reject.
func (m *MilterEin) dmarcDomain(ctx context.Context, fd string, spf authres.ResultValue, spfDomain string, vs []*dkim.Verification) (w authres.ResultValue, ablehnen bool) {
	r, sub, err := m.u.dmarcRichtlinie(ctx, fd)
	switch {
	case err == dmarc.ErrNoPolicy:
		return authres.ResultNone, false
	case err != nil && dmarc.IsTempFail(err):
		return authres.ResultTempError, false
	case err != nil:
		return authres.ResultPermError, false
	default:
		bestanden := false
		if spf == authres.ResultPass && spfDomain != "" && ausgerichtet(spfDomain, fd, r.SPFAlignment) {
			bestanden = true
		}
		for _, v := range vs {
			if v.Err == nil && ausgerichtet(v.Domain, fd, r.DKIMAlignment) {
				bestanden = true
			}
		}
		pol := r.Policy
		if sub && r.SubdomainPolicy != "" {
			pol = r.SubdomainPolicy
		}
		if bestanden {
			return authres.ResultPass, false
		}
		return authres.ResultFail, pol == dmarc.PolicyReject
	}
}

// authservID liest die authserv-id einer Authentication-Results-Zeile.
func authservID(v string) string {
	id, _, _ := strings.Cut(v, ";")
	f := strings.Fields(id)
	if len(f) == 0 {
		return ""
	}
	return strings.ToLower(f[0])
}

func (m *MilterEin) Body(mod *milter.Modifier) (milter.Response, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	p := m.pruefen(ctx)
	m.zaehlen("spf." + string(p.spf))
	m.zaehlen("dkim." + string(p.dkim))
	m.zaehlen("dmarc." + string(p.dmarc))
	if p.ablehnen {
		m.zaehlen("dmarc.abgelehnt")
		return einDMARC, nil
	}
	for _, a := range m.neu {
		l, d, _ := strings.Cut(a, "@")
		if err := m.u.S.AliasAutomatisch(ctx, d, l, "catchall"); err != nil {
			if errors.Is(err, ErrAliasVorhanden) {
				continue // gleichzeitig entstanden
			}
			if err == ErrAliasTagesgrenze {
				m.u.melden("MAIL_ALIASGRENZE")
				return einAliasGrenz, nil
			}
			m.u.logf("Catchall-Alias nicht angelegt: %v", err)
			return einFehler, nil
		}
	}
	if m.pruef && m.u.fremd(m.ip) {
		// Der Nachweis gilt nur für eine Mail aus dem Internet.
		m.zaehlen("port25.eingehend")
		if m.u.Eingang != nil {
			m.u.Eingang()
		}
	}
	if len(m.neu) > 0 && m.u.Neu != nil {
		m.u.Neu()
	}
	if id := kopfWert(m.koepfe, "Message-ID"); id != "" && len(m.sammel) > 0 {
		if err := m.u.S.ZuordnungMerken(ctx, id, m.sammel); err != nil {
			m.u.logf("Zuordnung nicht gespeichert: %v", err)
		}
	}
	// Fremde Zeilen mit unserer authserv-id entfernen, eigene voranstellen.
	var idx []int
	i := 0
	for _, k := range m.koepfe {
		if strings.EqualFold(k.name, "Authentication-Results") {
			i++
			if authservID(k.wert) == strings.ToLower(m.u.Host) {
				idx = append(idx, i)
			}
		}
	}
	for j := len(idx) - 1; j >= 0; j-- {
		if err := mod.ChangeHeader(idx[j], "Authentication-Results", ""); err != nil {
			return nil, err
		}
	}
	wert := authres.Format(m.u.Host, p.ergebnisse)
	if err := mod.InsertHeader(0, "Authentication-Results", wert); err != nil {
		return nil, err
	}
	return milter.RespAccept, nil
}

func (m *MilterEin) Abort(*milter.Modifier) error {
	m.zuruecksetzen()
	return nil
}

// MilterLauschen bedient einen Milter-Socket im Postfix-Chroot. Der Modus
// erlaubt das Verbinden; SO_PEERCRED lässt nur erlaubte Gegenüber zu.
func MilterLauschen(ctx context.Context, pfad string, erlaubt func(*net.UnixConn) bool, neu func() milter.Milter, aktionen milter.OptAction) (func() error, error) {
	os.Remove(pfad)
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: pfad, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(pfad, 0o666); err != nil {
		l.Close()
		return nil, err
	}
	srv := &milter.Server{NewMilter: neu, Actions: aktionen}
	go func() {
		<-ctx.Done()
		srv.Close()
	}()
	return func() error { return srv.Serve(&gepruefterListener{l, erlaubt}) }, nil
}

type gepruefterListener struct {
	*net.UnixListener
	erlaubt func(*net.UnixConn) bool
}

func (g *gepruefterListener) Accept() (net.Conn, error) {
	for {
		c, err := g.AcceptUnix()
		if err != nil {
			return nil, err
		}
		if g.erlaubt(c) {
			return c, nil
		}
		c.Close()
	}
}
