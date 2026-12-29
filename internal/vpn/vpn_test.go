package vpn

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
)

// fakeSys bildet Schnittstelle, Sets und Verbindungsverfolgung nach.
type fakeSys struct {
	setsFehler  error
	peers       map[string]PeerZaehler
	v4, v6      []netip.Addr
	frei4       []netip.Addr
	tor4        []netip.Addr
	tor6        []netip.Addr
	lesenFehler error
	getrennt    []netip.Addr
	log         []string
	neu         bool
	// Anbieter-Pfad: Sets, letzter Sollzustand, simulierte Störung je
	// Verbindung, Handshakes je Verbindung und die beim Start gelesenen
	// Regeln.
	anb4, anb6, anbQuellen []netip.Addr
	anbSoll                AnbieterSoll
	anbKaputt              map[int]bool
	anbHandshake           map[int]int64
	anbStart               map[netip.Addr]int
}

func (f *fakeSys) AnbieterAbgleichen(_ context.Context, soll AnbieterSoll) (AnbieterIst, error) {
	f.anbSoll = soll
	f.log = append(f.log, "anbieter")
	ist := AnbieterIst{Verbindungen: map[int]AnbieterVerbIst{}, Regeln: maps.Clone(soll.Regeln), Hilfe: slices.Clone(soll.Hilfe)}
	for nr, vs := range soll.Verbindungen {
		if f.anbKaputt[nr] {
			continue
		}
		ist.Verbindungen[nr] = AnbieterVerbIst{Link: true, PeerPub: vs.V.PeerPub, Peers: 1, Adressen: vs.V.Tunneladressen(),
			Route4: true, Route6: vs.IPv6, Handshake: f.anbHandshake[nr]}
	}
	return ist, nil
}

func (f *fakeSys) AnbieterLesen(context.Context, netip.Prefix) (AnbieterIst, error) {
	return AnbieterIst{Regeln: maps.Clone(f.anbStart)}, nil
}

func (f *fakeSys) SchnittstelleSichern(context.Context, netip.Prefix) (bool, error) {
	return f.neu, nil
}
func (f *fakeSys) Dump(context.Context) ([]byte, error) {
	var b strings.Builder
	b.WriteString("PRIV\tPUB\t51820\toff\n")
	keys := make([]string, 0, len(f.peers))
	for k := range f.peers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		p := f.peers[k]
		ips := strings.Join(p.AllowedIPs, ",")
		if ips == "" {
			ips = "(none)"
		}
		fmt.Fprintf(&b, "%s\t%s\t203.0.113.9:4444\t%s\t%d\t%d\t%d\toff\n", k, cmp.Or(p.psk, "(none)"), ips, p.Handshake, p.RX, p.TX)
	}
	return []byte(b.String()), nil
}
func (f *fakeSys) PeerSetzen(_ context.Context, pub, psk string, ips []netip.Prefix) error {
	s := make([]string, len(ips))
	for i, p := range ips {
		s[i] = p.String()
	}
	p := f.peers[pub]
	p.AllowedIPs, p.psk = s, psk
	f.peers[pub] = p
	f.log = append(f.log, "setzen")
	return nil
}
func (f *fakeSys) PeerEntfernen(_ context.Context, pub string) error {
	delete(f.peers, pub)
	f.log = append(f.log, "entfernen")
	return nil
}
func (f *fakeSys) SetsSetzen(_ context.Context, s Sets) error {
	if f.setsFehler != nil {
		return f.setsFehler
	}
	f.v4, f.v6, f.frei4 = s.V4, s.V6, s.Frei4
	f.tor4, f.tor6 = s.Tor4, s.Tor6
	f.anb4, f.anb6, f.anbQuellen = s.Anb4, s.Anb6, s.AnbQuellen
	f.log = append(f.log, "sets")
	return nil
}
func (f *fakeSys) SetsLesen(context.Context) (Sets, error) {
	return Sets{V4: f.v4, V6: f.v6, Frei4: f.frei4, Tor4: f.tor4, Tor6: f.tor6, Anb4: f.anb4, Anb6: f.anb6}, f.lesenFehler
}
func (f *fakeSys) VerbindungenTrennen(_ context.Context, a []netip.Addr) error {
	f.getrennt = append(f.getrennt, a...)
	f.log = append(f.log, "trennen")
	return nil
}

func testDienst(t *testing.T) (*Dienst, *fakeSys, *time.Time) {
	t.Helper()
	dir := t.TempDir()
	st, err := OeffneStore(filepath.Join(dir, "vpn.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.DB.Close() })
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	st.Now = func() time.Time { return now }
	fs := &fakeSys{peers: map[string]PeerZaehler{}, anbHandshake: map[int]int64{}, anbKaputt: map[int]bool{}}
	d := &Dienst{K: Konfig{Domain: "familie.test", ULA: "fd12:3456:789a::/48"}, S: st, Sys: fs}
	alt := SchluesselP
	t.Cleanup(func() { _ = alt })
	n6, _ := d.K.Netz6()
	d.netz6 = n6
	k, _ := NeuerSchluessel()
	p, _ := Oeffentlich(k)
	d.serverPub = SchluesselText(p)
	d.Logf = t.Logf
	d.Melde, d.Behoben = func(string, string) {}, func(string, string) {}
	d.PlatteKritisch = func() bool { return false }
	return d, fs, &now
}

func neuerPub(t *testing.T) string {
	k, err := NeuerSchluessel()
	if err != nil {
		t.Fatal(err)
	}
	p, _ := Oeffentlich(k)
	return SchluesselText(p)
}

func rufe(t *testing.T, d *Dienst, op string, args any) (lokalrpc.Antwort, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(args)
	req, _ := json.Marshal(lokalrpc.Anfrage{V: 1, Op: op, Args: b})
	a := lokalrpc.Verteile(context.Background(), d.Ops(), "fw-vpn", req)
	var m map[string]any
	json.Unmarshal(a.Daten, &m)
	return a, m
}

func TestNetz6UndAdressen(t *testing.T) {
	k := Konfig{Domain: "x.de", ULA: "fd12:3456:789a::/48"}
	n6, err := k.Netz6()
	if err != nil || n6.String() != "fd12:3456:789a:1::/64" {
		t.Fatal(n6, err)
	}
	if Adresse4(5).String() != "10.218.0.5" || Adresse6(n6, 5).String() != "fd12:3456:789a:1::5" {
		t.Fatal(Adresse4(5), Adresse6(n6, 5))
	}
	if IndexAus(n6, netip.MustParseAddr("10.218.0.7")) != 7 || IndexAus(n6, netip.MustParseAddr("fd12:3456:789a:1::7")) != 7 {
		t.Fatal("Index")
	}
	for _, a := range []string{"10.218.0.1", "10.218.1.7", "fd12:3456:789a:1:1::7", "fd12:3456:789a:2::7", "192.168.0.7"} {
		if IndexAus(n6, netip.MustParseAddr(a)) != 0 {
			t.Fatal("kein Gerät erwartet:", a)
		}
	}
	for _, u := range []string{"fc00::/48", "fd12:3456:789a:1::/48", "fd12::/32", "2001:db8::/48", "kaputt"} {
		if _, err := (Konfig{ULA: u}).Netz6(); err == nil {
			t.Fatal("ULA angenommen:", u)
		}
	}
	u := NeuesULA()
	if _, err := (Konfig{ULA: u}).Netz6(); err != nil || u == NeuesULA() {
		t.Fatal(u, err)
	}
}

func TestSchluessel(t *testing.T) {
	pub := neuerPub(t)
	if _, err := ParseSchluessel(pub); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"", "abc", strings.Repeat("A", 43) + "=", pub[:43] + "A", pub + " ", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		// Punkte kleiner Ordnung (Curve25519)
		"4Ot6fDtBuK4WVuP68Z/EatoJjeucMrH9hmIFFl9JuAA=", "X5yVvKNQjCSx0LFVnIPvWwREXMRYHI6G2CJO3dCfEVc="} {
		if _, err := ParseSchluessel(s); err == nil {
			t.Fatal("Schlüssel angenommen:", s)
		}
	}
	dir := t.TempDir()
	p1, err := ServerSchluessel(filepath.Join(dir, "k"))
	if err != nil {
		t.Fatal(err)
	}
	p2, _ := ServerSchluessel(filepath.Join(dir, "k"))
	if p1 != p2 {
		t.Fatal("Serverschlüssel nicht stabil")
	}
}

func TestNamen(t *testing.T) {
	for _, ok := range []string{"Handy von Oma", "Laptop (Büro)", "Tablet_2", "Ömer's Phone"} {
		if _, err := PruefeName(ok); err != nil {
			t.Fatal(ok, err)
		}
	}
	for _, bad := range []string{"", "   ", "a\nb", "x;rm -rf /", "../etc", strings.Repeat("a", 41), "a\x00", "<script>"} {
		if _, err := PruefeName(bad); err == nil {
			t.Fatal("Name angenommen:", bad)
		}
	}
}

func TestKonfigText(t *testing.T) {
	k := Konfig{Domain: "familie.test", ULA: "fd12:3456:789a::/48"}
	txt, err := KonfigText(k, "SERVERPUB", "", "Handy", 5, time.Date(2026, 12, 3, 23, 30, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"PrivateKey = " + Platzhalter, "Address = 10.218.0.5/32, fd12:3456:789a:1::5/128",
		"DNS = 10.218.0.1, fd12:3456:789a:1::1", "AllowedIPs = 0.0.0.0/0, ::/0", "Endpoint = vpn.familie.test:51820",
		"PublicKey = SERVERPUB", "04.12.2026"} {
		if !strings.Contains(txt, s) {
			t.Fatalf("%q fehlt in\n%s", s, txt)
		}
	}
	if Dateiname("0123456789abcdef") != "wolke-012345.conf" || len(strings.TrimSuffix(Dateiname("0123456789abcdef"), ".conf")) > 15 {
		t.Fatal(Dateiname("0123456789abcdef"))
	}
}

func TestDelta(t *testing.T) {
	cases := []struct {
		vor, jetzt uint64
		abstand    time.Duration
		d          uint64
		u          bool
	}{
		{100, 300, time.Minute, 200, false},
		{300, 100, time.Minute, 100, true},      // Zählerreset
		{100, 300, 10 * time.Minute, 200, true}, // Lücke
		{0, 1 << 60, time.Minute, 0, true},      // unplausibel
		{0, 70_000_000_000, time.Minute, 70_000_000_000, false},
	}
	for _, c := range cases {
		d, u := Delta(c.vor, c.jetzt, c.abstand)
		if d != c.d || u != c.u {
			t.Fatalf("%+v: %d %v", c, d, u)
		}
	}
}

func TestParseDump(t *testing.T) {
	_, p, err := ParseDump([]byte("PRIV\tPUB\t51820\toff\nK1\t(none)\t198.51.100.20:5555\t10.218.0.2/32,fd12::2/128\t1700000000\t10\t20\toff\nK2\t(none)\t(none)\t(none)\t0\t0\t0\toff\n"))
	if err != nil || len(p) != 2 || p["K1"].RX != 10 || p["K1"].TX != 20 || len(p["K1"].AllowedIPs) != 2 || p["K2"].AllowedIPs != nil {
		t.Fatal(p, err)
	}
	for _, bad := range []string{"", "a\tb\n", "PRIV\tPUB\tx\toff\n", "PRIV\tPUB\t1\toff\nK\t1\n", "PRIV\tPUB\t1\toff\nK\t(none)\t(none)\t(none)\tx\t0\t0\toff\n"} {
		if _, _, err := ParseDump([]byte(bad)); err == nil {
			t.Fatal("angenommen:", bad)
		}
	}
}

func TestAnlegenAbgleichWiderruf(t *testing.T) {
	d, fs, now := testDienst(t)
	pub := neuerPub(t)
	a, m := rufe(t, d, "anlegen", map[string]any{"name": "Handy", "public_key": pub, "ablauf": 0})
	if !a.OK {
		t.Fatal(a)
	}
	if !strings.Contains(m["konfig"].(string), "10.218.0.2/32") || m["dateiname"] == "" {
		t.Fatal(m)
	}
	if _, ok := fs.peers[pub]; !ok || len(fs.v4) != 1 || fs.v4[0].String() != "10.218.0.2" || fs.v6[0].String() != "fd12:3456:789a:1::2" {
		t.Fatal(fs.peers, fs.v4, fs.v6)
	}
	// Doppelter Schlüssel, Serverschlüssel, kaputte Eingaben.
	if a, _ := rufe(t, d, "anlegen", map[string]any{"name": "B", "public_key": pub, "ablauf": 0}); a.Code != "VPN_SCHLUESSEL_VERGEBEN" {
		t.Fatal(a)
	}
	if a, _ := rufe(t, d, "anlegen", map[string]any{"name": "B", "public_key": d.serverPub, "ablauf": 0}); a.Code != "VPN_EINGABE" {
		t.Fatal(a)
	}
	if a, _ := rufe(t, d, "anlegen", map[string]any{"name": "B", "public_key": neuerPub(t), "ablauf": now.Unix() - 1}); a.Code != "VPN_EINGABE" {
		t.Fatal(a)
	}
	if a, _ := rufe(t, d, "anlegen", map[string]any{"name": "B", "public_key": neuerPub(t), "ablauf": 0, "extra": 1}); a.Code != lokalrpc.CodeUngueltig {
		t.Fatal(a)
	}
	// Ablauf: Gerät B läuft in 30 Sekunden ab.
	pubB := neuerPub(t)
	a, m = rufe(t, d, "anlegen", map[string]any{"name": "B", "public_key": pubB, "ablauf": now.Unix() + 30})
	if !a.OK {
		t.Fatal(a)
	}
	idB := m["geraet"].(map[string]any)["id"].(string)
	*now = now.Add(31 * time.Second)
	fs.log = nil
	if err := d.Abgleichen(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, ok := fs.peers[pubB]; ok || len(fs.v4) != 1 {
		t.Fatal("abgelaufenes Gerät noch eingetragen")
	}
	if strings.Join(fs.log, ",") != "sets,entfernen,trennen" {
		t.Fatal("Reihenfolge:", fs.log)
	}
	if len(fs.getrennt) != 2 || fs.getrennt[0].String() != "10.218.0.3" && fs.getrennt[1].String() != "10.218.0.3" {
		t.Fatal(fs.getrennt)
	}
	// Verlängern bringt es zurück.
	if a, _ := rufe(t, d, "ablauf", map[string]any{"id": idB, "ablauf": 0}); !a.OK {
		t.Fatal(a)
	}
	if _, ok := fs.peers[pubB]; !ok {
		t.Fatal("verlängertes Gerät fehlt")
	}
	// Widerruf wirkt sofort.
	if a, _ := rufe(t, d, "widerrufen", map[string]any{"id": idB}); !a.OK {
		t.Fatal(a)
	}
	if _, ok := fs.peers[pubB]; ok {
		t.Fatal("widerrufenes Gerät eingetragen")
	}
	if a, _ := rufe(t, d, "ablauf", map[string]any{"id": idB, "ablauf": 0}); a.Code != "VPN_EINGABE" {
		t.Fatal("widerrufenes Gerät verlängert", a)
	}
	// Löschen: Adresse in Quarantäne, neues Gerät bekommt eine andere.
	if a, _ := rufe(t, d, "loeschen", map[string]any{"id": idB}); !a.OK {
		t.Fatal(a)
	}
	_, m = rufe(t, d, "anlegen", map[string]any{"name": "C", "public_key": neuerPub(t), "ablauf": 0})
	if ad := m["geraet"].(map[string]any)["adressen"].([]any)[0]; ad != "10.218.0.4" {
		t.Fatal("Adresse aus Quarantäne vergeben:", ad)
	}
	// DNS-Bereinigung und Ablauf der Quarantäne geben sie wieder frei.
	var entfernt []netip.Addr
	d.DNSZaehlerEntfernen = func(_ context.Context, a []netip.Addr) error { entfernt = append(entfernt, a...); return nil }
	d.dnsBereinigen(context.Background())
	if len(entfernt) != 2 || entfernt[0].String() != "10.218.0.3" {
		t.Fatal(entfernt)
	}
	*now = now.Add(11 * time.Minute)
	_, m = rufe(t, d, "anlegen", map[string]any{"name": "D", "public_key": neuerPub(t), "ablauf": 0})
	if ad := m["geraet"].(map[string]any)["adressen"].([]any)[0]; ad != "10.218.0.3" {
		t.Fatal("freie Adresse nicht wiederverwendet:", ad)
	}
	// Unbekannte ID, fremder Aufrufer.
	if a, _ := rufe(t, d, "widerrufen", map[string]any{"id": "0000000000000000"}); a.Code != "VPN_GERAET_UNBEKANNT" {
		t.Fatal(a)
	}
	req, _ := json.Marshal(lokalrpc.Anfrage{V: 1, Op: "geraete", Args: json.RawMessage(`{}`)})
	if a := lokalrpc.Verteile(context.Background(), d.Ops(), "fw-admin", req); a.Code != lokalrpc.CodeVerboten {
		t.Fatal(a)
	}
}

func TestBudget(t *testing.T) {
	d, _, now := testDienst(t)
	var letzte string
	for i := 0; i < MaxGeraete; i++ {
		a, m := rufe(t, d, "anlegen", map[string]any{"name": fmt.Sprint("G", i), "public_key": neuerPub(t), "ablauf": now.Unix() + 60})
		if !a.OK {
			t.Fatal(i, a)
		}
		letzte = m["geraet"].(map[string]any)["id"].(string)
	}
	if a, _ := rufe(t, d, "anlegen", map[string]any{"name": "zu viel", "public_key": neuerPub(t), "ablauf": 0}); a.Code != "VPN_GERAETE_VOLL" {
		t.Fatal(a)
	}
	*now = now.Add(2 * time.Minute)
	// Alle abgelaufen: ein neues Gerät passt, das Verlängern eines alten
	// danach nur, solange das Budget reicht.
	if a, _ := rufe(t, d, "anlegen", map[string]any{"name": "neu", "public_key": neuerPub(t), "ablauf": 0}); !a.OK {
		t.Fatal(a)
	}
	if a, _ := rufe(t, d, "ablauf", map[string]any{"id": letzte, "ablauf": 0}); !a.OK {
		t.Fatal(a)
	}
}

func TestMessung(t *testing.T) {
	d, fs, now := testDienst(t)
	ctx := context.Background()
	pub := neuerPub(t)
	_, m := rufe(t, d, "anlegen", map[string]any{"name": "Handy", "public_key": pub, "ablauf": 0})
	id := m["geraet"].(map[string]any)["id"].(string)
	setze := func(rx, tx uint64, hs int64) {
		p := fs.peers[pub]
		p.RX, p.TX, p.Handshake = rx, tx, hs
		fs.peers[pub] = p
	}
	setze(1000, 2000, now.Unix()-5)
	if err := d.Messen(ctx); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(time.Minute)
	setze(1500, 2600, now.Unix()-3)
	d.Messen(ctx)
	v, _ := d.S.Verkehr(ctx, id)
	letzte := v[len(v)-1]
	if len(v) != Stunden || letzte.RX != 1500 || letzte.TX != 2600 || letzte.Ungefaehr || !letzte.Messung {
		t.Fatal(letzte)
	}
	g, _ := d.S.Geraet(ctx, id)
	if g.Handshake != now.Unix()-3 {
		t.Fatal(g.Handshake)
	}
	// Neustart der Schnittstelle: Zähler fallen auf null zurück.
	*now = now.Add(time.Hour)
	d.S.NeueSchnittstelle(ctx)
	setze(10, 20, now.Unix())
	d.Messen(ctx)
	v, _ = d.S.Verkehr(ctx, id)
	letzte = v[len(v)-1]
	if letzte.RX != 10 || letzte.TX != 20 || !letzte.Ungefaehr {
		t.Fatal("nach Reset:", letzte)
	}
	if v[len(v)-2].RX != 1500 {
		t.Fatal(v[len(v)-2])
	}
	// Lücke von zehn Minuten.
	*now = now.Add(10 * time.Minute)
	setze(30, 40, now.Unix())
	d.Messen(ctx)
	// Aufbewahrung: nach 336 Stunden ist die erste Stunde weg.
	*now = now.Add(Stunden * time.Hour)
	setze(30, 40, now.Unix())
	d.Messen(ctx)
	var n int
	d.S.DB.QueryRow(`SELECT count(*) FROM traffic_hour WHERE hour_utc < ?`, Stunde(*now)-Stunden+1).Scan(&n)
	if n != 0 {
		t.Fatal("alte Stunden nicht entfernt:", n)
	}
	// Die anonymen Summen aller Geräte bleiben 720 Stunden (28-Tage-Schaubild).
	d.S.DB.QueryRow(`SELECT count(*) FROM traffic_total_hour WHERE hour_utc < ?`, Stunde(*now)-Stunden+1).Scan(&n)
	if n == 0 {
		t.Fatal("Gesamtsummen schon nach 336 Stunden entfernt")
	}
	gesamt, _ := d.S.VerkehrGesamt(ctx)
	if len(gesamt) != StundenGesamt || !gesamt[len(gesamt)-1].Messung {
		t.Fatal(len(gesamt), gesamt[len(gesamt)-1])
	}
	frueh := false
	for _, w := range gesamt[:StundenGesamt-Stunden] {
		frueh = frueh || (w.Messung && w.RX >= 1500)
	}
	if !frueh {
		t.Fatal("Stunden vor 336 Stunden fehlen in den Gesamtsummen")
	}
	*now = now.Add((StundenGesamt - Stunden) * time.Hour)
	setze(30, 40, now.Unix())
	d.Messen(ctx)
	d.S.DB.QueryRow(`SELECT count(*) FROM traffic_total_hour WHERE hour_utc < ?`, Stunde(*now)-StundenGesamt+1).Scan(&n)
	if n != 0 {
		t.Fatal("alte Gesamtsummen nicht entfernt:", n)
	}
	// D4: keine neue Persistenz.
	d.PlatteKritisch = func() bool { return true }
	*now = now.Add(time.Minute)
	setze(1e6, 1e6, now.Unix())
	d.Messen(ctx)
	v, _ = d.S.Verkehr(ctx, id)
	if v[len(v)-1].RX > 1e5 {
		t.Fatal("bei D4 gespeichert")
	}
	// Löschen entfernt die Statistik.
	d.S.Loeschen(ctx, id)
	d.S.DB.QueryRow(`SELECT count(*) FROM traffic_hour`).Scan(&n)
	if n != 0 {
		t.Fatal("Statistik nach Löschen vorhanden")
	}
}

func TestSetsText(t *testing.T) {
	s := SetsText(Sets{V4: []netip.Addr{netip.MustParseAddr("10.218.0.2")}, Frei6: []netip.Addr{netip.MustParseAddr("fd00::2")}})
	want := "flush set inet familienwoelkchen vpn_peer4\nflush set inet familienwoelkchen vpn_peer6\n" +
		"flush set inet familienwoelkchen vpn_torrent_frei4\nflush set inet familienwoelkchen vpn_torrent_frei6\n" +
		"flush set inet familienwoelkchen vpn_tor4\nflush set inet familienwoelkchen vpn_tor6\n" +
		"add element inet familienwoelkchen vpn_peer4 { 10.218.0.2 }\nadd element inet familienwoelkchen vpn_torrent_frei6 { fd00::2 }\n"
	// Vorne steht der atomare Ersatz der Tabelle des Anbieter-Pfads.
	kopf := "add table inet familienwoelkchen-anbieter\ndelete table inet familienwoelkchen-anbieter\ntable inet familienwoelkchen-anbieter {\n"
	if !strings.HasPrefix(s, kopf) || !strings.HasSuffix(s, want) {
		t.Fatalf("%q", s)
	}
	a := SetsText(Sets{V4: []netip.Addr{netip.MustParseAddr("10.218.0.3")}, Anb4: []netip.Addr{netip.MustParseAddr("10.218.0.3")},
		AnbQuellen: []netip.Addr{Hilfe4(1), netip.MustParseAddr("fd12:3456:789a:2::1")}})
	for _, w := range []string{"set anb4 { type ipv4_addr; elements = { 10.218.0.3 }; }", "set anb6 { type ipv6_addr; }",
		"set quelle4 { type ipv4_addr; elements = { 10.218.1.1 }; }", "set quelle6 { type ipv6_addr; elements = { fd12:3456:789a:2::1 }; }",
		`iifname "wg-fw" ip saddr @anb4 oifname != "wg-fw-anb*" reject`, `oifname "wg-fw-anb*" meta nfproto ipv4 ip saddr != @quelle4 reject`,
		`iifname "wg-fw-anb*" ct state != { established, related } drop`} {
		if !strings.Contains(a, w) {
			t.Fatalf("fehlt %q in\n%s", w, a)
		}
	}
	var k Sets
	k.V4, k.Anb4 = []netip.Addr{netip.MustParseAddr("10.218.0.3")}, []netip.Addr{netip.MustParseAddr("10.218.0.3")}
	if k.Klasse(netip.MustParseAddr("10.218.0.3")) != ModusAnbieter {
		t.Fatal("Klasse anbieter erwartet")
	}
	k.V4 = nil
	if k.Klasse(netip.MustParseAddr("10.218.0.3")) != "" {
		t.Fatal("nur in anb4: gesperrt erwartet")
	}
}

func TestParseSetJSON(t *testing.T) {
	leer := `{"nftables": [{"metainfo": {"version": "1.1.3"}}, {"set": {"family": "inet", "name": "vpn_tor4", "table": "familienwoelkchen", "type": "ipv4_addr", "handle": 4}}]}`
	if a, err := ParseSetJSON([]byte(leer)); err != nil || len(a) != 0 {
		t.Fatal(a, err)
	}
	voll := `{"nftables": [{"metainfo": {}}, {"set": {"name": "vpn_peer6", "elem": ["fd12::2", "fd12::3"]}}]}`
	if a, err := ParseSetJSON([]byte(voll)); err != nil || len(a) != 2 || a[1].String() != "fd12::3" {
		t.Fatal(a, err)
	}
	if _, err := ParseSetJSON([]byte(`{"nftables": [{"set": {"elem": [{"prefix": {}}]}}]}`)); err == nil {
		t.Fatal("unerwartetes Element angenommen")
	}
}

// Moduswechsel (SPEC.md 14): sperren, trennen, nachweisen, prüfen, freigeben.
func TestUmschaltenTor(t *testing.T) {
	d, fs, _ := testDienst(t)
	ctx := context.Background()
	gewaehlt, torOK := true, true
	var pruefungen int
	d.TorGewaehlt = func() bool { return gewaehlt }
	d.TorPruefen = func(context.Context) error {
		pruefungen++
		// Beim Prüfen ist das Gerät in keinem Set.
		if len(fs.v4)+len(fs.tor4) != 1 {
			t.Errorf("während der Prüfung: v4=%v tor4=%v", fs.v4, fs.tor4)
		}
		if !torOK {
			return fmt.Errorf("Tor antwortet nicht")
		}
		return nil
	}
	a, _ := d.S.Anlegen(ctx, "Normal", neuerPub(t), 0)
	b, _ := d.S.Anlegen(ctx, "Kind", neuerPub(t), 0)
	if err := d.Abgleichen(ctx); err != nil {
		t.Fatal(err)
	}
	b4 := Adresse4(b.Index)
	if len(fs.v4) != 2 || len(fs.tor4) != 0 {
		t.Fatalf("v4=%v tor4=%v", fs.v4, fs.tor4)
	}
	fs.getrennt, fs.log = nil, nil
	g, err := d.Umschalten(ctx, b.ID, ModusTor)
	if err != nil || g.Modus != ModusTor {
		t.Fatal(g, err)
	}
	if len(fs.tor4) != 1 || fs.tor4[0] != b4 || len(fs.v4) != 1 || fs.v4[0] != Adresse4(a.Index) {
		t.Fatalf("nach Umschalten v4=%v tor4=%v", fs.v4, fs.tor4)
	}
	if pruefungen != 1 || !enthaelt(fs.getrennt, b4) || enthaelt(fs.getrennt, Adresse4(a.Index)) {
		t.Fatalf("Prüfungen %d, getrennt %v", pruefungen, fs.getrennt)
	}
	if d.S.UmschaltungOffen(ctx, b.ID) {
		t.Fatal("Umschaltung bleibt offen")
	}

	// Fehlgeschlagene Prüfung: Das Gerät bleibt gesperrt, auch über weitere Abgleiche.
	if _, err := d.Umschalten(ctx, b.ID, ModusNormal); err != nil {
		t.Fatal(err)
	}
	torOK = false
	if _, err := d.Umschalten(ctx, b.ID, ModusTor); !errors.Is(err, ErrUmschaltung) {
		t.Fatal(err)
	}
	d.Abgleichen(ctx)
	if enthaelt(fs.v4, b4) || enthaelt(fs.tor4, b4) || !d.S.UmschaltungOffen(ctx, b.ID) {
		t.Fatalf("nach Fehler v4=%v tor4=%v", fs.v4, fs.tor4)
	}
	if v := d.ansicht(mustGeraet(t, d, b.ID), nil, nil); !v.UmschaltungOffen {
		t.Fatal("Ansicht zeigt die offene Umschaltung nicht")
	}
	torOK = true
	if _, err := d.Umschalten(ctx, b.ID, ModusTor); err != nil {
		t.Fatal(err)
	}
	if !enthaelt(fs.tor4, b4) {
		t.Fatal("erneuter Versuch gibt nicht frei")
	}

	// Abgewählter Tor-Modus: Tor-Gerät gesperrt, nie normal; Umstellen auf tor abgelehnt.
	gewaehlt = false
	fs.getrennt = nil
	d.Abgleichen(ctx)
	if enthaelt(fs.v4, b4) || enthaelt(fs.tor4, b4) || !enthaelt(fs.getrennt, b4) {
		t.Fatalf("abgewählt: v4=%v tor4=%v getrennt=%v", fs.v4, fs.tor4, fs.getrennt)
	}
	if !d.ansicht(mustGeraet(t, d, b.ID), nil, nil).TorGesperrt {
		t.Fatal("Ansicht zeigt die Sperre nicht")
	}
	if _, err := d.Umschalten(ctx, a.ID, ModusTor); !errors.Is(err, ErrTorAbgewaehlt) {
		t.Fatal(err)
	}
	// Ein erneuter Abgleich trennt nichts mehr (keine Wiederholung bei jedem Takt).
	fs.getrennt = nil
	d.Abgleichen(ctx)
	if len(fs.getrennt) != 0 {
		t.Fatal(fs.getrennt)
	}
	gewaehlt = true
	d.Abgleichen(ctx)
	if !enthaelt(fs.tor4, b4) {
		t.Fatal("Wiederwahl gibt nicht frei")
	}

	// Rücklesen widerspricht der Sperre: Umschaltung bricht ab, Gerät bleibt gesperrt.
	fs.lesenFehler = fmt.Errorf("nft nicht lesbar")
	if _, err := d.Umschalten(ctx, b.ID, ModusNormal); !errors.Is(err, ErrUmschaltung) {
		t.Fatal(err)
	}
	if enthaelt(fs.v4, b4) || enthaelt(fs.tor4, b4) {
		t.Fatal("trotz Fehler freigegeben")
	}
}

// Ein Regelreload leert die Sets im Kernel; der Abgleich füllt sie wieder,
// ohne die Verbindungen normaler Geräte zu trennen.
func TestAbgleichNachReload(t *testing.T) {
	d, fs, _ := testDienst(t)
	ctx := context.Background()
	d.TorGewaehlt = func() bool { return true }
	a, _ := d.S.Anlegen(ctx, "A", neuerPub(t), 0)
	d.Abgleichen(ctx)
	// Befund F-10: Ohne Änderung schreibt der Abgleich nicht.
	fs.log = nil
	d.Abgleichen(ctx)
	if slices.Contains(fs.log, "sets") {
		t.Fatal("ohne Änderung geschrieben", fs.log)
	}
	// Neuladen der Firewall leert die Sets: die Minutenprüfung schreibt neu,
	// ohne Verbindungen zu trennen.
	fs.v4, fs.v6, fs.getrennt = nil, nil, nil
	if neu, err := d.SetsPruefen(ctx); !neu || err != nil {
		t.Fatal(neu, err)
	}
	if !enthaelt(fs.v4, Adresse4(a.Index)) || len(fs.getrennt) != 0 {
		t.Fatal(fs.v4, fs.getrennt)
	}
	if neu, _ := d.SetsPruefen(ctx); neu {
		t.Fatal("ohne Abweichung neu geschrieben")
	}
	// sets.erneuern (Installer nach nft -f): der nächste Abgleich schreibt.
	fs.v4, fs.v6 = nil, nil
	if r, _ := rufe(t, d, "sets.erneuern", nil); r.OK {
		t.Fatal("fw-vpn darf sets.erneuern")
	}
	if a := lokalrpc.Verteile(ctx, d.Ops(), "root", []byte(`{"v":1,"op":"sets.erneuern","args":null}`)); !a.OK {
		t.Fatal(a)
	}
	d.Abgleichen(ctx)
	if !enthaelt(fs.v4, Adresse4(a.Index)) || len(fs.getrennt) != 0 {
		t.Fatal(fs.v4, fs.getrennt)
	}
	// Ein Lesefehler gilt als Abweichung.
	fs.lesenFehler = errors.New("nft")
	if neu, _ := d.SetsPruefen(ctx); !neu {
		t.Fatal("Lesefehler übergangen")
	}
}

func enthaelt(l []netip.Addr, a netip.Addr) bool {
	for _, x := range l {
		if x == a {
			return true
		}
	}
	return false
}

func mustGeraet(t *testing.T, d *Dienst, id string) Geraet {
	g, err := d.S.Geraet(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// Modus beim Anlegen (SPEC.md 12.1, 14): Ein Tor-Gerät steht vor dem
// Nachweis des Tor-Pfads in keinem Set und nie im normalen Set.
func TestAnlegenImTorModus(t *testing.T) {
	d, fs, _ := testDienst(t)
	ctx := context.Background()
	gewaehlt, torOK := false, false
	freigegeben := 0
	d.TorGewaehlt = func() bool { return gewaehlt }
	d.TorPruefen = func(context.Context) error {
		// Das neue Gerät steht in keinem Set, kein Gerät im normalen.
		if len(fs.v4)+len(fs.v6) != 0 || len(fs.tor4) != freigegeben || len(fs.tor6) != freigegeben {
			t.Errorf("während der Prüfung: v4=%v tor4=%v", fs.v4, fs.tor4)
		}
		if !torOK {
			return fmt.Errorf("Tor antwortet nicht")
		}
		return nil
	}
	if a, _ := rufe(t, d, "anlegen", map[string]any{"name": "A", "public_key": neuerPub(t), "ablauf": 0, "modus": "tor"}); a.Code != "VPN_TOR_ABGEWAEHLT" {
		t.Fatal("abgewählt angenommen:", a)
	}
	if a, _ := rufe(t, d, "anlegen", map[string]any{"name": "A", "public_key": neuerPub(t), "ablauf": 0, "modus": "direkt"}); a.Code != "VPN_EINGABE" {
		t.Fatal("ungültiger Modus angenommen:", a)
	}
	if g, _ := d.S.Geraete(ctx); len(g) != 0 {
		t.Fatal("abgelehnte Anlage gespeichert:", g)
	}

	// Tor gewählt, Pfad antwortet nicht: angelegt, aber gesperrt.
	gewaehlt = true
	a, m := rufe(t, d, "anlegen", map[string]any{"name": "Kind", "public_key": neuerPub(t), "ablauf": 0, "modus": "tor"})
	if !a.OK || m["tor_offen"] != true || m["konfig"] == "" {
		t.Fatal(a, m)
	}
	gs, _ := d.S.Geraete(ctx)
	if len(gs) != 1 || gs[0].Modus != ModusTor || !d.S.UmschaltungOffen(ctx, gs[0].ID) {
		t.Fatal(gs)
	}
	d.Abgleichen(ctx)
	if len(fs.v4)+len(fs.tor4)+len(fs.v6)+len(fs.tor6) != 0 {
		t.Fatalf("gesperrtes Tor-Gerät in einem Set: v4=%v tor4=%v", fs.v4, fs.tor4)
	}
	torOK = true
	if _, err := d.Umschalten(ctx, gs[0].ID, ModusTor); err != nil {
		t.Fatal(err)
	}
	if len(fs.tor4) != 1 || len(fs.v4) != 0 {
		t.Fatalf("nach Abschluss v4=%v tor4=%v", fs.v4, fs.tor4)
	}
	freigegeben = 1

	// Pfad antwortet: sofort im Tor-Pfad, nie im normalen.
	a, m = rufe(t, d, "anlegen", map[string]any{"name": "Tablet", "public_key": neuerPub(t), "ablauf": 0, "modus": "tor"})
	if !a.OK || m["tor_offen"] != false {
		t.Fatal(a, m)
	}
	if len(fs.tor4) != 2 || len(fs.tor6) != 2 || len(fs.v4) != 0 || len(fs.v6) != 0 {
		t.Fatalf("v4=%v tor4=%v", fs.v4, fs.tor4)
	}
	// Ohne Angabe bleibt der Modus normal.
	if a, _ := rufe(t, d, "anlegen", map[string]any{"name": "Normal", "public_key": neuerPub(t), "ablauf": 0}); !a.OK || len(fs.v4) != 1 {
		t.Fatal(a, fs.v4)
	}
}

// Audit v2.3, M-14: Scheitert das Schreiben der Firewall-Sets, verliert ein
// widerrufenes Gerät trotzdem sofort den Tunnel; unveränderte bleiben.
func TestWiderrufBeiSetsFehler(t *testing.T) {
	ctx := context.Background()
	d, fs, _ := testDienst(t)
	var ids, pubs []string
	for _, n := range []string{"eins", "zwei"} {
		g, err := d.S.Anlegen(ctx, n, neuerPub(t), 0)
		if err != nil {
			t.Fatal(err)
		}
		ids, pubs = append(ids, g.ID), append(pubs, g.PublicKey)
	}
	if err := d.Abgleichen(ctx); err != nil || len(fs.peers) != 2 {
		t.Fatal(err, fs.peers)
	}
	if _, err := d.S.Widerrufen(ctx, ids[0]); err != nil {
		t.Fatal(err)
	}
	fs.setsFehler, fs.getrennt = errors.New("nft belegt"), nil
	if err := d.Abgleichen(ctx); err == nil {
		t.Fatal("Fehler verschwiegen")
	}
	if _, da := fs.peers[pubs[0]]; da || len(fs.getrennt) == 0 {
		t.Fatalf("widerrufenes Gerät noch verbunden: %v", fs.peers)
	}
	if _, da := fs.peers[pubs[1]]; !da {
		t.Fatal("unverändertes Gerät getrennt")
	}
	// Nach einem Neustart ist der alte Stand unbekannt: alle sperren, beim
	// nächsten gelungenen Abgleich wieder eintragen.
	d.klassen, d.setsText = nil, ""
	d.Abgleichen(ctx)
	if len(fs.peers) != 0 {
		t.Fatalf("ungeprüfter Stand: %v", fs.peers)
	}
	fs.setsFehler = nil
	if err := d.Abgleichen(ctx); err != nil || len(fs.peers) != 1 {
		t.Fatal(err, fs.peers)
	}
}

// Neue Geräte erhalten einen eigenen Zusatzschlüssel; Geräte aus der Zeit vor
// v2.10 laufen ohne weiter, und nichts gibt den Schlüssel später preis.
func TestZusatzschluessel(t *testing.T) {
	d, fs, _ := testDienst(t)
	ctx := context.Background()
	anlegen := func(name string) Geraet {
		r, m := rufe(t, d, "anlegen", map[string]any{"name": name, "public_key": neuerPub(t), "ablauf": 0})
		if !r.OK {
			t.Fatal(r)
		}
		g, err := d.S.Geraet(ctx, m["geraet"].(map[string]any)["id"].(string))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(m["konfig"].(string), "PresharedKey = "+g.psk) {
			t.Error("Zusatzschlüssel fehlt beim Einrichten")
		}
		return g
	}
	a, b := anlegen("Neu"), anlegen("Alt")
	if !a.Quantenschutz || len(a.psk) != 44 || a.psk == b.psk {
		t.Fatalf("Zusatzschlüssel fehlt oder ist gleich")
	}
	if fs.peers[a.PublicKey].psk != a.psk {
		t.Error("Kernel ohne Zusatzschlüssel")
	}
	// Stand vor v2.10: kein Eintrag. Der Abgleich nimmt ihn aus dem Kernel.
	if _, err := d.S.DB.ExecContext(ctx, `DELETE FROM setting WHERE key = ?`, pskSchluessel(b.ID)); err != nil {
		t.Fatal(err)
	}
	if err := d.Abgleichen(ctx); err != nil {
		t.Fatal(err)
	}
	if fs.peers[b.PublicKey].psk != "" || fs.peers[a.PublicKey].psk != a.psk {
		t.Error("Abgleich des Zusatzschlüssels")
	}
	neu, _ := d.konfig(a, true)
	spaeter, _ := d.konfig(a, false)
	if !strings.Contains(neu["konfig"], "\nPresharedKey = "+a.psk+"\n") || strings.Contains(spaeter["konfig"], a.psk) {
		t.Error("Konfiguration beim Einrichten oder später falsch")
	}
	if j, _ := json.Marshal(GeraetAnsicht{Geraet: a}); strings.Contains(string(j), a.psk) || !strings.Contains(string(j), `"quantenschutz":true`) {
		t.Errorf("%s", j)
	}
	if _, err := d.S.Loeschen(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if d.S.DB.QueryRowContext(ctx, `SELECT count(*) FROM setting WHERE key LIKE 'psk.%'`).Scan(&n); n != 0 {
		t.Error("Zusatzschlüssel nach dem Löschen übrig")
	}
}
