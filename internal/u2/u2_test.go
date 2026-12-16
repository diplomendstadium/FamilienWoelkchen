package u2

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/componentframe"
)

const policy = `Package files:
 100 /var/lib/dpkg/status
     release a=now
  -1 https://dl.cloudsmith.io/public/caddy/stable/deb/debian any-version/main amd64 Packages
     release o=cloudsmith/caddy/stable,a=any-version,n=any-version,l=source=none,c=main,b=amd64
     origin dl.cloudsmith.io
 500 mirror+file:/etc/apt/mirrors/debian-security.list trixie-security/main amd64 Packages
     release v=13,o=Debian,a=stable-security,n=trixie-security,l=Debian-Security,c=main,b=amd64
 500 mirror+file:/etc/apt/mirrors/debian.list trixie/main amd64 Packages
     release v=13.8,o=Debian,a=stable,n=trixie,l=Debian,c=main,b=amd64
Pinned packages:
     caddy -> 2.11.9 with priority 500
`

const fremd = ` 500 http://fremd.example/debian sid/main amd64 Packages
     release o=Fremd,a=unstable,n=sid,l=Fremd,c=main,b=amd64
     origin fremd.example
 500 http://deb.debian.org/debian trixie-backports/main amd64 Packages
     release o=Debian,a=stable-backports,n=trixie-backports,l=Debian Backports,c=main,b=amd64
     origin deb.debian.org
`

func rahmen(t *testing.T) componentframe.Frame {
	b, err := os.ReadFile("../../release/component-frame.json")
	if err != nil {
		t.Fatal(err)
	}
	var f componentframe.Frame
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestQuellen(t *testing.T) {
	f := rahmen(t)
	qs := ParsePolicy(policy)
	if len(qs) != 3 || qs[0].Site != "dl.cloudsmith.io" || qs[1].Label != "Debian-Security" || qs[2].Codename != "trixie" {
		t.Fatalf("%+v", qs)
	}
	if b := QuellenPruefen(qs, f); len(b) != 0 {
		t.Fatalf("erlaubte Quellen abgelehnt: %+v", b)
	}
	// Fremde Quelle und Backports werden erkannt.
	qs = ParsePolicy(fremd + policy)
	b := QuellenPruefen(qs, f)
	if len(b) != 2 || b[0].Grund != "quelle" {
		t.Fatalf("%+v", b)
	}
}

func TestTransaktion(t *testing.T) {
	f := rahmen(t)
	ok := `Inst login.defs [1:4.17.4-2] (1:4.17.4-2+deb13u1 Debian-Security:13/stable-security [all])
Inst caddy [2.11.9] (2.11.10 cloudsmith/caddy/stable:any-version/any-version [amd64])
Conf login.defs (1:4.17.4-2+deb13u1 Debian-Security:13/stable-security [all])`
	ps := ParseSimulation(ok)
	if len(ps) != 2 || ps[0].Neu != "1:4.17.4-2+deb13u1" || ps[1].Herkunft != "cloudsmith/caddy/stable:any-version/any-version" {
		t.Fatalf("%+v", ps)
	}
	if b := TransaktionPruefen(ps, f); len(b) != 0 {
		t.Fatalf("%+v", b)
	}
	schlecht := `Inst caddy [2.11.9] (3.0.0 cloudsmith/caddy/stable:any-version/any-version [amd64])
Inst unbound [1.22.0-2] (2:1.22.0 Fremd:1/sid [amd64])
Remv chrony [4.6.1-3]`
	b := TransaktionPruefen(ParseSimulation(schlecht), f)
	gruende := map[string]int{}
	for _, x := range b {
		gruende[x.Grund]++
	}
	// unbound 2:1.22.0 hat Epoche 2, aber Hauptversion 1 (erlaubt); caddy 3 nicht.
	if gruende["hauptversion"] != 1 || gruende["quelle"] != 1 || gruende["entfernung"] != 1 {
		t.Fatalf("%+v", b)
	}
	if Hauptversion("1:2.11.10-1") != "2" || Hauptversion("26.13.1-1nodesource1") != "26" {
		t.Fatal("Hauptversion")
	}
}

// Prosody meldet ohne Label und Version nur das Archiv „stable“; das gilt
// nur über die ausdrücklich eingetragenen Archive der Rahmenquelle.
func TestHerkunftProsody(t *testing.T) {
	f := componentframe.Frame{APTSources: []componentframe.APTSource{{ID: "prosody", URI: "https://packages.prosody.im/debian/",
		Suites: []string{"trixie"}, Archives: []string{"stable"}, Components: []string{"main"}, Packages: []string{"prosody"}}}}
	for h, want := range map[string]bool{"stable": true, "Prosody:trixie/stable": true, "trixie": false, "andere:stable-x": false, "": false} {
		if herkunftErlaubt(h, f) != want {
			t.Errorf("%q: %v", h, !want)
		}
	}
	ohne := componentframe.Frame{APTSources: []componentframe.APTSource{{ID: "x", Suites: []string{"stable"}}}}
	if herkunftErlaubt("stable", ohne) {
		t.Error("nacktes Archiv ohne Archives-Eintrag angenommen")
	}
}
