package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/etherpad"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/gps"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/luecke"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/manifest"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
)

// Die Zuordnung im Lückenabgleich kennt genau die Pakete der Bündel.
func TestBuendelPaketeWieLueckenabgleich(t *testing.T) {
	for name, b := range map[string]struct {
		lies func(string) ([]etherpad.Paket, error)
		soll map[string]bool
	}{"typage": {typagePakete, luecke.TypagePakete}, "karte": {kartePakete, luecke.KartePakete}} {
		ps, err := b.lies("../..")
		if err != nil {
			t.Fatal(err)
		}
		if len(ps) != len(b.soll) {
			t.Errorf("%s: %d Pakete im Lockfile, %d im Lückenabgleich", name, len(ps), len(b.soll))
		}
		for _, p := range ps {
			if !b.soll[p.Name+"@"+p.Version] {
				t.Errorf("%s: %s@%s fehlt im Lückenabgleich", name, p.Name, p.Version)
			}
		}
	}
}

// TestKartePruefen: Die Karte gehört genau zu der Freigabe, die karte.json
// nennt, und wird an Größe und SHA-256 gebunden.
func TestKartePruefen(t *testing.T) {
	k := gps.SollKarte()
	v, err := version.Parse(k.Freigabe)
	if err != nil {
		t.Fatal(err)
	}
	m := &manifest.Manifest{Version: v, BuildKind: manifest.BuildRelease}
	if !slices.Contains(assetNames([]*manifest.Manifest{m}), k.Datei) {
		t.Error("Karte fehlt in der Dateiliste ihrer Freigabe")
	}
	m.BuildKind = manifest.BuildTestbuild
	if slices.Contains(assetNames([]*manifest.Manifest{m}), k.Datei) {
		t.Error("Testbuild verlangt die Karte")
	}
	m.BuildKind = manifest.BuildRelease
	if m.Version, err = version.Parse("v99.0"); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(assetNames([]*manifest.Manifest{m}), k.Datei) {
		t.Error("andere Freigabe verlangt die Karte")
	}
	p := filepath.Join(t.TempDir(), "k")
	os.WriteFile(p, []byte("falsch"), 0o644)
	if kartePruefen(p) == nil || kartePruefen(p+"x") == nil {
		t.Error("falsche Karte angenommen")
	}
}

func TestKarteBeilegen(t *testing.T) {
	alt := sollKarte
	defer func() { sollKarte = alt }()
	inhalt := []byte("Karte")
	h := sha256.Sum256(inhalt)
	sollKarte = func() gps.KartenAngabe {
		return gps.KartenAngabe{Freigabe: "v2.6", Datei: "k.pmtiles", Bytes: int64(len(inhalt)), SHA256: hex.EncodeToString(h[:])}
	}
	quelle, dir := filepath.Join(t.TempDir(), "q"), t.TempDir()
	os.WriteFile(quelle, inhalt, 0o644)
	if err := karteBeilegen(quelle, dir); err != nil {
		t.Fatal(err)
	}
	if err := kartePruefen(filepath.Join(dir, "k.pmtiles")); err != nil {
		t.Error(err)
	}
	// Ein vorhandenes Ziel wird nie überschrieben.
	if karteBeilegen(quelle, dir) == nil {
		t.Error("vorhandene Karte ersetzt")
	}
	os.WriteFile(quelle, []byte("KartX"), 0o644)
	if karteBeilegen(quelle, t.TempDir()) == nil {
		t.Error("falsche Karte beigelegt")
	}
	// Die Karte verlangt die passende Version, jede andere lehnt sie ab.
	var aus bytes.Buffer
	grund := []string{"--commit", strings.Repeat("a", 40), "--signing-public-key", "x", "--output", "x", "--etherpad", "x", "--etherpad-arm64", "x", "--git-signer-identity", "x@example.org"}
	for _, a := range [][]string{{"--version", "v2.6"}, {"--version", "v2.7", "--karte", quelle}} {
		aus.Reset()
		if err := cmdPrepare(append(a, grund...), io.Discard, &aus); err != errUsage || !strings.Contains(aus.String(), "v2.6") {
			t.Error(a, err, aus.String())
		}
	}
}
