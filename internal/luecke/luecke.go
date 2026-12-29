// Package luecke ist der Lückenabgleich (SPEC.md 18.5, T36): Ökosystem, Name
// und Version der U1-Bestandteile laut signierter SBOM der installierten
// Freigabe werden als gebündelte Abfrage mit osv.dev abgeglichen. Übertragen
// werden nur diese Angaben – keine Instanzkennung, Domain oder Nutzerdaten.
// Ergebnisse: betroffen, nicht betroffen, Fehler, nicht geprüft. Ein Fehler
// ist nie eine Entwarnung.
package luecke

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/labor"
)

// Zustände.
const (
	Betroffen      = "betroffen"
	NichtBetroffen = "nicht_betroffen"
	Fehler         = "fehler"
	NichtGeprueft  = "nicht_geprueft"
)

// StandardURL ist die API von osv.dev.
const StandardURL = "https://api.osv.dev"

// URL liefert die API-Adresse (im Testbuild über das Laborprofil ersetzbar).
func URL() string {
	if c := labor.Active(); c != nil && c.OSVURL != "" {
		return c.OSVURL
	}
	return StandardURL
}

// Abfrage ist ein Bestandteil.
type Abfrage struct {
	Oekosystem string `json:"ecosystem"`
	Name       string `json:"name"`
	Version    string `json:"version"`
}

var nameRe = regexp.MustCompile(`^@?[A-Za-z0-9][A-Za-z0-9._/~+-]{0,250}$`)
var versionRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+~-]{0,100}$`)

// AusSBOM liest die U1-Bestandteile einer CycloneDX-SBOM: Go-Module
// (pkg:golang/…), die npm-Pakete des Etherpad-Bündels und des Browserbündels der
// Tor-Freigaben (pkg:npm/…) und
// Etherpad selbst (auf osv.dev als npm-Paket ep_etherpad-lite geführt).
func AusSBOM(b []byte) ([]Abfrage, error) {
	var s struct {
		Components []struct {
			Name    string `json:"name"`
			Version string `json:"version"`
			Purl    string `json:"purl"`
		} `json:"components"`
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	// npm installiert dieselbe Version eines Pakets mitunter an mehreren
	// Stellen; abgefragt und gespeichert wird sie einmal.
	var out []Abfrage
	gesehen := map[Abfrage]bool{}
	dazu := func(a Abfrage) {
		if !gesehen[a] {
			gesehen[a] = true
			out = append(out, a)
		}
	}
	for _, c := range s.Components {
		if !nameRe.MatchString(c.Name) || !versionRe.MatchString(c.Version) {
			continue
		}
		switch {
		case strings.HasPrefix(c.Purl, "pkg:golang/"):
			dazu(Abfrage{Oekosystem: "Go", Name: c.Name, Version: strings.TrimPrefix(c.Version, "v")})
		case strings.HasPrefix(c.Purl, "pkg:npm/"):
			dazu(Abfrage{Oekosystem: "npm", Name: c.Name, Version: c.Version})
		case strings.HasPrefix(c.Purl, "pkg:github/ether/etherpad-lite@"):
			dazu(Abfrage{Oekosystem: "npm", Name: "ep_etherpad-lite", Version: c.Version})
		}
	}
	if len(out) == 0 {
		return nil, errors.New("SBOM ohne Go-Bestandteile")
	}
	if len(out) > 1000 {
		return nil, errors.New("SBOM zu groß")
	}
	return out, nil
}

// Ergebnis je Bestandteil.
type Ergebnis struct {
	Abfrage
	Zustand string `json:"zustand"`
	// IDs sind die Kennungen, die das Programm betreffen können.
	IDs     []string `json:"ids"`
	Schwere string   `json:"schwere"`
	// Ungenutzt sind Kennungen, deren betroffene Go-Pakete laut SBOM nicht
	// im Programm enthalten sind (kein Handlungsbedarf, keine Warnmail).
	Ungenutzt []string `json:"ungenutzt,omitempty"`
	// BehobenIn ist die auf dem Server bereitliegende höhere Freigabe, in der
	// dieser Bestandteil keine der Kennungen mehr hat (leer: keine bekannt).
	BehobenIn string `json:"behoben_in,omitempty"`
	// Komponente nennt den betroffenen Teil von FamilienWölkchen.
	Komponente string `json:"komponente"`
}

// Optionen des Abgleichs.
type Optionen struct {
	// Pakete nennt je Go-Modul die ins Programm einkompilierten Pakete (aus
	// der SBOM). Fehlt ein Modul, gilt jede Kennung als genutzt.
	Pakete map[string]map[string]bool
}

// PaketEigenschaft ist die SBOM-Eigenschaft eines Go-Moduls mit den
// einkompilierten Paketen (durch Leerzeichen getrennt), geschrieben von
// fw-release.
const PaketEigenschaft = "familienwoelkchen:go_pakete"

// GoPakete liest aus der SBOM je Go-Modul die einkompilierten Pakete. SBOMs
// ohne diese Angabe (bis v1.9) liefern eine leere Zuordnung.
func GoPakete(b []byte) map[string]map[string]bool {
	var s struct {
		Components []struct {
			Name       string `json:"name"`
			Purl       string `json:"purl"`
			Properties []struct {
				Name  string `json:"name"`
				Value string `json:"value"`
			} `json:"properties"`
		} `json:"components"`
	}
	out := map[string]map[string]bool{}
	if json.Unmarshal(b, &s) != nil {
		return out
	}
	for _, c := range s.Components {
		if !strings.HasPrefix(c.Purl, "pkg:golang/") || !nameRe.MatchString(c.Name) {
			continue
		}
		for _, p := range c.Properties {
			if p.Name != PaketEigenschaft {
				continue
			}
			m := map[string]bool{}
			for _, x := range strings.Fields(p.Value) {
				m[x] = true
			}
			out[c.Name] = m
		}
	}
	return out
}

func client() *http.Client {
	return &http.Client{Timeout: 60 * time.Second, Transport: &http.Transport{
		Proxy: nil, DialContext: (&net.Dialer{Timeout: 15 * time.Second}).DialContext,
		TLSHandshakeTimeout: 15 * time.Second, ResponseHeaderTimeout: 30 * time.Second,
	}, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("keine Weiterleitung") }}
}

// maxDetails begrenzt die Abrufe einzelner Kennungen je Lauf; Kennungen
// darüber hinaus gelten als genutzt und ohne bekannte Schwere.
const maxDetails = 60

// Abgleichen fragt osv.dev gebündelt ab. Bei jedem Fehler sind alle
// Ergebnisse „fehler“.
func Abgleichen(ctx context.Context, basis string, qs []Abfrage) ([]Ergebnis, error) {
	return AbgleichenMit(ctx, basis, qs, Optionen{})
}

// AbgleichenMit gleicht ab und trennt bei Go-Modulen Kennungen ab, deren
// betroffene Pakete nicht im Programm enthalten sind.
func AbgleichenMit(ctx context.Context, basis string, qs []Abfrage, opt Optionen) ([]Ergebnis, error) {
	es, hc, err := batch(ctx, basis, qs)
	if err != nil {
		return es, err
	}
	abrufe := 0
	for i := range es {
		e := &es[i]
		if e.Zustand != Betroffen {
			continue
		}
		alle := e.IDs
		e.IDs, e.Schwere = nil, "unbekannt"
		for _, id := range alle {
			if abrufe >= maxDetails {
				e.IDs = append(e.IDs, id)
				continue
			}
			abrufe++
			d := details(ctx, hc, basis, id)
			if e.Oekosystem == "Go" && ungenutzt(d.importe[e.Name], opt.Pakete[e.Name]) {
				e.Ungenutzt = append(e.Ungenutzt, id)
				continue
			}
			e.IDs = append(e.IDs, id)
			if rang(d.schwere) > rang(e.Schwere) {
				e.Schwere = d.schwere
			}
		}
		if len(e.IDs) == 0 {
			e.Zustand, e.Schwere = NichtBetroffen, ""
		}
	}
	return es, nil
}

// ungenutzt meldet, ob keines der betroffenen Pakete einkompiliert ist. Ohne
// Paketangabe von osv.dev (ganzes Modul) oder ohne Paketliste aus der SBOM
// gilt die Kennung als genutzt.
func ungenutzt(betroffen []string, enthalten map[string]bool) bool {
	if len(betroffen) == 0 || enthalten == nil {
		return false
	}
	for _, p := range betroffen {
		if enthalten[p] {
			return false
		}
	}
	return true
}

// batch stellt die gebündelte Abfrage und liefert je Bestandteil Zustand und
// Kennungen (noch ohne Schwere).
func batch(ctx context.Context, basis string, qs []Abfrage) ([]Ergebnis, *http.Client, error) {
	type q struct {
		Package struct {
			Name      string `json:"name"`
			Ecosystem string `json:"ecosystem"`
		} `json:"package"`
		Version string `json:"version"`
	}
	var req struct {
		Queries []q `json:"queries"`
	}
	for _, a := range qs {
		var x q
		x.Package.Name, x.Package.Ecosystem, x.Version = a.Name, a.Oekosystem, a.Version
		req.Queries = append(req.Queries, x)
	}
	fehler := func(err error) ([]Ergebnis, *http.Client, error) {
		out := make([]Ergebnis, len(qs))
		for i, a := range qs {
			out[i] = Ergebnis{Abfrage: a, Zustand: Fehler, Komponente: Komponente(a.Oekosystem, a.Name, a.Version)}
		}
		return out, nil, err
	}
	body, _ := json.Marshal(req)
	hc := client()
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(basis, "/")+"/v1/querybatch", bytes.NewReader(body))
	if err != nil {
		return fehler(err)
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("User-Agent", "FamilienWoelkchen")
	resp, err := hc.Do(r)
	if err != nil {
		return fehler(fmt.Errorf("osv.dev nicht erreichbar"))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fehler(fmt.Errorf("osv.dev antwortete mit HTTP %d", resp.StatusCode))
	}
	var ant struct {
		Results []struct {
			Vulns []struct {
				ID string `json:"id"`
			} `json:"vulns"`
			NextPageToken string `json:"next_page_token"`
		} `json:"results"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&ant); err != nil || len(ant.Results) != len(qs) {
		return fehler(errors.New("Antwort von osv.dev unlesbar oder unvollständig"))
	}
	out := make([]Ergebnis, len(qs))
	for i, a := range qs {
		e := Ergebnis{Abfrage: a, Zustand: NichtBetroffen, Komponente: Komponente(a.Oekosystem, a.Name, a.Version)}
		res := ant.Results[i]
		if res.NextPageToken != "" {
			// Unvollständige Treffermenge: kein Teilergebnis als Entwarnung werten.
			e.Zustand = Fehler
		}
		for _, v := range res.Vulns {
			if idRe.MatchString(v.ID) {
				e.IDs = append(e.IDs, v.ID)
			}
		}
		if len(e.IDs) > 0 {
			e.Zustand = Betroffen
			sort.Strings(e.IDs)
		}
		out[i] = e
	}
	return out, hc, nil
}

var idRe = regexp.MustCompile(`^[A-Za-z0-9-]{3,64}$`)
var pfadRe = regexp.MustCompile(`^[A-Za-z0-9._~/+-]{1,300}$`)

func rang(s string) int {
	return map[string]int{"unbekannt": 0, "niedrig": 1, "mittel": 2, "hoch": 3, "kritisch": 4}[s]
}

// detail ist das, was der Abgleich von einer einzelnen Kennung braucht.
type detail struct {
	schwere string
	// importe nennt je Go-Modul die betroffenen Pakete (leer: ganzes Modul).
	importe map[string][]string
}

// details liest Schwere und betroffene Go-Pakete einer Kennung (nur die
// öffentliche Kennung wird übertragen).
func details(ctx context.Context, hc *http.Client, basis, id string) detail {
	d := detail{schwere: "unbekannt"}
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(basis, "/")+"/v1/vulns/"+id, nil)
	if err != nil {
		return d
	}
	r.Header.Set("User-Agent", "FamilienWoelkchen")
	resp, err := hc.Do(r)
	if err != nil {
		return d
	}
	defer resp.Body.Close()
	var v struct {
		DatabaseSpecific struct {
			Severity string `json:"severity"`
		} `json:"database_specific"`
		Affected []struct {
			Package struct {
				Name      string `json:"name"`
				Ecosystem string `json:"ecosystem"`
			} `json:"package"`
			EcosystemSpecific struct {
				Severity string `json:"severity"`
				Imports  []struct {
					Path string `json:"path"`
				} `json:"imports"`
			} `json:"ecosystem_specific"`
		} `json:"affected"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&v) != nil {
		return d
	}
	s := strings.ToUpper(v.DatabaseSpecific.Severity)
	for _, a := range v.Affected {
		if s == "" {
			s = strings.ToUpper(a.EcosystemSpecific.Severity)
		}
		if a.Package.Ecosystem != "Go" {
			continue
		}
		if d.importe == nil {
			d.importe = map[string][]string{}
		}
		for _, im := range a.EcosystemSpecific.Imports {
			if pfadRe.MatchString(im.Path) {
				d.importe[a.Package.Name] = append(d.importe[a.Package.Name], im.Path)
			}
		}
	}
	switch s {
	case "LOW":
		d.schwere = "niedrig"
	case "MODERATE", "MEDIUM":
		d.schwere = "mittel"
	case "HIGH":
		d.schwere = "hoch"
	case "CRITICAL":
		d.schwere = "kritisch"
	}
	return d
}

// Speichern ersetzt die Ergebnisse (aktueller Zustand) und meldet, ob neue
// Kennungen hinzugekommen sind.
func Speichern(ctx context.Context, db *sql.DB, es []Ergebnis, now time.Time) (neu bool, err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	alt := map[string]bool{}
	rows, err := tx.QueryContext(ctx, `SELECT ids FROM vuln_result WHERE state = 'betroffen'`)
	if err != nil {
		return false, err
	}
	for rows.Next() {
		var ids string
		rows.Scan(&ids)
		for _, id := range strings.Split(ids, ",") {
			alt[id] = true
		}
	}
	rows.Close()
	if _, err := tx.ExecContext(ctx, `DELETE FROM vuln_result`); err != nil {
		return false, err
	}
	for _, e := range es {
		ids := strings.Join(e.IDs, ",")
		if len(ids) > 4096 {
			ids = ids[:4096]
		}
		for _, id := range e.IDs {
			neu = neu || !alt[id]
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO vuln_result (ecosystem, component, version, state, ids, severity, checked_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			e.Oekosystem, e.Name, e.Version, e.Zustand, ids, e.Schwere, now.Unix()); err != nil {
			return false, err
		}
	}
	return neu, tx.Commit()
}

// Lesen liefert den gespeicherten Stand.
func Lesen(ctx context.Context, db *sql.DB) ([]Ergebnis, time.Time, error) {
	rows, err := db.QueryContext(ctx, `SELECT ecosystem, component, version, state, ids, severity, checked_at FROM vuln_result ORDER BY state, component, version`)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer rows.Close()
	var out []Ergebnis
	var t int64
	for rows.Next() {
		var e Ergebnis
		var ids string
		if err := rows.Scan(&e.Oekosystem, &e.Name, &e.Version, &e.Zustand, &ids, &e.Schwere, &t); err != nil {
			return nil, time.Time{}, err
		}
		if ids != "" {
			e.IDs = strings.Split(ids, ",")
		}
		out = append(out, e)
	}
	return out, time.Unix(t, 0), rows.Err()
}
