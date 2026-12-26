package xmpp

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung/sicherungtest"
)

const testUpload = "upload%2exmpp%2efamilie%2etest/http_file_share/abc%2dbild%2ejpg.bin"

// testServer legt Prosodys Datenverzeichnis und Register an; Daten läuft statt
// über systemd-run im selben Prozess.
func testServer(t *testing.T, konto, upload string) SicherungAdapter {
	t.Helper()
	dir := t.TempDir()
	a := SicherungAdapter{Haupt: "familie.test", DatenPfad: filepath.Join(dir, "daten"), Register: filepath.Join(dir, "register.db"),
		Einstellungen: filepath.Join(dir, "einstellungen.json"), Arbeit: filepath.Join(dir, "arbeit"), Bereit: filepath.Join(dir, "bereit"), OhneDienst: true}
	if err := os.MkdirAll(filepath.Join(a.DatenPfad, filepath.Dir(testUpload)), 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.Join(a.DatenPfad, sProsody))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(prosodySchema); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO "prosody" VALUES ('xmpp.familie.test', ?, 'accounts', 'stored_key', 'string', 'pruefwert')`, konto); err != nil {
		t.Fatal(err)
	}
	db.Close()
	os.WriteFile(filepath.Join(a.DatenPfad, testUpload), []byte(upload), 0o600)
	os.WriteFile(filepath.Join(a.DatenPfad, testUpload+"~"), []byte("halb"), 0o600)
	reg, err := OeffneRegister(a.Register)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reg.db.Exec(`INSERT INTO namensperre VALUES (?, 1)`, konto); err != nil {
		t.Fatal(err)
	}
	reg.Close()
	a.Daten = func(ctx context.Context, args ...string) ([]byte, error) {
		if args[0] == "schnappschuss-weg" {
			return nil, SchnappschussEntfernen(a.DatenPfad)
		}
		d, err := OeffneProsodyDB(filepath.Join(a.DatenPfad, sProsody))
		if err != nil {
			return nil, err
		}
		defer d.Close()
		return nil, SchnappschussAnlegen(ctx, d, a.DatenPfad, args[1], args[2] == "mit")
	}
	return a
}

func testStand(t *testing.T, a SicherungAdapter) (konto, sperre, upload string) {
	t.Helper()
	d, err := OeffneProsodyDB(filepath.Join(a.DatenPfad, sProsody))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.QueryRow(`SELECT "user" FROM "prosody"`).Scan(&konto)
	reg, err := OeffneRegister(a.Register)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	reg.db.QueryRow(`SELECT grundform FROM namensperre`).Scan(&sperre)
	b, _ := os.ReadFile(filepath.Join(a.DatenPfad, testUpload))
	return konto, sperre, string(b)
}

// Konten, Register, Schalter und Uploads kommen auf einem neuen Server zurück;
// eine kleine Sicherung lässt die vorhandenen Uploads stehen (v2.9).
func TestSicherungNeuinstallation(t *testing.T) {
	ctx := context.Background()
	for _, voll := range []bool{true, false} {
		alt := testServer(t, "anna", "Bild von Anna")
		SchreibeEinstellungen(alt.Einstellungen, Einstellungen{Foederation: false})
		b, k := sicherungtest.Archiv(t, alt, voll, nil)
		if _, err := os.Stat(filepath.Join(alt.DatenPfad, schnappOrdner)); err == nil {
			t.Fatal("Schnappschuss blieb liegen")
		}
		if l, _ := os.ReadDir(alt.Arbeit); len(l) != 0 {
			t.Fatal("Arbeitsordner nicht geleert")
		}
		neu := testServer(t, "bert", "Bild von Bert")
		angepasst := 0
		neu.Anpassen = func(context.Context) error { angepasst++; return nil }
		rueck := t.TempDir()
		if err := neu.RueckwegAnlegen(ctx, rueck); err != nil {
			t.Fatal(err)
		}
		if err := sicherungtest.Einspielen(t, b, k, neu); err != nil {
			t.Fatal(err)
		}
		bild := map[bool]string{true: "Bild von Anna", false: "Bild von Bert"}[voll]
		if ko, sp, up := testStand(t, neu); ko != "anna" || sp != "anna" || up != bild || angepasst != 1 || LiesEinstellungen(neu.Einstellungen).Foederation {
			t.Fatalf("voll=%v: %q %q %q %d", voll, ko, sp, up, angepasst)
		}
		if _, err := os.Stat(filepath.Join(neu.DatenPfad, testUpload+"~")); voll && err == nil {
			t.Error("unfertiger Upload übernommen")
		}
		for range 2 { // wiederholbar
			if err := neu.Zuruecknehmen(ctx, rueck); err != nil {
				t.Fatal(err)
			}
		}
		if ko, sp, up := testStand(t, neu); ko != "bert" || sp != "bert" || up != "Bild von Bert" {
			t.Fatalf("Rückweg: %q %q %q", ko, sp, up)
		}
	}
}

func TestSicherungLehntFremdesAb(t *testing.T) {
	alt := testServer(t, "anna", "x")
	b, k := sicherungtest.Archiv(t, alt, true, nil)
	andere := testServer(t, "bert", "x")
	andere.Haupt = "andere.test"
	if _, err := sicherungtest.Lesen(t, b, k, andere, true); err == nil || !strings.Contains(err.Error(), "XMPP") && !errors.Is(err, sicherung.ErrPfad) {
		t.Errorf("andere Hauptdomain: %v", err)
	}
	trigger := testServer(t, "boese", "x")
	db, _ := sql.Open("sqlite", "file:"+filepath.Join(trigger.DatenPfad, sProsody))
	db.Exec(`CREATE TRIGGER t AFTER INSERT ON "prosody" BEGIN DELETE FROM "prosody"; END`)
	db.Close()
	b, k = sicherungtest.Archiv(t, trigger, true, nil)
	if _, err := sicherungtest.Lesen(t, b, k, alt, true); !errors.Is(err, sicherung.ErrInhalt) {
		t.Errorf("Trigger angenommen: %v", err)
	}
}
