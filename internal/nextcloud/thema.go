package nextcloud

// Erscheinungsbild (SPEC.md 10.1, 10.2): Nextcloud erscheint im Stil der
// übrigen Seiten – Name, Akzentfarbe, bei der Neon-Werkstatt der
// Neon-Hintergrund für Anmeldung und Dashboard, bei Matrix ein stehender
// Zeichenregen mit dem dunklen Thema, bei den schlichten Fassungen eine
// einfarbige Fläche und das erzwungene helle oder dunkle Thema,
// Wölkchen als Logo und Favicon. Gesetzt wird alles mit dem mitgelieferten
// Theming über occ; keine zusätzliche App. Die Bilder erzeugen
// tools/nextcloud-thema.py und tools/matrix-regen.py.

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/erscheinungsbild"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

//go:embed thema/hintergrund.svg thema/logo.svg thema/favicon.png thema/logo-hell.svg thema/favicon-hell.png thema/logo-dunkel.svg thema/favicon-dunkel.png thema/hintergrund-matrix.svg thema/logo-matrix.svg thema/favicon-matrix.png
var themaDateien embed.FS

// Werte des Erscheinungsbilds.
const (
	ThemaName   = "FamilienWölkchen"
	ThemaSlogan = "Die eigene Wolke der Familie"
	// themaStandSchluessel hält in der App-Konfiguration fest, welcher Stand
	// zuletzt gesetzt wurde; nur Änderungen rufen occ erneut auf.
	themaStandSchluessel = "familienwoelkchen_stand"
	// OhneHintergrundbild ist der Wert von theming:config background für
	// eine einfarbige Fläche statt eines Bildes.
	OhneHintergrundbild = "backgroundColor"
)

// themaFassung ist das Erscheinungsbild von Nextcloud zu einem Erscheinungsbild
// der übrigen Seiten (SPEC.md 10.1, 10.2).
type themaFassung struct {
	// Farbe ist die Akzentfarbe, Grund die Hintergrundfarbe (mit
	// Hintergrundbild nur, falls es nicht lädt).
	Farbe, Grund string
	// Bilder ordnet die Bildschlüssel von theming:config den Dateien zu;
	// logoheader ist das kleine Logo in der Kopfleiste. Ohne Eintrag für
	// background zeigt Nextcloud eine einfarbige Fläche.
	Bilder [][2]string
	// Modus erzwingt das helle oder dunkle Nextcloud-Thema (enforce_theme);
	// leer lässt jedem Konto die eigene Wahl.
	Modus string
}

func fassung(bild string) themaFassung {
	switch erscheinungsbild.Normal(bild) {
	case erscheinungsbild.Hell:
		return themaFassung{Farbe: "#0e6655", Grund: "#f7f5f0", Modus: "light",
			Bilder: [][2]string{{"logo", "logo-hell.svg"}, {"logoheader", "logo-hell.svg"}, {"favicon", "favicon-hell.png"}}}
	case erscheinungsbild.Dunkel:
		return themaFassung{Farbe: "#e3b766", Grund: "#1c1a17", Modus: "dark",
			Bilder: [][2]string{{"logo", "logo-dunkel.svg"}, {"logoheader", "logo-dunkel.svg"}, {"favicon", "favicon-dunkel.png"}}}
	case erscheinungsbild.Matrix:
		// Der Regen steht hier still: Als bewegtes Hintergrundbild zeichnet der
		// Browser ihn in jedem Einzelbild neu und lastet Geräte dauerhaft aus.
		return themaFassung{Farbe: "#2bff6e", Grund: "#000000", Modus: "dark",
			Bilder: [][2]string{{"background", "hintergrund-matrix.svg"}, {"logo", "logo-matrix.svg"}, {"logoheader", "logo-matrix.svg"}, {"favicon", "favicon-matrix.png"}}}
	}
	// Neon-Werkstatt: Akzent wie der Rand der übrigen Seiten.
	return themaFassung{Farbe: "#7a52ff", Grund: "#0f0820",
		Bilder: [][2]string{{"background", "hintergrund.svg"}, {"logo", "logo.svg"}, {"logoheader", "logo.svg"}, {"favicon", "favicon.png"}}}
}

// themaWerte sind die Textwerte von theming:config.
func themaWerte(domain, bild string) [][2]string {
	f := fassung(bild)
	return [][2]string{{"name", ThemaName}, {"slogan", ThemaSlogan}, {"url", "https://" + domain + "/"},
		{"primary_color", f.Farbe}, {"background_color", f.Grund}}
}

// ThemaStand ist die Prüfsumme über Werte, Bilder und Modus.
func ThemaStand(domain, bild string) string {
	f := fassung(bild)
	h := sha256.New()
	for _, w := range themaWerte(domain, bild) {
		h.Write([]byte(w[0] + "=" + w[1] + "\n"))
	}
	for _, b := range f.Bilder {
		d, _ := themaDateien.ReadFile("thema/" + b[1])
		h.Write([]byte(b[0] + "\n"))
		h.Write(d)
	}
	h.Write([]byte("modus=" + f.Modus + "\n"))
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// ThemaAnwenden setzt das Erscheinungsbild bild, wenn es sich gegenüber dem
// zuletzt gesetzten Stand geändert hat. Die Bilder liegen dafür kurz im
// temporären Verzeichnis von Nextcloud; occ kopiert sie in seine Daten.
func (o Occ) ThemaAnwenden(ctx context.Context, domain, bild string) error {
	stand := ThemaStand(domain, bild)
	if b, err := o.Ausfuehren(ctx, "config:app:get", "theming", themaStandSchluessel); err == nil && strings.TrimSpace(string(b)) == stand {
		return nil
	}
	f := fassung(bild)
	for _, w := range themaWerte(domain, bild) {
		if _, err := o.Ausfuehren(ctx, "theming:config", w[0], w[1]); err != nil {
			return err
		}
	}
	uid, gid, err := KontoUIDGID()
	if err != nil {
		return err
	}
	mitBild := false
	for _, b := range f.Bilder {
		d, err := themaDateien.ReadFile("thema/" + b[1])
		if err != nil {
			return err
		}
		mitBild = mitBild || b[0] == "background"
		// Endung bleibt: Nextcloud erkennt den Typ am Inhalt, die Endung
		// hilft beim Nachvollziehen.
		pfad := filepath.Join(TmpDir, "familienwoelkchen-"+b[0]+filepath.Ext(b[1]))
		if _, err := sysx.WriteFileAtomic(pfad, d, 0o640, uid, gid); err != nil {
			return err
		}
		_, err = o.Ausfuehren(ctx, "theming:config", b[0], pfad)
		os.Remove(pfad)
		if err != nil {
			return err
		}
	}
	if !mitBild {
		if _, err := o.Ausfuehren(ctx, "theming:config", "background", OhneHintergrundbild); err != nil {
			return err
		}
	}
	if f.Modus != "" {
		_, err = o.Ausfuehren(ctx, "config:system:set", "enforce_theme", "--value="+f.Modus)
	} else {
		_, err = o.Ausfuehren(ctx, "config:system:delete", "enforce_theme")
	}
	if err != nil {
		return err
	}
	_, err = o.Ausfuehren(ctx, "config:app:set", "theming", themaStandSchluessel, "--value="+stand)
	return err
}
