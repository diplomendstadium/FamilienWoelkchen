package gps

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
)

func gz(b []byte) []byte {
	var z bytes.Buffer
	w := gzip.NewWriter(&z)
	w.Write(b)
	w.Close()
	return z.Bytes()
}

// testVerz kodiert ein Verzeichnis wie PMTiles v3.
func testVerz(l []pmEintrag) []byte {
	b := binary.AppendUvarint(nil, uint64(len(l)))
	var vor uint64
	for _, e := range l {
		b = binary.AppendUvarint(b, e.id-vor)
		vor = e.id
	}
	for _, e := range l {
		b = binary.AppendUvarint(b, uint64(e.run))
	}
	for _, e := range l {
		b = binary.AppendUvarint(b, uint64(e.laenge))
	}
	for i, e := range l {
		if i > 0 && e.offset == l[i-1].offset+uint64(l[i-1].laenge) {
			b = binary.AppendUvarint(b, 0)
		} else {
			b = binary.AppendUvarint(b, e.offset+1)
		}
	}
	return gz(b)
}

// testKarte schreibt eine Karte der Zoomstufe 13 mit den Kacheln um Köln.
func testKarte(t *testing.T, pfad string) (x, y int) {
	t.Helper()
	x, y = 4254, 2744 // 50,94 N 6,96 O
	kachel := gz([]byte("kachel"))
	blatt := testVerz([]pmEintrag{{id: kachelID(13, uint64(x), uint64(y)), laenge: uint32(len(kachel)), run: 1}})
	wurzel := testVerz([]pmEintrag{{id: 0, laenge: uint32(len(kachel)), run: 1}, {id: 1, laenge: uint32(len(blatt)), offset: 0, run: 0}})
	h := make([]byte, pmKopf)
	copy(h, "PMTiles")
	h[7], h[97], h[98], h[99], h[100], h[101] = 3, 2, 2, 1, 0, 13
	p := uint64(pmKopf)
	for i, l := range []int{len(wurzel), 0, len(blatt), len(kachel)} {
		binary.LittleEndian.PutUint64(h[8+16*i:], p)
		binary.LittleEndian.PutUint64(h[16+16*i:], uint64(l))
		p += uint64(l)
	}
	if err := os.WriteFile(pfad, bytes.Join([][]byte{h, wurzel, blatt, kachel}, nil), 0o644); err != nil {
		t.Fatal(err)
	}
	return x, y
}

func TestKachelID(t *testing.T) {
	// Werte aus der PMTiles-Spezifikation.
	for _, f := range []struct {
		z    int
		x, y uint64
		id   uint64
	}{{0, 0, 0, 0}, {1, 0, 0, 1}, {1, 0, 1, 2}, {1, 1, 1, 3}, {1, 1, 0, 4}, {2, 0, 0, 5}, {12, 3423, 1763, 19078479}} {
		if id := kachelID(f.z, f.x, f.y); id != f.id {
			t.Errorf("%d/%d/%d: %d statt %d", f.z, f.x, f.y, id, f.id)
		}
	}
}

func TestKarte(t *testing.T) {
	pfad := filepath.Join(t.TempDir(), "k.pmtiles")
	x, y := testKarte(t, pfad)
	k, err := KarteOeffnen(pfad)
	if err != nil {
		t.Fatal(err)
	}
	if b, ok, err := k.Kachel(13, x, y); err != nil || !ok || len(b) == 0 {
		t.Fatal(ok, err)
	}
	for _, f := range [][3]int{{13, x + 1, y}, {14, x, y}, {-1, 0, 0}, {3, 8, 0}, {3, 0, -1}} {
		if _, ok, err := k.Kachel(f[0], f[1], f[2]); ok || err != nil {
			t.Error(f, ok, err)
		}
	}
	if !k.Enthaelt(50.94, 6.96) || k.Enthaelt(48.85, 2.35) || k.Enthaelt(90, 0) || (*Karte)(nil).Enthaelt(50, 7) {
		t.Error("Enthaelt")
	}
	// Beschädigte Dateien scheitern, ohne abzustürzen.
	b, _ := os.ReadFile(pfad)
	for i := 0; i < len(b); i++ {
		c := bytes.Clone(b)
		c[i] ^= 0xff
		if k, err := karteLesen(bytes.NewReader(c)); err == nil {
			k.Kachel(13, x, y)
			k.Kachel(0, 0, 0)
		}
		if k, err := karteLesen(bytes.NewReader(b[:i])); err == nil {
			k.Kachel(13, x, y)
		}
	}
}

func TestKartenAngabe(t *testing.T) {
	k := SollKarte()
	if !regexp.MustCompile(`^v\d+\.\d+$`).MatchString(k.Freigabe) || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(k.SHA256) || k.Bytes <= 0 || k.Bytes >= 2<<30 {
		t.Fatalf("%+v", k)
	}
	b, _ := bedarf.Nach(KomponentenID)
	if uint64(k.Bytes) > b.Daten {
		t.Errorf("Karte %d größer als der Plan %d", k.Bytes, b.Daten)
	}
	if KarteAktuell(k, "/gibt/es/nicht", "/gibt/es/nicht") {
		t.Error("fehlende Karte gilt als aktuell")
	}
}

type probe struct {
	t   *testing.T
	o   *Ortung
	sp  *Speicher
	jz  time.Time
	dir string
}

func neueProbe(t *testing.T) *probe {
	p := &probe{t: t, jz: time.Unix(1_800_000_000, 0), dir: t.TempDir()}
	sp, err := SpeicherOeffnen(filepath.Join(p.dir, "o.db"), bytes.Repeat([]byte{7}, 32), func() time.Time { return p.jz })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sp.Schliessen() })
	karte := filepath.Join(p.dir, "k.pmtiles")
	testKarte(t, karte)
	p.sp, p.o = sp, NeueOrtung(sp, karte, t.Logf)
	return p
}

func (p *probe) melde(login, pw, body string) int {
	r := httptest.NewRequest("POST", "/pub", strings.NewReader(body))
	r.SetBasicAuth(login, pw)
	w := httptest.NewRecorder()
	p.o.Oeffentlich().ServeHTTP(w, r)
	if w.Code == 200 && w.Body.String() != "[]" {
		p.t.Errorf("Antwort %q", w.Body.String())
	}
	return w.Code
}

func (p *probe) hole(pfad string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	p.o.Oeffentlich().ServeHTTP(w, httptest.NewRequest("GET", pfad, nil))
	return w
}

func ort(lat, lon float64, tst int64) string {
	b, _ := json.Marshal(map[string]any{"_type": "location", "lat": lat, "lon": lon, "tst": tst, "acc": 12.4, "batt": 85, "vel": 0, "tid": "AA", "SSID": "geheim"})
	return string(b)
}

func TestEmpfang(t *testing.T) {
	p, ctx := neueProbe(t), context.Background()
	g, pw, err := p.sp.Anlegen(ctx, "  Annas   Händy ")
	if err != nil || g.Login != "annas-haendy" || g.Name != "Annas Händy" || strings.Count(pw, "-") != 4 {
		t.Fatal(g, pw, err)
	}
	jz := p.jz.Unix()
	if c := p.melde(g.Login, "falsch", ort(50.94, 6.96, jz)); c != 401 {
		t.Error(c)
	}
	if c := p.melde("niemand", pw, ort(50.94, 6.96, jz)); c != 401 {
		t.Error(c)
	}
	// Abtippfehler bei Groß- und Kleinschreibung sind egal.
	if c := p.melde("Annas-Haendy", strings.ToUpper(pw)+" ", ort(50.94, 6.96, jz-60)); c != 200 {
		t.Error(c)
	}
	// Angenommen, aber nie gespeichert: anderes, unlesbar, zu alt, Zukunft, zu dicht, ungültig.
	for _, b := range []string{"", "{", "[]", `{"_type":"lwt","tst":1}`, `{"_type":"encrypted","data":"x"}`, ort(50.94, 6.96, jz-86400), ort(50.94, 6.96, jz+3600),
		ort(50.94, 6.96, jz-58), ort(95, 6.96, jz), ort(50, 200, jz), `{"_type":"location","lat":1,"tst":1}`, `{"_type":"location","lat":"1","lon":2,"tst":3}`} {
		if c := p.melde(g.Login, pw, b); c != 200 {
			t.Errorf("%q: %d", b, c)
		}
	}
	if c := p.melde(g.Login, pw, strings.Repeat("x", MaxMeldung+1)); c != 413 {
		t.Error(c)
	}
	s, err := p.o.Stand(ctx)
	if err != nil || len(s.Geraete) != 1 || s.Geraete[0].Ort == nil || !s.Geraete[0].Ort.InKarte || s.Geraete[0].Ort.Genau != 12 || s.Geraete[0].Ort.Akku != 85 {
		t.Fatalf("%+v %v", s, err)
	}
	l, _ := p.o.Verlauf(ctx, g.ID)
	if len(l) != 1 {
		t.Fatal(l)
	}
	p.melde(g.Login, pw, `{"_type":"encrypted","data":"x"}`)
	if s, _ = p.o.Stand(ctx); !s.Geraete[0].Verschluesselt {
		t.Error("Hinweis auf Verschlüsselung fehlt")
	}
	// Ein vorgehendes Handy zählt als jetzt; außerhalb der Karte.
	p.melde(g.Login, pw, ort(48.85, 2.35, jz+60))
	if s, _ = p.o.Stand(ctx); s.Geraete[0].Ort.Zeit != jz || s.Geraete[0].Ort.InKarte || s.Geraete[0].Verschluesselt {
		t.Errorf("%+v", s.Geraete[0])
	}
	// Nichts bleibt länger als 24 Stunden, auch nicht in den Dateien.
	p.jz = p.jz.Add(Aufbewahrung)
	if s, _ = p.o.Stand(ctx); s.Geraete[0].Ort != nil {
		t.Error("alter Standort sichtbar")
	}
	if err := p.sp.Aufraeumen(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	p.sp.db.QueryRow(`SELECT count(*) FROM punkt`).Scan(&n)
	if fi, err := os.Stat(filepath.Join(p.dir, "o.db-wal")); n != 0 || (err == nil && fi.Size() != 0) {
		t.Error("Standorte nicht gelöscht", n)
	}
}

func TestGeraete(t *testing.T) {
	p, ctx := neueProbe(t), context.Background()
	a, pwA, _ := p.sp.Anlegen(ctx, "Tablet")
	if _, _, err := p.sp.Anlegen(ctx, "Tablet"); err == nil || !strings.Contains(err.Error(), "schon") {
		t.Error(err)
	}
	b, _, err := p.sp.Anlegen(ctx, "TABLET!")
	if err != nil || b.Login != "tablet-2" {
		t.Error(b, err)
	}
	if c, _, err := p.sp.Anlegen(ctx, "📱"); err != nil || c.Login != "handy" {
		t.Error(c, err)
	}
	for _, n := range []string{"", "   ", strings.Repeat("a", MaxName+1), "a\u202eb"} {
		if _, _, err := p.sp.Anlegen(ctx, n); err == nil {
			t.Errorf("%q angenommen", n)
		}
	}
	jz := p.jz.Unix()
	p.melde(a.Login, pwA, ort(50.94, 6.96, jz))
	if _, err := p.sp.Freigeben(ctx, a.ID, 4); err != nil {
		t.Fatal(err)
	}
	// Anhalten: Standorte und Links sind weg, neue werden verworfen und
	// tauchen auch später nicht auf.
	if err := p.sp.Sperren(ctx, a.ID, true); err != nil {
		t.Fatal(err)
	}
	if c := p.melde(a.Login, pwA, ort(50.94, 6.96, jz-30)); c != 200 {
		t.Error(c)
	}
	if _, err := p.sp.Freigeben(ctx, a.ID, 4); err == nil {
		t.Error("Link für angehaltenes Gerät")
	}
	p.sp.Sperren(ctx, a.ID, false)
	if s, _ := p.o.Stand(ctx); len(s.Freigaben) != 0 || s.Geraete[1].Ort != nil {
		t.Errorf("%+v", s)
	}
	// Neues Passwort macht das alte ungültig.
	_, neu, err := p.sp.NeuesPasswort(ctx, a.ID)
	if err != nil || p.melde(a.Login, pwA, "") != 401 || p.melde(a.Login, neu, "") != 200 {
		t.Error("Passwortwechsel", err)
	}
	if err := p.sp.Umbenennen(ctx, a.ID, "TABLET!"); err == nil {
		t.Error("doppelter Name")
	}
	if p.sp.Umbenennen(ctx, a.ID, "Küche") != nil || p.sp.Loeschen(ctx, a.ID) != nil || p.sp.Loeschen(ctx, a.ID) != ErrUnbekannt || p.melde(a.Login, neu, "") != 401 {
		t.Error("Umbenennen oder Löschen")
	}
	if _, _, err := p.sp.NeuesPasswort(ctx, a.ID); err != ErrUnbekannt {
		t.Error(err)
	}
	for i := 0; ; i++ {
		if _, _, err := p.sp.Anlegen(ctx, strings.Repeat("x", i+1)); err != nil {
			if i != MaxGeraete-2 {
				t.Error("Grenze", i, err)
			}
			break
		}
	}
}

func TestFreigabelink(t *testing.T) {
	p, ctx := neueProbe(t), context.Background()
	g, pw, _ := p.sp.Anlegen(ctx, "Anna <b>")
	jz := p.jz.Unix()
	p.melde(g.Login, pw, ort(50.90, 6.96, jz-3600))
	p.melde(g.Login, pw, ort(50.94, 6.96, jz-10))
	for _, n := range []int{0, 1, 5, 48, -4} {
		if _, err := p.sp.Freigeben(ctx, g.ID, n); err == nil {
			t.Error("Laufzeit", n)
		}
	}
	f, err := p.sp.Freigeben(ctx, g.ID, 8)
	if err != nil || f.Ende != jz+8*3600 || !GueltigesToken(f.Token) {
		t.Fatal(f, err)
	}
	w := p.hole("/ort/" + f.Token)
	b := w.Body.String()
	if w.Code != 200 || strings.Contains(b, "50.9") || strings.Contains(b, "<b>") || !strings.Contains(b, "Anna &lt;b&gt;") {
		t.Error("Seite nennt den Standort oder maskiert nicht:", b)
	}
	if h := w.Header(); h.Get("Referrer-Policy") != "no-referrer" || h.Get("Cache-Control") != "no-store" || h.Get("Content-Security-Policy") != CSP || !strings.Contains(h.Get("X-Robots-Tag"), "noindex") {
		t.Error(h)
	}
	var s Stand
	w = p.hole("/ort/" + f.Token + "/stand")
	if json.Unmarshal(w.Body.Bytes(), &s); s.Geraete[0].Ort.Zeit != jz-10 || !s.Geraete[0].Ort.InKarte || s.Ende != f.Ende {
		t.Errorf("%+v", s)
	}
	// Kein Verlauf, kein Akku, keine Kennung, kein Login.
	if b := w.Body.String(); strings.Contains(b, "50.9,") || strings.Contains(b, g.ID) || strings.Contains(b, `"login":"a`) || strings.Contains(b, "85") {
		t.Error(b)
	}
	if w = p.hole("/ort/" + f.Token + "/kachel/13/4254/2744"); w.Code != 200 || w.Header().Get("Content-Encoding") != "gzip" {
		t.Error(w.Code)
	}
	if w = p.hole("/ort/" + f.Token + "/kachel/13/1/1"); w.Code != 204 {
		t.Error(w.Code)
	}
	if w = p.hole("/ort/" + f.Token + "/kachel/13/x/1"); w.Code != 404 {
		t.Error(w.Code)
	}
	fremd := base64.RawURLEncoding.EncodeToString(make([]byte, 16))
	for _, pf := range []string{"/ort/" + fremd, "/ort/" + fremd + "/stand", "/ort/" + fremd + "/kachel/13/4254/2744", "/ort/kurz", "/karte/freigabe.html", "/v1/stand", "/karte/..%2fgps.go"} {
		if w := p.hole(pf); w.Code != 404 {
			t.Error(pf, w.Code)
		}
	}
	for _, d := range []string{"karte.js", "arbeiter.js", "gps.js", "karte.css", "lizenzen.txt"} {
		if w := p.hole("/karte/" + d); w.Code != 200 || w.Body.Len() < 1000 {
			t.Error(d, w.Code)
		}
	}
	// Die Nennung von OpenStreetMap (ODbL) bleibt auf jeder Fläche lesbar.
	if b, _, _ := WebDatei("karte.css"); !strings.Contains(string(b), ".landkarte.maplibregl-map{") || !strings.Contains(string(b), "maplibregl-ctrl-attrib,.landkarte") {
		t.Error("Farbe der Quellenangabe fehlt")
	}
	if b, _, _ := WebDatei("karte.js"); !strings.Contains(string(b), "openstreetmap.org/copyright") {
		t.Error("Quellenangabe fehlt")
	}
	// Beenden und Ablauf.
	f2, _ := p.sp.Freigeben(ctx, g.ID, 4)
	if p.sp.Beenden(ctx, f2.Token) != nil || p.hole("/ort/"+f2.Token).Code != 404 || p.sp.Beenden(ctx, f2.Token) != ErrUnbekannt {
		t.Error("Beenden")
	}
	p.jz = p.jz.Add(8 * time.Hour)
	if p.hole("/ort/"+f.Token+"/stand").Code != 404 {
		t.Error("abgelaufener Link gilt noch")
	}
	for range MaxFreigaben {
		if _, err := p.sp.Freigeben(ctx, g.ID, 24); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := p.sp.Freigeben(ctx, g.ID, 24); err == nil {
		t.Error("Grenze der Links")
	}
}

func TestAusduennen(t *testing.T) {
	var l []Punkt
	for i := range 10000 {
		l = append(l, Punkt{Zeit: int64(i * 8), Lat: 50 + float64(i)*0.001, Lon: 7})
	}
	k := ausduennen(l)
	if len(k) != MaxVerlauf || k[0] != l[0] || k[len(k)-1] != l[len(l)-1] {
		t.Error(len(k))
	}
	for i := range l {
		l[i].Lat = 50
	}
	if k = ausduennen(l); len(k) > 280 || len(ausduennen(nil)) != 0 {
		t.Error("stehendes Gerät", len(k))
	}
}

// TestClient prüft API und Client über einen echten Unix-Socket.
func TestClient(t *testing.T) {
	p, ctx := neueProbe(t), context.Background()
	sock := filepath.Join(p.dir, "api.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: p.o.API(), ConnContext: tordateien.PeerConnContext}
	go srv.Serve(ln)
	defer srv.Close()
	c := NeuerClient(sock)
	alt := APIErlaubt
	defer func() { APIErlaubt = alt }()
	APIErlaubt = []string{"niemand"}
	if _, err := c.Stand(ctx); err == nil {
		t.Error("fremdes Konto erlaubt")
	}
	APIErlaubt = []string{konto(t)}
	n, err := c.Anlegen(ctx, "Papa")
	if err != nil || n.Passwort == "" {
		t.Fatal(n, err)
	}
	if _, err := c.Anlegen(ctx, "Papa"); err == nil || !strings.Contains(err.Error(), "schon") {
		t.Error(err)
	}
	p.melde(n.Geraet.Login, n.Passwort, ort(50.94, 6.96, p.jz.Unix()))
	if l, err := c.Verlauf(ctx, n.Geraet.ID); err != nil || len(l) != 1 || !l[0].InKarte {
		t.Error(l, err)
	}
	if _, err := c.Verlauf(ctx, "../stand"); err != ErrUnbekannt {
		t.Error(err)
	}
	f, err := c.Freigeben(ctx, n.Geraet.ID, 4)
	if err != nil {
		t.Fatal(err)
	}
	if s, err := c.Stand(ctx); err != nil || !s.Karte || len(s.Freigaben) != 1 || s.Freigaben[0].Name != "Papa" {
		t.Errorf("%+v %v", s, err)
	}
	m, err := c.NeuesPasswort(ctx, n.Geraet.ID)
	if err != nil || m.Passwort == n.Passwort {
		t.Error(err)
	}
	for _, a := range []string{"umbenennen", "sperren", "entsperren"} {
		if err := c.Aendern(ctx, a, n.Geraet.ID, "Papa 2"); err != nil {
			t.Error(a, err)
		}
	}
	if c.Beenden(ctx, f.Token) == nil || c.Aendern(ctx, "anlegen", "", "") == nil || c.Aendern(ctx, "loeschen", n.Geraet.ID, "") != nil {
		t.Error("Beenden oder Löschen")
	}
	w := httptest.NewRecorder()
	if c.Kachel(ctx, "13", "4254", "2744", w); w.Code != 200 || w.Header().Get("Content-Encoding") != "gzip" {
		t.Error(w.Code)
	}
	w = httptest.NewRecorder()
	if c.Kachel(ctx, "13", "..", "1", w); w.Code != 404 {
		t.Error(w.Code)
	}
	if _, err := NeuerClient(sock + "x").Stand(ctx); err != ErrNichtErreichbar {
		t.Error(err)
	}
}

func konto(t *testing.T) string {
	t.Helper()
	u, err := currentUser()
	if err != nil {
		t.Skip(err)
	}
	return u
}

func TestCaddyText(t *testing.T) {
	s, err := CaddyText("familie.test")
	if err != nil || !strings.Contains(s, "https://gps.familie.test {") || !strings.Contains(s, OrtungSocket) || !strings.Contains(s, WebSocket) {
		t.Fatal(s, err)
	}
	if _, err := CaddyText("x y"); err == nil {
		t.Error("ungültige Domain")
	}
	if OSMLink(50.94, 6.96) != "https://www.openstreetmap.org/?mlat=50.940000&mlon=6.960000#map=16/50.940000/6.960000" {
		t.Error(OSMLink(50.94, 6.96))
	}
}

// TestKarteSpaeter: Eine nachträglich geladene Karte gilt sofort (Laborfund
// v2.6), eine beschädigte nie, eine ersetzte nach dem Aufräumen.
func TestKarteSpaeter(t *testing.T) {
	p, ctx := neueProbe(t), context.Background()
	karte := filepath.Join(p.dir, "spaeter.pmtiles")
	o := NeueOrtung(p.sp, karte, t.Logf)
	g, _, _ := p.sp.Anlegen(ctx, "Anna")
	p.sp.Melden(ctx, g.ID, Punkt{Zeit: p.jz.Unix(), Lat: 50.94, Lon: 6.96})
	stand := func() (bool, bool) {
		s, err := o.Stand(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return s.Karte, s.Geraete[0].Ort.InKarte
	}
	if k, in := stand(); k || in {
		t.Error("Karte ohne Datei")
	}
	os.WriteFile(karte, []byte("keine Karte"), 0o644)
	if k, in := stand(); k || in {
		t.Error("beschädigte Karte gilt")
	}
	testKarte(t, karte+".neu")
	os.Rename(karte+".neu", karte)
	if k, in := stand(); !k || !in {
		t.Error("geladene Karte gilt nicht sofort", k, in)
	}
	os.Remove(karte)
	o.karteNachladen()
	if k, _ := stand(); k {
		t.Error("gelöschte Karte gilt noch")
	}
}

// Der Einrichtungslink wird so gelesen, wie OwnTracks 2.6.0 es tut
// (LoadViewModel.extractPreferencesFromUri).
func TestAppLink(t *testing.T) {
	pw := "sowie-winkt-leitidee-beimischen-sowie"
	for _, login := range []string{"annas-handy", "x", "a-b", "handy-2"} {
		l := AppLink("https://gps.familie.test/pub", login, pw)
		u, err := url.Parse(l)
		if err != nil || u.Scheme != "owntracks" || u.Host != "" || u.Path != "/config" || !strings.HasPrefix(l, "owntracks:///config?") {
			t.Fatal(l, err)
		}
		if roh := strings.TrimPrefix(l, "owntracks:///config?inline="); strings.ContainsAny(roh, "+/=") {
			t.Error("nicht maskiert:", roh)
		}
		b, err := base64.StdEncoding.DecodeString(u.Query().Get("inline"))
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		tid, _ := m["tid"].(string)
		if len(tid) < 1 || len(tid) > 2 || strings.Contains(tid, "-") {
			t.Errorf("tid %q", tid)
		}
		delete(m, "tid")
		want := map[string]any{"_type": "configuration", "mode": 3.0, "url": "https://gps.familie.test/pub", "username": login, "password": pw, "deviceId": "handy", "encryptionKey": ""}
		if !reflect.DeepEqual(m, want) {
			t.Errorf("%v", m)
		}
	}
}
