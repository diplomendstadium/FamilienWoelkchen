package verwaltung

// Adminseite „Etherpad“ (SPEC.md 11.3, 11.4): Zahl der Pads, Topliste der
// letzten vier Wochen, Suche nach exaktem Namen oder Link, Sperren, Entsperren und
// endgültiges Löschen mit frischer Bestätigung. Eine Liste aller Pads gibt es
// bewusst nicht.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/etherpad"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
)

type epTop struct {
	Name, Link string
	Aufrufe    int
}

type epTreffer struct {
	Name, Link                string
	Angelegt, Zuletzt, Ablauf string
	Gesperrt                  bool
	GesperrtSeit              string
}

type etherpadDaten struct {
	BrokerFehler, Installiert, NichtErreichbar bool
	Adresse                                    string
	Pads, Grenze, Gesperrt, Verbindungen       int
	Zeitraum                                   string
	Top                                        []epTop
	SchutzText, SchutzKlasse                   string
	VolumeText, VolumeKlasse                   string
	Suche                                      string
	SucheFehler                                string
	Treffer                                    *epTreffer
	NichtGefunden                              bool
	// Anwahl ist der letzte Auftrag „Etherpad wieder wählen“; Domain für den Hinweis.
	Anwahl auftragAnzeige
	// Platz ist die Platzlage für die Wahl (nil: passt oder unbekannt),
	// Bedarf der Eintrag im Komponentenregister.
	Platz  *platzAnzeige
	Bedarf bedarf.Komponente
	// Speicher: Größe, größte Vergrößerung (Bytes, Attribut, Text) und der
	// letzte Auftrag „Speicher vergrößern“.
	Groesse            string
	VMax               uint64
	VMaxAttr, VMaxText string
	Speicherauftrag    auftragAnzeige
	Domain             string
}

func monatText(m string) string {
	t, err := time.Parse("2006-01", m)
	if err != nil {
		return m
	}
	namen := []string{"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"}
	return fmt.Sprintf("%s %d", namen[t.Month()-1], t.Year())
}

// kalendertagText zeigt einen Kalendertag JJJJ-MM-TT als TT.MM.JJJJ.
func kalendertagText(t string) string {
	d, err := time.Parse("2006-01-02", t)
	if err != nil {
		return t
	}
	return d.Format("02.01.2006")
}

func msDatum(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return datum(ms / 1000)
}

func (s *Server) padLink(name string) string {
	return "https://pad." + s.cfg.Domain + "/p/" + url.PathEscape(name)
}

func (s *Server) etherpadDaten(ctx context.Context) etherpadDaten {
	k, _ := bedarf.Nach("etherpad")
	d := etherpadDaten{Adresse: "https://pad." + s.cfg.Domain + "/", Domain: s.cfg.Domain, Bedarf: k}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	r, err := s.cfg.Broker(ctx, "etherpad.status", nil)
	if err != nil || !r.OK {
		d.BrokerFehler = true
		return d
	}
	b, _ := json.Marshal(r.Daten)
	var roh struct {
		Installiert    bool                 `json:"installiert"`
		Eingehaengt    bool                 `json:"eingehaengt"`
		Frei           uint64               `json:"frei"`
		Gesamt         uint64               `json:"gesamt"`
		Stufe          int                  `json:"stufe"`
		Fehler         string               `json:"fehler"`
		Uebersicht     *etherpad.Uebersicht `json:"uebersicht"`
		Anwahl         *job.Job             `json:"anwahl"`
		Groesse        uint64               `json:"groesse"`
		Vergroesserbar uint64               `json:"vergroesserbar"`
		Vergroessern   *job.Job             `json:"vergroessern"`
	}
	if json.Unmarshal(b, &roh) != nil {
		d.BrokerFehler = true
		return d
	}
	d.Installiert = roh.Installiert
	if !roh.Installiert {
		d.Anwahl = anwahlAnzeige(roh.Anwahl, s.cfg.Domain)
		d.Platz = s.platzlage(ctx, "etherpad")
		return d
	}
	if roh.Groesse > 0 {
		d.Groesse = bedarf.GBText(roh.Groesse)
		d.VMax, d.VMaxAttr, d.VMaxText = roh.Vergroesserbar, bedarf.GBAttribut(roh.Vergroesserbar), bedarf.GBZahl(roh.Vergroesserbar)
	}
	d.Speicherauftrag = lernenAuftrag(lernenStatusRoh{Pruefen: roh.Vergroessern})
	mib := func(x uint64) string { return fmt.Sprintf("%d MiB", x>>20) }
	switch {
	case !roh.Eingehaengt:
		d.VolumeKlasse, d.VolumeText = "schlecht", "Datenvolume nicht eingehängt – siehe Selbsttest."
	case roh.Gesamt > 0 && roh.Frei*100 < roh.Gesamt*15:
		d.VolumeKlasse, d.VolumeText = "warn", fmt.Sprintf("%s von %s frei – neue Pads sind gesperrt, bis wieder Platz frei ist.", mib(roh.Frei), mib(roh.Gesamt))
	default:
		d.VolumeKlasse, d.VolumeText = "gut", fmt.Sprintf("%s von %s frei, fest reserviert.", mib(roh.Frei), mib(roh.Gesamt))
	}
	switch etherpad.Stufe(roh.Stufe) {
	case etherpad.KeineNeuen:
		d.SchutzKlasse, d.SchutzText = "warn", "Speicherschutz: Neue Pads sind gesperrt; bestehende Pads lassen sich weiter bearbeiten."
	case etherpad.Schreibsperre:
		d.SchutzKlasse, d.SchutzText = "schlecht", "Speicherschutz: Pads sind nur noch lesbar."
	case etherpad.Angehalten:
		d.SchutzKlasse, d.SchutzText = "schlecht", "Notbetrieb: Etherpad ist wegen Speichermangels angehalten."
	default:
		d.SchutzKlasse, d.SchutzText = "gut", "Normalbetrieb."
	}
	u := roh.Uebersicht
	if roh.Fehler != "" || u == nil {
		d.NichtErreichbar = true
		return d
	}
	d.Pads, d.Grenze, d.Gesperrt, d.Verbindungen = u.Pads, u.Grenze, u.Gesperrt, u.Verbindungen
	d.Zeitraum = kalendertagText(u.Von) + " bis " + kalendertagText(u.Bis)
	for _, t := range u.Top {
		d.Top = append(d.Top, epTop{Name: t.Pad, Link: s.padLink(t.Pad), Aufrufe: t.Aufrufe})
	}
	return d
}

func (s *Server) etherpadSeite(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.adminVoll(w, r)
	if !ok {
		return
	}
	d := s.etherpadDaten(r.Context())
	if q := r.URL.Query().Get("suche"); q != "" && d.Installiert && !d.BrokerFehler {
		d.Suche = q
		if len(q) > 300 {
			d.SucheFehler = "Die Eingabe ist zu lang."
		} else if name, err := etherpad.NameAusEingabe(q); err != nil {
			d.SucheFehler = "Kein gültiger Padname oder Padlink. Padnamen bestehen aus a–z, 0–9, Bindestrich und Unterstrich."
		} else {
			d.Treffer, d.NichtGefunden = s.padSuchen(r.Context(), name)
			if d.Treffer == nil && !d.NichtGefunden {
				d.SucheFehler = "Etherpad ist gerade nicht erreichbar."
			}
		}
	}
	refresh := 0
	if d.Anwahl.Laeuft || d.Speicherauftrag.Laeuft {
		refresh = 5
	}
	s.renderRefresh(w, http.StatusOK, "etherpad", "Etherpad", ss, "", d, refresh)
}

func (s *Server) padSuchen(ctx context.Context, name string) (*epTreffer, bool) {
	m, ok := s.brokerOK(ctx, "etherpad.pad", map[string]string{"name": name})
	if !ok {
		return nil, false
	}
	b, _ := json.Marshal(m)
	var p etherpad.Pad
	if json.Unmarshal(b, &p) != nil {
		return nil, false
	}
	if !p.Existiert {
		return nil, true
	}
	t := &epTreffer{Name: p.Name, Link: s.padLink(p.Name), Angelegt: msDatum(p.Angelegt), Ablauf: msDatum(p.Ablauf)}
	if p.Zuletzt != nil {
		t.Zuletzt = msDatum(*p.Zuletzt)
	}
	if p.Gesperrt != nil {
		t.Gesperrt, t.GesperrtSeit = true, msDatum(*p.Gesperrt)
	}
	return t, false
}

// etherpadAbwaehlen startet die Abwahl als Job (SPEC.md 3.3.1): alle Pads
// werden aus dem Livebestand gelöscht, bevor der Dienst stoppt. Verlangt eine
// frische Bestätigung und das ausdrückliche Häkchen.
func (s *Server) etherpadAbwaehlen(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "verstanden")
	if !ok {
		return
	}
	if f["verstanden"] != "ja" {
		ss.Hinweis = "Bitte bestätigen, dass alle Pads gelöscht werden."
		redirect(w, r, "/etherpad")
		return
	}
	if !s.frisch(ss) {
		ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach die Abwahl erneut auslösen."
		s.zurBestaetigung(w, r, ss)
		return
	}
	if _, ok := s.brokerOK(r.Context(), "job.starten", map[string]string{"art": "etherpad-abwahl"}); !ok {
		ss.Hinweis = "Die Abwahl konnte nicht gestartet werden."
	} else {
		ss.Hinweis = "Die Abwahl läuft: Alle Pads werden gelöscht, danach wird Etherpad gestoppt und pad. nicht mehr ausgeliefert. Den Fortschritt zeigt die Übersicht."
	}
	redirect(w, r, "/etherpad")
}

// etherpadAktion sperrt, entsperrt oder löscht ein Pad; verlangt eine
// frische Bestätigung (SPEC.md 7.4, 11.4).
func (s *Server) etherpadAktion(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "name", "aktion")
	if !ok {
		return
	}
	name, err := etherpad.NameAusEingabe(f["name"])
	aktion := f["aktion"]
	if err != nil || (aktion != "sperren" && aktion != "entsperren" && aktion != "loeschen") {
		s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
		return
	}
	zurueck := "/etherpad?suche=" + url.QueryEscape(name)
	if !s.frisch(ss) {
		ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach das Pad erneut suchen und die Aktion auslösen."
		s.zurBestaetigung(w, r, ss)
		return
	}
	m, ok := s.brokerOK(r.Context(), "etherpad.aktion", map[string]string{"aktion": aktion, "name": name})
	switch {
	case !ok:
		ss.Hinweis = "Die Aktion ist fehlgeschlagen; Etherpad ist gerade nicht erreichbar."
	case m["gefunden"] != true:
		ss.Hinweis = "Das Pad existiert nicht mehr."
	case aktion == "sperren":
		ss.Hinweis = "Das Pad ist gesperrt; auch offene Editoren wurden getrennt."
	case aktion == "entsperren":
		ss.Hinweis = "Das Pad ist wieder zugänglich."
	default:
		ss.Hinweis = "Das Pad ist mit allen Revisionen und Zählern gelöscht. Derselbe Name kann neu angelegt werden."
		zurueck = "/etherpad"
	}
	redirect(w, r, zurueck)
}

// dnsFilterWaehlen wählt die DNS-Sperrlisten ab oder wieder an (SPEC.md
// 3.3.1). Das Abwählen ändert den Schutz aller Geräte und verlangt deshalb
// Häkchen und frische Bestätigung; das Wiederwählen nicht.
func (s *Server) dnsFilterWaehlen(w http.ResponseWriter, r *http.Request) {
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
			ss.Hinweis = "Bitte bestätigen, dass die Sperrlisten für alle Geräte abgewählt werden."
			redirect(w, r, "/")
			return
		}
		if !s.frisch(ss) {
			ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach das Abwählen erneut auslösen."
			s.zurBestaetigung(w, r, ss)
			return
		}
	}
	switch _, ok := s.brokerOK(r.Context(), "dns.filter", map[string]bool{"aktiv": aktiv}); {
	case !ok:
		ss.Hinweis = "Die Wahl ließ sich nicht ändern; der DNS-Filter ist gerade nicht erreichbar."
	case aktiv:
		ss.Hinweis = "Die Sperrlisten sind wieder gewählt und werden geladen."
	default:
		ss.Hinweis = "Die Sperrlisten sind abgewählt. DNS wird weiter verschlüsselt weitergeleitet, aber nicht gefiltert."
	}
	redirect(w, r, "/")
}

// etherpadVergroessern vergrößert den Speicher von Etherpad (frische
// Bestätigung, Häkchen: Verkleinern geht nicht).
func (s *Server) etherpadVergroessern(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "gb", "verstanden")
	if !ok {
		return
	}
	um, lesbar := bedarf.GBLesen(f["gb"])
	d := s.etherpadDaten(r.Context())
	switch {
	case f["verstanden"] != "ja":
		ss.Hinweis = "Bitte bestätigen, dass sich der Speicher später nicht verkleinern lässt."
	case d.BrokerFehler || !d.Installiert || d.VMax < bedarf.VolumeSchritt:
		ss.Hinweis = "Eine Vergrößerung ist gerade nicht möglich."
	case !lesbar || bedarf.SchrittePruefen(um, d.VMax) != "":
		ss.Hinweis = bedarf.SchrittePruefen(max(um, 1), d.VMax)
	case !s.frisch(ss):
		ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach die Vergrößerung erneut auslösen."
		s.zurBestaetigung(w, r, ss)
		return
	default:
		if _, ok := s.brokerOK(r.Context(), "etherpad.vergroessern", map[string]uint64{"um": um}); !ok {
			ss.Hinweis = "Die Vergrößerung konnte nicht gestartet werden, etwa weil gerade ein anderer Auftrag läuft. Bitte später erneut versuchen."
		} else {
			ss.Hinweis = fmt.Sprintf("Der Speicher von Etherpad wird um %s GB vergrößert; Pads bleiben dabei erreichbar.", bedarf.GBZahl(um))
		}
	}
	redirect(w, r, "/etherpad#speicher")
}
