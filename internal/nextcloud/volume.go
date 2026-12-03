package nextcloud

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// Größenregeln des Datenvolumes (SPEC.md 10.3, Entscheidung des Herausgebers
// vom 3. Dezember 2026): Der Betreiber wählt die Größe bei der Installation
// selbst. Angezeigt werden der freie Platz, der Mindestrest für alle übrigen
// Bereiche des Plattenplans und ein empfohlener Rest mit Spielraum für
// Updates und weitere Postfächer. Nextcloud erhält mindestens 5 GB.
const (
	GiB = uint64(1) << 30
	GB  = uint64(1_000_000_000)
	// MindestGroesse ist die kleinste wählbare Volumegröße.
	MindestGroesse = 5 * GB
	// Spielraum ist der empfohlene zusätzliche freie Platz über dem
	// Mindestrest (größere Updates, Debian-Hauptversionen, weitere
	// Postfächer und Testadressen).
	Spielraum = 5 * GiB
	// Raster der Volumegröße (ganze MiB).
	raster = uint64(1) << 20
)

// ErrZuWenigPlatz meldet, dass das Volume die Mindestgröße nicht erreicht.
var ErrZuWenigPlatz = errors.New("zu wenig freier Platz für das Nextcloud-Volume")

// Platzwahl beschreibt die Auswahl der Volumegröße für eine Anzeige.
type Platzwahl struct {
	Frei          uint64 // nutzbarer freier Platz jetzt
	RestMin       uint64 // muss für alle übrigen Bereiche frei bleiben
	RestEmpfohlen uint64 // sinnvoller freier Rest mit Spielraum
	Max           uint64 // größtmögliche Volumegröße (Raster)
	Empfohlen     uint64 // Empfehlung (Raster, mindestens MindestGroesse)
}

// Waehlbar berechnet die Auswahl aus dem freien Platz und dem Mindestrest
// (aus dem Plattenplan, preflight.RestBeiInstallation bzw.
// preflight.FreiNachNextcloud). zusatz ist die Untergrenze einer Auswahl
// (MindestGroesse bei der Anlage, 1 GiB beim Vergrößern).
func Waehlbar(frei, restMin, zusatz uint64) (Platzwahl, error) {
	p := Platzwahl{Frei: frei, RestMin: restMin, RestEmpfohlen: restMin + Spielraum}
	if frei < restMin+zusatz {
		return p, fmt.Errorf("%w: frei %s, nötig mindestens %s (%s für Nextcloud und %s für alle übrigen Bereiche)",
			ErrZuWenigPlatz, GBText(frei), GBText(restMin+zusatz), GBText(zusatz), GBText(restMin))
	}
	p.Max = (frei - restMin) / raster * raster
	p.Empfohlen = p.Max
	if frei > p.RestEmpfohlen && frei-p.RestEmpfohlen >= zusatz {
		p.Empfohlen = (frei - p.RestEmpfohlen) / GB * GB
		if p.Empfohlen < zusatz {
			p.Empfohlen = zusatz
		}
	} else {
		p.Empfohlen = zusatz
	}
	return p, nil
}

// MaxGB und EmpfohlenGB sind die ganzen GB der Grenzen für die Eingabe.
func (p Platzwahl) MaxGB() int       { return int(p.Max / GB) }
func (p Platzwahl) EmpfohlenGB() int { return int(p.Empfohlen / GB) }

// Groesse prüft eine Eingabe in ganzen GB gegen die Auswahl und liefert die
// Volumegröße in Bytes (auf ganze MiB abgerundet).
func (p Platzwahl) Waehle(gb int, zusatz uint64) (uint64, error) {
	if gb <= 0 {
		return 0, errors.New("bitte eine ganze Zahl von GB angeben")
	}
	b := uint64(gb) * GB / raster * raster
	if b+raster <= zusatz {
		return 0, fmt.Errorf("mindestens %d GB", zusatz/GB)
	}
	if b > p.Max {
		return 0, fmt.Errorf("höchstens %d GB, sonst bleiben weniger als %s für die übrigen Bereiche frei", p.MaxGB(), GBText(p.RestMin))
	}
	return b, nil
}

// GBText formatiert Bytes als GB mit einer Nachkommastelle.
func GBText(b uint64) string {
	s := fmt.Sprintf("%.1f GB", float64(b)/float64(GB))
	return strings.Replace(s, ".", ",", 1)
}

// Groesse prüft eine gewählte Volumegröße beim Anlegen gegen den dann freien
// Platz: Nach der Anlage müssen freiLassen Bytes frei bleiben.
func Groesse(frei, freiLassen, gewaehlt uint64) (uint64, error) {
	if gewaehlt < MindestGroesse-raster {
		return 0, fmt.Errorf("%w: gewählt %s, mindestens %s", ErrZuWenigPlatz, GBText(gewaehlt), GBText(MindestGroesse))
	}
	if frei < freiLassen+gewaehlt {
		return 0, fmt.Errorf("%w: frei %s, nötig %s (%s für Nextcloud und %s für alle übrigen Bereiche)",
			ErrZuWenigPlatz, GBText(frei), GBText(freiLassen+gewaehlt), GBText(gewaehlt), GBText(freiLassen))
	}
	return gewaehlt / raster * raster, nil
}

// Belegung vergleicht die belegten Blöcke der Volumedatei mit ihrer Größe.
type Belegung struct {
	Groesse, Belegt uint64
}

// Vollstaendig meldet, ob die Datei vollständig belegt ist.
func (b Belegung) Vollstaendig() bool { return b.Belegt >= b.Groesse }

// Fehlend ist der nicht belegte Anteil in Bytes.
func (b Belegung) Fehlend() uint64 {
	if b.Belegt >= b.Groesse {
		return 0
	}
	return b.Groesse - b.Belegt
}

// LeseBelegung liest Größe und belegte Blöcke der Volumedatei.
func LeseBelegung(path string) (Belegung, error) {
	var st syscall.Stat_t
	if err := syscall.Stat(path, &st); err != nil {
		return Belegung{}, err
	}
	return Belegung{Groesse: uint64(st.Size), Belegt: uint64(st.Blocks) * 512}, nil
}

// MountUnitText ist die systemd-Mount-Unit (nicht fstab, damit Debians
// fstrim.timer das Volume nicht erreicht; SPEC.md 10.3).
func MountUnitText() string {
	return `# FamilienWölkchen: vorab belegtes Datenvolume für Nextcloud (SPEC.md 10.3).
# Bewusst nicht in /etc/fstab: Debians fstrim.timer würde sonst die Belegung freigeben.
[Unit]
Description=FamilienWölkchen Nextcloud-Datenvolume
DefaultDependencies=no
After=local-fs-pre.target
Before=local-fs.target
ConditionPathExists=` + VolumeImage + `

[Mount]
What=` + VolumeImage + `
Where=` + Mount + `
Type=ext4
Options=loop,nodiscard,nosuid,nodev,noexec

[Install]
WantedBy=local-fs.target
`
}

// VolumeAnlegen belegt die Datei vollständig vorab und formatiert sie ohne
// Discard. Eine vorhandene Datei bleibt unverändert (wiederholbar).
func VolumeAnlegen(ctx context.Context, groesse uint64, beat sysx.Beat) (neu bool, err error) {
	if _, err := os.Stat(VolumeImage); err == nil {
		return false, nil
	}
	if err := os.MkdirAll(StateDir, 0o755); err != nil {
		return false, err
	}
	tmp := VolumeImage + ".neu"
	os.Remove(tmp)
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "fallocate", Args: []string{"-l", fmt.Sprint(groesse), tmp}, Timeout: 10 * time.Minute, Beat: beat}); err != nil {
		os.Remove(tmp)
		return false, fmt.Errorf("Volume nicht vorab belegbar: %w", err)
	}
	b, err := LeseBelegung(tmp)
	if err != nil || !b.Vollstaendig() {
		os.Remove(tmp)
		return false, errors.New("Volume nach fallocate nicht vollständig belegt")
	}
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "mkfs.ext4", Args: []string{"-q", "-F", "-m", "0", "-E", "nodiscard,lazy_itable_init=0,lazy_journal_init=0", "-L", "fw-nextcloud", tmp},
		Timeout: 10 * time.Minute, Beat: beat}); err != nil {
		os.Remove(tmp)
		return false, fmt.Errorf("Volume nicht formatierbar: %w", err)
	}
	// mkfs.ext4 nullt Inode-Tabellen und Journal auf regulären Dateien per
	// Punch-Hole und gibt dabei Belegung frei (S4-Laborbefund); deshalb
	// nachbelegen und erst danach die vollständige Belegung verlangen.
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "fallocate", Args: []string{"--keep-size", "-l", fmt.Sprint(groesse), tmp}, Timeout: 10 * time.Minute, Beat: beat}); err != nil {
		os.Remove(tmp)
		return false, fmt.Errorf("Volume nach dem Formatieren nicht nachbelegbar: %w", err)
	}
	if b, err := LeseBelegung(tmp); err != nil || !b.Vollstaendig() {
		os.Remove(tmp)
		return false, errors.New("Volume nach dem Formatieren nicht vollständig belegt")
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return false, err
	}
	return true, os.Rename(tmp, VolumeImage)
}

// Nachbelegen belegt fehlende Bereiche der Volumedatei mit fallocate
// (stündlicher Selbsttest, SPEC.md 10.3). Liefert die Belegung danach.
func Nachbelegen(ctx context.Context) (vorher, nachher Belegung, err error) {
	vorher, err = LeseBelegung(VolumeImage)
	if err != nil || vorher.Vollstaendig() {
		return vorher, vorher, err
	}
	// --keep-size: nur Löcher füllen, Größe unverändert.
	_, err = sysx.Output(ctx, sysx.Cmd{Prog: "fallocate", Args: []string{"--keep-size", "-l", fmt.Sprint(vorher.Groesse), VolumeImage}, Timeout: 10 * time.Minute})
	nachher, _ = LeseBelegung(VolumeImage)
	if err == nil && !nachher.Vollstaendig() {
		err = errors.New("Volume nach fallocate weiterhin nicht vollständig belegt")
	}
	return vorher, nachher, err
}

// Vergroessern erweitert Datei und Dateisystem im laufenden Betrieb
// (fallocate und resize2fs; Verkleinern ist nicht möglich).
func Vergroessern(ctx context.Context, um uint64) error {
	b, err := LeseBelegung(VolumeImage)
	if err != nil {
		return err
	}
	neu := b.Groesse + um
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "fallocate", Args: []string{"-l", fmt.Sprint(neu), VolumeImage}, Timeout: 10 * time.Minute}); err != nil {
		return err
	}
	dev, err := loopGeraet(ctx)
	if err != nil {
		return err
	}
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "losetup", Args: []string{"--set-capacity", dev}, Timeout: time.Minute}); err != nil {
		return err
	}
	_, err = sysx.Output(ctx, sysx.Cmd{Prog: "resize2fs", Args: []string{dev}, Timeout: 30 * time.Minute})
	return err
}

func loopGeraet(ctx context.Context) (string, error) {
	out, err := sysx.Output(ctx, sysx.Cmd{Prog: "findmnt", Args: []string{"-n", "-o", "SOURCE", "--target", Mount}, Timeout: 10 * time.Second})
	if err != nil {
		return "", err
	}
	dev := string(trimNL(out))
	if len(dev) < 10 || dev[:9] != "/dev/loop" {
		return "", errors.New("Nextcloud-Volume ist nicht eingehängt")
	}
	return dev, nil
}

func trimNL(b []byte) []byte {
	for len(b) > 0 && (b[len(b)-1] == '\n' || b[len(b)-1] == ' ') {
		b = b[:len(b)-1]
	}
	return b
}

// VolumeFrei liefert freien und gesamten Platz im Volume.
func VolumeFrei() (frei, gesamt uint64, err error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(Mount, &s); err != nil {
		return 0, 0, err
	}
	return s.Bavail * uint64(s.Bsize), s.Blocks * uint64(s.Bsize), nil
}

// Eingehaengt meldet, ob das Volume eingehängt ist (anderes Gerät als /srv).
func Eingehaengt() bool {
	var a, b syscall.Stat_t
	if syscall.Stat(Mount, &a) != nil || syscall.Stat("/srv", &b) != nil {
		return false
	}
	return a.Dev != b.Dev
}
