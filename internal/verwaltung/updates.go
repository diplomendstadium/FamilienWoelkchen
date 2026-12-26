package verwaltung

// Adminseite „Updates“ (SPEC.md 18.2 bis 18.5): installierte und gefundene
// Freigaben mit Termin, Wartezeit, Uhrzeit des Wartungslaufs, Debian-Updates
// und Lückenabgleich. Sofortinstallation, Wartezeit und Abschalten des
// Lückenabgleichs verlangen eine frische Bestätigung (SPEC.md 7.4).

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/luecke"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/ereignis"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
)

type updatesRoh struct {
	Testbuild        bool   `json:"testbuild"`
	VerzoegerungTage int    `json:"verzoegerung_tage"`
	Uhrzeit          string `json:"uhrzeit"`
	LueckeAktiv      bool   `json:"luecke_aktiv"`
	Fehlgeschlagen   string `json:"fehlgeschlagen"`
	Stand            *struct {
		Installiert           string `json:"installiert"`
		InstalliertVeroeff    int64  `json:"installiert_veroeffentlicht"`
		Hoechste              string `json:"hoechste"`
		LetztePruefung        int64  `json:"letzte_pruefung"`
		LetzterErfolg         int64  `json:"letzter_erfolg"`
		LetzterZustand        string `json:"letzter_zustand"`
		FehlgeschlagenInFolge int    `json:"fehlgeschlagen_in_folge"`
	} `json:"stand"`
	Kandidaten []struct {
		Version          string `json:"version"`
		Veroeffentlicht  int64  `json:"veroeffentlicht"`
		ErstmalsGeprueft int64  `json:"erstmals_geprueft"`
	} `json:"kandidaten"`
	Termin *struct {
		Version    string `json:"version"`
		Zeit       int64  `json:"zeit"`
		Obergrenze bool   `json:"obergrenze"`
	} `json:"termin"`
	Nextcloud *struct {
		Zeit     int64                    `json:"zeit"`
		Ergebnis nextcloud.UpdateErgebnis `json:"ergebnis"`
	} `json:"nextcloud"`
	NextcloudGesperrt string `json:"nextcloud_gesperrt"`
	U2                *struct {
		Zeit     int64 `json:"zeit"`
		Ergebnis struct {
			Zustand string   `json:"zustand"`
			Pakete  int      `json:"pakete"`
			Grund   string   `json:"grund"`
			Befunde []string `json:"befunde"`
		} `json:"ergebnis"`
	} `json:"u2"`
	Luecke *struct {
		Ergebnisse []luecke.Ergebnis `json:"ergebnisse"`
		Geprueft   int64             `json:"geprueft"`
		Stand      luecke.Pruefstand `json:"stand"`
	} `json:"luecke"`
	JobWartung *job.Job `json:"job_wartung"`
	JobSofort  *job.Job `json:"job_update-sofort"`
	JobLuecke  *job.Job `json:"job_lueckenabgleich"`
}

type zeileKV struct{ Name, Wert, Klasse string }

type lueckeZeile struct {
	Name, Version, IDs, Schwere string
	// Komponente ist der betroffene Teil von FamilienWölkchen, Abhilfe sagt,
	// ob ein Update auf dem Server genügt (PerUpdate) oder eine neue Version
	// nötig ist (SPEC.md 18.5).
	Komponente, Abhilfe string
	PerUpdate           bool
}

type updatesDaten struct {
	BrokerFehler   bool
	Testbuild      bool
	Installiert    string
	InstVeroeff    string
	LetztePruefung string
	PruefHinweis   string
	Kandidaten     []zeileKV
	Termin         string
	Fehlgeschlagen string
	Tage           []int
	Verzoegerung   int
	Uhrzeiten      []string
	Uhrzeit        string
	U2             string
	U2Klasse       string
	NC             string
	NCKlasse       string
	NCGesperrt     string
	U2Befunde      []string
	LetzterLauf    string
	LetzterKlasse  string
	Laeuft         *job.Job
	LaeuftSchritt  string
	LaeuftProzent  int
	OhneRueckm     string
	// Unterbrechung sagt, ob und wann die Verwaltung während des Laufs
	// nicht antwortet (SPEC.md 18.4).
	Unterbrechung string
	Neustart      bool
	LueckeAktiv   bool
	LueckeStand   string
	LueckeKlasse  string
	Luecken       []lueckeZeile
	// Ungenutzt sind Funde in nicht einkompilierten Go-Paketen.
	Ungenutzt []lueckeZeile
}

func datum(u int64) string {
	if u <= 0 {
		return "–"
	}
	return zeit(time.Unix(u, 0)) + " Uhr"
}

var u1Text = map[string]string{
	"keine": "keine neue Freigabe", "geplant": "geplant", "installiert": "erfolgreich installiert",
	"zurueckgestellt": "zurückgestellt", "zurueckgenommen": "fehlgeschlagen, auf den vorherigen Stand zurückgenommen",
	"offen": "fehlgeschlagen, Rücknahme nicht vollständig", "fehler": "fehlgeschlagen",
}

var ncZustand = map[string]string{
	"keine": "aktuell", "installiert": "aktualisiert", "zurueckgestellt": "zurückgestellt",
	"zurueckgenommen": "fehlgeschlagen, auf den vorherigen Stand zurückgenommen",
	"offen":           "fehlgeschlagen, Rücknahme nicht vollständig", "fehler": "fehlgeschlagen",
}

// ncText beschreibt ein Nextcloud-Update (Versionen, Zustand, Grund oder Schritt).
func ncText(n nextcloud.UpdateErgebnis) string {
	t := ncZustand[n.Zustand]
	switch {
	case n.Zustand == "keine" && n.Von != "":
		t += " (" + n.Von + ")"
	case n.Nach != "" && n.Nach != n.Von:
		t += " (" + n.Von + " → " + n.Nach + ")"
	case n.Von != "":
		t += " (" + n.Von + ")"
	}
	if n.Notizen != "" && n.Zustand != "keine" {
		t += ", Notizen " + n.Notizen
	}
	g := n.Schritt
	if g == "" {
		g = n.Grund
	}
	if x := ereignis.NCGrund[g]; x != "" {
		t += ": " + x
	}
	return t
}

var u2Text = map[string]string{
	"keine": "keine Updates verfügbar", "installiert": "installiert", "zurueckgestellt": "zurückgestellt", "fehler": "fehlgeschlagen",
}

func (s *Server) updatesDaten(ctx context.Context) (updatesDaten, int) {
	var d updatesDaten
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	r, err := s.cfg.Broker(ctx, "status.updates", nil)
	if err != nil || !r.OK {
		d.BrokerFehler = true
		return d, 0
	}
	b, _ := json.Marshal(r.Daten)
	var u updatesRoh
	if json.Unmarshal(b, &u) != nil {
		d.BrokerFehler = true
		return d, 0
	}
	now := s.cfg.Now()
	d.Testbuild = u.Testbuild
	d.Verzoegerung, d.Uhrzeit, d.LueckeAktiv, d.Fehlgeschlagen = u.VerzoegerungTage, u.Uhrzeit, u.LueckeAktiv, u.Fehlgeschlagen
	for i := 0; i <= 30; i++ {
		d.Tage = append(d.Tage, i)
	}
	for h := 0; h < 24; h++ {
		d.Uhrzeiten = append(d.Uhrzeiten, fmt.Sprintf("%02d:00", h), fmt.Sprintf("%02d:30", h))
	}
	if st := u.Stand; st != nil {
		d.Installiert, d.InstVeroeff = st.Installiert, datum(st.InstalliertVeroeff)
		d.LetztePruefung = datum(st.LetztePruefung)
		if st.LetzterZustand != "" && st.LetzterZustand != "ok" {
			d.LetztePruefung += " (Quelle nicht erreichbar)"
		}
		if st.FehlgeschlagenInFolge >= 3 {
			d.PruefHinweis = "Die Updateprüfung ist mehrmals nacheinander fehlgeschlagen. Bitte die Freigabelage beim Herausgeber über einen unabhängigen Weg prüfen."
		}
		neueste := st.InstalliertVeroeff
		for _, k := range u.Kandidaten {
			if k.Veroeffentlicht > neueste {
				neueste = k.Veroeffentlicht
			}
		}
		if neueste > 0 && now.Sub(time.Unix(neueste, 0)) > 180*24*time.Hour {
			d.PruefHinweis = "Die neueste gefundene Freigabe ist älter als 180 Tage. Bitte die Freigabelage beim Herausgeber prüfen; das blockiert nichts."
		}
	}
	for _, k := range u.Kandidaten {
		d.Kandidaten = append(d.Kandidaten, zeileKV{k.Version, "veröffentlicht " + datum(k.Veroeffentlicht) + ", hier geprüft seit " + datum(k.ErstmalsGeprueft), ""})
	}
	if t := u.Termin; t != nil {
		d.Termin = "Automatische Installation von " + t.Version + " am " + datum(t.Zeit)
		if t.Obergrenze {
			d.Termin += " (30-Tage-Obergrenze ab der ältesten gefundenen Freigabe)"
		}
		d.Termin += "."
	}
	if u.U2 != nil {
		e := u.U2.Ergebnis
		d.U2 = datum(u.U2.Zeit) + ": " + u2Text[e.Zustand]
		if e.Pakete > 0 {
			d.U2 += fmt.Sprintf(" (%d Pakete)", e.Pakete)
		}
		d.U2Klasse = map[string]string{"keine": "gut", "installiert": "gut", "zurueckgestellt": "warn"}[e.Zustand]
		if d.U2Klasse == "" {
			d.U2Klasse = "schlecht"
		}
		d.U2Befunde = e.Befunde
	} else {
		d.U2, d.U2Klasse = "noch kein Wartungslauf", "warn"
	}
	if n := u.Nextcloud; n != nil {
		d.NC, d.NCKlasse = datum(n.Zeit)+": "+ncText(n.Ergebnis), map[string]string{"keine": "gut", "installiert": "gut", "zurueckgestellt": "warn"}[n.Ergebnis.Zustand]
		if d.NCKlasse == "" {
			d.NCKlasse = "schlecht"
		}
	}
	if srv, notes, ok := strings.Cut(u.NextcloudGesperrt, "/"); ok && srv != "" {
		d.NCGesperrt = "Nextcloud " + srv
		if notes != "" {
			d.NCGesperrt += " mit Notizen " + notes
		}
	}
	// Letzter abgeschlossener oder laufender Updateauftrag.
	var letzter *job.Job
	for _, j := range []*job.Job{u.JobWartung, u.JobSofort} {
		if j != nil && (letzter == nil || j.Erstellt > letzter.Erstellt) {
			letzter = j
		}
	}
	refresh := 0
	if letzter != nil {
		if !job.IsFinal(letzter.Zustand) {
			d.Laeuft = letzter
			if letzter.Schritt < len(job.WartungSchritte) {
				d.LaeuftSchritt = fmt.Sprintf("Schritt %d von %d: %s", letzter.Schritt+1, len(job.WartungSchritte), job.WartungSchritte[letzter.Schritt])
			}
			if letzter.Fortschritt > 0 {
				d.LaeuftProzent = letzter.Fortschritt / 10
			}
			if letzter.Herzschlag > 0 && now.Sub(time.Unix(letzter.Herzschlag, 0)) > job.OhneRueckmeldung {
				d.OhneRueckm = dauerText(now.Unix() - letzter.Herzschlag)
			}
			d.Unterbrechung = unterbrechung(letzter.Schritt)
			refresh = 5
		} else {
			var e struct {
				U1 struct {
					Zustand, Version, Grund string
					Frei, Noetig            uint64
					Befunde                 []string
				}
				Nextcloud nextcloud.UpdateErgebnis
				Neustart  bool
			}
			json.Unmarshal([]byte(letzter.Ergebnis), &e)
			// Hinweis auf den Neustart nur kurz nach dem Lauf.
			d.Neustart = e.Neustart && letzter.Beendet > 0 && now.Sub(time.Unix(letzter.Beendet, 0)) < 10*time.Minute
			d.LetzterLauf = datum(letzter.Erstellt) + ": " + job.ZustandText[letzter.Zustand]
			if t := u1Text[e.U1.Zustand]; t != "" {
				d.LetzterLauf += "; FamilienWölkchen: " + t
				if e.U1.Version != "" && e.U1.Zustand != "keine" {
					d.LetzterLauf += " (" + e.U1.Version + ")"
				}
				if g := ereignis.UpdateGrund[e.U1.Grund]; g != "" && e.U1.Zustand == "zurueckgestellt" {
					d.LetzterLauf += ": " + g
				}
				if e.U1.Noetig > 0 {
					d.LetzterLauf += ", frei " + bedarf.GBText(e.U1.Frei) + ", nötig " + bedarf.GBText(e.U1.Noetig)
				}
				if len(e.U1.Befunde) > 0 {
					d.LetzterLauf += " – " + strings.Join(e.U1.Befunde, "; ")
				}
			}
			if z := e.Nextcloud.Zustand; z != "" && z != "keine" {
				d.LetzterLauf += "; Nextcloud: " + ncText(e.Nextcloud)
			}
			if letzter.Fehlercode != "" {
				d.LetzterLauf += " – Code " + letzter.Fehlercode
			}
			d.LetzterKlasse = map[string]string{job.Succeeded: "gut", job.Cancelled: "warn"}[letzter.Zustand]
			if d.LetzterKlasse == "" {
				d.LetzterKlasse = "schlecht"
			}
		}
	}
	// Lückenabgleich: Fehler sind nie eine Entwarnung.
	switch {
	case !u.LueckeAktiv:
		d.LueckeStand, d.LueckeKlasse = "nicht geprüft (abgeschaltet)", "warn"
	case u.Luecke == nil || len(u.Luecke.Ergebnisse) == 0:
		d.LueckeStand, d.LueckeKlasse = "noch nicht geprüft", "warn"
	default:
		betroffen, fehler := 0, 0
		for _, e := range u.Luecke.Ergebnisse {
			switch e.Zustand {
			case "betroffen":
				betroffen++
				z := lueckeZeile{Name: e.Name, Version: e.Version, IDs: strings.Join(e.IDs, ", "), Schwere: e.Schwere, Komponente: e.Komponente}
				z.Abhilfe, z.PerUpdate = luecke.Abhilfe(e, u.Luecke.Stand.Kandidat, u.Luecke.Stand.Geprueft)
				d.Luecken = append(d.Luecken, z)
			case "fehler":
				fehler++
			}
			if len(e.Ungenutzt) > 0 {
				d.Ungenutzt = append(d.Ungenutzt, lueckeZeile{Name: e.Name, Version: e.Version, IDs: strings.Join(e.Ungenutzt, ", "), Komponente: e.Komponente})
			}
		}
		// Funde, die ein Update auf dem Server behebt, zuerst.
		sort.SliceStable(d.Luecken, func(i, j int) bool { return d.Luecken[i].PerUpdate && !d.Luecken[j].PerUpdate })
		stand := "geprüft " + datum(u.Luecke.Geprueft) + ": "
		switch {
		case fehler > 0:
			d.LueckeStand, d.LueckeKlasse = stand+"Abgleich fehlgeschlagen – das ist keine Entwarnung", "schlecht"
		case betroffen > 0:
			d.LueckeStand, d.LueckeKlasse = stand+fmt.Sprintf("%d Bestandteile betroffen", betroffen), "schlecht"
		default:
			d.LueckeStand, d.LueckeKlasse = stand+fmt.Sprintf("keine bekannte Lücke in %d Bestandteilen", len(u.Luecke.Ergebnisse)), "gut"
		}
	}
	return d, refresh
}

// unterbrechung beschreibt die erwartete Pause der Verwaltung je Schritt.
func unterbrechung(schritt int) string {
	switch {
	case schritt < job.WSCheckpoint:
		return "Ab dem Wartungscheckpoint hält der Server die Verwaltung bis zur Prüfung des Ergebnisses an. Diese Seite wartet dann und zeigt den Stand, sobald er wieder antwortet."
	case schritt <= job.WSPruefen:
		return "Die Verwaltung ist bis zur Prüfung des Ergebnisses angehalten. Diese Seite wartet und zeigt den Stand, sobald der Server wieder antwortet."
	}
	return "Nach Debian-Updates startet der Server womöglich eine Minute nach dem Abschluss einmal neu."
}

func (s *Server) updatesSeite(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.adminVoll(w, r)
	if !ok {
		return
	}
	d, refresh := s.updatesDaten(r.Context())
	w.Header().Set("Content-Security-Policy", cspSkript)
	s.renderSeite(w, http.StatusOK, "updates", seite{Titel: "Updates", Daten: d, Refresh: refresh, UpdateSkript: d.Laeuft != nil}, ss)
}

// updatesStand liefert den Stand eines laufenden Updates für updates.js.
// Ohne gültige Anmeldung antwortet sie mit 401 statt einer Weiterleitung:
// Nach einem Neustart der Verwaltung sind die Sitzungen beendet.
func (s *Server) updatesStand(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Dienst != "admin" {
		http.NotFound(w, r)
		return
	}
	if ss, _ := s.sitzung(r); ss == nil || ss.Stufe != StufeVoll {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	d, _ := s.updatesDaten(r.Context())
	if d.BrokerFehler {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	out := map[string]any{"laeuft": d.Laeuft != nil}
	if d.Laeuft != nil {
		out["schritt"], out["prozent"], out["ohne_rueckmeldung"], out["unterbrechung"] = d.LaeuftSchritt, d.LaeuftProzent, d.OhneRueckm, d.Unterbrechung
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}

// adminSensibel verlangt zusätzlich eine höchstens fünf Minuten alte Bestätigung.
func (s *Server) adminSensibel(w http.ResponseWriter, r *http.Request, felder ...string) (*Sitzung, map[string]string, bool) {
	ss, f, ok := s.adminPost(w, r, felder...)
	if !ok {
		return nil, nil, false
	}
	if !s.frisch(ss) {
		ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach unter „Updates“ die Aktion erneut auslösen."
		s.zurBestaetigung(w, r, ss)
		return nil, nil, false
	}
	return ss, f, true
}

func (s *Server) updatesSofort(w http.ResponseWriter, r *http.Request) {
	ss, _, ok := s.adminSensibel(w, r)
	if !ok {
		return
	}
	if _, ok := s.brokerOK(r.Context(), "job.starten", map[string]string{"art": "update-sofort"}); !ok {
		ss.Hinweis = "Das Update konnte nicht gestartet werden (Systembroker nicht erreichbar)."
	} else {
		ss.Hinweis = "Gestartet: Neue Freigaben werden geprüft und die höchste gültige sofort installiert, danach die Debian-Updates."
	}
	redirect(w, r, "/updates")
}

func (s *Server) updatesVerzoegerung(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminSensibel(w, r, "tage")
	if !ok {
		return
	}
	n, err := strconv.Atoi(f["tage"])
	if err != nil || n < 0 || n > 30 {
		s.fehler(w, r, http.StatusBadRequest, "Die Wartezeit muss zwischen 0 und 30 Tagen liegen.")
		return
	}
	if _, ok := s.brokerOK(r.Context(), "updates.verzoegerung", map[string]int{"tage": n}); ok {
		ss.Hinweis = "Wartezeit gespeichert."
	} else {
		ss.Hinweis = "Nicht gespeichert (Systembroker nicht erreichbar)."
	}
	redirect(w, r, "/updates")
}

func (s *Server) updatesUhrzeit(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "uhrzeit")
	if !ok {
		return
	}
	if !uhrzeitGueltig(f["uhrzeit"]) {
		s.fehler(w, r, http.StatusBadRequest, "Ungültige Uhrzeit.")
		return
	}
	if _, ok := s.brokerOK(r.Context(), "updates.uhrzeit", map[string]string{"uhrzeit": f["uhrzeit"]}); ok {
		ss.Hinweis = "Uhrzeit des Wartungslaufs gespeichert."
	} else {
		ss.Hinweis = "Nicht gespeichert (Systembroker nicht erreichbar)."
	}
	redirect(w, r, "/updates")
}

func uhrzeitGueltig(u string) bool {
	if len(u) != 5 || u[2] != ':' || (u[3:] != "00" && u[3:] != "30") {
		return false
	}
	h, err := strconv.Atoi(u[:2])
	return err == nil && h >= 0 && h <= 23
}

func (s *Server) updatesLuecke(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "an")
	if !ok {
		return
	}
	if f["an"] != "ja" && f["an"] != "nein" {
		s.fehler(w, r, http.StatusBadRequest, "Ungültige Auswahl.")
		return
	}
	// Abschalten schwächt die Überwachung: nur mit frischer Bestätigung.
	if f["an"] == "nein" && !s.frisch(ss) {
		ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach unter „Updates“ die Aktion erneut auslösen."
		s.zurBestaetigung(w, r, ss)
		return
	}
	if _, ok := s.brokerOK(r.Context(), "luecke.aktiv", map[string]bool{"an": f["an"] == "ja"}); ok {
		ss.Hinweis = "Gespeichert."
		if f["an"] == "ja" {
			s.brokerOK(r.Context(), "job.starten", map[string]string{"art": "lueckenabgleich"})
			ss.Hinweis = "Eingeschaltet; der Abgleich läuft jetzt einmal."
		}
	} else {
		ss.Hinweis = "Nicht gespeichert (Systembroker nicht erreichbar)."
	}
	redirect(w, r, "/updates")
}
