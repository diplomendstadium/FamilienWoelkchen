package xmpp

import (
	"errors"
	"strings"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/lernen"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/testadressen"
)

// Grenzen eines Kontonamens (Teil vor dem @).
const (
	NameMin = 3
	NameMax = 20
	// PasswortMin gilt für selbst gewählte Passwörter.
	PasswortMin = 12
	PasswortMax = 200
)

// Fehler bei der Namenswahl.
var (
	ErrNameForm      = errors.New("Der Name darf nur a–z, 0–9, Punkt, Binde- und Unterstrich enthalten, muss 3 bis 20 Zeichen lang sein, einen Buchstaben enthalten und mit Buchstabe oder Ziffer beginnen und enden.")
	ErrNameReserv    = errors.New("Dieser Name ist reserviert.")
	ErrNameGesperrt  = errors.New("Dieser Name ist nicht erlaubt.")
	ErrNameVergeben  = errors.New("Dieser Name ist schon vergeben (auch in ähnlicher Schreibweise).")
	ErrPasswortKurz  = errors.New("Das Passwort muss mindestens 12 Zeichen lang sein.")
	ErrPasswortLang  = errors.New("Das Passwort ist zu lang.")
	ErrPasswortZeich = errors.New("Das Passwort enthält ein unzulässiges Zeichen.")
)

// reserviert sind Namen, die niemand bekommt (Betrieb und Verwechslung).
var reserviert = map[string]bool{
	"admin": true, "administrator": true, "root": true, "hausmeister": true, "postmaster": true, "abuse": true,
	"webmaster": true, "hostmaster": true, "support": true, "info": true, "xmpp": true, "gruppen": true,
	"upload": true, "server": true, "system": true, "prosody": true, "familienwoelkchen": true, "noreply": true,
	"no-reply": true, "security": true, "sicherheit": true, "betreiber": true, "operator": true, "hilfe": true,
}

// NameFormPruefen prüft nur Zeichen und Länge (auch für gewürfelte Namen).
func NameFormPruefen(name string) error {
	if len(name) < NameMin || len(name) > NameMax {
		return ErrNameForm
	}
	buchstabe := false
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c >= 'a' && c <= 'z':
			buchstabe = true
		case c >= '0' && c <= '9':
		case c == '.' || c == '-' || c == '_':
			if i == 0 || i == len(name)-1 || strings.ContainsRune(".-_", rune(name[i-1])) {
				return ErrNameForm
			}
		default:
			return ErrNameForm
		}
	}
	if !buchstabe {
		return ErrNameForm
	}
	return nil
}

// NamePruefen prüft einen gewünschten Namen auf Form, reservierte und
// gesperrte Wörter. Ob er (auch in ähnlicher Schreibweise) vergeben ist,
// prüft das Register mit Grundform.
func NamePruefen(name string) error {
	if err := NameFormPruefen(name); err != nil {
		return err
	}
	if reserviert[name] || reserviert[Grundform(name)] {
		return ErrNameReserv
	}
	if lernen.Gesperrt(name) {
		return ErrNameGesperrt
	}
	return nil
}

// Grundform ist die Vergleichsform: wie bei den Lernspielen, zusätzlich ohne
// Punkte (anna.schmidt und annaschmidt gelten als derselbe Name).
func Grundform(name string) string {
	return strings.ReplaceAll(lernen.Grundform(name), ".", "")
}

// PasswortPruefen prüft ein selbst gewähltes Passwort.
func PasswortPruefen(pw string) error {
	if len([]rune(pw)) < PasswortMin {
		return ErrPasswortKurz
	}
	if len(pw) > PasswortMax {
		return ErrPasswortLang
	}
	for _, r := range pw {
		if r < 0x20 || r == 0x7f || r == 0xfffd {
			return ErrPasswortZeich
		}
	}
	return nil
}

// Vorschlag würfelt ein Passwort aus 5 Wörtern.
func Vorschlag() (string, error) { return testadressen.Passphrase() }

// NeuerName würfelt einen Namen, dessen Grundform noch frei ist.
func NeuerName(belegt func(grundform string) bool) (string, error) {
	for i := 0; i < 200; i++ {
		n, err := testadressen.Lokalteil()
		if err != nil {
			return "", err
		}
		if NamePruefen(n) != nil || belegt(Grundform(n)) {
			continue
		}
		return n, nil
	}
	return "", errors.New("kein freier Name gefunden")
}
