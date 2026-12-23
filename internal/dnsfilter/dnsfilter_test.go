package dnsfilter

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AdguardTeam/dnsproxy/proxy"
	"github.com/AdguardTeam/dnsproxy/upstream"
	"github.com/miekg/dns"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sqlitex"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/vpn"
)

func TestNormalisieren(t *testing.T) {
	liste := strings.Join([]string{
		"# Kommentar",
		"! Adblock-Kommentar",
		"[Adblock Plus 2.0]",
		"0.0.0.0 ads.example.com",
		"127.0.0.1 localhost",
		"0.0.0.0 0.0.0.0",
		"::1 ip6-localhost",
		"192.0.2.7 umleitung.example.com",
		"||tracker.example.net^",
		"||Gross.Example.ORG^",
		"|nur.example.org^",
		"@@||ok.ads.example.com^",
		"||wichtig.example.com^$important",
		"||dritt.example.com^$third-party",
		"example.com##.banner",
		"/^werbung[0-9]+\\./",
		"||umschreiben.example.com^$dnsrewrite=1.2.3.4",
		"||doppelt.example.net^",
		"||doppelt.example.net^",
		"||x.doppelt.example.net^",
	}, "\n")
	r, err := Normalisieren([]byte(liste))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"sub":   {"doppelt.example.net", "gross.example.org", "tracker.example.net", "wichtig.example.com"},
		"exakt": {"ads.example.com", "nur.example.org"},
		"aus":   {"ok.ads.example.com"},
	}
	got := map[string][]string{"sub": r.Sub, "exakt": r.Exakt, "aus": r.Ausnahme}
	for k, w := range want {
		if strings.Join(got[k], ",") != strings.Join(w, ",") {
			t.Errorf("%s = %v, erwartet %v", k, got[k], w)
		}
	}
	if r.Verworfen < 6 {
		t.Errorf("verworfen = %d, erwartet mindestens 6", r.Verworfen)
	}
	r2, err := LiesText(r.Text())
	if err != nil || r2.Anzahl() != r.Anzahl() {
		t.Fatalf("Rundreise: %v %d/%d", err, r2.Anzahl(), r.Anzahl())
	}
	if _, err := LiesText([]byte("||ok.example^\nkaputt\n")); err == nil {
		t.Error("beschädigte gespeicherte Liste angenommen")
	}
	if _, err := Normalisieren([]byte("a\x00b")); !errors.Is(err, ErrKeinText) {
		t.Errorf("Binärdaten: %v", err)
	}
}

func TestTabelle(t *testing.T) {
	a, _ := Normalisieren([]byte("||werbung.example^\n|genau.example.org^\n@@||frei.werbung.example^\n||tief.werbung.example^\n"))
	b, _ := Normalisieren([]byte("0.0.0.0 x.werbung.example\n0.0.0.0 andere.example.net\n"))
	tab := Kombinieren([]*Regelsatz{a, b})
	// tief.werbung.example deckt die Elternsperre derselben Liste ab;
	// x.werbung.example bleibt als Eintrag der zweiten Liste.
	if tab.Anzahl() != 5 {
		t.Errorf("Anzahl = %d, erwartet 5", tab.Anzahl())
	}
	for name, w := range map[string]uint16{"x.werbung.example": 3, "tief.werbung.example": 1, "andere.example.net": 2, "frei.werbung.example": 0} {
		if _, m := tab.Treffer(name); m != w {
			t.Errorf("Treffer(%q) = %b, erwartet %b", name, m, w)
		}
	}
	if !slices.Equal(tab.ListenVon(3), nil) {
		t.Error("ListenVon ohne IDs")
	}
	for name, gesperrt := range map[string]bool{
		"werbung.example.":           true,
		"a.b.WERBUNG.example":        true,
		"frei.werbung.example.":      false,
		"unter.frei.werbung.example": false,
		"genau.example.org":          true,
		"sub.genau.example.org":      false,
		"andere.example.net":         true,
		"example.net":                false,
		"nichtwerbung.example":       false,
	} {
		if tab.Gesperrt(name) != gesperrt {
			t.Errorf("Gesperrt(%q) = %v", name, !gesperrt)
		}
	}
	if LeereTabelle.Gesperrt("werbung.example") {
		t.Error("leere Tabelle sperrt")
	}
}

func TestPruefeURL(t *testing.T) {
	for _, u := range []string{
		"https://example.com/liste.txt", "https://example.com:443/x", "https://93.184.215.14/x",
	} {
		if _, err := PruefeURL(u); err != nil {
			t.Errorf("%s abgelehnt: %v", u, err)
		}
	}
	for _, u := range []string{
		"http://example.com/x", "https://user@example.com/x", "https://example.com/x#a", "https://example.com:8443/x",
		"https://localhost/x", "https://router/x", "https://nas.local/x", "https://x.home.arpa/x", "https://10.0.0.1/x",
		"https://[::1]/x", "https://169.254.169.254/latest", "https://[fd00:ec2::254]/x", "https://100.64.1.1/x",
		"https://[::ffff:127.0.0.1]/x", "file:///etc/passwd", "https://example.com/a b", "https://ex\\ample.com/",
	} {
		if _, err := PruefeURL(u); err == nil {
			t.Errorf("%s angenommen", u)
		}
	}
	r := Resolver{Rang: 1, URL: "https://dns.example.net/dns-query", Bootstrap: adressen("9.9.9.9")}
	if err := PruefeResolver(r); err != nil {
		t.Error(err)
	}
	for _, f := range []func(*Resolver){
		func(r *Resolver) { r.Rang = 4 },
		func(r *Resolver) { r.URL = "https://9.9.9.9/dns-query" },
		func(r *Resolver) { r.URL = "https://dns.example.net/" },
		func(r *Resolver) { r.Bootstrap = adressen("192.168.1.1") },
		func(r *Resolver) { r.Bootstrap = nil },
	} {
		x := r
		f(&x)
		if PruefeResolver(x) == nil {
			t.Errorf("Resolver %+v angenommen", x)
		}
	}
}

func TestAbrufKontrolle(t *testing.T) {
	a, err := NeuerAbrufer(nil, adressen("203.0.113.9"))
	if err != nil {
		t.Fatal(err)
	}
	for adr, ok := range map[string]bool{
		"93.184.215.14:443": true, "[2606:4700::1]:443": true,
		"93.184.215.14:80": false, "10.1.2.3:443": false, "127.0.0.1:443": false, "[::1]:443": false,
		"169.254.169.254:443": false, "[fe80::1]:443": false, "203.0.113.9:443": false, "[::ffff:10.0.0.1]:443": false,
	} {
		if err := a.kontrolle("tcp", adr, nil); (err == nil) != ok {
			t.Errorf("kontrolle(%s) = %v", adr, err)
		}
	}
}

// testUp ist ein steuerbarer Upstream.
type testUp struct {
	mu     sync.Mutex
	fehler bool
	n      int
}

func (u *testUp) Exchange(_ context.Context, m *dns.Msg) (*dns.Msg, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.n++
	if u.fehler {
		return nil, errors.New("nicht erreichbar")
	}
	r := new(dns.Msg).SetReply(m)
	r.Answer = append(r.Answer, &dns.A{Hdr: dns.RR_Header{Name: m.Question[0].Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 300},
		A: netip.MustParseAddr("192.0.2.1").AsSlice()})
	return r, nil
}
func (u *testUp) Address() string { return "test" }
func (u *testUp) Close() error    { return nil }
func (u *testUp) setze(f bool)    { u.mu.Lock(); u.fehler = f; u.mu.Unlock() }
func (u *testUp) zahl() int       { u.mu.Lock(); defer u.mu.Unlock(); return u.n }

type uhr struct {
	mu sync.Mutex
	t  time.Time
}

func (u *uhr) Now() time.Time         { u.mu.Lock(); defer u.mu.Unlock(); return u.t }
func (u *uhr) weiter(d time.Duration) { u.mu.Lock(); u.t = u.t.Add(d); u.mu.Unlock() }

func frage(name string) *dns.Msg {
	m := new(dns.Msg)
	m.SetQuestion(dns.Fqdn(name), dns.TypeA)
	return m
}

func TestKette(t *testing.T) {
	u := &uhr{t: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)}
	ups := []*testUp{{}, {}, {}}
	k := NeueKetteMit(Standardresolver, []upstream.Upstream{ups[0], ups[1], ups[2]}, u.Now)
	ctx := context.Background()
	if _, err := k.Exchange(ctx, frage("a.example")); err != nil || ups[0].zahl() != 1 || ups[1].zahl() != 0 {
		t.Fatalf("Rang 1: %v", err)
	}
	ups[0].setze(true)
	if _, err := k.Exchange(ctx, frage("b.example")); err != nil || ups[1].zahl() != 1 {
		t.Fatalf("Rückfall auf Rang 2: %v", err)
	}
	// Während der Pause wird Rang 1 übersprungen.
	k.Exchange(ctx, frage("c.example"))
	if ups[0].zahl() != 2 || ups[1].zahl() != 2 {
		t.Errorf("Pause: %d/%d", ups[0].zahl(), ups[1].zahl())
	}
	if z := k.Zustand(); z[0].Erreichbar || !z[1].Erreichbar {
		t.Errorf("Zustand: %+v", z)
	}
	// Nach der Pause und Erholung kehrt der Verkehr zu Rang 1 zurück.
	ups[0].setze(false)
	u.weiter(Pause + time.Second)
	k.Exchange(ctx, frage("d.example"))
	if ups[0].zahl() != 3 || ups[1].zahl() != 2 || !k.Zustand()[0].Erreichbar {
		t.Errorf("Rückkehr: %d/%d", ups[0].zahl(), ups[1].zahl())
	}
	// Notanker: Rang 1 und 2 aus.
	ups[0].setze(true)
	ups[1].setze(true)
	if _, err := k.Exchange(ctx, frage("e.example")); err != nil || ups[2].zahl() != 1 || !k.NotankerAktiv() {
		t.Fatalf("Notanker: %v", err)
	}
	u.weiter(NotankerFenster + time.Second)
	if k.NotankerAktiv() {
		t.Error("Notanker bleibt nach Fenster aktiv")
	}
	// Alle aus: Fehler; ausgefallene Ränge werden nicht dauerhaft übersprungen.
	ups[2].setze(true)
	if _, err := k.Exchange(ctx, frage("f.example")); err == nil {
		t.Fatal("kein Fehler bei Totalausfall")
	}
	n0 := ups[0].zahl()
	k.Exchange(ctx, frage("g.example"))
	if ups[0].zahl() != n0+1 {
		t.Error("bei Totalausfall wird Rang 1 übersprungen")
	}
	// Prüfung setzt Ausfallbeginn zurück.
	for _, x := range ups {
		x.setze(false)
	}
	k.Pruefen(ctx)
	for _, z := range k.Zustand() {
		if !z.Erreichbar || z.AusfallSeit != 0 || z.LetzterCheck == 0 {
			t.Errorf("nach Prüfung: %+v", z)
		}
	}
}

func testSpeicher(t *testing.T, u *uhr) *Speicher {
	t.Helper()
	sp, err := OeffneSpeicher(filepath.Join(t.TempDir(), "dns.db"), true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sp.DB.Close() })
	sp.Now = u.Now
	return sp
}

func TestSpeicher(t *testing.T) {
	u := &uhr{t: time.Date(2026, 12, 1, 12, 30, 0, 0, time.UTC)}
	sp := testSpeicher(t, u)
	ctx := context.Background()
	if s, _ := sp.LiesStatistik(ctx); s.Gesamt24.Eingang != 0 {
		t.Fatal("nicht leer")
	}
	if _, ok := (Summen{}).Sperrquote(); ok {
		t.Error("Sperrquote ohne Daten")
	}
	if _, ok := (Summen{Eingang: 3, Gesperrt: 3}).Cachequote(); ok {
		t.Error("Cachequote ohne erlaubte Anfragen")
	}
	if q, ok := (Summen{Eingang: 10, Gesperrt: 2, Cache: 4}).Cachequote(); !ok || q != 0.5 {
		t.Errorf("Cachequote = %v", q)
	}
	a1, a2 := netip.MustParseAddr("10.218.0.2"), netip.MustParseAddr("fd12:3456:789a:1::3")
	z := NeuerZaehler()
	for _, e := range []Ereignis{Eingegangen, Gesperrt, Eingegangen, AusCache, Eingegangen, Weitergeleitet} {
		z.Zaehle(a1, e)
	}
	z.Zaehle(a2, Eingegangen)
	z.Zaehle(a2, Fehler)
	z.Versuch(1, false)
	z.Versuch(2, true)
	if err := sp.Speichern(ctx, z); err != nil {
		t.Fatal(err)
	}
	// Vor 20 Tagen: außerhalb des 14-Tage-Fensters, wird beim Speichern gelöscht.
	sp.DB.Exec(`INSERT INTO dns_bucket (addr, hour_utc, eingang, gesperrt, cache, weitergeleitet, fehler) VALUES ('10.218.0.2', ?, 99, 0, 0, 0, 0)`, stunde(u.t)-20*24)
	// Vor zwei Tagen: nur in 14 Tagen.
	sp.DB.Exec(`INSERT INTO dns_bucket (addr, hour_utc, eingang, gesperrt, cache, weitergeleitet, fehler) VALUES ('10.218.0.2', ?, 5, 5, 0, 0, 0)`, stunde(u.t)-48)
	z.Zaehle(a1, Eingegangen)
	if err := sp.Speichern(ctx, z); err != nil {
		t.Fatal(err)
	}
	s, err := sp.LiesStatistik(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if g := s.Adresse24["10.218.0.2"]; g.Eingang != 4 || g.Gesperrt != 1 || g.Cache != 1 || g.Weitergeleitet != 1 {
		t.Errorf("24 h: %+v", g)
	}
	if g := s.Adresse14["10.218.0.2"]; g.Eingang != 9 || g.Gesperrt != 6 {
		t.Errorf("14 Tage: %+v", g)
	}
	if s.Gesamt24.Eingang != 5 || s.Gesamt24.Fehler != 1 || s.Versuche[1] != [2]int64{1, 0} || s.Versuche[2] != [2]int64{1, 1} {
		t.Errorf("Gesamt: %+v %v", s.Gesamt24, s.Versuche)
	}
	// Stundensummen aller Geräte für die Schaubilder: laufende Stunde zuletzt.
	if len(s.Stunden) != StatistikStunden || s.Stunden[StatistikStunden-1] != [3]int64{5, 1, 1} ||
		s.Stunden[StatistikStunden-1-48] != [3]int64{5, 5, 0} || s.StundenAb != (stunde(u.t)-StatistikStunden+1)*3600 {
		t.Errorf("Stunden: %v … %v, ab %d", s.Stunden[StatistikStunden-49], s.Stunden[StatistikStunden-1], s.StundenAb)
	}
	if err := sp.AdressenEntfernen(ctx, []netip.Addr{a1}); err != nil {
		t.Fatal(err)
	}
	if s, _ := sp.LiesStatistik(ctx); len(s.Adresse14) != 1 {
		t.Errorf("nach Entfernen: %v", s.Adresse14)
	}
	// Unsauberes Ende hinterlässt eine Lücke, sauberes nicht.
	sp.StartVermerken(ctx)
	sp.StartVermerken(ctx)
	if s, _ := sp.LiesStatistik(ctx); len(s.Luecken) != 1 {
		t.Errorf("Lücken = %v", s.Luecken)
	}
	sp.EndeVermerken(ctx)
	sp.StartVermerken(ctx)
	if s, _ := sp.LiesStatistik(ctx); len(s.Luecken) != 1 {
		t.Errorf("Lücken nach sauberem Ende = %v", s.Luecken)
	}
}

func TestPlausibel(t *testing.T) {
	r := func(text string) *Regelsatz { x, _ := Normalisieren([]byte(text)); return x }
	if k := Plausibel(r("# nur Kommentar\n"), 0); k != FehlerLeer {
		t.Errorf("leer: %q", k)
	}
	if k := Plausibel(r("<html>\n<body>\n||a.example^\n</body>\n"), 0); k != FehlerUngueltig {
		t.Errorf("HTML: %q", k)
	}
	if k := Plausibel(r("||a.example^\n"), 10); k != FehlerZuKlein {
		t.Errorf("geschrumpft: %q", k)
	}
	if k := Plausibel(r("||a.example^\n||b.example^\n||c.example^\n"), 10); k != "" {
		t.Errorf("plausibel: %q", k)
	}
}

func TestNaechsterLauf(t *testing.T) {
	for _, c := range []struct{ jetzt, erwartet string }{
		{"2026-12-01T01:00:00Z", "2026-12-01T02:05:00Z"}, // 03:05 MEZ
		{"2026-12-01T02:30:00Z", "2026-12-02T02:05:00Z"}, // schon vorbei
		{"2026-07-01T00:30:00Z", "2026-07-01T01:05:00Z"}, // 03:05 MESZ
		{"2026-03-29T00:30:00Z", "2026-03-29T01:05:00Z"}, // Tag der Umstellung
	} {
		j, _ := time.Parse(time.RFC3339, c.jetzt)
		if g := naechsterLauf(j, 5*time.Minute).UTC().Format(time.RFC3339); g != c.erwartet {
			t.Errorf("%s: %s, erwartet %s", c.jetzt, g, c.erwartet)
		}
	}
}

func testDienst(t *testing.T) (*Dienst, *testUp) {
	t.Helper()
	u := &uhr{t: time.Now()}
	d := &Dienst{K: Konfig{ULA: "fd12:3456:789a::/48", FilterInitial: true}, Sp: testSpeicher(t, u), ListenDir: t.TempDir(), Now: u.Now,
		Logf: func(string, ...any) {}}
	if err := d.vorbelegen(); err != nil {
		t.Fatal(err)
	}
	up := &testUp{}
	k := NeueKetteMit(Standardresolver[:1], []upstream.Upstream{up}, u.Now)
	k.Versuch = d.z.Versuch
	d.kette.Store(k)
	return d, up
}

func TestHandler(t *testing.T) {
	d, up := testDienst(t)
	ctx := context.Background()
	os.WriteFile(d.listenDatei("L1"), []byte("||werbung.example^\n"), 0o640)
	if err := d.Neuaufbau(ctx); err != nil {
		t.Fatal(err)
	}
	px, err := proxy.New(&proxy.Config{
		UpstreamConfig: &proxy.UpstreamConfig{Upstreams: []upstream.Upstream{wechsel{d}}},
		CacheEnabled:   true, CacheSizeBytes: CacheBytes, RefuseAny: true,
		Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatal(err)
	}
	geraet := netip.MustParseAddrPort("10.218.0.2:40000")
	geraet6 := netip.MustParseAddrPort("[fd12:3456:789a:1::2]:40000")
	anfrage := func(von netip.AddrPort, name string) *dns.Msg {
		dctx := &proxy.DNSContext{Proto: proxy.ProtoUDP, Req: frage(name), Addr: von}
		if err := d.Handler(ctx, px, dctx); err != nil {
			t.Fatal(err)
		}
		return dctx.Res
	}
	// Kein offener Resolver: fremde und gefälschte Quellen erhalten REFUSED.
	for _, von := range []string{"198.51.100.7:5353", "10.218.1.5:53", "10.218.0.1:53", "[fd12:3456:789a::1]:53", "[2001:db8::1]:53"} {
		if r := anfrage(netip.MustParseAddrPort(von), "example.org"); r.Rcode != dns.RcodeRefused {
			t.Errorf("%s: %s", von, dns.RcodeToString[r.Rcode])
		}
	}
	if up.zahl() != 0 {
		t.Error("fremde Quelle hat den Upstream erreicht")
	}
	if r := anfrage(geraet, "ads.werbung.example"); r.Rcode != dns.RcodeNameError {
		t.Errorf("Sperre: %s", dns.RcodeToString[r.Rcode])
	}
	if r := anfrage(geraet, "example.org"); r.Rcode != dns.RcodeSuccess || len(r.Answer) != 1 {
		t.Errorf("weitergeleitet: %v", r)
	}
	if r := anfrage(geraet6, "example.org"); r.Rcode != dns.RcodeSuccess || up.zahl() != 1 {
		t.Errorf("Cache: %v, Upstream %d", r, up.zahl())
	}
	up.setze(true)
	if r := anfrage(geraet, "neu.example.org"); r.Rcode != dns.RcodeServerFailure {
		t.Errorf("Ausfall: %s", dns.RcodeToString[r.Rcode])
	}
	// Eine zuvor gecachte, jetzt gesperrte Antwort wird nicht ausgeliefert.
	os.WriteFile(d.listenDatei("L1"), []byte("||werbung.example^\n||example.org^\n"), 0o640)
	d.Neuaufbau(ctx)
	if r := anfrage(geraet, "example.org"); r.Rcode != dns.RcodeNameError {
		t.Errorf("Sperre vor Cache: %s", dns.RcodeToString[r.Rcode])
	}
	if err := d.Sp.Speichern(ctx, d.z); err != nil {
		t.Fatal(err)
	}
	s, _ := d.Sp.LiesStatistik(ctx)
	g, g6 := s.Adresse24["10.218.0.2"], s.Adresse24["fd12:3456:789a:1::2"]
	if g.Eingang != 4 || g.Gesperrt != 2 || g.Weitergeleitet != 1 || g.Fehler != 1 || g6.Cache != 1 {
		t.Errorf("Zähler: %+v / %+v", g, g6)
	}
	if len(s.Adresse24) != 2 {
		t.Errorf("fremde Quellen gezählt: %v", s.Adresse24)
	}
	// Eigene Freigabe geht der Listensperre vor.
	namen, err := PruefeFreigaben([]string{" *.Werbung.Example. ", "", "werbung.example"})
	if err != nil || len(namen) != 1 {
		t.Fatalf("Freigaben: %v %v", namen, err)
	}
	if _, err := PruefeFreigaben([]string{"kein name"}); err == nil {
		t.Error("ungültige Freigabe angenommen")
	}
	d.Sp.SetzeEinstellung(ctx, "freigaben", namen[0])
	d.Neuaufbau(ctx)
	up.setze(false)
	if r := anfrage(geraet, "ads.werbung.example"); r.Rcode != dns.RcodeSuccess {
		t.Errorf("Freigabe: %s", dns.RcodeToString[r.Rcode])
	}
	d.Sp.SetzeEinstellung(ctx, "freigaben", "")
	// Abgewählte Filterlisten: nichts wird gesperrt.
	d.Sp.SetzeEinstellung(ctx, "filter_aktiv", "0")
	d.Neuaufbau(ctx)
	up.setze(false)
	if r := anfrage(geraet, "ads.werbung.example"); r.Rcode != dns.RcodeSuccess {
		t.Errorf("abgewählt: %s", dns.RcodeToString[r.Rcode])
	}
}

func TestListeBehaeltAltstand(t *testing.T) {
	d, _ := testDienst(t)
	ctx := context.Background()
	var gemeldet []string
	d.Melde = func(c, p string) { gemeldet = append(gemeldet, c+"/"+p) }
	// Bisher: 100 gültige Einträge.
	var b strings.Builder
	for i := range 100 {
		b.WriteString("||n" + string(rune('a'+i%26)) + strings.Repeat("x", i/26) + ".example^\n")
	}
	alt := []byte(b.String())
	os.WriteFile(d.listenDatei("L2"), alt, 0o640)
	d.Sp.SetzeStand(ctx, "L2", Stand{LetzterErfolg: d.Now().Add(-time.Hour).Unix(), Eintraege: 100})
	// Ein leerer Download (Abrufer kann im Test nicht ins Netz) wird über
	// Plausibel geprüft; hier direkt der Pfad ohne Netz:
	r, _ := Normalisieren([]byte("<html>Fehlerseite</html>\n"))
	if Plausibel(r, 100) == "" {
		t.Fatal("Fehlerseite plausibel")
	}
	if got, _ := os.ReadFile(d.listenDatei("L2")); string(got) != string(alt) {
		t.Error("Altstand verändert")
	}
	// Abruffehler bei frischem Erfolg: kein Ereignis; nach 48 h: Ereignis.
	a, _ := NeuerAbrufer(nil, nil)
	d.Abrufer = a
	q := Quelle{ID: "L2", URL: "https://127.0.0.1/liste.txt", Aktiv: true}
	d.aktualisiereListe(ctx, q, new(atomic.Int64))
	if len(gemeldet) != 0 {
		t.Errorf("zu früh gemeldet: %v", gemeldet)
	}
	st, _ := d.Sp.Stand(ctx, "L2")
	if st.Fehler == "" || st.Eintraege != 100 {
		t.Errorf("Stand: %+v", st)
	}
	d.Sp.SetzeStand(ctx, "L2", Stand{LetzterErfolg: d.Now().Add(-49 * time.Hour).Unix(), Eintraege: 100})
	d.aktualisiereListe(ctx, q, new(atomic.Int64))
	d.aktualisiereListe(ctx, q, new(atomic.Int64))
	if strings.Join(gemeldet, ",") != "DNS_LISTE_FEHLER/L2" {
		t.Errorf("gemeldet: %v", gemeldet)
	}
	if got, _ := os.ReadFile(d.listenDatei("L2")); string(got) != string(alt) {
		t.Error("Altstand nach Fehler verändert")
	}
}

func TestSicherungRundweg(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	sp, err := OeffneSpeicher(filepath.Join(dir, "dns.db"), true)
	if err != nil {
		t.Fatal(err)
	}
	sp.SetzeEinstellung(ctx, "freigaben", "beispiel.de")
	sp.DB.Close()
	a := Adapter{Datenbank: filepath.Join(dir, "dns.db"), OhneDienst: true}
	ds, err := a.Sichern(ctx)
	if err != nil {
		t.Fatal(err)
	}
	inhalt := map[string][]byte{ds[0].Name: ds[0].Daten}
	k := sicherung.Komponente{Name: "dns", Schema: 1}
	if err := a.Pruefen(k, inhalt); err != nil {
		t.Fatal(err)
	}
	// Fremde Datenbank (anderes Schema) wird abgelehnt.
	fremd, _ := sqlitex.Open(filepath.Join(dir, "fremd.db"))
	sqlitex.Migrate(fremd, []string{`CREATE TABLE schema_version (version INTEGER NOT NULL); CREATE TABLE x (a TEXT);`})
	fremd.Close()
	fb, _ := os.ReadFile(filepath.Join(dir, "fremd.db"))
	if err := a.Pruefen(k, map[string][]byte{sDB: fb}); err == nil {
		t.Fatal("fremde Datenbank angenommen")
	}
	ziel := Adapter{Datenbank: filepath.Join(t.TempDir(), "dns.db"), OhneDienst: true}
	if err := ziel.Wiederherstellen(ctx, inhalt); err != nil {
		t.Fatal(err)
	}
	sp2, err := OeffneSpeicher(ziel.Datenbank, false)
	if err != nil {
		t.Fatal(err)
	}
	defer sp2.DB.Close()
	if sp2.Einstellung(ctx, "freigaben") != "beispiel.de" || sp2.Einstellung(ctx, "filter_aktiv") != "1" {
		t.Fatal("Einstellungen nicht wiederhergestellt")
	}
}

// Tor-Pfad (SPEC.md 14): eigener Cache, dieselben Listen, einziger Upstream
// ist Tor; ein Tor-Ausfall ergibt SERVFAIL und berührt die DoH-Kette nie.
func TestTorPfad(t *testing.T) {
	d, doh := testDienst(t)
	ctx := context.Background()
	u := &uhr{t: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)}
	d.Now = u.Now
	torUp := &testUp{}
	var quellenMu sync.Mutex
	var quellen []string
	d.tor = NeuerTorPfadMit(func(ctx context.Context, q netip.Addr, m *dns.Msg) (*dns.Msg, error) {
		quellenMu.Lock()
		quellen = append(quellen, q.String())
		quellenMu.Unlock()
		return torUp.Exchange(ctx, m)
	}, u.Now)
	gewaehlt := true
	d.TorGewaehlt = func() bool { return gewaehlt }
	var gemeldet, behoben []string
	d.Melde = func(c, p string) { gemeldet = append(gemeldet, c+"/"+p) }
	d.Behoben = func(c, p string) { behoben = append(behoben, c+"/"+p) }
	os.WriteFile(d.listenDatei("L1"), []byte("||werbung.example^\n"), 0o640)
	d.Neuaufbau(ctx)
	neu := func(up upstream.Upstream) *proxy.Proxy {
		px, err := d.neuerProxy(nil, nil, up, d.Handler)
		if err != nil {
			t.Fatal(err)
		}
		return px
	}
	pxNormal, pxTor := neu(wechsel{d}), neu(d.tor)
	anfrageVon := func(px *proxy.Proxy, name, von string) *dns.Msg {
		dctx := &proxy.DNSContext{Proto: proxy.ProtoUDP, Req: frage(name), Addr: netip.MustParseAddrPort(von)}
		if err := d.Handler(ctx, px, dctx); err != nil {
			t.Fatal(err)
		}
		return dctx.Res
	}
	anfrage := func(px *proxy.Proxy, name string) *dns.Msg { return anfrageVon(px, name, "10.218.0.5:40000") }
	if r := anfrage(pxTor, "ads.werbung.example"); r.Rcode != dns.RcodeNameError || torUp.zahl() != 0 {
		t.Fatalf("Sperrliste im Tor-Pfad: %s", dns.RcodeToString[r.Rcode])
	}
	if r := anfrage(pxTor, "example.org"); r.Rcode != dns.RcodeSuccess || torUp.zahl() != 1 || doh.zahl() != 0 {
		t.Fatalf("über Tor: %v tor=%d doh=%d", r, torUp.zahl(), doh.zahl())
	}
	// Eigener Cache: Der normale Pfad kennt die Antwort nicht und umgekehrt.
	anfrage(pxNormal, "example.org")
	if doh.zahl() != 1 {
		t.Fatal("normaler Pfad nutzt den Tor-Cache")
	}
	anfrage(pxTor, "example.org")
	if torUp.zahl() != 1 {
		t.Fatal("Tor-Cache nicht genutzt")
	}
	// Trennung je Gerät: Jedes Gerät fragt Tor von seiner eigenen
	// Loopback-Adresse aus, IPv4 und IPv6 desselben Geräts von derselben.
	anfrageVon(pxTor, "zwei.example.org", "10.218.0.6:40000")
	anfrageVon(pxTor, "drei.example.org", "[fd12:3456:789a:1::5]:40000")
	quellenMu.Lock()
	if strings.Join(quellen, " ") != "127.53.0.5 127.53.0.6 127.53.0.5" {
		t.Fatalf("Absender je Gerät: %v", quellen)
	}
	quellenMu.Unlock()
	// Ohne Gerätezuordnung wird Tor nie gefragt.
	if _, err := d.tor.Exchange(ctx, frage("ohne.example.org")); err == nil {
		t.Fatal("Tor-Anfrage ohne Gerät angenommen")
	}
	// Tor aus: SERVFAIL, kein Rückfall auf DoH.
	torUp.setze(true)
	vorher := doh.zahl()
	if r := anfrage(pxTor, "neu.example.org"); r.Rcode != dns.RcodeServerFailure || doh.zahl() != vorher {
		t.Fatalf("Tor-Ausfall: %s, DoH %d→%d", dns.RcodeToString[r.Rcode], vorher, doh.zahl())
	}
	// Prüfung und Ereignis erst nach einer Stunde Ausfall.
	d.torPruefen(ctx)
	if z := d.tor.Zustand(); z.Erreichbar || z.AusfallSeit == 0 || len(gemeldet) != 0 {
		t.Fatalf("Zustand %+v, gemeldet %v", z, gemeldet)
	}
	u.weiter(AusfallMeldenAb + time.Minute)
	d.torPruefen(ctx)
	if len(gemeldet) != 1 || gemeldet[0] != "DNS_TOR_AUSFALL/tor" {
		t.Fatal(gemeldet)
	}
	torUp.setze(false)
	d.torPruefen(ctx)
	if len(behoben) != 1 || !d.tor.Zustand().Erreichbar {
		t.Fatal(behoben)
	}
	// Abgewählt: keine Prüfung über Tor.
	gewaehlt = false
	n := torUp.zahl()
	d.torPruefen(ctx)
	if torUp.zahl() != n {
		t.Fatal("Prüfung trotz Abwahl")
	}
	// Eine leere Antwort (etwa NOTIMP für MX) ist keine erfolgreiche Prüfung.
	if quellen[len(quellen)-1] != "127.0.0.1" {
		t.Fatalf("Prüfanfrage von %s statt von 127.0.0.1", quellen[len(quellen)-1])
	}
	leer := NeuerTorPfadMit(TorFrageVon(antwortUp{rcode: dns.RcodeNotImplemented}), u.Now)
	if err := leer.Pruefen(ctx); err == nil {
		t.Fatal("NOTIMP als erreichbar gewertet")
	}
}

// Der echte UDP-Weg fragt tatsächlich von der Adresse des Geräts aus; Tor
// sieht so je Gerät einen eigenen Client (IsolateClientAddr).
func TestTorPfadUDPAbsender(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var gesehen []string
	srv := &dns.Server{PacketConn: pc, Handler: dns.HandlerFunc(func(w dns.ResponseWriter, m *dns.Msg) {
		mu.Lock()
		gesehen = append(gesehen, netip.MustParseAddrPort(w.RemoteAddr().String()).Addr().String())
		mu.Unlock()
		r := new(dns.Msg).SetReply(m)
		r.Answer = append(r.Answer, &dns.A{Hdr: dns.RR_Header{Name: m.Question[0].Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 60},
			A: net.IPv4(192, 0, 2, 7)})
		w.WriteMsg(r)
	})}
	go srv.ActivateAndServe()
	defer srv.Shutdown()
	tp, err := NeuerTorPfad("udp://"+pc.LocalAddr().String(), nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, idx := range []int{5, 300} {
		if r, err := tp.Exchange(mitTorQuelle(ctx, TorQuelle(idx)), frage("example.org")); err != nil || len(r.Answer) != 1 {
			t.Fatalf("Index %d: %v %v", idx, r, err)
		}
	}
	if err := tp.Pruefen(ctx); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(gesehen, " ") != "127.53.0.5 127.53.1.44 127.0.0.1" {
		t.Fatalf("Absender: %v", gesehen)
	}
	for _, a := range []string{"udp://192.0.2.1:53", "tcp://127.0.0.1:9053", "127.0.0.1:9053"} {
		if _, err := NeuerTorPfad(a, nil); err == nil {
			t.Fatalf("%s angenommen", a)
		}
	}
	if TorQuelle(1).IsValid() || TorQuelle(0x10000).IsValid() {
		t.Fatal("ungültiger Index ergibt eine Adresse")
	}
}

type antwortUp struct{ rcode int }

func (a antwortUp) Exchange(_ context.Context, m *dns.Msg) (*dns.Msg, error) {
	return new(dns.Msg).SetRcode(m, a.rcode), nil
}
func (antwortUp) Address() string { return "antwort" }
func (antwortUp) Close() error    { return nil }

// Anbieter-Pfad (SPEC.md 12.5): Sperrlisten wie überall, erlaubte Anfragen
// nur beim DNS-Server des Anbieters, nie über DoH oder den Cache.
func TestAnbieterPfad(t *testing.T) {
	d, doh := testDienst(t)
	ctx := context.Background()
	d.AnbieterDatei = filepath.Join(t.TempDir(), "anbieter.json")
	os.WriteFile(d.listenDatei("L1"), []byte("||werbung.example^\n"), 0o640)
	d.Neuaufbau(ctx)
	var gefragt int
	var fehler error
	var wege []string
	d.anbFragen = func(_ context.Context, z *anbieterWeg, m *dns.Msg) (*dns.Msg, error) {
		wege = append(wege, z.server.String()+" von "+z.quelle.String())
		gefragt++
		if fehler != nil {
			return nil, fehler
		}
		r := new(dns.Msg).SetReply(m)
		r.Id = 4711
		r.Answer = []dns.RR{&dns.A{Hdr: dns.RR_Header{Name: m.Question[0].Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 60}, A: net.IPv4(192, 0, 2, 9)}}
		return r, nil
	}
	px, err := d.neuerProxy(nil, nil, wechsel{d}, d.Handler)
	if err != nil {
		t.Fatal(err)
	}
	anfrage := func(von, name string) *dns.Msg {
		dctx := &proxy.DNSContext{Proto: proxy.ProtoUDP, Req: frage(name), Addr: netip.MustParseAddrPort(von)}
		if err := d.Handler(ctx, px, dctx); err != nil {
			t.Fatal(err)
		}
		return dctx.Res
	}
	// Zwei Verbindungen; 10.218.0.7 ist Anbieter-Gerät ohne Verbindung.
	st := AnbieterStand{Adressen: []string{"10.218.0.5", "fd12:3456:789a:1::5", "10.218.0.6", "10.218.0.7"}, Wege: []AnbieterWeg{
		{Nr: 1, Adressen: []string{"10.218.0.5", "fd12:3456:789a:1::5"}, DNS4: "10.64.0.1", Quelle4: "10.218.1.1"},
		{Nr: 3, Adressen: []string{"10.218.0.6"}, DNS4: "172.16.0.1", Quelle4: "10.218.1.3"}}}
	if err := d.anbieterSetzen(st); err != nil {
		t.Fatal(err)
	}
	if r := anfrage("10.218.0.5:4000", "ads.werbung.example"); r.Rcode != dns.RcodeNameError || gefragt != 0 {
		t.Fatalf("Sperre: %v", r)
	}
	for _, von := range []string{"10.218.0.5:4000", "[fd12:3456:789a:1::5]:4000"} {
		r := anfrage(von, "example.org")
		if r.Rcode != dns.RcodeSuccess || len(r.Answer) != 1 || r.Id == 4711 {
			t.Fatalf("über den Anbieter: %v", r)
		}
	}
	anfrage("10.218.0.6:4000", "example.org")
	if gefragt != 3 || doh.zahl() != 0 || !slices.Equal(wege, []string{"10.64.0.1 von 10.218.1.1", "10.64.0.1 von 10.218.1.1", "172.16.0.1 von 10.218.1.3"}) {
		t.Fatalf("Anbieter %d %v, DoH %d", gefragt, wege, doh.zahl())
	}
	// Anbieter-Gerät ohne Verbindung: SERVFAIL, nie DoH.
	if r := anfrage("10.218.0.7:4000", "example.org"); r.Rcode != dns.RcodeServerFailure || doh.zahl() != 0 || gefragt != 3 {
		t.Fatalf("ohne Verbindung: %v", r)
	}
	gefragt = 2
	fehler = errors.New("Tunnel weg")
	if r := anfrage("10.218.0.5:4000", "example.net"); r.Rcode != dns.RcodeServerFailure || doh.zahl() != 0 {
		t.Fatalf("Ausfall: %v, DoH %d", r, doh.zahl())
	}
	fehler = nil
	// Normale Geräte bleiben beim DoH-Pfad.
	if r := anfrage("10.218.0.2:4000", "example.org"); r.Rcode != dns.RcodeSuccess || doh.zahl() != 1 || gefragt != 3 {
		t.Fatalf("normal: %v, DoH %d, Anbieter %d", r, doh.zahl(), gefragt)
	}
	// Neustart: Die gespeicherte Liste gilt weiter.
	d.anb.Store(leererAnbieterZustand())
	d.anbieterLaden()
	anfrage("10.218.0.5:4000", "example.com")
	if gefragt != 4 {
		t.Fatal("Liste nach Neustart verloren")
	}
	// Am Tor-Lauscher gilt die Zuordnung nie, auch wenn sie veraltet ist
	// (Audit v2.3, M-12).
	vorher := gefragt
	torAnfrage := &proxy.DNSContext{Proto: proxy.ProtoUDP, Req: frage("tor.example"), Addr: netip.MustParseAddrPort("10.218.0.5:4000")}
	if err := d.HandlerTor(ctx, px, torAnfrage); err != nil || torAnfrage.Res == nil || torAnfrage.Res.Rcode != dns.RcodeSuccess || gefragt != vorher {
		t.Fatalf("Tor-Lauscher: %v %v, Anbieter %d", err, torAnfrage.Res, gefragt-vorher)
	}
	// Unlesbare oder fehlende Liste: keine Antwort aus dem Tunnel, bis neu
	// gemeldet (Audit v2.3, M-15).
	os.Remove(d.AnbieterDatei)
	d.anbieterLaden()
	if r := anfrage("10.218.0.2:4000", "example.org"); r.Rcode != dns.RcodeServerFailure {
		t.Fatalf("fehlende Liste: %v", r)
	}
	os.WriteFile(d.AnbieterDatei, []byte("{kaputt"), 0o600)
	d.anbieterLaden()
	if r := anfrage("10.218.0.2:4000", "example.org"); r.Rcode != dns.RcodeServerFailure {
		t.Fatalf("unbekannt: %v", r)
	}
	if err := d.anbieterSetzen(AnbieterStand{Adressen: []string{}}); err != nil {
		t.Fatal(err)
	}
	if r := anfrage("10.218.0.5:4000", "example.org"); r.Rcode != dns.RcodeSuccess || gefragt != 4 {
		t.Fatalf("nach Entfernen: %v, Anbieter %d", r, gefragt)
	}
	// Ohne DNS-Weg: SERVFAIL statt DoH.
	if err := d.anbieterSetzen(AnbieterStand{Adressen: []string{"10.218.0.5"}}); err != nil {
		t.Fatal(err)
	}
	d.anbFragen = nil
	vorher = doh.zahl()
	if r := anfrage("10.218.0.5:4000", "neu.example.org"); r.Rcode != dns.RcodeServerFailure || doh.zahl() != vorher {
		t.Fatalf("ohne Weg: %v", r)
	}
	// Gespeicherte Datei aus v1.3 (eine Verbindung): gilt als Weg 1.
	alt := `{"adressen":["10.218.0.5"],"dns4":"10.64.0.1","quelle4":"10.66.1.2"}`
	os.WriteFile(d.AnbieterDatei, []byte(alt), 0o600)
	d.anbieterLaden()
	if z := d.anb.Load(); z.unbekannt || z.quellen[netip.MustParseAddr("10.218.0.5")] != z.wege[1] || z.wege[1].quelle != netip.MustParseAddr("10.66.1.2") {
		t.Fatalf("alte Datei: %+v", z)
	}
	a5 := []string{"10.218.0.5"}
	for _, kaputt := range []AnbieterStand{
		{Adressen: []string{"198.51.100.5"}},
		{Adressen: []string{"10.218.0.1"}},
		{DNS4: "10.218.0.1", Quelle4: "10.66.1.2"},
		{DNS4: "10.64.0.1"},
		{DNS4: "10.64.0.1", Quelle4: "fc00::1"},
		{DNS6: "127.0.0.1", Quelle6: "::1"},
		{Adressen: a5, Wege: []AnbieterWeg{{Nr: 0, DNS4: "10.64.0.1", Quelle4: "10.218.1.1"}}},
		{Adressen: a5, Wege: []AnbieterWeg{{Nr: maxAnbieterWege + 1, DNS4: "10.64.0.1", Quelle4: "10.218.1.1"}}},
		{Adressen: a5, Wege: []AnbieterWeg{{Nr: 1, DNS4: "10.64.0.1", Quelle4: "10.218.1.1"}, {Nr: 1, DNS4: "10.64.0.1", Quelle4: "10.218.1.2"}}},
		{Adressen: a5, Wege: []AnbieterWeg{{Nr: 1, Adressen: []string{"10.218.0.6"}, DNS4: "10.64.0.1", Quelle4: "10.218.1.1"}}},
		{Adressen: a5, Wege: []AnbieterWeg{{Nr: 1, Adressen: a5, DNS4: "10.64.0.1", Quelle4: "10.218.1.1"}, {Nr: 2, Adressen: a5, DNS4: "10.64.0.1", Quelle4: "10.218.1.2"}}},
		{Adressen: a5, DNS4: "10.64.0.1", Quelle4: "10.66.1.2", Wege: []AnbieterWeg{{Nr: 1, DNS4: "10.64.0.1", Quelle4: "10.218.1.1"}}},
	} {
		if d.anbieterSetzen(kaputt) == nil {
			t.Errorf("angenommen: %+v", kaputt)
		}
	}
}

// anbieterFragen weicht bei abgeschnittener Antwort auf TCP aus.
func TestAnbieterFragenTCP(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := pc.LocalAddr().(*net.UDPAddr).Port
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		pc.Close()
		t.Skip("Port für TCP belegt")
	}
	var tcp atomic.Int32
	h := dns.HandlerFunc(func(w dns.ResponseWriter, m *dns.Msg) {
		r := new(dns.Msg).SetReply(m)
		if _, ok := w.RemoteAddr().(*net.UDPAddr); ok {
			r.Truncated = true
		} else {
			tcp.Add(1)
			r.Answer = []dns.RR{&dns.A{Hdr: dns.RR_Header{Name: m.Question[0].Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 60}, A: net.IPv4(192, 0, 2, 1)}}
		}
		w.WriteMsg(r)
	})
	su, st := &dns.Server{PacketConn: pc, Handler: h}, &dns.Server{Listener: ln, Handler: h}
	go su.ActivateAndServe()
	go st.ActivateAndServe()
	defer su.Shutdown()
	defer st.Shutdown()
	alt := anbieterPort
	anbieterPort = uint16(port)
	defer func() { anbieterPort = alt }()
	lo := netip.MustParseAddr("127.0.0.1")
	r, err := anbieterFragen(context.Background(), &anbieterWeg{server: lo, quelle: lo}, frage("example.org"))
	if err != nil || len(r.Answer) != 1 || tcp.Load() != 1 {
		t.Fatal(r, err, tcp.Load())
	}
	if _, err := anbieterFragen(context.Background(), nil, frage("example.org")); err == nil {
		t.Fatal("ohne Server beantwortet")
	}
}

// TestKeinChownImFilter: Der DNS-Filter läuft mit SystemCallFilter=~@privileged;
// fchown beendet ihn dort mit SIGSYS (Laborbefund v1.3: Absturzschleife bei
// jeder Anbieter-Meldung). Seine Dateien schreibt er deshalb ohne chown.
func TestKeinChownImFilter(t *testing.T) {
	dateien, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range dateien {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, verboten := range []string{"WriteFileAtomic", "Chown(", "Lchown("} {
			if strings.Contains(string(b), verboten) {
				t.Errorf("%s verwendet %s; der Systemaufruffilter des Dienstes verbietet chown", f, verboten)
			}
		}
	}
}

func TestDateiErsetzen(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.json")
	if err := dateiErsetzen(p, []byte("eins")); err != nil {
		t.Fatal(err)
	}
	st1, _ := os.Stat(p)
	if err := dateiErsetzen(p, []byte("eins")); err != nil {
		t.Fatal(err)
	}
	st2, _ := os.Stat(p)
	if !os.SameFile(st1, st2) {
		t.Fatal("unveränderter Inhalt wurde neu geschrieben")
	}
	if err := dateiErsetzen(p, []byte("zwei")); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	st3, _ := os.Stat(p)
	if string(b) != "zwei" || st3.Mode().Perm() != 0o600 {
		t.Fatalf("Inhalt %q, Rechte %v", b, st3.Mode().Perm())
	}
	if rest, _ := filepath.Glob(filepath.Join(filepath.Dir(p), ".a.json.neu-*")); len(rest) != 0 {
		t.Fatalf("temporäre Dateien übrig: %v", rest)
	}
}

// Eine Instanz aus der Zeit vor v1.4 (ohne „standardstand“) erhält L8 genau
// einmal und aktiv; entfernt der Betreiber L8, kommt sie nicht wieder (SPEC.md 13.1).
func TestStandardlisteNachtragen(t *testing.T) {
	pfad := filepath.Join(t.TempDir(), "dns.db")
	sp, err := OeffneSpeicher(pfad, true)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	// Zustand einer v1.3-Instanz nachbilden.
	if _, err := sp.DB.Exec(`DELETE FROM filter_source WHERE id = 'L8'; DELETE FROM setting WHERE key = 'standardstand'`); err != nil {
		t.Fatal(err)
	}
	sp.DB.Close()
	sp, err = OeffneSpeicher(pfad, true)
	if err != nil {
		t.Fatal(err)
	}
	var aktiv, pos int
	if err := sp.DB.QueryRow(`SELECT aktiv, pos FROM filter_source WHERE id = 'L8'`).Scan(&aktiv, &pos); err != nil || aktiv != 1 || pos != 7 {
		t.Fatalf("L8 nicht nachgetragen: aktiv=%d pos=%d err=%v", aktiv, pos, err)
	}
	if v := sp.Einstellung(ctx, "standardstand"); v != "8" {
		t.Fatalf("standardstand = %q", v)
	}
	sp.DB.Exec(`DELETE FROM filter_source WHERE id = 'L8'`)
	sp.DB.Close()
	sp, err = OeffneSpeicher(pfad, true)
	if err != nil {
		t.Fatal(err)
	}
	defer sp.DB.Close()
	var n int
	sp.DB.QueryRow(`SELECT count(*) FROM filter_source WHERE id = 'L8'`).Scan(&n)
	if n != 0 {
		t.Fatal("entfernte L8 wurde erneut nachgetragen")
	}
}

// Audit v2.3, M-13: Der Filter nimmt so viele Wege an, wie der
// WireGuard-Adapter Verbindungen erlaubt.
func TestAnbieterWegeHoechstzahl(t *testing.T) {
	if maxAnbieterWege != vpn.MaxAnbieter {
		t.Fatalf("Filter %d, Adapter %d", maxAnbieterWege, vpn.MaxAnbieter)
	}
}

// Ein Rückweg stellt Datenbank und Journaldateien genau wieder her; eine
// vorher fehlende Datei verschwindet wieder (Audit v2.3, H-3).
func TestRueckweg(t *testing.T) {
	ctx := context.Background()
	db, dir := filepath.Join(t.TempDir(), "x.db"), t.TempDir()
	if err := os.WriteFile(db, []byte("alt"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := Adapter{Datenbank: db, OhneDienst: true}
	if err := a.RueckwegAnlegen(ctx, dir); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(db, []byte("neu"), 0o600)
	os.WriteFile(db+"-wal", []byte("neu"), 0o600)
	if err := a.Zuruecknehmen(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(db); string(b) != "alt" {
		t.Errorf("Datenbank: %q", b)
	}
	if _, err := os.Stat(db + "-wal"); err == nil {
		t.Error("neues WAL blieb liegen")
	}
	if err := a.Freigeben(ctx); err != nil {
		t.Error(err)
	}
	if err := a.RueckwegEntfernen(); err != nil {
		t.Error(err)
	}
}

func TestFehlerKlasse(t *testing.T) {
	for err, soll := range map[error]string{ErrZuGross: FehlerZuGross, ErrKeinText: FehlerKeinText,
		ErrNichtErlaubt: FehlerNichtErlbt, errors.New("Zeitüberschreitung"): FehlerAbruf} {
		if got := fehlerKlasse(fmt.Errorf("Liste: %w", err)); got != soll {
			t.Errorf("%v: %s statt %s", err, got, soll)
		}
	}
}

func TestResolverlisteNachRang(t *testing.T) {
	sp, err := OeffneSpeicher(filepath.Join(t.TempDir(), "dns.db"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer sp.DB.Close()
	l, err := sp.Resolverliste(context.Background())
	if err != nil || len(l) == 0 {
		t.Fatalf("%d Resolver, %v", len(l), err)
	}
	for i := 1; i < len(l); i++ {
		if l[i-1].Rang >= l[i].Rang {
			t.Errorf("Reihenfolge: %d vor %d", l[i-1].Rang, l[i].Rang)
		}
	}
}
