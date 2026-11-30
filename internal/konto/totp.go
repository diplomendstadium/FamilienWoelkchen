package konto

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"errors"
	"image/png"
	"strings"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"golang.org/x/crypto/chacha20poly1305"
)

// TOTP-Standard (SPEC.md 7.3): 30-Sekunden-Schritt, sechs Stellen, SHA-1 wie
// von KeePassXC und üblichen Authenticator-Apps erwartet, höchstens ein
// Zeitschritt Toleranz in beide Richtungen.
const (
	Period    = 30
	seedBytes = 20
	// skewHint ist der Bereich, in dem ein nicht akzeptierter Code noch als
	// Hinweis auf eine falsch gehende Geräteuhr erkannt wird (nie akzeptiert).
	skewHint = 10
)

var validateOpts = totp.ValidateOpts{Period: Period, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1}

// Seed ist ein neues TOTP-Geheimnis in Base32 (ohne Auffüllzeichen).
type Seed string

// NewSeed erzeugt ein Geheimnis mit 160 Bit aus dem sicheren Zufallsgenerator.
func NewSeed() (Seed, error) {
	b := make([]byte, seedBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return Seed(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b)), nil
}

// Grouped liefert das Geheimnis zum Abtippen in Vierergruppen.
func (s Seed) Grouped() string {
	var b strings.Builder
	for i, r := range string(s) {
		if i > 0 && i%4 == 0 {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// key baut den otpauth-Schlüssel mit Aussteller und Kontoname.
func (s Seed) key(issuer, account string) (*otp.Key, error) {
	raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(string(s))
	if err != nil {
		return nil, err
	}
	return totp.Generate(totp.GenerateOpts{
		Issuer: issuer, AccountName: account, Period: Period, Secret: raw,
		Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1,
	})
}

// QRPNG erzeugt den QR-Code des otpauth-Schlüssels lokal als PNG.
func (s Seed) QRPNG(issuer, account string) ([]byte, error) {
	k, err := s.key(issuer, account)
	if err != nil {
		return nil, err
	}
	img, err := k.Image(240, 240)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// URL liefert den otpauth-URI (nur für Tests und Anzeige im QR-Code).
func (s Seed) URL(issuer, account string) (string, error) {
	k, err := s.key(issuer, account)
	if err != nil {
		return "", err
	}
	return k.URL(), nil
}

// Step ist ein TOTP-Zeitschritt (Unixzeit / 30).
func Step(t time.Time) int64 { return t.Unix() / Period }

// CodeResult ist das Ergebnis einer TOTP-Prüfung.
type CodeResult struct {
	OK   bool
	Step int64 // akzeptierter Zeitschritt
	// SkewSteps ist bei nicht akzeptiertem Code die erkannte Abweichung der
	// Geräteuhr in Zeitschritten (0 = nicht erkannt).
	SkewSteps int64
}

// CheckCode prüft einen sechsstelligen Code mit höchstens einem Zeitschritt
// Toleranz. Die Sperre gegen Wiederverwendung erledigt der Speicher atomar.
func (s Seed) CheckCode(code string, now time.Time) CodeResult {
	code = normalizeDigits(code)
	if len(code) != 6 {
		return CodeResult{}
	}
	cur := Step(now)
	for _, d := range []int64{0, -1, 1} {
		if s.matches(code, cur+d) {
			return CodeResult{OK: true, Step: cur + d}
		}
	}
	for d := int64(2); d <= skewHint; d++ {
		if s.matches(code, cur-d) {
			return CodeResult{SkewSteps: -d}
		}
		if s.matches(code, cur+d) {
			return CodeResult{SkewSteps: d}
		}
	}
	return CodeResult{}
}

func (s Seed) matches(code string, step int64) bool {
	want, err := totp.GenerateCodeCustom(string(s), time.Unix(step*Period, 0), validateOpts)
	return err == nil && subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1
}

// normalizeDigits entfernt Leerzeichen, die Apps zur Lesbarkeit einfügen.
func normalizeDigits(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == ' ' || r == ' ' || r == '-' {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	for _, r := range s {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return s
}

// SealKey schützt TOTP-Seeds in der Datenbank (SPEC.md 7.2). Der Schlüssel
// liegt getrennt von der Datenbank; gegen Root schützt das nicht.
type SealKey [chacha20poly1305.KeySize]byte

// NewSealKey erzeugt einen zufälligen Schlüssel.
func NewSealKey() (SealKey, error) {
	var k SealKey
	_, err := rand.Read(k[:])
	return k, err
}

// ParseSealKey liest einen Base64-kodierten Schlüssel.
func ParseSealKey(b []byte) (SealKey, error) {
	var k SealKey
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
	if err != nil || len(raw) != len(k) {
		return k, errors.New("TOTP-Schutzschlüssel unlesbar")
	}
	copy(k[:], raw)
	return k, nil
}

// Encode liefert die Dateidarstellung.
func (k SealKey) Encode() []byte {
	return []byte(base64.StdEncoding.EncodeToString(k[:]) + "\n")
}

const sealPrefix = "v1:"

// Seal verschlüsselt ein Seed; ad bindet es an Zugang und Konto.
func (k SealKey) Seal(s Seed, ad string) (string, error) {
	aead, err := chacha20poly1305.NewX(k[:])
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	ct := aead.Seal(nonce, nonce, []byte(s), []byte(ad))
	return sealPrefix + base64.StdEncoding.EncodeToString(ct), nil
}

// Open entschlüsselt ein Seed.
func (k SealKey) Open(sealed, ad string) (Seed, error) {
	rest, ok := strings.CutPrefix(sealed, sealPrefix)
	if !ok {
		return "", errors.New("TOTP-Seed: unbekanntes Format")
	}
	raw, err := base64.StdEncoding.DecodeString(rest)
	if err != nil {
		return "", err
	}
	aead, err := chacha20poly1305.NewX(k[:])
	if err != nil {
		return "", err
	}
	if len(raw) < aead.NonceSize()+aead.Overhead() {
		return "", errors.New("TOTP-Seed: zu kurz")
	}
	pt, err := aead.Open(nil, raw[:aead.NonceSize()], raw[aead.NonceSize():], []byte(ad))
	if err != nil {
		return "", errors.New("TOTP-Seed: Entschlüsselung fehlgeschlagen")
	}
	return Seed(pt), nil
}
