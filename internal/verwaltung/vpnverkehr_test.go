package verwaltung

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/vpn"
)

// stundenAb erzeugt 720 Stundenwerte bis now; f liefert RX und TX je Stunde
// (negativ: keine Messung).
func stundenBis(now time.Time, f func(t time.Time) (int64, int64)) []vpn.Stundenwert {
	h := vpn.Stunde(now)
	var out []vpn.Stundenwert
	for i := h - vpn.StundenGesamt + 1; i <= h; i++ {
		rx, tx := f(time.Unix(i*3600, 0))
		w := vpn.Stundenwert{Stunde: i}
		if rx >= 0 {
			w.RX, w.TX, w.Messung = rx, tx, true
		}
		out = append(out, w)
	}
	return out
}

func TestVPNVerkehrTage(t *testing.T) {
	// Über den Wechsel zur Winterzeit (25.10.2026): 28 Kalendertage, der
	// Tag mit 25 Stunden zählt ganz, heute zuletzt.
	now := time.Date(2026, 11, 5, 14, 30, 0, 0, berlin)
	tag0 := time.Date(2026, 10, 9, 0, 0, 0, 0, berlin)
	v := vpnVerkehrAus(stundenBis(now, func(t time.Time) (int64, int64) { return 1e6, 3e6 }), now)
	if v.TageMitMessungen != 28 || v.Unvollstaendig {
		t.Fatalf("%+v", v)
	}
	stunden := int64(now.Sub(tag0).Hours())
	if want := gbText(float64(3e6 * stunden)); v.Runter != want {
		t.Errorf("heruntergeladen %s, erwartet %s", v.Runter, want)
	}
	if want := gbText(float64(1e6 * stunden)); v.Hoch != want {
		t.Errorf("hochgeladen %s, erwartet %s", v.Hoch, want)
	}
	b := string(v.Schaubild)
	for _, want := range []string{"Fr 09.10.", "So 25.10.", "Do 05.11. (heute bis jetzt)", "heruntergeladen (zu den Geräten)", "75 MB", "72 MB"} {
		if !strings.Contains(b, want) {
			t.Errorf("Schaubild ohne %q", want)
		}
	}
	if strings.Contains(b, "Do 08.10.") {
		t.Error("Tag vor dem Zeitraum im Schaubild")
	}
}

func TestVPNVerkehrErstNachUpdate(t *testing.T) {
	// Nach dem Update auf diese Fassung gibt es nur 14 Tage Gesamtsummen.
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, berlin)
	ab := now.Add(-336 * time.Hour)
	v := vpnVerkehrAus(stundenBis(now, func(t time.Time) (int64, int64) {
		if t.Before(ab) {
			return -1, -1
		}
		return 2e9, 5e9
	}), now)
	if !v.Unvollstaendig || v.Seit != "01.12.2026" || v.TageMitMessungen != 15 {
		t.Fatalf("%+v", v)
	}
	if !strings.Contains(string(v.Schaubild), "GB") {
		t.Error("Einheit GB fehlt")
	}
	// Ohne jede Messung kein Schaubild, aber Summen 0.
	leer := vpnVerkehrAus(stundenBis(now, func(time.Time) (int64, int64) { return -1, -1 }), now)
	if leer.Schaubild != "" || leer.Runter != "0,00 GB" {
		t.Fatalf("%+v", leer)
	}
}

func TestMixerSortierung(t *testing.T) {
	k := func(nr int, mittel float64, n int) anbieterKarte {
		var a anbieterKarte
		a.A.Nr, a.A.Speed.Mittel7, a.A.Speed.Messungen7 = nr, mittel, n
		return a
	}
	l := []anbieterKarte{k(1, 80, 3), k(2, 0, 0), k(3, 250, 5), k(4, 80, 1), k(5, 0, 0), k(6, 120, 2)}
	sortiereNachTempo(l)
	var got []int
	for _, x := range l {
		got = append(got, x.A.Nr)
	}
	if want := []int{3, 6, 1, 4, 2, 5}; !slices.Equal(got, want) {
		t.Fatalf("%v statt %v", got, want)
	}
}
