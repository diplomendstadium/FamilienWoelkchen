package vpn

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
)

func TestSicherungUndPruefzustand(t *testing.T) {
	ctx := context.Background()
	d, _, now := testDienst(t)
	quelle := t.TempDir()
	// testDienst öffnet seine Datenbank im eigenen Verzeichnis.
	var dbAlt string
	d.S.DB.QueryRow(`SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&dbAlt)
	key, _ := NeuerSchluessel()
	keyp := filepath.Join(quelle, "server.key")
	os.WriteFile(keyp, []byte(SchluesselText(key)+"\n"), 0o600)
	konf := filepath.Join(quelle, "vpn.json")
	os.WriteFile(konf, []byte(`{"domain":"familie.test","ula":"fd12:3456:789a::/48","ipv6":false}`), 0o600)

	pubA, pubB := neuerPub(t), neuerPub(t)
	for _, p := range []string{pubA, pubB} {
		if a, _ := rufe(t, d, "anlegen", map[string]any{"name": "G", "public_key": p, "ablauf": 0}); !a.OK {
			t.Fatal(a)
		}
	}
	alle, _ := d.S.Geraete(ctx)
	for _, g := range alle {
		if g.PublicKey == pubB {
			if _, err := d.S.Widerrufen(ctx, g.ID); err != nil {
				t.Fatal(err)
			}
		}
	}

	ad := Adapter{Datenbank: dbAlt, Schluessel: keyp, Konfig: konf, OhneDienst: true, Now: func() time.Time { return *now }}
	dateien, err := ad.Sichern(ctx)
	if err != nil {
		t.Fatal(err)
	}
	inhalt := map[string][]byte{}
	for _, f := range dateien {
		inhalt[f.Name] = f.Daten
	}
	k := sicherung.Komponente{Name: "vpn", Schema: 1}
	if err := ad.Pruefen(k, inhalt); err != nil {
		t.Fatal(err)
	}
	// Veränderte Inhalte werden vor jeder Änderung abgelehnt.
	kaputt := map[string][]byte{sDB: []byte("keine Datenbank"), sKey: inhalt[sKey], sStand: inhalt[sStand]}
	if err := ad.Pruefen(k, kaputt); !errors.Is(err, sicherung.ErrInhalt) {
		t.Fatal(err)
	}
	ohneKey := map[string][]byte{sDB: inhalt[sDB], sKey: []byte("x"), sStand: inhalt[sStand]}
	if err := ad.Pruefen(k, ohneKey); !errors.Is(err, sicherung.ErrInhalt) {
		t.Fatal(err)
	}
	if err := ad.Pruefen(sicherung.Komponente{Name: "vpn", Schema: 2}, inhalt); !errors.Is(err, sicherung.ErrVersion) {
		t.Fatal(err)
	}

	// Wiederherstellung auf einer neuen Installation mit anderem ULA-Präfix.
	ziel := t.TempDir()
	var uebernommen string
	*now = now.Add(time.Hour)
	ad2 := Adapter{Datenbank: filepath.Join(ziel, "vpn.db"), Schluessel: filepath.Join(ziel, "server.key"), OhneDienst: true,
		Now: func() time.Time { return *now }, ULAUebernehmen: func(u string) error { uebernommen = u; return nil }}
	if err := ad2.Wiederherstellen(ctx, inhalt); err != nil {
		t.Fatal(err)
	}
	if uebernommen != "fd12:3456:789a::/48" {
		t.Fatal(uebernommen)
	}
	if b, _ := os.ReadFile(filepath.Join(ziel, "server.key")); string(b) != SchluesselText(key)+"\n" {
		t.Fatal("Serverschlüssel nicht übernommen")
	}
	st, err := OeffneStore(filepath.Join(ziel, "vpn.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.DB.Close()
	st.Now = func() time.Time { return *now }
	fs := &fakeSys{peers: map[string]PeerZaehler{}}
	d2 := &Dienst{K: Konfig{Domain: "familie.test", ULA: "fd99:3456:789a::/48"}, S: st, Sys: fs}
	d2.netz6, _ = d2.K.Netz6()
	d2.Logf, d2.Melde, d2.Behoben = t.Logf, func(string, string) {}, func(string, string) {}
	d2.PlatteKritisch = func() bool { return false }
	if err := d2.Abgleichen(ctx); err != nil {
		t.Fatal(err)
	}
	// Aktive Geräte verbinden sich sofort wieder, widerrufene nie.
	if _, ok := fs.peers[pubA]; !ok || len(fs.peers) != 1 || st.LiesPruefung(ctx, d2.K.ULA) != nil {
		t.Fatal("wiederhergestelltes Gerät fehlt oder ist gesperrt", fs.peers)
	}
	// Ein vor v2.9 begonnener Prüfzustand sperrt sie bis zur Freigabe.
	for k, v := range map[string]string{EinstPruefungSeit: strconv.FormatInt(now.Unix(), 10),
		EinstPruefungSicherung: strconv.FormatInt(now.Add(-time.Hour).Unix(), 10), EinstPruefungULA: "fd12:3456:789a::/48"} {
		if err := st.SetzeEinstellung(ctx, k, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := d2.Abgleichen(ctx); err != nil || len(fs.peers) != 0 {
		t.Fatal("Prüfzustand gilt nicht", err, fs.peers)
	}
	_, u := rufe(t, d2, "status", nil)
	p, _ := u["pruefung"].(map[string]any)
	if p == nil || p["netz_passt"] != false || int64(p["sicherung"].(float64)) != now.Add(-time.Hour).Unix() {
		t.Fatal(u)
	}
	// Ein nach der Wiederherstellung angelegtes Gerät gilt sofort.
	*now = now.Add(time.Minute)
	pubC := neuerPub(t)
	if a, _ := rufe(t, d2, "anlegen", map[string]any{"name": "Neu", "public_key": pubC, "ablauf": 0}); !a.OK {
		t.Fatal(a)
	}
	if _, ok := fs.peers[pubC]; !ok || len(fs.peers) != 1 {
		t.Fatal(fs.peers)
	}
	// Netz der Sicherung noch nicht übernommen: Freigabe abgelehnt.
	if a, _ := rufe(t, d2, "freigeben", nil); a.Code != "VPN_NETZ_ABWEICHEND" {
		t.Fatal(a)
	}
	d2.K.ULA = "fd12:3456:789a::/48"
	d2.netz6, _ = d2.K.Netz6()
	if a, _ := rufe(t, d2, "freigeben", nil); !a.OK {
		t.Fatal(a)
	}
	if _, ok := fs.peers[pubA]; !ok {
		t.Fatal("freigegebenes Gerät fehlt")
	}
	if _, ok := fs.peers[pubB]; ok {
		t.Fatal("widerrufenes Gerät nach Wiederherstellung eingetragen")
	}
	if st.LiesPruefung(ctx, d2.K.ULA) != nil {
		t.Fatal("Prüfzustand nicht beendet")
	}
}
