package integritaet

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"os"
	"slices"
	"strings"
)

// kontoDateien enthalten die überwachten Kontozeilen (SPEC.md 16.5; Audit
// v2.3, M-9).
var kontoDateien = []string{"passwd", "shadow", "group", "gshadow"}

// Kontozeilen liefert je Datei und Name den Prüfwert der Zeile. Mehrere Zeilen
// mit demselben Namen gehen gemeinsam ein, damit eine zweite nicht unbemerkt
// bleibt. Passwortprüfwerte stehen nie im Klartext in der Ausgangslage.
func (p *Pruefer) Kontozeilen() map[string]string {
	zeilen := map[string][]string{}
	for _, d := range kontoDateien {
		b, err := os.ReadFile(p.pfad("/etc/" + d))
		if err != nil {
			continue
		}
		for _, z := range strings.Split(string(b), "\n") {
			if z == "" {
				continue
			}
			name, _, _ := strings.Cut(z, ":")
			zeilen[d+":"+name] = append(zeilen[d+":"+name], z)
		}
	}
	out := map[string]string{}
	for k, l := range zeilen {
		h := sha256.Sum256([]byte(strings.Join(l, "\n")))
		out[k] = hex.EncodeToString(h[:])
	}
	return out
}

// kontenVergleichen meldet je Konto und je Gruppe höchstens einen Befund.
func kontenVergleichen(alt, neu map[string]string) []Befund {
	if alt == nil {
		return nil // Ausgangslage vor v2.4; die neue gilt ab jetzt
	}
	namen := map[string]bool{}
	for _, m := range []map[string]string{alt, neu} {
		for k := range m {
			_, name, _ := strings.Cut(k, ":")
			namen[name] = true
		}
	}
	art := func(datei, name string) string {
		a, gab := alt[datei+":"+name]
		n, gibt := neu[datei+":"+name]
		switch {
		case !gab && gibt:
			return "neu"
		case gab && !gibt:
			return "entfernt"
		case a != n:
			return "geändert"
		}
		return ""
	}
	var out []Befund
	for _, name := range slices.Sorted(maps.Keys(namen)) {
		melde := func(text string) {
			out = append(out, Befund{Art: Aenderung, Bereich: BereichKonten, Pfad: name, Text: text})
		}
		konto := art("passwd", name)
		switch {
		case konto != "":
			melde("Konto " + konto)
		case art("shadow", name) != "":
			melde("Passwort oder Kontosperre geändert")
		}
		gruppe := art("group", name)
		if gruppe == "" && art("gshadow", name) != "" {
			gruppe = "geändert"
		}
		// Ein neues oder entferntes Konto bringt seine gleichnamige Gruppe mit.
		if gruppe != "" && gruppe != konto {
			melde("Gruppe " + gruppe)
		}
	}
	return out
}

// KontenAngleichen übernimmt eigene Kontoänderungen in die Ausgangslage:
// vorher ist der Stand unmittelbar davor. Zeilen, die schon vorher von der
// Ausgangslage abwichen, bleiben unberührt und werden gemeldet. Ohne
// Ausgangslage tut sie nichts.
func (p *Pruefer) KontenAngleichen(vorher map[string]string) error {
	alt, err := LeseBasis(p.pfad(BasisDatei))
	if os.IsNotExist(err) || err == nil && alt.Kontozeilen == nil {
		return nil
	}
	if err != nil {
		return err
	}
	nachher := p.Kontozeilen()
	geaendert := false
	for _, m := range []map[string]string{vorher, nachher} {
		for k := range m {
			v, gab := vorher[k]
			b, bekannt := alt.Kontozeilen[k]
			n, gibt := nachher[k]
			if v != b || gab != bekannt || v == n && gab == gibt {
				continue
			}
			geaendert = true
			if gibt {
				alt.Kontozeilen[k] = n
			} else {
				delete(alt.Kontozeilen, k)
			}
		}
	}
	if !geaendert {
		return nil
	}
	return p.schreibeBasis(alt)
}
