package install

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/progress"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/volume"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/xmpp"
)

// Simulation des Plattenplans (Befund F-01, Baustein E2): Für jede
// Kombination der Komponenten mit Volume auf 25-, 40- und 80-GB-Servern und
// mit kleinstem und größtem Nextcloud-Volume gilt: Was Vorprüfung und
// Größenwahl zusagen, passt bis zum letzten Volume, auch wenn die Programme
// ihr ganzes Budget verbrauchen. Danach bleibt der Rest des Plans frei, und
// eine spätere Wahl im Adminbereich hält mindestens die harte Untergrenze
// ein oder wird erklärt abgelehnt.
func TestPlattenplanSimulation(t *testing.T) {
	// Frei nach der Debian-Grundinstallation (Labor- und Anbieterwerte).
	server := []struct {
		name string
		frei uint64
	}{{"25 GB", 22 * bedarf.GiB}, {"40 GB", 369 * bedarf.GiB / 10}, {"80 GB", 74 * bedarf.GiB}}
	ids := []string{"etherpad", "torfreigaben", "xmpp"}
	programme := bedarf.FestSumme() - bedarf.Rest()
	for _, srv := range server {
		for maske := range 1 << len(ids) {
			wahl := map[string]bool{}
			for i, id := range ids {
				wahl[id] = maske&(1<<i) != 0
			}
			name := fmt.Sprintf("%s/%s", srv.name, bedarf.Namen(wahl))
			// Vorprüfung der Erstinstallation.
			if need := bedarf.Erstinstallation(wahl, bedarf.NextcloudMin); srv.frei < need {
				t.Fatalf("%s: Vorprüfung lehnt ab (frei %s, Plan %s)", name, bedarf.GBText(srv.frei), bedarf.GBText(need))
			}
			// Größenwahl vor der ersten Änderung.
			p, err := nextcloud.Waehlbar(srv.frei, bedarf.NebenNextcloud(wahl, nil, false), nextcloud.MindestGroesse)
			if err != nil {
				t.Fatalf("%s: Größenwahl: %v", name, err)
			}
			if p.Empfohlen > p.Max || p.Max < nextcloud.MindestGroesse {
				t.Fatalf("%s: Empfehlung %d, Max %d", name, p.Empfohlen, p.Max)
			}
			for _, nc := range []uint64{nextcloud.MindestGroesse, p.Empfohlen, p.Max} {
				// Die Programme verbrauchen ihr ganzes Budget.
				frei := srv.frei - programme
				if err := speicherPruefung(frei, wahl, nil, nc, false); err != nil {
					t.Fatalf("%s, Nextcloud %s: Speicherprüfung: %v", name, bedarf.GBText(nc), err)
				}
				frei -= bedarf.VolumesKlein(wahl, nil)
				g, err := nextcloud.Groesse(frei, bedarf.BleibtFrei(), nc)
				if err != nil {
					t.Fatalf("%s, Nextcloud %s: Volume: %v", name, bedarf.GBText(nc), err)
				}
				frei -= g
				if frei < bedarf.BleibtFrei() {
					t.Fatalf("%s, Nextcloud %s: danach nur %s frei", name, bedarf.GBText(nc), bedarf.GBText(frei))
				}
				// Update: Die Vorprüfung verlangt den Rest.
				if frei < bedarf.Rest() {
					t.Fatalf("%s: Update-Vorprüfung schlüge fehl", name)
				}
				// Spätere Wahl einer weiteren Komponente: entweder im Plan,
				// oder nach Warnung über der harten Untergrenze, oder erklärt
				// abgelehnt – nie unter der Sicherheitsreserve.
				for _, id := range ids {
					if wahl[id] {
						continue
					}
					l := bedarf.LageFuerVolume(frei, bedarf.VolumeKlein)
					if l.PlanOK() && frei-l.Volume < bedarf.BleibtFrei() {
						t.Fatalf("%s: %s im Plan, aber danach zu wenig frei", name, id)
					}
					if l.HartOK() && frei-l.Volume < bedarf.HarteUntergrenze {
						t.Fatalf("%s: %s trotz Warnung unter der Untergrenze", name, id)
					}
				}
			}
		}
	}
}

// Ein 20-GB-Server (etwa 17 GiB frei) besteht mit allen Komponenten nicht;
// die Größenwahl lehnt erklärt ab.
func TestPlattenplanZuKlein(t *testing.T) {
	alle := map[string]bool{"etherpad": true, "torfreigaben": true, "xmpp": true}
	frei := 17 * bedarf.GiB
	if frei >= bedarf.Erstinstallation(alle, bedarf.NextcloudMin) {
		t.Fatal("20-GB-Server bestünde die Vorprüfung")
	}
	if _, err := nextcloud.Waehlbar(frei, bedarf.NebenNextcloud(alle, nil, false), nextcloud.MindestGroesse); !errors.Is(err, nextcloud.ErrZuWenigPlatz) {
		t.Fatalf("Größenwahl: %v", err)
	}
}

// Die Speicherprüfung nach bestätigter Unterschreitung hält die harte
// Untergrenze ein und gilt nicht für ein neues Nextcloud-Volume.
func TestSpeicherPruefungTrotz(t *testing.T) {
	wahl := map[string]bool{"xmpp": true}
	knapp := bedarf.VolumeKlein + bedarf.HarteUntergrenze
	if err := speicherPruefung(knapp, wahl, nil, 0, false); err == nil {
		t.Fatal("ohne Bestätigung angenommen")
	}
	if err := speicherPruefung(knapp, wahl, nil, 0, true); err != nil {
		t.Fatalf("mit Bestätigung abgelehnt: %v", err)
	}
	if err := speicherPruefung(knapp-1, wahl, nil, 0, true); err == nil {
		t.Fatal("unter der harten Untergrenze angenommen")
	}
	if err := speicherPruefung(knapp+5*bedarf.GB, wahl, nil, 5*bedarf.GB, true); err == nil {
		t.Fatal("Nextcloud-Volume trotz Warnung angenommen")
	}
	if err := speicherPruefung(0, wahl, map[string]bool{"xmpp": true}, 0, false); err != nil {
		t.Fatalf("nichts anzulegen: %v", err)
	}
}

// Die Speicherbereiche passen zum Register.
func TestSpeicherbereicheWieRegister(t *testing.T) {
	for _, s := range Speicherbereiche() {
		k, ok := bedarf.Nach(s.ID)
		if !ok || k.Volume != s.Groesse || s.Groesse != bedarf.VolumeKlein {
			t.Errorf("%s: Register %d, Speicherbereich %d", s.ID, k.Volume, s.Groesse)
		}
		if alteStandardgroesse[s.ID] <= s.Groesse {
			t.Errorf("%s: alte Standardgröße nicht größer", s.ID)
		}
	}
	for _, k := range bedarf.Komponenten {
		if k.Volume == 0 {
			continue
		}
		gefunden := false
		for _, s := range Speicherbereiche() {
			gefunden = gefunden || s.ID == k.ID
		}
		if !gefunden {
			t.Errorf("%s hat ein Volume, aber keinen Speicherbereich", k.ID)
		}
	}
}

func TestKleinesVolumePlatz(t *testing.T) {
	alt := torDateienFrei
	t.Cleanup(func() { torDateienFrei = alt })
	frei := bedarf.NeuesVolume(bedarf.VolumeKlein)
	torDateienFrei = func() (uint64, error) { return frei, nil }
	if g := kleinesVolumePlatz("XMPP", bedarf.VolumeKlein, false); g != "" {
		t.Fatal(g)
	}
	frei = bedarf.VolumeKlein + bedarf.HarteUntergrenze
	if g := kleinesVolumePlatz("XMPP", bedarf.VolumeKlein, false); !strings.Contains(g, "Plattenplans") {
		t.Fatal(g)
	}
	if g := kleinesVolumePlatz("XMPP", bedarf.VolumeKlein, true); g != "" {
		t.Fatal(g)
	}
	frei--
	if g := kleinesVolumePlatz("XMPP", bedarf.VolumeKlein, true); !strings.Contains(g, "Sicherheitsreserve") {
		t.Fatal(g)
	}
	torDateienFrei = func() (uint64, error) { return 0, errors.New("x") }
	if g := kleinesVolumePlatz("XMPP", bedarf.VolumeKlein, true); !strings.Contains(g, "nicht lesbar") {
		t.Fatal(g)
	}
}

// Voraussetzungen der Wahl im Betrieb: Platz (mit und ohne bestätigte
// Unterschreitung) und Arbeitsspeicher.
func TestVoraussetzungenTrotz(t *testing.T) {
	altF, altM := torDateienFrei, torDateienMem
	t.Cleanup(func() { torDateienFrei, torDateienMem = altF, altM })
	torDateienMem = func() (uint64, error) { return 3900 << 20, nil }
	frei := bedarf.VolumeKlein + bedarf.HarteUntergrenze
	torDateienFrei = func() (uint64, error) { return frei, nil }
	wahl := map[string]bool{"etherpad": true}
	for _, f := range []func(map[string]bool, bool) string{TorDateienVoraussetzung, XMPPVoraussetzung} {
		if volumeVorhanden() || xmppVolumeVorhanden() {
			t.Skip("Testrechner hat echte Volumes")
		}
		if g := f(wahl, false); g == "" {
			t.Error("ohne Bestätigung angenommen")
		}
		if g := f(wahl, true); g != "" {
			t.Errorf("mit Bestätigung: %s", g)
		}
	}
	torDateienMem = func() (uint64, error) { return 1000 << 20, nil }
	if g := XMPPVoraussetzung(wahl, true); !strings.Contains(g, "Arbeitsspeicher") {
		t.Errorf("RAM: %s", g)
	}
	torDateienMem = func() (uint64, error) { return 0, errors.New("x") }
	if g := TorDateienVoraussetzung(wahl, true); !strings.Contains(g, "nicht lesbar") {
		t.Errorf("RAM unlesbar: %s", g)
	}
}

// Verkleinern beim Update: nur die alte Standardgröße, nur beim Update, mit
// echten e2fsprogs auf einer Datei.
func TestVolumeVerkleinernBeimUpdate(t *testing.T) {
	for _, p := range []string{"mkfs.ext4", "e2fsck", "resize2fs", "dumpe2fs", "fallocate"} {
		if _, err := sysx.LookPath(p); err != nil {
			t.Skip(p + " fehlt")
		}
	}
	dir := t.TempDir()
	v := volume.Volume{Name: "Test", Image: filepath.Join(dir, "daten.img"), Mount: filepath.Join(dir, "m"), Label: "fw-test"}
	altS, altC, altG := Speicherbereiche, speicherSystemctl, alteStandardgroesse
	t.Cleanup(func() { Speicherbereiche, speicherSystemctl, alteStandardgroesse = altS, altC, altG })
	Speicherbereiche = func() []Speicherbereich {
		return []Speicherbereich{{ID: "xmpp", Volume: v, Groesse: 32 << 20, Dir: dir, Modus: 0o700}}
	}
	alteStandardgroesse = map[string]uint64{"xmpp": 64 << 20}
	var aufrufe []string
	speicherSystemctl = func(_ context.Context, _ *installer, args ...string) error {
		aufrufe = append(aufrufe, strings.Join(args, " "))
		return nil
	}
	if _, err := v.Anlegen(context.Background(), 64<<20, nil); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	in := &installer{out: &out, disp: progress.New("Test", nil, progress.Options{Out: io.Discard, ForceNonInteractive: true})}
	// Kein Update: nichts.
	in.volumeVerkleinern(context.Background(), "xmpp", []string{"prosody.service"}, "srv-xmpp.mount")
	if len(aufrufe) != 0 {
		t.Fatalf("ohne Update: %v", aufrufe)
	}
	in.opt.Update = true
	in.volumeVerkleinern(context.Background(), "xmpp", []string{"prosody.service"}, "srv-xmpp.mount")
	if b, _ := v.Belegung(); b.Groesse != 32<<20 || !strings.Contains(out.String(), "verkleinert") {
		t.Fatalf("nach dem Update: %+v %q", b, out.String())
	}
	if strings.Join(aufrufe, "|") != "stop prosody.service srv-xmpp.mount|start srv-xmpp.mount" {
		t.Fatalf("systemctl: %v", aufrufe)
	}
	// Schon klein: nichts mehr.
	aufrufe = nil
	in.volumeVerkleinern(context.Background(), "xmpp", nil, "srv-xmpp.mount")
	if len(aufrufe) != 0 {
		t.Fatalf("zweites Mal: %v", aufrufe)
	}
}

func TestVolumeWahlUndVorhanden(t *testing.T) {
	altT, altX := TorDateienWahlPfad, XMPPWahlPfad
	t.Cleanup(func() { TorDateienWahlPfad, XMPPWahlPfad = altT, altX })
	TorDateienWahlPfad, XMPPWahlPfad = filepath.Join(t.TempDir(), "t"), filepath.Join(t.TempDir(), "x")
	in := &installer{opt: Options{NoEtherpad: true, NoXMPP: true}}
	w := in.volumeWahl()
	if w["etherpad"] || !w["torfreigaben"] || w["xmpp"] {
		t.Fatalf("Erstinstallation: %v", w)
	}
	if err := xmpp.SchreibeWahl(XMPPWahlPfad, true); err != nil {
		t.Fatal(err)
	}
	if w := in.volumeWahl(); !w["xmpp"] {
		t.Fatalf("gespeicherte Wahl: %v", w)
	}
	for id, da := range VolumesVorhanden() {
		if da {
			t.Logf("%s: Volume auf dem Testrechner vorhanden", id)
		}
	}
}

// Plattenplan ohne Nextcloud (v2.1): Die Vorprüfung verlangt kein
// Nextcloud-Volume, und eine spätere Wahl im Adminbereich braucht neben dem
// Rest des Plans Mindestvolume und Code.
func TestPlattenplanOhneNextcloud(t *testing.T) {
	alle := map[string]bool{"etherpad": true, "torfreigaben": true, "xmpp": true}
	mit, ohne := bedarf.Erstinstallation(alle, bedarf.NextcloudPlan(true)), bedarf.Erstinstallation(alle, bedarf.NextcloudPlan(false))
	if mit-ohne != bedarf.NextcloudMin {
		t.Fatalf("mit %d, ohne %d", mit, ohne)
	}
	// Ein 20-GB-Server (etwa 17 GiB frei) trägt alle Komponenten ohne Nextcloud.
	if 17*bedarf.GiB < ohne {
		t.Fatalf("20-GB-Server ohne Nextcloud: Plan %s", bedarf.GBText(ohne))
	}
	// Nach der Installation ohne Nextcloud: Was übrig ist, reicht für eine
	// spätere Wahl, sobald neben dem Rest Volume und Code frei sind.
	frei := 22*bedarf.GiB - (bedarf.FestSumme() - bedarf.Rest()) - bedarf.VolumesKlein(alle, nil)
	if frei < bedarf.Rest()+bedarf.NextcloudNachtraeglich()+bedarf.Spielraum {
		t.Fatalf("25-GB-Server: spätere Wahl von Nextcloud passt nicht (frei %s)", bedarf.GBText(frei))
	}
	if err := speicherPruefung(frei, alle, nil, 0, false); err != nil {
		t.Fatal(err)
	}
}

// Abwahl von Nextcloud: Reihenfolge der Systembefehle, gelöschte Pfade und
// Zustand; ein noch eingehängtes Volume bricht ab, bevor etwas gelöscht wird.
func TestNextcloudAbwaehlen(t *testing.T) {
	dir := t.TempDir()
	altL, altS, altLauf, altPfade, altEin, altCS := ncZustandLaden, ncZustandSpeichern, ncAbwahlLauf, ncAbwahlPfade, ncEingehaengt, caddyUndStartseite
	t.Cleanup(func() {
		ncZustandLaden, ncZustandSpeichern, ncAbwahlLauf, ncAbwahlPfade, ncEingehaengt, caddyUndStartseite = altL, altS, altLauf, altPfade, altEin, altCS
	})
	st := &State{Phase: PhaseComplete, Steps: map[string]string{}, Inputs: StoredInputs{Domain: "familie.test", NextcloudBytes: 7_000_000_000}}
	var gespeichert *State
	ncZustandLaden = func() (*State, error) { k := *st; return &k, nil }
	ncZustandSpeichern = func(s *State) error { gespeichert = s; return nil }
	daten := filepath.Join(dir, "nc-state")
	os.MkdirAll(filepath.Join(daten, "config"), 0o700)
	ncAbwahlPfade = []string{daten}
	var befehle []string
	ncAbwahlLauf = func(_ context.Context, prog string, args ...string) error {
		befehle = append(befehle, prog+" "+strings.Join(args, " "))
		return nil
	}
	eingehaengt := true
	ncEingehaengt = func() bool { return eingehaengt }
	geschrieben := false
	caddyUndStartseite = func(_ context.Context, s *State) error {
		geschrieben = !s.Inputs.Nextcloud()
		return nil
	}
	if err := NextcloudAbwaehlen(context.Background(), func(int) {}); err == nil || !verzeichnisDa(filepath.Join(daten, "config")) {
		t.Fatalf("eingehängtes Volume: Abbruch erwartet, nichts gelöscht (%v)", err)
	}
	eingehaengt, befehle = false, nil
	if err := NextcloudAbwaehlen(context.Background(), func(int) {}); err != nil {
		t.Fatal(err)
	}
	alle := strings.Join(befehle, "\n")
	for _, want := range []string{"systemctl disable --now " + nextcloud.CronUnit, "systemctl disable --now " + nextcloud.PHPUnit,
		"mariadb --protocol=socket -e DROP DATABASE IF EXISTS `nextcloud`", "systemctl disable --now " + nextcloud.MountUnit,
		"systemctl mask --now mariadb.service valkey-server.service php8.4-fpm.service"} {
		if !strings.Contains(alle, want) {
			t.Errorf("Befehl fehlt: %q in\n%s", want, alle)
		}
	}
	if strings.Index(alle, "DROP DATABASE") > strings.Index(alle, "mask --now") {
		t.Error("Datenbank erst nach dem Maskieren gelöscht")
	}
	if _, err := os.Stat(daten); !errors.Is(err, os.ErrNotExist) || !geschrieben {
		t.Fatalf("Daten noch da oder Caddy nicht neu geschrieben: %v %v", err, geschrieben)
	}
	if gespeichert == nil || gespeichert.Inputs.Nextcloud() || gespeichert.Inputs.NextcloudBytes != 0 {
		t.Fatalf("Zustand %+v", gespeichert)
	}
}

func verzeichnisDa(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}
