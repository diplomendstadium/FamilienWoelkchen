package lernen

// Benutzernamen der Lernspiele (SPEC.md 10.5): Kinder wählen ihren Namen frei
// aus einem engen Zeichenvorrat. Zum Vergleich wird jeder Name auf eine
// Grundform gebracht, in der leicht verwechselbare Zeichen zusammenfallen
// (O und 0, I, l und 1, S und 5, B und 8, ä und ae, Groß- und
// Kleinschreibung, Binde- und Unterstrich). Zwei Namen mit derselben
// Grundform gelten als derselbe Name. Beleidigende und fäkalsprachliche
// Wörter sperrt eine feste Liste (sperrliste.go).

import (
	"errors"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Grenzen eines Benutzernamens.
const (
	NameMin = 3
	NameMax = 20
)

// Fehler bei der Namenswahl mit kindgerechter Meldung.
var (
	ErrNameLaenge   = errors.New("Der Name braucht 3 bis 20 Zeichen.")
	ErrNameZeichen  = errors.New("Erlaubt sind nur Buchstaben (auch ä, ö, ü und ß), Ziffern, Bindestrich und Unterstrich.")
	ErrNameForm     = errors.New("Der Name muss mindestens einen Buchstaben enthalten und darf nicht mit Binde- oder Unterstrich anfangen oder enden.")
	ErrNameGesperrt = errors.New("Dieser Name ist nicht erlaubt. Bitte wähle einen anderen.")
	ErrNameVergeben = errors.New("Diesen Namen gibt es schon (oder einen, der fast genauso aussieht). Bitte wähle einen anderen.")
)

// NameBereinigen entfernt Leerraum am Rand und bringt den Namen in die
// Unicode-Normalform NFC. Längere Eingaben werden nicht abgeschnitten.
func NameBereinigen(s string) string {
	return norm.NFC.String(strings.TrimSpace(s))
}

func erlaubtesZeichen(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return true
	}
	return strings.ContainsRune("äöüÄÖÜß-_", r)
}

// NamePruefen prüft einen bereinigten Namen auf Länge, Zeichen, Form und
// Sperrliste. Ob er schon vergeben ist, prüft der Speicher.
func NamePruefen(name string) error {
	if !utf8.ValidString(name) {
		return ErrNameZeichen
	}
	n := utf8.RuneCountInString(name)
	if n < NameMin || n > NameMax {
		return ErrNameLaenge
	}
	buchstabe := false
	for _, r := range name {
		if !erlaubtesZeichen(r) {
			return ErrNameZeichen
		}
		if !(r >= '0' && r <= '9') && r != '-' && r != '_' {
			buchstabe = true
		}
	}
	if !buchstabe || strings.ContainsAny(name[:1], "-_") || strings.ContainsAny(name[len(name)-1:], "-_") {
		return ErrNameForm
	}
	if Gesperrt(name) {
		return ErrNameGesperrt
	}
	return nil
}

// Grundform liefert die Vergleichsform eines Namens: Kleinbuchstaben,
// Umlaute ausgeschrieben, Trennzeichen entfernt und verwechselbare Zeichen
// vereinheitlicht (0→o, 1/i→l, 5→s, 8→b).
func Grundform(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(NameBereinigen(name)) {
		switch r {
		case 'ä':
			b.WriteString("ae")
		case 'ö':
			b.WriteString("oe")
		case 'ü':
			b.WriteString("ue")
		case 'ß':
			b.WriteString("ss")
		case '-', '_':
		case '0':
			b.WriteByte('o')
		case '1', 'i':
			b.WriteByte('l')
		case '5':
			b.WriteByte('s')
		case '8':
			b.WriteByte('b')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
