package main

// Vorbereitung einer Wiederherstellung (SPEC.md 17.5): Schon das Manifest am
// Anfang des Archivs sagt, ob dieser Server passt. Fehlt eine Komponente oder
// Platz, steht das fest, bevor stundenlang ein großes Archiv übertragen wird.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/etherpad"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/gps"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lernen"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/xmpp"
)

// restoreKomponente muss auf dem Server gewählt sein, wenn das Archiv sie
// enthält; titel ist ihr Name im Adminbereich.
type restoreKomponente struct {
	titel string
	da    func() bool
}

// restoreKomponenten sind im Test ersetzbar.
var restoreKomponenten = map[string]restoreKomponente{
	"nextcloud": {"Nextcloud", nextcloud.Installiert},
	"etherpad":  {"Etherpad", etherpad.Installiert},
	"lernen":    {"Lernspiele", lernen.Gewaehlt},
	"xmpp":      {"XMPP", xmpp.Gewaehlt},
	"gps":       {"GPS", gps.Installiert},
}

// restorePasst prüft Hauptdomain und Komponenten gegen das Manifest.
func restorePasst(m sicherung.Manifest, st *install.State) error {
	var fehlt []string
	domain := false
	for _, k := range m.Komponenten {
		domain = domain || k.Name == "mail" || k.Name == "xmpp"
		if r, ok := restoreKomponenten[k.Name]; ok && !r.da() {
			fehlt = append(fehlt, r.titel)
		}
	}
	// Tor-Modus: Geräte mit dieser Wahl hätten sonst gar keine Verbindung.
	if wahlHat(m.Wahl, "tor") && !install.TorWahlAktuell(st.Inputs.Tor) {
		fehlt = append(fehlt, "Tor-Modus")
	}
	if domain && m.Domain != st.Inputs.Domain {
		return fmt.Errorf("Die Sicherung gehört zur Domain %s, dieser Server zu %s. Mail- und Chatadressen lassen sich nicht auf eine andere Domain übertragen; installiere den Server mit --domain %s",
			m.Domain, st.Inputs.Domain, m.Domain)
	}
	if len(fehlt) > 0 {
		return fmt.Errorf("Auf diesem Server fehlt, was die Sicherung enthält: %s. Wähle es im Adminbereich unter dem gleichen Namen und wiederhole den Befehl",
			strings.Join(fehlt, ", "))
	}
	return nil
}

func wahlHat(wahl, id string) bool {
	for _, w := range strings.Split(wahl, ",") {
		if w == id {
			return true
		}
	}
	return false
}

// restoreBereich ist der Speicherbereich einer Komponente.
type restoreBereich struct {
	titel string
	stufe uint64 // Vergrößerung in Vielfachen davon
	frei  func() (frei, gesamt uint64, err error)
	mehr  func(ctx context.Context, um uint64) error
}

// restoreBereiche sind im Test ersetzbar.
var restoreBereiche = map[string]restoreBereich{
	"nextcloud": {titel: "Nextcloud", stufe: bedarf.GB, frei: nextcloud.Daten.Frei, mehr: nextcloud.Daten.Vergroessern},
	"etherpad":  {titel: "Etherpad", stufe: bedarf.GB / 2, frei: etherpad.Daten.Frei, mehr: etherpad.Daten.Vergroessern},
	"xmpp":      {titel: "XMPP", stufe: bedarf.GB / 2, frei: install.XMPPDaten.Frei, mehr: install.XMPPDaten.Vergroessern},
}

// restoreHostFrei ist der freie Platz der Festplatte (im Test ersetzbar).
var restoreHostFrei = func() (int64, error) { return sicherung.PlatzFrei("/var/lib") }

// vergroesserung ist ein zu kleiner Speicherbereich.
type vergroesserung struct {
	name string
	um   uint64
}

// restorePlatz vergleicht das Archiv mit den Speicherbereichen und der
// Festplatte. Jeder Bereich genügt, der die Daten fasst, gleich wie groß er auf
// dem gesicherten Server war. Zu kleine nennt das Ergebnis.
func restorePlatz(m sicherung.Manifest, ad map[string]sicherung.Adapter) ([]vergroesserung, error) {
	const reserve = uint64(sicherung.PlatzReserve)
	var klein []vergroesserung
	var host, mehr uint64
	for _, k := range m.Komponenten {
		sa, ok := ad[k.Name].(sicherung.StromAdapter)
		if !ok {
			continue
		}
		b, hatBereich := restoreBereiche[k.Name]
		var im uint64 // Daten im Speicherbereich
		for _, f := range k.Dateien {
			if !sa.Gross(f.Name) {
				continue
			}
			if f.Groesse < 0 || f.Groesse > sicherung.MaxGross {
				return nil, sicherung.ErrGroesse
			}
			n := uint64(f.Groesse)
			switch {
			case strings.HasSuffix(f.Name, ".sql"):
				host += 3 * n // Auszug, eingespielte Datenbank, Rückweg
			case strings.HasSuffix(f.Name, ".tar"):
				if hatBereich {
					im += n
				} else {
					host += n
				}
			default: // Datenbankdatei: erst im Arbeitsordner, dann im Bereich
				host += n
				im += n
			}
		}
		if !hatBereich || im == 0 {
			continue
		}
		frei, gesamt, err := b.frei()
		if err != nil {
			return nil, fmt.Errorf("Speicherbereich von %s nicht lesbar: %w", b.titel, err)
		}
		// Dateisystem und kleine Dateien brauchen etwas mehr als ihre Summe.
		noetig := im + im/50 + reserve
		if noetig <= frei {
			continue
		}
		if noetig <= gesamt-gesamt/20 {
			return nil, fmt.Errorf("Im Speicherbereich von %s liegen schon Daten. Beim Einspielen liegen beide Stände kurz nebeneinander; dafür fehlen %s. Vergrößere den Speicher von %s im Adminbereich entsprechend, oder spiele die Sicherung auf einem frisch installierten Server ein",
				b.titel, bedarf.GBText(noetig-frei), b.titel)
		}
		fehlt := noetig - frei
		um := (fehlt + fehlt/20 + b.stufe - 1) / b.stufe * b.stufe
		klein = append(klein, vergroesserung{k.Name, um})
		mehr += um
	}
	frei, err := restoreHostFrei()
	if err != nil {
		return nil, err
	}
	if noetig := host + mehr + bedarf.HarteUntergrenze; uint64(max(frei, 0)) < noetig {
		return nil, fmt.Errorf("Die Festplatte ist zu klein für diese Sicherung: frei sind %s, nötig sind %s. Vergrößere sie beim Anbieter und wiederhole den Befehl",
			bedarf.GBText(uint64(max(frei, 0))), bedarf.GBText(noetig))
	}
	return klein, nil
}

// restoreVergroessern erweitert die zu kleinen Speicherbereiche.
func restoreVergroessern(ctx context.Context, w io.Writer, l []vergroesserung) error {
	for _, v := range l {
		b := restoreBereiche[v.name]
		fmt.Fprintf(w, "Vergrößere den Speicherbereich von %s um %s …\n", b.titel, bedarf.GBText(v.um))
		if err := b.mehr(ctx, v.um); err != nil {
			return fmt.Errorf("Speicherbereich von %s nicht vergrößert: %w", b.titel, err)
		}
	}
	return nil
}

// restoreUmfang ist die Summe der Einträge eines Archivs.
func restoreUmfang(m sicherung.Manifest) int64 {
	var n int64
	for _, k := range m.Komponenten {
		for _, f := range k.Dateien {
			n += f.Groesse
		}
	}
	return n
}

// anzeigeLeser zählt gelesene Bytes und schreibt den Fortschritt in
// Zehnerschritten, höchstens alle fünf Sekunden.
type anzeigeLeser struct {
	r       io.Reader
	w       io.Writer
	gesamt  int64
	n       int64
	zehntel int64
	zuletzt time.Time
}

func (a *anzeigeLeser) Read(b []byte) (int, error) {
	n, err := a.r.Read(b)
	a.n += int64(n)
	if a.gesamt > 64<<20 {
		if z := min(a.n*10/a.gesamt, 9); z > a.zehntel && time.Since(a.zuletzt) > 5*time.Second {
			a.zehntel, a.zuletzt = z, time.Now()
			fmt.Fprintf(a.w, "  %d %% gelesen\n", z*10)
		}
	}
	return n, err
}

// errNichtBestaetigt: Der Betreiber hat nicht zugestimmt.
var errNichtBestaetigt = errors.New("nicht bestätigt")
