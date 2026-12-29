package aktualisierung

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
)

// labor baut eine Installation v1.0 in einem Testordner nach.
type labor struct {
	t        *testing.T
	dir, cp  string
	u        *Updater
	aufrufe  []string
	kindCode int
	stand    *install.State
	neuCode  map[string]int // Exitcode der neuen Freigabe: „vorpruefung“, „neu“
	zeilen   []string       // Ausgabe der neuen Freigabe
}

func neuesLabor(t *testing.T) *labor {
	t.Helper()
	l := &labor{t: t, dir: t.TempDir(), stand: &install.State{Version: "v1.0", Phase: install.PhaseComplete}}
	p := func(n string) string { return filepath.Join(l.dir, n) }
	alt := ort
	t.Cleanup(func() { ort = alt })
	ort = orte{checkpoints: p("checkpoint"), binLink: p("bin"), optDir: p("opt"), zustand: p("installation.json"), konfig: p("verwaltung.json"),
		betrieb: p("betrieb.db"), datenDir: func(d string) string { return p("daten-" + d) }, dbPfad: func(d string) string { return p("daten-" + d + "/" + d + ".db") },
		etherpadDB: p("etherpad/etherpad.db"),
		systemctl: func(_ context.Context, a ...string) error {
			l.aufrufe = append(l.aufrufe, strings.Join(a, " "))
			return nil
		},
		kind: func(_ context.Context, prog string, _ func(), a ...string) (int, error) {
			ziel, _ := os.Readlink(prog)
			l.aufrufe = append(l.aufrufe, "installer "+filepath.Base(ziel)+" "+strings.Join(a, " "))
			return l.kindCode, nil
		},
		neu: func(_ context.Context, prog string, zeile func(string), a ...string) (int, error) {
			art := "neu"
			if slices.Contains(a, "--check") {
				art = "vorpruefung"
			}
			l.aufrufe = append(l.aufrufe, art)
			for _, z := range l.zeilen {
				zeile(z)
			}
			return l.neuCode[art], nil
		},
		entpacken: func(_, dir, _ string) error { return os.MkdirAll(dir, 0o700) },
		geladen:   func() (*install.State, error) { return l.stand, nil }}
	for _, d := range append([]string{"etherpad", "opt/v2.0"}, "daten-admin", "daten-mail", "daten-vpn") {
		if err := os.MkdirAll(p(d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	l.schreibe("alt")
	os.Symlink(p("opt/v1.0"), ort.binLink)
	db, err := sql.Open("sqlite", "file:"+ort.betrieb)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`CREATE TABLE stand (wert TEXT); INSERT INTO stand VALUES ('alt')`); err != nil {
		t.Fatal(err)
	}
	l.u = &Updater{DB: db}
	l.cp = filepath.Join(ort.checkpoints, "7")
	return l
}

func (l *labor) dateien() []string {
	return []string{ort.zustand, ort.konfig, ort.dbPfad("admin"), ort.dbPfad("mail"), ort.dbPfad("vpn"), ort.dbPfad("vpn") + "-wal", ort.etherpadDB}
}

func (l *labor) schreibe(inhalt string) {
	for _, p := range l.dateien() {
		if err := os.WriteFile(p, []byte(inhalt), 0o600); err != nil {
			l.t.Fatal(err)
		}
	}
}

func (l *labor) checkpoint(mitEtherpad bool) {
	l.t.Helper()
	if err := l.u.checkpoint(context.Background(), l.cp, version.MustParse("v1.0"), version.MustParse("v2.0"), mitEtherpad); err != nil {
		l.t.Fatal(err)
	}
}

// installieren stellt nach, was der neue Installer bis zum Absturz ändert.
func (l *labor) installieren() {
	l.schreibe("neu")
	os.WriteFile(ort.dbPfad("admin")+"-wal", []byte("neu"), 0o600)
	os.Remove(ort.binLink)
	os.Symlink(filepath.Join(l.dir, "opt/v2.0"), ort.binLink)
	l.u.DB.Exec(`UPDATE stand SET wert = 'neu'`)
	l.u.DB.Close()
	l.stand = &install.State{Version: "v2.0", Phase: install.PhaseIncomplete}
	l.aufrufe = nil
}

func (l *labor) altPruefen(mitEtherpad bool) {
	l.t.Helper()
	for _, p := range l.dateien() {
		soll := "alt"
		if p == ort.etherpadDB && !mitEtherpad {
			soll = "neu"
		}
		if b, _ := os.ReadFile(p); string(b) != soll {
			l.t.Errorf("%s: %q, erwartet %q", filepath.Base(p), b, soll)
		}
	}
	if _, err := os.Stat(ort.dbPfad("admin") + "-wal"); !errors.Is(err, os.ErrNotExist) {
		l.t.Error("Journal der neuen Version übrig: es würde auf die alte Datenbank angewendet")
	}
	if z, _ := os.Readlink(ort.binLink); filepath.Base(z) != "v1.0" {
		l.t.Errorf("Programm %s", z)
	}
	db, _ := sql.Open("sqlite", "file:"+ort.betrieb)
	defer db.Close()
	var w string
	if err := db.QueryRow(`SELECT wert FROM stand`).Scan(&w); err != nil || w != "alt" {
		l.t.Errorf("Betriebsspeicher %q %v", w, err)
	}
	if !slices.Contains(l.aufrufe, "installer v1.0 install --nicht-interaktiv") {
		l.t.Errorf("Installer der alten Version fehlt: %q", l.aufrufe)
	}
}

func TestAbsturzWaehrendInstallation(t *testing.T) {
	for _, mitEtherpad := range []bool{false, true} {
		l := neuesLabor(t)
		if _, ok := Unterbrochen(); ok {
			t.Fatal("unterbrochener Lauf ohne Checkpoint")
		}
		l.checkpoint(mitEtherpad)
		l.installieren()
		cp, ok := Unterbrochen()
		if !ok || cp != l.cp {
			t.Fatalf("Lauf nicht erkannt: %q", cp)
		}
		zurueck, err := Fortsetzen(context.Background(), cp, nil)
		if err != nil || !zurueck {
			t.Fatal(zurueck, err)
		}
		l.altPruefen(mitEtherpad)
		if mitEtherpad && !(slices.Contains(l.aufrufe, "stop familienwoelkchen-etherpad.service") && l.aufrufe[len(l.aufrufe)-1] == "start familienwoelkchen-etherpad.service") {
			t.Errorf("Etherpad nicht angehalten und gestartet: %q", l.aufrufe)
		}
		if ph, z := LaufErgebnis(7); ph != PhaseZurueckgenommen || z != "v2.0" {
			t.Errorf("Ergebnis %q %q", ph, z)
		}
		if _, err := os.Stat(filepath.Join(ort.optDir, "v2.0")); err == nil {
			t.Error("Programm der neuen Version übrig")
		}
		if _, ok := Unterbrochen(); ok {
			t.Error("Lauf gilt weiter als unterbrochen")
		}
	}
}

// Ein zweiter Absturz während der Rücknahme setzt neu an, aber nicht endlos.
func TestAbsturzWaehrendRuecknahme(t *testing.T) {
	l := neuesLabor(t)
	l.checkpoint(true)
	l.installieren()
	v, _ := leseVermerk(l.cp)
	v.Phase, v.Versuche = PhaseRuecknahme, 1
	v.schreiben(l.cp)
	os.WriteFile(ort.zustand, []byte("halb"), 0o600)
	if _, err := Fortsetzen(context.Background(), l.cp, nil); err != nil {
		t.Fatal(err)
	}
	l.altPruefen(true)

	l = neuesLabor(t)
	l.checkpoint(false)
	l.installieren()
	l.kindCode = 1
	for i := range MaxVersuche {
		if _, ok := Unterbrochen(); !ok {
			t.Fatalf("Versuch %d: Lauf nicht mehr erkannt", i)
		}
		if _, err := Fortsetzen(context.Background(), l.cp, nil); err == nil {
			t.Fatal("Fehler des Installers verschwiegen")
		}
	}
	if _, ok := Unterbrochen(); ok {
		t.Error("endlose Rücknahme")
	}
	if ph, _ := LaufErgebnis(7); ph != PhaseOffen {
		t.Errorf("Phase %q", ph)
	}

	// Alle Versuche schon verbraucht: Die Verwaltungsdienste laufen trotzdem
	// wieder, statt bis zum nächsten Seitenaufruf zu fehlen (v2.10).
	l = neuesLabor(t)
	l.checkpoint(false)
	l.installieren()
	v, _ = leseVermerk(l.cp)
	v.Phase, v.Versuche = PhaseRuecknahme, MaxVersuche
	v.schreiben(l.cp)
	l.aufrufe = nil
	if zurueck, err := Fortsetzen(context.Background(), l.cp, nil); err != nil || zurueck {
		t.Fatal(zurueck, err)
	}
	for _, d := range verwaltungsdienste {
		if !strings.Contains(strings.Join(l.aufrufe, "\n"), "start familienwoelkchen-verwaltung@"+d+".service") {
			t.Errorf("%s nicht gestartet: %q", d, l.aufrufe)
		}
	}
}

func TestAbsturzVorUndNachInstallation(t *testing.T) {
	// Checkpoint noch unvollständig: nichts zurückspielen, nur Dienste starten.
	l := neuesLabor(t)
	l.checkpoint(true)
	v, _ := leseVermerk(l.cp)
	v.Phase, v.Vollstaendig = PhaseSichern, ""
	v.schreiben(l.cp)
	l.schreibe("weiter")
	l.aufrufe = nil
	if zurueck, err := Fortsetzen(context.Background(), l.cp, nil); err != nil || zurueck {
		t.Fatal(zurueck, err)
	}
	if b, _ := os.ReadFile(ort.dbPfad("mail")); string(b) != "weiter" {
		t.Error("ohne Installation zurückgespielt")
	}
	if len(l.aufrufe) != 4 || !strings.HasPrefix(l.aufrufe[0], "start ") {
		t.Errorf("Dienste: %q", l.aufrufe)
	}
	if _, err := os.Stat(l.cp); err == nil {
		t.Error("unvollständiger Checkpoint übrig")
	}
	// Installer war schon fertig: Das Update gilt.
	l = neuesLabor(t)
	l.checkpoint(false)
	l.installieren()
	l.stand.Phase = install.PhaseComplete
	if zurueck, err := Fortsetzen(context.Background(), l.cp, nil); err != nil || zurueck {
		t.Fatal(zurueck, err)
	}
	if b, _ := os.ReadFile(ort.dbPfad("mail")); string(b) != "neu" {
		t.Error("fertiges Update zurückgenommen")
	}
	if ph, _ := LaufErgebnis(7); ph != PhaseFertig {
		t.Errorf("Phase %q", ph)
	}
}

// Ohne synchronisierte Uhr scheitert jeder Installer: Warten zählt nicht als
// Versuch.
func TestFortsetzenOhneUhr(t *testing.T) {
	l := neuesLabor(t)
	l.checkpoint(false)
	l.installieren()
	w, k := UhrWartezeit, UhrTakt
	UhrWartezeit, UhrTakt = 20*time.Millisecond, 5*time.Millisecond
	defer func() { UhrWartezeit, UhrTakt = w, k }()
	if _, err := Fortsetzen(context.Background(), l.cp, func(context.Context) (float64, error) { return 0, errors.New("keine Uhr") }); err == nil {
		t.Fatal("ohne Uhr begonnen")
	}
	if v, _ := leseVermerk(l.cp); v.Phase != PhaseInstallation || v.Versuche != 0 {
		t.Errorf("Vermerk %+v", v)
	}
}

func TestAltbestandMarkieren(t *testing.T) {
	l := neuesLabor(t)
	l.checkpoint(false)
	os.WriteFile(filepath.Join(l.cp, "checkpoint.json"), []byte(`{"programm":"`+filepath.Join(l.dir, "opt/v1.0")+`","version":"v1.0","vollstaendig":"ja"}`), 0o600)
	if _, ok := Unterbrochen(); ok {
		t.Fatal("abgeschlossener Checkpoint einer alten Version gilt als unterbrochen")
	}
	if ok, err := AltbestandMarkieren(7); ok || err != nil {
		t.Fatalf("vollständige Installation markiert: %v %v", ok, err)
	}
	l.installieren()
	if ok, err := AltbestandMarkieren(7); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if _, err := Fortsetzen(context.Background(), l.cp, nil); err != nil {
		t.Fatal(err)
	}
	l.altPruefen(false)
}

func TestCheckpointsAufraeumen(t *testing.T) {
	l := neuesLabor(t)
	jetzt := time.Now()
	setze := func(nr, phase string) string {
		p := filepath.Join(ort.checkpoints, nr)
		os.MkdirAll(p, 0o700)
		Vermerk{Version: "v1.0", Phase: phase}.schreiben(p)
		return p
	}
	fertig, alt, offen, laeuft := setze("1", PhaseFertig), setze("2", ""), setze("3", PhaseOffen), setze("4", PhaseInstallation)
	da := func(p string) bool { _, err := os.Stat(p); return err == nil }
	CheckpointsAufraeumen(jetzt.Add(47 * time.Hour))
	if !da(fertig) || !da(alt) {
		t.Error("vor Ablauf gelöscht")
	}
	l.stand.Phase = install.PhaseIncomplete
	if err := CheckpointsAufraeumen(jetzt.Add(49 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if da(fertig) || da(alt) {
		t.Error("nach 48 Stunden übrig, obwohl die Installation unvollständig ist")
	}
	if !da(offen) || !da(laeuft) {
		t.Error("einziger Rückweg gelöscht")
	}
	l.stand.Phase = install.PhaseComplete
	CheckpointsAufraeumen(jetzt.Add(49 * time.Hour))
	if da(offen) || !da(laeuft) {
		t.Error("offene Rücknahme nach Reparatur")
	}
}

// Ein Dienst darf dem Checkpoint keine fremde Datei unterschieben.
func TestCheckpointFolgtKeinemSymlink(t *testing.T) {
	l := neuesLabor(t)
	os.Remove(ort.dbPfad("mail"))
	os.Symlink("/etc/passwd", ort.dbPfad("mail"))
	if err := l.u.checkpoint(context.Background(), l.cp, version.MustParse("v1.0"), version.MustParse("v2.0"), false); err == nil {
		t.Fatal("Symlink eines Dienstes gefolgt")
	}
}

func (l *labor) umstellen() (bool, Ausgang) {
	l.t.Helper()
	l.aufrufe = nil
	fertig, a, err := l.u.umstellen(context.Background(), 7, Ausgang{Version: version.MustParse("v2.0")}, l.dir, "x.tar.gz", version.MustParse("v1.0"), false, stumm{})
	if err != nil {
		l.t.Fatal(err)
	}
	return fertig, a
}

// Lehnt die neue Freigabe schon bei der Vorprüfung ab, steht kein Dienst still
// und nichts ist zurückzunehmen (Vorfall v2.7: 7 GiB frei, beide Installer
// lehnten nach dem Anhalten ab).
func TestVorpruefungVorDemAnhalten(t *testing.T) {
	l := neuesLabor(t)
	l.neuCode = map[string]int{"vorpruefung": install.ExitPreflight}
	l.zeilen = []string{`{"ereignis":"schritt"}`, "  [OK] Architektur: amd64", "  [FEHLER] Speicherplatz (Code PF_RES_PLATTE)"}
	fertig, a := l.umstellen()
	if fertig || a.Zustand != "zurueckgestellt" || a.Grund != "vorpruefung" || !slices.Equal(a.Befunde, []string{"Speicherplatz (Code PF_RES_PLATTE)"}) {
		t.Fatalf("%v %+v", fertig, a)
	}
	if !slices.Equal(l.aufrufe, []string{"vorpruefung"}) {
		t.Errorf("Dienste angefasst: %q", l.aufrufe)
	}
	if _, err := os.Stat(filepath.Join(ort.optDir, "v2.0")); err == nil {
		t.Error("Programm der neuen Version übrig")
	}
	if _, err := os.Stat(l.cp); err == nil {
		t.Error("Checkpoint ohne Änderung angelegt")
	}
}

// Mit bestandener Vorprüfung: erst dann anhalten, sichern, installieren.
func TestUmstellen(t *testing.T) {
	l := neuesLabor(t)
	if fertig, a := l.umstellen(); !fertig || a.Zustand != "" {
		t.Fatalf("%v %+v", fertig, a)
	}
	if n := len(l.aufrufe); l.aufrufe[0] != "vorpruefung" || !strings.HasPrefix(l.aufrufe[1], "stop ") || l.aufrufe[n-1] != "neu" {
		t.Errorf("Reihenfolge %q", l.aufrufe)
	}
	// Firewalländerung ohne Bestätigung: Dienste laufen wieder, kein Checkpoint.
	l = neuesLabor(t)
	l.neuCode = map[string]int{"neu": install.ExitUpdateNetz}
	if fertig, a := l.umstellen(); fertig || a.Grund != "netz" || !strings.HasPrefix(l.aufrufe[len(l.aufrufe)-1], "start ") {
		t.Errorf("%v %+v %q", fertig, a, l.aufrufe)
	}
	if _, err := os.Stat(l.cp); err == nil {
		t.Error("Checkpoint übrig")
	}
}

// Scheitern neuer und alter Installer, laufen die Dienste trotzdem wieder.
func TestOffeneRuecknahmeStartetDienste(t *testing.T) {
	l := neuesLabor(t)
	l.neuCode = map[string]int{"neu": 1}
	l.kindCode = install.ExitPreflight
	if fertig, a := l.umstellen(); fertig || a.Zustand != "offen" {
		t.Fatalf("%v %+v", fertig, a)
	}
	i := slices.Index(l.aufrufe, "installer v1.0 install --nicht-interaktiv")
	for _, d := range verwaltungsdienste {
		if j := slices.Index(l.aufrufe, "start familienwoelkchen-verwaltung@"+d+".service"); i < 0 || j < i {
			t.Errorf("%s nicht gestartet: %q", d, l.aufrufe)
		}
	}
}

// Der alte Installer erfährt über die Umgebung, dass er zurücknimmt.
func TestRuecknahmeUmgebung(t *testing.T) {
	var z []string
	sh := []string{"-c", "echo rueck=$FW_RUECKNAHME job=$FW_JOBAUSFUEHRER"}
	if code, err := kindMit(context.Background(), []string{install.RuecknahmeUmgebung}, "/bin/sh", func(s string) { z = append(z, s) }, sh...); code != 0 || err != nil {
		t.Fatal(code, err)
	}
	kind(context.Background(), "/bin/sh", func(s string) { z = append(z, s) }, sh...)
	if !slices.Equal(z, []string{"rueck=1 job=1", "rueck= job=1"}) {
		t.Errorf("%q", z)
	}
}
