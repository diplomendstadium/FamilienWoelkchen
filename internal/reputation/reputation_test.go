package reputation

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/miekg/dns"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
)

// testListen antwortet je Name: fehlender Name NXDOMAIN, "fehler" einen
// Resolverfehler, "servfail" SERVFAIL, sonst die A-Werte.
type testListen map[string]string

func (z testListen) abfrage(_ context.Context, name string) (*dns.Msg, error) {
	m := new(dns.Msg)
	m.SetQuestion(dns.Fqdn(name), dns.TypeA)
	v, ok := z[strings.TrimSuffix(name, ".")]
	switch {
	case !ok:
		m.Rcode = dns.RcodeNameError
	case v == "fehler":
		return nil, errors.New("Zeitüberschreitung")
	case v == "servfail":
		m.Rcode = dns.RcodeServerFailure
	case v == "":
	default:
		for _, ip := range strings.Split(v, ",") {
			rr, _ := dns.NewRR(dns.Fqdn(name) + " 300 IN A " + ip)
			m.Answer = append(m.Answer, rr)
		}
	}
	return m, nil
}

func TestPruefen(t *testing.T) {
	qs := []Quelle{{Name: "A", Zone: "a.test"}, {Name: "B", Zone: "b.test"}, {Name: "C", Zone: "c.test"}, {Name: "D", Zone: "d.test"}, {Name: "E", Zone: "e.test"}}
	z := testListen{
		// A: funktioniert, listet 203.0.113.5.
		"2.0.0.127.a.test": "127.0.0.2", "5.113.0.203.a.test": "127.0.0.2",
		// B: funktioniert, listet nicht.
		"2.0.0.127.b.test": "127.0.0.2",
		// C: verweigert die Abfrage (wie Spamhaus über öffentliche Resolver).
		"2.0.0.127.c.test": "127.255.255.254", "5.113.0.203.c.test": "127.255.255.254",
		// D: Kontrolle ok, Antwort für die Adresse außerhalb des Bereichs.
		"2.0.0.127.d.test": "127.0.0.2", "5.113.0.203.d.test": "127.255.255.252",
		// E: Kontrolle ok, Resolver scheitert bei der Adresse.
		"2.0.0.127.e.test": "127.0.0.2", "5.113.0.203.e.test": "servfail",
	}
	now := time.Date(2026, 12, 5, 5, 10, 0, 0, time.UTC)
	es := Pruefen(context.Background(), z.abfrage, qs, []string{"203.0.113.5", "2001:db8::5", "kaputt"}, now)
	soll := map[string][2]string{
		"A": {Gelistet, ""}, "B": {NichtGelistet, ""}, "C": {Unbekannt, FehlerAbgelehnt},
		"D": {Unbekannt, FehlerUnerwartet}, "E": {Unbekannt, FehlerResolver},
	}
	if len(es) != 5 {
		t.Fatalf("%d Ergebnisse (IPv6 und Ungültiges werden nicht geprüft): %+v", len(es), es)
	}
	for _, e := range es {
		if s := soll[e.Quelle]; e.Zustand != s[0] || e.Fehler != s[1] || e.Ziel != "203.0.113.5" || e.Geprueft != now.Unix() {
			t.Errorf("%s: %+v, soll %v", e.Quelle, e, s)
		}
	}
	// Ein Resolverfehler bei der Kontrollabfrage macht die Liste unbekannt.
	z["2.0.0.127.b.test"] = "fehler"
	if es := Pruefen(context.Background(), z.abfrage, qs[1:2], []string{"203.0.113.5"}, now); es[0].Zustand != Unbekannt || es[0].Fehler != FehlerAbgelehnt {
		t.Errorf("Kontrolle gescheitert: %+v", es[0])
	}
	// NODATA ist keine Aussage.
	z["2.0.0.127.b.test"] = "127.0.0.2"
	z["5.113.0.203.b.test"] = ""
	if es := Pruefen(context.Background(), z.abfrage, qs[1:2], []string{"203.0.113.5"}, now); es[0].Zustand != Unbekannt {
		t.Errorf("NODATA: %+v", es[0])
	}
	if got := umgekehrt([]byte{203, 0, 113, 5}, "x.test"); got != "5.113.0.203.x.test" {
		t.Errorf("umgekehrt: %s", got)
	}
}

func TestSpeichernUndText(t *testing.T) {
	ctx := context.Background()
	db, err := betriebdb.Open(filepath.Join(t.TempDir(), "betrieb.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if es, _ := Lesen(ctx, db); Zusammenfassen(es).Text() != "noch nicht geprüft" {
		t.Error("leerer Stand")
	}
	t0 := time.Date(2026, 9, 1, 5, 0, 0, 0, time.UTC)
	e := func(q, z string, at time.Time) Ergebnis {
		return Ergebnis{Quelle: q, Ziel: "203.0.113.5", Zustand: z, Geprueft: at.Unix()}
	}
	neu, err := Speichern(ctx, db, []Ergebnis{e("SpamCop", NichtGelistet, t0), e("Barracuda", Gelistet, t0)}, t0)
	if err != nil || !neu {
		t.Fatalf("erster Lauf: %v %v", neu, err)
	}
	t1 := t0.Add(24 * time.Hour)
	if neu, _ := Speichern(ctx, db, []Ergebnis{e("SpamCop", NichtGelistet, t1), e("Barracuda", Gelistet, t1)}, t1); neu {
		t.Error("unveränderter Eintrag als neu gemeldet")
	}
	es, _ := Lesen(ctx, db)
	if len(es) != 2 || es[0].Quelle != "Barracuda" || es[0].Seit != t0.Unix() || es[0].Geprueft != t1.Unix() {
		t.Errorf("Stand (Reihenfolge der Quellenliste, seit bleibt): %+v", es)
	}
	if got := Zusammenfassen(es).Text(); got != "Server-IP gelistet bei Barracuda" {
		t.Errorf("Text: %q", got)
	}
	var n int
	db.QueryRow(`SELECT count(*) FROM reputation_change`).Scan(&n)
	if n != 2 {
		t.Errorf("%d Wechsel", n)
	}
	// 100 Tage später: Austragung vermerkt, alte Wechsel entfernt.
	t2 := t0.Add(100 * 24 * time.Hour)
	Speichern(ctx, db, []Ergebnis{e("SpamCop", Unbekannt, t2), e("Barracuda", NichtGelistet, t2)}, t2)
	db.QueryRow(`SELECT count(*) FROM reputation_change`).Scan(&n)
	if n != 2 {
		t.Errorf("nach 100 Tagen %d Wechsel, soll 2 (nur die neuen)", n)
	}
	es, _ = Lesen(ctx, db)
	if got := Zusammenfassen(es).Text(); !strings.Contains(got, "1 Abfragen ohne Antwort") {
		t.Errorf("Text: %q", got)
	}
	if got := (Zusammenfassung{Unbekannt: 4}).Text(); !strings.Contains(got, "keine Entwarnung") {
		t.Errorf("alles unbekannt: %q", got)
	}
	if got := (Zusammenfassung{Sauber: 4}).Text(); got != "Server-IP auf keiner der 4 geprüften Listen" {
		t.Errorf("sauber: %q", got)
	}
}

func TestQuellen(t *testing.T) {
	if len(Quellen) != len(ereignis.ReputationParams) {
		t.Errorf("Ereignisparameter passen nicht zur Quellenliste")
	}
	for _, q := range Quellen {
		if strings.Contains(strings.ToLower(q.Zone), "spamhaus") {
			t.Errorf("Spamhaus ist ausgeschlossen: %s", q.Zone)
		}
		if _, ok := ereignis.ReputationParams[q.Name]; !ok || q.Austragen == "" || !strings.HasPrefix(q.Austragen, "https://") || q.Bedingungen == "" {
			t.Errorf("Quelle unvollständig: %+v", q)
		}
	}
}
