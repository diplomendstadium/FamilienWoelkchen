package dnsfilter

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/AdguardTeam/dnsproxy/proxy"
	"github.com/AdguardTeam/dnsproxy/upstream"
	"github.com/miekg/dns"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tor"
)

// Feste Namen und Pfade.
const (
	Konto      = "fw-dns"
	SocketGrp  = "fw-dns-api"
	Unit       = "familienwoelkchen-dns.service"
	StateDir   = "/var/lib/familienwoelkchen-dns"
	DBPfad     = StateDir + "/dns.db"
	ListenDir  = StateDir + "/listen"
	RunDir     = "/run/familienwoelkchen-dns"
	Socket     = RunDir + "/dns.sock"
	KonfigPfad = "/etc/familienwoelkchen/dns.json"
	// LaborCA ist nur im Testbuild-Labor vorhanden: die Wurzel, mit der die
	// ACME-Testinstanz auch den Labor-Listenserver signiert.
	LaborCA = "/etc/familienwoelkchen/dns-labor-ca.pem"
	// CacheBytes ist das RAM-Budget des Caches je Ausgangskontext (SPEC.md 13.3).
	CacheBytes = 16 << 20
	// Takte.
	SpeicherTakt = 60 * time.Second
	PruefTakt    = 5 * time.Minute
	// AusfallMeldenAb: so lange muss ein Resolver ununterbrochen ausfallen,
	// bevor ein Ereignis entsteht (SPEC.md 13.2).
	AusfallMeldenAb = time.Hour
	// ListeMeldenAb: so alt muss der letzte erfolgreiche Abruf einer Liste
	// sein, bevor ein Fehler gemeldet wird.
	ListeMeldenAb = 48 * time.Hour
)

// Konfig ist die vom Installer geschriebene Konfiguration.
type Konfig struct {
	// ULA ist das /48 der Installation (wie beim VPN-Adapter).
	ULA string `json:"ula"`
	// IPv6 meldet einen IPv6-Ausgang des Servers (Bootstrap über IPv6).
	IPv6 bool `json:"ipv6"`
	// FilterInitial ist die Wahl der Filterlisten bei der Erstinstallation.
	FilterInitial bool `json:"filterlisten"`
	// Gesperrt sind die eigenen öffentlichen Adressen (nie Abrufziel).
	Gesperrt []string `json:"eigene_adressen"`
}

// Netze liefert die Tunnelnetze und die Serveradressen darin.
func (k Konfig) Netze() (n4, n6 netip.Prefix, a4, a6 netip.Addr, err error) {
	p, err := netip.ParsePrefix(k.ULA)
	if err != nil || p.Bits() != 48 || !p.Addr().Is6() || p.Addr().As16()[0] != 0xfd {
		return n4, n6, a4, a6, errors.New("ULA-Präfix ungültig")
	}
	b := p.Addr().As16()
	b[7] = 1
	n6 = netip.PrefixFrom(netip.AddrFrom16(b), 64)
	b[15] = 1
	a6 = netip.AddrFrom16(b)
	n4 = netip.MustParsePrefix("10.218.0.0/24")
	a4 = netip.MustParseAddr("10.218.0.1")
	return n4, n6, a4, a6, nil
}

// Dienst ist der laufende DNS-Filter.
type Dienst struct {
	K         Konfig
	Sp        *Speicher
	Abrufer   *Abrufer
	ListenDir string
	// Plattenstufe liefert 0 bis 4 (D0 bis D4, SPEC.md 19.2).
	Plattenstufe func() int
	Melde        func(code, param string)
	Behoben      func(code, param string)
	Logf         func(format string, args ...any)
	Now          func() time.Time
	// TorGewaehlt meldet die Wahl des Tor-Modus (Prüfung und Ereignis des
	// Tor-Pfads nur dann, SPEC.md 13.2).
	TorGewaehlt func() bool
	// TorUpstream ersetzt Tors DNSPort (nur Tests).
	TorUpstream string
	// AnbieterDatei ersetzt den Speicherort der Anbieter-Liste (nur Tests).
	AnbieterDatei string

	n4, n6  netip.Prefix
	a4, a6  netip.Addr
	tab     atomic.Pointer[Tabelle]
	tabZeit atomic.Int64
	kette   atomic.Pointer[Kette]
	z       *Zaehler
	px      *proxy.Proxy
	tor     *TorPfad
	pxTor   *proxy.Proxy
	// anb sind die Anbieter-Geräte und ihr DNS-Weg (SPEC.md 12.5).
	anb atomic.Pointer[anbieterZustand]
	// anbFragen ersetzt die Anfrage beim Anbieter (nur Tests).
	anbFragen func(context.Context, *anbieterWeg, *dns.Msg) (*dns.Msg, error)

	aktMu      sync.Mutex
	laeuft     atomic.Bool
	naechste   atomic.Int64
	pausiert   atomic.Bool
	gemeldetMu sync.Mutex
	gemeldet   map[string]bool
}

// wechsel ist der feste Upstream des Proxys; er reicht an die aktuelle Kette
// weiter, damit geänderte Resolver ohne Neustart wirken.
type wechsel struct{ d *Dienst }

func (w wechsel) Exchange(ctx context.Context, m *dns.Msg) (*dns.Msg, error) {
	return w.d.kette.Load().Exchange(ctx, m)
}
func (w wechsel) Address() string { return "familienwoelkchen" }
func (w wechsel) Close() error    { return nil }

var _ upstream.Upstream = wechsel{}

func (d *Dienst) vorbelegen() error {
	if d.Logf == nil {
		d.Logf = log.Printf
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	for _, f := range []*func(string, string){&d.Melde, &d.Behoben} {
		if *f == nil {
			*f = func(string, string) {}
		}
	}
	if d.Plattenstufe == nil {
		d.Plattenstufe = func() int { return 0 }
	}
	if d.TorGewaehlt == nil {
		d.TorGewaehlt = func() bool { return false }
	}
	if d.TorUpstream == "" {
		d.TorUpstream = tor.DNSUpstream()
	}
	if d.ListenDir == "" {
		d.ListenDir = ListenDir
	}
	d.gemeldet = map[string]bool{}
	var err error
	d.n4, d.n6, d.a4, d.a6, err = d.K.Netze()
	if err != nil {
		return err
	}
	d.z = NeuerZaehler()
	d.tab.Store(LeereTabelle)
	d.anb.Store(leererAnbieterZustand())
	d.tor, err = NeuerTorPfad(d.TorUpstream, d.Now)
	return err
}

// Vorbereiten lädt Filterset und Resolver ohne Netzzugriff.
func (d *Dienst) Vorbereiten(ctx context.Context) error {
	if err := d.vorbelegen(); err != nil {
		return err
	}
	if err := d.Sp.StartVermerken(ctx); err != nil {
		return err
	}
	d.anbieterLaden()
	if err := d.resolverLaden(ctx); err != nil {
		return err
	}
	if err := d.Neuaufbau(ctx); err != nil {
		d.Logf("Filterset nicht ladbar: %v", err)
	}
	return nil
}

func (d *Dienst) resolverLaden(ctx context.Context) error {
	rs, err := d.Sp.Resolverliste(ctx)
	if err != nil {
		return err
	}
	k, err := NeueKette(rs, d.K.IPv6, d.Now)
	if err != nil {
		return err
	}
	k.Versuch = d.z.Versuch
	if alt := d.kette.Swap(k); alt != nil {
		time.AfterFunc(30*time.Second, func() { alt.Close() })
	}
	return nil
}

// FilterAktiv meldet die Wahl der Filterlisten (SPEC.md 3.3.1).
func (d *Dienst) FilterAktiv(ctx context.Context) bool {
	return d.Sp.Einstellung(ctx, "filter_aktiv") == "1"
}

func (d *Dienst) listenDatei(id string) string { return filepath.Join(d.ListenDir, id+".regeln") }

// Neuaufbau baut das Filterset aus den gespeicherten Listen und schaltet es
// atomar um. Ohne gewählte Filterlisten ist es leer.
func (d *Dienst) Neuaufbau(ctx context.Context) error {
	if !d.FilterAktiv(ctx) {
		d.tab.Store(LeereTabelle)
		d.tabZeit.Store(d.Now().Unix())
		d.speicherFreigeben()
		return nil
	}
	qs, err := d.Sp.Quellen(ctx)
	if err != nil {
		return err
	}
	// Listen einzeln lesen und kompakt sammeln (B-S9-7); das gültige
	// Filterset bleibt bis zur Umschaltung aktiv.
	var a aufbau
	var fehler, ids []string
	for _, q := range qs {
		if !q.Aktiv {
			continue
		}
		b, err := os.ReadFile(d.listenDatei(q.ID))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		// Bit der Listenmaske (SPEC.md 13.3); eine beschädigte Liste trägt
		// nichts bei und behält ihr Bit, damit die Zuordnung stimmt.
		a.liste(len(ids))
		ids = append(ids, q.ID)
		if err != nil || a.text(b) != nil {
			fehler = append(fehler, q.ID)
		}
	}
	for _, n := range d.Freigaben(ctx) {
		a.aus.addString(n)
	}
	t := a.tabelle()
	t.Listen = ids
	d.tab.Store(t)
	d.tabZeit.Store(d.Now().Unix())
	d.speicherFreigeben()
	if len(fehler) > 0 {
		return fmt.Errorf("Listen nicht lesbar: %s", strings.Join(fehler, ", "))
	}
	return nil
}

// MaxFreigaben begrenzt die eigenen Freigaben.
const MaxFreigaben = 200

// Freigaben sind vom Betreiber freigegebene Namen samt Unternamen; sie
// gehen jeder Listensperre vor (Ausnahmeverfahren bei Fehlalarmen).
func (d *Dienst) Freigaben(ctx context.Context) []string {
	v := d.Sp.Einstellung(ctx, "freigaben")
	if v == "" {
		return nil
	}
	return strings.Split(v, "\n")
}

// PruefeFreigaben normalisiert eine Eingabe (ein Name je Zeile).
func PruefeFreigaben(namen []string) ([]string, error) {
	m := map[string]bool{}
	for _, n := range namen {
		n = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(n), "."))
		n = strings.TrimPrefix(n, "*.")
		if n == "" {
			continue
		}
		if !GueltigerName(n) {
			return nil, fmt.Errorf("„%s“ ist kein gültiger Name.", n)
		}
		m[n] = true
	}
	if len(m) > MaxFreigaben {
		return nil, fmt.Errorf("Höchstens %d Freigaben sind möglich.", MaxFreigaben)
	}
	out := make([]string, 0, len(m))
	for n := range m {
		out = append(out, n)
	}
	return sortiertEindeutig(out), nil
}

func (d *Dienst) speicherFreigeben() {
	runtime.GC()
	debug.FreeOSMemory()
}

// Handler entscheidet über jede Anfrage (SPEC.md 13.1, 13.3).
func (d *Dienst) Handler(ctx context.Context, p *proxy.Proxy, dctx *proxy.DNSContext) error {
	return d.beantworten(ctx, p, dctx, d.anb.Load())
}

// HandlerTor beantwortet Anfragen am Tor-Lauscher. Sein einziger Upstream ist
// Tors DNSPort; die Zuordnung zu VPN-Anbietern gilt hier nie, auch wenn sie nach
// einem Moduswechsel noch veraltet ist (Audit v2.3, M-12).
func (d *Dienst) HandlerTor(ctx context.Context, p *proxy.Proxy, dctx *proxy.DNSContext) error {
	return d.beantworten(ctx, p, dctx, leererAnbieterZustand())
}

func (d *Dienst) beantworten(ctx context.Context, p *proxy.Proxy, dctx *proxy.DNSContext, anb *anbieterZustand) error {
	src := dctx.Addr.Addr().Unmap()
	if !(d.n4.Contains(src) || d.n6.Contains(src)) || src == d.a4 || src == d.a6 {
		// Kein offener Resolver: nur Geräte im Tunnel erhalten Antworten.
		if dctx.Req != nil {
			dctx.Res = new(dns.Msg).SetRcode(dctx.Req, dns.RcodeRefused)
		}
		return nil
	}
	if dctx.Req == nil || len(dctx.Req.Question) != 1 || dctx.Req.Opcode != dns.OpcodeQuery {
		d.z.Zaehle(src, Fehler)
		if dctx.Req != nil {
			dctx.Res = new(dns.Msg).SetRcode(dctx.Req, dns.RcodeFormatError)
		}
		return nil
	}
	d.z.Zaehle(src, Eingegangen)
	if anb.unbekannt {
		// Unklar, welche Geräte über den Anbieter gehen: nichts beantworten,
		// bis der WireGuard-Adapter die Liste neu meldet.
		d.z.Zaehle(src, Fehler)
		dctx.Res = new(dns.Msg).SetRcode(dctx.Req, dns.RcodeServerFailure)
		return nil
	}
	// Die Sperrentscheidung fällt vor jeder Cacheantwort.
	if tab := d.tab.Load(); tab != nil {
		if g, m := tab.Treffer(dctx.Req.Question[0].Name); g {
			d.z.Zaehle(src, Gesperrt)
			d.z.Listen(tab.Listen, m)
			dctx.Res = new(dns.Msg).SetRcode(dctx.Req, dns.RcodeNameError)
			dctx.Res.RecursionAvailable = true
			return nil
		}
	}
	if weg, ok := anb.quellen[src]; ok {
		// Anbieter-Gerät: nur der DNS-Server seiner Verbindung durch deren
		// Tunnel, ohne Cache und ohne Ausweichweg (SPEC.md 12.5).
		cctx, cancel := context.WithTimeout(ctx, 2*AnbieterTimeout)
		r, err := d.anbieterFrage(cctx, weg, dctx.Req)
		cancel()
		if err != nil {
			d.z.Zaehle(src, Fehler)
			dctx.Res = new(dns.Msg).SetRcode(dctx.Req, dns.RcodeServerFailure)
			return nil
		}
		r.Id = dctx.Req.Id
		dctx.Res = r
		if r.Rcode == dns.RcodeSuccess || r.Rcode == dns.RcodeNameError {
			d.z.Zaehle(src, Weitergeleitet)
		} else {
			d.z.Zaehle(src, Fehler)
		}
		return nil
	}
	// Für den Tor-Upstream: eigene Absenderadresse je Gerät (SPEC.md 14).
	err := p.Resolve(mitTorQuelle(ctx, TorQuelle(d.geraeteIndex(src))), dctx)
	switch {
	case err != nil || dctx.Res == nil:
		d.z.Zaehle(src, Fehler)
		if dctx.Res == nil {
			dctx.Res = new(dns.Msg).SetRcode(dctx.Req, dns.RcodeServerFailure)
		}
		return nil
	case ausCache(dctx):
		d.z.Zaehle(src, AusCache)
	case dctx.Res.Rcode == dns.RcodeSuccess || dctx.Res.Rcode == dns.RcodeNameError:
		// Eine Upstream-Sperre oder ein Upstream-NXDOMAIN ist eine
		// weitergeleitete Antwort, kein lokaler Listentreffer.
		d.z.Zaehle(src, Weitergeleitet)
	default:
		d.z.Zaehle(src, Fehler)
	}
	return nil
}

// geraeteIndex liefert den Index einer Tunneladresse (0: keine Geräteadresse).
// IPv4 und IPv6 desselben Geräts haben denselben Index.
func (d *Dienst) geraeteIndex(a netip.Addr) int {
	switch {
	case a.Is4() && d.n4.Contains(a):
		return int(a.As4()[3])
	case a.Is6() && d.n6.Contains(a):
		b := a.As16()
		return int(b[14])<<8 | int(b[15])
	}
	return 0
}

func ausCache(dctx *proxy.DNSContext) bool {
	s := dctx.QueryStatistics()
	if s == nil {
		return false
	}
	m := s.Main()
	return len(m) == 1 && m[0].IsCached
}

// adresseVorhanden prüft, ob a einer Schnittstelle zugeordnet ist.
func adresseVorhanden(a netip.Addr) bool {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, x := range addrs {
		if p, err := netip.ParsePrefix(x.String()); err == nil && p.Addr() == a {
			return true
		}
	}
	return false
}

// lauscher liefert die Adressen auf den Tunneladressen des Servers.
func (d *Dienst) lauscher(port int) ([]*net.UDPAddr, []*net.TCPAddr) {
	udp := []*net.UDPAddr{{IP: d.a4.AsSlice(), Port: port}}
	tcp := []*net.TCPAddr{{IP: d.a4.AsSlice(), Port: port}}
	if adresseVorhanden(d.a6) {
		udp = append(udp, &net.UDPAddr{IP: d.a6.AsSlice(), Port: port})
		tcp = append(tcp, &net.TCPAddr{IP: d.a6.AsSlice(), Port: port})
	} else {
		d.Logf("IPv6-Tunneladresse fehlt; DNS auf Port %d nur über IPv4", port)
	}
	return udp, tcp
}

// Starten öffnet die Lauscher auf den Tunneladressen des Servers: Port 53
// für normale Geräte (verschlüsselte Resolver) und den Tor-Lauscher.
func (d *Dienst) Starten(ctx context.Context) error {
	udp, tcp := d.lauscher(53)
	px, err := d.neuerProxy(udp, tcp, wechsel{d}, d.Handler)
	if err != nil {
		return err
	}
	if err := px.Start(ctx); err != nil {
		return err
	}
	d.px = px
	udp, tcp = d.lauscher(tor.FilterPort)
	pt, err := d.neuerProxy(udp, tcp, d.tor, d.HandlerTor)
	if err != nil {
		return err
	}
	if err := pt.Start(ctx); err != nil {
		return err
	}
	d.pxTor = pt
	return nil
}

// neuerProxy erzeugt einen Lauscher mit genau einem Upstream und eigenem
// Cache (16 MiB je Ausgangskontext, SPEC.md 13.3).
func (d *Dienst) neuerProxy(udp []*net.UDPAddr, tcp []*net.TCPAddr, up upstream.Upstream, h proxy.HandlerFunc) (*proxy.Proxy, error) {
	return proxy.New(&proxy.Config{
		UDPListenAddr: udp, TCPListenAddr: tcp,
		UpstreamConfig: &proxy.UpstreamConfig{Upstreams: []upstream.Upstream{up}},
		UpstreamMode:   proxy.UpstreamModeLoadBalance,
		CacheEnabled:   true, CacheSizeBytes: CacheBytes,
		RefuseAny:      true,
		RequestHandler: h,
		MaxGoroutines:  256,
		Logger:         slog.New(slog.DiscardHandler),
	})
}

// Beenden schließt den Proxy und speichert die letzten Summen.
func (d *Dienst) Beenden() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if d.px != nil {
		d.px.Shutdown(ctx)
	}
	if d.pxTor != nil {
		d.pxTor.Shutdown(ctx)
	}
	if d.Plattenstufe() < 4 {
		if err := d.Sp.Speichern(ctx, d.z); err == nil {
			d.Sp.EndeVermerken(ctx)
		}
	}
}

// naechsterLauf liefert den nächsten Aktualisierungszeitpunkt: 03:00 Uhr
// Europe/Berlin mit bis zu 20 Minuten zufälliger Verschiebung (SPEC.md 13.1).
func naechsterLauf(now time.Time, verschiebung time.Duration) time.Time {
	b := now.In(berlin)
	t := time.Date(b.Year(), b.Month(), b.Day(), 3, 0, 0, 0, berlin).Add(verschiebung)
	if !t.After(now) {
		t = time.Date(b.Year(), b.Month(), b.Day()+1, 3, 0, 0, 0, berlin).Add(verschiebung)
	}
	return t
}

var berlin = func() *time.Location {
	l, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		return time.UTC
	}
	return l
}()

// Laufen führt Speicherung, Resolverprüfung und Listenaktualisierung aus.
func (d *Dienst) Laufen(ctx context.Context) {
	sp := time.NewTicker(SpeicherTakt)
	defer sp.Stop()
	pr := time.NewTicker(PruefTakt)
	defer pr.Stop()
	go d.pruefen(ctx)
	planen := func() *time.Timer {
		t := naechsterLauf(d.Now(), time.Duration(rand.Int64N(int64(20*time.Minute))))
		d.naechste.Store(t.Unix())
		return time.NewTimer(time.Until(t))
	}
	lauf := planen()
	defer lauf.Stop()
	// Fehlt eine gewählte Liste noch ganz (Erstinstallation), sofort laden.
	if d.FilterAktiv(ctx) && d.listeFehlt(ctx) {
		go d.Aktualisieren(ctx)
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-sp.C:
			if d.Plattenstufe() < 4 {
				if err := d.Sp.Speichern(ctx, d.z); err != nil {
					d.Logf("Zähler nicht gespeichert: %v", err)
				}
			}
		case <-pr.C:
			go d.pruefen(ctx)
		case <-lauf.C:
			go d.Aktualisieren(ctx)
			lauf = planen()
		}
	}
}

func (d *Dienst) listeFehlt(ctx context.Context) bool {
	qs, err := d.Sp.Quellen(ctx)
	if err != nil {
		return false
	}
	for _, q := range qs {
		if _, err := os.Stat(d.listenDatei(q.ID)); q.Aktiv && err != nil {
			return true
		}
	}
	return false
}

// pruefen prüft die Resolver und meldet lange Ausfälle.
func (d *Dienst) pruefen(ctx context.Context) {
	k := d.kette.Load()
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	k.Pruefen(cctx)
	cancel()
	now := d.Now()
	for _, z := range k.Zustand() {
		p := fmt.Sprintf("rang%d", z.Rang)
		if z.AusfallSeit != 0 && now.Sub(time.Unix(z.AusfallSeit, 0)) > AusfallMeldenAb {
			d.melde("DNS_RESOLVER_AUSFALL", p)
		} else if z.AusfallSeit == 0 {
			d.behoben("DNS_RESOLVER_AUSFALL", p)
		}
	}
	d.torPruefen(ctx)
}

// torPruefen prüft den Tor-Pfad getrennt (SPEC.md 13.2), aber nur bei
// gewähltem Tor-Modus; abgewählt gibt es nichts zu melden.
func (d *Dienst) torPruefen(ctx context.Context) {
	if !d.TorGewaehlt() {
		d.behoben("DNS_TOR_AUSFALL", "tor")
		return
	}
	cctx, cancel := context.WithTimeout(ctx, TorTimeout+5*time.Second)
	d.tor.Pruefen(cctx)
	cancel()
	z := d.tor.Zustand()
	if z.AusfallSeit != 0 && d.Now().Sub(time.Unix(z.AusfallSeit, 0)) > AusfallMeldenAb {
		d.melde("DNS_TOR_AUSFALL", "tor")
	} else if z.AusfallSeit == 0 {
		d.behoben("DNS_TOR_AUSFALL", "tor")
	}
}

func (d *Dienst) melde(code, p string) {
	d.gemeldetMu.Lock()
	k := code + "/" + p
	neu := !d.gemeldet[k]
	d.gemeldet[k] = true
	d.gemeldetMu.Unlock()
	if neu {
		d.Melde(code, p)
	}
}

func (d *Dienst) behoben(code, p string) {
	d.gemeldetMu.Lock()
	k := code + "/" + p
	war := d.gemeldet[k]
	delete(d.gemeldet, k)
	d.gemeldetMu.Unlock()
	if war {
		d.Behoben(code, p)
	}
}

// Fehlerklassen eines Listenabrufs (Anzeige in der VPN-Oberfläche).
const (
	FehlerAbruf      = "ABRUF"
	FehlerZuGross    = "ZU_GROSS"
	FehlerKeinText   = "KEIN_TEXT"
	FehlerLeer       = "LEER"
	FehlerUngueltig  = "UNGUELTIG"
	FehlerZuKlein    = "ZU_KLEIN"
	FehlerGesamt     = "GESAMT_ZU_GROSS"
	FehlerNichtErlbt = "NICHT_ERLAUBT"
)

// Plausibel prüft einen neuen Regelsatz gegen den bisherigen Stand: Ein
// leerer, überwiegend ungültiger oder stark geschrumpfter Download ersetzt
// die alte gültige Fassung nicht (SPEC.md 13.1).
func Plausibel(r *Regelsatz, bisher int) string {
	switch {
	case r.Gueltig == 0:
		return FehlerLeer
	case r.Zeilen > 0 && r.Verworfen*2 > r.Zeilen:
		return FehlerUngueltig
	case bisher > 0 && r.Anzahl()*4 < bisher:
		return FehlerZuKlein
	}
	return ""
}

func fehlerKlasse(err error) string {
	switch {
	case errors.Is(err, ErrZuGross):
		return FehlerZuGross
	case errors.Is(err, ErrKeinText):
		return FehlerKeinText
	case errors.Is(err, ErrNichtErlaubt):
		return FehlerNichtErlbt
	}
	return FehlerAbruf
}

func ereignisParam(id string) string {
	for _, q := range Standardquellen {
		if q.ID == id {
			return id
		}
	}
	return "eigene"
}

// Aktualisieren lädt alle gewählten Listen nacheinander (SPEC erlaubt zwei
// gleichzeitig; einzeln bleibt die Spitze kleiner, B-S9-7),
// übernimmt nur plausible Fassungen und schaltet danach um.
func (d *Dienst) Aktualisieren(ctx context.Context) {
	if !d.aktMu.TryLock() {
		return
	}
	defer d.aktMu.Unlock()
	if !d.FilterAktiv(ctx) {
		return
	}
	if d.Plattenstufe() >= 2 {
		// D2: Listen-Neubauten pausieren, gültiges Filterset behalten.
		d.pausiert.Store(true)
		return
	}
	d.pausiert.Store(false)
	d.laeuft.Store(true)
	defer d.laeuft.Store(false)
	qs, err := d.Sp.Quellen(ctx)
	if err != nil {
		return
	}
	os.MkdirAll(d.ListenDir, 0o700)
	var gesamt atomic.Int64
	var geaendert atomic.Bool
	sem := make(chan struct{}, ParalleleAbrufe)
	var wg sync.WaitGroup
	for _, q := range qs {
		if !q.Aktiv {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(q Quelle) {
			defer func() { <-sem; wg.Done() }()
			if d.aktualisiereListe(ctx, q, &gesamt) {
				geaendert.Store(true)
			}
		}(q)
	}
	wg.Wait()
	if geaendert.Load() {
		if err := d.Neuaufbau(ctx); err != nil {
			d.Logf("Neuaufbau: %v", err)
		}
	}
}

// aktualisiereListe liefert true, wenn sich der wirksame Inhalt geändert hat.
func (d *Dienst) aktualisiereListe(ctx context.Context, q Quelle, gesamt *atomic.Int64) bool {
	st, _ := d.Sp.Stand(ctx, q.ID)
	now := d.Now()
	st.LetzterVersuch = now.Unix()
	fehler := func(klasse string) bool {
		st.Fehler = klasse
		d.Sp.SetzeStand(ctx, q.ID, st)
		if st.LetzterErfolg == 0 || now.Sub(time.Unix(st.LetzterErfolg, 0)) > ListeMeldenAb {
			d.melde("DNS_LISTE_FEHLER", ereignisParam(q.ID))
		}
		return false
	}
	roh, err := d.Abrufer.Laden(ctx, q.URL)
	if err != nil {
		return fehler(fehlerKlasse(err))
	}
	if gesamt.Add(int64(len(roh))) > MaxGesamtBytes {
		return fehler(FehlerGesamt)
	}
	r, err := Normalisieren(roh)
	if err != nil {
		return fehler(fehlerKlasse(err))
	}
	if k := Plausibel(r, st.Eintraege); k != "" {
		return fehler(k)
	}
	text := r.Text()
	sum := sha256.Sum256(text)
	h := hex.EncodeToString(sum[:])
	neu := h != st.SHA256
	if _, err := os.Stat(d.listenDatei(q.ID)); err != nil {
		neu = true
	}
	if neu {
		tmp := d.listenDatei(q.ID) + ".neu"
		if err := os.WriteFile(tmp, text, 0o600); err != nil {
			return fehler(FehlerAbruf)
		}
		if err := os.Rename(tmp, d.listenDatei(q.ID)); err != nil {
			os.Remove(tmp)
			return fehler(FehlerAbruf)
		}
		st.InhaltGeaendert, st.SHA256 = now.Unix(), h
	}
	st.LetzterErfolg, st.Fehler = now.Unix(), ""
	st.Eintraege, st.Zeilen, st.Verworfen, st.Bytes = r.Anzahl(), r.Zeilen, r.Verworfen, int64(len(roh))
	d.Sp.SetzeStand(ctx, q.ID, st)
	d.behoben("DNS_LISTE_FEHLER", ereignisParam(q.ID))
	return neu
}

// Operationen des Sockets (SPEC.md 21.2: DNS totals, lists/resolvers; Listen
// und Resolver ändern, kontrolliert aktualisieren).

// ListeAnsicht ist eine Liste mit Abrufzustand.
type ListeAnsicht struct {
	Quelle
	Stand
	// Eindeutig sind die Einträge, die nur diese Liste sperrt (-1: nicht im
	// aktiven Filterset).
	Eindeutig int `json:"eindeutig"`
}

// Status ist der Zustand des Filters.
type Status struct {
	FilterAktiv   bool              `json:"filter_aktiv"`
	Regeln        int               `json:"regeln"`
	FiltersetSeit int64             `json:"filterset_seit"`
	Laeuft        bool              `json:"aktualisierung_laeuft"`
	Naechste      int64             `json:"naechste_aktualisierung"`
	Pausiert      bool              `json:"pausiert_platte"`
	Listen        []ListeAnsicht    `json:"listen"`
	Freigaben     []string          `json:"freigaben"`
	Resolver      []ResolverZustand `json:"resolver"`
	Notanker      bool              `json:"notanker"`
	Statistik     Statistik         `json:"statistik"`
	CacheMiB      int               `json:"cache_mib"`
	Tor           TorZustand        `json:"tor"`
}

var (
	oberflaeche = []string{"fw-vpn", "root"}
	lesend      = []string{"fw-vpn", "root", "fw-monitor"}
)

func eingabe(msg string) error { return lokalrpc.NeuerFehler("DNS_EINGABE", msg) }

// PruefeTitel prüft den Anzeigenamen einer eigenen Liste.
func PruefeTitel(t string) (string, error) {
	t = strings.TrimSpace(t)
	if t == "" || utf8.RuneCountInString(t) > 60 {
		return "", errors.New("Bitte einen Namen mit höchstens 60 Zeichen angeben.")
	}
	for _, r := range t {
		if !(unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(" -_.:()/+&", r)) {
			return "", errors.New("Der Name darf nur Buchstaben, Ziffern, Leerzeichen und - _ . : ( ) / + & enthalten.")
		}
	}
	return t, nil
}

// StatusLesen liefert den Zustand für die Oberfläche.
func (d *Dienst) StatusLesen(ctx context.Context) (Status, error) {
	st := Status{FilterAktiv: d.FilterAktiv(ctx), Regeln: d.tab.Load().Anzahl(), FiltersetSeit: d.tabZeit.Load(),
		Laeuft: d.laeuft.Load(), Naechste: d.naechste.Load(), Pausiert: d.pausiert.Load(),
		Notanker: d.kette.Load().NotankerAktiv(), CacheMiB: CacheBytes >> 20}
	qs, err := d.Sp.Quellen(ctx)
	if err != nil {
		return st, err
	}
	tab := d.tab.Load()
	for _, q := range qs {
		s, _ := d.Sp.Stand(ctx, q.ID)
		la := ListeAnsicht{Quelle: q, Stand: s, Eindeutig: -1}
		if tab != nil {
			if i := slices.Index(tab.Listen, q.ID); i >= 0 && i < len(tab.Eindeutig) {
				la.Eindeutig = tab.Eindeutig[i]
			}
		}
		st.Listen = append(st.Listen, la)
	}
	st.Freigaben = d.Freigaben(ctx)
	st.Resolver = d.kette.Load().Zustand()
	st.Tor = d.tor.Zustand()
	st.Tor.Gewaehlt = d.TorGewaehlt()
	st.Statistik, err = d.Sp.LiesStatistik(ctx)
	return st, err
}

func (d *Dienst) neuerAufbauSpaeter() {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := d.Neuaufbau(ctx); err != nil {
			d.Logf("Neuaufbau: %v", err)
		}
		if d.listeFehlt(ctx) {
			d.Aktualisieren(ctx)
		}
	}()
}

// Ops liefert die Operationsliste.
func (d *Dienst) Ops() map[string]lokalrpc.Op {
	ops := map[string]lokalrpc.Op{
		"status": {Erlaubt: lesend, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			if err := lokalrpc.Leer(raw); err != nil {
				return nil, err
			}
			return d.StatusLesen(ctx)
		}},
		"liste.aktiv": {Erlaubt: oberflaeche, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			var a struct {
				ID    string `json:"id"`
				Aktiv bool   `json:"aktiv"`
			}
			if err := strictjson.Decode(raw, 128, &a); err != nil {
				return nil, err
			}
			res, err := d.Sp.DB.ExecContext(ctx, `UPDATE filter_source SET aktiv = ? WHERE id = ?`, a.Aktiv, a.ID)
			if err != nil {
				return nil, err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return nil, eingabe("Diese Liste gibt es nicht.")
			}
			d.neuerAufbauSpaeter()
			return nil, nil
		}},
		"liste.neu": {Erlaubt: oberflaeche, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			var a struct {
				URL   string `json:"url"`
				Titel string `json:"titel"`
			}
			if err := strictjson.Decode(raw, 1024, &a); err != nil {
				return nil, err
			}
			if _, err := PruefeURL(a.URL); err != nil {
				return nil, eingabe(err.Error())
			}
			titel, err := PruefeTitel(a.Titel)
			if err != nil {
				return nil, eingabe(err.Error())
			}
			qs, err := d.Sp.Quellen(ctx)
			if err != nil {
				return nil, err
			}
			if len(qs) >= MaxQuellen {
				return nil, eingabe(fmt.Sprintf("Es sind höchstens %d Listen möglich.", MaxQuellen))
			}
			belegt := map[string]bool{}
			for _, q := range qs {
				belegt[q.ID] = true
				if q.URL == a.URL {
					return nil, eingabe("Diese Liste ist schon eingetragen.")
				}
			}
			id := ""
			for i := 1; i <= 99; i++ {
				if c := fmt.Sprintf("U%d", i); !belegt[c] {
					id = c
					break
				}
			}
			tx, err := d.Sp.DB.BeginTx(ctx, nil)
			if err != nil {
				return nil, err
			}
			defer tx.Rollback()
			if _, err := tx.ExecContext(ctx, `INSERT INTO filter_source (id, pos, url, titel, lizenz, standard, aktiv)
				VALUES (?, (SELECT coalesce(max(pos), 0) + 1 FROM filter_source), ?, ?, 'vom Betreiber eingetragen; Nutzungsrechte selbst prüfen', 0, 1)`,
				id, a.URL, titel); err != nil {
				return nil, err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO filter_state (id) VALUES (?)`, id); err != nil {
				return nil, err
			}
			if err := tx.Commit(); err != nil {
				return nil, err
			}
			go d.Aktualisieren(context.Background())
			return map[string]string{"id": id}, nil
		}},
		"liste.entfernen": {Erlaubt: oberflaeche, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			var a struct {
				ID string `json:"id"`
			}
			if err := strictjson.Decode(raw, 128, &a); err != nil {
				return nil, err
			}
			res, err := d.Sp.DB.ExecContext(ctx, `DELETE FROM filter_source WHERE id = ?`, a.ID)
			if err != nil {
				return nil, err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return nil, eingabe("Diese Liste gibt es nicht.")
			}
			os.Remove(d.listenDatei(a.ID))
			// Die Zähler der Liste gehen mit ihr (SPEC.md 13.3).
			if err := d.Sp.ListenZaehlerEntfernen(ctx, a.ID); err != nil {
				d.Logf("Zähler der Liste %s nicht entfernt: %v", a.ID, err)
			}
			d.neuerAufbauSpaeter()
			return nil, nil
		}},
		"listen.standard": {Erlaubt: oberflaeche, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			if err := lokalrpc.Leer(raw); err != nil {
				return nil, err
			}
			for i, q := range Standardquellen {
				if _, err := d.Sp.DB.ExecContext(ctx, `INSERT INTO filter_source (id, pos, url, titel, lizenz, standard, aktiv)
					VALUES (?, ?, ?, ?, ?, 1, 1) ON CONFLICT (id) DO UPDATE SET url = excluded.url, titel = excluded.titel,
					lizenz = excluded.lizenz, aktiv = 1, pos = excluded.pos`, q.ID, i, q.URL, q.Titel, q.Lizenz); err != nil {
					return nil, err
				}
				d.Sp.DB.ExecContext(ctx, `INSERT OR IGNORE INTO filter_state (id) VALUES (?)`, q.ID)
			}
			d.neuerAufbauSpaeter()
			return nil, nil
		}},
		"freigaben.setzen": {Erlaubt: oberflaeche, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			var a struct {
				Namen []string `json:"namen"`
			}
			if err := strictjson.Decode(raw, 64<<10, &a); err != nil {
				return nil, err
			}
			namen, err := PruefeFreigaben(a.Namen)
			if err != nil {
				return nil, eingabe(err.Error())
			}
			if err := d.Sp.SetzeEinstellung(ctx, "freigaben", strings.Join(namen, "\n")); err != nil {
				return nil, err
			}
			d.neuerAufbauSpaeter()
			return map[string]int{"anzahl": len(namen)}, nil
		}},
		"listen.aktualisieren": {Erlaubt: oberflaeche, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			if err := lokalrpc.Leer(raw); err != nil {
				return nil, err
			}
			if !d.FilterAktiv(ctx) {
				return nil, eingabe("Die DNS-Filterlisten sind abgewählt.")
			}
			if d.laeuft.Load() {
				return map[string]bool{"gestartet": false}, nil
			}
			go d.Aktualisieren(context.Background())
			return map[string]bool{"gestartet": true}, nil
		}},
		"resolver.setzen": {Erlaubt: oberflaeche, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			var a struct {
				Rang      int      `json:"rang"`
				URL       string   `json:"url"`
				Bootstrap []string `json:"bootstrap"`
			}
			if err := strictjson.Decode(raw, 1024, &a); err != nil {
				return nil, err
			}
			r := Resolver{Rang: a.Rang, URL: a.URL}
			for _, s := range a.Bootstrap {
				ip, err := netip.ParseAddr(strings.TrimSpace(s))
				if err != nil {
					return nil, eingabe("„" + s + "“ ist keine IP-Adresse.")
				}
				r.Bootstrap = append(r.Bootstrap, ip.Unmap())
			}
			if err := PruefeResolver(r); err != nil {
				return nil, eingabe(err.Error())
			}
			b, _ := json.Marshal(r.Bootstrap)
			if _, err := d.Sp.DB.ExecContext(ctx, `UPDATE resolver SET url = ?, bootstrap = ? WHERE rang = ?`, r.URL, string(b), r.Rang); err != nil {
				return nil, err
			}
			if err := d.resolverLaden(ctx); err != nil {
				return nil, err
			}
			go d.pruefen(context.Background())
			return nil, nil
		}},
		"resolver.standard": {Erlaubt: oberflaeche, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			if err := lokalrpc.Leer(raw); err != nil {
				return nil, err
			}
			for _, r := range Standardresolver {
				b, _ := json.Marshal(r.Bootstrap)
				if _, err := d.Sp.DB.ExecContext(ctx, `UPDATE resolver SET url = ?, bootstrap = ? WHERE rang = ?`, r.URL, string(b), r.Rang); err != nil {
					return nil, err
				}
			}
			if err := d.resolverLaden(ctx); err != nil {
				return nil, err
			}
			go d.pruefen(context.Background())
			return nil, nil
		}},
		"zaehler.entfernen": {Erlaubt: []string{"fw-wg", "root"}, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			var a struct {
				Adressen []string `json:"adressen"`
			}
			if err := strictjson.Decode(raw, 512, &a); err != nil {
				return nil, err
			}
			if len(a.Adressen) == 0 || len(a.Adressen) > 4 {
				return nil, errors.New("strictjson: Adressen")
			}
			var as []netip.Addr
			for _, s := range a.Adressen {
				ip, err := netip.ParseAddr(s)
				if err != nil || !(d.n4.Contains(ip) || d.n6.Contains(ip)) {
					return nil, errors.New("strictjson: Adresse")
				}
				as = append(as, ip)
			}
			// Noch nicht gespeicherte Zähler dieser Adressen gehen mit.
			d.Sp.Speichern(ctx, d.z)
			return nil, d.Sp.AdressenEntfernen(ctx, as)
		}},
		// tor.pruefen prüft den Tor-Pfad sofort (Moduswechsel normal→tor im
		// Adapter, SPEC.md 14).
		"tor.pruefen": {Erlaubt: []string{"fw-wg", "root"}, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			if err := lokalrpc.Leer(raw); err != nil {
				return nil, err
			}
			if !d.TorGewaehlt() {
				return nil, lokalrpc.NeuerFehler("DNS_TOR_ABGEWAEHLT", "Der Tor-Modus ist abgewählt.")
			}
			cctx, cancel := context.WithTimeout(ctx, TorTimeout+5*time.Second)
			defer cancel()
			if err := d.tor.Pruefen(cctx); err != nil {
				return nil, lokalrpc.NeuerFehler("DNS_TOR_NICHT_ERREICHBAR", "Tor beantwortet gerade keine Anfragen.")
			}
			return nil, nil
		}},
		"filter.waehlen": {Erlaubt: []string{"root"}, Run: func(ctx context.Context, _ string, raw json.RawMessage) (any, error) {
			var a struct {
				Aktiv bool `json:"aktiv"`
			}
			if err := strictjson.Decode(raw, 64, &a); err != nil {
				return nil, err
			}
			v := "0"
			if a.Aktiv {
				v = "1"
			}
			if err := d.Sp.SetzeEinstellung(ctx, "filter_aktiv", v); err != nil {
				return nil, err
			}
			d.neuerAufbauSpaeter()
			return nil, nil
		}},
	}
	d.anbieterOps(ops)
	return ops
}
