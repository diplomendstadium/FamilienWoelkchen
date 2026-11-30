package strictjson

import (
	"strings"
	"testing"
)

type inner struct {
	A string `json:"a"`
	B *int   `json:"b,omitempty"`
}
type outer struct {
	X  string  `json:"x"`
	In inner   `json:"in"`
	L  []inner `json:"l"`
}

func TestDecode(t *testing.T) {
	ok := `{"x":"1","in":{"a":"q"},"l":[{"a":"r","b":2}]}`
	var o outer
	if err := Decode([]byte(ok), 1<<10, &o); err != nil {
		t.Fatalf("gültiges JSON abgelehnt: %v", err)
	}
	if o.L[0].A != "r" || *o.L[0].B != 2 {
		t.Fatalf("falsch dekodiert: %+v", o)
	}
	bad := map[string]string{
		"doppelt oben":     `{"x":"1","x":"2","in":{"a":"q"},"l":[]}`,
		"doppelt innen":    `{"x":"1","in":{"a":"q","a":"r"},"l":[]}`,
		"doppelt in Liste": `{"x":"1","in":{"a":"q"},"l":[{"a":"r","a":"s"}]}`,
		"unbekannt":        `{"x":"1","in":{"a":"q"},"l":[],"y":1}`,
		"fehlt oben":       `{"in":{"a":"q"},"l":[]}`,
		"fehlt innen":      `{"x":"1","in":{},"l":[]}`,
		"fehlt in Liste":   `{"x":"1","in":{"a":"q"},"l":[{}]}`,
		"Rest":             `{"x":"1","in":{"a":"q"},"l":[]} {}`,
		"BOM":              "\xef\xbb\xbf" + `{"x":"1","in":{"a":"q"},"l":[]}`,
		"UTF-8":            `{"x":"` + "\xff" + `","in":{"a":"q"},"l":[]}`,
		"zu groß":          `{"x":"` + strings.Repeat("a", 2000) + `","in":{"a":"q"},"l":[]}`,
		"zu tief":          strings.Repeat("[", 40) + strings.Repeat("]", 40),
		"Typ":              `{"x":1,"in":{"a":"q"},"l":[]}`,
	}
	for name, in := range bad {
		var o outer
		if err := Decode([]byte(in), 1<<10, &o); err == nil {
			t.Errorf("%s: hätte abgelehnt werden müssen", name)
		}
	}
}
