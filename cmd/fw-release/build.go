package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// git führt git im Repository aus und liefert stdout.
func git(repo string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "GIT_TERMINAL_PROMPT=0")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(errb.String()))
	}
	return out.String(), nil
}

// gitBytes wie git, aber mit rohen Bytes.
func gitBytes(repo string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "GIT_TERMINAL_PROMPT=0")
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(errb.String()))
	}
	return out, nil
}

// extractCommit legt den Baum des Commits per git archive in dst ab.
func extractCommit(repo, commit, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	tarball, err := gitBytes(repo, "archive", "--format=tar", commit)
	if err != nil {
		return err
	}
	return extractTarReader(bytes.NewReader(tarball), dst)
}

// extractTarReader legt ein tar aus git archive in dst ab (nur Verzeichnisse
// und reguläre Dateien, keine Pfade außerhalb von dst).
func extractTarReader(r io.Reader, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		name := filepath.Clean(h.Name)
		if filepath.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") {
			return fmt.Errorf("unsicherer Pfad im Repository: %q", h.Name)
		}
		p := filepath.Join(dst, name)
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, os.FileMode(h.Mode)&0o755|0o600)
			if err != nil {
				return err
			}
			if _, err := io.Copy(f, tr); err != nil {
				f.Close()
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
		default:
			return fmt.Errorf("Eintragstyp %c im Repository nicht unterstützt: %s", h.Typeflag, h.Name)
		}
	}
}

// goBuild baut ein Programm reproduzierbar für linux/ARCH (amd64 mit
// GOAMD64=v1, arm64 mit GOARM64=v8.0: jeweils die Grundstufe, damit jeder
// Server der Architektur das Programm ausführt).
func goBuild(srcDir, pkg, out string, tags []string, ldflags, arch string) error {
	stufe := map[string]string{"amd64": "GOAMD64=v1", "arm64": "GOARM64=v8.0"}[arch]
	if stufe == "" {
		return fmt.Errorf("Architektur %q nicht unterstützt", arch)
	}
	args := []string{"build", "-trimpath", "-buildvcs=false", "-o", out}
	if len(tags) > 0 {
		args = append(args, "-tags", strings.Join(tags, ","))
	}
	args = append(args, "-ldflags", ldflags, pkg)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = srcDir
	cmd.Env = append(filteredEnv("GOFLAGS", "GOOS", "GOARCH", "CGO_ENABLED", "GOTOOLCHAIN", "GOWORK", "GOAMD64", "GOARM64", "GOEXPERIMENT"),
		"CGO_ENABLED=0", "GOOS=linux", "GOARCH="+arch, stufe, "GOTOOLCHAIN="+pinnedToolchain(srcDir), "GOWORK=off", "GOFLAGS=-mod=readonly")
	var errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &errb, &errb
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go build %s: %v\n%s", pkg, err, errb.String())
	}
	return nil
}

// pinnedToolchain liest die in go.mod fest gewählte Toolchain (E-B5). Der Build
// verwendet genau diese Version. Ohne eigene toolchain-Zeile (Go entfernt sie,
// sobald die go-Zeile dieselbe Version verlangt) gilt die go-Zeile; fehlt auch
// die, schlägt der Build fehl, statt still eine lokale Toolchain zu nehmen.
func pinnedToolchain(srcDir string) string {
	b, err := os.ReadFile(filepath.Join(srcDir, "go.mod"))
	if err != nil {
		return "unbekannt"
	}
	gefunden := "unbekannt"
	for _, line := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "toolchain "); ok {
			return strings.TrimSpace(v)
		}
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "go "); ok {
			gefunden = "go" + strings.TrimSpace(v)
		}
	}
	return gefunden
}

func filteredEnv(drop ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		keep := true
		for _, d := range drop {
			keep = keep && k != d
		}
		if keep {
			env = append(env, kv)
		}
	}
	return env
}

func goVersion() (string, error) {
	out, err := exec.Command("go", "env", "GOVERSION").Output()
	if err != nil {
		return "", fmt.Errorf("go env GOVERSION: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// tarEntry ist ein Eintrag eines reproduzierbaren Archivs.
type tarEntry struct {
	name string
	mode int64
	data []byte // nil für Verzeichnisse
	dir  bool
}

// writeTarGz schreibt ein reproduzierbares tar.gz: sortierte Einträge,
// feste Zeit, uid/gid 0, USTAR-Format, gzip ohne Name und Zeitstempel.
func writeTarGz(w io.Writer, entries []tarEntry, mtime time.Time) error {
	sort.Slice(entries, func(i, j int) bool { return entries[i].name < entries[j].name })
	gz, err := gzip.NewWriterLevel(w, gzip.BestCompression)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		h := &tar.Header{
			Name: e.name, Mode: e.mode, ModTime: mtime.UTC().Truncate(time.Second),
			Uid: 0, Gid: 0, Uname: "root", Gname: "root", Format: tar.FormatUSTAR,
		}
		if e.dir {
			h.Typeflag = tar.TypeDir
			if !strings.HasSuffix(h.Name, "/") {
				h.Name += "/"
			}
		} else {
			h.Typeflag = tar.TypeReg
			h.Size = int64(len(e.data))
		}
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		if !e.dir {
			if _, err := tw.Write(e.data); err != nil {
				return err
			}
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

// gzipBytes komprimiert reproduzierbar.
func gzipBytes(b []byte) ([]byte, error) {
	var buf bytes.Buffer
	gz, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := gz.Write(b); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func sha256Hex(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

// writeNew schreibt eine neue Datei; vorhandene Dateien werden nie überschrieben.
func writeNew(p string, b []byte, mode os.FileMode) error {
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// readLimited liest höchstens max Bytes, ohne Symlinks zu folgen.
func readLimited(p string, max int64) ([]byte, error) {
	st, err := os.Lstat(p)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s ist keine reguläre Datei", p)
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, fmt.Errorf("%s überschreitet %d Bytes", p, max)
	}
	return b, nil
}

var errDirtyRepo = errors.New("Repository hat uncommittete Änderungen oder unversionierte Dateien")
