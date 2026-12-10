package verwaltung

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/erscheinungsbild"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/impressum"
)

// unitNamen übersetzt die feste Unit-Liste des Brokers.
var unitNamen = []struct{ unit, name string }{
	{"nftables.service", "Firewall"},
	{"ssh.service", "SSH"},
	{"caddy.service", "HTTPS-Frontend (Caddy)"},
	{"unbound.service", "Lokaler Resolver (unbound)"},
	{"chrony.service", "Zeit über NTS (chrony)"},
	{"familienwoelkchen-broker.service", "Systembroker"},
	{"familienwoelkchen-verwaltung@admin.service", "Adminbereich"},
	{"familienwoelkchen-verwaltung@mail.service", "Mailverwaltung"},
	{"familienwoelkchen-verwaltung@vpn.service", "VPN-Verwaltung"},
	{"familienwoelkchen-monitor.service", "Überwachung"},
	{"familienwoelkchen-protokoll.service", "Vorangestellte Protokollauswertung"},
	{"familienwoelkchen-vpn.service", "VPN-Tunnel (WireGuard-Adapter)"},
	{"familienwoelkchen-dns.service", "DNS-Filter"},
	{"familienwoelkchen-tor.service", "Tor-Client"},
}

type dienstZeile struct{ Name, Zustand, Klasse string }

type ereignisZeile struct {
	Titel, Erklaerung, Abhilfe, Komponente, SchwereText, Klasse, Erstes, Letztes string
	Anzahl                                                                       int64
	Behoben                                                                      bool
	// Code, Komp und Param identifizieren das Ereignis für „als behoben markieren“.
	Code, Komp, Param string
}

type uebersichtDaten struct {
	BrokerFehler   bool
	Stand          string
	Dienste        []dienstZeile
	Phase, Version string
	Ereignisse     []ereignisZeile
	Betrieb        *betriebDaten
	// DNS ist die Wahl der Sperrlisten (SPEC.md 3.3.1); nil ohne Broker.
	DNS *dnsWahl
	// Tor ist die Wahl des Tor-Modus (SPEC.md 3.3.1); nil ohne Broker.
	Tor *torWahl
	// Impressum ist der Text der Seite /impressum/ (SPEC.md 10.1); nil ohne Broker.
	Impressum *impressumDaten
	// Erscheinungsbild ist die Wahl für alle eigenen Seiten (SPEC.md 10.1);
	// nil ohne Broker.
	Erscheinungsbild *bildWahl

	roheDienste    map[string]string
	rohePhase      string
	roheEreignisse []ereignis.Row
}

func zustandText(s string) (string, string) {
	switch s {
	case "active":
		return "läuft", "gut"
	case "activating", "reloading":
		return "startet", "warn"
	case "inactive":
		return "gestoppt", "schlecht"
	case "failed":
		return "Fehler", "schlecht"
	}
	return "unbekannt", "warn"
}

// uebersicht holt Status und Ereignisse über den Broker (nur Adminbereich).
// Ein Brokerausfall beeinträchtigt die Anmeldung nicht (SPEC.md 5.3).
func (s *Server) uebersicht(ctx context.Context) uebersichtDaten {
	var u uebersichtDaten
	if s.cfg.Dienst != "admin" {
		return u
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	u.Stand = zeit(s.cfg.Now())
	decode := func(op string, v any) bool {
		r, err := s.cfg.Broker(ctx, op, nil)
		if err != nil || !r.OK {
			return false
		}
		b, err := json.Marshal(r.Daten)
		return err == nil && json.Unmarshal(b, v) == nil
	}
	if !decode("status.dienste", &u.roheDienste) {
		u.BrokerFehler = true
		return u
	}
	for _, x := range unitNamen {
		st, ok := u.roheDienste[x.unit]
		if !ok {
			continue
		}
		t, k := zustandText(st)
		u.Dienste = append(u.Dienste, dienstZeile{x.name, t, k})
	}
	var dns struct {
		Erreichbar  bool `json:"erreichbar"`
		FilterAktiv bool `json:"filter_aktiv"`
		Regeln      int  `json:"regeln"`
	}
	if decode("dns.status", &dns) {
		u.DNS = &dnsWahl{Erreichbar: dns.Erreichbar, Aktiv: dns.FilterAktiv, Regeln: zahlText(int64(dns.Regeln))}
	}
	u.Tor = s.torKarte(ctx)
	var imp struct {
		Text     string `json:"text"`
		Standard bool   `json:"standard"`
	}
	if decode("impressum.lesen", &imp) {
		u.Impressum = &impressumDaten{Text: imp.Text, Standard: imp.Standard, StandardText: impressum.Standard, Max: impressum.Max}
	}
	var bild struct {
		Bild string `json:"bild"`
	}
	if decode("erscheinungsbild.lesen", &bild) {
		u.Erscheinungsbild = &bildWahl{Bild: erscheinungsbild.Normal(bild.Bild), Liste: erscheinungsbild.Liste}
	}
	var inst struct{ Phase, Version string }
	if decode("status.installation", &inst) {
		u.rohePhase, u.Version = inst.Phase, inst.Version
		u.Phase = map[string]string{"fertig": "vollständig eingerichtet", "unvollstaendig": "unvollständig – Installation wiederholen"}[inst.Phase]
		if u.Phase == "" {
			u.Phase = "unbekannt"
		}
	}
	if !decode("ereignisse.liste", &u.roheEreignisse) {
		u.BrokerFehler = true
		return u
	}
	sort.SliceStable(u.roheEreignisse, func(i, j int) bool { return u.roheEreignisse[i].Letztes > u.roheEreignisse[j].Letztes })
	for _, e := range u.roheEreignisse {
		code, comp, param := ereignis.NormalizeParam(e.Code, e.Komponente, e.Param)
		d := ereignis.Katalog[code]
		titel := d.Titel
		if p := d.Params[param]; p != "" {
			titel += ": " + p
		}
		z := ereignisZeile{Titel: titel, Erklaerung: d.Erklaerung, Abhilfe: d.Abhilfe, Komponente: ereignis.Komponenten[comp],
			Erstes: zeit(time.Unix(e.Erstes, 0)), Letztes: zeit(time.Unix(e.Letztes, 0)), Anzahl: e.Anzahl, Behoben: e.Behoben != 0,
			Code: code, Komp: comp, Param: param}
		switch d.Schwere {
		case ereignis.Hinweis:
			z.SchwereText, z.Klasse = "Hinweis", "gut"
		case ereignis.Warnung:
			z.SchwereText, z.Klasse = "Warnung", "warn"
		default:
			z.SchwereText, z.Klasse = "Problem", "schlecht"
		}
		if z.Behoben {
			z.Klasse = "gut"
		}
		u.Ereignisse = append(u.Ereignisse, z)
	}
	u.Betrieb = s.betrieb(ctx)
	return u
}

type dnsWahl struct {
	Erreichbar, Aktiv bool
	Regeln            string
}

type bildWahl struct {
	Bild  string
	Liste []erscheinungsbild.Bild
}

// erscheinungsbildSetzen wählt das Erscheinungsbild der eigenen Seiten und
// von Nextcloud (SPEC.md 10.1). Der Broker prüft die Kennung erneut und
// startet die Umstellung als Auftrag.
func (s *Server) erscheinungsbildSetzen(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "bild")
	if !ok {
		return
	}
	if !erscheinungsbild.Gueltig(f["bild"]) {
		s.fehler(w, r, http.StatusBadRequest, "Unbekanntes Erscheinungsbild.")
		return
	}
	if _, ok := s.brokerOK(r.Context(), "erscheinungsbild.setzen", map[string]string{"bild": f["bild"]}); !ok {
		ss.Hinweis = "Das Erscheinungsbild wurde nicht umgestellt (Systembroker nicht erreichbar)."
	} else {
		ss.Hinweis = "Erscheinungsbild gewählt. Die Seiten stellen sich in wenigen Sekunden um, Nextcloud in etwa einer Minute; lade die Seite dann neu."
	}
	redirect(w, r, "/#erscheinungsbild")
}

type impressumDaten struct {
	Text, StandardText string
	Standard           bool
	Max                int
}

// impressumSetzen speichert den Impressumtext (SPEC.md 10.1). Ein leeres Feld
// stellt den Standardtext wieder her.
func (s *Server) impressumSetzen(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "text")
	if !ok {
		return
	}
	t, err := impressum.Pruefen(f["text"])
	if err != nil {
		s.fehler(w, r, http.StatusBadRequest, err.Error())
		return
	}
	switch _, ok := s.brokerOK(r.Context(), "impressum.setzen", map[string]string{"text": t}); {
	case !ok:
		ss.Hinweis = "Das Impressum wurde nicht gespeichert (Systembroker nicht erreichbar)."
	case t == "":
		ss.Hinweis = "Gespeichert: Das Impressum zeigt wieder den Standardtext. Bitte passe ihn an deine Instanz an."
	default:
		ss.Hinweis = "Impressum gespeichert; die Seite /impressum/ zeigt jetzt deinen Text."
	}
	redirect(w, r, "/#impressum")
}
