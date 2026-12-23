package nextcloud

import (
	"context"
	"errors"
	"testing"
)

func TestFortsetzen(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	var frei, zurueck int
	var fehler error
	lauf := func() (bool, error) {
		return fortsetzen(ctx, dir, func(context.Context) error { frei++; return fehler },
			func(_ context.Context, von string) error {
				if von != "32.0.1" {
					t.Errorf("Rücknahme auf %q", von)
				}
				zurueck++
				return fehler
			})
	}
	if war, err := lauf(); war || err != nil {
		t.Fatal("ohne Vermerk", war, err)
	}
	vermerk{Von: "32.0.1", Phase: phaseSichern}.schreiben(dir)
	if war, err := lauf(); !war || err != nil || frei != 1 || zurueck != 0 {
		t.Fatal("vor dem Umschalten", war, err, frei, zurueck)
	}
	if war, _ := lauf(); war {
		t.Fatal("abgeschlossen und doch fortgesetzt")
	}
	vermerk{Von: "32.0.1", Phase: phaseUmschalten}.schreiben(dir)
	fehler = errors.New("MariaDB startet noch")
	for i := range maxVersuche {
		if war, err := lauf(); !war || err == nil {
			t.Fatal(i, war, err)
		}
	}
	if v, _ := leseVermerk(dir); v.Phase != phaseOffen {
		t.Fatalf("Vermerk %+v", v)
	}
	if war, _ := lauf(); war || zurueck != maxVersuche {
		t.Fatal("endlose Rücknahme", zurueck)
	}
}
