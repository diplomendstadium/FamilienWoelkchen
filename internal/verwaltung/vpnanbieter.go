package verwaltung

// Ausgang über einen VPN-Anbieter (SPEC.md 12.5): Seite /anbieter der
// VPN-Oberfläche. Die Konfiguration prüft und speichert allein der
// WireGuard-Adapter; die Oberfläche reicht den Text nur durch und zeigt nie
// einen Schlüssel an. Ersetzen und Entfernen verlangen eine frische
// Bestätigung.

import (
	"net/http"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/vpn"
)

type vpnAnbieterDaten struct {
	Fehler, LadeFehler string
	A                  *vpn.AnbieterAnsicht
	Zustand, Klasse    string
	Handshake          string
	Gespeichert        string
	Empfangen, Gesend  string
	Geraete            int
	Frisch             bool
	ServerIPv6         bool
}

// anbieterZustand fasst den Zustand der Verbindung in einem Satz.
func (s *Server) anbieterZustand(a *vpn.AnbieterAnsicht) (string, string) {
	now := s.cfg.Now()
	switch {
	case !a.Frei:
		return "gesperrt: Weg über den Anbieter nicht nachgewiesen", "schlecht"
	case a.Handshake == 0:
		return "noch kein Handshake mit dem Anbieter", "warn"
	case now.Sub(time.Unix(a.Handshake, 0)) > vpn.AnbieterWarnenAb:
		return "seit " + alterText(now, a.Handshake) + " ohne Handshake", "warn"
	}
	return "verbunden", "gut"
}

func (s *Server) zeigeAnbieter(w http.ResponseWriter, r *http.Request, ss *Sitzung, d vpnAnbieterDaten, status int) {
	var u vpn.Uebersicht
	if err := s.lokal(r.Context(), vpn.Socket, "status", nil, &u); err != nil {
		d.Fehler = nichtErreichbar
	} else {
		d.A, d.LadeFehler, d.ServerIPv6 = u.Anbieter, u.AnbieterFehler, u.IPv6Ausgang
		var geraete []vpn.GeraetAnsicht
		if s.lokal(r.Context(), vpn.Socket, "geraete", nil, &geraete) == nil {
			for _, g := range geraete {
				if g.Modus == vpn.ModusAnbieter && g.Status == vpn.StatusAktiv {
					d.Geraete++
				}
			}
		}
	}
	if a := d.A; a != nil {
		d.Zustand, d.Klasse = s.anbieterZustand(a)
		d.Handshake = alterText(s.cfg.Now(), a.Handshake)
		d.Gespeichert = datum(a.Gespeichert)
		d.Empfangen, d.Gesend = bytesText(a.RX), bytesText(a.TX)
	}
	d.Frisch = s.frisch(ss)
	s.render(w, status, "vpn_anbieter", "VPN-Anbieter", ss, "", d)
}

func (s *Server) vpnAnbieter(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.vpnVoll(w, r)
	if !ok {
		return
	}
	s.zeigeAnbieter(w, r, ss, vpnAnbieterDaten{}, http.StatusOK)
}

func (s *Server) vpnAnbieterAktion(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.vpnPost(w, r, "aktion", "konfig", "verstanden")
	if !ok {
		return
	}
	var u vpn.Uebersicht
	if err := s.lokal(r.Context(), vpn.Socket, "status", nil, &u); err != nil {
		ss.Hinweis = nichtErreichbar
		redirect(w, r, "/anbieter")
		return
	}
	vorhanden := u.Anbieter != nil || u.AnbieterFehler != ""
	if vorhanden && !s.frisch(ss) {
		ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach die Verbindung erneut ersetzen oder entfernen."
		redirect(w, r, "/bestaetigen")
		return
	}
	switch f["aktion"] {
	case "speichern":
		konfig := f["konfig"]
		if strings.TrimSpace(konfig) == "" {
			s.zeigeAnbieter(w, r, ss, vpnAnbieterDaten{Fehler: "Bitte die WireGuard-Konfiguration des Anbieters einfügen."}, http.StatusOK)
			return
		}
		if len(konfig) > vpn.MaxAnbieterText {
			s.zeigeAnbieter(w, r, ss, vpnAnbieterDaten{Fehler: "Der Text ist zu lang; erwartet wird eine einzelne WireGuard-Konfiguration."}, http.StatusOK)
			return
		}
		if err := s.lokal(r.Context(), vpn.Socket, "anbieter.speichern", map[string]string{"konfig": konfig}, nil); err != nil {
			// Der eingefügte Text enthält den privaten Schlüssel; er wird
			// nicht ins Formular zurückgeschrieben.
			s.zeigeAnbieter(w, r, ss, vpnAnbieterDaten{Fehler: fachText(err, nichtErreichbar) + " Bitte den Text korrigiert erneut einfügen."}, http.StatusOK)
			return
		}
		ss.Hinweis = "Die Verbindung zum VPN-Anbieter ist hinterlegt. Geräte stellst du auf ihrer Geräteseite auf „über VPN-Anbieter“ um."
		if vorhanden {
			ss.Hinweis = "Die Verbindung zum VPN-Anbieter ist ersetzt. Bestehende Verbindungen der Anbieter-Geräte wurden getrennt; Apps verbinden sich neu."
		}
	case "entfernen":
		if !vorhanden {
			redirect(w, r, "/anbieter")
			return
		}
		if f["verstanden"] != "ja" {
			ss.Hinweis = "Bitte bestätigen, dass Anbieter-Geräte danach gesperrt sind."
			redirect(w, r, "/anbieter")
			return
		}
		if err := s.lokal(r.Context(), vpn.Socket, "anbieter.entfernen", nil, nil); err != nil {
			ss.Hinweis = fachText(err, nichtErreichbar)
		} else {
			ss.Hinweis = "Die Verbindung ist entfernt. Geräte im Modus „über VPN-Anbieter“ sind gesperrt, bis wieder eine Verbindung steht oder du sie auf normal umstellst."
		}
	default:
		s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
		return
	}
	redirect(w, r, "/anbieter")
}
