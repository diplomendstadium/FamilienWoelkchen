package dnsfilter

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/AdguardTeam/dnsproxy/upstream"
	"github.com/miekg/dns"
)

// Tor-Pfad (SPEC.md 13.1, 14): DNS-Anfragen von Tor-Geräten beantwortet ein
// zweiter Lauscher mit eigenem Cache und denselben Sperrlisten. Sein
// einziger Upstream ist Tors DNSPort auf Loopback, ohne Fallback und ohne
// Bootstrap über das Netz. Welche Geräte diesen Lauscher erreichen,
// entscheidet die Firewall anhand der Tunneladresse; normale Geräte
// erreichen ihn nicht, Tor-Geräte erreichen den normalen Lauscher nicht.
//
// Trennung je Gerät: Tor teilt Circuits nur zwischen Anfragen derselben
// Absenderadresse (IsolateClientAddr am DNSPort). Der Filter fragt Tor
// deshalb für jedes Gerät von einer eigenen Loopback-Adresse aus
// (127.53.x.y aus dem Index der Tunneladresse; IPv4 und IPv6 desselben
// Geräts ergeben dieselbe Adresse). So sieht ein Exit nur Namen eines
// einzigen Geräts auf einem Circuit. Der gemeinsame Cache bleibt: Er
// verrät höchstens anderen Geräten derselben Instanz etwas, und die gelten
// nicht als Gegner (SPEC.md 14).

// torQuellnetz ist das Loopback-Netz der Absenderadressen je Gerät.
var torQuellnetz = netip.MustParsePrefix("127.53.0.0/16")

// torPruefquelle ist die Absenderadresse der Prüfanfrage (kein Gerät).
var torPruefquelle = netip.MustParseAddr("127.0.0.1")

// TorQuelle liefert die Absenderadresse für ein Gerät mit diesem Index
// (2 bis 65535). Ein ungültiger Index ergibt eine ungültige Adresse.
func TorQuelle(idx int) netip.Addr {
	if idx < 2 || idx > 0xffff {
		return netip.Addr{}
	}
	a := torQuellnetz.Addr().As4()
	a[2], a[3] = byte(idx>>8), byte(idx)
	return netip.AddrFrom4(a)
}

type torQuelleSchluessel struct{}

// mitTorQuelle legt die Absenderadresse für den Tor-Upstream in den Kontext.
func mitTorQuelle(ctx context.Context, q netip.Addr) context.Context {
	return context.WithValue(ctx, torQuelleSchluessel{}, q)
}

// torQuelleAus liest die Absenderadresse; ohne Gerät gilt sie als ungültig.
func torQuelleAus(ctx context.Context) netip.Addr {
	q, _ := ctx.Value(torQuelleSchluessel{}).(netip.Addr)
	return q
}

// TorFrage stellt eine Anfrage an Tors DNSPort von der Absenderadresse q.
type TorFrage func(ctx context.Context, q netip.Addr, req *dns.Msg) (*dns.Msg, error)

// udpTorFrage fragt Tors DNSPort über UDP (Tor nimmt dort nur UDP an).
func udpTorFrage(ziel string) TorFrage {
	return func(ctx context.Context, q netip.Addr, req *dns.Msg) (*dns.Msg, error) {
		c := &dns.Client{Net: "udp", Timeout: TorTimeout, UDPSize: dns.DefaultMsgSize,
			Dialer: &net.Dialer{Timeout: TorTimeout, LocalAddr: net.UDPAddrFromAddrPort(netip.AddrPortFrom(q, 0))}}
		r, _, err := c.ExchangeContext(ctx, req, ziel)
		return r, err
	}
}

// TorTimeout ist die Zeitgrenze einer Auflösung über Tor (ein Circuit zum
// Exit kann einige Sekunden brauchen).
const TorTimeout = 10 * time.Second

// TorPfad ist der einzige Upstream des Tor-Lauschers.
type TorPfad struct {
	frage TorFrage
	now   func() time.Time

	mu            sync.Mutex
	ausfallSeit   time.Time
	letzterCheck  time.Time
	checkOK       bool
	letzteAntwort time.Time
}

// NeuerTorPfad erzeugt den Upstream zu Tors DNSPort (adresse: udp://IP:Port).
func NeuerTorPfad(adresse string, now func() time.Time) (*TorPfad, error) {
	ap, err := netip.ParseAddrPort(strings.TrimPrefix(adresse, "udp://"))
	if err != nil || !strings.HasPrefix(adresse, "udp://") || !ap.Addr().IsLoopback() {
		return nil, errors.New("Tor-DNSPort muss eine UDP-Adresse auf Loopback sein")
	}
	return NeuerTorPfadMit(udpTorFrage(ap.String()), now), nil
}

// NeuerTorPfadMit erzeugt den Pfad aus einer fertigen Anfragefunktion (Tests).
func NeuerTorPfadMit(f TorFrage, now func() time.Time) *TorPfad {
	if now == nil {
		now = time.Now
	}
	return &TorPfad{frage: f, now: now}
}

// TorFrageVon macht aus einem Upstream eine Anfragefunktion, die die
// Absenderadresse nicht beachtet (Tests).
func TorFrageVon(up upstream.Upstream) TorFrage {
	return func(ctx context.Context, _ netip.Addr, req *dns.Msg) (*dns.Msg, error) { return up.Exchange(ctx, req) }
}

// Address implementiert upstream.Upstream.
func (t *TorPfad) Address() string { return "familienwoelkchen-tor" }

// Close implementiert upstream.Upstream (jede Anfrage hat ihren eigenen Socket).
func (t *TorPfad) Close() error { return nil }

var _ upstream.Upstream = (*TorPfad)(nil)

func (t *TorPfad) vermerke(ok bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	n := t.now()
	if ok {
		t.ausfallSeit, t.letzteAntwort = time.Time{}, n
	} else if t.ausfallSeit.IsZero() {
		t.ausfallSeit = n
	}
}

// Exchange fragt Tor von der Absenderadresse des Geräts aus. Fehlt sie im
// Kontext, wird nicht gefragt: Ein gemeinsamer Circuit wäre ein stiller
// Rückfall. Ein Fehler bleibt ein Fehler: Es gibt keinen weiteren Upstream
// (der Proxy antwortet dann SERVFAIL).
func (t *TorPfad) Exchange(ctx context.Context, req *dns.Msg) (*dns.Msg, error) {
	q := torQuelleAus(ctx)
	if !torQuellnetz.Contains(q) {
		return nil, errors.New("Tor-Anfrage ohne Gerätezuordnung")
	}
	resp, err := t.frage(ctx, q, req)
	ok := err == nil && resp != nil
	t.vermerke(ok)
	if !ok && err == nil {
		err = errors.New("keine Antwort von Tor")
	}
	return resp, err
}

// ErrTorPfad meldet einen nicht nutzbaren Tor-Pfad.
var ErrTorPfad = errors.New("Tor-Pfad nicht erreichbar")

// Pruefen fragt Tor mit einer festen, nicht nutzerbezogenen Anfrage
// (SPEC.md 13.2: Prüfung je Ausgangspfad). Nur eine Antwort mit Adresse gilt:
// Sie setzt einen aufgebauten Circuit zu einem Exit voraus.
func (t *TorPfad) Pruefen(ctx context.Context) error {
	m := new(dns.Msg)
	m.SetQuestion("example.com.", dns.TypeA)
	m.RecursionDesired = true
	resp, err := t.frage(ctx, torPruefquelle, m)
	ok := err == nil && resp != nil && resp.Rcode == dns.RcodeSuccess && len(resp.Answer) > 0
	t.mu.Lock()
	t.letzterCheck, t.checkOK = t.now(), ok
	t.mu.Unlock()
	t.vermerke(ok)
	if !ok {
		return ErrTorPfad
	}
	return nil
}

// TorZustand ist der Zustand des Tor-Pfads für Anzeige und Ereignisse.
type TorZustand struct {
	Gewaehlt      bool  `json:"gewaehlt"`
	Erreichbar    bool  `json:"erreichbar"`
	Geprueft      bool  `json:"geprueft"`
	LetzterCheck  int64 `json:"letzter_check"`
	AusfallSeit   int64 `json:"ausfall_seit"`
	LetzteAntwort int64 `json:"letzte_antwort"`
}

// Zustand liefert den Zustand.
func (t *TorPfad) Zustand() TorZustand {
	t.mu.Lock()
	defer t.mu.Unlock()
	return TorZustand{Erreichbar: t.ausfallSeit.IsZero() && (t.checkOK || !t.letzteAntwort.IsZero()),
		Geprueft: !t.letzterCheck.IsZero(), LetzterCheck: unix(t.letzterCheck), AusfallSeit: unix(t.ausfallSeit),
		LetzteAntwort: unix(t.letzteAntwort)}
}
