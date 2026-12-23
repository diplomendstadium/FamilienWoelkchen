package mail

import (
	"bytes"
	"context"
	"crypto"
	"fmt"
	"log"
	"net"
	"net/mail"
	"net/textproto"
	"strings"
	"time"

	"blitiri.com.ar/go/spf"
	"github.com/emersion/go-milter"
	"github.com/emersion/go-msgauth/dkim"
)

// Milter für Submission (SPEC.md 15.3): Absenderregeln, Absenderkorrektur
// für das Sammelpostfach, Entfernen von Sender- und fremden DKIM-Kopfzeilen,
// DKIM-Signatur nach der Korrektur, Versandgrenzen nach außen und innerhalb
// des Servers und Sperre nach außen bis
// zum Port-25-Nachweis. Die Regel ist fest; es gibt keine allgemeine
// Umschreibung.

// MilterUmgebung ist der gemeinsame Zustand beider Milter.
type MilterUmgebung struct {
	S     *Store
	Sicht func() *Sicht
	// Neu meldet angelegte Aliase (Sicht neu laden).
	Neu func()
	// Prüfungen beim Empfang (für Tests ersetzbar).
	DNS DNSAbfrage
	TXT func(ctx context.Context, name string) ([]string, error)
	SPF func(ctx context.Context, ip net.IP, helo, sender string) spf.Result
	// Host ist mail.HAUPTDOMAIN (authserv-id der Authentication-Results).
	Host string
	// EigeneIPs zählen nicht als fremde Gegenstelle; Eingang meldet den
	// eingehenden Port-25-Nachweis.
	EigeneIPs []string
	Eingang   func()
	// Melden gibt einen Ereigniscode an den Broker (gedrosselt).
	Melden func(code string)
	// Voll meldet das erschöpfte Warteschlangenbudget.
	Voll func() bool
	// PlatteEng meldet Plattenstufe D3 oder schlechter (SPEC.md 19.2): neue
	// Mails vor der endgültigen Annahme vorübergehend zurückweisen.
	PlatteEng func() bool
	Logf      func(format string, args ...any)
}

func (u *MilterUmgebung) logf(f string, a ...any) {
	if u.Logf != nil {
		u.Logf(f, a...)
	} else {
		log.Printf(f, a...)
	}
}

func (u *MilterUmgebung) melden(code string) {
	if u.Melden != nil {
		u.Melden(code)
	}
}

func antwort(code int, text string) milter.Response {
	return milter.NewResponseStr(byte(milter.ActReplyCode), fmt.Sprintf("%d %s", code, text))
}

// Antworten des Versand-Milters (ASCII, SMTP-Antworttext).
var (
	ausOhneAnmeldung = antwort(530, "5.7.0 Anmeldung erforderlich")
	ausAbsender      = antwort(553, "5.7.1 Dieser Absender ist fuer dieses Postfach nicht erlaubt")
	// Das Sammelpostfach mit seiner Anmeldeadresse oder einem Alias mit
	// eigenem Postfach als Absender: Hinweis, was im Mailprogramm zu ändern ist.
	ausSammelIntern    = antwort(553, "5.7.1 Das Sammelpostfach sendet nicht als seine Anmeldeadresse; im Mailprogramm als E-Mail-Adresse den Standardabsender eintragen (Mailoberflaeche, Seite des Sammelpostfachs)")
	ausEigenesPostfach = antwort(553, "5.7.1 Diese Adresse hat ein eigenes Postfach; bitte von dort senden")
	ausFromPasstNicht  = antwort(550, "5.7.1 Absender (MAIL FROM) und From muessen dieselbe einzelne Adresse sein")
	ausGrenze          = antwort(451, "4.7.1 Versandgrenze fuer heute erreicht; morgen erneut versuchen")
	ausGrenzeAussen    = antwort(451, "4.7.1 Versandgrenze nach aussen fuer heute erreicht; an Adressen dieses Servers geht es weiter, sonst morgen erneut versuchen")
	ausGrenzeIntern    = antwort(451, "4.7.1 Versandgrenze innerhalb des Servers fuer heute erreicht; morgen erneut versuchen")
	ausAliasGrenze     = antwort(451, "4.7.1 Heute entstehen fuer diese Domain keine neuen Aliase mehr; morgen erneut versuchen")
	ausPort25          = antwort(451, "4.7.1 Versand nach aussen erst nach dem Port-25-Nachweis")
	ausVoruebergehend  = antwort(451, "4.3.0 Voruebergehender Fehler; spaeter erneut versuchen")
	ausZuGross         = antwort(552, "5.3.4 Nachricht zu gross")
	warteschlangeVoll  = antwort(452, "4.3.1 Mailwarteschlange voll; spaeter erneut versuchen")
	platteEng          = antwort(452, "4.3.1 Speicherplatz des Servers knapp; spaeter erneut versuchen")
	ausPruefung        = antwort(451, "4.7.1 Mailbestand nach Wiederherstellung noch nicht freigegeben")
)

// signierteKoepfe sind die Kopfzeilen, die die DKIM-Signatur abdeckt, wenn
// sie vorhanden sind (From immer).
var signierteKoepfe = []string{"From", "To", "Cc", "Subject", "Date", "Message-ID", "Reply-To", "In-Reply-To", "References",
	"MIME-Version", "Content-Type", "Content-Transfer-Encoding", "Content-Language"}

type kopf struct{ name, wert string }

// MilterAus ist eine Sitzung des Versand-Milters.
type MilterAus struct {
	u *MilterUmgebung
	v *Sicht

	login    string
	postf    PostfachSicht
	absender string // normalisierte Adresse aus MAIL FROM
	neuAlias bool   // Alias entsteht beim Versand
	extern   bool   // mindestens ein angenommener Empfänger außerhalb des Servers
	koepfe   []kopf
	ziel     string // Absender nach der Korrektur
	neuFrom  string // neuer Wert der From-Kopfzeile bei Korrektur
	signer   *dkim.Signer
	fluss    *crlfFluss
	groesse  int
	fehler   milter.Response
}

// NeuerMilterAus erzeugt eine Sitzung.
func (u *MilterUmgebung) NeuerMilterAus() milter.Milter { return &MilterAus{u: u} }

func (m *MilterAus) zuruecksetzen() {
	*m = MilterAus{u: m.u, v: m.v, login: m.login, postf: m.postf}
}

func (m *MilterAus) Connect(string, string, uint16, net.IP, *milter.Modifier) (milter.Response, error) {
	return milter.RespContinue, nil
}

func (m *MilterAus) Helo(string, *milter.Modifier) (milter.Response, error) {
	return milter.RespContinue, nil
}

func makro(mod *milter.Modifier, name string) string {
	if v, ok := mod.Macros["{"+name+"}"]; ok {
		return v
	}
	return mod.Macros[name]
}

// reineAdresse entfernt <> und prüft die Form.
func reineAdresse(s string) (string, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(strings.TrimPrefix(s, "<"), ">")
	l, d, err := TeileAdresse(s)
	if err != nil {
		return "", false
	}
	return l + "@" + d, true
}

// zulaessig prüft, ob das Postfach als adresse senden darf (SPEC.md 15.3).
// neu: Der Alias entsteht beim Versand.
func (v *Sicht) zulaessig(p PostfachSicht, adresse string) (ok, neu bool) {
	if p.Art != "sammel" {
		return adresse == p.Alias, false
	}
	l, d, _ := strings.Cut(adresse, "@")
	ds, aktiv := v.Domains[d]
	if !aktiv || !ds.DNSOK || d == v.Intern {
		return false, false
	}
	if Reserviert[l] {
		return true, false
	}
	a, vorhanden := v.Aliase[adresse]
	if !vorhanden {
		return true, true
	}
	// Abgelaufene Testadressen gelten wie gesperrte Aliase (SPEC.md 15.7).
	return !a.Gesperrt && !a.Postfach && !v.abgelaufen(a.Sperre), false
}

// ablehnung wählt die Antwort für einen unzulässigen Absender: Beim
// Sammelpostfach erklärt sie die beiden häufigen Fälle aus dem Mailprogramm.
func (v *Sicht) ablehnung(p PostfachSicht, adresse string) milter.Response {
	if p.Art != "sammel" {
		return ausAbsender
	}
	if _, d, _ := strings.Cut(adresse, "@"); d == v.Intern {
		return ausSammelIntern
	}
	if a, ok := v.Aliase[adresse]; ok && a.Postfach {
		return ausEigenesPostfach
	}
	return ausAbsender
}

func (m *MilterAus) MailFrom(from string, mod *milter.Modifier) (milter.Response, error) {
	m.zuruecksetzen()
	m.v = m.u.Sicht()
	if m.v == nil {
		return ausVoruebergehend, nil
	}
	if a := m.u.annahmeGesperrt(); a != nil {
		return a, nil
	}
	m.login = strings.ToLower(makro(mod, "auth_authen"))
	p, ok := m.v.Postfaecher[m.login]
	if m.login == "" || !ok || m.v.abgelaufen(p.Sperre) {
		return ausOhneAnmeldung, nil
	}
	m.postf = p
	if m.v.Pruefung {
		return ausPruefung, nil
	}
	a, ok := reineAdresse(from)
	if !ok {
		return ausAbsender, nil
	}
	erlaubt, neu := m.v.zulaessig(p, a)
	if !erlaubt {
		return m.v.ablehnung(p, a), nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if neu {
		_, d, _ := strings.Cut(a, "@")
		if ds, err := m.u.S.DomainName(ctx, d); err != nil || m.u.S.AliasGrenzeErreicht(ctx, ds.ID) {
			m.u.melden("MAIL_ALIASGRENZE")
			return ausAliasGrenze, nil
		}
	}
	// Beide Grenzen erreicht: schon hier ablehnen. Sonst entscheiden die
	// Empfänger, welche Grenze gilt (RcptTo, Body).
	if ext, int := m.u.S.VersandHeute(ctx, p.ID); ext >= p.Grenze && int >= InternFaktor*p.Grenze {
		m.u.melden("MAIL_VERSANDGRENZE")
		return ausGrenze, nil
	}
	m.absender, m.ziel, m.neuAlias = a, a, neu
	return milter.RespContinue, nil
}

func (m *MilterAus) RcptTo(rcpt string, _ *milter.Modifier) (milter.Response, error) {
	a, ok := reineAdresse(rcpt)
	if !ok {
		return milter.RespContinue, nil // Postfix entscheidet über die Form
	}
	_, d, _ := strings.Cut(a, "@")
	_, eigen := m.v.Domains[d]
	if eigen || d == m.v.Intern {
		return milter.RespContinue, nil
	}
	if !m.v.Port25 {
		return ausPort25, nil
	}
	// Empfänger außerhalb des Servers: Grenze nach außen (SPEC.md 15.3).
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if ext, _ := m.u.S.VersandHeute(ctx, m.postf.ID); ext >= m.postf.Grenze {
		m.u.melden("MAIL_VERSANDGRENZE")
		return ausGrenzeAussen, nil
	}
	m.extern = true
	return milter.RespContinue, nil
}

func (m *MilterAus) Header(name, wert string, _ *milter.Modifier) (milter.Response, error) {
	m.koepfe = append(m.koepfe, kopf{name, wert})
	m.groesse += len(name) + len(wert)
	if m.groesse > 1<<20 {
		return ausZuGross, nil
	}
	return milter.RespContinue, nil
}

// fromAdresse liest die einzige Adresse aus From.
func fromAdresse(koepfe []kopf) (*mail.Address, int, bool) {
	var from []string
	for _, k := range koepfe {
		if strings.EqualFold(k.name, "From") {
			from = append(from, k.wert)
		}
	}
	if len(from) != 1 {
		return nil, len(from), false
	}
	l, err := mail.ParseAddressList(strings.ReplaceAll(from[0], "\n", ""))
	if err != nil || len(l) != 1 {
		return nil, 1, false
	}
	return l[0], 1, true
}

func kopfWert(koepfe []kopf, name string) string {
	for _, k := range koepfe {
		if strings.EqualFold(k.name, name) {
			return k.wert
		}
	}
	return ""
}

// endKoepfe sind die Kopfzeilen, wie Postfix sie nach den Änderungen
// weitergibt: From ersetzt, Sender und DKIM-Signature entfernt.
func (m *MilterAus) endKoepfe(neuerFrom string) []kopf {
	var out []kopf
	for _, k := range m.koepfe {
		switch {
		case strings.EqualFold(k.name, "Sender"), strings.EqualFold(k.name, "DKIM-Signature"):
			continue
		case strings.EqualFold(k.name, "From") && neuerFrom != "":
			out = append(out, kopf{k.name, neuerFrom})
		default:
			out = append(out, k)
		}
	}
	return out
}

func (m *MilterAus) Headers(_ textproto.MIMEHeader, _ *milter.Modifier) (milter.Response, error) {
	f, n, ok := fromAdresse(m.koepfe)
	if !ok || n != 1 {
		m.fehler = ausFromPasstNicht
		return ausFromPasstNicht, nil
	}
	fa, ok := reineAdresse(f.Address)
	if !ok || fa != m.absender {
		m.fehler = ausFromPasstNicht
		return ausFromPasstNicht, nil
	}
	// Absenderkorrektur: nur beim Standardabsender des Sammelpostfachs und
	// nur bei eindeutiger, gültiger Zuordnung der Antwort.
	neuerFrom := ""
	if m.postf.Art == "sammel" && m.postf.Standard != "" && m.absender == m.postf.Standard {
		ref := normMessageID(kopfWert(m.koepfe, "In-Reply-To"))
		if ref == "" {
			ref = letzteReferenz(kopfWert(m.koepfe, "References"))
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		alias, gefunden := m.u.S.ZuordnungFinden(ctx, ref)
		cancel()
		if gefunden && alias != m.absender {
			if erlaubt, neu := m.v.zulaessig(m.postf, alias); erlaubt && !neu {
				m.ziel = alias
				neuerFrom = (&mail.Address{Name: f.Name, Address: alias}).String()
			}
		}
	}
	_, d, _ := strings.Cut(m.ziel, "@")
	k, ok := m.v.DKIM[d]
	if !ok {
		m.fehler = ausVoruebergehend
		return ausVoruebergehend, nil
	}
	end := m.endKoepfe(neuerFrom)
	var schluessel []string
	gesehen := map[string]bool{}
	for _, name := range signierteKoepfe {
		for _, x := range end {
			if strings.EqualFold(x.name, name) && !gesehen[name] {
				schluessel = append(schluessel, name)
				gesehen[name] = true
			}
		}
	}
	s, err := dkim.NewSigner(&dkim.SignOptions{Domain: d, Selector: k.Selektor, Signer: k.Signer, Hash: crypto.SHA256,
		HeaderCanonicalization: dkim.CanonicalizationRelaxed, BodyCanonicalization: dkim.CanonicalizationRelaxed, HeaderKeys: schluessel})
	if err != nil {
		m.fehler = ausVoruebergehend
		return ausVoruebergehend, nil
	}
	var b bytes.Buffer
	for _, x := range end {
		b.WriteString(x.name + ": " + crlf(x.wert) + "\r\n")
	}
	b.WriteString("\r\n")
	s.Write(b.Bytes())
	m.signer, m.neuFrom = s, neuerFrom
	return milter.RespContinue, nil
}

// crlf wandelt Zeilenenden in CRLF (Folgezeilen aus Postfix kommen mit LF).
func crlf(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
}

// crlfFluss wandelt einzelne LF eines Datenstroms in CRLF.
type crlfFluss struct {
	w    interface{ Write([]byte) (int, error) }
	vorr bool // letztes Zeichen war CR
}

func (c *crlfFluss) Write(b []byte) (int, error) {
	var out []byte
	for _, x := range b {
		if x == '\n' && !c.vorr {
			out = append(out, '\r')
		}
		out = append(out, x)
		c.vorr = x == '\r'
	}
	_, err := c.w.Write(out)
	return len(b), err
}

func (m *MilterAus) BodyChunk(chunk []byte, _ *milter.Modifier) (milter.Response, error) {
	if m.signer == nil {
		return ausVoruebergehend, nil
	}
	m.groesse += len(chunk)
	if m.groesse > MaxNachricht+(1<<20) {
		return ausZuGross, nil
	}
	if m.fluss == nil {
		m.fluss = &crlfFluss{w: m.signer}
	}
	m.fluss.Write(chunk)
	return milter.RespContinue, nil
}

func (m *MilterAus) Body(mod *milter.Modifier) (milter.Response, error) {
	if m.fehler != nil {
		return m.fehler, nil
	}
	if m.signer == nil {
		return ausVoruebergehend, nil
	}
	if err := m.signer.Close(); err != nil {
		m.u.logf("DKIM-Signatur gescheitert: %v", err)
		return ausVoruebergehend, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// Nachricht nur an Adressen dieses Servers: Grenze innerhalb des Servers,
	// immer InternFaktor-mal die Versandgrenze (SPEC.md 15.3).
	if _, int := m.u.S.VersandHeute(ctx, m.postf.ID); !m.extern && int >= InternFaktor*m.postf.Grenze {
		m.u.melden("MAIL_VERSANDGRENZE")
		return ausGrenzeIntern, nil
	}
	if m.neuAlias {
		l, d, _ := strings.Cut(m.absender, "@")
		if err := m.u.S.AliasAutomatisch(ctx, d, l, "versand"); err != nil {
			if err == ErrAliasTagesgrenze {
				m.u.melden("MAIL_ALIASGRENZE")
				return ausAliasGrenze, nil
			}
			return ausVoruebergehend, nil
		}
		if m.u.Neu != nil {
			m.u.Neu()
		}
	}
	// Änderungen in der Reihenfolge, die endKoepfe nachbildet.
	if m.ziel != m.absender {
		if err := mod.ChangeFrom("<" + m.ziel + ">"); err != nil {
			return nil, err
		}
		if m.neuFrom != "" {
			if err := mod.ChangeHeader(1, "From", m.neuFrom); err != nil {
				return nil, err
			}
		}
	}
	for _, name := range []string{"Sender", "DKIM-Signature"} {
		n := 0
		for _, k := range m.koepfe {
			if strings.EqualFold(k.name, name) {
				n++
			}
		}
		for i := n; i >= 1; i-- {
			if err := mod.ChangeHeader(i, name, ""); err != nil {
				return nil, err
			}
		}
	}
	sig := strings.TrimSuffix(m.signer.Signature(), "\r\n")
	name, wert, _ := strings.Cut(sig, ":")
	if err := mod.InsertHeader(0, name, strings.TrimPrefix(wert, " ")); err != nil {
		return nil, err
	}
	if err := m.u.S.VersandZaehlen(ctx, m.postf.ID, !m.extern); err != nil {
		m.u.logf("Versandzähler: %v", err)
	}
	return milter.RespAccept, nil
}

func (m *MilterAus) Abort(*milter.Modifier) error {
	m.zuruecksetzen()
	return nil
}

// annahmeGesperrt liefert die vorübergehende Ablehnung bei voller
// Warteschlange oder knapper Platte (nil: Annahme offen).
func (u *MilterUmgebung) annahmeGesperrt() milter.Response {
	switch {
	case u.PlatteEng != nil && u.PlatteEng():
		return platteEng
	case u.Voll != nil && u.Voll():
		return warteschlangeVoll
	}
	return nil
}
