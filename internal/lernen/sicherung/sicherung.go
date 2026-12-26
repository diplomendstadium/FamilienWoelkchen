// Package sicherung sichert die Lernspiele (SPEC.md 17.1): Konten mit
// Prüfwerten der Passwörter, Spielstände, Spieltage, Stapel mit den
// Prüfwerten der Einladungscodes und den Schlüssel dieser Prüfwerte. Damit
// gelten verteilte, noch nicht abgelaufene Codes auch auf einem neu
// installierten Server. Sicherungen vor v2.9 enthalten den Schlüssel nicht;
// ihre offenen Codes gelten nur auf dem Server, der sie erzeugt hat.
// Anmeldungen stehen nur im Arbeitsspeicher des Dienstes und enden mit der
// Wiederherstellung.
package sicherung

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/user"
	"strconv"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/lernen"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// Adapter sichert die Datenbank der Lernspiele.
type Adapter struct {
	// Datenbank (leer: Produktivpfad); im Test ersetzbar. Mit gesetzter
	// Datenbank entfallen Auswahlprüfung, Dienststeuerung und
	// Eigentümerwechsel.
	Datenbank string
	// Schluessel ist die Datei mit dem Schlüssel der Einladungscodes (leer:
	// Produktivpfad).
	Schluessel string
}

func (Adapter) Name() string { return "lernen" }
func (Adapter) Titel() string {
	return "Lernspiele (Konten, Spielstände, Einladungscodes)"
}
func (Adapter) Schema() int { return 1 }

const (
	sDB = "lernen.db"
	// sSchluessel ist der Schlüssel der Einladungscodes, hexadezimal.
	sSchluessel = "codes.key"
	maxBytes    = 256 << 20
)

// AusschlussAnmeldungen steht im Manifest, wenn die Lernspiele dabei sind.
const AusschlussAnmeldungen = "Lernspiele: Anmeldungen (alle melden sich einmal neu an; Konten, Spielstände und offene Einladungscodes sind enthalten)"

func (a Adapter) schluessel() string {
	if a.Schluessel != "" {
		return a.Schluessel
	}
	return lernen.SchluesselPfad
}

func (a Adapter) db() string {
	if a.Datenbank != "" {
		return a.Datenbank
	}
	return lernen.DBPfad
}

// Sichern kopiert die Datenbank konsistent im laufenden Betrieb.
func (a Adapter) Sichern(ctx context.Context) ([]sicherung.Datei, error) {
	if a.Datenbank == "" && !lernen.Gewaehlt() {
		return nil, errors.New("Lernspiele sind nicht gewählt")
	}
	b, err := sicherung.SQLiteKopie(ctx, a.db(), maxBytes, nil)
	if err != nil {
		return nil, err
	}
	k, err := os.ReadFile(a.schluessel())
	if err != nil || len(k) < lernen.SchluesselLaenge {
		return nil, errors.New("Schlüssel der Einladungscodes nicht lesbar")
	}
	return []sicherung.Datei{{Name: sDB, Daten: b}, {Name: sSchluessel, Daten: []byte(hex.EncodeToString(k))}}, nil
}

// lese liefert Datenbank und Schlüssel (nil: Sicherung vor v2.9).
func (a Adapter) lese(dateien map[string][]byte) (b, k []byte, err error) {
	b, ok := dateien[sDB]
	want := 1
	if h, da := dateien[sSchluessel]; da {
		want++
		if k, err = hex.DecodeString(string(h)); err != nil || len(k) < lernen.SchluesselLaenge || len(k) > 64 {
			return nil, nil, fmt.Errorf("%w (Lernspiele: Schlüssel der Einladungscodes)", sicherung.ErrInhalt)
		}
	}
	if !ok || len(dateien) != want || len(b) > maxBytes {
		return nil, nil, sicherung.ErrInhalt
	}
	return b, k, nil
}

// Pruefen prüft Integrität und Schema, ohne etwas zu ändern.
func (a Adapter) Pruefen(k sicherung.Komponente, dateien map[string][]byte) error {
	if k.Schema != a.Schema() {
		return sicherung.ErrVersion
	}
	b, _, err := a.lese(dateien)
	if err != nil {
		return err
	}
	return sicherung.SQLitePruefen(context.Background(), b, lernen.Migrationen())
}

// Wiederherstellen ersetzt die Datenbank bei gestopptem Dienst. Sind die
// Lernspiele auf diesem Server nicht gewählt, bricht sie ab: erst wählen,
// dann wiederherstellen.
func (a Adapter) Wiederherstellen(ctx context.Context, dateien map[string][]byte) error {
	b, k, err := a.lese(dateien)
	if err != nil {
		return err
	}
	schluessel := func() error {
		if k == nil {
			return nil
		}
		return sicherung.DateiErsetzen(a.schluessel(), k, os.Geteuid(), os.Getegid())
	}
	if a.Datenbank != "" {
		if err := schluessel(); err != nil {
			return err
		}
		return sicherung.SQLiteErsetzen(a.db(), b, os.Getuid(), os.Getgid())
	}
	if !lernen.Gewaehlt() {
		return errors.New("Die Lernspiele sind auf diesem Server nicht gewählt. Erst in der Adminoberfläche wählen, dann wiederherstellen.")
	}
	u, err := user.Lookup(lernen.SystemKonto)
	if err != nil {
		return err
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	// Erst die Socket-Unit, damit keine Anfrage den Dienst neu startet.
	for _, unit := range []string{lernen.SocketUnit, lernen.Unit} {
		if err := systemctl(ctx, "stop", unit); err != nil {
			return err
		}
	}
	if err := schluessel(); err != nil {
		return err
	}
	if err := sicherung.SQLiteErsetzen(a.db(), b, uid, gid); err != nil {
		return err
	}
	if err := systemctl(ctx, "start", lernen.SocketUnit); err != nil {
		return err
	}
	return systemctl(ctx, "start", lernen.Unit)
}

// RueckwegAnlegen hält die Lernspiele an (erst den Socket) und sichert ihre
// Datenbank.
func (a Adapter) RueckwegAnlegen(ctx context.Context, dir string) error {
	if err := a.dienst(ctx, "stop"); err != nil {
		return err
	}
	return sicherung.DateienSichern(dir, append(sicherung.MitJournal(a.db()), a.schluessel())...)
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
	if a.Datenbank != "" || !lernen.Gewaehlt() {
		return nil
	}
	for _, unit := range []string{lernen.SocketUnit, lernen.Unit} {
		if err := systemctl(ctx, verb, unit); err != nil {
			return err
		}
	}
	return nil
}

func systemctl(ctx context.Context, verb, unit string) error {
	r, err := sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{verb, unit}, Timeout: 90 * time.Second})
	if err != nil {
		return err
	}
	if r.ExitCode != 0 {
		return fmt.Errorf("systemctl %s %s: Exitcode %d", verb, unit, r.ExitCode)
	}
	return nil
}
