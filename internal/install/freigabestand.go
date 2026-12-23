package install

import (
	"context"
	"database/sql"
	"errors"
	"os"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
)

// hoechsteFreigabe liest die höchste je authentifizierte Freigabe aus dem
// Betriebsspeicher, ohne ihn zu ändern oder zu migrieren. Ohne Betriebsspeicher
// oder Eintrag ist sie null.
func hoechsteFreigabe(ctx context.Context, pfad string) (version.Version, string, error) {
	var null version.Version
	if _, err := os.Stat(pfad); errors.Is(err, os.ErrNotExist) {
		return null, "", nil
	}
	db, err := sql.Open("sqlite", "file:"+pfad+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return null, "", err
	}
	defer db.Close()
	var v, sha string
	err = db.QueryRowContext(ctx, `SELECT highest_authenticated_version, highest_manifest_sha256 FROM release_state WHERE id = 1`).Scan(&v, &sha)
	if errors.Is(err, sql.ErrNoRows) {
		return null, "", nil
	}
	if err != nil {
		return null, "", err
	}
	h, err := version.Parse(v)
	return h, sha, err
}
