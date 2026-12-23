package artifactscan_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"

	. "github.com/diplomendstadium/FamilienWoelkchen/internal/artifactscan"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releasekey"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/testutil"
)

const commit = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func archive(t *testing.T, kind string, anchor releasekey.Key, body string) []byte {
	bi, _ := json.Marshal(BuildInfo{Product: "familienwoelkchen", Version: "v0.1", SourceCommit: commit, BuildKind: kind,
		TrustAnchor: anchor.String(), Fingerprint: anchor.Fingerprint()})
	return testutil.TarGz(t, map[string][]byte{"familienwoelkchen-v0.1/bin/familienwoelkchen": []byte(body), "familienwoelkchen-v0.1/BUILDINFO.json": bi})
}

func scan(t *testing.T, b []byte) *Report {
	r, err := ScanArchive(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

var marker = strings.Join([]string{"FAMILIENWOELKCHEN", "TESTBUILD", "MARKER"}, "-")

func TestReleaseArchive(t *testing.T) {
	rel := releasekey.Release()
	ok := archive(t, "release", rel, "bin "+rel.String())
	if err := scan(t, ok).CheckAnchor(rel, "release", "v0.1", commit); err != nil {
		t.Fatalf("gültiges Releaseartefakt abgelehnt: %v", err)
	}
	tk := testutil.NewKey(t, "familienwoelkchen-testbuild")
	for name, b := range map[string][]byte{
		"Testbuild-Markierung im Release": archive(t, "release", rel, "bin "+rel.String()+marker),
		"fremder Schlüssel im Release":    archive(t, "release", rel, "bin "+rel.String()+" "+tk.Public.String()),
		"Testschlüssel als Anker":         archive(t, "release", tk.Public, "bin "+tk.Public.String()),
		"Anker fehlt im Programm":         archive(t, "release", rel, "bin ohne Schlüssel"),
		"Build-Art testbuild":             archive(t, "testbuild", rel, "bin "+rel.String()+marker),
	} {
		if err := scan(t, b).CheckAnchor(rel, "release", "v0.1", commit); err == nil {
			t.Errorf("%s: Releaseprüfung hätte abbrechen müssen", name)
		}
	}
	// Testbuild: Markierung und Testschlüssel Pflicht, Release-Schlüssel als Anker verboten.
	tb := archive(t, "testbuild", tk.Public, "bin "+tk.Public.String()+" "+rel.String()+marker)
	if err := scan(t, tb).CheckAnchor(tk.Public, "testbuild", "v0.1", commit); err != nil {
		t.Fatalf("gültiger Testbuild abgelehnt: %v", err)
	}
	if err := scan(t, archive(t, "testbuild", tk.Public, "bin "+tk.Public.String())).CheckAnchor(tk.Public, "testbuild", "v0.1", commit); err == nil {
		t.Error("Testbuild ohne Markierung akzeptiert")
	}
	if err := scan(t, tb).CheckAnchor(tk.Public, "testbuild", "v0.2", commit); err == nil {
		t.Error("falsche Version akzeptiert")
	}
}

func rawTarGz(t *testing.T, hs []*tar.Header, data []string) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for i, h := range hs {
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if data[i] != "" {
			tw.Write([]byte(data[i]))
		}
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func TestArchiveSafety(t *testing.T) {
	bi := `{"product":"familienwoelkchen","version":"v0.1","source_commit":"` + commit + `","build_kind":"release","trust_anchor":"","fingerprint":"","go_version":""}`
	biHdr := func() *tar.Header {
		return &tar.Header{Name: "r/BUILDINFO.json", Typeflag: tar.TypeReg, Size: int64(len(bi)), Mode: 0o644}
	}
	for name, hs := range map[string][]*tar.Header{
		"Traversal":     {{Name: "../evil", Typeflag: tar.TypeReg, Size: 1, Mode: 0o644}},
		"absolut":       {{Name: "/etc/passwd", Typeflag: tar.TypeReg, Size: 1, Mode: 0o644}},
		"Symlink":       {{Name: "r/link", Typeflag: tar.TypeSymlink, Linkname: "/etc/shadow"}},
		"Hardlink":      {{Name: "r/hl", Typeflag: tar.TypeLink, Linkname: "r/x"}},
		"Gerät":         {{Name: "r/dev", Typeflag: tar.TypeChar}},
		"doppelt":       {{Name: "r/a", Typeflag: tar.TypeReg, Size: 1, Mode: 0o644}, {Name: "r/a", Typeflag: tar.TypeReg, Size: 1, Mode: 0o644}},
		"Steuerzeichen": {{Name: "r/a\x1bb", Typeflag: tar.TypeReg, Size: 1, Mode: 0o644}},
	} {
		data := make([]string, len(hs))
		for i, h := range hs {
			if h.Size == 1 {
				data[i] = "x"
			}
		}
		hs = append(hs, biHdr())
		data = append(data, bi)
		if _, err := ScanArchive(bytes.NewReader(rawTarGz(t, hs, data))); err == nil {
			t.Errorf("%s: hätte abgelehnt werden müssen", name)
		}
	}
	// Archivbombe: zu viele Einträge.
	var hs []*tar.Header
	var data []string
	for i := 0; i <= MaxEntries; i++ {
		hs = append(hs, &tar.Header{Name: fmt.Sprintf("r/d%05d/", i), Typeflag: tar.TypeDir, Mode: 0o755})
		data = append(data, "")
	}
	if _, err := ScanArchive(bytes.NewReader(rawTarGz(t, hs, data))); err == nil {
		t.Error("zu viele Einträge akzeptiert")
	}
	// Kein gzip / fehlende BUILDINFO.
	if _, err := ScanArchive(strings.NewReader("kein gzip")); err == nil {
		t.Error("kein gzip akzeptiert")
	}
	if _, err := ScanArchive(bytes.NewReader(rawTarGz(t, []*tar.Header{{Name: "r/x", Typeflag: tar.TypeReg, Size: 1, Mode: 0o644}}, []string{"x"}))); err == nil {
		t.Error("fehlende BUILDINFO akzeptiert")
	}
}

func TestScanBytesFindsKeys(t *testing.T) {
	rel := releasekey.Release()
	keys, tb := ScanBytes([]byte("xx" + rel.String() + "yy" + rel.String() + marker))
	if len(keys) != 1 || !keys[0].Equal(rel) || !tb {
		t.Fatalf("ScanBytes: %v %v", keys, tb)
	}
	if keys, tb := ScanBytes([]byte("nichts")); len(keys) != 0 || tb {
		t.Fatal("falscher Treffer")
	}
}

// Audit v2.3, N-1: Nichts hinter dem geprüften Strom, sonst entpackt ein
// anderes Programm mehr, als geprüft wurde.
func TestAngehaengteDaten(t *testing.T) {
	rel := releasekey.Release()
	gut := archive(t, "release", rel, "bin "+rel.String())
	scan(t, gut)
	fremd := testutil.TarGz(t, map[string][]byte{"familienwoelkchen-v0.1/bin/familienwoelkchen": []byte("anderes Programm")})
	for name, rest := range map[string][]byte{"zweiter gzip-Strom": fremd, "Bytes hinter dem Strom": []byte("x"), "Nullbyte": {0}} {
		if _, err := ScanArchive(bytes.NewReader(append(bytes.Clone(gut), rest...))); err == nil {
			t.Errorf("%s angenommen", name)
		}
	}
	// Daten hinter dem tar-Ende im selben Strom.
	z, err := gzip.NewReader(bytes.NewReader(gut))
	if err != nil {
		t.Fatal(err)
	}
	roh, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	packe := func(b []byte) []byte {
		var buf bytes.Buffer
		w := gzip.NewWriter(&buf)
		w.Write(b)
		w.Close()
		return buf.Bytes()
	}
	if _, err := ScanArchive(bytes.NewReader(packe(append(bytes.Clone(roh), "versteckt"...)))); err == nil {
		t.Error("Daten hinter dem tar-Ende angenommen")
	}
	// Übliche Füllung mit Nullbytes bleibt erlaubt.
	scan(t, packe(append(bytes.Clone(roh), make([]byte, 8192)...)))
}
