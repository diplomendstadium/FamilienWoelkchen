package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEntfernteOverrides(t *testing.T) {
	got := entfernteOverrides([]byte("# Kopf\n  qs@>=6.7.0 <6.17.1: '^6.17.1'\n  mssql: '-'\n  '@elastic/elasticsearch': '-'\n  pg@<8: '-'\n  tar: '^8'\n"))
	if len(got) != 2 || !got["mssql"] || !got["@elastic/elasticsearch"] {
		t.Fatalf("entfernt: %v", got)
	}
}

// Die eingecheckten Overrides entfernen die ungenutzten Datenbanktreiber, nicht
// aber den, mit dem Etherpad läuft.
func TestOverridesEntfernenTreiber(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", abhOverrides))
	if err != nil {
		t.Fatal(err)
	}
	weg := entfernteOverrides(b)
	for _, n := range []string{"mssql", "pg", "mysql2", "mongodb", "redis"} {
		if !weg[n] {
			t.Errorf("%s nicht entfernt", n)
		}
	}
	for _, n := range []string{"rusty-store-kv", "dirty-ts", "ueberdb2", "async"} {
		if weg[n] {
			t.Errorf("%s darf nicht entfernt werden", n)
		}
	}
}

const lockBeispiel = `---
lockfileVersion: '9.0'

importers:

  .:
    dependencies:
      pnpm:
        specifier: 12.4.2
        version: 12.4.2

packages:

  pnpm@12.4.2:
    resolution: {integrity: sha512-x}

snapshots:

  pnpm@12.4.2: {}

---
lockfileVersion: '9.0'

settings:
  autoInstallPeers: true

overrides:
  mssql: '-'

importers:

  .: {}

  src:
    dependencies:
      kv:
        specifier: ^1.0.0
        version: 1.0.0
      alias-paket:
        specifier: npm:echt@2.0.0
        version: echt@2.0.0
      ueberdb2:
        specifier: 6.1.21
        version: 6.1.21(kv@1.0.0)(mssql@12.8.4(supports-color@8.1.1))
    devDependencies:
      werkzeug:
        specifier: ^1.0.0
        version: 1.0.0(ueberdb2@6.1.21(kv@1.0.0)(mssql@12.8.4(supports-color@8.1.1)))
      ep_etherpad-lite:
        specifier: workspace:*
        version: link:../src

packages:

  '@azure/msal-node@5.3.1':
    resolution: {integrity: sha512-a}

  echt@2.0.0:
    resolution: {integrity: sha512-b}

  kv@1.0.0:
    resolution: {integrity: sha512-c}

  mssql@12.8.4:
    resolution: {integrity: sha512-d}

  supports-color@8.1.1:
    resolution: {integrity: sha512-e}

  tedious@20.0.0:
    resolution: {integrity: sha512-f}

  ueberdb2@6.1.21:
    resolution: {integrity: sha512-g}
    peerDependencies:
      kv: ^1.0.0
      mssql: '*'
    peerDependenciesMeta:
      kv:
        optional: true
      mssql:
        optional: true

  werkzeug@1.0.0:
    resolution: {integrity: sha512-h}
    peerDependencies:
      ueberdb2: '*'

snapshots:

  '@azure/msal-node@5.3.1': {}

  echt@2.0.0:
    dependencies:
      supports-color: 8.1.1

  kv@1.0.0: {}

  mssql@12.8.4(supports-color@8.1.1):
    dependencies:
      tedious: 20.0.0(supports-color@8.1.1)
    transitivePeerDependencies:
      - supports-color

  supports-color@8.1.1: {}

  tedious@20.0.0(supports-color@8.1.1):
    dependencies:
      '@azure/msal-node': 5.3.1
      supports-color: 8.1.1

  ueberdb2@6.1.21(kv@1.0.0)(mssql@12.8.4(supports-color@8.1.1)):
    optionalDependencies:
      kv: 1.0.0
      mssql: 12.8.4(supports-color@8.1.1)
    transitivePeerDependencies:
      - mssql

  werkzeug@1.0.0(ueberdb2@6.1.21(kv@1.0.0)(mssql@12.8.4(supports-color@8.1.1))):
    dependencies:
      ueberdb2: 6.1.21(kv@1.0.0)(mssql@12.8.4(supports-color@8.1.1))
`

func TestLockBereinigen(t *testing.T) {
	weg := map[string]bool{"mssql": true}
	got, n, err := lockBereinigen([]byte(lockBeispiel), weg)
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Errorf("%d Paketversionen entfallen, erwartet 3 (mssql, tedious, @azure/msal-node)", n)
	}
	s := string(got)
	for _, nicht := range []string{"mssql@", "tedious", "msal", "      - mssql"} {
		if strings.Contains(s[strings.Index(s, "settings:"):], nicht) {
			t.Errorf("%q noch enthalten:\n%s", nicht, s)
		}
	}
	for _, soll := range []string{
		"        version: 6.1.21(kv@1.0.0)\n",
		"        version: 1.0.0(ueberdb2@6.1.21(kv@1.0.0))\n",
		"  ueberdb2@6.1.21(kv@1.0.0):\n    optionalDependencies:\n      kv: 1.0.0\n\n",
		"  werkzeug@1.0.0(ueberdb2@6.1.21(kv@1.0.0)):\n    dependencies:\n      ueberdb2: 6.1.21(kv@1.0.0)\n",
		"  echt@2.0.0:\n", // über den Alias erreichbar
		"  supports-color@8.1.1: {}\n",
		"  pnpm@12.4.2: {}\n", // erstes Dokument unverändert
		"overrides:\n  mssql: '-'\n",
	} {
		if !strings.Contains(s, soll) {
			t.Errorf("%q fehlt:\n%s", soll, s)
		}
	}
	if len(lockEnthaelt(got, weg)) != 0 || len(lockEnthaelt([]byte(lockBeispiel), weg)) != 1 {
		t.Error("lockEnthaelt erkennt die Treiber nicht")
	}
	// Ein zweiter Lauf ändert nichts mehr.
	nochmal, n2, err := lockBereinigen(got, weg)
	if err != nil || n2 != 0 || string(nochmal) != s {
		t.Errorf("zweiter Lauf: %d entfallen, %v, verändert: %v", n2, err, string(nochmal) != s)
	}

	for name, fall := range map[string]struct{ ersetze, durch, fehler string }{
		"Pflicht-Peer":   {"      mssql:\n        optional: true\n", "", "kein optionaler Peer"},
		"direkt":         {"      kv:\n        specifier: ^1.0.0\n        version: 1.0.0\n", "      mssql:\n        specifier: ^12\n        version: 12.8.4(supports-color@8.1.1)\n", "direkt von mssql"},
		"Snapshot fehlt": {"  kv@1.0.0: {}\n", "", "Snapshot kv@1.0.0 fehlt"},
		"ohne Abschnitt": {"\nsnapshots:\n", "\nschnappschuesse:\n", "snapshots: fehlt"},
	} {
		kaputt := strings.Replace(lockBeispiel[strings.Index(lockBeispiel, "---\nlockfileVersion: '9.0'\n\nsettings"):], fall.ersetze, fall.durch, 1)
		if _, _, err := lockBereinigen([]byte(kaputt), weg); err == nil || !strings.Contains(err.Error(), fall.fehler) {
			t.Errorf("%s: Fehler %v, erwartet %q", name, err, fall.fehler)
		}
	}
}

func TestPeersStreichen(t *testing.T) {
	weg := map[string]bool{"pg": true, "@elastic/elasticsearch": true}
	for ein, aus := range map[string]string{
		"a@1(@elastic/elasticsearch@9.6.1(supports-color@8.1.1))(async@3)(pg@8.23.1)": "a@1(async@3)",
		"b@1(c@2(pg@8))":        "b@1(c@2)",
		"pgpass@1.0.5":          "pgpass@1.0.5",
		"x@1(pgpass@1)(pg-x@2)": "x@1(pgpass@1)(pg-x@2)",
	} {
		got, _, err := peersStreichen(ein, weg)
		if err != nil || got != aus {
			t.Errorf("%q → %q %v, erwartet %q", ein, got, err, aus)
		}
	}
	if _, _, err := peersStreichen("a@1(b@2", weg); err == nil {
		t.Error("unausgeglichene Klammern nicht erkannt")
	}
}
