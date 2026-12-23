package nextcloud

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// Phasen eines Nextcloud-Updates im Vermerk des Checkpoints. Bricht der Lauf
// ohne Abschluss ab, setzt ihn der nächste Start des Jobausführers zurück.
const (
	phaseSichern    = "sichern"    // Wartungsmodus an, noch nichts verändert
	phaseUmschalten = "umschalten" // Checkpoint vollständig, Code oder Daten im Wechsel
	phaseFertig     = "fertig"     // installiert oder vollständig zurückgenommen
	phaseOffen      = "offen"      // Rücknahme unvollständig
)

// maxVersuche begrenzt die Rücknahmen eines unterbrochenen Updates. Nach einem
// Neustart ist MariaDB vielleicht noch nicht bereit, deshalb mehr als einer.
const maxVersuche = 5

type vermerk struct {
	Von      string `json:"von"`
	Phase    string `json:"phase"`
	Versuche int    `json:"versuche,omitempty"`
}

func leseVermerk(dir string) (vermerk, bool) {
	var v vermerk
	b, err := os.ReadFile(filepath.Join(dir, "vermerk.json"))
	return v, err == nil && json.Unmarshal(b, &v) == nil
}

func (v vermerk) schreiben(dir string) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = sysx.WriteFileAtomic(filepath.Join(dir, "vermerk.json"), b, 0o600, os.Geteuid(), os.Getegid())
	return err
}

// Fortsetzen beendet ein unterbrochenes Update: Vor dem Umschalten hebt es nur
// den Wartungsmodus auf, danach nimmt es das Update zurück. war meldet, dass es
// eines gab. Der Aufrufer ist der einzige Jobausführer.
func (u Updater) Fortsetzen(ctx context.Context) (war bool, err error) {
	return fortsetzen(ctx, CheckpointDir, func(ctx context.Context) error {
		_, err := u.Occ.Ausfuehren(ctx, "maintenance:mode", "--off")
		return errors.Join(err, Steuerung{}.systemctl(ctx, "start", CronUnit))
	}, u.zuruecknehmen)
}

func fortsetzen(ctx context.Context, dir string, freigeben func(context.Context) error, zurueck func(context.Context, string) error) (bool, error) {
	v, ok := leseVermerk(dir)
	if !ok || v.Phase != phaseSichern && v.Phase != phaseUmschalten {
		return false, nil
	}
	v.Versuche++
	if err := v.schreiben(dir); err != nil {
		return true, err
	}
	var err error
	if v.Phase == phaseSichern {
		err = freigeben(ctx)
	} else {
		err = zurueck(ctx, v.Von)
	}
	switch {
	case err == nil:
		v.Phase = phaseFertig
	case v.Versuche >= maxVersuche:
		v.Phase = phaseOffen
	default:
		return true, err
	}
	return true, errors.Join(err, v.schreiben(dir))
}
