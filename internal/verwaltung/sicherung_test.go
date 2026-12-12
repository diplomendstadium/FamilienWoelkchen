package verwaltung

import (
	"bufio"
	"context"
	"fmt"
	"net"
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
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/sicherung")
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

// Vollbackup: Token nur zwischen Verwaltung und Dienst, Strom unverändert an
// den Browser, Erfolg erst nach vollständiger Auslieferung.
func TestVollbackupDownload(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	seed, _ := c.einrichten(neuPW)
	u.uhr.add(6 * time.Minute)
	token := strings.Repeat("7f", 32)
	u.br.daten = map[string]any{
		"status.sicherung":       map[string]any{"empfaenger_gesetzt": true, "erinnerung_tage": 30, "nextcloud_installiert": true, "mail_installiert": true},
		"sicherung.voll.starten": map[string]any{"token": token, "job": 9},
	}
	b := c.do("GET", "/sicherung", nil).Body.String()
	for _, want := range []string{`action="/sicherung/voll"`, "Wartungsmodus", "vorübergehend abgelehnt", `name="mail" value="an"`} {
		if !strings.Contains(b, want) {
			t.Errorf("fehlt %q", want)
		}
	}
	wantRedirect(t, c.do("POST", "/sicherung/voll", url.Values{"csrf": {c.csrf("/sicherung")}, "nextcloud": {"an"}}), "/bestaetigen")
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/sicherung")

	type dienst struct {
		kopf   string
		daten  string
		token  chan string
		fertig chan string
	}
	starte := func(d dienst) {
		vollVerbinden = func(context.Context) (net.Conn, error) {
			a, b := net.Pipe()
			go func() {
				defer b.Close()
				r := bufio.NewReader(b)
				z, _ := r.ReadString('\n')
				d.token <- z
				b.Write([]byte(d.kopf + "\n" + d.daten))
				z, _ = r.ReadString('\n')
				d.fertig <- z
			}()
			return a, nil
		}
	}
	orig := vollVerbinden
	defer func() { vollVerbinden = orig }()
	d := dienst{kopf: `{"laenge":11}`, daten: "age-strom-1", token: make(chan string, 1), fertig: make(chan string, 1)}
	starte(d)
	w := c.do("POST", "/sicherung/voll", url.Values{"csrf": {c.csrf("/sicherung")}, "nextcloud": {"an"}})
	if w.Code != 200 || w.Body.String() != "age-strom-1" || w.Header().Get("Content-Length") != "11" ||
		!strings.HasPrefix(w.Header().Get("Content-Disposition"), `attachment; filename="familienwoelkchen-vollbackup-`) {
		t.Fatalf("%d %v %q", w.Code, w.Header(), w.Body.String())
	}
	if z := <-d.token; z != "TOKEN "+token+"\n" {
		t.Fatalf("Token: %q", z)
	}
	if z := <-d.fertig; z != "FERTIG 11\n" {
		t.Fatalf("Fertigmeldung: %q", z)
	}
	if a := fmt.Sprint(u.br.args[len(u.br.args)-1]); u.br.ops[len(u.br.ops)-1] != "sicherung.voll.starten" || a != "map[mail:false nextcloud:true]" {
		t.Fatalf("Auswahl an den Broker: %s", a)
	}
	// Fehler des Dienstes: keine Datei, sicherer Code.
	d = dienst{kopf: `{"fehler":"SICHERUNG_VOLL_NEXTCLOUD"}`, token: make(chan string, 1), fertig: make(chan string, 1)}
	starte(d)
	w = c.do("POST", "/sicherung/voll", url.Values{"csrf": {c.csrf("/sicherung")}, "mail": {"an"}})
	if w.Code != 500 || w.Header().Get("Content-Disposition") != "" || !strings.Contains(w.Body.String(), "SICHERUNG_VOLL_NEXTCLOUD") {
		t.Fatalf("Fehler: %d %v", w.Code, w.Header())
	}
	// Belegt: verständliche Meldung, kein Verbindungsversuch.
	u.br.daten["sicherung.voll.starten"] = map[string]any{"fehler": "SICHERUNG_VOLL_BELEGT"}
	vollVerbinden = func(context.Context) (net.Conn, error) { t.Fatal("verbunden trotz belegt"); return nil, nil }
	if w := c.do("POST", "/sicherung/voll", url.Values{"csrf": {c.csrf("/sicherung")}, "mail": {"an"}}); w.Code != 409 {
		t.Fatalf("belegt: %d", w.Code)
	}
}
