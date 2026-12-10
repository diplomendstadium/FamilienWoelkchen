package main

import (
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/preflight"
)

// T54: Die Befunde einer gescheiterten Vorprüfung kommen aus der echten
// Berichtsausgabe; OK, Hinweise und Warnungen bleiben weg.
func TestVorpruefungsBefunde(t *testing.T) {
	r := preflight.Report{Results: []preflight.Result{
		{Status: preflight.OK, Bereich: "System", Voraussetzung: "Debian 13"},
		{Status: preflight.Warnung, Bereich: "System", Voraussetzung: "Arbeitsspeicher knapp", Code: "PF_RAM", Beobachtet: "3 GiB"},
		{Status: preflight.Fehler, Bereich: "Domain", Voraussetzung: "pad.familie.test zeigt auf diesen Server", Code: "PF_DNS_A_FALSCH",
			Beobachtet: "kein A-Eintrag", Soll: "A-Eintrag auf 192.0.2.1", Abhilfe: []string{"Eintrag beim Anbieter setzen", "Vorprüfung wiederholen"}},
		{Status: preflight.Hinweis, Bereich: "Domain", Voraussetzung: "IPv6 nicht gewählt"},
		{Status: preflight.NichtGeprueft, Bereich: "Domain", Voraussetzung: "Zertifikat für pad.", Code: "PF_FOLGE"},
	}}
	var b strings.Builder
	r.Print(&b)
	got := strings.Join(vorpruefungsBefunde(b.String()), "\n")
	for _, want := range []string{"[FEHLER] pad.familie.test zeigt auf diesen Server (Code PF_DNS_A_FALSCH)", "Beobachtet: kein A-Eintrag",
		"Erforderlich: A-Eintrag auf 192.0.2.1", "1. Eintrag beim Anbieter setzen", "[NICHT GEPRÜFT] Zertifikat für pad."} {
		if !strings.Contains(got, want) {
			t.Errorf("fehlt %q in\n%s", want, got)
		}
	}
	for _, nicht := range []string{"Debian 13", "Arbeitsspeicher", "IPv6 nicht gewählt", "NICHT bestanden"} {
		if strings.Contains(got, nicht) {
			t.Errorf("enthält %q:\n%s", nicht, got)
		}
	}
	if n := len(vorpruefungsBefunde(strings.Repeat(b.String(), 30))); n > 40 {
		t.Errorf("%d Zeilen", n)
	}
}
