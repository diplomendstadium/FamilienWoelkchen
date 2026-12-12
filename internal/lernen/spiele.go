package lernen

// Spielregeln, die der Server selbst nachrechnet (SPEC.md 10.5): gültige
// Aufgaben- und Fragen-IDs, Abzeichen, Sterne und Kronen. Die Regeln stimmen
// mit den Seiten überein (einmaleins.html: badgeForStats und
// progressFromStats; erdkundig.html: evaluateAwards); Tests halten beide
// Seiten fest.

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
)

// --- 1x1-Trainer ---------------------------------------------------------

// Zahlenräume des 1x1-Trainers.
const (
	eeKleinMax = 10 // kleines Einmaleins 1 … 10
	eeGrossMin = 11 // Reihen des großen Einmaleins 11 … 20
	eeGrossMax = 20
)

var eeMuster = regexp.MustCompile(`^(mul|div)-([1-9][0-9]{0,2})-([1-9][0-9]?)$`)

// EEAufgabe ist eine gültige Aufgabe des 1x1-Trainers.
type EEAufgabe struct {
	ID       string
	Mal      bool
	A, B     int // Faktoren (a × b); bei Geteilt (a·b) ÷ a = b
	Ergebnis int
}

// Ring ist der größte Faktor der Aufgabe.
func (t EEAufgabe) Ring() int { return max(t.A, t.B) }

// EEAufgabeLesen prüft eine Aufgaben-ID: „mul-a-b“ für a × b und
// „div-x-a“ für x ÷ a mit x = a·b, Faktoren jeweils 1 … 20, ohne führende
// Nullen.
func EEAufgabeLesen(id string) (EEAufgabe, bool) {
	m := eeMuster.FindStringSubmatch(id)
	if m == nil {
		return EEAufgabe{}, false
	}
	x, _ := strconv.Atoi(m[2])
	y, _ := strconv.Atoi(m[3])
	ok := func(n int) bool { return n >= 1 && n <= eeGrossMax }
	if m[1] == "mul" {
		if !ok(x) || !ok(y) {
			return EEAufgabe{}, false
		}
		return EEAufgabe{ID: id, Mal: true, A: x, B: y, Ergebnis: x * y}, true
	}
	if !ok(y) || x%y != 0 || !ok(x/y) {
		return EEAufgabe{}, false
	}
	return EEAufgabe{ID: id, Mal: false, A: y, B: x / y, Ergebnis: x / y}, true
}

// eeKleineMal sind die 100 Malaufgaben des kleinen Einmaleins (Abzeichen).
var eeKleineMal = func() []string {
	var l []string
	for a := 1; a <= eeKleinMax; a++ {
		for b := 1; b <= eeKleinMax; b++ {
			l = append(l, fmt.Sprintf("mul-%d-%d", a, b))
		}
	}
	return l
}()

// eeReihe liefert alle Mal- und Geteiltaufgaben der Reihe n (größter Faktor n).
func eeReihe(n int) []string {
	var l []string
	for a := 1; a <= n; a++ {
		for b := 1; b <= n; b++ {
			if max(a, b) != n {
				continue
			}
			l = append(l, fmt.Sprintf("mul-%d-%d", a, b), fmt.Sprintf("div-%d-%d", a*b, a))
		}
	}
	return l
}

var eeReihen = func() map[int][]string {
	m := map[int][]string{}
	for n := eeGrossMin; n <= eeGrossMax; n++ {
		m[n] = eeReihe(n)
	}
	return m
}()

// Abzeichen des 1x1-Trainers (Stufen wie in der Seite).
const (
	EEDaumenSW = "thumbsBw"
	EEDaumen   = "thumbs"
	EESilber   = "silver"
	EEGold     = "gold"
)

// EEZaehler ist der für die Wertung nötige Stand einer Aufgabe.
type EEZaehler struct{ Beantwortet, Richtig int }

// EEWertung berechnet Abzeichen und Sterne aus den Aufgabenständen:
// Daumen schwarz-weiß ab 25, blau ab 50, Silber ab 90 beantworteten der
// 100 kleinen Malaufgaben, Gold, wenn jede davon mindestens einmal richtig
// war; mit Gold je ein Stern für jede lückenlos geschaffte Reihe ab 11.
func EEWertung(stand map[string]EEZaehler) (abzeichen string, sterne int) {
	beantwortet, richtig := 0, 0
	for _, id := range eeKleineMal {
		z := stand[id]
		if z.Beantwortet > 0 {
			beantwortet++
		}
		if z.Richtig > 0 {
			richtig++
		}
	}
	n := len(eeKleineMal)
	switch {
	case richtig == n:
		abzeichen = EEGold
	case beantwortet >= (n*90+99)/100:
		abzeichen = EESilber
	case beantwortet >= (n*50+99)/100:
		abzeichen = EEDaumen
	case beantwortet >= (n*25+99)/100:
		abzeichen = EEDaumenSW
	}
	if abzeichen != EEGold {
		return abzeichen, 0
	}
	for r := eeGrossMin; r <= eeGrossMax; r++ {
		for _, id := range eeReihen[r] {
			if stand[id].Richtig == 0 {
				return abzeichen, sterne
			}
		}
		sterne++
	}
	return abzeichen, sterne
}

// EESterneMax ist die Zahl der Reihen des großen Einmaleins.
const EESterneMax = eeGrossMax - eeGrossMin + 1

// --- Erdkundig -----------------------------------------------------------

//go:embed erdkundig_katalog.json
var erdKatalogJSON []byte

type erdVariante struct {
	ID      string   `json:"id"`
	Extreme bool     `json:"extreme"`
	Fragen  []string `json:"fragen"`
}

type erdKatalogDatei struct {
	Varianten []erdVariante `json:"varianten"`
}

// erdKatalog ist der Fragenkatalog von Erdkundig (tools/erdkundig-katalog.mjs).
type erdKatalog struct {
	varianten   []erdVariante // nur Spielarten mit Abzeichen (ohne Extreme)
	frage       map[string]bool
	alle        int
	kroneSW     int
	kroneSilber int
}

var erdkundig = func() *erdKatalog {
	var d erdKatalogDatei
	if err := json.Unmarshal(erdKatalogJSON, &d); err != nil {
		panic("Erdkundig-Katalog unlesbar: " + err.Error())
	}
	k := &erdKatalog{frage: map[string]bool{}}
	for _, v := range d.Varianten {
		for _, q := range v.Fragen {
			if len(q) > 64 || k.frage[q] {
				panic("Erdkundig-Katalog: ungültige oder doppelte Frage " + q)
			}
			k.frage[q] = true
		}
		if !v.Extreme {
			k.varianten = append(k.varianten, v)
		}
	}
	k.alle = len(k.frage)
	k.kroneSW = (k.alle + 3) / 4
	k.kroneSilber = k.alle/2 + 1
	if k.alle == 0 {
		panic("Erdkundig-Katalog leer")
	}
	return k
}()

// ErdFrageGueltig meldet, ob eine Fragen-ID im Katalog steht.
func ErdFrageGueltig(id string) bool { return erdkundig.frage[id] }

// ErdVarianteGueltig meldet, ob v eine Spielart mit Abzeichen ist.
func ErdVarianteGueltig(v string) bool {
	for _, x := range erdkundig.varianten {
		if x.ID == v {
			return true
		}
	}
	return false
}

// Kronen von Erdkundig.
const (
	ErdKroneSW     = "bw"
	ErdKroneSilber = "silver"
	ErdKroneGold   = "gold"
)

// ErdWertung bestimmt aus dem Stand „zuletzt richtig“ je Frage die aktuell
// gehaltenen Abzeichen (jede Frage der Spielart zuletzt richtig) und die
// Kronen, die damit erreicht sind (schwarz-weiß ab einem Viertel, Silber ab
// mehr als der Hälfte zuletzt richtiger Fragen, Gold mit allen Abzeichen).
// Erreichte Kronen behält der Speicher dauerhaft.
func ErdWertung(zuletztRichtig map[string]bool) (abzeichen []string, kronen []string) {
	richtig := 0
	for q, ok := range zuletztRichtig {
		if ok && erdkundig.frage[q] {
			richtig++
		}
	}
	alle := true
	for _, v := range erdkundig.varianten {
		voll := len(v.Fragen) > 0
		for _, q := range v.Fragen {
			if !zuletztRichtig[q] {
				voll = false
				break
			}
		}
		if voll {
			abzeichen = append(abzeichen, v.ID)
		} else {
			alle = false
		}
	}
	if richtig >= erdkundig.kroneSW {
		kronen = append(kronen, ErdKroneSW)
	}
	if richtig >= erdkundig.kroneSilber {
		kronen = append(kronen, ErdKroneSilber)
	}
	if alle {
		kronen = append(kronen, ErdKroneGold)
	}
	return abzeichen, kronen
}

// --- Übungstage ----------------------------------------------------------

// Serie zählt lückenlose Übungstage bis heute; ist heute noch kein
// Übungstag, zählt sie bis gestern (wie in beiden Seiten).
func Serie(tage map[string]bool, heute string) int {
	t := heute
	if !tage[t] {
		t = Vortag(t)
	}
	n := 0
	for t != "" && tage[t] {
		n++
		t = Vortag(t)
	}
	return n
}
