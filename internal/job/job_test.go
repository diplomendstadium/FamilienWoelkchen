package job

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
)

func store(t *testing.T) *Store {
	db, err := betriebdb.Open(filepath.Join(t.TempDir(), "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return &Store{DB: db, Now: func() time.Time { return time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC) }}
}

func TestUebergaenge(t *testing.T) {
	for _, c := range []struct {
		von, nach string
		ok        bool
	}{
		{Queued, Preflight, true}, {Preflight, Running, true}, {Running, Verifying, true}, {Verifying, Succeeded, true},
		{Running, CancelRequested, true}, {CancelRequested, Cancelled, true}, {Running, RollingBack, true}, {RollingBack, RolledBack, true},
		{Succeeded, Running, false}, {Failed, Queued, false}, {Queued, Succeeded, false}, {Cancelled, Running, false},
		{Running, Cancelled, false}, {Verifying, CancelRequested, false},
	} {
		if Uebergang(c.von, c.nach) != c.ok {
			t.Errorf("%s → %s", c.von, c.nach)
		}
	}
}

func TestAblaufUndBelegung(t *testing.T) {
	ctx := context.Background()
	s := store(t)
	if _, err := s.Anlegen(ctx, "shell", "admin"); !errors.Is(err, ErrUnbekannt) {
		t.Fatal("unbekannte Art angenommen")
	}
	id, err := s.Anlegen(ctx, "selbsttest", "admin")
	if err != nil {
		t.Fatal(err)
	}
	// Zweiter Start derselben Art liefert den laufenden Auftrag.
	if id2, err := s.Anlegen(ctx, "selbsttest", "root"); !errors.Is(err, ErrBelegt) || id2 != id {
		t.Fatal("Doppelstart", id2, err)
	}
	j, err := s.Naechster(ctx)
	if err != nil || j.ID != id || j.Zustand != Preflight {
		t.Fatal(j, err)
	}
	if _, err := s.Naechster(ctx); !errors.Is(err, ErrNichtDa) {
		t.Fatal("zweimal übernommen")
	}
	s.Setze(ctx, id, Running)
	s.Fortschritt(ctx, id, 2, 500)
	s.Fortschritt(ctx, id, 2, 300) // Fortschritt läuft nie rückwärts
	j, _ = s.Holen(ctx, id)
	if j.Fortschritt != 500 || j.Schritt != 2 {
		t.Fatal(j)
	}
	if err := s.Setze(ctx, id, Queued); !errors.Is(err, ErrUebergang) {
		t.Fatal("Rücksprung erlaubt")
	}
	if err := s.Abschluss(ctx, id, Succeeded, "", `{"ok":true}`); err != nil {
		t.Fatal(err)
	}
	j, _ = s.Holen(ctx, id)
	if j.Zustand != Succeeded || j.Fortschritt != 1000 || j.Beendet == 0 || j.Ergebnis == "" {
		t.Fatal(j)
	}
	// Nach Abschluss ist ein neuer Lauf möglich.
	if _, err := s.Anlegen(ctx, "selbsttest", "admin"); err != nil {
		t.Fatal(err)
	}
}

func TestAbbruchUndVerwaist(t *testing.T) {
	ctx := context.Background()
	s := store(t)
	id, _ := s.Anlegen(ctx, "selbsttest", "admin")
	// Wartender Auftrag endet sofort.
	if err := s.Abbrechen(ctx, id); err != nil {
		t.Fatal(err)
	}
	if j, _ := s.Holen(ctx, id); j.Zustand != Cancelled {
		t.Fatal(j.Zustand)
	}
	id, _ = s.Anlegen(ctx, "selbsttest", "admin")
	s.Naechster(ctx)
	s.Setze(ctx, id, Running)
	// Nicht abbrechbarer Abschnitt.
	s.Checkpoint(ctx, id, "migration", false)
	if err := s.Abbrechen(ctx, id); !errors.Is(err, ErrNichtAbbrechbar) {
		t.Fatal("Abbruch im nicht abbrechbaren Abschnitt")
	}
	s.Checkpoint(ctx, id, "nach-migration", true)
	if err := s.Abbrechen(ctx, id); err != nil || !s.AbbruchGewuenscht(ctx, id) {
		t.Fatal(err)
	}
	// Absturz: der Auftrag gilt beim nächsten Start als verwaist.
	v, err := s.Verwaist(ctx)
	if err != nil || len(v) != 1 || v[0].ID != id || v[0].Checkpoint != "nach-migration" {
		t.Fatal(v, err)
	}
	if err := s.Abschluss(ctx, id, Failed, "JOB_UNTERBROCHEN", ""); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Verwaist(ctx); len(v) != 0 {
		t.Fatal("bleibt verwaist")
	}
}

// Die Wartungsseite nennt Schritt, Schrittzahl, Beginn und letzte Aktivität,
// aber keine Version und keine Details (SPEC.md 18.4).
func TestWartungsseite(t *testing.T) {
	// 13:12:00 UTC = 14:12:00 Uhr in Berlin (Winterzeit).
	j := Job{Art: "wartung", Schritt: WSCheckpoint, Gestartet: 1796649120, Herzschlag: 1796649245,
		Ergebnis: `{"U1":{"Version":"v9.9"}}`, Fehlercode: "GEHEIM"}
	b, err := Wartungsseite(j, false)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, soll := range []string{`<meta http-equiv="refresh" content="10">`, "<strong>Schritt 3 von 7:</strong> Wartungscheckpoint",
		"Begonnen um 14:12:00 Uhr, letzte Aktivität um 14:14:05 Uhr.", "sudo familienwoelkchen update"} {
		if !strings.Contains(s, soll) {
			t.Errorf("ohne %q:\n%s", soll, s)
		}
	}
	if strings.Contains(s, "v9.9") || strings.Contains(s, "GEHEIM") || strings.Contains(s, "<script") || strings.Contains(s, "style") {
		t.Errorf("zu viel auf der Wartungsseite:\n%s", s)
	}
	b, _ = Wartungsseite(j, true)
	if !strings.Contains(string(b), "startet gleich einmal neu") || strings.Contains(string(b), "Schritt 3") {
		t.Errorf("Neustart:\n%s", b)
	}

	alt := WartungsseiteDir
	t.Cleanup(func() { WartungsseiteDir = alt })
	WartungsseiteDir = filepath.Join(t.TempDir(), "w")
	if err := WartungsseiteSchreiben(j, false); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(WartungsseiteDatei())
	if err != nil || fi.Mode().Perm() != 0o644 {
		t.Fatalf("%v %v", fi, err)
	}
	if err := WartungsseiteEntfernen(); err != nil || WartungsseiteEntfernen() != nil {
		t.Fatal("Entfernen")
	}
	if _, err := os.Stat(WartungsseiteDatei()); !os.IsNotExist(err) {
		t.Fatal("Seite noch da")
	}
}

// Wartung und Updates halten Dienste planmäßig an: Während des Laufs und zehn
// Minuten danach gilt das nicht als Ausfall; ein hängender Auftrag ohne
// Herzschlag schaltet die Überwachung nicht dauerhaft ab (SPEC.md 16.4, T52).
func TestDiensteUnterbrochen(t *testing.T) {
	ctx := context.Background()
	s := store(t)
	jetzt := time.Date(2026, 11, 30, 4, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return jetzt }
	pruefe := func(name string, soll bool) {
		t.Helper()
		ist, err := s.DiensteUnterbrochen(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if ist != soll {
			t.Errorf("%s: DiensteUnterbrochen = %v, erwartet %v", name, ist, soll)
		}
	}
	pruefe("ohne Auftrag", false)
	// Ein Selbsttest hält keine Dienste an.
	st, _ := s.Anlegen(ctx, "selbsttest", "zeitplan")
	s.Naechster(ctx)
	pruefe("Selbsttest läuft", false)
	s.Abschluss(ctx, st, Succeeded, "", "")
	id, err := s.Anlegen(ctx, "wartung", "zeitplan")
	if err != nil {
		t.Fatal(err)
	}
	pruefe("Wartung wartet noch", false)
	if _, err := s.Naechster(ctx); err != nil {
		t.Fatal(err)
	}
	pruefe("Wartung in der Vorprüfung", true)
	s.Setze(ctx, id, Running)
	jetzt = jetzt.Add(9 * time.Minute)
	s.Herzschlag(ctx, id)
	jetzt = jetzt.Add(9 * time.Minute)
	pruefe("Herzschlag vor neun Minuten", true)
	jetzt = jetzt.Add(2 * time.Minute)
	pruefe("Herzschlag vor elf Minuten (hängt)", false)
	s.Herzschlag(ctx, id)
	if err := s.Abschluss(ctx, id, Succeeded, "", ""); err != nil {
		t.Fatal(err)
	}
	jetzt = jetzt.Add(9*time.Minute + 59*time.Second)
	pruefe("kurz nach dem Ende", true)
	jetzt = jetzt.Add(2 * time.Second)
	pruefe("zehn Minuten nach dem Ende", false)
	for _, art := range []string{"wartung", "update-sofort", "update-netz", "etherpad-abwahl"} {
		if !Arten[art].DiensteUnterbrochen {
			t.Errorf("%s hält Dienste an, ist aber nicht gekennzeichnet", art)
		}
	}
}

// Jede Jobart braucht einen Namen für JOB_FEHLGESCHLAGEN, sonst fehlt der
// Auftrag in der Meldung.
func TestJobArtenImKatalog(t *testing.T) {
	for k := range Arten {
		if _, ok := ereignis.JobArten[k]; !ok {
			t.Errorf("ereignis.JobArten kennt %q nicht", k)
		}
	}
}

// Nach Absturz oder Stromausfall steht ein Auftrag in irgendeinem laufenden
// Zustand. Er muss sich beenden lassen, sonst blockiert er alle weiteren.
func TestVerwaisteBeenden(t *testing.T) {
	ctx := context.Background()
	for _, nach := range []string{Failed, RolledBack} {
		for _, wege := range [][]string{{Preflight}, {Preflight, Running}, {Preflight, Running, Verifying},
			{Preflight, Running, CancelRequested}, {Preflight, Running, RollingBack}} {
			if nach == RolledBack && len(wege) == 1 {
				continue // vor dem Lauf gibt es nichts zurückzunehmen
			}
			s := store(t)
			id, err := s.Anlegen(ctx, "update-sofort", "root")
			if err != nil {
				t.Fatal(err)
			}
			for _, z := range wege {
				if err := s.Setze(ctx, id, z); err != nil {
					t.Fatal(err)
				}
			}
			if v, err := s.Verwaist(ctx); err != nil || len(v) != 1 {
				t.Fatalf("%v: nicht als verwaist erkannt (%v)", wege, err)
			}
			if err := s.Abschluss(ctx, id, nach, "X", ""); err != nil {
				t.Errorf("%v → %s: %v", wege, nach, err)
			}
			if _, err := s.Anlegen(ctx, "update-sofort", "root"); err != nil {
				t.Errorf("%v → %s: nächster Auftrag blockiert: %v", wege, nach, err)
			}
		}
	}
}

// Ein wartender Auftrag nennt den laufenden davor (Prüfung v2.6, Hinweis zum
// Selbsttest); eigene Dienste halten den Jobausführer nicht auf.
func TestWartetAuf(t *testing.T) {
	ctx, s := context.Background(), store(t)
	jetzt := s.Now()
	s.Now = func() time.Time { return jetzt }
	st, _ := s.Anlegen(ctx, "selbsttest", "root")
	wartet := func() string { j, _ := s.Holen(ctx, st); return s.WartetAuf(ctx, j) }
	if w := wartet(); w != "" {
		t.Errorf("ohne laufenden Auftrag: %q", w)
	}
	k, _ := s.Anlegen(ctx, "gps-karte", "zeitplan")
	s.Setze(ctx, k, Preflight)
	s.Setze(ctx, k, Running)
	s.Herzschlag(ctx, k)
	if w := wartet(); w != "Karte für GPS laden" {
		t.Errorf("%q", w)
	}
	if _, err := s.Laufend(ctx, true); !errors.Is(err, ErrNichtDa) {
		t.Error("kein eigener Dienst läuft", err)
	}
	jetzt = jetzt.Add(HerzschlagFrist + time.Second)
	if w := wartet(); w != "" {
		t.Errorf("Auftrag ohne Lebenszeichen: %q", w)
	}
	s.Abschluss(ctx, k, Failed, "", "")
	r, _ := s.Anlegen(ctx, "restore", "root")
	s.Setze(ctx, r, Preflight)
	s.Setze(ctx, r, Running)
	s.Herzschlag(ctx, r)
	if j, err := s.Laufend(ctx, true); err != nil || j.Art != "restore" || wartet() != "" {
		t.Error(j.Art, err, wartet())
	}
}

// Ein fertiger Auftrag hat sein Ergebnis schon: Das Terminal zeigte sonst
// gelegentlich eine leere Zeile (Laborbefund v2.8).
func TestErgebnisVorEndzustand(t *testing.T) {
	ctx, s := context.Background(), store(t)
	id, _ := s.Anlegen(ctx, "selbsttest", "root")
	s.Setze(ctx, id, Preflight)
	s.Setze(ctx, id, Running)
	if _, err := s.DB.Exec(`CREATE TRIGGER t BEFORE UPDATE OF state ON job WHEN NEW.state = 'succeeded' AND OLD.result IS NOT '{"ok":true}'
		BEGIN SELECT RAISE(ABORT, 'Endzustand ohne Ergebnis'); END`); err != nil {
		t.Fatal(err)
	}
	if err := s.Abschluss(ctx, id, Succeeded, "", `{"ok":true}`); err != nil {
		t.Fatal(err)
	}
	if err := s.Abschluss(ctx, id, Failed, "X", ""); err == nil {
		t.Error("beendeter Auftrag überschrieben")
	}
	if j, _ := s.Holen(ctx, id); j.Ergebnis != `{"ok":true}` || j.Zustand != Succeeded {
		t.Errorf("%+v", j)
	}
}
