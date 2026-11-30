package metrik

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
)

func TestLesen(t *testing.T) {
	dir := t.TempDir()
	stat := filepath.Join(dir, "stat")
	os.WriteFile(stat, []byte("cpu  100 0 100 700 100 0 0 0 0 0\ncpu0 1 2 3\n"), 0o644)
	c, err := LeseCPU(stat)
	if err != nil || c.Gesamt != 1000 || c.Belegt != 200 {
		t.Fatal(c, err)
	}
	p, ok := Anteil(CPUZeit{200, 1000}, CPUZeit{500, 2000})
	if !ok || p != 300 {
		t.Fatal(p, ok)
	}
	if _, ok := Anteil(CPUZeit{200, 1000}, CPUZeit{200, 1000}); ok {
		t.Fatal("keine Zeit vergangen")
	}
	mem := filepath.Join(dir, "meminfo")
	os.WriteFile(mem, []byte("MemTotal:  4000000 kB\nMemFree: 100 kB\nMemAvailable:  3000000 kB\n"), 0o644)
	if r, err := LeseRAM(mem); err != nil || r != 250 {
		t.Fatal(r, err)
	}
}

func TestSammler(t *testing.T) {
	var s Sammler
	t0 := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	cpu := CPUZeit{}
	var got []Wert
	for i := 0; i <= 24; i++ { // zwei Minuten alle fünf Sekunden
		cpu.Gesamt += 1000
		cpu.Belegt += 250
		if w, ok := s.Stichprobe(t0.Add(time.Duration(i)*5*time.Second), cpu, 400); ok {
			got = append(got, w)
		}
	}
	// Die erste Stichprobe hat keinen Vorgänger: erste Minute 55 s, zweite volle 60 s.
	if len(got) != 2 || got[0].CPU != 250 || got[0].RAM != 400 || got[0].Sekunden != 55 || got[1].Sekunden != 60 {
		t.Fatalf("%+v", got)
	}
	// Nach einer Pause von zehn Minuten zählt nur das Intervall, keine erfundene Zeit.
	if w, ok := s.Stichprobe(t0.Add(12*time.Minute), CPUZeit{cpu.Belegt + 100, cpu.Gesamt + 1000}, 400); !ok || w.Sekunden > 60 {
		t.Fatalf("%+v %v", w, ok)
	}
}

func TestZusammenfassungGewichtetUndLuecken(t *testing.T) {
	ctx := context.Background()
	db, err := betriebdb.Open(filepath.Join(t.TempDir(), "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	if z, _ := Zusammenfassen(ctx, db, now); z.CPU != -1 || z.Messzeit != 0 {
		t.Fatalf("ohne Messung: %+v", z)
	}
	// Zwei Minuten: 60 s mit 100 ‰ und 20 s mit 900 ‰ → gewichtet 300 ‰.
	min := now.Unix()/60 - 5
	for _, w := range []Wert{{min, 100, 500, 60}, {min + 1, 900, 500, 20}} {
		if err := Speichern(ctx, db, w, now); err != nil {
			t.Fatal(err)
		}
	}
	z, err := Zusammenfassen(ctx, db, now)
	if err != nil || z.CPU != 300 || z.RAM != 500 || z.Messzeit != 80*time.Second {
		t.Fatalf("%+v %v", z, err)
	}
	// Seit der ersten Messung sind fünf Minuten vergangen, gemessen 80 s: keine erfundene Abdeckung.
	if z.Zeitraum != 5*time.Minute || z.Luecke != 5*time.Minute-80*time.Second {
		t.Fatalf("Zeitraum %v Lücke %v", z.Zeitraum, z.Luecke)
	}
	// Doppelte Minute, Zukunft, alte Zeit und Wertebereich werden abgewiesen bzw. ignoriert.
	Speichern(ctx, db, Wert{min, 1000, 1000, 60}, now)
	if z2, _ := Zusammenfassen(ctx, db, now); z2.CPU != 300 {
		t.Fatal("Minute überschrieben")
	}
	for _, w := range []Wert{{now.Unix()/60 + 5, 1, 1, 1}, {min - 100, 1, 1, 1}, {min + 2, 1001, 1, 1}, {min + 2, 1, 1, 61}} {
		if Speichern(ctx, db, w, now) == nil {
			t.Fatalf("angenommen: %+v", w)
		}
	}
	// Nach sieben Tagen entfernt.
	later := now.Add(8 * 24 * time.Hour)
	Speichern(ctx, db, Wert{later.Unix() / 60, 10, 10, 60}, later)
	if z3, _ := Zusammenfassen(ctx, db, later); z3.CPU != 10 || z3.Messzeit != time.Minute {
		t.Fatalf("Aufbewahrung: %+v", z3)
	}
}
