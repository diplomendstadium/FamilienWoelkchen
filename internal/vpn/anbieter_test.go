package vpn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
)

// Beispielkonfigurationen im Aufbau der Anbieter (Dokumentationsadressen
// und erfundene Schlüssel).
func mullvadText(t *testing.T) string {
	return fmt.Sprintf(`[Interface]
# Device: Testgerät
PrivateKey = %s
Address = 10.66.12.34/32,fc00:bbbb:bbbb:bb01::3:5a1f/128
DNS = 10.64.0.1

[Peer]
PublicKey = %s
AllowedIPs = 0.0.0.0/0,::0/0
Endpoint = 198.51.100.7:51820
`, neuerPub(t), neuerPub(t))
}

func ivpnText(t *testing.T) string {
	return fmt.Sprintf("[Interface]\r\nPrivateKey = %s\r\nAddress = 172.29.4.9/32\r\nDNS = 172.16.0.1\r\n\r\n[Peer]\r\nPublicKey = %s\r\nPresharedKey = %s\r\nEndpoint = de1.gw.example.net:2049\r\nAllowedIPs = 0.0.0.0/0\r\nPersistentKeepalive = 15\r\n",
		neuerPub(t), neuerPub(t), neuerPub(t))
}

func TestParseAnbieter(t *testing.T) {
	n6 := netip.MustParsePrefix("fd12:3456:789a:1::/64")
	a, err := ParseAnbieter(mullvadText(t), n6, "")
	if err != nil {
		t.Fatal(err)
	}
	if a.Adresse4 != netip.MustParseAddr("10.66.12.34") || a.Adresse6 != netip.MustParseAddr("fc00:bbbb:bbbb:bb01::3:5a1f") ||
		a.DNS4 != netip.MustParseAddr("10.64.0.1") || !a.Alle6 || a.Keepalive != AnbKeepalive || a.PSK != "" || a.Endpunkt != "198.51.100.7:51820" {
		t.Fatalf("%+v", a)
	}
	if !a.IPv6(true) || a.IPv6(false) {
		t.Fatal("IPv6 nur mit IPv6-Ausgang des Servers")
	}
	b, err := ParseAnbieter(ivpnText(t), n6, "")
	if err != nil {
		t.Fatal(err)
	}
	if b.Adresse6.IsValid() || b.Alle6 || b.Keepalive != 15 || b.PSK == "" || b.Endpunkt != "de1.gw.example.net:2049" || b.IPv6(true) {
		t.Fatalf("%+v", b)
	}
	k := neuerPub(t)
	ok := func(extra string) string {
		return "[Interface]\nPrivateKey = " + k + "\nAddress = 10.66.1.2/32\nDNS = 10.64.0.1\n" + extra + "[Peer]\nPublicKey = " + neuerPub(t) + "\nAllowedIPs = 0.0.0.0/0\nEndpoint = 198.51.100.7:51820\n"
	}
	if _, err := ParseAnbieter(ok(""), n6, ""); err != nil {
		t.Fatal(err)
	}
	for name, fall := range map[string]struct{ text, teil string }{
		"PostUp":      {ok("PostUp = iptables -F\n"), "Befehle"},
		"Table":       {ok("Table = off\n"), "Routingtabelle"},
		"MTU":         {ok("MTU = 1280\n"), "MTU"},
		"Unbekannt":   {ok("Foo = bar\n"), "nicht vorgesehen"},
		"ZweiPeers":   {ok("") + "[Peer]\nPublicKey = " + neuerPub(t) + "\n", "mehr als einen [Peer]"},
		"Split":       {strings.Replace(ok(""), "AllowedIPs = 0.0.0.0/0", "AllowedIPs = 0.0.0.0/1, 128.0.0.0/1", 1), "nur 0.0.0.0/0"},
		"OhneV4":      {strings.Replace(ok(""), "AllowedIPs = 0.0.0.0/0", "AllowedIPs = ::/0", 1), "0.0.0.0/0 enthalten"},
		"NurV6":       {strings.Replace(ok(""), "Address = 10.66.1.2/32", "Address = fc00::2/128", 1), "keine IPv4-Adresse"},
		"ZweiV4":      {strings.Replace(ok(""), "Address = 10.66.1.2/32", "Address = 10.66.1.2/32, 10.66.1.3/32", 1), "mehr als eine Adresse"},
		"Suchdomain":  {strings.Replace(ok(""), "DNS = 10.64.0.1", "DNS = 10.64.0.1, example.org", 1), "Suchdomänen"},
		"Geraetenetz": {strings.Replace(ok(""), "Address = 10.66.1.2/32", "Address = 10.218.0.9/32", 1), "Netz der eigenen Geräte"},
		"ULA":         {strings.Replace(ok(""), "Address = 10.66.1.2/32", "Address = 10.66.1.2/32, fd12:3456:789a:1::9/128", 1), "Netz der eigenen Geräte"},
		"Schluessel":  {strings.Replace(ok(""), "PrivateKey = "+k, "PrivateKey = abc", 1), "PrivateKey"},
		"Endpunkt":    {strings.Replace(ok(""), "198.51.100.7:51820", "198.51.100.7", 1), "Host:Port"},
		"Shell":       {strings.Replace(ok(""), "198.51.100.7:51820", "$(reboot):51820", 1), "gültigen Namen"},
		"OhneDNS":     {strings.Replace(ok(""), "DNS = 10.64.0.1\n", "", 1), "DNS fehlt"},
		"Doppelt":     {ok("PrivateKey = " + k + "\n"), "doppelt"},
		"VorAbschn":   {"Address = 10.66.1.2/32\n" + ok(""), "vor [Interface]"},
	} {
		if _, err := ParseAnbieter(fall.text, n6, ""); err == nil || !strings.Contains(err.Error(), fall.teil) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Ein längerer Keepalive wird gekürzt: Sonst fiele eine gestörte
	// Verbindung zu spät auf.
	if c, err := ParseAnbieter(ok("")+"PersistentKeepalive = 60\n", n6, ""); err != nil || c.Keepalive != AnbKeepalive {
		t.Fatalf("Keepalive: %+v %v", c, err)
	}
	if _, err := ParseAnbieter(strings.Replace(ok(""), "Address = 10.66.1.2/32", "Address = 10.218.1.3/32", 1), n6, ""); err == nil {
		t.Fatal("Adresse im Hilfsnetz angenommen")
	}
	if _, err := ParseAnbieter(strings.Repeat("#", MaxAnbieterText+1), n6, ""); err == nil {
		t.Fatal("zu langer Text angenommen")
	}
}

func TestEndpunktAufloesen(t *testing.T) {
	ctx := context.Background()
	ns := func(_ context.Context, h string) ([]netip.Addr, error) {
		if h != "vpn.example.net" {
			return nil, errors.New("unbekannt")
		}
		return []netip.Addr{netip.MustParseAddr("2001:db8::5"), netip.MustParseAddr("192.0.2.5")}, nil
	}
	if ep, err := EndpunktAufloesen(ctx, "vpn.example.net:443", false, ns); err != nil || ep.String() != "192.0.2.5:443" {
		t.Fatal(ep, err)
	}
	if ep, err := EndpunktAufloesen(ctx, "[2001:db8::7]:51820", false, ns); err != nil || ep.String() != "[2001:db8::7]:51820" {
		t.Fatal(ep, err)
	}
	nur6 := func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("2001:db8::5")}, nil
	}
	if _, err := EndpunktAufloesen(ctx, "vpn.example.net:443", false, nur6); err == nil {
		t.Fatal("IPv6-Endpunkt ohne IPv6-Ausgang angenommen")
	}
	if _, err := EndpunktAufloesen(ctx, "fehlt.example.net:443", true, ns); err == nil {
		t.Fatal("unauflösbarer Name angenommen")
	}
}

// Audit v2.3, N-9: nie an lokale oder private Adressen, auch nicht über DNS.
func TestEndpunktNurOeffentlich(t *testing.T) {
	ctx := context.Background()
	for _, e := range []string{"127.0.0.1:53", "[::1]:9053", "10.0.0.1:51820", "169.254.169.254:80", "[fe80::1]:1", "[::ffff:127.0.0.1]:53", "[64:ff9b::7f00:1]:53", "0.0.0.0:53", "224.0.0.1:53"} {
		if err := pruefeEndpunkt(e); err == nil {
			t.Errorf("%s angenommen", e)
		}
		if _, err := EndpunktAufloesen(ctx, e, true, nil); !errors.Is(err, errEndpunktIntern) {
			t.Errorf("%s aufgelöst: %v", e, err)
		}
	}
	ns := func(a ...string) func(context.Context, string) ([]netip.Addr, error) {
		return func(context.Context, string) (out []netip.Addr, _ error) {
			for _, x := range a {
				out = append(out, netip.MustParseAddr(x))
			}
			return out, nil
		}
	}
	if _, err := EndpunktAufloesen(ctx, "vpn.example.net:53", true, ns("127.0.0.1", "fd00::1")); !errors.Is(err, errEndpunktIntern) {
		t.Error(err)
	}
	if ep, err := EndpunktAufloesen(ctx, "vpn.example.net:53", true, ns("10.0.0.1", "192.0.2.4")); err != nil || ep.String() != "192.0.2.4:53" {
		t.Error(ep, err)
	}
	LaborNetze = []string{"10.99.0.0/16"}
	defer func() { LaborNetze = nil }()
	if err := pruefeEndpunkt("10.99.0.3:51820"); err != nil {
		t.Error(err)
	}
}

func TestAnbieterNachweis(t *testing.T) {
	v := &Anbieter{Nr: 1, Adresse4: netip.MustParseAddr("10.66.1.2"), PeerPub: "P"}
	n6 := netip.MustParsePrefix("fd12:3456:789a:1::/64")
	g, h := netip.MustParseAddr("10.218.0.5"), Hilfe4(1)
	soll := AnbieterSoll{Verbindungen: map[int]AnbieterVerbSoll{1: {V: v}}, Netz6: n6, Hilfe: []netip.Addr{h},
		Regeln: map[netip.Addr]int{g: 1, h: 1, netip.MustParseAddr("10.218.0.6"): 2}}
	ist := func() AnbieterIst {
		return AnbieterIst{Verbindungen: map[int]AnbieterVerbIst{1: {Link: true, PeerPub: "P", Peers: 1, Adressen: []netip.Addr{v.Adresse4}, Route4: true}},
			Regeln: map[netip.Addr]int{g: 1, h: 1}, Hilfe: []netip.Addr{h}}
	}
	if err := AnbieterNachweis(soll, ist(), 1); err != nil {
		t.Fatal(err)
	}
	verb := func(f func(*AnbieterVerbIst)) func(*AnbieterIst) {
		return func(i *AnbieterIst) {
			x := i.Verbindungen[1]
			f(&x)
			i.Verbindungen[1] = x
		}
	}
	for name, kaputt := range map[string]func(*AnbieterIst){
		"Link":        verb(func(i *AnbieterVerbIst) { i.Link = false }),
		"Peer":        verb(func(i *AnbieterVerbIst) { i.PeerPub = "X" }),
		"Peers":       verb(func(i *AnbieterVerbIst) { i.Peers = 2 }),
		"Route":       verb(func(i *AnbieterVerbIst) { i.Route4 = false }),
		"Route6":      verb(func(i *AnbieterVerbIst) { i.Route6 = true }),
		"Adr":         verb(func(i *AnbieterVerbIst) { i.Adressen = nil }),
		"Fehlt":       func(i *AnbieterIst) { delete(i.Verbindungen, 1) },
		"Regel":       func(i *AnbieterIst) { delete(i.Regeln, g) },
		"RegelFalsch": func(i *AnbieterIst) { i.Regeln[g] = 2 },
		"Hilfe":       func(i *AnbieterIst) { i.Hilfe = nil },
	} {
		k := ist()
		kaputt(&k)
		if AnbieterNachweis(soll, k, 1) == nil {
			t.Errorf("%s: Nachweis trotz Fehler", name)
		}
	}
	if AnbieterNachweis(soll, ist(), 2) == nil {
		t.Fatal("Nachweis ohne Verbindung")
	}
}

// anbieterDienst richtet einen Testdienst für Anbieter-Verbindungen ein;
// geprueft sammelt die Nummern der geprüften Verbindungen.
func anbieterDienst(t *testing.T) (*Dienst, *fakeSys, *[]AnbieterDNS, *error) {
	d, fs, _ := testDienst(t)
	var dns []AnbieterDNS
	var pruef error
	d.DNSAnbieter = func(_ context.Context, a AnbieterDNS) error {
		dns = append(dns, a)
		return nil
	}
	d.AnbieterPruefen = func(context.Context, int) error { return pruef }
	d.Nachschlagen = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("192.0.2.5")}, nil
	}
	return d, fs, &dns, &pruef
}

// ansichten liest die Antwort von anbieter.speichern.
func ansichten(t *testing.T, r lokalrpc.Antwort) []AnbieterAnsicht {
	t.Helper()
	if !r.OK {
		t.Fatal(r.Meldung)
	}
	var l []AnbieterAnsicht
	if err := json.Unmarshal(r.Daten, &l); err != nil {
		t.Fatal(err)
	}
	return l
}

func speichern(t *testing.T, d *Dienst, text string) []AnbieterAnsicht {
	t.Helper()
	r, _ := rufe(t, d, "anbieter.speichern", map[string]string{"konfig": text})
	return ansichten(t, r)
}

func TestUmschaltenAnbieter(t *testing.T) {
	d, fs, dns, pruef := anbieterDienst(t)
	ctx := context.Background()
	g, err := d.S.Anlegen(ctx, "Tablet", neuerPub(t), 0)
	if err != nil {
		t.Fatal(err)
	}
	a4 := Adresse4(g.Index)
	if err := d.Abgleichen(ctx); err != nil {
		t.Fatal(err)
	}
	// Ohne Verbindung kein Wechsel.
	if _, err := d.Umschalten(ctx, g.ID, ModusAnbieter); !errors.Is(err, ErrKeinAnbieter) {
		t.Fatal(err)
	}
	if l := speichern(t, d, ivpnText(t)); len(l) != 1 || l[0].Nr != 1 || l[0].Endpunkt != "de1.gw.example.net:2049" {
		t.Fatalf("%+v", l)
	}
	if v := fs.anbSoll.Verbindungen[1]; v.V == nil || v.Endpunkt.String() != "192.0.2.5:2049" || !v.Erzwingen {
		t.Fatalf("%+v", fs.anbSoll)
	}
	// Prüfung scheitert: gesperrt, nie normal.
	*pruef = errors.New("keine Antwort")
	if _, err := d.Umschalten(ctx, g.ID, ModusAnbieter); !errors.Is(err, ErrUmschaltung) || !errors.Is(err, ErrAnbieterPfad) {
		t.Fatal(err)
	}
	if slices.Contains(fs.v4, a4) || slices.Contains(fs.anb4, a4) {
		t.Fatal("Gerät nach gescheiterter Prüfung nicht gesperrt")
	}
	if nr, ok := fs.anbSoll.Regeln[a4]; !ok || nr != 1 {
		t.Fatal("Regelpaar für das gesperrte Anbieter-Gerät fehlt")
	}
	// Die Spalte mode kennt nur normal und tor.
	var spalte string
	d.S.DB.QueryRow(`SELECT mode FROM peer WHERE id = ?`, g.ID).Scan(&spalte)
	if spalte != ModusTor {
		t.Fatalf("Spalte mode = %q", spalte)
	}
	*pruef = nil
	g2, err := d.Umschalten(ctx, g.ID, ModusAnbieter)
	if err != nil || g2.Modus != ModusAnbieter {
		t.Fatal(g2, err)
	}
	if !slices.Contains(fs.v4, a4) || !slices.Contains(fs.anb4, a4) || !slices.Contains(fs.anbQuellen, Hilfe4(1)) {
		t.Fatalf("Freigabe fehlt: %v %v %v", fs.v4, fs.anb4, fs.anbQuellen)
	}
	if d.ansicht(mustGeraet(t, d, g.ID), nil, nil).AnbieterNr != 1 {
		t.Fatal("Zuweisung fehlt in der Ansicht")
	}
	letzte := (*dns)[len(*dns)-1]
	if len(letzte.Wege) != 1 || !slices.Contains(letzte.Adressen, a4.String()) {
		t.Fatalf("%+v", letzte)
	}
	if w := letzte.Wege[0]; w.Nr != 1 || !slices.Contains(w.Adressen, a4.String()) || w.DNS4 != "172.16.0.1" || w.Quelle4 != Hilfe4(1).String() || w.DNS6 != "" {
		t.Fatalf("%+v", w)
	}
	// Pfad im Kernel kaputt: beim nächsten Abgleich gesperrt.
	fs.anbKaputt[1] = true
	d.Abgleichen(ctx)
	if slices.Contains(fs.v4, a4) || !d.ansicht(mustGeraet(t, d, g.ID), nil, nil).AnbieterGesperrt {
		t.Fatal("Gerät ohne nachgewiesenen Pfad freigegeben")
	}
	fs.anbKaputt[1] = false
	d.Abgleichen(ctx)
	if !slices.Contains(fs.anb4, a4) {
		t.Fatal("Freigabe nach Reparatur fehlt")
	}
	// DNS-Filter nimmt die Liste nicht: gesperrt.
	d.DNSAnbieter = func(context.Context, AnbieterDNS) error { return errors.New("weg") }
	d.Abgleichen(ctx)
	if slices.Contains(fs.v4, a4) {
		t.Fatal("Gerät ohne DNS-Weg freigegeben")
	}
	d.DNSAnbieter = func(context.Context, AnbieterDNS) error { return nil }
	d.Abgleichen(ctx)
	// Verbindung entfernt: gesperrt, „unreachable“ bleibt, Verbindungen getrennt.
	fs.getrennt = nil
	if r, _ := rufe(t, d, "anbieter.entfernen", map[string]int{"nr": 1}); !r.OK {
		t.Fatal(r.Meldung)
	}
	if nr, ok := fs.anbSoll.Regeln[a4]; slices.Contains(fs.v4, a4) || len(fs.anbSoll.Verbindungen) != 0 || !ok || nr != 0 || !slices.Contains(fs.getrennt, a4) {
		t.Fatalf("nach Entfernen: v4=%v soll=%+v getrennt=%v", fs.v4, fs.anbSoll, fs.getrennt)
	}
	if r, _ := rufe(t, d, "anbieter.entfernen", map[string]int{"nr": 1}); r.OK || r.Code != "VPN_ANBIETER_UNBEKANNT" {
		t.Fatalf("%+v", r)
	}
	// Zurück auf normal: Regeln weg, normal freigegeben, ohne Anbieter-Set.
	g3, err := d.Umschalten(ctx, g.ID, ModusNormal)
	if err != nil || g3.Modus != ModusNormal {
		t.Fatal(g3, err)
	}
	if _, ok := fs.anbSoll.Regeln[a4]; !slices.Contains(fs.v4, a4) || slices.Contains(fs.anb4, a4) || ok {
		t.Fatal("normal nach Anbieter falsch eingetragen")
	}
	if d.S.Einstellung(ctx, anbieterSchluessel(g.ID)) != "" {
		t.Fatal("Markierung nach Wechsel auf normal übrig")
	}
}

// endpunktText ist ivpnText mit eigenem Port (eine andere Verbindung).
func endpunktText(t *testing.T, port int) string {
	return strings.Replace(ivpnText(t), ":2049", fmt.Sprintf(":%d", port), 1)
}

// TestAnbieterMehrere prüft die zufällige Zuweisung, das sofortige
// Ausweichen bei Störung und den Wechsel nach zwei Stunden im Ruhezustand
// (SPEC.md 12.5) mit fester Uhr und festgelegtem Zufall.
func TestAnbieterMehrere(t *testing.T) {
	d, fs, dns, _ := anbieterDienst(t)
	ctx := context.Background()
	now := d.S.Now()
	d.S.Now = func() time.Time { return now }
	var wahl []int
	d.Zufall = func(n int) int {
		if len(wahl) == 0 {
			return 0
		}
		x := wahl[0]
		wahl = wahl[1:]
		return x % n
	}
	frisch := func() {
		for nr := 1; nr <= MaxAnbieter; nr++ {
			fs.anbHandshake[nr] = now.Unix()
		}
	}
	frisch()
	for i := range 3 {
		if l := speichern(t, d, endpunktText(t, 2000+i)); len(l) != i+1 || l[i].Nr != i+1 {
			t.Fatalf("%+v", l)
		}
	}
	d.Abgleichen(ctx)
	pub := neuerPub(t)
	wahl = []int{1}
	r, a := rufe(t, d, "anlegen", map[string]any{"name": "Laptop", "public_key": pub, "ablauf": 0, "modus": ModusAnbieter})
	if !r.OK || a["anbieter_offen"] != false {
		t.Fatalf("%+v %v", r, a)
	}
	g := a["geraet"].(map[string]any)
	id := g["id"].(string)
	a4 := Adresse4(mustGeraet(t, d, id).Index)
	nr := func() int { return d.anbZuw[id].nr }
	if nr() != 2 || fs.anbSoll.Regeln[a4] != 2 || !slices.Contains(fs.anb4, a4) {
		t.Fatalf("Zuweisung %d, Regel %d", nr(), fs.anbSoll.Regeln[a4])
	}
	letzte := (*dns)[len(*dns)-1]
	if len(letzte.Wege) != 3 || !slices.Contains(letzte.Wege[1].Adressen, a4.String()) || len(letzte.Wege[0].Adressen) != 0 ||
		letzte.Wege[1].Quelle4 != Hilfe4(2).String() {
		t.Fatalf("%+v", letzte)
	}
	// Verbindung 2 gestört (kein Handshake seit über drei Minuten): sofort
	// auf eine gesunde ausweichen, bestehende Verbindungen trennen.
	now = now.Add(time.Minute)
	frisch()
	fs.anbHandshake[2] = now.Add(-AnbieterGestoertAb - time.Second).Unix()
	d.Abgleichen(ctx)
	fs.getrennt = nil
	d.Abgleichen(ctx)
	if nr() != 1 || fs.anbSoll.Regeln[a4] != 1 || !slices.Contains(fs.getrennt, a4) || !slices.Contains(fs.anb4, a4) {
		t.Fatalf("kein Ausweichen: %d %v", nr(), fs.getrennt)
	}
	if l := d.anbieterAnsichten(); !l[1].Gestoert || l[0].Gestoert || l[0].Geraete != 1 {
		t.Fatalf("%+v", l)
	}
	// Nach zwei Stunden, aber das Gerät überträgt gerade: kein Wechsel.
	aktiv := func(bytes uint64) {
		p := fs.peers[pub]
		p.Handshake, p.RX = now.Unix(), p.RX+bytes
		fs.peers[pub] = p
	}
	now = now.Add(AnbieterWechselNach + time.Minute)
	frisch()
	aktiv(1 << 20)
	fs.getrennt = nil
	d.Abgleichen(ctx)
	if nr() != 1 || len(fs.getrennt) != 0 {
		t.Fatalf("Wechsel trotz Verkehr: %d", nr())
	}
	// Fünf Minuten fast ohne Verkehr (nur Keepalives): jetzt eine andere
	// zufällige gesunde Verbindung.
	for range 6 {
		now = now.Add(time.Minute)
		frisch()
		aktiv(100)
		d.Abgleichen(ctx)
		if nr() != 1 {
			break
		}
		wahl = []int{1}
	}
	if nr() != 3 || !slices.Contains(fs.getrennt, a4) {
		t.Fatalf("kein Wechsel im Ruhezustand: %d", nr())
	}
	// Mit nur einer gesunden Verbindung bleibt es bei ihr.
	seit := d.anbZuw[id].seit
	now = now.Add(AnbieterWechselNach + time.Minute)
	frisch()
	fs.anbHandshake[1], fs.anbHandshake[2] = 1, 1
	d.Abgleichen(ctx)
	d.Abgleichen(ctx)
	if nr() != 3 || d.anbZuw[id].seit != seit {
		t.Fatalf("Wechsel ohne gesunde Alternative: %d", nr())
	}
	// Verbindung entfernt: sofort eine andere.
	frisch()
	d.Abgleichen(ctx)
	fs.getrennt = nil
	if r, _ := rufe(t, d, "anbieter.entfernen", map[string]int{"nr": 3}); !r.OK {
		t.Fatal(r.Meldung)
	}
	if n := nr(); (n != 1 && n != 2) || !slices.Contains(fs.getrennt, a4) || !slices.Contains(fs.anb4, a4) {
		t.Fatalf("nach Entfernen: %d %v", n, fs.getrennt)
	}
	// Neustart des Dienstes: Zuweisung aus dem Kernel übernehmen, nichts
	// trennen.
	fs.anbStart = maps.Clone(fs.anbSoll.Regeln)
	vorher := nr()
	wahl = []int{1}
	d.anbieterLaden(ctx, d.netz6)
	fs.getrennt = nil
	d.Abgleichen(ctx)
	if nr() != vorher || slices.Contains(fs.getrennt, a4) {
		t.Fatalf("Zuweisung nach Neustart %d statt %d", nr(), vorher)
	}
}

func TestAnbieterGrenzen(t *testing.T) {
	d, fs, _, _ := anbieterDienst(t)
	ctx := context.Background()
	for i := range MaxAnbieter {
		speichern(t, d, endpunktText(t, 3000+i))
	}
	r, _ := rufe(t, d, "anbieter.speichern", map[string]string{"konfig": endpunktText(t, 4000)})
	if r.OK || r.Code != "VPN_ANBIETER_VOLL" {
		t.Fatalf("%+v", r)
	}
	if len(fs.anbSoll.Verbindungen) != MaxAnbieter || len(fs.anbSoll.Hilfe) != MaxAnbieter {
		t.Fatalf("%d Verbindungen", len(fs.anbSoll.Verbindungen))
	}
	// Entfernen gibt die Nummer frei; die nächste Verbindung erhält sie.
	if r, _ := rufe(t, d, "anbieter.entfernen", map[string]int{"nr": 4}); !r.OK {
		t.Fatal(r.Meldung)
	}
	text := endpunktText(t, 4000)
	if l := speichern(t, d, text); len(l) != MaxAnbieter || l[3].Nr != 4 || l[3].Endpunkt != "de1.gw.example.net:4000" {
		t.Fatalf("%+v", l)
	}
	// Dieselbe Konfiguration ein zweites Mal: abgelehnt.
	if r, _ := rufe(t, d, "anbieter.entfernen", map[string]int{"nr": 5}); !r.OK {
		t.Fatal(r.Meldung)
	}
	if r, _ := rufe(t, d, "anbieter.speichern", map[string]string{"konfig": text}); r.OK || !strings.Contains(r.Meldung, "Verbindung 4") {
		t.Fatalf("%+v", r)
	}
	// Ersetzen behält die Nummer und richtet die Schnittstelle neu ein.
	r, _ = rufe(t, d, "anbieter.speichern", map[string]any{"konfig": mullvadText(t), "nr": 4})
	if l := ansichten(t, r); l[3].Nr != 4 || l[3].Endpunkt != "198.51.100.7:51820" || !fs.anbSoll.Verbindungen[4].Erzwingen {
		t.Fatalf("%+v", l)
	}
	for _, nr := range []int{0, MaxAnbieter + 1, -1} {
		if r, _ := rufe(t, d, "anbieter.entfernen", map[string]int{"nr": nr}); r.OK {
			t.Fatalf("Nummer %d angenommen", nr)
		}
	}
	if r, _ := rufe(t, d, "anbieter.speichern", map[string]any{"konfig": mullvadText(t), "nr": 5}); r.OK || r.Code != "VPN_ANBIETER_UNBEKANNT" {
		t.Fatalf("%+v", r)
	}
	// Gespeichert und nach Neustart gleich.
	l, err := d.S.AnbieterLesen(ctx)
	if err != nil || len(l) != MaxAnbieter-1 {
		t.Fatal(len(l), err)
	}
}

// Eine Verbindung aus v1.3 wird als Verbindung 1 gelesen und beim nächsten
// Speichern in die Liste übernommen.
func TestAnbieterAlteVerbindung(t *testing.T) {
	d, _, _, _ := anbieterDienst(t)
	ctx := context.Background()
	a, err := ParseAnbieter(mullvadText(t), d.netz6, d.serverPub)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(a)
	if _, err := d.S.DB.Exec(`INSERT INTO setting (key, value) VALUES (?, ?)`, einstAnbieterAlt, string(b)); err != nil {
		t.Fatal(err)
	}
	l, err := d.S.AnbieterLesen(ctx)
	if err != nil || len(l) != 1 || l[0].Nr != 1 || l[0].Endpunkt != a.Endpunkt {
		t.Fatal(l, err)
	}
	d.anbieterLaden(ctx, d.netz6)
	speichern(t, d, ivpnText(t))
	if d.S.Einstellung(ctx, einstAnbieterAlt) != "" {
		t.Fatal("alte Verbindung nicht übernommen")
	}
	if l, err := d.S.AnbieterLesen(ctx); err != nil || len(l) != 2 || l[0].Endpunkt != a.Endpunkt || l[1].Nr != 2 {
		t.Fatal(l, err)
	}
	// Unlesbar: Hinweis, keine Verbindung.
	d.S.DB.Exec(`UPDATE setting SET value = '[{' WHERE key = ?`, einstAnbieter)
	d.anbieterLaden(ctx, d.netz6)
	if len(d.anb) != 0 || d.anbLadeFehler == "" {
		t.Fatal("unlesbare Liste nicht gemeldet")
	}
}

func TestAnbieterUngueltigUndStatus(t *testing.T) {
	d, fs, _, _ := anbieterDienst(t)
	if r, _ := rufe(t, d, "anbieter.speichern", map[string]string{"konfig": "[Interface]\nPostUp = rm -rf /\n"}); r.OK || !strings.Contains(r.Meldung, "Befehle") {
		t.Fatalf("%+v", r)
	}
	d.Nachschlagen = func(context.Context, string) ([]netip.Addr, error) { return nil, errors.New("NXDOMAIN") }
	if r, _ := rufe(t, d, "anbieter.speichern", map[string]string{"konfig": ivpnText(t)}); r.OK || !strings.Contains(r.Meldung, "auflösen") {
		t.Fatalf("%+v", r)
	}
	if len(fs.anbSoll.Verbindungen) != 0 {
		t.Fatal("unauflösbare Verbindung eingerichtet")
	}
	d.Nachschlagen = nil
	text := mullvadText(t)
	speichern(t, d, text)
	// Status ohne Schlüssel; IPv6 nur mit IPv6-Ausgang des Servers.
	r, st := rufe(t, d, "status", nil)
	if !r.OK {
		t.Fatal(r.Meldung)
	}
	priv := strings.TrimSpace(strings.SplitN(strings.SplitN(text, "PrivateKey = ", 2)[1], "\n", 2)[0])
	if strings.Contains(string(r.Daten), priv) {
		t.Fatal("privater Schlüssel im Status")
	}
	anb := st["anbieter"].([]any)[0].(map[string]any)
	if anb["ipv6"] != false || anb["frei"] != true || st["anbieter_max"] != float64(MaxAnbieter) {
		t.Fatalf("%v", st)
	}
	if fs.anbSoll.Verbindungen[1].IPv6 || slices.Contains(fs.anbSoll.Hilfe, Hilfe6(d.netz6, 1)) {
		t.Fatal("IPv6 über den Anbieter ohne IPv6-Ausgang")
	}
	// Neu geladen (Neustart): Verbindung aus der Datenbank.
	d.anb = nil
	d.anbieterLaden(context.Background(), d.netz6)
	if d.anb[1] == nil || d.anb[1].v.Endpunkt != "198.51.100.7:51820" {
		t.Fatal("Verbindung nach Neustart fehlt")
	}
}

func TestAnbieterEreignis(t *testing.T) {
	d, fs, _, _ := anbieterDienst(t)
	now := d.S.Now()
	d.S.Now = func() time.Time { return now }
	var gemeldet, behoben []string
	d.Melde = func(c, p string) {
		if c == "VPN_ANBIETER_GETRENNT" {
			gemeldet = append(gemeldet, p)
		}
	}
	d.Behoben = func(c, p string) {
		if c == "VPN_ANBIETER_GETRENNT" {
			behoben = append(behoben, p)
		}
	}
	ctx := context.Background()
	speichern(t, d, ivpnText(t))
	speichern(t, d, mullvadText(t))
	now = now.Add(59 * time.Minute)
	fs.anbHandshake[1] = now.Unix()
	d.Abgleichen(ctx)
	if len(gemeldet) != 0 {
		t.Fatal("zu früh gemeldet")
	}
	now = now.Add(2 * time.Minute)
	d.Abgleichen(ctx)
	d.Abgleichen(ctx)
	if !slices.Equal(gemeldet, []string{"2"}) {
		t.Fatalf("gemeldet %v", gemeldet)
	}
	fs.anbHandshake[2] = now.Unix()
	d.Abgleichen(ctx)
	if !slices.Equal(behoben, []string{"2"}) {
		t.Fatalf("behoben %v", behoben)
	}
}

// Anlegen im Anbieter-Modus: vor dem Nachweis in keinem Set.
func TestAnlegenImAnbieterModus(t *testing.T) {
	d, fs, _, pruef := anbieterDienst(t)
	if r, _ := rufe(t, d, "anlegen", map[string]any{"name": "Laptop", "public_key": neuerPub(t), "ablauf": 0, "modus": ModusAnbieter}); r.OK || r.Code != "VPN_KEIN_ANBIETER" {
		t.Fatalf("%+v", r)
	}
	speichern(t, d, ivpnText(t))
	*pruef = errors.New("keine Antwort")
	r, a := rufe(t, d, "anlegen", map[string]any{"name": "Laptop", "public_key": neuerPub(t), "ablauf": 0, "modus": ModusAnbieter})
	if !r.OK || a["anbieter_offen"] != true {
		t.Fatalf("%+v %v", r, a)
	}
	if len(fs.v4) != 0 || len(fs.anb4) != 0 {
		t.Fatal("Anbieter-Gerät vor Nachweis eingetragen")
	}
	*pruef = nil
	r, a = rufe(t, d, "anlegen", map[string]any{"name": "Handy", "public_key": neuerPub(t), "ablauf": 0, "modus": ModusAnbieter})
	if !r.OK || a["anbieter_offen"] != false || len(fs.anb4) != 1 || len(fs.v4) != 1 {
		t.Fatalf("%+v %v %v", r, a, fs.anb4)
	}
}

// TestLinuxAnbieterRegeln prüft Regelpaare, Wechsel der Verbindung,
// Hilfsadressen, Lesen und Abbau mit echtem ip in einem eigenen
// Netz-Namensraum ohne Root (unshare -rn).
func TestLinuxAnbieterRegeln(t *testing.T) {
	if os.Getenv("FW_NETNS_TEST") != "1" {
		if _, err := exec.LookPath("unshare"); err != nil {
			t.Skip("unshare fehlt")
		}
		if exec.Command("unshare", "-rn", "true").Run() != nil {
			t.Skip("unprivilegierte Namensräume nicht verfügbar")
		}
		c := exec.Command("unshare", "-rn", os.Args[0], "-test.run=^TestLinuxAnbieterRegeln$", "-test.v")
		c.Env = append(os.Environ(), "FW_NETNS_TEST=1")
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		t.Logf("%s", out)
		return
	}
	ctx := context.Background()
	var l Linux
	n6 := netip.MustParsePrefix("fd12:3456:789a:1::/64")
	a, b := netip.MustParseAddr("10.218.0.5"), netip.MustParseAddr("fd12:3456:789a:1::5")
	h4, h6 := Hilfe4(1), Hilfe6(n6, 1)
	// Fremde Regeln in den eigenen Prioritäten werden entfernt, auch die
	// Tabelle aus v1.3.
	for _, args := range [][]string{{"from", "10.218.0.9", "lookup", "main"}, {"from", "10.218.0.8", "lookup", "51821"}} {
		if _, err := lauf(ctx, "ip", "", append(append([]string{"rule", "add"}, args...), "priority", "9100")...); err != nil {
			t.Fatal(err)
		}
	}
	soll := AnbieterSoll{Regeln: map[netip.Addr]int{a: 0, b: 0, h4: 1, h6: 1}, Hilfe: []netip.Addr{h4, h6}, Netz6: n6}
	ist, err := l.AnbieterAbgleichen(ctx, soll)
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(ist.Regeln, soll.Regeln) || len(ist.Verbindungen) != 0 || !slices.Contains(ist.Hilfe, h4) || !slices.Contains(ist.Hilfe, h6) {
		t.Fatalf("%+v", ist)
	}
	rs, _ := regelnLesen(ctx, 4)
	for _, r := range rs {
		if r.Src == "10.218.0.9" || r.Src == "10.218.0.8" {
			t.Fatal("fremde Regel nicht entfernt")
		}
	}
	// Ohne Route in der Tabelle: unerreichbar, nie Hauptroute.
	for _, q := range []string{"10.218.0.5", h4.String()} {
		r, _ := exec.CommandContext(ctx, "ip", "route", "get", "192.0.2.1", "from", q).CombinedOutput()
		if !strings.Contains(string(r), "unreachable") && !strings.Contains(string(r), "Network is unreachable") {
			t.Fatalf("Route ohne Anbieter von %s: %s", q, r)
		}
	}
	// Wechsel der Verbindung: genau ein Regelpaar mit der neuen Tabelle.
	for _, nr := range []int{3, 7, 7} {
		soll.Regeln[a] = nr
		if ist, err = l.AnbieterAbgleichen(ctx, soll); err != nil || ist.Regeln[a] != nr {
			t.Fatal(ist.Regeln, err)
		}
		rs, _ = regelnLesen(ctx, 4)
		var tab []string
		for _, r := range rs {
			if r.Src == "10.218.0.5" {
				tab = append(tab, r.Table+r.Action)
			}
		}
		if !slices.Equal(tab, []string{strconv.Itoa(AnbTabelle(nr)), "unreachable"}) {
			t.Fatalf("Verbindung %d: %v", nr, tab)
		}
	}
	// Gelesen wie eingerichtet.
	if g, err := l.AnbieterLesen(ctx, n6); err != nil || g.Regeln[a] != 7 || len(g.Hilfe) != 2 {
		t.Fatal(g, err)
	}
	ist, err = l.AnbieterAbgleichen(ctx, AnbieterSoll{Netz6: n6})
	if err != nil || len(ist.Regeln) != 0 || len(ist.Hilfe) != 0 {
		t.Fatal(ist, err)
	}
}

// Auch ohne Anbieter meldet jeder Abgleich die (leere) Liste an den
// DNS-Filter, greift aber nach dem ersten Aufräumen nicht mehr in den Kernel.
func TestAnbieterLeerMeldetDNS(t *testing.T) {
	d, fs, dns, _ := anbieterDienst(t)
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		if err := d.Abgleichen(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(*dns) != 3 || len((*dns)[2].Adressen) != 0 || len((*dns)[2].Wege) != 0 {
		t.Fatalf("Meldungen: %+v", *dns)
	}
	n := 0
	for _, l := range fs.log {
		if l == "anbieter" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d Kernelzugriffe ohne Anbieter", n)
	}
}

// Die Firewall-Tabelle gilt für alle Anbieter-Schnittstellen und setzt die
// Tunneladresse für Pakete der Hilfsadressen ein.
func TestAnbieterTabelleText(t *testing.T) {
	s := anbieterTabelleText(Sets{Anb4: []netip.Addr{netip.MustParseAddr("10.218.0.5")}, AnbQuellen: []netip.Addr{Hilfe4(1), Hilfe4(2)}})
	for _, teil := range []string{`oifname "wg-fw-anb*" meta l4proto { tcp, udp } masquerade to :1024-65535 fully-random`, `elements = { 10.218.1.1, 10.218.1.2 }`,
		`iifname "wg-fw" ip saddr @anb4 oifname != "wg-fw-anb*" reject`, `type nat hook postrouting priority srcnat - 1`,
		// Ein Gerät nach außen: alles, was Paketköpfe über das Gerät verraten.
		`ip ttl set 64`, `ip6 hoplimit set 64`, `ip dscp set cs0`, `ip6 dscp set cs0`, `ip6 flowlabel set 0`,
		`ip id set 0`, `ip id set numgen random mod 65536`, `reset tcp option timestamp`} {
		if !strings.Contains(s, teil) {
			t.Errorf("fehlt: %s\n%s", teil, s)
		}
	}
}

// v2.1: Bis zu 20 Verbindungen; Schnittstellennamen passen in IFNAMSIZ,
// Tabellen und Hilfsadressen sind eindeutig und kollidieren mit nichts
// Bekanntem; die Speedtest-Pause liegt bei 60 bis 240 Minuten.
func TestAnbieterZwanzig(t *testing.T) {
	if MaxAnbieter != 20 || SpeedtestPauseMin != 60*time.Minute || SpeedtestPauseMax != 240*time.Minute {
		t.Fatal("Grenzen")
	}
	n6 := netip.MustParsePrefix("fd12:3456:789a:1::/64")
	tab, hilfe4, hilfe6 := map[int]bool{AltTabelle: true, 253: true, 254: true, 255: true}, map[netip.Addr]bool{}, map[netip.Addr]bool{}
	for nr := 1; nr <= MaxAnbieter; nr++ {
		if s := AnbSchnittstelle(nr); len(s) > 15 {
			t.Errorf("%s zu lang", s)
		} else if n, ok := anbNrAusSchnittstelle(s); !ok || n != nr {
			t.Errorf("%s nicht erkannt", s)
		}
		if tab[AnbTabelle(nr)] {
			t.Errorf("Tabelle %d doppelt", AnbTabelle(nr))
		}
		tab[AnbTabelle(nr)] = true
		if n, ok := anbNrAusTabelle(AnbTabelle(nr)); !ok || n != nr {
			t.Errorf("Tabelle %d nicht erkannt", AnbTabelle(nr))
		}
		h4, h6 := Hilfe4(nr), Hilfe6(n6, nr)
		if hilfe4[h4] || !HilfeNetz4.Contains(h4) || hilfe6[h6] || !HilfeNetz6(n6).Contains(h6) {
			t.Errorf("Hilfsadressen %d: %v %v", nr, h4, h6)
		}
		hilfe4[h4], hilfe6[h6] = true, true
	}
	if _, ok := anbNrAusTabelle(AnbTabelle(MaxAnbieter + 1)); ok {
		t.Error("Tabelle 21 erkannt")
	}
}
