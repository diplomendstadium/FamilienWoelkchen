package xmpp

// Prosodys SQLite-Datenbank (mod_storage_sql). Nur „familienwoelkchen
// xmpp-daten“ öffnet sie, und zwar als Konto prosody: Prosody führt sie im
// WAL-Modus, und Hilfsdateien eines anderen Kontos würden Prosody aussperren.
// Gelesen werden nur Zahlen (Anlage, letzte Aktivität, Uploadgrößen,
// Tageszähler); Nachrichteninhalte nie.

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite" // SQLite ohne cgo (BSD-3-Clause)
)

// ProsodyDBPfad ist im Test ersetzbar.
var ProsodyDBPfad = ProsodyDB

// OeffneProsodyDB öffnet die Datenbank ohne Änderung des Journalmodus.
func OeffneProsodyDB(pfad string) (*sql.DB, error) {
	if _, err := os.Stat(pfad); err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(10000)")
	db, err := sql.Open("sqlite", "file:"+pfad+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// KontoDaten sind die Zahlen eines Kontos aus Prosody.
type KontoDaten struct {
	Name     string `json:"name"`
	Erstellt int64  `json:"erstellt"`
	// Aktiv ist die letzte An- oder Abmeldung (0: nie).
	Aktiv int64 `json:"aktiv"`
	// Uploads: Belegung der noch vorhandenen Uploads in Bytes.
	Uploads int64 `json:"uploads"`
}

// TagDaten sind die Tageszähler.
type TagDaten struct {
	Einzel  int64 `json:"einzel"`
	Gruppe  int64 `json:"gruppe"`
	Aktiv   int64 `json:"aktiv"`
	Uploads int64 `json:"uploads"`
}

// Uebersicht ist die Antwort von „xmpp-daten uebersicht“.
type Uebersicht struct {
	Konten []KontoDaten         `json:"konten"`
	Tage   map[string]*TagDaten `json:"tage"`
	// UploadBelegung: alle Uploads zusammen in Bytes.
	UploadBelegung int64 `json:"upload_belegung"`
}

var groesseRe = regexp.MustCompile(`\ssize=['"]([0-9]{1,12})['"]`)

func zahl(s string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return n
}

// LeseUebersicht liest Konten, Uploads und Tageszähler.
func LeseUebersicht(ctx context.Context, db *sql.DB, domain string, loc *time.Location) (Uebersicht, error) {
	u := Uebersicht{Konten: []KontoDaten{}, Tage: map[string]*TagDaten{}}
	host, uh := Host(domain), UploadHost(domain)
	konten := map[string]*KontoDaten{}
	rows, err := db.QueryContext(ctx, `SELECT "user", "key", "value" FROM "prosody" WHERE "host" = ? AND "store" IN ('accounts', 'account_activity')`, host)
	if err != nil {
		return u, err
	}
	for rows.Next() {
		var name, key, value string
		if err := rows.Scan(&name, &key, &value); err != nil {
			rows.Close()
			return u, err
		}
		k := konten[name]
		if k == nil {
			k = &KontoDaten{Name: name}
			konten[name] = k
		}
		switch key {
		case "created":
			k.Erstellt = zahl(value)
		case "timestamp":
			k.Aktiv = zahl(value)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return u, err
	}
	// Konten ohne Zugangsdaten (nur Aktivität) gibt es nicht mehr.
	echt := map[string]bool{}
	rows, err = db.QueryContext(ctx, `SELECT DISTINCT "user" FROM "prosody" WHERE "host" = ? AND "store" = 'accounts'`, host)
	if err != nil {
		return u, err
	}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return u, err
		}
		echt[name] = true
	}
	rows.Close()
	tag := func(t int64) *TagDaten {
		d := time.Unix(t, 0).In(loc).Format("2006-01-02")
		if u.Tage[d] == nil {
			u.Tage[d] = &TagDaten{}
		}
		return u.Tage[d]
	}
	rows, err = db.QueryContext(ctx, `SELECT "with", "when", "value" FROM "prosodyarchive" WHERE "host" = ? AND "store" = 'uploads'`, uh)
	if err != nil {
		return u, err
	}
	for rows.Next() {
		var with, value string
		var when int64
		if err := rows.Scan(&with, &when, &value); err != nil {
			rows.Close()
			return u, err
		}
		var groesse int64
		if m := groesseRe.FindStringSubmatch(value); m != nil {
			groesse = zahl(m[1])
		}
		u.UploadBelegung += groesse
		tag(when).Uploads++
		if name, ok := strings.CutSuffix(with, "@"+host); ok && konten[name] != nil {
			konten[name].Uploads += groesse
		}
	}
	rows.Close()
	rows, err = db.QueryContext(ctx, `SELECT "user", "key", "value" FROM "prosody" WHERE "host" = ? AND "store" = ?`, host, ZaehlerStore)
	if err != nil {
		return u, err
	}
	for rows.Next() {
		var d, key, value string
		if err := rows.Scan(&d, &key, &value); err != nil {
			rows.Close()
			return u, err
		}
		if _, err := time.Parse("2006-01-02", d); err != nil {
			continue
		}
		if u.Tage[d] == nil {
			u.Tage[d] = &TagDaten{}
		}
		switch key {
		case "einzel":
			u.Tage[d].Einzel = zahl(value)
		case "gruppe":
			u.Tage[d].Gruppe = zahl(value)
		case "aktiv":
			u.Tage[d].Aktiv = zahl(value)
		}
	}
	rows.Close()
	for name, k := range konten {
		if echt[name] {
			u.Konten = append(u.Konten, *k)
		}
	}
	return u, nil
}

// Aufraeumen löscht nicht abgeholte Nachrichten, die älter als OfflineTage
// sind, und Tageszähler nach der Statistiklänge (mit Puffer).
func Aufraeumen(ctx context.Context, db *sql.DB, domain string, jetzt time.Time) (offline int64, err error) {
	r, err := db.ExecContext(ctx, `DELETE FROM "prosodyarchive" WHERE "host" = ? AND "store" = 'offline' AND "when" < ?`,
		Host(domain), jetzt.Add(-OfflineTage*24*time.Hour).Unix())
	if err != nil {
		return 0, err
	}
	offline, _ = r.RowsAffected()
	grenze := jetzt.AddDate(0, 0, -(StatistikTage + 10)).Format("2006-01-02")
	_, err = db.ExecContext(ctx, `DELETE FROM "prosody" WHERE "host" = ? AND "store" = ? AND "user" < ?`, Host(domain), ZaehlerStore, grenze)
	return offline, err
}

// datenKodiert ist Prosodys Pfadkodierung (util.datamanager): alles außer
// Buchstaben und Ziffern als %xx.
func datenKodiert(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02x", c)
		}
	}
	return b.String()
}

// UploadDatei ist der Pfad eines Uploads (mod_http_file_share).
func UploadDatei(datenDir, domain, slot string) string {
	return filepath.Join(datenDir, datenKodiert(UploadHost(domain)), "http_file_share", datenKodiert(slot)+".bin")
}

// UploadsLoeschen löscht alle Uploads eines Kontos (Datei und Eintrag).
func UploadsLoeschen(ctx context.Context, db *sql.DB, datenDir, domain, name string) (int, error) {
	if err := NameFormPruefen(name); err != nil {
		return 0, err
	}
	jid := name + "@" + Host(domain)
	rows, err := db.QueryContext(ctx, `SELECT "key" FROM "prosodyarchive" WHERE "host" = ? AND "store" = 'uploads' AND "with" = ?`, UploadHost(domain), jid)
	if err != nil {
		return 0, err
	}
	var slots []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			rows.Close()
			return 0, err
		}
		slots = append(slots, s)
	}
	rows.Close()
	for _, s := range slots {
		if err := os.Remove(UploadDatei(datenDir, domain, s)); err != nil && !os.IsNotExist(err) {
			return 0, err
		}
	}
	_, err = db.ExecContext(ctx, `DELETE FROM "prosodyarchive" WHERE "host" = ? AND "store" = 'uploads' AND "with" = ?`, UploadHost(domain), jid)
	return len(slots), err
}

// KontakteSetzen trägt alle Konten eines Blocks gegenseitig mit beidseitiger
// Freigabe in die Kontaktlisten ein (Gruppe = Blockname). Nur für neue,
// noch nie angemeldete Konten: Prosody lädt die Kontaktliste erst bei der
// Anmeldung.
func KontakteSetzen(ctx context.Context, db *sql.DB, domain, gruppe string, namen []string) error {
	host := Host(domain)
	for _, n := range namen {
		if err := NameFormPruefen(n); err != nil {
			return err
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, a := range namen {
		for _, b := range namen {
			if a == b {
				continue
			}
			v, _ := json.Marshal(map[string]any{"subscription": "both", "name": b, "groups": map[string]bool{gruppe: true}})
			if _, err := tx.ExecContext(ctx, `DELETE FROM "prosody" WHERE "host" = ? AND "user" = ? AND "store" = 'roster' AND "key" = ?`, host, a, b+"@"+host); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO "prosody" ("host", "user", "store", "key", "type", "value") VALUES (?, ?, 'roster', ?, 'json', ?)`,
				host, a, b+"@"+host, string(v)); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}
