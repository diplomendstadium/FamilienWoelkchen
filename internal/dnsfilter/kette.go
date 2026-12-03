package dnsfilter

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/netip"
	"sync"
	"time"

	"github.com/AdguardTeam/dnsproxy/upstream"
	"github.com/miekg/dns"
)

// Rangfolge der Resolver (SPEC.md 13.2): Ein späterer Rang wird nur gefragt,
// wenn alle früheren für diese Anfrage nicht erreichbar sind. Jede reguläre
// Antwort (auch NXDOMAIN, SERVFAIL oder eine Sperrantwort) gilt als
// erreichbar. Ein Rang, der eben ausgefallen ist, wird für Pause übersprungen
// und danach wieder zuerst gefragt; so kehrt der Verkehr zum früheren Rang
// zurück, sobald er wieder antwortet.

const (
	// VersuchTimeout ist die Zeitgrenze je Resolver und Anfrage.
	VersuchTimeout = 3 * time.Second
	// Pause ist die Zeit, für die ein ausgefallener Rang übersprungen wird.
	Pause = 15 * time.Second
	// NotankerFenster: so lange nach der letzten Antwort von Rang 3 zeigt die
	// Oberfläche den Notanker als aktiv.
	NotankerFenster = 10 * time.Minute
)

// ErrAlleAusgefallen meldet, dass kein Resolver erreichbar war.
var ErrAlleAusgefallen = errors.New("kein Resolver erreichbar")

type stufe struct {
	r             Resolver
	up            upstream.Upstream
	ausfallSeit   time.Time
	ueberspringen time.Time
	letzterCheck  time.Time
	checkOK       bool
	letzteAntwort time.Time
}

// Kette ist der einzige Upstream des Proxys.
type Kette struct {
	mu     sync.Mutex
	stufen []*stufe
	now    func() time.Time
	// Versuch zählt weitergegebene Versuche je Rang (ok: erreichbar).
	Versuch func(rang int, ok bool)
}

// NeueKette baut die Upstreams. Bei ipv6=false werden nur IPv4-Bootstrap-
// adressen verwendet.
func NeueKette(rs []Resolver, ipv6 bool, now func() time.Time) (*Kette, error) {
	if now == nil {
		now = time.Now
	}
	k := &Kette{now: now, Versuch: func(int, bool) {}}
	for _, r := range rs {
		var ips []netip.Addr
		for _, a := range r.Bootstrap {
			if a.Is4() || ipv6 {
				ips = append(ips, a)
			}
		}
		if len(ips) == 0 {
			return nil, errors.New("Resolver ohne nutzbare Bootstrapadresse")
		}
		u, err := upstream.AddressToUpstream(r.URL, &upstream.Options{
			Timeout: VersuchTimeout, Bootstrap: upstream.StaticResolver(ips),
			Logger: slog.New(slog.DiscardHandler),
		})
		if err != nil {
			k.Close()
			return nil, err
		}
		k.stufen = append(k.stufen, &stufe{r: r, up: u, checkOK: true})
	}
	if len(k.stufen) == 0 {
		return nil, errors.New("kein Resolver konfiguriert")
	}
	return k, nil
}

// NeueKetteMit erzeugt eine Kette aus fertigen Upstreams (Tests).
func NeueKetteMit(rs []Resolver, ups []upstream.Upstream, now func() time.Time) *Kette {
	k := &Kette{now: now, Versuch: func(int, bool) {}}
	for i, r := range rs {
		k.stufen = append(k.stufen, &stufe{r: r, up: ups[i], checkOK: true})
	}
	return k
}

// Address implementiert upstream.Upstream.
func (k *Kette) Address() string { return "familienwoelkchen-rangfolge" }

// Close schließt alle Upstreams.
func (k *Kette) Close() error {
	for _, s := range k.stufen {
		s.up.Close()
	}
	return nil
}

var _ upstream.Upstream = (*Kette)(nil)
var _ io.Closer = (*Kette)(nil)

// Exchange fragt die Ränge der Reihe nach.
func (k *Kette) Exchange(ctx context.Context, req *dns.Msg) (*dns.Msg, error) {
	k.mu.Lock()
	now := k.now()
	n := len(k.stufen)
	// Übersprungen wird ein Rang nur, solange ein späterer Rang nicht
	// ebenfalls gerade ausgefallen ist.
	skip := make([]bool, n)
	for i := n - 1; i >= 0; i-- {
		spaeterOK := false
		for j := i + 1; j < n; j++ {
			spaeterOK = spaeterOK || !now.Before(k.stufen[j].ueberspringen)
		}
		skip[i] = now.Before(k.stufen[i].ueberspringen) && spaeterOK
	}
	k.mu.Unlock()
	letzterFehler := ErrAlleAusgefallen
	for i, s := range k.stufen {
		if skip[i] {
			continue
		}
		resp, err := s.up.Exchange(ctx, req)
		k.Versuch(s.r.Rang, err == nil)
		k.mu.Lock()
		t := k.now()
		if err == nil && resp != nil {
			s.ausfallSeit, s.ueberspringen, s.letzteAntwort = time.Time{}, time.Time{}, t
			k.mu.Unlock()
			return resp, nil
		}
		if s.ausfallSeit.IsZero() {
			s.ausfallSeit = t
		}
		s.ueberspringen = t.Add(Pause)
		k.mu.Unlock()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		letzterFehler = err
	}
	return nil, letzterFehler
}

// Pruefen fragt jeden Rang mit einer festen, nicht nutzerbezogenen Anfrage
// (SPEC.md 13.2, alle fünf Minuten).
func (k *Kette) Pruefen(ctx context.Context) {
	for _, s := range k.stufen {
		m := new(dns.Msg)
		m.SetQuestion("example.com.", dns.TypeA)
		m.RecursionDesired = true
		resp, err := s.up.Exchange(ctx, m)
		k.mu.Lock()
		t := k.now()
		s.letzterCheck = t
		s.checkOK = err == nil && resp != nil
		if s.checkOK {
			s.ausfallSeit, s.ueberspringen = time.Time{}, time.Time{}
		} else if s.ausfallSeit.IsZero() {
			s.ausfallSeit = t
		}
		k.mu.Unlock()
	}
}

// ResolverZustand ist der Zustand eines Rangs für Anzeige und Ereignisse.
type ResolverZustand struct {
	Resolver
	Erreichbar    bool  `json:"erreichbar"`
	LetzterCheck  int64 `json:"letzter_check"`
	AusfallSeit   int64 `json:"ausfall_seit"`
	LetzteAntwort int64 `json:"letzte_antwort"`
}

// Zustand liefert die Ränge.
func (k *Kette) Zustand() []ResolverZustand {
	k.mu.Lock()
	defer k.mu.Unlock()
	out := make([]ResolverZustand, len(k.stufen))
	for i, s := range k.stufen {
		out[i] = ResolverZustand{Resolver: s.r, Erreichbar: s.ausfallSeit.IsZero(),
			LetzterCheck: unix(s.letzterCheck), AusfallSeit: unix(s.ausfallSeit), LetzteAntwort: unix(s.letzteAntwort)}
	}
	return out
}

// NotankerAktiv meldet, ob der letzte Rang kürzlich Anfragen beantwortet hat.
func (k *Kette) NotankerAktiv() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.stufen) < 3 {
		return false
	}
	l := k.stufen[len(k.stufen)-1].letzteAntwort
	return !l.IsZero() && k.now().Sub(l) < NotankerFenster
}

func unix(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}
