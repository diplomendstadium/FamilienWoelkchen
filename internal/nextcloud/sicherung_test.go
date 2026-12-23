package nextcloud

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
)

// Nach einer Wiederherstellung liegt .ocdata im Datenverzeichnis und damit in
// der nächsten Sicherung; auch diese muss sich wiederherstellen lassen
// (Laborbefund v2.4).
func TestDateienZweimalWiederherstellen(t *testing.T) {
	quelle := t.TempDir()
	if err := os.MkdirAll(filepath.Join(quelle, "anna", "files"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(quelle, "anna", "files", "a.txt"), []byte("Inhalt"), 0o640); err != nil {
		t.Fatal(err)
	}
	for runde := 1; runde <= 2; runde++ {
		var tar bytes.Buffer
		if err := sicherung.BaumTar(&tar, quelle, nil, false, 1<<20); err != nil {
			t.Fatal(err)
		}
		ziel := filepath.Join(t.TempDir(), "daten")
		z, err := sicherung.NeuerZielbaum(ziel, 0o750, 0o640, -1, -1)
		if err != nil {
			t.Fatal(err)
		}
		if err := dateienAnlegen(context.Background(), z, &tar); err != nil {
			t.Fatalf("Runde %d: %v", runde, err)
		}
		z.Close()
		if b, err := os.ReadFile(filepath.Join(ziel, "anna", "files", "a.txt")); err != nil || string(b) != "Inhalt" {
			t.Fatalf("Runde %d: Datei fehlt: %v", runde, err)
		}
		if _, err := os.Stat(filepath.Join(ziel, ".ocdata")); err != nil {
			t.Fatalf("Runde %d: %v", runde, err)
		}
		quelle = ziel
	}
}
