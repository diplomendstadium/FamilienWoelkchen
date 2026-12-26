package gps

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung/sicherungtest"
)

// Nach einer Neuinstallation melden sich die Handys mit ihrem alten Passwort,
// laufende Links gelten weiter, Standorte stehen nie im Archiv (v2.9).
func TestSicherungNeuinstallation(t *testing.T) {
	ctx := context.Background()
	jetzt := time.Now()
	uhr := func() time.Time { return jetzt }
	alt := SicherungAdapter{Datenbank: filepath.Join(t.TempDir(), "o.db"), Schluessel: filepath.Join(t.TempDir(), "k"), Now: uhr}
	key := bytes.Repeat([]byte{3}, 32)
	os.WriteFile(alt.Schluessel, key, 0o600)
	s, err := SpeicherOeffnen(alt.Datenbank, key, uhr)
	if err != nil {
		t.Fatal(err)
	}
	g, passwort, err := s.Anlegen(ctx, "Annas Handy")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO punkt (geraet, zeit, lat, lon) VALUES (?, ?, 50.1, 8.6)`, g.ID, jetzt.Unix()); err != nil {
		t.Fatal(err)
	}
	for token, ende := range map[string]time.Duration{"laufend0123456789abcde": time.Hour, "abgelaufen0123456789ab": -time.Hour} {
		if _, err := s.db.Exec(`INSERT INTO freigabe VALUES (?, ?, ?, ?)`, token, g.ID, jetzt.Add(-2*time.Hour).Unix(), jetzt.Add(ende).Unix()); err != nil {
			t.Fatal(err)
		}
	}
	b, privat := sicherungtest.Archiv(t, alt, true, nil)
	s.Schliessen()

	neu := SicherungAdapter{Datenbank: filepath.Join(t.TempDir(), "o.db"), Schluessel: filepath.Join(t.TempDir(), "k"), Now: uhr}
	os.WriteFile(neu.Schluessel, bytes.Repeat([]byte{9}, 32), 0o600)
	if err := sicherungtest.Einspielen(t, b, privat, neu); err != nil {
		t.Fatal(err)
	}
	k, _ := os.ReadFile(neu.Schluessel)
	z, err := SpeicherOeffnen(neu.Datenbank, k, uhr)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Schliessen()
	if id, gesperrt, ok := z.Anmelden(g.Login, passwort); !ok || gesperrt || id != g.ID {
		t.Error("Handy meldet sich nicht mehr an")
	}
	zahl := func(q string) (n int) { z.db.QueryRow(q).Scan(&n); return }
	if zahl(`SELECT count(*) FROM punkt`) != 0 || zahl(`SELECT count(*) FROM freigabe`) != 1 {
		t.Error("Standorte im Archiv oder Links falsch")
	}
}

func TestSicherungLehntFremdesAb(t *testing.T) {
	a := SicherungAdapter{Datenbank: filepath.Join(t.TempDir(), "o.db"), Schluessel: filepath.Join(t.TempDir(), "k")}
	os.WriteFile(a.Schluessel, bytes.Repeat([]byte{3}, 32), 0o600)
	s, err := SpeicherOeffnen(a.Datenbank, bytes.Repeat([]byte{3}, 32), nil)
	if err != nil {
		t.Fatal(err)
	}
	s.Schliessen()
	fremd := filepath.Join(t.TempDir(), "f.db")
	db, _ := sql.Open("sqlite", "file:"+fremd)
	db.Exec(`CREATE TABLE x (a)`)
	db.Close()
	fb, _ := os.ReadFile(fremd)
	for name, f := range map[string]func([]sicherung.Datei) []sicherung.Datei{
		"fremde Datenbank": func(d []sicherung.Datei) []sicherung.Datei { d[0].Daten = fb; return d },
		"ohne Schlüssel":   func(d []sicherung.Datei) []sicherung.Datei { return d[:1] },
		"kurzer Schlüssel": func(d []sicherung.Datei) []sicherung.Datei { d[1].Daten = []byte("00"); return d },
	} {
		b, k := sicherungtest.Archiv(t, a, false, f)
		if _, err := sicherungtest.Lesen(t, b, k, a, true); err == nil {
			t.Errorf("%s angenommen", name)
		}
	}
}

// Scheitert eine andere Komponente, kommen Geräte und Schlüssel zurück.
func TestSicherungRueckweg(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	a := SicherungAdapter{Datenbank: filepath.Join(dir, "o.db"), Schluessel: filepath.Join(dir, "k")}
	os.WriteFile(a.Datenbank, []byte("alt"), 0o600)
	os.WriteFile(a.Schluessel, []byte("altkey"), 0o600)
	weg := t.TempDir()
	if err := a.RueckwegAnlegen(ctx, weg); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(a.Datenbank, []byte("neu"), 0o600)
	os.WriteFile(a.Datenbank+"-wal", []byte("neu"), 0o600)
	os.WriteFile(a.Schluessel, []byte("neukey"), 0o600)
	if a.Zuruecknehmen(ctx, weg) != nil || a.Freigeben(ctx) != nil || a.RueckwegEntfernen() != nil {
		t.Fatal("Rücknahme gescheitert")
	}
	b, _ := os.ReadFile(a.Datenbank)
	k, _ := os.ReadFile(a.Schluessel)
	if _, err := os.Stat(a.Datenbank + "-wal"); string(b) != "alt" || string(k) != "altkey" || err == nil {
		t.Errorf("%q %q, Journal: %v", b, k, err)
	}
}
