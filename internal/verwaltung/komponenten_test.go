package verwaltung

// T54: Etherpad wieder wählen und Nextcloud-Speicher vergrößern aus dem
// Adminbereich (SPEC.md 3.3.1, 10.3).

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func letzteOp(u *umgebung, op string) (any, bool) {
	for i := len(u.br.ops) - 1; i >= 0; i-- {
		if u.br.ops[i] == op {
			return u.br.args[i], true
		}
	}
	return nil, false
}

func TestEtherpadWiederWaehlen(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	seed, _ := c.einrichten(neuPW)
	u.uhr.add(6 * time.Minute)
	u.br.daten = map[string]any{"etherpad.status": map[string]any{"installiert": false}, "job.starten": map[string]any{"id": 4}}
	b := c.do("GET", "/etherpad", nil).Body.String()
	for _, want := range []string{"Etherpad wieder wählen", "pad.familie.test", `action="/etherpad/waehlen"`} {
		if !strings.Contains(b, want) {
			t.Errorf("fehlt %q", want)
		}
	}
	// Ohne Häkchen kein Auftrag, ohne frische Bestätigung erst bestätigen.
	wantRedirect(t, c.do("POST", "/etherpad/waehlen", url.Values{"csrf": {c.csrf("/etherpad")}}), "/etherpad")
	wantRedirect(t, c.do("POST", "/etherpad/waehlen", url.Values{"csrf": {c.csrf("/etherpad")}, "dns": {"ja"}}), "/bestaetigen")
	if _, ok := letzteOp(u, "job.starten"); ok {
		t.Fatal("Auftrag ohne Bestätigung gestartet")
	}
	if w := c.do("POST", "/etherpad/waehlen", url.Values{"dns": {"ja"}}); w.Code < 400 {
		t.Errorf("ohne CSRF: %d", w.Code)
	}
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/etherpad")
	wantRedirect(t, c.do("POST", "/etherpad/waehlen", url.Values{"csrf": {c.csrf("/etherpad")}, "dns": {"ja"}}), "/etherpad")
	if a, ok := letzteOp(u, "job.starten"); !ok || a.(map[string]string)["art"] != "etherpad-anwahl" {
		t.Fatalf("Auftrag %v", a)
	}
	// Laufender Auftrag: Hinweis, kein zweites Formular, Seite lädt neu.
	u.br.daten["etherpad.status"] = map[string]any{"installiert": false, "anwahl": map[string]any{"id": 4, "zustand": "running"}}
	b = c.do("GET", "/etherpad", nil).Body.String()
	if !strings.Contains(b, "wird eingerichtet") || strings.Contains(b, `action="/etherpad/waehlen"`) || !strings.Contains(b, "refresh") {
		t.Errorf("laufender Auftrag:\n%s", b)
	}
	// Gescheiterte Vorprüfung: Befunde im Klartext, Formular wieder da.
	u.br.daten["etherpad.status"] = map[string]any{"installiert": false, "anwahl": map[string]any{"id": 4, "zustand": "failed",
		"fehlercode": "ETHERPAD_VORPRUEFUNG", "ergebnis": `{"befunde":["[FEHLER] pad.familie.test zeigt auf diesen Server (Code DNS_A)","Beobachtet: kein A-Eintrag"]}`}}
	b = c.do("GET", "/etherpad", nil).Body.String()
	for _, want := range []string{"Vorprüfung ist nicht bestanden", "kein A-Eintrag", `action="/etherpad/waehlen"`} {
		if !strings.Contains(b, want) {
			t.Errorf("fehlt %q", want)
		}
	}
	// Mailbereich kennt die Aktion nicht.
	m := neueUmgebung(t, "mail")
	mc := m.client()
	mc.einrichten(neuPW)
	if w := mc.do("POST", "/etherpad/waehlen", url.Values{"csrf": {mc.csrf("/konto")}, "dns": {"ja"}}); w.Code != http.StatusNotFound {
		t.Fatal("aus dem Mailbereich wählbar", w.Code)
	}
}

func TestNextcloudVergroessern(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	seed, _ := c.einrichten(neuPW)
	u.uhr.add(6 * time.Minute)
	const gb = 1_000_000_000
	status := func(extra map[string]any) map[string]any {
		m := map[string]any{"installiert": true, "eingehaengt": true, "volume_vollstaendig": true, "frei": 15 * gb, "gesamt": 20 * gb,
			"vergroesserung": map[string]any{"groesse": 20 * gb, "frei": 60 * gb, "rest_min": 25 * gb, "max_gb": 35, "empfohlen_gb": 30, "grund": ""}}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	u.br.daten = map[string]any{"nextcloud.status": status(nil), "nextcloud.vergroessern": map[string]any{"id": 7}}
	b := c.do("GET", "/nextcloud", nil).Body.String()
	for _, want := range []string{"Speicher vergrößern", "20,0 GB", "25,0 GB", `max="35"`, `value="30"`, "Verkleinern ist später nicht möglich"} {
		if !strings.Contains(b, want) {
			t.Errorf("fehlt %q", want)
		}
	}
	post := func(werte ...string) *http.Response {
		v := url.Values{"csrf": {c.csrf("/nextcloud")}}
		for i := 0; i+1 < len(werte); i += 2 {
			v.Set(werte[i], werte[i+1])
		}
		return c.do("POST", "/nextcloud/vergroessern", v).Result()
	}
	// Ungültige Eingaben und fehlendes Häkchen starten nichts.
	for _, f := range [][]string{{"gb", "36", "verstanden", "ja"}, {"gb", "0", "verstanden", "ja"}, {"gb", "x", "verstanden", "ja"}, {"gb", "5"}} {
		if r := post(f...); r.StatusCode != http.StatusSeeOther && r.StatusCode != http.StatusFound {
			t.Errorf("%v: %d", f, r.StatusCode)
		}
	}
	if r := post("gb", "5", "verstanden", "ja"); r.Header.Get("Location") != "/bestaetigen" {
		t.Errorf("ohne frische Bestätigung: %s", r.Header.Get("Location"))
	}
	if a, ok := letzteOp(u, "nextcloud.vergroessern"); ok {
		t.Fatalf("Vergrößerung ohne gültige Eingabe gestartet: %v", a)
	}
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/nextcloud")
	if r := post("gb", "5", "verstanden", "ja"); r.Header.Get("Location") != "/nextcloud#speicher" {
		t.Errorf("Weiterleitung %s", r.Header.Get("Location"))
	}
	if a, ok := letzteOp(u, "nextcloud.vergroessern"); !ok || fmt.Sprint(a) != "map[gb:5]" {
		t.Fatalf("Brokerargumente %v", a)
	}
	// Kein Platz: Grund statt Formular.
	u.br.daten["nextcloud.status"] = status(map[string]any{"vergroesserung": map[string]any{"groesse": 20 * gb, "frei": 26 * gb, "rest_min": 25 * gb, "grund": "Vergrößere zuerst die Festplatte beim Serveranbieter."}})
	b = c.do("GET", "/nextcloud", nil).Body.String()
	if !strings.Contains(b, "Vergrößere zuerst die Festplatte") || strings.Contains(b, `action="/nextcloud/vergroessern"`) {
		t.Errorf("ohne Platz:\n%s", b)
	}
	// Laufender und erfolgreicher Auftrag.
	u.br.daten["nextcloud.status"] = status(map[string]any{"vergroesserung_auftrag": map[string]any{"id": 7, "zustand": "running"}})
	b = c.do("GET", "/nextcloud", nil).Body.String()
	if !strings.Contains(b, "wird vergrößert") || strings.Contains(b, `action="/nextcloud/vergroessern"`) {
		t.Errorf("laufender Auftrag:\n%s", b)
	}
	u.br.daten["nextcloud.status"] = status(map[string]any{"vergroesserung_auftrag": map[string]any{"id": 7, "zustand": "succeeded", "beendet": u.uhr.now().Unix(),
		"ergebnis": fmt.Sprintf(`{"vorher":%d,"nachher":%d}`, 20*gb, 25*gb)}})
	if b = c.do("GET", "/nextcloud", nil).Body.String(); !strings.Contains(b, "von 20,0 GB auf 25,0 GB") {
		t.Errorf("Ergebnis fehlt:\n%s", b)
	}
	m := neueUmgebung(t, "mail")
	mc := m.client()
	mc.einrichten(neuPW)
	if w := mc.do("POST", "/nextcloud/vergroessern", url.Values{"csrf": {mc.csrf("/konto")}, "gb": {"5"}, "verstanden": {"ja"}}); w.Code != http.StatusNotFound {
		t.Fatal("aus dem Mailbereich auslösbar", w.Code)
	}
}
