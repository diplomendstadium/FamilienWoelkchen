package install

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/etherpad"
)

// Die Startseite von pad. erklärt Version und Härtung, ohne die genaue
// Version, einen Verwaltungszugang oder Quelltextlinks zu nennen (SPEC.md 11.1).
func TestPadStartseiteUeberEtherpad(t *testing.T) {
	var b bytes.Buffer
	if err := padStartTpl.Execute(&b, map[string]string{"Domain": "familie.test"}); err != nil {
		t.Fatal(err)
	}
	s := b.String()
	for _, want := range []string{"Über dieses Etherpad", "Etherpad 3,", "Kein Chat", "Kein Import", "Keine fremden Erweiterungen",
		"Keine Verbindungen nach außen", "Keine IP-Adressen", "Grenzen", "Datenbanktreiber", "Löschcode"} {
		if !strings.Contains(s, want) {
			t.Errorf("Startseite ohne %q", want)
		}
	}
	for _, verboten := range []string{"dmin", "erwaltung", "github", "GitHub", "Hausmeister", "sperr"} {
		if strings.Contains(s, verboten) {
			t.Errorf("Startseite nennt %q", verboten)
		}
	}
	if regexp.MustCompile(`Etherpad \d+\.\d`).MatchString(s) {
		t.Error("Startseite nennt die genaue Version")
	}
	// Die Angaben müssen zur Einrichtung passen.
	j, err := etherpad.SettingsJSON(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	for _, muss := range []string{`"exposeVersion": false`, `"disableIPlogging": true`, `"importMaxFileSize": 1`, `"showChat": false`, `"updateCheck": false`, `"pluginCatalog": false`} {
		if !bytes.Contains(j, []byte(muss)) {
			t.Errorf("Einstellungen ohne %s", muss)
		}
	}
}
