package verwaltung

// Adminseite „Tor-Freigaben“ (SPEC.md 3.3.1, 10.6): Wahl, DNS von
// tor.HAUPTDOMAIN, Zustand der Dienste, Speicher und Vergrößern. Die
// Freigaben selbst sieht der Adminbereich nie; sie gehören allein zum Zugang
// unter tor. Abwahl und Vergrößern verlangen eine frische Bestätigung.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/tordateien"
)

type torFreigabenDaten struct {
	BrokerFehler             bool
	Domain, Host, Adresse    string
	IPv4, IPv6               string
	Gewaehlt, Aktiv          bool
	Zertifikat               bool
	Geprueft, Grund          string
	Befund                   []string
	DienstText, DienstKlasse string
	OnionText                string
	Auftrag                  auftragAnzeige
	Frisch                   bool
	Groesse                  string
	// VMax ist die größte Vergrößerung in Bytes (Schritte von 0,5 GB), als
	// Attribut mit Punkt und als Text mit Komma.
	VMax               uint64
	VMaxAttr, VMaxText string
	MaxAktiv, MaxTage  int
	MaxDatei           string
	// Platz ist die Platzlage für die Wahl (nil: passt oder unbekannt),
	// Bedarf der Eintrag im Komponentenregister.
	Platz  *platzAnzeige
	Bedarf bedarf.Komponente
}

type torFreigabenRoh struct {
	Gewaehlt       bool                `json:"gewaehlt"`
	Pruefung       tordateien.Pruefung `json:"pruefung"`
	Ablage         string              `json:"ablage"`
	Onion          string              `json:"onion"`
	IPv4           string              `json:"ipv4"`
	IPv6           string              `json:"ipv6"`
	Groesse        uint64              `json:"groesse"`
	Vergroesserbar uint64              `json:"vergroesserbar"`
	Pruefen        *job.Job            `json:"tordateien-pruefen"`
	Anwahl         *job.Job            `json:"tordateien-anwahl"`
	Abwahl         *job.Job            `json:"tordateien-abwahl"`
	Vergroessern   *job.Job            `json:"tordateien-vergroessern"`
}

func (s *Server) torFreigabenDaten(ctx context.Context, ss *Sitzung) torFreigabenDaten {
	host := tordateien.Host(s.cfg.Domain)
	d := torFreigabenDaten{Domain: s.cfg.Domain, Host: host, Adresse: "https://" + host + "/", Frisch: s.frisch(ss),
		MaxAktiv: tordateien.MaxAktiv, MaxTage: tordateien.MaxTage, MaxDatei: torMB(tordateien.MaxDatei)}
	bctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	r, err := s.cfg.Broker(bctx, "tordateien.status", nil)
	var roh torFreigabenRoh
	if err != nil || !r.OK {
		d.BrokerFehler = true
		return d
	}
	if b, _ := json.Marshal(r.Daten); json.Unmarshal(b, &roh) != nil {
		d.BrokerFehler = true
		return d
	}
	d.Gewaehlt, d.Aktiv, d.Zertifikat = roh.Gewaehlt, roh.Gewaehlt && roh.Pruefung.Aktiv, roh.Pruefung.Zertifikat
	d.Bedarf, _ = bedarf.Nach("torfreigaben")
	if !roh.Gewaehlt {
		d.Platz = s.platzlage(ctx, "torfreigaben")
	}
	d.IPv4, d.IPv6, d.Befund, d.Grund = roh.IPv4, roh.IPv6, roh.Pruefung.Befund, roh.Pruefung.Grund
	if roh.Pruefung.Geprueft > 0 {
		d.Geprueft = datum(roh.Pruefung.Geprueft)
	}
	d.Auftrag = lernenAuftrag(lernenStatusRoh{Pruefen: roh.Pruefen, Anwahl: roh.Anwahl, Abwahl: roh.Abwahl})
	if a := lernenAuftrag(lernenStatusRoh{Pruefen: roh.Vergroessern}); a.Text != "" && (d.Auftrag.Text == "" || a.Laeuft) {
		d.Auftrag = a
	}
	if roh.Gewaehlt {
		switch roh.Ablage {
		case "active":
			d.DienstText, d.DienstKlasse = "Ablage läuft", "gut"
		case "activating", "reloading":
			d.DienstText, d.DienstKlasse = "Ablage startet", "warn"
		default:
			d.DienstText, d.DienstKlasse = "Ablage läuft nicht ("+roh.Ablage+")", "schlecht"
		}
		if roh.Onion == "active" {
			d.OnionText = "Tor-Instanz läuft (es gibt aktive Freigaben)"
		} else {
			d.OnionText = "Tor-Instanz ruht (keine aktive Freigabe)"
		}
		if roh.Groesse > 0 {
			d.Groesse = strings.Replace(fmt.Sprintf("%.1f GB", float64(roh.Groesse)/1e9), ".", ",", 1)
			d.VMax = roh.Vergroesserbar
			d.VMaxAttr, d.VMaxText = bedarf.GBAttribut(roh.Vergroesserbar), bedarf.GBZahl(roh.Vergroesserbar)
		}
	}
	return d
}

func (s *Server) torFreigabenSeite(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.adminVoll(w, r)
	if !ok {
		return
	}
	d := s.torFreigabenDaten(r.Context(), ss)
	refresh := 0
	if d.Auftrag.Laeuft {
		refresh = 5
	}
	s.renderRefresh(w, http.StatusOK, "torfreigaben", "Tor-Freigaben", ss, "", d, refresh)
}

// torFreigabenAuftrag startet Prüfen, Wählen oder Abwählen. Die Abwahl
// löscht alle Freigaben und den Zugang und verlangt Häkchen und frische
// Bestätigung.
func (s *Server) torFreigabenAuftrag(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "aktion", "verstanden", "trotz")
	if !ok {
		return
	}
	art := map[string]string{"pruefen": "tordateien-pruefen", "waehlen": "tordateien-anwahl", "abwaehlen": "tordateien-abwahl"}[f["aktion"]]
	if art == "" {
		s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
		return
	}
	if art == "tordateien-anwahl" && s.waehlenTrotzPlatz(w, r, ss, "torfreigaben", f["trotz"], "/torfreigaben") {
		return
	}
	if art == "tordateien-abwahl" {
		if f["verstanden"] != "ja" {
			ss.Hinweis = "Bitte bestätigen, dass alle Freigaben, Dateien und der Zugang unter tor. gelöscht werden."
			redirect(w, r, "/torfreigaben")
			return
		}
		if !s.frisch(ss) {
			ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach die Abwahl erneut auslösen."
			s.zurBestaetigung(w, r, ss)
			return
		}
	}
	if _, ok := s.brokerOK(r.Context(), "job.starten", map[string]string{"art": art}); !ok {
		ss.Hinweis = "Der Auftrag konnte nicht gestartet werden (läuft vielleicht schon)."
	} else {
		ss.Hinweis = map[string]string{
			"tordateien-pruefen": "Die Prüfung läuft.",
			"tordateien-anwahl":  "Die Tor-Freigaben werden gewählt und eingerichtet. Danach im Terminal einmal „sudo familienwoelkchen account-reset tor“ ausführen; das zeigt das erste Passwort.",
			"tordateien-abwahl":  "Die Abwahl läuft: Alle Freigaben, Dateien, Onion-Adressen und der Zugang unter tor. werden gelöscht.",
		}[art]
	}
	redirect(w, r, "/torfreigaben")
}

// torFreigabenVergroessern vergrößert den Speicher (frische Bestätigung,
// Häkchen: Verkleinern geht nicht).
func (s *Server) torFreigabenVergroessern(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "gb", "verstanden")
	if !ok {
		return
	}
	um, lesbar := bedarf.GBLesen(f["gb"])
	d := s.torFreigabenDaten(r.Context(), ss)
	switch {
	case f["verstanden"] != "ja":
		ss.Hinweis = "Bitte bestätigen, dass sich der Speicher später nicht verkleinern lässt."
	case d.BrokerFehler || !d.Gewaehlt || d.VMax < bedarf.VolumeSchritt:
		ss.Hinweis = "Eine Vergrößerung ist gerade nicht möglich."
	case !lesbar || bedarf.SchrittePruefen(um, d.VMax) != "":
		ss.Hinweis = bedarf.SchrittePruefen(max(um, 1), d.VMax)
	case !s.frisch(ss):
		ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach die Vergrößerung erneut auslösen."
		s.zurBestaetigung(w, r, ss)
		return
	default:
		if _, ok := s.brokerOK(r.Context(), "tordateien.vergroessern", map[string]uint64{"um": um}); !ok {
			ss.Hinweis = "Die Vergrößerung konnte nicht gestartet werden, etwa weil gerade ein anderer Auftrag läuft. Bitte später erneut versuchen."
		} else {
			ss.Hinweis = fmt.Sprintf("Der Speicher der Tor-Freigaben wird um %s GB vergrößert; Freigaben bleiben dabei erreichbar.", bedarf.GBZahl(um))
		}
	}
	redirect(w, r, "/torfreigaben#speicher")
}
