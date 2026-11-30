package broker

import (
	"context"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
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

func TestEventOps(t *testing.T) {
	EventPath = t.TempDir() + "/betrieb.db"
	defer func() { evStore.Close(); evStore = nil; EventPath = "" }()
	ctx := context.Background()
	cases := []struct {
		caller, raw string
		ok          bool
		code        string
	}{
		{"fw-admin", `{"v":1,"op":"ereignis.melden","args":{"code":"LOGIN_LIMIT_SERVICE"}}`, true, CodeOK},
		{"fw-mail", `{"v":1,"op":"ereignis.melden","args":{"code":"LOGIN_LIMIT_SERVICE"}}`, true, CodeOK},
		// Root-Codes kann kein Dienst über den Broker fälschen.
		{"fw-mail", `{"v":1,"op":"ereignis.melden","args":{"code":"ACCOUNT_EMERGENCY_RESET"}}`, false, CodeForbidden},
		// Die Komponente ist kein Argument.
		{"fw-vpn", `{"v":1,"op":"ereignis.melden","args":{"code":"LOGIN_LIMIT_SERVICE","komponente":"admin"}}`, false, CodeBadRequest},
		{"fw-vpn", `{"v":1,"op":"ereignis.melden","args":{"code":"Fehler bei 203.0.113.9"}}`, false, CodeBadRequest},
		{"fw-vpn", `{"v":1,"op":"ereignis.melden","args":{"code":"NEU_UNBEKANNT"}}`, true, CodeOK},
		{"nobody", `{"v":1,"op":"ereignis.melden","args":{"code":"LOGIN_LIMIT_SERVICE"}}`, false, CodeForbidden},
		{"fw-mail", `{"v":1,"op":"ereignisse.liste","args":{}}`, false, CodeForbidden},
	}
	for i, c := range cases {
		r := Dispatch(ctx, c.caller, []byte(c.raw))
		if r.OK != c.ok || r.Code != c.code {
			t.Errorf("Fall %d: %+v", i, r)
		}
	}
	r := Dispatch(ctx, "fw-admin", []byte(`{"v":1,"op":"ereignisse.liste","args":{}}`))
	rows, ok := r.Daten.([]ereignis.Row)
	if !r.OK || !ok || len(rows) != 3 {
		t.Fatalf("Liste: %+v", r)
	}
	seen := map[string]string{}
	for _, row := range rows {
		seen[row.Komponente] = row.Code
	}
	if seen["admin"] != "LOGIN_LIMIT_SERVICE" || seen["mail"] != "LOGIN_LIMIT_SERVICE" || seen["vpn"] != ereignis.Unbekannt {
		t.Fatalf("Zuordnung %v", seen)
	}
}
