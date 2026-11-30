package betriebdb

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sqlitex"
)

// Eine Datenbank aus S2 (Schema 1 mit Ereignissen) wird ohne Verlust migriert.
func TestMigrationAusS2(t *testing.T) {
	p := filepath.Join(t.TempDir(), "betrieb.db")
	db, err := sqlitex.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlitex.Migrate(db, Migrations[:1]); err != nil {
		t.Fatal(err)
	}
	db.Exec(`INSERT INTO event (code, component, severity, first_seen, last_seen, count) VALUES ('LOGIN_LIMIT_SERVICE','admin','hinweis',1,2,3)`)
	db.Close()
	db, err = Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n, v int
	var param string
	db.QueryRowContext(context.Background(), `SELECT count, param FROM event`).Scan(&n, &param)
	db.QueryRowContext(context.Background(), `SELECT version FROM schema_version`).Scan(&v)
	if n != 3 || param != "" || v != len(Migrations) {
		t.Fatal(n, param, v)
	}
	for _, tab := range []string{"job", "metric_minute", "reservation", "notification", "setting"} {
		if _, err := db.Exec(`SELECT * FROM ` + tab + ` LIMIT 1`); err != nil {
			t.Error(tab, err)
		}
	}
}
