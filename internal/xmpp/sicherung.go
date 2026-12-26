package xmpp

// Sicherung und Wiederherstellung von XMPP (SPEC.md 17.1): Prosodys Datenbank
// (Konten, Kontaktlisten, Gruppenchats, Geräteschlüssel, wartende
// Nachrichten), das Kontenregister mit Blöcken und PIN, der
// Föderationsschalter und im Vollbackup die hochgeladenen Dateien. Damit
// melden sich die Apps nach einer Neuinstallation von selbst wieder an.
//
// Prosody läuft während der Kopie weiter: Ein Hilfsprozess als Konto prosody
// legt eine in sich konsistente Kopie der Datenbank und Hardlinks auf die
// Uploads an (Schnappschuss); root liest nur diese.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

const (
	// schnappOrdner liegt im Datenverzeichnis (Hardlinks brauchen dasselbe
	// Dateisystem und denselben Einhängepunkt).
	schnappOrdner = "fw-schnappschuss"

	sProsody       = "prosody.sqlite"
	sUploads       = "uploads.tar"
	sRegister      = "register.db"
	sEinstellungen = "einstellungen.json"
	sStand         = "stand.json"
	sMaxRegister   = 32 << 20
)

// AusschlussUploads steht im Manifest kleiner Sicherungen.
const AusschlussUploads = "XMPP: hochgeladene Bilder und Dateien der letzten 7 Tage (nur im Vollbackup)"

// SchnappschussAnlegen legt Datenbankkopie und Hardlinks auf die Uploads an
// (Konto prosody, über „xmpp-daten schnappschuss“). Die Datenbank kommt
// zuerst: Jeder Upload, den sie nennt, liegt dann auch im Schnappschuss.
func SchnappschussAnlegen(ctx context.Context, db *sql.DB, datenDir, domain string, mitUploads bool) error {
	if err := SchnappschussEntfernen(datenDir); err != nil {
		return err
	}
	ziel := filepath.Join(datenDir, schnappOrdner)
	if err := os.Mkdir(ziel, 0o700); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, filepath.Join(ziel, sProsody)); err != nil {
		return fmt.Errorf("Prosodys Datenbank nicht kopierbar: %w", err)
	}
	if !mitUploads {
		return nil
	}
	w, err := os.OpenRoot(datenDir)
	if err != nil {
		return err
	}
	defer w.Close()
	return verlinken(ctx, w, datenKodiert(UploadHost(domain)), schnappOrdner+"/dateien")
}

// verlinken bildet einen Dateibaum mit Hardlinks nach. Unfertige Uploads
// (Endung „~“) bleiben weg; eine inzwischen gelöschte Datei ist kein Fehler.
func verlinken(ctx context.Context, w *os.Root, von, nach string) error {
	ziel := func(p string) string { return nach + "/" + p }
	if err := w.MkdirAll(nach, 0o700); err != nil {
		return err
	}
	if _, err := w.Lstat(von); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return fs.WalkDir(w.FS(), von, func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return w.MkdirAll(ziel(p), 0o700)
		case d.Type().IsRegular() && !strings.HasSuffix(p, "~"):
			if err := w.Link(p, ziel(p)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
		return nil
	})
}

// SchnappschussEntfernen löscht einen Schnappschuss.
func SchnappschussEntfernen(datenDir string) error {
	return os.RemoveAll(filepath.Join(datenDir, schnappOrdner))
}

// SicherungAdapter sichert XMPP.
type SicherungAdapter struct {
	// Haupt ist die Hauptdomain dieser Installation. Die Konten gehören zu
	// ihr; eine Sicherung einer anderen Hauptdomain wird abgelehnt.
	Haupt string
	// Daten führt „xmpp-daten“ als Konto prosody aus.
	Daten func(ctx context.Context, args ...string) ([]byte, error)
	// Anpassen schreibt nach dem Austausch Konfiguration und Firewall zum
	// wiederhergestellten Föderationsschalter; Prosody ist dabei gestoppt.
	Anpassen func(ctx context.Context) error
	// Pfade (leer: Produktivpfade) und OhneDienst für Tests.
	DatenPfad, Register, Einstellungen, Arbeit, Bereit string
	OhneDienst                                         bool
}

func (SicherungAdapter) Name() string { return "xmpp" }
func (SicherungAdapter) Titel() string {
	return "XMPP (Konten, Kontaktlisten, Gruppenchats, wartende Nachrichten, Blöcke, PIN)"
}
func (SicherungAdapter) Schema() int { return 1 }

func oder(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (a SicherungAdapter) daten() string    { return oder(a.DatenPfad, DatenDir) }
func (a SicherungAdapter) register() string { return oder(a.Register, RegisterPfad) }
func (a SicherungAdapter) schalter() string { return oder(a.Einstellungen, EinstellungenPfad) }

// neu ist das bereitgestellte Datenverzeichnis neben dem Bestand; das
// Elternverzeichnis (der Einhängepunkt) gehört root.
func (a SicherungAdapter) neu() string { return a.daten() + ".wiederherstellung" }

type sicherungsStand struct {
	Haupt string `json:"haupt"`
}

// kleine liefert Register, Schalter und Stand.
func (a SicherungAdapter) kleine(ctx context.Context) ([]sicherung.Datei, error) {
	reg, err := sicherung.SQLiteKopie(ctx, a.register(), sMaxRegister, nil)
	if err != nil {
		return nil, err
	}
	e, _ := json.Marshal(LiesEinstellungen(a.schalter()))
	s, _ := json.Marshal(sicherungsStand{Haupt: a.Haupt})
	return []sicherung.Datei{{Name: sRegister, Daten: reg}, {Name: sEinstellungen, Daten: e}, {Name: sStand, Daten: s}}, nil
}

// schnappschuss legt ihn an und holt die Datenbank in den Arbeitsordner von
// root. weg entfernt beides und ist nie nil.
func (a SicherungAdapter) schnappschuss(ctx context.Context, mitUploads bool) (db string, weg func(), err error) {
	art := "ohne"
	if mitUploads {
		art = "mit"
	}
	weg = func() { a.Daten(context.Background(), "schnappschuss-weg", a.Haupt) }
	if _, err := a.Daten(ctx, "schnappschuss", a.Haupt, art); err != nil {
		return "", weg, err
	}
	if db, err = sicherung.ArbeitsDatei(oder(a.Arbeit, sicherung.VollArbeit), sProsody); err != nil {
		return "", weg, err
	}
	erst := weg
	weg = func() { os.Remove(db); erst() }
	f, err := sysx.DateiOeffnen(filepath.Join(a.daten(), schnappOrdner, sProsody))
	if err != nil {
		return "", weg, err
	}
	defer f.Close()
	return db, weg, sicherung.DateiBereitstellen(db, f)
}

// Sichern liefert den Stand für eine kleine Sicherung, ohne die Uploads.
func (a SicherungAdapter) Sichern(ctx context.Context) ([]sicherung.Datei, error) {
	ds, err := a.kleine(ctx)
	if err != nil {
		return nil, err
	}
	p, weg, err := a.schnappschuss(ctx, false)
	defer weg()
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(p); err != nil {
		return nil, err
	} else if st.Size() > sicherung.MaxKleinesArchiv {
		return nil, sicherung.ErrZuGross
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	return append(ds, sicherung.Datei{Name: sProsody, Daten: b}), nil
}

// Gross: Datenbank und Uploads gehen als Strom ins Vollbackup.
func (SicherungAdapter) Gross(d string) bool { return d == sProsody || d == sUploads }

// StromSichern sichert alles samt Uploads. Prosody läuft weiter; der
// Schnappschuss bleibt bis zum Ende des Stroms unverändert.
func (a SicherungAdapter) StromSichern(ctx context.Context) ([]sicherung.Datei, []sicherung.Quelle, func(), error) {
	ds, err := a.kleine(ctx)
	if err != nil {
		return nil, nil, func() {}, err
	}
	p, weg, err := a.schnappschuss(ctx, true)
	if err != nil {
		return nil, nil, weg, err
	}
	db, err := sicherung.DateiQuelle(sProsody, p)
	if err != nil {
		return nil, nil, weg, err
	}
	dateien := filepath.Join(a.daten(), schnappOrdner, "dateien")
	return ds, []sicherung.Quelle{db, {Name: sUploads, Schreiben: func(w io.Writer, trocken bool) error {
		return sicherung.BaumTar(w, dateien, nil, trocken, 0)
	}}}, weg, nil
}

// BereitDir ist das Volume von XMPP.
func (a SicherungAdapter) BereitDir(string) string { return filepath.Dir(a.daten()) }

func (a SicherungAdapter) konto() (uid, gid int, err error) {
	if a.OhneDienst {
		return -1, -1, nil
	}
	u, err := user.Lookup(ProsodyKonto)
	if err != nil {
		return 0, 0, err
	}
	uid, _ = strconv.Atoi(u.Uid)
	gid, _ = strconv.Atoi(u.Gid)
	return uid, gid, nil
}

func (a SicherungAdapter) bereitDB() string {
	return filepath.Join(oder(a.Bereit, sicherung.BereitOrdner), "xmpp-"+sProsody)
}

// uploadPfad prüft einen Pfad des Uploadarchivs: nur Prosodys Ordner der
// Upload-Komponente.
func (a SicherungAdapter) uploadPfad(n string) bool {
	erster, _, _ := strings.Cut(n, "/")
	return erster == datenKodiert(UploadHost(a.Haupt))
}

// Bereitstellen nimmt Datenbank und Uploads neben dem Bestand auf.
func (a SicherungAdapter) Bereitstellen(ctx context.Context, d string, r io.Reader, nurPruefen bool) error {
	if d == sProsody {
		p, err := sicherung.BereitDatei(filepath.Dir(a.bereitDB()), filepath.Base(a.bereitDB()), nurPruefen)
		if err != nil {
			return err
		}
		if err := sicherung.DateiBereitstellen(p, r); err != nil {
			return err
		}
		if nurPruefen {
			defer os.Remove(p)
		}
		return prosodyDBPruefen(ctx, p)
	}
	if d != sUploads {
		return sicherung.ErrInhalt
	}
	var z *sicherung.Zielbaum
	if !nurPruefen {
		uid, gid, err := a.konto()
		if err != nil {
			return err
		}
		if z, err = sicherung.NeuerZielbaum(a.neu(), 0o750, 0o640, uid, gid); err != nil {
			return err
		}
		defer z.Close()
	}
	return sicherung.BaumLesen(r, func(e sicherung.BaumEintrag) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !a.uploadPfad(e.Name) {
			return fmt.Errorf("%w (%q)", sicherung.ErrPfad, e.Name)
		}
		if nurPruefen {
			return nil
		}
		return z.Anlegen(e)
	})
}

// prosodyDBPruefen verlangt eine unbeschädigte Datenbank, die nur Tabellen
// und Indizes von Prosody enthält (keine Trigger, keine Sichten).
func prosodyDBPruefen(ctx context.Context, pfad string) error {
	db, err := sql.Open("sqlite", "file:"+pfad+"?mode=ro&immutable=1")
	if err != nil {
		return err
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, `SELECT type, tbl_name FROM sqlite_master WHERE name NOT LIKE 'sqlite_%'`)
	if err != nil {
		return fmt.Errorf("%w: XMPP-Datenbank unlesbar", sicherung.ErrInhalt)
	}
	defer rows.Close()
	tabellen := map[string]bool{}
	for rows.Next() {
		var art, tab string
		if err := rows.Scan(&art, &tab); err != nil {
			return err
		}
		if (art != "table" && art != "index") || !strings.HasPrefix(tab, "prosody") {
			return fmt.Errorf("%w: unerwartete Tabellen in der XMPP-Datenbank", sicherung.ErrInhalt)
		}
		tabellen[tab] = true
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("%w: XMPP-Datenbank unlesbar", sicherung.ErrInhalt)
	}
	if !tabellen["prosody"] || !tabellen["prosodyarchive"] {
		return fmt.Errorf("%w: Tabellen der XMPP-Datenbank fehlen", sicherung.ErrInhalt)
	}
	var ok string
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&ok); err != nil || ok != "ok" {
		return fmt.Errorf("%w: XMPP-Datenbank beschädigt", sicherung.ErrInhalt)
	}
	return nil
}

// PruefenKlein prüft Register, Schalter und Hauptdomain.
func (a SicherungAdapter) PruefenKlein(k sicherung.Komponente, klein map[string][]byte) error {
	if k.Schema != a.Schema() {
		return sicherung.ErrVersion
	}
	if len(klein) != 3 || klein[sRegister] == nil || klein[sEinstellungen] == nil || klein[sStand] == nil {
		return sicherung.ErrInhalt
	}
	var e Einstellungen
	var s sicherungsStand
	if json.Unmarshal(klein[sEinstellungen], &e) != nil || json.Unmarshal(klein[sStand], &s) != nil {
		return sicherung.ErrFormat
	}
	if s.Haupt != a.Haupt {
		return fmt.Errorf("%w: Die XMPP-Konten gehören zur Hauptdomain %s, diese Installation hat %s", sicherung.ErrInhalt, s.Haupt, a.Haupt)
	}
	return sicherung.SQLitePruefen(context.Background(), klein[sRegister], registerMigrationen)
}

// Verwerfen entfernt Bereitgestelltes.
func (a SicherungAdapter) Verwerfen() {
	os.RemoveAll(a.neu())
	os.Remove(a.bereitDB())
}

// WiederherstellenBereit ersetzt Datenverzeichnis, Register und Schalter bei
// gestopptem Prosody.
func (a SicherungAdapter) WiederherstellenBereit(ctx context.Context, klein map[string][]byte) error {
	uid, gid, err := a.konto()
	if err != nil {
		return err
	}
	if err := a.dienste(ctx, "stop"); err != nil {
		return err
	}
	// Ohne Uploads im Archiv (kleine Sicherung) bleiben die vorhandenen.
	if _, err := os.Lstat(a.neu()); errors.Is(err, fs.ErrNotExist) {
		if err := a.uploadsMitnehmen(ctx, uid, gid); err != nil {
			return err
		}
	}
	f, err := os.Open(a.bereitDB())
	if err != nil {
		return errors.New("XMPP-Datenbank ist nicht bereitgestellt")
	}
	_, err = sysx.WriteReaderAtomic(filepath.Join(a.neu(), sProsody), f, 0o640, uid, gid)
	f.Close()
	if err != nil {
		return err
	}
	if err := sicherung.OrdnerTauschen(a.daten(), a.neu()); err != nil {
		return err
	}
	if err := a.mitBroker(ctx, func() error {
		return sicherung.SQLiteErsetzen(a.register(), klein[sRegister], os.Geteuid(), os.Getegid())
	}); err != nil {
		return err
	}
	var e Einstellungen
	if err := json.Unmarshal(klein[sEinstellungen], &e); err != nil {
		return sicherung.ErrFormat
	}
	if err := SchreibeEinstellungen(a.schalter(), e); err != nil {
		return err
	}
	if a.Anpassen != nil {
		if err := a.Anpassen(ctx); err != nil {
			return err
		}
	}
	return a.dienste(ctx, "start")
}

// uploadsMitnehmen verlinkt die vorhandenen Uploads in das neue Verzeichnis.
func (a SicherungAdapter) uploadsMitnehmen(ctx context.Context, uid, gid int) error {
	z, err := sicherung.NeuerZielbaum(a.neu(), 0o750, 0o640, uid, gid)
	if err != nil {
		return err
	}
	z.Close()
	w, err := os.OpenRoot(filepath.Dir(a.daten()))
	if err != nil {
		return err
	}
	defer w.Close()
	alt, neu := filepath.Base(a.daten()), filepath.Base(a.neu())
	up := datenKodiert(UploadHost(a.Haupt))
	if _, err := w.Lstat(alt + "/" + up); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return fs.WalkDir(w.FS(), alt+"/"+up, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		ziel := neu + strings.TrimPrefix(p, alt)
		switch {
		case d.IsDir():
			if err := w.Mkdir(ziel, 0o750); err != nil {
				return err
			}
			if uid >= 0 {
				return w.Lchown(ziel, uid, gid)
			}
		case d.Type().IsRegular():
			return w.Link(p, ziel)
		}
		return nil
	})
}

// RueckwegAnlegen hält die Dienste an und sichert Register und Schalter; das
// Datenverzeichnis behält der Austausch selbst.
func (a SicherungAdapter) RueckwegAnlegen(ctx context.Context, dir string) error {
	if err := a.dienste(ctx, "stop"); err != nil {
		return err
	}
	if err := sicherung.OrdnerVorbereiten(a.daten()); err != nil {
		return err
	}
	return a.mitBroker(ctx, func() error {
		return sicherung.DateienSichern(dir, append(sicherung.MitJournal(a.register()), a.schalter())...)
	})
}

func (a SicherungAdapter) Zuruecknehmen(ctx context.Context, dir string) error {
	if err := a.dienste(ctx, "stop"); err != nil {
		return err
	}
	err := errors.Join(sicherung.OrdnerZurueck(a.daten()), a.mitBroker(ctx, func() error { return sicherung.DateienZurueck(dir) }))
	if err == nil && a.Anpassen != nil {
		err = a.Anpassen(ctx)
	}
	return err
}

func (a SicherungAdapter) Freigeben(ctx context.Context) error { return a.dienste(ctx, "start") }

func (a SicherungAdapter) RueckwegEntfernen() error { return os.RemoveAll(a.daten() + ".alt") }

// dienste stoppt oder startet Seite und Prosody, die Seite zuerst.
func (a SicherungAdapter) dienste(ctx context.Context, verb string) error {
	if a.OhneDienst || !LiesWahl(WahlPfad) {
		return nil
	}
	for _, u := range []string{"familienwoelkchen-xmpppin.socket", PinUnit, Unit} {
		if err := systemctl(ctx, verb, u); err != nil {
			return err
		}
	}
	return nil
}

// mitBroker führt f bei gestopptem Broker aus: Er hält das Register offen und
// löschte beim Schließen sonst das Journal der neuen Datei.
func (a SicherungAdapter) mitBroker(ctx context.Context, f func() error) error {
	if a.OhneDienst {
		return f()
	}
	const broker = "familienwoelkchen-broker.service"
	if err := systemctl(ctx, "stop", broker); err != nil {
		return err
	}
	return errors.Join(f(), systemctl(context.WithoutCancel(ctx), "start", broker))
}

func systemctl(ctx context.Context, verb, unit string) error {
	r, err := sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{verb, unit}, Timeout: 2 * time.Minute})
	if err != nil {
		return err
	}
	if r.ExitCode != 0 {
		return fmt.Errorf("systemctl %s %s: Exitcode %d", verb, unit, r.ExitCode)
	}
	return nil
}
