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

const oNoFollow = syscall.O_NOFOLLOW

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
	tw := tar.NewWriter(w)
	var summe int64
	n := 0
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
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
			f, err := os.Open(p)
			if err != nil {
				return err
			}
			defer f.Close()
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

// DateiAnlegen schreibt eine Datei aus einem Archiv neu an (O_EXCL, keine
// Links folgen) und setzt Eigentümer und Zeit.
func DateiAnlegen(ziel string, e BaumEintrag, modus os.FileMode, uid, gid int) error {
	f, err := os.OpenFile(ziel, os.O_CREATE|os.O_EXCL|os.O_WRONLY|oNoFollow, modus)
	if err != nil {
		return err
	}
	k, err := io.Copy(f, io.LimitReader(e.Daten, e.Size))
	if err == nil && k != e.Size {
		err = ErrFormat
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if uid >= 0 {
		if err := os.Lchown(ziel, uid, gid); err != nil {
			return err
		}
	}
	os.Chtimes(ziel, e.Zeit, e.Zeit)
	return nil
}

// VerzeichnisAnlegen legt d mit allen fehlenden Eltern unterhalb von wurzel
// an; ein vorhandener Nicht-Ordner ist ein Fehler.
func VerzeichnisAnlegen(wurzel, d string, modus os.FileMode, uid, gid int) error {
	if d == wurzel {
		return nil
	}
	if !strings.HasPrefix(d, wurzel+string(os.PathSeparator)) {
		return ErrPfad
	}
	if st, err := os.Lstat(d); err == nil {
		if !st.IsDir() {
			return ErrInhalt
		}
		return nil
	}
	if err := VerzeichnisAnlegen(wurzel, filepath.Dir(d), modus, uid, gid); err != nil {
		return err
	}
	if err := os.Mkdir(d, modus); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	if uid >= 0 {
		return os.Lchown(d, uid, gid)
	}
	return nil
}
