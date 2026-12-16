package selbsttest

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/volume"
)

// Ersetzbar im Test.
var (
	torDateienGewaehlt = tordateien.Gewaehlt
	torDateienPruefung = func() tordateien.Pruefung { return tordateien.LiesPruefung(tordateien.PruefungPfad) }
	torDateienListe    = func(ctx context.Context) (tordateien.Uebersicht, error) {
		return tordateien.NeuerClient(tordateien.APISocket).Liste(ctx)
	}
	torDateienUnit     = func(ctx context.Context, unit, prop string) string { return show(ctx, unit, prop) }
	torDateienBelegung = func() (volume.Belegung, error) { return volume.LeseBelegung(tordateien.VolumeImage) }
	// torDateienSeeds zählt die Seeds der Onion-Dienste.
	torDateienSeeds = func() (int, error) {
		e, err := os.ReadDir(tordateien.OnionSchluesselDir)
		return len(e), err
	}
)

// torDateienPruefen prüft die Tor-Freigaben (SPEC.md 10.6): Ablage und
// Verwaltung mit Autostart und Speichergrenze, den vorab belegten Speicher,
// den Gleichlauf von aktiven Freigaben und Onion-Diensten und die
// Erreichbarkeit von tor.HAUPTDOMAIN. Der Selbsttest ändert nichts und
// nennt keine Freigaben.
func (r *runner) torDateienPruefen(ctx context.Context) {
	if !torDateienGewaehlt() {
		t := "Die Tor-Freigaben sind abgewählt; tor. wird nicht ausgeliefert."
		if g := torDateienPruefung().Grund; g != "" {
			t = "Die Tor-Freigaben sind nicht eingeschaltet: " + g
		}
		r.add(Pruefung{Bereich: "Tor-Freigaben", Titel: "Auswahl", Status: OK, Text: t})
		return
	}
	p := Pruefung{Bereich: "Tor-Freigaben", Titel: "Ablage, Verwaltung und Speicher"}
	ctx2, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	u, err := torDateienListe(ctx2)
	var ohne []string
	for _, unit := range []string{tordateien.OnionSocketUnit, tordateien.AblageUnit, "familienwoelkchen-verwaltung@" + tordateien.Dienst + ".socket", tordateien.MountUnit} {
		if e := torDateienUnit(ctx, unit, "UnitFileState"); e != "enabled" && e != "static" && e != "indirect" {
			ohne = append(ohne, unit)
		}
	}
	mem := torDateienUnit(ctx, tordateien.AblageUnit, "MemoryMax")
	bel, belErr := torDateienBelegung()
	seeds, seedErr := torDateienSeeds()
	switch {
	case err != nil:
		p.Status, p.Text = Problem, "Die Ablage der Tor-Freigaben antwortet nicht oder ihre Datenbank ist beschädigt."
		p.Schritt = "„sudo familienwoelkchen diagnose familienwoelkchen-torablage“ ansehen; danach „sudo familienwoelkchen install“ erneut ausführen."
	case len(ohne) > 0:
		p.Status, p.Text = Problem, "Startet nach einem Neustart nicht von selbst: "+strings.Join(ohne, ", ")+"."
		p.Schritt = "„sudo familienwoelkchen install“ erneut ausführen; es aktiviert den Autostart."
	case mem == "infinity" || mem == "unbekannt":
		p.Status, p.Text = Problem, "Die Ablage der Tor-Freigaben hat keine feste Speichergrenze."
		p.Schritt = "„sudo familienwoelkchen install“ erneut ausführen; es setzt die Grenze."
	case belErr != nil || !bel.Vollstaendig():
		p.Status, p.Text = Problem, "Der Speicher der Tor-Freigaben ist nicht vollständig vorab belegt."
		p.Schritt = "„sudo familienwoelkchen install“ erneut ausführen; es belegt den Speicher nach."
	case seedErr != nil || seeds != u.Aktiv:
		p.Status, p.Text = Problem, fmt.Sprintf("Aktive Freigaben und Onion-Dienste laufen auseinander (%d aktiv, %d Onion-Schlüssel).", u.Aktiv, seeds)
		p.Schritt = "Die Ablage gleicht das alle fünf Minuten selbst ab. Bleibt der Befund, die Ablage mit „sudo systemctl restart familienwoelkchen-torablage“ neu starten."
	default:
		p.Status, p.Text = OK, fmt.Sprintf("Ablage und Verwaltung laufen; %d von höchstens %d Freigaben aktiv, %s von %s frei.",
			u.Aktiv, u.MaxAktiv, gbText(u.Frei), gbText(u.Gesamt))
	}
	r.add(p)

	e := Pruefung{Bereich: "Tor-Freigaben", Titel: "Erreichbarkeit unter " + tordateien.Host(r.st.Inputs.Domain)}
	pr := torDateienPruefung()
	switch {
	case !pr.Aktiv:
		e.Status = Hinweis
		e.Text = "Die Verwaltung der Tor-Freigaben wartet auf den DNS-Eintrag für " + tordateien.Host(r.st.Inputs.Domain) + "."
		if len(pr.Befund) > 0 {
			e.Text += " Befund: " + strings.Join(pr.Befund, "; ") + "."
		}
		e.Schritt = "Im Adminbereich unter „Tor-Freigaben“ die nötigen DNS-Einträge ansehen und beim Domainanbieter setzen; danach dort „Jetzt prüfen“."
	case !pr.Zertifikat:
		e.Status = Hinweis
		e.Text = "Der Name ist eingerichtet, das Zertifikat ist aber noch nicht bestätigt."
		e.Schritt = "Im Adminbereich unter „Tor-Freigaben“ „Jetzt prüfen“."
	default:
		e.Status, e.Text = OK, "Eingerichtet, mit gültigem Zertifikat. Die Onion-Adressen selbst prüft der Selbsttest nicht von außen."
	}
	r.add(e)
}

func gbText(b uint64) string {
	return strings.Replace(fmt.Sprintf("%.2f GB", float64(b)/1e9), ".", ",", 1)
}
