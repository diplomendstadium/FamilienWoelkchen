package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/broker"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
)

// Nextcloud nachträglich wählen und abwählen (v2.1): Größe gilt einmal,
// Arbeitsspeicher wird geprüft, der Installer bekommt --mit-nextcloud und
// die Größe, ein fehlender Hausmeister steht im Ergebnis.
func TestNextcloudWahlAuftraege(t *testing.T) {
	db, err := betriebdb.Open(filepath.Join(t.TempDir(), "betrieb.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	l := &laufzeit{db: db, js: &job.Store{DB: db}, ev: ereignis.New(db, nil)}
	ctx := context.Background()
	alt := []any{ncMem, ncInstalliertJetzt, ncHausmeisterDa, ncAbwaehlen, ncZustand, ncWeitere, installerAufruf, plattenplanFrei}
	defer func() {
		ncMem = alt[0].(func() (uint64, error))
		ncInstalliertJetzt = alt[1].(func() bool)
		ncHausmeisterDa = alt[2].(func(context.Context) (bool, error))
		ncAbwaehlen = alt[3].(func(context.Context, func(int)) error)
		ncZustand = alt[4].(func() (*install.State, error))
		ncWeitere = alt[5].(func() map[string]bool)
		installerAufruf = alt[6].(func(context.Context, func(), ...string) (int, string, error))
		plattenplanFrei = alt[7].(func() (uint64, error))
	}()
	st := &install.State{Phase: install.PhaseComplete, Steps: map[string]string{}}
	st.Inputs.Domain, st.Inputs.OhneNextcloud, st.Inputs.Etherpad, st.Inputs.DNSFilter = "familie.test", true, true, true
	ncZustand = func() (*install.State, error) { k := *st; return &k, nil }
	ncWeitere = func() map[string]bool {
		return map[string]bool{"lernspiele": true, "torfreigaben": true, "xmpp": true, "gps": true}
	}
	installiert := false
	ncInstalliertJetzt = func() bool { return installiert }
	ncHausmeisterDa = func(context.Context) (bool, error) { return false, nil }
	plattenplanFrei = func() (uint64, error) { return 0, errors.New("x") }
	var aufrufe [][]string
	code := install.ExitOK
	installerAufruf = func(_ context.Context, _ func(), args ...string) (int, string, error) {
		aufrufe = append(aufrufe, args)
		if code == install.ExitOK {
			installiert, st.Inputs.OhneNextcloud = true, false
		}
		return code, "", nil
	}
	starte := func(art, wert string) job.Job {
		t.Helper()
		if wert != "" {
			betriebdb.SetzeEinstellung(ctx, db, broker.SchluesselNextcloudGB, wert, time.Now())
		}
		id, err := l.js.Anlegen(ctx, art, "admin")
		if err != nil {
			t.Fatal(err)
		}
		for _, z := range []string{job.Preflight, job.Running} {
			if err := l.js.Setze(ctx, id, z); err != nil {
				t.Fatal(err)
			}
		}
		j, _ := l.js.Holen(ctx, id)
		return j
	}
	abschliessen := func(j job.Job, z, c, e string) {
		if err := l.js.Abschluss(ctx, j.ID, z, c, e); err != nil {
			t.Fatal(err)
		}
	}

	// 2-GB-Server mit allen übrigen Komponenten: Nextcloud passt nicht.
	ncMem = func() (uint64, error) { return 1945 << 20, nil }
	j := starte("nextcloud-anwahl", "8")
	if z, c, e := nextcloudAnwahlAusfuehren(ctx, l, j, func() {}); z != job.Failed || c != "NEXTCLOUD_RAM" || !strings.Contains(e, "Arbeitsspeicher") {
		t.Fatalf("RAM: %s %s %s", z, c, e)
	} else {
		abschliessen(j, z, c, e)
	}
	if len(aufrufe) != 0 || betriebdb.Einstellung(ctx, db, broker.SchluesselNextcloudGB, "") != "" {
		t.Fatal("Installer trotz RAM-Mangel gestartet oder Größe nicht verbraucht")
	}
	// Ohne gemerkte Größe: Fehler ohne Installer.
	j = starte("nextcloud-anwahl", "")
	if z, c, _ := nextcloudAnwahlAusfuehren(ctx, l, j, func() {}); z != job.Failed || c != "NEXTCLOUD_ANWAHL_FEHLER" || len(aufrufe) != 0 {
		t.Fatalf("ohne Größe: %s %s", z, c)
	} else {
		abschliessen(j, z, c, "")
	}
	// Vorprüfung gescheitert.
	ncMem = func() (uint64, error) { return 3900 << 20, nil }
	code = install.ExitPreflight
	j = starte("nextcloud-anwahl", "8")
	if z, c, _ := nextcloudAnwahlAusfuehren(ctx, l, j, func() {}); z != job.Failed || c != "NEXTCLOUD_VORPRUEFUNG" {
		t.Fatalf("Vorprüfung: %s %s", z, c)
	} else {
		abschliessen(j, z, c, "")
	}
	// Erfolg: Installer mit --mit-nextcloud und Größe, Ereignis, Hinweis.
	code = install.ExitOK
	j = starte("nextcloud-anwahl", "8")
	z, c, e := nextcloudAnwahlAusfuehren(ctx, l, j, func() {})
	if z != job.Succeeded || !strings.Contains(e, "hausmeister_fehlt") {
		t.Fatalf("Erfolg: %s %s %s", z, c, e)
	}
	abschliessen(j, z, c, e)
	if a := strings.Join(aufrufe[len(aufrufe)-1], " "); a != "install --mit-nextcloud --nextcloud-gb 8 --nicht-interaktiv --ohne-netzaenderung" {
		t.Fatalf("Installeraufruf %q", a)
	}
	if offen, _ := l.ev.Offen(ctx, "NEXTCLOUD_GEWAEHLT"); len(offen) == 0 {
		t.Error("Ereignis NEXTCLOUD_GEWAEHLT fehlt")
	}

	// Abwahl: nur wenn gewählt; danach Ereignis.
	var abgewaehlt bool
	ncAbwaehlen = func(_ context.Context, s func(int)) error { s(1); abgewaehlt = true; return nil }
	j = starte("nextcloud-abwahl", "")
	if z, c, _ := nextcloudAbwahlAusfuehren(ctx, l, j); z != job.Succeeded || !abgewaehlt {
		t.Fatalf("Abwahl: %s %s", z, c)
	} else {
		abschliessen(j, z, c, "")
	}
	st.Inputs.OhneNextcloud = true
	j = starte("nextcloud-abwahl", "")
	if z, c, _ := nextcloudAbwahlAusfuehren(ctx, l, j); z != job.Failed || c != "NEXTCLOUD_NICHT_GEWAEHLT" {
		t.Fatalf("Abwahl ohne Wahl: %s %s", z, c)
	}
}
