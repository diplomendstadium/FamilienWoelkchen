package install

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
)

// TestStartseiteTorFreigaben: Die Startseite verlinkt die Tor-Freigaben,
// sobald sie gewählt und eingerichtet sind, auch bei nachträglicher Wahl im
// Adminbereich; nach der Abwahl verschwindet der Link wieder (v2.2).
func TestStartseiteTorFreigaben(t *testing.T) {
	dir := t.TempDir()
	altW, altP, altC, altDNS, altS := TorDateienWahlPfad, TorDateienPruefungPfad, TorDateienCaddyHost, lernenDNS, lernenStartseite
	t.Cleanup(func() {
		TorDateienWahlPfad, TorDateienPruefungPfad, TorDateienCaddyHost, lernenDNS, lernenStartseite = altW, altP, altC, altDNS, altS
	})
	TorDateienWahlPfad, TorDateienPruefungPfad = filepath.Join(dir, "wahl.json"), filepath.Join(dir, "pruefung.json")
	TorDateienCaddyHost = filepath.Join(dir, "caddy", "tor.caddy")
	os.MkdirAll(filepath.Dir(TorDateienCaddyHost), 0o755)
	os.WriteFile(TorDateienCaddyHost, []byte(tordateien.CaddyHostLeer), 0o644)
	lernenDNS = func(context.Context, string, string, string) []string { return nil }
	neu := 0
	lernenStartseite = func(*State) error { neu++; return nil }

	hatLink := func() bool {
		for _, l := range startLinks("familie.test", false, false) {
			if l.Ziel == "https://tor.familie.test/" && l.Name == "Tor-Freigaben" {
				return true
			}
		}
		return false
	}
	if hatLink() {
		t.Fatal("Link ohne Wahl")
	}
	st := &State{Inputs: StoredInputs{Domain: "familie.test", IPv4: "203.0.113.5"}, Steps: map[string]string{"verwaltung": "erledigt"}}
	if err := tordateien.SchreibeWahl(TorDateienWahlPfad, true); err != nil {
		t.Fatal(err)
	}
	if hatLink() {
		t.Fatal("Link vor der Einrichtung")
	}
	p, err := TorDateienAnwenden(context.Background(), st, false)
	if err != nil || !p.Aktiv {
		t.Fatal(p, err)
	}
	if neu != 1 || !hatLink() {
		t.Fatalf("nach der Wahl: Startseite %d-mal neu, Link %v", neu, hatLink())
	}
	// Eine weitere Prüfung ohne Zustandswechsel schreibt nichts neu.
	if _, err := TorDateienAnwenden(context.Background(), st, false); err != nil || neu != 1 {
		t.Fatal(neu, err)
	}
	tordateien.SchreibeWahl(TorDateienWahlPfad, false)
	if _, err := TorDateienAnwenden(context.Background(), st, false); err != nil || neu != 2 || hatLink() {
		t.Fatalf("nach der Abwahl: %d %v %v", neu, hatLink(), err)
	}
	b, _ := renderStart(startSeite{Links: []startLink{{"https://tor.familie.test/", "Tor-Freigaben", "x", ""}}})
	if !strings.Contains(string(b), `href="https://tor.familie.test/"`) {
		t.Fatal(string(b))
	}
}
