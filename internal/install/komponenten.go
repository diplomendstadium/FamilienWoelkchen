package install

// Wählbare Komponenten bei der Erstinstallation (SPEC.md 3.3.1): Pflicht sind
// Startseite und Verwaltung, Mail und WireGuard (Nextcloud seit v2.1 wählbar). Jede wählbare
// Komponente wird im Terminal ausdrücklich mit ja oder nein gewählt (ohne
// Vorgabe); ohne Terminal verlangt der Installer --komponenten. Danach wählt
// der Adminbereich.

import (
	"fmt"
	"strings"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/gps"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lernen"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/preflight"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/xmpp"
)

// Komponente ist eine wählbare Komponente mit ihrem Bedarf; das Register
// steht in internal/bedarf (eine Quelle für Bedarf und Zusagen).
type Komponente = bedarf.Komponente

// Komponenten sind die wählbaren Komponenten in der Reihenfolge der Rückfrage.
var Komponenten = bedarf.Komponenten

// KomponenteNach liefert eine Komponente nach ID.
func KomponenteNach(id string) (Komponente, bool) { return bedarf.Nach(id) }

// KomponentenIDs ist die Liste der IDs für Hilfe und Meldungen.
func KomponentenIDs() string {
	ids := make([]string, len(Komponenten))
	for i, k := range Komponenten {
		ids[i] = k.ID
	}
	return strings.Join(ids, ",")
}

// LiesKomponenten liest --komponenten: „keine“ oder IDs mit Komma getrennt.
func LiesKomponenten(s string) (map[string]bool, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	wahl := map[string]bool{}
	for _, k := range Komponenten {
		wahl[k.ID] = false
	}
	if s == "keine" {
		return wahl, nil
	}
	if s == "" {
		return nil, fmt.Errorf("--komponenten erwartet „keine“ oder eine Liste aus %s", KomponentenIDs())
	}
	for _, t := range strings.Split(s, ",") {
		t = strings.TrimSpace(t)
		if _, ok := KomponenteNach(t); !ok {
			return nil, fmt.Errorf("unbekannte Komponente %q; möglich sind %s oder „keine“", t, KomponentenIDs())
		}
		if wahl[t] {
			return nil, fmt.Errorf("Komponente %q doppelt angegeben", t)
		}
		wahl[t] = true
	}
	return wahl, nil
}

// KomponentenText ist die Wahl als Wert für --komponenten.
func KomponentenText(wahl map[string]bool) string {
	var ids []string
	for _, k := range Komponenten {
		if wahl[k.ID] {
			ids = append(ids, k.ID)
		}
	}
	if len(ids) == 0 {
		return "keine"
	}
	return strings.Join(ids, ",")
}

// RAMBedarf ist der geplante Bedarf in MiB für eine Wahl im Profil.
func RAMBedarf(wahl map[string]bool, p preflight.Profil) int {
	return bedarf.RAMBedarf(wahl, p == preflight.ProfilKlein)
}

// RAMPasst prüft eine Wahl gegen den Arbeitsspeicher (MemTotal in Bytes):
// Grundbedarf, Komponenten und Reserve müssen hineinpassen.
func RAMPasst(wahl map[string]bool, memTotal uint64) (benoetigt, verfuegbar int, ok bool) {
	return bedarf.RAMPasst(wahl, memTotal)
}

// setzeWahl überträgt eine Wahl in die Optionen.
func (o *Options) setzeWahl(wahl map[string]bool) {
	o.NoNextcloud = !wahl["nextcloud"]
	o.NoEtherpad = !wahl["etherpad"]
	o.NoLernspiele = !wahl["lernspiele"]
	o.NoDNSFilter = !wahl["dnsfilter"]
	o.NoTor = !wahl["tor"]
	o.NoTorFreigaben = !wahl["torfreigaben"]
	o.NoXMPP = !wahl["xmpp"]
	o.NoGPS = !wahl["gps"]
}

// wahlAusOptionen ist die Wahl der Optionen.
func (o *Options) wahlAusOptionen() map[string]bool {
	return map[string]bool{"nextcloud": !o.NoNextcloud, "etherpad": !o.NoEtherpad, "lernspiele": !o.NoLernspiele, "dnsfilter": !o.NoDNSFilter, "tor": !o.NoTor, "torfreigaben": !o.NoTorFreigaben, "xmpp": !o.NoXMPP, "gps": !o.NoGPS}
}

// waehleKomponenten legt bei der Erstinstallation die Komponenten fest:
// aus --komponenten oder im Terminal je Komponente mit ja oder nein, danach
// Zusammenfassung, RAM-Prüfung und Bestätigung.
func (in *installer) waehleKomponenten() int {
	o := &in.opt
	mem, memErr := preflight.MemTotal()
	if o.Komponenten != "" {
		wahl, err := LiesKomponenten(o.Komponenten)
		if err != nil {
			fmt.Fprintln(in.out, err)
			return ExitUsage
		}
		if memErr == nil {
			if bedarf, verf, ok := RAMPasst(wahl, mem); !ok {
				fmt.Fprintf(in.out, "Die gewählten Komponenten brauchen mit Reserve etwa %d MiB Arbeitsspeicher; der Server hat %d MiB.\n"+
					"Weniger Komponenten wählen (--komponenten) oder einen Server mit mehr Arbeitsspeicher nehmen. Es wurde nichts verändert.\n", bedarf, verf)
				return ExitUsage
			}
		}
		o.setzeWahl(wahl)
		return 0
	}
	if o.NonInteractive {
		fmt.Fprintf(in.out, "Ohne Rückfragen braucht die Erstinstallation --komponenten mit „keine“ oder einer Liste aus %s.\n"+
			"Beispiel für alle: --komponenten %s\n", KomponentenIDs(), KomponentenIDs())
		return ExitUsage
	}
	profil := preflight.ProfilFuer(mem)
	fmt.Fprintf(in.out, "\nKomponenten wählen\n  Immer dabei: Startseite und Verwaltung, Mail und das WireGuard-VPN.\n"+
		"  Die folgenden Komponenten sind wählbar; später änderst du die Wahl im Adminbereich.\n"+
		"  Bitte jede Frage mit ja oder nein beantworten.\n")
	for {
		wahl := map[string]bool{}
		for _, k := range Komponenten {
			fmt.Fprintf(in.out, "\n%s – %s\n", k.Name, k.Zweck)
			if k.Host != "" {
				namen := []string{k.Host + "." + o.Domain}
				for _, w := range k.Weitere {
					namen = append(namen, w+"."+o.Domain)
				}
				wort := "DNS-Name"
				if len(namen) > 1 {
					wort = "DNS-Namen"
				}
				fmt.Fprintf(in.out, "  %s: %s (A-Eintrag, bei IPv6 auch AAAA, auf diesen Server)\n", wort, strings.Join(namen, " und "))
			} else {
				fmt.Fprintln(in.out, "  DNS-Name: keiner")
			}
			fmt.Fprintf(in.out, "  Arbeitsspeicher: etwa %d MiB · Platz: %s\n", k.RAM(profil == preflight.ProfilKlein), k.PlatzText())
			wahl[k.ID] = in.jaNein(fmt.Sprintf("  %s installieren? [ja/nein] ", k.Name))
		}
		fmt.Fprintln(in.out, "\nZusammenfassung")
		for _, k := range Komponenten {
			z := "nein"
			if wahl[k.ID] {
				z = "ja"
			}
			fmt.Fprintf(in.out, "  %-18s %s\n", k.Name, z)
		}
		if memErr == nil {
			bedarf, verf, ok := RAMPasst(wahl, mem)
			fmt.Fprintf(in.out, "  Arbeitsspeicher: etwa %d MiB mit Reserve, vorhanden %d MiB\n", bedarf, verf)
			if !ok {
				fmt.Fprintln(in.out, "\nDiese Auswahl passt nicht in den Arbeitsspeicher. Bitte weniger Komponenten wählen.")
				continue
			}
		}
		if in.jaNein("\nMit dieser Auswahl fortfahren? [ja/nein] ") {
			o.setzeWahl(wahl)
			o.Komponenten = KomponentenText(wahl)
			return 0
		}
		if !in.jaNein("Neu wählen? (nein bricht ab) [ja/nein] ") {
			fmt.Fprintln(in.out, "Abgebrochen. Es wurde nichts verändert.")
			return ExitUsage
		}
	}
}

// jaNein fragt, bis „ja“ oder „nein“ kommt; ohne weitere Eingabe gilt nein.
func (in *installer) jaNein(frage string) bool {
	for range 20 {
		switch a, ende := in.frage(frage); {
		case a == "ja" || a == "j":
			return true
		case a == "nein" || a == "n":
			return false
		case ende:
			return false
		}
		fmt.Fprintln(in.out, "  Bitte „ja“ oder „nein“ eingeben.")
	}
	return false
}

// WeitereWahl liest die im Betrieb gespeicherte Wahl der Komponenten, die
// nicht in den Eingaben stehen (für die RAM-Rechnung einer nachträglichen
// Wahl).
func WeitereWahl() map[string]bool {
	return map[string]bool{"lernspiele": lernen.LiesWahl(LernenWahlPfad), tordateien.KomponentenID: tordateien.LiesWahl(TorDateienWahlPfad),
		xmpp.KomponentenID: xmpp.LiesWahl(XMPPWahlPfad), gps.KomponentenID: gps.LiesWahl(GPSWahlPfad)}
}
