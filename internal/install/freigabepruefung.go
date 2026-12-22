package install

// Prüfung der installierten Freigabe für die Integritätsprüfung (SPEC.md
// 16.5): Manifest und Signatur, jede Freigabedatei gegen das Manifest und
// jede entpackte Programmdatei gegen das signierte Programmarchiv.

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/manifest"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releaseverify"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sshsig"
)

// FreigabeAbweichungen nennt Dateien der installierten Freigabe, die nicht
// dem signierten Manifest entsprechen. Ein Fehler heißt: Manifest oder
// Signatur selbst nicht prüfbar.
func FreigabeAbweichungen(ctx context.Context) ([]string, error) {
	st, err := LoadState()
	if err != nil || st == nil || st.Version == "" {
		return nil, errors.New("Installationszustand nicht lesbar")
	}
	dir := filepath.Join(ReleasesDir, st.Version)
	man, err1 := os.ReadFile(filepath.Join(dir, manifest.EigenesManifest()))
	sig, err2 := os.ReadFile(filepath.Join(dir, manifest.EigeneSignatur()))
	if err1 != nil || err2 != nil || len(sig) > sshsig.MaxSignatureBytes {
		return nil, errors.New("Manifest oder Signatur fehlt")
	}
	m, err := releaseverify.New().VerifyManifest(ctx, man, sig)
	if err != nil {
		return nil, err
	}
	var abw []string
	var prog string
	for _, f := range m.Payload {
		p := filepath.Join(dir, f.Name)
		if err := manifest.VerifyFile(p, f.SizeBytes(), f.SHA256); err != nil {
			abw = append(abw, p)
			continue
		}
		if f.Role == manifest.RoleProgram {
			prog = p
		}
	}
	if prog == "" {
		return abw, nil
	}
	verDir := filepath.Join(OptDir, st.Version)
	if ziel, err := os.Readlink(BinLink); err != nil || ziel != filepath.Join(verDir, "bin", "familienwoelkchen") {
		abw = append(abw, BinLink)
	}
	return append(abw, programmAbweichungen(prog, verDir, st.Version)...), nil
}

// programmAbweichungen vergleicht die entpackten Dateien mit dem Archiv.
func programmAbweichungen(archiv, verDir, ver string) []string {
	f, err := os.Open(archiv)
	if err != nil {
		return []string{archiv}
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return []string{archiv}
	}
	var abw []string
	prefix := "familienwoelkchen-" + ver + "/"
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return append(abw, archiv)
		}
		rel, ok := strings.CutPrefix(h.Name, prefix)
		if !ok || h.Typeflag != tar.TypeReg || h.Size > 256<<20 {
			continue
		}
		soll := sha256.New()
		if n, err := io.Copy(soll, io.LimitReader(tr, h.Size)); err != nil || n != h.Size {
			return append(abw, archiv)
		}
		p := filepath.Join(verDir, rel)
		if ist, err := dateiHash(p); err != nil || !bytes.Equal(ist, soll.Sum(nil)) {
			abw = append(abw, p)
		}
	}
	return abw
}

// dateiHash liest p gestreamt (Integritätsprüfung im speicherbegrenzten
// Jobausführer) und liefert SHA-256.
func dateiHash(p string) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}
