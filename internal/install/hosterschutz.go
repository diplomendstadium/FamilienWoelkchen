package install

// Schutz vor Eingriffen des Hosters über die Virtualisierung (SPEC.md 9.4):
// Der QEMU-Gastagent erlaubt dem Hypervisor, im Gast Befehle auszuführen,
// Dateien zu lesen und Passwörter zu setzen; cloud-init würde bei jedem Start
// Benutzerdaten und Schlüssel aus der Hoster-Metadatenquelle übernehmen.
// Beides wird nach der Erstinstallation nicht mehr gebraucht.

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

const (
	// GastagentPaket ist das Debian-Paket des QEMU-Gastagenten.
	GastagentPaket = "qemu-guest-agent"
	// GastagentUnit wird zusätzlich maskiert, damit eine spätere
	// Neuinstallation des Pakets den Agenten nicht startet.
	GastagentUnit = "qemu-guest-agent.service"
	// CloudInitAus schaltet cloud-init dauerhaft ab, solange die Datei besteht.
	CloudInitAus = "/etc/cloud/cloud-init.disabled"
)

// hosterSchutz entfernt den Gastagenten und schaltet cloud-init ab. Beides
// ist idempotent; die von cloud-init beim ersten Start geschriebene
// Netzkonfiguration bleibt erhalten.
func (in *installer) hosterSchutz(ctx context.Context) error {
	if installedPackages(ctx)[GastagentPaket] {
		in.disp.Activity("QEMU-Gastagent entfernen")
		if err := in.run(ctx, "apt-get", "-q", "-y", "purge", GastagentPaket); err != nil {
			return failStep(ExitStep, "QEMU-Gastagent nicht entfernbar: "+err.Error(), "Den Aufruf wiederholen; bleibt der Fehler, „sudo apt-get purge qemu-guest-agent“ von Hand ausführen.")
		}
	}
	if err := in.run(ctx, "systemctl", "mask", GastagentUnit); err != nil {
		return err
	}
	if fi, err := os.Stat("/etc/cloud"); err == nil && fi.IsDir() {
		if _, err := os.Stat(CloudInitAus); errors.Is(err, os.ErrNotExist) {
			if _, err := sysx.WriteFileAtomic(CloudInitAus, []byte("# FamilienWölkchen: cloud-init nach der Erstinstallation abgeschaltet (SPEC.md 9.4).\n# Löschen schaltet es wieder ein.\n"), 0o644, 0, 0); err != nil {
				return err
			}
		}
	}
	return nil
}

// HosterSchutzZustand meldet für den Selbsttest, ob der Gastagent fehlt und
// cloud-init abgeschaltet ist (true heißt: geschützt).
func HosterSchutzZustand(ctx context.Context) (gastagentFehlt, cloudInitAus bool) {
	out, _ := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"is-active", GastagentUnit}, Timeout: 10 * time.Second})
	gastagentFehlt = !installedPackages(ctx)[GastagentPaket] && string(out) != "active\n"
	if _, err := os.Stat("/etc/cloud"); errors.Is(err, os.ErrNotExist) {
		return gastagentFehlt, true
	}
	_, err := os.Stat(CloudInitAus)
	return gastagentFehlt, err == nil
}
