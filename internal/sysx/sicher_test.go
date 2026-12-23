package sysx

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func modus(t *testing.T, p string) os.FileMode {
	t.Helper()
	st, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	return st.Mode().Perm()
}

// Audit v2.3, K-1 und E-1: Ein ausgetauschter Pfad darf weder Rechte noch
// Inhalt eines fremden Ziels ändern.
func TestSichereZugriffeFolgenKeinemSymlink(t *testing.T) {
	d := t.TempDir()
	uid, gid := os.Getuid(), os.Getgid()
	opfer := filepath.Join(d, "opfer")
	os.Mkdir(opfer, 0o755)
	datei := filepath.Join(opfer, "geheim")
	os.WriteFile(datei, []byte("x"), 0o600)

	link := filepath.Join(d, "ablage")
	os.Symlink(opfer, link)
	// Dienstverzeichnis: Gruppe darf schreiben, also nicht vertrauenswürdig.
	os.Chmod(d, 0o770)
	if err := OrdnerSicher(link, 0o700, uid, gid); !errors.Is(err, ErrUnsichererPfad) {
		t.Fatalf("Symlink als Ziel: %v", err)
	}
	if err := OrdnerSicher(filepath.Join(link, "neu"), 0o700, uid, gid); !errors.Is(err, ErrUnsichererPfad) {
		t.Fatalf("Symlink als Elternteil: %v", err)
	}
	if modus(t, opfer) != 0o755 {
		t.Fatal("Rechte des Ziels geändert")
	}
	dl := filepath.Join(d, "postfaecher")
	os.Symlink(datei, dl)
	if err := DateiRechte(dl, 0o640, uid, gid); !errors.Is(err, ErrUnsichererPfad) {
		t.Fatalf("Datei-Symlink: %v", err)
	}
	if modus(t, datei) != 0o600 {
		t.Fatal("Rechte der Zieldatei geändert")
	}
}

func TestSichereZugriffeSonderfaelle(t *testing.T) {
	d := t.TempDir()
	uid, gid := os.Getuid(), os.Getgid()
	os.Chmod(d, 0o755)
	// Vom Betreiber gesetzter Symlink in einem nur für root beschreibbaren
	// Verzeichnis (hier: eigenes Konto) bleibt erlaubt, auch als Elternteil.
	os.Mkdir(filepath.Join(d, "platte"), 0o755)
	os.Symlink(filepath.Join(d, "platte"), filepath.Join(d, "srv"))
	neu := filepath.Join(d, "srv", "a", "b")
	if err := OrdnerSicher(neu, 0o750|os.ModeSetgid, uid, gid); err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(neu)
	if st.Mode().Perm() != 0o750 || st.Mode()&os.ModeSetgid == 0 {
		t.Fatalf("Modus %v", st.Mode())
	}
	f := filepath.Join(d, "datei")
	os.WriteFile(f, nil, 0o600)
	if err := DateiRechte(f, 0o640, uid, gid); err != nil || modus(t, f) != 0o640 {
		t.Fatal(err)
	}
	os.Link(f, f+"2")
	if err := DateiRechte(f, 0o600, uid, gid); !errors.Is(err, ErrUnsichererPfad) {
		t.Fatalf("Hardlink: %v", err)
	}
	pipe := filepath.Join(d, "pipe")
	syscall.Mkfifo(pipe, 0o600)
	if err := DateiRechte(pipe, 0o600, uid, gid); !errors.Is(err, ErrUnsichererPfad) {
		t.Fatalf("FIFO: %v", err)
	}
	if err := OrdnerSicher(f+"2/x", 0o700, uid, gid); !errors.Is(err, ErrUnsichererPfad) {
		t.Fatalf("Datei als Elternteil: %v", err)
	}
	if _, err := OrdnerOeffnen(filepath.Join(d, "fehlt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("fehlend: %v", err)
	}
	if _, err := OrdnerOeffnen(d + "/../x"); !errors.Is(err, ErrUnsichererPfad) {
		t.Fatalf("nicht bereinigt: %v", err)
	}
	o, err := OrdnerOeffnen(d)
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	if _, err := DateiNeuIn(o, "datei", 0o600); !errors.Is(err, os.ErrExist) {
		t.Fatalf("vorhanden: %v", err)
	}
	os.Symlink(f, filepath.Join(d, "l"))
	if err := EntfernenIn(o, "l"); err != nil || modus(t, f) == 0 {
		t.Fatal(err)
	}
}
