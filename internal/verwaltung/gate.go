package verwaltung

import (
	"context"
	"errors"
	"os"
	"runtime/debug"
	"syscall"
	"time"
)

// Argon2Lock ist die gemeinsame Sperrdatei der drei Verwaltungsdienste. Sie
// begrenzt aufwendige Passwortprüfungen auf eine gleichzeitige im ganzen
// System und damit das reservierte Hash-Speicherbudget auf einmal 64 MiB
// (SPEC.md 7.2, 7.5). Die Datei ist root:root 0644; flock funktioniert auch
// auf einem nur lesend geöffneten Deskriptor.
const Argon2Lock = "/run/familienwoelkchen-argon2.lock"

// gateWait ist die längste Wartezeit; danach gibt es keine Warteschlange,
// sondern eine Bitte um einen neuen Versuch.
const gateWait = 3 * time.Second

var errBusy = errors.New("Passwortprüfung ausgelastet")

// gate serialisiert Passwortprüfungen im Prozess und systemweit.
type gate struct {
	local chan struct{}
	path  string
}

func newGate(path string) *gate { return &gate{local: make(chan struct{}, 1), path: path} }

// do führt fn unter beiden Sperren aus und gibt den Speicher danach an das
// System zurück, damit der Dienst im Leerlauf klein bleibt.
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
