package xmpp

// Kontenregister (nur root: Broker und Jobausführer). Es hält je Konto die
// Herkunft (Adminbereich, PIN-Seite oder Block) mit dem Schalter „nicht
// automatisch löschen“ und dem Tag der Vorwarnung, die Sperren gelöschter
// Namen, die Blöcke mit Ablauf, die
// PIN als Argon2id-Prüfwert mit Gültigkeit und Zählern und die
// Tagesstatistik der letzten 31 Tage. Passwörter der Konten kennt nur
// Prosody.

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sqlitex"
)

var registerMigrationen = []string{
	`CREATE TABLE schema_version (version INTEGER NOT NULL);`,
	`CREATE TABLE block (
		id INTEGER PRIMARY KEY,
		name TEXT NOT NULL,
		ablauf TEXT NOT NULL,
		sperre INTEGER NOT NULL,
		erstellt INTEGER NOT NULL
	);
	CREATE TABLE konto (
		name TEXT PRIMARY KEY,
		grundform TEXT NOT NULL UNIQUE,
		herkunft TEXT NOT NULL CHECK (herkunft IN ('admin', 'pin', 'block')),
		block_id INTEGER REFERENCES block(id),
		erstellt INTEGER NOT NULL
	);
	CREATE INDEX konto_block ON konto(block_id);
	CREATE TABLE pin (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		pruefwert TEXT NOT NULL,
		gesetzt INTEGER NOT NULL,
		gueltig_bis INTEGER NOT NULL,
		max_konten INTEGER NOT NULL,
		konten INTEGER NOT NULL DEFAULT 0,
		fehlversuche INTEGER NOT NULL DEFAULT 0,
		aktiv INTEGER NOT NULL,
		grund TEXT NOT NULL DEFAULT ''
	);
	CREATE TABLE pin_stunde (stunde INTEGER PRIMARY KEY, fehl INTEGER NOT NULL);
	CREATE TABLE pin_tag (tag TEXT PRIMARY KEY, neu INTEGER NOT NULL, gemeldet INTEGER NOT NULL DEFAULT 0);
	CREATE TABLE statistik (
		tag TEXT PRIMARY KEY,
		einzel INTEGER NOT NULL,
		gruppe INTEGER NOT NULL,
		aktiv INTEGER NOT NULL,
		konten INTEGER NOT NULL,
		uploads INTEGER NOT NULL,
		belegung INTEGER NOT NULL
	);`,
	// v2.3: Löschung inaktiver Konten (Schalter, Vorwarnung) und Sperre
	// gelöschter Namen.
	`ALTER TABLE konto ADD COLUMN behalten INTEGER NOT NULL DEFAULT 0;
	ALTER TABLE konto ADD COLUMN gewarnt INTEGER NOT NULL DEFAULT 0;
	CREATE TABLE namensperre (grundform TEXT PRIMARY KEY, bis INTEGER NOT NULL);`,
}

// RegisterPfad ist im Test ersetzbar.
var RegisterPfad = RegisterDB

// Register ist das Kontenregister.
type Register struct{ db *sql.DB }

// OeffneRegister öffnet (und legt an) das Register.
func OeffneRegister(pfad string) (*Register, error) {
	if err := os.MkdirAll(RegisterDir, 0o700); err != nil && pfad == RegisterDB {
		return nil, err
	}
	db, err := sqlitex.Open(pfad)
	if err != nil {
		return nil, err
	}
	if err := sqlitex.Migrate(db, registerMigrationen); err != nil {
		db.Close()
		return nil, err
	}
	return &Register{db: db}, nil
}

// Close schließt das Register.
func (r *Register) Close() error { return r.db.Close() }

// Herkunft eines Kontos.
const (
	HerkunftAdmin = "admin"
	HerkunftPIN   = "pin"
	HerkunftBlock = "block"
)

// Konto ist ein Eintrag des Registers.
type Konto struct {
	Name      string `json:"name"`
	Herkunft  string `json:"herkunft"`
	BlockID   int64  `json:"block_id,omitempty"`
	BlockName string `json:"block_name,omitempty"`
	Erstellt  int64  `json:"erstellt"`
	// Behalten: nicht automatisch löschen. Gewarnt: Zeitpunkt der letzten
	// Vorwarnung an den Betreiber (0: nie).
	Behalten bool  `json:"behalten,omitempty"`
	Gewarnt  int64 `json:"gewarnt,omitempty"`
}

// ErrZuVieleKonten meldet das Erreichen von MaxKonten.
var ErrZuVieleKonten = errors.New("Der Server hat schon die Höchstzahl von 500 Konten.")

// Konten liefert alle Konten nach Namen.
func (r *Register) Konten(ctx context.Context) ([]Konto, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT k.name, k.herkunft, COALESCE(k.block_id, 0), COALESCE(b.name, ''), k.erstellt, k.behalten, k.gewarnt
		FROM konto k LEFT JOIN block b ON b.id = k.block_id ORDER BY k.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Konto{}
	for rows.Next() {
		var k Konto
		if err := rows.Scan(&k.Name, &k.Herkunft, &k.BlockID, &k.BlockName, &k.Erstellt, &k.Behalten, &k.Gewarnt); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// Anzahl ist die Zahl der Konten.
func (r *Register) Anzahl(ctx context.Context) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM konto`).Scan(&n)
	return n, err
}

// GrundformBelegt prüft, ob ein Name in ähnlicher Schreibweise vergeben ist.
func (r *Register) GrundformBelegt(ctx context.Context, g string) (bool, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM konto WHERE grundform = ?`, g).Scan(&n)
	return n > 0, err
}

// KontoEintragen trägt ein angelegtes Konto ein.
func (r *Register) KontoEintragen(ctx context.Context, name, herkunft string, blockID int64, jetzt int64) error {
	var b any
	if blockID > 0 {
		b = blockID
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO konto (name, grundform, herkunft, block_id, erstellt) VALUES (?, ?, ?, ?, ?)`,
		name, Grundform(name), herkunft, b, jetzt)
	return err
}

// KontoAustragen entfernt ein Konto aus dem Register.
func (r *Register) KontoAustragen(ctx context.Context, name string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM konto WHERE name = ?`, name)
	return err
}

// KontoNach liefert ein Konto.
func (r *Register) KontoNach(ctx context.Context, name string) (Konto, error) {
	var k Konto
	err := r.db.QueryRowContext(ctx, `SELECT k.name, k.herkunft, COALESCE(k.block_id, 0), COALESCE(b.name, ''), k.erstellt, k.behalten, k.gewarnt
		FROM konto k LEFT JOIN block b ON b.id = k.block_id WHERE k.name = ?`, name).Scan(&k.Name, &k.Herkunft, &k.BlockID, &k.BlockName, &k.Erstellt, &k.Behalten, &k.Gewarnt)
	return k, err
}

// KontoBehalten setzt den Schalter „nicht automatisch löschen“.
func (r *Register) KontoBehalten(ctx context.Context, name string, behalten bool) error {
	res, err := r.db.ExecContext(ctx, `UPDATE konto SET behalten = ? WHERE name = ?`, behalten, name)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// KontoGewarnt hält die Vorwarnung fest.
func (r *Register) KontoGewarnt(ctx context.Context, name string, jetzt int64) error {
	_, err := r.db.ExecContext(ctx, `UPDATE konto SET gewarnt = ? WHERE name = ?`, jetzt, name)
	return err
}

// NameSperren sperrt die Grundform eines gelöschten Namens bis bis (eine
// längere Sperre bleibt).
func (r *Register) NameSperren(ctx context.Context, grundform string, bis int64) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO namensperre (grundform, bis) VALUES (?, ?)
		ON CONFLICT (grundform) DO UPDATE SET bis = max(bis, excluded.bis)`, grundform, bis)
	return err
}

// NameGesperrtBis liefert das Ende der Sperre einer Grundform (0: frei).
func (r *Register) NameGesperrtBis(ctx context.Context, grundform string, jetzt int64) (int64, error) {
	var bis int64
	err := r.db.QueryRowContext(ctx, `SELECT bis FROM namensperre WHERE grundform = ? AND bis > ?`, grundform, jetzt).Scan(&bis)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return bis, err
}

// SperrenAufraeumen löscht abgelaufene Namenssperren.
func (r *Register) SperrenAufraeumen(ctx context.Context, jetzt int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM namensperre WHERE bis <= ?`, jetzt)
	return err
}

// Sperren ist die Zahl der gesperrten Namen.
func (r *Register) Sperren(ctx context.Context, jetzt int64) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM namensperre WHERE bis > ?`, jetzt).Scan(&n)
	return n, err
}

// Block ist ein Konten-Block.
type Block struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Ablauf string `json:"ablauf"`
	// Sperre: ab dann werden alle Konten des Blocks gelöscht.
	Sperre   int64 `json:"sperre"`
	Erstellt int64 `json:"erstellt"`
	Konten   int   `json:"konten"`
}

// Bloecke liefert alle Blöcke mit Kontenzahl.
func (r *Register) Bloecke(ctx context.Context) ([]Block, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT b.id, b.name, b.ablauf, b.sperre, b.erstellt, (SELECT count(*) FROM konto k WHERE k.block_id = b.id)
		FROM block b ORDER BY b.erstellt DESC, b.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Block{}
	for rows.Next() {
		var b Block
		if err := rows.Scan(&b.ID, &b.Name, &b.Ablauf, &b.Sperre, &b.Erstellt, &b.Konten); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// BlockNach liefert einen Block.
func (r *Register) BlockNach(ctx context.Context, id int64) (Block, error) {
	var b Block
	err := r.db.QueryRowContext(ctx, `SELECT b.id, b.name, b.ablauf, b.sperre, b.erstellt, (SELECT count(*) FROM konto k WHERE k.block_id = b.id)
		FROM block b WHERE b.id = ?`, id).Scan(&b.ID, &b.Name, &b.Ablauf, &b.Sperre, &b.Erstellt, &b.Konten)
	return b, err
}

// BlockAnlegen legt einen leeren Block an.
func (r *Register) BlockAnlegen(ctx context.Context, name, ablauf string, sperre, jetzt int64) (int64, error) {
	res, err := r.db.ExecContext(ctx, `INSERT INTO block (name, ablauf, sperre, erstellt) VALUES (?, ?, ?, ?)`, name, ablauf, sperre, jetzt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// BlockAblaufSetzen verlängert oder verkürzt einen Block.
func (r *Register) BlockAblaufSetzen(ctx context.Context, id int64, ablauf string, sperre int64) error {
	_, err := r.db.ExecContext(ctx, `UPDATE block SET ablauf = ?, sperre = ? WHERE id = ?`, ablauf, sperre, id)
	return err
}

// BlockKonten liefert die Namen der Konten eines Blocks.
func (r *Register) BlockKonten(ctx context.Context, id int64) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT name FROM konto WHERE block_id = ? ORDER BY name`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// BlockEntfernen entfernt einen Block ohne Konten.
func (r *Register) BlockEntfernen(ctx context.Context, id int64) error {
	var n int
	if err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM konto WHERE block_id = ?`, id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return errors.New("Block hat noch Konten")
	}
	_, err := r.db.ExecContext(ctx, `DELETE FROM block WHERE id = ?`, id)
	return err
}

// AbgelaufeneBloecke sind Blöcke, deren Sperre erreicht ist.
func (r *Register) AbgelaufeneBloecke(ctx context.Context, jetzt int64) ([]int64, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id FROM block WHERE sperre <= ?`, jetzt)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// PIN ist die PIN der öffentlichen Seite (ohne Prüfwert).
type PIN struct {
	Gesetzt      int64  `json:"gesetzt"`
	GueltigBis   int64  `json:"gueltig_bis"`
	MaxKonten    int    `json:"max_konten"`
	Konten       int    `json:"konten"`
	Fehlversuche int    `json:"fehlversuche"`
	Aktiv        bool   `json:"aktiv"`
	Grund        string `json:"grund,omitempty"`
}

// Offen meldet, ob die PIN-Seite Konten anlegen kann.
func (p PIN) Offen(jetzt int64) bool {
	return p.Aktiv && jetzt < p.GueltigBis && p.Konten < p.MaxKonten
}

// PINLesen liefert die PIN (ok=false: nie gesetzt) und ihren Prüfwert.
func (r *Register) PINLesen(ctx context.Context) (PIN, string, bool, error) {
	var p PIN
	var pw string
	var aktiv int
	err := r.db.QueryRowContext(ctx, `SELECT pruefwert, gesetzt, gueltig_bis, max_konten, konten, fehlversuche, aktiv, grund FROM pin WHERE id = 1`).
		Scan(&pw, &p.Gesetzt, &p.GueltigBis, &p.MaxKonten, &p.Konten, &p.Fehlversuche, &aktiv, &p.Grund)
	if errors.Is(err, sql.ErrNoRows) {
		return PIN{}, "", false, nil
	}
	p.Aktiv = aktiv == 1
	return p, pw, err == nil, err
}

// PINSetzen ersetzt die PIN (alle Zähler beginnen neu, auch der je Stunde).
func (r *Register) PINSetzen(ctx context.Context, pruefwert string, jetzt, gueltigBis int64, maxKonten int) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO pin (id, pruefwert, gesetzt, gueltig_bis, max_konten, konten, fehlversuche, aktiv, grund)
		VALUES (1, ?, ?, ?, ?, 0, 0, 1, '') ON CONFLICT(id) DO UPDATE SET pruefwert = excluded.pruefwert, gesetzt = excluded.gesetzt,
		gueltig_bis = excluded.gueltig_bis, max_konten = excluded.max_konten, konten = 0, fehlversuche = 0, aktiv = 1, grund = ''`,
		pruefwert, jetzt, gueltigBis, maxKonten); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM pin_stunde`); err != nil {
		return err
	}
	return tx.Commit()
}

// PINSchliessen deaktiviert die PIN mit Grund.
func (r *Register) PINSchliessen(ctx context.Context, grund string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE pin SET aktiv = 0, grund = ? WHERE id = 1`, grund)
	return err
}

// VersuchBuchen zählt einen Versuch als Fehlversuch, bevor die PIN geprüft
// wird, und liefert die Gesamtzahl seit dem Setzen der PIN. ok ist false, wenn
// in dieser Stunde schon jeStunde Fehlversuche gebucht sind; dann ist nichts
// gezählt. Prüfung und Zählung sind eine Anweisung, gleichzeitige Anfragen
// überschreiten die Grenze also nicht.
func (r *Register) VersuchBuchen(ctx context.Context, jetzt int64, jeStunde int) (gesamt int, ok bool, err error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO pin_stunde (stunde, fehl) VALUES (?, 1) ON CONFLICT(stunde) DO UPDATE SET fehl = fehl + 1 WHERE fehl < ?`, jetzt/3600, jeStunde)
	if err != nil {
		return 0, false, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return 0, false, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM pin_stunde WHERE stunde < ?`, jetzt/3600-48); err != nil {
		return 0, false, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE pin SET fehlversuche = fehlversuche + 1 WHERE id = 1`); err != nil {
		return 0, false, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT fehlversuche FROM pin WHERE id = 1`).Scan(&gesamt); err != nil {
		return 0, false, err
	}
	return gesamt, true, tx.Commit()
}

// VersuchZurueck nimmt eine Buchung zurück (PIN richtig oder nicht geprüft).
// Wurde die PIN inzwischen ersetzt, gibt es nichts zurückzunehmen.
func (r *Register) VersuchZurueck(ctx context.Context, gebucht int64, pruefwert string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE pin SET fehlversuche = max(fehlversuche - 1, 0) WHERE id = 1 AND pruefwert = ?`, pruefwert)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE pin_stunde SET fehl = max(fehl - 1, 0) WHERE stunde = ?`, gebucht/3600); err != nil {
		return err
	}
	return tx.Commit()
}

// PINKontoGezaehlt zählt ein über die PIN angelegtes Konto.
func (r *Register) PINKontoGezaehlt(ctx context.Context, tag string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE pin SET konten = konten + 1 WHERE id = 1`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO pin_tag (tag, neu) VALUES (?, 1) ON CONFLICT(tag) DO UPDATE SET neu = neu + 1`, tag); err != nil {
		return err
	}
	return tx.Commit()
}

// PINTageOffen liefert Tage vor heute mit neuen PIN-Konten, die noch nicht
// gemeldet sind, und markiert sie als gemeldet.
func (r *Register) PINTageOffen(ctx context.Context, heute string) (map[string]int, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT tag, neu FROM pin_tag WHERE gemeldet = 0 AND tag < ?`, heute)
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	for rows.Next() {
		var t string
		var n int
		if err := rows.Scan(&t, &n); err != nil {
			rows.Close()
			return nil, err
		}
		out[t] = n
	}
	rows.Close()
	if _, err := tx.ExecContext(ctx, `UPDATE pin_tag SET gemeldet = 1 WHERE gemeldet = 0 AND tag < ?`, heute); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM pin_tag WHERE tag < ?`, time.Now().AddDate(0, 0, -60).Format("2006-01-02")); err != nil {
		return nil, err
	}
	return out, tx.Commit()
}

// Statistik ist ein Tag der Statistik.
type Statistik struct {
	Tag      string `json:"tag"`
	Einzel   int64  `json:"einzel"`
	Gruppe   int64  `json:"gruppe"`
	Aktiv    int64  `json:"aktiv"`
	Konten   int64  `json:"konten"`
	Uploads  int64  `json:"uploads"`
	Belegung int64  `json:"belegung"`
}

// StatistikSetzen schreibt einen Tag (ersetzt ihn) und entfernt alte Tage.
func (r *Register) StatistikSetzen(ctx context.Context, s Statistik, aeltester string) error {
	if _, err := r.db.ExecContext(ctx, `INSERT INTO statistik (tag, einzel, gruppe, aktiv, konten, uploads, belegung) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(tag) DO UPDATE SET einzel = excluded.einzel, gruppe = excluded.gruppe, aktiv = excluded.aktiv, konten = excluded.konten,
		uploads = excluded.uploads, belegung = excluded.belegung`, s.Tag, s.Einzel, s.Gruppe, s.Aktiv, s.Konten, s.Uploads, s.Belegung); err != nil {
		return err
	}
	_, err := r.db.ExecContext(ctx, `DELETE FROM statistik WHERE tag < ?`, aeltester)
	return err
}

// StatistikLesen liefert die gespeicherten Tage ab aeltester.
func (r *Register) StatistikLesen(ctx context.Context, aeltester string) (map[string]Statistik, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT tag, einzel, gruppe, aktiv, konten, uploads, belegung FROM statistik WHERE tag >= ?`, aeltester)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Statistik{}
	for rows.Next() {
		var s Statistik
		if err := rows.Scan(&s.Tag, &s.Einzel, &s.Gruppe, &s.Aktiv, &s.Konten, &s.Uploads, &s.Belegung); err != nil {
			return nil, err
		}
		out[s.Tag] = s
	}
	return out, rows.Err()
}

// Leeren löscht das ganze Register (Abwahl).
func (r *Register) Leeren(ctx context.Context) error {
	for _, q := range []string{`DELETE FROM konto`, `DELETE FROM block`, `DELETE FROM pin`, `DELETE FROM pin_stunde`, `DELETE FROM pin_tag`, `DELETE FROM statistik`, `DELETE FROM namensperre`} {
		if _, err := r.db.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return nil
}
