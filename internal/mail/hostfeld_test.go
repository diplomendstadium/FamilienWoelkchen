package mail

import (
	"context"
	"strings"
	"testing"
)

func TestDNSHostFeld(t *testing.T) {
	for _, c := range [][3]string{
		{"example.org", "example.org", "@"},
		{"fw1._domainkey.example.org", "example.org", "fw1._domainkey"},
		{"_dmarc.example.org", "example.org", "_dmarc"},
		{"203.0.113.5", "example.org", ""},
		{"anderes.example", "example.org", ""},
	} {
		if got := HostFeld(c[0], c[1]); got != c[2] {
			t.Errorf("HostFeld(%q) = %q", c[0], got)
		}
	}

	// Netcup hängt die Domain an das Host-Feld an: DKIM und DMARC stehen
	// mit vollständigem Namen dort unter NAME.DOMAIN.DOMAIN.
	ctx := context.Background()
	s := testStore(t)
	h, _ := s.DomainName(ctx, "example.org")
	dkim, _ := DKIMWert(h.DKIMSchluessel)
	z := testDNS{
		"example.org. MX":  {rr: []string{"example.org. 300 IN MX 10 mail.example.org."}},
		"example.org. TXT": {rr: []string{`example.org. 300 IN TXT "v=spf1 a:mail.example.org -all"`}},
		"fw1._domainkey.example.org.example.org. TXT": {rr: []string{`fw1._domainkey.example.org.example.org. 300 IN TXT "` + dkim[:200] + `" "` + dkim[200:] + `"`}},
		"_dmarc.example.org.example.org. TXT":         {rr: []string{`_dmarc.example.org.example.org. 300 IN TXT "` + DMARCSoll + `"`}},
		"mail.example.org. A":                         {rr: []string{"mail.example.org. 300 IN A 203.0.113.5"}},
	}
	p := &DNSPruefer{DNS: z.abfrage, Haupt: "example.org", IPv4: "203.0.113.5"}
	e := p.Pruefen(ctx, h)
	if e.OK || e.Unvollstaendig {
		t.Errorf("Ergebnis: %+v", e)
	}
	n := 0
	for _, x := range e.Eintraege {
		switch x.Art {
		case "DKIM", "DMARC":
			n++
			if x.Zustand != DNSFehlt || !strings.Contains(x.Text, x.Name+".example.org") || !strings.Contains(x.Text, "„"+x.Host+"“") {
				t.Errorf("%s: %s %q (Host %q)", x.Art, x.Zustand, x.Text, x.Host)
			}
		case "MX", "SPF":
			if x.Host != "@" || x.Zustand != DNSOK {
				t.Errorf("%s: Host %q %s", x.Art, x.Host, x.Zustand)
			}
		case "PTR":
			if x.Host != "" || strings.Contains(x.Text, "doppelt") {
				t.Errorf("PTR: %+v", x)
			}
		case "Mailserver":
			if x.Host != "mail" {
				t.Errorf("Mailserver: Host %q", x.Host)
			}
		}
	}
	if n != 2 {
		t.Errorf("%d Einträge DKIM/DMARC", n)
	}
	// Richtig eingetragen: kein Hinweis auf doppelte Domain.
	z["fw1._domainkey.example.org. TXT"] = z["fw1._domainkey.example.org.example.org. TXT"]
	z["_dmarc.example.org. TXT"] = testAntwort{rr: []string{`_dmarc.example.org. 300 IN TXT "` + DMARCSoll + `"`}}
	if e = p.Pruefen(ctx, h); !e.OK {
		for _, x := range e.Eintraege {
			t.Logf("%s %s %q", x.Art, x.Zustand, x.Text)
		}
		t.Error("nach Korrektur nicht bestanden")
	}
	for _, x := range p.Sollwerte(h) {
		if x.Art == "DMARC" && x.Host != "_dmarc" {
			t.Errorf("Sollwert ohne Host: %+v", x)
		}
	}
}
