package testadressen

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestListen(t *testing.T) {
	v, n, w := AnzahlNamen()
	if v < 400 || n < 600 {
		t.Fatalf("Namenslisten zu klein: %d Vornamen, %d Nachnamen", v, n)
	}
	if w != 7776 {
		t.Fatalf("Wortliste: %d Wörter", w)
	}
	for _, x := range append(append([]string{}, vornamen...), nachnamen...) {
		if !regexp.MustCompile(`^[a-z]{2,}$`).MatchString(x) {
			t.Fatalf("Name %q nicht normalisiert", x)
		}
	}
	if e := EntropieBits(); e < 64 || e > 65 {
		t.Fatalf("Entropie %.1f", e)
	}
}

func TestNormalisiere(t *testing.T) {
	for in, want := range map[string]string{"Jürgen": "juergen", "Weiß": "weiss", "Bärbel": "baerbel", "René": "rene", " Köhler\r": "koehler"} {
		if got := Normalisiere(in); got != want {
			t.Errorf("%q: %q statt %q", in, got, want)
		}
	}
}

var adresseRE = regexp.MustCompile(`^[a-z]+([._-]?[a-z]+)?[0-9]{0,2}@familie\.test$`)

func TestErzeuge(t *testing.T) {
	belegt := map[string]bool{}
	formen := map[string]bool{}
	gesamt := 0
	for b := 0; b < 12; b++ { // 600 Adressen in zwölf Blöcken
		z, err := Erzeuge("familie.test", 50, func(l string) bool { return belegt[l] })
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range z {
			l := strings.TrimSuffix(x.Adresse, "@familie.test")
			if belegt[l] {
				t.Fatalf("Kollision %s", x.Adresse)
			}
			belegt[l] = true
			gesamt++
			if !adresseRE.MatchString(x.Adresse) {
				t.Fatalf("Adresse %q", x.Adresse)
			}
			switch {
			case strings.ContainsAny(l, "0123456789"):
				formen["zahl"] = true
			case strings.Contains(l, "_"):
				formen["_"] = true
			case strings.Contains(l, "-"):
				formen["-"] = true
			case strings.Contains(l, "."):
				formen["."] = true
			default:
				formen["zusammen"] = true
			}
			if ws := strings.Split(x.Passwort, "-"); len(ws) != PassphraseWoerter {
				t.Fatalf("Passphrase %q", x.Passwort)
			}
		}
	}
	if gesamt != 600 || len(formen) != 5 {
		t.Fatalf("%d Adressen, Formen %v", gesamt, formen)
	}
}

func TestErzeugeGrenzen(t *testing.T) {
	for _, n := range []int{0, 51, -1} {
		if _, err := Erzeuge("familie.test", n, nil); err == nil {
			t.Fatalf("Anzahl %d angenommen", n)
		}
	}
	if _, err := Erzeuge("", 1, nil); err == nil {
		t.Fatal("leere Domain angenommen")
	}
	if _, err := Erzeuge("familie.test", 1, func(string) bool { return true }); err != ErrBelegt {
		t.Fatalf("voll belegt: %v", err)
	}
}

func TestAblauf(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("Zeitzonendaten fehlen")
	}
	jetzt := time.Date(2026, 12, 3, 23, 30, 0, 0, loc)
	if PruefeAblauf(jetzt, jetzt, loc) == nil {
		t.Fatal("heute angenommen")
	}
	if err := PruefeAblauf(jetzt.AddDate(0, 0, 1), jetzt, loc); err != nil {
		t.Fatal(err)
	}
	if err := PruefeAblauf(jetzt.AddDate(1, 0, 0), jetzt, loc); err != nil {
		t.Fatal(err)
	}
	if PruefeAblauf(jetzt.AddDate(1, 0, 1), jetzt, loc) == nil {
		t.Fatal("über ein Jahr angenommen")
	}
	// Sommerzeitbeginn am 28. März 2027: Ablauf am 27. sperrt um 00:00 MEZ
	// des 28., Ablauf am 28. um 00:00 MESZ des 29.
	s := SperrZeitpunkt(time.Date(2027, 3, 27, 12, 0, 0, 0, loc), loc)
	if s.Format("2006-01-02 15:04 MST") != "2027-03-28 00:00 CET" {
		t.Fatal(s)
	}
	s = SperrZeitpunkt(time.Date(2027, 3, 28, 12, 0, 0, 0, loc), loc)
	if s.Format("2006-01-02 15:04 MST") != "2027-03-29 00:00 CEST" {
		t.Fatal(s)
	}
	// Ablauf am 31. Dezember sperrt am 1. Januar.
	if s := SperrZeitpunkt(time.Date(2027, 12, 31, 8, 0, 0, 0, loc), loc); s.Format("2006-01-02") != "2028-01-01" {
		t.Fatal(s)
	}
}

func TestBeispiele(t *testing.T) {
	z, err := Erzeuge("familie.test", 8, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range z {
		t.Logf("%-40s %s", x.Adresse, x.Passwort)
	}
}
