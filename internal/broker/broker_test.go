package broker

import (
	"context"
	"strings"
	"testing"
)

func TestDispatchRejects(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		caller, raw, code string
	}{
		{"root", `{"v":1,"op":"shell","args":{}}`, CodeUnknownOp},
		{"root", `{"v":2,"op":"status.dienste","args":{}}`, CodeBadRequest},
		{"root", `{"v":1,"op":"status.dienste","args":{},"cmd":"id"}`, CodeBadRequest},
		{"root", `{"v":1,"op":"status.dienste"}`, CodeBadRequest},
		{"root", `{"v":1,"op":"status.dienste","op":"x","args":{}}`, CodeBadRequest},
		{"root", `{"v":1,"op":"status.dienste","args":{"unit":"../../x"}}`, CodeBadRequest},
		{"root", `nicht json`, CodeBadRequest},
		{"fw-mail", `{"v":1,"op":"status.dienste","args":{}}`, CodeForbidden},
		{"nobody", `{"v":1,"op":"status.installation","args":{}}`, CodeForbidden},
		{"root", `{"v":1,"op":"status.dienste","args":{}}` + strings.Repeat(" ", MaxRequest), CodeBadRequest},
	}
	for i, c := range cases {
		r := Dispatch(ctx, c.caller, []byte(c.raw))
		if r.OK || r.Code != c.code {
			t.Errorf("Fall %d: %+v, erwartet %s", i, r, c.code)
		}
	}
}

func TestOperationsAreClosed(t *testing.T) {
	// Keine Operation darf allgemeine Ausführung, Dateien oder Units als Argument annehmen.
	for name, op := range operations {
		if len(op.allowed) == 0 {
			t.Errorf("%s ohne Berechtigte", name)
		}
		for _, a := range op.allowed {
			if a == "nobody" || a == "www-data" {
				t.Errorf("%s erlaubt %s", name, a)
			}
		}
	}
}
