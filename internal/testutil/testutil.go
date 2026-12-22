// Package testutil erzeugt Testschlüssel und synthetische Freigaben
// ausschließlich für die Testsuite (SPEC.md Abschnitt 5.7). Es wird nur aus
// _test.go-Dateien importiert und gelangt nie in ausgelieferte Programme.
package testutil

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/artifactscan"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/componentframe"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/manifest"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releasekey"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
)

// Key ist ein frisch erzeugter Ed25519-Testschlüssel.
type Key struct {
	Private string
	Public  releasekey.Key
}

// NewKey erzeugt einen Testschlüssel mit Kommentar comment.
func NewKey(t testing.TB, comment string) Key {
	t.Helper()
	p := filepath.Join(t.TempDir(), "key")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", comment, "-f", p).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v %s", err, out)
	}
	pub, err := os.ReadFile(p + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	k, err := releasekey.ParseAuthorizedKey(string(pub))
	if err != nil {
		t.Fatal(err)
	}
	return Key{Private: p, Public: k}
}

// Sign erzeugt eine SSHSIG-Signatur über data im Namespace ns.
func (k Key) Sign(t testing.TB, data []byte, ns string) []byte {
	t.Helper()
	dir := t.TempDir()
	f := filepath.Join(dir, "msg")
	if err := os.WriteFile(f, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("ssh-keygen", "-Y", "sign", "-f", k.Private, "-n", ns, f).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen -Y sign: %v %s", err, out)
	}
	sig, err := os.ReadFile(f + ".sig")
	if err != nil {
		t.Fatal(err)
	}
	return sig
}

// Frame liefert einen gültigen Komponentenrahmen.
func Frame() componentframe.Frame {
	return componentframe.Frame{
		Schema: componentframe.Schema,
		Debian: componentframe.Debian{
			Suites:                 []string{"trixie", "trixie-updates", "trixie-security"},
			ArchiveKeyFingerprints: []string{"2222222222222222222222222222222222222222"},
		},
		APTSources: []componentframe.APTSource{},
		Downloads: []componentframe.Download{{
			ID: "nextcloud-server", Kind: "nextcloud-server", BaseURI: "https://example.invalid/server/releases/",
			SigningKeyFingerprints: []string{"1111111111111111111111111111111111111111"},
		}},
		Components: []componentframe.Component{{Name: "nextcloud", Source: "nextcloud-server", AllowedMajorVersions: []string{"32"}, MinimumVersion: "32.0.0"}},
	}
}

// Release beschreibt eine synthetische Freigabe.
type Release struct {
	Version     string
	BuildKind   string
	Anchor      releasekey.Key
	ExtraKeys   []releasekey.Key // zusätzlich ins Programm eingebettete Schlüssel
	PublishedAt string
	UpdateFrom  string
	Commit      string
	Arch        string // Standard: die eigene Architektur (manifest.EigeneArch)
}

// Build schreibt die Nutzlast nach dir und liefert die Manifestbytes.
func (r Release) Build(t testing.TB, dir string) []byte {
	t.Helper()
	if r.Commit == "" {
		r.Commit = strings.Repeat("a", 40)
	}
	if r.PublishedAt == "" {
		r.PublishedAt = "2026-11-30T04:00:00Z"
	}
	if r.BuildKind == "" {
		r.BuildKind = manifest.BuildTestbuild
	}
	if r.Arch == "" {
		r.Arch = manifest.EigeneArch
	}
	v := version.MustParse(r.Version)
	// Programm: Text mit eingebettetem Schlüssel und ggf. Testbuild-Markierung.
	prog := "fake-binary " + r.Anchor.String() + "\n"
	for _, k := range r.ExtraKeys {
		prog += k.String() + "\n"
	}
	if r.BuildKind == manifest.BuildTestbuild {
		prog += strings.Join([]string{"FAMILIENWOELKCHEN", "TESTBUILD", "MARKER"}, "-") + "\n"
	}
	bi, _ := json.Marshal(artifactscan.BuildInfo{Product: "familienwoelkchen", Version: r.Version, SourceCommit: r.Commit,
		BuildKind: r.BuildKind, TrustAnchor: r.Anchor.String(), Fingerprint: r.Anchor.Fingerprint(), GoVersion: "go1.24.4"})
	root := "familienwoelkchen-" + r.Version
	files := map[string][]byte{
		manifest.ProgramName(v, r.Arch): TarGz(t, map[string][]byte{root + "/bin/familienwoelkchen": []byte(prog), root + "/BUILDINFO.json": bi}),
		manifest.SourceName(v):          TarGz(t, map[string][]byte{root + "-source/README.md": []byte("quelle")}),
		manifest.SBOMFuer(r.Arch):       []byte(`{"bomFormat":"CycloneDX"}`),
		manifest.BootstrapName:          []byte("#!/bin/sh\nFW_TRUST_ANCHOR='" + r.Anchor.String() + "'\n"),
	}
	for _, d := range manifest.RequiredDocuments {
		files[d] = []byte("# " + d + "\n")
	}
	var payload []manifest.File
	roles := map[string]string{manifest.ProgramName(v, r.Arch): manifest.RoleProgram, manifest.SourceName(v): manifest.RoleSource,
		manifest.SBOMFuer(r.Arch): manifest.RoleSBOM, manifest.BootstrapName: manifest.RoleBootstrap}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
		role := roles[name]
		if role == "" {
			role = manifest.RoleDocument
		}
		s := sha256.Sum256(b)
		payload = append(payload, manifest.File{Name: name, Role: role, SHA256: hex.EncodeToString(s[:]), Size: json.Number(strconv.Itoa(len(b)))})
	}
	m := &manifest.Manifest{
		Schema: manifest.Schema, Repository: releasekey.Repository, Version: v, SourceCommit: r.Commit,
		BuildKind: r.BuildKind, PublishedAt: r.PublishedAt,
		Target:         manifest.Target{OS: "debian", OSVersion: "13", Arch: r.Arch},
		Paths:          manifest.Paths{FreshInstall: true, UpdateFromMinimumVersion: r.UpdateFrom, RestoreFromMinimumVersion: "v0.1"},
		Payload:        payload,
		ComponentFrame: Frame(),
		Maintenance:    manifest.Maintenance{RequiredFreeBytes: "1073741824", CheckpointRequired: true, Migrations: []manifest.Migration{}},
	}
	b, err := manifest.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TarGz baut ein kleines tar.gz mit regulären Dateien.
func TarGz(t testing.TB, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, b := range files {
		mode := int64(0o644)
		if strings.Contains(name, "/bin/") {
			mode = 0o755
		}
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: int64(len(b)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		tw.Write(b)
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}
