package install

// Erscheinungsbild der eigenen Seiten (SPEC.md 10.1): Der Betreiber wählt es
// im Adminbereich, der Broker speichert die Wahl, und der Jobausführer setzt
// sie mit ErscheinungsbildAnwenden um. Installation, Reparatur und Updates
// übernehmen die gespeicherte Wahl; ohne Wahl gilt der Standard (Matrix).

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/erscheinungsbild"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/verwaltung"
)

// StilDatei ist das gemeinsame Stylesheet; Caddy liefert es auf der
// Hauptdomain und den drei Verwaltungsdomains unter /stil.css aus.
var StilDatei = filepath.Join(StartseiteDir, "stil.css")

// gespeichertesErscheinungsbild liefert die gespeicherte Wahl oder den Standard.
func gespeichertesErscheinungsbild() (string, error) {
	v, err := gespeicherteEinstellung(erscheinungsbild.Schluessel)
	return erscheinungsbild.Normal(v), err
}

// ErscheinungsbildAnwenden setzt das gespeicherte Erscheinungsbild um
// (Jobausführer, root): zuerst das Stylesheet der eigenen Seiten und der
// Etherpad-Startseite, dann das Erscheinungsbild von Nextcloud. schritt
// meldet den Fortschritt (0: Seiten, 1: Nextcloud). Wählt der Betreiber
// währenddessen neu, legt der Broker keinen zweiten Auftrag an; deshalb
// liest der Auftrag die Wahl danach erneut und setzt eine neue Wahl gleich
// mit um.
func ErscheinungsbildAnwenden(ctx context.Context, schritt func(int)) error {
	st, err := LoadState()
	if err != nil || st == nil {
		return errors.New("Installationszustand nicht lesbar")
	}
	bild, err := gespeichertesErscheinungsbild()
	if err != nil {
		return err
	}
	for range 3 {
		if err := erscheinungsbildSetzen(ctx, st, bild, schritt); err != nil {
			return err
		}
		neu, err := gespeichertesErscheinungsbild()
		if err != nil || neu == bild {
			return err
		}
		bild = neu
	}
	return nil
}

func erscheinungsbildSetzen(ctx context.Context, st *State, bild string, schritt func(int)) error {
	schritt(0)
	css := verwaltung.Stil(bild)
	if _, err := sysx.WriteFileAtomic(StilDatei, css, 0o644, 0, 0); err != nil {
		return err
	}
	if st.Inputs.Etherpad {
		pad := filepath.Join(PadStartDir, "fw-start", "stil.css")
		if _, err := os.Stat(filepath.Dir(pad)); err == nil {
			if _, err := sysx.WriteFileAtomic(pad, css, 0o644, 0, 0); err != nil {
				return err
			}
		}
	}
	schritt(1)
	if nextcloud.Installiert() {
		return nextcloud.Occ{}.ThemaAnwenden(ctx, st.Inputs.Domain, bild)
	}
	return nil
}
