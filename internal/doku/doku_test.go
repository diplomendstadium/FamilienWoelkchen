package doku

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/zugang"
)

const wurzel = "../.."

func lies(t *testing.T, pfad string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(wurzel, pfad))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// aktuelleVersion ist die höchste Version mit Release-Notes: Die Notes der
// Version in Arbeit entstehen zuerst, alle Dokumente nennen dann sie.
func aktuelleVersion(t *testing.T) string {
	t.Helper()
	ds, err := os.ReadDir(filepath.Join(wurzel, "release-notes"))
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`^v(\d+)\.(\d+)\.md$`)
	best, bm, bn := "", -1, -1
	for _, d := range ds {
		m := re.FindStringSubmatch(d.Name())
		if m == nil {
			continue
		}
		a, _ := strconv.Atoi(m[1])
		b, _ := strconv.Atoi(m[2])
		if a > bm || (a == bm && b > bn) {
			best, bm, bn = "v"+m[1]+"."+m[2], a, b
		}
	}
	if best == "" {
		t.Fatal("keine Release-Notes gefunden")
	}
	return best
}

// TestVersionskoepfe: README, SPEC, PROMPT, PROZESS und DEPENDENCIES nennen im
// Kopf die aktuelle Version (Befund F-09 des Reviews vom 19.12.2026).
func TestVersionskoepfe(t *testing.T) {
	v := aktuelleVersion(t)
	pruefe := map[string][]string{
		"README.md":       {"Version " + v + ".", "Diese Anleitung gilt für " + v + "."},
		"SPEC.md":         {"Aktuelle Softwareversion: **" + v + "**."},
		"PROMPT.md":       {"Aktuelle Softwareversion: **" + v + "**."},
		"DEPENDENCIES.md": {"Version " + v + "."},
	}
	if _, err := os.Stat(filepath.Join(wurzel, "PROZESS.md")); err == nil {
		pruefe["PROZESS.md"] = []string{"Aktuelle Softwareversion: **" + v + "**."}
	}
	for datei, soll := range pruefe {
		kopf := lies(t, datei)
		if i := strings.Index(kopf, "\n## "); i > 0 && datei != "README.md" {
			kopf = kopf[:i]
		}
		for _, s := range soll {
			if !strings.Contains(kopf, s) {
				t.Errorf("%s: %q fehlt (aktuelle Version laut release-notes: %s)", datei, s, v)
			}
		}
	}
}

var zahlwort = map[string]int{"eins": 1, "zwei": 2, "drei": 3, "vier": 4, "fünf": 5, "sechs": 6, "sieben": 7,
	"acht": 8, "neun": 9, "zehn": 10, "elf": 11, "zwölf": 12, "dreizehn": 13, "vierzehn": 14, "fünfzehn": 15,
	"sechzehn": 16, "siebzehn": 17, "achtzehn": 18, "neunzehn": 19, "zwanzig": 20}

// TestAppArmorProfilzahl: Jede Zahlenangabe „N Profile“ in SPEC, README und
// Dienstkontenliste stimmt mit den erzeugten Profilen überein (F-07).
func TestAppArmorProfilzahl(t *testing.T) {
	n := len(install.AppArmorUnits())
	re := regexp.MustCompile(`(?i)\b(\d+|eins|zwei|drei|vier|fünf|sechs|sieben|acht|neun|zehn|elf|zwölf|dreizehn|vierzehn|fünfzehn|sechzehn|siebzehn|achtzehn|neunzehn|zwanzig)\s+(?:eigene\s+|erzwungene\s+)?(?:AppArmor-)?Profile\b`)
	gefunden := 0
	for _, datei := range []string{"SPEC.md", "README.md", "docs/dienstkonten.md"} {
		for _, m := range re.FindAllStringSubmatch(lies(t, datei), -1) {
			z, err := strconv.Atoi(m[1])
			if err != nil {
				z = zahlwort[strings.ToLower(m[1])]
			}
			gefunden++
			if z != n {
				t.Errorf("%s: %q, der Installer erzeugt %d Profile", datei, m[0], n)
			}
		}
	}
	if gefunden == 0 {
		t.Errorf("SPEC.md nennt die Zahl der AppArmor-Profile nicht (%d)", n)
	}
}

// eigeneKonten sind alle Dienstkonten, unter denen Units laufen oder die der
// Installer anlegt (ohne root).
func eigeneKonten(t *testing.T) []string {
	t.Helper()
	set := map[string]bool{mail.PostfachKonto: true}
	for _, a := range install.Accounts {
		set[a.Name] = true
	}
	for _, d := range install.VerwaltungsDienste {
		set[zugang.Konto(d)] = true
	}
	vs, err := filepath.Glob(filepath.Join(wurzel, "internal/install/vorlagen/*"))
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`(?m)^User=(\S+)$`)
	for _, v := range vs {
		b, err := os.ReadFile(v)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			if m[1] != "root" && !strings.Contains(m[1], "%") {
				set[m[1]] = true
			}
		}
	}
	var out []string
	for k := range set {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// TestDienstkonten: docs/dienstkonten.md führt jedes Konto in der Kontentabelle
// (F-09; SPEC 5.2 verlangt dokumentierte Identitäten).
func TestDienstkonten(t *testing.T) {
	doc := lies(t, "docs/dienstkonten.md")
	i := strings.Index(doc, "## Konten")
	j := strings.Index(doc[i+1:], "\n## ")
	if i < 0 || j < 0 {
		t.Fatal("docs/dienstkonten.md: Abschnitt „## Konten“ fehlt")
	}
	tabelle := doc[i : i+1+j]
	for _, k := range eigeneKonten(t) {
		if !strings.Contains(tabelle, "| `"+k+"`") && !strings.Contains(tabelle, ", `"+k+"`") {
			t.Errorf("docs/dienstkonten.md: Konto %s fehlt in der Kontentabelle", k)
		}
	}
}

// TestKomponentenPins: DEPENDENCIES nennt die gepinnte Etherpad-Version und die
// Mindestversionen des Komponentenrahmens (F-09).
func TestKomponentenPins(t *testing.T) {
	deps := lies(t, "DEPENDENCIES.md")
	var ep struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal([]byte(lies(t, "release/etherpad.json")), &ep); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(deps, "| Etherpad | "+ep.Version+" |") {
		t.Errorf("DEPENDENCIES.md: Etherpad-Zeile nennt nicht %s (release/etherpad.json)", ep.Version)
	}
	var frame struct {
		Components []struct {
			Name    string `json:"name"`
			Minimum string `json:"minimum_version"`
		} `json:"components"`
	}
	if err := json.Unmarshal([]byte(lies(t, "release/component-frame.json")), &frame); err != nil {
		t.Fatal(err)
	}
	zeile := map[string]string{"nextcloud": "| Nextcloud-Server", "nextcloud-notes": "| Nextcloud Notes |"}
	for _, c := range frame.Components {
		anfang, ok := zeile[c.Name]
		if !ok {
			anfang = "(`" + c.Name + "`) |"
		}
		i := strings.Index(deps, anfang)
		if i < 0 {
			continue // Debian-Pakete ohne eigene Zeile
		}
		z := deps[i:]
		z = z[:strings.IndexByte(z, '\n')]
		if !strings.Contains(z, "| "+c.Minimum) {
			t.Errorf("DEPENDENCIES.md: Zeile %q nennt nicht die Mindestversion %s des Komponentenrahmens", anfang, c.Minimum)
		}
	}
}

// TestKeineTotenPlatzhalter: Vorlagen und Weboberflächen enthalten keine
// Entwicklungsreste (F-07: „Dienste späterer Stufen“ in der Caddy-Vorlage).
func TestKeineTotenPlatzhalter(t *testing.T) {
	verboten := []string{"späterer Stufen", "Entwicklungsstufen", "TODO", "FIXME", "XXX"}
	for _, muster := range []string{"internal/install/vorlagen/*", "internal/verwaltung/web/*", "internal/sonstiges/startseite/*"} {
		vs, _ := filepath.Glob(filepath.Join(wurzel, muster))
		for _, v := range vs {
			b, err := os.ReadFile(v)
			if err != nil {
				continue
			}
			for _, w := range verboten {
				if strings.Contains(string(b), w) {
					t.Errorf("%s enthält %q", strings.TrimPrefix(v, wurzel+"/"), w)
				}
			}
		}
	}
}

// TestLinks: Relative Links der Hauptdokumente zeigen auf vorhandene Dateien.
func TestLinks(t *testing.T) {
	re := regexp.MustCompile(`\]\(([^)\s]+)\)`)
	for _, datei := range []string{"README.md", "SPEC.md", "PROMPT.md", "PROZESS.md", "DEPENDENCIES.md", "audits/README.md", "docs/dienstkonten.md", "docs/v2.1/planung.md"} {
		b, err := os.ReadFile(filepath.Join(wurzel, datei))
		if err != nil {
			if os.IsNotExist(err) && datei == "PROZESS.md" {
				continue
			}
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			ziel := m[1]
			if strings.Contains(ziel, "://") || strings.HasPrefix(ziel, "#") || strings.HasPrefix(ziel, "mailto:") {
				continue
			}
			ziel, _, _ = strings.Cut(ziel, "#")
			p := filepath.Join(wurzel, filepath.Dir(datei), ziel)
			if _, err := os.Stat(p); err != nil {
				t.Errorf("%s: Link auf %s führt ins Leere", datei, m[1])
			}
		}
	}
}
