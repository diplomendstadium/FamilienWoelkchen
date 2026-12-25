package mail

// Empfangsvermerk im Sammelpostfach (SPEC.md 15.2): Postfix stellt Mails an
// das Sammelpostfach über einen eigenen LMTP-Transport an den Maildienst zu
// (VermerkSock im Postfix-Chroot); der Maildienst setzt über die Nachricht
// einen kurzen Klartext-Vermerk mit Zeit und Aliasadresse und reicht sie per
// LMTP an Dovecot weiter. Das LMTP-Protokoll beider Seiten übernimmt
// emersion/go-smtp (SPEC.md 3.4: kein eigener SMTP-Server).
//
// Die Aliasadresse stammt aus dem ursprünglichen Empfänger, den Postfix je
// Empfänger als ORCPT übergibt. Der Maildienst übernimmt sie nur, wenn sie
// nach seiner eigenen Aliastabelle tatsächlich im Sammelpostfach landet;
// Port 25 nimmt keine DSN-Parameter an, ein Absender kann ORCPT also nicht
// vorgeben. Die Nachricht wird gestreamt, nie ganz im Speicher gehalten.

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"os"
	"strings"
	"time"

	"github.com/emersion/go-smtp"
)

const (
	// VermerkSock ist der LMTP-Zugang für Postfix (Chroot: fw-milter/vermerk.sock).
	VermerkSock = MilterDir + "/vermerk.sock"
	// VermerkTransport ist der Postfix-Transport (lmtp läuft im Chroot).
	VermerkTransport = "lmtp:unix:fw-milter/vermerk.sock"
	// VermerkKopf ist die Kopfzeile mit demselben Vermerk.
	VermerkKopf = "X-FamilienWoelkchen-Empfangen"
)

// kopfMax begrenzt den Kopfbereich, den der Vermerk vor dem Einpacken liest.
const kopfMax = 256 << 10

// Inhaltsarten, die nur die Kopfzeile erhalten: Signatur und Verschlüsselung
// bleiben für Mailprogramme prüfbar.
var vermerkUnveraendert = map[string]bool{
	"multipart/signed":         true,
	"multipart/encrypted":      true,
	"application/pkcs7-mime":   true,
	"application/x-pkcs7-mime": true,
}

// VermerkText bildet den Vermerk, etwa „Am 07.12.2026 um 14:32 Uhr über
// die Adresse a@familie.test empfangen“ (Zeit in Europe/Berlin).
func VermerkText(t time.Time, adressen []string) string {
	t = t.In(berlin)
	anzeige := make([]string, len(adressen))
	for i, a := range adressen {
		if l, d, ok := strings.Cut(a, "@"); ok {
			a = l + "@" + DomainAnzeige(d)
		}
		anzeige[i] = a
	}
	liste := "die Adresse " + anzeige[0]
	if n := len(anzeige); n > 1 {
		liste = "die Adressen " + strings.Join(anzeige[:n-1], ", ") + " und " + anzeige[n-1]
	}
	return "Am " + t.Format("02.01.2006") + " um " + t.Format("15:04") + " Uhr über " + liste + " empfangen"
}

// VermerkEinpacken schreibt die Nachricht aus r mit Vermerk nach w: oben die
// Kopfzeile VermerkKopf, darunter multipart/mixed mit dem Vermerk als
// text/plain und der ursprünglichen Nachricht samt ihren Inhaltsköpfen als
// unverändertem zweiten Teil. Signierte und verschlüsselte Nachrichten und
// Nachrichten mit unlesbarem Kopf erhalten nur die Kopfzeile.
func VermerkEinpacken(w io.Writer, r io.Reader, text string) error {
	br := bufio.NewReaderSize(r, 64<<10)
	kopf := []byte(VermerkKopf + ": " + mime.QEncoding.Encode("utf-8", text) + "\r\n")
	var roh []byte      // gelesener Kopf, unverändert
	var felder [][]byte // Kopffelder mit Folgezeilen
	leerzeile := false
	for {
		zeile, err := br.ReadSlice('\n')
		if err == bufio.ErrBufferFull || len(roh)+len(zeile) > kopfMax {
			return durchreichen(w, kopf, append(roh, zeile...), br)
		}
		if err != nil && err != io.EOF {
			return err
		}
		if len(zeile) == 0 {
			break
		}
		if string(zeile) == "\r\n" || string(zeile) == "\n" {
			leerzeile = true
			break
		}
		fortsetzung := zeile[0] == ' ' || zeile[0] == '\t'
		if fortsetzung && len(felder) > 0 {
			felder[len(felder)-1] = append(felder[len(felder)-1], zeile...)
		} else if name, _, ok := bytes.Cut(zeile, []byte(":")); ok && !fortsetzung && len(name) > 0 && !bytes.ContainsAny(name, " \t") {
			felder = append(felder, append([]byte(nil), zeile...))
		} else {
			// Kein Kopffeld: nichts umbauen.
			return durchreichen(w, kopf, append(roh, zeile...), br)
		}
		roh = append(roh, zeile...)
		if err == io.EOF {
			break
		}
	}
	if len(felder) == 0 || vermerkUnveraendert[medientyp(felder)] {
		if leerzeile {
			roh = append(roh, "\r\n"...)
		}
		return durchreichen(w, kopf, roh, br)
	}

	g, err := grenze()
	if err != nil {
		return err
	}
	var b bytes.Buffer
	b.Write(kopf)
	for _, f := range felder {
		if !inhaltsfeld(f) {
			b.Write(mitZeilenende(f))
		}
	}
	b.WriteString("MIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=\"" + g + "\"\r\n\r\n")
	b.WriteString("--" + g + "\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\nContent-Disposition: inline\r\n\r\n")
	q := quotedprintable.NewWriter(&b)
	q.Write([]byte(text))
	q.Close()
	b.WriteString("\r\n--" + g + "\r\n")
	for _, f := range felder {
		if inhaltsfeld(f) && !feldname(f, "mime-version") {
			b.Write(mitZeilenende(f))
		}
	}
	b.WriteString("\r\n")
	if _, err := w.Write(b.Bytes()); err != nil {
		return err
	}
	if _, err := io.Copy(w, br); err != nil {
		return err
	}
	_, err = io.WriteString(w, "\r\n--"+g+"--\r\n")
	return err
}

func durchreichen(w io.Writer, kopf, gelesen []byte, rest io.Reader) error {
	if _, err := w.Write(kopf); err != nil {
		return err
	}
	if _, err := w.Write(gelesen); err != nil {
		return err
	}
	_, err := io.Copy(w, rest)
	return err
}

func feldname(f []byte, name string) bool {
	n, _, _ := bytes.Cut(f, []byte(":"))
	return strings.EqualFold(string(n), name)
}

func inhaltsfeld(f []byte) bool {
	n, _, _ := bytes.Cut(f, []byte(":"))
	return strings.HasPrefix(strings.ToLower(string(n)), "content-") || strings.EqualFold(string(n), "mime-version")
}

func mitZeilenende(f []byte) []byte {
	if bytes.HasSuffix(f, []byte("\n")) {
		return f
	}
	return append(f, "\r\n"...)
}

// medientyp liefert den Typ des ersten Content-Type-Felds in Kleinbuchstaben.
func medientyp(felder [][]byte) string {
	for _, f := range felder {
		if feldname(f, "content-type") {
			_, v, _ := bytes.Cut(f, []byte(":"))
			s := strings.NewReplacer("\r", "", "\n", "").Replace(string(v))
			if mt, _, err := mime.ParseMediaType(s); err == nil {
				return mt
			}
			t, _, _ := strings.Cut(s, ";")
			return strings.ToLower(strings.TrimSpace(t))
		}
	}
	return ""
}

func grenze() (string, error) {
	var z [16]byte
	if _, err := rand.Read(z[:]); err != nil {
		return "", err
	}
	return "=_fw-vermerk-" + hex.EncodeToString(z[:]), nil
}

// VermerkZustellung ist das LMTP-Backend zwischen Postfix und Dovecot.
type VermerkZustellung struct {
	// Sicht liefert die aktuelle Aliastabelle (nil: noch nicht geladen).
	Sicht func() *Sicht
	// Dovecot ist Dovecots LMTP-Socket für den Maildienst.
	Dovecot string
	Jetzt   func() time.Time
	Logf    func(string, ...any)
}

// VermerkLauschen öffnet VermerkSock für Postfix' lmtp-Client; erlaubt
// prüft den Aufrufer (SO_PEERCRED).
func VermerkLauschen(ctx context.Context, pfad string, erlaubt func(*net.UnixConn) bool, z *VermerkZustellung) (func() error, error) {
	os.Remove(pfad)
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: pfad, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(pfad, 0o666); err != nil {
		l.Close()
		return nil, err
	}
	srv := z.Server()
	go func() {
		<-ctx.Done()
		srv.Close()
	}()
	return func() error {
		err := srv.Serve(&gepruefterListener{l, erlaubt})
		if errors.Is(err, smtp.ErrServerClosed) {
			return nil
		}
		return err
	}, nil
}

// Server baut den LMTP-Server für Postfix.
func (z *VermerkZustellung) Server() *smtp.Server {
	s := smtp.NewServer(smtp.BackendFunc(func(*smtp.Conn) (smtp.Session, error) {
		return &vermerkSitzung{z: z}, nil
	}))
	s.LMTP = true
	s.Domain = "familienwoelkchen-vermerk"
	s.EnableDSN = true // nur so übergibt Postfix ORCPT
	s.EnableSMTPUTF8 = true
	s.MaxMessageBytes = MaxNachricht + 1<<20
	s.MaxRecipients = 1000
	s.ReadTimeout = 10 * time.Minute
	s.WriteTimeout = 10 * time.Minute
	return s
}

var (
	errVermerkNurSammel = &smtp.SMTPError{Code: 550, EnhancedCode: smtp.EnhancedCode{5, 1, 1}, Message: "Hier wird nur ins Sammelpostfach zugestellt"}
	errVermerkSpaeter   = &smtp.SMTPError{Code: 451, EnhancedCode: smtp.EnhancedCode{4, 3, 0}, Message: "Zustellung vorübergehend nicht möglich"}
)

type vermerkSitzung struct {
	z        *VermerkZustellung
	dovecot  *smtp.Client
	von      string
	vonOpts  smtp.MailOptions
	an       string   // Sammelpostfach, sobald angenommen
	anErr    error    // Antwort von Dovecot auf RCPT
	annahmen []string // angenommene Empfänger, wie geliefert (je einer braucht einen Status)
	adressen []string
}

func (s *vermerkSitzung) Reset() {
	if s.dovecot != nil && s.an != "" {
		if err := s.dovecot.Reset(); err != nil {
			s.schliessen()
		}
	}
	s.von, s.vonOpts, s.an, s.anErr, s.annahmen, s.adressen = "", smtp.MailOptions{}, "", nil, nil, nil
}

func (s *vermerkSitzung) Logout() error {
	s.schliessen()
	return nil
}

func (s *vermerkSitzung) schliessen() {
	if s.dovecot != nil {
		s.dovecot.Close()
		s.dovecot = nil
	}
}

func (s *vermerkSitzung) Mail(von string, opts *smtp.MailOptions) error {
	s.Reset()
	s.von = von
	if opts != nil {
		s.vonOpts = smtp.MailOptions{Body: opts.Body, UTF8: opts.UTF8}
	}
	return nil
}

func (s *vermerkSitzung) verbinden(ctx context.Context) error {
	if s.dovecot != nil {
		return nil
	}
	var d net.Dialer
	c, err := d.DialContext(ctx, "unix", s.z.Dovecot)
	if err != nil {
		return err
	}
	c.SetDeadline(time.Now().Add(15 * time.Minute))
	k := smtp.NewClientLMTP(c)
	if err := k.Hello("familienwoelkchen"); err != nil {
		k.Close()
		return err
	}
	s.dovecot = k
	return nil
}

func (s *vermerkSitzung) Rcpt(an string, opts *smtp.RcptOptions) error {
	v := s.z.Sicht()
	if v == nil {
		return errVermerkSpaeter
	}
	geliefert := an
	an = strings.ToLower(an)
	if an != v.Sammel {
		return errVermerkNurSammel
	}
	if s.an == "" {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := s.verbinden(ctx); err != nil {
			s.z.Logf("Empfangsvermerk: Dovecot nicht erreichbar: %v", err)
			return errVermerkSpaeter
		}
		if ok, _ := s.dovecot.Extension("SMTPUTF8"); s.vonOpts.UTF8 && !ok {
			// Wie bei direkter Zustellung: Dovecot nimmt kein SMTPUTF8 an.
			return &smtp.SMTPError{Code: 553, EnhancedCode: smtp.EnhancedCode{5, 6, 7}, Message: "SMTPUTF8 wird nicht unterstützt"}
		}
		if err := s.dovecot.Mail(s.von, &s.vonOpts); err != nil {
			s.schliessen()
			return weiterreichen(err)
		}
		s.an, s.anErr = an, weiterreichen(s.dovecot.Rcpt(an, nil))
	}
	if s.anErr != nil {
		return s.anErr
	}
	s.annahmen = append(s.annahmen, geliefert)
	if opts != nil && opts.OriginalRecipientType == smtp.DSNAddressTypeRFC822 {
		if a := strings.ToLower(opts.OriginalRecipient); a != v.Sammel && v.Alias(a) == Gefunden(v.Sammel) {
			for _, x := range s.adressen {
				if x == a {
					return nil
				}
			}
			s.adressen = append(s.adressen, a)
		}
	}
	return nil
}

// weiterreichen gibt Antworten von Dovecot (etwa Kontingent) unverändert
// an Postfix; Verbindungsfehler werden vorübergehend.
func weiterreichen(err error) error {
	if err == nil {
		return nil
	}
	var se *smtp.SMTPError
	if errors.As(err, &se) {
		return se
	}
	return errVermerkSpaeter
}

func (s *vermerkSitzung) Data(r io.Reader) error {
	return errors.New("nur LMTP")
}

func (s *vermerkSitzung) LMTPData(r io.Reader, status smtp.StatusCollector) error {
	err := s.zustellen(r)
	io.Copy(io.Discard, r)
	// go-smtp ordnet den Status der Adresse in der gelieferten Schreibweise zu
	// und bricht bei jeder anderen ab.
	for _, an := range s.annahmen {
		status.SetStatus(an, err)
	}
	return err
}

func (s *vermerkSitzung) zustellen(r io.Reader) error {
	w, err := s.dovecot.Data()
	if err != nil {
		s.schliessen()
		return weiterreichen(err)
	}
	if len(s.adressen) > 0 {
		err = VermerkEinpacken(w, r, VermerkText(s.z.Jetzt(), s.adressen))
	} else {
		_, err = io.Copy(w, r)
	}
	if err != nil {
		s.z.Logf("Empfangsvermerk: Weitergabe an Dovecot: %v", err)
		s.schliessen()
		return errVermerkSpaeter
	}
	antworten, err := w.CloseWithLMTPResponse()
	if err != nil {
		var le smtp.LMTPDataError
		if errors.As(err, &le) {
			if se, ok := le[s.an]; ok {
				return se
			}
		}
		s.schliessen()
		return weiterreichen(err)
	}
	if _, ok := antworten[s.an]; !ok {
		return errVermerkSpaeter
	}
	return nil
}
