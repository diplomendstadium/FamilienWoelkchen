package nextcloud

import (
	"bytes"
	"image/png"
	"regexp"
	"strings"
	"testing"
)

// Die Bilder des Erscheinungsbilds: SVG ohne Skripte und ohne Bezüge nach
// außen (Nextcloud liefert sie aus), Favicon als PNG, weil Nextcloud SVG
// dort nur mit Imagick annimmt.
func TestThemaBilder(t *testing.T) {
	fremd := regexp.MustCompile(`(?i)<script|\bon[a-z]+\s*=|href|http|url\((?:[^#])`)
	for _, b := range themaBilder {
		d, err := themaDateien.ReadFile("thema/" + b.Datei)
		if err != nil || len(d) == 0 {
			t.Fatalf("%s: %v", b.Datei, err)
		}
		switch {
		case strings.HasSuffix(b.Datei, ".svg"):
			s := strings.ReplaceAll(string(d), `xmlns="http://www.w3.org/2000/svg"`, "")
			if !strings.HasPrefix(string(d), "<svg ") || fremd.MatchString(s) {
				t.Errorf("%s: unerwarteter Inhalt", b.Datei)
			}
		default:
			bild, err := png.Decode(bytes.NewReader(d))
			if err != nil || bild.Bounds().Dx() != 256 || bild.Bounds().Dy() != 256 {
				t.Errorf("%s: %v %v", b.Datei, err, bild)
			}
		}
	}
}

func TestThemaStand(t *testing.T) {
	a, b := ThemaStand("familie.test"), ThemaStand("familie.test")
	if a != b || len(a) != 16 || a == ThemaStand("andere.test") {
		t.Fatalf("%s %s", a, b)
	}
	w := themaWerte("familie.test")
	if w[0] != [2]string{"name", "FamilienWölkchen"} || w[2][1] != "https://familie.test/" {
		t.Fatalf("%v", w)
	}
}
