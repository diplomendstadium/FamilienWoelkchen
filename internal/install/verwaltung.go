package install

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/konto"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/labor"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/verwaltung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/zugang"
)

// Pfade der Verwaltung und Startseite.
const (
	StartseiteDir = "/var/lib/familienwoelkchen-startseite"
	WebSocketDir  = "/run/familienwoelkchen-web"
)

// verwaltungUnits sind Sockets und Dienste der drei Oberflächen.
func verwaltungUnits() (sockets, services []string) {
	for _, d := range verwaltung.Dienste {
		sockets = append(sockets, "familienwoelkchen-verwaltung@"+d+".socket")
		services = append(services, "familienwoelkchen-verwaltung@"+d+".service")
	}
	return
}

// --- Schritt: Verwaltungsoberflächen --------------------------------------

func (in *installer) stepVerwaltung(ctx context.Context) error {
	in.disp.Activity("Konfiguration und Schlüssel der Verwaltung")
	// Die Tunnelnetze der Geräte zählen beim Anmeldeschutz als eigenes Netz
	// (SPEC.md 7); das Labor kann zusätzliche Netze simulieren.
	cfg := zugang.Config{Domain: in.st.Inputs.Domain, TunnelNetze: TunnelNetze(in.st)}
	if c := labor.Active(); c != nil {
		cfg.TunnelNetze = append(cfg.TunnelNetze, c.TunnelNetze...)
	}
	cb, _ := json.MarshalIndent(cfg, "", "  ")
	chCfg, err := put(zugang.ConfigPath, append(cb, '\n'), 0o644)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(zugang.GeheimDir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(zugang.GeheimDir, 0o700); err != nil {
		return err
	}
	for _, d := range verwaltung.Dienste {
		// Der TOTP-Schutzschlüssel entsteht einmal und wird nie ersetzt;
		// ein neuer Schlüssel machte alle eingerichteten Faktoren unlesbar.
		p := zugang.SealKeyPath(d)
		if _, err := os.Lstat(p); errors.Is(err, os.ErrNotExist) {
			k, err := konto.NewSealKey()
			if err != nil {
				return err
			}
			if _, err := sysx.WriteFileAtomic(p, k.Encode(), 0o600, 0, 0); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		if err := zugang.PrepareDataDir(d); err != nil {
			return err
		}
	}
	in.disp.Activity("Startseite")
	if _, err := writeStartseite(in.st.Inputs.Domain, in.st.Inputs.Etherpad); err != nil {
		return err
	}
	in.disp.Activity("Dienste der Verwaltung einrichten")
	changed := chCfg
	for _, f := range []struct{ path, src string }{
		{"/etc/systemd/system/familienwoelkchen-verwaltung@.socket", "verwaltung@.socket"},
		{"/etc/systemd/system/familienwoelkchen-verwaltung@.service", "verwaltung@.service"},
		{"/etc/tmpfiles.d/familienwoelkchen-verwaltung.conf", "tmpfiles-verwaltung.conf"},
	} {
		ch, err := put(f.path, file(f.src), 0o644)
		if err != nil {
			return err
		}
		changed = changed || ch
	}
	if err := in.run(ctx, "systemd-tmpfiles", "--create", "/etc/tmpfiles.d/familienwoelkchen-verwaltung.conf"); err != nil {
		return err
	}
	if err := in.run(ctx, "systemctl", "daemon-reload"); err != nil {
		return err
	}
	sockets, services := verwaltungUnits()
	if err := in.run(ctx, "systemctl", append([]string{"enable"}, append(sockets, services...)...)...); err != nil {
		return err
	}
	for i, svc := range services {
		if err := in.run(ctx, "systemctl", "start", sockets[i]); err != nil {
			return err
		}
		if changed || !runsCurrent(ctx, svc) {
			sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reset-failed", svc}, Timeout: 30 * time.Second})
			if err := in.run(ctx, "systemctl", "restart", svc); err != nil {
				return failStep(ExitStep, svc+" startet nicht",
					"Den Aufruf wiederholen. Bleibt der Fehler, zeigt „systemctl status "+svc+"“ den Exitcode.")
			}
		}
	}
	return waitFor(ctx, 20*time.Second, func() bool {
		for _, d := range verwaltung.Dienste {
			if _, err := os.Stat(filepath.Join(WebSocketDir, d+".sock")); err != nil {
				return false
			}
			if !runsCurrent(ctx, "familienwoelkchen-verwaltung@"+d+".service") {
				return false
			}
		}
		return true
	}, in.disp.Heartbeat)
}

// runsCurrent meldet, ob unit läuft und das installierte Programm ausführt.
func runsCurrent(ctx context.Context, unit string) bool {
	out, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"show", "--property=MainPID", "--value", unit}, Timeout: 10 * time.Second})
	pid := strings.TrimSpace(string(out))
	if err != nil || pid == "" || pid == "0" {
		return false
	}
	exe, err1 := os.Readlink("/proc/" + pid + "/exe")
	want, err2 := filepath.EvalSymlinks(BinLink)
	return err1 == nil && err2 == nil && exe == want
}

// --- Startseite (SPEC.md 10.1) --------------------------------------------

var startTpl = template.Must(template.New("start").Parse(`<!doctype html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex, nofollow">
<title>FamilienWölkchen</title>
<link rel="stylesheet" href="/stil.css">
</head>
<body>
<header class="kopf"><span class="marke">FamilienWölkchen</span></header>
<main>
<h1>Willkommen</h1>
<p>Dies ist eine private Cloud für den eigenen und familiären Gebrauch. Wenn du keine Einladung hast, bitten wir dich, die Seite wieder zu verlassen.</p>
<ul class="links">
{{range .}}<li><a href="https://{{.Host}}/"><strong>{{.Name}}</strong><span>{{.Text}}</span></a></li>
{{end}}</ul>
</main>
</body>
</html>
`))

type startLink struct{ Host, Name, Text string }

// startLinks sind die aktivierten Komponenten mit eigener Oberfläche
// (SPEC.md 3.3.1: nur gewählte Komponenten erscheinen).
func startLinks(domain string, pad bool) []startLink {
	l := []startLink{{"cloud." + domain, "Nextcloud", "Dateien und Notizen der Familie"}}
	if pad {
		l = append(l, startLink{"pad." + domain, "Etherpad", "Gemeinsam Texte schreiben, öffentlich und ohne Anmeldung"})
	}
	return append(l, []startLink{
		{"admin." + domain, "Adminbereich", "Zustand des Servers, Ereignisse und Wartung"},
		{"mail." + domain, "Mailverwaltung", "Maildomains, Aliase und Postfächer"},
		{"vpn." + domain, "VPN-Verwaltung", "Geräte, DNS-Filter und Tor-Modus"},
	}...)
}

func writeStartseite(domain string, pad bool) (bool, error) {
	var b bytes.Buffer
	if err := startTpl.Execute(&b, startLinks(domain, pad)); err != nil {
		return false, err
	}
	if err := os.MkdirAll(StartseiteDir, 0o755); err != nil {
		return false, err
	}
	os.Chmod(StartseiteDir, 0o755)
	ch1, err := sysx.WriteFileAtomic(filepath.Join(StartseiteDir, "index.html"), b.Bytes(), 0o644, 0, 0)
	if err != nil {
		return false, err
	}
	ch2, err := sysx.WriteFileAtomic(filepath.Join(StartseiteDir, "stil.css"), verwaltung.Stil(), 0o644, 0, 0)
	return ch1 || ch2, err
}

// --- Schritt: Verwaltungszugänge (SPEC.md 7.1, 9.4) ------------------------

// zugangsdatenKanal meldet, ob ein sicherer Ausgabekanal für
// Initialpasswörter besteht: ein interaktives Terminal oder ein ausdrücklich
// übergebener Dateideskriptor. Es gibt keinen heimlichen Dateiweg.
func (in *installer) zugangsdatenKanal() bool {
	if in.opt.ZugangsdatenFD > 0 {
		return true
	}
	return !in.opt.NonInteractive && in.stdinTTY() && in.stdoutTTY()
}

func (in *installer) stdinTTY() bool {
	f, ok := in.opt.In.(*os.File)
	return ok && zugang.IsTTY(f)
}

func (in *installer) stdoutTTY() bool {
	f, ok := in.out.(*os.File)
	return ok && zugang.IsTTY(f)
}

func (in *installer) stepZugaenge(ctx context.Context) error {
	var fehlen []string
	for _, d := range verwaltung.Dienste {
		in.disp.Activity("Zugang " + d + " prüfen")
		ok, err := zugang.Vorhanden(ctx, BinLink, d)
		if err != nil {
			return err
		}
		if !ok {
			fehlen = append(fehlen, d)
		}
	}
	in.disp.Activity("Nextcloud-Konto hausmeister prüfen")
	occ := nextcloud.Occ{Beat: in.disp.Heartbeat}
	ncDa, err := occ.KontoVorhanden(ctx, nextcloud.Hausmeister)
	if err != nil {
		return err
	}
	if len(fehlen) == 0 && ncDa {
		// Wiederholung rotiert nichts (T04).
		return nil
	}
	if !in.zugangsdatenKanal() {
		return failStep(ExitUsage, "kein sicherer Ausgabekanal für die Initialpasswörter",
			"Die Installation in einem interaktiven Terminal (SSH) ohne --nicht-interaktiv wiederholen,",
			"oder ausdrücklich einen Dateideskriptor angeben, etwa: --zugangsdaten-fd 3 3>/root/zugangsdaten.txt (danach die Datei sicher löschen).")
	}
	type neu struct {
		dienst, pw, pruef string
	}
	var liste []neu
	for _, d := range fehlen {
		in.disp.Activity("Initialpasswort für " + d + " erzeugen")
		pw, pruef, err := zugang.Erzeuge()
		in.disp.Heartbeat()
		if err != nil {
			return fmt.Errorf("Initialpasswort nicht erzeugbar: %v", err)
		}
		liste = append(liste, neu{d, pw, pruef})
	}
	eintraege := make([]zugang.Eintrag, len(liste))
	for i, n := range liste {
		eintraege[i] = zugang.Eintrag{Zugang: verwaltung.DienstTitel[n.dienst], Adresse: "https://" + n.dienst + "." + in.st.Inputs.Domain + "/",
			Benutzer: verwaltung.Benutzer, Passwort: n.pw}
	}
	ncPW := ""
	if !ncDa {
		if ncPW, err = konto.GeneratePassword(); err != nil {
			return fmt.Errorf("Initialpasswort nicht erzeugbar: %v", err)
		}
		eintraege = append(eintraege, zugang.Eintrag{Zugang: "Nextcloud (Dateien und Notizen)", Adresse: "https://cloud." + in.st.Inputs.Domain + "/",
			Benutzer: nextcloud.Hausmeister, Passwort: ncPW})
	}
	// Erst ausgeben, dann speichern: Geht die Ausgabe verloren, bleibt der
	// Zugang ungespeichert und die Wiederholung erzeugt neue Passwörter.
	if in.opt.ZugangsdatenFD > 0 {
		f := os.NewFile(uintptr(in.opt.ZugangsdatenFD), "zugangsdaten")
		if f == nil {
			return failStep(ExitUsage, "Dateideskriptor für Zugangsdaten ungültig")
		}
		var b bytes.Buffer
		for _, e := range eintraege {
			line, _ := json.Marshal(map[string]string{"zugang": e.Zugang, "adresse": e.Adresse, "benutzer": e.Benutzer, "passwort": e.Passwort})
			b.Write(append(line, '\n'))
		}
		if _, err := f.Write(b.Bytes()); err != nil {
			return failStep(ExitUsage, "Zugangsdaten nicht in den angegebenen Dateideskriptor schreibbar")
		}
	} else {
		in.disp.Pause()
		zugang.Kasten(in.out, "Initialpasswörter der Verwaltung – nur jetzt sichtbar", eintraege)
		fmt.Fprintln(in.out, `Jeder Bereich hat ein eigenes Passwort. Bei der ersten Anmeldung an Admin, Mail und
VPN legst du ein neues Passwort fest und richtest den zweiten Faktor (TOTP) ein. In
Nextcloud richtest du bei der ersten Anmeldung TOTP ein; das Passwort kannst du danach
in den persönlichen Einstellungen ändern (empfohlen).
Notiere die Passwörter jetzt sicher, etwa im Passwortmanager. Sie werden nirgends
gespeichert und nicht noch einmal angezeigt.`)
		r := bufio.NewReader(in.opt.In)
		for {
			fmt.Fprint(in.out, "Tippe „notiert“, sobald alle Passwörter gesichert sind: ")
			line, err := r.ReadString('\n')
			if strings.TrimSpace(line) == "notiert" {
				break
			}
			if err != nil {
				zugang.LeereBildschirm(in.out)
				in.disp.Resume()
				return failStep(ExitStep, "Ausgabe der Initialpasswörter nicht bestätigt; es wurde nichts gespeichert",
					"Die Installation erneut aufrufen; sie erzeugt neue Initialpasswörter.")
			}
		}
		zugang.LeereBildschirm(in.out)
		in.disp.Resume()
	}
	for _, n := range liste {
		in.disp.Activity("Zugang " + n.dienst + " speichern")
		if err := zugang.Anlegen(ctx, BinLink, n.dienst, n.pruef); err != nil && !errors.Is(err, zugang.ErrVorhanden) {
			return err
		}
	}
	if ncPW != "" {
		in.disp.Activity("Nextcloud-Konto hausmeister anlegen")
		if err := occ.HausmeisterAnlegen(ctx, ncPW); err != nil {
			return fmt.Errorf("Nextcloud-Konto hausmeister nicht anlegbar: %w", err)
		}
	}
	return nil
}
