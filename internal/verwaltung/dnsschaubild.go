package verwaltung

import (
	"fmt"
	"html/template"
	"math"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/dnsfilter"
)

var wochentagKurz = []string{"So", "Mo", "Di", "Mi", "Do", "Fr", "Sa"}

// prozentText zeigt einen Anteil in Prozent, ganze Werte ohne Nachkomma.
func prozentText(v float64) string {
	if v == math.Trunc(v) {
		return fmt.Sprintf("%.0f %%", v)
	}
	return strings.Replace(fmt.Sprintf("%.1f %%", v), ".", ",", 1)
}

// dnsSchaubilder zeichnet für „Alle Geräte“ (SPEC.md 13.3): Anfragen je
// Stunde der letzten 48 Stunden, Anfragen je Tag der letzten 14 Tage und
// Sperr- und Cachequote je Tag. Grundlage sind nur die Stundensummen.
func dnsSchaubilder(st dnsfilter.Statistik) (stunden48, tage14, quoten14 template.HTML) {
	n := len(st.Stunden)
	if n < 48 {
		return "", "", ""
	}
	zeit := func(i int) time.Time { return time.Unix(st.StundenAb+int64(i)*3600, 0).In(berlin) }

	// 48 Stunden.
	s := schaubild{Titel: "DNS-Anfragen aller Geräte je Stunde, letzte 48 Stunden"}
	ein, gesp, cache := make([]float64, 48), make([]float64, 48), make([]float64, 48)
	for k := 0; k < 48; k++ {
		i := n - 48 + k
		t := zeit(i)
		s.X = append(s.X, fmt.Sprintf("%s %s, %d Uhr", wochentagKurz[t.Weekday()], t.Format("02.01."), t.Hour()))
		achse := ""
		switch t.Hour() {
		case 0:
			achse = wochentagKurz[t.Weekday()] + " " + t.Format("02.01.")
		case 12:
			achse = "12 Uhr"
		}
		s.XAchse = append(s.XAchse, achse)
		ein[k], gesp[k], cache[k] = float64(st.Stunden[i][0]), float64(st.Stunden[i][1]), float64(st.Stunden[i][2])
	}
	s.Linien = []linie{{Name: "Anfragen", Werte: ein, Gesamt: true}, {Name: "gesperrt", Werte: gesp}, {Name: "aus dem Zwischenspeicher", Werte: cache}}
	stunden48 = s.HTML()

	// 14 Kalendertage (Europe/Berlin), heute zuletzt.
	heute := zeit(n - 1)
	tag0 := time.Date(heute.Year(), heute.Month(), heute.Day(), 0, 0, 0, 0, berlin).AddDate(0, 0, -13)
	index := map[string]int{}
	t := schaubild{Titel: "DNS-Anfragen aller Geräte je Tag, letzte 14 Tage"}
	q := schaubild{Titel: "Sperrquote und Cachequote aller Geräte je Tag, letzte 14 Tage", Wert: prozentText, Max: 100}
	for k := 0; k < 14; k++ {
		d := tag0.AddDate(0, 0, k)
		index[d.Format(time.DateOnly)] = k
		x := wochentagKurz[d.Weekday()] + " " + d.Format("02.01.")
		if k == 13 {
			x += " (heute bis jetzt)"
		}
		t.X = append(t.X, x)
		achse := ""
		if (13-k)%2 == 0 {
			achse = d.Format("02.01.")
		}
		t.XAchse = append(t.XAchse, achse)
	}
	q.X, q.XAchse = t.X, t.XAchse
	summe := make([][3]int64, 14)
	for i := 0; i < n; i++ {
		if k, ok := index[zeit(i).Format(time.DateOnly)]; ok {
			for j := 0; j < 3; j++ {
				summe[k][j] += st.Stunden[i][j]
			}
		}
	}
	ein, gesp, cache = make([]float64, 14), make([]float64, 14), make([]float64, 14)
	sperr, cq := make([]float64, 14), make([]float64, 14)
	for k, z := range summe {
		ein[k], gesp[k], cache[k] = float64(z[0]), float64(z[1]), float64(z[2])
		a, ok := dnsfilter.Summen{Eingang: z[0], Gesperrt: z[1], Cache: z[2]}.Sperrquote()
		sperr[k] = quoteOderLuecke(a, ok)
		c, ok := dnsfilter.Summen{Eingang: z[0], Gesperrt: z[1], Cache: z[2]}.Cachequote()
		cq[k] = quoteOderLuecke(c, ok)
	}
	t.Linien = []linie{{Name: "Anfragen", Werte: ein, Gesamt: true}, {Name: "gesperrt", Werte: gesp}, {Name: "aus dem Zwischenspeicher", Werte: cache}}
	q.Linien = []linie{{Name: "Sperrquote", Werte: sperr}, {Name: "Cachequote", Werte: cq}}
	return stunden48, t.HTML(), q.HTML()
}

func quoteOderLuecke(v float64, ok bool) float64 {
	if !ok {
		return math.NaN()
	}
	return math.Round(v*1000) / 10
}
