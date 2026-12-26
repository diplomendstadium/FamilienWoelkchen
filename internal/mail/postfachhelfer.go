package mail

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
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

// SpoolDir ist das Verzeichnis der Postfix-Warteschlange.
const SpoolDir = "/var/spool/postfix"

// WarteschlangeStand zählt Nachrichten, die Postfix gerade annimmt oder
// zustellt (unterwegs), und solche, deren Ziel nicht erreichbar war (wartend).
func WarteschlangeStand(spool string) (unterwegs, wartend int, err error) {
	for _, d := range warteschlangeDirs {
		err := filepath.WalkDir(filepath.Join(spool, d), func(_ string, e fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) {
				return nil // eben zugestellt
			}
			if err != nil {
				return err
			}
			if !e.Type().IsRegular() {
				return nil
			}
			if d == "maildrop" || d == "incoming" || d == "active" {
				unterwegs++
			} else {
				wartend++
			}
			return nil
		})
		if err != nil {
			return unterwegs, wartend, err
		}
	}
	return unterwegs, wartend, nil
}

// MaildirAblegen legt eine Nachricht im Maildir ab (tmp/, dann atomar nach
// new/), wie es ein Zustellprogramm tut; Dovecot übernimmt sie beim nächsten
// Zugriff und zählt sie zum Kontingent. Nur für die Warnmail an ein volles
// Postfach (SPEC.md 15.2).
func MaildirAblegen(maildir string, nachricht []byte) error {
	for _, d := range []string{"tmp", "new"} {
		if fi, err := os.Stat(filepath.Join(maildir, d)); err != nil || !fi.IsDir() {
			return errors.New("Maildir unvollständig")
		}
	}
	z := make([]byte, 8)
	if _, err := rand.Read(z); err != nil {
		return err
	}
	name := strconv.FormatInt(time.Now().Unix(), 10) + ".fw" + hex.EncodeToString(z) + ".familienwoelkchen"
	tmp := filepath.Join(maildir, "tmp", name)
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(nachricht); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, filepath.Join(maildir, "new", name))
}
