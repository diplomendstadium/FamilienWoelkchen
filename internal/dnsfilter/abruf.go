package dnsfilter

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// Grenzen des Listenabrufs (SPEC.md 13.1).
const (
	MaxQuelleBytes   = 64 << 20  // je Download, komprimiert und entpackt
	MaxGesamtBytes   = 256 << 20 // alle entpackten Quellen eines Laufs
	AbrufTimeout     = 90 * time.Second
	MaxWeiterleitung = 3
	ParalleleAbrufe  = 2
)

// Abruffehler mit stabilen Codes für Anzeige und Ereignisse.
var (
	ErrZuGross      = errors.New("Liste überschreitet die Größengrenze")
	ErrHTTP         = errors.New("Server antwortete nicht mit 200")
	ErrNichtErlaubt = errors.New("Ziel liegt in einem lokalen oder privaten Netz")
)

// Abrufer lädt Listen über HTTPS. Jede Verbindung prüft die tatsächliche
// Zieladresse unmittelbar vor dem Aufbau (Schutz vor SSRF und DNS-Rebinding,
// auch nach Weiterleitungen).
type Abrufer struct {
	Client *http.Client
	// Gesperrt sind zusätzliche verbotene Adressen (eigene Serveradressen).
	Gesperrt []netip.Addr
}

// NeuerAbrufer erzeugt einen Abrufer; zusatzCA ist nur im Testbuild-Labor gesetzt.
func NeuerAbrufer(zusatzCA []byte, gesperrt []netip.Addr) (*Abrufer, error) {
	a := &Abrufer{Gesperrt: gesperrt}
	d := &net.Dialer{Timeout: 15 * time.Second, Control: a.kontrolle}
	tc := &tls.Config{MinVersion: tls.VersionTLS12}
	if len(zusatzCA) > 0 {
		pool, err := x509.SystemCertPool()
		if err != nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(zusatzCA) {
			return nil, errors.New("Labor-CA unlesbar")
		}
		tc.RootCAs = pool
	}
	tr := &http.Transport{
		DialContext: d.DialContext, TLSClientConfig: tc, ForceAttemptHTTP2: true,
		TLSHandshakeTimeout: 15 * time.Second, ResponseHeaderTimeout: 30 * time.Second,
		DisableCompression: true, MaxIdleConns: 4, IdleConnTimeout: 30 * time.Second, Proxy: nil,
	}
	a.Client = &http.Client{Transport: tr, Timeout: AbrufTimeout, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > MaxWeiterleitung {
			return errors.New("zu viele Weiterleitungen")
		}
		if _, err := PruefeURL(req.URL.String()); err != nil {
			return err
		}
		return nil
	}}
	return a, nil
}

func (a *Abrufer) kontrolle(_, adresse string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(adresse)
	if err != nil {
		return ErrNichtErlaubt
	}
	ip := ap.Addr().Unmap()
	if !OeffentlicheAdresse(ip) || ap.Port() != 443 {
		return ErrNichtErlaubt
	}
	for _, g := range a.Gesperrt {
		if g == ip {
			return ErrNichtErlaubt
		}
	}
	return nil
}

// Laden ruft eine Liste ab und liefert den entpackten Inhalt.
func (a *Abrufer) Laden(ctx context.Context, url string) ([]byte, error) {
	if _, err := PruefeURL(url); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("User-Agent", "FamilienWoelkchen-Filterlisten")
	resp, err := a.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w (%d)", ErrHTTP, resp.StatusCode)
	}
	if resp.ContentLength > MaxQuelleBytes {
		return nil, ErrZuGross
	}
	roh, err := io.ReadAll(io.LimitReader(resp.Body, MaxQuelleBytes+1))
	if err != nil {
		return nil, err
	}
	if len(roh) > MaxQuelleBytes {
		return nil, ErrZuGross
	}
	if resp.Header.Get("Content-Encoding") == "gzip" || bytes.HasPrefix(roh, []byte{0x1f, 0x8b}) {
		zr, err := gzip.NewReader(bytes.NewReader(roh))
		if err != nil {
			return nil, ErrKeinText
		}
		ent, err := io.ReadAll(io.LimitReader(zr, MaxQuelleBytes+1))
		if err != nil {
			return nil, ErrKeinText
		}
		if len(ent) > MaxQuelleBytes {
			return nil, ErrZuGross
		}
		roh = ent
	} else if ce := resp.Header.Get("Content-Encoding"); ce != "" && ce != "identity" {
		return nil, ErrKeinText
	}
	return roh, nil
}
