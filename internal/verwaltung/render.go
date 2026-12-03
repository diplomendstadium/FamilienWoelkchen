package verwaltung

import (
	"bytes"
	"html/template"
	"net/http"
	"time"
	_ "time/tzdata" // Europe/Berlin auch ohne Zeitzonendaten des Systems
)

var berlin = func() *time.Location {
	l, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		panic(err)
	}
	return l
}()

// zeit formatiert deutsch in Europe/Berlin (T22).
func zeit(t time.Time) string { return t.In(berlin).Format("02.01.2006, 15:04") }

var seiten = []string{"anmelden", "faktor", "passwort", "totp", "codes", "konto", "bestaetigen", "uebersicht", "fehler", "selbsttest", "benachrichtigungen", "updates", "sicherung", "nextcloud", "etherpad"}

func (s *Server) loadTemplates() error {
	base, err := template.ParseFS(webFS, "web/layout.html")
	if err != nil {
		return err
	}
	s.tpl = map[string]*template.Template{}
	for _, name := range seiten {
		t, err := base.Clone()
		if err != nil {
			return err
		}
		if _, err := t.ParseFS(webFS, "web/"+name+".html"); err != nil {
			return err
		}
		s.tpl[name] = t
	}
	return nil
}

// seite sind die Daten jeder Seite.
type seite struct {
	Titel       string
	Dienst      string
	DienstTitel string
	Voll        bool
	Sitzung     bool
	CSRF        string
	Fehler      string
	Hinweis     string
	Daten       any
	// Refresh lädt die Seite nach so vielen Sekunden neu (begrenztes Polling
	// laufender Aufträge ohne JavaScript).
	Refresh int
}

func (s *Server) render(w http.ResponseWriter, status int, name, titel string, ss *Sitzung, fehler string, daten any) {
	s.renderRefresh(w, status, name, titel, ss, fehler, daten, 0)
}

func (s *Server) renderRefresh(w http.ResponseWriter, status int, name, titel string, ss *Sitzung, fehler string, daten any, refresh int) {
	p := seite{Titel: titel, Dienst: s.cfg.Dienst, DienstTitel: DienstTitel[s.cfg.Dienst], Fehler: fehler, Daten: daten, Refresh: refresh}
	if ss != nil {
		p.Sitzung = true
		p.Voll = ss.Stufe == StufeVoll
		p.CSRF = ss.CSRF
		p.Hinweis = ss.Hinweis
		ss.Hinweis = ""
	}
	var buf bytes.Buffer
	if err := s.tpl[name].ExecuteTemplate(&buf, "layout", p); err != nil {
		s.cfg.Logf("Vorlage %s: Fehler", name)
		http.Error(w, "Interner Fehler", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write(buf.Bytes())
}

// fehler zeigt eine einfache Fehlerseite mit fester Meldung.
func (s *Server) fehler(w http.ResponseWriter, r *http.Request, status int, msg string) {
	s.render(w, status, "fehler", "Das hat nicht geklappt", nil, msg, nil)
}

// Stil liefert das gemeinsame Stylesheet (auch für die Startseite).
func Stil() []byte {
	b, _ := webFS.ReadFile("web/stil.css")
	return b
}
