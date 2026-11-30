package wartungsplan

import (
	"testing"
	"time"
)

func TestTaeglichUndNachholen(t *testing.T) {
	at := func(s string) time.Time { x, _ := time.ParseInLocation("2006-01-02 15:04", s, Berlin); return x }
	if Faellig(at("2026-12-01 03:59"), "04:00", "2026-11-30") || !Faellig(at("2026-12-01 04:00"), "04:00", "2026-11-30") {
		t.Fatal("Uhrzeit")
	}
	if Faellig(at("2026-12-01 13:00"), "04:00", "2026-12-01") {
		t.Fatal("zweiter Lauf am selben Tag")
	}
	// Server war um 04:00 aus: Lauf wird beim nächsten Start nachgeholt.
	if !Faellig(at("2026-12-01 09:17"), "04:00", "2026-11-29") {
		t.Fatal("verpasster Lauf")
	}
	if Faellig(at("2026-12-01 23:00"), "kaputt", "2026-12-01") || !Faellig(at("2026-12-02 04:00"), "kaputt", "2026-12-01") {
		t.Fatal("Rückfall auf 04:00")
	}
}

func TestSommerzeitKeinDoppellauf(t *testing.T) {
	// Ende der Sommerzeit am 25.10.2026: 03:00 MESZ → 02:00 MEZ; Lauf um 02:30
	// existiert zweimal. Je Berliner Tag gibt es trotzdem nur einen Lauf.
	letzter := "2026-10-24"
	laeufe := 0
	for m := 0; m < 6*60; m++ {
		now := time.Date(2026, 10, 24, 22, 0, 0, 0, time.UTC).Add(time.Duration(m) * time.Minute)
		if Faellig(now, "02:30", letzter) {
			laeufe++
			letzter = Tag(now)
		}
	}
	if laeufe != 1 {
		t.Fatalf("%d Läufe in der Nacht der Zeitumstellung", laeufe)
	}
	// Beginn der Sommerzeit am 29.03.2026: 02:00 → 03:00, 02:30 gibt es nicht.
	// Der Lauf findet trotzdem statt (ab 03:00 MESZ).
	letzter, laeufe = "2026-03-28", 0
	for m := 0; m < 6*60; m++ {
		now := time.Date(2026, 3, 28, 23, 0, 0, 0, time.UTC).Add(time.Duration(m) * time.Minute)
		if Faellig(now, "02:30", letzter) {
			laeufe++
			letzter = Tag(now)
		}
	}
	if laeufe != 1 {
		t.Fatalf("%d Läufe bei Beginn der Sommerzeit", laeufe)
	}
}
