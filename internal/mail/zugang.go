package mail

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/crypto/argon2"
)

// Zugangsdaten der Postfächer (SPEC.md 15.2): Der Server erzeugt das
// Passwort, gespeichert wird nur Dovecots ARGON2ID-Prüfwert mit den
// Standardwerten (64 MiB, drei Durchläufe, ein Thread).

const (
	PasswortLaenge = 32
	// passwortZeichen: ohne leicht verwechselbare Zeichen (0/O, 1/l/I).
	passwortZeichen = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	argonZeit       = 3
	argonSpeicher   = 64 * 1024 // KiB
	argonThreads    = 1
	argonLaenge     = 32
)

// argonSperre hält höchstens eine Berechnung gleichzeitig (64 MiB je
// Berechnung, MemoryMax des Dienstes).
var argonSperre sync.Mutex

// NeuesPasswort erzeugt ein zufälliges Passwort (≈ 186 Bit).
func NeuesPasswort() string {
	var b strings.Builder
	n := big.NewInt(int64(len(passwortZeichen)))
	for range PasswortLaenge {
		i, err := rand.Int(rand.Reader, n)
		if err != nil {
			panic(err)
		}
		b.WriteByte(passwortZeichen[i.Int64()])
	}
	return b.String()
}

var b64 = base64.RawStdEncoding

// Pruefwert berechnet Dovecots {ARGON2ID}-Prüfwert.
func Pruefwert(pw string) string {
	salz := make([]byte, 16)
	if _, err := rand.Read(salz); err != nil {
		panic(err)
	}
	argonSperre.Lock()
	h := argon2.IDKey([]byte(pw), salz, argonZeit, argonSpeicher, argonThreads, argonLaenge)
	argonSperre.Unlock()
	return fmt.Sprintf("{ARGON2ID}$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonSpeicher, argonZeit, argonThreads,
		b64.EncodeToString(salz), b64.EncodeToString(h))
}

// PruefwertPasst prüft ein Passwort gegen einen Prüfwert (nur Tests und
// Selbstprüfung; angemeldet wird bei Dovecot).
func PruefwertPasst(pruefwert, pw string) bool {
	t := strings.Split(strings.TrimPrefix(pruefwert, "{ARGON2ID}"), "$")
	if len(t) != 6 || t[1] != "argon2id" {
		return false
	}
	var m, z uint32
	var p uint8
	if _, err := fmt.Sscanf(t[3], "m=%d,t=%d,p=%d", &m, &z, &p); err != nil {
		return false
	}
	salz, err1 := b64.DecodeString(t[4])
	soll, err2 := b64.DecodeString(t[5])
	if err1 != nil || err2 != nil || m > 1<<20 || z > 10 {
		return false
	}
	argonSperre.Lock()
	h := argon2.IDKey([]byte(pw), salz, z, m, p, uint32(len(soll)))
	argonSperre.Unlock()
	return subtle.ConstantTimeCompare(h, soll) == 1
}

// Dovecot-Dateien (passwd-file-Format user:password:uid:gid:gecos:home:shell:extra).
// Getrennt, damit ein Postfach ohne Zugangsdaten nie mit leerem Passwort in
// der passdb steht: ZugangDatei nur mit Prüfwerten, PostfachDatei mit Heim
// und Kontingent aller Postfächer.

// DovecotDateien erzeugt den Inhalt beider Dateien.
func DovecotDateien(ps []Postfach) (zugaenge, postfaecher []byte, err error) {
	var z, p strings.Builder
	for _, x := range ps {
		if x.Login == "" || strings.ContainsAny(x.Login, ":\n\r\t ") || strings.ContainsAny(x.Pruefwert, ":\n\r") {
			return nil, nil, errors.New("Postfach mit ungültigem Anmeldenamen oder Prüfwert")
		}
		if x.Pruefwert != "" {
			fmt.Fprintf(&z, "%s:%s::::::\n", x.Login, x.Pruefwert)
		}
		fmt.Fprintf(&p, "%s:::::%s/%d::userdb_quota_storage_size=%d\n", x.Login, PostfachDir, x.ID, x.Kontingent)
	}
	return []byte(z.String()), []byte(p.String()), nil
}

// DateiErsetzen schreibt eine Datei atomar mit Modus 0640. Das Verzeichnis
// hat setgid und Gruppe dovecot; die neue Datei erbt die Gruppe.
func DateiErsetzen(pfad string, inhalt []byte) error {
	alt, err := os.ReadFile(pfad)
	if err == nil && string(alt) == string(inhalt) {
		return nil
	}
	f, err := os.CreateTemp(filepath.Dir(pfad), ".neu-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(inhalt); err != nil {
		f.Close()
		return err
	}
	if err := f.Chmod(0o640); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, pfad)
}
