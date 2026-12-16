package verwaltung

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
)

type fakeOnions struct{ n map[string]string }

func (f *fakeOnions) Anlegen(_ context.Context, id string) (string, error) {
	k, _ := tordateien.NeuerOnionSchluessel(nil)
	f.n[id] = k.Adresse
	return k.Adresse, nil
}
func (f *fakeOnions) Entfernen(_ context.Context, id string) error { delete(f.n, id); return nil }
func (f *fakeOnions) Liste(context.Context) ([]string, error) {
	var l []string
	for id := range f.n {
		l = append(l, id)
	}
	return l, nil
}

func (c *client) roh(method, path, typ string, body []byte, kopf map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "https://"+c.u.s.host+path, bytes.NewReader(body))
	r.Host = c.u.s.host
	r.Header.Set("Origin", c.u.s.origin)
	r.Header.Set("Content-Type", typ)
	r.Header.Set(ClientIPHeader, c.ip)
	for k, v := range kopf {
		r.Header.Set(k, v)
	}
	for k, v := range c.cookies {
		r.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	w := httptest.NewRecorder()
	c.u.s.Handler().ServeHTTP(w, r)
	return w
}

func TestTorDateien(t *testing.T) {
	u := neueUmgebung(t, DienstTorDateien)
	if u.s.host != "tor.familie.test" {
		t.Fatal(u.s.host)
	}
	dir := t.TempDir()
	on := &fakeOnions{n: map[string]string{}}
	a, err := tordateien.Oeffnen(tordateien.Optionen{DB: filepath.Join(dir, "f.db"), Dir: dir, Onions: on,
		Platz: func() (uint64, uint64, error) { return 900_000_000, 1_000_000_000, nil }})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Schliessen()
	u.s.cfg.TorAblage = a
	c := u.client()
	c.einrichten(neuPW)
	c.do("GET", "/einrichtung/codes", nil)
	w := c.do("GET", "/", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Noch keine Freigaben") || !strings.Contains(w.Body.String(), "900 MB von 1,00 GB frei") {
		t.Fatal(w.Code, firstLine(w.Body.String()))
	}
	w = c.do("GET", "/neu", nil)
	if !strings.Contains(w.Header().Get("Content-Security-Policy"), "script-src 'self'") || !strings.Contains(w.Body.String(), `src="/age.js"`) ||
		!strings.Contains(w.Body.String(), `data-max-teil="8388608"`) {
		t.Fatal(w.Body.String())
	}
	csrf := hiddenRe.FindStringSubmatch(w.Body.String())[1]
	b, _ := os.ReadFile("../tordateien/testdata/probe.age")
	f := url.Values{"csrf": {csrf}, "tage": {"3"}, "grenze": {"10"}, "groesse": {strconv.Itoa(len(b))}, "notiz": {"Steuer 2026"}}
	w = c.do("POST", "/freigaben/neu", f)
	var antwort struct {
		OK      bool
		Meldung string
		Daten   map[string]any
	}
	json.Unmarshal(w.Body.Bytes(), &antwort)
	id, _ := antwort.Daten["id"].(string)
	if !antwort.OK || !tordateien.GueltigeID(id) {
		t.Fatal(w.Code, w.Body.String())
	}
	// Teile nur mit Token im Kopf und als octet-stream.
	if w := c.roh("POST", "/freigaben/"+id+"/teil?ab=0", "application/octet-stream", b, nil); w.Code != http.StatusForbidden {
		t.Fatal(w.Code)
	}
	if w := c.roh("POST", "/freigaben/"+id+"/teil?ab=0", "text/plain", b, map[string]string{"X-FW-CSRF": csrf}); w.Code != http.StatusUnsupportedMediaType {
		t.Fatal(w.Code)
	}
	if w := c.roh("POST", "/freigaben/"+id+"/teil?ab=0", "application/octet-stream", b[:30000], map[string]string{"X-FW-CSRF": csrf}); w.Code != 200 || !strings.Contains(w.Body.String(), `"hochgeladen":30000`) {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := c.roh("POST", "/freigaben/"+id+"/teil?ab=30000", "application/octet-stream", b[30000:], map[string]string{"X-FW-CSRF": csrf}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = c.do("POST", "/freigaben/"+id+"/fertig", url.Values{"csrf": {csrf}})
	m := regexp.MustCompile(`"onion":"([a-z2-7]{56})"`).FindStringSubmatch(w.Body.String())
	if m == nil {
		t.Fatal(w.Body.String())
	}
	w = c.do("GET", "/", nil)
	for _, want := range []string{"Steuer 2026", "http://" + m[1] + ".onion/", "zustand gut", "(10-mal)"} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("Liste ohne %q", want)
		}
	}
	// Ungültige Angaben kommen als Meldung zurück.
	w = c.do("POST", "/freigaben/neu", url.Values{"csrf": {csrf}, "tage": {"40"}, "grenze": {"1"}, "groesse": {"10"}, "notiz": {""}})
	if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "Laufzeit") {
		t.Fatal(w.Code, w.Body.String())
	}
	wantRedirect(t, c.do("POST", "/freigaben/"+id+"/beenden", url.Values{"csrf": {csrf}}), "/")
	if w := c.do("GET", "/", nil); !strings.Contains(w.Body.String(), "vorzeitig beendet") || strings.Contains(w.Body.String(), ".onion/") {
		t.Fatal(firstLine(w.Body.String()))
	}
	if len(on.n) != 0 {
		t.Fatal(on.n)
	}
	if w := c.do("GET", "/woerter.txt", nil); strings.Count(w.Body.String(), "\n") != 7776 {
		t.Fatal(strings.Count(w.Body.String(), "\n"))
	}
	if w := c.do("GET", "/age.js", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "noble") {
		t.Fatal(w.Code)
	}
	// Andere Oberflächen kennen diese Seiten nicht.
	adm := neueUmgebung(t, "admin").client()
	if w := adm.do("GET", "/age.js", nil); w.Code != 404 {
		t.Fatal(w.Code)
	}
}
