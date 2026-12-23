package mail

// Warnmails an fast volle Postfächer (SPEC.md 15.2): Jedes Postfach außer
// dem Sammelpostfach bekommt einmal im Monat eine Mail, solange es mehr als
// 50 Prozent seines Kontingents belegt, ab 90 Prozent täglich. Die Mail
// nennt Belegung, Zahl der gespeicherten Mails und das Kontingent und
// erklärt, was bei vollem Postfach passiert. Das Sammelpostfach ist
// ausgenommen; für den Betreiber gibt es das Ereignis MAIL_KONTINGENT.
//
// Zustellung lokal per LMTP. Ist das Postfach schon voll, lehnt Dovecot ab;
// dann erzeugt ein Helfer des Brokers genau diese Systemmail und legt sie am
// Kontingent vorbei im Maildir ab, damit die Warnung gerade dann ankommt.
//
// Gespeichert wird je Postfach nur der Kalendertag der letzten Warnung.

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	// WarnungMonatProzent: ab dieser Belegung monatlich.
	WarnungMonatProzent = 50
	// WarnungTagProzent: ab dieser Belegung täglich.
	WarnungTagProzent = 90
	// warnungAbStunde: frühestens um 8 Uhr (Europe/Berlin), nicht nachts.
	warnungAbStunde = 8
	// einstellungWarnung + ID speichert den Tag der letzten Warnung.
	einstellungWarnung = "postfachwarnung:"
)

// warnungFaellig entscheidet, ob ein Postfach heute eine Warnung bekommt.
// letzte ist der Tag der letzten Warnung (JJJJ-MM-TT) oder leer.
func warnungFaellig(belegt, kontingent int64, letzte string, jetzt time.Time) bool {
	if kontingent <= 0 || belegt*100 <= kontingent*WarnungMonatProzent {
		return false
	}
	b := jetzt.In(berlin)
	if b.Hour() < warnungAbStunde {
		return false
	}
	heute := b.Format("2006-01-02")
	if belegt*100 >= kontingent*WarnungTagProzent {
		return letzte != heute
	}
	return !strings.HasPrefix(letzte, heute[:7])
}

// PostfachWarnungen verschickt fällige Warnmails; as sind die gemessenen
// Postfächer, ps dieselben aus dem Bestand.
func (d *Dienst) PostfachWarnungen(ctx context.Context, ps []Postfach, as []PostfachAnsicht) {
	jetzt := d.S.Now()
	bekannt := map[string]bool{}
	for i, p := range ps {
		bekannt[strconv.FormatInt(p.ID, 10)] = true
		a := as[i]
		if p.Art == "sammel" || p.Gesperrt(jetzt.Unix()) || !a.BelegungBekannt {
			continue
		}
		schluessel := einstellungWarnung + strconv.FormatInt(p.ID, 10)
		if !warnungFaellig(a.Belegt, a.Kontingent, d.S.Einstellung(ctx, schluessel, ""), jetzt) {
			continue
		}
		if err := d.warnmailZustellen(ctx, p, a, jetzt); err != nil {
			d.Logf("Warnmail an Postfach %d nicht zugestellt: %v", p.ID, err)
			continue
		}
		if err := d.S.EinstellungSetzen(ctx, schluessel, Tag(jetzt)); err != nil {
			d.Logf("Warnmail an Postfach %d: Tag nicht gespeichert: %v", p.ID, err)
		}
	}
	// Einträge entfernter Postfächer löschen (IDs werden nie wiederverwendet).
	if err := d.S.WarnungenBereinigen(ctx, bekannt); err != nil {
		d.Logf("Warnmail-Einträge nicht bereinigt: %v", err)
	}
}

// WarnungenBereinigen löscht die Warnungstage nicht mehr vorhandener Postfächer.
func (s *Store) WarnungenBereinigen(ctx context.Context, bekannt map[string]bool) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT key FROM setting WHERE key LIKE ?`, einstellungWarnung+"%")
	if err != nil {
		return err
	}
	var weg []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			rows.Close()
			return err
		}
		if !bekannt[strings.TrimPrefix(k, einstellungWarnung)] {
			weg = append(weg, k)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, k := range weg {
		if _, err := s.DB.ExecContext(ctx, `DELETE FROM setting WHERE key = ?`, k); err != nil {
			return err
		}
	}
	return nil
}

func (d *Dienst) warnmailZustellen(ctx context.Context, p Postfach, a PostfachAnsicht, jetzt time.Time) error {
	betreff, text := Warnmail(a.Anzeige, a.Belegt, a.Mails, a.Kontingent)
	n, err := NachrichtAn(d.K.Domain, p.Login, betreff, text, jetzt)
	if err != nil {
		return err
	}
	host := Hostname(d.K.Domain)
	socket := d.LMTP
	if socket == "" {
		socket = LMTPSocket
	}
	err = LMTPZustellen(ctx, socket, BenachrichtigungLokalteil+"@"+host, p.Login, n)
	if err == nil || !kontingentAbgelehnt(err) {
		return err
	}
	// Postfach voll: am Kontingent vorbei ablegen (nur diese Systemmail).
	if d.Broker == nil {
		return err
	}
	return d.Broker(ctx, "mail.warnung.ablegen", map[string]any{"id": p.ID, "login": p.Login, "kontingent": a.Kontingent}, nil)
}

// kontingentAbgelehnt erkennt Dovecots Ablehnung wegen vollem Kontingent.
func kontingentAbgelehnt(err error) bool {
	s := err.Error()
	return strings.Contains(s, "4.2.2") || strings.Contains(s, "5.2.2") || strings.Contains(s, "Postfach ist voll")
}

// Warnmail liefert Betreff und Text der Warnung (nur feste Texte und Zahlen).
func Warnmail(adresse string, belegt, mails, kontingent int64) (betreff, text string) {
	pz := belegt * 100 / kontingent
	if pz >= WarnungTagProzent {
		betreff = fmt.Sprintf("Dein Postfach ist fast voll (%d Prozent belegt)", pz)
	} else {
		betreff = fmt.Sprintf("Dein Postfach ist zu %d Prozent belegt", pz)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Hallo,\n\ndein Postfach %s ist zu %d Prozent belegt.\n\n", adresse, pz)
	fmt.Fprintf(&b, "Belegt: %s von %s\n", Groesse(belegt), Groesse(kontingent))
	fmt.Fprintf(&b, "Gespeicherte Mails: %s\n", Zahl(mails))
	fmt.Fprintf(&b, "Obergrenze dieses Postfachs: %s\n\n", Groesse(kontingent))
	b.WriteString(`Was passiert, wenn das Postfach voll ist?
Sobald die Obergrenze erreicht ist, nimmt der Server keine neuen Mails mehr für dieses Postfach an. Wer dir schreibt, bekommt zunächst eine vorübergehende Ablehnung; sein Mailserver versucht es einige Tage lang erneut und schickt danach eine Fehlermeldung an ihn zurück. Dein Mailprogramm kann dann auch keine gesendeten Mails und Entwürfe mehr auf dem Server ablegen. Alles, was schon da ist, bleibt erhalten und lässt sich weiter lesen, verschieben und löschen. Der Server löscht nie von selbst Mails, um Platz zu schaffen.

So schaffst du Platz:
- alte Mails löschen, besonders solche mit großen Anhängen,
- danach den Papierkorb leeren (erst dann wird der Platz frei),
- oder die Person, die den Server betreut, um mehr Speicherplatz bitten.

Diese Nachricht kommt einmal im Monat, solange das Postfach mehr als die Hälfte belegt, und täglich, sobald es zu 90 Prozent oder mehr belegt ist.

Diese Mail hat dein Mailserver (FamilienWölkchen) automatisch erstellt; Antworten darauf liest niemand.
`)
	return betreff, b.String()
}

// Groesse schreibt Bytes in MB oder GB (Dezimaleinheiten wie das Kontingent).
func Groesse(n int64) string {
	switch {
	case n >= 1_000_000_000 && n%1_000_000_000 == 0:
		return Zahl(n/1_000_000_000) + " GB"
	case n >= 10_000_000:
		return Zahl((n+500_000)/1_000_000) + " MB"
	default:
		return strings.Replace(strconv.FormatFloat(float64(n)/1e6, 'f', 1, 64), ".", ",", 1) + " MB"
	}
}

// Zahl schreibt eine ganze Zahl mit Tausenderpunkten.
func Zahl(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// WarnmailAblegen legt die Warnung am Kontingent vorbei im Postfach id ab (als
// fw-vmail, über den Broker). Belegung und Mailzahl misst sie selbst; unter
// WarnungMonatProzent gibt es keine Mail.
func WarnmailAblegen(dir, haupt string, id int64, login string, kontingent int64, jetzt time.Time) error {
	l, dom, err := TeileAdresse(login)
	if err != nil {
		return err
	}
	pf := filepath.Join(dir, strconv.FormatInt(id, 10))
	b, err := MessePostfach(pf)
	if err != nil {
		return err
	}
	if kontingent <= 0 || b.Bytes*100/kontingent < WarnungMonatProzent {
		return errors.New("Postfach ist nicht voll genug für eine Warnung")
	}
	betreff, text := Warnmail(l+"@"+DomainAnzeige(dom), b.Bytes, b.Mails, kontingent)
	n, err := NachrichtAn(haupt, login, betreff, text, jetzt)
	if err != nil {
		return err
	}
	return MaildirAblegen(filepath.Join(pf, "Maildir"), n)
}
