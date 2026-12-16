package vpn

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Verbindungszeit je Gerät (SPEC.md 12.3): Jede minütliche Messung zählt für
// jedes Gerät der Schnittstelle als gemessene Minute und, wenn sein letzter
// Handshake höchstens OnlineFenster alt ist, als verbundene Minute. Gespeichert
// werden nur Tagessummen (Europe/Berlin) je Gerät, OnlineAufbewahren Tage lang,
// keine Uhrzeiten. Sie liegen in der Tabelle setting unter
// „online|GERÄT|JJJJ-MM-TT“ mit dem Wert „gemessen,verbunden“; so braucht es
// keinen Schemawechsel, und ein Rückrollen auf die Vorversion bleibt möglich.
const (
	// OnlineFenster ist die Gültigkeit einer WireGuard-Sitzung nach dem
	// Handshake (REJECT_AFTER_TIME).
	OnlineFenster = 180 * time.Second
	// OnlineTage ist der Zeitraum des Durchschnitts: heute und die 13 Tage davor.
	OnlineTage = 14
	// OnlineAufbewahren: ältere Tage fallen beim Messen weg.
	OnlineAufbewahren = OnlineTage + 1
	onlinePraefix     = "online|"
)

// tag ist der Berliner Kalendertag eines Zeitpunkts.
func tag(t time.Time) string { return t.In(berlin).Format("2006-01-02") }

// tagMinus liefert den Kalendertag n Tage vor t.
func tagMinus(t time.Time, n int) string {
	b := t.In(berlin)
	return time.Date(b.Year(), b.Month(), b.Day()-n, 12, 0, 0, 0, berlin).Format("2006-01-02")
}

func onlineSchluessel(id, tag string) string { return onlinePraefix + id + "|" + tag }

// Verbunden meldet, ob ein Handshake zum Zeitpunkt now als bestehende
// Verbindung gilt.
func Verbunden(handshake int64, now time.Time) bool {
	return handshake > 0 && now.Unix()-handshake <= int64(OnlineFenster/time.Second) && handshake <= now.Unix()+60
}

// onlineBuchen zählt eine gemessene Minute eines Geräts.
func onlineBuchen(ctx context.Context, tx *sql.Tx, id string, now time.Time, verbunden bool) error {
	v := 0
	if verbunden {
		v = 1
	}
	k := onlineSchluessel(id, tag(now))
	var alt string
	err := tx.QueryRowContext(ctx, `SELECT value FROM setting WHERE key = ?`, k).Scan(&alt)
	g, c := 0, 0
	if err == nil {
		g, c = onlineWert(alt)
	} else if err != sql.ErrNoRows {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`,
		k, fmt.Sprintf("%d,%d", g+1, c+v))
	return err
}

// onlineAufraeumen löscht Tage vor dem Aufbewahrungsfenster.
func onlineAufraeumen(ctx context.Context, tx *sql.Tx, now time.Time) error {
	grenze := tagMinus(now, OnlineAufbewahren-1)
	rows, err := tx.QueryContext(ctx, `SELECT key FROM setting WHERE key >= ? AND key < ?`, onlinePraefix, "online}")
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
		if t := k[strings.LastIndexByte(k, '|')+1:]; t < grenze {
			weg = append(weg, k)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, k := range weg {
		if _, err := tx.ExecContext(ctx, `DELETE FROM setting WHERE key = ?`, k); err != nil {
			return err
		}
	}
	return nil
}

func onlineWert(s string) (gemessen, verbunden int) {
	a, b, ok := strings.Cut(s, ",")
	if !ok {
		return 0, 0
	}
	g, e1 := strconv.Atoi(a)
	c, e2 := strconv.Atoi(b)
	if e1 != nil || e2 != nil || g < 0 || c < 0 || c > g {
		return 0, 0
	}
	return g, c
}

// Online ist die Verbindungszeit eines Geräts in den letzten 14 Tagen.
type Online struct {
	// Gemessen und Verbunden sind Minuten.
	Gemessen  int `json:"gemessen"`
	Verbunden int `json:"verbunden"`
	// Seit ist der erste Tag mit Messung im Zeitraum (leer: keiner).
	Seit string `json:"seit,omitempty"`
}

// StundenProTag ist die durchschnittliche Verbindungszeit in Stunden je Tag,
// hochgerechnet aus dem Anteil der gemessenen Zeit (ok=false ohne Messung).
func (o Online) StundenProTag() (float64, bool) {
	if o.Gemessen == 0 {
		return 0, false
	}
	return 24 * float64(o.Verbunden) / float64(o.Gemessen), true
}

// OnlineZeiten liefert je Gerät die Verbindungszeit der letzten OnlineTage
// Kalendertage einschließlich heute.
func (s *Store) OnlineZeiten(ctx context.Context) (map[string]Online, error) {
	ab := tagMinus(s.Now(), OnlineTage-1)
	rows, err := s.DB.QueryContext(ctx, `SELECT key, value FROM setting WHERE key >= ? AND key < ?`, onlinePraefix, "online}")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Online{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		teile := strings.Split(strings.TrimPrefix(k, onlinePraefix), "|")
		if len(teile) != 2 || teile[1] < ab {
			continue
		}
		g, c := onlineWert(v)
		if g == 0 {
			continue
		}
		o := out[teile[0]]
		o.Gemessen += g
		o.Verbunden += c
		if o.Seit == "" || teile[1] < o.Seit {
			o.Seit = teile[1]
		}
		out[teile[0]] = o
	}
	return out, rows.Err()
}
