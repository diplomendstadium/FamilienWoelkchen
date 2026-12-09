package verwaltung

// Testadressen-Blöcke der Mailoberfläche (SPEC.md 15.7): Anlage auf der
// Seite einer aktiven Domain, einmalige druckbare Zugangsliste, Detailseite
// mit Aktionen nur für den ganzen Block. Passphrasen erscheinen nur in der
// Antwort auf Anlage oder Erneuerung und werden hier nicht gespeichert.

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/diplomendstadium/FamilienWoelkchen/internal/mail"
)

var blockZustandText = map[string][2]string{
	mail.BlockAktiv:      {"aktiv", "gut"},
	mail.BlockLoeschung:  {"gesperrt, Postfächer werden gelöscht", "warn"},
	mail.BlockAbgelaufen: {"abgelaufen", "leise"},
}

// datumText zeigt JJJJ-MM-TT als TT.MM.JJJJ.
func datumText(d string) string {
	t, err := time.Parse(time.DateOnly, d)
	if err != nil {
		return d
	}
	return t.Format("02.01.2006")
}

type blockZeile struct {
	ID                                       int64
	Titel, Domain, Erstellt, Ablauf          string
	Zustand, Klasse                          string
	Anzahl, Aliase, Postfaecher              int64
	Belegt, Kontingent, KontingentJe, Grenze string
	Ein, Aus                                 string
	Aktiv, Abgelaufen                        bool
}

func blockTitel(name string) string {
	if name == "" {
		return "Testadressen-Block"
	}
	return "Testadressen-Block „" + name + "“"
}

func blockZeileAus(b mail.TestblockAnsicht) blockZeile {
	z := blockZeile{ID: b.ID, Titel: blockTitel(b.Name), Domain: b.Domain, Erstellt: tagText(b.Angelegt), Ablauf: datumText(b.Ablauf),
		Anzahl: b.Anzahl, Aliase: b.Aliase, Postfaecher: b.Postfaecher, Kontingent: mbText(b.KontingentSumme),
		KontingentJe: mbText(b.Kontingent), Grenze: zahlText(b.Grenze) + " je Tag und Adresse",
		Ein: zahlText(b.Angenommen), Aus: zahlText(b.Versendet), Aktiv: b.Zustand == mail.BlockAktiv,
		Abgelaufen: b.Zustand == mail.BlockAbgelaufen, Belegt: "unbekannt"}
	st := blockZustandText[b.Zustand]
	z.Zustand, z.Klasse = st[0], st[1]
	if b.BelegungBekannt {
		z.Belegt = mbText(b.Belegt) + " (" + zahlText(b.Mails) + " Mails)"
	}
	return z
}

// testlisteSeite ist die einmalige Zugangsliste.
type testlisteSeite struct {
	mail.TestZugaenge
	Titel, AblaufText, Text string
	Neu                     bool
}

// zugangsText ist die Zugangsliste als schlichter Text: ohne Einrückung,
// eine Angabe je Zeile, damit sie kopiert in einem Textdokument genauso
// lesbar bleibt wie im Browser oder auf Papier. Jeder Abschnitt steht für
// sich und kann einzeln weitergegeben werden.
func zugangsText(z mail.TestZugaenge, titel, ablauf string) string {
	var b strings.Builder
	b.WriteString("Zugangsliste: " + titel + "\n")
	b.WriteString("Domain: " + z.Domain + "\n")
	b.WriteString(strconv.Itoa(len(z.Zugaenge)) + " Adressen, gültig bis einschließlich " + ablauf + "\n")
	for _, a := range z.Zugaenge {
		b.WriteString("\n----------------------------------------\n\n")
		b.WriteString("E-Mail-Adresse: " + a.Anzeige + "\n")
		b.WriteString("Passwort: " + a.Passwort + "\n")
		b.WriteString("Anmeldename: " + a.Adresse + "\n")
		b.WriteString("Posteingang (IMAP): " + z.Host + ", Port 993, SSL/TLS\n")
		b.WriteString("Postausgang (SMTP): " + z.Host + ", Port 465, SSL/TLS\n\n")
		b.WriteString("Thunderbird: „Neues E-Mail-Konto“ wählen, Adresse und Passwort eingeben; die Servereinstellungen findet Thunderbird selbst.\n")
		b.WriteString("Andere Mailprogramme: die Werte oben eintragen, Anmeldung mit normalem Passwort.\n\n")
		b.WriteString("Gültig bis einschließlich " + ablauf + "; danach werden Adresse und alle Mails gelöscht.\n")
	}
	return b.String()
}

func (s *Server) zeigeTestliste(w http.ResponseWriter, ss *Sitzung, z mail.TestZugaenge, neu bool) {
	w.Header().Set("Cache-Control", "no-store")
	titel, ablauf := blockTitel(z.Name), datumText(z.Ablauf)
	s.render(w, http.StatusOK, "mail_testliste", "Zugangsliste", ss, "",
		testlisteSeite{TestZugaenge: z, Titel: titel, AblaufText: ablauf, Text: zugangsText(z, titel, ablauf), Neu: neu})
}

// mailTestblockNeu legt einen Block an und zeigt die Zugangsliste.
func (s *Server) mailTestblockNeu(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.mailPost(w, r, "domain", "anzahl", "ablauf", "kontingent", "grenze", "name")
	if !ok {
		return
	}
	domain, _ := strconv.ParseInt(f["domain"], 10, 64)
	zurueck := "/domains/" + strconv.FormatInt(domain, 10)
	anzahl, err1 := strconv.Atoi(strings.TrimSpace(f["anzahl"]))
	k, err2 := mbZahl(f["kontingent"])
	g, err3 := strconv.ParseInt(strings.TrimSpace(f["grenze"]), 10, 64)
	if domain <= 0 || err1 != nil || err2 != nil || err3 != nil {
		ss.Hinweis = "Anzahl, Kontingent (in MB) und Versandgrenze müssen ganze Zahlen sein."
		redirect(w, r, zurueck)
		return
	}
	var z mail.TestZugaenge
	args := map[string]any{"domain_id": domain, "anzahl": anzahl, "ablauf": f["ablauf"], "kontingent": k, "grenze": g, "name": f["name"]}
	if err := s.lokalLang(r.Context(), "testblock.anlegen", args, &z); err != nil {
		ss.Hinweis = "Nicht angelegt: " + fachText(err, mailNichtErreichbar)
		redirect(w, r, zurueck)
		return
	}
	s.zeigeTestliste(w, ss, z, true)
}

type testadresseZeile struct {
	Anzeige, Belegt, Ein, Aus, Heute string
	Postfach                         bool
}

func (s *Server) mailTestblock(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.mailVoll(w, r)
	if !ok {
		return
	}
	id, ok := idAus(r)
	if !ok {
		s.fehler(w, r, http.StatusNotFound, "Diesen Block gibt es nicht.")
		return
	}
	var t mail.TestblockSeite
	if err := s.lokal(r.Context(), mail.Socket, "testblock", map[string]int64{"id": id}, &t); err != nil {
		s.fehler(w, r, http.StatusServiceUnavailable, fachText(err, mailNichtErreichbar))
		return
	}
	d := struct {
		B                    blockZeile
		Roh                  mail.TestblockAnsicht
		Adressen             []testadresseZeile
		AblaufMin, AblaufMax string
		Mails                string
	}{B: blockZeileAus(t.Block), Roh: t.Block, AblaufMin: t.AblaufMin, AblaufMax: t.AblaufMax, Mails: zahlText(t.Block.Mails)}
	if !t.Block.BelegungBekannt {
		d.Mails = "unbekannt viele"
	}
	for _, a := range t.Adressen {
		z := testadresseZeile{Anzeige: a.Anzeige, Ein: zahlText(a.Angenommen), Aus: zahlText(a.Versendet), Postfach: a.PostfachID != 0,
			Belegt: "–", Heute: zahlText(a.VersandHeute) + " / " + zahlText(a.VersandHeuteIntern)}
		if a.BelegungBekannt {
			z.Belegt = mbText(a.Belegt) + " (" + zahlText(a.Mails) + " Mails)"
		}
		d.Adressen = append(d.Adressen, z)
	}
	s.render(w, http.StatusOK, "mail_testblock", d.B.Titel, ss, "", d)
}

func (s *Server) mailTestblockAktion(w http.ResponseWriter, r *http.Request) {
	ss, f, ok := s.mailPost(w, r, "aktion", "ablauf", "verstanden")
	if !ok {
		return
	}
	id, ok := idAus(r)
	if !ok {
		s.fehler(w, r, http.StatusNotFound, "Diesen Block gibt es nicht.")
		return
	}
	zurueck := "/testbloecke/" + strconv.FormatInt(id, 10)
	// frischNoetig leitet zur Bestätigung, wenn sie fehlt.
	frischNoetig := func(was string) bool {
		if s.frisch(ss) {
			return false
		}
		ss.Hinweis = "Bitte zuerst mit Passwort und Code bestätigen; danach „" + was + "“ erneut auslösen."
		redirect(w, r, "/bestaetigen")
		return true
	}
	var err error
	switch f["aktion"] {
	case "ablauf":
		err = s.lokal(r.Context(), mail.Socket, "testblock.ablauf", map[string]any{"id": id, "ablauf": f["ablauf"]}, nil)
		ss.Hinweis = "Das Ablaufdatum ist gespeichert."
	case "zugang":
		if f["verstanden"] != "ersetzen" {
			ss.Hinweis = "Bitte bestätigen, dass alle bisherigen Passwörter des Blocks ungültig werden."
			break
		}
		if frischNoetig("Zugangsdaten des Blocks neu erzeugen") {
			return
		}
		var z mail.TestZugaenge
		if err = s.lokalLang(r.Context(), "testblock.zugang", map[string]int64{"id": id}, &z); err == nil {
			s.zeigeTestliste(w, ss, z, false)
			return
		}
	case "loeschen":
		if f["verstanden"] != "ja" {
			ss.Hinweis = "Bitte bestätigen, dass alle Postfächer des Blocks mit ihren Mails gelöscht werden."
			break
		}
		if frischNoetig("Block sofort löschen") {
			return
		}
		if err = s.lokal(r.Context(), mail.Socket, "testblock.loeschen", map[string]int64{"id": id}, nil); err == nil {
			ss.Hinweis = "Anmeldung, Versand und Empfang des Blocks sind gesperrt. Die Postfächer werden jetzt mit allen Mails gelöscht; das dauert bei vielen Adressen bis zu einer halben Minute. Die Adressen bleiben danach als gesperrte Aliase."
		}
	case "aliase_entfernen":
		if f["verstanden"] != "ja" {
			ss.Hinweis = "Bitte bestätigen, dass Mails an diese Adressen danach wieder angenommen werden können."
			break
		}
		if frischNoetig("Gesperrte Aliase endgültig entfernen") {
			return
		}
		var e struct {
			Entfernt int64 `json:"entfernt"`
		}
		if err = s.lokal(r.Context(), mail.Socket, "testblock.aliase_entfernen", map[string]int64{"id": id}, &e); err == nil {
			ss.Hinweis = zahlText(e.Entfernt) + " gesperrte Aliase sind entfernt. Mit Catchall nimmt die Domain Mails an diese Adressen wieder an."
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
