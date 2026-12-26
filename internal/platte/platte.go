// Package platte ist der Festplattenschutz (SPEC.md 19): Messung des für
// unprivilegierte Dienste nutzbaren Platzes und der Inoden, Zustandsautomat
// D0 bis D4 mit Hysterese und atomare Platzreservierungen.
//
// Gemessen wird f_bavail (nicht f_bfree): Die für root reservierten Blöcke
// sind für Anwendungen nicht frei. Aktive Reservierungen werden vom freien
// Platz abgezogen. Nutzdaten werden nie gelöscht, um Platz zu gewinnen.
package platte

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"golang.org/x/sys/unix"
)

// Pfad ist das Dateisystem der Dienstdaten (Plattenplan, SPEC.md 20.1).
const Pfad = "/var/lib"

// Stufe ist ein Zustand des Festplattenschutzes.
type Stufe int

// Stufen D0 bis D4 (SPEC.md 19.2).
const (
	D0 Stufe = iota
	D1
	D2
	D3
	D4
)

func (s Stufe) String() string { return fmt.Sprintf("D%d", int(s)) }

// Name ist die deutsche Bezeichnung.
func (s Stufe) Name() string {
	return [...]string{"normal", "geschützt", "eingeschränkt", "kritisch", "Notbetrieb"}[s]
}

// ParseStufe liest "D0" bis "D4".
func ParseStufe(s string) (Stufe, bool) {
	if len(s) == 2 && s[0] == 'D' && s[1] >= '0' && s[1] <= '4' {
		return Stufe(s[1] - '0'), true
	}
	return D0, false
}

const gib = 1 << 30

// Schwellen des freien Platzes: unterhalb von Bytes[i] gilt mindestens Stufe i+1.
var Bytes = [4]uint64{4 * gib, 7 * gib / 2, 3 * gib, 2 * gib}

// Inoden sind die Schwellen der freien Inoden (Vorschlag S3, SPEC.md 19.2
// nennt keine Werte; die Vorprüfung verlangt 500 000 freie Inoden).
var Inoden = [4]uint64{100_000, 75_000, 50_000, 25_000}

// Hysterese der Rückkehr (SPEC.md 19.2): Schwelle plus 512 MiB bzw. ein
// entsprechender Inodenzuschlag, mindestens fünf Minuten stabil.
const (
	HystereseBytes  = 512 << 20
	HystereseInoden = 12_500
	HystereseDauer  = 5 * time.Minute
)

// Messung ist ein Messwert.
type Messung struct {
	GesamtBytes  uint64 // Größe des Dateisystems
	FreiBytes    uint64 // für unprivilegierte Dienste frei (f_bavail)
	FreiInoden   uint64 // freie Inoden (f_ffree; ext4 reserviert keine Inoden für root)
	GesamtInoden uint64
	Reserviert   uint64 // Summe aktiver Reservierungen
	ENOSPC       bool   // ein Schreibvorgang scheiterte an fehlendem Platz
}

// Nutzbar ist der freie Platz abzüglich der Reservierungen.
func (m Messung) Nutzbar() uint64 {
	if m.Reserviert >= m.FreiBytes {
		return 0
	}
	return m.FreiBytes - m.Reserviert
}

// Messen liest statvfs für path.
func Messen(path string) (Messung, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return Messung{}, err
	}
	bs := uint64(st.Bsize)
	if st.Frsize > 0 {
		bs = uint64(st.Frsize)
	}
	return Messung{
		GesamtBytes: st.Blocks * bs, FreiBytes: st.Bavail * bs,
		FreiInoden: st.Ffree, GesamtInoden: st.Files,
	}, nil
}

// Roh ist die Stufe, die die Messung ohne Hysterese verlangt, mit Grund
// ("platz", "inoden" oder "enospc").
func Roh(m Messung) (Stufe, string) {
	return rohMit(m.Nutzbar(), m.FreiInoden, m.GesamtInoden, m.ENOSPC)
}

func rohMit(frei, inoden, inodenGesamt uint64, enospc bool) (Stufe, string) {
	if enospc {
		return D4, "enospc"
	}
	sb, si := D0, D0
	for i := 3; i >= 0; i-- {
		if frei < Bytes[i] {
			sb = Stufe(i + 1)
			break
		}
	}
	// Dateisysteme ohne feste Inodenzahl (etwa btrfs) melden 0 Inoden.
	if inodenGesamt > 0 {
		for i := 3; i >= 0; i-- {
			if inoden < Inoden[i] {
				si = Stufe(i + 1)
				break
			}
		}
	}
	if si > sb {
		return si, "inoden"
	}
	return sb, "platz"
}

// Automat hält den Schutzzustand. Verschärfung wirkt sofort und darf Stufen
// überspringen; Lockerung erst, wenn die Messung mit Hysteresezuschlag
// mindestens HystereseDauer ununterbrochen eine weniger strenge Stufe erlaubt.
type Automat struct {
	Stufe Stufe
	Grund string
	// lockerSeit ist der Beginn einer ununterbrochenen Lockerungsphase.
	lockerSeit time.Time
	// lockerZiel ist die strengste während dieser Phase erlaubte Stufe.
	lockerZiel Stufe
}

// Schritt verarbeitet eine Messung und meldet, ob sich die Stufe änderte.
func (a *Automat) Schritt(m Messung, now time.Time) bool {
	roh, grund := Roh(m)
	if roh > a.Stufe {
		a.Stufe, a.Grund = roh, grund
		a.lockerSeit = time.Time{}
		return true
	}
	if roh == a.Stufe && roh != D0 {
		a.Grund = grund
	}
	// Mit Zuschlag gemessene Stufe: nur sie darf lockern.
	var frei, ino uint64
	if n := m.Nutzbar(); n > HystereseBytes {
		frei = n - HystereseBytes
	}
	if m.FreiInoden > HystereseInoden {
		ino = m.FreiInoden - HystereseInoden
	}
	mitZuschlag, _ := rohMit(frei, ino, m.GesamtInoden, m.ENOSPC)
	if mitZuschlag >= a.Stufe {
		a.lockerSeit = time.Time{}
		return false
	}
	if a.lockerSeit.IsZero() {
		a.lockerSeit, a.lockerZiel = now, mitZuschlag
		return false
	}
	if mitZuschlag > a.lockerZiel {
		a.lockerZiel = mitZuschlag
	}
	if now.Sub(a.lockerSeit) < HystereseDauer {
		return false
	}
	a.Stufe = a.lockerZiel
	a.lockerSeit = time.Time{}
	if a.Stufe == D0 {
		a.Grund = ""
	} else {
		_, a.Grund = Roh(m)
	}
	return true
}

// --- Reservierungen ------------------------------------------------------

// ErrKeinPlatz meldet, dass eine Reservierung die Sicherheitsreserve
// unterschreiten würde.
var ErrKeinPlatz = errors.New("nicht genug freier Platz für diese Reservierung")

// ZuWenig ist ErrKeinPlatz mit Zahlen für die Anzeige: Frei ist der Platz ohne
// fremde Reservierungen, Noetig der verlangte samt Sicherheitsreserve.
type ZuWenig struct{ Frei, Noetig uint64 }

func (z ZuWenig) Error() string        { return ErrKeinPlatz.Error() }
func (z ZuWenig) Is(target error) bool { return target == ErrKeinPlatz }

// MaxDauer begrenzt die Lebensdauer einer Reservierung.
const MaxDauer = 6 * time.Hour

// Reservierungen verwaltet atomare Platzreservierungen im Betriebsspeicher.
type Reservierungen struct {
	DB     *sql.DB
	Now    func() time.Time
	Messen func() (Messung, error)
}

// Summe liefert die Summe aktiver Reservierungen.
func (r *Reservierungen) Summe(ctx context.Context) (uint64, error) {
	var n sql.NullInt64
	err := r.DB.QueryRowContext(ctx, `SELECT sum(bytes) FROM reservation WHERE expires_at > ?`, r.now().Unix()).Scan(&n)
	if n.Int64 < 0 {
		return 0, err
	}
	return uint64(n.Int64), err
}

func (r *Reservierungen) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// Reservieren reserviert bytes für zweck, wenn danach mindestens die
// Sicherheitsreserve (4 GiB, Grenze von D0) frei bleibt. Prüfen und Eintragen
// geschehen in einer Schreibtransaktion; parallele Reservierungen sehen
// einander.
func (r *Reservierungen) Reservieren(ctx context.Context, zweck string, bytes uint64, dauer time.Duration) (int64, error) {
	if bytes == 0 || bytes > 1<<50 || zweck == "" || len(zweck) > 32 {
		return 0, errors.New("ungültige Reservierung")
	}
	if dauer <= 0 || dauer > MaxDauer {
		dauer = MaxDauer
	}
	m, err := r.Messen()
	if err != nil {
		return 0, err
	}
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		return 0, err
	}
	commit := false
	defer func() {
		if !commit {
			conn.ExecContext(context.Background(), `ROLLBACK`)
		}
	}()
	now := r.now().Unix()
	if _, err := conn.ExecContext(ctx, `DELETE FROM reservation WHERE expires_at <= ?`, now); err != nil {
		return 0, err
	}
	var sum sql.NullInt64
	if err := conn.QueryRowContext(ctx, `SELECT sum(bytes) FROM reservation`).Scan(&sum); err != nil {
		return 0, err
	}
	m.Reserviert = uint64(sum.Int64)
	if m.Nutzbar() < bytes+Bytes[0] {
		return 0, ZuWenig{Frei: m.Nutzbar(), Noetig: bytes + Bytes[0]}
	}
	if m.GesamtInoden > 0 && m.FreiInoden < Inoden[0] {
		return 0, ErrKeinPlatz
	}
	res, err := conn.ExecContext(ctx, `INSERT INTO reservation (purpose, bytes, created_at, expires_at) VALUES (?, ?, ?, ?)`,
		zweck, int64(bytes), now, now+int64(dauer/time.Second))
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
		return 0, err
	}
	commit = true
	return id, nil
}

// Verwerfen entfernt alle Reservierungen. Nur der Jobausführer reserviert, und
// er hält dabei seine Sperre: Was er beim Start vorfindet, stammt von einem
// abgebrochenen Lauf und sperrte sonst bis zu MaxDauer Platz.
func Verwerfen(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `DELETE FROM reservation`)
	return err
}

// Freigeben beendet eine Reservierung.
func (r *Reservierungen) Freigeben(ctx context.Context, id int64) error {
	_, err := r.DB.ExecContext(ctx, `DELETE FROM reservation WHERE id = ?`, id)
	return err
}
