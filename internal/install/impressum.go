package install

// Impressum der Startseite (SPEC.md 10.1): Der Betreiber pflegt den Text im
// Adminbereich; der Broker speichert ihn im Betriebsspeicher und schreibt die
// statische Seite /impressum/ neu. Installation, Reparatur und Updates
// übernehmen den gespeicherten Text, ohne ihn zu verändern.

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/impressum"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// ImpressumDatei ist die statische Seite.
var ImpressumDatei = filepath.Join(StartseiteDir, "impressum", "index.html")

func renderImpressum(text string) ([]byte, error) {
	return renderStart(startSeite{Titel: "Impressum", Unterseite: true, Absaetze: impressum.Absaetze(text)})
}

// gespeichertesImpressum liest den Text aus dem Betriebsspeicher. Fehlt der
// Speicher (frische Installation), gilt der Standardtext; ist er vorhanden,
// aber nicht lesbar, bricht der Aufrufer ab, statt den Text des Betreibers
// zu überschreiben.
func gespeichertesImpressum() (string, error) {
	if _, err := os.Stat(betriebdb.Path); errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	db, err := betriebdb.Open(betriebdb.Path)
	if err != nil {
		return "", err
	}
	defer db.Close()
	var v string
	err = db.QueryRowContext(context.Background(), `SELECT value FROM setting WHERE key = ?`, impressum.Schluessel).Scan(&v)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	return v, nil
}

// SchreibeImpressum schreibt die statische Seite /impressum/ (Broker, root).
func SchreibeImpressum(text string) error {
	b, err := renderImpressum(text)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(ImpressumDatei), 0o755); err != nil {
		return err
	}
	// Eigene Kennung statt root:root: Der Broker läuft mit der Gruppe
	// fw-broker und ohne CAP_CHOWN; einen Gruppenwechsel verweigert der
	// Kernel (Laborbefund v1.3). Caddy liest die Seite über die Rechte 0644.
	_, err = sysx.WriteFileAtomic(ImpressumDatei, b, 0o644, os.Getuid(), os.Getgid())
	return err
}
