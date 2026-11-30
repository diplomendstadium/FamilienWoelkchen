package componentframe

import (
	"errors"
	"testing"
)

func good() Frame {
	return Frame{
		Schema: Schema,
		Debian: Debian{Suites: []string{"trixie", "trixie-updates", "trixie-security"}, ArchiveKeyFingerprints: []string{"2222222222222222222222222222222222222222"}},
		APTSources: []APTSource{{ID: "tor", URI: "https://example.invalid/tor", Suites: []string{"trixie"}, Components: []string{"main"},
			SigningKeyFingerprints: []string{"3333333333333333333333333333333333333333"}, Packages: []string{"tor"}}},
		Downloads: []Download{{ID: "nextcloud-server", Kind: "nextcloud-server", BaseURI: "https://example.invalid/releases/",
			SigningKeyFingerprints: []string{"1111111111111111111111111111111111111111"}}},
		Components: []Component{{Name: "nextcloud", Source: "nextcloud-server", AllowedMajorVersions: []string{"32"}, MinimumVersion: "32.0.2"}},
	}
}

func TestValidate(t *testing.T) {
	f := good()
	if err := f.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := map[string]func(*Frame){
		"Schema":                 func(f *Frame) { f.Schema = "x" },
		"forky":                  func(f *Frame) { f.Debian.Suites = append(f.Debian.Suites, "forky") },
		"sid":                    func(f *Frame) { f.Debian.Suites = []string{"sid"} },
		"ohne Debianschlüssel":   func(f *Frame) { f.Debian.ArchiveKeyFingerprints = nil },
		"Kurzfingerprint":        func(f *Frame) { f.Debian.ArchiveKeyFingerprints = []string{"A724937A"} },
		"Kleinbuchstaben":        func(f *Frame) { f.Debian.ArchiveKeyFingerprints = []string{"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"} },
		"http-Quelle":            func(f *Frame) { f.APTSources[0].URI = "http://example.invalid/tor" },
		"Quelle mit Nutzer":      func(f *Frame) { f.APTSources[0].URI = "https://u:p@example.invalid/" },
		"APT ohne signed-by":     func(f *Frame) { f.APTSources[0].SigningKeyFingerprints = nil },
		"APT ohne Pakete":        func(f *Frame) { f.APTSources[0].Packages = nil },
		"doppelte ID":            func(f *Frame) { f.Downloads[0].ID = "tor" },
		"unbekannte Art":         func(f *Frame) { f.Downloads[0].Kind = "curl-pipe-sh" },
		"base_uri ohne /":        func(f *Frame) { f.Downloads[0].BaseURI = "https://example.invalid/x" },
		"Komponente ohne Quelle": func(f *Frame) { f.Components[0].Source = "github" },
		"ohne Hauptversion":      func(f *Frame) { f.Components[0].AllowedMajorVersions = nil },
		"Minimum außerhalb":      func(f *Frame) { f.Components[0].MinimumVersion = "31.0.0" },
		"Minimum Format":         func(f *Frame) { f.Components[0].MinimumVersion = "32.0.0-rc1" },
	}
	for name, mut := range bad {
		f := good()
		mut(&f)
		if err := f.Validate(); err == nil {
			t.Errorf("%s: hätte abgelehnt werden müssen", name)
		}
	}
}

// U2 nur innerhalb des signierten Rahmens: Eine neue Hauptversion oder ein
// fremder Upstream-Schlüssel (etwa aus einem manipulierten Repository)
// erfordern eine neue signierte U1-Freigabe.
func TestCheckDownload(t *testing.T) {
	f := good()
	key := "1111111111111111111111111111111111111111"
	if err := f.CheckDownload("nextcloud", "nextcloud-server", "32.0.10", key); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		comp, src, ver, key string
		want                error
	}{
		"neue Hauptversion": {"nextcloud", "nextcloud-server", "33.0.0", key, ErrMajorOutside},
		"unter Minimum":     {"nextcloud", "nextcloud-server", "32.0.1", key, ErrBelowMinimum},
		"fremder Schlüssel": {"nextcloud", "nextcloud-server", "32.0.3", "4444444444444444444444444444444444444444", ErrKeyNotInFrame},
		"fremde Quelle":     {"nextcloud", "tor", "32.0.3", key, ErrWrongSource},
		"unbekannt":         {"etherpad", "nextcloud-server", "2.0.0", key, ErrUnknownComponent},
		"Format":            {"nextcloud", "nextcloud-server", "32.0.3beta", key, ErrVersionFormat},
	} {
		if err := f.CheckDownload(c.comp, c.src, c.ver, c.key); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, erwartet %v", name, err, c.want)
		}
	}
	if compareDotted("32.0.10", "32.0.9") <= 0 || compareDotted("32.1", "32.0.9") <= 0 || compareDotted("32.0", "32.0.0") != 0 {
		t.Fatal("numerischer Vergleich falsch")
	}
}
