// Package releasekey enthält den einzigen Vertrauensanker für
// FamilienWölkchen-Freigaben (SPEC.md Abschnitt 5.6) und die Hilfsfunktionen,
// um Schlüsselzeilen streng zu vergleichen.
//
// Die Release-Schlüsselkonstante ist absichtlich eine Konstante und keine
// Variable: Sie lässt sich weder per Linkerflag noch per Konfiguration ersetzen.
// Ein Testbuild (Build-Tag fw_testbuild, SPEC.md Abschnitt 5.7) bettet statt
// ihrer einen Testschlüssel ein; siehe embedded_*.go.
package releasekey

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

const (
	// ReleasePublicKey ist der öffentliche Release-Schlüssel des Herausgebers
	// (Typ und Schlüsselbytes, ohne Kommentar).
	ReleasePublicKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMb7+L4wy/SIivE/Xe8/YkKE6HBsi6XeRP2xCWZ1Eiap"

	// ReleaseFingerprint ist der dokumentierte SHA256-Fingerprint von ReleasePublicKey.
	ReleaseFingerprint = "SHA256:mzHq6epzcWtE9VQ/PkTDnvyLFMMGCJrnWschteKKcRk"

	// Principal ist das feste Signierprinzipal.
	Principal = "familienwoelkchen-release"

	// ReleaseNamespace ist der SSHSIG-Namespace für release.json.
	ReleaseNamespace = "familienwoelkchen-release"

	// BootstrapNamespace ist der SSHSIG-Namespace des Startskripts. Er dient
	// ausschließlich der manuellen Prüfung durch den Betreiber und wird von
	// Instanzen nie als Freigabesignatur akzeptiert.
	BootstrapNamespace = "familienwoelkchen-bootstrap"

	// Repository ist das einzige zulässige Repository im Manifest.
	Repository = "diplomendstadium/FamilienWoelkchen"

	keyType = "ssh-ed25519"
)

// Key ist ein geprüfter Ed25519-SSH-Public-Key ohne Kommentar.
type Key struct {
	blob []byte // SSH-Wire-Format: string "ssh-ed25519", string key(32)
}

// ErrNotEd25519 meldet einen anderen Schlüsseltyp als ssh-ed25519.
var ErrNotEd25519 = errors.New("releasekey: nur ssh-ed25519 ist zulässig")

// ParseAuthorizedKey liest eine Zeile im authorized_keys-/.pub-Format
// ("ssh-ed25519 BASE64 [Kommentar]"). Optionen vor dem Schlüsseltyp sind
// nicht zulässig. Der Kommentar wird ignoriert und ist keine Identität.
func ParseAuthorizedKey(line string) (Key, error) {
	line = strings.TrimRight(line, "\r\n")
	if strings.ContainsAny(line, "\r\n\x00") {
		return Key{}, errors.New("releasekey: Schlüsselzeile enthält Steuerzeichen")
	}
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return Key{}, errors.New("releasekey: Schlüsselzeile unvollständig")
	}
	if fields[0] != keyType {
		return Key{}, ErrNotEd25519
	}
	blob, err := base64.StdEncoding.Strict().DecodeString(fields[1])
	if err != nil {
		return Key{}, fmt.Errorf("releasekey: Base64 ungültig: %w", err)
	}
	if err := checkBlob(blob); err != nil {
		return Key{}, err
	}
	return Key{blob: blob}, nil
}

// checkBlob prüft das SSH-Wire-Format eines Ed25519-Public-Keys exakt:
// uint32 Länge 11, "ssh-ed25519", uint32 Länge 32, 32 Schlüsselbytes, nichts danach.
func checkBlob(b []byte) error {
	const want = 4 + len(keyType) + 4 + 32
	if len(b) != want {
		return errors.New("releasekey: Schlüsselblob hat falsche Länge")
	}
	if binary.BigEndian.Uint32(b[0:4]) != uint32(len(keyType)) || string(b[4:4+len(keyType)]) != keyType {
		return ErrNotEd25519
	}
	if binary.BigEndian.Uint32(b[4+len(keyType):8+len(keyType)]) != 32 {
		return errors.New("releasekey: Ed25519-Schlüssellänge ungültig")
	}
	return nil
}

// Equal vergleicht ausschließlich Schlüsseltyp und Schlüsselbytes.
func (k Key) Equal(o Key) bool { return len(k.blob) > 0 && bytes.Equal(k.blob, o.blob) }

// IsZero meldet einen nicht initialisierten Schlüssel.
func (k Key) IsZero() bool { return len(k.blob) == 0 }

// String liefert "ssh-ed25519 BASE64" ohne Kommentar.
func (k Key) String() string {
	return keyType + " " + base64.StdEncoding.EncodeToString(k.blob)
}

// Fingerprint liefert den OpenSSH-SHA256-Fingerprint ("SHA256:" + Base64 ohne Padding).
func (k Key) Fingerprint() string {
	sum := sha256.Sum256(k.blob)
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
}

// AllowedSignersLine liefert die allowed_signers-Zeile für Prinzipal und
// Namespace, ohne abschließenden Zeilenumbruch.
func (k Key) AllowedSignersLine(principal, namespace string) string {
	return principal + ` namespaces="` + namespace + `" ` + k.String()
}

// Release liefert den geparsten Release-Schlüssel. Ein Fehler hier ist ein
// Programmierfehler; die Tests stellen sicher, dass er nie auftritt.
func Release() Key {
	k, err := ParseAuthorizedKey(ReleasePublicKey)
	if err != nil {
		panic("releasekey: Release-Schlüsselkonstante ungültig: " + err.Error())
	}
	return k
}

// IsRelease meldet, ob k exakt der Release-Schlüssel ist.
func IsRelease(k Key) bool { return Release().Equal(k) }

// ReleaseAllowedSignersLine ist die verbindliche allowed_signers-Zeile jeder
// Instanz (SPEC.md Abschnitt 5.6).
func ReleaseAllowedSignersLine() string {
	return Release().AllowedSignersLine(Principal, ReleaseNamespace)
}

// BootstrapAllowedSignersLine ist die Zeile für die manuelle Prüfung des
// Startskripts durch den Betreiber (SPEC.md Abschnitt 5.8).
func BootstrapAllowedSignersLine() string {
	return Release().AllowedSignersLine(Principal, BootstrapNamespace)
}
