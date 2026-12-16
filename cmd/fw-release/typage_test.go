package main

import (
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/luecke"
)

// Die Zuordnung im Lückenabgleich kennt genau die Pakete des Bündels.
func TestTypagePaketeWieLueckenabgleich(t *testing.T) {
	ps, err := typagePakete("../..")
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != len(luecke.TypagePakete) {
		t.Errorf("%d Pakete im Lockfile, %d in luecke.TypagePakete", len(ps), len(luecke.TypagePakete))
	}
	for _, p := range ps {
		if !luecke.TypagePakete[p.Name+"@"+p.Version] {
			t.Errorf("%s@%s fehlt in luecke.TypagePakete", p.Name, p.Version)
		}
	}
}
