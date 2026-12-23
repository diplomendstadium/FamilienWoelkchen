package install

import (
	"os"
	"path/filepath"
	"testing"
)

// Audit v2.3, N-10: Die Datei für Initialpasswörter gehört danach nur root.
func TestZugangsdatenDatei(t *testing.T) {
	p := filepath.Join(t.TempDir(), "zugangsdaten.txt")
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := zugangsdatenFDPruefen(int(f.Fd())); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(p); st.Mode().Perm() != 0o600 {
		t.Errorf("Rechte %v", st.Mode())
	}
	if _, err := f.WriteString("noch offen"); err != nil {
		t.Error(err)
	}
	r, w, _ := os.Pipe()
	defer r.Close()
	defer w.Close()
	if err := zugangsdatenSchuetzen(w); err != nil {
		t.Error("Pipe abgelehnt:", err)
	}
	os.Link(p, p+"2")
	null, _ := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	defer null.Close()
	for _, x := range []*os.File{f, null} {
		if err := zugangsdatenSchuetzen(x); err == nil {
			t.Errorf("%s angenommen", x.Name())
		}
	}
}
