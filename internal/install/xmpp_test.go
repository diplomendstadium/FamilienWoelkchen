package install

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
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

// Ein Update, das die Firewall nur um die festen, sicheren Zeilen von v2.0
// ergänzt, braucht keine Bestätigung aus einer neuen SSH-Verbindung; jede
// andere Änderung schon (SPEC.md 3.3.1, 9.4). Vor dem Update fehlt das Konto
// der Onion-Instanz noch.
func TestNetzSichereAenderung(t *testing.T) {
	alt := kontoUID
	t.Cleanup(func() { kontoUID = alt })
	kontoUID = func(name string) (string, error) {
		if name == "fw-toronion" {
			return "", errors.New("unbekannter Benutzer")
		}
		return "990", nil
	}
	st := &State{Inputs: StoredInputs{SSHPort: 2222}}
	st.pruefeULA()
	in := &installer{st: st}
	if _, err := in.netzDaten(); err == nil {
		t.Fatal("netzDaten ohne Onion-Konto")
	}
	data, err := in.netzDatenFuer(true)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := render("nftables.conf.tmpl", data)
	neu := string(b)
	sicher := sichereNetzZeilen(data)
	var v110 []string
	gefunden := map[string]int{}
	for _, z := range strings.Split(neu, "\n") {
		if sicher[strings.TrimSpace(z)] {
			gefunden[strings.TrimSpace(z)]++
			continue
		}
		v110 = append(v110, z)
	}
	if len(gefunden) != len(sicher) {
		t.Fatalf("%d von %d sicheren Zeilen in der Vorlage", len(gefunden), len(sicher))
	}
	// Die Annahmeregel der Komponentenports steht in input und, seit v2.2,
	// in vpn_ein (XMPP aus dem eigenen VPN); beides lädt ein Update ohne
	// Bestätigung aus einer neuen SSH-Verbindung.
	if gefunden[`tcp dport @komponenten_tcp accept comment "Ports gewählter Komponenten (XMPP)"`] != 2 {
		t.Fatalf("Komponentenports nicht in input und vpn_ein: %v", gefunden)
	}
	ein := neu[strings.Index(neu, "chain vpn_ein {"):]
	ein = ein[:strings.Index(ein, "\n\t}")]
	if i := strings.Index(ein, "@komponenten_tcp accept"); i < 0 || i < strings.Index(ein, "saddr != @vpn_peer6 drop") || i > strings.LastIndex(ein, "drop") {
		t.Fatalf("vpn_ein ohne Komponentenports hinter der Peer-Sperre:\n%s", ein)
	}
	altText := strings.Join(v110, "\n")
	if !nurSichereAenderung(altText, neu, sicher) {
		t.Error("Ergänzung um sichere Zeilen gilt als Netzänderung")
	}
	if !nurSichereAenderung("# alter Kommentar\n"+altText, neu, sicher) {
		t.Error("Kommentar gilt als Netzänderung")
	}
	for _, bloed := range []string{"tcp dport 2222 accept", "policy drop"} {
		if !strings.Contains(altText, bloed) {
			t.Fatalf("%q nicht in der Vorlage", bloed)
		}
		if nurSichereAenderung(strings.Replace(altText, bloed, "", 1), neu, sicher) {
			t.Errorf("Änderung an %q gilt als sicher", bloed)
		}
	}
	if nurSichereAenderung(altText+"\ntcp dport 8080 accept", neu, sicher) {
		t.Error("weggefallene Regel gilt als sicher")
	}
}

// „Noch kein Zertifikat“ gilt für den Abgleich nur, wenn jeder Name daran
// scheitert; ein anderer Fehler bei einem Namen bleibt ein Fehler.
func TestXMPPZertFehlerZusammenfassung(t *testing.T) {
	fehlt := fmt.Errorf("x: %w", mail.ErrNochKeinZertifikat)
	anders := errors.New("Schlüssel passt nicht zum Zertifikat")
	if e := (alleFehler{fehlt, fehlt}); !errors.Is(e, mail.ErrNochKeinZertifikat) || e.Error() != fehlt.Error()+"; "+fehlt.Error() {
		t.Fatalf("beide fehlen: %v", e)
	}
	if e := (alleFehler{fehlt, anders}); errors.Is(e, mail.ErrNochKeinZertifikat) {
		t.Fatal("ein anderer Fehler gilt als „noch kein Zertifikat“")
	}
	if errors.Is(alleFehler{}, mail.ErrNochKeinZertifikat) {
		t.Fatal("leere Liste")
	}
}

// Die Schlussmeldung nennt genau die Ports, die nftables öffnet (Prüfung v2.6, M03).
func TestFirewallText(t *testing.T) {
	dir := t.TempDir()
	altW, altE := XMPPWahlPfad, XMPPEinstellungenPfad
	t.Cleanup(func() { XMPPWahlPfad, XMPPEinstellungenPfad = altW, altE })
	XMPPWahlPfad, XMPPEinstellungenPfad = filepath.Join(dir, "wahl.json"), filepath.Join(dir, "einstellungen.json")
	vorlage := string(file("nftables.conf.tmpl"))
	for _, p := range []string{"tcp dport 443", "tcp dport 25", "tcp dport 465", "tcp dport 993"} {
		if !strings.Contains(vorlage, p+" accept") {
			t.Errorf("Vorlage öffnet %q nicht mehr; firewallText anpassen", p)
		}
	}
	pruef := func(fall string) {
		ports := KomponentenPorts()
		txt, _ := komponentenNftText(ports)
		m := firewallText(2222, ports)
		for _, p := range erlaubteKomponentenPorts {
			n := strconv.Itoa(p)
			if strings.Contains(txt, n) != strings.Contains(m, n) {
				t.Errorf("%s: Port %s in Regel und Meldung verschieden:\n%s\n%s", fall, n, txt, m)
			}
		}
		if !strings.Contains(m, "TCP 2222 (SSH), 443 (HTTPS), 25, 465 und 993 (Mail)") || strings.Contains(m, "XMPP") != (len(ports) > 0) {
			t.Errorf("%s: %s", fall, m)
		}
	}
	pruef("ohne XMPP")
	xmpp.SchreibeWahl(XMPPWahlPfad, true)
	pruef("mit Föderation")
	xmpp.SchreibeEinstellungen(XMPPEinstellungenPfad, xmpp.Einstellungen{Foederation: false})
	pruef("ohne Föderation")
}
