// Package wartungsplan berechnet, wann der tägliche Wartungslauf fällig ist
// (SPEC.md 18.4): einmal je Kalendertag in Europe/Berlin ab der eingestellten
// Uhrzeit. Ein verpasster Lauf wird beim nächsten Start nachgeholt; der
// Wechsel zwischen Sommer- und Winterzeit erzeugt keinen doppelten Lauf, weil
// der Berliner Kalendertag der Schlüssel ist.
package wartungsplan

import (
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // Europe/Berlin auch ohne Zeitzonendaten des Systems
)

// Standard ist die voreingestellte Uhrzeit.
const Standard = "04:00"

// Berlin ist die Zeitzone des Wartungsplans.
var Berlin = func() *time.Location {
	l, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		panic(err)
	}
	return l
}()

// Minuten liest "HH:MM" als Minuten nach Mitternacht.
func Minuten(s string) (int, bool) {
	h, m, ok := strings.Cut(s, ":")
	if !ok || len(h) != 2 || len(m) != 2 {
		return 0, false
	}
	hh, e1 := strconv.Atoi(h)
	mm, e2 := strconv.Atoi(m)
	if e1 != nil || e2 != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 {
		return 0, false
	}
	return hh*60 + mm, true
}

// Tag ist der Berliner Kalendertag.
func Tag(now time.Time) string { return now.In(Berlin).Format("2006-01-02") }

// Faellig meldet, ob der Lauf des heutigen Berliner Tages fällig ist: die
// Uhrzeit ist erreicht und heute lief noch keiner.
func Faellig(now time.Time, uhrzeit, letzterTag string) bool {
	uhr, ok := Minuten(uhrzeit)
	if !ok {
		uhr, _ = Minuten(Standard)
	}
	b := now.In(Berlin)
	return b.Hour()*60+b.Minute() >= uhr && Tag(now) != letzterTag
}
