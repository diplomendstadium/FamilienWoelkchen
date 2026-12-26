package etherpad

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung/sicherungtest"
)

func testDB(t *testing.T, schema string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "etherpad.db")
	db, err := sql.Open("sqlite", "file:"+p)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(schema); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO store VALUES ('pad:a', '{"head":1}'), ('fw:meta:a', '{"x":1}')`); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSicherungRundweg(t *testing.T) {
	for _, voll := range []bool{false, true} {
		// Größer als die Grenze kleiner Sicherungen: Das Vollbackup kennt keine.
		grenze := int64(0)
		if voll {
			grenze = 1
		}
		a := Adapter{Datenbank: testDB(t, `CREATE TABLE store (key TEXT PRIMARY KEY, value TEXT)`), Arbeit: t.TempDir(), Grenze: grenze}
		b, k := sicherungtest.Archiv(t, a, voll, nil)
		if l, _ := os.ReadDir(a.Arbeit); len(l) != 0 {
			t.Fatal("Arbeitsordner nicht geleert")
		}
		ziel := filepath.Join(t.TempDir(), "neu.db")
		os.WriteFile(ziel+"-wal", []byte("alt"), 0o600)
		if err := sicherungtest.Einspielen(t, b, k, Adapter{Datenbank: ziel, Bereit: t.TempDir()}); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(ziel + "-wal"); err == nil {
			t.Fatal("altes WAL blieb liegen")
		}
		db, _ := sql.Open("sqlite", "file:"+ziel+"?mode=ro")
		var n int
		db.QueryRow(`SELECT count(*) FROM store`).Scan(&n)
		db.Close()
		if n != 2 {
			t.Fatalf("%d Einträge", n)
		}
	}
	a := Adapter{Datenbank: testDB(t, `CREATE TABLE store (key TEXT PRIMARY KEY, value TEXT)`), Arbeit: t.TempDir(), Grenze: 1}
	if _, err := a.Sichern(context.Background()); !errors.Is(err, sicherung.ErrZuGross) {
		t.Fatal(err)
	}
}

func TestSicherungLehntAb(t *testing.T) {
	gut := Adapter{Datenbank: testDB(t, `CREATE TABLE store (key TEXT PRIMARY KEY, value TEXT)`), Arbeit: t.TempDir()}
	fremd, _ := os.ReadFile(testDB(t, `CREATE TABLE store (key TEXT PRIMARY KEY, value TEXT); CREATE TABLE boese (x)`))
	tausche := func(b []byte) func([]sicherung.Datei) []sicherung.Datei {
		return func(ds []sicherung.Datei) []sicherung.Datei { ds[0].Daten = b; return ds }
	}
	for name, f := range map[string]func([]sicherung.Datei) []sicherung.Datei{
		"fremde Tabelle": tausche(fremd),
		"kein SQLite":    tausche([]byte("kein sqlite")),
		"zusätzliche":    func(ds []sicherung.Datei) []sicherung.Datei { return append(ds, sicherung.Datei{Name: "x"}) },
		"ohne Version":   func(ds []sicherung.Datei) []sicherung.Datei { return ds[:1] },
	} {
		b, k := sicherungtest.Archiv(t, gut, false, f)
		z := Adapter{Datenbank: filepath.Join(t.TempDir(), "neu.db"), Bereit: t.TempDir()}
		if _, err := sicherungtest.Lesen(t, b, k, z, false); err == nil {
			t.Errorf("%s angenommen", name)
		}
		if l, _ := os.ReadDir(z.Bereit); len(l) != 0 {
			t.Errorf("%s: Bereitgestelltes nicht verworfen", name)
		}
	}
	if err := gut.PruefenKlein(sicherung.Komponente{Schema: 2}, nil); !errors.Is(err, sicherung.ErrVersion) {
		t.Error("Schema 2 angenommen")
	}
}

// Ein Rückweg stellt Datenbank und Journaldateien genau wieder her; eine
// vorher fehlende Datei verschwindet wieder (Audit v2.3, H-3).
func TestRueckweg(t *testing.T) {
	ctx := context.Background()
	db, dir := filepath.Join(t.TempDir(), "x.db"), t.TempDir()
	if err := os.WriteFile(db, []byte("alt"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := Adapter{Datenbank: db}
	if err := a.RueckwegAnlegen(ctx, dir); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(db, []byte("neu"), 0o600)
	os.WriteFile(db+"-wal", []byte("neu"), 0o600)
	if err := a.Zuruecknehmen(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(db); string(b) != "alt" {
		t.Errorf("Datenbank: %q", b)
	}
	if _, err := os.Stat(db + "-wal"); err == nil {
		t.Error("neues WAL blieb liegen")
	}
	if err := a.Freigeben(ctx); err != nil {
		t.Error(err)
	}
	if err := a.RueckwegEntfernen(); err != nil {
		t.Error(err)
	}
}
