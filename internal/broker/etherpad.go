package broker

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/etherpad"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/platte"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
)

// Etherpad im Broker (S5): Maßnahmen der Plattenstufen, Volume-Kontrolle,
// Status und Padaktionen für das Adminpanel (SPEC.md 11.3, 11.4, 19.2).

// EtherpadSteuerung und EtherpadClient sind im Test ersetzbar.
var (
	EtherpadSteuerung = etherpad.Steuerung{}
	EtherpadClient    = func() (*etherpad.Client, error) { return etherpad.NeuerClient() }
)

var epUnits = map[string]string{etherpad.Unit: "etherpad", etherpad.MountUnit: "etherpad-volume"}

// epStufe ordnet die Plattenstufe der Etherpad-Maßnahme zu.
func epStufe(s platte.Stufe) etherpad.Stufe {
	switch {
	case s >= platte.D4:
		return etherpad.Angehalten
	case s >= platte.D3:
		return etherpad.Schreibsperre
	case s >= platte.D2:
		return etherpad.KeineNeuen
	}
	return etherpad.Offen
}

func epAnwenden(ctx context.Context, alt, neu platte.Stufe) {
	// Auch bei gleicher Stufe (Brokerstart): Maßnahmen erneut herstellen.
	if !etherpad.Installiert() {
		return
	}
	if err := EtherpadSteuerung.Anwenden(ctx, epStufe(alt), epStufe(neu)); err != nil {
		if st, e := events(); e == nil {
			st.RecordParam(ctx, "DIENST_AUSGEFALLEN", "system", "etherpad")
		}
	}
}

// epAbgleichen hält die Sperrdatei bei jeder Messung im Sollzustand.
func epAbgleichen(s platte.Stufe) {
	if etherpad.Installiert() {
		EtherpadSteuerung.SperreAbgleichen(epStufe(s))
	}
}

// epAbsichtlichGestoppt: ohne Etherpad und im Notbetrieb gelten die Units
// nicht als ausgefallen.
func epAbsichtlichGestoppt(u string) bool {
	if _, ok := epUnits[u]; !ok {
		return false
	}
	if !etherpad.Installiert() {
		return true
	}
	plMu.Lock()
	d4 := plAut != nil && plAut.Stufe >= platte.D4
	plMu.Unlock()
	return d4 && u == etherpad.Unit
}

// epVolumePruefen belegt fehlende Bereiche nach (stündlich vom Monitor).
func epVolumePruefen(ctx context.Context) (map[string]any, error) {
	if !etherpad.Installiert() {
		return map[string]any{"installiert": false}, nil
	}
	st, err := events()
	if err != nil {
		return nil, err
	}
	vorher, nachher, err := etherpad.Daten.Nachbelegen(ctx)
	switch {
	case err != nil || !etherpad.Daten.Eingehaengt():
		st.RecordParam(ctx, "ETHERPAD_VOLUME_FEHLER", "etherpad", "")
	default:
		st.ResolveParam(ctx, "ETHERPAD_VOLUME_FEHLER", "etherpad", "")
		if !vorher.Vollstaendig() {
			st.RecordParam(ctx, "ETHERPAD_VOLUME_NACHBELEGT", "etherpad", "")
		}
	}
	out := map[string]any{"installiert": true, "groesse": nachher.Groesse, "belegt": nachher.Belegt}
	// Padgrenze und Platz: Benachrichtigung (SPEC.md 11.3, 16.4).
	if c, err := EtherpadClient(); err == nil {
		if u, err := c.Uebersicht(ctx); err == nil {
			if u.Pads >= u.Grenze || u.Schutz != "offen" {
				st.RecordParam(ctx, "ETHERPAD_PADGRENZE", "etherpad", "")
			} else {
				st.ResolveParam(ctx, "ETHERPAD_PADGRENZE", "etherpad", "")
			}
			out["pads"] = u.Pads
		}
	}
	return out, nil
}

func epStatus(ctx context.Context) (map[string]any, error) {
	out := map[string]any{"installiert": etherpad.Installiert()}
	if !etherpad.Installiert() {
		// Wiederwahl aus dem Adminbereich (SPEC.md 3.3.1): letzter Auftrag
		// samt Befunden der Vorprüfung.
		if a := letzterAuftrag(ctx, "etherpad-anwahl"); a != nil {
			out["anwahl"] = a
		}
		return out, nil
	}
	out["dienst"] = UnitZustand(ctx, etherpad.Unit)
	out["eingehaengt"] = etherpad.Daten.Eingehaengt()
	epSpeicherStatus(ctx, out)
	if frei, gesamt, err := etherpad.Daten.Frei(); err == nil {
		out["frei"], out["gesamt"] = frei, gesamt
	}
	plMu.Lock()
	if plAut != nil {
		out["stufe"] = int(epStufe(plAut.Stufe))
	}
	plMu.Unlock()
	c, err := EtherpadClient()
	if err != nil {
		out["fehler"] = "schluessel"
		return out, nil
	}
	u, err := c.Uebersicht(ctx)
	if err != nil {
		out["fehler"] = "nicht_erreichbar"
		return out, nil
	}
	out["uebersicht"] = u
	return out, nil
}

type epNameArgs struct {
	Name string `json:"name"`
}

type epAktionArgs struct {
	Aktion string `json:"aktion"`
	Name   string `json:"name"`
}

func epPad(ctx context.Context, raw json.RawMessage) (any, error) {
	var a epNameArgs
	if err := strictjson.Decode(raw, 1024, &a); err != nil {
		return nil, err
	}
	name, err := etherpad.NameAusEingabe(a.Name)
	if err != nil {
		return nil, errStrict("ungültiger Padname")
	}
	c, err := EtherpadClient()
	if err != nil {
		return nil, err
	}
	return c.Pad(ctx, name)
}

func epAktion(ctx context.Context, raw json.RawMessage) (any, error) {
	var a epAktionArgs
	if err := strictjson.Decode(raw, 1024, &a); err != nil {
		return nil, err
	}
	name, err := etherpad.NameAusEingabe(a.Name)
	if err != nil {
		return nil, errStrict("ungültiger Padname")
	}
	c, err := EtherpadClient()
	if err != nil {
		return nil, err
	}
	if err := c.Aktion(ctx, a.Aktion, name); err != nil {
		if errors.Is(err, etherpad.ErrNichtGefunden) {
			return map[string]any{"gefunden": false}, nil
		}
		return nil, err
	}
	st, err := events()
	if err == nil {
		// Ereignis ohne Padname und Inhalt (SPEC.md 11.4).
		switch a.Aktion {
		case "sperren":
			st.Record(ctx, "ETHERPAD_PAD_GESPERRT", "etherpad")
		case "loeschen":
			st.Record(ctx, "ETHERPAD_PAD_GELOESCHT", "etherpad")
		}
	}
	return map[string]any{"gefunden": true}, nil
}

func init() {
	for u, p := range epUnits {
		FixedUnits = append(FixedUnits, u)
		unitParam[u] = p
	}
	operations["etherpad.volume"] = operation{allowed: []string{"root", "fw-monitor"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			if err := noArgs(raw); err != nil {
				return nil, err
			}
			return epVolumePruefen(ctx)
		}}
	operations["etherpad.status"] = operation{allowed: []string{"root", "fw-admin"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			if err := noArgs(raw); err != nil {
				return nil, err
			}
			return epStatus(ctx)
		}}
	operations["etherpad.pad"] = operation{allowed: []string{"root", "fw-admin"}, run: epPad}
	operations["etherpad.aktion"] = operation{allowed: []string{"root", "fw-admin"}, run: epAktion}
	adminJobs["etherpad-abwahl"] = true
}
