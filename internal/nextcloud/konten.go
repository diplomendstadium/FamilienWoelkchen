package nextcloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// HilfeSkript ist das feste PHP-Hilfsskript (Vorlage nextcloud-hilfe.php).
const HilfeSkript = "/usr/local/lib/familienwoelkchen/nextcloud-hilfe.php"

// KontoRe begrenzt Nextcloud-Kontonamen für die Root-Befehle.
var KontoRe = regexp.MustCompile(`^[a-z][a-z0-9._-]{0,63}$`)

// ErrKeinKonto meldet ein unbekanntes Nextcloud-Konto.
var ErrKeinKonto = errors.New("Nextcloud-Konto nicht gefunden")

// hilfe ruft das Hilfsskript als fw-nextcloud auf.
func (o Occ) hilfe(ctx context.Context, args ...string) ([]byte, error) {
	cred, err := kontoIDs()
	if err != nil {
		return nil, err
	}
	c := sysx.Cmd{Prog: PHP, Args: append([]string{"-d", "sys_temp_dir=" + TmpDir, "-d", "apc.enable_cli=1", HilfeSkript}, args...),
		Env: []string{"NEXTCLOUD_CONFIG_DIR=" + ConfigDir}, Timeout: 5 * time.Minute, Cred: cred, Dir: "/"}
	run := sysx.Run
	if o.Run != nil {
		run = o.Run
	}
	r, err := run(ctx, c)
	if err != nil {
		return nil, err
	}
	if r.ExitCode != 0 {
		return r.Stdout, fmt.Errorf("%w (Hilfsskript %s, Code %d): %s", ErrOcc, args[0], r.ExitCode, sysx.Short(r.Stderr))
	}
	return r.Stdout, nil
}

// Rollen ist der Rollenzustand aus dem Hilfsskript.
type Rollen struct {
	Admins            []string `json:"admins"`
	Gruppenadmins     []string `json:"gruppenadmins"`
	TokensMitPasswort int      `json:"tokens_mit_passwort"`
}

// LeseRollen liest Admins, Gruppenadmins und die Zahl der Tokens mit
// gespeichertem Passwort (SPEC.md 10.2: muss 0 sein).
func (o Occ) LeseRollen(ctx context.Context) (Rollen, error) {
	var r Rollen
	out, err := o.hilfe(ctx, "pruefen")
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(jsonTeil(out), &r); err != nil {
		return r, errors.New("Rollenzustand unlesbar")
	}
	return r, nil
}

// KontoVorhanden prüft, ob ein Konto existiert.
func (o Occ) KontoVorhanden(ctx context.Context, uid string) (bool, error) {
	c, err := o.cmd(nil, "user:info", uid, "--output=json")
	if err != nil {
		return false, err
	}
	run := sysx.Run
	if o.Run != nil {
		run = o.Run
	}
	r, err := run(ctx, c)
	if err != nil {
		return false, err
	}
	switch {
	case r.ExitCode == 0:
		return true, nil
	case strings.Contains(string(r.Stdout)+string(r.Stderr), "not found"), strings.Contains(string(r.Stdout)+string(r.Stderr), "does not exist"):
		return false, nil
	}
	return false, fmt.Errorf("%w (user:info, Code %d)", ErrOcc, r.ExitCode)
}

// HausmeisterAnlegen legt hausmeister als Mitglied und Gruppenadmin der
// Familiengruppe an. Das Passwort geht nur über die Umgebung an occ.
func (o Occ) HausmeisterAnlegen(ctx context.Context, passwort string) error {
	if _, err := o.Ausfuehren(ctx, "group:add", Gruppe); err != nil && !strings.Contains(err.Error(), "already exists") {
		// group:add meldet eine vorhandene Gruppe mit Code 1; das ist kein Fehler.
		if ok, _ := o.gruppeVorhanden(ctx); !ok {
			return err
		}
	}
	if _, err := o.MitEnv(ctx, []string{"OC_PASS=" + passwort}, "user:add", "--password-from-env",
		"--display-name=Hausmeister", "--group="+Gruppe, Hausmeister); err != nil {
		return err
	}
	_, err := o.hilfe(ctx, "gruppenadmin", Hausmeister, Gruppe)
	return err
}

func (o Occ) gruppeVorhanden(ctx context.Context) (bool, error) {
	out, err := o.Ausfuehren(ctx, "group:list", "--output=json")
	if err != nil {
		return false, err
	}
	var m map[string]any
	if err := json.Unmarshal(jsonTeil(out), &m); err != nil {
		return false, err
	}
	_, ok := m[Gruppe]
	return ok, nil
}

// FaktorZuruecksetzen entfernt TOTP und Wiederherstellungscodes eines Kontos
// und löscht alle Sitzungen und App-Passwörter (SPEC.md 10.4). Die
// Erzwingung bleibt an; die nächste Anmeldung verlangt die Neueinrichtung.
// Weil Nextcloud Tokens bis zu 10 Sekunden im APCu von PHP-FPM hält, lädt
// der Aufrufer PHP-FPM danach neu (PHPNeuLaden).
func (o Occ) FaktorZuruecksetzen(ctx context.Context, uid string) error {
	if !KontoRe.MatchString(uid) {
		return ErrKeinKonto
	}
	ok, err := o.KontoVorhanden(ctx, uid)
	if err != nil {
		return err
	}
	if !ok {
		return ErrKeinKonto
	}
	for _, p := range []string{"totp", "backup_codes"} {
		if _, err := o.Ausfuehren(ctx, "twofactorauth:disable", uid, p); err != nil && !strings.Contains(err.Error(), "already disabled") {
			// Ein nicht eingerichteter Faktor ist kein Fehler; der Zustand wird danach geprüft.
			_ = err
		}
	}
	if _, err := o.Ausfuehren(ctx, "user:auth-tokens:delete", uid, "--last-used-before=2100-01-01"); err != nil {
		return err
	}
	st, err := o.faktorStatus(ctx, uid)
	if err != nil {
		return err
	}
	if st != "" {
		return fmt.Errorf("zweiter Faktor von %s weiterhin aktiv (%s)", uid, st)
	}
	return nil
}

var aktivRe = regexp.MustCompile(`(?m)^\s*-\s*(totp|backup_codes)\s*$`)

// faktorStatus liefert die noch aktiven Faktoren (leer = keiner).
func (o Occ) faktorStatus(ctx context.Context, uid string) (string, error) {
	out, err := o.Ausfuehren(ctx, "twofactorauth:state", uid)
	if err != nil {
		return "", err
	}
	s := string(out)
	// Ausgabe: „Two-factor authentication is enabled for user …“ und Liste
	// „Enabled providers:“; nur dieser Abschnitt zählt.
	i := strings.Index(s, "Enabled providers:")
	if i < 0 {
		return "", nil
	}
	rest := s[i:]
	if j := strings.Index(rest, "Disabled providers:"); j >= 0 {
		rest = rest[:j]
	}
	var aktiv []string
	for _, m := range aktivRe.FindAllStringSubmatch(rest, -1) {
		aktiv = append(aktiv, m[1])
	}
	return strings.Join(aktiv, ", "), nil
}

// HausmeisterZuruecksetzen ist der Nextcloud-Teil des Root-Notfallbefehls
// (SPEC.md 7.3): neues Passwort, Faktor und Codes entfernt, alle Sitzungen
// und App-Passwörter gelöscht. Zusätzlich wird die Gruppenadminrolle
// wiederhergestellt, falls sie fehlt.
func (o Occ) HausmeisterZuruecksetzen(ctx context.Context, passwort string) error {
	ok, err := o.KontoVorhanden(ctx, Hausmeister)
	if err != nil {
		return err
	}
	if !ok {
		return o.HausmeisterAnlegen(ctx, passwort)
	}
	if _, err := o.MitEnv(ctx, []string{"OC_PASS=" + passwort}, "user:resetpassword", "--password-from-env", Hausmeister); err != nil {
		return err
	}
	o.Ausfuehren(ctx, "user:enable", Hausmeister)
	o.Ausfuehren(ctx, "group:adduser", Gruppe, Hausmeister)
	if _, err := o.hilfe(ctx, "gruppenadmin", Hausmeister, Gruppe); err != nil {
		return err
	}
	return o.FaktorZuruecksetzen(ctx, Hausmeister)
}

// PHPNeuLaden lädt PHP-FPM neu, damit gelöschte Tokens nicht mehr aus dem
// lokalen Cache gelten (in S0 nachgewiesen, SPEC.md 10.4).
func PHPNeuLaden(ctx context.Context) error {
	_, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reload-or-restart", PHPUnit}, Timeout: 2 * time.Minute})
	return err
}
