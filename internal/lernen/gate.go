package lernen

import (
	"context"
	"errors"
	"os"
	"runtime/debug"
	"syscall"
	"time"
)

// Argon2Lock ist die gemeinsame Sperrdatei aller Passwortberechnungen
// (SPEC.md 7.2): höchstens eine gleichzeitig im ganzen System.
const Argon2Lock = "/run/familienwoelkchen-argon2.lock"

// gateWait ist die längste Wartezeit. Die Lernspiele warten länger als die
// Verwaltung, weil sich eine Klasse oft gleichzeitig anmeldet.
const gateWait = 10 * time.Second

var errBusy = errors.New("Passwortprüfung ausgelastet")

type gate struct {
	local chan struct{}
	path  string
}

func newGate(path string) *gate { return &gate{local: make(chan struct{}, 1), path: path} }

func (g *gate) do(ctx context.Context, fn func()) error {
	ctx, cancel := context.WithTimeout(ctx, gateWait)
	defer cancel()
	select {
	case g.local <- struct{}{}:
	case <-ctx.Done():
		return errBusy
	}
	defer func() { <-g.local }()
	if g.path != "" {
		f, err := os.Open(g.path)
		if err != nil {
			return err
		}
		defer f.Close()
		for {
			err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
			if err == nil {
				break
			}
			if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
				return err
			}
			select {
			case <-ctx.Done():
				return errBusy
			case <-time.After(25 * time.Millisecond):
			}
		}
		defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	}
	fn()
	debug.FreeOSMemory()
	return nil
}
