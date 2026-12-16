package install

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/xmpp"
)

// Die Datei der Komponentenports enthält nur feste Ports aus der Freigabe:
// 5222/5223 mit gewähltem XMPP, 5269 nur mit Föderation (SPEC.md 3.3.1).
func TestKomponentenPorts(t *testing.T) {
	dir := t.TempDir()
	altW, altE := XMPPWahlPfad, XMPPEinstellungenPfad
	t.Cleanup(func() { XMPPWahlPfad, XMPPEinstellungenPfad = altW, altE })
	XMPPWahlPfad, XMPPEinstellungenPfad = filepath.Join(dir, "wahl.json"), filepath.Join(dir, "einstellungen.json")

	if p := KomponentenPorts(); len(p) != 0 {
		t.Fatalf("ohne Wahl: %v", p)
	}
	txt, _ := komponentenNftText(KomponentenPorts())
	if !strings.Contains(txt, "flush set inet familienwoelkchen komponenten_tcp") || strings.Contains(txt, "add element") {
		t.Errorf("leer:\n%s", txt)
	}
	xmpp.SchreibeWahl(XMPPWahlPfad, true)
	txt, _ = komponentenNftText(KomponentenPorts())
	if !strings.Contains(txt, "{ 5222, 5223, 5269 }") {
		t.Errorf("mit Föderation (Standard):\n%s", txt)
	}
	xmpp.SchreibeEinstellungen(XMPPEinstellungenPfad, xmpp.Einstellungen{Foederation: false})
	txt, _ = komponentenNftText(KomponentenPorts())
	if !strings.Contains(txt, "{ 5222, 5223 }") {
		t.Errorf("ohne Föderation:\n%s", txt)
	}
	if _, err := komponentenNftText([]int{22}); err == nil {
		t.Error("fremder Port angenommen")
	}
}

// Die Firewallvorlage bindet die Datei ein und begrenzt Prosodys HTTP-Port
// auf Caddy.
func TestNftKomponenten(t *testing.T) {
	alt := kontoUID
	t.Cleanup(func() { kontoUID = alt })
	kontoUID = func(name string) (string, error) { return "990", nil }
	st := &State{Inputs: StoredInputs{SSHPort: 2222}}
	st.pruefeULA()
	data, err := (&installer{st: st}).netzDaten()
	if err != nil {
		t.Fatal(err)
	}
	nft, err := render("nftables.conf.tmpl", data)
	if err != nil {
		t.Fatal(err)
	}
	s := string(nft)
	for _, want := range []string{"set komponenten_tcp { type inet_service; }", "tcp dport @komponenten_tcp accept",
		`include "` + KomponentenNft + `"`, `oifname "lo" tcp dport 5280 meta skuid != 990 reject`} {
		if !strings.Contains(s, want) {
			t.Errorf("nftables.conf ohne %q", want)
		}
	}
	if strings.Index(s, "include") < strings.Index(s, "table inet familienwoelkchen") {
		t.Error("include vor der Tabelle")
	}
}
