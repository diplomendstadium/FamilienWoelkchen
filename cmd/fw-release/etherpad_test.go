package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOverridePaket(t *testing.T) {
	for z, want := range map[string]string{
		"  qs@>=6.7.0 <6.17.1: '^6.17.1'":      "qs",
		"  '@babel/core@<7.29.6': '>=7.29.6'":  "@babel/core",
		"  flatted: '>=3.4.2'":                 "flatted",
		"  socket.io-parser@4: '^4.2.7'":       "socket.io-parser",
		"  '@azure/msal-node': '7.1.0'":        "@azure/msal-node",
		"  tar@<8.1.2: '^8.1.2'":               "tar",
		"  basic-ftp@<5.3.1: '>=5.3.1 <6.0.0'": "basic-ftp",
	} {
		if p, ok := overridePaket(z); !ok || p != want {
			t.Errorf("%q: %q %v, erwartet %q", z, p, ok, want)
		}
	}
	for _, z := range []string{"qs: '1'", "  qs: 1", "  'qs@1: '2'", "    qs: '1'", "  qs@1: '2' # x", "  QS: '1'"} {
		if _, ok := overridePaket(z); ok {
			t.Errorf("%q fälschlich als Override erkannt", z)
		}
	}
}

const workspaceBeispiel = `packages:
  - src
# Kommentar
overrides:
  '@babel/core@<7.29.6': '>=7.29.6'
  qs@>=6.7.0 <6.15.2: '>=6.15.2'
  # Etherpad-Kommentar
  ws@>=8.0.0 <8.21.0: '>=8.21.0'
minimumReleaseAgeExclude:
  - 'ueberdb2@6.1.19'
`

func TestOverridesEinsetzen(t *testing.T) {
	eigene := "# Kopf\n\n  qs@>=6.7.0 <6.17.1: '^6.17.1'\n  tar@<8.1.2: '^8.1.2'\n"
	got, err := overridesEinsetzen([]byte(workspaceBeispiel), []byte(eigene))
	if err != nil {
		t.Fatal(err)
	}
	want := `packages:
  - src
# Kommentar
overrides:
  # FamilienWoelkchen: etherpad/abhaengigkeiten/overrides.yaml
  qs@>=6.7.0 <6.17.1: '^6.17.1'
  tar@<8.1.2: '^8.1.2'
  '@babel/core@<7.29.6': '>=7.29.6'
  # Etherpad-Kommentar
  ws@>=8.0.0 <8.21.0: '>=8.21.0'
minimumReleaseAgeExclude:
  - 'ueberdb2@6.1.19'
`
	if string(got) != want {
		t.Fatalf("Ergebnis:\n%s\nerwartet:\n%s", got, want)
	}

	for name, fall := range map[string]struct{ ws, eigene, fehler string }{
		"leer":            {workspaceBeispiel, "# nur Kommentar\n", "keine Overrides"},
		"doppelt":         {workspaceBeispiel, "  qs@1: '1'\n  qs@2: '2'\n", "mehrfach festgelegt"},
		"falsches Format": {workspaceBeispiel, "qs: '1'\n", "Zeile 1"},
		"ohne Block":      {"packages:\n  - src\n", "  qs@1: '1'\n", "kein Block"},
		"Block doppelt":   {"overrides:\n  a: '1'\noverrides:\n", "  qs@1: '1'\n", "mehrfach"},
		"fremde Zeile":    {"overrides:\n  a: 1\n", "  qs@1: '1'\n", "unbekannte Override-Zeile"},
	} {
		if _, err := overridesEinsetzen([]byte(fall.ws), []byte(fall.eigene)); err == nil || !strings.Contains(err.Error(), fall.fehler) {
			t.Errorf("%s: Fehler %v, erwartet %q", name, err, fall.fehler)
		}
	}
}

// Die eingecheckten Overrides müssen sich einsetzen lassen und jedes Paket nur
// einmal nennen.
func TestOverridesImRepo(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", abhOverrides))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := overridesEinsetzen([]byte(workspaceBeispiel), b); err != nil {
		t.Fatal(err)
	}
	p, err := os.ReadFile(filepath.Join("..", "..", abhPatch))
	if err != nil {
		t.Fatal(err)
	}
	if err := lockPatchPruefen(p); err != nil {
		t.Fatal(err)
	}
}

func TestLockPatchPruefen(t *testing.T) {
	gut := "diff --git a/pnpm-lock.yaml b/pnpm-lock.yaml\nindex 1..2 100644\n--- a/pnpm-lock.yaml\n+++ b/pnpm-lock.yaml\n@@ -1 +1 @@\n-a\n+b\n"
	if err := lockPatchPruefen([]byte(gut)); err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string]string{
		"leer":         "",
		"andere Datei": gut + "diff --git a/src/x.js b/src/x.js\n--- a/src/x.js\n+++ b/src/x.js\n",
		"umbenannt":    strings.Replace(gut, "+++ b/pnpm-lock.yaml", "+++ b/src/node/server.ts", 1),
		"zweimal":      gut + gut,
	} {
		if err := lockPatchPruefen([]byte(p)); err == nil {
			t.Errorf("%s: Patch fälschlich akzeptiert", name)
		}
	}
}

func TestLockPaketZeile(t *testing.T) {
	for z, want := range map[string]bool{
		"+  tar@8.1.2:":                               true,
		"-  '@azure/msal-node@5.3.1':":                true,
		"+  body-parser@2.4.0(supports-color@8.1.1):": false,
		"   tar@8.1.2:":                               false,
		"+      tar: 8.1.2":                           false,
	} {
		if lockPaketZeile.MatchString(z) != want {
			t.Errorf("%q: erwartet %v", z, want)
		}
	}
}

// TestNativFremd: Plattformpakete einer anderen Architektur fallen auf, die
// eigenen und plattformneutrale nicht (v2.2, arm64-Bündel).
func TestNativFremd(t *testing.T) {
	for _, c := range []struct {
		name, arch string
		fremd      bool
	}{
		{"rusty-store-kv-linux-x64-gnu", "arm64", true},
		{"rusty-store-kv-linux-x64-gnu", "amd64", false},
		{"rusty-store-kv-linux-arm64-gnu", "amd64", true},
		{"@esbuild/linux-arm64", "amd64", true},
		{"@esbuild/linux-x64", "arm64", true},
		{"@esbuild/linux-arm64", "arm64", false},
		{"rusty-store-kv", "arm64", false},
		{"linux-x64-irgendwas-im-namen", "arm64", false},
	} {
		if nativFremd(c.name, c.arch) != c.fremd {
			t.Errorf("%s auf %s: %v", c.name, c.arch, !c.fremd)
		}
	}
}

func TestPNPMPasst(t *testing.T) {
	for _, f := range []struct {
		verlangt, pin string
		ok            bool
	}{{"pnpm@12.4.2", "12.4.2", true}, {"pnpm@12.4.2+sha512.ab", "12.30.1", true}, {"pnpm@12.4.2", "12.4.1", false},
		{"pnpm@12.4.2", "13.0.0", false}, {"yarn@1.2.3", "1.2.3", false}, {"", "12.4.2", false}} {
		if pnpmPasst(f.verlangt, f.pin) != f.ok {
			t.Errorf("%q mit %q", f.verlangt, f.pin)
		}
	}
}
