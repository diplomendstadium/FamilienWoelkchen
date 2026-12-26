package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// Die Terminalausgabe eines Updates nennt Grund und Zahlen in Worten.
func TestUpdateErgebnisText(t *testing.T) {
	var w wartungsErgebnis
	w.U1.Zustand, w.U1.Version, w.U1.Grund, w.U1.Frei, w.U1.Noetig = "zurueckgestellt", "v2.8", "platz", 5_000_000_000, 6_442_450_944
	text := func() string {
		b, _ := json.Marshal(w)
		var e struct{ U1 updateErgebnis }
		if err := json.Unmarshal(b, &e); err != nil {
			t.Fatal(err)
		}
		return e.U1.Text()
	}
	if s := text(); s != "zurückgestellt (v2.8): nicht genug freier Platz, frei 5,0 GB, nötig 6,4 GB. Die installierte Version läuft weiter." {
		t.Error(s)
	}
	w.U1.Grund, w.U1.Frei, w.U1.Noetig, w.U1.Befunde = "vorpruefung", 0, 0, []string{"Speicherplatz (Code PF_RES_PLATTE)"}
	if s := text(); !strings.Contains(s, "nicht bestanden – Speicherplatz (Code PF_RES_PLATTE)") {
		t.Error(s)
	}
	for _, z := range []string{"", "keine", "geplant", "installiert", "zurueckgenommen", "offen", "fehler"} {
		w.U1.Zustand = z
		if s := text(); s == "" || strings.HasPrefix(s, " ") || strings.Contains(s, "ue") && z != "" && !strings.Contains(s, "neue") {
			t.Errorf("%q: %q", z, s)
		}
	}
}
