package mail

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMessePostfach(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, "7", "Maildir")
	for _, f := range []struct {
		pfad string
		n    int
	}{{"cur/1", 100}, {"new/2", 50}, {".Sent/cur/3", 25}, {"dovecot.index", 1000}} {
		p := filepath.Join(md, f.pfad)
		os.MkdirAll(filepath.Dir(p), 0o700)
		os.WriteFile(p, make([]byte, f.n), 0o600)
	}
	b, err := MessePostfach(filepath.Join(dir, "7"))
	if err != nil || b.Bytes != 1175 || b.Mails != 3 {
		t.Errorf("Belegung %+v %v", b, err)
	}
	if b, err := MessePostfach(filepath.Join(dir, "8")); err != nil || b.Bytes != 0 {
		t.Errorf("fehlend %+v %v", b, err)
	}
	for _, s := range []string{"", "0", "-1", "1a", "../1", "1234567890123456789"} {
		if _, ok := GueltigeID(s); ok {
			t.Errorf("ID %q angenommen", s)
		}
	}
	if id, ok := GueltigeID("42"); !ok || id != 42 {
		t.Error("42 abgelehnt")
	}
}

func TestSubmissionBeenden(t *testing.T) {
	proc := t.TempDir()
	for pid, cmd := range map[string]string{
		"2147480001": "smtpd\x00-n\x00submissions\x00-t\x00inet\x00",
		"2147480002": "smtpd\x00-n\x00smtp\x00-t\x00inet\x00",
		"selbst":     "smtpd\x00-n\x00submissions\x00",
	} {
		os.MkdirAll(filepath.Join(proc, pid), 0o700)
		os.WriteFile(filepath.Join(proc, pid, "cmdline"), []byte(cmd), 0o600)
	}
	// Die PIDs gibt es nicht; gezählt wird nur ein erfolgreiches Signal.
	if n := SubmissionBeenden(proc); n != 0 {
		t.Errorf("beendet: %d", n)
	}
}
