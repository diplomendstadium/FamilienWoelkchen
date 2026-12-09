package verwaltung

// Ausgang über VPN-Anbieter (SPEC.md 12.5): Seite /anbieter der
// VPN-Oberfläche mit bis zu vpn.MaxAnbieter Verbindungen. Die Konfiguration
// prüft und speichert allein der WireGuard-Adapter; die Oberfläche reicht den
// Text nur durch und zeigt nie einen Schlüssel an. Sobald eine Verbindung
// hinterlegt ist, verlangt jede Änderung eine frische Bestätigung: Sie lenkt
// den Verkehr von Geräten um.

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/vpn"
)

// anbieterKarte ist eine Verbindung mit aufbereiteten Angaben.
type anbieterKarte struct {
	A                 vpn.AnbieterAnsicht
	Zustand, Klasse   string
	Handshake         string
	Gespeichert       string
	Empfangen, Gesend string
}

type vpnAnbieterDaten struct {
	Fehler, LadeFehler string
	Liste              []anbieterKarte
	Max                int
	Voll               bool
	// Geraete ist die Zahl aktiver Geräte im Modus „über VPN-Anbieter“.
	Geraete    int
	Frisch     bool
	ServerIPv6 bool
}

// anbieterZustand fasst den Zustand einer Verbindung in einem Satz.
func (s *Server) anbieterZustand(a vpn.AnbieterAnsicht) (string, string) {
	now := s.cfg.Now()
	switch {
	case !a.Frei:
		return "gesperrt: Weg über diese Verbindung nicht nachgewiesen", "schlecht"
	case a.Gestoert && a.Handshake == 0:
		return "noch kein Handshake mit dem Anbieter; Geräte nutzen eine andere Verbindung", "warn"
	case a.Gestoert:
		return "seit " + alterText(now, a.Handshake) + " ohne Handshake; Geräte nutzen eine andere Verbindung", "warn"
	case a.Handshake == 0:
		return "noch kein Handshake mit dem Anbieter", "warn"
	case now.Sub(time.Unix(a.Handshake, 0)) > vpn.AnbieterWarnenAb:
		return "seit " + alterText(now, a.Handshake) + " ohne Handshake", "warn"
	}
	return "verbunden", "gut"
}

func (s *Server) zeigeAnbieter(w http.ResponseWriter, r *http.Request, ss *Sitzung, d vpnAnbieterDaten, status int) {
	var u vpn.Uebersicht
	d.Max = vpn.MaxAnbieter
	if err := s.lokal(r.Context(), vpn.Socket, "status", nil, &u); err != nil {
		d.Fehler = nichtErreichbar
	} else {
		d.LadeFehler, d.ServerIPv6 = u.AnbieterFehler, u.IPv6Ausgang
		for _, a := range u.Anbieter {
			k := anbieterKarte{A: a, Handshake: alterText(s.cfg.Now(), a.Handshake), Gespeichert: datum(a.Gespeichert),
				Empfangen: bytesText(a.RX), Gesend: bytesText(a.TX)}
			k.Zustand, k.Klasse = s.anbieterZustand(a)
			d.Liste = append(d.Liste, k)
		}
		var geraete []vpn.GeraetAnsicht
		if s.lokal(r.Context(), vpn.Socket, "geraete", nil, &geraete) == nil {
			for _, g := range geraete {
				if g.Modus == vpn.ModusAnbieter && g.Status == vpn.StatusAktiv {
					d.Geraete++
				}
			}
		}
	}
	d.Voll = len(d.Liste) >= vpn.MaxAnbieter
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
	ss, f, ok := s.vpnPost(w, r, "aktion", "konfig", "verstanden", "nr")
	if !ok {
		return
	}
	var u vpn.Uebersicht
	if err := s.lokal(r.Context(), vpn.Socket, "status", nil, &u); err != nil {
		ss.Hinweis = nichtErreichbar
		redirect(w, r, "/anbieter")
		return
	}
	vorhanden := len(u.Anbieter) > 0 || u.AnbieterFehler != ""
	if vorhanden && !s.frisch(ss) {
		ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach die Änderung an den Anbieter-Verbindungen erneut auslösen."
		redirect(w, r, "/bestaetigen")
		return
	}
	nr := 0
	if t := f["nr"]; t != "" {
		n, err := strconv.Atoi(t)
		if err != nil || n < 1 || n > vpn.MaxAnbieter {
			s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
			return
		}
		nr = n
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
		args := map[string]any{"konfig": konfig}
		if nr != 0 {
			args["nr"] = nr
		}
		var l []vpn.AnbieterAnsicht
		if err := s.lokal(r.Context(), vpn.Socket, "anbieter.speichern", args, &l); err != nil {
			// Der eingefügte Text enthält den privaten Schlüssel; er wird
			// nicht ins Formular zurückgeschrieben.
			s.zeigeAnbieter(w, r, ss, vpnAnbieterDaten{Fehler: fachText(err, nichtErreichbar) + " Bitte den Text korrigiert erneut einfügen."}, http.StatusOK)
			return
		}
		switch {
		case nr != 0:
			ss.Hinweis = "Verbindung " + strconv.Itoa(nr) + " ist ersetzt. Bestehende Verbindungen ihrer Geräte wurden getrennt; Apps verbinden sich neu."
		case len(l) == 1:
			ss.Hinweis = "Die Verbindung zum VPN-Anbieter ist hinterlegt. Geräte stellst du auf ihrer Geräteseite auf „über VPN-Anbieter“ um."
		default:
			ss.Hinweis = "Die Verbindung ist hinterlegt. Geräte im Modus „über VPN-Anbieter“ erhalten sie beim nächsten Wechsel zufällig mit; jetzt sind es " + strconv.Itoa(len(l)) + " Verbindungen."
		}
	case "entfernen":
		if nr == 0 {
			s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
			return
		}
		if f["verstanden"] != "ja" {
			ss.Hinweis = "Bitte bestätigen, was das Entfernen für die Geräte dieser Verbindung bedeutet."
			redirect(w, r, "/anbieter")
			return
		}
		if err := s.lokal(r.Context(), vpn.Socket, "anbieter.entfernen", map[string]int{"nr": nr}, nil); err != nil {
			ss.Hinweis = fachText(err, nichtErreichbar)
		} else if len(u.Anbieter) > 1 {
			ss.Hinweis = "Verbindung " + strconv.Itoa(nr) + " ist entfernt. Ihre Geräte nutzen jetzt eine der übrigen Verbindungen."
		} else {
			ss.Hinweis = "Die Verbindung ist entfernt. Geräte im Modus „über VPN-Anbieter“ sind gesperrt, bis wieder eine Verbindung steht oder du sie auf normal umstellst."
		}
	default:
		s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
		return
	}
	redirect(w, r, "/anbieter")
}
