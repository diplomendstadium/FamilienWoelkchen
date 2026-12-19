package broker

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/platte"
)

// Nextcloud im Broker (S4): Maßnahmen der Plattenstufen, stündliche
// Volume-Kontrolle und Status für das Adminpanel. Die Nextcloud-Dienste
// stehen in FixedUnits; im Notbetrieb D4 sind sie absichtlich gestoppt und
// gelten nicht als ausgefallen.

// NextcloudSteuerung ist im Test ersetzbar.
var NextcloudSteuerung = nextcloud.Steuerung{}

// ncUnits sind die überwachten Nextcloud-Units mit Ereignisparameter.
var ncUnits = map[string]string{
	nextcloud.PHPUnit: "nextcloud", nextcloud.DBUnit: "mariadb", nextcloud.ValkeyUnit: "valkey", nextcloud.MountUnit: "nextcloud-volume",
}

// ncImNotbetrieb sind die Units, die D4 geordnet stoppt.
var ncImNotbetrieb = []string{nextcloud.PHPUnit, nextcloud.DBUnit}

// sperrstufe ordnet die Plattenstufe der Nextcloud-Sperre zu (SPEC.md 19.2).
func sperrstufe(s platte.Stufe) nextcloud.Sperrstufe {
	switch {
	case s >= platte.D4:
		return nextcloud.Angehalten
	case s >= platte.D1:
		return nextcloud.Schreibsperre
	}
	return nextcloud.Offen
}

// ncAnwenden setzt die Nextcloud-Maßnahmen einer neuen Stufe um. Fehler
// werden als Dienstausfall sichtbar; der Schutz bleibt dann so streng wie
// möglich (Caddy-Datei zuerst).
func ncAnwenden(ctx context.Context, alt, neu platte.Stufe) {
	if !nextcloud.Installiert() {
		return
	}
	if err := NextcloudSteuerung.Anwenden(ctx, sperrstufe(alt), sperrstufe(neu)); err != nil {
		if st, e := events(); e == nil {
			st.RecordParam(ctx, "DIENST_AUSGEFALLEN", "system", "nextcloud")
		}
	}
}

// ncAbsichtlichGestoppt meldet, ob eine Unit im Notbetrieb gestoppt sein soll.
func ncAbsichtlichGestoppt(u string) bool {
	if _, ok := ncUnits[u]; ok && !ncGewaehlt() {
		// Ohne Nextcloud (v2.1) laufen ihre Dienste nie.
		return true
	}
	plMu.Lock()
	d4 := plAut != nil && plAut.Stufe >= platte.D4
	plMu.Unlock()
	return d4 && slices.Contains(ncImNotbetrieb, u)
}

// ncVolumePruefen belegt fehlende Bereiche nach und meldet einen fast vollen
// Speicher (stündlich vom Monitor, SPEC.md 10.3).
func ncVolumePruefen(ctx context.Context) (map[string]any, error) {
	if !nextcloud.Installiert() {
		return map[string]any{"installiert": false}, nil
	}
	st, err := events()
	if err != nil {
		return nil, err
	}
	vorher, nachher, err := nextcloud.Nachbelegen(ctx)
	switch {
	case err != nil || !nextcloud.Eingehaengt():
		st.RecordParam(ctx, "NEXTCLOUD_VOLUME_FEHLER", "nextcloud", "")
	default:
		st.ResolveParam(ctx, "NEXTCLOUD_VOLUME_FEHLER", "nextcloud", "")
		if !vorher.Vollstaendig() {
			st.RecordParam(ctx, "NEXTCLOUD_VOLUME_NACHBELEGT", "nextcloud", "")
		}
	}
	frei, gesamt, ferr := nextcloud.VolumeFrei()
	if ferr == nil && gesamt > 0 {
		if frei*10 < gesamt {
			st.RecordParam(ctx, "NEXTCLOUD_VOLUME_FAST_VOLL", "nextcloud", "")
		} else {
			st.ResolveParam(ctx, "NEXTCLOUD_VOLUME_FAST_VOLL", "nextcloud", "")
		}
	}
	return map[string]any{"installiert": true, "groesse": nachher.Groesse, "belegt": nachher.Belegt, "frei": frei, "gesamt": gesamt}, nil
}

// NextcloudPruefung ist das gespeicherte Ergebnis der letzten Härtungsprüfung.
type NextcloudPruefung struct {
	Zeit         int64                  `json:"zeit"`
	Fehler       string                 `json:"fehler,omitempty"`
	Abweichung   []nextcloud.Abweichung `json:"abweichungen"`
	Version      string                 `json:"version"`
	Notizen      string                 `json:"notizen"`
	Gruppenadmin bool                   `json:"gruppenadmin"`
}

// SchluesselPruefung ist die Einstellung mit dem letzten Ergebnis.
const SchluesselPruefung = "nextcloud.pruefung"

func ncStatus(ctx context.Context) (map[string]any, error) {
	out := map[string]any{"installiert": nextcloud.Installiert(), "gewaehlt": ncGewaehlt()}
	if !ncGewaehlt() {
		ncWahlStatus(ctx, out)
		return out, nil
	}
	if a := letzterAuftrag(ctx, "nextcloud-anwahl"); a != nil {
		out["anwahl"] = a
	}
	if a := letzterAuftrag(ctx, "nextcloud-abwahl"); a != nil {
		out["abwahl"] = a
	}
	if !nextcloud.Installiert() {
		return out, nil
	}
	out["version"] = nextcloud.Version()
	out["notizen"] = nextcloud.AppVersion("notes")
	out["eingehaengt"] = nextcloud.Eingehaengt()
	if b, err := nextcloud.LeseBelegung(nextcloud.VolumeImage); err == nil {
		out["volume_groesse"] = b.Groesse
		out["volume_vollstaendig"] = b.Vollstaendig()
	}
	if frei, gesamt, err := nextcloud.VolumeFrei(); err == nil {
		out["frei"], out["gesamt"] = frei, gesamt
	}
	vergroesserungStatus(ctx, out)
	var p NextcloudPruefung
	if v := setting(ctx, SchluesselPruefung); v != "" && json.Unmarshal([]byte(v), &p) == nil {
		out["pruefung"] = p
	}
	plMu.Lock()
	if plAut != nil {
		out["sperre"] = strconv.Itoa(int(sperrstufe(plAut.Stufe)))
	}
	plMu.Unlock()
	regeln := make([]map[string]any, 0, len(nextcloud.Regeln))
	for _, r := range nextcloud.Regeln {
		ok := p.Zeit > 0 && p.Fehler == ""
		for _, a := range p.Abweichung {
			if a.Regel == r {
				ok = false
			}
		}
		regeln = append(regeln, map[string]any{"regel": r, "ok": ok, "geprueft": p.Zeit > 0 && p.Fehler == ""})
	}
	out["regeln"] = regeln
	return out, nil
}

// NextcloudPruefungSpeichern speichert das Ergebnis der täglichen Prüfung
// und setzt die Ereignisse je Regelgruppe (vom Selbsttest aufgerufen).
func ncPruefungSpeichern(ctx context.Context, raw json.RawMessage) (any, error) {
	var p NextcloudPruefung
	if len(raw) > 16<<10 || json.Unmarshal(raw, &p) != nil || len(p.Abweichung) > 100 {
		return nil, errStrict("Prüfergebnis ungültig")
	}
	p.Zeit = Now().Unix()
	st, err := events()
	if err != nil {
		return nil, err
	}
	betroffen := map[string]bool{}
	for _, a := range p.Abweichung {
		if k, ok := nextcloud.RegelSchluessel[a.Regel]; ok {
			betroffen[k] = true
		} else {
			return nil, errStrict("unbekannte Regel")
		}
	}
	if p.Fehler == "" {
		for _, k := range nextcloud.RegelSchluessel {
			if betroffen[k] {
				st.RecordParam(ctx, "NEXTCLOUD_HAERTUNG_ABWEICHUNG", "nextcloud", k)
			} else {
				st.ResolveParam(ctx, "NEXTCLOUD_HAERTUNG_ABWEICHUNG", "nextcloud", k)
			}
		}
	}
	b, _ := json.Marshal(p)
	return nil, setSetting(ctx, SchluesselPruefung, string(b))
}

type strictErr string

func (e strictErr) Error() string { return "strictjson: " + string(e) }

func errStrict(s string) error { return strictErr(s) }

func init() {
	for u, p := range ncUnits {
		FixedUnits = append(FixedUnits, u)
		unitParam[u] = p
	}
	operations["nextcloud.volume"] = operation{allowed: []string{"root", "fw-monitor"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			if err := noArgs(raw); err != nil {
				return nil, err
			}
			return ncVolumePruefen(ctx)
		}}
	operations["nextcloud.status"] = operation{allowed: []string{"root", "fw-admin"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			if err := noArgs(raw); err != nil {
				return nil, err
			}
			return ncStatus(ctx)
		}}
	operations["nextcloud.pruefung"] = operation{allowed: []string{"root"}, run: ncPruefungSpeichern}
}
