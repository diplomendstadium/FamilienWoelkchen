package selbsttest

import (
	"context"
	"fmt"
	"strings"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/pruefbericht"
)

// nextcloudPruefen prüft Härtung, Rollen und Datenvolume (SPEC.md 10.2 bis
// 10.4). Der Selbsttest ändert nichts; das Nachbelegen des Volumes erledigt
// die stündliche Kontrolle des Brokers.
func (r *runner) nextcloudPruefen(ctx context.Context) {
	if !r.st.Inputs.Nextcloud() {
		// Seit v2.1 wählbar: ohne Wahl gibt es nichts zu prüfen.
		r.add(Pruefung{Bereich: "Nextcloud", Titel: "Einrichtung", Status: OK,
			Text: "Nextcloud ist nicht gewählt; ihre Dienste sind angehalten. Wählen geht im Adminbereich unter „Nextcloud“."})
		return
	}
	if !nextcloud.Installiert() {
		r.add(Pruefung{Bereich: "Nextcloud", Titel: "Einrichtung", Status: Problem,
			Text: "Nextcloud ist nicht eingerichtet.", Schritt: "„sudo familienwoelkchen install“ erneut ausführen."})
		r.e.Nextcloud = &pruefbericht.NextcloudBefund{Fehler: "nicht_installiert"}
		return
	}
	occ := nextcloud.Occ{Beat: r.fp.Herzschlag}
	befund := &pruefbericht.NextcloudBefund{Abweichungen: []pruefbericht.Abweichung{}}
	r.e.Nextcloud = befund

	ab, err := occ.Pruefen(ctx, r.st.Inputs.Domain)
	if err == nil {
		var rollen nextcloud.Rollen
		if rollen, err = occ.LeseRollen(ctx); err == nil {
			ab = append(ab, nextcloud.RollenPruefen(rollen)...)
		}
	}
	p := Pruefung{Bereich: "Nextcloud", Titel: "Härtung: TOTP-Pflicht, Linkregeln, Föderation, Mail, Außenkontakte"}
	switch {
	case err != nil:
		befund.Fehler = "occ"
		p.Status, p.Text = NichtPruefbar, "Die Nextcloud-Einstellungen ließen sich nicht lesen."
		p.Schritt = "Prüfen, ob Nextcloud läuft (Dienste oben); danach den Selbsttest wiederholen."
	case len(ab) == 0:
		p.Status = OK
		p.Text = fmt.Sprintf("Alle %d Regelgruppen entsprechen dem Sollzustand; kein Nextcloud-Administrator, keine Passwortkopie in Tokens.", len(nextcloud.Regeln))
	default:
		regeln := map[string]bool{}
		var namen []string
		for _, a := range ab {
			befund.Abweichungen = append(befund.Abweichungen, pruefbericht.Abweichung{Regel: a.Regel, Objekt: a.Objekt})
			if !regeln[a.Regel] {
				regeln[a.Regel] = true
				namen = append(namen, a.Regel)
			}
		}
		p.Status = Problem
		p.Text = "Abweichung bei: " + strings.Join(namen, "; ") + "."
		p.Schritt = "„sudo familienwoelkchen install“ erneut ausführen; es stellt die Einstellungen wieder her. War die Änderung nicht von dir, Root-Zugriff prüfen."
	}
	r.add(p)

	v := Pruefung{Bereich: "Nextcloud", Titel: "Datenvolume (feste Speichergrenze)"}
	b, berr := nextcloud.LeseBelegung(nextcloud.VolumeImage)
	frei, gesamt, ferr := nextcloud.VolumeFrei()
	switch {
	case berr != nil || ferr != nil || !nextcloud.Eingehaengt():
		v.Status, v.Text = Problem, "Das Datenvolume ist nicht eingehängt oder nicht lesbar."
		v.Schritt = "„sudo systemctl status srv-nextcloud.mount“ ansehen; danach „sudo familienwoelkchen install“ erneut ausführen."
	case !b.Vollstaendig() && b.Fehlend() <= 64<<20:
		v.Status = Hinweis
		v.Text = fmt.Sprintf("Die Reservierung hat eine kleine Lücke (%d MiB); ext4 gibt beim Nullen einzelne Bereiche frei.", b.Fehlend()>>20)
		v.Schritt = "Nichts zu tun: Die stündliche Kontrolle belegt sie nach."
	case !b.Vollstaendig():
		v.Status = Problem
		v.Text = fmt.Sprintf("Die Reservierung ist unvollständig (%.1f von %.1f GiB belegt).", float64(b.Belegt)/float64(nextcloud.GiB), float64(b.Groesse)/float64(nextcloud.GiB))
		v.Schritt = "Die stündliche Kontrolle belegt fehlende Bereiche nach; bleibt die Meldung, Platz auf der Festplatte schaffen."
	case frei*10 < gesamt:
		v.Status = Hinweis
		v.Text = fmt.Sprintf("%.1f GiB reserviert und vollständig belegt; nur noch %.1f GiB frei.", float64(gesamt)/float64(nextcloud.GiB), float64(frei)/float64(nextcloud.GiB))
		v.Schritt = "Nicht mehr benötigte Dateien löschen oder die Festplatte vergrößern und „sudo familienwoelkchen nextcloud volume-vergroessern“ ausführen."
	default:
		v.Status = OK
		v.Text = fmt.Sprintf("%.1f GiB reserviert und vollständig belegt, davon %.1f GiB frei.", float64(gesamt)/float64(nextcloud.GiB), float64(frei)/float64(nextcloud.GiB))
	}
	r.add(v)
}
