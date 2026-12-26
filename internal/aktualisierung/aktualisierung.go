// Package aktualisierung installiert eine authentifizierte U1-Freigabe mit
// Wartungscheckpoint und Rücknahme (SPEC.md 17.4, 18.2, 18.4). Der Ablauf:
//
//  1. Kandidaten erneut vollständig prüfen (derselbe Prüfer), Platz reservieren.
//  2. Wartungscheckpoint: Verwaltungsdienste anhalten, deren Datenbanken,
//     Betriebsspeicher (VACUUM INTO), Installationszustand und
//     Konfiguration sichern. Ohne vollständigen Checkpoint kein Update.
//  3. Programm der neuen Freigabe entpacken und dessen Installer im
//     Aktualisierungsmodus ausführen: Er verwendet seine eigenen, mitsignierten
//     Vorlagen und Migrationen und bricht vor jeder Änderung ab, wenn
//     Firewall oder SSH sich ändern würden.
//  4. Bei Fehler: Programm-Symlink, Datenbanken, Zustand und Konfiguration
//     aus dem Checkpoint zurückspielen und den Installer der alten Version
//     wiederholen. Gelingt das nicht, bleibt die Lage als „offen“ gemeldet.
//  5. Endet der Lauf ohne Abschluss (Absturz, Stromausfall), nimmt ihn der
//     nächste Start des Jobausführers zurück (checkpoint.go).
package aktualisierung

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/manifest"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/platte"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/preflight"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releaseverify"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sshsig"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/u1"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
)

// CheckpointDir hält Wartungscheckpoints (root, 0700); nach erfolgreicher
// Wartung höchstens 48 Stunden (SPEC.md 8.1, 17.4).
const CheckpointDir = "/var/lib/familienwoelkchen/checkpoint"

// CheckpointAufbewahrung begrenzt die Aufbewahrung nach erfolgreicher Wartung.
const CheckpointAufbewahrung = 48 * time.Hour

// MaxCheckpoint ist der feste Platzdeckel eines Checkpoints.
const MaxCheckpoint = 512 << 20

// Ausgang eines Installationsversuchs.
type Ausgang struct {
	// Zustand: installiert, zurueckgestellt, zurueckgenommen, offen
	Zustand string
	// Grund ist ein Allowlistwert (ereignis.UpdateGrund) oder ein Prüfcode.
	Grund   string
	Version version.Version
}

// imCheckpoint meldet, ob der Wartungscheckpoint die Daten einer Komponente
// enthält.
func imCheckpoint(komponente string, mitEtherpad bool) bool {
	switch komponente {
	case "admin", "mail", "vpn", "betrieb":
		return true
	case "etherpad":
		return mitEtherpad
	}
	return false
}

// Schritte meldet den Fortschritt an den Job.
type Schritte interface {
	Schritt(i int)
	Herzschlag()
}

// Updater installiert Kandidaten.
type Updater struct {
	DB       *sql.DB
	Verifier *releaseverify.Verifier
	Dir      string
	Res      *platte.Reservierungen
	Now      func() time.Time
	// BetriebErsetzen schließt den Betriebsspeicher, ersetzt ihn durch die
	// Datei und öffnet ihn neu (der Aufrufer hält die Verbindung).
	BetriebErsetzen func(quelle string) error
	// Uhr liefert die Abweichung der mit NTS synchronisierten Systemuhr
	// (preflight.InstalledClock); nil überspringt die Prüfung (Tests).
	Uhr func(ctx context.Context) (float64, error)
	// SchrittBasis ist der Index des ersten Installationsschritts im Job.
	SchrittBasis int
	// NetzBestaetigen lässt eine Firewall-/SSH-Änderung zu; der Installer
	// wartet dann auf die Bestätigung aus einer zweiten SSH-Verbindung
	// (Jobart update-netz, nur root im Terminal).
	NetzBestaetigen bool
}

// verwaltungsdienste werden für Checkpoint und Update angehalten.
var verwaltungsdienste = []string{"admin", "mail", "vpn"}

func systemctl(ctx context.Context, args ...string) error {
	r, err := sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: args, Timeout: 2 * time.Minute})
	if err == nil && r.ExitCode != 0 {
		err = fmt.Errorf("systemctl %v: Code %d", args, r.ExitCode)
	}
	return err
}

// Installieren installiert die Freigabe ziel aus dem Kandidatenverzeichnis.
func (u *Updater) Installieren(ctx context.Context, jobID int64, ziel version.Version, fp Schritte) (Ausgang, error) {
	a := Ausgang{Version: ziel}
	st, ok, err := u1.LeseStand(ctx, u.DB)
	if err != nil || !ok {
		return a, errors.New("Freigabestand nicht lesbar")
	}
	dir := u1.Verzeichnis(u.Dir, ziel)
	man, err1 := os.ReadFile(filepath.Join(dir, manifest.EigenesManifest()))
	sig, err2 := os.ReadFile(filepath.Join(dir, manifest.EigeneSignatur()))
	if err1 != nil || err2 != nil || len(sig) > sshsig.MaxSignatureBytes {
		a.Zustand, a.Grund = "zurueckgestellt", "nutzlast"
		return a, nil
	}
	res, err := u.Verifier.Verify(ctx, releaseverify.Candidate{Manifest: man, Signature: sig, PayloadDir: dir},
		releaseverify.State{InstalledVersion: st.Installiert, InstalledManifestSHA256: st.InstalliertSHA256,
			HighestVersion: st.Hoechste, HighestManifestSHA256: st.HoechsteSHA256}, releaseverify.ModeUpdate)
	if err != nil {
		if res == nil && releaseverify.CodeOf(err) == releaseverify.CodeDowngrade {
			// Ein noch höherer Kandidat wurde inzwischen authentifiziert.
			a.Zustand, a.Grund = "zurueckgestellt", "version"
			return a, nil
		}
		a.Zustand, a.Grund = "zurueckgestellt", u1.AbgelehntParam[releaseverify.CodeOf(err)]
		return a, nil
	}
	if version.Compare(res.Manifest.Version, ziel) != 0 {
		a.Zustand, a.Grund = "zurueckgestellt", "version"
		return a, nil
	}
	// Platz: Programm entpacken, Freigabe kopieren und Checkpoint.
	prog, _ := res.Manifest.File(manifest.RoleProgram)
	var payload int64
	for _, f := range res.Manifest.Payload {
		payload += f.SizeBytes()
	}
	bedarf := uint64(prog.SizeBytes())*3 + uint64(payload) + MaxCheckpoint
	// Der Installer der neuen Freigabe migriert nur, was der Checkpoint
	// enthält; sonst gäbe es keinen Rückweg (SPEC.md 17.4).
	mitEtherpad := etherpadHauptwechsel(dir, ziel)
	for _, mg := range res.Manifest.Maintenance.Migrations {
		if !mg.Reversible && !imCheckpoint(mg.Component, mitEtherpad) {
			a.Zustand, a.Grund = "zurueckgestellt", "checkpoint"
			return a, nil
		}
	}
	if mitEtherpad {
		n, err := groesseEtherpad()
		if err != nil {
			return a, err
		}
		if n > MaxEtherpadCheckpoint {
			a.Zustand, a.Grund = "zurueckgestellt", "etherpad"
			return a, nil
		}
		bedarf += uint64(n)
	}
	// Die Freigabe kann mehr verlangen.
	bedarf = max(bedarf, uint64(res.Manifest.Maintenance.FreeBytes()))
	if u.Res != nil {
		id, err := u.Res.Reservieren(ctx, "u1-update", bedarf, 2*time.Hour)
		if errors.Is(err, platte.ErrKeinPlatz) {
			a.Zustand, a.Grund = "zurueckgestellt", "platz"
			return a, nil
		}
		if err != nil {
			return a, err
		}
		defer u.Res.Freigeben(context.Background(), id)
	}

	// --- Systemuhr -------------------------------------------------------
	// Die Vorprüfung des Installers verlangt eine mit NTS synchronisierte
	// Uhr. Kurz nach einem Neustart fehlt sie noch einige Minuten; ohne diese
	// Prüfung scheiterten neue und alte Freigabe nach angehaltenen Diensten
	// und die Rücknahme bliebe unvollständig.
	if !u.uhrAbwarten(ctx, fp) {
		a.Zustand, a.Grund = "zurueckgestellt", "zeit"
		return a, nil
	}

	// --- Wartungscheckpoint ---------------------------------------------
	fp.Schritt(u.SchrittBasis)
	cp := filepath.Join(CheckpointDir, strconv.FormatInt(jobID, 10))
	alteVersion := st.Installiert
	if err := u.checkpoint(ctx, cp, alteVersion, ziel, mitEtherpad); err != nil {
		diensteStarten(context.Background(), mitEtherpad)
		os.RemoveAll(cp)
		a.Zustand, a.Grund = "zurueckgestellt", "checkpoint"
		return a, nil
	}

	// --- Neue Freigabe installieren --------------------------------------
	fp.Schritt(u.SchrittBasis + 1)
	neuDir := filepath.Join(install.OptDir, ziel.String())
	if err := install.ExtractProgram(filepath.Join(dir, prog.Name), neuDir, ziel.String()); err != nil {
		return u.zurueck(ctx, cp, a, fp)
	}
	args := []string{"install", "--aktualisieren", "--nicht-interaktiv", "--release-dir", dir}
	if u.NetzBestaetigen {
		args = append(args, "--netz-bestaetigen")
	}
	code, err := kind(ctx, filepath.Join(neuDir, "bin", "familienwoelkchen"), fp.Herzschlag, args...)
	switch {
	case err == nil && code == install.ExitOK:
	case err == nil && code == install.ExitUpdateNetz:
		// Nichts verändert: Programmverzeichnis entfernen, Dienste wieder starten.
		os.RemoveAll(neuDir)
		diensteStarten(context.Background(), mitEtherpad)
		os.RemoveAll(cp)
		a.Zustand, a.Grund = "zurueckgestellt", "netz"
		return a, nil
	default:
		return u.zurueck(ctx, cp, a, fp)
	}

	// --- Prüfen ---------------------------------------------------------
	fp.Schritt(u.SchrittBasis + 2)
	inst, err := install.LoadState()
	if err != nil || inst == nil || inst.Version != ziel.String() || inst.Phase != install.PhaseComplete {
		return u.zurueck(ctx, cp, a, fp)
	}
	// Ab hier gilt das Update; der Checkpoint läuft nach 48 Stunden ab.
	v, err := leseVermerk(cp)
	if err == nil {
		v.Phase = PhaseFertig
		err = v.schreiben(cp)
	}
	if err != nil {
		return a, err
	}
	if _, err := u1.Abgleichen(ctx, u.DB, ziel, res.ManifestSHA256, res.Published); err != nil {
		return a, err
	}
	a.Zustand = "installiert"
	return a, nil
}

// UhrWartezeit und UhrTakt: so lange wartet ein Update auf die erste
// NTS-Synchronisierung nach einem Start, bevor es sich zurückstellt.
var (
	UhrWartezeit = 10 * time.Minute
	UhrTakt      = 10 * time.Second
)

// uhrAbwarten meldet, ob die Systemuhr synchronisiert ist, und wartet dafür
// höchstens UhrWartezeit.
func (u *Updater) uhrAbwarten(ctx context.Context, fp Schritte) bool {
	if u.Uhr == nil {
		return true
	}
	ende := time.Now().Add(UhrWartezeit)
	for {
		if off, err := u.Uhr(ctx); err == nil && off <= preflight.MaxClockOffset {
			return true
		}
		if !time.Now().Before(ende) {
			return false
		}
		fp.Herzschlag()
		select {
		case <-ctx.Done():
			return false
		case <-time.After(UhrTakt):
		}
	}
}

// zurueck nimmt das Update im selben Lauf zurück.
func (u *Updater) zurueck(ctx context.Context, cp string, a Ausgang, fp Schritte) (Ausgang, error) {
	betrieb := u.BetriebErsetzen
	if betrieb == nil {
		betrieb = func(string) error { return nil }
	}
	if err := zuruecknehmen(ctx, cp, betrieb, fp.Herzschlag); err != nil {
		// Kein weiterer Versuch von selbst: Der Auftrag meldet „offen“.
		if v, verr := leseVermerk(cp); verr == nil {
			v.Phase = PhaseOffen
			v.schreiben(cp)
		}
		a.Zustand, a.Grund = "offen", "offen"
		return a, nil
	}
	a.Zustand, a.Grund = "zurueckgenommen", "zurueckgenommen"
	return a, nil
}

func etherpadArchiv(v version.Version) string { return manifest.EtherpadName(v, manifest.EigeneArch) }

// kind führt ein Programm aus und meldet jede Ausgabezeile als Lebenszeichen
// (der Installer schreibt im nichtinteraktiven Modus strukturierte Ereignisse).
func kind(ctx context.Context, prog string, beat func(), args ...string) (int, error) {
	cmd := exec.CommandContext(ctx, prog, args...)
	cmd.Env = []string{"PATH=" + sysx.SafePath, "LC_ALL=C.UTF-8", "LANG=C.UTF-8", "DEBIAN_FRONTEND=noninteractive", "HOME=/root", install.JobUmgebung}
	cmd.Stdin = nil
	out, err := cmd.StdoutPipe()
	if err != nil {
		return -1, err
	}
	cmd.Stderr = cmd.Stdout
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	if err := cmd.Start(); err != nil {
		return -1, err
	}
	sc := bufio.NewScanner(io.LimitReader(out, 64<<20))
	sc.Buffer(make([]byte, 64<<10), 64<<10)
	for sc.Scan() {
		beat()
	}
	io.Copy(io.Discard, out)
	err = cmd.Wait()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), nil
	}
	if err != nil {
		return -1, err
	}
	return 0, nil
}
