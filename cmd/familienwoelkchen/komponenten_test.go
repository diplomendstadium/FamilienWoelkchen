package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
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

func TestAbbruchBefunde(t *testing.T) {
	aus := "Schritt 12\n\nDie Einrichtung wurde im Schritt „Etherpad“ beendet.\n  Ursache: Node.js fehlt\n  So behebst du das:\n    1. Den Aufruf wiederholen.\nDie Installation ist als unvollständig markiert. Nach der Korrektur …\n"
	got := abbruchBefunde(aus)
	want := []string{"Die Einrichtung wurde im Schritt „Etherpad“ beendet.", "Ursache: Node.js fehlt", "So behebst du das:", "1. Den Aufruf wiederholen."}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("%q", got)
	}
}

func TestAnwahlMoeglich(t *testing.T) {
	st := &install.State{Phase: install.PhaseComplete}
	if !anwahlMoeglich(st) {
		t.Fatal("fertige Installation")
	}
	st = &install.State{Phase: install.PhaseIncomplete, Steps: map[string]string{"netz": "erledigt", "zugaenge": "erledigt", "pakete": "fehlgeschlagen"}}
	st.Inputs.Etherpad = true
	if !anwahlMoeglich(st) {
		t.Fatal("abgebrochene Wiederwahl: Wiederholung muss gehen")
	}
	st.Steps["zugaenge"] = ""
	if anwahlMoeglich(st) {
		t.Fatal("Erstinstallation nie fertig geworden")
	}
	st = &install.State{Phase: install.PhaseIncomplete, Steps: map[string]string{"netz": "erledigt", "zugaenge": "erledigt"}}
	if anwahlMoeglich(st) {
		t.Fatal("Etherpad nicht gewählt")
	}
}

// Die Abwahlschalter bis v1.10 enden mit einem Hinweis auf --komponenten.
func TestVeralteteAbwahlschalter(t *testing.T) {
	for _, n := range []string{"--ohne-etherpad", "--ohne-lernspiele", "--ohne-tor", "--ohne-dnsfilter"} {
		var out, errb bytes.Buffer
		if code := installCmd([]string{"--domain", "familie.test", n}, &out, &errb); code != install.ExitUsage ||
			!strings.Contains(errb.String(), "seit v2.0 nicht mehr") || !strings.Contains(errb.String(), "--komponenten") {
			t.Errorf("%s: %d %q", n, code, errb.String())
		}
	}
}
