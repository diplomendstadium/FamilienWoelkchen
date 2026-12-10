// Package sqlitex öffnet eigene SQLite-Datenbanken mit festen Pragmas und
// führt versionierte Migrationen aus (SPEC.md 21.1).
package sqlitex

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"time"

	"modernc.org/sqlite" // SQLite ohne cgo (BSD-3-Clause)
	sqlite3 "modernc.org/sqlite/lib"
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
	// Den Wechsel einer frischen Datei in den WAL-Modus beantwortet SQLite bei
	// gleichzeitigen Öffnungen mit SQLITE_BUSY, ohne busy_timeout abzuwarten
	// (Verklemmungsschutz); dann kurz warten und neu öffnen.
	for versuch := 0; ; versuch++ {
		db, err := sql.Open("sqlite", "file:"+path+"?"+q.Encode())
		if err != nil {
			return nil, err
		}
		db.SetMaxOpenConns(1)
		err = db.Ping()
		if err == nil {
			return db, nil
		}
		db.Close()
		var se *sqlite.Error
		if versuch < 50 && errors.As(err, &se) && se.Code()&0xff == sqlite3.SQLITE_BUSY {
			time.Sleep(time.Duration(20+versuch*10) * time.Millisecond)
			continue
		}
		return nil, fmt.Errorf("Öffnen: %w", err)
	}
}

// Migrate bringt die Datenbank auf len(migrations). migrations[i] führt von
// Version i auf i+1; migrations[0] legt die Tabelle schema_version an.
//
// Mehrere Prozesse öffnen dieselbe Datenbank oft gleichzeitig (Broker,
// Jobausführer, Überwachung nach der Installation). Schemastand lesen und alle
// fehlenden Schritte laufen deshalb in einer einzigen Schreibtransaktion
// (BEGIN IMMEDIATE): Wer später kommt, wartet über busy_timeout und sieht
// danach den fertigen Stand. Vorher las jeder Prozess den Stand außerhalb der
// Transaktion; parallele erste Öffnungen konnten die Datenbank dauerhaft in
// einen Zustand bringen, in dem eine Migration „Tabelle existiert schon“
// meldete (Laborbefund v1.5).
func Migrate(db *sql.DB, migrations []string) (err error) {
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		return fmt.Errorf("Schemasperre: %w", err)
	}
	defer func() {
		if err != nil {
			conn.ExecContext(ctx, `ROLLBACK`)
		}
	}()
	var n int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'schema_version'`).Scan(&n); err != nil {
		return err
	}
	v := 0
	if n == 1 {
		if err := conn.QueryRowContext(ctx, `SELECT version FROM schema_version`).Scan(&v); err != nil {
			return fmt.Errorf("Schemaversion unlesbar: %w", err)
		}
	}
	if v > len(migrations) {
		return fmt.Errorf("Datenbank hat Schema %d, dieses Programm kennt höchstens %d", v, len(migrations))
	}
	for i := v; i < len(migrations); i++ {
		if _, err := conn.ExecContext(ctx, migrations[i]); err != nil {
			return fmt.Errorf("Migration %d: %w", i+1, err)
		}
		if i == 0 {
			_, err = conn.ExecContext(ctx, `INSERT INTO schema_version (version) VALUES (1)`)
		} else {
			_, err = conn.ExecContext(ctx, `UPDATE schema_version SET version = ?`, i+1)
		}
		if err != nil {
			return err
		}
	}
	_, err = conn.ExecContext(ctx, `COMMIT`)
	return err
}
