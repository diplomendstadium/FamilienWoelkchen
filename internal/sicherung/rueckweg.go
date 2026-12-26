package sicherung

// Rückweg einer Wiederherstellung (SPEC.md 17.5): Vor der ersten Änderung
// sichert jede Komponente ihren Livestand. Scheitert eine Komponente oder bricht
// der Befehl ab, kommen alle schon begonnenen auf ihren Stand davor zurück; es
// bleibt kein Mischbestand (Audit v2.3, H-3).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

const (
	// RueckwegDir hält den Livestand während einer Wiederherstellung (root, 0700).
	RueckwegDir = "/var/lib/familienwoelkchen/wiederherstellung"
	// RueckwegSperre hält der laufende Befehl; frei bedeutet: abgebrochen.
	RueckwegSperre = "/run/lock/familienwoelkchen-restore.lock"
	// maxRuecknahmen begrenzt die Versuche nach einem Abbruch. Nach einem
	// Neustart sind Datenbankdienste vielleicht noch nicht bereit.
	maxRuecknahmen = 5
)

// ErrRuecknahmeOffen: Auch die Rücknahme gelang nicht vollständig.
var ErrRuecknahmeOffen = errors.New("Rücknahme unvollständig")

// Rueckweg ist die Rücknahme einer Komponente. Alle Schritte sind wiederholbar.
type Rueckweg interface {
	// RueckwegAnlegen hält die Dienste der Komponente an und sichert ihren
	// Livestand nach dir. Er ändert keine Daten.
	RueckwegAnlegen(ctx context.Context, dir string) error
	// Zuruecknehmen stellt den Livestand aus dir wieder her.
	Zuruecknehmen(ctx context.Context, dir string) error
	// Freigeben startet die Dienste der Komponente.
	Freigeben(ctx context.Context) error
	// RueckwegEntfernen löscht zurückgehaltene Daten außerhalb von dir.
	RueckwegEntfernen() error
}

type rueckwegStand struct {
	Phase       string               `json:"phase"` // laeuft, fertig, offen
	Versuche    int                  `json:"versuche,omitempty"`
	Komponenten []rueckwegKomponente `json:"komponenten"`
}

type rueckwegKomponente struct {
	Name     string `json:"name"`
	Begonnen bool   `json:"begonnen"` // Livestand gesichert, Austausch begonnen
}

// Wiederherstellung führt den Austausch mehrerer Komponenten als Ganzes aus.
type Wiederherstellung struct {
	Dir     string
	Adapter map[string]Adapter
}

func (w Wiederherstellung) rueckweg(name string) (Rueckweg, error) {
	r, ok := w.Adapter[name].(Rueckweg)
	if !ok {
		return nil, fmt.Errorf("Komponente %q hat keinen Rückweg", name)
	}
	return r, nil
}

func (w Wiederherstellung) schreiben(s rueckwegStand) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	_, err = sysx.WriteFileAtomic(filepath.Join(w.Dir, "stand.json"), b, 0o600, os.Geteuid(), os.Getegid())
	return err
}

func (w Wiederherstellung) lesen() (s rueckwegStand, ok bool) {
	b, err := os.ReadFile(filepath.Join(w.Dir, "stand.json"))
	return s, err == nil && json.Unmarshal(b, &s) == nil
}

// aufPlatte wartet, bis alles Geschriebene auf der Platte liegt.
var aufPlatte = syscall.Sync

// Ausfuehren sichert den Livestand aller Komponenten und ersetzt sie dann
// nacheinander mit ersetzen. Bei einem Fehler nimmt es alles zurück; umfasst der
// Fehler ErrRuecknahmeOffen, gelang das nicht vollständig.
func (w Wiederherstellung) Ausfuehren(ctx context.Context, namen []string, ersetzen func(name string) error) error {
	if s, ok := w.lesen(); ok && s.Phase != "fertig" {
		return errors.New("eine frühere Wiederherstellung ist noch nicht zurückgenommen")
	}
	if err := os.RemoveAll(w.Dir); err != nil {
		return err
	}
	if err := os.MkdirAll(w.Dir, 0o700); err != nil {
		return err
	}
	s := rueckwegStand{Phase: "laeuft"}
	for _, n := range namen {
		if _, err := w.rueckweg(n); err != nil {
			return err
		}
		s.Komponenten = append(s.Komponenten, rueckwegKomponente{Name: n})
	}
	if err := w.schreiben(s); err != nil {
		return err
	}
	lauf := func() error {
		for _, n := range namen {
			r, _ := w.rueckweg(n)
			d := filepath.Join(w.Dir, n)
			if err := os.Mkdir(d, 0o700); err != nil {
				return err
			}
			if err := r.RueckwegAnlegen(ctx, d); err != nil {
				return fmt.Errorf("Livestand von %s nicht gesichert: %w", n, err)
			}
			if f, err := PlatzFrei(w.Dir); err != nil || f < PlatzReserve {
				return ErrPlatz
			}
		}
		aufPlatte()
		for i, n := range namen {
			if err := ctx.Err(); err != nil {
				return err
			}
			s.Komponenten[i].Begonnen = true
			if err := w.schreiben(s); err != nil {
				return err
			}
			if err := ersetzen(n); err != nil {
				return fmt.Errorf("Komponente %s: %w", n, err)
			}
		}
		// Danach verschwindet der bisherige Stand: Vorher muss der neue ganz auf
		// der Platte liegen, sonst kostete ein Stromausfall beide.
		aufPlatte()
		s.Phase = "fertig"
		return w.schreiben(s)
	}
	if err := lauf(); err != nil {
		s.Phase = "laeuft"
		if rerr := w.zurueck(context.WithoutCancel(ctx), s); rerr != nil {
			return errors.Join(err, ErrRuecknahmeOffen, rerr)
		}
		return err
	}
	return w.abschliessen(s)
}

// zurueck nimmt begonnene Komponenten in umgekehrter Reihenfolge zurück und
// startet die Dienste aller.
func (w Wiederherstellung) zurueck(ctx context.Context, s rueckwegStand) error {
	var fehler []error
	for i := len(s.Komponenten) - 1; i >= 0; i-- {
		k := s.Komponenten[i]
		r, err := w.rueckweg(k.Name)
		if err != nil {
			fehler = append(fehler, err)
			continue
		}
		if k.Begonnen {
			if err := r.Zuruecknehmen(ctx, filepath.Join(w.Dir, k.Name)); err != nil {
				fehler = append(fehler, fmt.Errorf("%s: %w", k.Name, err))
				continue
			}
		}
		if err := r.Freigeben(ctx); err != nil {
			fehler = append(fehler, fmt.Errorf("%s: %w", k.Name, err))
		}
	}
	if err := errors.Join(fehler...); err != nil {
		return err
	}
	return os.RemoveAll(w.Dir)
}

func (w Wiederherstellung) abschliessen(s rueckwegStand) error {
	var fehler []error
	for _, k := range s.Komponenten {
		if r, err := w.rueckweg(k.Name); err == nil {
			fehler = append(fehler, r.RueckwegEntfernen())
		}
	}
	if err := errors.Join(fehler...); err != nil {
		return err
	}
	return os.RemoveAll(w.Dir)
}

// Fortsetzen beendet eine Wiederherstellung, deren Befehl ohne Abschluss
// endete. war meldet, dass sie zurückgenommen wurde oder werden sollte; der
// Aufrufer hält RueckwegSperre.
func (w Wiederherstellung) Fortsetzen(ctx context.Context) (war bool, err error) {
	s, ok := w.lesen()
	if !ok || s.Phase == "offen" {
		return false, nil
	}
	if s.Phase == "fertig" {
		return false, w.abschliessen(s)
	}
	s.Versuche++
	if err := w.schreiben(s); err != nil {
		return true, err
	}
	if err := w.zurueck(ctx, s); err != nil {
		if s.Versuche >= maxRuecknahmen {
			s.Phase = "offen"
			err = errors.Join(err, ErrRuecknahmeOffen, w.schreiben(s))
		}
		return true, err
	}
	return true, nil
}

// --- Dateien als Livestand ---------------------------------------------------

type dateiStand struct {
	Pfad     string      `json:"pfad"`
	Da       bool        `json:"da"`
	Besitzer [2]int      `json:"besitzer"`
	Modus    os.FileMode `json:"modus"`
}

// MitJournal nennt eine SQLite-Datenbank samt Begleitdateien.
func MitJournal(db string) []string {
	return []string{db, db + "-wal", db + "-shm", db + "-journal"}
}

// DateienSichern kopiert Dateien samt Besitzer und Rechten nach dir. Eine
// fehlende Datei wird vermerkt und bei der Rücknahme entfernt.
func DateienSichern(dir string, pfade ...string) error {
	var l []dateiStand
	for i, p := range pfade {
		f, err := sysx.DateiOeffnen(p)
		if errors.Is(err, os.ErrNotExist) {
			l = append(l, dateiStand{Pfad: p})
			continue
		}
		if err != nil {
			return err
		}
		err = func() error {
			defer f.Close()
			st, err := f.Stat()
			if err != nil {
				return err
			}
			sys := st.Sys().(*syscall.Stat_t)
			if _, err := sysx.WriteReaderAtomic(filepath.Join(dir, strconv.Itoa(i)), f, 0o600, os.Geteuid(), os.Getegid()); err != nil {
				return err
			}
			l = append(l, dateiStand{Pfad: p, Da: true, Besitzer: [2]int{int(sys.Uid), int(sys.Gid)}, Modus: st.Mode().Perm()})
			return nil
		}()
		if err != nil {
			return err
		}
	}
	b, err := json.Marshal(l)
	if err != nil {
		return err
	}
	_, err = sysx.WriteFileAtomic(filepath.Join(dir, "dateien.json"), b, 0o600, os.Geteuid(), os.Getegid())
	return err
}

// DateienZurueck stellt die Dateien aus DateienSichern wieder her.
func DateienZurueck(dir string) error {
	b, err := os.ReadFile(filepath.Join(dir, "dateien.json"))
	if err != nil {
		return err
	}
	var l []dateiStand
	if err := json.Unmarshal(b, &l); err != nil {
		return err
	}
	var fehler []error
	for i, d := range l {
		if !d.Da {
			if err := os.Remove(d.Pfad); err != nil && !errors.Is(err, os.ErrNotExist) {
				fehler = append(fehler, err)
			}
			continue
		}
		fehler = append(fehler, dateiZurueck(filepath.Join(dir, strconv.Itoa(i)), d))
	}
	return errors.Join(fehler...)
}

func dateiZurueck(quelle string, d dateiStand) error {
	f, err := os.Open(quelle)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = sysx.WriteReaderAtomic(d.Pfad, f, d.Modus, d.Besitzer[0], d.Besitzer[1])
	return err
}

// OrdnerTauschen ersetzt den Ordner live durch neu und behält den bisherigen als
// live.alt, bis die ganze Wiederherstellung gelungen ist.
func OrdnerTauschen(live, neu string) error {
	if err := os.Rename(live, live+".alt"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Rename(neu, live)
}

// OrdnerVorbereiten entfernt einen übrigen live.alt. Fehlt live, ist live.alt
// vielleicht der einzige Bestand: dann Fehler.
func OrdnerVorbereiten(live string) error {
	if _, err := os.Lstat(live); err != nil {
		return err
	}
	return os.RemoveAll(live + ".alt")
}

// OrdnerZurueck nimmt OrdnerTauschen zurück. Ohne live.alt hat der Tausch noch
// nicht begonnen.
func OrdnerZurueck(live string) error {
	if _, err := os.Lstat(live + ".alt"); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	if err := os.RemoveAll(live); err != nil {
		return err
	}
	return os.Rename(live+".alt", live)
}
