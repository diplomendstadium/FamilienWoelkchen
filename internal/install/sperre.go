package install

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// sperrPfad: Nur ein Installer ändert den Server zugleich. Ein unterbrochenes
// Update nimmt der Jobausführer nicht zurück, solange einer läuft; eine
// Wiederherstellung nimmt die Sperre ebenfalls.
var sperrPfad = "/run/lock/familienwoelkchen-install.lock"

// jobsPfad: Installer und Jobausführer arbeiten nie gleichzeitig. Bis v2.6
// räumte der Jobausführer minütlich auf, während ein Installer Nextcloud
// entpackte, und löschte dabei dessen Arbeitsverzeichnis (Prüfung v2.6, H01).
// Liegt in /run, wo nur root Dateien anlegen kann.
var jobsPfad = "/run/familienwoelkchen-jobs.lock"

// JobUmgebung bekommt ein Installer, den der Jobausführer selbst startet: Der
// hält die Sperre dann schon.
const JobUmgebung = "FW_JOBAUSFUEHRER=1"

// RuecknahmeUmgebung bekommt der alte Installer, der nach einem gescheiterten
// Update seinen Stand wiederherstellt. Eine Umgebungsvariable statt einer
// Option: Installer vor v2.8 kennen sie nicht und liefen sonst gar nicht.
const RuecknahmeUmgebung = "FW_RUECKNAHME=1"

func ruecknahme() bool { return os.Getenv("FW_RUECKNAHME") == "1" }

func vomJobausfuehrer() bool { return os.Getenv("FW_JOBAUSFUEHRER") == "1" }

// Laeuft meldet, ob gerade ein Installer läuft.
func Laeuft() bool {
	frei, ok, err := sysx.Sperren(sperrPfad)
	if ok {
		frei()
	}
	return err == nil && !ok
}

// Sperren hält Installer fern (Wiederherstellung); ok ist false, wenn einer läuft.
func Sperren() (frei func(), ok bool, err error) { return sysx.Sperren(sperrPfad) }

// JobsSperren nimmt die Sperre des Jobausführers für seinen ganzen Lauf; ok
// ist false, wenn ein Installer sie hält.
func JobsSperren() (frei func(), ok bool, err error) { return sysx.Sperren(jobsPfad) }

// Fristen beim Warten auf einen laufenden Auftrag (in Tests kürzer).
var (
	jobsWartezeit = 3 * time.Hour // längster Auftrag
	jobsTakt      = 2 * time.Second
)

// sperren nimmt die Sperren eines Installers, bevor er den Zustand liest:
// erst die des Jobausführers (ein laufender Auftrag darf fertig werden), dann
// die eigene.
func sperren(ctx context.Context, out io.Writer, betriebsspeicher string) (frei func(), code int) {
	var offen []func()
	frei = func() {
		for i := len(offen) - 1; i >= 0; i-- {
			offen[i]()
		}
	}
	ab := func(z ...any) (func(), int) {
		frei()
		fmt.Fprintln(out, z...)
		return func() {}, ExitStep
	}
	if !vomJobausfuehrer() {
		ende := time.Now().Add(jobsWartezeit)
		for gemeldet := ""; ; {
			f, ok, err := sysx.Sperren(jobsPfad)
			if err != nil {
				return ab("Sperre des Jobausführers:", err)
			}
			if ok {
				offen = append(offen, f)
				break
			}
			if name := laufenderAuftrag(ctx, betriebsspeicher, false); gemeldet == "" || name != "" && name != gemeldet {
				if name == "" {
					name = "Hintergrundauftrag"
				}
				fmt.Fprintf(out, "Auf dem Server läuft gerade ein Auftrag (%s). Die Installation wartet, bis er fertig ist; Abbrechen mit Strg+C ändert nichts.\n", name)
				gemeldet = name
			}
			select {
			case <-ctx.Done():
				return ab("Abgebrochen. Es wurde nichts verändert.")
			case <-time.After(jobsTakt):
			}
			if time.Now().After(ende) {
				return ab("Der laufende Auftrag wurde nicht fertig. Im Adminbereich unter „Aufträge“ nachsehen und dann erneut aufrufen. Es wurde nichts verändert.")
			}
		}
		// Wiederherstellung und Vollbackup laufen nicht im Jobausführer.
		if name := laufenderAuftrag(ctx, betriebsspeicher, true); name != "" {
			return ab("Gerade läuft: " + name + ". Bitte warten, bis es fertig ist, und dann erneut aufrufen. Es wurde nichts verändert.")
		}
	}
	f, ok, err := sysx.Sperren(sperrPfad)
	if err != nil {
		return ab("Installersperre:", err)
	}
	if !ok {
		return ab("Gerade läuft schon eine Installation, ein Update oder eine Wiederherstellung. Bitte warten, bis sie fertig ist, und dann erneut aufrufen. Es wurde nichts verändert.")
	}
	offen = append(offen, f)
	return frei, 0
}

// laufenderAuftrag nennt einen laufenden Auftrag des Jobausführers oder (eigen)
// eines eigenen Dienstes. Nur lesend, ohne Migration; ein unlesbarer oder
// fehlender Betriebsspeicher ergibt keinen Auftrag, damit der Installer einen
// beschädigten Server noch reparieren kann.
func laufenderAuftrag(ctx context.Context, pfad string, eigen bool) string {
	if pfad == "" {
		pfad = betriebdb.Path
	}
	if _, err := os.Stat(pfad); errors.Is(err, os.ErrNotExist) {
		return ""
	}
	db, err := sql.Open("sqlite", "file:"+pfad+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return ""
	}
	defer db.Close()
	j, err := (&job.Store{DB: db}).Laufend(ctx, eigen)
	if err != nil {
		return ""
	}
	return job.Arten[j.Art].Name
}
