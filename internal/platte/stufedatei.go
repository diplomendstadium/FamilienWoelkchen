package platte

import (
	"os"
	"strings"
)

// StufeDatei veröffentlicht die aktuelle Stufe für Dienste ohne Brokerzugriff
// auf den Automaten (VPN-Adapter, DNS-Filter). Der Broker schreibt sie bei
// jeder Messung; lesbar für die Gruppe fw-broker.
const StufeDatei = "/run/familienwoelkchen/plattenstufe"

// LiesStufeDatei liefert die veröffentlichte Stufe; ohne lesbare Datei D0.
func LiesStufeDatei(pfad string) Stufe {
	b, err := os.ReadFile(pfad)
	if err != nil {
		return D0
	}
	s, _ := ParseStufe(strings.TrimSpace(string(b)))
	return s
}
