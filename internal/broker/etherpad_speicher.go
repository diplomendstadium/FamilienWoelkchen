package broker

// Speicher von Etherpad vergrößern (v2.1): Seit die Volumes mit 500 MB
// beginnen, lässt sich auch Etherpads Speicherbereich im Adminbereich in
// Schritten von 0,5 GB vergrößern, wie bei Tor-Freigaben und XMPP.

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/etherpad"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/volume"
)

// SchluesselEtherpadVergroessern hält die gewählte Vergrößerung in Bytes bis
// zum Start des Auftrags.
const SchluesselEtherpadVergroessern = "etherpad.vergroessern_um"

// EtherpadVergroessernMax ist die größte Vergrößerung je Auftrag.
const EtherpadVergroessernMax = 20 * bedarf.GB

// EtherpadBelegung liest Größe und Belegung des Volumes (Tests ersetzbar).
var EtherpadBelegung = func() (volume.Belegung, error) { return volume.LeseBelegung(etherpad.VolumeImage) }

// etherpadVergroesserbar ist die größte erlaubte Vergrößerung in Bytes.
func etherpadVergroesserbar() uint64 {
	frei, err := TorDateienPlatteFrei()
	if err != nil {
		return 0
	}
	return bedarf.Vergroesserbar(frei, EtherpadVergroessernMax)
}

// epSpeicherStatus ergänzt den Status um Größe, Grenze und letzten Auftrag.
func epSpeicherStatus(ctx context.Context, out map[string]any) {
	if b, err := EtherpadBelegung(); err == nil {
		out["groesse"] = b.Groesse
		out["vergroesserbar"] = etherpadVergroesserbar()
	}
	if a := letzterAuftrag(ctx, "etherpad-vergroessern"); a != nil {
		out["vergroessern"] = a
	}
}

func init() {
	operations["etherpad.vergroessern"] = operation{allowed: []string{"root", "fw-admin"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				Um uint64 `json:"um"`
			}
			if err := strictjson.Decode(raw, 64, &a); err != nil {
				return nil, err
			}
			if !etherpad.Installiert() {
				return nil, errors.New("strictjson: Etherpad ist nicht gewählt")
			}
			if _, err := EtherpadBelegung(); err != nil {
				return nil, errors.New("strictjson: Der Speicher von Etherpad besteht noch nicht")
			}
			if f := bedarf.SchrittePruefen(a.Um, etherpadVergroesserbar()); f != "" {
				return nil, errors.New("strictjson: " + strings.TrimSuffix(f, "."))
			}
			js, err := jobs()
			if err != nil {
				return nil, err
			}
			id, err := js.AnlegenMit(ctx, "etherpad-vergroessern", herkunft[callerFrom(ctx)], SchluesselEtherpadVergroessern, strconv.FormatUint(a.Um, 10))
			if errors.Is(err, job.ErrBelegt) {
				return nil, errors.New("strictjson: Ein anderer Auftrag läuft gerade; bitte danach erneut versuchen")
			}
			if err != nil {
				return nil, err
			}
			if err := StarteJobs(ctx); err != nil {
				return nil, err
			}
			return map[string]any{"id": id, "um": a.Um}, nil
		}}
}
