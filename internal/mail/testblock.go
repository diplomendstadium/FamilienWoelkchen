package mail

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/testadressen"
)

// Testadressen-Blöcke (SPEC.md 15.7): 1 bis 50 Adressen mit eigenem
// Postfach in einem Schritt, Passphrasen statt Zufallspasswörtern, Ablauf
// um 00:00 Uhr Europe/Berlin nach dem Ablaufdatum. Danach gilt der Block
// sofort als gesperrt (Sicht), der Maildienst löscht im Minutentakt Postfächer,
// Zugangsdaten und Zähler; die Adressen bleiben als gesperrte Aliase, bis
// der Betreiber sie endgültig entfernt.

// Grenzen und Standardwerte eines Blocks.
const (
	TestStandardKontingent = 50_000_000 // 50 MB
	TestMaxKontingent      = 1_000_000_000
	TestStandardGrenze     = 10
	TestMaxGrenze          = 50
	TestMaxName            = 80
)

// errNurBlock: Einzelaktionen an Testadressen sind nicht vorgesehen.
var errNurBlock = fachFehler{"Testadressen werden nur als ganzer Block verwaltet; dafür die Seite des Blocks öffnen."}

// nurEinzeln lehnt Einzelaktionen an Testadressen-Postfächern ab.
func (d *Dienst) nurEinzeln(ctx context.Context, id int64) error {
	p, err := d.S.PostfachNach(ctx, id)
	if err != nil {
		return err
	}
	if p.Art == "test" {
		return errNurBlock
	}
	return nil
}

// TestblockVorgaben sind Grenzen und Standardwerte für die Eingabe.
type TestblockVorgaben struct {
	AnzahlMax       int    `json:"anzahl_max"`
	KontingentMB    int64  `json:"kontingent_mb"`
	KontingentMaxMB int64  `json:"kontingent_max_mb"`
	Grenze          int64  `json:"grenze"`
	GrenzeMax       int64  `json:"grenze_max"`
	AblaufMin       string `json:"ablauf_min"`
	AblaufMax       string `json:"ablauf_max"`
	AblaufStandard  string `json:"ablauf_standard"`
}

func (d *Dienst) testblockVorgaben() TestblockVorgaben {
	heute := d.S.Now().In(berlin)
	return TestblockVorgaben{AnzahlMax: testadressen.MaxAnzahl, KontingentMB: TestStandardKontingent / 1_000_000,
		KontingentMaxMB: TestMaxKontingent / 1_000_000, Grenze: TestStandardGrenze, GrenzeMax: TestMaxGrenze,
		AblaufMin: heute.AddDate(0, 0, 1).Format(time.DateOnly), AblaufMax: heute.AddDate(1, 0, 0).Format(time.DateOnly),
		AblaufStandard: heute.AddDate(0, 0, 14).Format(time.DateOnly)}
}

// Zustände eines Blocks.
const (
	BlockAktiv      = "aktiv"
	BlockLoeschung  = "loeschung"  // gesperrt, Postfächer werden gelöscht
	BlockAbgelaufen = "abgelaufen" // nur noch gesperrte Aliase
)

// Testblock ist ein Testadressen-Block.
type Testblock struct {
	ID         int64
	Name       string
	DomainID   int64
	Domain     string
	Ablauf     string // JJJJ-MM-TT, letzter gültiger Tag
	Sperre     int64
	Kontingent int64
	Grenze     int64
	Anzahl     int64
	Angelegt   int64
	Geloescht  int64
	Aliase     int64 // noch vorhandene Aliase
	Angenommen int64
	Versendet  int64
}

// Zustand eines Blocks zum Zeitpunkt jetzt.
func (b Testblock) Zustand(jetzt int64) string {
	switch {
	case b.Geloescht != 0:
		return BlockAbgelaufen
	case jetzt >= b.Sperre:
		return BlockLoeschung
	}
	return BlockAktiv
}

const blockSpalten = `t.id, t.name, t.domain_id, d.name, t.ablauf, t.sperre, t.quota_bytes, t.daily_send_limit, t.anzahl, t.created_at, t.deleted_at,
	(SELECT count(*) FROM alias a WHERE a.block_id = t.id),
	(SELECT coalesce(sum(a.received_count), 0) FROM alias a WHERE a.block_id = t.id),
	(SELECT coalesce(sum(a.sent_count), 0) FROM alias a WHERE a.block_id = t.id)`

func scanBlock(r interface{ Scan(...any) error }) (Testblock, error) {
	var b Testblock
	err := r.Scan(&b.ID, &b.Name, &b.DomainID, &b.Domain, &b.Ablauf, &b.Sperre, &b.Kontingent, &b.Grenze, &b.Anzahl, &b.Angelegt,
		&b.Geloescht, &b.Aliase, &b.Angenommen, &b.Versendet)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNichtGefunden
	}
	return b, err
}

// Testbloecke liefert alle Blöcke, neueste zuerst.
func (s *Store) Testbloecke(ctx context.Context) ([]Testblock, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+blockSpalten+` FROM testblock t JOIN domain d ON d.id = t.domain_id ORDER BY t.created_at DESC, t.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Testblock
	for rows.Next() {
		b, err := scanBlock(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// TestblockNach liefert einen Block nach ID.
func (s *Store) TestblockNach(ctx context.Context, id int64) (Testblock, error) {
	return scanBlock(s.DB.QueryRowContext(ctx, `SELECT `+blockSpalten+` FROM testblock t JOIN domain d ON d.id = t.domain_id WHERE t.id = ?`, id))
}

// TestblockAliase liefert die Adressen eines Blocks, alphabetisch.
func (s *Store) TestblockAliase(ctx context.Context, id int64) ([]Alias, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+aliasSpalten+` FROM alias a JOIN domain d ON d.id = a.domain_id
		WHERE a.block_id = ? ORDER BY a.localpart`, id)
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

// TestblockPostfaecher liefert die noch vorhandenen Postfächer eines Blocks.
func (s *Store) TestblockPostfaecher(ctx context.Context, id int64) ([]Postfach, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+postfachSpalten+` FROM mailbox m JOIN alias b ON b.mailbox_id = m.id
		WHERE b.block_id = ? ORDER BY m.login`, id)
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

// NeueTestadresse ist eine Adresse eines neuen Blocks mit Prüfwert.
type NeueTestadresse struct {
	Lokalteil, Pruefwert string
}

// ErrTestadresseBelegt: Eine gewürfelte Adresse ist inzwischen vergeben.
var ErrTestadresseBelegt = errors.New("Eine gewürfelte Adresse wurde gerade anderweitig vergeben; bitte erneut anlegen.")

// TestblockAnlegen legt Block, Aliase und Postfächer in einer Transaktion
// an. Die Adressen zählen zur Grenze von 1.000 Aliasen je Domain, nicht zur
// Tagesgrenze (Herkunft „test“).
func (s *Store) TestblockAnlegen(ctx context.Context, b Testblock, adressen []NeueTestadresse) (int64, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM alias WHERE domain_id = ?`, b.DomainID).Scan(&n); err != nil {
		return 0, err
	}
	if n+len(adressen) > MaxAliaseJeDomain {
		return 0, fachFehler{fmt.Sprintf("Die Domain hat %d von höchstens %d Aliasen; es passen noch %d Testadressen.",
			n, MaxAliaseJeDomain, max(0, MaxAliaseJeDomain-n))}
	}
	jetzt := s.jetzt()
	res, err := tx.ExecContext(ctx, `INSERT INTO testblock (name, domain_id, ablauf, sperre, quota_bytes, daily_send_limit, anzahl, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, b.Name, b.DomainID, b.Ablauf, b.Sperre, b.Kontingent, b.Grenze, len(adressen), jetzt)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	for _, a := range adressen {
		if Reserviert[a.Lokalteil] {
			return 0, ErrReserviert
		}
		var vorhanden int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM alias WHERE domain_id = ? AND localpart = ?`, b.DomainID, a.Lokalteil).Scan(&vorhanden); err != nil {
			return 0, err
		}
		if vorhanden > 0 {
			return 0, ErrTestadresseBelegt
		}
		r, err := tx.ExecContext(ctx, `INSERT INTO mailbox (kind, login, password_verifier, credential_version, quota_bytes, daily_send_limit, created_at)
			VALUES ('test', ?, ?, 1, ?, ?, ?)`, a.Lokalteil+"@"+b.Domain, a.Pruefwert, b.Kontingent, b.Grenze, jetzt)
		if err != nil {
			return 0, err
		}
		mid, _ := r.LastInsertId()
		if _, err := tx.ExecContext(ctx, `INSERT INTO alias (domain_id, localpart, origin, mailbox_id, block_id, created_at) VALUES (?, ?, 'test', ?, ?, ?)`,
			b.DomainID, a.Lokalteil, mid, id, jetzt); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

// TestblockAblaufSetzen ändert das Ablaufdatum eines noch aktiven Blocks.
func (s *Store) TestblockAblaufSetzen(ctx context.Context, id int64, ablauf string, sperre int64) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE testblock SET ablauf = ?, sperre = ? WHERE id = ? AND deleted_at = 0 AND sperre > ?`,
		ablauf, sperre, id, s.jetzt())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fachFehler{"Ein abgelaufener Block kann nicht verlängert werden."}
	}
	return nil
}

// TestblockSperren lässt einen Block sofort ablaufen (sofortiges Löschen).
func (s *Store) TestblockSperren(ctx context.Context, id int64) error {
	return s.aendern(ctx, `UPDATE testblock SET sperre = min(sperre, ?) WHERE id = ?`, s.jetzt(), id)
}

// TestblockZugaengeSetzen ersetzt alle Prüfwerte eines Blocks atomar.
func (s *Store) TestblockZugaengeSetzen(ctx context.Context, pruefwerte map[int64]string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for id, pw := range pruefwerte {
		res, err := tx.ExecContext(ctx, `UPDATE mailbox SET password_verifier = ?, credential_version = credential_version + 1 WHERE id = ? AND kind = 'test'`, pw, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNichtGefunden
		}
	}
	return tx.Commit()
}

// TestpostfachEntfernen löscht ein Testadressen-Postfach samt Zugangsdaten
// und Versandzählern (Fremdschlüssel) und sperrt seinen Alias; dessen
// Summen werden ebenfalls gelöscht.
func (s *Store) TestpostfachEntfernen(ctx context.Context, id int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE alias SET blocked = 1, received_count = 0, sent_count = 0, last_incoming = 0, last_outgoing = 0
		WHERE mailbox_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM mailbox WHERE id = ? AND kind = 'test'`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// TestblockAbschliessen vermerkt die vollständige Löschung der Postfächer.
func (s *Store) TestblockAbschliessen(ctx context.Context, id int64) error {
	return s.aendern(ctx, `UPDATE testblock SET deleted_at = ? WHERE id = ? AND deleted_at = 0`, s.jetzt(), id)
}

// TestblockAliaseEntfernen entfernt die gesperrten Aliase eines
// abgelaufenen Blocks und den Block selbst.
func (s *Store) TestblockAliaseEntfernen(ctx context.Context, id int64) (int64, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var geloescht int64
	if err := tx.QueryRowContext(ctx, `SELECT deleted_at FROM testblock WHERE id = ?`, id).Scan(&geloescht); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrNichtGefunden
		}
		return 0, err
	}
	if geloescht == 0 {
		return 0, fachFehler{"Erst nach dem Löschen der Postfächer lassen sich die Aliase entfernen."}
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM alias WHERE block_id = ? AND mailbox_id IS NULL`, id)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if _, err := tx.ExecContext(ctx, `DELETE FROM testblock WHERE id = ?`, id); err != nil {
		return 0, err
	}
	return n, tx.Commit()
}

// Ansichten für die Oberfläche.

// TestblockAnsicht ist ein Block als geschlossene Zeile.
type TestblockAnsicht struct {
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	DomainID        int64  `json:"domain_id"`
	Domain          string `json:"domain"`
	Ablauf          string `json:"ablauf"`
	Sperre          int64  `json:"sperre"`
	Zustand         string `json:"zustand"`
	Anzahl          int64  `json:"anzahl"`
	Aliase          int64  `json:"aliase"`
	Postfaecher     int64  `json:"postfaecher"`
	Kontingent      int64  `json:"kontingent"`
	Grenze          int64  `json:"grenze"`
	KontingentSumme int64  `json:"kontingent_summe"`
	Belegt          int64  `json:"belegt"`
	Mails           int64  `json:"mails"`
	BelegungBekannt bool   `json:"belegung_bekannt"`
	Angenommen      int64  `json:"angenommen"`
	Versendet       int64  `json:"versendet"`
	Angelegt        int64  `json:"angelegt"`
}

// TestadresseAnsicht ist eine Adresse auf der Detailseite (ohne Passwort).
type TestadresseAnsicht struct {
	Adresse         string `json:"adresse"`
	Anzeige         string `json:"anzeige"`
	PostfachID      int64  `json:"postfach_id"`
	Belegt          int64  `json:"belegt"`
	Mails           int64  `json:"mails"`
	BelegungBekannt bool   `json:"belegung_bekannt"`
	Angenommen      int64  `json:"angenommen"`
	Versendet       int64  `json:"versendet"`
	VersandHeute    int64  `json:"versand_heute"`
	// VersandHeuteIntern: heute nur an Adressen dieses Servers (SPEC.md 15.3).
	VersandHeuteIntern int64 `json:"versand_heute_intern"`
}

// TestblockSeite ist die Detailseite eines Blocks.
type TestblockSeite struct {
	Block    TestblockAnsicht     `json:"block"`
	Adressen []TestadresseAnsicht `json:"adressen"`
	// Ablaufgrenzen für die Eingabe (JJJJ-MM-TT).
	AblaufMin string `json:"ablauf_min"`
	AblaufMax string `json:"ablauf_max"`
}

// TestZugaenge ist die einmalig gezeigte Zugangsliste.
type TestZugaenge struct {
	ID       int64             `json:"id"`
	Name     string            `json:"name"`
	Domain   string            `json:"domain"`
	Ablauf   string            `json:"ablauf"`
	Host     string            `json:"host"`
	Zugaenge []TestZugangDaten `json:"zugaenge"`
	Beendet  bool              `json:"sitzungen_beendet,omitempty"`
}

// TestZugangDaten ist eine Adresse mit Passphrase.
type TestZugangDaten struct {
	Adresse  string `json:"adresse"`
	Anzeige  string `json:"anzeige"`
	Passwort string `json:"passwort"`
}

// blockAnsichten fasst Blöcke mit ihren Postfächern zusammen; ps sind die
// (gemessenen) Postfächer, nach ID.
func blockAnsicht(b Testblock, ps []PostfachAnsicht, jetzt int64) TestblockAnsicht {
	a := TestblockAnsicht{ID: b.ID, Name: b.Name, DomainID: b.DomainID, Domain: DomainAnzeige(b.Domain), Ablauf: b.Ablauf,
		Sperre: b.Sperre, Zustand: b.Zustand(jetzt), Anzahl: b.Anzahl, Aliase: b.Aliase, Kontingent: b.Kontingent, Grenze: b.Grenze,
		Angenommen: b.Angenommen, Versendet: b.Versendet, Angelegt: b.Angelegt, BelegungBekannt: true}
	for _, p := range ps {
		a.Postfaecher++
		a.KontingentSumme += p.Kontingent
		a.Belegt += p.Belegt
		a.Mails += p.Mails
		a.BelegungBekannt = a.BelegungBekannt && p.BelegungBekannt
	}
	return a
}

// testbloeckeAnsicht liefert die Blöcke (optional einer Domain) mit Summen.
func (d *Dienst) testbloeckeAnsicht(ctx context.Context, domainID int64) ([]TestblockAnsicht, error) {
	bs, err := d.S.Testbloecke(ctx)
	if err != nil {
		return nil, err
	}
	var out []TestblockAnsicht
	for _, b := range bs {
		if domainID != 0 && b.DomainID != domainID {
			continue
		}
		ps, err := d.S.TestblockPostfaecher(ctx, b.ID)
		if err != nil {
			return nil, err
		}
		as := make([]PostfachAnsicht, len(ps))
		for i, p := range ps {
			as[i] = postfachAnsicht(p)
		}
		d.belegung(ctx, as)
		out = append(out, blockAnsicht(b, as, d.S.jetzt()))
	}
	return out, nil
}

func (d *Dienst) testblockSeite(ctx context.Context, id int64) (TestblockSeite, error) {
	b, err := d.S.TestblockNach(ctx, id)
	if err != nil {
		return TestblockSeite{}, err
	}
	ps, err := d.S.TestblockPostfaecher(ctx, id)
	if err != nil {
		return TestblockSeite{}, err
	}
	as := make([]PostfachAnsicht, len(ps))
	nachID := map[int64]int{}
	for i, p := range ps {
		as[i] = postfachAnsicht(p)
		nachID[p.ID] = i
	}
	d.belegung(ctx, as)
	s := TestblockSeite{Block: blockAnsicht(b, as, d.S.jetzt())}
	heute := d.S.Now().In(berlin)
	s.AblaufMin = heute.AddDate(0, 0, 1).Format(time.DateOnly)
	s.AblaufMax = heute.AddDate(1, 0, 0).Format(time.DateOnly)
	als, err := d.S.TestblockAliase(ctx, id)
	if err != nil {
		return s, err
	}
	for _, a := range als {
		x := TestadresseAnsicht{Adresse: a.Adresse(), Anzeige: a.Lokalteil + "@" + DomainAnzeige(a.Domain), PostfachID: a.PostfachID,
			Angenommen: a.Angenommen, Versendet: a.Versendet}
		if i, ok := nachID[a.PostfachID]; ok && a.PostfachID != 0 {
			x.Belegt, x.Mails, x.BelegungBekannt = as[i].Belegt, as[i].Mails, as[i].BelegungBekannt
			x.VersandHeute, x.VersandHeuteIntern = d.S.VersandHeute(ctx, a.PostfachID)
		}
		s.Adressen = append(s.Adressen, x)
	}
	return s, nil
}

// Ablauf und Eingaben.

// ablaufLesen prüft ein Ablaufdatum (JJJJ-MM-TT) und liefert den Beginn der
// Sperre.
func (d *Dienst) ablaufLesen(s string) (string, int64, error) {
	t, err := time.ParseInLocation(time.DateOnly, strings.TrimSpace(s), berlin)
	if err != nil {
		return "", 0, eingabe("Das Ablaufdatum fehlt oder ist kein gültiges Datum.")
	}
	if err := testadressen.PruefeAblauf(t, d.S.Now(), berlin); err != nil {
		return "", 0, eingabe("Ungültiges Ablaufdatum: " + err.Error() + ".")
	}
	return t.Format(time.DateOnly), testadressen.SperrZeitpunkt(t, berlin).Unix(), nil
}

func blockName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > TestMaxName {
		return "", eingabe(fmt.Sprintf("Der Name darf höchstens %d Zeichen haben.", TestMaxName))
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", eingabe("Der Name enthält ungültige Zeichen.")
		}
	}
	return s, nil
}

// zugaengeErzeugen würfelt Passphrasen und Prüfwerte.
func neuePassphrasen(n int) ([]string, error) {
	out := make([]string, n)
	for i := range out {
		p, err := testadressen.Passphrase()
		if err != nil {
			return nil, err
		}
		out[i] = p
	}
	return out, nil
}

// TestblockAnlegen würfelt Adressen und legt den Block an.
func (d *Dienst) TestblockAnlegen(ctx context.Context, domainID int64, anzahl int, ablauf string, kontingent, grenze int64, name string) (TestZugaenge, error) {
	if anzahl < testadressen.MinAnzahl || anzahl > testadressen.MaxAnzahl {
		return TestZugaenge{}, eingabe(fmt.Sprintf("Ein Block hat %d bis %d Adressen.", testadressen.MinAnzahl, testadressen.MaxAnzahl))
	}
	if kontingent < MinKontingent || kontingent > TestMaxKontingent {
		return TestZugaenge{}, eingabe("Das Kontingent je Adresse muss zwischen 10 MB und 1.000 MB liegen.")
	}
	if grenze < 0 || grenze > TestMaxGrenze {
		return TestZugaenge{}, eingabe(fmt.Sprintf("Die Versandgrenze je Adresse muss zwischen 0 und %d liegen.", TestMaxGrenze))
	}
	name, err := blockName(name)
	if err != nil {
		return TestZugaenge{}, err
	}
	ab, sperre, err := d.ablaufLesen(ablauf)
	if err != nil {
		return TestZugaenge{}, err
	}
	if err := d.nichtD4(); err != nil {
		return TestZugaenge{}, err
	}
	x, err := d.S.DomainNach(ctx, domainID)
	if err != nil {
		return TestZugaenge{}, err
	}
	if st := d.domainAnsicht(x, d.S.Einstellung(ctx, EinstellungPort25, "") == "ja").Status; st != StatusAktiv {
		return TestZugaenge{}, fachFehler{"Testadressen gibt es nur auf einer aktiven Domain; " + DomainAnzeige(x.Name) + " ist noch nicht aktiv."}
	}
	verfuegbar, err := d.zusagbar(ctx, 0)
	if err != nil {
		return TestZugaenge{}, err
	}
	if int64(anzahl)*kontingent > verfuegbar {
		passt := verfuegbar / kontingent
		text := fmt.Sprintf("Das passt nicht in den Plattenplan: %d Adressen mit je %d MB brauchen %d MB, neben den bestehenden Zusagen und %s Reserve sind noch %d MB frei. ",
			anzahl, kontingent/1_000_000, int64(anzahl)*kontingent/1_000_000, bedarf.GiBText(uint64(PlattenReserve)), verfuegbar/1_000_000)
		if passt > 0 {
			text += fmt.Sprintf("Mit diesem Kontingent passen höchstens %d Adressen.", passt)
		} else {
			text += "Mit diesem Kontingent passt keine Adresse; ein kleineres Kontingent wählen."
		}
		return TestZugaenge{}, lokalrpc.NeuerFehler("MAIL_PLATTE", text)
	}
	vorhanden := map[string]bool{}
	as, err := d.S.Aliase(ctx, domainID)
	if err != nil {
		return TestZugaenge{}, err
	}
	for _, a := range as {
		vorhanden[a.Lokalteil] = true
	}
	zs, err := testadressen.Erzeuge(x.Name, anzahl, func(l string) bool {
		if vorhanden[l] || Reserviert[l] {
			return true
		}
		_, err := NormLokalteil(l)
		return err != nil
	})
	if err != nil {
		return TestZugaenge{}, fachFehler{"Keine freien Adressen gefunden: " + err.Error()}
	}
	neu := make([]NeueTestadresse, len(zs))
	for i, z := range zs {
		l, _, _ := strings.Cut(z.Adresse, "@")
		neu[i] = NeueTestadresse{Lokalteil: l, Pruefwert: Pruefwert(z.Passwort)}
	}
	id, err := d.S.TestblockAnlegen(ctx, Testblock{Name: name, DomainID: domainID, Domain: x.Name, Ablauf: ab, Sperre: sperre,
		Kontingent: kontingent, Grenze: grenze}, neu)
	if err != nil {
		return TestZugaenge{}, err
	}
	d.ereignis("MAIL_TESTBLOCK_ANGELEGT")
	out := TestZugaenge{ID: id, Name: name, Domain: DomainAnzeige(x.Name), Ablauf: ab, Host: Hostname(d.K.Domain)}
	for _, z := range zs {
		l, _, _ := strings.Cut(z.Adresse, "@")
		out.Zugaenge = append(out.Zugaenge, TestZugangDaten{Adresse: z.Adresse, Anzeige: l + "@" + DomainAnzeige(x.Name), Passwort: z.Passwort})
	}
	return out, nil
}

// TestblockZugaengeNeu ersetzt alle Passphrasen eines aktiven Blocks
// atomar und beendet bestehende Sitzungen.
func (d *Dienst) TestblockZugaengeNeu(ctx context.Context, id int64) (TestZugaenge, error) {
	b, err := d.S.TestblockNach(ctx, id)
	if err != nil {
		return TestZugaenge{}, err
	}
	if b.Zustand(d.S.jetzt()) != BlockAktiv {
		return TestZugaenge{}, fachFehler{"Der Block ist abgelaufen; seine Zugangsdaten lassen sich nicht mehr erneuern."}
	}
	ps, err := d.S.TestblockPostfaecher(ctx, id)
	if err != nil {
		return TestZugaenge{}, err
	}
	pws, err := neuePassphrasen(len(ps))
	if err != nil {
		return TestZugaenge{}, err
	}
	// Befund F-05: Das Erneuern eines Blocks zählt als ein neuer Zugang und
	// wird vorher gemeldet; vermerkt wird es vor dem Setzen.
	if err := d.zugangFreigeben(ctx); err != nil {
		return TestZugaenge{}, err
	}
	if err := d.S.ZugangVermerken(ctx); err != nil {
		return TestZugaenge{}, err
	}
	pruef := map[int64]string{}
	out := TestZugaenge{ID: id, Name: b.Name, Domain: DomainAnzeige(b.Domain), Ablauf: b.Ablauf, Host: Hostname(d.K.Domain)}
	for i, p := range ps {
		pruef[p.ID] = Pruefwert(pws[i])
		anz := p.Login
		if l, dom, err := TeileAdresse(p.Login); err == nil {
			anz = l + "@" + DomainAnzeige(dom)
		}
		out.Zugaenge = append(out.Zugaenge, TestZugangDaten{Adresse: p.Login, Anzeige: anz, Passwort: pws[i]})
	}
	if err := d.S.TestblockZugaengeSetzen(ctx, pruef); err != nil {
		return TestZugaenge{}, err
	}
	// Dateien vor dem Beenden der Sitzungen schreiben (wie postfach.zugang).
	if err := d.Aktualisieren(ctx); err != nil {
		return TestZugaenge{}, err
	}
	out.Beendet = d.sitzungenBeenden(ctx, ps)
	return out, nil
}

// sitzungenBeenden beendet die Sitzungen aller Postfächer.
func (d *Dienst) sitzungenBeenden(ctx context.Context, ps []Postfach) bool {
	if d.Broker == nil {
		return false
	}
	alle := true
	for _, p := range ps {
		if err := d.Broker(ctx, "mail.sitzungen.beenden", map[string]string{"login": p.Login}, nil); err != nil {
			d.Logf("Sitzungen von Postfach %d nicht beendet: %v", p.ID, err)
			alle = false
		}
	}
	return alle
}

// blockLoeschen beendet Sitzungen und löscht Postfächer, Zugangsdaten und
// Zähler eines gesperrten Blocks. Scheitert das Löschen eines Postfachs,
// bleibt es für den nächsten Lauf. Läufe für denselben Bestand sind
// nacheinander, damit Ereignisse nicht doppelt entstehen.
func (d *Dienst) blockLoeschen(ctx context.Context, id int64) error {
	d.loeschen.Lock()
	defer d.loeschen.Unlock()
	b, err := d.S.TestblockNach(ctx, id)
	if err != nil || b.Zustand(d.S.jetzt()) != BlockLoeschung {
		return err
	}
	// Sofort gelöscht, wenn die Sperre vor dem Ende des Ablaufdatums liegt.
	code := "MAIL_TESTBLOCK_ABGELAUFEN"
	if t, err := time.ParseInLocation(time.DateOnly, b.Ablauf, berlin); err == nil && b.Sperre < testadressen.SperrZeitpunkt(t, berlin).Unix() {
		code = "MAIL_TESTBLOCK_GELOESCHT"
	}
	// Erst Anmeldung und Zustellung beenden (Sicht und Dovecot-Dateien).
	if err := d.Aktualisieren(ctx); err != nil {
		return err
	}
	ps, err := d.S.TestblockPostfaecher(ctx, b.ID)
	if err != nil {
		return err
	}
	d.sitzungenBeenden(ctx, ps)
	var fehler int
	for _, p := range ps {
		if d.Broker != nil {
			if err := d.Broker(ctx, "mail.postfach.loeschen", idArg{ID: p.ID}, nil); err != nil {
				d.Logf("Testpostfach %d nicht gelöscht: %v", p.ID, err)
				fehler++
				continue
			}
		}
		if err := d.S.TestpostfachEntfernen(ctx, p.ID); err != nil {
			return err
		}
	}
	if err := d.Aktualisieren(ctx); err != nil {
		d.Logf("Mailbestand nach Löschung nicht übernommen: %v", err)
	}
	if fehler > 0 {
		return fmt.Errorf("%d Postfächer nicht gelöscht; nächster Versuch im Minutentakt", fehler)
	}
	if err := d.S.TestblockAbschliessen(ctx, b.ID); err != nil && !errors.Is(err, ErrNichtGefunden) {
		return err
	}
	d.ereignis(code)
	return nil
}

// LoeschenHintergrund löscht einen gesperrten Block nebenläufig; die
// Antwort an die Oberfläche wartet nicht auf bis zu 50 Postfächer.
func (d *Dienst) loeschenHintergrund(id int64) {
	d.hintergrund.Add(1)
	go func() {
		defer d.hintergrund.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		if err := d.blockLoeschen(ctx, id); err != nil {
			d.Logf("Testadressen-Block %d: %v", id, err)
		}
	}()
}

// HintergrundWarten wartet auf laufende Löschungen (Tests, Beenden).
func (d *Dienst) HintergrundWarten() { d.hintergrund.Wait() }

// TestbloeckePruefen löscht abgelaufene Blöcke (Minutentakt).
func (d *Dienst) TestbloeckePruefen(ctx context.Context) {
	bs, err := d.S.Testbloecke(ctx)
	if err != nil {
		d.Logf("Testadressen-Blöcke: %v", err)
		return
	}
	jetzt := d.S.jetzt()
	for _, b := range bs {
		if b.Zustand(jetzt) == BlockLoeschung {
			if err := d.blockLoeschen(ctx, b.ID); err != nil {
				d.Logf("Testadressen-Block %d: %v", b.ID, err)
			}
		}
	}
}

// testblockOps sind die Operationen der Testadressen-Blöcke.
func (d *Dienst) testblockOps(op, aendernd func(func(context.Context, json.RawMessage) (any, error)) lokalrpc.Op) map[string]lokalrpc.Op {
	return map[string]lokalrpc.Op{
		"testblock": op(func(ctx context.Context, raw json.RawMessage) (any, error) {
			id, err := liesID(raw)
			if err != nil {
				return nil, err
			}
			return d.testblockSeite(ctx, id)
		}),
		"testblock.anlegen": aendernd(func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				DomainID   int64  `json:"domain_id"`
				Anzahl     int    `json:"anzahl"`
				Ablauf     string `json:"ablauf"`
				Kontingent int64  `json:"kontingent"`
				Grenze     int64  `json:"grenze"`
				Name       string `json:"name,omitempty"`
			}
			if err := strictjson.Decode(raw, 1024, &a); err != nil {
				return nil, err
			}
			return d.TestblockAnlegen(ctx, a.DomainID, a.Anzahl, a.Ablauf, a.Kontingent, a.Grenze, a.Name)
		}),
		"testblock.ablauf": aendernd(func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				ID     int64  `json:"id"`
				Ablauf string `json:"ablauf"`
			}
			if err := strictjson.Decode(raw, 256, &a); err != nil {
				return nil, err
			}
			ab, sperre, err := d.ablaufLesen(a.Ablauf)
			if err != nil {
				return nil, err
			}
			if _, err := d.S.TestblockNach(ctx, a.ID); err != nil {
				return nil, err
			}
			return nil, d.S.TestblockAblaufSetzen(ctx, a.ID, ab, sperre)
		}),
		"testblock.zugang": op(func(ctx context.Context, raw json.RawMessage) (any, error) {
			id, err := liesID(raw)
			if err != nil {
				return nil, err
			}
			return d.TestblockZugaengeNeu(ctx, id)
		}),
		"testblock.loeschen": op(func(ctx context.Context, raw json.RawMessage) (any, error) {
			id, err := liesID(raw)
			if err != nil {
				return nil, err
			}
			b, err := d.S.TestblockNach(ctx, id)
			if err != nil {
				return nil, err
			}
			if b.Zustand(d.S.jetzt()) == BlockAbgelaufen {
				return nil, fachFehler{"Die Postfächer dieses Blocks sind bereits gelöscht."}
			}
			if err := d.S.TestblockSperren(ctx, id); err != nil {
				return nil, err
			}
			// Anmeldung und Zustellung sofort sperren, löschen im Hintergrund.
			if err := d.Aktualisieren(ctx); err != nil {
				return nil, err
			}
			d.loeschenHintergrund(id)
			return nil, nil
		}),
		"testblock.aliase_entfernen": aendernd(func(ctx context.Context, raw json.RawMessage) (any, error) {
			id, err := liesID(raw)
			if err != nil {
				return nil, err
			}
			n, err := d.S.TestblockAliaseEntfernen(ctx, id)
			return map[string]int64{"entfernt": n}, err
		}),
	}
}
