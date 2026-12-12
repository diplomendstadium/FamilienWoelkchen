// Package abkuerzung sind die Domain-Abkürzungen (SPEC.md 6.2): eine weitere
// Domain des Betreibers leitet per HTTPS auf eine Seite dieses Servers weiter,
// etwa abd.de auf den 1x1-Trainer oder beispiel.de auf ein bestimmtes Pad.
// Ziele der Lernspiele (lernen:…) gelten nur, solange die Lernspiele aktiv
// sind; das prüft der Jobausführer.
// Die Verwaltung speichert die Liste über den Broker in der Betriebsdatenbank
// (Schluessel); der Jobausführer prüft die DNS-Einträge über den lokalen
// Resolver, legt das Ergebnis getrennt ab (SchluesselPruefung), schreibt die
// Caddy-Datei nur mit passenden Einträgen und lädt Caddy neu. Caddy holt das
// Zertifikat danach über TLS-ALPN-01 wie für die eigenen Namen.
package abkuerzung

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"

	"golang.org/x/net/idna"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/lernen"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sonstiges"
)

const (
	// Dir enthält die vom Jobausführer geschriebene Caddy-Datei.
	Dir = "/etc/caddy/familienwoelkchen-abkuerzungen"
	// Datei importiert das Caddyfile.
	Datei = Dir + "/abkuerzungen.caddy"
	// Schluessel ist die Liste in der Betriebsdatenbank (Verwaltung, Broker).
	Schluessel = "abkuerzungen"
	// SchluesselPruefung ist das Prüfergebnis (nur Jobausführer).
	SchluesselPruefung = "abkuerzungen.pruefung"
	// Max begrenzt die Liste (mehr Abkürzungen braucht kein Haushalt).
	Max = 20
	// Leer ist die Caddy-Datei ohne Abkürzungen.
	Leer = "# FamilienWölkchen: keine Domain-Abkürzungen. Vom Jobausführer geschrieben.\n"
)

// Zustände eines Eintrags.
const (
	Neu     = "neu"   // noch nicht (mit diesen Namen) geprüft
	Aktiv   = "aktiv" // DNS passt, Weiterleitung eingerichtet
	DNS     = "dns"   // DNS zeigt (noch) nicht auf diesen Server
	ZielWeg = "ziel"  // Ziel gibt es nicht mehr (etwa Etherpad abgewählt)
)

// Eintrag ist eine Domain-Abkürzung.
type Eintrag struct {
	Domain string `json:"domain"`
	WWW    bool   `json:"www"`
	Ziel   string `json:"ziel"` // start, sonstiges, werkzeug:KENNUNG, lernen, lernen:APP, pad:NAME
}

// Pruefung ist das Ergebnis der letzten DNS-Prüfung einer Domain.
type Pruefung struct {
	Zustand  string `json:"zustand"`
	WWW      bool   `json:"www"` // mit www geprüft
	Geprueft int64  `json:"geprueft"`
	// Befund nennt je Name, was am DNS nicht passt (nur Namen und
	// Adressen aus öffentlichem DNS, keine Nutzerdaten).
	Befund []string `json:"befund,omitempty"`
}

// ZustandVon ist der Zustand eines Eintrags nach der gespeicherten Prüfung;
// eine Prüfung ohne den jetzt gewählten www-Namen zählt nicht.
func ZustandVon(e Eintrag, p map[string]Pruefung) Pruefung {
	x, ok := p[e.Domain]
	if !ok || x.WWW != e.WWW {
		return Pruefung{Zustand: Neu, WWW: e.WWW}
	}
	return x
}

// Hosts sind die Namen des Eintrags.
func (e Eintrag) Hosts() []string {
	if e.WWW {
		return []string{e.Domain, "www." + e.Domain}
	}
	return []string{e.Domain}
}

var labelRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
var tldRe = regexp.MustCompile(`^([a-z]{2,63}|xn--[a-z0-9-]{1,59})$`)
var padRe = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9_.-]{0,49}$`)

// NormDomain prüft einen eingegebenen Domainnamen und liefert ihn in
// Kleinbuchstaben und ASCII-Form (Umlautdomains als xn--…).
func NormDomain(s string) (string, error) {
	s = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), ".")
	s = strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
	if s == "" || len(s) > 253 {
		return "", errors.New("Bitte einen Domainnamen wie abd.de eingeben.")
	}
	a, err := idna.Lookup.ToASCII(s)
	if err != nil {
		return "", errors.New("Der Domainname enthält unzulässige Zeichen.")
	}
	if _, err := netip.ParseAddr(a); err == nil {
		return "", errors.New("Bitte einen Domainnamen eingeben, keine IP-Adresse.")
	}
	ls := strings.Split(a, ".")
	if len(ls) < 2 || len(a) > 253 {
		return "", errors.New("Bitte einen vollständigen Domainnamen wie abd.de eingeben.")
	}
	for _, l := range ls {
		if !labelRe.MatchString(l) {
			return "", errors.New("Der Domainname enthält unzulässige Zeichen.")
		}
	}
	if !tldRe.MatchString(ls[len(ls)-1]) {
		return "", errors.New("Die Endung des Domainnamens ist ungültig.")
	}
	return a, nil
}

// Konflikt meldet, ob ein Name schon zum Server gehört (Hauptdomain mit allen
// Unternamen) oder in der Liste vorkommt.
func Konflikt(liste []Eintrag, neu Eintrag, haupt string) error {
	for _, h := range neu.Hosts() {
		if haupt != "" && (h == haupt || strings.HasSuffix(h, "."+haupt)) {
			return fmt.Errorf("%s gehört schon zu diesem Server.", h)
		}
		for _, e := range liste {
			if slices.Contains(e.Hosts(), h) {
				return fmt.Errorf("%s ist schon als Domain-Abkürzung eingetragen.", h)
			}
		}
	}
	return nil
}

// Ziel ist ein wählbares Ziel für die Verwaltung.
type Ziel struct{ Wert, Name string }

// Ziele liefert die festen Ziele (Startseite, Sonstiges, Werkzeuge, Lernspiele).
func Ziele() []Ziel {
	z := []Ziel{{"start", "Startseite"}, {"sonstiges", "Seite „Sonstiges“"}}
	for _, w := range sonstiges.Liste {
		z = append(z, Ziel{"werkzeug:" + w.Kennung, "Werkzeug " + w.Name})
	}
	z = append(z, Ziel{"lernen", "Lernspiele (Übersicht)"})
	for _, a := range lernen.Apps {
		z = append(z, Ziel{"lernen:" + a, "Lernspiel " + lernen.AppName(a)})
	}
	return z
}

// IstLernziel: Das Ziel liegt unter lernen.HAUPTDOMAIN.
func IstLernziel(z string) bool {
	return z == "lernen" || strings.HasPrefix(z, "lernen:")
}

// altesZiel bildet Ziele früherer Fassungen ab: Bis v1.7 lagen die
// Lernspiele unter den Werkzeugen (SPEC.md 10.5).
var altesZiel = map[string]string{
	"werkzeug:" + lernen.AppEinmaleins: "lernen:" + lernen.AppEinmaleins,
	"werkzeug:" + lernen.AppErdkundig:  "lernen:" + lernen.AppErdkundig,
}

// PruefeZiel verlangt ein festes Ziel oder ein Pad mit gültigem Namen (nur
// mit gewähltem Etherpad).
func PruefeZiel(z string, etherpad bool) error {
	if name, ok := strings.CutPrefix(z, "pad:"); ok {
		if !etherpad {
			return errors.New("Etherpad ist nicht gewählt; ein Pad kann kein Ziel sein.")
		}
		if !padRe.MatchString(name) {
			return errors.New("Der Padname darf aus höchstens 50 Buchstaben, Ziffern, Punkt, Binde- und Unterstrich bestehen.")
		}
		return nil
	}
	for _, x := range Ziele() {
		if x.Wert == z {
			return nil
		}
	}
	return errors.New("Bitte ein Ziel auswählen.")
}

// ZielText beschreibt ein Ziel für die Anzeige.
func ZielText(z string) string {
	if name, ok := strings.CutPrefix(z, "pad:"); ok {
		return "Pad „" + name + "“"
	}
	for _, x := range Ziele() {
		if x.Wert == z {
			return x.Name
		}
	}
	return z
}

// ZielURL ist die Adresse, auf die die Abkürzung weiterleitet.
func ZielURL(z, haupt string) string {
	if name, ok := strings.CutPrefix(z, "pad:"); ok {
		return "https://pad." + haupt + "/p/" + url.PathEscape(name)
	}
	switch z {
	case "start":
		return "https://" + haupt + "/"
	case "sonstiges":
		return "https://" + haupt + "/sonstiges/"
	case "lernen":
		return "https://" + lernen.Unterdomain + "." + haupt + "/"
	}
	if a, ok := strings.CutPrefix(z, "lernen:"); ok {
		if lernen.AppName(a) != "" {
			return "https://" + lernen.Unterdomain + "." + haupt + "/" + a + ".html"
		}
		return "https://" + haupt + "/"
	}
	k := strings.TrimPrefix(z, "werkzeug:")
	for _, w := range sonstiges.Liste {
		if w.Kennung == k {
			return "https://" + haupt + sonstiges.Pfad + w.Datei
		}
	}
	return "https://" + haupt + "/"
}

// Laden liest die gespeicherte Liste; Unlesbares ergibt eine leere Liste.
// Ziele früherer Fassungen werden dabei umgeschrieben.
func Laden(s string) []Eintrag {
	var l []Eintrag
	if s == "" || json.Unmarshal([]byte(s), &l) != nil {
		return nil
	}
	for i := range l {
		if neu, ok := altesZiel[l[i].Ziel]; ok {
			l[i].Ziel = neu
		}
	}
	return l
}

// Text ist die gespeicherte Form der Liste (nach Domain sortiert).
func Text(l []Eintrag) string {
	if l == nil {
		l = []Eintrag{}
	}
	sort.SliceStable(l, func(i, j int) bool { return l[i].Domain < l[j].Domain })
	b, _ := json.Marshal(l)
	return string(b)
}

// Pruefen prüft eine gespeicherte oder wiederhergestellte Liste vollständig.
func Pruefen(l []Eintrag) error {
	if len(l) > Max {
		return fmt.Errorf("höchstens %d Domain-Abkürzungen", Max)
	}
	var rest []Eintrag
	for _, e := range l {
		if d, err := NormDomain(e.Domain); err != nil || d != e.Domain {
			return fmt.Errorf("Domain %q ungültig", e.Domain)
		}
		if err := PruefeZiel(e.Ziel, true); err != nil {
			return fmt.Errorf("Ziel von %s ungültig", e.Domain)
		}
		if err := Konflikt(rest, e, ""); err != nil {
			return err
		}
		rest = append(rest, e)
	}
	return nil
}

// LadePruefung liest das gespeicherte Prüfergebnis.
func LadePruefung(s string) map[string]Pruefung {
	m := map[string]Pruefung{}
	if s != "" {
		json.Unmarshal([]byte(s), &m)
	}
	return m
}

// PruefungText ist die gespeicherte Form des Prüfergebnisses.
func PruefungText(m map[string]Pruefung) string {
	b, _ := json.Marshal(m)
	return string(b)
}

// CaddyText ist die Caddy-Datei mit allen aktiven Einträgen. Weitergeleitet
// wird vorübergehend (302), damit eine Änderung sofort gilt; ohne HSTS, damit
// die Domain später auch anders genutzt werden kann.
func CaddyText(l []Eintrag, p map[string]Pruefung, haupt string, etherpad bool) string {
	var b strings.Builder
	n := 0
	for _, e := range l {
		if ZustandVon(e, p).Zustand != Aktiv || PruefeZiel(e.Ziel, etherpad) != nil {
			continue
		}
		if d, err := NormDomain(e.Domain); err != nil || d != e.Domain || Konflikt(nil, e, haupt) != nil {
			continue
		}
		if n == 0 {
			b.WriteString("# FamilienWölkchen: Domain-Abkürzungen (SPEC.md 6.2). Vom Jobausführer geschrieben.\n")
		}
		n++
		hosts := e.Hosts()
		for i := range hosts {
			hosts[i] = "https://" + hosts[i]
		}
		fmt.Fprintf(&b, "\n%s {\n\theader {\n\t\t-Server\n\t\tReferrer-Policy \"no-referrer\"\n\t\tX-Robots-Tag \"noindex\"\n\t}\n\tredir %q 302\n}\n",
			strings.Join(hosts, ", "), ZielURL(e.Ziel, haupt))
	}
	if n == 0 {
		return Leer
	}
	return b.String()
}

// Aufloeser ist die Namensauflösung (im Test ersetzbar).
type Aufloeser interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// LokalerResolver fragt den lokalen validierenden Resolver.
func LokalerResolver(addr string) *net.Resolver {
	return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, addr)
	}}
}

// DNSPruefen verlangt für jeden Namen A-Einträge nur mit der IPv4-Adresse
// des Servers. AAAA-Einträge müssen fehlen, wenn der Server kein IPv6
// nutzt, und sonst (falls vorhanden) genau seine IPv6-Adresse nennen.
func DNSPruefen(ctx context.Context, r Aufloeser, e Eintrag, v4, v6 string) []string {
	var befund []string
	for _, h := range e.Hosts() {
		a, _ := r.LookupNetIP(ctx, "ip4", h)
		aaaa, _ := r.LookupNetIP(ctx, "ip6", h)
		var f4, f6 []string
		for _, x := range a {
			if x.Unmap().String() != v4 {
				f4 = append(f4, x.Unmap().String())
			}
		}
		for _, x := range aaaa {
			if v6 == "" || x.String() != v6 {
				f6 = append(f6, x.String())
			}
		}
		switch {
		case len(a) == 0:
			befund = append(befund, h+": kein A-Eintrag (erwartet "+v4+")")
		case len(f4) > 0:
			befund = append(befund, h+": A-Eintrag zeigt auf "+strings.Join(f4, ", ")+" statt "+v4)
		}
		if len(f6) > 0 {
			if v6 == "" {
				befund = append(befund, h+": AAAA-Eintrag "+strings.Join(f6, ", ")+" bitte löschen (der Server nutzt kein IPv6)")
			} else {
				befund = append(befund, h+": AAAA-Eintrag zeigt auf "+strings.Join(f6, ", ")+" statt "+v6)
			}
		}
	}
	return befund
}
