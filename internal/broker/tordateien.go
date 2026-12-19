package broker

// Tor-Freigaben im Broker (SPEC.md 3.3.1, 10.6): Zustand für den
// Adminbereich, Überwachung von Ablage und Verwaltung und die Aufträge
// Prüfen, Wählen, Abwählen und Vergrößern. Die Aufträge führt der
// Jobausführer als root aus. Freigaben selbst sieht der Adminbereich nie;
// sie gehören allein zum Zugang unter tor.

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"syscall"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/volume"
)

// SchluesselTorVergroessern hält die gewählte Vergrößerung in Bytes bis zum
// Start des Auftrags.
const SchluesselTorVergroessern = "tordateien.vergroessern_um"

// TorVergroessernMax ist die größte Vergrößerung je Auftrag.
const TorVergroessernMax = 50 * bedarf.GB

// Im Test ersetzbar.
var (
	TorDateienWahlPfad     = tordateien.WahlPfad
	TorDateienPruefungPfad = tordateien.PruefungPfad
	// TorDateienBelegung liest Größe und Belegung des Volumes.
	TorDateienBelegung = func() (volume.Belegung, error) { return volume.LeseBelegung(tordateien.VolumeImage) }
	// TorDateienPlatteFrei ist der freie Platz neben den Volumes.
	TorDateienPlatteFrei = func() (uint64, error) {
		var s syscall.Statfs_t
		if err := syscall.Statfs("/var/lib", &s); err != nil {
			return 0, err
		}
		return s.Bavail * uint64(s.Bsize), nil
	}
)

const torVerwaltungUnit = "familienwoelkchen-verwaltung@" + tordateien.Dienst + ".service"

// torDateienAbsichtlichGestoppt: Bei abgewählten Tor-Freigaben sind Ablage
// und Verwaltung absichtlich gestoppt.
func torDateienAbsichtlichGestoppt(u string) bool {
	return (u == tordateien.AblageUnit || u == torVerwaltungUnit) && !tordateien.LiesWahl(TorDateienWahlPfad)
}

// torVergroesserbar ist die größte erlaubte Vergrößerung in Bytes (0: keine;
// Schritte von 0,5 GB): Danach bleiben die übrigen Bereiche des Plans frei.
func torVergroesserbar() uint64 {
	frei, err := TorDateienPlatteFrei()
	if err != nil {
		return 0
	}
	return bedarf.Vergroesserbar(frei, TorVergroessernMax)
}

func init() {
	FixedUnits = append(FixedUnits, tordateien.AblageUnit, torVerwaltungUnit)
	unitParam[tordateien.AblageUnit] = "tordateien"
	unitParam[torVerwaltungUnit] = "verwaltung-tordateien"
	for _, art := range []string{"tordateien-pruefen", "tordateien-anwahl", "tordateien-abwahl"} {
		adminJobs[art] = true
	}
	operations["tordateien.status"] = operation{allowed: []string{"root", "fw-admin"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			if err := noArgs(raw); err != nil {
				return nil, err
			}
			is := leseInstallStand().Eingaben
			v6 := ""
			if is.UseIPv6 {
				v6 = is.IPv6
			}
			out := map[string]any{
				"gewaehlt": tordateien.LiesWahl(TorDateienWahlPfad),
				"pruefung": tordateien.LiesPruefung(TorDateienPruefungPfad),
				"ablage":   UnitZustand(ctx, tordateien.AblageUnit),
				"onion":    UnitZustand(ctx, tordateien.OnionUnit),
				"ipv4":     is.IPv4, "ipv6": v6,
				"vergroesserbar": torVergroesserbar(),
			}
			if b, err := TorDateienBelegung(); err == nil {
				out["groesse"] = b.Groesse
			}
			for _, art := range []string{"tordateien-pruefen", "tordateien-anwahl", "tordateien-abwahl", "tordateien-vergroessern"} {
				if a := letzterAuftrag(ctx, art); a != nil {
					out[art] = a
				}
			}
			return out, nil
		}}
	operations["tordateien.vergroessern"] = operation{allowed: []string{"root", "fw-admin"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				Um uint64 `json:"um"`
			}
			if err := strictjson.Decode(raw, 64, &a); err != nil {
				return nil, err
			}
			if !tordateien.LiesWahl(TorDateienWahlPfad) {
				return nil, errors.New("strictjson: Die Tor-Freigaben sind nicht gewählt")
			}
			if _, err := TorDateienBelegung(); err != nil {
				return nil, errors.New("strictjson: Der Speicher der Tor-Freigaben besteht noch nicht")
			}
			if f := bedarf.SchrittePruefen(a.Um, torVergroesserbar()); f != "" {
				return nil, errors.New("strictjson: " + strings.TrimSuffix(f, "."))
			}
			js, err := jobs()
			if err != nil {
				return nil, err
			}
			um := a.Um
			id, err := js.AnlegenMit(ctx, "tordateien-vergroessern", herkunft[callerFrom(ctx)], SchluesselTorVergroessern, strconv.FormatUint(um, 10))
			if errors.Is(err, job.ErrBelegt) {
				return nil, errors.New("strictjson: Ein anderer Auftrag läuft gerade; bitte danach erneut versuchen")
			}
			if err != nil {
				return nil, err
			}
			if err := StarteJobs(ctx); err != nil {
				return nil, err
			}
			return map[string]any{"id": id, "um": um}, nil
		}}
}
