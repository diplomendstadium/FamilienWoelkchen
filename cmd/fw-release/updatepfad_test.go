package main

import (
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
)

// v1.1 wurde ohne Updatepfad veröffentlicht; laufende v1.0-Instanzen lehnten
// sie ab. prepare verhindert das für jede weitere Freigabe.
func TestPruefeUpdatepfad(t *testing.T) {
	vs := func(s ...string) []version.Version {
		var out []version.Version
		for _, x := range s {
			out = append(out, version.MustParse(x))
		}
		return out
	}
	for name, f := range map[string]struct {
		frueher []version.Version
		ab      string
		ok      bool
	}{
		"erste Freigabe ohne Pfad":          {nil, "", true},
		"frühere Freigabe, Pfad fehlt":      {vs("v1.0", "v1.1"), "", false},
		"Pfad ab ältester":                  {vs("v1.0", "v1.1"), "v1.0", true},
		"Pfad ab neuester":                  {vs("v1.1", "v1.0"), "v1.1", true},
		"Pfad schließt neueste aus":         {vs("v1.0", "v1.1"), "v1.2", false},
		"Pfad numerisch, nicht lexikalisch": {vs("v1.9", "v1.10"), "v1.10", true},
		"ungültiger Pfad":                   {vs("v1.0"), "1.0", false},
	} {
		err := pruefeUpdatepfad(f.frueher, f.ab)
		if (err == nil) != f.ok {
			t.Errorf("%s: err=%v, ok erwartet=%v", name, err, f.ok)
		}
	}
}
