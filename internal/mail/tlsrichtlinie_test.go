package mail

import (
	"bufio"
	"context"
	"errors"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/miekg/dns"
)

// testDNS ist eine feste Zone: Name+Typ → Antwort.
type testDNS map[string]testAntwort

type testAntwort struct {
	rr     []string
	sicher bool
	rcode  int
	fehler bool
}

func (z testDNS) abfrage(_ context.Context, name string, typ uint16) (*dns.Msg, error) {
	a, ok := z[strings.ToLower(name)+" "+dns.TypeToString[typ]]
	if a.fehler {
		return nil, errors.New("Zeitüberschreitung")
	}
	m := new(dns.Msg)
	m.SetQuestion(name, typ)
	m.Response = true
	if !ok {
		m.Rcode = dns.RcodeNameError
		m.AuthenticatedData = true
		return m, nil
	}
	m.Rcode = a.rcode
	m.AuthenticatedData = a.sicher
	for _, s := range a.rr {
		rr, err := dns.NewRR(s)
		if err != nil {
			panic(err)
		}
		m.Answer = append(m.Answer, rr)
	}
	return m, nil
}

const stsEnforce = "version: STSv1\r\nmode: enforce\r\nmx: mx1.sts.example\r\nmx: *.mail.sts.example\r\nmax_age: 86400\r\n"

func TestTLSRichtlinie(t *testing.T) {
	tlsa := "_25._tcp.mx.dane.example. 300 IN TLSA 3 1 1 0102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f20"
	z := testDNS{
		"dane.example. MX":               {rr: []string{"dane.example. 300 IN MX 10 mx.dane.example."}, sicher: true},
		"_25._tcp.mx.dane.example. TLSA": {rr: []string{tlsa}, sicher: true},
		// MX gesichert, TLSA ungesichert: kein DANE.
		"halb.example. MX":               {rr: []string{"halb.example. 300 IN MX 10 mx.halb.example."}, sicher: true},
		"_25._tcp.mx.halb.example. TLSA": {rr: []string{strings.Replace(tlsa, "dane", "halb", 1)}, sicher: false},
		// MX ungesichert: DANE gilt nicht, auch mit TLSA.
		"offen.example. MX": {rr: []string{"offen.example. 300 IN MX 10 mx.dane.example."}, sicher: false},
		// MX-Abfrage scheitert: vorübergehend.
		"kaputt.example. MX": {rcode: dns.RcodeServerFailure},
		"zeit.example. MX":   {fehler: true},
		// TLSA-Abfrage scheitert bei gesichertem MX: vorübergehend.
		"tlsafehler.example. MX":               {rr: []string{"tlsafehler.example. 300 IN MX 10 mx.tlsafehler.example."}, sicher: true},
		"_25._tcp.mx.tlsafehler.example. TLSA": {rcode: dns.RcodeServerFailure},
		// Ohne MX: implizierter MX ist die Domain selbst.
		"ohnemx.example. MX":            {sicher: true},
		"_25._tcp.ohnemx.example. TLSA": {rr: []string{strings.Replace(tlsa, "mx.dane", "ohnemx", 1)}, sicher: true},
		// MTA-STS.
		"sts.example. MX":            {rr: []string{"sts.example. 300 IN MX 10 mx1.sts.example."}},
		"_mta-sts.sts.example. TXT":  {rr: []string{`_mta-sts.sts.example. 300 IN TXT "v=STSv1; id=20261204"`}},
		"test.example. MX":           {rr: []string{"test.example. 300 IN MX 10 mx.test.example."}},
		"_mta-sts.test.example. TXT": {rr: []string{`_mta-sts.test.example. 300 IN TXT "v=STSv1; id=1"`}},
		"zwei.example. MX":           {rr: []string{"zwei.example. 300 IN MX 10 mx.zwei.example."}},
		"_mta-sts.zwei.example. TXT": {rr: []string{`_mta-sts.zwei.example. 300 IN TXT "v=STSv1; id=1"`, `_mta-sts.zwei.example. 300 IN TXT "v=STSv1; id=2"`}},
		// TXT-Abfrage scheitert ohne gespeicherte Richtlinie: vorübergehend.
		"stsdns.example. MX":           {rr: []string{"stsdns.example. 300 IN MX 10 mx.stsdns.example."}},
		"_mta-sts.stsdns.example. TXT": {rcode: dns.RcodeServerFailure},
		// Richtlinie angekündigt, aber nicht abrufbar oder unlesbar: Zustellung
		// wie ohne MTA-STS (RFC 8461 Abschnitt 3.3).
		"ohneabruf.example. MX":           {rr: []string{"ohneabruf.example. 300 IN MX 10 mx.ohneabruf.example."}},
		"_mta-sts.ohneabruf.example. TXT": {rr: []string{`_mta-sts.ohneabruf.example. 300 IN TXT "v=STSv1; id=1"`}},
		"unlesbar.example. MX":            {rr: []string{"unlesbar.example. 300 IN MX 10 mx.unlesbar.example."}},
		"_mta-sts.unlesbar.example. TXT":  {rr: []string{`_mta-sts.unlesbar.example. 300 IN TXT "v=STSv1; id=1"`}},
		"plain.example. MX":               {rr: []string{"plain.example. 300 IN MX 10 mx.plain.example."}},
	}
	richtlinien := map[string]string{
		"sts.example":  stsEnforce,
		"test.example": "version: STSv1\nmode: testing\nmx: mx.test.example\nmax_age: 600\n",
		"zwei.example": stsEnforce,

		"unlesbar.example": "<html>",
	}
	holen := 0
	tr := &TLSRichtlinie{DNS: z.abfrage, STS: func(_ context.Context, d string) ([]byte, error) {
		holen++
		if r, ok := richtlinien[d]; ok {
			return []byte(r), nil
		}
		return nil, errors.New("nicht erreichbar")
	}}
	ctx := context.Background()
	for _, tc := range []struct{ key, status, wert string }{
		{"dane.example", "OK", "dane-only"},
		{"DANE.Example.", "OK", "dane-only"},
		{"halb.example", "NOTFOUND", ""},
		{"offen.example", "NOTFOUND", ""},
		{"kaputt.example", "TEMP", ""},
		{"zeit.example", "TEMP", ""},
		{"tlsafehler.example", "TEMP", ""},
		{"ohnemx.example", "OK", "dane-only"},
		{"sts.example", "OK", "secure match=mx1.sts.example:.mail.sts.example servername=hostname"},
		{"test.example", "NOTFOUND", ""},
		{"zwei.example", "NOTFOUND", ""},
		{"plain.example", "NOTFOUND", ""},
		{"stsdns.example", "TEMP", ""},
		{"ohneabruf.example", "NOTFOUND", ""},
		{"unlesbar.example", "NOTFOUND", ""},
		{".example", "NOTFOUND", ""},
		{"[192.0.2.1]:25", "NOTFOUND", ""},
		{"localhost", "NOTFOUND", ""},
	} {
		a := tr.Nachschlagen(ctx, tc.key)
		if a.Status != tc.status || (tc.wert != "" && a.Wert != tc.wert) {
			t.Errorf("%s: %s %q, erwartet %s %q", tc.key, a.Status, a.Wert, tc.status, tc.wert)
		}
	}

	// Zwischengespeicherte Richtlinie gilt weiter, wenn DNS oder Abruf
	// danach scheitern (keine Herabstufung durch einen Angreifer).
	n := holen
	z["_mta-sts.sts.example. TXT"] = testAntwort{fehler: true}
	if a := tr.Nachschlagen(ctx, "sts.example"); a.Status != "OK" || !strings.HasPrefix(a.Wert, "secure") {
		t.Fatalf("Cache bei DNS-Fehler: %+v", a)
	}
	delete(z, "_mta-sts.sts.example. TXT")
	if a := tr.Nachschlagen(ctx, "sts.example"); a.Status != "OK" {
		t.Fatalf("Cache bei fehlendem TXT: %+v", a)
	}
	z["_mta-sts.sts.example. TXT"] = testAntwort{rr: []string{`_mta-sts.sts.example. 300 IN TXT "v=STSv1; id=neu"`}}
	delete(richtlinien, "sts.example")
	if a := tr.Nachschlagen(ctx, "sts.example"); a.Status != "OK" {
		t.Fatalf("Cache bei Abruffehler: %+v", a)
	}
	if holen != n+1 {
		t.Fatalf("neue id muss genau einen Abruf auslösen: %d", holen-n)
	}
	// Nach max_age ist der Cache abgelaufen.
	tr.Jetzt = func() time.Time { return time.Now().Add(25 * time.Hour) }
	if a := tr.Nachschlagen(ctx, "sts.example"); a.Status != "NOTFOUND" {
		t.Fatalf("abgelaufener Cache: %+v", a)
	}
}

func TestParseSTS(t *testing.T) {
	for _, tc := range []struct {
		in string
		ok bool
	}{
		{stsEnforce, true},
		{"version: STSv1\nmode: none\nmax_age: 0\n", true},
		{"version: STSv2\nmode: enforce\nmx: a.example\nmax_age: 1\n", false},
		{"version: STSv1\nmode: enforce\nmax_age: 1\n", false},
		{"version: STSv1\nmode: streng\nmx: a.example\nmax_age: 1\n", false},
		{"version: STSv1\nmode: enforce\nmx: a.example\nmax_age: 99999999\n", false},
		{"version: STSv1\nmode: enforce\nmx: a.*.example\nmax_age: 1\n", false},
		{"version: STSv1\nmode: enforce\nmx: a.example\n", false},
		{"<html>", false},
	} {
		_, err := ParseSTS([]byte(tc.in))
		if (err == nil) != tc.ok {
			t.Errorf("%q: %v", tc.in, err)
		}
	}
}

func TestSocketmap(t *testing.T) {
	pfad := filepath.Join(t.TempDir(), "tls.sock")
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: pfad, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &SocketmapServer{Tabellen: map[string]Tabelle{"tls": func(_ context.Context, k string) Antwort {
		if k == "dane.example" {
			return Gefunden("dane-only")
		}
		return NichtGefunden()
	}}}
	go s.Bedienen(ctx, l)
	a, err := Abfragen(ctx, pfad, "tls", "dane.example")
	if err != nil || a.Status != "OK" || a.Wert != "dane-only" {
		t.Fatalf("%+v %v", a, err)
	}
	if a, _ := Abfragen(ctx, pfad, "tls", "x.example"); a.Status != "NOTFOUND" {
		t.Fatalf("%+v", a)
	}
	if a, _ := Abfragen(ctx, pfad, "andere", "x.example"); a.Status != "PERM" {
		t.Fatalf("%+v", a)
	}
	// Mehrere Anfragen auf einer Verbindung, wie Postfix sie stellt.
	c, err := net.Dial("unix", pfad)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r := bufio.NewReader(c)
	for i := 0; i < 3; i++ {
		c.Write([]byte(Netstring("tls dane.example")))
		if s, err := LeseNetstring(r); err != nil || s != "OK dane-only" {
			t.Fatalf("%d: %q %v", i, s, err)
		}
	}
	// Kaputte Netstrings beenden nur die Verbindung.
	for _, roh := range []string{"abc:x,", "999999999:x,", "3:abcd"} {
		if _, err := LeseNetstring(bufio.NewReader(strings.NewReader(roh))); err == nil {
			t.Errorf("%q angenommen", roh)
		}
	}
}
