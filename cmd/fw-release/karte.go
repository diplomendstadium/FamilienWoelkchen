package main

// Die Karte von GPS (SPEC.md 10.8) liegt als Zusatzdatei bei genau der
// Freigabe, die internal/gps/karte.json nennt. Sie steht nicht im Manifest,
// damit nur Server mit GPS sie laden; gebunden ist sie über Größe und SHA-256
// im signierten Programm.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/gps"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/manifest"
)

// sollKarte ist die Angabe im Programm (im Test ersetzbar).
var sollKarte = gps.SollKarte

// karteDatei ist der Name der Karte, wenn sie zu dieser Freigabe gehört.
func karteDatei(m *manifest.Manifest) (string, bool) {
	k := sollKarte()
	return k.Datei, m.BuildKind == manifest.BuildRelease && m.Version.String() == k.Freigabe
}

// kartePruefen vergleicht Größe und SHA-256 mit karte.json.
func kartePruefen(pfad string) error {
	f, err := os.Open(pfad)
	if err != nil {
		return fmt.Errorf("Karte für GPS: %w", err)
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return err
	}
	if k := sollKarte(); n != k.Bytes || hex.EncodeToString(h.Sum(nil)) != k.SHA256 {
		return fmt.Errorf("Karte für GPS %s stimmt nicht mit internal/gps/karte.json überein", pfad)
	}
	return nil
}

// karteBeilegen prüft die Karte und legt sie als Hardlink oder Kopie in das
// Freigabeverzeichnis.
func karteBeilegen(quelle, dir string) error {
	if err := kartePruefen(quelle); err != nil {
		return err
	}
	ziel := filepath.Join(dir, sollKarte().Datei)
	if os.Link(quelle, ziel) == nil {
		return nil
	}
	ein, err := os.Open(quelle)
	if err != nil {
		return err
	}
	defer ein.Close()
	aus, err := os.OpenFile(ziel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(aus, ein); err != nil {
		aus.Close()
		return err
	}
	return aus.Close()
}
