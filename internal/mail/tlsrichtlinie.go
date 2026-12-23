package mail

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"
)

// TLS-Richtlinie für ausgehende Zustellung (SPEC.md 15.5, E07): nie Klartext.
//
// Postfix fällt mit der Stufe „dane“ bei Zielen ohne TLSA-Einträge auf „may“
// zurück und erlaubt dann Klartext (postconf(5), smtp_tls_security_level).
// Deshalb entscheidet diese Tabelle je Empfängerdomain:
//
//   - MX-Einträge DNSSEC-gesichert und mindestens ein MX mit gesicherten
//     TLSA-Einträgen: „dane-only“ (ohne gültige TLSA-Prüfung keine Zustellung).
//   - sonst MTA-STS im Modus „enforce“: „secure“ mit den MX-Mustern der
//     Richtlinie (Zertifikats- und Namensprüfung).
//   - sonst: nicht gefunden, es gilt smtp_tls_security_level = encrypt
//     (verschlüsselt ohne Zertifikatsprüfung, nie Klartext).
//
// DNS-Fehler beim Prüfen auf DANE ergeben TEMP: Postfix stellt dann später
// zu, statt die Prüfung zu umgehen. Die Auflösung läuft über den lokalen
// validierenden unbound (SPEC.md 6.1); gesichert heißt: AD-Bit gesetzt.

// Stufen der Antworten.
const (
	StufeDANE   = "dane-only"
	StufeSecure = "secure"
)

// DNSAbfrage fragt einen Namen ab (DO-Bit gesetzt).
type DNSAbfrage func(ctx context.Context, name string, typ uint16) (*dns.Msg, error)

// STSHolen lädt die MTA-STS-Richtlinie einer Domain.
type STSHolen func(ctx context.Context, domain string) ([]byte, error)

// TLSRichtlinie beantwortet smtp_tls_policy_maps.
type TLSRichtlinie struct {
	DNS   DNSAbfrage
	STS   STSHolen
	Jetzt func() time.Time

	mu  sync.Mutex
	sts map[string]stsEintrag
}

type stsEintrag struct {
	id      string
	r       STSRichtlinie
	bis     time.Time
	zuletzt time.Time
}

// maxSTSCache begrenzt die Zahl zwischengespeicherter Richtlinien (nur RAM).
const maxSTSCache = 4096

// Nachschlagen ist die Socketmap-Tabelle.
func (t *TLSRichtlinie) Nachschlagen(ctx context.Context, schluessel string) Antwort {
	d, ok := domainSchluessel(schluessel)
	if !ok {
		return NichtGefunden()
	}
	dane, err := t.hatDANE(ctx, d)
	if err != nil {
		return Voruebergehend("DNS-Prüfung auf DANE fehlgeschlagen")
	}
	if dane {
		return Gefunden(StufeDANE)
	}
	r, ok, err := t.mtaSTS(ctx, d)
	if err != nil {
		return Voruebergehend("DNS-Prüfung auf MTA-STS fehlgeschlagen")
	}
	if ok && r.Modus == "enforce" {
		return Gefunden(r.Postfix())
	}
	return NichtGefunden()
}

// domainSchluessel prüft den Schlüssel: Postfix fragt die Nexthop-Domain
// und danach Elterndomains mit führendem Punkt; nur Ersteres ist relevant.
// Ziele in eckigen Klammern (ohne MX) gibt es ohne Relayhost nicht.
func domainSchluessel(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSuffix(s, "."))
	if len(s) == 0 || len(s) > 253 || !strings.Contains(s, ".") {
		return "", false
	}
	for _, l := range strings.Split(s, ".") {
		if l == "" || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
			return "", false
		}
		for _, c := range l {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
				return "", false
			}
		}
	}
	return s, true
}

var errDNS = errors.New("DNS-Fehler")

// gesichert fragt ab und meldet, ob die Antwort validiert ist. NXDOMAIN
// und leere Antworten sind kein Fehler.
func (t *TLSRichtlinie) gesichert(ctx context.Context, name string, typ uint16) (*dns.Msg, bool, error) {
	m, err := t.DNS(ctx, dns.Fqdn(name), typ)
	if err != nil {
		return nil, false, err
	}
	switch m.Rcode {
	case dns.RcodeSuccess, dns.RcodeNameError:
		return m, m.AuthenticatedData, nil
	}
	return nil, false, errDNS
}

// hatDANE meldet, ob die Domain gesicherte MX-Einträge hat und mindestens
// einer ihrer Mailserver gesicherte TLSA-Einträge für Port 25 (RFC 7672).
func (t *TLSRichtlinie) hatDANE(ctx context.Context, d string) (bool, error) {
	m, sicher, err := t.gesichert(ctx, d, dns.TypeMX)
	if err != nil {
		return false, err
	}
	if !sicher || m.Rcode == dns.RcodeNameError {
		return false, nil // unsignierte Zone: DANE gilt nicht
	}
	var hosts []string
	for _, rr := range m.Answer {
		if mx, ok := rr.(*dns.MX); ok {
			if mx.Mx == "." {
				return false, nil // Null-MX: nimmt keine Mail an
			}
			hosts = append(hosts, mx.Mx)
		}
	}
	if len(hosts) == 0 {
		hosts = []string{d} // implizierter MX
	}
	if len(hosts) > 10 {
		hosts = hosts[:10]
	}
	for _, h := range hosts {
		tm, sicher, err := t.gesichert(ctx, "_25._tcp."+strings.TrimSuffix(h, "."), dns.TypeTLSA)
		if err != nil {
			return false, err
		}
		if !sicher {
			continue
		}
		for _, rr := range tm.Answer {
			if _, ok := rr.(*dns.TLSA); ok {
				return true, nil
			}
		}
	}
	return false, nil
}

// STSRichtlinie ist eine geparste MTA-STS-Richtlinie (RFC 8461).
type STSRichtlinie struct {
	Modus  string
	MX     []string
	MaxAge time.Duration
}

// Postfix liefert den Tabellenwert: „secure match=… servername=hostname“.
// Ein MTA-STS-Muster „*.example.net“ wird zu Postfix' „.example.net“.
func (r STSRichtlinie) Postfix() string {
	m := make([]string, 0, len(r.MX))
	for _, x := range r.MX {
		m = append(m, strings.TrimPrefix(x, "*"))
	}
	return StufeSecure + " match=" + strings.Join(m, ":") + " servername=hostname"
}

// ParseSTS liest eine Richtlinie streng nach RFC 8461 Abschnitt 3.2.
func ParseSTS(b []byte) (STSRichtlinie, error) {
	var r STSRichtlinie
	version := ""
	maxAge := -1
	for _, z := range strings.Split(string(b), "\n") {
		z = strings.TrimRight(z, "\r")
		if strings.TrimSpace(z) == "" {
			continue
		}
		k, v, ok := strings.Cut(z, ":")
		if !ok {
			return r, errors.New("Zeile ohne Doppelpunkt")
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch k {
		case "version":
			version = v
		case "mode":
			r.Modus = v
		case "max_age":
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || n > 31557600 {
				return r, errors.New("ungültiges max_age")
			}
			maxAge = n
		case "mx":
			p := strings.ToLower(strings.TrimSuffix(v, "."))
			muster := strings.TrimPrefix(p, "*.")
			if _, ok := domainSchluessel(muster); !ok || strings.Contains(muster, "*") {
				return r, errors.New("ungültiges mx-Muster")
			}
			r.MX = append(r.MX, p)
		}
	}
	if version != "STSv1" || maxAge < 0 {
		return r, errors.New("Version oder max_age fehlt")
	}
	switch r.Modus {
	case "enforce", "testing":
		if len(r.MX) == 0 {
			return r, errors.New("keine mx-Muster")
		}
	case "none":
	default:
		return r, errors.New("ungültiger Modus")
	}
	r.MaxAge = time.Duration(maxAge) * time.Second
	return r, nil
}

// stsID liest die id aus dem TXT-Eintrag _mta-sts.DOMAIN. Genau ein
// Eintrag mit „v=STSv1“ muss existieren.
func stsID(m *dns.Msg) (string, bool) {
	var ids []string
	for _, rr := range m.Answer {
		txt, ok := rr.(*dns.TXT)
		if !ok {
			continue
		}
		s := strings.Join(txt.Txt, "")
		if !strings.HasPrefix(s, "v=STSv1") {
			continue
		}
		id := ""
		for _, f := range strings.Split(s, ";") {
			if k, v, ok := strings.Cut(strings.TrimSpace(f), "="); ok && k == "id" {
				id = v
			}
		}
		if id == "" || len(id) > 32 {
			return "", false
		}
		ids = append(ids, id)
	}
	if len(ids) != 1 {
		return "", false
	}
	return ids[0], true
}

func (t *TLSRichtlinie) jetzt() time.Time {
	if t.Jetzt != nil {
		return t.Jetzt()
	}
	return time.Now()
}

// mtaSTS liefert die gültige Richtlinie einer Domain. Eine zwischengespeicherte
// Richtlinie gilt bis max_age weiter, auch wenn DNS oder Abruf scheitern
// (Schutz gegen Herabstufung, RFC 8461 Abschnitt 5); der Speicher liegt nur
// im RAM. Ohne gespeicherte Richtlinie ist ein DNS-Fehler ein vorübergehender
// Fehler, denn ob es eine Richtlinie gibt, steht dann nicht fest. Ist sie nur
// nicht abrufbar oder unlesbar, muss zugestellt werden, als gäbe es keine (RFC
// 8461 Abschnitt 3.3).
func (t *TLSRichtlinie) mtaSTS(ctx context.Context, d string) (STSRichtlinie, bool, error) {
	now := t.jetzt()
	t.mu.Lock()
	alt, hatAlt := t.sts[d]
	if hatAlt && !now.Before(alt.bis) {
		delete(t.sts, d)
		hatAlt = false
	}
	t.mu.Unlock()

	m, _, err := t.gesichert(ctx, "_mta-sts."+d, dns.TypeTXT)
	if err != nil {
		if hatAlt {
			return alt.r, true, nil
		}
		return alt.r, false, err
	}
	id, ok := stsID(m)
	if !ok {
		return alt.r, hatAlt, nil
	}
	if hatAlt && alt.id == id && now.Sub(alt.zuletzt) < 24*time.Hour {
		return alt.r, true, nil
	}
	if t.STS == nil {
		return alt.r, hatAlt, nil
	}
	b, err := t.STS(ctx, d)
	if err != nil {
		return alt.r, hatAlt, nil
	}
	r, err := ParseSTS(b)
	if err != nil {
		return alt.r, hatAlt, nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.sts == nil {
		t.sts = map[string]stsEintrag{}
	}
	if r.Modus == "none" {
		delete(t.sts, d)
		return r, true, nil
	}
	if len(t.sts) >= maxSTSCache {
		for k, e := range t.sts { // ältesten Eintrag entfernen
			if e.zuletzt.Before(now.Add(-24 * time.Hour)) {
				delete(t.sts, k)
			}
		}
		if len(t.sts) >= maxSTSCache {
			return r, true, nil
		}
	}
	t.sts[d] = stsEintrag{id: id, r: r, bis: now.Add(r.MaxAge), zuletzt: now}
	return r, true, nil
}

// LokalerDNS fragt den lokalen unbound (SPEC.md 6.1) mit DO-Bit.
func LokalerDNS(server string) DNSAbfrage {
	return func(ctx context.Context, name string, typ uint16) (*dns.Msg, error) {
		q := new(dns.Msg)
		q.SetQuestion(name, typ)
		q.SetEdns0(1232, true)
		q.AuthenticatedData = true
		c := &dns.Client{Net: "udp", Timeout: 5 * time.Second}
		m, _, err := c.ExchangeContext(ctx, q, server)
		if err == nil && m.Truncated {
			c.Net = "tcp"
			m, _, err = c.ExchangeContext(ctx, q, server)
		}
		return m, err
	}
}

// maxSTSDatei begrenzt die Richtlinie (RFC 8461 empfiehlt 64 KiB).
const maxSTSDatei = 64 << 10

// HTTPSTS lädt https://mta-sts.DOMAIN/.well-known/mta-sts.txt mit
// Zertifikatsprüfung und ohne Weiterleitungen (RFC 8461 Abschnitt 3.3).
func HTTPSTS() STSHolen {
	tr := &http.Transport{
		Proxy:                 nil,
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		MaxIdleConns:          4,
		IdleConnTimeout:       30 * time.Second,
	}
	c := &http.Client{
		Transport:     tr,
		Timeout:       20 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return func(ctx context.Context, d string) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, "GET", "https://mta-sts."+d+"/.well-known/mta-sts.txt", nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "FamilienWoelkchen-MTA-STS")
		resp, err := c.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, errors.New("HTTP " + strconv.Itoa(resp.StatusCode))
		}
		if !strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "text/plain") {
			return nil, errors.New("Richtlinie ist nicht text/plain")
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, maxSTSDatei+1))
		if err != nil {
			return nil, err
		}
		if len(b) > maxSTSDatei {
			return nil, errors.New("Richtlinie zu groß")
		}
		return b, nil
	}
}
