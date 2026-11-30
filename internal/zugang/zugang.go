// Package zugang legt die Verwaltungszugänge an und setzt sie zurück
// (Installer und Root-Notfallbefehl, SPEC.md 7.1, 7.3).
//
// Die Datenbank eines Zugangs gehört seinem Dienstkonto (fw-admin, fw-mail,
// fw-vpn). Root schreibt sie deshalb nie selbst, sondern startet das
// installierte Programm als Kindprozess mit der UID des Dienstkontos; sonst
// könnten SQLite-Hilfsdateien (-wal, -shm) Root gehören und den Dienst
// aussperren. Klartextpasswörter verlassen den Root-Prozess nie: Das Kind
// erhält nur den Argon2id-Prüfwert über stdin.
package zugang

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/konto"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/verwaltung"
)

// Feste Pfade.
const (
	ConfigPath = "/etc/familienwoelkchen/verwaltung.json"
	GeheimDir  = "/etc/familienwoelkchen/geheim"
)

// DataDir ist das Datenverzeichnis eines Zugangs.
func DataDir(dienst string) string { return "/var/lib/familienwoelkchen-" + dienst }

// DBPath ist die Datenbank eines Zugangs.
func DBPath(dienst string) string { return DataDir(dienst) + "/verwaltung.db" }

// SealKeyPath ist der TOTP-Schutzschlüssel eines Zugangs (root 0600; der
// Dienst erhält ihn über systemd LoadCredential=).
func SealKeyPath(dienst string) string { return GeheimDir + "/totp-" + dienst + ".key" }

// Konto ist das Dienstkonto eines Zugangs.
func Konto(dienst string) string { return "fw-" + dienst }

// Config ist die nicht geheime Konfiguration der Verwaltungsdienste.
type Config struct {
	Domain      string   `json:"domain"`
	TunnelNetze []string `json:"tunnel_netze"`
}

// Anfrage an den Kindprozess.
type anfrage struct {
	Aktion    string `json:"aktion"` // pruefen | anlegen | zuruecksetzen
	Pruefwert string `json:"pruefwert,omitempty"`
}

// Exitcodes des Kindprozesses.
const (
	childOK        = 0
	childFehler    = 1
	childVorhanden = 3
	childFehlt     = 4
)

// Fehler für Aufrufer.
var (
	ErrVorhanden = errors.New("Zugang ist bereits eingerichtet")
)

// runChild startet „prog verwaltung-konto --dienst d“ als Dienstkonto.
func runChild(ctx context.Context, prog, dienst string, a anfrage) (int, error) {
	u, err := user.Lookup(Konto(dienst))
	if err != nil {
		return 0, fmt.Errorf("Dienstkonto %s fehlt", Konto(dienst))
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	in, _ := json.Marshal(a)
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, prog, "verwaltung-konto", "--dienst", dienst)
	cmd.Stdin = bytes.NewReader(in)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.Dir = "/"
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LANG=C.UTF-8"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid), Groups: []uint32{}}}
	err = cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code := ee.ExitCode()
		if code == childFehler {
			return code, fmt.Errorf("Zugang %s: %s", dienst, strings.TrimSpace(firstLine(out.String())))
		}
		return code, nil
	}
	if err != nil {
		return 0, err
	}
	return childOK, nil
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

// PrepareDataDir legt das Datenverzeichnis mit festen Rechten an (root).
func PrepareDataDir(dienst string) error {
	u, err := user.Lookup(Konto(dienst))
	if err != nil {
		return fmt.Errorf("Dienstkonto %s fehlt", Konto(dienst))
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	d := DataDir(dienst)
	if err := os.Mkdir(d, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	st, err := os.Lstat(d)
	if err != nil || !st.IsDir() {
		return fmt.Errorf("%s ist kein Verzeichnis", d)
	}
	if err := os.Chown(d, uid, gid); err != nil {
		return err
	}
	return os.Chmod(d, 0o700)
}

// Vorhanden meldet, ob der Zugang angelegt ist.
func Vorhanden(ctx context.Context, prog, dienst string) (bool, error) {
	code, err := runChild(ctx, prog, dienst, anfrage{Aktion: "pruefen"})
	if err != nil {
		return false, err
	}
	switch code {
	case childOK:
		return true, nil
	case childFehlt:
		return false, nil
	}
	return false, fmt.Errorf("Zugang %s: unerwarteter Status %d", dienst, code)
}

// Anlegen legt den Zugang mit Erstwechselpflicht an; ein vorhandener Zugang
// bleibt unverändert (ErrVorhanden).
func Anlegen(ctx context.Context, prog, dienst, pruefwert string) error {
	code, err := runChild(ctx, prog, dienst, anfrage{Aktion: "anlegen", Pruefwert: pruefwert})
	if err != nil {
		return err
	}
	if code == childVorhanden {
		return ErrVorhanden
	}
	if code != childOK {
		return fmt.Errorf("Zugang %s: Status %d", dienst, code)
	}
	return nil
}

// Zuruecksetzen ist der Kern des Notfallbefehls.
func Zuruecksetzen(ctx context.Context, prog, dienst, pruefwert string) error {
	code, err := runChild(ctx, prog, dienst, anfrage{Aktion: "zuruecksetzen", Pruefwert: pruefwert})
	if err != nil {
		return err
	}
	if code != childOK {
		return fmt.Errorf("Zugang %s: Status %d", dienst, code)
	}
	return nil
}

// ChildMain ist der Kindprozess „verwaltung-konto“; er läuft als Dienstkonto.
func ChildMain(dienst string, in io.Reader, out io.Writer) int {
	syscall.Umask(0o077)
	if !verwaltung.ValidDienst(dienst) {
		fmt.Fprintln(out, "unbekannter Zugang")
		return childFehler
	}
	u, err := user.Lookup(Konto(dienst))
	if err != nil || u.Uid != strconv.Itoa(os.Geteuid()) {
		fmt.Fprintln(out, "verwaltung-konto läuft nur als Dienstkonto", Konto(dienst))
		return childFehler
	}
	b, err := io.ReadAll(io.LimitReader(in, 4096))
	if err != nil {
		fmt.Fprintln(out, "Eingabe unlesbar")
		return childFehler
	}
	var a anfrage
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		fmt.Fprintln(out, "Eingabe unlesbar")
		return childFehler
	}
	if a.Aktion != "pruefen" {
		if _, err := konto.ParamsOf(a.Pruefwert); err != nil {
			fmt.Fprintln(out, "Prüfwert ungültig")
			return childFehler
		}
	}
	st, err := konto.Open(DBPath(dienst))
	if err != nil {
		fmt.Fprintln(out, "Datenbank nicht nutzbar:", err)
		return childFehler
	}
	defer st.Close()
	ctx := context.Background()
	switch a.Aktion {
	case "pruefen":
		ok, err := st.Any(ctx)
		if err != nil {
			fmt.Fprintln(out, "Datenbank nicht lesbar")
			return childFehler
		}
		if !ok {
			return childFehlt
		}
		return childOK
	case "anlegen":
		err := st.Create(ctx, verwaltung.Benutzer, a.Pruefwert)
		if errors.Is(err, konto.ErrExists) {
			return childVorhanden
		}
		if err != nil {
			fmt.Fprintln(out, "Anlegen fehlgeschlagen")
			return childFehler
		}
		return childOK
	case "zuruecksetzen":
		if err := st.Reset(ctx, verwaltung.Benutzer, a.Pruefwert); err != nil {
			fmt.Fprintln(out, "Zurücksetzen fehlgeschlagen")
			return childFehler
		}
		return childOK
	}
	fmt.Fprintln(out, "unbekannte Aktion")
	return childFehler
}

// IsTTY meldet, ob f ein Terminal ist.
func IsTTY(f *os.File) bool {
	_, err := unix.IoctlGetTermios(int(f.Fd()), unix.TCGETS)
	return err == nil
}

// Eintrag ist ein auszugebender Zugang.
type Eintrag struct {
	Zugang, Adresse, Benutzer, Passwort string
}

// Kasten gibt Zugangsdaten deutlich abgesetzt im Terminal aus.
func Kasten(w io.Writer, titel string, es []Eintrag) {
	line := strings.Repeat("=", 64)
	fmt.Fprintf(w, "\n%s\n  %s\n%s\n", line, titel, line)
	for _, e := range es {
		fmt.Fprintf(w, "\n  %s  (%s)\n    Benutzer: %s\n    Passwort: %s\n", e.Zugang, e.Adresse, e.Benutzer, e.Passwort)
	}
	fmt.Fprintf(w, "\n%s\n", line)
}

// LeereBildschirm löscht Bildschirm und Rücklaufpuffer des Terminals, damit
// die Passwörter danach nicht mehr sichtbar sind.
func LeereBildschirm(w io.Writer) { fmt.Fprint(w, "\033[H\033[2J\033[3J") }

// Erzeuge liefert ein neues Initialpasswort und seinen Prüfwert.
func Erzeuge() (pw, pruefwert string, err error) {
	pw, err = konto.GeneratePassword()
	if err != nil {
		return "", "", err
	}
	pruefwert, err = konto.Hash(pw, konto.DefaultParams)
	return pw, pruefwert, err
}
