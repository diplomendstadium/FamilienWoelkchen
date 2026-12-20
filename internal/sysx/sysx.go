// Package sysx bündelt die wenigen Systemzugriffe von Installer, Vorprüfung
// und Broker: Ausführen fest benannter Programme mit fester Umgebung und
// Zeitgrenze sowie atomares Schreiben von Dateien.
//
// Programme werden nur über absolute Pfade aus einer festen Liste gestartet,
// nie über eine Shell und nie mit Benutzereingaben als Programmname.
package sysx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// SafePath ist der feste Suchpfad für Hilfsprogramme.
const SafePath = "/usr/sbin:/usr/bin:/sbin:/bin"

// Beat wird während laufender Programme regelmäßig aufgerufen (Lebenszeichen
// für die Fortschrittsanzeige, SPEC.md 9.6). Es darf nil sein.
type Beat func()

// Cmd beschreibt einen Programmaufruf.
type Cmd struct {
	Prog    string   // Programmname aus SafePath oder absoluter Pfad
	Args    []string // Argumente
	Env     []string // zusätzliche Umgebung (KEY=VALUE); Basis ist fest
	Stdin   io.Reader
	Timeout time.Duration
	Beat    Beat
	// MaxOutput begrenzt die gesammelte Ausgabe (Standard 1 MiB).
	MaxOutput int
	Dir       string
	// Cred startet den Prozess unter einer anderen UID/GID.
	Cred *syscall.Credential
}

// Result enthält Ausgabe und Exitcode.
type Result struct {
	Stdout, Stderr []byte
	ExitCode       int
}

// ErrNotFound meldet ein fehlendes Programm.
var ErrNotFound = errors.New("Programm nicht gefunden")

// LookPath sucht ein Programm ausschließlich in SafePath.
func LookPath(prog string) (string, error) {
	if filepath.IsAbs(prog) {
		if st, err := os.Stat(prog); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			return prog, nil
		}
		return "", fmt.Errorf("%s: %w", prog, ErrNotFound)
	}
	if strings.ContainsRune(prog, '/') {
		return "", fmt.Errorf("%s: unzulässiger Programmname", prog)
	}
	for _, dir := range filepath.SplitList(SafePath) {
		p := filepath.Join(dir, prog)
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			return p, nil
		}
	}
	return "", fmt.Errorf("%s: %w", prog, ErrNotFound)
}

// Run führt c aus. Ein Exitcode ungleich null ist kein Go-Fehler; er steht in
// Result.ExitCode. Fehler sind: Programm fehlt, Start scheitert, Zeitgrenze.
func Run(ctx context.Context, c Cmd) (Result, error) {
	path, err := LookPath(c.Prog)
	if err != nil {
		return Result{ExitCode: -1}, err
	}
	if c.Timeout <= 0 {
		c.Timeout = 5 * time.Minute
	}
	if c.MaxOutput <= 0 {
		c.MaxOutput = 1 << 20
	}
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, c.Args...)
	cmd.Env = append([]string{"PATH=" + SafePath, "LC_ALL=C.UTF-8", "LANG=C.UTF-8", "DEBIAN_FRONTEND=noninteractive", "HOME=/root"}, c.Env...)
	cmd.Stdin = c.Stdin
	cmd.Dir = c.Dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Credential: c.Cred}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	var out, errb limitedBuffer
	out.max, errb.max = c.MaxOutput, c.MaxOutput
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Start(); err != nil {
		return Result{ExitCode: -1}, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case err := <-done:
			res := Result{Stdout: out.Bytes(), Stderr: errb.Bytes(), ExitCode: cmd.ProcessState.ExitCode()}
			if ctx.Err() == context.DeadlineExceeded {
				return res, fmt.Errorf("%s: Zeitgrenze von %s überschritten", c.Prog, c.Timeout)
			}
			var ee *exec.ExitError
			if err != nil && !errors.As(err, &ee) {
				return res, err
			}
			return res, nil
		case <-tick.C:
			if c.Beat != nil && processAlive(cmd.Process.Pid) {
				c.Beat()
			}
		}
	}
}

// Output führt c aus und verlangt Exitcode 0; sonst Fehler mit gekürzter
// Fehlerausgabe (nur für die Root-Konsole, nie für dauerhafte Ereignisse).
func Output(ctx context.Context, c Cmd) ([]byte, error) {
	r, err := Run(ctx, c)
	if err != nil {
		return r.Stdout, err
	}
	if r.ExitCode != 0 {
		return r.Stdout, fmt.Errorf("%s endete mit Code %d: %s", c.Prog, r.ExitCode, Short(r.Stderr))
	}
	return r.Stdout, nil
}

// Short kürzt Programmausgaben für Fehlermeldungen.
func Short(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 400 {
		s = s[:400] + " …"
	}
	return s
}

// processAlive meldet, ob der Prozess existiert und kein Zombie ist.
func processAlive(pid int) bool {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return false
	}
	i := bytes.LastIndexByte(b, ')')
	if i < 0 || i+2 >= len(b) {
		return false
	}
	return b[i+2] != 'Z'
}

// limitedBuffer sammelt höchstens max Bytes und verwirft den Rest. Der Puffer
// ist ein benanntes Feld und nicht eingebettet: Sonst reichte bytes.Buffer sein
// ReadFrom durch, io.Copy in os/exec nähme diesen Weg, und die Grenze wirkte nie.
type limitedBuffer struct {
	buf bytes.Buffer
	max int
}

// Bytes liefert die gesammelte Ausgabe.
func (l *limitedBuffer) Bytes() []byte { return l.buf.Bytes() }

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if room := l.max - l.buf.Len(); room > 0 {
		if len(p) > room {
			l.buf.Write(p[:room])
		} else {
			l.buf.Write(p)
		}
	}
	return len(p), nil
}

// WriteFileAtomic schreibt data über eine temporäre Datei im selben
// Verzeichnis, fsync und rename. Ein vorhandener Symlink am Ziel wird ersetzt,
// nie verfolgt. Gleicher Inhalt mit gleichen Rechten bleibt unverändert;
// changed meldet, ob geschrieben wurde.
func WriteFileAtomic(path string, data []byte, mode os.FileMode, uid, gid int) (changed bool, err error) {
	if st, err := os.Lstat(path); err == nil && st.Mode().IsRegular() {
		if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) && st.Mode().Perm() == mode.Perm() {
			if s, ok := st.Sys().(*syscall.Stat_t); ok && int(s.Uid) == uid && int(s.Gid) == gid {
				return false, nil
			}
		}
	}
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".fw-*")
	if err != nil {
		return false, err
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			os.Remove(tmp)
		}
	}()
	if _, err = f.Write(data); err != nil {
		f.Close()
		return false, err
	}
	if err = f.Chmod(mode); err != nil {
		f.Close()
		return false, err
	}
	if err = f.Chown(uid, gid); err != nil {
		f.Close()
		return false, err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return false, err
	}
	if err = f.Close(); err != nil {
		return false, err
	}
	if err = os.Rename(tmp, path); err != nil {
		return false, err
	}
	if d, err := os.Open(dir); err == nil {
		d.Sync()
		d.Close()
	}
	return true, nil
}

// WriteReaderAtomic schreibt den Inhalt von r wie WriteFileAtomic über eine
// temporäre Datei, fsync und rename, aber ohne ihn ganz im Speicher zu halten
// (große Freigabedateien im speicherbegrenzten Jobausführer). Es wird immer
// geschrieben; n ist die Zahl der geschriebenen Bytes.
func WriteReaderAtomic(path string, r io.Reader, mode os.FileMode, uid, gid int) (n int64, err error) {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".fw-*")
	if err != nil {
		return 0, err
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			f.Close()
			os.Remove(tmp)
		}
	}()
	if n, err = io.Copy(f, r); err != nil {
		return n, err
	}
	if err = f.Chmod(mode); err != nil {
		return n, err
	}
	if err = f.Chown(uid, gid); err != nil {
		return n, err
	}
	if err = f.Sync(); err != nil {
		return n, err
	}
	if err = f.Close(); err != nil {
		return n, err
	}
	if err = os.Rename(tmp, path); err != nil {
		return n, err
	}
	if d, err := os.Open(dir); err == nil {
		d.Sync()
		d.Close()
	}
	return n, nil
}

// BackupOnce sichert path einmalig nach backupDir (nur beim ersten Aufruf,
// damit eine Wiederholung den Ursprungszustand nicht überschreibt). Fehlt
// path, wird das vermerkt, damit eine Rücknahme die Datei wieder entfernt.
func BackupOnce(path, backupDir string) error {
	name := strings.ReplaceAll(strings.TrimPrefix(path, "/"), "/", "__")
	dst := filepath.Join(backupDir, name)
	if _, err := os.Lstat(dst); err == nil {
		return nil
	}
	if _, err := os.Lstat(dst + ".fehlte"); err == nil {
		return nil
	}
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		return err
	}
	st, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		_, err = WriteFileAtomic(dst+".fehlte", nil, 0o600, os.Getuid(), os.Getgid())
		return err
	}
	if err != nil {
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(path)
		if err != nil {
			return err
		}
		return os.Symlink(target, dst)
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("%s ist keine reguläre Datei", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	uid, gid := owner(st)
	_, err = WriteFileAtomic(dst, data, st.Mode().Perm(), uid, gid)
	return err
}

func owner(st os.FileInfo) (int, int) {
	if s, ok := st.Sys().(*syscall.Stat_t); ok {
		return int(s.Uid), int(s.Gid)
	}
	return os.Getuid(), os.Getgid()
}

// RestoreBackup stellt den mit BackupOnce gesicherten Zustand von path wieder her.
func RestoreBackup(path, backupDir string) error {
	name := strings.ReplaceAll(strings.TrimPrefix(path, "/"), "/", "__")
	src := filepath.Join(backupDir, name)
	if _, err := os.Lstat(src + ".fehlte"); err == nil {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	st, err := os.Lstat(src)
	if err != nil {
		return fmt.Errorf("keine Sicherung für %s: %w", path, err)
	}
	if st.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		tmp := path + ".fw-restore"
		os.Remove(tmp)
		if err := os.Symlink(target, tmp); err != nil {
			return err
		}
		return os.Rename(tmp, path)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	uid, gid := owner(st)
	_, err = WriteFileAtomic(path, data, st.Mode().Perm(), uid, gid)
	return err
}
