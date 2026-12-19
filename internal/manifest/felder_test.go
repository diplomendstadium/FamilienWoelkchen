package manifest

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// manifestFelder sammelt alle JSON-Feldnamen des Manifests mit Pfad.
func manifestFelder(t reflect.Type, pfad string, out *[]string, gesehen map[reflect.Type]bool) {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array || t.Kind() == reflect.Map {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct || gesehen[t] {
		return
	}
	gesehen[t] = true
	defer delete(gesehen, t)
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if name == "" {
			name = f.Name
		}
		p := pfad + "." + name
		*out = append(*out, p)
		manifestFelder(f.Type, p, out, gesehen)
	}
}

// Ältere Versionen lesen das Manifest streng und lehnen unbekannte Felder
// ab (strictjson). Ein neues Feld machte das Update von jeder älteren
// Version auf die neue unmöglich (Laborbefund v2.0). Die Feldnamen sind
// deshalb eingefroren; die Liste ist der Stand von v1.10.
func TestManifestFelderEingefroren(t *testing.T) {
	var ist []string
	manifestFelder(reflect.TypeOf(Manifest{}), "", &ist, map[reflect.Type]bool{})
	slices.Sort(ist)
	if got := strings.Join(ist, "\n"); got != strings.TrimSpace(felderV110) {
		t.Fatalf("Feldnamen des Manifests geändert; ältere Versionen könnten nicht mehr updaten.\nist:\n%s", got)
	}
}
