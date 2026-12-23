package sicherung

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
)

// ordnerAdapter ist eine Komponente aus Datenbankdatei und Ordner.
type ordnerAdapter struct {
	Adapter
	dir            string
	log            *[]string
	fehlerAnlegen  error
	fehlerZurueck  *error
	panikErsetzung bool
}

func (a ordnerAdapter) db() string   { return filepath.Join(a.dir, "x.db") }
func (a ordnerAdapter) live() string { return filepath.Join(a.dir, "live") }

func (a ordnerAdapter) RueckwegAnlegen(_ context.Context, dir string) error {
	*a.log = append(*a.log, "stop")
	if a.fehlerAnlegen != nil {
		return a.fehlerAnlegen
	}
	if err := OrdnerVorbereiten(a.live()); err != nil {
		return err
	}
	return DateienSichern(dir, MitJournal(a.db())...)
}

func (a ordnerAdapter) Zuruecknehmen(_ context.Context, dir string) error {
	if a.fehlerZurueck != nil && *a.fehlerZurueck != nil {
		return *a.fehlerZurueck
	}
	return errors.Join(DateienZurueck(dir), OrdnerZurueck(a.live()))
}
func (a ordnerAdapter) Freigeben(context.Context) error { *a.log = append(*a.log, "start"); return nil }
func (a ordnerAdapter) RueckwegEntfernen() error        { return os.RemoveAll(a.live() + ".alt") }

func (a ordnerAdapter) ersetzen(t *testing.T) error {
	neu := filepath.Join(a.dir, "neu")
	os.Mkdir(neu, 0o700)
	os.WriteFile(filepath.Join(neu, "f"), []byte("neu"), 0o600)
	os.WriteFile(a.db(), []byte("neu"), 0o600)
	os.WriteFile(a.db()+"-wal", []byte("neu"), 0o600)
	if a.panikErsetzung { // Absturz zwischen den beiden Umbenennungen
		os.Rename(a.live(), a.live()+".alt")
		panic("Absturz")
	}
	return OrdnerTauschen(a.live(), neu)
}

func (a ordnerAdapter) stand() string {
	d, _ := os.ReadFile(a.db())
	f, _ := os.ReadFile(filepath.Join(a.live(), "f"))
	_, wal := os.Stat(a.db() + "-wal")
	_, alt := os.Stat(a.live() + ".alt")
	s := string(d) + " " + string(f)
	if wal == nil {
		s += " wal"
	}
	if alt == nil {
		s += " alt"
	}
	return s
}

func neuerOrdner(t *testing.T) ordnerAdapter {
	a := ordnerAdapter{dir: t.TempDir(), log: new([]string)}
	os.Mkdir(a.live(), 0o700)
	os.WriteFile(filepath.Join(a.live(), "f"), []byte("alt"), 0o600)
	os.WriteFile(a.db(), []byte("alt"), 0o640)
	return a
}

func TestWiederherstellungGanzOderGarNicht(t *testing.T) {
	ctx := context.Background()
	a, b, c := neuerOrdner(t), neuerOrdner(t), neuerOrdner(t)
	ad := map[string]Adapter{"a": a, "b": b, "c": c}
	w := Wiederherstellung{Dir: filepath.Join(t.TempDir(), "rueckweg"), Adapter: ad}
	kaputt := errors.New("Härtung gescheitert")
	// Die zweite Komponente scheitert nach dem Austausch: alle zurück.
	err := w.Ausfuehren(ctx, []string{"a", "b", "c"}, func(n string) error {
		ad[n].(ordnerAdapter).ersetzen(t)
		if n == "b" {
			return kaputt
		}
		return nil
	})
	if !errors.Is(err, kaputt) || errors.Is(err, ErrRuecknahmeOffen) {
		t.Fatal(err)
	}
	for n, x := range map[string]ordnerAdapter{"a": a, "b": b, "c": c} {
		if x.stand() != "alt alt" {
			t.Errorf("%s: %s", n, x.stand())
		}
		if !slices.Equal(*x.log, []string{"stop", "start"}) {
			t.Errorf("%s: Dienste %v", n, *x.log)
		}
	}
	if st, _ := os.Stat(a.db()); st.Mode().Perm() != 0o640 {
		t.Errorf("Rechte %v", st.Mode())
	}
	if _, err := os.Stat(w.Dir); err == nil {
		t.Error("Livestand übrig")
	}
	// Erfolg: neuer Stand, kein Rest.
	if err := w.Ausfuehren(ctx, []string{"a", "b"}, func(n string) error { return ad[n].(ordnerAdapter).ersetzen(t) }); err != nil {
		t.Fatal(err)
	}
	if a.stand() != "neu neu wal" || c.stand() != "alt alt" {
		t.Error(a.stand(), c.stand())
	}
	if _, err := os.Stat(w.Dir); err == nil {
		t.Error("Livestand übrig")
	}
}

func TestWiederherstellungVorDemAustausch(t *testing.T) {
	a, b := neuerOrdner(t), neuerOrdner(t)
	b.fehlerAnlegen = errors.New("kein Dump")
	w := Wiederherstellung{Dir: filepath.Join(t.TempDir(), "r"), Adapter: map[string]Adapter{"a": a, "b": b}}
	if err := w.Ausfuehren(context.Background(), []string{"a", "b"}, func(string) error { t.Error("trotzdem ersetzt"); return nil }); err == nil {
		t.Fatal("Fehler verschwiegen")
	}
	if a.stand() != "alt alt" || (*a.log)[len(*a.log)-1] != "start" || (*b.log)[len(*b.log)-1] != "start" {
		t.Error(a.stand(), *a.log, *b.log)
	}
	// Eine Komponente ohne Rückweg wird gar nicht erst begonnen.
	w.Adapter["c"] = baumAdapter{}
	if err := w.Ausfuehren(context.Background(), []string{"a", "c"}, func(string) error { t.Error("ersetzt"); return nil }); err == nil {
		t.Fatal("ohne Rückweg begonnen")
	}
}

func TestWiederherstellungNachAbsturz(t *testing.T) {
	ctx := context.Background()
	a, b := neuerOrdner(t), neuerOrdner(t)
	b.panikErsetzung = true
	var fehler error
	b.fehlerZurueck = &fehler
	ad := map[string]Adapter{"a": a, "b": b}
	w := Wiederherstellung{Dir: filepath.Join(t.TempDir(), "r"), Adapter: ad}
	if war, err := w.Fortsetzen(ctx); war || err != nil {
		t.Fatal(war, err)
	}
	func() {
		defer func() { recover() }()
		w.Ausfuehren(ctx, []string{"a", "b"}, func(n string) error { return ad[n].(ordnerAdapter).ersetzen(t) })
	}()
	if err := w.Ausfuehren(ctx, []string{"a"}, nil); err == nil {
		t.Fatal("neue Wiederherstellung über eine abgebrochene gelegt")
	}
	fehler = errors.New("Datenbankdienst startet noch")
	if war, err := w.Fortsetzen(ctx); !war || err == nil {
		t.Fatal(war, err)
	}
	fehler = nil
	if war, err := w.Fortsetzen(ctx); !war || err != nil {
		t.Fatal(war, err)
	}
	if a.stand() != "alt alt" || b.stand() != "alt alt" {
		t.Error(a.stand(), b.stand())
	}
	// Bleibt die Rücknahme unmöglich, endet sie und behält den Livestand.
	func() {
		defer func() { recover() }()
		w.Ausfuehren(ctx, []string{"a", "b"}, func(n string) error { return ad[n].(ordnerAdapter).ersetzen(t) })
	}()
	fehler = errors.New("Platte defekt")
	for range maxRuecknahmen {
		w.Fortsetzen(ctx)
	}
	if war, _ := w.Fortsetzen(ctx); war {
		t.Error("endlose Rücknahme")
	}
	if _, err := os.Stat(filepath.Join(w.Dir, "b", "dateien.json")); err != nil {
		t.Error("Livestand verworfen")
	}
}

func TestBetriebRueckweg(t *testing.T) {
	ctx := context.Background()
	db, _ := betriebdb.Open(filepath.Join(t.TempDir(), "a.db"))
	defer db.Close()
	setze := func(k, v string) { betriebdb.SetzeEinstellung(ctx, db, k, v, time.Now()) }
	setze("wartung.uhrzeit", "03:00")
	setze("sicherung.empfaenger", "age1x")
	impr := "?"
	b := Betrieb{DB: db, NachImpressum: func(t string) error { impr = t; return nil }}
	dir := t.TempDir()
	if err := b.RueckwegAnlegen(ctx, dir); err != nil {
		t.Fatal(err)
	}
	setze("wartung.uhrzeit", "05:00")
	setze("luecke.aktiv", "aus")
	setze("sicherung.empfaenger", "age1y")
	if err := b.Zuruecknehmen(ctx, dir); err != nil {
		t.Fatal(err)
	}
	e := func(k string) string { return betriebdb.Einstellung(ctx, db, k, "-") }
	if e("wartung.uhrzeit") != "03:00" || e("luecke.aktiv") != "-" || e("sicherung.empfaenger") != "age1y" || impr != "" {
		t.Error(e("wartung.uhrzeit"), e("luecke.aktiv"), e("sicherung.empfaenger"), impr)
	}
}
