package sicherung

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sqlitex"
)

// Große Dateien gehen über die Platte; eine Prüfung stört keine laufende
// Wiederherstellung, und eine veränderte Datei bricht den Strom ab.
func TestGrosseDateien(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "arbeit")
	p, err := BereitDatei(dir, "datenbank.sql", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := DateiBereitstellen(p, strings.NewReader("Inhalt")); err != nil {
		t.Fatal(err)
	}
	if err := DateiBereitstellen(p, strings.NewReader("x")); !errors.Is(err, os.ErrExist) {
		t.Errorf("vorhandene Datei überschrieben: %v", err)
	}
	pruef, err := BereitDatei(dir, "datenbank.sql", true)
	if err != nil || pruef == p {
		t.Fatalf("Prüfung benutzt die Datei der Wiederherstellung: %v", err)
	}
	if b, _ := os.ReadFile(p); string(b) != "Inhalt" {
		t.Fatalf("%q", b)
	}
	q, err := DateiQuelle("datenbank.sql", p)
	if err != nil {
		t.Fatal(err)
	}
	var trocken, echt bytes.Buffer
	if q.Schreiben(&trocken, true) != nil || q.Schreiben(&echt, false) != nil || trocken.Len() != 6 || echt.String() != "Inhalt" {
		t.Fatal(trocken.Len(), echt.String())
	}
	os.WriteFile(p, []byte("kurz"), 0o600)
	if err := q.Schreiben(&echt, false); !errors.Is(err, errVeraendert) {
		t.Errorf("verkürzte Datei: %v", err)
	}
	if _, err := DateiQuelle("ordner", dir); err == nil {
		t.Error("Ordner als Datei angenommen")
	}
	// Ein neuer Anlauf beginnt leer.
	if p2, err := ArbeitsDatei(dir, "datenbank.sql"); err != nil || p2 != p {
		t.Fatal(p2, err)
	} else if _, err := os.Stat(p2); !errors.Is(err, os.ErrNotExist) {
		t.Error("alter Rest blieb liegen")
	}
}

func TestSQLiteRundlauf(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	schema := []string{`CREATE TABLE schema_version (version INTEGER NOT NULL); CREATE TABLE notiz (id INTEGER PRIMARY KEY, text TEXT)`}
	quelle := filepath.Join(dir, "a.db")
	db, err := sqlitex.Open(quelle)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := sqlitex.Migrate(db, schema); err != nil {
		t.Fatal(err)
	}
	db.Exec(`INSERT INTO notiz (text) VALUES ('bleibt'), ('geht')`)
	b, err := SQLiteKopie(ctx, quelle, 1<<20, func(ctx context.Context, k *sql.DB) error {
		_, err := k.ExecContext(ctx, `DELETE FROM notiz WHERE text = 'geht'`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte("geht")) {
		t.Error("bereinigter Wert steht noch in der Kopie")
	}
	if _, err := SQLiteKopie(ctx, quelle, 10, nil); !errors.Is(err, ErrZuGross) {
		t.Error(err)
	}
	if err := SQLitePruefen(ctx, b, schema); err != nil {
		t.Fatal(err)
	}
	if err := SQLitePruefen(ctx, b, append(schema, `CREATE TABLE neu (x)`)); !errors.Is(err, ErrVersion) {
		t.Errorf("anderer Schemastand: %v", err)
	}
	if err := SQLitePruefen(ctx, b, []string{`CREATE TABLE schema_version (version INTEGER NOT NULL); CREATE TABLE anders (x)`}); !errors.Is(err, ErrInhalt) {
		t.Errorf("anderes Schema: %v", err)
	}
	for _, kaputt := range [][]byte{nil, []byte("keine Datenbank"), b[:len(b)/2]} {
		if err := SQLitePruefen(ctx, kaputt, schema); !errors.Is(err, ErrInhalt) {
			t.Errorf("beschädigt (%d Bytes): %v", len(kaputt), err)
		}
	}
	// Austausch entfernt das Journal der alten Datei.
	ziel := filepath.Join(dir, "b.db")
	for _, n := range MitJournal(ziel) {
		os.WriteFile(n, []byte("alt"), 0o600)
	}
	if err := SQLiteErsetzen(ziel, b, os.Geteuid(), os.Getegid()); err != nil {
		t.Fatal(err)
	}
	if l, _ := filepath.Glob(ziel + "*"); len(l) != 1 {
		t.Errorf("Reste: %q", l)
	}
	neu, err := sqlitex.Open(ziel)
	if err != nil {
		t.Fatal(err)
	}
	defer neu.Close()
	var n int
	if err := neu.QueryRow(`SELECT count(*) FROM notiz WHERE text = 'bleibt'`).Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}

func TestUmzugVermerk(t *testing.T) {
	alt := UmzugPfad
	UmzugPfad = filepath.Join(t.TempDir(), "umzug.json")
	t.Cleanup(func() { UmzugPfad = alt })
	if _, offen := LeseUmzug(); offen || UmzugHaelt("postfix.service") {
		t.Fatal("ohne Vermerk angehalten")
	}
	soll := UmzugStand{Seit: 5, Fertig: true, Warteschlange: 2}
	if err := SchreibeUmzug(soll); err != nil {
		t.Fatal(err)
	}
	if s, offen := LeseUmzug(); !offen || s != soll {
		t.Fatal(s, offen)
	}
	if !UmzugHaelt("postfix.service") || UmzugHaelt("caddy.service") {
		t.Error("falsche Units angehalten")
	}
	// Unlesbar zählt als angehalten: Die Units starten ohnehin nicht.
	os.WriteFile(UmzugPfad, []byte("{"), 0o600)
	if s, offen := LeseUmzug(); !offen || s.Fertig {
		t.Error(s, offen)
	}
	if UmzugEntfernen() != nil || UmzugEntfernen() != nil {
		t.Error("Entfernen nicht wiederholbar")
	}
	for _, u := range UmzugUnits {
		if UmzugDropInPfad(u) != "/etc/systemd/system/"+u+".d/familienwoelkchen-umzug.conf" {
			t.Error(UmzugDropInPfad(u))
		}
	}
}

// Protokoll zwischen Verwaltung und Vollbackup.
func TestVollProtokoll(t *testing.T) {
	token := strings.Repeat("ab", 32)
	a := VollAuftragDaten{TokenSHA256: TokenHash(token)}
	if !a.TokenPasst(token) || a.TokenPasst(token[:62]+"00") || a.TokenPasst("") {
		t.Error("Tokenvergleich")
	}
	var b bytes.Buffer
	SchreibeToken(&b, token)
	SchreibeKopf(&b, VollKopf{Laenge: 7})
	SchreibeKopf(&b, VollKopf{Fehler: "X"})
	SchreibeFertig(&b, 7)
	r := bufio.NewReader(&b)
	if s, err := LeseToken(r); err != nil || s != token {
		t.Error(s, err)
	}
	if k, err := LeseKopf(r); err != nil || k.Laenge != 7 {
		t.Error(k, err)
	}
	if k, err := LeseKopf(r); err != nil || k.Fehler != "X" {
		t.Error(k, err)
	}
	if n, err := LeseFertig(r); err != nil || n != 7 {
		t.Error(n, err)
	}
	for _, s := range []string{"", "\n", strings.Repeat("x", 300) + "\n", "{}\n"} {
		n := func() *bufio.Reader { return bufio.NewReader(strings.NewReader(s)) }
		_, e1 := LeseToken(n())
		_, e2 := LeseKopf(n())
		_, e3 := LeseFertig(n())
		if e1 == nil || e2 == nil || e3 == nil {
			t.Errorf("%q angenommen: %v %v %v", s, e1, e2, e3)
		}
	}
	p := filepath.Join(t.TempDir(), "sperre")
	if _, ok := LeseSperre(p); ok {
		t.Error("Sperre ohne Datei")
	}
	os.WriteFile(p, []byte(`{"mail":true,"umzug":true}`), 0o600)
	if s, ok := LeseSperre(p); !ok || !s.Mail || !s.Umzug || s.Nextcloud {
		t.Error(s, ok)
	}
}
