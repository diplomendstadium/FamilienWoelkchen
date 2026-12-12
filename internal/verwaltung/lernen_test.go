package verwaltung

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/konto"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lernen"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
)

// Adminseite „Lernspiele“ (SPEC.md 10.5) gegen einen echten Dienst der
// Lernspiele: Zustand und DNS, Codes als Abreißliste nur mit frischer
// Bestätigung, Konten löschen und neues Passwort, Statistik mit Schwelle.
func TestLernenSeite(t *testing.T) {
	u := neueUmgebung(t, "admin")
	c := u.client()
	seed, _ := c.einrichten(neuPW)
	u.uhr.add(6 * time.Minute)

	st, err := lernen.Oeffnen(filepath.Join(t.TempDir(), "lernen.db"), bytes.Repeat([]byte{3}, 32))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Schliessen() })
	st.SetNow(u.uhr.now)
	ls, err := lernen.NeuerServer(lernen.Konfig{Hauptdomain: "familie.test", Argon2: konto.Argon2Params{MemoryKiB: 19 * 1024, Time: 2, Threads: 1}, Now: u.uhr.now}, st)
	if err != nil {
		t.Fatal(err)
	}
	ops := ls.Ops()
	var rpcOps []string
	u.s.cfg.Lokal = func(ctx context.Context, socket, op string, args, aus any) error {
		if socket != lernen.RPCSocket {
			t.Fatalf("Socket %s", socket)
		}
		rpcOps = append(rpcOps, op)
		if args == nil {
			args = struct{}{}
		}
		a, _ := json.Marshal(args)
		raw, _ := json.Marshal(lokalrpc.Anfrage{V: 1, Op: op, Args: a})
		ant := lokalrpc.Verteile(ctx, ops, "fw-admin", raw)
		if !ant.OK {
			return &lokalrpc.Fehler{Code: ant.Code, Meldung: ant.Meldung}
		}
		if aus != nil && len(ant.Daten) > 0 {
			return json.Unmarshal(ant.Daten, aus)
		}
		return nil
	}

	// Gewählt, DNS fehlt noch.
	u.br.daten = map[string]any{"lernen.status": map[string]any{"gewaehlt": true, "dienst": "active", "ipv4": "198.51.100.10", "ipv6": "",
		"pruefung": map[string]any{"aktiv": false, "geprueft": u.uhr.now().Unix(), "befund": []string{"lernen.familie.test: kein A-Eintrag"}}}}
	b := c.do("GET", "/lernen", nil).Body.String()
	for _, want := range []string{"https://lernen.familie.test/", "wartet auf den DNS-Eintrag", "198.51.100.10", "keiner (dieser Server nutzt kein IPv6)",
		"kein A-Eintrag", "Jetzt prüfen", "1x1@familie.test", "erdkundig@familie.test", "Noch keine Konten", "Lernspiele abwählen", "unter 5"} {
		if !strings.Contains(b, want) {
			t.Errorf("Seite ohne %q", want)
		}
	}
	if strings.Contains(b, "Lernspiele wählen</button>") {
		t.Error("Wählen trotz Wahl angeboten")
	}

	// Codes: ohne frische Bestätigung zur Bestätigung, kein Dienstaufruf.
	n := len(rpcOps)
	v := url.Values{"csrf": {c.csrf("/lernen")}, "aktion": {"anlegen"}, "bezeichnung": {"Klasse 3b"}, "anzahl": {"3"}}
	wantRedirect(t, c.do("POST", "/lernen/stapel", v), "/bestaetigen")
	for _, op := range rpcOps[n:] {
		if op == "stapel.anlegen" {
			t.Fatal("Codes ohne Bestätigung erzeugt")
		}
	}
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/lernen")
	v.Set("csrf", c.csrf("/lernen"))
	v.Set("anzahl", "501")
	wantRedirect(t, c.do("POST", "/lernen/stapel", v), "/lernen#codes")
	v.Set("anzahl", "3")
	w := c.do("POST", "/lernen/stapel", v)
	liste := w.Body.String()
	codes := regexp.MustCompile(`Einladungscode:\s+(\S+)`).FindAllStringSubmatch(liste, -1)
	if w.Code != 200 || len(codes) != 3 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") ||
		w.Header().Get("Content-Disposition") != `attachment; filename="einladungscodes-klasse-3b.txt"` || w.Header().Get("Cache-Control") != "no-store" ||
		!strings.Contains(liste, "https://lernen.familie.test/") || !strings.Contains(liste, "1x1@familie.test") || !strings.Contains(liste, "✂") {
		t.Fatalf("Abreißliste %d %v:\n%s", w.Code, w.Header(), liste)
	}

	// Ein Kind legt mit einem Code ein Konto an.
	id, err := st.KontoAnlegen(context.Background(), "Mia_3b", "{ARGON2ID}x", lernen.CodeNormalisieren(codes[0][1]))
	if err != nil {
		t.Fatal(err)
	}
	b = c.do("GET", "/lernen", nil).Body.String()
	for _, want := range []string{"Klasse 3b", "Mia_3b", "Widerrufen", "Sofort löschen"} {
		if !strings.Contains(b, want) {
			t.Errorf("Seite ohne %q", want)
		}
	}

	// Neues Passwort: zu kurz abgelehnt, sonst gesetzt.
	pv := url.Values{"csrf": {c.csrf("/lernen")}, "aktion": {"passwort"}, "id": {itoa(id)}, "name": {"Mia_3b"}, "passwort": {"kurz"}}
	wantRedirect(t, c.do("POST", "/lernen/konto", pv), "/lernen#konten")
	if k, _ := st.KontoNachID(context.Background(), id); k.Pruefwert != "{ARGON2ID}x" {
		t.Fatal("zu kurzes Passwort gesetzt")
	}
	pv.Set("passwort", "neues-passwort")
	pv.Set("csrf", c.csrf("/lernen"))
	wantRedirect(t, c.do("POST", "/lernen/konto", pv), "/lernen#konten")
	if k, _ := st.KontoNachID(context.Background(), id); k.Pruefwert == "{ARGON2ID}x" {
		t.Fatal("Passwort nicht gesetzt")
	}
	if b := c.do("GET", "/lernen", nil).Body.String(); !strings.Contains(b, "Das neue Passwort für „Mia_3b“ gilt ab sofort") {
		t.Error("Hinweis zum Passwort fehlt")
	}

	// Stapel widerrufen: übrige Codes ungültig.
	sl, _ := st.StapelListe(context.Background())
	wantRedirect(t, c.do("POST", "/lernen/stapel", url.Values{"csrf": {c.csrf("/lernen")}, "aktion": {"widerrufen"}, "id": {itoa(sl[0].ID)}}), "/lernen#codes")
	if err := st.CodeVorpruefen(context.Background(), lernen.CodeNormalisieren(codes[1][1])); err == nil {
		t.Error("Code nach Widerruf gültig")
	}

	// Konto sofort löschen.
	wantRedirect(t, c.do("POST", "/lernen/konto", url.Values{"csrf": {c.csrf("/lernen")}, "aktion": {"loeschen"}, "id": {itoa(id)}, "name": {"Mia_3b"}}), "/lernen#konten")
	if k, _ := st.KontoNachID(context.Background(), id); k != nil {
		t.Fatal("Konto nicht gelöscht")
	}

	// Ungültige Aktionen.
	if w := c.do("POST", "/lernen/konto", url.Values{"csrf": {c.csrf("/lernen")}, "aktion": {"sperren"}, "id": {"1"}}); w.Code != 400 {
		t.Errorf("unbekannte Kontoaktion: %d", w.Code)
	}
	if w := c.do("POST", "/lernen", url.Values{"csrf": {c.csrf("/lernen")}, "aktion": {"loeschen"}}); w.Code != 400 {
		t.Errorf("unbekannter Auftrag: %d", w.Code)
	}

	// Abwahl nur mit Häkchen; dann Auftrag.
	u.br.daten["job.starten"] = map[string]any{"id": 9}
	nb := len(u.br.ops)
	wantRedirect(t, c.do("POST", "/lernen", url.Values{"csrf": {c.csrf("/lernen")}, "aktion": {"abwaehlen"}}), "/lernen")
	for _, op := range u.br.ops[nb:] {
		if op == "job.starten" {
			t.Fatal("Abwahl ohne Häkchen")
		}
	}
	wantRedirect(t, c.do("POST", "/lernen", url.Values{"csrf": {c.csrf("/lernen")}, "aktion": {"abwaehlen"}, "verstanden": {"ja"}}), "/lernen")
	if a := u.br.args[len(u.br.args)-1].(map[string]string); a["art"] != "lernen-abwahl" {
		t.Errorf("Jobart %v", a)
	}

	// Abgewählt: Wählen angeboten, kein Dienstaufruf.
	u.br.daten["lernen.status"] = map[string]any{"gewaehlt": false, "dienst": "inactive", "ipv4": "198.51.100.10", "ipv6": "2001:db8::1"}
	n = len(rpcOps)
	b = c.do("GET", "/lernen", nil).Body.String()
	if !strings.Contains(b, "Lernspiele wählen</button>") || !strings.Contains(b, "2001:db8::1") || strings.Contains(b, "Einladungscodes</h2>") || len(rpcOps) != n {
		t.Errorf("abgewählt: rpc=%v\n%s", rpcOps[n:], b)
	}
}

func itoa(i int64) string { return strconv.FormatInt(i, 10) }
