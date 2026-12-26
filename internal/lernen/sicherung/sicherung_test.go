package sicherung

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/lernen"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sqlitex"
)

func TestAdapter(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	key := bytes.Repeat([]byte{7}, 32)
	st, err := lernen.Oeffnen(filepath.Join(dir, "lernen.db"), key)
	if err != nil {
		t.Fatal(err)
	}
	_, codes, err := st.StapelAnlegen(ctx, "Klasse 3b", 2)
	if err != nil {
		t.Fatal(err)
	}
	id, err := st.KontoAnlegen(ctx, "mia_3b", "pw-pruefwert", codes[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := st.EEAntwort(ctx, id, "mul-3-4", 12); err != nil {
		t.Fatal(err)
	}
	st.Schliessen()

	a := Adapter{Datenbank: filepath.Join(dir, "lernen.db"), Schluessel: filepath.Join(dir, "codes.key")}
	if _, err := a.Sichern(ctx); err == nil {
		t.Fatal("ohne Schlüssel gesichert")
	}
	os.WriteFile(a.Schluessel, key, 0o600)
	ds, err := a.Sichern(ctx)
	if err != nil {
		t.Fatal(err)
	}
	inhalt := map[string][]byte{ds[0].Name: ds[0].Daten, ds[1].Name: ds[1].Daten}
	k := sicherung.Komponente{Name: "lernen", Schema: 1}
	if err := a.Pruefen(k, inhalt); err != nil {
		t.Fatal(err)
	}
	if err := a.Pruefen(sicherung.Komponente{Name: "lernen", Schema: 2}, inhalt); err == nil {
		t.Error("fremde Schemaversion angenommen")
	}
	if err := a.Pruefen(k, map[string][]byte{sDB: ds[0].Daten, "x": nil}); err == nil {
		t.Error("zusätzliche Datei angenommen")
	}
	fremd, _ := sqlitex.Open(filepath.Join(dir, "fremd.db"))
	sqlitex.Migrate(fremd, []string{`CREATE TABLE schema_version (version INTEGER NOT NULL); CREATE TABLE x (a TEXT);`})
	fremd.Close()
	fb, _ := os.ReadFile(filepath.Join(dir, "fremd.db"))
	if err := a.Pruefen(k, map[string][]byte{sDB: fb}); err == nil {
		t.Error("fremde Datenbank angenommen")
	}

	if err := a.Pruefen(k, map[string][]byte{sDB: ds[0].Daten, sSchluessel: []byte("00ff")}); err == nil {
		t.Error("zu kurzer Schlüssel angenommen")
	}

	// Neuer Server mit eigenem Schlüssel: Konto und offener Code gelten weiter,
	// der verbrauchte nicht (v2.9).
	oeffnen := func(dateien map[string][]byte) *lernen.Store {
		d := t.TempDir()
		z := Adapter{Datenbank: filepath.Join(d, "lernen.db"), Schluessel: filepath.Join(d, "codes.key")}
		os.WriteFile(z.Schluessel, bytes.Repeat([]byte{9}, 32), 0o600)
		if err := z.Wiederherstellen(ctx, dateien); err != nil {
			t.Fatal(err)
		}
		neu, _ := os.ReadFile(z.Schluessel)
		st, err := lernen.Oeffnen(z.Datenbank, neu)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { st.Schliessen() })
		return st
	}
	st2 := oeffnen(inhalt)
	kt, err := st2.KontoNachName(ctx, "MIA_3B")
	if err != nil || kt == nil || kt.ID != id {
		t.Fatalf("Konto nicht wiederhergestellt: %+v %v", kt, err)
	}
	if err := st2.CodeVorpruefen(ctx, codes[1]); err != nil {
		t.Errorf("offener Code nach Neuinstallation: %v", err)
	}
	if err := st2.CodeVorpruefen(ctx, codes[0]); err == nil {
		t.Error("verbrauchter Code gilt wieder")
	}
	// Sicherung vor v2.9 ohne Schlüssel: Konten kommen zurück, Codes nicht.
	st3 := oeffnen(map[string][]byte{sDB: ds[0].Daten})
	if kt, err := st3.KontoNachName(ctx, "mia_3b"); err != nil || kt == nil {
		t.Errorf("Konto aus alter Sicherung: %v", err)
	}
	if err := st3.CodeVorpruefen(ctx, codes[1]); err == nil {
		t.Error("Code gilt mit fremdem Schlüssel")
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
	a := Adapter{Datenbank: db, Schluessel: filepath.Join(t.TempDir(), "k")}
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
