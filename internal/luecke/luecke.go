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
// (pkg:golang/…), die npm-Pakete des Etherpad-Bündels (pkg:npm/…) und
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
	var out []Abfrage
	for _, c := range s.Components {
		if !nameRe.MatchString(c.Name) || !versionRe.MatchString(c.Version) {
			continue
		}
		switch {
		case strings.HasPrefix(c.Purl, "pkg:golang/"):
			out = append(out, Abfrage{Oekosystem: "Go", Name: c.Name, Version: strings.TrimPrefix(c.Version, "v")})
		case strings.HasPrefix(c.Purl, "pkg:npm/"):
			out = append(out, Abfrage{Oekosystem: "npm", Name: c.Name, Version: c.Version})
		case strings.HasPrefix(c.Purl, "pkg:github/ether/etherpad-lite@"):
			out = append(out, Abfrage{Oekosystem: "npm", Name: "ep_etherpad-lite", Version: c.Version})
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
	Zustand string   `json:"zustand"`
	IDs     []string `json:"ids"`
	Schwere string   `json:"schwere"`
}

func client() *http.Client {
	return &http.Client{Timeout: 60 * time.Second, Transport: &http.Transport{
		Proxy: nil, DialContext: (&net.Dialer{Timeout: 15 * time.Second}).DialContext,
		TLSHandshakeTimeout: 15 * time.Second, ResponseHeaderTimeout: 30 * time.Second,
	}, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("keine Weiterleitung") }}
}

// Abgleichen fragt osv.dev gebündelt ab. Bei jedem Fehler sind alle
// Ergebnisse „fehler“.
func Abgleichen(ctx context.Context, basis string, qs []Abfrage) ([]Ergebnis, error) {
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
	fehler := func(err error) ([]Ergebnis, error) {
		out := make([]Ergebnis, len(qs))
		for i, a := range qs {
			out[i] = Ergebnis{Abfrage: a, Zustand: Fehler}
		}
		return out, err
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
	abrufe := 0
	for i, a := range qs {
		e := Ergebnis{Abfrage: a, Zustand: NichtBetroffen}
		res := ant.Results[i]
		if res.NextPageToken != "" {
			// Unvollständige Treffermenge: kein Teilergebnis als Entwarnung werten.
			e.Zustand = Fehler
		}
		for _, v := range res.Vulns {
			if regexp.MustCompile(`^[A-Za-z0-9-]{3,64}$`).MatchString(v.ID) {
				e.IDs = append(e.IDs, v.ID)
			}
		}
		if len(e.IDs) > 0 {
			e.Zustand = Betroffen
			sort.Strings(e.IDs)
			e.Schwere = "unbekannt"
			for _, id := range e.IDs {
				if abrufe >= 20 {
					break
				}
				abrufe++
				if s := schwere(ctx, hc, basis, id); rang(s) > rang(e.Schwere) {
					e.Schwere = s
				}
			}
		}
		out[i] = e
	}
	return out, nil
}

func rang(s string) int {
	return map[string]int{"unbekannt": 0, "niedrig": 1, "mittel": 2, "hoch": 3, "kritisch": 4}[s]
}

// schwere liest die Schwere einer Kennung (nur die öffentliche Kennung wird übertragen).
func schwere(ctx context.Context, hc *http.Client, basis, id string) string {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(basis, "/")+"/v1/vulns/"+id, nil)
	if err != nil {
		return "unbekannt"
	}
	r.Header.Set("User-Agent", "FamilienWoelkchen")
	resp, err := hc.Do(r)
	if err != nil {
		return "unbekannt"
	}
	defer resp.Body.Close()
	var v struct {
		DatabaseSpecific struct {
			Severity string `json:"severity"`
		} `json:"database_specific"`
		Affected []struct {
			EcosystemSpecific struct {
				Severity string `json:"severity"`
			} `json:"ecosystem_specific"`
		} `json:"affected"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&v) != nil {
		return "unbekannt"
	}
	s := strings.ToUpper(v.DatabaseSpecific.Severity)
	for _, a := range v.Affected {
		if s == "" {
			s = strings.ToUpper(a.EcosystemSpecific.Severity)
		}
	}
	switch s {
	case "LOW":
		return "niedrig"
	case "MODERATE", "MEDIUM":
		return "mittel"
	case "HIGH":
		return "hoch"
	case "CRITICAL":
		return "kritisch"
	}
	return "unbekannt"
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
