package broker

// Komponenten trotz zu wenig Platz für den Plattenplan wählen (SPEC.md
// 3.3.1, Entscheidung v2.1): Der Adminbereich fragt die Platzlage ab, zeigt
// eine ausführliche Warnung und startet die Wahl nach Häkchen und frischer
// Bestätigung über komponente.waehlen_trotz_platz. Der Broker prüft die Lage
// selbst noch einmal und merkt sich die Bestätigung für genau diesen einen
// Auftrag; der Jobausführer liest und löscht sie. Die Sicherheitsreserve
// bleibt in jedem Fall frei.

import (
	"context"
	"encoding/json"
	"errors"
	"os"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/etherpad"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/gps"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/xmpp"
)

// SchluesselPlanUnterschreiten hält die Jobart, deren Wahl der Betreiber
// trotz zu wenig Platz bestätigt hat, bis zum Start des Auftrags.
const SchluesselPlanUnterschreiten = "plattenplan.unterschreiten"

// platzKomponente ist eine Komponente mit eigenem Volume: Jobart der Wahl,
// Volumedatei und Größe bei der Anlage.
type platzKomponente struct {
	art, image string
	groesse    uint64
}

// gpsBedarf ist der Platz der Karte von GPS (kein Volume, aber ebenso fest).
func gpsBedarf() uint64 {
	k, _ := bedarf.Nach(gps.KomponentenID)
	return k.Daten
}

var platzKomponenten = map[string]platzKomponente{
	"etherpad":     {"etherpad-anwahl", etherpad.VolumeImage, etherpad.VolumeGroesse},
	"torfreigaben": {"tordateien-anwahl", tordateien.VolumeImage, tordateien.VolumeStandard},
	"xmpp":         {"xmpp-anwahl", xmpp.VolumeImage, xmpp.VolumeStandard},
	"gps":          {"gps-anwahl", gps.KartePfad, gpsBedarf()},
}

// Platzlage liefert die Lage für ein neues Volume der Komponente id (Tests
// ersetzbar über TorDateienPlatteFrei).
func Platzlage(id string) (bedarf.Platzlage, bool) {
	k, ok := platzKomponenten[id]
	if !ok {
		return bedarf.Platzlage{}, false
	}
	frei, err := TorDateienPlatteFrei()
	if err != nil {
		return bedarf.Platzlage{}, false
	}
	return bedarf.LageFuerVolume(frei, k.groesse), true
}

// volumeVorhanden: Das Volume der Komponente besteht schon (dann kostet die
// Wahl keinen neuen Platz).
var volumeVorhanden = func(image string) bool {
	fi, err := os.Stat(image)
	return err == nil && fi.Mode().IsRegular()
}

func platzlageAntwort(l bedarf.Platzlage) map[string]any {
	return map[string]any{"volume": l.Volume, "frei": l.Frei, "plan": l.Plan, "hart": l.Hart,
		"plan_ok": l.PlanOK(), "hart_ok": l.HartOK(), "fehlt": l.Fehlt()}
}

func init() {
	operations["komponente.platz"] = operation{allowed: []string{"root", "fw-admin"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				ID string `json:"id"`
			}
			if err := strictjson.Decode(raw, 64, &a); err != nil {
				return nil, err
			}
			k, ok := platzKomponenten[a.ID]
			if !ok {
				return nil, errors.New("strictjson: unbekannte Komponente")
			}
			if volumeVorhanden(k.image) {
				return map[string]any{"vorhanden": true}, nil
			}
			l, ok := Platzlage(a.ID)
			if !ok {
				return nil, errors.New("strictjson: Der freie Platz ist nicht lesbar")
			}
			return platzlageAntwort(l), nil
		}}
	operations["komponente.waehlen_trotz_platz"] = operation{allowed: []string{"root", "fw-admin"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				ID string `json:"id"`
			}
			if err := strictjson.Decode(raw, 64, &a); err != nil {
				return nil, err
			}
			k, ok := platzKomponenten[a.ID]
			if !ok {
				return nil, errors.New("strictjson: unbekannte Komponente")
			}
			l, ok := Platzlage(a.ID)
			switch {
			case !ok:
				return nil, errors.New("strictjson: Der freie Platz ist nicht lesbar")
			case volumeVorhanden(k.image) || l.PlanOK():
				return nil, errors.New("strictjson: Der Platz reicht für den Plattenplan; bitte normal wählen")
			case !l.HartOK():
				return nil, errors.New("strictjson: Auch trotz Warnung nicht möglich: Die Sicherheitsreserve würde unterschritten")
			}
			js, err := jobs()
			if err != nil {
				return nil, err
			}
			id, err := js.AnlegenMit(ctx, k.art, herkunft[callerFrom(ctx)], SchluesselPlanUnterschreiten, k.art)
			if errors.Is(err, job.ErrBelegt) {
				return nil, errors.New("strictjson: Ein anderer Auftrag läuft gerade; bitte danach erneut versuchen")
			}
			if err != nil {
				return nil, err
			}
			if err := StarteJobs(ctx); err != nil {
				return nil, err
			}
			return map[string]any{"id": id}, nil
		}}
}
