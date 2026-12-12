package lernen

// Bestenlisten, zusammengefasste Statistik und Pflege (SPEC.md 10.5).

import (
	"context"
	"database/sql"
	"sort"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// Eintrag ist eine Zeile der Bestenliste einer App. Ein Konto erscheint dort
// erst nach seinem ersten Übungstag in dieser App; deaktivierte Konten
// erscheinen nie.
type Eintrag struct {
	Name     string `json:"name"`
	Eigenes  bool   `json:"eigenes"`
	Aufgaben int    `json:"aufgaben"`
	Tage     int    `json:"tage"`
	Serie    int    `json:"serie"`
	// 1x1-Trainer
	Abzeichen string `json:"abzeichen,omitempty"`
	Sterne    int    `json:"sterne,omitempty"`
	// Erdkundig
	Krone      string   `json:"krone,omitempty"`
	Abzeichens []string `json:"abzeichenListe,omitempty"`
}

// Bestenliste liefert alle Einträge einer App; eigenes markiert das Konto
// des Fragenden. Sortieren und Platzieren übernimmt die Seite (rankEntries).
func (s *Store) Bestenliste(ctx context.Context, app string, eigenes int64) ([]Eintrag, error) {
	heute := Tag(s.now())
	tage := map[int64]map[string]bool{}
	rows, err := s.db.QueryContext(ctx, `SELECT tag.konto, tag.tag FROM tag JOIN konto ON konto.id = tag.konto
		WHERE tag.app = ? AND tag.anzahl >= ? AND konto.deaktiviert IS NULL`, app, UebungstagMin)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var k int64
		var t string
		if err := rows.Scan(&k, &t); err != nil {
			rows.Close()
			return nil, err
		}
		if tage[k] == nil {
			tage[k] = map[string]bool{}
		}
		tage[k][t] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var q string
	if app == AppErdkundig {
		q = `SELECT konto.id, konto.name, coalesce(erd_stand.gesamt, 0),
			CASE WHEN krone_gold IS NOT NULL THEN 'gold' WHEN krone_silber IS NOT NULL THEN 'silver' WHEN krone_sw IS NOT NULL THEN 'bw' ELSE '' END, 0
			FROM konto LEFT JOIN erd_stand ON erd_stand.konto = konto.id WHERE konto.deaktiviert IS NULL`
	} else {
		q = `SELECT konto.id, konto.name, coalesce(ee_stand.gesamt, 0), coalesce(ee_stand.abzeichen, ''), coalesce(ee_stand.sterne, 0)
			FROM konto LEFT JOIN ee_stand ON ee_stand.konto = konto.id WHERE konto.deaktiviert IS NULL`
	}
	rows, err = s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	var l []Eintrag
	var ids []int64
	for rows.Next() {
		var id int64
		var e Eintrag
		var stufe string
		var sterne int
		if err := rows.Scan(&id, &e.Name, &e.Aufgaben, &stufe, &sterne); err != nil {
			rows.Close()
			return nil, err
		}
		t := tage[id]
		if len(t) == 0 {
			continue
		}
		e.Eigenes = id == eigenes
		e.Tage = len(t)
		e.Serie = Serie(t, heute)
		if app == AppErdkundig {
			e.Krone = stufe
		} else {
			e.Abzeichen, e.Sterne = stufe, sterne
		}
		l = append(l, e)
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if app == AppErdkundig && len(l) > 0 {
		abz := map[int64][]string{}
		r, err := s.db.QueryContext(ctx, `SELECT konto, variante FROM erd_abzeichen ORDER BY konto, CAST(substr(variante, 2) AS INTEGER)`)
		if err != nil {
			return nil, err
		}
		for r.Next() {
			var k int64
			var v string
			if err := r.Scan(&k, &v); err != nil {
				r.Close()
				return nil, err
			}
			abz[k] = append(abz[k], v)
		}
		r.Close()
		if err := r.Err(); err != nil {
			return nil, err
		}
		for i, id := range ids {
			l[i].Abzeichens = abz[id]
		}
	}
	c := collate.New(language.German, collate.IgnoreCase)
	sort.SliceStable(l, func(i, j int) bool { return c.CompareString(l[i].Name, l[j].Name) < 0 })
	if l == nil {
		l = []Eintrag{}
	}
	return l, nil
}

// --- Statistik -----------------------------------------------------------

// StatistikSchwelle: Werte unter fünf Konten werden nicht gezeigt.
const StatistikSchwelle = 5

// Zeitraum ist eine Spalte der Statistik.
type Zeitraum struct {
	Name string
	Tage int
}

// Zeitraeume der Statistik.
var Zeitraeume = []Zeitraum{{"7 Tage", 7}, {"4 Wochen", 28}, {"12 Monate", 365}}

// StatWert ist ein Wert der Statistik; Verborgen heißt: weniger als fünf
// Konten beteiligt, die Zahl wird nicht gezeigt.
type StatWert struct {
	Wert      float64
	Verborgen bool
}

// StatZeile ist eine App (oder beide) über alle Zeiträume.
type StatZeile struct {
	App string // "" für beide Apps
	// je Zeitraum: aktive Konten, Antworten, Antworten je Konto und Spieltag
	Aktive, Antworten, JeKontoUndTag []StatWert
}

// Statistik ist die zusammengefasste Statistik für den Adminbereich.
type Statistik struct {
	Konten, Deaktiviert StatWert
	Zeilen              []StatZeile
}

func schwelle(n int, wert float64) StatWert {
	if n < StatistikSchwelle {
		return StatWert{Verborgen: true}
	}
	return StatWert{Wert: wert}
}

// StatistikLesen fasst die Tageszahlen zusammen. Sie stammen nur von
// bestehenden Konten; gelöschte Konten fallen heraus.
func (s *Store) StatistikLesen(ctx context.Context) (Statistik, error) {
	var st Statistik
	var konten, deakt int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*), coalesce(sum(deaktiviert IS NOT NULL), 0) FROM konto`).Scan(&konten, &deakt); err != nil {
		return st, err
	}
	st.Konten = schwelle(konten, float64(konten))
	st.Deaktiviert = schwelle(konten, float64(deakt))
	if deakt < StatistikSchwelle && deakt > 0 {
		st.Deaktiviert = StatWert{Verborgen: true}
	}
	now := s.now()
	for _, app := range []string{"", AppEinmaleins, AppErdkundig} {
		z := StatZeile{App: app}
		for _, zr := range Zeitraeume {
			ab := Tag(now.AddDate(0, 0, -(zr.Tage - 1)))
			var aktive, paare int
			var antworten sql.NullInt64
			err := s.db.QueryRowContext(ctx, `SELECT count(DISTINCT konto), count(DISTINCT konto || ':' || tag), sum(anzahl) FROM tag
				WHERE tag >= ? AND (? = '' OR app = ?)`, ab, app, app).Scan(&aktive, &paare, &antworten)
			if err != nil {
				return st, err
			}
			z.Aktive = append(z.Aktive, schwelle(aktive, float64(aktive)))
			z.Antworten = append(z.Antworten, schwelle(aktive, float64(antworten.Int64)))
			je := 0.0
			if paare > 0 {
				je = float64(antworten.Int64) / float64(paare)
			}
			z.JeKontoUndTag = append(z.JeKontoUndTag, schwelle(aktive, je))
		}
		st.Zeilen = append(st.Zeilen, z)
	}
	return st, nil
}

// --- Pflege --------------------------------------------------------------

// Pflegebericht zählt, was die Pflege entfernt hat.
type Pflegebericht struct {
	Selbstgeloescht, Inaktiv, Stapel, Tage int
}

// Pflegen löscht selbst gelöschte Konten nach Ablauf der Frist, Konten ohne
// gespielten Tag seit zwölf Monaten (in keiner der beiden Apps; ohne
// gespielten Tag zählt die Erstellung), abgelaufene und widerrufene Stapel
// samt Codes sowie Tageszahlen außerhalb der Aufbewahrung der Statistik,
// soweit sie für Bestenlisten nicht gebraucht werden: Tage mit weniger
// Antworten als ein Übungstag, die älter als 13 Monate sind.
func (s *Store) Pflegen(ctx context.Context) (Pflegebericht, error) {
	var b Pflegebericht
	now := s.now()
	err := s.tx(ctx, func(t *sql.Tx) error {
		r, err := t.ExecContext(ctx, `DELETE FROM konto WHERE deaktiviert IS NOT NULL AND deaktiviert <= ?`, now.Add(-LoeschFrist).Unix())
		if err != nil {
			return err
		}
		b.Selbstgeloescht = betroffen(r)
		grenzeTag := Tag(now.AddDate(0, -InaktivMonate, 0))
		grenzeZeit := now.AddDate(0, -InaktivMonate, 0).Unix()
		r, err = t.ExecContext(ctx, `DELETE FROM konto WHERE coalesce((SELECT max(tag) FROM tag WHERE tag.konto = konto.id), '') < ?
			AND erstellt < ?`, grenzeTag, grenzeZeit)
		if err != nil {
			return err
		}
		b.Inaktiv = betroffen(r)
		r, err = t.ExecContext(ctx, `DELETE FROM stapel WHERE gueltig_bis <= ? OR widerrufen IS NOT NULL`, now.Unix())
		if err != nil {
			return err
		}
		b.Stapel = betroffen(r)
		r, err = t.ExecContext(ctx, `DELETE FROM tag WHERE anzahl < ? AND tag < ?`, UebungstagMin, Tag(now.AddDate(0, -StatistikMonate, 0)))
		if err != nil {
			return err
		}
		b.Tage = betroffen(r)
		return nil
	})
	return b, err
}

func betroffen(r sql.Result) int {
	n, _ := r.RowsAffected()
	return int(n)
}

// Pruefen führt die Integritätsprüfung von SQLite aus (Selbsttest).
func (s *Store) Pruefen(ctx context.Context) error {
	var ok string
	if err := s.db.QueryRowContext(ctx, `PRAGMA quick_check`).Scan(&ok); err != nil {
		return err
	}
	if ok != "ok" {
		return errorString("Datenbankprüfung: " + ok)
	}
	return nil
}

type errorString string

func (e errorString) Error() string { return string(e) }
