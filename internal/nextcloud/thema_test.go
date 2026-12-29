package nextcloud

import (
	"bytes"
	"image/png"
	"regexp"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/erscheinungsbild"
)

// Die Bilder des Erscheinungsbilds: SVG ohne Skripte und ohne Bezüge nach
// außen (Nextcloud liefert sie aus), Favicon als PNG, weil Nextcloud SVG
// dort nur mit Imagick annimmt.
func TestThemaBilder(t *testing.T) {
	fremd := regexp.MustCompile(`(?i)<script|\bon[a-z]+\s*=|href|http|url\((?:[^#])`)
	for _, e := range erscheinungsbild.Liste {
		for _, b := range fassung(e.Kennung).Bilder {
			d, err := themaDateien.ReadFile("thema/" + b[1])
			if err != nil || len(d) == 0 {
				t.Fatalf("%s: %v", b[1], err)
			}
			switch {
			case strings.HasSuffix(b[1], ".svg"):
				s := strings.ReplaceAll(string(d), `xmlns="http://www.w3.org/2000/svg"`, "")
				if !strings.HasPrefix(string(d), "<svg ") || fremd.MatchString(s) {
					t.Errorf("%s: unerwarteter Inhalt", b[1])
				}
			default:
				bild, err := png.Decode(bytes.NewReader(d))
				if err != nil || bild.Bounds().Dx() != 256 || bild.Bounds().Dy() != 256 {
					t.Errorf("%s: %v %v", b[1], err, bild)
				}
			}
		}
	}
}

func TestThemaStand(t *testing.T) {
	a, m := ThemaStand("familie.test", "neon"), ThemaStand("familie.test", "matrix")
	// Ohne Wahl gilt der Standard Matrix.
	if ohne := ThemaStand("familie.test", ""); ohne != m || len(a) != 16 || a == ThemaStand("andere.test", "neon") {
		t.Fatalf("%s %s %s", a, m, ohne)
	}
	h, d := ThemaStand("familie.test", "hell"), ThemaStand("familie.test", "dunkel")
	if h == a || d == a || h == d || m == a || m == h || m == d {
		t.Fatal("Erscheinungsbilder ergeben denselben Stand")
	}
	w := themaWerte("familie.test", "neon")
	if w[0] != [2]string{"name", "FamilienWölkchen"} || w[2][1] != "https://familie.test/" || w[3][1] != "#7a52ff" {
		t.Fatalf("%v", w)
	}
}

// Erscheinungsbild umstellen (SPEC.md 10.2, T53): Die schlichten Fassungen
// setzen kein Hintergrundbild, sondern eine einfarbige Fläche, und erzwingen
// das passende Nextcloud-Thema; die Neon-Werkstatt gibt die Wahl wieder frei.
// Die occ-Aufrufe selbst prüft die Laborabnahme.
func TestThemaFassungen(t *testing.T) {
	for bild, soll := range map[string]struct {
		modus   string
		mitBild bool
		akzent  string
	}{"neon": {"", true, "#7a52ff"}, "hell": {"light", false, "#0e6655"}, "dunkel": {"dark", false, "#e3b766"}, "matrix": {"dark", true, "#2bff6e"}} {
		f := fassung(bild)
		mit := false
		for _, b := range f.Bilder {
			mit = mit || b[0] == "background"
		}
		if f.Modus != soll.modus || mit != soll.mitBild || f.Farbe != soll.akzent {
			t.Errorf("%s: %+v", bild, f)
		}
	}
}
