package selbsttest

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/etherpad"
)

// etherpadPruefen prüft Dienst, Fristplugin, abgeschaltete Außenkontakte und
// Datenvolume (SPEC.md 11, 16.2). Der Selbsttest ändert nichts.
func (r *runner) etherpadPruefen(ctx context.Context) {
	if !r.st.Inputs.Etherpad {
		r.add(Pruefung{Bereich: "Etherpad", Titel: "Auswahl", Status: OK, Text: "Etherpad ist abgewählt; pad. wird nicht ausgeliefert."})
		return
	}
	if !etherpad.Installiert() {
		r.add(Pruefung{Bereich: "Etherpad", Titel: "Einrichtung", Status: Problem,
			Text: "Etherpad ist gewählt, aber nicht eingerichtet.", Schritt: "„sudo familienwoelkchen install“ erneut ausführen."})
		return
	}
	p := Pruefung{Bereich: "Etherpad", Titel: "Dienst und Fristfunktion (Plugin)"}
	c, err := etherpad.NeuerClient()
	var u etherpad.Uebersicht
	if err == nil {
		// Direkt nach einem Start, etwa nach dem Einspielen einer Sicherung,
		// braucht Etherpad einige Sekunden.
		for ende := time.Now().Add(30 * time.Second); ; {
			if u, err = c.Uebersicht(ctx); err == nil || ctx.Err() != nil || time.Now().After(ende) || show(ctx, etherpad.Unit, "ActiveState") != "active" {
				break
			}
			time.Sleep(time.Second)
		}
	}
	switch {
	case err != nil:
		p.Status, p.Text = Problem, "Etherpad oder sein Fristplugin antwortet nicht."
		p.Schritt = "„sudo familienwoelkchen diagnose etherpad“ ansehen; danach „sudo familienwoelkchen install“ erneut ausführen."
	case u.Pads >= u.Grenze:
		p.Status, p.Text = Hinweis, fmt.Sprintf("Die Padgrenze ist erreicht (%d Pads); neue Pads werden abgelehnt.", u.Pads)
		p.Schritt = "Abwarten, bis Pads ablaufen, oder im Adminbereich missbräuchliche Pads löschen."
	default:
		p.Status, p.Text = OK, fmt.Sprintf("Etherpad läuft mit Fristplugin; %d bestehende Pads.", u.Pads)
	}
	r.add(p)

	a := Pruefung{Bereich: "Etherpad", Titel: "Außenkontakte, Chat und Administration abgeschaltet"}
	var s struct {
		Privacy struct {
			UpdateCheck   bool `json:"updateCheck"`
			PluginCatalog bool `json:"pluginCatalog"`
		} `json:"privacy"`
		Updates struct {
			Tier string `json:"tier"`
		} `json:"updates"`
		Users               map[string]any `json:"users"`
		DisableIPlogging    bool           `json:"disableIPlogging"`
		AlleDuerfenLoeschen bool           `json:"allowPadDeletionByAllUsers"`
		PadOptions          struct {
			ShowChat bool `json:"showChat"`
		} `json:"padOptions"`
	}
	b, err := os.ReadFile(etherpad.Settings)
	switch {
	case err != nil || json.Unmarshal(b, &s) != nil:
		a.Status, a.Text = NichtPruefbar, "Die Etherpad-Einstellungen ließen sich nicht lesen."
		a.Schritt = "„sudo familienwoelkchen install“ erneut ausführen."
	case s.Privacy.UpdateCheck || s.Privacy.PluginCatalog || s.Updates.Tier != "off" || len(s.Users) > 0 || !s.DisableIPlogging || s.AlleDuerfenLoeschen || s.PadOptions.ShowChat:
		a.Status, a.Text = Problem, "Eine Etherpad-Einstellung weicht vom Sollzustand ab."
		a.Schritt = "„sudo familienwoelkchen install“ erneut ausführen; es schreibt die Einstellungen neu. War die Änderung nicht von dir, Root-Zugriff prüfen."
	default:
		a.Status, a.Text = OK, "Keine Update- oder Pluginabfragen, kein Admin-Konto, keine IP-Protokollierung, Chat aus."
	}
	r.add(a)

	v := Pruefung{Bereich: "Etherpad", Titel: "Datenvolume (feste Speichergrenze)"}
	bel, berr := etherpad.Daten.Belegung()
	frei, gesamt, ferr := etherpad.Daten.Frei()
	switch {
	case berr != nil || ferr != nil || !etherpad.Daten.Eingehaengt():
		v.Status, v.Text = Problem, "Das Datenvolume ist nicht eingehängt oder nicht lesbar."
		v.Schritt = "„sudo systemctl status srv-etherpad.mount“ ansehen; danach „sudo familienwoelkchen install“ erneut ausführen."
	case !bel.Vollstaendig() && bel.Fehlend() <= 16<<20:
		v.Status, v.Text = Hinweis, fmt.Sprintf("Die Reservierung hat eine kleine Lücke (%d MiB).", bel.Fehlend()>>20)
		v.Schritt = "Nichts zu tun: Die stündliche Kontrolle belegt sie nach."
	case !bel.Vollstaendig():
		v.Status, v.Text = Problem, "Die Reservierung ist unvollständig."
		v.Schritt = "Die stündliche Kontrolle belegt fehlende Bereiche nach; bleibt die Meldung, Platz auf der Festplatte schaffen."
	case frei*100 < gesamt*15:
		v.Status, v.Text = Hinweis, fmt.Sprintf("Nur noch %d MiB von %d MiB frei; neue Pads sind gesperrt.", frei>>20, gesamt>>20)
		v.Schritt = "Abwarten, bis Pads ablaufen, oder im Adminbereich große missbräuchliche Pads löschen."
	default:
		v.Status, v.Text = OK, fmt.Sprintf("%d MiB reserviert und vollständig belegt, davon %d MiB frei.", gesamt>>20, frei>>20)
	}
	r.add(v)
}
