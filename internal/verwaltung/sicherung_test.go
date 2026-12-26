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

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
)

func TestSicherungsseite(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	seed, _ := c.einrichten(neuPW)
	u.uhr.add(6 * time.Minute)
	archivDir = t.TempDir()
	defer func() { archivDir = sicherung.ArchivDir }()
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
	// Ausnahmen stehen direkt beim Vollbackup, die letzte Prüfung daneben
	// (Prüfung v2.6, M01 und N01).
	if v := b[strings.Index(b, "<h2>Vollbackup</h2>"):]; !strings.Contains(v, "Nie enthalten: Tor-Freigaben.") || !strings.Contains(v, "vollständig ausgeliefertes Vollbackup") ||
		!strings.Contains(v, "geprüftes Archiv: <strong>noch keines") {
		t.Error("Vollbackup ohne Ausnahmen oder Prüfstand:", v)
	}
	u.br.daten["status.sicherung"].(map[string]any)["geprueft"] = sicherung.Geprueft{Zeit: jetzt, Erstellt: "2026-12-20", Art: "Vollbackup"}
	if x := c.do("GET", "/sicherung", nil).Body.String(); !strings.Contains(x, "(Vollbackup vom 2026-12-20)") {
		t.Error("letzte Prüfung fehlt")
	}
	if !strings.Contains(b, "sicherungsschluessel neu") {
		t.Error("Hinweis auf den Terminalbefehl fehlt")
	}
	// Die Oberfläche kann den Schlüssel weder erzeugen noch ändern (Audit v2.3, H-1).
	for _, p := range []string{"/sicherung/schluessel", "/sicherung/empfaenger"} {
		if w := c.do("POST", p, url.Values{"csrf": {c.csrf("/sicherung")}, "empfaenger": {"age1x"}}); w.Code < 400 {
			t.Errorf("%s: Status %d", p, w.Code)
		}
	}
	// Herunterladen nur mit frischer Bestätigung.
	wantRedirect(t, c.do("POST", "/sicherung/herunterladen", url.Values{"csrf": {c.csrf("/sicherung")}, "id": {"4"}}), "/bestaetigen")
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/sicherung")
	w := c.do("POST", "/sicherung/herunterladen", url.Values{"csrf": {c.csrf("/sicherung")}, "id": {"4"}})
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

// Umzug (v2.9): Das Häkchen geht an den Broker, der angehaltene Server ist
// deutlich gekennzeichnet und lässt sich mit einem Klick wieder freigeben.
func TestUmzugsseite(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	seed, _ := c.einrichten(neuPW)
	u.uhr.add(6 * time.Minute)
	opt := "--domain familie.test --ipv6 nein --komponenten nextcloud,xmpp"
	u.br.daten = map[string]any{
		"status.sicherung":       map[string]any{"empfaenger_gesetzt": true, "erinnerung_tage": 30, "neuinstallation": opt},
		"sicherung.voll.starten": map[string]any{"fehler": "SICHERUNG_VOLL_BELEGT"},
	}
	b := c.do("GET", "/sicherung", nil).Body.String()
	if !strings.Contains(b, `name="umzug" value="an">`) || !strings.Contains(b, opt) || strings.Contains(b, "angehalten</h2>") {
		t.Fatal(b)
	}
	c.do("POST", "/sicherung/voll", url.Values{"csrf": {c.csrf("/sicherung")}, "umzug": {"an"}})
	c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed))
	c.do("POST", "/sicherung/voll", url.Values{"csrf": {c.csrf("/sicherung")}, "umzug": {"an"}})
	if a := fmt.Sprint(u.br.args[len(u.br.args)-1]); a != "map[mail:false nextcloud:false umzug:true]" {
		t.Fatalf("an den Broker: %s", a)
	}
	st := u.br.daten["status.sicherung"].(map[string]any)
	st["umzug"] = sicherung.UmzugStand{Seit: u.uhr.now().Unix(), Fertig: true, Warteschlange: 2}
	b = c.do("GET", "/sicherung", nil).Body.String()
	for _, want := range []string{"Für den Umzug angehalten", "vollständig ausgeliefert", "2 ausgehende Mails warten", "Umzug abbrechen"} {
		if !strings.Contains(b, want) {
			t.Errorf("fehlt %q", want)
		}
	}
	wantRedirect(t, c.do("POST", "/sicherung/umzug-ende", url.Values{"csrf": {c.csrf("/sicherung")}}), "/sicherung")
	gestartet := false
	for i, op := range u.br.ops {
		gestartet = gestartet || op == "job.starten" && fmt.Sprint(u.br.args[i]) == "map[art:umzug-ende]"
	}
	if !gestartet {
		t.Fatal("Auftrag umzug-ende nicht gestartet")
	}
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
