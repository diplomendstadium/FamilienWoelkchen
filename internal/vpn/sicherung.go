package vpn

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/user"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// Sicherung und Wiederherstellung des VPN (SPEC.md 17.1, 17.5): Geräte mit
// Ablauf, Widerruf und Verkehrssummen, der Serverschlüssel (Dienstgeheimnis;
// ohne ihn müssten alle Geräte neu eingerichtet werden) und das ULA-Präfix
// (die Geräteadressen stehen in den Konfigurationen der Geräte). Private
// Schlüssel der Geräte kennt der Server nie.
//
// Nach einer Wiederherstellung sind alle wiederhergestellten Geräte gesperrt,
// bis der Betreiber sie in der VPN-Oberfläche nach frischer Bestätigung
// freigibt; abgelaufene und widerrufene bleiben in jedem Fall gesperrt.

// Einstellungen des Prüfzustands.
const (
	EinstPruefungSeit      = "pruefung.seit"
	EinstPruefungSicherung = "pruefung.sicherung"
	EinstPruefungULA       = "pruefung.ula"
)

// Stand beschreibt die Sicherung.
type Stand struct {
	ULA      string `json:"ula"`
	Erstellt int64  `json:"erstellt"`
}

// Adapter ist der Sicherungsadapter des VPN.
type Adapter struct {
	// Pfade (leer: Produktivpfade); im Test ersetzbar.
	Datenbank, Schluessel, Konfig string
	// OhneDienst lässt Stoppen/Starten und Eigentümerwechsel aus (Tests).
	OhneDienst bool
	// ULAUebernehmen übernimmt ein abweichendes ULA-Präfix der Sicherung in
	// den Installationszustand (cmd; vermeidet einen Importzyklus).
	ULAUebernehmen func(ula string) error
	// Mitsichern sind weitere Dateien, die ULAUebernehmen ändert.
	Mitsichern []string
	Now        func() time.Time
}

func (Adapter) Name() string { return "vpn" }
func (Adapter) Titel() string {
	return "VPN (Geräte mit Ablauf und Widerruf, Verkehrssummen, Serverschlüssel)"
}
func (Adapter) Schema() int { return 1 }

const (
	sDB      = "vpn.db"
	sKey     = "server.key"
	sStand   = "stand.json"
	maxBytes = 64 << 20
)

func (a Adapter) pfade() (db, key, konf string) {
	db, key, konf = a.Datenbank, a.Schluessel, a.Konfig
	if db == "" {
		db = DBPfad
	}
	if key == "" {
		key = SchluesselP
	}
	if konf == "" {
		konf = KonfigPfad
	}
	return
}

func (a Adapter) jetzt() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

// Installiert meldet, ob das VPN eingerichtet ist.
func Installiert() bool {
	_, err := os.Stat(KonfigPfad)
	return err == nil
}

// Sichern kopiert die Datenbank konsistent im laufenden Betrieb; der Adapter
// puffert nichts im Speicher. Zählerstände der Schnittstelle und ein offener
// Prüfzustand gehören nicht in die Sicherung.
func (a Adapter) Sichern(ctx context.Context) ([]sicherung.Datei, error) {
	dbp, keyp, konfp := a.pfade()
	kb, err := os.ReadFile(konfp)
	if err != nil {
		return nil, errors.New("VPN ist nicht eingerichtet")
	}
	var k Konfig
	if err := json.Unmarshal(kb, &k); err != nil {
		return nil, err
	}
	if _, err := k.Netz6(); err != nil {
		return nil, err
	}
	b, err := sicherung.SQLiteKopie(ctx, dbp, maxBytes, func(ctx context.Context, db *sql.DB) error {
		_, err := db.ExecContext(ctx, `DELETE FROM counter_state; DELETE FROM setting WHERE key LIKE 'pruefung.%' OR key = '`+ausgangZaehler+`'`)
		return err
	})
	if err != nil {
		return nil, err
	}
	key, err := os.ReadFile(keyp)
	if err != nil {
		return nil, err
	}
	if _, err := ParseSchluessel(strings.TrimSpace(string(key))); err != nil {
		return nil, errors.New("Serverschlüssel unlesbar")
	}
	sj, _ := json.Marshal(Stand{ULA: k.ULA, Erstellt: a.jetzt().Unix()})
	return []sicherung.Datei{{Name: sDB, Daten: b}, {Name: sKey, Daten: key}, {Name: sStand, Daten: sj}}, nil
}

func (a Adapter) lese(dateien map[string][]byte) ([]byte, []byte, Stand, error) {
	b, ok1 := dateien[sDB]
	key, ok2 := dateien[sKey]
	sj, ok3 := dateien[sStand]
	var st Stand
	if !ok1 || !ok2 || !ok3 || len(dateien) != 3 || len(b) > maxBytes {
		return nil, nil, st, sicherung.ErrInhalt
	}
	if _, err := ParseSchluessel(strings.TrimSpace(string(key))); err != nil || len(key) > 64 {
		return nil, nil, st, fmt.Errorf("%w: Serverschlüssel", sicherung.ErrInhalt)
	}
	if json.Unmarshal(sj, &st) != nil || st.Erstellt <= 0 {
		return nil, nil, st, sicherung.ErrFormat
	}
	if _, err := (Konfig{ULA: st.ULA}).Netz6(); err != nil {
		return nil, nil, st, fmt.Errorf("%w: ULA-Präfix", sicherung.ErrInhalt)
	}
	return b, key, st, nil
}

// Pruefen prüft Schlüssel, Stand und Datenbankschema, ohne etwas zu ändern.
func (a Adapter) Pruefen(k sicherung.Komponente, dateien map[string][]byte) error {
	if k.Schema != a.Schema() {
		return sicherung.ErrVersion
	}
	b, _, _, err := a.lese(dateien)
	if err != nil {
		return err
	}
	return sicherung.SQLitePruefen(context.Background(), b, migrationen)
}

// Wiederherstellen ersetzt Datenbank und Serverschlüssel bei gestopptem
// Adapter. In der Kopie wird vorher der Prüfzustand gesetzt: Der Adapter
// trägt danach keine wiederhergestellten Geräte ein, bis der Betreiber sie
// freigibt (SPEC.md 17.5).
func (a Adapter) Wiederherstellen(ctx context.Context, dateien map[string][]byte) error {
	b, key, st, err := a.lese(dateien)
	if err != nil {
		return err
	}
	dbp, keyp, _ := a.pfade()
	tmp, err := os.MkdirTemp("", "fw-vpn-wiederherstellen-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	p := tmp + "/" + sDB
	if err := os.WriteFile(p, b, 0o600); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", "file:"+p)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `DELETE FROM counter_state; DELETE FROM setting WHERE key = '`+ausgangZaehler+`';
		INSERT INTO setting (key, value) VALUES (?, ?), (?, ?), (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`,
		EinstPruefungSeit, strconv.FormatInt(a.jetzt().Unix(), 10),
		EinstPruefungSicherung, strconv.FormatInt(st.Erstellt, 10),
		EinstPruefungULA, st.ULA)
	db.Close()
	if err != nil {
		return err
	}
	if b, err = os.ReadFile(p); err != nil {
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
	if err := sicherung.SQLiteErsetzen(dbp, b, uid, gid); err != nil {
		return err
	}
	if err := sicherung.DateiErsetzen(keyp, key, uid, gid); err != nil {
		return err
	}
	if a.ULAUebernehmen != nil {
		if err := a.ULAUebernehmen(st.ULA); err != nil {
			return err
		}
	}
	if a.OhneDienst {
		return nil
	}
	return systemctl(ctx, "start", Unit)
}

// RueckwegAnlegen hält den Adapter an und sichert Datenbank, Serverschlüssel und
// die Dateien, die ULAUebernehmen ändert.
func (a Adapter) RueckwegAnlegen(ctx context.Context, dir string) error {
	if err := a.dienst(ctx, "stop"); err != nil {
		return err
	}
	dbp, keyp, _ := a.pfade()
	return sicherung.DateienSichern(dir, append(append(sicherung.MitJournal(dbp), keyp), a.Mitsichern...)...)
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

// Pruefung ist der Prüfzustand nach einer Wiederherstellung.
type Pruefung struct {
	// Seit ist der Zeitpunkt der Wiederherstellung; Geräte, die bis dahin
	// angelegt waren, sind gesperrt.
	Seit      int64  `json:"seit"`
	Sicherung int64  `json:"sicherung"`
	ULA       string `json:"ula"`
	// NetzPasst ist falsch, solange die Installation das Netz der Sicherung
	// noch nicht übernommen hat („sudo familienwoelkchen install“).
	NetzPasst bool `json:"netz_passt"`
}

// LiesPruefung liefert den offenen Prüfzustand (nil: keiner).
func (s *Store) LiesPruefung(ctx context.Context, aktuelleULA string) *Pruefung {
	seit, _ := strconv.ParseInt(s.Einstellung(ctx, EinstPruefungSeit), 10, 64)
	if seit <= 0 {
		return nil
	}
	p := &Pruefung{Seit: seit, ULA: s.Einstellung(ctx, EinstPruefungULA)}
	p.Sicherung, _ = strconv.ParseInt(s.Einstellung(ctx, EinstPruefungSicherung), 10, 64)
	a, e1 := netip.ParsePrefix(p.ULA)
	b, e2 := netip.ParsePrefix(aktuelleULA)
	p.NetzPasst = p.ULA == "" || (e1 == nil && e2 == nil && a == b)
	return p
}

// PruefungBeenden gibt die wiederhergestellten Geräte frei.
func (s *Store) PruefungBeenden(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM setting WHERE key LIKE 'pruefung.%'`)
	return err
}
