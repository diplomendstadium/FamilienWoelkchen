package install

// Nextcloud abwählen (v2.1, SPEC.md 3.3.1): Auftrag aus dem Adminbereich
// nach Häkchen, eingetipptem „Nextcloud löschen“ und frischer Bestätigung.
// Löscht Datenbank, Datenvolume samt aller Dateien, Konfiguration und
// Programmcode; die Debian-Pakete bleiben installiert, ihre Dienste werden
// maskiert. Wieder wählen geht im Adminbereich (install --mit-nextcloud).

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/integritaet"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/labor"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// ncAbwahlLauf führt Systembefehle der Abwahl aus (Tests ersetzbar).
var ncAbwahlLauf = func(ctx context.Context, prog string, args ...string) error {
	_, err := sysx.Output(ctx, sysx.Cmd{Prog: prog, Args: args, Timeout: 3 * time.Minute})
	return err
}

// ncAbwahlPfade werden gelöscht (Tests ersetzbar).
var ncAbwahlPfade = []string{nextcloud.StateDir, nextcloud.CodeRoot, nextcloud.DownloadDir}

// Zustand lesen und schreiben (Tests ersetzbar).
var (
	ncZustandLaden     = LoadState
	ncZustandSpeichern = func(s *State) error { return s.Save() }
)

// ncEingehaengt meldet, ob das Datenvolume noch eingehängt ist (Tests ersetzbar).
var ncEingehaengt = func() bool { return nextcloud.Eingehaengt() }

// NextcloudAbwaehlen baut Nextcloud ab; schritt meldet den Fortschritt (0 bis 2).
func NextcloudAbwaehlen(ctx context.Context, schritt func(int)) error {
	st, err := ncZustandLaden()
	if err != nil || st == nil {
		return errors.New("Installationszustand nicht lesbar")
	}
	if labor.Active() == nil && labor.Available {
		if _, err := os.Stat(LaborFile); err == nil {
			if err := labor.Load(LaborFile); err != nil {
				return err
			}
		}
	}
	schritt(0)
	// Zuerst nichts mehr annehmen: Hintergrundjobs und PHP anhalten.
	for _, u := range []string{nextcloud.CronUnit, "familienwoelkchen-nextcloud-cron.service", nextcloud.PHPUnit} {
		if err := ncAbwahlLauf(ctx, "systemctl", "disable", "--now", u); err != nil && u != "familienwoelkchen-nextcloud-cron.service" {
			return err
		}
	}
	// Datenbank und Datenbankkonto löschen, solange MariaDB läuft.
	if err := ncAbwahlLauf(ctx, "systemctl", "start", nextcloud.DBUnit); err == nil {
		sql := "DROP DATABASE IF EXISTS `" + nextcloud.Datenbank + "`; DROP USER IF EXISTS `" + nextcloud.Konto + "`@`localhost`;"
		if err := ncAbwahlLauf(ctx, "mariadb", "--protocol=socket", "-e", sql); err != nil {
			return fmt.Errorf("Nextcloud-Datenbank nicht löschbar: %w", err)
		}
	}
	schritt(1)
	if err := ncAbwahlLauf(ctx, "systemctl", "disable", "--now", nextcloud.MountUnit); err != nil {
		return err
	}
	if ncEingehaengt() {
		return errors.New("Nextcloud-Datenvolume ist noch eingehängt")
	}
	if err := ncAbwahlLauf(ctx, "systemctl", append([]string{"mask", "--now"}, ncRuheMaskiert...)...); err != nil {
		return err
	}
	(&integritaet.Pruefer{}).UnitsAngleichen(append(append([]string{}, ncRuheEigene...), ncRuheMaskiert...)...)
	sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: append([]string{"reset-failed"}, append(append([]string{}, ncRuheEigene...), ncRuheMaskiert...)...), Timeout: time.Minute})
	for _, p := range ncAbwahlPfade {
		if err := os.RemoveAll(p); err != nil {
			return err
		}
	}
	schritt(2)
	st.Inputs.OhneNextcloud = true
	st.Inputs.NextcloudBytes = 0
	if err := ncZustandSpeichern(st); err != nil {
		return err
	}
	return caddyUndStartseite(ctx, st)
}

// caddyUndStartseite schreibt Caddyfile und Startseite nach einer Abwahl neu.
var caddyUndStartseite = func(ctx context.Context, st *State) error {
	in := &installer{st: st}
	cf, err := in.caddyfile(st.HSTS)
	if err != nil {
		return err
	}
	if _, err := put("/etc/caddy/Caddyfile", cf, 0o644); err != nil {
		return err
	}
	if err := ncAbwahlLauf(ctx, "caddy", "validate", "--config", "/etc/caddy/Caddyfile", "--adapter", "caddyfile"); err != nil {
		return fmt.Errorf("Caddy-Konfiguration ungültig: %w", err)
	}
	if err := ncAbwahlLauf(ctx, "systemctl", "reload", "caddy.service"); err != nil {
		return err
	}
	_, err = writeStartseite(st.Inputs)
	return err
}
