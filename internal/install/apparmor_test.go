package install

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Jede Unit mit eigenem Dienstkonto, die aus der eigenen Programmdatei läuft,
// bekommt ein Profil; die Units nennen es mit AppArmorProfile=.
func TestAppArmorProfileUndUnits(t *testing.T) {
	units := map[string]string{
		"dns.service": "dns", "maild.service": "maild", "monitor.service": "monitor",
		"protokoll.service": "protokoll", "vpn.service": "vpn", "verwaltung@.service": "verwaltung-%i",
		"lernen.service": "lernen", "torablage.service": "torablage", "toronion.service": "toronion", "ortung.service": "ortung",
		"xmpp.service": "xmpp", "xmpppin.service": "xmpppin",
	}
	for f, name := range units {
		if !strings.Contains(string(file(f)), "\nAppArmorProfile="+AppArmorPrefix+name+"\n") {
			t.Errorf("%s: AppArmorProfile=%s%s fehlt", f, AppArmorPrefix, name)
		}
	}
	if n := len(AppArmorUnits()); n != 16 {
		t.Fatalf("%d Profile, erwartet 16", n)
	}
	for _, p := range alleAppArmorProfile() {
		txt := p.text()
		for _, muss := range []string{"profile " + AppArmorPrefix + p.Name + " flags=(enforce) {", "deny ptrace,", "/run/familienwoelkchen/broker.sock rw,"} {
			if !strings.Contains(txt, muss) && !(p.OhneGo && strings.Contains(muss, "broker")) {
				t.Errorf("%s: %q fehlt", p.Name, muss)
			}
		}
		// Prosody kommt nie an den Broker oder das eigene Programm.
		if p.OhneGo && (strings.Contains(txt, "broker.sock") || strings.Contains(txt, "/usr/local/sbin/familienwoelkchen")) {
			t.Errorf("%s: Zugriff auf Broker oder Programm", p.Name)
		}
		// Dienste mit eigenem lokalrpc-Socket bestimmen das Konto des
		// Aufrufers über /etc/passwd (direkt oder über die Nameservice-Abstraktion).
		if slices.Contains([]string{"dns", "maild", "vpn", "lernen", "torablage"}, p.Name) &&
			!strings.Contains(txt, "/etc/passwd r,") && !strings.Contains(txt, "abstractions/nameservice") {
			t.Errorf("%s: /etc/passwd nicht lesbar, Aufrufer nicht feststellbar", p.Name)
		}
		// Keine Schreibrechte auf Programm, Konfiguration außerhalb der eigenen
		// Bereiche oder Ausführungsrechte für fremde Programme.
		for _, z := range strings.Split(txt, "\n") {
			z = strings.TrimSpace(z)
			if strings.HasPrefix(z, "/usr/") && strings.ContainsAny(strings.Fields(z)[1], "wa") {
				t.Errorf("%s: Schreibrecht unter /usr: %s", p.Name, z)
			}
			f := strings.Fields(z)
			if len(f) != 2 || !strings.HasPrefix(f[0], "/") || !strings.ContainsAny(f[1], "xuUpPiIcC") || f[0] == "/usr/local/sbin/familienwoelkchen" {
				continue
			}
			// Nur der VPN-Dienst startet Hilfsprogramme, und nur unter seinem
			// eigenen Profil (ix).
			if p.Name != "vpn" || !slices.Contains(vpnProgramme, f[0]) || f[1] != "ix," {
				t.Errorf("%s: Ausführungsrecht: %s", p.Name, z)
			}
		}
	}
}

// Wenn apparmor_parser vorhanden ist, müssen sich alle Profile übersetzen
// lassen (ohne sie in den Kernel zu laden).
func TestAppArmorProfileUebersetzbar(t *testing.T) {
	parser, err := exec.LookPath("apparmor_parser")
	if err != nil {
		if _, err = os.Stat("/usr/sbin/apparmor_parser"); err != nil {
			t.Skip("apparmor_parser nicht vorhanden")
		}
		parser = "/usr/sbin/apparmor_parser"
	}
	dir := t.TempDir()
	for _, p := range alleAppArmorProfile() {
		f := filepath.Join(dir, p.Name)
		if err := os.WriteFile(f, []byte(p.text()), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command(parser, "--skip-kernel-load", "--skip-cache", "--quiet", f).CombinedOutput(); err != nil {
			t.Errorf("%s: %v\n%s", p.Name, err, out)
		}
	}
}
