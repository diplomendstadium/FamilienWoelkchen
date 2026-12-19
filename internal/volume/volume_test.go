package volume

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// Nach einer Vergrößerung nullt der Kernel neue Inode-Tabellen im Hintergrund;
// erst wenn alle Gruppen ITABLE_ZEROED tragen, darf nachbelegt werden.
func TestItabellenOffen(t *testing.T) {
	dump := `Filesystem volume name:   fw-nextcloud
Group 0: (Blocks 0-32767) csum 0x57c1 [ITABLE_ZEROED]
  Primary superblock at 0, Group descriptors at 1-4
Group 437: (Blocks 14319616-14352383) csum 0x1a2b [INODE_UNINIT, BLOCK_UNINIT]
Group 438: (Blocks 14352384-14385151) csum 0x1a2c [INODE_UNINIT, BLOCK_UNINIT, ITABLE_ZEROED]
Group 439: (Blocks 14385152-14404095) csum 0xfb41 [INODE_UNINIT]
`
	if g, o := itabellenOffen(dump); g != 4 || o != 2 {
		t.Fatalf("Gruppen %d, offen %d; erwartet 4 und 2", g, o)
	}
	if g, o := itabellenOffen("dumpe2fs 1.47.2\n"); g != 0 || o != 0 {
		t.Fatalf("ohne Gruppen: %d %d", g, o)
	}
}

func TestFsbelegtAus(t *testing.T) {
	dump := "Block count:              244140\nFree blocks:              200000\nBlock size:               4096\nInode count: 61056\n"
	if b, err := fsbelegtAus(dump); err != nil || b != 44140*4096 {
		t.Fatalf("%d %v", b, err)
	}
	if _, err := fsbelegtAus("Block count: 10\n"); err == nil {
		t.Fatal("unvollständiger Superblock angenommen")
	}
	if _, err := fsbelegtAus("Block count: 10\nFree blocks: 11\nBlock size: 4096\n"); err == nil {
		t.Fatal("mehr freie als vorhandene Blöcke angenommen")
	}
}

// Anlegen, Vergrößern der Datei und Verkleinern mit echten e2fsprogs auf
// einer Datei (ohne Einhängen, ohne root).
func TestAnlegenUndVerkleinern(t *testing.T) {
	for _, p := range []string{"mkfs.ext4", "e2fsck", "resize2fs", "dumpe2fs", "fallocate"} {
		if _, err := sysx.LookPath(p); err != nil {
			t.Skip(p + " fehlt")
		}
	}
	ctx := context.Background()
	dir := t.TempDir()
	v := Volume{Name: "Test", Image: filepath.Join(dir, "daten.img"), Mount: filepath.Join(dir, "m"), Label: "fw-test"}
	neu, err := v.Anlegen(ctx, 64<<20, nil)
	if err != nil || !neu {
		t.Fatalf("Anlegen: %v %v", neu, err)
	}
	if neu, err := v.Anlegen(ctx, 64<<20, nil); err != nil || neu {
		t.Fatalf("zweites Anlegen muss unverändert lassen: %v %v", neu, err)
	}
	var aus, ein int
	af := func() error { aus++; return nil }
	ef := func() error { ein++; return nil }
	// Zu voll: höchstens 1 MB belegt erlaubt, das leere ext4 belegt mehr.
	if ok, err := v.Verkleinern(ctx, 32<<20, 1_000, af, ef); ok || !errors.Is(err, ErrZuVollZumVerkleinern) {
		t.Fatalf("zu voll: %v %v", ok, err)
	}
	if b, _ := v.Belegung(); b.Groesse != 64<<20 {
		t.Fatalf("Größe nach abgelehntem Verkleinern %d", b.Groesse)
	}
	if ok, err := v.Verkleinern(ctx, 32<<20, 16<<20, af, ef); !ok || err != nil {
		t.Fatalf("Verkleinern: %v %v", ok, err)
	}
	b, _ := v.Belegung()
	if b.Groesse != 32<<20 || !b.Vollstaendig() {
		t.Fatalf("nach dem Verkleinern: %+v", b)
	}
	if r, err := sysx.Run(ctx, sysx.Cmd{Prog: "e2fsck", Args: []string{"-f", "-n", v.Image}, Timeout: time.Minute}); err != nil {
		t.Fatalf("Dateisystem nach dem Verkleinern fehlerhaft: %d %s", r.ExitCode, r.Stdout)
	}
	if aus != 2 || ein != 2 {
		t.Fatalf("aus %d, ein %d", aus, ein)
	}
	// Schon klein genug: nichts tun, nicht aushängen.
	if ok, err := v.Verkleinern(ctx, 32<<20, 16<<20, af, ef); ok || err != nil || aus != 2 {
		t.Fatalf("ohne Bedarf: %v %v %d", ok, err, aus)
	}
}
