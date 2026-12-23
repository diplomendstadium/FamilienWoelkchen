package dnsfilter

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/user"
	"strconv"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// Adapter sichert die Einstellungen des DNS-Filters (SPEC.md 17.1): Auswahl
// und eigene Listen, Resolver, Freigaben und die Summen der letzten 14 Tage.
// Die heruntergeladenen Listen gehören nicht dazu; der Dienst lädt fehlende
// Listen beim Start sofort neu.
type Adapter struct {
	// Datenbank (leer: Produktivpfad); im Test ersetzbar.
	Datenbank string
	// OhneDienst lässt Stoppen/Starten und Eigentümerwechsel aus (Tests).
	OhneDienst bool
}

func (Adapter) Name() string { return "dns" }
func (Adapter) Titel() string {
	return "DNS-Filter (Listenauswahl, eigene Listen, Resolver, Freigaben, Statistik)"
}
func (Adapter) Schema() int { return 1 }

const (
	sDB      = "dns.db"
	maxBytes = 64 << 20
)

func (a Adapter) db() string {
	if a.Datenbank != "" {
		return a.Datenbank
	}
	return DBPfad
}

// Installiert meldet, ob der DNS-Filter eingerichtet ist.
func Installiert() bool {
	_, err := os.Stat(KonfigPfad)
	return err == nil
}

// Sichern kopiert die Datenbank konsistent im laufenden Betrieb (die Zähler
// der letzten Minute fehlen darin wie bei jedem Neustart).
func (a Adapter) Sichern(ctx context.Context) ([]sicherung.Datei, error) {
	if !Installiert() && a.Datenbank == "" {
		return nil, errors.New("DNS-Filter ist nicht eingerichtet")
	}
	b, err := sicherung.SQLiteKopie(ctx, a.db(), maxBytes, nil)
	if err != nil {
		return nil, err
	}
	return []sicherung.Datei{{Name: sDB, Daten: b}}, nil
}

func (a Adapter) lese(dateien map[string][]byte) ([]byte, error) {
	b, ok := dateien[sDB]
	if !ok || len(dateien) != 1 || len(b) > maxBytes {
		return nil, sicherung.ErrInhalt
	}
	return b, nil
}

// Pruefen prüft das Datenbankschema, ohne etwas zu ändern.
func (a Adapter) Pruefen(k sicherung.Komponente, dateien map[string][]byte) error {
	if k.Schema != a.Schema() {
		return sicherung.ErrVersion
	}
	b, err := a.lese(dateien)
	if err != nil {
		return err
	}
	return sicherung.SQLitePruefen(context.Background(), b, migrationen)
}

// Wiederherstellen ersetzt die Datenbank bei gestopptem Dienst.
func (a Adapter) Wiederherstellen(ctx context.Context, dateien map[string][]byte) error {
	b, err := a.lese(dateien)
	if err != nil {
		return err
	}
	uid, gid := os.Getuid(), os.Getgid()
	if !a.OhneDienst {
		u, err := user.Lookup(Konto)
		if err != nil {
			return err
		}
		uid, _ = strconv.Atoi(u.Uid)
		gid, _ = strconv.Atoi(u.Gid)
		if err := systemctl(ctx, "stop", Unit); err != nil {
			return err
		}
	}
	if err := sicherung.SQLiteErsetzen(a.db(), b, uid, gid); err != nil {
		return err
	}
	if a.OhneDienst {
		return nil
	}
	return systemctl(ctx, "start", Unit)
}

// RueckwegAnlegen hält den Filter an und sichert seine Datenbank.
func (a Adapter) RueckwegAnlegen(ctx context.Context, dir string) error {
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
	if a.OhneDienst {
		return nil
	}
	return systemctl(ctx, verb, Unit)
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
