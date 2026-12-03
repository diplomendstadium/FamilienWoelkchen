package verwaltung

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestNextcloudSeite(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	c.einrichten(neuPW)
	u.uhr.add(6 * time.Minute)
	u.br.daten = map[string]any{
		"nextcloud.status": map[string]any{"installiert": true, "version": "35.0.3", "notizen": "6.1.1", "eingehaengt": true,
			"volume_groesse": 22 << 30, "volume_vollstaendig": true, "frei": 1 << 30, "gesamt": 22 << 30, "sperre": "1",
			"pruefung": map[string]any{"zeit": u.uhr.now().Unix(), "abweichungen": []any{}},
			"regeln": []map[string]any{{"regel": "Zwei-Faktor-Anmeldung (TOTP) für alle Konten", "ok": true, "geprueft": true},
				{"regel": "Linkfreigaben nur mit Passwort und höchstens 14 Tagen Ablauf", "ok": false, "geprueft": true}}},
	}
	b := c.do("GET", "/nextcloud", nil).Body.String()
	for _, want := range []string{"Nextcloud 35.0.3", "Notizen 6.1.1", "fast voll", "Speicherschutz aktiv", "eingehalten", "Abweichung",
		"Bytes", "Keine Push-Benachrichtigungen", "faktor-zuruecksetzen", "https://cloud.familie.test/"} {
		if !strings.Contains(b, want) {
			t.Errorf("fehlt %q", want)
		}
	}
	// Auswahl der Sicherung: nur an/aus, mit CSRF.
	u.br.daten["status.sicherung"] = map[string]any{"empfaenger_gesetzt": true, "erinnerung_tage": 30, "nextcloud": true, "nextcloud_installiert": true}
	b = c.do("GET", "/sicherung", nil).Body.String()
	if !strings.Contains(b, "Nextcloud in kleine Sicherungen aufnehmen") || !strings.Contains(b, "Nextcloud (Konten mit Zwei-Faktor-Daten") {
		t.Error("Auswahl fehlt")
	}
	if w := c.do("POST", "/sicherung/auswahl", url.Values{"csrf": {c.csrf("/sicherung")}, "nextcloud": {"vielleicht"}}); w.Code != 400 {
		t.Errorf("ungültige Auswahl: %d", w.Code)
	}
	if w := c.do("POST", "/sicherung/auswahl", url.Values{"nextcloud": {"aus"}}); w.Code < 400 {
		t.Errorf("ohne CSRF: %d", w.Code)
	}
	c.do("POST", "/sicherung/auswahl", url.Values{"csrf": {c.csrf("/sicherung")}, "nextcloud": {"aus"}})
	if op := u.br.ops[len(u.br.ops)-1]; op != "sicherung.auswahl" {
		t.Errorf("letzte Brokeroperation %s", op)
	}
}
