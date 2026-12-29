package aktualisierung

// Wartungscheckpoint eines Updates (SPEC.md 17.4) mit Vermerk: Der Vermerk
// nennt die Phase des Laufs. Bricht der Jobausführer mitten im Update ab
// (Stromausfall, Speichermangel), erkennt der nächste Start daran den
// unterbrochenen Lauf und bringt den Server auf den alten Stand zurück, bevor er
// den Betriebsspeicher öffnet oder Aufträge annimmt (Audit v2.3, H-2).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/etherpad"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/zugang"
)

// Phasen eines Updatelaufs im Vermerk des Checkpoints.
const (
	PhaseSichern         = "sichern"         // Dienste angehalten, Checkpoint noch unvollständig
	PhaseInstallation    = "installation"    // Checkpoint vollständig, Installer läuft
	PhaseRuecknahme      = "ruecknahme"      // Rücknahme läuft
	PhaseFertig          = "fertig"          // neue Version vollständig installiert
	PhaseZurueckgenommen = "zurueckgenommen" // alter Stand vollständig wieder da
	PhaseOffen           = "offen"           // Rücknahme auch nach MaxVersuche unvollständig
)

// MaxVersuche begrenzt die Rücknahmen je Lauf (Abstürze und Fehler zusammen).
const MaxVersuche = 3

// MaxEtherpadCheckpoint begrenzt die Kopie der Etherpad-Datenbank (SPEC.md 17.4).
const MaxEtherpadCheckpoint = 1 << 30

// Vermerk ist checkpoint.json.
type Vermerk struct {
	Version      string `json:"version"`      // Stand vor dem Update
	Programm     string `json:"programm"`     // Ziel des Programm-Symlinks vor dem Update
	Vollstaendig string `json:"vollstaendig"` // „ja“, sobald alle Dateien gesichert sind
	Ziel         string `json:"ziel,omitempty"`
	Phase        string `json:"phase,omitempty"`
	Versuche     int    `json:"versuche,omitempty"`
	Etherpad     bool   `json:"etherpad,omitempty"` // Etherpad-Datenbank ist enthalten
}

func (v Vermerk) aktiv() bool {
	return v.Phase == PhaseSichern || v.Phase == PhaseInstallation || v.Phase == PhaseRuecknahme
}

// orte sind die Pfade und Hilfen eines Laufs; im Test ersetzbar.
type orte struct {
	checkpoints, binLink, optDir, zustand, konfig, betrieb string
	datenDir, dbPfad                                       func(string) string
	etherpadDB                                             string
	systemctl                                              func(ctx context.Context, args ...string) error
	// kind ist der alte Installer bei einer Rücknahme, neu der der neuen Freigabe.
	kind      func(ctx context.Context, prog string, beat func(), args ...string) (int, error)
	neu       func(ctx context.Context, prog string, zeile func(string), args ...string) (int, error)
	entpacken func(archiv, dir, ver string) error
	geladen   func() (*install.State, error)
}

var ort = orte{
	checkpoints: CheckpointDir, binLink: install.BinLink, optDir: install.OptDir, zustand: install.StateFile,
	konfig: zugang.ConfigPath, betrieb: betriebdb.Path, datenDir: zugang.DataDir, dbPfad: zugang.DBPath,
	etherpadDB: etherpad.DataDir + "/etherpad.db", systemctl: systemctl, kind: kindRuecknahme, neu: kind,
	entpacken: install.ExtractProgram, geladen: install.LoadState,
}

func leseVermerk(cp string) (Vermerk, error) {
	var v Vermerk
	b, err := os.ReadFile(filepath.Join(cp, "checkpoint.json"))
	if err == nil {
		err = json.Unmarshal(b, &v)
	}
	return v, err
}

func (v Vermerk) schreiben(cp string) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = sysx.WriteFileAtomic(filepath.Join(cp, "checkpoint.json"), b, 0o600, os.Geteuid(), os.Getegid())
	return err
}

// dateiKopie kopiert eine Datei in den Checkpoint, ohne Symlinks eines Dienstes
// zu folgen, und liefert ihre Größe. Eine fehlende Datei ist kein Fehler.
func dateiKopie(src, dst string, grenze int64) (int64, error) {
	f, err := sysx.DateiOeffnen(src)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer f.Close()
	z, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL|unix.O_NOFOLLOW, 0o600)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(z, io.LimitReader(f, grenze+1))
	if err == nil && n > grenze {
		err = errors.New("Checkpoint überschreitet den Platzdeckel")
	}
	if err == nil {
		err = z.Sync()
	}
	if cerr := z.Close(); err == nil {
		err = cerr
	}
	return n, err
}

var dbEndungen = []string{"", "-wal", "-shm"}

// diensteStarten startet, was der Checkpoint angehalten hat.
func diensteStarten(ctx context.Context, mitEtherpad bool) error {
	var fehler []error
	for _, d := range verwaltungsdienste {
		fehler = append(fehler, ort.systemctl(ctx, "start", "familienwoelkchen-verwaltung@"+d+".service"))
	}
	if mitEtherpad {
		fehler = append(fehler, ort.systemctl(ctx, "start", etherpad.Unit))
	}
	return errors.Join(fehler...)
}

// etherpadHauptwechsel meldet, ob die Freigabe in dir eine andere
// Etherpad-Hauptversion bringt als die eingerichtete. Ist eine Angabe nicht
// lesbar, gilt sie als Wechsel: lieber ein Checkpoint zu viel.
func etherpadHauptwechsel(dir string, ziel version.Version) bool {
	if !etherpad.Installiert() {
		return false
	}
	alt := etherpad.InstallierteVersion()
	neu, err := etherpad.BuendelVersion(filepath.Join(dir, etherpadArchiv(ziel)))
	return err != nil || hauptversion(alt) == "" || hauptversion(alt) != hauptversion(neu)
}

func hauptversion(v string) string {
	h, _, _ := strings.Cut(v, ".")
	return h
}

// groesseEtherpad ist der Platzbedarf der Datenbankkopie.
func groesseEtherpad() (int64, error) {
	var n int64
	for _, suf := range dbEndungen {
		f, err := sysx.DateiOeffnen(ort.etherpadDB + suf)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return 0, err
		}
		st, err := f.Stat()
		f.Close()
		if err != nil {
			return 0, err
		}
		n += st.Size()
	}
	return n, nil
}

// checkpoint sichert Zustand, Konfiguration und Datenbanken; bei einem Wechsel
// der Etherpad-Hauptversion zusätzlich die Etherpad-Datenbank.
func (u *Updater) checkpoint(ctx context.Context, cp string, alt, ziel version.Version, mitEtherpad bool) error {
	if err := os.MkdirAll(cp, 0o700); err != nil {
		return err
	}
	programm, err := os.Readlink(ort.binLink)
	if err != nil {
		return err
	}
	v := Vermerk{Version: alt.String(), Programm: programm, Ziel: ziel.String(), Phase: PhaseSichern, Etherpad: mitEtherpad}
	if err := v.schreiben(cp); err != nil {
		return err
	}
	for _, d := range verwaltungsdienste {
		if err := ort.systemctl(ctx, "stop", "familienwoelkchen-verwaltung@"+d+".service"); err != nil {
			return err
		}
	}
	rest := int64(MaxCheckpoint)
	kopie := func(src, name string) error {
		n, err := dateiKopie(src, filepath.Join(cp, name), rest)
		rest -= n
		return err
	}
	if err := kopie(ort.zustand, "installation.json"); err != nil {
		return err
	}
	if err := kopie(ort.konfig, "verwaltung.json"); err != nil {
		return err
	}
	for _, d := range verwaltungsdienste {
		for _, suf := range dbEndungen {
			if err := kopie(ort.dbPfad(d)+suf, "verwaltung-"+d+".db"+suf); err != nil {
				return err
			}
		}
	}
	if mitEtherpad {
		if err := ort.systemctl(ctx, "stop", etherpad.Unit); err != nil {
			return err
		}
		rest := int64(MaxEtherpadCheckpoint)
		for _, suf := range dbEndungen {
			n, err := dateiKopie(ort.etherpadDB+suf, filepath.Join(cp, "etherpad.db"+suf), rest)
			if err != nil {
				return err
			}
			rest -= n
		}
	}
	if _, err := u.DB.ExecContext(ctx, `VACUUM INTO ?`, filepath.Join(cp, "betrieb.db")); err != nil {
		return err
	}
	v.Vollstaendig, v.Phase = "ja", PhaseInstallation
	return v.schreiben(cp)
}

// zurueckspielen ersetzt ziel durch die Datei name des Checkpoints. Fehlt sie
// dort, gab es sie vor dem Update nicht: dann wird ziel entfernt.
func zurueckspielen(cp, name, ziel string, modus os.FileMode, uid, gid int) error {
	f, err := os.Open(filepath.Join(cp, name))
	if errors.Is(err, os.ErrNotExist) {
		if err := os.Remove(ziel); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = sysx.WriteReaderAtomic(ziel, f, modus, uid, gid)
	return err
}

func besitzer(dir string) (int, int, error) {
	st, err := os.Stat(dir)
	if err != nil {
		return 0, 0, err
	}
	s := st.Sys().(*syscall.Stat_t)
	return int(s.Uid), int(s.Gid), nil
}

// zuruecknehmen spielt den Checkpoint zurück und wiederholt den Installer der
// alten Version. betrieb ersetzt den Betriebsspeicher. Jeder Schritt ist
// wiederholbar; ein Absturz mittendrin setzt beim nächsten Start neu an.
func zuruecknehmen(ctx context.Context, cp string, betrieb func(quelle string) error, beat func()) error {
	ctx = context.WithoutCancel(ctx)
	beat()
	v, err := leseVermerk(cp)
	if err != nil || v.Vollstaendig != "ja" {
		return errors.New("Checkpoint unvollständig")
	}
	v.Phase = PhaseRuecknahme
	v.Versuche++
	if err := v.schreiben(cp); err != nil {
		return err
	}
	var fehler []error
	pruef := func(err error) {
		if err != nil {
			fehler = append(fehler, err)
		}
	}
	// Programm zurück.
	tmp := ort.binLink + ".fw-zurueck"
	os.Remove(tmp)
	pruef(os.Symlink(v.Programm, tmp))
	pruef(os.Rename(tmp, ort.binLink))
	// Dienste mit Datenbanken anhalten, Dateien zurückspielen.
	for _, d := range verwaltungsdienste {
		ort.systemctl(ctx, "stop", "familienwoelkchen-verwaltung@"+d+".service")
	}
	ort.systemctl(ctx, "stop", "familienwoelkchen-broker.service")
	eu, eg := os.Geteuid(), os.Getegid()
	pruef(zurueckspielen(cp, "installation.json", ort.zustand, 0o600, eu, eg))
	if _, err := os.Stat(filepath.Join(cp, "verwaltung.json")); err == nil {
		pruef(zurueckspielen(cp, "verwaltung.json", ort.konfig, 0o644, eu, eg))
	}
	for _, d := range verwaltungsdienste {
		uid, gid, err := besitzer(ort.datenDir(d))
		if err != nil {
			pruef(err)
			continue
		}
		for _, suf := range dbEndungen {
			pruef(zurueckspielen(cp, "verwaltung-"+d+".db"+suf, ort.dbPfad(d)+suf, 0o600, uid, gid))
		}
	}
	if v.Etherpad {
		// Datenbank und Code gemeinsam: Den alten Code verlinkt der Installer
		// der alten Version und startet Etherpad danach neu.
		pruef(ort.systemctl(ctx, "stop", etherpad.Unit))
		if uid, gid, err := besitzer(filepath.Dir(ort.etherpadDB)); err != nil {
			pruef(err)
		} else {
			for _, suf := range dbEndungen {
				pruef(zurueckspielen(cp, "etherpad.db"+suf, ort.etherpadDB+suf, 0o600, uid, gid))
			}
		}
	}
	pruef(betrieb(filepath.Join(cp, "betrieb.db")))
	// Installer der alten Version stellt deren Vorlagen und Dienste wieder her.
	code, err := ort.kind(ctx, ort.binLink, beat, "install", "--nicht-interaktiv")
	if err != nil || code != install.ExitOK {
		pruef(fmt.Errorf("Installer der alten Version: Code %d, %v", code, err))
	}
	ort.systemctl(ctx, "start", "familienwoelkchen-broker.service")
	if v.Etherpad {
		pruef(ort.systemctl(ctx, "start", etherpad.Unit))
	}
	if err := errors.Join(fehler...); err != nil {
		// Der alte Installer hätte die Dienste gestartet; er kam nicht so weit.
		diensteStarten(ctx, v.Etherpad)
		if v.Versuche >= MaxVersuche {
			v.Phase = PhaseOffen
			v.schreiben(cp)
		}
		return err
	}
	v.Phase = PhaseZurueckgenommen
	if z, err := version.Parse(v.Ziel); err == nil && v.Ziel != v.Version {
		os.RemoveAll(filepath.Join(ort.optDir, z.String()))
	}
	return v.schreiben(cp)
}

// Unterbrochen liefert den Checkpoint eines Laufs, der ohne Abschluss endete.
// Der Aufrufer ist der einzige Jobausführer; ein laufendes Update gibt es daher
// nicht.
func Unterbrochen() (cp string, ok bool) {
	ents, _ := os.ReadDir(ort.checkpoints)
	for _, e := range ents {
		p := filepath.Join(ort.checkpoints, e.Name())
		if _, err := strconv.ParseInt(e.Name(), 10, 64); err != nil || !e.IsDir() {
			continue
		}
		if v, err := leseVermerk(p); err == nil && v.aktiv() {
			return p, true
		}
	}
	return "", false
}

// Fortsetzen beendet einen unterbrochenen Lauf: War der Installer schon fertig,
// gilt das Update; sonst kommt der alte Stand zurück. Der Betriebsspeicher darf
// noch nicht geöffnet sein. zurueck meldet, dass das Programm gewechselt hat; der
// Aufrufer startet dann dieses, damit nicht die neue Version den alten
// Betriebsspeicher migriert.
func Fortsetzen(ctx context.Context, cp string, uhr func(context.Context) (float64, error)) (zurueck bool, err error) {
	v, err := leseVermerk(cp)
	if err != nil {
		return false, err
	}
	switch v.Phase {
	case PhaseSichern:
		// Noch nichts verändert, nur Dienste angehalten.
		if err := diensteStarten(ctx, v.Etherpad); err != nil {
			return false, err
		}
		return false, os.RemoveAll(cp)
	case PhaseInstallation:
		if st, err := ort.geladen(); err == nil && st != nil && st.Phase == install.PhaseComplete && st.Version == v.Ziel {
			v.Phase = PhaseFertig
			if err := v.schreiben(cp); err != nil {
				return false, err
			}
			return false, diensteStarten(ctx, v.Etherpad)
		}
	case PhaseRuecknahme:
		if v.Versuche >= MaxVersuche {
			// Die angehaltenen Verwaltungsdienste laufen trotzdem wieder;
			// sonst fehlten sie bis zum nächsten Aufruf der Seiten.
			startErr := diensteStarten(ctx, v.Etherpad)
			v.Phase = PhaseOffen
			return false, errors.Join(v.schreiben(cp), startErr)
		}
	default:
		return false, nil
	}
	// Nach einem Neustart ist die Uhr erst nach einigen Minuten synchronisiert;
	// vorher lehnt der Installer ab. Das zählt nicht als Versuch.
	if !(&Updater{Uhr: uhr}).uhrAbwarten(ctx, stumm{}) {
		return false, errors.New("Systemuhr noch nicht synchronisiert")
	}
	err = zuruecknehmen(ctx, cp, betriebDateiErsetzen, func() {})
	return true, err
}

type stumm struct{}

func (stumm) Schritt(int) {}
func (stumm) Herzschlag() {}

// betriebDateiErsetzen ersetzt den nicht geöffneten Betriebsspeicher.
func betriebDateiErsetzen(quelle string) error {
	f, err := os.Open(quelle)
	if err != nil {
		return err
	}
	defer f.Close()
	for _, suf := range []string{"-wal", "-shm"} {
		if err := os.Remove(ort.betrieb + suf); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	_, err = sysx.WriteReaderAtomic(ort.betrieb, f, 0o600, os.Geteuid(), os.Getegid())
	return err
}

// LaufErgebnis nennt Phase und Zielversion des Updates im Auftrag jobID (leer,
// wenn es dazu keinen Checkpoint gibt).
func LaufErgebnis(jobID int64) (phase, ziel string) {
	v, err := leseVermerk(filepath.Join(ort.checkpoints, strconv.FormatInt(jobID, 10)))
	if err != nil {
		return "", ""
	}
	return v.Phase, v.Ziel
}

// AltbestandMarkieren kennzeichnet den Checkpoint eines Laufs, den eine Version
// vor v2.4 ohne Vermerk begonnen hat und der ohne Abschluss endete. ok meldet,
// dass Fortsetzen ihn jetzt zurücknimmt.
func AltbestandMarkieren(jobID int64) (ok bool, err error) {
	cp := filepath.Join(ort.checkpoints, strconv.FormatInt(jobID, 10))
	v, err := leseVermerk(cp)
	if err != nil || v.Phase != "" || v.Vollstaendig != "ja" {
		return false, nil
	}
	st, err := ort.geladen()
	if err != nil || st == nil {
		return false, err
	}
	if st.Phase == install.PhaseComplete {
		return false, nil // Installer war fertig oder hatte noch nicht begonnen
	}
	v.Ziel, v.Phase = st.Version, PhaseInstallation
	return true, v.schreiben(cp)
}

// CheckpointsAufraeumen entfernt Checkpoints abgeschlossener Läufe nach 48
// Stunden. Unterbrochene Läufe und eine offene Rücknahme behalten ihren, solange
// die Installation unvollständig ist: Er ist dann der einzige Rückweg.
func CheckpointsAufraeumen(now time.Time) error {
	ents, err := os.ReadDir(ort.checkpoints)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	st, serr := ort.geladen()
	fertig := serr == nil && st != nil && st.Phase == install.PhaseComplete
	var fehler []error
	for _, e := range ents {
		p := filepath.Join(ort.checkpoints, e.Name())
		v, verr := leseVermerk(p)
		if verr == nil && (v.aktiv() || v.Phase == PhaseOffen && !fertig) {
			continue
		}
		info, err := os.Lstat(filepath.Join(p, "checkpoint.json"))
		if err != nil {
			info, err = e.Info()
		}
		if err == nil && now.Sub(info.ModTime()) >= CheckpointAufbewahrung {
			fehler = append(fehler, os.RemoveAll(p))
		}
	}
	return errors.Join(fehler...)
}
