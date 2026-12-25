package main

import (
	"bytes"
	"crypto/sha256"
	"debug/buildinfo"
	"debug/elf"
	"debug/gosym"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/artifactscan"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/componentframe"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/etherpad"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/luecke"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/manifest"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releasekey"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
)

const modulePath = "github.com/diplomendstadium/FamilienWoelkchen"

var (
	commitRe   = regexp.MustCompile(`^[0-9a-f]{40}$`)
	identityRe = regexp.MustCompile(`^[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+$`)
)

// policy ist release/release-policy.json.
type policy struct {
	FreshInstall              bool                 `json:"fresh_install"`
	UpdateFromMinimumVersion  string               `json:"update_from_minimum_version"`
	RestoreFromMinimumVersion string               `json:"restore_from_minimum_version"`
	RequiredFreeBytes         json.Number          `json:"required_free_bytes"`
	CheckpointRequired        bool                 `json:"checkpoint_required"`
	Migrations                []manifest.Migration `json:"migrations"`
}

type prepareOpts struct {
	version, commit, pubKeyPath, gitIdentity, output, remote string
	etherpad, etherpadARM64, karte                           string
	testbuild                                                bool
	testUpdateFrom                                           string
}

func cmdPrepare(args []string, stdout, stderr io.Writer) error {
	var o prepareOpts
	fs := flag.NewFlagSet("prepare", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.version, "version", "", "Produktversion vX.Y")
	fs.StringVar(&o.commit, "commit", "", "vollständige, geprüfte Commit-ID (muss HEAD sein)")
	fs.StringVar(&o.pubKeyPath, "signing-public-key", "", "Public-Key-Datei des Signierschlüssels (.pub)")
	fs.StringVar(&o.gitIdentity, "git-signer-identity", "", "Git-Tagger-Prinzipal für allowed_signers.git")
	fs.StringVar(&o.output, "output", "", "neues, leeres Ausgabeverzeichnis")
	fs.StringVar(&o.etherpad, "etherpad", "", "Etherpad-Bündel für amd64 aus tools/release etherpad (SHA256 wie in release/etherpad.json)")
	fs.StringVar(&o.etherpadARM64, "etherpad-arm64", "", "Etherpad-Bündel für arm64 aus tools/release etherpad --arch arm64")
	fs.StringVar(&o.karte, "karte", "", "Karte für GPS (nur bei der Freigabe, die internal/gps/karte.json nennt)")
	fs.StringVar(&o.remote, "remote", "origin", "Git-Remote für die Prüfung bereits veröffentlichter Tags")
	fs.BoolVar(&o.testbuild, "testbuild", false, "Testbuild mit Testschlüssel bauen (nie veröffentlichen)")
	fs.StringVar(&o.testUpdateFrom, "test-update-from", "", "nur Testbuild: Updatepfad ab dieser Version anbieten")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return errUsage
	}
	if o.version == "" || o.commit == "" || o.pubKeyPath == "" || o.output == "" || o.etherpad == "" || o.etherpadARM64 == "" || (!o.testbuild && o.gitIdentity == "") {
		fmt.Fprintln(stderr, "prepare benötigt --version, --commit, --signing-public-key, --output, --etherpad, --etherpad-arm64 und für Releases --git-signer-identity")
		return errUsage
	}
	brauchtKarte := !o.testbuild && o.version == sollKarte().Freigabe
	if brauchtKarte != (o.karte != "") {
		fmt.Fprintf(stderr, "--karte gehört genau zur Freigabe %s (internal/gps/karte.json)\n", sollKarte().Freigabe)
		return errUsage
	}
	res, err := prepare(o)
	if err != nil {
		return err
	}
	if o.karte != "" {
		if err := karteBeilegen(o.karte, o.output); err != nil {
			return err
		}
	}
	kind := "Releasebuild"
	if o.testbuild {
		kind = "TESTBUILD (nie veröffentlichen)"
	}
	fmt.Fprintf(stdout, "%s %s aus Commit %s vorbereitet in %s\n", kind, o.version, o.commit, o.output)
	fmt.Fprintf(stdout, "Vertrauensanker: %s\n", res.anchor.Fingerprint())
	for _, t := range res.teile {
		fmt.Fprintf(stdout, "\n%s (%s): Manifest-SHA256 %s\nNutzlast:\n", manifest.ManifestFuer(t.arch), t.arch, t.manifestSHA)
		for _, f := range t.manifest.Payload {
			fmt.Fprintf(stdout, "  %-52s %12s  %s\n", f.Name, f.Size, f.SHA256)
		}
	}
	fmt.Fprintln(stdout, "Noch nicht signiert. Prüfe den Fingerprint gegen deinen eigenen Schlüssel, bevor du signierst.")
	return nil
}

type prepared struct {
	teile  []preparedArch
	anchor releasekey.Key
}

// preparedArch ist das vorbereitete Manifest einer Architektur.
type preparedArch struct {
	arch        string
	manifest    *manifest.Manifest
	manifestSHA string
}

// etherpadFuer liefert das Etherpad-Bündel einer Architektur.
func (o prepareOpts) etherpadFuer(arch string) string {
	if arch == manifest.ArchARM64 {
		return o.etherpadARM64
	}
	return o.etherpad
}

func prepare(o prepareOpts) (*prepared, error) {
	repo, err := git(".", "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	repo = strings.TrimSpace(repo)

	// Version und Commit.
	v, err := version.Parse(o.version)
	if err != nil {
		return nil, err
	}
	if !commitRe.MatchString(o.commit) {
		return nil, errors.New("--commit muss eine vollständige 40-stellige Commit-ID sein")
	}
	head, err := git(repo, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(head) != o.commit {
		return nil, fmt.Errorf("--commit %s ist nicht HEAD (%s); nur den geprüften, ausgecheckten Commit vorbereiten", o.commit, strings.TrimSpace(head))
	}
	status, err := git(repo, "status", "--porcelain", "--untracked-files=normal")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(status) != "" {
		return nil, errDirtyRepo
	}

	// Signierschlüssel: nur Public-Key, exakt Release-Schlüssel (Release)
	// bzw. ausdrücklich nicht der Release-Schlüssel (Testbuild).
	pubBytes, err := readLimited(o.pubKeyPath, 8<<10)
	if err != nil {
		return nil, err
	}
	if bytes.Contains(pubBytes, []byte("PRIVATE KEY")) {
		return nil, errors.New("--signing-public-key zeigt auf einen privaten Schlüssel; nur die .pub-Datei angeben")
	}
	anchor, err := releasekey.ParseAuthorizedKey(string(bytes.TrimSpace(pubBytes)))
	if err != nil {
		return nil, err
	}
	buildKind := manifest.BuildRelease
	if o.testbuild {
		buildKind = manifest.BuildTestbuild
		if releasekey.IsRelease(anchor) {
			return nil, errors.New("Testbuilds dürfen nicht mit dem Release-Schlüssel gebaut werden")
		}
	} else {
		if !releasekey.IsRelease(anchor) {
			return nil, fmt.Errorf("Signierschlüssel %s ist nicht der Release-Schlüssel %s", anchor.Fingerprint(), releasekey.ReleaseFingerprint)
		}
		if o.testUpdateFrom != "" {
			return nil, errors.New("--test-update-from ist nur für Testbuilds zulässig")
		}
		if !identityRe.MatchString(o.gitIdentity) {
			return nil, errors.New("--git-signer-identity muss eine E-Mail-artige Kennung ohne Leerzeichen sein")
		}
		if err := checkUnpublished(repo, o.remote, v); err != nil {
			return nil, err
		}
	}

	// Ausgabeverzeichnis: neu oder leer; nichts wird überschrieben.
	if err := prepareOutputDir(o.output); err != nil {
		return nil, err
	}

	work, err := os.MkdirTemp("", "fw-release-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	src := filepath.Join(work, "src")
	if err := extractCommit(repo, o.commit, src); err != nil {
		return nil, err
	}
	ctimeStr, err := git(repo, "show", "-s", "--format=%ct", o.commit)
	if err != nil {
		return nil, err
	}
	ctime, err := strconv.ParseInt(strings.TrimSpace(ctimeStr), 10, 64)
	if err != nil {
		return nil, err
	}
	commitTime := time.Unix(ctime, 0).UTC()

	// Eingaben aus dem Commit.
	var frame componentframe.Frame
	if err := decodeFile(filepath.Join(src, "release", "component-frame.json"), &frame); err != nil {
		return nil, fmt.Errorf("Komponentenrahmen: %w", err)
	}
	if err := frame.Validate(); err != nil {
		return nil, err
	}
	var pol policy
	if err := decodeFile(filepath.Join(src, "release", "release-policy.json"), &pol); err != nil {
		return nil, fmt.Errorf("Freigaberegeln: %w", err)
	}
	if o.testbuild && o.testUpdateFrom != "" {
		pol.UpdateFromMinimumVersion = o.testUpdateFrom
	}
	if !o.testbuild {
		frueher, err := fruehereFreigaben(repo, o.remote, v)
		if err != nil {
			return nil, err
		}
		if err := pruefeUpdatepfad(frueher, pol.UpdateFromMinimumVersion); err != nil {
			return nil, err
		}
	}
	licenses := map[string]string{}
	if err := decodeFile(filepath.Join(src, "release", "go-licenses.json"), &licenses); err != nil {
		return nil, fmt.Errorf("Lizenzliste: %w", err)
	}
	tmpl, err := readLimited(filepath.Join(src, "release", "familienwoelkchen-install.sh.in"), 64<<10)
	if err != nil {
		return nil, err
	}
	docs := map[string][]byte{}
	for _, d := range manifest.RequiredDocuments {
		p := filepath.Join(src, d)
		if d == "RELEASE_NOTES.md" {
			p = filepath.Join(src, "release-notes", v.String()+".md")
		}
		b, err := readLimited(p, 4<<20)
		if err != nil {
			if d == "RELEASE_NOTES.md" && o.testbuild && errors.Is(err, os.ErrNotExist) {
				b = []byte("# FamilienWölkchen " + v.String() + " – TESTBUILD\n\nNur für Testinstanzen. Nie veröffentlichen.\n")
			} else {
				return nil, fmt.Errorf("Dokument %s: %w", d, err)
			}
		}
		docs[d] = b
	}

	// Gemeinsame Teile aller Architekturen.
	gover, err := goVersion()
	if err != nil {
		return nil, err
	}
	tyPakete, err := typagePakete(src)
	if err != nil {
		return nil, err
	}
	kaPakete, err := kartePakete(src)
	if err != nil {
		return nil, err
	}
	tyPakete = append(tyPakete, kaPakete...)
	root := "familienwoelkchen-" + v.String()
	// Quellarchiv des eigenen Codes der exakten Revision.
	srcTar, err := gitBytes(repo, "archive", "--format=tar", "--prefix="+root+"-source/", o.commit)
	if err != nil {
		return nil, err
	}
	srcGz, err := gzipBytes(srcTar)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{manifest.SourceName(v): srcGz}
	for d, b := range docs {
		files[d] = b
	}

	// Je Architektur (SPEC.md 5.6, v2.2): Programm, Etherpad-Bündel, SBOM
	// und ein eigenes Manifest. Das Startskript ist gemeinsam.
	payloads := map[string][]manifest.File{}
	for _, arch := range manifest.Archs {
		// Etherpad-Bündel (gebündelte Fremdkomponente in U1, SPEC.md 18.1).
		epInfo, epPakete, epBytes, err := pruefeEtherpadBuendel(o.etherpadFuer(arch), src, arch)
		if err != nil {
			return nil, err
		}
		bin := filepath.Join(work, "familienwoelkchen-"+arch)
		ld := fmt.Sprintf("-s -w -buildid= -X %s/internal/buildinfo.version=%s -X %s/internal/buildinfo.sourceCommit=%s",
			modulePath, v, modulePath, o.commit)
		var tags []string
		if o.testbuild {
			tags = []string{"fw_testbuild"}
			ld += fmt.Sprintf(" -X '%s/internal/releasekey.testPublicKey=%s'", modulePath, anchor.String())
		}
		if err := goBuild(src, "./cmd/familienwoelkchen", bin, tags, ld, arch); err != nil {
			return nil, err
		}
		binData, err := os.ReadFile(bin)
		if err != nil {
			return nil, err
		}
		sbom, err := makeSBOM(bin, v, o.commit, commitTime, gover, licenses, epInfo, append(append([]etherpad.Paket{}, epPakete...), tyPakete...), arch)
		if err != nil {
			return nil, err
		}
		notices, err := makeNotices(src, bin, licenses)
		if err != nil {
			return nil, err
		}
		bi := artifactscan.BuildInfo{
			Product: "familienwoelkchen", Version: v.String(), SourceCommit: o.commit,
			BuildKind: buildKind, TrustAnchor: anchor.String(), Fingerprint: anchor.Fingerprint(), GoVersion: gover,
		}
		biJSON, _ := json.MarshalIndent(bi, "", "  ")
		var prog bytes.Buffer
		if err := writeTarGz(&prog, []tarEntry{
			{name: root, mode: 0o755, dir: true},
			{name: root + "/bin", mode: 0o755, dir: true},
			{name: root + "/bin/familienwoelkchen", mode: 0o755, data: binData},
			{name: root + "/BUILDINFO.json", mode: 0o644, data: append(biJSON, '\n')},
			{name: root + "/LICENSE", mode: 0o644, data: docs["LICENSE"]},
			{name: root + "/" + NoticesName, mode: 0o644, data: notices},
		}, commitTime); err != nil {
			return nil, err
		}
		files[manifest.ProgramName(v, arch)] = prog.Bytes()
		files[manifest.SBOMFuer(arch)] = sbom
		files[manifest.EtherpadName(v, arch)] = epBytes
		pl := []manifest.File{
			fileEntry(manifest.ProgramName(v, arch), manifest.RoleProgram, prog.Bytes()),
			fileEntry(manifest.SourceName(v), manifest.RoleSource, srcGz),
			fileEntry(manifest.SBOMFuer(arch), manifest.RoleSBOM, sbom),
			fileEntry(manifest.EtherpadName(v, arch), manifest.RoleComponent, epBytes),
		}
		for _, d := range manifest.RequiredDocuments {
			pl = append(pl, fileEntry(d, manifest.RoleDocument, docs[d]))
		}
		payloads[arch] = pl
	}
	boot, err := renderBootstrap(tmpl, v, buildKind, anchor, payloads)
	if err != nil {
		return nil, err
	}
	files[manifest.BootstrapName] = boot

	published := time.Now().UTC()
	if s := os.Getenv("SOURCE_DATE_EPOCH"); s != "" {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil, errors.New("SOURCE_DATE_EPOCH ungültig")
		}
		published = time.Unix(n, 0).UTC()
	}
	if pol.Migrations == nil {
		pol.Migrations = []manifest.Migration{}
	}
	if frame.APTSources == nil {
		frame.APTSources = []componentframe.APTSource{}
	}
	if frame.Downloads == nil {
		frame.Downloads = []componentframe.Download{}
	}
	if frame.Components == nil {
		frame.Components = []componentframe.Component{}
	}
	res := &prepared{anchor: anchor}
	manifeste := map[string][]byte{}
	for _, arch := range manifest.Archs {
		payload := append(payloads[arch], fileEntry(manifest.BootstrapName, manifest.RoleBootstrap, boot))
		sort.Slice(payload, func(i, j int) bool { return payload[i].Name < payload[j].Name })
		m := &manifest.Manifest{
			Schema: manifest.Schema, Repository: releasekey.Repository, Version: v, SourceCommit: o.commit,
			BuildKind: buildKind, PublishedAt: published.Format("2006-01-02T15:04:05Z"),
			Target: manifest.Target{OS: "debian", OSVersion: "13", Arch: arch},
			Paths: manifest.Paths{
				FreshInstall: pol.FreshInstall, UpdateFromMinimumVersion: pol.UpdateFromMinimumVersion,
				RestoreFromMinimumVersion: pol.RestoreFromMinimumVersion,
			},
			Payload: payload, ComponentFrame: frame,
			Maintenance: manifest.Maintenance{RequiredFreeBytes: pol.RequiredFreeBytes, CheckpointRequired: pol.CheckpointRequired, Migrations: pol.Migrations},
		}
		manBytes, err := manifest.Marshal(m)
		if err != nil {
			return nil, err
		}
		if _, err := manifest.Parse(manBytes); err != nil {
			return nil, fmt.Errorf("erzeugtes Manifest (%s) besteht die eigene Prüfung nicht: %w", arch, err)
		}
		manifeste[manifest.ManifestFuer(arch)] = manBytes
		res.teile = append(res.teile, preparedArch{arch: arch, manifest: m, manifestSHA: manifest.SHA256Hex(manBytes)})
	}

	// Schreiben (nie überschreiben).
	for name, b := range files {
		mode := os.FileMode(0o644)
		if name == manifest.BootstrapName {
			mode = 0o755
		}
		if err := writeNew(filepath.Join(o.output, name), b, mode); err != nil {
			return nil, err
		}
	}
	for name, b := range manifeste {
		if err := writeNew(filepath.Join(o.output, name), b, 0o644); err != nil {
			return nil, err
		}
	}
	as := map[string]string{
		"allowed_signers.release":   anchor.AllowedSignersLine(releasekey.Principal, releasekey.ReleaseNamespace),
		"allowed_signers.bootstrap": anchor.AllowedSignersLine(releasekey.Principal, releasekey.BootstrapNamespace),
	}
	if o.gitIdentity != "" {
		as["allowed_signers.git"] = anchor.AllowedSignersLine(o.gitIdentity, "git")
	}
	for name, line := range as {
		if err := writeNew(filepath.Join(o.output, name), []byte(line+"\n"), 0o644); err != nil {
			return nil, err
		}
	}

	// Selbstprüfung am fertigen Artefakt (Testbuild-Trennung, Hashes).
	for _, t := range res.teile {
		if err := t.manifest.VerifyPayload(o.output); err != nil {
			return nil, err
		}
		if err := checkProgramArchive(filepath.Join(o.output, manifest.ProgramName(v, t.arch)), anchor, buildKind, v.String(), o.commit); err != nil {
			return nil, err
		}
	}
	return res, nil
}

func fileEntry(name, role string, b []byte) manifest.File {
	return manifest.File{Name: name, Role: role, SHA256: sha256Hex(b), Size: json.Number(strconv.Itoa(len(b)))}
}

func decodeFile(p string, v any) error {
	b, err := readLimited(p, 256<<10)
	if err != nil {
		return err
	}
	return strictjson.Decode(b, 256<<10, v)
}

func prepareOutputDir(p string) error {
	st, err := os.Lstat(p)
	if errors.Is(err, os.ErrNotExist) {
		return os.MkdirAll(p, 0o755)
	}
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return fmt.Errorf("%s ist kein Verzeichnis", p)
	}
	ents, err := os.ReadDir(p)
	if err != nil {
		return err
	}
	if len(ents) != 0 {
		return fmt.Errorf("Ausgabeverzeichnis %s ist nicht leer; vorhandene Artefakte werden nie überschrieben", p)
	}
	return nil
}

// checkUnpublished verlangt, dass die Version weder lokal noch auf dem
// Remote als Tag existiert. Ist der Remote nicht erreichbar, wird abgebrochen.
func checkUnpublished(repo, remote string, v version.Version) error {
	local, err := git(repo, "tag", "--list", v.String())
	if err != nil {
		return err
	}
	if strings.TrimSpace(local) != "" {
		return fmt.Errorf("Tag %s existiert bereits lokal; veröffentlichte Versionen werden nie neu vorbereitet", v)
	}
	out, err := git(repo, "ls-remote", "--tags", remote, "refs/tags/"+v.String())
	if err != nil {
		return fmt.Errorf("Tags auf %s nicht prüfbar (%v); ohne diese Prüfung keine Vorbereitung", remote, err)
	}
	if strings.TrimSpace(out) != "" {
		return fmt.Errorf("Tag %s existiert bereits auf %s", v, remote)
	}
	return nil
}

// fruehereFreigaben liefert alle Versionstags vX.Y unterhalb von v, lokal und
// auf dem Remote (dort liegen die veröffentlichten Freigaben).
func fruehereFreigaben(repo, remote string, v version.Version) ([]version.Version, error) {
	local, err := git(repo, "tag", "--list", "v*")
	if err != nil {
		return nil, err
	}
	out, err := git(repo, "ls-remote", "--tags", remote, "refs/tags/v*")
	if err != nil {
		return nil, fmt.Errorf("Tags auf %s nicht prüfbar (%v); ohne diese Prüfung keine Vorbereitung", remote, err)
	}
	var namen []string
	namen = append(namen, strings.Fields(local)...)
	for _, z := range strings.Split(out, "\n") {
		if f := strings.Fields(z); len(f) == 2 {
			namen = append(namen, strings.TrimSuffix(strings.TrimPrefix(f[1], "refs/tags/"), "^{}"))
		}
	}
	gesehen := map[string]bool{}
	var vs []version.Version
	for _, n := range namen {
		t, err := version.Parse(n)
		if err != nil || gesehen[t.String()] || !version.Less(t, v) {
			continue
		}
		gesehen[t.String()] = true
		vs = append(vs, t)
	}
	return vs, nil
}

// pruefeUpdatepfad verlangt einen Updatepfad, sobald es frühere Freigaben gibt:
// Ohne update_from_minimum_version lehnen alle laufenden Instanzen die neue
// Freigabe ab (so geschehen bei v1.1). Der Pfad muss außerdem mindestens die
// neueste frühere Freigabe einschließen, sonst könnte keine Instanz updaten.
func pruefeUpdatepfad(frueher []version.Version, ab string) error {
	if len(frueher) == 0 {
		return nil
	}
	neueste := frueher[0]
	for _, f := range frueher[1:] {
		if version.Less(neueste, f) {
			neueste = f
		}
	}
	if ab == "" {
		return fmt.Errorf("release/release-policy.json: update_from_minimum_version fehlt, obwohl es frühere Freigaben gibt (zuletzt %s); laufende Instanzen könnten nicht updaten", neueste)
	}
	min, err := version.Parse(ab)
	if err != nil {
		return fmt.Errorf("release/release-policy.json: update_from_minimum_version: %w", err)
	}
	if version.Less(neueste, min) {
		return fmt.Errorf("release/release-policy.json: Updatepfad erst ab %s, die neueste frühere Freigabe %s könnte nicht updaten", min, neueste)
	}
	return nil
}

func checkProgramArchive(p string, anchor releasekey.Key, buildKind, ver, commit string) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	rep, err := artifactscan.ScanArchive(f)
	if err != nil {
		return err
	}
	return rep.CheckAnchor(anchor, buildKind, ver, commit)
}

// renderBootstrap setzt Version, Anker und Nutzlastliste in die Vorlage ein.
// renderBootstrap setzt Version, Anker und je Architektur Programmname und
// Nutzlastliste (ohne das Startskript selbst) in die Vorlage ein.
func renderBootstrap(tmpl []byte, v version.Version, kind string, anchor releasekey.Key, payloads map[string][]manifest.File) ([]byte, error) {
	ersatz := []string{
		"@@VERSION@@", v.String(),
		"@@BUILD_KIND@@", kind,
		"@@TRUST_ANCHOR@@", anchor.String(),
		"@@TRUST_FINGERPRINT@@", anchor.Fingerprint(),
	}
	for _, arch := range manifest.Archs {
		var lines []string
		program := ""
		for _, f := range payloads[arch] {
			lines = append(lines, fmt.Sprintf("%s %s %s", f.Name, f.Size, f.SHA256))
			if f.Role == manifest.RoleProgram {
				program = f.Name
			}
		}
		if program == "" {
			return nil, fmt.Errorf("Startskript: kein Programm für %s", arch)
		}
		sort.Strings(lines)
		A := strings.ToUpper(arch)
		ersatz = append(ersatz, "@@PROGRAM_"+A+"@@", program, "@@PAYLOAD_"+A+"@@", strings.Join(lines, "\n"))
	}
	r := strings.NewReplacer(ersatz...)
	out := r.Replace(string(tmpl))
	if strings.Contains(out, "@@") {
		return nil, errors.New("Startskriptvorlage enthält unbekannte Platzhalter")
	}
	return []byte(out), nil
}

// makeSBOM erzeugt eine reproduzierbare CycloneDX-1.6-SBOM aus den
// Modulangaben des gebauten Programms.
func makeSBOM(bin string, v version.Version, commit string, t time.Time, gover string, licenses map[string]string, ep etherpad.Info, npm []etherpad.Paket, arch string) ([]byte, error) {
	info, err := buildinfo.ReadFile(bin)
	if err != nil {
		return nil, err
	}
	type lic struct {
		License struct {
			ID string `json:"id"`
		} `json:"license"`
	}
	mkLic := func(id string) []any { var l lic; l.License.ID = id; return []any{l} }
	// npm-Lizenzangaben sind teils SPDX-Ausdrücke: dann als expression.
	npmLic := func(s string) []any {
		if s == "" {
			return []any{map[string]string{"expression": "NOASSERTION"}}
		}
		if strings.ContainsAny(s, " ()") {
			return []any{map[string]string{"expression": s}}
		}
		return mkLic(s)
	}
	type hash struct {
		Alg     string `json:"alg"`
		Content string `json:"content"`
	}
	type prop struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}
	type comp struct {
		Type       string `json:"type"`
		BOMRef     string `json:"bom-ref"`
		Name       string `json:"name"`
		Version    string `json:"version"`
		PURL       string `json:"purl"`
		Licenses   []any  `json:"licenses"`
		Hashes     []hash `json:"hashes,omitempty"`
		Properties []prop `json:"properties,omitempty"`
	}
	// Je Go-Modul die einkompilierten Pakete: Der Lückenabgleich der Instanz
	// erkennt daran Funde in nicht enthaltenen Paketen (SPEC.md 18.5).
	pakete, err := goPakete(bin, info.Deps, info.Main.Path)
	if err != nil {
		return nil, err
	}
	paketProp := func(modul string) []prop {
		if l := pakete[modul]; len(l) > 0 {
			return []prop{{Name: luecke.PaketEigenschaft, Value: strings.Join(l, " ")}}
		}
		return nil
	}
	stdver := strings.TrimPrefix(gover, "go")
	comps := []comp{{Type: "library", BOMRef: "pkg:golang/stdlib@" + stdver, Name: "stdlib", Version: stdver,
		PURL: "pkg:golang/stdlib@" + stdver, Licenses: mkLic("BSD-3-Clause"), Properties: paketProp("stdlib")}}
	for _, d := range info.Deps {
		m := d
		if d.Replace != nil {
			m = d.Replace
		}
		id, ok := licenses[m.Path]
		if !ok {
			return nil, fmt.Errorf("Go-Modul %s hat keinen Eintrag in release/go-licenses.json", m.Path)
		}
		c := comp{Type: "library", BOMRef: "pkg:golang/" + m.Path + "@" + m.Version, Name: m.Path, Version: m.Version,
			PURL: "pkg:golang/" + m.Path + "@" + m.Version, Licenses: mkLic(id), Properties: paketProp(d.Path)}
		if h := goSumToHex(m.Sum); h != "" {
			c.Hashes = []hash{{Alg: "SHA-256", Content: h}}
		}
		comps = append(comps, c)
	}
	sort.Slice(comps[1:], func(i, j int) bool { return comps[1+i].Name < comps[1+j].Name })
	// Etherpad als gebündelte Komponente mit seinen npm-Paketen.
	comps = append(comps, comp{Type: "application", BOMRef: "pkg:github/ether/etherpad-lite@" + ep.Etherpad, Name: "etherpad",
		Version: ep.Etherpad, PURL: "pkg:github/ether/etherpad-lite@" + ep.Etherpad, Licenses: mkLic("Apache-2.0")})
	for _, p := range npm {
		purl := "pkg:npm/" + strings.Replace(p.Name, "@", "%40", 1) + "@" + p.Version
		comps = append(comps, comp{Type: "library", BOMRef: purl, Name: p.Name, Version: p.Version, PURL: purl,
			Licenses: npmLic(p.Lizenz)})
	}
	seed := "familienwoelkchen-sbom:" + v.String() + ":" + commit
	if arch != manifest.ArchAMD64 {
		seed += ":" + arch
	}
	serial := sha256.Sum256([]byte(seed))
	u := serial[:16]
	u[6] = (u[6] & 0x0f) | 0x50
	u[8] = (u[8] & 0x3f) | 0x80
	doc := map[string]any{
		"bomFormat":    "CycloneDX",
		"specVersion":  "1.6",
		"serialNumber": fmt.Sprintf("urn:uuid:%x-%x-%x-%x-%x", u[0:4], u[4:6], u[6:8], u[8:10], u[10:16]),
		"version":      1,
		"metadata": map[string]any{
			"timestamp": t.Format("2006-01-02T15:04:05Z"),
			"tools":     map[string]any{"components": []map[string]string{{"type": "application", "name": "go", "version": gover}}},
			"component": map[string]any{
				"type": "application", "bom-ref": "familienwoelkchen", "name": "familienwoelkchen", "version": v.String(),
				"purl": "pkg:github/diplomendstadium/FamilienWoelkchen@" + v.String(),
				// Eigener Code MIT; das Programm enthält AdGuard urlfilter
				// (GPL-3.0) und steht als Ganzes unter GPL-3.0 (SPEC.md 5.4).
				"licenses":   mkLic("GPL-3.0-only"),
				"properties": []map[string]string{{"name": "familienwoelkchen:source_commit", "value": commit}, {"name": "familienwoelkchen:arch", "value": arch}},
			},
		},
		"components": comps,
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// goSumToHex wandelt einen go.sum-Hash "h1:BASE64" in Hex.
func goSumToHex(s string) string {
	b64 := strings.TrimPrefix(s, "h1:")
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", raw)
}

var paketPfad = regexp.MustCompile(`^[A-Za-z0-9._~/+-]{1,300}$`)

// goPakete liest aus der Funktionstabelle (.gopclntab) des gebauten
// Programms, welche Pakete tatsächlich einkompiliert sind, und ordnet sie den
// Modulen zu (Standardbibliothek als „stdlib“, ohne das eigene Modul).
// Ersetzte Module zählen unter ihrem ursprünglichen Pfad.
func goPakete(bin string, deps []*debug.Module, eigenes string) (map[string][]string, error) {
	f, err := elf.Open(bin)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	pcln, text := f.Section(".gopclntab"), f.Section(".text")
	if pcln == nil || text == nil {
		return nil, errors.New("Programm ohne .gopclntab oder .text")
	}
	daten, err := pcln.Data()
	if err != nil {
		return nil, err
	}
	tab, err := gosym.NewTable(nil, gosym.NewLineTable(daten, text.Addr))
	if err != nil {
		return nil, fmt.Errorf("Funktionstabelle unlesbar: %w", err)
	}
	gesehen := map[string]bool{}
	out := map[string][]string{}
	for _, fn := range tab.Funcs {
		p := fn.PackageName()
		if p == "" || gesehen[p] || !paketPfad.MatchString(p) {
			continue
		}
		gesehen[p] = true
		if p == eigenes || strings.HasPrefix(p, eigenes+"/") {
			continue
		}
		modul := ""
		for _, d := range deps {
			if (p == d.Path || strings.HasPrefix(p, d.Path+"/")) && len(d.Path) > len(modul) {
				modul = d.Path
			}
		}
		if modul == "" {
			if strings.Contains(strings.SplitN(p, "/", 2)[0], ".") {
				continue
			}
			modul = "stdlib"
		}
		out[modul] = append(out[modul], p)
	}
	for _, l := range out {
		sort.Strings(l)
	}
	return out, nil
}
