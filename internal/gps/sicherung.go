package gps

// Sicherung und Wiederherstellung von GPS (SPEC.md 17.1): Geräte mit den
// Prüfwerten ihrer Passwörter, der Schlüssel dieser Prüfwerte und laufende
// Freigabelinks. So senden die Handys nach einer Wiederherstellung weiter,
// ohne dass jemand etwas an ihnen ändert. Die Standorte gehören nie dazu: Sie
// werden nach 24 Stunden gelöscht, und eine Sicherung hielte sie länger fest.

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/user"
	"strconv"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// SicherungAdapter sichert den Ortungsdienst.
type SicherungAdapter struct {
	// Pfade (leer: Produktivpfade); im Test ersetzbar. Mit gesetzter
	// Datenbank entfallen Dienststeuerung und Eigentümerwechsel.
	Datenbank, Schluessel string
	Now                   func() time.Time
}

func (SicherungAdapter) Name() string { return "gps" }
func (SicherungAdapter) Titel() string {
	return "GPS (Geräte mit ihren Zugängen und laufende Freigabelinks, ohne Standorte)"
}
func (SicherungAdapter) Schema() int { return 1 }

const (
	sDB         = "ortung.db"
	sSchluessel = "geraete.key"
	sMaxDB      = 64 << 20
	sMinKey     = 32
)

func (a SicherungAdapter) pfade() (db, key string) {
	db, key = a.Datenbank, a.Schluessel
	if db == "" {
		db = OrtungDB
	}
	if key == "" {
		key = SchluesselPfad
	}
	return
}

func (a SicherungAdapter) jetzt() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

// Installiert meldet, ob GPS gewählt ist. Fehlt seine Datenbank, scheitert die
// Sicherung sichtbar, statt GPS still auszulassen.
func Installiert() bool { return LiesWahl(WahlPfad) }

// Sichern kopiert die Datenbank ohne Standorte im laufenden Betrieb.
func (a SicherungAdapter) Sichern(ctx context.Context) ([]sicherung.Datei, error) {
	dbp, keyp := a.pfade()
	k, err := os.ReadFile(keyp)
	if err != nil || len(k) < sMinKey {
		return nil, errors.New("Schlüssel der GPS-Geräte nicht lesbar")
	}
	jetzt := a.jetzt().Unix()
	b, err := sicherung.SQLiteKopie(ctx, dbp, sMaxDB, func(ctx context.Context, db *sql.DB) error { return bereinigeKopie(ctx, db, jetzt) })
	if err != nil {
		return nil, err
	}
	return []sicherung.Datei{{Name: sDB, Daten: b}, {Name: sSchluessel, Daten: []byte(hex.EncodeToString(k))}}, nil
}

func bereinigeKopie(ctx context.Context, db *sql.DB, jetzt int64) error {
	if _, err := db.ExecContext(ctx, `DELETE FROM punkt`); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, `DELETE FROM freigabe WHERE ende <= ?`, jetzt)
	return err
}

func (a SicherungAdapter) lese(dateien map[string][]byte) (b, k []byte, err error) {
	b, ok := dateien[sDB]
	h, ok2 := dateien[sSchluessel]
	if !ok || !ok2 || len(dateien) != 2 || len(b) > sMaxDB {
		return nil, nil, sicherung.ErrInhalt
	}
	if k, err = hex.DecodeString(string(h)); err != nil || len(k) < sMinKey || len(k) > 64 {
		return nil, nil, fmt.Errorf("%w (GPS: Schlüssel der Geräte)", sicherung.ErrInhalt)
	}
	return b, k, nil
}

// Pruefen prüft Schlüssel und Datenbankschema, ohne etwas zu ändern.
func (a SicherungAdapter) Pruefen(k sicherung.Komponente, dateien map[string][]byte) error {
	if k.Schema != a.Schema() {
		return sicherung.ErrVersion
	}
	b, _, err := a.lese(dateien)
	if err != nil {
		return err
	}
	return sicherung.SQLitePruefen(context.Background(), b, migrationen)
}

// Wiederherstellen ersetzt Datenbank und Schlüssel bei gestopptem Dienst.
// Abgelaufene Links entfernt der Dienst nach dem Start.
func (a SicherungAdapter) Wiederherstellen(ctx context.Context, dateien map[string][]byte) error {
	b, k, err := a.lese(dateien)
	if err != nil {
		return err
	}
	if a.Datenbank == "" && !LiesWahl(WahlPfad) {
		return errors.New("GPS ist auf diesem Server nicht gewählt")
	}
	uid, gid := os.Geteuid(), os.Getegid()
	if a.Datenbank == "" {
		u, err := user.Lookup(OrtungKonto)
		if err != nil {
			return err
		}
		uid, _ = strconv.Atoi(u.Uid)
		gid, _ = strconv.Atoi(u.Gid)
	}
	if err := a.dienst(ctx, "stop"); err != nil {
		return err
	}
	dbp, keyp := a.pfade()
	if err := sicherung.DateiErsetzen(keyp, k, os.Geteuid(), os.Getegid()); err != nil {
		return err
	}
	if err := sicherung.SQLiteErsetzen(dbp, b, uid, gid); err != nil {
		return err
	}
	return a.dienst(ctx, "start")
}

// RueckwegAnlegen hält den Dienst an (erst den Socket) und sichert Datenbank
// und Schlüssel.
func (a SicherungAdapter) RueckwegAnlegen(ctx context.Context, dir string) error {
	if err := a.dienst(ctx, "stop"); err != nil {
		return err
	}
	dbp, keyp := a.pfade()
	return sicherung.DateienSichern(dir, append(sicherung.MitJournal(dbp), keyp)...)
}

func (a SicherungAdapter) Zuruecknehmen(ctx context.Context, dir string) error {
	if err := a.dienst(ctx, "stop"); err != nil {
		return err
	}
	return sicherung.DateienZurueck(dir)
}

func (a SicherungAdapter) Freigeben(ctx context.Context) error { return a.dienst(ctx, "start") }
func (SicherungAdapter) RueckwegEntfernen() error              { return nil }

func (a SicherungAdapter) dienst(ctx context.Context, verb string) error {
	if a.Datenbank != "" || !LiesWahl(WahlPfad) {
		return nil
	}
	for _, u := range []string{OrtungSocketUnit, OrtungUnit} {
		r, err := sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{verb, u}, Timeout: 90 * time.Second})
		if err != nil {
			return err
		}
		if r.ExitCode != 0 {
			return fmt.Errorf("systemctl %s %s: Exitcode %d", verb, u, r.ExitCode)
		}
	}
	return nil
}
