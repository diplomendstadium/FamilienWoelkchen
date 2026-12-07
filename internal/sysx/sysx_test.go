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
