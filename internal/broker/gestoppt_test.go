package broker

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/tor"
)

// Die Funktionsprüfung nach Updates überspringt Dienste nicht gewählter
// Komponenten; bis v2.2 zählten sie dort als ausgefallen (Laborbefund v2.3).
func TestAbsichtlichGestoppt(t *testing.T) {
	alt := TorWahlPfad
	t.Cleanup(func() { TorWahlPfad = alt })
	TorWahlPfad = filepath.Join(t.TempDir(), "wahl.json")

	if !AbsichtlichGestoppt(tor.Unit) {
		t.Fatal("Tor nicht gewählt, gilt aber nicht als absichtlich gestoppt")
	}
	if err := os.WriteFile(TorWahlPfad, []byte(`{"gewaehlt":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if AbsichtlichGestoppt(tor.Unit) {
		t.Fatal("gewähltes Tor gilt als absichtlich gestoppt")
	}
	if AbsichtlichGestoppt("caddy.service") {
		t.Fatal("Caddy gilt als absichtlich gestoppt")
	}
}
