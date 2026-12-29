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
	if !bytes.Contains(neon, []byte("Neon-Werkstatt")) || !bytes.Equal(Stil(""), Stil(erscheinungsbild.Matrix)) || !bytes.Equal(Stil("x"), Stil(erscheinungsbild.Matrix)) || bytes.Equal(Stil(""), neon) {
		t.Fatal("Standard ist nicht Matrix")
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

// Matrix (SPEC.md 10.1, T53): baut auf der Neon-Werkstatt auf, bleibt ohne
// Skript und fremde Quellen, steht bei „Bewegung reduzieren“, Druck und
// erzwungenen Farben still oder entfällt, und jeder Text hält 4,5:1 auch dann,
// wenn hinter ihm reines Weiß läge.
func TestMatrix(t *testing.T) {
	css := string(Stil(erscheinungsbild.Matrix))
	if !strings.HasPrefix(css, string(Stil(erscheinungsbild.Neon))) {
		t.Fatal("Matrix baut nicht auf der Neon-Werkstatt auf")
	}
	eigen := css[len(Stil(erscheinungsbild.Neon)):]
	for _, m := range regexp.MustCompile(`url\((.{0,24})`).FindAllStringSubmatch(eigen, -1) {
		if !strings.HasPrefix(m[1], `"data:image/svg+xml,`) {
			t.Errorf("fremder Bezug: %s", m[0])
		}
	}
	for _, v := range []string{"@import", "@font-face", "%3Cscript", "href", "%3Cimage", "javascript"} {
		if strings.Contains(eigen, v) {
			t.Errorf("Matrix enthält %q", v)
		}
	}
	// Jede Regel steht in einem Block nur für Bildschirme ohne erzwungene Farben,
	// jede laufende Animation zusätzlich in einem ohne „Bewegung reduzieren“.
	block := ""
	for _, z := range strings.Split(eigen, "\n") {
		if strings.HasPrefix(z, "@") {
			block = z
			if !strings.HasPrefix(z, "@media screen and (forced-colors: none)") && !strings.HasPrefix(z, "@keyframes fw-") {
				t.Errorf("unerwarteter Block %q", z)
			}
		}
		if strings.Contains(z, "animation: fw-") && !strings.Contains(block, "prefers-reduced-motion: no-preference") {
			t.Errorf("Animation ohne Rücksicht auf „Bewegung reduzieren“: %.60s", z)
		}
	}
	// Bewegt wird nur, was der Browser ohne Neuzeichnen kann.
	for _, m := range regexp.MustCompile(`(?m)^@keyframes [^\n]*`).FindAllString(eigen, -1) {
		for _, e := range regexp.MustCompile(`([a-z-]+):`).FindAllStringSubmatch(m, -1) {
			if e[1] != "transform" && e[1] != "translate" && e[1] != "opacity" {
				t.Errorf("Animation von %s zeichnet neu: %.60s", e[1], m)
			}
		}
	}
	if len(eigen) > 100_000 {
		t.Errorf("Matrix ist mit %d Byte zu groß", len(eigen))
	}
	// Schriftzüge und Zahl der Elemente passen zu den Regeln.
	for _, z := range []string{"/* FamilienWölkchen */", "/* fcknzsfckafd */"} {
		if !strings.Contains(eigen, z) {
			t.Errorf("Schriftzug %s fehlt", z)
		}
	}
	for e, letzte := range map[string]int{"i": strings.Count(erscheinungsbild.Regen, "<i>"), "u": 2, "s": 3} {
		if strings.Count(erscheinungsbild.Regen, "<"+e+"></"+e+">") != letzte ||
			!strings.Contains(eigen, fmt.Sprintf(".regen %s:nth-of-type(%d) {", e, letzte)) || strings.Contains(eigen, fmt.Sprintf(".regen %s:nth-of-type(%d) {", e, letzte+1)) {
			t.Errorf("Elemente %s passen nicht zum Stylesheet", e)
		}
	}
	// Höchstens ein roter Buchstabe zugleich: Die drei teilen sich einen Zyklus,
	// jeder ist nur in seinem eigenen Abschnitt im Bild.
	rot := regexp.MustCompile(`animation: fw-rot (\d+)s linear (\d+)s infinite backwards`).FindAllStringSubmatch(eigen, -1)
	sichtbar := regexp.MustCompile(`@keyframes fw-rot \{ 0% \{ transform: translateY\(-100%\); \} (\d+)%, 100% \{ transform: translateY\(100vh\); \} \}`).FindStringSubmatch(eigen)
	if len(rot) != 3 || sichtbar == nil {
		t.Fatal("rote Buchstaben nicht gefunden")
	}
	anteil, _ := strconv.ParseFloat(sichtbar[1], 64)
	for i, r := range rot {
		zyklus, _ := strconv.ParseFloat(r[1], 64)
		start, _ := strconv.ParseFloat(r[2], 64)
		naechster, _ := strconv.ParseFloat(rot[(i+1)%3][2], 64)
		if i == 2 {
			naechster += zyklus
		}
		if r[1] != rot[0][1] || start+zyklus*anteil/100 >= naechster {
			t.Errorf("roter Buchstabe %d überschneidet sich mit dem nächsten", i+1)
		}
	}
	if n := strings.Count(eigen, "stroke='%23ff2a2a'"); n != 3 {
		t.Errorf("%d rote Zeichen im Stylesheet, 3 erwartet", n)
	}

	type farbe [3]float64
	ueber := func(o, u farbe, a float64) (f farbe) {
		for i := range f {
			f[i] = o[i]*a + u[i]*(1-a)
		}
		return
	}
	text := func(f farbe) string { return fmt.Sprintf("#%02x%02x%02x", int(f[0]+.5), int(f[1]+.5), int(f[2]+.5)) }
	// Tropfen dürfen sich beliebig überlagern; gerechnet wird deshalb mit
	// reinem Weiß hinter jedem Schleier, heller kann es nicht werden.
	regen := farbe{255, 255, 255}
	farben := map[string]string{}
	for _, m := range regexp.MustCompile(`--([a-z-]+): (#[0-9a-f]{6});`).FindAllStringSubmatch(eigen, -1) {
		farben[m[1]] = m[2]
	}
	hinter := map[string]string{"flaeche": farben["flaeche"], "eingabe": farben["eingabe"]}
	for i, m := range regexp.MustCompile(`--(schleier[a-z-]*): rgb\((\d+) (\d+) (\d+) / ([0-9.]+)\)`).FindAllStringSubmatch(eigen, -1) {
		var f farbe
		for j := range f {
			f[j], _ = strconv.ParseFloat(m[2+j], 64)
		}
		a, _ := strconv.ParseFloat(m[5], 64)
		hinter[fmt.Sprintf("%s %d", m[1], i)] = text(ueber(f, regen, a))
	}
	if len(hinter) != 5 {
		t.Fatalf("Hintergründe: %v", hinter)
	}
	for _, f := range []string{"text", "leise", "akzent", "magenta", "gift", "gut", "warn", "schlecht"} {
		for n, h := range hinter {
			if k := kontrast(t, farben[f], h); k < 4.5 {
				t.Errorf("%s auf %s (%s) nur %.2f:1", f, n, h, k)
			}
		}
	}
	for _, p := range [][2]string{{"akzent-text", "akzent"}, {"akzent-text", "gift"}, {"akzent-text", "schlecht"}} {
		if k := kontrast(t, farben[p[0]], farben[p[1]]); k < 4.5 {
			t.Errorf("%s auf %s nur %.2f:1", p[0], p[1], k)
		}
	}
	for _, h := range []string{"flaeche", "eingabe"} {
		if k := kontrast(t, farben["rand"], farben[h]); k < 3 {
			t.Errorf("Rand auf %s nur %.2f:1", h, k)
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
	if !strings.Contains(body, `value="dunkel" checked`) || strings.Contains(body, `value="neon" checked`) || !strings.Contains(body, "Matrix (Standard)") {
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
	for _, bild := range []string{erscheinungsbild.Neon, erscheinungsbild.Matrix, erscheinungsbild.Hell, erscheinungsbild.Dunkel} {
		css := string(Stil(bild))
		for _, z := range strings.Split(strings.TrimSpace(adressmaske.CSS), "\n") {
			if !strings.Contains(css, z) {
				t.Errorf("%s: Regel %q fehlt", bild, z)
			}
		}
	}
}
