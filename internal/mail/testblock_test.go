package mail

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// blockDienst ist ein Maildienst mit aktiver Hauptdomain, einer Uhr und
// einem Broker, der alle Postfächer als leer misst.
func blockDienst(t *testing.T) (*Dienst, *time.Time, *[]string) {
	d, jetzt, aufrufe, _ := blockDienstMitEreignissen(t)
	return d, jetzt, aufrufe
}

// ereignisse zeichnet nebenläufige Meldungen auf.
type ereignisse struct {
	mu    sync.Mutex
	codes []string
}

func (e *ereignisse) hat(code string) bool {
	for range 50 {
		e.mu.Lock()
		ok := slices.Contains(e.codes, code)
		e.mu.Unlock()
		if ok {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

func blockDienstMitEreignissen(t *testing.T) (*Dienst, *time.Time, *[]string, *ereignisse) {
	t.Helper()
	d, _ := testDienst(t)
	ctx := context.Background()
	jetzt := time.Date(2026, 3, 28, 15, 0, 0, 0, berlin) // Tag vor der Zeitumstellung
	d.S.Now = func() time.Time { return jetzt }
	var aufrufe []string
	ev := &ereignisse{}
	d.Broker = func(_ context.Context, op string, args, aus any) error {
		b, _ := json.Marshal(args)
		if op == "ereignis.melden" {
			var a struct{ Code string }
			json.Unmarshal(b, &a)
			ev.mu.Lock()
			ev.codes = append(ev.codes, a.Code)
			ev.mu.Unlock()
			return nil
		}
		aufrufe = append(aufrufe, op+" "+string(b))
		if op == "mail.belegung" && aus != nil {
			var a struct {
				IDs []int64 `json:"ids"`
			}
			json.Unmarshal(b, &a)
			m := map[string]map[string]int64{}
			for _, id := range a.IDs {
				m[itoa(id)] = map[string]int64{"bytes": 0, "mails": 3}
			}
			raw, _ := json.Marshal(m)
			return json.Unmarshal(raw, aus)
		}
		return nil
	}
	h, _ := d.S.DomainName(ctx, "example.org")
	if err := d.S.DNSSpeichern(ctx, h.ID, "", true, true); err != nil {
		t.Fatal(err)
	}
	d.S.EinstellungSetzen(ctx, EinstellungPort25, "ja")
	if err := d.Aktualisieren(ctx); err != nil {
		t.Fatal(err)
	}
	return d, &jetzt, &aufrufe, ev
}

func TestTestblock(t *testing.T) {
	ctx := context.Background()
	d, jetzt, aufrufe := blockDienst(t)
	h, _ := d.S.DomainName(ctx, "example.org")
	d.S.AliasAnlegen(ctx, h.ID, "anna", "manuell")
	anlegen := map[string]any{"domain_id": h.ID, "anzahl": 3, "ablauf": "2026-03-29", "kontingent": 50_000_000, "grenze": 10, "name": "Kurs März"}

	// Plattenplan: 20 GiB frei, 8 GiB Reserve, Sammelpostfach 1 GB zugesagt.
	zuGross := map[string]any{"domain_id": h.ID, "anzahl": 50, "ablauf": "2026-03-29", "kontingent": 1_000_000_000, "grenze": 10}
	err := aufruf(t, d, "testblock.anlegen", zuGross, nil)
	if err == nil || !strings.Contains(err.Error(), "höchstens 11 Adressen") {
		t.Fatalf("Plattenplan: %v", err)
	}
	for _, f := range []map[string]any{
		{"ablauf": "2026-03-28"}, {"ablauf": "2027-03-29"}, {"ablauf": "morgen"},
		{"anzahl": 0}, {"anzahl": 51}, {"kontingent": 9_000_000}, {"kontingent": 1_000_000_001}, {"grenze": 51},
		{"name": strings.Repeat("x", 81)}, {"name": "a\x07b"},
	} {
		a := map[string]any{}
		for k, v := range anlegen {
			a[k] = v
		}
		for k, v := range f {
			a[k] = v
		}
		if err := aufruf(t, d, "testblock.anlegen", a, nil); err == nil {
			t.Errorf("ungültige Eingabe angenommen: %v", f)
		}
	}

	var z TestZugaenge
	if err := aufruf(t, d, "testblock.anlegen", anlegen, &z); err != nil {
		t.Fatal(err)
	}
	if len(z.Zugaenge) != 3 || z.Ablauf != "2026-03-29" || z.Name != "Kurs März" || z.Host != "mail.example.org" {
		t.Fatalf("Zugänge: %+v", z)
	}
	for _, x := range z.Zugaenge {
		if len(strings.Split(x.Passwort, "-")) != 5 || !strings.HasSuffix(x.Adresse, "@example.org") {
			t.Errorf("Zugang: %+v", x)
		}
		p, err := d.S.PostfachLogin(ctx, x.Adresse)
		if err != nil || p.Art != "test" || p.Kontingent != 50_000_000 || p.Versandgrenze != 10 || !PruefwertPasst(p.Pruefwert, x.Passwort) {
			t.Errorf("Postfach %s: %+v %v", x.Adresse, p, err)
		}
	}
	// Testadressen zählen nicht zur Tagesgrenze.
	if n := d.S.NeueAliaseHeute(ctx, h.ID); n != 0 {
		t.Errorf("Tagesgrenze zählt Testadressen: %d", n)
	}
	a0 := z.Zugaenge[0].Adresse
	tab := d.Tabellen()
	if got := tab[MapAliase](ctx, a0); got != NichtGefunden() {
		t.Errorf("aktive Testadresse: %+v", got)
	}
	if got := tab[MapPostfaecher](ctx, a0); got != Gefunden(a0) {
		t.Errorf("Postfach: %+v", got)
	}
	zug, _ := os.ReadFile(d.ZugangPfad)
	if !strings.Contains(string(zug), a0+":") {
		t.Error("Zugang fehlt in der Dovecot-Datei")
	}

	// Übersicht und Domainseite: Block als eine Zeile, Adressen nicht einzeln.
	var u Uebersicht
	aufruf(t, d, "uebersicht", struct{}{}, &u)
	if len(u.Postfaecher) != 1 || len(u.Bloecke) != 1 || u.Bloecke[0].Postfaecher != 3 || u.Bloecke[0].KontingentSumme != 150_000_000 ||
		u.Bloecke[0].Zustand != BlockAktiv || u.Bloecke[0].Mails != 9 {
		t.Fatalf("Übersicht: %+v", u)
	}
	var ds DomainSeite
	aufruf(t, d, "domain", map[string]int64{"id": h.ID}, &ds)
	// Neben anna@ die beiden Kontaktadressen der Lernspiele.
	if len(ds.Aliase) != 3 || ds.Aliase[1].Adresse != "anna@example.org" || len(ds.Bloecke) != 1 || ds.TestblockStandard.KontingentMB != 50 {
		t.Fatalf("Domainseite: %+v", ds)
	}
	id := z.ID
	var seite TestblockSeite
	if err := aufruf(t, d, "testblock", map[string]int64{"id": id}, &seite); err != nil || len(seite.Adressen) != 3 || seite.AblaufMin != "2026-03-29" {
		t.Fatalf("Detailseite: %+v %v", seite, err)
	}

	// Einzelaktionen an Testadressen sind gesperrt.
	p0, _ := d.S.PostfachLogin(ctx, a0)
	al0, _ := d.S.AliasAdresse(ctx, strings.Split(a0, "@")[0], "example.org")
	for op, args := range map[string]any{
		"postfach.zugang": map[string]int64{"id": p0.ID}, "postfach.entfernen": map[string]int64{"id": p0.ID},
		"postfach.einstellen": map[string]int64{"id": p0.ID, "kontingent": 20_000_000, "grenze": 1},
		"alias.sperren":       map[string]any{"id": al0.ID, "gesperrt": true},
	} {
		if err := aufruf(t, d, op, args, nil); err == nil || !strings.Contains(err.Error(), "ganzer Block") {
			t.Errorf("%s: %v", op, err)
		}
	}

	// Zugangsdaten neu: alle ersetzt, Sitzungen beendet.
	*aufrufe = nil
	var z2 TestZugaenge
	if err := aufruf(t, d, "testblock.zugang", map[string]int64{"id": id}, &z2); err != nil || len(z2.Zugaenge) != 3 || !z2.Beendet {
		t.Fatalf("neu: %+v %v", z2, err)
	}
	p0n, _ := d.S.PostfachLogin(ctx, a0)
	if PruefwertPasst(p0n.Pruefwert, z.Zugaenge[0].Passwort) || p0n.Version != 2 {
		t.Errorf("altes Passwort gilt noch: %+v", p0n)
	}
	if n := strings.Count(strings.Join(*aufrufe, "\n"), "mail.sitzungen.beenden"); n != 3 {
		t.Errorf("Sitzungen beendet: %d", n)
	}

	// Ablauf ändern: in Grenzen; Sperre über die Zeitumstellung hinweg um
	// 00:00 Uhr des Folgetags.
	if err := aufruf(t, d, "testblock.ablauf", map[string]any{"id": id, "ablauf": "2027-03-29"}, nil); err == nil {
		t.Error("mehr als ein Jahr angenommen")
	}
	if err := aufruf(t, d, "testblock.ablauf", map[string]any{"id": id, "ablauf": "2026-03-30"}, nil); err != nil {
		t.Fatal(err)
	}
	b, _ := d.S.TestblockNach(ctx, id)
	if want := time.Date(2026, 3, 31, 0, 0, 0, 0, berlin).Unix(); b.Sperre != want || b.Ablauf != "2026-03-30" {
		t.Fatalf("Sperre %v", time.Unix(b.Sperre, 0).In(berlin))
	}

	// Ab 00:00 Uhr nach dem Ablaufdatum: gesperrt, auch ohne neue Sicht.
	*jetzt = time.Date(2026, 3, 31, 0, 0, 0, 0, berlin)
	if got := tab[MapAliase](ctx, a0); got != Gefunden(VerworfenAdresse) {
		t.Errorf("abgelaufen, Alias: %+v", got)
	}
	if got := tab[MapPostfaecher](ctx, a0); got != NichtGefunden() {
		t.Errorf("abgelaufen, Postfach: %+v", got)
	}
	if err := aufruf(t, d, "testblock.ablauf", map[string]any{"id": id, "ablauf": "2026-04-30"}, nil); err == nil {
		t.Error("abgelaufener Block verlängert")
	}
	if err := aufruf(t, d, "testblock.zugang", map[string]int64{"id": id}, nil); err == nil {
		t.Error("Zugangsdaten eines abgelaufenen Blocks erneuert")
	}
	*aufrufe = nil
	d.TestbloeckePruefen(ctx)
	if n := strings.Count(strings.Join(*aufrufe, "\n"), "mail.postfach.loeschen"); n != 3 {
		t.Errorf("gelöschte Postfächer: %d (%v)", n, *aufrufe)
	}
	b, _ = d.S.TestblockNach(ctx, id)
	if b.Zustand(d.S.jetzt()) != BlockAbgelaufen || b.Aliase != 3 {
		t.Fatalf("nach Ablauf: %+v", b)
	}
	if _, err := d.S.PostfachLogin(ctx, a0); err != ErrNichtGefunden {
		t.Errorf("Postfach noch da: %v", err)
	}
	zug, _ = os.ReadFile(d.ZugangPfad)
	if strings.Contains(string(zug), a0) {
		t.Error("Zugang noch in der Dovecot-Datei")
	}
	al0, _ = d.S.AliasAdresse(ctx, strings.Split(a0, "@")[0], "example.org")
	if !al0.Gesperrt || al0.PostfachID != 0 || al0.Angenommen != 0 {
		t.Errorf("Alias nach Ablauf: %+v", al0)
	}
	if got := tab[MapAliase](ctx, a0); got != Gefunden(VerworfenAdresse) {
		t.Errorf("gesperrter Alias: %+v", got)
	}
	// Einzelne Testaliase lassen sich weder löschen noch entsperren.
	if err := aufruf(t, d, "alias.loeschen", map[string]int64{"id": al0.ID}, nil); err == nil {
		t.Error("Testalias einzeln gelöscht")
	}
	if err := aufruf(t, d, "alias.sperren", map[string]any{"id": al0.ID, "gesperrt": false}, nil); err == nil {
		t.Error("Testalias entsperrt")
	}

	// Endgültig entfernen: Aliase weg, Catchall nimmt wieder an.
	var e map[string]int64
	if err := aufruf(t, d, "testblock.aliase_entfernen", map[string]int64{"id": id}, &e); err != nil || e["entfernt"] != 3 {
		t.Fatalf("entfernen: %v %v", e, err)
	}
	if _, err := d.S.TestblockNach(ctx, id); err != ErrNichtGefunden {
		t.Errorf("Block noch da: %v", err)
	}
	if got := tab[MapAliase](ctx, a0); got != Gefunden(d.S.SammelLogin()) {
		t.Errorf("nach Entfernen: %+v", got)
	}
}

func TestTestblockSofortLoeschen(t *testing.T) {
	ctx := context.Background()
	d, _, aufrufe, ev := blockDienstMitEreignissen(t)
	h, _ := d.S.DomainName(ctx, "example.org")
	var z TestZugaenge
	if err := aufruf(t, d, "testblock.anlegen", map[string]any{"domain_id": h.ID, "anzahl": 2, "ablauf": "2027-03-28",
		"kontingent": 10_000_000, "grenze": 0}, &z); err != nil {
		t.Fatal(err)
	}
	// Vor der Löschung: Aliase nicht entfernbar.
	if err := aufruf(t, d, "testblock.aliase_entfernen", map[string]int64{"id": z.ID}, nil); err == nil {
		t.Error("Aliase eines aktiven Blocks entfernt")
	}
	*aufrufe = nil
	if err := aufruf(t, d, "testblock.loeschen", map[string]int64{"id": z.ID}, nil); err != nil {
		t.Fatal(err)
	}
	// Sofort gesperrt, gelöscht im Hintergrund.
	if got := d.Tabellen()[MapAliase](ctx, z.Zugaenge[0].Adresse); got != Gefunden(VerworfenAdresse) {
		t.Errorf("nicht sofort gesperrt: %+v", got)
	}
	d.HintergrundWarten()
	b, _ := d.S.TestblockNach(ctx, z.ID)
	if b.Zustand(d.S.jetzt()) != BlockAbgelaufen || b.Aliase != 2 {
		t.Fatalf("nach Löschen: %+v", b)
	}
	log := strings.Join(*aufrufe, "\n")
	if strings.Count(log, "mail.postfach.loeschen") != 2 || strings.Count(log, "mail.sitzungen.beenden") != 2 {
		t.Errorf("Broker: %s", log)
	}
	if err := aufruf(t, d, "testblock.loeschen", map[string]int64{"id": z.ID}, nil); err == nil {
		t.Error("zweimal gelöscht")
	}
	// Ein gescheitertes Verzeichnislöschen bleibt für den nächsten Lauf.
	var z2 TestZugaenge
	aufruf(t, d, "testblock.anlegen", map[string]any{"domain_id": h.ID, "anzahl": 1, "ablauf": "2027-03-28", "kontingent": 10_000_000, "grenze": 0}, &z2)
	alt := d.Broker
	d.Broker = func(ctx context.Context, op string, args, aus any) error {
		if op == "mail.postfach.loeschen" {
			return os.ErrPermission
		}
		return alt(ctx, op, args, aus)
	}
	if err := aufruf(t, d, "testblock.loeschen", map[string]int64{"id": z2.ID}, nil); err != nil {
		t.Fatal(err)
	}
	d.HintergrundWarten()
	if b, _ := d.S.TestblockNach(ctx, z2.ID); b.Zustand(d.S.jetzt()) != BlockLoeschung {
		t.Errorf("Zustand: %+v", b)
	}
	d.Broker = alt
	d.TestbloeckePruefen(ctx)
	if !ev.hat("MAIL_TESTBLOCK_GELOESCHT") || !ev.hat("MAIL_TESTBLOCK_ANGELEGT") {
		t.Errorf("Ereignisse: %v", ev.codes)
	}
	if b, _ := d.S.TestblockNach(ctx, z2.ID); b.Zustand(d.S.jetzt()) != BlockAbgelaufen {
		t.Errorf("Zustand nach erneutem Lauf: %+v", b)
	}
}

func TestTestblockAliasgrenze(t *testing.T) {
	ctx := context.Background()
	d, _, _ := blockDienst(t)
	h, _ := d.S.DomainName(ctx, "example.org")
	for i := 0; i < MaxAliaseJeDomain-2-len(LernAliase); i++ {
		if _, err := d.S.DB.ExecContext(ctx, `INSERT INTO alias (domain_id, localpart, origin, created_at) VALUES (?, ?, 'manuell', 0)`, h.ID, "x"+itoa(int64(i))); err != nil {
			t.Fatal(err)
		}
	}
	err := aufruf(t, d, "testblock.anlegen", map[string]any{"domain_id": h.ID, "anzahl": 3, "ablauf": "2026-04-01", "kontingent": 10_000_000, "grenze": 0}, nil)
	if err == nil || !strings.Contains(err.Error(), "noch 2 Testadressen") {
		t.Fatalf("Aliasgrenze: %v", err)
	}
	// Nicht aktive Domain.
	x, _ := d.S.DomainAnlegen(ctx, "familie.test")
	if err := aufruf(t, d, "testblock.anlegen", map[string]any{"domain_id": x.ID, "anzahl": 1, "ablauf": "2026-04-01", "kontingent": 10_000_000, "grenze": 0}, nil); err == nil ||
		!strings.Contains(err.Error(), "aktiven Domain") {
		t.Errorf("inaktive Domain: %v", err)
	}
}
