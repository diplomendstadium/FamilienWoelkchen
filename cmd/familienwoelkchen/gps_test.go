package main

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/gps"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
)

// Aufträge von GPS (SPEC.md 10.8): Ereignisse, Karte und Zeitplan.
func TestGPSAuftraege(t *testing.T) {
	db, err := betriebdb.Open(filepath.Join(t.TempDir(), "betrieb.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	l := &laufzeit{db: db, js: &job.Store{DB: db}, ev: ereignis.New(db, nil)}
	ctx := context.Background()
	a1, a2, a3, a4, a5, a6, a7, a8, a9, a10 := gpsInstallation, gpsAnwenden, gpsZertifikat, gpsAnwaehlen, gpsAbwaehlen, gpsKarteLaden, gpsGewaehlt, gpsKarteAktuell, gpsVorher, gpsCacheLeeren
	defer func() {
		gpsInstallation, gpsAnwenden, gpsZertifikat, gpsAnwaehlen, gpsAbwaehlen, gpsKarteLaden, gpsGewaehlt, gpsKarteAktuell, gpsVorher, gpsCacheLeeren = a1, a2, a3, a4, a5, a6, a7, a8, a9, a10
	}()
	st := &install.State{}
	st.Inputs.Domain = "familie.test"
	gewaehlt, karteDa, erg := false, false, gps.Pruefung{}
	var anwFehler, karteFehler error
	gpsInstallation = func() (*install.State, error) { return st, nil }
	gpsAnwenden = func(context.Context, *install.State, bool) (gps.Pruefung, error) { return erg, anwFehler }
	gpsZertifikat = func(context.Context, *install.State, time.Duration) bool { return true }
	gpsAnwaehlen = func(_ context.Context, _ *install.State, wahl map[string]bool, trotz bool, s func(int)) (gps.Pruefung, error) {
		if anwFehler == nil {
			gewaehlt = true
		}
		return erg, anwFehler
	}
	gpsAbwaehlen = func(context.Context, *install.State, func(int)) error { gewaehlt = false; return anwFehler }
	gpsKarteLaden = func(_ context.Context, beat func(int64)) error {
		beat(gps.SollKarte().Bytes / 2)
		karteDa = karteFehler == nil
		return karteFehler
	}
	gpsGewaehlt = func() bool { return gewaehlt }
	gpsKarteAktuell = func() bool { return karteDa }
	gpsVorher = func() gps.Pruefung { return erg }
	gpsCacheLeeren = func(context.Context, string) error { return nil }
	offen := func(code string) bool { r, _ := l.ev.Offen(ctx, code); return len(r) > 0 }
	soll := func(was string, codes ...string) {
		t.Helper()
		m := map[string]bool{}
		for _, c := range codes {
			m[c] = true
		}
		for _, c := range []string{"GPS_DNS", "GPS_FEHLER", "GPS_KARTE", "GPS_GEWAEHLT", "GPS_ABGEWAEHLT", "GPS_UPDATE_AUS"} {
			if offen(c) != m[c] {
				t.Errorf("%s: %s offen=%v", was, c, offen(c))
			}
		}
	}
	geplant := func(art string) int {
		js, _ := l.js.Liste(ctx, 50)
		n := 0
		for _, j := range js {
			if j.Art == art {
				n++
				l.js.Abschluss(ctx, j.ID, job.Succeeded, "", "")
			}
		}
		return n
	}
	now := time.Date(2026, 12, 26, 4, 0, 0, 0, time.UTC)

	// Update ohne Voraussetzung: Hinweis, keine Karte.
	erg.Grund = "Der DNS-Eintrag fehlt."
	gpsPlanen(ctx, l, now, "2026-12-26")
	soll("Update", "GPS_UPDATE_AUS")
	if geplant("gps-karte") != 0 {
		t.Error("Karte ohne Wahl geplant")
	}
	// Anwahl scheitert, dann gelingt sie ohne DNS und ohne Karte.
	erg, anwFehler = gps.Pruefung{}, errors.New("x")
	if z, _, _ := gpsAnwahlAusfuehren(ctx, l, job.Job{ID: 1}); z != job.Failed {
		t.Error(z)
	}
	anwFehler, karteFehler = nil, errors.New("Netz")
	if z, _, _ := gpsAnwahlAusfuehren(ctx, l, job.Job{ID: 1}); z != job.Succeeded {
		t.Error("fehlende Karte hält die Wahl auf")
	}
	soll("Anwahl", "GPS_GEWAEHLT", "GPS_DNS", "GPS_KARTE")
	// Der Zeitplan versucht die Karte einmal je Stunde.
	in2h := time.Now().Add(2 * time.Hour)
	gpsPlanen(ctx, l, in2h, "2026-12-27")
	if n := geplant("gps-karte"); n != 1 {
		t.Error("Karte nicht geplant", n)
	}
	gpsPlanen(ctx, l, in2h, "2026-12-27")
	if n := geplant("gps-karte"); n != 1 {
		t.Error("Karte doppelt geplant", n)
	}
	if geplant("gps-pruefen") != 1 {
		t.Error("tägliche DNS-Prüfung fehlt")
	}
	karteFehler = nil
	if z, _, _ := gpsKarteAusfuehren(ctx, l, job.Job{ID: 1}); z != job.Succeeded {
		t.Error(z)
	}
	erg.Aktiv = true
	if z, _, e := gpsPruefenAusfuehren(ctx, l, job.Job{ID: 1}); z != job.Succeeded || e == "" {
		t.Error(z, e)
	}
	soll("eingerichtet", "GPS_GEWAEHLT")
	anwFehler = errors.New("caddy")
	gpsPruefenAusfuehren(ctx, l, job.Job{ID: 1})
	soll("Fehler", "GPS_GEWAEHLT", "GPS_FEHLER")
	anwFehler = nil
	if z, _, _ := gpsAbwahlAusfuehren(ctx, l, job.Job{ID: 1}); z != job.Succeeded {
		t.Error(z)
	}
	soll("Abwahl", "GPS_ABGEWAEHLT")
	if z, _, _ := gpsKarteAusfuehren(ctx, l, job.Job{ID: 1}); z != job.Failed {
		t.Error("Karte trotz Abwahl geladen")
	}
}
