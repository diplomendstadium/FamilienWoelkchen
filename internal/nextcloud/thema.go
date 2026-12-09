package nextcloud

// Erscheinungsbild (SPEC.md 10.2): Nextcloud erscheint im Stil der übrigen
// Seiten – Name, Akzentfarbe, Neon-Hintergrund für Anmeldung und Dashboard,
// Wölkchen als Logo und Favicon. Gesetzt wird alles mit dem mitgelieferten
// Theming über occ; keine zusätzliche App. Die Bilder erzeugt
// tools/nextcloud-thema.py.

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

//go:embed thema/hintergrund.svg thema/logo.svg thema/favicon.png
var themaDateien embed.FS

// Werte des Erscheinungsbilds.
const (
	ThemaName   = "FamilienWölkchen"
	ThemaSlogan = "Die eigene Wolke der Familie"
	// ThemaFarbe ist die Akzentfarbe (Rand der übrigen Seiten),
	// ThemaGrund die Hintergrundfarbe, falls das Bild nicht lädt.
	ThemaFarbe = "#7a52ff"
	ThemaGrund = "#0f0820"
	// themaStandSchluessel hält in der App-Konfiguration fest, welcher Stand
	// zuletzt gesetzt wurde; nur Änderungen rufen occ erneut auf.
	themaStandSchluessel = "familienwoelkchen_stand"
)

// themaBilder ordnet die Bildschlüssel von theming:config den Dateien zu.
// logoheader ist das kleine Logo in der Kopfleiste.
var themaBilder = []struct{ Schluessel, Datei string }{
	{"background", "hintergrund.svg"}, {"logo", "logo.svg"}, {"logoheader", "logo.svg"}, {"favicon", "favicon.png"},
}

// themaWerte sind die Textwerte von theming:config.
func themaWerte(domain string) [][2]string {
	return [][2]string{{"name", ThemaName}, {"slogan", ThemaSlogan}, {"url", "https://" + domain + "/"},
		{"primary_color", ThemaFarbe}, {"background_color", ThemaGrund}}
}

// ThemaStand ist die Prüfsumme über Werte und Bilder.
func ThemaStand(domain string) string {
	h := sha256.New()
	for _, w := range themaWerte(domain) {
		h.Write([]byte(w[0] + "=" + w[1] + "\n"))
	}
	for _, b := range themaBilder {
		d, _ := themaDateien.ReadFile("thema/" + b.Datei)
		h.Write([]byte(b.Schluessel + "\n"))
		h.Write(d)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// ThemaAnwenden setzt das Erscheinungsbild, wenn es sich gegenüber dem
// zuletzt gesetzten Stand geändert hat. Die Bilder liegen dafür kurz im
// temporären Verzeichnis von Nextcloud; occ kopiert sie in seine Daten.
func (o Occ) ThemaAnwenden(ctx context.Context, domain string) error {
	stand := ThemaStand(domain)
	if b, err := o.Ausfuehren(ctx, "config:app:get", "theming", themaStandSchluessel); err == nil && strings.TrimSpace(string(b)) == stand {
		return nil
	}
	for _, w := range themaWerte(domain) {
		if _, err := o.Ausfuehren(ctx, "theming:config", w[0], w[1]); err != nil {
			return err
		}
	}
	uid, gid, err := KontoUIDGID()
	if err != nil {
		return err
	}
	for _, b := range themaBilder {
		d, err := themaDateien.ReadFile("thema/" + b.Datei)
		if err != nil {
			return err
		}
		// Endung bleibt: Nextcloud erkennt den Typ am Inhalt, die Endung
		// hilft beim Nachvollziehen.
		pfad := filepath.Join(TmpDir, "familienwoelkchen-"+b.Schluessel+filepath.Ext(b.Datei))
		if _, err := sysx.WriteFileAtomic(pfad, d, 0o640, uid, gid); err != nil {
			return err
		}
		_, err = o.Ausfuehren(ctx, "theming:config", b.Schluessel, pfad)
		os.Remove(pfad)
		if err != nil {
			return err
		}
	}
	_, err = o.Ausfuehren(ctx, "config:app:set", "theming", themaStandSchluessel, "--value="+stand)
	return err
}
