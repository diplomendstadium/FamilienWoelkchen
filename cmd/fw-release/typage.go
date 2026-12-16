package main

// Pakete des Browserbündels der Tor-Freigaben (SPEC.md 10.6) für SBOM und
// Lückenabgleich: aus tools/typage/package-lock.json, ohne das nur beim Bau
// genutzte esbuild. Jedes Paket braucht eine geprüfte Lizenz in
// typageLizenzen; ein neues Paket hält die Freigabe an, bis es geprüft ist.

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

func typagePakete(srcDir string) ([]etherpad.Paket, error) {
	b, err := os.ReadFile(filepath.Join(srcDir, "tools", "typage", "package-lock.json"))
	if err != nil {
		return nil, err
	}
	var lock struct {
		Packages map[string]struct {
			Version string `json:"version"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(b, &lock); err != nil {
		return nil, fmt.Errorf("tools/typage/package-lock.json: %w", err)
	}
	gesehen := map[string]bool{}
	var out []etherpad.Paket
	for pfad, p := range lock.Packages {
		i := strings.LastIndex(pfad, "node_modules/")
		if i < 0 {
			continue
		}
		name := pfad[i+len("node_modules/"):]
		if name == "esbuild" || strings.HasPrefix(name, "@esbuild/") {
			continue
		}
		lizenz, ok := typageLizenzen[name]
		if !ok {
			return nil, fmt.Errorf("typage-Bündel: Paket %s ohne geprüfte Lizenz (cmd/fw-release/typage.go)", name)
		}
		if gesehen[name+"@"+p.Version] {
			continue
		}
		gesehen[name+"@"+p.Version] = true
		out = append(out, etherpad.Paket{Name: name, Version: p.Version, Lizenz: lizenz})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("typage-Bündel ohne Pakete")
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Version < out[j].Version
	})
	return out, nil
}
