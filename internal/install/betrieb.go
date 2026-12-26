package install

import (
	"context"
	"os"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/labor"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/protokoll"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// betriebUnitsAktiv sind die Units des Betriebs, die dauerhaft aktiv sind.
var betriebUnitsAktiv = []string{"familienwoelkchen-protokoll.socket", "familienwoelkchen-protokoll.service",
	"familienwoelkchen-monitor.service", "familienwoelkchen-jobs.timer"}

// stepBetrieb richtet Überwachung, Jobausführer und vorangestellte
// Protokollauswertung ein (S3; SPEC.md 8.2, 16, 19, 21.3).
func (in *installer) stepBetrieb(ctx context.Context) error {
	if c := labor.Active(); c != nil && in.opt.Update && c.Fehlerinjektion == "update-migration" {
		// Nur Testbuild: gezielter Fehler mitten im Update, um den Rückweg zu prüfen.
		return failStep(ExitStep, "Fehlerinjektion update-migration (Labor)")
	}
	in.disp.Activity("Dienste des Betriebs einrichten")
	if err := in.umzugDropIns(ctx); err != nil {
		return err
	}
	changed := false
	for _, f := range []struct{ path, src string }{
		{"/etc/systemd/system/familienwoelkchen-monitor.service", "monitor.service"},
		{"/etc/systemd/system/familienwoelkchen-jobs.service", "jobs.service"},
		{"/etc/systemd/system/familienwoelkchen-jobs.timer", "jobs.timer"},
		{"/etc/systemd/system/familienwoelkchen-vollbackup.service", "vollbackup.service"},
		{"/etc/systemd/system/familienwoelkchen-protokoll.socket", "protokoll.socket"},
		{"/etc/systemd/system/familienwoelkchen-protokoll.service", "protokoll.service"},
	} {
		ch, err := put(f.path, file(f.src), 0o644)
		if err != nil {
			return err
		}
		changed = changed || ch
	}
	if err := in.run(ctx, "systemctl", "daemon-reload"); err != nil {
		return err
	}
	if err := in.run(ctx, "systemctl", append([]string{"enable", "familienwoelkchen-jobs.service"}, betriebUnitsAktiv...)...); err != nil {
		return err
	}
	for _, u := range []string{"familienwoelkchen-protokoll.socket", "familienwoelkchen-jobs.timer"} {
		if err := in.run(ctx, "systemctl", "start", u); err != nil {
			return err
		}
	}
	for _, svc := range []string{"familienwoelkchen-protokoll.service", "familienwoelkchen-monitor.service"} {
		if changed || !runsCurrent(ctx, svc) {
			sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reset-failed", svc}, Timeout: 30 * time.Second})
			if err := in.run(ctx, "systemctl", "restart", svc); err != nil {
				return failStep(ExitStep, svc+" startet nicht",
					"Den Aufruf wiederholen. Bleibt der Fehler, zeigt „systemctl status "+svc+"“ den Exitcode.")
			}
		}
	}
	// Paketupdates koordiniert ausschließlich der Wartungsplan (SPEC.md 18.3):
	// apt-daily und unattended-upgrades laufen nicht unabhängig davon.
	for _, t := range []string{"apt-daily.timer", "apt-daily-upgrade.timer"} {
		sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"disable", "--now", t}, Timeout: time.Minute})
	}
	return waitFor(ctx, 20*time.Second, func() bool {
		if _, err := os.Stat(protokoll.DiagnoseSocket); err != nil {
			return false
		}
		return runsCurrent(ctx, "familienwoelkchen-monitor.service") && runsCurrent(ctx, "familienwoelkchen-protokoll.service")
	}, in.disp.Heartbeat)
}
