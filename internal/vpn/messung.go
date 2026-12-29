package vpn

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
)

// Messung der WireGuard-Zähler (SPEC.md 12.3): alle 60 Sekunden letzte
// Verbindung und nichtnegative Byte-Deltas je Gerät, stündlich summiert,
// dazu die Verbindungszeit je Tag (online.go).
// Die öffentliche Endpoint-Adresse wird beim Einlesen verworfen.

// PeerZaehler ist der Stand eines Peers der Schnittstelle.
type PeerZaehler struct {
	PublicKey  string
	AllowedIPs []string
	Handshake  int64
	RX, TX     uint64
	psk        string
}

// ParseDump liest die Ausgabe von „wg show SCHNITTSTELLE dump“. Die erste
// Zeile beschreibt die Schnittstelle (mit privatem Schlüssel; wird nicht
// übernommen), jede weitere einen Peer.
func ParseDump(b []byte) (port int, peers map[string]PeerZaehler, err error) {
	zeilen := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(zeilen) == 0 || zeilen[0] == "" {
		return 0, nil, errors.New("wg-Ausgabe leer")
	}
	kopf := strings.Split(zeilen[0], "\t")
	if len(kopf) != 4 {
		return 0, nil, errors.New("wg-Ausgabe unerwartet")
	}
	port, err = strconv.Atoi(kopf[2])
	if err != nil {
		return 0, nil, errors.New("wg-Ausgabe unerwartet")
	}
	peers = map[string]PeerZaehler{}
	for _, z := range zeilen[1:] {
		f := strings.Split(z, "\t")
		if len(f) != 8 {
			return 0, nil, errors.New("wg-Ausgabe unerwartet")
		}
		hs, e1 := strconv.ParseInt(f[4], 10, 64)
		rx, e2 := strconv.ParseUint(f[5], 10, 64)
		tx, e3 := strconv.ParseUint(f[6], 10, 64)
		if e1 != nil || e2 != nil || e3 != nil {
			return 0, nil, errors.New("wg-Ausgabe unerwartet")
		}
		var ips []string
		if f[3] != "(none)" && f[3] != "" {
			ips = strings.Split(f[3], ",")
		}
		// f[2] ist die Endpoint-Adresse: bewusst nicht übernommen.
		psk := f[1]
		if psk == "(none)" {
			psk = ""
		}
		peers[f[0]] = PeerZaehler{PublicKey: f[0], psk: psk, AllowedIPs: ips, Handshake: hs, RX: rx, TX: tx}
	}
	return port, peers, nil
}

// Grenzen der Deltaberechnung.
const (
	// LueckeAb: liegt die vorige Messung länger zurück, wird die Stunde als
	// ungefähr markiert (ausgebliebene Messungen).
	LueckeAb = 3 * time.Minute
	// maxRate ist die höchste plausible Rate (10 Gbit/s); größere Deltas sind
	// Messfehler und werden verworfen.
	maxRate = 1_250_000_000
	// Aufbewahrung der Stundenwerte je Gerät (SPEC.md 12.3, 8.1).
	Stunden = 336
	// StundenGesamt ist die Aufbewahrung der anonymen Stundensummen aller
	// Geräte: 30 Tage, damit die VPN-Übersicht 28 volle Kalendertage in
	// Europe/Berlin (auch über Sommerzeitwechsel) zeigen kann.
	StundenGesamt = 720
)

// Delta berechnet das nichtnegative Delta zweier Zählerstände. Ein kleinerer
// neuer Stand bedeutet einen Zählerreset (Neustart der Schnittstelle oder neu
// eingetragener Peer); dann zählt der neue Stand ab null, und die verlorene
// Zeit macht den Wert ungefähr.
func Delta(vorher, jetzt uint64, abstand time.Duration) (d uint64, ungefaehr bool) {
	if jetzt >= vorher {
		d = jetzt - vorher
	} else {
		d, ungefaehr = jetzt, true
	}
	if abstand > LueckeAb {
		ungefaehr = true
	}
	sek := abstand.Seconds()
	if sek < 60 {
		sek = 60
	}
	if float64(d) > sek*maxRate {
		return 0, true
	}
	return d, ungefaehr
}

// Stunde liefert die UTC-Stunde (Sekunden/3600) eines Zeitpunkts.
func Stunde(t time.Time) int64 { return t.Unix() / 3600 }

// Messen übernimmt einen Zählerstand der Schnittstelle in die Datenbank.
func (s *Store) Messen(ctx context.Context, peers map[string]PeerZaehler) error {
	now := s.Now()
	geraete, err := s.Geraete(ctx)
	if err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	h := Stunde(now)
	for _, g := range geraete {
		z, ok := peers[g.PublicKey]
		if !ok {
			continue
		}
		if err := onlineBuchen(ctx, tx, g.ID, now, Verbunden(z.Handshake, now)); err != nil {
			return err
		}
		if z.Handshake > g.Handshake {
			if _, err := tx.ExecContext(ctx, `UPDATE peer SET last_handshake = ? WHERE id = ?`, z.Handshake, g.ID); err != nil {
				return err
			}
		}
		var rx0, tx0, t0 int64
		err := tx.QueryRowContext(ctx, `SELECT rx, tx, measured_at FROM counter_state WHERE peer_id = ?`, g.ID).Scan(&rx0, &tx0, &t0)
		var drx, dtx uint64
		var u1, u2 bool
		if err == nil {
			abstand := now.Sub(time.Unix(t0, 0))
			drx, u1 = Delta(uint64(rx0), z.RX, abstand)
			dtx, u2 = Delta(uint64(tx0), z.TX, abstand)
		} else {
			// Erste Messung seit dem Eintragen in die Schnittstelle: Die
			// Zähler beginnen dort bei null.
			drx, dtx = z.RX, z.TX
			if drx > 60*maxRate || dtx > 60*maxRate {
				drx, dtx, u1 = 0, 0, true
			}
		}
		q := 0
		if u1 || u2 {
			q = 1
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO traffic_hour (peer_id, hour_utc, rx_bytes, tx_bytes, quality) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (peer_id, hour_utc) DO UPDATE SET rx_bytes = rx_bytes + excluded.rx_bytes,
			tx_bytes = tx_bytes + excluded.tx_bytes, quality = max(quality, excluded.quality)`, g.ID, h, int64(drx), int64(dtx), q); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO traffic_total_hour (hour_utc, rx_bytes, tx_bytes) VALUES (?, ?, ?)
			ON CONFLICT (hour_utc) DO UPDATE SET rx_bytes = rx_bytes + excluded.rx_bytes, tx_bytes = tx_bytes + excluded.tx_bytes`, h, int64(drx), int64(dtx)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO counter_state (peer_id, rx, tx, measured_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (peer_id) DO UPDATE SET rx = excluded.rx, tx = excluded.tx, measured_at = excluded.measured_at`,
			g.ID, int64(z.RX), int64(z.TX), now.Unix()); err != nil {
			return err
		}
	}
	grenze := h - Stunden + 1
	if _, err := tx.ExecContext(ctx, `DELETE FROM traffic_hour WHERE hour_utc < ?`, grenze); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM traffic_total_hour WHERE hour_utc < ?`, h-StundenGesamt+1); err != nil {
		return err
	}
	if err := onlineAufraeumen(ctx, tx, now); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES ('messung.zuletzt', ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, strconv.FormatInt(now.Unix(), 10)); err != nil {
		return err
	}
	return tx.Commit()
}

// ZaehlerVergessen verwirft den gespeicherten Zählerstand eines Peers, der
// aus der Schnittstelle entfernt wurde; beim erneuten Eintragen beginnen
// seine Zähler bei null.
func (s *Store) ZaehlerVergessen(ctx context.Context, id string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM counter_state WHERE peer_id = ?`, id)
	return err
}

// NeueSchnittstelle vermerkt eine neu angelegte Schnittstelle: Alle Zähler
// beginnen bei null; der Verkehr zwischen letzter Messung und Neuanlage ist
// verloren, die laufende Stunde gilt daher als ungefähr.
func (s *Store) NeueSchnittstelle(ctx context.Context) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	h := Stunde(s.Now())
	if _, err := tx.ExecContext(ctx, `INSERT INTO traffic_hour (peer_id, hour_utc, rx_bytes, tx_bytes, quality)
		SELECT peer_id, ?, 0, 0, 1 FROM counter_state WHERE true
		ON CONFLICT (peer_id, hour_utc) DO UPDATE SET quality = 1`, h); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM counter_state`); err != nil {
		return err
	}
	return tx.Commit()
}

// Stundenwert ist ein Eintrag der Verkehrsstatistik.
type Stundenwert struct {
	Stunde    int64 `json:"stunde"`
	RX        int64 `json:"rx"`
	TX        int64 `json:"tx"`
	Ungefaehr bool  `json:"ungefaehr"`
	Messung   bool  `json:"gemessen"`
}

// Verkehr liefert die letzten 336 Stunden eines Geräts (Stunden ohne
// Messung haben Messung=false).
func (s *Store) Verkehr(ctx context.Context, id string) ([]Stundenwert, error) {
	h := Stunde(s.Now())
	rows, err := s.DB.QueryContext(ctx, `SELECT hour_utc, rx_bytes, tx_bytes, quality FROM traffic_hour WHERE peer_id = ? AND hour_utc > ?`, id, h-Stunden)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[int64]Stundenwert{}
	for rows.Next() {
		var w Stundenwert
		var q int
		if err := rows.Scan(&w.Stunde, &w.RX, &w.TX, &q); err != nil {
			return nil, err
		}
		w.Ungefaehr, w.Messung = q == 1, true
		m[w.Stunde] = w
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]Stundenwert, 0, Stunden)
	for i := h - Stunden + 1; i <= h; i++ {
		w, ok := m[i]
		if !ok {
			w = Stundenwert{Stunde: i}
		}
		out = append(out, w)
	}
	return out, nil
}

// VerkehrGesamt liefert die anonymen Stundensummen aller Geräte der letzten
// 720 Stunden (SPEC.md 12.3): nur die Zähler der WireGuard-Peers, also kein
// Verkehr des Servers selbst (Updates, Speedtests, Mail). Stunden ohne
// Messung haben Messung=false. RX ist vom Gerät gesendet, TX zum Gerät.
func (s *Store) VerkehrGesamt(ctx context.Context) ([]Stundenwert, error) {
	h := Stunde(s.Now())
	rows, err := s.DB.QueryContext(ctx, `SELECT hour_utc, rx_bytes, tx_bytes FROM traffic_total_hour WHERE hour_utc > ?`, h-StundenGesamt)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[int64]Stundenwert{}
	for rows.Next() {
		var w Stundenwert
		if err := rows.Scan(&w.Stunde, &w.RX, &w.TX); err != nil {
			return nil, err
		}
		w.Messung = true
		m[w.Stunde] = w
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]Stundenwert, 0, StundenGesamt)
	for i := h - StundenGesamt + 1; i <= h; i++ {
		w, ok := m[i]
		if !ok {
			w = Stundenwert{Stunde: i}
		}
		out = append(out, w)
	}
	return out, nil
}

// Summen liefert je Gerät die Byte-Summen der letzten 24 Stunden und 14 Tage.
func (s *Store) Summen(ctx context.Context) (map[string][4]int64, error) {
	h := Stunde(s.Now())
	rows, err := s.DB.QueryContext(ctx, `SELECT peer_id,
		sum(CASE WHEN hour_utc > ? THEN rx_bytes ELSE 0 END), sum(CASE WHEN hour_utc > ? THEN tx_bytes ELSE 0 END),
		sum(rx_bytes), sum(tx_bytes) FROM traffic_hour WHERE hour_utc > ? GROUP BY peer_id`, h-24, h-24, h-Stunden)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][4]int64{}
	for rows.Next() {
		var id string
		var v [4]int64
		if err := rows.Scan(&id, &v[0], &v[1], &v[2], &v[3]); err != nil {
			return nil, err
		}
		out[id] = v
	}
	return out, rows.Err()
}
