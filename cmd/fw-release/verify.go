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

// verifyOpts: Die Manifeste und ihre Signaturen liegen unter festen Namen je
// Architektur im Freigabeverzeichnis (release.json, release-arm64.json, …).
type verifyOpts struct {
	allowed, bootAllowed, dir, testPub string
}

func cmdVerify(args []string, stdout, stderr io.Writer) error {
	var o verifyOpts
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.allowed, "allowed-signers", "", "allowed_signers.release")
	fs.StringVar(&o.bootAllowed, "bootstrap-allowed-signers", "", "allowed_signers.bootstrap")
	fs.StringVar(&o.dir, "artifact-dir", "", "Verzeichnis mit allen Freigabedateien")
	fs.StringVar(&o.testPub, "testbuild-public-key", "", "nur Testbuild: Public-Key des Testschlüssels")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || o.allowed == "" || o.bootAllowed == "" || o.dir == "" {
		fmt.Fprintln(stderr, "verify benötigt --allowed-signers, --bootstrap-allowed-signers und --artifact-dir")
		return errUsage
	}
	ms, err := verifyRelease(o, true)
	if err != nil {
		return err
	}
	m := ms[0]
	fmt.Fprintf(stdout, "OK: %s %s (Commit %s) ist für %s vollständig geprüft.\n", m.BuildKind, m.Version, m.SourceCommit, strings.Join(manifest.Archs, " und "))
	fmt.Fprintln(stdout, "Geprüft: SSHSIG aller Manifeste und des Startskripts, Namespacetrennung, strenges Manifest, Hash und Größe jeder Nutzlastdatei,")
	fmt.Fprintln(stdout, "eingebettete Werte im Startskript, Vertrauensanker und Testbuild-Markierung im Programmarchiv, vollständige Dateiliste.")
	return nil
}

// verifyRelease prüft ein Freigabeverzeichnis. strictListing verlangt, dass
// es außer den gebundenen Dateien nur die lokalen allowed_signers-Dateien enthält.
func verifyRelease(o verifyOpts, strictListing bool) ([]*manifest.Manifest, error) {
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

	ctx := context.Background()
	req := func(ns string, s, msg []byte) sshsig.Request {
		return sshsig.Request{
			AllowedSigners: anchor.AllowedSignersLine(releasekey.Principal, ns) + "\n",
			Principal:      releasekey.Principal, Namespace: ns, Fingerprint: anchor.Fingerprint(),
			Signature: s, Message: msg,
		}
	}
	// Ein Manifest je Architektur (SPEC.md 5.6, v2.2), alle zur selben
	// Version, Revision und Build-Art.
	var ms []*manifest.Manifest
	var sigs, mans [][]byte
	for _, arch := range manifest.Archs {
		manBytes, err := readLimited(filepath.Join(o.dir, manifest.ManifestFuer(arch)), manifest.MaxBytes)
		if err != nil {
			return nil, err
		}
		sig, err := readLimited(filepath.Join(o.dir, manifest.SignaturFuer(arch)), sshsig.MaxSignatureBytes)
		if err != nil {
			return nil, fmt.Errorf("Manifestsignatur (%s): %w", arch, err)
		}
		if err := sshsig.Verify(ctx, req(releasekey.ReleaseNamespace, sig, manBytes)); err != nil {
			return nil, fmt.Errorf("Manifestsignatur (%s): %w", arch, err)
		}
		m, err := manifest.Parse(manBytes)
		if err != nil {
			return nil, err
		}
		if m.BuildKind != kind {
			return nil, fmt.Errorf("Manifest ist %s, erwartet %s", m.BuildKind, kind)
		}
		if m.Target.Arch != arch {
			return nil, fmt.Errorf("%s nennt die Architektur %s", manifest.ManifestFuer(arch), m.Target.Arch)
		}
		if len(ms) > 0 && (m.Version != ms[0].Version || m.SourceCommit != ms[0].SourceCommit) {
			return nil, errors.New("Manifeste der Architekturen nennen verschiedene Versionen oder Revisionen")
		}
		ms, sigs, mans = append(ms, m), append(sigs, sig), append(mans, manBytes)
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
	// Namespacetrennung: Keine Signatur gilt im anderen Namespace.
	if sshsig.Verify(ctx, req(releasekey.ReleaseNamespace, bootSig, boot)) == nil {
		return nil, errors.New("Namespacetrennung verletzt")
	}
	for i := range ms {
		if sshsig.Verify(ctx, req(releasekey.BootstrapNamespace, sigs[i], mans[i])) == nil {
			return nil, errors.New("Namespacetrennung verletzt")
		}
	}

	for _, m := range ms {
		if err := m.VerifyPayload(o.dir); err != nil {
			return nil, err
		}
		if err := checkProgramArchive(filepath.Join(o.dir, manifest.ProgramName(m.Version, m.Target.Arch)), anchor, kind, m.Version.String(), m.SourceCommit); err != nil {
			return nil, err
		}
	}
	if err := checkBootstrapEmbeds(boot, ms, anchor); err != nil {
		return nil, err
	}
	if strictListing {
		allowedExtra := map[string]bool{"allowed_signers.release": true, "allowed_signers.bootstrap": true, "allowed_signers.git": true}
		got, err := os.ReadDir(o.dir)
		if err != nil {
			return nil, err
		}
		want := map[string]bool{}
		for _, n := range assetNames(ms) {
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
		if n, ok := karteDatei(ms[0]); ok {
			if err := kartePruefen(filepath.Join(o.dir, n)); err != nil {
				return nil, err
			}
		}
	}
	return ms, nil
}

// assetNames ist die vollständige Assetliste: die Manifeste aller
// Architekturen, die Signaturen und genau die in den Manifesten gehashten
// Nutzlastdateien (SPEC.md Abschnitt 26.2).
func assetNames(ms []*manifest.Manifest) []string {
	set := map[string]bool{manifest.BootstrapSig: true}
	for _, m := range ms {
		set[manifest.ManifestFuer(m.Target.Arch)] = true
		set[manifest.SignaturFuer(m.Target.Arch)] = true
		for _, f := range m.Payload {
			set[f.Name] = true
		}
		if n, ok := karteDatei(m); ok {
			set[n] = true
		}
	}
	return keys(set)
}

func keys(m map[string]bool) []string {
	var k []string
	for x := range m {
		k = append(k, x)
	}
	sort.Strings(k)
	return k
}

var shVarRe = regexp.MustCompile(`(?m)^(FW_[A-Z0-9_]+)='([^']*)'$`)

// checkBootstrapEmbeds prüft, dass das Startskript genau Version, Anker und
// je Architektur Programmname und Nutzlastliste des Manifests enthält.
func checkBootstrapEmbeds(boot []byte, ms []*manifest.Manifest, anchor releasekey.Key) error {
	vars := map[string]string{}
	for _, mm := range shVarRe.FindAllSubmatch(boot, -1) {
		if _, dup := vars[string(mm[1])]; dup {
			return fmt.Errorf("Startskript setzt %s mehrfach", mm[1])
		}
		vars[string(mm[1])] = string(mm[2])
	}
	want := map[string]string{
		"FW_VERSION":             ms[0].Version.String(),
		"FW_BUILD_KIND":          ms[0].BuildKind,
		"FW_REPOSITORY":          releasekey.Repository,
		"FW_TRUST_ANCHOR":        anchor.String(),
		"FW_TRUST_FINGERPRINT":   anchor.Fingerprint(),
		"FW_RELEASE_FINGERPRINT": releasekey.ReleaseFingerprint,
	}
	for _, m := range ms {
		A := strings.ToUpper(m.Target.Arch)
		want["FW_PROGRAM_"+A] = manifest.ProgramName(m.Version, m.Target.Arch)
	}
	for k, v := range want {
		if vars[k] != v {
			return fmt.Errorf("Startskript: %s ist %q statt %q", k, vars[k], v)
		}
	}
	for _, m := range ms {
		A := strings.ToUpper(m.Target.Arch)
		var lines []string
		for _, f := range m.Payload {
			if f.Role != manifest.RoleBootstrap {
				lines = append(lines, fmt.Sprintf("%s %s %s", f.Name, f.Size, f.SHA256))
			}
		}
		sort.Strings(lines)
		var got []string
		for _, l := range strings.Split(strings.TrimSpace(vars["FW_PAYLOAD_"+A]), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				got = append(got, l)
			}
		}
		if strings.Join(got, "\n") != strings.Join(lines, "\n") {
			return fmt.Errorf("Startskript: eingebettete Nutzlastliste für %s weicht vom Manifest ab", m.Target.Arch)
		}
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
	man := fs.String("manifest", "", "lokal geprüftes release.json (die Manifeste der übrigen Architekturen liegen daneben)")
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
	o := verifyOpts{allowed: *allowed, bootAllowed: filepath.Join(localDir, "allowed_signers.bootstrap"), dir: localDir, testPub: p.testPub}
	ms, err := verifyRelease(o, true)
	if err != nil {
		return "", fmt.Errorf("lokale Dateien: %w", err)
	}
	m := ms[0]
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
	if f[2] != strings.Join(assetNames(ms), ",") {
		return "", fmt.Errorf("GitHub-Assets weichen von der gebundenen Liste ab:\n  GitHub:   %s\n  erwartet: %s", f[2], strings.Join(assetNames(ms), ","))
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
	for _, n := range assetNames(ms) {
		// Die Karte prüft verifyRelease unten an ihrem Prüfwert, ohne sie
		// zweimal in den Speicher zu laden.
		if k, ok := karteDatei(m); ok && n == k {
			continue
		}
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
	if len(ents) != len(assetNames(ms)) {
		return "", errors.New("Download enthält zusätzliche Dateien")
	}
	// Dieselbe vollständige Prüfung auf den heruntergeladenen Bytes.
	for _, n := range []string{"allowed_signers.release", "allowed_signers.bootstrap"} {
		b, _ := readLimited(filepath.Join(localDir, n), 4<<10)
		if err := writeNew(filepath.Join(dl, n), b, 0o644); err != nil {
			return "", err
		}
	}
	if _, err := verifyRelease(verifyOpts{allowed: filepath.Join(dl, "allowed_signers.release"), bootAllowed: filepath.Join(dl, "allowed_signers.bootstrap"), dir: dl, testPub: p.testPub}, true); err != nil {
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
