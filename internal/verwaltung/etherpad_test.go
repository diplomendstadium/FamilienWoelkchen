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
			"uebersicht": map[string]any{"pads": 12, "gesperrt": 1, "grenze": 1000, "von": "2026-11-17", "bis": "2026-12-14",
				"top": []map[string]any{{"pad": "einkauf", "aufrufe": 7}}, "verbindungen": 2, "schutz": "keine-neuen"}},
		"etherpad.pad":    map[string]any{"name": "urlaub", "existiert": true, "angelegt": jetzt, "zuletzt": nil, "ablauf": jetzt + 86400000, "gesperrt": nil},
		"etherpad.aktion": map[string]any{"gefunden": true},
	}
	b := c.do("GET", "/etherpad", nil).Body.String()
	for _, want := range []string{"<strong>12</strong> bestehende Pads", "Meistaufgerufene Pads der letzten vier Wochen", "17.11.2026 bis 14.12.2026", "https://pad.familie.test/p/einkauf", "Neue Pads sind gesperrt", "Keine Liste"} {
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
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/etherpad")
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

// DNS-Sperrlisten (SPEC.md 3.3.1): Abwählen nur mit Häkchen und frischer
// Bestätigung, Wiederwählen ohne.
func TestDNSFilterWahl(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	seed, _ := c.einrichten(neuPW)
	u.uhr.add(6 * time.Minute)
	u.br.daten = map[string]any{"dns.status": map[string]any{"erreichbar": true, "filter_aktiv": true, "regeln": 123456}}
	b := c.do("GET", "/", nil).Body.String()
	for _, want := range []string{"DNS-Filterlisten", "123.456 wirksame Einträge", "Sperrlisten abwählen"} {
		if !strings.Contains(b, want) {
			t.Errorf("Übersicht ohne %q", want)
		}
	}
	gesendet := func() int {
		n := 0
		for _, op := range u.br.ops {
			if op == "dns.filter" {
				n++
			}
		}
		return n
	}
	wantRedirect(t, c.post("/dns-filter", "aktiv", "nein"), "/")
	wantRedirect(t, c.post("/dns-filter", "aktiv", "nein", "verstanden", "ja"), "/bestaetigen")
	if gesendet() != 0 {
		t.Fatal("ohne Bestätigung abgewählt")
	}
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/")
	wantRedirect(t, c.post("/dns-filter", "aktiv", "nein", "verstanden", "ja"), "/")
	if gesendet() != 1 || u.br.args[len(u.br.args)-1].(map[string]bool)["aktiv"] {
		t.Fatal("Abwahl nicht gesendet", u.br.args)
	}
	u.br.daten["dns.status"] = map[string]any{"erreichbar": true, "filter_aktiv": false}
	if b := c.do("GET", "/", nil).Body.String(); !strings.Contains(b, "Sperrlisten wieder wählen") {
		t.Error("Wiederwahl fehlt")
	}
	wantRedirect(t, c.post("/dns-filter", "aktiv", "ja"), "/")
	if gesendet() != 2 || !u.br.args[len(u.br.args)-1].(map[string]bool)["aktiv"] {
		t.Fatal("Wiederwahl nicht gesendet")
	}
	if w := c.post("/dns-filter", "aktiv", "vielleicht"); w.Code != 400 {
		t.Errorf("ungültige Wahl: %d", w.Code)
	}
}

// Tor-Modus (SPEC.md 3.3.1): Abwählen nur mit Häkchen und frischer
// Bestätigung, Wiederwählen ohne; Zustand von Client und Pfad sichtbar.
func TestTorWahl(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	seed, _ := c.einrichten(neuPW)
	u.uhr.add(6 * time.Minute)
	u.br.daten = map[string]any{"tor.status": map[string]any{"gewaehlt": true, "dienst": "active", "pfad": map[string]any{"erreichbar": true, "geprueft": true}}}
	b := c.do("GET", "/", nil).Body.String()
	for _, want := range []string{"<h2>Tor-Modus</h2>", "Tor-Modus abwählen", "Tor-Pfad: <span class=\"zustand gut\">erreichbar"} {
		if !strings.Contains(b, want) {
			t.Errorf("Übersicht ohne %q", want)
		}
	}
	gesendet := func() int {
		n := 0
		for _, op := range u.br.ops {
			if op == "tor.waehlen" {
				n++
			}
		}
		return n
	}
	wantRedirect(t, c.post("/tor", "aktiv", "nein"), "/")
	wantRedirect(t, c.post("/tor", "aktiv", "nein", "verstanden", "ja"), "/bestaetigen")
	if gesendet() != 0 {
		t.Fatal("ohne Bestätigung abgewählt")
	}
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/")
	wantRedirect(t, c.post("/tor", "aktiv", "nein", "verstanden", "ja"), "/")
	if gesendet() != 1 || u.br.args[len(u.br.args)-1].(map[string]bool)["aktiv"] {
		t.Fatal("Abwahl nicht gesendet", u.br.args)
	}
	u.br.daten["tor.status"] = map[string]any{"gewaehlt": false, "dienst": "inactive"}
	if b := c.do("GET", "/", nil).Body.String(); !strings.Contains(b, "Tor-Modus wieder wählen") || !strings.Contains(b, "nie auf direkten Verkehr") {
		t.Error("Wiederwahl fehlt")
	}
	wantRedirect(t, c.post("/tor", "aktiv", "ja"), "/")
	if gesendet() != 2 || !u.br.args[len(u.br.args)-1].(map[string]bool)["aktiv"] {
		t.Fatal("Wiederwahl nicht gesendet")
	}
	if w := c.post("/tor", "aktiv", "vielleicht"); w.Code != 400 {
		t.Errorf("ungültige Wahl: %d", w.Code)
	}
}
