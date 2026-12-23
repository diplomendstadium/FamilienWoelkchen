package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/etherpad"
)

// etherpadPin ist release/etherpad.json: die festgelegte Etherpad-Quelle und
// der erwartete SHA256 des reproduzierbaren Bündels.
type etherpadPin struct {
	Version      string `json:"version"`
	Repository   string `json:"repository"`
	Tag          string `json:"tag"`
	Commit       string `json:"commit"`
	PNPM         string `json:"pnpm"`
	NodeMajor    string `json:"node_major"`
	BundleSHA256 string `json:"bundle_sha256"`
	// BundleSHA256ARM64 ist der SHA256 des arm64-Bündels (v2.2); es
	// unterscheidet sich nur in den nativen Paketen (rusty-store-kv, esbuild).
	BundleSHA256ARM64 string `json:"bundle_sha256_arm64"`
}

// summeFuer liefert den gepinnten SHA256 des Bündels einer Architektur.
func (p etherpadPin) summeFuer(arch string) string {
	if arch == "arm64" {
		return p.BundleSHA256ARM64
	}
	return p.BundleSHA256
}

func (p *etherpadPin) setzeSumme(arch, sum string) {
	if arch == "arm64" {
		p.BundleSHA256ARM64 = sum
	} else {
		p.BundleSHA256 = sum
	}
}

// nodeCPU ist der Node.js-Name einer Architektur (für pnpm --cpu).
var nodeCPU = map[string]string{"amd64": "x64", "arm64": "arm64"}

// nativFremd meldet ein npm-Paket mit nativem Code einer anderen
// Architektur als arch (Namensmuster der Plattformpakete, etwa
// rusty-store-kv-linux-x64-gnu oder @esbuild/linux-arm64).
func nativFremd(name, arch string) bool {
	for a, cpu := range nodeCPU {
		if a == arch {
			continue
		}
		for _, muster := range []string{"-linux-" + cpu, "/linux-" + cpu} {
			if strings.HasSuffix(name, muster) || strings.Contains(name, muster+"-") {
				return true
			}
		}
	}
	return false
}

var semverRe = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

func (p etherpadPin) validate() error {
	if !semverRe.MatchString(p.Version) || p.Tag != "v"+p.Version || !commitRe.MatchString(p.Commit) ||
		!semverRe.MatchString(p.PNPM) || p.NodeMajor == "" || !strings.HasPrefix(p.Repository, "https://github.com/") {
		return errors.New("release/etherpad.json unvollständig oder ungültig")
	}
	for _, x := range []string{p.BundleSHA256, p.BundleSHA256ARM64} {
		if x != "" && !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(x) {
			return errors.New("release/etherpad.json: bundle_sha256 oder bundle_sha256_arm64 ungültig")
		}
	}
	return nil
}

// Entfernte Teile des Upstream-Baums: Dokumentation, Tests, Paketierung und
// Zustandsdateien von pnpm mit Zeitstempeln (Reproduzierbarkeit).
var etherpadEntfernen = []string{".git", ".github", "doc", "docs", "src/tests", "packaging", "snap",
	"Dockerfile", "docker-compose.yml", "docker-compose.dev.yml", "settings.json.docker", "local_plugins"}

var pnpmZustand = regexp.MustCompile(`^(\.modules\.yaml|\.pnpm-workspace-state.*|\.pnpm-task-run-state.*)$`)

func cmdEtherpad(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("etherpad", flag.ContinueOnError)
	fs.SetOutput(stderr)
	out := fs.String("output", "", "Zieldatei des Bündels (neu)")
	pinNeu := fs.Bool("pin-aktualisieren", false, "bundle_sha256 (bzw. bundle_sha256_arm64) in release/etherpad.json auf das Ergebnis setzen")
	arch := fs.String("arch", "amd64", "Architektur des Bündels: amd64 oder arm64")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || *out == "" || nodeCPU[*arch] == "" {
		fmt.Fprintln(stderr, "etherpad benötigt --output DATEI und --arch amd64|arm64")
		return errUsage
	}
	repo, err := git(".", "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	repo = strings.TrimSpace(repo)
	pinPfad := filepath.Join(repo, "release", "etherpad.json")
	var pin etherpadPin
	if err := decodeFile(pinPfad, &pin); err != nil {
		return err
	}
	if err := pin.validate(); err != nil {
		return err
	}
	// Das Plugin stammt aus HEAD; Änderungen im Arbeitsbaum zählen nicht.
	if st, err := git(repo, "status", "--porcelain", "--", "etherpad"); err != nil || strings.TrimSpace(st) != "" {
		return errors.New("etherpad/ hat nicht committete Änderungen; das Bündel nimmt das Plugin aus HEAD")
	}
	if _, err := os.Lstat(*out); err == nil {
		return fmt.Errorf("%s besteht bereits", *out)
	}
	sum, info, err := baueEtherpad(repo, pin, *out, *arch, stdout)
	if err != nil {
		os.Remove(*out)
		return err
	}
	fmt.Fprintf(stdout, "Etherpad-Bündel %s (%s): Etherpad %s, Plugin %s, %d npm-Pakete\nSHA256 %s\n", *out, *arch, info.Etherpad, info.PluginVersion, info.Pakete, sum)
	switch {
	case pin.summeFuer(*arch) == sum:
		fmt.Fprintln(stdout, "Stimmt mit release/etherpad.json überein.")
	case *pinNeu:
		pin.setzeSumme(*arch, sum)
		b, _ := json.MarshalIndent(pin, "", "  ")
		if err := os.WriteFile(pinPfad, append(b, '\n'), 0o644); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "release/etherpad.json aktualisiert; vor prepare committen.")
	default:
		return fmt.Errorf("SHA256 %s weicht von release/etherpad.json (%s: %q) ab; nach geprüfter Änderung mit --pin-aktualisieren übernehmen", sum, *arch, pin.summeFuer(*arch))
	}
	return nil
}

func run2(dir string, env []string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(filteredEnv("GOFLAGS"), env...)
	var errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = io.Discard, &errb
	if err := cmd.Run(); err != nil {
		msg := errb.String()
		if len(msg) > 4000 {
			msg = msg[len(msg)-4000:]
		}
		return fmt.Errorf("%s %s: %v\n%s", name, strings.Join(args, " "), err, msg)
	}
	return nil
}

// etherpadHolen klont den festgelegten Tag nach work/etherpad, prüft Commit,
// Node.js- und pnpm-Version und liefert den Commitzeitpunkt (für mtimes).
func etherpadHolen(work string, pin etherpadPin, stdout io.Writer) (string, int64, error) {
	nodeV, err := exec.Command("node", "--version").Output()
	if err != nil {
		return "", 0, errors.New("node fehlt (Node.js " + pin.NodeMajor + " wird für den Bündelbau gebraucht)")
	}
	if !strings.HasPrefix(strings.TrimSpace(string(nodeV)), "v"+pin.NodeMajor+".") {
		return "", 0, fmt.Errorf("Node.js %s gefunden, %s erwartet", strings.TrimSpace(string(nodeV)), pin.NodeMajor)
	}
	src := filepath.Join(work, "etherpad")
	fmt.Fprintf(stdout, "Etherpad %s aus %s holen …\n", pin.Tag, pin.Repository)
	if err := run2(work, nil, "git", "-c", "advice.detachedHead=false", "clone", "-q", "--depth", "1", "--branch", pin.Tag, pin.Repository, src); err != nil {
		return "", 0, err
	}
	head, err := git(src, "rev-parse", "HEAD^{commit}")
	if err != nil {
		return "", 0, err
	}
	if strings.TrimSpace(head) != pin.Commit {
		return "", 0, fmt.Errorf("Tag %s zeigt auf %s, festgelegt ist %s", pin.Tag, strings.TrimSpace(head), pin.Commit)
	}
	ct, err := git(src, "show", "-s", "--format=%ct", "HEAD")
	if err != nil {
		return "", 0, err
	}
	sec, err := strconv.ParseInt(strings.TrimSpace(ct), 10, 64)
	if err != nil {
		return "", 0, err
	}
	var pkg struct {
		PackageManager string `json:"packageManager"`
	}
	if err := decodeLoose(filepath.Join(src, "package.json"), &pkg); err != nil {
		return "", 0, err
	}
	if !pnpmPasst(pkg.PackageManager, pin.PNPM) {
		return "", 0, fmt.Errorf("Etherpad verlangt %s, festgelegt ist pnpm@%s", pkg.PackageManager, pin.PNPM)
	}
	return src, sec, nil
}

// pnpmPasst lässt neben der von Etherpad genannten pnpm-Version auch eine
// höhere derselben Hauptversion zu: Sicherheitskorrekturen des Bauwerkzeugs
// sollen nicht auf das nächste Etherpad warten.
func pnpmPasst(verlangt, gepinnt string) bool {
	verlangt, _, _ = strings.Cut(strings.TrimPrefix(verlangt, "pnpm@"), "+")
	if !semverRe.MatchString(verlangt) || !semverRe.MatchString(gepinnt) {
		return false
	}
	var a, b [3]int
	fmt.Sscanf(verlangt, "%d.%d.%d", &a[0], &a[1], &a[2])
	fmt.Sscanf(gepinnt, "%d.%d.%d", &b[0], &b[1], &b[2])
	return a[0] == b[0] && slices.Compare(b[:], a[:]) >= 0
}

func pnpmEnv(work string) []string {
	return []string{"CI=true", "npm_config_store_dir=" + filepath.Join(work, "store"), "npm_config_cache=" + filepath.Join(work, "npm-cache"),
		"npm_config_update_notifier=false", "COREPACK_ENABLE_STRICT=0",
		// Die gepinnte Version selbst verwenden, nicht die aus package.json.
		"npm_config_manage_package_manager_versions=false", "pnpm_config_manage_package_manager_versions=false", "pnpm_config_pm_on_fail=ignore"}
}

// Eigene npm-Overrides (docs/s8/etherpad-npm-luecken.md): overrides.yaml hebt
// verwundbare transitive Pakete an, pnpm-lock.patch ist die dazu passende
// Änderung an Etherpads pnpm-lock.yaml. pnpm prüft bei --frozen-lockfile, dass
// Overrides und Lockfile zusammenpassen.
const (
	abhVerzeichnis = "etherpad/abhaengigkeiten"
	abhOverrides   = abhVerzeichnis + "/overrides.yaml"
	abhPatch       = abhVerzeichnis + "/pnpm-lock.patch"
)

// overrideZeile ist ein Eintrag im Block overrides: von pnpm-workspace.yaml,
// z. B. `  qs@>=6.7.0 <6.17.1: '^6.17.1'` oder `  '@babel/core@<7.29.6': '>=7.29.6'`.
var overrideZeile = regexp.MustCompile(`^  ('?)((?:@[a-z0-9._-]+/)?[a-z0-9._-]+)(@[^:']+)?('?): '([^']+)'$`)

// overridePaket liefert den Paketnamen eines Overrides-Eintrags.
func overridePaket(zeile string) (string, bool) {
	m := overrideZeile.FindStringSubmatch(zeile)
	if m == nil || m[1] != m[4] {
		return "", false
	}
	return m[2], true
}

// overridesEinsetzen setzt die eigenen Einträge an den Anfang des Blocks
// overrides: in Etherpads pnpm-workspace.yaml. Einträge von Etherpad für ein
// Paket, das wir selbst festlegen, entfallen, damit sich keine Bereiche
// überschneiden.
func overridesEinsetzen(workspace, eigene []byte) ([]byte, error) {
	var neu []string
	pakete := map[string]bool{}
	for i, z := range strings.Split(strings.TrimRight(string(eigene), "\n"), "\n") {
		t := strings.TrimSpace(z)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		p, ok := overridePaket(z)
		if !ok {
			return nil, fmt.Errorf("%s Zeile %d: kein Override-Eintrag der Form `  paket@bereich: 'version'`", abhOverrides, i+1)
		}
		if pakete[p] {
			return nil, fmt.Errorf("%s: %s mehrfach festgelegt", abhOverrides, p)
		}
		pakete[p] = true
		neu = append(neu, z)
	}
	if len(neu) == 0 {
		return nil, fmt.Errorf("%s enthält keine Overrides", abhOverrides)
	}
	zeilen := strings.Split(string(workspace), "\n")
	start := -1
	for i, z := range zeilen {
		if z == "overrides:" {
			if start >= 0 {
				return nil, errors.New("pnpm-workspace.yaml: Block overrides: mehrfach")
			}
			start = i
		}
	}
	if start < 0 {
		return nil, errors.New("pnpm-workspace.yaml: kein Block overrides:")
	}
	out := append([]string{}, zeilen[:start+1]...)
	out = append(out, "  # FamilienWoelkchen: "+abhOverrides)
	out = append(out, neu...)
	i := start + 1
	for ; i < len(zeilen) && strings.HasPrefix(zeilen[i], "  "); i++ {
		if strings.HasPrefix(strings.TrimSpace(zeilen[i]), "#") {
			out = append(out, zeilen[i])
			continue
		}
		p, ok := overridePaket(zeilen[i])
		if !ok {
			return nil, fmt.Errorf("pnpm-workspace.yaml: unbekannte Override-Zeile %q", zeilen[i])
		}
		if !pakete[p] {
			out = append(out, zeilen[i])
		}
	}
	out = append(out, zeilen[i:]...)
	return []byte(strings.Join(out, "\n")), nil
}

// lockPatchPruefen stellt sicher, dass der Patch nur pnpm-lock.yaml ändert.
func lockPatchPruefen(patch []byte) error {
	n := 0
	for _, z := range strings.Split(string(patch), "\n") {
		if strings.HasPrefix(z, "diff ") || strings.HasPrefix(z, "--- ") || strings.HasPrefix(z, "+++ ") {
			if z != "diff --git a/pnpm-lock.yaml b/pnpm-lock.yaml" && z != "--- a/pnpm-lock.yaml" && z != "+++ b/pnpm-lock.yaml" {
				return fmt.Errorf("%s ändert mehr als pnpm-lock.yaml (%q)", abhPatch, z)
			}
			if strings.HasPrefix(z, "diff ") {
				n++
			}
		}
	}
	if n != 1 {
		return fmt.Errorf("%s: genau eine Änderung an pnpm-lock.yaml erwartet", abhPatch)
	}
	return nil
}

// abhaengigkeitenAnwenden setzt die eigenen Overrides in den Etherpad-Baum ein
// und wendet, falls mitPatch, den Lockfile-Patch an.
func abhaengigkeitenAnwenden(src string, overrides, patch []byte, mitPatch bool) error {
	wp := filepath.Join(src, "pnpm-workspace.yaml")
	ws, err := os.ReadFile(wp)
	if err != nil {
		return err
	}
	ws, err = overridesEinsetzen(ws, overrides)
	if err != nil {
		return err
	}
	if err := os.WriteFile(wp, ws, 0o644); err != nil {
		return err
	}
	if !mitPatch {
		return nil
	}
	if err := lockPatchPruefen(patch); err != nil {
		return err
	}
	pp := filepath.Join(filepath.Dir(src), "pnpm-lock.patch")
	if err := os.WriteFile(pp, patch, 0o644); err != nil {
		return err
	}
	if err := run2(src, nil, "git", "apply", "--whitespace=nowarn", pp); err != nil {
		return fmt.Errorf("%s passt nicht zum Etherpad-Pin; mit tools/release etherpad-lockfile erneuern: %w", abhPatch, err)
	}
	return nil
}

// cmdEtherpadLockfile erneuert etherpad/abhaengigkeiten/pnpm-lock.patch aus
// overrides.yaml im Arbeitsbaum (Netz zu GitHub und npm). Das Ergebnis ist zu
// prüfen und zu committen; danach das Bündel mit --pin-aktualisieren neu bauen.
func cmdEtherpadLockfile(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("etherpad-lockfile", flag.ContinueOnError)
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		fmt.Fprintln(stderr, "etherpad-lockfile erwartet keine Argumente")
		return errUsage
	}
	repo, err := git(".", "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	repo = strings.TrimSpace(repo)
	var pin etherpadPin
	if err := decodeFile(filepath.Join(repo, "release", "etherpad.json"), &pin); err != nil {
		return err
	}
	if err := pin.validate(); err != nil {
		return err
	}
	overrides, err := os.ReadFile(filepath.Join(repo, abhOverrides))
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp("", "fw-etherpad-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	src, _, err := etherpadHolen(work, pin, stdout)
	if err != nil {
		return err
	}
	if err := abhaengigkeitenAnwenden(src, overrides, nil, false); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "pnpm-lock.yaml mit den eigenen Overrides auflösen …")
	if err := run2(src, pnpmEnv(work), "npx", "-y", "pnpm@"+pin.PNPM, "install", "--recursive", "--lockfile-only"); err != nil {
		return err
	}
	if weg := entfernteOverrides(overrides); len(weg) > 0 {
		lp := filepath.Join(src, "pnpm-lock.yaml")
		lock, err := os.ReadFile(lp)
		if err != nil {
			return err
		}
		lock, n, err := lockBereinigen(lock, weg)
		if err != nil {
			return err
		}
		if err := os.WriteFile(lp, lock, 0o644); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "%d Paketversionen der entfernten Pakete und ihrer Abhängigkeiten aus pnpm-lock.yaml gestrichen; pnpm prüft die Lockfile …\n", n)
		// pnpm muss die bereinigte Lockfile unverändert übernehmen.
		if err := run2(src, pnpmEnv(work), "npx", "-y", "pnpm@"+pin.PNPM, "install", "--recursive", "--lockfile-only"); err != nil {
			return err
		}
		nach, err := os.ReadFile(lp)
		if err != nil {
			return err
		}
		if rest := lockEnthaelt(nach, weg); len(rest) > 0 {
			return fmt.Errorf("%w: %s", errLockNichtBereinigt, strings.Join(rest, ", "))
		}
	}
	patch, err := gitBytes(src, "diff", "--no-color", "--no-ext-diff", "--", "pnpm-lock.yaml")
	if err != nil {
		return err
	}
	if err := lockPatchPruefen(patch); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(repo, abhPatch), patch, 0o644); err != nil {
		return err
	}
	// Übersicht der geänderten Paketversionen für die Prüfung.
	for _, z := range strings.Split(string(patch), "\n") {
		if lockPaketZeile.MatchString(z) {
			fmt.Fprintln(stdout, z)
		}
	}
	fmt.Fprintf(stdout, "%s geschrieben; prüfen, committen und das Bündel mit --pin-aktualisieren neu bauen.\n", abhPatch)
	return nil
}

// lockPaketZeile erkennt geänderte Paketschlüssel im Abschnitt packages: der Lockfile.
var lockPaketZeile = regexp.MustCompile(`^[-+]  '?(@[a-z0-9._-]+/)?[a-z0-9._-]+@[0-9][^:(']*'?:$`)

func baueEtherpad(repo string, pin etherpadPin, out, arch string, stdout io.Writer) (string, etherpad.Info, error) {
	var info etherpad.Info
	overrides, err := gitBytes(repo, "show", "HEAD:"+abhOverrides)
	if err != nil {
		return "", info, err
	}
	patch, err := gitBytes(repo, "show", "HEAD:"+abhPatch)
	if err != nil {
		return "", info, err
	}
	work, err := os.MkdirTemp("", "fw-etherpad-")
	if err != nil {
		return "", info, err
	}
	defer os.RemoveAll(work)
	src, sec, err := etherpadHolen(work, pin, stdout)
	if err != nil {
		return "", info, err
	}
	if err := abhaengigkeitenAnwenden(src, overrides, patch, true); err != nil {
		return "", info, err
	}
	fmt.Fprintf(stdout, "Produktionsabhängigkeiten nach pnpm-lock.yaml (mit eigenen Overrides) für linux/%s installieren …\n", arch)
	env := pnpmEnv(work)
	// Plattformpakete ausdrücklich für das Ziel, unabhängig vom Baurechner.
	if err := run2(src, env, "npx", "-y", "pnpm@"+pin.PNPM, "install", "--recursive", "--prod", "--frozen-lockfile",
		"--cpu="+nodeCPU[arch], "--os=linux", "--libc=glibc"); err != nil {
		return "", info, err
	}
	for _, e := range etherpadEntfernen {
		if err := os.RemoveAll(filepath.Join(src, e)); err != nil {
			return "", info, err
		}
	}
	if err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// .bin enthält Startskripte mit dem absoluten Baupfad; zur Laufzeit
		// startet systemd node direkt.
		if (pnpmZustand.MatchString(d.Name()) || d.Name() == ".bin") && filepath.Base(filepath.Dir(p)) == "node_modules" {
			if err := os.RemoveAll(p); err != nil {
				return err
			}
			if d.IsDir() {
				return filepath.SkipDir
			}
		}
		return nil
	}); err != nil {
		return "", info, err
	}
	// var/ wird auf dem Server durch das beschreibbare Zustandsverzeichnis ersetzt.
	if err := os.RemoveAll(filepath.Join(src, "var")); err != nil {
		return "", info, err
	}
	if err := os.Mkdir(filepath.Join(src, "var"), 0o755); err != nil {
		return "", info, err
	}
	pv, err := pluginEinsetzen(repo, src)
	if err != nil {
		return "", info, err
	}
	pakete, err := npmPakete(src)
	if err != nil {
		return "", info, err
	}
	weg := entfernteOverrides(overrides)
	for _, p := range pakete {
		if nativFremd(p.Name, arch) {
			return "", info, fmt.Errorf("%s@%s gehört zu einer anderen Architektur als %s", p.Name, p.Version, arch)
		}
		if weg[p.Name] {
			return "", info, fmt.Errorf("%s@%s ist im Bündel, obwohl %s es entfernt; %s mit tools/release etherpad-lockfile erneuern", p.Name, p.Version, abhOverrides, abhPatch)
		}
	}
	info = etherpad.Info{Etherpad: pin.Version, Commit: pin.Commit, PluginVersion: pv, PNPM: pin.PNPM, NodeMajor: pin.NodeMajor, Pakete: len(pakete)}
	meta := filepath.Join(src, etherpad.MetaDir)
	if err := os.Mkdir(meta, 0o755); err != nil {
		return "", info, err
	}
	ib, _ := json.MarshalIndent(info, "", "  ")
	pb, _ := json.MarshalIndent(pakete, "", "  ")
	ipj, _ := json.Marshal(map[string]any{"plugins": []map[string]string{{"name": etherpad.PluginName, "version": pv}, {"name": "ep_etherpad-lite", "version": pin.Version}}})
	for n, b := range map[string][]byte{"BUNDLE.json": append(ib, '\n'), "npm-pakete.json": append(pb, '\n'), "installed_plugins.json": ipj} {
		if err := os.WriteFile(filepath.Join(meta, n), b, 0o644); err != nil {
			return "", info, err
		}
	}
	fmt.Fprintln(stdout, "Bündel schreiben …")
	f, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", info, err
	}
	h := sha256.New()
	if err := etherpad.Schreibe(io.MultiWriter(f, h), src, time.Unix(sec, 0)); err != nil {
		f.Close()
		return "", info, err
	}
	if err := f.Close(); err != nil {
		return "", info, err
	}
	return hex.EncodeToString(h.Sum(nil)), info, nil
}

// pluginEinsetzen legt das Plugin aus HEAD so ab, wie Etherpads
// Pluginverwaltung es erwartet (src/plugin_packages/.versions/NAME@VERSION,
// Verweise in src/plugin_packages und src/node_modules).
func pluginEinsetzen(repo, src string) (string, error) {
	tarball, err := gitBytes(repo, "archive", "--format=tar", "HEAD", "etherpad/"+etherpad.PluginName)
	if err != nil {
		return "", err
	}
	tmp := filepath.Join(filepath.Dir(src), "plugin")
	if err := extractTarBytes(tarball, tmp); err != nil {
		return "", err
	}
	quelle := filepath.Join(tmp, "etherpad", etherpad.PluginName)
	var pkg struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}
	if err := decodeLoose(filepath.Join(quelle, "package.json"), &pkg); err != nil {
		return "", err
	}
	if pkg.Name != etherpad.PluginName || !semverRe.MatchString(pkg.Version) {
		return "", errors.New("Plugin: package.json ungültig")
	}
	if err := os.RemoveAll(filepath.Join(quelle, "test")); err != nil {
		return "", err
	}
	versionen := filepath.Join(src, "src", "plugin_packages", ".versions")
	if err := os.MkdirAll(versionen, 0o755); err != nil {
		return "", err
	}
	ziel := etherpad.PluginName + "@" + pkg.Version
	if err := os.Rename(quelle, filepath.Join(versionen, ziel)); err != nil {
		return "", err
	}
	if err := os.Symlink(".versions/"+ziel, filepath.Join(src, "src", "plugin_packages", etherpad.PluginName)); err != nil {
		return "", err
	}
	if err := os.Symlink("../plugin_packages/"+etherpad.PluginName, filepath.Join(src, "src", "node_modules", etherpad.PluginName)); err != nil {
		return "", err
	}
	return pkg.Version, nil
}

func extractTarBytes(tarball []byte, dst string) error {
	// extractCommit erwartet einen Commit; hier dieselbe Logik für fertige Bytes.
	return extractTarReader(bytes.NewReader(tarball), dst)
}

// npmPakete listet die installierten npm-Pakete mit Version und Lizenz.
func npmPakete(src string) ([]etherpad.Paket, error) {
	dirs, err := filepath.Glob(filepath.Join(src, "node_modules", ".pnpm", "*", "node_modules"))
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []etherpad.Paket
	for _, d := range dirs {
		// Jedes .pnpm/NAME@VERSION/node_modules enthält das Paket selbst
		// (bei Scopes zwei Ebenen) und Verweise auf seine Abhängigkeiten.
		kandidaten, _ := filepath.Glob(filepath.Join(d, "*", "package.json"))
		scoped, _ := filepath.Glob(filepath.Join(d, "@*", "*", "package.json"))
		for _, p := range append(kandidaten, scoped...) {
			if fi, err := os.Lstat(filepath.Dir(p)); err != nil || fi.Mode()&os.ModeSymlink != 0 {
				continue
			}
			var pk struct {
				Name    string          `json:"name"`
				Version string          `json:"version"`
				License json.RawMessage `json:"license"`
			}
			if err := decodeLoose(p, &pk); err != nil {
				return nil, err
			}
			k := pk.Name + "@" + pk.Version
			if pk.Name == "" || seen[k] {
				continue
			}
			seen[k] = true
			var lic string
			if json.Unmarshal(pk.License, &lic) != nil {
				var o struct {
					Type string `json:"type"`
				}
				json.Unmarshal(pk.License, &o)
				lic = o.Type
			}
			out = append(out, etherpad.Paket{Name: pk.Name, Version: pk.Version, Lizenz: lic})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Version < out[j].Version
	})
	return out, nil
}

// decodeLoose liest JSON ohne strikte Feldprüfung (fremde package.json).
func decodeLoose(p string, v any) error {
	b, err := readLimited(p, 4<<20)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// pruefeEtherpadBuendel prüft ein Bündel für prepare: SHA256 wie im Pin des
// Commits, Angaben in BUNDLE.json passend, Plugin byte-gleich mit dem Commit.
// Liefert Info und Paketliste für SBOM und Notizen.
func pruefeEtherpadBuendel(pfad, src, arch string) (etherpad.Info, []etherpad.Paket, []byte, error) {
	var info etherpad.Info
	var pin etherpadPin
	if err := decodeFile(filepath.Join(src, "release", "etherpad.json"), &pin); err != nil {
		return info, nil, nil, err
	}
	if err := pin.validate(); err != nil {
		return info, nil, nil, err
	}
	if pin.summeFuer(arch) == "" {
		return info, nil, nil, fmt.Errorf("release/etherpad.json nennt keinen SHA256 für %s; zuerst tools/release etherpad --arch %s --pin-aktualisieren und committen", arch, arch)
	}
	b, err := os.ReadFile(pfad)
	if err != nil {
		return info, nil, nil, err
	}
	if sha256Hex(b) != pin.summeFuer(arch) {
		return info, nil, nil, fmt.Errorf("Etherpad-Bündel %s hat SHA256 %s, release/etherpad.json verlangt für %s %s", pfad, sha256Hex(b), arch, pin.summeFuer(arch))
	}
	// Plugin des Commits ohne Tests.
	soll := map[string][]byte{}
	pdir := filepath.Join(src, "etherpad", etherpad.PluginName)
	if err := filepath.WalkDir(pdir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(pdir, p)
		if d.IsDir() {
			if rel == "test" {
				return filepath.SkipDir
			}
			return nil
		}
		c, err := os.ReadFile(p)
		soll[filepath.ToSlash(rel)] = c
		return err
	}); err != nil {
		return info, nil, nil, err
	}
	var pakete []etherpad.Paket
	var pluginVer string
	ist := map[string][]byte{}
	const meta = etherpad.MetaDir + "/"
	err = etherpad.Lies(bytes.NewReader(b), true, func(e etherpad.Eintrag) error {
		switch {
		case e.Rel == meta+"BUNDLE.json":
			return json.Unmarshal(e.Data, &info)
		case e.Rel == meta+"npm-pakete.json":
			return json.Unmarshal(e.Data, &pakete)
		case strings.HasPrefix(e.Rel, "src/plugin_packages/.versions/"+etherpad.PluginName+"@"):
			rest := strings.TrimPrefix(e.Rel, "src/plugin_packages/.versions/"+etherpad.PluginName+"@")
			v, datei, ok := strings.Cut(rest, "/")
			if !ok {
				pluginVer = v
				return nil
			}
			if e.Data != nil {
				ist[datei] = e.Data
			}
		}
		return nil
	})
	if err != nil {
		return info, nil, nil, err
	}
	if info.Etherpad != pin.Version || info.Commit != pin.Commit || info.PluginVersion != pluginVer || len(pakete) == 0 || info.Pakete != len(pakete) {
		return info, nil, nil, errors.New("Etherpad-Bündel: BUNDLE.json passt nicht zu release/etherpad.json oder zum Inhalt")
	}
	if len(ist) != len(soll) {
		return info, nil, nil, errors.New("Etherpad-Bündel: Plugin weicht vom Commit ab (Dateiliste)")
	}
	for _, p := range pakete {
		if nativFremd(p.Name, arch) {
			return info, nil, nil, fmt.Errorf("Etherpad-Bündel für %s enthält %s@%s einer anderen Architektur", arch, p.Name, p.Version)
		}
	}
	for k, v := range soll {
		if !bytes.Equal(ist[k], v) {
			return info, nil, nil, fmt.Errorf("Etherpad-Bündel: Plugin-Datei %s weicht vom Commit ab; Bündel neu bauen", k)
		}
	}
	return info, pakete, b, nil
}
