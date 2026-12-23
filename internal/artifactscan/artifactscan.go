// Package artifactscan liest ein Programmarchiv (tar.gz) als Daten, ohne es
// zu entpacken oder auszuführen, und prüft es auf eingebettete Ed25519-
// Schlüssel und die Testbuild-Markierung (SPEC.md Abschnitte 5.6 und 5.7).
//
// Die Suchmuster werden zur Laufzeit gebildet, damit sie nicht selbst als
// Treffer in Programmen erscheinen, die dieses Paket enthalten.
package artifactscan

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/releasekey"
)

// Grenzen gegen Archivbomben.
const (
	MaxEntries           = 4096
	MaxUncompressedBytes = 1 << 30
	MaxEntryBytes        = 512 << 20
	BuildInfoName        = "BUILDINFO.json"
)

// BuildInfo beschreibt den Build eines Programmarchivs.
type BuildInfo struct {
	Product      string `json:"product"`
	Version      string `json:"version"`
	SourceCommit string `json:"source_commit"`
	BuildKind    string `json:"build_kind"`
	TrustAnchor  string `json:"trust_anchor"`
	Fingerprint  string `json:"fingerprint"`
	GoVersion    string `json:"go_version"`
}

// Report ist das Ergebnis einer Prüfung.
type Report struct {
	BuildInfo      *BuildInfo
	Keys           []releasekey.Key // alle gefundenen Ed25519-Schlüssel (eindeutig)
	ProgramKeys    []releasekey.Key // Schlüssel in den Programmen unter WURZEL/bin/
	TestbuildMark  bool
	Entries        []string
	ProgramEntries []string // ausführbare Dateien unter WURZEL/bin/
}

func testbuildNeedle() []byte {
	return []byte(strings.Join([]string{"FAMILIENWOELKCHEN", "TESTBUILD", "MARKER"}, "-"))
}

// ed25519Prefix ist der Base64-Anfang jedes Ed25519-Public-Key-Blobs.
func ed25519Prefix() []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.BigEndian, uint32(11))
	b.WriteString("ssh-" + "ed25519")
	binary.Write(&b, binary.BigEndian, uint32(32))
	// 19 feste Kopfbytes ergeben 25 vollständig feste Base64-Zeichen
	// (25 * 6 = 150 Bit < 152 Bit); ab dem 26. Zeichen beginnen die Schlüsselbytes.
	enc := base64.StdEncoding.EncodeToString(b.Bytes())
	return []byte(enc[:25])
}

// ScanBytes sucht Ed25519-Schlüssel in Textform und die Testbuild-Markierung.
func ScanBytes(data []byte) (keys []releasekey.Key, testbuild bool) {
	testbuild = bytes.Contains(data, testbuildNeedle())
	prefix := ed25519Prefix()
	const total = 68 // Base64-Länge eines 51-Byte-Blobs
	for i := 0; ; {
		j := bytes.Index(data[i:], prefix)
		if j < 0 {
			break
		}
		start := i + j
		if start+total <= len(data) {
			if k, err := releasekey.ParseAuthorizedKey("ssh-ed25519 " + string(data[start:start+total])); err == nil {
				keys = appendUniq(keys, k)
			}
		}
		i = start + 1
	}
	return keys, testbuild
}

func appendUniq(ks []releasekey.Key, k releasekey.Key) []releasekey.Key {
	for _, x := range ks {
		if x.Equal(k) {
			return ks
		}
	}
	return append(ks, k)
}

// Gzip liest genau einen gzip-Strom. Prüfung und Entpacken müssen dasselbe
// sehen: Andere Programme lesen angehängte Ströme mit (Audit v2.3, N-1).
type Gzip struct {
	*gzip.Reader
	quelle *bufio.Reader
}

// OeffneGzip öffnet den ersten gzip-Strom von r.
func OeffneGzip(r io.Reader) (*Gzip, error) {
	br := bufio.NewReader(r)
	gz, err := gzip.NewReader(br)
	if err != nil {
		return nil, err
	}
	gz.Multistream(false)
	return &Gzip{gz, br}, nil
}

// maxFuellung begrenzt die Nullbytes hinter dem tar-Ende.
const maxFuellung = 1 << 20

// Abschluss prüft nach dem letzten tar-Eintrag, dass nur noch Füllbytes folgen
// und hinter dem gzip-Strom nichts mehr steht.
func (g *Gzip) Abschluss() error {
	rest, err := io.ReadAll(io.LimitReader(g.Reader, maxFuellung+1))
	if err != nil {
		return err
	}
	if len(rest) > maxFuellung || len(bytes.Trim(rest, "\x00")) > 0 {
		return errors.New("Daten hinter dem Archivende")
	}
	if _, err := g.quelle.ReadByte(); err != io.EOF {
		return errors.New("Daten hinter dem gzip-Strom")
	}
	return nil
}

// ScanArchive liest ein tar.gz-Programmarchiv vollständig als Daten.
// Erlaubt sind nur Verzeichnisse und reguläre Dateien mit sicheren relativen
// Namen unterhalb eines Wurzelverzeichnisses.
func ScanArchive(r io.Reader) (*Report, error) {
	gz, err := OeffneGzip(r)
	if err != nil {
		return nil, fmt.Errorf("artifactscan: kein gzip: %w", err)
	}
	tr := tar.NewReader(gz)
	rep := &Report{}
	var total int64
	seen := map[string]bool{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("artifactscan: tar: %w", err)
		}
		if len(rep.Entries) >= MaxEntries {
			return nil, errors.New("artifactscan: zu viele Einträge")
		}
		name := h.Name
		if err := SafeName(name); err != nil {
			return nil, err
		}
		clean := strings.TrimSuffix(name, "/")
		if seen[clean] {
			return nil, fmt.Errorf("artifactscan: Eintrag %q doppelt", name)
		}
		seen[clean] = true
		rep.Entries = append(rep.Entries, clean)
		switch h.Typeflag {
		case tar.TypeDir:
			continue
		case tar.TypeReg:
		default:
			return nil, fmt.Errorf("artifactscan: Eintragstyp von %q nicht erlaubt", name)
		}
		if h.Size < 0 || h.Size > MaxEntryBytes {
			return nil, fmt.Errorf("artifactscan: %q zu groß", name)
		}
		total += h.Size
		if total > MaxUncompressedBytes {
			return nil, errors.New("artifactscan: entpackte Größe überschreitet die Grenze")
		}
		data, err := io.ReadAll(io.LimitReader(tr, h.Size+1))
		if err != nil {
			return nil, err
		}
		if int64(len(data)) != h.Size {
			return nil, fmt.Errorf("artifactscan: %q unvollständig", name)
		}
		keys, tb := ScanBytes(data)
		for _, k := range keys {
			rep.Keys = appendUniq(rep.Keys, k)
		}
		rep.TestbuildMark = rep.TestbuildMark || tb
		if parts := strings.Split(clean, "/"); len(parts) == 3 && parts[1] == "bin" && h.Mode&0o111 != 0 {
			rep.ProgramEntries = append(rep.ProgramEntries, clean)
			for _, k := range keys {
				rep.ProgramKeys = appendUniq(rep.ProgramKeys, k)
			}
		}
		if path.Base(clean) == BuildInfoName && strings.Count(clean, "/") == 1 {
			if rep.BuildInfo != nil {
				return nil, errors.New("artifactscan: BUILDINFO.json doppelt")
			}
			var bi BuildInfo
			dec := json.NewDecoder(bytes.NewReader(data))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&bi); err != nil {
				return nil, fmt.Errorf("artifactscan: BUILDINFO.json: %w", err)
			}
			rep.BuildInfo = &bi
		}
	}
	if err := gz.Abschluss(); err != nil {
		return nil, fmt.Errorf("artifactscan: gzip: %w", err)
	}
	if rep.BuildInfo == nil {
		return nil, errors.New("artifactscan: BUILDINFO.json fehlt")
	}
	return rep, nil
}

// SafeName prüft einen Archivnamen: relativ, ohne "..", ohne Steuerzeichen,
// ohne doppelte oder abschließende Trenner außer bei Verzeichnissen.
func SafeName(name string) error {
	n := strings.TrimSuffix(name, "/")
	if n == "" || len(n) > 255 || strings.HasPrefix(n, "/") || strings.ContainsAny(n, "\\\x00") {
		return fmt.Errorf("artifactscan: unsicherer Name %q", name)
	}
	for _, r := range n {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("artifactscan: Steuerzeichen in %q", name)
		}
	}
	for _, part := range strings.Split(n, "/") {
		if part == "" || part == "." || part == ".." {
			return fmt.Errorf("artifactscan: unsicherer Name %q", name)
		}
	}
	return nil
}

// CheckAnchor verlangt, dass das Archiv ausschließlich den Schlüssel anchor
// (und im Testbuild zusätzlich die Release-Konstante zum Vergleich) enthält,
// dass Build-Art und Markierung übereinstimmen und BUILDINFO passt.
func (r *Report) CheckAnchor(anchor releasekey.Key, buildKind, version, commit string) error {
	bi := r.BuildInfo
	if bi.Product != "familienwoelkchen" || bi.Version != version || bi.SourceCommit != commit {
		return errors.New("artifactscan: BUILDINFO passt nicht zu Version oder Commit")
	}
	if bi.BuildKind != buildKind {
		return fmt.Errorf("artifactscan: Build-Art %q statt %q", bi.BuildKind, buildKind)
	}
	k, err := releasekey.ParseAuthorizedKey(bi.TrustAnchor)
	if err != nil || !k.Equal(anchor) || bi.Fingerprint != anchor.Fingerprint() {
		return errors.New("artifactscan: eingebetteter Vertrauensanker weicht ab")
	}
	switch buildKind {
	case "release":
		if r.TestbuildMark {
			return errors.New("artifactscan: Releaseartefakt enthält die Testbuild-Markierung")
		}
		if !releasekey.IsRelease(anchor) {
			return errors.New("artifactscan: Releaseartefakt ohne Release-Schlüssel")
		}
		for _, k := range r.Keys {
			if !releasekey.IsRelease(k) {
				return fmt.Errorf("artifactscan: Releaseartefakt enthält fremden Schlüssel %s", k.Fingerprint())
			}
		}
	case "testbuild":
		if !r.TestbuildMark {
			return errors.New("artifactscan: Testbuild ohne Testbuild-Markierung")
		}
		if releasekey.IsRelease(anchor) {
			return errors.New("artifactscan: Testbuild mit Release-Schlüssel als Vertrauensanker")
		}
		for _, k := range r.Keys {
			if !k.Equal(anchor) && !releasekey.IsRelease(k) {
				return fmt.Errorf("artifactscan: Testbuild enthält weiteren Schlüssel %s", k.Fingerprint())
			}
		}
	default:
		return errors.New("artifactscan: Build-Art unbekannt")
	}
	found := len(r.ProgramEntries) > 0
	hasAnchor := false
	for _, k := range r.ProgramKeys {
		hasAnchor = hasAnchor || k.Equal(anchor)
	}
	if !found || !hasAnchor {
		return errors.New("artifactscan: Vertrauensanker nicht im Programm gefunden")
	}
	return nil
}
