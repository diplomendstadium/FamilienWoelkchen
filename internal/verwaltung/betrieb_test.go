package verwaltung

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func betriebStatus(selbsttest map[string]any) map[string]any {
	return map[string]any{
		"metrik":           map[string]any{"cpu": 230, "ram": 910, "messzeit": 7200, "zeitraum": 9000, "luecke": 1800, "erste": 1764500000},
		"platte":           map[string]any{"stufe": "D1", "grund": "platz", "seit": 1764500000, "frei": 3 << 30, "gesamt": 40 << 30, "inoden_frei": 1000000, "inoden_gesamt": 2000000},
		"diagnose":         map[string]any{"aktiv": true, "dienst": "caddy", "seit": 1764500000},
		"benachrichtigung": map[string]any{"weg": "Es gibt noch kein Sammelpostfach.", "offen": 2, "arten": map[string]bool{"sicherheit": true, "platte": false}},
		"selbsttest":       selbsttest,
	}
}

func TestAdminBetriebsseiten(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	c.einrichten(neuPW)
	u.br.daten = map[string]any{"status.betrieb": betriebStatus(map[string]any{
		"id": 7, "art": "selbsttest", "zustand": "running", "schritt": 1, "fortschritt": 250,
		"erstellt": u.uhr.now().Unix() - 60, "gestartet": u.uhr.now().Unix() - 60, "herzschlag": u.uhr.now().Unix() - 40,
	})}
	body := c.do("GET", "/", nil).Body.String()
	for _, want := range []string{"CPU, Mittel 7 Tage", "23 %", "91 % – sehr hoch", "30 Minuten ohne Messwerte",
		"Festplattenschutz Stufe D1 (geschützt)", "Live-Diagnose läuft", "kein Sammelpostfach", `stroke-dasharray="23 100"`} {
		if !strings.Contains(body, want) {
			t.Errorf("Übersicht ohne %q", want)
		}
	}
	// Laufender Selbsttest: begrenztes Polling und Hinweis ohne Rückmeldung (40 s ohne Herzschlag).
	w := c.do("GET", "/selbsttest", nil)
	b := w.Body.String()
	if !strings.Contains(b, `http-equiv="refresh" content="3"`) || !strings.Contains(b, "keine Rückmeldung") || !strings.Contains(b, "Schritt 2 von 4") {
		t.Fatalf("%s", b)
	}
	// Abbrechen und Starten gehen über feste Brokeroperationen.
	c.do("POST", "/selbsttest/abbrechen", url.Values{"csrf": {c.csrf("/selbsttest")}, "id": {"7"}})
	c.do("POST", "/selbsttest", url.Values{"csrf": {c.csrf("/selbsttest")}})
	seen := map[string]bool{}
	for _, op := range u.br.ops {
		seen[op] = true
	}
	if !seen["job.abbrechen"] || !seen["job.starten"] {
		t.Fatal(u.br.ops)
	}
	// Abgeschlossener Selbsttest zeigt Ergebnisse, Probleme zuerst.
	u.br.daten["status.betrieb"] = betriebStatus(map[string]any{"id": 8, "art": "selbsttest", "zustand": "succeeded", "erstellt": 1764500000,
		"ergebnis": `{"pruefungen":[{"bereich":"SSH","titel":"A","status":"ok","text":"gut"},{"bereich":"HTTPS","titel":"B","status":"problem","text":"<script>x</script>","schritt":"tun"}]}`})
	b = c.do("GET", "/selbsttest", nil).Body.String()
	if strings.Contains(b, "http-equiv") || strings.Index(b, ">B<") > strings.Index(b, ">A<") || strings.Contains(b, "<script>") || !strings.Contains(b, "1 in Ordnung, 0 Hinweise, 1 Probleme") {
		t.Fatalf("%s", b)
	}
	// Als behoben markieren: nur mit CSRF.
	w = c.do("POST", "/ereignis/behoben", url.Values{"code": {"DIENST_AUSGEFALLEN"}, "komponente": {"system"}, "param": {"caddy"}})
	if w.Code != http.StatusForbidden {
		t.Fatal("ohne CSRF angenommen", w.Code)
	}
	wantRedirect(t, c.do("POST", "/ereignis/behoben", url.Values{"csrf": {c.csrf("/")}, "code": {"DIENST_AUSGEFALLEN"}, "komponente": {"system"}, "param": {"caddy"}}), "/")
	// Benachrichtigungen: Sicherheitsereignisse nicht abschaltbar, andere schon.
	b = c.do("GET", "/benachrichtigungen", nil).Body.String()
	if !strings.Contains(b, "immer an") || !strings.Contains(b, "Einschalten") {
		t.Fatalf("%s", b)
	}
	if w := c.do("POST", "/benachrichtigungen", url.Values{"csrf": {c.csrf("/benachrichtigungen")}, "art": {"sicherheit"}, "an": {"nein"}}); w.Code != http.StatusBadRequest {
		t.Fatal("Sicherheitsereignisse abschaltbar", w.Code)
	}
	wantRedirect(t, c.do("POST", "/benachrichtigungen", url.Values{"csrf": {c.csrf("/benachrichtigungen")}, "art": {"platte"}, "an": {"ja"}}), "/benachrichtigungen")
	if w := c.do("POST", "/benachrichtigungen", url.Values{"csrf": {c.csrf("/benachrichtigungen")}, "art": {"platte"}, "an": {"ja"}, "extra": {"1"}}); w.Code != http.StatusBadRequest {
		t.Fatal("Zusatzfeld angenommen")
	}
}

func TestBetriebsseitenNurImAdminbereich(t *testing.T) {
	u := neueUmgebung(t, "mail")
	c := u.client()
	c.einrichten(neuPW)
	for _, p := range []string{"/selbsttest", "/benachrichtigungen"} {
		if w := c.do("GET", p, nil); w.Code != http.StatusNotFound {
			t.Errorf("%s im Mailbereich: %d", p, w.Code)
		}
	}
	if w := c.do("POST", "/selbsttest", url.Values{"csrf": {c.csrf("/konto")}}); w.Code != http.StatusNotFound {
		t.Error("Selbsttest aus dem Mailbereich startbar")
	}
	for _, op := range u.br.ops {
		if op == "job.starten" || op == "status.betrieb" {
			t.Fatal("Mailbereich ruft", op)
		}
	}
	// Ohne Anmeldung keine Betriebsseite.
	a := neueUmgebung(t, "admin")
	if w := a.client().do("GET", "/selbsttest", nil); w.Code != http.StatusSeeOther {
		t.Fatal("ohne Anmeldung", w.Code)
	}
}
