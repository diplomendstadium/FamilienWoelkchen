package verwaltung

import (
	"bytes"
	"html/template"
	"net/http"
	"time"
	_ "time/tzdata" // Europe/Berlin auch ohne Zeitzonendaten des Systems

	"github.com/diplomendstadium/FamilienWoelkchen/internal/erscheinungsbild"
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

var seiten = []string{"anmelden", "faktor", "passwort", "totp", "codes", "konto", "bestaetigen", "uebersicht", "fehler", "selbsttest", "benachrichtigungen", "updates", "sicherung", "nextcloud", "etherpad", "lernen", "torfreigaben", "xmpp", "xmpp_zugang", "abkuerzung",
	"vpn", "vpn_neu", "vpn_fertig", "vpn_geraet", "vpn_dns", "vpn_anleitungen", "vpn_anbieter",
	"mail", "mail_domain", "mail_postfach", "mail_zugang", "mail_testliste", "mail_testblock",
	"tordateien", "tordateien_neu",
	"gps", "gps_geraete", "gps_zugang", "gpskomponente"}

func (s *Server) loadTemplates() error {
	base, err := template.ParseFS(webFS, "web/layout.html")
	if err != nil {
		return err
	}
	erscheinungsbild.MitRegen(base)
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
	// Zugang ist der Name des Zugangs für „account-reset“ (wie die
	// Unterdomain: tor statt tordateien).
	Zugang  string
	Voll    bool
	Sitzung bool
	CSRF    string
	Fehler  string
	Hinweis string
	Daten   any
	// Refresh lädt die Seite nach so vielen Sekunden neu (begrenztes Polling
	// laufender Aufträge ohne JavaScript).
	Refresh int
	// Skript bindet die Skripte der VPN-Oberfläche ein (eigene CSP).
	Skript bool
	// UpdateSkript bindet die Anzeige laufender Updates ein (eigene CSP);
	// Refresh gilt dann nur ohne Skript.
	UpdateSkript bool
	// TorSkript bindet Verschlüsselung und Upload der Tor-Freigaben ein
	// (eigene CSP).
	TorSkript bool
	// GPSSkript bindet die Karte ein (eigene CSP).
	GPSSkript bool
}

func (s *Server) render(w http.ResponseWriter, status int, name, titel string, ss *Sitzung, fehler string, daten any) {
	s.renderRefresh(w, status, name, titel, ss, fehler, daten, 0)
}

// renderSkript rendert eine Seite mit den Skripten der VPN-Oberfläche; der
// Aufrufer setzt vorher die CSP mit script-src 'self'.
func (s *Server) renderSkript(w http.ResponseWriter, status int, name, titel string, ss *Sitzung, fehler string, daten any) {
	s.renderSeite(w, status, name, seite{Titel: titel, Fehler: fehler, Daten: daten, Skript: true}, ss)
}

func (s *Server) renderRefresh(w http.ResponseWriter, status int, name, titel string, ss *Sitzung, fehler string, daten any, refresh int) {
	s.renderSeite(w, status, name, seite{Titel: titel, Fehler: fehler, Daten: daten, Refresh: refresh}, ss)
}

func (s *Server) renderSeite(w http.ResponseWriter, status int, name string, p seite, ss *Sitzung) {
	p.Dienst, p.DienstTitel, p.Zugang = s.cfg.Dienst, DienstTitel[s.cfg.Dienst], Unterdomain(s.cfg.Dienst)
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

// Stil liefert das gemeinsame Stylesheet eines Erscheinungsbilds (SPEC.md
// 10.1) für Startseite, Verwaltung und Etherpad-Startseite: die
// Neon-Werkstatt, für Matrix diese mit Änderungen und Zeichenregen dahinter,
// oder den Farbblock einer schlichten Fassung vor deren gemeinsamem
// Aufbau. Unbekannte Werte ergeben den Standard.
func Stil(bild string) []byte {
	switch erscheinungsbild.Normal(bild) {
	case erscheinungsbild.Hell:
		return stilAus("web/schlicht-hell.css", "web/schlicht.css")
	case erscheinungsbild.Dunkel:
		return stilAus("web/schlicht-dunkel.css", "web/schlicht.css")
	case erscheinungsbild.Matrix:
		return stilAus("web/stil.css", "web/matrix.css", "web/matrix-regen.css")
	}
	return stilAus("web/stil.css")
}

func stilAus(dateien ...string) []byte {
	teile := make([][]byte, len(dateien))
	for i, d := range dateien {
		teile[i], _ = webFS.ReadFile(d)
	}
	return bytes.Join(teile, []byte("\n"))
}
