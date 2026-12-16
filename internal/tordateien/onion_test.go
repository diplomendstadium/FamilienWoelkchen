package tordateien

import (
	"bytes"
	"crypto/ed25519"
	"strings"
	"testing"
)

func TestOnionSchluessel(t *testing.T) {
	// Öffentlich bekannte v3-Adresse (torproject.org): Prüfsumme und Version stimmen.
	if !GueltigeOnion("2gzyxa5ihm7nsggfxnu52rck2vv4rvmdlkiu3zzui5du4xyclen53wid") {
		t.Fatal("bekannte Adresse abgelehnt")
	}
	k, err := NeuerOnionSchluessel(bytes.NewReader(bytes.Repeat([]byte{7}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	if !GueltigeOnion(k.Adresse) || len(k.Geheim) != 96 || len(k.Oeffent) != 64 {
		t.Fatalf("%s %d %d", k.Adresse, len(k.Geheim), len(k.Oeffent))
	}
	if !strings.HasPrefix(string(k.Geheim), "== ed25519v1-secret: type0 ==\x00\x00\x00") {
		t.Errorf("%q", k.Geheim[:32])
	}
	pub := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, 32)).Public().(ed25519.PublicKey)
	if a, err := OnionAusOeffentlich(k.Oeffent); err != nil || a != k.Adresse || a != OnionAdresse(pub) {
		t.Error(a, err)
	}
	// Die erste Hälfte des erweiterten Schlüssels ist geklemmt.
	s := k.Geheim[32:]
	if s[0]&7 != 0 || s[31]&128 != 0 || s[31]&64 == 0 {
		t.Error("nicht geklemmt")
	}
	falsch := []byte(k.Adresse)
	falsch[3] ^= 1
	if GueltigeOnion(string(falsch)) || GueltigeOnion(k.Adresse+"a") || GueltigeOnion("") {
		t.Error("ungültige Adresse angenommen")
	}
	k2, _ := NeuerOnionSchluessel(nil)
	if k2.Adresse == k.Adresse {
		t.Error("gleiche Adresse")
	}
}

func TestTorrc(t *testing.T) {
	txt, err := Torrc([]string{"0123456789abcdef"})
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"SocksPort 0", "ControlPort 0", "HiddenServiceDir " + OnionDienstDir + "/0123456789abcdef",
		"HiddenServicePort 80 unix:" + OnionSocket, "HiddenServicePoWDefensesEnabled 1", "SafeLogging 1"} {
		if !strings.Contains(txt, w+"\n") {
			t.Errorf("torrc ohne %q", w)
		}
	}
	if _, err := Torrc([]string{"../x"}); err == nil {
		t.Error("Pfad angenommen")
	}
	leer, _ := Torrc(nil)
	if strings.Contains(leer, "HiddenService") {
		t.Error(leer)
	}
}

func TestCaddyText(t *testing.T) {
	txt, err := CaddyText("familie.test")
	if err != nil || !strings.Contains(txt, "https://tor.familie.test {") || !strings.Contains(txt, WebSocket) {
		t.Fatal(txt, err)
	}
	if _, err := CaddyText("x y"); err == nil {
		t.Error("Domain angenommen")
	}
}
