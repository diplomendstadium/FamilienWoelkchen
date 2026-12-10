package install

import (
	"bytes"
	"strings"
	"testing"
)

// T55: IPv6 nachträglich umschalten – nur im Terminal mit Rückfragen, nie
// aus Update oder Adminbereich; --check zeigt den Weg ohne Rückfrage.
func TestIPv6Umschalten(t *testing.T) {
	neu := func(ipv6 bool, o Options, eingabe string) (*installer, *bytes.Buffer) {
		var out bytes.Buffer
		o.Out, o.In = &out, strings.NewReader(eingabe)
		st := &State{Version: "1.4.0", Inputs: StoredInputs{Domain: "familie.test", IPv4: "198.51.100.10", UseIPv6: ipv6, Etherpad: true, DNSFilter: true, Tor: true, SSHPort: 22}}
		return &installer{opt: o, st: st, out: &out}, &out
	}
	// Einschalten im Terminal mit „ja“.
	in, out := neu(false, Options{IPv6: "ja"}, "ja\n")
	if code := in.resolveInputs(); code != 0 || !in.ipv6Wechsel || in.opt.IPv6 != "ja" {
		t.Fatalf("Einschalten: %d %v\n%s", code, in.ipv6Wechsel, out)
	}
	for _, want := range []string{"AAAA-Eintrag", "v6check.familie.test", "PTR", "zweiten SSH-Verbindung"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("Hinweis ohne %q", want)
		}
	}
	in.st.Steps = map[string]string{"freigabe": "erledigt"}
	if c := in.recheckCommand(); c != "familienwoelkchen install --check --ipv6 ja" {
		t.Errorf("Wiederholung: %q", c)
	}
	// Abbruch mit „nein“: nichts verändert.
	in, out = neu(false, Options{IPv6: "ja"}, "nein\n")
	if code := in.resolveInputs(); code != ExitUsage || !strings.Contains(out.String(), "nichts verändert") {
		t.Errorf("Abbruch: %d\n%s", code, out)
	}
	// Ausschalten verlangt das Entfernen der AAAA-Einträge.
	in, out = neu(true, Options{IPv6: "nein"}, "ja\n")
	if code := in.resolveInputs(); code != 0 || in.opt.IPv6 != "nein" || !strings.Contains(out.String(), "AAAA-Einträge") {
		t.Errorf("Ausschalten: %d\n%s", code, out)
	}
	// Vorprüfung ohne Rückfrage, auch ohne Terminal.
	in, _ = neu(false, Options{IPv6: "ja", CheckOnly: true, NonInteractive: true}, "")
	if code := in.resolveInputs(); code != 0 {
		t.Errorf("--check: %d", code)
	}
	// Nie unbeaufsichtigt: Update, Adminbereich, --nicht-interaktiv.
	for _, o := range []Options{
		{IPv6: "ja", Update: true, NonInteractive: true},
		{IPv6: "ja", OhneNetzaenderung: true, NonInteractive: true},
		{IPv6: "ja", NonInteractive: true},
	} {
		in, out = neu(false, o, "ja\n")
		if code := in.resolveInputs(); code != ExitUsage || in.ipv6Wechsel || !strings.Contains(out.String(), "nur im Terminal") {
			t.Errorf("%+v angenommen: %d\n%s", o, code, out)
		}
	}
	// Unsinnige Werte und unveränderte Wahl.
	in, _ = neu(false, Options{IPv6: "vielleicht"}, "ja\n")
	if code := in.resolveInputs(); code != ExitUsage {
		t.Errorf("ungültiger Wert: %d", code)
	}
	in, _ = neu(true, Options{IPv6: "ja"}, "")
	if code := in.resolveInputs(); code != 0 || in.ipv6Wechsel {
		t.Errorf("gleiche Wahl als Wechsel: %d", code)
	}
}

// T54: pad. gilt in der Vorprüfung als neu, bis Etherpad eingerichtet und sein
// Zertifikat geholt ist – auch nach einer Installation ohne Etherpad, die den
// Schritt „etherpad“ als erledigt führt, und nach einer abgebrochenen Wiederwahl.
func TestPadNeu(t *testing.T) {
	alt := etherpadEingerichtet
	t.Cleanup(func() { etherpadEingerichtet = alt })
	fertig := map[string]string{"etherpad": "erledigt", "https": "erledigt"}
	mit := &State{Steps: fertig}
	mit.Inputs.Etherpad = true
	ohne := &State{Steps: fertig}
	for _, c := range []struct {
		name         string
		st           *State
		opt          Options
		eingerichtet bool
		neu          bool
	}{
		{"Erstinstallation", nil, Options{}, false, false},
		{"bisher ohne Etherpad", ohne, Options{}, false, true},
		{"abgebrochene Wiederwahl", mit, Options{}, false, true},
		{"eingerichtet", mit, Options{}, true, false},
		{"Abwahl", mit, Options{NoEtherpad: true}, false, false},
		{"HTTPS-Schritt offen", &State{Steps: map[string]string{"etherpad": "erledigt", "https": "fehlgeschlagen"}, Inputs: mit.Inputs}, Options{}, true, true},
	} {
		etherpadEingerichtet = func() bool { return c.eingerichtet }
		if got := padNeu(c.st, c.opt); got != c.neu {
			t.Errorf("%s: padNeu = %v, erwartet %v", c.name, got, c.neu)
		}
	}
}
