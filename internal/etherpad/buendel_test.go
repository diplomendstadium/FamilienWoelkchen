package etherpad

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func baum(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(d, "node_modules/.pnpm/a@1/node_modules/a"), 0o700))
	must(os.WriteFile(filepath.Join(d, "node_modules/.pnpm/a@1/node_modules/a/index.js"), []byte("x"), 0o600))
	must(os.WriteFile(filepath.Join(d, "run.sh"), []byte("#!/bin/sh\n"), 0o700))
	must(os.Symlink(".pnpm/a@1/node_modules/a", filepath.Join(d, "node_modules/a")))
	// harter Link wird zur Datei
	must(os.Link(filepath.Join(d, "run.sh"), filepath.Join(d, "kopie.sh")))
	return d
}

func TestSchreibeReproduzierbarUndEntpacke(t *testing.T) {
	d := baum(t)
	mt := time.Unix(1795373251, 0)
	var a, b bytes.Buffer
	if err := Schreibe(&a, d, mt); err != nil {
		t.Fatal(err)
	}
	if err := Schreibe(&b, d, mt); err != nil {
		t.Fatal(err)
	}
	if sha256.Sum256(a.Bytes()) != sha256.Sum256(b.Bytes()) {
		t.Fatal("nicht reproduzierbar")
	}
	arch := filepath.Join(t.TempDir(), "b.tar.gz")
	os.WriteFile(arch, a.Bytes(), 0o600)
	ziel := filepath.Join(t.TempDir(), "ep")
	if err := Entpacke(arch, ziel); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(ziel, "node_modules/a/index.js")); err != nil || string(b) != "x" {
		t.Fatal("Symlink nicht aufgelöst", err)
	}
	st, _ := os.Stat(filepath.Join(ziel, "run.sh"))
	if st.Mode().Perm() != 0o755 {
		t.Fatal(st.Mode())
	}
	st, _ = os.Stat(filepath.Join(ziel, "node_modules/.pnpm/a@1/node_modules/a/index.js"))
	if st.Mode().Perm() != 0o644 {
		t.Fatal(st.Mode())
	}
	if err := Entpacke(arch, ziel); err == nil {
		t.Fatal("bestehendes Ziel überschrieben")
	}
}

type eintrag struct {
	name, link string
	typ        byte
	mode       int64
}

func archiv(t *testing.T, es []eintrag) string {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range es {
		h := &tar.Header{Name: e.name, Typeflag: e.typ, Mode: e.mode, Linkname: e.link}
		if e.typ == tar.TypeReg {
			h.Size = 1
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if e.typ == tar.TypeReg {
			tw.Write([]byte("x"))
		}
	}
	tw.Close()
	gz.Close()
	p := filepath.Join(t.TempDir(), "a.tar.gz")
	os.WriteFile(p, buf.Bytes(), 0o600)
	return p
}

func TestEntpackeLehntAb(t *testing.T) {
	dir := byte(tar.TypeDir)
	reg := byte(tar.TypeReg)
	sym := byte(tar.TypeSymlink)
	faelle := map[string][]eintrag{
		"traversal":      {{name: "etherpad/../x", typ: reg, mode: 0o644}},
		"fremde Wurzel":  {{name: "anders/x", typ: reg, mode: 0o644}},
		"absoluter Link": {{name: "etherpad/l", link: "/etc", typ: sym}},
		"Link hinaus":    {{name: "etherpad/a/l", link: "../../x", typ: sym}},
		"setuid":         {{name: "etherpad/x", typ: reg, mode: 0o4755}},
		"Gerät":          {{name: "etherpad/x", typ: tar.TypeChar}},
		"doppelt":        {{name: "etherpad/x", typ: reg, mode: 0o644}, {name: "etherpad/x", typ: reg, mode: 0o644}},
		// Link unter einem Link: a/c -> . macht a/c/d -> ../.. zum Ausbruch.
		"Link unter Link": {{name: "etherpad/a", typ: dir, mode: 0o755}, {name: "etherpad/a/c", link: ".", typ: sym}, {name: "etherpad/a/c/d", link: "../..", typ: sym}},
	}
	for name, es := range faelle {
		ziel := filepath.Join(t.TempDir(), "ep")
		err := Entpacke(archiv(t, es), ziel)
		if err == nil {
			t.Errorf("%s: angenommen", name)
			continue
		}
		if _, e := os.Stat(ziel); e == nil {
			t.Errorf("%s: Ziel trotz Fehler angelegt", name)
		}
		_ = errors.Is(err, ErrUnsicher)
	}
}

func TestNameAusEingabe(t *testing.T) {
	for in, want := range map[string]string{
		"Einkauf": "einkauf", "https://pad.familie.test/p/Urlaub-2027?x=1": "urlaub-2027",
		"pad.familie.test/p/a_b/timeslider": "a_b", " x ": "x",
	} {
		if got, err := NameAusEingabe(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "-a", "a/b", "../x", "https://pad.x/p/a%2Fb", "ä", strings.Repeat("a", 51)} {
		if _, err := NameAusEingabe(bad); err == nil {
			t.Errorf("%q angenommen", bad)
		}
	}
}

func TestSettingsJSON(t *testing.T) {
	if _, err := SettingsJSON("kurz"); err == nil {
		t.Fatal("kurzer Schlüssel angenommen")
	}
	k, _ := NeuerSchluessel()
	b, err := SettingsJSON(k)
	if err != nil {
		t.Fatal(err)
	}
	var s map[string]any
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	if s["port"] != Socket || s["updates"].(map[string]any)["tier"] != "off" || s["privacy"].(map[string]any)["updateCheck"] != false ||
		s["disableIPlogging"] != true || s["defaultPadText"] != Starttext || s["dbType"] != "sqlite" {
		t.Fatalf("%v", s)
	}
}

// Die Version kommt aus dem gepackten Bündel; ein abgeschnittenes Archiv oder
// eines ohne Version wird abgelehnt (Audit v2.3, N-14 und M-5).
func TestBuendelVersion(t *testing.T) {
	d := baum(t)
	packe := func() string {
		var b bytes.Buffer
		if err := Schreibe(&b, d, time.Unix(1795373251, 0)); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(t.TempDir(), "b.tar.gz")
		if err := os.WriteFile(p, b.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if v, err := BuendelVersion(packe()); err == nil {
		t.Errorf("Bündel ohne BUNDLE.json: %q", v)
	}
	os.MkdirAll(filepath.Join(d, MetaDir), 0o700)
	os.WriteFile(filepath.Join(d, MetaDir, "BUNDLE.json"), []byte(`{"etherpad":"3.3.30"}`), 0o600)
	p := packe()
	v, err := BuendelVersion(p)
	if err != nil || v != "3.3.30" || hauptversion(v) != 3 {
		t.Fatalf("%q %v", v, err)
	}
	b, _ := os.ReadFile(p)
	for name, inhalt := range map[string][]byte{"abgeschnitten": b[:len(b)-6], "mit Anhang": append(append([]byte{}, b...), "xx"...)} {
		os.WriteFile(p, inhalt, 0o600)
		if _, err := BuendelVersion(p); err == nil {
			t.Errorf("Bündel %s angenommen", name)
		}
	}
	if _, err := BuendelVersion(p + ".fehlt"); err == nil {
		t.Error("fehlendes Bündel angenommen")
	}
}
