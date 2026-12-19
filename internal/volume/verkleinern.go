package volume

// Verkleinern eines Volumes (Entscheidung v2.1): Beim Update schrumpfen
// Volumes in der alten Standardgröße auf die neue, wenn nur wenig belegt
// ist. Ein ext4-Dateisystem lässt sich nur ausgehängt verkleinern; der
// Aufrufer hängt es dafür aus und danach wieder ein. Prüfung (e2fsck) und
// resize2fs verweigern ein Verkleinern, das Daten nicht fassen könnte; erst
// nach erfolgreichem resize2fs wird die Datei gekürzt.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// ErrZuVollZumVerkleinern meldet, dass mehr als die erlaubte Menge belegt ist;
// das Volume bleibt unverändert.
var ErrZuVollZumVerkleinern = errors.New("Volume ist zu voll zum Verkleinern")

// Fsbelegt liest die im Dateisystem der (ausgehängten) Volumedatei belegten
// Bytes aus dem Superblock (dumpe2fs -h).
func Fsbelegt(ctx context.Context, image string) (uint64, error) {
	out, err := sysx.Output(ctx, sysx.Cmd{Prog: "dumpe2fs", Args: []string{"-h", image}, Timeout: time.Minute})
	if err != nil {
		return 0, err
	}
	return fsbelegtAus(string(out))
}

func fsbelegtAus(dump string) (uint64, error) {
	werte := map[string]uint64{}
	for _, z := range strings.Split(dump, "\n") {
		k, v, ok := strings.Cut(z, ":")
		if !ok {
			continue
		}
		switch k = strings.TrimSpace(k); k {
		case "Block count", "Free blocks", "Block size":
			n, err := strconv.ParseUint(strings.TrimSpace(v), 10, 64)
			if err != nil {
				return 0, fmt.Errorf("dumpe2fs: %s unlesbar", k)
			}
			werte[k] = n
		}
	}
	bc, fb, bs := werte["Block count"], werte["Free blocks"], werte["Block size"]
	if bc == 0 || bs == 0 || fb > bc {
		return 0, errors.New("dumpe2fs: Superblock unvollständig")
	}
	return (bc - fb) * bs, nil
}

// Verkleinern schrumpft Datei und Dateisystem auf ziel Bytes, wenn höchstens
// maxBelegt Bytes belegt sind. aus hängt das Volume aus (Dienste stoppen,
// Mount stoppen), ein hängt es wieder ein; ein läuft immer, auch nach einem
// Fehler. Ergebnis: ob verkleinert wurde.
func (v Volume) Verkleinern(ctx context.Context, ziel, maxBelegt uint64, aus, ein func() error) (verkleinert bool, err error) {
	b, err := LeseBelegung(v.Image)
	if err != nil {
		return false, err
	}
	if b.Groesse <= ziel {
		return false, nil
	}
	if err := aus(); err != nil {
		ein()
		return false, fmt.Errorf("%s-Volume nicht aushängbar: %w", v.Name, err)
	}
	defer func() {
		if e := ein(); e != nil && err == nil {
			err = fmt.Errorf("%s-Volume nach dem Verkleinern nicht einhängbar: %w", v.Name, e)
		}
	}()
	// e2fsck: 0 = sauber, 1 = Fehler behoben; alles andere bricht ab.
	r, err := sysx.Run(ctx, sysx.Cmd{Prog: "e2fsck", Args: []string{"-f", "-p", v.Image}, Timeout: 10 * time.Minute})
	if err != nil && r.ExitCode != 1 {
		return false, fmt.Errorf("Dateisystemprüfung vor dem Verkleinern: Exitcode %d", r.ExitCode)
	}
	belegt, err := Fsbelegt(ctx, v.Image)
	if err != nil {
		return false, err
	}
	if belegt > maxBelegt {
		return false, fmt.Errorf("%w: %d MB belegt, höchstens %d MB", ErrZuVollZumVerkleinern, belegt/1_000_000, maxBelegt/1_000_000)
	}
	// resize2fs rechnet in KiB; das Dateisystem endet so innerhalb von ziel.
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "resize2fs", Args: []string{v.Image, fmt.Sprintf("%dK", ziel/1024)}, Timeout: 30 * time.Minute}); err != nil {
		return false, fmt.Errorf("resize2fs: %w", err)
	}
	if err := os.Truncate(v.Image, int64(ziel)); err != nil {
		// Das Dateisystem ist schon kleiner als die Datei: unschädlich, das
		// Volume bleibt nutzbar.
		return false, err
	}
	if nb, err := LeseBelegung(v.Image); err != nil || !nb.Vollstaendig() {
		if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "fallocate", Args: []string{"--keep-size", "-l", fmt.Sprint(ziel), v.Image}, Timeout: 10 * time.Minute}); err != nil {
			return true, fmt.Errorf("Volume nach dem Verkleinern nicht nachbelegbar: %w", err)
		}
	}
	return true, nil
}
