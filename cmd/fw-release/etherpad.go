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
}

var semverRe = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

func (p etherpadPin) validate() error {
	if !semverRe.MatchString(p.Version) || p.Tag != "v"+p.Version || !commitRe.MatchString(p.Commit) ||
		!semverRe.MatchString(p.PNPM) || p.NodeMajor == "" || !strings.HasPrefix(p.Repository, "https://github.com/") {
		return errors.New("release/etherpad.json unvollständig oder ungültig")
	}
	if p.BundleSHA256 != "" && !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(p.BundleSHA256) {
		return errors.New("release/etherpad.json: bundle_sha256 ungültig")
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
	pinNeu := fs.Bool("pin-aktualisieren", false, "bundle_sha256 in release/etherpad.json auf das Ergebnis setzen")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || *out == "" {
		fmt.Fprintln(stderr, "etherpad benötigt --output DATEI")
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
	sum, info, err := baueEtherpad(repo, pin, *out, stdout)
	if err != nil {
		os.Remove(*out)
		return err
	}
	fmt.Fprintf(stdout, "Etherpad-Bündel %s: Etherpad %s, Plugin %s, %d npm-Pakete\nSHA256 %s\n", *out, info.Etherpad, info.PluginVersion, info.Pakete, sum)
	switch {
	case pin.BundleSHA256 == sum:
		fmt.Fprintln(stdout, "Stimmt mit release/etherpad.json überein.")
	case *pinNeu:
		pin.BundleSHA256 = sum
		b, _ := json.MarshalIndent(pin, "", "  ")
		if err := os.WriteFile(pinPfad, append(b, '\n'), 0o644); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "release/etherpad.json aktualisiert; vor prepare committen.")
	default:
		return fmt.Errorf("SHA256 %s weicht von release/etherpad.json (%q) ab; nach geprüfter Änderung mit --pin-aktualisieren übernehmen", sum, pin.BundleSHA256)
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

func baueEtherpad(repo string, pin etherpadPin, out string, stdout io.Writer) (string, etherpad.Info, error) {
	var info etherpad.Info
	nodeV, err := exec.Command("node", "--version").Output()
	if err != nil {
		return "", info, errors.New("node fehlt (Node.js " + pin.NodeMajor + " wird für den Bündelbau gebraucht)")
	}
	if !strings.HasPrefix(strings.TrimSpace(string(nodeV)), "v"+pin.NodeMajor+".") {
		return "", info, fmt.Errorf("Node.js %s gefunden, %s erwartet", strings.TrimSpace(string(nodeV)), pin.NodeMajor)
	}
	work, err := os.MkdirTemp("", "fw-etherpad-")
	if err != nil {
		return "", info, err
	}
	defer os.RemoveAll(work)
	src := filepath.Join(work, "etherpad")
	fmt.Fprintf(stdout, "Etherpad %s aus %s holen …\n", pin.Tag, pin.Repository)
	if err := run2(work, nil, "git", "-c", "advice.detachedHead=false", "clone", "-q", "--depth", "1", "--branch", pin.Tag, pin.Repository, src); err != nil {
		return "", info, err
	}
	head, err := git(src, "rev-parse", "HEAD^{commit}")
	if err != nil {
		return "", info, err
	}
	if strings.TrimSpace(head) != pin.Commit {
		return "", info, fmt.Errorf("Tag %s zeigt auf %s, festgelegt ist %s", pin.Tag, strings.TrimSpace(head), pin.Commit)
	}
	ct, err := git(src, "show", "-s", "--format=%ct", "HEAD")
	if err != nil {
		return "", info, err
	}
	sec, err := strconv.ParseInt(strings.TrimSpace(ct), 10, 64)
	if err != nil {
		return "", info, err
	}
	var pkg struct {
		PackageManager string `json:"packageManager"`
	}
	if err := decodeLoose(filepath.Join(src, "package.json"), &pkg); err != nil {
		return "", info, err
	}
	if pkg.PackageManager != "pnpm@"+pin.PNPM {
		return "", info, fmt.Errorf("Etherpad verlangt %s, festgelegt ist pnpm@%s", pkg.PackageManager, pin.PNPM)
	}
	fmt.Fprintln(stdout, "Produktionsabhängigkeiten nach pnpm-lock.yaml installieren …")
	env := []string{"CI=true", "npm_config_store_dir=" + filepath.Join(work, "store"), "npm_config_cache=" + filepath.Join(work, "npm-cache"),
		"npm_config_update_notifier=false", "COREPACK_ENABLE_STRICT=0"}
	if err := run2(src, env, "npx", "-y", "pnpm@"+pin.PNPM, "install", "--recursive", "--prod", "--frozen-lockfile"); err != nil {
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
func pruefeEtherpadBuendel(pfad, src string) (etherpad.Info, []etherpad.Paket, []byte, error) {
	var info etherpad.Info
	var pin etherpadPin
	if err := decodeFile(filepath.Join(src, "release", "etherpad.json"), &pin); err != nil {
		return info, nil, nil, err
	}
	if err := pin.validate(); err != nil {
		return info, nil, nil, err
	}
	if pin.BundleSHA256 == "" {
		return info, nil, nil, errors.New("release/etherpad.json nennt keinen bundle_sha256; zuerst tools/release etherpad --pin-aktualisieren und committen")
	}
	b, err := os.ReadFile(pfad)
	if err != nil {
		return info, nil, nil, err
	}
	if sha256Hex(b) != pin.BundleSHA256 {
		return info, nil, nil, fmt.Errorf("Etherpad-Bündel %s hat SHA256 %s, release/etherpad.json verlangt %s", pfad, sha256Hex(b), pin.BundleSHA256)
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
	for k, v := range soll {
		if !bytes.Equal(ist[k], v) {
			return info, nil, nil, fmt.Errorf("Etherpad-Bündel: Plugin-Datei %s weicht vom Commit ab; Bündel neu bauen", k)
		}
	}
	return info, pakete, b, nil
}
