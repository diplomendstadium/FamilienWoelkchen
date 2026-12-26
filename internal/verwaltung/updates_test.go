package verwaltung

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
)

func updatesStatus(lueckeZustand string) map[string]any {
	return map[string]any{
		"testbuild": true, "verzoegerung_tage": 3, "uhrzeit": "04:00", "luecke_aktiv": true,
		"stand": map[string]any{"installiert": "v0.1", "installiert_veroeffentlicht": 1764475200, "hoechste": "v0.3",
			"letzte_pruefung": 1764475200, "letzter_zustand": "ok"},
		"kandidaten": []map[string]any{{"version": "v0.3", "veroeffentlicht": 1, "erstmals_geprueft": 1764475200}},
		"termin":     map[string]any{"version": "v0.3", "zeit": 1764734400, "obergrenze": false},
		"luecke": map[string]any{"geprueft": 1764475200, "stand": map[string]any{"kandidat": "v0.3", "geprueft": true}, "ergebnisse": []map[string]any{
			{"ecosystem": "Go", "name": "golang.org/x/net", "version": "0.1.0", "zustand": lueckeZustand, "ids": []string{"GO-2024-0001"}, "schwere": "hoch",
				"komponente": "alle eigenen Dienste (Go-Netzwerk-Ergänzungen)", "ungenutzt": []string{"GO-2024-0009"}},
			{"ecosystem": "npm", "name": "basic-ftp", "version": "5.3.1", "zustand": lueckeZustand, "ids": []string{"GHSA-5pm8-86m8-9m6r"}, "schwere": "hoch",
				"komponente": "Etherpad (Pads)", "behoben_in": "v0.3"}}},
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
		"GO-2024-0001", "2 Bestandteile betroffen", "osv.dev", "Jetzt prüfen und installieren",
		"<td>Etherpad (Pads)</td><td>basic-ftp 5.3.1</td>", "Update auf dem Server</span>", "Die bereitliegende Freigabe v0.3 enthält eine nicht betroffene Fassung",
		"<td>alle eigenen Dienste (Go-Netzwerk-Ergänzungen)</td>", "neue Version nötig</span>", "Auch die bereitliegende Freigabe v0.3 enthält diesen Stand",
		"Funde in nicht enthaltenen Programmteilen (1)", "GO-2024-0009"} {
		if !strings.Contains(b, want) {
			t.Errorf("fehlt: %q", want)
		}
	}
	// Behebbare Funde stehen zuerst.
	if strings.Index(b, "basic-ftp 5.3.1") > strings.Index(b, "golang.org/x/net 0.1.0") {
		t.Error("per Update behebbarer Fund nicht zuerst")
	}
	// Ein Fehler im Abgleich ist nie eine Entwarnung.
	u.br.daten["status.updates"] = updatesStatus("fehler")
	if b := c.do("GET", "/updates", nil).Body.String(); !strings.Contains(b, "keine Entwarnung") || strings.Contains(b, "keine bekannte Lücke") {
		t.Fatal("Fehler als Entwarnung dargestellt")
	}
	// Ein zurückgestelltes Update nennt Grund und fehlenden Platz.
	st := updatesStatus("betroffen")
	st["job_update-sofort"] = map[string]any{"id": 9, "art": "update-sofort", "zustand": "succeeded", "erstellt": 1,
		"ergebnis": `{"u1":{"zustand":"zurueckgestellt","version":"v0.3","grund":"platz","frei":5000000000,"noetig":6442450944}}`}
	u.br.daten["status.updates"] = st
	if b := c.do("GET", "/updates", nil).Body.String(); !strings.Contains(b, "zurückgestellt (v0.3): nicht genug freier Platz, frei 5,0 GB, nötig 6,4 GB") {
		t.Error("Grund oder Platz fehlt")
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
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/updates")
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

// Laufendes Update (SPEC.md 18.4): Die Seite aktualisiert sich per Skript
// und lädt sich nur ohne Skript neu; /updates/stand liefert den Stand als
// JSON und ohne Anmeldung 401 statt einer Weiterleitung.
func TestUpdatesLaufendeAnzeige(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	c.einrichten(neuPW)
	st := updatesStatus("keine")
	jetzt := u.uhr.now().Unix()
	st["job_wartung"] = map[string]any{"id": 7, "art": "wartung", "zustand": job.Running, "schritt": job.WSCheckpoint,
		"fortschritt": 285, "erstellt": jetzt - 60, "herzschlag": jetzt}
	u.br.daten = map[string]any{"status.updates": st}

	w := c.do("GET", "/updates", nil)
	b := w.Body.String()
	if csp := w.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") || !strings.Contains(csp, "connect-src 'self'") || strings.Contains(csp, "unsafe") {
		t.Errorf("CSP: %s", csp)
	}
	for _, want := range []string{`<script src="/updates.js" defer></script>`, `<noscript><meta http-equiv="refresh" content="5"></noscript>`,
		`id="update-schritt">Schritt 3 von 7: Wartungscheckpoint`, "bis zur Prüfung des Ergebnisses angehalten", "sudo familienwoelkchen update"} {
		if !strings.Contains(b, want) {
			t.Errorf("Seite ohne %q", want)
		}
	}
	if strings.Contains(strings.ReplaceAll(b, `<noscript><meta http-equiv="refresh" content="5"></noscript>`, ""), `http-equiv="refresh"`) {
		t.Error("Neuladen auch mit Skript")
	}
	js := c.do("GET", "/updates.js", nil)
	if js.Code != http.StatusOK || !strings.Contains(js.Header().Get("Content-Type"), "javascript") || !strings.Contains(js.Body.String(), "/updates/stand") {
		t.Fatalf("updates.js: %d", js.Code)
	}

	w = c.do("GET", "/updates/stand", nil)
	var stand struct {
		Laeuft        bool   `json:"laeuft"`
		Schritt       string `json:"schritt"`
		Prozent       int    `json:"prozent"`
		Unterbrechung string `json:"unterbrechung"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &stand); err != nil || w.Code != 200 || !stand.Laeuft || stand.Prozent != 28 ||
		stand.Schritt != "Schritt 3 von 7: Wartungscheckpoint" || stand.Unterbrechung == "" {
		t.Fatalf("Stand %d %+v %v", w.Code, stand, err)
	}
	if strings.Contains(w.Body.String(), "v0.") {
		t.Error("Stand nennt Versionen")
	}
	// Ohne Anmeldung (etwa nach dem Neustart der Verwaltung): 401.
	if w := u.client().do("GET", "/updates/stand", nil); w.Code != http.StatusUnauthorized || w.Header().Get("Location") != "" {
		t.Errorf("ohne Anmeldung: %d", w.Code)
	}
	// Fertig mit Neustart: Ergebnis und Hinweis, kein Skript, kein Neuladen.
	st["job_wartung"] = map[string]any{"id": 7, "art": "wartung", "zustand": job.Succeeded, "erstellt": jetzt - 60, "beendet": jetzt,
		"ergebnis": `{"U1":{"Zustand":"installiert","Version":"v0.3"},"Neustart":true}`}
	b = c.do("GET", "/updates", nil).Body.String()
	if !strings.Contains(b, "startet eine Minute nach dem Lauf einmal neu") || strings.Contains(b, "updates.js") || strings.Contains(b, "refresh") {
		t.Errorf("nach dem Lauf:\n%s", b)
	}
	if json.Unmarshal(c.do("GET", "/updates/stand", nil).Body.Bytes(), &stand) != nil || stand.Laeuft {
		t.Error("Stand nach dem Lauf")
	}
	// Auf anderen Oberflächen gibt es weder Skript noch Stand.
	m := neueUmgebung(t, "mail").client()
	if m.do("GET", "/updates.js", nil).Code != http.StatusNotFound {
		t.Error("updates.js auf der Mailoberfläche")
	}
}
