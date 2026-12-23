package sysx

// Dateizugriffe von root in Verzeichnissen, die einem Dienstkonto gehören
// (SPEC.md 3.2: Ein übernommenes Dienstkonto darf nicht zu root führen).
// os.Chown, os.Chmod und os.MkdirAll folgen Symlinks; tauscht der Dienst einen
// Pfadteil aus, änderte root damit fremde Dateien (Audit v2.3, K-1). Die
// Funktionen hier gehen den Pfad Teil für Teil über Deskriptoren und ändern
// Besitzer und Rechte nur am geöffneten Objekt.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// ErrUnsichererPfad: Ein Pfadteil ist ein Symlink, den ein Dienst gesetzt haben
// kann, oder das Ziel hat eine unerwartete Art.
var ErrUnsichererPfad = errors.New("unsicherer Pfad")

func pfadFehler(pfad, grund string) error {
	return fmt.Errorf("%w: %s (%s)", ErrUnsichererPfad, pfad, grund)
}

// nurRoot meldet, ob nur root (oder das eigene Konto) Einträge des
// Verzeichnisses ändern kann.
func nurRoot(st *unix.Stat_t) bool {
	return (st.Uid == 0 || int(st.Uid) == os.Geteuid()) && st.Mode&0o022 == 0
}

// schrittOeffnen öffnet das Unterverzeichnis name von dir. Einem Symlink folgt
// es nur, wenn er in einem Verzeichnis liegt, in das nur root schreibt (etwa
// ein vom Betreiber auf eine zweite Platte gelegtes /srv).
func schrittOeffnen(dir int, name, pfad string) (int, error) {
	const flags = unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC
	fd, err := unix.Openat(dir, name, flags|unix.O_NOFOLLOW, 0)
	if err != unix.ELOOP && err != unix.ENOTDIR {
		return fd, err
	}
	var st, eltern unix.Stat_t
	if err := unix.Fstatat(dir, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return -1, err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFLNK {
		return -1, pfadFehler(pfad, "kein Verzeichnis")
	}
	if err := unix.Fstat(dir, &eltern); err != nil {
		return -1, err
	}
	if !nurRoot(&eltern) {
		return -1, pfadFehler(pfad, "Symlink in einem Dienstverzeichnis")
	}
	return unix.Openat(dir, name, flags, 0)
}

// ordnerOeffnen geht pfad Teil für Teil; anlegen legt fehlende Teile mit modus
// an (die Rechte des letzten setzt der Aufrufer).
func ordnerOeffnen(pfad string, anlegen bool, modus os.FileMode) (*os.File, error) {
	if !filepath.IsAbs(pfad) || filepath.Clean(pfad) != pfad {
		return nil, pfadFehler(pfad, "nicht absolut oder nicht bereinigt")
	}
	fd, err := unix.Open("/", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	for _, teil := range strings.Split(strings.Trim(pfad, "/"), "/") {
		if teil == "" {
			continue
		}
		neu, err := schrittOeffnen(fd, teil, pfad)
		if err == unix.ENOENT && anlegen {
			if err = unix.Mkdirat(fd, teil, uint32(modus.Perm())); err == nil || err == unix.EEXIST {
				neu, err = schrittOeffnen(fd, teil, pfad)
			}
		}
		unix.Close(fd)
		if err != nil {
			if errors.Is(err, ErrUnsichererPfad) {
				return nil, err
			}
			return nil, &os.PathError{Op: "open", Path: pfad, Err: err}
		}
		fd = neu
	}
	return os.NewFile(uintptr(fd), pfad), nil
}

// OrdnerOeffnen öffnet ein vorhandenes Verzeichnis, ohne Symlinks aus
// Dienstverzeichnissen zu folgen.
func OrdnerOeffnen(pfad string) (*os.File, error) { return ordnerOeffnen(pfad, false, 0) }

// OrdnerSicher legt ein Verzeichnis samt fehlender Eltern an und setzt Besitzer
// und Rechte am geöffneten Verzeichnis. uid oder gid -1 lässt sie unverändert.
func OrdnerSicher(pfad string, modus os.FileMode, uid, gid int) error {
	d, err := ordnerOeffnen(pfad, true, modus)
	if err != nil {
		return err
	}
	defer d.Close()
	if err := d.Chown(uid, gid); err != nil {
		return err
	}
	return d.Chmod(modus)
}

// DateiOeffnen öffnet eine vorhandene reguläre Datei zum Lesen. Symlinks,
// Sonderdateien und Dateien mit weiteren Hardlinks sind Fehler.
func DateiOeffnen(pfad string) (*os.File, error) {
	d, err := OrdnerOeffnen(filepath.Dir(pfad))
	if err != nil {
		return nil, err
	}
	defer d.Close()
	return DateiOeffnenIn(d, filepath.Base(pfad))
}

// DateiOeffnenIn ist DateiOeffnen für einen Namen im geöffneten Verzeichnis.
func DateiOeffnenIn(d *os.File, name string) (*os.File, error) {
	pfad := filepath.Join(d.Name(), name)
	if name == "" || name == "." || name == ".." || strings.ContainsRune(name, '/') {
		return nil, pfadFehler(pfad, "ungültiger Name")
	}
	fd, err := unix.Openat(int(d.Fd()), name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err == unix.ELOOP {
		return nil, pfadFehler(pfad, "Symlink")
	}
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: pfad, Err: err}
	}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		unix.Close(fd)
		return nil, err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 {
		unix.Close(fd)
		return nil, pfadFehler(pfad, "keine einfache Datei")
	}
	return os.NewFile(uintptr(fd), pfad), nil
}

// DateiRechte setzt Besitzer und Rechte einer vorhandenen regulären Datei am
// geöffneten Deskriptor.
func DateiRechte(pfad string, modus os.FileMode, uid, gid int) error {
	f, err := DateiOeffnen(pfad)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := f.Chown(uid, gid); err != nil {
		return err
	}
	return f.Chmod(modus)
}

// DateiNeuIn legt eine neue Datei im geöffneten Verzeichnis an (O_EXCL).
func DateiNeuIn(d *os.File, name string, modus os.FileMode) (*os.File, error) {
	pfad := filepath.Join(d.Name(), name)
	fd, err := unix.Openat(int(d.Fd()), name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, uint32(modus.Perm()))
	if err != nil {
		return nil, &os.PathError{Op: "create", Path: pfad, Err: err}
	}
	return os.NewFile(uintptr(fd), pfad), nil
}

// EntfernenIn löscht einen Eintrag (keine Verzeichnisse) im geöffneten
// Verzeichnis; ein Symlink wird selbst entfernt, nicht sein Ziel.
func EntfernenIn(d *os.File, name string) error {
	if err := unix.Unlinkat(int(d.Fd()), name, 0); err != nil {
		return &os.PathError{Op: "remove", Path: filepath.Join(d.Name(), name), Err: err}
	}
	return nil
}
