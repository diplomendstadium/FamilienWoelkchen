package preflight

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/labor"
	"golang.org/x/crypto/acme"
)

const bPfade = "Öffentliche Pfade"

// ACMEStaging und ACMEProduction sind die Verzeichnisse von Let's Encrypt.
const (
	ACMEStaging    = "https://acme-staging-v02.api.letsencrypt.org/directory"
	ACMEProduction = "https://acme-v02.api.letsencrypt.org/directory"
)

// StagingDirectory liefert das Verzeichnis für Prüfvalidierungen.
func StagingDirectory() string {
	if c := labor.Active(); c != nil {
		return c.ACMEVerzeichnis
	}
	return ACMEStaging
}

// HTTPClient liefert einen HTTPS-Client, der Namen über den validierenden
// Resolver auflöst und nur der System-CA-Basis (bzw. im Labor der Labor-CA)
// vertraut.
func HTTPClient(resolverAddr string) *http.Client {
	r := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, resolverAddr)
	}}
	dialer := &net.Dialer{Timeout: 15 * time.Second, Resolver: r}
	tlsConf := &tls.Config{MinVersion: tls.VersionTLS12}
	if c := labor.Active(); c != nil {
		pool := x509.NewCertPool()
		pool.AppendCertsFromPEM([]byte(c.ACMEAPICA))
		tlsConf.RootCAs = pool
	}
	return &http.Client{Timeout: 60 * time.Second, Transport: &http.Transport{
		DialContext: dialer.DialContext, TLSClientConfig: tlsConf, Proxy: nil,
		TLSHandshakeTimeout: 15 * time.Second, ResponseHeaderTimeout: 30 * time.Second, MaxResponseHeaderBytes: 1 << 16,
	}}
}

// alpnProof führt für names eine TLS-ALPN-01-Validierung gegen dir aus. Ein
// kurzlebiger Listener auf Port 443 der eigenen Adressen beantwortet die
// Prüfverbindungen der CA. Es wird kein Zertifikat ausgestellt; Autorisierung
// und Konto werden danach deaktiviert.
func alpnProof(ctx context.Context, dir string, hc *http.Client, names []string, listen []netip.Addr, beat func()) (map[string]error, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	cl := &acme.Client{Key: key, DirectoryURL: dir, HTTPClient: hc, UserAgent: "familienwoelkchen-vorpruefung"}
	if _, err := cl.Register(ctx, &acme.Account{}, acme.AcceptTOS); err != nil {
		return nil, fmt.Errorf("ACME-Konto bei der Prüfstelle nicht anlegbar: %w", err)
	}
	defer cl.DeactivateReg(context.Background())

	var mu sync.Mutex
	certs := map[string]*tls.Certificate{}
	tlsConf := &tls.Config{
		NextProtos: []string{acme.ALPNProto},
		MinVersion: tls.VersionTLS12,
		GetCertificate: func(h *tls.ClientHelloInfo) (*tls.Certificate, error) {
			mu.Lock()
			defer mu.Unlock()
			if c := certs[strings.ToLower(h.ServerName)]; c != nil {
				return c, nil
			}
			return nil, errors.New("unbekannter Name")
		},
	}
	var lns []net.Listener
	defer func() {
		for _, l := range lns {
			l.Close()
		}
	}()
	for _, a := range listen {
		l, err := tls.Listen("tcp", netip.AddrPortFrom(a, 443).String(), tlsConf)
		if err != nil {
			return nil, fmt.Errorf("Testlistener auf %s:443 nicht möglich: %w", a, err)
		}
		lns = append(lns, l)
		go func(l net.Listener) {
			for {
				c, err := l.Accept()
				if err != nil {
					return
				}
				go func(c net.Conn) {
					c.SetDeadline(time.Now().Add(10 * time.Second))
					c.(*tls.Conn).Handshake()
					c.Close()
				}(c)
			}
		}(l)
	}

	order, err := cl.AuthorizeOrder(ctx, acme.DomainIDs(names...))
	if err != nil {
		return nil, fmt.Errorf("Prüfauftrag abgelehnt: %w", err)
	}
	type pending struct {
		name, url string
		chal      *acme.Challenge
	}
	var todo []pending
	results := map[string]error{}
	for _, u := range order.AuthzURLs {
		az, err := cl.GetAuthorization(ctx, u)
		if err != nil {
			return nil, err
		}
		name := az.Identifier.Value
		if az.Status == acme.StatusValid {
			results[name] = nil
			continue
		}
		var ch *acme.Challenge
		for _, c := range az.Challenges {
			if c.Type == "tls-alpn-01" {
				ch = c
			}
		}
		if ch == nil {
			results[name] = errors.New("die Prüfstelle bietet kein TLS-ALPN-01 an")
			continue
		}
		cert, err := cl.TLSALPN01ChallengeCert(ch.Token, name)
		if err != nil {
			return nil, err
		}
		mu.Lock()
		certs[strings.ToLower(name)] = &cert
		mu.Unlock()
		todo = append(todo, pending{name, u, ch})
	}
	for _, t := range todo {
		if _, err := cl.Accept(ctx, t.chal); err != nil {
			results[t.name] = err
		}
	}
	var wg sync.WaitGroup
	for _, t := range todo {
		if _, failed := results[t.name]; failed {
			continue
		}
		wg.Add(1)
		go func(t pending) {
			defer wg.Done()
			wctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
			defer cancel()
			_, err := cl.WaitAuthorization(wctx, t.url)
			mu.Lock()
			results[t.name] = err
			mu.Unlock()
			cl.RevokeAuthorization(context.Background(), t.url)
		}(t)
	}
	waitDone := make(chan struct{})
	go func() { wg.Wait(); close(waitDone) }()
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-waitDone:
			return results, nil
		case <-tick.C:
			beat()
		}
	}
}

// acmeFailure übersetzt einen ACME-Fehler in eine sichere Fehlerklasse.
func acmeFailure(err error) string {
	var ae *acme.Error
	var we *acme.AuthorizationError
	switch {
	case errors.As(err, &we):
		for _, e := range we.Errors {
			return acmeFailure(e)
		}
		return "die Prüfstelle konnte den Server nicht erreichen"
	case errors.As(err, &ae):
		switch {
		case strings.HasSuffix(ae.ProblemType, ":connection"):
			return "die Prüfstelle erreichte Port 443 nicht (Verbindung abgelehnt oder Zeitüberschreitung)"
		case strings.HasSuffix(ae.ProblemType, ":dns"):
			return "die Prüfstelle konnte den Namen nicht auflösen"
		case strings.HasSuffix(ae.ProblemType, ":caa"):
			return "die Prüfstelle lehnt wegen CAA ab"
		case strings.HasSuffix(ae.ProblemType, ":rateLimited"):
			return "Ratenbegrenzung der Prüfstelle; später erneut versuchen"
		case strings.HasSuffix(ae.ProblemType, ":tls"), strings.HasSuffix(ae.ProblemType, ":unauthorized"):
			return "an Port 443 antwortete nicht dieser Server (falsche Adresse, Proxy oder fremder Dienst)"
		case strings.HasSuffix(ae.ProblemType, ":rejectedIdentifier"):
			return "die Prüfstelle lehnt diesen Namen ab"
		}
		return "Antwort der Prüfstelle: " + ae.ProblemType
	case errors.Is(err, context.DeadlineExceeded):
		return "keine Antwort der Prüfstelle innerhalb der Zeitgrenze"
	}
	return "Prüfung fehlgeschlagen"
}

// checkHTTPS weist die Erreichbarkeit von TCP 443 extern nach.
func (p *runner) checkHTTPS(ctx context.Context) {
	names := Hostnames(p.in.Domain, p.in.Nextcloud, p.in.Etherpad, p.in.Lernen, p.in.zusatz()...)
	listen := []netip.Addr{p.facts.IPv4}
	if p.in.IPv6 == "ja" {
		names = append(names, "v6check."+p.in.Domain)
		listen = append(listen, p.facts.IPv6)
	}
	p.activity("TLS-ALPN-01-Prüfung über Port 443 für " + fmt.Sprint(len(names)) + " Namen")
	res, err := alpnProof(ctx, StagingDirectory(), HTTPClient(p.env.ResolverAddr()), names, listen, p.beat)
	if err != nil {
		p.fail(Result{Code: "PF_HTTPS_PRUEFSTELLE", Bereich: bPfade, Voraussetzung: "Externer Nachweis für TCP 443",
			Beobachtet: err.Error(),
			Soll:       "Let's Encrypt (Staging) ist per HTTPS erreichbar und kann die TLS-ALPN-01-Prüfung ausführen",
			Abhilfe: []string{
				"Ausgehende HTTPS-Verbindungen (TCP 443) erlauben.",
				"Später erneut versuchen, falls Let's Encrypt gestört ist (https://letsencrypt.status.io/).",
			}})
		return
	}
	var bad []string
	for _, n := range names {
		if e, ok := res[n]; !ok || e != nil {
			bad = append(bad, n+": "+acmeFailure(e))
		}
	}
	if len(bad) == 0 {
		p.ok(bPfade, "Externer Nachweis für TCP 443", "Let's Encrypt hat alle Namen über TLS-ALPN-01 erreicht")
		return
	}
	ab := []string{
		"In der Firewall des Anbieters eingehend TCP 443 erlauben (bei Hetzner: Cloud Console → Firewalls).",
		"Port 80 muss nicht geöffnet werden; FamilienWölkchen nutzt ausschließlich Port 443.",
		"Proxy- oder CDN-Dienste vor dem Server abschalten (DNS-Eintrag direkt auf den Server).",
	}
	if p.in.IPv6 == "ja" {
		ab = append(ab, "Bei IPv6: eingehend TCP 443 auch über IPv6 erlauben; der Prüfname v6check."+p.in.Domain+" hat nur einen AAAA-Eintrag.")
	}
	p.fail(Result{Code: "PF_HTTPS_443", Bereich: bPfade, Voraussetzung: "Externer Nachweis für TCP 443",
		Beobachtet: strings.Join(bad, "; "),
		Soll:       "Let's Encrypt erreicht jeden Namen über TLS-ALPN-01 auf Port 443",
		Abhilfe:    ab})
}
