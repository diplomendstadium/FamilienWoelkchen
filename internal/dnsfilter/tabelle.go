package dnsfilter

import (
	"bytes"
	"errors"
	"math/bits"
	"slices"
	"sort"
	"strings"
)

// Kompakte unveränderliche Sperrtabelle (SPEC.md 13.1, S0 E-C4): alle Namen
// in einem Bytepuffer mit sortierten Offsets; Suche per Binärsuche über den
// Namen und seine Elternnamen. Die Standardlisten (1,7 Mio. Einträge mit
// Listenmasken) brauchen etwa 41 MiB.
//
// Zähler je Liste (SPEC.md 13.3): Jede Sperre trägt eine Maske der Listen
// (Bit i = i-te aktive Liste, höchstens MaxQuellen), die sie enthalten. Eine
// Subdomain-Regel unter einer schon gesperrten Elterndomain entfällt nur,
// wenn deren Listen sie schon alle abdecken; so liefert eine Anfrage die
// Listen, die sie sperren würden, ohne die Tabelle wesentlich zu vergrößern.

type namen struct {
	puffer []byte
	off    []uint32
	// maske je Eintrag (nur Sperren; Ausnahmen haben keine).
	maske []uint16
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
func (t *namen) enthaelt(s string) bool { return t.index(s) >= 0 }

// index liefert die Stelle eines Namens (-1: fehlt).
func (t *namen) index(s string) int {
	i := sort.Search(len(t.off), func(i int) bool { return string(t.name(i)) >= s })
	if i < len(t.off) && string(t.name(i)) == s {
		return i
	}
	return -1
}

func (t *namen) enthaeltBytes(b []byte) bool { return t.indexBytes(b) >= 0 }

func (t *namen) indexBytes(b []byte) int {
	i := sort.Search(len(t.off), func(i int) bool { return bytes.Compare(t.name(i), b) >= 0 })
	if i < len(t.off) && bytes.Equal(t.name(i), b) {
		return i
	}
	return -1
}

func (t *namen) maskeVon(i int) uint16 {
	if t.maske == nil {
		return 0
	}
	return t.maske[i]
}

// abdeckungBytes sammelt die Masken aller Subdomain-Sperren für h und seine
// Elternnamen; gefunden meldet, ob überhaupt eine passt.
func abdeckungBytes(tab *namen, h []byte) (m uint16, gefunden bool) {
	for {
		if i := tab.indexBytes(h); i >= 0 {
			m |= tab.maskeVon(i)
			gefunden = true
		}
		j := bytes.IndexByte(h, '.')
		if j < 0 {
			return m, gefunden
		}
		h = h[j+1:]
	}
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
	// Listen sind die IDs der Listen nach Bit der Masken, Eindeutig je Liste
	// die Einträge, die ohne sie nicht gesperrt wären.
	Listen    []string
	Eindeutig []int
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
	g, _ := t.Treffer(name)
	return g
}

// Treffer prüft einen Anfragenamen und liefert bei einer Sperre die Maske
// der Listen, die ihn sperren würden. Greift eine Ausnahme oder Freigabe,
// ist er nicht gesperrt und zählt für keine Liste.
func (t *Tabelle) Treffer(name string) (bool, uint16) {
	if t == nil || t.Anzahl() == 0 {
		return false, 0
	}
	h := strings.ToLower(strings.TrimSuffix(name, "."))
	if h == "" {
		return false, 0
	}
	var m uint16
	gefunden := false
	if i := t.exakt.index(h); i >= 0 {
		m, gefunden = t.exakt.maskeVon(i), true
	}
	for x := h; ; {
		if i := t.sub.index(x); i >= 0 {
			m |= t.sub.maskeVon(i)
			gefunden = true
		}
		j := strings.IndexByte(x, '.')
		if j < 0 {
			break
		}
		x = x[j+1:]
	}
	if !gefunden || (t.aus.laenge() > 0 && passt(&t.aus, h, nil)) {
		return false, 0
	}
	return true, m
}

// ListenVon übersetzt eine Maske in die IDs der Listen.
func (t *Tabelle) ListenVon(m uint16) []string {
	var out []string
	for i, id := range t.Listen {
		if m&(1<<i) != 0 {
			out = append(out, id)
		}
	}
	return out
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
// die Subdomain-Sperren derselben Listen schon abdecken, entfallen. Satz i
// ist Liste i der Masken.
func Kombinieren(saetze []*Regelsatz) *Tabelle {
	var a aufbau
	for i, r := range saetze {
		a.liste(i)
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
	// mitMaske: je Name die Maske bit sammeln (Sperren).
	mitMaske bool
	bit      uint16
	maske    []uint16
}

// reserviere sorgt für Platz, damit der Puffer nicht verdoppelnd wächst.
func (s *sammler) reserviere(anzahl, groesse int) {
	s.off = slices.Grow(s.off, anzahl)
	s.puffer = slices.Grow(s.puffer, groesse)
	if s.mitMaske {
		s.maske = slices.Grow(s.maske, anzahl)
	}
}

func (s *sammler) add(n []byte) {
	s.off = append(s.off, uint32(len(s.puffer)))
	s.puffer = append(s.puffer, n...)
	if s.mitMaske {
		s.maske = append(s.maske, s.bit)
	}
}

func (s *sammler) addString(n string) {
	s.off = append(s.off, uint32(len(s.puffer)))
	s.puffer = append(s.puffer, n...)
	if s.mitMaske {
		s.maske = append(s.maske, s.bit)
	}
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
	if s.mitMaske {
		t.maske = make([]uint16, 0, anzahl)
	}
	for k, i := range idx {
		n := s.name(i)
		if k == 0 || !bytes.Equal(n, letzter) {
			t.off = append(t.off, uint32(len(t.puffer)))
			t.puffer = append(t.puffer, n...)
			letzter = n
			if s.mitMaske {
				t.maske = append(t.maske, 0)
			}
		}
		if s.mitMaske {
			// Doppelte aus mehreren Listen vereinen ihre Masken.
			t.maske[len(t.maske)-1] |= s.maske[i]
		}
	}
	*s = sammler{mitMaske: s.mitMaske, bit: s.bit}
	return t
}

// ohne entfernt alle Einträge, für die weg true liefert. weg sieht dabei die
// unveränderte Tabelle; danach wird an Ort und Stelle verdichtet.
func (t *namen) ohne(weg func(n []byte, m uint16) bool) {
	raus := make([]uint64, (len(t.off)+63)/64)
	entfernt, bytesRaus := 0, 0
	for i := range t.off {
		if n := t.name(i); weg(n, t.maskeVon(i)) {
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
		if t.maske != nil {
			t.maske[j] = t.maske[i]
		}
		w, j = w+ende-start, j+1
	}
	t.puffer, t.off = t.puffer[:w], t.off[:j]
	if t.maske != nil {
		t.maske = t.maske[:j]
	}
	if bytesRaus >= 1<<20 {
		// Größeren Verschnitt nicht dauerhaft halten.
		t.puffer, t.off = slices.Clone(t.puffer), slices.Clone(t.off)
		if t.maske != nil {
			t.maske = slices.Clone(t.maske)
		}
	}
}

type aufbau struct {
	sub, exakt, aus sammler
	// listen ist die Zahl der Listen mit Maskenbit.
	listen int
}

// liste beginnt die Einträge der i-ten Liste (Bit i der Masken; ab
// MaxQuellen ohne Bit).
func (a *aufbau) liste(i int) {
	var b uint16
	if i >= 0 && i < MaxQuellen {
		b = 1 << i
		a.listen = max(a.listen, i+1)
	}
	a.sub.mitMaske, a.exakt.mitMaske = true, true
	a.sub.bit, a.exakt.bit = b, b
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
	// Subdomain-Regeln, deren Elternnamen schon gesperrt sind, entfallen,
	// soweit deren Listen sie abdecken (ohne Masken: immer).
	st.ohne(func(n []byte, m uint16) bool {
		i := bytes.IndexByte(n, '.')
		if i < 0 {
			return false
		}
		el, ok := abdeckungBytes(&st, n[i+1:])
		return ok && m&^el == 0
	})
	e := a.exakt.namen()
	e.ohne(func(n []byte, m uint16) bool {
		el, ok := abdeckungBytes(&st, n)
		return ok && m&^el == 0
	})
	t := &Tabelle{sub: st, exakt: e, aus: a.aus.namen()}
	if a.listen > 0 {
		t.Eindeutig = t.eindeutig(a.listen)
	}
	return t
}

// eindeutig zählt je Liste die Sperren, die keine andere Liste abdeckt,
// weder mit demselben Eintrag noch über eine Elterndomain; von Ausnahmen
// oder Freigaben aufgehobene zählen nicht.
func (t *Tabelle) eindeutig(listen int) []int {
	out := make([]int, listen)
	zaehle := func(n []byte, m, abgedeckt uint16) {
		if m == 0 || m&(m-1) != 0 || abgedeckt&^m != 0 {
			return
		}
		if t.aus.laenge() > 0 && passtBytes(&t.aus, n) {
			return
		}
		out[bits.TrailingZeros16(m)]++
	}
	for i := range t.sub.off {
		n := t.sub.name(i)
		var el uint16
		if j := bytes.IndexByte(n, '.'); j >= 0 {
			el, _ = abdeckungBytes(&t.sub, n[j+1:])
		}
		zaehle(n, t.sub.maske[i], el)
	}
	for i := range t.exakt.off {
		n := t.exakt.name(i)
		el, _ := abdeckungBytes(&t.sub, n)
		zaehle(n, t.exakt.maske[i], el)
	}
	return out
}
