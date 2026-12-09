package sonstiges

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

// Mechanik und Aussehen der Werkzeuge bleiben wie vom Herausgeber geliefert;
// angepasst sind nur Domainnamen und Kontakt, Versionsnummern, Rückweg,
// Namen, Symbole und Installation als App (SPEC.md 10.1). Jede Änderung an
// ihnen ist eine bewusste Entscheidung und muss diese Prüfsummen mit anpassen.
var pruefsummen = map[string]string{
	"AudioTeppich.html":   "beea62f33c9443bea8cac4806d402fc7dbbce0f3deeac7e293c2390bff0cf031",
	"einhornball.html":    "b931e0a95c52be772a081335c2cffb045ce8a020d9ec469f090d77c8e366255e",
	"einmaleins.html":     "b6da49c8e1b6dd8a392f7f2804b78fcd6075ea95df298c842d65ea6006e21ed3",
	"erdkundig.html":      "fb5cc787a5230e2fff082f6ff9896a289bf4aeea5049ef290736a3a38bead521",
	"proxy.php":           "25ce67e43212eb9b3d5ad6587047979e508601c1f668b3b8150e6aa79b8fed19",
	"Zaehlerstaende.html": "33c968fbc73dddbc311ff3b0abdabac5ef6190e553f2bf75c9e0b19fc83c5c7e",
}

func TestDateienUnveraendert(t *testing.T) {
	d, err := Dateien()
	if err != nil {
		t.Fatal(err)
	}
	for name, soll := range pruefsummen {
		b, ok := d[name]
		if !ok {
			t.Fatalf("%s fehlt", name)
		}
		h := sha256.Sum256(b)
		if hex.EncodeToString(h[:]) != soll {
			t.Errorf("%s wurde verändert", name)
		}
	}
	// Werkzeuge, proxy.php, Service Worker, je Werkzeug ein Manifest und drei Symbole.
	if want := len(pruefsummen) + 1 + 4*len(Liste); len(d) != want {
		t.Fatalf("%d Dateien, erwartet %d", len(d), want)
	}
}

func TestListeZeigtAufVorhandeneDateien(t *testing.T) {
	d, _ := Dateien()
	if len(Liste) != 5 {
		t.Fatalf("%d Einträge, erwartet 5", len(Liste))
	}
	for _, w := range Liste {
		if _, ok := d[w.Datei]; !ok {
			t.Errorf("%s: Datei %s fehlt", w.Name, w.Datei)
		}
	}
	if _, ok := d[ProxyDatei]; !ok {
		t.Error("proxy.php fehlt")
	}
}

// Auf einer Instanz verweisen die Werkzeuge nicht auf ihre früheren Domains
// und nennen keinen Kontakt des Werkzeugautors. Das Kennwort „erdkundig.de“
// im Sicherungsformat von Erdkundig bleibt, damit vorhandene Sicherungen
// lesbar bleiben.
func TestKeineFruherenDomainsOderKontakte(t *testing.T) {
	d, _ := Dateien()
	verboten := regexp.MustCompile(`(?i)audioteppich\.de|einhornball\.de|1x1spiel|23\.social|@iak\b|erdkundig\.de`)
	erlaubt := regexp.MustCompile(`app(: | !== )'erdkundig\.de'`)
	for name, b := range d {
		for _, m := range verboten.FindAllIndex(b, -1) {
			start := m[0] - 12
			if start < 0 {
				start = 0
			}
			if !erlaubt.Match(b[start : m[1]+1]) {
				t.Errorf("%s: %q", name, b[m[0]:m[1]])
			}
		}
	}
}

// Werkzeuge mit eigener CSP über Prüfsummen (Erdkundig) laufen nur, wenn die
// Prüfsummen zu den eingebetteten Skripten und Stilen passen. Jede Textänderung
// darin verlangt neue Werte.
func TestCSPPruefsummenPassen(t *testing.T) {
	d, _ := Dateien()
	csp := regexp.MustCompile(`http-equiv="Content-Security-Policy" content="([^"]*)"`)
	for name, b := range d {
		m := csp.FindSubmatch(b)
		if m == nil || !regexp.MustCompile(`'sha256-`).Match(m[1]) {
			continue
		}
		for _, art := range []string{"script", "style"} {
			for _, inhalt := range regexp.MustCompile(`(?s)<`+art+`>(.*?)</`+art+`>`).FindAllSubmatch(b, -1) {
				h := sha256.Sum256(inhalt[1])
				soll := "'sha256-" + base64.StdEncoding.EncodeToString(h[:]) + "'"
				if !regexp.MustCompile(regexp.QuoteMeta(soll)).Match(m[1]) {
					t.Errorf("%s: %s-Prüfsumme %s fehlt in der CSP", name, art, soll)
				}
			}
		}
	}
}

// Jedes Werkzeug ist eine eigenständige Datei: keine Skripte, Stile, Schriften
// oder Bilder von anderen Adressen (SPEC.md 10.1). Links auf fremde Seiten
// sind erlaubt, weil sie nur bewusst angeklickt werden.
func TestKeineExternenRessourcen(t *testing.T) {
	d, _ := Dateien()
	tag := regexp.MustCompile(`(?i)<(script|link|img|iframe|audio|video|source|object|embed)\b[^>]*\b(src|href)\s*=\s*["']?(https?:)?//`)
	css := regexp.MustCompile(`(?i)(url\(\s*["']?(https?:)?//|@import)`)
	for _, w := range Liste {
		b := d[w.Datei]
		if m := tag.Find(b); m != nil {
			t.Errorf("%s lädt eine fremde Ressource: %.80s", w.Datei, m)
		}
		if m := css.Find(b); m != nil {
			t.Errorf("%s lädt Stil oder Schrift von außen: %.80s", w.Datei, m)
		}
	}
}

// Name, Manifest, Symbole, Rückweg und Service Worker sind in jedem Werkzeug
// gleich angeschlossen (SPEC.md 10.1).
func TestWerkzeugeAlsApp(t *testing.T) {
	d, _ := Dateien()
	for _, w := range Liste {
		b := string(d[w.Datei])
		for _, soll := range []string{
			"<title>" + w.AppName() + "</title>",
			`<link rel="manifest" href="` + w.Manifestdatei() + `">`,
			`<link rel="apple-touch-icon" href="symbole/` + w.Kennung + `-180.png">`,
			`<link rel="icon" type="image/svg+xml" href="data:image/svg+xml,`,
			`<a id="fw-zurueck" class="fw-zurueck" href="/sonstiges/" hidden>← FamilienWölkchen</a>`,
			`navigator.serviceWorker.register(u, {scope: location.pathname})`,
			`if (p !== 'https:' && p !== 'http:') return;`,
		} {
			if !strings.Contains(b, soll) {
				t.Errorf("%s: %q fehlt", w.Datei, soll)
			}
		}
		if strings.Count(b, `rel="icon"`) != 1 {
			t.Errorf("%s: genau ein Favicon erwartet", w.Datei)
		}
		var m struct {
			ID, Name, ShortName, StartURL, Scope, Display string
			Icons                                         []struct{ Src, Sizes, Purpose string }
		}
		raw := d[w.Manifestdatei()]
		dec := json.NewDecoder(strings.NewReader(strings.NewReplacer(`"short_name"`, `"ShortName"`, `"start_url"`, `"StartURL"`).Replace(string(raw))))
		if err := dec.Decode(&m); err != nil {
			t.Fatalf("%s: %v", w.Manifestdatei(), err)
		}
		url := Pfad + w.Datei
		if m.Name != w.AppName() || m.ShortName != w.Name || m.StartURL != url || m.Scope != url || m.ID != url || m.Display != "standalone" {
			t.Errorf("%s: %+v", w.Manifestdatei(), m)
		}
		groessen := map[string]bool{}
		for _, s := range m.Icons {
			groessen[s.Sizes+"/"+s.Purpose] = true
			png := d[s.Src]
			if len(png) < 8 || string(png[1:4]) != "PNG" {
				t.Errorf("%s: Symbol %s fehlt oder ist kein PNG", w.Manifestdatei(), s.Src)
			}
		}
		for _, g := range []string{"192x192/any", "512x512/any", "512x512/maskable"} {
			if !groessen[g] {
				t.Errorf("%s: Symbol %s fehlt", w.Manifestdatei(), g)
			}
		}
		if _, ok := d["symbole/"+w.Kennung+"-180.png"]; !ok {
			t.Errorf("%s: Apple-Symbol fehlt", w.Datei)
		}
	}
	sw := string(d[ServiceWorker])
	for _, soll := range []string{"self.registration.scope", "startsWith('/werkzeuge/')", "endsWith('.php')", "caches.open"} {
		if !strings.Contains(sw, soll) {
			t.Errorf("sw.js: %q fehlt", soll)
		}
	}
}

// Die Werkzeuge zeigen keine eigenen Versionsnummern (SPEC.md 10.1).
// Geprüft wird der sichtbare Text: ohne Skripte, Stile und Kommentare.
func TestKeineVersionsnummern(t *testing.T) {
	d, _ := Dateien()
	weg := regexp.MustCompile(`(?s)<script\b.*?</script>|<style\b.*?</style>|<!--.*?-->|<svg\b.*?</svg>`)
	version := regexp.MustCompile(`(?i)\bv\d+\.\d+|\bVersion\s+v?\d`)
	for _, w := range Liste {
		text := weg.ReplaceAll(d[w.Datei], nil)
		if m := version.Find(text); m != nil {
			t.Errorf("%s zeigt eine Versionsnummer: %q", w.Datei, m)
		}
	}
	if regexp.MustCompile(`version:\s*VERSION|const VERSION`).Match(d["erdkundig.html"]) {
		t.Error("erdkundig.html führt noch eine eigene Versionskonstante")
	}
}

// Zählerstände lädt keine Datendatei vom Server; der Stand liegt im Browser.
func TestZaehlerstaendeOhneAutomatischenAbruf(t *testing.T) {
	d, _ := Dateien()
	b := string(d["Zaehlerstaende.html"])
	if strings.Contains(b, "fetch(") || strings.Contains(b, "automatisch geladen") || strings.Contains(b, "0.Archiv") {
		t.Error("Zählerstände ruft noch eine Datendatei ab oder erwähnt das")
	}
	if !strings.Contains(b, "localStorage.setItem(STORE") {
		t.Error("Zählerstände speichert den Stand nicht im Browser")
	}
}
