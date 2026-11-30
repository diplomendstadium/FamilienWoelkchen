//go:build fw_testbuild

package labor

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTestbuildLoadStrict(t *testing.T) {
	if !Available {
		t.Fatal("Testbuild ohne Laborprofil")
	}
	d := t.TempDir()
	write := func(s string) string {
		p := filepath.Join(d, "p.json")
		os.WriteFile(p, []byte(s), 0o600)
		return p
	}
	ca := `-----BEGIN CERTIFICATE-----\nx\n-----END CERTIFICATE-----`
	ok := `{"oeffentliche_netze":["198.51.100.0/24"],"acme_verzeichnis":"https://198.51.100.2:14000/dir","acme_api_ca_pem":"` + ca + `","zertifikat_ca_pem":"` + ca + `","caa_aussteller":"letsencrypt.org","dns_stubzonen":[],"dns_vertrauensanker":[],"smtp_pruefziele":[]}`
	if err := Load(write(ok)); err != nil || Active() == nil {
		t.Fatalf("gültiges Profil abgelehnt: %v", err)
	}
	for _, bad := range []string{
		`{"oeffentliche_netze":[]}`,
		`{"oeffentliche_netze":["kein-netz"],"acme_verzeichnis":"https://x/","acme_api_ca_pem":"` + ca + `","zertifikat_ca_pem":"` + ca + `","caa_aussteller":"","dns_stubzonen":[],"dns_vertrauensanker":[],"smtp_pruefziele":[]}`,
		`{"oeffentliche_netze":[],"acme_verzeichnis":"http://x/","acme_api_ca_pem":"` + ca + `","zertifikat_ca_pem":"` + ca + `","caa_aussteller":"","dns_stubzonen":[],"dns_vertrauensanker":[],"smtp_pruefziele":[]}`,
		ok[:len(ok)-1] + `,"zusatz":1}`,
	} {
		if Load(write(bad)) == nil {
			t.Errorf("ungültiges Profil angenommen: %s", bad)
		}
	}
}
