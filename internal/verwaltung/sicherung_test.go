package verwaltung

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSicherungsseite(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	seed, _ := c.einrichten(neuPW)
	u.uhr.add(6 * time.Minute)
	archivDir = t.TempDir()
	defer func() { archivDir = "/var/lib/familienwoelkchen-admin/sicherungen" }()
	datei := strings.Repeat("ab", 16) + ".age"
	os.WriteFile(filepath.Join(archivDir, datei), []byte("age-encryption.org/v1 TEST"), 0o600)
	jetzt := u.uhr.now().Unix()
	u.br.daten = map[string]any{
		"status.sicherung": map[string]any{"empfaenger_gesetzt": false, "erinnerung_tage": 30, "letztes_voll": 0, "erinnerung_faellig": true,
			"archive": []map[string]any{{"id": 4, "art": "klein", "zustand": "bereit", "bytes": 26, "erstellt": jetzt, "laeuft_ab": jetzt + 3600}}},
		"sicherung.datei": map[string]any{"id": 4, "datei": datei, "bytes": 26, "erstellt": jetzt, "laeuft_ab": jetzt + 3600},
	}
	b := c.do("GET", "/sicherung", nil).Body.String()
	for _, want := range []string{"Noch kein Empfängerschlüssel", "Vollbackup ist fällig", "noch keines", "abrufbar bis", "nicht enthalten"} {
		if !strings.Contains(b, want) {
			t.Errorf("fehlt %q", want)
		}
	}
	// Schlüssel erzeugen und Herunterladen nur mit frischer Bestätigung.
	wantRedirect(t, c.do("POST", "/sicherung/schluessel", url.Values{"csrf": {c.csrf("/sicherung")}}), "/bestaetigen")
	wantRedirect(t, c.do("POST", "/sicherung/herunterladen", url.Values{"csrf": {c.csrf("/sicherung")}, "id": {"4"}}), "/bestaetigen")
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/konto")
	w := c.do("POST", "/sicherung/schluessel", url.Values{"csrf": {c.csrf("/sicherung")}})
	if w.Code != 200 || !strings.Contains(w.Body.String(), "AGE-SECRET-KEY-1") || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %s", w.Code, w.Header())
	}
	// Der Broker erhält nur den öffentlichen Empfänger, nie den privaten Schlüssel.
	for i, op := range u.br.ops {
		a := fmt.Sprint(u.br.args[i])
		if strings.Contains(a, "AGE-SECRET-KEY") {
			t.Fatal("privater Schlüssel an den Broker übergeben:", op)
		}
		if op == "sicherung.empfaenger" && !strings.Contains(a, "age1") {
			t.Fatal("Empfänger fehlt", a)
		}
	}
	// Ein danach geladene Seite zeigt den Schlüssel nicht erneut.
	if strings.Contains(c.do("GET", "/sicherung", nil).Body.String(), "AGE-SECRET-KEY") {
		t.Fatal("privater Schlüssel erneut angezeigt")
	}
	w = c.do("POST", "/sicherung/herunterladen", url.Values{"csrf": {c.csrf("/sicherung")}, "id": {"4"}})
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment;") || w.Body.String() != "age-encryption.org/v1 TEST" {
		t.Fatalf("%d %v %q", w.Code, w.Header(), w.Body.String())
	}
	// Abgelaufenes oder unbekanntes Archiv: nicht abrufbar.
	delete(u.br.daten, "sicherung.datei")
	u.br.mu.Lock()
	u.br.down = false
	u.br.mu.Unlock()
	u.br.daten["sicherung.datei"] = nil
	delete(u.br.daten, "sicherung.datei")
	if w := c.do("POST", "/sicherung/herunterladen", url.Values{"csrf": {c.csrf("/sicherung")}, "id": {"4"}}); w.Code == 200 && w.Header().Get("Content-Disposition") != "" {
		t.Fatal("ohne Freigabe des Brokers ausgeliefert")
	}
	_ = http.StatusOK
}
