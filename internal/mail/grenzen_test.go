package mail

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-milter"
)

func TestGrenzen(t *testing.T) {
	ctx := context.Background()
	d, _ := testDienst(t)
	var mu sync.Mutex
	var gemeldet []string
	schlange := int64(0)
	d.Broker = func(_ context.Context, op string, args, aus any) error {
		mu.Lock()
		defer mu.Unlock()
		switch op {
		case "ereignis.melden":
			gemeldet = append(gemeldet, args.(map[string]string)["code"])
		case "mail.warteschlange":
			return json.Unmarshal([]byte(`{"bytes":`+itoa(schlange)+`,"mails":3}`), aus)
		case "mail.belegung":
			// Sammelpostfach (1 GB) zu 95 % belegt.
			return json.Unmarshal([]byte(`{"1":{"bytes":950000000,"mails":3}}`), aus)
		}
		return nil
	}
	warte := func(code string) {
		t.Helper()
		for i := 0; i < 100; i++ {
			mu.Lock()
			s := strings.Join(gemeldet, ",")
			mu.Unlock()
			if strings.Contains(s, code) {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Errorf("%s nicht gemeldet: %v", code, gemeldet)
	}

	d.KontingentePruefen(ctx)
	warte("MAIL_KONTINGENT")

	// Volle Warteschlange: beide Milter lehnen bei MAIL FROM vorübergehend ab.
	schlange = QueueBudget
	d.WarteschlangePruefen(ctx)
	warte("MAIL_WARTESCHLANGE")
	u := d.Milter()
	m := &milterTest{t: t, s: d.S, u: u}
	e := senden(t, m.sitzung(u.NeuerMilterEin, milter.OptAddHeader|milter.OptChangeHeader), "198.51.100.7", testMail{from: "a@extern.test", rcpt: []string{"x@example.org"}})
	if e.stufe != "mail" || e.code() != 452 {
		t.Errorf("Empfang bei voller Warteschlange: %s %d", e.stufe, e.code())
	}
	e = senden(t, m.sitzung(u.NeuerMilterAus, milter.OptAddHeader|milter.OptChangeHeader), "198.51.100.7", testMail{login: "sammelpostfach@mail.example.org", from: "x@example.org"})
	if e.stufe != "mail" || e.code() != 452 {
		t.Errorf("Versand bei voller Warteschlange: %s %d", e.stufe, e.code())
	}
	schlange = QueueBudget - 1
	d.WarteschlangePruefen(ctx)
	if d.voll.Load() {
		t.Error("Sperre nicht aufgehoben")
	}
	if u, err := d.uebersicht(ctx); err != nil || u.Warteschlange == nil || u.Warteschlange.Mails != 3 || u.Warteschlange.Bytes != QueueBudget-1 || u.Warteschlange.Gemessen == 0 {
		t.Errorf("Übersicht: %+v %v", u.Warteschlange, err)
	}

	// Plattenstufe D3: ebenfalls 452, mit eigenem Text.
	eng := true
	u.PlatteEng = func() bool { return eng }
	e = senden(t, m.sitzung(u.NeuerMilterEin, milter.OptAddHeader|milter.OptChangeHeader), "198.51.100.7", testMail{from: "a@extern.test", rcpt: []string{"x@example.org"}})
	if e.stufe != "mail" || e.code() != 452 || !strings.Contains(e.act.SMTPText, "Speicherplatz") {
		t.Errorf("Empfang bei D3: %s %d %q", e.stufe, e.code(), e.act.SMTPText)
	}
	e = senden(t, m.sitzung(u.NeuerMilterAus, milter.OptAddHeader|milter.OptChangeHeader), "198.51.100.7", testMail{login: "sammelpostfach@mail.example.org", from: "x@example.org"})
	if e.stufe != "mail" || e.code() != 452 {
		t.Errorf("Versand bei D3: %s %d", e.stufe, e.code())
	}
	eng = false

	// Gedrosselt: dasselbe Ereignis nicht sofort erneut.
	mu.Lock()
	n := len(gemeldet)
	mu.Unlock()
	d.melden("MAIL_KONTINGENT")
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	if len(gemeldet) != n {
		t.Errorf("nicht gedrosselt: %v", gemeldet)
	}
	mu.Unlock()
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }
