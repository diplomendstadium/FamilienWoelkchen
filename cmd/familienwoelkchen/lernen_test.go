package main

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lernen"
)

// Aufträge der Lernspiele (SPEC.md 10.5): Ereignisse, Abkürzungsprüfung
// bei geänderter Erreichbarkeit und tägliche Nachprüfung ohne DNS.
func TestLernenAuftraege(t *testing.T) {
	db, err := betriebdb.Open(filepath.Join(t.TempDir(), "betrieb.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	l := &laufzeit{db: db, js: &job.Store{DB: db}, ev: ereignis.New(db, nil)}
	ctx := context.Background()
	alt := []any{lernenInstallation, lernenAnwenden, lernenZertifikat, lernenAnwaehlen, lernenAbwaehlen, lernenGewaehlt, lernenVorher, lernenCacheLeeren}
	defer func() {
		lernenInstallation = alt[0].(func() (*install.State, error))
		lernenAnwenden = alt[1].(func(context.Context, *install.State, bool) (lernen.Pruefung, error))
		lernenZertifikat = alt[2].(func(context.Context, *install.State, time.Duration) bool)
		lernenAnwaehlen = alt[3].(func(context.Context, *install.State, func(int)) (lernen.Pruefung, error))
		lernenAbwaehlen = alt[4].(func(context.Context, *install.State, func(int)) error)
		lernenGewaehlt = alt[5].(func() bool)
		lernenVorher = alt[6].(func() lernen.Pruefung)
		lernenCacheLeeren = alt[7].(func(context.Context, string) error)
	}()
	var geleert []string
	lernenCacheLeeren = func(_ context.Context, d string) error { geleert = append(geleert, d); return nil }
	st := &install.State{}
	st.Inputs.Domain = "familie.test"
	lernenInstallation = func() (*install.State, error) { return st, nil }
	gewaehlt, vorher, ergebnis := true, lernen.Pruefung{}, lernen.Pruefung{}
	var anwendenFehler error
	zertifikat := 0
	lernenGewaehlt = func() bool { return gewaehlt }
	lernenVorher = func() lernen.Pruefung { return vorher }
	lernenAnwenden = func(context.Context, *install.State, bool) (lernen.Pruefung, error) {
		return ergebnis, anwendenFehler
	}
	lernenZertifikat = func(context.Context, *install.State, time.Duration) bool { zertifikat++; return true }
	lernenAnwaehlen = func(_ context.Context, _ *install.State, s func(int)) (lernen.Pruefung, error) {
		s(0)
		gewaehlt = true
		return ergebnis, anwendenFehler
	}
	lernenAbwaehlen = func(_ context.Context, _ *install.State, s func(int)) error {
		s(0)
		gewaehlt = false
		return anwendenFehler
	}
	offen := func(code string) int {
		r, _ := l.ev.Offen(ctx, code)
		return len(r)
	}
	abkuerzungsAuftraege := func() int {
		js, _ := l.js.Liste(ctx, 50)
		n := 0
		for _, j := range js {
			if j.Art == "abkuerzungen" {
				n++
			}
		}
		return n
	}
	pruefen := func() string {
		z, _, _ := lernenPruefenAusfuehren(ctx, l, job.Job{ID: 1, Art: "lernen-pruefen"})
		return z
	}

	// Gewählt, DNS fehlt: Hinweis offen, keine Abkürzungsprüfung.
	if pruefen() != job.Succeeded || offen("LERNEN_DNS") != 1 || abkuerzungsAuftraege() != 0 || zertifikat != 0 {
		t.Fatalf("ohne DNS: dns=%d abk=%d zert=%d", offen("LERNEN_DNS"), abkuerzungsAuftraege(), zertifikat)
	}
	if len(geleert) != 1 || geleert[0] != "familie.test" {
		t.Fatalf("Cache vor der Prüfung nicht geleert: %v", geleert)
	}
	// Tägliche Nachprüfung: einmal je Tag, solange das DNS fehlt.
	now := time.Date(2026, 12, 12, 4, 0, 0, 0, time.UTC)
	lernenPlanen(ctx, l, now, "2026-12-12")
	lernenPlanen(ctx, l, now, "2026-12-12")
	if j, err := l.js.Letzter(ctx, "lernen-pruefen"); err != nil || j.Herkunft != "zeitplan" {
		t.Fatalf("Planung: %+v %v", j, err)
	}
	js, _ := l.js.Liste(ctx, 50)
	if len(js) != 1 {
		t.Fatalf("doppelt geplant: %d Aufträge", len(js))
	}
	l.js.Abschluss(ctx, js[0].ID, job.Succeeded, "", "")

	// DNS kommt: Hinweis behoben, Zertifikat geprüft, Abkürzungen geprüft.
	ergebnis = lernen.Pruefung{Aktiv: true}
	if pruefen() != job.Succeeded || offen("LERNEN_DNS") != 0 || zertifikat != 1 || abkuerzungsAuftraege() != 1 {
		t.Fatalf("mit DNS: dns=%d zert=%d abk=%d", offen("LERNEN_DNS"), zertifikat, abkuerzungsAuftraege())
	}
	// Aktiv: keine Planung mehr.
	vorher = ergebnis
	lernenPlanen(ctx, l, now.Add(24*time.Hour), "2026-12-13")
	if j, _ := l.js.Letzter(ctx, "lernen-pruefen"); j.ID != js[0].ID {
		t.Fatal("aktiv und trotzdem geplant")
	}

	// Fehler beim Anwenden: LERNEN_FEHLER, beim nächsten Erfolg behoben.
	anwendenFehler = errors.New("caddy")
	if pruefen() != job.Failed || offen("LERNEN_FEHLER") != 1 {
		t.Fatal("Fehler nicht gemeldet")
	}
	anwendenFehler = nil

	// Abwahl: alle Hinweise behoben, Abgewählt offen, Abkürzungen geprüft.
	z, _, _ := lernenAbwahlAusfuehren(ctx, l, job.Job{ID: 2, Art: "lernen-abwahl"})
	if z != job.Succeeded || gewaehlt || offen("LERNEN_FEHLER") != 0 || offen("LERNEN_ABGEWAEHLT") != 1 || abkuerzungsAuftraege() < 1 {
		t.Fatalf("Abwahl: %s fehler=%d abgew=%d", z, offen("LERNEN_FEHLER"), offen("LERNEN_ABGEWAEHLT"))
	}
	// Abgewählt: keine Planung, Prüfen hält keinen DNS-Hinweis offen.
	vorher, ergebnis = lernen.Pruefung{}, lernen.Pruefung{}
	if pruefen() != job.Succeeded || offen("LERNEN_DNS") != 0 {
		t.Fatal("DNS-Hinweis trotz Abwahl")
	}

	// Wieder wählen ohne DNS: Gewählt offen, Abgewählt behoben, DNS-Hinweis offen.
	z, _, _ = lernenAnwahlAusfuehren(ctx, l, job.Job{ID: 3, Art: "lernen-anwahl"})
	if z != job.Succeeded || !gewaehlt || offen("LERNEN_ABGEWAEHLT") != 0 || offen("LERNEN_GEWAEHLT") != 1 || offen("LERNEN_DNS") != 1 {
		t.Fatalf("Anwahl: %s abgew=%d gew=%d dns=%d", z, offen("LERNEN_ABGEWAEHLT"), offen("LERNEN_GEWAEHLT"), offen("LERNEN_DNS"))
	}
	if geleert[len(geleert)-1] != "familie.test" || len(geleert) < 3 {
		t.Fatalf("Cache vor der Anwahl nicht geleert: %v", geleert)
	}
}
