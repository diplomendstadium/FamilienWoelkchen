// Package manifest definiert release.json (SPEC.md Abschnitt 5.6), parst es
// streng und prüft Nutzlastdateien gegen Hash und Größe.
//
// Parse darf erst nach erfolgreicher SSHSIG-Prüfung der unveränderten Bytes
// aufgerufen werden; JSON wird vor der Verifikation nie neu formatiert.
package manifest

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/componentframe"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releasekey"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
)

// Grenzen.
const (
	Schema          = "familienwoelkchen-release/1"
	MaxBytes        = 256 << 10 // Manifest höchstens 256 KiB
	MaxPayloadFiles = 64
	MaxFileBytes    = 4 << 30 // eine Nutzlastdatei höchstens 4 GiB
)

// Feste Dateinamen. ManifestName, SignatureName und SBOMName gelten für
// amd64; für andere Architekturen liefern ManifestFuer, SignaturFuer und
// SBOMFuer eigene Namen (SPEC.md 5.6, v2.2).
const (
	ManifestName  = "release.json"
	SignatureName = "release.json.sig"
	BootstrapName = "familienwoelkchen-install.sh"
	BootstrapSig  = "familienwoelkchen-install.sh.sig"
	SBOMName      = "sbom.json"
)

// Architekturen einer Freigabe (Debian-Namen, gleich GOARCH). Jede hat ein
// eigenes signiertes Manifest; amd64 behält release.json, damit Instanzen
// vor v2.2 unverändert aktualisieren.
const (
	ArchAMD64 = "amd64"
	ArchARM64 = "arm64"
)

// Archs sind alle unterstützten Architekturen in fester Reihenfolge.
var Archs = []string{ArchAMD64, ArchARM64}

// ArchBekannt meldet, ob a eine unterstützte Architektur ist.
func ArchBekannt(a string) bool { return a == ArchAMD64 || a == ArchARM64 }

// EigeneArch ist die Architektur dieses Programms.
var EigeneArch = runtime.GOARCH

// archZusatz ist der Namenszusatz einer Architektur ohne eigenen Altnamen.
func archZusatz(arch string) string {
	if arch == ArchAMD64 {
		return ""
	}
	return "-" + arch
}

// ManifestFuer liefert den Namen des Manifests einer Architektur.
func ManifestFuer(arch string) string { return "release" + archZusatz(arch) + ".json" }

// SignaturFuer liefert den Namen der Manifestsignatur einer Architektur.
func SignaturFuer(arch string) string { return ManifestFuer(arch) + ".sig" }

// SBOMFuer liefert den Namen der SBOM einer Architektur.
func SBOMFuer(arch string) string { return "sbom" + archZusatz(arch) + ".json" }

// EigenesManifest und EigeneSignatur sind die Namen für diese Instanz.
func EigenesManifest() string { return ManifestFuer(EigeneArch) }

// EigeneSignatur ist die Manifestsignatur für diese Instanz.
func EigeneSignatur() string { return SignaturFuer(EigeneArch) }

// ArchVonUname ordnet „uname -m“ einer Architektur zu ("" = nicht unterstützt).
func ArchVonUname(m string) string {
	switch m {
	case "x86_64":
		return ArchAMD64
	case "aarch64", "arm64":
		return ArchARM64
	}
	return ""
}

// Rollen der Nutzlastdateien.
const (
	RoleProgram   = "program"
	RoleBootstrap = "bootstrap"
	RoleSource    = "source"
	RoleSBOM      = "sbom"
	RoleDocument  = "document"
	// RoleComponent ist eine gebündelte Fremdkomponente (Etherpad, SPEC.md 18.1).
	RoleComponent = "component"
)

// Build-Arten.
const (
	BuildRelease   = "release"
	BuildTestbuild = "testbuild"
)

// RequiredDocuments sind die mitgelieferten Dokumente jeder Freigabe.
var RequiredDocuments = []string{"DEPENDENCIES.md", "LICENSE", "README.md", "PROMPT.md", "SPEC.md", "RELEASE_NOTES.md"}

// Manifest ist release.json.
type Manifest struct {
	Schema         string               `json:"schema"`
	Repository     string               `json:"repository"`
	Version        version.Version      `json:"version"`
	SourceCommit   string               `json:"source_commit"`
	BuildKind      string               `json:"build_kind"`
	PublishedAt    string               `json:"published_at"`
	Target         Target               `json:"target"`
	Paths          Paths                `json:"paths"`
	Payload        []File               `json:"payload"`
	ComponentFrame componentframe.Frame `json:"component_frame"`
	Maintenance    Maintenance          `json:"maintenance"`
}

// Target ist das Zielsystem.
type Target struct {
	OS        string `json:"os"`
	OSVersion string `json:"os_version"`
	Arch      string `json:"arch"`
}

// Paths beschreibt unterstützte Installations-, Update- und Restorepfade.
// Leere Mindestversionen bedeuten: dieser Pfad wird nicht angeboten.
type Paths struct {
	FreshInstall              bool   `json:"fresh_install"`
	UpdateFromMinimumVersion  string `json:"update_from_minimum_version"`
	RestoreFromMinimumVersion string `json:"restore_from_minimum_version"`
}

// Maintenance enthält Anforderungen an Platz, Checkpoint und Migrationen.
type Maintenance struct {
	RequiredFreeBytes  json.Number `json:"required_free_bytes"`
	CheckpointRequired bool        `json:"checkpoint_required"`
	Migrations         []Migration `json:"migrations"`
}

// FreeBytes liefert den geprüften Platzbedarf.
func (m Maintenance) FreeBytes() int64 {
	n, _ := strconv.ParseInt(m.RequiredFreeBytes.String(), 10, 64)
	return n
}

// Migration ist eine versionierte Schemamigration einer eigenen Komponente.
type Migration struct {
	Component  string      `json:"component"`
	FromSchema json.Number `json:"from_schema"`
	ToSchema   json.Number `json:"to_schema"`
	Reversible bool        `json:"reversible"`
}

// File ist eine Nutzlastdatei.
type File struct {
	Name   string      `json:"name"`
	Role   string      `json:"role"`
	SHA256 string      `json:"sha256"`
	Size   json.Number `json:"size"`
}

// SizeBytes liefert die geprüfte Größe.
func (f File) SizeBytes() int64 { n, _ := strconv.ParseInt(f.Size.String(), 10, 64); return n }

var (
	commitRe = regexp.MustCompile(`^[0-9a-f]{40}$`)
	sha256Re = regexp.MustCompile(`^[0-9a-f]{64}$`)
	nameRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	uintRe   = regexp.MustCompile(`^(0|[1-9][0-9]{0,18})$`)
	compRe   = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	timeRe   = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$`)
)

// ProgramName liefert den festen Namen des Programmarchivs einer Architektur.
func ProgramName(v version.Version, arch string) string {
	return "familienwoelkchen-" + v.String() + "-linux-" + arch + ".tar.gz"
}

// EtherpadName liefert den festen Namen des Etherpad-Bündels einer Architektur.
func EtherpadName(v version.Version, arch string) string {
	return "familienwoelkchen-" + v.String() + "-etherpad-linux-" + arch + ".tar.gz"
}

// IstManifestDatei meldet Manifest- und Signaturnamen aller Architekturen
// sowie die Signatur des Startskripts (nie Nutzlast).
func IstManifestDatei(n string) bool {
	if n == BootstrapSig {
		return true
	}
	for _, a := range Archs {
		if n == ManifestFuer(a) || n == SignaturFuer(a) {
			return true
		}
	}
	return false
}

// SourceName liefert den festen Namen des Quellarchivs.
func SourceName(v version.Version) string {
	return "familienwoelkchen-" + v.String() + "-source.tar.gz"
}

// Parse dekodiert und validiert verifizierte Manifestbytes.
func Parse(data []byte) (*Manifest, error) {
	var m Manifest
	if err := strictjson.Decode(data, MaxBytes, &m); err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	if err := m.Validate(); err != nil {
		return nil, err
	}
	return &m, nil
}

// Validate prüft alle Felder.
func (m *Manifest) Validate() error {
	if m.Schema != Schema {
		return fmt.Errorf("manifest: Schema %q nicht unterstützt", m.Schema)
	}
	if m.Repository != releasekey.Repository {
		return fmt.Errorf("manifest: Repository %q ist nicht %s", m.Repository, releasekey.Repository)
	}
	if m.Version.IsZero() {
		return errors.New("manifest: Version fehlt")
	}
	if !commitRe.MatchString(m.SourceCommit) {
		return errors.New("manifest: Quellcommit muss eine vollständige Commit-ID sein")
	}
	if m.BuildKind != BuildRelease && m.BuildKind != BuildTestbuild {
		return fmt.Errorf("manifest: Build-Art %q unbekannt", m.BuildKind)
	}
	if _, err := m.Published(); err != nil {
		return err
	}
	if m.Target.OS != "debian" || m.Target.OSVersion != "13" || !ArchBekannt(m.Target.Arch) {
		return fmt.Errorf("manifest: Zielsystem %+v nicht unterstützt", m.Target)
	}
	for _, p := range []string{m.Paths.UpdateFromMinimumVersion, m.Paths.RestoreFromMinimumVersion} {
		if p == "" {
			continue
		}
		v, err := version.Parse(p)
		if err != nil {
			return fmt.Errorf("manifest: Pfadversion: %w", err)
		}
		if version.Less(m.Version, v) {
			return errors.New("manifest: Pfad-Mindestversion liegt über der Freigabeversion")
		}
	}
	if err := m.validatePayload(); err != nil {
		return err
	}
	if err := m.ComponentFrame.Validate(); err != nil {
		return err
	}
	if _, err := strconv.ParseInt(m.Maintenance.RequiredFreeBytes.String(), 10, 64); err != nil || !uintRe.MatchString(m.Maintenance.RequiredFreeBytes.String()) {
		return errors.New("manifest: required_free_bytes ungültig")
	}
	for _, mg := range m.Maintenance.Migrations {
		if !compRe.MatchString(mg.Component) || !uintRe.MatchString(mg.FromSchema.String()) || !uintRe.MatchString(mg.ToSchema.String()) {
			return errors.New("manifest: Migrationsangabe ungültig")
		}
	}
	return nil
}

// Published liefert die Veröffentlichungszeit (nur zur Anzeige).
func (m *Manifest) Published() (time.Time, error) {
	if !timeRe.MatchString(m.PublishedAt) {
		return time.Time{}, errors.New("manifest: published_at muss UTC im Format JJJJ-MM-TTThh:mm:ssZ sein")
	}
	t, err := time.Parse(time.RFC3339, m.PublishedAt)
	if err != nil {
		return time.Time{}, fmt.Errorf("manifest: published_at: %w", err)
	}
	return t, nil
}

func (m *Manifest) validatePayload() error {
	if len(m.Payload) == 0 || len(m.Payload) > MaxPayloadFiles {
		return errors.New("manifest: Anzahl der Nutzlastdateien ungültig")
	}
	seen := map[string]bool{}
	roles := map[string]int{}
	for _, f := range m.Payload {
		if !nameRe.MatchString(f.Name) || f.Name == "." || f.Name == ".." || seen[f.Name] {
			return fmt.Errorf("manifest: Dateiname %q unsicher oder doppelt", f.Name)
		}
		if IstManifestDatei(f.Name) {
			return fmt.Errorf("manifest: %s darf keine Nutzlastdatei sein", f.Name)
		}
		seen[f.Name] = true
		if !sha256Re.MatchString(f.SHA256) {
			return fmt.Errorf("manifest: SHA256 von %s ungültig", f.Name)
		}
		if !uintRe.MatchString(f.Size.String()) {
			return fmt.Errorf("manifest: Größe von %s ungültig", f.Name)
		}
		if n := f.SizeBytes(); n <= 0 || n > MaxFileBytes {
			return fmt.Errorf("manifest: Größe von %s außerhalb der Grenzen", f.Name)
		}
		roles[f.Role]++
		want := ""
		switch f.Role {
		case RoleProgram:
			want = ProgramName(m.Version, m.Target.Arch)
		case RoleBootstrap:
			want = BootstrapName
		case RoleSource:
			want = SourceName(m.Version)
		case RoleSBOM:
			want = SBOMFuer(m.Target.Arch)
		case RoleComponent:
			want = EtherpadName(m.Version, m.Target.Arch)
		case RoleDocument:
			want = f.Name
			found := false
			for _, d := range RequiredDocuments {
				found = found || d == f.Name
			}
			if !found {
				return fmt.Errorf("manifest: Dokument %q nicht vorgesehen", f.Name)
			}
		default:
			return fmt.Errorf("manifest: Rolle %q unbekannt", f.Role)
		}
		if f.Name != want {
			return fmt.Errorf("manifest: %s hat für Rolle %s den falschen Namen", f.Name, f.Role)
		}
	}
	for _, r := range []string{RoleProgram, RoleBootstrap, RoleSource, RoleSBOM} {
		if roles[r] != 1 {
			return fmt.Errorf("manifest: genau eine Datei der Rolle %s erforderlich", r)
		}
	}
	if roles[RoleComponent] > 1 {
		return errors.New("manifest: höchstens eine gebündelte Komponente")
	}
	if roles[RoleDocument] != len(RequiredDocuments) {
		return errors.New("manifest: mitgelieferte Dokumente unvollständig")
	}
	return nil
}

// File liefert den Eintrag einer Rolle (für eindeutige Rollen).
func (m *Manifest) File(role string) (File, bool) {
	for _, f := range m.Payload {
		if f.Role == role {
			return f, true
		}
	}
	return File{}, false
}

// ErrPayload meldet eine fehlende, veränderte oder unsichere Nutzlastdatei.
var ErrPayload = errors.New("manifest: Nutzlastdatei fehlt, ist verändert oder unsicher")

// VerifyPayload prüft jede Nutzlastdatei in dir gegen Größe und SHA256.
// Dateien werden ohne Symlinkfolgen geöffnet, müssen reguläre Dateien sein
// und werden weder ausgeführt noch entpackt.
func (m *Manifest) VerifyPayload(dir string) error {
	for _, f := range m.Payload {
		if err := VerifyFile(filepath.Join(dir, f.Name), f.SizeBytes(), f.SHA256); err != nil {
			return fmt.Errorf("%w: %s: %v", ErrPayload, f.Name, err)
		}
	}
	return nil
}

// VerifyFile prüft eine einzelne Datei.
func VerifyFile(path string, size int64, sha string) error {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	file := os.NewFile(uintptr(fd), path)
	defer file.Close()
	st, err := file.Stat()
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return errors.New("keine reguläre Datei")
	}
	if st.Size() != size {
		return fmt.Errorf("Größe %d statt %d", st.Size(), size)
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(file, size+1))
	if err != nil {
		return err
	}
	if n != size {
		return errors.New("Datei hat sich beim Lesen verändert")
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != sha {
		return errors.New("SHA256 stimmt nicht")
	}
	return nil
}

// Marshal erzeugt die kanonischen Manifestbytes (zwei Leerzeichen Einrückung,
// abschließender Zeilenumbruch). Nur das Releasewerkzeug schreibt Manifeste.
func Marshal(m *Manifest) ([]byte, error) {
	if err := m.Validate(); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(m); err != nil {
		return nil, err
	}
	if buf.Len() > MaxBytes {
		return nil, errors.New("manifest: zu groß")
	}
	return buf.Bytes(), nil
}

// SHA256Hex liefert den Hash der Manifestbytes.
func SHA256Hex(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
