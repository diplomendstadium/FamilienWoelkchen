package mail

import (
	"errors"
	"strings"

	"golang.org/x/net/idna"
)

// Adresspolitik (SPEC.md 15.1, dokumentiert in README und Mailoberfläche):
//
//   - Domains werden mit IDNA 2008 (Lookup-Profil) in die ASCII-Form
//     gebracht und so gespeichert; angezeigt wird die Unicode-Form.
//   - Lokalteile sind ohne Unterscheidung von Groß- und Kleinschreibung:
//     „Anna@…“ und „anna@…“ sind derselbe Alias. Punkte und Plus-Anteile
//     bleiben Teil des Namens („a.b“, „a+b“ und „ab“ sind verschiedene
//     Aliase); es gibt keine Gmail-artige Normalisierung.
//   - Lokalteile bestehen aus ASCII (Dot-Atom nach RFC 5322). Adressen mit
//     Unicode im Lokalteil (SMTPUTF8) werden während SMTP abgelehnt, nie still
//     verändert, solange ihre Unterstützung nicht nachgewiesen ist.

// Reserviert sind postmaster@ und abuse@ jeder Maildomain.
var Reserviert = map[string]bool{"postmaster": true, "abuse": true}

var (
	ErrDomain    = errors.New("Keine gültige Domain.")
	ErrLokalteil = errors.New("Kein gültiger Name vor dem @ (erlaubt: Buchstaben a–z, Ziffern und . _ + -; nicht am Anfang oder Ende ein Punkt).")
)

var idnaProfil = idna.New(idna.MapForLookup(), idna.BidiRule(), idna.Transitional(false), idna.VerifyDNSLength(true), idna.StrictDomainName(true))

// NormDomain bringt eine Domain in die gespeicherte ASCII-Form.
func NormDomain(s string) (string, error) {
	s = strings.TrimSuffix(strings.TrimSpace(s), ".")
	if s == "" || len(s) > 253 {
		return "", ErrDomain
	}
	a, err := idnaProfil.ToASCII(s)
	if err != nil {
		return "", ErrDomain
	}
	a = strings.ToLower(a)
	if d, ok := domainSchluessel(a); !ok || d != a || strings.Contains(a, "_") {
		return "", ErrDomain
	}
	return a, nil
}

// DomainAnzeige liefert die Unicode-Form zur Anzeige.
func DomainAnzeige(a string) string {
	u, err := idna.ToUnicode(a)
	if err != nil {
		return a
	}
	return u
}

// atext sind die Zeichen eines Dot-Atoms (RFC 5322 3.2.3), ohne Punkt.
const atext = "abcdefghijklmnopqrstuvwxyz0123456789!#$%&'*+-/=?^_`{|}~"

// NormLokalteil prüft einen Lokalteil, wie er über SMTP ankommen kann, und
// liefert ihn klein geschrieben.
func NormLokalteil(s string) (string, error) {
	s = strings.ToLower(s)
	if s == "" || len(s) > 64 || s[0] == '.' || s[len(s)-1] == '.' || strings.Contains(s, "..") {
		return "", ErrLokalteil
	}
	for _, c := range s {
		if c != '.' && !strings.ContainsRune(atext, c) {
			return "", ErrLokalteil
		}
	}
	return s, nil
}

// NormLokalteilManuell ist die engere Regel für Aliase, die in der
// Oberfläche angelegt werden: a–z, 0–9 und . _ + -.
func NormLokalteilManuell(s string) (string, error) {
	l, err := NormLokalteil(strings.TrimSpace(s))
	if err != nil {
		return "", err
	}
	for _, c := range l {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.ContainsRune("._+-", c)) {
			return "", ErrLokalteil
		}
	}
	return l, nil
}

// TeileAdresse trennt eine Adresse am letzten @ und normalisiert beide Teile.
func TeileAdresse(a string) (lokal, domain string, err error) {
	i := strings.LastIndexByte(a, '@')
	if i <= 0 || i == len(a)-1 {
		return "", "", ErrLokalteil
	}
	if lokal, err = NormLokalteil(a[:i]); err != nil {
		return "", "", err
	}
	if domain, err = NormDomain(a[i+1:]); err != nil {
		return "", "", err
	}
	return lokal, domain, nil
}
