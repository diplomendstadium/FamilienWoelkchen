package vpn

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/netip"
	"slices"
	"testing"
	"time"
)

func TestLangsamsteFuenftel(t *testing.T) {
	m := func(mbps ...float64) []SpeedMessung {
		var l []SpeedMessung
		for i, x := range mbps {
			l = append(l, SpeedMessung{Nr: i + 1, Mbps: x, OK: x >= 0})
		}
		for i := range l {
			if l[i].Mbps < 0 {
				l[i].Mbps = 0
			}
		}
		return l
	}
	for _, f := range []struct {
		name string
		l    []SpeedMessung
		want []int
	}{
		{"vier: keine Auswahl", m(10, 20, 30, 40), nil},
		{"fünf: eine", m(90, 12, 80, 70, 60), []int{2}},
		{"neun: eine", m(9, 8, 7, 6, 5, 4, 3, 2, 1), []int{9}},
		{"zehn: zwei", m(10, 20, 30, 40, 50, 60, 70, 80, 90, 5), []int{1, 10}},
		{"alle über 100: keine", m(101, 160, 300, 155, 170), nil},
		{"genau 100 zählt nicht als schneller", m(100, 160, 300, 155, 170), []int{1}},
		{"über 50, aber unter 100: eine", m(51, 60, 300, 55, 70), []int{1}},
		{"gescheitert zählt als 0", m(100, 200, -1, 300, 400), []int{3}},
		{"Gleichstand nach Nummer", m(7, 7, 7, 7, 7), []int{1}},
	} {
		if got := langsamsteFuenftel(f.l); !slices.Equal(got, f.want) {
			t.Errorf("%s: %v statt %v", f.name, got, f.want)
		}
	}
}

// TestAnbieterSpeedtest prüft Zeitplan, Auswahl, Zuweisung, Anzeige und
// Speicherung der Speedtests (SPEC.md 12.5) mit fester Uhr.
func TestAnbieterSpeedtest(t *testing.T) {
	d, fs, _, _ := anbieterDienst(t)
	ctx := context.Background()
	now := d.S.Now()
	d.S.Now = func() time.Time { return now }
	var wahl []int
	d.Zufall = func(n int) int {
		if len(wahl) == 0 {
			return 0
		}
		x := wahl[0]
		wahl = wahl[1:]
		return x % n
	}
	// frisch setzt alle Handshakes auf jetzt; der Abgleich liest sie.
	frisch := func() {
		for nr := 1; nr <= MaxAnbieter; nr++ {
			fs.anbHandshake[nr] = now.Unix()
		}
		d.Abgleichen(ctx)
	}
	mbps := map[int]float64{1: 100, 2: 10, 3: 80, 4: 90, 5: 70, 6: 60}
	var gemessen []int
	d.Speedtest = func(_ context.Context, quelle, dns netip.Addr) (float64, error) {
		for nr := 1; nr <= MaxAnbieter; nr++ {
			if quelle == Hilfe4(nr) {
				if dns != netip.MustParseAddr("172.16.0.1") {
					t.Errorf("Auflösung nicht über den DNS-Server des Anbieters: %v", dns)
				}
				gemessen = append(gemessen, nr)
				if mbps[nr] < 0 {
					return 0, errors.New("abgebrochen")
				}
				return mbps[nr], nil
			}
		}
		t.Fatalf("unbekannte Quelle %v", quelle)
		return 0, nil
	}
	frisch()
	for i := range 4 {
		speichern(t, d, endpunktText(t, 3000+i))
	}
	d.Abgleichen(ctx)
	d.speedPlanen()
	if d.speedNaechste != now.Add(SpeedtestPauseMin) {
		t.Fatalf("Pause %v", d.speedNaechste.Sub(now))
	}
	// Vor Ablauf der Pause misst niemand.
	d.SpeedtestRunde(ctx)
	if len(gemessen) != 0 {
		t.Fatal("Messung vor Ablauf der Pause")
	}
	// Nur vier gesunde Verbindungen: keine Messung, später erneut schauen.
	now = now.Add(SpeedtestPauseMin)
	frisch()
	wahl = []int{int((SpeedtestPauseMax - SpeedtestPauseMin) / time.Second)}
	d.SpeedtestRunde(ctx)
	if len(gemessen) != 0 || d.speedNaechste != now.Add(SpeedtestPauseMax) {
		t.Fatalf("gemessen %v, nächste in %v", gemessen, d.speedNaechste.Sub(now))
	}
	// Mit sechs Verbindungen: ein Gerät bekommt vorher Verbindung 2.
	for i := 4; i < 6; i++ {
		speichern(t, d, endpunktText(t, 3000+i))
	}
	d.Abgleichen(ctx)
	pub := neuerPub(t)
	wahl = []int{1}
	r, a := rufe(t, d, "anlegen", map[string]any{"name": "Laptop", "public_key": pub, "ablauf": 0, "modus": ModusAnbieter})
	if !r.OK {
		t.Fatal(r.Meldung)
	}
	id := a["geraet"].(map[string]any)["id"].(string)
	if d.anbZuw[id].nr != 2 {
		t.Fatalf("Zuweisung %d", d.anbZuw[id].nr)
	}
	if u := d.speedUebersicht(); !u.Aktiv || u.Gemiedene != 0 {
		t.Fatalf("%+v", u)
	}
	now = now.Add(SpeedtestPauseMax)
	frisch()
	wahl = []int{0}
	d.SpeedtestRunde(ctx)
	if !slices.Equal(gemessen, []int{1, 2, 3, 4, 5, 6}) || !slices.Equal(d.speed.Langsam, []int{2}) {
		t.Fatalf("gemessen %v, gemieden %v", gemessen, d.speed.Langsam)
	}
	// Das Gerät überträgt gerade: Es bleibt auf der langsamen Verbindung.
	aktiv := func(bytes uint64) {
		p := fs.peers[pub]
		p.Handshake, p.RX = now.Unix(), p.RX+bytes
		fs.peers[pub] = p
	}
	aktiv(1 << 20)
	fs.getrennt = nil
	d.Abgleichen(ctx)
	if d.anbZuw[id].nr != 2 || len(fs.getrennt) != 0 {
		t.Fatalf("Wechsel trotz Verkehr: %d", d.anbZuw[id].nr)
	}
	// Neue Zuweisungen meiden Verbindung 2 (Kandidaten 1, 3, 4, 5, 6).
	pub2 := neuerPub(t)
	wahl = []int{1}
	r, a = rufe(t, d, "anlegen", map[string]any{"name": "Tablet", "public_key": pub2, "ablauf": 0, "modus": ModusAnbieter})
	if !r.OK {
		t.Fatal(r.Meldung)
	}
	if id2 := a["geraet"].(map[string]any)["id"].(string); d.anbZuw[id2].nr != 3 {
		t.Fatalf("neue Zuweisung %d", d.anbZuw[id2].nr)
	}
	// Ruht das Gerät fünf Minuten, wechselt es zu einer schnelleren.
	for range 6 {
		now = now.Add(time.Minute)
		frisch()
		aktiv(100)
		wahl = []int{0}
		d.Abgleichen(ctx)
		if d.anbZuw[id].nr != 2 {
			break
		}
	}
	if n := d.anbZuw[id].nr; n == 2 || n == 0 {
		t.Fatalf("kein Wechsel im Ruhezustand: %d", n)
	}
	// Anzeige: Mittelwert der gelungenen Messungen, gescheiterte getrennt.
	mbps[2] = -1
	now = now.Add(SpeedtestPauseMax)
	frisch()
	d.SpeedtestRunde(ctx)
	l := d.anbieterAnsichten()
	if l[0].Speed.Mittel7 != 100 || l[0].Speed.Messungen7 != 2 || l[1].Speed.Mittel7 != 10 || l[1].Speed.Messungen7 != 1 ||
		l[1].Speed.Fehlgeschlagen != 1 || l[1].Speed.LetzteOK || !l[1].Speed.Gemieden || l[0].Speed.Gemieden {
		t.Fatalf("%+v %+v", l[0].Speed, l[1].Speed)
	}
	// Alle über 100 Mbit/s: keine gemieden.
	for nr := range mbps {
		mbps[nr] = float64(100 + nr)
	}
	now = now.Add(SpeedtestPauseMax)
	frisch()
	d.SpeedtestRunde(ctx)
	if len(d.speed.Langsam) != 0 {
		t.Fatalf("gemieden %v", d.speed.Langsam)
	}
	// Die Auswahl übersteht einen Neustart des Dienstes.
	mbps[2] = 5
	now = now.Add(SpeedtestPauseMax)
	frisch()
	d.SpeedtestRunde(ctx)
	d.anbieterLaden(ctx, d.netz6)
	if !slices.Equal(d.speed.Langsam, []int{2}) || len(d.speed.Messungen) != 24 {
		t.Fatalf("nach Neustart: %v, %d Messungen", d.speed.Langsam, len(d.speed.Messungen))
	}
	// Nach sieben Tagen sind die Messungen weg.
	now = now.Add(SpeedtestAufbewahren + time.Hour)
	frisch()
	d.Abgleichen(ctx)
	gemessen = nil
	d.SpeedtestRunde(ctx)
	if len(d.speed.Messungen) != 6 {
		t.Fatalf("%d Messungen nach sieben Tagen", len(d.speed.Messungen))
	}
	// Ersetzen vergisst die Messungen der Verbindung.
	r, _ = rufe(t, d, "anbieter.speichern", map[string]any{"konfig": endpunktText(t, 3100), "nr": 2, "name": "Ersatz"})
	if !r.OK {
		t.Fatal(r.Meldung)
	}
	for _, m := range d.speed.Messungen {
		if m.Nr == 2 {
			t.Fatal("Messung der ersetzten Verbindung geblieben")
		}
	}
	if slices.Contains(d.speed.Langsam, 2) {
		t.Fatal("ersetzte Verbindung bleibt gemieden")
	}
	// Mit vier gesunden Verbindungen wird nichts mehr gemieden.
	d.speed.Langsam = []int{1}
	now = d.speedNaechste
	frisch()
	fs.anbHandshake[5], fs.anbHandshake[6] = 1, 1
	d.Abgleichen(ctx)
	gemessen = nil
	d.SpeedtestRunde(ctx)
	if len(gemessen) != 0 || len(d.speed.Langsam) != 0 {
		t.Fatalf("gemessen %v, gemieden %v", gemessen, d.speed.Langsam)
	}
}

// Namen der Verbindungen (SPEC.md 12.5): beim Hinterlegen, beim Ersetzen
// und einzeln änderbar; frei wählbar wie Gerätenamen, aber freiwillig.
func TestAnbieterName(t *testing.T) {
	d, _, _, _ := anbieterDienst(t)
	r, _ := rufe(t, d, "anbieter.speichern", map[string]any{"konfig": endpunktText(t, 4000), "name": "  Mullvad Frankfurt  "})
	l := ansichten(t, r)
	if len(l) != 1 || l[0].Name != "Mullvad Frankfurt" {
		t.Fatalf("%+v", l)
	}
	if r, _ := rufe(t, d, "anbieter.speichern", map[string]any{"konfig": endpunktText(t, 4001), "name": "<b>x</b>"}); r.OK {
		t.Fatal("ungültiger Name angenommen")
	}
	if r, _ := rufe(t, d, "anbieter.benennen", map[string]any{"nr": 1, "name": "IVPN (Berlin)"}); !r.OK {
		t.Fatal(r.Meldung)
	}
	if r, _ := rufe(t, d, "anbieter.benennen", map[string]any{"nr": 7, "name": "x"}); r.OK {
		t.Fatal("unbekannte Verbindung benannt")
	}
	l2, err := d.S.AnbieterLesen(context.Background())
	if err != nil || len(l2) != 1 || l2[0].Name != "IVPN (Berlin)" {
		t.Fatalf("%+v %v", l2, err)
	}
	if r, _ := rufe(t, d, "anbieter.benennen", map[string]any{"nr": 1, "name": ""}); !r.OK || d.anb[1].v.Name != "" {
		t.Fatal("Name nicht entfernbar")
	}
}

// stueckLeser liefert feste Stücke und stellt die Uhr je Stück weiter.
type stueckLeser struct {
	stuecke int
	groesse int
	uhr     *time.Time
	schritt time.Duration
}

func (s *stueckLeser) Read(p []byte) (int, error) {
	if s.stuecke == 0 {
		return 0, io.EOF
	}
	s.stuecke--
	*s.uhr = s.uhr.Add(s.schritt)
	return copy(p, bytes.Repeat([]byte{1}, min(s.groesse, len(p)))), nil
}

func TestLesenMessen(t *testing.T) {
	uhr := time.Unix(0, 0)
	jetzt := func() time.Time { return uhr }
	// 401 Stücke à 64 KiB, je 10 ms: nach dem ersten Stück 400 × 64 KiB in 4 s.
	m, err := lesenMessen(context.Background(), &stueckLeser{stuecke: 401, groesse: 64 << 10, uhr: &uhr, schritt: 10 * time.Millisecond}, jetzt)
	want := float64(400*(64<<10)) * 8 / 4 / 1e6
	if err != nil || m < want*0.999 || m > want*1.001 {
		t.Fatalf("%v %v statt %v", m, err, want)
	}
	// Langsame Leitung: Abbruch nach SpeedtestDauer.
	uhr = time.Unix(0, 0)
	l := &stueckLeser{stuecke: 1000, groesse: 64 << 10, uhr: &uhr, schritt: 500 * time.Millisecond}
	if _, err := lesenMessen(context.Background(), l, jetzt); err != nil || l.stuecke != 1000-21 {
		t.Fatalf("%v, %d Stücke übrig", err, l.stuecke)
	}
	// Zu wenig Daten: keine Messung.
	uhr = time.Unix(0, 0)
	if _, err := lesenMessen(context.Background(), &stueckLeser{stuecke: 3, groesse: 1000, uhr: &uhr, schritt: time.Millisecond}, jetzt); err == nil {
		t.Fatal("Messung aus 2 KB")
	}
}

// Im Labor ersetzt eine feste Pause die zufällige (SPEC.md 22.4).
func TestSpeedtestPauseLabor(t *testing.T) {
	jetzt := time.Unix(1_800_000_000, 0)
	d := &Dienst{S: &Store{Now: func() time.Time { return jetzt }}, SpeedtestPause: time.Minute}
	d.speedPlanen()
	if !d.speedNaechste.Equal(jetzt.Add(time.Minute)) {
		t.Fatal(d.speedNaechste)
	}
}
