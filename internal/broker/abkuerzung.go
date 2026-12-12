package broker

// Domain-Abkürzungen (SPEC.md 6.2): Der Adminbereich liest und ändert die
// Liste; der Broker prüft jeden Eintrag erneut, speichert die Liste und
// startet den Auftrag „abkuerzungen“, der die DNS-Einträge prüft und die
// Weiterleitungen für Caddy schreibt. Der Broker selbst hat kein Netz.

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/abkuerzung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
)

// abkuerzungPruefen startet den Prüfauftrag (oder findet den wartenden).
func abkuerzungPruefen(ctx context.Context) (int64, error) {
	js, err := jobs()
	if err != nil {
		return 0, err
	}
	id, err := js.Anlegen(ctx, "abkuerzungen", herkunft[callerFrom(ctx)])
	if err != nil && !errors.Is(err, job.ErrBelegt) {
		return 0, err
	}
	if serr := StarteJobs(ctx); serr != nil && err == nil {
		return 0, serr
	}
	return id, nil
}

func init() {
	operations["abkuerzung.lesen"] = operation{
		allowed: []string{"root", "fw-admin"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			if err := noArgs(raw); err != nil {
				return nil, err
			}
			st, err := events()
			if err != nil {
				return nil, err
			}
			is := leseInstallStand().Eingaben
			v6 := ""
			if is.UseIPv6 {
				v6 = is.IPv6
			}
			liste := abkuerzung.Laden(betriebdb.Einstellung(ctx, st.DB(), abkuerzung.Schluessel, ""))
			if liste == nil {
				liste = []abkuerzung.Eintrag{}
			}
			pr := abkuerzung.LadePruefung(betriebdb.Einstellung(ctx, st.DB(), abkuerzung.SchluesselPruefung, ""))
			zustand := map[string]abkuerzung.Pruefung{}
			for _, e := range liste {
				zustand[e.Domain] = abkuerzung.ZustandVon(e, pr)
			}
			return map[string]any{"liste": liste, "pruefung": zustand, "domain": is.Domain,
				"ipv4": is.IPv4, "ipv6": v6, "etherpad": is.Etherpad}, nil
		},
	}
	operations["abkuerzung.setzen"] = operation{
		allowed: []string{"root", "fw-admin"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				Aktion string `json:"aktion"` // hinzufuegen, entfernen, pruefen
				Domain string `json:"domain,omitempty"`
				WWW    bool   `json:"www,omitempty"`
				Ziel   string `json:"ziel,omitempty"`
			}
			if err := strictjson.Decode(raw, 1024, &a); err != nil {
				return nil, err
			}
			st, err := events()
			if err != nil {
				return nil, err
			}
			is := leseInstallStand().Eingaben
			if is.Domain == "" {
				return nil, errors.New("Installation nicht abgeschlossen")
			}
			liste := abkuerzung.Laden(betriebdb.Einstellung(ctx, st.DB(), abkuerzung.Schluessel, ""))
			switch a.Aktion {
			case "pruefen":
			case "hinzufuegen":
				d, err := abkuerzung.NormDomain(a.Domain)
				if err != nil || d != a.Domain {
					return nil, errors.New("strictjson: Domain ungültig")
				}
				e := abkuerzung.Eintrag{Domain: d, WWW: a.WWW, Ziel: a.Ziel}
				if abkuerzung.PruefeZiel(e.Ziel, is.Etherpad) != nil {
					return nil, errors.New("strictjson: Ziel ungültig")
				}
				if len(liste) >= abkuerzung.Max {
					return nil, errors.New("strictjson: zu viele Domain-Abkürzungen")
				}
				if err := abkuerzung.Konflikt(liste, e, is.Domain); err != nil {
					return nil, errors.New("strictjson: " + err.Error())
				}
				liste = append(liste, e)
			case "entfernen":
				n := len(liste)
				for i, e := range liste {
					if e.Domain == a.Domain {
						liste = append(liste[:i], liste[i+1:]...)
						break
					}
				}
				if len(liste) == n {
					return nil, errors.New("strictjson: Domain nicht eingetragen")
				}
			default:
				return nil, errors.New("strictjson: unbekannte Aktion")
			}
			if a.Aktion != "pruefen" {
				if err := betriebdb.SetzeEinstellung(ctx, st.DB(), abkuerzung.Schluessel, abkuerzung.Text(liste), Now()); err != nil {
					return nil, err
				}
			}
			id, err := abkuerzungPruefen(ctx)
			if err != nil {
				return nil, err
			}
			return map[string]any{"id": id}, nil
		},
	}
}
