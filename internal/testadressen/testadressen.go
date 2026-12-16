// Package testadressen würfelt Adressen und Passphrasen für
// Testadressen-Blöcke der Mailverwaltung (SPEC.md 15.7).
//
// Adressen bestehen aus häufigen deutschen Vor- und Nachnamen in typischen
// Schreibweisen; Passwörter sind Passphrasen aus fünf Wörtern der deutschen
// Wortliste des Herausgebers. Gewürfelt wird ausschließlich mit crypto/rand.
// Die Mailoberfläche (S8) legt damit Postfächer an, prüft Kollisionen gegen
// den Aliasbestand und erzeugt die druckbare Zugangsliste.
package testadressen

import (
	"crypto/rand"
	_ "embed"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strings"
	"time"
)

//go:embed daten/vornamen.txt
var vornamenText string

//go:embed daten/nachnamen.txt
var nachnamenText string

// Wortliste: german_words.shortlist.wordlist aus
// https://github.com/diplomendstadium/wortlisten (7.776 Wörter).
//
//go:embed daten/wortliste.txt
var wortlisteText string

// Grenzen eines Blocks (SPEC.md 15.7).
const (
	MinAnzahl = 1
	MaxAnzahl = 50
	// PassphraseWoerter ist die Zahl der Wörter je Passphrase.
	PassphraseWoerter = 5
	// Versuche je Adresse, bevor ein Block wegen Kollisionen scheitert.
	maxVersuche = 200
)

var (
	vornamen  = liste(vornamenText)
	nachnamen = liste(nachnamenText)
	woerter   = woerterListe(wortlisteText)
)

// liste normalisiert Namen (Kleinschreibung, Umlaute umschreiben) und
// entfernt Dubletten, die erst durch die Umschreibung entstehen.
func liste(text string) []string {
	seen := map[string]bool{}
	var out []string
	for _, z := range strings.Split(text, "\n") {
		n := Normalisiere(z)
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return out
}

func woerterListe(text string) []string {
	var out []string
	for _, z := range strings.Split(text, "\n") {
		if z = strings.TrimSpace(z); z != "" {
			out = append(out, z)
		}
	}
	return out
}

// Normalisiere schreibt einen Namen als Adressteil: klein, ä/ö/ü/ß als
// ae/oe/ue/ss, nur a–z.
func Normalisiere(s string) string {
	r := strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss", "é", "e", "è", "e")
	s = r.Replace(strings.ToLower(strings.TrimSpace(s)))
	var b strings.Builder
	for _, c := range s {
		if c >= 'a' && c <= 'z' {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// Schreibweisen der Adressen. Die Gewichte bevorzugen die häufigsten Formen.
var schreibweisen = []struct {
	gewicht int
	f       func(v, n string, zahl int) string
}{
	{6, func(v, n string, _ int) string { return v + "." + n }},
	{2, func(v, n string, _ int) string { return n + "." + v }},
	{3, func(v, n string, _ int) string { return v[:1] + "." + n }},
	{1, func(v, n string, _ int) string { return v + "." + n[:1] }},
	{2, func(v, n string, _ int) string { return v + n }},
	{1, func(v, n string, _ int) string { return v + "_" + n }},
	{1, func(v, n string, _ int) string { return v + "-" + n }},
	{2, func(v, n string, z int) string { return fmt.Sprintf("%s.%s%02d", v, n, z) }},
}

func zufall(n int) (int, error) {
	x, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0, err
	}
	return int(x.Int64()), nil
}

// Lokalteil würfelt den Teil einer Adresse vor dem @.
func Lokalteil() (string, error) {
	vi, err := zufall(len(vornamen))
	if err != nil {
		return "", err
	}
	ni, err := zufall(len(nachnamen))
	if err != nil {
		return "", err
	}
	summe := 0
	for _, s := range schreibweisen {
		summe += s.gewicht
	}
	w, err := zufall(summe)
	if err != nil {
		return "", err
	}
	zahl, err := zufall(100)
	if err != nil {
		return "", err
	}
	for _, s := range schreibweisen {
		if w < s.gewicht {
			return s.f(vornamen[vi], nachnamen[ni], zahl), nil
		}
		w -= s.gewicht
	}
	panic("unerreichbar")
}

// WortlisteText ist die Wortliste (ein Wort je Zeile) für Passwortvorschläge
// im Browser (Tor-Freigaben, SPEC.md 10.6).
func WortlisteText() string { return wortlisteText }

// Passphrase würfelt PassphraseWoerter Wörter, mit Bindestrichen verbunden.
func Passphrase() (string, error) {
	ws := make([]string, PassphraseWoerter)
	for i := range ws {
		k, err := zufall(len(woerter))
		if err != nil {
			return "", err
		}
		ws[i] = woerter[k]
	}
	return strings.Join(ws, "-"), nil
}

// EntropieBits ist die Entropie einer Passphrase.
func EntropieBits() float64 {
	return float64(PassphraseWoerter) * math.Log2(float64(len(woerter)))
}

// Zugang ist eine erzeugte Testadresse mit Passphrase.
type Zugang struct {
	Adresse, Passwort string
}

// ErrBelegt meldet, dass nach vielen Versuchen keine freie Adresse gefunden
// wurde.
var ErrBelegt = errors.New("keine freie Adresse gefunden; die Namen dieser Domain sind weitgehend belegt")

// Erzeuge würfelt anzahl Zugänge für domain (bereits IDNA-normalisiert).
// belegt meldet, ob ein Lokalteil auf der Domain schon als Alias (auch
// gesperrt) oder reservierte Adresse existiert.
func Erzeuge(domain string, anzahl int, belegt func(lokal string) bool) ([]Zugang, error) {
	if anzahl < MinAnzahl || anzahl > MaxAnzahl {
		return nil, fmt.Errorf("Anzahl %d: erlaubt sind %d bis %d Adressen", anzahl, MinAnzahl, MaxAnzahl)
	}
	if domain == "" || strings.ContainsAny(domain, "@ \t\n") {
		return nil, errors.New("ungültige Domain")
	}
	neu := map[string]bool{}
	out := make([]Zugang, 0, anzahl)
	for len(out) < anzahl {
		var lokal string
		for v := 0; ; v++ {
			if v == maxVersuche {
				return nil, ErrBelegt
			}
			l, err := Lokalteil()
			if err != nil {
				return nil, err
			}
			if !neu[l] && !reserviert(l) && (belegt == nil || !belegt(l)) {
				lokal = l
				break
			}
		}
		pw, err := Passphrase()
		if err != nil {
			return nil, err
		}
		neu[lokal] = true
		out = append(out, Zugang{Adresse: lokal + "@" + domain, Passwort: pw})
	}
	return out, nil
}

// reserviert sind Lokalteile, die nie gewürfelt werden dürfen (SPEC.md 15.1).
func reserviert(l string) bool {
	switch l {
	case "postmaster", "abuse", "hostmaster", "webmaster", "admin", "root", "mailer-daemon", "noreply", "no-reply":
		return true
	}
	return false
}

// PruefeAblauf prüft ein Ablaufdatum (letzter gültiger Tag) gegen heute in
// Europe/Berlin: frühestens morgen, höchstens ein Jahr ab heute.
func PruefeAblauf(ablauf, jetzt time.Time, loc *time.Location) error {
	heute := tag(jetzt.In(loc))
	a := tag(ablauf.In(loc))
	if !a.After(heute) {
		return errors.New("das Ablaufdatum muss frühestens morgen sein")
	}
	if a.After(heute.AddDate(1, 0, 0)) {
		return errors.New("das Ablaufdatum darf höchstens ein Jahr in der Zukunft liegen")
	}
	return nil
}

// SperrZeitpunkt ist 00:00 Uhr des Tages nach dem Ablaufdatum in loc; ab
// dann sind Anmeldung und Versand gesperrt (SPEC.md 15.7). Über
// Sommerzeitwechsel hinweg zählt der Kalendertag, nicht 24 Stunden.
func SperrZeitpunkt(ablauf time.Time, loc *time.Location) time.Time {
	a := ablauf.In(loc)
	return time.Date(a.Year(), a.Month(), a.Day()+1, 0, 0, 0, 0, loc)
}

func tag(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// AnzahlNamen liefert die Größe der Namenslisten (für Anzeige und Tests).
func AnzahlNamen() (vor, nach, worte int) { return len(vornamen), len(nachnamen), len(woerter) }
