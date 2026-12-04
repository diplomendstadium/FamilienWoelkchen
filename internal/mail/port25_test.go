package mail

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-milter"
	"github.com/miekg/dns"
)

// port25DNS beantwortet MX und A der drei Prüfziele (Dokumentationsadressen).
func port25DNS(t *testing.T) DNSAbfrage {
	adr := map[string]string{"mx.posteo.de.": "198.51.100.1", "mx.gmx.net.": "198.51.100.2", "mx.mailbox.org.": "198.51.100.3"}
	return func(_ context.Context, n string, typ uint16) (*dns.Msg, error) {
		r := new(dns.Msg)
		var rr dns.RR
		switch typ {
		case dns.TypeMX:
			rr, _ = dns.NewRR(n + " 60 IN MX 10 mx." + n)
		case dns.TypeA:
			if a, ok := adr[n]; ok {
				rr, _ = dns.NewRR(n + " 60 IN A " + a)
			}
		}
		if rr != nil {
			r.Answer = append(r.Answer, rr)
		}
		return r, nil
	}
}

func TestPort25(t *testing.T) {
	ctx := context.Background()
	d, _ := testDienst(t)
	d.DNS = port25DNS(t)
	erreichbar := map[string]bool{"198.51.100.1": true}
	d.Gruss = func(_ context.Context, src, dst netip.Addr) error {
		if src.String() != "203.0.113.5" {
			t.Errorf("Quelle %s", src)
		}
		if erreichbar[dst.String()] {
			return nil
		}
		return errors.New("gesperrt")
	}

	// Nur ein Prüfziel antwortet: nicht nachgewiesen, Ergebnis sichtbar.
	if ok, err := d.AusgehendPruefen(ctx); ok || err != nil {
		t.Fatalf("ein Ziel: %v %v", ok, err)
	}
	p := d.S.Port25(ctx)
	if p.AusSeit != 0 || p.AusZuletzt || !strings.Contains(p.AusText, "Begrüßung von 1 von 3") || !strings.Contains(p.AusText, "gmx.net") {
		t.Errorf("Status: %+v", p)
	}
	// Zwei Ziele: ausgehend nachgewiesen, Gesamtnachweis fehlt noch.
	erreichbar["198.51.100.3"] = true
	if ok, _ := d.AusgehendPruefen(ctx); !ok {
		t.Fatal("zwei Ziele nicht nachgewiesen")
	}
	if p = d.S.Port25(ctx); p.AusSeit == 0 || p.Nachgewiesen || d.sicht.Load().Port25 {
		t.Fatalf("nach ausgehend: %+v", p)
	}

	// Ohne Prüfadresse nimmt mail.HAUPTDOMAIN nichts von außen an.
	tab := d.Tabellen()
	if got := tab[MapExtern](ctx, "pruefung-0011223344556677@mail.example.org"); got != Gefunden(antwortIntern) {
		t.Errorf("ohne Prüfadresse: %+v", got)
	}
	var st Port25Status
	if err := aufruf(t, d, "port25.pruefadresse", nil, &st); err != nil {
		t.Fatal(err)
	}
	a := st.Pruefadresse
	if !strings.HasPrefix(a, "pruefung-") || !strings.HasSuffix(a, "@mail.example.org") || st.PruefBis != d.S.Now().Add(30*time.Minute).Unix() {
		t.Fatalf("Prüfadresse: %+v", st)
	}
	if got := tab[MapExtern](ctx, a); got != Gefunden("DUNNO") {
		t.Errorf("Prüfadresse extern: %+v", got)
	}
	if got := tab[MapAliase](ctx, a); got != Gefunden(VerworfenAdresse) {
		t.Errorf("Prüfadresse wird nicht verworfen: %+v", got)
	}
	if got := tab[MapExtern](ctx, "sammelpostfach@mail.example.org"); got != Gefunden(antwortIntern) {
		t.Errorf("andere interne Adresse: %+v", got)
	}

	m := &milterTest{t: t, s: d.S, u: d.Milter()}
	m.u.TXT = func(context.Context, string) ([]string, error) { return nil, errors.New("kein DNS") }
	m.u.DNS = func(context.Context, string, uint16) (*dns.Msg, error) {
		return &dns.Msg{MsgHdr: dns.MsgHdr{Rcode: dns.RcodeNameError}}, nil
	}
	k := [][2]string{{"From", "test@extern.test"}, {"Subject", "Prüfung"}, {"Message-ID", "<p@extern.test>"}}
	// Vom Server selbst oder aus dem lokalen Netz zählt die Mail nicht.
	for _, ip := range []string{"127.0.0.1", "203.0.113.5", "10.1.2.3"} {
		e := senden(t, m.sitzung(m.u.NeuerMilterEin, milter.OptAddHeader|milter.OptChangeHeader), ip, testMail{from: "test@extern.test", rcpt: []string{a}, koepfe: k, body: testText})
		if e.act.Code != milter.ActAccept || d.S.Port25(ctx).EinSeit != 0 {
			t.Errorf("%s: %+v %+v", ip, e.act, d.S.Port25(ctx))
		}
	}
	// Aus dem Internet: Nachweis erbracht, Adresse verbraucht, Mail aktiv.
	e := senden(t, m.sitzung(m.u.NeuerMilterEin, milter.OptAddHeader|milter.OptChangeHeader), "198.51.100.77", testMail{from: "test@extern.test", rcpt: []string{a}, koepfe: k, body: testText})
	p = d.S.Port25(ctx)
	if e.act.Code != milter.ActAccept || !p.Nachgewiesen || p.EinSeit == 0 || p.Pruefadresse != "" || !d.sicht.Load().Port25 {
		t.Fatalf("eingehend: %+v %+v", e.act, p)
	}
	if got := tab[MapExtern](ctx, a); got != Gefunden(antwortIntern) {
		t.Errorf("verbrauchte Prüfadresse: %+v", got)
	}

	// Spätere gescheiterte Prüfung hebt den Nachweis nicht auf.
	erreichbar = map[string]bool{}
	d.AusgehendPruefen(ctx)
	if p = d.S.Port25(ctx); !p.Nachgewiesen || p.AusZuletzt {
		t.Errorf("nach Ausfall: %+v", p)
	}

	// Abgelaufene Prüfadresse.
	aufruf(t, d, "port25.pruefadresse", nil, &st)
	jetzt := d.S.Now()
	d.S.Now = func() time.Time { return jetzt.Add(31 * time.Minute) }
	d.Aktualisieren(ctx)
	if got := tab[MapExtern](ctx, st.Pruefadresse); got != Gefunden(antwortIntern) {
		t.Errorf("abgelaufen: %+v", got)
	}
}

func TestZustellungenBuchen(t *testing.T) {
	ctx := context.Background()
	d, _ := testDienst(t)
	h, _ := d.S.DomainName(ctx, "example.org")
	d.S.AliasAnlegen(ctx, h.ID, "anna", "manuell")
	o := d.Ops()["zustellungen"]
	if _, err := o.Run(ctx, "fw-protokoll", []byte(`{"ein":{"anna@example.org":2,"fremd@extern.test":1,"sammelpostfach@mail.example.org":1},"aus":{"ANNA@example.org":1}}`)); err != nil {
		t.Fatal(err)
	}
	a, _ := d.S.AliasAdresse(ctx, "anna", "example.org")
	if a.Angenommen != 2 || a.Versendet != 1 || a.LetzteEin == 0 || a.LetzteAus == 0 {
		t.Errorf("Alias: %+v", a)
	}
	if !slicesContains(o.Erlaubt, "fw-protokoll") || len(o.Erlaubt) != 1 {
		t.Errorf("Erlaubt: %v", o.Erlaubt)
	}
	// Einmal gezählte Aliase sind nicht mehr löschbar.
	if err := d.S.AliasLoeschen(ctx, a.ID); err == nil {
		t.Error("benutzter Alias gelöscht")
	}
}

func slicesContains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}
