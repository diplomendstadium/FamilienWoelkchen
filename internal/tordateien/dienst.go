package tordateien

// HTTP-Seiten der Ablage: die API für die Verwaltung (APISocket) und die
// neutrale Seite der Onion-Dienste (OnionSocket). Beide Sockets sind
// Unix-Sockets; der Dienst hat kein Netz.

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"net"
	"net/http"
	"os"
	"os/user"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/erscheinungsbild"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
)

//go:embed web
var webFS embed.FS

// --- API für die Verwaltung ------------------------------------------------

type peerKey struct{}

// PeerConnContext legt die UID des Aufrufers (SO_PEERCRED) in den Kontext.
func PeerConnContext(ctx context.Context, c net.Conn) context.Context {
	uc, ok := c.(*net.UnixConn)
	if !ok {
		return ctx
	}
	raw, err := uc.SyscallConn()
	if err != nil {
		return ctx
	}
	var cred *syscall.Ucred
	raw.Control(func(fd uintptr) {
		cred, _ = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	})
	if cred == nil {
		return ctx
	}
	return context.WithValue(ctx, peerKey{}, cred.Uid)
}

// APIErlaubt sind die Konten, die die API nutzen dürfen.
var APIErlaubt = []string{"root", "fw-" + Dienst}

// kontoVon ordnet eine UID einem Kontonamen zu (im Test ersetzbar).
var kontoVon = func(uid uint32) string {
	u, err := user.LookupId(strconv.FormatUint(uint64(uid), 10))
	if err != nil {
		return ""
	}
	return u.Username
}

func apiErlaubt(r *http.Request) bool { return PeerErlaubt(r, APIErlaubt...) }

// PeerErlaubt meldet, ob der Aufrufer am Unix-Socket (PeerConnContext) eines
// der Konten ist.
func PeerErlaubt(r *http.Request, konten ...string) bool {
	uid, ok := r.Context().Value(peerKey{}).(uint32)
	if !ok {
		return false
	}
	k := kontoVon(uid)
	for _, e := range konten {
		if k == e {
			return true
		}
	}
	return false
}

type apiAntwort struct {
	OK      bool   `json:"ok"`
	Meldung string `json:"meldung,omitempty"`
	Daten   any    `json:"daten,omitempty"`
}

func apiSchreiben(w http.ResponseWriter, status int, a apiAntwort) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(a)
}

func (a *Ablage) apiFehler(w http.ResponseWriter, err error) {
	var f *Fehler
	if errors.As(err, &f) {
		apiSchreiben(w, http.StatusUnprocessableEntity, apiAntwort{Meldung: f.Meldung})
		return
	}
	a.logf("API: %v", err)
	apiSchreiben(w, http.StatusInternalServerError, apiAntwort{Meldung: "Die Ablage der Tor-Freigaben meldet einen Fehler."})
}

// API liefert den Handler des API-Sockets.
func (a *Ablage) API() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /v1/freigaben", func(w http.ResponseWriter, r *http.Request) {
		u, err := a.Liste(r.Context())
		if err != nil {
			a.apiFehler(w, err)
			return
		}
		apiSchreiben(w, http.StatusOK, apiAntwort{OK: true, Daten: u})
	})
	m.HandleFunc("POST /v1/freigaben", func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(io.LimitReader(r.Body, 4096))
		if err != nil {
			a.apiFehler(w, err)
			return
		}
		var n Neu
		if err := strictjson.Decode(b, 4096, &n); err != nil {
			apiSchreiben(w, http.StatusBadRequest, apiAntwort{Meldung: "Ungültige Anfrage."})
			return
		}
		id, err := a.Anlegen(r.Context(), n)
		if err != nil {
			a.apiFehler(w, err)
			return
		}
		apiSchreiben(w, http.StatusOK, apiAntwort{OK: true, Daten: map[string]string{"id": id}})
	})
	m.HandleFunc("PUT /v1/freigaben/{id}/teil", func(w http.ResponseWriter, r *http.Request) {
		ab, err := strconv.ParseInt(r.URL.Query().Get("ab"), 10, 64)
		if err != nil {
			apiSchreiben(w, http.StatusBadRequest, apiAntwort{Meldung: "Ungültiger Versatz."})
			return
		}
		n, err := a.Teil(r.Context(), r.PathValue("id"), ab, r.Body)
		if err != nil {
			a.apiFehler(w, err)
			return
		}
		apiSchreiben(w, http.StatusOK, apiAntwort{OK: true, Daten: map[string]int64{"hochgeladen": n}})
	})
	m.HandleFunc("POST /v1/freigaben/{id}/fertig", func(w http.ResponseWriter, r *http.Request) {
		f, err := a.Fertig(r.Context(), r.PathValue("id"))
		if err != nil {
			a.apiFehler(w, err)
			return
		}
		apiSchreiben(w, http.StatusOK, apiAntwort{OK: true, Daten: f})
	})
	m.HandleFunc("POST /v1/freigaben/{id}/beenden", func(w http.ResponseWriter, r *http.Request) {
		if err := a.Beenden(r.Context(), r.PathValue("id")); err != nil {
			a.apiFehler(w, err)
			return
		}
		apiSchreiben(w, http.StatusOK, apiAntwort{OK: true})
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !apiErlaubt(r) {
			apiSchreiben(w, http.StatusForbidden, apiAntwort{Meldung: "Nicht erlaubt."})
			return
		}
		m.ServeHTTP(w, r)
	})
}

// --- Seite der Onion-Dienste ----------------------------------------------

// onionCSP erlaubt nur eigene Skripte und Abrufe; keine fremden Quellen.
const onionCSP = "default-src 'none'; script-src 'self'; connect-src 'self'; style-src 'self'; img-src 'self'; form-action 'none'; frame-ancestors 'none'; base-uri 'none'"

var seiteTpl = erscheinungsbild.MitRegen(template.Must(template.ParseFS(webFS, "web/seite.html")))

// seitenDaten füllen die neutrale Seite (keine Domain, kein Impressum).
type seitenDaten struct {
	Gefunden bool
	Tage     int
	Stunden  int
	Grenze   int
	Uebrig   int
	Groesse  string
	// Gross: Der Arbeitsspeicher des Browsers reicht vielleicht nicht.
	Gross bool
}

// grossAb ist die Größe, ab der die Seite das Programm age empfiehlt.
const grossAb = 1_000_000_000

// Onion liefert den Handler des Onion-Sockets.
func (a *Ablage) Onion() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		// Kein Server-, kein Datumskopf: nichts über Software und Uhr.
		h["Date"] = nil
		h.Set("Content-Security-Policy", onionCSP)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			h.Set("Allow", "GET, HEAD")
			http.Error(w, "Methode nicht erlaubt", http.StatusMethodNotAllowed)
			return
		}
		f, ok := a.onionFreigabe(r)
		// Statische Dateien nur zu einer aktiven Freigabe (Audit v2.3, N-13).
		if ok {
			switch r.URL.Path {
			case "/stil.css":
				statisch(w, "web/onion.css", "text/css; charset=utf-8")
				return
			case "/age.js":
				statisch(w, "web/age.js", "text/javascript; charset=utf-8")
				return
			case "/seite.js":
				statisch(w, "web/seite.js", "text/javascript; charset=utf-8")
				return
			case "/age-lizenzen.txt":
				statisch(w, "web/age-lizenzen.txt", "text/plain; charset=utf-8")
				return
			}
		}
		switch r.URL.Path {
		case "/":
			a.seite(w, f, ok)
		case "/kopf":
			if !ok {
				a.seite(w, f, false)
				return
			}
			a.kopf(w, f)
		case "/datei.age":
			if !ok {
				a.seite(w, f, false)
				return
			}
			a.download(w, r, f)
		default:
			w.WriteHeader(http.StatusNotFound)
			a.seite(w, f, false)
		}
	})
}

func statisch(w http.ResponseWriter, pfad, typ string) {
	b, err := webFS.ReadFile(pfad)
	if err != nil {
		http.NotFound(w, nil)
		return
	}
	w.Header().Set("Content-Type", typ)
	w.Write(b)
}

// onionFreigabe sucht die aktive Freigabe zum Host-Kopf (Onion-Adresse).
func (a *Ablage) onionFreigabe(r *http.Request) (Freigabe, bool) {
	host := strings.ToLower(r.Host)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	adr, ok := strings.CutSuffix(host, ".onion")
	if !ok || !GueltigeOnion(adr) {
		return Freigabe{}, false
	}
	f, err := scanFreigabe(a.db.QueryRowContext(r.Context(), `SELECT `+spalten+` FROM freigabe WHERE onion = ? AND status = 'aktiv'`, adr))
	if err != nil || f.Ablauf <= a.now().Unix() {
		return Freigabe{}, false
	}
	// Ausgeschöpft: Im Nachlauf liefert Tor nur noch den letzten Download aus.
	if f.Grenze > 0 && f.Downloads >= f.Grenze {
		return Freigabe{}, false
	}
	return f, true
}

func (a *Ablage) seite(w http.ResponseWriter, f Freigabe, ok bool) {
	d := seitenDaten{Gefunden: ok}
	if ok {
		rest := time.Duration(f.Ablauf-a.now().Unix()) * time.Second
		d.Tage, d.Stunden = int(rest/(24*time.Hour)), int(rest%(24*time.Hour)/time.Hour)
		d.Grenze = f.Grenze
		d.Uebrig = f.Grenze - f.Downloads
		d.Groesse, d.Gross = groesseText(f.Groesse), f.Groesse >= grossAb
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	seiteTpl.Execute(w, d)
}

// groesseText rundet die Größe des Chiffrats für die Seite.
func groesseText(n int64) string {
	switch {
	case n >= 1_000_000_000:
		return strconv.FormatFloat(float64(n)/1e9, 'f', 1, 64) + " GB"
	case n >= 1_000_000:
		return strconv.FormatInt((n+500_000)/1_000_000, 10) + " MB"
	case n >= 1000:
		return strconv.FormatInt((n+500)/1000, 10) + " kB"
	}
	return strconv.FormatInt(n, 10) + " Bytes"
}

// kopf liefert Kopf und Nonce des Chiffrats ungezählt: genug, um das
// Passwort zu prüfen, kein Inhalt.
func (a *Ablage) kopf(w http.ResponseWriter, f Freigabe) {
	d, err := os.Open(a.pfad(f.ID, ".age"))
	if err != nil || f.kopf <= 0 || f.kopf > 4096 {
		http.Error(w, "nicht verfügbar", http.StatusServiceUnavailable)
		return
	}
	defer d.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.FormatInt(f.kopf, 10))
	io.CopyN(w, d, f.kopf)
}

// reservieren belegt einen Download; bei einer Grenze zählen laufende
// Downloads mit, damit nie mehr vollständige Downloads entstehen als erlaubt.
func (a *Ablage) reservieren(ctx context.Context, id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	// Der Zähler wird unter der Sperre neu gelesen: Ein eben beendeter
	// Download zählt schon.
	f, err := a.lies(ctx, id)
	if err != nil || f.Status != StatusAktiv {
		return false
	}
	if f.Grenze > 0 && f.Downloads+a.laufend[f.ID] >= f.Grenze {
		return false
	}
	a.laufend[f.ID]++
	return true
}

func (a *Ablage) freigeben(id string) {
	if a.laufend[id] <= 1 {
		delete(a.laufend, id)
	} else {
		a.laufend[id]--
	}
}

// download liefert das Chiffrat. Gezählt wird nur ein vollständig an Tor
// übergebener Download; ist danach die Grenze erreicht, nimmt die Freigabe
// keinen Download mehr an und endet nach dem Nachlauf (Aufraeumen).
func (a *Ablage) download(w http.ResponseWriter, r *http.Request, f Freigabe) {
	if !a.reservieren(r.Context(), f.ID) {
		w.Header().Set("Retry-After", "60")
		http.Error(w, "Gerade läuft ein Download dieser Datei. Bitte später erneut versuchen.", http.StatusServiceUnavailable)
		return
	}
	d, err := os.Open(a.pfad(f.ID, ".age"))
	if err != nil {
		a.mu.Lock()
		a.freigeben(f.ID)
		a.mu.Unlock()
		a.seite(w, f, false)
		return
	}
	defer d.Close()
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Disposition", `attachment; filename="datei.age"`)
	h.Set("Content-Length", strconv.FormatInt(f.Groesse, 10))
	var n int64
	if r.Method == http.MethodGet {
		n, err = io.Copy(w, d)
		if err == nil {
			err = http.NewResponseController(w).Flush()
		}
	}
	ctx := context.WithoutCancel(r.Context())
	a.mu.Lock()
	defer a.mu.Unlock()
	a.freigeben(f.ID)
	if r.Method != http.MethodGet {
		return
	}
	if err != nil || n != f.Groesse {
		a.db.ExecContext(ctx, `UPDATE freigabe SET abgebrochen = abgebrochen + 1 WHERE id = ?`, f.ID)
		return
	}
	a.db.ExecContext(ctx, `UPDATE freigabe SET downloads = downloads + 1, zuletzt = ? WHERE id = ?`, a.now().Unix(), f.ID)
}
