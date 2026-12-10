package install

import (
	"archive/tar"
	"compress/gzip"
	"crypto/rand"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Updates laufen im Jobausführer der installierten Version, bis v1.4 mit MemoryHigh=192M ohne Swap. Wer dort große
// Freigabedateien ganz in den Speicher liest, wird vom Kernel bis zum
// Stillstand gedrosselt (Laborabnahme v1.2, v1.0 → v1.2). Die Freigabe wird
// daher gestreamt kopiert.
func TestCopyNoFollowStreamt(t *testing.T) {
	d := t.TempDir()
	src, dst := filepath.Join(d, "bündel.tar.gz"), filepath.Join(d, "kopie.tar.gz")
	f, _ := os.Create(src)
	if _, err := io.CopyN(f, rand.Reader, 48<<20); err != nil {
		t.Fatal(err)
	}
	f.Close()
	var vor, nach runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&vor)
	if err := kopiereOhneSymlink(src, dst, os.Getuid(), os.Getgid()); err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&nach)
	if alloc := nach.TotalAlloc - vor.TotalAlloc; alloc > 4<<20 {
		t.Fatalf("Kopie belegt %d MB statt gestreamt", alloc>>20)
	}
	a, _ := dateiHash(src)
	b, _ := dateiHash(dst)
	if string(a) != string(b) {
		t.Fatal("Kopie weicht ab")
	}
}

func TestProgrammAbweichungenGestreamt(t *testing.T) {
	d := t.TempDir()
	archiv, ver := filepath.Join(d, "programm.tar.gz"), "v9.9"
	verDir := filepath.Join(d, ver)
	inhalt := map[string]string{"bin/familienwoelkchen": "programm", "LICENSE": "lizenz"}
	f, _ := os.Create(archiv)
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for name, text := range inhalt {
		tw.WriteHeader(&tar.Header{Name: "familienwoelkchen-" + ver + "/" + name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(text))})
		tw.Write([]byte(text))
		os.MkdirAll(filepath.Dir(filepath.Join(verDir, name)), 0o755)
		os.WriteFile(filepath.Join(verDir, name), []byte(text), 0o644)
	}
	tw.Close()
	gz.Close()
	f.Close()
	if abw := programmAbweichungen(archiv, verDir, ver); len(abw) != 0 {
		t.Fatalf("unerwartete Abweichungen: %v", abw)
	}
	os.WriteFile(filepath.Join(verDir, "LICENSE"), []byte("lizenZ"), 0o644)
	if abw := programmAbweichungen(archiv, verDir, ver); len(abw) != 1 || abw[0] != filepath.Join(verDir, "LICENSE") {
		t.Fatalf("Abweichung nicht erkannt: %v", abw)
	}
	os.Remove(filepath.Join(verDir, "bin/familienwoelkchen"))
	if abw := programmAbweichungen(archiv, verDir, ver); len(abw) != 2 {
		t.Fatalf("fehlende Datei nicht erkannt: %v", abw)
	}
}
