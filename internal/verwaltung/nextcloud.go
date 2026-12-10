package verwaltung

// Adminseite „Nextcloud“ (SPEC.md 10.2 bis 10.4): Status der Härtungsregeln
// aus der täglichen Prüfung, Datenvolume und Erklärungen. Die Seite ändert
// nichts an Nextcloud; Kontoverwaltung geschieht in Nextcloud selbst durch
// hausmeister (Gruppenadmin), Notfallwege nur als Root-Befehl.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/nextcloud"
)

type ncRegel struct {
	Regel, Text, Klasse string
}

type nextcloudDaten struct {
	BrokerFehler, Installiert bool
	Version, Notizen          string
	Adresse                   string
	VolumeText, VolumeKlasse  string
	SperreText, SperreKlasse  string
	PruefZeit                 string
	PruefFehler               bool
	Regeln                    []ncRegel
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
		Installiert bool   `json:"installiert"`
		Version     string `json:"version"`
		Notizen     string `json:"notizen"`
		Eingehaengt bool   `json:"eingehaengt"`
		Groesse     uint64 `json:"volume_groesse"`
		Vollst      bool   `json:"volume_vollstaendig"`
		Frei        uint64 `json:"frei"`
		Gesamt      uint64 `json:"gesamt"`
		Sperre      string `json:"sperre"`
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
	refresh := 0
	if d.VAuftrag.Laeuft {
		refresh = 5
	}
	s.renderRefresh(w, http.StatusOK, "nextcloud", "Nextcloud", ss, "", d, refresh)
}
