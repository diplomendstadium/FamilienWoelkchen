// Package erscheinungsbild beschreibt die wählbaren Erscheinungsbilder der
// eigenen Seiten (SPEC.md 10.1): die Neon-Werkstatt als Standard, Matrix und
// zwei schlichte Fassungen, hell und dunkel. Der Betreiber wählt im Adminbereich;
// die Wahl liegt als Einstellung im Betriebsspeicher und gilt für Startseite,
// Sonstiges, Impressum, die drei Verwaltungsbereiche, die Etherpad-Startseite
// und das Erscheinungsbild von Nextcloud.
package erscheinungsbild

// Schluessel ist der Name der Einstellung im Betriebsspeicher.
const Schluessel = "erscheinungsbild"

// Kennungen der Erscheinungsbilder.
const (
	Neon   = "neon"
	Matrix = "matrix"
	Hell   = "hell"
	Dunkel = "dunkel"
)

// Standard gilt nach der Installation.
const Standard = Neon

// Bild beschreibt ein Erscheinungsbild für die Auswahl im Adminbereich.
type Bild struct {
	Kennung, Name, Text string
}

// Liste ist die Auswahl in fester Reihenfolge.
var Liste = []Bild{
	{Neon, "Neon-Werkstatt (Standard)", "Synthwave-Gitter, Neonfarben, Messingnieten und Zahnräder."},
	{Matrix, "Matrix", "Grüne Zeichen fallen über schwarzen Hintergrund, grüne Terminalschrift. Bei „Bewegung reduzieren“ steht der Regen still."},
	{Hell, "Schlicht hell", "Einfarbig warmweiß mit dunkler Schrift und Petrol als Akzent, ohne Effekte."},
	{Dunkel, "Schlicht dunkel", "Einfarbig dunkelgrau mit heller Schrift und Bernstein als Akzent, ohne Effekte."},
}

// Gueltig meldet eine bekannte Kennung.
func Gueltig(k string) bool {
	for _, b := range Liste {
		if b.Kennung == k {
			return true
		}
	}
	return false
}

// Normal liefert die Kennung oder bei leerem oder unbekanntem Wert den
// Standard (etwa vor der ersten Wahl oder nach einer Wiederherstellung aus
// einer älteren Version).
func Normal(k string) string {
	if Gueltig(k) {
		return k
	}
	return Standard
}
