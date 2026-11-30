package version

import (
	"encoding/json"
	"strings"
	"testing"
)

// T28: Versionsschema und numerische Reihenfolge.
func TestParseAccepts(t *testing.T) {
	for _, s := range []string{"v0.1", "v0.0", "v1.0", "v2.39", "v10.0", "v0.10",
		"v18446744073709551616.0",                    // 2^64
		"v0.340282366920938463463374607431768211457", // > 2^128
		"v" + strings.Repeat("9", 120) + "." + strings.Repeat("9", 120),
	} {
		v, err := Parse(s)
		if err != nil {
			t.Errorf("Parse(%q): %v", s, err)
			continue
		}
		if v.String() != s {
			t.Errorf("String() = %q, erwartet %q", v.String(), s)
		}
	}
}

func TestParseRejects(t *testing.T) {
	for _, s := range []string{
		"", "v", "v1", "1.0", "V1.0", "v01.0", "v1.00", "v00.1", "v0.01",
		"v1.0.0", "v1.2.3", "v1.0-rc1", "v1.0+build", "v-1.0", "v+1.0",
		"v1.0 ", " v1.0", "v1.0\n", "v1..0", "v.1", "v1.", "v１.0", "v1.0\x00",
		"v1,0", "v1.0a", "v0x1.0", "v1e3.0",
		"v" + strings.Repeat("1", MaxLen) + ".0",
	} {
		if _, err := Parse(s); err == nil {
			t.Errorf("Parse(%q) hätte abgelehnt werden müssen", s)
		}
	}
}

func TestOrdering(t *testing.T) {
	ordered := []string{
		"v0.0", "v0.1", "v0.9", "v0.10", "v0.11", "v0.100",
		"v1.0", "v2.0", "v2.39", "v2.100", "v2.999", "v10.0",
		"v18446744073709551615.0", "v18446744073709551616.0", "v18446744073709551616.1",
		"v" + strings.Repeat("9", 100) + ".0",
	}
	for i := range ordered {
		for j := range ordered {
			a, b := MustParse(ordered[i]), MustParse(ordered[j])
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got := Compare(a, b); got != want {
				t.Errorf("Compare(%s, %s) = %d, erwartet %d", a, b, got, want)
			}
		}
	}
}

func TestFirstReleaseIsV01(t *testing.T) {
	if !Less(MustParse("v0.0"), MustParse("v0.1")) || MustParse("v0.1").String() != "v0.1" {
		t.Fatal("v0.1 muss als erste Freigabe darstellbar sein")
	}
}

func TestJSONIsString(t *testing.T) {
	var s struct {
		V Version `json:"v"`
	}
	if err := json.Unmarshal([]byte(`{"v":"v2.100"}`), &s); err != nil || s.V.String() != "v2.100" {
		t.Fatalf("Unmarshal: %v %v", s.V, err)
	}
	for _, bad := range []string{`{"v":2.1}`, `{"v":"v2.01"}`, `{"v":null}`, `{"v":"v1.0.0"}`} {
		var x struct {
			V Version `json:"v"`
		}
		err := json.Unmarshal([]byte(bad), &x)
		if err == nil && !x.V.IsZero() {
			t.Errorf("%s hätte abgelehnt werden müssen", bad)
		}
	}
	out, _ := json.Marshal(struct {
		V Version `json:"v"`
	}{MustParse("v0.1")})
	if string(out) != `{"v":"v0.1"}` {
		t.Errorf("Marshal = %s", out)
	}
}
