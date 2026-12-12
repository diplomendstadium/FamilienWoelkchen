package verwaltung

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// Domain-Abkürzung (SPEC.md 6.2): DNS-Tabelle mit den Adressen des Servers,
// Zustand je Eintrag, Änderungen nur mit frischer Bestätigung und nur mit
// gültigen Eingaben.
func TestAbkuerzungSeite(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	seed, _ := c.einrichten(neuPW)
	u.uhr.add(6 * time.Minute)
	u.br.daten = map[string]any{"abkuerzung.lesen": map[string]any{
		"liste":    []map[string]any{{"domain": "abd.de", "www": true, "ziel": "lernen:einmaleins"}, {"domain": "neu.example", "ziel": "pad:Einkauf"}},
		"pruefung": map[string]any{"abd.de": map[string]any{"zustand": "aktiv", "www": true, "geprueft": u.uhr.now().Unix()}, "neu.example": map[string]any{"zustand": "dns", "befund": []string{"neu.example: kein A-Eintrag (erwartet 198.51.100.10)"}}},
		"ipv4":     "198.51.100.10", "ipv6": "", "etherpad": true,
	}}
	b := c.do("GET", "/abkuerzungen", nil).Body.String()
	for _, want := range []string{"198.51.100.10", "Kein AAAA-Eintrag", "aktiv: leitet weiter", "lernen.familie.test/einmaleins.html", "kein A-Eintrag", "frische Bestätigung", `href="/abkuerzungen"`} {
		if !strings.Contains(b, want) {
			t.Errorf("fehlt %q", want)
		}
	}
	if strings.Contains(b, "abd.de entfernen") {
		t.Error("Entfernen ohne frische Bestätigung angeboten")
	}
	// „Jetzt prüfen“ geht ohne Bestätigung, Änderungen nicht.
	wantRedirect(t, c.do("POST", "/abkuerzungen", url.Values{"csrf": {c.csrf("/abkuerzungen")}, "aktion": {"pruefen"}}), "/abkuerzungen")
	wantRedirect(t, c.do("POST", "/abkuerzungen", url.Values{"csrf": {c.csrf("/abkuerzungen")}, "aktion": {"entfernen"}, "domain": {"abd.de"}}), "/bestaetigen")
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/abkuerzungen")
	if b := c.do("GET", "/abkuerzungen", nil).Body.String(); !strings.Contains(b, "abd.de entfernen") || !strings.Contains(b, "Ein bestimmtes Pad") {
		t.Fatal("Entfernen nach Bestätigung nicht angeboten")
	}
	for name, f := range map[string]url.Values{
		"Hauptdomain": {"domain": {"spiel.familie.test"}, "ziel": {"start"}},
		"doppelt":     {"domain": {"www.abd.de"}, "ziel": {"start"}},
		"Ziel admin":  {"domain": {"x.example"}, "ziel": {"admin"}},
		"Padname":     {"domain": {"x.example"}, "ziel": {"pad"}, "pad": {"../x"}},
		"IP-Adresse":  {"domain": {"198.51.100.7"}, "ziel": {"start"}},
		"ohne Endung": {"domain": {"abd"}, "ziel": {"start"}},
	} {
		f.Set("csrf", c.csrf("/abkuerzungen"))
		f.Set("aktion", "hinzufuegen")
		w := c.do("POST", "/abkuerzungen", f)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `class="meldung fehler"`) {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	n := len(u.br.ops)
	wantRedirect(t, c.do("POST", "/abkuerzungen", url.Values{"csrf": {c.csrf("/abkuerzungen")}, "aktion": {"hinzufuegen"}, "domain": {"Spiel.Example"}, "www": {"ja"}, "ziel": {"pad"}, "pad": {"Einkauf"}}), "/abkuerzungen")
	if u.br.ops[len(u.br.ops)-1] != "abkuerzung.setzen" || len(u.br.ops) == n || fmt.Sprint(u.br.args[len(u.br.args)-1]) != "map[aktion:hinzufuegen domain:spiel.example www:true ziel:pad:Einkauf]" {
		t.Fatal(u.br.ops, u.br.args[len(u.br.args)-1])
	}
	if w := c.do("POST", "/abkuerzungen", url.Values{"csrf": {c.csrf("/abkuerzungen")}, "aktion": {"loeschen"}}); w.Code != http.StatusBadRequest {
		t.Fatal("unbekannte Aktion", w.Code)
	}
}
