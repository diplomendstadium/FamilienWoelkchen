package releaseverify

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/manifest"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releasekey"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/testutil"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
)

// T27: Prüfung von Herausgeber-SSHSIG und Freigabe. Der Test-Prüfer verwendet
// einen frisch erzeugten Testschlüssel als Anker, genau wie ein Testbuild.

type fixture struct {
	key      testutil.Key
	verifier *Verifier
}

func newFixture(t *testing.T) fixture {
	k := testutil.NewKey(t, "familienwoelkchen-testbuild")
	return fixture{key: k, verifier: &Verifier{anchor: k.Public, buildKind: manifest.BuildTestbuild, now: func() time.Time {
		return time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	}}}
}

func (f fixture) release(t *testing.T, r testutil.Release) (Candidate, string) {
	t.Helper()
	if r.Anchor.IsZero() {
		r.Anchor = f.key.Public
	}
	dir := t.TempDir()
	man := r.Build(t, dir)
	return Candidate{Manifest: man, Signature: f.key.Sign(t, man, releasekey.ReleaseNamespace), PayloadDir: dir}, dir
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	if err == nil {
		t.Fatalf("Freigabe wurde akzeptiert, erwartet %s", code)
	}
	if got := CodeOf(err); got != code {
		t.Fatalf("Code %q (%v), erwartet %s", got, err, code)
	}
}

func TestValidReleaseAccepted(t *testing.T) {
	f := newFixture(t)
	c, _ := f.release(t, testutil.Release{Version: "v0.1"})
	res, err := f.verifier.Verify(context.Background(), c, State{}, ModeInstall)
	if err != nil {
		t.Fatal(err)
	}
	if res.Manifest.Version.String() != "v0.1" || res.OldReleaseHint || res.ManifestSHA256 != manifest.SHA256Hex(c.Manifest) {
		t.Fatalf("unerwartetes Ergebnis %+v", res)
	}
}

func TestSignatureFailures(t *testing.T) {
	f := newFixture(t)
	c, _ := f.release(t, testutil.Release{Version: "v0.1"})
	other := testutil.NewKey(t, "familienwoelkchen-testbuild")
	sameComment := testutil.NewKey(t, "diplomendstadium")
	cases := map[string][]byte{
		"fehlende Signatur":            nil,
		"leere Signatur":               []byte{},
		"Müll":                         []byte("-----BEGIN SSH SIGNATURE-----\nAAAA\n-----END SSH SIGNATURE-----\n"),
		"fremder Schlüssel":            other.Sign(t, c.Manifest, releasekey.ReleaseNamespace),
		"Kommentar diplomendstadium":   sameComment.Sign(t, c.Manifest, releasekey.ReleaseNamespace),
		"Bootstrap-Namespace":          f.key.Sign(t, c.Manifest, releasekey.BootstrapNamespace),
		"falscher Namespace":           f.key.Sign(t, c.Manifest, "file"),
		"Signatur eines anderen Texts": f.key.Sign(t, append([]byte(" "), c.Manifest...), releasekey.ReleaseNamespace),
	}
	for name, sig := range cases {
		t.Run(name, func(t *testing.T) {
			cc := c
			cc.Signature = sig
			_, err := f.verifier.Verify(context.Background(), cc, State{}, ModeInstall)
			wantCode(t, err, CodeSignature)
		})
	}
	t.Run("manipuliertes Manifest", func(t *testing.T) {
		cc := c
		cc.Manifest = bytes.Replace(c.Manifest, []byte(`"fresh_install": true`), []byte(`"fresh_install": false`), 1)
		_, err := f.verifier.Verify(context.Background(), cc, State{}, ModeInstall)
		wantCode(t, err, CodeSignature)
	})
	t.Run("Schlüsselersatz vom Download", func(t *testing.T) {
		// Ein Angreifer legt eigene allowed_signers und eigenen Public-Key in die
		// Downloads und signiert selbst: Der Prüfer liest keine Schlüssel aus dem
		// Stagingbereich.
		cc := c
		os.WriteFile(filepath.Join(c.PayloadDir, "allowed_signers"), []byte(other.Public.AllowedSignersLine(releasekey.Principal, releasekey.ReleaseNamespace)+"\n"), 0o644)
		os.WriteFile(filepath.Join(c.PayloadDir, "release.pub"), []byte(other.Public.String()+"\n"), 0o644)
		cc.Signature = other.Sign(t, c.Manifest, releasekey.ReleaseNamespace)
		_, err := f.verifier.Verify(context.Background(), cc, State{}, ModeInstall)
		wantCode(t, err, CodeSignature)
	})
}

func TestBuildKindSeparation(t *testing.T) {
	f := newFixture(t)
	c, _ := f.release(t, testutil.Release{Version: "v0.1", BuildKind: manifest.BuildTestbuild})
	prod := &Verifier{anchor: f.key.Public, buildKind: manifest.BuildRelease, now: time.Now}
	_, err := prod.Verify(context.Background(), c, State{}, ModeInstall)
	wantCode(t, err, CodeBuildKind)

	// Produktivprüfer mit echtem Release-Anker lehnt jede Testbuild-Signatur ab.
	_, err = New().Verify(context.Background(), c, State{}, ModeInstall)
	wantCode(t, err, CodeSignature)
}

func TestPayloadManipulation(t *testing.T) {
	f := newFixture(t)
	for _, name := range []string{"SPEC.md", manifest.SBOMFuer(manifest.EigeneArch), "familienwoelkchen-install.sh", manifest.ProgramName(version.MustParse("v0.1"), manifest.EigeneArch)} {
		t.Run("verändert "+name, func(t *testing.T) {
			c, dir := f.release(t, testutil.Release{Version: "v0.1"})
			p := filepath.Join(dir, name)
			b, _ := os.ReadFile(p)
			b[len(b)/2] ^= 1
			os.WriteFile(p, b, 0o644)
			_, err := f.verifier.Verify(context.Background(), c, State{}, ModeInstall)
			wantCode(t, err, CodePayload)
		})
	}
	t.Run("fehlt", func(t *testing.T) {
		c, dir := f.release(t, testutil.Release{Version: "v0.1"})
		os.Remove(filepath.Join(dir, "LICENSE"))
		_, err := f.verifier.Verify(context.Background(), c, State{}, ModeInstall)
		wantCode(t, err, CodePayload)
	})
	t.Run("Symlink", func(t *testing.T) {
		c, dir := f.release(t, testutil.Release{Version: "v0.1"})
		p := filepath.Join(dir, "LICENSE")
		real := filepath.Join(t.TempDir(), "LICENSE")
		b, _ := os.ReadFile(p)
		os.WriteFile(real, b, 0o644)
		os.Remove(p)
		os.Symlink(real, p)
		_, err := f.verifier.Verify(context.Background(), c, State{}, ModeInstall)
		wantCode(t, err, CodePayload)
	})
}

func TestUpdateCannotIntroduceAnotherKey(t *testing.T) {
	f := newFixture(t)
	other := testutil.NewKey(t, "diplomendstadium")
	c, _ := f.release(t, testutil.Release{Version: "v0.2", ExtraKeys: []releasekey.Key{other.Public}})
	_, err := f.verifier.Verify(context.Background(), c, State{}, ModeInstall)
	wantCode(t, err, CodeTrustAnchor)

	// Programm mit ausgetauschtem Anker (signiert mit dem gültigen Schlüssel).
	c2, _ := f.release(t, testutil.Release{Version: "v0.2", Anchor: other.Public})
	_, err = f.verifier.Verify(context.Background(), c2, State{}, ModeInstall)
	wantCode(t, err, CodeTrustAnchor)
}

func TestVersionPolicy(t *testing.T) {
	f := newFixture(t)
	v := version.MustParse
	c1, _ := f.release(t, testutil.Release{Version: "v0.1"})
	c2, _ := f.release(t, testutil.Release{Version: "v0.2", UpdateFrom: "v0.1"})
	sha1, sha2 := manifest.SHA256Hex(c1.Manifest), manifest.SHA256Hex(c2.Manifest)
	installedV01 := State{InstalledVersion: v("v0.1"), InstalledManifestSHA256: sha1, HighestVersion: v("v0.1"), HighestManifestSHA256: sha1}
	highestV02 := State{InstalledVersion: v("v0.1"), InstalledManifestSHA256: sha1, HighestVersion: v("v0.2"), HighestManifestSHA256: sha2}

	if _, err := f.verifier.Verify(context.Background(), c2, installedV01, ModeUpdate); err != nil {
		t.Fatalf("Update v0.1→v0.2: %v", err)
	}
	// Rückstufung und Replay einer älteren Version.
	_, err := f.verifier.Verify(context.Background(), c1, highestV02, ModeUpdate)
	wantCode(t, err, CodeDowngrade)
	_, err = f.verifier.Verify(context.Background(), c1, highestV02, ModeInstall)
	wantCode(t, err, CodeDowngrade)
	// Identische höchste Freigabe: idempotente Fortsetzung.
	res, err := f.verifier.Verify(context.Background(), c2, highestV02, ModeUpdate)
	if err != nil || !res.SameAsHighest {
		t.Fatalf("idempotente Fortsetzung: %v %+v", err, res)
	}
	// Gleiche Version mit anderem Manifest.
	c2b, _ := f.release(t, testutil.Release{Version: "v0.2", UpdateFrom: "v0.1", Commit: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"})
	_, err = f.verifier.Verify(context.Background(), c2b, highestV02, ModeUpdate)
	wantCode(t, err, CodeSameVersion)
	// Kein Updatepfad.
	c3, _ := f.release(t, testutil.Release{Version: "v0.3"})
	_, err = f.verifier.Verify(context.Background(), c3, installedV01, ModeUpdate)
	wantCode(t, err, CodeNoPath)
	// Updatepfad erst ab einer höheren Version.
	c4, _ := f.release(t, testutil.Release{Version: "v0.4", UpdateFrom: "v0.2"})
	_, err = f.verifier.Verify(context.Background(), c4, installedV01, ModeUpdate)
	wantCode(t, err, CodeNoPath)
	// Große Versionswerte weit oberhalb 64 Bit.
	big := "v18446744073709551616.100000000000000000000"
	cb, _ := f.release(t, testutil.Release{Version: big, UpdateFrom: "v0.1"})
	if _, err := f.verifier.Verify(context.Background(), cb, highestV02, ModeUpdate); err != nil {
		t.Fatalf("große Version: %v", err)
	}
}

// Eine sehr alte, aber gültige Freigabe wird installiert; es erscheint nur ein Hinweis.
func TestOldReleaseAcceptedWithHint(t *testing.T) {
	f := newFixture(t)
	c, _ := f.release(t, testutil.Release{Version: "v0.1", PublishedAt: "2019-01-01T00:00:00Z"})
	res, err := f.verifier.Verify(context.Background(), c, State{}, ModeInstall)
	if err != nil {
		t.Fatal(err)
	}
	if !res.OldReleaseHint {
		t.Fatal("Altershinweis fehlt")
	}
}

func TestStrictManifestAfterValidSignature(t *testing.T) {
	f := newFixture(t)
	c, _ := f.release(t, testutil.Release{Version: "v0.1"})
	for name, mutate := range map[string]func([]byte) []byte{
		"doppelter Schlüssel": func(b []byte) []byte {
			return bytes.Replace(b, []byte(`"version": "v0.1",`), []byte(`"version": "v0.1", "version": "v9.9",`), 1)
		},
		"unbekanntes Feld": func(b []byte) []byte {
			return bytes.Replace(b, []byte(`"version": "v0.1",`), []byte(`"version": "v0.1", "release_key": "x",`), 1)
		},
		"fremdes Repository": func(b []byte) []byte {
			return bytes.Replace(b, []byte(releasekey.Repository), []byte("angreifer/FamilienWoelkchen"), 1)
		},
		"führende Null": func(b []byte) []byte {
			return bytes.Replace(b, []byte(`"version": "v0.1"`), []byte(`"version": "v0.01"`), 1)
		},
		"Suffix": func(b []byte) []byte {
			return bytes.Replace(b, []byte(`"version": "v0.1"`), []byte(`"version": "v0.1-rc1"`), 1)
		},
		"anderes Zielsystem": func(b []byte) []byte {
			return bytes.Replace(b, []byte(`"os_version": "13"`), []byte(`"os_version": "12"`), 1)
		},
	} {
		t.Run(name, func(t *testing.T) {
			cc := c
			cc.Manifest = mutate(c.Manifest)
			if bytes.Equal(cc.Manifest, c.Manifest) {
				t.Fatal("Mutation wirkungslos")
			}
			cc.Signature = f.key.Sign(t, cc.Manifest, releasekey.ReleaseNamespace)
			_, err := f.verifier.Verify(context.Background(), cc, State{}, ModeInstall)
			wantCode(t, err, CodeManifest)
		})
	}
	t.Run("zu groß", func(t *testing.T) {
		cc := c
		cc.Manifest = append(bytes.Repeat([]byte(" "), manifest.MaxBytes), c.Manifest...)
		_, err := f.verifier.Verify(context.Background(), cc, State{}, ModeInstall)
		wantCode(t, err, CodeInputTooLarge)
	})
}

// Vor einer Ablehnung entstehen keine dauerhaften Änderungen: Der
// Stagingbereich bleibt unverändert und es entstehen keine neuen Dateien.
func TestNoPersistentChangesOnRejection(t *testing.T) {
	f := newFixture(t)
	c, dir := f.release(t, testutil.Release{Version: "v0.1"})
	before := listing(t, dir)
	tmpBefore := listing(t, os.TempDir())
	cc := c
	cc.Signature = testutil.NewKey(t, "x").Sign(t, c.Manifest, releasekey.ReleaseNamespace)
	if _, err := f.verifier.Verify(context.Background(), cc, State{}, ModeInstall); err == nil {
		t.Fatal("hätte abgelehnt werden müssen")
	}
	if after := listing(t, dir); after != before {
		t.Fatal("Stagingbereich wurde verändert")
	}
	for _, line := range bytes.Split([]byte(listing(t, os.TempDir())), []byte("\n")) {
		if bytes.HasPrefix(line, []byte("fw-sshsig-")) && !bytes.Contains([]byte(tmpBefore), line) {
			t.Fatalf("temporäres Prüfverzeichnis blieb liegen: %s", line)
		}
	}
}

func listing(t *testing.T, dir string) string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	for _, e := range ents {
		info, _ := e.Info()
		b.WriteString(e.Name())
		if info != nil && !info.IsDir() {
			b.WriteString(info.ModTime().String())
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// Der Produktivprüfer verwendet ausschließlich den eingebauten Anker.
func TestNewUsesEmbeddedAnchor(t *testing.T) {
	v := New()
	if !v.Anchor().Equal(releasekey.Embedded()) || v.buildKind != releasekey.BuildKind() {
		t.Fatal("New verwendet nicht den eingebauten Vertrauensanker")
	}
}

// TestFremdeArchitektur: Ein korrekt signiertes Manifest einer anderen
// Architektur wird abgewiesen, das eigene angenommen (v2.2, arm64).
func TestFremdeArchitektur(t *testing.T) {
	alt := manifest.EigeneArch
	t.Cleanup(func() { manifest.EigeneArch = alt })
	f := newFixture(t)
	for _, eigen := range manifest.Archs {
		manifest.EigeneArch = eigen
		for _, arch := range manifest.Archs {
			c, _ := f.release(t, testutil.Release{Version: "v0.1", Arch: arch})
			_, err := f.verifier.Verify(context.Background(), c, State{}, ModeInstall)
			if arch == eigen && err != nil {
				t.Fatalf("%s auf %s: %v", arch, eigen, err)
			}
			if arch != eigen {
				wantCode(t, err, CodeManifest)
			}
		}
	}
}
