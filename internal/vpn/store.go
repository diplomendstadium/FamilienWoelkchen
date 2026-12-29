package vpn

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sqlitex"
)

// Datenhaltung (SPEC.md 8.1, 12.3, 21.1): Geräte, letzte Verbindung,
// stündliche Byte-Summen für 336 Stunden. Keine Endpoint-IPs, keine Ziele.

var migrationen = []string{
	`CREATE TABLE schema_version (version INTEGER NOT NULL);
	CREATE TABLE peer (
		id TEXT PRIMARY KEY CHECK (length(id) = 16),
		name TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 160),
		public_key TEXT NOT NULL UNIQUE CHECK (length(public_key) = 44),
		idx INTEGER NOT NULL UNIQUE CHECK (idx BETWEEN 2 AND 254),
		mode TEXT NOT NULL DEFAULT 'normal' CHECK (mode IN ('normal', 'tor')),
		torrent_frei INTEGER NOT NULL DEFAULT 0 CHECK (torrent_frei IN (0, 1)),
		created_at INTEGER NOT NULL,
		expires_at INTEGER NOT NULL DEFAULT 0,
		revoked_at INTEGER NOT NULL DEFAULT 0,
		last_handshake INTEGER NOT NULL DEFAULT 0
	);
	CREATE TABLE traffic_hour (
		peer_id TEXT NOT NULL REFERENCES peer(id) ON DELETE CASCADE,
		hour_utc INTEGER NOT NULL,
		rx_bytes INTEGER NOT NULL CHECK (rx_bytes >= 0),
		tx_bytes INTEGER NOT NULL CHECK (tx_bytes >= 0),
		quality INTEGER NOT NULL DEFAULT 0 CHECK (quality IN (0, 1)),
		PRIMARY KEY (peer_id, hour_utc)
	) WITHOUT ROWID;
	CREATE TABLE counter_state (
		peer_id TEXT PRIMARY KEY REFERENCES peer(id) ON DELETE CASCADE,
		rx INTEGER NOT NULL, tx INTEGER NOT NULL, measured_at INTEGER NOT NULL
	);
	CREATE TABLE traffic_total_hour (
		hour_utc INTEGER PRIMARY KEY,
		rx_bytes INTEGER NOT NULL, tx_bytes INTEGER NOT NULL
	);
	CREATE TABLE address_quarantine (
		idx INTEGER PRIMARY KEY, until INTEGER NOT NULL, dns_cleared INTEGER NOT NULL DEFAULT 0
	);
	CREATE TABLE setting (key TEXT PRIMARY KEY, value TEXT NOT NULL);`,
}

// Store ist die VPN-Datenbank.
type Store struct {
	DB  *sql.DB
	Now func() time.Time
}

// OeffneStore öffnet und migriert die Datenbank.
func OeffneStore(pfad string) (*Store, error) {
	db, err := sqlitex.Open(pfad)
	if err != nil {
		return nil, err
	}
	if err := sqlitex.Migrate(db, migrationen); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{DB: db, Now: time.Now}, nil
}

// Status eines Geräts.
const (
	StatusAktiv      = "aktiv"
	StatusAbgelaufen = "abgelaufen"
	StatusWiderrufen = "widerrufen"
)

// Geraet ist ein Peer.
type Geraet struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	PublicKey  string `json:"public_key"`
	Index      int    `json:"index"`
	Modus      string `json:"modus"`
	Erstellt   int64  `json:"erstellt"`
	Ablauf     int64  `json:"ablauf"`
	Widerrufen int64  `json:"widerrufen"`
	Handshake  int64  `json:"letzte_verbindung"`
	// TorrentFrei nimmt das Gerät von den Torrent-Protokollregeln aus
	// (Ausnahmeverfahren bei Fehlalarmen, SPEC.md 12.4); die Listen gelten weiter.
	TorrentFrei bool `json:"torrent_frei"`
	// Quantenschutz meldet einen eigenen Zusatzschlüssel (WireGuard-PSK).
	// Geräte aus der Zeit vor v2.10 haben keinen und laufen unverändert weiter.
	Quantenschutz bool `json:"quantenschutz"`
	// psk verlässt den Adapter nur in der Gerätekonfiguration.
	psk string
}

// Status liefert den Zustand zum Zeitpunkt now.
func (g Geraet) Status(now time.Time) string {
	switch {
	case g.Widerrufen != 0:
		return StatusWiderrufen
	case g.Ablauf != 0 && g.Ablauf <= now.Unix():
		return StatusAbgelaufen
	}
	return StatusAktiv
}

const geraetSpalten = `id, name, public_key, idx, mode, created_at, expires_at, revoked_at, last_handshake, torrent_frei`

// Modus anbieter (SPEC.md 12.5): Die Spalte mode kennt nur normal und tor;
// ein Gerät mit Ausgang über den VPN-Anbieter steht dort als tor und trägt
// zusätzlich eine Markierung in setting. So bleibt das Datenbankschema (und
// damit jede ältere Sicherung) unverändert, und ein Programmstand ohne
// Anbieter-Modus (etwa nach einem zurückgenommenen Update) sieht ein solches
// Gerät als Tor-Gerät: nie mit direktem Weg ins Internet.
const geraetAuswahl = `id, name, public_key, idx,
	CASE WHEN mode = 'tor' AND EXISTS (SELECT 1 FROM setting WHERE key = 'anbieter.geraet.' || peer.id) THEN 'anbieter' ELSE mode END,
	created_at, expires_at, revoked_at, last_handshake, torrent_frei,
	COALESCE((SELECT value FROM setting WHERE key = 'psk.' || peer.id), '')`

func anbieterSchluessel(id string) string { return "anbieter.geraet." + id }

// pskSchluessel: Zusatzschlüssel eines Geräts in setting, ohne Schemawechsel;
// er liegt damit in jeder Sicherung neben dem Serverschlüssel.
func pskSchluessel(id string) string { return "psk." + id }

// spaltenModus ist der Wert der Spalte mode zu einem Modus.
func spaltenModus(modus string) string {
	if modus == ModusAnbieter {
		return ModusTor
	}
	return modus
}

func gueltigerModus(modus string) bool {
	return modus == ModusNormal || modus == ModusTor || modus == ModusAnbieter
}

func scanGeraet(sc interface{ Scan(...any) error }) (Geraet, error) {
	var g Geraet
	err := sc.Scan(&g.ID, &g.Name, &g.PublicKey, &g.Index, &g.Modus, &g.Erstellt, &g.Ablauf, &g.Widerrufen, &g.Handshake, &g.TorrentFrei, &g.psk)
	g.Quantenschutz = g.psk != ""
	return g, err
}

// Fehler des Speichers.
var (
	ErrNichtDa       = errors.New("Gerät nicht gefunden")
	ErrVoll          = errors.New("kein Platz für weitere Geräte")
	ErrSchluesselDa  = errors.New("Schlüssel bereits vergeben")
	ErrKeineAdressen = errors.New("keine freie Tunneladresse")
)

// Geraete liefert alle Geräte nach Erstellung.
func (s *Store) Geraete(ctx context.Context) ([]Geraet, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+geraetAuswahl+` FROM peer ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Geraet
	for rows.Next() {
		g, err := scanGeraet(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// Geraet liefert ein Gerät.
func (s *Store) Geraet(ctx context.Context, id string) (Geraet, error) {
	g, err := scanGeraet(s.DB.QueryRowContext(ctx, `SELECT `+geraetAuswahl+` FROM peer WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return g, ErrNichtDa
	}
	return g, err
}

// Aktive liefert die zum Zeitpunkt now freigegebenen Geräte.
func (s *Store) Aktive(ctx context.Context) ([]Geraet, error) {
	alle, err := s.Geraete(ctx)
	if err != nil {
		return nil, err
	}
	now := s.Now()
	var out []Geraet
	for _, g := range alle {
		if g.Status(now) == StatusAktiv {
			out = append(out, g)
		}
	}
	return out, nil
}

// Quarantäne einer freigewordenen Adresse: Sie wird erst wieder vergeben,
// wenn die Zuordnung in Messungen und DNS-Zählern sicher abgeschlossen ist.
const quarantaene = 10 * time.Minute

// Anlegen speichert ein neues Gerät im normalen Modus mit der kleinsten
// freien Adresse.
func (s *Store) Anlegen(ctx context.Context, name, pub string, ablauf int64) (Geraet, error) {
	return s.AnlegenMitModus(ctx, name, pub, ablauf, ModusNormal)
}

// AnlegenMitModus speichert ein neues Gerät im gewählten Modus. Ein Gerät im
// Tor- oder Anbieter-Modus entsteht in derselben Transaktion mit offener
// Umschaltung: Es steht damit in keinem Firewall-Set, bis sein Pfad
// eingerichtet und nachgewiesen ist (SPEC.md 12.1, 12.5, 14), und hat nie
// einen direkten Weg.
func (s *Store) AnlegenMitModus(ctx context.Context, name, pub string, ablauf int64, modus string) (Geraet, error) {
	if !gueltigerModus(modus) {
		return Geraet{}, errors.New("Modus ungültig")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Geraet{}, err
	}
	defer tx.Rollback()
	now := s.Now()
	var aktiv int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM peer WHERE revoked_at = 0 AND (expires_at = 0 OR expires_at > ?)`, now.Unix()).Scan(&aktiv); err != nil {
		return Geraet{}, err
	}
	if aktiv >= MaxGeraete {
		return Geraet{}, ErrVoll
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM peer WHERE public_key = ?`, pub).Scan(&n); err != nil {
		return Geraet{}, err
	}
	if n > 0 {
		return Geraet{}, ErrSchluesselDa
	}
	belegt := map[int]bool{}
	rows, err := tx.QueryContext(ctx, `SELECT idx FROM peer UNION SELECT idx FROM address_quarantine WHERE until > ? OR dns_cleared = 0`, now.Unix())
	if err != nil {
		return Geraet{}, err
	}
	for rows.Next() {
		var i int
		if err := rows.Scan(&i); err != nil {
			rows.Close()
			return Geraet{}, err
		}
		belegt[i] = true
	}
	rows.Close()
	idx := 0
	for i := minIndex; i <= maxIndex; i++ {
		if !belegt[i] {
			idx = i
			break
		}
	}
	if idx == 0 {
		return Geraet{}, ErrKeineAdressen
	}
	g := Geraet{ID: NeueID(), Name: name, PublicKey: pub, Index: idx, Modus: modus, Erstellt: now.Unix(), Ablauf: ablauf}
	if _, err := tx.ExecContext(ctx, `DELETE FROM address_quarantine WHERE idx = ?`, idx); err != nil {
		return Geraet{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO peer (`+geraetSpalten+`) VALUES (?, ?, ?, ?, ?, ?, ?, 0, 0, 0)`,
		g.ID, g.Name, g.PublicKey, g.Index, spaltenModus(g.Modus), g.Erstellt, g.Ablauf); err != nil {
		return Geraet{}, err
	}
	if g.psk, err = NeuerPSK(); err != nil {
		return Geraet{}, err
	}
	g.Quantenschutz = true
	if _, err := tx.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES (?, ?)`, pskSchluessel(g.ID), g.psk); err != nil {
		return Geraet{}, err
	}
	if modus == ModusAnbieter {
		if _, err := tx.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES (?, '1')`, anbieterSchluessel(g.ID)); err != nil {
			return Geraet{}, err
		}
	}
	if modus != ModusNormal {
		if _, err := tx.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES (?, ?)`, umschaltSchluessel(g.ID), modus); err != nil {
			return Geraet{}, err
		}
	}
	return g, tx.Commit()
}

// Widerrufen sperrt ein Gerät dauerhaft.
func (s *Store) Widerrufen(ctx context.Context, id string) (Geraet, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE peer SET revoked_at = ? WHERE id = ? AND revoked_at = 0`, s.Now().Unix(), id)
	if err != nil {
		return Geraet{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := s.Geraet(ctx, id); err != nil {
			return Geraet{}, err
		}
	}
	return s.Geraet(ctx, id)
}

// SetzeAblauf setzt oder entfernt (0) den Ablauf eines nicht widerrufenen Geräts.
func (s *Store) SetzeAblauf(ctx context.Context, id string, ablauf int64) (Geraet, error) {
	g, err := s.Geraet(ctx, id)
	if err != nil {
		return g, err
	}
	if g.Widerrufen != 0 {
		return g, errors.New("Ein widerrufenes Gerät kann nicht verlängert werden.")
	}
	if ablauf != 0 && ablauf <= s.Now().Unix() {
		return g, errors.New("Der neue Ablauf liegt in der Vergangenheit.")
	}
	if err := s.pruefeBudget(ctx, g); err != nil {
		return g, err
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE peer SET expires_at = ? WHERE id = ?`, ablauf, id); err != nil {
		return g, err
	}
	return s.Geraet(ctx, id)
}

// pruefeBudget verhindert, dass ein abgelaufenes Gerät durch Verlängern das
// Budget aktiver Geräte überschreitet.
func (s *Store) pruefeBudget(ctx context.Context, g Geraet) error {
	if g.Status(s.Now()) == StatusAktiv {
		return nil
	}
	var aktiv int
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM peer WHERE revoked_at = 0 AND (expires_at = 0 OR expires_at > ?)`, s.Now().Unix()).Scan(&aktiv); err != nil {
		return err
	}
	if aktiv >= MaxGeraete {
		return ErrVoll
	}
	return nil
}

// Umbenennen ändert den Anzeigenamen.
func (s *Store) Umbenennen(ctx context.Context, id, name string) (Geraet, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE peer SET name = ? WHERE id = ?`, name, id)
	if err != nil {
		return Geraet{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Geraet{}, ErrNichtDa
	}
	return s.Geraet(ctx, id)
}

// SetzeTorrentFrei setzt oder entfernt die Ausnahme von den Torrent-Protokollregeln.
func (s *Store) SetzeTorrentFrei(ctx context.Context, id string, frei bool) (Geraet, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE peer SET torrent_frei = ? WHERE id = ?`, frei, id)
	if err != nil {
		return Geraet{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Geraet{}, ErrNichtDa
	}
	return s.Geraet(ctx, id)
}

// Moduswechsel (SPEC.md 14). Eine offene Umschaltung hält das Gerät aus
// allen Firewall-Sets, bis der neue Pfad eingerichtet und geprüft ist; nach
// einem Fehler bleibt sie offen und das Gerät gesperrt. Gespeichert wird sie
// als Einstellung, damit das Schema (und damit die Sicherung) unverändert bleibt.

func umschaltSchluessel(id string) string { return "umschaltung." + id }

// UmschaltungOffen meldet eine offene Umschaltung.
func (s *Store) UmschaltungOffen(ctx context.Context, id string) bool {
	return s.Einstellung(ctx, umschaltSchluessel(id)) != ""
}

// OffeneUmschaltungen liefert die IDs mit offener Umschaltung.
func (s *Store) OffeneUmschaltungen(ctx context.Context) (map[string]bool, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT key FROM setting WHERE key LIKE 'umschaltung.%'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		out[strings.TrimPrefix(k, "umschaltung.")] = true
	}
	return out, rows.Err()
}

// UmschaltungBeginnen setzt den neuen Modus und öffnet die Umschaltung in
// einer Transaktion.
func (s *Store) UmschaltungBeginnen(ctx context.Context, id, modus string) (Geraet, error) {
	if !gueltigerModus(modus) {
		return Geraet{}, errors.New("Modus ungültig")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Geraet{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE peer SET mode = ? WHERE id = ?`, spaltenModus(modus), id)
	if err != nil {
		return Geraet{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Geraet{}, ErrNichtDa
	}
	if modus == ModusAnbieter {
		_, err = tx.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES (?, '1') ON CONFLICT (key) DO NOTHING`, anbieterSchluessel(id))
	} else {
		_, err = tx.ExecContext(ctx, `DELETE FROM setting WHERE key = ?`, anbieterSchluessel(id))
	}
	if err != nil {
		return Geraet{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`,
		umschaltSchluessel(id), modus); err != nil {
		return Geraet{}, err
	}
	if err := tx.Commit(); err != nil {
		return Geraet{}, err
	}
	return s.Geraet(ctx, id)
}

// UmschaltungBeenden schließt die Umschaltung.
func (s *Store) UmschaltungBeenden(ctx context.Context, id string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM setting WHERE key = ?`, umschaltSchluessel(id))
	return err
}

// Loeschen entfernt ein Gerät mit seiner Statistik (SPEC.md 12.3); die
// Adresse geht in Quarantäne, bis auch die DNS-Zähler entfernt sind.
func (s *Store) Loeschen(ctx context.Context, id string) (Geraet, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Geraet{}, err
	}
	defer tx.Rollback()
	g, err := scanGeraet(tx.QueryRowContext(ctx, `SELECT `+geraetAuswahl+` FROM peer WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return g, ErrNichtDa
	}
	if err != nil {
		return g, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM peer WHERE id = ?`, id); err != nil {
		return g, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM setting WHERE key IN (?, ?, ?)`, umschaltSchluessel(id), anbieterSchluessel(id), pskSchluessel(id)); err != nil {
		return g, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM setting WHERE key >= ? AND key < ?`, onlinePraefix+id+"|", onlinePraefix+id+"}"); err != nil {
		return g, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO address_quarantine (idx, until, dns_cleared) VALUES (?, ?, 0)
		ON CONFLICT (idx) DO UPDATE SET until = excluded.until, dns_cleared = 0`, g.Index, s.Now().Add(quarantaene).Unix()); err != nil {
		return g, err
	}
	return g, tx.Commit()
}

// OffeneDNSBereinigung liefert Indizes, deren DNS-Zähler noch zu entfernen sind.
func (s *Store) OffeneDNSBereinigung(ctx context.Context) ([]int, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT idx FROM address_quarantine WHERE dns_cleared = 0 ORDER BY idx`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int
	for rows.Next() {
		var i int
		if err := rows.Scan(&i); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// DNSBereinigt vermerkt die entfernten DNS-Zähler einer Adresse.
func (s *Store) DNSBereinigt(ctx context.Context, idx int) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE address_quarantine SET dns_cleared = 1 WHERE idx = ?`, idx)
	return err
}

// Einstellung liest einen Wert (leer: nicht gesetzt).
func (s *Store) Einstellung(ctx context.Context, key string) string {
	var v string
	s.DB.QueryRowContext(ctx, `SELECT value FROM setting WHERE key = ?`, key).Scan(&v)
	return v
}

// SetzeEinstellung schreibt einen Wert.
func (s *Store) SetzeEinstellung(ctx context.Context, key, value string) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}
