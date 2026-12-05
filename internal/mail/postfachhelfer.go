package mail

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// Hilfsarbeiten an den Postfächern. Sie laufen als kurzer Prozess unter dem
// Konto, dem die Daten gehören (fw-vmail für die Postfächer, postfix für
// dessen Prozesse); der Broker startet ihn mit festen Argumenten über
// systemd-run und braucht dafür selbst keine Capabilities.

// Belegung ist der Speicherbedarf eines Postfachs.
type Belegung struct {
	Bytes int64 `json:"bytes"`
	Mails int64 `json:"mails"`
}

// GueltigeID prüft eine Postfach-ID aus einer Anfrage (nur Ziffern).
func GueltigeID(s string) (int64, bool) {
	if s == "" || len(s) > 18 || strings.TrimLeft(s, "0123456789") != "" {
		return 0, false
	}
	id, err := strconv.ParseInt(s, 10, 64)
	return id, err == nil && id > 0
}

// MessePostfach zählt Größe und Mails (Dateien in cur/ und new/).
func MessePostfach(pfad string) (Belegung, error) {
	var b Belegung
	err := filepath.WalkDir(pfad, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if d.Type().IsRegular() {
			if info, err := d.Info(); err == nil {
				b.Bytes += info.Size()
			}
			if dir := filepath.Base(filepath.Dir(p)); dir == "cur" || dir == "new" {
				b.Mails++
			}
		}
		return nil
	})
	return b, err
}

// SubmissionBeenden beendet alle Submission-Prozesse von Postfix (läuft als
// postfix). Postfix ordnet Prozesse keiner Anmeldung zu; betroffene
// Mailprogramme verbinden sich neu und melden sich erneut an.
func SubmissionBeenden(procDir string) int {
	n := 0
	ents, _ := os.ReadDir(procDir)
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		b, err := os.ReadFile(filepath.Join(procDir, e.Name(), "cmdline"))
		if err != nil {
			continue
		}
		args := strings.Split(strings.TrimRight(string(b), "\x00"), "\x00")
		if len(args) >= 3 && filepath.Base(args[0]) == "smtpd" && args[1] == "-n" && args[2] == "submissions" {
			if syscall.Kill(pid, syscall.SIGTERM) == nil {
				n++
			}
		}
	}
	return n
}

// Warteschlangenverzeichnisse unter /var/spool/postfix mit Mailinhalten.
var warteschlangeDirs = []string{"maildrop", "incoming", "active", "deferred", "hold", "corrupt"}

// MesseWarteschlange summiert die Dateigrößen der Postfix-Warteschlange
// und zählt die Nachrichten (je eine Datei; läuft als postfix; SPEC.md
// 15.4: Budget 512 MiB).
func MesseWarteschlange(spool string) (n, mails int64, err error) {
	for _, d := range warteschlangeDirs {
		err := filepath.WalkDir(filepath.Join(spool, d), func(_ string, e fs.DirEntry, err error) error {
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					return nil
				}
				return err
			}
			if e.Type().IsRegular() {
				mails++
				if info, err := e.Info(); err == nil {
					n += info.Size()
				}
			}
			return nil
		})
		if err != nil {
			return n, mails, err
		}
	}
	return n, mails, nil
}
