package install

// Domain-Abkürzungen (SPEC.md 6.2): Das Caddyfile importiert die Datei
// abkuerzung.Datei. Der Installer legt sie leer an, wenn sie fehlt; den
// Inhalt schreibt der Jobausführer nach der DNS-Prüfung mit
// AbkuerzungenSchreiben.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/abkuerzung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// AbkuerzungenDatei ist im Test ersetzbar.
var AbkuerzungenDatei = abkuerzung.Datei

// caddyPruefenUndLaden prüft das Caddyfile und lädt Caddy neu (im Test ersetzbar).
var caddyPruefenUndLaden = func(ctx context.Context) error {
	r, err := sysx.Run(ctx, sysx.Cmd{Prog: "caddy", Args: []string{"validate", "--config", "/etc/caddy/Caddyfile", "--adapter", "caddyfile"}, Timeout: 2 * time.Minute})
	if err != nil {
		return err
	}
	if r.ExitCode != 0 {
		return errors.New("Caddy-Konfiguration ungültig: " + sysx.Short(r.Stderr))
	}
	r, err = sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reload", "caddy.service"}, Timeout: 2 * time.Minute})
	if err != nil {
		return err
	}
	if r.ExitCode != 0 {
		return errors.New("Caddy nicht neu geladen: " + sysx.Short(r.Stderr))
	}
	return nil
}

// abkuerzungenAnlegen legt die importierte Datei leer an, falls sie fehlt.
func abkuerzungenAnlegen() error {
	if _, err := os.Stat(AbkuerzungenDatei); errors.Is(err, os.ErrNotExist) {
		_, err := put(AbkuerzungenDatei, []byte(abkuerzung.Leer), 0o644)
		return err
	}
	return nil
}

// AbkuerzungenSchreiben ersetzt die Weiterleitungen, prüft das Caddyfile
// und lädt Caddy neu. Scheitert das, gilt wieder der vorherige Inhalt.
func AbkuerzungenSchreiben(ctx context.Context, text string) (bool, error) {
	alt, err := os.ReadFile(AbkuerzungenDatei)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if err == nil && bytes.Equal(alt, []byte(text)) {
		return false, nil
	}
	if _, err := sysx.WriteFileAtomic(AbkuerzungenDatei, []byte(text), 0o644, os.Getuid(), os.Getgid()); err != nil {
		return false, err
	}
	if err := caddyPruefenUndLaden(ctx); err != nil {
		if alt == nil {
			alt = []byte(abkuerzung.Leer)
		}
		sysx.WriteFileAtomic(AbkuerzungenDatei, alt, 0o644, os.Getuid(), os.Getgid())
		caddyPruefenUndLaden(context.Background())
		return false, fmt.Errorf("Domain-Abkürzungen: %w", err)
	}
	return true, nil
}
