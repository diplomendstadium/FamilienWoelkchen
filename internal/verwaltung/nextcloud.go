package verwaltung

// Adminseite „Nextcloud“ (SPEC.md 10.2 bis 10.4): Status der Härtungsregeln
// aus der täglichen Prüfung, Datenvolume und Erklärungen; seit v2.1 auch
// Wahl und Abwahl. Kontoverwaltung geschieht in Nextcloud selbst durch
// hausmeister (Gruppenadmin), Notfallwege nur als Root-Befehl.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
)

type ncRegel struct {
	Regel, Text, Klasse string
}

type nextcloudDaten struct {
	BrokerFehler, Installiert bool
	// Wahl (v2.1): Gewaehlt laut Zustand; ohne Wahl Größenwahl und Bedarf.
	Gewaehlt                 bool
	Domain                   string
	Bedarf                   bedarf.Komponente
	WMaxGB, WEmpfohlenGB     int
	WGrund, WFrei, WRest     string
	Anwahl, Abwahl           auftragAnzeige
	HausmeisterFehlt         bool
	Version, Notizen         string
	Adresse                  string
	VolumeText, VolumeKlasse string
	SperreText, SperreKlasse string
	PruefZeit                string
	PruefFehler              bool
	Regeln                   []ncRegel
	// Vergrößern (SPEC.md 10.3): jetzige Größe, Spielraum und letzter Auftrag.
	VMoeglich                      bool
	VGroesse, VFrei, VRest, VGrund string
	VMaxGB, VEmpfohlenGB           int
	VAuftrag                       auftragAnzeige
}

func (s *Server) nextcloudDaten(ctx context.Context) nextcloudDaten {
	var d nextcloudDaten
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	r, err := s.cfg.Broker(ctx, "nextcloud.status", nil)
	if err != nil || !r.OK {
		d.BrokerFehler = true
		return d
	}
	b, _ := json.Marshal(r.Daten)
	var roh struct {
		Installiert bool  `json:"installiert"`
		Gewaehlt    *bool `json:"gewaehlt"`
		Wahl        *struct {
			MaxGB       int    `json:"max_gb"`
			EmpfohlenGB int    `json:"empfohlen_gb"`
			Frei        uint64 `json:"frei"`
			RestMin     uint64 `json:"rest_min"`
			Grund       string `json:"grund"`
		} `json:"wahl"`
		Anwahl      *job.Job `json:"anwahl"`
		Abwahl      *job.Job `json:"abwahl"`
		Version     string   `json:"version"`
		Notizen     string   `json:"notizen"`
		Eingehaengt bool     `json:"eingehaengt"`
		Groesse     uint64   `json:"volume_groesse"`
		Vollst      bool     `json:"volume_vollstaendig"`
		Frei        uint64   `json:"frei"`
		Gesamt      uint64   `json:"gesamt"`
		Sperre      string   `json:"sperre"`
		Pruefung    *struct {
			Zeit   int64  `json:"zeit"`
			Fehler string `json:"fehler"`
		} `json:"pruefung"`
		Vergroesserung *struct {
			Groesse     uint64 `json:"groesse"`
			Frei        uint64 `json:"frei"`
			RestMin     uint64 `json:"rest_min"`
			MaxGB       int    `json:"max_gb"`
			EmpfohlenGB int    `json:"empfohlen_gb"`
			Grund       string `json:"grund"`
		} `json:"vergroesserung"`
		VAuftrag *job.Job `json:"vergroesserung_auftrag"`
		Regeln   []struct {
			Regel    string `json:"regel"`
			OK       bool   `json:"ok"`
			Geprueft bool   `json:"geprueft"`
		} `json:"regeln"`
	}
	if json.Unmarshal(b, &roh) != nil {
		d.BrokerFehler = true
		return d
	}
	d.Installiert, d.Version, d.Notizen = roh.Installiert, roh.Version, roh.Notizen
	// Ein Broker vor v2.1 kennt keine Wahl: dann ist Nextcloud gewählt.
	d.Gewaehlt = roh.Gewaehlt == nil || *roh.Gewaehlt
	d.Bedarf, _ = bedarf.Nach("nextcloud")
	d.Anwahl = ncAnwahlAnzeige(roh.Anwahl, s.cfg.Domain)
	d.Abwahl = ncAbwahlAnzeige(roh.Abwahl)
	if roh.Anwahl != nil && roh.Anwahl.Zustand == job.Succeeded {
		var e struct {
			HausmeisterFehlt bool `json:"hausmeister_fehlt"`
		}
		d.HausmeisterFehlt = jsonLesen(roh.Anwahl.Ergebnis, &e) && e.HausmeisterFehlt
	}
	if w := roh.Wahl; w != nil {
		d.WMaxGB, d.WEmpfohlenGB, d.WGrund = w.MaxGB, w.EmpfohlenGB, w.Grund
		d.WFrei, d.WRest = nextcloud.GBText(w.Frei), nextcloud.GBText(w.RestMin)
	}
	if !roh.Installiert {
		return d
	}
	gib := func(x uint64) string { return fmt.Sprintf("%.1f GiB", float64(x)/(1<<30)) }
	switch {
	case !roh.Eingehaengt || !roh.Vollst:
		d.VolumeKlasse, d.VolumeText = "schlecht", "Datenvolume nicht eingehängt oder Reservierung unvollständig – siehe Selbsttest."
	case roh.Gesamt > 0 && roh.Frei*10 < roh.Gesamt:
		d.VolumeKlasse, d.VolumeText = "warn", fmt.Sprintf("%s von %s frei – fast voll.", gib(roh.Frei), gib(roh.Gesamt))
	default:
		d.VolumeKlasse, d.VolumeText = "gut", fmt.Sprintf("%s von %s frei, fest reserviert.", gib(roh.Frei), gib(roh.Gesamt))
	}
	switch roh.Sperre {
	case "1":
		d.SperreKlasse, d.SperreText = "warn", "Speicherschutz aktiv: Hochladen und Ändern sind gesperrt, Lesen und Löschen gehen weiter."
	case "2":
		d.SperreKlasse, d.SperreText = "schlecht", "Notbetrieb: Nextcloud ist wegen Speichermangels auf dem Server angehalten."
	default:
		d.SperreKlasse, d.SperreText = "gut", "Normalbetrieb."
	}
	if v := roh.Vergroesserung; v != nil {
		d.VGroesse, d.VFrei, d.VRest, d.VGrund = nextcloud.GBText(v.Groesse), nextcloud.GBText(v.Frei), nextcloud.GBText(v.RestMin), v.Grund
		d.VMaxGB, d.VEmpfohlenGB = v.MaxGB, v.EmpfohlenGB
		d.VMoeglich = v.Grund == "" && v.MaxGB >= 1
	}
	d.VAuftrag = vergroesserungAnzeige(roh.VAuftrag)
	if d.VAuftrag.Laeuft {
		d.VMoeglich = false
	}
	if roh.Pruefung != nil {
		d.PruefZeit, d.PruefFehler = datum(roh.Pruefung.Zeit), roh.Pruefung.Fehler != ""
	}
	for _, x := range roh.Regeln {
		z := ncRegel{Regel: x.Regel}
		switch {
		case !x.Geprueft:
			z.Klasse, z.Text = "warn", "noch nicht geprüft"
		case x.OK:
			z.Klasse, z.Text = "gut", "eingehalten"
		default:
			z.Klasse, z.Text = "schlecht", "Abweichung"
		}
		d.Regeln = append(d.Regeln, z)
	}
	return d
}

func (s *Server) nextcloudSeite(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.adminVoll(w, r)
	if !ok {
		return
	}
	d := s.nextcloudDaten(r.Context())
	d.Adresse = "https://cloud." + s.cfg.Domain + "/"
	d.Domain = s.cfg.Domain
	refresh := 0
	if d.VAuftrag.Laeuft || d.Anwahl.Laeuft || d.Abwahl.Laeuft {
		refresh = 5
	}
	s.renderRefresh(w, http.StatusOK, "nextcloud", "Nextcloud", ss, "", d, refresh)
}

// ncAnwahlAnzeige beschreibt den letzten Auftrag „Nextcloud wählen“.
func ncAnwahlAnzeige(j *job.Job, domain string) auftragAnzeige {
	var a auftragAnzeige
	if j == nil {
		return a
	}
	befunde := func() {
		var e struct {
			Befunde []string `json:"befunde"`
		}
		if jsonLesen(j.Ergebnis, &e) {
			a.Befunde = e.Befunde
		}
	}
	switch {
	case !job.IsFinal(j.Zustand):
		a.Laeuft, a.Klasse, a.Text = true, "warn", "Nextcloud wird eingerichtet … Das dauert etwa zehn Minuten; die Seite aktualisiert sich selbst."
	case j.Zustand != job.Failed:
	case j.Fehlercode == "NEXTCLOUD_VORPRUEFUNG":
		a.Klasse, a.Text = "schlecht", "Die Vorprüfung ist nicht bestanden; es wurde nichts verändert. Meist fehlt der DNS-Eintrag für cloud."+domain+" oder er ist noch nicht überall angekommen:"
		befunde()
	case j.Fehlercode == "NEXTCLOUD_RAM":
		a.Klasse, a.Text = "schlecht", "Nextcloud passt nicht mehr in den Arbeitsspeicher; es wurde nichts verändert."
		befunde()
	case j.Fehlercode == "NEXTCLOUD_NETZAENDERUNG":
		a.Klasse, a.Text = "schlecht", "Die Einrichtung würde Firewall oder SSH ändern und lief deshalb nicht. Abhilfe: im Terminal sudo familienwoelkchen install --mit-nextcloud ausführen."
	default:
		a.Klasse, a.Text = "schlecht", "Die Einrichtung ist fehlgeschlagen (Code "+j.Fehlercode+"). Nach der Abhilfe kannst du Nextcloud hier erneut wählen; im Terminal zeigt sudo familienwoelkchen install --mit-nextcloud alle Einzelheiten."
		befunde()
	}
	return a
}

// ncAbwahlAnzeige beschreibt den letzten Auftrag „Nextcloud abwählen“.
func ncAbwahlAnzeige(j *job.Job) auftragAnzeige {
	var a auftragAnzeige
	if j == nil {
		return a
	}
	switch {
	case !job.IsFinal(j.Zustand):
		a.Laeuft, a.Klasse, a.Text = true, "warn", "Nextcloud wird abgewählt … Dateien, Datenbank und Speicherbereich werden gelöscht; die Seite aktualisiert sich selbst."
	case j.Zustand == job.Failed:
		a.Klasse, a.Text = "schlecht", "Die Abwahl ist fehlgeschlagen (Code "+j.Fehlercode+"); Nextcloud ist womöglich nur teilweise abgebaut. Abhilfe: die Abwahl hier wiederholen; im Terminal zeigt sudo familienwoelkchen diagnose nextcloud die Ursache."
	}
	return a
}

// nextcloudWaehlen startet die nachträgliche Wahl (v2.1): DNS-Häkchen,
// Größe, frische Bestätigung; den Platz prüft der Broker erneut.
func (s *Server) nextcloudWaehlen(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "dns", "gb")
	if !ok {
		return
	}
	gb, err := strconv.Atoi(strings.TrimSpace(f["gb"]))
	switch {
	case f["dns"] != "ja":
		ss.Hinweis = "Bitte bestätigen, dass der DNS-Eintrag für cloud. gesetzt ist."
	case err != nil || gb < 5:
		ss.Hinweis = "Bitte eine ganze Zahl von mindestens 5 GB angeben."
	case !s.frisch(ss):
		ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach Nextcloud erneut wählen."
		s.zurBestaetigung(w, r, ss)
		return
	default:
		if _, ok := s.brokerOK(r.Context(), "nextcloud.waehlen", map[string]int{"gb": gb}); !ok {
			ss.Hinweis = "Die Einrichtung konnte nicht gestartet werden: Die Größe passt nicht mehr zum freien Platz, oder gerade läuft ein Update oder eine Sicherung. Bitte die Seite neu laden und erneut versuchen."
		} else {
			ss.Hinweis = "Nextcloud wird eingerichtet. Zuerst läuft die Vorprüfung; scheitert sie, steht hier der Grund."
		}
	}
	redirect(w, r, "/nextcloud")
}

// NextcloudLoeschWort muss zur Abwahl eingetippt werden.
const NextcloudLoeschWort = "Nextcloud löschen"

// nextcloudAbwaehlen startet die Abwahl: Häkchen, eingetippte Bestätigung
// und frische Bestätigung (v2.1).
func (s *Server) nextcloudAbwaehlen(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "verstanden", "wort")
	if !ok {
		return
	}
	switch {
	case f["verstanden"] != "ja":
		ss.Hinweis = "Bitte bestätigen, dass alle Dateien, Konten und Notizen in Nextcloud gelöscht werden."
	case strings.TrimSpace(f["wort"]) != NextcloudLoeschWort:
		ss.Hinweis = "Bitte zur Bestätigung genau „" + NextcloudLoeschWort + "“ eintippen."
	case !s.frisch(ss):
		ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach die Abwahl erneut auslösen."
		s.zurBestaetigung(w, r, ss)
		return
	default:
		if _, ok := s.brokerOK(r.Context(), "job.starten", map[string]string{"art": "nextcloud-abwahl"}); !ok {
			ss.Hinweis = "Die Abwahl konnte nicht gestartet werden, etwa weil gerade ein Update oder eine Sicherung läuft."
		} else {
			ss.Hinweis = "Die Abwahl läuft: Nextcloud wird gestoppt, danach werden Datenbank, Dateien und Speicherbereich gelöscht."
		}
	}
	redirect(w, r, "/nextcloud")
}
