package broker

// Start des Vollbackups (SPEC.md 17.2): Der Broker legt den exklusiven Job
// an (kein gleichzeitiges Update, keine zweite Sicherung), schreibt den
// Auftrag mit dem Prüfwert eines Einmaltokens und startet den Root-Dienst.
// Das Token bekommt nur die Verwaltung; es steht in keiner URL.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/betriebdb"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sicherung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/strictjson"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/sysx"
)

// StarteVoll startet den Dienst (Tests ersetzen es).
var StarteVoll = func(ctx context.Context) error {
	r, err := sysx.Run(ctx, sysx.Cmd{Prog: "systemctl", Args: []string{"start", "--no-block", sicherung.VollUnit}, Timeout: 10 * time.Second})
	if err == nil && r.ExitCode != 0 {
		err = errors.New("systemctl start fehlgeschlagen")
	}
	return err
}

// vollAuftragPfad ist im Test ersetzbar.
var vollAuftragPfad = sicherung.VollAuftrag

// vollbackupGesperrt: Dovecot ist während eines Vollbackups absichtlich
// gestoppt, im Umzugsmodus alle Dienste mit Nutzerdaten.
func vollbackupGesperrt(u string) bool {
	if sicherung.UmzugHaelt(u) {
		return true
	}
	sp, ok := sicherung.LeseSperre(sicherung.VollSperre)
	return ok && (sp.Mail && u == "dovecot.service" || sp.Umzug && slices.Contains(sicherung.UmzugUnits, u))
}

func init() {
	operations["sicherung.voll.starten"] = operation{
		allowed: []string{"fw-admin"},
		run: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a struct {
				Nextcloud bool `json:"nextcloud"`
				Mail      bool `json:"mail"`
				Umzug     bool `json:"umzug,omitempty"`
			}
			if err := strictjson.Decode(raw, 128, &a); err != nil {
				return nil, err
			}
			st, err := events()
			if err != nil {
				return nil, err
			}
			if _, err := sicherung.ParseEmpfaenger(betriebdb.Einstellung(ctx, st.DB(), "sicherung.empfaenger", "")); err != nil {
				return map[string]any{"fehler": "SICHERUNG_KEIN_EMPFAENGER"}, nil
			}
			js, err := jobs()
			if err != nil {
				return nil, err
			}
			id, err := js.Anlegen(ctx, sicherung.VollJob, herkunft[callerFrom(ctx)])
			if errors.Is(err, job.ErrBelegt) {
				return map[string]any{"fehler": "SICHERUNG_VOLL_BELEGT"}, nil
			}
			if err != nil {
				return nil, err
			}
			tb := make([]byte, 32)
			if _, err := rand.Read(tb); err != nil {
				js.Abschluss(ctx, id, job.Failed, "SICHERUNG_VOLL_START", "")
				return nil, err
			}
			token := hex.EncodeToString(tb)
			b, _ := json.Marshal(sicherung.VollAuftragDaten{Job: id, TokenSHA256: sicherung.TokenHash(token),
				// Für einen Umzug gehört alles hinein.
				Nextcloud: a.Nextcloud || a.Umzug, Mail: a.Mail || a.Umzug, Umzug: a.Umzug, Erstellt: Now().Unix()})
			if err := os.WriteFile(vollAuftragPfad, b, 0o600); err != nil {
				js.Abschluss(ctx, id, job.Failed, "SICHERUNG_VOLL_START", "")
				return nil, err
			}
			if err := StarteVoll(ctx); err != nil {
				os.Remove(vollAuftragPfad)
				js.Abschluss(ctx, id, job.Failed, "SICHERUNG_VOLL_START", "")
				return nil, err
			}
			return map[string]any{"token": token, "job": id}, nil
		},
	}
}
