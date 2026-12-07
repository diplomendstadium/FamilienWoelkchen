package mail

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/miekg/dns"
)

func TestCacheName(t *testing.T) {
	for in, want := range map[string]string{
		"familie.test": "familie.test", "Familie.TEST.": "familie.test", "müller.example": "xn--mller-kva.example",
		"": "", "org": "", "localhost": "", "a.localhost": "", "x.local": "", "1.0.0.127.in-addr.arpa": "",
		"home.arpa": "", "abc.onion": "", "a b.test": "", "_dmarc.familie.test": "", "-x.test": "",
	} {
		got, err := CacheName(in)
		if got != want || (want == "") != (err != nil) {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
}

// „DNS jetzt prüfen“ leert zuerst den Cache der Domain und prüft dann; ein
// Fehler beim Leeren hält die Prüfung nicht auf. Die regelmäßige Prüfung
// nutzt den normalen Cache (SPEC.md 15.1).
func TestDNSJetztPruefenLeertCache(t *testing.T) {
	d, aufrufe := testDienst(t)
	*aufrufe = nil
	var reihenfolge []string
	d.DNS = func(ctx context.Context, name string, typ uint16) (*dns.Msg, error) {
		if len(reihenfolge) == 0 || reihenfolge[len(reihenfolge)-1] != "abfrage" {
			reihenfolge = append(reihenfolge, "abfrage")
		}
		return testDNS{}.abfrage(ctx, name, typ)
	}
	broker := d.Broker
	d.Broker = func(ctx context.Context, op string, args, aus any) error {
		if op == "dns.cache_leeren" {
			reihenfolge = append(reihenfolge, "leeren")
		}
		return broker(ctx, op, args, aus)
	}
	if err := aufruf(t, d, "domain.pruefen", map[string]int64{"id": 1}, nil); err != nil {
		t.Fatal(err)
	}
	if len(reihenfolge) != 2 || reihenfolge[0] != "leeren" || reihenfolge[1] != "abfrage" {
		t.Fatalf("Reihenfolge: %v", reihenfolge)
	}
	if (*aufrufe)[0] != `dns.cache_leeren {"domain":"example.org"}` {
		t.Errorf("Broker: %v", *aufrufe)
	}
	d.Broker = func(ctx context.Context, op string, args, aus any) error {
		if op == "dns.cache_leeren" {
			return errors.New("unbound weg")
		}
		return broker(ctx, op, args, aus)
	}
	reihenfolge = nil
	if err := aufruf(t, d, "domain.pruefen", map[string]int64{"id": 1}, nil); err != nil || len(reihenfolge) != 1 {
		t.Fatalf("Prüfung ohne Leeren: %v %v", err, reihenfolge)
	}
	reihenfolge, *aufrufe = nil, nil
	d.AllePruefen(context.Background())
	for _, a := range *aufrufe {
		if strings.HasPrefix(a, "dns.cache_leeren") {
			t.Error("regelmäßige Prüfung leert den Cache")
		}
	}
}
