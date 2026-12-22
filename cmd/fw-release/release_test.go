package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/artifactscan"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/etherpad"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/luecke"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/manifest"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releasekey"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/testutil"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
)

// T27/T30 (lokaler Teil): Releasewerkzeug in einer isolierten Prüfumgebung.
// Jeder Test arbeitet auf einer Kopie des aktuellen Arbeitsbaums in einem
// temporären Git-Repository mit lokalem Bare-Remote.

type env struct {
	repo, origin, commit    string
	etherpad, etherpadARM64 string
	key                     testutil.Key
	pub                     string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	if testing.Short() {
		t.Skip("baut Programme; nicht im Kurzmodus")
	}
	src, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	e := &env{repo: filepath.Join(base, "repo"), origin: filepath.Join(base, "origin.git"), key: testutil.NewKey(t, "familienwoelkchen-testbuild")}
	e.pub = e.key.Private + ".pub"
	files, err := git(src, "ls-files", "-co", "--exclude-standard", "-z")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range strings.Split(strings.TrimRight(files, "\x00"), "\x00") {
		b, err := os.ReadFile(filepath.Join(src, f))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			t.Fatal(err)
		}
		st, _ := os.Stat(filepath.Join(src, f))
		os.MkdirAll(filepath.Dir(filepath.Join(e.repo, f)), 0o755)
		if err := os.WriteFile(filepath.Join(e.repo, f), b, st.Mode().Perm()); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(e.repo, "release-notes", "v0.1.md")); os.IsNotExist(err) {
		os.MkdirAll(filepath.Join(e.repo, "release-notes"), 0o755)
		os.WriteFile(filepath.Join(e.repo, "release-notes", "v0.1.md"), []byte("# FamilienWölkchen v0.1 (Testumgebung)\n"), 0o644)
	}
	// Die Testumgebung baut v0.1 als erste Freigabe: ohne Updatepfad.
	pol := filepath.Join(e.repo, "release", "release-policy.json")
	pb := regexp.MustCompile(`"update_from_minimum_version": "[^"]*"`).ReplaceAll(mustRead(t, pol), []byte(`"update_from_minimum_version": ""`))
	if err := os.WriteFile(pol, pb, 0o644); err != nil {
		t.Fatal(err)
	}
	e.etherpad, e.etherpadARM64 = fakeEtherpad(t, e.repo, base)
	runCmd(t, base, "git", "init", "-q", "--bare", e.origin)
	runCmd(t, e.repo, "git", "init", "-q", "-b", "main")
	runCmd(t, e.repo, "git", "add", "-A")
	runCmd(t, e.repo, "git", "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "Testcommit")
	runCmd(t, e.repo, "git", "remote", "add", "origin", e.origin)
	runCmd(t, e.repo, "git", "push", "-q", "origin", "main")
	e.commit = strings.TrimSpace(runCmd(t, e.repo, "git", "rev-parse", "HEAD"))
	t.Chdir(e.repo)
	t.Setenv("SOURCE_DATE_EPOCH", "1764475200")
	return e
}

// fakeEtherpad baut je Architektur ein kleines Bündel im echten Format mit
// dem Plugin des Arbeitsbaums und einem nativen Plattformpaket und trägt die
// SHA256-Werte in release/etherpad.json ein.
func fakeEtherpad(t *testing.T, repo, base string) (string, string) {
	t.Helper()
	var pin etherpadPin
	if err := decodeFile(filepath.Join(repo, "release", "etherpad.json"), &pin); err != nil {
		t.Fatal(err)
	}
	var pfade []string
	for _, arch := range []string{"amd64", "arm64"} {
		baum := filepath.Join(base, "ep-baum-"+arch)
		pdir := filepath.Join(repo, "etherpad", etherpad.PluginName)
		ver := filepath.Join(baum, "src", "plugin_packages", ".versions", etherpad.PluginName+"@0.1.0")
		os.MkdirAll(ver, 0o755)
		ents, _ := os.ReadDir(pdir)
		for _, d := range ents {
			if d.IsDir() {
				continue
			}
			b, _ := os.ReadFile(filepath.Join(pdir, d.Name()))
			os.WriteFile(filepath.Join(ver, d.Name()), b, 0o644)
		}
		meta := filepath.Join(baum, etherpad.MetaDir)
		os.MkdirAll(meta, 0o755)
		info, _ := json.Marshal(etherpad.Info{Etherpad: pin.Version, Commit: pin.Commit, PluginVersion: "0.1.0", PNPM: pin.PNPM, NodeMajor: pin.NodeMajor, Pakete: 2})
		os.WriteFile(filepath.Join(meta, "BUNDLE.json"), info, 0o644)
		os.WriteFile(filepath.Join(meta, "npm-pakete.json"), []byte(`[{"name":"@x/y","version":"1.0.0","lizenz":"(MIT OR Apache-2.0)"},`+
			`{"name":"rusty-store-kv-linux-`+nodeCPU[arch]+`-gnu","version":"1.3.1","lizenz":"MIT"}]`), 0o644)
		var buf bytes.Buffer
		if err := etherpad.Schreibe(&buf, baum, time.Unix(1764475200, 0)); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(base, "etherpad-"+arch+".tar.gz")
		os.WriteFile(p, buf.Bytes(), 0o644)
		pin.setzeSumme(arch, sha256Hex(buf.Bytes()))
		pfade = append(pfade, p)
	}
	b, _ := json.MarshalIndent(pin, "", "  ")
	os.WriteFile(filepath.Join(repo, "release", "etherpad.json"), b, 0o644)
	return pfade[0], pfade[1]
}

func runCmd(t *testing.T, dir string, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
	return string(out)
}

func (e *env) prepareTest(t *testing.T, out string) {
	t.Helper()
	if _, err := prepare(prepareOpts{etherpad: e.etherpad, etherpadARM64: e.etherpadARM64, version: "v0.1", commit: e.commit, pubKeyPath: e.pub, output: out, testbuild: true, remote: "origin"}); err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if err := cmdSignTest([]string{"--key", e.key.Private, "--dir", out}, io.Discard, io.Discard); err != nil {
		t.Fatalf("sign-test: %v", err)
	}
}

func (e *env) verify(out string) error {
	_, err := verifyRelease(verifyOpts{
		allowed: filepath.Join(out, "allowed_signers.release"), bootAllowed: filepath.Join(out, "allowed_signers.bootstrap"),
		dir: out, testPub: e.pub,
	}, true)
	return err
}

func copyDir(t *testing.T, from string) string {
	t.Helper()
	to := t.TempDir()
	ents, _ := os.ReadDir(from)
	for _, e := range ents {
		b, _ := os.ReadFile(filepath.Join(from, e.Name()))
		st, _ := os.Stat(filepath.Join(from, e.Name()))
		os.WriteFile(filepath.Join(to, e.Name()), b, st.Mode().Perm())
	}
	return to
}

func TestTestbuildRoundTrip(t *testing.T) {
	e := newEnv(t)
	out := filepath.Join(t.TempDir(), "out")
	e.prepareTest(t, out)
	if err := e.verify(out); err != nil {
		t.Fatalf("verify: %v", err)
	}

	t.Run("Lizenzhinweise im Programmarchiv", func(t *testing.T) {
		f, err := os.Open(filepath.Join(out, "familienwoelkchen-v0.1-linux-amd64.tar.gz"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		gz, err := gzip.NewReader(f)
		if err != nil {
			t.Fatal(err)
		}
		tr := tar.NewReader(gz)
		var notices string
		for {
			h, err := tr.Next()
			if err != nil {
				break
			}
			if strings.HasSuffix(h.Name, "/"+NoticesName) {
				b, _ := io.ReadAll(tr)
				notices = string(b)
			}
		}
		for _, want := range []string{"Go-Standardbibliothek", "github.com/pquerna/otp v1.5.0 (Apache-2.0)", "--- NOTICE ---", "Paul Querna",
			"modernc.org/sqlite v1.", "--- LICENSE-SQLITE ---", "github.com/miekg/dns", "golang.org/x/crypto"} {
			if !strings.Contains(notices, want) {
				t.Errorf("%s ohne %q", NoticesName, want)
			}
		}
	})

	t.Run("SBOM mit einkompilierten Go-Paketen", func(t *testing.T) {
		b, err := os.ReadFile(filepath.Join(out, "sbom.json"))
		if err != nil {
			t.Fatal(err)
		}
		p := luecke.GoPakete(b)
		if !p["stdlib"]["net/http"] || !p["stdlib"]["crypto/tls"] || !p["golang.org/x/net"]["golang.org/x/net/idna"] || !p["github.com/miekg/dns"]["github.com/miekg/dns"] {
			t.Fatalf("Pakete fehlen: stdlib %d, x/net %v", len(p["stdlib"]), p["golang.org/x/net"])
		}
		// Nicht genutzte Pakete eines Moduls stehen nicht darin.
		if p["golang.org/x/net"]["golang.org/x/net/html"] {
			t.Error("golang.org/x/net/html als einkompiliert gemeldet")
		}
		for m := range p {
			if strings.HasPrefix(m, modulePath) {
				t.Errorf("eigenes Modul %s in der Zuordnung", m)
			}
		}
	})

	t.Run("reproduzierbar", func(t *testing.T) {
		out2 := filepath.Join(t.TempDir(), "out2")
		if _, err := prepare(prepareOpts{etherpad: e.etherpad, etherpadARM64: e.etherpadARM64, version: "v0.1", commit: e.commit, pubKeyPath: e.pub, output: out2, testbuild: true}); err != nil {
			t.Fatal(err)
		}
		ents, _ := os.ReadDir(out2)
		if len(ents) < 12 {
			t.Fatalf("zu wenige Dateien: %d", len(ents))
		}
		for _, f := range ents {
			a, _ := os.ReadFile(filepath.Join(out, f.Name()))
			b, _ := os.ReadFile(filepath.Join(out2, f.Name()))
			if !bytes.Equal(a, b) {
				t.Errorf("%s ist nicht reproduzierbar", f.Name())
			}
		}
	})

	t.Run("Startskript prüft Nutzlast", func(t *testing.T) {
		if out := runSh(t, out, 0); !strings.Contains(out, "stimmen mit dem Startskript überein") || !strings.Contains(out, "TESTBUILD") {
			t.Fatalf("Ausgabe: %s", out)
		}
		bad := copyDir(t, out)
		p := filepath.Join(bad, "README.md")
		b, _ := os.ReadFile(p)
		b[10] ^= 1
		os.WriteFile(p, b, 0o644)
		runSh(t, bad, 8)
		missing := copyDir(t, out)
		os.Remove(filepath.Join(missing, "SPEC.md"))
		runSh(t, missing, 7) // Testbuilds laden nie aus dem Netz nach
		link := copyDir(t, out)
		os.Remove(filepath.Join(link, "LICENSE"))
		os.Symlink(filepath.Join(out, "LICENSE"), filepath.Join(link, "LICENSE"))
		runSh(t, link, 7)
		forged := copyDir(t, out)
		sp := filepath.Join(forged, manifest.BootstrapName)
		s, _ := os.ReadFile(sp)
		other := testutil.NewKey(t, "x")
		s = bytes.Replace(s, []byte("FW_TRUST_ANCHOR='"+e.key.Public.String()), []byte("FW_TRUST_ANCHOR='"+other.Public.String()), 1)
		os.WriteFile(sp, s, 0o755)
		runSh(t, forged, 6)
	})

	t.Run("Startskript wählt die Dateien nach Prozessor", func(t *testing.T) {
		if out := runShAuf(t, out, "aarch64", 0); !strings.Contains(out, "für arm64 stimmen") {
			t.Fatalf("arm64: %s", out)
		}
		if out := runShAuf(t, out, "x86_64", 0); !strings.Contains(out, "für amd64 stimmen") {
			t.Fatalf("amd64: %s", out)
		}
		// Ohne arm64-Dateien läuft amd64 weiter, arm64 bricht ab.
		ohne := copyDir(t, out)
		os.Remove(filepath.Join(ohne, "familienwoelkchen-v0.1-linux-arm64.tar.gz"))
		os.Remove(filepath.Join(ohne, "release-arm64.json"))
		runShAuf(t, ohne, "x86_64", 0)
		runShAuf(t, ohne, "aarch64", 7)
		if out := runShAuf(t, out, "riscv64", 9); !strings.Contains(out, "nicht unterstützt") {
			t.Fatalf("riscv64: %s", out)
		}
	})

	t.Run("verify lehnt Manipulationen ab", func(t *testing.T) {
		cases := map[string]func(dir string){
			"zusätzliche Datei":    func(d string) { os.WriteFile(filepath.Join(d, "evil.sh"), []byte("x"), 0o644) },
			"Signatur fehlt":       func(d string) { os.Remove(filepath.Join(d, "familienwoelkchen-install.sh.sig")) },
			"SBOM verändert":       func(d string) { os.WriteFile(filepath.Join(d, "sbom.json"), []byte("{}"), 0o644) },
			"arm64-SBOM verändert": func(d string) { os.WriteFile(filepath.Join(d, "sbom-arm64.json"), []byte("{}"), 0o644) },
			"arm64-Manifest fehlt": func(d string) { os.Remove(filepath.Join(d, "release-arm64.json")) },
			"arm64-Signatur fehlt": func(d string) { os.Remove(filepath.Join(d, "release-arm64.json.sig")) },
			"Manifeste vertauscht": func(d string) {
				a, _ := os.ReadFile(filepath.Join(d, "release.json"))
				b, _ := os.ReadFile(filepath.Join(d, "release-arm64.json"))
				os.WriteFile(filepath.Join(d, "release.json"), b, 0o644)
				os.WriteFile(filepath.Join(d, "release-arm64.json"), a, 0o644)
				a, _ = os.ReadFile(filepath.Join(d, "release.json.sig"))
				b, _ = os.ReadFile(filepath.Join(d, "release-arm64.json.sig"))
				os.WriteFile(filepath.Join(d, "release.json.sig"), b, 0o644)
				os.WriteFile(filepath.Join(d, "release-arm64.json.sig"), a, 0o644)
			},
			"Startskript neu signiert, aber verändert": func(d string) {
				p := filepath.Join(d, manifest.BootstrapName)
				b, _ := os.ReadFile(p)
				b = append(b, []byte("\n# geändert\n")...)
				os.WriteFile(p, b, 0o755)
				os.Remove(p + ".sig")
				runCmd(t, d, "ssh-keygen", "-Y", "sign", "-f", e.key.Private, "-n", releasekey.BootstrapNamespace, p)
			},
			"Signaturen vertauscht": func(d string) {
				a, _ := os.ReadFile(filepath.Join(d, "release.json.sig"))
				b, _ := os.ReadFile(filepath.Join(d, "familienwoelkchen-install.sh.sig"))
				os.WriteFile(filepath.Join(d, "release.json.sig"), b, 0o644)
				os.WriteFile(filepath.Join(d, "familienwoelkchen-install.sh.sig"), a, 0o644)
			},
			"allowed_signers mit Zusatzschlüssel": func(d string) {
				other := testutil.NewKey(t, "x")
				f, _ := os.OpenFile(filepath.Join(d, "allowed_signers.release"), os.O_APPEND|os.O_WRONLY, 0)
				f.WriteString(other.Public.AllowedSignersLine(releasekey.Principal, releasekey.ReleaseNamespace) + "\n")
				f.Close()
			},
		}
		for name, mut := range cases {
			d := copyDir(t, out)
			mut(d)
			if err := e.verify(d); err == nil {
				t.Errorf("%s: verify hätte abbrechen müssen", name)
			}
		}
		// Release-Prüfung (ohne Testschlüssel) lehnt den Testbuild ab.
		if _, err := verifyRelease(verifyOpts{allowed: filepath.Join(out, "allowed_signers.release"), bootAllowed: filepath.Join(out, "allowed_signers.bootstrap"), dir: out}, true); err == nil {
			t.Error("Testbuild als Release akzeptiert")
		}
	})

	t.Run("verify-published", func(t *testing.T) {
		runCmd(t, e.repo, "git", "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "tag", "-a", "v0.1", "-m", "v0.1", e.commit)
		runCmd(t, e.repo, "git", "push", "-q", "origin", "refs/tags/v0.1")
		var ms []*manifest.Manifest
		for _, a := range manifest.Archs {
			m, _ := manifest.Parse(mustRead(t, filepath.Join(out, manifest.ManifestFuer(a))))
			ms = append(ms, m)
		}
		served := t.TempDir()
		for _, n := range assetNames(ms) {
			b := mustRead(t, filepath.Join(out, n))
			os.WriteFile(filepath.Join(served, n), b, 0o644)
		}
		GH = fakeGH(t, served)
		opts := publishedOpts{repo: releasekey.Repository, version: "v0.1", manifest: filepath.Join(out, "release.json"),
			allowed: filepath.Join(out, "allowed_signers.release"), remote: "origin", includeDraft: true, testPub: e.pub}
		if msg, err := verifyPublished(opts); err != nil || !strings.Contains(msg, "Draft") {
			t.Fatalf("verify-published: %v %s", err, msg)
		}
		noDraft := opts
		noDraft.includeDraft = false
		if _, err := verifyPublished(noDraft); err == nil {
			t.Error("Draft ohne --include-draft akzeptiert")
		}
		os.WriteFile(filepath.Join(served, "SPEC.md"), []byte("manipuliert"), 0o644)
		if _, err := verifyPublished(opts); err == nil {
			t.Error("manipuliertes Asset akzeptiert")
		}
		os.WriteFile(filepath.Join(served, "SPEC.md"), mustRead(t, filepath.Join(out, "SPEC.md")), 0o644)
		os.WriteFile(filepath.Join(served, "id_ed25519"), []byte("privat"), 0o600)
		if _, err := verifyPublished(opts); err == nil {
			t.Error("zusätzliches Asset akzeptiert")
		}
	})
}

func mustRead(t *testing.T, p string) []byte {
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// fakeGH ersetzt das GitHub-CLI: Es liefert die Dateien aus served als Draft aus.
func fakeGH(t *testing.T, served string) string {
	p := filepath.Join(t.TempDir(), "gh")
	script := `#!/bin/sh
set -eu
case "$1 $2" in
"release view")
	names=$(ls "` + served + `" | LC_ALL=C sort | paste -sd, -)
	printf 'true\t%s\t%s\n' "$3" "$names" ;;
"release download")
	while [ $# -gt 0 ]; do [ "$1" = --dir ] && dir=$2; shift; done
	cp "` + served + `"/* "$dir"/ ;;
*) exit 9 ;;
esac
`
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// runSh führt das Startskript im Nur-Prüfen-Modus aus und erwartet rc.
func runSh(t *testing.T, dir string, rc int) string {
	t.Helper()
	return runShAuf(t, dir, "", rc)
}

// runShAuf wie runSh, aber „uname -m“ meldet maschine (leer: echter Rechner).
func runShAuf(t *testing.T, dir, maschine string, rc int) string {
	t.Helper()
	cmd := exec.Command("sh", filepath.Join(dir, manifest.BootstrapName), "--nur-pruefen")
	cmd.Env = append(os.Environ(), "TMPDIR="+t.TempDir())
	if maschine != "" {
		bin := t.TempDir()
		echt, err := exec.LookPath("uname")
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(bin, "uname"), []byte("#!/bin/sh\nif [ \"${1:-}\" = -m ]; then echo "+maschine+"; else exec "+echt+" \"$@\"; fi\n"), 0o755)
		cmd.Env = append(cmd.Env, "PATH="+bin+":"+os.Getenv("PATH"))
	}
	out, err := cmd.CombinedOutput()
	got := 0
	if ee, ok := err.(*exec.ExitError); ok {
		got = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	if got != rc {
		t.Fatalf("Startskript in %s: Exitcode %d, erwartet %d\n%s", dir, got, rc, out)
	}
	return string(out)
}

func TestPrepareRefusals(t *testing.T) {
	e := newEnv(t)
	relPub := filepath.Join(t.TempDir(), "release.pub")
	os.WriteFile(relPub, []byte(releasekey.ReleasePublicKey+" diplomendstadium\n"), 0o644)
	out := func() string { return filepath.Join(t.TempDir(), "out") }
	base := prepareOpts{etherpad: e.etherpad, etherpadARM64: e.etherpadARM64, version: "v0.1", commit: e.commit, pubKeyPath: relPub, gitIdentity: "release@example.invalid", remote: "origin"}

	cases := map[string]func(o *prepareOpts){
		"Release mit Testschlüssel":       func(o *prepareOpts) { o.pubKeyPath = e.pub },
		"Testbuild mit Release-Schlüssel": func(o *prepareOpts) { o.testbuild = true },
		"privater Schlüssel statt .pub":   func(o *prepareOpts) { o.pubKeyPath = e.key.Private },
		"Commit ist nicht HEAD":           func(o *prepareOpts) { o.commit = strings.Repeat("0", 40) },
		"kurzer Commit":                   func(o *prepareOpts) { o.commit = e.commit[:12] },
		"Version mit drei Komponenten":    func(o *prepareOpts) { o.version = "v0.1.0" },
		"Version mit führender Null":      func(o *prepareOpts) { o.version = "v0.01" },
		"Testpfad im Release":             func(o *prepareOpts) { o.testUpdateFrom = "v0.0" },
		"Identität mit Leerzeichen":       func(o *prepareOpts) { o.gitIdentity = "a b@example.invalid" },
		"Remote nicht erreichbar":         func(o *prepareOpts) { o.remote = "/nicht/vorhanden.git" },
	}
	for name, mut := range cases {
		o := base
		o.output = out()
		mut(&o)
		if _, err := prepare(o); err == nil {
			t.Errorf("%s: prepare hätte abbrechen müssen", name)
		}
	}

	// Nicht leeres Ausgabeverzeichnis.
	o := base
	o.output = out()
	os.MkdirAll(o.output, 0o755)
	os.WriteFile(filepath.Join(o.output, "release.json"), []byte("alt"), 0o644)
	if _, err := prepare(o); err == nil {
		t.Error("vorhandenes Artefakt überschrieben")
	}
	if b, _ := os.ReadFile(filepath.Join(o.output, "release.json")); string(b) != "alt" {
		t.Error("vorhandene Datei verändert")
	}

	// Releasebuild mit Release-Public-Key (ohne Signatur) gelingt und enthält
	// ausschließlich den Release-Schlüssel und keine Testbuild-Markierung.
	o = base
	o.output = out()
	if _, err := prepare(o); err != nil {
		t.Fatalf("Release-prepare: %v", err)
	}
	f, _ := os.Open(filepath.Join(o.output, "familienwoelkchen-v0.1-linux-amd64.tar.gz"))
	rep, err := artifactscan.ScanArchive(f)
	f.Close()
	if err != nil || rep.TestbuildMark || len(rep.Keys) != 1 || !releasekey.IsRelease(rep.Keys[0]) {
		t.Fatalf("Releaseartefakt: %v %+v", err, rep)
	}
	if as := string(mustRead(t, filepath.Join(o.output, "allowed_signers.release"))); as != releasekey.ReleaseAllowedSignersLine()+"\n" {
		t.Fatalf("allowed_signers.release: %q", as)
	}
	if as := string(mustRead(t, filepath.Join(o.output, "allowed_signers.git"))); !strings.HasPrefix(as, `release@example.invalid namespaces="git" `+releasekey.ReleasePublicKey) {
		t.Fatalf("allowed_signers.git: %q", as)
	}
	// Ohne Signatur des Herausgebers ist die Freigabe ungültig.
	if _, err := verifyRelease(verifyOpts{allowed: filepath.Join(o.output, "allowed_signers.release"), bootAllowed: filepath.Join(o.output, "allowed_signers.bootstrap"), dir: o.output}, true); err == nil {
		t.Error("unsignierte Releasefreigabe akzeptiert")
	}
	// Der Releasebuild weist sich nicht als Testbuild aus (das Programm der
	// Architektur des Testrechners, damit es hier läuft).
	pdir := t.TempDir()
	runCmd(t, pdir, "tar", "-xzf", filepath.Join(o.output, "familienwoelkchen-v0.1-linux-"+runtime.GOARCH+".tar.gz"))
	ver := runCmd(t, pdir, filepath.Join(pdir, "familienwoelkchen-v0.1", "bin", "familienwoelkchen"), "version")
	if strings.Contains(ver, "TESTBUILD") || !strings.Contains(ver, releasekey.ReleaseFingerprint) || !strings.Contains(ver, "Build-Art: release") {
		t.Fatalf("Versionsausgabe: %s", ver)
	}

	// Bereits vergebener Tag (lokal bzw. auf dem Remote).
	runCmd(t, e.repo, "git", "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "tag", "-a", "v0.1", "-m", "v0.1")
	o = base
	o.output = out()
	if _, err := prepare(o); err == nil {
		t.Error("lokal vorhandener Tag nicht erkannt")
	}
	runCmd(t, e.repo, "git", "push", "-q", "origin", "refs/tags/v0.1")
	runCmd(t, e.repo, "git", "tag", "-d", "v0.1")
	if _, err := prepare(o); err == nil {
		t.Error("Tag auf dem Remote nicht erkannt")
	}
	// Frühere Freigaben kommen auch vom Remote; ohne Updatepfad bricht
	// prepare für die nächste Version ab (v1.1-Fehler).
	if vs, err := fruehereFreigaben(e.repo, "origin", version.MustParse("v0.2")); err != nil || len(vs) != 1 || vs[0].String() != "v0.1" {
		t.Fatalf("frühere Freigaben: %v %v", vs, err)
	}
	if err := pruefeUpdatepfad([]version.Version{version.MustParse("v0.1")}, ""); err == nil {
		t.Error("fehlender Updatepfad nicht erkannt")
	}

	// Uncommittete Änderung.
	os.WriteFile(filepath.Join(e.repo, "neu.txt"), []byte("x"), 0o644)
	o = base
	o.version = "v0.2"
	o.output = out()
	if _, err := prepare(o); err == nil {
		t.Error("unsauberes Repository nicht erkannt")
	}
}

// Der Testbuild-Binärcode trägt Markierung und Testschlüssel; der Releasebuild
// (dieser Testlauf) kennt keine Markierung.
func TestAssetListIsExact(t *testing.T) {
	m := &manifest.Manifest{Target: manifest.Target{Arch: "amd64"}, Payload: []manifest.File{{Name: "b"}, {Name: "a"}}}
	m2 := &manifest.Manifest{Target: manifest.Target{Arch: "arm64"}, Payload: []manifest.File{{Name: "c"}, {Name: "a"}}}
	got := assetNames([]*manifest.Manifest{m, m2})
	want := []string{"a", "b", "c", "familienwoelkchen-install.sh.sig", "release.json", "release.json.sig", "release-arm64.json", "release-arm64.json.sig"}
	sort.Strings(want)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("%v", got)
	}
}

func TestPrepareEtherpadAbgelehnt(t *testing.T) {
	e := newEnv(t)
	// Verändertes Bündel: SHA256 passt nicht zum Pin des Commits.
	b, _ := os.ReadFile(e.etherpad)
	falsch := filepath.Join(t.TempDir(), "falsch.tar.gz")
	os.WriteFile(falsch, append(b, 0), 0o644)
	o := prepareOpts{etherpad: falsch, etherpadARM64: e.etherpadARM64, version: "v0.1", commit: e.commit, pubKeyPath: e.pub, output: filepath.Join(t.TempDir(), "a"), testbuild: true}
	if _, err := prepare(o); err == nil || !strings.Contains(err.Error(), "SHA256") {
		t.Fatalf("verändertes Bündel: %v", err)
	}
	// Plugin im Commit geändert, Bündel und Pin alt: Abweichung erkannt.
	p := filepath.Join(e.repo, "etherpad", etherpad.PluginName, "regeln.js")
	f, _ := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString("\n// geändert\n")
	f.Close()
	runCmd(t, e.repo, "git", "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qam", "Plugin geändert")
	o.commit = strings.TrimSpace(runCmd(t, e.repo, "git", "rev-parse", "HEAD"))
	o.etherpad = e.etherpad
	o.output = filepath.Join(t.TempDir(), "b")
	if _, err := prepare(o); err == nil || !strings.Contains(err.Error(), "Plugin") {
		t.Fatalf("veraltetes Plugin: %v", err)
	}
}
