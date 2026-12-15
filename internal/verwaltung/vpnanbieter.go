package verwaltung

// VPN-Ausgangs-Mixer (SPEC.md 12.5): Seite /mixer der
// VPN-Oberfläche mit bis zu vpn.MaxAnbieter Verbindungen. Die Konfiguration
// prüft und speichert allein der WireGuard-Adapter; die Oberfläche reicht den
// Text nur durch und zeigt nie einen Schlüssel an. Sobald eine Verbindung
// hinterlegt ist, verlangt jede Änderung eine frische Bestätigung: Sie lenkt
// den Verkehr von Geräten um.

import (
	"net/http"
	"sort"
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
	// Speedtests (SPEC.md 12.5): Mittel der letzten sieben Tage, letzte
	// Messung.
	Mittel7, Letzte string
}

type vpnAnbieterDaten struct {
	Fehler, LadeFehler string
	Liste              []anbieterKarte
	Max                int
	Voll               bool
	// Geraete ist die Zahl aktiver Geräte im Modus „über den Ausgangs-Mixer“.
	Geraete    int
	Frisch     bool
	ServerIPv6 bool
	// Speedtests: aktiv ab vpn.SpeedtestAb gesunden Verbindungen; nächste
	// Runde als Uhrzeit.
	SpeedAktiv    bool
	SpeedNaechste string
	SpeedAb       int
	SpeedSchnell  int
}

// mbpsText zeigt eine Datenrate in Mbit/s mit einer Nachkommastelle.
func mbpsText(x float64) string {
	return strings.Replace(strconv.FormatFloat(x, 'f', 1, 64), ".", ",", 1) + " Mbit/s"
}

// speedTexte fasst die Messungen einer Verbindung für die Karte.
func (s *Server) speedTexte(a vpn.SpeedAnsicht) (mittel, letzte string) {
	switch {
	case a.Messungen7 == 0 && a.Fehlgeschlagen == 0:
		mittel = "noch keine Messung"
	case a.Messungen7 == 0:
		mittel = "keine gelungene Messung"
	default:
		mittel = mbpsText(a.Mittel7) + " aus " + strconv.Itoa(a.Messungen7) + " Messungen"
	}
	if a.Fehlgeschlagen > 0 {
		mittel += "; " + strconv.Itoa(a.Fehlgeschlagen) + " gescheitert"
	}
	if a.LetzteZeit > 0 {
		if a.LetzteOK {
			letzte = mbpsText(a.LetzteMbps) + ", " + alterText(s.cfg.Now(), a.LetzteZeit)
		} else {
			letzte = "gescheitert, " + alterText(s.cfg.Now(), a.LetzteZeit)
		}
	}
	return mittel, letzte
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
		d.SpeedAktiv = u.Speedtest.Aktiv
		if u.Speedtest.Naechste > 0 {
			d.SpeedNaechste = zeit(time.Unix(u.Speedtest.Naechste, 0)) + " Uhr"
		}
		for _, a := range u.Anbieter {
			k := anbieterKarte{A: a, Handshake: alterText(s.cfg.Now(), a.Handshake), Gespeichert: datum(a.Gespeichert),
				Empfangen: bytesText(a.RX), Gesend: bytesText(a.TX)}
			k.Zustand, k.Klasse = s.anbieterZustand(a)
			k.Mittel7, k.Letzte = s.speedTexte(a.Speed)
			d.Liste = append(d.Liste, k)
		}
		sortiereNachTempo(d.Liste)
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
	d.SpeedAb, d.SpeedSchnell = vpn.SpeedtestAb, vpn.SpeedtestSchnellMbps
	s.render(w, status, "vpn_anbieter", "VPN-Ausgangs-Mixer", ss, "", d)
}

func (s *Server) vpnAnbieter(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.vpnVoll(w, r)
	if !ok {
		return
	}
	s.zeigeAnbieter(w, r, ss, vpnAnbieterDaten{}, http.StatusOK)
}

func (s *Server) vpnAnbieterAktion(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.vpnPost(w, r, "aktion", "konfig", "verstanden", "nr", "name")
	if !ok {
		return
	}
	// Ein Name lenkt keinen Verkehr um und braucht keine frische Bestätigung.
	if f["aktion"] == "benennen" {
		n, err := strconv.Atoi(f["nr"])
		if err != nil || n < 1 || n > vpn.MaxAnbieter {
			s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
			return
		}
		if err := s.lokal(r.Context(), vpn.Socket, "anbieter.benennen", map[string]any{"nr": n, "name": f["name"]}, nil); err != nil {
			ss.Hinweis = fachText(err, nichtErreichbar)
		} else {
			ss.Hinweis = "Der Name von Verbindung " + strconv.Itoa(n) + " ist gespeichert."
		}
		redirect(w, r, "/mixer")
		return
	}
	var u vpn.Uebersicht
	if err := s.lokal(r.Context(), vpn.Socket, "status", nil, &u); err != nil {
		ss.Hinweis = nichtErreichbar
		redirect(w, r, "/mixer")
		return
	}
	vorhanden := len(u.Anbieter) > 0 || u.AnbieterFehler != ""
	if vorhanden && !s.frisch(ss) {
		ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach die Änderung an den Ausgangsverbindungen erneut auslösen."
		s.zurBestaetigung(w, r, ss)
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
		args := map[string]any{"konfig": konfig, "name": f["name"]}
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
			ss.Hinweis = "Die erste Ausgangsverbindung des Mixers ist hinterlegt. Geräte stellst du auf ihrer Geräteseite auf „über den Ausgangs-Mixer“ um."
		default:
			ss.Hinweis = "Die Verbindung ist hinterlegt. Geräte im Modus „über den Ausgangs-Mixer“ erhalten sie beim nächsten Wechsel zufällig mit; jetzt sind es " + strconv.Itoa(len(l)) + " Verbindungen."
		}
	case "entfernen":
		if nr == 0 {
			s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
			return
		}
		if f["verstanden"] != "ja" {
			ss.Hinweis = "Bitte bestätigen, was das Entfernen für die Geräte dieser Verbindung bedeutet."
			redirect(w, r, "/mixer")
			return
		}
		if err := s.lokal(r.Context(), vpn.Socket, "anbieter.entfernen", map[string]int{"nr": nr}, nil); err != nil {
			ss.Hinweis = fachText(err, nichtErreichbar)
		} else if len(u.Anbieter) > 1 {
			ss.Hinweis = "Verbindung " + strconv.Itoa(nr) + " ist entfernt. Ihre Geräte nutzen jetzt eine der übrigen Verbindungen."
		} else {
			ss.Hinweis = "Die Verbindung ist entfernt. Geräte im Modus „über den Ausgangs-Mixer“ sind gesperrt, bis wieder eine Verbindung steht oder du sie auf normal umstellst."
		}
	default:
		s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
		return
	}
	redirect(w, r, "/mixer")
}

// sortiereNachTempo ordnet die Karten nach der mittleren Geschwindigkeit der
// letzten sieben Tage, schnellste zuerst (SPEC.md 12.5); Verbindungen ohne
// gelungene Messung folgen, untereinander nach Nummer.
func sortiereNachTempo(l []anbieterKarte) {
	sort.SliceStable(l, func(i, j int) bool {
		a, b := l[i].A.Speed, l[j].A.Speed
		switch {
		case a.Messungen7 > 0 && b.Messungen7 == 0:
			return true
		case a.Messungen7 == 0 && b.Messungen7 > 0:
			return false
		case a.Messungen7 > 0 && a.Mittel7 != b.Mittel7:
			return a.Mittel7 > b.Mittel7
		}
		return l[i].A.Nr < l[j].A.Nr
	})
}
