package broker

// Änderungen an Komponenten aus dem Adminbereich (SPEC.md 3.3.1, 10.3): Etherpad
// wieder wählen und das Nextcloud-Volume vergrößern. Beides führt der
// Jobausführer als root aus; der Broker prüft die Eingaben, merkt sie sich
// und meldet den letzten Auftrag samt Ergebnis an den Adminbereich.

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/preflight"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
)

// SchluesselVergroessern hält die gewählte Vergrößerung in Bytes bis zum
// Start des Auftrags; Aufträge selbst nehmen keine Argumente an.
const SchluesselVergroessern = "nextcloud.vergroessern_um"

// ncInstalliert ist austauschbar (Tests).
var ncInstalliert = nextcloud.Installiert

// Vergroesserbar ist austauschbar (Tests).
var Vergroesserbar = func() (nextcloud.Vergroesserung, error) {
	return nextcloud.Vergroesserbar(preflight.FreiNachNextcloud())
}

// letzterAuftrag liefert den neuesten Auftrag einer Art für eine Anzeige
// (nil ohne Auftrag).
func letzterAuftrag(ctx context.Context, art string) *job.Job {
	js, err := jobs()
	if err != nil {
		return nil
	}
	j, err := js.Letzter(ctx, art)
	if err != nil {
		return nil
	}
	return &j
}

func vergroesserungStatus(ctx context.Context, out map[string]any) {
	if v, err := Vergroesserbar(); err == nil {
		out["vergroesserung"] = map[string]any{"groesse": v.Groesse, "frei": v.Wahl.Frei, "rest_min": v.Wahl.RestMin,
			"max_gb": v.Wahl.MaxGB(), "empfohlen_gb": v.Wahl.EmpfohlenGB(), "grund": v.Grund}
	}
	if a := letzterAuftrag(ctx, "nextcloud-vergroessern"); a != nil {
		out["vergroesserung_auftrag"] = a
	}
}

func init() {
	adminJobs["etherpad-anwahl"] = true
	operations["nextcloud.vergroessern"] = operation{
		allowed: []string{"root", "fw-admin"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				GB int `json:"gb"`
			}
			if err := strictjson.Decode(raw, 64, &a); err != nil {
				return nil, err
			}
			if !ncInstalliert() {
				return nil, errors.New("strictjson: Nextcloud ist nicht eingerichtet")
			}
			v, err := Vergroesserbar()
			if err != nil {
				return nil, err
			}
			if v.Grund != "" {
				return nil, errors.New("strictjson: " + v.Grund)
			}
			um, err := v.Wahl.Waehle(a.GB, nextcloud.GB)
			if err != nil {
				return nil, errors.New("strictjson: " + err.Error())
			}
			js, err := jobs()
			if err != nil {
				return nil, err
			}
			id, err := js.AnlegenMit(ctx, "nextcloud-vergroessern", herkunft[callerFrom(ctx)], SchluesselVergroessern, strconv.FormatUint(um, 10))
			if errors.Is(err, job.ErrBelegt) {
				return nil, errors.New("strictjson: Ein anderer Auftrag (Update, Sicherung oder Vergrößerung) läuft gerade; bitte danach erneut versuchen")
			}
			if err != nil {
				return nil, err
			}
			if err := StarteJobs(ctx); err != nil {
				return nil, err
			}
			return map[string]any{"id": id, "um": um}, nil
		},
	}
}
