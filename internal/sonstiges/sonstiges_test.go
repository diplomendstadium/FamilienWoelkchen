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
	"AudioTeppich.html":    "133190d4f881676300446fa961c009a47b2c466170cdee98279ca5f8c78b2c5b",
	"CookieCollector.html": "6950430cd328626076ee2271bed96e5862eacb275d2f1cf2f73eb7c9e95ce4d4",
	"einhornball.html":     "592630647f022f191a2b468ea8d5031af1af4432feeb091845c8bb256e86b0ab",
	"Kfz-Kosten.html":      "698fce9faa8159af86724ea7a280eb02e8a63ed84ff64afb176a0f319894c73d",
	"proxy.php":            "8029ffdf54199f3c61495a2e2a732717ab8c9d7ba69460b8d1427a2f45992d17",
	"Zaehlerstaende.html":  "739ca540e3e6fb67850c950ced63996bba38518dca96e4bf89fdeb38bb359763",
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
			// Im Attribut nur einfache Anführungszeichen und %23 statt #, sonst endet href vorzeitig.
			`<link rel="icon" type="image/svg+xml" href="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 512 512'%3E`,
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
		if m := regexp.MustCompile(`<link rel="icon" type="image/svg\+xml" href="([^"]*)">`).FindStringSubmatch(b); m == nil || strings.ContainsAny(m[1], "#<>") {
			t.Errorf("%s: Favicon-Adresse nicht vollständig maskiert", w.Datei)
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
}

// Zählerstände lädt keine Datendatei vom Server und hält den Stand wie
// Kfz-Kosten nur in der Datei, die der Nutzer öffnet oder speichert; zuerst
// kommt die Auswahl der Datei (SPEC.md 10.1). Einen früher im Browser
// gespeicherten Stand bietet es nur noch zur Übernahme an.
func TestZaehlerstaendeNurMitDatei(t *testing.T) {
	d, _ := Dateien()
	b := string(d["Zaehlerstaende.html"])
	if strings.Contains(b, "fetch(") || strings.Contains(b, "automatisch geladen") || strings.Contains(b, "0.Archiv") {
		t.Error("Zählerstände ruft noch eine Datendatei ab oder erwähnt das")
	}
	if strings.Contains(b, "localStorage.setItem") {
		t.Error("Zählerstände speichert noch im Browser")
	}
	for _, soll := range []string{`<section id="home" class="welcome">`, `<div id="app" hidden>`, `id="home-open"`, `id="new"`, "localStorage.removeItem(STORE)"} {
		if !strings.Contains(b, soll) {
			t.Errorf("Zählerstände: %q fehlt", soll)
		}
	}
}

// Befund F-11: „Origin: null“ nur mit dem Instanzschlüssel, verglichen in
// konstanter Zeit; keine pauschal erlaubten Herkünfte.
func TestProxyNullNurMitSchluessel(t *testing.T) {
	d, err := Dateien()
	if err != nil {
		t.Fatal(err)
	}
	p := string(d[ProxyDatei])
	for _, want := range []string{"const ALLOWED_ORIGINS = [];", "if ($origin === 'null') {", "hash_equals($k, (string)($_GET['schluessel'] ?? ''))",
		"getenv('FW_PROXY_SCHLUESSEL')", "'navigate'", "!isset($_SERVER['HTTP_ORIGIN'])"} {
		if !strings.Contains(p, want) {
			t.Errorf("proxy.php ohne %q", want)
		}
	}
	if strings.Contains(p, "    'null',") {
		t.Error("null pauschal erlaubt")
	}
}
