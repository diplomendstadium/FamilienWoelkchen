package install

// Speicherbereiche der Erstinstallation (SPEC.md 19.1, 20.1, Befund F-01 des
// Reviews vom 19.12.2026): Der Plattenplan folgt aus der Wahl
// (internal/bedarf). Der Installer prüft den Platz für alle noch fehlenden
// Volumes auf einmal und legt erst danach die kleinen Volumes und zuletzt
// das Nextcloud-Volume an. Nach diesem Schritt kann für die gewählten
// Komponenten kein Platzmangel mehr auftreten.

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/etherpad"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/gps"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/volume"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/xmpp"
)

// Speicherbereich ist das Volume einer kleinen Komponente.
type Speicherbereich struct {
	ID      string // Komponente (internal/bedarf)
	Volume  volume.Volume
	Groesse uint64      // Größe bei der Anlage
	Dir     string      // Verzeichnis der Volumedatei
	Modus   os.FileMode // Rechte dieses Verzeichnisses
}

// Speicherbereiche sind die Volumes der kleinen Komponenten (Tests
// ersetzbar).
var Speicherbereiche = speicherbereicheStandard

func speicherbereicheStandard() []Speicherbereich {
	return []Speicherbereich{
		{ID: "etherpad", Volume: etherpad.Daten, Groesse: etherpad.VolumeGroesse, Dir: etherpad.StateDir, Modus: 0o755},
		{ID: "torfreigaben", Volume: TorDateienDaten, Groesse: tordateien.VolumeStandard, Dir: tordateien.VolumeDir, Modus: 0o700},
		{ID: "xmpp", Volume: XMPPDaten, Groesse: xmpp.VolumeStandard, Dir: xmpp.VolumeDir, Modus: 0o700},
	}
}

func dateiVorhanden(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}

// VolumesVorhanden meldet je Komponente, ob ihr Volume besteht.
func VolumesVorhanden() map[string]bool {
	v := map[string]bool{}
	for _, s := range Speicherbereiche() {
		v[s.ID] = dateiVorhanden(s.Volume.Image)
	}
	v[gps.KomponentenID] = dateiVorhanden(gpsKartePfad)
	return v
}

// volumeWahl ist die Wahl der Komponenten mit Volume, wie die Schritte sie
// einrichten werden: Etherpad nach den Eingaben, Tor-Freigaben und XMPP nach
// ihrer gespeicherten Wahl (sonst nach der Erstinstallation).
func (in *installer) volumeWahl() map[string]bool {
	tor := torDateienPflicht(in.st, in.opt)
	if tordateien.WahlBekannt(TorDateienWahlPfad) {
		tor = tordateien.LiesWahl(TorDateienWahlPfad)
	}
	x := xmppPflicht(in.st, in.opt)
	if xmpp.WahlBekannt(XMPPWahlPfad) {
		x = xmpp.LiesWahl(XMPPWahlPfad)
	}
	// Die Karte von GPS lädt der Jobausführer erst nach der Einrichtung. Sie
	// zählt nur bei der Erstinstallation mit: Eine noch fehlende Karte hält
	// kein Update auf.
	return map[string]bool{"etherpad": !in.opt.NoEtherpad, "torfreigaben": tor, "xmpp": x, "gps": gpsPflicht(in.st, in.opt)}
}

// speicherPruefung prüft den Platz für alle fehlenden Volumes: kleine Volumes
// der Wahl und das Nextcloud-Volume mit nc Bytes (0: besteht schon). Danach
// müssen Rest und Spielraum des Plans frei bleiben; nach einer im
// Adminbereich bestätigten Unterschreitung (trotz) nur die harte Untergrenze.
func speicherPruefung(frei uint64, wahl, vorhanden map[string]bool, nc uint64, trotz bool) error {
	noetig := bedarf.VolumesKlein(wahl, vorhanden) + nc
	if noetig == 0 {
		return nil
	}
	if trotz && nc == 0 {
		if frei < noetig+bedarf.HarteUntergrenze {
			return fmt.Errorf("%w: frei %s, nötig auch nach bestätigter Unterschreitung des Plans %s (Speicherbereiche %s und die Sicherheitsreserve mit Spielraum %s)",
				nextcloud.ErrZuWenigPlatz, bedarf.GBText(frei), bedarf.GBText(noetig+bedarf.HarteUntergrenze), bedarf.GBText(noetig), bedarf.GBText(bedarf.HarteUntergrenze))
		}
		return nil
	}
	if frei < noetig+bedarf.BleibtFrei() {
		return fmt.Errorf("%w: frei %s, nötig %s (Speicherbereiche %s, übrige Bereiche des Plattenplans %s)",
			nextcloud.ErrZuWenigPlatz, bedarf.GBText(frei), bedarf.GBText(noetig+bedarf.BleibtFrei()), bedarf.GBText(noetig), bedarf.GBText(bedarf.BleibtFrei()))
	}
	return nil
}

// speicherbereiche legt die fehlenden Volumes nach einer gemeinsamen
// Platzprüfung an: zuerst die kleinen, dann das Nextcloud-Volume (das
// Einhängen übernehmen die Schritte der Komponenten).
func (in *installer) speicherbereiche(ctx context.Context) error {
	wahl, vorhanden := in.volumeWahl(), VolumesVorhanden()
	var nc uint64
	if in.st.Inputs.Nextcloud() && !dateiVorhanden(nextcloud.VolumeImage) {
		nc = in.st.Inputs.NextcloudBytes
		if nc == 0 {
			// Zustand aus einer Version ohne Auswahl: Empfehlung nach der
			// aktuellen Belegung.
			p, err := nextcloud.Waehlbar(freiBytes(nextcloud.StateDir), bedarf.NebenNextcloud(wahl, vorhanden, true), nextcloud.MindestGroesse)
			if err != nil {
				return failStep(ExitPreflight, err.Error(), "Die Festplatte des Servers beim Anbieter vergrößern und den Aufruf wiederholen.")
			}
			nc = p.Empfohlen
		}
	}
	trotz := in.opt.PlanUnterschreiten && in.opt.OhneNetzaenderung && in.st.Steps["zugaenge"] == "erledigt"
	if err := speicherPruefung(freiBytes("/var/lib"), wahl, vorhanden, nc, trotz); err != nil {
		return failStep(ExitPreflight, err.Error(),
			"Die bisherigen Schritte haben mehr Platz belegt als geplant. Den Aufruf mit kleinerer Nextcloud-Größe wiederholen: --nextcloud-gb N",
			"Oder die Festplatte des Servers beim Anbieter vergrößern und den Aufruf wiederholen.")
	}
	for _, s := range Speicherbereiche() {
		if !wahl[s.ID] || vorhanden[s.ID] {
			continue
		}
		in.disp.Activity("Speicherbereich anlegen: " + s.Volume.Name)
		if err := os.MkdirAll(s.Dir, s.Modus); err != nil {
			return err
		}
		if err := os.Chmod(s.Dir, s.Modus); err != nil {
			return err
		}
		if _, err := s.Volume.Anlegen(ctx, s.Groesse, in.disp.Heartbeat); err != nil {
			return failStep(ExitStep, s.Volume.Name+"-Volume nicht anlegbar: "+err.Error(), "Freien Platz prüfen und den Aufruf wiederholen.")
		}
	}
	if nc == 0 {
		return nil
	}
	in.disp.Activity("Nextcloud-Datenvolume anlegen")
	g, err := nextcloud.Groesse(freiBytes(nextcloud.StateDir), bedarf.BleibtFrei(), nc)
	if err != nil {
		return failStep(ExitPreflight, err.Error(),
			"Den Aufruf mit kleinerer Größe wiederholen: --nextcloud-gb N",
			"Oder die Festplatte des Servers beim Anbieter vergrößern und den Aufruf wiederholen.")
	}
	if _, err := nextcloud.VolumeAnlegen(ctx, g, in.disp.Heartbeat); err != nil {
		return err
	}
	if !dateiVorhanden(nextcloud.VolumeImage) {
		return errors.New("Nextcloud-Volume nach dem Anlegen nicht vorhanden")
	}
	return nil
}

// kleinesVolumePlatz prüft den Platz für ein neues kleines Volume beim
// Einschalten im Betrieb (Wahl im Adminbereich, Update); leer heißt: passt.
// trotz: Der Betreiber hat die Unterschreitung des Plans bestätigt; dann
// gilt nur die harte Untergrenze.
func kleinesVolumePlatz(name string, groesse uint64, trotz bool) string {
	frei, err := torDateienFrei()
	if err != nil {
		return "Der freie Platz ist nicht lesbar."
	}
	l := bedarf.LageFuerVolume(frei, groesse)
	switch {
	case l.PlanOK(), trotz && l.HartOK():
		return ""
	case trotz:
		return fmt.Sprintf("Zu wenig freier Platz: Auch bei bestätigter Unterschreitung des Plattenplans brauchen %s %s (Speicherbereich und Sicherheitsreserve); frei sind %s.",
			name, bedarf.GBText(l.Hart), bedarf.GBText(frei))
	}
	return fmt.Sprintf("Zu wenig freier Platz: %s brauchen %s für ihren Speicherbereich und die übrigen Bereiche des Plattenplans; frei sind %s.",
		name, bedarf.GBText(l.Plan), bedarf.GBText(frei))
}

// Verkleinern beim Update (Entscheidung v2.1): Volumes in der Größe bis v2.0
// schrumpfen auf die neue Standardgröße, wenn höchstens 300 MB belegt sind.
// Vergrößerte Volumes bleiben, wie sie sind.
var alteStandardgroesse = map[string]uint64{"etherpad": 1 << 30, "torfreigaben": 1_000_000_000, "xmpp": 1_000_000_000}

// speicherSystemctl ruft systemctl auf (Tests ersetzbar).
var speicherSystemctl = func(ctx context.Context, in *installer, args ...string) error {
	return in.run(ctx, "systemctl", args...)
}

// VerkleinernMaxBelegt ist die größte Belegung, bei der verkleinert wird.
const VerkleinernMaxBelegt = 300 * 1_000_000

// volumeVerkleinern schrumpft beim Update das Volume der Komponente id.
// dienste werden vorher gestoppt (auch Socket-Units, damit nichts das Volume
// zwischendurch wieder einhängt); die Schritte starten sie danach wie
// gewohnt. Ein Fehler oder ein zu volles Volume lässt alles unverändert und
// wird nur angezeigt: Das Update läuft weiter.
func (in *installer) volumeVerkleinern(ctx context.Context, id string, dienste []string, mountUnit string) {
	if !in.opt.Update {
		return
	}
	var s Speicherbereich
	for _, x := range Speicherbereiche() {
		if x.ID == id {
			s = x
		}
	}
	b, err := s.Volume.Belegung()
	if err != nil || b.Groesse != alteStandardgroesse[id] || s.Groesse >= b.Groesse {
		return
	}
	in.disp.Activity("Speicherbereich verkleinern: " + s.Volume.Name)
	aus := func() error {
		args := append([]string{"stop"}, dienste...)
		if err := speicherSystemctl(ctx, in, append(args, mountUnit)...); err != nil {
			return err
		}
		if s.Volume.Eingehaengt() {
			return errors.New("noch eingehängt")
		}
		return nil
	}
	ein := func() error { return speicherSystemctl(ctx, in, "start", mountUnit) }
	ok, err := s.Volume.Verkleinern(ctx, s.Groesse, VerkleinernMaxBelegt, aus, ein)
	switch {
	case ok && err == nil:
		fmt.Fprintf(in.out, "Hinweis: Der Speicherbereich %s wurde von %s auf %s verkleinert (neue Standardgröße; im Adminbereich vergrößerbar).\n",
			s.Volume.Name, bedarf.GBText(b.Groesse), bedarf.GBText(s.Groesse))
	case errors.Is(err, volume.ErrZuVollZumVerkleinern):
		fmt.Fprintf(in.out, "Hinweis: Der Speicherbereich %s bleibt %s groß, weil mehr als 300 MB belegt sind.\n", s.Volume.Name, bedarf.GBText(b.Groesse))
	case err != nil:
		fmt.Fprintf(in.out, "Hinweis: Der Speicherbereich %s wurde nicht verkleinert (%v); er bleibt nutzbar.\n", s.Volume.Name, err)
	}
}
