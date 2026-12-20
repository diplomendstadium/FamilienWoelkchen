package mail

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
)

// Befund F-05: maild erzeugt höchstens fünf Zugänge bestehender Postfächer
// in 24 Stunden neu, meldet jeden vorher und erzeugt ohne Meldung keinen.
func TestZugangsgrenze(t *testing.T) {
	d, _ := testDienst(t)
	alt := d.Broker
	jetzt := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	d.S.Now = func() time.Time { return jetzt }
	var mu sync.Mutex
	var meldungen []string
	brokerFehlt := false
	d.Broker = func(_ context.Context, op string, args, aus any) error {
		mu.Lock()
		defer mu.Unlock()
		if op == "ereignis.melden" {
			if brokerFehlt {
				return errors.New("Broker nicht erreichbar")
			}
			b, _ := json.Marshal(args)
			meldungen = append(meldungen, string(b))
			return nil
		}
		return alt(context.Background(), op, args, aus)
	}
	var neu struct{ ID int64 }
	if err := aufruf(t, d, "alias.anlegen", map[string]any{"domain_id": 1, "lokalteil": "anna"}, &neu); err != nil {
		t.Fatal(err)
	}
	var pf struct{ ID int64 }
	if err := aufruf(t, d, "postfach.anlegen", map[string]any{"alias_id": neu.ID, "kontingent": 50_000_000, "grenze": 50}, &pf); err != nil {
		t.Fatal(err)
	}
	// Der Erstzugang eines neuen Postfachs zählt nicht und meldet nichts.
	if n, _, _ := d.S.NeueZugaenge(context.Background()); n != 0 || len(meldungen) != 0 {
		t.Fatalf("Erstzugang gezählt: %d %v", n, meldungen)
	}
	for i := 1; i <= MaxNeueZugaenge; i++ {
		jetzt = jetzt.Add(time.Hour)
		if err := aufruf(t, d, "postfach.zugang", map[string]any{"id": pf.ID}, nil); err != nil {
			t.Fatalf("Zugang %d: %v", i, err)
		}
	}
	mu.Lock()
	if len(meldungen) != MaxNeueZugaenge || meldungen[0] != `{"code":"MAIL_ZUGANG_NEU","param":"1"}` || meldungen[4] != `{"code":"MAIL_ZUGANG_NEU","param":"5"}` {
		t.Fatalf("Meldungen %v", meldungen)
	}
	mu.Unlock()
	// Der sechste wird abgelehnt; die Meldung nennt den nächsten Zeitpunkt.
	var f *lokalrpc.Fehler
	err := aufruf(t, d, "postfach.zugang", map[string]any{"id": pf.ID}, nil)
	if !errors.As(err, &f) || !strings.Contains(f.Meldung, "schon 5 Zugänge") || !strings.Contains(f.Meldung, "21.12. 12:01 Uhr") {
		t.Fatalf("Grenze: %v", err)
	}
	// 24 Stunden nach dem ersten ist wieder einer frei, und alte Einträge fallen weg.
	jetzt = time.Date(2026, 12, 21, 11, 0, 1, 0, time.UTC)
	if err := aufruf(t, d, "postfach.zugang", map[string]any{"id": pf.ID}, nil); err != nil {
		t.Fatal(err)
	}
	var zeilen int
	d.S.DB.QueryRow(`SELECT count(*) FROM zugang_neu`).Scan(&zeilen)
	if zeilen != 5 {
		t.Fatalf("Einträge %d", zeilen)
	}
	// Ohne Meldung kein neuer Zugang: Prüfwert bleibt.
	jetzt = jetzt.Add(2 * time.Hour)
	var vorher string
	d.S.DB.QueryRow(`SELECT password_verifier FROM mailbox WHERE id = ?`, pf.ID).Scan(&vorher)
	brokerFehlt = true
	err = aufruf(t, d, "postfach.zugang", map[string]any{"id": pf.ID}, nil)
	var nachher string
	d.S.DB.QueryRow(`SELECT password_verifier FROM mailbox WHERE id = ?`, pf.ID).Scan(&nachher)
	if !errors.As(err, &f) || !strings.Contains(f.Meldung, "Sicherheitsereignis") || vorher != nachher {
		t.Fatalf("ohne Meldung: %v", err)
	}
}

// Die Parameter der Meldung passen zur Grenze, und Dienste dürfen sie melden.
func TestZugangsEreignisse(t *testing.T) {
	d := ereignis.Katalog["MAIL_ZUGANG_NEU"]
	if !d.Sicherheit || d.NurRoot || len(d.Params) != MaxNeueZugaenge || !ereignis.AllowedFor("MAIL_ZUGANG_NEU", "mail") {
		t.Fatalf("%+v", d)
	}
	if g := ereignis.Katalog["MAIL_ZUGANG_GRENZE"]; !g.Sicherheit || !ereignis.AllowedFor("MAIL_ZUGANG_GRENZE", "mail") {
		t.Fatalf("%+v", g)
	}
}

// Das Erneuern eines Testadressen-Blocks zählt als ein Zugang.
func TestZugangsgrenzeBlock(t *testing.T) {
	d, _ := testDienst(t)
	ctx := context.Background()
	for i := 0; i < MaxNeueZugaenge; i++ {
		if err := d.S.ZugangVermerken(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var f *lokalrpc.Fehler
	if _, err := d.TestblockZugaengeNeu(ctx, 999); err == nil {
		t.Fatal("unbekannter Block")
	}
	if err := d.zugangFreigeben(ctx); !errors.As(err, &f) || !strings.Contains(f.Meldung, "Grenze") {
		t.Fatalf("Grenze: %v", err)
	}
}
