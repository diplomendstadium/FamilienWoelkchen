package install

import (
	"strings"
	"testing"
)

// T03: Jeder Debian-Dienst mit Drop-in hat eine Speichergrenze; die
// Namensabbildung von dienstGrenzen findet die Vorlage.
func TestDienstGrenzenVorlagen(t *testing.T) {
	for _, name := range []string{"mariadb", "valkey", "unbound", "dovecot", "postfix"} {
		b := string(file("grenzen-" + name + ".conf"))
		if !strings.Contains(b, "[Service]") || !strings.Contains(b, "MemoryMax=") || !strings.Contains(b, "MemoryHigh=") {
			t.Errorf("grenzen-%s.conf ohne Speichergrenze", name)
		}
	}
	for _, u := range []string{"valkey-server.service", "mariadb.service", "unbound.service"} {
		name := strings.TrimSuffix(strings.TrimSuffix(u, ".service"), "-server")
		if len(file("grenzen-"+name+".conf")) == 0 {
			t.Errorf("%s: Vorlage fehlt", u)
		}
	}
	if !strings.Contains(string(file("caddy-override.conf")), "Restart=on-failure") {
		t.Error("Caddy startet nach einem Absturz nicht neu")
	}
}
