package verwaltung

// Betriebsseiten des Adminbereichs (S3): drei Anzeigen, Festplattenschutz,
// laufende Live-Diagnose, Benachrichtigungsweg, Selbsttest und
// Benachrichtigungsarten (SPEC.md 16). Alle Daten kommen über feste
// Brokeroperationen; ohne Broker zeigt die Seite das offen an.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/benachrichtigung"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/platte"
	selbsttest "github.com/diplomendstadium/FamilienWoelkchen/internal/pruefbericht"
)

type anzeige struct {
	Titel, Wert, Text, Klasse string
	Prozent                   int
}

type betriebDaten struct {
	Anzeigen         []anzeige
	PlatteStufe      string
	PlatteName       string
	PlatteSeit       string
	PlatteKlasse     string
	DiagnoseAktiv    bool
	DiagnoseDienst   string
	DiagnoseSeit     string
	Umzug            bool // für einen Umzug angehalten (SPEC.md 17.6)
	Mailweg          string
	OffeneBenachr    int
	SelbsttestText   string
	SelbsttestKlasse string
	UpdatesText      string
	UpdatesKlasse    string
	LueckeText       string
	LueckeKlasse     string
	Reputation       *reputationAnzeige

	roh rohBetrieb
}

type rohBetrieb struct {
	Umzug  bool `json:"umzug"`
	Metrik struct {
		CPU      int   `json:"cpu"`
		RAM      int   `json:"ram"`
		Messzeit int64 `json:"messzeit"`
		Zeitraum int64 `json:"zeitraum"`
		Luecke   int64 `json:"luecke"`
		Erste    int64 `json:"erste"`
	} `json:"metrik"`
	Platte struct {
		Stufe        string `json:"stufe"`
		Grund        string `json:"grund"`
		Seit         int64  `json:"seit"`
		Frei         uint64 `json:"frei"`
		Reserviert   uint64 `json:"reserviert"`
		Gesamt       uint64 `json:"gesamt"`
		InodenFrei   uint64 `json:"inoden_frei"`
		InodenGesamt uint64 `json:"inoden_gesamt"`
	} `json:"platte"`
	Diagnose struct {
		Aktiv  bool   `json:"aktiv"`
		Dienst string `json:"dienst,omitempty"`
		Seit   int64  `json:"seit,omitempty"`
	} `json:"diagnose"`
	Benachrichtigung struct {
		Weg   string
		Offen int
		Arten map[string]bool
	} `json:"benachrichtigung"`
	Selbsttest *job.Job `json:"selbsttest"`
}

// dauerText formatiert eine Dauer grob und verständlich.
func dauerText(sec int64) string {
	d := time.Duration(sec) * time.Second
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d Sekunden", sec)
	case d < time.Hour:
		return fmt.Sprintf("%d Minuten", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d Std. %d Min.", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%d Tage %d Std.", int(d.Hours())/24, int(d.Hours())%24)
}

func gibText(b uint64) string { return fmt.Sprintf("%.1f GiB", float64(b)/(1<<30)) }

func klasse(promille, warn, schlecht int) string {
	switch {
	case promille >= schlecht:
		return "schlecht"
	case promille >= warn:
		return "warn"
	}
	return "gut"
}

// betrieb lädt die Betriebsanzeige (nil ohne Broker).
func (s *Server) betrieb(ctx context.Context) *betriebDaten {
	r, err := s.cfg.Broker(ctx, "status.betrieb", nil)
	if err != nil || !r.OK {
		return nil
	}
	b, _ := json.Marshal(r.Daten)
	d := &betriebDaten{}
	if json.Unmarshal(b, &d.roh) != nil {
		return nil
	}
	m := d.roh.Metrik
	mess := "noch keine Messwerte"
	if m.CPU >= 0 {
		mess = "Mittel aus " + dauerText(m.Messzeit) + " Messzeit seit " + zeit(time.Unix(m.Erste, 0)) + " Uhr"
		if m.Luecke >= 120 {
			mess += "; " + dauerText(m.Luecke) + " ohne Messwerte"
		}
		mess += "."
	}
	for _, x := range []struct {
		titel    string
		v        int
		warn, sc int
	}{{"CPU, Mittel 7 Tage", m.CPU, 500, 800}, {"RAM, Mittel 7 Tage", m.RAM, 700, 900}} {
		a := anzeige{Titel: x.titel, Text: mess}
		if x.v < 0 {
			a.Wert, a.Klasse = "keine Daten", "warn"
		} else {
			a.Prozent = (x.v + 5) / 10
			a.Wert = fmt.Sprintf("%d %%", a.Prozent)
			a.Klasse = klasse(x.v, x.warn, x.sc)
			a.Wert += map[string]string{"gut": " – entspannt", "warn": " – erhöht", "schlecht": " – sehr hoch"}[a.Klasse]
		}
		d.Anzeigen = append(d.Anzeigen, a)
	}
	p := d.roh.Platte
	st, _ := platte.ParseStufe(p.Stufe)
	pa := anzeige{Titel: "Festplatte, jetzt"}
	if p.Gesamt > 0 {
		belegt := p.Gesamt - p.Frei
		pa.Prozent = int(belegt * 100 / p.Gesamt)
		pa.Wert = fmt.Sprintf("%d %% belegt", pa.Prozent)
		pa.Text = gibText(p.Frei) + " von " + gibText(p.Gesamt) + " für Dienste frei"
		if p.Reserviert > 0 {
			pa.Text += ", davon " + gibText(p.Reserviert) + " für laufende Aufträge reserviert"
		}
		pa.Text += ". Die Sicherheitsreserve von 4 GiB bleibt immer frei."
	}
	pa.Klasse = map[platte.Stufe]string{platte.D0: "gut", platte.D1: "warn"}[st]
	if pa.Klasse == "" {
		pa.Klasse = "schlecht"
	}
	d.Anzeigen = append(d.Anzeigen, pa)
	d.PlatteStufe, d.PlatteName, d.PlatteKlasse = st.String(), st.Name(), pa.Klasse
	if p.Seit > 0 {
		d.PlatteSeit = zeit(time.Unix(p.Seit, 0))
	}
	if d.roh.Diagnose.Aktiv {
		d.DiagnoseAktiv, d.DiagnoseDienst = true, d.roh.Diagnose.Dienst
		d.DiagnoseSeit = zeit(time.Unix(d.roh.Diagnose.Seit, 0))
	}
	d.Mailweg, d.OffeneBenachr = d.roh.Benachrichtigung.Weg, d.roh.Benachrichtigung.Offen
	if u, _ := s.updatesDaten(ctx); !u.BrokerFehler {
		d.UpdatesText, d.UpdatesKlasse = "FamilienWölkchen "+u.Installiert+": keine neuere Freigabe gefunden.", "gut"
		if u.Termin != "" {
			d.UpdatesText, d.UpdatesKlasse = u.Termin, "warn"
		}
		if u.LetzterKlasse == "schlecht" {
			d.UpdatesText, d.UpdatesKlasse = "Letzter Updatelauf "+u.LetzterLauf, "schlecht"
		}
		d.LueckeText, d.LueckeKlasse = "Lückenabgleich: "+u.LueckeStand+".", u.LueckeKlasse
	}
	d.Reputation = s.reputationDaten(ctx)
	if j := d.roh.Selbsttest; j != nil {
		d.SelbsttestText, d.SelbsttestKlasse = selbsttestKurz(*j)
	} else {
		d.SelbsttestText, d.SelbsttestKlasse = "Noch kein Selbsttest gelaufen.", "warn"
	}
	return d
}

func selbsttestKurz(j job.Job) (string, string) {
	wann := zeit(time.Unix(j.Erstellt, 0)) + " Uhr"
	if !job.IsFinal(j.Zustand) {
		return "Selbsttest läuft (gestartet " + wann + ").", "warn"
	}
	if j.Zustand != job.Succeeded {
		return "Letzter Selbsttest " + wann + ": " + job.ZustandText[j.Zustand] + ".", "schlecht"
	}
	var e selbsttest.Ergebnis
	json.Unmarshal([]byte(j.Ergebnis), &e)
	t := fmt.Sprintf("Letzter Selbsttest %s: %d in Ordnung, %d Hinweise, %d Probleme, %d nicht prüfbar.", wann,
		e.Anzahl(selbsttest.OK), e.Anzahl(selbsttest.Hinweis), e.Anzahl(selbsttest.Problem), e.Anzahl(selbsttest.NichtPruefbar))
	switch {
	case e.Anzahl(selbsttest.Problem) > 0:
		return t, "schlecht"
	case e.Anzahl(selbsttest.Hinweis) > 0:
		return t, "warn"
	}
	return t, "gut"
}

// adminVoll verlangt eine vollständige Sitzung im Adminbereich.
func (s *Server) adminVoll(w http.ResponseWriter, r *http.Request) (*Sitzung, bool) {
	if s.cfg.Dienst != "admin" {
		s.render(w, http.StatusNotFound, "fehler", "Seite nicht gefunden", nil, "", nil)
		return nil, false
	}
	ss, _, ok := s.need(w, r, StufeVoll)
	return ss, ok
}

func (s *Server) adminPost(w http.ResponseWriter, r *http.Request, felder ...string) (*Sitzung, map[string]string, bool) {
	if s.cfg.Dienst != "admin" {
		s.render(w, http.StatusNotFound, "fehler", "Seite nicht gefunden", nil, "", nil)
		return nil, nil, false
	}
	ss, _, f, ok := s.needPost(w, r, felder, StufeVoll)
	return ss, f, ok
}

func (s *Server) brokerOK(ctx context.Context, op string, args any) (map[string]any, bool) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	r, err := s.cfg.Broker(ctx, op, args)
	if err != nil || !r.OK {
		return nil, false
	}
	m, _ := r.Daten.(map[string]any)
	return m, true
}

// --- Fehlerübersicht: als behoben markieren --------------------------------

func (s *Server) ereignisBehoben(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "code", "komponente", "param")
	if !ok {
		return
	}
	if _, ok := s.brokerOK(r.Context(), "ereignis.behoben", map[string]string{"code": f["code"], "komponente": f["komponente"], "param": f["param"]}); !ok {
		ss.Hinweis = "Das Ereignis konnte nicht als behoben markiert werden (Systembroker nicht erreichbar oder Ereignis unbekannt)."
	} else {
		ss.Hinweis = "Als behoben markiert. Tritt es erneut auf, erscheint es wieder als offen."
	}
	redirect(w, r, "/")
}

// --- Selbsttest ---------------------------------------------------------------

type selbsttestSeiteDaten struct {
	BrokerFehler bool
	Job          *job.Job
	Laeuft       bool
	ZustandText  string
	Schritt      string
	SchrittNr    int
	Schritte     int
	Prozent      int
	Verstrichen  string
	OhneRueckm   string
	Gestartet    string
	Ergebnis     []pruefZeile
	Zaehler      string
	Fehlercode   string
}

type pruefZeile struct {
	selbsttest.Pruefung
	StatusText, Klasse string
}

func (s *Server) selbsttestDaten(ctx context.Context) (selbsttestSeiteDaten, int) {
	var d selbsttestSeiteDaten
	b := s.betrieb(ctx)
	if b == nil {
		d.BrokerFehler = true
		return d, 0
	}
	j := b.roh.Selbsttest
	if j == nil {
		return d, 0
	}
	d.Job = j
	d.ZustandText = job.ZustandText[j.Zustand]
	if j.WartetAuf != "" {
		d.ZustandText += " auf „" + j.WartetAuf + "“"
	}
	d.Gestartet = zeit(time.Unix(j.Erstellt, 0))
	d.Fehlercode = j.Fehlercode
	now := s.cfg.Now()
	if !job.IsFinal(j.Zustand) {
		d.Laeuft = true
		art := job.Arten[j.Art]
		d.Schritte = len(art.Schritte)
		if j.Schritt < len(art.Schritte) {
			d.SchrittNr, d.Schritt = j.Schritt+1, art.Schritte[j.Schritt]
		}
		if j.Fortschritt >= 0 {
			d.Prozent = j.Fortschritt / 10
		}
		if j.Gestartet > 0 {
			d.Verstrichen = dauerText(now.Unix() - j.Gestartet)
		}
		if j.Herzschlag > 0 && now.Sub(time.Unix(j.Herzschlag, 0)) > job.OhneRueckmeldung {
			d.OhneRueckm = dauerText(now.Unix() - j.Herzschlag)
		}
		return d, 3
	}
	if j.Zustand == job.Succeeded {
		var e selbsttest.Ergebnis
		json.Unmarshal([]byte(j.Ergebnis), &e)
		rang := map[string]int{selbsttest.Problem: 0, selbsttest.Hinweis: 1, selbsttest.NichtPruefbar: 2, selbsttest.OK: 3}
		sort.SliceStable(e.Pruefungen, func(a, b int) bool { return rang[e.Pruefungen[a].Status] < rang[e.Pruefungen[b].Status] })
		for _, p := range e.Pruefungen {
			k := map[string]string{selbsttest.OK: "gut", selbsttest.Hinweis: "warn", selbsttest.Problem: "schlecht", selbsttest.NichtPruefbar: "warn"}[p.Status]
			d.Ergebnis = append(d.Ergebnis, pruefZeile{p, selbsttest.StatusText[p.Status], k})
		}
		d.Zaehler = fmt.Sprintf("%d in Ordnung, %d Hinweise, %d Probleme, %d nicht prüfbar", e.Anzahl(selbsttest.OK),
			e.Anzahl(selbsttest.Hinweis), e.Anzahl(selbsttest.Problem), e.Anzahl(selbsttest.NichtPruefbar))
	}
	return d, 0
}

func (s *Server) selbsttestSeite(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.adminVoll(w, r)
	if !ok {
		return
	}
	d, refresh := s.selbsttestDaten(r.Context())
	s.renderRefresh(w, http.StatusOK, "selbsttest", "Selbsttest", ss, "", d, refresh)
}

func (s *Server) selbsttestStarten(w http.ResponseWriter, r *http.Request) {
	ss, _, ok := s.adminPost(w, r)
	if !ok {
		return
	}
	if _, ok := s.brokerOK(r.Context(), "job.starten", map[string]string{"art": "selbsttest"}); !ok {
		ss.Hinweis = "Der Selbsttest konnte nicht gestartet werden: Der Systembroker ist nicht erreichbar."
	}
	redirect(w, r, "/selbsttest")
}

func (s *Server) selbsttestAbbrechen(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "id")
	if !ok {
		return
	}
	id, err := strconv.ParseInt(f["id"], 10, 64)
	if err != nil || id <= 0 {
		s.fehler(w, r, http.StatusBadRequest, "Unbekannter Auftrag.")
		return
	}
	if _, ok := s.brokerOK(r.Context(), "job.abbrechen", map[string]int64{"id": id}); !ok {
		ss.Hinweis = "Der Abbruch war nicht möglich (Auftrag bereits beendet, gerade nicht abbrechbar oder Broker nicht erreichbar)."
	} else {
		ss.Hinweis = "Abbruch angefordert. Der laufende Prüfschritt wird noch beendet."
	}
	redirect(w, r, "/selbsttest")
}

// --- Benachrichtigungen -------------------------------------------------------

type artZeile struct {
	Key, Name string
	An, Fest  bool
}

type benachrichtigungDaten struct {
	BrokerFehler bool
	Mailweg      string
	Offen        int
	Arten        []artZeile
}

func (s *Server) benachrichtigungenSeite(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.adminVoll(w, r)
	if !ok {
		return
	}
	var d benachrichtigungDaten
	if b := s.betrieb(r.Context()); b == nil {
		d.BrokerFehler = true
	} else {
		d.Mailweg, d.Offen = b.Mailweg, b.OffeneBenachr
		for _, k := range benachrichtigung.ArtReihenfolge {
			info := benachrichtigung.Arten[k]
			d.Arten = append(d.Arten, artZeile{Key: k, Name: info.Name, An: b.roh.Benachrichtigung.Arten[k], Fest: !info.Abschaltbar})
		}
	}
	s.render(w, http.StatusOK, "benachrichtigungen", "Benachrichtigungen", ss, "", d)
}

func (s *Server) benachrichtigungenSetzen(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "art", "an")
	if !ok {
		return
	}
	info, known := benachrichtigung.Arten[f["art"]]
	if !known || !info.Abschaltbar || (f["an"] != "ja" && f["an"] != "nein") {
		s.fehler(w, r, http.StatusBadRequest, "Diese Hinweisart lässt sich nicht umschalten.")
		return
	}
	if _, ok := s.brokerOK(r.Context(), "benachrichtigung.einstellen", map[string]any{"art": f["art"], "an": f["an"] == "ja"}); !ok {
		ss.Hinweis = "Die Einstellung konnte nicht gespeichert werden (Systembroker nicht erreichbar)."
	} else {
		ss.Hinweis = "Gespeichert."
	}
	redirect(w, r, "/benachrichtigungen")
}

// --- /api/v1 (lesend) ---------------------------------------------------------

func (s *Server) apiMetriken(w http.ResponseWriter, r *http.Request) {
	if !s.apiVoll(w, r) {
		return
	}
	b := s.betrieb(r.Context())
	if b == nil {
		writeJSON(w, http.StatusServiceUnavailable, apiFehler{"BROKER_NICHT_ERREICHBAR", "Der Systembroker ist nicht erreichbar"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"metrik": b.roh.Metrik, "platte": b.roh.Platte, "diagnose": b.roh.Diagnose})
}

func (s *Server) apiJobs(w http.ResponseWriter, r *http.Request) {
	if !s.apiVoll(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	resp, err := s.cfg.Broker(ctx, "jobs.liste", nil)
	if err != nil || !resp.OK {
		writeJSON(w, http.StatusServiceUnavailable, apiFehler{"BROKER_NICHT_ERREICHBAR", "Der Systembroker ist nicht erreichbar"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobs": resp.Daten})
}
