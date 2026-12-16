// Package u2 sind die Debian- und Fremdupdates (SPEC.md 18.3) innerhalb des
// signierten Komponentenrahmens. Authentifiziert wird durch APT selbst
// (Signaturkette der Release-Dateien); FamilienWölkchen prüft zusätzlich
// vor jeder Installation die konfigurierten Paketquellen und die aufgelöste
// Pakettransaktion: keine Quelle außerhalb des Rahmens, keine Entfernung von
// Paketen, keine Hauptversion außerhalb des Rahmens. Sonst wird
// zurückgestellt und gemeldet; einen ungeprüften Ausweichweg gibt es nicht.
package u2

import (
	"bufio"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/componentframe"
)

// Frist ist die Zeit ohne erfolgreichen Debian-Updatelauf, nach der
// Überwachung und Selbsttest ein Problem melden (SPEC.md 18.3).
const Frist = 72 * time.Hour

// Quelle ist eine in APT konfigurierte Paketquelle (aus „apt-cache policy“).
type Quelle struct {
	URI      string
	Origin   string // o=
	Label    string // l=
	Codename string // n=
	Site     string // „origin“-Zeile (Hostname)
}

// ParsePolicy liest die Quellen aus der Ausgabe von „apt-cache policy“ ohne Paket.
func ParsePolicy(out string) []Quelle {
	var qs []Quelle
	var cur *Quelle
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		l := sc.Text()
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, "Pinned packages:"):
			return qs
		case strings.HasPrefix(t, "release "):
			if cur == nil {
				continue
			}
			for _, kv := range strings.Split(strings.TrimPrefix(t, "release "), ",") {
				k, v, _ := strings.Cut(kv, "=")
				switch k {
				case "o":
					cur.Origin = v
				case "l":
					cur.Label = v
				case "n":
					cur.Codename = v
				}
			}
		case strings.HasPrefix(t, "origin "):
			if cur != nil {
				cur.Site = strings.TrimPrefix(t, "origin ")
			}
		default:
			f := strings.Fields(t)
			if len(f) >= 2 && prioRe.MatchString(f[0]) {
				if f[1] == "/var/lib/dpkg/status" {
					cur = nil
					continue
				}
				qs = append(qs, Quelle{URI: f[1]})
				cur = &qs[len(qs)-1]
			}
		}
	}
	return qs
}

// Paket ist ein Schritt der simulierten Transaktion.
type Paket struct {
	Name, Alt, Neu, Herkunft string
	Entfernen                bool
}

var prioRe = regexp.MustCompile(`^-?[0-9]+$`)
var instRe = regexp.MustCompile(`^Inst (\S+) (?:\[(\S+)\] )?\((\S+) ([^\[]*)\[[^\]]*\]\)`)
var remvRe = regexp.MustCompile(`^Remv (\S+)`)

// ParseSimulation liest „apt-get -s dist-upgrade“.
func ParseSimulation(out string) []Paket {
	var ps []Paket
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		l := sc.Text()
		if m := instRe.FindStringSubmatch(l); m != nil {
			ps = append(ps, Paket{Name: m[1], Alt: m[2], Neu: m[3], Herkunft: strings.TrimSpace(m[4])})
		} else if m := remvRe.FindStringSubmatch(l); m != nil {
			ps = append(ps, Paket{Name: m[1], Entfernen: true})
		}
	}
	return ps
}

// Komponentenpakete ordnet Pakete den Komponenten des Rahmens zu (für die
// Hauptversionsprüfung).
var Komponentenpakete = map[string][]string{
	"caddy": {"caddy"}, "unbound": {"unbound"}, "chrony": {"chrony"}, "tor": {"tor"}, "postfix": {"postfix"},
	"dovecot": {"dovecot-core", "dovecot-imapd", "dovecot-lmtpd"}, "mariadb": {"mariadb-server"}, "valkey": {"valkey-server"},
	"nodejs": {"nodejs"}, "prosody": {"prosody"},
}

// Hauptversion liefert die Hauptversion einer Debian-Paketversion (ohne Epoche).
func Hauptversion(v string) string {
	if _, rest, ok := strings.Cut(v, ":"); ok {
		v = rest
	}
	i := 0
	for i < len(v) && v[i] >= '0' && v[i] <= '9' {
		i++
	}
	return v[:i]
}

// Befund ist ein Grund, die Transaktion zurückzustellen.
type Befund struct {
	Grund  string // quelle, entfernung, hauptversion
	Detail string // Paket- oder Quellname (eigene Konfiguration, keine Nutzerdaten)
}

// QuellenPruefen verlangt, dass jede Quelle im Rahmen liegt: Debian mit den
// erlaubten Codenamen oder eine Rahmenquelle mit passendem Host und Suite.
func QuellenPruefen(qs []Quelle, f componentframe.Frame) []Befund {
	var bs []Befund
	for _, q := range qs {
		if q.Origin == "Debian" && (q.Label == "Debian" || q.Label == "Debian-Security") && slices.Contains(f.Debian.Suites, q.Codename) {
			continue
		}
		ok := false
		for _, s := range f.APTSources {
			u, err := url.Parse(s.URI)
			if err == nil && q.Site == u.Host && slices.Contains(s.Suites, q.Codename) && strings.HasPrefix(q.URI, strings.TrimSuffix(s.URI, "/")) {
				ok = true
			}
		}
		if !ok {
			bs = append(bs, Befund{"quelle", q.URI + " " + q.Codename})
		}
	}
	return bs
}

// TransaktionPruefen prüft die simulierte Transaktion gegen den Rahmen.
func TransaktionPruefen(ps []Paket, f componentframe.Frame) []Befund {
	erlaubt := map[string][]string{}
	for _, c := range f.Components {
		for _, p := range Komponentenpakete[c.Name] {
			erlaubt[p] = c.AllowedMajorVersions
		}
	}
	var bs []Befund
	for _, p := range ps {
		if p.Entfernen {
			bs = append(bs, Befund{"entfernung", p.Name})
			continue
		}
		if majors, ok := erlaubt[p.Name]; ok && !slices.Contains(majors, Hauptversion(p.Neu)) {
			bs = append(bs, Befund{"hauptversion", p.Name + " " + p.Neu})
		}
		if !herkunftErlaubt(p.Herkunft, f) {
			bs = append(bs, Befund{"quelle", p.Name + " " + p.Herkunft})
		}
	}
	return bs
}

// herkunftErlaubt prüft die Herkunftsangabe einer Inst-Zeile, etwa
// „Debian-Security:13/stable-security“ oder „cloudsmith/caddy/stable:any-version/any-version“.
func herkunftErlaubt(h string, f componentframe.Frame) bool {
	if h == "" {
		return false
	}
	for _, teil := range strings.Split(h, ",") {
		teil = strings.TrimSpace(teil)
		label, _, _ := strings.Cut(teil, ":")
		switch label {
		case "Debian", "Debian-Security":
			return true
		}
		for _, s := range f.APTSources {
			for _, suite := range s.HerkunftsArchive() {
				// Mit Label und Version „Label:Version/Archiv“, ohne beide
				// nur das Archiv (Prosody: „stable“).
				if strings.HasSuffix(teil, "/"+suite) || (len(s.Archives) > 0 && teil == suite) {
					return true
				}
			}
		}
	}
	return false
}
