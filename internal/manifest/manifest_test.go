package manifest_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	. "github.com/diplomendstadium/FamilienWoelkchen/internal/manifest"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/testutil"
)

func build(t *testing.T) ([]byte, string) {
	k := testutil.NewKey(t, "t")
	dir := t.TempDir()
	return testutil.Release{Version: "v0.1", Anchor: k.Public}.Build(t, dir), dir
}

func TestParseAndPayload(t *testing.T) {
	b, dir := build(t)
	m, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.VerifyPayload(dir); err != nil {
		t.Fatal(err)
	}
	// Kanonische Bytes sind stabil.
	again, err := Marshal(m)
	if err != nil || !bytes.Equal(again, b) {
		t.Fatalf("Marshal nicht stabil: %v", err)
	}
}

func TestParseRejects(t *testing.T) {
	b, _ := build(t)
	for name, r := range map[string][2]string{
		"Traversal":          {`"name": "SPEC.md"`, `"name": "../SPEC.md"`},
		"Unterverzeichnis":   {`"name": "SPEC.md"`, `"name": "doc/SPEC.md"`},
		"Rolle unbekannt":    {`"role": "sbom"`, `"role": "script"`},
		"Hash Großbuchstabe": {`"sha256": "`, `"sha256": "A`},
		"Größe negativ":      {`"size": `, `"size": -`},
		"Größe Gleitkomma":   {`"required_free_bytes": 1073741824`, `"required_free_bytes": 1.5`},
		"kurzer Commit":      {`"source_commit": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"`, `"source_commit": "aaaaaaa"`},
		"Build-Art":          {`"build_kind": "testbuild"`, `"build_kind": "debug"`},
		"Zeit ohne Z":        {`"published_at": "2026-11-30T04:00:00Z"`, `"published_at": "2026-11-30T04:00:00+01:00"`},
		"Schema":             {`"schema": "familienwoelkchen-release/1"`, `"schema": "familienwoelkchen-release/2"`},
		"Debian forky":       {`"trixie-security"`, `"forky"`},
		"Pfad über Version":  {`"restore_from_minimum_version": "v0.1"`, `"restore_from_minimum_version": "v0.2"`},
	} {
		mod := bytes.Replace(b, []byte(r[0]), []byte(r[1]), 1)
		if bytes.Equal(mod, b) {
			t.Fatalf("%s: Mutation wirkungslos", name)
		}
		if _, err := Parse(mod); err == nil {
			t.Errorf("%s: hätte abgelehnt werden müssen", name)
		}
	}
}

func TestVerifyFileRejectsNonRegular(t *testing.T) {
	dir := t.TempDir()
	if err := VerifyFile(dir, 0, ""); err == nil {
		t.Fatal("Verzeichnis akzeptiert")
	}
	p := filepath.Join(dir, "fifo")
	if err := mkfifo(p); err == nil {
		if err := VerifyFile(p, 1, ""); err == nil {
			t.Fatal("FIFO akzeptiert")
		}
	}
	os.WriteFile(filepath.Join(dir, "x"), []byte("x"), 0o644)
	if err := VerifyFile(filepath.Join(dir, "x"), 1, "2d711642b726b04401627ca9fbac32f5c8530fb1903cc4db02258717921a4881"); err != nil {
		t.Fatalf("gültige Datei abgelehnt: %v", err)
	}
}
