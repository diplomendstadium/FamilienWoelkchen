package verwaltung

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// Tor-Modus im Adminbereich (S7, SPEC.md 3.3.1, 14): Zustand und Wahl über
// den Broker. Das Abwählen sperrt alle Geräte im Tor-Modus und verlangt
// deshalb Häkchen und frische Bestätigung; das Wiederwählen nicht.

type torWahl struct {
	Gewaehlt                          bool
	Dienst                            string
	Klasse                            string
	PfadBekannt, PfadOK, PfadGeprueft bool
}

// torKarte holt den Zustand für die Übersicht (nil ohne Broker).
func (s *Server) torKarte(ctx context.Context) *torWahl {
	r, err := s.cfg.Broker(ctx, "tor.status", nil)
	if err != nil || !r.OK {
		return nil
	}
	var st struct {
		Gewaehlt bool   `json:"gewaehlt"`
		Dienst   string `json:"dienst"`
		Pfad     *struct {
			Erreichbar bool `json:"erreichbar"`
			Geprueft   bool `json:"geprueft"`
		} `json:"pfad"`
	}
	b, err := json.Marshal(r.Daten)
	if err != nil || json.Unmarshal(b, &st) != nil {
		return nil
	}
	t := &torWahl{Gewaehlt: st.Gewaehlt}
	t.Dienst, t.Klasse = zustandText(st.Dienst)
	if st.Pfad != nil {
		t.PfadBekannt, t.PfadOK, t.PfadGeprueft = true, st.Pfad.Erreichbar, st.Pfad.Geprueft
	}
	return t
}

func (s *Server) torWaehlen(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "aktiv", "verstanden")
	if !ok {
		return
	}
	aktiv := f["aktiv"] == "ja"
	if !aktiv && f["aktiv"] != "nein" {
		s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
		return
	}
	if !aktiv {
		if f["verstanden"] != "ja" {
			ss.Hinweis = "Bitte bestätigen, dass Geräte im Tor-Modus gesperrt werden."
			redirect(w, r, "/")
			return
		}
		if !s.frisch(ss) {
			ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach das Abwählen erneut auslösen."
			redirect(w, r, "/bestaetigen")
			return
		}
	}
	// Starten oder Stoppen von Tor und der Abgleich der Geräte dauern einige
	// Sekunden; die Grenze bleibt unter der WriteTimeout des Servers.
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	res, err := s.cfg.Broker(ctx, "tor.waehlen", map[string]bool{"aktiv": aktiv})
	switch {
	case err != nil || !res.OK:
		ss.Hinweis = "Die Wahl ließ sich nicht vollständig ändern. Geräte im Tor-Modus sind dabei nie direkt ins Internet gelangt; bitte den Zustand unten prüfen und erneut versuchen."
	case aktiv:
		ss.Hinweis = "Der Tor-Modus ist wieder gewählt. Tor baut seine Verbindungen auf; Geräte im Tor-Modus erreichen das Internet nach etwa einer Minute wieder."
	default:
		ss.Hinweis = "Der Tor-Modus ist abgewählt und Tor gestoppt. Geräte im Tor-Modus bleiben gesperrt, bis sie in der VPN-Verwaltung auf normal umgestellt werden."
	}
	redirect(w, r, "/")
}
