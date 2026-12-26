package install

// Umzugsmodus (SPEC.md 17.6): Drop-ins, mit denen die Dienste mit Nutzerdaten
// nicht starten, solange der Server für einen Umzug angehalten ist.

import (
	"context"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
)

// umzugText sagt, warum der Installer gerade nichts tut.
const umzugText = "Der Server ist für einen Umzug angehalten (Adminbereich, Seite „Sicherung“).\n" +
	"Zuerst dort „Umzug abbrechen“ wählen, dann den Aufruf wiederholen. Es wurde nichts verändert."

// umzugDropIns schreibt die Drop-ins aller betroffenen Units; für nicht
// eingerichtete Units bleiben sie wirkungslos.
func (in *installer) umzugDropIns(ctx context.Context) error {
	neu := false
	for _, u := range sicherung.UmzugUnits {
		ch, err := put(sicherung.UmzugDropInPfad(u), []byte(sicherung.UmzugDropInText), 0o644)
		if err != nil {
			return err
		}
		neu = neu || ch
	}
	if !neu {
		return nil
	}
	return in.run(ctx, "systemctl", "daemon-reload")
}
