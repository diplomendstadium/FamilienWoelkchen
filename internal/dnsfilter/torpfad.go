package dnsfilter

import (
	"context"
	"errors"
	"log/slog"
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

// TorTimeout ist die Zeitgrenze einer Auflösung über Tor (ein Circuit zum
// Exit kann einige Sekunden brauchen).
const TorTimeout = 10 * time.Second

// TorPfad ist der einzige Upstream des Tor-Lauschers.
type TorPfad struct {
	up  upstream.Upstream
	now func() time.Time

	mu            sync.Mutex
	ausfallSeit   time.Time
	letzterCheck  time.Time
	checkOK       bool
	letzteAntwort time.Time
}

// NeuerTorPfad erzeugt den Upstream zu Tors DNSPort (adresse: udp://IP:Port).
func NeuerTorPfad(adresse string, now func() time.Time) (*TorPfad, error) {
	up, err := upstream.AddressToUpstream(adresse, &upstream.Options{Timeout: TorTimeout, Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		return nil, err
	}
	return NeuerTorPfadMit(up, now), nil
}

// NeuerTorPfadMit erzeugt den Pfad aus einem fertigen Upstream (Tests).
func NeuerTorPfadMit(up upstream.Upstream, now func() time.Time) *TorPfad {
	if now == nil {
		now = time.Now
	}
	return &TorPfad{up: up, now: now}
}

// Address implementiert upstream.Upstream.
func (t *TorPfad) Address() string { return "familienwoelkchen-tor" }

// Close schließt den Upstream.
func (t *TorPfad) Close() error { return t.up.Close() }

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

// Exchange fragt Tor. Ein Fehler bleibt ein Fehler: Es gibt keinen weiteren
// Upstream (der Proxy antwortet dann SERVFAIL).
func (t *TorPfad) Exchange(ctx context.Context, req *dns.Msg) (*dns.Msg, error) {
	resp, err := t.up.Exchange(ctx, req)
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
	resp, err := t.up.Exchange(ctx, m)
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
