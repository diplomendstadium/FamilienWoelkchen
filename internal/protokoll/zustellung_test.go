package protokoll

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestZustellzaehler(t *testing.T) {
	jetzt := time.Unix(1_800_000_000, 0)
	var z Zustellzaehler
	zeile := func(roh string) {
		t.Helper()
		x, ok := Parse([]byte(roh))
		if !ok || x.Dienst != "mail" {
			t.Fatalf("nicht erkannt: %s", roh)
		}
		z.Zeile(x.Kennung, x.Nachr, jetzt)
	}
	// Eingehend an einen Alias ohne Postfach (orig_to) und an einen mit
	// eigenem Postfach (nur to).
	zeile("<22>Dec  4 18:53:47 postfix/qmgr[1]: 4AB12C: from=<t@extern.test>, size=812, nrcpt=2 (queue active)")
	zeile("<22>Dec  4 18:53:47 postfix/lmtp[2]: 4AB12C: to=<sammelpostfach@mail.example.org>, orig_to=<Frage7@example.org>, relay=mail.example.org[private/dovecot-lmtp], delay=0.1, delays=0/0/0/0, dsn=2.0.0, status=sent (250 2.0.0 Saved)")
	zeile("<22>Dec  4 18:53:47 postfix/lmtp[2]: 4AB12C: to=<anna@example.org>, relay=mail.example.org[private/dovecot-lmtp], delay=0.1, delays=0/0/0/0, dsn=2.0.0, status=sent (250 2.0.0 Saved)")
	zeile("<22>Dec  4 18:53:47 postfix/qmgr[1]: 4AB12C: removed")
	// Versand: erst zurückgestellt, dann zwei Empfänger angenommen: eine
	// versendete Mail.
	zeile("<22>Dec  4 18:54:00 postfix/qmgr[1]: 5CD34E: from=<anna@example.org>, size=900, nrcpt=2 (queue active)")
	zeile("<22>Dec  4 18:54:01 postfix/smtp[3]: 5CD34E: to=<x@extern.test>, relay=mx.extern.test[198.51.100.1]:25, delay=1, delays=0/0/0/1, dsn=4.7.1, status=deferred (host said: try later)")
	zeile("<22>Dec  4 19:04:00 postfix/qmgr[1]: 5CD34E: from=<anna@example.org>, size=900, nrcpt=2 (queue active)")
	zeile("<22>Dec  4 19:04:01 postfix/smtp[3]: 5CD34E: to=<x@extern.test>, relay=mx.extern.test[198.51.100.1]:25, delay=601, delays=0/0/0/1, dsn=2.0.0, status=sent (250 OK)")
	zeile("<22>Dec  4 19:04:01 postfix/smtp[3]: 5CD34E: to=<y@extern.test>, relay=mx.extern.test[198.51.100.1]:25, delay=601, delays=0/0/0/1, dsn=2.0.0, status=sent (250 OK)")
	// Bounce (leerer Absender) und fremde Zeilen ändern nichts.
	zeile("<22>Dec  4 19:05:00 postfix/qmgr[1]: 6EF56A: from=<>, size=2000, nrcpt=1 (queue active)")
	zeile("<22>Dec  4 19:05:00 postfix/smtpd[4]: connect from unknown[198.51.100.9]")

	s, ok := z.Abholen()
	if !ok || len(s.Ein) != 2 || s.Ein["frage7@example.org"] != 1 || s.Ein["anna@example.org"] != 1 {
		t.Errorf("ein: %v", s.Ein)
	}
	if len(s.Aus) != 2 || s.Aus["anna@example.org"] != 1 || s.Aus["t@extern.test"] != 1 {
		t.Errorf("aus: %v", s.Aus)
	}
	if _, ok := z.Abholen(); ok {
		t.Error("Summen nicht zurückgesetzt")
	}

	// Gescheiterte Übergabe: Summen bleiben für den nächsten Versuch.
	zeile("<22>Dec  4 19:06:00 postfix/lmtp[2]: 7AA11B: to=<anna@example.org>, relay=x, delay=0, dsn=2.0.0, status=sent (250 Saved)")
	ctx, cancel := context.WithCancel(context.Background())
	versuche := 0
	fertig := make(chan Summen, 1)
	go z.Weitergeben(ctx, 5*time.Millisecond, func(_ context.Context, s Summen) error {
		versuche++
		if versuche == 1 {
			return errors.New("Maildienst weg")
		}
		fertig <- s
		cancel()
		return nil
	})
	select {
	case s := <-fertig:
		if s.Ein["anna@example.org"] != 1 {
			t.Errorf("nach Wiederholung: %v", s)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("keine Übergabe")
	}
}

func TestSummenTeile(t *testing.T) {
	s := Summen{Ein: map[string]int64{}, Aus: map[string]int64{}}
	for i := 0; i < 300; i++ {
		s.Ein[string(rune('a'+i%26))+string(rune('a'+i/26))+"-ein-ziemlich-langer-lokalteil@example.org"] = 1
	}
	teile := s.Teile(MaxTeil)
	n := 0
	for _, x := range teile {
		n += len(x.Ein)
	}
	if len(teile) < 2 || n != 300 {
		t.Errorf("%d Teile, %d Einträge", len(teile), n)
	}
}
