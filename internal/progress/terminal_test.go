package progress

import (
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// pty öffnet ein Pseudoterminal; lesen liefert alles bis zum Schließen.
func pty(t *testing.T) (tty *os.File, lesen func() string) {
	t.Helper()
	t.Setenv("TERM", "xterm")
	t.Setenv("LC_ALL", "C.UTF-8")
	m, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Skip("kein Pseudoterminal:", err)
	}
	if err := unix.IoctlSetPointerInt(int(m.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		t.Skip(err)
	}
	n, err := unix.IoctlGetInt(int(m.Fd()), unix.TIOCGPTN)
	if err != nil {
		t.Skip(err)
	}
	s, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Skip(err)
	}
	unix.IoctlSetWinsize(int(s.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: 24, Col: 120})
	aus := make(chan string, 1)
	go func() { b, _ := io.ReadAll(m); aus <- string(b) }()
	return s, func() string { s.Close(); r := <-aus; m.Close(); return r }
}

// Terminalanzeige: Tätigkeit, Teilfortschritt, Pause und Abschluss (Audit
// v2.3, M-18).
func TestTerminal(t *testing.T) {
	f, lesen := pty(t)
	d := New("Probe", []Step{{Name: "Eins"}, {Name: "Zwei"}}, Options{Out: f})
	if !d.Interactive() || d.width != 120 {
		t.Fatal("Terminal nicht erkannt", d.width)
	}
	d.Start()
	d.Begin(0, "Beginn")
	d.Activity("Pakete laden")
	d.Sub(3, 10, "Dateien")
	d.Sub(1, 10, "Dateien") // nie rückwärts
	d.mu.Lock()
	if d.sub.done != 3 {
		t.Errorf("Teilfortschritt %d", d.sub.done)
	}
	d.mu.Unlock()
	d.Pause()
	d.Pause()
	fmt.Fprint(f, "DIALOG[")
	d.Activity("während der Pause")
	time.Sleep(450 * time.Millisecond) // zwei Takte der Anzeige
	fmt.Fprint(f, "]")
	d.Resume()
	d.Println("Hinweis dazwischen")
	d.Begin(1, "")
	d.Finish(true, "fertig")
	d.Finish(false, "zählt nicht")
	s := lesen()
	for _, want := range []string{"Schritt 1 von 2: Pakete laden", "(3", "von 10", "DIALOG[]", "während der Pause", "Hinweis dazwischen\r\n",
		"100 % Schritt 2 von 2", "Erfolgreich abgeschlossen nach"} {
		if !strings.Contains(s, want) {
			t.Errorf("%q fehlt in %q", want, s)
		}
	}
	if strings.Contains(s, "zählt nicht") {
		t.Error("zweimal beendet")
	}
}

func TestTerminalAbbruch(t *testing.T) {
	f, lesen := pty(t)
	d := New("Probe", []Step{{Name: "Eins"}}, Options{Out: f})
	d.Start()
	d.Begin(0, "")
	d.Finish(false, "Strg+C")
	if s := lesen(); !strings.Contains(s, "Abgebrochen nach") || strings.Contains(s, "100 %") {
		t.Errorf("%q", s)
	}
	// In eine Datei: strukturierte Ereignisse statt Animation.
	p, _ := os.CreateTemp(t.TempDir(), "x")
	defer p.Close()
	if New("Probe", nil, Options{Out: p}).Interactive() {
		t.Error("Datei als Terminal erkannt")
	}
}
