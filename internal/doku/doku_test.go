package doku

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/krypto"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/zugang"
)

const wurzel = "../.."

func lies(t *testing.T, pfad string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(wurzel, pfad))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// aktuelleVersion ist die höchste Version mit Release-Notes: Die Notes der
// Version in Arbeit entstehen zuerst, alle Dokumente nennen dann sie.
func aktuelleVersion(t *testing.T) string {
	t.Helper()
	ds, err := os.ReadDir(filepath.Join(wurzel, "release-notes"))
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`^v(\d+)\.(\d+)\.md$`)
	best, bm, bn := "", -1, -1
	for _, d := range ds {
		m := re.FindStringSubmatch(d.Name())
		if m == nil {
			continue
		}
		a, _ := strconv.Atoi(m[1])
		b, _ := strconv.Atoi(m[2])
		if a > bm || (a == bm && b > bn) {
			best, bm, bn = "v"+m[1]+"."+m[2], a, b
		}
	}
	if best == "" {
		t.Fatal("keine Release-Notes gefunden")
	}
	return best
}

// TestVersionskoepfe: README, SPEC, PROMPT, PROZESS und DEPENDENCIES nennen im
// Kopf die aktuelle Version (Befund F-09 des Reviews vom 19.12.2026).
func TestVersionskoepfe(t *testing.T) {
	v := aktuelleVersion(t)
	pruefe := map[string][]string{
		"README.md":       {"Version " + v + ".", "Diese Anleitung gilt für " + v + "."},
		"SPEC.md":         {"Aktuelle Softwareversion: **" + v + "**."},
		"PROMPT.md":       {"Aktuelle Softwareversion: **" + v + "**."},
		"DEPENDENCIES.md": {"Version " + v + "."},
	}
	pruefe["PROZESS.md"] = []string{"Aktuelle Softwareversion: **" + v + "**."}
	for datei, soll := range pruefe {
		kopf := lies(t, datei)
		if i := strings.Index(kopf, "\n## "); i > 0 && datei != "README.md" {
			kopf = kopf[:i]
		}
		for _, s := range soll {
			if !strings.Contains(kopf, s) {
				t.Errorf("%s: %q fehlt (aktuelle Version laut release-notes: %s)", datei, s, v)
			}
		}
	}
}

// TestKryptoPruefung: Für die aktuelle Version wurde geprüft, ob alle
// kryptografischen Verfahren noch als sicher gelten (SPEC.md 6.3).
func TestKryptoPruefung(t *testing.T) {
	v := aktuelleVersion(t)
	if krypto.PruefungVersion != v {
		t.Errorf("Prüfung der Kryptografie gilt für %s, aktuell ist %s: erst prüfen (SPEC.md 6.3), dann internal/krypto und docs/kryptografie.md anpassen", krypto.PruefungVersion, v)
	}
	doc := lies(t, "docs/kryptografie.md")
	if strings.Count(doc, "\n## Prüfung für ") != 1 || !strings.Contains(doc, "\n## Prüfung für "+v+"\n\nStand: "+krypto.PruefungDatum+".") {
		t.Errorf("docs/kryptografie.md: genau ein Abschnitt „Prüfung für %s“ mit Stand %s erwartet", v, krypto.PruefungDatum)
	}
}

// TestDownloadVersion: Die Download-Befehle im README laden die aktuelle
// Version. In der Freigabe v2.1 zeigten sie noch auf v2.0, weil nur der Kopf
// geprüft wurde (gefunden bei der Abnahme der veröffentlichten Dateien).
func TestDownloadVersion(t *testing.T) {
	v := aktuelleVersion(t)
	re := regexp.MustCompile(`releases/download/(v[0-9]+\.[0-9]+)/`)
	for _, datei := range []string{"README.md", "SPEC.md", "PROZESS.md", "PROMPT.md", "release/README.md"} {
		for _, m := range re.FindAllStringSubmatch(lies(t, datei), -1) {
			if m[1] != v {
				t.Errorf("%s: Download-Adresse nennt %s statt der aktuellen Version %s", datei, m[1], v)
			}
		}
	}
	if !regexp.MustCompile(`releases/download/` + regexp.QuoteMeta(v) + `/familienwoelkchen-install\.sh\.sig`).MatchString(lies(t, "README.md")) {
		t.Errorf("README.md: Download der Signatur des Startskripts für %s fehlt", v)
	}
}

var zahlwort = map[string]int{"eins": 1, "zwei": 2, "drei": 3, "vier": 4, "fünf": 5, "sechs": 6, "sieben": 7,
	"acht": 8, "neun": 9, "zehn": 10, "elf": 11, "zwölf": 12, "dreizehn": 13, "vierzehn": 14, "fünfzehn": 15,
	"sechzehn": 16, "siebzehn": 17, "achtzehn": 18, "neunzehn": 19, "zwanzig": 20}

// TestAppArmorProfilzahl: Jede Zahlenangabe „N Profile“ in SPEC, README und
// Dienstkontenliste stimmt mit den erzeugten Profilen überein (F-07).
func TestAppArmorProfilzahl(t *testing.T) {
	n := len(install.AppArmorUnits())
	re := regexp.MustCompile(`(?i)\b(\d+|eins|zwei|drei|vier|fünf|sechs|sieben|acht|neun|zehn|elf|zwölf|dreizehn|vierzehn|fünfzehn|sechzehn|siebzehn|achtzehn|neunzehn|zwanzig)\s+(?:eigene\s+|erzwungene\s+)?(?:AppArmor-)?Profile\b`)
	gefunden := 0
	for _, datei := range []string{"SPEC.md", "README.md", "docs/dienstkonten.md"} {
		for _, m := range re.FindAllStringSubmatch(lies(t, datei), -1) {
			z, err := strconv.Atoi(m[1])
			if err != nil {
				z = zahlwort[strings.ToLower(m[1])]
			}
			gefunden++
			if z != n {
				t.Errorf("%s: %q, der Installer erzeugt %d Profile", datei, m[0], n)
			}
		}
	}
	if gefunden == 0 {
		t.Errorf("SPEC.md nennt die Zahl der AppArmor-Profile nicht (%d)", n)
	}
}

// eigeneKonten sind alle Dienstkonten, unter denen Units laufen oder die der
// Installer anlegt (ohne root).
func eigeneKonten(t *testing.T) []string {
	t.Helper()
	set := map[string]bool{mail.PostfachKonto: true}
	for _, a := range install.Accounts {
		set[a.Name] = true
	}
	for _, d := range install.VerwaltungsDienste {
		set[zugang.Konto(d)] = true
	}
	vs, err := filepath.Glob(filepath.Join(wurzel, "internal/install/vorlagen/*"))
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`(?m)^User=(\S+)$`)
	for _, v := range vs {
		b, err := os.ReadFile(v)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			if m[1] != "root" && !strings.Contains(m[1], "%") {
				set[m[1]] = true
			}
		}
	}
	var out []string
	for k := range set {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// TestDienstkonten: docs/dienstkonten.md führt jedes Konto in der Kontentabelle
// (F-09; SPEC 5.2 verlangt dokumentierte Identitäten).
func TestDienstkonten(t *testing.T) {
	doc := lies(t, "docs/dienstkonten.md")
	i := strings.Index(doc, "## Konten")
	j := strings.Index(doc[i+1:], "\n## ")
	if i < 0 || j < 0 {
		t.Fatal("docs/dienstkonten.md: Abschnitt „## Konten“ fehlt")
	}
	tabelle := doc[i : i+1+j]
	for _, k := range eigeneKonten(t) {
		if !strings.Contains(tabelle, "| `"+k+"`") && !strings.Contains(tabelle, ", `"+k+"`") {
			t.Errorf("docs/dienstkonten.md: Konto %s fehlt in der Kontentabelle", k)
		}
	}
}

// TestKomponentenPins: DEPENDENCIES nennt die gepinnte Etherpad-Version und die
// Mindestversionen des Komponentenrahmens (F-09).
func TestKomponentenPins(t *testing.T) {
	deps := lies(t, "DEPENDENCIES.md")
	var ep struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal([]byte(lies(t, "release/etherpad.json")), &ep); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(deps, "| Etherpad | "+ep.Version+" |") {
		t.Errorf("DEPENDENCIES.md: Etherpad-Zeile nennt nicht %s (release/etherpad.json)", ep.Version)
	}
	var frame struct {
		Components []struct {
			Name    string `json:"name"`
			Minimum string `json:"minimum_version"`
		} `json:"components"`
	}
	if err := json.Unmarshal([]byte(lies(t, "release/component-frame.json")), &frame); err != nil {
		t.Fatal(err)
	}
	zeile := map[string]string{"nextcloud": "| Nextcloud-Server", "nextcloud-notes": "| Nextcloud Notes |"}
	for _, c := range frame.Components {
		anfang, ok := zeile[c.Name]
		if !ok {
			anfang = "(`" + c.Name + "`) |"
		}
		i := strings.Index(deps, anfang)
		if i < 0 {
			continue // Debian-Pakete ohne eigene Zeile
		}
		z := deps[i:]
		z = z[:strings.IndexByte(z, '\n')]
		if !strings.Contains(z, "| "+c.Minimum) {
			t.Errorf("DEPENDENCIES.md: Zeile %q nennt nicht die Mindestversion %s des Komponentenrahmens", anfang, c.Minimum)
		}
	}
}

// TestKeineTotenPlatzhalter: Vorlagen und Weboberflächen enthalten keine
// Entwicklungsreste (F-07: „Dienste späterer Stufen“ in der Caddy-Vorlage).
func TestKeineTotenPlatzhalter(t *testing.T) {
	verboten := []string{"späterer Stufen", "Entwicklungsstufen", "TODO", "FIXME", "XXX"}
	for _, muster := range []string{"internal/install/vorlagen/*", "internal/verwaltung/web/*", "internal/sonstiges/startseite/*"} {
		vs, _ := filepath.Glob(filepath.Join(wurzel, muster))
		for _, v := range vs {
			b, err := os.ReadFile(v)
			if err != nil {
				continue
			}
			for _, w := range verboten {
				if strings.Contains(string(b), w) {
					t.Errorf("%s enthält %q", strings.TrimPrefix(v, wurzel+"/"), w)
				}
			}
		}
	}
}

// TestLinks: Relative Links der Hauptdokumente zeigen auf vorhandene Dateien.
func TestLinks(t *testing.T) {
	re := regexp.MustCompile(`\]\(([^)\s]+)\)`)
	for _, datei := range []string{"README.md", "SPEC.md", "PROMPT.md", "PROZESS.md", "DEPENDENCIES.md", "audits/README.md", "docs/dienstkonten.md", "docs/v2.1/planung.md"} {
		b, err := os.ReadFile(filepath.Join(wurzel, datei))
		if err != nil {
			if os.IsNotExist(err) && datei == "PROZESS.md" {
				continue
			}
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			ziel := m[1]
			if strings.Contains(ziel, "://") || strings.HasPrefix(ziel, "#") || strings.HasPrefix(ziel, "mailto:") {
				continue
			}
			ziel, _, _ = strings.Cut(ziel, "#")
			p := filepath.Join(wurzel, filepath.Dir(datei), ziel)
			if _, err := os.Stat(p); err != nil {
				t.Errorf("%s: Link auf %s führt ins Leere", datei, m[1])
			}
		}
	}
}

// Befund F-01, Vorbeugung E2: Der Plattenplan in SPEC 20.1 folgt dem
// Komponentenregister; eine Änderung dort verlangt die Tabelle mit.
func TestPlattenplanTabelle(t *testing.T) {
	spec := lies(t, "SPEC.md")
	alle := map[string]bool{}
	for _, k := range bedarf.Komponenten {
		alle[k.ID] = true
	}
	ohneNC := map[string]bool{}
	for k := range alle {
		ohneNC[k] = k != "nextcloud"
	}
	gpsKarte, _ := bedarf.Nach("gps")
	soll := map[string]uint64{
		"| **Summe ohne wählbare Komponenten** | **":                                                    bedarf.Erstinstallation(nil, 0),
		"| **Summe nur mit Nextcloud (Mindestgröße)** | **":                                             bedarf.Erstinstallation(map[string]bool{"nextcloud": true}, bedarf.NextcloudMin),
		"| **Summe mit allen Komponenten (Nextcloud Mindestgröße)** | **":                               bedarf.Erstinstallation(alle, bedarf.NextcloudMin),
		"| Spielraum während der Einrichtung | ":                                                        bedarf.Spielraum,
		"| Sicherheitsreserve des Festplattenschutzes | ":                                               bedarf.Sicherheitsreserve,
		"| Je gewählter Komponente: Etherpad, Tor-Freigaben, XMPP (je 500 MB) | je ":                    bedarf.VolumeKlein,
		"| Je gewählter Komponente: GPS (Karte, geladen nach der Einrichtung) | ":                       gpsKarte.Daten,
		"| Je gewählter Komponente: Nextcloud (mindestens 5 GB, Größe bei der Installation gewählt) | ": bedarf.NextcloudMin,
	}
	for zeile, b := range soll {
		if !strings.Contains(spec, zeile+bedarf.GiBText(b)) {
			t.Errorf("SPEC 20.1: %q nennt nicht %s", zeile, bedarf.GiBText(b))
		}
	}
	for _, p := range bedarf.Fest {
		if !strings.Contains(spec, " | "+bedarf.GiBText(p.Bytes)+" |") {
			t.Errorf("SPEC 20.1 ohne Posten %q (%s)", p.Name, bedarf.GiBText(p.Bytes))
		}
	}
	for _, k := range bedarf.Komponenten {
		if k.Volume != 0 && k.Volume != bedarf.VolumeKlein {
			t.Errorf("%s: Volume %d nicht in der Tabelle abgebildet", k.ID, k.Volume)
		}
	}
	// Die Summe aus den Bausteinen der Tabelle ergibt die Gesamtsumme.
	if bedarf.Erstinstallation(alle, bedarf.NextcloudMin) != bedarf.FestSumme()+bedarf.Spielraum+bedarf.NextcloudMin+bedarf.VolumesKlein(ohneNC, nil) {
		t.Error("Bausteine und Summe weichen ab")
	}
}

// Befund F-07, Vorbeugung E3: Die vier Hauptdokumente zeichnen keinen
// Verlauf nach (SPEC.md 24.1), nennen in Befehlsvorlagen die aktuelle
// Version und keine „zu implementierenden“ Werkzeuge; SPEC.md enthält den
// Prozess nur als Verweis auf PROZESS.md.
func TestAktuelleFassung(t *testing.T) {
	v := aktuelleVersion(t)
	verlauf := regexp.MustCompile(`[Ss]eit v[0-9]+\.[0-9]+|\((bis|ab) v[0-9]+\.[0-9]+:|zu implementierende|FW_VERSION='(v[0-9.]+)'`)
	for _, datei := range []string{"SPEC.md", "PROZESS.md", "PROMPT.md", "README.md"} {
		for i, zeile := range strings.Split(lies(t, datei), "\n") {
			for _, m := range verlauf.FindAllStringSubmatch(zeile, -1) {
				if m[2] != "" && m[2] == v {
					continue
				}
				t.Errorf("%s:%d: %q", datei, i+1, m[0])
			}
		}
	}
	if !strings.Contains(lies(t, "PROZESS.md"), "FW_VERSION='"+v+"'") {
		t.Error("PROZESS.md 26.2 nennt nicht FW_VERSION der aktuellen Version")
	}
	spec := lies(t, "SPEC.md")
	for _, n := range []string{"22", "25", "26"} {
		if !strings.Contains(spec, "Steht in [PROZESS.md](PROZESS.md), Abschnitt "+n) {
			t.Errorf("SPEC.md: Abschnitt %s ist kein Verweis auf PROZESS.md", n)
		}
		if strings.Contains(spec, "### "+n+".1 ") {
			t.Errorf("SPEC.md enthält Unterabschnitte von %s", n)
		}
	}
	prozess := lies(t, "PROZESS.md")
	for _, h := range []string{"## 22. ", "### 22.4 ", "### 22.6 ", "## 25. ", "## 26. ", "### 26.2 "} {
		if !strings.Contains(prozess, h) {
			t.Errorf("PROZESS.md ohne %q", h)
		}
	}
}

// Vorbeugung E3: Die Dienstmatrix in SPEC 5.9 hat für jedes eigene
// Dienstkonto eine Zeile (Rechte, Grenzen, Folgen einer Übernahme).
func TestDienstmatrix(t *testing.T) {
	spec := lies(t, "SPEC.md")
	i := strings.Index(spec, "### 5.9 Dienstmatrix")
	j := strings.Index(spec, "## 6. ")
	if i < 0 || j < i {
		t.Fatal("SPEC.md: Abschnitt 5.9 Dienstmatrix fehlt")
	}
	matrix := spec[i:j]
	for _, k := range eigeneKonten(t) {
		zeile := ""
		for _, z := range strings.Split(matrix, "\n") {
			if strings.HasPrefix(z, "| `"+k+"` |") {
				zeile = z
			}
		}
		if zeile == "" {
			t.Errorf("Dienstmatrix ohne Konto %s", k)
		} else if n := strings.Count(zeile, "|"); n != 6 {
			t.Errorf("Dienstmatrix %s: %d statt 5 Spalten", k, n-1)
		}
	}
}

// Die Startgröße der Volumes steht auch in den Detailkapiteln (Prüfung v2.6,
// N04): Sie folgt dem Komponentenregister.
func TestVolumeGroessen(t *testing.T) {
	spec := strings.Join(strings.Fields(lies(t, "SPEC.md")), " ")
	mb := fmt.Sprintf("anfangs %d MB", bedarf.VolumeKlein/1_000_000)
	for id, vor := range map[string]string{"torfreigaben": "`/srv/torablage`, ", "xmpp": "eingehängt unter `/srv/xmpp`, ", "etherpad": "auf einem vorab belegten Volume von "} {
		if k, ok := bedarf.Nach(id); !ok || k.Volume != bedarf.VolumeKlein {
			t.Errorf("%s: Startgröße geändert, SPEC und Test nachziehen", id)
		}
		if !strings.Contains(spec, vor+mb) {
			t.Errorf("SPEC nennt für %s nicht %q", id, vor+mb)
		}
	}
	readme := strings.Join(strings.Fields(lies(t, "README.md")), " ")
	if n := strings.Count(readme, mb); n < 4 {
		t.Errorf("README nennt die Startgröße nur %d-mal", n)
	}
}

// Alle Zugänge des Notfallbefehls stehen in README, Installer und SPEC
// (Prüfung v2.6, N03), alle nie gesicherten Komponenten neben dem Vollbackup
// (M01).
func TestZugaengeUndAusschluesse(t *testing.T) {
	readme, code := lies(t, "README.md"), lies(t, "cmd/familienwoelkchen/verwaltung.go")
	m := regexp.MustCompile(`resetZugaenge\s*=\s*\[\]string\{([^}]*)\}`).FindStringSubmatch(code)
	if m == nil {
		t.Fatal("resetZugaenge nicht gefunden")
	}
	namen := regexp.MustCompile(`"([a-z-]+)"`).FindAllStringSubmatch(m[1], -1)
	notfall := readme[strings.Index(readme, "**Alles verloren?**"):]
	notfall = notfall[:strings.Index(notfall, "bewusst nicht.")]
	var alle []string
	for _, n := range namen {
		alle = append(alle, n[1])
		if !strings.Contains(notfall, "`"+n[1]+"`") {
			t.Errorf("README, Notfallweg ohne %q", n[1])
		}
	}
	if !strings.Contains(lies(t, "internal/install/install.go"), "account-reset "+strings.Join(alle, "|")) {
		t.Error("Schlussmeldung des Installers nennt nicht alle Zugänge")
	}
	aus := strings.Join(sicherung.Ausschluesse, "\n")
	for _, k := range strings.FieldsFunc(strings.ReplaceAll(sicherung.NieGesichert, " und ", ","), func(r rune) bool { return r == ',' }) {
		k = strings.TrimSpace(k)
		if !strings.Contains(aus, k+":") {
			t.Errorf("Ausschlüsse ohne %q", k)
		}
		if i := strings.Index(readme, "| Im Vollbackup | Nicht im Vollbackup |"); i < 0 || !strings.Contains(readme[i:i+400], "| "+k+":") {
			t.Errorf("README nennt %q nicht neben dem Vollbackup", k)
		}
	}
}
