package verwaltung

// Komponenten aus dem Adminbereich ändern (SPEC.md 3.3.1, 10.3): Etherpad
// wieder wählen und das Nextcloud-Volume vergrößern. Beides läuft als Auftrag
// des Jobausführers; die Seiten zeigen den letzten Auftrag und laden sich
// neu, solange er läuft.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
)

// auftragAnzeige bewertet den letzten Auftrag einer Art.
type auftragAnzeige struct {
	Laeuft       bool
	Text, Klasse string
	Befunde      []string
}

// anwahlAnzeige beschreibt den letzten Auftrag „Etherpad wieder wählen“.
func anwahlAnzeige(j *job.Job, domain string) auftragAnzeige {
	var a auftragAnzeige
	if j == nil {
		return a
	}
	switch {
	case !job.IsFinal(j.Zustand):
		a.Laeuft, a.Klasse, a.Text = true, "warn", "Etherpad wird eingerichtet … Das dauert einige Minuten; die Seite aktualisiert sich selbst."
	case j.Zustand != job.Failed:
	case j.Fehlercode == "ETHERPAD_VORPRUEFUNG":
		a.Klasse, a.Text = "schlecht", "Die Vorprüfung ist nicht bestanden; es wurde nichts verändert. Meist fehlt der DNS-Eintrag für pad."+domain+" oder er ist noch nicht überall angekommen:"
		var e struct {
			Befunde []string `json:"befunde"`
		}
		if jsonLesen(j.Ergebnis, &e) {
			a.Befunde = e.Befunde
		}
	case j.Fehlercode == "ETHERPAD_NETZAENDERUNG":
		a.Klasse, a.Text = "schlecht", "Die Einrichtung würde Firewall oder SSH ändern und lief deshalb nicht. Abhilfe: im Terminal sudo familienwoelkchen install --mit-etherpad ausführen."
	default:
		a.Klasse, a.Text = "schlecht", "Die Einrichtung ist fehlgeschlagen (Code "+j.Fehlercode+"). Nach der Abhilfe kannst du Etherpad hier erneut wählen; im Terminal zeigt sudo familienwoelkchen install --mit-etherpad alle Einzelheiten."
		var e struct {
			Befunde []string `json:"befunde"`
		}
		if jsonLesen(j.Ergebnis, &e) {
			a.Befunde = e.Befunde
		}
	}
	return a
}

// vergroesserungAnzeige beschreibt den letzten Auftrag „Nextcloud-Speicher vergrößern“.
func vergroesserungAnzeige(j *job.Job) auftragAnzeige {
	var a auftragAnzeige
	if j == nil {
		return a
	}
	switch {
	case !job.IsFinal(j.Zustand):
		a.Laeuft, a.Klasse, a.Text = true, "warn", "Der Speicher wird vergrößert … Nextcloud bleibt dabei nutzbar; die Seite aktualisiert sich selbst."
	case j.Zustand == job.Succeeded:
		var e struct{ Vorher, Nachher uint64 }
		if jsonLesen(j.Ergebnis, &e) && e.Nachher > 0 {
			a.Klasse, a.Text = "gut", fmt.Sprintf("Zuletzt vergrößert am %s von %s auf %s.", datum(j.Beendet), nextcloud.GBText(e.Vorher), nextcloud.GBText(e.Nachher))
		}
	case j.Zustand == job.Failed && j.Fehlercode == "VERGROESSERUNG_KEIN_PLATZ":
		a.Klasse, a.Text = "schlecht", "Die letzte Vergrößerung lief nicht: Inzwischen ist auf der Festplatte nicht mehr genug Platz frei. Es wurde nichts verändert."
	case j.Zustand == job.Failed:
		a.Klasse, a.Text = "schlecht", "Die letzte Vergrößerung ist fehlgeschlagen (Code "+j.Fehlercode+"). Abhilfe: im Terminal sudo familienwoelkchen diagnose nextcloud ansehen."
	}
	return a
}

// etherpadWaehlen startet „Etherpad wieder wählen“ (SPEC.md 3.3.1). Verlangt
// eine frische Bestätigung und das Häkchen für den DNS-Eintrag.
func (s *Server) etherpadWaehlen(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "dns", "trotz")
	if !ok {
		return
	}
	if f["dns"] != "ja" {
		ss.Hinweis = "Bitte bestätigen, dass der DNS-Eintrag für pad. gesetzt ist."
		redirect(w, r, "/etherpad")
		return
	}
	if s.waehlenTrotzPlatz(w, r, ss, "etherpad", f["trotz"], "/etherpad") {
		return
	}
	if !s.frisch(ss) {
		ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach Etherpad erneut wählen."
		s.zurBestaetigung(w, r, ss)
		return
	}
	if _, ok := s.brokerOK(r.Context(), "job.starten", map[string]string{"art": "etherpad-anwahl"}); !ok {
		ss.Hinweis = "Die Einrichtung konnte nicht gestartet werden, etwa weil gerade ein Update oder eine Sicherung läuft. Bitte später erneut versuchen."
	} else {
		ss.Hinweis = "Etherpad wird eingerichtet. Zuerst läuft die Vorprüfung; scheitert sie, steht hier der Grund."
	}
	redirect(w, r, "/etherpad")
}

// nextcloudVergroessern startet die Vergrößerung des Nextcloud-Volumes
// (SPEC.md 10.3). Verlangt eine frische Bestätigung und das Häkchen, dass
// Verkleinern später nicht möglich ist.
func (s *Server) nextcloudVergroessern(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "gb", "verstanden")
	if !ok {
		return
	}
	gb, err := strconv.Atoi(strings.TrimSpace(f["gb"]))
	d := s.nextcloudDaten(r.Context())
	switch {
	case f["verstanden"] != "ja":
		ss.Hinweis = "Bitte bestätigen, dass sich der Speicher später nicht verkleinern lässt."
	case d.BrokerFehler || !d.Installiert || !d.VMoeglich:
		ss.Hinweis = "Eine Vergrößerung ist gerade nicht möglich."
	case err != nil || gb < 1 || gb > d.VMaxGB:
		ss.Hinweis = fmt.Sprintf("Bitte eine ganze Zahl von 1 bis %d GB angeben.", d.VMaxGB)
	case !s.frisch(ss):
		ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach die Vergrößerung erneut auslösen."
		s.zurBestaetigung(w, r, ss)
		return
	default:
		if _, ok := s.brokerOK(r.Context(), "nextcloud.vergroessern", map[string]int{"gb": gb}); !ok {
			ss.Hinweis = "Die Vergrößerung konnte nicht gestartet werden, etwa weil gerade ein Update oder eine Sicherung läuft. Bitte später erneut versuchen."
		} else {
			ss.Hinweis = fmt.Sprintf("Der Speicher wird um %d GB vergrößert. Nextcloud bleibt dabei nutzbar.", gb)
		}
	}
	redirect(w, r, "/nextcloud#speicher")
}

// jsonLesen liest ein Auftragsergebnis; leer oder ungültig ergibt false.
func jsonLesen(s string, v any) bool {
	return s != "" && json.Unmarshal([]byte(s), v) == nil
}
