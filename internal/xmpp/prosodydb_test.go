package xmpp

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Schema wie mod_storage_sql von Prosody 13 (SQLite).
const prosodySchema = `
CREATE TABLE "prosody" ("host" TEXT, "user" TEXT, "store" TEXT, "key" TEXT, "type" TEXT, "value" TEXT);
CREATE TABLE "prosodyarchive" ("sort_id" INTEGER PRIMARY KEY AUTOINCREMENT, "host" TEXT, "user" TEXT, "store" TEXT,
	"key" TEXT, "when" INTEGER, "with" TEXT, "type" TEXT, "value" TEXT);`

func testProsodyDB(t *testing.T) *sql.DB {
	t.Helper()
	pfad := filepath.Join(t.TempDir(), "prosody.sqlite")
	roh, err := sql.Open("sqlite", "file:"+pfad)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := roh.Exec(prosodySchema); err != nil {
		t.Fatal(err)
	}
	roh.Close()
	db, err := OeffneProsodyDB(pfad)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestProsodyDB(t *testing.T) {
	ctx := context.Background()
	db := testProsodyDB(t)
	jetzt := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	h, uh := "xmpp.familie.test", "upload.xmpp.familie.test"
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	kv := `INSERT INTO "prosody" VALUES (?, ?, ?, ?, ?, ?)`
	exec(kv, h, "anna", "accounts", "created", "number", "1765000000")
	exec(kv, h, "anna", "accounts", "stored_key", "string", "geheim")
	exec(kv, h, "anna", "account_activity", "timestamp", "number", "1765800000")
	exec(kv, h, "geist", "account_activity", "timestamp", "number", "1765800000")
	exec(kv, h, "2026-12-15", ZaehlerStore, "einzel", "number", "12")
	exec(kv, h, "2026-12-15", ZaehlerStore, "gruppe", "number", "3")
	exec(kv, h, "2026-12-15", ZaehlerStore, "aktiv", "number", "2")
	exec(kv, h, "2026-10-01", ZaehlerStore, "einzel", "number", "1")
	ar := `INSERT INTO "prosodyarchive" ("host", "user", "store", "key", "when", "with", "type", "value") VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
	exec(ar, uh, nil, "uploads", "slot-1/x", jetzt.Add(-time.Hour).Unix(), "anna@"+h, "xml", `<request xmlns='urn:xmpp:http:upload:0' filename='a.jpg' size='1500'/>`)
	exec(ar, uh, nil, "uploads", "slot2", jetzt.Add(-time.Hour).Unix(), "anna@"+h, "xml", `<request size="500" filename="b.png"/>`)
	exec(ar, h, "anna", "offline", "m1", jetzt.AddDate(0, 0, -31).Unix(), "bert@"+h, "xml", "<message/>")
	exec(ar, h, "anna", "offline", "m2", jetzt.AddDate(0, 0, -2).Unix(), "bert@"+h, "xml", "<message/>")

	u, err := LeseUebersicht(ctx, db, "familie.test", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if len(u.Konten) != 1 || u.Konten[0].Name != "anna" || u.Konten[0].Erstellt != 1765000000 || u.Konten[0].Aktiv != 1765800000 || u.Konten[0].Uploads != 2000 {
		t.Errorf("Konten: %+v", u.Konten)
	}
	if u.UploadBelegung != 2000 || u.Tage["2026-12-16"] == nil || u.Tage["2026-12-16"].Uploads != 2 {
		t.Errorf("Uploads: %d %+v", u.UploadBelegung, u.Tage["2026-12-16"])
	}
	if d := u.Tage["2026-12-15"]; d == nil || d.Einzel != 12 || d.Gruppe != 3 || d.Aktiv != 2 {
		t.Errorf("Zähler: %+v", d)
	}
	if b, _ := json.Marshal(u); len(b) == 0 {
		t.Error("nicht serialisierbar")
	}

	n, err := Aufraeumen(ctx, db, "familie.test", jetzt)
	if err != nil || n != 1 {
		t.Errorf("Aufräumen: %d %v", n, err)
	}
	var alt int
	db.QueryRow(`SELECT count(*) FROM "prosody" WHERE "user" = '2026-10-01'`).Scan(&alt)
	if alt != 0 {
		t.Error("alte Zähler nicht gelöscht")
	}

	dir := t.TempDir()
	datei := UploadDatei(dir, "familie.test", "slot-1/x")
	if filepath.Base(datei) != "slot%2d1%2fx.bin" || filepath.Base(filepath.Dir(filepath.Dir(datei))) != "upload%2exmpp%2efamilie%2etest" {
		t.Errorf("Uploadpfad %s", datei)
	}
	os.MkdirAll(filepath.Dir(datei), 0o755)
	os.WriteFile(datei, []byte("x"), 0o644)
	if n, err := UploadsLoeschen(ctx, db, dir, "familie.test", "anna"); err != nil || n != 2 {
		t.Errorf("Uploads löschen: %d %v", n, err)
	}
	if _, err := os.Stat(datei); !os.IsNotExist(err) {
		t.Error("Uploaddatei noch da")
	}
	if _, err := UploadsLoeschen(ctx, db, dir, "familie.test", "../x"); err == nil {
		t.Error("ungültiger Name angenommen")
	}

	if err := KontakteSetzen(ctx, db, "familie.test", "Klasse 5b", []string{"anna", "bert", "carl"}); err != nil {
		t.Fatal(err)
	}
	if err := KontakteSetzen(ctx, db, "familie.test", "Klasse 5b", []string{"anna", "bert", "carl"}); err != nil {
		t.Fatal(err)
	}
	var zahl int
	db.QueryRow(`SELECT count(*) FROM "prosody" WHERE "store" = 'roster'`).Scan(&zahl)
	if zahl != 6 {
		t.Errorf("%d Kontakteinträge, erwartet 6", zahl)
	}
	var wert string
	db.QueryRow(`SELECT "value" FROM "prosody" WHERE "store" = 'roster' AND "user" = 'anna' AND "key" = 'bert@xmpp.familie.test'`).Scan(&wert)
	var r struct {
		Subscription string          `json:"subscription"`
		Groups       map[string]bool `json:"groups"`
	}
	if json.Unmarshal([]byte(wert), &r) != nil || r.Subscription != "both" || !r.Groups["Klasse 5b"] {
		t.Errorf("Kontakt: %s", wert)
	}
}
