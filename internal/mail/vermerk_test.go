package mail

import (
	"bytes"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-smtp"
)

func TestVermerkText(t *testing.T) {
	// 07.12.2026 13:32 UTC ist 14:32 Uhr in Berlin (Winterzeit).
	zeit := time.Date(2026, 12, 7, 13, 32, 0, 0, time.UTC)
	for _, c := range []struct {
		adressen []string
		soll     string
	}{
		{[]string{"anna@familie.test"}, "Am 07.12.2026 um 14:32 Uhr über die Adresse anna@familie.test empfangen"},
		{[]string{"a@x.test", "b@y.test"}, "Am 07.12.2026 um 14:32 Uhr über die Adressen a@x.test und b@y.test empfangen"},
		{[]string{"a@x.test", "b@x.test", "c@x.test"}, "Am 07.12.2026 um 14:32 Uhr über die Adressen a@x.test, b@x.test und c@x.test empfangen"},
		{[]string{"post@xn--mller-kva.example"}, "Am 07.12.2026 um 14:32 Uhr über die Adresse post@müller.example empfangen"},
	} {
		if got := VermerkText(zeit, c.adressen); got != c.soll {
			t.Errorf("%v: %q", c.adressen, got)
		}
	}
	// Sommerzeit: 13:32 UTC ist 15:32 Uhr.
	if got := VermerkText(time.Date(2026, 7, 1, 13, 32, 0, 0, time.UTC), []string{"a@x.test"}); !strings.Contains(got, "01.07.2026 um 15:32 Uhr") {
		t.Error(got)
	}
}

const vermerkTestText = "Am 07.12.2026 um 14:32 Uhr über die Adresse anna@familie.test empfangen"

func einpacken(t *testing.T, nachricht string) string {
	t.Helper()
	var b bytes.Buffer
	if err := VermerkEinpacken(&b, strings.NewReader(nachricht), vermerkTestText); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// Eine eingepackte Nachricht: oben die Kopfzeile, dann multipart/mixed mit
// dem Vermerk und dem unveränderten Original samt Inhaltsköpfen.
func TestVermerkEinpacken(t *testing.T) {
	original := "Received: from x\r\n by y; Mon, 7 Dec 2026 14:32:00 +0100\r\n" +
		"From: Bert <bert@example.net>\r\nTo: anna@familie.test\r\nSubject: =?utf-8?q?Gr=C3=BC=C3=9Fe?=\r\n" +
		"MIME-Version: 1.0\r\nContent-Type: multipart/alternative;\r\n boundary=\"innen\"\r\nContent-Language: de\r\n\r\n" +
		"--innen\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\nHallo Anna, schöne Grüße\r\n" +
		"--innen\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<p>Hallo</p>\r\n--innen--\r\n"
	out := einpacken(t, original)
	m, err := mail.ReadMessage(strings.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	dec := new(mime.WordDecoder)
	if v, _ := dec.DecodeHeader(m.Header.Get(VermerkKopf)); v != vermerkTestText {
		t.Errorf("Kopfzeile: %q", v)
	}
	if !strings.HasPrefix(out, VermerkKopf+": ") || m.Header.Get("Subject") != "=?utf-8?q?Gr=C3=BC=C3=9Fe?=" || m.Header.Get("Received") == "" {
		t.Errorf("Köpfe:\n%s", out)
	}
	if m.Header.Get("Content-Language") != "" || len(m.Header["Mime-Version"]) != 1 {
		t.Errorf("Inhaltsköpfe außen: %v", m.Header)
	}
	mt, p, err := mime.ParseMediaType(m.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/mixed" {
		t.Fatalf("%s %v", mt, err)
	}
	mr := multipart.NewReader(m.Body, p["boundary"])
	teil, err := mr.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	text, _ := io.ReadAll(teil) // multipart dekodiert quoted-printable
	if string(text) != vermerkTestText || teil.Header.Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Errorf("Vermerkteil: %q %v", text, teil.Header)
	}
	teil, err = mr.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	if teil.Header.Get("Content-Language") != "de" || !strings.Contains(teil.Header.Get("Content-Type"), "multipart/alternative") {
		t.Errorf("Originalteil: %v", teil.Header)
	}
	if _, err := mr.NextPart(); err != io.EOF {
		t.Errorf("weitere Teile: %v", err)
	}
	// Der Originalkörper steht Byte für Byte im zweiten Teil.
	koerper := original[strings.Index(original, "\r\n\r\n")+4:]
	if !strings.Contains(out, "Content-Language: de\r\n\r\n"+koerper+"\r\n--=_fw-vermerk-") {
		t.Errorf("Originalkörper verändert:\n%s", out)
	}
}

func TestVermerkOhneUmbau(t *testing.T) {
	// Signiert, verschlüsselt: nur die Kopfzeile, Inhalt Byte für Byte.
	for _, typ := range []string{
		"multipart/signed; protocol=\"application/pgp-signature\"; boundary=\"s\"",
		"Multipart/Encrypted; boundary=x",
		"application/pkcs7-mime; smime-type=enveloped-data",
		"application/x-pkcs7-mime",
	} {
		original := "From: a@example.net\r\nContent-Type: " + typ + "\r\n\r\n--s\r\nInhalt\r\n"
		out := einpacken(t, original)
		_, rest, _ := strings.Cut(out, "\r\n")
		if !strings.HasPrefix(out, VermerkKopf+": =?utf-8?q?") || rest != original {
			t.Errorf("%s:\n%s", typ, out)
		}
	}
	// Ohne Kopf, ohne Leerzeile oder mit überlangem Kopf: nur die Kopfzeile.
	for _, original := range []string{
		"",
		"Kein Kopf\r\nnur Text\r\n",
		"X-Lang: " + strings.Repeat("a", 70<<10) + "\r\n\r\nText\r\n",
		strings.Repeat("X-Viel: "+strings.Repeat("b", 900)+"\r\n", 300) + "\r\nText\r\n",
	} {
		out := einpacken(t, original)
		_, rest, _ := strings.Cut(out, "\r\n")
		if rest != original {
			t.Errorf("%.40q verändert", original)
		}
	}
	// Ohne Content-Type: eingepackt, das Original bleibt text/plain.
	out := einpacken(t, "Subject: x\r\n\r\nText\r\n")
	if !strings.Contains(out, "multipart/mixed") || !strings.HasSuffix(out, "\r\n\r\nText\r\n\r\n--"+out[strings.LastIndex(out, "--=_fw")+2:]) {
		t.Errorf("ohne Content-Type:\n%s", out)
	}
}

// Postfix-Ersatz und Dovecot-Ersatz um die Zustellung.
type dovecotAttrappe struct {
	mu        sync.Mutex
	daten     []string
	rcpts     []string
	ablehnen  error
	verbunden int
}

type dovecotSitzung struct {
	d     *dovecotAttrappe
	rcpts []string
}

func (s *dovecotSitzung) Reset()                               { s.rcpts = nil }
func (s *dovecotSitzung) Logout() error                        { return nil }
func (s *dovecotSitzung) Mail(string, *smtp.MailOptions) error { return nil }
func (s *dovecotSitzung) Data(io.Reader) error                 { return errors.New("LMTP") }
func (s *dovecotSitzung) Rcpt(an string, _ *smtp.RcptOptions) error {
	s.d.mu.Lock()
	defer s.d.mu.Unlock()
	if s.d.ablehnen != nil {
		return s.d.ablehnen
	}
	s.rcpts = append(s.rcpts, an)
	s.d.rcpts = append(s.d.rcpts, an)
	return nil
}
func (s *dovecotSitzung) LMTPData(r io.Reader, st smtp.StatusCollector) error {
	b, _ := io.ReadAll(r)
	s.d.mu.Lock()
	s.d.daten = append(s.d.daten, string(b))
	s.d.mu.Unlock()
	for _, a := range s.rcpts {
		st.SetStatus(a, nil)
	}
	return nil
}

func lauschen(t *testing.T, srv *smtp.Server, pfad string) {
	t.Helper()
	l, err := net.Listen("unix", pfad)
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close() })
}

func vermerkUmgebung(t *testing.T) (*VermerkZustellung, *dovecotAttrappe, string, *Sicht) {
	dir := t.TempDir()
	d := &dovecotAttrappe{}
	ds := smtp.NewServer(smtp.BackendFunc(func(*smtp.Conn) (smtp.Session, error) {
		d.mu.Lock()
		d.verbunden++
		d.mu.Unlock()
		return &dovecotSitzung{d: d}, nil
	}))
	ds.LMTP, ds.Domain = true, "dovecot"
	lauschen(t, ds, filepath.Join(dir, "dovecot"))
	v := &Sicht{Intern: "mail.example.org", Sammel: "sammel@mail.example.org",
		Domains: map[string]DomainSicht{"familie.test": {Annahme: true, DNSOK: true}, "offen.test": {Annahme: true, DNSOK: true, Catchall: true}},
		Aliase:  map[string]AliasSicht{"anna@familie.test": {}, "bert@familie.test": {}, "weg@familie.test": {Gesperrt: true}, "eigen@familie.test": {Postfach: true}}}
	var aktuell *Sicht = v
	z := &VermerkZustellung{Sicht: func() *Sicht { return aktuell }, Dovecot: filepath.Join(dir, "dovecot"),
		Jetzt: func() time.Time { return time.Date(2026, 12, 7, 13, 32, 0, 0, time.UTC) }, Logf: t.Logf}
	lauschen(t, z.Server(), filepath.Join(dir, "vermerk"))
	t.Cleanup(func() { aktuell = nil })
	return z, d, filepath.Join(dir, "vermerk"), v
}

type empfaenger struct {
	an, orcpt string
}

// postfix stellt eine Nachricht wie Postfix' lmtp-Client zu und liefert die
// Antwort je Empfänger (nil: angenommen).
func postfix(t *testing.T, pfad string, nachricht string, an ...empfaenger) []error {
	t.Helper()
	c, err := net.Dial("unix", pfad)
	if err != nil {
		t.Fatal(err)
	}
	k := smtp.NewClientLMTP(c)
	defer k.Close()
	if err := k.Hello("postfix"); err != nil {
		t.Fatal(err)
	}
	if ok, _ := k.Extension("DSN"); !ok {
		t.Fatal("ohne DSN übergibt Postfix kein ORCPT")
	}
	if err := k.Mail("bert@example.net", nil); err != nil {
		t.Fatal(err)
	}
	fehler := make([]error, len(an))
	var angenommen []int
	for i, e := range an {
		var o *smtp.RcptOptions
		if e.orcpt != "" {
			o = &smtp.RcptOptions{OriginalRecipientType: smtp.DSNAddressTypeRFC822, OriginalRecipient: e.orcpt}
		}
		if fehler[i] = k.Rcpt(e.an, o); fehler[i] == nil {
			angenommen = append(angenommen, i)
		}
	}
	if len(angenommen) == 0 {
		return fehler
	}
	w, err := k.Data()
	if err != nil {
		t.Fatal(err)
	}
	io.WriteString(w, nachricht)
	_, err = w.CloseWithLMTPResponse()
	var le smtp.LMTPDataError
	if errors.As(err, &le) {
		for _, i := range angenommen {
			if se, ok := le[an[i].an]; ok {
				fehler[i] = se
			}
		}
	} else if err != nil {
		t.Fatal(err)
	}
	return fehler
}

func vermerkAus(t *testing.T, nachricht string) string {
	t.Helper()
	m, err := mail.ReadMessage(strings.NewReader(nachricht))
	if err != nil {
		t.Fatal(err)
	}
	v, err := new(mime.WordDecoder).DecodeHeader(m.Header.Get(VermerkKopf))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

const einfacheMail = "From: bert@example.net\r\nSubject: Hallo\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nHallo!\r\n"

func TestVermerkZustellung(t *testing.T) {
	_, d, pfad, _ := vermerkUmgebung(t)
	sammel := "sammel@mail.example.org"

	// Ein Alias: Vermerk mit genau dieser Adresse.
	if f := postfix(t, pfad, einfacheMail, empfaenger{sammel, "anna@familie.test"}); f[0] != nil {
		t.Fatal(f)
	}
	if len(d.daten) != 1 || !strings.Contains(d.daten[0], "multipart/mixed") ||
		vermerkAus(t, d.daten[0]) != "Am 07.12.2026 um 14:32 Uhr über die Adresse anna@familie.test empfangen" {
		t.Fatalf("Zustellung:\n%v", d.daten)
	}

	// Zwei Aliase derselben Mail: eine Zustellung, beide Adressen, zwei
	// Antworten; ein fremder Empfänger wird abgelehnt.
	d.daten = nil
	f := postfix(t, pfad, einfacheMail,
		empfaenger{sammel, "anna@familie.test"}, empfaenger{"jemand@mail.example.org", "x@familie.test"}, empfaenger{"Sammel@mail.example.org", "irgendwer@offen.test"})
	if f[0] != nil || f[2] != nil {
		t.Fatalf("Antworten: %v", f)
	}
	var se *smtp.SMTPError
	if !errors.As(f[1], &se) || se.Code != 550 {
		t.Errorf("fremder Empfänger: %v", f[1])
	}
	if len(d.daten) != 1 || !strings.HasSuffix(vermerkAus(t, d.daten[0]), "über die Adressen anna@familie.test und irgendwer@offen.test empfangen") {
		t.Fatalf("zwei Aliase:\n%v", d.daten)
	}
	if n := strings.Count(strings.Join(d.rcpts, " "), sammel); n != 2 {
		t.Errorf("Dovecot-RCPT je Transaktion genau einmal erwartet: %v", d.rcpts)
	}

	// Kein Vermerk ohne echten Aliasbezug: ohne ORCPT, ORCPT ist das
	// Sammelpostfach selbst, ein unbekannter, gesperrter oder einem eigenen
	// Postfach gehörender Alias. Die Mail kommt unverändert an.
	for _, orcpt := range []string{"", sammel, "fremd@familie.test", "weg@familie.test", "eigen@familie.test", "anna@anderswo.test"} {
		d.daten = nil
		if f := postfix(t, pfad, einfacheMail, empfaenger{sammel, orcpt}); f[0] != nil {
			t.Fatal(f)
		}
		if len(d.daten) != 1 || d.daten[0] != einfacheMail {
			t.Errorf("ORCPT %q: verändert:\n%v", orcpt, d.daten)
		}
	}
}

func TestVermerkFehlerWeiterreichen(t *testing.T) {
	z, d, pfad, _ := vermerkUmgebung(t)
	sammel := "sammel@mail.example.org"
	// Kontingent: Dovecots Antwort kommt unverändert bei Postfix an.
	d.ablehnen = &smtp.SMTPError{Code: 552, EnhancedCode: smtp.EnhancedCode{5, 2, 2}, Message: "Mailbox is full"}
	f := postfix(t, pfad, einfacheMail, empfaenger{sammel, "anna@familie.test"}, empfaenger{sammel, "bert@familie.test"})
	var se *smtp.SMTPError
	for _, e := range f {
		if !errors.As(e, &se) || se.Code != 552 || se.EnhancedCode != (smtp.EnhancedCode{5, 2, 2}) {
			t.Errorf("Kontingent: %v", f)
		}
	}
	d.ablehnen = nil
	// Dovecot nicht erreichbar: vorübergehend, Postfix behält die Mail.
	z.Dovecot = filepath.Join(t.TempDir(), "fehlt")
	f = postfix(t, pfad, einfacheMail, empfaenger{sammel, "anna@familie.test"})
	if !errors.As(f[0], &se) || se.Code != 451 {
		t.Errorf("ohne Dovecot: %v", f)
	}
	// Mailbestand noch nicht geladen: vorübergehend.
	z.Sicht = func() *Sicht { return nil }
	f = postfix(t, pfad, einfacheMail, empfaenger{sammel, "anna@familie.test"})
	if !errors.As(f[0], &se) || se.Code != 451 {
		t.Errorf("ohne Sicht: %v", f)
	}
}

// Jeder Empfänger bekommt seine Antwort in der gelieferten Schreibweise;
// sonst hielte Postfix eine zugestellte Mail für gescheitert und wiederholte sie.
func TestVermerkSchreibweise(t *testing.T) {
	klein, gross := "sammel@mail.example.org", "Sammel@mail.example.org"
	for _, an := range [][]string{{gross}, {klein, gross}, {gross, klein, gross}, {klein, klein}} {
		_, d, pfad, _ := vermerkUmgebung(t)
		var e []empfaenger
		for _, a := range an {
			e = append(e, empfaenger{a, "anna@familie.test"})
		}
		for i, f := range postfix(t, pfad, einfacheMail, e...) {
			if f != nil {
				t.Errorf("%v: Antwort %d: %v", an, i, f)
			}
		}
		if len(d.daten) != 1 {
			t.Errorf("%v: %d Zustellungen", an, len(d.daten))
		}
	}
}
