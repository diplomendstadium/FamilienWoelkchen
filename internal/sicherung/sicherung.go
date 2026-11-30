// Package sicherung ist das Sicherungsformat (SPEC.md 17): ein tar-Archiv
// innerhalb von age, verschlüsselt an den öffentlichen Empfängerschlüssel
// des Betreibers. Der Server kennt nur den Empfänger, nie den privaten
// Schlüssel. Erster Eintrag ist das Manifest (Formatversion, Erstellungs-
// und Konsistenzzeit, Programmversion, höchste authentifizierte Freigabe,
// Komponenten mit Schemaversion und Dateien samt SHA-256, Ausschlüsse und
// Datenfristen).
//
// Nur X25519-Empfänger und -Schlüssel werden angenommen; age-Plugins (die
// fremde Programme starten könnten) sind ausgeschlossen.
//
// Beim Lesen wird alles geprüft, bevor eine Komponente etwas ändert: Format,
// Versionen, Dateinamen (keine absoluten Pfade, kein „..“, nur reguläre
// Dateien), Größen (Schutz vor Archivbomben), Prüfsummen und Vollständigkeit.
package sicherung

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"

	"filippo.io/age"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
)

// Format ist die Formatversion.
const Format = "familienwoelkchen-sicherung/1"

// Grenzen kleiner lokaler Archive (SPEC.md 17.3) und des Lesens.
const (
	MaxKleinesArchiv = 256 << 20
	MaxKleinGesamt   = 512 << 20
	MaxEntpackt      = 1 << 30 // Schutz vor Archivbomben
	MaxDatei         = 256 << 20
	MaxEintraege     = 10000
	ManifestName     = "manifest.json"
)

// Datei ist eine Datei einer Komponente.
type Datei struct {
	Name  string
	Daten []byte
}

// DateiEintrag beschreibt eine Datei im Manifest.
type DateiEintrag struct {
	Name    string `json:"name"`
	Groesse int64  `json:"groesse"`
	SHA256  string `json:"sha256"`
}

// Komponente im Manifest.
type Komponente struct {
	Name    string         `json:"name"`
	Schema  int            `json:"schema"`
	Dateien []DateiEintrag `json:"dateien"`
}

// Manifest einer Sicherung.
type Manifest struct {
	Format           string            `json:"format"`
	Art              string            `json:"art"` // klein oder voll
	Erstellt         string            `json:"erstellt"`
	Konsistenz       string            `json:"konsistenz"`
	Programmversion  string            `json:"programmversion"`
	HoechsteFreigabe string            `json:"hoechste_freigabe"`
	Domain           string            `json:"domain"`
	Komponenten      []Komponente      `json:"komponenten"`
	Ausschluesse     []string          `json:"ausschluesse"`
	Fristen          map[string]string `json:"fristen"`
}

var (
	komponenteRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	dateiRe      = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,127}$`)
)

// Pfad ist der Archivpfad einer Datei.
func Pfad(komponente, datei string) string { return komponente + "/" + datei }

// ParseEmpfaenger liest einen X25519-Empfänger (age1…).
func ParseEmpfaenger(s string) (*age.X25519Recipient, error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "age1") || len(s) > 100 {
		return nil, errors.New("kein age-X25519-Empfänger (age1…)")
	}
	return age.ParseX25519Recipient(s)
}

// ParseSchluessel liest einen privaten X25519-Schlüssel (AGE-SECRET-KEY-1…).
func ParseSchluessel(s string) (*age.X25519Identity, error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "AGE-SECRET-KEY-1") || len(s) > 100 {
		return nil, errors.New("kein privater age-Schlüssel (AGE-SECRET-KEY-1…)")
	}
	return age.ParseX25519Identity(s)
}

// NeuerSchluessel erzeugt ein Schlüsselpaar; der private Schlüssel wird nur
// einmal angezeigt und nie gespeichert.
func NeuerSchluessel() (privat, empfaenger string, err error) {
	id, err := age.GenerateX25519Identity()
	if err != nil {
		return "", "", err
	}
	return id.String(), id.Recipient().String(), nil
}

// Schreiben verschlüsselt Manifest und Dateien an den Empfänger nach w.
// Die Datei-Einträge des Manifests werden hier berechnet.
func Schreiben(w io.Writer, empfaenger *age.X25519Recipient, m Manifest, dateien map[string][]Datei) error {
	m.Format = Format
	names := make([]string, 0, len(dateien))
	for k := range dateien {
		if !komponenteRe.MatchString(k) {
			return fmt.Errorf("Komponentenname %q ungültig", k)
		}
		names = append(names, k)
	}
	sort.Strings(names)
	for i := range m.Komponenten {
		k := &m.Komponenten[i]
		k.Dateien = nil
		for _, d := range dateien[k.Name] {
			if !dateiRe.MatchString(d.Name) {
				return fmt.Errorf("Dateiname %q ungültig", d.Name)
			}
			s := sha256.Sum256(d.Daten)
			k.Dateien = append(k.Dateien, DateiEintrag{d.Name, int64(len(d.Daten)), hex.EncodeToString(s[:])})
		}
	}
	mb, err := json.MarshalIndent(m, "", " ")
	if err != nil {
		return err
	}
	enc, err := age.Encrypt(w, empfaenger)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(enc)
	add := func(name string, b []byte) error {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(b)), Typeflag: tar.TypeReg,
			ModTime: time.Unix(0, 0), Format: tar.FormatPAX}); err != nil {
			return err
		}
		_, err := tw.Write(b)
		return err
	}
	if err := add(ManifestName, mb); err != nil {
		return err
	}
	for _, k := range m.Komponenten {
		for _, d := range dateien[k.Name] {
			if err := add(Pfad(k.Name, d.Name), d.Daten); err != nil {
				return err
			}
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return enc.Close()
}

// Fehlerklassen beim Lesen (sichere Codes).
var (
	ErrSchluessel = errors.New("SICHERUNG_SCHLUESSEL: Archiv lässt sich mit diesem Schlüssel nicht entschlüsseln")
	ErrFormat     = errors.New("SICHERUNG_FORMAT: kein gültiges Sicherungsarchiv")
	ErrVersion    = errors.New("SICHERUNG_VERSION: Archivformat oder Version nicht unterstützt")
	ErrPfad       = errors.New("SICHERUNG_PFAD: unzulässiger Eintrag im Archiv")
	ErrGroesse    = errors.New("SICHERUNG_GROESSE: Archiv überschreitet die Größengrenzen")
	ErrInhalt     = errors.New("SICHERUNG_INHALT: Datei fehlt, ist überzählig oder verändert")
)

// Inhalt ist ein vollständig geprüftes Archiv.
type Inhalt struct {
	Manifest Manifest
	Dateien  map[string]map[string][]byte // Komponente → Datei → Daten
}

// Lesen entschlüsselt und prüft ein Archiv vollständig im Speicher (kleine
// Archive). Erst danach darf eine Komponente etwas wiederherstellen.
func Lesen(r io.Reader, schluessel *age.X25519Identity) (*Inhalt, error) {
	dec, err := age.Decrypt(r, schluessel)
	if err != nil {
		return nil, ErrSchluessel
	}
	tr := tar.NewReader(io.LimitReader(dec, MaxEntpackt+(1<<20)))
	var gesamt int64
	in := &Inhalt{Dateien: map[string]map[string][]byte{}}
	erste := true
	n := 0
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, ErrFormat
		}
		n++
		if n > MaxEintraege {
			return nil, ErrGroesse
		}
		if h.Typeflag != tar.TypeReg || h.Size < 0 || h.Size > MaxDatei {
			if h.Typeflag != tar.TypeReg {
				return nil, ErrPfad
			}
			return nil, ErrGroesse
		}
		gesamt += h.Size
		if gesamt > MaxEntpackt {
			return nil, ErrGroesse
		}
		b, err := io.ReadAll(io.LimitReader(tr, h.Size+1))
		if err != nil || int64(len(b)) != h.Size {
			return nil, ErrFormat
		}
		if erste {
			erste = false
			if h.Name != ManifestName {
				return nil, ErrFormat
			}
			d := json.NewDecoder(bytes.NewReader(b))
			d.DisallowUnknownFields()
			if err := d.Decode(&in.Manifest); err != nil {
				return nil, ErrFormat
			}
			if in.Manifest.Format != Format {
				return nil, ErrVersion
			}
			if _, err := version.Parse(in.Manifest.Programmversion); err != nil {
				return nil, ErrVersion
			}
			continue
		}
		k, datei, ok := strings.Cut(h.Name, "/")
		if !ok || !komponenteRe.MatchString(k) || !dateiRe.MatchString(datei) {
			return nil, ErrPfad
		}
		if in.Dateien[k] == nil {
			in.Dateien[k] = map[string][]byte{}
		}
		if _, dup := in.Dateien[k][datei]; dup {
			return nil, ErrInhalt
		}
		in.Dateien[k][datei] = b
	}
	if erste {
		return nil, ErrFormat
	}
	// Vollständigkeit und Prüfsummen: genau die Dateien des Manifests.
	gezaehlt := 0
	for _, k := range in.Manifest.Komponenten {
		if !komponenteRe.MatchString(k.Name) {
			return nil, ErrFormat
		}
		for _, d := range k.Dateien {
			b, ok := in.Dateien[k.Name][d.Name]
			s := sha256.Sum256(b)
			if !ok || int64(len(b)) != d.Groesse || hex.EncodeToString(s[:]) != d.SHA256 {
				return nil, ErrInhalt
			}
			gezaehlt++
		}
	}
	vorhanden := 0
	for _, m := range in.Dateien {
		vorhanden += len(m)
	}
	if vorhanden != gezaehlt {
		return nil, ErrInhalt
	}
	return in, nil
}

// Code liefert den sicheren Fehlercode eines Lesefehlers.
func Code(err error) string {
	if err == nil {
		return ""
	}
	c, _, _ := strings.Cut(err.Error(), ":")
	return c
}
