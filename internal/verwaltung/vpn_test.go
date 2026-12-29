package verwaltung

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"maps"
	"net/http"
	"net/http/httptest"

	"net/netip"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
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
	dns       *dnsfilter.Speicher
	// Anbieter-Pfad: Ergebnis der Prüfung über den Anbieter.
	anbFehler error
	// hs ist der letzte Handshake je öffentlichem Schlüssel (Unix).
	hs map[string]int64
}

func (f *fakeWG) AnbieterAbgleichen(_ context.Context, soll vpn.AnbieterSoll) (vpn.AnbieterIst, error) {
	ist := vpn.AnbieterIst{Verbindungen: map[int]vpn.AnbieterVerbIst{}, Regeln: maps.Clone(soll.Regeln), Hilfe: slices.Clone(soll.Hilfe)}
	for nr, v := range soll.Verbindungen {
		ist.Verbindungen[nr] = vpn.AnbieterVerbIst{Link: true, PeerPub: v.V.PeerPub, Peers: 1, Adressen: v.V.Tunneladressen(),
			Route4: true, Route6: v.IPv6, Handshake: f.st.Now().Unix()}
	}
	return ist, nil
}

func (f *fakeWG) AnbieterLesen(context.Context, netip.Prefix) (vpn.AnbieterIst, error) {
	return vpn.AnbieterIst{}, nil
}

func (f *fakeWG) SchnittstelleSichern(context.Context, netip.Prefix) (bool, error) { return false, nil }
func (f *fakeWG) Dump(context.Context) ([]byte, error) {
	s := "privkey\tpubkey\t51820\toff\n"
	for p := range f.peers {
		s += fmt.Sprintf("%s\t(none)\t(none)\t10.218.0.2/32\t%d\t0\t0\toff\n", p, f.hs[p])
	}
	return []byte(s), nil
}
func (f *fakeWG) PeerSetzen(_ context.Context, pub, _ string, _ []netip.Prefix) error {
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
	vd.AnbieterPruefen = func(context.Context, int) error { return wg.anbFehler }
	vd.Nachschlagen = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("192.0.2.5")}, nil
	}
	var dnsOps map[string]lokalrpc.Op
	vd.DNSAnbieter = func(ctx context.Context, a vpn.AnbieterDNS) error {
		if dnsOps == nil {
			return errors.New("DNS-Filter noch nicht gestartet")
		}
		raw, _ := json.Marshal(a)
		_, err := dnsOps["anbieter.setzen"].Run(ctx, "fw-wg", raw)
		return err
	}
	if err := vd.Vorbereiten(context.Background()); err != nil {
		t.Fatal(err)
	}
	sp, err := dnsfilter.OeffneSpeicher(filepath.Join(dir, "dns.db"), true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sp.DB.Close() })
	wg.dns = sp
	// Kein Netz im Test: jeder Listenabruf scheitert.
	ab := &dnsfilter.Abrufer{Client: &http.Client{Transport: keinNetz{}}}
	dd := &dnsfilter.Dienst{K: dnsfilter.Konfig{ULA: "fd12:3456:789a::/48"}, Sp: sp, Abrufer: ab, ListenDir: dir, Logf: func(string, ...any) {},
		AnbieterDatei: filepath.Join(dir, "anbieter.json")}
	if err := dd.Vorbereiten(context.Background()); err != nil {
		t.Fatal(err)
	}
	dnsOps = dd.Ops()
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
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/geraete/"+id)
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
	for _, want := range []string{"noch keine Daten", "dns.adguard-dns.com", "Block List Project: Torrent", "Freigaben", "Erwachseneninhalte",
		"Wirkung der Listen", "Einträge nur in dieser Liste", "davon allein"} {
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
	if b := c.do("GET", "/anleitungen", nil).Body.String(); !strings.Contains(b, "Ab Android 7.0") || !strings.Contains(b, "geprüft am") || !strings.Contains(b, "Stand der Angaben: 07.12.2026") || !strings.Contains(b, "Add New Key") {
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
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/")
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

// VPN-Ausgangs-Mixer (SPEC.md 12.5): Hinterlegen ohne, Ersetzen
// und Entfernen nur mit frischer Bestätigung; Schlüssel nie in einer Seite.
func TestVPNAnbieter(t *testing.T) {
	u, wg := vpnUmgebung(t)
	c := u.client()
	seed, _ := c.einrichten(neuPW)
	u.uhr.add(6 * time.Minute)
	priv := "eM7eC1d1R4lBFZ0Ys9fHMxIcYbIYG2SDGPV3IdNz+Hc="
	konfig := "[Interface]\nPrivateKey = " + priv + "\nAddress = 10.66.1.2/32\nDNS = 10.64.0.1\n\n[Peer]\nPublicKey = 7bYbI4e0GQOVg8T1pOH9fZZbZ1kKYk6Qj0p3n0B6uFI=\nAllowedIPs = 0.0.0.0/0, ::/0\nEndpoint = vpn.example.net:51820\n"

	b := c.do("GET", "/mixer", nil).Body.String()
	if !strings.Contains(b, "Verbindung hinterlegen") || !strings.Contains(b, "/anleitungen#mixer") || !strings.Contains(b, "<h1>VPN-Ausgangs-Mixer</h1>") {
		t.Fatalf("Mixer-Seite ohne Formular:\n%s", b)
	}
	// Die frühere Adresse leitet mit erhaltener Methode weiter.
	for _, m := range []string{"GET", "POST"} {
		var r *httptest.ResponseRecorder
		if m == "GET" {
			r = c.do("GET", "/anbieter", nil)
		} else {
			r = c.post("/anbieter", "aktion", "benennen", "nr", "1", "name", "x")
		}
		if r.Code != http.StatusPermanentRedirect || r.Header().Get("Location") != "/mixer" {
			t.Errorf("%s /anbieter: %d %q", m, r.Code, r.Header().Get("Location"))
		}
	}
	if b = c.do("GET", "/geraete/neu", nil).Body.String(); strings.Contains(b, `value="anbieter"`) {
		t.Fatal("Modus anbieter ohne Verbindung angeboten")
	}
	// Ungültig: Erklärung, der Text kommt nicht zurück ins Formular.
	b = c.post("/mixer", "aktion", "speichern", "konfig", konfig+"PostUp = reboot\n").Body.String()
	if !strings.Contains(b, "Befehle aus der Konfiguration") || strings.Contains(b, priv) {
		t.Fatalf("Ablehnung:\n%s", b)
	}
	wantRedirect(t, c.post("/mixer", "aktion", "speichern", "konfig", konfig), "/mixer")
	b = c.do("GET", "/mixer", nil).Body.String()
	for _, w := range []string{"vpn.example.net:51820", "10.66.1.2", "10.64.0.1", "verbunden", "<h2>Verbindung 1</h2>", "Mit Passwort und Code bestätigen", "bis zu 20 Ausgangsverbindungen"} {
		if !strings.Contains(b, w) && !(w == "verbunden" && strings.Contains(b, "noch kein Handshake")) {
			t.Errorf("Mixer-Seite ohne %q", w)
		}
	}
	if strings.Contains(b, priv) {
		t.Fatal("privater Schlüssel in der Seite")
	}
	// Gerät anlegen und umstellen.
	b = c.post("/geraete/neu", "name", "Tablet", "ablauf", "", "verfahren", "server", "public_key", "", "antwort", "html", "modus", "anbieter").Body.String()
	if !strings.Contains(b, "über den Ausgangs-Mixer“ angelegt") {
		t.Fatalf("Anlage im Anbieter-Modus:\n%s", b)
	}
	id := geraeteLink.FindStringSubmatch(b)[1]
	if len(wg.sets.Anb4) != 1 || len(wg.sets.V4) != 1 {
		t.Fatalf("Sets: %+v", wg.sets)
	}
	if b = c.do("GET", "/geraete/"+id, nil).Body.String(); !strings.Contains(b, "Modus <strong>über den Ausgangs-Mixer</strong>") || !strings.Contains(b, "Auf normal umstellen") ||
		!strings.Contains(b, "Verbindung 1</a> (<code>vpn.example.net:51820</code>)") {
		t.Fatalf("Geräteseite:\n%s", b)
	}
	wantRedirect(t, c.post("/geraete/"+id, "aktion", "modus", "modus", "normal"), "/geraete/"+id)
	if len(wg.sets.Anb4) != 0 || len(wg.sets.V4) != 1 {
		t.Fatalf("nach normal: %+v", wg.sets)
	}
	// Prüfung über den Anbieter scheitert: gesperrt, Hinweis.
	wg.anbFehler = errors.New("keine Antwort")
	wantRedirect(t, c.post("/geraete/"+id, "aktion", "modus", "modus", "anbieter"), "/geraete/"+id)
	if b = c.do("GET", "/geraete/"+id, nil).Body.String(); !strings.Contains(b, "ließ sich nicht nachweisen") || !strings.Contains(b, "Umstellung abschließen") {
		t.Fatalf("gescheiterte Umstellung:\n%s", b)
	}
	if len(wg.sets.V4) != 0 {
		t.Fatal("Gerät nach gescheiterter Prüfung nicht gesperrt")
	}
	wg.anbFehler = nil
	wantRedirect(t, c.post("/geraete/"+id, "aktion", "modus", "modus", "anbieter"), "/geraete/"+id)
	if len(wg.sets.Anb4) != 1 {
		t.Fatal("Freigabe nach Abschluss fehlt")
	}
	// Weitere Verbindungen, Ersetzen und Entfernen nur mit frischer
	// Bestätigung.
	konfig2 := strings.Replace(konfig, "vpn.example.net", "vpn2.example.net", 1)
	wantRedirect(t, c.post("/mixer", "aktion", "speichern", "konfig", konfig2), "/bestaetigen")
	wantRedirect(t, c.post("/mixer", "aktion", "entfernen", "nr", "1", "verstanden", "ja"), "/bestaetigen")
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/mixer")
	wantRedirect(t, c.post("/mixer", "aktion", "speichern", "konfig", konfig2, "name", "Mullvad Frankfurt"), "/mixer")
	b = c.do("GET", "/mixer", nil).Body.String()
	for _, w := range []string{"<h2>Verbindung 2 · Mullvad Frankfurt</h2>", "vpn2.example.net:51820", "Weitere Verbindung hinterlegen", "Verbindung 2 ersetzen", "wechseln auf eine der übrigen",
		"Mittlere Geschwindigkeit der letzten 7 Tage</th><td>noch keine Messung", "Ab 5 funktionierenden Verbindungen", "Gerade sind es weniger", `value="Mullvad Frankfurt"`} {
		if !strings.Contains(b, w) {
			t.Errorf("Mixer-Seite ohne %q", w)
		}
	}
	// Umbenennen (SPEC.md 12.5); ungültige Namen lehnt der Adapter ab.
	wantRedirect(t, c.post("/mixer", "aktion", "benennen", "nr", "1", "name", "IVPN Berlin"), "/mixer")
	if b = c.do("GET", "/mixer", nil).Body.String(); !strings.Contains(b, "<h2>Verbindung 1 · IVPN Berlin</h2>") || !strings.Contains(b, "Name von Verbindung 1 ist gespeichert") {
		t.Fatalf("Umbenennen:\n%s", b)
	}
	wantRedirect(t, c.post("/mixer", "aktion", "benennen", "nr", "1", "name", "<x>"), "/mixer")
	if b = c.do("GET", "/mixer", nil).Body.String(); !strings.Contains(b, "nur Buchstaben") || !strings.Contains(b, "IVPN Berlin") {
		t.Fatalf("ungültiger Name:\n%s", b)
	}
	if r := c.post("/mixer", "aktion", "entfernen", "nr", "21", "verstanden", "ja"); r.Code != http.StatusBadRequest {
		t.Fatalf("Nummer 21: %d", r.Code)
	}
	wantRedirect(t, c.post("/mixer", "aktion", "entfernen", "nr", "1"), "/mixer")
	if len(wg.sets.Anb4) != 1 {
		t.Fatal("ohne Häkchen entfernt")
	}
	// Entfernen einer von zwei: Das Gerät nutzt die übrige.
	wantRedirect(t, c.post("/mixer", "aktion", "entfernen", "nr", "1", "verstanden", "ja"), "/mixer")
	if len(wg.sets.Anb4) != 1 {
		t.Fatalf("Gerät nach Entfernen einer von zwei Verbindungen gesperrt: %+v", wg.sets)
	}
	if b = c.do("GET", "/geraete/"+id, nil).Body.String(); !strings.Contains(b, "Verbindung 2 · Mullvad Frankfurt</a>") {
		t.Fatalf("Geräteseite nach Entfernen:\n%s", b)
	}
	wantRedirect(t, c.post("/mixer", "aktion", "entfernen", "nr", "2", "verstanden", "ja"), "/mixer")
	if len(wg.sets.V4) != 0 || len(wg.sets.Anb4) != 0 {
		t.Fatalf("Anbieter-Gerät nach Entfernen nicht gesperrt: %+v", wg.sets)
	}
	if b = c.do("GET", "/", nil).Body.String(); !strings.Contains(b, "über den Ausgangs-Mixer") || !strings.Contains(b, "nicht nachgewiesen") {
		t.Fatalf("Übersicht:\n%s", b)
	}
}

// DNS-Filter (SPEC.md 13.3): Schaubilder für alle Geräte, Geräte absteigend
// nach Sperrquote der 14 Tage.
func TestVPNDNSSchaubilderUndReihenfolge(t *testing.T) {
	u, wg := vpnUmgebung(t)
	c := u.client()
	c.einrichten(neuPW)
	u.uhr.add(6 * time.Minute)
	for _, n := range []string{"Anton", "Berta", "Cäsar"} {
		c.post("/geraete/neu", "name", n, "ablauf", "", "verfahren", "server", "public_key", "", "antwort", "html")
	}
	var geraete []vpn.GeraetAnsicht
	if err := u.s.cfg.Lokal(context.Background(), vpn.Socket, "geraete", nil, &geraete); err != nil || len(geraete) != 3 {
		t.Fatal(err, geraete)
	}
	h := wg.dns.Now().Unix() / 3600
	// Anton 10 %, Berta 50 % (über vier Tage verteilt), Cäsar 30 %.
	quoten := map[string][][2]int64{"Anton": {{100, 10}}, "Berta": {{10, 5}, {10, 5}, {10, 5}, {10, 5}}, "Cäsar": {{10, 3}}}
	for _, g := range geraete {
		for i, q := range quoten[g.Name] {
			if _, err := wg.dns.DB.Exec(`INSERT INTO dns_bucket (addr, hour_utc, eingang, gesperrt, cache, weitergeleitet, fehler) VALUES (?, ?, ?, ?, 0, 0, 0)`,
				g.Adressen[0], h-int64(i)*24, q[0], q[1]); err != nil {
				t.Fatal(err)
			}
		}
	}
	b := c.do("GET", "/dns", nil).Body.String()
	a, be, ca := strings.Index(b, "<td>Anton</td>"), strings.Index(b, "<td>Berta</td>"), strings.Index(b, "<td>Cäsar</td>")
	if a < 0 || be < 0 || ca < 0 || !(be < ca && ca < a) {
		t.Errorf("Reihenfolge Berta, Cäsar, Anton erwartet: %d %d %d", be, ca, a)
	}
	for _, want := range []string{"Anfragen je Stunde, letzte 48 Stunden", "Anfragen je Tag, letzte 14 Tage", "Sperrquote und Cachequote je Tag",
		`<g class="gesamt">`, "Sperrquote, ", "heute bis jetzt", ">100 %</text>"} {
		if !strings.Contains(b, want) {
			t.Errorf("DNS-Seite ohne %q", want)
		}
	}
	if strings.Contains(b, "style=") {
		t.Error("Inline-Stil auf der DNS-Seite")
	}
}

// Geräteliste: zuletzt verbundene zuerst, nie verbundene am Ende, dazu die
// Verbindungszeit je Tag und die Karte zum ausgehenden Verkehr (SPEC.md 12.3).
func TestVPNGeraetelisteUndVerkehr(t *testing.T) {
	u, wg := vpnUmgebung(t)
	c := u.client()
	c.einrichten(neuPW)
	ctx := context.Background()
	for _, n := range []string{"Zebra", "anton", "Berta", "Cäsar"} {
		c.post("/geraete/neu", "name", n, "ablauf", "", "verfahren", "server", "public_key", "", "antwort", "html")
	}
	gs, err := wg.st.Geraete(ctx)
	if err != nil || len(gs) != 4 {
		t.Fatal(gs, err)
	}
	wg.hs = map[string]int64{}
	jetzt := u.uhr.now().Unix()
	for _, g := range gs {
		switch g.Name {
		case "Berta":
			wg.hs[g.PublicKey] = jetzt - 30
		case "Zebra":
			wg.hs[g.PublicKey] = jetzt - 3600
		}
	}
	stand := uint64(0)
	wg.d.Ausgang = func(context.Context) (string, uint64, error) { return "boot", stand, nil }
	for i := 0; i < 2; i++ {
		if err := wg.d.Messen(ctx); err != nil {
			t.Fatal(err)
		}
		stand += 3_000_000_000
		u.uhr.add(time.Minute)
	}
	b := c.do("GET", "/", nil).Body.String()
	reihe := []int{strings.Index(b, ">Berta<"), strings.Index(b, ">Zebra<"), strings.Index(b, ">anton<"), strings.Index(b, ">Cäsar<")}
	if !slices.IsSorted(reihe) || reihe[0] < 0 {
		t.Errorf("Reihenfolge %v", reihe)
	}
	for _, want := range []string{"Ø verbunden je Tag (14 Tage)", "24,0 h", "0,0 h", "gemessen seit", "Ausgehender Verkehr des Servers", "3,00 GB", "ab dem 5. des Monats", `value="10"`, "Hetzner"} {
		if !strings.Contains(b, want) {
			t.Errorf("Startseite ohne %q", want)
		}
	}
	wantRedirect(t, c.post("/verkehr", "schwelle", "2,5"), "/#verkehr")
	if b := c.do("GET", "/", nil).Body.String(); !strings.Contains(b, `value="2,5"`) || !strings.Contains(b, "Warnschwelle ist jetzt 2,5 TB") {
		t.Error("Schwelle nicht gespeichert")
	}
	for _, falsch := range []string{"0", "2,55", "abc", "10001"} {
		wantRedirect(t, c.post("/verkehr", "schwelle", falsch), "/#verkehr")
		if b := c.do("GET", "/", nil).Body.String(); !strings.Contains(b, "zwischen 0,1 und 1.000 TB") {
			t.Errorf("Schwelle %q ohne Meldung", falsch)
		}
	}
}

func TestZehntelLesen(t *testing.T) {
	for in, want := range map[string]int{"10": 100, "2,5": 25, "0.1": 1, " 7 TB": 70, "1000": 10000} {
		if z, ok := zehntelLesen(in); !ok || z != want {
			t.Errorf("%q: %d %v", in, z, ok)
		}
	}
	for _, in := range []string{"", "0", "0,0", "1,25", "-1", "1e3", "10000", ",5"} {
		if _, ok := zehntelLesen(in); ok {
			t.Errorf("%q angenommen", in)
		}
	}
}
