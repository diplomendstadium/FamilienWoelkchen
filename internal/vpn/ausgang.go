package vpn

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Ausgehender Verkehr des Servers (SPEC.md 12.3): Hoster wie Hetzner rechnen
// ausgehenden Verkehr über ein Inklusivvolumen hinaus ab. Der WireGuard-Adapter
// summiert jede Minute die gesendeten Bytes aller Ethernet-Schnittstellen des
// Servers (alles, was den Server verlässt: VPN, Web, Mail, Tor, Mixer-Tunnel,
// Updates) je Kalendermonat (Europe/Berlin) und warnt über eine Benachrichtigung,
// wenn die einstellbare Schwelle überschritten ist oder die Hochrechnung bis
// Monatsende sie übersteigt. Alles liegt in der Tabelle setting (kein
// Schemawechsel):
//
//	ausgang.zaehler        „BOOT-ID|BYTES|UNIX“ der letzten Messung
//	ausgang.seit           erste Messung (Unix)
//	ausgang.monat.JJJJ-MM  Summe des Monats in Bytes
//	ausgang.schwelle       Warnschwelle in Zehntel-TB
//	ausgang.gemeldet.JJJJ-MM  gemeldete Stufen („h“, „s“)
const (
	// SchwelleStandard ist die Warnschwelle in Zehntel-TB (10 TB).
	SchwelleStandard = 100
	// SchwelleMin und SchwelleMax begrenzen die Eingabe (0,1 bis 1.000 TB).
	SchwelleMin, SchwelleMax = 1, 10000
	// HochrechnungAbTag: Die Hochrechnung zählt erst ab dem 5. des Monats,
	// damit ein großer Download am Monatsanfang keinen Fehlalarm auslöst.
	HochrechnungAbTag = 5
	// TB sind 10^12 Byte.
	TB = 1_000_000_000_000

	ausgangZaehler  = "ausgang.zaehler"
	ausgangSeit     = "ausgang.seit"
	ausgangMonat    = "ausgang.monat."
	ausgangSchwelle = "ausgang.schwelle"
	ausgangGemeldet = "ausgang.gemeldet."

	// Ereigniscodes (internal/ereignis, Art „verkehr“).
	EreignisHochrechnung = "SERVER_VERKEHR_HOCHRECHNUNG"
	EreignisSchwelle     = "SERVER_VERKEHR_SCHWELLE"
)

// AusgangsZaehler liest die Summe der gesendeten Bytes aller
// Ethernet-Schnittstellen aus „ip -j -s link show“. WireGuard-Schnittstellen
// (Typ none) und lo zählen nicht; ihr Verkehr verlässt den Server ohnehin
// über eine Ethernet-Schnittstelle.
func AusgangsZaehler(b []byte) (uint64, error) {
	var l []struct {
		Name  string `json:"ifname"`
		Typ   string `json:"link_type"`
		Stats struct {
			TX struct {
				Bytes uint64 `json:"bytes"`
			} `json:"tx"`
		} `json:"stats64"`
	}
	if err := json.Unmarshal(b, &l); err != nil {
		return 0, errors.New("ip-Ausgabe unerwartet")
	}
	var summe uint64
	n := 0
	for _, i := range l {
		if i.Typ != "ether" || i.Name == "lo" {
			continue
		}
		summe += i.Stats.TX.Bytes
		n++
	}
	if n == 0 {
		return 0, errors.New("keine Ethernet-Schnittstelle gefunden")
	}
	return summe, nil
}

func monatVon(t time.Time) string { return t.In(berlin).Format("2006-01") }

func einstellungTx(ctx context.Context, tx *sql.Tx, k string) (string, bool, error) {
	var v string
	err := tx.QueryRowContext(ctx, `SELECT value FROM setting WHERE key = ?`, k).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return v, err == nil, err
}

func setzeTx(ctx context.Context, tx *sql.Tx, k, v string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, k, v)
	return err
}

// AusgangMessen bucht den Zählerstand bytes (seit dem Start mit der Boot-ID
// boot) in den laufenden Monat. Ein Neustart oder ein kleinerer Stand setzt
// die Zählung ab null fort; der Verkehr zwischen letzter Messung und Neustart
// fehlt dann. Unplausibel große Deltas (über 10 Gbit/s) werden verworfen.
func (s *Store) AusgangMessen(ctx context.Context, boot string, bytes uint64) error {
	now := s.Now()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	alt, da, err := einstellungTx(ctx, tx, ausgangZaehler)
	if err != nil {
		return err
	}
	var delta uint64
	if da {
		teile := strings.Split(alt, "|")
		var b0 uint64
		var t0 int64
		if len(teile) == 3 {
			b0, _ = strconv.ParseUint(teile[1], 10, 64)
			t0, _ = strconv.ParseInt(teile[2], 10, 64)
		}
		if len(teile) == 3 && teile[0] == boot && bytes >= b0 {
			delta = bytes - b0
		} else {
			delta = bytes
		}
		sek := now.Unix() - t0
		if sek < 60 {
			sek = 60
		}
		if t0 == 0 || float64(delta) > float64(sek)*maxRate {
			delta = 0
		}
	} else if _, err := tx.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES (?, ?) ON CONFLICT (key) DO NOTHING`,
		ausgangSeit, strconv.FormatInt(now.Unix(), 10)); err != nil {
		// Erste Messung (oder erste nach einer Wiederherstellung, die den
		// Zählerstand nicht mitbringt): Sie legt nur den Ausgangsstand fest.
		return err
	}
	if err := setzeTx(ctx, tx, ausgangZaehler, fmt.Sprintf("%s|%d|%d", boot, bytes, now.Unix())); err != nil {
		return err
	}
	m := monatVon(now)
	if delta > 0 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES (?, ?)
			ON CONFLICT (key) DO UPDATE SET value = CAST(CAST(value AS INTEGER) + CAST(excluded.value AS INTEGER) AS TEXT)`,
			ausgangMonat+m, strconv.FormatUint(delta, 10)); err != nil {
			return err
		}
	}
	// Nur der laufende und der vorige Monat bleiben; dasselbe gilt für die
	// Vermerke gemeldeter Warnungen.
	vor := monatVon(monatsBeginn(now).AddDate(0, -1, 0))
	for _, p := range []string{ausgangMonat, ausgangGemeldet} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM setting WHERE key >= ? AND key < ? AND key < ?`, p, p+"~", p+vor); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func monatsBeginn(t time.Time) time.Time {
	b := t.In(berlin)
	return time.Date(b.Year(), b.Month(), 1, 0, 0, 0, 0, berlin)
}

// Ausgang ist der Zustand der Verkehrsmessung für die VPN-Verwaltung.
type Ausgang struct {
	// Monat (JJJJ-MM) und dessen bisherige Summe in Bytes.
	Monat string `json:"monat"`
	Bytes int64  `json:"bytes"`
	// Vormonat ist die Summe des vorigen Monats (-1: nicht erfasst).
	Vormonat int64 `json:"vormonat"`
	// Hochrechnung bis Monatsende in Bytes; 0, solange sie noch nicht zählt
	// (vor dem 5. des Monats oder mit weniger als einem Tag Messung).
	Hochrechnung int64 `json:"hochrechnung"`
	// Schwelle in Zehntel-TB.
	Schwelle int `json:"schwelle"`
	// Seit ist der Beginn der Erfassung (Unix, 0: noch keine Messung),
	// MonatVollstaendig, ob der laufende Monat ganz erfasst ist.
	Seit              int64 `json:"seit"`
	MonatVollstaendig bool  `json:"monat_vollstaendig"`
	// Gemeldet: in diesem Monat gemeldete Stufen.
	HochrechnungGemeldet bool `json:"hochrechnung_gemeldet"`
	SchwelleGemeldet     bool `json:"schwelle_gemeldet"`
}

// SchwelleBytes liefert die Warnschwelle in Bytes.
func (a Ausgang) SchwelleBytes() int64 { return int64(a.Schwelle) * (TB / 10) }

func (s *Store) zahl(ctx context.Context, k string, sonst int64) int64 {
	v := s.Einstellung(ctx, k)
	n, err := strconv.ParseInt(v, 10, 64)
	if v == "" || err != nil {
		return sonst
	}
	return n
}

// AusgangStand liefert den Zustand zum jetzigen Zeitpunkt.
func (s *Store) AusgangStand(ctx context.Context) Ausgang {
	now := s.Now()
	beginn := monatsBeginn(now)
	m := monatVon(now)
	a := Ausgang{Monat: m, Bytes: s.zahl(ctx, ausgangMonat+m, 0),
		Vormonat: s.zahl(ctx, ausgangMonat+monatVon(beginn.AddDate(0, -1, 0)), -1),
		Schwelle: int(s.zahl(ctx, ausgangSchwelle, SchwelleStandard)), Seit: s.zahl(ctx, ausgangSeit, 0)}
	if a.Schwelle < SchwelleMin || a.Schwelle > SchwelleMax {
		a.Schwelle = SchwelleStandard
	}
	a.MonatVollstaendig = a.Seit > 0 && a.Seit <= beginn.Unix()
	g := s.Einstellung(ctx, ausgangGemeldet+m)
	a.HochrechnungGemeldet, a.SchwelleGemeldet = strings.Contains(g, "h"), strings.Contains(g, "s")
	start := beginn
	if !a.MonatVollstaendig && a.Seit > 0 {
		start = time.Unix(a.Seit, 0)
	}
	ende := beginn.AddDate(0, 1, 0)
	gemessen := now.Sub(start)
	if a.Seit > 0 && now.In(berlin).Day() >= HochrechnungAbTag && gemessen >= 24*time.Hour {
		rate := float64(a.Bytes) / gemessen.Seconds()
		a.Hochrechnung = a.Bytes + int64(rate*ende.Sub(now).Seconds())
	}
	return a
}

// SetzeSchwelle speichert die Warnschwelle in Zehntel-TB. Eine geänderte
// Schwelle darf im laufenden Monat erneut warnen.
func (s *Store) SetzeSchwelle(ctx context.Context, zehntel int) error {
	if zehntel < SchwelleMin || zehntel > SchwelleMax {
		return ErrSchwelle
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := setzeTx(ctx, tx, ausgangSchwelle, strconv.Itoa(zehntel)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM setting WHERE key = ?`, ausgangGemeldet+monatVon(s.Now())); err != nil {
		return err
	}
	return tx.Commit()
}

// ErrSchwelle meldet eine Schwelle außerhalb des erlaubten Bereichs.
var ErrSchwelle = errors.New("Die Warnschwelle muss zwischen 0,1 und 1.000 TB liegen.")

// AusgangWarnungen ermittelt die jetzt fälligen Warnungen und vermerkt sie,
// damit jede Stufe höchstens einmal im Monat gemeldet wird. Ist die Schwelle
// schon überschritten, entfällt die Warnung zur Hochrechnung.
func (s *Store) AusgangWarnungen(ctx context.Context) (hochrechnung, schwelle bool, err error) {
	a := s.AusgangStand(ctx)
	if a.Seit == 0 {
		return false, false, nil
	}
	grenze := a.SchwelleBytes()
	schwelle = a.Bytes >= grenze && !a.SchwelleGemeldet
	hochrechnung = !schwelle && a.Bytes < grenze && a.Hochrechnung > grenze && !a.HochrechnungGemeldet && !a.SchwelleGemeldet
	if !schwelle && !hochrechnung {
		return false, false, nil
	}
	v := s.Einstellung(ctx, ausgangGemeldet+a.Monat)
	if hochrechnung {
		v += "h"
	}
	if schwelle {
		v += "s"
	}
	return hochrechnung, schwelle, s.SetzeEinstellung(ctx, ausgangGemeldet+a.Monat, v)
}

// AusgangLinux liest Boot-ID und gesendete Bytes der Ethernet-Schnittstellen
// (im Betrieb; Tests setzen Dienst.Ausgang selbst).
func AusgangLinux(ctx context.Context) (string, uint64, error) {
	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return "", 0, err
	}
	b, err := lauf(ctx, "ip", "", "-j", "-s", "link", "show")
	if err != nil {
		return "", 0, err
	}
	n, err := AusgangsZaehler(b)
	return strings.TrimSpace(string(boot)), n, err
}

// ausgangMessen bucht den Zählerstand und meldet fällige Warnungen; am
// Monatsanfang gelten die Meldungen des Vormonats als behoben.
func (d *Dienst) ausgangMessen(ctx context.Context) {
	if d.Ausgang == nil {
		return
	}
	boot, n, err := d.Ausgang(ctx)
	if err != nil {
		d.Logf("Verkehr des Servers nicht lesbar: %v", err)
		return
	}
	if err := d.S.AusgangMessen(ctx, boot, n); err != nil {
		d.Logf("Verkehr des Servers nicht gespeichert: %v", err)
		return
	}
	// Beim Start und bei jedem Monatswechsel schließen die Warnungen, die im
	// laufenden Monat noch nicht gemeldet sind.
	if a := d.S.AusgangStand(ctx); a.Monat != d.ausgangMonat {
		if !a.HochrechnungGemeldet {
			d.Behoben(EreignisHochrechnung, "")
		}
		if !a.SchwelleGemeldet {
			d.Behoben(EreignisSchwelle, "")
		}
		d.ausgangMonat = a.Monat
	}
	h, s, err := d.S.AusgangWarnungen(ctx)
	if err != nil {
		d.Logf("Warnung zum Verkehr nicht vermerkt: %v", err)
		return
	}
	if h {
		d.Melde(EreignisHochrechnung, "")
	}
	if s {
		d.Melde(EreignisSchwelle, "")
	}
}
