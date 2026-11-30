// Package sqlitex öffnet eigene SQLite-Datenbanken mit festen Pragmas und
// führt versionierte Migrationen aus (SPEC.md 21.1).
package sqlitex

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"

	_ "modernc.org/sqlite" // SQLite ohne cgo (BSD-3-Clause)
)

// Open öffnet path mit WAL, Fremdschlüsseln, synchronem Schreiben,
// secure_delete (gelöschte Inhalte werden überschrieben) und Temporärdaten
// nur im RAM. Eine Verbindung je Prozess; zwischen Prozessen wartet
// busy_timeout.
func Open(path string) (*sql.DB, error) {
	q := url.Values{}
	for _, p := range []string{"busy_timeout(5000)", "journal_mode(WAL)", "foreign_keys(1)", "synchronous(FULL)", "secure_delete(1)", "temp_store(2)"} {
		q.Add("_pragma", p)
	}
	db, err := sql.Open("sqlite", "file:"+path+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// Migrate bringt die Datenbank auf len(migrations). migrations[i] führt von
// Version i auf i+1; migrations[0] legt die Tabelle schema_version an.
func Migrate(db *sql.DB, migrations []string) error {
	ctx := context.Background()
	var n int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'schema_version'`).Scan(&n); err != nil {
		return err
	}
	v := 0
	if n == 1 {
		if err := db.QueryRowContext(ctx, `SELECT version FROM schema_version`).Scan(&v); err != nil {
			return fmt.Errorf("Schemaversion unlesbar: %w", err)
		}
	}
	if v > len(migrations) {
		return fmt.Errorf("Datenbank hat Schema %d, dieses Programm kennt höchstens %d", v, len(migrations))
	}
	for i := v; i < len(migrations); i++ {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, migrations[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("Migration %d: %w", i+1, err)
		}
		if i == 0 {
			_, err = tx.ExecContext(ctx, `INSERT INTO schema_version (version) VALUES (1)`)
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE schema_version SET version = ?`, i+1)
		}
		if err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
