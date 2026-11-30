// Labor: kompakte Sperrtabelle als Messalternative zur urlfilter-Engine.
// Eingabe ist die bereits normalisierte Liste (||name^ = mit Subdomains,
// |name^ = genau dieser Name). Alle Namen liegen in einem Bytepuffer, dazu
// sortierte Offsets; Suche per Binärsuche über den Namen und seine Elternnamen.
package main

import (
	"bufio"
	"bytes"
	"os"
	"sort"
	"strings"
)

type tabelle struct {
	puffer []byte
	off    []uint32 // Start jedes Namens; Ende = nächster Start
}

func (t *tabelle) name(i int) []byte {
	ende := uint32(len(t.puffer))
	if i+1 < len(t.off) {
		ende = t.off[i+1]
	}
	return t.puffer[t.off[i]:ende]
}

func baue(namen []string) *tabelle {
	sort.Strings(namen)
	t := &tabelle{off: make([]uint32, 0, len(namen))}
	n := 0
	for _, s := range namen {
		n += len(s)
	}
	t.puffer = make([]byte, 0, n)
	for _, s := range namen {
		t.off = append(t.off, uint32(len(t.puffer)))
		t.puffer = append(t.puffer, s...)
	}
	return t
}

func (t *tabelle) enthaelt(s string) bool {
	b := []byte(s)
	i := sort.Search(len(t.off), func(i int) bool { return bytes.Compare(t.name(i), b) >= 0 })
	return i < len(t.off) && bytes.Equal(t.name(i), b)
}

type kompakt struct{ sub, exakt *tabelle }

func ladeKompakt(pfad string) (*kompakt, error) {
	f, err := os.Open(pfad)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var sub, ex []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		z := sc.Text()
		switch {
		case strings.HasPrefix(z, "||") && strings.HasSuffix(z, "^"):
			sub = append(sub, z[2:len(z)-1])
		case strings.HasPrefix(z, "|") && strings.HasSuffix(z, "^"):
			ex = append(ex, z[1:len(z)-1])
		}
	}
	return &kompakt{sub: baue(sub), exakt: baue(ex)}, sc.Err()
}

func (k *kompakt) gesperrt(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	if k.exakt.enthaelt(h) {
		return true
	}
	for {
		if k.sub.enthaelt(h) {
			return true
		}
		i := strings.IndexByte(h, '.')
		if i < 0 {
			return false
		}
		h = h[i+1:]
	}
}
