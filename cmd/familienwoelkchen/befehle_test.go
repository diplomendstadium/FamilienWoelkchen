package main

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
)

// TestBefehlsempfehlungen prüft jede Empfehlung „sudo familienwoelkchen …“ in
// Oberflächen, Meldungen, Selbsttests und Dokumenten gegen die Befehle, die es
// wirklich gibt: Unterbefehl, Zugang von account-reset, Dienst von diagnose
// und Optionen von install (v2.2: die Loginseite der Tor-Freigaben empfahl
// „account-reset tordateien“, Selbsttests nicht vorhandene Diagnosedienste).
func TestBefehlsempfehlungen(t *testing.T) {
	var hilfe bytes.Buffer
	installCmd([]string{"-h"}, io.Discard, &hilfe)
	installOpt := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^\s+-([a-z0-9-]+)`).FindAllStringSubmatch(hilfe.String(), -1) {
		installOpt[m[1]] = true
	}
	if !installOpt["ssh-bestaetigen"] || !installOpt["mit-nextcloud"] {
		t.Fatalf("Optionen von install nicht ermittelt: %v", installOpt)
	}
	alleDiagnose := strings.Join(diagnoseNamen(), "|")
	alleZugaenge := strings.Join(resetZugaenge, "|")

	// Ein Befehlswort: Optionen, Wörter aus Kleinbuchstaben, Platzhalter in
	// Großbuchstaben und Alternativen; alles andere ist schon Fließtext.
	wort := regexp.MustCompile(`^(\[?--?[a-z0-9-]+\]?|[a-z0-9][a-z0-9|-]*|[A-Z][A-Z0-9_.|]*|\{\{\.[A-Za-z]+\}\})$`)
	pruefe := func(ort string, w []string) string {
		if len(w) == 0 {
			return "Unterbefehl fehlt"
		}
		arg := ""
		if len(w) > 1 {
			arg = w[1]
		}
		switch w[0] {
		case "version", "status", "selbsttest", "integritaet":
		case "install":
			for _, x := range w[1:] {
				if strings.HasPrefix(x, "--") && !installOpt[strings.TrimPrefix(x, "--")] {
					return "install kennt " + x + " nicht"
				}
			}
		case "update":
			if arg != "" && arg != "--netz-bestaetigen" && arg != "[--netz-bestaetigen]" {
				return "update kennt " + arg + " nicht"
			}
		case "restore":
			if arg != "--archiv" {
				return "restore verlangt --archiv"
			}
		case "nextcloud":
			if arg != "faktor-zuruecksetzen" && arg != "volume-vergroessern" {
				return "nextcloud kennt " + arg + " nicht"
			}
		case "diagnose":
			if _, ok := ereignis.DiagnoseDienste[arg]; !ok && arg != "" && arg != "DIENST" && arg != alleDiagnose {
				return "kein Diagnosedienst " + arg + " (möglich: " + alleDiagnose + ")"
			}
		case "sicherungsschluessel":
			if arg != "" && arg != "neu" && arg != "zeigen" && arg != "eintragen" && arg != "zeigen|neu|eintragen" {
				return "sicherungsschluessel kennt " + arg + " nicht"
			}
		case "account-reset":
			if !slices.Contains(resetZugaenge, arg) && arg != "" && arg != alleZugaenge && arg != "{{.Zugang}}" {
				return "kein Zugang " + arg + " (möglich: " + alleZugaenge + ")"
			}
		default:
			return "kein Unterbefehl für Menschen: " + w[0]
		}
		return ""
	}

	treffer := regexp.MustCompile(`sudo familienwoelkchen ([^\n“”"'` + "`" + `<]*)`)
	gesehen := 0
	pruefeDatei := func(pfad string) {
		b, err := os.ReadFile(pfad)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range treffer.FindAllStringSubmatch(string(b), -1) {
			var w []string
			for _, x := range strings.Fields(m[1]) {
				x = strings.TrimRight(x, ".,;:)")
				if !wort.MatchString(x) {
					break
				}
				w = append(w, x)
			}
			gesehen++
			if f := pruefe(pfad, w); f != "" {
				t.Errorf("%s: „sudo familienwoelkchen %s“: %s", pfad, strings.Join(w, " "), f)
			}
		}
	}
	wurzel := filepath.Join("..", "..")
	for _, d := range []string{"internal", "cmd"} {
		filepath.WalkDir(filepath.Join(wurzel, d), func(p string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if e.IsDir() {
				if strings.Contains(p, "werkzeuge") {
					return filepath.SkipDir
				}
				return nil
			}
			if (strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go")) || strings.HasSuffix(p, ".html") || strings.HasSuffix(p, ".tmpl") {
				pruefeDatei(p)
			}
			return nil
		})
	}
	for _, p := range []string{"README.md", "SPEC.md", "docs/dienstkonten.md"} {
		pruefeDatei(filepath.Join(wurzel, p))
	}
	if gesehen < 100 {
		t.Fatalf("nur %d Empfehlungen gefunden; Suche defekt?", gesehen)
	}
}
