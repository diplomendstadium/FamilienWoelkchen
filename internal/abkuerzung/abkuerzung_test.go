package abkuerzung

import (
	"context"
	"net/netip"
	"strings"
	"testing"
)

func TestNormDomain(t *testing.T) {
	for ein, will := range map[string]string{
		"ABD.de":            "abd.de",
		" abd.de. ":         "abd.de",
		"https://abd.de":    "abd.de",
		"bücher.example":    "xn--bcher-kva.example",
		"a-b.c.example.org": "a-b.c.example.org",
	} {
		if g, err := NormDomain(ein); err != nil || g != will {
			t.Errorf("%q: %q %v", ein, g, err)
		}
	}
	for _, f := range []string{"", "abd", "198.51.100.1", "-a.de", "a_b.de", "abd.de/x", "abd.d3", "a..de", "*.abd.de", "abd.de:443", strings.Repeat("a", 64) + ".de"} {
		if g, err := NormDomain(f); err == nil {
			t.Errorf("%q angenommen: %q", f, g)
		}
	}
}

func TestKonflikt(t *testing.T) {
	l := []Eintrag{{Domain: "abd.de", WWW: true, Ziel: "start"}}
	for _, f := range []Eintrag{
		{Domain: "familie.example"}, {Domain: "pad.familie.example"}, {Domain: "admin.familie.example"},
		{Domain: "abd.de"}, {Domain: "www.abd.de"},
	} {
		if Konflikt(l, f, "familie.example") == nil {
			t.Errorf("%s ohne Konflikt", f.Domain)
		}
	}
	if err := Konflikt(l, Eintrag{Domain: "spiel.abd.de"}, "familie.example"); err != nil {
		t.Error(err)
	}
}

func TestZiele(t *testing.T) {
	if PruefeZiel("lernen:einmaleins", false) != nil || PruefeZiel("lernen", false) != nil || PruefeZiel("start", false) != nil || PruefeZiel("werkzeug:kfzkosten", false) != nil {
		t.Fatal("feste Ziele")
	}
	for _, f := range []string{"", "werkzeug:gibtsnicht", "werkzeug:einmaleins", "lernen:gibtsnicht", "nextcloud", "admin", "pad:../x", "pad:a b", "pad:" + strings.Repeat("a", 51)} {
		if PruefeZiel(f, true) == nil {
			t.Errorf("%q angenommen", f)
		}
	}
	if PruefeZiel("pad:Einkauf", false) == nil || PruefeZiel("pad:Einkauf", true) != nil {
		t.Fatal("Pad nur mit Etherpad")
	}
	for z, will := range map[string]string{
		"lernen:einmaleins": "https://lernen.familie.example/einmaleins.html",
		"lernen:erdkundig":  "https://lernen.familie.example/erdkundig.html",
		"lernen":            "https://lernen.familie.example/",
		"pad:Ein-kauf_1":    "https://pad.familie.example/p/Ein-kauf_1",
		"start":             "https://familie.example/",
		"sonstiges":         "https://familie.example/sonstiges/",
	} {
		if g := ZielURL(z, "familie.example"); g != will {
			t.Errorf("%s: %s", z, g)
		}
	}
}

func TestCaddyText(t *testing.T) {
	l := []Eintrag{
		{Domain: "abd.de", WWW: true, Ziel: "lernen:einmaleins"},
		{Domain: "pad.example", Ziel: "pad:Einkauf"},
		{Domain: "neu.example", Ziel: "start"},
		{Domain: "www.example", Ziel: "start"},
	}
	p := map[string]Pruefung{
		"abd.de":      {Zustand: Aktiv, WWW: true},
		"pad.example": {Zustand: Aktiv},
		"www.example": {Zustand: Aktiv, WWW: true}, // mit anderem www geprüft
	}
	c := CaddyText(l, p, "familie.example", true)
	if !strings.Contains(c, "https://abd.de, https://www.abd.de {") || !strings.Contains(c, `redir "https://lernen.familie.example/einmaleins.html" 302`) {
		t.Fatal(c)
	}
	if !strings.Contains(c, `redir "https://pad.familie.example/p/Einkauf" 302`) {
		t.Fatal(c)
	}
	if strings.Contains(c, "neu.example") || strings.Contains(c, "www.example") {
		t.Fatal("ungeprüfte Domain eingetragen:\n" + c)
	}
	if c := CaddyText(l, p, "familie.example", false); strings.Contains(c, "pad.example") {
		t.Fatal("Pad ohne Etherpad")
	}
	if CaddyText(nil, nil, "familie.example", true) != Leer {
		t.Fatal("leer")
	}
	// Eine manipulierte Liste darf nichts in die Caddy-Datei schleusen.
	boese := []Eintrag{{Domain: "x.de {\n}\nimport /etc", Ziel: "start"}}
	if CaddyText(boese, map[string]Pruefung{boese[0].Domain: {Zustand: Aktiv}}, "familie.example", true) != Leer {
		t.Fatal("ungültige Domain übernommen")
	}
}

func TestPruefenListe(t *testing.T) {
	if Pruefen([]Eintrag{{Domain: "abd.de", Ziel: "start"}, {Domain: "x.de", Ziel: "pad:a"}}) != nil {
		t.Fatal("gültige Liste")
	}
	for _, l := range [][]Eintrag{
		{{Domain: "ABD.de", Ziel: "start"}},
		{{Domain: "abd.de", Ziel: "admin"}},
		{{Domain: "abd.de", WWW: true, Ziel: "start"}, {Domain: "www.abd.de", Ziel: "start"}},
	} {
		if Pruefen(l) == nil {
			t.Errorf("%+v angenommen", l)
		}
	}
	if Laden(Text([]Eintrag{{Domain: "b.de", Ziel: "start"}, {Domain: "a.de", Ziel: "start"}}))[0].Domain != "a.de" {
		t.Fatal("Reihenfolge")
	}
}

type fakeDNS map[string][]string

func (f fakeDNS) LookupNetIP(_ context.Context, nw, h string) ([]netip.Addr, error) {
	var out []netip.Addr
	for _, s := range f[h] {
		a := netip.MustParseAddr(s)
		if (nw == "ip4") == a.Is4() {
			out = append(out, a)
		}
	}
	return out, nil
}

func TestDNSPruefen(t *testing.T) {
	r := fakeDNS{
		"ok.de": {"198.51.100.10"}, "www.ok.de": {"198.51.100.10"},
		"v6.de":     {"198.51.100.10", "2001:db8::10"},
		"alt.de":    {"203.0.113.5"},
		"fremd6.de": {"198.51.100.10", "2001:db8::99"},
	}
	ctx := context.Background()
	if b := DNSPruefen(ctx, r, Eintrag{Domain: "ok.de", WWW: true}, "198.51.100.10", ""); len(b) != 0 {
		t.Fatal(b)
	}
	if b := DNSPruefen(ctx, r, Eintrag{Domain: "v6.de"}, "198.51.100.10", "2001:db8::10"); len(b) != 0 {
		t.Fatal(b)
	}
	// Ohne IPv6 am Server darf es keinen AAAA-Eintrag geben.
	if b := DNSPruefen(ctx, r, Eintrag{Domain: "v6.de"}, "198.51.100.10", ""); len(b) != 1 || !strings.Contains(b[0], "löschen") {
		t.Fatal(b)
	}
	if b := DNSPruefen(ctx, r, Eintrag{Domain: "alt.de"}, "198.51.100.10", ""); len(b) != 1 || !strings.Contains(b[0], "203.0.113.5") {
		t.Fatal(b)
	}
	if b := DNSPruefen(ctx, r, Eintrag{Domain: "fremd6.de"}, "198.51.100.10", "2001:db8::10"); len(b) != 1 {
		t.Fatal(b)
	}
	if b := DNSPruefen(ctx, r, Eintrag{Domain: "ok.de", WWW: true}, "198.51.100.10", "2001:db8::10"); len(b) != 0 {
		t.Fatal("AAAA ist bei IPv6 freiwillig", b)
	}
	if b := DNSPruefen(ctx, r, Eintrag{Domain: "leer.de", WWW: true}, "198.51.100.10", ""); len(b) != 2 {
		t.Fatal(b)
	}
}

// Bis v1.7 lagen die Lernspiele unter den Werkzeugen; gespeicherte Ziele
// werden beim Laden umgeschrieben (SPEC.md 10.5).
func TestAlteZiele(t *testing.T) {
	l := Laden(`[{"domain":"abd.de","www":true,"ziel":"werkzeug:einmaleins"},{"domain":"erd.de","www":false,"ziel":"werkzeug:erdkundig"},{"domain":"kfz.de","www":false,"ziel":"werkzeug:kfzkosten"}]`)
	if len(l) != 3 || l[0].Ziel != "lernen:einmaleins" || l[1].Ziel != "lernen:erdkundig" || l[2].Ziel != "werkzeug:kfzkosten" {
		t.Fatalf("%+v", l)
	}
	if err := Pruefen(l); err != nil {
		t.Fatal(err)
	}
	if !IstLernziel("lernen") || !IstLernziel("lernen:erdkundig") || IstLernziel("werkzeug:kfzkosten") || IstLernziel("start") {
		t.Fatal("IstLernziel")
	}
}
