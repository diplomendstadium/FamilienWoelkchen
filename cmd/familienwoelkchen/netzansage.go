package main

import (
	"fmt"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/install"
)

// netzVorabText steht vor einem Update, das Firewall und SSH ändern darf.
const netzVorabText = `Dieses Update darf Firewall und SSH ändern. So läuft es ab:
  1. Das Update startet jetzt. Du musst zunächst nichts tun; lass dieses Fenster offen.
  2. Ist eine Bestätigung nötig, erscheint hier groß „JETZT BESTÄTIGEN“ mit dem genauen Befehl.
  3. Danach läuft das Update von selbst zu Ende.
Erscheint keine Aufforderung, ist keine Bestätigung nötig.
`

// netzAnsage führt durch die Bestätigung einer Netzänderung während eines
// Updates (SPEC.md 9.4, 18.4): Der Installer läuft dabei im Auftragsdienst,
// seine eigene Aufforderung sieht im Terminal niemand. takt läuft einmal je
// Sekunde.
type netzAnsage struct {
	lesen      func() install.NetzWarten
	jetzt      func() time.Time
	zeile      func(string)
	taetigkeit func(string)
	// terminal: Anzeige mit Animation; sonst entfällt der Countdown.
	terminal bool

	seit time.Time // Änderung, zu der gerade aufgefordert wird
}

// takt meldet, ob gerade auf die Bestätigung gewartet wird.
func (a *netzAnsage) takt() bool {
	w := a.lesen()
	if a.seit.IsZero() {
		// Eine liegengebliebene Änderung jenseits der Frist zählt nicht.
		if w.Seit.IsZero() || w.Bestaetigt || !a.jetzt().Before(w.Seit.Add(install.BestaetigungsFrist)) {
			return false
		}
		a.seit = w.Seit
		glocke := ""
		if a.terminal {
			glocke = "\a"
		}
		a.zeile(glocke + netzAufforderung(w.Port, w.Seit.Add(install.BestaetigungsFrist)))
	}
	switch {
	case w.Bestaetigt || w.Seit.IsZero() && !w.Zurueckgenommen:
		a.seit = time.Time{}
		a.zeile("✓ Bestätigung angekommen, Firewall und SSH bleiben aktiv. Das Update läuft weiter; du musst nichts mehr tun.")
		a.taetigkeit("Update läuft weiter")
		return false
	case w.Seit.IsZero():
		a.seit = time.Time{}
		a.zeile("✗ Keine Bestätigung innerhalb der Frist. Firewall und SSH sind wieder wie vorher, das Update wird zurückgesetzt.\n" +
			"  Zum Wiederholen: familienwoelkchen update --netz-bestaetigen")
		a.taetigkeit("Update wird zurückgesetzt")
		return false
	}
	if a.terminal {
		rest := max(0, w.Seit.Add(install.BestaetigungsFrist).Sub(a.jetzt())).Round(time.Second)
		a.taetigkeit(fmt.Sprintf("JETZT BESTÄTIGEN, noch %d:%02d", int(rest.Minutes()), int(rest.Seconds())%60))
	}
	return true
}

func netzAufforderung(port int, ende time.Time) string {
	// Server laufen meist in UTC; gemeint ist die Uhr des Menschen davor.
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		berlin = time.Local
	}
	return fmt.Sprintf(`
════════════════════════ JETZT BESTÄTIGEN ════════════════════════
Firewall und SSH sind geändert. Prüfe jetzt, dass du dich noch anmelden kannst:
  1. Dieses Fenster offen lassen.
  2. Ein ZWEITES Fenster öffnen und dich NEU per SSH anmelden (Port %d).
  3. Dort als root ausführen (sonst mit „sudo“ davor):

       familienwoelkchen install --ssh-bestaetigen

Zeit bis %s Uhr deutscher Zeit. Ohne Bestätigung wird alles auf den vorherigen Stand zurückgesetzt.
══════════════════════════════════════════════════════════════════
`, port, ende.In(berlin).Format("15:04"))
}
