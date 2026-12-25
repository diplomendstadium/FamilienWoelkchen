package install

// GPS (SPEC.md 3.3.1, 10.8): zwei Dienstkonten, Units, Schlüssel, die Karte
// von Deutschland und die Caddy-Datei von gps.HAUPTDOMAIN. Konten, Units und
// Schlüssel richtet der Installer immer ein; Ortungsdienst und Verwaltung
// laufen nur, wenn die Komponente gewählt ist.
//
// Die Karte lädt nie der Installer, sondern der Jobausführer: Ein Download
// von über einem Gigabyte hält so weder Installation noch Update auf. Bis sie
// da ist, zeigt GPS Links zu OpenStreetMap.

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/gps"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/integritaet"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/konto"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/u1"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/zugang"
)

// Im Test ersetzbar.
var (
	GPSWahlPfad     = gps.WahlPfad
	GPSPruefungPfad = gps.PruefungPfad
	GPSCaddyHost    = gps.CaddyHost
	gpsKartePfad    = gps.KartePfad
	gpsKarteStand   = gps.KarteStandPfad
	gpsSollKarte    = gps.SollKarte
	gpsLaden        = u1.LadenGross
)

// Dienstunits von GPS.
const (
	gpsVerwaltungSocket  = "familienwoelkchen-verwaltung@" + gps.Dienst + ".socket"
	gpsVerwaltungService = "familienwoelkchen-verwaltung@" + gps.Dienst + ".service"
	gpsVerwaltungDropIn  = "/etc/systemd/system/familienwoelkchen-verwaltung@" + gps.Dienst + ".service.d/familienwoelkchen-gps.conf"
)

// GPSUnits sind alle Units der Komponente.
func GPSUnits() []string {
	return []string{gpsVerwaltungService, gpsVerwaltungSocket, gps.OrtungUnit, gps.OrtungSocketUnit}
}

// gpsKonten legt fw-gps (Verwaltung) und fw-ortung (Ortungsdienst) an. Die
// Verwaltung ist Mitglied der Gruppe des Ortungsdienstes (API-Socket) und
// spricht mit dem Broker; der Ortungsdienst tut das nicht.
func (in *installer) gpsKonten(ctx context.Context) error {
	defer eigeneKonten()()
	for _, k := range []struct{ name, zweck string }{
		{zugang.Konto(gps.Dienst), "Verwaltung von GPS (ab v2.6)"},
		{gps.OrtungKonto, "Ortungsdienst von GPS (ab v2.6)"},
	} {
		if _, err := user.Lookup(k.name); err != nil {
			if err := in.run(ctx, "useradd", "--system", "--no-create-home", "--home-dir", "/nonexistent",
				"--shell", "/usr/sbin/nologin", "--user-group", "--comment", "FamilienWoelkchen "+k.zweck, k.name); err != nil {
				return err
			}
		}
		if err := in.run(ctx, "usermod", "--lock", "--expiredate", "", k.name); err != nil {
			return err
		}
	}
	for _, g := range []string{"fw-broker", gps.APIGruppe} {
		if !inGruppe(zugang.Konto(gps.Dienst), g) {
			if err := in.run(ctx, "usermod", "--append", "--groups", g, zugang.Konto(gps.Dienst)); err != nil {
				return err
			}
		}
	}
	return nil
}

// gpsPflicht: Erstinstallation mit gewähltem GPS. Dann prüft die Vorprüfung
// gps.HAUPTDOMAIN, und der HTTPS-Schritt verlangt sein Zertifikat.
func gpsPflicht(st *State, opt Options) bool {
	if st != nil && st.Steps["https"] == "erledigt" {
		return false
	}
	if gps.WahlBekannt(GPSWahlPfad) {
		return gps.LiesWahl(GPSWahlPfad)
	}
	return !opt.NoGPS && (st == nil || st.Steps["zugaenge"] != "erledigt")
}

// gpsDateienAnlegen legt die importierte Caddy-Datei leer an.
func gpsDateienAnlegen() error {
	if _, err := os.Stat(GPSCaddyHost); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	// Caddy liest die Datei; der Jobausführer läuft mit UMask 0077.
	if err := ensureDir(filepath.Dir(GPSCaddyHost), 0o755, os.Getuid(), os.Getgid()); err != nil {
		return err
	}
	_, err := put(GPSCaddyHost, []byte(gps.CaddyHostLeer), 0o644)
	return err
}

// GPSVoraussetzung prüft Arbeitsspeicher und Platz für das Einschalten; leer
// heißt: passt. trotz: im Adminbereich bestätigte Unterschreitung des Plans.
func GPSVoraussetzung(wahl map[string]bool, trotz bool) string {
	k, _ := bedarf.Nach(gps.KomponentenID)
	if !dateiVorhanden(gpsKartePfad) {
		if g := kleinesVolumePlatz("GPS", k.Daten, trotz); g != "" {
			return g
		}
	}
	mem, err := torDateienMem()
	if err != nil {
		return "Der Arbeitsspeicher ist nicht lesbar."
	}
	w := map[string]bool{gps.KomponentenID: true}
	for id, v := range wahl {
		w[id] = v || id == gps.KomponentenID
	}
	if n, verf, ok := RAMPasst(w, mem); !ok {
		return fmt.Sprintf("Zu wenig Arbeitsspeicher: Mit GPS brauchen die gewählten Komponenten mit Reserve etwa %d MiB; der Server hat %d MiB.", n, verf)
	}
	return ""
}

func gpsDNS(ctx context.Context, st *State) []string {
	v6 := ""
	if st.Inputs.UseIPv6 {
		v6 = st.Inputs.IPv6
	}
	qctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return lernenDNS(qctx, gps.Host(st.Inputs.Domain), st.Inputs.IPv4, v6)
}

// gpsWahlNachUpdate entscheidet über die neue Komponente: an, wenn DNS,
// Arbeitsspeicher und Platz passen; sonst aus mit Grund.
func (in *installer) gpsWahlNachUpdate(ctx context.Context) (bool, string) {
	if len(gpsDNS(ctx, in.st)) > 0 {
		return false, "Der DNS-Eintrag für " + gps.Host(in.st.Inputs.Domain) + " fehlt oder zeigt nicht auf diesen Server."
	}
	w := in.aktuelleWahl()
	w[tordateien.KomponentenID] = torDateienGewaehltFuerWahl()
	if g := GPSVoraussetzung(w, false); g != "" {
		return false, g
	}
	return true, ""
}

// stepGPS richtet GPS ein (wiederholbar).
func (in *installer) stepGPS(ctx context.Context) error {
	in.disp.Activity("Konten von GPS")
	if err := in.gpsKonten(ctx); err != nil {
		return err
	}
	if !gps.WahlBekannt(GPSWahlPfad) {
		gewaehlt, grund := !in.opt.NoGPS, ""
		if in.st.Steps["zugaenge"] == "erledigt" {
			in.disp.Activity("Voraussetzungen der neuen Komponente GPS prüfen")
			gewaehlt, grund = in.gpsWahlNachUpdate(ctx)
		}
		if grund != "" {
			p := gps.LiesPruefung(GPSPruefungPfad)
			p.Grund, p.Geprueft = grund, tordateien.UnixZeit()
			if err := gps.SchreibePruefung(GPSPruefungPfad, p); err != nil {
				return err
			}
		}
		if err := gps.SchreibeWahl(GPSWahlPfad, gewaehlt); err != nil {
			return err
		}
	}
	gewaehlt := gps.LiesWahl(GPSWahlPfad)

	in.disp.Activity("Dienste von GPS einrichten")
	if err := gpsGrundlage(); err != nil {
		return err
	}
	ch, err := gpsUnitsSchreiben()
	if err != nil {
		return err
	}
	if ch {
		if err := in.run(ctx, "systemctl", "daemon-reload"); err != nil {
			return err
		}
	}
	if gewaehlt {
		if err := gpsStarten(ctx, ch, in.disp.Heartbeat); err != nil {
			return failStep(ExitStep, err.Error(), "Den Aufruf wiederholen. „sudo familienwoelkchen selbsttest“ zeigt den Zustand.")
		}
	} else if err := gpsStoppen(ctx); err != nil {
		return err
	}

	in.disp.Activity("DNS von " + gps.Host(in.st.Inputs.Domain) + " prüfen")
	p, err := GPSAnwenden(ctx, in.st, false)
	if err != nil {
		return err
	}
	if gewaehlt && !p.Aktiv && gpsPflicht(in.st, in.opt) {
		hilfe := append([]string{}, p.Befund...)
		hilfe = append(hilfe, "Den DNS-Eintrag setzen und den Aufruf wiederholen, oder ohne GPS installieren (--komponenten ohne gps).")
		return failStep(ExitStep, "DNS von "+gps.Host(in.st.Inputs.Domain)+" zeigt nicht auf diesen Server", hilfe...)
	}
	return nil
}

// gpsGrundlage legt Schlüssel und Datenverzeichnis der Verwaltung an.
func gpsGrundlage() error {
	if err := os.MkdirAll(zugang.GeheimDir, 0o700); err != nil {
		return err
	}
	for pfad, neu := range map[string]func() ([]byte, error){
		zugang.SealKeyPath(gps.Dienst): func() ([]byte, error) {
			k, err := konto.NewSealKey()
			if err != nil {
				return nil, err
			}
			return k.Encode(), nil
		},
		gps.SchluesselPfad: func() ([]byte, error) {
			k := make([]byte, 32)
			_, err := rand.Read(k)
			return k, err
		},
	} {
		if _, err := os.Lstat(pfad); errors.Is(err, os.ErrNotExist) {
			b, err := neu()
			if err != nil {
				return err
			}
			if _, err := sysx.WriteFileAtomic(pfad, b, 0o600, 0, 0); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
	}
	if err := zugang.PrepareDataDir(gps.Dienst); err != nil {
		return err
	}
	if err := ensureDir(gps.KarteDir, 0o755, 0, 0); err != nil {
		return err
	}
	return gpsDateienAnlegen()
}

func gpsUnitsSchreiben() (bool, error) {
	geaendert := false
	for _, f := range []struct{ pfad, vorlage string }{
		{"/etc/systemd/system/" + gps.OrtungSocketUnit, "ortung.socket"},
		{"/etc/systemd/system/" + gps.OrtungUnit, "ortung.service"},
		{gpsVerwaltungDropIn, "verwaltung-gps.conf"},
	} {
		ch, err := put(f.pfad, file(f.vorlage), 0o644)
		if err != nil {
			return false, err
		}
		geaendert = geaendert || ch
	}
	return geaendert, nil
}

// gpsStarten aktiviert Sockets und Dienste und wartet auf sie.
func gpsStarten(ctx context.Context, neu bool, beat sysx.Beat) error {
	lauf := func(args ...string) error {
		_, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: args, Timeout: 2 * time.Minute})
		return err
	}
	if err := lauf(append([]string{"enable"}, GPSUnits()...)...); err != nil {
		return err
	}
	for _, s := range []string{gps.OrtungSocketUnit, gpsVerwaltungSocket} {
		if err := lauf("start", s); err != nil {
			return err
		}
	}
	for _, svc := range []string{gps.OrtungUnit, gpsVerwaltungService} {
		if neu || !runsCurrent(ctx, svc) {
			sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"reset-failed", svc}, Timeout: 30 * time.Second})
			if err := lauf("restart", svc); err != nil {
				return fmt.Errorf("%s startet nicht: %w", svc, err)
			}
		}
	}
	return waitFor(ctx, 30*time.Second, func() bool {
		_, err := gps.NeuerClient(gps.APISocket).Stand(ctx)
		return err == nil && runsCurrent(ctx, gps.OrtungUnit) && runsCurrent(ctx, gpsVerwaltungService)
	}, func() {
		if beat != nil {
			beat()
		}
	})
}

func gpsStoppen(ctx context.Context) error {
	if _, err := sysx.Output(ctx, sysx.Cmd{Prog: "systemctl", Args: append([]string{"disable", "--now"}, GPSUnits()...), Timeout: 2 * time.Minute}); err != nil {
		return err
	}
	sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: append([]string{"reset-failed"}, GPSUnits()...), Timeout: 30 * time.Second})
	return nil
}

// GPSAnwenden prüft das DNS von gps.HAUPTDOMAIN (nur gewählt), legt das
// Ergebnis ab und schreibt die Caddy-Datei. Eine aktive Komponente bleibt
// aktiv, bis sie abgewählt wird.
func GPSAnwenden(ctx context.Context, st *State, neuLaden bool) (gps.Pruefung, error) {
	vorher := gps.LiesPruefung(GPSPruefungPfad)
	p := gps.Pruefung{Geprueft: tordateien.UnixZeit()}
	if gps.LiesWahl(GPSWahlPfad) {
		p.Befund = gpsDNS(ctx, st)
		p.Aktiv = len(p.Befund) == 0 || vorher.Aktiv
		p.Zertifikat = vorher.Zertifikat && p.Aktiv
	} else {
		p.Grund = vorher.Grund
	}
	host := gps.CaddyHostLeer
	if p.Aktiv {
		var err error
		if host, err = gps.CaddyText(st.Inputs.Domain); err != nil {
			return p, err
		}
	}
	geaendert, err := gpsCaddySchreiben(ctx, host, neuLaden)
	if err != nil {
		return p, err
	}
	if geaendert {
		p.Zertifikat = false
	}
	if err := gps.SchreibePruefung(GPSPruefungPfad, p); err != nil {
		return p, err
	}
	if p.Aktiv != vorher.Aktiv && st.Steps["verwaltung"] == "erledigt" {
		return p, lernenStartseite(st)
	}
	return p, nil
}

// GPSZertifikatPruefen wartet bis zu frist auf ein gültiges Zertifikat.
func GPSZertifikatPruefen(ctx context.Context, st *State, frist time.Duration) bool {
	p := gps.LiesPruefung(GPSPruefungPfad)
	if !p.Aktiv {
		return false
	}
	ende := time.Now().Add(frist)
	for {
		if lernenZertifikat(ctx, st.Inputs.IPv4, gps.Host(st.Inputs.Domain)) == nil {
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
	gps.SchreibePruefung(GPSPruefungPfad, p)
	return p.Zertifikat
}

func gpsCaddySchreiben(ctx context.Context, host string, neuLaden bool) (bool, error) {
	if err := gpsDateienAnlegen(); err != nil {
		return false, err
	}
	alt, err := os.ReadFile(GPSCaddyHost)
	if err != nil {
		return false, err
	}
	if bytes.Equal(alt, []byte(host)) {
		return false, nil
	}
	schreib := func(b []byte) error {
		_, err := sysx.WriteFileAtomic(GPSCaddyHost, b, 0o644, os.Getuid(), os.Getgid())
		return err
	}
	if err := schreib([]byte(host)); err != nil || !neuLaden {
		return err == nil, err
	}
	if err := caddyPruefenUndLaden(ctx); err != nil {
		schreib(alt)
		caddyPruefenUndLaden(context.Background())
		return false, fmt.Errorf("GPS: %w", err)
	}
	return true, nil
}

// zaehler meldet den Fortschritt eines Downloads.
type zaehler struct {
	n    int64
	beat func(int64)
}

func (z *zaehler) Write(b []byte) (int, error) {
	z.n += int64(len(b))
	z.beat(z.n)
	return len(b), nil
}

// GPSKarteLaden lädt die Karte dieser Version, falls sie noch fehlt. Größe
// und SHA-256 stehen im signierten Programm; passt eines nicht, wird die
// Datei verworfen. Reicht der Platz nicht für alte und neue Karte zugleich,
// weicht die alte zuerst.
func GPSKarteLaden(ctx context.Context, beat func(geladen int64)) error {
	k := gpsSollKarte()
	if gps.KarteAktuell(k, gpsKartePfad, gpsKarteStand) {
		return nil
	}
	if err := ensureDir(filepath.Dir(gpsKartePfad), 0o755, os.Getuid(), os.Getgid()); err != nil {
		return err
	}
	neu := gpsKartePfad + ".neu"
	if err := os.Remove(neu); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	passt := func() bool {
		frei, err := torDateienFrei()
		return err == nil && frei >= uint64(k.Bytes)+bedarf.HarteUntergrenze
	}
	if !passt() {
		if err := os.Remove(gpsKartePfad); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if !passt() {
			return errors.New("zu wenig freier Platz für die Karte")
		}
	}
	f, err := os.OpenFile(neu, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer os.Remove(neu)
	defer f.Close()
	h := sha256.New()
	z := &zaehler{beat: beat}
	if err := gpsLaden(ctx, k.Freigabe, k.Datei, k.Bytes, io.MultiWriter(f, h, z)); err != nil {
		return err
	}
	if z.n != k.Bytes || hex.EncodeToString(h.Sum(nil)) != k.SHA256 {
		return errors.New("Karte stimmt nicht mit dem Prüfwert der Freigabe überein")
	}
	if err := errors.Join(f.Chmod(0o644), f.Sync(), f.Close()); err != nil {
		return err
	}
	if err := os.Rename(neu, gpsKartePfad); err != nil {
		return err
	}
	b, _ := json.Marshal(k)
	_, err = sysx.WriteFileAtomic(gpsKarteStand, append(b, '\n'), 0o644, os.Getuid(), os.Getgid())
	return err
}

var gpsAutostartAngleichen = func() { (&integritaet.Pruefer{}).UnitsAngleichen(GPSUnits()...) }

// GPSAnwaehlen wählt GPS (Auftrag „gps-anwahl“). Der Zugang unter gps. bekommt
// sein erstes Passwort danach mit „sudo familienwoelkchen account-reset gps“.
func GPSAnwaehlen(ctx context.Context, st *State, wahl map[string]bool, trotz bool, schritt func(int)) (gps.Pruefung, error) {
	schritt(0)
	if g := GPSVoraussetzung(wahl, trotz); g != "" {
		return gps.Pruefung{}, errors.New(g)
	}
	if err := gps.SchreibeWahl(GPSWahlPfad, true); err != nil {
		return gps.Pruefung{}, err
	}
	if err := gpsGrundlage(); err != nil {
		return gps.Pruefung{}, err
	}
	schritt(1)
	if err := gpsStarten(ctx, false, nil); err != nil {
		return gps.Pruefung{}, err
	}
	gpsAutostartAngleichen()
	schritt(2)
	p, err := GPSAnwenden(ctx, st, true)
	if err != nil {
		return p, err
	}
	if p.Aktiv {
		p.Zertifikat = GPSZertifikatPruefen(ctx, st, 90*time.Second)
	}
	return p, nil
}

// GPSAbwaehlen wählt GPS ab (Auftrag „gps-abwahl“) und löscht Geräte,
// Standorte, Freigabelinks, Karte und Zugang.
func GPSAbwaehlen(ctx context.Context, st *State, schritt func(int)) error {
	schritt(0)
	if err := gps.SchreibeWahl(GPSWahlPfad, false); err != nil {
		return err
	}
	if _, err := GPSAnwenden(ctx, st, true); err != nil {
		return err
	}
	schritt(1)
	if err := gpsStoppen(ctx); err != nil {
		return err
	}
	schritt(2)
	for _, d := range []string{gps.OrtungDir, filepath.Dir(gpsKartePfad), zugang.DataDir(gps.Dienst)} {
		ents, err := os.ReadDir(d)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		for _, e := range ents {
			if err := os.RemoveAll(filepath.Join(d, e.Name())); err != nil {
				return err
			}
		}
	}
	gpsAutostartAngleichen()
	return nil
}
