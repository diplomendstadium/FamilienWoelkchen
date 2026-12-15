package verwaltung

import (
	"fmt"
	"html/template"
	"math"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/vpn"
)

// verkehrTage ist die Zahl der Kalendertage im Schaubild der VPN-Übersicht.
const verkehrTage = 28

// vpnVerkehr ist das Schaubild „Datenmenge aller Geräte“ der VPN-Übersicht
// (SPEC.md 12.3): heruntergeladene und hochgeladene Datenmenge aller Geräte
// je Kalendertag (Europe/Berlin), heute zuletzt, und die Summen der 28 Tage.
// Grundlage sind nur die WireGuard-Zähler der Geräte; Verkehr des Servers
// selbst (Updates, Speedtests, Mail) ist nicht enthalten.
type vpnVerkehr struct {
	Schaubild        template.HTML
	Runter, Hoch     string
	Gesamt           string
	Seit             string
	Unvollstaendig   bool
	TageMitMessungen int
}

// gbText zeigt eine Datenmenge in Gigabyte (10⁹ Byte) mit zwei Nachkommastellen,
// große Mengen mit einer.
func gbText(b float64) string {
	gb := b / 1e9
	f := "%.2f GB"
	if gb >= 100 {
		f = "%.1f GB"
	}
	return strings.Replace(fmt.Sprintf(f, gb), ".", ",", 1)
}

// einheitFuer wählt für die Achse eine Einheit, in der der höchste Wert
// mindestens 1 ist (rundeAchse arbeitet mit ganzen Schritten).
func einheitFuer(hoechst float64) (teiler float64, name string) {
	switch {
	case hoechst >= 1e9:
		return 1e9, "GB"
	case hoechst >= 1e6:
		return 1e6, "MB"
	}
	return 1e3, "kB"
}

func vpnVerkehrAus(stunden []vpn.Stundenwert, now time.Time) vpnVerkehr {
	heute := now.In(berlin)
	tag0 := time.Date(heute.Year(), heute.Month(), heute.Day(), 0, 0, 0, 0, berlin).AddDate(0, 0, -(verkehrTage - 1))
	index := map[string]int{}
	s := schaubild{Titel: fmt.Sprintf("Datenmenge aller Geräte je Tag, letzte %d Tage", verkehrTage)}
	for k := 0; k < verkehrTage; k++ {
		d := tag0.AddDate(0, 0, k)
		index[d.Format(time.DateOnly)] = k
		x := wochentagKurz[d.Weekday()] + " " + d.Format("02.01.")
		if k == verkehrTage-1 {
			x += " (heute bis jetzt)"
		}
		s.X = append(s.X, x)
		achse := ""
		if (verkehrTage-1-k)%4 == 0 {
			achse = d.Format("02.01.")
		}
		s.XAchse = append(s.XAchse, achse)
	}
	runter, hoch := make([]float64, verkehrTage), make([]float64, verkehrTage)
	gemessen := make([]bool, verkehrTage)
	var summeRunter, summeHoch int64
	erste := int64(-1)
	for _, h := range stunden {
		k, ok := index[time.Unix(h.Stunde*3600, 0).In(berlin).Format(time.DateOnly)]
		if !ok || !h.Messung {
			continue
		}
		if erste < 0 || h.Stunde < erste {
			erste = h.Stunde
		}
		gemessen[k] = true
		// TX: vom Server zum Gerät gesendet = vom Gerät heruntergeladen.
		runter[k] += float64(h.TX)
		hoch[k] += float64(h.RX)
		summeRunter += h.TX
		summeHoch += h.RX
	}
	v := vpnVerkehr{Runter: gbText(float64(summeRunter)), Hoch: gbText(float64(summeHoch)), Gesamt: gbText(float64(summeRunter + summeHoch))}
	hoechst := 0.0
	for k := range runter {
		if gemessen[k] {
			v.TageMitMessungen++
			hoechst = math.Max(hoechst, math.Max(runter[k], hoch[k]))
		}
	}
	if v.TageMitMessungen == 0 {
		return v
	}
	// Tage vor der ersten Messung sind nicht erfasst (etwa nach dem Update
	// auf diese Fassung oder nach der Einrichtung) und bleiben ohne Punkt.
	if erste >= 0 {
		t := time.Unix(erste*3600, 0).In(berlin)
		if t.After(tag0) {
			v.Unvollstaendig = true
			v.Seit = t.Format("02.01.2006")
		}
	}
	teiler, name := einheitFuer(hoechst)
	for k := range runter {
		if !gemessen[k] {
			runter[k], hoch[k] = math.NaN(), math.NaN()
			continue
		}
		runter[k] /= teiler
		hoch[k] /= teiler
	}
	s.Wert = func(x float64) string {
		if x == math.Trunc(x) {
			return fmt.Sprintf("%.0f %s", x, name)
		}
		return strings.Replace(fmt.Sprintf("%.2f %s", x, name), ".", ",", 1)
	}
	s.Linien = []linie{{Name: "heruntergeladen (zu den Geräten)", Werte: runter}, {Name: "hochgeladen (von den Geräten)", Werte: hoch}}
	v.Schaubild = s.HTML()
	return v
}
