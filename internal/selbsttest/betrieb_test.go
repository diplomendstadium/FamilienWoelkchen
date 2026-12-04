package selbsttest

import (
	"strings"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/u1"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
)

func TestBewerteUpdates(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	tag := func(n int) int64 { return now.Add(-time.Duration(n) * 24 * time.Hour).Unix() }
	geprueft := &u1.Stand{Installiert: version.MustParse("v0.1"), Hoechste: version.MustParse("v0.1"), LetztePruefung: now.Add(-time.Hour), LetzterErfolg: now.Add(-time.Hour)}
	faelle := []struct {
		name   string
		z      updateZustand
		status string
		text   string
	}{
		{"frisch installiert", updateZustand{Installiert: "v0.1", Uhrzeit: "04:00", U2Seit: now.Unix()}, Hinweis, "noch kein Wartungslauf"},
		{"alles aktuell", updateZustand{Installiert: "v0.1", Stand: geprueft, U2Erfolg: tag(1)}, OK, "Debian-Updates zuletzt erfolgreich"},
		{"neue Freigabe wartet", updateZustand{Installiert: "v0.1", Stand: &u1.Stand{Hoechste: version.MustParse("v0.2"), LetztePruefung: now}, U2Erfolg: tag(0)}, OK, "Version v0.2 ist verfügbar"},
		{"U2 überfällig", updateZustand{Installiert: "v0.1", Stand: geprueft, U2Erfolg: tag(4)}, Problem, "vor mehr als drei Tagen"},
		{"U2 nie erfolgreich", updateZustand{Installiert: "v0.1", Stand: geprueft, U2Seit: tag(4)}, Problem, "noch kein Wartungslauf die Debian-Updates erfolgreich"},
		{"U1 zurückgenommen", updateZustand{Installiert: "v0.1", Stand: geprueft, Fehlgeschlagen: "v0.2", U2Erfolg: tag(0)}, Problem, "auf v0.2 ist fehlgeschlagen"},
		{"U1-Suche scheitert", updateZustand{Installiert: "v0.1", Stand: &u1.Stand{LetztePruefung: now, FehlgeschlagenInFolge: 3}, U2Erfolg: tag(0)}, Problem, "3-mal in Folge"},
	}
	for _, f := range faelle {
		p := bewerteUpdates(now, f.z)
		if p.Status != f.status || !strings.Contains(p.Text, f.text) {
			t.Errorf("%s: %s – %s", f.name, p.Status, p.Text)
		}
		if p.Status != OK && p.Schritt == "" {
			t.Errorf("%s: kein nächster Schritt", f.name)
		}
	}
}

func TestBewerteSicherung(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	if p := bewerteSicherung(now, 0, 30); p.Status != Hinweis || !strings.Contains(p.Text, "noch kein Vollbackup") {
		t.Fatal(p)
	}
	if p := bewerteSicherung(now, now.Add(-31*24*time.Hour).Unix(), 30); p.Status != Hinweis || !strings.Contains(p.Text, "älter als die eingestellten 30 Tage") {
		t.Fatal(p)
	}
	if p := bewerteSicherung(now, now.Add(-2*24*time.Hour).Unix(), 30); p.Status != OK {
		t.Fatal(p)
	}
}
