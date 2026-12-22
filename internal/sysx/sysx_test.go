package sysx

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

func TestWriteBackupRestore(t *testing.T) {
	d := t.TempDir()
	bk := filepath.Join(d, "sicherung")
	p := filepath.Join(d, "etc.conf")
	uid, gid := os.Getuid(), os.Getgid()
	os.WriteFile(p, []byte("original"), 0o644)
	if err := BackupOnce(p, bk); err != nil {
		t.Fatal(err)
	}
	if ch, err := WriteFileAtomic(p, []byte("neu"), 0o644, uid, gid); err != nil || !ch {
		t.Fatal(ch, err)
	}
	if ch, _ := WriteFileAtomic(p, []byte("neu"), 0o644, uid, gid); ch {
		t.Fatal("unveränderte Datei neu geschrieben")
	}
	BackupOnce(p, bk) // zweite Sicherung überschreibt den Ursprung nicht
	if err := RestoreBackup(p, bk); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "original" {
		t.Fatalf("%q", b)
	}
	// Fehlende Datei: Rücknahme entfernt sie wieder.
	q := filepath.Join(d, "neu.conf")
	BackupOnce(q, bk)
	WriteFileAtomic(q, []byte("x"), 0o600, uid, gid)
	RestoreBackup(q, bk)
	if _, err := os.Stat(q); !os.IsNotExist(err) {
		t.Fatal("Datei nicht entfernt")
	}
	// Symlink am Ziel wird ersetzt, nicht verfolgt.
	target := filepath.Join(d, "ziel")
	os.WriteFile(target, []byte("geheim"), 0o600)
	l := filepath.Join(d, "link")
	os.Symlink(target, l)
	WriteFileAtomic(l, []byte("x"), 0o644, uid, gid)
	if b, _ := os.ReadFile(target); string(b) != "geheim" {
		t.Fatal("Symlink verfolgt")
	}
}

func TestRunFixedPathAndTimeout(t *testing.T) {
	if _, err := Run(context.Background(), Cmd{Prog: "../bin/sh"}); err == nil {
		t.Fatal("relativer Pfad angenommen")
	}
	beats := 0
	r, err := Run(context.Background(), Cmd{Prog: "sleep", Args: []string{"1"}, Beat: func() { beats++ }})
	if err != nil || r.ExitCode != 0 || beats < 2 {
		t.Fatalf("%v %v %d", r, err, beats)
	}
	if _, err := Run(context.Background(), Cmd{Prog: "sleep", Args: []string{"5"}, Timeout: 300 * time.Millisecond}); err == nil {
		t.Fatal("Zeitgrenze nicht wirksam")
	}
}

func TestWriteReaderAtomic(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "gross.bin")
	os.WriteFile(p, []byte("alt"), 0o644)
	n, err := WriteReaderAtomic(p, strings.NewReader("neuer Inhalt"), 0o600, os.Getuid(), os.Getgid())
	if err != nil || n != int64(len("neuer Inhalt")) {
		t.Fatal(n, err)
	}
	b, _ := os.ReadFile(p)
	st, _ := os.Stat(p)
	if string(b) != "neuer Inhalt" || st.Mode().Perm() != 0o600 {
		t.Fatalf("%q %o", b, st.Mode().Perm())
	}
	// Lesefehler: Ziel bleibt unverändert, keine temporäre Datei bleibt liegen.
	if _, err := WriteReaderAtomic(p, iotest.ErrReader(errors.New("kaputt")), 0o600, os.Getuid(), os.Getgid()); err == nil {
		t.Fatal("Lesefehler nicht gemeldet")
	}
	if b, _ := os.ReadFile(p); string(b) != "neuer Inhalt" {
		t.Fatalf("Ziel verändert: %q", b)
	}
	if es, _ := os.ReadDir(d); len(es) != 1 {
		t.Fatalf("Reste: %v", es)
	}
}

// TestAusgabeUndSuche deckt die Wege ab, die sonst nur zufällig (je nach
// Umgebung und Zeitpunkt) durchlaufen werden, damit die Abdeckungs-Sperrklinke
// nicht schwankt.
func TestAusgabeUndSuche(t *testing.T) {
	ctx := context.Background()
	out, err := Output(ctx, Cmd{Prog: "sh", Args: []string{"-c", "printf hallo"}})
	if err != nil || string(out) != "hallo" {
		t.Fatalf("%q %v", out, err)
	}
	_, err = Output(ctx, Cmd{Prog: "sh", Args: []string{"-c", "echo kaputt >&2; exit 3"}})
	if err == nil || !strings.Contains(err.Error(), "Code 3") || !strings.Contains(err.Error(), "kaputt") {
		t.Fatalf("Fehlerfall: %v", err)
	}
	if _, err := Output(ctx, Cmd{Prog: "gibtesnicht-fw"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("fehlendes Programm: %v", err)
	}
	r, err := Run(ctx, Cmd{Prog: "sh", Args: []string{"-c", "printf 0123456789; printf abcdefgh >&2"}, MaxOutput: 4})
	if err != nil || string(r.Stdout) != "0123" || string(r.Stderr) != "abcd" {
		t.Fatalf("Begrenzung: %q %q %v", r.Stdout, r.Stderr, err)
	}
	// Viel Ausgabe in vielen Schreibvorgängen: die Grenze hält, der Prozess
	// läuft trotzdem zu Ende (kein Blockieren an einer vollen Pipe).
	r, err = Run(ctx, Cmd{Prog: "sh", Args: []string{"-c", "i=0; while [ $i -lt 2000 ]; do echo 0123456789abcdef; i=$((i+1)); done"}, MaxOutput: 1000})
	if err != nil || r.ExitCode != 0 || len(r.Stdout) != 1000 {
		t.Fatalf("große Ausgabe: %d %d %v", len(r.Stdout), r.ExitCode, err)
	}
	if s := Short([]byte(strings.Repeat("x", 500))); len(s) != 400+len(" …") {
		t.Fatalf("Short: %d", len(s))
	}
	if Short([]byte("  kurz \n")) != "kurz" {
		t.Fatal("Short trimmt nicht")
	}

	sh, err := LookPath("sh")
	if err != nil || !filepath.IsAbs(sh) {
		t.Fatalf("sh: %q %v", sh, err)
	}
	if p, err := LookPath(sh); err != nil || p != sh {
		t.Fatalf("absoluter Pfad: %q %v", p, err)
	}
	if _, err := LookPath(t.TempDir()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Verzeichnis als Programm: %v", err)
	}
	if _, err := LookPath("bin/sh"); err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("Name mit Schrägstrich: %v", err)
	}
	if _, err := LookPath("gibtesnicht-fw"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("fehlt: %v", err)
	}

	if !processAlive(os.Getpid()) {
		t.Fatal("eigener Prozess nicht lebendig")
	}
	if processAlive(-1) {
		t.Fatal("ungültige PID lebendig")
	}
}

func TestTriplett(t *testing.T) {
	if triplett("amd64") != "x86_64-linux-gnu" || triplett("arm64") != "aarch64-linux-gnu" {
		t.Fatal(triplett("arm64"))
	}
}
