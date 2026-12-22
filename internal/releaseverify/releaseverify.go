// Package releaseverify ist der einzige Freigabeprüfer der Instanz
// (SPEC.md Abschnitte 5.6, 5.7 und 18.2). Automatisches und manuelles Update,
// Neuinstallation, Reparatur und Restore verwenden denselben Prüfer.
//
// Reihenfolge: Größengrenzen → SSHSIG mit dem eingebauten Vertrauensanker →
// strenges Parsen → Repository/Version/Zielsystem/Build-Art →
// Versionshöchststand → Hash und Größe jeder Nutzlastdatei →
// Programmarchiv als Daten auf Vertrauensanker prüfen. Vorher wird nichts
// ausgeführt, entpackt, installiert oder dauerhaft gespeichert.
//
// Es gibt keine exportierte Möglichkeit, einen anderen Schlüssel zu
// verwenden: New nutzt ausschließlich releasekey.Embedded().
package releaseverify

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/artifactscan"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/manifest"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releasekey"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sshsig"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
)

// OldReleaseAge ist die Grenze für den nicht blockierenden Altershinweis.
const OldReleaseAge = 180 * 24 * time.Hour

// Sichere Fehlercodes (SPEC.md Abschnitt 8.2).
const (
	CodeSignature     = "RELEASE_SIGNATURE_INVALID"
	CodeManifest      = "RELEASE_MANIFEST_INVALID"
	CodeBuildKind     = "RELEASE_BUILD_KIND_MISMATCH"
	CodeDowngrade     = "RELEASE_VERSION_NOT_HIGHER"
	CodeSameVersion   = "RELEASE_SAME_VERSION_OTHER_MANIFEST"
	CodeNoPath        = "RELEASE_PATH_UNSUPPORTED"
	CodePayload       = "RELEASE_PAYLOAD_INVALID"
	CodeTrustAnchor   = "RELEASE_TRUST_ANCHOR_MISMATCH"
	CodeInputTooLarge = "RELEASE_INPUT_TOO_LARGE"
)

// Error trägt einen stabilen Code.
type Error struct {
	Code string
	Err  error
}

func (e *Error) Error() string { return e.Code + ": " + e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }

func fail(code string, err error) error { return &Error{Code: code, Err: err} }

// CodeOf liefert den Code eines Prüffehlers oder "".
func CodeOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// Mode ist der Anwendungsfall.
type Mode int

const (
	// ModeInstall: Neuinstallation (auch Reparatur und Restore auf frischem Server).
	ModeInstall Mode = iota
	// ModeUpdate: U1-Update einer bestehenden Installation.
	ModeUpdate
)

// State ist der transaktionssicher gespeicherte Freigabezustand der Instanz
// (release_state, SPEC.md Abschnitt 21.1). Der Prüfer verändert ihn nicht.
type State struct {
	InstalledVersion        version.Version
	InstalledManifestSHA256 string
	HighestVersion          version.Version
	HighestManifestSHA256   string
}

// Candidate ist eine heruntergeladene oder lokal bereitgestellte Freigabe.
// PayloadDir ist ein privater Stagingbereich mit nicht ausführbaren Daten.
type Candidate struct {
	Manifest   []byte
	Signature  []byte
	PayloadDir string
}

// Result ist eine vollständig authentifizierte Freigabe.
type Result struct {
	Manifest       *manifest.Manifest
	ManifestSHA256 string
	Published      time.Time
	// OldReleaseHint: Freigabe älter als 180 Tage – nur Hinweis, keine Ablehnung.
	OldReleaseHint bool
	// SameAsHighest: identische, bereits authentifizierte Freigabe
	// (idempotente Fortsetzung derselben Transaktion).
	SameAsHighest bool
}

// Verifier prüft Freigaben gegen den eingebauten Vertrauensanker.
type Verifier struct {
	anchor    releasekey.Key
	buildKind string
	now       func() time.Time
}

// New liefert den Prüfer dieses Programms. Der Vertrauensanker ist fest
// eingebaut (Releasebuild: Release-Schlüssel; Testbuild: Testschlüssel).
func New() *Verifier {
	return &Verifier{anchor: releasekey.Embedded(), buildKind: releasekey.BuildKind(), now: time.Now}
}

// Anchor liefert den Vertrauensanker zur Anzeige.
func (v *Verifier) Anchor() releasekey.Key { return v.anchor }

// VerifyManifest prüft nur Signatur, Format und Build-Art eines Manifests.
// Der Updateweg braucht das, um zu erfahren, welche Nutzlastdateien mit
// welcher Größe er laden darf; installiert wird erst nach Verify.
func (v *Verifier) VerifyManifest(ctx context.Context, man, sig []byte) (*manifest.Manifest, error) {
	if len(man) > manifest.MaxBytes {
		return nil, fail(CodeInputTooLarge, errors.New("Manifest größer als 256 KiB"))
	}
	if len(sig) > sshsig.MaxSignatureBytes {
		return nil, fail(CodeInputTooLarge, errors.New("Signaturdatei zu groß"))
	}

	// 1. Signatur mit dem lokal verankerten Schlüssel, Prinzipal und Namespace.
	err := sshsig.Verify(ctx, sshsig.Request{
		AllowedSigners: v.anchor.AllowedSignersLine(releasekey.Principal, releasekey.ReleaseNamespace) + "\n",
		Principal:      releasekey.Principal,
		Namespace:      releasekey.ReleaseNamespace,
		Fingerprint:    v.anchor.Fingerprint(),
		Signature:      sig,
		Message:        man,
	})
	if err != nil {
		return nil, fail(CodeSignature, err)
	}

	// 2. Erst jetzt streng parsen.
	m, err := manifest.Parse(man)
	if err != nil {
		return nil, fail(CodeManifest, err)
	}
	if m.BuildKind != v.buildKind {
		return nil, fail(CodeBuildKind, fmt.Errorf("Freigabe ist %s, dieses Programm ist %s", m.BuildKind, v.buildKind))
	}
	// Jede Architektur hat ihr eigenes Manifest (v2.2); ein fremdes passt nie.
	if m.Target.Arch != manifest.EigeneArch {
		return nil, fail(CodeManifest, fmt.Errorf("Freigabe ist für %s, dieser Server ist %s", m.Target.Arch, manifest.EigeneArch))
	}
	return m, nil
}

// Verify prüft eine Kandidatenfreigabe vollständig.
func (v *Verifier) Verify(ctx context.Context, c Candidate, st State, mode Mode) (*Result, error) {
	m, err := v.VerifyManifest(ctx, c.Manifest, c.Signature)
	if err != nil {
		return nil, err
	}
	sum := manifest.SHA256Hex(c.Manifest)

	// 3. Versionshöchststand: nur numerisch höher; gleiche Version nur mit
	//    identischen Bytes (idempotente Fortsetzung).
	res := &Result{Manifest: m, ManifestSHA256: sum}
	if !st.HighestVersion.IsZero() {
		switch cmp := version.Compare(m.Version, st.HighestVersion); {
		case cmp < 0:
			return nil, fail(CodeDowngrade, fmt.Errorf("%s ist niedriger als die bereits authentifizierte %s", m.Version, st.HighestVersion))
		case cmp == 0 && sum != st.HighestManifestSHA256:
			return nil, fail(CodeSameVersion, fmt.Errorf("%s mit anderem Manifest", m.Version))
		case cmp == 0:
			res.SameAsHighest = true
		}
	}
	switch mode {
	case ModeInstall:
		if !m.Paths.FreshInstall {
			return nil, fail(CodeNoPath, errors.New("Freigabe unterstützt keine Neuinstallation"))
		}
	case ModeUpdate:
		if st.InstalledVersion.IsZero() {
			return nil, fail(CodeNoPath, errors.New("keine installierte Version für ein Update"))
		}
		switch cmp := version.Compare(m.Version, st.InstalledVersion); {
		case cmp < 0:
			return nil, fail(CodeDowngrade, fmt.Errorf("%s ist niedriger als die installierte %s", m.Version, st.InstalledVersion))
		case cmp == 0 && sum != st.InstalledManifestSHA256:
			return nil, fail(CodeSameVersion, fmt.Errorf("%s ist mit anderem Manifest installiert", m.Version))
		case cmp == 0:
			// Identische installierte Freigabe: idempotente Fortsetzung.
		default:
			if m.Paths.UpdateFromMinimumVersion == "" {
				return nil, fail(CodeNoPath, errors.New("Freigabe bietet keinen Updatepfad"))
			}
			if version.Less(st.InstalledVersion, version.MustParse(m.Paths.UpdateFromMinimumVersion)) {
				return nil, fail(CodeNoPath, fmt.Errorf("Update erst ab %s möglich", m.Paths.UpdateFromMinimumVersion))
			}
		}
	default:
		return nil, fail(CodeNoPath, errors.New("unbekannter Anwendungsfall"))
	}

	// 4. Nutzlast: Hash und Größe jeder Datei.
	if err := m.VerifyPayload(c.PayloadDir); err != nil {
		return nil, fail(CodePayload, err)
	}

	// 5. Programmarchiv und Startskript als Daten auf den Vertrauensanker prüfen:
	//    Auch ein signiertes Update darf keinen anderen Schlüssel einführen.
	prog, _ := m.File(manifest.RoleProgram)
	rep, err := scanFile(filepath.Join(c.PayloadDir, prog.Name))
	if err != nil {
		return nil, fail(CodePayload, err)
	}
	if err := rep.CheckAnchor(v.anchor, v.buildKind, m.Version.String(), m.SourceCommit); err != nil {
		return nil, fail(CodeTrustAnchor, err)
	}
	boot, _ := m.File(manifest.RoleBootstrap)
	if err := checkBootstrapAnchor(filepath.Join(c.PayloadDir, boot.Name), v.anchor); err != nil {
		return nil, fail(CodeTrustAnchor, err)
	}

	pub, _ := m.Published()
	res.Published = pub
	res.OldReleaseHint = v.now().Sub(pub) > OldReleaseAge
	return res, nil
}

func openNoFollow(p string) (*os.File, error) {
	fd, err := syscall.Open(p, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), p), nil
}

func scanFile(p string) (*artifactscan.Report, error) {
	f, err := openNoFollow(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return artifactscan.ScanArchive(f)
}

func checkBootstrapAnchor(p string, anchor releasekey.Key) error {
	f, err := openNoFollow(p)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.Size() > 1<<20 {
		return errors.New("Startskript fehlt oder ist zu groß")
	}
	data := make([]byte, st.Size())
	if _, err := f.ReadAt(data, 0); err != nil {
		return err
	}
	keys, _ := artifactscan.ScanBytes(data)
	if len(keys) != 1 || !keys[0].Equal(anchor) {
		return errors.New("Startskript enthält nicht genau den Vertrauensanker")
	}
	return nil
}
