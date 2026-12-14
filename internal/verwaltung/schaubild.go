package verwaltung

import (
	"fmt"
	"html"
	"html/template"
	"math"
	"strings"
)

// Linienschaubilder der Verwaltung (Mail-Verlauf, DNS-Filter): serverseitig
// gezeichnetes SVG ohne Skript und ohne Inline-Stile (CSP style-src 'self').
// Farben kommen aus den Klassen reihe-1 … reihe-8 und gesamt der
// Erscheinungsbilder; dazu eine Legende und die Zahlen als Tabelle.

const (
	sbBreite = 640
	sbHoehe  = 220
	sbLinks  = 52
	sbRechts = 12
	sbOben   = 12
	sbUnten  = 28
	sbFarben = 8
)

// linie ist eine Reihe des Schaubilds.
type linie struct {
	Name  string
	Werte []float64
	// Gesamt zeichnet die Linie breit in Textfarbe (Summe aller Reihen).
	Gesamt bool
	// Strich zeichnet sie gestrichelt.
	Strich bool
	klasse string
}

// schaubild beschreibt ein Linienschaubild mit gemeinsamer x-Achse.
type schaubild struct {
	Titel string
	// X beschriftet jeden Punkt in Tabelle und Tooltip, XAchse die Achse
	// (leere Einträge bleiben unbeschriftet).
	X, XAchse []string
	Linien    []linie
	// Wert formatiert Zahlen (Achse, Tabelle); Standard: ganze Zahlen.
	Wert func(float64) string
	// Max ist die feste Obergrenze der y-Achse (etwa 100 für Prozent);
	// 0 wählt sie aus den Daten.
	Max float64
}

// farbenVerteilen gibt den Reihen ohne Gesamt der Reihe nach Farbklassen;
// ab der neunten wiederholen sich die Farben gestrichelt.
func (s *schaubild) farbenVerteilen() {
	n := 0
	for i := range s.Linien {
		l := &s.Linien[i]
		if l.Gesamt {
			l.klasse = "gesamt"
			continue
		}
		l.klasse = fmt.Sprintf("reihe-%d", n%sbFarben+1)
		if n >= sbFarben {
			l.Strich = true
		}
		n++
	}
}

// rundeAchse wählt eine runde Obergrenze mit vier Teilstrichen.
func rundeAchse(m float64) (oben, schritt float64) {
	if m <= 0 {
		return 4, 1
	}
	roh := m / 4
	p := math.Pow(10, math.Floor(math.Log10(roh)))
	for _, f := range []float64{1, 2, 2.5, 5, 10} {
		if f*p >= roh {
			schritt = f * p
			break
		}
	}
	if schritt < 1 {
		schritt = 1
	}
	return schritt * 4, schritt
}

func ganzzahl(v float64) string { return zahlText(int64(math.Round(v))) }

// HTML liefert Schaubild, Legende und Zahlentabelle.
func (s schaubild) HTML() template.HTML {
	s.farbenVerteilen()
	wert := s.Wert
	if wert == nil {
		wert = ganzzahl
	}
	n := len(s.X)
	hoechst := 0.0
	for _, l := range s.Linien {
		for _, v := range l.Werte {
			if !math.IsNaN(v) {
				hoechst = math.Max(hoechst, v)
			}
		}
	}
	oben, schritt := rundeAchse(hoechst)
	if s.Max > 0 {
		oben, schritt = s.Max, s.Max/4
	}
	breite := float64(sbBreite - sbLinks - sbRechts)
	hoehe := float64(sbHoehe - sbOben - sbUnten)
	x := func(i int) float64 {
		if n <= 1 {
			return sbLinks + breite/2
		}
		return sbLinks + breite*float64(i)/float64(n-1)
	}
	y := func(v float64) float64 { return sbOben + hoehe*(1-math.Min(v, oben)/oben) }

	var b strings.Builder
	esc := html.EscapeString
	fmt.Fprintf(&b, `<figure class="schaubild"><svg viewBox="0 0 %d %d" role="img" aria-label="%s">`, sbBreite, sbHoehe, esc(s.Titel))
	for v := 0.0; v <= oben+schritt/2; v += schritt {
		fmt.Fprintf(&b, `<line class="raster" x1="%d" y1="%.1f" x2="%d" y2="%.1f"/>`, sbLinks, y(v), sbBreite-sbRechts, y(v))
		fmt.Fprintf(&b, `<text class="achse" x="%d" y="%.1f" text-anchor="end">%s</text>`, sbLinks-6, y(v)+4, esc(wert(v)))
	}
	for i, t := range s.XAchse {
		if t == "" || i >= n {
			continue
		}
		anker := "middle"
		if i == 0 && n > 1 {
			anker = "start"
		} else if i == n-1 && n > 1 {
			anker = "end"
		}
		fmt.Fprintf(&b, `<line class="raster" x1="%.1f" y1="%d" x2="%.1f" y2="%d"/>`, x(i), sbHoehe-sbUnten, x(i), sbHoehe-sbUnten+4)
		fmt.Fprintf(&b, `<text class="achse" x="%.1f" y="%d" text-anchor="%s">%s</text>`, x(i), sbHoehe-8, anker, esc(t))
	}
	// Die Gesamtlinie zuletzt, damit sie oben liegt.
	reihenfolge := make([]linie, 0, len(s.Linien))
	for _, l := range s.Linien {
		if !l.Gesamt {
			reihenfolge = append(reihenfolge, l)
		}
	}
	for _, l := range s.Linien {
		if l.Gesamt {
			reihenfolge = append(reihenfolge, l)
		}
	}
	for _, l := range reihenfolge {
		klasse := l.klasse
		if l.Strich {
			klasse += " strich"
		}
		var punkte []string
		for i, v := range l.Werte {
			if i < n && !math.IsNaN(v) {
				punkte = append(punkte, fmt.Sprintf("%.1f,%.1f", x(i), y(v)))
			}
		}
		fmt.Fprintf(&b, `<g class="%s"><title>%s</title><polyline points="%s"/>`, klasse, esc(l.Name), strings.Join(punkte, " "))
		for i, v := range l.Werte {
			if i < n && !math.IsNaN(v) {
				fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="2.5"><title>%s, %s: %s</title></circle>`, x(i), y(v), esc(l.Name), esc(s.X[i]), esc(wert(v)))
			}
		}
		b.WriteString(`</g>`)
	}
	b.WriteString(`</svg><ul class="legende">`)
	for _, l := range s.Linien {
		klasse := l.klasse
		if l.Strich {
			klasse += " strich"
		}
		fmt.Fprintf(&b, `<li><span class="legende-strich %s" aria-hidden="true"></span>%s</li>`, klasse, esc(l.Name))
	}
	b.WriteString(`</ul><details class="schaubild-zahlen"><summary>Zahlen als Tabelle</summary><div class="tabelle-rollen"><table><thead><tr><th scope="col"></th>`)
	for _, l := range s.Linien {
		fmt.Fprintf(&b, `<th scope="col">%s</th>`, esc(l.Name))
	}
	b.WriteString(`</tr></thead><tbody>`)
	for i := n - 1; i >= 0; i-- {
		fmt.Fprintf(&b, `<tr><th scope="row">%s</th>`, esc(s.X[i]))
		for _, l := range s.Linien {
			t := "–"
			if i < len(l.Werte) && !math.IsNaN(l.Werte[i]) {
				t = wert(l.Werte[i])
			}
			fmt.Fprintf(&b, `<td>%s</td>`, esc(t))
		}
		b.WriteString(`</tr>`)
	}
	b.WriteString(`</tbody></table></div></details></figure>`)
	return template.HTML(b.String())
}
