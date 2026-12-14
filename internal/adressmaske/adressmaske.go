// Package adressmaske zeigt Kontaktadressen auf öffentlichen Seiten so, dass
// Menschen sie lesen, Adresssammler sie aber nicht als Mailadresse finden
// (SPEC.md 10.1, 10.5). Im Seitentext steht die Adresse nie zusammenhängend
// und ohne @: Erst das Stylesheet setzt sie sichtbar zusammen (Domain vor dem
// lokalen Teil im Quelltext, umgekehrte Anzeige, @ als erzeugter Inhalt).
// Daneben steht klein die ausgeschriebene Form „name [at] domain [punkt] de“
// zum Abtippen; sie ist auch das, was Screenreader und Seiten ohne
// Stylesheet zeigen. Es gibt kein Skript und keinen mailto-Link.
package adressmaske

import (
	"html"
	"html/template"
	"regexp"
	"strings"
)

// CSS sind die nötigen Regeln; sie stehen in jedem Stylesheet öffentlicher
// Seiten (Startseite, Impressum, Lernspiele).
const CSS = `.fw-adr{display:inline-flex;flex-direction:row-reverse;white-space:nowrap}
.fw-adr-d::before{content:"@"}
.fw-adr-aus{font-size:.85em;font-weight:normal;white-space:nowrap;opacity:.85}
`

// Ausgeschrieben liefert „lokal [at] teil [punkt] teil“.
func Ausgeschrieben(lokal, domain string) string {
	return lokal + " [at] " + DomainAusgeschrieben(domain)
}

// DomainAusgeschrieben ersetzt die Punkte einer Domain durch „ [punkt] “.
func DomainAusgeschrieben(domain string) string {
	return strings.ReplaceAll(domain, ".", " [punkt] ")
}

// HTML liefert die maskierte Adresse: sichtbar zusammengesetzt (für
// Screenreader verborgen) und dahinter die ausgeschriebene Form.
func HTML(lokal, domain string) template.HTML {
	e := html.EscapeString
	return template.HTML(`<span class="fw-adr" aria-hidden="true"><span class="fw-adr-d">` + e(domain) +
		`</span><span class="fw-adr-l">` + e(lokal) + `</span></span> <span class="fw-adr-aus">(` +
		e(Ausgeschrieben(lokal, domain)) + `)</span>`)
}

// muster erkennt Mailadressen in freiem Text (Impressum). Es reicht eine
// übliche Form; was es nicht erkennt, bleibt unverändert lesbarer Text.
var muster = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9\-]+(?:\.[A-Za-z0-9\-]+)*\.[A-Za-z]{2,}`)

// Text setzt freien Text als HTML: alles maskiert (escaped), erkannte
// Mailadressen nach HTML.
func Text(s string) template.HTML {
	var b strings.Builder
	rest := 0
	for _, t := range muster.FindAllStringIndex(s, -1) {
		b.WriteString(html.EscapeString(s[rest:t[0]]))
		adr := s[t[0]:t[1]]
		at := strings.LastIndexByte(adr, '@')
		b.WriteString(string(HTML(adr[:at], adr[at+1:])))
		rest = t[1]
	}
	b.WriteString(html.EscapeString(s[rest:]))
	return template.HTML(b.String())
}
