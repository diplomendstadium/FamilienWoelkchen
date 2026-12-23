package sicherung

// Ablage kleiner lokal bereitgestellter Sicherungen (SPEC.md 17.3): höchstens
// 256 MiB je Archiv und 512 MiB insgesamt, Zugriff und Löschung 48 Stunden
// nach Erstellung. Die Archive liegen in einem Verzeichnis, das nur root
// beschreibt; die Adminoberfläche liest sie über ihre Gruppe und liefert sie
// nur über ihre angemeldete Downloadroute mit frischer Bestätigung aus. Sie
// sind an den Betreiber verschlüsselt.

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"filippo.io/age"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// ArchivDir gehört root (Gruppe fw-admin, 0750): Kein Dienst kann es oder
// seine Einträge austauschen (Audit v2.3, K-1).
const ArchivDir = "/var/lib/familienwoelkchen-sicherungen"

// ArchivDirAlt war bis v2.3 die Ablage im Datenverzeichnis von fw-admin.
const ArchivDirAlt = "/var/lib/familienwoelkchen-admin/sicherungen"

const (
	archivDirModus = 0o750
	archivModus    = 0o640
)

// verwaistNach: So alt muss eine Datei ohne Eintrag sein, bevor die
// Bereinigung sie entfernt (Rest einer abgebrochenen Sicherung).
const verwaistNach = time.Hour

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

// Erstellen baut ein Archiv im Speicher (begrenzt) und legt es, lesbar für die
// Gruppe gid, in dir ab. Ein zu großes Archiv wird nicht gekürzt, sondern
// abgelehnt.
func Erstellen(ctx context.Context, db *sql.DB, dir string, gid int, empf *age.X25519Recipient, m Manifest,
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
	if err := sysx.OrdnerSicher(dir, archivDirModus, os.Geteuid(), gid); err != nil {
		return Archiv{}, err
	}
	d, err := sysx.OrdnerOeffnen(dir)
	if err != nil {
		return Archiv{}, err
	}
	defer d.Close()
	if err := archivSchreiben(d, name, bytes.NewReader(buf.Bytes()), gid); err != nil {
		return Archiv{}, err
	}
	a := Archiv{Art: "klein", Zustand: "bereit", Datei: name, Komponenten: strings.Join(namen, ","), Bytes: int64(buf.Len()),
		Erstellt: now.Unix(), LaeuftAb: now.Add(Frist).Unix()}
	res, err := db.ExecContext(ctx, `INSERT INTO backup (kind, state, file, components, bytes, created_at, expires_at) VALUES ('klein', 'bereit', ?, ?, ?, ?, ?)`,
		a.Datei, a.Komponenten, a.Bytes, a.Erstellt, a.LaeuftAb)
	if err != nil {
		sysx.EntfernenIn(d, name)
		return Archiv{}, err
	}
	a.ID, _ = res.LastInsertId()
	return a, nil
}

// archivSchreiben legt eine Archivdatei neu an; Besitzer und Rechte setzt es
// am Deskriptor.
func archivSchreiben(d *os.File, name string, r io.Reader, gid int) error {
	f, err := sysx.DateiNeuIn(d, name, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	if err == nil {
		err = f.Chown(os.Geteuid(), gid)
	}
	if err == nil {
		err = f.Chmod(archivModus)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = d.Sync()
	}
	if err != nil {
		sysx.EntfernenIn(d, name)
	}
	return err
}

// keyUmzug merkt, dass die Ablage aus v2.3 übernommen ist.
const keyUmzug = "sicherung.ablage_umgezogen"

// AltbestandUebernehmen holt einmalig noch gültige Archive aus der früheren
// Ablage alt nach neu. alt gehörte fw-admin: Übernommen werden nur einfache
// Dateien mit eingetragenem Namen und eingetragener Größe, alles andere bleibt
// liegen. Was nicht übernommen wird, gilt als gelöscht.
func AltbestandUebernehmen(ctx context.Context, db *sql.DB, alt, neu string, gid int, now time.Time) error {
	if betriebdb.Einstellung(ctx, db, keyUmzug, "") != "" {
		return nil
	}
	fertig := func() error { return betriebdb.SetzeEinstellung(ctx, db, keyUmzug, "ja", now) }
	von, err := sysx.OrdnerOeffnen(alt)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, sysx.ErrUnsichererPfad) {
		return fertig()
	}
	if err != nil {
		return err
	}
	defer von.Close()
	if err := sysx.OrdnerSicher(neu, archivDirModus, os.Geteuid(), gid); err != nil {
		return err
	}
	nach, err := sysx.OrdnerOeffnen(neu)
	if err != nil {
		return err
	}
	defer nach.Close()
	eintraege, err := dateiEintraege(ctx, db)
	if err != nil {
		return err
	}
	for name, e := range eintraege {
		if !GueltigerDateiname(name) {
			continue
		}
		if e.laeuftAb > now.Unix() {
			if err := umziehen(von, nach, name, e.bytes, gid); err != nil && !errors.Is(err, os.ErrExist) {
				return err
			}
		}
		sysx.EntfernenIn(von, name)
	}
	return fertig()
}

// umziehen kopiert ein Archiv; eine fehlende oder unpassende Datei ist kein Fehler.
func umziehen(von, nach *os.File, name string, groesse int64, gid int) error {
	f, err := sysx.DateiOeffnenIn(von, name)
	if err != nil {
		return nil
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || st.Size() != groesse || groesse > MaxKleinesArchiv {
		return nil
	}
	return archivSchreiben(nach, name, io.LimitReader(f, groesse), gid)
}

type dateiEintrag struct{ bytes, laeuftAb int64 }

// dateiEintraege liefert die Archive, deren Datei noch vorhanden sein darf.
func dateiEintraege(ctx context.Context, db *sql.DB) (map[string]dateiEintrag, error) {
	rows, err := db.QueryContext(ctx, `SELECT file, bytes, expires_at FROM backup WHERE kind = 'klein' AND state IN ('bereit','gesperrt')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]dateiEintrag{}
	for rows.Next() {
		var n string
		var e dateiEintrag
		if err := rows.Scan(&n, &e.bytes, &e.laeuftAb); err != nil {
			return nil, err
		}
		out[n] = e
	}
	return out, rows.Err()
}

// verwaisteEntfernen löscht Dateien ohne Eintrag: Bricht eine Sicherung
// zwischen Schreiben und Eintragen ab, bliebe das Archiv sonst für immer.
func verwaisteEntfernen(ctx context.Context, db *sql.DB, d *os.File, now time.Time) (fehler int, err error) {
	bekannt, err := dateiEintraege(ctx, db)
	if err != nil {
		return 0, err
	}
	ents, err := d.ReadDir(-1)
	if err != nil {
		return 0, err
	}
	for _, e := range ents {
		if _, ok := bekannt[e.Name()]; ok || e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil || now.Sub(info.ModTime()) < verwaistNach {
			continue
		}
		if err := sysx.EntfernenIn(d, e.Name()); err != nil && !errors.Is(err, os.ErrNotExist) {
			fehler++
		}
	}
	return fehler, nil
}

// Liste liefert die Archive der letzten sieben Tage (abgelaufene als „geloescht“/„gesperrt“).
func Liste(ctx context.Context, db *sql.DB, dir string, now time.Time) ([]Archiv, error) {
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
		if a.Zustand == "bereit" && !a.DateiDa(dir) {
			a.Zustand = "fehlt"
		}
		if a.Zustand != "bereit" {
			a.Datei = ""
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// DateiDa meldet, ob das Archiv a in dir als einfache Datei in der
// eingetragenen Größe liegt (Audit v2.3, N-11).
func (a Archiv) DateiDa(dir string) bool {
	st, err := os.Lstat(filepath.Join(dir, a.Datei))
	return err == nil && st.Mode().IsRegular() && st.Size() == a.Bytes
}

// Holen liefert ein abrufbares Archiv (bereit, nicht abgelaufen und in dir
// vorhanden).
func Holen(ctx context.Context, db *sql.DB, dir string, id int64, now time.Time) (Archiv, error) {
	var a Archiv
	err := db.QueryRowContext(ctx, `SELECT id, kind, state, file, components, bytes, created_at, expires_at FROM backup WHERE id = ?`, id).
		Scan(&a.ID, &a.Art, &a.Zustand, &a.Datei, &a.Komponenten, &a.Bytes, &a.Erstellt, &a.LaeuftAb)
	if err != nil || a.Zustand != "bereit" || now.Unix() >= a.LaeuftAb || !GueltigerDateiname(a.Datei) || !a.DateiDa(dir) {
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
	d, err := sysx.OrdnerOeffnen(dir)
	if errors.Is(err, os.ErrNotExist) {
		d, err = nil, nil // noch keine Sicherung erstellt
	}
	if err != nil {
		return 0, 0, err
	}
	if d != nil {
		defer d.Close()
	}
	for _, e := range es {
		zustand := "geloescht"
		if d != nil && GueltigerDateiname(e.file) {
			if rerr := sysx.EntfernenIn(d, e.file); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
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
	if d != nil {
		n, err := verwaisteEntfernen(ctx, db, d, now)
		if err != nil {
			return geloescht, fehler, err
		}
		fehler += n
	}
	// Einträge älter als 90 Tage entfernen.
	_, err = db.ExecContext(ctx, `DELETE FROM backup WHERE created_at < ? AND state != 'bereit'`, now.Add(-90*24*time.Hour).Unix())
	return geloescht, fehler, err
}
