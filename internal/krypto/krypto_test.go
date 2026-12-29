package krypto

import (
	"crypto/tls"
	"os"
	"strings"
	"testing"
)

func TestHybrid(t *testing.T) {
	if !Hybrid(tls.X25519MLKEM768) || Hybrid(tls.X25519) || Hybrid(tls.CurveP256) || Hybrid(0) {
		t.Error("TLS-Gruppen falsch bewertet")
	}
	for l, soll := range map[string]bool{"mlkem768x25519-sha256,curve25519-sha256": true, "sntrup761x25519-sha512": true,
		"curve25519-sha256,mlkem768x25519-sha256": false, "": false} {
		if SSHHybrid(l) != soll {
			t.Errorf("%q", l)
		}
	}
	if !strings.HasPrefix(PostfixGruppen, "X25519MLKEM768 X25519 ") {
		t.Error("hybrid muss zuerst stehen, klassisch möglich bleiben")
	}
}

// Das Register und docs/kryptografie.md stimmen überein.
func TestRegisterDokumentiert(t *testing.T) {
	b, err := os.ReadFile("../../docs/kryptografie.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), Tabelle()) {
		t.Errorf("docs/kryptografie.md weicht vom Register ab; Soll:\n%s", Tabelle())
	}
	for _, v := range Register {
		if v.Einsatz == "" || v.Verfahren == "" || v.Stand == "" || v.Hinweis == "" || v.Wechsel == "" || strings.Contains(v.Einsatz+v.Verfahren+v.Hinweis+v.Wechsel, "|") {
			t.Errorf("unvollständig: %+v", v)
		}
	}
}
