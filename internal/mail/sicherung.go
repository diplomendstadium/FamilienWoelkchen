package mail

import (
	"archive/tar"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/user"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// Sicherung und Wiederherstellung des Mailservers (SPEC.md 17.1, 17.5):
// Domains, Aliase, Postfächer mit allen Mails, Prüfwerte der Zugangsdaten,
// DKIM-Schlüssel, Absenderzuordnungen und Testadressen-Blöcke. Nicht
// enthalten: Warteschlange, Sitzungen, Port-25-Nachweis (gehört zur
// Server-IP) und Versandzähler. Wie bei Nextcloud liegt der Inhalt einer
// kleinen Sicherung im Speicher; größere Bestände brauchen das Vollbackup als
// Stream. Ein zu großer Bestand wird nie gekürzt (SPEC.md 17.3).
//
// Während der Kopie ist Dovecot gestoppt: keine Zustellung und keine
// IMAP-Schreibzugriffe; angenommene Mails warten in der Warteschlange.
// Nach einer Wiederherstellung gilt ein Prüfzustand: Der Server nimmt keine
// Mails an und versendet keine, bis der Betreiber den Bestand freigibt.

// Einstellungen des Prüfzustands.
const (
	EinstPruefungSeit      = "pruefung.seit"
	EinstPruefungSicherung = "pruefung.sicherung"
)

// Pruefzustand ist der offene Prüfzustand nach einer Wiederherstellung.
type Pruefzustand struct {
	Seit      int64 `json:"seit"`
	Sicherung int64 `json:"sicherung"`
}

// Pruefung liefert den offenen Prüfzustand (nil: keiner).
func (s *Store) Pruefung(ctx context.Context) *Pruefzustand {
	seit := s.zahl(ctx, EinstPruefungSeit)
	if seit <= 0 {
		return nil
	}
	return &Pruefzustand{Seit: seit, Sicherung: s.zahl(ctx, EinstPruefungSicherung)}
}

// PruefungBeenden gibt den wiederhergestellten Bestand frei.
func (s *Store) PruefungBeenden(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM setting WHERE key LIKE 'pruefung.%'`)
	return err
}

// Installiert meldet, ob der Installer den Mailserver eingerichtet hat.
func Installiert() bool {
	_, err := os.Stat(KonfigPfad)
	return err == nil
}

// SicherungAdapter sichert den Mailserver.
type SicherungAdapter struct {
	// Pfade (leer: Produktivpfade); im Test ersetzbar.
	Datenbank, Postfaecher string
	// OhneDienst lässt Stoppen/Starten und Eigentümerwechsel aus (Tests).
	OhneDienst bool
	// Haupt ist die Hauptdomain dieser Installation; eine Sicherung einer
	// anderen Hauptdomain wird abgelehnt (leer: nicht prüfen).
	Haupt string
	// Grenze ist die höchste Rohgröße (Standard sicherung.MaxKleinesArchiv).
	Grenze int64
	Now    func() time.Time
}

func (SicherungAdapter) Name() string { return "mail" }
func (SicherungAdapter) Titel() string {
	return "Mail (Domains, Aliase, Postfächer mit allen Mails, DKIM-Schlüssel, Absenderzuordnungen, Testadressen-Blöcke)"
}
func (SicherungAdapter) Schema() int { return 1 }

const (
	sMailDB      = "mail.db"
	sPostfaecher = "postfaecher.tar"
	sMailStand   = "stand.json"
	// maxPostfachEintraege begrenzt Dateien und Verzeichnisse im Archiv.
	maxPostfachEintraege = 500_000
)

// MailStand beschreibt die Sicherung.
type MailStand struct {
	Erstellt int64  `json:"erstellt"`
	Haupt    string `json:"haupt"`
}

func (a SicherungAdapter) pfade() (db, pf string) {
	db, pf = a.Datenbank, a.Postfaecher
	if db == "" {
		db = DBPfad
	}
	if pf == "" {
		pf = PostfachDir
	}
	return
}

func (a SicherungAdapter) grenze() int64 {
	if a.Grenze > 0 {
		return a.Grenze
	}
	return sicherung.MaxKleinesArchiv
}

func (a SicherungAdapter) jetzt() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

func dienst(ctx context.Context, verb string, units ...string) error {
	for _, u := range units {
		r, err := sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{verb, u}, Timeout: 2 * time.Minute})
		if err == nil && r.ExitCode != 0 {
			err = fmt.Errorf("systemctl %s %s: Exitcode %d", verb, u, r.ExitCode)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// postfachUmfang summiert die regulären Dateien der Postfächer.
func postfachUmfang(dir string) (int64, error) {
	var n int64
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			i, err := d.Info()
			if err != nil {
				return err
			}
			n += i.Size()
		}
		return nil
	})
	return n, err
}

// postfachTar packt die Postfächer (ID/…); nur Verzeichnisse und reguläre
// Dateien, keine Links.
func postfachTar(dir string, grenze int64) ([]byte, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		if rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		i, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: rel + "/", Mode: 0o700, ModTime: i.ModTime()})
		case d.Type().IsRegular():
			if int64(buf.Len())+i.Size() > grenze {
				return sicherung.ErrZuGross
			}
			if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: rel, Mode: 0o600, Size: i.Size(), ModTime: i.ModTime()}); err != nil {
				return err
			}
			f, err := os.Open(p)
			if err != nil {
				return err
			}
			defer f.Close()
			n, err := io.Copy(tw, io.LimitReader(f, i.Size()))
			if err == nil && n != i.Size() {
				err = errors.New("Postfachdatei während der Sicherung verändert")
			}
			return err
		}
		return nil // Sockets, Links: nicht sichern
	})
	if err != nil {
		return nil, err
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// bereinigeKopie entfernt aus einer Kopie des Mailbestands, was nicht in eine
// Sicherung gehört oder nach einer Wiederherstellung nicht gelten darf.
func bereinigeKopie(ctx context.Context, db *sql.DB, jetzt int64) error {
	return ausfuehren(ctx, db,
		anweisung{`DELETE FROM setting WHERE key LIKE 'port25%' OR key LIKE 'pruefadresse%' OR key LIKE 'pruefung.%'`, nil},
		anweisung{`DELETE FROM versand`, nil},
		anweisung{`DELETE FROM zuordnung WHERE ablauf < ?`, []any{jetzt}})
}

type anweisung struct {
	q    string
	args []any
}

// ausfuehren führt Anweisungen einzeln aus (eine Anweisung je Aufruf, damit
// Parameter eindeutig gebunden sind).
func ausfuehren(ctx context.Context, db *sql.DB, as ...anweisung) error {
	for _, a := range as {
		if _, err := db.ExecContext(ctx, a.q, a.args...); err != nil {
			return err
		}
	}
	return nil
}

// Sichern erzeugt einen konsistenten Stand bei gestopptem Dovecot.
func (a SicherungAdapter) Sichern(ctx context.Context) ([]sicherung.Datei, error) {
	dbp, pf := a.pfade()
	if a.Datenbank == "" && !Installiert() {
		return nil, errors.New("Der Mailserver ist nicht eingerichtet")
	}
	n, err := postfachUmfang(pf)
	if err != nil {
		return nil, err
	}
	if n > a.grenze() {
		return nil, sicherung.ErrZuGross
	}
	if !a.OhneDienst {
		if err := dienst(ctx, "stop", "dovecot.service"); err != nil {
			return nil, err
		}
		defer dienst(context.Background(), "start", "dovecot.service")
	}
	jetzt := a.jetzt().Unix()
	b, err := sicherung.SQLiteKopie(ctx, dbp, a.grenze(), func(ctx context.Context, db *sql.DB) error {
		return bereinigeKopie(ctx, db, jetzt)
	})
	if err != nil {
		return nil, err
	}
	t, err := postfachTar(pf, a.grenze()-int64(len(b)))
	if err != nil {
		return nil, err
	}
	haupt, err := hauptAus(ctx, b)
	if err != nil {
		return nil, err
	}
	sj, _ := json.Marshal(MailStand{Erstellt: jetzt, Haupt: haupt})
	return []sicherung.Datei{{Name: sMailDB, Daten: b}, {Name: sPostfaecher, Daten: t}, {Name: sMailStand, Daten: sj}}, nil
}

// mitKopie öffnet eine Datenbankkopie in einem temporären Verzeichnis.
func mitKopie(b []byte, f func(db *sql.DB, pfad string) error) error {
	tmp, err := os.MkdirTemp("", "fw-mail-sicherung-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	p := filepath.Join(tmp, sMailDB)
	if err := os.WriteFile(p, b, 0o600); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", "file:"+p)
	if err != nil {
		return err
	}
	defer db.Close()
	return f(db, p)
}

func hauptAus(ctx context.Context, b []byte) (string, error) {
	var h string
	err := mitKopie(b, func(db *sql.DB, _ string) error {
		return db.QueryRowContext(ctx, `SELECT name FROM domain WHERE is_primary = 1`).Scan(&h)
	})
	if err != nil {
		return "", fmt.Errorf("%w: Hauptdomain fehlt", sicherung.ErrInhalt)
	}
	return h, nil
}

// tarEintrag ist ein geprüfter Eintrag des Postfacharchivs.
type tarEintrag struct {
	id    int64
	name  string // relativ, mit Schrägstrichen
	dir   bool
	daten []byte
}

// postfachEintraege prüft das Archiv vollständig: nur ID/…, keine absoluten
// Pfade, kein .., nur Verzeichnisse und reguläre Dateien, Größen begrenzt.
func postfachEintraege(b []byte, grenze int64, jeder func(tarEintrag) error) error {
	tr := tar.NewReader(bytes.NewReader(b))
	var summe int64
	for n := 0; ; n++ {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil || n >= maxPostfachEintraege {
			return fmt.Errorf("%w: Postfacharchiv", sicherung.ErrFormat)
		}
		name := strings.TrimSuffix(h.Name, "/")
		if name == "" || strings.HasPrefix(name, "/") || path.Clean(name) != name || strings.Contains("/"+name+"/", "/../") ||
			strings.ContainsAny(name, "\\\x00") {
			return fmt.Errorf("%w (%q)", sicherung.ErrPfad, h.Name)
		}
		erster, _, _ := strings.Cut(name, "/")
		id, ok := GueltigeID(erster)
		if !ok {
			return fmt.Errorf("%w (%q)", sicherung.ErrPfad, h.Name)
		}
		e := tarEintrag{id: id, name: name}
		switch h.Typeflag {
		case tar.TypeDir:
			e.dir = true
		case tar.TypeReg:
			summe += h.Size
			if h.Size < 0 || summe > grenze {
				return sicherung.ErrZuGross
			}
			if e.daten, err = io.ReadAll(io.LimitReader(tr, h.Size+1)); err != nil || int64(len(e.daten)) != h.Size {
				return fmt.Errorf("%w: Postfacharchiv", sicherung.ErrFormat)
			}
		default:
			return fmt.Errorf("%w: unzulässiger Eintragstyp (%q)", sicherung.ErrPfad, h.Name)
		}
		if err := jeder(e); err != nil {
			return err
		}
	}
}

func (a SicherungAdapter) lese(dateien map[string][]byte) ([]byte, []byte, MailStand, error) {
	b, ok1 := dateien[sMailDB]
	t, ok2 := dateien[sPostfaecher]
	sj, ok3 := dateien[sMailStand]
	var st MailStand
	if !ok1 || !ok2 || !ok3 || len(dateien) != 3 {
		return nil, nil, st, sicherung.ErrInhalt
	}
	if json.Unmarshal(sj, &st) != nil || st.Erstellt <= 0 || st.Haupt == "" {
		return nil, nil, st, sicherung.ErrFormat
	}
	if a.Haupt != "" && st.Haupt != a.Haupt {
		return nil, nil, st, fmt.Errorf("%w: Die Mailsicherung gehört zur Hauptdomain %s, diese Installation hat %s", sicherung.ErrInhalt,
			DomainAnzeige(st.Haupt), DomainAnzeige(a.Haupt))
	}
	return b, t, st, nil
}

// Pruefen prüft Stand, Datenbankschema und Postfacharchiv, ohne etwas zu
// ändern.
func (a SicherungAdapter) Pruefen(k sicherung.Komponente, dateien map[string][]byte) error {
	if k.Schema != a.Schema() {
		return sicherung.ErrVersion
	}
	b, t, st, err := a.lese(dateien)
	if err != nil {
		return err
	}
	if err := sicherung.SQLitePruefen(context.Background(), b, migrationen); err != nil {
		return err
	}
	if h, err := hauptAus(context.Background(), b); err != nil || h != st.Haupt {
		return fmt.Errorf("%w: Hauptdomain passt nicht zum Stand", sicherung.ErrInhalt)
	}
	return postfachEintraege(t, sicherung.MaxEntpackt, func(tarEintrag) error { return nil })
}

// vorbereiten wendet den Prüfzustand und die Fristen auf die Kopie an:
// abgelaufene Testadressen-Blöcke verlieren ihre Postfächer sofort
// (SPEC.md 15.7, 17.1), abgelaufene Zuordnungen verfallen. Es liefert die
// Postfächer, deren Dateien übernommen werden.
func (a SicherungAdapter) vorbereiten(ctx context.Context, db *sql.DB, st MailStand) (map[int64]bool, error) {
	jetzt := a.jetzt().Unix()
	if err := bereinigeKopie(ctx, db, jetzt); err != nil {
		return nil, err
	}
	if err := ausfuehren(ctx, db,
		anweisung{`UPDATE alias SET blocked = 1, received_count = 0, sent_count = 0, last_incoming = 0, last_outgoing = 0
			WHERE mailbox_id IS NOT NULL AND block_id IN (SELECT id FROM testblock WHERE deleted_at = 0 AND sperre <= ?)`, []any{jetzt}},
		anweisung{`DELETE FROM mailbox WHERE kind = 'test' AND id NOT IN
			(SELECT a.mailbox_id FROM alias a JOIN testblock t ON t.id = a.block_id WHERE a.mailbox_id IS NOT NULL AND t.sperre > ?)`, []any{jetzt}},
		anweisung{`UPDATE testblock SET deleted_at = ? WHERE deleted_at = 0 AND sperre <= ?`, []any{jetzt, jetzt}},
		anweisung{`INSERT INTO setting (key, value) VALUES (?, ?), (?, ?)`, []any{EinstPruefungSeit, strconv.FormatInt(jetzt, 10),
			EinstPruefungSicherung, strconv.FormatInt(st.Erstellt, 10)}},
	); err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT id FROM mailbox`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids[id] = true
	}
	return ids, rows.Err()
}

func kontoIDs(name string) (int, int, error) {
	u, err := user.Lookup(name)
	if err != nil {
		return 0, 0, err
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	return uid, gid, nil
}

// Wiederherstellen ersetzt Mailbestand und Postfächer bei gestopptem
// Maildienst und Dovecot. Postfix nimmt währenddessen nichts an (die
// Tabellen des Maildienstes antworten nicht); danach gilt der Prüfzustand.
func (a SicherungAdapter) Wiederherstellen(ctx context.Context, dateien map[string][]byte) error {
	b, t, st, err := a.lese(dateien)
	if err != nil {
		return err
	}
	dbp, pf := a.pfade()
	var ids map[int64]bool
	err = mitKopie(b, func(db *sql.DB, p string) error {
		if ids, err = a.vorbereiten(ctx, db, st); err != nil {
			return err
		}
		db.Close()
		b, err = os.ReadFile(p)
		return err
	})
	if err != nil {
		return err
	}
	muid, mgid, vuid, vgid := os.Getuid(), os.Getgid(), os.Getuid(), os.Getgid()
	if !a.OhneDienst {
		if muid, mgid, err = kontoIDs(Konto); err != nil {
			return err
		}
		if vuid, vgid, err = kontoIDs(PostfachKonto); err != nil {
			return err
		}
	}
	// Neue Postfächer neben den alten aufbauen; erst nach vollständigem
	// Auspacken austauschen.
	neu := pf + ".wiederherstellung"
	os.RemoveAll(neu)
	if err := os.Mkdir(neu, 0o700); err != nil {
		return err
	}
	defer os.RemoveAll(neu)
	err = postfachEintraege(t, sicherung.MaxEntpackt, func(e tarEintrag) error {
		if !ids[e.id] {
			return nil // abgelaufene Testadresse oder entferntes Postfach
		}
		ziel := filepath.Join(neu, filepath.FromSlash(e.name))
		if e.dir {
			if err := os.MkdirAll(ziel, 0o700); err != nil {
				return err
			}
		} else {
			if err := os.MkdirAll(filepath.Dir(ziel), 0o700); err != nil {
				return err
			}
			if err := os.WriteFile(ziel, e.daten, 0o600); err != nil {
				return err
			}
		}
		return os.Lchown(ziel, vuid, vgid)
	})
	if err != nil {
		return err
	}
	filepath.WalkDir(neu, func(p string, d fs.DirEntry, err error) error {
		if err == nil {
			os.Lchown(p, vuid, vgid)
		}
		return nil
	})
	if !a.OhneDienst {
		if err := dienst(ctx, "stop", "familienwoelkchen-maild.service", "dovecot.service"); err != nil {
			return err
		}
	}
	if err := sicherung.SQLiteErsetzen(dbp, b, muid, mgid); err != nil {
		return err
	}
	alt := pf + ".alt"
	os.RemoveAll(alt)
	if err := os.Rename(pf, alt); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.Rename(neu, pf); err != nil {
		os.Rename(alt, pf)
		return err
	}
	os.RemoveAll(alt)
	if a.OhneDienst {
		return nil
	}
	return dienst(ctx, "start", "dovecot.service", "familienwoelkchen-maild.service")
}
