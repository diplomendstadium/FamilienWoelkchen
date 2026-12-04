package broker

// Stand der Reputationsprüfung für den Adminbereich (SPEC.md 16.3, 21.2).

import (
	"context"
	"encoding/json"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/reputation"
)

// reputationZeile ist ein Ergebnis mit den Angaben der Liste.
type reputationZeile struct {
	reputation.Ergebnis
	Austragen      string `json:"austragen"`
	Einschraenkung string `json:"einschraenkung"`
}

func init() {
	operations["status.reputation"] = operation{allowed: []string{"root", "fw-admin"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			if err := noArgs(raw); err != nil {
				return nil, err
			}
			st, err := events()
			if err != nil {
				return nil, err
			}
			es, err := reputation.Lesen(ctx, st.DB())
			if err != nil {
				return nil, err
			}
			zs := []reputationZeile{}
			for _, e := range es {
				q, _ := reputation.QuelleNach(e.Quelle)
				zs = append(zs, reputationZeile{Ergebnis: e, Austragen: q.Austragen, Einschraenkung: q.Einschraenkung})
			}
			out := map[string]any{"ergebnisse": zs, "text": reputation.Zusammenfassen(es).Text(),
				"quellen": reputation.Quellen, "version": reputation.QuellenVersion}
			js, _ := jobs()
			if j, err := js.Letzter(ctx, "reputation"); err == nil {
				j.Ergebnis = ""
				out["job"] = j
			}
			return out, nil
		}}
}
