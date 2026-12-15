package broker

// Operationen für Updates und Lückenabgleich (S3, SPEC.md 18, 21.2).

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/luecke"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/releasekey"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/u1"
)

// adminJobs sind die Jobarten, die der Adminbereich starten darf; den
// Wartungslauf legt nur der Zeitplan (oder root) an.
var adminJobs = map[string]bool{"selbsttest": true, "update-sofort": true, "lueckenabgleich": true, "reputation": true, "integritaet": true}

var uhrzeitRe = regexp.MustCompile(`^([01][0-9]|2[0-3]):(00|30)$`)

type kandidatAnzeige struct {
	Version          string `json:"version"`
	Veroeffentlicht  int64  `json:"veroeffentlicht"`
	ErstmalsGeprueft int64  `json:"erstmals_geprueft"`
}

func init() {
	ops := map[string]operation{
		"status.updates": {
			allowed: []string{"root", "fw-admin"},
			run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				if err := noArgs(raw); err != nil {
					return nil, err
				}
				st, err := events()
				if err != nil {
					return nil, err
				}
				db := st.DB()
				out := map[string]any{"testbuild": releasekey.IsTestBuild()}
				tage, _ := strconv.Atoi(betriebdb.Einstellung(ctx, db, "u1.verzoegerung_tage", "3"))
				out["verzoegerung_tage"] = tage
				out["uhrzeit"] = betriebdb.Einstellung(ctx, db, "wartung.uhrzeit", "04:00")
				out["luecke_aktiv"] = betriebdb.Einstellung(ctx, db, "luecke.aktiv", "an") == "an"
				out["fehlgeschlagen"] = betriebdb.Einstellung(ctx, db, "u1.fehlgeschlagen", "")
				if s, ok, err := u1.LeseStand(ctx, db); err == nil && ok {
					out["stand"] = map[string]any{
						"installiert": s.Installiert.String(), "installiert_veroeffentlicht": s.InstalliertVeroeff.Unix(),
						"hoechste": s.Hoechste.String(), "letzte_pruefung": unix(s.LetztePruefung), "letzter_erfolg": unix(s.LetzterErfolg),
						"letzter_zustand": s.LetzterZustand, "fehlgeschlagen_in_folge": s.FehlgeschlagenInFolge,
					}
					ks, _ := u1.Kandidaten(ctx, db)
					var ka []kandidatAnzeige
					for _, k := range ks {
						ka = append(ka, kandidatAnzeige{k.Version.String(), k.Veroeffentlicht.Unix(), k.ErstmalsGeprueft.Unix()})
					}
					out["kandidaten"] = ka
					if t, ok := u1.Plan(s.Installiert, ks, time.Duration(tage)*24*time.Hour); ok {
						out["termin"] = map[string]any{"version": t.Version.String(), "zeit": t.Zeit.Unix(), "obergrenze": t.Obergrenze}
					}
				} else if v := leseInstallStand().Version; v != "" {
					// Vor dem ersten Wartungslauf: installierte Version aus dem Installationszustand.
					out["stand"] = map[string]any{"installiert": v, "hoechste": v}
				}
				var u2 json.RawMessage
				if v := betriebdb.Einstellung(ctx, db, "u2.letzter", ""); v != "" && json.Valid([]byte(v)) {
					u2 = json.RawMessage(v)
				}
				out["u2"] = u2
				var nc json.RawMessage
				if v := betriebdb.Einstellung(ctx, db, "nextcloud.letzter", ""); v != "" && json.Valid([]byte(v)) {
					nc = json.RawMessage(v)
				}
				out["nextcloud"] = nc
				out["nextcloud_gesperrt"] = betriebdb.Einstellung(ctx, db, "nextcloud.gesperrt", "")
				es, t, ps, err := luecke.LesenMit(ctx, db)
				if err == nil {
					out["luecke"] = map[string]any{"ergebnisse": es, "geprueft": unix(t), "stand": ps}
				}
				js, _ := jobs()
				for _, art := range []string{"wartung", "update-sofort", "lueckenabgleich"} {
					if j, err := js.Letzter(ctx, art); err == nil {
						out["job_"+art] = j
					}
				}
				return out, nil
			},
		},
		"updates.verzoegerung": {
			allowed: []string{"root", "fw-admin"},
			run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				var a struct {
					Tage int `json:"tage"`
				}
				if err := strictjson.Decode(raw, 64, &a); err != nil {
					return nil, err
				}
				if err := u1.PruefeVerzoegerung(time.Duration(a.Tage) * 24 * time.Hour); err != nil {
					return nil, errors.New("strictjson: " + err.Error())
				}
				st, err := events()
				if err != nil {
					return nil, err
				}
				return nil, betriebdb.SetzeEinstellung(ctx, st.DB(), "u1.verzoegerung_tage", strconv.Itoa(a.Tage), Now())
			},
		},
		"updates.uhrzeit": {
			allowed: []string{"root", "fw-admin"},
			run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				var a struct {
					Uhrzeit string `json:"uhrzeit"`
				}
				if err := strictjson.Decode(raw, 64, &a); err != nil {
					return nil, err
				}
				if !uhrzeitRe.MatchString(a.Uhrzeit) {
					return nil, errors.New("strictjson: Uhrzeit ungültig")
				}
				st, err := events()
				if err != nil {
					return nil, err
				}
				return nil, betriebdb.SetzeEinstellung(ctx, st.DB(), "wartung.uhrzeit", a.Uhrzeit, Now())
			},
		},
		"luecke.aktiv": {
			allowed: []string{"root", "fw-admin"},
			run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				var a struct {
					An bool `json:"an"`
				}
				if err := strictjson.Decode(raw, 64, &a); err != nil {
					return nil, err
				}
				st, err := events()
				if err != nil {
					return nil, err
				}
				v := "aus"
				if a.An {
					v = "an"
				} else {
					// Abgeschaltet: Anzeige „nicht geprüft“, keine alten Ergebnisse als Stand.
					if _, err := luecke.SpeichernMit(ctx, st.DB(), nil, luecke.Pruefstand{}, Now()); err != nil {
						return nil, err
					}
					st.Resolve(ctx, "LUECKE_PRUEFUNG_FEHLER", "system")
				}
				return nil, betriebdb.SetzeEinstellung(ctx, st.DB(), "luecke.aktiv", v, Now())
			},
		},
	}
	for k, v := range ops {
		operations[k] = v
	}
	// job.starten: Adminbereich nur feste Arten, Wartungslauf nur Zeitplan/root.
	js := operations["job.starten"]
	inner := js.run
	js.run = func(ctx context.Context, raw json.RawMessage) (any, error) {
		var a struct {
			Art string `json:"art"`
		}
		if err := strictjson.Decode(raw, 64, &a); err != nil {
			return nil, err
		}
		if _, ok := job.Arten[a.Art]; !ok {
			return nil, errors.New("strictjson: unbekannte Jobart")
		}
		if callerFrom(ctx) != "root" && !adminJobs[a.Art] {
			return nil, errForbidden
		}
		return inner(ctx, raw)
	}
	operations["job.starten"] = js
}

func unix(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}
