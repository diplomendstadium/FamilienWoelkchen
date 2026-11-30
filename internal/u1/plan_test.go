package u1

import (
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
)

var t0 = time.Date(2026, 12, 1, 4, 0, 0, 0, time.UTC)

func k(v string, tage float64) Kandidat {
	return Kandidat{Version: version.MustParse(v), ErstmalsGeprueft: t0.Add(time.Duration(tage * 24 * float64(time.Hour)))}
}

func TestPlanVerzoegerungAbErstemSichten(t *testing.T) {
	inst := version.MustParse("v0.1")
	// Veröffentlichungszeit lange zurück: zählt nicht.
	c := k("v0.2", 0)
	c.Veroeffentlicht = t0.Add(-365 * 24 * time.Hour)
	tm, ok := Plan(inst, []Kandidat{c}, StandardVerzoegerung)
	if !ok || tm.Version.String() != "v0.2" || !tm.Zeit.Equal(t0.Add(72*time.Hour)) || tm.Faellig(t0.Add(71*time.Hour)) || !tm.Faellig(t0.Add(72*time.Hour)) {
		t.Fatal(tm, ok)
	}
	// Ohne Wartezeit sofort.
	if tm, _ := Plan(inst, []Kandidat{c}, 0); !tm.Faellig(t0) {
		t.Fatal("Wartezeit 0")
	}
	// Bereits installierte oder ältere Kandidaten zählen nicht.
	if _, ok := Plan(version.MustParse("v0.2"), []Kandidat{c, k("v0.1", -5)}, 0); ok {
		t.Fatal("nichts zu tun erwartet")
	}
}

func TestPlanHoehereErsetztAeltere(t *testing.T) {
	inst := version.MustParse("v0.1")
	// v0.2 seit Tag 0, v0.3 ab Tag 2 gesehen: nach drei Tagen wartet die Instanz auf v0.3 (Tag 5).
	tm, _ := Plan(inst, []Kandidat{k("v0.2", 0), k("v0.3", 2)}, StandardVerzoegerung)
	if tm.Version.String() != "v0.3" || !tm.Zeit.Equal(t0.Add(5*24*time.Hour)) || tm.Obergrenze {
		t.Fatal(tm)
	}
	// Numerischer Vergleich: v0.10 ist höher als v0.9.
	tm, _ = Plan(inst, []Kandidat{k("v0.10", 1), k("v0.9", 0)}, 0)
	if tm.Version.String() != "v0.10" {
		t.Fatal(tm)
	}
}

func TestPlanObergrenzeDreissigTage(t *testing.T) {
	inst := version.MustParse("v0.1")
	// Alle neun Tage eine neue Freigabe bei 10 Tagen Wartezeit: ohne Obergrenze würde nie installiert.
	ks := []Kandidat{k("v0.2", 0), k("v0.3", 9), k("v0.4", 18), k("v0.5", 27)}
	tm, _ := Plan(inst, ks, 10*24*time.Hour)
	if tm.Version.String() != "v0.5" || !tm.Zeit.Equal(t0.Add(30*24*time.Hour)) || !tm.Obergrenze {
		t.Fatal(tm)
	}
}

func TestPruefeVerzoegerung(t *testing.T) {
	for _, d := range []time.Duration{0, 24 * time.Hour, 30 * 24 * time.Hour} {
		if PruefeVerzoegerung(d) != nil {
			t.Error(d)
		}
	}
	for _, d := range []time.Duration{-24 * time.Hour, 31 * 24 * time.Hour, time.Hour} {
		if PruefeVerzoegerung(d) == nil {
			t.Error(d)
		}
	}
}
