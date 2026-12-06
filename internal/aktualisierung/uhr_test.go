package aktualisierung

import (
	"context"
	"errors"
	"testing"
	"time"
)

type schritteZaehler struct{ herz int }

func (s *schritteZaehler) Schritt(int) {}
func (s *schritteZaehler) Herzschlag() { s.herz++ }

// Kurz nach einem Neustart ist chrony noch nicht synchronisiert: das Update
// wartet mit Lebenszeichen und läuft weiter, sobald die Uhr stimmt.
func TestUhrAbwartenNachStart(t *testing.T) {
	UhrWartezeit, UhrTakt = time.Second, time.Millisecond
	n := 0
	u := &Updater{Uhr: func(context.Context) (float64, error) {
		if n++; n < 3 {
			return 0, errors.New("chrony ist nicht synchronisiert")
		}
		return 0.02, nil
	}}
	fp := &schritteZaehler{}
	if !u.uhrAbwarten(context.Background(), fp) || n != 3 || fp.herz != 2 {
		t.Fatalf("ok erwartet nach drei Abfragen, n=%d herz=%d", n, fp.herz)
	}
}

// Bleibt die Uhr unsynchronisiert oder weicht zu stark ab, stellt sich das
// Update zurück, ohne Dienste anzuhalten.
func TestUhrAbwartenZurueckstellen(t *testing.T) {
	UhrWartezeit, UhrTakt = 20*time.Millisecond, time.Millisecond
	for _, uhr := range []func(context.Context) (float64, error){
		func(context.Context) (float64, error) { return 0, errors.New("nicht synchronisiert") },
		func(context.Context) (float64, error) { return 5, nil },
	} {
		u := &Updater{Uhr: uhr}
		if u.uhrAbwarten(context.Background(), &schritteZaehler{}) {
			t.Fatal("Zurückstellen erwartet")
		}
	}
	if !(&Updater{}).uhrAbwarten(context.Background(), &schritteZaehler{}) {
		t.Fatal("ohne Uhr keine Prüfung")
	}
}
