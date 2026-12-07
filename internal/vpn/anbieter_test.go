package vpn

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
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

func TestAnbieterNachweis(t *testing.T) {
	v := &Anbieter{Adresse4: netip.MustParseAddr("10.66.1.2"), PeerPub: "P"}
	q := []netip.Addr{netip.MustParseAddr("10.218.0.5"), netip.MustParseAddr("10.66.1.2")}
	soll := AnbieterSoll{V: v, Quellen: q}
	ist := AnbieterIst{Link: true, PeerPub: "P", Peers: 1, Adressen: []netip.Addr{v.Adresse4}, Route4: true, Regeln: q}
	if err := AnbieterNachweis(soll, ist); err != nil {
		t.Fatal(err)
	}
	for name, kaputt := range map[string]func(*AnbieterIst){
		"Link":   func(i *AnbieterIst) { i.Link = false },
		"Peer":   func(i *AnbieterIst) { i.PeerPub = "X" },
		"Peers":  func(i *AnbieterIst) { i.Peers = 2 },
		"Route":  func(i *AnbieterIst) { i.Route4 = false },
		"Route6": func(i *AnbieterIst) { i.Route6 = true },
		"Regel":  func(i *AnbieterIst) { i.Regeln = q[1:] },
		"Adr":    func(i *AnbieterIst) { i.Adressen = nil },
	} {
		k := ist
		kaputt(&k)
		if AnbieterNachweis(soll, k) == nil {
			t.Errorf("%s: Nachweis trotz Fehler", name)
		}
	}
	if AnbieterNachweis(AnbieterSoll{Quellen: q}, ist) == nil {
		t.Fatal("Nachweis ohne Verbindung")
	}
}

// anbieterDienst richtet einen Testdienst mit Anbieter-Verbindung ein.
func anbieterDienst(t *testing.T) (*Dienst, *fakeSys, *[]AnbieterDNS, *error) {
	d, fs, _ := testDienst(t)
	var dns []AnbieterDNS
	var pruef error
	d.DNSAnbieter = func(_ context.Context, a AnbieterDNS) error {
		dns = append(dns, a)
		return nil
	}
	d.AnbieterPruefen = func(context.Context) error { return pruef }
	d.Nachschlagen = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("192.0.2.5")}, nil
	}
	return d, fs, &dns, &pruef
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
	if _, a := rufe(t, d, "anbieter.speichern", map[string]string{"konfig": ivpnText(t)}); a == nil || a["endpunkt"] != "de1.gw.example.net:2049" {
		t.Fatalf("%v", a)
	}
	if fs.anbSoll.V == nil || fs.anbSoll.Endpunkt.String() != "192.0.2.5:2049" || !fs.anbSoll.Erzwingen {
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
	if !slices.Contains(fs.anbSoll.Quellen, a4) {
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
	if !slices.Contains(fs.v4, a4) || !slices.Contains(fs.anb4, a4) || !slices.Contains(fs.anbQuellen, netip.MustParseAddr("172.29.4.9")) {
		t.Fatalf("Freigabe fehlt: %v %v %v", fs.v4, fs.anb4, fs.anbQuellen)
	}
	letzte := (*dns)[len(*dns)-1]
	if !slices.Contains(letzte.Adressen, a4.String()) || letzte.DNS4 != "172.16.0.1" || letzte.Quelle4 != "172.29.4.9" || letzte.DNS6 != "" {
		t.Fatalf("%+v", letzte)
	}
	// Pfad im Kernel kaputt: beim nächsten Abgleich gesperrt.
	fs.anbKaputt = true
	d.Abgleichen(ctx)
	if slices.Contains(fs.v4, a4) || !d.ansicht(mustGeraet(t, d, g.ID), nil).AnbieterGesperrt {
		t.Fatal("Gerät ohne nachgewiesenen Pfad freigegeben")
	}
	fs.anbKaputt = false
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
	// Verbindung entfernt: gesperrt, Regeln bleiben, Verbindungen getrennt.
	fs.getrennt = nil
	if r, _ := rufe(t, d, "anbieter.entfernen", nil); !r.OK {
		t.Fatal(r.Meldung)
	}
	if slices.Contains(fs.v4, a4) || fs.anbSoll.V != nil || !slices.Contains(fs.anbSoll.Quellen, a4) || !slices.Contains(fs.getrennt, a4) {
		t.Fatalf("nach Entfernen: v4=%v soll=%+v getrennt=%v", fs.v4, fs.anbSoll, fs.getrennt)
	}
	// Zurück auf normal: Regeln weg, normal freigegeben, ohne Anbieter-Set.
	g3, err := d.Umschalten(ctx, g.ID, ModusNormal)
	if err != nil || g3.Modus != ModusNormal {
		t.Fatal(g3, err)
	}
	if !slices.Contains(fs.v4, a4) || slices.Contains(fs.anb4, a4) || slices.Contains(fs.anbSoll.Quellen, a4) {
		t.Fatal("normal nach Anbieter falsch eingetragen")
	}
	if d.S.Einstellung(ctx, anbieterSchluessel(g.ID)) != "" {
		t.Fatal("Markierung nach Wechsel auf normal übrig")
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
	if fs.anbSoll.V != nil {
		t.Fatal("unauflösbare Verbindung eingerichtet")
	}
	d.Nachschlagen = nil
	text := mullvadText(t)
	if r, _ := rufe(t, d, "anbieter.speichern", map[string]string{"konfig": text}); !r.OK {
		t.Fatal(r.Meldung)
	}
	// Status ohne Schlüssel; IPv6 nur mit IPv6-Ausgang des Servers.
	r, st := rufe(t, d, "status", nil)
	if !r.OK {
		t.Fatal(r.Meldung)
	}
	priv := strings.TrimSpace(strings.SplitN(strings.SplitN(text, "PrivateKey = ", 2)[1], "\n", 2)[0])
	if strings.Contains(string(r.Daten), priv) {
		t.Fatal("privater Schlüssel im Status")
	}
	anb := st["anbieter"].(map[string]any)
	if anb["ipv6"] != false || anb["frei"] != true {
		t.Fatalf("%v", anb)
	}
	if fs.anbSoll.IPv6 || slices.Contains(fs.anbSoll.Quellen, netip.MustParseAddr("fc00:bbbb:bbbb:bb01::3:5a1f")) {
		t.Fatal("IPv6 über den Anbieter ohne IPv6-Ausgang")
	}
	// Neu geladen (Neustart): Verbindung aus der Datenbank.
	d.anb = nil
	d.anbieterLaden(context.Background())
	if d.anb == nil || d.anb.Endpunkt != "198.51.100.7:51820" {
		t.Fatal("Verbindung nach Neustart fehlt")
	}
}

func TestAnbieterEreignis(t *testing.T) {
	d, fs, _, _ := anbieterDienst(t)
	now := d.S.Now()
	d.S.Now = func() time.Time { return now }
	var gemeldet, behoben int
	d.Melde = func(c, _ string) {
		if c == "VPN_ANBIETER_GETRENNT" {
			gemeldet++
		}
	}
	d.Behoben = func(c, _ string) {
		if c == "VPN_ANBIETER_GETRENNT" {
			behoben++
		}
	}
	ctx := context.Background()
	if r, _ := rufe(t, d, "anbieter.speichern", map[string]string{"konfig": ivpnText(t)}); !r.OK {
		t.Fatal(r.Meldung)
	}
	now = now.Add(59 * time.Minute)
	d.Abgleichen(ctx)
	if gemeldet != 0 {
		t.Fatal("zu früh gemeldet")
	}
	now = now.Add(2 * time.Minute)
	d.Abgleichen(ctx)
	d.Abgleichen(ctx)
	if gemeldet != 1 {
		t.Fatalf("gemeldet %d", gemeldet)
	}
	fs.anbHandshake = now.Unix()
	d.Abgleichen(ctx)
	if behoben != 1 {
		t.Fatalf("behoben %d", behoben)
	}
}

// Anlegen im Anbieter-Modus: vor dem Nachweis in keinem Set.
func TestAnlegenImAnbieterModus(t *testing.T) {
	d, fs, _, pruef := anbieterDienst(t)
	if r, _ := rufe(t, d, "anlegen", map[string]any{"name": "Laptop", "public_key": neuerPub(t), "ablauf": 0, "modus": ModusAnbieter}); r.OK || r.Code != "VPN_KEIN_ANBIETER" {
		t.Fatalf("%+v", r)
	}
	if r, _ := rufe(t, d, "anbieter.speichern", map[string]string{"konfig": ivpnText(t)}); !r.OK {
		t.Fatal(r.Meldung)
	}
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

// TestLinuxAnbieterRegeln prüft Regelpaare, Lesen und Abbau mit echtem ip
// in einem eigenen Netz-Namensraum ohne Root (unshare -rn).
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
	a, b := netip.MustParseAddr("10.218.0.5"), netip.MustParseAddr("fd12:3456:789a:1::5")
	q := netip.MustParseAddr("10.66.1.2")
	// Fremde Regel in der eigenen Priorität wird entfernt.
	if _, err := lauf(ctx, "ip", "", "rule", "add", "from", "10.218.0.9", "lookup", "main", "priority", "9100"); err != nil {
		t.Fatal(err)
	}
	ist, err := l.AnbieterAbgleichen(ctx, AnbieterSoll{Quellen: []netip.Addr{a, b, q}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ist.Regeln, []netip.Addr{q, a, b}) || ist.Link || ist.Route4 {
		t.Fatalf("%+v", ist)
	}
	rs, _ := regelnLesen(ctx, 4)
	for _, r := range rs {
		if r.Src == "10.218.0.9" {
			t.Fatal("fremde Regel nicht entfernt")
		}
	}
	// Idempotent: kein doppeltes Regelpaar.
	l.AnbieterAbgleichen(ctx, AnbieterSoll{Quellen: []netip.Addr{a, b, q}})
	rs, _ = regelnLesen(ctx, 4)
	n := 0
	for _, r := range rs {
		if r.Src == "10.218.0.5" {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("%d Regeln für 10.218.0.5", n)
	}
	// Ohne Verbindung: Pakete der Quelle sind unerreichbar, nie Hauptroute.
	r, _ := exec.CommandContext(ctx, "ip", "route", "get", "192.0.2.1", "from", "10.218.0.5").CombinedOutput()
	if !strings.Contains(string(r), "unreachable") && !strings.Contains(string(r), "Network is unreachable") {
		t.Fatalf("Route ohne Anbieter: %s", r)
	}
	ist, err = l.AnbieterAbgleichen(ctx, AnbieterSoll{})
	if err != nil || len(ist.Regeln) != 0 {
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
	if len(*dns) != 3 || len((*dns)[2].Adressen) != 0 {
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
