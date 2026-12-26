package verwaltung

import (
	"bytes"
	"context"
	"encoding/json"
	"html"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/gps"
)

// direkteOrtung verbindet die Oberfläche im Test ohne Socket mit dem Dienst.
type direkteOrtung struct {
	*gps.Ortung
	sp *gps.Speicher
}

func (d direkteOrtung) Anlegen(ctx context.Context, name string) (gps.Neu, error) {
	g, pw, err := d.sp.Anlegen(ctx, name)
	return gps.Neu{Geraet: g, Passwort: pw}, err
}
func (d direkteOrtung) NeuesPasswort(ctx context.Context, id string) (gps.Neu, error) {
	g, pw, err := d.sp.NeuesPasswort(ctx, id)
	return gps.Neu{Geraet: g, Passwort: pw}, err
}
func (d direkteOrtung) Aendern(ctx context.Context, aktion, id, name string) error {
	switch aktion {
	case "umbenennen":
		return d.sp.Umbenennen(ctx, id, name)
	case "sperren", "entsperren":
		return d.sp.Sperren(ctx, id, aktion == "sperren")
	case "loeschen":
		return d.sp.Loeschen(ctx, id)
	}
	return &gps.Fehler{Meldung: "Unbekannte Aktion."}
}
func (d direkteOrtung) Freigeben(ctx context.Context, id string, h int) (gps.Freigabe, error) {
	return d.sp.Freigeben(ctx, id, h)
}
func (d direkteOrtung) Beenden(ctx context.Context, tok string) error { return d.sp.Beenden(ctx, tok) }
func (d direkteOrtung) Kachel(_ context.Context, _, _, _ string, w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}

func gpsUmgebung(t *testing.T) (*umgebung, direkteOrtung) {
	u := neueUmgebung(t, DienstGPS)
	sp, err := gps.SpeicherOeffnen(filepath.Join(t.TempDir(), "o.db"), bytes.Repeat([]byte{1}, 32), u.uhr.now)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sp.Schliessen() })
	d := direkteOrtung{gps.NeueOrtung(sp, "/gibt/es/nicht", t.Logf), sp}
	u.s.cfg.Ortung = d
	return u, d
}

func TestGPS(t *testing.T) {
	u, d := gpsUmgebung(t)
	if u.s.host != "gps.familie.test" {
		t.Fatal(u.s.host)
	}
	c, ctx := u.client(), context.Background()
	// Ohne Anmeldung: Seiten leiten um, Abfragen antworten 401, nichts verrät Daten.
	for _, p := range []string{"/", "/geraeteliste"} {
		wantRedirect(t, c.do("GET", p, nil), "/anmelden")
	}
	for _, p := range []string{"/stand", "/verlauf/0011223344556677", "/kachel/1/1/1"} {
		if w := c.do("GET", p, nil); w.Code != 401 {
			t.Error(p, w.Code)
		}
	}
	c.einrichten(neuPW)
	c.do("GET", "/einrichtung/codes", nil)
	if w := c.do("GET", "/", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "Noch kein Gerät") || w.Header().Get("Content-Security-Policy") != gps.CSP {
		t.Fatal(w.Code, w.Body.String())
	}
	w := c.do("POST", "/geraeteliste/neu", url.Values{"csrf": {c.csrf("/geraeteliste")}, "name": {"Annas Handy"}})
	b := w.Body.String()
	if w.Code != 200 || !strings.Contains(b, "https://gps.familie.test/pub") || !strings.Contains(b, "<code>annas-handy</code>") || !strings.Contains(b, "F-Droid") {
		t.Fatal(w.Code, b)
	}
	st, _ := d.Stand(ctx)
	id := st.Geraete[0].ID
	// Das Passwort steht nur dieses eine Mal da.
	pw := strings.Split(strings.Split(b, `Passwort</th><td><code class="umbruch">`)[1], "<")[0]
	if ok := func() bool { _, _, ok := d.sp.Anmelden("annas-handy", pw); return ok }(); !ok {
		t.Error("angezeigtes Passwort gilt nicht")
	}
	// Knopf und QR-Code tragen genau diese Zugangsdaten; nichts davon wird
	// zwischengespeichert.
	link := gps.AppLink("https://gps.familie.test/pub", "annas-handy", pw)
	if h := w.Header().Get("Cache-Control"); !strings.Contains(b, `href="`+html.EscapeString(link)+`"`) || !strings.Contains(b, string(qrSVG(link, "QR-Code zum Einrichten von OwnTracks"))) || !strings.Contains(h, "no-store") {
		t.Error("Knopf oder QR-Code fehlt:", h, b)
	}
	if strings.Contains(c.do("GET", "/geraeteliste", nil).Body.String(), pw) {
		t.Error("Passwort erneut sichtbar")
	}
	d.sp.Melden(ctx, id, gps.Punkt{Zeit: u.uhr.now().Unix() - 60, Lat: 48.85, Lon: 2.35, Genau: 10, Akku: 77})
	b = c.do("GET", "/", nil).Body.String()
	for _, s := range []string{"Annas Handy", "77 %", "openstreetmap.org/?mlat=48.850000&amp;mlon=2.350000", `data-geraet="` + id + `"`, `src="/karte/karte.js"`, "noch nicht geladen"} {
		if !strings.Contains(b, s) {
			t.Errorf("%q fehlt", s)
		}
	}
	var s gps.Stand
	if w = c.do("GET", "/stand", nil); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &s) != nil || s.Geraete[0].Ort.Lat != 48.85 {
		t.Error(w.Code, w.Body.String())
	}
	if w = c.do("GET", "/verlauf/"+id, nil); w.Code != 200 || !strings.Contains(w.Body.String(), "48.85") {
		t.Error(w.Code, w.Body.String())
	}
	if w = c.do("GET", "/kachel/1/1/1", nil); w.Code != 204 {
		t.Error(w.Code)
	}
	// Freigabelink.
	post := func(p string, f url.Values, seite string) string {
		t.Helper()
		f.Set("csrf", c.csrf(seite))
		w := c.do("POST", p, f)
		if w.Code != 303 {
			t.Fatal(p, w.Code, w.Body.String())
		}
		return c.do("GET", seite, nil).Body.String()
	}
	if b = post("/links/neu", url.Values{"geraet": {id}, "stunden": {"7"}}, "/"); !strings.Contains(b, "4, 8, 12 oder 24") {
		t.Error("Laufzeit")
	}
	b = post("/links/neu", url.Values{"geraet": {id}, "stunden": {"4"}}, "/")
	st, _ = d.Stand(ctx)
	if len(st.Freigaben) != 1 || !strings.Contains(b, "https://gps.familie.test/ort/"+st.Freigaben[0].Token) {
		t.Fatal(b)
	}
	// Vor dem Kopieren steht, was der Link zeigt (Prüfung v2.6, M02).
	for _, s := range []string{"<strong>Live-Standort von Annas Handy</strong> bis ", "auch jede neue Position", "vorzeitig beenden", "Link beenden"} {
		if !strings.Contains(b, s) {
			t.Errorf("%q fehlt", s)
		}
	}
	if w = c.do("GET", "/stand", nil); strings.Contains(w.Body.String(), st.Freigaben[0].Token) {
		t.Error("Token in der Abfrage")
	}
	if b = post("/links/beenden", url.Values{"token": {st.Freigaben[0].Token}}, "/"); !strings.Contains(b, "beendet") || strings.Contains(b, "/ort/") {
		t.Error("Beenden")
	}
	// Geräte ändern.
	pf := "/geraeteliste/" + id
	if b = post(pf, url.Values{"aktion": {"umbenennen"}, "name": {"Anna"}}, "/geraeteliste"); !strings.Contains(b, "<h2>Anna</h2>") {
		t.Error("Umbenennen")
	}
	if b = post(pf, url.Values{"aktion": {"sperren"}}, "/geraeteliste"); !strings.Contains(b, "Wieder einschalten") {
		t.Error("Anhalten")
	}
	post(pf, url.Values{"aktion": {"entsperren"}}, "/geraeteliste")
	if w = c.do("POST", pf, url.Values{"csrf": {c.csrf("/geraeteliste")}, "aktion": {"passwort"}}); w.Code != 200 || !strings.Contains(w.Body.String(), "Neues Passwort für Anna") {
		t.Error(w.Code)
	}
	if b = post(pf, url.Values{"aktion": {"loeschen"}}, "/geraeteliste"); !strings.Contains(b, "Bitte bestätigen") {
		t.Error("Löschen ohne Häkchen")
	}
	if b = post(pf, url.Values{"aktion": {"loeschen"}, "verstanden": {"ja"}}, "/geraeteliste"); !strings.Contains(b, "gelöscht") {
		t.Error("Löschen")
	}
	if b = post(pf, url.Values{"aktion": {"sperren"}}, "/geraeteliste"); !strings.Contains(b, "gibt es nicht mehr") {
		t.Error("unbekanntes Gerät")
	}
	// Ohne CSRF-Token geht nichts.
	if w = c.do("POST", "/geraeteliste/neu", url.Values{"name": {"X"}}); w.Code != 403 {
		t.Error(w.Code)
	}
	// Eine offene Karte hält die Sitzung nicht am Leben.
	for range 4 {
		u.uhr.t = u.uhr.t.Add(9 * time.Minute)
		w = c.do("GET", "/stand", nil)
	}
	if w.Code != 401 {
		t.Error("Abfragen verlängern die Sitzung", w.Code)
	}
}

// TestGPSNurGPS: Die Seiten antworten auf keinem anderen Zugang, und die
// Adminseite nicht unter gps.
func TestGPSNurGPS(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	c.einrichten(neuPW)
	c.do("GET", "/einrichtung/codes", nil)
	for _, p := range []string{"/geraeteliste", "/stand", "/verlauf/0011223344556677", "/kachel/1/1/1"} {
		if w := c.do("GET", p, nil); w.Code != 404 {
			t.Error(p, w.Code)
		}
	}
	u2, _ := gpsUmgebung(t)
	c2 := u2.client()
	c2.einrichten(neuPW)
	c2.do("GET", "/einrichtung/codes", nil)
	if w := c2.do("GET", "/gps", nil); w.Code != 404 {
		t.Error("/gps unter gps.", w.Code)
	}
}

func TestGPSKomponente(t *testing.T) {
	u := neueUmgebung(t, "admin")
	u.br.daten = map[string]any{"gps.status": map[string]any{"gewaehlt": false, "ipv4": "198.51.100.10",
		"pruefung": map[string]any{"aktiv": false, "geprueft": 1, "zertifikat": false, "grund": "Der DNS-Eintrag fehlt."}}}
	c := u.client()
	c.einrichten(neuPW)
	c.do("GET", "/einrichtung/codes", nil)
	b := c.do("GET", "/gps", nil).Body.String()
	for _, s := range []string{"GPS wählen", "Der DNS-Eintrag fehlt.", "198.51.100.10", "account-reset gps", "1,5 GB"} {
		if !strings.Contains(b, s) {
			t.Errorf("%q fehlt in %s", s, b)
		}
	}
	wantRedirect(t, c.do("POST", "/gps", url.Values{"csrf": {c.csrf("/gps")}, "aktion": {"waehlen"}}), "/gps")
	if a, ok := letzteOp(u, "job.starten"); !ok || a.(map[string]string)["art"] != "gps-anwahl" {
		t.Error(a)
	}
	u.br.daten["gps.status"] = map[string]any{"gewaehlt": true, "ortung": "active", "karte": false, "pruefung": map[string]any{"aktiv": true, "geprueft": 1, "zertifikat": true}}
	b = c.do("GET", "/gps", nil).Body.String()
	for _, s := range []string{"Ortungsdienst läuft", "noch nicht geladen", "Karte jetzt laden", "GPS abwählen", "Zertifikat gültig"} {
		if !strings.Contains(b, s) {
			t.Errorf("%q fehlt", s)
		}
	}
	c.do("POST", "/gps", url.Values{"csrf": {c.csrf("/gps")}, "aktion": {"abwaehlen"}})
	if a, _ := letzteOp(u, "job.starten"); a.(map[string]string)["art"] == "gps-abwahl" {
		t.Error("Abwahl ohne Häkchen")
	}
	if w := c.do("POST", "/gps", url.Values{"csrf": {c.csrf("/gps")}, "aktion": {"x"}}); w.Code != 400 {
		t.Error(w.Code)
	}
	u.uhr.t = u.uhr.t.Add(6 * time.Minute)
	wantRedirect(t, c.do("POST", "/gps", url.Values{"csrf": {c.csrf("/gps")}, "aktion": {"abwaehlen"}, "verstanden": {"ja"}}), "/bestaetigen")
}
