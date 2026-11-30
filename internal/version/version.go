// Package version implementiert das Produktversionsschema vX.Y
// (SPEC.md Abschnitt 5.5) ohne Ganzzahlobergrenze.
//
// Komponenten werden als normalisierte Dezimalzeichenketten gehalten und
// verglichen; es gibt keine uint64-, Gleitkomma- oder JavaScript-Number-Grenze.
// Die Längenbegrenzung MaxLen schützt nur den Parser vor übergroßen Eingaben.
package version

import (
	"errors"
	"regexp"
	"strings"
)

// MaxLen begrenzt die Länge einer Versionszeichenkette in Bytes. Sie erlaubt
// Komponenten weit oberhalb von 64 Bit (rund 120 Dezimalstellen je Komponente).
const MaxLen = 256

var syntax = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// Version ist eine geprüfte Produktversion vX.Y.
type Version struct {
	major, minor string
}

// Fehler für ungültige Versionswerte.
var (
	ErrSyntax  = errors.New("version: nur vX.Y mit Ganzzahlen ohne führende Nullen ist zulässig")
	ErrTooLong = errors.New("version: Versionswert ist zu lang")
)

// Parse prüft s streng gegen ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$.
func Parse(s string) (Version, error) {
	if len(s) > MaxLen {
		return Version{}, ErrTooLong
	}
	m := syntax.FindStringSubmatch(s)
	if m == nil {
		return Version{}, ErrSyntax
	}
	return Version{major: m[1], minor: m[2]}, nil
}

// MustParse ist Parse für feste, im Code stehende Werte.
func MustParse(s string) Version {
	v, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return v
}

// IsZero meldet einen nicht gesetzten Wert.
func (v Version) IsZero() bool { return v.major == "" }

// String liefert die kanonische Schreibweise vX.Y.
func (v Version) String() string {
	if v.IsZero() {
		return ""
	}
	return "v" + v.major + "." + v.minor
}

// Major und Minor liefern die Dezimalzeichenketten der Komponenten.
func (v Version) Major() string { return v.major }
func (v Version) Minor() string { return v.minor }

// Compare liefert -1, 0 oder +1: zuerst X, dann Y, jeweils numerisch.
func Compare(a, b Version) int {
	if c := compareDecimal(a.major, b.major); c != 0 {
		return c
	}
	return compareDecimal(a.minor, b.minor)
}

// Less meldet a < b.
func Less(a, b Version) bool { return Compare(a, b) < 0 }

// compareDecimal vergleicht normalisierte Dezimalzahlen (keine führenden
// Nullen außer "0" selbst): Die längere Zahl ist größer, bei gleicher Länge
// entscheidet der lexikografische Vergleich.
func compareDecimal(a, b string) int {
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}

// MarshalText schreibt die Version als JSON-Zeichenkette.
func (v Version) MarshalText() ([]byte, error) {
	if v.IsZero() {
		return nil, errors.New("version: leerer Versionswert")
	}
	return []byte(v.String()), nil
}

// UnmarshalText liest eine Version streng.
func (v *Version) UnmarshalText(b []byte) error {
	p, err := Parse(string(b))
	if err != nil {
		return err
	}
	*v = p
	return nil
}
