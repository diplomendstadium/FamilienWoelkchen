package install

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/abkuerzung"
)

// Lehnt Caddy die neuen Weiterleitungen ab, gilt wieder der alte Inhalt.
func TestAbkuerzungenSchreiben(t *testing.T) {
	altDatei, altLaden := AbkuerzungenDatei, caddyPruefenUndLaden
	defer func() { AbkuerzungenDatei, caddyPruefenUndLaden = altDatei, altLaden }()
	AbkuerzungenDatei = filepath.Join(t.TempDir(), "abkuerzungen.caddy")
	os.WriteFile(AbkuerzungenDatei, []byte(abkuerzung.Leer), 0o644)
	laeufe := 0
	var fehler error
	caddyPruefenUndLaden = func(context.Context) error { laeufe++; return fehler }
	ctx := context.Background()
	if ch, err := AbkuerzungenSchreiben(ctx, abkuerzung.Leer); ch || err != nil || laeufe != 0 {
		t.Fatal("unveränderter Inhalt neu geladen")
	}
	if ch, err := AbkuerzungenSchreiben(ctx, "neu\n"); !ch || err != nil || laeufe != 1 {
		t.Fatal(ch, err)
	}
	fehler = errors.New("ungültig")
	if _, err := AbkuerzungenSchreiben(ctx, "kaputt\n"); err == nil {
		t.Fatal("Fehler verschluckt")
	}
	if b, _ := os.ReadFile(AbkuerzungenDatei); string(b) != "neu\n" {
		t.Fatalf("alter Inhalt nicht zurück: %q", b)
	}
}
