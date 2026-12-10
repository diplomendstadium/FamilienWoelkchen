package nextcloud

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"syscall"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/volume"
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

// Daten ist das Nextcloud-Datenvolume.
var Daten = volume.Volume{Name: "Nextcloud", Image: VolumeImage, Mount: Mount, Label: "fw-nextcloud"}

// Belegung vergleicht die belegten Blöcke der Volumedatei mit ihrer Größe.
type Belegung = volume.Belegung

// LeseBelegung liest Größe und belegte Blöcke der Volumedatei.
func LeseBelegung(path string) (Belegung, error) { return volume.LeseBelegung(path) }

// MountUnitText ist die systemd-Mount-Unit des Nextcloud-Volumes.
func MountUnitText() string { return Daten.MountUnitText() }

// VolumeAnlegen belegt die Datei vollständig vorab und formatiert sie.
func VolumeAnlegen(ctx context.Context, groesse uint64, beat sysx.Beat) (bool, error) {
	return Daten.Anlegen(ctx, groesse, beat)
}

// Nachbelegen belegt fehlende Bereiche der Volumedatei nach.
func Nachbelegen(ctx context.Context) (vorher, nachher Belegung, err error) {
	return Daten.Nachbelegen(ctx)
}

// Vergroessern erweitert Datei und Dateisystem im laufenden Betrieb.
func Vergroessern(ctx context.Context, um uint64) error { return Daten.Vergroessern(ctx, um) }

// VolumeFrei liefert freien und gesamten Platz im Volume.
func VolumeFrei() (frei, gesamt uint64, err error) { return Daten.Frei() }

// Eingehaengt meldet, ob das Volume eingehängt ist.
func Eingehaengt() bool { return Daten.Eingehaengt() }

// Vergroesserung beschreibt, wie weit das Volume jetzt wachsen kann
// (SPEC.md 10.3): Adminbereich, Auftrag und Root-Befehl rechnen gleich.
type Vergroesserung struct {
	Groesse uint64 // jetzige Volumegröße
	Wahl    Platzwahl
	// Grund erklärt, warum keine Vergrößerung möglich ist (sonst leer).
	Grund string
}

// Vergroesserbar misst den freien Platz der Festplatte und die Volumedatei;
// restMin ist preflight.FreiNachNextcloud (der Aufrufer reicht ihn herein,
// damit dieses Paket die Vorprüfung nicht kennen muss).
func Vergroesserbar(restMin uint64) (Vergroesserung, error) {
	var v Vergroesserung
	var s syscall.Statfs_t
	if err := syscall.Statfs(StateDir, &s); err != nil {
		return v, err
	}
	b, err := LeseBelegung(VolumeImage)
	if err != nil {
		return v, err
	}
	v.Groesse = b.Groesse
	v.Wahl, err = Waehlbar(s.Bavail*uint64(s.Bsize), restMin, GB)
	if err != nil {
		v.Grund = fmt.Sprintf("Auf der Festplatte müssen %s für die übrigen Bereiche frei bleiben; frei sind %s. Vergrößere zuerst die Festplatte beim Serveranbieter.",
			GBText(restMin), GBText(v.Wahl.Frei))
	}
	return v, nil
}
