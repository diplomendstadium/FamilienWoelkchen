package platte

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
)

func m(freiGiB float64, inoden uint64) Messung {
	return Messung{GesamtBytes: 40 << 30, FreiBytes: uint64(freiGiB * (1 << 30)), FreiInoden: inoden, GesamtInoden: 2_500_000}
}

func TestRoh(t *testing.T) {
	cases := []struct {
		m     Messung
		s     Stufe
		grund string
	}{
		{m(10, 1_000_000), D0, "platz"},
		{m(3.99, 1_000_000), D1, "platz"},
		{m(3.4, 1_000_000), D2, "platz"},
		{m(2.9, 1_000_000), D3, "platz"},
		{m(1.9, 1_000_000), D4, "platz"},
		// Inodenmangel löst denselben Pfad aus, obwohl Platz reichlich ist.
		{m(20, 90_000), D1, "inoden"},
		{m(20, 10_000), D4, "inoden"},
		// ENOSPC springt sofort in D4.
		{Messung{GesamtBytes: 40 << 30, FreiBytes: 20 << 30, FreiInoden: 1e6, GesamtInoden: 2e6, ENOSPC: true}, D4, "enospc"},
		// Reservierungen zählen als belegt.
		{Messung{GesamtBytes: 40 << 30, FreiBytes: 5 << 30, Reserviert: 2 << 30, FreiInoden: 1e6, GesamtInoden: 2e6}, D2, "platz"},
		// Dateisysteme ohne Inodenzahl (btrfs) lösen keinen Inodenalarm aus.
		{Messung{GesamtBytes: 40 << 30, FreiBytes: 20 << 30}, D0, "platz"},
	}
	for i, c := range cases {
		s, g := Roh(c.m)
		if s != c.s || g != c.grund {
			t.Errorf("Fall %d: %s/%s, erwartet %s/%s", i, s, g, c.s, c.grund)
		}
	}
}

func TestAutomatHysterese(t *testing.T) {
	a := &Automat{}
	t0 := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	// Massives Wachstum überspringt Stufen.
	if !a.Schritt(m(2.5, 1e6), t0) || a.Stufe != D3 {
		t.Fatalf("Sprung nach D3 erwartet: %s", a.Stufe)
	}
	// Knapp über der D2-Schwelle (3 GiB) reicht nicht: Zuschlag 512 MiB fehlt.
	for i := 1; i <= 10; i++ {
		if a.Schritt(m(3.2, 1e6), t0.Add(time.Duration(i)*time.Minute)) {
			t.Fatalf("Lockerung ohne Zuschlag bei %d min", i)
		}
	}
	// Mit Zuschlag erst nach fünf stabilen Minuten.
	t1 := t0.Add(20 * time.Minute)
	if a.Schritt(m(3.6, 1e6), t1) || a.Schritt(m(3.6, 1e6), t1.Add(4*time.Minute)) {
		t.Fatal("Lockerung vor fünf Minuten")
	}
	if !a.Schritt(m(3.6, 1e6), t1.Add(5*time.Minute)) || a.Stufe != D2 {
		t.Fatalf("Lockerung nach D2 erwartet: %s", a.Stufe)
	}
	// Ein Einbruch unterbricht die Lockerungsphase.
	t2 := t1.Add(10 * time.Minute)
	a.Schritt(m(10, 1e6), t2)
	a.Schritt(m(3.2, 1e6), t2.Add(3*time.Minute)) // keine Lockerung möglich (D2 mit Zuschlag)
	if a.Schritt(m(10, 1e6), t2.Add(6*time.Minute)) {
		t.Fatal("Unterbrochene Phase darf nicht zählen")
	}
	if !a.Schritt(m(10, 1e6), t2.Add(11*time.Minute)) || a.Stufe != D0 || a.Grund != "" {
		t.Fatalf("Rückkehr nach D0 erwartet: %s %q", a.Stufe, a.Grund)
	}
	// Verschärfung wirkt sofort.
	if !a.Schritt(m(1, 1e6), t2.Add(12*time.Minute)) || a.Stufe != D4 {
		t.Fatal("sofortige Verschärfung")
	}
}

func TestReservierungAtomar(t *testing.T) {
	ctx := context.Background()
	db, err := betriebdb.Open(filepath.Join(t.TempDir(), "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	frei := uint64(6 << 30)
	r := &Reservierungen{DB: db, Messen: func() (Messung, error) {
		return Messung{GesamtBytes: 40 << 30, FreiBytes: frei, FreiInoden: 1e6, GesamtInoden: 2e6}, nil
	}}
	// 6 GiB frei, Reserve 4 GiB: zehn parallele Reservierungen à 512 MiB, höchstens vier passen.
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := r.Reservieren(ctx, "update", 512<<20, time.Hour)
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				ok++
			} else if !errors.Is(err, ErrKeinPlatz) {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if ok != 4 {
		t.Fatalf("%d Reservierungen erteilt, erwartet 4", ok)
	}
	sum, _ := r.Summe(ctx)
	if sum != 2<<30 {
		t.Fatalf("Summe %d", sum)
	}
	// Abgelaufene Reservierungen zählen nicht.
	r.Now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	if sum, _ := r.Summe(ctx); sum != 0 {
		t.Fatalf("abgelaufene zählen: %d", sum)
	}
	if _, err := r.Reservieren(ctx, "x", 0, time.Hour); err == nil {
		t.Fatal("Nullreservierung")
	}
}

// Die Ablehnung nennt Zahlen, und Reste eines abgebrochenen Laufs verfallen
// mit dem nächsten Start statt erst nach Stunden.
func TestZuWenigUndVerwerfen(t *testing.T) {
	ctx := context.Background()
	db, err := betriebdb.Open(filepath.Join(t.TempDir(), "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := &Reservierungen{DB: db, Messen: func() (Messung, error) { return Messung{FreiBytes: 9 * gib}, nil }}
	if _, err := r.Reservieren(ctx, "u1-update", 2*gib, time.Hour); err != nil {
		t.Fatal(err)
	}
	_, err = r.Reservieren(ctx, "u1-update", 4*gib, time.Hour)
	var z ZuWenig
	if !errors.Is(err, ErrKeinPlatz) || !errors.As(err, &z) || z.Frei != 7*gib || z.Noetig != 8*gib {
		t.Fatalf("%v %+v", err, z)
	}
	if err := Verwerfen(ctx, r.DB); err != nil {
		t.Fatal(err)
	}
	if n, _ := r.Summe(ctx); n != 0 {
		t.Errorf("übrig %d", n)
	}
}
