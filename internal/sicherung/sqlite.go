package sicherung

// Gemeinsame Bausteine für Komponenten mit eigener SQLite-Datenbank (VPN,
// DNS-Filter): konsistente Kopie, Schemaprüfung gegen die Migrationen der
// installierten Version und atomarer Austausch (SPEC.md 17.1, 17.5).

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sqlitex"
)

// SQLiteKopie erzeugt mit VACUUM INTO eine kompakte, in sich konsistente
// Kopie (eine Lesetransaktion, auch im WAL-Betrieb des laufenden Dienstes).
// bereinigen entfernt in der Kopie flüchtige Zustände, die nicht in eine
// Sicherung gehören.
func SQLiteKopie(ctx context.Context, quelle string, grenze int64, bereinigen func(context.Context, *sql.DB) error) ([]byte, error) {
	if st, err := os.Stat(quelle); err != nil {
		return nil, err
	} else if st.Size() > grenze {
		return nil, ErrZuGross
	}
	tmp, err := os.MkdirTemp("", "fw-sicherung-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	ziel := filepath.Join(tmp, "kopie.db")
	q, err := sql.Open("sqlite", "file:"+quelle+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	_, err = q.ExecContext(ctx, `VACUUM INTO ?`, ziel)
	q.Close()
	if err != nil {
		return nil, fmt.Errorf("Datenbank nicht kopierbar: %w", err)
	}
	if bereinigen != nil {
		k, err := sql.Open("sqlite", "file:"+ziel)
		if err != nil {
			return nil, err
		}
		err = bereinigen(ctx, k)
		if err == nil {
			_, err = k.ExecContext(ctx, `VACUUM`)
		}
		k.Close()
		if err != nil {
			return nil, err
		}
	}
	b, err := os.ReadFile(ziel)
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > grenze {
		return nil, ErrZuGross
	}
	return b, nil
}

// schemaText liefert die normalisierten Schemaobjekte einer Datenbank.
func schemaText(ctx context.Context, db *sql.DB) (string, error) {
	rows, err := db.QueryContext(ctx, `SELECT type, name, coalesce(sql, '') FROM sqlite_master ORDER BY type, name`)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t, n, s string
		if err := rows.Scan(&t, &n, &s); err != nil {
			return "", err
		}
		out = append(out, t+":"+n+":"+strings.Join(strings.Fields(s), " "))
	}
	return strings.Join(out, "\n"), rows.Err()
}

// SQLitePruefen prüft eine gesicherte Datenbank, ohne etwas zu ändern:
// Integrität, genau das Schema, das die Migrationen dieser Version erzeugen,
// und den passenden Schemastand. Eine Datenbank einer anderen Schemaversion
// wird abgelehnt (keine stille Teilübernahme).
func SQLitePruefen(ctx context.Context, b []byte, migrationen []string) error {
	tmp, err := os.MkdirTemp("", "fw-sicherung-pruefen-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	p := filepath.Join(tmp, "pruefen.db")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", "file:"+p+"?mode=ro")
	if err != nil {
		return err
	}
	defer db.Close()
	var ok string
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&ok); err != nil || ok != "ok" {
		return fmt.Errorf("%w: Datenbank beschädigt oder keine SQLite-Datenbank", ErrInhalt)
	}
	ist, err := schemaText(ctx, db)
	if err != nil {
		return fmt.Errorf("%w: keine SQLite-Datenbank", ErrInhalt)
	}
	var v int
	if err := db.QueryRowContext(ctx, `SELECT version FROM schema_version`).Scan(&v); err != nil {
		return fmt.Errorf("%w: Schemastand fehlt", ErrInhalt)
	}
	if v != len(migrationen) {
		return fmt.Errorf("%w: Datenbankschema %d, diese Version erwartet %d", ErrVersion, v, len(migrationen))
	}
	ref, err := sqlitex.Open(filepath.Join(tmp, "referenz.db"))
	if err != nil {
		return err
	}
	defer ref.Close()
	if err := sqlitex.Migrate(ref, migrationen); err != nil {
		return err
	}
	soll, err := schemaText(ctx, ref)
	if err != nil {
		return err
	}
	if ist != soll {
		return fmt.Errorf("%w: unerwartete Tabellen in der Datenbank", ErrInhalt)
	}
	return nil
}

// SQLiteErsetzen tauscht eine Datenbank atomar aus (der Dienst ist gestoppt).
// Reste eines früheren Journals werden entfernt, damit sie nicht auf die neue
// Datei angewendet werden.
func SQLiteErsetzen(ziel string, b []byte, uid, gid int) error {
	return DateiErsetzen(ziel, b, uid, gid, ziel+"-wal", ziel+"-shm", ziel+"-journal")
}

// DateiErsetzen schreibt eine Datei 0600 mit Eigentümer atomar und entfernt
// vorher die genannten Begleitdateien.
func DateiErsetzen(ziel string, b []byte, uid, gid int, entfernen ...string) error {
	tmp := ziel + ".wiederherstellung"
	os.Remove(tmp)
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(b)
	if werr == nil {
		werr = f.Chown(uid, gid) // am Deskriptor: tmp liegt im Verzeichnis des Dienstes
	}
	if serr := f.Sync(); werr == nil {
		werr = serr
	}
	f.Close()
	if werr != nil {
		os.Remove(tmp)
		return werr
	}
	for _, rest := range entfernen {
		os.Remove(rest)
	}
	return os.Rename(tmp, ziel)
}
