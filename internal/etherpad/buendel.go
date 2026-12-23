// Package etherpad bündelt Etherpad als U1-Fremdkomponente und richtet es
// auf dem Server ein (SPEC.md 5.4, 11, 18.1).
//
// Das Bündel ist ein reproduzierbares tar.gz mit dem Wurzelverzeichnis
// "etherpad/": Etherpad aus dem festgelegten Git-Tag mit den
// Produktionsabhängigkeiten aus dem gesperrten Lockfile und dem Plugin
// ep_familienwoelkchen. Es enthält keine Geräte, keine absoluten oder
// hinausführenden Symlinks und keine Dateien mit Sonderrechten.
package etherpad

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/artifactscan"
)

// Grenzen eines Bündels.
const (
	Wurzel          = "etherpad"
	MaxEintraege    = 60000
	MaxEintragBytes = 96 << 20
	MaxGesamtBytes  = 1 << 30
	// MetaDir liegt im Bündel und enthält Angaben von FamilienWölkchen.
	MetaDir = "familienwoelkchen"
	// PluginName ist das eigene Plugin.
	PluginName = "ep_familienwoelkchen"
)

// Info steht als familienwoelkchen/BUNDLE.json im Bündel.
type Info struct {
	Etherpad      string `json:"etherpad"`
	Commit        string `json:"commit"`
	PluginVersion string `json:"plugin_version"`
	PNPM          string `json:"pnpm"`
	NodeMajor     string `json:"node_major"`
	Pakete        int    `json:"npm_pakete"`
}

// Paket ist ein npm-Paket im Bündel (für SBOM und Lizenzhinweise).
type Paket struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Lizenz  string `json:"lizenz"`
}

// ErrUnsicher meldet einen unzulässigen Eintrag.
var ErrUnsicher = errors.New("etherpad: unsicherer Eintrag im Bündel")

// sichererName prüft einen relativen Namen unterhalb der Wurzel.
func sichererName(n string) (string, error) {
	n = strings.TrimSuffix(n, "/")
	if n == Wurzel {
		return "", nil
	}
	rel, ok := strings.CutPrefix(n, Wurzel+"/")
	if !ok || rel == "" || strings.HasPrefix(rel, "/") || strings.Contains(rel, "\\") || strings.ContainsRune(rel, 0) {
		return "", fmt.Errorf("%w: %q", ErrUnsicher, n)
	}
	for _, t := range strings.Split(rel, "/") {
		if t == "" || t == "." || t == ".." {
			return "", fmt.Errorf("%w: %q", ErrUnsicher, n)
		}
	}
	return rel, nil
}

// sichererLink prüft, dass ein Symlink relativ ist und innerhalb des Baums bleibt.
func sichererLink(rel, ziel string) error {
	if ziel == "" || path.IsAbs(ziel) || strings.ContainsRune(ziel, 0) {
		return fmt.Errorf("%w: Link %q -> %q", ErrUnsicher, rel, ziel)
	}
	aufgeloest := path.Clean(path.Join(path.Dir(rel), ziel))
	if aufgeloest == ".." || strings.HasPrefix(aufgeloest, "../") {
		return fmt.Errorf("%w: Link %q -> %q verlässt das Bündel", ErrUnsicher, rel, ziel)
	}
	return nil
}

// Schreibe schreibt den Baum unter quelle reproduzierbar als Bündel. Harte
// Links werden als reguläre Dateien abgelegt; Rechte werden auf 0755/0644
// vereinheitlicht.
func Schreibe(w io.Writer, quelle string, mtime time.Time) error {
	var namen []string
	err := filepath.WalkDir(quelle, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(quelle, p)
		if err != nil {
			return err
		}
		if rel != "." {
			namen = append(namen, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		return err
	}
	sort.Strings(namen)
	if len(namen) > MaxEintraege {
		return fmt.Errorf("etherpad: %d Einträge, höchstens %d", len(namen), MaxEintraege)
	}
	gz, err := gzip.NewWriterLevel(w, gzip.BestCompression)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(gz)
	t := mtime.UTC().Truncate(time.Second)
	kopf := func(name string) *tar.Header {
		return &tar.Header{Name: Wurzel + "/" + name, ModTime: t, Uid: 0, Gid: 0, Uname: "root", Gname: "root", Format: tar.FormatPAX}
	}
	if err := tw.WriteHeader(&tar.Header{Name: Wurzel + "/", Typeflag: tar.TypeDir, Mode: 0o755, ModTime: t, Uname: "root", Gname: "root", Format: tar.FormatPAX}); err != nil {
		return err
	}
	var gesamt int64
	for _, n := range namen {
		p := filepath.Join(quelle, filepath.FromSlash(n))
		st, err := os.Lstat(p)
		if err != nil {
			return err
		}
		h := kopf(n)
		switch {
		case st.IsDir():
			h.Typeflag, h.Mode, h.Name = tar.TypeDir, 0o755, h.Name+"/"
			if err := tw.WriteHeader(h); err != nil {
				return err
			}
		case st.Mode()&fs.ModeSymlink != 0:
			ziel, err := os.Readlink(p)
			if err != nil {
				return err
			}
			if err := sichererLink(n, ziel); err != nil {
				return err
			}
			h.Typeflag, h.Mode, h.Linkname = tar.TypeSymlink, 0o777, ziel
			if err := tw.WriteHeader(h); err != nil {
				return err
			}
		case st.Mode().IsRegular():
			if st.Size() > MaxEintragBytes {
				return fmt.Errorf("etherpad: %s zu groß", n)
			}
			gesamt += st.Size()
			if gesamt > MaxGesamtBytes {
				return errors.New("etherpad: Bündel zu groß")
			}
			h.Typeflag, h.Mode, h.Size = tar.TypeReg, 0o644, st.Size()
			if st.Mode()&0o111 != 0 {
				h.Mode = 0o755
			}
			if err := tw.WriteHeader(h); err != nil {
				return err
			}
			f, err := os.Open(p)
			if err != nil {
				return err
			}
			_, err = io.Copy(tw, io.LimitReader(f, st.Size()))
			f.Close()
			if err != nil {
				return err
			}
		default:
			return fmt.Errorf("%w: %s ist weder Datei, Verzeichnis noch Symlink", ErrUnsicher, n)
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

// Eintrag ist ein gelesener Bündeleintrag.
type Eintrag struct {
	Rel  string
	Typ  byte
	Mode int64
	Link string
	Data []byte // nur bei Lesen mit Inhalt
}

// Lies liest ein Bündel vollständig als Daten und ruft f je Eintrag auf.
// Mit inhalt=false werden Dateiinhalte übersprungen (aber gezählt).
func Lies(r io.Reader, inhalt bool, f func(Eintrag) error) error {
	gz, err := artifactscan.OeffneGzip(r)
	if err != nil {
		return fmt.Errorf("etherpad: kein gzip: %w", err)
	}
	tr := tar.NewReader(gz)
	gesehen := map[string]bool{}
	var gesamt int64
	n := 0
	for {
		h, err := tr.Next()
		if err == io.EOF {
			if err := gz.Abschluss(); err != nil {
				return fmt.Errorf("etherpad: %w", err)
			}
			break
		}
		if err != nil {
			return fmt.Errorf("etherpad: tar: %w", err)
		}
		if n++; n > MaxEintraege+1 {
			return errors.New("etherpad: zu viele Einträge")
		}
		rel, err := sichererName(h.Name)
		if err != nil {
			return err
		}
		if gesehen[rel] {
			return fmt.Errorf("%w: %q doppelt", ErrUnsicher, h.Name)
		}
		gesehen[rel] = true
		if h.Mode&^0o777 != 0 && h.Typeflag != tar.TypeDir {
			return fmt.Errorf("%w: Sonderrechte bei %q", ErrUnsicher, h.Name)
		}
		e := Eintrag{Rel: rel, Typ: h.Typeflag, Mode: h.Mode & 0o777}
		switch h.Typeflag {
		case tar.TypeDir:
		case tar.TypeSymlink:
			if err := sichererLink(rel, h.Linkname); err != nil {
				return err
			}
			e.Link = h.Linkname
		case tar.TypeReg:
			if h.Size < 0 || h.Size > MaxEintragBytes {
				return fmt.Errorf("etherpad: %q zu groß", h.Name)
			}
			gesamt += h.Size
			if gesamt > MaxGesamtBytes {
				return errors.New("etherpad: entpackte Größe überschreitet die Grenze")
			}
			if e.Mode != 0o644 && e.Mode != 0o755 {
				return fmt.Errorf("%w: Rechte %o bei %q", ErrUnsicher, e.Mode, h.Name)
			}
			if inhalt {
				b, err := io.ReadAll(io.LimitReader(tr, h.Size+1))
				if err != nil {
					return err
				}
				if int64(len(b)) != h.Size {
					return fmt.Errorf("etherpad: %q unvollständig", h.Name)
				}
				e.Data = b
			}
		default:
			return fmt.Errorf("%w: Typ von %q", ErrUnsicher, h.Name)
		}
		if rel == "" {
			continue
		}
		if err := f(e); err != nil {
			return err
		}
	}
	return nil
}

// Entpacke entpackt ein geprüftes Bündel nach ziel (darf nicht existieren).
// Dateien gehören root und sind nur lesbar (0644/0755). Symlinks werden erst
// nach allen Dateien angelegt, damit keiner auf einen späteren Eintrag zeigt,
// über den geschrieben würde.
func Entpacke(archiv, ziel string) error {
	if _, err := os.Lstat(ziel); err == nil {
		return fmt.Errorf("etherpad: %s besteht bereits", ziel)
	}
	tmp := ziel + ".neu"
	os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	tmpEcht, err := filepath.EvalSymlinks(tmp)
	if err != nil {
		return err
	}
	f, err := os.Open(archiv)
	if err != nil {
		return err
	}
	defer f.Close()
	var links []Eintrag
	err = Lies(f, true, func(e Eintrag) error {
		p := filepath.Join(tmp, filepath.FromSlash(e.Rel))
		switch e.Typ {
		case tar.TypeDir:
			return os.MkdirAll(p, 0o755)
		case tar.TypeSymlink:
			links = append(links, e)
			return nil
		default:
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			// O_EXCL und O_NOFOLLOW: nie über bestehende Einträge schreiben.
			w, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL|oNoFollow, os.FileMode(e.Mode))
			if err != nil {
				return err
			}
			if _, err := w.Write(e.Data); err != nil {
				w.Close()
				return err
			}
			if err := w.Close(); err != nil {
				return err
			}
			return os.Chmod(p, os.FileMode(e.Mode))
		}
	})
	if err == nil {
		for _, l := range links {
			p := filepath.Join(tmpEcht, filepath.FromSlash(l.Rel))
			if err = os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				break
			}
			// Kein Symlink in den Elternverzeichnissen: Sonst gälte die
			// lexikalische Prüfung des Ziels nicht für den echten Ort.
			var echt string
			if echt, err = filepath.EvalSymlinks(filepath.Dir(p)); err != nil {
				break
			}
			if echt != filepath.Dir(p) {
				err = fmt.Errorf("%w: Link %q liegt unter einem Symlink", ErrUnsicher, l.Rel)
				break
			}
			if err = os.Symlink(l.Link, p); err != nil {
				break
			}
		}
	}
	if err != nil {
		os.RemoveAll(tmp)
		return err
	}
	return os.Rename(tmp, ziel)
}

const oNoFollow = syscall.O_NOFOLLOW
