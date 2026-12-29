package broker

// Ruhezeiten der Dienstüberwachung (SPEC.md 16.4): Während Wartung und
// Updates hält der Jobausführer Dienste planmäßig an, nach einem Neustart
// starten sie erst nach und nach. Ein Ausfall in diesen Zeiten ist erwartet
// und wird nicht als DIENST_AUSGEFALLEN vermerkt; bleibt ein Dienst danach
// aus, meldet ihn die nächste Prüfung wie sonst.

import (
	"context"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// Startfrist ist die Zeit nach dem Hochfahren, in der Dienste noch starten
// dürfen. Ein unerwarteter Neustart wird unabhängig davon gemeldet
// (SYSTEM_NEUSTART_UNERWARTET, Abschnitt 16.5).
const Startfrist = 10 * time.Minute

// Laufzeit liefert die Zeit seit dem Hochfahren; austauschbar für Tests.
var Laufzeit = func() (time.Duration, error) {
	b, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0, err
	}
	return uptimeLesen(string(b))
}

func uptimeLesen(s string) (time.Duration, error) {
	f := strings.Fields(s)
	if len(f) == 0 {
		return 0, strconv.ErrSyntax
	}
	sek, err := strconv.ParseFloat(f[0], 64)
	if err != nil || sek < 0 {
		return 0, strconv.ErrSyntax
	}
	return time.Duration(sek * float64(time.Second)), nil
}

// Installationsfrist: Der Installer schreibt seinen Zustand nach jedem
// Schritt; ist er länger nicht mehr geschrieben worden, läuft keiner mehr.
const Installationsfrist = 30 * time.Minute

// installationLaeuft meldet eine laufende Installation oder Wiederholung:
// Phase nicht fertig und Zustand innerhalb der Installationsfrist geschrieben.
func installationLaeuft() bool {
	if phase() == "fertig" {
		return false
	}
	fi, err := os.Stat(InstallState)
	if err != nil {
		return true // noch kein Zustand: Erstinstallation am Anfang
	}
	return Now().Sub(fi.ModTime()) < Installationsfrist
}

// ruhegrund nennt, warum ein Ausfall gerade nicht vermerkt wird, sonst "".
func ruhegrund(ctx context.Context) string {
	if l, err := Laufzeit(); err == nil && l < Startfrist {
		return "systemstart"
	}
	if js, err := jobs(); err == nil {
		if ja, err := js.DiensteUnterbrochen(ctx); err == nil && ja {
			return "wartung"
		}
	}
	return ""
}

// StarteUnit startet einen Dienst; austauschbar für Tests.
var StarteUnit = func(ctx context.Context, u string) error {
	_, err := sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"start", u}, Timeout: 20 * time.Second})
	return err
}

// startAbstand: Hält ein selbst gestarteter Dienst nicht so lange durch, ist er
// ausgefallen und wird gemeldet.
const startAbstand = 15 * time.Minute

var (
	startMu   sync.Mutex
	gestartet = map[string]time.Time{}
)

// selbstStarten startet eine angehaltene Verwaltungsoberfläche (SPEC.md 16.4).
// Sie bleibt „inactive“, wenn ein abgebrochener Lauf sie angehalten hat:
// systemd startet nur abgestürzte Dienste neu, und der Socket weckt sie erst
// beim nächsten Aufruf der Seite. Andere Dienste fasst der Broker nicht an.
func selbstStarten(ctx context.Context, u string) bool {
	if !strings.HasPrefix(u, "familienwoelkchen-verwaltung@") {
		return false
	}
	startMu.Lock()
	defer startMu.Unlock()
	if Now().Sub(gestartet[u]) < startAbstand {
		return false
	}
	gestartet[u] = Now()
	return StarteUnit(ctx, u) == nil
}
