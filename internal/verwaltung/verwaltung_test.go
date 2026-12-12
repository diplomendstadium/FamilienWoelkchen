package verwaltung

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/broker"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/konto"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/schutz"
)

var testParams = konto.Argon2Params{MemoryKiB: 19 * 1024, Time: 2, Threads: 1}

const initialPW = "initial-initial-initial-initial"

type uhr struct {
	mu sync.Mutex
	t  time.Time
}

func (u *uhr) now() time.Time      { u.mu.Lock(); defer u.mu.Unlock(); return u.t }
func (u *uhr) add(d time.Duration) { u.mu.Lock(); u.t = u.t.Add(d); u.mu.Unlock() }

type fakeBroker struct {
	mu    sync.Mutex
	down  bool
	ops   []string
	args  []any
	daten map[string]any
}

func (b *fakeBroker) call(ctx context.Context, op string, args any) (broker.Response, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.ops = append(b.ops, op)
	b.args = append(b.args, args)
	if b.down {
		return broker.Response{}, errors.New("Broker nicht erreichbar")
	}
	if d, ok := b.daten[op]; ok {
		return broker.Response{OK: true, Daten: d}, nil
	}
	switch op {
	case "status.dienste":
		return broker.Response{OK: true, Daten: map[string]string{"caddy.service": "active", "nftables.service": "failed"}}, nil
	case "status.installation":
		return broker.Response{OK: true, Daten: map[string]string{"phase": "fertig", "version": "v0.1"}}, nil
	case "ereignisse.liste":
		return broker.Response{OK: true, Daten: []map[string]any{{"code": "LOGIN_LIMIT_SERVICE", "komponente": "admin", "schwere": "hinweis", "erstes": 1, "letztes": 2, "anzahl": 3}}}, nil
	}
	return broker.Response{OK: true}, nil
}

type umgebung struct {
	t     *testing.T
	s     *Server
	store *konto.Store
	uhr   *uhr
	br    *fakeBroker
}

func neueUmgebung(t *testing.T, dienst string, tunnel ...string) *umgebung {
	return umgebungMit(t, dienst, false, tunnel...)
}

// umgebungMit baut eine Instanz; streng=false ersetzt die Anmeldegrenzen durch
// großzügige Werte, damit Funktionstests nicht am Schutz scheitern.
func umgebungMit(t *testing.T, dienst string, streng bool, tunnel ...string) *umgebung {
	t.Helper()
	st, err := konto.Open(filepath.Join(t.TempDir(), "verwaltung.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	h, _ := konto.Hash(initialPW, testParams)
	if err := st.Create(context.Background(), Benutzer, h); err != nil {
		t.Fatal(err)
	}
	key, _ := konto.NewSealKey()
	u := &uhr{t: time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)}
	br := &fakeBroker{}
	var tn []netip.Prefix
	for _, p := range tunnel {
		tn = append(tn, netip.MustParsePrefix(p))
	}
	lim := schutz.New(tn)
	if !streng {
		lim = schutz.NewMit(tn, schutz.Grenzen{SrcRate: 100, SrcBurst: 1000, ServiceRate: 100, ServiceBurst: 1000, ServiceInitial: 1000})
	}
	lim.SetNow(u.now)
	s, err := New(Config{Dienst: dienst, Domain: "familie.test", TunnelNetze: tn, Store: st, SealKey: key,
		Broker: br.call, Argon2: testParams, Now: u.now, Logf: func(string, ...any) {}, Limiter: lim})
	if err != nil {
		t.Fatal(err)
	}
	s.lim.OnEvent = nil
	return &umgebung{t: t, s: s, store: st, uhr: u, br: br}
}

// client ist ein Browser mit eigener Cookie-Ablage.
type client struct {
	u       *umgebung
	cookies map[string]string
	ip      string
	header  map[string]string
}

func (u *umgebung) client() *client {
	return &client{u: u, cookies: map[string]string{}, ip: "203.0.113.10", header: map[string]string{}}
}

func (c *client) do(method, path string, f url.Values) *httptest.ResponseRecorder {
	var body *strings.Reader
	if f != nil {
		body = strings.NewReader(f.Encode())
	} else {
		body = strings.NewReader("")
	}
	r := httptest.NewRequest(method, "https://"+c.u.s.host+path, body)
	r.Host = c.u.s.host
	if method == http.MethodPost {
		r.Header.Set("Origin", c.u.s.origin)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Sec-Fetch-Site", "same-origin")
	}
	r.Header.Set(ClientIPHeader, c.ip)
	for k, v := range c.header {
		r.Header.Set(k, v)
	}
	for k, v := range c.cookies {
		r.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	w := httptest.NewRecorder()
	c.u.s.Handler().ServeHTTP(w, r)
	for _, ck := range w.Result().Cookies() {
		if ck.MaxAge < 0 {
			delete(c.cookies, ck.Name)
		} else {
			c.cookies[ck.Name] = ck.Value
		}
	}
	return w
}

var hiddenRe = regexp.MustCompile(`name="csrf" value="([^"]+)"`)

func (c *client) csrf(path string) string {
	w := c.do("GET", path, nil)
	m := hiddenRe.FindStringSubmatch(w.Body.String())
	if m == nil {
		c.u.t.Fatalf("kein CSRF-Token auf %s (Status %d, Ziel %s)", path, w.Code, w.Header().Get("Location"))
	}
	return m[1]
}

func (c *client) post(path string, kv ...string) *httptest.ResponseRecorder {
	f := url.Values{}
	f.Set("csrf", c.csrf(formSeite(path)))
	for i := 0; i < len(kv); i += 2 {
		f.Set(kv[i], kv[i+1])
	}
	return c.do("POST", path, f)
}

// formSeite ist die Seite, die das Formular für path enthält.
func formSeite(path string) string {
	switch path {
	case "/anmelden", "/anmelden/faktor", "/einrichtung/passwort", "/einrichtung/faktor", "/bestaetigen":
		return path
	}
	return "/konto"
}

func wantRedirect(t *testing.T, w *httptest.ResponseRecorder, to string) {
	t.Helper()
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != to {
		t.Fatalf("erwartet Weiterleitung nach %s, bekommen %d %q: %s", to, w.Code, w.Header().Get("Location"), firstLine(w.Body.String()))
	}
}

var alertRe = regexp.MustCompile(`role="alert"><strong>Fehler:</strong> ([^<]*)<`)

func firstLine(s string) string {
	if m := alertRe.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	if len(s) > 200 {
		return s[:200]
	}
	return s
}

var geheimRe = regexp.MustCompile(`<p class="geheim">([A-Z2-7 ]+)</p>`)
var codeRe = regexp.MustCompile(`<li>([A-Z2-7]{4}(?:-[A-Z2-7]{4}){6})</li>`)

func (c *client) totpCode(seed string) string {
	code, err := totp.GenerateCode(seed, c.u.uhr.now())
	if err != nil {
		c.u.t.Fatal(err)
	}
	return code
}

// einrichten führt die komplette Ersteinrichtung durch und liefert Seed,
// Passwort und Codes.
func (c *client) einrichten(pw string) (string, []string) {
	t := c.u.t
	wantRedirect(t, c.post("/anmelden", "benutzer", "hausmeister", "passwort", initialPW), "/einrichtung/passwort")
	wantRedirect(t, c.post("/einrichtung/passwort", "neu", pw, "neu2", pw), "/einrichtung/faktor")
	page := c.do("GET", "/einrichtung/faktor", nil).Body.String()
	m := geheimRe.FindStringSubmatch(page)
	if m == nil {
		t.Fatal("kein Geheimnis angezeigt")
	}
	seed := strings.ReplaceAll(m[1], " ", "")
	wantRedirect(t, c.post("/einrichtung/faktor", "code", c.totpCode(seed)), "/einrichtung/codes")
	codes := codeRe.FindAllStringSubmatch(c.do("GET", "/einrichtung/codes", nil).Body.String(), -1)
	if len(codes) != 10 {
		t.Fatalf("%d Codes angezeigt", len(codes))
	}
	var out []string
	for _, m := range codes {
		out = append(out, m[1])
	}
	return seed, out
}

const neuPW = "ein-langes-neues-passwort-2026"

func TestErsteinrichtung(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	wantRedirect(t, c.do("GET", "/", nil), "/anmelden")
	// Falsches Passwort.
	if w := c.post("/anmelden", "benutzer", "hausmeister", "passwort", "falsch-falsch-falsch-falsch"); w.Code != http.StatusUnauthorized {
		t.Fatal("falsches Passwort:", w.Code)
	}
	// Unbekannter Benutzer (etwa ein alter Eintrag im Passwortmanager): abgewiesen.
	w := c.post("/anmelden", "benutzer", "admin", "passwort", initialPW)
	if w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), "Das Passwort ist falsch") {
		t.Fatal("unbekannter Benutzer:", w.Code)
	}
	// Das Formular zeigt kein Namensfeld; ohne Namen gilt hausmeister.
	if g := c.do("GET", "/anmelden", nil).Body.String(); strings.Contains(g, "Benutzername") || !strings.Contains(g, `name="benutzer" value="hausmeister" autocomplete="username" hidden`) {
		t.Fatal("Anmeldeformular zeigt den Benutzernamen")
	}
	if w := c.post("/anmelden", "passwort", "falsch-falsch-falsch-falsch"); w.Code != http.StatusUnauthorized {
		t.Fatal("ohne Namen, falsches Passwort:", w.Code)
	}
	wantRedirect(t, c.post("/anmelden", "benutzer", "Hausmeister ", "passwort", initialPW), "/einrichtung/passwort")
	// Vor dem Erstwechsel ist nichts anderes erreichbar (SPEC.md 7.1).
	for _, p := range []string{"/", "/konto", "/einrichtung/faktor", "/einrichtung/codes", "/anmelden/faktor", "/bestaetigen"} {
		wantRedirect(t, c.do("GET", p, nil), "/einrichtung/passwort")
	}
	if w := c.do("GET", "/api/v1/status", nil); w.Code != http.StatusUnauthorized {
		t.Fatal("API vor Erstwechsel:", w.Code)
	}
	for _, tc := range []struct{ neu, neu2, msg string }{
		{"zu-kurz-19-zeichen!", "zu-kurz-19-zeichen!", "mindestens 20"},
		{neuPW, neuPW + "x", "stimmen nicht überein"},
		{initialPW, initialPW, "unterscheiden"},
		{strings.Repeat("a", 1025), strings.Repeat("a", 1025), "1.024"},
	} {
		w := c.post("/einrichtung/passwort", "neu", tc.neu, "neu2", tc.neu2)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), tc.msg) {
			t.Fatalf("Regel %q: %d %s", tc.msg, w.Code, firstLine(w.Body.String()))
		}
	}
	wantRedirect(t, c.post("/einrichtung/passwort", "neu", neuPW, "neu2", neuPW), "/einrichtung/faktor")
	// Vor der TOTP-Bestätigung bleibt die Sitzung beschränkt.
	wantRedirect(t, c.do("GET", "/", nil), "/einrichtung/faktor")
	page := c.do("GET", "/einrichtung/faktor", nil)
	seed := strings.ReplaceAll(geheimRe.FindStringSubmatch(page.Body.String())[1], " ", "")
	qr := c.do("GET", "/einrichtung/faktor/qr.png", nil)
	if qr.Header().Get("Content-Type") != "image/png" || qr.Header().Get("Cache-Control") != "no-store" || qr.Body.Len() < 100 {
		t.Fatal("QR-Code", qr.Header())
	}
	if w := c.post("/einrichtung/faktor", "code", "000000"); w.Code != http.StatusUnauthorized {
		t.Fatal("falscher Code akzeptiert")
	}
	// Uhrabweichung des Geräts wird erklärt, nicht akzeptiert.
	old, _ := totp.GenerateCode(seed, u.uhr.now().Add(-3*time.Minute))
	if w := c.post("/einrichtung/faktor", "code", old); w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), "Uhr deines Geräts geht vermutlich nach") {
		t.Fatal("Uhrabweichung nicht erklärt:", firstLine(w.Body.String()))
	}
	// Abbruch an dieser Stelle hinterlässt keine vollwertige Sitzung.
	cred, _ := u.store.Get(context.Background(), Benutzer)
	if cred.HasTOTP() || cred.MustChange {
		t.Fatal("Zwischenzustand falsch")
	}
	wantRedirect(t, c.post("/einrichtung/faktor", "code", c.totpCode(seed)), "/einrichtung/codes")
	cw := c.do("GET", "/einrichtung/codes", nil)
	if n := len(codeRe.FindAllString(cw.Body.String(), -1)); n != 10 {
		t.Fatal("Codes:", n)
	}
	// Nur einmal angezeigt.
	wantRedirect(t, c.do("GET", "/einrichtung/codes", nil), "/")
	if w := c.do("GET", "/", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "HTTPS-Frontend") || !strings.Contains(w.Body.String(), "Viele Anmeldeversuche") {
		t.Fatal("Übersicht:", w.Code)
	}
	cred, _ = u.store.Get(context.Background(), Benutzer)
	if !cred.HasTOTP() || cred.MustChange || strings.Contains(cred.TOTPSealed, seed) {
		t.Fatal("Seed nicht aktiv oder ungeschützt gespeichert")
	}
	if n, _ := u.store.RemainingCodes(context.Background(), cred.ID); n != 10 {
		t.Fatal("Codes gespeichert:", n)
	}
	// Abmelden beendet die Sitzung serverseitig.
	tok := c.cookies["__Host-fw-admin"]
	wantRedirect(t, c.post("/abmelden"), "/anmelden")
	c.cookies["__Host-fw-admin"] = tok
	wantRedirect(t, c.do("GET", "/", nil), "/anmelden")
}

func TestFaktorAnmeldungReplayUndCodes(t *testing.T) {
	u := neueUmgebung(t, "admin")
	seed, codes := u.client().einrichten(neuPW)
	c := u.client()
	wantRedirect(t, c.post("/anmelden", "benutzer", "hausmeister", "passwort", neuPW), "/anmelden/faktor")
	wantRedirect(t, c.do("GET", "/", nil), "/anmelden/faktor")
	// Der bei der Aktivierung verwendete Code ist verbraucht (Replay).
	if w := c.post("/anmelden/faktor", "code", c.totpCode(seed)); w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), "schon verwendet") {
		t.Fatal("Replay akzeptiert:", w.Code)
	}
	u.uhr.add(30 * time.Second)
	wantRedirect(t, c.post("/anmelden/faktor", "code", c.totpCode(seed)), "/")
	// Neue Anmeldung im selben Zeitschritt: Code wieder verbraucht.
	c2 := u.client()
	c2.ip = "203.0.113.11"
	wantRedirect(t, c2.post("/anmelden", "benutzer", "hausmeister", "passwort", neuPW), "/anmelden/faktor")
	if w := c2.post("/anmelden/faktor", "code", c2.totpCode(seed)); w.Code != http.StatusUnauthorized {
		t.Fatal("zweite Verwendung im selben Zeitschritt")
	}
	// Wiederherstellungscode ersetzt den Faktor genau einmal.
	wantRedirect(t, c2.post("/anmelden/faktor", "code", strings.ToLower(codes[0])), "/")
	if !strings.Contains(c2.do("GET", "/", nil).Body.String(), "noch 9 unverbraucht") {
		t.Fatal("Hinweis auf Restcodes fehlt")
	}
	c3 := u.client()
	c3.ip = "203.0.113.12"
	wantRedirect(t, c3.post("/anmelden", "benutzer", "hausmeister", "passwort", neuPW), "/anmelden/faktor")
	if w := c3.post("/anmelden/faktor", "code", codes[0]); w.Code != http.StatusUnauthorized {
		t.Fatal("Code zweimal verwendet")
	}
	// Ein Wiederherstellungscode ersetzt nie das Passwort.
	c4 := u.client()
	c4.ip = "203.0.113.13"
	if w := c4.post("/anmelden", "benutzer", "hausmeister", "passwort", codes[1]); w.Code != http.StatusUnauthorized {
		t.Fatal("Code als Passwort akzeptiert")
	}
}

// TestParalleleCodeverwendung: Mehrere Anmeldungen verwenden gleichzeitig
// denselben Wiederherstellungscode; genau eine gelingt (S2-Abnahme).
func TestParalleleCodeverwendung(t *testing.T) {
	u := neueUmgebung(t, "admin")
	_, codes := u.client().einrichten(neuPW)
	const n = 8
	clients := make([]*client, n)
	forms := make([]url.Values, n)
	for i := range clients {
		c := u.client()
		c.ip = netip.AddrFrom4([4]byte{198, 51, 100, byte(20 + i)}).String()
		wantRedirect(t, c.post("/anmelden", "benutzer", "hausmeister", "passwort", neuPW), "/anmelden/faktor")
		f := url.Values{}
		f.Set("csrf", c.csrf("/anmelden/faktor"))
		f.Set("code", codes[3])
		clients[i], forms[i] = c, f
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := range clients {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if w := clients[i].do("POST", "/anmelden/faktor", forms[i]); w.Code == http.StatusSeeOther && w.Header().Get("Location") == "/" {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("Code %d-mal angenommen", wins.Load())
	}
}

func TestAnfrageSchutz(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	c.einrichten(neuPW)
	tok := c.csrf("/konto")
	send := func(mod func(r *http.Request), body string) int {
		r := httptest.NewRequest("POST", "https://admin.familie.test/konto/codes-neu", strings.NewReader(body))
		r.Host = "admin.familie.test"
		r.Header.Set("Origin", "https://admin.familie.test")
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for k, v := range c.cookies {
			r.AddCookie(&http.Cookie{Name: k, Value: v})
		}
		mod(r)
		w := httptest.NewRecorder()
		u.s.Handler().ServeHTTP(w, r)
		return w.Code
	}
	ok := "csrf=" + url.QueryEscape(tok)
	cases := []struct {
		name string
		mod  func(*http.Request)
		body string
		want int
	}{
		{"ohne Origin", func(r *http.Request) { r.Header.Del("Origin") }, ok, 403},
		{"fremder Origin", func(r *http.Request) { r.Header.Set("Origin", "https://mail.familie.test") }, ok, 403},
		{"Origin null", func(r *http.Request) { r.Header.Set("Origin", "null") }, ok, 403},
		{"Cross-Site", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }, ok, 403},
		{"falsches Token", func(*http.Request) {}, "csrf=falsch", 403},
		{"ohne Token", func(*http.Request) {}, "", 403},
		{"fremder Host", func(r *http.Request) { r.Host = "evil.example" }, ok, 421},
		{"Hostname der Maildomain", func(r *http.Request) { r.Host = "mail.familie.test" }, ok, 421},
		{"Text statt Formular", func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }, ok, 415},
		{"JSON", func(r *http.Request) { r.Header.Set("Content-Type", "application/json") }, `{"csrf":"x"}`, 415},
		{"unbekanntes Feld", func(*http.Request) {}, ok + "&cmd=id", 400},
		{"doppeltes Feld", func(*http.Request) {}, ok + "&" + ok, 400},
		{"übergroß", func(*http.Request) {}, ok + "&x=" + strings.Repeat("a", 20000), 400},
		{"PUT", func(r *http.Request) { r.Method = "PUT" }, ok, 405},
	}
	for _, tc := range cases {
		if got := send(tc.mod, tc.body); got != tc.want {
			t.Errorf("%s: %d, erwartet %d", tc.name, got, tc.want)
		}
	}
	// Die gültige Anfrage geht durch (nach frischer Bestätigung bei der Anmeldung).
	if got := send(func(*http.Request) {}, ok); got != http.StatusSeeOther {
		t.Fatalf("gültige Anfrage: %d", got)
	}
}

func TestSicherheitsKopfzeilenUndCookie(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	w := c.do("GET", "/anmelden", nil)
	h := w.Header()
	csp := h.Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'none'", "style-src 'self'", "img-src 'self'", "form-action 'self'", "frame-ancestors 'none'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP ohne %s", want)
		}
	}
	if strings.Contains(csp, "script-src") || strings.Contains(csp, "*") || strings.Contains(csp, "http") {
		t.Errorf("CSP zu weit: %s", csp)
	}
	if h.Get("Cache-Control") != "no-store" || h.Get("X-Frame-Options") != "DENY" || h.Get("Access-Control-Allow-Origin") != "" {
		t.Error("Kopfzeilen", h)
	}
	// T22: Seiten laden nur eigene Ressourcen; kein Skript.
	body := w.Body.String()
	if strings.Contains(body, "<script") || regexp.MustCompile(`(src|href)="(https?:)?//`).MatchString(body) {
		t.Error("fremde Ressource oder Skript in der Seite")
	}
	f := url.Values{"csrf": {hiddenRe.FindStringSubmatch(body)[1]}, "benutzer": {"hausmeister"}, "passwort": {initialPW}}
	w = c.do("POST", "/anmelden", f)
	var raw string
	for _, v := range w.Header().Values("Set-Cookie") {
		if strings.HasPrefix(v, "__Host-fw-admin=") {
			raw = v
		}
	}
	for _, want := range []string{"Path=/", "HttpOnly", "Secure", "SameSite=Strict"} {
		if !strings.Contains(raw, want) {
			t.Errorf("Cookie ohne %s: %s", want, raw)
		}
	}
	if strings.Contains(strings.ToLower(raw), "domain=") || strings.Contains(raw, "Max-Age") || strings.Contains(raw, "Expires") {
		t.Errorf("Cookie mit Domain oder Laufzeit: %s", raw)
	}
	if v := c.cookies["__Host-fw-admin"]; len(v) < 43 {
		t.Errorf("Sitzungstoken zu kurz: %d", len(v))
	}
}

func TestSitzungsablauf(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	seed, _ := c.einrichten(neuPW)
	u.uhr.add(29 * time.Minute)
	if c.do("GET", "/", nil).Code != 200 {
		t.Fatal("nach 29 Minuten abgemeldet")
	}
	u.uhr.add(31 * time.Minute)
	wantRedirect(t, c.do("GET", "/", nil), "/anmelden")
	// Absolute Laufzeit: acht Stunden trotz Aktivität.
	u.uhr.add(time.Minute)
	c2 := u.client()
	wantRedirect(t, c2.post("/anmelden", "benutzer", "hausmeister", "passwort", neuPW), "/anmelden/faktor")
	wantRedirect(t, c2.post("/anmelden/faktor", "code", c2.totpCode(seed)), "/")
	for i := 0; i < 16; i++ {
		u.uhr.add(29 * time.Minute)
		if c2.do("GET", "/", nil).Code != 200 {
			t.Fatalf("zu früh abgemeldet nach %d Schritten", i)
		}
	}
	u.uhr.add(29 * time.Minute)
	wantRedirect(t, c2.do("GET", "/", nil), "/anmelden")
}

func TestPasswortAenderungBeendetAndere(t *testing.T) {
	u := neueUmgebung(t, "admin")
	a := u.client()
	seed, _ := a.einrichten(neuPW)
	u.uhr.add(30 * time.Second)
	b := u.client()
	b.ip = "203.0.113.99"
	wantRedirect(t, b.post("/anmelden", "benutzer", "hausmeister", "passwort", neuPW), "/anmelden/faktor")
	wantRedirect(t, b.post("/anmelden/faktor", "code", b.totpCode(seed)), "/")
	old := a.cookies["__Host-fw-admin"]
	if w := a.post("/konto/passwort", "aktuell", "falsch-falsch-falsch-falsch", "neu", "noch-ein-neues-passwort-x", "neu2", "noch-ein-neues-passwort-x"); w.Code != http.StatusUnauthorized {
		t.Fatal("falsches aktuelles Passwort:", w.Code)
	}
	wantRedirect(t, a.post("/konto/passwort", "aktuell", neuPW, "neu", "noch-ein-neues-passwort-x", "neu2", "noch-ein-neues-passwort-x"), "/konto")
	if a.cookies["__Host-fw-admin"] == old {
		t.Fatal("kein Sitzungswechsel nach Passwortänderung")
	}
	if a.do("GET", "/", nil).Code != 200 {
		t.Fatal("eigene Sitzung beendet")
	}
	wantRedirect(t, b.do("GET", "/", nil), "/anmelden")
}

// TestNotfallReset: Der Root-Notfallbefehl (hier sein Speicherkern) macht
// Passwort, Faktor, Codes und Sitzungen ungültig und erzwingt Erstwechsel und
// TOTP-Einrichtung (T35).
func TestNotfallReset(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	_, codes := c.einrichten(neuPW)
	h, _ := konto.Hash("notfall-initial-notfall-initial", testParams)
	if err := u.store.Reset(context.Background(), Benutzer, h); err != nil {
		t.Fatal(err)
	}
	wantRedirect(t, c.do("GET", "/", nil), "/anmelden")
	n := u.client()
	if w := n.post("/anmelden", "benutzer", "hausmeister", "passwort", neuPW); w.Code != http.StatusUnauthorized {
		t.Fatal("altes Passwort gilt noch")
	}
	wantRedirect(t, n.post("/anmelden", "benutzer", "hausmeister", "passwort", "notfall-initial-notfall-initial"), "/einrichtung/passwort")
	wantRedirect(t, n.do("GET", "/anmelden/faktor", nil), "/einrichtung/passwort")
	if ok, _ := u.store.ConsumeCode(context.Background(), 1, 3, codes[5]); ok {
		t.Fatal("Code nach Reset gültig")
	}
	wantRedirect(t, n.post("/einrichtung/passwort", "neu", neuPW+"!", "neu2", neuPW+"!"), "/einrichtung/faktor")
}

func TestSensibleAktionVerlangtFrischeBestaetigung(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	seed, codes := c.einrichten(neuPW)
	u.uhr.add(6 * time.Minute)
	wantRedirect(t, c.post("/konto/codes-neu"), "/bestaetigen")
	wantRedirect(t, c.post("/konto/faktor-entfernen"), "/bestaetigen")
	if w := c.post("/bestaetigen", "passwort", neuPW, "code", "123456"); w.Code != http.StatusUnauthorized {
		t.Fatal("falscher Code bestätigt")
	}
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/konto")
	wantRedirect(t, c.post("/konto/codes-neu"), "/einrichtung/codes")
	newCodes := codeRe.FindAllStringSubmatch(c.do("GET", "/einrichtung/codes", nil).Body.String(), -1)
	if len(newCodes) != 10 {
		t.Fatal("neue Codes")
	}
	// Alte Codes sind ungültig, neue gelten.
	x := u.client()
	x.ip = "198.51.100.200"
	wantRedirect(t, x.post("/anmelden", "benutzer", "hausmeister", "passwort", neuPW), "/anmelden/faktor")
	if w := x.post("/anmelden/faktor", "code", codes[9]); w.Code != http.StatusUnauthorized {
		t.Fatal("alter Code gilt nach Ersetzung")
	}
	wantRedirect(t, x.post("/anmelden/faktor", "code", newCodes[0][1]), "/")
	// Faktor ersetzen: neues Geheimnis, alter Faktor gilt bis zur Bestätigung.
	wantRedirect(t, c.post("/konto/faktor-ersetzen"), "/einrichtung/faktor")
	page := c.do("GET", "/einrichtung/faktor", nil).Body.String()
	seed2 := strings.ReplaceAll(geheimRe.FindStringSubmatch(page)[1], " ", "")
	if seed2 == seed {
		t.Fatal("kein neues Geheimnis")
	}
	u.uhr.add(30 * time.Second)
	wantRedirect(t, c.post("/einrichtung/faktor", "code", c.totpCode(seed2)), "/einrichtung/codes")
	// Faktoränderung beendet andere Sitzungen.
	wantRedirect(t, x.do("GET", "/", nil), "/anmelden")
	// Faktor entfernen führt zurück in die Einrichtung; ohne neuen Faktor keine Verwaltung.
	c.do("GET", "/einrichtung/codes", nil)
	wantRedirect(t, c.post("/konto/faktor-entfernen"), "/einrichtung/faktor")
	wantRedirect(t, c.do("GET", "/konto", nil), "/einrichtung/faktor")
	if w := c.do("GET", "/api/v1/status", nil); w.Code != http.StatusUnauthorized {
		t.Fatal("Verwaltung ohne Faktor möglich:", w.Code)
	}
	cred, _ := u.store.Get(context.Background(), Benutzer)
	if cred.HasTOTP() {
		t.Fatal("Faktor nicht entfernt")
	}
}

func TestKontingent(t *testing.T) {
	u := umgebungMit(t, "admin", true, "10.77.0.0/24")
	login := func(ip, pw string) *httptest.ResponseRecorder {
		c := u.client()
		c.ip = ip
		return c.post("/anmelden", "benutzer", "hausmeister", "passwort", pw)
	}
	// Fünf Anmeldungen aus einem /64 (verschiedene Adressen) schöpfen dessen
	// Kontingent aus; nach dem Start erlaubt auch die dienstweite Grenze nur fünf.
	for i := 0; i < 5; i++ {
		if w := login(fmt.Sprintf("2001:db8:5:5::%x", i+1), initialPW); w.Code != http.StatusSeeOther {
			t.Fatalf("Anmeldung %d: %d", i, w.Code)
		}
	}
	if w := login("2001:db8:5:5:ffff::1", initialPW); w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("sechster Versuch aus demselben /64: %d", w.Code)
	}
	w := login("192.0.2.77", initialPW)
	if w.Code != http.StatusTooManyRequests || !strings.Contains(w.Body.String(), "VPN-Tunnel") {
		t.Fatalf("dienstweite Grenze: %d %s", w.Code, firstLine(w.Body.String()))
	}
	// Über den Tunnel bleibt die Anmeldung möglich, ohne Prüfungen zu lockern.
	if w := login("10.77.0.2", "falsch-falsch-falsch-falsch"); w.Code != http.StatusUnauthorized {
		t.Fatal("Tunnel: falsches Passwort", w.Code)
	}
	wantRedirect(t, login("10.77.0.2", initialPW), "/einrichtung/passwort")
	// Fünf Fehlversuche in Folge lösen einen begrenzten Kontobackoff aus.
	u2 := umgebungMit(t, "admin", true)
	for i := 0; i < 5; i++ {
		c := u2.client()
		c.ip = fmt.Sprintf("192.0.2.%d", i+1)
		c.post("/anmelden", "benutzer", "hausmeister", "passwort", "falsch-falsch-falsch-falsch")
	}
	c := u2.client()
	c.ip = "198.51.100.1"
	if w := c.post("/anmelden", "benutzer", "hausmeister", "passwort", initialPW); w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "1" {
		t.Fatalf("Kontobackoff: %d %q", w.Code, w.Header().Get("Retry-After"))
	}
}

func TestBrokerAusfall(t *testing.T) {
	u := neueUmgebung(t, "admin")
	u.br.down = true
	c := u.client()
	c.einrichten(neuPW)
	w := c.do("GET", "/", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Systembroker ist nicht erreichbar") {
		t.Fatal("Brokerausfall nicht angezeigt:", w.Code)
	}
	if w := c.do("GET", "/api/v1/status", nil); w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "BROKER_NICHT_ERREICHBAR") {
		t.Fatal("API bei Brokerausfall:", w.Code)
	}
	if c.do("GET", "/konto", nil).Code != 200 {
		t.Fatal("Konto bei Brokerausfall")
	}
}

// TestGetrennteOberflaechen: Eine Sitzung des Adminbereichs gilt nicht in
// der Mailverwaltung; jede Oberfläche hat eigenen Speicher und eigenes Cookie.
func TestGetrennteOberflaechen(t *testing.T) {
	adm := neueUmgebung(t, "admin")
	mail := neueUmgebung(t, "mail")
	a := adm.client()
	a.einrichten(neuPW)
	m := mail.client()
	m.cookies["__Host-fw-mail"] = a.cookies["__Host-fw-admin"]
	m.cookies["__Host-fw-admin"] = a.cookies["__Host-fw-admin"]
	wantRedirect(t, m.do("GET", "/", nil), "/anmelden")
	// Das neue Adminpasswort gilt nicht für die Mailverwaltung.
	if w := m.post("/anmelden", "benutzer", "hausmeister", "passwort", neuPW); w.Code != http.StatusUnauthorized {
		t.Fatal("Adminpasswort öffnet Mailverwaltung")
	}
	m.einrichten(neuPW)
	if w := m.do("GET", "/api/v1/status", nil); w.Code != http.StatusNotFound {
		t.Fatal("Mailverwaltung liefert Adminstatus:", w.Code)
	}
	if strings.Contains(m.do("GET", "/", nil).Body.String(), "HTTPS-Frontend") {
		t.Fatal("Mailverwaltung zeigt Systemstatus")
	}
}

func TestAPI(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	if w := c.do("GET", "/api/v1/sitzung", nil); !strings.Contains(w.Body.String(), `"angemeldet":false`) || w.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Fatal(w.Body.String())
	}
	if w := c.do("GET", "/api/v1/ereignisse", nil); w.Code != http.StatusUnauthorized {
		t.Fatal(w.Code)
	}
	c.einrichten(neuPW)
	w := c.do("GET", "/api/v1/status", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"caddy.service":"active"`) {
		t.Fatal(w.Body.String())
	}
	if w := c.do("GET", "/api/v1/ereignisse", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "LOGIN_LIMIT_SERVICE") {
		t.Fatal(w.Body.String())
	}
	if w := c.do("GET", "/api/v1/unbekannt", nil); w.Code != 404 || !strings.Contains(w.Body.String(), "NICHT_GEFUNDEN") {
		t.Fatal(w.Code)
	}
}

// TestGleichzeitigeAnfragenEinerSitzung: Seite und QR-Bild parallel; die
// Sitzung zeigt dasselbe Geheimnis (Race-Detektor prüft die Sperre).
func TestGleichzeitigeAnfragenEinerSitzung(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	wantRedirect(t, c.post("/anmelden", "benutzer", "hausmeister", "passwort", initialPW), "/einrichtung/passwort")
	wantRedirect(t, c.post("/einrichtung/passwort", "neu", neuPW, "neu2", neuPW), "/einrichtung/faktor")
	cookie := c.cookies["__Host-fw-admin"]
	var wg sync.WaitGroup
	seeds := make(chan string, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := httptest.NewRequest("GET", "https://admin.familie.test/einrichtung/faktor", nil)
			r.Host = "admin.familie.test"
			r.AddCookie(&http.Cookie{Name: "__Host-fw-admin", Value: cookie})
			if i%2 == 1 {
				r.URL.Path = "/einrichtung/faktor/qr.png"
			}
			w := httptest.NewRecorder()
			u.s.Handler().ServeHTTP(w, r)
			if m := geheimRe.FindStringSubmatch(w.Body.String()); m != nil {
				seeds <- m[1]
			}
		}()
	}
	wg.Wait()
	close(seeds)
	first := ""
	for s := range seeds {
		if first == "" {
			first = s
		} else if s != first {
			t.Fatal("verschiedene Geheimnisse in einer Sitzung")
		}
	}
}

// TestReferrerPolicyErlaubtOrigin sichert B-S8-5: Mit „no-referrer“ senden
// Browser bei Formular-POSTs „Origin: null“ (Fetch-Standard, „append a request
// Origin header“), und die Origin-Prüfung lehnt jede Anmeldung ab. Die Richtlinie
// muss den Origin bei gleicher Herkunft erhalten und darf nach außen nichts
// preisgeben.
func TestReferrerPolicyErlaubtOrigin(t *testing.T) {
	u := neueUmgebung(t, "admin")
	r := httptest.NewRequest("GET", "https://admin.familie.test/", nil)
	r.Host = "admin.familie.test"
	w := httptest.NewRecorder()
	u.s.Handler().ServeHTTP(w, r)
	if got := w.Header().Get("Referrer-Policy"); got != "same-origin" {
		t.Fatalf("Referrer-Policy %q, erwartet same-origin", got)
	}
}

// Nach der Passwortbestätigung führt der Weg zur Seite zurück, von der die
// sensible Aktion kam, nie zu einer reinen Aktion oder einer fremden Adresse.
func TestSeiteFuerBestaetigung(t *testing.T) {
	s := &Server{}
	s.routes()
	for von, nach := range map[string]string{
		"/sicherung/herunterladen": "/sicherung", "/tor": "/", "/geraete/abc": "/geraete/abc",
		"/updates/luecke": "/updates", "/konto/faktor-entfernen": "/konto", "/bestaetigen": "/",
		"//boese.example/x": "/", "https://boese.example/": "",
	} {
		if got := s.seiteFuer(von); got != nach {
			t.Errorf("seiteFuer(%q) = %q, erwartet %q", von, got, nach)
		}
	}
}
