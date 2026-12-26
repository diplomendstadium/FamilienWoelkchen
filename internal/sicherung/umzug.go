package sicherung

// Umzugsmodus (SPEC.md 17.6): Ein Vollbackup „für den Umzug“ hält alle
// Dienste mit Nutzerdaten an, bevor es den Stand sichert, und lässt sie danach
// angehalten. So kommt zwischen Sicherung und Neuinstallation nichts mehr
// hinzu, was verloren ginge; fremde Mailserver versuchen es später erneut.
//
// Die Datei UmzugDatei ist zugleich Vermerk und Sperre: Die Units aus
// UmzugUnits starten nicht, solange sie besteht (ConditionPathExists in einem
// Drop-in). Das hält auch über Neustart, Paketupdates und Aufträge hinweg.

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// UmzugPfad ist der Ort von UmzugDatei (im Test ersetzbar).
var UmzugPfad = UmzugDatei

const (
	// UmzugDatei besteht, solange der Server für einen Umzug angehalten ist.
	UmzugDatei = betriebdb.Dir + "/umzug.json"
	// UmzugDropIn heißt das Drop-in jeder Unit aus UmzugUnits.
	UmzugDropIn = "familienwoelkchen-umzug.conf"
	// UmzugEndeJob gibt die Dienste wieder frei.
	UmzugEndeJob = "umzug-ende"
)

// UmzugUnits sind die Units mit Nutzerdaten; Nextcloud bleibt stattdessen im
// Wartungsmodus, damit Programme eine klare Antwort bekommen. Reihenfolge:
// Sockets vor ihren Diensten, damit keine Anfrage einen Dienst neu startet.
var UmzugUnits = []string{
	"postfix.service", "dovecot.service",
	"familienwoelkchen-etherpad.service",
	"familienwoelkchen-lernen.socket", "familienwoelkchen-lernen.service",
	"familienwoelkchen-xmpppin.socket", "familienwoelkchen-xmpppin.service", "familienwoelkchen-xmpp.service",
	"familienwoelkchen-ortung.socket", "familienwoelkchen-ortung.service",
}

// UmzugDropInText ist der Inhalt des Drop-ins.
const UmzugDropInText = `# FamilienWölkchen: startet nicht, solange der Server für einen Umzug
# angehalten ist (SPEC.md 17.6).
[Unit]
ConditionPathExists=!` + UmzugDatei + "\n"

// UmzugStand ist der Inhalt von UmzugDatei.
type UmzugStand struct {
	Seit int64 `json:"seit"`
	// Fertig: Das Vollbackup ist vollständig ausgeliefert. Vorher ist der
	// Umzug nur vorbereitet; ein Abbruch gibt alles wieder frei.
	Fertig bool `json:"fertig"`
	// Warteschlange zählt Mails, die beim Anhalten noch auf fremde Server
	// warteten. Sie gehören zu keiner Sicherung.
	Warteschlange int `json:"warteschlange"`
}

// LeseUmzug liefert den offenen Umzug. Eine unlesbare Datei zählt als offen:
// Die Units starten ohnehin nicht.
func LeseUmzug() (UmzugStand, bool) {
	var s UmzugStand
	b, err := os.ReadFile(UmzugPfad)
	if err != nil {
		return s, !os.IsNotExist(err)
	}
	if json.Unmarshal(b, &s) != nil {
		return UmzugStand{}, true
	}
	return s, true
}

// SchreibeUmzug legt den Vermerk an oder ersetzt ihn atomar.
func SchreibeUmzug(s UmzugStand) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	_, err = sysx.WriteFileAtomic(UmzugPfad, b, 0o600, os.Geteuid(), os.Getegid())
	return err
}

// UmzugEntfernen hebt die Startsperre auf; die Units startet der Aufrufer.
func UmzugEntfernen() error {
	if err := os.Remove(UmzugPfad); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// UmzugHaelt meldet, ob unit wegen eines Umzugs absichtlich nicht läuft.
func UmzugHaelt(unit string) bool {
	if _, offen := LeseUmzug(); !offen {
		return false
	}
	for _, u := range UmzugUnits {
		if u == unit {
			return true
		}
	}
	return false
}

// UmzugDropInPfad ist der Pfad des Drop-ins einer Unit.
func UmzugDropInPfad(unit string) string {
	return filepath.Join("/etc/systemd/system", unit+".d", UmzugDropIn)
}
