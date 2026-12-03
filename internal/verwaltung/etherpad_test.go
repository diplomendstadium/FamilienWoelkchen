package verwaltung

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestEtherpadSeite(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	seed, _ := c.einrichten(neuPW)
	u.uhr.add(6 * time.Minute)
	jetzt := u.uhr.now().UnixMilli()
	u.br.daten = map[string]any{
		"etherpad.status": map[string]any{"installiert": true, "eingehaengt": true, "frei": 900 << 20, "gesamt": 1 << 30, "stufe": 1,
			"uebersicht": map[string]any{"pads": 12, "gesperrt": 1, "grenze": 1000, "monat": "2026-12", "vormonat": "2026-11",
				"top": []map[string]any{{"pad": "einkauf", "aufrufe": 7}}, "verbindungen": 2, "schutz": "keine-neuen"}},
		"etherpad.pad":    map[string]any{"name": "urlaub", "existiert": true, "angelegt": jetzt, "zuletzt": nil, "ablauf": jetzt + 86400000, "gesperrt": nil},
		"etherpad.aktion": map[string]any{"gefunden": true},
	}
	b := c.do("GET", "/etherpad", nil).Body.String()
	for _, want := range []string{"<strong>12</strong> bestehende Pads", "November 2026", "https://pad.familie.test/p/einkauf", "Neue Pads sind gesperrt", "Keine Liste"} {
		if !strings.Contains(b, want) {
			t.Errorf("fehlt %q", want)
		}
	}
	// Suche nach Link: normalisierter Name an den Broker.
	b = c.do("GET", "/etherpad?suche="+url.QueryEscape("https://pad.familie.test/p/Urlaub"), nil).Body.String()
	if !strings.Contains(b, "noch nicht bearbeitet") || !strings.Contains(b, `value="urlaub"`) {
		t.Error("Treffer fehlt")
	}
	if a := u.br.args[len(u.br.args)-1].(map[string]string); a["name"] != "urlaub" {
		t.Errorf("Brokerargumente %v", a)
	}
	if b := c.do("GET", "/etherpad?suche=a%2Fb", nil).Body.String(); !strings.Contains(b, "Kein gültiger Padname") {
		t.Error("ungültiger Name nicht gemeldet")
	}
	// Aktionen nur mit frischer Bestätigung und CSRF.
	n := len(u.br.ops)
	v := url.Values{"csrf": {c.csrf("/etherpad")}, "name": {"urlaub"}, "aktion": {"loeschen"}}
	wantRedirect(t, c.do("POST", "/etherpad/aktion", v), "/bestaetigen")
	if w := c.do("POST", "/etherpad/aktion", url.Values{"name": {"urlaub"}, "aktion": {"sperren"}}); w.Code < 400 {
		t.Errorf("ohne CSRF: %d", w.Code)
	}
	for _, op := range u.br.ops[n:] {
		if op == "etherpad.aktion" {
			t.Fatal("Aktion ohne Bestätigung ausgeführt")
		}
	}
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/konto")
	v.Set("csrf", c.csrf("/etherpad"))
	wantRedirect(t, c.do("POST", "/etherpad/aktion", v), "/etherpad")
	if op := u.br.ops[len(u.br.ops)-1]; op != "etherpad.aktion" {
		t.Errorf("letzte Brokeroperation %s", op)
	}
	v.Set("aktion", "umbenennen")
	if w := c.do("POST", "/etherpad/aktion", v); w.Code != 400 {
		t.Errorf("unbekannte Aktion: %d", w.Code)
	}
	// Abwahl: ohne Häkchen kein Job, mit Häkchen (noch frisch) Job gestartet.
	u.br.daten["job.starten"] = map[string]any{"id": 9}
	wantRedirect(t, c.do("POST", "/etherpad/abwaehlen", url.Values{"csrf": {c.csrf("/etherpad")}}), "/etherpad")
	if op := u.br.ops[len(u.br.ops)-1]; op == "job.starten" {
		t.Fatal("Abwahl ohne Häkchen gestartet")
	}
	wantRedirect(t, c.do("POST", "/etherpad/abwaehlen", url.Values{"csrf": {c.csrf("/etherpad")}, "verstanden": {"ja"}}), "/etherpad")
	if op := u.br.ops[len(u.br.ops)-1]; op != "job.starten" {
		t.Errorf("letzte Brokeroperation %s", op)
	}
	if a := u.br.args[len(u.br.args)-1].(map[string]string); a["art"] != "etherpad-abwahl" {
		t.Errorf("Jobart %v", a)
	}
}
