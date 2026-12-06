package dnsfilter

import (
	"bytes"
	"errors"
	"slices"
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

// enthaelt sucht ohne Kopie: string(...) im Vergleich alloziert nicht.
func (t *namen) enthaelt(s string) bool {
	i := sort.Search(len(t.off), func(i int) bool { return string(t.name(i)) >= s })
	return i < len(t.off) && string(t.name(i)) == s
}

func (t *namen) enthaeltBytes(b []byte) bool {
	i := sort.Search(len(t.off), func(i int) bool { return bytes.Compare(t.name(i), b) >= 0 })
	return i < len(t.off) && bytes.Equal(t.name(i), b)
}

// passtBytes prüft den Namen und seine Elternnamen ohne Kopie.
func passtBytes(tab *namen, h []byte) bool {
	for {
		if tab.enthaeltBytes(h) {
			return true
		}
		i := bytes.IndexByte(h, '.')
		if i < 0 {
			return false
		}
		h = h[i+1:]
	}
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
	var a aufbau
	for _, r := range saetze {
		a.regelsatz(r)
	}
	return a.tabelle()
}

// Speicherarmer Aufbau (Lastbefund S9, B-S9-7): Die Namen werden je Art
// direkt aus den gespeicherten Listen in einen Bytepuffer mit Offsets
// gesammelt, über eine Indexpermutation sortiert und einmal in die Tabelle
// kopiert. Zwischenlisten aus Strings (16 Byte Kopf je Name, mehrfache
// Kopien) brauchten bei 1,35 Mio. Regeln etwa 200 MiB für eine Tabelle von
// 29 MiB und drückten den Dienst über seine Speichergrenze.

type sammler struct {
	puffer []byte
	off    []uint32
}

// reserviere sorgt für Platz, damit der Puffer nicht verdoppelnd wächst.
func (s *sammler) reserviere(anzahl, groesse int) {
	s.off = slices.Grow(s.off, anzahl)
	s.puffer = slices.Grow(s.puffer, groesse)
}

func (s *sammler) add(n []byte) {
	s.off = append(s.off, uint32(len(s.puffer)))
	s.puffer = append(s.puffer, n...)
}

func (s *sammler) addString(n string) {
	s.off = append(s.off, uint32(len(s.puffer)))
	s.puffer = append(s.puffer, n...)
}

func (s *sammler) name(i uint32) []byte {
	ende := uint32(len(s.puffer))
	if int(i)+1 < len(s.off) {
		ende = s.off[i+1]
	}
	return s.puffer[s.off[i]:ende]
}

// namen sortiert, entfernt Doppelte, liefert eine passgenaue Tabelle und
// gibt den Sammler frei.
func (s *sammler) namen() namen {
	idx := make([]uint32, len(s.off))
	for i := range idx {
		idx[i] = uint32(i)
	}
	slices.SortFunc(idx, func(a, b uint32) int { return bytes.Compare(s.name(a), s.name(b)) })
	anzahl, groesse := 0, 0
	var letzter []byte
	for k, i := range idx {
		if n := s.name(i); k == 0 || !bytes.Equal(n, letzter) {
			anzahl, groesse, letzter = anzahl+1, groesse+len(n), n
		}
	}
	t := namen{puffer: make([]byte, 0, groesse), off: make([]uint32, 0, anzahl)}
	for k, i := range idx {
		if n := s.name(i); k == 0 || !bytes.Equal(n, letzter) {
			t.off = append(t.off, uint32(len(t.puffer)))
			t.puffer = append(t.puffer, n...)
			letzter = n
		}
	}
	*s = sammler{}
	return t
}

// ohne entfernt alle Einträge, für die weg true liefert. weg sieht dabei die
// unveränderte Tabelle; danach wird an Ort und Stelle verdichtet.
func (t *namen) ohne(weg func(n []byte) bool) {
	raus := make([]uint64, (len(t.off)+63)/64)
	entfernt, bytesRaus := 0, 0
	for i := range t.off {
		if n := t.name(i); weg(n) {
			raus[i/64] |= 1 << (i % 64)
			entfernt, bytesRaus = entfernt+1, bytesRaus+len(n)
		}
	}
	if entfernt == 0 {
		return
	}
	w, j := 0, 0
	for i := range t.off {
		start := int(t.off[i])
		ende := len(t.puffer)
		if i+1 < len(t.off) {
			ende = int(t.off[i+1])
		}
		if raus[i/64]&(1<<(i%64)) != 0 {
			continue
		}
		copy(t.puffer[w:], t.puffer[start:ende])
		t.off[j] = uint32(w)
		w, j = w+ende-start, j+1
	}
	t.puffer, t.off = t.puffer[:w], t.off[:j]
	if bytesRaus >= 1<<20 {
		// Größeren Verschnitt nicht dauerhaft halten.
		t.puffer, t.off = slices.Clone(t.puffer), slices.Clone(t.off)
	}
}

type aufbau struct {
	sub, exakt, aus sammler
}

func (a *aufbau) regelsatz(r *Regelsatz) {
	for _, n := range r.Sub {
		a.sub.addString(n)
	}
	for _, n := range r.Exakt {
		a.exakt.addString(n)
	}
	for _, n := range r.Ausnahme {
		a.aus.addString(n)
	}
}

var errListeBeschaedigt = errors.New("gespeicherte Liste beschädigt")

// text übernimmt eine gespeicherte Liste im normalisierten Format, genauso
// streng wie LiesText. Eine beschädigte Liste wird vorab erkannt und trägt
// nichts bei.
func (a *aufbau) text(daten []byte) error {
	var m [3][2]int // je Art Anzahl und Bytes
	if err := textZeilen(daten, nil, &m); err != nil {
		return err
	}
	for i, s := range []*sammler{&a.aus, &a.sub, &a.exakt} {
		s.reserviere(m[i][0], m[i][1])
	}
	return textZeilen(daten, a, nil)
}

func textZeilen(daten []byte, a *aufbau, m *[3][2]int) error {
	for len(daten) > 0 {
		z := daten
		if i := bytes.IndexByte(daten, '\n'); i >= 0 {
			z, daten = daten[:i], daten[i+1:]
		} else {
			daten = nil
		}
		switch {
		case len(z) == 0:
		case bytes.HasPrefix(z, []byte("@@||")) && bytes.HasSuffix(z, []byte("^")) && gueltigerNameBytes(z[4:len(z)-1]):
			if a != nil {
				a.aus.add(z[4 : len(z)-1])
			} else {
				m[0][0], m[0][1] = m[0][0]+1, m[0][1]+len(z)-5
			}
		case bytes.HasPrefix(z, []byte("||")) && bytes.HasSuffix(z, []byte("^")) && gueltigerNameBytes(z[2:len(z)-1]):
			if a != nil {
				a.sub.add(z[2 : len(z)-1])
			} else {
				m[1][0], m[1][1] = m[1][0]+1, m[1][1]+len(z)-3
			}
		case bytes.HasPrefix(z, []byte("|")) && bytes.HasSuffix(z, []byte("^")) && gueltigerNameBytes(z[1:len(z)-1]):
			if a != nil {
				a.exakt.add(z[1 : len(z)-1])
			} else {
				m[2][0], m[2][1] = m[2][0]+1, m[2][1]+len(z)-2
			}
		default:
			return errListeBeschaedigt
		}
	}
	return nil
}

func (a *aufbau) tabelle() *Tabelle {
	st := a.sub.namen()
	// Subdomain-Regeln, deren Elternname schon gesperrt ist, entfallen.
	st.ohne(func(n []byte) bool {
		i := bytes.IndexByte(n, '.')
		return i >= 0 && passtBytes(&st, n[i+1:])
	})
	e := a.exakt.namen()
	e.ohne(func(n []byte) bool { return passtBytes(&st, n) })
	return &Tabelle{sub: st, exakt: e, aus: a.aus.namen()}
}
