package selbsttest

import (
	"crypto/tls"
	"strings"
	"testing"
)

func TestBewerteQuanten(t *testing.T) {
	pq, kl := tls.X25519MLKEM768, tls.X25519
	const ssh = "mlkem768x25519-sha256,curve25519-sha256"
	for name, f := range map[string]struct {
		kurven map[string]tls.CurveID
		ssh    string
		ohne   int
		empf   string
		status string
		teil   string
	}{
		"alles":             {map[string]tls.CurveID{"993": pq, "25": pq, "443": pq}, ssh, 0, "age1pq1x", OK, "25, 443, 993, SSH"},
		"ohne Sicherung":    {map[string]tls.CurveID{"443": pq}, ssh, -1, "", OK, "443"},
		"Dienst klassisch":  {map[string]tls.CurveID{"443": pq, "465": kl}, ssh, 0, "age1x", Problem, "Nur klassisch verschlüsselt: 465."},
		"SSH klassisch":     {map[string]tls.CurveID{"443": pq}, "curve25519-sha256", 0, "", Problem, "SSH"},
		"alter Schlüssel":   {map[string]tls.CurveID{"443": pq}, ssh, 0, "age1x", Hinweis, "Sicherungsschlüssel"},
		"alte Geräte":       {map[string]tls.CurveID{"443": pq}, ssh, 3, "", Hinweis, "Zusatzschlüssel: 3"},
		"nichts erreichbar": {nil, "", 0, "", NichtPruefbar, ""},
	} {
		p := bewerteQuanten(f.kurven, f.ssh, f.ohne, f.empf)
		if p.Status != f.status || !strings.Contains(p.Text, f.teil) || (p.Status != OK) != (p.Schritt != "") {
			t.Errorf("%s: %+v", name, p)
		}
	}
	// Ein klassischer Name unter mehreren bleibt sichtbar.
	r := &runner{}
	r.gruppe("443", pq)
	r.gruppe("443", kl)
	r.gruppe("443", pq)
	if r.kurven["443"] != kl {
		t.Error("klassisches Ergebnis verdeckt")
	}
}
