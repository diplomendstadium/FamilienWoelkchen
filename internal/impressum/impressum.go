// Package impressum prüft und gliedert den Impressumtext der Startseite
// (SPEC.md 10.1). Gespeichert wird er im Betriebsspeicher; die statische
// Seite schreibt das Paket install.
package impressum

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Schluessel ist der Eintrag im Betriebsspeicher.
const Schluessel = "startseite.impressum"

// Max begrenzt den Text in Zeichen.
const Max = 4000

// Standard gilt, solange der Betreiber keinen eigenen Text gesetzt hat.
const Standard = `Dies ist ein privates, nicht-kommerzielles Projekt für den Eigenbedarf. Diese Instanz wird ausschließlich für den eigenen und familiären Gebrauch ihrer Betreiber betrieben. Für Inhalte, Verfügbarkeit, Datenverlust und die Richtigkeit der angebotenen Werkzeuge wird keinerlei Verantwortung übernommen.

Unbeteiligte Dritte bitten wir, einfach weiterzugehen.

Diese Instanz nutzt die freie Software FamilienWölkchen. Deren Entwickler betreiben diese Instanz nicht und sind für sie nicht verantwortlich.`

// Fehler ist eine verständliche Ablehnung eines Impressumtexts.
type Fehler string

func (f Fehler) Error() string { return string(f) }

// Pruefen normalisiert Zeilenenden und Leerraum am Rand und lehnt
// ungültiges UTF-8, Steuerzeichen und zu lange Texte ab. Ein leerer Text
// bedeutet „Standardtext“.
func Pruefen(text string) (string, error) {
	if !utf8.ValidString(text) {
		return "", Fehler("Der Text ist kein gültiges UTF-8.")
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	zeilen := strings.Split(text, "\n")
	for i, z := range zeilen {
		zeilen[i] = strings.TrimRightFunc(z, unicode.IsSpace)
	}
	text = strings.TrimSpace(strings.Join(zeilen, "\n"))
	for _, r := range text {
		if r != '\n' && (unicode.IsControl(r) || r == ' ' || r == ' ' || unicode.In(r, unicode.Cf)) {
			return "", Fehler("Der Text enthält Steuer- oder unsichtbare Formatzeichen.")
		}
	}
	if text == Standard {
		return "", nil
	}
	if n := utf8.RuneCountInString(text); n > Max {
		return "", Fehler("Der Text ist zu lang (höchstens 4000 Zeichen).")
	}
	return text, nil
}

// Absaetze teilt den Text an Leerzeilen in Absätze aus Zeilen.
func Absaetze(text string) [][]string {
	if text == "" {
		text = Standard
	}
	var out [][]string
	for _, a := range strings.Split(text, "\n\n") {
		a = strings.Trim(a, "\n")
		if a == "" {
			continue
		}
		out = append(out, strings.Split(a, "\n"))
	}
	return out
}
