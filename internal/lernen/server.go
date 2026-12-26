package lernen

// Weboberfläche und JSON-Schnittstelle der Lernspiele (SPEC.md 10.5).
//
// Schutzschichten: nur der eigene Hostname; strenge Content-Security-Policy
// mit Hashes der eingebetteten Skripte und Stile; Änderungen nur per POST mit
// JSON (Content-Type application/json), passender Origin und Cookie mit
// SameSite=Strict; Körper höchstens 4 KiB, streng geprüft (keine
// unbekannten, fehlenden oder doppelten Felder); Grenzen je Quelladresse,
// je Konto und dienstweit; Passwortberechnung höchstens einmal gleichzeitig
// im ganzen System.

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/konto"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
)

// ClientIPHeader setzt Caddy auf die Clientadresse (wie bei der Verwaltung).
const ClientIPHeader = "X-FW-Client-IP"

// CookieName ist das Sitzungscookie (Präfix __Host-: nur HTTPS, eigener Host, Pfad /).
const CookieName = "__Host-fw-lernen"

const maxKoerper = 4 << 10

// Konfig sind die Einstellungen des Webdienstes.
type Konfig struct {
	Hauptdomain string
	Argon2      konto.Argon2Params
	// Argon2Lock ist die systemweite Sperrdatei der Passwortberechnung ("" im Test).
	Argon2Lock string
	Logf       func(string, ...any)
	Now        func() time.Time
}

// Server ist der Webdienst.
type Server struct {
	cfg   Konfig
	host  string
	st    *Store
	sz    *Sitzungen
	gate  *gate
	dummy string
	// Grenzen
	quelleAnmeldung *Begrenzer // Passwortvorgänge je Quelladresse
	kontoFehler     *Begrenzer // Fehlversuche je Konto (Grundform)
	dienstAnmeldung *Begrenzer // Passwortvorgänge dienstweit
	quelleAnfragen  *Begrenzer // alle API-Anfragen je Quelladresse
	kontoAntworten  *Begrenzer // Antworten je Konto
	seiten          map[string]seite
	// Bestenlisten werden kurz zwischengespeichert.
	blMu    sync.Mutex
	blCache map[string]blEintrag
}

type blEintrag struct {
	zeit  time.Time
	liste []Eintrag
}

type seite struct {
	typ, csp string
	inhalt   []byte
	cache    string
}

// NeuerServer erzeugt den Webdienst.
func NeuerServer(cfg Konfig, st *Store) (*Server, error) {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Logf == nil {
		cfg.Logf = func(string, ...any) {}
	}
	cfg.Hauptdomain = strings.ToLower(cfg.Hauptdomain)
	s := &Server{
		cfg: cfg, host: Unterdomain + "." + cfg.Hauptdomain, st: st,
		sz:              NeueSitzungen(cfg.Now),
		gate:            newGate(cfg.Argon2Lock),
		quelleAnmeldung: NeuerBegrenzer(Rate{JeSekunde: 1, Vorrat: 60}, 10000, cfg.Now),
		kontoFehler:     NeuerBegrenzer(Rate{JeSekunde: 1.0 / 30, Vorrat: 10}, 10000, cfg.Now),
		dienstAnmeldung: NeuerBegrenzer(Rate{JeSekunde: 2, Vorrat: 40}, 1, cfg.Now),
		quelleAnfragen:  NeuerBegrenzer(Rate{JeSekunde: 60, Vorrat: 300}, 10000, cfg.Now),
		kontoAntworten:  NeuerBegrenzer(Rate{JeSekunde: 2, Vorrat: 30}, 10000, cfg.Now),
		blCache:         map[string]blEintrag{},
	}
	d, err := konto.DummyVerifier(cfg.Argon2)
	if err != nil {
		return nil, err
	}
	s.dummy = d
	if s.seiten, err = seitenBauen(cfg.Hauptdomain); err != nil {
		return nil, err
	}
	return s, nil
}

// Sitzungen liefert die Sitzungstabelle (Adminoperationen beenden Sitzungen).
func (s *Server) Sitzungen() *Sitzungen { return s.sz }

// HTTPServer erzeugt einen http.Server mit festen Grenzen.
func (s *Server) HTTPServer() *http.Server {
	return &http.Server{
		Handler: http.HandlerFunc(s.serve), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 20 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10,
		ErrorLog: log.New(io.Discard, "", 0),
	}
}

// Bedienen bedient ln, bis ctx endet.
func (s *Server) Bedienen(ctx context.Context, ln net.Listener) error {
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

// CSP der API-Antworten und Fehlerseiten.
const cspLeer = "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), interest-cohort=()")
	h.Set("Content-Security-Policy", cspLeer)
	host := strings.ToLower(r.Host)
	if hh, _, err := net.SplitHostPort(host); err == nil {
		host = hh
	}
	if host != s.host {
		http.Error(w, "Unbekannter Host", http.StatusMisdirectedRequest)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		s.api(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		h.Set("Allow", "GET, HEAD")
		http.Error(w, "Methode nicht erlaubt", http.StatusMethodNotAllowed)
		return
	}
	p, ok := s.seiten[r.URL.Path]
	if !ok {
		http.Error(w, "Nicht gefunden", http.StatusNotFound)
		return
	}
	h.Set("Content-Type", p.typ)
	h.Set("Cache-Control", p.cache)
	if p.csp != "" {
		h.Set("Content-Security-Policy", p.csp)
	}
	if r.Method == http.MethodHead {
		return
	}
	w.Write(p.inhalt)
}

// --- Content-Security-Policy ---------------------------------------------

var (
	skriptMuster = regexp.MustCompile(`(?s)<script>(.*?)</script>`)
	stilMuster   = regexp.MustCompile(`(?s)<style>(.*?)</style>`)
)

func hashListe(m *regexp.Regexp, html []byte) string {
	var l []string
	for _, t := range m.FindAllSubmatch(html, -1) {
		sum := sha256.Sum256(t[1])
		l = append(l, "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'")
	}
	return strings.Join(l, " ")
}

// cspFuer erlaubt genau die eingebetteten Skripte und Stile der Seite.
func cspFuer(html []byte) string {
	skripte, stile := hashListe(skriptMuster, html), hashListe(stilMuster, html)
	if skripte == "" {
		skripte = "'none'"
	}
	if stile == "" {
		stile = "'none'"
	}
	return "default-src 'none'; script-src " + skripte + "; style-src 'self' " + stile +
		"; img-src 'self' data:; font-src data:; connect-src 'self'; manifest-src 'self'; worker-src 'self'" +
		"; frame-ancestors 'none'; base-uri 'none'; form-action 'none'; object-src 'none'" +
		"; require-trusted-types-for 'script'; trusted-types fw-lernen"
}

// --- JSON-Schnittstelle --------------------------------------------------

type apiFehler struct {
	status  int
	meldung string
}

func (e apiFehler) Error() string { return e.meldung }

var (
	errNichtAngemeldet = apiFehler{http.StatusUnauthorized, "Du bist nicht (mehr) angemeldet. Bitte melde dich neu an."}
	errZuSchnell       = apiFehler{http.StatusTooManyRequests, "Das ging zu schnell. Warte kurz und versuche es dann noch einmal."}
	errAusgelastet     = apiFehler{http.StatusServiceUnavailable, "Gerade melden sich viele gleichzeitig an. Bitte versuche es in ein paar Sekunden noch einmal."}
	errAnmeldung       = apiFehler{http.StatusUnauthorized, "Name oder Passwort stimmen nicht."}
	errAnfrage         = apiFehler{http.StatusBadRequest, "Die Anfrage ist ungültig. Lade die Seite bitte neu."}
	errIntern          = apiFehler{http.StatusInternalServerError, "Da ist auf dem Server etwas schiefgegangen. Bitte versuche es später noch einmal."}
)

func schreibeJSON(w http.ResponseWriter, status int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		status, b = http.StatusInternalServerError, []byte(`{"fehler":"Antwort nicht darstellbar"}`)
	}
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	w.Write(b)
}

func (s *Server) fehler(w http.ResponseWriter, err error) {
	var a apiFehler
	switch {
	case errors.As(err, &a):
	case errors.Is(err, ErrCode), errors.Is(err, ErrNameVergeben), errors.Is(err, ErrNameLaenge), errors.Is(err, ErrNameZeichen),
		errors.Is(err, ErrNameForm), errors.Is(err, ErrNameGesperrt), errors.Is(err, errPasswortLaenge), errors.Is(err, errPasswortZeichen):
		a = apiFehler{http.StatusBadRequest, err.Error()}
	case errors.Is(err, ErrVoll):
		a = apiFehler{http.StatusServiceUnavailable, err.Error()}
	case errors.Is(err, ErrTagesgrenze):
		a = apiFehler{http.StatusTooManyRequests, err.Error()}
	case errors.Is(err, ErrAufgabe):
		a = errAnfrage
	case errors.Is(err, ErrUnbekannt):
		a = errNichtAngemeldet
	case errors.Is(err, errBusy):
		a = errAusgelastet
	default:
		s.cfg.Logf("Lernspiele: interner Fehler: %v", err)
		a = errIntern
	}
	schreibeJSON(w, a.status, map[string]string{"fehler": a.meldung})
}

func clientIP(r *http.Request) netip.Addr {
	a, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get(ClientIPHeader)))
	if err != nil {
		return netip.Addr{}
	}
	return a.Unmap()
}

// lesen prüft Methode, Herkunft und Inhaltstyp und dekodiert den Körper streng.
func (s *Server) lesen(r *http.Request, v any) error {
	if r.Header.Get("Origin") != "https://"+s.host {
		return apiFehler{http.StatusForbidden, "Anfrage von fremder Seite abgelehnt."}
	}
	ct := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]))
	if ct != "application/json" {
		return errAnfrage
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, maxKoerper+1))
	if err != nil || len(b) > maxKoerper {
		return errAnfrage
	}
	if err := strictjson.Decode(b, maxKoerper, v); err != nil {
		return errAnfrage
	}
	return nil
}

// angemeldet liefert das aktive Konto der Sitzung.
func (s *Server) angemeldet(ctx context.Context, r *http.Request) (*Konto, error) {
	c, err := r.Cookie(CookieName)
	if err != nil {
		return nil, errNichtAngemeldet
	}
	id, version, ok := s.sz.Pruefen(c.Value)
	if !ok {
		return nil, errNichtAngemeldet
	}
	k, err := s.st.KontoNachID(ctx, id)
	if errors.Is(err, ErrUnbekannt) || (err == nil && (k.Version != version || k.Deaktiviert != nil)) {
		s.sz.Beenden(c.Value)
		return nil, errNichtAngemeldet
	}
	if err != nil {
		return nil, err
	}
	return k, nil
}

func setzeCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: token, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

func loescheCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: "", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
}

var (
	errPasswortLaenge  = errors.New("Das Passwort braucht 6 bis 128 Zeichen.")
	errPasswortZeichen = errors.New("Das Passwort enthält ungültige Zeichen.")
)

// PasswortPruefen prüft ein neues Passwort: 6 bis 128 Zeichen, keine
// Steuerzeichen, sonst keine Regeln (SPEC.md 10.5).
func PasswortPruefen(pw string) error {
	if !utf8.ValidString(pw) {
		return errPasswortZeichen
	}
	n := 0
	for _, r := range pw {
		if r < 0x20 || r == 0x7f {
			return errPasswortZeichen
		}
		n++
	}
	if n < PasswortMin || n > PasswortMax {
		return errPasswortLaenge
	}
	return nil
}

// passwortGrenzen prüft die Grenzen für einen Passwortvorgang. Der Versuch
// zählt für das Konto schon vor der Prüfung, sonst kämen viele gleichzeitige
// Versuche an der Grenze vorbei; wer nicht falsch lag, gibt ihn mit
// kontoFehler.Zurueck zurück.
func (s *Server) passwortGrenzen(r *http.Request, kontoSchluessel string) error {
	if !s.quelleAnmeldung.Erlauben(Quelle(clientIP(r))) {
		return errZuSchnell
	}
	if kontoSchluessel != "" && !s.kontoFehler.Erlauben(kontoSchluessel) {
		return apiFehler{http.StatusTooManyRequests, "Zu viele falsche Versuche für diesen Namen. Warte ein paar Minuten."}
	}
	if !s.dienstAnmeldung.Erlauben("") {
		s.kontoFehler.Zurueck(kontoSchluessel)
		return errAusgelastet
	}
	return nil
}

func (s *Server) hash(ctx context.Context, pw string) (string, error) {
	var h string
	var herr error
	if err := s.gate.do(ctx, func() { h, herr = konto.Hash(pw, s.cfg.Argon2) }); err != nil {
		return "", err
	}
	return h, herr
}

func (s *Server) verify(ctx context.Context, pw, pruefwert string) (bool, error) {
	var ok bool
	var verr error
	if err := s.gate.do(ctx, func() { ok, verr = konto.Verify(pw, pruefwert) }); err != nil {
		return false, err
	}
	return ok, verr
}

type antwortSitzung struct {
	Angemeldet bool   `json:"angemeldet"`
	Name       string `json:"name"`
}

func (s *Server) api(w http.ResponseWriter, r *http.Request) {
	if !s.quelleAnfragen.Erlauben(Quelle(clientIP(r))) {
		s.fehler(w, errZuSchnell)
		return
	}
	ctx := r.Context()
	weg := r.URL.Path
	get := r.Method == http.MethodGet
	post := r.Method == http.MethodPost
	var err error
	switch {
	case weg == "/api/sitzung" && get:
		k, e := s.angemeldet(ctx, r)
		if e != nil {
			schreibeJSON(w, http.StatusOK, antwortSitzung{})
			return
		}
		schreibeJSON(w, http.StatusOK, antwortSitzung{true, k.Name})
		return
	case weg == "/api/anmelden" && post:
		err = s.anmelden(w, r)
	case weg == "/api/abmelden" && post:
		var leer struct{}
		if err = s.lesen(r, &leer); err == nil {
			if c, e := r.Cookie(CookieName); e == nil {
				s.sz.Beenden(c.Value)
			}
			loescheCookie(w)
			schreibeJSON(w, http.StatusOK, antwortSitzung{})
		}
	case weg == "/api/konto" && post:
		err = s.kontoAnlegen(w, r)
	case weg == "/api/konto/loeschen" && post:
		err = s.kontoLoeschen(w, r)
	case weg == "/api/konto/passwort" && post:
		err = s.passwortAendern(w, r)
	case weg == "/api/einmaleins/stand" && get:
		err = s.mitKonto(w, r, func(k *Konto) (any, error) { return s.st.EEStand(ctx, k.ID) })
	case weg == "/api/erdkundig/stand" && get:
		err = s.mitKonto(w, r, func(k *Konto) (any, error) { return s.st.ErdStand(ctx, k.ID) })
	case weg == "/api/einmaleins/antwort" && post:
		err = s.eeAntwort(w, r)
	case weg == "/api/erdkundig/antwort" && post:
		err = s.erdAntwort(w, r)
	case (weg == "/api/einmaleins/bestenliste" || weg == "/api/erdkundig/bestenliste") && get:
		app := AppEinmaleins
		if strings.Contains(weg, AppErdkundig) {
			app = AppErdkundig
		}
		err = s.mitKonto(w, r, func(k *Konto) (any, error) { return s.bestenliste(ctx, app, k.ID) })
	default:
		err = apiFehler{http.StatusNotFound, "Unbekannte Schnittstelle."}
	}
	if err != nil {
		s.fehler(w, err)
	}
}

func (s *Server) mitKonto(w http.ResponseWriter, r *http.Request, fn func(*Konto) (any, error)) error {
	k, err := s.angemeldet(r.Context(), r)
	if err != nil {
		return err
	}
	v, err := fn(k)
	if err != nil {
		return err
	}
	schreibeJSON(w, http.StatusOK, v)
	return nil
}

type anfrageAnmelden struct {
	Name     string `json:"name"`
	Passwort string `json:"passwort"`
}

func (s *Server) anmelden(w http.ResponseWriter, r *http.Request) error {
	var a anfrageAnmelden
	if err := s.lesen(r, &a); err != nil {
		return err
	}
	name := NameBereinigen(a.Name)
	if utf8.RuneCountInString(name) > NameMax || len(a.Passwort) > 4*PasswortMax {
		return errAnmeldung
	}
	gf := Grundform(name)
	if err := s.passwortGrenzen(r, gf); err != nil {
		return err
	}
	ctx := r.Context()
	k, err := s.st.KontoNachName(ctx, name)
	pruefwert := s.dummy
	if err == nil {
		pruefwert = k.Pruefwert
	} else if !errors.Is(err, ErrUnbekannt) {
		s.kontoFehler.Zurueck(gf)
		return err
	}
	ok, err := s.verify(ctx, a.Passwort, pruefwert)
	if err != nil {
		s.kontoFehler.Zurueck(gf)
		return err
	}
	if !ok || k == nil {
		return errAnmeldung
	}
	s.kontoFehler.Zurueck(gf)
	// Selbst gelöscht: Eine Anmeldung innerhalb der Frist hebt das auf.
	if k.Deaktiviert != nil {
		if err := s.st.Reaktivieren(ctx, k.ID); err != nil {
			return err
		}
		if k, err = s.st.KontoNachID(ctx, k.ID); err != nil {
			return err
		}
		if k.Deaktiviert != nil {
			return errAnmeldung
		}
	}
	token, err := s.sz.Neu(k.ID, k.Version)
	if err != nil {
		return err
	}
	setzeCookie(w, token)
	s.bestenlisteVergessen()
	schreibeJSON(w, http.StatusOK, antwortSitzung{true, k.Name})
	return nil
}

type anfrageKonto struct {
	Name     string `json:"name"`
	Passwort string `json:"passwort"`
	Code     string `json:"code"`
}

func (s *Server) kontoAnlegen(w http.ResponseWriter, r *http.Request) error {
	var a anfrageKonto
	if err := s.lesen(r, &a); err != nil {
		return err
	}
	name := NameBereinigen(a.Name)
	if err := NamePruefen(name); err != nil {
		return err
	}
	if err := PasswortPruefen(a.Passwort); err != nil {
		return err
	}
	code := CodeNormalisieren(a.Code)
	if code == "" {
		return ErrCode
	}
	if err := s.passwortGrenzen(r, ""); err != nil {
		return err
	}
	ctx := r.Context()
	if frei, err := s.st.NameFrei(ctx, name); err != nil {
		return err
	} else if !frei {
		return ErrNameVergeben
	}
	if err := s.st.CodeVorpruefen(ctx, code); err != nil {
		return err
	}
	pw, err := s.hash(ctx, a.Passwort)
	if err != nil {
		return err
	}
	id, err := s.st.KontoAnlegen(ctx, name, pw, code)
	if err != nil {
		return err
	}
	token, err := s.sz.Neu(id, 1)
	if err != nil {
		return err
	}
	setzeCookie(w, token)
	schreibeJSON(w, http.StatusOK, antwortSitzung{true, name})
	return nil
}

type anfragePasswort struct {
	Passwort string `json:"passwort"`
}

func (s *Server) kontoLoeschen(w http.ResponseWriter, r *http.Request) error {
	var a anfragePasswort
	if err := s.lesen(r, &a); err != nil {
		return err
	}
	ctx := r.Context()
	k, err := s.angemeldet(ctx, r)
	if err != nil {
		return err
	}
	if err := s.passwortBestaetigen(r, k, a.Passwort); err != nil {
		return err
	}
	if err := s.st.Deaktivieren(ctx, k.ID); err != nil {
		return err
	}
	s.sz.KontoBeenden(k.ID)
	s.bestenlisteVergessen()
	loescheCookie(w)
	schreibeJSON(w, http.StatusOK, antwortSitzung{})
	return nil
}

func (s *Server) passwortBestaetigen(r *http.Request, k *Konto, pw string) error {
	if len(pw) > 4*PasswortMax {
		return apiFehler{http.StatusForbidden, "Das Passwort stimmt nicht."}
	}
	gf := Grundform(k.Name)
	if err := s.passwortGrenzen(r, gf); err != nil {
		return err
	}
	ok, err := s.verify(r.Context(), pw, k.Pruefwert)
	if err == nil && !ok {
		return apiFehler{http.StatusForbidden, "Das Passwort stimmt nicht."}
	}
	s.kontoFehler.Zurueck(gf)
	return err
}

type anfragePasswortNeu struct {
	Alt string `json:"alt"`
	Neu string `json:"neu"`
}

func (s *Server) passwortAendern(w http.ResponseWriter, r *http.Request) error {
	var a anfragePasswortNeu
	if err := s.lesen(r, &a); err != nil {
		return err
	}
	if err := PasswortPruefen(a.Neu); err != nil {
		return err
	}
	ctx := r.Context()
	k, err := s.angemeldet(ctx, r)
	if err != nil {
		return err
	}
	if err := s.passwortBestaetigen(r, k, a.Alt); err != nil {
		return err
	}
	pw, err := s.hash(ctx, a.Neu)
	if err != nil {
		return err
	}
	if err := s.st.PasswortSetzen(ctx, k.ID, pw); err != nil {
		return err
	}
	// Alle Sitzungen enden; diese bekommt sofort eine neue.
	s.sz.KontoBeenden(k.ID)
	token, err := s.sz.Neu(k.ID, k.Version+1)
	if err != nil {
		return err
	}
	setzeCookie(w, token)
	schreibeJSON(w, http.StatusOK, antwortSitzung{true, k.Name})
	return nil
}

type anfrageEE struct {
	Aufgabe string `json:"aufgabe"`
	Antwort int    `json:"antwort"`
}

type antwortEE struct {
	Stat    EEStat `json:"stat"`
	Richtig bool   `json:"richtig"`
	Heute   int    `json:"heute"`
}

func (s *Server) eeAntwort(w http.ResponseWriter, r *http.Request) error {
	var a anfrageEE
	if err := s.lesen(r, &a); err != nil {
		return err
	}
	if a.Antwort < 0 || a.Antwort > 9999 {
		return errAnfrage
	}
	ctx := r.Context()
	k, err := s.angemeldet(ctx, r)
	if err != nil {
		return err
	}
	if !s.kontoAntworten.Erlauben(kontoSchluessel(k.ID)) {
		return errZuSchnell
	}
	st, richtig, heute, err := s.st.EEAntwort(ctx, k.ID, a.Aufgabe, a.Antwort)
	if err != nil {
		return err
	}
	if heute == UebungstagMin {
		s.bestenlisteVergessen()
	}
	schreibeJSON(w, http.StatusOK, antwortEE{st, richtig, heute})
	return nil
}

type anfrageErd struct {
	Frage   string `json:"frage"`
	Richtig bool   `json:"richtig"`
}

func (s *Server) erdAntwort(w http.ResponseWriter, r *http.Request) error {
	var a anfrageErd
	if err := s.lesen(r, &a); err != nil {
		return err
	}
	ctx := r.Context()
	k, err := s.angemeldet(ctx, r)
	if err != nil {
		return err
	}
	if !s.kontoAntworten.Erlauben(kontoSchluessel(k.ID)) {
		return errZuSchnell
	}
	d, err := s.st.ErdAntwort(ctx, k.ID, a.Frage, a.Richtig)
	if err != nil {
		return err
	}
	if d.Tage[Tag(s.cfg.Now())] == UebungstagMin {
		s.bestenlisteVergessen()
	}
	schreibeJSON(w, http.StatusOK, d)
	return nil
}

func kontoSchluessel(id int64) string {
	b, _ := json.Marshal(id)
	return string(b)
}

// bestenliste liefert die Liste einer App; sie wird fünf Sekunden lang
// zwischengespeichert (und sofort neu berechnet, wenn ein Konto seinen
// Übungstag erreicht oder verschwindet) und nur das eigene Konto markiert.
func (s *Server) bestenliste(ctx context.Context, app string, eigenes int64) ([]Eintrag, error) {
	s.blMu.Lock()
	e, ok := s.blCache[app]
	s.blMu.Unlock()
	if !ok || s.cfg.Now().Sub(e.zeit) > 5*time.Second {
		l, err := s.st.Bestenliste(ctx, app, 0)
		if err != nil {
			return nil, err
		}
		// Zum Markieren braucht es den Namen des eigenen Kontos.
		e = blEintrag{s.cfg.Now(), l}
		s.blMu.Lock()
		s.blCache[app] = e
		s.blMu.Unlock()
	}
	k, err := s.st.KontoNachID(ctx, eigenes)
	if err != nil {
		return nil, err
	}
	out := make([]Eintrag, len(e.liste))
	copy(out, e.liste)
	for i := range out {
		out[i].Eigenes = out[i].Name == k.Name
	}
	return out, nil
}

// bestenlisteVergessen verwirft den Zwischenspeicher (nach Löschungen).
func (s *Server) bestenlisteVergessen() {
	s.blMu.Lock()
	s.blCache = map[string]blEintrag{}
	s.blMu.Unlock()
}
