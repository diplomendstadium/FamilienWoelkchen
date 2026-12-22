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

// TestArchitekturen: Jede Architektur hat eigene Namen für Manifest, SBOM,
// Programm und Etherpad; amd64 behält die Namen vor v2.2. Ein arm64-Manifest
// mit amd64-Namen und eine unbekannte Architektur werden abgelehnt.
func TestArchitekturen(t *testing.T) {
	if ManifestFuer(ArchAMD64) != "release.json" || SignaturFuer(ArchAMD64) != "release.json.sig" || SBOMFuer(ArchAMD64) != "sbom.json" {
		t.Fatal("amd64-Namen geändert")
	}
	if ManifestFuer(ArchARM64) != "release-arm64.json" || SignaturFuer(ArchARM64) != "release-arm64.json.sig" || SBOMFuer(ArchARM64) != "sbom-arm64.json" {
		t.Fatal("arm64-Namen")
	}
	for m, want := range map[string]string{"x86_64": "amd64", "aarch64": "arm64", "armv7l": "", "riscv64": ""} {
		if ArchVonUname(m) != want {
			t.Fatal(m)
		}
	}
	for _, n := range []string{"release.json", "release-arm64.json.sig", "familienwoelkchen-install.sh.sig"} {
		if !IstManifestDatei(n) {
			t.Fatal(n)
		}
	}
	k := testutil.NewKey(t, "t")
	dir := t.TempDir()
	b := testutil.Release{Version: "v0.1", Anchor: k.Public, Arch: ArchARM64}.Build(t, dir)
	m, err := Parse(b)
	if err != nil || m.Target.Arch != ArchARM64 {
		t.Fatal(err)
	}
	if err := m.VerifyPayload(dir); err != nil {
		t.Fatal(err)
	}
	for name, r := range map[string][2]string{
		"amd64-Programm im arm64-Manifest": {`-linux-arm64.tar.gz"`, `-linux-amd64.tar.gz"`},
		"amd64-SBOM im arm64-Manifest":     {`"sbom-arm64.json"`, `"sbom.json"`},
		"Architektur unbekannt":            {`"arch": "arm64"`, `"arch": "riscv64"`},
	} {
		if !bytes.Contains(b, []byte(r[0])) {
			t.Fatalf("%s: %q nicht im Manifest", name, r[0])
		}
		if _, err := Parse(bytes.Replace(b, []byte(r[0]), []byte(r[1]), 1)); err == nil {
			t.Errorf("%s angenommen", name)
		}
	}
}
