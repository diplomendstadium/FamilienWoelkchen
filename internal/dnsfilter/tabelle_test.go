package dnsfilter

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/netip"
	"os"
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

// referenz ist die einfache Mengenfassung des Aufbaus (SPEC.md 13.1, 13.3):
// Satz i ist Bit i der Masken; ein Eintrag entfällt, wenn Subdomain-Sperren
// über ihm (bei exakten Einträgen auch auf ihm) alle seine Listen abdecken.
func referenz(saetze []*Regelsatz) (sub, exakt, aus []string, masken map[string]uint16) {
	s, e, a := map[string]uint16{}, map[string]uint16{}, map[string]bool{}
	for i, r := range saetze {
		for _, n := range r.Sub {
			s[n] |= 1 << i
		}
		for _, n := range r.Exakt {
			e[n] |= 1 << i
		}
		for _, n := range r.Ausnahme {
			a[n] = true
		}
	}
	gedeckt := func(n string, ab int) (uint16, bool) {
		teile := strings.Split(n, ".")
		var m uint16
		ok := false
		for i := ab; i < len(teile); i++ {
			if x, da := s[strings.Join(teile[i:], ".")]; da {
				m |= x
				ok = true
			}
		}
		return m, ok
	}
	masken = map[string]uint16{}
	for n, m := range s {
		if el, ok := gedeckt(n, 1); !ok || m&^el != 0 {
			sub = append(sub, n)
			masken["s:"+n] = m
		}
	}
	for n, m := range e {
		if el, ok := gedeckt(n, 0); !ok || m&^el != 0 {
			exakt = append(exakt, n)
			masken["e:"+n] = m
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

// trefferReferenz bestimmt die Listen, die einen Namen sperren würden, aus
// den Regelsätzen selbst.
func trefferReferenz(saetze []*Regelsatz, h string) (bool, uint16) {
	teile := strings.Split(h, ".")
	unter := func(l []string) bool {
		for i := range teile {
			if slices.Contains(l, strings.Join(teile[i:], ".")) {
				return true
			}
		}
		return false
	}
	var m uint16
	for i, r := range saetze {
		if unter(r.Ausnahme) {
			return false, 0
		}
		if unter(r.Sub) || slices.Contains(r.Exakt, h) {
			m |= 1 << i
		}
	}
	for _, r := range saetze {
		if unter(r.Ausnahme) {
			return false, 0
		}
	}
	return m != 0, m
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
		ws, we, wa, wm := referenz(saetze)
		var a aufbau
		for i, rs := range saetze {
			a.liste(i)
			if err := a.text(rs.Text()); err != nil {
				t.Fatal(err)
			}
		}
		for i, tab := range []*Tabelle{Kombinieren(saetze), a.tabelle()} {
			if !slices.Equal(eintraege(&tab.sub), ws) || !slices.Equal(eintraege(&tab.exakt), we) || !slices.Equal(eintraege(&tab.aus), wa) {
				t.Fatalf("Runde %d, Weg %d: Tabelle weicht ab:\nsub %v\nwant %v\nexakt %v\nwant %v", runde, i,
					eintraege(&tab.sub), ws, eintraege(&tab.exakt), we)
			}
			for k, n := range ws {
				if !tab.sub.enthaelt(n) || !tab.sub.enthaeltBytes([]byte(n)) {
					t.Fatalf("%s fehlt bei der Suche", n)
				}
				if tab.sub.maske[k] != wm["s:"+n] {
					t.Fatalf("Maske von %s = %b, erwartet %b", n, tab.sub.maske[k], wm["s:"+n])
				}
			}
			for k, n := range we {
				if tab.exakt.maske[k] != wm["e:"+n] {
					t.Fatalf("Maske von |%s = %b, erwartet %b", n, tab.exakt.maske[k], wm["e:"+n])
				}
			}
			// Jede Anfrage liefert genau die Listen, die sie sperren würden.
			for range 300 {
				n := fmt.Sprintf("w%d.example", r.IntN(40))
				for k := r.IntN(4); k > 0; k-- {
					n = fmt.Sprintf("w%d.%s", r.IntN(40), n)
				}
				g, m := tab.Treffer(n)
				wg, wmk := trefferReferenz(saetze, n)
				if g != wg || m != wmk {
					t.Fatalf("Treffer(%s) = %v %b, erwartet %v %b", n, g, m, wg, wmk)
				}
			}
		}
	}
}

// Eindeutige Einträge je Liste: was ohne die Liste nicht gesperrt wäre,
// auch über eine Elterndomain einer anderen Liste gezählt.
func TestEindeutig(t *testing.T) {
	a := &Regelsatz{Sub: []string{"werbung.example", "nur-a.example", "frei.example"}, Exakt: []string{"genau.example"}}
	b := &Regelsatz{Sub: []string{"x.werbung.example", "nur-b.example"}, Exakt: []string{"genau.example", "y.nur-a.example", "allein.example"}}
	c := &Regelsatz{Sub: []string{"example"}, Ausnahme: []string{"frei.example"}}
	tab := Kombinieren([]*Regelsatz{a, b, c})
	// a: werbung.example und nur-a.example liegen unter example (c) → keine;
	// ohne c: siehe unten.
	if !slices.Equal(tab.Eindeutig, []int{0, 0, 1}) {
		t.Errorf("mit Elternregel: %v", tab.Eindeutig)
	}
	tab = Kombinieren([]*Regelsatz{a, b})
	// a: werbung.example, nur-a.example (frei.example ist nicht ausgenommen,
	// weil die Ausnahme in c stand) → 3; b: nur-b.example, allein.example → 2
	// (x.werbung.example und y.nur-a.example deckt a ab, genau.example haben beide).
	if !slices.Equal(tab.Eindeutig, []int{3, 2}) {
		t.Errorf("ohne Elternregel: %v", tab.Eindeutig)
	}
	tab = Kombinieren([]*Regelsatz{a, b, {Ausnahme: []string{"nur-b.example", "frei.example"}}})
	if !slices.Equal(tab.Eindeutig, []int{2, 1, 0}) {
		t.Errorf("mit Ausnahmen: %v", tab.Eindeutig)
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
	if raceAktiv {
		t.Skip("Speichermessung nur ohne Race-Detektor (läuft im zweiten Durchgang von tools/test)")
	}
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

// Sperren je Liste (SPEC.md 13.3): beteiligte und allein verantwortliche
// Listen über den Handler gezählt, Ausnahmen und Freigaben für keine Liste,
// Stunden nach 14 Tagen gelöscht, Entfernen mit der Liste.
func TestListenZaehler(t *testing.T) {
	d, _ := testDienst(t)
	ctx := context.Background()
	os.WriteFile(d.listenDatei("L1"), []byte("||werbung.example^\n||nur1.example^\n@@||frei.werbung.example^\n"), 0o640)
	os.WriteFile(d.listenDatei("L2"), []byte("||x.werbung.example^\n|genau.example^\n"), 0o640)
	d.Sp.SetzeEinstellung(ctx, "freigaben", "eigen.werbung.example")
	if err := d.Neuaufbau(ctx); err != nil {
		t.Fatal(err)
	}
	geraet := netip.MustParseAddr("10.218.0.2")
	for _, n := range []string{"werbung.example", "a.x.werbung.example", "x.werbung.example", "nur1.example", "genau.example",
		"frei.werbung.example", "eigen.werbung.example", "nichts.example"} {
		tab := d.tab.Load()
		if g, m := tab.Treffer(n); g {
			d.z.Zaehle(geraet, Gesperrt)
			d.z.Listen(tab.Listen, m)
		}
	}
	if err := d.Sp.Speichern(ctx, d.z); err != nil {
		t.Fatal(err)
	}
	// Alte Stunde: nur in 14 Tagen; zu alte: gelöscht.
	h := stunde(d.Now())
	d.Sp.SetzeEinstellung(ctx, listeSchluessel("L1", h-48), "5,2")
	d.Sp.SetzeEinstellung(ctx, listeSchluessel("L1", h-StatistikStunden), "99,99")
	d.Sp.SetzeEinstellung(ctx, listeSchluessel("L10", h-StatistikStunden), "99,99")
	if err := d.Sp.Speichern(ctx, d.z); err != nil {
		t.Fatal(err)
	}
	s, err := d.Sp.LiesStatistik(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// L1: werbung, a.x.werbung, x.werbung, nur1 beteiligt; allein werbung, nur1.
	// L2: a.x.werbung, x.werbung, genau beteiligt; allein genau.
	if s.Listen24["L1"] != (ListenSperren{4, 2}) || s.Listen24["L2"] != (ListenSperren{3, 1}) || s.Listen14["L1"] != (ListenSperren{9, 4}) {
		t.Errorf("Sperren je Liste: %v / %v", s.Listen24, s.Listen14)
	}
	var n int
	d.Sp.DB.QueryRow(`SELECT count(*) FROM setting WHERE key LIKE 'liste|%'`).Scan(&n)
	if n != 3 {
		t.Errorf("Stunden nicht aufgeräumt: %d", n)
	}
	st, _ := d.StatusLesen(ctx)
	for _, l := range st.Listen {
		switch l.ID {
		case "L1":
			if l.Eindeutig != 2 {
				t.Errorf("L1 eindeutig %d", l.Eindeutig)
			}
		case "L2":
			if l.Eindeutig != 1 {
				t.Errorf("L2 eindeutig %d", l.Eindeutig)
			}
		}
	}
	ops := d.Ops()
	if _, err := ops["liste.entfernen"].Run(ctx, "fw-vpn", []byte(`{"id":"L1"}`)); err != nil {
		t.Fatal(err)
	}
	if s, _ := d.Sp.LiesStatistik(ctx); s.Listen14["L1"] != (ListenSperren{}) || s.Listen14["L2"].Beteiligt != 3 {
		t.Errorf("nach Entfernen: %v", s.Listen14)
	}
}
