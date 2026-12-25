package bedarf

import (
	"strings"
	"testing"
)

// Die Karte von GPS zählt im Plan wie ein Volume, erscheint aber als Daten.
func TestDatenImPlan(t *testing.T) {
	k, ok := Nach("gps")
	if !ok || k.Volume != 0 || k.Platz() != k.Daten || k.Daten == 0 || !strings.Contains(k.PlatzText(), GBText(k.Daten)) {
		t.Fatalf("%+v", k)
	}
	wahl := map[string]bool{"gps": true}
	if VolumesKlein(wahl, nil) != k.Daten || VolumesKlein(wahl, wahl) != 0 || Erstinstallation(wahl, 0) != Erstinstallation(nil, 0)+k.Daten {
		t.Error("Karte fehlt in der Rechnung")
	}
	var summe uint64
	gefunden := false
	for _, z := range PlanZeilen(wahl, 0) {
		summe += z.Bytes
		gefunden = gefunden || z.Name == "Daten GPS"
	}
	if !gefunden || summe != Erstinstallation(wahl, 0) {
		t.Error("Planzeilen", gefunden, summe)
	}
}
