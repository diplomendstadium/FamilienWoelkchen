package sicherung

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	oNoFollow = syscall.O_NOFOLLOW
	oNonBlock = syscall.O_NONBLOCK
)

// MaxBaumEintraege begrenzt Dateien und Verzeichnisse eines Dateibaums.
const MaxBaumEintraege = 2_000_000

// nullen ist eine Quelle für Probeläufe.
type nullen struct{}

func (nullen) Read(b []byte) (int, error) {
	clear(b)
	return len(b), nil
}

// BaumTar schreibt reguläre Dateien und Verzeichnisse unter dir als tar
// (Namen relativ, mit Schrägstrichen; keine Links, Sockets oder Geräte).
// auslassen (darf nil sein) überspringt Pfade; trocken schreibt Nullen statt
// der Inhalte; grenze > 0 begrenzt die Summe der Dateigrößen (ErrZuGross).
// Zeitstempel sind auf Sekunden gerundet, damit Probelauf und Stream
// gleich lang sind.
func BaumTar(w io.Writer, dir string, auslassen func(rel string) bool, trocken bool, grenze int64) error {
	// Der Baum gehört einem Dienst; os.Root folgt keinem Symlink hinaus.
	wurzel, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer wurzel.Close()
	tw := tar.NewWriter(w)
	var summe int64
	n := 0
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		if rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if auslassen != nil && auslassen(rel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if n++; n > MaxBaumEintraege {
			return ErrGroesse
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		zeit := info.ModTime().Truncate(time.Second)
		switch {
		case d.IsDir():
			return tw.WriteHeader(&tar.Header{Name: rel + "/", Typeflag: tar.TypeDir, Mode: 0o750, ModTime: zeit})
		case d.Type().IsRegular():
			size := info.Size()
			summe += size
			if grenze > 0 && summe > grenze {
				return ErrZuGross
			}
			if err := tw.WriteHeader(&tar.Header{Name: rel, Typeflag: tar.TypeReg, Mode: 0o640, Size: size, ModTime: zeit}); err != nil {
				return err
			}
			if trocken {
				_, err := io.CopyN(tw, nullen{}, size)
				return err
			}
			f, err := wurzel.OpenFile(filepath.FromSlash(rel), os.O_RDONLY|oNoFollow|oNonBlock, 0)
			if err != nil {
				return err
			}
			defer f.Close()
			if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() {
				return errVeraendert
			}
			k, err := io.Copy(tw, io.LimitReader(f, size))
			if err == nil && k != size {
				err = errVeraendert
			}
			if errors.Is(err, tar.ErrWriteTooLong) {
				err = errVeraendert
			}
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	return tw.Close()
}

// SichererPfad prüft einen Namen aus einem inneren Archiv: relativ, ohne
// „..“, ohne Rückstrich und Nullbyte.
func SichererPfad(n string) bool {
	if n == "" || strings.HasPrefix(n, "/") || strings.ContainsRune(n, 0) || strings.Contains(n, "\\") {
		return false
	}
	c := path.Clean(strings.TrimSuffix(n, "/"))
	return c != "." && c != ".." && !strings.HasPrefix(c, "../") && !strings.Contains("/"+c+"/", "/../") &&
		c == strings.TrimSuffix(n, "/")
}

// BaumEintrag ist ein geprüfter Eintrag eines inneren Archivs.
type BaumEintrag struct {
	Name  string // bereinigt, relativ, ohne abschließenden Schrägstrich
	Dir   bool
	Size  int64
	Zeit  time.Time
	Daten io.Reader // nur bei Dateien
}

// BaumLesen prüft ein inneres Archiv beim Lesen (SPEC.md 17.5): nur
// Verzeichnisse und reguläre Dateien, sichere relative Pfade, begrenzte
// Anzahl. jeder bekommt jeden Eintrag; liest er die Daten nicht, werden sie
// übersprungen.
func BaumLesen(r io.Reader, jeder func(BaumEintrag) error) error {
	tr := tar.NewReader(r)
	for n := 0; ; n++ {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%w: inneres Archiv beschädigt", ErrFormat)
		}
		if n >= MaxBaumEintraege {
			return ErrGroesse
		}
		if !SichererPfad(h.Name) {
			return fmt.Errorf("%w (%q)", ErrPfad, h.Name)
		}
		e := BaumEintrag{Name: strings.TrimSuffix(h.Name, "/"), Zeit: h.ModTime}
		switch h.Typeflag {
		case tar.TypeDir:
			e.Dir = true
		case tar.TypeReg:
			if h.Size < 0 {
				return ErrFormat
			}
			e.Size, e.Daten = h.Size, tr
		default:
			return fmt.Errorf("%w: Links oder Sonderdateien (%q)", ErrPfad, h.Name)
		}
		if err := jeder(e); err != nil {
			return err
		}
	}
}

// Zielbaum nimmt die Einträge eines inneren Archivs auf. Alle Zugriffe laufen
// über os.Root: Tauscht das Dienstkonto, dem der Baum gehört, währenddessen
// Ordner gegen Symlinks, verlässt root den Baum trotzdem nicht (SPEC.md 3.2).
type Zielbaum struct {
	r                 *os.Root
	uid, gid          int // -1: unverändert
	mOrdner, mDateien os.FileMode
}

// NeuerZielbaum legt dir neu an; ein Rest eines früheren Laufs verschwindet.
// Das Elternverzeichnis darf nur root ändern können.
func NeuerZielbaum(dir string, mOrdner, mDateien os.FileMode, uid, gid int) (*Zielbaum, error) {
	if err := os.RemoveAll(dir); err != nil {
		return nil, err
	}
	if err := os.Mkdir(dir, mOrdner); err != nil {
		return nil, err
	}
	r, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	z := &Zielbaum{r: r, uid: uid, gid: gid, mOrdner: mOrdner, mDateien: mDateien}
	if uid >= 0 {
		if err := r.Lchown(".", uid, gid); err != nil {
			r.Close()
			return nil, err
		}
	}
	return z, nil
}

// Close gibt den Baum frei.
func (z *Zielbaum) Close() error { return z.r.Close() }

// Anlegen schreibt einen geprüften Eintrag samt fehlender Elternordner. Eine
// vorhandene Datei ist ein Fehler.
func (z *Zielbaum) Anlegen(e BaumEintrag) error {
	name := filepath.FromSlash(e.Name)
	if e.Dir {
		return z.ordner(name)
	}
	if err := z.ordner(filepath.Dir(name)); err != nil {
		return err
	}
	f, err := z.r.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY|oNoFollow, z.mDateien)
	if err != nil {
		return err
	}
	var k int64
	if e.Size > 0 {
		k, err = io.Copy(f, io.LimitReader(e.Daten, e.Size))
	}
	if err == nil && k != e.Size {
		err = ErrFormat
	}
	if err == nil && z.uid >= 0 {
		err = f.Chown(z.uid, z.gid)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if !e.Zeit.IsZero() {
		z.r.Chtimes(name, e.Zeit, e.Zeit)
	}
	return nil
}

func (z *Zielbaum) ordner(name string) error {
	if name == "." {
		return nil
	}
	if st, err := z.r.Lstat(name); err == nil {
		if !st.IsDir() {
			return ErrInhalt
		}
		return nil
	}
	if err := z.ordner(filepath.Dir(name)); err != nil {
		return err
	}
	if err := z.r.Mkdir(name, z.mOrdner); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return nil
		}
		return err
	}
	if z.uid >= 0 {
		return z.r.Lchown(name, z.uid, z.gid)
	}
	return nil
}
