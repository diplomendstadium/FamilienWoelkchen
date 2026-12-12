package verwaltung

// Adminseite „Lernspiele“ (SPEC.md 10.5): Zustand und DNS von
// lernen.HAUPTDOMAIN, Wählen und Abwählen, zusammengefasste Statistik
// (Werte unter 5 verborgen), Einladungscodes in Stapeln und die Kontenliste
// mit Löschen und neuem Passwort. Wahl und DNS laufen über den Broker,
// Konten, Codes und Statistik direkt über den Verwaltungssocket der
// Lernspiele (nur fw-admin). Löschen, neues Passwort, neue Codes und die
// Abwahl verlangen eine frische Bestätigung.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/job"
	"github.com/diplomendstadium/FamilienWoelkchen/internal/lernen"
)

const lernenNichtErreichbar = "Der Dienst der Lernspiele ist gerade nicht erreichbar. Abhilfe: den Selbsttest ansehen."

type lernenStatZeile struct {
	Name                             string
	Aktive, Antworten, JeKontoUndTag []string
}

type lernenStapel struct {
	ID                   int64
	Bezeichnung          string
	Erstellt, GueltigBis string
	Anzahl               int
	Zustand, Klasse      string
	Widerrufbar          bool
}

type lernenKonto struct {
	ID          int64
	Name, Monat string
	Deaktiviert bool
}

type lernenDaten struct {
	BrokerFehler, DienstFehler bool
	Domain, Host, Adresse      string
	IPv4, IPv6                 string
	Gewaehlt, Aktiv            bool
	Zertifikat                 bool
	Geprueft                   string
	Befund                     []string
	DienstText, DienstKlasse   string
	Auftrag                    auftragAnzeige
	Frisch                     bool
	Kontakt1x1, KontaktErd     string
	// Statistik
	Konten, Deaktiviert string
	Zeitraeume          []string
	StatSpalten         int
	Statistik           []lernenStatZeile
	// Codes und Konten
	Stapel    []lernenStapel
	KontoList []lernenKonto
	StapelMax int
}

type lernenStatusRoh struct {
	Gewaehlt bool            `json:"gewaehlt"`
	Pruefung lernen.Pruefung `json:"pruefung"`
	Dienst   string          `json:"dienst"`
	IPv4     string          `json:"ipv4"`
	IPv6     string          `json:"ipv6"`
	Pruefen  *job.Job        `json:"lernen-pruefen"`
	Anwahl   *job.Job        `json:"lernen-anwahl"`
	Abwahl   *job.Job        `json:"lernen-abwahl"`
}

func (s *Server) lernenRPC(ctx context.Context, op string, args, aus any) error {
	return s.lokal(ctx, lernen.RPCSocket, op, args, aus)
}

// statText zeigt einen Statistikwert; kleine Werte bleiben verborgen.
func statText(v lernen.StatWert, komma bool) string {
	if v.Verborgen {
		return "unter 5"
	}
	if komma {
		return strings.Replace(strconv.FormatFloat(v.Wert, 'f', 1, 64), ".", ",", 1)
	}
	return strconv.FormatFloat(v.Wert, 'f', 0, 64)
}

// lernenAuftrag beschreibt den neuesten laufenden oder gescheiterten Auftrag.
func lernenAuftrag(roh lernenStatusRoh) auftragAnzeige {
	var a auftragAnzeige
	var neu *job.Job
	for _, j := range []*job.Job{roh.Pruefen, roh.Anwahl, roh.Abwahl} {
		if j != nil && (neu == nil || j.Erstellt > neu.Erstellt) {
			neu = j
		}
	}
	if neu == nil {
		return a
	}
	name := job.Arten[neu.Art].Name
	switch {
	case !job.IsFinal(neu.Zustand):
		a.Laeuft, a.Klasse, a.Text = true, "warn", name+" läuft … die Seite aktualisiert sich selbst."
	case neu.Zustand == job.Failed:
		a.Klasse, a.Text = "schlecht", name+" ist fehlgeschlagen (Code "+neu.Fehlercode+"). Bitte erneut versuchen; bleibt der Fehler, im Terminal sudo familienwoelkchen install ausführen."
	}
	return a
}

func (s *Server) lernenDaten(ctx context.Context, ss *Sitzung) lernenDaten {
	host := lernen.Host(s.cfg.Domain)
	d := lernenDaten{Domain: s.cfg.Domain, Host: host, Adresse: "https://" + host + "/", Frisch: s.frisch(ss),
		Kontakt1x1: lernen.AliasEinmaleins + "@" + s.cfg.Domain, KontaktErd: lernen.AliasErdkundig + "@" + s.cfg.Domain,
		StapelMax: lernen.StapelMax}
	bctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	r, err := s.cfg.Broker(bctx, "lernen.status", nil)
	var roh lernenStatusRoh
	if err != nil || !r.OK {
		d.BrokerFehler = true
		return d
	}
	if b, _ := json.Marshal(r.Daten); json.Unmarshal(b, &roh) != nil {
		d.BrokerFehler = true
		return d
	}
	d.Gewaehlt, d.Aktiv, d.Zertifikat = roh.Gewaehlt, roh.Gewaehlt && roh.Pruefung.Aktiv, roh.Pruefung.Zertifikat
	d.IPv4, d.IPv6, d.Befund = roh.IPv4, roh.IPv6, roh.Pruefung.Befund
	if roh.Pruefung.Geprueft > 0 {
		d.Geprueft = datum(roh.Pruefung.Geprueft)
	}
	d.Auftrag = lernenAuftrag(roh)
	switch roh.Dienst {
	case "active":
		d.DienstText, d.DienstKlasse = "Dienst läuft", "gut"
	case "activating", "reloading":
		d.DienstText, d.DienstKlasse = "Dienst startet", "warn"
	default:
		if roh.Gewaehlt {
			d.DienstText, d.DienstKlasse = "Dienst läuft nicht ("+roh.Dienst+")", "schlecht"
		}
	}
	if !roh.Gewaehlt {
		return d
	}
	var st lernen.StatistikAntwort
	if err := s.lernenRPC(ctx, "statistik", nil, &st); err != nil {
		d.DienstFehler = true
		return d
	}
	d.Konten, d.Deaktiviert = statText(st.Konten, false), statText(st.Deaktiviert, false)
	d.Zeitraeume, d.StatSpalten = st.Zeitraeume, len(st.Zeitraeume)+1
	for _, z := range st.Zeilen {
		name := "Beide Spiele"
		if z.App != "" {
			name = lernen.AppName(z.App)
		}
		zeile := lernenStatZeile{Name: name}
		for i := range z.Aktive {
			zeile.Aktive = append(zeile.Aktive, statText(z.Aktive[i], false))
			zeile.Antworten = append(zeile.Antworten, statText(z.Antworten[i], false))
			zeile.JeKontoUndTag = append(zeile.JeKontoUndTag, statText(z.JeKontoUndTag[i], true))
		}
		d.Statistik = append(d.Statistik, zeile)
	}
	var stapel []lernen.StapelAntwort
	if err := s.lernenRPC(ctx, "stapel", nil, &stapel); err != nil {
		d.DienstFehler = true
		return d
	}
	for _, x := range stapel {
		z := lernenStapel{ID: x.ID, Bezeichnung: x.Bezeichnung, Erstellt: datum(x.Erstellt.Unix()), GueltigBis: datum(x.GueltigBis.Unix()), Anzahl: x.Anzahl}
		switch {
		case x.Widerrufen:
			z.Zustand, z.Klasse = "widerrufen", "schlecht"
		case x.Abgelaufen:
			z.Zustand, z.Klasse = "abgelaufen", "warn"
		default:
			z.Zustand, z.Klasse, z.Widerrufbar = "gültig", "gut", true
		}
		d.Stapel = append(d.Stapel, z)
	}
	var konten []lernen.KontoAntwort
	if err := s.lernenRPC(ctx, "konten", nil, &konten); err != nil {
		d.DienstFehler = true
		return d
	}
	for _, k := range konten {
		d.KontoList = append(d.KontoList, lernenKonto{ID: k.ID, Name: k.Name, Monat: monatText(k.Monat), Deaktiviert: k.Deaktiviert})
	}
	return d
}

func (s *Server) lernenSeite(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.adminVoll(w, r)
	if !ok {
		return
	}
	d := s.lernenDaten(r.Context(), ss)
	refresh := 0
	if d.Auftrag.Laeuft {
		refresh = 5
	}
	s.renderRefresh(w, http.StatusOK, "lernen", "Lernspiele", ss, "", d, refresh)
}

// lernenAuftragStarten startet Prüfen, Wählen oder Abwählen. Die Abwahl
// löscht alle Konten und verlangt Häkchen und frische Bestätigung.
func (s *Server) lernenAuftragStarten(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "aktion", "verstanden")
	if !ok {
		return
	}
	art := map[string]string{"pruefen": "lernen-pruefen", "waehlen": "lernen-anwahl", "abwaehlen": "lernen-abwahl"}[f["aktion"]]
	if art == "" {
		s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
		return
	}
	if art == "lernen-abwahl" {
		if f["verstanden"] != "ja" {
			ss.Hinweis = "Bitte bestätigen, dass alle Konten, Spielstände und Einladungscodes gelöscht werden."
			redirect(w, r, "/lernen")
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
			"lernen-pruefen": "Die Prüfung läuft.",
			"lernen-anwahl":  "Die Lernspiele werden gewählt und eingerichtet.",
			"lernen-abwahl":  "Die Abwahl läuft: Die Lernspiele werden abgeschaltet und alle Konten gelöscht.",
		}[art]
	}
	redirect(w, r, "/lernen")
}

// lernenKontoAktion löscht ein Konto sofort und endgültig oder setzt ein
// neues Passwort (beides mit frischer Bestätigung).
func (s *Server) lernenKontoAktion(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "aktion", "id", "name", "passwort")
	if !ok {
		return
	}
	id, err := strconv.ParseInt(f["id"], 10, 64)
	if err != nil || id <= 0 || (f["aktion"] != "loeschen" && f["aktion"] != "passwort") {
		s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
		return
	}
	if !s.frisch(ss) {
		ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach die Aktion erneut auslösen."
		s.zurBestaetigung(w, r, ss)
		return
	}
	name := f["name"]
	if len(name) > 64 {
		name = ""
	}
	if f["aktion"] == "loeschen" {
		err = s.lernenRPC(r.Context(), "konto.loeschen", map[string]int64{"id": id}, nil)
		if err == nil {
			ss.Hinweis = "Das Konto „" + name + "“ ist mit allen Spielständen gelöscht. Der Name ist wieder frei."
		}
	} else {
		if err = lernen.PasswortPruefen(f["passwort"]); err != nil {
			ss.Hinweis = err.Error()
			redirect(w, r, "/lernen#konten")
			return
		}
		err = s.lernenRPC(r.Context(), "konto.passwort", map[string]any{"id": id, "passwort": f["passwort"]}, nil)
		if err == nil {
			ss.Hinweis = "Das neue Passwort für „" + name + "“ gilt ab sofort; bestehende Anmeldungen dieses Kontos sind beendet."
		}
	}
	if err != nil {
		ss.Hinweis = fachText(err, lernenNichtErreichbar)
	}
	redirect(w, r, "/lernen#konten")
}

// lernenStapelAktion legt einen Stapel Einladungscodes an (Antwort: die
// Abreißliste als Textdatei, die Codes gibt es nur dieses eine Mal) oder
// widerruft einen Stapel.
func (s *Server) lernenStapelAktion(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.adminPost(w, r, "aktion", "id", "bezeichnung", "anzahl")
	if !ok {
		return
	}
	switch f["aktion"] {
	case "widerrufen":
		id, err := strconv.ParseInt(f["id"], 10, 64)
		if err != nil || id <= 0 {
			s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
			return
		}
		if err := s.lernenRPC(r.Context(), "stapel.widerrufen", map[string]int64{"id": id}, nil); err != nil {
			ss.Hinweis = fachText(err, lernenNichtErreichbar)
		} else {
			ss.Hinweis = "Der Stapel ist widerrufen; seine unbenutzten Codes gelten nicht mehr. Schon angelegte Konten bleiben."
		}
		redirect(w, r, "/lernen#codes")
	case "anlegen":
		anzahl, err := strconv.Atoi(f["anzahl"])
		if err != nil || anzahl < 1 || anzahl > lernen.StapelMax {
			ss.Hinweis = fmt.Sprintf("Bitte eine Anzahl von 1 bis %d angeben.", lernen.StapelMax)
			redirect(w, r, "/lernen#codes")
			return
		}
		if !s.frisch(ss) {
			ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach die Codes erneut erzeugen."
			s.zurBestaetigung(w, r, ss)
			return
		}
		var neu lernen.NeuerStapel
		if err := s.lernenRPC(r.Context(), "stapel.anlegen", map[string]any{"bezeichnung": f["bezeichnung"], "anzahl": anzahl}, &neu); err != nil {
			ss.Hinweis = fachText(err, lernenNichtErreichbar)
			redirect(w, r, "/lernen#codes")
			return
		}
		h := w.Header()
		h.Set("Content-Type", "text/plain; charset=utf-8")
		h.Set("Content-Disposition", `attachment; filename="`+lernenDateiname(neu.Stapel)+`"`)
		h.Set("Cache-Control", "no-store")
		w.Write([]byte(lernen.Abreissliste(s.cfg.Domain, neu.Stapel.Bezeichnung, neu.Stapel.GueltigBis, neu.Codes)))
	default:
		s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
	}
}

// lernenDateiname: nur sichere Zeichen der Bezeichnung.
func lernenDateiname(st lernen.StapelAntwort) string {
	var b strings.Builder
	for _, c := range strings.ToLower(st.Bezeichnung) {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
			b.WriteRune(c)
		case c == ' ' || c == '-' || c == '_':
			b.WriteRune('-')
		}
	}
	n := strings.Trim(b.String(), "-")
	if n == "" {
		n = strconv.FormatInt(st.ID, 10)
	}
	return "einladungscodes-" + n + ".txt"
}
