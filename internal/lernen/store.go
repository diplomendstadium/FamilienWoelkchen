package lernen

// Speicher der Lernspiele (SPEC.md 8.1, 10.5): eine SQLite-Datenbank des
// Kontos fw-lernen. Alle Anfragen sind parametrisiert; Tabellen- und
// Spaltennamen stammen nie aus Eingaben. Gespeichert wird nur, was Spiel,
// Bestenliste, Löschfristen und die zusammengefasste Statistik brauchen:
// Name, Prüfwert des Passworts, Erstellungszeit, Stände je Aufgabe oder
// Frage und die Zahl der Antworten je Kalendertag. Keine Adressen, keine
// Zeitpunkte einzelner Antworten, keine Verbindung zwischen Konto und
// Einladungscode.

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sqlitex"
)

// SchemaVersion ist die aktuelle Version der Datenbank.
const SchemaVersion = 1

var migrations = []string{
	`CREATE TABLE schema_version (version INTEGER NOT NULL);
	CREATE TABLE konto (
		id INTEGER PRIMARY KEY,
		name TEXT NOT NULL CHECK (length(name) BETWEEN 3 AND 20),
		grundform TEXT NOT NULL UNIQUE CHECK (length(grundform) BETWEEN 1 AND 80),
		pruefwert TEXT NOT NULL CHECK (length(pruefwert) BETWEEN 1 AND 256),
		erstellt INTEGER NOT NULL,
		deaktiviert INTEGER,
		version INTEGER NOT NULL DEFAULT 1
	);
	CREATE TABLE tag (
		konto INTEGER NOT NULL REFERENCES konto(id) ON DELETE CASCADE,
		app TEXT NOT NULL CHECK (app IN ('einmaleins', 'erdkundig')),
		tag TEXT NOT NULL CHECK (length(tag) = 10),
		anzahl INTEGER NOT NULL CHECK (anzahl BETWEEN 1 AND 100000),
		PRIMARY KEY (konto, app, tag)
	) WITHOUT ROWID;
	CREATE INDEX tag_nach_tag ON tag (tag);
	CREATE TABLE ee_aufgabe (
		konto INTEGER NOT NULL REFERENCES konto(id) ON DELETE CASCADE,
		aufgabe TEXT NOT NULL CHECK (length(aufgabe) BETWEEN 7 AND 12),
		beantwortet INTEGER NOT NULL CHECK (beantwortet >= 1),
		richtig INTEGER NOT NULL CHECK (richtig >= 0),
		falsch INTEGER NOT NULL CHECK (falsch >= 0),
		zuletzt_richtig INTEGER NOT NULL CHECK (zuletzt_richtig IN (0, 1)),
		fehlerwert REAL,
		PRIMARY KEY (konto, aufgabe)
	) WITHOUT ROWID;
	CREATE TABLE ee_stand (
		konto INTEGER PRIMARY KEY REFERENCES konto(id) ON DELETE CASCADE,
		gesamt INTEGER NOT NULL,
		abzeichen TEXT NOT NULL,
		sterne INTEGER NOT NULL CHECK (sterne BETWEEN 0 AND 10)
	);
	CREATE TABLE erd_frage (
		konto INTEGER NOT NULL REFERENCES konto(id) ON DELETE CASCADE,
		frage TEXT NOT NULL CHECK (length(frage) BETWEEN 3 AND 64),
		zuletzt_richtig INTEGER NOT NULL CHECK (zuletzt_richtig IN (0, 1)),
		beantwortet INTEGER NOT NULL CHECK (beantwortet >= 1),
		richtig INTEGER NOT NULL CHECK (richtig >= 0),
		PRIMARY KEY (konto, frage)
	) WITHOUT ROWID;
	CREATE TABLE erd_stand (
		konto INTEGER PRIMARY KEY REFERENCES konto(id) ON DELETE CASCADE,
		gesamt INTEGER NOT NULL,
		krone_sw TEXT,
		krone_silber TEXT,
		krone_gold TEXT
	);
	CREATE TABLE erd_abzeichen (
		konto INTEGER NOT NULL REFERENCES konto(id) ON DELETE CASCADE,
		variante TEXT NOT NULL CHECK (length(variante) BETWEEN 2 AND 4),
		tag TEXT NOT NULL,
		PRIMARY KEY (konto, variante)
	) WITHOUT ROWID;
	CREATE TABLE stapel (
		id INTEGER PRIMARY KEY,
		bezeichnung TEXT NOT NULL CHECK (length(bezeichnung) BETWEEN 1 AND 40),
		erstellt INTEGER NOT NULL,
		gueltig_bis INTEGER NOT NULL,
		anzahl INTEGER NOT NULL CHECK (anzahl BETWEEN 1 AND 500),
		widerrufen INTEGER
	);
	CREATE TABLE code (
		pruefwert BLOB PRIMARY KEY CHECK (length(pruefwert) = 32),
		stapel INTEGER NOT NULL REFERENCES stapel(id) ON DELETE CASCADE
	) WITHOUT ROWID;
	CREATE INDEX code_nach_stapel ON code (stapel);`,
}

// Fehler des Speichers mit verständlicher Meldung.
var (
	ErrCode        = errors.New("Dieser Einladungscode ist ungültig, schon benutzt oder abgelaufen.")
	ErrVoll        = errors.New("Es können gerade keine weiteren Konten angelegt werden.")
	ErrUnbekannt   = errors.New("Konto unbekannt")
	ErrTagesgrenze = errors.New("Für heute ist genug geübt: Die Tagesgrenze ist erreicht. Morgen geht es weiter.")
	ErrAufgabe     = errors.New("Unbekannte Aufgabe")
	ErrCodesVoll   = errors.New("Es gibt schon zu viele offene Einladungscodes. Widerrufe zuerst alte Stapel.")
)

// Store ist die Datenbank der Lernspiele.
type Store struct {
	db         *sql.DB
	schluessel []byte
	now        func() time.Time
}

// Oeffnen öffnet (und migriert) die Datenbank; schluessel ist der geheime
// Schlüssel für die Prüfwerte der Einladungscodes (mindestens 32 Byte).
func Oeffnen(pfad string, schluessel []byte) (*Store, error) {
	if len(schluessel) < 32 {
		return nil, errors.New("Codeschlüssel zu kurz")
	}
	db, err := sqlitex.Open(pfad)
	if err != nil {
		return nil, err
	}
	if err := sqlitex.Migrate(db, migrations); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db, schluessel: append([]byte(nil), schluessel...), now: time.Now}, nil
}

// Schliessen schließt die Datenbank.
func (s *Store) Schliessen() error { return s.db.Close() }

// SetNow ersetzt die Uhr (Tests).
func (s *Store) SetNow(f func() time.Time) { s.now = f }

// tx führt fn in einer Transaktion aus.
func (s *Store) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	t, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(t); err != nil {
		t.Rollback()
		return err
	}
	return t.Commit()
}

// --- Einladungscodes -----------------------------------------------------

// codeZeichen ist das Alphabet der Codes: Großbuchstaben und Ziffern ohne
// leicht verwechselbare Zeichen (0/O, 1/I/L, 2/Z, 5/S, 8/B).
const codeZeichen = "ACDEFGHJKMNPQRTUVWXY34679"

// codeLaenge: 12 Zeichen aus 25 sind gut 55 Bit; angezeigt in Dreiergruppen.
const codeLaenge = 12

func neuerCode() (string, error) {
	var b strings.Builder
	puffer := make([]byte, 64)
	for b.Len() < codeLaenge {
		if _, err := rand.Read(puffer); err != nil {
			return "", err
		}
		for _, x := range puffer {
			// Verwerfen über 250 hält die Verteilung gleichmäßig.
			if x >= 250 || b.Len() >= codeLaenge {
				continue
			}
			b.WriteByte(codeZeichen[int(x)%len(codeZeichen)])
		}
	}
	return b.String(), nil
}

// CodeAnzeige gliedert einen Code in Dreiergruppen (ACD-EFG-HJK-MNP).
func CodeAnzeige(c string) string {
	var g []string
	for i := 0; i < len(c); i += 3 {
		g = append(g, c[i:min(i+3, len(c))])
	}
	return strings.Join(g, "-")
}

// CodeNormalisieren entfernt Trennzeichen und Leerraum und wandelt in
// Großbuchstaben; liefert "" bei unpassender Form.
func CodeNormalisieren(s string) string {
	if len(s) > 64 {
		return ""
	}
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		switch {
		case r == '-' || r == ' ' || r == '\t':
		case r < 128 && strings.ContainsRune(codeZeichen, r):
			b.WriteRune(r)
		default:
			return ""
		}
	}
	if b.Len() != codeLaenge {
		return ""
	}
	return b.String()
}

func (s *Store) codePruefwert(code string) []byte {
	m := hmac.New(sha256.New, s.schluessel)
	m.Write([]byte("fw-lernen-code\x00"))
	m.Write([]byte(code))
	return m.Sum(nil)
}

// Stapel ist ein Satz Einladungscodes.
type Stapel struct {
	ID          int64
	Bezeichnung string
	Erstellt    time.Time
	GueltigBis  time.Time
	Anzahl      int
	Widerrufen  bool
}

// Abgelaufen meldet, ob die Codes des Stapels nicht mehr gelten.
func (st Stapel) Abgelaufen(now time.Time) bool { return !now.Before(st.GueltigBis) }

// BezeichnungPruefen prüft die Bezeichnung eines Stapels.
func BezeichnungPruefen(b string) (string, error) {
	b = strings.TrimSpace(b)
	n := 0
	for _, r := range b {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) || r == ' ' || r == ' ' {
			return "", errors.New("Die Bezeichnung enthält Steuerzeichen.")
		}
		n++
	}
	if n < 1 || n > BezeichnungMax {
		return "", fmt.Errorf("Die Bezeichnung braucht 1 bis %d Zeichen.", BezeichnungMax)
	}
	return b, nil
}

// StapelAnlegen erzeugt anzahl Codes (1 … StapelMax) mit gemeinsamer
// Bezeichnung. Die Codes kommen nur hier im Klartext zurück; gespeichert
// werden ihre HMAC-Prüfwerte.
func (s *Store) StapelAnlegen(ctx context.Context, bezeichnung string, anzahl int) (Stapel, []string, error) {
	b, err := BezeichnungPruefen(bezeichnung)
	if err != nil {
		return Stapel{}, nil, eingabeFehler{err}
	}
	if anzahl < 1 || anzahl > StapelMax {
		return Stapel{}, nil, eingabeFehler{fmt.Errorf("Ein Stapel hat 1 bis %d Codes.", StapelMax)}
	}
	now := s.now()
	st := Stapel{Bezeichnung: b, Erstellt: now, GueltigBis: now.Add(CodeGueltig), Anzahl: anzahl}
	codes := make([]string, 0, anzahl)
	err = s.tx(ctx, func(t *sql.Tx) error {
		var offen int
		if err := t.QueryRowContext(ctx, `SELECT count(*) FROM code JOIN stapel ON stapel.id = code.stapel
			WHERE stapel.widerrufen IS NULL AND stapel.gueltig_bis > ?`, now.Unix()).Scan(&offen); err != nil {
			return err
		}
		if offen+anzahl > OffeneCodesMax {
			return ErrCodesVoll
		}
		r, err := t.ExecContext(ctx, `INSERT INTO stapel (bezeichnung, erstellt, gueltig_bis, anzahl) VALUES (?, ?, ?, ?)`,
			b, now.Unix(), st.GueltigBis.Unix(), anzahl)
		if err != nil {
			return err
		}
		if st.ID, err = r.LastInsertId(); err != nil {
			return err
		}
		for len(codes) < anzahl {
			c, err := neuerCode()
			if err != nil {
				return err
			}
			r, err := t.ExecContext(ctx, `INSERT OR IGNORE INTO code (pruefwert, stapel) VALUES (?, ?)`, s.codePruefwert(c), st.ID)
			if err != nil {
				return err
			}
			if n, _ := r.RowsAffected(); n == 1 {
				codes = append(codes, c)
			}
		}
		return nil
	})
	if err != nil {
		return Stapel{}, nil, err
	}
	return st, codes, nil
}

// StapelWiderrufen macht alle noch offenen Codes eines Stapels ungültig.
func (s *Store) StapelWiderrufen(ctx context.Context, id int64) error {
	return s.tx(ctx, func(t *sql.Tx) error {
		r, err := t.ExecContext(ctx, `UPDATE stapel SET widerrufen = ? WHERE id = ? AND widerrufen IS NULL`, s.now().Unix(), id)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return errors.New("Stapel unbekannt oder schon widerrufen")
		}
		_, err = t.ExecContext(ctx, `DELETE FROM code WHERE stapel = ?`, id)
		return err
	})
}

// StapelListe liefert alle noch gespeicherten Stapel, neueste zuerst.
func (s *Store) StapelListe(ctx context.Context) ([]Stapel, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, bezeichnung, erstellt, gueltig_bis, anzahl, widerrufen IS NOT NULL FROM stapel ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []Stapel
	for rows.Next() {
		var st Stapel
		var e, g int64
		if err := rows.Scan(&st.ID, &st.Bezeichnung, &e, &g, &st.Anzahl, &st.Widerrufen); err != nil {
			return nil, err
		}
		st.Erstellt, st.GueltigBis = time.Unix(e, 0), time.Unix(g, 0)
		l = append(l, st)
	}
	return l, rows.Err()
}

// CodeVorpruefen meldet, ob ein Code (normalisiert) gerade einlösbar ist.
// Die Anmeldung prüft das vor der aufwendigen Passwortberechnung; die
// verbindliche Prüfung folgt beim Anlegen in derselben Transaktion.
func (s *Store) CodeVorpruefen(ctx context.Context, code string) error {
	return codeGueltig(ctx, s.db, s.codePruefwert(code), s.now())
}

type abfrager interface {
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
}

func codeGueltig(ctx context.Context, q abfrager, pw []byte, now time.Time) error {
	var n int
	err := q.QueryRowContext(ctx, `SELECT count(*) FROM code JOIN stapel ON stapel.id = code.stapel
		WHERE code.pruefwert = ? AND stapel.widerrufen IS NULL AND stapel.gueltig_bis > ?`, pw, now.Unix()).Scan(&n)
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrCode
	}
	return nil
}

// --- Konten --------------------------------------------------------------

// Konto ist ein Schnappschuss eines Kontos.
type Konto struct {
	ID          int64
	Name        string
	Pruefwert   string
	Erstellt    time.Time
	Deaktiviert *time.Time
	Version     int64
}

// KontoAnlegen legt ein Konto mit einem gültigen Code an und verbraucht den
// Code in derselben Transaktion. name ist bereinigt und geprüft
// (NamePruefen), pruefwert der Argon2id-Prüfwert des Passworts.
func (s *Store) KontoAnlegen(ctx context.Context, name, pruefwert, code string) (int64, error) {
	if err := NamePruefen(name); err != nil {
		return 0, err
	}
	gf := Grundform(name)
	var id int64
	err := s.tx(ctx, func(t *sql.Tx) error {
		now := s.now()
		pw := s.codePruefwert(code)
		if err := codeGueltig(ctx, t, pw, now); err != nil {
			return err
		}
		var n, gleich int
		if err := t.QueryRowContext(ctx, `SELECT count(*), coalesce(sum(grundform = ?), 0) FROM konto`, gf).Scan(&n, &gleich); err != nil {
			return err
		}
		if gleich > 0 {
			return ErrNameVergeben
		}
		if n >= KontenMax {
			return ErrVoll
		}
		r, err := t.ExecContext(ctx, `INSERT INTO konto (name, grundform, pruefwert, erstellt) VALUES (?, ?, ?, ?)`, name, gf, pruefwert, now.Unix())
		if err != nil {
			return err
		}
		if id, err = r.LastInsertId(); err != nil {
			return err
		}
		_, err = t.ExecContext(ctx, `DELETE FROM code WHERE pruefwert = ?`, pw)
		return err
	})
	return id, err
}

// NameFrei meldet, ob ein geprüfter Name noch frei ist (Vorprüfung).
func (s *Store) NameFrei(ctx context.Context, name string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM konto WHERE grundform = ?`, Grundform(name)).Scan(&n)
	return n == 0, err
}

func scanKonto(row interface{ Scan(...any) error }) (*Konto, error) {
	var k Konto
	var e int64
	var d sql.NullInt64
	if err := row.Scan(&k.ID, &k.Name, &k.Pruefwert, &e, &d, &k.Version); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrUnbekannt
		}
		return nil, err
	}
	k.Erstellt = time.Unix(e, 0)
	if d.Valid {
		t := time.Unix(d.Int64, 0)
		k.Deaktiviert = &t
	}
	return &k, nil
}

const kontoSpalten = `id, name, pruefwert, erstellt, deaktiviert, version`

// KontoNachName sucht ein Konto über die Grundform des Namens.
func (s *Store) KontoNachName(ctx context.Context, name string) (*Konto, error) {
	gf := Grundform(name)
	if gf == "" || len(gf) > 80 {
		return nil, ErrUnbekannt
	}
	return scanKonto(s.db.QueryRowContext(ctx, `SELECT `+kontoSpalten+` FROM konto WHERE grundform = ?`, gf))
}

// KontoNachID liefert ein Konto.
func (s *Store) KontoNachID(ctx context.Context, id int64) (*Konto, error) {
	return scanKonto(s.db.QueryRowContext(ctx, `SELECT `+kontoSpalten+` FROM konto WHERE id = ?`, id))
}

// Deaktivieren markiert ein Konto als selbst gelöscht; nach LoeschFrist
// löscht die Pflege es endgültig. Neue Sitzungen gibt es erst nach erneuter
// Anmeldung (Version steigt).
func (s *Store) Deaktivieren(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE konto SET deaktiviert = ?, version = version + 1 WHERE id = ? AND deaktiviert IS NULL`, s.now().Unix(), id)
	return err
}

// Reaktivieren hebt eine Selbstlöschung innerhalb der Frist auf.
func (s *Store) Reaktivieren(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE konto SET deaktiviert = NULL WHERE id = ? AND deaktiviert > ?`, id, s.now().Add(-LoeschFrist).Unix())
	return err
}

// Loeschen entfernt ein Konto sofort mit allen Spielständen.
func (s *Store) Loeschen(ctx context.Context, id int64) error {
	r, err := s.db.ExecContext(ctx, `DELETE FROM konto WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return ErrUnbekannt
	}
	return nil
}

// PasswortSetzen ersetzt den Prüfwert und beendet damit alle Sitzungen.
func (s *Store) PasswortSetzen(ctx context.Context, id int64, pruefwert string) error {
	r, err := s.db.ExecContext(ctx, `UPDATE konto SET pruefwert = ?, version = version + 1 WHERE id = ?`, pruefwert, id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return ErrUnbekannt
	}
	return nil
}

// KontoZeile ist ein Eintrag der Kontenliste im Adminbereich: nur Name,
// Erstellungsmonat und Zustand (SPEC.md 10.5).
type KontoZeile struct {
	ID          int64
	Name        string
	Monat       string // JJJJ-MM
	Deaktiviert bool
}

// Konten liefert alle Konten alphabetisch.
func (s *Store) Konten(ctx context.Context) ([]KontoZeile, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, erstellt, deaktiviert IS NOT NULL FROM konto ORDER BY grundform`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []KontoZeile
	for rows.Next() {
		var z KontoZeile
		var e int64
		if err := rows.Scan(&z.ID, &z.Name, &e, &z.Deaktiviert); err != nil {
			return nil, err
		}
		z.Monat = time.Unix(e, 0).In(Berlin).Format("2006-01")
		l = append(l, z)
	}
	return l, rows.Err()
}

// --- Spielstände ---------------------------------------------------------

// tagZaehlen erhöht die Antworten des Tages und setzt die Tagesgrenze durch.
func tagZaehlen(ctx context.Context, t *sql.Tx, konto int64, app, tag string) (int, error) {
	var n int
	err := t.QueryRowContext(ctx, `SELECT anzahl FROM tag WHERE konto = ? AND app = ? AND tag = ?`, konto, app, tag).Scan(&n)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if n >= TagesMax {
		return n, ErrTagesgrenze
	}
	_, err = t.ExecContext(ctx, `INSERT INTO tag (konto, app, tag, anzahl) VALUES (?, ?, ?, 1)
		ON CONFLICT (konto, app, tag) DO UPDATE SET anzahl = anzahl + 1`, konto, app, tag)
	return n + 1, err
}

func aktiv(ctx context.Context, t *sql.Tx, konto int64) error {
	var n int
	if err := t.QueryRowContext(ctx, `SELECT count(*) FROM konto WHERE id = ? AND deaktiviert IS NULL`, konto).Scan(&n); err != nil {
		return err
	}
	if n != 1 {
		return ErrUnbekannt
	}
	return nil
}

// EEStat ist der Stand einer Aufgabe des 1x1-Trainers.
type EEStat struct {
	Aufgabe        string   `json:"aufgabe"`
	Beantwortet    int      `json:"beantwortet"`
	Richtig        int      `json:"richtig"`
	Falsch         int      `json:"falsch"`
	ZuletztRichtig bool     `json:"zuletztRichtig"`
	Fehlerwert     *float64 `json:"fehlerwert"`
}

// EEAntwort verbucht eine Antwort; der Server bewertet sie selbst aus der
// Aufgaben-ID. Fehlerwert wie in der Seite: f ← 0,8·f + 0,2·e (nur Mal).
func (s *Store) EEAntwort(ctx context.Context, konto int64, aufgabe string, antwort int) (EEStat, bool, int, error) {
	a, ok := EEAufgabeLesen(aufgabe)
	if !ok {
		return EEStat{}, false, 0, ErrAufgabe
	}
	richtig := antwort == a.Ergebnis
	var st EEStat
	var heute int
	err := s.tx(ctx, func(t *sql.Tx) error {
		if err := aktiv(ctx, t, konto); err != nil {
			return err
		}
		var err error
		if heute, err = tagZaehlen(ctx, t, konto, AppEinmaleins, Tag(s.now())); err != nil {
			return err
		}
		st = EEStat{Aufgabe: aufgabe}
		var zr int
		var fw sql.NullFloat64
		err = t.QueryRowContext(ctx, `SELECT beantwortet, richtig, falsch, zuletzt_richtig, fehlerwert FROM ee_aufgabe WHERE konto = ? AND aufgabe = ?`,
			konto, aufgabe).Scan(&st.Beantwortet, &st.Richtig, &st.Falsch, &zr, &fw)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		st.Beantwortet++
		if richtig {
			st.Richtig++
		} else {
			st.Falsch++
		}
		st.ZuletztRichtig = richtig
		if a.Mal {
			e := 0.0
			if !richtig {
				e = 1
			}
			f := 0.8*fw.Float64 + 0.2*e
			st.Fehlerwert = &f
		}
		if _, err := t.ExecContext(ctx, `INSERT INTO ee_aufgabe (konto, aufgabe, beantwortet, richtig, falsch, zuletzt_richtig, fehlerwert)
			VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT (konto, aufgabe) DO UPDATE SET beantwortet = excluded.beantwortet,
			richtig = excluded.richtig, falsch = excluded.falsch, zuletzt_richtig = excluded.zuletzt_richtig, fehlerwert = excluded.fehlerwert`,
			konto, aufgabe, st.Beantwortet, st.Richtig, st.Falsch, richtig, st.Fehlerwert); err != nil {
			return err
		}
		return eeStandNeu(ctx, t, konto)
	})
	return st, richtig, heute, err
}

// eeStandNeu rechnet Gesamtzahl, Abzeichen und Sterne eines Kontos neu.
func eeStandNeu(ctx context.Context, t *sql.Tx, konto int64) error {
	rows, err := t.QueryContext(ctx, `SELECT aufgabe, beantwortet, richtig FROM ee_aufgabe WHERE konto = ?`, konto)
	if err != nil {
		return err
	}
	stand := map[string]EEZaehler{}
	gesamt := 0
	for rows.Next() {
		var id string
		var z EEZaehler
		if err := rows.Scan(&id, &z.Beantwortet, &z.Richtig); err != nil {
			rows.Close()
			return err
		}
		stand[id] = z
		gesamt += z.Beantwortet
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	abz, sterne := EEWertung(stand)
	_, err = t.ExecContext(ctx, `INSERT INTO ee_stand (konto, gesamt, abzeichen, sterne) VALUES (?, ?, ?, ?)
		ON CONFLICT (konto) DO UPDATE SET gesamt = excluded.gesamt, abzeichen = excluded.abzeichen, sterne = excluded.sterne`,
		konto, gesamt, abz, sterne)
	return err
}

// EEStandDaten ist der vollständige Stand eines Kontos im 1x1-Trainer.
type EEStandDaten struct {
	Aufgaben []EEStat       `json:"aufgaben"`
	Tage     map[string]int `json:"tage"`
}

// EEStand liefert alle Aufgabenstände und Tageszahlen eines Kontos.
func (s *Store) EEStand(ctx context.Context, konto int64) (EEStandDaten, error) {
	d := EEStandDaten{Aufgaben: []EEStat{}, Tage: map[string]int{}}
	rows, err := s.db.QueryContext(ctx, `SELECT aufgabe, beantwortet, richtig, falsch, zuletzt_richtig, fehlerwert FROM ee_aufgabe WHERE konto = ? ORDER BY aufgabe`, konto)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var st EEStat
		var fw sql.NullFloat64
		if err := rows.Scan(&st.Aufgabe, &st.Beantwortet, &st.Richtig, &st.Falsch, &st.ZuletztRichtig, &fw); err != nil {
			return d, err
		}
		if fw.Valid {
			f := fw.Float64
			st.Fehlerwert = &f
		}
		d.Aufgaben = append(d.Aufgaben, st)
	}
	if err := rows.Err(); err != nil {
		return d, err
	}
	d.Tage, err = s.tage(ctx, konto, AppEinmaleins)
	return d, err
}

func (s *Store) tage(ctx context.Context, konto int64, app string) (map[string]int, error) {
	m := map[string]int{}
	rows, err := s.db.QueryContext(ctx, `SELECT tag, anzahl FROM tag WHERE konto = ? AND app = ?`, konto, app)
	if err != nil {
		return m, err
	}
	defer rows.Close()
	for rows.Next() {
		var t string
		var n int
		if err := rows.Scan(&t, &n); err != nil {
			return m, err
		}
		m[t] = n
	}
	return m, rows.Err()
}

// ErdFrage ist der Stand einer Frage von Erdkundig (Felder wie in der Seite).
type ErdFrage struct {
	L int `json:"l"` // 1: zuletzt richtig
	N int `json:"n"` // beantwortet
	R int `json:"r"` // davon richtig
}

// ErdStandDaten ist der vollständige Stand eines Kontos in Erdkundig.
type ErdStandDaten struct {
	Gesamt    int                 `json:"total"`
	Tage      map[string]int      `json:"days"`
	Fragen    map[string]ErdFrage `json:"q"`
	Abzeichen map[string]string   `json:"badges"`
	KroneSW   *string             `json:"bw"`
	Silber    *string             `json:"silver"`
	Gold      *string             `json:"gold"`
}

// ErdAntwort verbucht eine Antwort und vergibt Abzeichen und Kronen neu.
// Ob die Antwort richtig war, meldet die Seite; der Server prüft nur die
// Fragen-ID und die Grenzen (Plausibilität, SPEC.md 10.5).
func (s *Store) ErdAntwort(ctx context.Context, konto int64, frage string, richtig bool) (ErdStandDaten, error) {
	if !ErdFrageGueltig(frage) {
		return ErdStandDaten{}, ErrAufgabe
	}
	err := s.tx(ctx, func(t *sql.Tx) error {
		if err := aktiv(ctx, t, konto); err != nil {
			return err
		}
		heute := Tag(s.now())
		if _, err := tagZaehlen(ctx, t, konto, AppErdkundig, heute); err != nil {
			return err
		}
		r := 0
		if richtig {
			r = 1
		}
		if _, err := t.ExecContext(ctx, `INSERT INTO erd_frage (konto, frage, zuletzt_richtig, beantwortet, richtig) VALUES (?, ?, ?, 1, ?)
			ON CONFLICT (konto, frage) DO UPDATE SET zuletzt_richtig = excluded.zuletzt_richtig, beantwortet = beantwortet + 1,
			richtig = richtig + excluded.richtig`, konto, frage, r, r); err != nil {
			return err
		}
		return erdStandNeu(ctx, t, konto, heute)
	})
	if err != nil {
		return ErdStandDaten{}, err
	}
	return s.ErdStand(ctx, konto)
}

func erdStandNeu(ctx context.Context, t *sql.Tx, konto int64, heute string) error {
	rows, err := t.QueryContext(ctx, `SELECT frage, zuletzt_richtig, beantwortet FROM erd_frage WHERE konto = ?`, konto)
	if err != nil {
		return err
	}
	zr := map[string]bool{}
	gesamt := 0
	for rows.Next() {
		var q string
		var l bool
		var n int
		if err := rows.Scan(&q, &l, &n); err != nil {
			rows.Close()
			return err
		}
		zr[q] = l
		gesamt += n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	abz, kronen := ErdWertung(zr)
	halten := map[string]bool{}
	for _, v := range abz {
		halten[v] = true
		if _, err := t.ExecContext(ctx, `INSERT OR IGNORE INTO erd_abzeichen (konto, variante, tag) VALUES (?, ?, ?)`, konto, v, heute); err != nil {
			return err
		}
	}
	// Abzeichen gelten nur, solange jede Frage zuletzt richtig ist.
	vorhanden, err := t.QueryContext(ctx, `SELECT variante FROM erd_abzeichen WHERE konto = ?`, konto)
	if err != nil {
		return err
	}
	var weg []string
	for vorhanden.Next() {
		var v string
		if err := vorhanden.Scan(&v); err != nil {
			vorhanden.Close()
			return err
		}
		if !halten[v] {
			weg = append(weg, v)
		}
	}
	vorhanden.Close()
	for _, v := range weg {
		if _, err := t.ExecContext(ctx, `DELETE FROM erd_abzeichen WHERE konto = ? AND variante = ?`, konto, v); err != nil {
			return err
		}
	}
	k := map[string]bool{}
	for _, x := range kronen {
		k[x] = true
	}
	// Kronen bleiben dauerhaft; eine höhere schließt die niedrigeren ein.
	tagOder := func(ja bool) any {
		if ja {
			return heute
		}
		return nil
	}
	_, err = t.ExecContext(ctx, `INSERT INTO erd_stand (konto, gesamt, krone_sw, krone_silber, krone_gold) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (konto) DO UPDATE SET gesamt = excluded.gesamt,
			krone_gold = coalesce(krone_gold, excluded.krone_gold),
			krone_silber = coalesce(krone_silber, excluded.krone_silber, excluded.krone_gold),
			krone_sw = coalesce(krone_sw, excluded.krone_sw, excluded.krone_silber, excluded.krone_gold)`,
		konto, gesamt, tagOder(k[ErdKroneSW] || k[ErdKroneSilber] || k[ErdKroneGold]), tagOder(k[ErdKroneSilber] || k[ErdKroneGold]), tagOder(k[ErdKroneGold]))
	return err
}

// ErdStand liefert den Stand eines Kontos in Erdkundig.
func (s *Store) ErdStand(ctx context.Context, konto int64) (ErdStandDaten, error) {
	d := ErdStandDaten{Fragen: map[string]ErdFrage{}, Abzeichen: map[string]string{}}
	var sw, si, go_ sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT gesamt, krone_sw, krone_silber, krone_gold FROM erd_stand WHERE konto = ?`, konto).Scan(&d.Gesamt, &sw, &si, &go_)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return d, err
	}
	str := func(n sql.NullString) *string {
		if !n.Valid {
			return nil
		}
		v := n.String
		return &v
	}
	d.KroneSW, d.Silber, d.Gold = str(sw), str(si), str(go_)
	rows, err := s.db.QueryContext(ctx, `SELECT frage, zuletzt_richtig, beantwortet, richtig FROM erd_frage WHERE konto = ?`, konto)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var q string
		var f ErdFrage
		if err := rows.Scan(&q, &f.L, &f.N, &f.R); err != nil {
			rows.Close()
			return d, err
		}
		d.Fragen[q] = f
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return d, err
	}
	ab, err := s.db.QueryContext(ctx, `SELECT variante, tag FROM erd_abzeichen WHERE konto = ?`, konto)
	if err != nil {
		return d, err
	}
	for ab.Next() {
		var v, t string
		if err := ab.Scan(&v, &t); err != nil {
			ab.Close()
			return d, err
		}
		d.Abzeichen[v] = t
	}
	ab.Close()
	if err := ab.Err(); err != nil {
		return d, err
	}
	d.Tage, err = s.tage(ctx, konto, AppErdkundig)
	return d, err
}

// Migrationen liefert die Schemaschritte (Prüfung gesicherter Datenbanken).
func Migrationen() []string { return migrations }
