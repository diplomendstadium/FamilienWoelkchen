package sysx

import (
	"context"
	"os"
	"path/filepath"
	"testing"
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
