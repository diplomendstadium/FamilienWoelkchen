package install

import "github.com/diplomendstadium/FamilienWoelkchen/internal/integritaet"

// eigeneKonten übernimmt Kontoänderungen des eigenen Schritts in die
// Ausgangslage der Integritätsprüfung (SPEC.md 16.5):
// defer eigeneKonten()()
func eigeneKonten() func() {
	p := &integritaet.Pruefer{}
	vorher := p.Kontozeilen()
	return func() { p.KontenAngleichen(vorher) }
}
