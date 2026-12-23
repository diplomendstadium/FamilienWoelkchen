package verwaltung

import (
	"net/url"
	"os"
	"path/filepath"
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
			{Konto: xmpp.Konto{Name: "anna", Herkunft: xmpp.HerkunftAdmin, Erstellt: 1765000000}, Aktiv: 1765800000, Uploads: 2_500_000,
				LoeschtAm: u.uhr.now().AddDate(0, 3, 0).Unix()},
			{Konto: xmpp.Konto{Name: "berta", Herkunft: xmpp.HerkunftPIN, Erstellt: 1765000000}, LoeschtAm: u.uhr.now().AddDate(0, 0, 5).Unix()},
			{Konto: xmpp.Konto{Name: "kiwi.7", Herkunft: xmpp.HerkunftBlock, BlockID: 1, BlockName: "Klasse 5b", Erstellt: 1765000000, Behalten: true}},
		},
		Sperren:   2,
		Bloecke:   []xmpp.Block{{ID: 1, Name: "Klasse 5b", Ablauf: "2027-01-31", Konten: 1, Erstellt: 1765000000}},
		PIN:       &xmpp.PIN{Aktiv: true, GueltigBis: u.uhr.now().Add(48 * time.Hour).Unix(), MaxKonten: 10, Konten: 1},
		PINOffen:  true,
		Statistik: []xmpp.Statistik{{Tag: "2026-12-15", Einzel: 12, Gruppe: 3, Aktiv: 2, Konten: 3}, {Tag: heute, Einzel: 4, Aktiv: 1, Konten: 3}},
		Fremd:     []string{},
	}
	u.br.daten = map[string]any{"xmpp.status": map[string]any{"gewaehlt": true, "prosody": "active", "ipv4": "198.51.100.10", "ipv6": "",
		"pruefung": map[string]any{"aktiv": true, "zertifikat": true}, "einstellungen": map[string]any{"foederation": true},
		"groesse": 1_000_000_000, "genutzt": 12_000_000, "vergroesserbar": 3_000_000_000, "ansicht": ansicht}}
	b := c.do("GET", "/xmpp", nil).Body.String()
	for _, want := range []string{"anna@xmpp.familie.test", "PIN-Seite", "Block „Klasse 5b“", "2,5 MB", "31.01.2027", "Föderation ausschalten",
		"gruppen.xmpp", "Conversations", "Monal", "Gajim", "Dino", "1:1", "Nachrichten je Tag", "XMPP abwählen", "<svg",
		"ab " + u.uhr.now().AddDate(0, 3, 0).In(berlin).Format("02.01.2006"),
		`<span class="zustand warn">ab ` + u.uhr.now().AddDate(0, 0, 5).In(berlin).Format("02.01.2006"),
		"nie (behalten)", "Wieder automatisch löschen", "Nicht automatisch löschen", "2 gesperrte Namen"} {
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

	// Schalter „nicht automatisch löschen“: ohne frische Bestätigung.
	u.br.daten["xmpp.konto.behalten"] = map[string]any{"behalten": true}
	v = url.Values{"csrf": {c.csrf("/xmpp")}, "aktion": {"behalten"}, "name": {"berta"}, "behalten": {"ja"}}
	wantRedirect(t, c.do("POST", "/xmpp/konto", v), "/xmpp#konten")
	if a := u.br.args[len(u.br.args)-1].(map[string]any); a["name"] != "berta" || a["behalten"] != true {
		t.Errorf("Schalter: %v", a)
	}
	if !strings.Contains(c.do("GET", "/xmpp", nil).Body.String(), "wird nicht mehr automatisch gelöscht") {
		t.Error("Schalter ohne Hinweis")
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

// TestXMPPVorschau schreibt die XMPP-Seiten des Adminbereichs mit den drei
// Erscheinungsbildern nach FW_XMPP_VORSCHAU (nur zum Ansehen im Browser).
func TestXMPPVorschau(t *testing.T) {
	dir := os.Getenv("FW_XMPP_VORSCHAU")
	if dir == "" {
		t.Skip("nur mit FW_XMPP_VORSCHAU=VERZEICHNIS")
	}
	u := neueUmgebung(t, "admin")
	c := u.client()
	c.einrichten(neuPW)
	u.uhr.add(6 * time.Minute)
	jetzt := u.uhr.now()
	var stat []xmpp.Statistik
	for i := 30; i >= 0; i-- {
		tag := jetzt.AddDate(0, 0, -i).In(berlin).Format(time.DateOnly)
		stat = append(stat, xmpp.Statistik{Tag: tag, Einzel: int64(40 + (i*37)%90), Gruppe: int64((i * 13) % 60), Aktiv: int64(5 + i%9), Konten: 23, Uploads: int64(i % 7), Belegung: int64(i) * 3_000_000})
	}
	ansicht := xmpp.Ansicht{
		Konten: []xmpp.KontoAnsicht{
			{Konto: xmpp.Konto{Name: "anna", Herkunft: xmpp.HerkunftAdmin, Erstellt: jetzt.AddDate(0, -2, 0).Unix()}, Aktiv: jetzt.Add(-time.Hour).Unix(), Uploads: 12_500_000},
			{Konto: xmpp.Konto{Name: "berta", Herkunft: xmpp.HerkunftPIN, Erstellt: jetzt.AddDate(0, 0, -3).Unix()}},
			{Konto: xmpp.Konto{Name: "kiwi.7", Herkunft: xmpp.HerkunftBlock, BlockID: 1, BlockName: "Klasse 5b", Erstellt: jetzt.AddDate(0, 0, -10).Unix()}, Aktiv: jetzt.AddDate(0, 0, -1).Unix()},
		},
		Bloecke:   []xmpp.Block{{ID: 1, Name: "Klasse 5b", Ablauf: "2027-07-31", Konten: 21, Erstellt: jetzt.AddDate(0, 0, -10).Unix()}},
		PIN:       &xmpp.PIN{Aktiv: true, GueltigBis: jetzt.Add(9 * 24 * time.Hour).Unix(), MaxKonten: 10, Konten: 1, Fehlversuche: 2},
		PINOffen:  true,
		Statistik: stat, Fremd: []string{}, UploadBelegung: 15_000_000,
	}
	u.br.daten = map[string]any{"xmpp.status": map[string]any{"gewaehlt": true, "prosody": "active", "seite": "active", "ipv4": "198.51.100.10", "ipv6": "2001:db8::10",
		"pruefung": map[string]any{"aktiv": true, "zertifikat": true, "geprueft": jetzt.Unix()}, "einstellungen": map[string]any{"foederation": true},
		"groesse": 1_000_000_000, "genutzt": 52_000_000, "vergroesserbar": 3_000_000_000, "ansicht": ansicht,
		"grenzen": map[string]any{"konten": 500, "block": 200}}}
	seiten := map[string]string{"xmpp": c.do("GET", "/xmpp", nil).Body.String()}
	u.br.daten["xmpp.block.anlegen"] = map[string]any{"block": ansicht.Bloecke[0], "zugaenge": []xmpp.Zugang{
		{Adresse: "kiwi.7@xmpp.familie.test", Passwort: "apfel-birne-kirsche-dattel-feige"}, {Adresse: "mond.3@xmpp.familie.test", Passwort: "wolke-regen-sonne-wind-schnee"}}}
	v := url.Values{"csrf": {c.csrf("/xmpp")}, "aktion": {"anlegen"}, "name": {"Klasse 5b"}, "anzahl": {"2"}, "ablauf": {"2027-07-31"}}
	seiten["xmpp_zugang"] = c.do("POST", "/xmpp/block", v).Body.String()
	for _, bild := range []string{"standard", "matrix", "hell", "dunkel"} {
		os.MkdirAll(filepath.Join(dir, bild), 0o755)
		os.WriteFile(filepath.Join(dir, bild, "stil.css"), Stil(bild), 0o644)
		for n, html := range seiten {
			os.WriteFile(filepath.Join(dir, bild, n+".html"), []byte(html), 0o644)
		}
	}
}
