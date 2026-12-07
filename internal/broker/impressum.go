package broker

// Impressum der Startseite (SPEC.md 10.1, 21.2): Der Adminbereich liest und
// setzt den Text; der Broker prüft ihn erneut, speichert ihn im
// Betriebsspeicher und schreibt die statische Seite neu.

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/impressum"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
)

// ImpressumSchreiben schreibt die Seite /impressum/; das Hauptprogramm setzt
// install.SchreibeImpressum ein (das Paket install hängt vom Broker ab).
var ImpressumSchreiben func(text string) error

func init() {
	operations["impressum.lesen"] = operation{
		allowed: []string{"root", "fw-admin"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			if err := noArgs(raw); err != nil {
				return nil, err
			}
			st, err := events()
			if err != nil {
				return nil, err
			}
			v := betriebdb.Einstellung(ctx, st.DB(), impressum.Schluessel, "")
			return map[string]any{"text": v, "standard": v == ""}, nil
		},
	}
	operations["impressum.setzen"] = operation{
		allowed: []string{"root", "fw-admin"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				Text string `json:"text"`
			}
			if err := strictjson.Decode(raw, 48<<10, &a); err != nil {
				return nil, err
			}
			t, err := impressum.Pruefen(a.Text)
			if err != nil {
				return nil, errors.New("strictjson: " + err.Error())
			}
			if ImpressumSchreiben == nil {
				return nil, errors.New("Impressumseite nicht beschreibbar")
			}
			st, err := events()
			if err != nil {
				return nil, err
			}
			if err := betriebdb.SetzeEinstellung(ctx, st.DB(), impressum.Schluessel, t, Now()); err != nil {
				return nil, err
			}
			return map[string]any{"standard": t == ""}, ImpressumSchreiben(t)
		},
	}
}
