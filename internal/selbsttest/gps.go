package selbsttest

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/gps"
)

// Ersetzbar im Test.
var (
	gpsGewaehlt = gps.Gewaehlt
	gpsPruefung = func() gps.Pruefung { return gps.LiesPruefung(gps.PruefungPfad) }
	gpsStand    = func(ctx context.Context) (gps.Stand, error) { return gps.NeuerClient(gps.APISocket).Stand(ctx) }
	gpsUnit     = func(ctx context.Context, unit, prop string) string { return show(ctx, unit, prop) }
	gpsKarteDa  = func() bool { return gps.KarteAktuell(gps.SollKarte(), gps.KartePfad, gps.KarteStandPfad) }
)

// gpsPruefen prüft GPS (SPEC.md 10.8): Ortungsdienst und Verwaltung mit
// Autostart und Speichergrenze, die Karte und die Erreichbarkeit. Der
// Selbsttest nennt weder Geräte noch Standorte, nur ihre Zahl.
func (r *runner) gpsPruefen(ctx context.Context) {
	if !gpsGewaehlt() {
		t := "GPS ist abgewählt; gps. wird nicht ausgeliefert."
		if g := gpsPruefung().Grund; g != "" {
			t = "GPS ist nicht eingeschaltet: " + g
		}
		r.add(Pruefung{Bereich: "GPS", Titel: "Auswahl", Status: OK, Text: t})
		return
	}
	p := Pruefung{Bereich: "GPS", Titel: "Ortungsdienst, Verwaltung und Karte"}
	c, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	s, err := gpsStand(c)
	var ohne []string
	for _, unit := range []string{gps.OrtungSocketUnit, gps.OrtungUnit, "familienwoelkchen-verwaltung@" + gps.Dienst + ".socket"} {
		if e := gpsUnit(ctx, unit, "UnitFileState"); e != "enabled" && e != "static" && e != "indirect" {
			ohne = append(ohne, unit)
		}
	}
	mem := gpsUnit(ctx, gps.OrtungUnit, "MemoryMax")
	switch {
	case err != nil:
		p.Status, p.Text = Problem, "Der Ortungsdienst antwortet nicht oder seine Datenbank ist beschädigt."
		p.Schritt = "„sudo familienwoelkchen diagnose familienwoelkchen“ ansehen; danach „sudo familienwoelkchen install“ erneut ausführen."
	case len(ohne) > 0:
		p.Status, p.Text = Problem, "Startet nach einem Neustart nicht von selbst: "+strings.Join(ohne, ", ")+"."
		p.Schritt = "„sudo familienwoelkchen install“ erneut ausführen; es aktiviert den Autostart."
	case mem == "infinity" || mem == "unbekannt":
		p.Status, p.Text = Problem, "Der Ortungsdienst hat keine feste Speichergrenze."
		p.Schritt = "„sudo familienwoelkchen install“ erneut ausführen; es setzt die Grenze."
	case !gpsKarteDa():
		p.Status, p.Text = Hinweis, "Ortungsdienst und Verwaltung laufen; die Karte von Deutschland ist noch nicht geladen. Bis dahin zeigt GPS Links zu OpenStreetMap."
		p.Schritt = "Abwarten (der Server versucht es stündlich) oder im Adminbereich unter „GPS“ „Karte jetzt laden“ wählen."
	case !s.Karte:
		p.Status, p.Text = Problem, "Der Ortungsdienst kann die Karte nicht lesen."
		p.Schritt = "„sudo systemctl restart familienwoelkchen-ortung“ ausführen; bleibt der Befund, „sudo familienwoelkchen install“."
	default:
		p.Status, p.Text = OK, fmt.Sprintf("Ortungsdienst und Verwaltung laufen, die Karte ist geladen; %d von höchstens %d Geräten eingerichtet.", len(s.Geraete), gps.MaxGeraete)
	}
	r.add(p)

	host := gps.Host(r.st.Inputs.Domain)
	e := Pruefung{Bereich: "GPS", Titel: "Erreichbarkeit unter " + host}
	pr := gpsPruefung()
	switch {
	case !pr.Aktiv:
		e.Status, e.Text = Hinweis, "GPS wartet auf den DNS-Eintrag für "+host+"."
		if len(pr.Befund) > 0 {
			e.Text += " Befund: " + strings.Join(pr.Befund, "; ") + "."
		}
		e.Schritt = "Im Adminbereich unter „GPS“ den nötigen DNS-Eintrag ansehen und beim Domainanbieter setzen; danach dort „Jetzt prüfen“."
	case !pr.Zertifikat:
		e.Status, e.Text = Hinweis, "Der Name ist eingerichtet, das Zertifikat ist aber noch nicht bestätigt."
		e.Schritt = "Im Adminbereich unter „GPS“ „Jetzt prüfen“."
	default:
		e.Status, e.Text = OK, "Eingerichtet, mit gültigem Zertifikat."
	}
	r.add(e)
}

// gpsNamen ist gps.HAUPTDOMAIN, solange GPS aktiv ist.
func gpsNamen(domain string) []string {
	if gps.Aktiv() {
		return []string{gps.Host(domain)}
	}
	return nil
}
