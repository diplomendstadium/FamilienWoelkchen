package nextcloud

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// Sperrstufen für Nextcloud (SPEC.md 19.2).
type Sperrstufe int

const (
	// Offen: Normalbetrieb.
	Offen Sperrstufe = iota
	// Schreibsperre (ab D1): schreibende WebDAV-, Upload- und Notes-Zugriffe
	// werden mit 507 abgelehnt, Hintergrundjobs pausieren; Lesen,
	// Anmeldung und Löschen bleiben möglich (SPEC.md 10.3).
	Schreibsperre
	// Angehalten (D4): PHP-FPM, Hintergrundjobs und Datenbank geordnet
	// gestoppt; Caddy antwortet mit 503.
	Angehalten
)

// SperreText liefert den Inhalt der in den Caddy-Block importierten Datei.
func SperreText(s Sperrstufe) string {
	switch s {
	case Schreibsperre:
		return `# FamilienWölkchen: Speicherschutz aktiv (SPEC.md 10.3, 19.2). Vom Broker geschrieben.
@fw_schreibsperre {
	path /remote.php/* /public.php/* /index.php/apps/notes/* /apps/notes/* /index.php/apps/files/ajax/upload.php /index.php/s/*/upload
	not method GET HEAD OPTIONS PROPFIND REPORT SEARCH DELETE
}
header @fw_schreibsperre Retry-After 600
respond @fw_schreibsperre "<?xml version=\"1.0\" encoding=\"utf-8\"?><d:error xmlns:d=\"DAV:\" xmlns:s=\"http://sabredav.org/ns\"><s:exception>Sabre\\DAV\\Exception\\InsufficientStorage</s:exception><s:message>Speicherschutz aktiv: Hochladen und Ändern sind vorübergehend gesperrt. Lesen und Löschen gehen weiter.</s:message></d:error>" 507
`
	case Angehalten:
		return `# FamilienWölkchen: Notbetrieb D4 (SPEC.md 19.2). Vom Broker geschrieben.
header Retry-After 600
respond "Nextcloud ist wegen Speichermangels auf dem Server vorübergehend angehalten. Bitte später erneut versuchen." 503
`
	}
	return "# FamilienWölkchen: keine Sperre. Vom Broker geschrieben.\n"
}

// Steuerung führt Systemaufrufe aus (im Test ersetzbar).
type Steuerung struct {
	Run func(ctx context.Context, c sysx.Cmd) (sysx.Result, error)
}

func (s Steuerung) systemctl(ctx context.Context, args ...string) error {
	run := sysx.Run
	if s.Run != nil {
		run = s.Run
	}
	r, err := run(ctx, sysx.Cmd{Prog: "systemctl", Args: args, Timeout: 3 * time.Minute})
	if err != nil {
		return err
	}
	if r.ExitCode != 0 {
		return errors.New("systemctl " + args[0] + " fehlgeschlagen")
	}
	return nil
}

// SperreSchreiben schreibt die Caddy-Datei und lädt Caddy neu, wenn sich
// etwas geändert hat.
func (s Steuerung) SperreSchreiben(ctx context.Context, st Sperrstufe) error {
	// Eigentümer ist der aufrufende Prozess: Der Broker (root ohne
	// Capabilities, Gruppe fw-broker) darf keine fremde Gruppe setzen.
	ch, err := sysx.WriteFileAtomic(SperreDatei, []byte(SperreText(st)), 0o644, os.Getuid(), os.Getgid())
	if err != nil || !ch {
		return err
	}
	return s.systemctl(ctx, "reload", "caddy.service")
}

// Anwenden setzt eine Sperrstufe um. Beim Verlassen des Notbetriebs werden
// Datenbank, PHP und Hintergrundjobs einzeln wieder gestartet und geprüft
// (SPEC.md 19.2: kein unkontrollierter gleichzeitiger Neustart).
func (s Steuerung) Anwenden(ctx context.Context, alt, neu Sperrstufe) error {
	var fehler []error
	switch neu {
	case Angehalten:
		// Zuerst nach außen schließen, dann Schreiber stoppen.
		fehler = append(fehler, s.SperreSchreiben(ctx, Angehalten))
		fehler = append(fehler, s.systemctl(ctx, "stop", CronUnit, "familienwoelkchen-nextcloud-cron.service"))
		fehler = append(fehler, s.systemctl(ctx, "stop", PHPUnit))
		fehler = append(fehler, s.systemctl(ctx, "stop", DBUnit))
	case Schreibsperre:
		if alt == Angehalten {
			fehler = append(fehler, s.starten(ctx)...)
		}
		fehler = append(fehler, s.systemctl(ctx, "stop", CronUnit))
		fehler = append(fehler, s.SperreSchreiben(ctx, Schreibsperre))
	default:
		if alt == Angehalten {
			fehler = append(fehler, s.starten(ctx)...)
		}
		fehler = append(fehler, s.SperreSchreiben(ctx, Offen))
		fehler = append(fehler, s.systemctl(ctx, "start", CronUnit))
	}
	return errors.Join(fehler...)
}

func (s Steuerung) starten(ctx context.Context) []error {
	var fehler []error
	for _, u := range []string{DBUnit, PHPUnit} {
		if err := s.systemctl(ctx, "start", u); err != nil {
			// Ohne Datenbank kein PHP: geschlossen bleiben, Fehler melden.
			return append(fehler, err)
		}
		if err := s.systemctl(ctx, "is-active", "--quiet", u); err != nil {
			return append(fehler, err)
		}
	}
	return fehler
}
