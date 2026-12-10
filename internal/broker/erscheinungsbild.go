package broker

// Erscheinungsbild der eigenen Seiten (SPEC.md 10.1, 21.2): Der Adminbereich
// liest und wählt es; der Broker prüft die Kennung gegen die feste Liste,
// speichert sie und startet den Auftrag „erscheinungsbild“, der als root
// Stylesheet und Nextcloud-Erscheinungsbild umstellt.

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/erscheinungsbild"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
)

func init() {
	operations["erscheinungsbild.lesen"] = operation{
		allowed: []string{"root", "fw-admin"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			if err := noArgs(raw); err != nil {
				return nil, err
			}
			st, err := events()
			if err != nil {
				return nil, err
			}
			v := betriebdb.Einstellung(ctx, st.DB(), erscheinungsbild.Schluessel, "")
			return map[string]any{"bild": erscheinungsbild.Normal(v)}, nil
		},
	}
	operations["erscheinungsbild.setzen"] = operation{
		allowed: []string{"root", "fw-admin"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				Bild string `json:"bild"`
			}
			if err := strictjson.Decode(raw, 64, &a); err != nil {
				return nil, err
			}
			if !erscheinungsbild.Gueltig(a.Bild) {
				return nil, errors.New("strictjson: unbekanntes Erscheinungsbild")
			}
			st, err := events()
			if err != nil {
				return nil, err
			}
			if err := betriebdb.SetzeEinstellung(ctx, st.DB(), erscheinungsbild.Schluessel, a.Bild, Now()); err != nil {
				return nil, err
			}
			js, err := jobs()
			if err != nil {
				return nil, err
			}
			// Wartet oder läuft schon eine Umstellung, entsteht kein zweiter
			// Auftrag: Er liest die Wahl beim Start und nach dem Umstellen
			// erneut (install.ErscheinungsbildAnwenden).
			id, err := js.Anlegen(ctx, "erscheinungsbild", herkunft[callerFrom(ctx)])
			if err != nil && !errors.Is(err, job.ErrBelegt) {
				return nil, err
			}
			if serr := StarteJobs(ctx); serr != nil && err == nil {
				return nil, serr
			}
			return map[string]any{"id": id, "bild": a.Bild}, nil
		},
	}
}
