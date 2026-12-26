package verwaltung

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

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

// langsamerLeser liefert b in kleinen Stücken mit Pausen (gedrosselter Upload).
type langsamerLeser struct {
	b     []byte
	pause time.Duration
}

func (l *langsamerLeser) Read(p []byte) (int, error) {
	if len(l.b) == 0 {
		return 0, io.EOF
	}
	time.Sleep(l.pause)
	n := copy(p[:min(len(p), 2000)], l.b)
	l.b = l.b[n:]
	return n, nil
}

// Befund F-04: Ein Teil darf länger brauchen als die Lese- und
// Schreibfrist des Servers; nur die Teil-Route verlängert sie. Der Server
// läuft hier mit 300 ms statt 30 s, der Upload braucht über eine Sekunde.
func TestTorTeilGedrosselt(t *testing.T) {
	u := neueUmgebung(t, DienstTorDateien)
	dir := t.TempDir()
	a, err := tordateien.Oeffnen(tordateien.Optionen{DB: filepath.Join(dir, "f.db"), Dir: dir, Onions: &fakeOnions{n: map[string]string{}},
		Platz: func() (uint64, uint64, error) { return 900_000_000, 1_000_000_000, nil }})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Schliessen()
	u.s.cfg.TorAblage = a
	c := u.client()
	c.einrichten(neuPW)
	c.do("GET", "/einrichtung/codes", nil)
	csrf := hiddenRe.FindStringSubmatch(c.do("GET", "/neu", nil).Body.String())[1]
	b, _ := os.ReadFile("../tordateien/testdata/probe.age")
	w := c.do("POST", "/freigaben/neu", url.Values{"csrf": {csrf}, "tage": {"3"}, "grenze": {"10"}, "groesse": {strconv.Itoa(len(b))}, "notiz": {"langsam"}})
	id := regexp.MustCompile(`"id":"([0-9a-f]{16})"`).FindStringSubmatch(w.Body.String())
	if id == nil {
		t.Fatal(w.Body.String())
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: u.s.Handler(), ReadHeaderTimeout: time.Second, ReadTimeout: 300 * time.Millisecond, WriteTimeout: 300 * time.Millisecond}
	go srv.Serve(ln)
	defer srv.Close()
	teil := b[:30000]
	req, _ := http.NewRequest("POST", "http://"+ln.Addr().String()+"/freigaben/"+id[1]+"/teil?ab=0", &langsamerLeser{b: teil, pause: 80 * time.Millisecond})
	req.ContentLength = int64(len(teil))
	req.Host = u.s.host
	req.Header.Set("Origin", u.s.origin)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-FW-CSRF", csrf)
	req.Header.Set(ClientIPHeader, c.ip)
	for k, v := range c.cookies {
		req.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	start := time.Now()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("gedrosselter Teil abgebrochen: %v", err)
	}
	defer resp.Body.Close()
	antwort, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || !strings.Contains(string(antwort), `"hochgeladen":30000`) || time.Since(start) < time.Second {
		t.Fatalf("%d %s nach %v", resp.StatusCode, antwort, time.Since(start))
	}
	// Andere Routen behalten die kurze Frist.
	req, _ = http.NewRequest("POST", "http://"+ln.Addr().String()+"/freigaben/neu", &langsamerLeser{b: []byte("csrf=" + csrf + "&tage=3&grenze=1&groesse=10&notiz=x"), pause: 400 * time.Millisecond})
	req.ContentLength = int64(len("csrf=" + csrf + "&tage=3&grenze=1&groesse=10&notiz=x"))
	req.Host = u.s.host
	req.Header.Set("Origin", u.s.origin)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for k, v := range c.cookies {
		req.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	if resp, err := http.DefaultClient.Do(req); err == nil {
		x, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode == 200 && strings.Contains(string(x), `"ok":true`) {
			t.Error("kurze Frist der übrigen Routen nicht mehr wirksam")
		}
	}
}

// Befund F-03, v2.9: Die Seite nennt den freien Platz als einzige Grenze und
// gibt sie dem Browser.
func TestTorNeuGrenzeFolgtSpeicher(t *testing.T) {
	for _, fall := range []struct {
		frei uint64
		text string
	}{{490_000_000, "Datei (höchstens 481 MB)"}, {25_000_000_000, "Datei (höchstens 24,9 GB)"}} {
		u := neueUmgebung(t, DienstTorDateien)
		dir := t.TempDir()
		frei := fall.frei
		a, err := tordateien.Oeffnen(tordateien.Optionen{DB: filepath.Join(dir, "f.db"), Dir: dir, Onions: &fakeOnions{n: map[string]string{}},
			Platz: func() (uint64, uint64, error) { return frei, 500_000_000, nil }})
		if err != nil {
			t.Fatal(err)
		}
		u.s.cfg.TorAblage = a
		c := u.client()
		c.einrichten(neuPW)
		c.do("GET", "/einrichtung/codes", nil)
		b := c.do("GET", "/neu", nil).Body.String()
		a.Schliessen()
		max := strconv.FormatInt(tordateien.MaxKlartext(frei, 0), 10)
		if !strings.Contains(b, fall.text) || !strings.Contains(b, `data-max-datei="`+max+`"`) {
			t.Errorf("frei %d:\n%s", frei, b)
		}
	}
}

// TestAnmeldenNotfallbefehl: Die Loginseite nennt den Zugang so, wie ihn
// „account-reset“ erwartet (tor, nicht der interne Dienst tordateien; v2.2).
func TestAnmeldenNotfallbefehl(t *testing.T) {
	for dienst, zugang := range map[string]string{DienstTorDateien: "tor", "admin": "admin", "mail": "mail", "vpn": "vpn"} {
		u := neueUmgebung(t, dienst)
		w := u.client().do("GET", "/anmelden", nil)
		if w.Code != 200 || !strings.Contains(w.Body.String(), "<code>sudo familienwoelkchen account-reset "+zugang+"</code>") {
			t.Fatalf("%s: %d %s", dienst, w.Code, w.Body.String())
		}
	}
}

// Der Browser packt auch Dateien ab 8 GiB lesbar ein: Dort passt die Größe
// nicht mehr in den tar-Kopf und steht im PAX-Satz (v2.9).
func TestTarKopfGrosseDatei(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node fehlt")
	}
	for _, groesse := range []int64{0, 5, 1<<33 - 1, 1 << 33, 50_000_000_000} {
		skript := `const m = require("./web/tordateien.js");
const a = m.archiv({name: "Ferien ä.mkv", size: ` + strconv.FormatInt(groesse, 10) + `, type: "video/x", lastModified: 1e12, stream: () => new ReadableStream()});
(async () => { const r = a.strom.getReader();
const teile = []; for (let i = 0; i < 3; i++) teile.push(Buffer.from((await r.read()).value));
process.stdout.write(Buffer.concat(teile)); process.stderr.write(String(a.groesse)); process.exit(0); })();`
		cmd := exec.Command(node, "-e", skript)
		var aus, laenge bytes.Buffer
		cmd.Stdout, cmd.Stderr = &aus, &laenge
		if err := cmd.Run(); err != nil {
			t.Fatal(err, laenge.String())
		}
		h, err := tar.NewReader(&aus).Next()
		if err != nil || h.Size != groesse || h.Name != "Ferien ä.mkv" {
			t.Errorf("%d: %+v %v", groesse, h, err)
		}
		if n, _ := strconv.ParseInt(laenge.String(), 10, 64); n < groesse+2048 || n%512 != 0 {
			t.Errorf("%d: Archivgröße %s", groesse, laenge.String())
		}
	}
}
