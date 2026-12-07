package preflight

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Kurz nach einem Neustart ist chrony noch nicht synchronisiert; die
// Vorprüfung einer bestehenden Installation wartet darauf (Updateweg von v1.0).
func TestUhrAbwarten(t *testing.T) {
	nichtSync := errors.New("chrony ist nicht synchronisiert")
	folge := func(fehlversuche int) func(context.Context) (float64, error) {
		n := 0
		return func(context.Context) (float64, error) {
			n++
			if n <= fehlversuche {
				return 0, nichtSync
			}
			return 0.002, nil
		}
	}
	beats := 0
	beat := func() { beats++ }
	if off, err := uhrAbwarten(context.Background(), folge(3), time.Second, time.Millisecond, beat); err != nil || off != 0.002 || beats != 3 {
		t.Fatalf("nach drei Fehlversuchen: %v %v, %d Lebenszeichen", off, err, beats)
	}
	if _, err := uhrAbwarten(context.Background(), folge(1<<30), 20*time.Millisecond, time.Millisecond, nil); !errors.Is(err, nichtSync) {
		t.Fatalf("nie synchron: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	if _, err := uhrAbwarten(ctx, folge(1<<30), time.Hour, time.Millisecond, nil); err == nil || time.Since(start) > time.Second {
		t.Fatalf("Abbruch nicht beachtet: %v", err)
	}
	if _, err := uhrAbwarten(context.Background(), folge(0), 0, time.Millisecond, nil); err != nil {
		t.Fatalf("sofort synchron: %v", err)
	}
}
