package tordateien

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"filippo.io/age"
)

// probe.age stammt aus dem Browserskript (tordateien.js mit typage,
// scrypt-Faktor 10): tar mit einer Datei, Passwort eins-zwei-drei-vier-fuenf.
func TestBrowserChiffrat(t *testing.T) {
	b, err := os.ReadFile("testdata/probe.age")
	if err != nil {
		t.Fatal(err)
	}
	id, _ := age.NewScryptIdentity("eins-zwei-drei-vier-fuenf")
	r, err := age.Decrypt(bytes.NewReader(b), id)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(r)
	h, err := tr.Next()
	if err != nil {
		t.Fatal(err)
	}
	if h.Name != "Urlaub Ärger ü.bin" || h.PAXRecords["FAMILIENWOELKCHEN.typ"] != "application/x-test" || h.Size != 70000 || h.ModTime.Unix() != 1700000000 {
		t.Fatalf("%+v", h)
	}
	inhalt, _ := io.ReadAll(tr)
	for i, c := range inhalt {
		if c != byte(i*7) {
			t.Fatalf("Byte %d", i)
		}
	}
	if len(inhalt) != 70000 {
		t.Fatal(len(inhalt))
	}
	if _, err := tr.Next(); err != io.EOF {
		t.Fatal("mehr als eine Datei", err)
	}
	n, err := KopfLaengeVon(b[:4096])
	i := bytes.Index(b, []byte("\n--- "))
	j := bytes.IndexByte(b[i+1:], '\n')
	if err != nil || n != int64(i+1+j+1+16) {
		t.Fatal(n, err)
	}
	for _, falsch := range [][]byte{[]byte("hallo"), bytes.Replace(b[:400], []byte("scrypt"), []byte("X25519"), 1),
		append([]byte("age-encryption.org/v1\n-> scrypt a 10\nx\n-> scrypt b 10\ny\n--- abc\n"), make([]byte, 16)...)} {
		if _, err := KopfLaengeVon(falsch); err == nil {
			t.Errorf("%q angenommen", falsch[:20])
		}
	}
}

type fakeOnions struct {
	mu      sync.Mutex
	dienste map[string]string
	fehler  bool
}

func (f *fakeOnions) Anlegen(ctx context.Context, id string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fehler {
		return "", errors.New("broker")
	}
	k, _ := NeuerOnionSchluessel(nil)
	f.dienste[id] = k.Adresse
	return k.Adresse, nil
}

func (f *fakeOnions) Entfernen(ctx context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.dienste, id)
	return nil
}

func (f *fakeOnions) Liste(ctx context.Context) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var l []string
	for id := range f.dienste {
		l = append(l, id)
	}
	slices.Sort(l)
	return l, nil
}

type testAblage struct {
	*Ablage
	on   *fakeOnions
	dir  string
	zeit time.Time
}

func neueAblage(t *testing.T) *testAblage {
	t.Helper()
	dir := t.TempDir()
	ta := &testAblage{on: &fakeOnions{dienste: map[string]string{}}, dir: dir, zeit: time.Unix(1_800_000_000, 0)}
	a, err := Oeffnen(Optionen{DB: filepath.Join(dir, "f.db"), Dir: dir, Onions: ta.on,
		Platz: func() (uint64, uint64, error) { return 50 << 20, 60 << 20, nil },
		Now:   func() time.Time { return ta.zeit }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Schliessen() })
	ta.Ablage = a
	return ta
}

// hochladen legt eine aktive Freigabe mit probe.age an.
func (ta *testAblage) hochladen(t *testing.T, grenze int) Freigabe {
	t.Helper()
	b, _ := os.ReadFile("testdata/probe.age")
	ctx := context.Background()
	id, err := ta.Anlegen(ctx, Neu{Tage: 7, Grenze: grenze, Groesse: int64(len(b)), Notiz: "Fotos für Oma"})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := ta.Teil(ctx, id, 0, bytes.NewReader(b[:50000])); err != nil || n != 50000 {
		t.Fatal(n, err)
	}
	if _, err := ta.Fertig(ctx, id); err == nil {
		t.Fatal("unvollständig aktiviert")
	}
	// Wiederholung ab falschem Versatz, dann richtig.
	if _, err := ta.Teil(ctx, id, 60000, bytes.NewReader(b[50000:])); err == nil {
		t.Fatal("Versatz angenommen")
	}
	if n, err := ta.Teil(ctx, id, 40000, bytes.NewReader(b[40000:])); err != nil || n != int64(len(b)) {
		t.Fatal(n, err)
	}
	f, err := ta.Fertig(ctx, id)
	if err != nil || f.Status != StatusAktiv || !GueltigeOnion(f.Onion) || f.Ablauf != ta.zeit.Unix()+7*86400 {
		t.Fatalf("%+v %v", f, err)
	}
	return f
}

func (ta *testAblage) holen(t *testing.T, f Freigabe, pfad string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest("GET", "http://"+f.Onion+".onion"+pfad, nil)
	w := httptest.NewRecorder()
	ta.Onion().ServeHTTP(w, r)
	return w
}

func TestAblageEinmal(t *testing.T) {
	ta := neueAblage(t)
	f := ta.hochladen(t, 1)
	b, _ := os.ReadFile("testdata/probe.age")
	// Seite und Kopf zählen nicht; der Kopf enthält keinen Inhalt.
	w := ta.holen(t, f, "/")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "noch ein Download möglich") || strings.Contains(w.Body.String(), "familie") {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, k := range []string{"Server", "Date"} {
		if w.Result().Header.Get(k) != "" {
			t.Errorf("Kopf %s gesetzt", k)
		}
	}
	w = ta.holen(t, f, "/kopf")
	if w.Code != 200 || int64(w.Body.Len()) != f.kopf || !bytes.Equal(w.Body.Bytes(), b[:f.kopf]) {
		t.Fatal(w.Code, w.Body.Len())
	}
	w = ta.holen(t, f, "/datei.age")
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), b) {
		t.Fatal(w.Code)
	}
	// Grenze erreicht: Seite und Download sind sofort zu, Datei und
	// Onion-Dienst bleiben für den Nachlauf.
	if w := ta.holen(t, f, "/"); strings.Contains(w.Body.String(), "Download möglich") {
		t.Error("Seite im Nachlauf", w.Body.String())
	}
	if w := ta.holen(t, f, "/datei.age"); w.Code == 200 && bytes.Equal(w.Body.Bytes(), b) {
		t.Error("zweiter Download im Nachlauf")
	}
	if len(ta.on.dienste) != 1 {
		t.Error("Onion schon im Nachlauf weg")
	}
	ta.zeit = ta.zeit.Add(Nachlauf - time.Second)
	ta.Aufraeumen(context.Background())
	if len(ta.on.dienste) != 1 {
		t.Error("Onion vor Ende des Nachlaufs weg")
	}
	ta.zeit = ta.zeit.Add(2 * time.Second)
	ta.Aufraeumen(context.Background())
	// Danach sind Datei, Onion-Dienst und Seite weg, der Eintrag bleibt.
	if _, err := os.Stat(filepath.Join(ta.dir, f.ID+".age")); !os.IsNotExist(err) {
		t.Error("Datei noch da")
	}
	if len(ta.on.dienste) != 0 {
		t.Error("Onion noch da")
	}
	if w := ta.holen(t, f, "/datei.age"); w.Code == 200 && bytes.Equal(w.Body.Bytes(), b) {
		t.Error("zweiter Download")
	}
	u, _ := ta.Liste(context.Background())
	g := u.Freigaben[0]
	if g.Status != StatusBeendet || g.Grund != GrundGrenze || g.Downloads != 1 || g.Onion != "" || g.Notiz != "Fotos für Oma" || u.Aktiv != 0 {
		t.Fatalf("%+v", g)
	}
	// Nach 30 Tagen verschwindet der Eintrag.
	ta.zeit = ta.zeit.Add(Aufbewahren + time.Minute)
	ta.Aufraeumen(context.Background())
	if u, _ := ta.Liste(context.Background()); len(u.Freigaben) != 0 {
		t.Fatal(u.Freigaben)
	}
}

// Ein abgebrochener Download zählt nicht; während eines laufenden Downloads
// ist bei Grenze 1 kein zweiter möglich.
func TestAblageAbbruchUndReservierung(t *testing.T) {
	ta := neueAblage(t)
	f := ta.hochladen(t, 1)
	if !ta.reservieren(context.Background(), f.ID) {
		t.Fatal("Reservierung abgelehnt")
	}
	if w := ta.holen(t, f, "/datei.age"); w.Code != http.StatusServiceUnavailable {
		t.Fatal(w.Code)
	}
	ta.mu.Lock()
	ta.freigeben(f.ID)
	ta.mu.Unlock()
	// Abbruch: Der Empfänger schließt nach wenigen Bytes.
	r := httptest.NewRequest("GET", "http://"+f.Onion+".onion/datei.age", nil)
	ta.Onion().ServeHTTP(&abbrecher{ResponseRecorder: httptest.NewRecorder()}, r)
	u, _ := ta.Liste(context.Background())
	if g := u.Freigaben[0]; g.Downloads != 0 || g.Abgebrochen != 1 || g.Status != StatusAktiv {
		t.Fatalf("%+v", g)
	}
}

type abbrecher struct {
	*httptest.ResponseRecorder
	n int
}

func (a *abbrecher) Write(b []byte) (int, error) {
	if a.n > 1000 {
		return 0, errors.New("Verbindung geschlossen")
	}
	a.n += len(b)
	return a.ResponseRecorder.Write(b)
}

func TestAblageAblaufUndAbgleich(t *testing.T) {
	ta := neueAblage(t)
	ctx := context.Background()
	f := ta.hochladen(t, 0)
	g := ta.hochladen(t, 10)
	for range 3 {
		if w := ta.holen(t, f, "/datei.age"); w.Code != 200 {
			t.Fatal(w.Code)
		}
	}
	// Fremde Dateien und Dienste räumt der Abgleich weg; eine aktive
	// Freigabe ohne Dienst endet mit Fehler.
	os.WriteFile(filepath.Join(ta.dir, "ffffffffffffffff.age"), []byte("x"), 0o600)
	ta.on.dienste["eeeeeeeeeeeeeeee"] = "x"
	delete(ta.on.dienste, g.ID)
	if err := ta.Abgleichen(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(ta.dir, "ffffffffffffffff.age")); !os.IsNotExist(err) {
		t.Error("fremde Datei")
	}
	if _, ok := ta.on.dienste["eeeeeeeeeeeeeeee"]; ok {
		t.Error("fremder Dienst")
	}
	ta.zeit = ta.zeit.Add(7*24*time.Hour + time.Second)
	if w := ta.holen(t, f, "/"); !strings.Contains(w.Body.String(), "Nicht verfügbar") {
		t.Error("abgelaufene Seite")
	}
	if err := ta.Aufraeumen(ctx); err != nil {
		t.Fatal(err)
	}
	u, _ := ta.Liste(ctx)
	grund := map[string]string{}
	for _, x := range u.Freigaben {
		grund[x.ID] = x.Grund
		if x.ID == f.ID && x.Downloads != 3 {
			t.Error(x.Downloads)
		}
	}
	if grund[f.ID] != GrundAblauf || grund[g.ID] != GrundFehler || len(ta.on.dienste) != 0 {
		t.Fatal(grund, ta.on.dienste)
	}
	if ents, _ := filepath.Glob(filepath.Join(ta.dir, "*.age")); len(ents) != 0 {
		t.Fatal(ents)
	}
}

func TestAblageGrenzen(t *testing.T) {
	ta := neueAblage(t)
	ctx := context.Background()
	for _, n := range []Neu{{Tage: 0, Grenze: 1, Groesse: 10}, {Tage: 32, Grenze: 1, Groesse: 10}, {Tage: 1, Grenze: 2, Groesse: 10},
		{Tage: 1, Grenze: 1, Groesse: 0}, {Tage: 1, Grenze: 1, Groesse: math.MaxInt64}, {Tage: 1, Grenze: 1, Groesse: math.MaxInt64 - platzReserve}, {Tage: 1, Grenze: 1, Groesse: 10, Notiz: strings.Repeat("x", 81)},
		{Tage: 1, Grenze: 1, Groesse: 10, Notiz: "a\nb"}, {Tage: 1, Grenze: 1, Groesse: 60 << 20}} {
		if _, err := ta.Anlegen(ctx, n); err == nil {
			t.Errorf("%+v angenommen", n)
		}
	}
	for i := range MaxAktiv {
		if _, err := ta.Anlegen(ctx, Neu{Tage: 1, Grenze: 1, Groesse: 10}); err != nil {
			t.Fatal(i, err)
		}
	}
	if _, err := ta.Anlegen(ctx, Neu{Tage: 1, Grenze: 1, Groesse: 10}); err == nil {
		t.Fatal("21. Freigabe")
	}
	// Liegengebliebene Uploads verschwinden nach einer Stunde ohne Teil;
	// ein langsamer Upload, der noch Teile bekommt, bleibt (Befund F-04).
	u0, _ := ta.Liste(ctx)
	langsam := u0.Freigaben[0].ID
	ta.zeit = ta.zeit.Add(50 * time.Minute)
	if _, err := ta.Teil(ctx, langsam, 0, strings.NewReader("abc")); err != nil {
		t.Fatal(err)
	}
	ta.zeit = ta.zeit.Add(10 * time.Minute)
	ta.Aufraeumen(ctx)
	if u, _ := ta.Liste(ctx); len(u.Freigaben) != 1 || u.Freigaben[0].ID != langsam {
		t.Fatal(len(u.Freigaben))
	}
	ta.zeit = ta.zeit.Add(50 * time.Minute)
	ta.Aufraeumen(ctx)
	if u, _ := ta.Liste(ctx); len(u.Freigaben) != 0 {
		t.Fatal(len(u.Freigaben))
	}
	// Ein Upload, der kein age-Chiffrat ist, wird verworfen.
	id, _ := ta.Anlegen(ctx, Neu{Tage: 1, Grenze: 1, Groesse: 5})
	ta.Teil(ctx, id, 0, strings.NewReader("hallo"))
	if _, err := ta.Fertig(ctx, id); err == nil {
		t.Fatal("kein Chiffrat angenommen")
	}
	if u, _ := ta.Liste(ctx); len(u.Freigaben) != 0 {
		t.Fatal("verworfener Upload sichtbar")
	}
	// Broker ausgefallen: Upload bleibt, Wiederholung gelingt.
	ta.on.fehler = true
	b, _ := os.ReadFile("testdata/probe.age")
	id, _ = ta.Anlegen(ctx, Neu{Tage: 1, Grenze: 1, Groesse: int64(len(b))})
	ta.Teil(ctx, id, 0, bytes.NewReader(b))
	if _, err := ta.Fertig(ctx, id); err == nil {
		t.Fatal("ohne Onion aktiviert")
	}
	ta.on.fehler = false
	if f, err := ta.Fertig(ctx, id); err != nil || f.Status != StatusAktiv {
		t.Fatal(f, err)
	}
	if err := ta.Beenden(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := ta.Beenden(ctx, id); err == nil {
		t.Fatal("zweimal beendet")
	}
}

func TestAblageAPI(t *testing.T) {
	ta := neueAblage(t)
	alt := kontoVon
	t.Cleanup(func() { kontoVon = alt })
	konto := "fw-tordateien"
	kontoVon = func(uint32) string { return konto }
	h := ta.API()
	frage := func(methode, pfad, body string) (int, apiAntwort) {
		r := httptest.NewRequest(methode, "http://ablage"+pfad, strings.NewReader(body))
		r = r.WithContext(context.WithValue(r.Context(), peerKey{}, uint32(999)))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var a apiAntwort
		json.Unmarshal(w.Body.Bytes(), &a)
		return w.Code, a
	}
	b, _ := os.ReadFile("testdata/probe.age")
	code, a := frage("POST", "/v1/freigaben", `{"tage":3,"grenze":10,"groesse":`+strconv.Itoa(len(b))+`,"notiz":"x"}`)
	if code != 200 || !a.OK {
		t.Fatal(code, a)
	}
	id := a.Daten.(map[string]any)["id"].(string)
	if code, a := frage("PUT", "/v1/freigaben/"+id+"/teil?ab=0", string(b)); code != 200 || !a.OK {
		t.Fatal(code, a)
	}
	if code, a := frage("POST", "/v1/freigaben/"+id+"/fertig", ""); code != 200 || !a.OK {
		t.Fatal(code, a)
	}
	if code, a := frage("POST", "/v1/freigaben", `{"tage":99,"grenze":1,"groesse":1}`); code != 422 || !strings.Contains(a.Meldung, "Laufzeit") {
		t.Fatal(code, a)
	}
	if code, _ := frage("POST", "/v1/freigaben", `{"tage":1,"grenze":1,"groesse":1,"pfad":"x"}`); code != 400 {
		t.Fatal(code)
	}
	if code, a := frage("GET", "/v1/freigaben", ""); code != 200 || len(a.Daten.(map[string]any)["freigaben"].([]any)) != 1 {
		t.Fatal(code, a)
	}
	konto = "fw-admin"
	if code, _ := frage("GET", "/v1/freigaben", ""); code != 403 {
		t.Fatal(code)
	}
}

// Befund F-03: Die Höchstgröße folgt dem freien Platz, und eine Datei mit
// genau dieser Größe passt noch (gleiche Regel wie Anlegen).
func TestMaxKlartext(t *testing.T) {
	if MaxKlartext(1<<20, 0) != 0 || MaxKlartext(0, 0) != 0 {
		t.Fatal("Grenzen")
	}
	// Keine feste Obergrenze (v2.9).
	for _, frei := range []uint64{490_000_000, 500_000_000, 999_999_999, 1_100_000_000, 40_000_000_000, 3_000_000_000_000} {
		for _, res := range []int64{0, 100_000_000} {
			k := MaxKlartext(frei, res)
			chiffrat := k + k/4096 + rahmen
			if k > 0 && !passt(chiffrat, frei, res) {
				t.Errorf("frei %d, reserviert %d: %d passt nicht", frei, res, k)
			}
			if passt(k+4096+(k+4096)/4096+rahmen, frei-4096, res) {
				t.Errorf("frei %d, reserviert %d: %d zu knapp", frei, res, k)
			}
		}
	}
	// Bei 490 MB freiem Platz sind es etwa 481 MB.
	if k := MaxKlartext(490_000_000, 0); k < 470_000_000 || k > 490_000_000 {
		t.Fatal(k)
	}
}

// leser liefert die ersten Bytes sofort und den Rest erst nach weiter.
type leser struct {
	teile  [][]byte
	begann chan struct{}
	weiter chan struct{}
	n      int
}

func (l *leser) Read(b []byte) (int, error) {
	if l.n == 1 {
		close(l.begann)
		<-l.weiter
	}
	if l.n >= len(l.teile) {
		return 0, io.EOF
	}
	l.n++
	return copy(b, l.teile[l.n-1]), nil
}

// Audit v2.3, N-7: Ein noch laufender Teil schreibt nach Fertig nicht mehr in
// die aktive Datei; ein neuer Teil löst einen hängenden ab.
func TestTeilGegenFertig(t *testing.T) {
	ta := neueAblage(t)
	ctx := context.Background()
	b, _ := os.ReadFile("testdata/probe.age")
	id, err := ta.Anlegen(ctx, Neu{Tage: 7, Groesse: int64(len(b))})
	if err != nil {
		t.Fatal(err)
	}
	alt := &leser{teile: [][]byte{[]byte("xx"), []byte("yy")}, begann: make(chan struct{}), weiter: make(chan struct{})}
	ende := make(chan error, 1)
	go func() { _, err := ta.Teil(ctx, id, 0, alt); ende <- err }()
	<-alt.begann
	if n, err := ta.Teil(ctx, id, 0, bytes.NewReader(b)); err != nil || n != int64(len(b)) {
		t.Fatal(n, err)
	}
	if _, err := ta.Fertig(ctx, id); err != nil {
		t.Fatal(err)
	}
	close(alt.weiter)
	if err := <-ende; err == nil {
		t.Error("abgelöster Teil meldet Erfolg")
	}
	if got, _ := os.ReadFile(ta.pfad(id, ".age")); !bytes.Equal(got, b) {
		t.Error("aktive Datei verändert")
	}
	if len(ta.schreiber) != 0 {
		t.Error("Schreibrecht übrig")
	}
}

// Audit v2.3, N-13: keine statischen Dateien ohne aktive Freigabe, kein
// Produktname auf der Onion-Seite.
func TestOnionNeutral(t *testing.T) {
	ta := neueAblage(t)
	f := ta.hochladen(t, 0)
	fremd := Freigabe{Onion: strings.Repeat("a", 56)}
	for _, p := range []string{"/", "/stil.css", "/age.js", "/seite.js", "/age-lizenzen.txt"} {
		w := ta.holen(t, f, p)
		if w.Code != 200 {
			t.Errorf("%s: %d", p, w.Code)
		}
		if s := strings.ToLower(w.Body.String()); strings.Contains(s, "wölkchen") || strings.Contains(s, "woelkchen") || strings.Contains(s, "spec.md") {
			t.Errorf("%s nennt das Produkt", p)
		}
		if p != "/" {
			if w := ta.holen(t, fremd, p); w.Code != 404 {
				t.Errorf("%s ohne Freigabe: %d", p, w.Code)
			}
		}
	}
}

// Ein laufender Upload hält nur frei, was er noch braucht: Was schon da ist,
// fehlt im freien Platz bereits (v2.9).
func TestPlatzNebenLaufendemUpload(t *testing.T) {
	ta := neueAblage(t)
	ctx := context.Background()
	const gesamt = 100 << 20
	belegt := func() (n uint64) {
		ents, _ := os.ReadDir(ta.dir)
		for _, e := range ents {
			if i, err := e.Info(); err == nil && strings.HasSuffix(e.Name(), ".teil") {
				n += uint64(i.Size())
			}
		}
		return n
	}
	ta.platz = func() (uint64, uint64, error) { return gesamt - belegt(), gesamt, nil }
	id, err := ta.Anlegen(ctx, Neu{Tage: 1, Grenze: 1, Groesse: 40 << 20})
	if err != nil {
		t.Fatal(err)
	}
	vorher, err := ta.Liste(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for ab := int64(0); ab < 32<<20; ab += MaxTeil {
		if _, err := ta.Teil(ctx, id, ab, bytes.NewReader(make([]byte, MaxTeil))); err != nil {
			t.Fatal(err)
		}
	}
	nachher, err := ta.Liste(ctx)
	if err != nil || nachher.MaxJetzt != vorher.MaxJetzt || nachher.MaxJetzt < 50<<20 {
		t.Fatalf("vorher %d, nachher %d (%v)", vorher.MaxJetzt, nachher.MaxJetzt, err)
	}
	if _, err := ta.Anlegen(ctx, Neu{Tage: 1, Grenze: 1, Groesse: nachher.MaxJetzt}); err != nil {
		t.Fatal(err)
	}
}
