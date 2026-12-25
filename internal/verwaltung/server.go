// Package verwaltung ist die eigene Verwaltungsoberfläche (SPEC.md 7, 16.1,
// 21.2). Je Zugang (admin, mail, vpn) läuft eine eigene Instanz unter eigenem
// Dienstkonto mit eigener Datenbank, eigenem Cookie und eigenen Sitzungen;
// keine Instanz kennt Prüfwerte oder Sitzungen einer anderen.
//
// Die Oberfläche kommt ohne JavaScript aus: Formulare mit POST, CSRF-Token
// und Origin-Prüfung; Stil und QR-Code werden vom eigenen Host geladen
// (Content-Security-Policy ohne fremde Quellen).
package verwaltung

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/broker"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/gps"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/konto"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/schutz"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
)

// Dienste sind die drei festen Verwaltungszugänge.
var Dienste = []string{"admin", "mail", "vpn"}

// DienstTorDateien ist der vierte Zugang, nur mit der Komponente
// Tor-Freigaben (SPEC.md 10.6); er antwortet unter tor.HAUPTDOMAIN.
const DienstTorDateien = "tordateien"

// DienstGPS ist der fünfte Zugang, nur mit der Komponente GPS (SPEC.md 10.8);
// er antwortet unter gps.HAUPTDOMAIN.
const DienstGPS = gps.Dienst

// DienstTitel benennt die Oberflächen.
var DienstTitel = map[string]string{"admin": "Adminbereich", "mail": "Mailverwaltung", "vpn": "VPN-Verwaltung", DienstTorDateien: "Tor-Freigaben", DienstGPS: "GPS"}

// Unterdomain ist der Name, unter dem ein Zugang antwortet.
func Unterdomain(dienst string) string {
	if dienst == DienstTorDateien {
		return "tor"
	}
	return dienst
}

// ValidDienst prüft einen Dienstnamen.
func ValidDienst(d string) bool { _, ok := DienstTitel[d]; return ok }

// Benutzer ist der Name der verwaltenden Identität (SPEC.md 7.1).
const Benutzer = "hausmeister"

// ClientIPHeader setzt Caddy auf die Adresse des Clients; der Socket ist nur
// für Caddy zugänglich, daher ist der Wert vertrauenswürdig. Ein vom Client
// mitgeschickter gleichnamiger Header wird von Caddy ersetzt.
const ClientIPHeader = "X-FW-Client-IP"

// BrokerClient ist der Zugang zum Systembroker (im Test ersetzbar).
type BrokerClient func(ctx context.Context, op string, args any) (broker.Response, error)

// Config beschreibt eine Instanz.
type Config struct {
	Dienst      string
	Domain      string
	TunnelNetze []netip.Prefix
	Store       *konto.Store
	SealKey     konto.SealKey
	Broker      BrokerClient
	Argon2      konto.Argon2Params
	Argon2Lock  string
	// Lokal erreicht WireGuard-Adapter und DNS-Filter (nur VPN-Oberfläche).
	Lokal LokalClient
	// TorAblage erreicht die Ablage der Tor-Freigaben (nur tordateien).
	TorAblage tordateien.Zugang
	// Ortung erreicht den Ortungsdienst (nur gps).
	Ortung Ortung
	// Limiter ersetzt die Standardgrenzen (nur Tests).
	Limiter *schutz.Limiter
	Now     func() time.Time
	Logf    func(format string, args ...any)
}

// Server ist eine laufende Instanz.
type Server struct {
	cfg    Config
	host   string
	origin string
	cookie string
	sz     *sitzungen
	lim    *schutz.Limiter
	gate   *gate
	tpl    map[string]*template.Template
	dummy  string // Prüfwert für unbekannte Benutzernamen (gleicher Aufwand)
	mux    *http.ServeMux
}

//go:embed web
var webFS embed.FS

// New erzeugt eine Instanz.
func New(cfg Config) (*Server, error) {
	if !ValidDienst(cfg.Dienst) || cfg.Domain == "" || cfg.Store == nil {
		return nil, errors.New("Verwaltung: unvollständige Konfiguration")
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Argon2 == (konto.Argon2Params{}) {
		cfg.Argon2 = konto.DefaultParams
	}
	if cfg.Logf == nil {
		cfg.Logf = log.Printf
	}
	if cfg.Broker == nil {
		cfg.Broker = broker.Call
	}
	if cfg.Lokal == nil {
		cfg.Lokal = lokalrpc.Aufruf
	}
	if cfg.TorAblage == nil && cfg.Dienst == DienstTorDateien {
		cfg.TorAblage = tordateien.NeuerClient(tordateien.APISocket)
	}
	if cfg.Ortung == nil && cfg.Dienst == DienstGPS {
		cfg.Ortung = gps.NeuerClient(gps.APISocket)
	}
	s := &Server{
		cfg: cfg, host: Unterdomain(cfg.Dienst) + "." + cfg.Domain,
		cookie: cookiePrefix + cfg.Dienst,
		sz:     newSitzungen(cfg.Now),
		lim:    cfg.Limiter,
		gate:   newGate(cfg.Argon2Lock),
	}
	s.origin = "https://" + s.host
	if s.lim == nil {
		s.lim = schutz.New(cfg.TunnelNetze)
	}
	s.lim.OnEvent = func(code string) { s.melde(code) }
	dummy, err := konto.DummyVerifier(cfg.Argon2)
	if err != nil {
		return nil, err
	}
	s.dummy = dummy
	if err := s.loadTemplates(); err != nil {
		return nil, err
	}
	s.routes()
	return s, nil
}

// melde übergibt einen festen Ereigniscode an den Broker (Ausfall unkritisch).
func (s *Server) melde(code string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if r, err := s.cfg.Broker(ctx, "ereignis.melden", map[string]string{"code": code}); err != nil || !r.OK {
		s.cfg.Logf("Ereignis %s nicht gemeldet", code)
	}
}

// Handler liefert den HTTP-Handler mit allen Schutzschichten.
func (s *Server) Handler() http.Handler { return http.HandlerFunc(s.serve) }

// HTTPServer erzeugt einen http.Server mit festen Grenzen (SPEC.md 7.5).
func (s *Server) HTTPServer() *http.Server {
	return &http.Server{
		Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10,
		ErrorLog: log.New(io.Discard, "", 0),
	}
}

// Serve bedient ln, bis ctx endet.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	hs := s.HTTPServer()
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		hs.Shutdown(sctx)
	}()
	err := hs.Serve(ln)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

const maxForm = 16 << 10

// maxImpressumForm gilt nur für das Impressumformular (Caddy begrenzt auf 64 KB).
const maxImpressumForm = 56 << 10

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; img-src 'self' data:; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	// „same-origin“ statt „no-referrer“: Bei „no-referrer“ senden Browser bei
	// Formular-POSTs „Origin: null“, und sameOrigin lehnt jede Änderung ab
	// (Befund B-S8-5). „same-origin“ gibt den Referer nur an die eigene
	// Origin weiter; fremde Seiten erfahren weiterhin nichts.
	h.Set("Referrer-Policy", "same-origin")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), interest-cohort=()")
	h.Set("Cache-Control", "no-store")
	// Hostheader: nur der eigene Name (T07); kein CORS.
	host := strings.ToLower(r.Host)
	if hh, _, err := net.SplitHostPort(host); err == nil {
		host = hh
	}
	if host != s.host {
		http.Error(w, "Unbekannter Host", http.StatusMisdirectedRequest)
		return
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead:
	case http.MethodPost:
		if !s.sameOrigin(r) {
			s.fehler(w, r, http.StatusForbidden, "Die Anfrage kam nicht von dieser Seite. Bitte die Seite neu laden und erneut versuchen.")
			return
		}
		ct, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if s.cfg.Dienst == DienstTorDateien && teilPfad(r.URL.Path) {
			// Teil eines Uploads der Tor-Freigaben: Chiffrat, CSRF-Token im
			// Kopf X-FW-CSRF (prüft der Handler).
			if err != nil || ct != "application/octet-stream" {
				s.fehler(w, r, http.StatusUnsupportedMediaType, "Unerwartetes Anfrageformat.")
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, tordateien.MaxTeil)
			break
		}
		if err != nil || ct != "application/x-www-form-urlencoded" {
			s.fehler(w, r, http.StatusUnsupportedMediaType, "Unerwartetes Anfrageformat.")
			return
		}
		grenze := int64(maxForm)
		if r.URL.Path == "/impressum" || r.URL.Path == "/mixer" || r.URL.Path == "/anbieter" {
			// Impressum bis 4000 Zeichen, URL-kodiert bis zu zwölf Bytes je
			// Zeichen; Konfiguration einer Ausgangsverbindung des Mixers bis 8 KiB, URL-kodiert bis 24 KiB.
			grenze = maxImpressumForm
		}
		r.Body = http.MaxBytesReader(w, r.Body, grenze)
	default:
		w.Header().Set("Allow", "GET, HEAD, POST")
		http.Error(w, "Methode nicht erlaubt", http.StatusMethodNotAllowed)
		return
	}
	rs := &reqState{}
	defer rs.release()
	s.mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), reqKey{}, rs)))
}

// reqState hält die während einer Anfrage gesperrten Sitzungen.
type reqState struct{ locked []*Sitzung }

type reqKey struct{}

func (rs *reqState) lock(ss *Sitzung) {
	for _, x := range rs.locked {
		if x == ss {
			return
		}
	}
	ss.mu.Lock()
	rs.locked = append(rs.locked, ss)
}

func (rs *reqState) release() {
	for _, x := range rs.locked {
		x.mu.Unlock()
	}
	rs.locked = nil
}

// sameOrigin verlangt bei Zustandsänderungen den eigenen Origin (SPEC.md 7.4).
func (s *Server) sameOrigin(r *http.Request) bool {
	if sf := r.Header.Get("Sec-Fetch-Site"); sf != "" && sf != "same-origin" {
		return false
	}
	return r.Header.Get("Origin") == s.origin
}

// form liest ein Formular streng: nur erlaubte Felder, jedes höchstens einmal.
func form(r *http.Request, allowed ...string) (map[string]string, error) {
	b, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, errors.New("Formular zu groß")
	}
	vals, err := url.ParseQuery(string(b))
	if err != nil {
		return nil, errors.New("Formular unlesbar")
	}
	out := map[string]string{}
	for k, v := range vals {
		ok := false
		for _, a := range allowed {
			ok = ok || a == k
		}
		if !ok || len(v) != 1 {
			return nil, errors.New("Formular enthält unerwartete Felder")
		}
		out[k] = v[0]
	}
	return out, nil
}

// clientIP liest die von Caddy gesetzte Adresse.
func clientIP(r *http.Request) netip.Addr {
	a, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get(ClientIPHeader)))
	if err != nil {
		return netip.Addr{}
	}
	return a.Unmap()
}

// sitzung liefert die gültige Sitzung des Requests (nil ohne). Weicht die
// Version des Zugangs ab (Passwort-/Faktoränderung, Notfallbefehl in einem
// anderen Prozess), ist die Sitzung ungültig.
func (s *Server) sitzung(r *http.Request) (*Sitzung, *konto.Credential) {
	c, err := r.Cookie(s.cookie)
	if err != nil {
		return nil, nil
	}
	ss := s.sz.hole(c.Value, !s.passiv(r))
	if ss == nil {
		return nil, nil
	}
	if rs, ok := r.Context().Value(reqKey{}).(*reqState); ok {
		rs.lock(ss)
	}
	cred, err := s.cfg.Store.ByID(r.Context(), ss.CredID)
	if err != nil || cred.Version != ss.Version {
		if err != nil && !errors.Is(err, konto.ErrNotFound) {
			s.dbFehler()
		}
		s.sz.loesche(ss)
		return nil, nil
	}
	return ss, cred
}

func (s *Server) setCookie(w http.ResponseWriter, tok string) {
	http.SetCookie(w, &http.Cookie{Name: s.cookie, Value: tok, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

func (s *Server) clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: s.cookie, Value: "", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
}

// checkCSRF vergleicht das Formularfeld mit dem Sitzungstoken.
func checkCSRF(ss *Sitzung, f map[string]string) bool {
	return ss != nil && subtle.ConstantTimeCompare([]byte(ss.CSRF), []byte(f["csrf"])) == 1
}

func (s *Server) dbFehler() {
	go s.melde("VERWALTUNG_DATENBANK_FEHLER")
}

// redirect leitet mit 303 auf einen festen eigenen Pfad weiter.
func redirect(w http.ResponseWriter, r *http.Request, path string) {
	http.Redirect(w, r, path, http.StatusSeeOther)
}

// writeJSON schreibt eine JSON-Antwort.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

type apiFehler struct {
	Code    string `json:"code"`
	Meldung string `json:"meldung"`
}

// retryText formuliert eine Wartezeit verständlich.
func retryText(d time.Duration) string {
	sec := int(d.Seconds() + 0.999)
	if sec <= 1 {
		return "einer Sekunde"
	}
	return fmt.Sprintf("%d Sekunden", sec)
}
