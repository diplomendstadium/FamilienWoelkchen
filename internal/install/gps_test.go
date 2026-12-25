package install

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/gps"
)

func gpsTestpfade(t *testing.T) string {
	dir := t.TempDir()
	a, b, c, d, e, f, g, h, i, j := GPSWahlPfad, GPSPruefungPfad, GPSCaddyHost, gpsKartePfad, gpsKarteStand, gpsSollKarte, gpsLaden, torDateienFrei, lernenDNS, lernenStartseite
	m := torDateienMem
	t.Cleanup(func() {
		GPSWahlPfad, GPSPruefungPfad, GPSCaddyHost, gpsKartePfad, gpsKarteStand, gpsSollKarte, gpsLaden, torDateienFrei, lernenDNS, lernenStartseite = a, b, c, d, e, f, g, h, i, j
		torDateienMem = m
	})
	GPSWahlPfad, GPSPruefungPfad = filepath.Join(dir, "wahl.json"), filepath.Join(dir, "pruefung.json")
	GPSCaddyHost = filepath.Join(dir, "caddy", "gps.caddy")
	gpsKartePfad, gpsKarteStand = filepath.Join(dir, "karte", "k.pmtiles"), filepath.Join(dir, "karte", "stand.json")
	return dir
}

func TestGPSKarteLaden(t *testing.T) {
	gpsTestpfade(t)
	inhalt := []byte("neue Karte")
	summe := sha256.Sum256(inhalt)
	soll := gps.KartenAngabe{Freigabe: "v2.6", Datei: "karte.pmtiles", Bytes: int64(len(inhalt)), SHA256: hex.EncodeToString(summe[:])}
	gpsSollKarte = func() gps.KartenAngabe { return soll }
	liefert, fehler, aufrufe := inhalt, error(nil), 0
	gpsLaden = func(_ context.Context, tag, datei string, max int64, w io.Writer) error {
		aufrufe++
		if tag != "v2.6" || datei != "karte.pmtiles" || max != soll.Bytes {
			t.Error(tag, datei, max)
		}
		w.Write(liefert)
		return fehler
	}
	frei := uint64(1 << 40)
	torDateienFrei = func() (uint64, error) { return frei, nil }
	lade := func() error { return GPSKarteLaden(context.Background(), func(int64) {}) }
	karte := func() string { b, _ := os.ReadFile(gpsKartePfad); return string(b) }

	os.MkdirAll(filepath.Dir(gpsKartePfad), 0o755)
	os.WriteFile(gpsKartePfad, []byte("alt"), 0o644)
	// Abbruch, falscher Inhalt und falsche Länge lassen die alte Karte stehen.
	fehler = errors.New("Netz")
	if lade() == nil || karte() != "alt" {
		t.Error("Abbruch")
	}
	fehler = nil
	for _, falsch := range []string{"neue KartX", "neue", ""} {
		liefert = []byte(falsch)
		if err := lade(); err == nil || karte() != "alt" {
			t.Errorf("%q angenommen: %v", falsch, err)
		}
	}
	if _, err := os.Stat(gpsKartePfad + ".neu"); err == nil {
		t.Error("Rest eines Downloads liegt noch da")
	}
	liefert = inhalt
	if err := lade(); err != nil || karte() != "neue Karte" {
		t.Fatal(err, karte())
	}
	if fi, _ := os.Stat(gpsKartePfad); fi.Mode().Perm() != 0o644 {
		t.Error(fi.Mode())
	}
	// Schon da: kein weiterer Download.
	n := aufrufe
	if err := lade(); err != nil || aufrufe != n {
		t.Error("erneut geladen", err)
	}
	// Knapper Platz: Die alte Karte weicht; reicht es auch dann nicht, bleibt
	// die Sicherheitsreserve unangetastet.
	soll.SHA256 = strings.Repeat("0", 64)
	frei = bedarf.HarteUntergrenze
	if err := lade(); err == nil || aufrufe != n {
		t.Error("lädt in die Sicherheitsreserve", err)
	}
}

func TestGPSVoraussetzung(t *testing.T) {
	gpsTestpfade(t)
	k, _ := bedarf.Nach(gps.KomponentenID)
	frei, mem := bedarf.NeuesVolume(k.Daten), uint64(3900<<20)
	torDateienFrei = func() (uint64, error) { return frei, nil }
	torDateienMem = func() (uint64, error) { return mem, nil }
	wahl := map[string]bool{"nextcloud": true, "etherpad": true, "gps": false}
	if g := GPSVoraussetzung(wahl, false); g != "" {
		t.Error(g)
	}
	frei--
	if g := GPSVoraussetzung(wahl, false); !strings.Contains(g, "Zu wenig freier Platz") {
		t.Error(g)
	}
	if g := GPSVoraussetzung(wahl, true); g != "" {
		t.Error("bestätigte Unterschreitung:", g)
	}
	mem = 1000 << 20
	if g := GPSVoraussetzung(wahl, true); !strings.Contains(g, "Arbeitsspeicher") {
		t.Error(g)
	}
	if wahl["gps"] {
		t.Error("Wahl des Aufrufers verändert")
	}
}

// TestGPSUpdateOhneKarte: Eine noch fehlende Karte verlangt bei einem Update
// keinen Platz, bei der Erstinstallation schon.
func TestGPSUpdateOhneKarte(t *testing.T) {
	gpsTestpfade(t)
	gps.SchreibeWahl(GPSWahlPfad, true)
	in := &installer{st: &State{Steps: map[string]string{"https": "erledigt", "zugaenge": "erledigt"}}}
	if in.volumeWahl()["gps"] || gpsPflicht(in.st, in.opt) {
		t.Error("Update rechnet die Karte mit")
	}
	in.st = nil
	if !in.volumeWahl()["gps"] || VolumesVorhanden()["gps"] {
		t.Error("Erstinstallation rechnet die Karte nicht mit")
	}
}

func TestGPSAnwenden(t *testing.T) {
	gpsTestpfade(t)
	var befund []string
	lernenDNS = func(context.Context, string, string, string) []string { return befund }
	neu := 0
	lernenStartseite = func(*State) error { neu++; return nil }
	hatLink := func() bool {
		for _, l := range startLinks("familie.test", false, false) {
			if l.Ziel == "https://gps.familie.test/" {
				return true
			}
		}
		return false
	}
	st := &State{Inputs: StoredInputs{Domain: "familie.test", IPv4: "203.0.113.5"}, Steps: map[string]string{"verwaltung": "erledigt"}}
	caddy := func() string { b, _ := os.ReadFile(GPSCaddyHost); return string(b) }
	os.MkdirAll(filepath.Dir(GPSCaddyHost), 0o755)
	os.WriteFile(GPSCaddyHost, []byte(gps.CaddyHostLeer), 0o644)

	gps.SchreibePruefung(GPSPruefungPfad, gps.Pruefung{Grund: "Der DNS-Eintrag fehlt."})
	if p, err := GPSAnwenden(context.Background(), st, false); err != nil || p.Aktiv || p.Grund == "" || caddy() != gps.CaddyHostLeer || hatLink() {
		t.Fatal(p, err)
	}
	gps.SchreibeWahl(GPSWahlPfad, true)
	befund = []string{"kein A-Eintrag"}
	if p, _ := GPSAnwenden(context.Background(), st, false); p.Aktiv || len(p.Befund) != 1 || hatLink() {
		t.Fatal(p)
	}
	befund = nil
	if p, err := GPSAnwenden(context.Background(), st, false); err != nil || !p.Aktiv || !strings.Contains(caddy(), "https://gps.familie.test {") || !hatLink() || neu != 1 {
		t.Fatal(p, err, neu)
	}
	// Ein späterer Resolverausfall schaltet nichts ab.
	befund = []string{"Resolver antwortet nicht"}
	if p, _ := GPSAnwenden(context.Background(), st, false); !p.Aktiv {
		t.Error("nach Resolverausfall abgeschaltet")
	}
	gps.SchreibeWahl(GPSWahlPfad, false)
	if p, _ := GPSAnwenden(context.Background(), st, false); p.Aktiv || caddy() != gps.CaddyHostLeer || hatLink() || neu != 2 {
		t.Error("nach der Abwahl", neu)
	}
}
