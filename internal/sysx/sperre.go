package sysx

import (
	"os"
	"syscall"
)

// Sperren nimmt eine Sperrdatei (flock) unter /run. ok ist false, wenn ein
// anderer Prozess sie hält. Endet der Prozess, gibt der Kernel sie frei.
func Sperren(pfad string) (frei func(), ok bool, err error) {
	f, err := os.OpenFile(pfad, os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, false, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if err == syscall.EWOULDBLOCK {
			return nil, false, nil
		}
		return nil, false, err
	}
	return func() { f.Close() }, true, nil
}
