package broker

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
)

func TestOnionOperationen(t *testing.T) {
	dir := t.TempDir()
	altS, altT, altC := OnionSchluesselDir, OnionTorrc, OnionSystemctl
	t.Cleanup(func() { OnionSchluesselDir, OnionTorrc, OnionSystemctl = altS, altT, altC })
	OnionSchluesselDir, OnionTorrc = filepath.Join(dir, "schluessel"), filepath.Join(dir, "torrc")
	os.Mkdir(OnionSchluesselDir, 0o750)
	var befehle []string
	OnionSystemctl = func(ctx context.Context, args ...string) error {
		befehle = append(befehle, strings.Join(args, " "))
		return nil
	}
	// Nur die Ablage und root; strenges Argumentschema.
	for _, c := range []struct {
		caller, op string
		args       any
		code       string
	}{
		{"fw-admin", "onion.anlegen", map[string]string{"id": "0123456789abcdef"}, CodeForbidden},
		{"fw-tordateien", "onion.liste", nil, CodeForbidden},
		{"fw-torablage", "onion.anlegen", map[string]string{"id": "../../etc"}, CodeBadRequest},
		{"fw-torablage", "onion.anlegen", map[string]any{"id": "0123456789abcdef", "pfad": "/x"}, CodeBadRequest},
	} {
		if r := call(t, c.caller, c.op, c.args); r.Code != c.code {
			t.Errorf("%s %s: %s", c.caller, c.op, r.Code)
		}
	}
	r := call(t, "fw-torablage", "onion.anlegen", map[string]string{"id": "0123456789abcdef"})
	if !r.OK {
		t.Fatal(r)
	}
	var d struct{ Adresse string }
	b, _ := json.Marshal(r.Daten)
	json.Unmarshal(b, &d)
	if !tordateien.GueltigeOnion(d.Adresse) {
		t.Fatal(d)
	}
	// Wiederholung liefert dieselbe Adresse; die torrc nennt den Dienst.
	r2 := call(t, "fw-torablage", "onion.anlegen", map[string]string{"id": "0123456789abcdef"})
	b2, _ := json.Marshal(r2.Daten)
	if string(b2) != string(b) {
		t.Fatal(string(b2), string(b))
	}
	txt, _ := os.ReadFile(OnionTorrc)
	if !strings.Contains(string(txt), "/0123456789abcdef\n") {
		t.Fatal(string(txt))
	}
	// Abgleich der Tor-Instanz: Schlüsselverzeichnis mit derselben Adresse.
	dienste := filepath.Join(dir, "dienste")
	if err := tordateien.OnionAbgleich(dienste, OnionSchluesselDir); err != nil {
		t.Fatal(err)
	}
	host, _ := os.ReadFile(filepath.Join(dienste, "0123456789abcdef", "hostname"))
	if string(host) != d.Adresse+".onion\n" {
		t.Fatal(string(host))
	}
	if r := call(t, "fw-torablage", "onion.liste", nil); !strings.Contains(jsonText(r.Daten), "0123456789abcdef") {
		t.Fatal(r)
	}
	if r := call(t, "fw-torablage", "onion.entfernen", map[string]string{"id": "0123456789abcdef"}); !r.OK {
		t.Fatal(r)
	}
	tordateien.OnionAbgleich(dienste, OnionSchluesselDir)
	if ents, _ := os.ReadDir(dienste); len(ents) != 0 {
		t.Fatal(ents)
	}
	if r := call(t, "fw-torablage", "onion.liste", nil); jsonText(r.Daten) != `{"ids":[]}` {
		t.Fatal(jsonText(r.Daten))
	}
	// Die Wiederholung ändert nichts an Tor.
	want := []string{"enable --now " + tordateien.OnionUnit, "reload " + tordateien.OnionUnit, "disable --now " + tordateien.OnionUnit}
	if strings.Join(befehle, "|") != strings.Join(want, "|") {
		t.Fatal(befehle)
	}
	// Höchstens MaxAktiv Dienste.
	for i := range tordateien.MaxAktiv {
		id := strings.Repeat("a", 14) + string("0123456789abcdef"[i/16]) + string("0123456789abcdef"[i%16])
		if r := call(t, "fw-torablage", "onion.anlegen", map[string]string{"id": id}); !r.OK {
			t.Fatal(i, r)
		}
	}
	if r := call(t, "fw-torablage", "onion.anlegen", map[string]string{"id": "bbbbbbbbbbbbbbbb"}); r.OK {
		t.Fatal("21. Dienst")
	}
}

func jsonText(v any) string { b, _ := json.Marshal(v); return string(b) }
