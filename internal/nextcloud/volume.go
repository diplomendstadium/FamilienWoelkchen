package nextcloud

import (
	"context"
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// Größenregeln des Datenvolumes (SPEC.md 10.3, Entscheidung des Herausgebers
// vom 3. Dezember 2026): Nextcloud erhält bei der Installation den freien
// Platz abzüglich eines festen Rests für alle übrigen Bereiche
// einschließlich der 4-GiB-Sicherheitsreserve, mindestens aber die 20 GB des
// Plattenplans.
const (
	GiB            = uint64(1) << 30
	FreiLassen     = 10 * GiB
	MindestGroesse = uint64(20_000_000_000)
	// Raster der Volumegröße (ganze MiB).
	raster = uint64(1) << 20
)

// ErrZuWenigPlatz meldet, dass das Volume die Mindestgröße nicht erreicht.
var ErrZuWenigPlatz = errors.New("zu wenig freier Platz für das Nextcloud-Volume")

// Groesse berechnet die Volumegröße aus dem nutzbaren freien Platz und dem
// Platz, der für alle übrigen Bereiche frei bleiben muss (freiLassen, aus dem
// Plattenplan: preflight.FreiNachNextcloud).
func Groesse(frei, freiLassen uint64) (uint64, error) {
	if frei < freiLassen+MindestGroesse {
		return 0, fmt.Errorf("%w: frei %.1f GiB, nötig mindestens %.1f GiB (20 GB für Nextcloud und %.1f GiB für alle übrigen Bereiche)",
			ErrZuWenigPlatz, float64(frei)/float64(GiB), float64(freiLassen+MindestGroesse)/float64(GiB), float64(freiLassen)/float64(GiB))
	}
	return (frei - freiLassen) / raster * raster, nil
}

// Erweiterung berechnet, um wie viel ein bestehendes Volume wachsen kann,
// damit danach weiterhin freiLassen frei bleibt (0 = keine Vergrößerung
// unter 1 GiB).
func Erweiterung(frei, freiLassen uint64) uint64 {
	if frei <= freiLassen+GiB {
		return 0
	}
	return (frei - freiLassen) / raster * raster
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
