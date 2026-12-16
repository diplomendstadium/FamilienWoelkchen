package install

// Wählbare Komponenten bei der Erstinstallation (SPEC.md 3.3.1): Pflicht sind
// Startseite und Verwaltung, Mail, Nextcloud und WireGuard. Jede wählbare
// Komponente wird im Terminal ausdrücklich mit ja oder nein gewählt (ohne
// Vorgabe); ohne Terminal verlangt der Installer --komponenten. Danach wählt
// der Adminbereich.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/preflight"
)

// Komponente ist eine wählbare Komponente mit ihrem Bedarf.
type Komponente struct {
	// ID ist der Name in --komponenten.
	ID string
	// Name und Zweck für die Rückfrage.
	Name, Zweck string
	// Host ist der zusätzliche DNS-Name (leer: keiner), Weitere sind
	// weitere Namen unterhalb der Hauptdomain.
	Host    string
	Weitere []string
	// RAMKlein und RAMStandard sind der geplante Arbeitsspeicher in MiB im
	// 2-GB- und im Standardprofil, einschließlich kurzer Spitzen (SPEC.md 20.1).
	RAMKlein, RAMStandard int
	// Platz beschreibt den Plattenbedarf.
	Platz string
}

// Komponenten sind die wählbaren Komponenten in der Reihenfolge der Rückfrage.
var Komponenten = []Komponente{
	{ID: "etherpad", Name: "Etherpad", Zweck: "gemeinsame Textseiten ohne Anmeldung", Host: "pad",
		RAMKlein: 300, RAMStandard: 380, Platz: "1 GiB eigener Speicherbereich"},
	{ID: "lernspiele", Name: "Lernspiele", Zweck: "1x1-Trainer und Erdkundig mit Konten für Kinder", Host: "lernen",
		RAMKlein: 64, RAMStandard: 64, Platz: "unter 50 MB"},
	{ID: "dnsfilter", Name: "DNS-Filterlisten", Zweck: "Sperrlisten gegen Werbung, Schadseiten und Erwachseneninhalte für VPN-Geräte",
		RAMKlein: 200, RAMStandard: 200, Platz: "etwa 100 MB für die Listen"},
	{ID: "tor", Name: "Tor-Modus", Zweck: "einzelne VPN-Geräte über das Tor-Netz",
		RAMKlein: 64, RAMStandard: 64, Platz: "etwa 50 MB"},
	{ID: "torfreigaben", Name: "Tor-Freigaben", Zweck: "einzelne Dateien verschlüsselt über eine eigene Onion-Adresse weitergeben", Host: "tor",
		RAMKlein: 160, RAMStandard: 160, Platz: "1 GB eigener Speicherbereich (später vergrößerbar)"},
	{ID: "xmpp", Name: "XMPP", Zweck: "eigener Chatserver (name@xmpp.domain) mit Gruppenchats und Bildern", Host: "xmpp", Weitere: []string{"gruppen.xmpp"},
		RAMKlein: 128, RAMStandard: 160, Platz: "1 GB eigener Speicherbereich (später vergrößerbar)"},
}

// Grundbedarf der Pflichtbestandteile (System, Nextcloud mit Datenbank, Mail,
// WireGuard, Verwaltung) unter Last und die Reserve, die immer frei bleiben
// soll, in MiB (gemessen in S9 und im Labor jeder Version, SPEC.md 20.1).
const (
	ramBasisKlein    = 840
	ramBasisStandard = 920
	ramReserve       = 256
)

// KomponenteNach liefert eine Komponente nach ID.
func KomponenteNach(id string) (Komponente, bool) {
	i := slices.IndexFunc(Komponenten, func(k Komponente) bool { return k.ID == id })
	if i < 0 {
		return Komponente{}, false
	}
	return Komponenten[i], true
}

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
	n := ramBasisStandard
	if p == preflight.ProfilKlein {
		n = ramBasisKlein
	}
	for _, k := range Komponenten {
		if wahl[k.ID] {
			n += k.ram(p)
		}
	}
	return n
}

func (k Komponente) ram(p preflight.Profil) int {
	if p == preflight.ProfilKlein {
		return k.RAMKlein
	}
	return k.RAMStandard
}

// RAMPasst prüft eine Wahl gegen den Arbeitsspeicher (MemTotal in Bytes):
// Grundbedarf, Komponenten und Reserve müssen hineinpassen.
func RAMPasst(wahl map[string]bool, memTotal uint64) (bedarf, verfuegbar int, ok bool) {
	p := preflight.ProfilFuer(memTotal)
	bedarf = RAMBedarf(wahl, p) + ramReserve
	verfuegbar = int(memTotal >> 20)
	return bedarf, verfuegbar, bedarf <= verfuegbar
}

// setzeWahl überträgt eine Wahl in die Optionen.
func (o *Options) setzeWahl(wahl map[string]bool) {
	o.NoEtherpad = !wahl["etherpad"]
	o.NoLernspiele = !wahl["lernspiele"]
	o.NoDNSFilter = !wahl["dnsfilter"]
	o.NoTor = !wahl["tor"]
	o.NoTorFreigaben = !wahl["torfreigaben"]
	o.NoXMPP = !wahl["xmpp"]
}

// wahlAusOptionen ist die Wahl der Optionen.
func (o *Options) wahlAusOptionen() map[string]bool {
	return map[string]bool{"etherpad": !o.NoEtherpad, "lernspiele": !o.NoLernspiele, "dnsfilter": !o.NoDNSFilter, "tor": !o.NoTor, "torfreigaben": !o.NoTorFreigaben, "xmpp": !o.NoXMPP}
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
	fmt.Fprintf(in.out, "\nKomponenten wählen\n  Immer dabei: Startseite und Verwaltung, Mail, Nextcloud und das WireGuard-VPN.\n"+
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
			fmt.Fprintf(in.out, "  Arbeitsspeicher: etwa %d MiB · Platz: %s\n", k.ram(profil), k.Platz)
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
