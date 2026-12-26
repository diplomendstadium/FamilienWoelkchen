package install

// Paketquellen von Debian (SPEC.md 18.3): Serveranbieter tragen oft eigene
// Spiegel ein. FamilienWölkchen ersetzt sie bei Installation, Update und vor
// jedem Debian-Updatelauf durch die Hauptserver des Projekts. Die Pakete prüft
// APT in jedem Fall gegen Debians Archivschlüssel; der direkte Weg vermeidet
// veraltete oder ausgefallene Spiegel.

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/preflight"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

const (
	aptDir        = "/etc/apt"
	debianQuellen = "sources.list.d/familienwoelkchen-debian.sources"
	// quellenLeer ersetzt sources.list: Einige Programme erwarten die Datei.
	quellenLeer = "# FamilienWölkchen: Die Paketquellen stehen in sources.list.d/familienwoelkchen-debian.sources.\n"
)

// DebianQuellen richtet die Hauptserver ein und entfernt andere Debian-Quellen.
// Der erste Stand jeder Datei bleibt unter BackupDir. Dateien mit fremden
// Quellen rührt es nicht an: Über sie entscheidet die Vorprüfung. Es meldet, ob
// sich etwas geändert hat.
func DebianQuellen() (bool, error) { return debianQuellenIn(aptDir, BackupDir, 0, 0) }

func debianQuellenIn(apt, sicher string, uid, gid int) (bool, error) {
	// Zuerst die eigenen: Bricht der Lauf danach ab, sind Quellen höchstens
	// doppelt eingetragen, nie gar keine.
	neu, err := sysx.WriteFileAtomic(filepath.Join(apt, debianQuellen), file("debian.sources"), 0o644, uid, gid)
	if err != nil {
		return false, err
	}
	liste := filepath.Join(apt, "sources.list")
	dateien := []string{liste}
	for _, m := range []string{"*.sources", "*.list"} {
		l, err := filepath.Glob(filepath.Join(apt, "sources.list.d", m))
		if err != nil {
			return neu, err
		}
		dateien = append(dateien, l...)
	}
	for _, p := range dateien {
		if eigeneQuelle(p) {
			continue
		}
		b, err := os.ReadFile(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return neu, err
		}
		q := preflight.PruefeQuellen(filepath.Base(p), b)
		if q.Quellen == 0 || len(q.Fremd) > 0 {
			continue
		}
		if err := sysx.BackupOnce(p, sicher); err != nil {
			return neu, err
		}
		if p == liste {
			_, err = sysx.WriteFileAtomic(p, []byte(quellenLeer), 0o644, uid, gid)
		} else {
			err = os.Remove(p)
		}
		if err != nil {
			return neu, err
		}
		neu = true
	}
	return neu, nil
}

// eigeneQuelle erkennt die Quelldateien von FamilienWölkchen.
func eigeneQuelle(pfad string) bool {
	ok, _ := filepath.Match("familienwoelkchen-*", filepath.Base(pfad))
	return ok
}
