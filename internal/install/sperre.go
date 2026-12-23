package install

import "github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"

// sperrPfad: Nur ein Installer ändert den Server zugleich. Ein unterbrochenes
// Update nimmt der Jobausführer nicht zurück, solange einer läuft.
var sperrPfad = "/run/lock/familienwoelkchen-install.lock"

// Laeuft meldet, ob gerade ein Installer läuft.
func Laeuft() bool {
	frei, ok, err := sysx.Sperren(sperrPfad)
	if ok {
		frei()
	}
	return err == nil && !ok
}
