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
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/buildinfo"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/gps"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/konto"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/labor"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lernen"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releasekey"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sonstiges"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/verwaltung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/xmpp"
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
	if _, err := writeStartseite(in.st.Inputs); err != nil {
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

// QuelltextURL ist das öffentliche Repository (Knopf „Quelltext/GitHub“).
const QuelltextURL = "https://github.com/" + releasekey.Repository

// WerkzeugeDir enthält die Werkzeuge der Seite „Sonstiges“ unverändert;
// Caddy liefert sie unter sonstiges.Pfad mit eigener CSP aus.
var WerkzeugeDir = filepath.Join(StartseiteDir, "werkzeuge")

// VPNSeite ist der Dateiname der Fassung einer Seite für Geräte im eigenen
// VPN. Caddy liefert sie statt index.html aus, wenn die Quelladresse aus den
// VPN-Netzen stammt; von außen antwortet sie mit 404 (SPEC.md 10.1).
const VPNSeite = "index.vpn.html"

var startTpl = template.Must(template.New("start").Parse(`<!doctype html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex, nofollow">
<title>{{if .Unterseite}}{{.Titel}} – {{end}}FamilienWölkchen</title>
<link rel="stylesheet" href="/stil.css">
</head>
<body class="start">
<header class="kopf"><a class="marke" href="/">FamilienWölkchen</a>
{{if .ImVPN}}<details class="vpn-status gut"><summary><span class="punkt" aria-hidden="true"></span>Eigenes VPN aktiv</summary>
<p>Dein Gerät ist über das VPN dieses Servers verbunden. Der DNS-Filter wirkt, und der Podcast-Abruf von AudioTeppich funktioniert vollständig.</p></details>
{{- else}}<details class="vpn-status schlecht"><summary><span class="punkt" aria-hidden="true"></span>Ohne eigenes VPN</summary>
<p>Dein Gerät ist gerade nicht über das VPN dieses Servers verbunden. Im Tor-Modus siehst du hier ebenfalls Rot, obwohl das Gerät im eigenen VPN ist: Seine Verbindungen kommen über das Tor-Netz, und der Server kann sie nicht von anderen unterscheiden.</p></details>
{{- end}}</header>
<main>
<h1>{{.Titel}}</h1>
{{if .Text}}<p>{{.Text}}</p>{{end}}
{{if .Links}}<ul class="links">
{{range .Links}}<li{{if .Hinweis}} class="mit-hinweis"{{end}}><a href="{{.Ziel}}"><strong>{{.Name}}</strong><span>{{.Text}}</span>{{if .Hinweis}}<em class="hinweis">{{.Hinweis}}</em>{{end}}</a></li>
{{end}}</ul>{{end}}
{{range .Absaetze}}<p>{{range $i, $z := .}}{{if $i}}<br>{{end}}{{$z}}{{end}}</p>
{{end}}{{if .MitFuss}}<footer class="fuss">
<a class="knopf" href="/impressum/">Impressum</a>
<span class="knopf version" title="Installierte Version von FamilienWölkchen">{{.Version}}</span>
<a class="knopf" href="{{.Quelltext}}" target="_blank" rel="noopener noreferrer">Quelltext/<wbr>GitHub</a>
</footer>
{{end}}{{if .Unterseite}}<p class="zurueck"><a href="/">Zurück zur Startseite</a></p>{{end}}
</main>
</body>
</html>
`))

type startLink struct{ Ziel, Name, Text, Hinweis string }

type startSeite struct {
	Titel, Text, Quelltext, Version string
	// Unterseite zeigt den Rückweg zur Startseite; MitFuss die Leiste mit
	// Impressum, Versionsnummer und Quelltext; ImVPN wählt die Fassung für
	// Geräte im eigenen VPN (grüne Anzeige).
	Unterseite, MitFuss, ImVPN bool
	Links                      []startLink
	// Absaetze sind Textabsätze aus Zeilen (Impressum); immer als Text
	// gesetzt, Mailadressen darin maskiert (adressmaske.Text).
	Absaetze [][]template.HTML
}

const startHinweis = "Dies ist eine private Cloud für den eigenen und familiären Gebrauch. Wenn du keine Einladung hast, bitten wir dich, die Seite wieder zu verlassen."

// startLinks sind die aktivierten Komponenten mit eigener Oberfläche
// (SPEC.md 3.3.1: nur gewählte Komponenten erscheinen), danach „Sonstiges“.
func startLinks(domain string, nc, pad bool) []startLink {
	var l []startLink
	if nc {
		l = append(l, startLink{"https://cloud." + domain + "/", "Nextcloud", "Dateien und Notizen der Familie", ""})
	}
	if pad {
		l = append(l, startLink{"https://pad." + domain + "/", "Etherpad", "Gemeinsam Texte schreiben, öffentlich und ohne Anmeldung", ""})
	}
	// XMPP nur, wenn gewählt und eingerichtet (SPEC.md 10.7).
	if xmpp.LiesWahl(XMPPWahlPfad) && xmpp.LiesPruefung(XMPPPruefungPfad).Aktiv {
		l = append(l, startLink{"https://" + xmpp.Host(domain) + "/", "XMPP", "Eigener Chatserver: Apps, Anleitung und Konto mit PIN", ""})
	}
	// Tor-Freigaben nur, wenn gewählt und eingerichtet (SPEC.md 10.6, v2.2).
	if tordateien.LiesWahl(TorDateienWahlPfad) && tordateien.LiesPruefung(TorDateienPruefungPfad).Aktiv {
		l = append(l, startLink{"https://" + tordateien.Host(domain) + "/", "Tor-Freigaben", "Dateien verschlüsselt über einen eigenen Onion-Link teilen", ""})
	}
	// GPS nur, wenn gewählt und eingerichtet (SPEC.md 10.8).
	if gps.LiesWahl(GPSWahlPfad) && gps.LiesPruefung(GPSPruefungPfad).Aktiv {
		l = append(l, startLink{"https://" + gps.Host(domain) + "/", "GPS", "Eigene Handys auf der Karte sehen und Standorte teilen", ""})
	}
	return append(l, []startLink{
		{"https://admin." + domain + "/", "Adminbereich", "Zustand des Servers, Ereignisse und Wartung", ""},
		{"https://mail." + domain + "/", "Mailverwaltung", "Maildomains, Aliase und Postfächer", ""},
		{"https://vpn." + domain + "/", "VPN-Verwaltung", "Geräte, DNS-Filter und Tor-Modus", ""},
		{"/sonstiges/", "Sonstiges", "Spiele und kleine Werkzeuge", ""},
	}...)
}

// VPNHinweis steht bei Werkzeugen, die ihren Proxy nur aus dem VPN erreichen.
const VPNHinweis = "Ohne eigenes VPN (und im Tor-Modus) klappen nur Podcasts, deren Server den direkten Abruf erlauben; für alle anderen brauchst du das eigene VPN."

// sonstigesLinks ist die Liste der Seite „Sonstiges“; die Lernspiele
// erscheinen nur, wenn sie aktiv sind (SPEC.md 10.5).
func sonstigesLinks(domain string) []startLink {
	var l []startLink
	if lernen.LiesWahl(LernenWahlPfad) && lernen.LiesPruefung(LernenPruefungPfad).Aktiv {
		l = append(l, startLink{"https://" + lernen.Host(domain) + "/", "Lernspiele", "1x1-Trainer und Erdkundig, mit oder ohne Konto", ""})
	}
	for _, w := range sonstiges.Liste {
		h := ""
		if w.NurVPN {
			h = VPNHinweis
		}
		l = append(l, startLink{sonstiges.Pfad + w.Datei, w.Name, w.Text, h})
	}
	return l
}

func renderStart(s startSeite) ([]byte, error) {
	var b bytes.Buffer
	s.Quelltext = QuelltextURL
	s.Version = buildinfo.Version()
	err := startTpl.Execute(&b, s)
	return b.Bytes(), err
}

// seitenDateien liefert beide Fassungen einer Seite im Verzeichnis dir:
// index.html für alle und VPNSeite für Geräte im eigenen VPN.
func seitenDateien(dir string, s startSeite) (map[string][]byte, error) {
	out := map[string][]byte{}
	for _, v := range []struct {
		name string
		vpn  bool
	}{{"index.html", false}, {VPNSeite, true}} {
		s.ImVPN = v.vpn
		b, err := renderStart(s)
		if err != nil {
			return nil, err
		}
		out[filepath.Join(dir, v.name)] = b
	}
	return out, nil
}

func writeStartseite(si StoredInputs) (bool, error) {
	domain := si.Domain
	impressum, err := gespeichertesImpressum()
	if err != nil {
		return false, err
	}
	bild, err := gespeichertesErscheinungsbild()
	if err != nil {
		return false, err
	}
	dateien := map[string][]byte{StilDatei: verwaltung.Stil(bild)}
	for _, x := range []struct {
		dir   string
		seite startSeite
	}{
		{StartseiteDir, startSeite{Titel: "Willkommen", Text: startHinweis, Links: startLinks(domain, si.Nextcloud(), si.Etherpad), MitFuss: true}},
		{filepath.Join(StartseiteDir, "sonstiges"), startSeite{Titel: "Sonstiges", Unterseite: true, MitFuss: true,
			Text:  "Spiele und kleine Werkzeuge, die ganz im Browser laufen. Was du dort eingibst, bleibt auf deinem Gerät.",
			Links: sonstigesLinks(domain)}},
		{filepath.Dir(ImpressumDatei), impressumSeite(impressum)},
	} {
		d, err := seitenDateien(x.dir, x.seite)
		if err != nil {
			return false, err
		}
		for p, b := range d {
			dateien[p] = b
		}
	}
	for _, d := range []string{StartseiteDir, filepath.Join(StartseiteDir, "sonstiges"), filepath.Join(StartseiteDir, "impressum"),
		WerkzeugeDir, filepath.Join(WerkzeugeDir, "symbole")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return false, err
		}
		os.Chmod(d, 0o755)
	}
	ws, err := sonstiges.Dateien()
	if err != nil {
		return false, err
	}
	for n, b := range ws {
		dateien[filepath.Join(WerkzeugeDir, filepath.FromSlash(n))] = b
	}
	geaendert := false
	for p, b := range dateien {
		ch, err := sysx.WriteFileAtomic(p, b, 0o644, 0, 0)
		if err != nil {
			return false, err
		}
		geaendert = geaendert || ch
	}
	return geaendert, nil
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

// zugangsdatenSchuetzen lässt als Ziel der Initialpasswörter nur eine Pipe oder
// eine einfache Datei zu, die root gehört, und nimmt der Datei alle Rechte
// anderer: Eine Shell-Umleitung legt sie sonst mit 0644 an (Audit v2.3, N-10).
func zugangsdatenSchuetzen(f *os.File) error {
	st, err := f.Stat()
	if err != nil {
		return errors.New("Dateideskriptor für Zugangsdaten ungültig")
	}
	if st.Mode()&os.ModeNamedPipe != 0 {
		return nil
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !ok || !st.Mode().IsRegular() || int(sys.Uid) != os.Geteuid() || sys.Nlink > 1 {
		return errors.New("--zugangsdaten-fd braucht eine einfache Datei, die root gehört, oder eine Pipe")
	}
	if err := f.Chmod(0o600); err != nil {
		return errors.New("Rechte der Datei für Zugangsdaten nicht setzbar")
	}
	return nil
}

// zugangsdatenFDPruefen prüft den Dateideskriptor schon vor der ersten Änderung
// am System.
func zugangsdatenFDPruefen(fd int) error {
	k, err := syscall.Dup(fd)
	if err != nil {
		return errors.New("Dateideskriptor für Zugangsdaten ungültig")
	}
	f := os.NewFile(uintptr(k), "zugangsdaten")
	defer f.Close()
	return zugangsdatenSchuetzen(f)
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
	dienste := append([]string{}, verwaltung.Dienste...)
	// Der Zugang der Tor-Freigaben entsteht hier nur bei der
	// Erstinstallation; nach einem Update oder einer späteren Wahl setzt
	// „sudo familienwoelkchen account-reset tor“ das erste Passwort.
	if in.st.Steps["zugaenge"] != "erledigt" && tordateien.LiesWahl(TorDateienWahlPfad) {
		dienste = append(dienste, verwaltung.DienstTorDateien)
	}
	if in.st.Steps["zugaenge"] != "erledigt" && gps.LiesWahl(GPSWahlPfad) {
		dienste = append(dienste, verwaltung.DienstGPS)
	}
	for _, d := range dienste {
		in.disp.Activity("Zugang " + d + " prüfen")
		ok, err := zugang.Vorhanden(ctx, BinLink, d)
		if err != nil {
			return err
		}
		if !ok {
			fehlen = append(fehlen, d)
		}
	}
	occ := nextcloud.Occ{Beat: in.disp.Heartbeat}
	ncDa := true
	if in.st.Inputs.Nextcloud() {
		in.disp.Activity("Nextcloud-Konto hausmeister prüfen")
		var err error
		if ncDa, err = occ.KontoVorhanden(ctx, nextcloud.Hausmeister); err != nil {
			return err
		}
	}
	if len(fehlen) == 0 && !ncDa && in.opt.OhneNetzaenderung && !in.zugangsdatenKanal() {
		// Nachträgliche Wahl aus dem Adminbereich (v2.1): Das erste Passwort
		// setzt wie bei den Tor-Freigaben der Root-Befehl; kein Geheimnis
		// landet in der Auftragsdatenbank.
		fmt.Fprintln(in.out, "Hinweis: Den ersten Nextcloud-Zugang „hausmeister“ setzt auf dem Server: sudo familienwoelkchen account-reset nextcloud-hausmeister")
		return nil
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
		eintraege[i] = zugang.Eintrag{Zugang: verwaltung.DienstTitel[n.dienst], Adresse: "https://" + verwaltung.Unterdomain(n.dienst) + "." + in.st.Inputs.Domain + "/",
			Benutzer: verwaltung.Benutzer, Passwort: n.pw}
	}
	ncPW := ""
	if !ncDa {
		var err error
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
		if err := zugangsdatenSchuetzen(f); err != nil {
			return failStep(ExitUsage, err.Error())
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
		fmt.Fprintln(in.out, `Jeder Bereich hat ein eigenes Passwort. Bei der ersten Anmeldung an jedem
Verwaltungsbereich legst du ein neues Passwort fest und richtest den zweiten Faktor (TOTP) ein. In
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
