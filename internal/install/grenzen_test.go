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
func TestPHPProfil(t *testing.T) {
	klein := "reduziert-2gb"
	fpm := string(phpProfil("nextcloud-php-fpm.conf", file("nextcloud-php-fpm.conf"), klein))
	if !strings.Contains(fpm, "pm.max_children = 4") {
		t.Error("2 GB: nicht vier Worker")
	}
	unit := string(phpProfil("nextcloud-php.service", file("nextcloud-php.service"), klein))
	if !strings.Contains(unit, "-d opcache.memory_consumption=64") {
		t.Error("2 GB: Opcache nicht 64 MiB")
	}
	if s := string(phpProfil("nextcloud-php-fpm.conf", file("nextcloud-php-fpm.conf"), "standard-4gb")); !strings.Contains(s, "pm.max_children = 5") {
		t.Error("4 GB: Vorlage verändert")
	}
}
