// Package buildinfo enthält Version und Quellcommit, die das
// Releasewerkzeug beim Bauen per -ldflags -X setzt. Sie dienen nur der
// Anzeige; maßgeblich für Updates ist allein das signierte Manifest.
package buildinfo

import "github.com/diplomendstadium/FamilienWoelkchen/internal/releasekey"

var (
	version      = "unveröffentlicht"
	sourceCommit = "unbekannt"
)

// Version liefert die eingebaute Produktversion.
func Version() string { return version }

// SourceCommit liefert den eingebauten Quellcommit.
func SourceCommit() string { return sourceCommit }

// Describe liefert die Versionszeile; Testbuilds weisen sich sichtbar aus.
func Describe() string {
	s := "FamilienWölkchen " + version
	if releasekey.IsTestBuild() {
		s += " – TESTBUILD, nicht für den Produktivbetrieb"
	}
	return s
}
