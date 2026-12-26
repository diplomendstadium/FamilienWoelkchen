package main

import (
	"os"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
)

func TestWarteText(t *testing.T) {
	ja, nein := func() bool { return true }, func() bool { return false }
	if s := warteText(job.Job{WartetAuf: "Karte für GPS laden"}, nein); !strings.Contains(s, "„Karte für GPS laden“") {
		t.Error(s)
	}
	if s := warteText(job.Job{}, ja); !strings.Contains(s, "Installation") {
		t.Error(s)
	}
	if s := warteText(job.Job{}, nein); s != "" {
		t.Error(s)
	}
}

// Der Jobausführer hält seine Sperre selbst. Jeder Installer, den er startet,
// muss das wissen, sonst wartete er auf seinen eigenen Aufrufer.
func TestInstallerAusAuftragKenntSperre(t *testing.T) {
	for _, p := range []string{"komponenten.go", "../../internal/aktualisierung/aktualisierung.go"} {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if n, m := strings.Count(string(b), "cmd.Env = "), strings.Count(string(b), "install.JobUmgebung}"); n != 1 || m != n {
			t.Errorf("%s: %d Aufrufe, %d mit Kennzeichen", p, n, m)
		}
	}
	// Die Sperre kommt vor allem anderen: vor Rücknahme, Aufräumen, Zeitplan.
	b, _ := os.ReadFile("betrieb.go")
	s := string(b)
	i := strings.Index(s, "install.JobsSperren()")
	for _, spaeter := range []string{"updateFortsetzen(ctx, stderr); !weiter", "nextcloud.Aufraeumen(", "zeitplan(ctx, l, time.Now())"} {
		if j := strings.Index(s, spaeter); i < 0 || j < i {
			t.Errorf("%q vor der Sperre", spaeter)
		}
	}
}
