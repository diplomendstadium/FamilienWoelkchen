package broker

// Operationen der Sicherung (S3, SPEC.md 17, 21.2).

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/dnsfilter"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/etherpad"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/gps"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lernen"
	lernensicherung "github.com/diplomendstadium/FamilienWoelkchen/internal/lernen/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tor"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/vpn"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/xmpp"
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
	if lernen.Gewaehlt() {
		out = append(out, lernensicherung.Adapter{}.Titel())
	}
	if xmpp.LiesWahl(XMPPWahlPfad) {
		out = append(out, xmpp.SicherungAdapter{}.Titel())
	}
	if gps.Installiert() {
		out = append(out, gps.SicherungAdapter{}.Titel())
	}
	return out
}

// neuinstallation nennt die Optionen, mit denen der Installer auf einem
// frischen Server dieselbe Auswahl einrichtet (leer: unbekannt).
func neuinstallation() string {
	is := leseInstallStand().Eingaben
	if is.Domain == "" {
		return ""
	}
	v6 := "nein"
	if is.UseIPv6 {
		v6 = "ja"
	}
	wahl := map[string]bool{"nextcloud": nextcloud.Installiert(), "etherpad": etherpad.Installiert(), "lernspiele": lernen.Gewaehlt(),
		"dnsfilter": is.DNSFilter, "tor": tor.Gewaehlt(), tordateien.KomponentenID: tordateien.LiesWahl(TorDateienWahlPfad),
		xmpp.KomponentenID: xmpp.LiesWahl(XMPPWahlPfad), gps.KomponentenID: gps.Installiert()}
	var ids []string
	for _, k := range bedarf.Komponenten {
		if wahl[k.ID] {
			ids = append(ids, k.ID)
		}
	}
	liste := strings.Join(ids, ",")
	if liste == "" {
		liste = "keine"
	}
	return "--domain " + is.Domain + " --ipv6 " + v6 + " --komponenten " + liste
}

// archivDir ist im Test ersetzbar.
var archivDir = sicherung.ArchivDir

// geprueft liefert die letzte bestandene Archivprüfung als JSON oder null.
func geprueft(ctx context.Context, db *sql.DB) string {
	var g sicherung.Geprueft
	if json.Unmarshal([]byte(betriebdb.Einstellung(ctx, db, sicherung.SchluesselGeprueft, "")), &g) != nil || g.Zeit == 0 {
		return "null"
	}
	b, _ := json.Marshal(g)
	return string(b)
}

func init() {
	adminJobs["sicherung-klein"] = true
	adminJobs[sicherung.UmzugEndeJob] = true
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
				l, err := sicherung.Liste(ctx, db, archivDir, Now())
				if err != nil {
					return nil, err
				}
				offen, _ := st.Offen(ctx, "BACKUP_ERINNERUNG")
				out := map[string]any{"empfaenger": empf, "empfaenger_gesetzt": empf != "",
					"erinnerung_tage": tage, "letztes_voll": letzte, "geprueft": json.RawMessage(geprueft(ctx, db)), "erinnerung_faellig": len(offen) > 0, "archive": l,
					"nextcloud":             betriebdb.Einstellung(ctx, db, sicherung.SchluesselNextcloud, "an") == "an",
					"nextcloud_installiert": nextcloud.Installiert(), "weitere": weitereKomponenten(),
					"mail": betriebdb.Einstellung(ctx, db, sicherung.SchluesselMail, "an") == "an", "mail_installiert": mail.Installiert()}
				out["neuinstallation"] = neuinstallation()
				if u, offen := sicherung.LeseUmzug(); offen {
					out["umzug"] = u
				}
				js, _ := jobs()
				if j, err := js.Letzter(ctx, sicherung.UmzugEndeJob); err == nil {
					j.Ergebnis = ""
					out["umzug_ende"] = j
				}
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
				a, err := sicherung.Holen(ctx, st.DB(), archivDir, id, Now())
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
