// Package componentframe beschreibt den Komponentenrahmen (SPEC.md
// Abschnitt 18.1): Er ist Teil jeder signierten U1-Freigabe und legt fest,
// was U2-Fremdupdates dürfen – erlaubte Quellen, deren Signaturschlüssel,
// zulässige Hauptversionen und Mindestversionen.
//
// Der Rahmen wird ausschließlich aus dem signierten Manifest gelesen. Ein
// Schlüssel oder eine Quelle aus dem GitHub-Repository, einem Download oder
// einem API-Feld ist nie Teil des Rahmens.
package componentframe

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// Schema ist der Formatbezeichner des Rahmens.
const Schema = "familienwoelkchen-component-frame/1"

// Frame ist der Komponentenrahmen.
type Frame struct {
	Schema     string      `json:"schema"`
	Debian     Debian      `json:"debian"`
	APTSources []APTSource `json:"apt_sources"`
	Downloads  []Download  `json:"downloads"`
	Components []Component `json:"components"`
}

// Debian begrenzt die Debian-Quellen auf trixie, trixie-updates und
// trixie-security mit Debians Archivschlüsseln.
type Debian struct {
	Suites                 []string `json:"suites"`
	ArchiveKeyFingerprints []string `json:"archive_key_fingerprints"`
}

// APTSource ist eine zusätzliche APT-Quelle mit fest zugeordnetem signed-by-Schlüssel.
type APTSource struct {
	ID                     string   `json:"id"`
	URI                    string   `json:"uri"`
	Suites                 []string `json:"suites"`
	Components             []string `json:"components"`
	SigningKeyFingerprints []string `json:"signing_key_fingerprints"`
	Packages               []string `json:"packages"`
}

// archivNamen sind je Quelle die Archivnamen (Feld Suite der Release-Datei),
// unter denen apt die Herkunft eines Pakets meldet, wenn sie vom Codenamen
// abweichen (Prosody: Codename trixie, Suite stable). Sie stehen bewusst im
// Programm und nicht im Manifest: Ältere Versionen lesen das Manifest streng
// und lehnen unbekannte Felder ab, ein neues Feld verhinderte das Update.
var archivNamen = map[string][]string{"prosody": {"stable"}}

// HerkunftsArchive sind die Archivnamen für die Herkunftsprüfung.
func (s APTSource) HerkunftsArchive() []string {
	if a := archivNamen[s.ID]; len(a) > 0 {
		return a
	}
	return s.Suites
}

// EigeneArchive meldet, ob die Quelle eigene Archivnamen hat; apt nennt
// dann ohne Label und Version nur das Archiv.
func (s APTSource) EigeneArchive() bool { return len(archivNamen[s.ID]) > 0 }

// Download ist ein offizieller Upstream-Verteilweg mit eigener Signatur,
// etwa Nextcloud-Server und -Apps.
type Download struct {
	ID                     string   `json:"id"`
	Kind                   string   `json:"kind"`
	BaseURI                string   `json:"base_uri"`
	SigningKeyFingerprints []string `json:"signing_key_fingerprints"`
}

// Component ist eine externe Komponente mit erlaubtem Versionsbereich.
type Component struct {
	Name                 string   `json:"name"`
	Source               string   `json:"source"`
	AllowedMajorVersions []string `json:"allowed_major_versions"`
	MinimumVersion       string   `json:"minimum_version"`
}

// Erlaubte Download-Arten. Jede Art hat in S3/S4 einen festen Prüfadapter.
var downloadKinds = []string{"nextcloud-server", "nextcloud-apps"}

var (
	idRe      = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)
	pkgRe     = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]{0,127}$`)
	suiteRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9./-]{0,63}$`)
	fprRe     = regexp.MustCompile(`^(?:[0-9A-F]{40}|[0-9A-F]{64})$`)
	majorRe   = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})$`)
	dottedRe  = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})(\.(0|[1-9][0-9]{0,8})){0,3}$`)
	debSuites = []string{"trixie", "trixie-updates", "trixie-security"}
)

// Validate prüft den Rahmen vollständig. Ein ungültiger Rahmen macht die
// ganze Freigabe ungültig.
func (f *Frame) Validate() error {
	if f.Schema != Schema {
		return fmt.Errorf("componentframe: Schema %q nicht unterstützt", f.Schema)
	}
	if len(f.Debian.Suites) == 0 {
		return errors.New("componentframe: Debian-Suites fehlen")
	}
	for _, s := range f.Debian.Suites {
		if !slices.Contains(debSuites, s) {
			return fmt.Errorf("componentframe: Debian-Suite %q nicht erlaubt", s)
		}
	}
	if err := uniq("Debian-Suite", f.Debian.Suites); err != nil {
		return err
	}
	if err := fingerprints("Debian", f.Debian.ArchiveKeyFingerprints); err != nil {
		return err
	}

	ids := map[string]bool{}
	for _, s := range f.APTSources {
		if !idRe.MatchString(s.ID) || ids[s.ID] {
			return fmt.Errorf("componentframe: APT-Quellenkennung %q ungültig oder doppelt", s.ID)
		}
		ids[s.ID] = true
		if err := httpsURI(s.URI); err != nil {
			return fmt.Errorf("componentframe: %s: %w", s.ID, err)
		}
		if len(s.Suites) == 0 || len(s.Components) == 0 || len(s.Packages) == 0 {
			return fmt.Errorf("componentframe: %s: Suites, Komponenten und Pakete sind Pflicht", s.ID)
		}
		for _, x := range append(slices.Clone(s.Suites), s.Components...) {
			if !suiteRe.MatchString(x) {
				return fmt.Errorf("componentframe: %s: Suite/Komponente %q ungültig", s.ID, x)
			}
		}
		for _, p := range s.Packages {
			if !pkgRe.MatchString(p) {
				return fmt.Errorf("componentframe: %s: Paketname %q ungültig", s.ID, p)
			}
		}
		if err := fingerprints(s.ID, s.SigningKeyFingerprints); err != nil {
			return err
		}
	}
	for _, d := range f.Downloads {
		if !idRe.MatchString(d.ID) || ids[d.ID] {
			return fmt.Errorf("componentframe: Downloadkennung %q ungültig oder doppelt", d.ID)
		}
		ids[d.ID] = true
		if !slices.Contains(downloadKinds, d.Kind) {
			return fmt.Errorf("componentframe: %s: Downloadart %q unbekannt", d.ID, d.Kind)
		}
		if err := httpsURI(d.BaseURI); err != nil {
			return fmt.Errorf("componentframe: %s: %w", d.ID, err)
		}
		if !strings.HasSuffix(d.BaseURI, "/") {
			return fmt.Errorf("componentframe: %s: base_uri muss mit / enden", d.ID)
		}
		if err := fingerprints(d.ID, d.SigningKeyFingerprints); err != nil {
			return err
		}
	}
	names := map[string]bool{}
	for _, c := range f.Components {
		if !idRe.MatchString(c.Name) || names[c.Name] {
			return fmt.Errorf("componentframe: Komponentenname %q ungültig oder doppelt", c.Name)
		}
		names[c.Name] = true
		if c.Source != "debian" && !ids[c.Source] {
			return fmt.Errorf("componentframe: %s: Quelle %q nicht im Rahmen", c.Name, c.Source)
		}
		if len(c.AllowedMajorVersions) == 0 {
			return fmt.Errorf("componentframe: %s: erlaubte Hauptversionen fehlen", c.Name)
		}
		for _, m := range c.AllowedMajorVersions {
			if !majorRe.MatchString(m) {
				return fmt.Errorf("componentframe: %s: Hauptversion %q ungültig", c.Name, m)
			}
		}
		if err := uniq(c.Name, c.AllowedMajorVersions); err != nil {
			return err
		}
		if !dottedRe.MatchString(c.MinimumVersion) {
			return fmt.Errorf("componentframe: %s: Mindestversion %q ungültig", c.Name, c.MinimumVersion)
		}
		if !slices.Contains(c.AllowedMajorVersions, strings.SplitN(c.MinimumVersion, ".", 2)[0]) {
			return fmt.Errorf("componentframe: %s: Mindestversion liegt außerhalb der erlaubten Hauptversionen", c.Name)
		}
	}
	return nil
}

// Entscheidungsfehler für U2-Kandidaten.
var (
	ErrUnknownComponent = errors.New("componentframe: Komponente nicht im Rahmen")
	ErrWrongSource      = errors.New("componentframe: Quelle nicht für diese Komponente erlaubt")
	ErrMajorOutside     = errors.New("componentframe: Hauptversion außerhalb des Rahmens")
	ErrBelowMinimum     = errors.New("componentframe: Version unter der Mindestversion")
	ErrVersionFormat    = errors.New("componentframe: Versionsformat nicht prüfbar")
	ErrKeyNotInFrame    = errors.New("componentframe: Signaturschlüssel nicht im Rahmen")
)

// CheckDownload entscheidet, ob ein U2-Kandidat einer Komponente mit
// punktgetrennter numerischer Version (etwa Nextcloud 32.0.3) aus der
// Quelle source und mit dem Upstream-Signaturschlüssel keyFingerprint
// zulässig ist. Die eigentliche Signaturprüfung führt der Upstream-Adapter aus.
func (f *Frame) CheckDownload(component, source, version, keyFingerprint string) error {
	var c *Component
	for i := range f.Components {
		if f.Components[i].Name == component {
			c = &f.Components[i]
		}
	}
	if c == nil {
		return ErrUnknownComponent
	}
	if c.Source != source {
		return ErrWrongSource
	}
	var d *Download
	for i := range f.Downloads {
		if f.Downloads[i].ID == source {
			d = &f.Downloads[i]
		}
	}
	if d == nil {
		return ErrWrongSource
	}
	if !slices.Contains(d.SigningKeyFingerprints, keyFingerprint) {
		return ErrKeyNotInFrame
	}
	if !dottedRe.MatchString(version) {
		return ErrVersionFormat
	}
	if !slices.Contains(c.AllowedMajorVersions, strings.SplitN(version, ".", 2)[0]) {
		return ErrMajorOutside
	}
	if compareDotted(version, c.MinimumVersion) < 0 {
		return ErrBelowMinimum
	}
	return nil
}

func compareDotted(a, b string) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for len(as) < len(bs) {
		as = append(as, "0")
	}
	for len(bs) < len(as) {
		bs = append(bs, "0")
	}
	for i := range as {
		if len(as[i]) != len(bs[i]) {
			if len(as[i]) < len(bs[i]) {
				return -1
			}
			return 1
		}
		if c := strings.Compare(as[i], bs[i]); c != 0 {
			return c
		}
	}
	return 0
}

func httpsURI(s string) error {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("URI %q muss eine einfache https-Adresse sein", s)
	}
	return nil
}

func fingerprints(owner string, fs []string) error {
	if len(fs) == 0 {
		return fmt.Errorf("componentframe: %s: Signaturschlüssel-Fingerprints fehlen", owner)
	}
	for _, f := range fs {
		if !fprRe.MatchString(f) {
			return fmt.Errorf("componentframe: %s: Fingerprint %q ungültig (40 oder 64 Hexzeichen, Großbuchstaben)", owner, f)
		}
	}
	return uniq(owner, fs)
}

func uniq(owner string, xs []string) error {
	seen := map[string]bool{}
	for _, x := range xs {
		if seen[x] {
			return fmt.Errorf("componentframe: %s: Eintrag %q doppelt", owner, x)
		}
		seen[x] = true
	}
	return nil
}
