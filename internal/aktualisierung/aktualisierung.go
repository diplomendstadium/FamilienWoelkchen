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
package aktualisierung

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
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
	"github.com/diplomendstadium/FamilienWoelkchen/internal/zugang"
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
	if err := u.checkpoint(ctx, cp, alteVersion); err != nil {
		os.RemoveAll(cp)
		for _, d := range verwaltungsdienste {
			systemctl(context.Background(), "start", "familienwoelkchen-verwaltung@"+d+".service")
		}
		a.Zustand, a.Grund = "zurueckgestellt", "checkpoint"
		return a, nil
	}

	// --- Neue Freigabe installieren --------------------------------------
	fp.Schritt(u.SchrittBasis + 1)
	neuDir := filepath.Join(install.OptDir, ziel.String())
	if err := install.ExtractProgram(filepath.Join(dir, prog.Name), neuDir, ziel.String()); err != nil {
		return u.zuruecknehmen(ctx, cp, alteVersion, a, fp)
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
		for _, d := range verwaltungsdienste {
			systemctl(context.Background(), "start", "familienwoelkchen-verwaltung@"+d+".service")
		}
		os.RemoveAll(cp)
		a.Zustand, a.Grund = "zurueckgestellt", "netz"
		return a, nil
	default:
		return u.zuruecknehmen(ctx, cp, alteVersion, a, fp)
	}

	// --- Prüfen ---------------------------------------------------------
	fp.Schritt(u.SchrittBasis + 2)
	inst, err := install.LoadState()
	if err != nil || inst == nil || inst.Version != ziel.String() || inst.Phase != install.PhaseComplete {
		return u.zuruecknehmen(ctx, cp, alteVersion, a, fp)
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

// checkpoint sichert Zustand, Konfiguration und Datenbanken.
func (u *Updater) checkpoint(ctx context.Context, cp string, alt version.Version) error {
	if err := os.MkdirAll(cp, 0o700); err != nil {
		return err
	}
	for _, d := range verwaltungsdienste {
		if err := systemctl(ctx, "stop", "familienwoelkchen-verwaltung@"+d+".service"); err != nil {
			return err
		}
	}
	var groesse int64
	kopie := func(src, name string) error {
		st, err := os.Lstat(src)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil || !st.Mode().IsRegular() {
			return fmt.Errorf("%s: keine reguläre Datei", src)
		}
		groesse += st.Size()
		if groesse > MaxCheckpoint {
			return errors.New("Checkpoint überschreitet den Platzdeckel")
		}
		b, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(cp, name), b, 0o600)
	}
	if err := kopie(install.StateFile, "installation.json"); err != nil {
		return err
	}
	if err := kopie(zugang.ConfigPath, "verwaltung.json"); err != nil {
		return err
	}
	for _, d := range verwaltungsdienste {
		for _, suf := range []string{"", "-wal", "-shm"} {
			if err := kopie(zugang.DBPath(d)+suf, "verwaltung-"+d+".db"+suf); err != nil {
				return err
			}
		}
	}
	if _, err := u.DB.ExecContext(ctx, `VACUUM INTO ?`, filepath.Join(cp, "betrieb.db")); err != nil {
		return err
	}
	ziel, err := os.Readlink(install.BinLink)
	if err != nil {
		return err
	}
	meta, _ := json.Marshal(map[string]string{"version": alt.String(), "programm": ziel, "vollstaendig": "ja"})
	return os.WriteFile(filepath.Join(cp, "checkpoint.json"), meta, 0o600)
}

// zuruecknehmen spielt den Checkpoint zurück und wiederholt den Installer
// der alten Version.
func (u *Updater) zuruecknehmen(ctx context.Context, cp string, alt version.Version, a Ausgang, fp Schritte) (Ausgang, error) {
	ctx = context.WithoutCancel(ctx)
	fp.Herzschlag()
	var meta map[string]string
	b, err := os.ReadFile(filepath.Join(cp, "checkpoint.json"))
	if err != nil || json.Unmarshal(b, &meta) != nil || meta["vollstaendig"] != "ja" {
		a.Zustand, a.Grund = "offen", "offen"
		return a, nil
	}
	fehler := 0
	pruef := func(err error) {
		if err != nil {
			fehler++
		}
	}
	// Programm zurück.
	tmp := install.BinLink + ".fw-zurueck"
	os.Remove(tmp)
	pruef(os.Symlink(meta["programm"], tmp))
	pruef(os.Rename(tmp, install.BinLink))
	// Dienste mit Datenbanken anhalten, Dateien zurückspielen.
	for _, d := range verwaltungsdienste {
		systemctl(ctx, "stop", "familienwoelkchen-verwaltung@"+d+".service")
	}
	systemctl(ctx, "stop", "familienwoelkchen-broker.service")
	zurueck := func(name, ziel string, uid, gid int) {
		data, err := os.ReadFile(filepath.Join(cp, name))
		if errors.Is(err, os.ErrNotExist) {
			os.Remove(ziel)
			return
		}
		if err != nil {
			fehler++
			return
		}
		_, err = sysx.WriteFileAtomic(ziel, data, 0o600, uid, gid)
		pruef(err)
	}
	zurueck("installation.json", install.StateFile, 0, 0)
	if data, err := os.ReadFile(filepath.Join(cp, "verwaltung.json")); err == nil {
		_, err = sysx.WriteFileAtomic(zugang.ConfigPath, data, 0o644, 0, 0)
		pruef(err)
	}
	for _, d := range verwaltungsdienste {
		st, err := os.Stat(zugang.DataDir(d))
		if err != nil {
			fehler++
			continue
		}
		sys := st.Sys().(*syscall.Stat_t)
		for _, suf := range []string{"", "-wal", "-shm"} {
			zurueck("verwaltung-"+d+".db"+suf, zugang.DBPath(d)+suf, int(sys.Uid), int(sys.Gid))
		}
	}
	if u.BetriebErsetzen != nil {
		pruef(u.BetriebErsetzen(filepath.Join(cp, "betrieb.db")))
	}
	// Installer der alten Version stellt deren Vorlagen und Dienste wieder her.
	code, err := kind(ctx, install.BinLink, fp.Herzschlag, "install", "--nicht-interaktiv")
	if err != nil || code != install.ExitOK {
		fehler++
	}
	systemctl(ctx, "start", "familienwoelkchen-broker.service")
	if fehler > 0 {
		a.Zustand, a.Grund = "offen", "offen"
		return a, nil
	}
	a.Zustand, a.Grund = "zurueckgenommen", "zurueckgenommen"
	os.RemoveAll(filepath.Join(install.OptDir, a.Version.String()))
	return a, nil
}

// kind führt ein Programm aus und meldet jede Ausgabezeile als Lebenszeichen
// (der Installer schreibt im nichtinteraktiven Modus strukturierte Ereignisse).
func kind(ctx context.Context, prog string, beat func(), args ...string) (int, error) {
	cmd := exec.CommandContext(ctx, prog, args...)
	cmd.Env = []string{"PATH=" + sysx.SafePath, "LC_ALL=C.UTF-8", "LANG=C.UTF-8", "DEBIAN_FRONTEND=noninteractive", "HOME=/root"}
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

// CheckpointsAufraeumen entfernt Checkpoints, die älter als 48 Stunden sind.
func CheckpointsAufraeumen(now time.Time) error {
	ents, err := os.ReadDir(CheckpointDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range ents {
		info, err := e.Info()
		if err == nil && now.Sub(info.ModTime()) > CheckpointAufbewahrung {
			os.RemoveAll(filepath.Join(CheckpointDir, e.Name()))
		}
	}
	return nil
}
