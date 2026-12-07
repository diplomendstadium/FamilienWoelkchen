package job

// Wartungsseite (SPEC.md 18.4): Solange ein Wartungs- oder Updatejob die
// Verwaltungsdienste anhält, beantwortet Caddy die drei Verwaltungsdomains
// mit dieser Seite. Der Jobausführer schreibt sie während des Laufs neu und
// entfernt sie danach; steht ein Neustart an, bleibt ein Hinweis darauf
// stehen, bis der Neustart /run leert. Die Seite nennt nur Schritt,
// Schrittzahl, Beginn und letzte Aktivität: keine Version, keine Konten und
// keine Fehlerdetails, denn sie ist ohne Anmeldung sichtbar.

import (
	"bytes"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"time"
	_ "time/tzdata" // Europe/Berlin auch ohne Zeitzonendaten des Systems

	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// WartungsseiteDir liegt im tmpfs: Ein Neustart entfernt die Seite sicher.
var WartungsseiteDir = "/run/familienwoelkchen-wartung"

// WartungsseiteDatei ist die Seite, die Caddy ausliefert.
func WartungsseiteDatei() string { return filepath.Join(WartungsseiteDir, "index.html") }

var wartungBerlin = func() *time.Location {
	l, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		panic(err)
	}
	return l
}()

var wartungVorlage = template.Must(template.New("w").Parse(`<!doctype html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex, nofollow">
<meta http-equiv="refresh" content="10">
<title>Wartung – FamilienWölkchen</title>
</head>
<body>
<h1>FamilienWölkchen wird gewartet</h1>
{{if .Neustart}}<p>Das Update ist abgeschlossen. Der Server startet gleich einmal neu, damit es wirksam wird; in ein bis zwei Minuten ist die Verwaltung wieder erreichbar.</p>
{{else}}<p>Während des Updates ist die Verwaltung kurz angehalten. Diese Seite lädt sich alle zehn Sekunden neu; danach geht es hier wie gewohnt weiter.</p>
<p><strong>Schritt {{.Nummer}} von {{.Anzahl}}:</strong> {{.Schritt}}</p>
<p>Begonnen um {{.Beginn}} Uhr, letzte Aktivität um {{.Aktivitaet}} Uhr.</p>
{{end}}<p>Wer jeden Schritt genau verfolgen möchte, startet Updates im Terminal mit <code>sudo familienwoelkchen update</code>.</p>
</body>
</html>
`))

// Wartungsseite rendert die Seite zu einem laufenden Wartungsjob (j) oder,
// mit neustart, den Hinweis auf den anstehenden Neustart.
func Wartungsseite(j Job, neustart bool) ([]byte, error) {
	uhr := func(u int64) string {
		if u <= 0 {
			return "–"
		}
		return time.Unix(u, 0).In(wartungBerlin).Format("15:04:05")
	}
	nr := j.Schritt + 1
	if nr < 1 {
		nr = 1
	}
	if nr > len(WartungSchritte) {
		nr = len(WartungSchritte)
	}
	beginn := j.Gestartet
	if beginn == 0 {
		beginn = j.Erstellt
	}
	aktiv := j.Herzschlag
	if aktiv == 0 {
		aktiv = beginn
	}
	var b bytes.Buffer
	err := wartungVorlage.Execute(&b, map[string]any{
		"Neustart": neustart, "Nummer": nr, "Anzahl": len(WartungSchritte), "Schritt": WartungSchritte[nr-1],
		"Beginn": uhr(beginn), "Aktivitaet": uhr(aktiv),
	})
	return b.Bytes(), err
}

// WartungsseiteSchreiben legt die Seite für Caddy ab (lesbar für alle,
// schreibbar nur für root).
func WartungsseiteSchreiben(j Job, neustart bool) error {
	b, err := Wartungsseite(j, neustart)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(WartungsseiteDir, 0o755); err != nil {
		return err
	}
	if err := os.Chmod(WartungsseiteDir, 0o755); err != nil {
		return fmt.Errorf("Wartungsseite: %w", err)
	}
	_, err = sysx.WriteFileAtomic(WartungsseiteDatei(), b, 0o644, os.Getuid(), os.Getgid())
	return err
}

// WartungsseiteEntfernen nimmt die Seite nach dem Lauf weg.
func WartungsseiteEntfernen() error {
	err := os.Remove(WartungsseiteDatei())
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
