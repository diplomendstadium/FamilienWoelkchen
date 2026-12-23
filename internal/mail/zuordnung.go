package mail

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
	_ "time/tzdata" // Europe/Berlin auch ohne Zeitzonendaten des Systems
)

// Zuordnung, Versandzähler und Summenzähler (SPEC.md 15.3, 15.4, 15.6).

// ZuordnungDauer: 90 mal 24 Stunden ab Zustellung (UTC).
const ZuordnungDauer = 90 * 24 * time.Hour

// MaxNeueAliaseJeTag: neue Aliase je Domain und Kalendertag über Catchall und
// Versand zusammen (SPEC.md 15.4).
const MaxNeueAliaseJeTag = 20

var berlin = func() *time.Location {
	l, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		panic(err)
	}
	return l
}()

// Tag ist der Kalendertag in Europe/Berlin (Versandgrenze, neue Aliase).
func Tag(t time.Time) string { return t.In(berlin).Format("2006-01-02") }

func tagesbeginn(t time.Time) int64 {
	b := t.In(berlin)
	return time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, berlin).Unix()
}

const einstellungZuordnungSchluessel = "zuordnung_schluessel"

// zuordnungSchluessel liefert den geheimen Schlüssel der Prüfwerte und legt
// ihn beim ersten Bedarf an.
func (s *Store) zuordnungSchluessel(ctx context.Context) ([]byte, error) {
	if k, err := hex.DecodeString(s.Einstellung(ctx, einstellungZuordnungSchluessel, "")); err == nil && len(k) == 32 {
		return k, nil
	}
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		return nil, err
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO setting (key, value) VALUES (?, ?)`, einstellungZuordnungSchluessel, hex.EncodeToString(k)); err != nil {
		return nil, err
	}
	k, err := hex.DecodeString(s.Einstellung(ctx, einstellungZuordnungSchluessel, ""))
	return k, err
}

// normMessageID bringt eine Message-ID in eine vergleichbare Form: die
// erste <…>-Angabe ohne Leerraum.
func normMessageID(v string) string {
	v = strings.TrimSpace(v)
	if i := strings.IndexByte(v, '<'); i >= 0 {
		if j := strings.IndexByte(v[i:], '>'); j > 0 {
			v = v[i : i+j+1]
		}
	}
	return strings.Join(strings.Fields(v), "")
}

// letzteReferenz liefert die letzte Message-ID aus References.
func letzteReferenz(v string) string {
	f := strings.Fields(strings.ReplaceAll(v, "><", "> <"))
	if len(f) == 0 {
		return ""
	}
	return normMessageID(f[len(f)-1])
}

func (s *Store) pruefwert(ctx context.Context, msgid string) ([]byte, error) {
	k, err := s.zuordnungSchluessel(ctx)
	if err != nil {
		return nil, err
	}
	m := hmac.New(sha256.New, k)
	m.Write([]byte(normMessageID(msgid)))
	return m.Sum(nil), nil
}

// ZuordnungMerken hält fest, dass die Mail mit dieser Message-ID über diese
// Aliase ins Sammelpostfach ging.
func (s *Store) ZuordnungMerken(ctx context.Context, msgid string, aliase []string) error {
	if normMessageID(msgid) == "" || len(aliase) == 0 {
		return nil
	}
	pw, err := s.pruefwert(ctx, msgid)
	if err != nil {
		return err
	}
	ablauf := s.Now().UTC().Add(ZuordnungDauer).Unix()
	for _, a := range aliase {
		// Eine erneute Zustellung verlängert nicht (SPEC.md 15.3: ab Zustellung).
		if _, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO zuordnung (pruefwert, alias, ablauf) VALUES (?, ?, ?)`, pw, a, ablauf); err != nil {
			return err
		}
	}
	return nil
}

// ZuordnungFinden liefert den Alias zu einer Message-ID, wenn genau einer
// gültig zugeordnet ist.
func (s *Store) ZuordnungFinden(ctx context.Context, msgid string) (string, bool) {
	if normMessageID(msgid) == "" {
		return "", false
	}
	pw, err := s.pruefwert(ctx, msgid)
	if err != nil {
		return "", false
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT alias FROM zuordnung WHERE pruefwert = ? AND ablauf > ? LIMIT 2`, pw, s.Now().Unix())
	if err != nil {
		return "", false
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a string
		if rows.Scan(&a) == nil {
			out = append(out, a)
		}
	}
	if len(out) != 1 {
		return "", false
	}
	return out[0], true
}

// Bereinigen entfernt abgelaufene Zuordnungen und alte Versandzähler
// (stündlich).
func (s *Store) Bereinigen(ctx context.Context) error {
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM zuordnung WHERE ablauf <= ?`, s.Now().Unix()); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM versand WHERE tag < ?`, Tag(s.Now().Add(-48*time.Hour)))
	return err
}

// VersandHeute liefert die heute angenommenen Nachrichten eines Postfachs:
// mit mindestens einem Empfänger außerhalb des Servers (extern) und nur an
// Adressen dieses Servers (intern).
func (s *Store) VersandHeute(ctx context.Context, id int64) (extern, intern int64) {
	s.DB.QueryRowContext(ctx, `SELECT n, intern FROM versand WHERE mailbox_id = ? AND tag = ?`, id, Tag(s.Now())).Scan(&extern, &intern)
	return extern, intern
}

// VersandZaehlen zählt eine angenommene Nachricht genau einmal, unabhängig
// von der Empfängerzahl: intern nur, wenn alle Empfänger Adressen dieses
// Servers sind, sonst extern (SPEC.md 15.3).
func (s *Store) VersandZaehlen(ctx context.Context, id int64, intern bool) error {
	spalte := "n"
	if intern {
		spalte = "intern"
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO versand (mailbox_id, tag, n, intern) VALUES (?, ?, ?, ?)
		ON CONFLICT (mailbox_id, tag) DO UPDATE SET `+spalte+` = `+spalte+` + 1`, id, Tag(s.Now()), b2i(!intern), b2i(intern))
	return err
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// NeueAliaseHeute zählt die heute über Catchall und Versand entstandenen
// Aliase einer Domain.
func (s *Store) NeueAliaseHeute(ctx context.Context, domainID int64) int {
	var n int
	s.DB.QueryRowContext(ctx, `SELECT count(*) FROM alias WHERE domain_id = ? AND origin IN ('catchall', 'versand') AND created_at >= ?`,
		domainID, tagesbeginn(s.Now())).Scan(&n)
	return n
}

// AliasAutomatisch legt einen Alias aus Catchall oder Versand an, wenn die
// Grenzen es erlauben; ein bereits vorhandener Alias ist kein Fehler.
func (s *Store) AliasAutomatisch(ctx context.Context, domain, lokal, herkunft string) error {
	s.aliasMu.Lock()
	defer s.aliasMu.Unlock()
	d, err := s.DomainName(ctx, domain)
	if err != nil {
		return err
	}
	if _, err := s.AliasAdresse(ctx, lokal, domain); err == nil {
		return nil
	}
	if s.AliasGrenzeErreicht(ctx, d.ID) {
		return ErrAliasTagesgrenze
	}
	_, err = s.AliasAnlegen(ctx, d.ID, lokal, herkunft)
	switch err {
	case ErrAliasVorhanden:
		return nil
	case ErrAliasGrenze:
		return ErrAliasTagesgrenze
	}
	return err
}

// AliasGrenzeErreicht meldet, ob für die Domain kein neuer Alias mehr
// entstehen darf: 20 neue heute oder 1.000 insgesamt (SPEC.md 15.4).
func (s *Store) AliasGrenzeErreicht(ctx context.Context, domainID int64) bool {
	if s.NeueAliaseHeute(ctx, domainID) >= MaxNeueAliaseJeTag {
		return true
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM alias WHERE domain_id = ?`, domainID).Scan(&n); err != nil {
		return true
	}
	return n >= MaxAliaseJeDomain
}

// ErrAliasTagesgrenze: 20 neue Aliase je Domain und Tag erreicht.
var ErrAliasTagesgrenze = fachFehler{"Für diese Domain entstehen gerade keine neuen Aliase (20 je Tag, 1.000 insgesamt)."}

// Zaehlen erhöht einen Summenzähler (SPEC.md 15.6: dauerhaft nur Summen).
func (s *Store) Zaehlen(ctx context.Context, name string) {
	s.DB.ExecContext(ctx, `INSERT INTO zaehler (name, n) VALUES (?, 1) ON CONFLICT (name) DO UPDATE SET n = n + 1`, name)
}

// Zaehler liefert alle Summenzähler.
func (s *Store) Zaehler(ctx context.Context) map[string]int64 {
	out := map[string]int64{}
	rows, err := s.DB.QueryContext(ctx, `SELECT name, n FROM zaehler`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var n int64
		if rows.Scan(&k, &n) == nil {
			out[k] = n
		}
	}
	return out
}

// ZustellungenBuchen addiert Zustellungen aus der Protokollauswertung zu den
// Summen bekannter Aliase und zu den Monatssummen je Domain und Server
// (SPEC.md 15.4). Unbekannte Adressen (fremde Absender, interne Adressen,
// Prüfadresse) werden ohne Spur verworfen.
func (s *Store) ZustellungenBuchen(ctx context.Context, ein, aus map[string]int64) (int, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	jetzt := s.jetzt()
	monat := s.Now().In(berlin).Format("2006-01")
	if err := verlaufAufraeumen(ctx, tx, s.Now()); err != nil {
		return 0, err
	}
	n := 0
	for _, x := range []struct {
		m        map[string]int64
		richtung string
		q        string
	}{
		{ein, "ein", `UPDATE alias SET received_count = received_count + ?, last_incoming = ? WHERE localpart = ? AND domain_id = (SELECT id FROM domain WHERE name = ?)`},
		{aus, "aus", `UPDATE alias SET sent_count = sent_count + ?, last_outgoing = ? WHERE localpart = ? AND domain_id = (SELECT id FROM domain WHERE name = ?)`},
	} {
		for a, k := range x.m {
			l, d, ok := strings.Cut(strings.ToLower(a), "@")
			if !ok || k <= 0 || k > 1_000_000 {
				continue
			}
			res, err := tx.ExecContext(ctx, x.q, k, jetzt, l, d)
			if err != nil {
				return 0, err
			}
			if r, _ := res.RowsAffected(); r > 0 {
				if err := verlaufBuchen(ctx, tx, monat, x.richtung, d, k); err != nil {
					return 0, err
				}
				n++
			}
		}
	}
	return n, tx.Commit()
}
