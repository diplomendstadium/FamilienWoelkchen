package verwaltung

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"sync"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/konto"
)

// Stufe einer Sitzung. Nur „voll“ erlaubt Verwaltungsaktionen; die übrigen
// Stufen sind auf ihren Einrichtungs- oder Anmeldeschritt beschränkt
// (SPEC.md 7.1: ein abgebrochener Ablauf hinterlässt keine vollwertige Sitzung).
type Stufe int

const (
	StufeFaktor   Stufe = iota + 1 // Passwort geprüft, zweiter Faktor fehlt
	StufePasswort                  // Erstwechsel des Passworts ausstehend
	StufeTOTP                      // TOTP-Einrichtung ausstehend
	StufeVoll                      // vollständig angemeldet
)

func (s Stufe) String() string {
	switch s {
	case StufeFaktor:
		return "faktor"
	case StufePasswort:
		return "passwort"
	case StufeTOTP:
		return "faktor-einrichten"
	case StufeVoll:
		return "voll"
	}
	return "keine"
}

// Zeitgrenzen (SPEC.md 7.4).
const (
	IdleVoll        = 30 * time.Minute
	AbsolutMax      = 8 * time.Hour
	IdleZwischen    = 10 * time.Minute // Anmelde- und Einrichtungsstufen
	FrischDauer     = 5 * time.Minute
	maxSitzungen    = 32
	tokenBytes      = 32 // 256 Bit
	csrfBytes       = 32
	cookiePrefix    = "__Host-fw-"
	csrfCookieExtra = "-anmeldung"
)

// Sitzung lebt ausschließlich im RAM; serverseitig ist nur der Prüfwert des
// Tokens bekannt (Schlüssel der Tabelle).
type Sitzung struct {
	// mu serialisiert Anfragen derselben Sitzung (etwa Seite und QR-Bild).
	mu          sync.Mutex
	key         [32]byte
	CredID      int64
	Version     int64
	Stufe       Stufe
	CSRF        string
	Erstellt    time.Time
	Zuletzt     time.Time
	FrischBis   time.Time
	NeuerSeed   konto.Seed // ausstehende TOTP-Einrichtung oder -Ersetzung
	Ersetzen    bool       // NeuerSeed ersetzt einen aktiven Faktor
	SeedSeit    time.Time  // Beginn des Ersetzens
	CodesZeigen []string   // einmalige Anzeige der Wiederherstellungscodes
	Hinweis     string     // einmalige Statusmeldung
	Zurueck     string     // Seite, auf die die Passwortbestätigung zurückführt
}

type sitzungen struct {
	mu  sync.Mutex
	m   map[[32]byte]*Sitzung
	now func() time.Time
}

func newSitzungen(now func() time.Time) *sitzungen {
	return &sitzungen{m: map[[32]byte]*Sitzung{}, now: now}
}

func randToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // ohne Zufall keine sichere Sitzung
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func tokenKey(tok string) [32]byte { return sha256.Sum256([]byte(tok)) }

// neu legt eine Sitzung an und liefert das Token für das Cookie.
func (s *sitzungen) neu(credID, version int64, st Stufe) (string, *Sitzung) {
	tok := randToken(tokenBytes)
	now := s.now()
	ss := &Sitzung{key: tokenKey(tok), CredID: credID, Version: version, Stufe: st, CSRF: randToken(csrfBytes), Erstellt: now, Zuletzt: now}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gcLocked(now)
	if len(s.m) >= maxSitzungen {
		var oldest *Sitzung
		for _, v := range s.m {
			if oldest == nil || v.Zuletzt.Before(oldest.Zuletzt) {
				oldest = v
			}
		}
		delete(s.m, oldest.key)
	}
	s.m[ss.key] = ss
	return tok, ss
}

// wechsel ersetzt eine Sitzung durch eine neue mit neuem Token
// (Sitzungswechsel nach Authentifizierung und Änderungen, SPEC.md 7.4).
func (s *sitzungen) wechsel(old *Sitzung, version int64, st Stufe) (string, *Sitzung) {
	tok, ns := s.neu(old.CredID, version, st)
	s.mu.Lock()
	delete(s.m, old.key)
	ns.Erstellt = old.Erstellt
	if st == StufeVoll && old.Stufe == StufeVoll {
		ns.FrischBis = old.FrischBis
	}
	ns.CodesZeigen = old.CodesZeigen
	ns.Zurueck = old.Zurueck
	s.mu.Unlock()
	return tok, ns
}

// hole liefert die gültige Sitzung zum Token; aktiv vermerkt die Aktivität.
func (s *sitzungen) hole(tok string, aktiv bool) *Sitzung {
	if tok == "" || len(tok) > 64 {
		return nil
	}
	k := tokenKey(tok)
	s.mu.Lock()
	defer s.mu.Unlock()
	ss := s.m[k]
	if ss == nil {
		return nil
	}
	now := s.now()
	if abgelaufen(ss, now) {
		delete(s.m, k)
		return nil
	}
	if aktiv {
		ss.Zuletzt = now
	}
	return ss
}

func abgelaufen(ss *Sitzung, now time.Time) bool {
	idle := IdleVoll
	if ss.Stufe != StufeVoll {
		idle = IdleZwischen
	}
	return now.Sub(ss.Zuletzt) > idle || now.Sub(ss.Erstellt) > AbsolutMax
}

func (s *sitzungen) loesche(ss *Sitzung) {
	s.mu.Lock()
	delete(s.m, ss.key)
	s.mu.Unlock()
}

// loescheAndere beendet alle anderen Sitzungen des Zugangs.
func (s *sitzungen) loescheAndere(keep *Sitzung) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.m {
		if v != keep && v.CredID == keep.CredID {
			delete(s.m, k)
		}
	}
}

func (s *sitzungen) gcLocked(now time.Time) {
	for k, v := range s.m {
		if abgelaufen(v, now) {
			delete(s.m, k)
		}
	}
}

// anzahl liefert die Zahl gültiger Sitzungen (Tests).
func (s *sitzungen) anzahl() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gcLocked(s.now())
	return len(s.m)
}
