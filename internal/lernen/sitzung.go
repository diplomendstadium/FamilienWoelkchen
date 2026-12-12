package lernen

// Sitzungen und Grenzen der Lernspiele, nur im RAM (SPEC.md 10.5): Eine
// Anmeldung gilt zwölf Stunden ab der letzten Interaktion; ein Neustart
// beendet alle Sitzungen. Grenzen gelten großzügig je Quelladresse (eine
// Schulklasse teilt sich oft eine Adresse) und streng je Konto.

import (
	"container/list"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/netip"
	"sync"
	"time"
)

// Grenzen der Sitzungstabelle.
const (
	SitzungenMax      = 10000
	SitzungenJeKonto  = 10
	sitzungTokenBytes = 32
)

type sitzung struct {
	konto      int64
	version    int64
	zuletzt    time.Time
	schluessel [32]byte
	elem       *list.Element
}

// Sitzungen ist die Tabelle der Anmeldungen.
type Sitzungen struct {
	mu  sync.Mutex
	now func() time.Time
	m   map[[32]byte]*sitzung
	lru *list.List // vorne: zuletzt benutzt
}

// NeueSitzungen erzeugt eine leere Tabelle.
func NeueSitzungen(now func() time.Time) *Sitzungen {
	return &Sitzungen{now: now, m: map[[32]byte]*sitzung{}, lru: list.New()}
}

func tokenSchluessel(token string) ([32]byte, bool) {
	b, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(b) != sitzungTokenBytes {
		return [32]byte{}, false
	}
	return sha256.Sum256(b), true
}

// Neu legt eine Sitzung an und liefert das Token für das Cookie. Gespeichert
// wird nur sein Hash.
func (t *Sitzungen) Neu(konto, version int64) (string, error) {
	b := make([]byte, sitzungTokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	k := sha256.Sum256(b)
	t.mu.Lock()
	defer t.mu.Unlock()
	t.aufraeumen()
	// Je Konto höchstens SitzungenJeKonto; die älteste weicht.
	var eigene []*sitzung
	for e := t.lru.Back(); e != nil; e = e.Prev() {
		if s := e.Value.(*sitzung); s.konto == konto {
			eigene = append(eigene, s)
		}
	}
	for i := 0; len(eigene)-i >= SitzungenJeKonto; i++ {
		t.entfernen(eigene[i])
	}
	for len(t.m) >= SitzungenMax {
		t.entfernen(t.lru.Back().Value.(*sitzung))
	}
	s := &sitzung{konto: konto, version: version, zuletzt: t.now(), schluessel: k}
	s.elem = t.lru.PushFront(s)
	t.m[k] = s
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func (t *Sitzungen) entfernen(s *sitzung) {
	t.lru.Remove(s.elem)
	delete(t.m, s.schluessel)
}

// aufraeumen entfernt abgelaufene Sitzungen (vom Ende der LRU-Liste).
func (t *Sitzungen) aufraeumen() {
	grenze := t.now().Add(-SitzungLeerlauf)
	for e := t.lru.Back(); e != nil; e = t.lru.Back() {
		s := e.Value.(*sitzung)
		if s.zuletzt.After(grenze) {
			return
		}
		t.entfernen(s)
	}
}

// Pruefen liefert Konto und Version einer gültigen Sitzung und verlängert sie.
func (t *Sitzungen) Pruefen(token string) (konto, version int64, ok bool) {
	k, gut := tokenSchluessel(token)
	if !gut {
		return 0, 0, false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.aufraeumen()
	s := t.m[k]
	if s == nil {
		return 0, 0, false
	}
	s.zuletzt = t.now()
	t.lru.MoveToFront(s.elem)
	return s.konto, s.version, true
}

// Beenden entfernt eine Sitzung.
func (t *Sitzungen) Beenden(token string) {
	k, gut := tokenSchluessel(token)
	if !gut {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if s := t.m[k]; s != nil {
		t.entfernen(s)
	}
}

// KontoBeenden entfernt alle Sitzungen eines Kontos.
func (t *Sitzungen) KontoBeenden(konto int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, s := range t.m {
		if s.konto == konto {
			t.entfernen(s)
		}
	}
}

// Anzahl liefert die Zahl der Sitzungen (Tests, Status).
func (t *Sitzungen) Anzahl() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.aufraeumen()
	return len(t.m)
}

// --- Grenzen -------------------------------------------------------------

// Rate ist eine Grenze als Eimer: Rate je Sekunde und Vorrat.
type Rate struct{ JeSekunde, Vorrat float64 }

type eimer struct {
	schluessel string
	marken     float64
	zuletzt    time.Time
	elem       *list.Element
}

// Begrenzer hält Eimer je Schlüssel (höchstens max Einträge, LRU).
type Begrenzer struct {
	mu  sync.Mutex
	now func() time.Time
	r   Rate
	max int
	m   map[string]*eimer
	lru *list.List
}

// NeuerBegrenzer erzeugt einen Begrenzer.
func NeuerBegrenzer(r Rate, max int, now func() time.Time) *Begrenzer {
	return &Begrenzer{now: now, r: r, max: max, m: map[string]*eimer{}, lru: list.New()}
}

// Erlauben verbraucht eine Marke für schluessel.
func (b *Begrenzer) Erlauben(schluessel string) bool { return b.nehmen(schluessel, true) }

// Frei meldet, ob für schluessel eine Marke da ist, ohne sie zu verbrauchen
// (Fehlversuche verbraucht Erlauben erst nach der Prüfung).
func (b *Begrenzer) Frei(schluessel string) bool { return b.nehmen(schluessel, false) }

func (b *Begrenzer) nehmen(schluessel string, verbrauchen bool) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	e := b.m[schluessel]
	if e == nil {
		for len(b.m) >= b.max {
			alt := b.lru.Back().Value.(*eimer)
			b.lru.Remove(alt.elem)
			delete(b.m, alt.schluessel)
		}
		e = &eimer{schluessel: schluessel, marken: b.r.Vorrat, zuletzt: now}
		e.elem = b.lru.PushFront(e)
		b.m[schluessel] = e
	} else {
		b.lru.MoveToFront(e.elem)
	}
	if dt := now.Sub(e.zuletzt).Seconds(); dt > 0 {
		e.marken = min(b.r.Vorrat, e.marken+dt*b.r.JeSekunde)
	}
	e.zuletzt = now
	if e.marken < 1 {
		return false
	}
	if verbrauchen {
		e.marken--
	}
	return true
}

// Quelle fasst eine Adresse für Grenzen zusammen: IPv4 einzeln, IPv6 je /64.
func Quelle(a netip.Addr) string {
	a = a.Unmap()
	if !a.IsValid() {
		return "?"
	}
	if a.Is6() {
		p, _ := a.Prefix(64)
		return p.String()
	}
	return a.String()
}
