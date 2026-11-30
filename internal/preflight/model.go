// Package preflight ist die verbindliche Vorprüfung (SPEC.md Abschnitte 9.1 bis
// 9.3). Sie läuft vor jeder dauerhaften Paket-, Konto-, Konfigurations-,
// Firewall-, SSH- oder Datenbankänderung. Zulässig sind nur begrenzte lesende
// Abfragen, private temporäre Prüfdateien und kurzlebige Testlistener; alles
// davon wird bei Erfolg, Fehler und Abbruch entfernt.
//
// Jede fehlgeschlagene Muss-Prüfung führt zum Abbruch mit Exitcode ungleich
// null. Port 25 (ein- und ausgehend) und Reverse-DNS erzeugen nur Warnungen.
// Es gibt keine Option, eine Muss-Prüfung zu überspringen oder abzuschwächen.
package preflight

import (
	"fmt"
	"io"
	"strings"
)

// Status ist das Ergebnis einer Prüfung.
type Status int

const (
	OK Status = iota
	Hinweis
	Warnung
	Fehler
	// NichtGeprueft: wegen eines vorherigen Fehlers nicht prüfbar. Zählt als Fehler.
	NichtGeprueft
)

func (s Status) String() string {
	switch s {
	case OK:
		return "OK"
	case Hinweis:
		return "HINWEIS"
	case Warnung:
		return "WARNUNG"
	case Fehler:
		return "FEHLER"
	default:
		return "NICHT GEPRÜFT"
	}
}

// Result ist eine einzelne Prüfaussage.
type Result struct {
	Status Status
	// Code ist ein stabiler sicherer Fehlercode, etwa PF_DNS_A_FALSCH.
	Code string
	// Bereich gruppiert die Ausgabe (System, Ressourcen, Domain, …).
	Bereich string
	// Voraussetzung nennt die betroffene Voraussetzung.
	Voraussetzung string
	// Beobachtet ist die beobachtete Fehlerklasse mit sicheren Werten.
	Beobachtet string
	// Soll ist der erforderliche Sollzustand.
	Soll string
	// Abhilfe sind konkrete Korrekturschritte.
	Abhilfe []string
}

// Report sammelt alle Ergebnisse einer Vorprüfung.
type Report struct {
	Results []Result
	// RecheckCommand ist der Befehl für die erneute Vorprüfung.
	RecheckCommand string
}

func (r *Report) add(res Result) { r.Results = append(r.Results, res) }

// Failed meldet, ob mindestens eine Muss-Prüfung fehlgeschlagen ist.
func (r *Report) Failed() bool {
	for _, x := range r.Results {
		if x.Status == Fehler || x.Status == NichtGeprueft {
			return true
		}
	}
	return false
}

// Count zählt Ergebnisse eines Status.
func (r *Report) Count(s Status) int {
	n := 0
	for _, x := range r.Results {
		if x.Status == s {
			n++
		}
	}
	return n
}

// Find liefert das erste Ergebnis mit dem Code.
func (r *Report) Find(code string) (Result, bool) {
	for _, x := range r.Results {
		if x.Code == code {
			return x, true
		}
	}
	return Result{}, false
}

// Print schreibt den Bericht. Erfolgreiche Prüfungen erscheinen als kurze
// Zeile; Warnungen und Fehler mit vollständiger Hilfe nach SPEC.md 9.3.
func (r *Report) Print(w io.Writer) {
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Ergebnis der Vorprüfung")
	fmt.Fprintln(w, strings.Repeat("=", 23))
	bereich := ""
	for _, x := range r.Results {
		if x.Bereich != bereich {
			bereich = x.Bereich
			fmt.Fprintf(w, "\n%s\n", bereich)
		}
		if x.Status == OK || x.Status == Hinweis {
			fmt.Fprintf(w, "  [%s] %s", x.Status, x.Voraussetzung)
			if x.Beobachtet != "" {
				fmt.Fprintf(w, ": %s", x.Beobachtet)
			}
			fmt.Fprintln(w)
			continue
		}
		fmt.Fprintf(w, "  [%s] %s (Code %s)\n", x.Status, x.Voraussetzung, x.Code)
		if x.Beobachtet != "" {
			fmt.Fprintf(w, "      Beobachtet: %s\n", x.Beobachtet)
		}
		if x.Soll != "" {
			fmt.Fprintf(w, "      Erforderlich: %s\n", x.Soll)
		}
		for i, a := range x.Abhilfe {
			if i == 0 {
				fmt.Fprintln(w, "      So behebst du das:")
			}
			fmt.Fprintf(w, "        %d. %s\n", i+1, a)
		}
	}
	fmt.Fprintln(w)
	nf := r.Count(Fehler) + r.Count(NichtGeprueft)
	nw := r.Count(Warnung)
	switch {
	case nf > 0:
		fmt.Fprintf(w, "Vorprüfung NICHT bestanden: %d zwingende Voraussetzung(en) fehlen", nf)
		if nw > 0 {
			fmt.Fprintf(w, ", dazu %d Warnung(en)", nw)
		}
		fmt.Fprintln(w, ".")
		fmt.Fprintln(w, "Es wurden keine dauerhaften Änderungen am Server vorgenommen.")
	case nw > 0:
		fmt.Fprintf(w, "Vorprüfung bestanden mit %d Warnung(en). Bitte die Hinweise oben beachten.\n", nw)
	default:
		fmt.Fprintln(w, "Vorprüfung bestanden.")
	}
	if r.RecheckCommand != "" && (nf > 0 || nw > 0) {
		fmt.Fprintf(w, "Nach der Korrektur erneut prüfen mit:\n  %s\n", r.RecheckCommand)
	}
}
