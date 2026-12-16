package install

// Tor-Freigaben (SPEC.md 3.3.1, 10.6): drei Dienstkonten, Units, Datenvolume
// und die Caddy-Datei von tor.HAUPTDOMAIN. Konten und Units richtet der
// Installer immer ein; Volume, Ablage und Verwaltung laufen nur, wenn die
// Komponente gewählt ist. Die Tor-Instanz der Onion-Dienste startet und
// stoppt der Broker mit der ersten und letzten aktiven Freigabe.
//
// Ein Update, das die Komponente zum ersten Mal mitbringt, schaltet sie ein,
// wenn DNS, Arbeitsspeicher und Platz passen; sonst bleibt sie aus und der
// Grund steht im Adminbereich. Der Zugang unter tor. hat danach noch kein
// Passwort: Das erste setzt „sudo familienwoelkchen account-reset tor“.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/integritaet"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/konto"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lernen"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/preflight"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/verwaltung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/volume"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/xmpp"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/zugang"
)

// TorDateienDaten ist das Datenvolume der Chiffrate.
var TorDateienDaten = volume.Volume{Name: "Tor-Freigaben", Image: tordateien.VolumeImage, Mount: tordateien.Mount, Label: "fw-torablage"}

// Im Test ersetzbar.
var (
	TorDateienWahlPfad     = tordateien.WahlPfad
	TorDateienPruefungPfad = tordateien.PruefungPfad
	TorDateienCaddyHost    = tordateien.CaddyHost
	// torDateienFrei ist der freie Platz auf dem Dateisystem von /var/lib.
	torDateienFrei = func() (uint64, error) {
		var s syscall.Statfs_t
		if err := syscall.Statfs("/var/lib", &s); err != nil {
			return 0, err
		}
		return s.Bavail * uint64(s.Bsize), nil
	}
	torDateienMem = preflight.MemTotal
)

// Dienstunits der Tor-Freigaben.
const (
	torVerwaltungSocket  = "familienwoelkchen-verwaltung@" + tordateien.Dienst + ".socket"
	torVerwaltungService = "familienwoelkchen-verwaltung@" + tordateien.Dienst + ".service"
	torVerwaltungDropIn  = "/etc/systemd/system/familienwoelkchen-verwaltung@" + tordateien.Dienst + ".service.d/familienwoelkchen-tordateien.conf"
)

// TorDateienUnits sind alle Units der Komponente (Abwahl, Integritätsprüfung).
func TorDateienUnits() []string {
	return []string{torVerwaltungService, torVerwaltungSocket, tordateien.AblageUnit, tordateien.OnionSocketUnit, tordateien.OnionUnit, tordateien.MountUnit}
}

// torDateienKonten legt fw-tordateien (Verwaltung), fw-torablage (Ablage)
// und fw-toronion (Tor) an. Die Verwaltung ist Mitglied der Gruppe der
// Ablage (API-Socket), Verwaltung und Ablage sprechen mit dem Broker.
func (in *installer) torDateienKonten(ctx context.Context) error {
	for _, k := range []struct {
		name, zweck string
		broker      bool
	}{
		{zugang.Konto(tordateien.Dienst), "Verwaltung der Tor-Freigaben (ab v2.0)", true},
		{tordateien.AblageKonto, "Ablage der Tor-Freigaben (ab v2.0)", true},
		{tordateien.OnionKonto, "Tor-Instanz der Onion-Dienste (ab v2.0)", false},
	} {
		if _, err := user.Lookup(k.name); err != nil {
			if err := in.run(ctx, "useradd", "--system", "--no-create-home", "--home-dir", "/nonexistent",
				"--shell", "/usr/sbin/nologin", "--user-group", "--comment", "FamilienWoelkchen "+k.zweck, k.name); err != nil {
				return err
			}
		}
		if k.broker && !inGruppe(k.name, "fw-broker") {
			if err := in.run(ctx, "usermod", "--append", "--groups", "fw-broker", k.name); err != nil {
				return err
			}
		}
		if err := in.run(ctx, "usermod", "--lock", "--expiredate", "", k.name); err != nil {
			return err
		}
	}
	if !inGruppe(zugang.Konto(tordateien.Dienst), tordateien.APIGruppe) {
		if err := in.run(ctx, "usermod", "--append", "--groups", tordateien.APIGruppe, zugang.Konto(tordateien.Dienst)); err != nil {
			return err
		}
	}
	return nil
}

// torDateienPflicht: Erstinstallation mit gewählten Tor-Freigaben. Dann
// prüft die Vorprüfung tor.HAUPTDOMAIN, und der HTTPS-Schritt verlangt sein
// Zertifikat.
func torDateienPflicht(st *State, opt Options) bool {
	if st != nil && st.Steps["https"] == "erledigt" {
		return false
	}
	if tordateien.WahlBekannt(TorDateienWahlPfad) {
		return tordateien.LiesWahl(TorDateienWahlPfad)
	}
	return !opt.NoTorFreigaben && (st == nil || st.Steps["zugaenge"] != "erledigt")
}

// torDateienDateienAnlegen legt die importierte Caddy-Datei leer an.
func torDateienDateienAnlegen() error {
	if _, err := os.Stat(TorDateienCaddyHost); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(TorDateienCaddyHost), 0o755); err != nil {
			return err
		}
		if err := os.Chmod(filepath.Dir(TorDateienCaddyHost), 0o755); err != nil {
			return err
		}
		if _, err := put(TorDateienCaddyHost, []byte(tordateien.CaddyHostLeer), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// torDateienPlatzNoetig ist der freie Platz, den das Anlegen des Volumes
// voraussetzt: Volume plus die Posten des Plattenplans, die frei bleiben
// sollen (wie beim Nextcloud-Volume).
func torDateienPlatzNoetig() uint64 { return tordateien.VolumeStandard + preflight.FreiNachNextcloud() }

// TorDateienVoraussetzung prüft Arbeitsspeicher und Platz für das
// Einschalten (Update oder Wahl im Adminbereich); leer heißt: passt.
func TorDateienVoraussetzung(wahl map[string]bool) string {
	if !volumeVorhanden() {
		frei, err := torDateienFrei()
		if err != nil {
			return "Der freie Platz ist nicht lesbar."
		}
		if frei < torDateienPlatzNoetig() {
			return fmt.Sprintf("Zu wenig freier Platz: Die Tor-Freigaben brauchen %s für ihren Speicher und die Reserve der übrigen Bereiche; frei sind %s.",
				gibText(torDateienPlatzNoetig()), gibText(frei))
		}
	}
	mem, err := torDateienMem()
	if err != nil {
		return "Der Arbeitsspeicher ist nicht lesbar."
	}
	w := map[string]bool{}
	for k, v := range wahl {
		w[k] = v
	}
	w[tordateien.KomponentenID] = true
	if bedarf, verf, ok := RAMPasst(w, mem); !ok {
		return fmt.Sprintf("Zu wenig Arbeitsspeicher: Mit den Tor-Freigaben brauchen die gewählten Komponenten mit Reserve etwa %d MiB; der Server hat %d MiB.", bedarf, verf)
	}
	return ""
}

func volumeVorhanden() bool {
	fi, err := os.Stat(tordateien.VolumeImage)
	return err == nil && fi.Mode().IsRegular()
}

func gibText(b uint64) string {
	return strings.Replace(fmt.Sprintf("%.1f GB", float64(b)/1e9), ".", ",", 1)
}

// aktuelleWahl ist die Wahl der übrigen Komponenten dieser Installation.
func (in *installer) aktuelleWahl() map[string]bool {
	w := in.opt.wahlAusOptionen()
	w["lernspiele"] = lernen.LiesWahl(LernenWahlPfad)
	delete(w, tordateien.KomponentenID)
	// XMPP zählt erst mit gespeicherter Wahl (ein Update prüft es danach).
	if xmpp.WahlBekannt(XMPPWahlPfad) {
		w[xmpp.KomponentenID] = xmpp.LiesWahl(XMPPWahlPfad)
	} else {
		delete(w, xmpp.KomponentenID)
	}
	return w
}

func torDateienGewaehltFuerWahl() bool { return tordateien.LiesWahl(TorDateienWahlPfad) }

// torDateienWahlNachUpdate entscheidet über die neue Komponente: an, wenn
// DNS, Arbeitsspeicher und Platz passen; sonst aus mit Grund.
func (in *installer) torDateienWahlNachUpdate(ctx context.Context) (bool, string) {
	v6 := ""
	if in.st.Inputs.UseIPv6 {
		v6 = in.st.Inputs.IPv6
	}
	qctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	befund := lernenDNS(qctx, tordateien.Host(in.st.Inputs.Domain), in.st.Inputs.IPv4, v6)
	cancel()
	if len(befund) > 0 {
		return false, "Der DNS-Eintrag für " + tordateien.Host(in.st.Inputs.Domain) + " fehlt oder zeigt nicht auf diesen Server."
	}
	if g := TorDateienVoraussetzung(in.aktuelleWahl()); g != "" {
		return false, g
	}
	return true, ""
}

// stepTorDateien richtet die Tor-Freigaben ein (wiederholbar).
func (in *installer) stepTorDateien(ctx context.Context) error {
	in.disp.Activity("Konten der Tor-Freigaben")
	if err := in.torDateienKonten(ctx); err != nil {
		return err
	}
	// Wahl: bei der Erstinstallation nach der Komponentenwahl; nach einem
	// Update, das die Komponente erstmals bringt, nach den Voraussetzungen;
	// danach im Adminbereich.
	if !tordateien.WahlBekannt(TorDateienWahlPfad) {
		gewaehlt, grund := !in.opt.NoTorFreigaben, ""
		if in.st.Steps["zugaenge"] == "erledigt" {
			in.disp.Activity("Voraussetzungen der neuen Komponente Tor-Freigaben prüfen")
			gewaehlt, grund = in.torDateienWahlNachUpdate(ctx)
		}
		if grund != "" {
			p := tordateien.LiesPruefung(TorDateienPruefungPfad)
			p.Grund, p.Geprueft = grund, tordateien.UnixZeit()
			// Das Ereignis dazu setzt der Jobausführer bei seiner
			// täglichen Planung.
			if err := tordateien.SchreibePruefung(TorDateienPruefungPfad, p); err != nil {
				return err
			}
		}
		if err := tordateien.SchreibeWahl(TorDateienWahlPfad, gewaehlt); err != nil {
			return err
		}
	}
	gewaehlt := tordateien.LiesWahl(TorDateienWahlPfad)

	in.disp.Activity("Dienste der Tor-Freigaben einrichten")
	if err := torDateienGrundlage(); err != nil {
		return err
	}
	ch, err := torDateienUnitsSchreiben()
	if err != nil {
		return err
	}
	if ch {
		if err := in.run(ctx, "systemctl", "daemon-reload"); err != nil {
			return err
		}
	}
	if gewaehlt {
		if err := TorDateienStarten(ctx, ch, in.disp.Heartbeat); err != nil {
			return failStep(ExitStep, err.Error(), "Freien Platz prüfen und den Aufruf wiederholen. „sudo familienwoelkchen selbsttest“ zeigt den Zustand.")
		}
	} else if err := torDateienStoppen(ctx); err != nil {
		return err
	}

	in.disp.Activity("DNS von " + tordateien.Host(in.st.Inputs.Domain) + " prüfen")
	p, err := TorDateienAnwenden(ctx, in.st, false)
	if err != nil {
		return err
	}
	if gewaehlt && !p.Aktiv && torDateienPflicht(in.st, in.opt) {
		hilfe := append([]string{}, p.Befund...)
		hilfe = append(hilfe, "Den DNS-Eintrag setzen und den Aufruf wiederholen, oder ohne Tor-Freigaben installieren (--komponenten ohne torfreigaben).")
		return failStep(ExitStep, "DNS von "+tordateien.Host(in.st.Inputs.Domain)+" zeigt nicht auf diesen Server", hilfe...)
	}
	return nil
}

// torDateienGrundlage legt Schlüssel, Datenverzeichnis der Verwaltung und
// das Konfigurationsverzeichnis der Onion-Instanz an (immer).
func torDateienGrundlage() error {
	if err := os.MkdirAll(zugang.GeheimDir, 0o700); err != nil {
		return err
	}
	p := zugang.SealKeyPath(tordateien.Dienst)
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
	if err := zugang.PrepareDataDir(tordateien.Dienst); err != nil {
		return err
	}
	g, err := user.LookupGroup(tordateien.OnionKonto)
	if err != nil {
		return err
	}
	gid, _ := strconv.Atoi(g.Gid)
	// root:fw-toronion 2750: Der Broker schreibt (root ohne Capabilities,
	// also nur als Eigentümer), Tor liest über die Gruppe; setgid vererbt
	// die Gruppe an torrc und Seeds.
	for _, d := range []string{tordateien.OnionKonfigDir, tordateien.OnionSchluesselDir} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			return err
		}
		if err := os.Chown(d, 0, gid); err != nil {
			return err
		}
		if err := os.Chmod(d, 0o750|os.ModeSetgid); err != nil {
			return err
		}
	}
	if _, err := os.Lstat(tordateien.OnionTorrc); errors.Is(err, os.ErrNotExist) {
		t, err := tordateien.Torrc(nil)
		if err != nil {
			return err
		}
		if _, err := sysx.WriteFileAtomic(tordateien.OnionTorrc, []byte(t), 0o640, 0, gid); err != nil {
			return err
		}
	}
	return torDateienDateienAnlegen()
}

// torDateienUnitsSchreiben schreibt alle Units der Komponente.
func torDateienUnitsSchreiben() (bool, error) {
	geaendert := false
	for _, f := range []struct {
		pfad string
		text []byte
	}{
		{"/etc/systemd/system/" + tordateien.OnionSocketUnit, file("torablage.socket")},
		{"/etc/systemd/system/" + tordateien.AblageUnit, file("torablage.service")},
		{"/etc/systemd/system/" + tordateien.OnionUnit, file("toronion.service")},
		{"/etc/systemd/system/" + tordateien.MountUnit, []byte(TorDateienDaten.MountUnitText())},
		{torVerwaltungDropIn, file("verwaltung-tordateien.conf")},
	} {
		ch, err := put(f.pfad, f.text, 0o644)
		if err != nil {
			return false, err
		}
		geaendert = geaendert || ch
	}
	return geaendert, nil
}

// TorDateienStarten legt Volume und Ablageverzeichnis an und startet Ablage
// und Verwaltung. Die Tor-Instanz startet der Broker mit der ersten aktiven
// Freigabe; läuft sie schon, lädt sie geänderte Units neu.
func TorDateienStarten(ctx context.Context, neu bool, beat sysx.Beat) error {
	if !volumeVorhanden() {
		frei, err := torDateienFrei()
		if err != nil {
			return err
		}
		if frei < torDateienPlatzNoetig() {
			return fmt.Errorf("zu wenig freier Platz für die Tor-Freigaben (nötig %s, frei %s)", gibText(torDateienPlatzNoetig()), gibText(frei))
		}
	}
	if err := os.MkdirAll(tordateien.VolumeDir, 0o700); err != nil {
		return err
	}
	if _, err := TorDateienDaten.Anlegen(ctx, tordateien.VolumeStandard, beat); err != nil {
		return fmt.Errorf("Volume der Tor-Freigaben nicht anlegbar: %w", err)
	}
	lauf := func(args ...string) error {
		_, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: args, Timeout: 2 * time.Minute})
		return err
	}
	if err := lauf("enable", "--now", tordateien.MountUnit); err != nil {
		return err
	}
	if !TorDateienDaten.Eingehaengt() {
		return errors.New("Volume der Tor-Freigaben nicht eingehängt")
	}
	if _, _, err := TorDateienDaten.Nachbelegen(ctx); err != nil {
		return err
	}
	u, err := user.Lookup(tordateien.AblageKonto)
	if err != nil {
		return err
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	daten := filepath.Join(tordateien.Mount, "daten")
	if err := os.MkdirAll(daten, 0o700); err != nil {
		return err
	}
	if err := os.Chown(daten, uid, gid); err != nil {
		return err
	}
	if err := os.Chmod(daten, 0o700); err != nil {
		return err
	}
	if err := lauf("enable", tordateien.OnionSocketUnit, tordateien.AblageUnit, torVerwaltungSocket, torVerwaltungService); err != nil {
		return err
	}
	for _, s := range []string{tordateien.OnionSocketUnit, torVerwaltungSocket} {
		if err := lauf("start", s); err != nil {
			return err
		}
	}
	for _, svc := range []string{tordateien.AblageUnit, torVerwaltungService} {
		if neu || !runsCurrent(ctx, svc) {
			sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reset-failed", svc}, Timeout: 30 * time.Second})
			if err := lauf("restart", svc); err != nil {
				return fmt.Errorf("%s startet nicht: %w", svc, err)
			}
		}
	}
	if neu {
		sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"try-restart", tordateien.OnionUnit}, Timeout: time.Minute})
	}
	return waitFor(ctx, 30*time.Second, func() bool {
		_, e1 := os.Stat(tordateien.APISocket)
		_, e2 := os.Stat(tordateien.WebSocket)
		return e1 == nil && e2 == nil && runsCurrent(ctx, tordateien.AblageUnit) && runsCurrent(ctx, torVerwaltungService)
	}, func() {
		if beat != nil {
			beat()
		}
	})
}

// torDateienStoppen hält alle Dienste der Komponente an (abgewählt). Das
// Volume bleibt eingehängt, bis die Abwahl es löscht.
func torDateienStoppen(ctx context.Context) error {
	units := []string{torVerwaltungService, torVerwaltungSocket, tordateien.OnionUnit, tordateien.AblageUnit, tordateien.OnionSocketUnit}
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: append([]string{"disable", "--now"}, units...), Timeout: 2 * time.Minute}); err != nil {
		return err
	}
	sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: append([]string{"reset-failed"}, units...), Timeout: 30 * time.Second})
	return nil
}

// TorDateienAnwenden prüft das DNS von tor.HAUPTDOMAIN (nur gewählt), legt
// das Ergebnis ab und schreibt die Caddy-Datei. Wie bei den Lernspielen
// bleibt eine aktive Komponente aktiv, bis sie abgewählt wird.
func TorDateienAnwenden(ctx context.Context, st *State, neuLaden bool) (tordateien.Pruefung, error) {
	vorher := tordateien.LiesPruefung(TorDateienPruefungPfad)
	p := tordateien.Pruefung{Geprueft: tordateien.UnixZeit()}
	if tordateien.LiesWahl(TorDateienWahlPfad) {
		v6 := ""
		if st.Inputs.UseIPv6 {
			v6 = st.Inputs.IPv6
		}
		qctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		p.Befund = lernenDNS(qctx, tordateien.Host(st.Inputs.Domain), st.Inputs.IPv4, v6)
		cancel()
		p.Aktiv = len(p.Befund) == 0 || vorher.Aktiv
		p.Zertifikat = vorher.Zertifikat && p.Aktiv
	} else {
		// Der Grund einer ausgelassenen Einschaltung bleibt bis zur Wahl
		// sichtbar.
		p.Grund = vorher.Grund
	}
	host := tordateien.CaddyHostLeer
	if p.Aktiv {
		var err error
		if host, err = tordateien.CaddyText(st.Inputs.Domain); err != nil {
			return p, err
		}
	}
	geaendert, err := torDateienCaddySchreiben(ctx, host, neuLaden)
	if err != nil {
		return p, err
	}
	if geaendert {
		p.Zertifikat = false
	}
	return p, tordateien.SchreibePruefung(TorDateienPruefungPfad, p)
}

// TorDateienZertifikatPruefen wartet bis zu frist auf ein gültiges
// Zertifikat für tor.HAUPTDOMAIN (nur aktive Komponente).
func TorDateienZertifikatPruefen(ctx context.Context, st *State, frist time.Duration) bool {
	p := tordateien.LiesPruefung(TorDateienPruefungPfad)
	if !p.Aktiv {
		return false
	}
	ende := time.Now().Add(frist)
	for {
		if lernenZertifikat(ctx, st.Inputs.IPv4, tordateien.Host(st.Inputs.Domain)) == nil {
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
	tordateien.SchreibePruefung(TorDateienPruefungPfad, p)
	return p.Zertifikat
}

func torDateienCaddySchreiben(ctx context.Context, host string, neuLaden bool) (bool, error) {
	if err := torDateienDateienAnlegen(); err != nil {
		return false, err
	}
	alt, err := os.ReadFile(TorDateienCaddyHost)
	if err != nil {
		return false, err
	}
	if bytes.Equal(alt, []byte(host)) {
		return false, nil
	}
	if _, err := sysx.WriteFileAtomic(TorDateienCaddyHost, []byte(host), 0o644, os.Getuid(), os.Getgid()); err != nil {
		return false, err
	}
	if !neuLaden {
		return true, nil
	}
	if err := caddyPruefenUndLaden(ctx); err != nil {
		sysx.WriteFileAtomic(TorDateienCaddyHost, alt, 0o644, os.Getuid(), os.Getgid())
		caddyPruefenUndLaden(context.Background())
		return false, fmt.Errorf("Tor-Freigaben: %w", err)
	}
	return true, nil
}

// torDateienAutostartAngleichen übernimmt geänderte Autostart-Einträge in
// die Ausgangslage der Integritätsprüfung (SPEC.md 16.5).
var torDateienAutostartAngleichen = func() {
	(&integritaet.Pruefer{}).UnitsAngleichen(TorDateienUnits()...)
}

// TorDateienAnwaehlen wählt die Tor-Freigaben (Auftrag „tordateien-anwahl“).
// Der Zugang unter tor. bekommt sein erstes Passwort danach mit „sudo
// familienwoelkchen account-reset tor“.
func TorDateienAnwaehlen(ctx context.Context, st *State, wahl map[string]bool, schritt func(int)) (tordateien.Pruefung, error) {
	schritt(0)
	if g := TorDateienVoraussetzung(wahl); g != "" {
		return tordateien.Pruefung{}, errors.New(g)
	}
	if err := tordateien.SchreibeWahl(TorDateienWahlPfad, true); err != nil {
		return tordateien.Pruefung{}, err
	}
	if err := torDateienGrundlage(); err != nil {
		return tordateien.Pruefung{}, err
	}
	schritt(1)
	if err := TorDateienStarten(ctx, false, nil); err != nil {
		return tordateien.Pruefung{}, err
	}
	torDateienAutostartAngleichen()
	schritt(2)
	p, err := TorDateienAnwenden(ctx, st, true)
	if err != nil {
		return p, err
	}
	if p.Aktiv {
		p.Zertifikat = TorDateienZertifikatPruefen(ctx, st, 90*time.Second)
	}
	return p, nil
}

// TorDateienAbwaehlen wählt die Tor-Freigaben ab (Auftrag
// „tordateien-abwahl“): Erst endet die Verwaltung unter tor., dann die
// Onion-Dienste und die Ablage; danach werden alle Freigaben, Chiffrate,
// Onion-Schlüssel, das Volume und der Zugang gelöscht.
func TorDateienAbwaehlen(ctx context.Context, st *State, schritt func(int)) error {
	schritt(0)
	if err := tordateien.SchreibeWahl(TorDateienWahlPfad, false); err != nil {
		return err
	}
	if _, err := TorDateienAnwenden(ctx, st, true); err != nil {
		return err
	}
	schritt(1)
	if err := torDateienStoppen(ctx); err != nil {
		return err
	}
	schritt(2)
	if err := torDateienDatenLoeschen(ctx); err != nil {
		return err
	}
	torDateienAutostartAngleichen()
	return nil
}

// torDateienDatenLoeschen entfernt alle Daten der Komponente; Konten,
// Units und der TOTP-Schutzschlüssel bleiben (eine neue Wahl beginnt leer).
func torDateienDatenLoeschen(ctx context.Context) error {
	leeren := func(dir string) error {
		ents, err := os.ReadDir(dir)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		for _, e := range ents {
			if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
				return err
			}
		}
		return nil
	}
	if TorDateienDaten.Eingehaengt() {
		if err := leeren(filepath.Join(tordateien.Mount, "daten")); err != nil {
			return err
		}
	}
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"disable", "--now", tordateien.MountUnit}, Timeout: 2 * time.Minute}); err != nil {
		return err
	}
	sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reset-failed", tordateien.MountUnit}, Timeout: 30 * time.Second})
	if TorDateienDaten.Eingehaengt() {
		return errors.New("Volume der Tor-Freigaben ist noch eingehängt")
	}
	for _, d := range []string{tordateien.VolumeDir, tordateien.AblageDir, tordateien.OnionStateDir, tordateien.OnionSchluesselDir, zugang.DataDir(verwaltung.DienstTorDateien)} {
		if err := leeren(d); err != nil {
			return err
		}
	}
	if err := os.Remove(tordateien.OnionTorrc); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
