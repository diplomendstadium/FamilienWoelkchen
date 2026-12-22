package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/manifest"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releasekey"
)

const testKeyComment = "familienwoelkchen-testbuild"

// cmdTestkey erzeugt einen Testschlüssel ausschließlich für Testbuilds
// (SPEC.md Abschnitt 5.7). Er ist nie Vertrauensanker einer Produktivinstanz.
func cmdTestkey(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("testkey", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".testkeys", "Verzeichnis für den Testschlüssel (nicht versioniert)")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return errUsage
	}
	if err := os.MkdirAll(*dir, 0o700); err != nil {
		return err
	}
	p := filepath.Join(*dir, "testbuild_ed25519")
	if _, err := os.Lstat(p); err == nil {
		return fmt.Errorf("%s existiert bereits; vorhandene Schlüssel werden nicht überschrieben", p)
	}
	cmd := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", testKeyComment, "-f", p)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("ssh-keygen: %v: %s", err, out)
	}
	pub, err := os.ReadFile(p + ".pub")
	if err != nil {
		return err
	}
	k, err := releasekey.ParseAuthorizedKey(string(pub))
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Testschlüssel erzeugt: %s (%s)\nNur für Testbuilds; nie veröffentlichen.\n", p, k.Fingerprint())
	return nil
}

// cmdSignTest signiert einen Testbuild mit dem Testschlüssel. Releasebuilds
// und der Release-Schlüssel werden abgelehnt: Releases signiert nur der
// Herausgeber selbst (SPEC.md Abschnitt 26).
func cmdSignTest(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("sign-test", flag.ContinueOnError)
	fs.SetOutput(stderr)
	key := fs.String("key", ".testkeys/testbuild_ed25519", "privater Testschlüssel")
	dir := fs.String("dir", "", "vorbereitetes Testbuild-Verzeichnis")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || *dir == "" {
		return errUsage
	}
	pub, err := readLimited(*key+".pub", 8<<10)
	if err != nil {
		return err
	}
	k, err := releasekey.ParseAuthorizedKey(string(bytes.TrimSpace(pub)))
	if err != nil {
		return err
	}
	if releasekey.IsRelease(k) {
		return errors.New("sign-test signiert nie mit dem Release-Schlüssel")
	}
	var m *manifest.Manifest
	ziele := []struct{ file, ns string }{{manifest.BootstrapName, releasekey.BootstrapNamespace}}
	for _, arch := range manifest.Archs {
		manBytes, err := readLimited(filepath.Join(*dir, manifest.ManifestFuer(arch)), manifest.MaxBytes)
		if err != nil {
			return err
		}
		if m, err = manifest.Parse(manBytes); err != nil {
			return err
		}
		if m.BuildKind != manifest.BuildTestbuild || m.Target.Arch != arch {
			return errors.New("sign-test signiert nur Testbuilds mit passender Architektur")
		}
		if err := checkProgramArchive(filepath.Join(*dir, manifest.ProgramName(m.Version, arch)), k, manifest.BuildTestbuild, m.Version.String(), m.SourceCommit); err != nil {
			return err
		}
		ziele = append(ziele, struct{ file, ns string }{manifest.ManifestFuer(arch), releasekey.ReleaseNamespace})
	}
	for _, s := range ziele {
		cmd := exec.Command("ssh-keygen", "-Y", "sign", "-f", *key, "-n", s.ns, filepath.Join(*dir, s.file))
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("ssh-keygen -Y sign %s: %v: %s", s.file, err, out)
		}
	}
	fmt.Fprintf(stdout, "Testbuild %s mit Testschlüssel %s signiert. Nie veröffentlichen.\n", m.Version, k.Fingerprint())
	return nil
}
