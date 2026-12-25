package gps

// Speicher des Ortungsdienstes (SPEC.md 8.1, 10.8): Geräte, Standorte der
// letzten 24 Stunden und Freigabelinks in einer SQLite-Datenbank des Kontos
// fw-ortung. secure_delete überschreibt gelöschte Standorte.

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sqlitex"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/testadressen"
)

var migrationen = []string{
	`CREATE TABLE schema_version (version INTEGER NOT NULL);
	CREATE TABLE geraet (
		id TEXT PRIMARY KEY CHECK (length(id) = 16),
		login TEXT NOT NULL UNIQUE CHECK (length(login) BETWEEN 1 AND 40),
		name TEXT NOT NULL UNIQUE,
		pruefwert BLOB NOT NULL CHECK (length(pruefwert) = 32),
		angelegt INTEGER NOT NULL,
		gesperrt INTEGER NOT NULL DEFAULT 0 CHECK (gesperrt IN (0, 1))
	) WITHOUT ROWID;
	CREATE TABLE punkt (
		geraet TEXT NOT NULL REFERENCES geraet(id) ON DELETE CASCADE,
		zeit INTEGER NOT NULL,
		lat REAL NOT NULL CHECK (lat BETWEEN -90 AND 90),
		lon REAL NOT NULL CHECK (lon BETWEEN -180 AND 180),
		genau INTEGER,
		akku INTEGER,
		PRIMARY KEY (geraet, zeit)
	) WITHOUT ROWID;
	CREATE INDEX punkt_nach_zeit ON punkt (zeit);
	CREATE TABLE freigabe (
		token TEXT PRIMARY KEY CHECK (length(token) = 22),
		geraet TEXT NOT NULL REFERENCES geraet(id) ON DELETE CASCADE,
		beginn INTEGER NOT NULL,
		ende INTEGER NOT NULL
	) WITHOUT ROWID;`,
}

// Punkt ist ein Standort. Genau (Meter) und Akku (Prozent) sind -1, wenn die
// App sie nicht nennt. InKarte: Die Karte des Servers zeigt den Ort.
type Punkt struct {
	Zeit    int64   `json:"zeit"`
	Lat     float64 `json:"lat"`
	Lon     float64 `json:"lon"`
	Genau   int     `json:"genau"`
	Akku    int     `json:"akku"`
	InKarte bool    `json:"in_karte"`
}

// Geraet ist ein eingerichtetes Handy.
type Geraet struct {
	ID       string `json:"id"`
	Login    string `json:"login"`
	Name     string `json:"name"`
	Angelegt int64  `json:"angelegt"`
	Gesperrt bool   `json:"gesperrt"`
	// Verschluesselt: Die App verschlüsselt zusätzlich mit einem Schlüssel,
	// den der Server nicht kennt; ihre Meldungen sind unlesbar.
	Verschluesselt bool   `json:"verschluesselt"`
	Ort            *Punkt `json:"ort,omitempty"`
}

// Freigabe ist ein Freigabelink für ein Gerät.
type Freigabe struct {
	Token  string `json:"token"`
	Geraet string `json:"geraet"`
	Name   string `json:"name"`
	Beginn int64  `json:"beginn"`
	Ende   int64  `json:"ende"`
}

type zugang struct {
	id       string
	pruef    []byte
	gesperrt bool
}

// Speicher ist die Datenbank des Ortungsdienstes.
type Speicher struct {
	db         *sql.DB
	schluessel []byte
	now        func() time.Time
	mu         sync.RWMutex
	// zugaenge je Login im RAM: Abgelehnte Meldungen kosten keinen Datenbankzugriff.
	zugaenge map[string]zugang
}

// SpeicherOeffnen öffnet und migriert die Datenbank.
func SpeicherOeffnen(pfad string, schluessel []byte, now func() time.Time) (*Speicher, error) {
	if len(schluessel) < 32 {
		return nil, errors.New("Schlüssel der Gerätepasswörter fehlt")
	}
	db, err := sqlitex.Open(pfad)
	if err != nil {
		return nil, err
	}
	if err := sqlitex.Migrate(db, migrationen); err != nil {
		db.Close()
		return nil, err
	}
	if now == nil {
		now = time.Now
	}
	s := &Speicher{db: db, schluessel: schluessel, now: now}
	if err := s.zugaengeLaden(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Schliessen schließt die Datenbank.
func (s *Speicher) Schliessen() error { return s.db.Close() }

func (s *Speicher) zugaengeLaden(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT id, login, pruefwert, gesperrt FROM geraet`)
	if err != nil {
		return err
	}
	defer rows.Close()
	m := map[string]zugang{}
	for rows.Next() {
		var z zugang
		var login string
		if err := rows.Scan(&z.id, &login, &z.pruef, &z.gesperrt); err != nil {
			return err
		}
		m[login] = z
	}
	if err := rows.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	s.zugaenge = m
	s.mu.Unlock()
	return nil
}

func (s *Speicher) pruefwert(login, pw string) []byte {
	h := hmac.New(sha256.New, s.schluessel)
	fmt.Fprintf(h, "fw-gps-geraet|%s|%s", login, pw)
	return h.Sum(nil)
}

// Anmelden prüft Login und Passwort eines Geräts. Die Passwörter erzeugt
// immer der Server (fünf Zufallswörter), deshalb genügt ein schneller
// Prüfwert mit geheimem Schlüssel.
func (s *Speicher) Anmelden(login, pw string) (id string, gesperrt, ok bool) {
	login = strings.ToLower(strings.TrimSpace(login))
	s.mu.RLock()
	z, da := s.zugaenge[login]
	s.mu.RUnlock()
	soll := z.pruef
	if !da {
		soll = make([]byte, sha256.Size)
	}
	if !hmac.Equal(s.pruefwert(login, normalPasswort(pw)), soll) || !da {
		return "", false, false
	}
	return z.id, z.gesperrt, true
}

// normalPasswort gleicht Schreibweisen beim Abtippen aus.
func normalPasswort(pw string) string { return strings.ToLower(strings.TrimSpace(pw)) }

var umlaute = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss")

// loginAus bildet aus einem Namen ein leicht abtippbares Login.
func loginAus(name string) string {
	var b strings.Builder
	for _, r := range umlaute.Replace(strings.ToLower(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	l := strings.Trim(b.String(), "-")
	if l == "" {
		l = "handy"
	}
	return l[:min(len(l), 30)]
}

func zufall(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b
}

// GueltigeID prüft die Kennung eines Geräts (16 Hexziffern).
func GueltigeID(id string) bool {
	b, err := hex.DecodeString(id)
	return err == nil && len(b) == 8 && strings.ToLower(id) == id
}

// GueltigesToken prüft die Form eines Freigabetokens (128 Bit, Base64url).
func GueltigesToken(t string) bool {
	b, err := base64.RawURLEncoding.DecodeString(t)
	return err == nil && len(b) == 16
}

func eindeutig(err error) error {
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return &Fehler{Meldung: "Ein Gerät mit diesem Namen gibt es schon."}
	}
	return err
}

// Anlegen richtet ein Gerät ein und liefert Login und Passwort; das Passwort
// ist danach nicht mehr abrufbar.
func (s *Speicher) Anlegen(ctx context.Context, name string) (Geraet, string, error) {
	name, err := NamePruefen(name)
	if err != nil {
		return Geraet{}, "", err
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM geraet`).Scan(&n); err != nil {
		return Geraet{}, "", err
	}
	if n >= MaxGeraete {
		return Geraet{}, "", &Fehler{Meldung: fmt.Sprintf("Mehr als %d Geräte sind nicht möglich.", MaxGeraete)}
	}
	pw, err := testadressen.Passphrase()
	if err != nil {
		return Geraet{}, "", err
	}
	g := Geraet{ID: hex.EncodeToString(zufall(8)), Login: loginAus(name), Name: name, Angelegt: s.now().Unix()}
	s.mu.RLock()
	for i, basis := 2, g.Login; ; i++ {
		if _, belegt := s.zugaenge[g.Login]; !belegt {
			break
		}
		g.Login = fmt.Sprintf("%s-%d", basis, i)
	}
	s.mu.RUnlock()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO geraet (id, login, name, pruefwert, angelegt) VALUES (?, ?, ?, ?, ?)`,
		g.ID, g.Login, g.Name, s.pruefwert(g.Login, normalPasswort(pw)), g.Angelegt); err != nil {
		return Geraet{}, "", eindeutig(err)
	}
	return g, pw, s.zugaengeLaden(ctx)
}

func (s *Speicher) aendern(ctx context.Context, q string, args ...any) error {
	r, err := s.db.ExecContext(ctx, q, args...)
	if err != nil {
		return eindeutig(err)
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrUnbekannt
	}
	return s.zugaengeLaden(ctx)
}

// NeuesPasswort ersetzt das Passwort eines Geräts.
func (s *Speicher) NeuesPasswort(ctx context.Context, id string) (Geraet, string, error) {
	g := Geraet{ID: id}
	err := s.db.QueryRowContext(ctx, `SELECT login, name FROM geraet WHERE id = ?`, id).Scan(&g.Login, &g.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return g, "", ErrUnbekannt
	}
	if err != nil {
		return g, "", err
	}
	pw, err := testadressen.Passphrase()
	if err != nil {
		return g, "", err
	}
	return g, pw, s.aendern(ctx, `UPDATE geraet SET pruefwert = ? WHERE id = ?`, s.pruefwert(g.Login, normalPasswort(pw)), id)
}

// Umbenennen ändert den Anzeigenamen; das Login bleibt.
func (s *Speicher) Umbenennen(ctx context.Context, id, name string) error {
	name, err := NamePruefen(name)
	if err != nil {
		return err
	}
	return s.aendern(ctx, `UPDATE geraet SET name = ? WHERE id = ?`, name, id)
}

// Sperren verwirft künftige Standorte, löscht die gespeicherten und beendet
// die Freigabelinks; Entsperren nimmt wieder neue an.
func (s *Speicher) Sperren(ctx context.Context, id string, sperren bool) error {
	if err := s.aendern(ctx, `UPDATE geraet SET gesperrt = ? WHERE id = ?`, sperren, id); err != nil || !sperren {
		return err
	}
	_, e1 := s.db.ExecContext(ctx, `DELETE FROM punkt WHERE geraet = ?`, id)
	_, e2 := s.db.ExecContext(ctx, `DELETE FROM freigabe WHERE geraet = ?`, id)
	return errors.Join(e1, e2)
}

// Loeschen entfernt ein Gerät mit allen Standorten und Freigabelinks.
func (s *Speicher) Loeschen(ctx context.Context, id string) error {
	return s.aendern(ctx, `DELETE FROM geraet WHERE id = ?`, id)
}

// Melden speichert einen Standort. Zu alte, zu dichte und doppelte Punkte
// werden verworfen (gespeichert ist dann falsch).
func (s *Speicher) Melden(ctx context.Context, id string, p Punkt) (gespeichert bool, err error) {
	jetzt := s.now().Unix()
	if math.IsNaN(p.Lat) || math.IsNaN(p.Lon) || math.Abs(p.Lat) > 90 || math.Abs(p.Lon) > 180 || p.Zeit <= jetzt-int64(Aufbewahrung/time.Second) || p.Zeit > jetzt+int64(MaxVorlauf/time.Second) {
		return false, nil
	}
	p.Zeit = min(p.Zeit, jetzt)
	d := int64(MinAbstand/time.Second) - 1
	null := func(v int) any {
		if v < 0 {
			return nil
		}
		return v
	}
	r, err := s.db.ExecContext(ctx, `INSERT INTO punkt (geraet, zeit, lat, lon, genau, akku)
		SELECT id, ?, ?, ?, ?, ? FROM geraet WHERE id = ? AND gesperrt = 0
		AND NOT EXISTS (SELECT 1 FROM punkt WHERE geraet = ? AND zeit BETWEEN ? AND ?)`,
		p.Zeit, p.Lat, p.Lon, null(p.Genau), null(p.Akku), id, id, p.Zeit-d, p.Zeit+d)
	if err != nil {
		return false, err
	}
	n, _ := r.RowsAffected()
	return n == 1, nil
}

const punktSpalten = `zeit, lat, lon, coalesce(genau, -1), coalesce(akku, -1)`

// Ort liefert den jüngsten Standort der letzten 24 Stunden (nil: keiner).
func (s *Speicher) Ort(ctx context.Context, id string) (*Punkt, error) {
	var p Punkt
	err := s.db.QueryRowContext(ctx, `SELECT `+punktSpalten+` FROM punkt WHERE geraet = ? AND zeit > ? ORDER BY zeit DESC LIMIT 1`,
		id, s.now().Add(-Aufbewahrung).Unix()).Scan(&p.Zeit, &p.Lat, &p.Lon, &p.Genau, &p.Akku)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &p, err
}

// Verlauf liefert die Standorte der letzten 24 Stunden, älteste zuerst.
func (s *Speicher) Verlauf(ctx context.Context, id string) ([]Punkt, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+punktSpalten+` FROM punkt WHERE geraet = ? AND zeit > ? ORDER BY zeit`,
		id, s.now().Add(-Aufbewahrung).Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	l := []Punkt{}
	for rows.Next() {
		var p Punkt
		if err := rows.Scan(&p.Zeit, &p.Lat, &p.Lon, &p.Genau, &p.Akku); err != nil {
			return nil, err
		}
		l = append(l, p)
	}
	return ausduennen(l), rows.Err()
}

// ausduennen lässt Punkte weg, die weniger als 25 m und fünf Minuten nach dem
// letzten behaltenen liegen, und begrenzt auf MaxVerlauf. Erster und letzter
// Punkt bleiben.
func ausduennen(l []Punkt) []Punkt {
	out := make([]Punkt, 0, len(l))
	for i, p := range l {
		if i > 0 && i < len(l)-1 {
			v := out[len(out)-1]
			if p.Zeit-v.Zeit < 300 && abstand(v, p) < 25 {
				continue
			}
		}
		out = append(out, p)
	}
	if len(out) <= MaxVerlauf {
		return out
	}
	kurz := make([]Punkt, 0, MaxVerlauf)
	for i := range MaxVerlauf {
		kurz = append(kurz, out[i*(len(out)-1)/(MaxVerlauf-1)])
	}
	return kurz
}

// abstand in Metern (Näherung für kurze Strecken).
func abstand(a, b Punkt) float64 {
	const grad = 111_320
	dx := (a.Lon - b.Lon) * grad * math.Cos(a.Lat*math.Pi/180)
	dy := (a.Lat - b.Lat) * grad
	return math.Hypot(dx, dy)
}

// Geraete liefert alle Geräte nach Name, jeweils mit dem jüngsten Standort.
func (s *Speicher) Geraete(ctx context.Context) ([]Geraet, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, login, name, angelegt, gesperrt FROM geraet ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	l := []Geraet{}
	for rows.Next() {
		var g Geraet
		if err := rows.Scan(&g.ID, &g.Login, &g.Name, &g.Angelegt, &g.Gesperrt); err != nil {
			rows.Close()
			return nil, err
		}
		l = append(l, g)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range l {
		if l[i].Ort, err = s.Ort(ctx, l[i].ID); err != nil {
			return nil, err
		}
	}
	return l, nil
}

// Freigeben legt einen Freigabelink an.
func (s *Speicher) Freigeben(ctx context.Context, geraet string, stunden int) (Freigabe, error) {
	if !GueltigeStunden(stunden) {
		return Freigabe{}, &Fehler{Meldung: "Ein Link gilt 4, 8, 12 oder 24 Stunden."}
	}
	jetzt := s.now()
	f := Freigabe{Token: base64.RawURLEncoding.EncodeToString(zufall(16)), Geraet: geraet, Beginn: jetzt.Unix(), Ende: jetzt.Add(time.Duration(stunden) * time.Hour).Unix()}
	var gesperrt bool
	err := s.db.QueryRowContext(ctx, `SELECT name, gesperrt FROM geraet WHERE id = ?`, geraet).Scan(&f.Name, &gesperrt)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return Freigabe{}, ErrUnbekannt
	case err != nil:
		return Freigabe{}, err
	case gesperrt:
		return Freigabe{}, &Fehler{Meldung: "Dieses Gerät ist angehalten; erst wieder einschalten."}
	}
	r, err := s.db.ExecContext(ctx, `INSERT INTO freigabe (token, geraet, beginn, ende)
		SELECT ?, ?, ?, ? WHERE (SELECT count(*) FROM freigabe WHERE ende > ?) < ?`, f.Token, geraet, f.Beginn, f.Ende, f.Beginn, MaxFreigaben)
	if err != nil {
		return Freigabe{}, err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return Freigabe{}, &Fehler{Meldung: fmt.Sprintf("Mehr als %d Links gleichzeitig sind nicht möglich. Bitte erst einen beenden.", MaxFreigaben)}
	}
	return f, nil
}

const freigabeSQL = `SELECT f.token, f.geraet, g.name, f.beginn, f.ende FROM freigabe f JOIN geraet g ON g.id = f.geraet WHERE f.ende > ?`

// Freigaben liefert die laufenden Freigabelinks, der zuerst endende voran.
func (s *Speicher) Freigaben(ctx context.Context) ([]Freigabe, error) {
	rows, err := s.db.QueryContext(ctx, freigabeSQL+` ORDER BY f.ende, f.token`, s.now().Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	l := []Freigabe{}
	for rows.Next() {
		var f Freigabe
		if err := rows.Scan(&f.Token, &f.Geraet, &f.Name, &f.Beginn, &f.Ende); err != nil {
			return nil, err
		}
		l = append(l, f)
	}
	return l, rows.Err()
}

// FreigabeNach sucht einen laufenden Freigabelink.
func (s *Speicher) FreigabeNach(ctx context.Context, token string) (Freigabe, bool, error) {
	var f Freigabe
	if !GueltigesToken(token) {
		return f, false, nil
	}
	err := s.db.QueryRowContext(ctx, freigabeSQL+` AND f.token = ?`, s.now().Unix(), token).Scan(&f.Token, &f.Geraet, &f.Name, &f.Beginn, &f.Ende)
	if errors.Is(err, sql.ErrNoRows) {
		return f, false, nil
	}
	return f, err == nil, err
}

// Beenden beendet einen Freigabelink sofort.
func (s *Speicher) Beenden(ctx context.Context, token string) error {
	r, err := s.db.ExecContext(ctx, `DELETE FROM freigabe WHERE token = ?`, token)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrUnbekannt
	}
	return nil
}

// Aufraeumen löscht Standorte nach 24 Stunden und abgelaufene Links und
// leert das Schreibprotokoll der Datenbank, in dem sie sonst noch stünden.
func (s *Speicher) Aufraeumen(ctx context.Context) error {
	jetzt := s.now()
	r1, e1 := s.db.ExecContext(ctx, `DELETE FROM punkt WHERE zeit <= ?`, jetzt.Add(-Aufbewahrung).Unix())
	r2, e2 := s.db.ExecContext(ctx, `DELETE FROM freigabe WHERE ende <= ?`, jetzt.Unix())
	if err := errors.Join(e1, e2); err != nil {
		return err
	}
	n1, _ := r1.RowsAffected()
	n2, _ := r2.RowsAffected()
	if n1+n2 == 0 {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	return err
}
