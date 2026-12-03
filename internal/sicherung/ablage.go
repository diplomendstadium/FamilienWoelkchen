package sicherung

// Ablage kleiner lokal bereitgestellter Sicherungen (SPEC.md 17.3): höchstens
// 256 MiB je Archiv und 512 MiB insgesamt, Zugriff und Löschung 48 Stunden
// nach Erstellung. Die Archive liegen im Datenverzeichnis der
// Adminoberfläche, die sie nur über ihre angemeldete Downloadroute mit
// frischer Bestätigung ausliefert; sie sind an den Betreiber verschlüsselt.

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"filippo.io/age"
)

// ArchivDir liegt im Datenverzeichnis von fw-admin.
const ArchivDir = "/var/lib/familienwoelkchen-admin/sicherungen"

// Frist ist die Lebensdauer eines lokalen Archivs.
const Frist = 48 * time.Hour

var dateinameRe = regexp.MustCompile(`^[0-9a-f]{32}\.age$`)

// GueltigerDateiname prüft einen Archivnamen.
func GueltigerDateiname(n string) bool { return dateinameRe.MatchString(n) }

// Archiv ist ein Eintrag der Ablage.
type Archiv struct {
	ID          int64  `json:"id"`
	Art         string `json:"art"`
	Zustand     string `json:"zustand"`
	Datei       string `json:"datei,omitempty"`
	Komponenten string `json:"komponenten"`
	Bytes       int64  `json:"bytes"`
	Erstellt    int64  `json:"erstellt"`
	LaeuftAb    int64  `json:"laeuft_ab"`
}

// Fehler der Ablage.
var (
	ErrZuGross         = errors.New("SICHERUNG_ZU_GROSS: Archiv größer als 256 MiB oder Ablage voll (512 MiB)")
	ErrNichtVerfuegbar = errors.New("SICHERUNG_NICHT_VERFUEGBAR: Archiv abgelaufen, gelöscht oder unbekannt")
)

// Belegt liefert die Summe bereitliegender, nicht abgelaufener Archive.
func Belegt(ctx context.Context, db *sql.DB, now time.Time) (int64, error) {
	var n sql.NullInt64
	err := db.QueryRowContext(ctx, `SELECT sum(bytes) FROM backup WHERE kind = 'klein' AND state = 'bereit' AND expires_at > ?`, now.Unix()).Scan(&n)
	return n.Int64, err
}

// Erstellen baut ein Archiv im Speicher (begrenzt) und legt es mit Eigentümer
// uid/gid in dir ab. Ein zu großes Archiv wird nicht gekürzt, sondern abgelehnt.
func Erstellen(ctx context.Context, db *sql.DB, dir string, uid, gid int, empf *age.X25519Recipient, m Manifest,
	adapter []Adapter, now time.Time) (Archiv, error) {
	m.Art = "klein"
	m.Erstellt = now.UTC().Format(time.RFC3339)
	m.Konsistenz = m.Erstellt
	// Feste Ausschlüsse plus die vom Aufrufer genannten (etwa eine abgewählte Komponente).
	m.Ausschluesse = append(append([]string{}, Ausschluesse...), m.Ausschluesse...)
	m.Komponenten = nil
	dateien := map[string][]Datei{}
	var namen []string
	var roh int64
	for _, a := range adapter {
		ds, err := a.Sichern(ctx)
		if err != nil {
			return Archiv{}, err
		}
		for _, d := range ds {
			roh += int64(len(d.Daten))
		}
		if roh > MaxKleinesArchiv {
			return Archiv{}, ErrZuGross
		}
		dateien[a.Name()] = ds
		m.Komponenten = append(m.Komponenten, Komponente{Name: a.Name(), Schema: a.Schema()})
		namen = append(namen, a.Name())
	}
	var buf bytes.Buffer
	if err := Schreiben(&buf, empf, m, dateien); err != nil {
		return Archiv{}, err
	}
	belegt, err := Belegt(ctx, db, now)
	if err != nil {
		return Archiv{}, err
	}
	if buf.Len() > MaxKleinesArchiv || belegt+int64(buf.Len()) > MaxKleinGesamt {
		return Archiv{}, ErrZuGross
	}
	rnd := make([]byte, 16)
	rand.Read(rnd)
	name := hex.EncodeToString(rnd) + ".age"
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Archiv{}, err
	}
	if err := os.Chown(dir, uid, gid); err != nil {
		return Archiv{}, err
	}
	os.Chmod(dir, 0o700)
	p := filepath.Join(dir, name)
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return Archiv{}, err
	}
	_, werr := f.Write(buf.Bytes())
	if serr := f.Sync(); werr == nil {
		werr = serr
	}
	f.Close()
	if werr == nil {
		werr = os.Chown(p, uid, gid)
	}
	if werr != nil {
		os.Remove(p)
		return Archiv{}, werr
	}
	a := Archiv{Art: "klein", Zustand: "bereit", Datei: name, Komponenten: strings.Join(namen, ","), Bytes: int64(buf.Len()),
		Erstellt: now.Unix(), LaeuftAb: now.Add(Frist).Unix()}
	res, err := db.ExecContext(ctx, `INSERT INTO backup (kind, state, file, components, bytes, created_at, expires_at) VALUES ('klein', 'bereit', ?, ?, ?, ?, ?)`,
		a.Datei, a.Komponenten, a.Bytes, a.Erstellt, a.LaeuftAb)
	if err != nil {
		os.Remove(p)
		return Archiv{}, err
	}
	a.ID, _ = res.LastInsertId()
	return a, nil
}

// Liste liefert die Archive der letzten sieben Tage (abgelaufene als „geloescht“/„gesperrt“).
func Liste(ctx context.Context, db *sql.DB, now time.Time) ([]Archiv, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, kind, state, file, components, bytes, created_at, expires_at FROM backup
		WHERE created_at > ? ORDER BY id DESC LIMIT 50`, now.Add(-7*24*time.Hour).Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Archiv
	for rows.Next() {
		var a Archiv
		if err := rows.Scan(&a.ID, &a.Art, &a.Zustand, &a.Datei, &a.Komponenten, &a.Bytes, &a.Erstellt, &a.LaeuftAb); err != nil {
			return nil, err
		}
		if a.Zustand == "bereit" && now.Unix() >= a.LaeuftAb {
			a.Zustand = "gesperrt" // logisch entfernt, auch wenn die Bereinigung noch aussteht
		}
		if a.Zustand != "bereit" {
			a.Datei = ""
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Holen liefert ein abrufbares Archiv (bereit und nicht abgelaufen).
func Holen(ctx context.Context, db *sql.DB, id int64, now time.Time) (Archiv, error) {
	var a Archiv
	err := db.QueryRowContext(ctx, `SELECT id, kind, state, file, components, bytes, created_at, expires_at FROM backup WHERE id = ?`, id).
		Scan(&a.ID, &a.Art, &a.Zustand, &a.Datei, &a.Komponenten, &a.Bytes, &a.Erstellt, &a.LaeuftAb)
	if err != nil || a.Zustand != "bereit" || now.Unix() >= a.LaeuftAb || !GueltigerDateiname(a.Datei) {
		return Archiv{}, ErrNichtVerfuegbar
	}
	return a, nil
}

// Bereinigen löscht abgelaufene Archive. Scheitert das Löschen, bleibt der
// Zugriff gesperrt und fehler meldet die Zahl der Fehlschläge.
func Bereinigen(ctx context.Context, db *sql.DB, dir string, now time.Time) (geloescht, fehler int, err error) {
	rows, err := db.QueryContext(ctx, `SELECT id, file FROM backup WHERE kind = 'klein' AND state IN ('bereit','gesperrt') AND expires_at <= ?`, now.Unix())
	if err != nil {
		return 0, 0, err
	}
	type eintrag struct {
		id   int64
		file string
	}
	var es []eintrag
	for rows.Next() {
		var e eintrag
		rows.Scan(&e.id, &e.file)
		es = append(es, e)
	}
	rows.Close()
	for _, e := range es {
		zustand := "geloescht"
		if GueltigerDateiname(e.file) {
			if rerr := os.Remove(filepath.Join(dir, e.file)); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
				zustand = "gesperrt"
				fehler++
			}
		}
		if zustand == "geloescht" {
			geloescht++
		}
		if _, err := db.ExecContext(ctx, `UPDATE backup SET state = ? WHERE id = ?`, zustand, e.id); err != nil {
			return geloescht, fehler, err
		}
	}
	// Einträge älter als 90 Tage entfernen.
	_, err = db.ExecContext(ctx, `DELETE FROM backup WHERE created_at < ? AND state != 'bereit'`, now.Add(-90*24*time.Hour).Unix())
	return geloescht, fehler, err
}
