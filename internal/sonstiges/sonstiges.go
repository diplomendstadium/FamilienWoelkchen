// Package sonstiges liefert die eigenständigen Werkzeuge des Herausgebers
// (SPEC.md 10.1): Spiele und kleine Helfer, die ursprünglich als eigene
// Webseiten entstanden sind. Sie werden als statische Dateien unter
// https://HAUPTDOMAIN/werkzeuge/ ausgeliefert; die Startseite verlinkt sie
// über die Seite „Sonstiges“.
//
// Jedes Werkzeug ist genau eine HTML-Datei mit eingebettetem Skript, Stil und
// Favicon, ohne externe Abhängigkeiten; heruntergeladen funktioniert sie auch
// lokal. Was der Server ergänzt, erzeugt dieses Paket: je Werkzeug ein
// Web-App-Manifest, einen gemeinsamen Service Worker für die Nutzung ohne
// Netz und die PNG-Symbole für Startbildschirme. Die HTML-Dateien verweisen
// darauf nur relativ und übergehen es, wenn sie lokal geöffnet sind.
//
// Die Werkzeuge bekommen eine eigene, lockerere Content-Security-Policy
// (Caddyfile.tmpl); Start- und Verwaltungsseiten bleiben streng. Der
// Podcast-Proxy von AudioTeppich (proxy.php) läuft in einem eigenen
// PHP-FPM-Pool und antwortet nur Geräten im eigenen WireGuard-VPN.
package sonstiges

import (
	"embed"
	"encoding/json"
	"io/fs"
	"path"
)

//go:embed werkzeuge symbole/*.png
var dateien embed.FS

// Pfad ist der URL-Pfad der Werkzeuge unter der Hauptdomain.
const Pfad = "/werkzeuge/"

// ProxyDatei ist der Podcast-Proxy von AudioTeppich; er muss neben
// AudioTeppich.html liegen (das Werkzeug sucht ihn relativ zu sich selbst).
const ProxyDatei = "proxy.php"

// ServiceWorker ist der gemeinsame Service Worker der Werkzeuge.
const ServiceWorker = "sw.js"

// Werkzeug ist ein Eintrag der Seite „Sonstiges“.
type Werkzeug struct {
	Datei, Name, Text string
	// Kennung benennt Manifest und Symbole (NAME.webmanifest, symbole/NAME-*.png).
	Kennung string
	// NurVPN: der Podcast-Abruf des Werkzeugs antwortet nur im eigenen VPN.
	NurVPN bool
}

// Liste ist die Reihenfolge der Seite „Sonstiges“ (Namen vom Herausgeber).
var Liste = []Werkzeug{
	{"AudioTeppich.html", "AudioTeppich", "Endloser Klangteppich aus Podcast-Gemurmel", "audioteppich", true},
	{"CookieCollector.html", "CookieCollector", "Öffnet per Klick zufällige Seiten, damit dein Browser Cookies sammelt", "cookiecollector", false},
	{"einhornball.html", "EinhornBall", "Partyspiel für bis zu zehn Spieler mit Controller oder Touch", "einhornball", false},
	{"einmaleins.html", "1x1-Trainer", "Das kleine Einmaleins spielerisch üben", "einmaleins", false},
	{"erdkundig.html", "Erdkundig", "Bundesländer, Hauptstädte und Länder der Welt lernen", "erdkundig", false},
	{"Kfz-Kosten.html", "Kfz-Kosten", "Kosten pro Kilometer und Monat samt Wertverlust des Autos", "kfzkosten", false},
	{"Zaehlerstaende.html", "Zählerstände", "Strom, Wasser und Gas im Zeitverlauf", "zaehlerstaende", false},
}

// AppName ist der Name eines Werkzeugs als App („FamilienWölkchen · NAME“).
func (w Werkzeug) AppName() string { return "FamilienWölkchen · " + w.Name }

// Manifestdatei ist der Dateiname des Web-App-Manifests.
func (w Werkzeug) Manifestdatei() string { return w.Kennung + ".webmanifest" }

// Farben der Neon-Werkstatt für Startbildschirm und Fensterleiste.
const (
	hintergrund = "#0f0820"
	themenfarbe = "#2a0f45"
)

type manifestSymbol struct {
	Src     string `json:"src"`
	Sizes   string `json:"sizes"`
	Type    string `json:"type"`
	Purpose string `json:"purpose"`
}

type manifest struct {
	ID              string           `json:"id"`
	Name            string           `json:"name"`
	ShortName       string           `json:"short_name"`
	Description     string           `json:"description"`
	Lang            string           `json:"lang"`
	StartURL        string           `json:"start_url"`
	Scope           string           `json:"scope"`
	Display         string           `json:"display"`
	BackgroundColor string           `json:"background_color"`
	ThemeColor      string           `json:"theme_color"`
	Icons           []manifestSymbol `json:"icons"`
}

// Manifest erzeugt das Web-App-Manifest eines Werkzeugs. Geltungsbereich ist
// die HTML-Datei selbst, damit jedes Werkzeug eine eigene App bleibt.
func (w Werkzeug) Manifest() ([]byte, error) {
	url := Pfad + w.Datei
	sym := func(px, zweck string) manifestSymbol {
		return manifestSymbol{"symbole/" + w.Kennung + "-" + px + ".png", px + "x" + px, "image/png", zweck}
	}
	m := manifest{
		ID: url, Name: w.AppName(), ShortName: w.Name, Description: w.Text, Lang: "de",
		StartURL: url, Scope: url, Display: "standalone",
		BackgroundColor: hintergrund, ThemeColor: themenfarbe,
		Icons: []manifestSymbol{sym("192", "any"), sym("512", "any"), sym("512", "maskable")},
	}
	b, err := json.MarshalIndent(m, "", "  ")
	return append(b, '\n'), err
}

// swQuelle hält jedes Werkzeug ohne Netz nutzbar: erst Netz, ohne Netz der
// zuletzt geladene Stand. Jede Registrierung gilt nur für ihre HTML-Datei;
// beim Installieren legt sie diese sofort ab. Der Podcast-Abruf und fremde
// Adressen gehen nie durch den Zwischenspeicher.
const swQuelle = `/* FamilienWölkchen: Werkzeuge ohne Netz nutzbar (SPEC.md 10.1). */
'use strict';
const ABLAGE = 'fw-werkzeuge-1';

function eigen(url) {
  const u = new URL(url);
  return u.origin === self.location.origin && u.pathname.startsWith('/werkzeuge/') && !u.pathname.endsWith('.php');
}

self.addEventListener('install', (e) => {
  e.waitUntil(caches.open(ABLAGE).then((a) => a.add(self.registration.scope)).catch(() => {}).then(() => self.skipWaiting()));
});

self.addEventListener('activate', (e) => {
  e.waitUntil(self.clients.claim());
});

self.addEventListener('fetch', (e) => {
  const r = e.request;
  if (r.method !== 'GET' || !eigen(r.url)) return;
  e.respondWith((async () => {
    const ablage = await caches.open(ABLAGE);
    try {
      const antwort = await fetch(r, {cache: 'no-cache'});
      if (antwort.ok && antwort.type === 'basic') await ablage.put(r, antwort.clone());
      return antwort;
    } catch (fehler) {
      const alt = await ablage.match(r, {ignoreSearch: true});
      if (alt) return alt;
      throw fehler;
    }
  })());
});
`

// Dateien liefert alle auszuliefernden Dateien (relativer Pfad → Inhalt):
// die Werkzeuge mit proxy.php, ihre Manifeste, den Service Worker und die
// Symbole unter symbole/.
func Dateien() (map[string][]byte, error) {
	out := map[string][]byte{}
	sub, err := fs.Sub(dateien, "werkzeuge")
	if err != nil {
		return nil, err
	}
	err = fs.WalkDir(sub, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(sub, p)
		out[p] = b
		return err
	})
	if err != nil {
		return nil, err
	}
	symbole, err := fs.Glob(dateien, "symbole/*.png")
	if err != nil {
		return nil, err
	}
	for _, p := range symbole {
		b, err := fs.ReadFile(dateien, p)
		if err != nil {
			return nil, err
		}
		out[path.Join("symbole", path.Base(p))] = b
	}
	for _, w := range Liste {
		m, err := w.Manifest()
		if err != nil {
			return nil, err
		}
		out[w.Manifestdatei()] = m
	}
	out[ServiceWorker] = []byte(swQuelle)
	return out, nil
}
