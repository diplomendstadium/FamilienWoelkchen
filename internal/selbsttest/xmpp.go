package selbsttest

import (
	"context"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/volume"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/xmpp"
)

// Ersetzbar im Test.
var (
	xmppGewaehlt   = xmpp.Gewaehlt
	xmppPruefung   = func() xmpp.Pruefung { return xmpp.LiesPruefung(xmpp.PruefungPfad) }
	xmppUnit       = func(ctx context.Context, unit, prop string) string { return show(ctx, unit, prop) }
	xmppBelegung   = func() (volume.Belegung, error) { return volume.LeseBelegung(xmpp.VolumeImage) }
	xmppErreichbar = xmpp.Erreichbar
	// xmppPortsDatei ist der Inhalt der Datei der Komponentenports.
	xmppPortsDatei = func() (string, error) {
		b, err := os.ReadFile(install.KomponentenNft)
		return string(b), err
	}
)

// xmppPruefen prüft XMPP (SPEC.md 10.7): Prosody, Seite und
// Zertifikatsabgleich mit Autostart und Speichergrenze, den vorab belegten
// Speicher, Prosodys Admin-Schnittstelle, die freigegebenen Ports und die
// Erreichbarkeit von xmpp. und gruppen.xmpp. Der Selbsttest ändert nichts
// und nennt keine Konten.
func (r *runner) xmppPruefen(ctx context.Context) {
	if !xmppGewaehlt() {
		t := "XMPP ist abgewählt; Prosody läuft nicht, die Ports 5222, 5223 und 5269 sind geschlossen."
		if g := xmppPruefung().Grund; g != "" {
			t = "XMPP ist nicht eingeschaltet: " + g
		}
		r.add(Pruefung{Bereich: "XMPP", Titel: "Auswahl", Status: OK, Text: t})
		return
	}
	p := Pruefung{Bereich: "XMPP", Titel: "Prosody, Seite und Speicher"}
	var ohne []string
	for _, unit := range []string{xmpp.Unit, xmpp.PinUnit, "familienwoelkchen-xmpppin.socket", "familienwoelkchen-xmpp-zertifikat.timer", xmpp.MountUnit} {
		if e := xmppUnit(ctx, unit, "UnitFileState"); e != "enabled" && e != "static" && e != "indirect" {
			ohne = append(ohne, unit)
		}
	}
	memP, memS := xmppUnit(ctx, xmpp.Unit, "MemoryMax"), xmppUnit(ctx, xmpp.PinUnit, "MemoryMax")
	bel, belErr := xmppBelegung()
	ctx2, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	adminErr := xmppErreichbar(ctx2)
	switch {
	case len(ohne) > 0:
		p.Status, p.Text = Problem, "Startet nach einem Neustart nicht von selbst: "+strings.Join(ohne, ", ")+"."
		p.Schritt = "„sudo familienwoelkchen install“ erneut ausführen; es aktiviert den Autostart."
	case memP == "infinity" || memP == "unbekannt" || memS == "infinity" || memS == "unbekannt":
		p.Status, p.Text = Problem, "Prosody oder die XMPP-Seite hat keine feste Speichergrenze."
		p.Schritt = "„sudo familienwoelkchen install“ erneut ausführen; es setzt die Grenzen."
	case belErr != nil || !bel.Vollstaendig():
		p.Status, p.Text = Problem, "Der Speicher von XMPP ist nicht vollständig vorab belegt."
		p.Schritt = "„sudo familienwoelkchen install“ erneut ausführen; es belegt den Speicher nach."
	case adminErr != nil:
		p.Status, p.Text = Problem, "Prosody antwortet nicht auf seiner lokalen Verwaltungsschnittstelle."
		p.Schritt = "„sudo familienwoelkchen diagnose familienwoelkchen-xmpp“ ansehen; danach „sudo systemctl restart familienwoelkchen-xmpp“."
	default:
		p.Status, p.Text = OK, "Prosody, die öffentliche Seite und der Zertifikatsabgleich laufen mit fester Speichergrenze; "+gbText(bel.Groesse)+" Speicher."
	}
	r.add(p)

	f := Pruefung{Bereich: "XMPP", Titel: "Freigegebene Ports"}
	soll := install.KomponentenPorts()
	txt, err := xmppPortsDatei()
	fehlt := []string{}
	for _, port := range soll {
		if !strings.Contains(txt, strconv.Itoa(port)) {
			fehlt = append(fehlt, strconv.Itoa(port))
		}
	}
	switch {
	case err != nil || len(fehlt) > 0:
		f.Status, f.Text = Problem, "Die Firewall gibt nicht alle Ports von XMPP frei (fehlt: "+strings.Join(fehlt, ", ")+")."
		f.Schritt = "„sudo familienwoelkchen install“ erneut ausführen; es schreibt die Freigaben neu."
	case !slices.Contains(soll, xmpp.PortS2S) && strings.Contains(txt, strconv.Itoa(xmpp.PortS2S)):
		f.Status, f.Text = Problem, "Port 5269 ist offen, obwohl die Föderation ausgeschaltet ist."
		f.Schritt = "Im Adminbereich unter „XMPP“ die Föderation erneut ausschalten."
	default:
		f.Status = OK
		f.Text = "5222 und 5223 für Apps offen"
		if slices.Contains(soll, xmpp.PortS2S) {
			f.Text += ", 5269 für die Föderation offen."
		} else {
			f.Text += "; Föderation aus, 5269 geschlossen."
		}
	}
	r.add(f)

	e := Pruefung{Bereich: "XMPP", Titel: "Erreichbarkeit unter " + strings.Join(xmpp.Namen(r.st.Inputs.Domain), " und ")}
	pr := xmppPruefung()
	switch {
	case !pr.Aktiv:
		e.Status = Hinweis
		e.Text = "XMPP wartet auf die DNS-Einträge."
		if len(pr.Befund) > 0 {
			e.Text += " Befund: " + strings.Join(pr.Befund, "; ") + "."
		}
		e.Schritt = "Im Adminbereich unter „XMPP“ die nötigen DNS-Einträge ansehen und beim Domainanbieter setzen; danach dort „Jetzt prüfen“."
	case !pr.Zertifikat:
		e.Status = Hinweis
		e.Text = "Die Namen sind eingerichtet, die Zertifikate sind aber noch nicht bestätigt."
		e.Schritt = "Im Adminbereich unter „XMPP“ „Jetzt prüfen“."
	default:
		e.Status, e.Text = OK, "Eingerichtet, mit gültigen Zertifikaten. Die Föderation mit fremden Servern prüft der Selbsttest nicht von außen."
	}
	r.add(e)
}

// xmppNamen sind xmpp. und gruppen.xmpp., solange XMPP aktiv ist.
func xmppNamen(domain string) []string {
	if xmpp.Aktiv() {
		return xmpp.Namen(domain)
	}
	return nil
}
