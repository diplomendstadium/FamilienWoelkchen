package dnsfilter

// Anbieter-Pfad (SPEC.md 12.5, 13.2): Anfragen von Geräten mit Ausgang über
// einen VPN-Anbieter prüft der Filter gegen dieselben Sperrlisten und
// Freigaben; erlaubte Anfragen gehen ausschließlich an den DNS-Server des
// Anbieters, mit einem an die Tunneladresse der Anbieter-Verbindung
// gebundenen Socket. Deren Routingregel führt nur in die Tabelle des
// Anbieter-Pfads, sonst ist das Ziel unerreichbar. Kein Cache, keine
// DoH-Resolver, kein Ausweichweg: Ohne Antwort gibt es SERVFAIL.
//
// Welche Adressen Anbieter-Geräte sind, meldet der WireGuard-Adapter bei
// jedem Abgleich (anbieter.setzen); der Filter speichert die Liste, damit
// sie auch nach seinem Neustart gilt. Ist die gespeicherte Liste unlesbar,
// beantwortet er bis zur nächsten Meldung keine Anfrage aus dem Tunnel.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/miekg/dns"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
)

// AnbieterTimeout begrenzt eine Auflösung über den Anbieter.
const AnbieterTimeout = 5 * time.Second

// maxAnbieterGeraete begrenzt die Liste (zwei Adressen je Gerät).
const maxAnbieterGeraete = 2 * 254

// anbieterPort ist der Port des DNS-Servers des Anbieters (Tests ersetzen ihn).
var anbieterPort uint16 = 53

// AnbieterStand ist die gemeldete und gespeicherte Liste.
type AnbieterStand struct {
	Adressen []string `json:"adressen"`
	DNS4     string   `json:"dns4,omitempty"`
	DNS6     string   `json:"dns6,omitempty"`
	Quelle4  string   `json:"quelle4,omitempty"`
	Quelle6  string   `json:"quelle6,omitempty"`
}

// anbieterZustand ist die geprüfte Form für den Handler.
type anbieterZustand struct {
	quellen map[netip.Addr]bool
	// server und quelle: DNS-Server des Anbieters und Absenderadresse
	// (ungültig: kein Weg, SERVFAIL).
	server, quelle netip.Addr
	// unbekannt: gespeicherte Liste unlesbar, nichts beantworten.
	unbekannt bool
}

func (d *Dienst) anbieterDatei() string {
	if d.AnbieterDatei != "" {
		return d.AnbieterDatei
	}
	return filepath.Join(StateDir, "anbieter.json")
}

// pruefeAnbieter prüft eine Meldung: Geräteadressen nur aus den
// Tunnelnetzen, DNS-Server und Quellen außerhalb davon und paarweise.
func (d *Dienst) pruefeAnbieter(st AnbieterStand) (*anbieterZustand, error) {
	z := &anbieterZustand{quellen: map[netip.Addr]bool{}}
	if len(st.Adressen) > maxAnbieterGeraete {
		return nil, errors.New("strictjson: zu viele Adressen")
	}
	for _, s := range st.Adressen {
		ip, err := netip.ParseAddr(s)
		if err != nil || !(d.n4.Contains(ip) || d.n6.Contains(ip)) || ip == d.a4 || ip == d.a6 {
			return nil, errors.New("strictjson: Geräteadresse")
		}
		z.quellen[ip] = true
	}
	weg := func(dnsS, quelleS string, v4 bool) (netip.Addr, netip.Addr, error) {
		if dnsS == "" && quelleS == "" {
			return netip.Addr{}, netip.Addr{}, nil
		}
		srv, e1 := netip.ParseAddr(dnsS)
		q, e2 := netip.ParseAddr(quelleS)
		if e1 != nil || e2 != nil || srv.Is4() != v4 || q.Is4() != v4 {
			return srv, q, errors.New("strictjson: DNS-Weg")
		}
		for _, ip := range []netip.Addr{srv, q} {
			if d.n4.Contains(ip) || d.n6.Contains(ip) || ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() {
				return srv, q, errors.New("strictjson: DNS-Weg")
			}
		}
		return srv, q, nil
	}
	s4, q4, err := weg(st.DNS4, st.Quelle4, true)
	if err != nil {
		return nil, err
	}
	s6, q6, err := weg(st.DNS6, st.Quelle6, false)
	if err != nil {
		return nil, err
	}
	z.server, z.quelle = s4, q4
	if !s4.IsValid() {
		z.server, z.quelle = s6, q6
	}
	return z, nil
}

// anbieterLaden liest die gespeicherte Liste beim Start.
func (d *Dienst) anbieterLaden() {
	b, err := os.ReadFile(d.anbieterDatei())
	if errors.Is(err, os.ErrNotExist) {
		d.anb.Store(&anbieterZustand{quellen: map[netip.Addr]bool{}})
		return
	}
	var st AnbieterStand
	if err == nil {
		err = strictjson.Decode(b, 64<<10, &st)
	}
	var z *anbieterZustand
	if err == nil {
		z, err = d.pruefeAnbieter(st)
	}
	if err != nil {
		d.Logf("Liste der Anbieter-Geräte unlesbar, keine Antworten bis zur nächsten Meldung: %v", err)
		d.anb.Store(&anbieterZustand{unbekannt: true})
		return
	}
	d.anb.Store(z)
}

// anbieterSetzen übernimmt eine Meldung des WireGuard-Adapters.
func (d *Dienst) anbieterSetzen(st AnbieterStand) error {
	z, err := d.pruefeAnbieter(st)
	if err != nil {
		return err
	}
	slices.Sort(st.Adressen)
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	// Erst speichern, dann wirken: Nach einem Neustart gilt dieselbe Liste.
	if err := dateiErsetzen(d.anbieterDatei(), b); err != nil {
		return err
	}
	d.anb.Store(z)
	return nil
}

// dateiErsetzen schreibt eine Datei des Filters atomar (temporäre Datei,
// fsync, rename) und lässt sie unverändert, wenn der Inhalt gleich ist. Kein
// chown: Der Systemaufruffilter des Dienstes (~@privileged) beendet den
// Prozess bei fchown; die Datei gehört ohnehin dem Dienstkonto.
func dateiErsetzen(pfad string, b []byte) (err error) {
	if alt, e := os.ReadFile(pfad); e == nil && bytes.Equal(alt, b) {
		return nil
	}
	f, err := os.CreateTemp(filepath.Dir(pfad), "."+filepath.Base(pfad)+".neu-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			os.Remove(tmp)
		}
	}()
	if _, err = f.Write(b); err == nil {
		if err = f.Chmod(0o600); err == nil {
			err = f.Sync()
		}
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, pfad)
}

// anbieterFragen beantwortet eine Anfrage über den DNS-Server des
// Anbieters; bei abgeschnittener UDP-Antwort erneut über TCP.
func anbieterFragen(ctx context.Context, z *anbieterZustand, req *dns.Msg) (*dns.Msg, error) {
	if !z.server.IsValid() {
		return nil, errors.New("kein DNS-Server des Anbieters")
	}
	ziel := netip.AddrPortFrom(z.server, anbieterPort).String()
	frage := func(netz string) (*dns.Msg, error) {
		var lokal net.Addr = &net.UDPAddr{IP: z.quelle.AsSlice()}
		if netz == "tcp" {
			lokal = &net.TCPAddr{IP: z.quelle.AsSlice()}
		}
		c := &dns.Client{Net: netz, Timeout: AnbieterTimeout, Dialer: &net.Dialer{LocalAddr: lokal, Timeout: AnbieterTimeout}}
		r, _, err := c.ExchangeContext(ctx, req.Copy(), ziel)
		return r, err
	}
	r, err := frage("udp")
	if err == nil && r != nil && r.Truncated {
		r, err = frage("tcp")
	}
	if err == nil && r == nil {
		err = errors.New("keine Antwort")
	}
	return r, err
}

func (d *Dienst) anbieterFrage(ctx context.Context, z *anbieterZustand, req *dns.Msg) (*dns.Msg, error) {
	if d.anbFragen != nil {
		return d.anbFragen(ctx, z, req)
	}
	return anbieterFragen(ctx, z, req)
}

// anbieterOps sind die Operationen des WireGuard-Adapters zum Anbieter-Pfad.
func (d *Dienst) anbieterOps(ops map[string]lokalrpc.Op) {
	ops["anbieter.setzen"] = lokalrpc.Op{Erlaubt: []string{"fw-wg", "root"}, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
		var st AnbieterStand
		if err := strictjson.Decode(raw, 32<<10, &st); err != nil {
			return nil, err
		}
		return nil, d.anbieterSetzen(st)
	}}
	// anbieter.pruefen weist den Weg nach (SPEC.md 12.5): eine feste, nicht
	// nutzerbezogene Anfrage über den DNS-Server des Anbieters. Nur eine
	// Antwort mit Adresse gilt.
	ops["anbieter.pruefen"] = lokalrpc.Op{Erlaubt: []string{"fw-wg", "root"}, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
		if err := lokalrpc.Leer(raw); err != nil {
			return nil, err
		}
		m := new(dns.Msg)
		m.SetQuestion("example.com.", dns.TypeA)
		m.RecursionDesired = true
		cctx, cancel := context.WithTimeout(ctx, 2*AnbieterTimeout)
		defer cancel()
		r, err := d.anbieterFrage(cctx, d.anb.Load(), m)
		if err != nil || r.Rcode != dns.RcodeSuccess || len(r.Answer) == 0 {
			if err != nil {
				d.Logf("Prüfung über den Anbieter: %v", err)
			}
			return nil, lokalrpc.NeuerFehler("DNS_ANBIETER_NICHT_ERREICHBAR", "Der DNS-Server des Anbieters antwortet gerade nicht durch den Tunnel.")
		}
		return nil, nil
	}}
}
