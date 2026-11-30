// Package metrik misst CPU und RAM und fasst sie zu Minutenwerten zusammen
// (SPEC.md 16.1, 8.1 „Servermetriken“: sieben Tage, keine Nutzerkennungen).
//
// CPU ist die mittlere Auslastung in Prozent der verfügbaren vCPU-Zeit aus
// /proc/stat, nicht die Loadaverage. RAM ist (MemTotal − MemAvailable) /
// MemTotal. Mittelwerte werden nach tatsächlich vorhandener Messzeit
// gewichtet; Lücken werden ausgewiesen, nie aufgefüllt.
package metrik

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

// Aufbewahrung der Minutenwerte.
const Aufbewahrung = 7 * 24 * time.Hour

// CPUZeit ist ein Zählerstand aus /proc/stat.
type CPUZeit struct{ Belegt, Gesamt uint64 }

// LeseCPU liest die Summenzeile von /proc/stat.
func LeseCPU(path string) (CPUZeit, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return CPUZeit{}, err
	}
	line, _, _ := bytes.Cut(b, []byte{'\n'})
	f := strings.Fields(string(line))
	if len(f) < 5 || f[0] != "cpu" {
		return CPUZeit{}, errors.New("/proc/stat unerwartet")
	}
	var v []uint64
	for _, x := range f[1:] {
		n, err := strconv.ParseUint(x, 10, 64)
		if err != nil {
			return CPUZeit{}, err
		}
		v = append(v, n)
	}
	// user nice system idle iowait irq softirq steal guest guest_nice;
	// guest-Zeiten sind in user/nice bereits enthalten.
	var gesamt uint64
	for i, n := range v {
		if i < 8 {
			gesamt += n
		}
	}
	leer := v[3]
	if len(v) > 4 {
		leer += v[4]
	}
	return CPUZeit{Belegt: gesamt - leer, Gesamt: gesamt}, nil
}

// Anteil berechnet die Auslastung zwischen zwei Zählerständen in Promille.
func Anteil(a, b CPUZeit) (int, bool) {
	if b.Gesamt <= a.Gesamt || b.Belegt < a.Belegt {
		return 0, false
	}
	p := (b.Belegt - a.Belegt) * 1000 / (b.Gesamt - a.Gesamt)
	if p > 1000 {
		p = 1000
	}
	return int(p), true
}

// LeseRAM liefert die RAM-Nutzung in Promille aus /proc/meminfo.
func LeseRAM(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	var total, avail uint64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		n, err := strconv.ParseUint(strings.TrimSuffix(strings.TrimSpace(v), " kB"), 10, 64)
		if err != nil {
			continue
		}
		switch k {
		case "MemTotal":
			total = n
		case "MemAvailable":
			avail = n
		}
	}
	if total == 0 || avail > total {
		return 0, errors.New("/proc/meminfo unerwartet")
	}
	return int((total - avail) * 1000 / total), nil
}

// Minute sammelt Stichproben einer Kalenderminute.
type Minute struct {
	Start          int64 // Unix-Minute (Sekunden / 60)
	cpuSum, ramSum int64
	cpuSec, ramSec int64
	Sekunden       int64
}

// Wert ist ein fertiger Minutenwert.
type Wert struct {
	Minute   int64 `json:"minute"`
	CPU      int   `json:"cpu"`
	RAM      int   `json:"ram"`
	Sekunden int   `json:"sekunden"`
}

// Sammler fasst Stichproben (etwa alle fünf Sekunden) zu Minuten zusammen.
// Jede Stichprobe zählt mit der seit der vorigen vergangenen Zeit, höchstens
// 15 Sekunden; längere Pausen sind Messlücken.
type Sammler struct {
	cur     *Minute
	letzter CPUZeit
	zuletzt time.Time
}

// MaxIntervall begrenzt die einer Stichprobe zugerechnete Zeit.
const MaxIntervall = 15 * time.Second

// Stichprobe verarbeitet einen Messpunkt und liefert eine abgeschlossene
// Minute, sobald eine neue beginnt.
func (s *Sammler) Stichprobe(now time.Time, cpu CPUZeit, ram int) (Wert, bool) {
	var fertig Wert
	var ok bool
	min := now.Unix() / 60
	if s.cur != nil && s.cur.Start != min {
		fertig, ok = s.cur.wert()
		s.cur = nil
	}
	if s.cur == nil {
		s.cur = &Minute{Start: min}
	}
	m := s.cur
	if !s.zuletzt.IsZero() {
		dt := now.Sub(s.zuletzt)
		if dt > MaxIntervall {
			dt = MaxIntervall
		}
		if sec := int64(dt / time.Second); sec > 0 {
			if p, cpuOK := Anteil(s.letzter, cpu); cpuOK {
				m.cpuSum += int64(p) * sec
				m.cpuSec += sec
			}
			m.ramSum += int64(ram) * sec
			m.ramSec += sec
			m.Sekunden += sec
			if m.Sekunden > 60 {
				m.Sekunden = 60
			}
		}
	}
	s.letzter, s.zuletzt = cpu, now
	return fertig, ok
}

func (m *Minute) wert() (Wert, bool) {
	if m.Sekunden <= 0 || m.ramSec <= 0 || m.cpuSec <= 0 {
		return Wert{}, false
	}
	return Wert{Minute: m.Start, CPU: int(m.cpuSum / m.cpuSec), RAM: int(m.ramSum / m.ramSec), Sekunden: int(m.Sekunden)}, true
}

// --- Speicher -------------------------------------------------------------

// Speichern legt einen Minutenwert ab (einmal je Minute) und entfernt Werte
// älter als sieben Tage.
func Speichern(ctx context.Context, db *sql.DB, w Wert, now time.Time) error {
	if w.CPU < 0 || w.CPU > 1000 || w.RAM < 0 || w.RAM > 1000 || w.Sekunden < 1 || w.Sekunden > 60 {
		return errors.New("Messwert außerhalb des Bereichs")
	}
	nowMin := now.Unix() / 60
	if w.Minute > nowMin || w.Minute < nowMin-10 {
		return errors.New("Messzeit außerhalb des Bereichs")
	}
	if _, err := db.ExecContext(ctx, `INSERT OR IGNORE INTO metric_minute (minute, cpu_permille, ram_permille, seconds) VALUES (?, ?, ?, ?)`,
		w.Minute, w.CPU, w.RAM, w.Sekunden); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, `DELETE FROM metric_minute WHERE minute < ?`, (now.Add(-Aufbewahrung).Unix())/60)
	return err
}

// Zusammenfassung ist die gewichtete Siebentagesanzeige (T23).
type Zusammenfassung struct {
	// CPU und RAM in Promille; -1 ohne Messung.
	CPU, RAM int
	// Messzeit ist die tatsächlich gemessene Zeit, Zeitraum die Spanne seit
	// der ersten Messung (höchstens sieben Tage), Luecke deren Differenz.
	Messzeit, Zeitraum, Luecke time.Duration
	Erste, Letzte              time.Time
}

// Zusammenfassen gewichtet die Minutenwerte der letzten sieben Tage nach ihrer Messzeit.
func Zusammenfassen(ctx context.Context, db *sql.DB, now time.Time) (Zusammenfassung, error) {
	z := Zusammenfassung{CPU: -1, RAM: -1}
	von := now.Add(-Aufbewahrung).Unix() / 60
	var cpu, ram, sec, first, last sql.NullInt64
	err := db.QueryRowContext(ctx, `SELECT sum(cpu_permille * seconds), sum(ram_permille * seconds), sum(seconds), min(minute), max(minute)
		FROM metric_minute WHERE minute >= ?`, von).Scan(&cpu, &ram, &sec, &first, &last)
	if err != nil || !sec.Valid || sec.Int64 == 0 {
		return z, err
	}
	z.CPU = int((cpu.Int64 + sec.Int64/2) / sec.Int64)
	z.RAM = int((ram.Int64 + sec.Int64/2) / sec.Int64)
	z.Messzeit = time.Duration(sec.Int64) * time.Second
	z.Erste = time.Unix(first.Int64*60, 0)
	z.Letzte = time.Unix(last.Int64*60+60, 0)
	ende := now
	if ende.Before(z.Letzte) {
		ende = z.Letzte
	}
	z.Zeitraum = ende.Sub(z.Erste)
	if z.Zeitraum > Aufbewahrung {
		z.Zeitraum = Aufbewahrung
	}
	z.Luecke = z.Zeitraum - z.Messzeit
	if z.Luecke < 0 {
		z.Luecke = 0
	}
	return z, nil
}
