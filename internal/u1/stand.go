package u1

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
)

// Stand ist der transaktionssicher gespeicherte Freigabestand (release_state).
type Stand struct {
	Installiert           version.Version
	InstalliertSHA256     string
	InstalliertVeroeff    time.Time
	Hoechste              version.Version
	HoechsteSHA256        string
	LetztePruefung        time.Time
	LetzterErfolg         time.Time
	LetzterZustand        string
	FehlgeschlagenInFolge int
}

// LeseStand liest den Freigabestand; ok=false ohne gespeicherten Stand.
func LeseStand(ctx context.Context, db *sql.DB) (Stand, bool, error) {
	var s Stand
	var iv, hv string
	var veroeff, pruef, erfolg int64
	err := db.QueryRowContext(ctx, `SELECT installed_version, installed_manifest_sha256, highest_authenticated_version, highest_manifest_sha256,
		installed_published_at, last_check_at, last_success_at, last_check_state, failed_checks FROM release_state WHERE id = 1`).
		Scan(&iv, &s.InstalliertSHA256, &hv, &s.HoechsteSHA256, &veroeff, &pruef, &erfolg, &s.LetzterZustand, &s.FehlgeschlagenInFolge)
	if errors.Is(err, sql.ErrNoRows) {
		return s, false, nil
	}
	if err != nil {
		return s, false, err
	}
	if s.Installiert, err = version.Parse(iv); err != nil {
		return s, false, err
	}
	if s.Hoechste, err = version.Parse(hv); err != nil {
		return s, false, err
	}
	s.InstalliertVeroeff = zeitOderNull(veroeff)
	s.LetztePruefung, s.LetzterErfolg = zeitOderNull(pruef), zeitOderNull(erfolg)
	return s, true, nil
}

func zeitOderNull(u int64) time.Time {
	if u == 0 {
		return time.Time{}
	}
	return time.Unix(u, 0)
}

// Abgleichen übernimmt die installierte Freigabe aus dem Installationszustand
// (Neuinstallation, Reparatur, erfolgreiches Update). Der Höchststand sinkt nie.
func Abgleichen(ctx context.Context, db *sql.DB, inst version.Version, sha string, veroeff time.Time) (Stand, error) {
	s, ok, err := LeseStand(ctx, db)
	if err != nil {
		return s, err
	}
	if ok && version.Compare(s.Installiert, inst) == 0 && s.InstalliertSHA256 == sha {
		return s, nil
	}
	if ok && version.Less(inst, s.Installiert) {
		return s, errors.New("Installationszustand älter als der gespeicherte Freigabestand")
	}
	hv, hs := inst, sha
	if ok && version.Less(inst, s.Hoechste) {
		hv, hs = s.Hoechste, s.HoechsteSHA256
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return s, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO release_state (id, installed_version, installed_manifest_sha256, highest_authenticated_version,
		highest_manifest_sha256, installed_published_at) VALUES (1, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET installed_version = excluded.installed_version, installed_manifest_sha256 = excluded.installed_manifest_sha256,
		highest_authenticated_version = excluded.highest_authenticated_version, highest_manifest_sha256 = excluded.highest_manifest_sha256,
		installed_published_at = excluded.installed_published_at`,
		inst.String(), sha, hv.String(), hs, veroeff.Unix()); err != nil {
		return s, err
	}
	// Installierte und ältere Kandidaten sind erledigt.
	rows, err := tx.QueryContext(ctx, `SELECT version FROM release_candidate`)
	if err != nil {
		return s, err
	}
	var weg []string
	for rows.Next() {
		var v string
		rows.Scan(&v)
		if pv, err := version.Parse(v); err != nil || !version.Less(inst, pv) {
			weg = append(weg, v)
		}
	}
	rows.Close()
	for _, v := range weg {
		if _, err := tx.ExecContext(ctx, `DELETE FROM release_candidate WHERE version = ?`, v); err != nil {
			return s, err
		}
	}
	if err := tx.Commit(); err != nil {
		return s, err
	}
	s, _, err = LeseStand(ctx, db)
	return s, err
}

// Kandidaten liefert die gespeicherten authentifizierten Kandidaten.
func Kandidaten(ctx context.Context, db *sql.DB) ([]Kandidat, error) {
	rows, err := db.QueryContext(ctx, `SELECT version, manifest_sha256, published_at, first_authenticated_at FROM release_candidate`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Kandidat
	for rows.Next() {
		var v, sha string
		var pub, first int64
		if err := rows.Scan(&v, &sha, &pub, &first); err != nil {
			return nil, err
		}
		pv, err := version.Parse(v)
		if err != nil {
			continue
		}
		out = append(out, Kandidat{Version: pv, ManifestSHA256: sha, Veroeffentlicht: time.Unix(pub, 0), ErstmalsGeprueft: time.Unix(first, 0)})
	}
	return out, rows.Err()
}

// merkeKandidat speichert einen vollständig authentifizierten Kandidaten und
// hebt den Höchststand an. Das erste Sichten bleibt erhalten.
func merkeKandidat(ctx context.Context, db *sql.DB, k Kandidat) (neu bool, err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO release_candidate (version, manifest_sha256, published_at, first_authenticated_at) VALUES (?, ?, ?, ?)`,
		k.Version.String(), k.ManifestSHA256, k.Veroeffentlicht.Unix(), k.ErstmalsGeprueft.Unix())
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	var hv string
	if err := tx.QueryRowContext(ctx, `SELECT highest_authenticated_version FROM release_state WHERE id = 1`).Scan(&hv); err != nil {
		return false, err
	}
	if h, err := version.Parse(hv); err == nil && version.Less(h, k.Version) {
		if _, err := tx.ExecContext(ctx, `UPDATE release_state SET highest_authenticated_version = ?, highest_manifest_sha256 = ? WHERE id = 1`,
			k.Version.String(), k.ManifestSHA256); err != nil {
			return false, err
		}
	}
	return n > 0, tx.Commit()
}

// vermerkePruefung hält Zeitpunkt und Ergebnis einer Prüfung fest.
func vermerkePruefung(ctx context.Context, db *sql.DB, now time.Time, zustand string, erfolg bool) (int, error) {
	q := `UPDATE release_state SET last_check_at = ?, last_check_state = ?, failed_checks = failed_checks + 1 WHERE id = 1`
	if erfolg {
		q = `UPDATE release_state SET last_check_at = ?, last_check_state = ?, last_success_at = last_check_at, failed_checks = 0 WHERE id = 1`
	}
	if _, err := db.ExecContext(ctx, q, now.Unix(), zustand); err != nil {
		return 0, err
	}
	if erfolg {
		_, err := db.ExecContext(ctx, `UPDATE release_state SET last_success_at = ? WHERE id = 1`, now.Unix())
		return 0, err
	}
	var n int
	err := db.QueryRowContext(ctx, `SELECT failed_checks FROM release_state WHERE id = 1`).Scan(&n)
	return n, err
}
