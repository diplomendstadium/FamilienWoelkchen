package sonstiges

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"regexp"
	"testing"
)

// Mechanik und Aussehen der Werkzeuge bleiben wie vom Herausgeber geliefert;
// für v1.2 sind nur Domainnamen und Kontakt entfernt (SPEC.md 10.1). Jede
// Änderung an ihnen ist eine bewusste Entscheidung und muss diese Prüfsummen
// mit anpassen.
var pruefsummen = map[string]string{
	"AudioTeppich.html":   "248cf00e764aef4df3d6920dfcc3ad50d2feaa2a34fe6cc16490de3f9bbde646",
	"einhornball.html":    "66ad3ae348594b3cb8235015cb1187df3b9b82372a0c6e6fe3b6b853cae348ee",
	"einmaleins.html":     "8ad931f72be4c59fdecd1f7bd6dc10bd9102e8c1a02d22ad9854719521fcabc0",
	"erdkundig.html":      "df6df3199aa7baea9f5e1809a732c34839cd9954187cd477a8915f0f41256bec",
	"proxy.php":           "25ce67e43212eb9b3d5ad6587047979e508601c1f668b3b8150e6aa79b8fed19",
	"Zaehlerstaende.html": "80ff21dc5e5303f47db73055e826c22a9c25e38505050e8d02950ad26e522821",
}

func TestDateienUnveraendert(t *testing.T) {
	d, err := Dateien()
	if err != nil {
		t.Fatal(err)
	}
	if len(d) != len(pruefsummen) {
		t.Fatalf("%d Dateien, erwartet %d", len(d), len(pruefsummen))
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
