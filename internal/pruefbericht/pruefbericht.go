// Package pruefbericht enthält das Ergebnisformat des Selbsttests (SPEC.md
// 16.2), getrennt von dessen Ausführung, damit die Oberfläche es ohne die
// Prüflogik lesen kann.
package pruefbericht

// Status einer Prüfung.
const (
	OK            = "ok"
	Hinweis       = "hinweis"
	Problem       = "problem"
	NichtPruefbar = "nicht_pruefbar"
)

// StatusText übersetzt einen Status.
var StatusText = map[string]string{OK: "in Ordnung", Hinweis: "Hinweis", Problem: "Problem", NichtPruefbar: "nicht prüfbar"}

// Pruefung ist ein Einzelergebnis. Es enthält nur sichere Werte (eigene
// Adressen und Namen, Zustände), keine Geheimnisse.
type Pruefung struct {
	Bereich string `json:"bereich"`
	Titel   string `json:"titel"`
	Status  string `json:"status"`
	Text    string `json:"text"`
	Schritt string `json:"schritt,omitempty"`
}

// Ergebnis ist das Gesamtergebnis.
type Ergebnis struct {
	Pruefungen []Pruefung `json:"pruefungen"`
	// ZertifikatTage ist die kleinste Restlaufzeit der ausgelieferten Zertifikate (-1 unbekannt).
	ZertifikatTage int `json:"zertifikat_tage"`
	// Nextcloud ist das Ergebnis der Härtungsprüfung (nil: nicht geprüft).
	Nextcloud *NextcloudBefund `json:"nextcloud,omitempty"`
}

// NextcloudBefund sind die Abweichungen vom Soll-Zustand der Härtung
// (SPEC.md 10.4); Fehler ist gesetzt, wenn nicht geprüft werden konnte.
type NextcloudBefund struct {
	Fehler       string       `json:"fehler,omitempty"`
	Abweichungen []Abweichung `json:"abweichungen"`
}

// Abweichung ist eine Regelgruppe mit betroffenem Objekt (ohne Werte).
type Abweichung struct {
	Regel  string `json:"regel"`
	Objekt string `json:"objekt"`
}

// Anzahl zählt Prüfungen eines Status.
func (e Ergebnis) Anzahl(status string) int {
	n := 0
	for _, p := range e.Pruefungen {
		if p.Status == status {
			n++
		}
	}
	return n
}
