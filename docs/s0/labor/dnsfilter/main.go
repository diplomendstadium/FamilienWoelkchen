// Labor-Prototyp für die S0-Nachweise „DNS-Zähler ohne Querylogs“ und
// „Tor-DNS“ (SPEC.md 13.3 und 14). Nicht Teil einer Freigabe.
//
// Zwei Proxys mit getrenntem Cache: „normal“ (beliebiger Upstream) und „tor“
// (ausschließlich Tors DNSPort, ohne Fallback und ohne Bootstrap über das
// Netz). Beide sperren vor dem Cache anhand derselben Filterlisten und zählen
// je Peer und gesamt nur typisierte Ereignisse im RAM; Domainnamen werden weder
// gespeichert noch protokolliert. SIGUSR1 gibt die Summen aus.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"os/signal"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/AdguardTeam/dnsproxy/proxy"
	"github.com/AdguardTeam/dnsproxy/upstream"
	"github.com/AdguardTeam/urlfilter"
	"github.com/AdguardTeam/urlfilter/filterlist"
	"github.com/AdguardTeam/urlfilter/rules"
	"github.com/miekg/dns"
)

// Ereignis ist ein typisiertes Zählerereignis ohne Domain- oder Adressinhalt.
type Ereignis int

const (
	Eingegangen Ereignis = iota
	Gesperrt
	AusCache
	Weitergeleitet
	Fehler
	anzahlEreignisse
)

var namen = [...]string{"eingegangen", "gesperrt", "cache", "weitergeleitet", "fehler"}

type zaehler struct {
	mu      sync.Mutex
	jePeer  map[string]*[anzahlEreignisse]uint64
	gesamt  [anzahlEreignisse]uint64
	profile map[string]*[anzahlEreignisse]uint64
}

func (z *zaehler) zaehle(profil string, peer netip.Addr, e Ereignis) {
	z.mu.Lock()
	defer z.mu.Unlock()
	k := peer.String()
	if z.jePeer[k] == nil {
		z.jePeer[k] = new([anzahlEreignisse]uint64)
	}
	if z.profile[profil] == nil {
		z.profile[profil] = new([anzahlEreignisse]uint64)
	}
	z.jePeer[k][e]++
	z.profile[profil][e]++
	z.gesamt[e]++
}

func (z *zaehler) ausgeben() {
	z.mu.Lock()
	defer z.mu.Unlock()
	zeile := func(n string, w *[anzahlEreignisse]uint64) {
		var b strings.Builder
		fmt.Fprintf(&b, "%-14s", n)
		for i, v := range w {
			fmt.Fprintf(&b, " %s=%d", namen[i], v)
		}
		fmt.Println(b.String())
	}
	var ks []string
	for k := range z.jePeer {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	for _, k := range ks {
		zeile("peer "+k, z.jePeer[k])
	}
	for _, p := range []string{"normal", "tor"} {
		if w := z.profile[p]; w != nil {
			zeile("profil "+p, w)
		}
	}
	zeile("gesamt", &z.gesamt)
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	fmt.Printf("speicher heap_inuse=%d MiB sys=%d MiB\n", m.HeapInuse>>20, m.Sys>>20)
}

type filter struct {
	engine  *urlfilter.DNSEngine
	kompakt *kompakt
}

func (f *filter) gesperrt(host string) bool {
	if f.kompakt != nil {
		return f.kompakt.gesperrt(host)
	}
	if f.engine == nil {
		return false
	}
	res, ok := f.engine.MatchRequest(&urlfilter.DNSRequest{Hostname: strings.TrimSuffix(host, ".")})
	if !ok {
		return false
	}
	if res.NetworkRule != nil {
		return !res.NetworkRule.Whitelist
	}
	return len(res.HostRulesV4) > 0 || len(res.HostRulesV6) > 0
}

func handler(profil string, f *filter, z *zaehler) proxy.HandlerFunc {
	return func(ctx context.Context, p *proxy.Proxy, d *proxy.DNSContext) error {
		peer := d.Addr.Addr()
		if d.Req == nil || len(d.Req.Question) != 1 {
			z.zaehle(profil, peer, Fehler)
			d.Res = new(dns.Msg).SetRcode(d.Req, dns.RcodeFormatError)
			return nil
		}
		z.zaehle(profil, peer, Eingegangen)
		// Sperrentscheidung vor jeder Cacheantwort (SPEC.md 13.3)
		if f.gesperrt(d.Req.Question[0].Name) {
			z.zaehle(profil, peer, Gesperrt)
			d.Res = new(dns.Msg).SetRcode(d.Req, dns.RcodeNameError)
			return nil
		}
		err := p.Resolve(ctx, d)
		switch {
		case err != nil || d.Res == nil:
			z.zaehle(profil, peer, Fehler)
		case istCache(d):
			z.zaehle(profil, peer, AusCache)
		case d.Res.Rcode == dns.RcodeSuccess || d.Res.Rcode == dns.RcodeNameError:
			// Upstream-NXDOMAIN ist eine erfolgreich weitergeleitete Antwort,
			// kein lokaler Blocklisttreffer.
			z.zaehle(profil, peer, Weitergeleitet)
		default:
			z.zaehle(profil, peer, Fehler)
		}
		return err
	}
}

func istCache(d *proxy.DNSContext) bool {
	s := d.QueryStatistics()
	if s == nil {
		return false
	}
	m := s.Main()
	return len(m) == 1 && m[0].IsCached
}

func ladeListen(pfade []string) (*filter, error) {
	if len(pfade) == 0 {
		return &filter{}, nil
	}
	var ls []filterlist.Interface
	for i, p := range pfade {
		fl, err := filterlist.NewFile(&filterlist.FileConfig{Path: p, ID: rules.ListID(i + 1), IgnoreCosmetic: true})
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		ls = append(ls, fl)
	}
	st, err := filterlist.NewRuleStorage(ls)
	if err != nil {
		return nil, err
	}
	return &filter{engine: urlfilter.NewDNSEngine(st)}, nil
}

func neuerProxy(profil, listen, up string, f *filter, z *zaehler) (*proxy.Proxy, error) {
	ua, err := net.ResolveUDPAddr("udp", listen)
	if err != nil {
		return nil, err
	}
	ta, _ := net.ResolveTCPAddr("tcp", listen)
	// Upstream nur als IP-Adresse: kein Bootstrap über das Netz nötig.
	u, err := upstream.AddressToUpstream(up, &upstream.Options{Timeout: 10 * time.Second, Logger: slog.Default()})
	if err != nil {
		return nil, err
	}
	return proxy.New(&proxy.Config{
		UDPListenAddr:  []*net.UDPAddr{ua},
		TCPListenAddr:  []*net.TCPAddr{ta},
		UpstreamConfig: &proxy.UpstreamConfig{Upstreams: []upstream.Upstream{u}},
		UpstreamMode:   proxy.UpstreamModeLoadBalance,
		CacheEnabled:   true,
		CacheSizeBytes: 4 << 20,
		RequestHandler: handler(profil, f, z),
		Logger:         slog.New(slog.DiscardHandler),
	})
}

func main() {
	normal := flag.String("normal", "127.0.0.1:5353", "Adresse des normalen Profils")
	normalUp := flag.String("normal-upstream", "127.0.0.1:53", "Upstream des normalen Profils")
	tor := flag.String("tor", "127.0.0.1:5354", "Adresse des Tor-Profils (leer: aus)")
	torUp := flag.String("tor-upstream", "127.0.0.1:9053", "Tors DNSPort")
	listen := flag.String("listen-lists", "", "Filterlisten, durch Komma getrennt")
	kompaktPfad := flag.String("kompakt", "", "normalisierte Liste in kompakter Tabelle statt urlfilter")
	flag.Parse()

	t0 := time.Now()
	var pfade []string
	if *listen != "" {
		pfade = strings.Split(*listen, ",")
	}
	f, err := ladeListen(pfade)
	if err != nil {
		log.Fatal(err)
	}
	if *kompaktPfad != "" {
		if f.kompakt, err = ladeKompakt(*kompaktPfad); err != nil {
			log.Fatal(err)
		}
	}
	runtime.GC()
	log.Printf("Listen geladen in %s", time.Since(t0).Round(time.Millisecond))
	z := &zaehler{jePeer: map[string]*[anzahlEreignisse]uint64{}, profile: map[string]*[anzahlEreignisse]uint64{}}
	ctx := context.Background()
	pn, err := neuerProxy("normal", *normal, *normalUp, f, z)
	if err != nil {
		log.Fatal(err)
	}
	if err := pn.Start(ctx); err != nil {
		log.Fatal(err)
	}
	if *tor != "" {
		pt, err := neuerProxy("tor", *tor, *torUp, f, z)
		if err != nil {
			log.Fatal(err)
		}
		if err := pt.Start(ctx); err != nil {
			log.Fatal(err)
		}
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGUSR1, syscall.SIGTERM)
	for s := range sig {
		z.ausgeben()
		if s == syscall.SIGTERM {
			return
		}
	}
}
