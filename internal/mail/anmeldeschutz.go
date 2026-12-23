package mail

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/schutz"
)

// Anmeldeschutz für IMAP und Mailversand (SPEC.md 7.5; Audit v2.3, M-4).
// Dovecot prüft die Passwörter beider Dienste und fragt hier vorher über seine
// Richtlinienschnittstelle (auth_policy); danach meldet es das Ergebnis. Nur
// Fehlversuche zählen: Ein Versuch wird vorab gebucht und nach Erfolg
// erstattet. Alles steht ausschließlich im Arbeitsspeicher.
const (
	// AnmeldeAdresse liegt auf Loopback; die Firewall lässt sie nicht nach außen.
	AnmeldeAdresse = "127.0.0.1:9054"
	// AnmeldeCredential ist der Name unter $CREDENTIALS_DIRECTORY,
	// AnmeldeSchluessel die Datei dazu (root, 0600).
	AnmeldeCredential = "anmeldeschutz"
	AnmeldeSchluessel = "/etc/familienwoelkchen/geheim/mail-anmeldeschutz.key"
	// AnmeldeDovecot enthält Dovecots Zugang dazu (root, 0600).
	AnmeldeDovecot = "/etc/dovecot/fw-anmeldeschutz.conf"
	AnmeldeKopf    = "X-FW-Anmeldeschutz"
)

// AnmeldeDovecotText ist Dovecots Zugang zum Anmeldeschutz. Der Prüfwert des
// Passworts (pwhash) geht nicht mit; der Zufallswert dafür ist deshalb fest.
func AnmeldeDovecotText(geheim string) []byte {
	return []byte("# FamilienWölkchen – Anmeldeschutz (SPEC.md 7.5). Erzeugt vom Installer.\n" +
		"auth_policy_server_url = http://" + AnmeldeAdresse + "/\n" +
		"auth_policy_server_api_header = " + AnmeldeKopf + ":" + geheim + "\n" +
		"auth_policy_hash_nonce = unbenutzt\n")
}

// AnmeldeGrenzen: Mailprogramme öffnen mehrere Verbindungen zugleich und
// wiederholen ein altes Passwort von selbst; der Vorrat ist deshalb größer als
// bei der Verwaltung, die Dauerrate gleich.
var AnmeldeGrenzen = schutz.Grenzen{SrcRate: 5.0 / 60, SrcBurst: 20, ServiceRate: 30.0 / 60, ServiceBurst: 60, ServiceInitial: 20}

const (
	bekanntDauer = 30 * time.Minute
	maxBekannt   = 1000
)

// bekannt ist ein Postfach, das sich von dieser Quelle eben erfolgreich
// angemeldet hat. Es behält ein eigenes Kontingent: Fremde Versuche an anderer
// Stelle sperren es nicht aus.
type bekannt struct {
	vorrat  float64
	stand   time.Time
	benutzt time.Time
}

// Anmeldeschutz ist die Schutzinstanz.
type Anmeldeschutz struct {
	lim    *schutz.Limiter
	geheim string
	sicht  func() *Sicht
	Jetzt  func() time.Time

	mu      sync.Mutex
	bekannt map[string]*bekannt
}

// NeuerAnmeldeschutz erzeugt die Schutzinstanz; tunnel sind die Netze der
// eigenen VPN-Geräte (eigenes Kontingent).
func NeuerAnmeldeschutz(tunnel []string, geheim string, sicht func() *Sicht) (*Anmeldeschutz, error) {
	if len(geheim) < 32 {
		return nil, errors.New("Schlüssel zu kurz")
	}
	var netze []netip.Prefix
	for _, t := range tunnel {
		p, err := netip.ParsePrefix(t)
		if err != nil {
			return nil, err
		}
		netze = append(netze, p)
	}
	return &Anmeldeschutz{lim: schutz.NewMit(netze, AnmeldeGrenzen), geheim: geheim, sicht: sicht, Jetzt: time.Now, bekannt: map[string]*bekannt{}}, nil
}

// konto liefert den Anmeldenamen, wenn es das Postfach gibt. Der Kontobackoff
// zählt nur vorhandene Postfächer; erfundene Namen begrenzen Quelle und Dienst.
func (a *Anmeldeschutz) konto(login string) string {
	login = strings.ToLower(login)
	if v := a.sicht(); v != nil {
		if _, ok := v.Postfaecher[login]; ok {
			return login
		}
	}
	return ""
}

func (a *Anmeldeschutz) schluessel(ip netip.Addr, konto string) string {
	_, p := a.lim.Classify(ip)
	return p.String() + " " + konto
}

// buche nimmt einen Versuch aus dem Vorrat eines bekannten Postfachs; ist es
// nicht bekannt, meldet es das.
func (a *Anmeldeschutz) buche(k string) (ok, istBekannt bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.Jetzt()
	b := a.bekannt[k]
	if b == nil || now.Sub(b.benutzt) > bekanntDauer {
		delete(a.bekannt, k)
		return false, false
	}
	b.vorrat = min(AnmeldeGrenzen.SrcBurst, b.vorrat+now.Sub(b.stand).Seconds()*AnmeldeGrenzen.SrcRate)
	b.stand = now
	if b.vorrat < 1 {
		return false, true
	}
	b.vorrat--
	return true, true
}

func (a *Anmeldeschutz) erfolg(k string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.Jetzt()
	if b := a.bekannt[k]; b != nil {
		b.vorrat = min(AnmeldeGrenzen.SrcBurst, b.vorrat+1)
		b.benutzt = now
		return
	}
	if len(a.bekannt) >= maxBekannt {
		for x, b := range a.bekannt {
			if now.Sub(b.benutzt) > bekanntDauer {
				delete(a.bekannt, x)
			}
		}
		if len(a.bekannt) >= maxBekannt {
			return
		}
	}
	a.bekannt[k] = &bekannt{vorrat: AnmeldeGrenzen.SrcBurst, stand: now, benutzt: now}
}

// Erlauben entscheidet vor der Passwortprüfung.
func (a *Anmeldeschutz) Erlauben(ip netip.Addr, login string) bool {
	konto := a.konto(login)
	if konto != "" {
		if ok, war := a.buche(a.schluessel(ip, konto)); war {
			return ok
		}
	}
	return a.lim.Allow(ip, konto).OK
}

// Ergebnis meldet den Ausgang eines erlaubten Versuchs. intern: Dovecot konnte
// nicht prüfen; das ist kein Fehlversuch.
func (a *Anmeldeschutz) Ergebnis(ip netip.Addr, login string, erfolg, intern bool) {
	konto := a.konto(login)
	k := a.schluessel(ip, konto)
	a.mu.Lock()
	_, war := a.bekannt[k]
	a.mu.Unlock()
	klasse, _ := a.lim.Classify(ip)
	switch {
	case erfolg && konto != "":
		if !war {
			a.lim.Erstatten(ip)
		}
		a.lim.Result(klasse, konto, true)
		a.erfolg(k)
	case erfolg || intern:
		if !war {
			a.lim.Erstatten(ip)
		}
	case konto != "" && !war:
		a.lim.Result(klasse, konto, false)
	}
}

// Dovecots Antwortfelder: status 0 erlaubt, -1 lehnt ab; msg zeigt manches
// Mailprogramm an.
type anmeldeAntwort struct {
	Status int    `json:"status"`
	Msg    string `json:"msg"`
}

func (a *Anmeldeschutz) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.URL.Path != "/" ||
		subtle.ConstantTimeCompare([]byte(r.Header.Get(AnmeldeKopf)), []byte(a.geheim)) != 1 {
		http.Error(w, "nicht erlaubt", http.StatusForbidden)
		return
	}
	var q struct {
		Login    string `json:"login"`
		Remote   string `json:"remote"`
		FailType string `json:"fail_type"`
		Success  bool   `json:"success"`
		Reject   bool   `json:"policy_reject"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&q); err != nil {
		http.Error(w, "ungültig", http.StatusBadRequest)
		return
	}
	ip, _ := netip.ParseAddr(q.Remote) // ungültig zählt als eine gemeinsame Quelle
	if !ip.IsValid() {
		ip = netip.IPv4Unspecified()
	}
	antwort := anmeldeAntwort{}
	switch r.URL.Query().Get("command") {
	case "allow":
		if !a.Erlauben(ip, q.Login) {
			antwort = anmeldeAntwort{Status: -1, Msg: "Zu viele Fehlversuche. Bitte kurz warten."}
		}
	case "report":
		if !q.Reject {
			a.Ergebnis(ip, q.Login, q.Success, q.FailType == "internal")
		}
	default:
		http.Error(w, "ungültig", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(antwort)
}

// Bedienen beantwortet Dovecots Anfragen bis zum Ende von ctx.
func (a *Anmeldeschutz) Bedienen(ctx context.Context, l net.Listener) error {
	s := &http.Server{Handler: a, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 10 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 16 << 10}
	go func() {
		<-ctx.Done()
		s.Close()
	}()
	return s.Serve(l)
}
