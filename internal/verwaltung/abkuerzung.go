package verwaltung

// Domain-Abkürzung (SPEC.md 6.2): eine weitere Domain des Betreibers leitet
// auf eine Seite dieses Servers weiter. Die Seite erklärt die nötigen
// DNS-Einträge, zeigt das Ergebnis der letzten Prüfung und ändert die Liste
// über den Broker; Hinzufügen und Entfernen verlangen eine frische
// Bestätigung.

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/abkuerzung"
)

type abkuerzungZeile struct {
	E                 abkuerzung.Eintrag
	Hosts             []string
	ZielText, ZielURL string
	Zustand, Klasse   string
	Geprueft          string
	Befund            []string
}

type abkuerzungDaten struct {
	BrokerFehler bool
	Fehler       string
	Liste        []abkuerzungZeile
	Domain       string
	IPv4, IPv6   string
	Etherpad     bool
	Ziele        []abkuerzung.Ziel
	Voll, Frisch bool
	// Eingabe bleibt nach einem Fehler im Formular stehen.
	Eingabe  abkuerzung.Eintrag
	ZielWahl string
	PadName  string
}

type abkuerzungRoh struct {
	Liste    []abkuerzung.Eintrag           `json:"liste"`
	Pruefung map[string]abkuerzung.Pruefung `json:"pruefung"`
	Domain   string                         `json:"domain"`
	IPv4     string                         `json:"ipv4"`
	IPv6     string                         `json:"ipv6"`
	Etherpad bool                           `json:"etherpad"`
}

var abkuerzungZustand = map[string][2]string{
	abkuerzung.Neu:     {"wird geprüft", "warn"},
	abkuerzung.Aktiv:   {"aktiv: leitet weiter", "gut"},
	abkuerzung.DNS:     {"DNS zeigt noch nicht auf diesen Server", "warn"},
	abkuerzung.ZielWeg: {"Ziel nicht verfügbar (Etherpad abgewählt oder Lernspiele nicht aktiv)", "schlecht"},
}

func (s *Server) abkuerzungLesen(ctx context.Context) (abkuerzungRoh, bool) {
	var roh abkuerzungRoh
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	r, err := s.cfg.Broker(ctx, "abkuerzung.lesen", nil)
	if err != nil || !r.OK {
		return roh, false
	}
	b, err := json.Marshal(r.Daten)
	return roh, err == nil && json.Unmarshal(b, &roh) == nil
}

func (s *Server) zeigeAbkuerzungen(w http.ResponseWriter, r *http.Request, ss *Sitzung, d abkuerzungDaten, status int) {
	roh, ok := s.abkuerzungLesen(r.Context())
	d.BrokerFehler = !ok
	d.Domain, d.IPv4, d.IPv6, d.Etherpad = s.cfg.Domain, roh.IPv4, roh.IPv6, roh.Etherpad
	d.Ziele = abkuerzung.Ziele()
	for _, e := range roh.Liste {
		p := abkuerzung.ZustandVon(e, roh.Pruefung)
		z := abkuerzungZustand[p.Zustand]
		if z[0] == "" {
			z = abkuerzungZustand[abkuerzung.Neu]
		}
		d.Liste = append(d.Liste, abkuerzungZeile{E: e, Hosts: e.Hosts(), ZielText: abkuerzung.ZielText(e.Ziel),
			ZielURL: abkuerzung.ZielURL(e.Ziel, s.cfg.Domain), Zustand: z[0], Klasse: z[1], Geprueft: datum(p.Geprueft), Befund: p.Befund})
	}
	d.Voll = len(d.Liste) >= abkuerzung.Max
	d.Frisch = s.frisch(ss)
	s.render(w, status, "abkuerzung", "Domain-Abkürzung", ss, "", d)
}

func (s *Server) abkuerzungSeite(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.adminVoll(w, r)
	if !ok {
		return
	}
	s.zeigeAbkuerzungen(w, r, ss, abkuerzungDaten{}, http.StatusOK)
}

func (s *Server) abkuerzungAktion(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "aktion", "domain", "www", "ziel", "pad")
	if !ok {
		return
	}
	args := map[string]any{"aktion": f["aktion"]}
	switch f["aktion"] {
	case "pruefen":
	case "hinzufuegen", "entfernen":
		if !s.frisch(ss) {
			ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach die Änderung der Domain-Abkürzungen erneut auslösen."
			s.zurBestaetigung(w, r, ss)
			return
		}
		if f["aktion"] == "entfernen" {
			args["domain"] = f["domain"]
			break
		}
		e := abkuerzung.Eintrag{WWW: f["www"] == "ja", Ziel: f["ziel"]}
		if e.Ziel == "pad" {
			e.Ziel = "pad:" + f["pad"]
		}
		fehler := func(msg string) {
			e.Domain = f["domain"]
			s.zeigeAbkuerzungen(w, r, ss, abkuerzungDaten{Fehler: msg, Eingabe: e, ZielWahl: f["ziel"], PadName: f["pad"]}, http.StatusOK)
		}
		d, err := abkuerzung.NormDomain(f["domain"])
		if err != nil {
			fehler(err.Error())
			return
		}
		roh, ok := s.abkuerzungLesen(r.Context())
		if !ok {
			fehler("Der Systembroker ist gerade nicht erreichbar. Bitte später erneut versuchen.")
			return
		}
		e.Domain = d
		if err := abkuerzung.PruefeZiel(e.Ziel, roh.Etherpad); err != nil {
			fehler(err.Error())
			return
		}
		if len(roh.Liste) >= abkuerzung.Max {
			fehler("Es sind bereits so viele Domain-Abkürzungen eingetragen, wie möglich sind. Entferne zuerst eine.")
			return
		}
		if err := abkuerzung.Konflikt(roh.Liste, e, s.cfg.Domain); err != nil {
			fehler(err.Error())
			return
		}
		args["domain"], args["www"], args["ziel"] = e.Domain, e.WWW, e.Ziel
	default:
		s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
		return
	}
	if _, ok := s.brokerOK(r.Context(), "abkuerzung.setzen", args); !ok {
		ss.Hinweis = "Die Domain-Abkürzungen wurden nicht geändert (Systembroker nicht erreichbar oder Eingabe abgelehnt)."
	} else {
		ss.Hinweis = map[string]string{
			"pruefen":     "Die DNS-Einträge werden jetzt geprüft. Lade die Seite in einigen Sekunden neu.",
			"hinzufuegen": "Gespeichert. Die DNS-Einträge werden jetzt geprüft; passen sie, leitet die Domain nach etwa einer Minute weiter. Lade die Seite in einigen Sekunden neu.",
			"entfernen":   "Entfernt. Die Weiterleitung endet in wenigen Sekunden.",
		}[f["aktion"]]
	}
	redirect(w, r, "/abkuerzungen")
}
