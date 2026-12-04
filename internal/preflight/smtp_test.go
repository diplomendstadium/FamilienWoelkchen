package preflight

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"testing"
)

// V-S8-1: Prüfziele ohne Adresse der Familie zählen nicht als gescheitert,
// und über IPv6 wird nur die echte IPv6-Adresse geprüft.
func TestSMTPAuswerten(t *testing.T) {
	p := &runner{}
	a := func(s string) netip.Addr { return netip.MustParseAddr(s) }
	targets := []smtpTarget{
		{label: "posteo.de", addrs: []netip.Addr{a("185.67.36.61")}},
		{label: "gmx.net", addrs: []netip.Addr{a("212.227.15.135")}},
		{label: "mailbox.org", addrs: []netip.Addr{a("80.241.60.212"), a("2001:67c:2050:104:0:1:25:1")}},
	}
	var gerufen []string
	gruss := func(_ context.Context, _, dst netip.Addr) error {
		gerufen = append(gerufen, dst.String())
		if dst == a("212.227.15.135") {
			return errors.New("Zeitüberschreitung")
		}
		return nil
	}
	v4 := p.smtpAuswerten(context.Background(), targets, "IPv4", a("188.245.4.181"), false, gruss)
	if !v4.Nachgewiesen() || len(v4.OK) != 2 || len(v4.Fehlgeschlagen) != 1 || len(v4.OhneAdresse) != 0 {
		t.Fatalf("IPv4: %+v", v4)
	}
	if b := v4.Beobachtung("IPv4"); !strings.Contains(b, "2 von 3") || !strings.Contains(b, "Verbindung gescheitert: gmx.net") {
		t.Fatal(b)
	}
	gerufen = nil
	v6 := p.smtpAuswerten(context.Background(), targets, "IPv6", a("2a01:4f8::1"), true, gruss)
	if len(gerufen) != 1 || gerufen[0] != "2001:67c:2050:104:0:1:25:1" {
		t.Fatalf("über IPv6 geprüft: %v", gerufen)
	}
	if v6.Nachgewiesen() || len(v6.OK) != 1 || len(v6.OhneAdresse) != 2 || len(v6.Fehlgeschlagen) != 0 {
		t.Fatalf("IPv6: %+v", v6)
	}
	b := v6.Beobachtung("IPv6")
	if !strings.Contains(b, "1 von 1") || !strings.Contains(b, "ohne IPv6-Adresse (nicht prüfbar): posteo.de, gmx.net") || strings.Contains(b, "gescheitert") {
		t.Fatal(b)
	}
	if b := (smtpErgebnis{OhneAdresse: []string{"x"}}).Beobachtung("IPv6"); b != "kein Prüfziel hat eine IPv6-Adresse" {
		t.Fatal(b)
	}
}
