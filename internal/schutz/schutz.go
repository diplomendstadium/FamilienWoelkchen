// Package schutz begrenzt Passwort- und Faktorversuche einer
// Verwaltungsoberfläche ausschließlich im RAM (SPEC.md 7.5, 3.4 Regel 6).
//
// Grenzen je Klasse (öffentlich und WireGuard-Tunnel getrennt):
//   - je Quelladresse fünf Versuche je Minute mit Burst fünf; IPv6-Adressen aus
//     dem Internet werden je /64 zusammengefasst, IPv4 je Einzeladresse,
//     Tunneladressen je Peeradresse;
//   - dienstweit 30 Versuche je Minute;
//   - je Konto ein begrenzter Backoff nach wiederholten Fehlversuchen
//     (höchstens 30 Sekunden, nie eine dauerhafte Sperre; der Zähler verfällt
//     nach 30 Minuten ohne Fehlversuch).
//
// Die Tabellen haben höchstens 10.000 Einträge je Klasse, unbenutzte Einträge
// verfallen nach 30 Minuten, bei voller Tabelle verdrängt der am längsten
// unbenutzte Eintrag; die dienstweite Grenze gilt immer. Nach einem Neustart
// beginnt die dienstweite Grenze mit nur fünf Versuchen, damit der Verlust
// der Tabellen keine unbeschränkte Anlaufphase öffnet.
package schutz

import (
	"container/list"
	"net/netip"
	"sync"
	"time"
)

// Klasse unterscheidet öffentliche Anmeldungen und solche über den eigenen
// WireGuard-Tunnel (eigenes Kontingent, SPEC.md 7.5).
type Klasse int

const (
	Oeffentlich Klasse = iota
	Tunnel
)

func (k Klasse) String() string {
	if k == Tunnel {
		return "tunnel"
	}
	return "oeffentlich"
}

// Grenzwerte (Ausgangswerte aus SPEC.md 7.5).
const (
	SrcRate        = 5.0 / 60 // Versuche je Sekunde
	SrcBurst       = 5
	ServiceRate    = 30.0 / 60
	ServiceBurst   = 30
	ServiceInitial = 5
	MaxEntries     = 10000
	IdleTTL        = 30 * time.Minute
	BackoffFrom    = 5 // ab dem fünften Fehlversuch in Folge
	BackoffMax     = 30 * time.Second
)

// Grund einer Ablehnung.
type Grund string

const (
	GrundQuelle  Grund = "quelle"
	GrundDienst  Grund = "dienst"
	GrundKonto   Grund = "konto"
	eventService       = "LOGIN_LIMIT_SERVICE"
	eventFull          = "LOGIN_LIMITER_FULL"
)

// Entscheidung über einen Versuch.
type Entscheidung struct {
	OK         bool
	Klasse     Klasse
	Grund      Grund
	RetryAfter time.Duration
}

type bucket struct {
	tokens float64
	last   time.Time
}

func (b *bucket) take(now time.Time, rate, burst float64) (bool, time.Duration) {
	if b.last.IsZero() {
		b.last = now
	}
	b.tokens = min(burst, b.tokens+now.Sub(b.last).Seconds()*rate)
	b.last = now
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	return false, time.Duration((1 - b.tokens) / rate * float64(time.Second))
}

type entry struct {
	key  netip.Prefix
	b    bucket
	used time.Time
}

// table ist eine begrenzte LRU-Tabelle von Quellbuckets.
type table struct {
	burst float64
	m     map[netip.Prefix]*list.Element
	lru   *list.List // vorne = zuletzt benutzt
}

func newTable(burst float64) *table {
	return &table{burst: burst, m: map[netip.Prefix]*list.Element{}, lru: list.New()}
}

// get liefert den Eintrag zu key und meldet, ob dafür ein anderer verdrängt wurde.
func (t *table) get(key netip.Prefix, now time.Time) (*entry, bool) {
	t.prune(now)
	if el, ok := t.m[key]; ok {
		t.lru.MoveToFront(el)
		e := el.Value.(*entry)
		e.used = now
		return e, false
	}
	evicted := false
	if t.lru.Len() >= MaxEntries {
		old := t.lru.Back()
		delete(t.m, old.Value.(*entry).key)
		t.lru.Remove(old)
		evicted = true
	}
	e := &entry{key: key, b: bucket{tokens: t.burst}, used: now}
	t.m[key] = t.lru.PushFront(e)
	return e, evicted
}

// prune entfernt höchstens einige verfallene Einträge je Aufruf (begrenzter Aufwand).
func (t *table) prune(now time.Time) {
	for i := 0; i < 16; i++ {
		el := t.lru.Back()
		if el == nil || now.Sub(el.Value.(*entry).used) < IdleTTL {
			return
		}
		delete(t.m, el.Value.(*entry).key)
		t.lru.Remove(el)
	}
}

type backoff struct {
	fails int
	last  time.Time
}

func (b *backoff) wait(now time.Time) time.Duration {
	if now.Sub(b.last) > IdleTTL {
		// Nach 30 Minuten ohne Fehlversuch verfällt der Zähler.
		b.fails = 0
	}
	if b.fails < BackoffFrom {
		return 0
	}
	d := time.Second << min(b.fails-BackoffFrom, 5)
	d = min(d, BackoffMax)
	if rem := b.last.Add(d).Sub(now); rem > 0 {
		return rem
	}
	return 0
}

// Grenzen sind die Raten einer Schutzinstanz.
type Grenzen struct {
	SrcRate, ServiceRate                   float64 // Versuche je Sekunde
	SrcBurst, ServiceBurst, ServiceInitial float64
}

// Standard sind die Ausgangswerte aus SPEC.md 7.5.
var Standard = Grenzen{SrcRate: SrcRate, SrcBurst: SrcBurst, ServiceRate: ServiceRate, ServiceBurst: ServiceBurst, ServiceInitial: ServiceInitial}

// Limiter ist eine Schutzinstanz einer Verwaltungsoberfläche.
type Limiter struct {
	g         Grenzen
	mu        sync.Mutex
	now       func() time.Time
	tunnel    []netip.Prefix
	src       [2]*table
	service   [2]bucket
	account   [2]map[string]*backoff
	lastEvent map[string]time.Time
	// OnEvent erhält feste Ereigniscodes (gedrosselt, ohne Adressen).
	OnEvent func(code string)
}

// New erzeugt eine Schutzinstanz; tunnel sind die internen Netze des
// WireGuard-Tunnels (ab S6 belegt).
func New(tunnel []netip.Prefix) *Limiter { return NewMit(tunnel, Standard) }

// NewMit erzeugt eine Schutzinstanz mit anderen Grenzen (nur für Tests und Messungen).
func NewMit(tunnel []netip.Prefix, g Grenzen) *Limiter {
	l := &Limiter{g: g, now: time.Now, tunnel: tunnel, lastEvent: map[string]time.Time{}}
	for k := range l.src {
		l.src[k] = newTable(g.SrcBurst)
		l.service[k] = bucket{tokens: g.ServiceInitial}
		l.account[k] = map[string]*backoff{}
	}
	return l
}

// Classify ordnet eine Quelladresse ihrer Klasse und ihrem Bündelschlüssel zu.
func (l *Limiter) Classify(ip netip.Addr) (Klasse, netip.Prefix) {
	ip = ip.Unmap()
	for _, p := range l.tunnel {
		if p.Contains(ip) {
			return Tunnel, netip.PrefixFrom(ip, ip.BitLen())
		}
	}
	if ip.Is6() {
		p, _ := ip.Prefix(64)
		return Oeffentlich, p
	}
	return Oeffentlich, netip.PrefixFrom(ip, 32)
}

// Allow entscheidet über einen Passwort- oder Faktorversuch für account von
// ip und verbraucht dabei Kontingent. Ungültige Adressen zählen als eine
// gemeinsame öffentliche Quelle.
func (l *Limiter) Allow(ip netip.Addr, account string) Entscheidung {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if !ip.IsValid() {
		ip = netip.IPv4Unspecified()
	}
	k, key := l.Classify(ip)
	d := Entscheidung{Klasse: k}
	if b := l.account[k][account]; b != nil {
		if w := b.wait(now); w > 0 {
			d.Grund, d.RetryAfter = GrundKonto, w
			return d
		}
	}
	e, evicted := l.src[k].get(key, now)
	if evicted {
		l.emit(eventFull, now, 10*time.Minute)
	}
	if ok, w := e.b.take(now, l.g.SrcRate, l.g.SrcBurst); !ok {
		d.Grund, d.RetryAfter = GrundQuelle, w
		return d
	}
	if ok, w := l.service[k].take(now, l.g.ServiceRate, l.g.ServiceBurst); !ok {
		if k == Oeffentlich {
			l.emit(eventService, now, time.Minute)
		}
		d.Grund, d.RetryAfter = GrundDienst, w
		return d
	}
	d.OK = true
	return d
}

// Erstatten gibt das Kontingent eines Versuchs zurück, der kein Fehlversuch
// war. Dienste, bei denen nur Fehlversuche zählen (IMAP, Mailversand), buchen
// vorab mit Allow und erstatten nach Erfolg; so überschreiten auch viele
// gleichzeitige Versuche die Grenze nicht.
func (l *Limiter) Erstatten(ip netip.Addr) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !ip.IsValid() {
		ip = netip.IPv4Unspecified()
	}
	k, key := l.Classify(ip)
	if el, ok := l.src[k].m[key]; ok {
		b := &el.Value.(*entry).b
		b.tokens = min(l.g.SrcBurst, b.tokens+1)
	}
	l.service[k].tokens = min(l.g.ServiceBurst, l.service[k].tokens+1)
}

// Result meldet das Ergebnis eines zugelassenen Versuchs für den Kontobackoff.
func (l *Limiter) Result(k Klasse, account string, success bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if success {
		delete(l.account[k], account)
		return
	}
	b := l.account[k][account]
	if b == nil {
		if len(l.account[k]) >= 64 {
			// Kontonamen stammen aus dem eigenen Speicher (nur vorhandene
			// Konten); die Grenze schützt trotzdem vor Wachstum.
			return
		}
		b = &backoff{}
		l.account[k][account] = b
	}
	now := l.now()
	if now.Sub(b.last) > IdleTTL {
		b.fails = 0
	}
	b.fails++
	b.last = now
}

// SetNow ersetzt die Uhr (Tests).
func (l *Limiter) SetNow(f func() time.Time) { l.mu.Lock(); l.now = f; l.mu.Unlock() }

// Entries liefert die Tabellengrößen (für Tests und Status).
func (l *Limiter) Entries() (oeffentlich, tunnel int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.src[Oeffentlich].lru.Len(), l.src[Tunnel].lru.Len()
}

func (l *Limiter) emit(code string, now time.Time, every time.Duration) {
	if l.OnEvent == nil || now.Sub(l.lastEvent[code]) < every {
		return
	}
	l.lastEvent[code] = now
	go l.OnEvent(code)
}
