package broker

// Lernspiele im Broker (SPEC.md 3.3.1, 10.5): Zustand für den Adminbereich,
// Überwachung des Dienstes und die Aufträge Prüfen, Wählen und Abwählen.
// Die Aufträge führt der Jobausführer als root aus; Konten, Codes und
// Statistik erreicht der Adminbereich direkt über den Verwaltungssocket der
// Lernspiele.

import (
	"context"
	"encoding/json"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/lernen"
)

// Im Test ersetzbar.
var (
	LernenWahlPfad     = lernen.WahlPfad
	LernenPruefungPfad = lernen.PruefungPfad
)

// lernenAbsichtlichGestoppt: Bei abgewählten Lernspielen ist der gestoppte
// Dienst kein Ausfall.
func lernenAbsichtlichGestoppt(u string) bool {
	return (u == lernen.Unit || u == lernen.SocketUnit) && !lernen.LiesWahl(LernenWahlPfad)
}

func init() {
	FixedUnits = append(FixedUnits, lernen.Unit)
	unitParam[lernen.Unit] = "lernen"
	adminJobs["lernen-pruefen"] = true
	adminJobs["lernen-anwahl"] = true
	adminJobs["lernen-abwahl"] = true
	operations["lernen.status"] = operation{allowed: []string{"root", "fw-admin"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			if err := noArgs(raw); err != nil {
				return nil, err
			}
			is := leseInstallStand().Eingaben
			v6 := ""
			if is.UseIPv6 {
				v6 = is.IPv6
			}
			out := map[string]any{
				"gewaehlt": lernen.LiesWahl(LernenWahlPfad),
				"pruefung": lernen.LiesPruefung(LernenPruefungPfad),
				"dienst":   UnitZustand(ctx, lernen.Unit),
				"ipv4":     is.IPv4, "ipv6": v6,
			}
			for _, art := range []string{"lernen-pruefen", "lernen-anwahl", "lernen-abwahl"} {
				if a := letzterAuftrag(ctx, art); a != nil {
					out[art] = a
				}
			}
			return out, nil
		}}
}
