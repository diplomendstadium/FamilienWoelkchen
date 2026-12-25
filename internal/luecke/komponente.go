package luecke

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// goKomponenten ordnet Go-Module dem Teil von FamilienWölkchen zu, der sie
// nutzt (Präfix des Modulpfads; der längste Treffer gilt). Ein Test hält die
// Liste mit go.mod vollständig.
var goKomponenten = map[string]string{
	"stdlib":                         "alle eigenen Dienste (Go-Standardbibliothek)",
	"golang.org/x/crypto":            "alle eigenen Dienste (Go-Kryptografie-Ergänzungen)",
	"golang.org/x/net":               "alle eigenen Dienste (Go-Netzwerk-Ergänzungen)",
	"golang.org/x/sys":               "alle eigenen Dienste (Go-Systemschnittstelle)",
	"golang.org/x/text":              "alle eigenen Dienste (Go-Textverarbeitung)",
	"golang.org/x/sync":              "alle eigenen Dienste (Go-Ergänzungen)",
	"golang.org/x/exp":               "DNS-Filter der VPN-Geräte",
	"github.com/AdguardTeam/":        "DNS-Filter der VPN-Geräte",
	"github.com/miekg/dns":           "DNS-Filter der VPN-Geräte",
	"github.com/quic-go/":            "DNS-Filter der VPN-Geräte",
	"github.com/ameshkov/dnsstamps":  "DNS-Filter der VPN-Geräte",
	"github.com/bluele/gcache":       "DNS-Filter der VPN-Geräte",
	"github.com/c2h5oh/datasize":     "DNS-Filter der VPN-Geräte",
	"github.com/robfig/cron":         "DNS-Filter der VPN-Geräte",
	"gonum.org/v1/gonum":             "DNS-Filter der VPN-Geräte",
	"github.com/emersion/":           "Mailserver (Prüfung eingehender Mails, Absenderkorrektur)",
	"blitiri.com.ar/go/spf":          "Mailserver (Prüfung eingehender Mails, Absenderkorrektur)",
	"filippo.io/age":                 "Sicherungen (Verschlüsselung)",
	"filippo.io/hpke":                "Sicherungen (Verschlüsselung)",
	"github.com/pquerna/otp":         "Anmeldung an den Verwaltungen (TOTP)",
	"github.com/boombuler/barcode":   "Anmeldung an den Verwaltungen (TOTP)",
	"modernc.org/":                   "Datenbanken der eigenen Dienste (SQLite)",
	"github.com/remyoudompheng/":     "Datenbanken der eigenen Dienste (SQLite)",
	"github.com/ncruces/go-strftime": "Datenbanken der eigenen Dienste (SQLite)",
	"github.com/dustin/go-humanize":  "Datenbanken der eigenen Dienste (SQLite)",
	"github.com/google/uuid":         "Datenbanken der eigenen Dienste (SQLite)",
	"github.com/mattn/go-isatty":     "Datenbanken der eigenen Dienste (SQLite)",
}

// TypagePakete sind die npm-Pakete (Name@Version) im Browserbündel der
// Tor-Freigaben (SPEC.md 10.6), wie in tools/typage/package-lock.json (ein
// Test hält beides gleich). Etherpad bringt teils dieselben Pakete mit; bei
// gleicher Version nennt die Zuordnung deshalb beide Teile.
var TypagePakete = map[string]bool{
	"age-encryption@0.4.0": true, "@noble/ciphers@2.5.0": true, "@noble/curves@2.5.2": true,
	"@noble/hashes@2.5.1": true, "@noble/post-quantum@0.8.1": true, "@scure/base@2.5.1": true,
}

// KartePakete sind die npm-Pakete (Name@Version) im Kartenprogramm von GPS
// (SPEC.md 10.8), wie in tools/karte/package-lock.json (ein Test hält beides
// gleich).
var KartePakete = map[string]bool{
	"@mapbox/jsonlint-lines-primitives@2.0.3": true,
	"@mapbox/point-geometry@1.1.0":            true,
	"@mapbox/tiny-sdf@2.3.0":                  true,
	"@mapbox/unitbezier@1.0.0":                true,
	"@mapbox/vector-tile@3.0.0":               true,
	"@maplibre/geojson-vt@7.1.1":              true,
	"@maplibre/maplibre-gl-style-spec@27.7.0": true,
	"@maplibre/mlt@1.6.1":                     true,
	"@maplibre/vt-pbf@4.3.5":                  true,
	"@protomaps/basemaps@5.7.2":               true,
	"bidi-js@1.1.0":                           true,
	"earcut@3.3.0":                            true,
	"gl-matrix@3.4.4":                         true,
	"json-stringify-pretty-compact@4.0.0":     true,
	"kdbush@4.1.0":                            true,
	"maplibre-gl@6.23.1":                      true,
	"minimist@1.2.8":                          true,
	"murmurhash-js@1.0.0":                     true,
	"pbf@5.2.1":                               true,
	"potpack@2.1.0":                           true,
	"protocol-buffers-schema@3.6.1":           true,
	"quickselect@3.0.0":                       true,
	"require-from-string@2.0.2":               true,
	"tinyqueue@3.0.0":                         true,
	"zustand@5.1.1":                           true,
}

// Komponente nennt den Teil von FamilienWölkchen, zu dem ein Bestandteil
// gehört (SPEC.md 18.5).
func Komponente(oekosystem, name, version string) string {
	if oekosystem == "npm" {
		if TypagePakete[name+"@"+version] {
			return "Tor-Freigaben (Verschlüsselung im Browser), gegebenenfalls auch Etherpad (Pads)"
		}
		if KartePakete[name+"@"+version] {
			return "GPS (Karte im Browser)"
		}
		return "Etherpad (Pads)"
	}
	best, text := -1, "Programm FamilienWölkchen (eigene Dienste)"
	for p, t := range goKomponenten {
		if (name == p || strings.HasPrefix(name, p) && (strings.HasSuffix(p, "/") || strings.HasPrefix(name[len(p):], "/"))) && len(p) > best {
			best, text = len(p), t
		}
	}
	return text
}

// KandidatPruefen prüft, ob die bereitliegende höhere Freigabe ver (mit den
// Bestandteilen kqs aus ihrer signierten SBOM) die Funde behebt, und setzt
// dann BehobenIn. Ein Bestandteil gilt als behoben, wenn er in ver fehlt
// oder keine seiner Fassungen dort eine der Kennungen hat. Scheitert die
// Abfrage, bleibt BehobenIn leer und der Fehler wird gemeldet.
func KandidatPruefen(ctx context.Context, basis string, es []Ergebnis, kqs []Abfrage, ver string) error {
	schluessel := func(o, n string) string { return o + "\x00" + n }
	fassungen := map[string][]Abfrage{}
	for _, k := range kqs {
		fassungen[schluessel(k.Oekosystem, k.Name)] = append(fassungen[schluessel(k.Oekosystem, k.Name)], k)
	}
	var fragen []Abfrage
	gefragt := map[Abfrage]int{}
	for _, e := range es {
		if e.Zustand != Betroffen {
			continue
		}
		for _, k := range fassungen[schluessel(e.Oekosystem, e.Name)] {
			if _, ok := gefragt[k]; !ok {
				gefragt[k] = len(fragen)
				fragen = append(fragen, k)
			}
		}
	}
	var antworten []Ergebnis
	if len(fragen) > 0 {
		var err error
		if antworten, _, err = batch(ctx, basis, fragen); err != nil {
			return err
		}
	}
	for i := range es {
		e := &es[i]
		if e.Zustand != Betroffen {
			continue
		}
		behoben := true
		for _, k := range fassungen[schluessel(e.Oekosystem, e.Name)] {
			a := antworten[gefragt[k]]
			if k.Version == e.Version || a.Zustand == Fehler {
				behoben = false
				break
			}
			for _, id := range a.IDs {
				for _, alt := range e.IDs {
					behoben = behoben && id != alt
				}
			}
		}
		if behoben {
			e.BehobenIn = ver
		}
	}
	return nil
}

// Abhilfe sagt je Fund, ob ein Update auf dem Server ihn behebt oder eine
// neue Version von FamilienWölkchen nötig ist. kandidat ist die höchste
// bereitliegende Freigabe (leer: keine), geprueft, ob ihre SBOM verglichen
// werden konnte.
func Abhilfe(e Ergebnis, kandidat string, geprueft bool) (text string, perUpdate bool) {
	switch {
	case e.BehobenIn != "":
		return fmt.Sprintf("Per Update auf dem Server: Die bereitliegende Freigabe %s enthält eine nicht betroffene Fassung. Unter „Updates“ jetzt installieren.", e.BehobenIn), true
	case kandidat != "" && geprueft:
		return fmt.Sprintf("Neue Version von FamilienWölkchen nötig: Auch die bereitliegende Freigabe %s enthält diesen Stand; der Herausgeber muss eine weitere Freigabe erstellen.", kandidat), false
	case kandidat != "":
		return fmt.Sprintf("Die Freigabe %s liegt bereit; ob sie das behebt, ließ sich nicht prüfen. Installieren und den nächsten Abgleich abwarten.", kandidat), false
	}
	return "Neue Version von FamilienWölkchen nötig: Dieser Bestandteil wird nur mit einer signierten Freigabe des Herausgebers aktualisiert, nicht über die automatischen Debian- und Nextcloud-Updates.", false
}

// Pruefstand ist der Stand des Abgleichs außerhalb der Ergebnistabelle.
type Pruefstand struct {
	// Kandidat ist die höchste bereitliegende Freigabe beim Abgleich, Geprueft,
	// ob ihre SBOM verglichen wurde.
	Kandidat string `json:"kandidat,omitempty"`
	Geprueft bool   `json:"geprueft,omitempty"`
	// Klasse ist „update“, wenn alle Funde per Update behebbar sind, sonst
	// „version“; leer ohne Fund.
	Klasse string `json:"klasse,omitempty"`
}

// einstellungDetails hält Ungenutzt und BehobenIn je Bestandteil und den
// Prüfstand in der Tabelle setting (ohne Schemawechsel; höchstens 4096 Zeichen).
const einstellungDetails = "luecke.details"

type detailsDaten struct {
	Pruefstand
	E []struct {
		O string   `json:"o"`
		N string   `json:"n"`
		V string   `json:"v"`
		U []string `json:"u,omitempty"`
		B string   `json:"b,omitempty"`
	} `json:"e,omitempty"`
	// Gekuerzt: Nicht alle Angaben passten in die Einstellung.
	Gekuerzt bool `json:"gekuerzt,omitempty"`
}

func detailsText(es []Ergebnis, ps Pruefstand) string {
	d := detailsDaten{Pruefstand: ps}
	for _, e := range es {
		if len(e.Ungenutzt) == 0 && e.BehobenIn == "" {
			continue
		}
		d.E = append(d.E, struct {
			O string   `json:"o"`
			N string   `json:"n"`
			V string   `json:"v"`
			U []string `json:"u,omitempty"`
			B string   `json:"b,omitempty"`
		}{e.Oekosystem, e.Name, e.Version, e.Ungenutzt, e.BehobenIn})
	}
	for {
		b, _ := json.Marshal(d)
		if len(b) <= 4096 {
			return string(b)
		}
		// Zuerst die rein informativen Angaben zu ungenutzten Kennungen
		// kürzen; ein fehlendes „behoben in“ zeigt nur vorsichtiger an.
		d.Gekuerzt = true
		gekuerzt := false
		for i := len(d.E) - 1; i >= 0 && !gekuerzt; i-- {
			if len(d.E[i].U) > 0 {
				d.E[i].U, gekuerzt = nil, true
			}
		}
		if !gekuerzt {
			d.E = d.E[:len(d.E)-1]
		}
	}
}

// SpeichernMit speichert Ergebnisse und Prüfstand.
func SpeichernMit(ctx context.Context, db *sql.DB, es []Ergebnis, ps Pruefstand, now time.Time) (neu bool, err error) {
	neu, err = Speichern(ctx, db, es, now)
	if err != nil {
		return neu, err
	}
	_, err = db.ExecContext(ctx, `INSERT INTO setting (key, value, updated_at) VALUES (?, ?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, einstellungDetails, detailsText(es, ps), now.Unix())
	return neu, err
}

// LesenMit liefert den gespeicherten Stand samt Prüfstand; Ungenutzt und
// BehobenIn kommen aus der Einstellung, die Komponente aus der Zuordnung.
func LesenMit(ctx context.Context, db *sql.DB) ([]Ergebnis, time.Time, Pruefstand, error) {
	es, t, err := Lesen(ctx, db)
	if err != nil {
		return nil, t, Pruefstand{}, err
	}
	var d detailsDaten
	var v string
	if db.QueryRowContext(ctx, `SELECT value FROM setting WHERE key = ?`, einstellungDetails).Scan(&v) == nil {
		json.Unmarshal([]byte(v), &d)
	}
	for i := range es {
		e := &es[i]
		e.Komponente = Komponente(e.Oekosystem, e.Name, e.Version)
		for _, x := range d.E {
			if x.O == e.Oekosystem && x.N == e.Name && x.V == e.Version {
				for _, id := range x.U {
					if idRe.MatchString(id) {
						e.Ungenutzt = append(e.Ungenutzt, id)
					}
				}
				if versionRe.MatchString(x.B) {
					e.BehobenIn = x.B
				}
			}
		}
	}
	ps := d.Pruefstand
	if !versionRe.MatchString(ps.Kandidat) {
		ps.Kandidat, ps.Geprueft = "", false
	}
	return es, t, ps, nil
}

// Klasse liefert „update“, wenn jeder Fund in der bereitliegenden Freigabe
// behoben ist, „version“, wenn mindestens einer eine neue Version braucht,
// und "" ohne Fund.
func Klasse(es []Ergebnis) string {
	k := ""
	for _, e := range es {
		if e.Zustand != Betroffen {
			continue
		}
		if e.BehobenIn == "" {
			return "version"
		}
		k = "update"
	}
	return k
}

// Mailzeilen beschreibt die Funde für die Warnmail (SPEC.md 16.4): je
// betroffenem Bestandteil Komponente, Paket, Kennungen, Schwere und Abhilfe.
// Alle Werte stammen aus der signierten SBOM, aus geprüften Kennungen von
// osv.dev und aus festen Texten.
func Mailzeilen(ctx context.Context, db *sql.DB) []string {
	es, _, ps, err := LesenMit(ctx, db)
	if err != nil {
		return nil
	}
	var out []string
	n := 0
	for _, e := range es {
		if e.Zustand != Betroffen {
			continue
		}
		n++
		if n > 12 {
			continue
		}
		art := "Go-Modul"
		if e.Oekosystem == "npm" {
			art = "npm-Paket"
		}
		ids := strings.Join(e.IDs, ", ")
		if len(ids) > 200 {
			ids = ids[:200] + " …"
		}
		abhilfe, _ := Abhilfe(e, ps.Kandidat, ps.Geprueft)
		out = append(out, fmt.Sprintf("- %s: %s %s %s – %s (Schwere %s)", e.Komponente, art, e.Name, e.Version, ids, e.Schwere),
			"  "+abhilfe)
	}
	if n > 12 {
		out = append(out, fmt.Sprintf("- … und %d weitere betroffene Bestandteile im Adminbereich unter „Updates“.", n-12))
	}
	return out
}
