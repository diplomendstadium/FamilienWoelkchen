package verwaltung

import (
	"context"
	"encoding/json"
	"html"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
)

// mailUmgebung verbindet die Oberfläche in-process mit einem echten
// Maildienst; Broker und Platte sind ersetzt.
func mailUmgebung(t *testing.T) (*umgebung, *mail.Dienst, *[]string) {
	u := neueUmgebung(t, "mail")
	dir := t.TempDir()
	st, err := mail.OeffneStore(filepath.Join(dir, "mail.db"), "familie.test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.DB.Close() })
	var aufrufe []string
	d := &mail.Dienst{K: mail.Konfig{Domain: "familie.test", IPv4: "203.0.113.5"}, S: st,
		ZugangPfad: filepath.Join(dir, "zugaenge"), PostfachPfad: filepath.Join(dir, "postfaecher"),
		Frei: func() (int64, error) { return 30 << 30, nil },
		Broker: func(_ context.Context, op string, args, aus any) error {
			if op == "ereignis.melden" {
				return nil // nebenläufig; hier nicht aufgezeichnet
			}
			aufrufe = append(aufrufe, op)
			if op == "mail.belegung" {
				// Sammelpostfach zu 95 % belegt, alle anderen leer.
				out := map[string]map[string]int64{}
				for _, id := range args.(map[string][]int64)["ids"] {
					out[strconv.FormatInt(id, 10)] = map[string]int64{"bytes": 0}
				}
				out["1"] = map[string]int64{"bytes": 950_000_000, "mails": 12}
				b, _ := json.Marshal(out)
				return json.Unmarshal(b, aus)
			}
			return nil
		},
		Logf: func(string, ...any) {}}
	if err := d.Vorbereiten(context.Background()); err != nil {
		t.Fatal(err)
	}
	ops := d.Ops()
	u.s.cfg.Lokal = func(ctx context.Context, socket, op string, args, aus any) error {
		if socket != mail.Socket {
			t.Errorf("falscher Socket %s", socket)
		}
		if args == nil {
			args = struct{}{}
		}
		a, _ := json.Marshal(args)
		raw, _ := json.Marshal(lokalrpc.Anfrage{V: 1, Op: op, Args: a})
		ant := lokalrpc.Verteile(ctx, ops, "fw-mail", raw)
		if !ant.OK {
			return &lokalrpc.Fehler{Code: ant.Code, Meldung: ant.Meldung}
		}
		if aus != nil && len(ant.Daten) > 0 {
			return json.Unmarshal(ant.Daten, aus)
		}
		return nil
	}
	return u, d, &aufrufe
}

func TestMailOberflaeche(t *testing.T) {
	u, d, aufrufe := mailUmgebung(t)
	c := u.client()
	seed, _ := c.einrichten(neuPW)
	u.uhr.add(6 * time.Minute)

	b := c.do("GET", "/", nil).Body.String()
	for _, want := range []string{"familie.test", "Einrichtung offen", "Port 25 noch nicht nachgewiesen", "Mails der letzten 12 Monate", "Ganzer Server", "sammelpostfach@mail.familie.test",
		"noch keine Zugangsdaten", "zu 95 % belegt"} {
		if !strings.Contains(b, want) {
			t.Errorf("Startseite ohne %q", want)
		}
	}
	// Die VPN-Seiten gibt es hier nicht, die Mailseiten nicht in der VPN-Oberfläche.
	if w := c.do("GET", "/dns", nil); w.Code != 404 {
		t.Errorf("VPN-Seite in der Mailoberfläche: %d", w.Code)
	}

	// Domainseite zeigt die Sollwerte schon vor der ersten Prüfung.
	b = c.do("GET", "/domains/1", nil).Body.String()
	for _, want := range []string{"10 mail.familie.test", "v=spf1 a:mail.familie.test -all", "fw1._domainkey.familie.test", "v=DKIM1; k=rsa; p=", "p=reject", "noch nicht geprüft"} {
		if !strings.Contains(html.UnescapeString(b), want) {
			t.Errorf("Domainseite ohne %q", want)
		}
	}

	// Weitere Domain mit Unicode; Nachweis erscheint.
	w := c.post("/domains", "name", "Bücher.test")
	if loc := w.Header().Get("Location"); loc != "/domains/2" {
		t.Fatalf("Anlegen: %d %q", w.Code, loc)
	}
	b = c.do("GET", "/domains/2", nil).Body.String()
	if !strings.Contains(b, "bücher.test") || !strings.Contains(b, "_familienwoelkchen.xn--bcher-kva.test") || !strings.Contains(b, "Nachweis offen") {
		t.Errorf("weitere Domain:\n%s", b)
	}

	// Alias anlegen, doppelt mit verständlicher Meldung.
	wantRedirect(t, c.post("/domains/1", "aktion", "alias", "lokalteil", "Anna"), "/domains/1")
	wantRedirect(t, c.post("/domains/1", "aktion", "alias", "lokalteil", "anna"), "/domains/1")
	if b := c.do("GET", "/domains/1", nil).Body.String(); !strings.Contains(b, "Diesen Alias gibt es schon") || !strings.Contains(b, "anna@familie.test") {
		t.Errorf("Alias:\n%s", b)
	}

	// Kontaktadressen der Lernspiele mit deutlichem Hinweis.
	if b := c.do("GET", "/domains/1", nil).Body.String(); !strings.Contains(b, "Kontaktadressen der Lernspiele") ||
		!strings.Contains(b, "<code>1x1@familie.test</code> und <code>erdkundig@familie.test</code>") {
		t.Errorf("Lernspiele-Hinweis fehlt:\n%s", b)
	}
	anna, err := d.S.AliasAdresse(context.Background(), "anna", "familie.test")
	if err != nil {
		t.Fatal(err)
	}
	annaID := strconv.FormatInt(anna.ID, 10)

	// Postfach anlegen: Passwort genau einmal in der Antwort.
	w = c.post("/postfaecher/neu", "alias", annaID, "domain", "1", "kontingent", "500", "grenze", "20")
	b = w.Body.String()
	m := regexp.MustCompile(`<code class="geheim">([A-Za-z0-9]{32})</code>`).FindStringSubmatch(b)
	if w.Code != 200 || m == nil || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Zugangsseite %d:\n%s", w.Code, b)
	}
	ps, _ := d.S.Postfaecher(context.Background())
	if len(ps) != 2 || ps[1].Login != "anna@familie.test" || ps[1].Kontingent != 500_000_000 || !mail.PruefwertPasst(ps[1].Pruefwert, m[1]) {
		t.Fatalf("Postfach: %+v", ps)
	}
	if strings.Contains(c.do("GET", "/postfaecher/2", nil).Body.String(), m[1]) {
		t.Fatal("Passwort erneut abrufbar")
	}

	// Zugangsdaten ersetzen verlangt Häkchen und frische Bestätigung.
	wantRedirect(t, c.post("/postfaecher/2", "aktion", "zugang"), "/postfaecher/2")
	if v, _ := d.S.PostfachNach(context.Background(), 2); v.Version != 1 {
		t.Fatal("Zugang ohne Häkchen ersetzt")
	}
	wantRedirect(t, c.post("/postfaecher/2", "aktion", "zugang", "verstanden", "ersetzen"), "/bestaetigen")
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/postfaecher/2")
	*aufrufe = nil
	b = c.post("/postfaecher/2", "aktion", "zugang", "verstanden", "ersetzen").Body.String()
	m2 := regexp.MustCompile(`<code class="geheim">([A-Za-z0-9]{32})</code>`).FindStringSubmatch(b)
	if m2 == nil || m2[1] == m[1] || !strings.Contains(b, "Bestehende Verbindungen") {
		t.Fatalf("Zugang neu:\n%s", b)
	}
	if n := len(*aufrufe); n == 0 || (*aufrufe)[n-1] != "mail.sitzungen.beenden" {
		t.Errorf("Broker: %v", *aufrufe)
	}

	// Sammelpostfach: erstmalige Zugangsdaten ohne Bestätigung.
	u.uhr.add(10 * time.Minute)
	b = c.post("/postfaecher/1", "aktion", "zugang").Body.String()
	if !strings.Contains(b, "sammelpostfach@mail.familie.test") || !strings.Contains(b, `<code class="geheim">`) {
		t.Errorf("Sammelpostfach:\n%s", b)
	}

	// Kontingent über dem Plattenplan wird erklärt abgelehnt.
	wantRedirect(t, c.post("/postfaecher/2", "aktion", "einstellen", "kontingent", "40000", "grenze", "20"), "/postfaecher/2")
	if b := c.do("GET", "/postfaecher/2", nil).Body.String(); !strings.Contains(b, "Plattenplan") {
		t.Errorf("Plattenplan nicht erklärt:\n%s", b)
	}

	// Postfach entfernen: Häkchen, frische Bestätigung, dann Broker.
	wantRedirect(t, c.post("/postfaecher/2", "aktion", "entfernen", "verstanden", "ja"), "/bestaetigen")
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/postfaecher/2")
	*aufrufe = nil
	wantRedirect(t, c.post("/postfaecher/2", "aktion", "entfernen", "verstanden", "ja"), "/")
	if strings.Join(*aufrufe, ",") != "mail.sitzungen.beenden,mail.postfach.loeschen" {
		t.Errorf("Broker: %v", *aufrufe)
	}
	if w := c.do("GET", "/postfaecher/2", nil); w.Code != 503 || !strings.Contains(w.Body.String(), "gibt es nicht") {
		t.Errorf("entferntes Postfach: %d", w.Code)
	}

	// Port 25: Prüfadresse erscheint mit Gültigkeit; ausgehende Prüfung
	// ohne erreichbare Ziele bleibt offen.
	wantRedirect(t, c.post("/port25", "aktion", "adresse"), "/")
	b = c.do("GET", "/", nil).Body.String()
	if !regexp.MustCompile(`pruefung-[0-9a-f]{16}@mail\.familie\.test`).MatchString(b) || !strings.Contains(b, "Gültig bis") {
		t.Errorf("Prüfadresse:\n%s", b)
	}
	wantRedirect(t, c.post("/port25", "aktion", "pruefen"), "/")
	if b := c.do("GET", "/", nil).Body.String(); !strings.Contains(b, "Port 25 ausgehend ist nicht nachgewiesen") {
		t.Errorf("ausgehende Prüfung:\n%s", b)
	}

	// Alias sperren und löschen nur mit frischer Bestätigung (Audit v2.3, N-3).
	u.uhr.add(6 * time.Minute)
	for _, a := range []string{"sperren", "alias_loeschen"} {
		wantRedirect(t, c.post("/domains/1", "aktion", a, "alias", annaID), "/bestaetigen")
	}
	if got := d.Tabellen()[mail.MapAliase](context.Background(), "anna@familie.test"); got == mail.Gefunden(mail.VerworfenAdresse) {
		t.Error("ohne Bestätigung gesperrt")
	}
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/domains/1")
	// Alias sperren und Sammelpostfach-Standardabsender.
	wantRedirect(t, c.post("/domains/1", "aktion", "sperren", "alias", annaID), "/domains/1")
	if b := c.do("GET", "/domains/1", nil).Body.String(); !strings.Contains(b, "gesperrt") || !strings.Contains(b, "Entsperren") {
		t.Error("Sperre nicht angezeigt")
	}
	if got := d.Tabellen()[mail.MapAliase](context.Background(), "anna@familie.test"); got != mail.Gefunden(mail.VerworfenAdresse) {
		t.Errorf("Sperre nicht wirksam: %+v", got)
	}
}

func TestMailTestblock(t *testing.T) {
	u, d, aufrufe := mailUmgebung(t)
	ctx := context.Background()
	c := u.client()
	seed, _ := c.einrichten(neuPW)
	u.uhr.add(6 * time.Minute)

	// Vor der Aktivierung gibt es kein Formular.
	if b := c.do("GET", "/domains/1", nil).Body.String(); !strings.Contains(b, "erst, wenn die Domain aktiv ist") {
		t.Error("Formular auf inaktiver Domain")
	}
	d.S.DNSSpeichern(ctx, 1, "", true, true)
	d.S.EinstellungSetzen(ctx, mail.EinstellungPort25, "ja")
	b := c.do("GET", "/domains/1", nil).Body.String()
	if !strings.Contains(b, `action="/testbloecke/neu"`) || !strings.Contains(b, `value="50"`) {
		t.Fatalf("Formular fehlt:\n%s", b)
	}

	ablauf := time.Now().In(berlin).AddDate(0, 0, 7).Format(time.DateOnly)
	w := c.post("/testbloecke/neu", "domain", "1", "anzahl", "2", "ablauf", ablauf, "kontingent", "50", "grenze", "10", "name", "Kurs <A>")
	b = w.Body.String()
	pw := regexp.MustCompile(`\nPasswort: ([a-zäöüß]+(?:-[a-zäöüß]+){4})\n`).FindAllStringSubmatch(b, -1)
	text := regexp.MustCompile(`(?s)<pre class="klartext"[^>]*>(.*?)</pre>`).FindStringSubmatch(b)
	if text == nil || regexp.MustCompile(`(?m)^[ \t]`).MatchString(text[1]) || strings.Contains(text[1], "<") {
		t.Fatalf("Zugangsliste ohne schlichten Text:\n%s", b)
	}
	if w.Code != 200 || len(pw) != 2 || w.Header().Get("Cache-Control") != "no-store" ||
		!strings.Contains(b, "Gültig bis einschließlich "+datumText(ablauf)+"; danach werden Adresse und alle Mails gelöscht.") ||
		!strings.Contains(b, "„Kurs &lt;A&gt;“\nDomain: familie.test\n") || !strings.Contains(b, "\nPosteingang (IMAP): mail.familie.test, Port 993, SSL/TLS\n") || strings.Count(b, "\nE-Mail-Adresse: ") != 2 {
		t.Fatalf("Zugangsliste %d:\n%s", w.Code, b)
	}

	// Übersicht und Domain zeigen eine Zeile, nicht die Adressen.
	ps, _ := d.S.Postfaecher(ctx)
	var test []string
	for _, p := range ps {
		if p.Art == "test" {
			test = append(test, p.Login)
		}
	}
	if len(test) != 2 {
		t.Fatalf("Postfächer: %+v", ps)
	}
	for _, pfad := range []string{"/", "/domains/1"} {
		b := c.do("GET", pfad, nil).Body.String()
		if !strings.Contains(b, "Testadressen-Block „Kurs &lt;A&gt;“") || strings.Contains(b, test[0]) {
			t.Errorf("%s:\n%s", pfad, b)
		}
	}
	b = c.do("GET", "/testbloecke/1", nil).Body.String()
	if !strings.Contains(b, test[0]) || !strings.Contains(b, test[1]) || strings.Contains(b, pw[0][1]) || !strings.Contains(b, "Ablaufdatum ändern") {
		t.Fatalf("Detailseite:\n%s", b)
	}

	// Ablauf ändern ohne Bestätigung; ungültig mit Erklärung.
	wantRedirect(t, c.post("/testbloecke/1", "aktion", "ablauf", "ablauf", "2000-01-01"), "/testbloecke/1")
	if b := c.do("GET", "/testbloecke/1", nil).Body.String(); !strings.Contains(b, "frühestens morgen") {
		t.Errorf("Ablauf nicht erklärt:\n%s", b)
	}

	// Neu erzeugen: Häkchen und frische Bestätigung, dann neue Liste.
	u.uhr.add(10 * time.Minute)
	wantRedirect(t, c.post("/testbloecke/1", "aktion", "zugang"), "/testbloecke/1")
	wantRedirect(t, c.post("/testbloecke/1", "aktion", "zugang", "verstanden", "ersetzen"), "/bestaetigen")
	wantRedirect(t, c.post("/bestaetigen", "passwort", neuPW, "code", c.totpCode(seed)), "/testbloecke/1")
	b = c.post("/testbloecke/1", "aktion", "zugang", "verstanden", "ersetzen").Body.String()
	if !strings.Contains(b, "Alle bisherigen Passwörter des Blocks sind ungültig") || strings.Contains(b, pw[0][1]) {
		t.Fatalf("neu:\n%s", b)
	}

	// Sofort löschen, dann Aliase entfernen.
	*aufrufe = nil
	wantRedirect(t, c.post("/testbloecke/1", "aktion", "loeschen", "verstanden", "ja"), "/testbloecke/1")
	d.HintergrundWarten()
	if strings.Count(strings.Join(*aufrufe, ","), "mail.postfach.loeschen") != 2 {
		t.Errorf("Broker: %v", *aufrufe)
	}
	b = c.do("GET", "/testbloecke/1", nil).Body.String()
	if !strings.Contains(b, "2 Adressen bleiben als gesperrte Aliase") || !strings.Contains(b, "Gesperrte Aliase endgültig entfernen") {
		t.Fatalf("nach Löschen:\n%s", b)
	}
	wantRedirect(t, c.post("/testbloecke/1", "aktion", "aliase_entfernen", "verstanden", "ja"), "/")
	if w := c.do("GET", "/testbloecke/1", nil); w.Code != 503 {
		t.Errorf("Block noch da: %d", w.Code)
	}
}

func TestSchlangeText(t *testing.T) {
	for _, x := range []struct {
		w      *mail.Warteschlange
		teil   string
		klasse string
	}{
		{nil, "noch nicht gemessen", "leise"},
		{&mail.Warteschlange{}, "leer", "gut"},
		{&mail.Warteschlange{Mails: 1, Bytes: 2048}, "1 Mail wartet (2.0 KiB) auf Zustellung; der Server versucht es bis zu 48 Stunden", "warn"},
		{&mail.Warteschlange{Mails: 1200, Bytes: 5 << 20}, "1.200 Mails warten", "warn"},
		{&mail.Warteschlange{Mails: 9, Bytes: mail.QueueBudget}, "voll (9 Mails", "schlecht"},
	} {
		text, klasse := schlangeText(x.w)
		if !strings.Contains(text, x.teil) || klasse != x.klasse {
			t.Errorf("%+v: %q %q", x.w, text, klasse)
		}
	}
}

// Die Port-25-Karte verschwindet, solange beide Richtungen grün sind.
func TestPort25Ruhig(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	gruen := mail.Port25Status{Nachgewiesen: true, AusSeit: 1, EinSeit: 2, AusGeprueft: 3, AusZuletzt: true}
	if !port25Anzeige(gruen, now).Ruhig {
		t.Error("beide grün, nicht ruhig")
	}
	for name, p := range map[string]mail.Port25Status{
		"ein offen":   {AusSeit: 1, AusGeprueft: 3, AusZuletzt: true},
		"gescheitert": {AusSeit: 1, EinSeit: 2, AusGeprueft: 3},
		"prüfadresse": {AusSeit: 1, EinSeit: 2, Pruefadresse: "pruefung-x@mail.familie.test", PruefBis: 4},
	} {
		if port25Anzeige(p, now).Ruhig {
			t.Errorf("%s: ruhig", name)
		}
	}
}
