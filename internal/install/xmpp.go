package install

// XMPP (SPEC.md 3.3.1, 10.7): Prosody aus der Paketquelle des Projekts mit
// eigener Unit, eigener Konfiguration und eigenem Datenvolume, der
// PIN-Dienst der öffentlichen Seite, die Caddy-Datei von xmpp. und
// gruppen.xmpp., der Zertifikatsabgleich und die festen Ports 5222, 5223 und
// (mit Föderation) 5269. Pakete, Konten und Units richtet der Installer immer
// ein; Volume und Dienste laufen nur, wenn die Komponente gewählt ist.
//
// Ein Update, das die Komponente zum ersten Mal mitbringt, schaltet sie ein,
// wenn DNS beider Namen, Arbeitsspeicher und Platz passen; sonst bleibt sie
// aus und der Grund steht im Adminbereich.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/integritaet"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/volume"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/xmpp"
)

// XMPPDaten ist das Datenvolume von Prosody.
var XMPPDaten = volume.Volume{Name: "XMPP", Image: xmpp.VolumeImage, Mount: xmpp.Mount, Label: "fw-xmpp"}

// Pakete von XMPP (immer installiert wie tor; die Unit des Pakets bleibt
// maskiert, solange FamilienWölkchen Prosody nicht selbst startet).
var xmppPakete = []string{"prosody", "lua5.4", "lua-dbi-sqlite3"}

// Im Test ersetzbar.
var (
	XMPPWahlPfad          = xmpp.WahlPfad
	XMPPPruefungPfad      = xmpp.PruefungPfad
	XMPPEinstellungenPfad = xmpp.EinstellungenPfad
	XMPPCaddyHost         = xmpp.CaddyHost
	// KomponentenNft füllt das Set komponenten_tcp der Firewall.
	KomponentenNft = "/etc/familienwoelkchen/nft-komponenten.nft"
)

// Units von XMPP.
const (
	xmppPinSocket      = "familienwoelkchen-xmpppin.socket"
	xmppZertService    = "familienwoelkchen-xmpp-zertifikat.service"
	xmppZertTimer      = "familienwoelkchen-xmpp-zertifikat.timer"
	xmppDienstKonfig   = xmpp.WahlDir + "/dienst.json"
	xmppPinDienstUnit  = xmpp.PinUnit
	xmppProsodyUnit    = xmpp.Unit
	xmppPaketUnitMaske = "/etc/systemd/system/" + xmpp.PaketUnit
)

// XMPPUnits sind alle Units der Komponente (Abwahl, Integritätsprüfung).
func XMPPUnits() []string {
	return []string{xmppProsodyUnit, xmppPinDienstUnit, xmppPinSocket, xmppZertTimer, xmpp.MountUnit}
}

// KomponentenPorts sind die festen TCP-Ports gewählter Komponenten.
func KomponentenPorts() []int {
	if !xmpp.LiesWahl(XMPPWahlPfad) {
		return nil
	}
	p := []int{xmpp.PortC2S, xmpp.PortC2STLS}
	if xmpp.LiesEinstellungen(XMPPEinstellungenPfad).Foederation {
		p = append(p, xmpp.PortS2S)
	}
	return p
}

// erlaubteKomponentenPorts: nur diese Ports darf die Datei je enthalten.
var erlaubteKomponentenPorts = []int{xmpp.PortC2S, xmpp.PortC2STLS, xmpp.PortS2S}

func komponentenNftText(ports []int) (string, error) {
	var l []string
	for _, p := range ports {
		if !slices.Contains(erlaubteKomponentenPorts, p) {
			return "", fmt.Errorf("Port %d ist kein fester Komponentenport", p)
		}
		l = append(l, strconv.Itoa(p))
	}
	t := "# FamilienWölkchen – Ports gewählter Komponenten (SPEC.md 3.3.1, 6). Vom\n" +
		"# Installer oder Jobausführer geschrieben; nur feste Ports aus der signierten Freigabe.\n" +
		"flush set inet familienwoelkchen komponenten_tcp\n"
	if len(l) > 0 {
		t += "add element inet familienwoelkchen komponenten_tcp { " + strings.Join(l, ", ") + " }\n"
	}
	return t, nil
}

// KomponentenPortsAnwenden schreibt die Datei der Komponentenports und
// übernimmt sie in die geladene Firewall (ohne die übrigen Regeln
// anzufassen). laden=false schreibt nur (vor dem ersten Laden).
func KomponentenPortsAnwenden(ctx context.Context, laden bool) error {
	t, err := komponentenNftText(KomponentenPorts())
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(KomponentenNft), 0o755); err != nil {
		return err
	}
	alt, _ := os.ReadFile(KomponentenNft)
	if !bytes.Equal(alt, []byte(t)) {
		if _, err := sysx.WriteFileAtomic(KomponentenNft, []byte(t), 0o644, 0, 0); err != nil {
			return err
		}
	}
	if !laden {
		return nil
	}
	r, err := sysx.Run(ctx, sysx.Cmd{Prog: "nft", Args: []string{"list", "set", "inet", "familienwoelkchen", "komponenten_tcp"}, Timeout: 10 * time.Second})
	if err != nil || r.ExitCode != 0 {
		// Firewall noch ohne das Set (vor dem Netzschritt): Die Datei gilt
		// mit dem nächsten Laden der Regeln.
		return nil
	}
	_, err = sysx.Output(ctx, sysx.Cmd{Prog: "nft", Args: []string{"-f", KomponentenNft}, Timeout: 30 * time.Second})
	return err
}

// xmppKonten legt fw-xmpppin an (Mitglied von fw-broker). Das Konto prosody
// bringt das Paket mit.
func (in *installer) xmppKonten(ctx context.Context) error {
	if _, err := user.Lookup(xmpp.PinKonto); err != nil {
		if err := in.run(ctx, "useradd", "--system", "--no-create-home", "--home-dir", "/nonexistent",
			"--shell", "/usr/sbin/nologin", "--user-group", "--comment", "FamilienWoelkchen Öffentliche Seite des XMPP-Servers (ab v2.0)", xmpp.PinKonto); err != nil {
			return err
		}
	}
	if !inGruppe(xmpp.PinKonto, "fw-broker") {
		if err := in.run(ctx, "usermod", "--append", "--groups", "fw-broker", xmpp.PinKonto); err != nil {
			return err
		}
	}
	if err := in.run(ctx, "usermod", "--lock", "--expiredate", "", xmpp.PinKonto); err != nil {
		return err
	}
	if _, err := user.Lookup(xmpp.ProsodyKonto); err != nil {
		return errors.New("Konto prosody fehlt (Paket prosody nicht installiert)")
	}
	return nil
}

// xmppPflicht: Erstinstallation mit gewähltem XMPP (Vorprüfung und
// HTTPS-Schritt verlangen dann DNS und Zertifikat beider Namen).
func xmppPflicht(st *State, opt Options) bool {
	if st != nil && st.Steps["https"] == "erledigt" {
		return false
	}
	if xmpp.WahlBekannt(XMPPWahlPfad) {
		return xmpp.LiesWahl(XMPPWahlPfad)
	}
	return !opt.NoXMPP && (st == nil || st.Steps["zugaenge"] != "erledigt")
}

func xmppDateienAnlegen() error {
	if _, err := os.Stat(XMPPCaddyHost); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(XMPPCaddyHost), 0o755); err != nil {
			return err
		}
		if err := os.Chmod(filepath.Dir(XMPPCaddyHost), 0o755); err != nil {
			return err
		}
		if _, err := put(XMPPCaddyHost, []byte(xmpp.CaddyHostLeer), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func xmppVolumeVorhanden() bool {
	fi, err := os.Stat(xmpp.VolumeImage)
	return err == nil && fi.Mode().IsRegular()
}

// XMPPVoraussetzung prüft Arbeitsspeicher und Platz für das Einschalten;
// leer heißt: passt. trotz: im Adminbereich bestätigte Unterschreitung des
// Plattenplans.
func XMPPVoraussetzung(wahl map[string]bool, trotz bool) string {
	if !xmppVolumeVorhanden() {
		if g := kleinesVolumePlatz("XMPP", xmpp.VolumeStandard, trotz); g != "" {
			return g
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
	w[xmpp.KomponentenID] = true
	if bedarf, verf, ok := RAMPasst(w, mem); !ok {
		return fmt.Sprintf("Zu wenig Arbeitsspeicher: Mit XMPP brauchen die gewählten Komponenten mit Reserve etwa %d MiB; der Server hat %d MiB.", bedarf, verf)
	}
	return ""
}

// xmppDNS prüft beide Namen.
func xmppDNS(ctx context.Context, st *State) []string {
	v6 := ""
	if st.Inputs.UseIPv6 {
		v6 = st.Inputs.IPv6
	}
	qctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	var befund []string
	for _, h := range xmpp.Namen(st.Inputs.Domain) {
		befund = append(befund, lernenDNS(qctx, h, st.Inputs.IPv4, v6)...)
	}
	return befund
}

func (in *installer) xmppWahlNachUpdate(ctx context.Context) (bool, string) {
	if len(xmppDNS(ctx, in.st)) > 0 {
		return false, "Die DNS-Einträge für " + strings.Join(xmpp.Namen(in.st.Inputs.Domain), " und ") + " fehlen oder zeigen nicht auf diesen Server."
	}
	w := in.aktuelleWahl()
	w["torfreigaben"] = torDateienGewaehltFuerWahl()
	delete(w, xmpp.KomponentenID)
	if g := XMPPVoraussetzung(w, false); g != "" {
		return false, g
	}
	return true, ""
}

// stepXMPP richtet XMPP ein (wiederholbar).
func (in *installer) stepXMPP(ctx context.Context) error {
	in.disp.Activity("Konten von XMPP")
	if err := in.xmppKonten(ctx); err != nil {
		return err
	}
	if !xmpp.WahlBekannt(XMPPWahlPfad) {
		gewaehlt, grund := !in.opt.NoXMPP, ""
		if in.st.Steps["zugaenge"] == "erledigt" {
			in.disp.Activity("Voraussetzungen der neuen Komponente XMPP prüfen")
			gewaehlt, grund = in.xmppWahlNachUpdate(ctx)
		}
		if grund != "" {
			p := xmpp.LiesPruefung(XMPPPruefungPfad)
			p.Grund, p.Geprueft = grund, xmpp.UnixZeit()
			if err := xmpp.SchreibePruefung(XMPPPruefungPfad, p); err != nil {
				return err
			}
		}
		if err := xmpp.SchreibeWahl(XMPPWahlPfad, gewaehlt); err != nil {
			return err
		}
	}
	gewaehlt := xmpp.LiesWahl(XMPPWahlPfad)

	in.disp.Activity("Dienste von XMPP einrichten")
	if err := xmppGrundlage(in.st.Inputs.Domain); err != nil {
		return err
	}
	ch, err := xmppUnitsSchreiben(ctx)
	if err != nil {
		return err
	}
	if ch {
		if err := in.run(ctx, "systemctl", "daemon-reload"); err != nil {
			return err
		}
	}
	if gewaehlt {
		in.volumeVerkleinern(ctx, "xmpp", []string{xmppProsodyUnit}, xmpp.MountUnit)
		if err := XMPPStarten(ctx, in.st.Inputs.Domain, ch, in.disp.Heartbeat, false); err != nil {
			return failStep(ExitStep, err.Error(), "Freien Platz prüfen und den Aufruf wiederholen. „sudo familienwoelkchen selbsttest“ zeigt den Zustand.")
		}
	} else if err := xmppStoppen(ctx); err != nil {
		return err
	}
	if err := KomponentenPortsAnwenden(ctx, true); err != nil {
		return err
	}

	in.disp.Activity("DNS von " + xmpp.Host(in.st.Inputs.Domain) + " prüfen")
	p, err := XMPPAnwenden(ctx, in.st, false)
	if err != nil {
		return err
	}
	if gewaehlt && !p.Aktiv && xmppPflicht(in.st, in.opt) {
		hilfe := append([]string{}, p.Befund...)
		hilfe = append(hilfe, "Die DNS-Einträge setzen und den Aufruf wiederholen, oder ohne XMPP installieren (--komponenten ohne xmpp).")
		return failStep(ExitStep, "DNS von "+xmpp.Host(in.st.Inputs.Domain)+" zeigt nicht auf diesen Server", hilfe...)
	}
	return nil
}

func prosodyGID() (int, error) {
	g, err := user.LookupGroup(xmpp.ProsodyKonto)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(g.Gid)
}

// xmppGrundlage legt Verzeichnisse, eigene Module, Dienstkonfiguration und die
// leere Caddy-Datei an (immer).
func xmppGrundlage(domain string) error {
	gid, err := prosodyGID()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(xmpp.WahlDir, 0o755); err != nil {
		return err
	}
	// root:prosody 2750: Nur root schreibt, Prosody liest.
	for _, d := range []string{xmpp.ProsodyDir, xmpp.ModulDir, xmpp.TLSDir} {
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
	for n, b := range xmpp.Module() {
		if _, err := sysx.WriteFileAtomic(filepath.Join(xmpp.ModulDir, n), b, 0o640, 0, gid); err != nil {
			return err
		}
	}
	if !xmpp.GueltigeDomain(domain) {
		return errors.New("Hauptdomain ungültig")
	}
	if _, err := sysx.WriteFileAtomic(xmppDienstKonfig, []byte(`{"domain": "`+domain+`"}`+"\n"), 0o644, 0, 0); err != nil {
		return err
	}
	if err := os.MkdirAll(xmpp.RegisterDir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(xmpp.RegisterDir, 0o700); err != nil {
		return err
	}
	return xmppDateienAnlegen()
}

// XMPPKonfigSchreiben schreibt prosody.cfg.lua aus Wahl, Einstellungen und
// Volumegröße. Es meldet, ob sich etwas geändert hat.
func XMPPKonfigSchreiben(domain string) (bool, error) {
	gid, err := prosodyGID()
	if err != nil {
		return false, err
	}
	groesse := uint64(xmpp.VolumeStandard)
	if b, err := volume.LeseBelegung(xmpp.VolumeImage); err == nil && b.Groesse > 0 {
		groesse = b.Groesse
	}
	k, err := xmpp.Konfig(xmpp.KonfigDaten{Domain: domain, Foederation: xmpp.LiesEinstellungen(XMPPEinstellungenPfad).Foederation,
		UploadGesamt: xmpp.UploadGesamt(groesse)})
	if err != nil {
		return false, err
	}
	alt, _ := os.ReadFile(xmpp.KonfigPfad)
	if string(alt) == k {
		return false, nil
	}
	_, err = sysx.WriteFileAtomic(xmpp.KonfigPfad, []byte(k), 0o640, 0, gid)
	return true, err
}

func xmppUnitsSchreiben(ctx context.Context) (bool, error) {
	geaendert := false
	for _, f := range []struct {
		pfad string
		text []byte
	}{
		{"/etc/systemd/system/" + xmppProsodyUnit, file("xmpp.service")},
		{"/etc/systemd/system/" + xmppPinSocket, file("xmpppin.socket")},
		{"/etc/systemd/system/" + xmppPinDienstUnit, file("xmpppin.service")},
		{"/etc/systemd/system/" + xmppZertService, file("xmpp-zertifikat.service")},
		{"/etc/systemd/system/" + xmppZertTimer, file("xmpp-zertifikat.timer")},
		{"/etc/systemd/system/" + xmpp.MountUnit, []byte(XMPPDaten.MountUnitText())},
	} {
		ch, err := put(f.pfad, f.text, 0o644)
		if err != nil {
			return false, err
		}
		geaendert = geaendert || ch
	}
	// Die Unit des Pakets startet nie (eigene Unit, eigene Konfiguration).
	if ziel, err := os.Readlink(xmppPaketUnitMaske); err != nil || ziel != "/dev/null" {
		sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"disable", "--now", xmpp.PaketUnit}, Timeout: time.Minute})
		if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"mask", xmpp.PaketUnit}, Timeout: time.Minute}); err != nil {
			return false, err
		}
		geaendert = true
	}
	return geaendert, nil
}

// XMPPStarten legt Volume und Datenverzeichnis an, schreibt Konfiguration
// und Zertifikate und startet Prosody, PIN-Dienst und Zertifikatsabgleich.
func XMPPStarten(ctx context.Context, domain string, neu bool, beat sysx.Beat, trotz bool) error {
	if !xmppVolumeVorhanden() {
		if g := kleinesVolumePlatz("XMPP", xmpp.VolumeStandard, trotz); g != "" {
			return errors.New(g)
		}
	}
	if err := os.MkdirAll(xmpp.VolumeDir, 0o700); err != nil {
		return err
	}
	if _, err := XMPPDaten.Anlegen(ctx, xmpp.VolumeStandard, beat); err != nil {
		return fmt.Errorf("Volume von XMPP nicht anlegbar: %w", err)
	}
	lauf := func(args ...string) error {
		_, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: args, Timeout: 2 * time.Minute})
		return err
	}
	if err := lauf("enable", "--now", xmpp.MountUnit); err != nil {
		return err
	}
	if !XMPPDaten.Eingehaengt() {
		return errors.New("Volume von XMPP nicht eingehängt")
	}
	if _, _, err := XMPPDaten.Nachbelegen(ctx); err != nil {
		return err
	}
	u, err := user.Lookup(xmpp.ProsodyKonto)
	if err != nil {
		return err
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	if err := os.MkdirAll(xmpp.DatenDir, 0o750); err != nil {
		return err
	}
	if err := os.Chown(xmpp.DatenDir, uid, gid); err != nil {
		return err
	}
	if err := os.Chmod(xmpp.DatenDir, 0o750); err != nil {
		return err
	}
	konfigNeu, err := XMPPKonfigSchreiben(domain)
	if err != nil {
		return err
	}
	// Zertifikate, sobald Caddy sie hat (sonst später der Abgleich).
	XMPPZertifikat(ctx, domain, false)
	if err := lauf("enable", xmppProsodyUnit, xmppPinSocket, xmppPinDienstUnit, xmppZertTimer); err != nil {
		return err
	}
	for _, s := range []string{xmppPinSocket, xmppZertTimer} {
		if err := lauf("start", s); err != nil {
			return err
		}
	}
	for _, svc := range []string{xmppProsodyUnit, xmppPinDienstUnit} {
		laeuft := runsCurrent(ctx, svc)
		if svc == xmppProsodyUnit {
			laeuft = prosodyLaeuft(ctx)
		}
		if neu || konfigNeu || !laeuft {
			sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reset-failed", svc}, Timeout: 30 * time.Second})
			if err := lauf("restart", svc); err != nil {
				return fmt.Errorf("%s startet nicht: %w", svc, err)
			}
		}
	}
	return waitFor(ctx, 45*time.Second, func() bool {
		_, e1 := os.Stat(xmpp.AdminSocket)
		_, e2 := os.Stat(xmpp.PinSocket)
		return e1 == nil && e2 == nil && prosodyLaeuft(ctx)
	}, func() {
		if beat != nil {
			beat()
		}
	})
}

// prosodyLaeuft meldet, ob Prosody läuft. runsCurrent passt nicht: Es
// vergleicht mit dem Programm von FamilienWölkchen, Prosody läuft unter Lua.
var prosodyLaeuft = func(ctx context.Context) bool { return runsCurrentUnit(ctx, xmppProsodyUnit) }

func xmppStoppen(ctx context.Context) error {
	units := []string{xmppPinDienstUnit, xmppPinSocket, xmppProsodyUnit, xmppZertTimer}
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: append([]string{"disable", "--now"}, units...), Timeout: 2 * time.Minute}); err != nil {
		return err
	}
	sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: append([]string{"reset-failed"}, units...), Timeout: 30 * time.Second})
	return nil
}

// XMPPAnwenden prüft das DNS beider Namen (nur gewählt), legt das Ergebnis
// ab und schreibt die Caddy-Datei. Eine aktive Komponente bleibt aktiv, bis
// sie abgewählt wird.
func XMPPAnwenden(ctx context.Context, st *State, neuLaden bool) (xmpp.Pruefung, error) {
	vorher := xmpp.LiesPruefung(XMPPPruefungPfad)
	p := xmpp.Pruefung{Geprueft: xmpp.UnixZeit()}
	if xmpp.LiesWahl(XMPPWahlPfad) {
		p.Befund = xmppDNS(ctx, st)
		p.Aktiv = len(p.Befund) == 0 || vorher.Aktiv
		p.Zertifikat = vorher.Zertifikat && p.Aktiv
	} else {
		p.Grund = vorher.Grund
	}
	host := xmpp.CaddyHostLeer
	if p.Aktiv {
		var err error
		if host, err = xmpp.CaddyText(st.Inputs.Domain); err != nil {
			return p, err
		}
	}
	geaendert, err := xmppCaddySchreiben(ctx, host, neuLaden)
	if err != nil {
		return p, err
	}
	if geaendert {
		p.Zertifikat = false
	}
	if err := xmpp.SchreibePruefung(XMPPPruefungPfad, p); err != nil {
		return p, err
	}
	// Die Startseite verweist nur auf aktives XMPP.
	if p.Aktiv != vorher.Aktiv && st.Steps["verwaltung"] == "erledigt" {
		return p, lernenStartseite(st)
	}
	return p, nil
}

func xmppCaddySchreiben(ctx context.Context, host string, neuLaden bool) (bool, error) {
	if err := xmppDateienAnlegen(); err != nil {
		return false, err
	}
	alt, err := os.ReadFile(XMPPCaddyHost)
	if err != nil {
		return false, err
	}
	if bytes.Equal(alt, []byte(host)) {
		return false, nil
	}
	if _, err := sysx.WriteFileAtomic(XMPPCaddyHost, []byte(host), 0o644, os.Getuid(), os.Getgid()); err != nil {
		return false, err
	}
	if !neuLaden {
		return true, nil
	}
	if err := caddyPruefenUndLaden(ctx); err != nil {
		sysx.WriteFileAtomic(XMPPCaddyHost, alt, 0o644, os.Getuid(), os.Getgid())
		caddyPruefenUndLaden(context.Background())
		return false, fmt.Errorf("XMPP: %w", err)
	}
	return true, nil
}

// XMPPZertifikatPruefen wartet bis zu frist auf gültige Zertifikate beider
// Namen und übernimmt sie für Prosody.
func XMPPZertifikatPruefen(ctx context.Context, st *State, frist time.Duration) bool {
	p := xmpp.LiesPruefung(XMPPPruefungPfad)
	if !p.Aktiv {
		return false
	}
	ende := time.Now().Add(frist)
	for {
		ok := true
		for _, h := range xmpp.Namen(st.Inputs.Domain) {
			ok = ok && lernenZertifikat(ctx, st.Inputs.IPv4, h) == nil
		}
		if ok {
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
	xmpp.SchreibePruefung(XMPPPruefungPfad, p)
	if p.Zertifikat {
		XMPPZertifikat(ctx, st.Inputs.Domain, true)
	}
	return p.Zertifikat
}

// XMPPZertifikat übernimmt Caddys Zertifikate für xmpp. und gruppen.xmpp.
// nach TLSDir (root:prosody 0640) und lädt Prosody neu, wenn sich etwas
// geändert hat (laden). Es meldet, ob sich etwas geändert hat.
func XMPPZertifikat(ctx context.Context, domain string, laden bool) (bool, error) {
	gid, err := prosodyGID()
	if err != nil {
		return false, err
	}
	neu := false
	var fehler alleFehler
	for _, h := range xmpp.Namen(domain) {
		z, err := mail.ZertifikatSuchen(mail.CaddyZertDir, h, time.Now())
		if err != nil {
			fehler = append(fehler, err)
			continue
		}
		for _, f := range []struct {
			pfad string
			b    []byte
		}{{filepath.Join(xmpp.TLSDir, h+".key"), z.Schluessel}, {filepath.Join(xmpp.TLSDir, h+".crt"), z.Kette}} {
			alt, _ := os.ReadFile(f.pfad)
			if bytes.Equal(alt, f.b) {
				continue
			}
			if _, err := sysx.WriteFileAtomic(f.pfad, f.b, 0o640, 0, gid); err != nil {
				return neu, err
			}
			neu = true
		}
	}
	if neu && laden && prosodyLaeuft(ctx) {
		if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reload", xmppProsodyUnit}, Timeout: time.Minute}); err != nil {
			return neu, fmt.Errorf("Prosody nicht neu geladen: %w", err)
		}
	}
	if len(fehler) > 0 {
		return neu, fehler
	}
	return neu, nil
}

// alleFehler fasst die Fehler je Name zusammen. errors.Is trifft nur zu, wenn
// jeder einzelne Fehler zutrifft: „noch kein Zertifikat“ gilt also nur, wenn
// kein Name einen anderen Fehler hat.
type alleFehler []error

func (a alleFehler) Error() string {
	t := make([]string, len(a))
	for i, e := range a {
		t[i] = e.Error()
	}
	return strings.Join(t, "; ")
}

func (a alleFehler) Is(ziel error) bool {
	for _, e := range a {
		if !errors.Is(e, ziel) {
			return false
		}
	}
	return len(a) > 0
}

// XMPPNeuLaden lädt Prosody neu, wenn es läuft (Konfiguration geändert).
func XMPPNeuLaden(ctx context.Context) error {
	if !prosodyLaeuft(ctx) {
		return nil
	}
	_, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reload", xmppProsodyUnit}, Timeout: time.Minute})
	return err
}

var xmppAutostartAngleichen = func() {
	(&integritaet.Pruefer{}).UnitsAngleichen(XMPPUnits()...)
}

// xmppPortsAngleichen übernimmt den gewollten Stand der festen Ports in die
// Ausgangslage der Integritätsprüfung (SPEC.md 16.5).
var xmppPortsAngleichen = func() {
	(&integritaet.Pruefer{}).PortsAngleichen(erlaubteKomponentenPorts, KomponentenPorts())
}

// XMPPAnwaehlen wählt XMPP (Auftrag „xmpp-anwahl“).
func XMPPAnwaehlen(ctx context.Context, st *State, wahl map[string]bool, trotz bool, schritt func(int)) (xmpp.Pruefung, error) {
	schritt(0)
	if g := XMPPVoraussetzung(wahl, trotz); g != "" {
		return xmpp.Pruefung{}, errors.New(g)
	}
	if err := xmpp.SchreibeWahl(XMPPWahlPfad, true); err != nil {
		return xmpp.Pruefung{}, err
	}
	if err := xmppGrundlage(st.Inputs.Domain); err != nil {
		return xmpp.Pruefung{}, err
	}
	schritt(1)
	if err := XMPPStarten(ctx, st.Inputs.Domain, false, nil, trotz); err != nil {
		return xmpp.Pruefung{}, err
	}
	xmppAutostartAngleichen()
	schritt(2)
	if err := KomponentenPortsAnwenden(ctx, true); err != nil {
		return xmpp.Pruefung{}, err
	}
	xmppPortsAngleichen()
	p, err := XMPPAnwenden(ctx, st, true)
	if err != nil {
		return p, err
	}
	if p.Aktiv {
		p.Zertifikat = XMPPZertifikatPruefen(ctx, st, 90*time.Second)
	}
	return p, nil
}

// XMPPEinstellungenAnwenden setzt den Föderationsschalter um: Konfiguration,
// Firewall (Port 5269) und Neuladen von Prosody.
func XMPPEinstellungenAnwenden(ctx context.Context, st *State, foederation bool, schritt func(int)) error {
	schritt(0)
	e := xmpp.LiesEinstellungen(XMPPEinstellungenPfad)
	e.Foederation = foederation
	if err := xmpp.SchreibeEinstellungen(XMPPEinstellungenPfad, e); err != nil {
		return err
	}
	neu, err := XMPPKonfigSchreiben(st.Inputs.Domain)
	if err != nil {
		return err
	}
	schritt(1)
	if err := KomponentenPortsAnwenden(ctx, true); err != nil {
		return err
	}
	xmppPortsAngleichen()
	// Module wie s2s lädt Prosody nur beim Start zuverlässig um.
	if neu && prosodyLaeuft(ctx) {
		if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"restart", xmppProsodyUnit}, Timeout: 2 * time.Minute}); err != nil {
			return err
		}
	}
	return nil
}

// XMPPAbwaehlen wählt XMPP ab (Auftrag „xmpp-abwahl“): Seite und Prosody
// enden, die Ports schließen, dann werden Konten, Nachrichten, Uploads,
// Register und Volume gelöscht.
func XMPPAbwaehlen(ctx context.Context, st *State, schritt func(int)) error {
	schritt(0)
	if err := xmpp.SchreibeWahl(XMPPWahlPfad, false); err != nil {
		return err
	}
	if _, err := XMPPAnwenden(ctx, st, true); err != nil {
		return err
	}
	schritt(1)
	if err := xmppStoppen(ctx); err != nil {
		return err
	}
	if err := KomponentenPortsAnwenden(ctx, true); err != nil {
		return err
	}
	schritt(2)
	if err := xmppDatenLoeschen(ctx); err != nil {
		return err
	}
	xmppAutostartAngleichen()
	xmppPortsAngleichen()
	return nil
}

func xmppDatenLoeschen(ctx context.Context) error {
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
	if XMPPDaten.Eingehaengt() {
		if err := leeren(xmpp.DatenDir); err != nil {
			return err
		}
	}
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"disable", "--now", xmpp.MountUnit}, Timeout: 2 * time.Minute}); err != nil {
		return err
	}
	sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reset-failed", xmpp.MountUnit}, Timeout: 30 * time.Second})
	if XMPPDaten.Eingehaengt() {
		return errors.New("Volume von XMPP ist noch eingehängt")
	}
	for _, d := range []string{xmpp.VolumeDir, xmpp.RegisterDir, xmpp.TLSDir} {
		if err := leeren(d); err != nil {
			return err
		}
	}
	if err := os.Remove(xmpp.KonfigPfad); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
