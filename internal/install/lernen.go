package install

// Lernspiele (SPEC.md 3.3.1, 10.5): Dienstkonto, Units, Schlüssel und die
// Caddy-Dateien von lernen.HAUPTDOMAIN. Der Installer richtet Konto, Units
// und Schlüssel immer ein; gestartet wird der Dienst nur, wenn die
// Lernspiele gewählt sind. Caddy bedient den Namen erst, wenn sein DNS
// nachweislich auf diesen Server zeigt (bei der Erstinstallation verlangt
// das schon die Vorprüfung; nach einem Update prüft es dieser Schritt und
// danach der Auftrag „lernen-pruefen“).

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/user"
	"path/filepath"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/abkuerzung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/integritaet"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lernen"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lokalrpc"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/preflight"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/zugang"
)

// Im Test ersetzbar.
var (
	// LernenWahlPfad und LernenPruefungPfad sind Wahl und Prüfergebnis.
	LernenWahlPfad     = lernen.WahlPfad
	LernenPruefungPfad = lernen.PruefungPfad
	// LernenCaddyHost und LernenCaddyUmleitung sind die importierten Dateien.
	LernenCaddyHost      = lernen.CaddyHost
	LernenCaddyUmleitung = lernen.CaddyUmleitung
	// lernenDNS prüft lernen.HAUPTDOMAIN über den lokalen Resolver.
	lernenDNS = func(ctx context.Context, host, v4, v6 string) []string {
		return abkuerzung.DNSPruefen(ctx, abkuerzung.LokalerResolver("127.0.0.1:53"), abkuerzung.Eintrag{Domain: host}, v4, v6)
	}
	// lernenZertifikat prüft das ausgelieferte Zertifikat.
	lernenZertifikat = func(ctx context.Context, v4, host string) error {
		a, err := netip.ParseAddr(v4)
		if err != nil {
			return err
		}
		return preflight.VerifyServedCert(ctx, a, host)
	}
	// lernenStartseite schreibt Startseite und „Sonstiges“ neu (Verweis auf
	// die Lernspiele nur bei aktiver Komponente).
	lernenStartseite = func(st *State) error {
		_, err := writeStartseite(st.Inputs.Domain, st.Inputs.Etherpad)
		return err
	}
)

// lernenKonten legt die Socketgruppe fw-lernen-rpc und das Konto fw-lernen
// an (Primärgruppe fw-lernen-rpc: Der Verwaltungssocket gehört damit dieser
// Gruppe, in der sonst nur fw-admin ist).
func (in *installer) lernenKonten(ctx context.Context) error {
	if _, err := user.LookupGroup(lernen.RPCGruppe); err != nil {
		if err := in.run(ctx, "groupadd", "--system", lernen.RPCGruppe); err != nil {
			return err
		}
	}
	if _, err := user.Lookup(lernen.SystemKonto); err != nil {
		if err := in.run(ctx, "useradd", "--system", "--no-create-home", "--home-dir", "/nonexistent",
			"--shell", "/usr/sbin/nologin", "--gid", lernen.RPCGruppe, "--comment", "FamilienWoelkchen Lernspiele (ab v1.8)", lernen.SystemKonto); err != nil {
			return err
		}
	}
	if err := in.run(ctx, "usermod", "--lock", "--expiredate", "", lernen.SystemKonto); err != nil {
		return err
	}
	if !inGruppe("fw-admin", lernen.RPCGruppe) {
		if err := in.run(ctx, "usermod", "--append", "--groups", lernen.RPCGruppe, "fw-admin"); err != nil {
			return err
		}
		in.adminNeueGruppe = true
	}
	return nil
}

// lernenPflicht: Erstinstallation mit gewählten Lernspielen. Dann prüft die
// Vorprüfung lernen.HAUPTDOMAIN wie die übrigen Namen, und der HTTPS-Schritt
// verlangt sein Zertifikat. Nach der Erstinstallation hängt kein Update an
// diesem Namen.
func lernenPflicht(st *State, opt Options) bool {
	if opt.NoLernspiele {
		return false
	}
	if st != nil && st.Steps["https"] == "erledigt" {
		return false
	}
	return lernen.LiesWahl(LernenWahlPfad)
}

// lernenDateienAnlegen legt die importierten Caddy-Dateien leer an, falls
// sie fehlen (vor jeder Prüfung des Caddyfiles).
func lernenDateienAnlegen() error {
	for _, f := range []struct{ pfad, leer string }{{LernenCaddyHost, lernen.CaddyHostLeer}, {LernenCaddyUmleitung, lernen.CaddyUmleitungLeer}} {
		if _, err := os.Stat(f.pfad); errors.Is(err, os.ErrNotExist) {
			// Caddy liest die Dateien; der Jobausführer läuft mit UMask 0077.
			if err := os.MkdirAll(filepath.Dir(f.pfad), 0o755); err != nil {
				return err
			}
			if err := os.Chmod(filepath.Dir(f.pfad), 0o755); err != nil {
				return err
			}
			if _, err := put(f.pfad, []byte(f.leer), 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

// stepLernen richtet die Lernspiele ein (wiederholbar).
func (in *installer) stepLernen(ctx context.Context) error {
	in.disp.Activity("Konfiguration und Schlüssel der Lernspiele")
	if err := in.lernenKonten(ctx); err != nil {
		return err
	}
	if _, err := put(lernen.KonfigPfad, lernen.KonfigText(in.st.Inputs.Domain), 0o644); err != nil {
		return err
	}
	if err := os.MkdirAll(zugang.GeheimDir, 0o700); err != nil {
		return err
	}
	// Der Schlüssel der Einladungscodes entsteht einmal; ein neuer Schlüssel
	// machte nur offene Codes ungültig.
	if _, err := os.Lstat(lernen.SchluesselPfad); errors.Is(err, os.ErrNotExist) {
		k := make([]byte, 32)
		if _, err := rand.Read(k); err != nil {
			return err
		}
		if _, err := sysx.WriteFileAtomic(lernen.SchluesselPfad, k, 0o600, 0, 0); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	// Bis v1.7 lagen die Spiele unter den Werkzeugen der Startseite.
	for _, n := range lernen.AlteWerkzeugdateien() {
		if err := os.Remove(filepath.Join(WerkzeugeDir, filepath.FromSlash(n))); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	// Wahl: bei der Erstinstallation nach der Komponentenwahl, nach einem
	// Update gewählt (die Spiele gab es schon); danach im Adminbereich.
	if _, err := os.Stat(LernenWahlPfad); errors.Is(err, os.ErrNotExist) {
		if err := lernen.SchreibeWahl(LernenWahlPfad, !in.opt.NoLernspiele); err != nil {
			return err
		}
	}
	gewaehlt := lernen.LiesWahl(LernenWahlPfad)

	in.disp.Activity("Dienst der Lernspiele einrichten")
	ch1, err := put("/etc/systemd/system/"+lernen.SocketUnit, file("lernen.socket"), 0o644)
	if err != nil {
		return err
	}
	ch2, err := put("/etc/systemd/system/"+lernen.Unit, file("lernen.service"), 0o644)
	if err != nil {
		return err
	}
	if ch1 || ch2 {
		if err := in.run(ctx, "systemctl", "daemon-reload"); err != nil {
			return err
		}
	}
	if in.adminNeueGruppe {
		// Der Adminbereich erhält die neue Gruppe erst mit einem Neustart.
		sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"try-restart", "familienwoelkchen-verwaltung@admin.service"}, Timeout: 30 * time.Second})
	}
	if gewaehlt {
		if err := lernenStarten(ctx, ch1 || ch2); err != nil {
			return failStep(ExitStep, err.Error(), "Mit „sudo familienwoelkchen selbsttest“ den Zustand ansehen und den Aufruf wiederholen.")
		}
	} else if err := lernenStoppen(ctx); err != nil {
		return err
	}

	in.disp.Activity("DNS von " + lernen.Host(in.st.Inputs.Domain) + " prüfen")
	p, err := LernenAnwenden(ctx, in.st, false)
	if err != nil {
		return err
	}
	if gewaehlt && !p.Aktiv && lernenPflicht(in.st, in.opt) {
		hilfe := append([]string{}, p.Befund...)
		hilfe = append(hilfe, "Den DNS-Eintrag setzen und den Aufruf wiederholen, oder ohne Lernspiele installieren (--komponenten ohne lernspiele).")
		return failStep(ExitStep, "DNS von "+lernen.Host(in.st.Inputs.Domain)+" zeigt nicht auf diesen Server", hilfe...)
	}
	return nil
}

// lernenStarten aktiviert Socket und Dienst und wartet auf den Dienst.
func lernenStarten(ctx context.Context, neu bool) error {
	lauf := func(args ...string) error {
		_, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: args, Timeout: 2 * time.Minute})
		return err
	}
	if err := lauf("enable", lernen.SocketUnit, lernen.Unit); err != nil {
		return err
	}
	if err := lauf("start", lernen.SocketUnit); err != nil {
		return err
	}
	if neu || !runsCurrent(ctx, lernen.Unit) {
		sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reset-failed", lernen.Unit}, Timeout: 30 * time.Second})
		if err := lauf("restart", lernen.Unit); err != nil {
			return fmt.Errorf("Lernspiele starten nicht: %w", err)
		}
	}
	var letzter error
	if err := waitFor(ctx, 30*time.Second, func() bool {
		letzter = lokalrpc.Aufruf(ctx, lernen.RPCSocket, "status", nil, nil)
		return letzter == nil
	}, func() {}); err != nil {
		return fmt.Errorf("Lernspiele antworten nicht: %v", letzter)
	}
	return nil
}

// lernenStoppen hält Dienst und Socket an (abgewählt).
func lernenStoppen(ctx context.Context) error {
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"disable", "--now", lernen.Unit, lernen.SocketUnit}, Timeout: 2 * time.Minute}); err != nil {
		return err
	}
	sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reset-failed", lernen.Unit, lernen.SocketUnit}, Timeout: 30 * time.Second})
	return nil
}

// LernenAnwenden prüft das DNS von lernen.HAUPTDOMAIN (nur gewählt), legt
// das Ergebnis ab, schreibt die Caddy-Dateien und die Startseite. Eine
// einmal aktive Komponente bleibt aktiv, auch wenn eine spätere Prüfung
// scheitert (etwa ein Resolverausfall): Der Befund erscheint dann nur im
// Adminbereich. Inaktiv wird sie nur mit der Abwahl. neuLaden prüft das
// Caddyfile und lädt Caddy neu (Jobausführer); der Installer übernimmt das
// im HTTPS-Schritt.
func LernenAnwenden(ctx context.Context, st *State, neuLaden bool) (lernen.Pruefung, error) {
	vorher := lernen.LiesPruefung(LernenPruefungPfad)
	p := lernen.Pruefung{Geprueft: lernen.UnixZeit()}
	if lernen.LiesWahl(LernenWahlPfad) {
		v6 := ""
		if st.Inputs.UseIPv6 {
			v6 = st.Inputs.IPv6
		}
		qctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		p.Befund = lernenDNS(qctx, lernen.Host(st.Inputs.Domain), st.Inputs.IPv4, v6)
		cancel()
		p.Aktiv = len(p.Befund) == 0 || vorher.Aktiv
		p.Zertifikat = vorher.Zertifikat && p.Aktiv
	}
	host, umleitung := lernen.CaddyHostLeer, lernen.CaddyUmleitungLeer
	if p.Aktiv {
		var err error
		if host, umleitung, err = lernen.CaddyTexte(st.Inputs.Domain); err != nil {
			return p, err
		}
	}
	geaendert, err := lernenCaddySchreiben(ctx, host, umleitung, neuLaden)
	if err != nil {
		return p, err
	}
	if geaendert {
		p.Zertifikat = false
	}
	if err := lernen.SchreibePruefung(LernenPruefungPfad, p); err != nil {
		return p, err
	}
	return p, lernenStartseite(st)
}

// LernenZertifikatPruefen wartet bis zu frist auf ein gültiges Zertifikat
// für lernen.HAUPTDOMAIN und legt das Ergebnis ab (nur aktive Komponente).
func LernenZertifikatPruefen(ctx context.Context, st *State, frist time.Duration) bool {
	p := lernen.LiesPruefung(LernenPruefungPfad)
	if !p.Aktiv {
		return false
	}
	ende := time.Now().Add(frist)
	for {
		if lernenZertifikat(ctx, st.Inputs.IPv4, lernen.Host(st.Inputs.Domain)) == nil {
			p.Zertifikat = true
			break
		}
		if time.Now().After(ende) {
			break
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(3 * time.Second):
		}
	}
	lernen.SchreibePruefung(LernenPruefungPfad, p)
	return p.Zertifikat
}

// lernenCaddySchreiben ersetzt die beiden Caddy-Dateien; mit neuLaden wird
// Caddy geprüft und neu geladen, und bei einem Fehler gilt wieder der
// vorherige Inhalt.
func lernenCaddySchreiben(ctx context.Context, host, umleitung string, neuLaden bool) (bool, error) {
	if err := lernenDateienAnlegen(); err != nil {
		return false, err
	}
	altHost, err1 := os.ReadFile(LernenCaddyHost)
	altUml, err2 := os.ReadFile(LernenCaddyUmleitung)
	if err := errors.Join(err1, err2); err != nil {
		return false, err
	}
	if bytes.Equal(altHost, []byte(host)) && bytes.Equal(altUml, []byte(umleitung)) {
		return false, nil
	}
	schreib := func(h, u []byte) error {
		if _, err := sysx.WriteFileAtomic(LernenCaddyHost, h, 0o644, os.Getuid(), os.Getgid()); err != nil {
			return err
		}
		_, err := sysx.WriteFileAtomic(LernenCaddyUmleitung, u, 0o644, os.Getuid(), os.Getgid())
		return err
	}
	if err := schreib([]byte(host), []byte(umleitung)); err != nil {
		return false, err
	}
	if !neuLaden {
		return true, nil
	}
	if err := caddyPruefenUndLaden(ctx); err != nil {
		schreib(altHost, altUml)
		caddyPruefenUndLaden(context.Background())
		return false, fmt.Errorf("Lernspiele: %w", err)
	}
	return true, nil
}

// lernenAutostartAngleichen übernimmt die geänderten Autostart-Einträge der
// Lernspiele in die Ausgangslage der Integritätsprüfung (SPEC.md 16.5);
// ein Fehler bedeutet höchstens eine einmalige Meldung.
var lernenAutostartAngleichen = func() {
	(&integritaet.Pruefer{}).UnitsAngleichen(lernen.SocketUnit, lernen.Unit)
}

// LernenAnwaehlen wählt die Lernspiele (Auftrag „lernen-anwahl“): Dienst
// starten, DNS prüfen, Caddy und Startseite schreiben.
func LernenAnwaehlen(ctx context.Context, st *State, schritt func(int)) (lernen.Pruefung, error) {
	schritt(0)
	if err := lernen.SchreibeWahl(LernenWahlPfad, true); err != nil {
		return lernen.Pruefung{}, err
	}
	if err := lernenStarten(ctx, false); err != nil {
		return lernen.Pruefung{}, err
	}
	lernenAutostartAngleichen()
	schritt(1)
	p, err := LernenAnwenden(ctx, st, true)
	if err != nil {
		return p, err
	}
	if p.Aktiv {
		p.Zertifikat = LernenZertifikatPruefen(ctx, st, 90*time.Second)
	}
	return p, nil
}

// LernenAbwaehlen wählt die Lernspiele ab (Auftrag „lernen-abwahl“): Die
// Weiterleitung endet zuerst, dann stoppt der Dienst, und seine Datenbank
// mit allen Konten, Spielständen und Codes wird gelöscht.
func LernenAbwaehlen(ctx context.Context, st *State, schritt func(int)) error {
	schritt(0)
	if err := lernen.SchreibeWahl(LernenWahlPfad, false); err != nil {
		return err
	}
	if _, err := LernenAnwenden(ctx, st, true); err != nil {
		return err
	}
	schritt(1)
	if err := lernenStoppen(ctx); err != nil {
		return err
	}
	lernenAutostartAngleichen()
	schritt(2)
	ents, err := os.ReadDir(lernen.StateDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, e := range ents {
		if err := os.RemoveAll(filepath.Join(lernen.StateDir, e.Name())); err != nil {
			return err
		}
	}
	return nil
}
