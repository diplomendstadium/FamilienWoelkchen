package verwaltung

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/xmpp"
)

// Adminseite „XMPP“ (SPEC.md 10.7): Zustand, Konten mit Herkunft, Blöcke,
// PIN und Statistik; Passwörter nur einmal; Löschen nur mit frischer
// Bestätigung.
func TestXMPPSeite(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	c.einrichten(neuPW)
	u.uhr.add(6 * time.Minute)

	heute := u.uhr.now().In(berlin).Format(time.DateOnly)
	ansicht := xmpp.Ansicht{
		Konten: []xmpp.KontoAnsicht{
			{Konto: xmpp.Konto{Name: "anna", Herkunft: xmpp.HerkunftAdmin, Erstellt: 1765000000}, Aktiv: 1765800000, Uploads: 2_500_000},
			{Konto: xmpp.Konto{Name: "berta", Herkunft: xmpp.HerkunftPIN, Erstellt: 1765000000}},
			{Konto: xmpp.Konto{Name: "kiwi.7", Herkunft: xmpp.HerkunftBlock, BlockID: 1, BlockName: "Klasse 5b", Erstellt: 1765000000}},
		},
		Bloecke:   []xmpp.Block{{ID: 1, Name: "Klasse 5b", Ablauf: "2027-01-31", Konten: 1, Erstellt: 1765000000}},
		PIN:       &xmpp.PIN{Aktiv: true, GueltigBis: u.uhr.now().Add(48 * time.Hour).Unix(), MaxKonten: 10, Konten: 1},
		PINOffen:  true,
		Statistik: []xmpp.Statistik{{Tag: "2026-12-15", Einzel: 12, Gruppe: 3, Aktiv: 2, Konten: 3}, {Tag: heute, Einzel: 4, Aktiv: 1, Konten: 3}},
		Fremd:     []string{},
	}
	u.br.daten = map[string]any{"xmpp.status": map[string]any{"gewaehlt": true, "prosody": "active", "ipv4": "198.51.100.10", "ipv6": "",
		"pruefung": map[string]any{"aktiv": true, "zertifikat": true}, "einstellungen": map[string]any{"foederation": true},
		"groesse": 1_000_000_000, "genutzt": 12_000_000, "vergroesserbar_gb": 3, "ansicht": ansicht}}
	b := c.do("GET", "/xmpp", nil).Body.String()
	for _, want := range []string{"anna@xmpp.familie.test", "PIN-Seite", "Block „Klasse 5b“", "2,5 MB", "31.01.2027", "Föderation ausschalten",
		"gruppen.xmpp", "Conversations", "Monal", "Gajim", "Dino", "1:1", "Nachrichten je Tag", "XMPP abwählen", "<svg"} {
		if !strings.Contains(b, want) {
			t.Errorf("Seite ohne %q", want)
		}
	}

	// Konto anlegen: Passwort einmal auf der Ergebnisseite.
	u.br.daten["xmpp.konto.anlegen"] = map[string]any{"zugang": map[string]string{"adresse": "carla@xmpp.familie.test", "passwort": "eins-zwei-drei-vier-fuenf"}}
	v := url.Values{"csrf": {c.csrf("/xmpp")}, "aktion": {"anlegen"}, "name": {"Carla"}}
	w := c.do("POST", "/xmpp/konto", v)
	if !strings.Contains(w.Body.String(), "eins-zwei-drei-vier-fuenf") || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Zugang nicht gezeigt: %d", w.Code)
	}
	if a := u.br.args[len(u.br.args)-1].(map[string]string); a["name"] != "carla" {
		t.Errorf("Name nicht normalisiert: %v", a)
	}

	// Fehler der Fachlogik als Hinweis.
	u.br.daten["xmpp.konto.anlegen"] = map[string]any{"fehler": "Der Name ist schon vergeben."}
	v = url.Values{"csrf": {c.csrf("/xmpp")}, "aktion": {"anlegen"}, "name": {"anna"}}
	wantRedirect(t, c.do("POST", "/xmpp/konto", v), "/xmpp#konten")
	if !strings.Contains(c.do("GET", "/xmpp", nil).Body.String(), "schon vergeben") {
		t.Error("Fehler nicht angezeigt")
	}

	// Löschen ohne frische Bestätigung: zur Bestätigung, kein Brokeraufruf.
	u.uhr.add(20 * time.Minute)
	n := len(u.br.ops)
	v = url.Values{"csrf": {c.csrf("/xmpp")}, "aktion": {"loeschen"}, "name": {"anna"}, "verstanden": {"ja"}}
	wantRedirect(t, c.do("POST", "/xmpp/konto", v), "/bestaetigen")
	for _, op := range u.br.ops[n:] {
		if op == "xmpp.konto.loeschen" {
			t.Error("Löschen ohne frische Bestätigung")
		}
	}
}

func TestXMPPZugangsText(t *testing.T) {
	txt := xmppZugangsText("Block „x“", "xmpp.familie.test", "31.01.2027",
		[]xmpp.Zugang{{Adresse: "a@xmpp.familie.test", Passwort: "p1"}, {Adresse: "b@xmpp.familie.test", Passwort: "p2"}}, true)
	for _, want := range []string{"2 Konten, gültig bis einschließlich 31.01.2027", "XMPP-Adresse: b@xmpp.familie.test", "Passwort: p2",
		"Kontaktliste", "https://xmpp.familie.test/"} {
		if !strings.Contains(txt, want) {
			t.Errorf("Text ohne %q", want)
		}
	}
}
