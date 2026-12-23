package install

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/etherpad"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/integritaet"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/labor"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/manifest"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/preflight"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/version"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/verwaltung"
)

// PadStartDir enthält die eigene Startseite von pad. (SPEC.md 11.1).
const PadStartDir = "/var/lib/familienwoelkchen-padstart"

// epKonto legt die Gruppe fw-etherpad-web und das Konto fw-etherpad an
// (Primärgruppe fw-etherpad-web: Der Socket gehört damit dieser Gruppe, in der
// nur Caddy und der Broker Mitglied sind). Läuft im Schritt Dienstkonten,
// damit der Broker die Gruppe bei seinem Start vorfindet.
func (in *installer) epKonto(ctx context.Context) error {
	defer eigeneKonten()()
	if _, err := user.LookupGroup(etherpad.WebGruppe); err != nil {
		if err := in.run(ctx, "groupadd", "--system", etherpad.WebGruppe); err != nil {
			return err
		}
	}
	if _, err := user.Lookup(etherpad.Konto); err != nil {
		if err := in.run(ctx, "useradd", "--system", "--no-create-home", "--home-dir", "/nonexistent",
			"--shell", "/usr/sbin/nologin", "--gid", etherpad.WebGruppe, "--comment", "FamilienWoelkchen Etherpad (ab S5)", etherpad.Konto); err != nil {
			return err
		}
	}
	if err := in.run(ctx, "usermod", "--lock", "--expiredate", "", etherpad.Konto); err != nil {
		return err
	}
	if _, err := user.Lookup("caddy"); err == nil {
		return in.run(ctx, "usermod", "--append", "--groups", etherpad.WebGruppe, "caddy")
	}
	return nil
}

func ids(name string) (int, int, error) {
	u, err := user.Lookup(name)
	if err != nil {
		return 0, 0, err
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	return uid, gid, nil
}

// epHeap liefert Heapgrenze und Speichergrenzen je Profil (SPEC.md 20.1:
// 512/256 MiB Heap, darunter bricht Etherpad unter Last ab).
func epHeap(profil string) (heap int, high, max string) {
	if profil == string(preflight.ProfilKlein) {
		return 256, "384M", "448M"
	}
	return 512, "640M", "768M"
}

// stepEtherpad richtet Etherpad ein (SPEC.md 11). Ohne gewähltes Etherpad
// geschieht nichts. Jeder Teil ist wiederholbar.
func (in *installer) stepEtherpad(ctx context.Context) error {
	if !in.st.Inputs.Etherpad {
		return nil
	}
	if err := in.epKonto(ctx); err != nil {
		return err
	}
	uid, gid, err := ids(etherpad.Konto)
	if err != nil {
		return err
	}
	if err := epNodePruefen(ctx); err != nil {
		return failStep(ExitStep, err.Error(), "Den Aufruf wiederholen; der Schritt „Pakete installieren“ richtet Node.js aus der NodeSource-Quelle ein.")
	}

	in.disp.Activity("Etherpad-Bündel entpacken")
	v, err := version.Parse(in.st.Version)
	if err != nil {
		return err
	}
	code := filepath.Join(etherpad.CodeRoot, v.String())
	if _, err := os.Stat(code); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(etherpad.CodeRoot, 0o755); err != nil {
			return err
		}
		archiv := filepath.Join(ReleasesDir, v.String(), manifest.EtherpadName(v, manifest.EigeneArch))
		if err := etherpad.Entpacke(archiv, code); err != nil {
			return failStep(ExitStep, "Etherpad-Bündel nicht entpackbar: "+err.Error(), "Den Aufruf wiederholen; bleibt der Fehler, ist die Freigabe beschädigt.")
		}
	}
	vorher, _ := os.Readlink(etherpad.CodeLink)
	tmp := etherpad.CodeLink + ".neu"
	os.Remove(tmp)
	if err := os.Symlink(code, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, etherpad.CodeLink); err != nil {
		return err
	}
	// Nur aktuelle und vorherige Fassung behalten (Rücknahme eines Updates);
	// ältere Bündel belegen sonst je etwa 260 MB.
	if ents, err := os.ReadDir(etherpad.CodeRoot); err == nil {
		for _, e := range ents {
			p := filepath.Join(etherpad.CodeRoot, e.Name())
			if !e.IsDir() || p == code || p == vorher || strings.HasSuffix(e.Name(), ".neu") {
				continue
			}
			os.RemoveAll(p)
		}
	}

	in.disp.Activity("Etherpad-Datenvolume anlegen")
	if err := os.MkdirAll(etherpad.StateDir, 0o755); err != nil {
		return err
	}
	if err := os.Chmod(etherpad.StateDir, 0o755); err != nil {
		return err
	}
	if _, err := etherpad.Daten.Anlegen(ctx, etherpad.VolumeGroesse, in.disp.Heartbeat); err != nil {
		return failStep(ExitStep, "Etherpad-Volume nicht anlegbar: "+err.Error(), "Freien Platz prüfen und den Aufruf wiederholen.")
	}
	in.volumeVerkleinern(ctx, "etherpad", []string{etherpad.Unit}, etherpad.MountUnit)
	ch, err := put("/etc/systemd/system/"+etherpad.MountUnit, []byte(etherpad.Daten.MountUnitText()), 0o644)
	if err != nil {
		return err
	}
	if ch {
		if err := in.run(ctx, "systemctl", "daemon-reload"); err != nil {
			return err
		}
	}
	if err := in.run(ctx, "systemctl", "enable", "--now", etherpad.MountUnit); err != nil {
		return err
	}
	if !etherpad.Daten.Eingehaengt() {
		return errors.New("Etherpad-Datenvolume nicht eingehängt")
	}
	if _, _, err := etherpad.Daten.Nachbelegen(ctx); err != nil {
		return err
	}
	for _, d := range []string{etherpad.DataDir, etherpad.KonfigDir, etherpad.VarDir, etherpad.PluginDir} {
		if err := ensureDir(d, 0o700, uid, gid); err != nil {
			return err
		}
	}

	// Root-eigene Quelle der Pluginablage (siehe Unit): bei jedem Lauf neu.
	if err := os.RemoveAll(etherpad.PluginQuelle); err != nil {
		return err
	}
	if err := in.run(ctx, "cp", "-a", filepath.Join(code, "src", "plugin_packages"), etherpad.PluginQuelle); err != nil {
		return err
	}
	if err := os.Chmod(etherpad.PluginQuelle, 0o755); err != nil {
		return err
	}
	in.disp.Activity("Etherpad konfigurieren")
	schluessel, err := epSchluessel()
	if err != nil {
		return err
	}
	settings, err := etherpad.SettingsJSON(schluessel)
	if err != nil {
		return err
	}
	ch1, err := sysx.WriteFileAtomic(etherpad.Settings, settings, 0o600, uid, gid)
	if err != nil {
		return err
	}
	plugins, err := os.ReadFile(filepath.Join(code, etherpad.MetaDir, "installed_plugins.json"))
	if err != nil {
		return err
	}
	ch2, err := sysx.WriteFileAtomic(filepath.Join(etherpad.VarDir, "installed_plugins.json"), plugins, 0o600, uid, gid)
	// Neue Pluginfassung: Neustart nötig, auch wenn sich sonst nichts ändert.
	ch2 = ch2 || vorher != code
	if err != nil {
		return err
	}
	if _, err := os.Stat(etherpad.SperreDatei); errors.Is(err, os.ErrNotExist) {
		// Den Zustand setzt danach allein der Broker (Festplattenschutz).
		if _, err := sysx.WriteFileAtomic(etherpad.SperreDatei, []byte(etherpad.SchutzOffen+"\n"), 0o644, 0, 0); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(etherpad.CaddySperre), 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(etherpad.CaddySperre); errors.Is(err, os.ErrNotExist) {
		if _, err := sysx.WriteFileAtomic(etherpad.CaddySperre, []byte(etherpad.CaddySperreText(false)), 0o644, 0, 0); err != nil {
			return err
		}
	}
	heap, high, max := epHeap(in.st.Inputs.Profil)
	unit, err := render("etherpad.service.tmpl", map[string]any{"Code": code, "Heap": heap, "MemoryHigh": high, "MemoryMax": max})
	if err != nil {
		return err
	}
	ch3, err := put("/etc/systemd/system/"+etherpad.Unit, unit, 0o644)
	if err != nil {
		return err
	}
	if ch3 {
		if err := in.run(ctx, "systemctl", "daemon-reload"); err != nil {
			return err
		}
	}
	if err := in.run(ctx, "systemctl", "enable", etherpad.Unit); err != nil {
		return err
	}
	in.disp.Activity("Etherpad starten und prüfen")
	if ch1 || ch2 || ch3 || !runsCurrent(ctx, etherpad.Unit) {
		sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reset-failed", etherpad.Unit}, Timeout: 30 * time.Second})
		if err := in.run(ctx, "systemctl", "restart", etherpad.Unit); err != nil {
			return failStep(ExitStep, "Etherpad startet nicht: "+err.Error(), "Mit „sudo familienwoelkchen diagnose etherpad“ die Ursache ansehen und den Aufruf wiederholen.")
		}
	}
	c := &etherpad.Client{Socket: etherpad.Socket, Schluessel: schluessel, Timeout: 10 * time.Second}
	var letzter error
	if err := waitFor(ctx, 3*time.Minute, func() bool {
		_, letzter = c.Uebersicht(ctx)
		return letzter == nil
	}, in.disp.Heartbeat); err != nil {
		return failStep(ExitStep, fmt.Sprintf("Etherpad antwortet nicht: %v", letzter),
			"Mit „sudo familienwoelkchen diagnose etherpad“ die Ursache ansehen und den Aufruf wiederholen.")
	}
	if _, err := writePadStart(in.st.Inputs.Domain); err != nil {
		return err
	}
	_, err = sysx.WriteFileAtomic(etherpad.Markierung, []byte(v.String()+"\n"), 0o644, 0, 0)
	return err
}

// epSchluessel liest oder erzeugt den internen Schlüssel (root, 0600).
func epSchluessel() (string, error) {
	if b, err := os.ReadFile(etherpad.SchluesselDatei); err == nil {
		return strings.TrimSpace(string(b)), nil
	}
	k, err := etherpad.NeuerSchluessel()
	if err != nil {
		return "", err
	}
	_, err = sysx.WriteFileAtomic(etherpad.SchluesselDatei, []byte(k+"\n"), 0o600, 0, 0)
	return k, err
}

// epNodePruefen verlangt Node.js in der Hauptversion des Bündels.
func epNodePruefen(ctx context.Context) error {
	out, err := sysx.Output(ctx, sysx.Cmd{Prog: "/usr/bin/node", Args: []string{"--version"}, Timeout: 30 * time.Second})
	if err != nil {
		return fmt.Errorf("Node.js fehlt: %w", err)
	}
	if !strings.HasPrefix(strings.TrimSpace(string(out)), "v26.") {
		return fmt.Errorf("Node.js %s gefunden, Etherpad braucht Version 26", strings.TrimSpace(string(out)))
	}
	return nil
}

// --- Startseite von pad. (SPEC.md 11.1) --------------------------------------

var padStartTpl = template.Must(template.New("pad").Parse(`<!doctype html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex, nofollow">
<title>Etherpad – FamilienWölkchen</title>
<link rel="stylesheet" href="/fw-start/stil.css">
<script src="/fw-start/start.js" defer></script>
</head>
<body>
<header class="kopf"><a class="marke" href="https://{{.Domain}}/">FamilienWölkchen</a></header>
<main>
<h1>Gemeinsam schreiben</h1>
<p>Hier könnt ihr ohne Anmeldung gemeinsam einen Text schreiben. Gib einen Namen für dein Pad ein und öffne es; gibt es das Pad noch nicht, wird es angelegt. Teile danach einfach den Link.</p>
<form class="formular" method="get" action="/oeffnen">
<label for="name">Name des Pads</label>
<input id="name" name="name" required maxlength="50" pattern="[A-Za-z0-9][A-Za-z0-9_\-]{0,49}" autocomplete="off" spellcheck="false" placeholder="etwa urlaub-2027">
<p class="hinweis">Buchstaben a–z, Ziffern, Bindestrich und Unterstrich, höchstens 50 Zeichen.</p>
<p><button type="submit">Pad öffnen oder anlegen</button> <button type="button" id="zufall" hidden>Zufälligen Namen vorschlagen</button></p>
</form>
<h2>Bitte beachten</h2>
<ul>
<li><strong>Öffentlich:</strong> Alle, die den Link kennen oder den Namen erraten, können mitlesen und den Text bearbeiten. Schreibe deshalb keine vertraulichen Informationen hinein. Ein zufälliger Name ist schwerer zu erraten.</li>
<li><strong>Löschfrist:</strong> Ein Pad wird zwei Monate nach der letzten Bearbeitung automatisch gelöscht. Bleibt ein neues Pad unbearbeitet, wird es schon nach einem Tag gelöscht.</li>
<li>Die Löschung betrifft den laufenden Dienst. Kopien, die jemand schon heruntergeladen hat, bleiben davon unberührt.</li>
<li>Eine Liste aller Pads gibt es nicht.</li>
</ul>
<h2>Über dieses Etherpad</h2>
<p>Hier läuft Etherpad 3, ein freies Programm zum gemeinsamen Schreiben, in einer bewusst schlanken und abgesicherten Einrichtung:</p>
<ul>
<li><strong>Kein Chat:</strong> Der Chat neben dem Text ist abgeschaltet; Chatnachrichten werden nicht gespeichert.</li>
<li><strong>Kein Import:</strong> Dateien lassen sich nicht in ein Pad hochladen. Herunterladen als Text, HTML oder Etherpad-Datei geht weiterhin.</li>
<li><strong>Keine fremden Erweiterungen:</strong> Außer einer eigenen Erweiterung von FamilienWölkchen, die unter anderem Löschfristen und Grenzen umsetzt, sind keine Plugins installiert.</li>
<li><strong>Keine Verbindungen nach außen:</strong> Der Etherpad-Dienst selbst hat keinen Zugang zum Internet. Er sucht nicht nach Updates und lädt keinen Pluginkatalog.</li>
<li><strong>Keine IP-Adressen:</strong> Etherpad speichert und protokolliert die IP-Adressen der Schreibenden nicht.</li>
<li><strong>Grenzen:</strong> Größe eines Pads, Änderungen pro Sekunde, gleichzeitige Verbindungen und der gesamte Speicherplatz sind begrenzt, damit niemand den Dienst überlasten kann.</li>
<li><strong>Weniger Angriffsfläche:</strong> Datenbanktreiber und andere Programmteile, die hier nicht gebraucht werden, sind aus dem ausgelieferten Paket entfernt. Die genaue Versionsnummer gibt der Server nicht preis.</li>
</ul>
<p><strong>Löschcode:</strong> Legst du ein neues Pad an, zeigt Etherpad deinem Browser einmal einen Löschcode an. Bewahre ihn auf: Damit kannst du das Pad später selbst sofort und endgültig löschen, statt auf die Löschfrist zu warten.</p>
</main>
</body>
</html>
`))

// padStartJS schlägt einen zufälligen Namen vor (nur lokal im Browser).
const padStartJS = `'use strict';
document.addEventListener('DOMContentLoaded', () => {
  const k = document.getElementById('zufall');
  const f = document.getElementById('name');
  if (!k || !f || !window.crypto) return;
  k.hidden = false;
  k.addEventListener('click', () => {
    const z = 'abcdefghijkmnopqrstuvwxyz23456789';
    const b = new Uint8Array(14);
    window.crypto.getRandomValues(b);
    let s = '';
    for (const x of b) s += z[x % z.length];
    f.value = s.slice(0, 5) + '-' + s.slice(5, 10) + '-' + s.slice(10);
    f.focus();
  });
});
`

func writePadStart(domain string) (bool, error) {
	bild, err := gespeichertesErscheinungsbild()
	if err != nil {
		return false, err
	}
	var b bytes.Buffer
	if err := padStartTpl.Execute(&b, map[string]string{"Domain": domain}); err != nil {
		return false, err
	}
	dir := filepath.Join(PadStartDir, "fw-start")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false, err
	}
	os.Chmod(PadStartDir, 0o755)
	os.Chmod(dir, 0o755)
	geaendert := false
	for name, inhalt := range map[string][]byte{
		filepath.Join(PadStartDir, "index.html"): b.Bytes(),
		filepath.Join(dir, "stil.css"):           verwaltung.Stil(bild),
		filepath.Join(dir, "start.js"):           []byte(padStartJS),
	} {
		ch, err := sysx.WriteFileAtomic(name, inhalt, 0o644, 0, 0)
		if err != nil {
			return false, err
		}
		geaendert = geaendert || ch
	}
	return geaendert, nil
}

// etherpadReste löscht die Abwahl.
var etherpadReste = []string{etherpad.VolumeImage, etherpad.Markierung, etherpad.KonfigDir, etherpad.SchluesselDatei,
	etherpad.PluginDir, etherpad.PluginQuelle, etherpad.SperreDatei}

// EtherpadAbwaehlen entfernt Etherpad aus der laufenden Installation
// (SPEC.md 3.3.1), ausgeführt vom Root-Jobdienst nach frischer Bestätigung im
// Adminbereich. Die Pads hat der Aufrufer vorher über das Plugin gelöscht.
// Danach: Dienst und Volume weg (die Volumedatei wird gelöscht, damit keine
// Reste gelöschter Pads bleiben), Installationszustand ohne Etherpad,
// Caddyfile und Startseite ohne pad.; Reaktivieren mit „install --mit-etherpad“.
func EtherpadAbwaehlen(ctx context.Context, schritt func(int)) error {
	st, err := LoadState()
	if err != nil || st == nil {
		return errors.New("Installationszustand nicht lesbar")
	}
	// Testbuild: Laborprofil wie im Installer, sonst zeigte das Caddyfile auf
	// die echte Zertifizierungsstelle.
	if labor.Active() == nil && labor.Available {
		if _, err := os.Stat(LaborFile); err == nil {
			if err := labor.Load(LaborFile); err != nil {
				return err
			}
		}
	}
	schritt(1)
	lauf := func(args ...string) error {
		_, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: args, Timeout: 3 * time.Minute})
		return err
	}
	if err := lauf("disable", "--now", etherpad.Unit); err != nil {
		return err
	}
	if err := lauf("disable", "--now", etherpad.MountUnit); err != nil {
		return err
	}
	// Nur die eigenen Autostart-Einträge in die Ausgangslage der
	// Integritätsprüfung übernehmen (SPEC.md 16.5).
	(&integritaet.Pruefer{}).UnitsAngleichen(etherpad.Unit, etherpad.MountUnit)
	// Ein beim Stoppen beendeter Dienst gälte sonst als fehlgeschlagen.
	sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reset-failed", etherpad.Unit, etherpad.MountUnit}, Timeout: time.Minute})
	if etherpad.Daten.Eingehaengt() {
		return errors.New("Etherpad-Volume ist noch eingehängt")
	}
	// Alles, was die Wiederwahl neu anlegt: auch interner Schlüssel,
	// Sitzungsschlüssel und Pluginablage (Audit v2.3, N-12). RemoveAll folgt
	// keinen Symlinks; das Konfigurationsverzeichnis gehört dem Dienst.
	for _, p := range etherpadReste {
		if err := os.RemoveAll(p); err != nil {
			return err
		}
	}
	schritt(2)
	st.Inputs.Etherpad = false
	if err := st.Save(); err != nil {
		return err
	}
	in := &installer{st: st}
	cf, err := in.caddyfile(st.HSTS)
	if err != nil {
		return err
	}
	if _, err := put("/etc/caddy/Caddyfile", cf, 0o644); err != nil {
		return err
	}
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "caddy", Args: []string{"validate", "--config", "/etc/caddy/Caddyfile", "--adapter", "caddyfile"}, Timeout: time.Minute}); err != nil {
		return fmt.Errorf("Caddy-Konfiguration ungültig: %w", err)
	}
	if err := lauf("reload", "caddy.service"); err != nil {
		return err
	}
	if _, err := writeStartseite(st.Inputs); err != nil {
		return err
	}
	return os.RemoveAll(PadStartDir)
}
