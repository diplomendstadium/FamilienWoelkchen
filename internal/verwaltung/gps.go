package verwaltung

// Verwaltung der Komponente GPS unter gps.HAUPTDOMAIN (SPEC.md 10.8): Karte
// aller Geräte, Verlauf der letzten 24 Stunden, Freigabelinks und Geräte.
// Die Daten hält der Ortungsdienst; diese Oberfläche speichert keine
// Standorte.

import (
	"context"
	"errors"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/gps"
)

// Ortung ist, was die Oberfläche vom Ortungsdienst braucht (im Test
// ersetzbar).
type Ortung interface {
	Stand(ctx context.Context) (gps.Stand, error)
	Verlauf(ctx context.Context, id string) ([]gps.Punkt, error)
	Anlegen(ctx context.Context, name string) (gps.Neu, error)
	NeuesPasswort(ctx context.Context, id string) (gps.Neu, error)
	Aendern(ctx context.Context, aktion, id, name string) error
	Freigeben(ctx context.Context, id string, stunden int) (gps.Freigabe, error)
	Beenden(ctx context.Context, token string) error
	Kachel(ctx context.Context, z, x, y string, w http.ResponseWriter)
}

// passiv sind Abfragen, die eine offene Kartenseite von selbst stellt: Sie
// verlängern die Sitzung nicht, damit sie bei Untätigkeit endet (SPEC.md 7.4).
func (s *Server) passiv(r *http.Request) bool {
	return s.cfg.Dienst == DienstGPS && (r.URL.Path == "/stand" || strings.HasPrefix(r.URL.Path, "/verlauf/") || strings.HasPrefix(r.URL.Path, "/kachel/"))
}

func (s *Server) gpsNicht(w http.ResponseWriter) bool {
	if s.cfg.Dienst == DienstGPS {
		return false
	}
	s.render(w, http.StatusNotFound, "fehler", "Seite nicht gefunden", nil, "", nil)
	return true
}

func (s *Server) gpsVoll(w http.ResponseWriter, r *http.Request) (*Sitzung, bool) {
	if s.gpsNicht(w) {
		return nil, false
	}
	ss, _, ok := s.need(w, r, StufeVoll)
	return ss, ok
}

func (s *Server) gpsPost(w http.ResponseWriter, r *http.Request, felder ...string) (*Sitzung, map[string]string, bool) {
	if s.gpsNicht(w) {
		return nil, nil, false
	}
	ss, _, f, ok := s.needPost(w, r, felder, StufeVoll)
	return ss, f, ok
}

// gpsAPI prüft die Sitzung für die Abfragen des Skripts; ohne Sitzung
// antwortet es mit 401 statt einer Weiterleitung. Die Sitzung wird sofort
// wieder freigegeben: Kacheln lädt der Browser gleichzeitig.
func (s *Server) gpsAPI(w http.ResponseWriter, r *http.Request) bool {
	if s.gpsNicht(w) {
		return false
	}
	ss, _ := s.sitzung(r)
	if ss == nil || ss.Stufe != StufeVoll {
		writeJSON(w, http.StatusUnauthorized, apiFehler{"NICHT_ANGEMELDET", "Anmeldung erforderlich"})
		return false
	}
	if rs, ok := r.Context().Value(reqKey{}).(*reqState); ok {
		rs.release()
	}
	return true
}

func gpsMeldung(err error) string {
	var f *gps.Fehler
	if errors.As(err, &f) {
		return f.Meldung
	}
	return "Der Ortungsdienst meldet einen Fehler. Bitte später erneut versuchen."
}

type gpsZeile struct {
	gps.Geraet
	Zuletzt, OSM, Akku string
}

type gpsLink struct {
	gps.Freigabe
	Adresse, Bis string
}

type gpsDaten struct {
	Fehler   string
	Host     string
	Karte    bool
	Zeilen   []gpsZeile
	Links    []gpsLink
	Stunden  []int
	MaxLinks int
	Voll     bool
}

func (s *Server) gpsDaten(ctx context.Context) gpsDaten {
	d := gpsDaten{Host: s.host, Stunden: gps.Stunden, MaxLinks: gps.MaxFreigaben}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	st, err := s.cfg.Ortung.Stand(ctx)
	if err != nil {
		d.Fehler = gpsMeldung(err)
		return d
	}
	d.Karte, d.Voll = st.Karte, len(st.Geraete) >= gps.MaxGeraete
	for _, g := range st.Geraete {
		z := gpsZeile{Geraet: g}
		if g.Ort != nil {
			z.Zuletzt, z.OSM = unixZeit(g.Ort.Zeit), gps.OSMLink(g.Ort.Lat, g.Ort.Lon)
			if g.Ort.Akku >= 0 {
				z.Akku = strconv.Itoa(g.Ort.Akku) + " %"
			}
		}
		d.Zeilen = append(d.Zeilen, z)
	}
	for _, f := range st.Freigaben {
		d.Links = append(d.Links, gpsLink{f, s.origin + "/ort/" + f.Token, unixZeit(f.Ende)})
	}
	return d
}

func (s *Server) gpsStart(w http.ResponseWriter, r *http.Request, ss *Sitzung) {
	w.Header().Set("Content-Security-Policy", gps.CSP)
	s.renderSeite(w, http.StatusOK, "gps", seite{Titel: "Karte", GPSSkript: true, Daten: s.gpsDaten(r.Context())}, ss)
}

func (s *Server) gpsGeraete(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.gpsVoll(w, r)
	if !ok {
		return
	}
	s.render(w, http.StatusOK, "gps_geraete", "Geräte", ss, "", s.gpsDaten(r.Context()))
}

func (s *Server) gpsStand(w http.ResponseWriter, r *http.Request) {
	if !s.gpsAPI(w, r) {
		return
	}
	st, err := s.cfg.Ortung.Stand(r.Context())
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, apiFehler{"ORTUNG", gpsMeldung(err)})
		return
	}
	st.Freigaben = nil // Links stehen nur auf der Seite selbst
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) gpsVerlauf(w http.ResponseWriter, r *http.Request) {
	if !s.gpsAPI(w, r) {
		return
	}
	l, err := s.cfg.Ortung.Verlauf(r.Context(), r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, apiFehler{"ORTUNG", gpsMeldung(err)})
		return
	}
	writeJSON(w, http.StatusOK, l)
}

func (s *Server) gpsKachel(w http.ResponseWriter, r *http.Request) {
	if s.gpsAPI(w, r) {
		s.cfg.Ortung.Kachel(r.Context(), r.PathValue("z"), r.PathValue("x"), r.PathValue("y"), w)
	}
}

// gpsZugangsdaten zeigt Login und Passwort eines Geräts genau einmal.
func (s *Server) gpsZugangsdaten(w http.ResponseWriter, ss *Sitzung, n gps.Neu, neuesGeraet bool) {
	adresse := s.origin + "/pub"
	link := gps.AppLink(adresse, n.Geraet.Login, n.Passwort)
	s.render(w, http.StatusOK, "gps_zugang", "Gerät einrichten", ss, "", struct {
		Name, Login, Passwort, URL string
		Neu                        bool
		AppLink                    template.URL
		QR                         template.HTML
	}{n.Geraet.Name, n.Geraet.Login, n.Passwort, adresse, neuesGeraet,
		template.URL(link), qrSVG(link, "QR-Code zum Einrichten von OwnTracks")})
}

func (s *Server) gpsNeu(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.gpsPost(w, r, "name")
	if !ok {
		return
	}
	n, err := s.cfg.Ortung.Anlegen(r.Context(), f["name"])
	if err != nil {
		ss.Hinweis = gpsMeldung(err)
		redirect(w, r, "/geraeteliste")
		return
	}
	s.gpsZugangsdaten(w, ss, n, true)
}

func (s *Server) gpsAktion(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.gpsPost(w, r, "aktion", "name", "verstanden")
	if !ok {
		return
	}
	id := r.PathValue("id")
	if f["aktion"] == "passwort" {
		n, err := s.cfg.Ortung.NeuesPasswort(r.Context(), id)
		if err == nil {
			s.gpsZugangsdaten(w, ss, n, false)
			return
		}
		ss.Hinweis = gpsMeldung(err)
		redirect(w, r, "/geraeteliste")
		return
	}
	if f["aktion"] == "loeschen" && f["verstanden"] != "ja" {
		ss.Hinweis = "Bitte bestätigen, dass das Gerät mit seinem Verlauf und seinen Links gelöscht wird."
	} else if err := s.cfg.Ortung.Aendern(r.Context(), f["aktion"], id, f["name"]); err != nil {
		ss.Hinweis = gpsMeldung(err)
	} else {
		ss.Hinweis = map[string]string{
			"umbenennen": "Der Name ist geändert; das Login bleibt gleich.",
			"sperren":    "Das Gerät ist angehalten: Standorte und Links sind gelöscht, neue Standorte werden verworfen.",
			"entsperren": "Das Gerät ist wieder eingeschaltet.",
			"loeschen":   "Das Gerät ist mit Verlauf und Links gelöscht.",
		}[f["aktion"]]
	}
	redirect(w, r, "/geraeteliste")
}

func (s *Server) gpsFreigeben(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.gpsPost(w, r, "geraet", "stunden")
	if !ok {
		return
	}
	n, _ := strconv.Atoi(f["stunden"])
	if fr, err := s.cfg.Ortung.Freigeben(r.Context(), f["geraet"], n); err != nil {
		ss.Hinweis = gpsMeldung(err)
	} else {
		ss.Hinweis = "Der Link für " + fr.Name + " steht unten; er gilt bis " + unixZeit(fr.Ende) + "."
	}
	redirect(w, r, "/#links")
}

func (s *Server) gpsBeenden(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.gpsPost(w, r, "token")
	if !ok {
		return
	}
	if err := s.cfg.Ortung.Beenden(r.Context(), f["token"]); err != nil {
		ss.Hinweis = gpsMeldung(err)
	} else {
		ss.Hinweis = "Der Link ist beendet und zeigt nichts mehr."
	}
	redirect(w, r, "/#links")
}
