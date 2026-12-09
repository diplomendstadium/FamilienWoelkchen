package mail

import (
	"bytes"
	"context"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"blitiri.com.ar/go/spf"
	"github.com/emersion/go-milter"
	"github.com/emersion/go-msgauth/dkim"
	"github.com/miekg/dns"
)

// milterTest stellt eine Umgebung mit aktiver Domain example.org bereit:
// anna@ mit eigenem Postfach (Grenze 2), bert@ und info@ ohne Postfach,
// info@ ist Standardabsender des Sammelpostfachs.
type milterTest struct {
	t     *testing.T
	s     *Store
	u     *MilterUmgebung
	sicht *Sicht
	txt   map[string][]string
}

func neuerMilterTest(t *testing.T) *milterTest {
	ctx := context.Background()
	s := testStore(t)
	h, _ := s.DomainName(ctx, "example.org")
	if err := s.DNSSpeichern(ctx, h.ID, "{}", true, true); err != nil {
		t.Fatal(err)
	}
	anna, _ := s.AliasAnlegen(ctx, h.ID, "anna", "manuell")
	if _, err := s.PostfachAnlegen(ctx, anna.ID, "x", 50_000_000, 2); err != nil {
		t.Fatal(err)
	}
	s.AliasAnlegen(ctx, h.ID, "bert", "manuell")
	info, _ := s.AliasAnlegen(ctx, h.ID, "info", "manuell")
	if err := s.StandardabsenderSetzen(ctx, info.ID); err != nil {
		t.Fatal(err)
	}
	zu, _ := s.AliasAnlegen(ctx, h.ID, "zu", "manuell")
	s.AliasSperren(ctx, zu.ID, true)
	dkimTXT, _ := DKIMWert(h.DKIMSchluessel)
	m := &milterTest{t: t, s: s, txt: map[string][]string{"fw1._domainkey.example.org": {dkimTXT}}}
	m.u = &MilterUmgebung{S: s, Host: "mail.example.org", Sicht: func() *Sicht { return m.sicht }, Logf: t.Logf,
		DNS: func(context.Context, string, uint16) (*dns.Msg, error) {
			r := new(dns.Msg)
			r.Rcode = dns.RcodeNameError
			return r, nil
		},
		TXT: func(_ context.Context, n string) ([]string, error) {
			if v, ok := m.txt[strings.TrimSuffix(n, ".")]; ok {
				return v, nil
			}
			return nil, &net.DNSError{Err: "no such host", Name: n, IsNotFound: true}
		},
		SPF: func(context.Context, net.IP, string, string) spf.Result { return spf.None },
	}
	m.u.Neu = m.laden
	m.laden()
	return m
}

func (m *milterTest) laden() {
	v, err := m.s.SichtLaden(context.Background())
	if err != nil {
		m.t.Fatal(err)
	}
	m.sicht = v
}

// sitzung verbindet einen go-milter-Client über einen Unix-Socket.
func (m *milterTest) sitzung(neu func() milter.Milter, aktionen milter.OptAction) *milter.ClientSession {
	m.t.Helper()
	pfad := filepath.Join(m.t.TempDir(), "m.sock")
	ctx, cancel := context.WithCancel(context.Background())
	m.t.Cleanup(cancel)
	bedienen, err := MilterLauschen(ctx, pfad, func(*net.UnixConn) bool { return true }, neu, aktionen)
	if err != nil {
		m.t.Fatal(err)
	}
	go bedienen()
	c := milter.NewClientWithOptions("unix", pfad, milter.ClientOptions{Dialer: &net.Dialer{}, ReadTimeout: 30 * time.Second,
		WriteTimeout: 10 * time.Second, ActionMask: aktionen & 0x3f}) // Server spricht Version 2
	m.t.Cleanup(func() { c.Close() })
	s, err := c.Session()
	if err != nil {
		m.t.Fatal(err)
	}
	m.t.Cleanup(func() { s.Close() })
	return s
}

type testMail struct {
	login, from string
	rcpt        []string
	koepfe      [][2]string
	body        string
}

type ergebnis struct {
	stufe string // mail, rcpt, header, ende
	act   *milter.Action
	mods  []milter.ModifyAction
}

func (e ergebnis) code() int {
	if e.act.Code == milter.ActReplyCode {
		return e.act.SMTPCode
	}
	return 0
}

// senden spielt eine Mail wie Postfix ab und hält bei der ersten
// Ablehnung an.
func senden(t *testing.T, s *milter.ClientSession, ip string, x testMail) ergebnis {
	t.Helper()
	pruefe := func(a *milter.Action, err error) bool {
		if err != nil {
			t.Fatal(err)
		}
		return a.Code == milter.ActContinue
	}
	if a, err := s.Conn("client.test", milter.FamilyInet, 50000, ip); !pruefe(a, err) {
		return ergebnis{"conn", a, nil}
	}
	if a, err := s.Helo("client.test"); !pruefe(a, err) {
		return ergebnis{"helo", a, nil}
	}
	if x.login != "" {
		if err := s.Macros(milter.CodeMail, "{auth_authen}", x.login); err != nil {
			t.Fatal(err)
		}
	}
	if a, err := s.Mail("<"+x.from+">", nil); !pruefe(a, err) {
		return ergebnis{"mail", a, nil}
	}
	for _, r := range x.rcpt {
		if a, err := s.Rcpt("<"+r+">", nil); !pruefe(a, err) {
			return ergebnis{"rcpt", a, nil}
		}
	}
	for _, k := range x.koepfe {
		if a, err := s.HeaderField(k[0], k[1]); !pruefe(a, err) {
			return ergebnis{"header", a, nil}
		}
	}
	if a, err := s.HeaderEnd(); !pruefe(a, err) {
		return ergebnis{"header", a, nil}
	}
	mods, a, err := s.BodyReadFrom(strings.NewReader(x.body))
	if err != nil {
		t.Fatal(err)
	}
	return ergebnis{"ende", a, mods}
}

// anwenden baut die Nachricht, wie Postfix sie nach den Änderungen
// weitergibt.
func anwenden(koepfe [][2]string, body string, mods []milter.ModifyAction, from *string) []byte {
	ks := append([][2]string(nil), koepfe...)
	for _, md := range mods {
		switch md.Code {
		case milter.ActChangeFrom:
			*from = strings.Trim(md.From, "<>")
		case milter.ActInsertHeader:
			i := int(md.HeaderIndex)
			ks = append(ks[:i], append([][2]string{{md.HeaderName, md.HeaderValue}}, ks[i:]...)...)
		case milter.ActAddHeader:
			ks = append(ks, [2]string{md.HeaderName, md.HeaderValue})
		case milter.ActChangeHeader:
			n := 0
			for i := range ks {
				if strings.EqualFold(ks[i][0], md.HeaderName) {
					n++
					if n == int(md.HeaderIndex) {
						if md.HeaderValue == "" {
							ks = append(ks[:i], ks[i+1:]...)
						} else {
							ks[i][1] = md.HeaderValue
						}
						break
					}
				}
			}
		}
	}
	var b bytes.Buffer
	for _, k := range ks {
		b.WriteString(k[0] + ": " + k[1] + "\r\n")
	}
	b.WriteString("\r\n" + body)
	return b.Bytes()
}

func standardKoepfe(from string, extra ...[2]string) [][2]string {
	return append([][2]string{{"From", "Anna <" + from + ">"}, {"To", "x@extern.test"}, {"Subject", "Hallo"},
		{"Date", "Mon, 7 Dec 2026 10:00:00 +0100"}, {"Message-ID", "<1@client.test>"}}, extra...)
}

const testText = "Hallo Welt.\r\nZweite Zeile.\r\n"

func TestMilterAus(t *testing.T) {
	m := neuerMilterTest(t)
	aktionen := milter.OptAddHeader | milter.OptChangeHeader | milter.OptChangeFrom
	ctx := context.Background()
	sammel := m.sicht.Sammel

	// Postfach mit eigenem Alias: nur dieser Absender; DKIM-Signatur
	// prüfbar; Sender und fremde DKIM-Signaturen entfernt.
	m.s.EinstellungSetzen(ctx, EinstellungPort25, "ja")
	m.laden()
	k := standardKoepfe("anna@example.org", [2]string{"Sender", "jemand@anders.test"}, [2]string{"DKIM-Signature", "v=1; d=alt.test"})
	e := senden(t, m.sitzung(m.u.NeuerMilterAus, aktionen), "192.0.2.10", testMail{login: "anna@example.org", from: "anna@example.org", rcpt: []string{"x@extern.test"}, koepfe: k, body: testText})
	if e.stufe != "ende" || e.act.Code != milter.ActAccept {
		t.Fatalf("anna: %+v", e)
	}
	var from string
	roh := anwenden(k, testText, e.mods, &from)
	if bytes.Contains(roh, []byte("Sender:")) || bytes.Contains(roh, []byte("alt.test")) {
		t.Errorf("Kopfzeilen nicht entfernt:\n%s", roh)
	}
	vs, err := dkim.VerifyWithOptions(bytes.NewReader(roh), &dkim.VerifyOptions{LookupTXT: func(n string) ([]string, error) { return m.u.TXT(ctx, n) }})
	if err != nil || len(vs) != 1 || vs[0].Err != nil || vs[0].Domain != "example.org" {
		t.Fatalf("DKIM: %v %+v\n%s", err, vs, roh)
	}

	for _, c := range []struct {
		name, login, from string
		koepfe            [][2]string
		rcpt              []string
		stufe             string
		code              int
		text              string
	}{
		{"ohne Anmeldung", "", "anna@example.org", nil, nil, "mail", 530, ""},
		{"fremder Alias", "anna@example.org", "bert@example.org", nil, nil, "mail", 553, "nicht erlaubt"},
		{"From weicht ab", "anna@example.org", "anna@example.org", standardKoepfe("bert@example.org"), nil, "header", 550, ""},
		{"zwei From", "anna@example.org", "anna@example.org", append(standardKoepfe("anna@example.org"), [2]string{"From", "anna@example.org"}), nil, "header", 550, ""},
		{"Sammel als Alias mit Postfach", sammel, "anna@example.org", nil, nil, "mail", 553, "eigenes Postfach"},
		{"Sammel als gesperrter Alias", sammel, "zu@example.org", nil, nil, "mail", 553, "nicht erlaubt"},
		{"Sammel als fremde Domain", sammel, "x@fremd.test", nil, nil, "mail", 553, "nicht erlaubt"},
		{"Sammel als interne Adresse", sammel, sammel, nil, nil, "mail", 553, "Standardabsender"},
	} {
		if c.koepfe == nil {
			c.koepfe = standardKoepfe(c.from)
		}
		if c.rcpt == nil {
			c.rcpt = []string{"x@extern.test"}
		}
		e := senden(t, m.sitzung(m.u.NeuerMilterAus, aktionen), "192.0.2.10", testMail{login: c.login, from: c.from, rcpt: c.rcpt, koepfe: c.koepfe, body: testText})
		if e.stufe != c.stufe || e.code() != c.code || !strings.Contains(e.act.SMTPText, c.text) {
			t.Errorf("%s: %s %d, soll %s %d (%s)", c.name, e.stufe, e.code(), c.stufe, c.code, e.act.SMTPText)
		}
	}

	// Sammelpostfach: freie Aliase, postmaster@ und neue Adressen (Alias
	// entsteht erst mit der angenommenen Mail).
	for _, a := range []string{"bert@example.org", "postmaster@example.org", "neu@example.org"} {
		e := senden(t, m.sitzung(m.u.NeuerMilterAus, aktionen), "192.0.2.10", testMail{login: sammel, from: a, rcpt: []string{"x@extern.test"}, koepfe: standardKoepfe(a), body: testText})
		if e.act.Code != milter.ActAccept {
			t.Errorf("Sammel als %s: %+v", a, e.act)
		}
	}
	if a, err := m.s.AliasAdresse(ctx, "neu", "example.org"); err != nil || a.Herkunft != "versand" {
		t.Errorf("Versandalias: %+v %v", a, err)
	}

	// Absenderkorrektur: Antwort vom Standardabsender auf eine Mail an bert@.
	m.s.ZuordnungMerken(ctx, "<frage@extern.test>", []string{"bert@example.org"})
	k = standardKoepfe("info@example.org", [2]string{"In-Reply-To", "<frage@extern.test>"})
	e = senden(t, m.sitzung(m.u.NeuerMilterAus, aktionen), "192.0.2.10", testMail{login: sammel, from: "info@example.org", rcpt: []string{"x@extern.test"}, koepfe: k, body: testText})
	from = "info@example.org"
	roh = anwenden(k, testText, e.mods, &from)
	if e.act.Code != milter.ActAccept || from != "bert@example.org" || !bytes.Contains(roh, []byte("From: \"Anna\" <bert@example.org>")) {
		t.Fatalf("Absenderkorrektur: %s\n%s", from, roh)
	}
	if vs, _ := dkim.VerifyWithOptions(bytes.NewReader(roh), &dkim.VerifyOptions{LookupTXT: func(n string) ([]string, error) { return m.u.TXT(ctx, n) }}); len(vs) != 1 || vs[0].Err != nil {
		t.Errorf("DKIM nach Korrektur: %+v", vs)
	}
	// Ohne Standardabsender oder ohne eindeutige Zuordnung keine Korrektur.
	m.s.ZuordnungMerken(ctx, "<zwei@extern.test>", []string{"bert@example.org", "neu@example.org"})
	for _, ref := range []string{"<zwei@extern.test>", "<unbekannt@extern.test>"} {
		k = standardKoepfe("info@example.org", [2]string{"References", "<a@b.test> " + ref})
		e = senden(t, m.sitzung(m.u.NeuerMilterAus, aktionen), "192.0.2.10", testMail{login: sammel, from: "info@example.org", rcpt: []string{"x@extern.test"}, koepfe: k, body: testText})
		for _, md := range e.mods {
			if md.Code == milter.ActChangeFrom {
				t.Errorf("Korrektur bei %s", ref)
			}
		}
	}

	// Versandgrenze: anna hat 2 je Tag; eine ist schon gezählt.
	senden(t, m.sitzung(m.u.NeuerMilterAus, aktionen), "192.0.2.10", testMail{login: "anna@example.org", from: "anna@example.org", rcpt: []string{"x@extern.test"}, koepfe: standardKoepfe("anna@example.org"), body: testText})
	e = senden(t, m.sitzung(m.u.NeuerMilterAus, aktionen), "192.0.2.10", testMail{login: "anna@example.org", from: "anna@example.org", rcpt: []string{"x@extern.test"}, koepfe: standardKoepfe("anna@example.org"), body: testText})
	if e.stufe != "rcpt" || e.code() != 451 {
		t.Errorf("Versandgrenze nach außen: %s %d", e.stufe, e.code())
	}
	if ext, int := m.s.VersandHeute(ctx, annaID(t, m)); ext != 2 || int != 0 {
		t.Errorf("Zähler nach außen: %d/%d", ext, int)
	}
	// Innerhalb des Servers gilt dreimal die Grenze (6), auch an eine andere
	// eigene Domain; jede Nachricht zählt einmal, egal wie viele Empfänger.
	intern := func() ergebnis {
		return senden(t, m.sitzung(m.u.NeuerMilterAus, aktionen), "192.0.2.10", testMail{login: "anna@example.org", from: "anna@example.org",
			rcpt: []string{"bert@example.org", "info@example.org"}, koepfe: standardKoepfe("anna@example.org"), body: testText})
	}
	for i := 0; i < 6; i++ {
		if e = intern(); e.stufe != "ende" || e.code() != 0 {
			t.Fatalf("interne Mail %d: %s %d", i+1, e.stufe, e.code())
		}
	}
	if ext, int := m.s.VersandHeute(ctx, annaID(t, m)); ext != 2 || int != 6 {
		t.Errorf("Zähler im Server: %d/%d", ext, int)
	}
	// Beide Grenzen erreicht: Ablehnung schon bei MAIL FROM.
	if e = intern(); e.stufe != "mail" || e.code() != 451 {
		t.Errorf("beide Grenzen: %s %d", e.stufe, e.code())
	}
	// Nur die interne Grenze erreicht: eine Nachricht nur an Adressen des
	// Servers wird am Ende abgelehnt, eine mit externem Empfänger zählt
	// nach außen.
	m.s.DB.Exec(`UPDATE versand SET n = 0`)
	if e = intern(); e.stufe != "ende" || e.code() != 451 {
		t.Errorf("Grenze im Server: %s %d", e.stufe, e.code())
	}
	e = senden(t, m.sitzung(m.u.NeuerMilterAus, aktionen), "192.0.2.10", testMail{login: "anna@example.org", from: "anna@example.org",
		rcpt: []string{"bert@example.org", "x@extern.test"}, koepfe: standardKoepfe("anna@example.org"), body: testText})
	if e.stufe != "ende" || e.code() != 0 {
		t.Errorf("gemischte Mail: %s %d", e.stufe, e.code())
	}
	if ext, int := m.s.VersandHeute(ctx, annaID(t, m)); ext != 1 || int != 6 {
		t.Errorf("gemischte Mail zählt nach außen: %d/%d", ext, int)
	}

	// Ohne Port-25-Nachweis nur an eigene Domains.
	m.s.EinstellungSetzen(ctx, EinstellungPort25, "")
	m.laden()
	e = senden(t, m.sitzung(m.u.NeuerMilterAus, aktionen), "192.0.2.10", testMail{login: sammel, from: "bert@example.org", rcpt: []string{"anna@example.org", "x@extern.test"}, koepfe: standardKoepfe("bert@example.org"), body: testText})
	if e.stufe != "rcpt" || e.code() != 451 {
		t.Errorf("Port 25: %s %d", e.stufe, e.code())
	}
}

func TestMilterEin(t *testing.T) {
	m := neuerMilterTest(t)
	ctx := context.Background()
	aktionen := milter.OptAddHeader | milter.OptChangeHeader
	m.txt["_dmarc.fremd.test"] = []string{"v=DMARC1; p=reject"}
	m.txt["_dmarc.locker.test"] = []string{"v=DMARC1; p=none"}
	spfErg := spf.Fail
	m.u.SPF = func(context.Context, net.IP, string, string) spf.Result { return spfErg }

	k := func(from string) [][2]string {
		return [][2]string{{"Authentication-Results", "mail.example.org; dmarc=pass"}, {"Authentication-Results", "mx.extern.test; spf=pass"},
			{"From", from}, {"Subject", "Hallo"}, {"Message-ID", "<ein1@fremd.test>"}}
	}
	// DMARC-Fehlschlag bei p=reject: Ablehnung am Ende der Daten.
	e := senden(t, m.sitzung(m.u.NeuerMilterEin, aktionen), "192.0.2.20", testMail{from: "a@fremd.test", rcpt: []string{"bert@example.org"}, koepfe: k("a@fremd.test"), body: testText})
	if e.stufe != "ende" || e.code() != 550 {
		t.Fatalf("DMARC reject: %s %d %s", e.stufe, e.code(), e.act.SMTPText)
	}
	// p=none: Annahme; eigene AR-Zeile oben, fremde Zeile mit unserer ID weg.
	e = senden(t, m.sitzung(m.u.NeuerMilterEin, aktionen), "192.0.2.20", testMail{from: "a@locker.test", rcpt: []string{"bert@example.org", "neu1@example.org"}, koepfe: k("a@locker.test"), body: testText})
	if e.act.Code != milter.ActAccept {
		t.Fatalf("p=none: %+v", e.act)
	}
	var f string
	roh := string(anwenden(k("a@locker.test"), testText, e.mods, &f))
	if !strings.HasPrefix(roh, "Authentication-Results: mail.example.org;") || strings.Count(roh, "mail.example.org;") != 1 ||
		!strings.Contains(roh, "mx.extern.test; spf=pass") || !strings.Contains(roh, "spf=fail") || !strings.Contains(roh, "dmarc=fail") {
		t.Errorf("Authentication-Results:\n%s", roh)
	}
	// SPF bestanden und ausgerichtet: DMARC besteht trotz p=reject.
	spfErg = spf.Pass
	e = senden(t, m.sitzung(m.u.NeuerMilterEin, aktionen), "192.0.2.20", testMail{from: "a@fremd.test", rcpt: []string{"bert@example.org"}, koepfe: k("a@fremd.test"), body: testText})
	if e.act.Code != milter.ActAccept {
		t.Errorf("SPF pass: %+v", e.act)
	}

	// Catchall: neu1@ ist als Alias entstanden; Zuordnung für bert@ und neu1@.
	if a, err := m.s.AliasAdresse(ctx, "neu1", "example.org"); err != nil || a.Herkunft != "catchall" {
		t.Errorf("Catchall: %+v %v", a, err)
	}
	if _, ok := m.s.ZuordnungFinden(ctx, "<ein1@fremd.test>"); ok {
		t.Error("Zuordnung mit zwei Aliasen ist nicht eindeutig")
	}
	// Tagesgrenze für neue Aliase: vorübergehend abgelehnt beim RCPT.
	h, _ := m.s.DomainName(ctx, "example.org")
	for i := m.s.NeueAliaseHeute(ctx, h.ID); i < MaxNeueAliaseJeTag; i++ {
		m.s.AliasAutomatisch(ctx, "example.org", "x"+string(rune('a'+i)), "catchall")
	}
	m.laden()
	e = senden(t, m.sitzung(m.u.NeuerMilterEin, aktionen), "192.0.2.20", testMail{from: "a@fremd.test", rcpt: []string{"ganzneu@example.org"}, koepfe: k("a@fremd.test"), body: testText})
	if e.stufe != "rcpt" || e.code() != 451 {
		t.Errorf("Tagesgrenze: %s %d", e.stufe, e.code())
	}

	// Sperrliste: Treffer lehnt bei MAIL FROM ab.
	m.u.DNS = func(_ context.Context, n string, _ uint16) (*dns.Msg, error) {
		r := new(dns.Msg)
		rr, _ := dns.NewRR(n + " 60 IN A 127.0.0.4")
		r.Answer = append(r.Answer, rr)
		return r, nil
	}
	e = senden(t, m.sitzung(m.u.NeuerMilterEin, aktionen), "192.0.2.20", testMail{from: "a@fremd.test", rcpt: []string{"bert@example.org"}, koepfe: k("a@fremd.test"), body: testText})
	if e.stufe != "mail" || e.code() != 550 {
		t.Errorf("ZEN: %s %d", e.stufe, e.code())
	}
	z := m.s.Zaehler(ctx)
	if z["zen.treffer"] != 1 || z["dmarc.abgelehnt"] != 1 || z["dmarc.pass"] != 1 {
		t.Errorf("Zähler: %v", z)
	}
}

func TestZEN(t *testing.T) {
	ctx := context.Background()
	antwort := func(rcode int, as ...string) DNSAbfrage {
		return func(_ context.Context, n string, _ uint16) (*dns.Msg, error) {
			if !strings.HasSuffix(n, ".zen.spamhaus.org.") {
				t.Errorf("Abfrage %s", n)
			}
			r := new(dns.Msg)
			r.Rcode = rcode
			for _, a := range as {
				rr, _ := dns.NewRR(n + " 60 IN A " + a)
				r.Answer = append(r.Answer, rr)
			}
			return r, nil
		}
	}
	ip := net.ParseIP("203.0.113.7")
	for _, c := range []struct {
		q    DNSAbfrage
		soll string
	}{
		{antwort(dns.RcodeNameError), "ok"},
		{antwort(dns.RcodeSuccess, "127.0.0.2"), "treffer"},
		{antwort(dns.RcodeSuccess, "127.0.0.11"), "treffer"},
		{antwort(dns.RcodeSuccess, "127.0.0.12"), "ok"},
		{antwort(dns.RcodeSuccess, "127.255.255.254"), "fehler"},
		{antwort(dns.RcodeSuccess, "127.0.0.4", "127.255.255.252"), "fehler"},
		{antwort(dns.RcodeSuccess, "10.0.0.1"), "fehler"},
		{antwort(dns.RcodeServerFailure), "fehler"},
	} {
		if got := zenErgebnis(ctx, c.q, ip); got != c.soll {
			t.Errorf("%s statt %s", got, c.soll)
		}
	}
	var name string
	zenErgebnis(ctx, func(_ context.Context, n string, _ uint16) (*dns.Msg, error) {
		name = n
		return &dns.Msg{MsgHdr: dns.MsgHdr{Rcode: dns.RcodeNameError}}, nil
	}, net.ParseIP("2001:db8::1"))
	if name != "1.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.8.b.d.0.1.0.0.2.zen.spamhaus.org." {
		t.Errorf("IPv6-Name %s", name)
	}
	if zenErgebnis(ctx, nil, net.ParseIP("127.0.0.1")) != "ok" {
		t.Error("Loopback abgefragt")
	}
}

func annaID(t *testing.T, m *milterTest) int64 {
	t.Helper()
	p, ok := m.sicht.Postfaecher["anna@example.org"]
	if !ok {
		t.Fatal("anna fehlt")
	}
	return p.ID
}
