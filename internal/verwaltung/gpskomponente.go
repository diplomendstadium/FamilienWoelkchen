package verwaltung

// Adminseite „GPS“ (SPEC.md 3.3.1, 10.8): Wahl, DNS von gps.HAUPTDOMAIN,
// Zustand des Dienstes und der Karte. Standorte sieht der Adminbereich nie;
// sie gehören allein zum Zugang unter gps. Die Abwahl verlangt eine frische
// Bestätigung.

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/bedarf"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/gps"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
)

type gpsKomponenteDaten struct {
	BrokerFehler             bool
	Domain, Host, Adresse    string
	IPv4, IPv6               string
	Gewaehlt, Aktiv          bool
	Zertifikat               bool
	Geprueft, Grund          string
	Befund                   []string
	DienstText, DienstKlasse string
	KarteDa                  bool
	KarteStand, KarteGroesse string
	Auftrag                  auftragAnzeige
	Frisch                   bool
	Platz                    *platzAnzeige
	Bedarf                   bedarf.Komponente
}

type gpsKomponenteRoh struct {
	Gewaehlt bool         `json:"gewaehlt"`
	Pruefung gps.Pruefung `json:"pruefung"`
	Ortung   string       `json:"ortung"`
	Karte    bool         `json:"karte"`
	IPv4     string       `json:"ipv4"`
	IPv6     string       `json:"ipv6"`
	Pruefen  *job.Job     `json:"gps-pruefen"`
	Anwahl   *job.Job     `json:"gps-anwahl"`
	Abwahl   *job.Job     `json:"gps-abwahl"`
	KarteJob *job.Job     `json:"gps-karte"`
}

func (s *Server) gpsKomponenteDaten(ctx context.Context, ss *Sitzung) gpsKomponenteDaten {
	host, k := gps.Host(s.cfg.Domain), gps.SollKarte()
	d := gpsKomponenteDaten{Domain: s.cfg.Domain, Host: host, Adresse: "https://" + host + "/", Frisch: s.frisch(ss),
		KarteGroesse: bedarf.GBText(uint64(k.Bytes))}
	if t, err := time.Parse(time.DateOnly, k.Stand); err == nil {
		d.KarteStand = t.Format("02.01.2006")
	}
	bctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	r, err := s.cfg.Broker(bctx, "gps.status", nil)
	var roh gpsKomponenteRoh
	if err != nil || !r.OK {
		d.BrokerFehler = true
		return d
	}
	if b, _ := json.Marshal(r.Daten); json.Unmarshal(b, &roh) != nil {
		d.BrokerFehler = true
		return d
	}
	d.Gewaehlt, d.Aktiv, d.Zertifikat, d.KarteDa = roh.Gewaehlt, roh.Gewaehlt && roh.Pruefung.Aktiv, roh.Pruefung.Zertifikat, roh.Karte
	d.Bedarf, _ = bedarf.Nach(gps.KomponentenID)
	if !roh.Gewaehlt {
		d.Platz = s.platzlage(ctx, gps.KomponentenID)
	}
	d.IPv4, d.IPv6, d.Befund, d.Grund = roh.IPv4, roh.IPv6, roh.Pruefung.Befund, roh.Pruefung.Grund
	if roh.Pruefung.Geprueft > 0 {
		d.Geprueft = datum(roh.Pruefung.Geprueft)
	}
	d.Auftrag = lernenAuftrag(lernenStatusRoh{Pruefen: roh.Pruefen, Anwahl: roh.Anwahl, Abwahl: roh.Abwahl})
	if a := lernenAuftrag(lernenStatusRoh{Pruefen: roh.KarteJob}); a.Text != "" && (d.Auftrag.Text == "" || a.Laeuft) {
		d.Auftrag = a
	}
	if roh.Gewaehlt {
		switch roh.Ortung {
		case "active":
			d.DienstText, d.DienstKlasse = "Ortungsdienst läuft", "gut"
		case "activating", "reloading":
			d.DienstText, d.DienstKlasse = "Ortungsdienst startet", "warn"
		default:
			d.DienstText, d.DienstKlasse = "Ortungsdienst läuft nicht ("+roh.Ortung+")", "schlecht"
		}
	}
	return d
}

func (s *Server) gpsKomponenteSeite(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.adminVoll(w, r)
	if !ok {
		return
	}
	d := s.gpsKomponenteDaten(r.Context(), ss)
	refresh := 0
	if d.Auftrag.Laeuft {
		refresh = 5
	}
	s.renderRefresh(w, http.StatusOK, "gpskomponente", "GPS", ss, "", d, refresh)
}

// gpsKomponenteAuftrag startet Prüfen, Wählen, Abwählen oder das Laden der
// Karte. Die Abwahl löscht alles und verlangt Häkchen und Bestätigung.
func (s *Server) gpsKomponenteAuftrag(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "aktion", "verstanden", "trotz")
	if !ok {
		return
	}
	art := map[string]string{"pruefen": "gps-pruefen", "waehlen": "gps-anwahl", "abwaehlen": "gps-abwahl", "karte": "gps-karte"}[f["aktion"]]
	if art == "" {
		s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
		return
	}
	if art == "gps-anwahl" && s.waehlenTrotzPlatz(w, r, ss, gps.KomponentenID, f["trotz"], "/gps") {
		return
	}
	if art == "gps-abwahl" {
		if f["verstanden"] != "ja" {
			ss.Hinweis = "Bitte bestätigen, dass Geräte, Standorte, Links und der Zugang unter gps. gelöscht werden."
			redirect(w, r, "/gps")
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
			"gps-pruefen": "Die Prüfung läuft.",
			"gps-karte":   "Die Karte wird geladen; das dauert je nach Anbindung einige Minuten.",
			"gps-anwahl":  "GPS wird gewählt und eingerichtet; dabei lädt der Server auch die Karte. Danach im Terminal einmal „sudo familienwoelkchen account-reset gps“ ausführen; das zeigt das erste Passwort.",
			"gps-abwahl":  "Die Abwahl läuft: Geräte, Standorte, Links, die Karte und der Zugang unter gps. werden gelöscht.",
		}[art]
	}
	redirect(w, r, "/gps")
}
