// Command fw-release ist das lokale Releasewerkzeug des Herausgebers
// (SPEC.md Abschnitt 26), aufgerufen über tools/release. Es läuft nie auf dem
// Produktivserver, liest nie private Signierschlüssel des Herausgebers und
// signiert keine Releasebuilds.
//
// Unterbefehle:
//
//	etherpad          Etherpad-Bündel bauen (Fremdkomponente in U1)
//	prepare           Freigabedateien ohne Signatur erzeugen
//	verify            signierte Freigabe lokal vollständig prüfen
//	verify-published  GitHub-Draft/Release gegen die lokal geprüften Bytes prüfen
//	testkey           Testschlüssel für Testbuilds erzeugen (nur Entwicklung)
//	sign-test         Testbuild mit dem Testschlüssel signieren (nie Releasebuilds)
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

type command struct {
	name string
	run  func(args []string, stdout, stderr io.Writer) error
	help string
}

var commands = []command{
	{"etherpad", cmdEtherpad, "reproduzierbares Etherpad-Bündel bauen und gegen release/etherpad.json prüfen"},
	{"etherpad-lockfile", cmdEtherpadLockfile, "Lockfile-Patch zu etherpad/abhaengigkeiten/overrides.yaml erneuern"},
	{"prepare", cmdPrepare, "Freigabedateien ohne Signatur erzeugen"},
	{"verify", cmdVerify, "signierte Freigabe lokal vollständig prüfen"},
	{"verify-published", cmdVerifyPublished, "veröffentlichte Dateien gegen die lokal geprüften Bytes prüfen"},
	{"testkey", cmdTestkey, "Testschlüssel für Testbuilds erzeugen"},
	{"sign-test", cmdSignTest, "Testbuild mit dem Testschlüssel signieren"},
}

// errUsage meldet falsche Aufrufparameter (Exitcode 2).
var errUsage = errors.New("falscher Aufruf")

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	for _, c := range commands {
		if c.name == args[0] {
			if err := c.run(args[1:], stdout, stderr); err != nil {
				if errors.Is(err, errUsage) {
					return 2
				}
				fmt.Fprintf(stderr, "tools/release %s: ABBRUCH: %v\n", c.name, err)
				return 1
			}
			return 0
		}
	}
	usage(stderr)
	return 2
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "Aufruf: tools/release BEFEHL [Optionen]")
	for _, c := range commands {
		fmt.Fprintf(w, "  %-17s %s\n", c.name, c.help)
	}
}
