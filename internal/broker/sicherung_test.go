package broker

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
)

// Die Seite „Sicherung“ zeigt Umzug und Optionen der Neuinstallation; nur der
// Adminbereich und root fragen sie ab.
func TestStatusSicherung(t *testing.T) {
	betriebUmgebung(t)
	alt, altDir, altTor, altX := sicherung.UmzugPfad, archivDir, TorDateienWahlPfad, XMPPWahlPfad
	dir := t.TempDir()
	sicherung.UmzugPfad, archivDir = filepath.Join(dir, "umzug.json"), dir
	TorDateienWahlPfad, XMPPWahlPfad = filepath.Join(dir, "tor.json"), filepath.Join(dir, "xmpp.json")
	t.Cleanup(func() { sicherung.UmzugPfad, archivDir, TorDateienWahlPfad, XMPPWahlPfad = alt, altDir, altTor, altX })
	os.WriteFile(InstallState, []byte(`{"phase":"fertig","eingaben":{"domain":"familie.test","ipv6_aktiv":true,"dnsfilter":true}}`), 0o600)
	os.WriteFile(XMPPWahlPfad, []byte(`{"gewaehlt":true}`), 0o600)
	lies := func() map[string]any {
		t.Helper()
		r := call(t, "fw-admin", "status.sicherung", nil)
		b, _ := json.Marshal(r)
		var o struct {
			Daten map[string]any `json:"daten"`
		}
		if !r.OK || json.Unmarshal(b, &o) != nil {
			t.Fatalf("%s", b)
		}
		return o.Daten
	}
	d := lies()
	opt, _ := d["neuinstallation"].(string)
	if !strings.HasPrefix(opt, "--domain familie.test --ipv6 ja --komponenten ") || !strings.HasSuffix(opt, "dnsfilter,xmpp") || d["umzug"] != nil {
		t.Errorf("%v / %v", d["neuinstallation"], d["umzug"])
	}
	if w, _ := json.Marshal(d["weitere"]); !strings.Contains(string(w), "XMPP") {
		t.Errorf("%s", w)
	}
	if err := sicherung.SchreibeUmzug(sicherung.UmzugStand{Seit: 9, Fertig: true, Warteschlange: 3}); err != nil {
		t.Fatal(err)
	}
	if u, _ := lies()["umzug"].(map[string]any); u["warteschlange"] != 3.0 || u["fertig"] != true {
		t.Errorf("%v", u)
	}
	if r := call(t, "fw-admin", "job.starten", map[string]string{"art": sicherung.UmzugEndeJob}); !r.OK {
		t.Errorf("Umzug abbrechen: %+v", r)
	}
	for _, c := range []string{"fw-mail", "fw-vpn", "fw-tordateien"} {
		if r := call(t, c, "status.sicherung", nil); r.Code != CodeForbidden {
			t.Errorf("%s: %+v", c, r)
		}
		if r := call(t, c, "job.starten", map[string]string{"art": sicherung.UmzugEndeJob}); r.Code != CodeForbidden {
			t.Errorf("%s bricht den Umzug ab: %+v", c, r)
		}
	}
	if r := call(t, "fw-admin", "sicherung.auswahl", map[string]string{"nextcloud": "aus"}); !r.OK || lies()["nextcloud"] != false {
		t.Errorf("Auswahl: %+v", r)
	}
}
