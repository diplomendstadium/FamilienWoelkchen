package mail

import (
	"context"
	"net"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"blitiri.com.ar/go/spf"
	"github.com/emersion/go-milter"
)

// Audit v2.3, M-1: Mehrere oder unlesbare From-Angaben entziehen eine Domain
// mit p=reject nicht der DMARC-Prüfung.
func TestDMARCMehrereFrom(t *testing.T) {
	m := neuerMilterTest(t)
	m.txt["_dmarc.fremd.test"] = []string{"v=DMARC1; p=reject"}
	m.txt["_dmarc.locker.test"] = []string{"v=DMARC1; p=none"}
	m.u.SPF = func(_ context.Context, _ net.IP, _, s string) spf.Result {
		if strings.HasSuffix(s, "@gut.test") || strings.HasSuffix(s, "@locker.test") {
			return spf.Pass
		}
		return spf.Fail
	}
	viele := "x@fremd.test"
	for i := range maxFromDomains {
		viele += ", x@d" + string(rune('a'+i)) + ".test"
	}
	for _, tc := range []struct {
		name string
		from []string
		weg  bool
	}{
		{"eine", []string{"x@fremd.test"}, true},
		{"zwei Kopfzeilen", []string{"x@fremd.test", "y@locker.test"}, true},
		{"zwei Kopfzeilen, umgekehrt", []string{"y@locker.test", "x@fremd.test"}, true},
		{"zwei Adressen", []string{"y@locker.test, x@fremd.test"}, true},
		{"unlesbar", []string{"Bank <x@FREMD.test"}, true},
		{"zu viele Domains", []string{viele}, true},
		{"mehrere ohne p=reject", []string{"y@locker.test, z@ohne.test"}, false},
		{"keine", nil, false},
		{"Domain nur im Anzeigenamen", []string{`"x@fremd.test" <y@locker.test>`}, false},
	} {
		k := [][2]string{{"Subject", "Hallo"}, {"Message-ID", "<m1@locker.test>"}}
		for _, f := range tc.from {
			k = append(k, [2]string{"From", f})
		}
		e := senden(t, m.sitzung(m.u.NeuerMilterEin, milter.OptAddHeader|milter.OptChangeHeader), "192.0.2.20",
			testMail{from: "a@locker.test", rcpt: []string{"bert@example.org"}, koepfe: k, body: testText})
		if weg := e.code() == 550; weg != tc.weg || !weg && e.act.Code != milter.ActAccept {
			t.Errorf("%s: %d %+v", tc.name, e.code(), e.act)
		}
	}
}

func TestFromDomains(t *testing.T) {
	got := fromDomains([]kopf{{"FROM", "A <a@X.test>, b@y.test"}, {"Subject", "c@z.test"}, {"from", "kaputt <d@x.test, e@w.test."}})
	if !slices.Equal(got, []string{"x.test", "y.test", "w.test"}) {
		t.Fatal(got)
	}
}

// Audit v2.3, N-4: Gleichzeitige Anfragen überschreiten keine Tagesgrenze.
func TestGrenzenNebenlaeufig(t *testing.T) {
	d, _ := testDienst(t)
	ctx := context.Background()
	var ok atomic.Int32
	var wg sync.WaitGroup
	for range 4 * MaxNeueZugaenge {
		wg.Go(func() {
			if d.zugangErneuern(ctx, func() error { return d.S.ZugangVermerken(ctx) }) == nil {
				ok.Add(1)
			}
		})
	}
	wg.Wait()
	if n, _, _ := d.S.NeueZugaenge(ctx); n != MaxNeueZugaenge || ok.Load() != MaxNeueZugaenge {
		t.Errorf("Zugänge: %d vermerkt, %d erlaubt", n, ok.Load())
	}
	m := neuerMilterTest(t)
	h, err := m.s.DomainName(ctx, "example.org")
	if err != nil {
		t.Fatal(err)
	}
	for i := range 2 * MaxNeueAliaseJeTag {
		wg.Go(func() { m.s.AliasAutomatisch(ctx, "example.org", "n"+strings.Repeat("a", i+1), "catchall") })
	}
	wg.Wait()
	if n := m.s.NeueAliaseHeute(ctx, h.ID); n != MaxNeueAliaseJeTag {
		t.Errorf("Aliase heute: %d", n)
	}
}

// Audit v2.3, N-5: Das Sammelpostfach sendet nicht als abgelaufene Testadresse.
func TestAbgelaufeneTestadresseAlsAbsender(t *testing.T) {
	jetzt := time.Unix(2000, 0)
	v := &Sicht{Jetzt: func() time.Time { return jetzt }, Domains: map[string]DomainSicht{"example.org": {DNSOK: true}},
		Aliase: map[string]AliasSicht{"test1@example.org": {Sperre: 2000}, "test2@example.org": {Sperre: 2001}}}
	p := PostfachSicht{Art: "sammel"}
	if ok, _ := v.zulaessig(p, "test1@example.org"); ok {
		t.Error("abgelaufene Testadresse als Absender zulässig")
	}
	if ok, _ := v.zulaessig(p, "test2@example.org"); !ok {
		t.Error("gültige Testadresse abgelehnt")
	}
}
