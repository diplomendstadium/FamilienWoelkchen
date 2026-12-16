package tordateien

// Onion-Dienste (SPEC.md 10.6): Der Broker erzeugt je Freigabe einen
// Seed, legt ihn unter OnionSchluesselDir ab und schreibt die torrc neu; der
// Abgleich der Tor-Instanz (als fw-toronion) macht daraus Schlüssel im
// Dateiformat von Tor. Die Ablage erfährt nur die Adresse.

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha3"
	"crypto/sha512"
	"encoding/base32"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Dateinamen in einem Dienstverzeichnis (wie Tor sie erwartet).
const (
	OnionGeheimDatei    = "hs_ed25519_secret_key"
	OnionOeffentlDatei  = "hs_ed25519_public_key"
	OnionAdressDatei    = "hostname"
	onionGeheimKopf     = "== ed25519v1-secret: type0 =="
	onionOeffentlKopf   = "== ed25519v1-public: type0 =="
	onionKopfLaenge     = 32
	onionVersion        = 3
	onionAdressLaenge   = 56
	onionPruefsummeText = ".onion checksum"
)

// OnionSchluessel ist ein frisch erzeugter Dienstschlüssel.
type OnionSchluessel struct {
	Adresse string // ohne „.onion“
	Geheim  []byte // Inhalt von hs_ed25519_secret_key
	Oeffent []byte // Inhalt von hs_ed25519_public_key
}

// NeuerOnionSchluessel erzeugt einen v3-Schlüssel.
func NeuerOnionSchluessel(zufall io.Reader) (OnionSchluessel, error) {
	if zufall == nil {
		zufall = rand.Reader
	}
	seed := make([]byte, ed25519.SeedSize)
	if _, err := io.ReadFull(zufall, seed); err != nil {
		return OnionSchluessel{}, err
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	// Tor speichert den erweiterten Schlüssel: SHA-512 des Seeds, die erste
	// Hälfte geklemmt (RFC 8032, 5.1.5).
	h := sha512.Sum512(seed)
	h[0] &= 248
	h[31] &= 127
	h[31] |= 64
	geheim := append(kopf(onionGeheimKopf), h[:]...)
	oeffent := append(kopf(onionOeffentlKopf), pub...)
	clear(seed)
	clear(h[:])
	return OnionSchluessel{Adresse: OnionAdresse(pub), Geheim: geheim, Oeffent: oeffent}, nil
}

func kopf(s string) []byte {
	b := make([]byte, onionKopfLaenge)
	copy(b, s)
	return b
}

// OnionAdresse bildet die v3-Adresse (rend-spec-v3 6): base32 aus
// Schlüssel, Prüfsumme und Version, klein geschrieben, ohne „.onion“.
func OnionAdresse(pub ed25519.PublicKey) string {
	h := sha3.New256()
	h.Write([]byte(onionPruefsummeText))
	h.Write(pub)
	h.Write([]byte{onionVersion})
	sum := h.Sum(nil)
	roh := append(append(append([]byte{}, pub...), sum[:2]...), onionVersion)
	return strings.ToLower(base32.StdEncoding.EncodeToString(roh))
}

// GueltigeOnion prüft eine Adresse ohne „.onion“ samt Prüfsumme.
func GueltigeOnion(a string) bool {
	if len(a) != onionAdressLaenge {
		return false
	}
	roh, err := base32.StdEncoding.DecodeString(strings.ToUpper(a))
	if err != nil || len(roh) != 35 || roh[34] != onionVersion {
		return false
	}
	return OnionAdresse(ed25519.PublicKey(roh[:32])) == a
}

// OnionAusGeheim liest die Adresse aus dem öffentlichen Schlüssel eines
// Dienstverzeichnisses.
func OnionAusOeffentlich(b []byte) (string, error) {
	if len(b) != onionKopfLaenge+ed25519.PublicKeySize || string(b[:len(onionOeffentlKopf)]) != onionOeffentlKopf {
		return "", errors.New("öffentlicher Onion-Schlüssel ungültig")
	}
	return OnionAdresse(ed25519.PublicKey(b[onionKopfLaenge:])), nil
}

// Torrc erzeugt die Konfiguration der Onion-Instanz für die Dienste ids
// (Verzeichnisnamen unter OnionDienstDir).
//
//   - SocksPort 0, ControlPort 0: kein Zugang außer den Onion-Diensten.
//   - Je Dienst Port 80 auf den Unix-Socket der Ablage; die Ablage
//     unterscheidet die Freigaben am Host-Kopf (Onion-Adresse).
//   - PoW-Schutz und Begrenzung der Ströme je Circuit gegen Überlastung.
//   - Kein Logging von Adressen (SafeLogging), nur auf stdout.
func Torrc(ids []string) (string, error) {
	var b strings.Builder
	b.WriteString("# FamilienWölkchen – Tor-Instanz der Tor-Freigaben (SPEC.md 10.6). Erzeugt vom\n")
	b.WriteString("# Broker; Änderungen von Hand werden überschrieben.\n")
	b.WriteString("SocksPort 0\nControlPort 0\n")
	fmt.Fprintf(&b, "DataDirectory %s/daten\n", OnionStateDir)
	b.WriteString("AvoidDiskWrites 1\nMaxMemInQueues 32 MB\n")
	b.WriteString("Log notice stdout\nSafeLogging 1\nRunAsDaemon 0\n")
	b.WriteString("GeoIPFile \"\"\nGeoIPv6File \"\"\n")
	for _, id := range ids {
		if !GueltigeID(id) {
			return "", fmt.Errorf("Onion-Dienst %q ungültig", id)
		}
		fmt.Fprintf(&b, "\nHiddenServiceDir %s/%s\n", OnionDienstDir, id)
		fmt.Fprintf(&b, "HiddenServicePort 80 unix:%s\n", OnionSocket)
		b.WriteString("HiddenServiceVersion 3\n")
		b.WriteString("HiddenServicePoWDefensesEnabled 1\n")
		b.WriteString("HiddenServiceEnableIntroDoSDefense 1\n")
		b.WriteString("HiddenServiceMaxStreams 8\nHiddenServiceMaxStreamsCloseCircuit 1\n")
	}
	return b.String(), nil
}

// OnionAbgleich bringt die Dienstverzeichnisse der Tor-Instanz in Einklang
// mit den Seeds, die der Broker abgelegt hat (läuft als fw-toronion vor dem
// Start, beim Neuladen und nach dem Stopp der Instanz): Für jeden Seed
// entsteht ein Verzeichnis mit Schlüsseln und Adresse im Format von Tor,
// Verzeichnisse ohne Seed werden mit überschriebenem Schlüssel gelöscht.
func OnionAbgleich(dienstDir, schluesselDir string) error {
	if err := os.MkdirAll(dienstDir, 0o700); err != nil {
		return err
	}
	seeds := map[string][]byte{}
	ents, err := os.ReadDir(schluesselDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, e := range ents {
		if !GueltigeID(e.Name()) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(schluesselDir, e.Name()))
		if err != nil {
			return err
		}
		if len(b) != ed25519.SeedSize {
			return fmt.Errorf("Seed eines Onion-Dienstes ungültig")
		}
		seeds[e.Name()] = b
	}
	vorhanden, err := os.ReadDir(dienstDir)
	if err != nil {
		return err
	}
	for _, e := range vorhanden {
		if _, ok := seeds[e.Name()]; !ok {
			if err := OnionVerzeichnisLoeschen(filepath.Join(dienstDir, e.Name())); err != nil {
				return err
			}
		}
	}
	for id, seed := range seeds {
		k, err := NeuerOnionSchluessel(bytes.NewReader(seed))
		clear(seed)
		if err != nil {
			return err
		}
		dir := filepath.Join(dienstDir, id)
		if b, err := os.ReadFile(filepath.Join(dir, OnionGeheimDatei)); err == nil && bytes.Equal(b, k.Geheim) {
			clear(k.Geheim)
			continue
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		if err := os.Chmod(dir, 0o700); err != nil {
			return err
		}
		for _, f := range []struct {
			name string
			b    []byte
		}{{OnionGeheimDatei, k.Geheim}, {OnionOeffentlDatei, k.Oeffent}, {OnionAdressDatei, []byte(k.Adresse + ".onion\n")}} {
			if err := os.WriteFile(filepath.Join(dir, f.name)+".neu", f.b, 0o600); err != nil {
				return err
			}
			if err := os.Rename(filepath.Join(dir, f.name)+".neu", filepath.Join(dir, f.name)); err != nil {
				return err
			}
		}
		clear(k.Geheim)
	}
	return nil
}

// OnionVerzeichnisLoeschen überschreibt den geheimen Schlüssel und
// entfernt das Verzeichnis (auf SSDs ohne Garantie, SPEC.md 10.6).
func OnionVerzeichnisLoeschen(dir string) error {
	p := filepath.Join(dir, OnionGeheimDatei)
	if st, err := os.Stat(p); err == nil {
		if f, err := os.OpenFile(p, os.O_WRONLY, 0); err == nil {
			f.Write(make([]byte, st.Size()))
			f.Sync()
			f.Close()
		}
	}
	return os.RemoveAll(dir)
}
