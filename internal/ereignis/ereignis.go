// Package ereignis speichert ausschließlich typisierte, vorab freigegebene
// Ereignisse (SPEC.md 8.2, 16.3, 21.1): fester Code, Komponente aus einer
// Allowlist, Schwere, erstes und letztes Auftreten, Wiederholungszahl und
// Zustand. Es gibt keine Freitextfelder; unbekannte Codes werden zum
// generischen Code EVENT_UNBEKANNT. Die Oberfläche übersetzt Codes über den
// Katalog in deutsche Erklärungen.
package ereignis

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
)

// Pfade des Betriebsspeichers (Eigentümer root, nur Broker und Root-Befehle schreiben).
const (
	Dir  = betriebdb.Dir
	Path = betriebdb.Path
)

// Schwere eines Ereignisses.
type Schwere string

const (
	Hinweis Schwere = "hinweis"
	Warnung Schwere = "warnung"
	Problem Schwere = "problem"
)

// Komponenten sind die zulässigen Komponentennamen.
var Komponenten = map[string]string{
	"admin":     "Adminoberfläche",
	"mail":      "Mailoberfläche",
	"vpn":       "VPN-Oberfläche",
	"nextcloud": "Nextcloud",
	"system":    "System",
}

// Def beschreibt einen Ereigniscode.
type Def struct {
	Schwere Schwere
	// Sicherheit: Benachrichtigung nicht abschaltbar (SPEC.md 16.4).
	Sicherheit bool
	// NurRoot: nur Root-Befehle dürfen den Code erzeugen, kein Dienst über den Broker.
	NurRoot     bool
	Komponenten []string
	// Params sind die zulässigen Allowlistwerte des Parameters (leer: keiner)
	// mit ihrer Anzeige.
	Params     map[string]string
	Titel      string
	Erklaerung string
	Abhilfe    string
	// Art ist die Benachrichtigungsart (SPEC.md 16.4); leer: keine Mail.
	// Sicherheitsereignisse sind unabhängig von der Art nie abschaltbar.
	Art string
}

// Unbekannt ist der generische sichere Code für nicht freigegebene Meldungen.
const Unbekannt = "EVENT_UNBEKANNT"

// Katalog ist die vollständige Liste der Ereigniscodes dieser Stufe.
var Katalog = map[string]Def{
	"ACCOUNT_EMERGENCY_RESET": {
		Schwere: Warnung, Sicherheit: true, NurRoot: true,
		Komponenten: []string{"admin", "mail", "vpn", "tordateien", "gps", "nextcloud"},
		Titel:       "Zugang mit dem Root-Notfallbefehl zurückgesetzt",
		Erklaerung:  "Jemand mit Root-Rechten auf dem Server hat Passwort, zweiten Faktor, Wiederherstellungscodes und Sitzungen dieses Zugangs zurückgesetzt.",
		Abhilfe:     "Warst du das selbst, ist nichts weiter zu tun. Sonst hat eine fremde Person Root-Zugriff: Server vom Netz nehmen, SSH-Schlüssel prüfen und aus einer Sicherung neu aufsetzen.",
		Art:         "sicherheit",
	},
	"LOGIN_LIMIT_SERVICE": {
		Schwere: Hinweis, Komponenten: []string{"admin", "mail", "vpn", "tordateien", "gps"},
		Titel:      "Viele Anmeldeversuche aus dem Internet",
		Erklaerung: "Die dienstweite Grenze von 30 Anmeldeversuchen je Minute aus dem Internet war erreicht; weitere Versuche wurden kurz zurückgewiesen.",
		Abhilfe:    "Meist ein automatisierter Angriff, der an den Grenzen scheitert. Über den eigenen VPN-Tunnel bleibt die Anmeldung möglich. Ein langes Passwort und TOTP schützen den Zugang.",
	},
	"LOGIN_LIMITER_FULL": {
		Schwere: Hinweis, Komponenten: []string{"admin", "mail", "vpn", "tordateien", "gps"},
		Titel:      "Anmeldeschutz: Adresstabelle voll",
		Erklaerung: "Anmeldeversuche kamen von mehr als 10.000 verschiedenen Adressen. Die ältesten Einträge wurden verdrängt; die dienstweite Grenze gilt weiter.",
		Abhilfe:    "Keine Handlung nötig. Über den VPN-Tunnel bleibt die Anmeldung möglich.",
	},
	"VERWALTUNG_DATENBANK_FEHLER": {
		Schwere: Problem, Komponenten: []string{"admin", "mail", "vpn", "tordateien", "gps"},
		Titel:      "Datenbank der Verwaltung nicht nutzbar",
		Erklaerung: "Die Oberfläche konnte ihre Anmeldedatenbank nicht lesen oder schreiben.",
		Abhilfe:    "Festplattenbelegung im Adminpanel prüfen. Bleibt der Fehler, „sudo familienwoelkchen install“ erneut ausführen.",
	},
	Unbekannt: {
		Schwere: Problem, Komponenten: []string{"admin", "mail", "vpn", "tordateien", "gps", "nextcloud", "system"},
		Titel:      "Nicht zugeordneter Fehler",
		Erklaerung: "Ein Dienst meldete einen Fehler ohne freigegebenen Code. Aus Datenschutzgründen wird sein Text nicht gespeichert.",
		Abhilfe:    "Tritt der Fehler wiederholt auf, mit „sudo familienwoelkchen diagnose DIENST“ die Rohausgabe live ansehen.",
	},
}

func init() {
	for k, v := range katalogS3 {
		Katalog[k] = v
	}
}

var codeRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,63}$`)

// ValidCode prüft die Form eines Codes.
func ValidCode(code string) bool { return codeRe.MatchString(code) }

// Normalize ordnet Code und Komponente der Allowlist zu.
func Normalize(code, comp string) (string, string) {
	code, comp, _ = NormalizeParam(code, comp, "")
	return code, comp
}

// NormalizeParam ordnet Code, Komponente und Parameter der Allowlist zu; ein
// nicht freigegebener Parameter wird verworfen.
func NormalizeParam(code, comp, param string) (string, string, string) {
	if _, ok := Komponenten[comp]; !ok {
		comp = "system"
	}
	d, ok := Katalog[code]
	if !ok || !allowedFor(d, comp) {
		return Unbekannt, comp, ""
	}
	if _, ok := d.Params[param]; !ok {
		param = ""
	}
	return code, comp, param
}

// AllowedFor meldet, ob comp den Code erzeugen darf (ohne Root-Codes).
func AllowedFor(code, comp string) bool {
	d, ok := Katalog[code]
	return ok && !d.NurRoot && allowedFor(d, comp)
}

func allowedFor(d Def, comp string) bool {
	for _, c := range d.Komponenten {
		if c == comp {
			return true
		}
	}
	return false
}

// Grenzen des Speichers (SPEC.md 8.2: 90 Tage, begrenztes Budget).
const (
	Retention = 90 * 24 * time.Hour
	MaxRows   = 5000
	ListMax   = 200
)

// Store ist der Ereignisspeicher.
type Store struct {
	db  *sql.DB
	now func() time.Time
}

// Open öffnet den Speicher.
func Open(path string) (*Store, error) {
	db, err := betriebdb.Open(path)
	if err != nil {
		return nil, err
	}
	return &Store{db: db, now: time.Now}, nil
}

// New nutzt eine bereits geöffnete Betriebsdatenbank.
func New(db *sql.DB, now func() time.Time) *Store {
	if now == nil {
		now = time.Now
	}
	return &Store{db: db, now: now}
}

// DB liefert die Betriebsdatenbank (für weitere Betriebsspeicher).
func (s *Store) DB() *sql.DB { return s.db }

// SetNow ersetzt die Uhr (nur Tests).
func (s *Store) SetNow(f func() time.Time) { s.now = f }

// Close schließt den Speicher.
func (s *Store) Close() error { return s.db.Close() }

// Record vermerkt ein Auftreten. Ein offenes Ereignis gleichen Codes und
// gleicher Komponente wird zusammengefasst.
func (s *Store) Record(ctx context.Context, code, comp string) error {
	_, err := s.RecordParam(ctx, code, comp, "")
	return err
}

// RecordParam vermerkt ein Auftreten mit Allowlist-Parameter und meldet, ob
// das Ereignis neu geöffnet wurde (kein offenes gleiches Ereignis bestand).
func (s *Store) RecordParam(ctx context.Context, code, comp, param string) (bool, error) {
	code, comp, param = NormalizeParam(code, comp, param)
	d := Katalog[code]
	now := s.now().Unix()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE event SET last_seen = ?, count = count + 1 WHERE code = ? AND component = ? AND param = ? AND resolved_at IS NULL`, now, code, comp, param)
	if err != nil {
		return false, err
	}
	neu := false
	if n, _ := res.RowsAffected(); n == 0 {
		neu = true
		if _, err := tx.ExecContext(ctx, `INSERT INTO event (code, component, param, severity, first_seen, last_seen, count) VALUES (?, ?, ?, ?, ?, ?, 1)`,
			code, comp, param, string(d.Schwere), now, now); err != nil {
			return false, err
		}
	}
	if err := pruneTx(ctx, tx, now); err != nil {
		return false, err
	}
	return neu, tx.Commit()
}

// Resolve markiert offene Ereignisse eines Codes und einer Komponente
// (alle Parameter) als behoben.
func (s *Store) Resolve(ctx context.Context, code, comp string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE event SET resolved_at = ? WHERE code = ? AND component = ? AND resolved_at IS NULL`, s.now().Unix(), code, comp)
	return err
}

// ResolveParam markiert genau ein offenes Ereignis als behoben und meldet,
// ob eines offen war.
func (s *Store) ResolveParam(ctx context.Context, code, comp, param string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE event SET resolved_at = ? WHERE code = ? AND component = ? AND param = ? AND resolved_at IS NULL`, s.now().Unix(), code, comp, param)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// Offen meldet die offenen Ereignisse eines Codes (alle Komponenten/Parameter).
func (s *Store) Offen(ctx context.Context, code string) ([]Row, error) {
	return s.query(ctx, `SELECT code, component, param, severity, first_seen, last_seen, count, 0 FROM event
		WHERE code = ? AND resolved_at IS NULL ORDER BY last_seen DESC LIMIT ?`, code, ListMax)
}

func pruneTx(ctx context.Context, tx *sql.Tx, now int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM event WHERE last_seen < ?`, now-int64(Retention/time.Second)); err != nil {
		return err
	}
	// Budget: bei Überschreitung zuerst die ältesten behobenen, dann die ältesten Einträge.
	_, err := tx.ExecContext(ctx, `DELETE FROM event WHERE id IN (SELECT id FROM event ORDER BY resolved_at IS NULL, last_seen LIMIT max(0, (SELECT count(*) FROM event) - ?))`, MaxRows)
	return err
}

// Row ist ein gespeichertes Ereignis.
type Row struct {
	Code       string  `json:"code"`
	Komponente string  `json:"komponente"`
	Param      string  `json:"param,omitempty"`
	Schwere    Schwere `json:"schwere"`
	Erstes     int64   `json:"erstes"`
	Letztes    int64   `json:"letztes"`
	Anzahl     int64   `json:"anzahl"`
	Behoben    int64   `json:"behoben,omitempty"`
}

// List liefert höchstens ListMax Ereignisse der letzten 90 Tage, neueste zuerst.
func (s *Store) List(ctx context.Context) ([]Row, error) {
	return s.query(ctx, `SELECT code, component, param, severity, first_seen, last_seen, count, COALESCE(resolved_at, 0)
		FROM event WHERE last_seen >= ? ORDER BY last_seen DESC LIMIT ?`, s.now().Add(-Retention).Unix(), ListMax)
}

// Seit liefert Ereignisse, die seit t aufgetreten sind (für Benachrichtigungen).
func (s *Store) Seit(ctx context.Context, t int64) ([]Row, error) {
	return s.query(ctx, `SELECT code, component, param, severity, first_seen, last_seen, count, COALESCE(resolved_at, 0)
		FROM event WHERE last_seen >= ? ORDER BY last_seen DESC LIMIT ?`, t, ListMax)
}

func (s *Store) query(ctx context.Context, q string, args ...any) ([]Row, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Row{}
	for rows.Next() {
		var r Row
		if err := rows.Scan(&r.Code, &r.Komponente, &r.Param, &r.Schwere, &r.Erstes, &r.Letztes, &r.Anzahl, &r.Behoben); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ErrNichtErlaubt meldet einen Code, den die Komponente nicht erzeugen darf.
var ErrNichtErlaubt = errors.New("Ereigniscode für diese Komponente nicht erlaubt")
