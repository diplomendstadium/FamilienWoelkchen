package lernen

// Feste Sperrliste für Benutzernamen (SPEC.md 10.5): beleidigende,
// diskriminierende und fäkalsprachliche Wörter auf Deutsch und Englisch.
// Verglichen wird in einer eigenen, groben Form: Kleinbuchstaben, Umlaute
// ausgeschrieben, Ziffern als die Buchstaben gelesen, für die sie oft
// stehen (0→o, 1→i, 3→e, 4→a, 5→s, 7→t, 8→b, 9→g), Binde- und Unterstriche
// entfernt und wiederholte Buchstaben zusammengezogen. So rutscht „Sch31ße“
// nicht durch.
//
// Eindeutige Wörter sind auch als Teil eines Namens gesperrt. Wörter, die in
// harmlosen Namen vorkommen (etwa „arsch“ in „Barsch“), sind nur gesperrt,
// wenn sie der ganze Name sind. Eine Liste kann nie vollständig sein; der
// Admin kann jedes Konto sofort löschen.

import "strings"

// teilwoerter sind auch als Teil eines Namens gesperrt.
var teilwoerter = []string{
	// Fäkal- und Sexualsprache
	"scheisse", "scheiss", "kacke", "kacka", "kackwurst", "pisse", "pissen", "kotze", "kotzen", "furz", "rotze",
	"arschloch", "arschgeige", "arschgesicht", "arschkriecher", "ficken", "fick", "gefickt", "wichser", "wichse", "wixer",
	"fotze", "pimmel", "titten", "möpse", "nutte", "hurensohn", "hure", "schlampe", "porno", "vagina", "penis",
	"bumsen", "sperma", "orgasmus",
	// Beleidigungen
	"missgeburt", "spasti", "spast", "vollidiot", "idiot", "trottel", "dummkopf", "blödmann", "bloedmann", "vollpfosten",
	"hackfresse", "drecksau", "dreckssau", "sauhund", "mistkerl", "miststück", "penner", "opfer", "loser", "versager",
	"schwuchtel", "tunte", "kanake", "zigeuner", "neger", "nigger", "nigga",
	// Gewalt und Nationalsozialismus
	"hitler", "siegheil", "heilhitler", "hakenkreuz", "auschwitz", "holocaust", "töten", "toeten",
	"mörder", "killer", "vergewaltig",
	// Englisch
	"fuck", "fucker", "shit", "bitch", "asshole", "arsehole", "cunt", "pussy", "whore", "slut", "bastard", "wanker",
	"retard", "dickhead", "motherf", "porn",
}

// ganzwoerter sind nur gesperrt, wenn sie der ganze Name sind.
var ganzwoerter = []string{
	"arsch", "ass", "dick", "cock", "sex", "sexy", "schwul", "lesbe", "transe", "behindert", "mongo", "depp", "dumm",
	"doof", "blöd", "bloed", "pups", "pipi", "popo", "muschi", "schwanz", "eier", "busen", "nackt", "kot", "mist",
	"homo", "nazi", "nazis", "blasen", "schwein", "sau", "affe", "fett", "fettsack", "heil", "sieg", "admin", "administrator", "hausmeister",
	"lehrer", "lehrerin", "moderator", "system", "root",
}

var teilGrob, ganzGrob = grobListe(teilwoerter), grobListe(ganzwoerter)

func grobListe(l []string) []string {
	out := make([]string, 0, len(l))
	for _, w := range l {
		if g := grob(w); g != "" {
			out = append(out, g)
		}
	}
	return out
}

// grob ist die Vergleichsform der Sperrliste.
func grob(s string) string {
	var b strings.Builder
	var letzte rune
	schreibe := func(r rune) {
		if r != letzte {
			b.WriteRune(r)
			letzte = r
		}
	}
	for _, r := range strings.ToLower(NameBereinigen(s)) {
		switch r {
		case 'ä':
			schreibe('a')
			schreibe('e')
		case 'ö':
			schreibe('o')
			schreibe('e')
		case 'ü':
			schreibe('u')
			schreibe('e')
		case 'ß':
			schreibe('s')
		case '-', '_', ' ':
		case '0':
			schreibe('o')
		case '1':
			schreibe('i')
		case '3':
			schreibe('e')
		case '4':
			schreibe('a')
		case '5':
			schreibe('s')
		case '7':
			schreibe('t')
		case '8':
			schreibe('b')
		case '9':
			schreibe('g')
		default:
			schreibe(r)
		}
	}
	return b.String()
}

// Gesperrt meldet, ob ein Name ein Wort der Sperrliste enthält.
func Gesperrt(name string) bool {
	g := grob(name)
	for _, w := range teilGrob {
		if strings.Contains(g, w) {
			return true
		}
	}
	for _, w := range ganzGrob {
		if g == w {
			return true
		}
	}
	return false
}
