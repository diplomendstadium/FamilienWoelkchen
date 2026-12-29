package gps

// HTTP-Seiten des Ortungsdienstes: der Empfang für OwnTracks und die
// öffentlichen Freigabelinks (OrtungSocket, über Caddy) und die API der
// Verwaltung (APISocket). Beide sind Unix-Sockets; der Dienst hat kein Netz.

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/erscheinungsbild"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
)

//go:embed web
var webFS embed.FS

var freigabeTpl = erscheinungsbild.MitRegen(template.Must(template.ParseFS(webFS, "web/freigabe.html")))

// CSP erlaubt das Kartenprogramm vom eigenen Host samt seinem Worker und
// sonst nichts: keine fremden Quellen, kein Inline-Skript, kein eval.
const CSP = "default-src 'none'; script-src 'self'; worker-src 'self'; connect-src 'self'; style-src 'self'; img-src 'self' data: blob:; form-action 'self'; frame-ancestors 'none'; base-uri 'none'"

// Ortung ist der laufende Dienst.
type Ortung struct {
	sp        *Speicher
	logf      func(string, ...any)
	kartePfad string
	karte     atomic.Pointer[Karte]
	// karteMu schützt karteFI, die Datei der zuletzt geöffneten Karte.
	karteMu sync.Mutex
	karteFI os.FileInfo
	mu      sync.Mutex
	// verschluesselt: Geräte, die zuletzt unlesbar verschlüsselt sendeten.
	verschluesselt map[string]bool
}

// NeueOrtung erzeugt den Dienst; die Karte darf noch fehlen.
func NeueOrtung(sp *Speicher, kartePfad string, logf func(string, ...any)) *Ortung {
	o := &Ortung{sp: sp, kartePfad: kartePfad, logf: logf, verschluesselt: map[string]bool{}}
	o.karteNachladen()
	return o
}

// karteNachladen öffnet die Karte, sobald sie da ist oder ersetzt wurde.
func (o *Ortung) karteNachladen() {
	o.karteMu.Lock()
	defer o.karteMu.Unlock()
	fi, err := os.Stat(o.kartePfad)
	if err != nil {
		o.karte.Store(nil)
		o.karteFI = nil
		return
	}
	if o.karteFI != nil && os.SameFile(fi, o.karteFI) {
		return
	}
	k, err := KarteOeffnen(o.kartePfad)
	if err != nil {
		o.logf("Karte: %v", err)
		k = nil
	}
	o.karte.Store(k)
	o.karteFI = fi
}

// dieKarte liefert die Karte. Solange keine geöffnet ist, sieht sie bei jeder
// Abfrage nach: Nach dem Laden ist die Karte sofort da, nicht erst mit dem
// nächsten Aufräumen.
func (o *Ortung) dieKarte() *Karte {
	if k := o.karte.Load(); k != nil {
		return k
	}
	o.karteNachladen()
	return o.karte.Load()
}

// Laufen räumt jede Minute auf und übernimmt eine neue Karte.
func (o *Ortung) Laufen(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		if err := o.sp.Aufraeumen(ctx); err != nil && ctx.Err() == nil {
			o.logf("Aufräumen: %v", err)
		}
		o.karteNachladen()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (o *Ortung) inKarte(p *Punkt) *Punkt {
	if p != nil {
		p.InKarte = o.dieKarte().Enthaelt(p.Lat, p.Lon)
	}
	return p
}

// --- Empfang ---------------------------------------------------------------

// meldung ist eine Nachricht im HTTP-Format von OwnTracks; unbekannte Felder
// werden nicht ausgewertet und nicht gespeichert.
type meldung struct {
	Typ  string       `json:"_type"`
	Lat  *float64     `json:"lat"`
	Lon  *float64     `json:"lon"`
	Tst  *json.Number `json:"tst"`
	Acc  *float64     `json:"acc"`
	Batt *float64     `json:"batt"`
}

func ganz(f *float64, max float64) int {
	if f == nil || math.IsNaN(*f) || *f < 0 {
		return -1
	}
	return int(math.Round(math.Min(*f, max)))
}

// empfang nimmt Meldungen der App an. Was angemeldet, aber unbrauchbar ist,
// beantwortet er mit 200 und verwirft es: Bei jedem anderen Code hielte die
// App die Meldung fest und schickte sie endlos erneut.
func (o *Ortung) empfang(w http.ResponseWriter, r *http.Request) {
	login, pw, _ := r.BasicAuth()
	id, gesperrt, ok := o.sp.Anmelden(login, pw)
	if !ok {
		w.Header().Set("WWW-Authenticate", `Basic realm="GPS", charset="UTF-8"`)
		http.Error(w, "Login oder Passwort falsch", http.StatusUnauthorized)
		return
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxMeldung))
	if err != nil {
		http.Error(w, "Meldung zu groß", http.StatusRequestEntityTooLarge)
		return
	}
	var m meldung
	if !gesperrt && json.Unmarshal(b, &m) == nil {
		o.mu.Lock()
		if m.Typ == "encrypted" {
			o.verschluesselt[id] = true
		} else {
			delete(o.verschluesselt, id)
		}
		o.mu.Unlock()
		if m.Typ == "location" && m.Lat != nil && m.Lon != nil && m.Tst != nil {
			if zeit, err := m.Tst.Float64(); err == nil && zeit > 0 && zeit < 1e11 {
				p := Punkt{Zeit: int64(zeit), Lat: *m.Lat, Lon: *m.Lon, Genau: ganz(m.Acc, 1e6), Akku: ganz(m.Batt, 100)}
				if _, err := o.sp.Melden(r.Context(), id, p); err != nil {
					o.logf("Standort nicht gespeichert: %v", err)
					http.Error(w, "Speicher nicht verfügbar", http.StatusServiceUnavailable)
					return
				}
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	io.WriteString(w, "[]")
}

// --- Freigabelinks -----------------------------------------------------------

func kopf(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Security-Policy", CSP)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	// Der Link selbst ist das Geheimnis: nie als Referer weitergeben.
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	h.Set("X-Robots-Tag", "noindex, nofollow")
	h.Set("Cache-Control", "no-store")
}

func (o *Ortung) link(w http.ResponseWriter, r *http.Request) (Freigabe, bool) {
	f, ok, err := o.sp.FreigabeNach(r.Context(), r.PathValue("token"))
	if err != nil {
		o.logf("Freigabelink: %v", err)
	}
	if !ok {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		freigabeTpl.Execute(w, nil)
	}
	return f, ok
}

// Oeffentlich ist der Handler hinter Caddy.
func (o *Ortung) Oeffentlich() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("POST /pub", o.empfang)
	// Die Seite nennt den Standort nicht selbst; das Skript holt ihn. So
	// steht er nicht in der Linkvorschau eines Messengers.
	m.HandleFunc("GET /ort/{token}", func(w http.ResponseWriter, r *http.Request) {
		f, ok := o.link(w, r)
		if !ok {
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		freigabeTpl.Execute(w, f)
	})
	m.HandleFunc("GET /ort/{token}/stand", func(w http.ResponseWriter, r *http.Request) {
		f, ok := o.link(w, r)
		if !ok {
			return
		}
		p, err := o.sp.Ort(r.Context(), f.Geraet)
		if err != nil {
			http.Error(w, "nicht verfügbar", http.StatusServiceUnavailable)
			return
		}
		p = o.inKarte(p)
		if p != nil {
			p.Akku = -1 // geht Empfänger des Links nichts an
		}
		schreibJSON(w, http.StatusOK, Stand{Jetzt: o.sp.now().Unix(), Ende: f.Ende, Karte: o.dieKarte() != nil, Geraete: []Geraet{{Name: f.Name, Ort: p}}})
	})
	m.HandleFunc("GET /ort/{token}/kachel/{z}/{x}/{y}", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := o.link(w, r); ok {
			o.kachel(w, r)
		}
	})
	m.HandleFunc("GET /karte/{datei}", func(w http.ResponseWriter, r *http.Request) {
		b, typ, ok := WebDatei(r.PathValue("datei"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", typ)
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(b)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		kopf(w)
		m.ServeHTTP(w, r)
	})
}

// WebDatei liefert ein öffentliches Programmteil der Karte.
func WebDatei(name string) ([]byte, string, bool) {
	typ := map[string]string{"karte.js": "text/javascript; charset=utf-8", "arbeiter.js": "text/javascript; charset=utf-8",
		"gps.js": "text/javascript; charset=utf-8", "karte.css": "text/css; charset=utf-8", "lizenzen.txt": "text/plain; charset=utf-8"}[name]
	if typ == "" {
		return nil, "", false
	}
	b, err := webFS.ReadFile("web/" + name)
	return b, typ, err == nil
}

func (o *Ortung) kachel(w http.ResponseWriter, r *http.Request) {
	z, e1 := strconv.Atoi(r.PathValue("z"))
	x, e2 := strconv.Atoi(r.PathValue("x"))
	y, e3 := strconv.Atoi(r.PathValue("y"))
	k := o.dieKarte()
	if errors.Join(e1, e2, e3) != nil || k == nil {
		http.NotFound(w, r)
		return
	}
	b, ok, err := k.Kachel(z, x, y)
	if err != nil {
		o.logf("Karte: %v", err)
		http.Error(w, "Karte nicht lesbar", http.StatusInternalServerError)
		return
	}
	// Außerhalb der Karte: leere Kachel statt eines Fehlers je Bildausschnitt.
	if !ok {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.mapbox-vector-tile")
	w.Header().Set("Content-Encoding", "gzip")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Write(b)
}

// --- API für die Verwaltung ------------------------------------------------

// APIErlaubt sind die Konten, die die API nutzen dürfen.
var APIErlaubt = []string{"root", "fw-" + Dienst}

// Stand ist die Übersicht aller Geräte und Freigabelinks.
type Stand struct {
	Jetzt int64 `json:"jetzt"`
	// Ende nur auf der Seite eines Freigabelinks.
	Ende      int64      `json:"ende,omitempty"`
	Karte     bool       `json:"karte"`
	Geraete   []Geraet   `json:"geraete"`
	Freigaben []Freigabe `json:"freigaben,omitempty"`
}

// Neu ist die Antwort auf ein neues Gerät oder Passwort.
type Neu struct {
	Geraet   Geraet `json:"geraet"`
	Passwort string `json:"passwort"`
}

type apiAntwort struct {
	OK      bool   `json:"ok"`
	Meldung string `json:"meldung,omitempty"`
	Daten   any    `json:"daten,omitempty"`
}

func schreibJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// Stand liefert die Übersicht für die Verwaltung und den Selbsttest.
func (o *Ortung) Stand(ctx context.Context) (Stand, error) {
	g, e1 := o.sp.Geraete(ctx)
	f, e2 := o.sp.Freigaben(ctx)
	o.mu.Lock()
	for i := range g {
		g[i].Verschluesselt = o.verschluesselt[g[i].ID]
		o.inKarte(g[i].Ort)
	}
	o.mu.Unlock()
	return Stand{Jetzt: o.sp.now().Unix(), Karte: o.dieKarte() != nil, Geraete: g, Freigaben: f}, errors.Join(e1, e2)
}

// Verlauf liefert den Verlauf eines Geräts.
func (o *Ortung) Verlauf(ctx context.Context, id string) ([]Punkt, error) {
	l, err := o.sp.Verlauf(ctx, id)
	for i := range l {
		o.inKarte(&l[i])
	}
	return l, err
}

// auftrag sind die Angaben der ändernden Aufrufe.
type auftrag struct {
	Name    string `json:"name,omitempty"`
	Geraet  string `json:"geraet,omitempty"`
	Stunden int    `json:"stunden,omitempty"`
}

// API liefert den Handler des API-Sockets.
func (o *Ortung) API() http.Handler {
	m := http.NewServeMux()
	antwort := func(w http.ResponseWriter, daten any, err error) {
		var f *Fehler
		switch {
		case errors.As(err, &f):
			schreibJSON(w, http.StatusUnprocessableEntity, apiAntwort{Meldung: f.Meldung})
		case err != nil:
			o.logf("API: %v", err)
			schreibJSON(w, http.StatusInternalServerError, apiAntwort{Meldung: "Der Ortungsdienst meldet einen Fehler."})
		default:
			schreibJSON(w, http.StatusOK, apiAntwort{OK: true, Daten: daten})
		}
	}
	m.HandleFunc("GET /v1/stand", func(w http.ResponseWriter, r *http.Request) {
		s, err := o.Stand(r.Context())
		antwort(w, s, err)
	})
	m.HandleFunc("GET /v1/geraete/{id}/verlauf", func(w http.ResponseWriter, r *http.Request) {
		l, err := o.Verlauf(r.Context(), r.PathValue("id"))
		antwort(w, l, err)
	})
	m.HandleFunc("GET /v1/kachel/{z}/{x}/{y}", o.kachel)
	m.HandleFunc("POST /v1/{aktion}", func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(io.LimitReader(r.Body, 4097))
		var a auftrag
		if err != nil || strictjson.Decode(b, 4096, &a) != nil {
			schreibJSON(w, http.StatusBadRequest, apiAntwort{Meldung: "Ungültige Anfrage."})
			return
		}
		ctx := r.Context()
		switch r.PathValue("aktion") {
		case "anlegen":
			g, pw, err := o.sp.Anlegen(ctx, a.Name)
			antwort(w, Neu{g, pw}, err)
		case "passwort":
			g, pw, err := o.sp.NeuesPasswort(ctx, a.Geraet)
			antwort(w, Neu{g, pw}, err)
		case "umbenennen":
			antwort(w, nil, o.sp.Umbenennen(ctx, a.Geraet, a.Name))
		case "sperren", "entsperren":
			antwort(w, nil, o.sp.Sperren(ctx, a.Geraet, r.PathValue("aktion") == "sperren"))
		case "loeschen":
			antwort(w, nil, o.sp.Loeschen(ctx, a.Geraet))
		case "freigeben":
			f, err := o.sp.Freigeben(ctx, a.Geraet, a.Stunden)
			antwort(w, f, err)
		case "beenden":
			antwort(w, nil, o.sp.Beenden(ctx, a.Name))
		default:
			schreibJSON(w, http.StatusNotFound, apiAntwort{Meldung: "Unbekannte Aktion."})
		}
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !tordateien.PeerErlaubt(r, APIErlaubt...) {
			schreibJSON(w, http.StatusForbidden, apiAntwort{Meldung: "Nicht erlaubt."})
			return
		}
		m.ServeHTTP(w, r)
	})
}

// kachelPfad prüft z/x/y vor der Weitergabe.
func kachelPfad(z, x, y string) (string, bool) {
	for _, s := range []string{z, x, y} {
		if len(s) == 0 || len(s) > 6 || strings.Trim(s, "0123456789") != "" {
			return "", false
		}
	}
	return z + "/" + x + "/" + y, true
}
