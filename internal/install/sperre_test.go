package install

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
)

func sperrUmgebung(t *testing.T) (betriebsspeicher string, js *job.Store) {
	t.Helper()
	d := t.TempDir()
	altS, altJ, altT, altW := sperrPfad, jobsPfad, jobsTakt, jobsWartezeit
	t.Cleanup(func() { sperrPfad, jobsPfad, jobsTakt, jobsWartezeit = altS, altJ, altT, altW })
	sperrPfad, jobsPfad, jobsTakt = filepath.Join(d, "i"), filepath.Join(d, "j"), 5*time.Millisecond
	t.Setenv("FW_JOBAUSFUEHRER", "")
	p := filepath.Join(d, "b.db")
	db, err := betriebdb.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return p, &job.Store{DB: db}
}

func laufend(t *testing.T, js *job.Store, art string) int64 {
	t.Helper()
	ctx := context.Background()
	id, err := js.Anlegen(ctx, art, "root")
	if err != nil {
		t.Fatal(err)
	}
	for _, z := range []string{job.Preflight, job.Running} {
		if err := js.Setze(ctx, id, z); err != nil {
			t.Fatal(err)
		}
	}
	js.Herzschlag(ctx, id)
	return id
}

// Installer und Jobausführer schließen sich aus (Prüfung v2.6, H01).
func TestSperrenGegenJobausfuehrer(t *testing.T) {
	p, js := sperrUmgebung(t)
	ctx := context.Background()
	var out bytes.Buffer

	// Installer läuft: Der Jobausführer bekommt seine Sperre nicht.
	frei, code := sperren(ctx, &out, p)
	if code != 0 || out.Len() != 0 {
		t.Fatal(code, out.String())
	}
	if _, ok, err := JobsSperren(); ok || err != nil {
		t.Fatal("Jobausführer läuft neben dem Installer", err)
	}
	if !Laeuft() {
		t.Error("Installer nicht erkannt")
	}
	// Ein zweiter Installer und eine Wiederherstellung kommen nicht dazwischen.
	if _, ok, _ := Sperren(); ok {
		t.Error("Wiederherstellung neben dem Installer")
	}
	frei()
	if Laeuft() {
		t.Error("Sperre nicht freigegeben")
	}

	// Jobausführer arbeitet: Der Installer wartet, nennt den Auftrag und
	// beginnt erst danach.
	id := laufend(t, js, "gps-karte")
	jf, ok, err := JobsSperren()
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	fertig := make(chan int, 1)
	var out2 bytes.Buffer
	go func() {
		f, c := sperren(ctx, &out2, p)
		f()
		fertig <- c
	}()
	select {
	case <-fertig:
		t.Fatal("Installer hat nicht gewartet")
	case <-time.After(60 * time.Millisecond):
	}
	js.Abschluss(ctx, id, job.Succeeded, "", "")
	jf()
	if c := <-fertig; c != 0 || strings.Count(out2.String(), "Karte für GPS laden") != 1 {
		t.Errorf("Code %d, Ausgabe %q", c, out2.String())
	}
}

func TestSperrenAbbruchUndFrist(t *testing.T) {
	p, _ := sperrUmgebung(t)
	jf, _, _ := JobsSperren()
	defer jf()
	ctx, stop := context.WithCancel(context.Background())
	stop()
	var out bytes.Buffer
	if _, c := sperren(ctx, &out, p); c != ExitStep || !strings.Contains(out.String(), "nichts verändert") {
		t.Error(c, out.String())
	}
	jobsWartezeit = 0
	out.Reset()
	if _, c := sperren(context.Background(), &out, p); c != ExitStep || !strings.Contains(out.String(), "nicht fertig") {
		t.Error(c, out.String())
	}
}

// Den Installer, den der Jobausführer selbst startet, darf dessen Sperre
// nicht aufhalten; die Installersperre gilt weiter.
func TestSperrenVomJobausfuehrer(t *testing.T) {
	p, _ := sperrUmgebung(t)
	jf, _, _ := JobsSperren()
	defer jf()
	k, w, _ := strings.Cut(JobUmgebung, "=")
	t.Setenv(k, w)
	frei, c := sperren(context.Background(), &bytes.Buffer{}, p)
	if c != 0 {
		t.Fatal("Installer aus dem Jobausführer blockiert")
	}
	defer frei()
	if _, c := sperren(context.Background(), &bytes.Buffer{}, p); c == 0 {
		t.Error("zwei Installer zugleich")
	}
}

// Wiederherstellung und Vollbackup laufen in eigenen Prozessen.
func TestSperrenNebenEigenenDiensten(t *testing.T) {
	p, js := sperrUmgebung(t)
	id := laufend(t, js, "restore")
	var out bytes.Buffer
	if _, c := sperren(context.Background(), &out, p); c == 0 || !strings.Contains(out.String(), "Wiederherstellung") {
		t.Error(c, out.String())
	}
	js.Abschluss(context.Background(), id, job.Succeeded, "", "")
	frei, c := sperren(context.Background(), &out, p)
	if c != 0 {
		t.Error("nach dem Ende noch blockiert")
	}
	frei()
	// Beschädigter oder fehlender Betriebsspeicher hält eine Reparatur nicht auf.
	kaputt := filepath.Join(t.TempDir(), "k.db")
	os.WriteFile(kaputt, []byte("keine Datenbank"), 0o600)
	for _, x := range []string{kaputt, kaputt + ".fehlt"} {
		f, c := sperren(context.Background(), &out, x)
		if c != 0 {
			t.Error(x)
		}
		f()
	}
}

// Ohne eigene Abhilfe nennt der Installer allgemeine Schritte (SPEC.md 9.3).
func TestReportNieOhneAbhilfe(t *testing.T) {
	var out bytes.Buffer
	in := &installer{out: &out}
	if c := in.report(&sysxFehler{}, "Nextcloud"); c != ExitStep || !strings.Contains(out.String(), "So behebst du das:\n    1. ") || !strings.Contains(out.String(), "diagnose") {
		t.Error(c, out.String())
	}
}

type sysxFehler struct{}

func (*sysxFehler) Error() string { return "tar endete mit Code 2" }
