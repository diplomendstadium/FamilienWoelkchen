package etherpad

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

func TestSteuerung(t *testing.T) {
	d := t.TempDir()
	var aufrufe []string
	fehlStart := false
	s := Steuerung{SperreDatei: filepath.Join(d, "sperre"), CaddySperre: filepath.Join(d, "etherpad.caddy"),
		Run: func(_ context.Context, c sysx.Cmd) (sysx.Result, error) {
			aufrufe = append(aufrufe, strings.Join(c.Args, " "))
			if fehlStart && c.Args[0] == "start" {
				return sysx.Result{ExitCode: 1}, nil
			}
			return sysx.Result{}, nil
		}}
	lies := func(p string) string { b, _ := os.ReadFile(p); return string(b) }
	ctx := context.Background()

	if err := s.Anwenden(ctx, Offen, KeineNeuen); err != nil || lies(s.SperreDatei) != "keine-neuen\n" {
		t.Fatal(err, lies(s.SperreDatei))
	}
	if err := s.Anwenden(ctx, KeineNeuen, Schreibsperre); err != nil || lies(s.SperreDatei) != "schreibsperre\n" {
		t.Fatal(err)
	}
	aufrufe = nil
	if err := s.Anwenden(ctx, Schreibsperre, Angehalten); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(lies(s.CaddySperre), "503") || strings.Join(aufrufe, ";") != "reload caddy.service;stop "+Unit {
		t.Fatal(aufrufe)
	}
	// Start scheitert: Caddy bleibt geschlossen.
	fehlStart = true
	aufrufe = nil
	if err := s.Anwenden(ctx, Angehalten, Schreibsperre); err == nil || !strings.Contains(lies(s.CaddySperre), "503") {
		t.Fatal("Caddy nach gescheitertem Start geöffnet")
	}
	fehlStart = false
	aufrufe = nil
	if err := s.Anwenden(ctx, Angehalten, Offen); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(lies(s.CaddySperre), "503") || strings.Join(aufrufe, ";") != "start "+Unit+";reload caddy.service" || lies(s.SperreDatei) != "offen\n" {
		t.Fatal(aufrufe, lies(s.SperreDatei))
	}
}
