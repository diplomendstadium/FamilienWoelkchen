package verwaltung

// Reputationsstatus in der Übersicht des Adminbereichs (SPEC.md 16.3): eine
// Zeile mit dem Stand der letzten täglichen Prüfung, bei Einträgen je Liste
// der Link zur Austragung, und „Jetzt prüfen“.

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/reputation"
)

type reputationListe struct {
	Quelle, Seit, Austragen string
}

type reputationAnzeige struct {
	Text, Klasse, Geprueft string
	Listen                 []reputationListe
	Laeuft                 bool
}

func (s *Server) reputationDaten(ctx context.Context) *reputationAnzeige {
	m, ok := s.brokerOK(ctx, "status.reputation", nil)
	if !ok {
		return nil
	}
	var roh struct {
		Ergebnisse []struct {
			reputation.Ergebnis
			Austragen string `json:"austragen"`
		} `json:"ergebnisse"`
		Text string   `json:"text"`
		Job  *job.Job `json:"job"`
	}
	b, _ := json.Marshal(m)
	if json.Unmarshal(b, &roh) != nil {
		return nil
	}
	a := &reputationAnzeige{Text: roh.Text, Klasse: "gut"}
	var es []reputation.Ergebnis
	for _, e := range roh.Ergebnisse {
		es = append(es, e.Ergebnis)
		if e.Zustand == reputation.Gelistet {
			a.Listen = append(a.Listen, reputationListe{Quelle: e.Quelle, Seit: zeit(time.Unix(e.Seit, 0)), Austragen: e.Austragen})
		}
		a.Geprueft = zeit(time.Unix(e.Geprueft, 0))
	}
	z := reputation.Zusammenfassen(es)
	switch {
	case z.Gelistet > 0:
		a.Klasse = "schlecht"
	case z.Unbekannt > 0 || len(es) == 0:
		a.Klasse = "warn"
	}
	if j := roh.Job; j != nil && (j.Zustand == job.Queued || j.Zustand == job.Running) {
		a.Laeuft = true
	}
	return a
}

func (s *Server) reputationStarten(w http.ResponseWriter, r *http.Request) {
	ss, _, ok := s.adminPost(w, r)
	if !ok {
		return
	}
	if _, ok := s.brokerOK(r.Context(), "job.starten", map[string]string{"art": "reputation"}); !ok {
		ss.Hinweis = "Die Reputationsprüfung konnte nicht gestartet werden: Der Systembroker ist nicht erreichbar."
	} else {
		ss.Hinweis = "Die Reputationsprüfung läuft; das Ergebnis steht in etwa einer Minute hier."
	}
	redirect(w, r, "/")
}
