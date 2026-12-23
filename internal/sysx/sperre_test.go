package sysx

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSperren(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sperre")
	frei, ok, err := Sperren(p)
	if err != nil || !ok {
		t.Fatalf("erste Sperre: %v %v", ok, err)
	}
	if _, ok, err := Sperren(p); ok || err != nil {
		t.Fatalf("zweite Sperre: %v %v", ok, err)
	}
	frei()
	frei, ok, err = Sperren(p)
	if err != nil || !ok {
		t.Fatalf("nach Freigabe: %v %v", ok, err)
	}
	frei()
	link := p + "-link"
	if err := os.Symlink(p, link); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Sperren(link); err == nil {
		t.Error("Symlink als Sperrdatei angenommen")
	}
}
