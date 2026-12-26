package lernen

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/konto"
)

var testParams = konto.Argon2Params{MemoryKiB: 19 * 1024, Time: 2, Threads: 1}

func TestNamen(t *testing.T) {
	for _, n := range []string{"Max", "lena_2", "Jörg-Ü", "abc", "Straße", "a1b2c3d4e5f6g7h8i9j0"} {
		if err := NamePruefen(NameBereinigen(n)); err != nil {
			t.Errorf("%q abgelehnt: %v", n, err)
		}
	}
	for n, want := range map[string]error{
		"ab": ErrNameLaenge, "abcdefghijklmnopqrstu": ErrNameLaenge, "Max Muster": ErrNameZeichen, "max.m": ErrNameZeichen,
		"Émile": ErrNameZeichen, "123": ErrNameForm, "-max": ErrNameForm, "max_": ErrNameForm, "ma​x": ErrNameZeichen,
		"Scheiße": ErrNameGesperrt, "superKacke9": ErrNameGesperrt, "Sch31sse": ErrNameGesperrt, "FUCKER": ErrNameGesperrt,
		"Arsch": ErrNameGesperrt, "admin": ErrNameGesperrt, "a_r_s_c_h": ErrNameGesperrt,
	} {
		if err := NamePruefen(NameBereinigen(n)); !errors.Is(err, want) {
			t.Errorf("%q: %v, erwartet %v", n, err, want)
		}
	}
	// Mehrdeutige Wörter nur als ganzer Name.
	for _, n := range []string{"Barsch", "Klasse5", "Passau", "Dickens", "Sebastian"} {
		if err := NamePruefen(n); err != nil {
			t.Errorf("%q fälschlich gesperrt: %v", n, err)
		}
	}
	gleich := [][2]string{{"OTTO", "0tt0"}, {"Lili", "L1l1"}, {"Ida", "lda"}, {"Jörg", "Joerg"}, {"Sus", "5u5"}, {"Bob", "808"},
		{"max-mia", "maxmia"}, {"Max_1", "MAXI"}, {"Groß", "gross"}}
	for _, p := range gleich {
		if Grundform(p[0]) != Grundform(p[1]) {
			t.Errorf("%q und %q sollten gleich sein (%q, %q)", p[0], p[1], Grundform(p[0]), Grundform(p[1]))
		}
	}
	if Grundform("Mia") == Grundform("Max") {
		t.Fatal("verschiedene Namen gleich")
	}
}

func TestEEAufgaben(t *testing.T) {
	for id, erg := range map[string]int{"mul-3-4": 12, "mul-20-20": 400, "div-12-3": 4, "div-400-20": 20, "div-1-1": 1, "mul-11-1": 11} {
		a, ok := EEAufgabeLesen(id)
		if !ok || a.Ergebnis != erg {
			t.Errorf("%s: %v %+v", id, ok, a)
		}
	}
	for _, id := range []string{"mul-0-3", "mul-03-4", "mul-21-1", "div-13-3", "div-420-20", "div-12-0", "add-1-1", "mul-1-1 ", "div-441-21", "mul-1-1-1", ""} {
		if _, ok := EEAufgabeLesen(id); ok {
			t.Errorf("%q angenommen", id)
		}
	}
	n := 0
	for r := eeGrossMin; r <= eeGrossMax; r++ {
		n += len(eeReihen[r])
		for _, id := range eeReihen[r] {
			if a, ok := EEAufgabeLesen(id); !ok || a.Ring() != r {
				t.Fatalf("Reihe %d: %s", r, id)
			}
		}
	}
	if n != 2*(400-100) {
		t.Fatalf("Reihen enthalten %d Aufgaben", n)
	}
}

func TestEEWertung(t *testing.T) {
	st := map[string]EEZaehler{}
	if a, _ := EEWertung(st); a != "" {
		t.Fatal(a)
	}
	for i, id := range eeKleineMal {
		st[id] = EEZaehler{1, 0}
		a, _ := EEWertung(st)
		want := ""
		switch {
		case i+1 >= 90:
			want = EESilber
		case i+1 >= 50:
			want = EEDaumen
		case i+1 >= 25:
			want = EEDaumenSW
		}
		if a != want {
			t.Fatalf("%d beantwortet: %q, erwartet %q", i+1, a, want)
		}
	}
	for _, id := range eeKleineMal {
		st[id] = EEZaehler{1, 1}
	}
	if a, s := EEWertung(st); a != EEGold || s != 0 {
		t.Fatal(a, s)
	}
	for _, id := range eeReihen[11] {
		st[id] = EEZaehler{1, 1}
	}
	for _, id := range eeReihen[13] {
		st[id] = EEZaehler{1, 1}
	}
	if _, s := EEWertung(st); s != 1 {
		t.Fatalf("Sterne %d", s)
	}
}

func TestErdkundigKatalog(t *testing.T) {
	if erdkundig.alle != 411 || erdkundig.kroneSW != 103 || erdkundig.kroneSilber != 206 || len(erdkundig.varianten) != 15 {
		t.Fatalf("Katalog: %d Fragen, Kronen %d/%d, %d Spielarten", erdkundig.alle, erdkundig.kroneSW, erdkundig.kroneSilber, len(erdkundig.varianten))
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node fehlt; Abgleich mit erdkundig.html übersprungen")
	}
	cmd := exec.Command(node, "tools/erdkundig-katalog.mjs", "--pruefen")
	cmd.Dir = "../.."
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, erdKatalogJSON) {
		t.Fatal("erdkundig_katalog.json passt nicht zu erdkundig.html: node tools/erdkundig-katalog.mjs ausführen")
	}
}

func TestErdWertung(t *testing.T) {
	zr := map[string]bool{}
	v := erdkundig.varianten[0]
	for _, q := range v.Fragen {
		zr[q] = true
	}
	abz, kr := ErdWertung(zr)
	if len(abz) != 1 || abz[0] != v.ID || len(kr) != 0 {
		t.Fatal(abz, kr)
	}
	for q := range erdkundig.frage {
		zr[q] = true
	}
	abz, kr = ErdWertung(zr)
	if len(abz) != 15 || strings.Join(kr, ",") != "bw,silver,gold" {
		t.Fatal(abz, kr)
	}
	zr[v.Fragen[0]] = false
	abz, kr = ErdWertung(zr)
	if len(abz) != 14 || strings.Join(kr, ",") != "bw,silver" {
		t.Fatal(abz, kr)
	}
}

func TestSerie(t *testing.T) {
	tage := map[string]bool{"2026-12-10": true, "2026-12-11": true, "2026-12-08": true}
	if n := Serie(tage, "2026-12-12"); n != 2 {
		t.Fatal(n)
	}
	if n := Serie(tage, "2026-12-11"); n != 2 {
		t.Fatal(n)
	}
	if n := Serie(tage, "2026-12-13"); n != 0 {
		t.Fatal(n)
	}
	// Zeitumstellung: Ende März zählt durchgehend.
	if n := Serie(map[string]bool{"2027-03-27": true, "2027-03-28": true, "2027-03-29": true}, "2027-03-29"); n != 3 {
		t.Fatal(n)
	}
}

type uhr struct{ t time.Time }

func (u *uhr) now() time.Time      { return u.t }
func (u *uhr) vor(d time.Duration) { u.t = u.t.Add(d) }
func neueUhr() *uhr                { return &uhr{time.Date(2026, 12, 12, 9, 0, 0, 0, Berlin)} }
func schluessel() []byte           { return bytes.Repeat([]byte{7}, 32) }
func testStore(t *testing.T) (*Store, *uhr) {
	t.Helper()
	st, err := Oeffnen(filepath.Join(t.TempDir(), "lernen.db"), schluessel())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Schliessen() })
	u := neueUhr()
	st.SetNow(u.now)
	return st, u
}

func TestCodes(t *testing.T) {
	ctx := context.Background()
	st, u := testStore(t)
	if _, _, err := st.StapelAnlegen(ctx, "", 3); err == nil {
		t.Fatal("leere Bezeichnung angenommen")
	}
	if _, _, err := st.StapelAnlegen(ctx, "x", 501); err == nil {
		t.Fatal("501 Codes angenommen")
	}
	if _, _, err := st.StapelAnlegen(ctx, "a\nb", 1); err == nil {
		t.Fatal("Steuerzeichen angenommen")
	}
	s1, codes, err := st.StapelAnlegen(ctx, "Klasse 3b", 30)
	if err != nil || len(codes) != 30 || s1.Anzahl != 30 {
		t.Fatal(err, len(codes))
	}
	seen := map[string]bool{}
	for _, c := range codes {
		if len(c) != codeLaenge || seen[c] || CodeNormalisieren(strings.ToLower(CodeAnzeige(c))) != c {
			t.Fatalf("Code %q", c)
		}
		seen[c] = true
	}
	for _, x := range []string{"", "ABC", "ACD-EFG-HJK-MN0", "ACDEFGHJKMNPQ", strings.Repeat("A", 100)} {
		if CodeNormalisieren(x) != "" {
			t.Errorf("%q normalisiert", x)
		}
	}
	// Einlösen: genau einmal.
	if _, err := st.KontoAnlegen(ctx, "Mia", "pw", codes[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := st.KontoAnlegen(ctx, "Max", "pw", codes[0]); !errors.Is(err, ErrCode) {
		t.Fatal("Code zweimal eingelöst:", err)
	}
	// Gleicher Name in anderer Schreibweise verbraucht den Code nicht.
	if _, err := st.KontoAnlegen(ctx, "M1A", "pw", codes[1]); !errors.Is(err, ErrNameVergeben) {
		t.Fatal(err)
	}
	if err := st.CodeVorpruefen(ctx, codes[1]); err != nil {
		t.Fatal("Code nach Namensfehler verbraucht")
	}
	// Ein Code eines anderen Schlüssels gilt nicht (nur Prüfwerte gespeichert).
	var n int
	st.db.QueryRow(`SELECT count(*) FROM code`).Scan(&n)
	if n != 29 {
		t.Fatal(n)
	}
	// Widerruf.
	s2, c2, _ := st.StapelAnlegen(ctx, "Familie", 2)
	if err := st.StapelWiderrufen(ctx, s2.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.CodeVorpruefen(ctx, c2[0]); !errors.Is(err, ErrCode) {
		t.Fatal("widerrufener Code gilt")
	}
	if err := st.StapelWiderrufen(ctx, s2.ID); err == nil {
		t.Fatal("doppelter Widerruf")
	}
	// Ablauf nach acht Wochen.
	u.vor(CodeGueltig - time.Second)
	if err := st.CodeVorpruefen(ctx, codes[2]); err != nil {
		t.Fatal(err)
	}
	u.vor(time.Second)
	if err := st.CodeVorpruefen(ctx, codes[2]); !errors.Is(err, ErrCode) {
		t.Fatal("abgelaufener Code gilt")
	}
	b, err := st.Pflegen(ctx)
	if err != nil || b.Stapel != 2 {
		t.Fatal(b, err)
	}
	if l, _ := st.StapelListe(ctx); len(l) != 0 {
		t.Fatal(l)
	}
	// Grenze offener Codes.
	for i := 0; i < OffeneCodesMax/StapelMax; i++ {
		if _, _, err := st.StapelAnlegen(ctx, "voll", StapelMax); err != nil {
			t.Fatal(i, err)
		}
	}
	if _, _, err := st.StapelAnlegen(ctx, "zu viel", 1); !errors.Is(err, ErrCodesVoll) {
		t.Fatal(err)
	}
}

func kontoMitCode(t *testing.T, st *Store, name string) int64 {
	t.Helper()
	_, c, err := st.StapelAnlegen(context.Background(), "t", 1)
	if err != nil {
		t.Fatal(err)
	}
	id, err := st.KontoAnlegen(context.Background(), name, "pw", c[0])
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestSpielstaendeUndBestenliste(t *testing.T) {
	ctx := context.Background()
	st, u := testStore(t)
	mia := kontoMitCode(t, st, "Mia")
	max := kontoMitCode(t, st, "Max")
	if _, _, _, err := st.EEAntwort(ctx, mia, "mul-3-0", 0); !errors.Is(err, ErrAufgabe) {
		t.Fatal(err)
	}
	s, ok, heute, err := st.EEAntwort(ctx, mia, "mul-3-4", 12)
	if err != nil || !ok || heute != 1 || s.Richtig != 1 || s.Fehlerwert == nil || *s.Fehlerwert != 0 {
		t.Fatal(s, ok, heute, err)
	}
	s, ok, _, _ = st.EEAntwort(ctx, mia, "mul-3-4", 13)
	if ok || s.Falsch != 1 || s.ZuletztRichtig || *s.Fehlerwert < 0.19 || *s.Fehlerwert > 0.21 {
		t.Fatal(s, ok)
	}
	s, _, _, _ = st.EEAntwort(ctx, mia, "div-12-3", 4)
	if s.Fehlerwert != nil || !s.ZuletztRichtig {
		t.Fatal(s)
	}
	// Unter zehn Antworten: noch nicht in der Bestenliste.
	if l, _ := st.Bestenliste(ctx, AppEinmaleins, mia); len(l) != 0 {
		t.Fatal(l)
	}
	for i := 0; i < 7; i++ {
		st.EEAntwort(ctx, mia, "mul-1-1", 1)
	}
	l, _ := st.Bestenliste(ctx, AppEinmaleins, mia)
	if len(l) != 1 || l[0].Name != "Mia" || !l[0].Eigenes || l[0].Aufgaben != 10 || l[0].Tage != 1 || l[0].Serie != 1 {
		t.Fatalf("%+v", l)
	}
	// Erdkundig getrennt: Mia erscheint dort erst nach einem Übungstag.
	if l, _ := st.Bestenliste(ctx, AppErdkundig, mia); len(l) != 0 {
		t.Fatal(l)
	}
	if _, err := st.ErdAntwort(ctx, max, "v99:XX", true); !errors.Is(err, ErrAufgabe) {
		t.Fatal(err)
	}
	v := erdkundig.varianten[1]
	var d ErdStandDaten
	for _, q := range v.Fragen {
		if d, err = st.ErdAntwort(ctx, max, q, true); err != nil {
			t.Fatal(err)
		}
	}
	if d.Abzeichen[v.ID] != "2026-12-12" || d.Gesamt != len(v.Fragen) || d.Fragen[v.Fragen[0]].L != 1 {
		t.Fatalf("%+v", d)
	}
	d, _ = st.ErdAntwort(ctx, max, v.Fragen[0], false)
	if _, ok := d.Abzeichen[v.ID]; ok || d.Fragen[v.Fragen[0]] != (ErdFrage{0, 2, 1}) {
		t.Fatalf("%+v", d)
	}
	l, _ = st.Bestenliste(ctx, AppErdkundig, mia)
	if len(l) != 1 || l[0].Name != "Max" || l[0].Eigenes {
		t.Fatalf("%+v", l)
	}
	// Kronen bleiben, auch wenn Antworten später falsch werden.
	for q := range erdkundig.frage {
		st.ErdAntwort(ctx, mia, q, true)
	}
	d, _ = st.ErdStand(ctx, mia)
	if d.Gold == nil || d.Silber == nil || d.KroneSW == nil || len(d.Abzeichen) != 15 {
		t.Fatalf("%+v", d)
	}
	for q := range erdkundig.frage {
		st.ErdAntwort(ctx, mia, q, false)
	}
	d, _ = st.ErdStand(ctx, mia)
	if d.Gold == nil || len(d.Abzeichen) != 0 {
		t.Fatalf("%+v", d)
	}
	// Tagesgrenze.
	u.vor(24 * time.Hour)
	st.db.Exec(`UPDATE tag SET anzahl = ? WHERE konto = ?`, TagesMax, mia)
	st.db.Exec(`INSERT INTO tag (konto, app, tag, anzahl) VALUES (?, 'einmaleins', ?, ?)`, mia, Tag(u.now()), TagesMax)
	if _, _, _, err := st.EEAntwort(ctx, mia, "mul-1-1", 1); !errors.Is(err, ErrTagesgrenze) {
		t.Fatal(err)
	}
	// Deaktiviert: sofort raus aus der Bestenliste, keine Antworten mehr.
	st.Deaktivieren(ctx, max)
	if l, _ := st.Bestenliste(ctx, AppErdkundig, 0); len(l) != 1 || l[0].Name != "Mia" {
		t.Fatalf("%+v", l)
	}
	if _, err := st.ErdAntwort(ctx, max, v.Fragen[0], true); !errors.Is(err, ErrUnbekannt) {
		t.Fatal(err)
	}
}

func TestPflegeUndStatistik(t *testing.T) {
	ctx := context.Background()
	st, u := testStore(t)
	var ids []int64
	for _, n := range []string{"Anna", "Bert", "Cora", "Dino", "Emil", "Finn"} {
		ids = append(ids, kontoMitCode(t, st, n))
	}
	stat, _ := st.StatistikLesen(ctx)
	if stat.Konten.Wert != 6 || !stat.Zeilen[0].Aktive[0].Verborgen {
		t.Fatalf("%+v", stat)
	}
	for _, id := range ids[:5] {
		for i := 0; i < 4; i++ {
			st.EEAntwort(ctx, id, "mul-2-2", 4)
		}
	}
	stat, _ = st.StatistikLesen(ctx)
	z := stat.Zeilen[0]
	if z.Aktive[0].Wert != 5 || z.Antworten[0].Wert != 20 || z.JeKontoUndTag[0].Wert != 4 || !stat.Zeilen[2].Aktive[0].Verborgen {
		t.Fatalf("%+v", z)
	}
	// Selbstlöschung: 24 Stunden deaktiviert, Wiederherstellung möglich.
	st.Deaktivieren(ctx, ids[0])
	u.vor(23 * time.Hour)
	if err := st.Reaktivieren(ctx, ids[0]); err != nil {
		t.Fatal(err)
	}
	if k, _ := st.KontoNachID(ctx, ids[0]); k.Deaktiviert != nil {
		t.Fatal("nicht reaktiviert")
	}
	st.Deaktivieren(ctx, ids[0])
	u.vor(LoeschFrist)
	st.Reaktivieren(ctx, ids[0])
	if b, _ := st.Pflegen(ctx); b.Selbstgeloescht != 1 {
		t.Fatal(b)
	}
	if _, err := st.KontoNachID(ctx, ids[0]); !errors.Is(err, ErrUnbekannt) {
		t.Fatal(err)
	}
	// Inaktivität: zwölf Monate ohne gespielten Tag in einer der beiden Apps.
	u.vor(365*24*time.Hour - 49*time.Hour)
	st.ErdAntwort(ctx, ids[1], erdkundig.varianten[0].Fragen[0], true)
	u.vor(48 * time.Hour)
	b, _ := st.Pflegen(ctx)
	if b.Inaktiv != 4 {
		t.Fatalf("%+v", b)
	}
	l, _ := st.Konten(ctx)
	if len(l) != 1 || l[0].Name != "Bert" || l[0].Monat != "2026-12" {
		t.Fatalf("%+v", l)
	}
	if err := st.Pruefen(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestSitzungen(t *testing.T) {
	u := neueUhr()
	sz := NeueSitzungen(u.now)
	tok, _ := sz.Neu(1, 1)
	if k, v, ok := sz.Pruefen(tok); !ok || k != 1 || v != 1 {
		t.Fatal("Sitzung ungültig")
	}
	u.vor(SitzungLeerlauf - time.Minute)
	if _, _, ok := sz.Pruefen(tok); !ok {
		t.Fatal("vor Ablauf ungültig")
	}
	u.vor(SitzungLeerlauf - time.Minute)
	if _, _, ok := sz.Pruefen(tok); !ok {
		t.Fatal("Interaktion verlängert nicht")
	}
	u.vor(SitzungLeerlauf)
	if _, _, ok := sz.Pruefen(tok); ok {
		t.Fatal("nach zwölf Stunden Leerlauf gültig")
	}
	for i := 0; i < SitzungenJeKonto+3; i++ {
		sz.Neu(2, 1)
	}
	if sz.Anzahl() != SitzungenJeKonto {
		t.Fatal(sz.Anzahl())
	}
	sz.KontoBeenden(2)
	if sz.Anzahl() != 0 {
		t.Fatal(sz.Anzahl())
	}
	for _, x := range []string{"", "abc", strings.Repeat("A", 43), tok + "x"} {
		if _, _, ok := sz.Pruefen(x); ok {
			t.Fatal(x)
		}
	}
}

// --- HTTP ----------------------------------------------------------------

type client struct {
	t      *testing.T
	h      http.Handler
	cookie string
	ip     string
}

func (c *client) do(method, pfad string, body any, mod ...func(*http.Request)) (int, map[string]any, http.Header) {
	c.t.Helper()
	var r *http.Request
	if body != nil {
		var b []byte
		if s, ok := body.(string); ok {
			b = []byte(s)
		} else {
			b, _ = json.Marshal(body)
		}
		r = httptest.NewRequest(method, pfad, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequest(method, pfad, nil)
	}
	r.Host = "lernen.example.org"
	r.Header.Set("Origin", "https://lernen.example.org")
	r.Header.Set(ClientIPHeader, c.ip)
	if c.cookie != "" {
		r.AddCookie(&http.Cookie{Name: CookieName, Value: c.cookie})
	}
	for _, m := range mod {
		m(r)
	}
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, r)
	for _, ck := range w.Result().Cookies() {
		if ck.Name == CookieName {
			if !ck.Secure || !ck.HttpOnly || ck.SameSite != http.SameSiteStrictMode || ck.Path != "/" {
				c.t.Fatalf("Cookie ungeschützt: %+v", ck)
			}
			c.cookie = ck.Value
			if ck.MaxAge < 0 {
				c.cookie = ""
			}
		}
	}
	var m map[string]any
	json.Unmarshal(w.Body.Bytes(), &m)
	if m == nil {
		var l []any
		if json.Unmarshal(w.Body.Bytes(), &l) == nil {
			m = map[string]any{"liste": l}
		}
	}
	return w.Code, m, w.Header()
}

func testServer(t *testing.T) (*Server, *Store, *uhr) {
	t.Helper()
	st, u := testStore(t)
	s, err := NeuerServer(Konfig{Hauptdomain: "Example.org", Argon2: testParams, Now: u.now}, st)
	if err != nil {
		t.Fatal(err)
	}
	return s, st, u
}

func TestHTTPAblauf(t *testing.T) {
	s, st, u := testServer(t)
	h := http.HandlerFunc(s.serve)
	c := &client{t: t, h: h, ip: "192.0.2.10"}
	_, codes, _ := st.StapelAnlegen(context.Background(), "Klasse", 3)

	// Fremder Host, fremde Herkunft, falscher Inhaltstyp, unbekannte Felder.
	if code, _, _ := c.do("GET", "/", nil, func(r *http.Request) { r.Host = "evil.example" }); code != http.StatusMisdirectedRequest {
		t.Fatal(code)
	}
	anlegen := map[string]string{"name": "Mia", "passwort": "geheim", "code": strings.ToLower(CodeAnzeige(codes[0]))}
	if code, _, _ := c.do("POST", "/api/konto", anlegen, func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }); code != http.StatusForbidden {
		t.Fatal(code)
	}
	if code, _, _ := c.do("POST", "/api/konto", anlegen, func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }); code != http.StatusBadRequest {
		t.Fatal(code)
	}
	for _, roh := range []string{`{"name":"Mia","passwort":"geheim","code":"x","admin":true}`, `{"name":"Mia","name":"Max","passwort":"geheim","code":"x"}`,
		`{"name":"Mia","passwort":"geheim"}`, `[]`, `{"name":1,"passwort":"geheim","code":"x"}`, strings.Repeat(" ", 5000)} {
		if code, _, _ := c.do("POST", "/api/konto", roh); code != http.StatusBadRequest {
			t.Fatalf("%s: %d", roh, code)
		}
	}
	// Ohne Anmeldung: keine Bestenliste, kein Stand.
	for _, p := range []string{"/api/einmaleins/bestenliste", "/api/erdkundig/bestenliste", "/api/einmaleins/stand"} {
		if code, _, _ := c.do("GET", p, nil); code != http.StatusUnauthorized {
			t.Fatal(p, code)
		}
	}
	if code, m, _ := c.do("POST", "/api/konto", map[string]string{"name": "Mia", "passwort": "kurz", "code": codes[0]}); code != 400 || !strings.Contains(m["fehler"].(string), "6 bis 128") {
		t.Fatal(code, m)
	}
	if code, m, _ := c.do("POST", "/api/konto", map[string]string{"name": "Mia", "passwort": "geheim", "code": "ACD-EFG-HJK-MNP"}); code != 400 || !strings.Contains(m["fehler"].(string), "Einladungscode") {
		t.Fatal(code, m)
	}
	if code, m, _ := c.do("POST", "/api/konto", anlegen); code != 200 || m["name"] != "Mia" || c.cookie == "" {
		t.Fatal(code, m)
	}
	if _, m, _ := c.do("GET", "/api/sitzung", nil); m["angemeldet"] != true {
		t.Fatal(m)
	}
	// Antworten: der Server bewertet selbst.
	code, m, _ := c.do("POST", "/api/einmaleins/antwort", map[string]any{"aufgabe": "mul-7-8", "antwort": 56})
	if code != 200 || m["richtig"] != true || m["heute"].(float64) != 1 {
		t.Fatal(code, m)
	}
	if _, m, _ := c.do("POST", "/api/einmaleins/antwort", map[string]any{"aufgabe": "mul-7-8", "antwort": 54}); m["richtig"] != false {
		t.Fatal(m)
	}
	if code, _, _ := c.do("POST", "/api/einmaleins/antwort", map[string]any{"aufgabe": "mul-7-8'; DROP TABLE konto;--", "antwort": 1}); code != 400 {
		t.Fatal(code)
	}
	if code, _, _ := c.do("POST", "/api/einmaleins/antwort", map[string]any{"aufgabe": "mul-7-8", "antwort": 1.5}); code != 400 {
		t.Fatal(code)
	}
	if code, _, _ := c.do("POST", "/api/erdkundig/antwort", map[string]any{"frage": "v1:BW:c", "richtig": true}); code != 200 {
		t.Fatal(code)
	}
	// Grenze je Konto: zu schnelle Antworten werden abgelehnt.
	abgelehnt := false
	for i := 0; i < 40; i++ {
		if code, _, _ := c.do("POST", "/api/einmaleins/antwort", map[string]any{"aufgabe": "mul-2-2", "antwort": 4}); code == http.StatusTooManyRequests {
			abgelehnt = true
			break
		}
	}
	if !abgelehnt {
		t.Fatal("keine Grenze je Konto")
	}
	u.vor(time.Minute)
	if code, m, _ := c.do("GET", "/api/einmaleins/bestenliste", nil); code != 200 || len(m["liste"].([]any)) != 1 {
		t.Fatal(code, m)
	}
	// Abmelden und Anmelden; falsches Passwort; Gleichklang des Namens.
	c.do("POST", "/api/abmelden", map[string]string{})
	if c.cookie != "" {
		t.Fatal("Cookie nicht gelöscht")
	}
	if code, _, _ := c.do("POST", "/api/anmelden", map[string]string{"name": "Mia", "passwort": "falsch"}); code != 401 {
		t.Fatal(code)
	}
	if code, _, _ := c.do("POST", "/api/anmelden", map[string]string{"name": "Unbekannt", "passwort": "geheim"}); code != 401 {
		t.Fatal(code)
	}
	if code, m, _ := c.do("POST", "/api/anmelden", map[string]string{"name": "M1A", "passwort": "geheim"}); code != 200 || m["name"] != "Mia" {
		t.Fatal(code, m)
	}
	// Selbst löschen: Passwort nötig; sofort abgemeldet; Anmeldung in 24 h stellt wieder her.
	if code, _, _ := c.do("POST", "/api/konto/loeschen", map[string]string{"passwort": "falsch"}); code != 403 {
		t.Fatal(code)
	}
	if code, _, _ := c.do("POST", "/api/konto/loeschen", map[string]string{"passwort": "geheim"}); code != 200 || c.cookie != "" {
		t.Fatal(code)
	}
	if code, _, _ := c.do("POST", "/api/anmelden", map[string]string{"name": "Mia", "passwort": "geheim"}); code != 200 {
		t.Fatal(code)
	}
	// Passwort ändern beendet andere Sitzungen.
	c2 := &client{t: t, h: h, ip: "192.0.2.11"}
	c2.do("POST", "/api/anmelden", map[string]string{"name": "Mia", "passwort": "geheim"})
	if code, _, _ := c.do("POST", "/api/konto/passwort", map[string]string{"alt": "geheim", "neu": "neues-pw"}); code != 200 {
		t.Fatal(code)
	}
	if code, _, _ := c2.do("GET", "/api/einmaleins/stand", nil); code != 401 {
		t.Fatal("alte Sitzung gilt nach Passwortänderung", code)
	}
	if code, m, _ := c.do("GET", "/api/einmaleins/stand", nil); code != 200 || len(m["aufgaben"].([]any)) != 2 {
		t.Fatal(code, m)
	}
	// Admin löscht: Sitzung endet sofort.
	ops := s.Ops()
	k, _ := st.KontoNachName(context.Background(), "Mia")
	if _, err := ops["konto.loeschen"].Run(context.Background(), "fw-admin", json.RawMessage(`{"id":`+kontoSchluessel(k.ID)+`}`)); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := c.do("GET", "/api/einmaleins/stand", nil); code != 401 {
		t.Fatal(code)
	}
}

func TestHTTPAnmeldegrenzen(t *testing.T) {
	s, st, _ := testServer(t)
	h := http.HandlerFunc(s.serve)
	_, codes, _ := st.StapelAnlegen(context.Background(), "Klasse", 1)
	c := &client{t: t, h: h, ip: "198.51.100.1"}
	c.do("POST", "/api/konto", map[string]string{"name": "Ole", "passwort": "geheim", "code": codes[0]})
	c.do("POST", "/api/abmelden", map[string]string{})
	// Je Konto streng: nach zehn Fehlversuchen auch das richtige Passwort warten lassen.
	for i := 0; i < 10; i++ {
		ip := &client{t: t, h: h, ip: "203.0.113." + string(rune('1'+i))}
		if code, _, _ := ip.do("POST", "/api/anmelden", map[string]string{"name": "Ole", "passwort": "falsch"}); code != 401 {
			t.Fatal(i, code)
		}
	}
	if code, _, _ := c.do("POST", "/api/anmelden", map[string]string{"name": "0LE", "passwort": "geheim"}); code != http.StatusTooManyRequests {
		t.Fatal(code)
	}
	// Ein anderes Konto derselben Adresse (Schulnetz) bleibt frei.
	if code, _, _ := c.do("POST", "/api/anmelden", map[string]string{"name": "Pia", "passwort": "egal12"}); code != 401 {
		t.Fatal(code)
	}
}

func TestSeitenUndCSP(t *testing.T) {
	s, _, _ := testServer(t)
	h := http.HandlerFunc(s.serve)
	c := &client{t: t, h: h, ip: "192.0.2.1"}
	for _, sp := range Spiele {
		r := httptest.NewRequest("GET", "/"+sp.Datei, nil)
		r.Host = "lernen.example.org"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		csp := w.Header().Get("Content-Security-Policy")
		if w.Code != 200 || strings.Contains(csp, "unsafe") || !strings.Contains(csp, "script-src 'sha256-") || !strings.Contains(csp, "connect-src 'self'") {
			t.Fatalf("%s: %d %s", sp.Datei, w.Code, csp)
		}
		if bytes.Contains(w.Body.Bytes(), []byte(platzhalterDomain)) || bytes.Contains(w.Body.Bytes(), []byte(platzhalterAusgeschrieben)) {
			t.Fatalf("%s: Platzhalter nicht ersetzt", sp.Datei)
		}
		// Kontaktadressen nur maskiert (SPEC.md 10.5): nie zusammenhängend
		// im Quelltext, dafür ausgeschrieben und mit den Stilregeln.
		lokal := map[string]string{"einmaleins.html": "1x1", "erdkundig.html": "erdkundig"}[sp.Datei]
		if bytes.Contains(w.Body.Bytes(), []byte("@example.org")) || !bytes.Contains(w.Body.Bytes(), []byte("("+lokal+" [at] example [punkt] org)")) ||
			!bytes.Contains(w.Body.Bytes(), []byte(`.fw-adr-d::before{content:"@"}`)) {
			t.Fatalf("%s: Kontaktadresse nicht maskiert", sp.Datei)
		}
		if strings.Count(csp, "'sha256-") != bytes.Count(w.Body.Bytes(), []byte("<script>"))+bytes.Count(w.Body.Bytes(), []byte("<style>")) {
			t.Fatalf("%s: Hashes passen nicht zu den eingebetteten Blöcken", sp.Datei)
		}
		// Kein Skript mit Attributen (das Muster der Hashes kennt nur <script>).
		if bytes.Contains(w.Body.Bytes(), []byte("<script ")) || bytes.Contains(w.Body.Bytes(), []byte("<style ")) {
			t.Fatalf("%s: Skript- oder Stilblock mit Attributen", sp.Datei)
		}
	}
	for _, p := range []string{"/", "/datenschutz/", "/sw.js", "/einmaleins.webmanifest", "/erdkundig.webmanifest", "/symbole/einmaleins-192.png", "/symbole/lernspiele.svg", "/robots.txt"} {
		if code, _, _ := c.do("GET", p, nil); code != 200 {
			t.Fatal(p, code)
		}
	}
	if code, _, _ := c.do("GET", "/../lernen.db", nil); code != 404 {
		t.Fatal(code)
	}
	if code, _, _ := c.do("POST", "/", "{}"); code != http.StatusMethodNotAllowed {
		t.Fatal(code)
	}
	_, m, _ := c.do("GET", "/datenschutz/", nil)
	_ = m
	r := httptest.NewRequest("GET", "/datenschutz/", nil)
	r.Host = "lernen.example.org"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if !strings.Contains(w.Body.String(), "1x1 [at] example [punkt] org") || !strings.Contains(w.Body.String(), "erdkundig [at] example [punkt] org") || !strings.Contains(w.Body.String(), "https://example.org/impressum/") {
		t.Fatal("Datenschutz ohne Kontakt oder Impressum")
	}
	for _, p := range []string{"/", "/datenschutz/"} {
		r := httptest.NewRequest("GET", p, nil)
		r.Host = "lernen.example.org"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if strings.Contains(w.Body.String(), "@example.org") || !strings.Contains(w.Body.String(), `<span class="fw-adr-d">example.org</span><span class="fw-adr-l">1x1</span>`) {
			t.Fatalf("%s: Kontaktadresse nicht maskiert:\n%s", p, w.Body.String())
		}
	}
}

func TestAdminOps(t *testing.T) {
	s, st, _ := testServer(t)
	ops := s.Ops()
	ctx := context.Background()
	if _, err := ops["stapel.anlegen"].Run(ctx, "fw-admin", json.RawMessage(`{"bezeichnung":"","anzahl":3}`)); err == nil || !strings.Contains(err.Error(), "Bezeichnung") {
		t.Fatal(err)
	}
	v, err := ops["stapel.anlegen"].Run(ctx, "fw-admin", json.RawMessage(`{"bezeichnung":"Klasse 4a","anzahl":25}`))
	if err != nil {
		t.Fatal(err)
	}
	ns := v.(NeuerStapel)
	if len(ns.Codes) != 25 || len(ns.Codes[0]) != 15 {
		t.Fatal(ns.Codes)
	}
	id := kontoMitCode(t, st, "Tom")
	if _, err := ops["konto.passwort"].Run(ctx, "fw-admin", json.RawMessage(`{"id":`+kontoSchluessel(id)+`,"passwort":"neu123"}`)); err != nil {
		t.Fatal(err)
	}
	k, _ := st.KontoNachID(ctx, id)
	if ok, _ := konto.Verify("neu123", k.Pruefwert); !ok || k.Version != 2 {
		t.Fatal("Passwort nicht gesetzt")
	}
	if _, err := ops["konto.passwort"].Run(ctx, "fw-admin", json.RawMessage(`{"id":999,"passwort":"neu123"}`)); err == nil {
		t.Fatal("unbekanntes Konto")
	}
	if _, err := ops["stapel.widerrufen"].Run(ctx, "fw-admin", json.RawMessage(`{"id":`+kontoSchluessel(ns.Stapel.ID)+`}`)); err != nil {
		t.Fatal(err)
	}
	l, _ := ops["stapel"].Run(ctx, "fw-admin", json.RawMessage(`{}`))
	if sl := l.([]StapelAntwort); len(sl) != 2 || !sl[1].Widerrufen {
		t.Fatalf("%+v", sl)
	}
	if _, err := ops["pruefen"].Run(ctx, "root", json.RawMessage(`{}`)); err != nil {
		t.Fatal(err)
	}
	for op, o := range ops {
		for _, k := range o.Erlaubt {
			if k != "fw-admin" && k != "root" && k != "fw-monitor" {
				t.Fatalf("%s erlaubt %s", op, k)
			}
		}
		if op != "status" && op != "pruefen" && (len(o.Erlaubt) != 1 || o.Erlaubt[0] != "fw-admin") {
			t.Fatalf("%s nicht nur für den Adminbereich", op)
		}
	}
}

func TestMain(m *testing.M) {
	os.Exit(m.Run())
}

// TestGleichzeitigeFehlversuche: Viele gleichzeitige falsche Anmeldungen kommen
// nicht an der Grenze je Konto vorbei, und richtige zählen nicht als Versuch.
func TestGleichzeitigeFehlversuche(t *testing.T) {
	s, st, _ := testServer(t)
	h := http.HandlerFunc(s.serve)
	_, codes, _ := st.StapelAnlegen(context.Background(), "Klasse", 1)
	c := &client{t: t, h: h, ip: "192.0.2.10"}
	if code, m, _ := c.do("POST", "/api/konto", map[string]string{"name": "Mia", "passwort": "geheim", "code": codes[0]}); code != 200 {
		t.Fatal(code, m)
	}
	var geprueft atomic.Int32
	var wg sync.WaitGroup
	for i := range 30 {
		wg.Go(func() {
			k := &client{t: t, h: h, ip: fmt.Sprintf("198.51.100.%d", i)}
			if code, _, _ := k.do("POST", "/api/anmelden", map[string]string{"name": "Mia", "passwort": "falsch"}); code == http.StatusUnauthorized {
				geprueft.Add(1)
			}
		})
	}
	wg.Wait()
	if n := geprueft.Load(); n != 10 {
		t.Fatalf("%d statt 10 Versuche geprüft", n)
	}
	b := NeuerBegrenzer(Rate{JeSekunde: 0, Vorrat: 1}, 10, time.Now)
	for range 5 {
		if !b.Erlauben("a") {
			t.Fatal("zurückgegebener Versuch zählt")
		}
		b.Zurueck("a")
	}
	b.Zurueck("a")
	if !b.Erlauben("a") || b.Erlauben("a") {
		t.Fatal("Vorrat falsch")
	}
}
