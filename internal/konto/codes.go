package konto

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"math/big"
	"strings"
)

// Wiederherstellungscodes (SPEC.md 7.3): genau zehn, je mindestens 128 Bit.
// Ein Code hat 28 Zeichen aus dem Base32-Alphabet (140 Bit) und wird in
// Vierergruppen angezeigt. Gespeichert wird nur SHA-256 des normalisierten
// Codes: Bei 140 Bit Zufall ist ein langsames Verfahren nicht nötig, um
// Durchprobieren auszuschließen.
const (
	CodeCount  = 10
	codeLen    = 28
	codeAlpha  = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
	codeGroups = 4
)

// NewCodes erzeugt zehn unabhängige Codes in Anzeigeform.
func NewCodes() ([]string, error) {
	out := make([]string, 0, CodeCount)
	max := big.NewInt(int64(len(codeAlpha)))
	for len(out) < CodeCount {
		var b strings.Builder
		for i := 0; i < codeLen; i++ {
			if i > 0 && i%codeGroups == 0 {
				b.WriteByte('-')
			}
			n, err := rand.Int(rand.Reader, max)
			if err != nil {
				return nil, err
			}
			b.WriteByte(codeAlpha[n.Int64()])
		}
		out = append(out, b.String())
	}
	return out, nil
}

// NormalizeCode entfernt Trennzeichen und Leerraum und wandelt in
// Großbuchstaben; liefert "" bei unpassender Form.
func NormalizeCode(s string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		switch {
		case r == '-' || r == ' ' || r == '\t' || r == ' ':
		case strings.ContainsRune(codeAlpha, r):
			b.WriteRune(r)
		default:
			return ""
		}
		if b.Len() > codeLen {
			return ""
		}
	}
	if b.Len() != codeLen {
		return ""
	}
	return b.String()
}

// CodeVerifier ist der gespeicherte Prüfwert eines Codes.
func CodeVerifier(code string) string {
	sum := sha256.Sum256([]byte("fw-wiederherstellungscode-v1:" + NormalizeCode(code)))
	return hex.EncodeToString(sum[:])
}

// LooksLikeCode unterscheidet Wiederherstellungscode und TOTP-Code bei der Eingabe.
func LooksLikeCode(s string) bool { return NormalizeCode(s) != "" }
