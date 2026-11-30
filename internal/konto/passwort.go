// Package konto verwaltet die Anmeldedaten eines Verwaltungszugangs (admin,
// mail oder vpn): Passwortprüfwerte mit Argon2id, TOTP nach RFC 6238 über
// github.com/pquerna/otp, Wiederherstellungscodes und den Speicher in einer
// eigenen SQLite-Datenbank je Zugang (SPEC.md 7.1–7.3, 21.1).
//
// Eigene Kryptografie gibt es hier nicht: Argon2id kommt aus
// golang.org/x/crypto/argon2, die TOTP-Codes aus pquerna/otp, die
// Verschlüsselung der TOTP-Seeds aus golang.org/x/crypto/chacha20poly1305.
package konto

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Grenzen für Passwörter (SPEC.md 7.1).
const (
	MinRunes = 20
	MaxBytes = 1024
)

// Argon2Params sind versionierte Parameter (SPEC.md 7.2). Ausgangsziel 64 MiB,
// drei Iterationen, Parallelität eins; Planungsuntergrenze 19 MiB, zwei
// Iterationen.
type Argon2Params struct {
	MemoryKiB uint32
	Time      uint32
	Threads   uint8
}

// Standardparameter für neue Prüfwerte.
var DefaultParams = Argon2Params{MemoryKiB: 64 * 1024, Time: 3, Threads: 1}

// minParams ist die Untergrenze, unter die gespeicherte Prüfwerte nicht fallen
// dürfen; schwächere Werte gelten als ungültig.
var minParams = Argon2Params{MemoryKiB: 19 * 1024, Time: 2, Threads: 1}

const (
	saltLen = 16
	keyLen  = 32
)

// Fehler der Passwortprüfung mit verständlicher Meldung.
var (
	ErrZuKurz      = errors.New("Das Passwort braucht mindestens 20 Zeichen.")
	ErrZuLang      = errors.New("Das Passwort ist länger als 1.024 Byte.")
	ErrKeinUTF8    = errors.New("Das Passwort enthält ungültige Zeichen.")
	ErrGleich      = errors.New("Das neue Passwort muss sich vom bisherigen unterscheiden.")
	ErrUngleich    = errors.New("Die beiden Eingaben des neuen Passworts stimmen nicht überein.")
	errBadVerifier = errors.New("Prüfwert unlesbar")
)

// CheckPolicy prüft ein neues Passwort: mindestens 20 Unicode-Codepoints,
// höchstens 1.024 UTF-8-Bytes, gültiges UTF-8. Keine Zeichenklassenregeln,
// kein Abschneiden.
func CheckPolicy(pw string) error {
	if len(pw) > MaxBytes {
		return ErrZuLang
	}
	if !utf8.ValidString(pw) {
		return ErrKeinUTF8
	}
	if utf8.RuneCountInString(pw) < MinRunes {
		return ErrZuKurz
	}
	return nil
}

// Hash erzeugt einen PHC-kodierten Argon2id-Prüfwert mit zufälligem Salt.
func Hash(pw string, p Argon2Params) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(pw), salt, p.Time, p.MemoryKiB, p.Threads, keyLen)
	enc := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, p.MemoryKiB, p.Time, p.Threads,
		enc.EncodeToString(salt), enc.EncodeToString(key)), nil
}

// DummyVerifier erzeugt einen Prüfwert mit den Parametern p, zu dem kein
// Passwort passt (zufälliges Salt und zufälliger Schlüssel). Die Prüfung
// unbekannter Benutzernamen kostet damit gleich viel wie eine echte, ohne
// dass beim Start Argon2 gerechnet werden muss.
func DummyVerifier(p Argon2Params) (string, error) {
	salt := make([]byte, saltLen)
	key := make([]byte, keyLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	if _, err := rand.Read(key); err != nil {
		return "", err
	}
	enc := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, p.MemoryKiB, p.Time, p.Threads,
		enc.EncodeToString(salt), enc.EncodeToString(key)), nil
}

// Verify prüft pw gegen einen Prüfwert in konstanter Zeit.
func Verify(pw, verifier string) (bool, error) {
	p, salt, key, err := parseVerifier(verifier)
	if err != nil {
		return false, err
	}
	if len(pw) > MaxBytes {
		// Übergroße Eingaben werden nicht gehasht; das Ergebnis ist immer falsch.
		return false, nil
	}
	got := argon2.IDKey([]byte(pw), salt, p.Time, p.MemoryKiB, p.Threads, uint32(len(key)))
	return subtle.ConstantTimeCompare(got, key) == 1, nil
}

// ParamsOf liefert die Parameter eines Prüfwerts (für Anzeige und Messung).
func ParamsOf(verifier string) (Argon2Params, error) {
	p, _, _, err := parseVerifier(verifier)
	return p, err
}

func parseVerifier(v string) (Argon2Params, []byte, []byte, error) {
	var p Argon2Params
	parts := strings.Split(v, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v="+strconv.Itoa(argon2.Version) {
		return p, nil, nil, errBadVerifier
	}
	for _, kv := range strings.Split(parts[3], ",") {
		k, val, ok := strings.Cut(kv, "=")
		n, err := strconv.ParseUint(val, 10, 32)
		if !ok || err != nil {
			return p, nil, nil, errBadVerifier
		}
		switch k {
		case "m":
			p.MemoryKiB = uint32(n)
		case "t":
			p.Time = uint32(n)
		case "p":
			if n > 255 {
				return p, nil, nil, errBadVerifier
			}
			p.Threads = uint8(n)
		default:
			return p, nil, nil, errBadVerifier
		}
	}
	// Schutz vor manipulierten oder zu schwachen Prüfwerten und vor
	// übermäßigem Aufwand: feste Ober- und Untergrenzen.
	if p.MemoryKiB < minParams.MemoryKiB || p.Time < minParams.Time || p.Threads < 1 ||
		p.MemoryKiB > 256*1024 || p.Time > 10 || p.Threads > 4 {
		return p, nil, nil, errBadVerifier
	}
	enc := base64.RawStdEncoding
	salt, err1 := enc.DecodeString(parts[4])
	key, err2 := enc.DecodeString(parts[5])
	if err1 != nil || err2 != nil || len(salt) < 8 || len(key) < 16 || len(key) > 64 {
		return p, nil, nil, errBadVerifier
	}
	return p, salt, key, nil
}

// pwAlphabet enthält keine leicht verwechselbaren Zeichen (0/O, 1/l/I).
const pwAlphabet = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// GeneratePassword erzeugt ein Initialpasswort aus dem kryptografisch sicheren
// Zufallsgenerator: 32 Zufallszeichen aus 56 Zeichen (etwa 186 Bit) in
// Vierergruppen mit Bindestrichen, insgesamt 39 Zeichen (SPEC.md 7.1).
func GeneratePassword() (string, error) {
	var b strings.Builder
	max := big.NewInt(int64(len(pwAlphabet)))
	for i := 0; i < 32; i++ {
		if i > 0 && i%4 == 0 {
			b.WriteByte('-')
		}
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b.WriteByte(pwAlphabet[n.Int64()])
	}
	return b.String(), nil
}
