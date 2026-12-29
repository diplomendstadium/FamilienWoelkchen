package broker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/platte"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
)

func betriebUmgebung(t *testing.T) *time.Time {
	EventPath = t.TempDir() + "/betrieb.db"
	StufePfad = t.TempDir() + "/plattenstufe"
	InstallState = t.TempDir() + "/installation.json"
	os.WriteFile(InstallState, []byte(`{"phase":"fertig","eingaben":{"domain":"familie.test"}}`), 0o600)
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	Now = func() time.Time { return now }
	frei := uint64(20 << 30)
	MessePlatte = func() (platte.Messung, error) {
		return platte.Messung{GesamtBytes: 40 << 30, FreiBytes: frei, FreiInoden: 1e6, GesamtInoden: 2e6}, nil
	}
	StarteUnit = func(context.Context, string) error { return errors.New("nicht im Test") }
	clear(gestartet)
	starts := 0
	StarteJobs = func(context.Context) error { starts++; return nil }
	UnitZustand = func(_ context.Context, u string) string {
		if u == "caddy.service" {
			return "failed"
		}
		return "active"
	}
	Laufzeit = func() (time.Duration, error) { return time.Hour, nil }
	// Die gebündelte Abfrage folgt dem jeweils gesetzten UnitZustand.
	UnitZustaende = func(ctx context.Context, units []string) map[string]string {
		z := map[string]string{}
		for _, u := range units {
			z[u] = UnitZustand(ctx, u)
		}
		return z
	}
	t.Cleanup(func() {
		if evStore != nil {
			evStore.Close()
		}
		evStore, plAut = nil, nil
		Now = time.Now
	})
	return &now
}

func call(t *testing.T, caller, op string, args any) Response {
	t.Helper()
	a, _ := json.Marshal(args)
	if args == nil {
		a = []byte("{}")
	}
	return Dispatch(context.Background(), caller, []byte(fmt.Sprintf(`{"v":1,"op":%q,"args":%s}`, op, a)))
}

func TestBetriebBerechtigungen(t *testing.T) {
	betriebUmgebung(t)
	for _, c := range []struct {
		caller, op string
		args       any
		code       string
	}{
		// Metriken nur von der Überwachung, mit Wertebereich.
		{"fw-admin", "metrik.melden", map[string]int{"minute": 1, "cpu": 1, "ram": 1, "sekunden": 1}, CodeForbidden},
		{"fw-monitor", "metrik.melden", map[string]int64{"minute": time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC).Unix() / 60, "cpu": 2000, "ram": 1, "sekunden": 1}, CodeBadRequest},
		{"fw-monitor", "metrik.melden", map[string]any{"minute": 1, "cpu": 1, "ram": 1, "sekunden": 1, "pfad": "/etc"}, CodeBadRequest},
		// Jobs: nur feste Arten, nur Admin und root.
		{"fw-mail", "job.starten", map[string]string{"art": "selbsttest"}, CodeForbidden},
		{"fw-admin", "job.starten", map[string]string{"art": "/bin/sh"}, CodeBadRequest},
		{"fw-admin", "job.starten", map[string]any{"art": "selbsttest", "argumente": []string{"-x"}}, CodeBadRequest},
		// Die Wiederherstellung legt nur der Root-Befehl restore selbst an.
		{"root", "job.starten", map[string]string{"art": "restore"}, CodeBadRequest},
		{"fw-admin", "job.starten", map[string]string{"art": "restore"}, CodeForbidden},
		// Live-Diagnose meldet nur die Protokollauswertung; Admin kann sie nicht fälschen oder beenden.
		{"fw-admin", "diagnose.melden", map[string]string{"dienst": "caddy", "zustand": "ende"}, CodeForbidden},
		{"root", "diagnose.melden", map[string]string{"dienst": "caddy", "zustand": "beginn"}, CodeForbidden},
		{"fw-protokoll", "diagnose.melden", map[string]string{"dienst": "/etc/shadow", "zustand": "beginn"}, CodeBadRequest},
		// DIAGNOSE_LIVE ist ein Root-Code: über ereignis.melden nicht erzeugbar.
		{"fw-protokoll", "ereignis.melden", map[string]string{"code": "DIAGNOSE_LIVE"}, CodeForbidden},
		// Benachrichtigungen: Sicherheitsereignisse nicht abschaltbar.
		{"fw-admin", "benachrichtigung.einstellen", map[string]any{"art": "sicherheit", "an": false}, CodeBadRequest},
		{"fw-vpn", "benachrichtigung.einstellen", map[string]any{"art": "platte", "an": false}, CodeForbidden},
		// Ereignisse als behoben markieren nur mit Allowlistwerten.
		{"fw-admin", "ereignis.behoben", map[string]string{"code": "DIENST_AUSGEFALLEN", "komponente": "system", "param": "../x"}, CodeBadRequest},
		{"fw-mail", "ereignis.behoben", map[string]string{"code": "DIENST_AUSGEFALLEN", "komponente": "system", "param": "caddy"}, CodeForbidden},
		{"fw-admin", "platte.pruefen", nil, CodeForbidden},
	} {
		if r := call(t, c.caller, c.op, c.args); r.OK || r.Code != c.code {
			t.Errorf("%s %s: %+v, erwartet %s", c.caller, c.op, r, c.code)
		}
	}
}

func TestBetriebAblauf(t *testing.T) {
	now := betriebUmgebung(t)
	min := now.Unix() / 60
	if r := call(t, "fw-monitor", "metrik.melden", map[string]int64{"minute": min, "cpu": 250, "ram": 600, "sekunden": 60}); !r.OK {
		t.Fatal(r)
	}
	// Während einer Installation keine Ausfallmeldungen.
	os.WriteFile(InstallState, []byte(`{"phase":"unvollstaendig"}`), 0o600)
	os.Chtimes(InstallState, now.Add(-29*time.Minute), now.Add(-29*time.Minute))
	if r := call(t, "fw-monitor", "dienste.pruefen", nil); !r.OK || len(r.Daten.(map[string]any)["ausgefallen"].([]string)) != 0 {
		t.Fatal(r)
	}
	// Eine abgebrochene Installation (Zustand länger nicht geschrieben) schweigt
	// nicht auf Dauer: Ausfälle werden wieder vermerkt.
	os.Chtimes(InstallState, now.Add(-31*time.Minute), now.Add(-31*time.Minute))
	if r := call(t, "fw-monitor", "dienste.pruefen", nil); !r.OK || len(r.Daten.(map[string]any)["ausgefallen"].([]string)) == 0 {
		t.Fatal("abgebrochene Installation:", r)
	}
	os.WriteFile(InstallState, []byte(`{"phase":"fertig","eingaben":{"domain":"familie.test"}}`), 0o600)
	if r := call(t, "fw-monitor", "dienste.pruefen", nil); !r.OK {
		t.Fatal(r)
	}
	// Debian-Updates: nach mehr als drei Tagen ohne erfolgreichen Lauf ein Problem,
	// nach einem erfolgreichen Lauf wieder behoben.
	start := *now
	*now = start.Add(73 * time.Hour)
	call(t, "fw-monitor", "dienste.pruefen", nil)
	call(t, "fw-monitor", "dienste.pruefen", nil)
	ev0 := call(t, "fw-admin", "ereignisse.liste", nil)
	b0, _ := json.Marshal(ev0.Daten)
	if !strings.Contains(string(b0), `"U2_UPDATES_UEBERFAELLIG"`) {
		t.Fatalf("%s", b0)
	}
	st0, _ := events()
	betriebdb.SetzeEinstellung(context.Background(), st0.DB(), "u2.letzter_erfolg", fmt.Sprint(now.Unix()), *now)
	call(t, "fw-monitor", "dienste.pruefen", nil)
	if o, _ := st0.Offen(context.Background(), "U2_UPDATES_UEBERFAELLIG"); len(o) != 0 {
		t.Fatal("nach erfolgreichem Lauf weiter offen")
	}
	*now = start
	// Platte: D0, dann knapp → D2 mit Ereignis.
	if r := call(t, "fw-monitor", "platte.pruefen", nil); !r.OK || r.Daten.(map[string]any)["stufe"] != "D0" {
		t.Fatal(r)
	}
	MessePlatte = func() (platte.Messung, error) {
		return platte.Messung{GesamtBytes: 40 << 30, FreiBytes: 3300 << 20, FreiInoden: 1e6, GesamtInoden: 2e6}, nil
	}
	if r := call(t, "fw-monitor", "platte.pruefen", nil); !r.OK || r.Daten.(map[string]any)["stufe"] != "D2" {
		t.Fatal(r)
	}
	// ENOSPC-Meldung eines Dienstes führt sofort in D4.
	for _, k := range []string{"fw-admin", "fw-mail", "fw-vpn", "fw-tordateien", "fw-monitor"} {
		if r := call(t, k, "platte.enospc", nil); r.OK {
			t.Fatalf("%s darf den Notbetrieb auslösen", k)
		}
	}
	if r := call(t, "root", "platte.enospc", nil); !r.OK || r.Daten.(map[string]any)["stufe"] != "D4" {
		t.Fatal(r)
	}
	// Neustart des Brokers: gespeicherter Zustand gilt weiter.
	plAut = nil
	if r := call(t, "fw-monitor", "platte.pruefen", nil); r.Daten.(map[string]any)["stufe"] != "D4" {
		t.Fatal("Zustand nach Neustart verloren", r)
	}
	// Selbsttest anlegen; zweiter Start liefert denselben Auftrag.
	r1 := call(t, "fw-admin", "job.starten", map[string]string{"art": "selbsttest"})
	r2 := call(t, "root", "job.starten", map[string]string{"art": "selbsttest"})
	d1, d2 := r1.Daten.(map[string]any), r2.Daten.(map[string]any)
	if !r1.OK || !r2.OK || d1["id"] != d2["id"] || d2["bereits_laufend"] != true {
		t.Fatal(r1, r2)
	}
	// Live-Diagnose: Beginn erzeugt das Ereignis und wird angezeigt.
	if r := call(t, "fw-protokoll", "diagnose.melden", map[string]string{"dienst": "caddy", "zustand": "beginn"}); !r.OK {
		t.Fatal(r)
	}
	st := call(t, "fw-admin", "status.betrieb", nil)
	b, _ := json.Marshal(st.Daten)
	var s struct {
		Metrik   struct{ CPU, RAM int }
		Platte   struct{ Stufe string }
		Diagnose struct {
			Aktiv  bool
			Dienst string
		}
		Selbsttest struct{ Zustand string }
	}
	json.Unmarshal(b, &s)
	if !st.OK || s.Metrik.CPU != 250 || s.Platte.Stufe != "D4" || !s.Diagnose.Aktiv || s.Diagnose.Dienst != "caddy" || s.Selbsttest.Zustand != "queued" {
		t.Fatalf("%s", b)
	}
	// Ohne Lebenszeichen gilt die Diagnose nach 90 s als beendet.
	*now = now.Add(2 * time.Minute)
	st = call(t, "fw-admin", "status.betrieb", nil)
	b, _ = json.Marshal(st.Daten)
	json.Unmarshal(b, &s)
	if s.Diagnose.Aktiv {
		t.Fatal("Diagnose ohne Lebenszeichen weiter aktiv")
	}
	// Ereignisliste: DIENST_AUSGEFALLEN(caddy), DISK_GUARD_D4, DIAGNOSE_LIVE offen; D2 geschlossen.
	ev := call(t, "fw-admin", "ereignisse.liste", nil)
	b, _ = json.Marshal(ev.Daten)
	var rows []struct {
		Code, Param string
		Behoben     int64
	}
	json.Unmarshal(b, &rows)
	offen := map[string]bool{}
	for _, r := range rows {
		if r.Behoben == 0 {
			offen[r.Code+"/"+r.Param] = true
		}
	}
	if !offen["DIENST_AUSGEFALLEN/caddy"] || !offen["DISK_GUARD_D4/enospc"] || !offen["DIAGNOSE_LIVE/caddy"] || offen["DISK_GUARD_D2/platz"] {
		t.Fatalf("%v", offen)
	}
	if r := call(t, "fw-admin", "ereignis.behoben", map[string]string{"code": "DIENST_AUSGEFALLEN", "komponente": "system", "param": "caddy"}); !r.OK {
		t.Fatal(r)
	}
	// Benachrichtigung ohne Mailweg: fällig, aber nicht zugestellt.
	r := call(t, "fw-monitor", "benachrichtigung.pruefen", nil)
	b, _ = json.Marshal(r.Daten)
	if !r.OK || string(b) == "" {
		t.Fatal(r)
	}
	var e struct {
		Faellig    int
		Zugestellt bool
	}
	json.Unmarshal(b, &e)
	if e.Faellig < 2 || e.Zugestellt {
		t.Fatalf("%s", b)
	}
}

func TestSicherungAuswahl(t *testing.T) {
	betriebUmgebung(t)
	for _, a := range []any{map[string]string{}, map[string]string{"mail": "ja"}, map[string]string{"nextcloud": "an", "mail": "x"},
		map[string]string{"mail": "aus", "anderes": "an"}} {
		if r := call(t, "root", "sicherung.auswahl", a); r.OK {
			t.Errorf("%v angenommen", a)
		}
	}
	if r := call(t, "fw-maild", "sicherung.auswahl", map[string]string{"mail": "aus"}); r.OK {
		t.Error("fw-maild darf die Auswahl ändern")
	}
	if r := call(t, "fw-admin", "sicherung.auswahl", map[string]string{"mail": "aus"}); !r.OK {
		t.Fatalf("Mail abwählen: %+v", r)
	}
	if r := call(t, "fw-admin", "sicherung.auswahl", map[string]string{"nextcloud": "aus"}); !r.OK {
		t.Fatalf("Nextcloud abwählen: %+v", r)
	}
	call(t, "fw-admin", "sicherung.auswahl", map[string]string{"mail": "an"})
	st, _ := events()
	ctx := context.Background()
	if m, n := betriebdb.Einstellung(ctx, st.DB(), "sicherung.mail", ""), betriebdb.Einstellung(ctx, st.DB(), "sicherung.nextcloud", ""); m != "an" || n != "aus" {
		t.Errorf("gespeichert: mail=%q nextcloud=%q", m, n)
	}
}

func TestVollbackupStarten(t *testing.T) {
	betriebUmgebung(t)
	vollAuftragPfad = filepath.Join(t.TempDir(), "auftrag.json")
	gestartet := 0
	StarteVoll = func(context.Context) error { gestartet++; return nil }
	if r := call(t, "root", "sicherung.voll.starten", map[string]bool{"nextcloud": true, "mail": true}); r.OK {
		t.Error("root darf kein Vollbackup an den Browser starten")
	}
	// Ohne Empfänger: sichere Fehlermeldung, kein Dienst.
	r := call(t, "fw-admin", "sicherung.voll.starten", map[string]bool{"nextcloud": true, "mail": false})
	if b, _ := json.Marshal(r.Daten); !r.OK || !strings.Contains(string(b), "SICHERUNG_KEIN_EMPFAENGER") || gestartet != 0 {
		t.Fatalf("ohne Empfänger: %+v", r)
	}
	_, e, _ := sicherung.NeuerSchluessel()
	// Den Empfänger setzt nur der Root-Befehl, nie der Broker (Audit v2.3, H-1).
	for _, k := range []string{"fw-admin", "root"} {
		if r := call(t, k, "sicherung.empfaenger", map[string]string{"empfaenger": e}); r.OK {
			t.Fatalf("Broker nimmt den Empfänger von %s an", k)
		}
	}
	est, err := events()
	if err != nil {
		t.Fatal(err)
	}
	if err := betriebdb.SetzeEinstellung(context.Background(), est.DB(), "sicherung.empfaenger", e, Now()); err != nil {
		t.Fatal(err)
	}
	r = call(t, "fw-admin", "sicherung.voll.starten", map[string]bool{"nextcloud": true, "mail": false})
	var d struct {
		Token string `json:"token"`
		Job   int64  `json:"job"`
	}
	b, _ := json.Marshal(r.Daten)
	json.Unmarshal(b, &d)
	if !r.OK || len(d.Token) != 64 || d.Job <= 0 || gestartet != 1 {
		t.Fatalf("Start: %+v", r)
	}
	ab, _ := os.ReadFile(vollAuftragPfad)
	var a sicherung.VollAuftragDaten
	if json.Unmarshal(ab, &a) != nil || !a.TokenPasst(d.Token) || a.TokenPasst(strings.Repeat("0", 64)) || !a.Nextcloud || a.Mail ||
		strings.Contains(string(ab), d.Token) {
		t.Fatalf("Auftrag: %s", ab)
	}
	// Ein zweites Vollbackup und ein Update warten nicht still, sie sind belegt.
	r = call(t, "fw-admin", "sicherung.voll.starten", map[string]bool{"nextcloud": true, "mail": true})
	if b, _ := json.Marshal(r.Daten); !strings.Contains(string(b), "SICHERUNG_VOLL_BELEGT") || gestartet != 1 {
		t.Fatalf("zweites Vollbackup: %+v", r)
	}
	if r := call(t, "fw-admin", "job.starten", map[string]string{"art": "update-sofort"}); !r.OK || !strings.Contains(fmt.Sprint(r.Daten), "bereits_laufend:true") {
		t.Fatalf("Update während des Vollbackups: %+v", r)
	}
	// Der Jobausführer übernimmt den Auftrag nicht.
	js, _ := jobs()
	if j, err := js.Naechster(context.Background()); err == nil && j.Art == sicherung.VollJob {
		t.Fatal("Jobausführer übernimmt das Vollbackup")
	}
}

// Wartung, Updates und Systemstart halten Dienste planmäßig an: kein
// DIENST_AUSGEFALLEN und damit keine Warnmail; danach wird ein weiter
// ausgefallener Dienst wie sonst gemeldet (SPEC.md 16.4, T52).
func TestDienstruheBeiWartungUndStart(t *testing.T) {
	now := betriebUmgebung(t)
	ctx := context.Background()
	st, _ := events()
	offen := func() int {
		o, _ := st.Offen(ctx, "DIENST_AUSGEFALLEN")
		return len(o)
	}
	// Kurz nach dem Hochfahren: nichts vermerkt.
	Laufzeit = func() (time.Duration, error) { return 3 * time.Minute, nil }
	r := call(t, "fw-monitor", "dienste.pruefen", nil)
	if !r.OK || r.Daten.(map[string]any)["uebersprungen"] != "systemstart" || offen() != 0 {
		t.Fatalf("Systemstart: %+v, offen %d", r, offen())
	}
	Laufzeit = func() (time.Duration, error) { return time.Hour, nil }
	// Laufendes Update: nichts vermerkt.
	js, _ := jobs()
	id, err := js.Anlegen(ctx, "update-sofort", "admin")
	if err != nil {
		t.Fatal(err)
	}
	js.Naechster(ctx)
	r = call(t, "fw-monitor", "dienste.pruefen", nil)
	if !r.OK || r.Daten.(map[string]any)["uebersprungen"] != "wartung" || offen() != 0 {
		t.Fatalf("Update: %+v, offen %d", r, offen())
	}
	// Zehn Minuten nach dem Ende zählt ein Ausfall wieder.
	js.Abschluss(ctx, id, "succeeded", "", "")
	*now = now.Add(5 * time.Minute)
	if call(t, "fw-monitor", "dienste.pruefen", nil); offen() != 0 {
		t.Fatal("Nachlauf: Ausfall vermerkt")
	}
	*now = now.Add(6 * time.Minute)
	r = call(t, "fw-monitor", "dienste.pruefen", nil)
	if !r.OK || offen() != 1 {
		t.Fatalf("nach dem Nachlauf: %+v, offen %d", r, offen())
	}
	// Ein schon offener Ausfall bleibt während einer Ruhezeit offen, ein
	// wieder laufender Dienst gilt als behoben.
	Laufzeit = func() (time.Duration, error) { return time.Minute, nil }
	UnitZustand = func(context.Context, string) string { return "active" }
	call(t, "fw-monitor", "dienste.pruefen", nil)
	if offen() != 0 {
		t.Fatal("laufender Dienst in der Ruhezeit nicht behoben")
	}
}

func TestUptimeLesen(t *testing.T) {
	if d, err := uptimeLesen("12345.67 54321.00\n"); err != nil || d != 12345670*time.Millisecond {
		t.Fatal(d, err)
	}
	for _, s := range []string{"", "x 1", "-5 1"} {
		if _, err := uptimeLesen(s); err == nil {
			t.Errorf("%q angenommen", s)
		}
	}
}

// Erscheinungsbild (SPEC.md 10.1, T53): nur Admin und root, nur bekannte
// Kennungen; die Wahl wird gespeichert und als Auftrag umgesetzt.
func TestErscheinungsbildOps(t *testing.T) {
	betriebUmgebung(t)
	if r := call(t, "fw-admin", "erscheinungsbild.lesen", nil); !r.OK || r.Daten.(map[string]any)["bild"] != "matrix" {
		t.Fatalf("Standard: %+v", r)
	}
	for _, c := range []struct {
		caller string
		args   any
		code   string
	}{
		{"fw-mail", map[string]string{"bild": "hell"}, CodeForbidden},
		{"fw-vpn", map[string]string{"bild": "hell"}, CodeForbidden},
		{"fw-admin", map[string]string{"bild": "../stil"}, CodeBadRequest},
		{"fw-admin", map[string]any{"bild": "hell", "css": "body{}"}, CodeBadRequest},
	} {
		if r := call(t, c.caller, "erscheinungsbild.setzen", c.args); r.OK || r.Code != c.code {
			t.Errorf("%s %v: %+v", c.caller, c.args, r)
		}
	}
	if r := call(t, "fw-admin", "erscheinungsbild.setzen", map[string]string{"bild": "dunkel"}); !r.OK {
		t.Fatal(r)
	}
	if r := call(t, "fw-admin", "erscheinungsbild.lesen", nil); r.Daten.(map[string]any)["bild"] != "dunkel" {
		t.Fatalf("%+v", r)
	}
	js, _ := jobs()
	if j, err := js.Letzter(context.Background(), "erscheinungsbild"); err != nil || j.Zustand != "queued" {
		t.Fatalf("kein Auftrag: %+v %v", j, err)
	}
	// Zweite Wahl vor dem Ende: derselbe Auftrag übernimmt sie.
	if r := call(t, "fw-admin", "erscheinungsbild.setzen", map[string]string{"bild": "hell"}); !r.OK {
		t.Fatal(r)
	}
}

// T54: Vergrößern des Nextcloud-Volumes aus dem Adminbereich – nur fw-admin
// und root, nur ganze GB im erlaubten Rahmen, ein Auftrag zur Zeit.
func TestNextcloudVergroessernOp(t *testing.T) {
	betriebUmgebung(t)
	altI, altV := ncInstalliert, Vergroesserbar
	t.Cleanup(func() { ncInstalliert, Vergroesserbar = altI, altV })
	ncInstalliert = func() bool { return true }
	grund := ""
	Vergroesserbar = func() (nextcloud.Vergroesserung, error) {
		w, err := nextcloud.Waehlbar(60*nextcloud.GB, 25*nextcloud.GB, nextcloud.GB)
		return nextcloud.Vergroesserung{Groesse: 20 * nextcloud.GB, Wahl: w, Grund: grund}, err
	}
	for _, c := range []struct {
		caller string
		args   any
		code   string
	}{
		{"fw-mail", map[string]int{"gb": 5}, CodeForbidden},
		{"fw-monitor", map[string]int{"gb": 5}, CodeForbidden},
		{"fw-admin", map[string]int{"gb": 0}, CodeBadRequest},
		{"fw-admin", map[string]int{"gb": 36}, CodeBadRequest},
		{"fw-admin", map[string]any{"gb": "5"}, CodeBadRequest},
		{"fw-admin", map[string]any{"gb": 5, "pfad": "/"}, CodeBadRequest},
	} {
		if r := call(t, c.caller, "nextcloud.vergroessern", c.args); r.OK || r.Code != c.code {
			t.Errorf("%s %v: %+v", c.caller, c.args, r)
		}
	}
	r := call(t, "fw-admin", "nextcloud.vergroessern", map[string]int{"gb": 5})
	if !r.OK {
		t.Fatal(r)
	}
	gemerkt := setting(context.Background(), SchluesselVergroessern)
	if um, _ := strconv.ParseUint(gemerkt, 10, 64); um > 5*nextcloud.GB || um+(1<<20) <= 5*nextcloud.GB {
		t.Errorf("gemerkte Größe %q", gemerkt)
	}
	js, _ := jobs()
	if j, err := js.Letzter(context.Background(), "nextcloud-vergroessern"); err != nil || j.Zustand != "queued" || j.Herkunft != "admin" {
		t.Fatalf("Auftrag: %+v %v", j, err)
	}
	// Zweiter Auftrag, solange der erste wartet: abgelehnt, Wahl unverändert.
	if r := call(t, "fw-admin", "nextcloud.vergroessern", map[string]int{"gb": 2}); r.OK {
		t.Error("zweiter Auftrag angenommen")
	}
	if v := setting(context.Background(), SchluesselVergroessern); v != gemerkt {
		t.Errorf("abgelehnter Auftrag änderte die Wahl: %q", v)
	}
	grund = "kein Platz"
	if r := call(t, "fw-admin", "nextcloud.vergroessern", map[string]int{"gb": 1}); r.OK {
		t.Error("ohne Platz angenommen")
	}
}

// Domain-Abkürzungen (SPEC.md 6.2): nur Admin und root, jeder Eintrag wird
// erneut geprüft, jede Änderung startet die DNS-Prüfung als Auftrag.
func TestAbkuerzungOps(t *testing.T) {
	betriebUmgebung(t)
	os.WriteFile(InstallState, []byte(`{"phase":"fertig","eingaben":{"domain":"familie.test","ipv4":"198.51.100.10","ipv6":"2001:db8::10","ipv6_aktiv":false,"etherpad":false}}`), 0o600)
	lesen := func() map[string]any {
		r := call(t, "fw-admin", "abkuerzung.lesen", nil)
		var d map[string]any
		b, _ := json.Marshal(r.Daten)
		if !r.OK || json.Unmarshal(b, &d) != nil {
			t.Fatalf("%+v", r)
		}
		return d
	}
	if d := lesen(); d["ipv4"] != "198.51.100.10" || d["ipv6"] != "" || len(d["liste"].([]any)) != 0 {
		t.Fatalf("%+v", d)
	}
	for _, c := range []struct {
		caller string
		args   any
	}{
		{"fw-mail", map[string]any{"aktion": "pruefen"}},
		{"fw-admin", map[string]any{"aktion": "hinzufuegen", "domain": "ABD.de", "ziel": "start"}},
		{"fw-admin", map[string]any{"aktion": "hinzufuegen", "domain": "cloud.familie.test", "ziel": "start"}},
		{"fw-admin", map[string]any{"aktion": "hinzufuegen", "domain": "abd.de", "ziel": "nextcloud"}},
		{"fw-admin", map[string]any{"aktion": "hinzufuegen", "domain": "abd.de", "ziel": "pad:Einkauf"}}, // Etherpad abgewählt
		{"fw-admin", map[string]any{"aktion": "entfernen", "domain": "gibtsnicht.de"}},
		{"fw-admin", map[string]any{"aktion": "alles"}},
	} {
		if r := call(t, c.caller, "abkuerzung.setzen", c.args); r.OK {
			t.Errorf("%s %v angenommen", c.caller, c.args)
		}
	}
	if r := call(t, "fw-admin", "abkuerzung.setzen", map[string]any{"aktion": "hinzufuegen", "domain": "abd.de", "www": true, "ziel": "lernen:einmaleins"}); !r.OK {
		t.Fatal(r)
	}
	if r := call(t, "fw-admin", "abkuerzung.setzen", map[string]any{"aktion": "hinzufuegen", "domain": "www.abd.de", "ziel": "start"}); r.OK {
		t.Fatal("doppelter Name angenommen")
	}
	d := lesen()
	if l := d["liste"].([]any); len(l) != 1 || d["pruefung"].(map[string]any)["abd.de"].(map[string]any)["zustand"] != "neu" {
		t.Fatalf("%+v", d)
	}
	js, _ := jobs()
	if j, err := js.Letzter(context.Background(), "abkuerzungen"); err != nil || j.Zustand != "queued" {
		t.Fatalf("kein Auftrag: %+v %v", j, err)
	}
	if r := call(t, "root", "abkuerzung.setzen", map[string]any{"aktion": "entfernen", "domain": "abd.de"}); !r.OK {
		t.Fatal(r)
	}
	if l := lesen()["liste"].([]any); len(l) != 0 {
		t.Fatal(l)
	}
}

// Befund F-10: Ein Aufruf für alle Units; die Blöcke folgen der Reihenfolge
// der Argumente. Unvollständige oder fremde Ausgaben ergeben „unbekannt“.
func TestZustaendeLesen(t *testing.T) {
	units := []string{"caddy.service", "ssh.service", "gibtsnicht.service"}
	z := zustaendeLesen(units, "ActiveState=active\n\nActiveState=failed\n\nActiveState=inactive\n")
	if z["caddy.service"] != "active" || z["ssh.service"] != "failed" || z["gibtsnicht.service"] != "inactive" {
		t.Fatal(z)
	}
	for _, out := range []string{"", "ActiveState=active\n\nActiveState=failed\n", "Id=x\n\nActiveState=a\n\nActiveState=b"} {
		z := zustaendeLesen(units, out)
		if z["caddy.service"] != "unbekannt" && out != "Id=x\n\nActiveState=a\n\nActiveState=b" {
			t.Errorf("%q: %v", out, z)
		}
		if out == "Id=x\n\nActiveState=a\n\nActiveState=b" && (z["caddy.service"] != "unbekannt" || z["ssh.service"] != "a") {
			t.Errorf("%q: %v", out, z)
		}
	}
}

// Eine angehaltene Verwaltungsoberfläche startet der Broker selbst; gemeldet
// wird erst, was nicht startet oder nicht oben bleibt (v2.10).
func TestVerwaltungSelbstStarten(t *testing.T) {
	now := betriebUmgebung(t)
	st, _ := events()
	offen := func() int {
		o, _ := st.Offen(context.Background(), "DIENST_AUSGEFALLEN")
		return len(o)
	}
	zustand := "inactive"
	UnitZustand = func(_ context.Context, u string) string {
		if u == "familienwoelkchen-verwaltung@mail.service" {
			return zustand
		}
		return "active"
	}
	var gestartete []string
	StarteUnit = func(_ context.Context, u string) error { gestartete = append(gestartete, u); return nil }
	// In einer Ruhezeit bleibt angehalten, was angehalten ist.
	Laufzeit = func() (time.Duration, error) { return time.Minute, nil }
	if call(t, "fw-monitor", "dienste.pruefen", nil); len(gestartete) != 0 {
		t.Fatal("in der Ruhezeit gestartet")
	}
	Laufzeit = func() (time.Duration, error) { return time.Hour, nil }
	if call(t, "fw-monitor", "dienste.pruefen", nil); offen() != 0 || len(gestartete) != 1 || gestartete[0] != "familienwoelkchen-verwaltung@mail.service" {
		t.Fatalf("offen %d, gestartet %v", offen(), gestartete)
	}
	// Bleibt er nicht oben, wird er gemeldet statt endlos neu gestartet.
	*now = now.Add(time.Minute)
	if call(t, "fw-monitor", "dienste.pruefen", nil); offen() != 1 || len(gestartete) != 1 {
		t.Fatalf("offen %d, gestartet %v", offen(), gestartete)
	}
	zustand = "active"
	if call(t, "fw-monitor", "dienste.pruefen", nil); offen() != 0 {
		t.Fatal("nicht behoben")
	}
	// Abgestürzte Dienste und fremde Units startet der Broker nicht.
	zustand = "failed"
	*now = now.Add(time.Hour)
	if call(t, "fw-monitor", "dienste.pruefen", nil); offen() != 1 || len(gestartete) != 1 || selbstStarten(context.Background(), "caddy.service") {
		t.Fatalf("offen %d, gestartet %v", offen(), gestartete)
	}
}
