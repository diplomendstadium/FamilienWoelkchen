package broker

// Nextcloud wählen und abwählen (v2.1, SPEC.md 3.3.1): Der Broker prüft die
// Größe gegen den freien Platz, merkt sie sich für genau einen Auftrag
// „nextcloud-anwahl“ und meldet den letzten Auftrag beider Richtungen an
// den Adminbereich. Ausführen tut beides der Jobausführer als root.

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
)

// SchluesselNextcloudGB hält die gewählte Größe (ganze GB) bis zum Start
// des Auftrags „nextcloud-anwahl“.
const SchluesselNextcloudGB = "nextcloud.wahl_gb"

// ncWahlPlatz ist die Größenwahl einer nachträglichen Wahl: Neben dem
// Volume bleiben der Rest des Plans, der Spielraum und der Programmcode
// frei (austauschbar für Tests).
var ncWahlPlatz = func() (nextcloud.Platzwahl, error) {
	frei, err := TorDateienPlatteFrei()
	if err != nil {
		return nextcloud.Platzwahl{}, err
	}
	return nextcloud.Waehlbar(frei, bedarf.BleibtFrei()+bedarf.NextcloudCode, nextcloud.MindestGroesse)
}

// ncWahlStatus ergänzt den Status, solange Nextcloud nicht gewählt ist.
func ncWahlStatus(ctx context.Context, out map[string]any) {
	out["gewaehlt"] = false
	if p, err := ncWahlPlatz(); err != nil {
		out["wahl"] = map[string]any{"grund": err.Error()}
	} else {
		out["wahl"] = map[string]any{"max_gb": p.MaxGB(), "empfohlen_gb": p.EmpfohlenGB(), "frei": p.Frei, "rest_min": p.RestMin}
	}
	if a := letzterAuftrag(ctx, "nextcloud-anwahl"); a != nil {
		out["anwahl"] = a
	}
	if a := letzterAuftrag(ctx, "nextcloud-abwahl"); a != nil {
		out["abwahl"] = a
	}
}

func ncWaehlen(ctx context.Context, raw json.RawMessage) (any, error) {
	var a struct {
		GB int `json:"gb"`
	}
	if err := strictjson.Decode(raw, 64, &a); err != nil {
		return nil, err
	}
	if ncGewaehlt() {
		return nil, errors.New("strictjson: Nextcloud ist schon gewählt")
	}
	p, err := ncWahlPlatz()
	if err != nil {
		return nil, errors.New("strictjson: " + err.Error())
	}
	if _, err := p.Waehle(a.GB, nextcloud.MindestGroesse); err != nil {
		return nil, errors.New("strictjson: " + err.Error())
	}
	js, err := jobs()
	if err != nil {
		return nil, err
	}
	id, err := js.AnlegenMit(ctx, "nextcloud-anwahl", herkunft[callerFrom(ctx)], SchluesselNextcloudGB, strconv.Itoa(a.GB))
	if errors.Is(err, job.ErrBelegt) {
		return nil, errors.New("strictjson: Ein anderer Auftrag (Update, Sicherung oder Komponentenwahl) läuft gerade; bitte danach erneut versuchen")
	}
	if err != nil {
		return nil, err
	}
	if err := StarteJobs(ctx); err != nil {
		return nil, err
	}
	return map[string]any{"id": id}, nil
}

func init() {
	operations["nextcloud.waehlen"] = operation{allowed: []string{"root", "fw-admin"}, run: ncWaehlen}
	adminJobs["nextcloud-abwahl"] = true
}
