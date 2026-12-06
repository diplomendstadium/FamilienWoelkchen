// Package sonstiges liefert die eigenständigen Werkzeuge des Herausgebers
// (SPEC.md 10.1): Spiele und kleine Helfer, die ursprünglich als eigene
// Webseiten entstanden sind. Sie werden unverändert als statische Dateien
// unter https://HAUPTDOMAIN/werkzeuge/ ausgeliefert; die Startseite verlinkt
// sie über die Seite „Sonstiges“.
//
// Die Werkzeuge sind einzelne HTML-Dateien mit eingebettetem Skript und
// Stil. Sie bekommen deshalb eine eigene, lockerere Content-Security-Policy
// (Caddyfile.tmpl); Start- und Verwaltungsseiten bleiben streng. Der
// Podcast-Proxy von AudioTeppich (proxy.php) läuft in einem eigenen
// PHP-FPM-Pool und antwortet nur Geräten im eigenen WireGuard-VPN.
package sonstiges

import (
	"embed"
	"io/fs"
)

//go:embed werkzeuge
var dateien embed.FS

// Pfad ist der URL-Pfad der Werkzeuge unter der Hauptdomain.
const Pfad = "/werkzeuge/"

// ProxyDatei ist der Podcast-Proxy von AudioTeppich; er muss neben
// AudioTeppich.html liegen (das Werkzeug sucht ihn relativ zu sich selbst).
const ProxyDatei = "proxy.php"

// Werkzeug ist ein Eintrag der Seite „Sonstiges“.
type Werkzeug struct {
	Datei, Name, Text string
	// NurVPN: funktioniert vollständig nur über das eigene VPN.
	NurVPN bool
}

// Liste ist die Reihenfolge der Seite „Sonstiges“ (Namen vom Herausgeber).
var Liste = []Werkzeug{
	{"AudioTeppich.html", "AudioTeppich", "Endloser Klangteppich aus Podcast-Gemurmel", true},
	{"einhornball.html", "EinhornBall", "Partyspiel für bis zu zehn Spieler mit Controller oder Touch", false},
	{"einmaleins.html", "1x1-Trainer", "Das kleine Einmaleins spielerisch üben", false},
	{"erdkundig.html", "Erdkundig", "Bundesländer, Hauptstädte und Länder der Welt lernen", false},
	{"Zaehlerstaende.html", "Zählerstände", "Strom, Wasser und Gas im Zeitverlauf", false},
}

// Dateien liefert alle auszuliefernden Dateien (Name → Inhalt), einschließlich
// proxy.php.
func Dateien() (map[string][]byte, error) {
	sub, err := fs.Sub(dateien, "werkzeuge")
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	err = fs.WalkDir(sub, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(sub, p)
		if err != nil {
			return err
		}
		out[p] = b
		return nil
	})
	return out, err
}
