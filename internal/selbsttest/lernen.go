package selbsttest

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/lernen"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
)

// Ersetzbar im Test.
var (
	lernenGewaehlt = lernen.Gewaehlt
	lernenPruefung = func() lernen.Pruefung { return lernen.LiesPruefung(lernen.PruefungPfad) }
	lernenAufruf   = func(ctx context.Context, op string, aus any) error {
		return lokalrpc.Aufruf(ctx, lernen.RPCSocket, op, nil, aus)
	}
	lernenUnit = func(ctx context.Context, unit, prop string) string { return show(ctx, unit, prop) }
)

// lernenPruefen prüft die Lernspiele (SPEC.md 10.5): Dienst mit
// Speichergrenze, Datenbank und die Erreichbarkeit von lernen.HAUPTDOMAIN.
// Der Selbsttest ändert nichts.
func (r *runner) lernenPruefen(ctx context.Context) {
	if !lernenGewaehlt() {
		r.add(Pruefung{Bereich: "Lernspiele", Titel: "Auswahl", Status: OK, Text: "Die Lernspiele sind abgewählt; lernen. wird nicht ausgeliefert."})
		return
	}
	p := Pruefung{Bereich: "Lernspiele", Titel: "Dienst und Datenbank"}
	var st lernen.Status
	ctx2, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	err := lernenAufruf(ctx2, "status", &st)
	if err == nil {
		err = lernenAufruf(ctx2, "pruefen", &map[string]bool{})
	}
	var ohne []string
	for _, u := range []string{lernen.SocketUnit, lernen.Unit} {
		if e := lernenUnit(ctx, u, "UnitFileState"); e != "enabled" && e != "static" && e != "indirect" {
			ohne = append(ohne, u)
		}
	}
	mem := lernenUnit(ctx, lernen.Unit, "MemoryMax")
	switch {
	case err != nil:
		p.Status, p.Text = Problem, "Der Dienst der Lernspiele antwortet nicht oder seine Datenbank ist beschädigt."
		p.Schritt = "„sudo familienwoelkchen diagnose familienwoelkchen“ ansehen; danach „sudo familienwoelkchen install“ erneut ausführen."
	case len(ohne) > 0:
		p.Status, p.Text = Problem, "Startet nach einem Neustart nicht von selbst: "+strings.Join(ohne, ", ")+"."
		p.Schritt = "„sudo familienwoelkchen install“ erneut ausführen; es aktiviert den Autostart."
	case mem == "infinity" || mem == "unbekannt":
		p.Status, p.Text = Problem, "Der Dienst der Lernspiele hat keine feste Speichergrenze."
		p.Schritt = "„sudo familienwoelkchen install“ erneut ausführen; es setzt die Grenze."
	default:
		p.Status, p.Text = OK, fmt.Sprintf("Der Dienst läuft, die Datenbank ist in Ordnung; %d Konten, %d Anmeldungen.", st.Konten, st.Sitzungen)
	}
	r.add(p)

	e := Pruefung{Bereich: "Lernspiele", Titel: "Erreichbarkeit unter " + lernen.Host(r.st.Inputs.Domain)}
	pr := lernenPruefung()
	switch {
	case !pr.Aktiv:
		e.Status = Hinweis
		e.Text = "Die Lernspiele warten auf den DNS-Eintrag für " + lernen.Host(r.st.Inputs.Domain) + "; bis dahin sind sie nicht erreichbar."
		if len(pr.Befund) > 0 {
			e.Text += " Befund: " + strings.Join(pr.Befund, "; ") + "."
		}
		e.Schritt = "Im Adminbereich unter „Lernspiele“ die nötigen DNS-Einträge ansehen und beim Domainanbieter setzen; danach dort „Jetzt prüfen“."
	case !pr.Zertifikat:
		e.Status = Hinweis
		e.Text = "Der Name ist eingerichtet, das Zertifikat ist aber noch nicht bestätigt."
		e.Schritt = "Im Adminbereich unter „Lernspiele“ „Jetzt prüfen“; das Zertifikat prüft der Selbsttest auch im Abschnitt Zertifikate."
	default:
		e.Status, e.Text = OK, "Eingerichtet, mit gültigem Zertifikat; die früheren Adressen unter /werkzeuge/ leiten hierher weiter."
	}
	r.add(e)
}
