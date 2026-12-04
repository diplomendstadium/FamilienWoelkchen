package mail

import (
	"context"
	"encoding/xml"
	"errors"
	"strings"
	"testing"
)

func TestAutoconfigDatei(t *testing.T) {
	var c struct {
		Provider struct {
			ID     string `xml:"id,attr"`
			Domain string `xml:"domain"`
			Server []struct {
				Typ    string `xml:"type,attr"`
				Host   string `xml:"hostname"`
				Port   string `xml:"port"`
				Socket string `xml:"socketType"`
				Auth   string `xml:"authentication"`
				Name   string `xml:"username"`
			} `xml:"incomingServer"`
			Ausgang []struct {
				Typ    string `xml:"type,attr"`
				Host   string `xml:"hostname"`
				Port   string `xml:"port"`
				Socket string `xml:"socketType"`
				Name   string `xml:"username"`
			} `xml:"outgoingServer"`
		} `xml:"emailProvider"`
	}
	if err := xml.Unmarshal(AutoconfigXML("example.org"), &c); err != nil {
		t.Fatal(err)
	}
	p := c.Provider
	if p.ID != "example.org" || len(p.Server) != 1 || len(p.Ausgang) != 1 {
		t.Fatalf("Datei: %+v", p)
	}
	e, a := p.Server[0], p.Ausgang[0]
	if e.Typ != "imap" || e.Host != "mail.example.org" || e.Port != "993" || e.Socket != "SSL" || e.Auth != "password-cleartext" || e.Name != "%EMAILADDRESS%" {
		t.Errorf("IMAP: %+v", e)
	}
	if a.Typ != "smtp" || a.Host != "mail.example.org" || a.Port != "465" || a.Socket != "SSL" || a.Name != "%EMAILADDRESS%" {
		t.Errorf("SMTP: %+v", a)
	}
}

func TestAutoconfigDomains(t *testing.T) {
	fest := []string{"example.org", "www.example.org", "mail.example.org"}
	l, err := AutoconfigDomains([]string{"zweite.test", "familie.test"}, "example.org", fest)
	if err != nil || strings.Join(l, ",") != "familie.test,zweite.test" {
		t.Errorf("Liste: %v %v", l, err)
	}
	for _, boese := range [][]string{
		{"example.org"},                  // Hauptdomain
		{"Familie.test"},                 // nicht gespeicherte Form
		{"familie.test", "familie.test"}, // doppelt
		{"a b.test"}, {"x.test\n}"}, {"*.test"}, {"{x}.test"}, {""}, {"xn--bcher-kva.test{"},
	} {
		if _, err := AutoconfigDomains(boese, "example.org", fest); err == nil {
			t.Errorf("%q angenommen", boese)
		}
	}
	// autoconfig.X fällt mit einem festen Host zusammen.
	if _, err := AutoconfigDomains([]string{"example.org"}, "autoconfig.example.org", []string{"autoconfig.example.org"}); err == nil {
		t.Error("Kollision mit festem Host angenommen")
	}
	viele := make([]string, AutoconfigMax+1)
	for i := range viele {
		viele[i] = "d" + itoa(int64(i)) + ".test"
	}
	if _, err := AutoconfigDomains(viele, "example.org", fest); err == nil {
		t.Error("zu viele angenommen")
	}
	if AutoconfigHostsText(nil) != AutoconfigLeer {
		t.Error("leere Liste")
	}
	if got := AutoconfigHostsText([]string{"familie.test", "zweite.test"}); !strings.Contains(got, "https://autoconfig.familie.test, https://autoconfig.zweite.test {\n\timport autoconfig\n}\n") {
		t.Errorf("Hostliste:\n%s", got)
	}
}

func TestAutoconfigDNSUndAbgleich(t *testing.T) {
	ctx := context.Background()
	d, aufrufe := testDienst(t)
	d.standard()
	w, _ := d.S.DomainAnlegen(ctx, "zweite.test")
	dkim, _ := DKIMWert(w.DKIMSchluessel)
	txt := func(name, wert string) string {
		var teile []string
		for len(wert) > 200 {
			teile = append(teile, `"`+wert[:200]+`"`)
			wert = wert[200:]
		}
		return name + " 300 IN TXT " + strings.Join(append(teile, `"`+wert+`"`), " ")
	}
	z := testDNS{
		"zweite.test. MX":                           {rr: []string{"zweite.test. 300 IN MX 10 mail.example.org."}},
		"zweite.test. TXT":                          {rr: []string{txt("zweite.test.", SPFSoll("example.org"))}},
		"_familienwoelkchen.zweite.test. TXT":       {rr: []string{txt("_familienwoelkchen.zweite.test.", NachweisWert(w.Token))}},
		w.Selektor + "._domainkey.zweite.test. TXT": {rr: []string{txt(w.Selektor+"._domainkey.zweite.test.", dkim)}},
		"_dmarc.zweite.test. TXT":                   {rr: []string{txt("_dmarc.zweite.test.", DMARCSoll)}},
	}
	d.DNS = z.abfrage
	d.K.IPv6 = "2001:db8::5"
	autoconfig := func() (DNSEintrag, DNSErgebnis) {
		t.Helper()
		x, _ := d.S.DomainNach(ctx, w.ID)
		e, err := d.DomainPruefen(ctx, x)
		if err != nil {
			t.Fatal(err)
		}
		for _, y := range e.Eintraege {
			if y.Art == "Autoconfig" {
				if y.Pflicht {
					t.Error("Autoconfig als Pflicht")
				}
				return y, e
			}
		}
		t.Fatal("kein Autoconfig-Eintrag")
		return DNSEintrag{}, e
	}
	anzahl := func() int {
		n := 0
		for _, a := range *aufrufe {
			if strings.HasPrefix(a, "mail.autoconfig ") {
				n++
			}
		}
		return n
	}
	letzter := func() string {
		for i := len(*aufrufe) - 1; i >= 0; i-- {
			if strings.HasPrefix((*aufrufe)[i], "mail.autoconfig ") {
				return (*aufrufe)[i]
			}
		}
		return ""
	}

	// Ohne Eintrag: Hinweis, Domain trotzdem aktiv, Liste leer.
	x, e := autoconfig()
	if x.Zustand != DNSHinweis || e.Autoconfig || !e.OK {
		t.Errorf("ohne Eintrag: %+v %+v", x, e)
	}
	d.Aktualisieren(ctx)
	if letzter() != `mail.autoconfig {"domains":[]}` {
		t.Errorf("Abgleich: %q", letzter())
	}
	vorher := anzahl()

	// CNAME auf den Mailserver mit passenden Adressen.
	z["autoconfig.zweite.test. A"] = testAntwort{rr: []string{"autoconfig.zweite.test. 300 IN CNAME mail.example.org.", "mail.example.org. 300 IN A 203.0.113.5"}}
	z["autoconfig.zweite.test. AAAA"] = testAntwort{rr: []string{"autoconfig.zweite.test. 300 IN CNAME mail.example.org.", "mail.example.org. 300 IN AAAA 2001:db8:0::5"}}
	if x, e = autoconfig(); x.Zustand != DNSOK || !e.Autoconfig {
		t.Errorf("mit Eintrag: %+v", x)
	}
	d.Aktualisieren(ctx)
	if letzter() != `mail.autoconfig {"domains":["zweite.test"]}` || anzahl() != vorher+1 {
		t.Errorf("Abgleich: %q", *aufrufe)
	}
	// Unverändert: kein weiterer Aufruf.
	d.Aktualisieren(ctx)
	if anzahl() != vorher+1 {
		t.Error("Broker ohne Änderung erneut aufgerufen")
	}

	// Vorübergehender Fehler: der bestätigte Stand bleibt.
	z["autoconfig.zweite.test. AAAA"] = testAntwort{rcode: 2}
	if x, _ = autoconfig(); x.Zustand != DNSOffen {
		t.Errorf("SERVFAIL: %+v", x)
	}
	if l, _ := d.AutoconfigListe(ctx); len(l) != 1 {
		t.Errorf("vorübergehender Fehler hat Autoconfig entfernt: %v", l)
	}

	// Eine Adresse zeigt woandershin: falsch, aus der Liste.
	z["autoconfig.zweite.test. AAAA"] = testAntwort{rr: []string{"autoconfig.zweite.test. 300 IN AAAA 2001:db8::99"}}
	if x, e = autoconfig(); x.Zustand != DNSFalsch || e.Autoconfig || !e.OK {
		t.Errorf("fremde Adresse: %+v", x)
	}
	// Broker scheitert: der nächste Lauf versucht es erneut.
	ok := d.Broker
	d.Broker = func(ctx context.Context, op string, args, aus any) error {
		if op == "mail.autoconfig" {
			return errors.New("Broker weg")
		}
		return ok(ctx, op, args, aus)
	}
	d.Aktualisieren(ctx)
	d.Broker = ok
	d.Aktualisieren(ctx)
	if letzter() != `mail.autoconfig {"domains":[]}` {
		t.Errorf("nach Fehler: %q", letzter())
	}

	// Sollwerte vor der ersten Prüfung nennen den optionalen Eintrag.
	p := &DNSPruefer{Haupt: "example.org"}
	var gefunden bool
	for _, y := range p.Sollwerte(w) {
		gefunden = gefunden || (y.Art == "Autoconfig" && y.Soll == "mail.example.org" && !y.Pflicht)
	}
	h, _ := d.S.DomainName(ctx, "example.org")
	for _, y := range p.Sollwerte(h) {
		if y.Art == "Autoconfig" {
			t.Error("Hauptdomain mit Autoconfig-Eintrag")
		}
	}
	if !gefunden {
		t.Error("Sollwert fehlt")
	}
}
