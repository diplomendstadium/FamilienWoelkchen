package etherpad

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"

	_ "modernc.org/sqlite" // SQLite ohne cgo (BSD-3-Clause)

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
)

// Adapter ist der Sicherungsadapter für Etherpad (SPEC.md 17): alle Pads mit
// Revisionen, pseudonymen Autoren, Fristen, Sperren und Zählern. Für einen
// konsistenten Stand wird Etherpad kurz gestoppt (ueberdb puffert
// Schreibvorgänge im Speicher); danach entsteht mit VACUUM INTO eine
// kompakte Kopie ohne freigegebene Seiten. Nach einer Wiederherstellung
// entfernt das Plugin abgelaufene Pads, bevor Etherpad Anfragen annimmt.
type Adapter struct {
	Steuerung Steuerung
	// Grenze ist die höchste Größe (Standard sicherung.MaxKleinesArchiv).
	Grenze int64
	// Datenbank (leer: Produktivpfad); im Test ersetzbar.
	Datenbank string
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

// Sichern stoppt Etherpad, erzeugt eine kompakte Kopie und startet es wieder.
func (a Adapter) Sichern(ctx context.Context) ([]sicherung.Datei, error) {
	if !Installiert() && a.Datenbank == "" {
		return nil, errors.New("Etherpad ist nicht eingerichtet")
	}
	if st, err := os.Stat(a.db()); err != nil {
		return nil, err
	} else if st.Size() > a.grenze() {
		return nil, sicherung.ErrZuGross
	}
	if a.Datenbank == "" {
		if err := a.Steuerung.systemctl(ctx, "stop", Unit); err != nil {
			return nil, err
		}
		defer a.Steuerung.systemctl(context.Background(), "start", Unit)
	}
	tmp, err := os.MkdirTemp("", "fw-etherpad-sicherung-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	ziel := filepath.Join(tmp, sDB)
	quelle, err := sql.Open("sqlite", "file:"+a.db()+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	_, err = quelle.ExecContext(ctx, `VACUUM INTO ?`, ziel)
	quelle.Close()
	if err != nil {
		return nil, fmt.Errorf("Etherpad-Datenbank nicht kopierbar: %w", err)
	}
	b, err := os.ReadFile(ziel)
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > a.grenze() {
		return nil, sicherung.ErrZuGross
	}
	if err := pruefeDB(ctx, ziel); err != nil {
		return nil, err
	}
	vj, _ := json.Marshal(map[string]string{"etherpad": InstallierteVersion()})
	return []sicherung.Datei{{Name: sDB, Daten: b}, {Name: sVersion, Daten: vj}}, nil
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

func (a Adapter) lese(dateien map[string][]byte) ([]byte, string, error) {
	b, ok := dateien[sDB]
	vj, ok2 := dateien[sVersion]
	if !ok || !ok2 || len(dateien) != 2 || int64(len(b)) > a.grenze() {
		return nil, "", sicherung.ErrInhalt
	}
	var v map[string]string
	if json.Unmarshal(vj, &v) != nil || len(v) != 1 {
		return nil, "", sicherung.ErrFormat
	}
	return b, v["etherpad"], nil
}

// Pruefen prüft Datenbankformat und Version, ohne etwas zu ändern. Eine
// Sicherung einer neueren Etherpad-Hauptversion wird abgelehnt.
func (a Adapter) Pruefen(k sicherung.Komponente, dateien map[string][]byte) error {
	if k.Schema != a.Schema() {
		return sicherung.ErrVersion
	}
	b, ver, err := a.lese(dateien)
	if err != nil {
		return err
	}
	if inst := InstallierteVersion(); inst != "" && ver != "" && hauptversion(ver) > hauptversion(inst) {
		return sicherung.ErrVersion
	}
	tmp, err := os.MkdirTemp("", "fw-etherpad-pruefen-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	p := filepath.Join(tmp, sDB)
	if err := os.WriteFile(p, b, 0o600); err != nil {
		return err
	}
	return pruefeDB(context.Background(), p)
}

func hauptversion(v string) int {
	n, _ := strconv.Atoi(strings.SplitN(v, ".", 2)[0])
	return n
}

// Wiederherstellen ersetzt die Datenbank bei gestopptem Etherpad. Beim Start
// entfernt das Plugin abgelaufene Pads vor der Freigabe (SPEC.md 11.2, 17.5).
func (a Adapter) Wiederherstellen(ctx context.Context, dateien map[string][]byte) error {
	b, _, err := a.lese(dateien)
	if err != nil {
		return err
	}
	if !Installiert() && a.Datenbank == "" {
		return errors.New("Etherpad ist auf diesem Server nicht gewählt")
	}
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
	if err := sicherung.SQLiteErsetzen(a.db(), b, uid, gid); err != nil {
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
