package selbsttest

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lernen"
)

func TestLernenPruefen(t *testing.T) {
	alt := []any{lernenGewaehlt, lernenPruefung, lernenAufruf, lernenUnit}
	t.Cleanup(func() {
		lernenGewaehlt = alt[0].(func() bool)
		lernenPruefung = alt[1].(func() lernen.Pruefung)
		lernenAufruf = alt[2].(func(context.Context, string, any) error)
		lernenUnit = alt[3].(func(context.Context, string, string) string)
	})
	gewaehlt, pr, fehler, units := true, lernen.Pruefung{}, error(nil), map[string]string{}
	lernenGewaehlt = func() bool { return gewaehlt }
	lernenPruefung = func() lernen.Pruefung { return pr }
	lernenAufruf = func(_ context.Context, op string, aus any) error {
		if s, ok := aus.(*lernen.Status); ok {
			s.Konten = 7
		}
		return fehler
	}
	lernenUnit = func(_ context.Context, unit, prop string) string {
		if v, ok := units[unit+"/"+prop]; ok {
			return v
		}
		if prop == "MemoryMax" {
			return "201326592"
		}
		return "enabled"
	}
	lauf := func() []Pruefung {
		r := &runner{st: &install.State{Inputs: install.StoredInputs{Domain: "familie.test"}}}
		r.lernenPruefen(context.Background())
		return r.e.Pruefungen
	}

	gewaehlt = false
	if p := lauf(); len(p) != 1 || p[0].Status != OK || !strings.Contains(p[0].Text, "abgewählt") {
		t.Fatalf("abgewählt: %+v", p)
	}
	gewaehlt = true
	p := lauf()
	if len(p) != 2 || p[0].Status != OK || !strings.Contains(p[0].Text, "7 Konten") || p[1].Status != Hinweis ||
		!strings.Contains(p[1].Text, "lernen.familie.test") {
		t.Fatalf("ohne DNS: %+v", p)
	}
	pr = lernen.Pruefung{Aktiv: true, Zertifikat: true}
	if p := lauf(); p[1].Status != OK {
		t.Fatalf("aktiv: %+v", p)
	}
	units[lernen.Unit+"/MemoryMax"] = "infinity"
	if p := lauf(); p[0].Status != Problem || !strings.Contains(p[0].Text, "Speichergrenze") {
		t.Fatalf("ohne Grenze: %+v", p)
	}
	delete(units, lernen.Unit+"/MemoryMax")
	units[lernen.SocketUnit+"/UnitFileState"] = "disabled"
	if p := lauf(); p[0].Status != Problem || !strings.Contains(p[0].Text, lernen.SocketUnit) {
		t.Fatalf("ohne Autostart: %+v", p)
	}
	fehler = errors.New("kaputt")
	if p := lauf(); p[0].Status != Problem || !strings.Contains(p[0].Text, "antwortet nicht") {
		t.Fatalf("Dienst aus: %+v", p)
	}
}
