package lernen

// Seiten der Lernspiele: Übersicht, Datenschutz, die beiden Spiele mit
// Manifesten, Service Worker und Symbolen. Alles ist eingebettet; die
// Content-Security-Policy erlaubt je Seite genau ihre eingebetteten Skripte
// und Stile (Hashes beim Start berechnet).

import (
	"bytes"
	"embed"
	"encoding/json"
	"html/template"
	"io/fs"
	"path"
	"strings"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/adressmaske"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/erscheinungsbild"
)

//go:embed web/einmaleins.html web/erdkundig.html web/symbole
var webDateien embed.FS

// Platzhalter in den Spieleseiten, beim Start durch die Hauptdomain und
// deren ausgeschriebene Form („beispiel [punkt] de“, SPEC.md 10.5) ersetzt.
const (
	platzhalterDomain         = "__FW_HAUPTDOMAIN__"
	platzhalterAusgeschrieben = "__FW_DOMAIN_AUSGESCHRIEBEN__"
)

// Spiel ist eine der beiden Apps.
type Spiel struct {
	App, Datei, Name, Text string
}

// Spiele in fester Reihenfolge (Übersicht, Manifeste).
var Spiele = []Spiel{
	{AppEinmaleins, "einmaleins.html", "1x1-Trainer", "Das kleine und große Einmaleins spielerisch üben"},
	{AppErdkundig, "erdkundig.html", "Erdkundig", "Bundesländer, Hauptstädte und Länder der Welt lernen"},
}

// Kontaktadresse liefert die Kontaktadresse einer App.
func Kontaktadresse(app, hauptdomain string) string {
	return kontaktLokal(app) + "@" + hauptdomain
}

func kontaktLokal(app string) string {
	if app == AppErdkundig {
		return AliasErdkundig
	}
	return AliasEinmaleins
}

// kontaktHTML zeigt die Kontaktadresse maskiert (SPEC.md 10.5).
func kontaktHTML(app, hauptdomain string) template.HTML {
	return adressmaske.HTML(kontaktLokal(app), hauptdomain)
}

// txt setzt Text und maskierte Adressen zu einem Absatz zusammen.
func txt(teile ...any) template.HTML {
	var b strings.Builder
	for _, t := range teile {
		switch v := t.(type) {
		case template.HTML:
			b.WriteString(string(v))
		case string:
			b.WriteString(template.HTMLEscapeString(v))
		}
	}
	return template.HTML(b.String())
}

var seitenTpl = template.Must(erscheinungsbild.MitRegen(template.New("seite")).Parse(`<!doctype html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex, nofollow">
<title>{{.Titel}} – FamilienWölkchen</title>
<link rel="stylesheet" href="/stil.css">
<link rel="icon" href="/symbole/lernspiele.svg" type="image/svg+xml">
</head>
<body class="start">
{{template "regen"}}<header class="kopf"><a class="marke" href="https://{{.Domain}}/">FamilienWölkchen</a></header>
<main>
<h1>{{.Titel}}</h1>
{{range .Absaetze}}<p>{{.}}</p>
{{end}}{{if .Links}}<ul class="links">
{{range .Links}}<li><a href="{{.Ziel}}"><strong>{{.Name}}</strong><span>{{.Text}}</span></a></li>
{{end}}</ul>{{end}}
{{range .Abschnitte}}<h2>{{.Titel}}</h2>
{{range .Absaetze}}<p>{{.}}</p>
{{end}}{{end}}<footer class="fuss">
<a class="knopf" href="https://{{.Domain}}/impressum/">Impressum</a>
<a class="knopf" href="/datenschutz/">Datenschutz</a>
</footer>
{{if .Unterseite}}<p class="zurueck"><a href="/">Zurück zu den Lernspielen</a></p>{{end}}
</main>
</body>
</html>
`))

type seitenLink struct{ Ziel, Name, Text string }

type abschnitt struct {
	Titel    string
	Absaetze []template.HTML
}

type seitenDaten struct {
	Titel, Domain string
	Unterseite    bool
	Absaetze      []template.HTML
	Links         []seitenLink
	Abschnitte    []abschnitt
}

func datenschutz(domain string) seitenDaten {
	k1, k2 := kontaktHTML(AppEinmaleins, domain), kontaktHTML(AppErdkundig, domain)
	return seitenDaten{Titel: "Datenschutz der Lernspiele", Domain: domain, Unterseite: true,
		Absaetze: []template.HTML{"Diese Seite erklärt, welche Daten der 1x1-Trainer und Erdkundig verarbeiten. Die Lernspiele laufen auf diesem Server; es gibt keine Werbung, keine Tracker und keine Inhalte von fremden Servern."},
		Abschnitte: []abschnitt{
			{"Verantwortlich", []template.HTML{
				txt("Verantwortlich ist, wer diesen Server betreibt; Name und Anschrift stehen im Impressum. Fragen zu den Lernspielen und zu deinem Konto beantwortet die Kontaktadresse ", k1, " für den 1x1-Trainer oder ", k2, " für Erdkundig. Dort bekommst du auch Einladungscodes für ein Konto."),
			}},
			{"Spielen ohne Konto", []template.HTML{
				"Ohne Konto bleibt dein Spielstand nur im Browser deines Geräts. Der Server speichert davon nichts. Löschst du die Websitedaten des Browsers, ist der Spielstand weg; mit „Daten sichern oder laden“ kannst du ihn vorher als Datei auf dem Gerät sichern.",
			}},
			{"Spielen mit Konto", []template.HTML{
				"Ein Konto gibt es nur mit einem Einladungscode. Gespeichert werden der Benutzername, das Passwort nur als nicht umkehrbarer Prüfwert (Argon2id), der Zeitpunkt der Erstellung, je Aufgabe oder Frage, wie oft sie beantwortet wurde, wie oft richtig und ob zuletzt richtig, die Zahl der Antworten je Kalendertag und Spiel sowie Abzeichen und Kronen.",
				"Nicht gespeichert werden echte Namen, E-Mail-Adressen, IP-Adressen und die Zeitpunkte einzelner Antworten. Wähle bitte einen Benutzernamen, der nicht dein echter Name ist. Einladungscodes speichert der Server nur als Prüfwert; ein eingelöster Code wird gelöscht und bleibt nicht mit dem Konto verbunden.",
				"Für die Anmeldung setzt die Seite ein technisch notwendiges Cookie. Die Anmeldung gilt zwölf Stunden ab deiner letzten Aktion und liegt nur im Arbeitsspeicher des Servers.",
			}},
			{"Wer was sieht", []template.HTML{
				"Angemeldete sehen die Bestenliste eines Spiels: Benutzername, Zahl der gelösten Aufgaben, Übungstage, Tage in Folge, Abzeichen und Kronen aller Konten, die in diesem Spiel mindestens einen Übungstag (zehn Antworten an einem Tag) haben. Ohne Anmeldung gibt es keine Bestenliste.",
				"Wer den Server betreut, sieht im Adminbereich die Benutzernamen mit Erstellungsmonat und Zustand sowie Zahlen über alle Konten zusammen, und die erst ab fünf beteiligten Konten. Einzelne Spielstände oder Spielzeiten sieht dort niemand.",
			}},
			{"Technische Daten", []template.HTML{
				"Der Server sieht beim Aufruf die IP-Adresse deines Geräts. Er nutzt sie nur flüchtig im Arbeitsspeicher, um Missbrauch zu begrenzen, und führt keine Zugriffsprotokolle.",
			}},
			{"Löschen", []template.HTML{
				"Im Spiel kannst du dein Konto unter „Konto“ selbst löschen. Es ist dann sofort aus den Bestenlisten verschwunden und wird nach 24 Stunden endgültig gelöscht; meldest du dich vorher wieder an, bleibt es erhalten. Konten, mit denen zwölf Monate lang in keinem der beiden Spiele gespielt wurde, löscht der Server von selbst. Wer den Server betreut, kann Konten auch sofort löschen.",
				"Die Lernspiele sind Teil der verschlüsselten Sicherungen dieses Servers. Gelöschte Konten verschwinden dort, sobald die älteren Sicherungen planmäßig ablaufen.",
			}},
			{"Deine Rechte", []template.HTML{
				"Du kannst Auskunft über deine Daten verlangen, ihre Berichtigung oder Löschung, und dich bei einer Datenschutzaufsichtsbehörde beschweren. Schreib dazu an die Kontaktadresse oder an die Anschrift im Impressum.",
			}},
		}}
}

func uebersicht(domain string) seitenDaten {
	d := seitenDaten{Titel: "Lernspiele", Domain: domain,
		Absaetze: []template.HTML{
			"Üben mit dem 1x1-Trainer und mit Erdkundig. Ohne Konto bleibt dein Spielstand auf deinem Gerät. Mit einem Konto speichert der Server ihn, du kannst auf jedem Gerät weiterspielen und siehst die Bestenliste.",
			txt("Ein Konto bekommst du mit einem Einladungscode; den gibt es bei ", kontaktHTML(AppEinmaleins, domain), " oder ", kontaktHTML(AppErdkundig, domain), "."),
		}}
	for _, sp := range Spiele {
		d.Links = append(d.Links, seitenLink{"/" + sp.Datei, sp.Name, sp.Text})
	}
	return d
}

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

func (sp Spiel) kennung() string { return strings.TrimSuffix(sp.Datei, ".html") }

func (sp Spiel) manifest() ([]byte, error) {
	url := "/" + sp.Datei
	k := sp.kennung()
	sym := func(px, zweck string) manifestSymbol {
		return manifestSymbol{"symbole/" + k + "-" + px + ".png", px + "x" + px, "image/png", zweck}
	}
	m := manifest{ID: url, Name: "FamilienWölkchen · " + sp.Name, ShortName: sp.Name, Description: sp.Text, Lang: "de",
		StartURL: url, Scope: url, Display: "standalone", BackgroundColor: "#0f0820", ThemeColor: "#2a0f45",
		Icons: []manifestSymbol{sym("192", "any"), sym("512", "any"), sym("512", "maskable")}}
	b, err := json.MarshalIndent(m, "", "  ")
	return append(b, '\n'), err
}

// swQuelle hält die Spiele ohne Netz nutzbar (ohne Konto): erst Netz, ohne
// Netz der zuletzt geladene Stand. Die Schnittstelle /api/ geht nie durch
// den Zwischenspeicher.
const swQuelle = `/* FamilienWölkchen: Lernspiele ohne Netz nutzbar (SPEC.md 10.5). */
'use strict';
const ABLAGE = 'fw-lernen-1';

function eigen(url) {
  const u = new URL(url);
  return u.origin === self.location.origin && !u.pathname.startsWith('/api/');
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

const (
	cacheSeite  = "no-cache"
	cacheSymbol = "public, max-age=86400"
	// cspSeite gilt für Übersicht und Datenschutz (ohne Skript).
	cspSeite = "default-src 'none'; style-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"
)

// SpielSeite liefert die ausgelieferte Fassung einer Spieleseite (Tests).
func SpielSeite(datei, hauptdomain string) ([]byte, error) {
	b, err := webDateien.ReadFile("web/" + datei)
	if err != nil {
		return nil, err
	}
	b = bytes.ReplaceAll(b, []byte(platzhalterAusgeschrieben), []byte(adressmaske.DomainAusgeschrieben(hauptdomain)))
	return bytes.ReplaceAll(b, []byte(platzhalterDomain), []byte(hauptdomain)), nil
}

func seitenBauen(domain string) (map[string]seite, error) {
	out := map[string]seite{}
	html := func(d seitenDaten) (seite, error) {
		var b bytes.Buffer
		err := seitenTpl.Execute(&b, d)
		return seite{typ: "text/html; charset=utf-8", csp: cspSeite, inhalt: b.Bytes(), cache: cacheSeite}, err
	}
	var err error
	if out["/"], err = html(uebersicht(domain)); err != nil {
		return nil, err
	}
	if out["/datenschutz/"], err = html(datenschutz(domain)); err != nil {
		return nil, err
	}
	for _, sp := range Spiele {
		b, err := SpielSeite(sp.Datei, domain)
		if err != nil {
			return nil, err
		}
		out["/"+sp.Datei] = seite{typ: "text/html; charset=utf-8", csp: cspFuer(b), inhalt: b, cache: cacheSeite}
		m, err := sp.manifest()
		if err != nil {
			return nil, err
		}
		out["/"+sp.kennung()+".webmanifest"] = seite{typ: "application/manifest+json", inhalt: m, cache: cacheSeite}
	}
	out["/sw.js"] = seite{typ: "text/javascript; charset=utf-8", inhalt: []byte(swQuelle), cache: cacheSeite}
	out["/robots.txt"] = seite{typ: "text/plain; charset=utf-8", inhalt: []byte("User-agent: *\nDisallow: /\n"), cache: cacheSeite}
	err = fs.WalkDir(webDateien, "web/symbole", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := webDateien.ReadFile(p)
		if err != nil {
			return err
		}
		typ := "image/png"
		if path.Ext(p) == ".svg" {
			typ = "image/svg+xml"
		}
		out["/symbole/"+path.Base(p)] = seite{typ: typ, inhalt: b, cache: cacheSymbol}
		return nil
	})
	return out, err
}
