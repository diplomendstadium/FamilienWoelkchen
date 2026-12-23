package main

import (
	"strings"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
)

// Bestätigung einer Netzänderung während eines Updates (SPEC.md 9.4): Bis v2.4
// blieb die Aufforderung im Auftragsdienst hängen, und das Terminal zeigte sie nie.
func TestNetzAnsage(t *testing.T) {
	start := time.Date(2026, 12, 23, 21, 0, 0, 0, time.UTC)
	neu := func(terminal bool) (*netzAnsage, *install.NetzWarten, *time.Time, *[]string, *[]string) {
		w, uhr := &install.NetzWarten{Port: 2222}, start
		var zeilen, taetig []string
		return &netzAnsage{lesen: func() install.NetzWarten { return *w }, jetzt: func() time.Time { return uhr },
			zeile: func(s string) { zeilen = append(zeilen, s) }, taetigkeit: func(s string) { taetig = append(taetig, s) }, terminal: terminal}, w, &uhr, &zeilen, &taetig
	}

	// Ohne Netzänderung bleibt die Ansage still.
	a, w, uhr, zeilen, taetig := neu(true)
	if a.takt() || len(*zeilen) != 0 {
		t.Fatal("Aufforderung ohne Netzänderung")
	}
	// Sobald der Installer wartet: genau eine Aufforderung mit Befehl, Port und Ende der Frist.
	w.Seit = start
	*uhr = start.Add(2 * time.Second)
	for range 3 {
		if !a.takt() {
			t.Fatal("wartet nicht")
		}
	}
	if len(*zeilen) != 1 {
		t.Fatalf("%d Aufforderungen", len(*zeilen))
	}
	for _, s := range []string{"JETZT BESTÄTIGEN", "familienwoelkchen install --ssh-bestaetigen", "Port 2222", "bis 22:09 Uhr deutscher Zeit", "\a"} {
		if !strings.Contains((*zeilen)[0], s) {
			t.Errorf("Aufforderung ohne %q", s)
		}
	}
	if !strings.HasSuffix((*taetig)[2], "noch 8:58") {
		t.Errorf("Countdown: %q", (*taetig)[2])
	}
	// Bestätigt: einmalige Rückmeldung, danach Ruhe, auch solange die Dateien noch liegen.
	w.Bestaetigt = true
	if a.takt() || a.takt() || len(*zeilen) != 2 || !strings.Contains((*zeilen)[1], "Bestätigung angekommen") {
		t.Fatalf("%q", *zeilen)
	}

	// Der Installer räumt schneller auf, als die Anzeige nachsieht.
	a, w, _, zeilen, _ = neu(true)
	w.Seit = start
	a.takt()
	w.Seit = time.Time{}
	if a.takt() || !strings.Contains((*zeilen)[1], "Bestätigung angekommen") {
		t.Fatalf("%q", *zeilen)
	}

	// Frist verstrichen; ohne Terminal weder Glocke noch Countdown.
	a, w, _, zeilen, taetig = neu(false)
	w.Seit = start
	a.takt()
	if strings.Contains((*zeilen)[0], "\a") || len(*taetig) != 0 {
		t.Fatal("Terminalzeichen ohne Terminal")
	}
	w.Seit, w.Zurueckgenommen = time.Time{}, true
	if a.takt() || !strings.Contains((*zeilen)[1], "zurückgesetzt") || strings.Contains((*zeilen)[1], "angekommen") {
		t.Fatalf("%q", *zeilen)
	}

	// Eine alte, liegengebliebene Änderung löst keine Aufforderung aus.
	a, w, uhr, zeilen, _ = neu(true)
	w.Seit = start
	*uhr = start.Add(install.BestaetigungsFrist)
	if a.takt() || len(*zeilen) != 0 {
		t.Fatal("Aufforderung nach Ablauf der Frist")
	}
}
