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

// S0 E-C9 A: die 2-GB-Auswahl hat vier PHP-Worker und 64 MiB Opcache; das
// Standardprofil bleibt bei der Vorlage. Die Ersetzung muss die Vorlage treffen.
func TestProfilVorlagen(t *testing.T) {
	// Jede Ersetzung muss in der Vorlage vorkommen, sonst bliebe die 2-GB-Auswahl
	// still beim Standardwert (SPEC.md 20.1).
	for vorlage, ersetzungen := range profilErsetzungen {
		roh := string(file(vorlage))
		klein := string(profilVorlage(vorlage, file(vorlage), "reduziert-2gb"))
		for _, e := range ersetzungen {
			if !strings.Contains(roh, e[0]) || strings.Contains(klein, e[0]) || !strings.Contains(klein, e[1]) {
				t.Errorf("%s: %q → %q nicht angewendet", vorlage, e[0], e[1])
			}
		}
		if s := string(profilVorlage(vorlage, file(vorlage), "standard-4gb")); s != roh {
			t.Errorf("%s: Standardprofil verändert", vorlage)
		}
	}
	for _, w := range []struct{ vorlage, standard, klein string }{
		{"nextcloud-php-fpm.conf", "pm.max_children = 6", "pm.max_children = 4"},
		{"nextcloud-php.service", "opcache.memory_consumption=96", "opcache.memory_consumption=64"},
		{"mariadb.cnf", "innodb_buffer_pool_size = 128M", "innodb_buffer_pool_size = 64M"},
	} {
		if !strings.Contains(string(file(w.vorlage)), w.standard) ||
			!strings.Contains(string(profilVorlage(w.vorlage, file(w.vorlage), "reduziert-2gb")), w.klein) {
			t.Errorf("%s: SPEC-Werte %q/%q fehlen", w.vorlage, w.standard, w.klein)
		}
	}
}
