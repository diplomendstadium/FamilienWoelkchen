package main

import (
	"bytes"
	"debug/buildinfo"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

// NoticesName ist die Datei mit den Lizenztexten und Hinweisen aller in das
// Programm einkompilierten Fremdbestandteile. BSD- und MIT-Lizenzen verlangen
// die Copyright-Hinweise auch bei Weitergabe in Binärform, Apache-2.0 §4(d)
// zusätzlich den Text vorhandener NOTICE-Dateien (SPEC.md 5.4).
const NoticesName = "THIRD_PARTY_NOTICES.txt"

// goEnvPinned liest eine Go-Umgebungsvariable mit der festgelegten Toolchain.
func goEnvPinned(srcDir, key string) (string, error) {
	cmd := exec.Command("go", "env", key)
	cmd.Dir = srcDir
	cmd.Env = append(filteredEnv("GOTOOLCHAIN", "GOWORK", "GOFLAGS"), "GOTOOLCHAIN="+pinnedToolchain(srcDir), "GOWORK=off", "GOFLAGS=-mod=readonly")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go env %s: %w", key, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// escapeModulePath kodiert Großbuchstaben wie der Modulcache („!“ + klein).
func escapeModulePath(p string) string {
	var b strings.Builder
	for _, r := range p {
		if unicode.IsUpper(r) {
			b.WriteByte('!')
			b.WriteRune(unicode.ToLower(r))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// noticeFile meldet Lizenz-, Copyright- und Hinweisdateien im Modulwurzelverzeichnis.
func noticeFile(name string) bool {
	n := strings.ToUpper(name)
	for _, p := range []string{"LICENSE", "LICENCE", "COPYING", "NOTICE", "COPYRIGHT", "PATENTS"} {
		if strings.HasPrefix(n, p) {
			return true
		}
	}
	return false
}

// makeNotices sammelt die Texte für die Go-Standardbibliothek und jedes
// einkompilierte Modul aus dem Modulcache; fehlt einem Modul jeder Lizenztext,
// bricht die Freigabe ab.
func makeNotices(srcDir, bin string, licenses map[string]string) ([]byte, error) {
	info, err := buildinfo.ReadFile(bin)
	if err != nil {
		return nil, err
	}
	goroot, err := goEnvPinned(srcDir, "GOROOT")
	if err != nil {
		return nil, err
	}
	cache, err := goEnvPinned(srcDir, "GOMODCACHE")
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.WriteString("FamilienWölkchen – Lizenztexte und Hinweise der einkompilierten Fremdbestandteile\n")
	b.WriteString("Der eigene Code steht unter der MIT-Lizenz (Datei LICENSE). Das Programm enthält AdGuard urlfilter\n")
	b.WriteString("(GPL-3.0) und wird deshalb als Ganzes unter der GNU General Public License Version 3 weitergegeben;\n")
	b.WriteString("deren Text steht unten im Abschnitt zu github.com/AdguardTeam/urlfilter (SPEC.md 5.4).\n")
	section := func(title, dir string, files []string) error {
		fmt.Fprintf(&b, "\n%s\n%s\n", strings.Repeat("=", 78), title)
		for _, f := range files {
			data, err := os.ReadFile(filepath.Join(dir, f))
			if err != nil {
				return err
			}
			fmt.Fprintf(&b, "\n--- %s ---\n\n%s", f, data)
			if !bytes.HasSuffix(data, []byte("\n")) {
				b.WriteByte('\n')
			}
		}
		return nil
	}
	if err := section("Go-Standardbibliothek und Laufzeit ("+info.GoVersion+", BSD-3-Clause)", goroot, []string{"LICENSE", "PATENTS"}); err != nil {
		return nil, fmt.Errorf("Lizenztext der Go-Toolchain: %w", err)
	}
	deps := info.Deps
	sort.Slice(deps, func(i, j int) bool { return deps[i].Path < deps[j].Path })
	for _, d := range deps {
		m := d
		if d.Replace != nil {
			m = d.Replace
		}
		dir := filepath.Join(cache, escapeModulePath(m.Path)+"@"+m.Version)
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, fmt.Errorf("Modul %s@%s nicht im Modulcache: %w", m.Path, m.Version, err)
		}
		var files []string
		for _, e := range entries {
			if e.Type().IsRegular() && noticeFile(e.Name()) {
				files = append(files, e.Name())
			}
		}
		if len(files) == 0 {
			return nil, fmt.Errorf("Modul %s@%s hat keine Lizenzdatei", m.Path, m.Version)
		}
		sort.Strings(files)
		if err := section(fmt.Sprintf("%s %s (%s)", m.Path, m.Version, licenses[m.Path]), dir, files); err != nil {
			return nil, err
		}
	}
	// Eingebettete Browser-Werkzeuge der Startseite (SPEC.md 10.1): AudioTeppich
	// enthält lamejs unter LGPL-3.0.
	if err := section("Eingebettet in AudioTeppich: lamejs (LGPL-3.0)", filepath.Join(srcDir, "internal", "sonstiges", "lizenzen"),
		[]string{"LAMEJS-HINWEIS.txt", "LGPL-3.0.txt"}); err != nil {
		return nil, fmt.Errorf("Lizenztext von lamejs: %w", err)
	}
	// Tor-Freigaben (SPEC.md 10.6): Verschlüsselung im Browser mit typage.
	if err := section("Eingebettet in die Tor-Freigaben: typage mit @noble und @scure (BSD-3-Clause, MIT)", filepath.Join(srcDir, "internal", "tordateien", "web"),
		[]string{"age-lizenzen.txt"}); err != nil {
		return nil, fmt.Errorf("Lizenztexte von typage: %w", err)
	}
	// GPS (SPEC.md 10.8): Kartenprogramm und Hinweis auf die Kartendaten.
	if err := section("Eingebettet in GPS: MapLibre GL JS und Kartenstil von Protomaps (BSD-3-Clause u. a.); Kartendaten von OpenStreetMap (ODbL)", filepath.Join(srcDir, "internal", "gps", "web"),
		[]string{"lizenzen.txt"}); err != nil {
		return nil, fmt.Errorf("Lizenztexte der Karte: %w", err)
	}
	return b.Bytes(), nil
}
