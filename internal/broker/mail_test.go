package broker

import (
	"context"
	"strings"
	"testing"
)

func TestMailPostfaecher(t *testing.T) {
	alt := AlsKonto
	t.Cleanup(func() { AlsKonto = alt })
	var aufrufe []string
	AlsKonto = func(_ context.Context, konto string, schreiben []string, args ...string) ([]byte, error) {
		aufrufe = append(aufrufe, konto+" "+strings.Join(schreiben, ",")+" "+strings.Join(args, " "))
		if args[0] == "belegung" {
			return []byte(`{"7":{"bytes":1175,"mails":3}}`), nil
		}
		return nil, nil
	}
	ok := func(r Response) {
		t.Helper()
		if !r.OK {
			t.Fatal(r)
		}
	}
	nein := func(r Response) {
		t.Helper()
		if r.OK {
			t.Fatal("angenommen")
		}
	}
	ok(call(t, "fw-maild", "mail.belegung", map[string][]int64{"ids": {7, 8}}))
	nein(call(t, "fw-mail", "mail.belegung", map[string][]int64{"ids": {7}}))
	nein(call(t, "fw-maild", "mail.belegung", map[string][]int64{"ids": {-1}}))
	nein(call(t, "fw-maild", "mail.postfach.loeschen", map[string]int64{"id": 0}))
	nein(call(t, "fw-maild", "mail.postfach.loeschen", map[string]any{"id": "../x"}))
	ok(call(t, "fw-maild", "mail.postfach.loeschen", map[string]int64{"id": 7}))
	nein(call(t, "fw-maild", "mail.sitzungen.beenden", map[string]string{"login": "-x@example.org"}))
	nein(call(t, "fw-maild", "mail.sitzungen.beenden", map[string]string{"login": "a b@example.org"}))
	soll := []string{"fw-vmail  belegung 7 8", "fw-vmail /var/lib/familienwoelkchen-postfach loeschen 7"}
	if strings.Join(aufrufe, "|") != strings.Join(soll, "|") {
		t.Errorf("Aufrufe %q", aufrufe)
	}
	for _, l := range []string{"anna@example.org", "sammelpostfach@mail.xn--bcher-kva.example"} {
		if !loginGueltig(l) {
			t.Errorf("%q abgelehnt", l)
		}
	}
	// Audit v2.3, M-11: keine freie Nachricht, höchstens eine Warnung am Tag.
	aufrufe = nil
	nein(call(t, "fw-maild", "mail.warnung.ablegen", map[string]any{"id": 7, "nachricht": "RnJvbTog"}))
	nein(call(t, "fw-maild", "mail.warnung.ablegen", map[string]any{"id": 7, "login": "*@*", "kontingent": 5}))
	w := map[string]any{"id": 7, "login": "anna@example.org", "kontingent": 50000000}
	ok(call(t, "fw-maild", "mail.warnung.ablegen", w))
	nein(call(t, "fw-maild", "mail.warnung.ablegen", w))
	if len(aufrufe) != 1 || aufrufe[0] != "fw-vmail /var/lib/familienwoelkchen-postfach ablegen 7 anna@example.org 50000000" {
		t.Errorf("Warnmail: %q", aufrufe)
	}
	// Audit v2.3, N-2: Muster beendeten Sitzungen fremder Postfächer.
	for _, l := range []string{"*@*", "ann?@example.org", "anna@*"} {
		if loginGueltig(l) {
			t.Errorf("%q angenommen", l)
		}
	}
}
