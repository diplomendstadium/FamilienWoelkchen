package dnsfilter

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sqlitex"
)

// Kennzahlen (SPEC.md 13.3): je Gerät (Tunneladresse) und insgesamt
// eingegangene, lokal gesperrte, aus dem Cache beantwortete, weitergeleitete
// und fehlerhafte Anfragen; je Rang weitergegebene Versuche. Keine Namen,
// keine Zeitpunkte einzelner Anfragen, keine öffentlichen Adressen.

// Ereignis ist ein typisiertes Zählerereignis.
type Ereignis int

const (
	Eingegangen Ereignis = iota
	Gesperrt
	AusCache
	Weitergeleitet
	Fehler
	anzahl
)

// Zaehler hält die Summen seit der letzten Speicherung im RAM.
type Zaehler struct {
	mu       sync.Mutex
	adresse  map[netip.Addr]*[anzahl]int64
	versuche map[int]*[2]int64
	// listen: je Liste [beteiligt, allein verantwortlich] (SPEC.md 13.3).
	listen map[string]*[2]int64
}

// NeuerZaehler erzeugt leere Zähler.
func NeuerZaehler() *Zaehler {
	return &Zaehler{adresse: map[netip.Addr]*[anzahl]int64{}, versuche: map[int]*[2]int64{}, listen: map[string]*[2]int64{}}
}

// Listen vermerkt eine Sperre für die Listen der Maske m (Bit i = ids[i]):
// jede ist beteiligt, eine einzelne zusätzlich allein verantwortlich.
func (z *Zaehler) Listen(ids []string, m uint16) {
	if m == 0 {
		return
	}
	allein := m&(m-1) == 0
	z.mu.Lock()
	defer z.mu.Unlock()
	for i, id := range ids {
		if m&(1<<i) == 0 {
			continue
		}
		w := z.listen[id]
		if w == nil {
			w = new([2]int64)
			z.listen[id] = w
		}
		w[0]++
		if allein {
			w[1]++
		}
	}
}

// Zaehle vermerkt ein Ereignis für eine Tunneladresse.
func (z *Zaehler) Zaehle(a netip.Addr, e Ereignis) {
	z.mu.Lock()
	defer z.mu.Unlock()
	w := z.adresse[a]
	if w == nil {
		w = new([anzahl]int64)
		z.adresse[a] = w
	}
	w[e]++
}

// Versuch vermerkt einen weitergegebenen Versuch eines Rangs.
func (z *Zaehler) Versuch(rang int, ok bool) {
	z.mu.Lock()
	defer z.mu.Unlock()
	w := z.versuche[rang]
	if w == nil {
		w = new([2]int64)
		z.versuche[rang] = w
	}
	w[0]++
	if ok {
		w[1]++
	}
}

// entnommen sind die Summen eines Speicherlaufs.
type entnommen struct {
	a map[netip.Addr]*[anzahl]int64
	v map[int]*[2]int64
	l map[string]*[2]int64
}

func (z *Zaehler) entnehmen() entnommen {
	z.mu.Lock()
	defer z.mu.Unlock()
	e := entnommen{z.adresse, z.versuche, z.listen}
	z.adresse, z.versuche, z.listen = map[netip.Addr]*[anzahl]int64{}, map[int]*[2]int64{}, map[string]*[2]int64{}
	return e
}

func (z *Zaehler) zurueck(e entnommen) {
	a, v := e.a, e.v
	z.mu.Lock()
	defer z.mu.Unlock()
	for k, w := range e.l {
		x := z.listen[k]
		if x == nil {
			x = new([2]int64)
			z.listen[k] = x
		}
		x[0] += w[0]
		x[1] += w[1]
	}
	for k, w := range a {
		x := z.adresse[k]
		if x == nil {
			x = new([anzahl]int64)
			z.adresse[k] = x
		}
		for i := range w {
			x[i] += w[i]
		}
	}
	for k, w := range v {
		x := z.versuche[k]
		if x == nil {
			x = new([2]int64)
			z.versuche[k] = x
		}
		x[0] += w[0]
		x[1] += w[1]
	}
}

// Aufbewahrung (SPEC.md 8.1): Summen 14 Tage, Resolveranzeige 24 Stunden.
const (
	StatistikStunden = 14 * 24
	ResolverStunden  = 24
)

var migrationen = []string{
	`CREATE TABLE schema_version (version INTEGER NOT NULL);
	CREATE TABLE dns_bucket (
		addr TEXT NOT NULL, hour_utc INTEGER NOT NULL,
		eingang INTEGER NOT NULL, gesperrt INTEGER NOT NULL, cache INTEGER NOT NULL,
		weitergeleitet INTEGER NOT NULL, fehler INTEGER NOT NULL,
		PRIMARY KEY (addr, hour_utc)
	) WITHOUT ROWID;
	CREATE TABLE resolver_bucket (
		rang INTEGER NOT NULL, hour_utc INTEGER NOT NULL,
		versuche INTEGER NOT NULL, erfolge INTEGER NOT NULL,
		PRIMARY KEY (rang, hour_utc)
	) WITHOUT ROWID;
	CREATE TABLE luecke (hour_utc INTEGER PRIMARY KEY);
	CREATE TABLE filter_source (
		id TEXT PRIMARY KEY, pos INTEGER NOT NULL, url TEXT NOT NULL, titel TEXT NOT NULL,
		lizenz TEXT NOT NULL, standard INTEGER NOT NULL, aktiv INTEGER NOT NULL
	);
	CREATE TABLE filter_state (
		id TEXT PRIMARY KEY REFERENCES filter_source(id) ON DELETE CASCADE,
		letzter_versuch INTEGER NOT NULL DEFAULT 0, letzter_erfolg INTEGER NOT NULL DEFAULT 0,
		inhalt_geaendert INTEGER NOT NULL DEFAULT 0, sha256 TEXT NOT NULL DEFAULT '',
		eintraege INTEGER NOT NULL DEFAULT 0, zeilen INTEGER NOT NULL DEFAULT 0,
		verworfen INTEGER NOT NULL DEFAULT 0, bytes INTEGER NOT NULL DEFAULT 0,
		fehler TEXT NOT NULL DEFAULT ''
	);
	CREATE TABLE resolver (rang INTEGER PRIMARY KEY CHECK (rang BETWEEN 1 AND 3), url TEXT NOT NULL, bootstrap TEXT NOT NULL);
	CREATE TABLE setting (key TEXT PRIMARY KEY, value TEXT NOT NULL);`,
}

// Speicher ist die Datenbank des DNS-Filters.
type Speicher struct {
	DB  *sql.DB
	Now func() time.Time
}

// OeffneSpeicher öffnet und migriert die Datenbank; leere Tabellen erhalten
// Standardquellen und -resolver.
func OeffneSpeicher(pfad string, filterInitial bool) (*Speicher, error) {
	db, err := sqlitex.Open(pfad)
	if err != nil {
		return nil, err
	}
	if err := sqlitex.Migrate(db, migrationen); err != nil {
		db.Close()
		return nil, err
	}
	s := &Speicher{DB: db, Now: time.Now}
	if err := s.grundstand(filterInitial); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Speicher) grundstand(filterInitial bool) error {
	ctx := context.Background()
	if s.Einstellung(ctx, "initialisiert") == "1" {
		return s.standardNachtragen(ctx)
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for i, q := range Standardquellen {
		if _, err := tx.Exec(`INSERT INTO filter_source (id, pos, url, titel, lizenz, standard, aktiv) VALUES (?, ?, ?, ?, ?, 1, 1)`,
			q.ID, i, q.URL, q.Titel, q.Lizenz); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO filter_state (id) VALUES (?)`, q.ID); err != nil {
			return err
		}
	}
	for _, r := range Standardresolver {
		b, _ := json.Marshal(r.Bootstrap)
		if _, err := tx.Exec(`INSERT INTO resolver (rang, url, bootstrap) VALUES (?, ?, ?)`, r.Rang, r.URL, string(b)); err != nil {
			return err
		}
	}
	an := "0"
	if filterInitial {
		an = "1"
	}
	for k, v := range map[string]string{"filter_aktiv": an, "initialisiert": "1", "standardstand": strconv.Itoa(len(Standardquellen))} {
		if _, err := tx.Exec(`INSERT INTO setting (key, value) VALUES (?, ?)`, k, v); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// standardNachtragen ergänzt Standardlisten, die nach der Einrichtung der
// Instanz hinzugekommen sind, genau einmal und aktiv (SPEC.md 13.1). Der Wert
// „standardstand“ merkt sich, wie viele Standardlisten die Instanz kennt; ohne
// ihn stammt sie aus der Zeit vor v1.4 und kennt L1–L7. Eine bereits
// vorhandene ID bleibt unverändert; entfernt der Betreiber eine nachgetragene
// Liste, kommt sie nicht wieder.
func (s *Speicher) standardNachtragen(ctx context.Context) error {
	stand := StandardVorV14
	if v := s.Einstellung(ctx, "standardstand"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return fmt.Errorf("standardstand %q ungültig", v)
		}
		stand = n
	}
	if stand >= len(Standardquellen) {
		return nil
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var pos int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(pos), -1) + 1 FROM filter_source`).Scan(&pos); err != nil {
		return err
	}
	for _, q := range Standardquellen[stand:] {
		res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO filter_source (id, pos, url, titel, lizenz, standard, aktiv) VALUES (?, ?, ?, ?, ?, 1, 1)`,
			q.ID, pos, q.URL, q.Titel, q.Lizenz)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 1 {
			pos++
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO filter_state (id) VALUES (?)`, q.ID); err != nil {
				return err
			}
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES ('standardstand', ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, strconv.Itoa(len(Standardquellen))); err != nil {
		return err
	}
	return tx.Commit()
}

// Einstellung liest einen Wert.
func (s *Speicher) Einstellung(ctx context.Context, key string) string {
	var v string
	s.DB.QueryRowContext(ctx, `SELECT value FROM setting WHERE key = ?`, key).Scan(&v)
	return v
}

// SetzeEinstellung schreibt einen Wert.
func (s *Speicher) SetzeEinstellung(ctx context.Context, key, value string) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func stunde(t time.Time) int64 { return t.Unix() / 3600 }

// Speichern schreibt die Summen seit dem letzten Aufruf transaktional; bei
// einem Fehler bleiben sie im RAM.
func (s *Speicher) Speichern(ctx context.Context, z *Zaehler) error {
	e := z.entnehmen()
	if err := s.speichern(ctx, e); err != nil {
		z.zurueck(e)
		return err
	}
	return nil
}

// Stundensummen je Liste liegen ohne Schemawechsel in der Tabelle setting
// unter „liste|ID|STUNDE“ mit dem Wert „beteiligt,allein“ (SPEC.md 13.3).
const listePraefix = "liste|"

func listeSchluessel(id string, h int64) string {
	return listePraefix + id + "|" + strconv.FormatInt(h, 10)
}

func (s *Speicher) speichern(ctx context.Context, e entnommen) error {
	a, v := e.a, e.v
	now := s.Now()
	h := stunde(now)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for addr, w := range a {
		if _, err := tx.ExecContext(ctx, `INSERT INTO dns_bucket (addr, hour_utc, eingang, gesperrt, cache, weitergeleitet, fehler)
			VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT (addr, hour_utc) DO UPDATE SET eingang = eingang + excluded.eingang,
			gesperrt = gesperrt + excluded.gesperrt, cache = cache + excluded.cache,
			weitergeleitet = weitergeleitet + excluded.weitergeleitet, fehler = fehler + excluded.fehler`,
			addr.String(), h, w[Eingegangen], w[Gesperrt], w[AusCache], w[Weitergeleitet], w[Fehler]); err != nil {
			return err
		}
	}
	for id, w := range e.l {
		var alt string
		k := listeSchluessel(id, h)
		if err := tx.QueryRowContext(ctx, `SELECT value FROM setting WHERE key = ?`, k).Scan(&alt); err != nil && err != sql.ErrNoRows {
			return err
		}
		b, al := listeWert(alt)
		if _, err := tx.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`,
			k, fmt.Sprintf("%d,%d", b+w[0], al+w[1])); err != nil {
			return err
		}
	}
	// Ältere Stunden je Liste entfallen (rtrim entfernt die Stundenzahl;
	// IDs enden vor dem letzten „|“).
	if _, err := tx.ExecContext(ctx, `DELETE FROM setting WHERE key >= ? AND key < ?
		AND CAST(substr(key, length(rtrim(key, '0123456789')) + 1) AS INTEGER) <= ?`, listePraefix, "liste}", h-StatistikStunden); err != nil {
		return err
	}
	for rang, w := range v {
		if _, err := tx.ExecContext(ctx, `INSERT INTO resolver_bucket (rang, hour_utc, versuche, erfolge) VALUES (?, ?, ?, ?)
			ON CONFLICT (rang, hour_utc) DO UPDATE SET versuche = versuche + excluded.versuche, erfolge = erfolge + excluded.erfolge`,
			rang, h, w[0], w[1]); err != nil {
			return err
		}
	}
	for _, q := range []struct {
		sql string
		ab  int64
	}{
		{`DELETE FROM dns_bucket WHERE hour_utc <= ?`, h - StatistikStunden},
		{`DELETE FROM luecke WHERE hour_utc <= ?`, h - StatistikStunden},
		{`DELETE FROM resolver_bucket WHERE hour_utc <= ?`, h - ResolverStunden},
	} {
		if _, err := tx.ExecContext(ctx, q.sql, q.ab); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES ('gespeichert', ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, now.Unix()); err != nil {
		return err
	}
	return tx.Commit()
}

// StartVermerken markiert eine Lücke, wenn der vorige Lauf nicht sauber
// geendet hat (verlorene letzte Messminute, SPEC.md 13.3).
func (s *Speicher) StartVermerken(ctx context.Context) error {
	if s.Einstellung(ctx, "sauber") == "0" {
		var g int64
		s.DB.QueryRowContext(ctx, `SELECT CAST(value AS INTEGER) FROM setting WHERE key = 'gespeichert'`).Scan(&g)
		h := stunde(s.Now())
		if g > 0 {
			h = g / 3600
		}
		if _, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO luecke (hour_utc) VALUES (?)`, h); err != nil {
			return err
		}
	}
	return s.SetzeEinstellung(ctx, "sauber", "0")
}

// EndeVermerken markiert ein sauberes Ende nach der letzten Speicherung.
func (s *Speicher) EndeVermerken(ctx context.Context) error {
	return s.SetzeEinstellung(ctx, "sauber", "1")
}

// AdressenEntfernen löscht die Summen früherer Geräteadressen.
func (s *Speicher) AdressenEntfernen(ctx context.Context, adressen []netip.Addr) error {
	for _, a := range adressen {
		if _, err := s.DB.ExecContext(ctx, `DELETE FROM dns_bucket WHERE addr = ?`, a.String()); err != nil {
			return err
		}
	}
	return nil
}

// Summen sind Kennzahlen eines Zeitraums.
type Summen struct {
	Eingang        int64 `json:"eingang"`
	Gesperrt       int64 `json:"gesperrt"`
	Cache          int64 `json:"cache"`
	Weitergeleitet int64 `json:"weitergeleitet"`
	Fehler         int64 `json:"fehler"`
}

// Sperrquote = gesperrt / eingegangen; ok=false bei Nenner null.
func (s Summen) Sperrquote() (float64, bool) {
	if s.Eingang == 0 {
		return 0, false
	}
	return float64(s.Gesperrt) / float64(s.Eingang), true
}

// Cachequote = Cacheantworten / erlaubte Anfragen; ok=false bei Nenner null.
func (s Summen) Cachequote() (float64, bool) {
	erlaubt := s.Eingang - s.Gesperrt
	if erlaubt <= 0 {
		return 0, false
	}
	return float64(s.Cache) / float64(erlaubt), true
}

func (s *Summen) add(o Summen) {
	s.Eingang += o.Eingang
	s.Gesperrt += o.Gesperrt
	s.Cache += o.Cache
	s.Weitergeleitet += o.Weitergeleitet
	s.Fehler += o.Fehler
}

// Statistik sind die gespeicherten Kennzahlen.
type Statistik struct {
	Gesamt24  Summen            `json:"gesamt24"`
	Gesamt14  Summen            `json:"gesamt14"`
	Adresse24 map[string]Summen `json:"adresse24"`
	Adresse14 map[string]Summen `json:"adresse14"`
	Luecken   []int64           `json:"luecken"`
	// Versuche je Rang in den letzten 24 Stunden: [versuche, erfolge].
	Versuche    map[int][2]int64 `json:"versuche"`
	Gespeichert int64            `json:"gespeichert"`
	// Stunden sind die Summen aller Geräte je Stunde der letzten 14 Tage
	// (eingegangen, gesperrt, aus dem Zwischenspeicher), älteste zuerst, die
	// laufende zuletzt; StundenAb ist der Beginn der ersten (Unixzeit). Für die
	// Schaubilder der Adminseite (SPEC.md 13.3).
	Stunden   [][3]int64 `json:"stunden"`
	StundenAb int64      `json:"stunden_ab"`
	// Sperren je Liste (ID) der letzten 24 Stunden und 14 Tage, über alle
	// Geräte (SPEC.md 13.3).
	Listen24 map[string]ListenSperren `json:"listen24"`
	Listen14 map[string]ListenSperren `json:"listen14"`
}

// LiesStatistik liest die Summen der letzten 24 Stunden und 14 Tage.
func (s *Speicher) LiesStatistik(ctx context.Context) (Statistik, error) {
	h := stunde(s.Now())
	st := Statistik{Adresse24: map[string]Summen{}, Adresse14: map[string]Summen{}, Versuche: map[int][2]int64{},
		Stunden: make([][3]int64, StatistikStunden), StundenAb: (h - StatistikStunden + 1) * 3600,
		Listen24: map[string]ListenSperren{}, Listen14: map[string]ListenSperren{}}
	rows, err := s.DB.QueryContext(ctx, `SELECT addr, hour_utc, eingang, gesperrt, cache, weitergeleitet, fehler FROM dns_bucket WHERE hour_utc > ?`, h-StatistikStunden)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		var a string
		var hh int64
		var w Summen
		if err := rows.Scan(&a, &hh, &w.Eingang, &w.Gesperrt, &w.Cache, &w.Weitergeleitet, &w.Fehler); err != nil {
			rows.Close()
			return st, err
		}
		x := st.Adresse14[a]
		x.add(w)
		st.Adresse14[a] = x
		st.Gesamt14.add(w)
		if i := hh - (h - StatistikStunden + 1); i >= 0 && i < StatistikStunden {
			st.Stunden[i][0] += w.Eingang
			st.Stunden[i][1] += w.Gesperrt
			st.Stunden[i][2] += w.Cache
		}
		if hh > h-24 {
			y := st.Adresse24[a]
			y.add(w)
			st.Adresse24[a] = y
			st.Gesamt24.add(w)
		}
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT rang, sum(versuche), sum(erfolge) FROM resolver_bucket WHERE hour_utc > ? GROUP BY rang`, h-ResolverStunden)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		var r int
		var v [2]int64
		if err := rows.Scan(&r, &v[0], &v[1]); err != nil {
			rows.Close()
			return st, err
		}
		st.Versuche[r] = v
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT hour_utc FROM luecke ORDER BY hour_utc`)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		var l int64
		rows.Scan(&l)
		st.Luecken = append(st.Luecken, l*3600)
	}
	rows.Close()
	s.DB.QueryRowContext(ctx, `SELECT CAST(value AS INTEGER) FROM setting WHERE key = 'gespeichert'`).Scan(&st.Gespeichert)
	return st, s.listenStatistik(ctx, &st, h)
}

// Quellen liefert die konfigurierten Listen in Reihenfolge.
func (s *Speicher) Quellen(ctx context.Context) ([]Quelle, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, url, titel, lizenz, standard, aktiv FROM filter_source ORDER BY pos, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Quelle
	for rows.Next() {
		var q Quelle
		if err := rows.Scan(&q.ID, &q.URL, &q.Titel, &q.Lizenz, &q.Standard, &q.Aktiv); err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

// Stand ist der Abrufzustand einer Liste.
type Stand struct {
	LetzterVersuch  int64  `json:"letzter_versuch"`
	LetzterErfolg   int64  `json:"letzter_erfolg"`
	InhaltGeaendert int64  `json:"inhalt_geaendert"`
	SHA256          string `json:"-"`
	Eintraege       int    `json:"eintraege"`
	Zeilen          int    `json:"zeilen"`
	Verworfen       int    `json:"verworfen"`
	Bytes           int64  `json:"bytes"`
	Fehler          string `json:"fehler"`
}

// Stand liest den Abrufzustand einer Liste.
func (s *Speicher) Stand(ctx context.Context, id string) (Stand, error) {
	var st Stand
	err := s.DB.QueryRowContext(ctx, `SELECT letzter_versuch, letzter_erfolg, inhalt_geaendert, sha256, eintraege, zeilen, verworfen, bytes, fehler
		FROM filter_state WHERE id = ?`, id).Scan(&st.LetzterVersuch, &st.LetzterErfolg, &st.InhaltGeaendert, &st.SHA256,
		&st.Eintraege, &st.Zeilen, &st.Verworfen, &st.Bytes, &st.Fehler)
	return st, err
}

// SetzeStand schreibt den Abrufzustand.
func (s *Speicher) SetzeStand(ctx context.Context, id string, st Stand) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO filter_state (id, letzter_versuch, letzter_erfolg, inhalt_geaendert, sha256, eintraege, zeilen, verworfen, bytes, fehler)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (id) DO UPDATE SET letzter_versuch = excluded.letzter_versuch,
		letzter_erfolg = excluded.letzter_erfolg, inhalt_geaendert = excluded.inhalt_geaendert, sha256 = excluded.sha256,
		eintraege = excluded.eintraege, zeilen = excluded.zeilen, verworfen = excluded.verworfen, bytes = excluded.bytes, fehler = excluded.fehler`,
		id, st.LetzterVersuch, st.LetzterErfolg, st.InhaltGeaendert, st.SHA256, st.Eintraege, st.Zeilen, st.Verworfen, st.Bytes, st.Fehler)
	return err
}

// Resolverliste liefert die Resolver nach Rang.
func (s *Speicher) Resolverliste(ctx context.Context) ([]Resolver, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT rang, url, bootstrap FROM resolver ORDER BY rang`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Resolver
	for rows.Next() {
		var r Resolver
		var b string
		if err := rows.Scan(&r.Rang, &r.URL, &b); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(b), &r.Bootstrap); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rang < out[j].Rang })
	return out, rows.Err()
}

func listeWert(v string) (beteiligt, allein int64) {
	a, b, ok := strings.Cut(v, ",")
	if !ok {
		return 0, 0
	}
	x, e1 := strconv.ParseInt(a, 10, 64)
	y, e2 := strconv.ParseInt(b, 10, 64)
	if e1 != nil || e2 != nil || x < 0 || y < 0 {
		return 0, 0
	}
	return x, y
}

// ListenZaehlerEntfernen löscht die Stundensummen einer entfernten Liste.
func (s *Speicher) ListenZaehlerEntfernen(ctx context.Context, id string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM setting WHERE key >= ? AND key < ?`, listePraefix+id+"|", listePraefix+id+"}")
	return err
}

// ListenSperren sind die Sperren einer Liste: beteiligt (die Liste hätte
// gesperrt) und allein verantwortlich (nur sie hätte gesperrt).
type ListenSperren struct {
	Beteiligt int64 `json:"beteiligt"`
	Allein    int64 `json:"allein"`
}

func (s *Speicher) listenStatistik(ctx context.Context, st *Statistik, h int64) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT key, value FROM setting WHERE key >= ? AND key < ?`, listePraefix, "liste}")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return err
		}
		rest := strings.TrimPrefix(k, listePraefix)
		i := strings.LastIndexByte(rest, '|')
		if i < 0 {
			continue
		}
		hh, err := strconv.ParseInt(rest[i+1:], 10, 64)
		if err != nil || hh <= h-StatistikStunden {
			continue
		}
		id := rest[:i]
		b, a := listeWert(v)
		x := st.Listen14[id]
		x.Beteiligt, x.Allein = x.Beteiligt+b, x.Allein+a
		st.Listen14[id] = x
		if hh > h-24 {
			y := st.Listen24[id]
			y.Beteiligt, y.Allein = y.Beteiligt+b, y.Allein+a
			st.Listen24[id] = y
		}
	}
	return rows.Err()
}
