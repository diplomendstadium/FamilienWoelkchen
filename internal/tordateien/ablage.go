package tordateien

// Ablage der Tor-Freigaben (SPEC.md 10.6): Freigabeliste in einer eigenen
// SQLite-Datenbank des Kontos fw-torablage, Chiffrate im eigenen Volume.
// Gespeichert wird nur, was Liste, Grenzen und Zähler brauchen: Kennung,
// Onion-Adresse (nur solange aktiv), Notiz des Betreibers, Zeiten, Grenze,
// Größe und die Zahl vollständiger und abgebrochener Downloads. Keine
// Adressen, keine Zeitpunkte einzelner Downloads außer dem letzten
// vollständigen, kein Dateiname, kein Passwort.

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sqlitex"
)

var migrations = []string{
	`CREATE TABLE schema_version (version INTEGER NOT NULL);
	CREATE TABLE freigabe (
		id TEXT PRIMARY KEY CHECK (length(id) = 16),
		onion TEXT NOT NULL DEFAULT '' CHECK (length(onion) IN (0, 56)),
		notiz TEXT NOT NULL DEFAULT '' CHECK (length(notiz) <= 80),
		angelegt INTEGER NOT NULL,
		tage INTEGER NOT NULL CHECK (tage BETWEEN 1 AND 31),
		ablauf INTEGER NOT NULL DEFAULT 0,
		grenze INTEGER NOT NULL CHECK (grenze IN (0, 1, 10)),
		groesse INTEGER NOT NULL CHECK (groesse >= 1),
		kopf INTEGER NOT NULL DEFAULT 0,
		status TEXT NOT NULL CHECK (status IN ('hochladen', 'aktiv', 'beendet')),
		grund TEXT NOT NULL DEFAULT '' CHECK (grund IN ('', 'ablauf', 'beendet', 'grenze', 'fehler')),
		beendet INTEGER NOT NULL DEFAULT 0,
		downloads INTEGER NOT NULL DEFAULT 0,
		abgebrochen INTEGER NOT NULL DEFAULT 0,
		zuletzt INTEGER NOT NULL DEFAULT 0
	) WITHOUT ROWID;`,
}

// Gründe für das Ende einer Freigabe.
const (
	GrundAblauf  = "ablauf"
	GrundBeendet = "beendet"
	GrundGrenze  = "grenze"
	GrundFehler  = "fehler"
)

// Status einer Freigabe.
const (
	StatusHochladen = "hochladen"
	StatusAktiv     = "aktiv"
	StatusBeendet   = "beendet"
)

// Freigabe ist ein Eintrag der Liste.
type Freigabe struct {
	ID          string `json:"id"`
	Onion       string `json:"onion,omitempty"`
	Notiz       string `json:"notiz"`
	Angelegt    int64  `json:"angelegt"`
	Tage        int    `json:"tage"`
	Ablauf      int64  `json:"ablauf"`
	Grenze      int    `json:"grenze"`
	Groesse     int64  `json:"groesse"`
	Hochgeladen int64  `json:"hochgeladen"`
	Status      string `json:"status"`
	Grund       string `json:"grund,omitempty"`
	Beendet     int64  `json:"beendet,omitempty"`
	Downloads   int    `json:"downloads"`
	Abgebrochen int    `json:"abgebrochen"`
	Zuletzt     int64  `json:"zuletzt,omitempty"`
	kopf        int64
}

// Neu sind die Angaben einer neuen Freigabe.
type Neu struct {
	Tage    int    `json:"tage"`
	Grenze  int    `json:"grenze"`
	Groesse int64  `json:"groesse"`
	Notiz   string `json:"notiz,omitempty"`
}

// Uebersicht ist die Antwort der Liste.
type Uebersicht struct {
	Freigaben []Freigabe `json:"freigaben"`
	Frei      uint64     `json:"frei"`
	Gesamt    uint64     `json:"gesamt"`
	Aktiv     int        `json:"aktiv"`
	MaxAktiv  int        `json:"max_aktiv"`
	// MaxJetzt ist die größte Datei, deren Chiffrat jetzt neben den offenen
	// Uploads in den Speicher passt (Befund F-03).
	MaxJetzt int64 `json:"max_jetzt"`
}

// rahmen ist der feste Mehrbedarf eines Chiffrats: tar-Rahmen (höchstens
// 64 KiB mit langem Namen) und age-Kopf (unter 1 KiB). Dazu kommen 16 Bytes je
// 64 KiB.
const rahmen = 128 << 10

// MaxKlartext ist die größte Datei, deren Chiffrat neben reserviert Bytes, die
// offene Uploads noch brauchen, und der Reserve in frei Bytes passt; Anlegen
// rechnet mit derselben Regel.
func MaxKlartext(frei uint64, reserviert int64) int64 {
	platz := int64(min(frei, 1<<62)) - platzReserve - reserviert - rahmen
	if platz <= 0 {
		return 0
	}
	return platz / 4097 * 4096
}

// passt meldet, ob ein Chiffrat dieser Größe neben den offenen Uploads und der
// Reserve in frei Bytes passt.
func passt(groesse int64, frei uint64, reserviert int64) bool {
	return groesse <= int64(min(frei, 1<<62))-platzReserve-reserviert
}

// offenerRest sind die Bytes, die ein laufender Upload noch schreiben wird. Was schon
// da ist, fehlt im freien Platz bereits.
func offenerRest(f Freigabe) int64 { return max(f.Groesse-f.Hochgeladen, 0) }

// Onions ist der Zugang zum Broker (onion.anlegen, onion.entfernen,
// onion.liste); im Test ersetzbar.
type Onions interface {
	Anlegen(ctx context.Context, id string) (adresse string, err error)
	Entfernen(ctx context.Context, id string) error
	Liste(ctx context.Context) ([]string, error)
}

// Fachfehler mit Meldung für die Verwaltung.
type Fehler struct{ Meldung string }

func (f *Fehler) Error() string { return f.Meldung }

func fachfehler(format string, a ...any) error { return &Fehler{Meldung: fmt.Sprintf(format, a...)} }

// ErrUnbekannt: keine solche Freigabe (oder nicht im passenden Zustand).
var ErrUnbekannt = &Fehler{Meldung: "Diese Freigabe gibt es nicht oder nicht mehr."}

// Ablage ist der laufende Dienst.
type Ablage struct {
	db     *sql.DB
	dir    string
	onions Onions
	// Platz liefert freien und gesamten Platz des Volumes.
	platz func() (frei, gesamt uint64, err error)
	now   func() time.Time
	logf  func(string, ...any)

	// mu ordnet alle Zustandswechsel (Anlegen, Aktivieren, Beenden, Abgleich).
	mu sync.Mutex
	// laufend zählt laufende Downloads je Freigabe (Reservierungen).
	laufend map[string]int
	// schreiber nennt je Upload den Teil, der zuletzt begonnen hat; nur er
	// darf schreiben. Fertig entzieht das Recht, bevor es prüft (Audit v2.3, N-7).
	schreibMu sync.Mutex
	schreiber map[string]*int
}

// schreiberSetzen gibt das Schreibrecht an einen neuen Teil (nil: niemand).
func (a *Ablage) schreiberSetzen(id string, s *int) {
	a.schreibMu.Lock()
	defer a.schreibMu.Unlock()
	if s == nil {
		delete(a.schreiber, id)
	} else {
		a.schreiber[id] = s
	}
}

// alsSchreiber führt f aus, solange s das Schreibrecht hat.
func (a *Ablage) alsSchreiber(id string, s *int, f func() error) error {
	a.schreibMu.Lock()
	defer a.schreibMu.Unlock()
	if a.schreiber[id] != s {
		return fachfehler("Der Upload wurde an anderer Stelle fortgesetzt oder abgeschlossen.")
	}
	return f()
}

// Optionen der Ablage.
type Optionen struct {
	DB     string
	Dir    string
	Onions Onions
	Platz  func() (frei, gesamt uint64, err error)
	Now    func() time.Time
	Logf   func(string, ...any)
}

// Oeffnen öffnet Datenbank und Verzeichnis.
func Oeffnen(o Optionen) (*Ablage, error) {
	db, err := sqlitex.Open(o.DB)
	if err != nil {
		return nil, err
	}
	if err := sqlitex.Migrate(db, migrations); err != nil {
		db.Close()
		return nil, err
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Logf == nil {
		o.Logf = func(string, ...any) {}
	}
	return &Ablage{db: db, dir: o.Dir, onions: o.Onions, platz: o.Platz, now: o.Now, logf: o.Logf, laufend: map[string]int{}, schreiber: map[string]*int{}}, nil
}

// Schliessen schließt die Datenbank.
func (a *Ablage) Schliessen() error { return a.db.Close() }

func (a *Ablage) pfad(id, endung string) string { return filepath.Join(a.dir, id+endung) }

const spalten = `id, onion, notiz, angelegt, tage, ablauf, grenze, groesse, kopf, status, grund, beendet, downloads, abgebrochen, zuletzt`

func scanFreigabe(sc interface{ Scan(...any) error }) (Freigabe, error) {
	var f Freigabe
	err := sc.Scan(&f.ID, &f.Onion, &f.Notiz, &f.Angelegt, &f.Tage, &f.Ablauf, &f.Grenze, &f.Groesse, &f.kopf,
		&f.Status, &f.Grund, &f.Beendet, &f.Downloads, &f.Abgebrochen, &f.Zuletzt)
	return f, err
}

func (a *Ablage) lies(ctx context.Context, id string) (Freigabe, error) {
	f, err := scanFreigabe(a.db.QueryRowContext(ctx, `SELECT `+spalten+` FROM freigabe WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return f, ErrUnbekannt
	}
	return f, err
}

// Liste liefert alle Einträge, neueste zuerst, mit dem Fortschritt laufender
// Uploads.
func (a *Ablage) Liste(ctx context.Context) (Uebersicht, error) {
	u := Uebersicht{Freigaben: []Freigabe{}, MaxAktiv: MaxAktiv}
	var reserviert int64
	rows, err := a.db.QueryContext(ctx, `SELECT `+spalten+` FROM freigabe ORDER BY angelegt DESC, id`)
	if err != nil {
		return u, err
	}
	defer rows.Close()
	for rows.Next() {
		f, err := scanFreigabe(rows)
		if err != nil {
			return u, err
		}
		switch f.Status {
		case StatusHochladen:
			if st, err := os.Stat(a.pfad(f.ID, ".teil")); err == nil {
				f.Hochgeladen = st.Size()
			}
			reserviert += offenerRest(f)
			u.Aktiv++
		case StatusAktiv:
			f.Hochgeladen = f.Groesse
			u.Aktiv++
		}
		u.Freigaben = append(u.Freigaben, f)
	}
	if err := rows.Err(); err != nil {
		return u, err
	}
	if a.platz != nil {
		var err error
		if u.Frei, u.Gesamt, err = a.platz(); err != nil {
			return u, err
		}
		u.MaxJetzt = MaxKlartext(u.Frei, reserviert)
	}
	return u, nil
}

// Anlegen beginnt eine Freigabe: Eintrag im Zustand „hochladen“ und leere
// Teildatei. Höchstens MaxAktiv Freigaben sind aktiv oder im Upload, und das
// Chiffrat muss neben den offenen Uploads in das Volume passen.
func (a *Ablage) Anlegen(ctx context.Context, n Neu) (string, error) {
	n.Notiz = strings.TrimSpace(n.Notiz)
	switch {
	case n.Tage < 1 || n.Tage > MaxTage:
		return "", fachfehler("Die Laufzeit muss zwischen 1 und %d Tagen liegen.", MaxTage)
	case !GueltigesLimit(n.Grenze):
		return "", fachfehler("Die Downloadgrenze ist ungültig.")
	case n.Groesse < 1:
		return "", fachfehler("Die Größe der Datei ist ungültig.")
	case len([]rune(n.Notiz)) > MaxNotiz || !druckbar(n.Notiz):
		return "", fachfehler("Die Notiz darf höchstens %d Zeichen ohne Steuerzeichen haben.", MaxNotiz)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	u, err := a.Liste(ctx)
	if err != nil {
		return "", err
	}
	if u.Aktiv >= MaxAktiv {
		return "", fachfehler("Es sind schon %d Freigaben aktiv; erst eine beenden.", MaxAktiv)
	}
	if a.platz != nil {
		var reserviert int64
		for _, f := range u.Freigaben {
			if f.Status == StatusHochladen {
				reserviert += offenerRest(f)
			}
		}
		if !passt(n.Groesse, u.Frei, reserviert) {
			return "", fachfehler("Die Datei passt nicht in den Speicher der Tor-Freigaben: Gerade passen Dateien bis %s. "+
				"Mehr Platz schaffen laufende Freigaben beenden oder den Speicher im Adminbereich unter „Tor-Freigaben“ vergrößern.", HoechstText(u.MaxJetzt))
		}
	}
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	id := hex.EncodeToString(b)
	if err := os.WriteFile(a.pfad(id, ".teil"), nil, 0o600); err != nil {
		return "", err
	}
	if _, err := a.db.ExecContext(ctx, `INSERT INTO freigabe (id, notiz, angelegt, tage, grenze, groesse, status) VALUES (?, ?, ?, ?, ?, ?, 'hochladen')`,
		id, n.Notiz, a.now().Unix(), n.Tage, n.Grenze, n.Groesse); err != nil {
		os.Remove(a.pfad(id, ".teil"))
		return "", err
	}
	return id, nil
}

// HoechstText nennt eine Höchstgröße abgerundet, damit sie sicher passt.
func HoechstText(n int64) string {
	if n >= 1_000_000_000 {
		z := n / 100_000_000
		return strconv.FormatInt(z/10, 10) + "," + strconv.FormatInt(z%10, 10) + " GB"
	}
	return strconv.FormatInt(n/1_000_000, 10) + " MB"
}

// platzReserve bleibt im Volume immer frei.
const platzReserve = 8 << 20

func druckbar(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) || r == ' ' || r == ' ' {
			return false
		}
	}
	return true
}

// Teil hängt einen Teil des Chiffrats an; ab muss der bisherigen Länge
// entsprechen (Wiederholung eines Teils nach einem Netzfehler: gleicher
// Versatz, dann wird ab dort neu geschrieben).
func (a *Ablage) Teil(ctx context.Context, id string, ab int64, r io.Reader) (int64, error) {
	if !GueltigeID(id) {
		return 0, ErrUnbekannt
	}
	// Zustand prüfen, öffnen und Schreibrecht übernehmen in einem Schritt mit
	// Fertig und Beenden. Ein neuer Teil löst einen hängenden älteren ab.
	ich := new(int)
	a.mu.Lock()
	f, err := a.lies(ctx, id)
	if err == nil && f.Status != StatusHochladen {
		err = ErrUnbekannt
	}
	if err != nil {
		a.mu.Unlock()
		return 0, err
	}
	d, err := os.OpenFile(a.pfad(id, ".teil"), os.O_WRONLY, 0)
	if err != nil {
		a.mu.Unlock()
		return 0, ErrUnbekannt
	}
	a.schreiberSetzen(id, ich)
	a.mu.Unlock()
	defer d.Close()
	defer a.alsSchreiber(id, ich, func() error { delete(a.schreiber, id); return nil })
	kuerzen := func() { a.alsSchreiber(id, ich, func() error { return d.Truncate(ab) }) }
	st, err := d.Stat()
	if err != nil {
		return 0, err
	}
	if ab < 0 || ab > st.Size() || ab > f.Groesse {
		return st.Size(), fachfehler("Der Teil passt nicht an die bisherige Länge %d.", st.Size())
	}
	if err := a.alsSchreiber(id, ich, func() error { return d.Truncate(ab) }); err != nil {
		return 0, err
	}
	n, err := io.Copy(&teilSchreiber{schreibe: func(b []byte, off int64) error {
		return a.alsSchreiber(id, ich, func() error { _, err := d.WriteAt(b, ab+off); return err })
	}}, io.LimitReader(r, min(MaxTeil, f.Groesse-ab)+1))
	if err != nil {
		kuerzen()
		return ab, err
	}
	if ab+n > f.Groesse {
		kuerzen()
		return ab, fachfehler("Der Upload ist länger als angekündigt.")
	}
	if err := d.Sync(); err != nil {
		return ab, err
	}
	// Fortschritt vermerken: Aufräumen verwirft nur Uploads, die eine Stunde
	// lang keinen Teil mehr bekommen haben (langsame Anschlüsse, Befund F-04).
	// Während des Uploads zählt zuletzt den letzten Teil; Fertig setzt es zurück.
	a.db.ExecContext(ctx, `UPDATE freigabe SET zuletzt = ? WHERE id = ? AND status = 'hochladen'`, a.now().Unix(), id)
	return ab + n, nil
}

// teilSchreiber schreibt fortlaufend über eine Funktion mit Versatz.
type teilSchreiber struct {
	schreibe func(b []byte, off int64) error
	off      int64
}

func (w *teilSchreiber) Write(b []byte) (int, error) {
	if err := w.schreibe(b, w.off); err != nil {
		return 0, err
	}
	w.off += int64(len(b))
	return len(b), nil
}

// Fertig schließt den Upload ab: Länge und age-Kopf prüfen, Onion-Dienst
// anlegen, Freigabe aktivieren. Die Laufzeit beginnt jetzt.
func (a *Ablage) Fertig(ctx context.Context, id string) (Freigabe, error) {
	if !GueltigeID(id) {
		return Freigabe{}, ErrUnbekannt
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	f, err := a.lies(ctx, id)
	if err != nil {
		return f, err
	}
	if f.Status != StatusHochladen {
		return f, ErrUnbekannt
	}
	a.schreiberSetzen(id, nil)
	teil := a.pfad(id, ".teil")
	st, err := os.Stat(teil)
	if err != nil {
		return f, ErrUnbekannt
	}
	if st.Size() != f.Groesse {
		return f, fachfehler("Der Upload ist unvollständig (%d von %d Bytes).", st.Size(), f.Groesse)
	}
	kopf, err := kopfLaenge(teil)
	if err != nil {
		a.verwerfen(ctx, id)
		return f, err
	}
	adr, err := a.onions.Anlegen(ctx, id)
	if err != nil {
		return f, fachfehler("Der Onion-Dienst ließ sich nicht anlegen; bitte erneut versuchen.")
	}
	if !GueltigeOnion(adr) {
		a.onions.Entfernen(ctx, id)
		return f, fachfehler("Der Onion-Dienst lieferte keine gültige Adresse.")
	}
	if err := os.Rename(teil, a.pfad(id, ".age")); err != nil {
		a.onions.Entfernen(ctx, id)
		return f, err
	}
	jetzt := a.now().Unix()
	if _, err := a.db.ExecContext(ctx, `UPDATE freigabe SET status = 'aktiv', onion = ?, kopf = ?, ablauf = ?, zuletzt = 0 WHERE id = ?`,
		adr, kopf, jetzt+int64(f.Tage)*86400, id); err != nil {
		a.onions.Entfernen(ctx, id)
		os.Rename(a.pfad(id, ".age"), teil)
		return f, err
	}
	return a.lies(ctx, id)
}

// verwerfen entfernt einen ungültigen Upload ganz.
func (a *Ablage) verwerfen(ctx context.Context, id string) {
	os.Remove(a.pfad(id, ".teil"))
	a.db.ExecContext(ctx, `DELETE FROM freigabe WHERE id = ? AND status = 'hochladen'`, id)
}

// Beenden beendet eine Freigabe vorzeitig (Betreiber) oder bricht einen
// Upload ab.
func (a *Ablage) Beenden(ctx context.Context, id string) error {
	if !GueltigeID(id) {
		return ErrUnbekannt
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	f, err := a.lies(ctx, id)
	if err != nil {
		return err
	}
	switch f.Status {
	case StatusHochladen:
		a.verwerfen(ctx, id)
		return nil
	case StatusAktiv:
		return a.beendenGesperrt(ctx, id, GrundBeendet)
	}
	return ErrUnbekannt
}

// beendenGesperrt löscht Chiffrat und Onion-Dienst sofort; Eintrag und
// Zähler bleiben Aufbewahren lang sichtbar. Schlägt das Entfernen des
// Onion-Dienstes fehl, holt der Abgleich es nach. a.mu ist gesperrt.
func (a *Ablage) beendenGesperrt(ctx context.Context, id, grund string) error {
	if err := os.Remove(a.pfad(id, ".age")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err := a.db.ExecContext(ctx, `UPDATE freigabe SET status = 'beendet', onion = '', grund = ?, beendet = ? WHERE id = ? AND status = 'aktiv'`,
		grund, a.now().Unix(), id); err != nil {
		return err
	}
	if err := a.onions.Entfernen(ctx, id); err != nil {
		a.logf("Onion-Dienst einer Freigabe nicht entfernt; der Abgleich wiederholt es")
	}
	return nil
}

// Aufraeumen beendet abgelaufene Freigaben, verwirft liegengebliebene
// Uploads (älter als eine Stunde) und löscht beendete Einträge nach
// Aufbewahren.
func (a *Ablage) Aufraeumen(ctx context.Context) error {
	jetzt := a.now()
	a.mu.Lock()
	defer a.mu.Unlock()
	ids, err := a.ids(ctx, `SELECT id FROM freigabe WHERE status = 'aktiv' AND ablauf <= ?`, jetzt.Unix())
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := a.beendenGesperrt(ctx, id, GrundAblauf); err != nil {
			return err
		}
	}
	voll, err := a.ids(ctx, `SELECT id FROM freigabe WHERE status = 'aktiv' AND grenze > 0 AND downloads >= grenze AND zuletzt <= ?`, jetzt.Add(-Nachlauf).Unix())
	if err != nil {
		return err
	}
	for _, id := range voll {
		if err := a.beendenGesperrt(ctx, id, GrundGrenze); err != nil {
			return err
		}
	}
	alt, err := a.ids(ctx, `SELECT id FROM freigabe WHERE status = 'hochladen' AND max(angelegt, zuletzt) <= ?`, jetzt.Add(-time.Hour).Unix())
	if err != nil {
		return err
	}
	for _, id := range alt {
		a.verwerfen(ctx, id)
	}
	_, err = a.db.ExecContext(ctx, `DELETE FROM freigabe WHERE status = 'beendet' AND beendet <= ?`, jetzt.Add(-Aufbewahren).Unix())
	return err
}

// Abgleichen bringt Onion-Dienste und Dateien in Einklang mit der Liste:
// Dienste ohne aktive Freigabe werden entfernt, Dateien ohne Eintrag
// gelöscht, aktive Freigaben ohne Dienst oder Chiffrat beendet.
func (a *Ablage) Abgleichen(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	aktiv, err := a.ids(ctx, `SELECT id FROM freigabe WHERE status = 'aktiv'`)
	if err != nil {
		return err
	}
	offen, err := a.ids(ctx, `SELECT id FROM freigabe WHERE status = 'hochladen'`)
	if err != nil {
		return err
	}
	ist := map[string]bool{}
	for _, id := range aktiv {
		ist[id] = true
	}
	dienste, err := a.onions.Liste(ctx)
	if err != nil {
		return err
	}
	vorhanden := map[string]bool{}
	for _, id := range dienste {
		vorhanden[id] = true
		if !ist[id] {
			if err := a.onions.Entfernen(ctx, id); err != nil {
				return err
			}
		}
	}
	for _, id := range aktiv {
		_, ferr := os.Stat(a.pfad(id, ".age"))
		if !vorhanden[id] || ferr != nil {
			a.logf("Aktive Freigabe ohne Onion-Dienst oder Datei beendet")
			if err := a.beendenGesperrt(ctx, id, GrundFehler); err != nil {
				return err
			}
		}
	}
	erlaubt := map[string]bool{}
	for _, id := range aktiv {
		erlaubt[id+".age"] = true
	}
	for _, id := range offen {
		erlaubt[id+".teil"] = true
	}
	ents, err := os.ReadDir(a.dir)
	if err != nil {
		return err
	}
	for _, e := range ents {
		n := e.Name()
		if (strings.HasSuffix(n, ".age") || strings.HasSuffix(n, ".teil")) && !erlaubt[n] {
			os.Remove(filepath.Join(a.dir, n))
		}
	}
	return nil
}

func (a *Ablage) ids(ctx context.Context, q string, args ...any) ([]string, error) {
	rows, err := a.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// Nachlauf ist die Zeit zwischen dem letzten erlaubten Download und dem Ende
// der Freigabe. Die Ablage hat das Chiffrat dann an Tor übergeben, Tor liefert
// aus seinen Puffern aber noch aus; endete der Onion-Dienst sofort, risse der
// Download kurz vor dem Ende ab (Laborbefund v2.0).
const Nachlauf = 2 * time.Minute

// Laufen räumt jede halbe Minute auf und gleicht jede fünfte Minute ab.
func (a *Ablage) Laufen(ctx context.Context) {
	takt := time.NewTicker(30 * time.Second)
	defer takt.Stop()
	if err := a.Abgleichen(ctx); err != nil {
		a.logf("Abgleich: %v", err)
	}
	for n := 1; ; n++ {
		if err := a.Aufraeumen(ctx); err != nil {
			a.logf("Aufräumen: %v", err)
		}
		if n%10 == 0 {
			if err := a.Abgleichen(ctx); err != nil {
				a.logf("Abgleich: %v", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-takt.C:
		}
	}
}

// Kopfzeilen eines age-Chiffrats mit Passwort (age-encryption.org/v1).
var (
	ageAnfang  = []byte("age-encryption.org/v1\n")
	ageScrypt  = []byte("-> scrypt ")
	ageMACZeil = []byte("\n--- ")
)

// kopfLaenge prüft, dass die Datei ein age-Chiffrat mit genau einem
// scrypt-Eintrag ist, und liefert die Länge von Kopf und Nonce: Bis dorthin
// darf die Ablage ungezählt ausliefern, damit der Empfänger das Passwort
// vor dem Download prüft. Inhalt gibt es dabei keinen.
func kopfLaenge(pfad string) (int64, error) {
	d, err := os.Open(pfad)
	if err != nil {
		return 0, err
	}
	defer d.Close()
	b := make([]byte, 4096)
	n, _ := io.ReadFull(d, b)
	return KopfLaengeVon(b[:n])
}

// KopfLaengeVon prüft den Anfang eines Chiffrats (siehe kopfLaenge).
func KopfLaengeVon(b []byte) (int64, error) {
	ungueltig := fachfehler("Die Datei ist kein mit Passwort verschlüsseltes age-Chiffrat; der Upload wurde verworfen.")
	if !bytes.HasPrefix(b, ageAnfang) || !bytes.HasPrefix(b[len(ageAnfang):], ageScrypt) {
		return 0, ungueltig
	}
	i := bytes.Index(b, ageMACZeil)
	if i < 0 {
		return 0, ungueltig
	}
	// Genau ein Eintrag: der scrypt-Eintrag direkt nach der Versionszeile.
	if bytes.Count(b[:i], []byte("\n-> ")) != 1 {
		return 0, ungueltig
	}
	j := bytes.IndexByte(b[i+1:], '\n')
	if j < 0 {
		return 0, ungueltig
	}
	ende := int64(i + 1 + j + 1 + 16)
	if ende > int64(len(b)) {
		return 0, ungueltig
	}
	return ende, nil
}
