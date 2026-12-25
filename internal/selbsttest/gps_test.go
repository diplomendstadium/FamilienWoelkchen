package selbsttest

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/gps"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
)

func TestGPSPruefen(t *testing.T) {
	a, b, c, d, e := gpsGewaehlt, gpsPruefung, gpsStand, gpsUnit, gpsKarteDa
	t.Cleanup(func() { gpsGewaehlt, gpsPruefung, gpsStand, gpsUnit, gpsKarteDa = a, b, c, d, e })
	gewaehlt, karte, pr, st, fehler, units := false, true, gps.Pruefung{Grund: "Der DNS-Eintrag fehlt."}, gps.Stand{Karte: true, Geraete: []gps.Geraet{{Name: "Geheimer Name"}}}, error(nil), map[string]string{}
	gpsGewaehlt, gpsKarteDa = func() bool { return gewaehlt }, func() bool { return karte }
	gpsPruefung = func() gps.Pruefung { return pr }
	gpsStand = func(context.Context) (gps.Stand, error) { return st, fehler }
	gpsUnit = func(_ context.Context, unit, prop string) string {
		if v, ok := units[prop]; ok {
			return v
		}
		return "enabled"
	}
	lauf := func(soll string, text string, i int) {
		t.Helper()
		r := &runner{st: &install.State{Inputs: install.StoredInputs{Domain: "familie.test"}}}
		r.gpsPruefen(context.Background())
		p := r.e.Pruefungen
		if len(p) <= i || p[i].Status != soll || !strings.Contains(p[i].Text, text) {
			t.Errorf("%q: %+v", text, p)
		}
		for _, x := range p {
			if strings.Contains(x.Text, "Geheimer Name") {
				t.Error("Selbsttest nennt ein Gerät")
			}
		}
	}
	lauf(OK, "Der DNS-Eintrag fehlt.", 0)
	gewaehlt, pr = true, gps.Pruefung{}
	lauf(OK, "1 von höchstens 20", 0)
	lauf(Hinweis, "gps.familie.test", 1)
	pr.Aktiv = true
	lauf(Hinweis, "Zertifikat", 1)
	pr.Zertifikat = true
	lauf(OK, "gültigem Zertifikat", 1)
	st.Karte = false
	lauf(Problem, "nicht lesen", 0)
	karte = false
	lauf(Hinweis, "noch nicht geladen", 0)
	units["MemoryMax"] = "infinity"
	lauf(Problem, "Speichergrenze", 0)
	units["UnitFileState"] = "disabled"
	lauf(Problem, "Neustart", 0)
	fehler = errors.New("aus")
	lauf(Problem, "antwortet nicht", 0)
}
