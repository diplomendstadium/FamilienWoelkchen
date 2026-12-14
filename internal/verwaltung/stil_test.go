package verwaltung

import (
	"bytes"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/adressmaske"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/erscheinungsbild"
)

// Erscheinungsbilder (SPEC.md 10.1, T53): Die schlichten Fassungen sind
// einfarbig und ohne Effekte, halten die Kontraste ein und gestalten jede
// Klasse der Neon-Werkstatt; unbekannte Werte ergeben den Standard.
func TestErscheinungsbilder(t *testing.T) {
	neon := Stil(erscheinungsbild.Neon)
	if !bytes.Contains(neon, []byte("Neon-Werkstatt")) || !bytes.Equal(Stil(""), neon) || !bytes.Equal(Stil("x"), neon) {
		t.Fatal("Standard ist nicht die Neon-Werkstatt")
	}
	klasse := regexp.MustCompile(`\.([a-z][a-z0-9-]*)`)
	neonKlassen := map[string]bool{}
	for _, m := range klasse.FindAllStringSubmatch(string(neon), -1) {
		neonKlassen[m[1]] = true
	}
	verboten := []string{"gradient", "box-shadow", "text-shadow", "animation", "@keyframes", "transition", "transform", "url(", "@import", "@font-face", "filter:", "border-image", "body::after"}
	for _, bild := range []string{erscheinungsbild.Hell, erscheinungsbild.Dunkel} {
		css := string(Stil(bild))
		for _, v := range verboten {
			if strings.Contains(css, v) {
				t.Errorf("%s enthält %q", bild, v)
			}
		}
		for k := range neonKlassen {
			if !strings.Contains(css, "."+k) {
				t.Errorf("%s gestaltet .%s nicht", bild, k)
			}
		}
		farben := map[string]string{}
		for _, m := range regexp.MustCompile(`--([a-z-]+): (#[0-9a-f]{6});`).FindAllStringSubmatch(css, -1) {
			farben[m[1]] = m[2]
		}
		for _, v := range regexp.MustCompile(`var\(--([a-z-]+)\)`).FindAllStringSubmatch(css, -1) {
			if _, ok := farben[v[1]]; !ok && v[1] != "mono" && v[1] != "schrift" && v[1] != "vpn-farbe" {
				t.Errorf("%s: --%s nicht gesetzt", bild, v[1])
			}
		}
		for _, p := range [][2]string{{"text", "grund"}, {"text", "flaeche"}, {"text", "code-grund"}, {"text", "eingabe"},
			{"leise", "grund"}, {"leise", "flaeche"}, {"leise", "eingabe"}, {"akzent", "grund"}, {"akzent", "flaeche"},
			{"akzent-hover", "grund"}, {"akzent-hover", "flaeche"}, {"akzent-text", "akzent"}, {"akzent-text", "akzent-hover"},
			{"gut", "grund"}, {"gut", "flaeche"}, {"warn", "grund"}, {"warn", "flaeche"}, {"schlecht", "grund"}, {"schlecht", "flaeche"},
			{"gefahr-text", "schlecht"}, {"gefahr-text", "schlecht-hover"}} {
			if k := kontrast(t, farben[p[0]], farben[p[1]]); k < 4.5 {
				t.Errorf("%s: %s auf %s nur %.2f:1", bild, p[0], p[1], k)
			}
		}
		for _, p := range [][2]string{{"rand-eingabe", "eingabe"}, {"rand-eingabe", "grund"}, {"rand-eingabe", "flaeche"}, {"fokus", "grund"}, {"fokus", "flaeche"}} {
			if k := kontrast(t, farben[p[0]], farben[p[1]]); k < 3 {
				t.Errorf("%s: %s auf %s nur %.2f:1", bild, p[0], p[1], k)
			}
		}
	}
}

func kontrast(t *testing.T, a, b string) float64 {
	t.Helper()
	l := func(h string) float64 {
		if len(h) != 7 {
			t.Fatalf("Farbe %q", h)
		}
		var s [3]float64
		for i := range s {
			v, _ := strconv.ParseUint(h[1+2*i:3+2*i], 16, 8)
			c := float64(v) / 255
			if c <= 0.03928 {
				s[i] = c / 12.92
			} else {
				s[i] = math.Pow((c+0.055)/1.055, 2.4)
			}
		}
		return 0.2126*s[0] + 0.7152*s[1] + 0.0722*s[2]
	}
	x, y := l(a), l(b)
	return (math.Max(x, y) + 0.05) / (math.Min(x, y) + 0.05)
}

// Wahl im Adminbereich (SPEC.md 10.1, T53): nur bekannte Kennungen, nur mit
// CSRF, nur im Adminbereich; die Übersicht zeigt die aktuelle Wahl.
func TestErscheinungsbildWaehlen(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	c.einrichten(neuPW)
	u.br.daten = map[string]any{"erscheinungsbild.lesen": map[string]any{"bild": "dunkel"}}
	body := c.do("GET", "/", nil).Body.String()
	if !strings.Contains(body, `value="dunkel" checked`) || strings.Contains(body, `value="neon" checked`) || !strings.Contains(body, "Neon-Werkstatt (Standard)") {
		t.Fatalf("Übersicht ohne Wahl:\n%s", body)
	}
	if w := c.do("POST", "/erscheinungsbild", url.Values{"bild": {"hell"}}); w.Code != http.StatusForbidden {
		t.Fatal("ohne CSRF angenommen", w.Code)
	}
	if w := c.do("POST", "/erscheinungsbild", url.Values{"csrf": {c.csrf("/")}, "bild": {"pink"}}); w.Code != http.StatusBadRequest {
		t.Fatal("unbekanntes Erscheinungsbild angenommen", w.Code)
	}
	if w := c.do("POST", "/erscheinungsbild", url.Values{"csrf": {c.csrf("/")}, "bild": {"hell"}, "extra": {"1"}}); w.Code != http.StatusBadRequest {
		t.Fatal("Zusatzfeld angenommen", w.Code)
	}
	wantRedirect(t, c.do("POST", "/erscheinungsbild", url.Values{"csrf": {c.csrf("/")}, "bild": {"hell"}}), "/#erscheinungsbild")
	i := len(u.br.ops) - 1
	for i >= 0 && u.br.ops[i] != "erscheinungsbild.setzen" {
		i--
	}
	if i < 0 || fmt.Sprint(u.br.args[i]) != "map[bild:hell]" {
		t.Fatal(u.br.ops)
	}
	m := neueUmgebung(t, "mail")
	mc := m.client()
	mc.einrichten(neuPW)
	if w := mc.do("POST", "/erscheinungsbild", url.Values{"csrf": {mc.csrf("/konto")}, "bild": {"hell"}}); w.Code != http.StatusNotFound {
		t.Fatal("aus dem Mailbereich wählbar", w.Code)
	}
}

// Maskierte Kontaktadressen (SPEC.md 10.1): Jedes Erscheinungsbild enthält
// die Regeln aus internal/adressmaske, sonst fehlte auf Startseite und
// Impressum das sichtbare @.
func TestStilAdressmaske(t *testing.T) {
	for _, bild := range []string{erscheinungsbild.Neon, erscheinungsbild.Hell, erscheinungsbild.Dunkel} {
		css := string(Stil(bild))
		for _, z := range strings.Split(strings.TrimSpace(adressmaske.CSS), "\n") {
			if !strings.Contains(css, z) {
				t.Errorf("%s: Regel %q fehlt", bild, z)
			}
		}
	}
}
