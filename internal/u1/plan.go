// Package u1 ist der Updateweg für signierte FamilienWölkchen-Freigaben
// (SPEC.md 18.2): Kandidaten finden, vollständig authentifizieren, die
// Wartezeit ab dem ersten eigenen Sichten berechnen und die Installation
// vormerken. Geprüft wird ausschließlich mit releaseverify (demselben Prüfer
// wie Neuinstallation, Reparatur und Restore).
package u1

import (
	"errors"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
)

// Grenzen der Wartezeit (SPEC.md 18.2).
const (
	StandardVerzoegerung = 3 * 24 * time.Hour
	MaxVerzoegerung      = 30 * 24 * time.Hour
	// Obergrenze ab dem ersten Sichten der ältesten noch nicht installierten Freigabe.
	Obergrenze = 30 * 24 * time.Hour
)

// Kandidat ist eine vollständig authentifizierte, noch nicht installierte Freigabe.
type Kandidat struct {
	Version          version.Version
	ManifestSHA256   string
	Veroeffentlicht  time.Time // nur Anzeige; verkürzt nie die Wartezeit
	ErstmalsGeprueft time.Time
}

// Termin ist die geplante automatische Installation.
type Termin struct {
	Version version.Version
	Zeit    time.Time
	// Obergrenze: Der Termin ergibt sich aus der 30-Tage-Grenze der ältesten Freigabe.
	Obergrenze bool
}

// ErrVerzoegerung meldet eine Wartezeit außerhalb von 0 bis 30 Tagen.
var ErrVerzoegerung = errors.New("Wartezeit muss zwischen 0 und 30 Tagen liegen")

// PruefeVerzoegerung prüft eine eingestellte Wartezeit.
func PruefeVerzoegerung(d time.Duration) error {
	if d < 0 || d > MaxVerzoegerung || d%(24*time.Hour) != 0 {
		return ErrVerzoegerung
	}
	return nil
}

// Plan berechnet den Installationstermin: Installiert wird immer die höchste
// gültige Freigabe, sobald ihre eigene Wartezeit (ab erstem Sichten durch
// diese Instanz) abgelaufen ist, spätestens aber 30 Tage nach dem ersten
// Sichten der ältesten noch nicht installierten Freigabe. Die
// Veröffentlichungszeit im Manifest spielt keine Rolle.
func Plan(installiert version.Version, ks []Kandidat, verzoegerung time.Duration) (Termin, bool) {
	if verzoegerung < 0 {
		verzoegerung = 0
	}
	if verzoegerung > MaxVerzoegerung {
		verzoegerung = MaxVerzoegerung
	}
	var hoechste *Kandidat
	var aelteste time.Time
	for i := range ks {
		k := &ks[i]
		if !installiert.IsZero() && !version.Less(installiert, k.Version) {
			continue
		}
		if hoechste == nil || version.Less(hoechste.Version, k.Version) {
			hoechste = k
		}
		if aelteste.IsZero() || k.ErstmalsGeprueft.Before(aelteste) {
			aelteste = k.ErstmalsGeprueft
		}
	}
	if hoechste == nil {
		return Termin{}, false
	}
	t := Termin{Version: hoechste.Version, Zeit: hoechste.ErstmalsGeprueft.Add(verzoegerung)}
	if grenze := aelteste.Add(Obergrenze); grenze.Before(t.Zeit) {
		t.Zeit, t.Obergrenze = grenze, true
	}
	return t, true
}

// Faellig meldet, ob der Termin erreicht ist.
func (t Termin) Faellig(now time.Time) bool { return !now.Before(t.Zeit) }
