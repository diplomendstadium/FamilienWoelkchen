package dnsfilter

import (
	"bytes"
	"sort"
	"strings"
)

// Kompakte unveränderliche Sperrtabelle (SPEC.md 13.1, S0 E-C4): alle Namen
// in einem Bytepuffer mit sortierten Offsets; Suche per Binärsuche über den
// Namen und seine Elternnamen. 1,4 Mio. Regeln brauchen etwa 50–70 MiB.

type namen struct {
	puffer []byte
	off    []uint32
}

func baueNamen(n []string) namen {
	t := namen{off: make([]uint32, 0, len(n))}
	g := 0
	for _, s := range n {
		g += len(s)
	}
	t.puffer = make([]byte, 0, g)
	for _, s := range n {
		t.off = append(t.off, uint32(len(t.puffer)))
		t.puffer = append(t.puffer, s...)
	}
	return t
}

func (t *namen) name(i int) []byte {
	ende := uint32(len(t.puffer))
	if i+1 < len(t.off) {
		ende = t.off[i+1]
	}
	return t.puffer[t.off[i]:ende]
}

func (t *namen) enthaelt(s string) bool {
	b := []byte(s)
	i := sort.Search(len(t.off), func(i int) bool { return bytes.Compare(t.name(i), b) >= 0 })
	return i < len(t.off) && bytes.Equal(t.name(i), b)
}

func (t *namen) laenge() int { return len(t.off) }

// Tabelle ist ein aktives Filterset.
type Tabelle struct {
	sub, exakt, aus namen
}

// LeereTabelle sperrt nichts (DNS-Filterlisten abgewählt).
var LeereTabelle = &Tabelle{}

// Anzahl liefert die wirksamen Einträge.
func (t *Tabelle) Anzahl() int { return t.sub.laenge() + t.exakt.laenge() + t.aus.laenge() }

func passt(tab *namen, h string, auchExakt *namen) bool {
	if auchExakt != nil && auchExakt.enthaelt(h) {
		return true
	}
	for {
		if tab.enthaelt(h) {
			return true
		}
		i := strings.IndexByte(h, '.')
		if i < 0 {
			return false
		}
		h = h[i+1:]
	}
}

// Gesperrt prüft einen Anfragenamen (mit oder ohne abschließenden Punkt,
// beliebige Groß-/Kleinschreibung).
func (t *Tabelle) Gesperrt(name string) bool {
	if t == nil || t.Anzahl() == 0 {
		return false
	}
	h := strings.ToLower(strings.TrimSuffix(name, "."))
	if h == "" {
		return false
	}
	if !passt(&t.sub, h, &t.exakt) {
		return false
	}
	return t.aus.laenge() == 0 || !passt(&t.aus, h, nil)
}

// sortiertEindeutig sortiert und entfernt Doppelte in place.
func sortiertEindeutig(s []string) []string {
	sort.Strings(s)
	out := s[:0]
	for _, x := range s {
		if len(out) == 0 || x != out[len(out)-1] {
			out = append(out, x)
		}
	}
	return out
}

// Kombinieren baut aus mehreren Regelsätzen eine Tabelle; exakte Einträge,
// die eine Subdomain-Sperre schon abdeckt, entfallen.
func Kombinieren(saetze []*Regelsatz) *Tabelle {
	var sub, exakt, aus []string
	for _, r := range saetze {
		sub = append(sub, r.Sub...)
		exakt = append(exakt, r.Exakt...)
		aus = append(aus, r.Ausnahme...)
	}
	sub = sortiertEindeutig(sub)
	st := baueNamen(sub)
	// Subdomain-Regeln, deren Elternname schon gesperrt ist, entfallen.
	ohne := sub[:0:0]
	for _, n := range sub {
		if i := strings.IndexByte(n, '.'); i < 0 || !passt(&st, n[i+1:], nil) {
			ohne = append(ohne, n)
		}
	}
	if len(ohne) != len(sub) {
		st = baueNamen(ohne)
	}
	exakt = sortiertEindeutig(exakt)
	e := exakt[:0]
	for _, n := range exakt {
		if !passt(&st, n, nil) {
			e = append(e, n)
		}
	}
	return &Tabelle{sub: st, exakt: baueNamen(e), aus: baueNamen(sortiertEindeutig(aus))}
}
