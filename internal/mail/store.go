package mail

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"database/sql"
	"encoding/base32"
	"encoding/pem"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sqlitex"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// Mailbestand (SPEC.md 8.1 Zeile „Mail“, 15.1, 15.2, 15.4). Keine Inhalte,
// keine Absender- oder Empfängerhistorie; nur Domains, Aliase mit Summen,
// Postfächer mit Prüfwert und Einstellungen.

var migrationen = []string{
	`CREATE TABLE schema_version (version INTEGER NOT NULL);
	CREATE TABLE domain (
		id INTEGER PRIMARY KEY,
		name TEXT NOT NULL UNIQUE CHECK (length(name) BETWEEN 3 AND 253),
		is_primary INTEGER NOT NULL DEFAULT 0 CHECK (is_primary IN (0, 1)),
		accepting INTEGER NOT NULL DEFAULT 1 CHECK (accepting IN (0, 1)),
		catchall INTEGER NOT NULL DEFAULT 1 CHECK (catchall IN (0, 1)),
		verified INTEGER NOT NULL DEFAULT 0 CHECK (verified IN (0, 1)),
		verify_token TEXT NOT NULL,
		dkim_selector TEXT NOT NULL,
		dkim_key TEXT NOT NULL,
		dns_state TEXT NOT NULL DEFAULT '',
		dns_ok INTEGER NOT NULL DEFAULT 0 CHECK (dns_ok IN (0, 1)),
		dns_checked_at INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL
	);
	CREATE UNIQUE INDEX domain_primary ON domain(is_primary) WHERE is_primary = 1;
	CREATE TABLE mailbox (
		-- AUTOINCREMENT: Die ID ist der Verzeichnisname des Postfachs und wird
		-- nie wiederverwendet, auch wenn ein altes Verzeichnis übrig blieb.
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		kind TEXT NOT NULL CHECK (kind IN ('sammel', 'alias', 'test')),
		login TEXT NOT NULL UNIQUE,
		password_verifier TEXT NOT NULL DEFAULT '',
		credential_version INTEGER NOT NULL DEFAULT 0,
		quota_bytes INTEGER NOT NULL CHECK (quota_bytes > 0),
		daily_send_limit INTEGER NOT NULL CHECK (daily_send_limit >= 0),
		default_sender_alias_id INTEGER REFERENCES alias(id) ON DELETE SET NULL,
		created_at INTEGER NOT NULL
	);
	CREATE UNIQUE INDEX mailbox_sammel ON mailbox(kind) WHERE kind = 'sammel';
	CREATE TABLE alias (
		id INTEGER PRIMARY KEY,
		domain_id INTEGER NOT NULL REFERENCES domain(id) ON DELETE CASCADE,
		localpart TEXT NOT NULL CHECK (length(localpart) BETWEEN 1 AND 64),
		origin TEXT NOT NULL CHECK (origin IN ('catchall', 'manuell', 'versand', 'test')),
		blocked INTEGER NOT NULL DEFAULT 0 CHECK (blocked IN (0, 1)),
		mailbox_id INTEGER UNIQUE REFERENCES mailbox(id) ON DELETE SET NULL,
		created_at INTEGER NOT NULL,
		last_incoming INTEGER NOT NULL DEFAULT 0,
		last_outgoing INTEGER NOT NULL DEFAULT 0,
		received_count INTEGER NOT NULL DEFAULT 0,
		sent_count INTEGER NOT NULL DEFAULT 0,
		UNIQUE (domain_id, localpart)
	);
	CREATE TABLE setting (key TEXT PRIMARY KEY, value TEXT NOT NULL);`,
	// P3: Zuordnung für die Absenderkorrektur (SPEC.md 15.3: Prüfwert der
	// Message-ID mit eigenem Schlüssel und Alias, 90 Tage), Versandzähler je
	// Postfach und Kalendertag, Summenzähler je Prüfart (SPEC.md 15.6).
	`CREATE TABLE zuordnung (
		pruefwert BLOB NOT NULL,
		alias TEXT NOT NULL,
		ablauf INTEGER NOT NULL,
		PRIMARY KEY (pruefwert, alias)
	) WITHOUT ROWID;
	CREATE INDEX zuordnung_ablauf ON zuordnung(ablauf);
	CREATE TABLE versand (
		mailbox_id INTEGER NOT NULL REFERENCES mailbox(id) ON DELETE CASCADE,
		tag TEXT NOT NULL,
		n INTEGER NOT NULL,
		PRIMARY KEY (mailbox_id, tag)
	) WITHOUT ROWID;
	CREATE TABLE zaehler (name TEXT PRIMARY KEY, n INTEGER NOT NULL) WITHOUT ROWID;`,
	// P5: Testadressen-Blöcke (SPEC.md 15.7). ablauf ist der letzte gültige
	// Tag (Europe/Berlin), sperre 00:00 Uhr des Folgetags; deleted_at setzt
	// die Löschung der Postfächer, danach bleiben die Aliase gesperrt.
	`CREATE TABLE testblock (
		id INTEGER PRIMARY KEY,
		name TEXT NOT NULL DEFAULT '' CHECK (length(name) <= 80),
		domain_id INTEGER NOT NULL REFERENCES domain(id) ON DELETE CASCADE,
		ablauf TEXT NOT NULL CHECK (length(ablauf) = 10),
		sperre INTEGER NOT NULL,
		quota_bytes INTEGER NOT NULL CHECK (quota_bytes > 0),
		daily_send_limit INTEGER NOT NULL CHECK (daily_send_limit >= 0),
		anzahl INTEGER NOT NULL CHECK (anzahl BETWEEN 1 AND 50),
		created_at INTEGER NOT NULL,
		deleted_at INTEGER NOT NULL DEFAULT 0
	);
	ALTER TABLE alias ADD COLUMN block_id INTEGER REFERENCES testblock(id) ON DELETE SET NULL;
	CREATE INDEX alias_block ON alias(block_id) WHERE block_id IS NOT NULL;`,
	// P6: getrennte Versandzähler (SPEC.md 15.3). n zählt Nachrichten mit
	// mindestens einem Empfänger außerhalb des Servers, intern solche nur an
	// Adressen dieses Servers.
	`ALTER TABLE versand ADD COLUMN intern INTEGER NOT NULL DEFAULT 0;`,
	// v2.1 (Befund F-05): Zeitpunkte neu erzeugter Postfachzugänge der
	// letzten 24 Stunden; maild zieht daraus seine eigene Grenze.
	`CREATE TABLE zugang_neu (zeit INTEGER NOT NULL);`,
}

// Standardwerte (SPEC.md 15.2).
const (
	StandardKontingent    = 1_000_000_000 // 1 GB
	StandardVersandgrenze = 50
	// InternFaktor: Die Grenze für Nachrichten nur an Adressen dieses Servers
	// ist immer dieses Vielfache der eingestellten Versandgrenze (SPEC.md 15.3).
	InternFaktor      = 3
	MaxAliaseJeDomain = 1000
	// SammelLokalteil ist der Anmeldename des Sammelpostfachs unter
	// mail.HAUPTDOMAIN.
	SammelLokalteil = "sammelpostfach"
	// DKIMSelektor ist der Selektor der ersten Schlüsselgeneration.
	DKIMSelektor = "fw1"
	// MaxNeueZugaenge: So viele Zugänge bestehender Postfächer erzeugt maild
	// höchstens in ZugangFenster Sekunden neu (Befund F-05); jeder wird als
	// Sicherheitsereignis gemeldet. Erstzugänge neuer Postfächer zählen nicht;
	// das Erneuern eines Testadressen-Blocks zählt als ein Zugang.
	MaxNeueZugaenge = 5
	ZugangFenster   = 24 * 60 * 60
)

var (
	ErrNichtGefunden   = errors.New("nicht gefunden")
	ErrDomainVorhanden = errors.New("Diese Domain ist schon angelegt.")
	ErrAliasVorhanden  = errors.New("Diesen Alias gibt es schon.")
	ErrReserviert      = errors.New("postmaster@ und abuse@ sind für jede Domain reserviert und gehen immer ins Sammelpostfach.")
	ErrAliasGrenze     = fmt.Errorf("Eine Domain hat höchstens %d Aliase.", MaxAliaseJeDomain)
)

// Store ist der Mailbestand.
type Store struct {
	DB  *sql.DB
	Now func() time.Time
	// Haupt ist die Hauptdomain der Instanz (ASCII).
	Haupt string

	// aliasMu hält Prüfung der Tagesgrenze und Anlage automatischer Aliase
	// zusammen (gleichzeitige Mails).
	aliasMu sync.Mutex
}

// OeffneStore öffnet und migriert die Datenbank.
func OeffneStore(pfad, haupt string) (*Store, error) {
	db, err := sqlitex.Open(pfad)
	if err != nil {
		return nil, err
	}
	if err := sqlitex.Migrate(db, migrationen); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{DB: db, Now: time.Now, Haupt: haupt}, nil
}

// Intern ist mail.HAUPTDOMAIN: Anmeldename des Sammelpostfachs, Prüfadresse
// und Absender der Benachrichtigungen; keine Aliasdomain (SPEC.md 15.1).
func (s *Store) Intern() string { return Hostname(s.Haupt) }

// SammelLogin ist der Anmeldename des Sammelpostfachs.
func (s *Store) SammelLogin() string { return SammelLokalteil + "@" + s.Intern() }

func (s *Store) jetzt() int64 { return s.Now().Unix() }

// Domain ist eine Maildomain.
type Domain struct {
	ID             int64
	Name           string
	Primaer        bool
	Annahme        bool
	Catchall       bool
	Verifiziert    bool
	Token          string
	Selektor       string
	DKIMSchluessel string
	DNSZustand     string
	DNSOK          bool
	DNSGeprueft    int64
	Angelegt       int64
	Aliase         int
}

const domainSpalten = `d.id, d.name, d.is_primary, d.accepting, d.catchall, d.verified, d.verify_token, d.dkim_selector, d.dkim_key, d.dns_state, d.dns_ok, d.dns_checked_at, d.created_at,
	(SELECT count(*) FROM alias a WHERE a.domain_id = d.id)`

func scanDomain(r interface{ Scan(...any) error }) (Domain, error) {
	var d Domain
	err := r.Scan(&d.ID, &d.Name, &d.Primaer, &d.Annahme, &d.Catchall, &d.Verifiziert, &d.Token, &d.Selektor, &d.DKIMSchluessel,
		&d.DNSZustand, &d.DNSOK, &d.DNSGeprueft, &d.Angelegt, &d.Aliase)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNichtGefunden
	}
	return d, err
}

// Domains liefert alle Domains: die Hauptdomain zuerst, danach alphabetisch
// nach der angezeigten Unicode-Form (SPEC.md 15.4).
func (s *Store) Domains(ctx context.Context) ([]Domain, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+domainSpalten+` FROM domain d ORDER BY d.is_primary DESC, d.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Domain
	for rows.Next() {
		d, err := scanDomain(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	SortiereDomains(out)
	return out, nil
}

// SortiereDomains ordnet die Hauptdomain zuerst, danach die übrigen nach
// ihrer Anzeigeform mit deutscher Sortierung ohne Unterschied von Groß- und
// Kleinschreibung und Akzenten (ä wie a, ß wie ss); Gleichstand nach dem
// technischen Namen.
func SortiereDomains(ds []Domain) {
	c := collate.New(language.German, collate.Loose)
	anz := make(map[string]string, len(ds))
	for _, d := range ds {
		anz[d.Name] = DomainAnzeige(d.Name)
	}
	slices.SortStableFunc(ds, func(a, b Domain) int {
		if a.Primaer != b.Primaer {
			if a.Primaer {
				return -1
			}
			return 1
		}
		if k := c.CompareString(anz[a.Name], anz[b.Name]); k != 0 {
			return k
		}
		return strings.Compare(a.Name, b.Name)
	})
}

// DomainNach liefert eine Domain nach ID.
func (s *Store) DomainNach(ctx context.Context, id int64) (Domain, error) {
	return scanDomain(s.DB.QueryRowContext(ctx, `SELECT `+domainSpalten+` FROM domain d WHERE d.id = ?`, id))
}

// DomainName liefert eine Domain nach Namen (ASCII).
func (s *Store) DomainName(ctx context.Context, name string) (Domain, error) {
	return scanDomain(s.DB.QueryRowContext(ctx, `SELECT `+domainSpalten+` FROM domain d WHERE d.name = ?`, name))
}

func zufallsToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b))
}

// neuerDKIMSchluessel erzeugt einen RSA-2048-Schlüssel (PKCS#8, PEM).
var neuerDKIMSchluessel = func() (string, error) {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", err
	}
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		return "", err
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), nil
}

// Einrichten legt Hauptdomain und Sammelpostfach an, falls sie fehlen
// (SPEC.md 15.1: Hauptdomain automatisch, gilt als nachgewiesen).
func (s *Store) Einrichten(ctx context.Context) error {
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM domain WHERE is_primary = 1`).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		key, err := neuerDKIMSchluessel()
		if err != nil {
			return err
		}
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO domain (name, is_primary, verified, verify_token, dkim_selector, dkim_key, created_at)
			VALUES (?, 1, 1, ?, ?, ?, ?)`, s.Haupt, zufallsToken(20), DKIMSelektor, key, s.jetzt()); err != nil {
			return err
		}
	}
	// Nur einfügen, wenn es fehlt: Auch ein ignoriertes INSERT verbraucht
	// eine AUTOINCREMENT-Nummer.
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM mailbox WHERE kind = 'sammel'`).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO mailbox (kind, login, quota_bytes, daily_send_limit, created_at)
			VALUES ('sammel', ?, ?, ?, ?)`, s.SammelLogin(), StandardKontingent, StandardVersandgrenze, s.jetzt()); err != nil {
			return err
		}
	}
	return nil
}

// LernAliase sind die Kontaktadressen der Lernspiele unter der Hauptdomain
// (SPEC.md 10.5, 15.1). Sie sind gewöhnliche Aliase ins Sammelpostfach.
var LernAliase = []string{"1x1", "erdkundig"}

// keyLernAliase merkt sich, dass die Aliase einmal angelegt wurden: Sperrt
// oder löscht der Admin sie später, bleibt es dabei.
// Der Maildienst ruft LernAliaseEinrichten beim Start nach Einrichten auf.
const keyLernAliase = "lernaliase_angelegt"

func (s *Store) LernAliaseEinrichten(ctx context.Context) error {
	if s.Einstellung(ctx, keyLernAliase, "") != "" {
		return nil
	}
	d, err := s.DomainName(ctx, s.Haupt)
	if err != nil {
		return err
	}
	for _, l := range LernAliase {
		if _, err := s.AliasAnlegen(ctx, d.ID, l, "manuell"); err != nil && !errors.Is(err, ErrAliasVorhanden) && !errors.Is(err, ErrAliasGrenze) {
			return err
		}
	}
	return s.EinstellungSetzen(ctx, keyLernAliase, "1")
}

// IstLernAlias meldet, ob a eine Kontaktadresse der Lernspiele ist.
func (s *Store) IstLernAlias(a Alias) bool {
	return a.Domain == s.Haupt && slices.Contains(LernAliase, a.Lokalteil)
}

// DomainAnlegen legt eine weitere Domain an; sie nimmt erst nach TXT-Nachweis
// und bestandener DNS-Prüfung Mails an.
func (s *Store) DomainAnlegen(ctx context.Context, eingabe string) (Domain, error) {
	name, err := NormDomain(eingabe)
	if err != nil {
		return Domain{}, err
	}
	if name == s.Intern() || strings.HasSuffix(name, "."+s.Intern()) {
		return Domain{}, fachFehler{"mail." + s.Haupt + " ist für interne Adressen reserviert."}
	}
	if _, err := s.DomainName(ctx, name); err == nil {
		return Domain{}, ErrDomainVorhanden
	}
	key, err := neuerDKIMSchluessel()
	if err != nil {
		return Domain{}, err
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO domain (name, verify_token, dkim_selector, dkim_key, created_at) VALUES (?, ?, ?, ?, ?)`,
		name, zufallsToken(20), DKIMSelektor, key, s.jetzt())
	if err != nil {
		return Domain{}, err
	}
	id, _ := res.LastInsertId()
	return s.DomainNach(ctx, id)
}

// DomainEinstellen setzt Annahme und Catchall.
func (s *Store) DomainEinstellen(ctx context.Context, id int64, annahme, catchall bool) error {
	return s.aendern(ctx, `UPDATE domain SET accepting = ?, catchall = ? WHERE id = ?`, annahme, catchall, id)
}

// DomainEntfernen entfernt eine weitere Domain samt ihrer Aliase. Die
// Hauptdomain und Domains mit Alias-Postfächern bleiben.
func (s *Store) DomainEntfernen(ctx context.Context, id int64) error {
	d, err := s.DomainNach(ctx, id)
	if err != nil {
		return err
	}
	if d.Primaer {
		return fachFehler{"Die Hauptdomain kann nicht entfernt werden."}
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM alias WHERE domain_id = ? AND mailbox_id IS NOT NULL`, id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return fachFehler{fmt.Sprintf("Die Domain hat noch %d Alias-Postfächer; diese zuerst entfernen.", n)}
	}
	if err := s.aendern(ctx, `DELETE FROM domain WHERE id = ?`, id); err != nil {
		return err
	}
	return s.verlaufDomainVergessen(ctx, d.Name)
}

// DNSSpeichern hält das Ergebnis der DNS-Prüfung fest.
func (s *Store) DNSSpeichern(ctx context.Context, id int64, zustand string, ok, verifiziert bool) error {
	return s.aendern(ctx, `UPDATE domain SET dns_state = ?, dns_ok = ?, dns_checked_at = ?, verified = max(verified, ?) WHERE id = ?`,
		zustand, ok, s.jetzt(), verifiziert, id)
}

func (s *Store) aendern(ctx context.Context, q string, args ...any) error {
	res, err := s.DB.ExecContext(ctx, q, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNichtGefunden
	}
	return nil
}

// Alias ist ein Alias einer Domain.
type Alias struct {
	ID         int64
	DomainID   int64
	Domain     string
	Lokalteil  string
	Herkunft   string
	Gesperrt   bool
	PostfachID int64 // 0: Sammelpostfach
	Angelegt   int64
	LetzteEin  int64
	LetzteAus  int64
	Angenommen int64
	Versendet  int64
	BlockID    int64 // 0: kein Testadressen-Block
}

// Adresse ist lokalteil@domain.
func (a Alias) Adresse() string { return a.Lokalteil + "@" + a.Domain }

// Letzte ist die letzte angenommene oder versendete Mail.
func (a Alias) Letzte() int64 { return max(a.LetzteEin, a.LetzteAus) }

const aliasSpalten = `a.id, a.domain_id, d.name, a.localpart, a.origin, a.blocked, coalesce(a.mailbox_id, 0), a.created_at,
	a.last_incoming, a.last_outgoing, a.received_count, a.sent_count, coalesce(a.block_id, 0)`

func scanAlias(r interface{ Scan(...any) error }) (Alias, error) {
	var a Alias
	err := r.Scan(&a.ID, &a.DomainID, &a.Domain, &a.Lokalteil, &a.Herkunft, &a.Gesperrt, &a.PostfachID, &a.Angelegt,
		&a.LetzteEin, &a.LetzteAus, &a.Angenommen, &a.Versendet, &a.BlockID)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNichtGefunden
	}
	return a, err
}

// Aliase einer Domain, absteigend nach letzter Mail, dann nach Alias
// (SPEC.md 15.4).
func (s *Store) Aliase(ctx context.Context, domainID int64) ([]Alias, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+aliasSpalten+` FROM alias a JOIN domain d ON d.id = a.domain_id
		WHERE a.domain_id = ? ORDER BY max(a.last_incoming, a.last_outgoing) DESC, a.localpart`, domainID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Alias
	for rows.Next() {
		a, err := scanAlias(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// AliasNach liefert einen Alias nach ID.
func (s *Store) AliasNach(ctx context.Context, id int64) (Alias, error) {
	return scanAlias(s.DB.QueryRowContext(ctx, `SELECT `+aliasSpalten+` FROM alias a JOIN domain d ON d.id = a.domain_id WHERE a.id = ?`, id))
}

// AliasAdresse liefert einen Alias nach Lokalteil und Domain (ASCII).
func (s *Store) AliasAdresse(ctx context.Context, lokal, domain string) (Alias, error) {
	return scanAlias(s.DB.QueryRowContext(ctx, `SELECT `+aliasSpalten+` FROM alias a JOIN domain d ON d.id = a.domain_id
		WHERE d.name = ? AND a.localpart = ?`, domain, lokal))
}

// AliasAnlegen legt einen Alias an (Grenze 1.000 je Domain, SPEC.md 15.4).
func (s *Store) AliasAnlegen(ctx context.Context, domainID int64, lokal, herkunft string) (Alias, error) {
	if Reserviert[lokal] {
		return Alias{}, ErrReserviert
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Alias{}, err
	}
	defer tx.Rollback()
	var n, vorhanden int
	if err := tx.QueryRowContext(ctx, `SELECT count(*), coalesce(sum(localpart = ?), 0) FROM alias WHERE domain_id = ?`, lokal, domainID).Scan(&n, &vorhanden); err != nil {
		return Alias{}, err
	}
	if vorhanden > 0 {
		return Alias{}, ErrAliasVorhanden
	}
	if n >= MaxAliaseJeDomain {
		return Alias{}, ErrAliasGrenze
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO alias (domain_id, localpart, origin, created_at) VALUES (?, ?, ?, ?)`, domainID, lokal, herkunft, s.jetzt())
	if err != nil {
		return Alias{}, err
	}
	if err := tx.Commit(); err != nil {
		return Alias{}, err
	}
	id, _ := res.LastInsertId()
	return s.AliasNach(ctx, id)
}

// AliasSperren sperrt oder entsperrt einen Alias.
func (s *Store) AliasSperren(ctx context.Context, id int64, gesperrt bool) error {
	return s.aendern(ctx, `UPDATE alias SET blocked = ? WHERE id = ?`, gesperrt, id)
}

// AliasLoeschen löscht einen nie benutzten Alias ohne Postfach; benutzte
// Aliase werden gesperrt, nicht gelöscht (SPEC.md 15.1).
func (s *Store) AliasLoeschen(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM alias WHERE id = ? AND received_count = 0 AND sent_count = 0 AND mailbox_id IS NULL AND block_id IS NULL`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fachFehler{"Nur nie benutzte Aliase ohne eigenes Postfach lassen sich löschen; benutzte Aliase werden gesperrt. Testadressen werden über ihren Block verwaltet."}
	}
	return nil
}

// Postfach ist ein Postfach.
type Postfach struct {
	ID               int64
	Art              string
	Login            string
	Pruefwert        string
	Version          int64
	Kontingent       int64
	Versandgrenze    int64
	StandardAbsender int64
	Angelegt         int64
	AliasID          int64
	// Sperre ist bei Testadressen der Beginn der Sperre (Unix), sonst 0.
	Sperre int64
}

// Gesperrt meldet, ob ein Testadressen-Postfach abgelaufen ist.
func (p Postfach) Gesperrt(jetzt int64) bool { return p.Sperre != 0 && jetzt >= p.Sperre }

const postfachSpalten = `m.id, m.kind, m.login, m.password_verifier, m.credential_version, m.quota_bytes, m.daily_send_limit,
	coalesce(m.default_sender_alias_id, 0), m.created_at, coalesce((SELECT a.id FROM alias a WHERE a.mailbox_id = m.id), 0),
	coalesce((SELECT t.sperre FROM alias a JOIN testblock t ON t.id = a.block_id WHERE a.mailbox_id = m.id), 0)`

func scanPostfach(r interface{ Scan(...any) error }) (Postfach, error) {
	var p Postfach
	err := r.Scan(&p.ID, &p.Art, &p.Login, &p.Pruefwert, &p.Version, &p.Kontingent, &p.Versandgrenze, &p.StandardAbsender, &p.Angelegt, &p.AliasID, &p.Sperre)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNichtGefunden
	}
	return p, err
}

// Postfaecher liefert alle Postfächer, das Sammelpostfach zuerst.
func (s *Store) Postfaecher(ctx context.Context) ([]Postfach, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+postfachSpalten+` FROM mailbox m ORDER BY m.kind = 'sammel' DESC, m.login`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Postfach
	for rows.Next() {
		p, err := scanPostfach(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// PostfachNach liefert ein Postfach nach ID.
func (s *Store) PostfachNach(ctx context.Context, id int64) (Postfach, error) {
	return scanPostfach(s.DB.QueryRowContext(ctx, `SELECT `+postfachSpalten+` FROM mailbox m WHERE m.id = ?`, id))
}

// PostfachLogin liefert ein Postfach nach Anmeldename.
func (s *Store) PostfachLogin(ctx context.Context, login string) (Postfach, error) {
	return scanPostfach(s.DB.QueryRowContext(ctx, `SELECT `+postfachSpalten+` FROM mailbox m WHERE m.login = ?`, login))
}

// Sammel liefert das Sammelpostfach.
func (s *Store) Sammel(ctx context.Context) (Postfach, error) {
	return scanPostfach(s.DB.QueryRowContext(ctx, `SELECT `+postfachSpalten+` FROM mailbox m WHERE m.kind = 'sammel'`))
}

// KontingentSumme liefert die Summe aller Kontingente ohne das Postfach
// ausser (0: alle).
func (s *Store) KontingentSumme(ctx context.Context, ausser int64) (int64, error) {
	var n int64
	err := s.DB.QueryRowContext(ctx, `SELECT coalesce(sum(quota_bytes), 0) FROM mailbox WHERE id != ?`, ausser).Scan(&n)
	return n, err
}

// PostfachAnlegen legt für einen Alias ein eigenes Postfach mit Prüfwert an.
func (s *Store) PostfachAnlegen(ctx context.Context, aliasID int64, pruefwert string, kontingent, grenze int64) (Postfach, error) {
	a, err := s.AliasNach(ctx, aliasID)
	if err != nil {
		return Postfach{}, err
	}
	if a.PostfachID != 0 {
		return Postfach{}, fachFehler{"Dieser Alias hat schon ein eigenes Postfach."}
	}
	if a.Gesperrt {
		return Postfach{}, fachFehler{"Ein gesperrter Alias erhält kein Postfach; zuerst entsperren."}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Postfach{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO mailbox (kind, login, password_verifier, credential_version, quota_bytes, daily_send_limit, created_at)
		VALUES ('alias', ?, ?, 1, ?, ?, ?)`, a.Adresse(), pruefwert, kontingent, grenze, s.jetzt())
	if err != nil {
		return Postfach{}, err
	}
	id, _ := res.LastInsertId()
	if _, err := tx.ExecContext(ctx, `UPDATE alias SET mailbox_id = ? WHERE id = ?`, id, aliasID); err != nil {
		return Postfach{}, err
	}
	if err := tx.Commit(); err != nil {
		return Postfach{}, err
	}
	return s.PostfachNach(ctx, id)
}

// PostfachEntfernen entfernt ein Alias-Postfach; Mails an den Alias gehen
// danach wieder ins Sammelpostfach.
func (s *Store) PostfachEntfernen(ctx context.Context, id int64) error {
	p, err := s.PostfachNach(ctx, id)
	if err != nil {
		return err
	}
	if p.Art == "sammel" {
		return fachFehler{"Das Sammelpostfach kann nicht entfernt werden."}
	}
	return s.aendern(ctx, `DELETE FROM mailbox WHERE id = ?`, id)
}

// ZugangSetzen ersetzt den Prüfwert atomar und erhöht die Version.
func (s *Store) ZugangSetzen(ctx context.Context, id int64, pruefwert string) error {
	return s.aendern(ctx, `UPDATE mailbox SET password_verifier = ?, credential_version = credential_version + 1 WHERE id = ?`, pruefwert, id)
}

// NeueZugaenge nennt die in den letzten 24 Stunden neu erzeugten Zugänge
// und den ältesten Zeitpunkt darunter (0 ohne Zugang).
func (s *Store) NeueZugaenge(ctx context.Context) (n int, aeltester int64, err error) {
	var a sql.NullInt64
	err = s.DB.QueryRowContext(ctx, `SELECT count(*), min(zeit) FROM zugang_neu WHERE zeit > ?`, s.jetzt()-ZugangFenster).Scan(&n, &a)
	return n, a.Int64, err
}

// ZugangVermerken vermerkt einen neu erzeugten Zugang (Testadressen-Block).
func (s *Store) ZugangVermerken(ctx context.Context) error {
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM zugang_neu WHERE zeit <= ?`, s.jetzt()-ZugangFenster); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO zugang_neu (zeit) VALUES (?)`, s.jetzt())
	return err
}

// ZugangNeuSetzen setzt den Prüfwert eines neu erzeugten Zugangs und
// vermerkt den Zeitpunkt in einem Zug; Einträge älter als 24 Stunden fallen weg.
func (s *Store) ZugangNeuSetzen(ctx context.Context, id int64, pruefwert string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE mailbox SET password_verifier = ?, credential_version = credential_version + 1 WHERE id = ?`, pruefwert, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNichtGefunden
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM zugang_neu WHERE zeit <= ?`, s.jetzt()-ZugangFenster); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO zugang_neu (zeit) VALUES (?)`, s.jetzt()); err != nil {
		return err
	}
	return tx.Commit()
}

// PostfachEinstellen setzt Kontingent und Versandgrenze.
func (s *Store) PostfachEinstellen(ctx context.Context, id, kontingent, grenze int64) error {
	return s.aendern(ctx, `UPDATE mailbox SET quota_bytes = ?, daily_send_limit = ? WHERE id = ?`, kontingent, grenze, id)
}

// StandardabsenderSetzen setzt den Standardabsender des Sammelpostfachs.
func (s *Store) StandardabsenderSetzen(ctx context.Context, aliasID int64) error {
	if aliasID != 0 {
		a, err := s.AliasNach(ctx, aliasID)
		if err != nil {
			return err
		}
		if a.Gesperrt || a.PostfachID != 0 {
			return fachFehler{"Standardabsender kann nur ein nicht gesperrter Alias ohne eigenes Postfach sein."}
		}
	}
	var v any
	if aliasID != 0 {
		v = aliasID
	}
	return s.aendern(ctx, `UPDATE mailbox SET default_sender_alias_id = ? WHERE kind = 'sammel'`, v)
}

// Einstellung liest einen Wert.
func (s *Store) Einstellung(ctx context.Context, k, std string) string {
	var v string
	if err := s.DB.QueryRowContext(ctx, `SELECT value FROM setting WHERE key = ?`, k).Scan(&v); err != nil {
		return std
	}
	return v
}

// EinstellungSetzen schreibt einen Wert.
func (s *Store) EinstellungSetzen(ctx context.Context, k, v string) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, k, v)
	return err
}
