package mail

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// Monatssummen der Zustellungen (SPEC.md 15.4): je Kalendermonat
// (Europe/Berlin) und Richtung eine Summe je Domain und eine für den ganzen
// Server. Sie liegen als Summenzähler in der Tabelle zaehler mit Namen
// „monat|JJJJ-MM|ein|DOMAIN“ („|“ ohne Domain: ganzer Server). So braucht es
// keinen Schemawechsel, und ein Rückrollen auf die Vorversion bleibt möglich.
// Die Serversumme bleibt, wenn eine Domain entfernt wird; die Summen der
// Domain gehen mit ihr.
const (
	// VerlaufMonate ist die Länge der Schaubilder: der laufende Monat und
	// die 11 davor.
	VerlaufMonate = 12
	// verlaufAufbewahren: ältere Monate fallen beim Buchen weg.
	verlaufAufbewahren = VerlaufMonate
	verlaufPraefix     = "monat|"
)

func verlaufName(monat, richtung, domain string) string {
	return verlaufPraefix + monat + "|" + richtung + "|" + domain
}

// verlaufBuchen addiert k Zustellungen zur Domain und zum Server.
func verlaufBuchen(ctx context.Context, tx *sql.Tx, monat, richtung, domain string, k int64) error {
	for _, name := range []string{verlaufName(monat, richtung, domain), verlaufName(monat, richtung, "")} {
		if _, err := tx.ExecContext(ctx, `INSERT INTO zaehler (name, n) VALUES (?, ?) ON CONFLICT (name) DO UPDATE SET n = n + excluded.n`, name, k); err != nil {
			return err
		}
	}
	return nil
}

// verlaufAufraeumen löscht Monate vor dem Aufbewahrungsfenster.
func verlaufAufraeumen(ctx context.Context, tx *sql.Tx, jetzt time.Time) error {
	grenze := monatsAnfang(jetzt).AddDate(0, -(verlaufAufbewahren - 1), 0).Format("2006-01")
	_, err := tx.ExecContext(ctx, `DELETE FROM zaehler WHERE name >= ? AND name < ?`, verlaufPraefix, verlaufPraefix+grenze)
	return err
}

// verlaufDomainVergessen entfernt die Monatssummen einer Domain.
func (s *Store) verlaufDomainVergessen(ctx context.Context, domain string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM zaehler WHERE substr(name, 1, 6) = ? AND substr(name, -length(?) - 1) = '|' || ?`,
		verlaufPraefix, domain, domain)
	return err
}

func monatsAnfang(t time.Time) time.Time {
	t = t.In(berlin)
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, berlin)
}

// Verlauf sind die Monatssummen für die Schaubilder der Mailverwaltung.
type Verlauf struct {
	// Monate (JJJJ-MM), ältester zuerst; der letzte ist der laufende.
	Monate []string `json:"monate"`
	// Server ist die Summe des ganzen Servers.
	Server VerlaufReihe `json:"server"`
	// Domains sind die bestehenden Domains in der Reihenfolge der Domainliste.
	Domains []VerlaufReihe `json:"domains"`
}

// VerlaufReihe sind die Summen je Monat, angenommen und versendet.
type VerlaufReihe struct {
	Name string  `json:"name"`
	Ein  []int64 `json:"ein"`
	Aus  []int64 `json:"aus"`
}

// Verlauf liefert die Monatssummen der letzten VerlaufMonate Monate.
func (s *Store) Verlauf(ctx context.Context) (Verlauf, error) {
	start := monatsAnfang(s.Now()).AddDate(0, -(VerlaufMonate - 1), 0)
	v := Verlauf{}
	index := map[string]int{}
	for i := 0; i < VerlaufMonate; i++ {
		m := start.AddDate(0, i, 0).Format("2006-01")
		v.Monate = append(v.Monate, m)
		index[m] = i
	}
	neu := func(name string) VerlaufReihe {
		return VerlaufReihe{Name: name, Ein: make([]int64, VerlaufMonate), Aus: make([]int64, VerlaufMonate)}
	}
	v.Server = neu("")
	ds, err := s.Domains(ctx)
	if err != nil {
		return v, err
	}
	reihe := map[string]*VerlaufReihe{"": &v.Server}
	v.Domains = make([]VerlaufReihe, len(ds))
	for i, d := range ds {
		v.Domains[i] = neu(d.Name)
		reihe[d.Name] = &v.Domains[i]
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT name, n FROM zaehler WHERE name >= ? AND name < ?`, verlaufPraefix+v.Monate[0], verlaufPraefix+"~")
	if err != nil {
		return v, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		var n int64
		if err := rows.Scan(&name, &n); err != nil {
			return v, err
		}
		teile := strings.SplitN(strings.TrimPrefix(name, verlaufPraefix), "|", 3)
		if len(teile) != 3 {
			continue
		}
		i, ok := index[teile[0]]
		r := reihe[teile[2]]
		if !ok || r == nil {
			continue
		}
		switch teile[1] {
		case "ein":
			r.Ein[i] += n
		case "aus":
			r.Aus[i] += n
		}
	}
	return v, rows.Err()
}
