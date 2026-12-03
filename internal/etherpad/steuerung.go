package etherpad

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// Stufe ist die Etherpad-Maßnahme einer Plattenstufe (SPEC.md 19.2).
type Stufe int

const (
	// Offen: Normalbetrieb (D0, D1).
	Offen Stufe = iota
	// KeineNeuen (D2): neue Pads gesperrt.
	KeineNeuen
	// Schreibsperre (D3): Bearbeitung geordnet gesperrt, offene Editoren getrennt.
	Schreibsperre
	// Angehalten (D4): Etherpad geordnet gestoppt, Caddy antwortet 503.
	Angehalten
)

func (s Stufe) schutz() Schutz {
	switch s {
	case KeineNeuen:
		return SchutzKeineNeuen
	case Schreibsperre, Angehalten:
		return SchutzSchreibsperre
	}
	return SchutzOffen
}

// Steuerung führt Systemaufrufe aus (im Test ersetzbar).
type Steuerung struct {
	Run func(ctx context.Context, c sysx.Cmd) (sysx.Result, error)
	// Pfade (leer: Produktivpfade).
	SperreDatei, CaddySperre string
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

func (s Steuerung) pfade() (string, string) {
	a, b := s.SperreDatei, s.CaddySperre
	if a == "" {
		a = SperreDatei
	}
	if b == "" {
		b = CaddySperre
	}
	return a, b
}

// SperreAbgleichen schreibt die Sperrdatei, wenn sie vom Sollzustand
// abweicht (etwa nach einem Absturz oder einer Handänderung); ohne
// Dienstaktionen, daher bei jeder Messung zulässig.
func (s Steuerung) SperreAbgleichen(st Stufe) error {
	sperre, _ := s.pfade()
	_, err := sysx.WriteFileAtomic(sperre, []byte(string(st.schutz())+"\n"), 0o644, os.Getuid(), os.Getgid())
	return err
}

// Anwenden setzt eine Stufe um: zuerst die Sperrdatei für das Plugin, im
// Notbetrieb danach Caddy schließen und den Dienst stoppen; beim Verlassen
// des Notbetriebs Dienst starten, prüfen und erst dann Caddy öffnen.
func (s Steuerung) Anwenden(ctx context.Context, alt, neu Stufe) error {
	sperre, caddy := s.pfade()
	var fehler []error
	if _, err := sysx.WriteFileAtomic(sperre, []byte(string(neu.schutz())+"\n"), 0o644, os.Getuid(), os.Getgid()); err != nil {
		fehler = append(fehler, err)
	}
	schreibeCaddy := func(angehalten bool) {
		ch, err := sysx.WriteFileAtomic(caddy, []byte(CaddySperreText(angehalten)), 0o644, os.Getuid(), os.Getgid())
		if err != nil {
			fehler = append(fehler, err)
			return
		}
		if ch {
			fehler = append(fehler, s.systemctl(ctx, "reload", "caddy.service"))
		}
	}
	switch {
	case neu == Angehalten:
		schreibeCaddy(true)
		fehler = append(fehler, s.systemctl(ctx, "stop", Unit))
	case alt == Angehalten:
		if err := s.systemctl(ctx, "start", Unit); err != nil {
			// Ohne Dienst bleibt Caddy geschlossen; Fehler melden.
			return errors.Join(append(fehler, err)...)
		}
		schreibeCaddy(false)
	default:
		schreibeCaddy(false)
	}
	return errors.Join(fehler...)
}
