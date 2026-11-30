package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/manifest"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releasekey"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sshsig"
)

type verifyOpts struct {
	manifest, signature, allowed, bootAllowed, dir, testPub string
}

func cmdVerify(args []string, stdout, stderr io.Writer) error {
	var o verifyOpts
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.manifest, "manifest", "", "release.json")
	fs.StringVar(&o.signature, "signature", "", "release.json.sig")
	fs.StringVar(&o.allowed, "allowed-signers", "", "allowed_signers.release")
	fs.StringVar(&o.bootAllowed, "bootstrap-allowed-signers", "", "allowed_signers.bootstrap")
	fs.StringVar(&o.dir, "artifact-dir", "", "Verzeichnis mit allen Freigabedateien")
	fs.StringVar(&o.testPub, "testbuild-public-key", "", "nur Testbuild: Public-Key des Testschlüssels")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || o.manifest == "" || o.signature == "" || o.allowed == "" || o.bootAllowed == "" || o.dir == "" {
		fmt.Fprintln(stderr, "verify benötigt --manifest, --signature, --allowed-signers, --bootstrap-allowed-signers und --artifact-dir")
		return errUsage
	}
	m, err := verifyRelease(o, true)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "OK: %s %s (Commit %s) ist vollständig geprüft.\n", m.BuildKind, m.Version, m.SourceCommit)
	fmt.Fprintln(stdout, "Geprüft: SSHSIG von Manifest und Startskript, Namespacetrennung, strenges Manifest, Hash und Größe jeder Nutzlastdatei,")
	fmt.Fprintln(stdout, "eingebettete Werte im Startskript, Vertrauensanker und Testbuild-Markierung im Programmarchiv, vollständige Dateiliste.")
	return nil
}

// verifyRelease prüft ein Freigabeverzeichnis. strictListing verlangt, dass
// es außer den gebundenen Dateien nur die lokalen allowed_signers-Dateien enthält.
func verifyRelease(o verifyOpts, strictListing bool) (*manifest.Manifest, error) {
	anchor := releasekey.Release()
	kind := manifest.BuildRelease
	if o.testPub != "" {
		b, err := readLimited(o.testPub, 8<<10)
		if err != nil {
			return nil, err
		}
		k, err := releasekey.ParseAuthorizedKey(string(bytes.TrimSpace(b)))
		if err != nil {
			return nil, err
		}
		if releasekey.IsRelease(k) {
			return nil, errors.New("--testbuild-public-key darf nicht der Release-Schlüssel sein")
		}
		anchor, kind = k, manifest.BuildTestbuild
	}

	// allowed_signers-Dateien müssen exakt die erwartete Zeile enthalten.
	for _, c := range []struct{ path, ns string }{{o.allowed, releasekey.ReleaseNamespace}, {o.bootAllowed, releasekey.BootstrapNamespace}} {
		b, err := readLimited(c.path, 4<<10)
		if err != nil {
			return nil, err
		}
		want := anchor.AllowedSignersLine(releasekey.Principal, c.ns) + "\n"
		if string(b) != want {
			return nil, fmt.Errorf("%s enthält nicht genau die erwartete Zeile für Namespace %s", c.path, c.ns)
		}
	}

	manBytes, err := readLimited(o.manifest, manifest.MaxBytes)
	if err != nil {
		return nil, err
	}
	sig, err := readLimited(o.signature, sshsig.MaxSignatureBytes)
	if err != nil {
		return nil, fmt.Errorf("Manifestsignatur: %w", err)
	}
	ctx := context.Background()
	req := func(ns string, s, msg []byte) sshsig.Request {
		return sshsig.Request{
			AllowedSigners: anchor.AllowedSignersLine(releasekey.Principal, ns) + "\n",
			Principal:      releasekey.Principal, Namespace: ns, Fingerprint: anchor.Fingerprint(),
			Signature: s, Message: msg,
		}
	}
	if err := sshsig.Verify(ctx, req(releasekey.ReleaseNamespace, sig, manBytes)); err != nil {
		return nil, fmt.Errorf("Manifestsignatur: %w", err)
	}
	m, err := manifest.Parse(manBytes)
	if err != nil {
		return nil, err
	}
	if m.BuildKind != kind {
		return nil, fmt.Errorf("Manifest ist %s, erwartet %s", m.BuildKind, kind)
	}

	bootPath := filepath.Join(o.dir, manifest.BootstrapName)
	boot, err := readLimited(bootPath, 1<<20)
	if err != nil {
		return nil, err
	}
	bootSig, err := readLimited(bootPath+".sig", sshsig.MaxSignatureBytes)
	if err != nil {
		return nil, fmt.Errorf("Startskriptsignatur: %w", err)
	}
	if err := sshsig.Verify(ctx, req(releasekey.BootstrapNamespace, bootSig, boot)); err != nil {
		return nil, fmt.Errorf("Startskriptsignatur: %w", err)
	}
	// Namespacetrennung: Keine der beiden Signaturen gilt im anderen Namespace.
	if sshsig.Verify(ctx, req(releasekey.ReleaseNamespace, bootSig, boot)) == nil ||
		sshsig.Verify(ctx, req(releasekey.BootstrapNamespace, sig, manBytes)) == nil {
		return nil, errors.New("Namespacetrennung verletzt")
	}

	if err := m.VerifyPayload(o.dir); err != nil {
		return nil, err
	}
	if err := checkBootstrapEmbeds(boot, m, anchor); err != nil {
		return nil, err
	}
	if err := checkProgramArchive(filepath.Join(o.dir, manifest.ProgramName(m.Version)), anchor, kind, m.Version.String(), m.SourceCommit); err != nil {
		return nil, err
	}
	if strictListing {
		allowedExtra := map[string]bool{"allowed_signers.release": true, "allowed_signers.bootstrap": true, "allowed_signers.git": true}
		got, err := os.ReadDir(o.dir)
		if err != nil {
			return nil, err
		}
		want := map[string]bool{}
		for _, n := range assetNames(m) {
			want[n] = true
		}
		for _, e := range got {
			if !want[e.Name()] && !allowedExtra[e.Name()] {
				return nil, fmt.Errorf("ungebundene Datei im Freigabeverzeichnis: %s", e.Name())
			}
			delete(want, e.Name())
		}
		if len(want) != 0 {
			return nil, fmt.Errorf("Freigabedateien fehlen: %v", keys(want))
		}
	}
	return m, nil
}

// assetNames ist die vollständige Assetliste: Manifest, Signaturen und genau
// die im Manifest gehashten Nutzlastdateien (SPEC.md Abschnitt 26.2).
func assetNames(m *manifest.Manifest) []string {
	n := []string{manifest.ManifestName, manifest.SignatureName, manifest.BootstrapSig}
	for _, f := range m.Payload {
		n = append(n, f.Name)
	}
	sort.Strings(n)
	return n
}

func keys(m map[string]bool) []string {
	var k []string
	for x := range m {
		k = append(k, x)
	}
	sort.Strings(k)
	return k
}

var shVarRe = regexp.MustCompile(`(?m)^(FW_[A-Z_]+)='([^']*)'$`)

// checkBootstrapEmbeds prüft, dass das Startskript genau Version, Anker und
// Nutzlastliste des Manifests enthält.
func checkBootstrapEmbeds(boot []byte, m *manifest.Manifest, anchor releasekey.Key) error {
	vars := map[string]string{}
	for _, mm := range shVarRe.FindAllSubmatch(boot, -1) {
		if _, dup := vars[string(mm[1])]; dup {
			return fmt.Errorf("Startskript setzt %s mehrfach", mm[1])
		}
		vars[string(mm[1])] = string(mm[2])
	}
	want := map[string]string{
		"FW_VERSION":             m.Version.String(),
		"FW_BUILD_KIND":          m.BuildKind,
		"FW_REPOSITORY":          releasekey.Repository,
		"FW_TRUST_ANCHOR":        anchor.String(),
		"FW_TRUST_FINGERPRINT":   anchor.Fingerprint(),
		"FW_RELEASE_FINGERPRINT": releasekey.ReleaseFingerprint,
		"FW_PROGRAM":             manifest.ProgramName(m.Version),
	}
	for k, v := range want {
		if vars[k] != v {
			return fmt.Errorf("Startskript: %s ist %q statt %q", k, vars[k], v)
		}
	}
	var lines []string
	for _, f := range m.Payload {
		if f.Role != manifest.RoleBootstrap {
			lines = append(lines, fmt.Sprintf("%s %s %s", f.Name, f.Size, f.SHA256))
		}
	}
	sort.Strings(lines)
	var got []string
	for _, l := range strings.Split(strings.TrimSpace(vars["FW_PAYLOAD"]), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			got = append(got, l)
		}
	}
	if strings.Join(got, "\n") != strings.Join(lines, "\n") {
		return errors.New("Startskript: eingebettete Nutzlastliste weicht vom Manifest ab")
	}
	return nil
}

// cmdVerifyPublished lädt die Dateien eines GitHub-Releases oder -Drafts als
// Daten herunter und vergleicht sie Byte für Byte mit den lokal geprüften.
func cmdVerifyPublished(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("verify-published", flag.ContinueOnError)
	fs.SetOutput(stderr)
	repo := fs.String("repo", "", "GitHub-Repository")
	ver := fs.String("version", "", "Version vX.Y")
	man := fs.String("manifest", "", "lokal geprüftes release.json")
	allowed := fs.String("allowed-signers", "", "allowed_signers.release")
	draft := fs.Bool("include-draft", false, "auch einen noch nicht veröffentlichten Draft prüfen")
	remote := fs.String("remote", "origin", "Git-Remote für die Tagprüfung")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || *repo == "" || *ver == "" || *man == "" || *allowed == "" {
		fmt.Fprintln(stderr, "verify-published benötigt --repo, --version, --manifest und --allowed-signers")
		return errUsage
	}
	msg, err := verifyPublished(publishedOpts{repo: *repo, version: *ver, manifest: *man, allowed: *allowed, includeDraft: *draft, remote: *remote})
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, msg)
	return nil
}

type publishedOpts struct {
	repo, version, manifest, allowed, remote string
	includeDraft                             bool
	testPub                                  string // nur Tests: Testbuild-Anker
}

func verifyPublished(p publishedOpts) (string, error) {
	repo, ver, man, allowed, draft, remote := &p.repo, &p.version, &p.manifest, &p.allowed, &p.includeDraft, &p.remote
	if *repo != releasekey.Repository {
		return "", fmt.Errorf("Repository muss %s sein", releasekey.Repository)
	}
	localDir := filepath.Dir(*man)
	o := verifyOpts{manifest: *man, signature: filepath.Join(localDir, manifest.SignatureName), allowed: *allowed,
		bootAllowed: filepath.Join(localDir, "allowed_signers.bootstrap"), dir: localDir, testPub: p.testPub}
	m, err := verifyRelease(o, true)
	if err != nil {
		return "", fmt.Errorf("lokale Dateien: %w", err)
	}
	if m.Version.String() != *ver {
		return "", fmt.Errorf("lokales Manifest ist %s, nicht %s", m.Version, *ver)
	}

	// Releasezustand bei GitHub.
	view, err := runGH("release", "view", *ver, "--repo", *repo, "--json", "isDraft,tagName,assets", "--jq",
		`[.isDraft, .tagName, (.assets|map(.name)|sort|join(","))]|@tsv`)
	if err != nil {
		return "", err
	}
	f := strings.Split(strings.TrimSpace(view), "\t")
	if len(f) != 3 || f[1] != *ver {
		return "", errors.New("GitHub-Release nicht eindeutig lesbar")
	}
	if f[0] == "true" && !*draft {
		return "", errors.New("Release ist noch ein Draft; mit --include-draft prüfen")
	}
	if f[2] != strings.Join(assetNames(m), ",") {
		return "", fmt.Errorf("GitHub-Assets weichen von der gebundenen Liste ab:\n  GitHub:   %s\n  erwartet: %s", f[2], strings.Join(assetNames(m), ","))
	}

	// Tag muss auf den Quellcommit zeigen.
	tags, err := git(".", "ls-remote", "--tags", *remote, "refs/tags/"+*ver+"^{}")
	if err != nil {
		return "", err
	}
	if fields := strings.Fields(tags); len(fields) < 1 || fields[0] != m.SourceCommit {
		return "", fmt.Errorf("Tag %s auf %s zeigt nicht auf %s", *ver, *remote, m.SourceCommit)
	}

	dl, err := os.MkdirTemp("", "fw-published-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dl)
	if _, err := runGH("release", "download", *ver, "--repo", *repo, "--dir", dl); err != nil {
		return "", err
	}
	for _, n := range assetNames(m) {
		a, err := readLimited(filepath.Join(localDir, n), manifest.MaxFileBytes)
		if err != nil {
			return "", err
		}
		b, err := readLimited(filepath.Join(dl, n), manifest.MaxFileBytes)
		if err != nil {
			return "", fmt.Errorf("heruntergeladene Datei %s: %w", n, err)
		}
		if !bytes.Equal(a, b) {
			return "", fmt.Errorf("heruntergeladene Datei %s weicht von der lokal geprüften ab", n)
		}
	}
	ents, _ := os.ReadDir(dl)
	if len(ents) != len(assetNames(m)) {
		return "", errors.New("Download enthält zusätzliche Dateien")
	}
	// Dieselbe vollständige Prüfung auf den heruntergeladenen Bytes.
	for _, n := range []string{"allowed_signers.release", "allowed_signers.bootstrap"} {
		b, _ := readLimited(filepath.Join(localDir, n), 4<<10)
		if err := writeNew(filepath.Join(dl, n), b, 0o644); err != nil {
			return "", err
		}
	}
	if _, err := verifyRelease(verifyOpts{manifest: filepath.Join(dl, manifest.ManifestName), signature: filepath.Join(dl, manifest.SignatureName),
		allowed: filepath.Join(dl, "allowed_signers.release"), bootAllowed: filepath.Join(dl, "allowed_signers.bootstrap"), dir: dl, testPub: p.testPub}, true); err != nil {
		return "", fmt.Errorf("heruntergeladene Dateien: %w", err)
	}
	state := "veröffentlicht"
	if f[0] == "true" {
		state = "Draft"
	}
	return fmt.Sprintf("OK: GitHub-%s %s enthält genau die lokal geprüften Dateien; Tag zeigt auf %s.", state, *ver, m.SourceCommit), nil
}

// GH ist das GitHub-CLI (in Tests ersetzbar).
var GH = "gh"

func runGH(args ...string) (string, error) {
	cmd := exec.Command(GH, args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("gh %s: %v: %s", args[0]+" "+args[1], err, strings.TrimSpace(errb.String()))
	}
	return out.String(), nil
}
