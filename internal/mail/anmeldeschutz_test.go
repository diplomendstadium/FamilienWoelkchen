package mail

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func neuerSchutz(t *testing.T) (*Anmeldeschutz, *time.Time) {
	t.Helper()
	v := &Sicht{Postfaecher: map[string]PostfachSicht{"oma@familie.test": {}, "opa@familie.test": {}}}
	a, err := NeuerAnmeldeschutz([]string{"10.218.0.0/16"}, strings.Repeat("k", 32), func() *Sicht { return v })
	if err != nil {
		t.Fatal(err)
	}
	zeit := time.Unix(1_800_000_000, 0)
	uhr := func() time.Time { return zeit }
	a.Jetzt = uhr
	a.lim.SetNow(uhr)
	return a, &zeit
}

// Audit v2.3, M-4.
func TestAnmeldeschutz(t *testing.T) {
	a, zeit := neuerSchutz(t)
	q := netip.MustParseAddr("192.0.2.7")
	// Viele erfolgreiche Anmeldungen zählen nicht.
	for i := range 200 {
		if !a.Erlauben(q, "Oma@familie.test") {
			t.Fatalf("Anmeldung %d abgelehnt", i)
		}
		a.Ergebnis(q, "Oma@familie.test", true, false)
	}
	// Raten von einer Quelle endet, auch mit wechselnden Namen; erfundene
	// Namen legen keine Kontozähler an.
	fremd := netip.MustParseAddr("198.51.100.9")
	erlaubt := 0
	for i := range 100 {
		if a.Erlauben(fremd, strings.Repeat("x", i%20+1)+"@familie.test") {
			erlaubt++
			a.Ergebnis(fremd, "x@familie.test", false, false)
		}
	}
	if erlaubt != 20 {
		t.Errorf("%d Versuche einer Quelle", erlaubt)
	}
	*zeit = zeit.Add(time.Minute)
	if n := func() (n int) {
		for range 100 {
			if a.Erlauben(fremd, "x@familie.test") {
				n++
			}
		}
		return
	}(); n != 5 {
		t.Errorf("%d Versuche nach einer Minute", n)
	}
	// Verteiltes Raten: Der Dienstgrenzwert greift, das bekannte Postfach
	// von seiner gewohnten Quelle bleibt erreichbar.
	erlaubt = 0
	for i := range 2000 {
		ip := netip.AddrFrom4([4]byte{203, 0, byte(i >> 8), byte(i)})
		if a.Erlauben(ip, "oma@familie.test") {
			erlaubt++
			a.Ergebnis(ip, "oma@familie.test", false, false)
		}
	}
	if erlaubt > 60 {
		t.Errorf("%d verteilte Versuche", erlaubt)
	}
	if !a.Erlauben(q, "oma@familie.test") {
		t.Error("gewohnte Quelle durch Fremde ausgesperrt")
	}
	// Anmeldungen aus dem VPN haben ein eigenes Kontingent.
	if !a.Erlauben(netip.MustParseAddr("10.218.1.5"), "opa@familie.test") {
		t.Error("VPN durch öffentliche Versuche ausgesperrt")
	}
	// Auch eine bekannte Quelle darf nicht unbegrenzt raten.
	n := 0
	for range 100 {
		if a.Erlauben(q, "oma@familie.test") {
			n++
			a.Ergebnis(q, "oma@familie.test", false, false)
		}
	}
	if n > 20 {
		t.Errorf("%d Versuche der bekannten Quelle", n)
	}
	*zeit = zeit.Add(time.Hour)
	if !a.Erlauben(netip.MustParseAddr("203.0.113.1"), "oma@familie.test") {
		t.Error("dauerhafte Sperre")
	}
}

func TestAnmeldeschutzKontoUndIPv6(t *testing.T) {
	a, zeit := neuerSchutz(t)
	// Backoff ab dem fünften Fehlversuch, quer über Quellen.
	for i := range 5 {
		ip := netip.AddrFrom4([4]byte{203, 0, 113, byte(i)})
		if !a.Erlauben(ip, "opa@familie.test") {
			t.Fatal("zu früh", i)
		}
		a.Ergebnis(ip, "opa@familie.test", false, false)
	}
	neu := netip.MustParseAddr("192.0.2.50")
	if a.Erlauben(neu, "opa@familie.test") {
		t.Error("kein Backoff")
	}
	if !a.Erlauben(neu, "oma@familie.test") {
		t.Error("anderes Postfach betroffen")
	}
	*zeit = zeit.Add(2 * time.Second)
	if !a.Erlauben(neu, "opa@familie.test") {
		t.Error("Backoff endet nicht")
	}
	// IPv6 zählt je /64.
	*zeit = zeit.Add(time.Hour)
	n := 0
	for i := range 50 {
		b := netip.MustParseAddr("2001:db8:1:2::").As16()
		b[15] = byte(i)
		if a.Erlauben(netip.AddrFrom16(b), "x") {
			n++
		}
	}
	if n != 20 {
		t.Errorf("%d Versuche aus einem /64", n)
	}
}

func TestAnmeldeschutzNebenlaeufig(t *testing.T) {
	a, _ := neuerSchutz(t)
	ip := netip.MustParseAddr("192.0.2.9")
	var ok atomic.Int32
	var wg sync.WaitGroup
	for range 200 {
		wg.Go(func() {
			if a.Erlauben(ip, "opa@familie.test") {
				ok.Add(1)
			}
		})
	}
	wg.Wait()
	if ok.Load() != 20 {
		t.Errorf("%d gleichzeitige Versuche", ok.Load())
	}
}

func TestAnmeldeschutzHTTP(t *testing.T) {
	a, _ := neuerSchutz(t)
	frage := func(cmd, geheim, body string) (int, string) {
		r := httptest.NewRequest("POST", "/?command="+cmd, bytes.NewReader([]byte(body)))
		r.Header.Set(AnmeldeKopf, geheim)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		return w.Code, strings.TrimSpace(w.Body.String())
	}
	g := strings.Repeat("k", 32)
	b := `{"login":"opa@familie.test","remote":"192.0.2.1","pwhash":"","tls":true}`
	if c, _ := frage("allow", "falsch", b); c != http.StatusForbidden {
		t.Error("ohne Geheimnis", c)
	}
	for range 20 {
		if c, s := frage("allow", g, b); c != 200 || s != `{"status":0,"msg":""}` {
			t.Fatal(c, s)
		}
	}
	if _, s := frage("allow", g, b); !strings.Contains(s, `"status":-1`) {
		t.Error(s)
	}
	// Eine Ablehnung zählt nicht als Fehlversuch, ein interner Fehler wird erstattet.
	frage("report", g, `{"login":"opa@familie.test","remote":"192.0.2.1","success":false,"policy_reject":true}`)
	if _, s := frage("allow", g, b); !strings.Contains(s, `"status":-1`) {
		t.Error("Ablehnung erstattet")
	}
	frage("report", g, `{"login":"opa@familie.test","remote":"192.0.2.1","success":false,"policy_reject":false,"fail_type":"internal"}`)
	if _, s := frage("allow", g, b); !strings.Contains(s, `"status":0`) {
		t.Error("interner Fehler zählt")
	}
	if c, _ := frage("allow", g, "{"); c != 400 {
		t.Error("ungültige Anfrage", c)
	}
}
