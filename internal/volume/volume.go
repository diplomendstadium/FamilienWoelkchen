// Package volume legt vorab vollständig belegte ext4-Datenvolumes an, hängt
// sie über systemd ein und hält ihre Belegung (SPEC.md 10.3, 19): hartes
// Budget für Nextcloud und Etherpad.
package volume

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// Volume beschreibt ein Datenvolume.
type Volume struct {
	Name  string // für Meldungen und die Unit-Beschreibung
	Image string // vorab belegte Datei
	Mount string // Einhängepunkt (unter /srv)
	Label string // ext4-Label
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
func (v Volume) MountUnitText() string {
	return `# FamilienWölkchen: vorab belegtes Datenvolume für ` + v.Name + ` (SPEC.md 10.3, 19).
# Bewusst nicht in /etc/fstab: Debians fstrim.timer würde sonst die Belegung freigeben.
[Unit]
Description=FamilienWölkchen ` + v.Name + `-Datenvolume
DefaultDependencies=no
After=local-fs-pre.target
Before=local-fs.target
ConditionPathExists=` + v.Image + `

[Mount]
What=` + v.Image + `
Where=` + v.Mount + `
Type=ext4
Options=loop,nodiscard,nosuid,nodev,noexec

[Install]
WantedBy=local-fs.target
`
}

// VolumeAnlegen belegt die Datei vollständig vorab und formatiert sie ohne
// Discard. Eine vorhandene Datei bleibt unverändert (wiederholbar).
func (v Volume) Anlegen(ctx context.Context, groesse uint64, beat sysx.Beat) (neu bool, err error) {
	if _, err := os.Stat(v.Image); err == nil {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(v.Image), 0o755); err != nil {
		return false, err
	}
	tmp := v.Image + ".neu"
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
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "mkfs.ext4", Args: []string{"-q", "-F", "-m", "0", "-E", "nodiscard,lazy_itable_init=0,lazy_journal_init=0", "-L", v.Label, tmp},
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
	return true, os.Rename(tmp, v.Image)
}

// Nachbelegen belegt fehlende Bereiche der Volumedatei mit fallocate
// (stündlicher Selbsttest, SPEC.md 10.3). Liefert die Belegung danach.
func (v Volume) Nachbelegen(ctx context.Context) (vorher, nachher Belegung, err error) {
	vorher, err = LeseBelegung(v.Image)
	if err != nil || vorher.Vollstaendig() {
		return vorher, vorher, err
	}
	// --keep-size: nur Löcher füllen, Größe unverändert.
	_, err = sysx.Output(ctx, sysx.Cmd{Prog: "fallocate", Args: []string{"--keep-size", "-l", fmt.Sprint(vorher.Groesse), v.Image}, Timeout: 10 * time.Minute})
	nachher, _ = LeseBelegung(v.Image)
	if err == nil && !nachher.Vollstaendig() {
		err = errors.New("Volume nach fallocate weiterhin nicht vollständig belegt")
	}
	return vorher, nachher, err
}

// Vergroessern erweitert Datei und Dateisystem im laufenden Betrieb
// (fallocate und resize2fs; Verkleinern ist nicht möglich).
func (v Volume) Vergroessern(ctx context.Context, um uint64) error {
	b, err := LeseBelegung(v.Image)
	if err != nil {
		return err
	}
	neu := b.Groesse + um
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "fallocate", Args: []string{"-l", fmt.Sprint(neu), v.Image}, Timeout: 10 * time.Minute}); err != nil {
		return err
	}
	dev, err := v.loopGeraet(ctx)
	if err != nil {
		return err
	}
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "losetup", Args: []string{"--set-capacity", dev}, Timeout: time.Minute}); err != nil {
		return err
	}
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "resize2fs", Args: []string{dev}, Timeout: 30 * time.Minute}); err != nil {
		return err
	}
	return v.nachVergroesserung(ctx, dev, neu)
}

// NullungsFrist begrenzt das Warten auf die Nullung neuer Inode-Tabellen.
var NullungsFrist = 15 * time.Minute

// nachVergroesserung wartet, bis der Kernel (ext4lazyinit) die Inode-Tabellen
// der neuen Blockgruppen genullt hat, und belegt danach nach. Das Loop-Gerät
// setzt diese Nullung als Punch-Hole in der Volumedatei um; ohne Nachbelegen
// fehlten Teile der Reservierung, und die stündliche Prüfung meldete danach
// fälschlich „nicht mehr vollständig belegt“ (Befund auf echtem Server v1.5:
// 14,6 MB nach 1 GB Vergrößerung).
func (v Volume) nachVergroesserung(ctx context.Context, dev string, groesse uint64) error {
	ende := time.Now().Add(NullungsFrist)
	for {
		out, err := sysx.Output(ctx, sysx.Cmd{Prog: "dumpe2fs", Args: []string{dev}, Timeout: time.Minute, MaxOutput: 16 << 20})
		if err != nil {
			return err
		}
		gruppen, offen := itabellenOffen(string(out))
		if gruppen == 0 {
			return errors.New("dumpe2fs nennt keine Blockgruppen")
		}
		if offen == 0 {
			break
		}
		if time.Now().After(ende) {
			// Ohne fertige Nullung trotzdem nachbelegen; was danach noch frei
			// wird, belegt die stündliche Prüfung nach.
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "fallocate", Args: []string{"--keep-size", "-l", fmt.Sprint(groesse), v.Image}, Timeout: 10 * time.Minute}); err != nil {
		return fmt.Errorf("Volume nach dem Vergrößern nicht nachbelegbar: %w", err)
	}
	if b, err := LeseBelegung(v.Image); err != nil || !b.Vollstaendig() {
		return errors.New("Volume nach dem Vergrößern nicht vollständig belegt")
	}
	return nil
}

// itabellenOffen zählt in der Ausgabe von dumpe2fs die Blockgruppen und die,
// deren Inode-Tabelle noch nicht genullt ist (ohne Kennzeichen ITABLE_ZEROED).
func itabellenOffen(dump string) (gruppen, offen int) {
	for _, z := range strings.Split(dump, "\n") {
		if !strings.HasPrefix(z, "Group ") || !strings.Contains(z, "(Blocks ") {
			continue
		}
		gruppen++
		if !strings.Contains(z, "ITABLE_ZEROED") {
			offen++
		}
	}
	return gruppen, offen
}

func (v Volume) loopGeraet(ctx context.Context) (string, error) {
	out, err := sysx.Output(ctx, sysx.Cmd{Prog: "findmnt", Args: []string{"-n", "-o", "SOURCE", "--target", v.Mount}, Timeout: 10 * time.Second})
	if err != nil {
		return "", err
	}
	dev := string(trimNL(out))
	if len(dev) < 10 || dev[:9] != "/dev/loop" {
		return "", errors.New(v.Name + "-Volume ist nicht eingehängt")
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
func (v Volume) Frei() (frei, gesamt uint64, err error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(v.Mount, &s); err != nil {
		return 0, 0, err
	}
	return s.Bavail * uint64(s.Bsize), s.Blocks * uint64(s.Bsize), nil
}

// Eingehaengt meldet, ob das Volume eingehängt ist (anderes Gerät als /srv).
func (v Volume) Eingehaengt() bool {
	var a, b syscall.Stat_t
	if syscall.Stat(v.Mount, &a) != nil || syscall.Stat("/srv", &b) != nil {
		return false
	}
	return a.Dev != b.Dev
}

// Belegung liest Größe und belegte Blöcke der Volumedatei.
func (v Volume) Belegung() (Belegung, error) { return LeseBelegung(v.Image) }
