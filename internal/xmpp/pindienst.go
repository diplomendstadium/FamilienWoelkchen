package xmpp

// PIN-Dienst (Konto fw-xmpppin, ohne Netz): die öffentliche Seite unter
// xmpp.HAUPTDOMAIN mit Anleitung und, solange eine PIN gilt, dem Formular
// zur Kontoerstellung. Er zählt Fehlversuche je Anschluss nur im
// Arbeitsspeicher (höchstens 3 je Stunde) und reicht alles Weitere an den
// Broker: Der prüft die PIN, zählt alle Fehlversuche und legt das Konto an.

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"html/template"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/erscheinungsbild"
)

//go:embed web
var webFS embed.FS

var seiteTmpl = erscheinungsbild.MitRegen(template.Must(template.ParseFS(webFS, "web/seite.html")))

// Grenzen des PIN-Dienstes.
const (
	// QuelleFehlStunde: Fehlversuche je Anschluss und Stunde.
	QuelleFehlStunde = 3
	maxQuellen       = 20000
	maxFormular      = 8 << 10
	// ClientIPHeader setzt Caddy auf die Adresse des Besuchers.
	ClientIPHeader = "X-FW-Client-IP"
)

// BrokerAufruf ruft eine Broker-Operation auf und dekodiert die Daten nach
// aus.
type BrokerAufruf func(ctx context.Context, op string, args, aus any) error

// PINStatus ist die Antwort von „xmpp.pin.status“.
type PINStatus struct {
	Offen       bool `json:"offen"`
	Foederation bool `json:"foederation"`
}

// PINAntwort ist die Antwort von „xmpp.pin.konto“: entweder ein Zugang oder
// ein Fehler mit Code.
type PINAntwort struct {
	Zugang *Zugang `json:"zugang,omitempty"`
	Code   string  `json:"code,omitempty"`
	Fehler string  `json:"fehler,omitempty"`
}

// PinDienst ist der HTTP-Dienst.
type PinDienst struct {
	Host   string
	Broker BrokerAufruf
	Jetzt  func() time.Time

	mu      sync.Mutex
	quellen map[netip.Prefix][]time.Time
	status  PINStatus
	stand   time.Time
}

// NeuerPinDienst legt den Dienst für domain an.
func NeuerPinDienst(domain string, broker BrokerAufruf) *PinDienst {
	return &PinDienst{Host: Host(domain), Broker: broker, Jetzt: time.Now, quellen: map[netip.Prefix][]time.Time{}}
}

// Bedienen bedient ln, bis ctx endet.
func (p *PinDienst) Bedienen(ctx context.Context, ln net.Listener) error {
	hs := &http.Server{Handler: p, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 20 * time.Second,
		WriteTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10,
		ErrorLog: log.New(io.Discard, "", 0)}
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

type seitenDaten struct {
	Host, Fehler, Name, Vorschlag    string
	Offen, Foederation               bool
	Zugang                           *Zugang
	OfflineTage, UploadTage, DateiMB int
}

const csp = "default-src 'none'; style-src 'self'; img-src data:; form-action 'self'; frame-ancestors 'none'; base-uri 'none'"

func (p *PinDienst) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), interest-cohort=()")
	h.Set("Content-Security-Policy", csp)
	h.Set("Cache-Control", "no-store")
	host := strings.ToLower(r.Host)
	if hh, _, err := net.SplitHostPort(host); err == nil {
		host = hh
	}
	if host != p.Host {
		http.Error(w, "Unbekannter Host", http.StatusMisdirectedRequest)
		return
	}
	switch {
	case r.URL.Path == "/" && (r.Method == http.MethodGet || r.Method == http.MethodHead):
		p.zeige(w, r, http.StatusOK, seitenDaten{})
	case r.URL.Path == "/konto" && r.Method == http.MethodPost:
		p.konto(w, r)
	case r.URL.Path == "/" || r.URL.Path == "/konto":
		h.Set("Allow", "GET, HEAD, POST")
		http.Error(w, "Methode nicht erlaubt", http.StatusMethodNotAllowed)
	default:
		http.Error(w, "Nicht gefunden", http.StatusNotFound)
	}
}

func (p *PinDienst) aktuellerStatus(ctx context.Context) PINStatus {
	p.mu.Lock()
	if time.Since(p.stand) < 20*time.Second {
		s := p.status
		p.mu.Unlock()
		return s
	}
	p.mu.Unlock()
	var s PINStatus
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := p.Broker(ctx, "xmpp.pin.status", nil, &s); err != nil {
		return PINStatus{Foederation: true}
	}
	p.mu.Lock()
	p.status, p.stand = s, time.Now()
	p.mu.Unlock()
	return s
}

func (p *PinDienst) zeige(w http.ResponseWriter, r *http.Request, status int, d seitenDaten) {
	s := p.aktuellerStatus(r.Context())
	d.Host, d.Offen, d.Foederation = p.Host, s.Offen, s.Foederation
	d.OfflineTage, d.UploadTage, d.DateiMB = OfflineTage, UploadTage, DateiMax/1_000_000
	if d.Zugang == nil && d.Offen {
		d.Vorschlag, _ = Vorschlag()
	}
	var buf bytes.Buffer
	if err := seiteTmpl.ExecuteTemplate(&buf, "seite", d); err != nil {
		http.Error(w, "Interner Fehler", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		w.Write(buf.Bytes())
	}
}

// quelle fasst IPv6-Adressen zu /64 zusammen.
func quelle(r *http.Request) netip.Prefix {
	a, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get(ClientIPHeader)))
	if err != nil {
		return netip.Prefix{}
	}
	a = a.Unmap()
	bits := 32
	if a.Is6() {
		bits = 64
	}
	pr, _ := a.Prefix(bits)
	return pr
}

// gesperrt meldet, ob die Quelle ihre Fehlversuche der letzten Stunde
// aufgebraucht hat.
func (p *PinDienst) gesperrt(q netip.Prefix) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.zaehlen(q) >= QuelleFehlStunde
}

// zaehlen entfernt Fehlversuche, die älter als eine Stunde sind (unter p.mu).
func (p *PinDienst) zaehlen(q netip.Prefix) int {
	grenze := p.Jetzt().Add(-time.Hour)
	l := slices.DeleteFunc(p.quellen[q], func(t time.Time) bool { return !t.After(grenze) })
	if len(l) == 0 {
		delete(p.quellen, q)
		return 0
	}
	p.quellen[q] = l
	return len(l)
}

// versuchBuchen zählt einen Versuch vor der Prüfung als Fehlversuch; ok ist
// false, wenn die Quelle ihre Versuche aufgebraucht hat. Prüfung und Zählung
// geschehen unter einer Sperre, sonst kämen gleichzeitige Anfragen durch.
func (p *PinDienst) versuchBuchen(q netip.Prefix) (gebucht time.Time, ok bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.zaehlen(q) >= QuelleFehlStunde {
		return time.Time{}, false
	}
	if len(p.quellen) >= maxQuellen {
		for k := range p.quellen {
			p.zaehlen(k)
		}
		if len(p.quellen) >= maxQuellen {
			// Voll: lieber alle vergessen als ohne Grenze wachsen; die
			// Grenze aller Quellen (Broker) gilt weiter.
			p.quellen = map[netip.Prefix][]time.Time{}
		}
	}
	gebucht = p.Jetzt()
	p.quellen[q] = append(p.quellen[q], gebucht)
	return gebucht, true
}

// versuchZurueck nimmt eine Buchung zurück, wenn die PIN nicht falsch war.
func (p *PinDienst) versuchZurueck(q netip.Prefix, gebucht time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if i := slices.Index(p.quellen[q], gebucht); i >= 0 {
		p.quellen[q] = slices.Delete(p.quellen[q], i, i+1)
	}
	if len(p.quellen[q]) == 0 {
		delete(p.quellen, q)
	}
}

func (p *PinDienst) konto(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != "https://"+p.Host {
		http.Error(w, "Anfrage von fremder Seite abgelehnt.", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxFormular)
	if err := r.ParseForm(); err != nil {
		p.zeige(w, r, http.StatusBadRequest, seitenDaten{Fehler: "Ungültige Eingabe."})
		return
	}
	pin, name := r.PostForm.Get("pin"), strings.TrimSpace(r.PostForm.Get("name"))
	pw, pw2 := r.PostForm.Get("passwort"), r.PostForm.Get("passwort2")
	d := seitenDaten{}
	if NameFormPruefen(name) == nil {
		d.Name = name
	}
	q := quelle(r)
	if !q.IsValid() {
		http.Error(w, "Anfrage ohne Absender", http.StatusBadRequest)
		return
	}
	zuViele := func() {
		d.Fehler = "Zu viele Fehlversuche von deinem Anschluss. Bitte in einer Stunde erneut versuchen."
		p.zeige(w, r, http.StatusTooManyRequests, d)
	}
	if p.gesperrt(q) {
		zuViele()
		return
	}
	if pw != pw2 {
		d.Fehler = "Die beiden Passwörter stimmen nicht überein."
		p.zeige(w, r, http.StatusBadRequest, d)
		return
	}
	if err := PasswortPruefen(pw); err != nil {
		d.Fehler = err.Error()
		p.zeige(w, r, http.StatusBadRequest, d)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	gebucht, ok := p.versuchBuchen(q)
	if !ok {
		zuViele()
		return
	}
	var a PINAntwort
	err := p.Broker(ctx, "xmpp.pin.konto", map[string]string{"pin": pin, "name": name, "passwort": pw}, &a)
	if err != nil || a.Code != CodePINFalsch {
		p.versuchZurueck(q, gebucht)
	}
	if err != nil {
		d.Fehler = "Der Server ist gerade nicht erreichbar. Bitte später erneut versuchen."
		p.zeige(w, r, http.StatusServiceUnavailable, d)
		return
	}
	if a.Zugang != nil {
		p.mu.Lock()
		p.stand = time.Time{}
		p.mu.Unlock()
		p.zeige(w, r, http.StatusOK, seitenDaten{Zugang: a.Zugang})
		return
	}
	d.Fehler = a.Fehler
	if d.Fehler == "" {
		d.Fehler = "Das hat nicht geklappt."
	}
	status := http.StatusBadRequest
	if a.Code == CodeAusgelastet {
		status = http.StatusTooManyRequests
	}
	p.zeige(w, r, status, d)
}

// String hält Passwörter aus Protokollen fern.
func (z Zugang) String() string { return z.Adresse }
