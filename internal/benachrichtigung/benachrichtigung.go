// Package benachrichtigung benachrichtigt den Betreiber per Mail über
// Ereignisse (SPEC.md 16.4): höchstens eine Mail je Ereignis und Berliner
// Kalendertag, mehrere Ereignisse in einer Mail, Inhalt nur Code, deutsche
// Erklärung, Zeitpunkt, Schwere, Abhilfe und Hinweis auf das Adminpanel –
// keine Nutzerdaten, Client-Adressen, Mailinhalte oder Geheimnisse.
//
// Hinweisarten ohne Sicherheitsbezug sind abschaltbar, Sicherheitsereignisse
// nicht. Ist kein Mailweg verfügbar, bleibt der Zustand im Adminpanel
// sichtbar; es gibt keinen Ausweichkanal über fremde Dienste.
package benachrichtigung

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/luecke"
	"sort"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
)

// ArtInfo beschreibt eine Hinweisart.
type ArtInfo struct {
	Name        string
	Abschaltbar bool
}

// Arten sind die Hinweisarten. Die Liste wächst mit den Komponenten.
var Arten = map[string]ArtInfo{
	"sicherheit": {"Sicherheitsereignisse (Notfallzurücksetzung, Live-Diagnose, Sicherheitslücken, Integritätsprüfung, unerwartete Neustarts)", false},
	"platte":     {"Festplattenschutz ab Stufe D1", true},
	"dienste":    {"Ausgefallene Dienste", true},
	"zertifikat": {"Zertifikatsablauf und Fehler bei der Ausstellung", true},
	"update":     {"Fehlgeschlagene oder zurückgestellte Updates", false},
	"freigabe":   {"Gefundene FamilienWölkchen-Freigabe mit Installationstermin", true},
	"sicherung":  {"Erinnerung an das Vollbackup und Fehler beim Löschen lokaler Archive", true},
	"grenzen":    {"Erreichte Pad-, Alias- oder Versandgrenze", true},
	"reputation": {"Eintrag der Server-IP auf einer Sperrliste für Mail", true},
	"verkehr":    {"Ausgehender Verkehr des Servers über der Warnschwelle (auch hochgerechnet)", true},
}

// ArtReihenfolge ist die Anzeigereihenfolge.
var ArtReihenfolge = []string{"sicherheit", "update", "freigabe", "sicherung", "platte", "dienste", "zertifikat", "reputation", "grenzen", "verkehr"}

var berlin = mustLoc("Europe/Berlin")

func mustLoc(n string) *time.Location {
	l, err := time.LoadLocation(n)
	if err != nil {
		return time.UTC
	}
	return l
}

// Tag ist der Berliner Kalendertag eines Zeitpunkts.
func Tag(t time.Time) string { return t.In(berlin).Format("2006-01-02") }

// Nachricht ist eine zusammengefasste Benachrichtigung.
type Nachricht struct {
	Betreff string
	Text    string
	// Ereignisse sind die enthaltenen Schlüssel.
	Ereignisse []Schluessel
}

// Schluessel identifiziert ein Ereignis.
type Schluessel struct{ Code, Komponente, Param string }

// Zustellweg stellt eine Nachricht zu.
type Zustellweg interface {
	// Zustellen liefert ErrKeinMailweg, solange es keinen Mailweg gibt.
	Zustellen(ctx context.Context, n Nachricht) error
	// Beschreibung erklärt den Weg für das Adminpanel.
	Beschreibung() string
}

// ErrKeinMailweg meldet, dass es noch keinen lokalen Mailweg gibt.
var ErrKeinMailweg = errors.New("kein Mailweg vorhanden")

// KeinMailweg ist der Zustellweg, bis der Mailserver (S8) das Sammelpostfach
// bereitstellt.
type KeinMailweg struct{}

func (KeinMailweg) Zustellen(context.Context, Nachricht) error { return ErrKeinMailweg }
func (KeinMailweg) Beschreibung() string {
	return "Es gibt noch kein Sammelpostfach: Der Mailserver ist in dieser Entwicklungsstufe nicht enthalten. Benachrichtigungen erscheinen bis dahin nur hier im Adminpanel."
}

// Einstellungen.
const settingPrefix = "benachrichtigung.art."

// Aktiv meldet, ob eine Art eingeschaltet ist (Standard: an).
func Aktiv(ctx context.Context, db *sql.DB, art string) bool {
	info, ok := Arten[art]
	if !ok {
		return false
	}
	if !info.Abschaltbar {
		return true
	}
	var v string
	err := db.QueryRowContext(ctx, `SELECT value FROM setting WHERE key = ?`, settingPrefix+art).Scan(&v)
	return err != nil || v != "aus"
}

// Einstellen schaltet eine abschaltbare Art.
func Einstellen(ctx context.Context, db *sql.DB, art string, an bool, now time.Time) error {
	info, ok := Arten[art]
	if !ok {
		return errors.New("unbekannte Hinweisart")
	}
	if !info.Abschaltbar {
		return errors.New("Sicherheitsereignisse sind nicht abschaltbar")
	}
	v := "aus"
	if an {
		v = "an"
	}
	_, err := db.ExecContext(ctx, `INSERT INTO setting (key, value, updated_at) VALUES (?, ?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, settingPrefix+art, v, now.Unix())
	return err
}

// artVon liefert die Hinweisart eines Ereignisses ("" ohne Benachrichtigung).
func artVon(code string) string {
	d, ok := ereignis.Katalog[code]
	if !ok {
		return ""
	}
	if d.Sicherheit {
		return "sicherheit"
	}
	return d.Art
}

// Faellig ermittelt die heute fälligen Ereignisse: aufgetreten seit dem
// letzten Versand und am Berliner Kalendertag noch nicht versandt.
func Faellig(ctx context.Context, db *sql.DB, ev *ereignis.Store, now time.Time) ([]ereignis.Row, error) {
	rows, err := ev.Seit(ctx, now.Add(-48*time.Hour).Unix())
	if err != nil {
		return nil, err
	}
	heute := Tag(now)
	var out []ereignis.Row
	for _, r := range rows {
		art := artVon(r.Code)
		if art == "" || !Aktiv(ctx, db, art) {
			continue
		}
		var sent sql.NullInt64
		err := db.QueryRowContext(ctx, `SELECT last_sent_at FROM notification WHERE event_code = ? AND component = ? AND param = ?`,
			r.Code, r.Komponente, r.Param).Scan(&sent)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if sent.Valid && (r.Letztes <= sent.Int64 || Tag(time.Unix(sent.Int64, 0)) == heute) {
			continue
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Letztes < out[j].Letztes })
	return out, nil
}

// Verfassen baut die Nachricht. Sie enthält nur Katalogtexte, Zeitpunkte und
// Allowlistwerte, dazu je Code optional Zusatzzeilen (beim Lückenabgleich die
// Funde aus signierter SBOM und geprüften Kennungen, SPEC.md 18.5).
func Verfassen(domain string, rows []ereignis.Row, zusatz map[string][]string) Nachricht {
	var b strings.Builder
	n := Nachricht{}
	fmt.Fprintf(&b, "Hallo,\n\nauf deinem FamilienWölkchen-Server %s ist Folgendes passiert:\n\n", domain)
	for i, r := range rows {
		code, comp, param := ereignis.NormalizeParam(r.Code, r.Komponente, r.Param)
		d := ereignis.Katalog[code]
		n.Ereignisse = append(n.Ereignisse, Schluessel{r.Code, r.Komponente, r.Param})
		titel := d.Titel
		if p := d.Params[param]; p != "" {
			titel += " (" + p + ")"
		}
		// Ein Ereignis, das bis zum Versand endete, verlangt nichts mehr.
		tun := "Was tun? " + d.Abhilfe
		if r.Behoben != 0 {
			titel += " – inzwischen behoben"
			tun = "Behoben: " + time.Unix(r.Behoben, 0).In(berlin).Format("02.01.2006, 15:04") + " Uhr. Es ist nichts zu tun."
		}
		fmt.Fprintf(&b, "%d. %s\n   Code: %s, Bereich: %s, Schwere: %s\n   Zuletzt: %s Uhr (%d-mal seit %s Uhr)\n   %s\n   %s\n\n",
			i+1, titel, code, ereignis.Komponenten[comp], schwere(d.Schwere),
			time.Unix(r.Letztes, 0).In(berlin).Format("02.01.2006, 15:04"), r.Anzahl,
			time.Unix(r.Erstes, 0).In(berlin).Format("02.01.2006, 15:04"), d.Erklaerung, tun)
		if z := zusatz[code]; len(z) > 0 {
			b.WriteString("   Gefunden:\n")
			for _, zeile := range z {
				fmt.Fprintf(&b, "   %s\n", zeile)
			}
			b.WriteString("\n")
		}
	}
	fmt.Fprintf(&b, "Einzelheiten stehen im Adminbereich: https://admin.%s/\n\nDiese Nachricht hat dein Server selbst erzeugt. Sie enthält keine Nutzerdaten. Hinweisarten ohne Sicherheitsbezug kannst du im Adminbereich abschalten.\n", domain)
	n.Text = b.String()
	if len(rows) == 1 {
		n.Betreff = "FamilienWölkchen " + domain + ": " + ereignis.Katalog[n.Ereignisse[0].Code].Titel
	} else {
		n.Betreff = fmt.Sprintf("FamilienWölkchen %s: %d Ereignisse", domain, len(rows))
	}
	return n
}

func schwere(s ereignis.Schwere) string {
	switch s {
	case ereignis.Hinweis:
		return "Hinweis"
	case ereignis.Warnung:
		return "Warnung"
	}
	return "Problem"
}

// Ergebnis eines Prüflaufs.
type Ergebnis struct {
	Faellig    int
	Zugestellt bool
	Fehler     string // sichere Fehlerklasse
}

// Pruefen verschickt fällige Benachrichtigungen. Ohne Mailweg wird der
// Versuch vermerkt; der Versand folgt, sobald ein Weg besteht.
func Pruefen(ctx context.Context, db *sql.DB, ev *ereignis.Store, weg Zustellweg, domain string, now time.Time) (Ergebnis, error) {
	rows, err := Faellig(ctx, db, ev, now)
	if err != nil || len(rows) == 0 {
		return Ergebnis{}, err
	}
	zusatz := map[string][]string{}
	for _, r := range rows {
		if r.Code == "LUECKE_GEFUNDEN" {
			zusatz[r.Code] = luecke.Mailzeilen(ctx, db)
		}
	}
	n := Verfassen(domain, rows, zusatz)
	e := Ergebnis{Faellig: len(rows)}
	zerr := weg.Zustellen(ctx, n)
	state := "zugestellt"
	switch {
	case zerr == nil:
		e.Zugestellt = true
	case errors.Is(zerr, ErrKeinMailweg):
		state, e.Fehler = "kein_mailweg", "kein_mailweg"
	default:
		state, e.Fehler = "fehler", "zustellung_fehlgeschlagen"
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return e, err
	}
	defer tx.Rollback()
	for _, k := range n.Ereignisse {
		var sent any
		if e.Zugestellt {
			sent = now.Unix()
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO notification (event_code, component, param, last_sent_at, last_attempt_at, recipient_state)
			VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (event_code, component, param) DO UPDATE SET
			last_sent_at = COALESCE(excluded.last_sent_at, last_sent_at), last_attempt_at = excluded.last_attempt_at,
			recipient_state = excluded.recipient_state`, k.Code, k.Komponente, k.Param, sent, now.Unix(), state); err != nil {
			return e, err
		}
	}
	// Einträge ohne Ereignis der letzten 90 Tage entfernen (SPEC.md 8.1).
	if _, err := tx.ExecContext(ctx, `DELETE FROM notification WHERE COALESCE(last_sent_at, last_attempt_at, 0) < ?`, now.Add(-90*24*time.Hour).Unix()); err != nil {
		return e, err
	}
	return e, tx.Commit()
}

// Offen liefert die Zahl der Ereignisse, deren Benachrichtigung nicht
// zugestellt werden konnte (für die dauerhafte Anzeige im Panel).
func Offen(ctx context.Context, db *sql.DB) (int, error) {
	var n int
	err := db.QueryRowContext(ctx, `SELECT count(*) FROM notification WHERE recipient_state != 'zugestellt'`).Scan(&n)
	return n, err
}
