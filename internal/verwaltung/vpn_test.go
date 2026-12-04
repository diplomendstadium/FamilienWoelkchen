package verwaltung

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"

	"net/netip"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/dnsfilter"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/vpn"
)

// fakeWG ersetzt Kernel, wg und nft.
type fakeWG struct {
	peers map[string]bool
	st    *vpn.Store
	sets  vpn.Sets
	// Tor-Modus: Wahl und Ergebnis der Tor-Prüfung.
	tor       bool
	torFehler error
	d         *vpn.Dienst
}

func (f *fakeWG) SchnittstelleSichern(context.Context, netip.Prefix) (bool, error) { return false, nil }
func (f *fakeWG) Dump(context.Context) ([]byte, error) {
	s := "privkey\tpubkey\t51820\toff\n"
	for p := range f.peers {
		s += p + "\t(none)\t(none)\t10.218.0.2/32\t0\t0\t0\toff\n"
	}
	return []byte(s), nil
}
func (f *fakeWG) PeerSetzen(_ context.Context, pub string, _ []netip.Prefix) error {
	f.peers[pub] = true
	return nil
}
func (f *fakeWG) PeerEntfernen(_ context.Context, pub string) error { delete(f.peers, pub); return nil }
func (f *fakeWG) SetsSetzen(_ context.Context, s vpn.Sets) error    { f.sets = s; return nil }
func (f *fakeWG) SetsLesen(context.Context) (vpn.Sets, error)       { return f.sets, nil }
func (f *fakeWG) VerbindungenTrennen(context.Context, []netip.Addr) error {
	return nil
}

type keinNetz struct{}

func (keinNetz) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("kein Netz im Test")
}

// vpnUmgebung verbindet die Oberfläche in-process mit echtem VPN-Adapter
// und DNS-Filter; Aufrufer ist das Konto der Oberfläche (fw-vpn).
func vpnUmgebung(t *testing.T) (*umgebung, *fakeWG) {
	u := neueUmgebung(t, "vpn")
	dir := t.TempDir()
	st, err := vpn.OeffneStore(filepath.Join(dir, "vpn.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.DB.Close() })
	st.Now = u.uhr.now
	wg := &fakeWG{peers: map[string]bool{}, st: st}
	vd := &vpn.Dienst{K: vpn.Konfig{Domain: "familie.test", ULA: "fd12:3456:789a::/48"}, S: st, Sys: wg, Logf: func(string, ...any) {},
		SchluesselPfad: filepath.Join(dir, "server.key"),
		TorGewaehlt:    func() bool { return wg.tor }, TorPruefen: func(context.Context) error { return wg.torFehler }}
	wg.d = vd
	if err := vd.Vorbereiten(context.Background()); err != nil {
		t.Fatal(err)
	}
	sp, err := dnsfilter.OeffneSpeicher(filepath.Join(dir, "dns.db"), true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sp.DB.Close() })
	// Kein Netz im Test: jeder Listenabruf scheitert.
	ab := &dnsfilter.Abrufer{Client: &http.Client{Transport: keinNetz{}}}
	dd := &dnsfilter.Dienst{K: dnsfilter.Konfig{ULA: "fd12:3456:789a::/48"}, Sp: sp, Abrufer: ab, ListenDir: dir, Logf: func(string, ...any) {}}
	if err := dd.Vorbereiten(context.Background()); err != nil {
		t.Fatal(err)
	}
	ops := map[string]map[string]lokalrpc.Op{vpn.Socket: vd.Ops(), dnsfilter.Socket: dd.Ops()}
	u.s.cfg.Lokal = func(ctx context.Context, socket, op string, args, aus any) error {
		if args == nil {
			args = struct{}{}
		}
		a, _ := json.Marshal(args)
		raw, _ := json.Marshal(lokalrpc.Anfrage{V: 1, Op: op, Args: a})
		ant := lokalrpc.Verteile(ctx, ops[socket], "fw-vpn", raw)
		if !ant.OK {
			return &lokalrpc.Fehler{Code: ant.Code, Meldung: ant.Meldung}
		}
		if aus != nil && len(ant.Daten) > 0 {
			return json.Unmarshal(ant.Daten, aus)
		}
		return nil
	}
	return u, wg
}

var geraeteLink = regexp.MustCompile(`href="/geraete/([0-9a-f]{16})"`)

func TestVPNGeraete(t *testing.T) {
	u, wg := vpnUmgebung(t)
	c := u.client()
	seed, _ := c.einrichten(neuPW)
	u.uhr.add(6 * time.Minute)

	b := c.do("GET", "/", nil).Body.String()
	for _, want := range []string{"<strong>0</strong> von 30", "vpn.familie.test:51820", "Noch keine Geräte", "Erwachseneninhalte", "Sperrlisten aktiv"} {
		if !strings.Contains(b, want) {
			t.Errorf("Startseite ohne %q", want)
		}
	}
	// Formular mit eigener CSP für die Skripte, sonst keine Skripte.
	w := c.do("GET", "/geraete/neu", nil)
	if csp := w.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe") {
		t.Errorf("CSP %q", csp)
	}
	if csp := c.do("GET", "/dns", nil).Header().Get("Content-Security-Policy"); strings.Contains(csp, "script-src") {
		t.Errorf("DNS-Seite mit Skripten: %q", csp)
	}

	// Serververfahren: Schlüssel einmalig in der Antwort, QR als SVG, nichts gespeichert.
	w = c.post("/geraete/neu", "name", "Handy Mia", "ablauf", "", "verfahren", "server", "public_key", "", "antwort", "html")
	b = w.Body.String()
	// html/template schreibt „+“ als &#43;; der Browser zeigt es richtig.
	m := regexp.MustCompile(`PrivateKey = ([A-Za-z0-9+/=]{44})`).FindStringSubmatch(html.UnescapeString(b))
	if m == nil || !strings.Contains(b, "<svg class=\"qrbild\"") || !strings.Contains(b, `download="wolke-`) {
		t.Fatalf("Ergebnisseite unvollständig:\n%s", b)
	}
	if len(wg.peers) != 1 {
		t.Fatalf("Peers %v", wg.peers)
	}
	id := geraeteLink.FindStringSubmatch(b)[1]
	if strings.Contains(c.do("GET", "/geraete/"+id+"/konfig", nil).Body.String(), m[1]) {
		t.Fatal("privater Schlüssel erneut abrufbar")
	}

	// Browserverfahren nur per JSON; der Server sieht nur den öffentlichen Schlüssel.
	priv, _ := vpn.NeuerSchluessel()
	pub, _ := vpn.Oeffentlich(priv)
	v := url.Values{"csrf": {c.csrf("/geraete/neu")}, "name": {"Laptop"}, "ablauf": {"2027-01-31"}, "verfahren": {"browser"},
		"public_key": {vpn.SchluesselText(pub)}, "antwort": {"json"}}
	w = c.do("POST", "/geraete/neu", v)
	var j map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &j); err != nil || j["ok"] != true || !strings.Contains(j["konfig"].(string), vpn.Platzhalter) {
		t.Fatalf("JSON-Antwort %s", w.Body.String())
	}
	v.Set("antwort", "html")
	v.Set("csrf", c.csrf("/geraete/neu"))
	if b := c.do("POST", "/geraete/neu", v).Body.String(); !strings.Contains(b, "braucht JavaScript") {
		t.Error("Browserverfahren ohne JSON angenommen")
	}
	// Doppelter Schlüssel und ungültige Eingaben mit verständlicher Meldung.
	v.Set("antwort", "json")
	v.Set("csrf", c.csrf("/geraete/neu"))
	json.Unmarshal(c.do("POST", "/geraete/neu", v).Body.Bytes(), &j)
	if j["ok"] != false || !strings.Contains(j["fehler"].(string), "Schlüssel") {
		t.Errorf("doppelter Schlüssel: %v", j)
	}
	if b := c.post("/geraete/neu", "name", "x", "ablauf", "2020-01-01", "verfahren", "eigen", "public_key", "kaputt", "antwort", "html").Body.String(); !strings.Contains(b, "Ablauf") {
		t.Error("Ablauf in der Vergangenheit nicht gemeldet")
	}

	// Geräteseite, Ablauf, Torrent-Ausnahme, Widerruf, Löschen (frisch).
	b = c.do("GET", "/geraete/"+id, nil).Body.String()
	if !strings.Contains(b, "Handy Mia") || !strings.Contains(b, "10.218.0.2") || !strings.Contains(b, "fd12:3456:789a:1::2") {
		t.Errorf("Geräteseite:\n%s", b)
	}
	wantRedirect(t, c.post("/geraete/"+id, "aktion", "torrent", "frei", "ja"), "/geraete/"+id)
	if b := c.do("GET", "/geraete/"+id, nil).Body.String(); !strings.Contains(b, "für dieses Gerät ausgesetzt") {
		t.Error("Torrent-Ausnahme nicht angezeigt")
	}
	wantRedirect(t, c.post("/geraete/"+id, "aktion", "widerrufen"), "/geraete/"+id)
	if len(wg.peers) != 2 {
		t.Fatal("Widerruf ohne Häkchen ausgeführt")
	}
	wantRedirect(t, c.post("/geraete/"+id, "aktion", "widerrufen", "verstanden", "ja"), "/geraete/"+id)
	if len(wg.peers) != 1 {
		t.Fatalf("Widerruf nicht wirksam: %v", wg.peers)
	}
	wantRedirect(t, c.post("/geraete/"+id, "aktion", "loeschen", "verstanden", "ja"), "/bestaetigen")
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/konto")
	wantRedirect(t, c.post("/geraete/"+id, "aktion", "loeschen", "verstanden", "ja"), "/")
	if w := c.do("GET", "/geraete/"+id, nil); w.Code != 404 {
		t.Errorf("gelöschtes Gerät: %d", w.Code)
	}
	if w := c.do("GET", "/geraete/..%2fx", nil); w.Code != 404 {
		t.Errorf("ungültige ID: %d", w.Code)
	}
}

func TestVPNSeitenNurImVPN(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	c.einrichten(neuPW)
	for _, p := range []string{"/geraete/neu", "/dns", "/anleitungen", "/vpn.js"} {
		if w := c.do("GET", p, nil); w.Code != 404 {
			t.Errorf("%s im Adminbereich: %d", p, w.Code)
		}
	}
}

func TestVPNDNSSeite(t *testing.T) {
	u, _ := vpnUmgebung(t)
	c := u.client()
	c.einrichten(neuPW)
	b := c.do("GET", "/dns", nil).Body.String()
	for _, want := range []string{"noch keine Daten", "dns.adguard-dns.com", "Block List Project: Torrent", "Freigaben", "Erwachseneninhalte"} {
		if !strings.Contains(b, want) {
			t.Errorf("DNS-Seite ohne %q", want)
		}
	}
	wantRedirect(t, c.post("/dns", "aktion", "freigaben", "namen", "beispiel.de\n*.Example.ORG\n"), "/dns")
	if b := c.do("GET", "/dns", nil).Body.String(); !strings.Contains(b, "beispiel.de\nexample.org") {
		t.Error("Freigaben nicht gespeichert")
	}
	wantRedirect(t, c.post("/dns", "aktion", "liste_neu", "titel", "Intern", "url", "https://192.168.1.5/liste.txt"), "/dns")
	if b := c.do("GET", "/", nil).Body.String(); strings.Contains(b, "Intern") {
		t.Error("private Listenadresse angenommen")
	}
	wantRedirect(t, c.post("/dns", "aktion", "resolver", "rang", "2", "url", "https://dns.example.net/dns-query", "bootstrap", "10.0.0.1"), "/dns")
	if b := c.do("GET", "/dns", nil).Body.String(); strings.Contains(b, "dns.example.net") {
		t.Error("Resolver mit privater Adresse angenommen")
	}
	wantRedirect(t, c.post("/dns", "aktion", "resolver", "rang", "2", "url", "https://dns.example.net/dns-query", "bootstrap", "203.0.113.53, 2001:db8::53"), "/dns")
	if b := c.do("GET", "/dns", nil).Body.String(); !strings.Contains(b, "dns.example.net") {
		t.Error("Resolver nicht gespeichert")
	}
	if b := c.do("GET", "/anleitungen", nil).Body.String(); !strings.Contains(b, "Ab Android 7.0") || !strings.Contains(b, "geprüft am") {
		t.Error("Anleitungen ohne Mindestversion oder Prüfdatum")
	}
}

// Nach einer Wiederherstellung bleiben die Geräte gesperrt, bis der Betreiber
// sie mit frischer Bestätigung freigibt (SPEC.md 17.5).
func TestVPNFreigabeNachWiederherstellung(t *testing.T) {
	u, wg := vpnUmgebung(t)
	c := u.client()
	seed, _ := c.einrichten(neuPW)
	u.uhr.add(6 * time.Minute)
	c.post("/geraete/neu", "name", "Laptop", "ablauf", "", "verfahren", "server", "public_key", "", "antwort", "html")
	if len(wg.peers) != 1 {
		t.Fatal(wg.peers)
	}
	ctx := context.Background()
	for k, v := range map[string]string{vpn.EinstPruefungSeit: fmt.Sprint(u.uhr.now().Unix()),
		vpn.EinstPruefungSicherung: "1796000000", vpn.EinstPruefungULA: "fd12:3456:789a::/48"} {
		wg.st.SetzeEinstellung(ctx, k, v)
	}
	b := c.do("GET", "/", nil).Body.String()
	for _, want := range []string{"Wiederhergestellte Geräte prüfen", "gesperrt bis zur Freigabe", "Geräte freigeben"} {
		if !strings.Contains(b, want) {
			t.Errorf("Startseite ohne %q", want)
		}
	}
	wantRedirect(t, c.post("/freigeben"), "/")
	wantRedirect(t, c.post("/freigeben", "verstanden", "ja"), "/bestaetigen")
	if wg.st.LiesPruefung(ctx, "fd12:3456:789a::/48") == nil {
		t.Fatal("ohne frische Bestätigung freigegeben")
	}
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/konto")
	wantRedirect(t, c.post("/freigeben", "verstanden", "ja"), "/")
	if wg.st.LiesPruefung(ctx, "fd12:3456:789a::/48") != nil {
		t.Fatal("Prüfzustand nicht beendet")
	}
	if b := c.do("GET", "/", nil).Body.String(); strings.Contains(b, "Wiederhergestellte Geräte prüfen") || !strings.Contains(b, "freigegeben") {
		t.Error("Startseite nach Freigabe")
	}
}

// TestVPNTorModus: Moduswechsel auf der Geräteseite (SPEC.md 14). Ein
// fehlgeschlagener Wechsel lässt das Gerät gesperrt, ein abgewählter
// Tor-Modus sperrt Tor-Geräte; nie steht ein Tor-Gerät im normalen Pfad.
func TestVPNTorModus(t *testing.T) {
	u, wg := vpnUmgebung(t)
	c := u.client()
	c.einrichten(neuPW)
	b := c.post("/geraete/neu", "name", "Laptop", "ablauf", "", "verfahren", "server", "public_key", "", "antwort", "html").Body.String()
	id := geraeteLink.FindStringSubmatch(b)[1]
	seite := func() string { return c.do("GET", "/geraete/"+id, nil).Body.String() }
	pfad := func() (n4, t4 int) { return len(wg.sets.V4), len(wg.sets.Tor4) }

	b = seite()
	if !strings.Contains(b, "Modus <strong>normal</strong>") || strings.Contains(b, "Auf Tor-Modus umstellen") || !strings.Contains(b, "im Adminbereich abgewählt") {
		t.Fatalf("Geräteseite bei abgewähltem Tor:\n%s", b)
	}
	// Abgewählt: Umstellen wird abgelehnt, das Gerät bleibt normal.
	wantRedirect(t, c.post("/geraete/"+id, "aktion", "modus", "modus", "tor"), "/geraete/"+id)
	if b = seite(); !strings.Contains(b, "Erst dort wieder wählen") {
		t.Error("Ablehnung ohne Hinweis")
	}
	if n4, t4 := pfad(); n4 != 1 || t4 != 0 {
		t.Fatalf("Pfade nach Ablehnung: normal %d, tor %d", n4, t4)
	}

	// Tor gewählt, Tor-Pfad antwortet nicht: Gerät bleibt gesperrt.
	wg.tor, wg.torFehler = true, errors.New("kein Circuit")
	if !strings.Contains(seite(), "Auf Tor-Modus umstellen") {
		t.Fatal("kein Umstellknopf bei gewähltem Tor")
	}
	wantRedirect(t, c.post("/geraete/"+id, "aktion", "modus", "modus", "tor"), "/geraete/"+id)
	b = seite()
	if !strings.Contains(b, "Umstellung nicht abgeschlossen") || !strings.Contains(b, "Umstellung abschließen") || !strings.Contains(b, "bleibt gesperrt") {
		t.Fatalf("Geräteseite nach Fehlschlag:\n%s", b)
	}
	if n4, t4 := pfad(); n4 != 0 || t4 != 0 {
		t.Fatalf("Gerät nach Fehlschlag nicht gesperrt: normal %d, tor %d", n4, t4)
	}

	// Erneuter Versuch gelingt.
	wg.torFehler = nil
	wantRedirect(t, c.post("/geraete/"+id, "aktion", "modus", "modus", "tor"), "/geraete/"+id)
	if b = seite(); !strings.Contains(b, "Modus <strong>Tor</strong>") || !strings.Contains(b, "nur über Tor") {
		t.Fatalf("Geräteseite nach Umstellung:\n%s", b)
	}
	if n4, t4 := pfad(); n4 != 0 || t4 != 1 {
		t.Fatalf("Pfade im Tor-Modus: normal %d, tor %d", n4, t4)
	}
	if !strings.Contains(c.do("GET", "/", nil).Body.String(), "Tor-Modus") {
		t.Error("Liste ohne Kennzeichnung")
	}

	// Abwahl im Adminbereich: gesperrt, nie normal.
	wg.tor = false
	// Der Broker stößt nach der Abwahl einen Abgleich an.
	if err := wg.d.Abgleichen(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(seite(), "gesperrt: Tor-Modus abgewählt") {
		t.Error("Abwahl nicht angezeigt")
	}
	if n4, t4 := pfad(); n4 != 0 || t4 != 0 {
		t.Fatalf("Tor-Gerät nach Abwahl: normal %d, tor %d", n4, t4)
	}
	// Zurück auf normal geht auch ohne Tor.
	wantRedirect(t, c.post("/geraete/"+id, "aktion", "modus", "modus", "normal"), "/geraete/"+id)
	if n4, t4 := pfad(); n4 != 1 || t4 != 0 {
		t.Fatalf("Pfade nach Rückkehr: normal %d, tor %d", n4, t4)
	}
	if w := c.post("/geraete/"+id, "aktion", "modus", "modus", "direkt"); w.Code != 400 {
		t.Errorf("ungültiger Modus: %d", w.Code)
	}
	if b := c.do("GET", "/dns", nil).Body.String(); !strings.Contains(b, "Tor-Pfad") || !strings.Contains(b, "Tor-Modus abgewählt") {
		t.Error("DNS-Seite ohne Tor-Pfad")
	}
}

// Modus beim Anlegen (SPEC.md 12.1): Auswahl nur bei gewähltem Tor; ein
// Tor-Gerät ist nie im normalen Pfad.
func TestVPNNeuImTorModus(t *testing.T) {
	u, wg := vpnUmgebung(t)
	c := u.client()
	c.einrichten(neuPW)
	if b := c.do("GET", "/geraete/neu", nil).Body.String(); strings.Contains(b, `value="tor"`) || !strings.Contains(b, "im Adminbereich abgewählt") {
		t.Fatalf("Formular bei abgewähltem Tor:\n%s", b)
	}
	if b := c.post("/geraete/neu", "name", "Kind", "ablauf", "", "verfahren", "server", "public_key", "", "antwort", "html", "modus", "tor").Body.String(); !strings.Contains(b, "Erst dort wieder wählen") {
		t.Fatalf("Tor trotz Abwahl angenommen:\n%s", b)
	}
	if len(wg.sets.V4)+len(wg.sets.Tor4) != 0 {
		t.Fatal("abgelehntes Gerät in einem Set")
	}

	wg.tor, wg.torFehler = true, errors.New("kein Circuit")
	if b := c.do("GET", "/geraete/neu", nil).Body.String(); !strings.Contains(b, `value="tor"`) {
		t.Fatal("keine Tor-Auswahl bei gewähltem Tor")
	}
	b := c.post("/geraete/neu", "name", "Kind", "ablauf", "", "verfahren", "server", "public_key", "", "antwort", "html", "modus", "tor").Body.String()
	if !strings.Contains(b, "gesperrt und erreicht nichts") || !strings.Contains(b, "PrivateKey") {
		t.Fatalf("Ergebnis bei ausgefallenem Tor:\n%s", b)
	}
	if len(wg.sets.V4)+len(wg.sets.Tor4) != 0 {
		t.Fatalf("Gerät nicht gesperrt: %v %v", wg.sets.V4, wg.sets.Tor4)
	}
	id := geraeteLink.FindStringSubmatch(b)[1]
	if s := c.do("GET", "/geraete/"+id, nil).Body.String(); !strings.Contains(s, "Umstellung abschließen") || !strings.Contains(s, "Modus <strong>Tor</strong>") {
		t.Fatalf("Geräteseite:\n%s", s)
	}

	wg.torFehler = nil
	b = c.post("/geraete/neu", "name", "Tablet", "ablauf", "", "verfahren", "server", "public_key", "", "antwort", "html", "modus", "tor").Body.String()
	if !strings.Contains(b, "im Tor-Modus angelegt") || len(wg.sets.Tor4) != 1 || len(wg.sets.V4) != 0 {
		t.Fatalf("Tor-Anlage: v4=%v tor4=%v\n%s", wg.sets.V4, wg.sets.Tor4, b)
	}
	if w := c.post("/geraete/neu", "name", "X", "ablauf", "", "verfahren", "server", "public_key", "", "antwort", "html", "modus", "direkt"); !strings.Contains(w.Body.String(), "Bitte einen Modus wählen") {
		t.Fatal("ungültiger Modus angenommen")
	}
}
