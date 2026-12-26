package preflight

import (
	"bytes"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/miekg/dns"
)

func TestIsPublic(t *testing.T) {
	for s, want := range map[string]bool{
		"203.0.114.1": true, "94.130.1.2": true, "10.0.2.15": false, "192.168.1.1": false,
		"100.64.0.1": false, "198.51.100.10": false, "192.0.2.1": false, "127.0.0.1": false,
		"2a01:4f8::1": true, "2001:db8::1": false, "fe80::1": false, "fd00::1": false, "::1": false,
	} {
		if got := IsPublic(netip.MustParseAddr(s)); got != want {
			t.Errorf("IsPublic(%s) = %v, erwartet %v", s, got, want)
		}
	}
}

func TestValidDomain(t *testing.T) {
	for d, want := range map[string]bool{
		"familie.de": true, "a-b.example.org": true, "Familie.de": false, "familie": false,
		"familie.de.": false, "-x.de": false, "x_y.de": false, "": false, "https://x.de": false,
	} {
		if ValidDomain(d) != want {
			t.Errorf("ValidDomain(%q) != %v", d, want)
		}
	}
}

func caa(tag, val string) *dns.CAA { return &dns.CAA{Tag: tag, Value: val} }

func TestCAAAllows(t *testing.T) {
	le := "letsencrypt.org"
	cases := []struct {
		set  []*dns.CAA
		want bool
	}{
		{nil, true},
		{[]*dns.CAA{caa("issue", "letsencrypt.org")}, true},
		{[]*dns.CAA{caa("issue", "LetsEncrypt.org; validationmethods=tls-alpn-01,dns-01")}, true},
		{[]*dns.CAA{caa("issue", "letsencrypt.org; validationmethods=http-01")}, false},
		{[]*dns.CAA{caa("issue", "letsencrypt.org; accounturi=https://x/acct/1")}, false},
		{[]*dns.CAA{caa("issue", "sectigo.com")}, false},
		{[]*dns.CAA{caa("issue", ";")}, false},
		{[]*dns.CAA{caa("iodef", "mailto:a@b.de")}, true},
		{[]*dns.CAA{caa("issuewild", "sectigo.com")}, true},
		{[]*dns.CAA{{Flag: 128, Tag: "unbekannt", Value: "x"}}, false},
	}
	for i, c := range cases {
		if got, _ := caaAllows(c.set, le); got != c.want {
			t.Errorf("Fall %d: %v, erwartet %v", i, got, c.want)
		}
	}
}

func TestParseAptSources(t *testing.T) {
	deb822 := "Types: deb deb-src\nURIs: mirror+file:///etc/apt/mirrors/debian.list\nSuites: trixie trixie-updates trixie-backports\nComponents: main\nSigned-By: /usr/share/keyrings/debian-archive-keyring.gpg\n\nTypes: deb\nURIs: https://x/\nSuites: bookworm\nEnabled: no\n"
	e := parseAptSources("debian.sources", []byte(deb822))
	if len(e) != 1 || len(e[0].suites) != 3 || e[0].signedBy == "" {
		t.Fatalf("deb822: %+v", e)
	}
	list := "deb [arch=amd64 signed-by=/etc/apt/keyrings/docker.gpg] https://download.docker.com/linux/debian trixie stable\n# deb http://x trixie main\ndeb http://deb.debian.org/debian trixie main\n"
	e = parseAptSources("docker.list", []byte(list))
	if len(e) != 2 || e[0].signedBy != "/etc/apt/keyrings/docker.gpg" || e[0].suites[0] != "trixie" {
		t.Fatalf("list: %+v", e)
	}
}

func TestKernelAtLeast(t *testing.T) {
	if !kernelAtLeast("6.12.118+deb13-cloud-amd64", 6, 1) || kernelAtLeast("5.10.0-30-amd64", 6, 1) || !kernelAtLeast("7.0", 6, 1) {
		t.Fatal("Kernelvergleich falsch")
	}
}

func TestParseProcAddr(t *testing.T) {
	ap, ok := parseProcAddr("0100007F:0035")
	if !ok || ap.String() != "127.0.0.1:53" {
		t.Fatalf("%v %v", ap, ok)
	}
	ap, ok = parseProcAddr("00000000000000000000000001000000:01BB")
	if !ok || ap.String() != "[::1]:443" {
		t.Fatalf("%v %v", ap, ok)
	}
}

func TestPlattenplan(t *testing.T) {
	alt := NextcloudVolume
	t.Cleanup(func() { NextcloudVolume = alt })
	NextcloudVolume = filepath.Join(t.TempDir(), "daten.img")
	alle := map[string]bool{"etherpad": true, "torfreigaben": true, "xmpp": true}
	// Erstinstallation: Plan der Wahl mit Nextcloud-Mindestgröße. Ein
	// 25-GB-Server (etwa 22 GiB frei) muss mit allen Komponenten passen, ein
	// 20-GB-Server (etwa 17 GiB frei) nicht.
	need, besteht := PlattenBedarf(Inputs{Wahl: alle, Nextcloud: true})
	if besteht || need != bedarf.Erstinstallation(alle, bedarf.NextcloudMin) {
		t.Fatalf("Erstinstallation: %d %v", need, besteht)
	}
	if need > 22<<30 || need < 17<<30 {
		t.Fatalf("Plattenplan %d außerhalb des erwarteten Bereichs", need)
	}
	if ohne, _ := PlattenBedarf(Inputs{}); ohne != need-3*bedarf.VolumeKlein-bedarf.NextcloudMin {
		t.Fatalf("ohne Komponenten %d", ohne)
	}
	// Bestehende Installation ohne Nextcloud: Rest und fehlende Volumes; eine
	// nachträgliche Wahl von Nextcloud braucht Mindestvolume und Code.
	if n, b := PlattenBedarf(Inputs{Installed: true, Wahl: alle, VolumesVorhanden: alle}); !b || n != bedarf.Rest() {
		t.Fatalf("ohne Nextcloud bestehend: %d %v", n, b)
	}
	if n, _ := PlattenBedarf(Inputs{Installed: true, Nextcloud: true, Wahl: alle, VolumesVorhanden: alle}); n != bedarf.Rest()+bedarf.NextcloudNachtraeglich()+bedarf.Spielraum {
		t.Fatalf("Nextcloud nachträglich: %d", n)
	}
	// Bestehende Installation: Rest plus die noch fehlenden Volumes.
	if err := os.WriteFile(NextcloudVolume, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	need, besteht = PlattenBedarf(Inputs{Wahl: alle, Nextcloud: true, VolumesVorhanden: map[string]bool{"etherpad": true}})
	if !besteht || need != bedarf.Rest()+2*bedarf.VolumeKlein+bedarf.Spielraum {
		t.Fatalf("bestehend: %d %v", need, besteht)
	}
	if need, _ = PlattenBedarf(Inputs{Wahl: alle, Nextcloud: true, VolumesVorhanden: map[string]bool{"etherpad": true, "torfreigaben": true, "xmpp": true}}); need != bedarf.Rest() {
		t.Fatalf("alle vorhanden: %d", need)
	}
}

// Ein bestehender Server ohne neue Speicherbereiche (Update, Reparatur) braucht
// nur die harte Untergrenze; der Plan bleibt eine Warnung. Vorfall v2.7.
func TestPlatzBestehend(t *testing.T) {
	alt := NextcloudVolume
	t.Cleanup(func() { NextcloudVolume = alt })
	NextcloudVolume = filepath.Join(t.TempDir(), "daten.img")
	if err := os.WriteFile(NextcloudVolume, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	alle := map[string]bool{"etherpad": true, "torfreigaben": true, "xmpp": true}
	voll := Inputs{Nextcloud: true, Installed: true, Wahl: alle, VolumesVorhanden: alle}
	neu := voll
	neu.VolumesVorhanden = map[string]bool{"etherpad": true, "torfreigaben": true}
	bestaetigt := neu
	bestaetigt.PlanUnterschreiten = true
	rueck := voll
	rueck.Ruecknahme = true
	for _, f := range []struct {
		name string
		in   Inputs
		frei uint64
		soll Status
	}{
		{"Plan erfüllt", voll, bedarf.Rest(), OK},
		{"7 GiB frei", voll, 7 << 30, Warnung},
		{"Untergrenze", voll, bedarf.HarteUntergrenze, Warnung},
		{"unter der Untergrenze", voll, bedarf.HarteUntergrenze - 1, Fehler},
		{"Rücknahme unter der Untergrenze", rueck, 1 << 30, Warnung},
		{"neuer Speicherbereich", neu, 7 << 30, Fehler},
		{"neuer Speicherbereich, bestätigt", bestaetigt, 7 << 30, Warnung},
		{"Erstinstallation", Inputs{Wahl: alle, VolumesVorhanden: nil}, 7 << 30, Fehler},
	} {
		if f.name == "Erstinstallation" {
			NextcloudVolume += ".fehlt"
		}
		r := &runner{in: f.in, rep: &Report{}}
		r.platzBewerten("/var/lib", f.frei)
		if len(r.rep.Results) != 1 || r.rep.Results[0].Status != f.soll {
			t.Errorf("%s: %+v", f.name, r.rep.Results)
		}
	}
}

func TestRAMText(t *testing.T) {
	// 4-GB-Server: alle Komponenten. 2-GB-Server: Text folgt der Regel des
	// Installers und nennt, was hineinpasst (F-02).
	if s := ramText(3900 << 20); !strings.Contains(s, "alle Komponenten wählbar") {
		t.Fatal(s)
	}
	s := ramText(1900 << 20)
	if strings.Contains(s, "alle Komponenten wählbar") || !strings.Contains(s, "Wählbar ist etwa") {
		t.Fatal(s)
	}
	t.Log(s)
}

func TestReportPrintAndExit(t *testing.T) {
	r := &Report{RecheckCommand: "familienwoelkchen install --check"}
	r.add(Result{Status: OK, Bereich: "A", Voraussetzung: "x"})
	r.add(Result{Status: Warnung, Code: "PF_SMTP_AUSGEHEND", Bereich: "B", Voraussetzung: "Port 25", Soll: "s", Abhilfe: []string{"a"}})
	if r.Failed() {
		t.Fatal("Warnung darf nicht als Fehler zählen")
	}
	r.add(Result{Status: Fehler, Code: "PF_DNS_FEHLT", Bereich: "B", Voraussetzung: "A-Eintrag", Beobachtet: "NX", Soll: "s", Abhilfe: []string{"a", "b"}})
	if !r.Failed() {
		t.Fatal("Fehler nicht erkannt")
	}
	var b bytes.Buffer
	r.Print(&b)
	out := b.String()
	for _, want := range []string{"PF_DNS_FEHLT", "Beobachtet: NX", "Erforderlich: s", "2. b", "NICHT bestanden", "keine dauerhaften Änderungen", "familienwoelkchen install --check"} {
		if !strings.Contains(out, want) {
			t.Errorf("Ausgabe ohne %q:\n%s", want, out)
		}
	}
}

func TestLookupCNAMEChain(t *testing.T) {
	// Kleiner DNS-Server: vpn → ziel → A, dazu eine Schleife.
	mux := dns.NewServeMux()
	mux.HandleFunc(".", func(w dns.ResponseWriter, r *dns.Msg) {
		m := new(dns.Msg)
		m.SetReply(r)
		q := r.Question[0]
		rr := func(s string) dns.RR { x, _ := dns.NewRR(s); return x }
		switch q.Name {
		case "vpn.x.test.":
			m.Answer = []dns.RR{rr("vpn.x.test. 30 IN CNAME ziel.x.test."), rr("ziel.x.test. 30 IN A 192.0.2.10")}
		case "kette.x.test.":
			m.Answer = []dns.RR{rr("kette.x.test. 30 IN CNAME mitte.x.test.")}
		case "mitte.x.test.":
			m.Answer = []dns.RR{rr("mitte.x.test. 30 IN A 192.0.2.11")}
		case "loop.x.test.":
			m.Answer = []dns.RR{rr("loop.x.test. 30 IN CNAME loop2.x.test."), rr("loop2.x.test. 30 IN CNAME loop.x.test.")}
		default:
			m.Rcode = dns.RcodeNameError
		}
		w.WriteMsg(m)
	})
	srv := &dns.Server{Addr: "127.0.0.1:0", Net: "udp", Handler: mux}
	ready := make(chan struct{})
	srv.NotifyStartedFunc = func() { close(ready) }
	go srv.ListenAndServe()
	<-ready
	defer srv.Shutdown()
	r := NewResolver(srv.PacketConn.LocalAddr().String())
	ctx := t.Context()
	got, chain, err := r.lookup(ctx, "vpn.x.test", dns.TypeA)
	if err != nil || len(got) != 1 || got[0].String() != "192.0.2.10" || len(chain) != 1 {
		t.Fatalf("vpn: %v %v %v", got, chain, err)
	}
	got, chain, err = r.lookup(ctx, "kette.x.test", dns.TypeA)
	if err != nil || len(got) != 1 || got[0].String() != "192.0.2.11" || chain[0] != "mitte.x.test" {
		t.Fatalf("kette: %v %v %v", got, chain, err)
	}
	if _, _, err = r.lookup(ctx, "loop.x.test", dns.TypeA); err != errCNAMELoop {
		t.Fatalf("Schleife nicht erkannt: %v", err)
	}
	if _, _, err = r.lookup(ctx, "fehlt.x.test", dns.TypeA); err != errNX {
		t.Fatalf("NXDOMAIN nicht erkannt: %v", err)
	}
}

// Ein Fehler und seine Folgen werden getrennt gezählt (Prüfung v2.6, N02).
func TestReportSchluss(t *testing.T) {
	r := &Report{}
	r.add(Result{Status: Fehler, Code: "PF_NET_IPV4", Voraussetzung: "Öffentliche IPv4"})
	for i := 0; i < 5; i++ {
		r.add(Result{Status: NichtGeprueft, Code: "PF_NICHT_GEPRUEFT", Voraussetzung: "x"})
	}
	want := "Vorprüfung NICHT bestanden: Eine zwingende Voraussetzung fehlt. 5 weitere Prüfungen stehen deshalb noch aus.\nZuerst beheben: Öffentliche IPv4 (Code PF_NET_IPV4)."
	if s := r.Schluss(); s != want {
		t.Errorf("%q", s)
	}
	if z := r.Zaehler(); z != "1 Fehler, 5 noch nicht geprüft, 0 Warnungen" {
		t.Error(z)
	}
	nur := &Report{}
	nur.add(Result{Status: NichtGeprueft})
	if !nur.Failed() || !strings.Contains(nur.Schluss(), "nicht bestanden") && !strings.Contains(nur.Schluss(), "NICHT bestanden") {
		t.Error("ungeprüft muss blockieren")
	}
	r.add(Result{Status: Fehler, Code: "PF_X", Voraussetzung: "y"})
	r.add(Result{Status: Warnung})
	if s := r.Schluss(); !strings.Contains(s, "2 zwingende Voraussetzungen fehlen.") || !strings.Contains(s, "1 Warnung(en)") || !strings.Contains(s, "PF_NET_IPV4") {
		t.Error(s)
	}
}
