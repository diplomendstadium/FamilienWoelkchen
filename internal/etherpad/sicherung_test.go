package etherpad

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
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
	p := testDB(t, `CREATE TABLE store (key TEXT PRIMARY KEY, value TEXT)`)
	a := Adapter{Datenbank: p}
	d, err := a.Sichern(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	dateien := map[string][]byte{}
	for _, x := range d {
		dateien[x.Name] = x.Daten
	}
	if err := a.Pruefen(sicherung.Komponente{Schema: 1}, dateien); err != nil {
		t.Fatal(err)
	}
	ziel := filepath.Join(t.TempDir(), "neu.db")
	os.WriteFile(ziel+"-wal", []byte("alt"), 0o600)
	if err := (Adapter{Datenbank: ziel}).Wiederherstellen(context.Background(), dateien); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(ziel + "-wal"); err == nil {
		t.Fatal("altes WAL blieb liegen")
	}
	db, _ := sql.Open("sqlite", "file:"+ziel+"?mode=ro")
	defer db.Close()
	var n int
	db.QueryRow(`SELECT count(*) FROM store`).Scan(&n)
	if n != 2 {
		t.Fatalf("%d Einträge", n)
	}
}

func TestSicherungLehntAb(t *testing.T) {
	fremd := testDB(t, `CREATE TABLE store (key TEXT PRIMARY KEY, value TEXT); CREATE TABLE boese (x)`)
	b, _ := os.ReadFile(fremd)
	a := Adapter{}
	for name, d := range map[string]map[string][]byte{
		"fremde Tabelle": {sDB: b, sVersion: []byte(`{"etherpad":"3.3.22"}`)},
		"kein SQLite":    {sDB: []byte("kein sqlite"), sVersion: []byte(`{"etherpad":"3.3.22"}`)},
		"zusätzliche":    {sDB: b, sVersion: []byte(`{"etherpad":"3.3.22"}`), "x": nil},
		"ohne Version":   {sDB: b},
	} {
		if err := a.Pruefen(sicherung.Komponente{Schema: 1}, d); err == nil {
			t.Errorf("%s angenommen", name)
		}
	}
	if err := a.Pruefen(sicherung.Komponente{Schema: 2}, nil); !errors.Is(err, sicherung.ErrVersion) {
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
