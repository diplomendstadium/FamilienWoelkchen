package verwaltung

// Komponenten trotz zu wenig Platz für den Plattenplan wählen (SPEC.md
// 3.3.1, Entscheidung v2.1): Reicht der Platz nicht für den Plan, zeigen die
// Seiten von Etherpad, Tor-Freigaben und XMPP eine ausführliche Warnung. Die
// Wahl verlangt dann das Häkchen „trotz“ und eine frische Bestätigung; der
// Broker prüft die Lage selbst noch einmal. Unter der harten Untergrenze
// (Sicherheitsreserve) gibt es keine Wahl.

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
)

// platzAnzeige ist die Platzlage für eine Wahl (nil: kein neues Volume
// nötig oder Lage unbekannt; dann gilt die normale Wahl, und der Auftrag
// prüft selbst).
type platzAnzeige struct {
	PlanOK, HartOK          bool
	Frei, Plan, Hart, Fehlt string
	Volume                  string
	Folgen                  []string
}

func (s *Server) platzlage(ctx context.Context, id string) *platzAnzeige {
	bctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	r, err := s.cfg.Broker(bctx, "komponente.platz", map[string]string{"id": id})
	if err != nil || !r.OK {
		return nil
	}
	var roh struct {
		Vorhanden bool   `json:"vorhanden"`
		Volume    uint64 `json:"volume"`
		Frei      uint64 `json:"frei"`
		Plan      uint64 `json:"plan"`
		Hart      uint64 `json:"hart"`
		Fehlt     uint64 `json:"fehlt"`
		PlanOK    bool   `json:"plan_ok"`
		HartOK    bool   `json:"hart_ok"`
	}
	if b, _ := json.Marshal(r.Daten); json.Unmarshal(b, &roh) != nil || roh.Vorhanden || roh.Plan == 0 {
		return nil
	}
	return &platzAnzeige{PlanOK: roh.PlanOK, HartOK: roh.HartOK, Frei: bedarf.GBText(roh.Frei), Plan: bedarf.GBText(roh.Plan),
		Hart: bedarf.GBText(roh.Hart), Fehlt: bedarf.GBText(roh.Fehlt), Volume: bedarf.GBText(roh.Volume), Folgen: bedarf.Folgen()}
}

// waehlenTrotzPlatz behandelt das Absenden einer Wahl, wenn der Platz nicht
// für den Plan reicht. Es meldet, ob die Anfrage damit erledigt ist (dann
// hat es weitergeleitet); sonst gilt die normale Wahl.
func (s *Server) waehlenTrotzPlatz(w http.ResponseWriter, r *http.Request, ss *Sitzung, id, trotz, zurueck string) bool {
	p := s.platzlage(r.Context(), id)
	if p == nil || p.PlanOK {
		return false
	}
	switch {
	case !p.HartOK:
		ss.Hinweis = "Nicht möglich: Auch trotz Warnung muss die Sicherheitsreserve frei bleiben. Bitte zuerst die Festplatte beim Serveranbieter vergrößern."
	case trotz != "ja":
		ss.Hinweis = "Der Platz reicht nicht für den Plattenplan. Bitte die Warnung lesen und das Häkchen setzen, um trotzdem zu wählen."
	case !s.frisch(ss):
		ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach erneut wählen."
		s.zurBestaetigung(w, r, ss)
		return true
	default:
		if _, ok := s.brokerOK(r.Context(), "komponente.waehlen_trotz_platz", map[string]string{"id": id}); !ok {
			ss.Hinweis = "Die Wahl konnte nicht gestartet werden, etwa weil gerade ein anderer Auftrag läuft oder sich der Platz geändert hat. Bitte die Seite neu laden."
		} else {
			ss.Hinweis = "Die Wahl läuft trotz zu wenig Platz für den Plattenplan. Der Adminbereich zeigt „Plattenplan unterschritten“, bis wieder genug Platz frei ist."
		}
	}
	redirect(w, r, zurueck)
	return true
}
