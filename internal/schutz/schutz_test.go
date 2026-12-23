package schutz

import (
	"fmt"
	"net/netip"
	"sync"
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time      { return c.t }
func (c *clock) add(d time.Duration) { c.t = c.t.Add(d) }
func newL(tunnel ...string) (*Limiter, *clock) {
	var ps []netip.Prefix
	for _, s := range tunnel {
		ps = append(ps, netip.MustParsePrefix(s))
	}
	l := New(ps)
	c := &clock{t: time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)}
	l.now = c.now
	// Dienstweite Grenze für Quelltests auffüllen.
	for k := range l.service {
		l.service[k].tokens = ServiceBurst
	}
	return l, c
}

func ip(s string) netip.Addr { return netip.MustParseAddr(s) }

func TestPerSourceBurstAndRefill(t *testing.T) {
	l, c := newL()
	for i := 0; i < 5; i++ {
		if !l.Allow(ip("203.0.113.5"), "hausmeister").OK {
			t.Fatalf("Versuch %d abgelehnt", i+1)
		}
	}
	d := l.Allow(ip("203.0.113.5"), "hausmeister")
	if d.OK || d.Grund != GrundQuelle || d.RetryAfter <= 0 || d.RetryAfter > 12*time.Second {
		t.Fatalf("sechster Versuch: %+v", d)
	}
	if !l.Allow(ip("203.0.113.6"), "hausmeister").OK {
		t.Fatal("andere IPv4-Adresse betroffen")
	}
	c.add(12 * time.Second)
	if !l.Allow(ip("203.0.113.5"), "hausmeister").OK {
		t.Fatal("nach 12 s kein neuer Versuch")
	}
}

// TestIPv6Slash64 prüft, dass Adressen aus einem /64 ein Kontingent teilen (T07).
func TestIPv6Slash64(t *testing.T) {
	l, _ := newL()
	for i := 0; i < 5; i++ {
		if !l.Allow(ip(fmt.Sprintf("2001:db8:1:2::%x", i+1)), "h").OK {
			t.Fatal("abgelehnt", i)
		}
	}
	if l.Allow(ip("2001:db8:1:2:ffff:ffff:ffff:ffff"), "h").OK {
		t.Fatal("weitere Adresse desselben /64 nicht begrenzt")
	}
	if !l.Allow(ip("2001:db8:1:3::1"), "h").OK {
		t.Fatal("anderes /64 begrenzt")
	}
	if !l.Allow(ip("::ffff:198.51.100.9"), "h").OK {
		t.Fatal("IPv4-gemappte Adresse")
	}
}

// TestServiceLimitAndTunnelQuota: Ein öffentlicher Ansturm aus vielen Quellen
// schöpft das dienstweite Kontingent aus; Anmeldung über den Tunnel bleibt
// möglich (T07).
func TestServiceLimitAndTunnelQuota(t *testing.T) {
	l, c := newL("10.77.0.0/24", "fd77::/64")
	var mu sync.Mutex
	var events []string
	done := make(chan struct{}, 4)
	l.OnEvent = func(code string) { mu.Lock(); events = append(events, code); mu.Unlock(); done <- struct{}{} }
	ok := 0
	for i := 0; i < 100; i++ {
		if l.Allow(ip(fmt.Sprintf("198.51.100.%d", i+1)), "h").OK {
			ok++
		}
	}
	if ok != ServiceBurst {
		t.Fatalf("dienstweit %d statt %d Versuche zugelassen", ok, ServiceBurst)
	}
	d := l.Allow(ip("198.51.100.200"), "h")
	if d.OK || d.Grund != GrundDienst {
		t.Fatalf("Dienstgrenze: %+v", d)
	}
	for _, a := range []string{"10.77.0.2", "fd77::2"} {
		d := l.Allow(ip(a), "h")
		if !d.OK || d.Klasse != Tunnel {
			t.Fatalf("Tunnelanmeldung %s bei ausgeschöpftem öffentlichem Kontingent: %+v", a, d)
		}
	}
	// Tunneladressen werden je Peer begrenzt, nicht je /64.
	for i := 0; i < 4; i++ {
		l.Allow(ip("fd77::2"), "h")
	}
	if l.Allow(ip("fd77::2"), "h").OK {
		t.Fatal("Peer nicht begrenzt")
	}
	if !l.Allow(ip("fd77::3"), "h").OK {
		t.Fatal("anderer Peer im selben /64 begrenzt")
	}
	<-done
	mu.Lock()
	if len(events) != 1 || events[0] != "LOGIN_LIMIT_SERVICE" {
		t.Fatalf("Ereignisse %v", events)
	}
	mu.Unlock()
	c.add(2 * time.Second)
	if !l.Allow(ip("198.51.100.250"), "h").OK {
		t.Fatal("dienstweites Kontingent füllt sich nicht wieder")
	}
}

func TestServiceInitialAfterRestart(t *testing.T) {
	l := New(nil)
	ok := 0
	for i := 0; i < 20; i++ {
		if l.Allow(ip(fmt.Sprintf("192.0.2.%d", i+1)), "h").OK {
			ok++
		}
	}
	if ok != ServiceInitial {
		t.Fatalf("nach Neustart %d Versuche statt %d", ok, ServiceInitial)
	}
}

func TestAccountBackoffBoundedAndPerClass(t *testing.T) {
	l, c := newL("10.77.0.0/24")
	for i := 0; i < BackoffFrom; i++ {
		c.add(13 * time.Second)
		d := l.Allow(ip("192.0.2.1"), "hausmeister")
		if !d.OK {
			t.Fatal("abgelehnt", i, d)
		}
		l.Result(d.Klasse, "hausmeister", false)
	}
	d := l.Allow(ip("192.0.2.99"), "hausmeister")
	if d.OK || d.Grund != GrundKonto {
		t.Fatalf("Kontobackoff fehlt: %+v", d)
	}
	if !l.Allow(ip("10.77.0.5"), "hausmeister").OK {
		t.Fatal("Backoff der öffentlichen Klasse sperrt den Tunnel")
	}
	// Viele Fehlversuche: Wartezeit bleibt begrenzt (keine Dauersperre).
	for i := 0; i < 50; i++ {
		l.Result(Oeffentlich, "hausmeister", false)
	}
	d = l.Allow(ip("192.0.2.98"), "hausmeister")
	if d.RetryAfter > BackoffMax {
		t.Fatalf("Backoff unbegrenzt: %v", d.RetryAfter)
	}
	c.add(BackoffMax)
	if d := l.Allow(ip("192.0.2.98"), "hausmeister"); !d.OK {
		t.Fatalf("nach Höchstwartezeit weiter gesperrt: %+v", d)
	}
	l.Result(Oeffentlich, "hausmeister", true)
	if d := l.Allow(ip("192.0.2.97"), "hausmeister"); !d.OK {
		t.Fatal("Erfolg setzt Backoff nicht zurück")
	}
}

func TestTableBounded(t *testing.T) {
	l, c := newL()
	got := make(chan string, 1)
	l.OnEvent = func(code string) {
		select {
		case got <- code:
		default:
		}
	}
	for i := 0; i < MaxEntries+500; i++ {
		l.service[Oeffentlich].tokens = ServiceBurst
		l.Allow(netip.AddrFrom4([4]byte{10, byte(i >> 16), byte(i >> 8), byte(i)}), "h")
	}
	if n, _ := l.Entries(); n != MaxEntries {
		t.Fatalf("%d Einträge", n)
	}
	if code := <-got; code != "LOGIN_LIMITER_FULL" {
		t.Fatal(code)
	}
	c.add(IdleTTL + time.Minute)
	for i := 0; i < 1000; i++ {
		l.service[Oeffentlich].tokens = ServiceBurst
		l.Allow(ip("192.0.2.1"), "h")
	}
	if n, _ := l.Entries(); n != 1 {
		t.Fatalf("verfallene Einträge bleiben: %d", n)
	}
}

func TestAccountBackoffDecays(t *testing.T) {
	l, c := newL()
	for i := 0; i < 20; i++ {
		l.Result(Oeffentlich, "h", false)
	}
	if d := l.Allow(ip("192.0.2.1"), "h"); d.OK || d.Grund != GrundKonto {
		t.Fatalf("Backoff fehlt: %+v", d)
	}
	c.add(IdleTTL + time.Second)
	l.Result(Oeffentlich, "h", false) // ein einzelner Tippfehler nach langer Pause
	if d := l.Allow(ip("192.0.2.1"), "h"); !d.OK {
		t.Fatalf("Zähler nach 30 Minuten nicht verfallen: %+v", d)
	}
}

// Erstattete Versuche zählen nicht; das Kontingent wächst dabei nie über die
// Obergrenze, und eine unbekannte Quelle ist kein Fehler (Audit v2.3, M-4).
func TestErstatten(t *testing.T) {
	l, _ := newL()
	q := ip("203.0.113.5")
	l.Erstatten(q)
	for i := 0; i < 20; i++ {
		if !l.Allow(q, "").OK {
			t.Fatalf("Versuch %d trotz Erstattung abgelehnt", i+1)
		}
		l.Erstatten(q)
	}
	for i := 0; i < 5; i++ {
		l.Erstatten(q)
	}
	n := 0
	for l.Allow(q, "").OK {
		n++
	}
	if n != SrcBurst {
		t.Errorf("%d Versuche nach Erstattungen, erlaubt sind %d", n, SrcBurst)
	}
	l.Erstatten(netip.Addr{})
}
