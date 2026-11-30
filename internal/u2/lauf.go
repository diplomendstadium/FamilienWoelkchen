package u2

import (
	"context"
	"errors"
	"os"
	"regexp"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/componentframe"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// RebootPflicht ist die Markierung von Debian für einen nötigen Neustart.
const RebootPflicht = "/run/reboot-required"

// Lauf führt APT kontrolliert aus.
type Lauf struct {
	Frame componentframe.Frame
	Beat  sysx.Beat
	// Run ist ersetzbar (Tests).
	Run func(ctx context.Context, c sysx.Cmd) (sysx.Result, error)
}

// Ermittlung ist das Ergebnis vor der Installation.
type Ermittlung struct {
	Pakete  []Paket
	Befunde []Befund
	// Fehler ist die sichere Fehlerklasse (signatur, apt), wenn die
	// Paketlisten nicht authentisch geladen werden konnten.
	Fehler string
}

var signaturRe = regexp.MustCompile(`NO_PUBKEY|BADSIG|EXPKEYSIG|is not signed|not signed|Hash Sum mismatch|InRelease.*(invalid|not valid)|The following signatures were invalid|Signature by key`)

func (l *Lauf) run(ctx context.Context, c sysx.Cmd) (sysx.Result, error) {
	c.Beat = l.Beat
	c.Env = append(c.Env, "APT_LISTCHANGES_FRONTEND=none", "NEEDRESTART_MODE=l")
	if l.Run != nil {
		return l.Run(ctx, c)
	}
	return sysx.Run(ctx, c)
}

// Ermitteln aktualisiert die Paketlisten (APT prüft dabei die Signaturen),
// prüft die konfigurierten Quellen und simuliert die Transaktion.
func (l *Lauf) Ermitteln(ctx context.Context) (Ermittlung, error) {
	var e Ermittlung
	r, err := l.run(ctx, sysx.Cmd{Prog: "apt-get", Args: []string{"-q", "update"}, Timeout: 15 * time.Minute})
	if err != nil {
		e.Fehler = "apt"
		return e, nil
	}
	if signaturRe.Match(r.Stdout) || signaturRe.Match(r.Stderr) {
		e.Fehler = "signatur"
		return e, nil
	}
	if r.ExitCode != 0 {
		e.Fehler = "apt"
		return e, nil
	}
	pol, err := l.run(ctx, sysx.Cmd{Prog: "apt-cache", Args: []string{"policy"}, Timeout: 2 * time.Minute})
	if err != nil || pol.ExitCode != 0 {
		e.Fehler = "apt"
		return e, nil
	}
	e.Befunde = QuellenPruefen(ParsePolicy(string(pol.Stdout)), l.Frame)
	sim, err := l.run(ctx, sysx.Cmd{Prog: "apt-get", Args: []string{"-s", "-q", "dist-upgrade"}, Timeout: 5 * time.Minute, MaxOutput: 8 << 20})
	if err != nil || sim.ExitCode != 0 {
		e.Fehler = "apt"
		return e, nil
	}
	e.Pakete = ParseSimulation(string(sim.Stdout))
	e.Befunde = append(e.Befunde, TransaktionPruefen(e.Pakete, l.Frame)...)
	return e, nil
}

// ErrAPT meldet einen Fehler beim Anwenden.
var ErrAPT = errors.New("Paketverwaltung meldet einen Fehler")

// Installieren wendet die zuvor geprüfte Transaktion an (ohne erneutes
// Laden der Paketlisten, also mit derselben Auflösung) und meldet, ob ein
// Neustart nötig ist.
func (l *Lauf) Installieren(ctx context.Context) (neustart bool, err error) {
	r, err := l.run(ctx, sysx.Cmd{Prog: "apt-get", Args: []string{"-q", "-y", "-o", "Dpkg::Options::=--force-confdef",
		"-o", "Dpkg::Options::=--force-confold", "dist-upgrade"}, Timeout: 45 * time.Minute, MaxOutput: 8 << 20})
	if err != nil || r.ExitCode != 0 {
		return false, ErrAPT
	}
	_, statErr := os.Stat(RebootPflicht)
	return statErr == nil, nil
}
