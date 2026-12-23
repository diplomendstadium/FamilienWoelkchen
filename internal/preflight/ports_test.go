package preflight

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// fakeProc legt einen Prozess mit Namen und offenen Sockets an.
func fakeProc(t *testing.T, root, pid, comm string, inodes ...string) {
	t.Helper()
	fd := filepath.Join(root, pid, "fd")
	if err := os.MkdirAll(fd, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, pid, "comm"), []byte(comm+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for i, in := range inodes {
		if err := os.Symlink("socket:["+in+"]", filepath.Join(fd, string(rune('3'+i)))); err != nil {
			t.Fatal(err)
		}
	}
}

// Laborbefund v2.3: Postfix-Kindprozesse (smtpd) erben den lauschenden
// Socket; liegt ihre PID im Verzeichnis vor der von „master“, galt Port 25
// als fremd belegt und das Update scheiterte an der Vorprüfung.
func TestProzesseFuerInode(t *testing.T) {
	root := t.TempDir()
	old := procRoot
	procRoot = root
	t.Cleanup(func() { procRoot = old })
	fakeProc(t, root, "11508", "smtpd", "25")
	fakeProc(t, root, "11510", "smtpd", "25", "465")
	fakeProc(t, root, "993", "master", "25", "465")
	fakeProc(t, root, "787", "dovecot", "993")
	fakeProc(t, root, "2001", "fremd", "8080")

	if got := prozesseFuerInode("25"); !reflect.DeepEqual(got, []string{"master", "smtpd"}) {
		t.Fatalf("Port 25: %v", got)
	}
	if got := prozesseFuerInode("51820"); len(got) != 0 {
		t.Fatalf("Kernel-Socket: %v", got)
	}
	if !haeltSocket(prozesseFuerInode("465"), eigenerMailProzess) {
		t.Fatal("smtpd neben master gilt nicht als eigener Maildienst")
	}
	if haeltSocket(prozesseFuerInode("8080"), eigenerMailProzess) || haeltSocket(prozesseFuerInode("8080"), ownProcess) {
		t.Fatal("fremder Prozess gilt als eigen")
	}
	if haeltSocket(nil, ownProcess) {
		t.Fatal("leere Liste gilt als eigen")
	}
}
