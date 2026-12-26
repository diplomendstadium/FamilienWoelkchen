package sicherung

// Ablauf des Vollbackups (SPEC.md 17.2): Der Broker legt den Auftrag mit
// einem Einmaltoken an und startet den Root-Dienst. Die Verwaltung (fw-admin)
// verbindet sich mit dessen Socket, weist sich mit dem Token aus und reicht
// den Strom an den Browser weiter. Der Dienst sperrt Schreibzugriffe erst,
// wenn die Verwaltung verbunden ist, und hebt sie nach dem letzten Byte auf.
// Erst wenn die Verwaltung meldet, dass alle Bytes beim Browser angekommen
// sind, gilt das Vollbackup als ausgeliefert.

import (
	"bufio"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
)

const (
	// VollJob ist die Jobart; der Dienst führt sie aus, nicht der
	// Jobausführer.
	VollJob  = "sicherung-voll"
	VollUnit = "familienwoelkchen-vollbackup.service"
	// VollAuftrag legt der Broker in seinem Laufzeitverzeichnis an.
	VollAuftrag = "/run/familienwoelkchen/vollbackup-auftrag.json"
	VollDir     = "/run/familienwoelkchen-voll"
	VollSocket  = VollDir + "/strom.sock"
	// VollSperre überdauert Absturz und Neustart, damit Sperren sicher
	// aufgehoben werden (SPEC.md 17.2).
	VollSperre = betriebdb.Dir + "/vollbackup-sperre.json"
	// KleinSperre ist dasselbe für kleine Sicherungen.
	KleinSperre = betriebdb.Dir + "/sicherung-sperre.json"
	// VollAuftragFrist: so lange darf der Dienst auf die Verwaltung warten.
	VollAuftragFrist = 120
)

// VollAuftragDaten ist der Auftrag des Brokers.
type VollAuftragDaten struct {
	Job         int64  `json:"job"`
	TokenSHA256 string `json:"token_sha256"`
	Nextcloud   bool   `json:"nextcloud"`
	Mail        bool   `json:"mail"`
	// Umzug: vorher alles anhalten und danach angehalten lassen (umzug.go).
	Umzug    bool  `json:"umzug,omitempty"`
	Erstellt int64 `json:"erstellt"`
}

// TokenHash ist der gespeicherte Prüfwert eines Tokens.
func TokenHash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// TokenPasst vergleicht in konstanter Zeit.
func (a VollAuftragDaten) TokenPasst(token string) bool {
	return len(token) == 64 && subtle.ConstantTimeCompare([]byte(TokenHash(token)), []byte(a.TokenSHA256)) == 1
}

// VollKopf ist die erste Zeile des Dienstes an die Verwaltung.
type VollKopf struct {
	Laenge int64  `json:"laenge,omitempty"`
	Fehler string `json:"fehler,omitempty"`
}

// VollSperreDaten nennt die gesperrten Komponenten.
type VollSperreDaten struct {
	Nextcloud bool `json:"nextcloud"`
	Mail      bool `json:"mail"`
	// Umzug: Ein Abbruch gibt auch die Dienste des Umzugsmodus wieder frei.
	Umzug bool  `json:"umzug,omitempty"`
	Seit  int64 `json:"seit"`
}

// LeseSperre liefert die offene Sperre einer Sicherung (ok=false: keine).
func LeseSperre(pfad string) (VollSperreDaten, bool) {
	var s VollSperreDaten
	b, err := os.ReadFile(pfad)
	if err != nil || json.Unmarshal(b, &s) != nil {
		return s, false
	}
	return s, true
}

// Protokoll zwischen Verwaltung und Dienst: „TOKEN <hex>“, dann Kopf als
// JSON-Zeile, dann genau Laenge Bytes; danach meldet die Verwaltung
// „FERTIG <n>“ mit der Zahl der an den Browser ausgelieferten Bytes.

// SchreibeToken sendet das Token.
func SchreibeToken(w io.Writer, token string) error {
	_, err := fmt.Fprintf(w, "TOKEN %s\n", token)
	return err
}

// LeseToken liest das Token (höchstens eine kurze Zeile).
func LeseToken(r *bufio.Reader) (string, error) {
	z, err := zeile(r)
	if err != nil {
		return "", err
	}
	t, ok := strings.CutPrefix(z, "TOKEN ")
	if !ok {
		return "", errors.New("kein Token")
	}
	return t, nil
}

// SchreibeKopf sendet den Kopf.
func SchreibeKopf(w io.Writer, k VollKopf) error {
	b, _ := json.Marshal(k)
	_, err := w.Write(append(b, '\n'))
	return err
}

// LeseKopf liest den Kopf.
func LeseKopf(r *bufio.Reader) (VollKopf, error) {
	var k VollKopf
	z, err := zeile(r)
	if err != nil {
		return k, err
	}
	if err := json.Unmarshal([]byte(z), &k); err != nil || (k.Fehler == "" && k.Laenge <= 0) {
		return k, errors.New("Kopf ungültig")
	}
	return k, nil
}

// SchreibeFertig meldet die ausgelieferten Bytes.
func SchreibeFertig(w io.Writer, n int64) error {
	_, err := fmt.Fprintf(w, "FERTIG %d\n", n)
	return err
}

// LeseFertig liest die Meldung der Verwaltung.
func LeseFertig(r *bufio.Reader) (int64, error) {
	z, err := zeile(r)
	if err != nil {
		return 0, err
	}
	s, ok := strings.CutPrefix(z, "FERTIG ")
	if !ok {
		return 0, errors.New("keine Fertigmeldung")
	}
	return strconv.ParseInt(s, 10, 64)
}

func zeile(r *bufio.Reader) (string, error) {
	var b []byte
	for len(b) < 256 {
		c, err := r.ReadByte()
		if err != nil {
			return "", err
		}
		if c == '\n' {
			return string(b), nil
		}
		b = append(b, c)
	}
	return "", errors.New("Zeile zu lang")
}
