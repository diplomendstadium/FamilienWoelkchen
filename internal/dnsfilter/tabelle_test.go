package dnsfilter

import (
	"fmt"
	"math/rand/v2"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func eintraege(t *namen) []string {
	out := make([]string, t.laenge())
	for i := range out {
		out[i] = string(t.name(i))
	}
	return out
}

// referenz ist die einfache Mengenfassung des Aufbaus (SPEC.md 13.1).
func referenz(saetze []*Regelsatz) (sub, exakt, aus []string) {
	s, e, a := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, r := range saetze {
		for _, n := range r.Sub {
			s[n] = true
		}
		for _, n := range r.Exakt {
			e[n] = true
		}
		for _, n := range r.Ausnahme {
			a[n] = true
		}
	}
	gedeckt := func(n string, ab int) bool {
		teile := strings.Split(n, ".")
		for i := ab; i < len(teile); i++ {
			if s[strings.Join(teile[i:], ".")] {
				return true
			}
		}
		return false
	}
	for n := range s {
		if !gedeckt(n, 1) {
			sub = append(sub, n)
		}
	}
	for n := range e {
		if !gedeckt(n, 0) {
			exakt = append(exakt, n)
		}
	}
	for n := range a {
		aus = append(aus, n)
	}
	slices.Sort(sub)
	slices.Sort(exakt)
	slices.Sort(aus)
	return
}

func zufallsSaetze(r *rand.Rand, listen, je int) []*Regelsatz {
	wort := func() string { return fmt.Sprintf("w%d", r.IntN(40)) }
	name := func() string {
		n := wort() + ".example"
		for k := r.IntN(3); k > 0; k-- {
			n = wort() + "." + n
		}
		return n
	}
	var saetze []*Regelsatz
	for range listen {
		rs := &Regelsatz{}
		for range je {
			switch r.IntN(5) {
			case 0, 1, 2:
				rs.Sub = append(rs.Sub, name())
			case 3:
				rs.Exakt = append(rs.Exakt, name())
			default:
				rs.Ausnahme = append(rs.Ausnahme, name())
			}
		}
		saetze = append(saetze, rs)
	}
	return saetze
}

// Der speicherarme Aufbau (B-S9-7) liefert dieselbe Tabelle wie die einfache
// Mengenfassung, aus Regelsätzen ebenso wie aus gespeicherten Listen.
func TestAufbauWieReferenz(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 9))
	for runde := range 30 {
		saetze := zufallsSaetze(r, 1+r.IntN(4), r.IntN(400))
		ws, we, wa := referenz(saetze)
		var a aufbau
		for _, rs := range saetze {
			if err := a.text(rs.Text()); err != nil {
				t.Fatal(err)
			}
		}
		for i, tab := range []*Tabelle{Kombinieren(saetze), a.tabelle()} {
			if !slices.Equal(eintraege(&tab.sub), ws) || !slices.Equal(eintraege(&tab.exakt), we) || !slices.Equal(eintraege(&tab.aus), wa) {
				t.Fatalf("Runde %d, Weg %d: Tabelle weicht ab:\nsub %v\nwant %v\nexakt %v\nwant %v", runde, i,
					eintraege(&tab.sub), ws, eintraege(&tab.exakt), we)
			}
			for _, n := range ws {
				if !tab.sub.enthaelt(n) || !tab.sub.enthaeltBytes([]byte(n)) {
					t.Fatalf("%s fehlt bei der Suche", n)
				}
			}
		}
	}
}

func TestAufbauBeschaedigteListe(t *testing.T) {
	var a aufbau
	if err := a.text([]byte("||gut.example^\n|auch.example^\nkaputt\n")); err == nil {
		t.Fatal("beschädigte Liste angenommen")
	}
	if len(a.sub.off)+len(a.exakt.off)+len(a.aus.off) != 0 {
		t.Error("beschädigte Liste hat Einträge beigetragen")
	}
	for _, z := range []string{"||^", "|^", "^", "@@||^", "||x", "@@|a.example^", "||a..example^", "||localhost^", "||drucker.local^"} {
		if a.text([]byte(z+"\n")) == nil {
			t.Errorf("%q angenommen", z)
		}
	}
	if err := a.text([]byte("\n\n||a.example^\n@@||b.example^\n|c.example^")); err != nil {
		t.Errorf("gültige Liste ohne Zeilenende abgelehnt: %v", err)
	}
	if got := a.tabelle().Anzahl(); got != 3 {
		t.Errorf("Anzahl = %d, erwartet 3", got)
	}
}

func TestGueltigerNameBytes(t *testing.T) {
	for _, n := range []string{"", "a", "a.example", "A.example", "-a.example", "a-.example", "xn--bcher-kva.example",
		"a_b.example", "localhost", "x.localhost", "drucker.local", "1.0.0.127.in-addr.arpa", strings.Repeat("a.", 127) + "a",
		strings.Repeat("a.", 126) + "ab", "a..b", ".a", "a.", "*.a.example", "a b.example"} {
		if GueltigerName(n) != gueltigerNameBytes([]byte(n)) {
			t.Errorf("%q: string %v, bytes %v", n, GueltigerName(n), gueltigerNameBytes([]byte(n)))
		}
	}
}

// Der Aufbau darf nicht ein Vielfaches der Tabelle zwischenspeichern: Bei
// 1,35 Mio. Regeln brauchte der alte Weg etwa 200 MiB für 29 MiB Tabelle und
// lief nachts über die Speichergrenze des Dienstes (B-S9-7).
func TestAufbauSpeicher(t *testing.T) {
	var b strings.Builder
	for i := range 200_000 {
		fmt.Fprintf(&b, "||n%07d.liste%d.example^\n", i, i%97)
		if i%5 == 0 {
			fmt.Fprintf(&b, "|genau%07d.example^\n", i)
		}
	}
	text := []byte(b.String())
	runtime.GC()
	var vor, nach runtime.MemStats
	runtime.ReadMemStats(&vor)
	var a aufbau
	if err := a.text(text); err != nil {
		t.Fatal(err)
	}
	tab := a.tabelle()
	runtime.ReadMemStats(&nach)
	groesse := 0
	for _, n := range []*namen{&tab.sub, &tab.exakt, &tab.aus} {
		groesse += cap(n.puffer) + 4*cap(n.off)
	}
	verbraucht := nach.TotalAlloc - vor.TotalAlloc
	t.Logf("Tabelle %d KiB, Aufbau alloziert %d KiB (%.1f×)", groesse>>10, verbraucht>>10, float64(verbraucht)/float64(groesse))
	if verbraucht > uint64(3*groesse) {
		t.Errorf("Aufbau alloziert %d Bytes für eine Tabelle von %d Bytes", verbraucht, groesse)
	}
	if tab.Anzahl() != 240_000 {
		t.Errorf("Anzahl = %d", tab.Anzahl())
	}
}
