package broker

// Operationen der Sicherung (S3, SPEC.md 17, 21.2).

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/dnsfilter"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/etherpad"
	lernensicherung "github.com/diplomendstadium/FamilienWoelkchen/internal/lernen/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/vpn"
)

// weitereKomponenten sind die Titel der eingerichteten Komponenten, die
// jede kleine Sicherung neben den Betriebseinstellungen enthält.
func weitereKomponenten() []string {
	var out []string
	if etherpad.Installiert() {
		out = append(out, etherpad.Adapter{}.Titel())
	}
	if vpn.Installiert() {
		out = append(out, vpn.Adapter{}.Titel())
	}
	if dnsfilter.Installiert() {
		out = append(out, dnsfilter.Adapter{}.Titel())
	}
	if lernensicherung.Installiert() {
		out = append(out, lernensicherung.Adapter{}.Titel())
	}
	return out
}

func init() {
	adminJobs["sicherung-klein"] = true
	ops := map[string]operation{
		"status.sicherung": {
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
				empf := betriebdb.Einstellung(ctx, db, "sicherung.empfaenger", "")
				tage, _ := strconv.Atoi(betriebdb.Einstellung(ctx, db, "sicherung.erinnerung_tage", "30"))
				letzte, _ := strconv.ParseInt(betriebdb.Einstellung(ctx, db, "sicherung.letztes_voll", "0"), 10, 64)
				l, err := sicherung.Liste(ctx, db, Now())
				if err != nil {
					return nil, err
				}
				offen, _ := st.Offen(ctx, "BACKUP_ERINNERUNG")
				out := map[string]any{"empfaenger": sicherung.Kurz(empf), "empfaenger_gesetzt": empf != "",
					"erinnerung_tage": tage, "letztes_voll": letzte, "erinnerung_faellig": len(offen) > 0, "archive": l,
					"nextcloud":             betriebdb.Einstellung(ctx, db, sicherung.SchluesselNextcloud, "an") == "an",
					"nextcloud_installiert": nextcloud.Installiert(), "weitere": weitereKomponenten(),
					"mail": betriebdb.Einstellung(ctx, db, sicherung.SchluesselMail, "an") == "an", "mail_installiert": mail.Installiert()}
				js, _ := jobs()
				if j, err := js.Letzter(ctx, "sicherung-klein"); err == nil {
					j.Ergebnis = ""
					out["job"] = j
				}
				if j, err := js.Letzter(ctx, sicherung.VollJob); err == nil {
					j.Ergebnis = ""
					out["voll_job"] = j
				}
				return out, nil
			},
		},
		"sicherung.auswahl": {
			allowed: []string{"root", "fw-admin"},
			run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				// Jede Auswahl ist einzeln optional; leer bleibt unverändert.
				var a struct {
					Nextcloud string `json:"nextcloud,omitempty"`
					Mail      string `json:"mail,omitempty"`
				}
				if err := strictjson.Decode(raw, 64, &a); err != nil {
					return nil, err
				}
				if !sicherung.AuswahlWert(a.Nextcloud) || !sicherung.AuswahlWert(a.Mail) || a.Nextcloud+a.Mail == "" {
					return nil, errors.New("strictjson: Auswahl ungültig")
				}
				st, err := events()
				if err != nil {
					return nil, err
				}
				for _, w := range [][2]string{{sicherung.SchluesselNextcloud, a.Nextcloud}, {sicherung.SchluesselMail, a.Mail}} {
					if w[1] == "" {
						continue
					}
					if err := betriebdb.SetzeEinstellung(ctx, st.DB(), w[0], w[1], Now()); err != nil {
						return nil, err
					}
				}
				return nil, nil
			},
		},
		"sicherung.empfaenger": {
			allowed: []string{"root", "fw-admin"},
			run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				var a struct {
					Empfaenger string `json:"empfaenger"`
				}
				if err := strictjson.Decode(raw, 256, &a); err != nil {
					return nil, err
				}
				r, err := sicherung.ParseEmpfaenger(a.Empfaenger)
				if err != nil {
					return nil, errors.New("strictjson: kein age-Empfänger")
				}
				st, err := events()
				if err != nil {
					return nil, err
				}
				return map[string]string{"empfaenger": sicherung.Kurz(r.String())},
					betriebdb.SetzeEinstellung(ctx, st.DB(), "sicherung.empfaenger", r.String(), Now())
			},
		},
		"sicherung.erinnerung": {
			allowed: []string{"root", "fw-admin"},
			run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				var a struct {
					Tage int `json:"tage"`
				}
				if err := strictjson.Decode(raw, 64, &a); err != nil {
					return nil, err
				}
				if a.Tage < 7 || a.Tage > 90 {
					return nil, errors.New("strictjson: Frist 7 bis 90 Tage")
				}
				st, err := events()
				if err != nil {
					return nil, err
				}
				db := st.DB()
				// Neu bewerten beim nächsten Lauf des Ausführers.
				betriebdb.SetzeEinstellung(ctx, db, "sicherung.erinnert_tag", "", Now())
				return nil, betriebdb.SetzeEinstellung(ctx, db, "sicherung.erinnerung_tage", strconv.Itoa(a.Tage), Now())
			},
		},
		"sicherung.datei": {
			allowed: []string{"fw-admin"},
			run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				id, err := decodeID(raw)
				if err != nil {
					return nil, err
				}
				st, err := events()
				if err != nil {
					return nil, err
				}
				a, err := sicherung.Holen(ctx, st.DB(), id, Now())
				if err != nil {
					return nil, errors.New("strictjson: Archiv nicht verfügbar")
				}
				return a, nil
			},
		},
	}
	for k, v := range ops {
		operations[k] = v
	}
}
