package main

// Pakete der Browserbündel (typage für die Tor-Freigaben, SPEC.md 10.6, und
// das Kartenprogramm von GPS, SPEC.md 10.8) für SBOM und Lückenabgleich: aus
// den Lockfiles unter tools/, ohne das nur beim Bau genutzte esbuild und
// reine Typangaben. Jedes Paket braucht eine geprüfte Lizenz; ein neues Paket
// hält die Freigabe an, bis es geprüft ist.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/etherpad"
)

var typageLizenzen = map[string]string{
	"age-encryption":      "BSD-3-Clause",
	"@noble/ciphers":      "MIT",
	"@noble/curves":       "MIT",
	"@noble/hashes":       "MIT",
	"@noble/post-quantum": "MIT",
	"@scure/base":         "MIT",
}

var karteLizenzen = map[string]string{
	"@mapbox/jsonlint-lines-primitives": "MIT",
	"@mapbox/point-geometry":            "ISC",
	"@mapbox/tiny-sdf":                  "BSD-2-Clause",
	"@mapbox/unitbezier":                "BSD-2-Clause",
	"@mapbox/vector-tile":               "BSD-3-Clause",
	"@maplibre/geojson-vt":              "ISC",
	"@maplibre/maplibre-gl-style-spec":  "ISC",
	"@maplibre/mlt":                     "(MIT OR Apache-2.0)",
	"@maplibre/vt-pbf":                  "MIT",
	"@protomaps/basemaps":               "BSD-3-Clause",
	"bidi-js":                           "MIT",
	"earcut":                            "ISC",
	"gl-matrix":                         "MIT",
	"json-stringify-pretty-compact":     "MIT",
	"kdbush":                            "ISC",
	"maplibre-gl":                       "BSD-3-Clause",
	"minimist":                          "MIT",
	"murmurhash-js":                     "MIT",
	"pbf":                               "BSD-3-Clause",
	"potpack":                           "ISC",
	"protocol-buffers-schema":           "MIT",
	"quickselect":                       "ISC",
	"require-from-string":               "MIT",
	"tinyqueue":                         "ISC",
	"zustand":                           "MIT",
}

func typagePakete(srcDir string) ([]etherpad.Paket, error) {
	return buendelPakete(srcDir, "typage", typageLizenzen)
}

func kartePakete(srcDir string) ([]etherpad.Paket, error) {
	return buendelPakete(srcDir, "karte", karteLizenzen)
}

func buendelPakete(srcDir, buendel string, lizenzen map[string]string) ([]etherpad.Paket, error) {
	b, err := os.ReadFile(filepath.Join(srcDir, "tools", buendel, "package-lock.json"))
	if err != nil {
		return nil, err
	}
	var lock struct {
		Packages map[string]struct {
			Version string `json:"version"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(b, &lock); err != nil {
		return nil, fmt.Errorf("tools/%s/package-lock.json: %w", buendel, err)
	}
	gesehen := map[string]bool{}
	var out []etherpad.Paket
	for pfad, p := range lock.Packages {
		i := strings.LastIndex(pfad, "node_modules/")
		if i < 0 {
			continue
		}
		name := pfad[i+len("node_modules/"):]
		if name == "esbuild" || strings.HasPrefix(name, "@esbuild/") || strings.HasPrefix(name, "@types/") {
			continue
		}
		lizenz, ok := lizenzen[name]
		if !ok {
			return nil, fmt.Errorf("Bündel %s: Paket %s ohne geprüfte Lizenz (cmd/fw-release/typage.go)", buendel, name)
		}
		if gesehen[name+"@"+p.Version] {
			continue
		}
		gesehen[name+"@"+p.Version] = true
		out = append(out, etherpad.Paket{Name: name, Version: p.Version, Lizenz: lizenz})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("Bündel %s ohne Pakete", buendel)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Version < out[j].Version
	})
	return out, nil
}
