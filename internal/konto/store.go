package konto

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sqlitex"
)

// SchemaVersion ist die aktuelle Version der Verwaltungsdatenbank.
const SchemaVersion = 1

// migrations[i] führt von Version i auf i+1.
var migrations = []string{
	`CREATE TABLE schema_version (version INTEGER NOT NULL);
	CREATE TABLE credential (
		id INTEGER PRIMARY KEY,
		username TEXT NOT NULL UNIQUE CHECK (length(username) BETWEEN 1 AND 64),
		password_hash TEXT NOT NULL,
		must_change INTEGER NOT NULL CHECK (must_change IN (0, 1)),
		totp_secret_protected TEXT,
		last_accepted_step INTEGER,
		credential_version INTEGER NOT NULL,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	);
	CREATE TABLE recovery_code (
		id INTEGER PRIMARY KEY,
		credential_id INTEGER NOT NULL REFERENCES credential(id) ON DELETE CASCADE,
		verifier TEXT NOT NULL,
		consumed_at INTEGER,
		UNIQUE (credential_id, verifier)
	);`,
}

// Fehler des Speichers.
var (
	ErrExists   = errors.New("Zugang existiert bereits")
	ErrNotFound = errors.New("Zugang nicht vorhanden")
	ErrChanged  = errors.New("Zugang wurde inzwischen geändert")
)

// Credential ist ein Schnappschuss eines Zugangs.
type Credential struct {
	ID           int64
	Username     string
	PasswordHash string
	MustChange   bool
	TOTPSealed   string // leer = kein aktiver Faktor
	LastStep     int64  // -1 = noch kein Code akzeptiert
	Version      int64
}

// HasTOTP meldet einen aktiven zweiten Faktor.
func (c *Credential) HasTOTP() bool { return c.TOTPSealed != "" }

// Store ist die Datenbank eines Verwaltungszugangs.
type Store struct {
	db  *sql.DB
	now func() time.Time
}

// Open öffnet (und migriert) die Datenbank unter path.
func Open(path string) (*Store, error) {
	db, err := sqlitex.Open(path)
	if err != nil {
		return nil, err
	}
	s := &Store{db: db, now: time.Now}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close schließt die Datenbank.
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error { return sqlitex.Migrate(s.db, migrations) }

const credCols = `id, username, password_hash, must_change, COALESCE(totp_secret_protected, ''), COALESCE(last_accepted_step, -1), credential_version`

func scanCred(row interface{ Scan(...any) error }) (*Credential, error) {
	var c Credential
	var mc int
	if err := row.Scan(&c.ID, &c.Username, &c.PasswordHash, &mc, &c.TOTPSealed, &c.LastStep, &c.Version); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	c.MustChange = mc == 1
	return &c, nil
}

// Get liefert den Zugang mit Benutzernamen username.
func (s *Store) Get(ctx context.Context, username string) (*Credential, error) {
	return scanCred(s.db.QueryRowContext(ctx, `SELECT `+credCols+` FROM credential WHERE username = ?`, username))
}

// ByID liefert den Zugang mit id.
func (s *Store) ByID(ctx context.Context, id int64) (*Credential, error) {
	return scanCred(s.db.QueryRowContext(ctx, `SELECT `+credCols+` FROM credential WHERE id = ?`, id))
}

// Any meldet, ob überhaupt ein Zugang angelegt ist.
func (s *Store) Any(ctx context.Context) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM credential`).Scan(&n)
	return n > 0, err
}

// Create legt einen Zugang mit Erstwechselpflicht an; ein vorhandener Zugang
// bleibt unverändert (Wiederholung rotiert nichts, T04).
func (s *Store) Create(ctx context.Context, username, hash string) error {
	now := s.now().Unix()
	res, err := s.db.ExecContext(ctx, `INSERT INTO credential (username, password_hash, must_change, credential_version, created_at, updated_at)
		VALUES (?, ?, 1, 1, ?, ?) ON CONFLICT (username) DO NOTHING`, username, hash, now, now)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrExists
	}
	return nil
}

// SetPassword setzt ein neues Passwort, hebt die Erstwechselpflicht auf und
// erhöht die Version (alle bisherigen Sitzungen werden ungültig, SPEC.md 7.4).
func (s *Store) SetPassword(ctx context.Context, id, version int64, hash string) (int64, error) {
	return s.bump(ctx, id, version, `password_hash = ?, must_change = 0`, hash)
}

// ActivateTOTP aktiviert Seed und Wiederherstellungscodes atomar (SPEC.md 7.3):
// Seed, akzeptierter Bestätigungsschritt und neue Codes werden in einer
// Transaktion gesetzt; alte Codes verfallen.
func (s *Store) ActivateTOTP(ctx context.Context, id, version int64, sealed string, step int64, verifiers []string) (int64, error) {
	if len(verifiers) != CodeCount {
		return 0, errors.New("genau zehn Codes erforderlich")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE credential SET totp_secret_protected = ?, last_accepted_step = ?,
		credential_version = credential_version + 1, updated_at = ? WHERE id = ? AND credential_version = ? AND must_change = 0`,
		sealed, step, s.now().Unix(), id, version)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return 0, ErrChanged
	}
	if err := replaceCodesTx(ctx, tx, id, verifiers); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return version + 1, nil
}

// RemoveTOTP entfernt den Faktor und alle Codes. Danach ist bis zur neuen
// Aktivierung nur die Einrichtung zugänglich.
func (s *Store) RemoveTOTP(ctx context.Context, id, version int64) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE credential SET totp_secret_protected = NULL, last_accepted_step = NULL,
		credential_version = credential_version + 1, updated_at = ? WHERE id = ? AND credential_version = ?`, s.now().Unix(), id, version)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return 0, ErrChanged
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM recovery_code WHERE credential_id = ?`, id); err != nil {
		return 0, err
	}
	return version + 1, tx.Commit()
}

// ReplaceCodes ersetzt alle Wiederherstellungscodes atomar.
func (s *Store) ReplaceCodes(ctx context.Context, id, version int64, verifiers []string) error {
	if len(verifiers) != CodeCount {
		return errors.New("genau zehn Codes erforderlich")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM credential WHERE id = ? AND credential_version = ? AND totp_secret_protected IS NOT NULL`, id, version).Scan(&n); err != nil {
		return err
	}
	if n != 1 {
		return ErrChanged
	}
	if err := replaceCodesTx(ctx, tx, id, verifiers); err != nil {
		return err
	}
	return tx.Commit()
}

func replaceCodesTx(ctx context.Context, tx *sql.Tx, id int64, verifiers []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM recovery_code WHERE credential_id = ?`, id); err != nil {
		return err
	}
	for _, v := range verifiers {
		if _, err := tx.ExecContext(ctx, `INSERT INTO recovery_code (credential_id, verifier) VALUES (?, ?)`, id, v); err != nil {
			return err
		}
	}
	return nil
}

// AcceptStep sperrt einen TOTP-Zeitschritt atomar gegen Wiederverwendung:
// Er wird nur akzeptiert, wenn er neuer ist als der zuletzt akzeptierte.
func (s *Store) AcceptStep(ctx context.Context, id, version, step int64) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE credential SET last_accepted_step = ? WHERE id = ? AND credential_version = ?
		AND totp_secret_protected IS NOT NULL AND COALESCE(last_accepted_step, -1) < ?`, step, id, version, step)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// ConsumeCode verbraucht einen Wiederherstellungscode atomar genau einmal,
// auch bei parallelen Anfragen.
func (s *Store) ConsumeCode(ctx context.Context, id, version int64, code string) (bool, error) {
	if NormalizeCode(code) == "" {
		return false, nil
	}
	res, err := s.db.ExecContext(ctx, `UPDATE recovery_code SET consumed_at = ? WHERE credential_id = ? AND verifier = ?
		AND consumed_at IS NULL AND EXISTS (SELECT 1 FROM credential WHERE id = ? AND credential_version = ? AND totp_secret_protected IS NOT NULL)`,
		s.now().Unix(), id, CodeVerifier(code), id, version)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// RemainingCodes zählt die unverbrauchten Codes.
func (s *Store) RemainingCodes(ctx context.Context, id int64) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM recovery_code WHERE credential_id = ? AND consumed_at IS NULL`, id).Scan(&n)
	return n, err
}

// Reset ist der Kern des Root-Notfallbefehls (SPEC.md 7.3): neues
// Initialpasswort, Erstwechselpflicht, Faktor und Codes entfernt, Version
// erhöht (alle Sitzungen ungültig). Fehlt der Zugang, wird er angelegt.
func (s *Store) Reset(ctx context.Context, username, hash string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := s.now().Unix()
	res, err := tx.ExecContext(ctx, `UPDATE credential SET password_hash = ?, must_change = 1, totp_secret_protected = NULL,
		last_accepted_step = NULL, credential_version = credential_version + 1, updated_at = ? WHERE username = ?`, hash, now, username)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO credential (username, password_hash, must_change, credential_version, created_at, updated_at)
			VALUES (?, ?, 1, 1, ?, ?)`, username, hash, now, now); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM recovery_code WHERE credential_id = (SELECT id FROM credential WHERE username = ?)`, username); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) bump(ctx context.Context, id, version int64, set string, args ...any) (int64, error) {
	args = append(args, s.now().Unix(), id, version)
	res, err := s.db.ExecContext(ctx, `UPDATE credential SET `+set+`, credential_version = credential_version + 1, updated_at = ?
		WHERE id = ? AND credential_version = ?`, args...)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return 0, ErrChanged
	}
	return version + 1, nil
}
