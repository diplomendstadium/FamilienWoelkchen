package broker

// GPS im Broker (SPEC.md 3.3.1, 10.8): Zustand für den Adminbereich und die
// Überwachung von Ortungsdienst und Verwaltung. Standorte sieht der Broker
// nie; der Ortungsdienst hat keinen Zugang zu ihm.

import (
	"context"
	"encoding/json"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/gps"
)

// Im Test ersetzbar.
var (
	GPSWahlPfad     = gps.WahlPfad
	GPSPruefungPfad = gps.PruefungPfad
)

const gpsVerwaltungUnit = "familienwoelkchen-verwaltung@" + gps.Dienst + ".service"

// GPSAuftraege sind die Auftragsarten der Komponente.
var GPSAuftraege = []string{"gps-pruefen", "gps-anwahl", "gps-abwahl", "gps-karte"}

func gpsAbsichtlichGestoppt(u string) bool {
	return (u == gps.OrtungUnit || u == gpsVerwaltungUnit) && !gps.LiesWahl(GPSWahlPfad)
}

func init() {
	FixedUnits = append(FixedUnits, gps.OrtungUnit, gpsVerwaltungUnit)
	unitParam[gps.OrtungUnit] = "gps"
	unitParam[gpsVerwaltungUnit] = "verwaltung-gps"
	for _, art := range GPSAuftraege {
		adminJobs[art] = true
	}
	operations["gps.status"] = operation{allowed: []string{"root", "fw-admin"},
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
				"gewaehlt": gps.LiesWahl(GPSWahlPfad),
				"pruefung": gps.LiesPruefung(GPSPruefungPfad),
				"ortung":   UnitZustand(ctx, gps.OrtungUnit),
				"karte":    gps.KarteAktuell(gps.SollKarte(), gps.KartePfad, gps.KarteStandPfad),
				"ipv4":     is.IPv4, "ipv6": v6,
			}
			for _, art := range GPSAuftraege {
				if a := letzterAuftrag(ctx, art); a != nil {
					out[art] = a
				}
			}
			return out, nil
		}}
}
