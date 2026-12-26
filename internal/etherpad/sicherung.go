package etherpad

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"

	_ "modernc.org/sqlite" // SQLite ohne cgo (BSD-3-Clause)

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// Adapter ist der Sicherungsadapter für Etherpad (SPEC.md 17): alle Pads mit
// Revisionen, pseudonymen Autoren, Fristen, Sperren und Zählern. Für einen
// konsistenten Stand wird Etherpad kurz gestoppt (ueberdb puffert
// Schreibvorgänge im Speicher); danach entsteht mit VACUUM INTO eine
// kompakte Kopie ohne freigegebene Seiten. Sie geht im Vollbackup als Strom
// vom Arbeitsordner aus hinaus, gleich wie groß sie ist. Nach einer
// Wiederherstellung entfernt das Plugin abgelaufene Pads, bevor Etherpad
// Anfragen annimmt.
type Adapter struct {
	Steuerung Steuerung
	// Grenze ist die höchste Größe (Standard sicherung.MaxKleinesArchiv).
	Grenze int64
	// Datenbank (leer: Produktivpfad); im Test ersetzbar.
	Datenbank string
	// Arbeit und Bereit sind die Arbeitsordner (leer: Produktivpfade).
	Arbeit, Bereit string
}

func (Adapter) Name() string  { return "etherpad" }
func (Adapter) Titel() string { return "Etherpad (Pads mit Revisionen, Fristen, Sperren und Zählern)" }
func (Adapter) Schema() int   { return 1 }

const (
	sDB      = "etherpad.db"
	sVersion = "version.json"
)

func (a Adapter) db() string {
	if a.Datenbank != "" {
		return a.Datenbank
	}
	return DataDir + "/etherpad.db"
}

func (a Adapter) grenze() int64 {
	if a.Grenze > 0 {
		return a.Grenze
	}
	return sicherung.MaxKleinesArchiv
}

// kopie stoppt Etherpad, legt eine kompakte Kopie in den Arbeitsordner und
// startet es wieder; weg löscht sie und ist nie nil.
func (a Adapter) kopie(ctx context.Context) (pfad string, weg func(), err error) {
	weg = func() {}
	if !Installiert() && a.Datenbank == "" {
		return "", weg, errors.New("Etherpad ist nicht eingerichtet")
	}
	if _, err := os.Stat(a.db()); err != nil {
		return "", weg, err
	}
	dir := a.Arbeit
	if dir == "" {
		dir = sicherung.VollArbeit
	}
	if pfad, err = sicherung.ArbeitsDatei(dir, sDB); err != nil {
		return "", weg, err
	}
	weg = func() { os.Remove(pfad) }
	if a.Datenbank == "" {
		if err := a.Steuerung.systemctl(ctx, "stop", Unit); err != nil {
			return "", weg, err
		}
		defer a.Steuerung.systemctl(context.Background(), "start", Unit)
	}
	quelle, err := sql.Open("sqlite", "file:"+a.db()+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return "", weg, err
	}
	_, err = quelle.ExecContext(ctx, `VACUUM INTO ?`, pfad)
	quelle.Close()
	if err != nil {
		return "", weg, fmt.Errorf("Etherpad-Datenbank nicht kopierbar: %w", err)
	}
	return pfad, weg, pruefeDB(ctx, pfad)
}

func versionDatei() sicherung.Datei {
	b, _ := json.Marshal(map[string]string{"etherpad": InstallierteVersion()})
	return sicherung.Datei{Name: sVersion, Daten: b}
}

// Sichern liefert den Stand für eine kleine Sicherung.
func (a Adapter) Sichern(ctx context.Context) ([]sicherung.Datei, error) {
	p, weg, err := a.kopie(ctx)
	defer weg()
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(p); err != nil {
		return nil, err
	} else if st.Size() > a.grenze() {
		return nil, sicherung.ErrZuGross
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	return []sicherung.Datei{{Name: sDB, Daten: b}, versionDatei()}, nil
}

// Gross: Die Datenbank ist im Vollbackup ein Strom.
func (Adapter) Gross(d string) bool { return d == sDB }

// StromSichern sichert ohne Größengrenze. Etherpad steht nur für die Kopie.
func (a Adapter) StromSichern(ctx context.Context) ([]sicherung.Datei, []sicherung.Quelle, func(), error) {
	p, weg, err := a.kopie(ctx)
	if err != nil {
		return nil, nil, weg, err
	}
	q, err := sicherung.DateiQuelle(sDB, p)
	if err != nil {
		return nil, nil, weg, err
	}
	return []sicherung.Datei{versionDatei()}, []sicherung.Quelle{q}, weg, nil
}

// BuendelVersion liest die Etherpad-Version eines gepackten Bündels.
func BuendelVersion(archiv string) (string, error) {
	f, err := os.Open(archiv)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var i Info
	err = Lies(f, true, func(e Eintrag) error {
		if e.Rel != MetaDir+"/BUNDLE.json" {
			return nil
		}
		return json.Unmarshal(e.Data, &i)
	})
	if err == nil && i.Etherpad == "" {
		err = errors.New("Etherpad-Bündel ohne Version")
	}
	return i.Etherpad, err
}

// InstallierteVersion liest die Etherpad-Version aus BUNDLE.json.
func InstallierteVersion() string {
	b, err := os.ReadFile(filepath.Join(CodeLink, MetaDir, "BUNDLE.json"))
	if err != nil {
		return ""
	}
	var i Info
	if json.Unmarshal(b, &i) != nil {
		return ""
	}
	return i.Etherpad
}

// pruefeDB verlangt genau die Tabelle des Etherpad-Treibers und eine
// fehlerfreie Integritätsprüfung.
func pruefeDB(ctx context.Context, p string) error {
	db, err := sql.Open("sqlite", "file:"+p+"?mode=ro")
	if err != nil {
		return err
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, `SELECT type, name, coalesce(sql, '') FROM sqlite_master ORDER BY name`)
	if err != nil {
		return fmt.Errorf("%w: keine SQLite-Datenbank", sicherung.ErrInhalt)
	}
	var objekte []string
	for rows.Next() {
		var t, n, s string
		if err := rows.Scan(&t, &n, &s); err != nil {
			rows.Close()
			return err
		}
		objekte = append(objekte, t+":"+n+":"+strings.Join(strings.Fields(s), " "))
	}
	rows.Close()
	soll := []string{"index:sqlite_autoindex_store_1:", "table:store:CREATE TABLE store (key TEXT PRIMARY KEY, value TEXT)"}
	if strings.Join(objekte, "|") != strings.Join(soll, "|") {
		return fmt.Errorf("%w: unerwartete Tabellen in der Etherpad-Datenbank", sicherung.ErrInhalt)
	}
	var ok string
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&ok); err != nil || ok != "ok" {
		return fmt.Errorf("%w: Etherpad-Datenbank beschädigt", sicherung.ErrInhalt)
	}
	return nil
}

// PruefenKlein prüft die Version. Eine Sicherung einer neueren
// Etherpad-Hauptversion wird abgelehnt.
func (a Adapter) PruefenKlein(k sicherung.Komponente, klein map[string][]byte) error {
	if k.Schema != a.Schema() {
		return sicherung.ErrVersion
	}
	vj, ok := klein[sVersion]
	if !ok || len(klein) != 1 {
		return sicherung.ErrInhalt
	}
	var v map[string]string
	if json.Unmarshal(vj, &v) != nil || len(v) != 1 {
		return sicherung.ErrFormat
	}
	if inst, ver := InstallierteVersion(), v["etherpad"]; inst != "" && ver != "" && hauptversion(ver) > hauptversion(inst) {
		return sicherung.ErrVersion
	}
	return nil
}

func (a Adapter) bereitDatei() string {
	dir := a.Bereit
	if dir == "" {
		dir = sicherung.BereitOrdner
	}
	return filepath.Join(dir, sDB)
}

// BereitDir: Die Datenbank wird neben ihrem Ziel eingesetzt; dort muss sie
// neben die bisherige passen.
func (a Adapter) BereitDir(string) string { return filepath.Dir(a.db()) }

// Bereitstellen nimmt die Datenbank in den Arbeitsordner auf und prüft Format
// und Integrität.
func (a Adapter) Bereitstellen(ctx context.Context, d string, r io.Reader, nurPruefen bool) error {
	if d != sDB {
		return sicherung.ErrInhalt
	}
	p, err := sicherung.BereitDatei(filepath.Dir(a.bereitDatei()), sDB, nurPruefen)
	if err != nil {
		return err
	}
	if err := sicherung.DateiBereitstellen(p, r); err != nil {
		return err
	}
	if nurPruefen {
		defer os.Remove(p)
	}
	return pruefeDB(ctx, p)
}

// Verwerfen entfernt Bereitgestelltes.
func (a Adapter) Verwerfen() { os.Remove(a.bereitDatei()) }

func hauptversion(v string) int {
	n, _ := strconv.Atoi(strings.SplitN(v, ".", 2)[0])
	return n
}

// WiederherstellenBereit ersetzt die Datenbank bei gestopptem Etherpad. Beim
// Start entfernt das Plugin abgelaufene Pads vor der Freigabe (SPEC.md 11.2,
// 17.5).
func (a Adapter) WiederherstellenBereit(ctx context.Context, _ map[string][]byte) error {
	if !Installiert() && a.Datenbank == "" {
		return errors.New("Etherpad ist auf diesem Server nicht gewählt")
	}
	f, err := os.Open(a.bereitDatei())
	if err != nil {
		return errors.New("Etherpad-Datenbank ist nicht bereitgestellt")
	}
	defer f.Close()
	uid, gid := os.Getuid(), os.Getgid()
	if a.Datenbank == "" {
		u, err := user.Lookup(Konto)
		if err != nil {
			return err
		}
		uid, _ = strconv.Atoi(u.Uid)
		gid, _ = strconv.Atoi(u.Gid)
		if err := a.Steuerung.systemctl(ctx, "stop", Unit); err != nil {
			return err
		}
	}
	for _, rest := range sicherung.MitJournal(a.db())[1:] {
		if err := os.Remove(rest); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if _, err := sysx.WriteReaderAtomic(a.db(), f, 0o600, uid, gid); err != nil {
		return err
	}
	if a.Datenbank == "" {
		return a.Steuerung.systemctl(ctx, "start", Unit)
	}
	return nil
}

// RueckwegAnlegen hält Etherpad an und sichert seine Datenbank.
func (a Adapter) RueckwegAnlegen(ctx context.Context, dir string) error {
	if !Installiert() && a.Datenbank == "" {
		return errors.New("Etherpad ist auf diesem Server nicht gewählt")
	}
	if err := a.dienst(ctx, "stop"); err != nil {
		return err
	}
	return sicherung.DateienSichern(dir, sicherung.MitJournal(a.db())...)
}

func (a Adapter) Zuruecknehmen(ctx context.Context, dir string) error {
	if err := a.dienst(ctx, "stop"); err != nil {
		return err
	}
	return sicherung.DateienZurueck(dir)
}

func (a Adapter) Freigeben(ctx context.Context) error { return a.dienst(ctx, "start") }
func (Adapter) RueckwegEntfernen() error              { return nil }

func (a Adapter) dienst(ctx context.Context, verb string) error {
	if a.Datenbank != "" || !Installiert() {
		return nil
	}
	return a.Steuerung.systemctl(ctx, verb, Unit)
}
