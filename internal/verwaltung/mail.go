package verwaltung

// Mailoberfläche (S8, SPEC.md 15): Domains mit DNS-Sollwerten und Status,
// Aliase, Sammelpostfach und Alias-Postfächer. Die Daten hält der
// Maildienst (fw-maild); die Oberfläche spricht nur über dessen Socket.
// Passwörter der Postfächer erscheinen genau einmal in der Antwort auf das
// Erzeugen und werden hier nicht gespeichert.

import (
	"context"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
)

const mailNichtErreichbar = "Der Maildienst ist gerade nicht erreichbar. Abhilfe: im Adminbereich den Selbsttest ansehen."

func (s *Server) mailVoll(w http.ResponseWriter, r *http.Request) (*Sitzung, bool) {
	if s.cfg.Dienst != "mail" {
		s.render(w, http.StatusNotFound, "fehler", "Seite nicht gefunden", nil, "", nil)
		return nil, false
	}
	ss, _, ok := s.need(w, r, StufeVoll)
	return ss, ok
}

func (s *Server) mailPost(w http.ResponseWriter, r *http.Request, felder ...string) (*Sitzung, map[string]string, bool) {
	if s.cfg.Dienst != "mail" {
		s.render(w, http.StatusNotFound, "fehler", "Seite nicht gefunden", nil, "", nil)
		return nil, nil, false
	}
	ss, _, f, ok := s.needPost(w, r, felder, StufeVoll)
	return ss, f, ok
}

var domainStatusText = map[string][2]string{
	mail.StatusNachweis:   {"Nachweis offen", "warn"},
	mail.StatusFremd:      {"nicht aktiv: MX zeigt auf einen anderen Server", "warn"},
	mail.StatusEinrichten: {"Einrichtung offen", "warn"},
	mail.StatusPort25:     {"wartet auf den Port-25-Nachweis", "warn"},
	mail.StatusAus:        {"Annahme abgeschaltet", "warn"},
	mail.StatusAktiv:      {"aktiv", "gut"},
}

var dnsZustandText = map[string][2]string{
	mail.DNSOK: {"passt", "gut"}, mail.DNSFehlt: {"fehlt", "schlecht"}, mail.DNSFalsch: {"weicht ab", "schlecht"},
	mail.DNSHinweis: {"passt (Hinweis)", "warn"}, mail.DNSFremd: {"anderer Server", "warn"},
	mail.DNSOffen: {"nicht prüfbar", "warn"}, mail.DNSUngeprueft: {"noch nicht geprüft", "leise"},
}

var herkunftText = map[string]string{"catchall": "Catchall", "manuell": "manuell", "versand": "beim Versand", "test": "Testadresse"}

// mbText zeigt Bytes in MB oder GB mit deutscher Schreibweise (dezimal,
// wie die Eingabe der Kontingente).
func mbText(b int64) string {
	if b >= 1_000_000_000 {
		return strings.Replace(strconv.FormatFloat(float64(b)/1e9, 'f', 1, 64), ".", ",", 1) + " GB"
	}
	return zahlText((b+500_000)/1_000_000) + " MB"
}

type mailDomainZeile struct {
	ID                                int64
	Anzeige, Status, Klasse, Erstellt string
	Primaer                           bool
	Aliase                            int
	Angenommen, Versendet             string
}

type mailPostfachZeile struct {
	ID                                       int64
	Anzeige, Art, Belegt, Kontingent, Grenze string
	Quote                                    int
	Warnung, OhneZugang                      bool
}

func postfachZeile(p mail.PostfachAnsicht) mailPostfachZeile {
	z := mailPostfachZeile{ID: p.ID, Anzeige: p.Anzeige, Kontingent: mbText(p.Kontingent), Grenze: zahlText(p.Versandgrenze) + " je Tag nach außen, " + zahlText(mail.InternFaktor*p.Versandgrenze) + " im Server",
		OhneZugang: !p.HatZugang, Belegt: "unbekannt"}
	z.Art = "Alias-Postfach"
	if p.Art == "sammel" {
		z.Art = "Sammelpostfach"
	}
	if p.BelegungBekannt {
		z.Belegt = mbText(p.Belegt) + " (" + zahlText(p.Mails) + " Mails)"
		if p.Kontingent > 0 {
			z.Quote = int(p.Belegt * 100 / p.Kontingent)
		}
		z.Warnung = z.Quote >= 90
	}
	return z
}

func (s *Server) mailStart(w http.ResponseWriter, r *http.Request, ss *Sitzung) {
	var u mail.Uebersicht
	d := struct {
		Fehler      string
		U           mail.Uebersicht
		Domains     []mailDomainZeile
		Postfaecher []mailPostfachZeile
		Bloecke     []blockZeile
		Zugesagt    string
		Frei        string
		P25         port25Zeile
		// Schlange beschreibt die Postfix-Warteschlange (SPEC.md 18).
		Schlange, SchlangeKlasse string
		// PruefungSicherung ist das Datum der wiederhergestellten Sicherung.
		PruefungSicherung string
		// Verlauf: Schaubilder der Monatssummen (SPEC.md 15.4).
		VerlaufEin, VerlaufAus template.HTML
	}{}
	if err := s.lokal(r.Context(), mail.Socket, "uebersicht", nil, &u); err != nil {
		d.Fehler = fachText(err, mailNichtErreichbar)
		s.render(w, http.StatusOK, "mail", "Mail", ss, "", d)
		return
	}
	d.U = u
	for _, x := range u.Domains {
		st := domainStatusText[x.Status]
		d.Domains = append(d.Domains, mailDomainZeile{ID: x.ID, Anzeige: x.Anzeige, Status: st[0], Klasse: st[1], Primaer: x.Primaer,
			Aliase: x.Aliase, Erstellt: tagText(x.Angelegt), Angenommen: zahlText(x.Angenommen), Versendet: zahlText(x.Versendet)})
	}
	for _, p := range u.Postfaecher {
		d.Postfaecher = append(d.Postfaecher, postfachZeile(p))
	}
	for _, b := range u.Bloecke {
		d.Bloecke = append(d.Bloecke, blockZeileAus(b))
	}
	d.Zugesagt, d.Frei = mbText(u.Kontingente), mbText(u.Frei)
	d.P25 = port25Anzeige(u.Port25Info, s.cfg.Now())
	d.Schlange, d.SchlangeKlasse = schlangeText(u.Warteschlange)
	if u.Pruefung != nil {
		d.PruefungSicherung = tagText(u.Pruefung.Sicherung)
	}
	d.VerlaufEin, d.VerlaufAus = mailVerlauf(u)
	s.render(w, http.StatusOK, "mail", "Mail", ss, "", d)
}

// mailVerlauf zeichnet die Schaubilder „angenommen“ und „versendet“ der
// letzten 12 Monate: der ganze Server und je bestehende Domain eine Linie;
// jeder Monat ist an der Achse beschriftet.
func mailVerlauf(u mail.Uebersicht) (ein, aus template.HTML) {
	v := u.Verlauf
	if len(v.Monate) == 0 {
		return "", ""
	}
	anzeige := map[string]string{}
	for _, d := range u.Domains {
		anzeige[d.Name] = d.Anzeige
	}
	kurz := []string{"Jan", "Feb", "Mär", "Apr", "Mai", "Jun", "Jul", "Aug", "Sep", "Okt", "Nov", "Dez"}
	x := make([]string, len(v.Monate))
	achse := make([]string, len(v.Monate))
	for i, m := range v.Monate {
		x[i] = monatText(m)
		if t, err := time.Parse("2006-01", m); err == nil {
			achse[i] = fmt.Sprintf("%s %02d", kurz[t.Month()-1], t.Year()%100)
		}
	}
	x[len(x)-1] += " (laufend)"
	bild := func(titel string, werte func(mail.VerlaufReihe) []int64) template.HTML {
		zahlen := func(r mail.VerlaufReihe) []float64 {
			w := werte(r)
			f := make([]float64, len(w))
			for i, n := range w {
				f[i] = float64(n)
			}
			return f
		}
		s := schaubild{Titel: titel, X: x, XAchse: achse}
		s.Linien = append(s.Linien, linie{Name: "Ganzer Server", Werte: zahlen(v.Server), Gesamt: true})
		for _, r := range v.Domains {
			name := anzeige[r.Name]
			if name == "" {
				name = r.Name
			}
			s.Linien = append(s.Linien, linie{Name: name, Werte: zahlen(r)})
		}
		return s.HTML()
	}
	ein = bild("Angenommene Mails je Monat, letzte 12 Monate", func(r mail.VerlaufReihe) []int64 { return r.Ein })
	aus = bild("Versendete Mails je Monat, letzte 12 Monate", func(r mail.VerlaufReihe) []int64 { return r.Aus })
	return ein, aus
}

// schlangeText beschreibt die letzte Messung der Warteschlange.
func schlangeText(w *mail.Warteschlange) (string, string) {
	switch {
	case w == nil:
		return "noch nicht gemessen", "leise"
	case w.Mails == 0:
		return "leer", "gut"
	case w.Bytes >= mail.QueueBudget:
		return fmt.Sprintf("voll (%s Mails, %s): Neue Mails werden vorübergehend abgelehnt, bis Platz frei ist", zahlText(w.Mails), groesseText(w.Bytes)), "schlecht"
	}
	n := "1 Mail wartet"
	if w.Mails != 1 {
		n = zahlText(w.Mails) + " Mails warten"
	}
	return fmt.Sprintf("%s (%s) auf Zustellung; der Server versucht es bis zu 48 Stunden lang erneut, danach bekommt der Absender einen Rückläufer", n, groesseText(w.Bytes)), "warn"
}

// port25Zeile bereitet den Nachweisstand auf (SPEC.md 15.1).
type port25Zeile struct {
	Aus, Ein               bool
	AusSeit, EinSeit       string
	AusGeprueft, AusText   string
	AusGescheitert         bool
	Pruefadresse, PruefBis string
	// Ruhig: beide Richtungen grün, letzte Prüfung erfolgreich, keine
	// Prüfadresse offen. Dann zeigt die Seite keine Port-25-Karte, nur die
	// eingeklappten Prüfknöpfe.
	Ruhig bool
}

func port25Anzeige(p mail.Port25Status, now time.Time) port25Zeile {
	z := port25Zeile{Aus: p.AusSeit > 0, Ein: p.EinSeit > 0, AusSeit: tagText(p.AusSeit), EinSeit: tagText(p.EinSeit),
		AusGeprueft: alterText(now, p.AusGeprueft), AusText: p.AusText, AusGescheitert: p.AusGeprueft > 0 && !p.AusZuletzt,
		Pruefadresse: p.Pruefadresse}
	z.Ruhig = z.Aus && z.Ein && !z.AusGescheitert && z.Pruefadresse == ""
	if p.PruefBis > 0 {
		z.PruefBis = time.Unix(p.PruefBis, 0).In(berlin).Format("15:04")
	}
	return z
}

// mailPort25 startet die ausgehende Prüfung oder erzeugt die Prüfadresse.
func (s *Server) mailPort25(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.mailPost(w, r, "aktion")
	if !ok {
		return
	}
	var p mail.Port25Status
	switch f["aktion"] {
	case "pruefen":
		if err := s.lokalLang(r.Context(), "port25.pruefen", nil, &p); err != nil {
			ss.Hinweis = "Prüfung nicht möglich: " + fachText(err, mailNichtErreichbar)
		} else if p.AusZuletzt {
			ss.Hinweis = "Port 25 ausgehend ist nachgewiesen."
		} else {
			ss.Hinweis = "Port 25 ausgehend ist nicht nachgewiesen. Oft sperrt der Anbieter Port 25 für neue Server; dann hilft eine Freigabe beim Anbieter."
		}
	case "adresse":
		if err := s.lokal(r.Context(), mail.Socket, "port25.pruefadresse", nil, &p); err != nil {
			ss.Hinweis = "Keine Prüfadresse: " + fachText(err, mailNichtErreichbar)
		}
	default:
		ss.Hinweis = "Unbekannte Aktion."
	}
	redirect(w, r, "/")
}

// mailPruefungBeenden gibt den wiederhergestellten Bestand frei (SPEC.md
// 17.5: bewusste Bestätigung mit starker Authentifizierung).
func (s *Server) mailPruefungBeenden(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.mailPost(w, r, "verstanden")
	if !ok {
		return
	}
	if f["verstanden"] != "ja" {
		ss.Hinweis = "Bitte bestätigen, dass du den Bestand geprüft hast."
		redirect(w, r, "/")
		return
	}
	if !s.frisch(ss) {
		ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach „Mail freigeben“ erneut auslösen."
		s.zurBestaetigung(w, r, ss)
		return
	}
	if err := s.lokal(r.Context(), mail.Socket, "pruefung.beenden", nil, nil); err != nil {
		ss.Hinweis = "Nicht freigegeben: " + fachText(err, mailNichtErreichbar)
	} else {
		ss.Hinweis = "Mail ist freigegeben. Sobald Port 25 nachgewiesen ist und die DNS-Einträge passen, nimmt der Server wieder Mails an."
	}
	redirect(w, r, "/")
}

func (s *Server) mailDomainNeu(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.mailPost(w, r, "name")
	if !ok {
		return
	}
	var neu struct {
		ID int64 `json:"id"`
	}
	if err := s.lokal(r.Context(), mail.Socket, "domain.anlegen", map[string]string{"name": f["name"]}, &neu); err != nil {
		ss.Hinweis = "Nicht angelegt: " + fachText(err, mailNichtErreichbar)
		redirect(w, r, "/")
		return
	}
	ss.Hinweis = "Die Domain ist angelegt. Trage den TXT-Nachweis und die übrigen Einträge bei deinem DNS-Anbieter ein und starte dann die Prüfung."
	redirect(w, r, "/domains/"+strconv.FormatInt(neu.ID, 10))
}

type dnsZeile struct {
	Art, Name, Host, Typ, Soll, Ist, Zustand, Klasse, Text string
	Pflicht                                                bool
}

type aliasZeile struct {
	ID                                            int64
	Anzeige, Herkunft, Erstellt, Letzte, Ein, Aus string
	Gesperrt, Loeschbar, Reserviert, Lernspiele   bool
	PostfachID                                    int64
}

func idAus(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

func (s *Server) mailDomain(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.mailVoll(w, r)
	if !ok {
		return
	}
	id, ok := idAus(r)
	if !ok {
		s.fehler(w, r, http.StatusNotFound, "Diese Domain gibt es nicht.")
		return
	}
	var ds mail.DomainSeite
	if err := s.lokal(r.Context(), mail.Socket, "domain", map[string]int64{"id": id}, &ds); err != nil {
		s.fehler(w, r, http.StatusServiceUnavailable, fachText(err, mailNichtErreichbar))
		return
	}
	now := s.cfg.Now()
	st := domainStatusText[ds.Domain.Status]
	d := struct {
		D                  mail.DomainAnsicht
		Status, Klasse     string
		Geprueft           string
		Host               string
		DNS                []dnsZeile
		Aliase             []aliasZeile
		Bloecke            []blockZeile
		V                  mail.TestblockVorgaben
		Aktiv              bool
		Angenommen, Versen string
		Unvollstaendig     bool
		Lernspiele         []string
	}{D: ds.Domain, V: ds.TestblockStandard, Aktiv: ds.Domain.Status == mail.StatusAktiv, Status: st[0], Klasse: st[1], Host: ds.Host, Geprueft: alterText(now, ds.Domain.DNSGeprueft),
		Angenommen: zahlText(ds.Domain.Angenommen), Versen: zahlText(ds.Domain.Versendet)}
	if ds.Domain.DNS != nil {
		d.Unvollstaendig = ds.Domain.DNS.Unvollstaendig
		for _, e := range ds.Domain.DNS.Eintraege {
			z := dnsZustandText[e.Zustand]
			d.DNS = append(d.DNS, dnsZeile{Art: e.Art, Name: e.Name, Host: e.Host, Typ: e.Typ, Soll: e.Soll, Ist: strings.Join(e.Ist, "\n"),
				Zustand: z[0], Klasse: z[1], Text: e.Text, Pflicht: e.Pflicht})
		}
	}
	for _, a := range ds.Aliase {
		d.Aliase = append(d.Aliase, aliasZeile{ID: a.ID, Anzeige: a.Anzeige, Herkunft: herkunftText[a.Herkunft], Erstellt: tagText(a.Angelegt),
			Letzte: alterText(now, a.LetzteEin), Ein: zahlText(a.Angenommen), Aus: zahlText(a.Versendet), Gesperrt: a.Gesperrt,
			Loeschbar: a.Loeschbar, PostfachID: a.PostfachID, Lernspiele: a.Lernspiele})
		if a.Lernspiele {
			d.Lernspiele = append(d.Lernspiele, a.Anzeige)
		}
	}
	for _, b := range ds.Bloecke {
		d.Bloecke = append(d.Bloecke, blockZeileAus(b))
	}
	s.render(w, http.StatusOK, "mail_domain", ds.Domain.Anzeige, ss, "", d)
}

func (s *Server) mailDomainAktion(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.mailPost(w, r, "aktion", "annahme", "catchall", "lokalteil", "alias", "verstanden")
	if !ok {
		return
	}
	id, ok := idAus(r)
	if !ok {
		s.fehler(w, r, http.StatusNotFound, "Diese Domain gibt es nicht.")
		return
	}
	zurueck := "/domains/" + strconv.FormatInt(id, 10)
	aliasID, _ := strconv.ParseInt(f["alias"], 10, 64)
	var err error
	switch f["aktion"] {
	case "einstellen":
		err = s.lokal(r.Context(), mail.Socket, "domain.einstellen", map[string]any{"id": id, "annahme": f["annahme"] == "ja", "catchall": f["catchall"] == "ja"}, nil)
		ss.Hinweis = "Die Einstellungen sind gespeichert."
	case "pruefen":
		err = s.lokalLang(r.Context(), "domain.pruefen", map[string]int64{"id": id}, nil)
		ss.Hinweis = "Die DNS-Einträge sind geprüft."
	case "alias":
		err = s.lokal(r.Context(), mail.Socket, "alias.anlegen", map[string]any{"domain_id": id, "lokalteil": f["lokalteil"]}, nil)
		ss.Hinweis = "Der Alias ist angelegt. Mails an ihn landen im Sammelpostfach, bis du ihm ein eigenes Postfach gibst."
	case "sperren", "entsperren":
		// Sperren verwirft künftige Mails still (SPEC.md 7.4).
		if f["aktion"] == "sperren" && s.frischNoetig(w, r, ss, "das Sperren") {
			return
		}
		err = s.lokal(r.Context(), mail.Socket, "alias.sperren", map[string]any{"id": aliasID, "gesperrt": f["aktion"] == "sperren"}, nil)
		ss.Hinweis = "Der Alias ist gesperrt. Neue Mails an ihn werden ohne Fehlermeldung an den Absender verworfen."
		if f["aktion"] == "entsperren" {
			ss.Hinweis = "Der Alias ist wieder offen."
		}
	case "alias_loeschen":
		if s.frischNoetig(w, r, ss, "das Löschen") {
			return
		}
		err = s.lokal(r.Context(), mail.Socket, "alias.loeschen", map[string]int64{"id": aliasID}, nil)
		ss.Hinweis = "Der Alias ist gelöscht."
	case "entfernen":
		if f["verstanden"] != "ja" {
			ss.Hinweis = "Bitte bestätigen, dass die Domain samt ihrer Aliase entfernt wird."
			redirect(w, r, zurueck)
			return
		}
		if !s.frisch(ss) {
			ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach das Entfernen erneut auslösen."
			s.zurBestaetigung(w, r, ss)
			return
		}
		if err = s.lokal(r.Context(), mail.Socket, "domain.entfernen", map[string]int64{"id": id}, nil); err == nil {
			ss.Hinweis = "Die Domain ist entfernt. Ihre DNS-Einträge kannst du jetzt beim DNS-Anbieter löschen."
			redirect(w, r, "/")
			return
		}
	default:
		s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
		return
	}
	if err != nil {
		ss.Hinweis = "Das hat nicht geklappt: " + fachText(err, mailNichtErreichbar)
	}
	redirect(w, r, zurueck)
}

// lokalLang ruft eine länger laufende Operation auf (DNS-Prüfung: viele
// Abfragen); die Grenze bleibt unter der WriteTimeout des Servers.
func (s *Server) lokalLang(ctx context.Context, op string, args, aus any) error {
	c, cancel := context.WithTimeout(ctx, 27*time.Second)
	defer cancel()
	return s.cfg.Lokal(c, mail.Socket, op, args, aus)
}

type postfachSeite struct {
	P            mail.PostfachAnsicht
	Z            mailPostfachZeile
	Host         string
	KontingentMB int64
	Absender     []mail.AliasAnsicht
	Sammel       bool
	// Standard ist die Adresse des Standardabsenders (leer: keiner).
	Standard string
}

func (s *Server) mailPostfach(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.mailVoll(w, r)
	if !ok {
		return
	}
	id, ok := idAus(r)
	if !ok {
		s.fehler(w, r, http.StatusNotFound, "Dieses Postfach gibt es nicht.")
		return
	}
	var a struct {
		Postfach mail.PostfachAnsicht `json:"postfach"`
		Host     string               `json:"host"`
		Absender []mail.AliasAnsicht  `json:"absender"`
	}
	if err := s.lokal(r.Context(), mail.Socket, "postfach", map[string]int64{"id": id}, &a); err != nil {
		s.fehler(w, r, http.StatusServiceUnavailable, fachText(err, mailNichtErreichbar))
		return
	}
	d := postfachSeite{P: a.Postfach, Z: postfachZeile(a.Postfach), Host: a.Host, KontingentMB: a.Postfach.Kontingent / 1_000_000,
		Absender: a.Absender, Sammel: a.Postfach.Art == "sammel"}
	for _, x := range a.Absender {
		if x.ID == a.Postfach.StandardAbsender {
			d.Standard = x.Anzeige
		}
	}
	s.render(w, http.StatusOK, "mail_postfach", a.Postfach.Anzeige, ss, "", d)
}

// zugangSeite zeigt die einmaligen Zugangsdaten.
type zugangSeite struct {
	ID              int64
	Login, Passwort string
	Host            string
	Neu, Beendet    bool
}

func (s *Server) zeigeZugang(w http.ResponseWriter, ss *Sitzung, z zugangSeite) {
	w.Header().Set("Cache-Control", "no-store")
	s.render(w, http.StatusOK, "mail_zugang", "Zugangsdaten", ss, "", z)
}

func mbZahl(t string) (int64, error) {
	n, err := strconv.ParseInt(strings.TrimSpace(strings.ReplaceAll(t, ".", "")), 10, 64)
	if err != nil || n < 0 || n > 1_000_000 {
		return 0, fmt.Errorf("ungültig")
	}
	return n * 1_000_000, nil
}

func (s *Server) mailPostfachNeu(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.mailPost(w, r, "alias", "kontingent", "grenze", "domain")
	if !ok {
		return
	}
	aliasID, _ := strconv.ParseInt(f["alias"], 10, 64)
	zurueck := "/domains/" + strconv.Itoa(atoiOr(f["domain"]))
	k, err1 := mbZahl(f["kontingent"])
	g, err2 := strconv.ParseInt(strings.TrimSpace(f["grenze"]), 10, 64)
	if err1 != nil || err2 != nil {
		ss.Hinweis = "Kontingent (in MB) und Versandgrenze müssen ganze Zahlen sein."
		redirect(w, r, zurueck)
		return
	}
	var a struct {
		ID       int64  `json:"id"`
		Login    string `json:"login"`
		Passwort string `json:"passwort"`
	}
	if err := s.lokalLang(r.Context(), "postfach.anlegen", map[string]any{"alias_id": aliasID, "kontingent": k, "grenze": g}, &a); err != nil {
		ss.Hinweis = "Kein Postfach angelegt: " + fachText(err, mailNichtErreichbar)
		redirect(w, r, zurueck)
		return
	}
	s.zeigeZugang(w, ss, zugangSeite{ID: a.ID, Login: a.Login, Passwort: a.Passwort, Host: s.mailHost(), Neu: true})
}

func atoiOr(t string) int {
	n, _ := strconv.Atoi(t)
	return n
}

func (s *Server) mailHost() string { return mail.Hostname(s.cfg.Domain) }

func (s *Server) mailPostfachAktion(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.mailPost(w, r, "aktion", "kontingent", "grenze", "absender", "verstanden")
	if !ok {
		return
	}
	id, ok := idAus(r)
	if !ok {
		s.fehler(w, r, http.StatusNotFound, "Dieses Postfach gibt es nicht.")
		return
	}
	zurueck := "/postfaecher/" + strconv.FormatInt(id, 10)
	var err error
	switch f["aktion"] {
	case "einstellen":
		k, err1 := mbZahl(f["kontingent"])
		g, err2 := strconv.ParseInt(strings.TrimSpace(f["grenze"]), 10, 64)
		if err1 != nil || err2 != nil {
			ss.Hinweis = "Kontingent (in MB) und Versandgrenze müssen ganze Zahlen sein."
			break
		}
		err = s.lokal(r.Context(), mail.Socket, "postfach.einstellen", map[string]int64{"id": id, "kontingent": k, "grenze": g}, nil)
		ss.Hinweis = "Kontingent und Versandgrenze sind gespeichert."
	case "absender":
		a, _ := strconv.ParseInt(f["absender"], 10, 64)
		err = s.lokal(r.Context(), mail.Socket, "standardabsender", map[string]int64{"alias_id": a}, nil)
		ss.Hinweis = "Der Standardabsender ist gespeichert."
	case "zugang":
		// Erstmalige Zugangsdaten ohne, neue mit frischer Bestätigung
		// (SPEC.md 15.2): Das Ersetzen beendet bestehende Sitzungen.
		if f["verstanden"] == "ersetzen" && !s.frisch(ss) {
			ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach „Zugangsdaten neu erzeugen“ erneut auslösen."
			s.zurBestaetigung(w, r, ss)
			return
		}
		var p struct {
			Postfach mail.PostfachAnsicht `json:"postfach"`
		}
		if err = s.lokal(r.Context(), mail.Socket, "postfach", map[string]int64{"id": id}, &p); err != nil {
			break
		}
		if p.Postfach.HatZugang && (f["verstanden"] != "ersetzen" || !s.frisch(ss)) {
			ss.Hinweis = "Bitte bestätigen, dass das bisherige Passwort ungültig wird."
			break
		}
		var a struct {
			ID       int64  `json:"id"`
			Login    string `json:"login"`
			Passwort string `json:"passwort"`
			Beendet  bool   `json:"sitzungen_beendet"`
		}
		err = s.lokalLang(r.Context(), "postfach.zugang", map[string]int64{"id": id}, &a)
		if err == nil {
			s.zeigeZugang(w, ss, zugangSeite{ID: a.ID, Login: a.Login, Passwort: a.Passwort, Host: s.mailHost(), Beendet: a.Beendet})
			return
		}
	case "entfernen":
		if f["verstanden"] != "ja" {
			ss.Hinweis = "Bitte bestätigen, dass das Postfach und alle seine Mails gelöscht werden."
			redirect(w, r, zurueck)
			return
		}
		if !s.frisch(ss) {
			ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach das Entfernen erneut auslösen."
			s.zurBestaetigung(w, r, ss)
			return
		}
		if err = s.lokal(r.Context(), mail.Socket, "postfach.entfernen", map[string]int64{"id": id}, nil); err == nil {
			ss.Hinweis = "Das Postfach und seine Mails sind gelöscht. Neue Mails an den Alias landen wieder im Sammelpostfach."
			redirect(w, r, "/")
			return
		}
	default:
		s.fehler(w, r, http.StatusBadRequest, "Ungültige Anfrage.")
		return
	}
	if err != nil {
		ss.Hinweis = "Das hat nicht geklappt: " + fachText(err, mailNichtErreichbar)
	}
	redirect(w, r, zurueck)
}
