package verwaltung

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func updatesStatus(lueckeZustand string) map[string]any {
	return map[string]any{
		"testbuild": true, "verzoegerung_tage": 3, "uhrzeit": "04:00", "luecke_aktiv": true,
		"stand": map[string]any{"installiert": "v0.1", "installiert_veroeffentlicht": 1764475200, "hoechste": "v0.3",
			"letzte_pruefung": 1764475200, "letzter_zustand": "ok"},
		"kandidaten": []map[string]any{{"version": "v0.3", "veroeffentlicht": 1, "erstmals_geprueft": 1764475200}},
		"termin":     map[string]any{"version": "v0.3", "zeit": 1764734400, "obergrenze": false},
		"luecke": map[string]any{"geprueft": 1764475200, "ergebnisse": []map[string]any{
			{"Oekosystem": "Go", "Name": "golang.org/x/net", "Version": "0.1.0", "Zustand": lueckeZustand, "IDs": []string{"GO-2024-0001"}, "Schwere": "hoch"}}},
	}
}

func TestUpdatesSeite(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	seed, _ := c.einrichten(neuPW)
	u.uhr.add(6 * time.Minute) // Bestätigung aus der Einrichtung abgelaufen
	u.br.daten = map[string]any{"status.updates": updatesStatus("betroffen")}
	b := c.do("GET", "/updates", nil).Body.String()
	for _, want := range []string{"Testbuild", "Installiert: <strong>v0.1</strong>", "Automatische Installation von v0.3 am",
		"GO-2024-0001", "1 Bestandteile betroffen", "osv.dev", "Jetzt prüfen und installieren"} {
		if !strings.Contains(b, want) {
			t.Errorf("fehlt: %q", want)
		}
	}
	// Ein Fehler im Abgleich ist nie eine Entwarnung.
	u.br.daten["status.updates"] = updatesStatus("fehler")
	if b := c.do("GET", "/updates", nil).Body.String(); !strings.Contains(b, "keine Entwarnung") || strings.Contains(b, "keine bekannte Lücke") {
		t.Fatal("Fehler als Entwarnung dargestellt")
	}
	// Sofortinstallation, Wartezeit und Abschalten verlangen eine frische Bestätigung.
	for _, f := range []struct {
		pfad string
		kv   []string
	}{{"/updates/sofort", nil}, {"/updates/verzoegerung", []string{"tage", "0"}}, {"/updates/luecke", []string{"an", "nein"}}} {
		v := url.Values{"csrf": {c.csrf("/updates")}}
		for i := 0; i < len(f.kv); i += 2 {
			v.Set(f.kv[i], f.kv[i+1])
		}
		wantRedirect(t, c.do("POST", f.pfad, v), "/bestaetigen")
	}
	for _, op := range u.br.ops {
		if op == "job.starten" || op == "updates.verzoegerung" || op == "luecke.aktiv" {
			t.Fatal("ohne frische Bestätigung ausgeführt:", op)
		}
	}
	// Uhrzeit und Einschalten des Abgleichs ohne frische Bestätigung; Werte streng.
	wantRedirect(t, c.do("POST", "/updates/uhrzeit", url.Values{"csrf": {c.csrf("/updates")}, "uhrzeit": {"03:30"}}), "/updates")
	if w := c.do("POST", "/updates/uhrzeit", url.Values{"csrf": {c.csrf("/updates")}, "uhrzeit": {"25:00"}}); w.Code != http.StatusBadRequest {
		t.Fatal("ungültige Uhrzeit angenommen")
	}
	wantRedirect(t, c.do("POST", "/updates/luecke", url.Values{"csrf": {c.csrf("/updates")}, "an": {"ja"}}), "/updates")
	// Nach frischer Bestätigung: Sofortinstallation startet den festen Auftrag.
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/konto")
	wantRedirect(t, c.do("POST", "/updates/sofort", url.Values{"csrf": {c.csrf("/updates")}}), "/updates")
	gestartet := false
	for i, op := range u.br.ops {
		if op == "job.starten" {
			if m, ok := u.br.args[i].(map[string]string); ok && m["art"] == "update-sofort" {
				gestartet = true
			}
		}
	}
	if !gestartet {
		t.Fatal("update-sofort nicht gestartet", u.br.ops)
	}
}
