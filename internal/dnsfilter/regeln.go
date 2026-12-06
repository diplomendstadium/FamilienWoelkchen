// Package dnsfilter ist der DNS-Filter der VPN-Geräte (SPEC.md 13): Sperrlisten
// in einer kompakten unveränderlichen Tabelle, Weiterleitung über DoH mit fester
// Rangfolge und Cache (dnsproxy), Summenzähler ohne Querylog.
//
// Das Programm, das dieses Paket einkompiliert, steht wegen urlfilter
// (GPL-3.0) unter GPL-3.0 (DEPENDENCIES.md).
package dnsfilter

import (
	"bufio"
	"bytes"
	"errors"
	"net/netip"
	"regexp"
	"sort"
	"strings"

	"github.com/AdguardTeam/urlfilter/rules"
)

// Regelsatz ist eine normalisierte, deduplizierte Liste.
type Regelsatz struct {
	// Sub sperrt den Namen und alle Subdomains (||name^).
	Sub []string
	// Exakt sperrt genau den Namen (Hosts-Format, |name^).
	Exakt []string
	// Ausnahme hebt Sperren für den Namen und seine Subdomains auf (@@||name^).
	Ausnahme []string
	// Zeilen ohne Kommentare, gültige Regeln und verworfene Zeilen.
	Zeilen, Gueltig, Verworfen int
}

// Anzahl ist die Zahl wirksamer Einträge.
func (r *Regelsatz) Anzahl() int { return len(r.Sub) + len(r.Exakt) + len(r.Ausnahme) }

// lokaleNamen werden nie als Sperre übernommen (Hosts-Dateien enthalten etwa
// „127.0.0.1 localhost“; SPEC.md 13.1).
var lokaleNamen = map[string]bool{
	"localhost": true, "localhost.localdomain": true, "local": true, "broadcasthost": true,
	"ip6-localhost": true, "ip6-loopback": true, "ip6-localnet": true, "ip6-mcastprefix": true,
	"ip6-allnodes": true, "ip6-allrouters": true, "ip6-allhosts": true, "0.0.0.0": true,
}

var namensMuster = regexp.MustCompile(`^[a-z0-9_]([a-z0-9_-]{0,61}[a-z0-9_])?(\.[a-z0-9_]([a-z0-9_-]{0,61}[a-z0-9_])?)+$`)

// GueltigerName prüft einen normalisierten DNS-Namen für eine Sperre.
func GueltigerName(n string) bool {
	return len(n) <= 253 && namensMuster.MatchString(n) && !lokaleNamen[n] &&
		!strings.HasSuffix(n, ".localhost") && !strings.HasSuffix(n, ".local") && !strings.HasSuffix(n, ".arpa")
}

// gueltigerNameBytes prüft wie GueltigerName, ohne den Namen zu kopieren.
func gueltigerNameBytes(n []byte) bool {
	return len(n) <= 253 && namensMuster.Match(n) && !lokaleNamen[string(n)] &&
		!bytes.HasSuffix(n, []byte(".localhost")) && !bytes.HasSuffix(n, []byte(".local")) && !bytes.HasSuffix(n, []byte(".arpa"))
}

// Sperradressen sind die Ziele, mit denen Hosts-Listen sperren; andere
// Adressen wären Umleitungen und werden nicht übernommen.
func sperradresse(a netip.Addr) bool { return a.IsUnspecified() || a.IsLoopback() }

// MaxZeile ist die längste berücksichtigte Zeile.
const MaxZeile = 4096

// ErrKeinText meldet Binärdaten statt einer Textliste.
var ErrKeinText = errors.New("keine Textliste")

// Normalisieren liest eine Liste im Hosts-, Domain- oder Adblock-Format.
// urlfilter prüft jede Regel; übernommen werden nur Sperren und Ausnahmen
// ganzer Namen ohne Einschränkungen. Alles andere (kosmetische Regeln,
// Muster, Umleitungen, Regeln mit Optionen) wird verworfen und gezählt.
func Normalisieren(daten []byte) (*Regelsatz, error) {
	if bytes.IndexByte(daten, 0) >= 0 {
		return nil, ErrKeinText
	}
	sub, exakt, aus := map[string]bool{}, map[string]bool{}, map[string]bool{}
	r := &Regelsatz{}
	sc := bufio.NewScanner(bytes.NewReader(daten))
	sc.Buffer(make([]byte, 64<<10), MaxZeile)
	for sc.Scan() {
		z := strings.TrimSpace(sc.Text())
		if z == "" || z[0] == '#' || z[0] == '!' || strings.HasPrefix(z, "[Adblock") {
			continue
		}
		r.Zeilen++
		if len(z) > MaxZeile {
			r.Verworfen++
			continue
		}
		regel, err := rules.NewRule(z, 1)
		if err != nil || regel == nil {
			r.Verworfen++
			continue
		}
		ok := false
		switch x := regel.(type) {
		case *rules.HostRule:
			if sperradresse(x.IP) {
				for _, h := range x.Hostnames {
					h = strings.ToLower(strings.TrimSuffix(h, "."))
					if GueltigerName(h) {
						exakt[h], ok = true, true
					}
				}
			}
		case *rules.NetworkRule:
			ok = netzregel(x, sub, exakt, aus)
		}
		if ok {
			r.Gueltig++
		} else {
			r.Verworfen++
		}
	}
	if err := sc.Err(); err != nil {
		if errors.Is(err, bufio.ErrTooLong) {
			return nil, ErrKeinText
		}
		return nil, err
	}
	r.Sub, r.Exakt, r.Ausnahme = dedupliziere(sub, exakt, aus)
	return r, nil
}

// netzregel übernimmt „||name^“, „|name^“ und „@@||name^“, optional mit
// $important; jede andere Option oder ein Muster wird verworfen.
func netzregel(x *rules.NetworkRule, sub, exakt, aus map[string]bool) bool {
	if !x.IsHostLevelNetworkRule() || x.IsRegexRule() || x.DNSRewrite != nil {
		return false
	}
	t := strings.ToLower(x.Text())
	if i := strings.IndexByte(t, '$'); i >= 0 {
		if t[i+1:] != "important" {
			return false
		}
		t = t[:i]
	}
	ausnahme := strings.HasPrefix(t, "@@")
	t = strings.TrimPrefix(t, "@@")
	var ziel map[string]bool
	switch {
	case strings.HasPrefix(t, "||") && strings.HasSuffix(t, "^"):
		t, ziel = t[2:len(t)-1], sub
	case strings.HasPrefix(t, "|") && strings.HasSuffix(t, "^") && !ausnahme:
		t, ziel = t[1:len(t)-1], exakt
	default:
		return false
	}
	if ausnahme {
		if ziel != nil && GueltigerName(t) && !strings.ContainsAny(t, "*") {
			aus[t] = true
			return true
		}
		return false
	}
	if !GueltigerName(t) {
		return false
	}
	ziel[t] = true
	return true
}

// abgedeckt meldet, ob ein Elternname (ab Stufe ab) eine Subdomain-Sperre hat.
func abgedeckt(n string, sub map[string]bool, ab int) bool {
	teile := strings.Split(n, ".")
	for i := ab; i < len(teile)-1; i++ {
		if sub[strings.Join(teile[i:], ".")] {
			return true
		}
	}
	return false
}

func dedupliziere(sub, exakt, aus map[string]bool) (s, e, a []string) {
	for n := range sub {
		if !abgedeckt(n, sub, 1) {
			s = append(s, n)
		}
	}
	for n := range exakt {
		if !abgedeckt(n, sub, 0) {
			e = append(e, n)
		}
	}
	for n := range aus {
		a = append(a, n)
	}
	sort.Strings(s)
	sort.Strings(e)
	sort.Strings(a)
	return s, e, a
}

// Text serialisiert den Regelsatz im eigenen normalisierten Format (eine
// Regel je Zeile: „||name^“, „|name^“, „@@||name^“).
func (r *Regelsatz) Text() []byte {
	var b bytes.Buffer
	for _, n := range r.Sub {
		b.WriteString("||" + n + "^\n")
	}
	for _, n := range r.Exakt {
		b.WriteString("|" + n + "^\n")
	}
	for _, n := range r.Ausnahme {
		b.WriteString("@@||" + n + "^\n")
	}
	return b.Bytes()
}

// LiesText liest das normalisierte Format streng zurück.
func LiesText(daten []byte) (*Regelsatz, error) {
	r := &Regelsatz{}
	for _, z := range strings.Split(strings.TrimSuffix(string(daten), "\n"), "\n") {
		switch {
		case z == "":
			continue
		case strings.HasPrefix(z, "@@||") && strings.HasSuffix(z, "^") && GueltigerName(z[4:len(z)-1]):
			r.Ausnahme = append(r.Ausnahme, z[4:len(z)-1])
		case strings.HasPrefix(z, "||") && strings.HasSuffix(z, "^") && GueltigerName(z[2:len(z)-1]):
			r.Sub = append(r.Sub, z[2:len(z)-1])
		case strings.HasPrefix(z, "|") && strings.HasSuffix(z, "^") && GueltigerName(z[1:len(z)-1]):
			r.Exakt = append(r.Exakt, z[1:len(z)-1])
		default:
			return nil, errors.New("gespeicherte Liste beschädigt")
		}
	}
	r.Gueltig = r.Anzahl()
	return r, nil
}
