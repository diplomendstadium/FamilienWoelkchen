// Package reputation prüft einmal täglich, ob die öffentliche IPv4-Adresse
// des Servers auf einer Sperrliste für Mail steht (SPEC.md 16.3, A26).
//
// Die Quellenliste ist fest und versioniert. Spamhaus ist bewusst nicht
// enthalten (Entscheidung des Herausgebers vom 4. Dezember 2026): Spamhaus
// beantwortet Anfragen aus manchen Hosting-Netzen nicht und verlangt sonst
// einen Dienstzugang. Für Domains gibt es in dieser Version keine zulässige
// Quelle. Die Prüfung behauptet keine vollständige Abdeckung.
//
// Ehrliche Ergebnisse: Vor jeder Liste wird ihr Kontrolleintrag 127.0.0.2
// abgefragt (RFC 5782 Abschnitt 5). Antwortet die Liste darauf nicht mit
// einem Treffer, verweigert sie die Abfrage, und alle Ergebnisse dieser Liste
// sind „unbekannt“, nie „nicht gelistet“. Antworten außerhalb von
// 127.0.0.2–127.0.0.254 (etwa 127.255.255.x) gelten ebenfalls als unbekannt.
package reputation

import (
	"context"
	"database/sql"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/miekg/dns"
)

// QuellenVersion benennt den Stand der Quellenliste.
const QuellenVersion = "2026-12-04"

// Quelle ist eine Sperrliste für IP-Adressen.
type Quelle struct {
	Name string `json:"name"`
	Zone string `json:"zone"`
	// Bedingungen, Limit und Einschraenkung stammen aus der Prüfung in
	// docs/s0/teilpaket-b.md und docs/s8/plan.md (P6b).
	Bedingungen    string `json:"bedingungen"`
	Limit          string `json:"limit"`
	Einschraenkung string `json:"einschraenkung"`
	// Austragen ist die Seite, auf der der Betreiber die Austragung beantragt
	// oder den Eintrag nachsieht.
	Austragen string `json:"austragen"`
}

// Quellen ist die geprüfte Auswahl (nur IPv4, Auflösung über den lokalen
// rekursiven Resolver, SPEC.md 6.1).
var Quellen = []Quelle{
	{Name: "Barracuda", Zone: "b.barracudacentral.org",
		Bedingungen:    "Bedingungsseite in S0 nicht automatisch lesbar; die Nutzung kann an eine kostenlose Registrierung des abfragenden Resolvers geknüpft sein",
		Limit:          "eine Abfrage je Tag und Adresse",
		Einschraenkung: "verweigert die Liste die Abfrage, ist das Ergebnis unbekannt",
		Austragen:      "https://www.barracudacentral.org/rbl/removal-request"},
	{Name: "SpamCop", Zone: "bl.spamcop.net",
		Bedingungen:    "frei, Spende erbeten",
		Limit:          "eine Abfrage je Tag und Adresse",
		Einschraenkung: "Einträge laufen ohne neue Meldungen nach etwa 24 Stunden von selbst aus",
		Austragen:      "https://www.spamcop.net/bl.shtml"},
	{Name: "PSBL", Zone: "psbl.surriel.com",
		Bedingungen:    "„Anybody is free to use PSBL“",
		Limit:          "eine Abfrage je Tag und Adresse",
		Einschraenkung: "auf Spamfallen gestützt; Austragung sofort über die Webseite",
		Austragen:      "https://psbl.org/remove"},
	{Name: "UCEPROTECT Stufe 1", Zone: "dnsbl-1.uceprotect.net",
		Bedingungen:    "per DNS für kleine Server frei, ab 100.000 Abfragen am Tag nur per rsync",
		Limit:          "eine Abfrage je Tag und Adresse",
		Einschraenkung: "Einträge laufen nach 7 Tagen ohne neue Meldungen aus",
		Austragen:      "https://www.uceprotect.net/en/rblcheck.php"},
}

// QuelleNach liefert eine Quelle nach Namen.
func QuelleNach(name string) (Quelle, bool) {
	for _, q := range Quellen {
		if q.Name == name {
			return q, true
		}
	}
	return Quelle{}, false
}

// Zustände eines Ergebnisses.
const (
	Gelistet      = "gelistet"
	NichtGelistet = "nicht_gelistet"
	Unbekannt     = "unbekannt"
)

// Sichere Fehlerklassen (SPEC.md 16.3).
const (
	FehlerAbgelehnt  = "abfrage_abgelehnt"  // Kontrolleintrag ohne Treffer
	FehlerUnerwartet = "antwort_unerwartet" // Wert außerhalb 127.0.0.2–254
	FehlerResolver   = "resolver_fehler"    // SERVFAIL, REFUSED, Zeitüberschreitung
	FehlerUngeprueft = "nicht_geprueft"     // Quelle nicht abfragbar
)

// Ergebnis ist der Stand einer Adresse auf einer Liste.
type Ergebnis struct {
	Quelle   string `json:"quelle"`
	Ziel     string `json:"ziel"`
	Zustand  string `json:"zustand"`
	Fehler   string `json:"fehler,omitempty"`
	Geprueft int64  `json:"geprueft"`
	Seit     int64  `json:"seit"`
}

// Abfrage fragt einen A-Eintrag ab.
type Abfrage func(ctx context.Context, name string) (*dns.Msg, error)

// LokalerResolver fragt den lokalen unbound (SPEC.md 6.1).
func LokalerResolver(server string) Abfrage {
	return func(ctx context.Context, name string) (*dns.Msg, error) {
		q := new(dns.Msg)
		q.SetQuestion(dns.Fqdn(name), dns.TypeA)
		c := &dns.Client{Net: "udp", Timeout: 8 * time.Second}
		m, _, err := c.ExchangeContext(ctx, q, server)
		return m, err
	}
}

// umgekehrt bildet den Abfragenamen einer IPv4-Adresse.
func umgekehrt(ip net.IP, zone string) string {
	v := ip.To4()
	return net.IPv4(v[3], v[2], v[1], v[0]).To4().String() + "." + zone
}

// bewerten deutet eine Antwort: Zustand und Fehlerklasse.
func bewerten(m *dns.Msg, err error) (string, string) {
	if err != nil || m == nil {
		return Unbekannt, FehlerResolver
	}
	switch m.Rcode {
	case dns.RcodeNameError:
		return NichtGelistet, ""
	case dns.RcodeSuccess:
	default:
		return Unbekannt, FehlerResolver
	}
	treffer := false
	for _, rr := range m.Answer {
		a, ok := rr.(*dns.A)
		if !ok {
			continue
		}
		v := a.A.To4()
		if v == nil || v[0] != 127 || v[1] != 0 || v[2] != 0 || v[3] < 2 || v[3] == 255 {
			return Unbekannt, FehlerUnerwartet
		}
		treffer = true
	}
	if !treffer {
		// NODATA: keine Aussage der Liste.
		return Unbekannt, FehlerUnerwartet
	}
	return Gelistet, ""
}

// Pruefen fragt jede Quelle nach ihrem Kontrolleintrag und dann nach jeder
// Adresse. Nur IPv4-Adressen werden geprüft.
func Pruefen(ctx context.Context, q Abfrage, quellen []Quelle, ips []string, now time.Time) []Ergebnis {
	var ziele []net.IP
	for _, s := range ips {
		if ip := net.ParseIP(s); ip != nil && ip.To4() != nil {
			ziele = append(ziele, ip)
		}
	}
	kontrolle := net.IPv4(127, 0, 0, 2)
	var out []Ergebnis
	for _, qu := range quellen {
		kz, _ := bewerten(q(ctx, umgekehrt(kontrolle, qu.Zone)))
		for _, ip := range ziele {
			e := Ergebnis{Quelle: qu.Name, Ziel: ip.String(), Geprueft: now.Unix()}
			if kz != Gelistet {
				e.Zustand, e.Fehler = Unbekannt, FehlerAbgelehnt
			} else {
				e.Zustand, e.Fehler = bewerten(q(ctx, umgekehrt(ip, qu.Zone)))
			}
			out = append(out, e)
		}
	}
	return out
}

// Aufbewahrung der Zustandswechsel (SPEC.md 8.2: höchstens 90 Tage).
const Aufbewahrung = 90 * 24 * time.Hour

// Speichern ersetzt den aktuellen Stand, vermerkt Zustandswechsel und
// entfernt Wechsel älter als 90 Tage. neuGelistet meldet einen Eintrag, der
// vorher nicht gelistet oder unbekannt war.
func Speichern(ctx context.Context, db *sql.DB, es []Ergebnis, now time.Time) (neuGelistet bool, err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	type alt struct {
		zustand string
		seit    int64
	}
	vorher := map[[2]string]alt{}
	rows, err := tx.QueryContext(ctx, `SELECT source, target, state, since FROM reputation_result`)
	if err != nil {
		return false, err
	}
	for rows.Next() {
		var k [2]string
		var a alt
		if err := rows.Scan(&k[0], &k[1], &a.zustand, &a.seit); err != nil {
			rows.Close()
			return false, err
		}
		vorher[k] = a
	}
	rows.Close()
	if _, err := tx.ExecContext(ctx, `DELETE FROM reputation_result`); err != nil {
		return false, err
	}
	for _, e := range es {
		a, ok := vorher[[2]string{e.Quelle, e.Ziel}]
		seit := now.Unix()
		if ok && a.zustand == e.Zustand {
			seit = a.seit
		} else {
			von := ""
			if ok {
				von = a.zustand
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO reputation_change (source, target, from_state, to_state, at) VALUES (?, ?, ?, ?, ?)`,
				e.Quelle, e.Ziel, von, e.Zustand, now.Unix()); err != nil {
				return false, err
			}
			neuGelistet = neuGelistet || e.Zustand == Gelistet
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO reputation_result (source, target, state, error, checked_at, since) VALUES (?, ?, ?, ?, ?, ?)`,
			e.Quelle, e.Ziel, e.Zustand, e.Fehler, e.Geprueft, seit); err != nil {
			return false, err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM reputation_change WHERE at < ?`, now.Add(-Aufbewahrung).Unix()); err != nil {
		return false, err
	}
	return neuGelistet, tx.Commit()
}

// Lesen liefert den aktuellen Stand in Reihenfolge der Quellenliste.
func Lesen(ctx context.Context, db *sql.DB) ([]Ergebnis, error) {
	rows, err := db.QueryContext(ctx, `SELECT source, target, state, error, checked_at, since FROM reputation_result`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	nach := map[string][]Ergebnis{}
	for rows.Next() {
		var e Ergebnis
		if err := rows.Scan(&e.Quelle, &e.Ziel, &e.Zustand, &e.Fehler, &e.Geprueft, &e.Seit); err != nil {
			return nil, err
		}
		nach[e.Quelle] = append(nach[e.Quelle], e)
	}
	var out []Ergebnis
	for _, q := range Quellen {
		out = append(out, nach[q.Name]...)
	}
	return out, rows.Err()
}

// Zusammenfassung zählt die Ergebnisse.
type Zusammenfassung struct {
	Gelistet, Unbekannt, Sauber int
	Listen                      []string // Namen der Listen mit Eintrag
}

// Zusammenfassen bildet die Übersicht für Adminbereich und Selbsttest.
func Zusammenfassen(es []Ergebnis) Zusammenfassung {
	var z Zusammenfassung
	for _, e := range es {
		switch e.Zustand {
		case Gelistet:
			z.Gelistet++
			z.Listen = append(z.Listen, e.Quelle)
		case NichtGelistet:
			z.Sauber++
		default:
			z.Unbekannt++
		}
	}
	return z
}

// Text beschreibt den Stand in einem Satz.
func (z Zusammenfassung) Text() string {
	switch {
	case z.Gelistet+z.Unbekannt+z.Sauber == 0:
		return "noch nicht geprüft"
	case z.Gelistet > 0:
		return "Server-IP gelistet bei " + strings.Join(z.Listen, ", ")
	case z.Unbekannt > 0 && z.Sauber == 0:
		return "keine Liste beantwortete die Abfrage – das ist keine Entwarnung"
	case z.Unbekannt > 0:
		return "auf keiner der beantworteten Listen; " + strconv.Itoa(z.Unbekannt) + " Abfragen ohne Antwort"
	}
	return "Server-IP auf keiner der " + strconv.Itoa(z.Sauber) + " geprüften Listen"
}
