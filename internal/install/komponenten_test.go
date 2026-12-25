package install

import (
	"bytes"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/preflight"
)

func TestLiesKomponenten(t *testing.T) {
	w, err := LiesKomponenten(" Etherpad,tor ")
	if err != nil || !w["etherpad"] || !w["tor"] || w["lernspiele"] || w["dnsfilter"] {
		t.Fatal(w, err)
	}
	if w, err := LiesKomponenten("keine"); err != nil || KomponentenText(w) != "keine" {
		t.Fatal(w, err)
	}
	for _, falsch := range []string{"", "etherpad,etherpad", "chat", "etherpad,,tor"} {
		if _, err := LiesKomponenten(falsch); err == nil {
			t.Errorf("%q angenommen", falsch)
		}
	}
	alle, _ := LiesKomponenten(KomponentenIDs())
	if KomponentenText(alle) != KomponentenIDs() {
		t.Error(KomponentenText(alle))
	}
}

// Alle Komponenten außer XMPP passen in die 2-GB-Auswahl (MemTotal etwa
// 1,9 GiB); mit XMPP muss dort eine andere große Komponente weichen. 1,5 GiB
// reichen nicht für alle.
func TestRAMPasst(t *testing.T) {
	alle, _ := LiesKomponenten(KomponentenIDs())
	keine, _ := LiesKomponenten("keine")
	ohneXMPP, _ := LiesKomponenten("etherpad,lernspiele,dnsfilter,tor,torfreigaben")
	if b, v, ok := RAMPasst(ohneXMPP, 1945<<20); !ok {
		t.Errorf("2 GB: Bedarf %d, vorhanden %d", b, v)
	}
	if _, _, ok := RAMPasst(alle, 1945<<20); ok {
		t.Error("2 GB passt für alle samt XMPP (SPEC.md 3.3.1 anpassen)")
	}
	ohnePads, _ := LiesKomponenten("lernspiele,dnsfilter,tor,torfreigaben,xmpp")
	if b, v, ok := RAMPasst(ohnePads, 1945<<20); !ok {
		t.Errorf("2 GB mit XMPP ohne Etherpad: Bedarf %d, vorhanden %d", b, v)
	}
	if _, _, ok := RAMPasst(alle, 3890<<20); !ok {
		t.Error("4 GB passt nicht")
	}
	if _, _, ok := RAMPasst(alle, 1536<<20); ok {
		t.Error("1,5 GiB passt für alle")
	}
	if _, _, ok := RAMPasst(keine, 1536<<20); !ok {
		t.Error("ohne Komponenten passt 1,5 GiB nicht")
	}
	if RAMBedarf(alle, preflight.ProfilStandard) <= RAMBedarf(alle, preflight.ProfilKlein) {
		t.Error("Standardprofil nicht größer")
	}
}

func komponentenInstaller(eingabe string, o Options) (*installer, *bytes.Buffer) {
	var out bytes.Buffer
	o.In, o.Domain = strings.NewReader(eingabe), "familie.test"
	return &installer{opt: o, out: &out}, &out
}

func TestWaehleKomponentenInteraktiv(t *testing.T) {
	// Leere Antwort und Unsinn werden wiederholt; keine Vorgabe.
	in, out := komponentenInstaller("\nvielleicht\nja\nja\nnein\nja\nnein\nnein\nnein\nnein\nja\n", Options{})
	if code := in.waehleKomponenten(); code != 0 {
		t.Fatal(code, out.String())
	}
	o := in.opt
	if o.NoEtherpad || !o.NoLernspiele || o.NoDNSFilter || !o.NoTor || !o.NoTorFreigaben || !o.NoXMPP || !o.NoGPS || o.NoNextcloud || o.Komponenten != "nextcloud,etherpad,dnsfilter" {
		t.Fatalf("%+v", o)
	}
	for _, want := range []string{"cloud.familie.test", "pad.familie.test", "lernen.familie.test", "Arbeitsspeicher: etwa", "Bitte „ja“ oder „nein“", "Zusammenfassung", "Immer dabei"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("Ausgabe ohne %q", want)
		}
	}
	// Bestätigung verneint, neu wählen verneint: Abbruch ohne Änderung.
	in, out = komponentenInstaller("ja\nja\nja\nja\nja\nja\nja\nja\nnein\nnein\n", Options{})
	if code := in.waehleKomponenten(); code != ExitUsage || !strings.Contains(out.String(), "nichts verändert") {
		t.Fatal(code, out.String())
	}
	// Ende der Eingabe gilt als nein.
	in, _ = komponentenInstaller("ja\n", Options{})
	if code := in.waehleKomponenten(); code != ExitUsage {
		t.Fatal(code)
	}
}

func TestWaehleKomponentenOhneTerminal(t *testing.T) {
	in, out := komponentenInstaller("", Options{NonInteractive: true})
	if code := in.waehleKomponenten(); code != ExitUsage || !strings.Contains(out.String(), "--komponenten") {
		t.Fatal(code, out.String())
	}
	in, _ = komponentenInstaller("", Options{NonInteractive: true, Komponenten: "tor,lernspiele"})
	if code := in.waehleKomponenten(); code != 0 || !in.opt.NoEtherpad || in.opt.NoTor || in.opt.NoLernspiele || !in.opt.NoDNSFilter || !in.opt.NoNextcloud {
		t.Fatalf("%d %+v", code, in.opt)
	}
	in, _ = komponentenInstaller("", Options{NonInteractive: true, Komponenten: "pads"})
	if code := in.waehleKomponenten(); code != ExitUsage {
		t.Fatal(code)
	}
	if c := in.recheckCommand(); !strings.Contains(c, "--komponenten") {
		t.Error(c)
	}
}

// Auf einer bestehenden Installation wählt der Adminbereich.
func TestKomponentenNurBeiErstinstallation(t *testing.T) {
	var out bytes.Buffer
	st := &State{Steps: map[string]string{"zugaenge": "erledigt"}, Inputs: StoredInputs{Domain: "familie.test", Etherpad: true, DNSFilter: true, Tor: true}}
	in := &installer{opt: Options{Komponenten: "keine"}, st: st, out: &out}
	if code := in.resolveInputs(); code != ExitUsage || !strings.Contains(out.String(), "Adminbereich") {
		t.Fatal(code, out.String())
	}
}

// Eine abgebrochene Erstinstallation setzt mit demselben Aufruf fort, auch mit
// --komponenten (SPEC.md 9.3).
func TestKomponentenBeimFortsetzen(t *testing.T) {
	var out bytes.Buffer
	st := &State{Steps: map[string]string{"pakete": "erledigt"}, Inputs: StoredInputs{Domain: "familie.test", Etherpad: true, DNSFilter: true, Tor: true}}
	in := &installer{opt: Options{Komponenten: "nextcloud,etherpad,dnsfilter,tor,xmpp"}, st: st, out: &out}
	if code := in.resolveInputs(); code != 0 || in.opt.NoXMPP || !in.opt.NoTorFreigaben || in.opt.NoEtherpad || in.opt.NoNextcloud {
		t.Fatalf("%d %+v %s", code, in.opt, out.String())
	}
	// Ohne Nextcloud begonnen: Die Fortsetzung bleibt ohne; eine Wahl über
	// --komponenten, die sie nachträglich abwählt, lehnt der Installer ab.
	ohne := &State{Steps: map[string]string{"pakete": "erledigt"}, Inputs: StoredInputs{Domain: "familie.test", OhneNextcloud: true}}
	in = &installer{opt: Options{Komponenten: "xmpp"}, st: ohne, out: &out}
	if code := in.resolveInputs(); code != 0 || !in.opt.NoNextcloud {
		t.Fatalf("ohne Nextcloud fortgesetzt: %d %+v", code, in.opt)
	}
	in = &installer{opt: Options{MitNextcloud: true}, st: ohne, out: &out}
	if code := in.resolveInputs(); code != 0 || in.opt.NoNextcloud {
		t.Fatalf("nachträglich gewählt: %d %+v", code, in.opt)
	}
	in = &installer{opt: Options{Komponenten: "xmpp"}, st: st, out: &out}
	if code := in.resolveInputs(); code != ExitUsage || !strings.Contains(out.String(), "Nextcloud wird im Adminbereich") {
		t.Fatalf("Abwahl beim Fortsetzen: %d", code)
	}
	in = &installer{opt: Options{Komponenten: "pads"}, st: st, out: &out}
	if code := in.resolveInputs(); code != ExitUsage {
		t.Fatal(code)
	}
}
