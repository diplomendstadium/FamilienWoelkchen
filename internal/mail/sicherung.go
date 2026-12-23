package mail

import (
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

// postfachTar packt die Postfächer (ID/…) in den Speicher (kleine
// Sicherung); nur Verzeichnisse und reguläre Dateien, keine Links.
func postfachTar(dir string, grenze int64) ([]byte, error) {
	var buf bytes.Buffer
	if err := sicherung.BaumTar(&buf, dir, nil, false, grenze); err != nil {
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

// kopie erzeugt Datenbankkopie und Stand (Dovecot ist gestoppt).
func (a SicherungAdapter) kopie(ctx context.Context, grenze int64) (b, sj []byte, err error) {
	dbp, _ := a.pfade()
	jetzt := a.jetzt().Unix()
	b, err = sicherung.SQLiteKopie(ctx, dbp, grenze, func(ctx context.Context, db *sql.DB) error {
		return bereinigeKopie(ctx, db, jetzt)
	})
	if err != nil {
		return nil, nil, err
	}
	haupt, err := hauptAus(ctx, b)
	if err != nil {
		return nil, nil, err
	}
	sj, _ = json.Marshal(MailStand{Erstellt: jetzt, Haupt: haupt})
	return b, sj, nil
}

// Sichern erzeugt einen konsistenten Stand bei gestopptem Dovecot.
func (a SicherungAdapter) Sichern(ctx context.Context) ([]sicherung.Datei, error) {
	_, pf := a.pfade()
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
	b, sj, err := a.kopie(ctx, a.grenze())
	if err != nil {
		return nil, err
	}
	t, err := postfachTar(pf, a.grenze()-int64(len(b)))
	if err != nil {
		return nil, err
	}
	return []sicherung.Datei{{Name: sMailDB, Daten: b}, {Name: sPostfaecher, Daten: t}, {Name: sMailStand, Daten: sj}}, nil
}

// Gross: Die Postfächer sind im Vollbackup ein Strom.
func (SicherungAdapter) Gross(d string) bool { return d == sPostfaecher }

// StromSichern hält Dovecot bis zum Ende des Vollbackups gestoppt (SPEC.md
// 17.2): keine IMAP-Zugriffe und keine Zustellung; Postfix lehnt neue Mails
// für lokale Postfächer vorübergehend ab (Kontingentprüfung nicht
// erreichbar, 451), einliefernde Server versuchen es später erneut.
func (a SicherungAdapter) StromSichern(ctx context.Context) ([]sicherung.Datei, []sicherung.Quelle, func(), error) {
	frei := func() {}
	_, pf := a.pfade()
	if a.Datenbank == "" && !Installiert() {
		return nil, nil, frei, errors.New("Der Mailserver ist nicht eingerichtet")
	}
	if !a.OhneDienst {
		frei = func() { dienst(context.Background(), "start", "dovecot.service") }
		if err := dienst(ctx, "stop", "dovecot.service"); err != nil {
			return nil, nil, frei, err
		}
	}
	b, sj, err := a.kopie(ctx, sicherung.MaxDatei)
	if err != nil {
		return nil, nil, frei, err
	}
	return []sicherung.Datei{{Name: sMailDB, Daten: b}, {Name: sMailStand, Daten: sj}},
		[]sicherung.Quelle{{Name: sPostfaecher, Schreiben: func(w io.Writer, trocken bool) error {
			return sicherung.BaumTar(w, pf, nil, trocken, 0)
		}}}, frei, nil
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

// postfachLesen prüft das Postfacharchiv beim Lesen: nur ID/…, sichere
// relative Pfade, nur Verzeichnisse und reguläre Dateien.
func postfachLesen(r io.Reader, jeder func(id int64, e sicherung.BaumEintrag) error) error {
	return sicherung.BaumLesen(r, func(e sicherung.BaumEintrag) error {
		erster, _, _ := strings.Cut(e.Name, "/")
		id, ok := GueltigeID(erster)
		if !ok {
			return fmt.Errorf("%w (%q)", sicherung.ErrPfad, e.Name)
		}
		return jeder(id, e)
	})
}

// teilen trennt das Postfacharchiv einer kleinen Sicherung ab.
func teilen(dateien map[string][]byte) ([]byte, map[string][]byte, error) {
	t, ok := dateien[sPostfaecher]
	if !ok {
		return nil, nil, sicherung.ErrInhalt
	}
	klein := map[string][]byte{}
	for k, v := range dateien {
		if k != sPostfaecher {
			klein[k] = v
		}
	}
	return t, klein, nil
}

func (a SicherungAdapter) leseKlein(dateien map[string][]byte) ([]byte, MailStand, error) {
	b, ok1 := dateien[sMailDB]
	sj, ok2 := dateien[sMailStand]
	var st MailStand
	if !ok1 || !ok2 || len(dateien) != 2 {
		return nil, st, sicherung.ErrInhalt
	}
	if json.Unmarshal(sj, &st) != nil || st.Erstellt <= 0 || st.Haupt == "" {
		return nil, st, sicherung.ErrFormat
	}
	if a.Haupt != "" && st.Haupt != a.Haupt {
		return nil, st, fmt.Errorf("%w: Die Mailsicherung gehört zur Hauptdomain %s, diese Installation hat %s", sicherung.ErrInhalt,
			DomainAnzeige(st.Haupt), DomainAnzeige(a.Haupt))
	}
	return b, st, nil
}

// PruefenKlein prüft Stand und Datenbankschema.
func (a SicherungAdapter) PruefenKlein(k sicherung.Komponente, klein map[string][]byte) error {
	if k.Schema != a.Schema() {
		return sicherung.ErrVersion
	}
	b, st, err := a.leseKlein(klein)
	if err != nil {
		return err
	}
	if err := sicherung.SQLitePruefen(context.Background(), b, migrationen); err != nil {
		return err
	}
	if h, err := hauptAus(context.Background(), b); err != nil || h != st.Haupt {
		return fmt.Errorf("%w: Hauptdomain passt nicht zum Stand", sicherung.ErrInhalt)
	}
	return nil
}

// Pruefen prüft Stand, Datenbankschema und Postfacharchiv, ohne etwas zu
// ändern.
func (a SicherungAdapter) Pruefen(k sicherung.Komponente, dateien map[string][]byte) error {
	t, klein, err := teilen(dateien)
	if err != nil {
		return err
	}
	if err := a.PruefenKlein(k, klein); err != nil {
		return err
	}
	return postfachLesen(bytes.NewReader(t), func(int64, sicherung.BaumEintrag) error { return nil })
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

// bereitPfad nimmt die Postfächer einer Wiederherstellung neben dem Bestand
// auf (gleiches Dateisystem: Austausch per Umbenennen).
func (a SicherungAdapter) bereitPfad() string {
	_, pf := a.pfade()
	return pf + ".wiederherstellung"
}

// BereitDir ist das Dateisystem der Postfächer.
func (a SicherungAdapter) BereitDir(string) string {
	_, pf := a.pfade()
	return filepath.Dir(pf)
}

func (a SicherungAdapter) postfachKonto() (int, int, error) {
	if a.OhneDienst {
		return -1, -1, nil
	}
	return kontoIDs(PostfachKonto)
}

// Bereitstellen prüft das Postfacharchiv und entpackt es (ohne nurPruefen)
// neben die Postfächer, mit Eigentümer des Postfachkontos.
func (a SicherungAdapter) Bereitstellen(ctx context.Context, d string, r io.Reader, nurPruefen bool) error {
	if d != sPostfaecher {
		return sicherung.ErrInhalt
	}
	if nurPruefen {
		return postfachLesen(r, func(int64, sicherung.BaumEintrag) error { return nil })
	}
	uid, gid, err := a.postfachKonto()
	if err != nil {
		return err
	}
	ziel := a.bereitPfad()
	z, err := sicherung.NeuerZielbaum(ziel, 0o700, 0o600, uid, gid)
	if err != nil {
		return err
	}
	defer z.Close()
	err = postfachLesen(r, func(_ int64, e sicherung.BaumEintrag) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return z.Anlegen(e)
	})
	if err != nil {
		os.RemoveAll(ziel)
		return fmt.Errorf("Postfacharchiv: %w", err)
	}
	return nil
}

// Verwerfen entfernt bereitgestellte Postfächer.
func (a SicherungAdapter) Verwerfen() { os.RemoveAll(a.bereitPfad()) }

// Wiederherstellen stellt eine kleine Sicherung wieder her: Postfächer neben
// dem Bestand bereitstellen, dann wie beim Vollbackup austauschen.
func (a SicherungAdapter) Wiederherstellen(ctx context.Context, dateien map[string][]byte) error {
	t, klein, err := teilen(dateien)
	if err != nil {
		return err
	}
	if _, _, err := a.leseKlein(klein); err != nil {
		return err
	}
	if err := a.Bereitstellen(ctx, sPostfaecher, bytes.NewReader(t), false); err != nil {
		return err
	}
	defer a.Verwerfen()
	return a.WiederherstellenBereit(ctx, klein)
}

// WiederherstellenBereit ersetzt Mailbestand und Postfächer bei gestopptem
// Maildienst und Dovecot. Postfix nimmt währenddessen nichts an (die
// Tabellen des Maildienstes antworten nicht); danach gilt der Prüfzustand.
// Postfächer abgelaufener Testadressen und entfernte Postfächer werden nicht
// übernommen.
func (a SicherungAdapter) WiederherstellenBereit(ctx context.Context, klein map[string][]byte) error {
	b, st, err := a.leseKlein(klein)
	if err != nil {
		return err
	}
	neu := a.bereitPfad()
	if s, err := os.Lstat(neu); err != nil || !s.IsDir() {
		return errors.New("Postfächer sind nicht bereitgestellt")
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
	eintraege, err := os.ReadDir(neu)
	if err != nil {
		return err
	}
	for _, e := range eintraege {
		if id, ok := GueltigeID(e.Name()); !ok || !ids[id] {
			// abgelaufene Testadresse oder entferntes Postfach
			if err := os.RemoveAll(filepath.Join(neu, e.Name())); err != nil {
				return err
			}
		}
	}
	muid, mgid := os.Getuid(), os.Getgid()
	if !a.OhneDienst {
		if muid, mgid, err = kontoIDs(Konto); err != nil {
			return err
		}
		if err := dienst(ctx, "stop", "familienwoelkchen-maild.service", "dovecot.service"); err != nil {
			return err
		}
	}
	if err := sicherung.SQLiteErsetzen(dbp, b, muid, mgid); err != nil {
		return err
	}
	// Der bisherige Bestand bleibt bis RueckwegEntfernen als Rückweg liegen.
	if err := sicherung.OrdnerTauschen(pf, neu); err != nil {
		return err
	}
	return a.Freigeben(ctx)
}

// RueckwegAnlegen hält Maildienst und Dovecot an und sichert die Datenbank; die
// Postfächer behält der Austausch selbst.
func (a SicherungAdapter) RueckwegAnlegen(ctx context.Context, dir string) error {
	if err := a.anhalten(ctx); err != nil {
		return err
	}
	dbp, pf := a.pfade()
	if err := sicherung.OrdnerVorbereiten(pf); err != nil {
		return err
	}
	return sicherung.DateienSichern(dir, sicherung.MitJournal(dbp)...)
}

func (a SicherungAdapter) Zuruecknehmen(ctx context.Context, dir string) error {
	if err := a.anhalten(ctx); err != nil {
		return err
	}
	_, pf := a.pfade()
	return errors.Join(sicherung.DateienZurueck(dir), sicherung.OrdnerZurueck(pf))
}

func (a SicherungAdapter) Freigeben(ctx context.Context) error {
	if a.OhneDienst {
		return nil
	}
	return dienst(ctx, "start", "dovecot.service", "familienwoelkchen-maild.service")
}

func (a SicherungAdapter) RueckwegEntfernen() error {
	_, pf := a.pfade()
	return os.RemoveAll(pf + ".alt")
}

func (a SicherungAdapter) anhalten(ctx context.Context) error {
	if a.OhneDienst {
		return nil
	}
	return dienst(ctx, "stop", "familienwoelkchen-maild.service", "dovecot.service")
}
