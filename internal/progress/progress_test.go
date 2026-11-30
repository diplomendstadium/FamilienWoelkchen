package progress

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestStructuredEvents(t *testing.T) {
	var b bytes.Buffer
	d := New("Test", []Step{{Name: "a"}, {Name: "b"}}, Options{Out: &b, ForceNonInteractive: true})
	d.Start()
	d.Begin(0, "eins")
	d.Println("Hilfe bleibt lesbar")
	d.Begin(1, "zwei")
	d.Finish(true, "fertig")
	lines := strings.Split(strings.TrimSpace(b.String()), "\n")
	if len(lines) != 5 {
		t.Fatalf("%d Zeilen: %s", len(lines), b.String())
	}
	for _, l := range lines {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("keine JSON-Zeile: %s", l)
		}
		if _, ok := m["verstrichen_s"]; !ok {
			t.Fatalf("ohne verstrichene Zeit: %s", l)
		}
	}
	if strings.Contains(b.String(), "\r") || strings.Contains(b.String(), "\033") {
		t.Fatal("Steuerzeichen ohne Terminal")
	}
}

func TestPercentMonotonicAndETA(t *testing.T) {
	now := time.Unix(1000, 0)
	d := New("T", []Step{{Name: "a"}, {Name: "b"}, {Name: "c"}}, Options{Out: &bytes.Buffer{}, ForceNonInteractive: true})
	d.now = func() time.Time { return now }
	d.Start()
	d.Begin(1, "")
	p1 := d.percentLocked(now)
	d.Begin(0, "") // rückwärts wird ignoriert
	if d.cur != 1 {
		t.Fatal("Schritt lief rückwärts")
	}
	if p1 < 33 || p1 > 34 {
		t.Fatalf("Prozent %f", p1)
	}
	if eta := d.etaLocked(now); eta != "Restzeit unbekannt" {
		t.Fatalf("ohne Messwerte keine Schätzung: %s", eta)
	}
	d2 := New("T", []Step{{Name: "a", Expected: time.Minute}, {Name: "b", Expected: 3 * time.Minute}}, Options{Out: &bytes.Buffer{}, ForceNonInteractive: true})
	d2.now = func() time.Time { return now }
	d2.Start()
	d2.Begin(0, "")
	if eta := d2.etaLocked(now); !strings.Contains(eta, "Schätzung") || !strings.Contains(eta, "4 Minuten") {
		t.Fatalf("ETA %q", eta)
	}
}

func TestASCIIFallback(t *testing.T) {
	t.Setenv("TERM", "dumb")
	d := New("T", []Step{{Name: "a"}}, Options{Out: &bytes.Buffer{}})
	if !d.ascii || strings.ContainsAny(d.bar(50, 10)+d.spinner(), "█░⠋") {
		t.Fatal("kein ASCII-Fallback")
	}
}

func TestStaleAndSlowNotice(t *testing.T) {
	var b bytes.Buffer
	now := time.Unix(1000, 0)
	d := New("T", []Step{{Name: "lang", Max: time.Minute}}, Options{Out: &b})
	d.tty, d.width = true, 60
	d.now = func() time.Time { return now }
	d.start, d.lastBeat = now, now
	d.Begin(0, "")
	frame := d.frame
	now = now.Add(20 * time.Second)
	d.mu.Lock()
	d.drawLocked()
	d.mu.Unlock()
	if !strings.Contains(b.String(), "Keine Rückmeldung") || d.frame != frame {
		t.Fatalf("kein Hinweis oder Animation bewegt sich ohne Lebenszeichen: %q", b.String())
	}
	d.Heartbeat()
	now = now.Add(2 * time.Minute)
	d.lastBeat = now
	d.mu.Lock()
	d.drawLocked()
	d.mu.Unlock()
	if !strings.Contains(b.String(), "dauert länger als erwartet") {
		t.Fatalf("kein Langsam-Hinweis: %q", b.String())
	}
}
