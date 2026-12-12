package main

import (
	"context"
	"errors"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/abkuerzung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
)

type testDNS map[string][]string

func (f testDNS) LookupNetIP(_ context.Context, nw, h string) ([]netip.Addr, error) {
	var out []netip.Addr
	for _, s := range f[h] {
		if a := netip.MustParseAddr(s); (nw == "ip4") == a.Is4() {
			out = append(out, a)
		}
	}
	return out, nil
}

// Der Auftrag „abkuerzungen“ (SPEC.md 6.2) richtet nur Domains ein, deren
// DNS passt, schaltet eine verlorene ab und meldet das, und lässt bei einem
// Fehler von Caddy die bisherige Einstellung stehen.
func TestAbkuerzungenAuftrag(t *testing.T) {
	db, err := betriebdb.Open(filepath.Join(t.TempDir(), "betrieb.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	l := &laufzeit{db: db, js: &job.Store{DB: db}, ev: ereignis.New(db, nil)}
	ctx := context.Background()
	alt := []any{abkuerzungAufloeser, abkuerzungSchreiben, abkuerzungCacheLeeren, abkuerzungInstallation}
	altLernen := abkuerzungLernenAktiv
	lernenAktiv := true
	abkuerzungLernenAktiv = func() bool { return lernenAktiv }
	defer func() {
		abkuerzungLernenAktiv = altLernen
		abkuerzungAufloeser = alt[0].(abkuerzung.Aufloeser)
		abkuerzungSchreiben = alt[1].(func(context.Context, string) (bool, error))
		abkuerzungCacheLeeren = alt[2].(func(context.Context, string) error)
		abkuerzungInstallation = alt[3].(func() (*install.State, error))
	}()
	st := &install.State{}
	st.Inputs.Domain, st.Inputs.IPv4, st.Inputs.Etherpad = "familie.test", "198.51.100.10", true
	abkuerzungInstallation = func() (*install.State, error) { return st, nil }
	dns := testDNS{"abd.de": {"198.51.100.10"}, "www.abd.de": {"198.51.100.10"}, "park.de": {"198.51.100.10", "2001:db8::1"}}
	abkuerzungAufloeser = dns
	var geleert []string
	abkuerzungCacheLeeren = func(_ context.Context, d string) error { geleert = append(geleert, d); return nil }
	var caddy string
	var caddyFehler error
	abkuerzungSchreiben = func(_ context.Context, s string) (bool, error) {
		if caddyFehler != nil {
			return false, caddyFehler
		}
		caddy = s
		return true, nil
	}
	betriebdb.SetzeEinstellung(ctx, db, abkuerzung.Schluessel, abkuerzung.Text([]abkuerzung.Eintrag{
		{Domain: "abd.de", WWW: true, Ziel: "werkzeug:einmaleins"}, {Domain: "park.de", Ziel: "pad:Einkauf"},
	}), time.Now())
	lauf := func() string {
		z, _, _ := abkuerzungenAusfuehren(ctx, l, job.Job{ID: 1, Art: "abkuerzungen"})
		return z
	}
	offen := func(code string) int {
		r, _ := l.ev.Offen(ctx, code)
		return len(r)
	}
	if lauf() != job.Succeeded {
		t.Fatal("Auftrag gescheitert")
	}
	if !strings.Contains(caddy, "https://abd.de, https://www.abd.de {") || strings.Contains(caddy, "park.de") {
		t.Fatalf("Caddy-Datei:\n%s", caddy)
	}
	if strings.Join(geleert, " ") != "abd.de www.abd.de park.de" {
		t.Fatal(geleert)
	}
	p := abkuerzung.LadePruefung(betriebdb.Einstellung(ctx, db, abkuerzung.SchluesselPruefung, ""))
	if p["abd.de"].Zustand != abkuerzung.Aktiv || p["park.de"].Zustand != abkuerzung.DNS || !strings.Contains(strings.Join(p["park.de"].Befund, ""), "löschen") {
		t.Fatalf("%+v", p)
	}
	if offen("ABKUERZUNG_DNS") != 0 {
		t.Fatal("neue Domain ohne DNS ist kein Verlust")
	}
	// abd.de zeigt nicht mehr hierher: Weiterleitung weg, Meldung offen.
	dns["abd.de"] = []string{"203.0.113.9"}
	lauf()
	if strings.Contains(caddy, "abd.de") || offen("ABKUERZUNG_DNS") != 1 {
		t.Fatalf("verlorene Domain:\n%s", caddy)
	}
	// Caddy lehnt ab: Auftrag gescheitert, Meldung, Prüfergebnis unverändert.
	dns["abd.de"] = []string{"198.51.100.10"}
	dns["park.de"] = []string{"198.51.100.10"}
	vorher := betriebdb.Einstellung(ctx, db, abkuerzung.SchluesselPruefung, "")
	caddyFehler = errors.New("ungültig")
	if lauf() != job.Failed || offen("ABKUERZUNG_FEHLER") != 1 || betriebdb.Einstellung(ctx, db, abkuerzung.SchluesselPruefung, "") != vorher {
		t.Fatal("Caddy-Fehler nicht behandelt")
	}
	caddyFehler = nil
	lauf()
	if !strings.Contains(caddy, "abd.de") || !strings.Contains(caddy, `redir "https://pad.familie.test/p/Einkauf" 302`) || offen("ABKUERZUNG_FEHLER")+offen("ABKUERZUNG_DNS") != 0 {
		t.Fatalf("nach Korrektur:\n%s", caddy)
	}
	// Etherpad abgewählt: Pad-Ziel entfällt.
	st.Inputs.Etherpad = false
	lauf()
	p = abkuerzung.LadePruefung(betriebdb.Einstellung(ctx, db, abkuerzung.SchluesselPruefung, ""))
	if strings.Contains(caddy, "park.de") || p["park.de"].Zustand != abkuerzung.ZielWeg {
		t.Fatalf("%+v\n%s", p, caddy)
	}
	// Das alte Ziel „werkzeug:einmaleins“ führt jetzt zu lernen.; ohne
	// aktive Lernspiele entfällt es.
	if !strings.Contains(caddy, `redir "https://lernen.familie.test/einmaleins.html" 302`) {
		t.Fatalf("Lernziel:\n%s", caddy)
	}
	lernenAktiv = false
	lauf()
	p = abkuerzung.LadePruefung(betriebdb.Einstellung(ctx, db, abkuerzung.SchluesselPruefung, ""))
	if strings.Contains(caddy, "abd.de") || p["abd.de"].Zustand != abkuerzung.ZielWeg {
		t.Fatalf("%+v\n%s", p, caddy)
	}
}
