package verwaltung

import (
	"math"
	"regexp"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/erscheinungsbild"
)

func TestRundeAchse(t *testing.T) {
	for _, c := range []struct{ m, max, schritt float64 }{
		{0, 4, 1}, {1, 4, 1}, {3, 4, 1}, {5, 8, 2}, {9, 10, 2.5}, {37, 40, 10}, {1234, 2000, 500},
	} {
		if max, schritt := rundeAchse(c.m); max != c.max || schritt != c.schritt {
			t.Errorf("rundeAchse(%v) = %v, %v", c.m, max, schritt)
		}
	}
}

// Das Schaubild ist reines SVG ohne Inline-Stile, maskiert Namen, zeichnet
// die Gesamtlinie zuletzt und färbt ab der neunten Reihe gestrichelt.
func TestSchaubild(t *testing.T) {
	s := schaubild{Titel: "Test <x>", X: []string{"A", "B", "C"}, XAchse: []string{"a", "", "c"}}
	s.Linien = append(s.Linien, linie{Name: "Gesamt", Werte: []float64{1, 2, 30}, Gesamt: true})
	for i := 0; i < 9; i++ {
		s.Linien = append(s.Linien, linie{Name: "d<" + string(rune('a'+i)) + ">", Werte: []float64{0, math.NaN(), 3}})
	}
	h := string(s.HTML())
	if strings.Contains(h, "style=") || strings.Contains(h, "<script") || strings.Contains(h, "d<a>") || !strings.Contains(h, "d&lt;a&gt;") || !strings.Contains(h, `aria-label="Test &lt;x&gt;"`) {
		t.Fatal(h)
	}
	if strings.LastIndex(h, `<g class="gesamt">`) < strings.LastIndex(h, `<g class="reihe-`) {
		t.Error("Gesamtlinie nicht zuoberst")
	}
	if !strings.Contains(h, `<g class="reihe-1 strich">`) || strings.Count(h, `<g class="reihe-1`) != 2 {
		t.Error("neunte Reihe nicht gestrichelt")
	}
	// Lücken (NaN) fehlen in der Linie und erscheinen in der Tabelle als –.
	if !strings.Contains(h, "<td>–</td>") || regexp.MustCompile(`NaN`).MatchString(h) {
		t.Error("Lücke falsch")
	}
	if !strings.Contains(h, ">40</text>") || !strings.Contains(h, "Zahlen als Tabelle") {
		t.Error("Achse oder Tabelle fehlt")
	}
}

// Jede Linienfarbe hat in Matrix und den schlichten Fassungen mindestens 3:1 zur Fläche.
func TestSchaubildFarben(t *testing.T) {
	for _, bild := range []string{erscheinungsbild.Neon, erscheinungsbild.Matrix, erscheinungsbild.Hell, erscheinungsbild.Dunkel} {
		css := string(Stil(bild))
		farben := map[string]string{}
		for _, m := range regexp.MustCompile(`--([a-z0-9-]+): (#[0-9a-f]{6});`).FindAllStringSubmatch(css, -1) {
			farben[m[1]] = m[2]
		}
		for i := 1; i <= sbFarben; i++ {
			k := "reihe-" + string(rune('0'+i))
			if farben[k] == "" || !strings.Contains(css, "."+k+" {") {
				t.Errorf("%s: %s fehlt", bild, k)
				continue
			}
			if bild != erscheinungsbild.Neon && kontrast(t, farben[k], farben["flaeche"]) < 3 {
				t.Errorf("%s: %s zu schwach", bild, k)
			}
		}
	}
}
